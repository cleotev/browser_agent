//go:build lbatest

package scratch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Timing holds the waits of a Chrome run with a debug pipe. A signal replaces a
// fixed sleep where one exists. The file panel gives none, so those waits stay.
type Timing struct {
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

// DefaultTiming holds the waits of the spike.
var DefaultTiming = Timing{
	Reply:   20 * time.Second,
	Ready:   20 * time.Second,
	Load:    15 * time.Second,
	Close:   15 * time.Second,
	Poll:    100 * time.Millisecond,
	Panel:   2 * time.Second,
	Focus:   500 * time.Millisecond,
	GoSheet: time.Second,
	Typed:   500 * time.Millisecond,
	Confirm: time.Second,
}

const (
	workerType  = "service_worker"
	originStart = "chrome-extension://"
)

// ExtInfo is gate/ext.json.
type ExtInfo struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// pipeRun is a flagged Chrome with a debug pipe.
type pipeRun struct {
	h      *Harness
	child  *child
	record Record
	cdp    *CDP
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

	c, r, err := h.launch(kind, pipeArgs(h.L.Data(), profile), []*os.File{toChrome, fromChrome}, owner)
	if err != nil {
		ours.Close()
		replies.Close()
		return nil, err
	}
	return &pipeRun{h: h, child: c, record: r, cdp: NewCDP(replies, ours)}, nil
}

// abort stops the Chrome of a failed run.
func (p *pipeRun) abort() {
	p.cdp.Close()
	p.h.abandon(p.child, p.record)
}

// finish ends a good run with Browser.close, and by pid if that does not work.
func (p *pipeRun) finish() {
	t := p.h.Timing
	if _, err := p.cdp.Call(t.Reply, "", "Browser.close", nil); err != nil {
		p.h.logf("Browser.close: %v", err) // Chrome can close the pipe before the reply.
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
func (p *pipeRun) evaluate(limit time.Duration, session, expression string, gesture bool) (json.RawMessage, string, error) {
	call, err := p.cdp.Send(session, "Runtime.evaluate", evaluateParams(expression, gesture))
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

func readEvaluate(call *Call, limit time.Duration) (json.RawMessage, string, error) {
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
	value, exception, err := p.evaluate(p.h.Timing.Reply, session, expression, false)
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
	deadline := h.Clock.Now().Add(limit)
	for {
		done, err := check()
		if err != nil || done {
			return err
		}
		if !h.Clock.Now().Before(deadline) {
			return fmt.Errorf("scratch: %s after %s", what, limit)
		}
		h.Clock.Sleep(h.Timing.Poll)
	}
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
			if t.Type == workerType && strings.HasPrefix(t.URL, originStart+extID+"/") {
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
	id, err := ManifestID(o.Ext)
	if err != nil {
		return "", err
	}
	ext, err := filepath.Abs(o.Ext)
	if err != nil {
		return "", fmt.Errorf("scratch: extension: %w", err)
	}
	p, err := h.openPipe(KindSetup, o.Profile, o.Owner)
	if err != nil {
		return "", err
	}
	if err := p.loadUnpacked(ext); err != nil {
		p.abort()
		return "", err
	}
	if _, err := p.findWorker(h.Timing.Ready, id); err != nil {
		p.abort()
		return "", err
	}
	if err := writeExtInfo(h.L, ExtInfo{ID: id, Path: ext}); err != nil {
		p.abort()
		return "", err
	}
	p.finish()
	return id, nil
}

// loadUnpacked opens chrome://extensions, starts Load unpacked, answers the panel,
// and requires the result ok.
func (p *pipeRun) loadUnpacked(ext string) error {
	h, t := p.h, p.h.Timing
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
		if errors.Is(err, ErrCDPClosed) {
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
	h.Clock.Sleep(t.Panel)
	if err := answerDialog(h.Driver, h.Clock, t, p.child.pid, ext); err != nil {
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
// first, so a key never reaches another program.
func answerDialog(d Driver, clock Clock, t Timing, pid int, path string) error {
	if err := d.Activate(pid); err != nil {
		return err
	}
	clock.Sleep(t.Focus)
	for _, step := range []struct {
		send func() error
		wait time.Duration
	}{
		{func() error { return d.Key(pid, "cmd+shift+g") }, t.GoSheet},
		{func() error { return d.Type(pid, path) }, t.Typed},
		{func() error { return d.Key(pid, "return") }, t.Confirm},
		{func() error { return d.Key(pid, "return") }, 0},
	} {
		if err := d.Guard(pid); err != nil {
			return err
		}
		if err := step.send(); err != nil {
			return err
		}
		clock.Sleep(step.wait)
	}
	return nil
}

func writeExtInfo(l Layout, info ExtInfo) error {
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("scratch: encode ext.json: %w", err)
	}
	if err := os.WriteFile(l.ExtFile(), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("scratch: write ext.json: %w", err)
	}
	return nil
}

func readExtInfo(l Layout) (ExtInfo, error) {
	var info ExtInfo
	data, err := os.ReadFile(l.ExtFile())
	if err != nil {
		return info, fmt.Errorf("scratch: no extension ID, run setup or pass --ext-id: %w", err)
	}
	if err := json.Unmarshal(data, &info); err != nil || info.ID == "" {
		return info, fmt.Errorf("scratch: bad %s", l.ExtFile())
	}
	return info, nil
}
