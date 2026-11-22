//go:build lbatest

// Command fakechrome stands in for Chrome in the tests of the gate harness. Its
// argv must stay what the harness sent, so the environment sets its behaviour:
//
//	FAKECHROME_MODE    ok, nolock, exit-early, stale-lock, ignore-term, hang-cdp,
//	                   load-error, wrong-id, reload-error, no-worker, navigating,
//	                   late-api, no-api, api-close, native, or handoff. The default
//	                   is ok. In navigating, the first page evaluate fails. In
//	                   load-error, Extensions.loadUnpacked fails. In wrong-id, it
//	                   loads another ID. In reload-error, the reload gives a load
//	                   error. In late-api, the first probe for chrome.debugger fails
//	                   and the second gives undefined. In no-api, each probe gives
//	                   undefined. In api-close, the first probe closes the pipe. In
//	                   handoff, it prints the line of a Chrome that hands off to the
//	                   lock holder and exits 7, before it touches the lock.
//	FAKECHROME_LOG     A file for one JSON line for each event.
//	FAKECHROME_TTL     A Go duration. It exits after this, so a failed test leaves
//	                   nothing behind. The default is 60s.
//	FAKECHROME_EXT_ID  The extension ID in the worker target and in the reply of
//	                   Extensions.loadUnpacked.
//	FAKECHROME_LOCK_DELAY  A Go duration to wait before the lock is written.
//
// The data folder comes from --user-data-dir or CFFIXED_USER_HOME. The mode native
// starts the host in NativeMessagingHosts and tells it what the stub worker would
// say. A closed debug pipe does not end the program, so a teardown test cannot pass
// through the pipe alone.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/gate/internal/gatetest"
)

const (
	defaultTTL = 60 * time.Second
	stalePID   = 2147483646 // Above any real pid, so it is never alive.
	pipeFlag   = "--remote-debugging-pipe"
	// cancelFile tells the mode native that Cancel was pressed.
	cancelFile = "cancel-pressed"
)

type entry = gatetest.Entry

func logEntry(e entry) {
	path := os.Getenv("FAKECHROME_LOG")
	if path == "" {
		return
	}
	e.PID = os.Getpid()
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(data, '\n'))
}

// dataDir returns the data folder of this run.
func dataDir(args []string) string {
	for _, arg := range args {
		if v, ok := strings.CutPrefix(arg, "--user-data-dir="); ok {
			return v
		}
	}
	if h := os.Getenv("CFFIXED_USER_HOME"); h != "" {
		return filepath.Join(h, "Library", "Application Support", "Google", "Chrome")
	}
	return ""
}

func main() {
	mode := os.Getenv("FAKECHROME_MODE")
	if mode == "" {
		mode = "ok"
	}
	args := os.Args[1:]
	data := dataDir(args)
	logEntry(entry{Event: "start", Argv: args, Env: map[string]string{
		"CFFIXED_USER_HOME":    os.Getenv("CFFIXED_USER_HOME"),
		"LBA_TEST_ROOT":        os.Getenv("LBA_TEST_ROOT"),
		"LBA_TEST_CHROME_HOME": os.Getenv("LBA_TEST_CHROME_HOME"),
	}})

	if mode == "exit-early" {
		os.Exit(1)
	}
	if mode == "handoff" {
		fmt.Println("Opening in existing browser session.")
		os.Exit(7)
	}
	term := make(chan os.Signal, 1)
	if mode == "ignore-term" {
		signal.Ignore(syscall.SIGTERM)
	} else {
		signal.Notify(term, syscall.SIGTERM)
	}

	if d, err := time.ParseDuration(os.Getenv("FAKECHROME_LOCK_DELAY")); err == nil {
		select {
		case <-term:
			return
		case <-time.After(d):
		}
	}
	lock := filepath.Join(data, "SingletonLock")
	owned := false
	switch mode {
	case "nolock":
	case "stale-lock":
		if data != "" {
			_ = os.Symlink(fmt.Sprintf("host-%d", stalePID), lock)
		}
	default:
		if data != "" {
			os.Remove(lock) // Chrome takes over the stale lock of a dead process.
			owned = os.Symlink(fmt.Sprintf("host-%d", os.Getpid()), lock) == nil
		}
	}

	closed := make(chan struct{}, 1)
	if slices.Contains(args, pipeFlag) {
		go serve(mode, closed)
	} else if mode == "native" {
		go runHost(data)
	}

	ttl := defaultTTL
	if d, err := time.ParseDuration(os.Getenv("FAKECHROME_TTL")); err == nil {
		ttl = d
	}
	select {
	case <-term:
		logEntry(entry{Event: "sigterm"})
	case <-closed:
		logEntry(entry{Event: "browser-close"})
	case <-time.After(ttl):
		logEntry(entry{Event: "ttl"})
	}
	if owned {
		os.Remove(lock)
	}
}

