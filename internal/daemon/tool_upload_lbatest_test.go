//go:build darwin && lbatest

package daemon

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/uploads"
)

// The file and the call of the ## Chain of issue 404: a file of 20 bytes in the folder docs
// of a test home, and a call with only tab_id, ref, and path.
const (
	uploadText = "LBA-UPLOAD note.txt\n"
	uploadArgs = `{"tab_id":12,"ref":"e7","path":"~/docs/note.txt"}`
)

// uploadGrant is the prompt Q5 of the extension (spec 17.5, file_upload, item 6).
var uploadGrant = proto.Grant{Kind: proto.PromptProtected, Rules: []string{proto.RuleFileUpload}, Source: proto.SourceBuiltin, Site: "127.0.0.1:8765"}

// uploadOpts returns options whose quiet_ms is 1500, the value that forward adds.
func uploadOpts() daemonOpts { return daemonOpts{settings: config.Settings{QuietMS: 1500}} }

// uploadHome makes a test home with docs/note.txt and makes the path check of file_upload
// use it (uploads.SetHomeForTest). Call it before the daemon starts, so its restore runs after the stop of the
// daemon. It returns the home and the resolved path of the file.
func uploadHome(t *testing.T) (home, resolved string) {
	t.Helper()
	home = t.TempDir()
	t.Cleanup(uploads.SetHomeForTest(home))
	return home, writeUpload(t, filepath.Join(home, "docs"))
}

