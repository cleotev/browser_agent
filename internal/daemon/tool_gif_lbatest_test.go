//go:build darwin && lbatest

package daemon

import (
	"encoding/base64"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

// gifPage is the page of each inner result of record_gif in these tests.
const gifPage = `{"untrusted":true,"url":"http://127.0.0.1:8765/m4/steps.html","title":"LBA m4 steps"}`

// gifName is the name form of a GIF file: <UTC time>-tab12.gif.
var gifName = regexp.MustCompile(`^\d{8}T\d{6}Z-tab12\.gif$`)

// gifOpts returns options with dev_tools on, so the list has record_gif.
func gifOpts() daemonOpts { return daemonOpts{settings: config.Settings{DevTools: true}} }

// stopInner returns the inner result of a stop with these frames, each a JSON value.
func stopInner(frames []string, skipped int) string {
	return `{"tab_id":12,"page":` + gifPage + `,"result":{"frames":[` + strings.Join(frames, ",") + `],"skipped":` + strconv.Itoa(skipped) + `}}`
}

// quoted returns the base64 string of each frame as a JSON string.
func quoted(frames ...[]byte) []string {
	var out []string
	for _, f := range frames {
		out = append(out, `"`+base64.StdEncoding.EncodeToString(f)+`"`)
	}
	return out
}

// nextRecordGIF reads the record_gif request of op and fails unless its args are exactly
// the tab and op of the call, with no inner.
func (f *fakeHost) nextRecordGIF(t *testing.T, op string) proto.Envelope {
	t.Helper()
	req := f.nextTool(t, toolRecordGIF)
	if req.Inner != nil {
		t.Errorf("the record_gif request has inner: %+v", req)
	}
	if want := `{"op":"` + op + `","tab_id":12}`; string(req.Args) != want {
		t.Errorf("args = %s, want %s", req.Args, want)
	}
	return req
}

// recordingsDir returns the folder of the GIF files of the current root.
func recordingsDir(t *testing.T) string {
	t.Helper()
	dir, err := paths.RecordingsDir()
	if err != nil {
		t.Fatalf("recordings folder: %v", err)
	}
	return dir
}

// TestChainRecordGIFStopWritesGIF is the hop test of the ## Chain of issue 415, with the
// criteria of the file and of the audit lines. An MCP stop sends one record_gif request
// with only tab_id and op. Its answer has 3 JPEG frames, and the GIF on disk has 3 images
// in their order, each shown for 1 second, played once, with mode 0600 in a folder with
// mode 0700. The MCP result has the header of the page and exactly path, frames, and
// skipped, and no output holds a frame.
func TestChainRecordGIFStopWritesGIF(t *testing.T) {
	h, cs := startMCPDaemon(t, gifOpts())
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"stop"}`)
	req := f.nextRecordGIF(t, "stop")
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	frames := quoted(solidJPEG(t, colors[0], 16, 16), solidJPEG(t, colors[1], 16, 16), solidJPEG(t, colors[2], 16, 16))
	cdp := []string{"Page.getLayoutMetrics", "Page.captureScreenshot"}
	f.sendInnerCDP(t, req.ID, stopInner(frames, 1), cdp)
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatal(r.err)
	}
	block := blockOf(t, r.res)
	wantSuccess(t, block)
	h.wantNoLines(t, f)

	result, _ := block["result"].(map[string]any)
	path, _ := result["path"].(string)
	if want := map[string]any{"path": path, "frames": float64(3), "skipped": float64(1)}; !reflect.DeepEqual(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
	if page, _ := block["page"].(map[string]any); block["tab_id"] != float64(12) || page["url"] != "http://127.0.0.1:8765/m4/steps.html" || page["title"] != "LBA m4 steps" {
		t.Errorf("header = %v %v", block["tab_id"], block["page"])
	}
	dir := recordingsDir(t)
	if filepath.Dir(path) != dir || !gifName.MatchString(filepath.Base(path)) {
		t.Fatalf("path = %s, want <time>-tab12.gif in %s", path, dir)
	}
	wantMode(t, path, 0o600)
	wantMode(t, dir, 0o700)
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	g, err := gif.DecodeAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 || !reflect.DeepEqual(g.Delay, []int{100, 100, 100}) || g.LoopCount != -1 {
		t.Fatalf("%d images, delays %v, loop count %d", len(g.Image), g.Delay, g.LoopCount)
	}
	for i, img := range g.Image {
		wantColor(t, i, img.At(0, 0), colors[i])
	}

	start, end := wantPair(t, toolRecordGIF)
	if !reflect.DeepEqual(start["args"], decodeJSON(t, `{"op":"stop","tab_id":12}`)) {
		t.Errorf("start args = %v", start["args"])
	}
	wantEnd(t, end, "ok", cdp)
	var values []string
	for _, q := range frames {
		values = append(values, strings.Trim(q, `"`))
	}
	wantNone(t, h, values, textOf(r))
}

