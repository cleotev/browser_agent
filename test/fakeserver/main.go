// Command fakeserver is a stub MCP server on stdio for the tests of test/probe.
// It speaks raw JSON lines and not the MCP SDK, because it must misbehave on
// command: hold a call, die in the middle of a line, or print garbage. Replies
// have a space after each colon, so a test can prove that a client keeps the
// bytes it received.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// JSON-RPC error codes.
const (
	codeParse         = -32700
	codeMethodMissing = -32601
	codeInvalidParams = -32602
)

const toolList = `{"tools": [` +
	`{"name": "echo", "description": "Report the session and the args.", "inputSchema": {"type": "object"}}, ` +
	`{"name": "error", "description": "Return isError true.", "inputSchema": {"type": "object"}}, ` +
	`{"name": "slow", "description": "Reply after ms.", "inputSchema": {"type": "object", "properties": {"ms": {"type": "integer"}}}}, ` +
	`{"name": "hold", "description": "Never reply.", "inputSchema": {"type": "object"}}, ` +
	`{"name": "die", "description": "Exit with code.", "inputSchema": {"type": "object", "properties": {"code": {"type": "integer"}, "partial": {"type": "boolean"}, "orphan": {"type": "boolean"}}}}, ` +
	`{"name": "garbage", "description": "Print a non-JSON line, then reply.", "inputSchema": {"type": "object"}}, ` +
	`{"name": "big", "description": "Return size bytes of text.", "inputSchema": {"type": "object", "properties": {"size": {"type": "integer"}}}}` +
	`]}`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// run serves stdin until EOF and returns the exit code: 0 at EOF, the die code
// after a die call, 1 on a line over the limit, and 2 on bad flags.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fakeserver", flag.ContinueOnError)
	fs.SetOutput(stderr)
	clientName := fs.String("client-name", "", "client name, reported by echo")
	ignoreEOF := fs.Bool("ignore-eof", false, "stay alive after stdin closes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "fakeserver: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	s := &server{clientFlag: *clientName, out: stdout, gone: make(chan struct{})}
	defer close(s.gone)
	lines := proto.NewLineReader(stdin)
	for {
		line, err := lines.ReadLine()
		switch {
		case err == nil:
			if code, exit := s.handle(line); exit {
				return code
			}
		case errors.Is(err, proto.ErrEmptyMessage):
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			if *ignoreEOF {
				time.Sleep(time.Hour)
			}
			return 0
		default:
			fmt.Fprintf(stderr, "fakeserver: read: %v\n", err)
			return 1
		}
	}
}

// server is the state of one session. Only the read loop touches the session
// fields. Replies on other goroutines go through write.
type server struct {
	clientFlag  string
	clientInfo  string
	initialized bool

	mu   sync.Mutex
	out  io.Writer
	gone chan struct{} // Closed when run returns.
}

// write sends one line in one Write, so a slow reply cannot split another line.
// A failed write means the client left, and EOF ends the session.
func (s *server) write(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = proto.WriteLine(s.out, []byte(line))
}

func (s *server) reply(id json.RawMessage, result string) {
	s.write(`{"jsonrpc": "2.0", "id": ` + string(id) + `, "result": ` + result + `}`)
}

func (s *server) fail(id json.RawMessage, code int, message string) {
	s.write(fmt.Sprintf(`{"jsonrpc": "2.0", "id": %s, "error": {"code": %d, "message": %s}}`, id, code, quote(message)))
}

func (s *server) text(id json.RawMessage, text string, isError bool) {
	s.reply(id, fmt.Sprintf(`{"content": [{"type": "text", "text": %s}], "isError": %t}`, quote(text), isError))
}

