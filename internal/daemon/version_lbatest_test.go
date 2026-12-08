//go:build darwin && lbatest

package daemon

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/version"
)

const otherVersion = proto.ProtocolVersion + 1

// The four fixes of S5, written out here (spec 17.6, Error codes), so a change of a
// text in version.go fails a test.
const (
	wantFixExtensionOlder           = "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome."
	wantFixDaemonOlderThanExtension = "Ask the user to run the LBA install command again, then to start the MCP client again."
	wantFixHostOlder                = "Ask the user to quit Chrome and to start it again."
	wantFixDaemonOlderThanHost      = "Ask the user to start the MCP client again."
)

// peekVLine is a response of a later build that does not decode, because its
// tab_id has another type. readLoop reads its v with proto.PeekV (AM40).
var peekVLine = fmt.Sprintf(`{"v":%d,"id":"late","type":"response","ok":true,"result":{},"tab_id":"12"}`, otherVersion)

// extensionMismatch is the error that a newer extension answers with.
func extensionMismatch() proto.Error {
	return proto.MustError(proto.CodeProtocolMismatch,
		fmt.Sprintf("version mismatch: the extension 0.6.0 (protocol %d), the daemon %s (protocol %d)", otherVersion, version.Release, proto.ProtocolVersion),
		wantFixDaemonOlderThanExtension, proto.SourceBuiltin)
}

// mismatchText is the message of a call after the named side sent otherVersion with
// this release.
func mismatchText(side, release string) string {
	return fmt.Sprintf("version mismatch: the %s %s (protocol %d), the daemon %s (protocol %d)",
		side, release, otherVersion, version.Release, proto.ProtocolVersion)
}