// TestRecordGIFStopNoFrames: a stop with 0 frames makes no folder and no file, and its
// result has no path.
func TestRecordGIFStopNoFrames(t *testing.T) {
	h, cs := startMCPDaemon(t, gifOpts())
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"stop"}`)
	f.sendInner(t, f.nextRecordGIF(t, "stop").ID, stopInner(nil, 2))
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	if want := map[string]any{"frames": float64(0), "skipped": float64(2)}; !reflect.DeepEqual(block["result"], want) {
		t.Errorf("result = %v, want %v", block["result"], want)
	}
	if !fileGone(t, recordingsDir(t)) {
		t.Error("the recordings folder exists")
	}
}

// TestRecordGIFStartPromptWaits: a start whose answer has ok false and a site prompt waits
// for prompt_result through sendWithPrompt (AM48). No request leaves before the answer,
// after allow the same request leaves with a new id, and its answer is the result.
func TestRecordGIFStartPromptWaits(t *testing.T) {
	h, cs := startMCPDaemon(t, gifOpts())
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"start"}`)
	first := f.nextRecordGIF(t, "start")
	f.sendPrompt(t, first.ID, "p1", siteGrant)
	time.Sleep(promptQuiet)
	h.wantNoLines(t, f)

	f.promptResult(t, "p1", proto.AnswerAllow, nil)
	second := f.nextRecordGIF(t, "start")
	if second.ID == first.ID {
		t.Errorf("the second request has the id %s of the first", second.ID)
	}
	f.sendFixture(t, second.ID, "record_gif_start")
	block := mcpBlock(t, ch)
	wantSuccess(t, block)
	if want := map[string]any{"recording": true}; !reflect.DeepEqual(block["result"], want) {
		t.Errorf("result = %v, want %v", block["result"], want)
	}
	_, end := wantPair(t, toolRecordGIF)
	if rules, _ := end["rules"].([]any); len(rules) != 1 || rules[0] != proto.RuleSite {
		t.Errorf("rules = %v", end["rules"])
	}
}

// TestRecordGIFBlockedTab: the override sends both ops through forward, which uses
// callTab, so a tab in the blocked set gets debugger_detached and no line leaves. A
// refusal uses up the block, so the tab leaves the debugger again before each op.
func TestRecordGIFBlockedTab(t *testing.T) {
	h, cs := startMCPDaemon(t, gifOpts())
	f := h.connect(t, "b1")
	for _, op := range []string{"start", "stop"} {
		f.detach(t, h, 12)
		h.waitBlocked(t, f, 12)
		wantRefusal(t, mcpCall(t, cs, toolRecordGIF, `{"tab_id":12,"op":"`+op+`"}`), proto.CodeDebuggerDetached, proto.SourceBuiltin)
		h.wantNoLines(t, f)
	}
}

