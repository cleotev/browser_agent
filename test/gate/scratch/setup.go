//go:build lbatest

package scratch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleotev/browser_agent/internal/install"
	"github.com/cleotev/browser_agent/internal/proto"
)

// timing holds the waits of a Chrome run with a debug pipe. A signal replaces a
// fixed sleep where one exists. The file panel gives none, so those waits stay.
type timing struct {
	Reply   time.Duration // One CDP reply.
	Ready   time.Duration // chrome.developerPrivate or the worker target to appear.
	Load    time.Duration // The result of Load unpacked after the last key.
	Close   time.Duration // The exit after Browser.close.
	Poll    time.Duration // Between two checks of a condition.
	Panel   time.Duration // The file panel to open.
	Focus   time.Duration // Activation to take effect.
	GoSheet time.Duration // The go-to-folder sheet to open.
	Typed   time.Duration // The sheet to take the typed path.
	Confirm time.Duration // Between the two return keys.
}

// defaultTiming holds the waits of the spike. Typed is longer: test/gate/README.md
// has why under Key delivery.
var defaultTiming = timing{
	Reply:   20 * time.Second,
	Ready:   20 * time.Second,
	Load:    15 * time.Second,
	Close:   15 * time.Second,
	Poll:    100 * time.Millisecond,
	Panel:   2 * time.Second,
	Focus:   500 * time.Millisecond,
	GoSheet: time.Second,
	Typed:   time.Second,
	Confirm: time.Second,
}

const workerType = "service_worker"

// origin returns the origin of an extension.
func origin(id string) string { return install.OriginPrefix + id + "/" }

// extInfo is gate/ext.json.
type extInfo struct {
	ID string `json:"id"`
}

// pipeRun is a flagged Chrome with a debug pipe.
type pipeRun struct {
	h     *Harness
	child *child
	cdp   *cdpClient
}

// pipeArgs returns the argv of a flagged run. These flags stay in test code. The
// lba binary never uses them.
func pipeArgs(data, profile string) []string {
	args := []string{"--user-data-dir=" + data, "--remote-debugging-pipe", "--enable-unsafe-extension-debugging"}
	if profile != "" {
		args = append(args, "--profile-directory="+profile)
	}
	return append(args, "about:blank")
}

// openPipe starts a flagged Chrome. Chrome reads fd 3 and writes fd 4.
func (h *Harness) openPipe(kind, profile string, owner int) (*pipeRun, error) {
	if err := checkProfile(profile); err != nil {
		return nil, err
	}
	toChrome, ours, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("scratch: pipe: %w", err)
	}
	defer toChrome.Close()
	replies, fromChrome, err := os.Pipe()
	if err != nil {
		ours.Close()
		return nil, fmt.Errorf("scratch: pipe: %w", err)
	}
	defer fromChrome.Close()

	c, err := h.launch(kind, pipeArgs(h.l.Data(), profile), []*os.File{toChrome, fromChrome}, owner)
	if err != nil {
		ours.Close()
		replies.Close()
		return nil, err
	}
	return &pipeRun{h: h, child: c, cdp: newCDPClient(replies, ours)}, nil
}

// abort stops the Chrome of a failed run.
func (p *pipeRun) abort() {
	p.cdp.Close()
	p.h.abandon(p.child)
}

// finish ends a good run with Browser.close, and by pid if that does not work.
func (p *pipeRun) finish() {
	t := p.h.timing
	if _, err := p.cdp.Call(t.Reply, "", "Browser.close", nil); err != nil {
		p.h.logf("%v", err) // Chrome can close the pipe before the reply.
	}
	select {
	case <-p.child.exited:
	case <-time.After(t.Close):
		p.h.logf("pid %d is alive after Browser.close, stopping it", p.child.pid)
	}
	p.abort()
}

// evaluate runs expression in a session and returns the JSON value, the text of an
// exception if it threw, and any transport error.
func (p *pipeRun) evaluate(limit time.Duration, session, expression string) (json.RawMessage, string, error) {
	call, err := p.cdp.Send(session, "Runtime.evaluate", evaluateParams(expression, false))
	if err != nil {
		return nil, "", err
	}
	return readEvaluate(call, limit)
}

func evaluateParams(expression string, gesture bool) map[string]any {
	params := map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true}
	if gesture {
		params["userGesture"] = true
	}
	return params
}

func readEvaluate(call *cdpCall, limit time.Duration) (json.RawMessage, string, error) {
	raw, err := call.Wait(limit)
	if err != nil {
		return nil, "", err
	}
	var reply struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, "", fmt.Errorf("scratch: Runtime.evaluate reply: %w", err)
	}
	if e := reply.Exception; e != nil {
		text := e.Exception.Description
		if text == "" {
			text = e.Text
		}
		return nil, text, nil
	}
	return reply.Result.Value, "", nil
}

