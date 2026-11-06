package main

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

const testTimeout = 10 * time.Second

// session runs the server on pipes in this process.
type session struct {
	t     *testing.T
	in    *io.PipeWriter
	lines chan string
	done  chan int
}

func start(t *testing.T, args ...string) *session {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := &session{t: t, in: inW, lines: make(chan string, 16), done: make(chan int, 1)}
	go func() {
		s.done <- run(args, inR, outW, io.Discard)
		outW.Close()
	}()
	go func() {
		defer close(s.lines)
		scan := bufio.NewScanner(outR)
		scan.Buffer(nil, 1<<20)
		for scan.Scan() {
			s.lines <- scan.Text()
		}
	}()
	t.Cleanup(func() { inW.Close() })
	return s
}

func (s *session) send(line string) {
	s.t.Helper()
	if _, err := io.WriteString(s.in, line+"\n"); err != nil {
		s.t.Fatalf("send: %v", err)
	}
}

func (s *session) recv() string {
	s.t.Helper()
	select {
	case line, ok := <-s.lines:
		if !ok {
			s.t.Fatal("server output ended")
		}
		return line
	case <-time.After(testTimeout):
		s.t.Fatal("no reply")
	}
	return ""
}

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

func (s *session) recvReply() reply {
	s.t.Helper()
	line := s.recv()
	var r reply
	if err := json.Unmarshal([]byte(line), &r); err != nil {
		s.t.Fatalf("reply %q: %v", line, err)
	}
	return r
}

func TestInitializeEchoesVersion(t *testing.T) { // T-F1
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2099-01-02","capabilities":{},"clientInfo":{"name":"c"}}}`)
	r := s.recvReply()
	var res struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Capabilities    json.RawMessage `json:"capabilities"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
		Instructions string `json:"instructions"`
	}
	if err := json.Unmarshal(r.Result, &res); err != nil {
		t.Fatal(err)
	}
	if res.ProtocolVersion != "2099-01-02" {
		t.Errorf("protocolVersion = %q", res.ProtocolVersion)
	}
	if len(res.Capabilities) == 0 || res.ServerInfo.Name == "" || res.Instructions == "" {
		t.Errorf("result lacks a field: %s", r.Result)
	}
}

func TestToolsList(t *testing.T) { // T-F2
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var res struct {
		Tools []struct {
			Name        string          `json:"name"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(s.recvReply().Result, &res); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, tool := range res.Tools {
		if len(tool.InputSchema) == 0 {
			t.Errorf("%s has no inputSchema", tool.Name)
		}
		got[tool.Name] = true
	}
	for _, want := range []string{"echo", "error", "slow", "hold", "die", "garbage", "big"} {
		if !got[want] {
			t.Errorf("tool %s missing", want)
		}
	}
}

func TestEchoTakesAnyArgs(t *testing.T) {
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"size":"big","ms":[1]}}}`)
	if r := s.recvReply(); r.Error != nil {
		t.Errorf("error code %d", r.Error.Code)
	}
}

func TestBigNegativeSize(t *testing.T) {
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"big","arguments":{"size":-1}}}`)
	if r := s.recvReply(); r.Error == nil || r.Error.Code != codeInvalidParams {
		t.Errorf("reply: %+v", r)
	}
}

func TestNotificationNoReply(t *testing.T) { // T-F3
	s := start(t)
	s.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	s.send(`{"jsonrpc":"2.0","method":"notifications/unknown"}`)
	s.send(`{"jsonrpc":"2.0","id":9,"method":"tools/list"}`)
	// The server works in order, so a reply to a notification would come first.
	if r := s.recvReply(); string(r.ID) != "9" {
		t.Fatalf("first reply has id %s, want 9", r.ID)
	}
}

func TestUnknownMethod(t *testing.T) { // T-F4
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":3,"method":"nope"}`)
	if r := s.recvReply(); r.Error == nil || r.Error.Code != codeMethodMissing {
		t.Fatalf("unknown method: %+v", r)
	}
	s.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`)
	if r := s.recvReply(); r.Error == nil || r.Error.Code != codeInvalidParams {
		t.Fatalf("unknown tool: %+v", r)
	}
}

func TestParseError(t *testing.T) { // T-F5
	s := start(t)
	s.send(`not json`)
	line := s.recv()
	if !strings.Contains(line, `"id": null`) {
		t.Errorf("line %q has no null id", line)
	}
	var r reply
	if err := json.Unmarshal([]byte(line), &r); err != nil {
		t.Fatal(err)
	}
	if r.Error == nil || r.Error.Code != codeParse {
		t.Fatalf("line %q is not a parse error", line)
	}
}

func TestEOFExits(t *testing.T) { // T-F6
	s := start(t)
	s.send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"slow","arguments":{"ms":600000}}}`)
	s.send(`{"jsonrpc":"2.0","id":6,"method":"tools/list"}`) // Proves the slow call was read.
	s.recvReply()
	if err := s.in.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-s.done:
		if code != 0 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(testTimeout):
		t.Fatal("server did not exit at EOF")
	}
}
