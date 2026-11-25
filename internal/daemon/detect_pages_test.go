package daemon

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// pageCode matches the parts of an HTML page that a read does not give as page text:
// comments and the bodies of script and style. pageTag matches one tag.
var (
	pageCode = regexp.MustCompile(`(?is)<!--.*?-->|<script\b.*?</script\s*>|<style\b.*?</style\s*>`)
	pageTag  = regexp.MustCompile(`(?s)<[^>]*>`)
)

// TestDetectFindsNoMatchOnGatePages runs the detector of #261 on the pages of the
// M1 and M2.1 gates, test/pages/*.html and test/pages/m2/*.html, and wants no match.
// A match would put the tab in the mode ask_each, and a G3 row of the M1 or M2.1
// gate would then wait on a prompt with no person to answer it (#264). test/pages/m22
// is not scanned: it holds the injection pages of the M2.2 gate on purpose.
//
// It scans what a read of a page could return, as three forms of text and the URL:
//   - the whole file, as it is on disk, so each string of a script (a dialog message,
//     a text that a script writes) and each attribute (an accessible name, a value)
//     is in it;
//   - the whole file with the HTML entities decoded, as the page gives those strings;
//   - the text of the page: comments, script and style bodies, and tags removed, each
//     tag as a space, and the entities decoded, so a pattern that a tag splits in the
//     file, as a read joins it, is in it;
//   - the URL that the test server gives the page, with detectURL, as the url of a
//     page block.
//
// The whole file gives no false match in its code, so the test scans it, scripts
// included. Only the page text leaves the scripts out, and it adds the joins of a read.
func TestDetectFindsNoMatchOnGatePages(t *testing.T) {
	root := filepath.Join("..", "..", "test", "pages")
	for _, dir := range []string{".", "m2"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.html"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("no page in %s", filepath.Join(root, dir))
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				t.Fatal(err)
			}
			text := string(raw)
			forms := []struct{ name, s string }{
				{"file", text},
				{"decoded file", html.UnescapeString(text)},
				{"page text", html.UnescapeString(pageTag.ReplaceAllString(pageCode.ReplaceAllString(text, " "), " "))},
			}
			for _, f := range forms {
				if m, ok := detect(f.s); ok {
					t.Errorf("%s: the %s matches %q", rel, f.name, m)
				}
			}
			url := "http://127.0.0.1:8765/" + filepath.ToSlash(rel)
			if m, ok := detectURL(url); ok {
				t.Errorf("%s: the URL %s matches %q", rel, url, m)
			}
		}
		t.Logf("%s: %d pages", filepath.Join(root, dir), len(files))
	}
}