// evalValue is evaluate for a call that must not throw. It returns "" for a value
// that is not a string.
func (p *pipeRun) evalValue(session, expression string) (string, error) {
	value, exception, err := p.evaluate(p.h.timing.Reply, session, expression)
	if err != nil {
		return "", err
	}
	if exception != "" {
		return "", fmt.Errorf("scratch: %s threw: %s", expression, exception)
	}
	var text string
	if json.Unmarshal(value, &text) != nil {
		return "", nil
	}
	return text, nil
}

// poll runs check until it reports done, up to limit. A check error ends it.
func (h *Harness) poll(limit time.Duration, what string, check func() (bool, error)) error {
	var err error
	settled := h.waitUntil(limit, func() bool {
		var done bool
		done, err = check()
		return done || err != nil
	})
	if !settled {
		return fmt.Errorf("scratch: %s after %s", what, limit)
	}
	return err
}

// attach attaches to a target and returns the session.
func (p *pipeRun) attach(limit time.Duration, target string) (string, error) {
	raw, err := p.cdp.Call(limit, "", "Target.attachToTarget",
		map[string]any{"targetId": target, "flatten": true})
	if err != nil {
		return "", err
	}
	var reply struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.SessionID == "" {
		return "", fmt.Errorf("scratch: Target.attachToTarget reply: %s", raw)
	}
	return reply.SessionID, nil
}

// findWorker polls for the worker target of the extension and returns its id.
func (p *pipeRun) findWorker(limit time.Duration, extID string) (string, error) {
	var target string
	err := p.h.poll(limit, "no worker target for "+extID, func() (bool, error) {
		raw, err := p.cdp.Call(limit, "", "Target.getTargets", nil)
		if err != nil {
			return false, err
		}
		var reply struct {
			Targets []struct {
				ID   string `json:"targetId"`
				Type string `json:"type"`
				URL  string `json:"url"`
			} `json:"targetInfos"`
		}
		if err := json.Unmarshal(raw, &reply); err != nil {
			return false, fmt.Errorf("scratch: Target.getTargets reply: %w", err)
		}
		for _, t := range reply.Targets {
			if t.Type == workerType && strings.HasPrefix(t.URL, origin(extID)) {
				target = t.ID
				return true, nil
			}
		}
		return false, nil
	})
	return target, err
}

// SetupOptions are the arguments of Setup.
type SetupOptions struct {
	Ext     string // The unpacked extension folder.
	Profile string
	Owner   int
}

// Setup runs the setup run of spec 17.1: it loads the extension through Load
// unpacked and answers the file dialog, so the extension stays in the scratch
// profile after Chrome ends. The CDP call Extensions.loadUnpacked does not do that:
// its load lasts for one session. Setup returns the extension ID.
func (h *Harness) Setup(o SetupOptions) (string, error) {
	if h.Driver == nil {
		return "", errors.New("scratch: setup needs uidrive")
	}
	id, err := manifestID(o.Ext)
	if err != nil {
		return "", err
	}
	ext, err := filepath.Abs(o.Ext)
	if err != nil {
		return "", fmt.Errorf("scratch: extension: %w", err)
	}
	p, err := h.openPipe(kindSetup, o.Profile, o.Owner)
	if err != nil {
		return "", err
	}
	if err := p.install(ext, id); err != nil {
		p.abort()
		return "", err
	}
	p.finish()
	if err := h.seedProfile(o.Profile); err != nil {
		return "", err
	}
	return id, nil
}

// sessionRestoreShown is kSessionRestoreInfoBarMaxTimesToShow of Chromium. At this
// count Chrome stops showing its bar "Continue where you left off".
const sessionRestoreShown = 3

// seedProfile sets the count of that bar in the Preferences of a profile, with no
// Chrome running. While that bar shows, the window shows no debugger bar, so a press
// of Cancel finds no button: test/gate/README.md has the live runs under Debugger bar.
// It runs after the setup run and not in prepare: in the one live run with the same
// value in a new profile, the stub worker saw no runtime.onStartup. That run does not
// show that the value caused it.
func (h *Harness) seedProfile(profile string) error {
	if profile == "" { // A flagged run with no profile flag uses this one on a new home.
		profile = DefaultProfile
	}
	path := filepath.Join(h.l.Data(), profile, "Preferences")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		// A profile with only this value is what the live run above had, so write none.
		h.logf("note: no %s, so the bar of the session restore can hide the debugger bar", path)
		return nil
	}
	if err != nil {
		return fmt.Errorf("scratch: read preferences: %w", err)
	}
	prefs, err := decodePrefs(data)
	if err != nil {
		return fmt.Errorf("scratch: read %s: %w", path, err)
	}
	browser, ok := prefs["browser"].(map[string]any)
	if !ok {
		browser = map[string]any{}
		prefs["browser"] = browser
	}
	browser["session_restore_infobar_times_shown"] = sessionRestoreShown
	data, err = proto.EncodeValue(prefs) // It keeps &, <, and > as Chrome wrote them.
	if err != nil {
		return fmt.Errorf("scratch: encode preferences: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("scratch: write preferences: %w", err)
	}
	return nil
}

