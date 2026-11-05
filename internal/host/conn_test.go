package host

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

func giveUpLine(client string) string {
	return "lba host: " + client + ": refused, waiting for the next directory event"
}

func pollMissLine(client string) string {
	return "lba host: " + client + ": process still visible, file stays"
}

func TestBindToListenWindowKeepsFile(t *testing.T) {
	dir := tempDir(t)
	h := startHost(t, dir)
	a := startBoundDaemon(t, dir)
	a.waitFor(t, "!bound")

	h.log.wait(t, "dial "+a.client, 1)
	if !exists(t, a.path) {
		t.Fatal("the file went at the first refused dial")
	}
	a.send(t, "!listen")

	// The retry inside the round must find the listener, so no nudge comes before
	// a give-up: a nudge starts a new round and would hide a missing retry. On a
	// slow machine the round can give up before !listen, and listen posts no
	// directory event. Only then does a nudge start the next round.
	end := time.Now().Add(deadline)
	for !a.sawHello() {
		if !exists(t, a.path) {
			t.Fatal("a refused dial removed the file of a live daemon")
		}
		if h.log.count(giveUpLine(a.client)) > 0 {
			nudgeUntil(t, dir, "a hello after the give-up", a.sawHello)
			break
		}
		if time.Now().After(end) {
			t.Fatalf("no hello within %v of !listen", deadline)
		}
		time.Sleep(pollGap)
	}
	if !exists(t, a.path) {
		t.Fatal("the file of a live daemon went")
	}
}

func TestDeadFileRemovedAtScan(t *testing.T) {
	dir := tempDir(t)
	stale := staleDaemonFile(t, dir)

	h := startHost(t, dir)
	waitNoFile(t, stale)

	later := startDaemon(t, dir)
	later.hello(t)
	later.send(t, `{"v":1,"type":"event","name":"first"}`)
	if got := eventName(t, h.frame(t)); got != "first" {
		t.Fatalf("first stdout frame is %q, want the later daemon's message", got)
	}
}

func TestDaemonKillGivesClientGoneAndRemovesFile(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	a.kill(t)
	a.reap(t)

	if before := h.waitGone(t, a.client); len(before) != 0 {
		t.Fatalf("%d frames before client_gone, want 0", len(before))
	}
	waitNoFile(t, a.path)
}