// writeRaw writes line, which must not decode, as the host does for a later build.
func (f *fakeHost) writeRaw(t *testing.T, line string) {
	t.Helper()
	if _, err := proto.Decode([]byte(line)); err == nil {
		t.Fatalf("the line decodes, so it does not test the rule: %s", line)
	}
	if err := proto.WriteLine(f.c, []byte(line)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// wantSkew fails unless browser_status returns protocol_mismatch from builtin with
// this message and fix, in the MCP result that the client reads.
func wantSkew(t *testing.T, cs *mcp.ClientSession, message, fix string) {
	t.Helper()
	block := mcpCall(t, cs, toolStatus, "")
	if block["code"] != string(proto.CodeProtocolMismatch) || block["source"] != string(proto.SourceBuiltin) ||
		block["message"] != message || block["fix"] != fix {
		t.Errorf("block = %v\nwant message %q\nand fix %q", block, message, fix)
	}
}

// mismatchAnswer answers a request with the error of a newer extension.
func (f *fakeHost) mismatchAnswer(t *testing.T, id string) {
	t.Helper()
	f.send(t, proto.NewResponseError(id, extensionMismatch()))
}

// lateHost dials a host that gets to the inner request and answers it with a
// mismatch, as a late daemon sees a newer extension.
func (h *testDaemon) lateHost(t *testing.T) *fakeHost {
	t.Helper()
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	f.nextHello(t, "the daemon hello")
	f.mismatchAnswer(t, f.nextStatus(t).ID)
	return f
}

// wantMismatch fails unless a call returns protocol_mismatch with this message.
func (h *testDaemon) wantMismatch(t *testing.T, message string) {
	t.Helper()
	r := h.Call(t.Context(), "navigate", nil)
	wantCode(t, r, proto.CodeProtocolMismatch)
	if got := r.Envelope.Error.Message; got != message {
		t.Errorf("message %q, want %q", got, message)
	}
}

// waitMismatch waits until the link of f has a mark.
func (h *testDaemon) waitMismatch(t *testing.T, f *fakeHost) {
	t.Helper()
	waitUntil(t, "a mismatch mark", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return f.l.mismatch != nil
	})
}

// TestVersionMismatchBothNumbers is AC 7 with the texts of S5 (spec 17.6,
// protocol_mismatch): for each side and each direction, the release and the
// protocol of both sides, and the fix that names the older side. A side with no
// release shows unknown (E9). The literals are the same as in dispatch.test.ts, so
// both sides give one text for one pair (AM9).
func TestVersionMismatchBothNumbers(t *testing.T) {
	// The literals are for the daemon 0.5.0 at protocol 5. The stamp of a new release
	// writes another default into version.Release, so the test sets the release for
	// its run. A new protocol changes the contract, and then the literals change too.
	if proto.ProtocolVersion != 5 {
		t.Fatalf("the literals are for the protocol 5, and this build has %d: write them again", proto.ProtocolVersion)
	}
	stamped := version.Release
	t.Cleanup(func() { version.Release = stamped })
	version.Release = "0.5.0"
	for _, tt := range []struct {
		name    string
		greet   func(t *testing.T, f *fakeHost)
		message string
		fix     string
	}{
		{"host older", func(t *testing.T, f *fakeHost) { f.helloAs(t, proto.ProtocolVersion-1, "0.4.9") },
			"version mismatch: the host 0.4.9 (protocol 4), the daemon 0.5.0 (protocol 5)",
			"Ask the user to quit Chrome and to start it again."},
		{"host newer", func(t *testing.T, f *fakeHost) { f.helloAs(t, otherVersion, "0.6.0") },
			"version mismatch: the host 0.6.0 (protocol 6), the daemon 0.5.0 (protocol 5)",
			"Ask the user to start the MCP client again."},
		{"host unknown", func(t *testing.T, f *fakeHost) { f.helloAs(t, otherVersion, "") },
			"version mismatch: the host unknown (protocol 6), the daemon 0.5.0 (protocol 5)",
			"Ask the user to start the MCP client again."},
		{"extension older", func(t *testing.T, f *fakeHost) {
			f.hello(t, proto.ProtocolVersion)
			f.extHelloAs(t, "b1", proto.ProtocolVersion-1, "0.4.9")
		},
			"version mismatch: the extension 0.4.9 (protocol 4), the daemon 0.5.0 (protocol 5)",
			"Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome."},
		{"extension newer", func(t *testing.T, f *fakeHost) {
			f.hello(t, proto.ProtocolVersion)
			f.extHelloAs(t, "b1", otherVersion, "0.6.0")
		},
			"version mismatch: the extension 0.6.0 (protocol 6), the daemon 0.5.0 (protocol 5)",
			"Ask the user to run the LBA install command again, then to start the MCP client again."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{})
			f := h.dial(t)
			tt.greet(t, f)
			h.waitMismatch(t, f)
			wantSkew(t, cs, tt.message, tt.fix)
		})
	}
	// The answer of an extension passes as it came (onResponse).
	t.Run("extension-found", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.lateHost(t)
		h.waitMismatch(t, f)
		h.wantMismatch(t, extensionMismatch().Message)
	})
}

// TestLateMismatchedExtension is AC 15. The call starts before the answer, with a
// wait that would otherwise never end, so the mark ends the wait.
func TestLateMismatchedExtension(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	f := h.dial(t)
	f.hello(t, proto.ProtocolVersion)
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	f.nextHello(t, "the daemon hello")
	f.mismatchAnswer(t, f.nextStatus(t).ID)
	r := reply(t, ch)
	wantCode(t, r, proto.CodeProtocolMismatch)
	if got, want := r.Envelope.Error.Message, extensionMismatch().Message; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

// A mismatch on one link ends the wait, also with another link still pending. The
// wait would otherwise never end.
func TestMismatchEndsWaitForOtherLink(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.pendingWait = time.Hour }})
	h.dial(t)
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	waitUntil(t, "two links", func() bool { return len(h.openLinks()) == 2 })
	r := reply(t, callAsync(t.Context(), h.Daemon, "navigate", nil))
	wantCode(t, r, proto.CodeProtocolMismatch)
}

func TestMismatchBeforeChoice(t *testing.T) {
	h := startDaemon(t, daemonOpts{settings: config.Settings{Profile: "Profile 1"}})
	h.pair(t, "b1", "Work", "Profile 1")
	chosen := h.connect(t, "b1")
	other := h.lateHost(t)
	h.waitMismatch(t, other)
	h.wantMismatch(t, extensionMismatch().Message)
	h.wantNoLines(t, chosen)
}