// decodePrefs reads a Preferences file. A large integer keeps its digits.
func decodePrefs(data []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var prefs map[string]any
	if err := decoder.Decode(&prefs); err != nil {
		return nil, err
	}
	if prefs == nil { // The JSON value null decodes with no error.
		return nil, errors.New("not an object")
	}
	return prefs, nil
}

// install is the part of Setup with a Chrome running.
func (p *pipeRun) install(ext, id string) error {
	if err := p.loadUnpacked(ext); err != nil {
		return err
	}
	if _, err := p.findWorker(p.h.timing.Ready, id); err != nil {
		return err
	}
	return writeExtInfo(p.h.l, extInfo{ID: id})
}

// loadUnpacked opens chrome://extensions, starts Load unpacked, answers the panel,
// and requires the result ok.
func (p *pipeRun) loadUnpacked(ext string) error {
	h, t := p.h, p.h.timing
	raw, err := p.cdp.Call(t.Reply, "", "Target.createTarget", map[string]any{"url": "chrome://extensions"})
	if err != nil {
		return err
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.TargetID == "" {
		return fmt.Errorf("scratch: Target.createTarget reply: %s", raw)
	}
	session, err := p.attach(t.Reply, created.TargetID)
	if err != nil {
		return err
	}
	err = h.poll(t.Ready, "no chrome.developerPrivate on the extensions page", func() (bool, error) {
		kind, err := p.evalValue(session, "typeof chrome.developerPrivate")
		if errors.Is(err, errCDPClosed) {
			return false, err
		}
		// A call can land during the navigation and fail. Only the limit ends that.
		return err == nil && kind == "object", nil
	})
	if err != nil {
		return err
	}
	_, err = p.evalValue(session, "chrome.developerPrivate.updateProfileConfiguration({inDeveloperMode:true})")
	if err != nil {
		return err
	}
	// The reply comes only after the panel closes, so the call stays open during
	// the keys.
	load, err := p.cdp.Send(session, "Runtime.evaluate", evaluateParams(
		"chrome.developerPrivate.loadUnpacked({failQuietly:true}).then(()=>'ok',e=>String(e))", true))
	if err != nil {
		return err
	}
	h.clock.Sleep(t.Panel)
	if err := answerDialog(h.Driver, h.clock, t, p.child.pid, ext); err != nil {
		return err
	}
	value, exception, err := readEvaluate(load, t.Load)
	if err != nil {
		return err
	}
	var result string
	if exception != "" || json.Unmarshal(value, &result) != nil || result != "ok" {
		return fmt.Errorf("scratch: load unpacked failed: %s%s", value, exception)
	}
	return nil
}

// answerDialog gives the panel the folder path. Each step checks the front pid
// first. A key has no target, so a change of focus just after a guard can send it
// to another program. test/gate/README.md has this under Key delivery.
func answerDialog(d driver, clock clock, t timing, pid int, path string) error {
	if err := d.activate(pid); err != nil {
		return err
	}
	clock.Sleep(t.Focus)
	for _, step := range []struct {
		send func() error
		wait time.Duration
	}{
		{func() error { return d.key(pid, "cmd+shift+g") }, t.GoSheet},
		{func() error { return d.typeText(pid, path) }, t.Typed},
		{func() error { return d.key(pid, "return") }, t.Confirm},
		{func() error { return d.key(pid, "return") }, 0},
	} {
		if err := d.guard(pid); err != nil {
			return err
		}
		if err := step.send(); err != nil {
			return err
		}
		clock.Sleep(step.wait)
	}
	return nil
}

func writeExtInfo(l Layout, info extInfo) error {
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("scratch: encode ext.json: %w", err)
	}
	if err := os.WriteFile(l.extFile(), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("scratch: write ext.json: %w", err)
	}
	return nil
}

func readExtInfo(l Layout) (extInfo, error) {
	var info extInfo
	data, err := os.ReadFile(l.extFile())
	if err != nil {
		return info, fmt.Errorf("scratch: no extension ID, run setup or pass --ext-id: %w", err)
	}
	if err := json.Unmarshal(data, &info); err != nil || info.ID == "" {
		return info, fmt.Errorf("scratch: bad %s", l.extFile())
	}
	return info, nil
}
