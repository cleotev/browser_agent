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

// timing holds the waits of a Chrome run with a debug pipe.
type timing struct {
	Reply time.Duration // One CDP reply.
	Ready time.Duration // chrome.developerPrivate, the worker target, or chrome.debugger in the worker to appear.
	Load  time.Duration // The result of the reload of the extension.
	Close time.Duration // The exit after Browser.close.
	Poll  time.Duration // Between two checks of a condition.
}

// defaultTiming holds the waits of the spike. Load bounded the result of Load
// unpacked there, and it now bounds the reload.
var defaultTiming = timing{
	Reply: 20 * time.Second,
	Ready: 20 * time.Second,
	Load:  15 * time.Second,
	Close: 15 * time.Second,
	Poll:  100 * time.Millisecond,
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

// sameKeyFlag makes a flagged run encrypt the hashes of the tracked preferences with
// the key of a normal start. With --user-data-dir, Chrome 158 uses a key bound to the
// data folder (prefix v11), and a normal start uses the default key (prefix v10). The
// normal start cannot check the v11 hashes, so it resets each tracked preference that
// has a value: the extensions of the setup run and developer mode. test/gate/README.md
// has the live runs under Chrome 158 and the tracked preferences (#196). An older
// Chrome ignores a feature name that it does not know (from general knowledge).
// Chrome keeps only the last --disable-features of an argv (from general knowledge,
// unverified), so put any other feature to disable in this one flag.
const sameKeyFlag = "--disable-features=KeychainKeyProviderUserDataDirProtection"

// pipeArgs returns the argv of a flagged run. These flags stay in test code. The
// lba binary never uses them.
func pipeArgs(data, profile string) []string {
	args := []string{"--user-data-dir=" + data, "--remote-debugging-pipe", "--enable-unsafe-extension-debugging",
		sameKeyFlag}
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
	raw, err := p.cdp.Call(limit, session, "Runtime.evaluate",
		map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true})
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
func (p *pipeRun) evalValue(limit time.Duration, session, expression string) (string, error) {
	value, exception, err := p.evaluate(limit, session, expression)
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

// apiProbe gives "object" once the worker has chrome.debugger. It does not throw with
// no chrome: globalThis is always there, and ?. stops at a missing chrome (#165).
const apiProbe = "typeof globalThis.chrome?.debugger"

// waitValue evaluates expression in a session until it gives want, up to the Ready
// limit. A failed call means not yet: it can land during a navigation, or before the
// worker has its API. Only an ended client, by a closed pipe or a bad message, ends
// the wait early. Each call has the time that is left, but at least one poll step, so
// a late reply cannot stretch the wait by more than that. An error at the limit names
// the last answer.
func (p *pipeRun) waitValue(session, what, expression, want string) error {
	h, t := p.h, p.h.timing
	deadline := h.clock.Now().Add(t.Ready)
	var last string
	err := h.poll(t.Ready, what, func() (bool, error) {
		limit := min(t.Reply, max(deadline.Sub(h.clock.Now()), t.Poll))
		got, err := p.evalValue(limit, session, expression)
		if err != nil {
			if p.cdp.failed() {
				return false, err
			}
			last = err.Error()
			return false, nil
		}
		last = fmt.Sprintf("%q", got)
		return got == want, nil
	})
	if err == nil || p.cdp.failed() {
		return err
	}
	return fmt.Errorf("%w; last answer: %s", err, last)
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
	// NoSeed leaves the count of the session restore bar as Chrome wrote it, so the
	// next start can show that bar. The gate seeds, and only the bar study does not.
	NoSeed bool
}

// Setup runs the setup run of spec 17.1: it loads the extension so that it stays in
// the scratch profile after Chrome ends. Setup returns the extension ID.
func (h *Harness) Setup(o SetupOptions) (string, error) {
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
	if o.NoSeed {
		h.logf("note: no seed, so the bar of the session restore can hide the debugger bar")
		return id, nil
	}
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
	if err := p.loadUnpacked(ext, id); err != nil {
		return err
	}
	if _, err := p.findWorker(p.h.timing.Ready, id); err != nil {
		return err
	}
	return writeExtInfo(p.h.l, extInfo{ID: id})
}

// loadUnpacked loads the extension with no file panel. The CDP command
// Extensions.loadUnpacked alone lasts for one session: Chrome marks that load and
// drops it at the next start. A reload through chrome.developerPrivate loads the
// folder again as a plain unpacked extension, so it lasts. The file panel of Load
// unpacked wrote to the preferences of the real Chrome, which test/gate/README.md
// has under The real preferences file.
func (p *pipeRun) loadUnpacked(ext, id string) error {
	t := p.h.timing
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
	err = p.waitValue(session, "no chrome.developerPrivate on the extensions page", "typeof chrome.developerPrivate", "object")
	if err != nil {
		return err
	}
	// A restart loads an unpacked extension only in developer mode.
	_, err = p.evalValue(t.Reply, session, "chrome.developerPrivate.updateProfileConfiguration({inDeveloperMode:true})")
	if err != nil {
		return err
	}
	// After the page exists, so that both land in the profile of the page.
	raw, err = p.cdp.Call(t.Reply, "", "Extensions.loadUnpacked", map[string]any{"path": ext})
	if err != nil {
		return fmt.Errorf("scratch: Extensions.loadUnpacked: %w", err)
	}
	var loaded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &loaded); err != nil || loaded.ID == "" {
		return fmt.Errorf("scratch: Extensions.loadUnpacked reply: %s", raw)
	}
	if loaded.ID != id {
		return fmt.Errorf("scratch: Extensions.loadUnpacked loaded %s, the manifest key gives %s", loaded.ID, id)
	}
	// populateErrorForUnpacked makes the call wait for the load, and a failed load
	// comes back as a value.
	result, err := p.evalValue(t.Load, session, fmt.Sprintf(
		"chrome.developerPrivate.reload(%q,{failQuietly:true,populateErrorForUnpacked:true})"+
			".then(e=>e?JSON.stringify(e):'ok',e=>String(e))", id))
	if err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("scratch: reload of the extension failed: %s", result)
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