func TestMismatchKeepsLinkOpen(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.hello(t, otherVersion)
	h.waitMismatch(t, f)
	h.wantMismatch(t, mismatchText("host", version.Release))
	if n := len(h.openLinks()); n != 1 {
		t.Fatalf("%d links, want 1", n)
	}
	f.close()
	waitUntil(t, "no link", func() bool { return len(h.openLinks()) == 0 })
	wantCode(t, h.Call(t.Context(), "navigate", nil), proto.CodeNoBrowser)
}

// TestExtensionMismatchTextKept shows that calls after the first get the text of
// the extension, and that a later mismatch does not replace it.
func TestExtensionMismatchTextKept(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.lateHost(t)
	h.waitMismatch(t, f)
	for range 2 {
		r := h.Call(t.Context(), "navigate", nil)
		wantCode(t, r, proto.CodeProtocolMismatch)
		if *r.Envelope.Error != extensionMismatch() {
			t.Errorf("error %+v", r.Envelope.Error)
		}
	}
	f.extHello(t, "b1", otherVersion)
	h.waitBrowser(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

func TestLateResponseMismatchMarks(t *testing.T) {
	h := startDaemon(t, daemonOpts{tune: func(tm *timings) { tm.request = 30 * time.Millisecond }})
	f := h.connect(t, "b1")
	ch := callAsync(t.Context(), h.Daemon, "navigate", nil)
	req := f.next(t, "the request")
	wantCode(t, reply(t, ch), proto.CodeTimeout)
	f.mismatchAnswer(t, req.ID)
	h.waitMismatch(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

func TestPingResponseMismatchMarks(t *testing.T) {
	h := startDaemon(t, daemonOpts{})
	f := h.connect(t, "b1")
	f.mismatchAnswer(t, f.l.pingPrefix+"1")
	h.waitMismatch(t, f)
	h.wantMismatch(t, extensionMismatch().Message)
}

// TestForwardRule is the forward rule (spec 17.6, S3; AM13, AM40): a hello of
// another version that does not decode still marks and greets the link, another
// line of another version still marks it, and neither is a bad line in the log.
func TestForwardRule(t *testing.T) {
	wantNoBadLine := func(t *testing.T, h *testDaemon) {
		t.Helper()
		h.stop()
		if n := strings.Count(h.stderr.String(), "bad line"); n != 0 {
			t.Errorf("%d bad lines logged, want 0: %s", n, h.stderr.String())
		}
	}
	t.Run("host hello", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.writeRaw(t, fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"host","protocol_version":%[1]d,`+
			`"lba_version":"0.6.0","future":true,"host_pid":"7"}`, otherVersion))
		h.waitMismatch(t, f)
		f.nextHello(t, "the daemon hello")
		h.wantMismatch(t, mismatchText("host", "0.6.0"))
		wantNoBadLine(t, h)
	})
	t.Run("extension hello", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.writeRaw(t, fmt.Sprintf(`{"v":%[1]d,"type":"event","name":"hello","from":"extension","protocol_version":%[1]d,`+
			`"future":true,"browser_id":7,"extension_version":"0.6.0"}`, otherVersion))
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("extension", "0.6.0"))
		// readLoop puts the mark before the full decode and keeps the release after
		// it, so the release can come after the mark.
		waitUntil(t, "the extension version 0.6.0", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return f.l.extVersion == "0.6.0"
		})
		wantNoBadLine(t, h)
	})
	t.Run("response", func(t *testing.T) {
		h := startDaemon(t, daemonOpts{})
		f := h.connect(t, "b1")
		f.writeRaw(t, peekVLine)
		h.waitMismatch(t, f)
		h.wantMismatch(t, mismatchText("extension", "0.1.0")) // The release of the extension hello of connect.
		wantNoBadLine(t, h)
	})
}

// TestPeekVLineText is the text of the proto.PeekV path (AM40): the extension
// release that the link knows, else unknown, with the fix of a newer extension.
func TestPeekVLineText(t *testing.T) {
	t.Run("release 0.6.0", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.extHelloAs(t, "b1", proto.ProtocolVersion, "0.6.0")
		// The fake answers no inner status, so no other release replaces this one.
		waitUntil(t, "the extension version 0.6.0", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return f.l.extVersion == "0.6.0"
		})
		f.writeRaw(t, peekVLine)
		h.waitMismatch(t, f)
		wantSkew(t, cs, mismatchText("extension", "0.6.0"), wantFixDaemonOlderThanExtension)
	})
	t.Run("no extension hello", func(t *testing.T) {
		h, cs := startMCPDaemon(t, daemonOpts{})
		f := h.dial(t)
		f.hello(t, proto.ProtocolVersion)
		f.writeRaw(t, peekVLine)
		h.waitMismatch(t, f)
		wantSkew(t, cs, mismatchText("extension", "unknown"), wantFixDaemonOlderThanExtension)
	})
}

// TestFirstMarkStays is AM45: the mark of an older host stays after a later line
// of the proto.PeekV path and a later extension hello of another protocol.
func TestFirstMarkStays(t *testing.T) {
	h, cs := startMCPDaemon(t, daemonOpts{})
	f := h.dial(t)
	f.helloAs(t, proto.ProtocolVersion-1, "0.4.9")
	h.waitMismatch(t, f)
	f.writeRaw(t, peekVLine)
	f.extHelloAs(t, "b1", otherVersion, "0.6.0")
	// The read loop takes the lines in order, so a known browser shows that it read
	// both lines.
	h.waitBrowser(t, f)
	wantSkew(t, cs, fmt.Sprintf("version mismatch: the host 0.4.9 (protocol %d), the daemon %s (protocol %d)",
		proto.ProtocolVersion-1, version.Release, proto.ProtocolVersion), wantFixHostOlder)
}

// TestHostVersionInStatus is S4 and E6 of spec 17.6: host_version is the
// lba_version of the host hello of the link, and null for a host that sent none.
func TestHostVersionInStatus(t *testing.T) {
	for _, tt := range []struct {
		name string
		host string
		want any
	}{
		{"older host", "0.4.9", "0.4.9"},
		{"no lba_version", "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, daemonOpts{})
			f := h.dial(t)
			f.startWith(t, "b1", tt.host)
			h.waitStatus(t, f)
			result := callStatus(t, cs, f, "b1")["result"].(map[string]any)
			if result["host_version"] != tt.want {
				t.Errorf("host_version = %v, want %v", result["host_version"], tt.want)
			}
			if result["lba_version"] != version.Release {
				t.Errorf("lba_version = %v, want %s", result["lba_version"], version.Release)
			}
		})
	}
}

// TestVersionErrorText is each direction of versionError with no release (E9).
func TestVersionErrorText(t *testing.T) {
	if e := versionError(proto.FromHost, proto.ProtocolVersion, "0.4.9"); e != nil {
		t.Errorf("same protocol: %v", e)
	}
	for _, tt := range []struct {
		side string
		got  int
		fix  string
	}{
		{proto.FromHost, proto.ProtocolVersion - 1, wantFixHostOlder},
		{proto.FromHost, proto.ProtocolVersion + 1, wantFixDaemonOlderThanHost},
		{proto.FromExtension, proto.ProtocolVersion - 1, wantFixExtensionOlder},
		{proto.FromExtension, proto.ProtocolVersion + 1, wantFixDaemonOlderThanExtension},
	} {
		want := proto.MustError(proto.CodeProtocolMismatch,
			fmt.Sprintf("version mismatch: the %s unknown (protocol %d), the daemon %s (protocol %d)",
				tt.side, tt.got, version.Release, proto.ProtocolVersion),
			tt.fix, proto.SourceBuiltin)
		if e := versionError(tt.side, tt.got, ""); e == nil || *e != want {
			t.Errorf("%s at protocol %d: %+v, want %+v", tt.side, tt.got, e, want)
		}
	}
}
