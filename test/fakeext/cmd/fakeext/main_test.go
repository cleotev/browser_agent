package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakeext"
	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	frameWait = 10 * time.Second
	hostEnv   = "FAKEEXT_CMD_TEST_HOST"
	hostTool  = "host_started"

	bindScript = `{"browser_id":"browser-a","controls":{"bind_prompt":[{"events":[{"name":"bind_result","browser_id":"$browser_id","answer":"confirmed"}]}]}}`
)

var bindFrame = fmt.Sprintf(`{"v":%d,"id":"b1","client":"4242","type":"control","name":"bind_prompt","args":{"browser_id":"browser-a","label":"Work","profile_directory":"Profile 1","client_name":"claude-code","client_path":"/path"}}`, proto.ProtocolVersion)

var bin string

func TestMain(m *testing.M) {
	if mode := os.Getenv(hostEnv); mode != "" {
		os.Exit(hostMain(mode))
	}
	os.Exit(testMain(m))
}

// testMain builds fakeext once for the run. t.TempDir would end with the first
// test, so the directory is made here.
func testMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "fakeext-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if bin, err = repo.Build(dir, "./test/fakeext/cmd/fakeext"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// hostMain plays the host: it sends one request with its argv, then reads until
// stdin closes and exits with the code in mode. Mode "quit" exits at once.
func hostMain(mode string) int {
	env, err := proto.NewRequest("host-1", hostTool, map[string]any{"argv": os.Args[1:]})
	if err != nil {
		return 3
	}
	body, err := proto.Encode(env)
	if err != nil {
		return 3
	}
	if err := proto.WriteNative(os.Stdout, body); err != nil {
		return 3
	}
	if mode == "quit" {
		return 0
	}
	for {
		if _, err := proto.ReadNative(os.Stdin); err != nil {
			break
		}
	}
	code, err := strconv.Atoi(mode)
	if err != nil {
		return 3
	}
	return code
}

func writeFile(t *testing.T, name, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// child is a running fakeext on real pipes.
type child struct {
	t       *testing.T
	cmd     *exec.Cmd
	in, out *os.File
	stderr  bytes.Buffer
}

func startChild(t *testing.T, args ...string) *child {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &child{t: t, cmd: exec.Command(bin, args...), in: inW, out: outR}
	c.cmd.Stdin, c.cmd.Stdout, c.cmd.Stderr = inR, outW, &c.stderr
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	inR.Close()
	outW.Close()
	t.Cleanup(func() {
		c.in.Close()
		c.out.Close()
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	})
	return c
}

func (c *child) next() proto.Envelope {
	c.t.Helper()
	if err := c.out.SetReadDeadline(time.Now().Add(frameWait)); err != nil {
		c.t.Fatal(err)
	}
	raw, err := proto.ReadNative(c.out)
	if err != nil {
		c.t.Fatalf("read: %v; stderr: %s", err, c.stderr.String())
	}
	env, err := proto.Decode(raw)
	if err != nil {
		c.t.Fatal(err)
	}
	return env
}

func (c *child) send(body string) {
	c.t.Helper()
	if _, err := c.in.Write(proto.AppendNative(nil, []byte(body))); err != nil {
		c.t.Fatal(err)
	}
}

// exitCode waits for the child and returns its exit code.
func exitCode(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode()
	case <-time.After(frameWait):
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("fakeext did not exit")
		return -1
	}
}

// runOnce runs fakeext to its end with no input and returns its code and stderr.
func runOnce(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return exitCode(t, cmd), stderr.String()
}

func recordLines(t *testing.T, path string) []map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []map[string]json.RawMessage
	for text := range bytes.Lines(data) {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(text, &m); err != nil {
			t.Fatalf("line %q: %v", text, err)
		}
		lines = append(lines, m)
	}
	return lines
}

// T-C1
func TestStdioBindPromptOnPipes(t *testing.T) {
	c := startChild(t, "--script", writeFile(t, "script.json", bindScript))
	hello := c.next()
	if hello.Name != proto.EventHello || hello.BrowserID != "browser-a" {
		t.Fatalf("hello = %+v", hello)
	}
	c.send(bindFrame)
	resp := c.next()
	if resp.Type != proto.TypeResponse || resp.ID != "b1" || resp.Client != "4242" || resp.OK == nil || !*resp.OK {
		t.Errorf("response = %+v", resp)
	}
	ev := c.next()
	if ev.Name != proto.EventBindResult || ev.BrowserID != "browser-a" || ev.Answer != proto.AnswerConfirmed {
		t.Errorf("event = %+v", ev)
	}
}