// writeUpload writes note.txt with uploadText in dir and returns its resolved path.
func writeUpload(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte(uploadText), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// jsonText returns the JSON text of s.
func jsonText(t *testing.T, s string) string {
	t.Helper()
	raw, err := proto.EncodeValue(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// uploadHostArgs returns the args of the request file_upload, in key order: the resolved
// path, quiet_ms, the ref, shown, the size of uploadText, and the tab.
func uploadHostArgs(t *testing.T, path, shown string) string {
	t.Helper()
	return `{"path":` + jsonText(t, path) + `,"quiet_ms":1500,"ref":"e7","shown":` + jsonText(t, shown) + `,"size":20,"tab_id":12}`
}

// wantUploaded fails unless block is a success with the header of the fixture and the file
// of uploadText.
func wantUploaded(t *testing.T, block map[string]any) {
	t.Helper()
	wantSuccess(t, block)
	wantNoPromptKeys(t, block)
	if page, _ := block["page"].(map[string]any); block["tab_id"] != float64(12) || page["url"] != "http://127.0.0.1:8765/m4/upload.html" || page["title"] != "LBA m4 upload" {
		t.Errorf("header = %v %v", block["tab_id"], block["page"])
	}
	if file, _ := at(block["result"], "file"); !reflect.DeepEqual(file, map[string]any{"name": "note.txt", "size": float64(20)}) {
		t.Errorf("result = %v, want the file note.txt of 20 bytes", block["result"])
	}
}

// wantNoPath fails if a text holds one of parts: a refusal names no path and no file name.
func wantNoPath(t *testing.T, texts []string, parts ...string) {
	t.Helper()
	for _, s := range texts {
		for _, part := range parts {
			if strings.Contains(s, part) {
				t.Errorf("the text %q holds %q", s, part)
			}
		}
	}
}

// TestChainFileUploadReachesHost is the hop test of the ## Chain of issue 404, daemon side
// (T10-P1). An MCP file_upload with only tab_id, ref, and a path with ~/ reaches the host as
// one request whose args are exactly the resolved path, quiet_ms, the ref, shown with ~/ for
// the test home, the size of the file, and the tab, so a daemon that drops or does not
// resolve path, or drops shown or size, fails. The answer with the prompt Q5 sends no line
// before the answer of the person, and after allow the same args leave with a new id. The
// start line has path as the client gave it (D15), and the end line has the rule
// file_upload, the answer once, the source, the site, and the CDP list. A file outside the
// home has shown equal to path.
func TestChainFileUploadReachesHost(t *testing.T) {
	t.Run("home", func(t *testing.T) {
		_, resolved := uploadHome(t)
		h, cs := startMCPDaemon(t, uploadOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, toolFileUpload, uploadArgs)
		want := uploadHostArgs(t, resolved, "~/docs/note.txt")
		first := f.nextToolArgs(t, toolFileUpload, want)
		f.sendPrompt(t, first.ID, "p1", uploadGrant)
		time.Sleep(promptQuiet)
		h.wantNoLines(t, f)

		f.promptResult(t, "p1", proto.AnswerAllow, nil)
		second := f.nextToolArgs(t, toolFileUpload, want)
		if second.ID == first.ID {
			t.Errorf("the second request has the id %s of the first", second.ID)
		}
		cdp := []string{"DOM.describeNode", "DOM.setFileInputFiles"}
		f.sendInnerCDP(t, second.ID, string(fixtureFile(t, "results", "file_upload.json")), cdp)
		wantUploaded(t, mcpBlock(t, ch))
		h.wantNoLines(t, f)

		start, end := wantPair(t, toolFileUpload)
		if !reflect.DeepEqual(start["args"], decodeJSON(t, uploadArgs)) {
			t.Errorf("start args = %v, want the args of the client", start["args"])
		}
		wantEnd(t, end, "ok", cdp)
		if rules, _ := end["rules"].([]any); len(rules) != 1 || rules[0] != proto.RuleFileUpload {
			t.Errorf("rules = %v", end["rules"])
		}
		if end["answer"] != proto.ChoiceOnce || end["source"] != string(proto.SourceBuiltin) || end["site"] != uploadGrant.Site {
			t.Errorf("end line = %v", end)
		}
	})
	t.Run("outside", func(t *testing.T) {
		uploadHome(t)
		resolved := writeUpload(t, t.TempDir())
		h, cs := startMCPDaemon(t, uploadOpts())
		f := h.connect(t, "b1")
		ch := mcpSend(t.Context(), cs, toolFileUpload, `{"tab_id":12,"ref":"e7","path":`+jsonText(t, resolved)+`}`)
		f.sendFixture(t, f.nextToolArgs(t, toolFileUpload, uploadHostArgs(t, resolved, resolved)).ID, toolFileUpload)
		wantUploaded(t, mcpBlock(t, ch))
		h.wantNoLines(t, f)
	})
}

// TestFileUploadPathBlocked is CC3, daemon side (T14): a path in a refused folder, also one
// that does not exist, gets path_blocked with the source builtin and the texts of spec 17.5,
// Error codes, and no line leaves the daemon, so no prompt opens. The start line has path as
// the client gave it, and the end line has the code, the cdp list null, and no prompt key.
// The default secrets file, by its absolute path, gets the same. No text names the path.
func TestFileUploadPathBlocked(t *testing.T) {
	uploadHome(t)
	h, cs := startMCPDaemon(t, uploadOpts())
	f := h.connect(t, "b1")
	wantBlocked := func(path string) {
		t.Helper()
		block := mcpCall(t, cs, toolFileUpload, `{"tab_id":12,"ref":"e7","path":`+jsonText(t, path)+`}`)
		wantRefusal(t, block, proto.CodePathBlocked, proto.SourceBuiltin)
		if block["message"] != "LBA does not upload files from this folder." || block["fix"] != "Choose a file outside the folders of keys, passwords, and LBA." {
			t.Errorf("block = %v, want the texts of path_blocked", block)
		}
		wantNoPath(t, []string{block["message"].(string), block["fix"].(string)}, "lba-gate-absent", "accounts.md", ".ssh", "config")
		h.wantNoLines(t, f)
		_, end := wantLastPair(t, toolFileUpload)
		wantEnd(t, end, proto.CodePathBlocked, nil)
		for _, key := range []string{"rules", "answer", "source", "site"} {
			if _, has := end[key]; has {
				t.Errorf("the end line has %s: %v", key, end)
			}
		}
	}

	wantBlocked("~/.ssh/lba-gate-absent")
	start, _ := wantPair(t, toolFileUpload)
	if !reflect.DeepEqual(start["args"], decodeJSON(t, `{"tab_id":12,"ref":"e7","path":"~/.ssh/lba-gate-absent"}`)) {
		t.Errorf("start args = %v, want the args of the client", start["args"])
	}
	wantBlocked(filepath.Join(h.root, "config", "accounts.md"))
}

// TestFileUploadBadArgs is UC18 and criteria 4 and 5 of issue 404: an empty path, a path of
// 1,025 characters, and a path with a NUL byte get bad_args from checkArgs, and no path gets
// the required text. A path of 1,024 characters passes checkArgs and gets the not-a-file text
// from the path check, as a folder does, and a relative path gets its own text. No text names
// the path, and no line leaves the daemon. The fourth identical refused path gets
// repeated_failure: the loop breaker counts a refusal of the path check.
func TestFileUploadBadArgs(t *testing.T) {
	home, _ := uploadHome(t)
	h, cs := startMCPDaemon(t, uploadOpts())
	f := h.connect(t, "b1")
	const (
		formMessage = "path must be an absolute path of 1 to 1024 characters, or a path that starts with ~/"
		formFix     = "Set path to an absolute path of 1 to 1024 characters, or a path that starts with ~/."
		relMessage  = "path must be an absolute path, or a path that starts with ~/"
		relFix      = "Set path to an absolute path, or to a path that starts with ~/."
		fileMessage = "path is not a file."
		fileFix     = "Set path to a file that exists, not to a folder."
	)
	call := func(path string) string { return `{"tab_id":12,"ref":"e7","path":` + path + `}` }
	var texts []string
	wantText := func(args, message, fix string) {
		t.Helper()
		block := mcpCall(t, cs, toolFileUpload, args)
		wantRefusal(t, block, proto.CodeBadArgs, proto.SourceBuiltin)
		wantBlockText(t, block, message, fix)
		texts = append(texts, block["message"].(string), block["fix"].(string))
	}
	wantText(call(`""`), formMessage, formFix)
	wantText(call(path1025), formMessage, formFix)
	wantText(call(`"/a\u0000b"`), formMessage, formFix)
	wantText(`{"tab_id":12,"ref":"e7"}`, "path is required", "Add path: an absolute path of 1 to 1024 characters, or a path that starts with ~/.")
	wantText(call(path1024), fileMessage, fileFix)
	wantText(call(`"rel/note.txt"`), relMessage, relFix)
	wantText(call(`"~/docs"`), fileMessage, fileFix)
	h.wantNoLines(t, f)
	wantNoPath(t, texts, "note.txt", "docs", home)

	const blocked = `{"tab_id":12,"ref":"e7","path":"~/.ssh/lba-gate-absent"}`
	for range loopLimit {
		wantRefusal(t, mcpCall(t, cs, toolFileUpload, blocked), proto.CodePathBlocked, proto.SourceBuiltin)
	}
	wantRefusal(t, mcpCall(t, cs, toolFileUpload, blocked), proto.CodeRepeatedFailure, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}

// TestFileUploadBlockedTab: the override of file_upload sends its request through forward,
// so through callTab. A tab in the blocked set gets debugger_detached for a good path, and
// no line leaves the daemon.
func TestFileUploadBlockedTab(t *testing.T) {
	uploadHome(t)
	h, cs := startMCPDaemon(t, uploadOpts())
	f := h.connect(t, "b1")
	f.detach(t, h, 12)
	h.waitBlocked(t, f, 12)
	wantRefusal(t, mcpCall(t, cs, toolFileUpload, uploadArgs), proto.CodeDebuggerDetached, proto.SourceBuiltin)
	h.wantNoLines(t, f)
}
