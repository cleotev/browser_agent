package host

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

// exitBound is the time from stdin closing to the end of the process.
const exitBound = time.Second

func TestResponseReturnsOnlyToSender(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	a.send(t, `{"v":1,"id":"r1","type":"request","tool":"read_page"}`)
	req := h.frame(t)
	if got := clientOf(t, req); got != a.client {
		t.Fatalf("request has client %q, want %s", got, a.client)
	}

	resp := fmt.Appendf(nil, `{"v":1,"id":"r1","client":%q,"type":"response","ok":true}`, a.client)
	h.send(t, resp)
	s := h.sentinel(t)

	if got := a.next(t, "the response"); got != string(resp) {
		t.Fatalf("sender got %q, want %q", got, resp)
	}
	a.wantSentinel(t, s)
	b.wantSentinel(t, s) // The response did not go to b.
}

func TestUntaggedEventReachesEveryDaemon(t *testing.T) {
	h, ds := relay(t, 2)
	s := h.sentinel(t)
	ds[0].wantSentinel(t, s)
	ds[1].wantSentinel(t, s)
}

func TestDebuggerDetachedReachesOnlyOwner(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	h.send(t, eventTo(a.client, proto.EventDebuggerDetached))
	s := h.sentinel(t)

	a.wantSentinel(t, proto.EventDebuggerDetached)
	a.wantSentinel(t, s)
	b.wantSentinel(t, s)
}

func TestHostClientReplacesDaemonClient(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	a.send(t, `{"v":1,"type":"event","name":"debugger_detached","client":"1","Client":"2"}`)
	f := h.frame(t)
	sameJSON(t, f, fmt.Sprintf(`{"v":1,"type":"event","name":"debugger_detached","client":%q}`, a.client))
}

func TestExitWithin1s(t *testing.T) {
	// exit closes stdin and checks the bound and the code.
	exit := func(t *testing.T, h *fakeHost) {
		t.Helper()
		start := time.Now()
		h.stdin.Close()
		st := h.waitExit(t)
		if took := h.exitAt.Sub(start); took > exitBound {
			t.Errorf("host took %v to exit after stdin closed, want at most %v", took, exitBound)
		}
		if st.ExitCode() != 0 {
			t.Errorf("host exit code %d, want 0", st.ExitCode())
		}
	}

	t.Run("sockets_open", func(t *testing.T) {
		h, ds := relay(t, 2)
		exit(t, h)
		ds[0].waitFor(t, "!eof")
		ds[1].waitFor(t, "!eof")
	})

	t.Run("stalled_stdout", func(t *testing.T) {
		dir := tempDir(t)
		h := launchHost(t, dir) // Nothing reads stdout.
		a := startDaemon(t, dir)
		a.hello(t)
		// Frame 1 is larger than a pipe, and by !wrote the host has read it, so
		// the writer is stuck in Write.
		a.send(t, "!flood 3 524288")
		a.waitFor(t, "!wrote 3")
		exit(t, h)
	})

	t.Run("blocked_socket_writer", func(t *testing.T) {
		h, ds := relay(t, 2)
		a, b := ds[0], ds[1]
		a.stop(t)
		h.send(t, padded(proto.TypeEvent, a.client, 2<<20))
		h.send(t, eventTo(b.client, "past"))
		b.wantSentinel(t, "past") // Stdin got past the frame for a.
		exit(t, h)
	})
}

func TestConcurrentDaemonsIntactFrames(t *testing.T) {
	// The first batch fits h.out with room to spare, and stdout stays unread until
	// both report it, so the writer has frames waiting when reading starts. With a
	// reader that keeps up, frames pass one at a time, and two writers rarely meet.
	const first, second, size = 30, 170, 100 << 10
	dir := tempDir(t)
	h := launchHost(t, dir)
	a := startDaemon(t, dir)
	a.hello(t)
	b := startDaemon(t, dir)
	b.hello(t)

	flood := func(n int) {
		a.send(t, fmt.Sprintf("!flood %d %d", n, size))
		b.send(t, fmt.Sprintf("!flood %d %d", n, size))
	}
	flood(first)
	a.waitFor(t, fmt.Sprintf("!wrote %d", first))
	b.waitFor(t, fmt.Sprintf("!wrote %d", first))
	h.readFrames()
	flood(second)

	seen := map[string]int{a.client: 0, b.client: 0}
	for range 2 * (first + second) {
		f := h.frame(t) // A split frame breaks the framing or the JSON here.
		m := decode(t, f)
		client, _ := m["client"].(string)
		n, ok := seen[client]
		if !ok {
			t.Fatalf("frame has client %q, want one of the two daemons", client)
		}
		want := n // Each batch starts its seq at 0.
		if n >= first {
			want = n - first
		}
		if got := m["seq"]; got != float64(want) {
			t.Fatalf("client %s: frame %d has seq %v, want %d", client, n, got, want)
		}
		seen[client]++
	}
}