func TestRefusingLiveSocketFiveTries(t *testing.T) {
	if got := dialSpacing * (dialTries - 1); got > 2*time.Second {
		t.Fatalf("a round lasts %v, want at most 2 s", got)
	}

	dir := tempDir(t)
	h := startHost(t, dir)
	a := startBoundDaemon(t, dir) // It never listens.
	a.waitFor(t, "!bound")
	dial := "dial " + a.client

	h.log.wait(t, giveUpLine(a.client), 1)
	if got := h.log.count(dial); got != dialTries {
		t.Fatalf("%d tries before the give-up line, want %d", got, dialTries)
	}
	if !exists(t, a.path) {
		t.Fatal("the file of a live daemon went at the give-up")
	}

	// Only a directory event starts the next round, and a timer would add tries
	// to the count at the second give-up.
	if err := os.WriteFile(filepath.Join(dir, "event"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.log.wait(t, dial, dialTries+1)
	h.log.wait(t, giveUpLine(a.client), 2)
	if got := h.log.count(dial); got != 2*dialTries {
		t.Fatalf("%d tries after two rounds, want %d", got, 2*dialTries)
	}
}

func TestOversizeLineClosesOnlyThatSocket(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	a.send(t, strings.Repeat("x", proto.MaxNativeWrite+1))
	if before := h.waitGone(t, a.client); len(before) != 0 {
		t.Fatalf("%d frames before client_gone, want 0", len(before))
	}
	a.waitFor(t, "!eof")
	checkRelay(t, h, b)
}

func TestLineOverReadLimitClosesOnlyThatSocket(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	a.send(t, fmt.Sprintf("!flood 1 %d", proto.MaxLineRead))
	if before := h.waitGone(t, a.client); len(before) != 0 {
		t.Fatalf("%d frames before client_gone, want 0", len(before))
	}
	h.log.wait(t, "lba host: "+a.client+": "+proto.ErrLineTooLong.Error(), 1)
	checkRelay(t, h, b)
}

func TestOversizeRequestClosesOnlyThatSocket(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	// Over the limit only with the host's client value in it.
	head := `{"v":1,"type":"request","id":"r","pad":"`
	tail := `"}`
	line := head + strings.Repeat("x", proto.MaxRequest-len(head)-len(tail)-1) + tail
	if err := proto.CheckWriteSize([]byte(line)); err != nil {
		t.Fatalf("line fails before tagging: %v", err)
	}

	a.send(t, line)
	if before := h.waitGone(t, a.client); len(before) != 0 {
		t.Fatalf("%d frames before client_gone, want 0", len(before))
	}
	a.waitFor(t, "!eof")
	checkRelay(t, h, b)
}

func TestMalformedLineClosesOnlyThatSocket(t *testing.T) {
	h, ds := relay(t, 1)
	b := ds[0]

	for _, line := range []string{"not json", "null"} {
		t.Run(line, func(t *testing.T) {
			a := startDaemon(t, h.dir)
			a.hello(t)
			a.send(t, line)
			if before := h.waitGone(t, a.client); len(before) != 0 {
				t.Fatalf("%d frames before client_gone, want 0", len(before))
			}
			a.waitFor(t, "!eof")
			checkRelay(t, h, b)
		})
	}
}

func TestBlankLineSkipped(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	a.send(t, "")
	a.send(t, `{"v":1,"type":"event","name":"after"}`)
	if got := eventName(t, h.frame(t)); got != "after" {
		t.Fatalf("frame after a blank line is %q, want the next message", got)
	}
	checkRelay(t, h, a)
}

func TestHelloFirstOnEverySocket(t *testing.T) {
	t.Run("real_daemons", func(t *testing.T) {
		dir := tempDir(t)
		var early []*fakeDaemon
		for range 3 {
			d := startDaemon(t, dir)
			d.waitFor(t, "!bound")
			early = append(early, d)
		}

		h := startHost(t, dir)
		stop := make(chan struct{})
		var flood sync.WaitGroup
		flood.Add(1)
		go func() {
			defer flood.Done()
			frame := proto.AppendNative(nil, []byte(`{"v":1,"type":"event","name":"flood"}`))
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := writeAll(h.stdin, frame); err != nil {
					t.Errorf("flood stdin: %v", err)
					return
				}
			}
		}()
		defer flood.Wait()
		defer close(stop)

		late := early
		for range 3 {
			late = append(late, startDaemon(t, dir))
		}
		for _, d := range late {
			e := d.hello(t)
			if *e.HostPID != h.cmd.Process.Pid {
				t.Fatalf("daemon %s: host_pid %d, want %d", d.client, *e.HostPID, h.cmd.Process.Pid)
			}
		}
	})

	// A spawn per socket opens the gap between join and hello only a few times.
	// In process, one flood races thousands of joins.
	t.Run("join_race", func(t *testing.T) {
		const rounds = 2000
		h := newHost(tempDir(t))
		pid := deadPID(t)
		go func() { // Teardowns can outlive the test, so this reader stays.
			for range h.out {
			}
		}()

		stop := make(chan struct{})
		var flood sync.WaitGroup
		flood.Add(1)
		go func() {
			defer flood.Done()
			event := []byte(`{"v":1,"type":"event","name":"flood"}`)
			for {
				select {
				case <-stop:
					return
				default:
					h.route(event)
				}
			}
		}()
		defer flood.Wait()
		defer close(stop)

		compared := 0
		for i := range rounds {
			client := strconv.Itoa(i + 1)
			h.mu.Lock()
			h.socks[client] = nil
			h.mu.Unlock()

			near, far := net.Pipe()
			far.SetDeadline(time.Now().Add(deadline))
			h.open(socket{client: client, pid: pid, path: filepath.Join(h.dir, "none")}, near)
			line, err := bufio.NewReader(far).ReadBytes('\n')
			far.Close()
			if errors.Is(err, io.EOF) {
				continue // The flood filled the queue before the writer started, which closes it.
			}
			if err != nil {
				t.Fatalf("round %d: first line: %v", i, err)
			}
			compared++
			if got := string(bytes.TrimSuffix(line, []byte("\n"))); got != string(h.hello) {
				t.Fatalf("round %d: first line %q, want the hello", i, got)
			}
		}
		if compared < rounds/2 {
			t.Fatalf("only %d of %d rounds got a line, so the test showed little", compared, rounds)
		}
	})
}

// fillQueue stops a, then writes to it until the host gives it up.
func fillQueue(t *testing.T, h *fakeHost, a *fakeDaemon) {
	t.Helper()
	a.stop(t)
	frame := proto.AppendNative(nil, padded(proto.TypeEvent, a.client, 4<<10))
	end := time.Now().Add(deadline)
	for {
		h.write(t, frame)
		if f, ok := h.frames.poll(); ok {
			if !isGone(t, f, a.client) {
				t.Fatalf("frame %q, want client_gone for %s", clip(string(f)), a.client)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatalf("no client_gone for a stopped daemon within %v", deadline)
		}
	}
}

func TestFullQueueGivesClientGone(t *testing.T) {
	h, ds := relay(t, 2)
	a, b := ds[0], ds[1]

	fillQueue(t, h, a)

	h.log.wait(t, pollMissLine(a.client), 1) // The poll is over, and A is alive.
	if !exists(t, a.path) {
		t.Fatal("the file of a stopped daemon went")
	}
	checkRelay(t, h, b)
}

func TestClientGoneAfterFinalMessages(t *testing.T) {
	const count = 100
	h, ds := relay(t, 1)
	a := ds[0]

	a.send(t, fmt.Sprintf("!flood %d 64", count))
	a.send(t, "!exit")
	before := h.waitGone(t, a.client)
	a.reap(t)
	if len(before) != count {
		t.Fatalf("%d frames before client_gone, want %d", len(before), count)
	}
	for i, f := range before {
		if got := decode(t, f)["seq"]; got != float64(i) {
			t.Fatalf("frame %d has seq %v", i, got)
		}
	}
}

// One daemon and no directory event: only the scan after the poll can bring the
// link back.
func TestLiveDaemonReconnectsAfterHostClose(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	fillQueue(t, h, a) // client_gone is out, and A has read nothing since.
	a.cont(t)
	end := time.Now().Add(deadline)
	for !a.sawHello() {
		if time.Now().After(end) {
			t.Fatalf("no new hello on the live daemon within %v, with no directory event", deadline)
		}
		time.Sleep(nudgeGap)
	}

	a.send(t, `{"v":1,"type":"event","name":"back"}`)
	f := h.frame(t) // The next frame, so there was one client_gone.
	if eventName(t, f) != "back" || clientOf(t, f) != a.client {
		t.Fatalf("frame after the reconnect is %q, want the daemon's message", clip(string(f)))
	}
}

func TestRefusingSocketOfOtherUserStays(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("kill(1, 0) gives EPERM only to a normal user")
	}
	dir := tempDir(t)
	path := filepath.Join(dir, "1.sock")
	bindOnly(t, path)

	h := startHost(t, dir)
	h.log.wait(t, giveUpLine("1"), 1)
	if got := h.log.count("dial 1"); got != dialTries {
		t.Fatalf("%d tries, want %d", got, dialTries)
	}
	if !exists(t, path) {
		t.Fatal("the file of a process of another user went")
	}
}

func TestZombieFileRemovedByLaterScan(t *testing.T) {
	h, ds := relay(t, 1)
	a := ds[0]

	a.kill(t) // No reap, so kill(pid, 0) still finds it.
	h.waitGone(t, a.client)
	h.log.wait(t, pollMissLine(a.client), 1)
	if !exists(t, a.path) {
		t.Fatal("the file of a zombie went before the reap")
	}

	a.reap(t)
	nudgeUntil(t, h.dir, "the file removed by a later scan", func() bool { return !exists(t, a.path) })
}

func TestNoClientGoneForNeverOpenedFile(t *testing.T) {
	dir := tempDir(t)
	h := startHost(t, dir)
	path := filepath.Join(dir, strconv.Itoa(deadPID(t))+".sock")
	bindOnly(t, path)
	waitNoFile(t, path)

	later := startDaemon(t, dir)
	later.hello(t)
	later.send(t, `{"v":1,"type":"event","name":"first"}`)
	if got := eventName(t, h.frame(t)); got != "first" {
		t.Fatalf("first stdout frame is %q, want no message for a file that never opened", got)
	}
}

func TestNonRegularNameLeftAlone(t *testing.T) {
	dir := tempDir(t)
	client := strconv.Itoa(deadPID(t))
	path := filepath.Join(dir, client+".sock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A refusing socket beside it: its round is the longest a retry could take.
	refuser := startBoundDaemon(t, dir)
	refuser.waitFor(t, "!bound")

	h := startHost(t, dir)
	h.log.wait(t, giveUpLine(refuser.client), 1)

	if got := h.log.count("dial " + client); got != 1 {
		t.Fatalf("%d tries on a regular file, want 1", got)
	}
	var lines []string
	for _, s := range h.log.all() {
		if strings.HasPrefix(s, "lba host: "+client+": dial: ") {
			lines = append(lines, s)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "socket operation on non-socket") {
		t.Fatalf("log lines %q, want one ENOTSOCK line", lines)
	}
	if !exists(t, path) {
		t.Fatal("a regular file was removed")
	}
}

func TestTag(t *testing.T) {
	head := `{"v":1,"type":"response","pad":"`
	tail := `"}`

	t.Run("forged_client_replaced", func(t *testing.T) {
		frame, err := tag([]byte(`{"v":1,"type":"event","client":"1"}`), "7")
		if err != nil {
			t.Fatal(err)
		}
		sameJSON(t, frame[4:], `{"v":1,"type":"event","client":"7"}`)
	})

	t.Run("frame_is_append_native", func(t *testing.T) {
		line := []byte(`{"v":1,"type":"event"}`)
		frame, err := tag(line, "7")
		if err != nil {
			t.Fatal(err)
		}
		body, err := proto.SetClient(line, "7")
		if err != nil {
			t.Fatal(err)
		}
		if want := proto.AppendNative(nil, body); !bytes.Equal(frame, want) {
			t.Fatalf("frame %q, want %q", frame, want)
		}
	})

	t.Run("response_at_256k_passes", func(t *testing.T) {
		line := head + strings.Repeat("x", proto.MaxRequest-len(head)-len(tail)) + tail
		if _, err := tag([]byte(line), "7"); err != nil {
			t.Fatalf("tag = %v, want nil", err)
		}
	})

	errRows := []struct {
		name string
		line string
		want error // nil: any error.
	}{
		{"huge_invalid_json", strings.Repeat("x", proto.MaxNativeWrite+1), proto.ErrWriteTooLarge},
		{
			// 3 bytes of U+2028 come out as 6.
			"grows_past_1m",
			head + strings.Repeat("\u2028", 200<<10) + tail,
			proto.ErrWriteTooLarge,
		},
		{
			"request_grows_past_256k",
			`{"v":1,"type":"request","id":"r","pad":"` +
				strings.Repeat("x", proto.MaxRequest-len(`{"v":1,"type":"request","id":"r","pad":""}`)-1) + `"}`,
			proto.ErrRequestTooLarge,
		},
		{"non_json", "not json", nil},
		{"null", "null", proto.ErrBadEnvelope},
	}
	for _, row := range errRows {
		t.Run(row.name, func(t *testing.T) {
			if len(row.line) > proto.MaxNativeWrite && row.name != "huge_invalid_json" {
				t.Fatalf("line of %d bytes does not fit before tagging", len(row.line))
			}
			_, err := tag([]byte(row.line), "7")
			if err == nil {
				t.Fatal("tag = nil, want an error")
			}
			if row.want != nil && !errors.Is(err, row.want) {
				t.Fatalf("tag = %v, want %v", err, row.want)
			}
		})
	}
}

func TestEnqueueBounds(t *testing.T) {
	// closed reports if the socket was closed, with no read or write.
	closed := func(link net.Conn) bool {
		return errors.Is(link.SetDeadline(time.Time{}), io.ErrClosedPipe)
	}
	open := func(t *testing.T) (*conn, net.Conn) {
		t.Helper()
		near, far := net.Pipe()
		t.Cleanup(func() {
			near.Close()
			far.Close()
		})
		return newConn(socket{}, near), near
	}

	t.Run("messages", func(t *testing.T) {
		c, link := open(t)
		raw := []byte("x")
		for i := range queueMessages {
			c.enqueue(raw)
			if closed(link) {
				t.Fatalf("closed at message %d, want room for %d", i+1, queueMessages)
			}
		}
		c.enqueue(raw)
		if !closed(link) {
			t.Fatalf("open after message %d, want it closed", queueMessages+1)
		}
	})

	t.Run("bytes", func(t *testing.T) {
		c, link := open(t)
		raw := make([]byte, proto.MaxNativeRead)
		for i := range 2 {
			c.enqueue(raw)
			if closed(link) {
				t.Fatalf("closed at frame %d, want room for 2", i+1)
			}
		}
		c.enqueue(raw)
		if !closed(link) {
			t.Fatal("open after frame 3, want it closed")
		}
	})
}

// A conn can be closed by enqueue after it joins the table and before its reader
// starts. The reader must still run teardown.
func TestClosedBeforeReaderStarts(t *testing.T) {
	h := newHost(tempDir(t))
	near, far := net.Pipe()
	defer far.Close()
	c := newConn(socket{client: "7", pid: deadPID(t), path: filepath.Join(h.dir, "none")}, near)
	h.socks["7"] = c
	near.Close()

	go h.read(c)
	select {
	case frame := <-h.out:
		if !isGone(t, frame[4:], "7") {
			t.Fatalf("frame %q, want client_gone", frame)
		}
	case <-time.After(deadline):
		t.Fatalf("no client_gone within %v of a closed socket", deadline)
	}
	select {
	case <-c.done:
	case <-time.After(deadline):
		t.Fatalf("done still open %v after teardown started", deadline)
	}
}

func TestProcessGone(t *testing.T) {
	if processGone(os.Getpid()) {
		t.Error("own pid counts as gone")
	}
	if processGone(1) {
		t.Error("pid 1 counts as gone, want EPERM to count as alive")
	}
	if pid := deadPID(t); !processGone(pid) {
		t.Errorf("reaped child %d counts as alive", pid)
	}
}