// TestRecordGIFBadArgs is UC18: no op, and an op that is not start or stop, each get
// bad_args with the exact text, and the fourth identical bad call gets repeated_failure.
// No line leaves.
func TestRecordGIFBadArgs(t *testing.T) {
	h, cs := startMCPDaemon(t, gifOpts())
	f := h.connect(t, "b1")
	wantText := func(block map[string]any, message, fix string) {
		t.Helper()
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, message, fix)
	}
	wantText(mcpCall(t, cs, toolRecordGIF, `{"tab_id":12}`), "op is required", "Add op: one of start, stop.")
	const pause = `{"tab_id":12,"op":"pause"}`
	for range loopLimit {
		wantText(mcpCall(t, cs, toolRecordGIF, pause), "op must be one of start, stop", "Set op to one of start, stop.")
	}
	wantRefusal(t, mcpCall(t, cs, toolRecordGIF, pause), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestRecordGIFStopBounds: 200 frames give a GIF of 200 images. 201 frames, a frame that
// is not a JPEG, a frame that is not base64, frames null, and the form of start for a
// stop are each a bad response, and make no folder.
func TestRecordGIFStopBounds(t *testing.T) {
	frame := quoted(solidJPEG(t, color.White, 8, 8))[0]
	repeat := func(n int) []string {
		frames := make([]string, n)
		for i := range frames {
			frames[i] = frame
		}
		return frames
	}
	t.Run("200 frames", func(t *testing.T) {
		h, cs := startMCPDaemon(t, gifOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"stop"}`)
		f.sendInner(t, f.nextRecordGIF(t, "stop").ID, stopInner(repeat(maxGIFFrames), 0))
		block := mcpBlock(t, ch)
		wantSuccess(t, block)
		path, _ := block["result"].(map[string]any)["path"].(string)
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if g, err := gif.DecodeAll(file); err != nil || len(g.Image) != maxGIFFrames {
			t.Errorf("the GIF has %d images, %v", len(g.Image), err)
		}
	})
	for _, tt := range []struct{ name, inner string }{
		{"201 frames", stopInner(repeat(maxGIFFrames+1), 0)},
		{"not a JPEG", stopInner(append(repeat(2), quoted([]byte("not a JPEG"))...), 0)},
		{"not base64", stopInner([]string{frame, `"%%%"`}, 0)},
		{"frames null", `{"tab_id":12,"page":` + gifPage + `,"result":{"frames":null,"skipped":0}}`},
		{"the form of start", string(fixtureFile(t, "results", "record_gif_start.json"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, cs := startMCPDaemon(t, gifOpts())
			f := h.connect(t, "b1")
			ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"stop"}`)
			f.sendInner(t, f.nextRecordGIF(t, "stop").ID, tt.inner)
			block := mcpBlock(t, ch)
			wantRefusal(t, block, proto.CodeCDPError, proto.SourceBuiltin)
			if block["message"] != badResponse().Message {
				t.Errorf("message = %v", block["message"])
			}
			if !fileGone(t, recordingsDir(t)) {
				t.Error("the recordings folder exists")
			}
		})
	}
}

// TestRecordGIFWriteFails: when the recordings folder cannot be made, a stop gets
// cdp_error with the source builtin and the texts of the write failure, and no path. The
// daemon log has the cause.
func TestRecordGIFWriteFails(t *testing.T) {
	opts := gifOpts()
	opts.before = func(root string) {
		state := filepath.Join(root, "state")
		if err := os.Mkdir(state, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "recordings"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h, cs := startMCPDaemon(t, opts)
	f := h.connect(t, "b1")
	ch := mcpSend(t.Context(), cs, toolRecordGIF, `{"tab_id":12,"op":"stop"}`)
	f.sendInner(t, f.nextRecordGIF(t, "stop").ID, stopInner(quoted(solidJPEG(t, color.White, 8, 8)), 0))
	r := mcpWait(t, ch)
	if r.err != nil {
		t.Fatal(r.err)
	}
	block := blockOf(t, r.res)
	wantRefusal(t, block, proto.CodeCDPError, proto.SourceBuiltin)
	if want := gifWriteFailed(); block["message"] != want.Message || block["fix"] != want.Fix {
		t.Errorf("block = %v, want %q and %q", block, want.Message, want.Fix)
	}
	if strings.Contains(textOf(r), `"path"`) || strings.Contains(textOf(r), h.root) {
		t.Errorf("the failure names a path: %s", textOf(r))
	}
	waitUntil(t, "the log line", func() bool { return strings.Contains(h.stderr.String(), "lba mcp: record_gif: ") })
}