func TestStoppedDaemonDoesNotBlockOther(t *testing.T) {
	const count = 140 // Past queueBytes in 1 MiB frames, so the queue limit is crossed too.
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	a.stop(t)
	big := proto.AppendNative(nil, padded(proto.TypeEvent, a.client, 1<<20))
	for i := range count {
		h.write(t, big)
		name := fmt.Sprintf("b-%d", i)
		h.send(t, eventTo(b.client, name))
		b.wantSentinel(t, name) // In order, and while a stays stopped.
	}
}

func TestChainHop(t *testing.T) {
	t.Run("daemon_line_no_client", func(t *testing.T) {
		h, ds := relay(t, 1)
		ds[0].send(t, `{"v":1,"type":"event","name":"x"}`)
		if got := clientOf(t, h.frame(t)); got != ds[0].client {
			t.Fatalf("frame has client %q, want the daemon pid %s", got, ds[0].client)
		}
	})

	t.Run("daemon_line_forged_client", func(t *testing.T) {
		h, ds := relay(t, 1)
		a := ds[0]
		a.send(t, `{"v":1,"id":"r1","client":"1","type":"response","ok":true,"result":{"k":"v"},"extra":7}`)
		sameJSON(t, h.frame(t), fmt.Sprintf(
			`{"v":1,"id":"r1","client":%q,"type":"response","ok":true,"result":{"k":"v"},"extra":7}`, a.client))
	})

	t.Run("stdin_frame_tagged", func(t *testing.T) {
		h, ds := relay(t, 2)
		a, b := ds[0], ds[1]
		body := fmt.Appendf(nil, `{"v":1, "id":"r2", "type":"response", "client":%q, "ok":true}`, a.client)
		h.send(t, body)
		s := h.sentinel(t)
		if got := a.next(t, "the tagged body"); got != string(body) {
			t.Fatalf("socket line %q, want the same bytes %q", got, body)
		}
		a.wantSentinel(t, s)
		b.wantSentinel(t, s)
	})

	t.Run("daemon_eof", func(t *testing.T) {
		h, ds := relay(t, 1)
		a := ds[0]
		a.send(t, "!exit")
		a.reap(t)
		sameJSON(t, h.frame(t), fmt.Sprintf(`{"v":1,"type":"event","name":"client_gone","client":%q}`, a.client))
	})
}

func TestBadStdinFrameDropped(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	rows := []struct {
		name string
		raw  []byte // A whole frame, with its header.
	}{
		{"zero_length", proto.AppendNative(nil, nil)},
		{"non_json", proto.AppendNative(nil, []byte("not json"))},
		{"empty_object", proto.AppendNative(nil, []byte("{}"))},
		{"client_number", proto.AppendNative(nil, []byte(`{"v":1,"type":"event","client":5}`))},
		{"unknown_client", proto.AppendNative(nil, eventTo("999999999", "x"))},
		{"untagged_response", proto.AppendNative(nil, []byte(`{"v":1,"type":"response","id":"1"}`))},
		{"untagged_control", proto.AppendNative(nil, []byte(`{"v":1,"type":"control","name":"ping"}`))},
		{"null", proto.AppendNative(nil, []byte("null"))},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			h.write(t, row.raw)
			name := "good-" + row.name
			h.send(t, eventTo(a.client, name))
			a.wantSentinel(t, name) // The stream stayed in sync, and nothing came before it.
		})
	}
}

func TestTaggedRequestRoutes(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	body := fmt.Appendf(nil, `{"v":1,"id":"r3","client":%q,"type":"request","tool":"x"}`, a.client)
	h.send(t, body)
	s := h.sentinel(t)
	if got := a.next(t, "the tagged request"); got != string(body) {
		t.Fatalf("socket line %q, want %q", got, body)
	}
	a.wantSentinel(t, s)
	b.wantSentinel(t, s)
}

func TestEmptyClientIsUntagged(t *testing.T) {
	h, ds := relay(t, 2)
	for _, value := range []string{`""`, `null`} {
		name := "empty-" + strings.Trim(value, `"`)
		h.send(t, fmt.Appendf(nil, `{"v":1,"type":"event","client":%s,"name":%q}`, value, name))
		ds[0].wantSentinel(t, name)
		ds[1].wantSentinel(t, name)
	}
}

