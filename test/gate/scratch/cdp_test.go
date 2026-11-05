//go:build lbatest

package scratch

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

const cdpLimit = 2 * time.Second

// cdpPair returns a client and the two pipe ends of the far side.
func cdpPair(t *testing.T) (c *cdpClient, fromClient, toClient *os.File) {
	t.Helper()
	clientRead, farWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	farRead, clientWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c = newCDPClient(clientRead, clientWrite)
	t.Cleanup(func() {
		c.Close()
		farRead.Close()
		farWrite.Close()
	})
	return c, farRead, farWrite
}

func write(t *testing.T, f *os.File, text string) {
	t.Helper()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func TestCDPFramingSplitReads(t *testing.T) {
	c, _, far := cdpPair(t)
	one, err := c.Send("", "One", nil)
	if err != nil {
		t.Fatal(err)
	}
	two, err := c.Send("s1", "Two", map[string]any{"a": 1})
	if err != nil {
		t.Fatal(err)
	}
	// One read holds part of a frame, and the next holds the rest and a full frame.
	write(t, far, `{"id":1,"res`)
	time.Sleep(10 * time.Millisecond)
	write(t, far, `ult":{"n":1}}`+"\x00"+`{"id":2,"result":{"n":2}}`+"\x00")
	for want, call := range map[string]*cdpCall{`{"n":1}`: one, `{"n":2}`: two} {
		got, err := call.Wait(cdpLimit)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("result = %s, want %s", got, want)
		}
	}
}

func TestCDPWireFormat(t *testing.T) {
	c, near, _ := cdpPair(t)
	if _, err := c.Send("s1", "Run", map[string]any{"a": 1}); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, err := near.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if buf[n-1] != 0 {
		t.Fatalf("frame has no NUL: %q", buf[:n])
	}
	var msg struct {
		ID        int            `json:"id"`
		SessionID string         `json:"sessionId"`
		Method    string         `json:"method"`
		Params    map[string]int `json:"params"`
	}
	if err := json.Unmarshal(buf[:n-1], &msg); err != nil {
		t.Fatal(err)
	}
	if msg.ID != 1 || msg.SessionID != "s1" || msg.Method != "Run" || msg.Params["a"] != 1 {
		t.Errorf("msg = %+v", msg)
	}
}

func TestCDPSkipsEvents(t *testing.T) {
	c, _, far := cdpPair(t)
	call, err := c.Send("", "One", nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, far, `{"method":"Target.targetCreated","params":{}}`+"\x00"+`{"id":99,"result":{}}`+"\x00"+`{"id":1,"result":{"ok":true}}`+"\x00")
	got, err := call.Wait(cdpLimit)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"ok":true}` {
		t.Errorf("result = %s", got)
	}
}

func TestCDPErrorReply(t *testing.T) {
	c, _, far := cdpPair(t)
	call, err := c.Send("", "One", nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, far, `{"id":1,"error":{"code":-32000,"message":"nope"}}`+"\x00")
	if _, err := call.Wait(cdpLimit); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v", err)
	}
}

func TestCDPTimeout(t *testing.T) {
	c, _, _ := cdpPair(t)
	_, err := c.Call(10*time.Millisecond, "", "Slow", nil)
	if err == nil || !strings.Contains(err.Error(), "Slow") {
		t.Fatalf("err = %v", err)
	}
}

func TestCDPPipeClosed(t *testing.T) {
	c, _, far := cdpPair(t)
	call, err := c.Send("", "One", nil)
	if err != nil {
		t.Fatal(err)
	}
	far.Close()
	if _, err := call.Wait(cdpLimit); !errors.Is(err, errCDPClosed) {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.Send("", "Two", nil); !errors.Is(err, errCDPClosed) {
		t.Fatalf("err after close = %v", err)
	}
}

func TestCDPBadJSON(t *testing.T) {
	c, _, far := cdpPair(t)
	call, err := c.Send("", "One", nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, far, "{bad\x00")
	if _, err := call.Wait(cdpLimit); err == nil || !strings.Contains(err.Error(), "bad CDP message") {
		t.Fatalf("err = %v", err)
	}
}