// T-C2
func TestRecordFile(t *testing.T) {
	record := filepath.Join(t.TempDir(), "record.jsonl")
	c := startChild(t, "--script", writeFile(t, "script.json", bindScript), "--record", record)
	c.next()
	c.send(bindFrame)
	c.send("not json")
	c.next()
	c.next()
	c.in.Close()
	if code := exitCode(t, c.cmd); code != 0 {
		t.Fatalf("exit %d: %s", code, c.stderr.String())
	}

	lines := recordLines(t, record)
	if len(lines) != 2 {
		t.Fatalf("lines = %v", lines)
	}
	for i, line := range lines {
		if got := string(line["seq"]); got != strconv.Itoa(i+1) {
			t.Errorf("line %d: seq = %s", i, got)
		}
		if got := string(line["link"]); got != "1" {
			t.Errorf("line %d: link = %s", i, got)
		}
		var ts time.Time
		if err := json.Unmarshal(line["time"], &ts); err != nil {
			t.Errorf("line %d: time: %v", i, err)
		}
	}
	env, err := proto.Decode(lines[0]["message"])
	if err != nil {
		t.Fatal(err)
	}
	if env.Name != proto.ControlBindPrompt || env.ID != "b1" {
		t.Errorf("message = %+v", env)
	}
	if got := string(lines[1]["bad"]); got != `"not json"` {
		t.Errorf("bad = %s", got)
	}
	if _, ok := lines[1]["message"]; ok {
		t.Error("bad line has message")
	}
}

// T-C3
func TestHostMode(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("host exits", func(t *testing.T) {
		record := filepath.Join(t.TempDir(), "record.jsonl")
		t.Setenv(hostEnv, "quit")
		code, stderr := runOnce(t, "--record", record, "--", self)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		lines := recordLines(t, record)
		if len(lines) != 1 {
			t.Fatalf("lines = %v", lines)
		}
		env, err := proto.Decode(lines[0]["message"])
		if err != nil {
			t.Fatal(err)
		}
		origin, err := json.Marshal(fakeext.DefaultOrigin)
		if err != nil {
			t.Fatal(err)
		}
		if env.Tool != hostTool || !bytes.Contains(env.Args, origin) {
			t.Errorf("message = %+v, args %s", env, env.Args)
		}
	})

	t.Run("host args", func(t *testing.T) {
		record := filepath.Join(t.TempDir(), "record.jsonl")
		t.Setenv(hostEnv, "quit")
		if code, stderr := runOnce(t, "--record", record, "--", self, "chrome-extension://x/"); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if got := string(recordLines(t, record)[0]["message"]); !strings.Contains(got, `"chrome-extension://x/"`) {
			t.Errorf("message = %s", got)
		}
	})

	t.Run("sigterm ends the link", func(t *testing.T) {
		for _, tt := range []struct {
			host string
			want int
		}{{"0", 0}, {"5", 1}} {
			t.Run("host exit "+tt.host, func(t *testing.T) {
				record := filepath.Join(t.TempDir(), "record.jsonl")
				t.Setenv(hostEnv, tt.host)
				cmd := exec.Command(bin, "--record", record, "--", self)
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				// The record line proves that the host runs and fakeext has its
				// signal handler: main sets it before the link opens.
				deadline := time.Now().Add(frameWait)
				for {
					if data, err := os.ReadFile(record); err == nil && len(data) > 0 {
						break
					}
					if time.Now().After(deadline) {
						_ = cmd.Process.Kill()
						_ = cmd.Wait()
						t.Fatal("no record line")
					}
					time.Sleep(10 * time.Millisecond)
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
				if code := exitCode(t, cmd); code != tt.want {
					t.Errorf("exit %d, want %d", code, tt.want)
				}
			})
		}
	})
}

// T-C4
func TestBadScriptExit2(t *testing.T) {
	for _, script := range []string{`{"nope":1}`, `{"tools":{"browser_launch":[{}]}}`} {
		code, stderr := runOnce(t, "--script", writeFile(t, "script.json", script))
		if code != 2 || stderr == "" {
			t.Errorf("%s: exit %d, stderr %q", script, code, stderr)
		}
	}
	if code, _ := runOnce(t, "--script", filepath.Join(t.TempDir(), "absent.json")); code != 2 {
		t.Errorf("missing script: exit %d", code)
	}
	if code, _ := runOnce(t, "--nope"); code != 2 {
		t.Errorf("bad flag: exit %d", code)
	}
	// A Go panic also exits 2, so the code alone does not prove the usage path.
	for _, args := range [][]string{{"stray"}, {"--results", t.TempDir(), "stray"}, {"--"}, {"--results", t.TempDir(), "--"}} {
		code, stderr := runOnce(t, args...)
		if code != 2 || !strings.Contains(stderr, "usage: fakeext") || strings.Contains(stderr, "panic") {
			t.Errorf("host with no -- %q: exit %d, stderr %q", args, code, stderr)
		}
	}
}

// T-C5
func TestMissingResultsExit2(t *testing.T) {
	code, stderr := runOnce(t, "--results", filepath.Join(t.TempDir(), "absent"))
	if code != 2 || !strings.Contains(stderr, "absent") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// T-C6
func TestStdinCloseExit0(t *testing.T) {
	c := startChild(t)
	c.next()
	c.in.Close()
	if code := exitCode(t, c.cmd); code != 0 {
		t.Errorf("exit %d: %s", code, c.stderr.String())
	}
}

func TestTruncatedFrameExit1(t *testing.T) {
	c := startChild(t)
	c.next()
	if _, err := c.in.Write(fmt.Appendf(proto.AppendNative(nil, []byte("{}"))[:4], "x")); err != nil {
		t.Fatal(err)
	}
	c.in.Close()
	if code := exitCode(t, c.cmd); code != 1 {
		t.Errorf("exit %d: %s", code, c.stderr.String())
	}
}