func TestMaxFrameReachesDaemon(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	head := fmt.Appendf(nil, `{"v":1,"type":"event","client":%q,"name":"max","pad":"`, a.client)
	tail := []byte(`"}`)
	body := make([]byte, 0, proto.MaxNativeRead)
	body = append(body, head...)
	body = append(body, bytes.Repeat([]byte("x"), proto.MaxNativeRead-len(head)-len(tail))...)
	body = append(body, tail...)

	h.send(t, body)
	got := a.next(t, "the largest frame")
	if len(got) != proto.MaxNativeRead || got != string(body) {
		t.Fatalf("socket line of %d bytes differs from the %d-byte frame", len(got), len(body))
	}
}

func TestStdinEnds(t *testing.T) {
	header := func(n uint32) []byte { return binary.NativeEndian.AppendUint32(nil, n) }
	rows := []struct {
		name string
		raw  []byte
		code int
		line string // The prefix of the one stderr line, if code is not 0.
	}{
		{"eof_at_start", nil, 0, ""},
		{"eof_after_frame", proto.AppendNative(nil, []byte(`{"v":1,"type":"event","name":"x"}`)), 0, ""},
		{"short_header", []byte{1, 0}, 1, "lba host: stdin: unexpected EOF"},
		{"short_body", append(header(10), "abc"...), 1, "lba host: stdin: unexpected EOF"},
		{"header_too_large", header(proto.MaxNativeRead + 1), 1, "lba host: stdin: proto: native frame over read limit"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			h := startHost(t, tempDir(t))
			h.write(t, row.raw)
			h.stdin.Close()
			st := h.waitExit(t)
			<-h.logDone
			if got := st.ExitCode(); got != row.code {
				t.Errorf("exit code %d, want %d", got, row.code)
			}
			lines := h.log.all()
			if row.code == 0 {
				if len(lines) != 0 {
					t.Errorf("stderr %q, want empty", lines)
				}
				return
			}
			if len(lines) != 1 || !strings.HasPrefix(lines[0], row.line) {
				t.Errorf("stderr %q, want one line that starts with %q", lines, row.line)
			}
		})
	}
}

func TestStdoutClosedEndsHost(t *testing.T) {
	dir := tempDir(t)
	h := launchHost(t, dir)
	a := startDaemon(t, dir)
	a.hello(t)

	h.stdout.Close()
	a.send(t, `{"v":1,"type":"event","name":"x"}`)

	st := h.waitExit(t)
	ws, ok := st.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGPIPE {
		t.Fatalf("host ended with %v, want death by SIGPIPE", st)
	}
}

type failWriter struct{ err error }

func (w failWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteStdoutError(t *testing.T) {
	cause := errors.New("no room")
	h := newHost(tempDir(t))
	go h.writeStdout(failWriter{cause})
	h.out <- []byte("frame")
	select {
	case err := <-h.stop:
		if !errors.Is(err, cause) || !strings.HasPrefix(err.Error(), "host: stdout: ") {
			t.Fatalf("stop error %v, want %v with the prefix host: stdout: ", err, cause)
		}
	case <-time.After(deadline):
		t.Fatalf("no end of the host within %v of a write error", deadline)
	}
}

func TestRunBadDir(t *testing.T) {
	check := func(t *testing.T, dir string, want error) {
		t.Helper()
		err := Run(dir, bytes.NewReader(nil), io.Discard)
		if !errors.Is(err, want) {
			t.Fatalf("Run(%s) = %v, want %v", dir, err, want)
		}
		if !strings.HasPrefix(err.Error(), "host: ") {
			t.Fatalf("Run error %q has no prefix host: ", err)
		}
	}

	t.Run("mode_0755", func(t *testing.T) {
		dir := filepath.Join(tempDir(t), "sock")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o755); err != nil { // Past the umask.
			t.Fatal(err)
		}
		check(t, dir, paths.ErrBadDir)
	})

	t.Run("file", func(t *testing.T) {
		file := filepath.Join(tempDir(t), "sock")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		// EnsureDir wraps the MkdirAll error here, not ErrBadDir.
		check(t, file, syscall.ENOTDIR)
	})
}

func TestRunMakesDir(t *testing.T) {
	dir := filepath.Join(tempDir(t), "state", "sock")
	if err := Run(dir, bytes.NewReader(nil), io.Discard); err != nil {
		t.Fatalf("Run = %v, want nil at EOF", err)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("%s has mode %v, want a directory with 0700", dir, fi.Mode())
	}
}