// handle serves one line. It reports true if the process must exit with code.
func (s *server) handle(line []byte) (code int, exit bool) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		s.fail(json.RawMessage("null"), codeParse, "parse error")
		return 0, false
	}
	if len(req.ID) == 0 {
		if req.Method == "notifications/initialized" {
			s.initialized = true
		}
		return 0, false
	}
	switch req.Method {
	case "initialize":
		s.initialize(req.ID, req.Params)
	case "tools/list":
		s.reply(req.ID, toolList)
	case "tools/call":
		return s.call(req.ID, req.Params)
	default:
		s.fail(req.ID, codeMethodMissing, "unknown method "+req.Method)
	}
	return 0, false
}

func (s *server) initialize(id, params json.RawMessage) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
		ClientInfo      struct {
			Name string `json:"name"`
		} `json:"clientInfo"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.fail(id, codeInvalidParams, "bad initialize params: "+err.Error())
		return
	}
	s.clientInfo = p.ClientInfo.Name
	s.reply(id, fmt.Sprintf(`{"protocolVersion": %s, "capabilities": {"tools": {}}, `+
		`"serverInfo": {"name": "fakeserver", "version": "0"}, "instructions": "Stub server for tests."}`,
		quote(p.ProtocolVersion)))
}

func (s *server) call(id, params json.RawMessage) (code int, exit bool) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.fail(id, codeInvalidParams, "bad call params: "+err.Error())
		return 0, false
	}
	if len(p.Arguments) == 0 {
		p.Arguments = json.RawMessage("{}")
	}

	switch p.Name {
	case "echo":
		// The args keep the bytes that arrived.
		s.text(id, fmt.Sprintf(`{"events": [], "client_info_name": %s, "client_name_flag": %s, "pid": %d, "initialized": %t, "args": %s}`,
			quote(s.clientInfo), quote(s.clientFlag), os.Getpid(), s.initialized, p.Arguments), false)
	case "error":
		s.text(id, "scripted error", true)
	case "slow":
		a, ok := s.args(id, p.Arguments)
		if !ok {
			break
		}
		go func() {
			select {
			case <-time.After(time.Duration(a.MS) * time.Millisecond):
				s.text(id, `{"events": [], "slept_ms": `+strconv.Itoa(a.MS)+`}`, false)
			case <-s.gone:
			}
		}()
	case "hold":
	case "die":
		a, ok := s.args(id, p.Arguments)
		if !ok {
			break
		}
		return s.die(id, a.Code, a.Partial, a.Orphan), true
	case "garbage":
		s.write("this line is not JSON")
		s.text(id, "after garbage", false)
	case "big":
		a, ok := s.args(id, p.Arguments)
		if !ok {
			break
		}
		if a.Size < 0 {
			s.fail(id, codeInvalidParams, "size is negative")
			break
		}
		s.text(id, strings.Repeat("x", a.Size), false)
	default:
		s.fail(id, codeInvalidParams, "unknown tool "+p.Name)
	}
	return 0, false
}

// toolArgs holds the args of the tools that read them.
type toolArgs struct {
	MS      int  `json:"ms"`
	Code    int  `json:"code"`
	Partial bool `json:"partial"`
	Orphan  bool `json:"orphan"`
	Size    int  `json:"size"`
}

// args decodes raw. A failure gets its reply here, and args reports false.
func (s *server) args(id, raw json.RawMessage) (toolArgs, bool) {
	var a toolArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		s.fail(id, codeInvalidParams, "bad arguments: "+err.Error())
		return a, false
	}
	return a, true
}

// die prepares the exit and returns its code. With orphan, a sleep process keeps
// stdout open after this process ends, as a browser launched by a daemon can.
func (s *server) die(id json.RawMessage, code int, partial, orphan bool) int {
	if orphan {
		child := exec.Command("sleep", "5")
		child.Stdout = s.out
		if err := child.Start(); err != nil {
			return 1
		}
		_ = child.Process.Release()
	}
	if partial {
		s.mu.Lock()
		defer s.mu.Unlock()
		_, _ = io.WriteString(s.out, `{"jsonrpc": "2.0", "id": `+string(id)+`, "res`)
	}
	return code
}

// quote returns s as a JSON string with no HTML escapes.
func quote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		panic(err) // A string always encodes.
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