// serve answers CDP on fds 3 and 4.
func serve(mode string, closed chan<- struct{}) {
	in := bufio.NewReader(os.NewFile(3, "cdp-in"))
	out := os.NewFile(4, "cdp-out")
	send := func(msg map[string]any) {
		if data, err := json.Marshal(msg); err == nil {
			out.Write(append(data, 0))
		}
	}
	reply := func(id int, result any) { send(map[string]any{"id": id, "result": result}) }
	fail := func(id int, message string) {
		send(map[string]any{"id": id, "error": map[string]any{"code": -32000, "message": message}})
	}
	send(map[string]any{"method": "Target.targetCreated", "params": map[string]any{}})
	navigating := mode == "navigating"
	probes := 0 // The evaluates of the probe for chrome.debugger.
	for {
		raw, err := in.ReadBytes(0)
		if err != nil {
			return
		}
		var msg struct {
			ID        int    `json:"id"`
			SessionID string `json:"sessionId"`
			Method    string `json:"method"`
			Params    struct {
				Expression string `json:"expression"`
				TargetID   string `json:"targetId"`
				Path       string `json:"path"`
			} `json:"params"`
		}
		if err := json.Unmarshal(raw[:len(raw)-1], &msg); err != nil {
			return
		}
		logEntry(entry{Event: "cdp", Method: msg.Method, Session: msg.SessionID, Expr: msg.Params.Expression,
			Path: msg.Params.Path})
		if mode == "hang-cdp" {
			continue
		}
		switch msg.Method {
		case "Target.createTarget":
			reply(msg.ID, map[string]any{"targetId": "page-1"})
		case "Target.attachToTarget":
			reply(msg.ID, map[string]any{"sessionId": "session-" + msg.Params.TargetID})
		case "Target.getTargets":
			reply(msg.ID, map[string]any{"targetInfos": targets(mode)})
		case "Extensions.loadUnpacked":
			switch mode {
			case "load-error":
				fail(msg.ID, "Manifest file is invalid: bad manifest")
			case "wrong-id":
				reply(msg.ID, map[string]any{"id": "pppppppppppppppppppppppppppppppp"})
			default:
				reply(msg.ID, map[string]any{"id": os.Getenv("FAKECHROME_EXT_ID")})
			}
		case "Runtime.evaluate":
			if navigating {
				navigating = false
				fail(msg.ID, "Inspected target navigated or closed")
				continue
			}
			// The probe of scratch debug, by its exact text, so a snippet that holds it is
			// still a snippet.
			if msg.Params.Expression == "typeof globalThis.chrome?.debugger" {
				probes++
				if mode == "api-close" {
					out.Close()
					return
				}
				if mode == "late-api" && probes == 1 {
					fail(msg.ID, "fake: no context yet")
					continue
				}
				api := "object"
				if mode == "no-api" || (mode == "late-api" && probes == 2) {
					api = "undefined"
				}
				reply(msg.ID, map[string]any{"result": map[string]any{"value": api}})
				continue
			}
			reply(msg.ID, evaluate(mode, msg.Params.Expression))
		case "Browser.close":
			reply(msg.ID, map[string]any{})
			closed <- struct{}{}
			return
		default:
			reply(msg.ID, map[string]any{})
		}
	}
}

func targets(mode string) []map[string]string {
	list := []map[string]string{{"targetId": "page-1", "type": "page", "url": "chrome://extensions/"}}
	if mode != "no-worker" {
		list = append(list, map[string]string{"targetId": "worker-1", "type": "service_worker",
			"url": "chrome-extension://" + os.Getenv("FAKECHROME_EXT_ID") + "/worker.js"})
	}
	return list
}

func evaluate(mode, expression string) map[string]any {
	value := func(v any) map[string]any { return map[string]any{"result": map[string]any{"value": v}} }
	switch {
	case strings.Contains(expression, "typeof chrome.developerPrivate"):
		return value("object")
	case strings.Contains(expression, "developerPrivate.reload"):
		if mode == "reload-error" {
			return value(`{"error":"bad manifest","path":"/x","retryGuid":"g"}`)
		}
		return value("ok")
	case strings.Contains(expression, "FAKE_THROW"):
		return map[string]any{"result": map[string]any{}, "exceptionDetails": map[string]any{
			"text": "Uncaught", "exception": map[string]any{"description": "Error: fake"}}}
	}
	return value(expression)
}

// runHost does what Chrome and the stub worker do in a proof run: it starts the
// host from its registration file and sends the worker's messages.
func runHost(data string) {
	files, err := filepath.Glob(filepath.Join(data, "NativeMessagingHosts", "*.json"))
	if err != nil || len(files) == 0 {
		return
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		return
	}
	var m struct {
		Path    string   `json:"path"`
		Origins []string `json:"allowed_origins"`
	}
	if json.Unmarshal(raw, &m) != nil || len(m.Origins) == 0 {
		return
	}
	cmd := exec.Command(m.Path, m.Origins[0])
	stdin, err := cmd.StdinPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	send := func(text string) {
		body, _ := json.Marshal(map[string]string{"m": text})
		_ = proto.WriteNative(stdin, body)
	}
	send("startup by onStartup")
	send("attached")
	for {
		if _, err := os.Stat(filepath.Join(data, cancelFile)); err == nil {
			send("detach:canceled_by_user")
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
