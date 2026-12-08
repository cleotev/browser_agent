package policy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/safefile"
)

// exampleFile is the sample file of issue 248, and exampleLists is its lists.
const (
	exampleFile = `# LBA policy

## Block
- example.com
- example.com/admin
- localhost:8080

## Ask names
- confirm booking

## Ask autocomplete
- cc-exp

## Ask paths
- subscribe

## Block categories
- financial

## Category financial
- mybank.example
`
	exampleLists = `{"block": [{"host": "example.com", "source": "user"}, {"host": "example.com", "path": "/admin", "source": "user"}, {"host": "localhost:8080", "source": "user"}],
 "names": [{"text": "confirm booking", "source": "user"}],
 "autocomplete": [{"value": "cc-exp", "source": "user"}],
 "paths": [{"segment": "subscribe", "source": "user"}],
 "block_categories": [{"category": "financial", "source": "user"}],
 "category_sites": [{"category": "financial", "site": "mybank.example", "source": "user"}]}`
)

// listsJSON returns lists as a decoded JSON value.
func listsJSON(t *testing.T, lists proto.Lists) any {
	t.Helper()
	raw, err := proto.EncodeValue(lists)
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, string(raw))
}

func decoded(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// wantFile fails unless f has this status and these counts.
func wantFile(t *testing.T, f File, status Status, rules, skipped int) {
	t.Helper()
	if f.Status != status || f.Rules != rules || f.Skipped != skipped {
		t.Errorf("status %s, rules %d, skipped %d, want %s, %d, %d", f.Status, f.Rules, f.Skipped, status, rules, skipped)
	}
}

// wantEmpty fails unless f gave no item and no tool.
func wantEmpty(t *testing.T, f File) {
	t.Helper()
	if !reflect.DeepEqual(f.Lists, proto.Lists{}) || f.SkippedLines != nil || f.Tools != nil {
		t.Errorf("a file with the status %s gave %+v, lines %v, tools %v", f.Status, f.Lists, f.SkippedLines, f.Tools)
	}
}

func TestParseExampleFile(t *testing.T) {
	f := Parse([]byte(exampleFile), proto.SourceUser, nil)
	wantFile(t, f, StatusOK, 8, 0)
	if got, want := listsJSON(t, Merge(f, File{})), decoded(t, exampleLists); !reflect.DeepEqual(got, want) {
		t.Errorf("lists = %v\nwant    %v", got, want)
	}
}

// TestMergeNoFile: with no file, each of the six keys goes out as [].
func TestMergeNoFile(t *testing.T) {
	raw, err := proto.EncodeValue(Merge(File{Status: StatusNone}, File{Status: StatusNone}))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"block":[],"names":[],"autocomplete":[],"paths":[],"block_categories":[],"category_sites":[]}`
	if string(raw) != want {
		t.Errorf("lists = %s, want %s", raw, want)
	}
}

// TestMergeUserFirst: the user items come first, then the organization items,
// and each item of each list has the source of its file.
func TestMergeUserFirst(t *testing.T) {
	user := Parse([]byte(exampleFile), proto.SourceUser, nil)
	org := Parse([]byte(exampleFile), proto.SourceOrganization, nil)
	got := listsJSON(t, Merge(user, org)).(map[string]any)
	if len(got) != 6 {
		t.Fatalf("lists = %v, want six keys", got)
	}
	for key, list := range got {
		items := list.([]any)
		half := len(items) / 2
		for i, item := range items {
			want := "user"
			if i >= half {
				want = "organization"
			}
			if src := item.(map[string]any)["source"]; src != want {
				t.Errorf("%s[%d] has the source %v, want %s", key, i, src, want)
			}
		}
	}
	orgOnly := listsJSON(t, Merge(File{}, org)).(map[string]any)
	for key, list := range orgOnly {
		items := list.([]any)
		if len(items) == 0 {
			t.Errorf("%s is empty", key)
		}
		for _, item := range items {
			if src := item.(map[string]any)["source"]; src != "organization" {
				t.Errorf("%s has the source %v", key, src)
			}
		}
	}
}

// TestParseItemForms is the item forms of ruling R4. want is the JSON of the one
// item that the line gives, or "" for an item that is left out.
func TestParseItemForms(t *testing.T) {
	for _, tt := range []struct{ section, item, want string }{
		{"Block", "https://Bank.Example/", `{"host":"bank.example","source":"user"}`},
		{"Block", "HTTP://a.example/x/", `{"host":"a.example","path":"/x/","source":"user"}`},
		{"Block", "Example.com/Admin", `{"host":"example.com","path":"/Admin","source":"user"}`},
		{"Block", "localhost:8080", `{"host":"localhost:8080","source":"user"}`},
		{"Block", "example.com/", `{"host":"example.com","source":"user"}`},
		{"Block", "example.com.", `{"host":"example.com.","source":"user"}`},
		{"Block", "127.0.0.1:8765/a", `{"host":"127.0.0.1:8765","path":"/a","source":"user"}`},
		{"Block", "[::1]:8765", `{"host":"[::1]:8765","source":"user"}`},
		{"Block", "xn--bcher-kva.example", `{"host":"xn--bcher-kva.example","source":"user"}`},
		{"Block", "bücher.example", ""},
		{"Block", "example.com/bücher", ""},
		{"Block", "*.example.com", ""},
		{"Block", "a b.example", ""},
		{"Block", "example.com/a b", ""},
		{"Block", "example.com/a*", ""},
		{"Block", "ftp://example.com", ""},
		{"Block", "example.com/search?q=x", ""},
		{"Block", "example.com/a#top", ""},
		{"Block", "example.com/a%3Fb", `{"host":"example.com","path":"/a%3Fb","source":"user"}`},
		{"Ask names", "a\x01b", ""},
		{"Ask names", "a\tb", ""},
		{"Ask names", `say "yes" \ no`, `{"text":"say \"yes\" \\ no","source":"user"}`},
		{"Ask paths", "a\x7fb", ""},
		{"Block", "user@example.com", ""},
		{"Block", "example.com:0", ""},
		{"Block", "example.com:99999", ""},
		{"Block", "example.com:port", ""},
		{"Block", ".example.com", ""},
		{"Block", "a..example", ""},
		{"Block", "example.com..", ""},
		{"Block", "example.com..:8080", ""},
		// U+212A and U+0130 have an ASCII letter as their lower case.
		{"Block", "banK.example", ""},
		{"Block", "İnfo.example", ""},
		{"Category financial", "banK.example", ""},
		{"Ask autocomplete", "cc-Key", ""},
		{"Block categories", "pİracy", ""},
		// 100 bytes that are 150 bytes in lower case.
		{"Ask paths", strings.Repeat("Ⱥ", 50), ""},
		{"Ask paths", "Écoute", `{"segment":"écoute","source":"user"}`},
		{"Block", "/admin", ""},
		{"Block", "", ""},
		{"block", "example.com", `{"host":"example.com","source":"user"}`},
		{"BLOCK  ", "example.com", `{"host":"example.com","source":"user"}`},
		{"Category financial", "localhost:8765", `{"category":"financial","site":"localhost:8765","source":"user"}`},
		{"Category financial", "https://MyBank.example/", `{"category":"financial","site":"mybank.example","source":"user"}`},
		{"category  Adult", "x.example", `{"category":"adult","site":"x.example","source":"user"}`},
		{"Category financial", "mybank.example/login", ""},
		{"Category financial", "bücher.example", ""},
		{"Category news", "x.example", ""},
		{"Ask names", "Confirm  Booking!", `{"text":"Confirm  Booking!","source":"user"}`},
		{"Ask names", "", ""},
		{"Ask autocomplete", "CC-Exp", `{"value":"cc-exp","source":"user"}`},
		{"Ask autocomplete", "cc exp", ""},
		{"Ask autocomplete", "cc_exp", ""},
		{"Ask paths", "Subscribe", `{"segment":"subscribe","source":"user"}`},
		{"Ask paths", "a/b", ""},
		{"Block categories", "Piracy", `{"category":"piracy","source":"user"}`},
		{"Block categories", "news", ""},
		{"Blocked", "example.com", ""},
	} {
		t.Run(tt.section+" "+tt.item, func(t *testing.T) {
			f := Parse([]byte("## "+tt.section+"\n- "+tt.item+"\n"), proto.SourceUser, nil)
			if tt.want == "" {
				wantFile(t, f, StatusOK, 0, 1)
				wantEmpty(t, File{Lists: f.Lists})
				if !slices.Equal(f.SkippedLines, []int{2}) {
					t.Errorf("lines = %v, want [2]", f.SkippedLines)
				}
				return
			}
			wantFile(t, f, StatusOK, 1, 0)
			var items []any
			for _, list := range listsJSON(t, Merge(f, File{})).(map[string]any) {
				items = append(items, list.([]any)...)
			}
			if len(items) != 1 || !reflect.DeepEqual(items[0], decoded(t, tt.want)) {
				t.Errorf("items = %v, want %s", items, tt.want)
			}
		})
	}
}

// TestParseLines: only a "## " line starts a section and only a "- " line is an
// item. An item before the first section is left out and counted.
func TestParseLines(t *testing.T) {
	const text = "- early.example\n" +
		"# Block\n" +
		"- still-early.example\n" +
		"## Block\r\n" +
		"-   spaced.example  \r\n" +
		"text.example\n" +
		"  - indented.example\n" +
		"* star.example\n" +
		"-nospace.example\n" +
		"### Ask names\n" +
		"- after-h3.example"
	f := Parse([]byte(text), proto.SourceOrganization, nil)
	wantFile(t, f, StatusOK, 2, 2)
	want := []proto.BlockItem{
		{Host: "spaced.example", Source: proto.SourceOrganization},
		{Host: "after-h3.example", Source: proto.SourceOrganization},
	}
	if !slices.Equal(f.Lists.Block, want) {
		t.Errorf("block = %+v, want %+v", f.Lists.Block, want)
	}
	if !slices.Equal(f.SkippedLines, []int{1, 3}) {
		t.Errorf("lines = %v", f.SkippedLines)
	}
}

// TestParseByteOrderMark: a byte order mark does not hide the first section.
func TestParseByteOrderMark(t *testing.T) {
	f := Parse([]byte("\xef\xbb\xbf## Block\n- example.com\n"), proto.SourceUser, nil)
	wantFile(t, f, StatusOK, 1, 0)
}

// TestParseCounts is the count sample of issue 248: 6 good items, 3 items that do
// not fit their section, and 1 item under an unknown section.
func TestParseCounts(t *testing.T) {
	const text = `## Block
- example.com
- *.example.com
- a b.example
- localhost:8080
## Ask names
- confirm booking
## Ask autocomplete
- cc-exp
## Ask paths
- subscribe
## Block categories
- financial
- news
## Blocked
- other.example
`
	f := Parse([]byte(text), proto.SourceUser, nil)
	wantFile(t, f, StatusOK, 6, 4)
	if !slices.Equal(f.SkippedLines, []int{3, 4, 14, 16}) {
		t.Errorf("lines = %v", f.SkippedLines)
	}
	if got := f.SkippedText(); got != "3, 4, 14, 16" {
		t.Errorf("text = %q", got)
	}
	if len(f.Lists.Block) != 2 || len(f.Lists.BlockCategories) != 1 {
		t.Errorf("lists = %+v", f.Lists)
	}
}

func TestSkippedTextCap(t *testing.T) {
	f := Parse([]byte(strings.Repeat("- x\n", 25)), proto.SourceUser, nil)
	wantFile(t, f, StatusOK, 0, 25)
	if got := f.SkippedText(); !strings.HasPrefix(got, "1, 2, 3,") || !strings.HasSuffix(got, "19, 20 and 5 more") {
		t.Errorf("text = %q", got)
	}
}

// items returns a section with n items of this text.
func items(section string, n int, text string) string {
	return "## " + section + "\n" + strings.Repeat("- "+text+"\n", n)
}

func TestParseLimits(t *testing.T) {
	letters := strings.Repeat("a", MaxItemBytes)
	for _, tt := range []struct {
		name, text string
		status     Status
		rules      int
		skipped    int
	}{
		{"2,000 items of 100 bytes", items("Ask names", MaxItems, letters), StatusOK, MaxItems, 0},
		{"2,001 items", items("Ask names", MaxItems+1, "a"), StatusTooLarge, 0, 0},
		{"2,001 items in two sections", items("Block", MaxItems, "a.example") + items("Ask paths", 1, "a"), StatusTooLarge, 0, 0},
		{"an item that is left out counts", items("Block", MaxItems, "a.example") + items("Block", 1, "a b"), StatusTooLarge, 0, 0},
		{"2,000 items with one left out", items("Block", MaxItems-1, "a.example") + items("Block", 1, "a b"), StatusOK, MaxItems - 1, 1},
		{"an item of 101 bytes", items("Ask names", 1, letters+"a"), StatusTooLarge, 0, 0},
		{"34 characters of 3 bytes", items("Ask names", 1, strings.Repeat("€", 34)), StatusTooLarge, 0, 0},
		{"33 characters of 3 bytes", items("Ask names", 1, strings.Repeat("€", 33)), StatusOK, 1, 0},
		{"100 bytes after the scheme", items("Block", 1, "https://"+letters), StatusOK, 1, 0},
		{"101 bytes after the scheme", items("Block", 1, "https://"+letters+"a"), StatusTooLarge, 0, 0},
		{"100 bytes after the trim", items("Ask names", 1, "   "+letters+"   "), StatusOK, 1, 0},
		{"a file over 1 MiB", strings.Repeat("\n", MaxFileBytes+1), StatusTooLarge, 0, 0},
		{"a file of 1 MiB", strings.Repeat("\n", MaxFileBytes), StatusOK, 0, 0},
		{"the limits do not count an unknown section", items("Notes", MaxItems+1, letters+letters), StatusOK, 0, MaxItems + 1},
		{"text that is not UTF-8", items("Ask names", 1, "a\xffb"), StatusOK, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := Parse([]byte(tt.text), proto.SourceUser, nil)
			wantFile(t, f, tt.status, tt.rules, tt.skipped)
			if tt.status != StatusOK {
				wantEmpty(t, f)
			}
		})
	}
}

// writePolicy writes text as policy.md in a new folder with these modes, and
// returns the path.
func writePolicy(t *testing.T, text string, dirMode, fileMode os.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lba")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "policy.md")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	// Chmod, because the umask narrows the mode of a new file.
	if err := os.Chmod(path, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) }) // So TempDir can remove it.
	return path
}

// setUIDs sets the two owner seams for one test.
func setUIDs(t *testing.T, user, root int) {
	t.Helper()
	oldUser, oldRoot := geteuid, rootUID
	geteuid, rootUID = func() int { return user }, root
	t.Cleanup(func() { geteuid, rootUID = oldUser, oldRoot })
}

func TestReadUser(t *testing.T) {
	me := os.Geteuid()
	for _, tt := range []struct {
		name     string
		dirMode  os.FileMode
		fileMode os.FileMode
		uid      int
		status   Status
	}{
		{"mode 0600 in 0700", 0o700, 0o600, me, StatusOK},
		{"mode 0644 in 0755", 0o755, 0o644, me, StatusOK},
		{"mode 0664", 0o700, 0o664, me, StatusUnsafe},
		{"mode 0606", 0o700, 0o606, me, StatusUnsafe},
		{"folder with mode 0777", 0o777, 0o600, me, StatusUnsafe},
		{"folder with mode 0770", 0o770, 0o600, me, StatusUnsafe},
		{"a file of another owner", 0o700, 0o600, me + 1, StatusUnsafe},
		{"a file that cannot be read", 0o700, 0o000, me, StatusUnsafe},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.fileMode == 0 && me == 0 {
				t.Skip("root reads a file with no mode bit")
			}
			setUIDs(t, tt.uid, 0)
			f := ReadUser(writePolicy(t, exampleFile, tt.dirMode, tt.fileMode), nil)
			if tt.status != StatusOK {
				wantFile(t, f, tt.status, 0, 0)
				wantEmpty(t, f)
				return
			}
			wantFile(t, f, StatusOK, 8, 0)
			if got := f.Lists.Block[0]; got != (proto.BlockItem{Host: "example.com", Source: proto.SourceUser}) {
				t.Errorf("block[0] = %+v", got)
			}
		})
	}
}

func TestReadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.md")
	for name, read := range map[string]func(string, map[string]bool) File{"user": ReadUser, "organization": ReadOrganization} {
		f := read(path, nil)
		wantFile(t, f, StatusNone, 0, 0)
		wantEmpty(t, f)
		if f = read(filepath.Join(path, "no-folder", "policy.md"), nil); f.Status != StatusNone {
			t.Errorf("%s: a missing folder gave %s", name, f.Status)
		}
	}
}

// TestReadUserFollowsLink: the user file can be a symbolic link, and the checks
// are on the file that the link names.
func TestReadUserFollowsLink(t *testing.T) {
	target := writePolicy(t, exampleFile, 0o700, 0o600)
	link := filepath.Join(filepath.Dir(writePolicy(t, "", 0o700, 0o600)), "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	wantFile(t, ReadUser(link, nil), StatusOK, 8, 0)
	if err := os.Chmod(target, 0o664); err != nil {
		t.Fatal(err)
	}
	wantFile(t, ReadUser(link, nil), StatusUnsafe, 0, 0)
}

func TestReadNotAFile(t *testing.T) {
	dir := filepath.Dir(writePolicy(t, "", 0o700, 0o600))
	setUIDs(t, os.Geteuid(), os.Geteuid())
	wantFile(t, ReadUser(dir, nil), StatusUnsafe, 0, 0)
	wantFile(t, ReadOrganization(dir, nil), StatusUnsafe, 0, 0)
}

func TestReadTooLarge(t *testing.T) {
	path := writePolicy(t, strings.Repeat("\n", MaxFileBytes+1), 0o700, 0o600)
	f := ReadUser(path, nil)
	wantFile(t, f, StatusTooLarge, 0, 0)
	wantEmpty(t, f)
	f = ReadUser(writePolicy(t, items("Block", MaxItems+1, "a.example"), 0o700, 0o600), nil)
	wantFile(t, f, StatusTooLarge, 0, 0)
	wantEmpty(t, f)
}

// TestReadOrganization: a file that the test user owns is unsafe, because its
// owner is not root. With the root uid set to the test uid it is ok, and this is
// the only test of an accepted organization file (D46).
func TestReadOrganization(t *testing.T) {
	me := os.Geteuid()
	if me == 0 {
		t.Skip("the test user is root, so the owner check proves nothing")
	}
	path := writePolicy(t, exampleFile, 0o755, 0o644)
	f := ReadOrganization(path, nil)
	wantFile(t, f, StatusUnsafe, 0, 0)
	wantEmpty(t, f)

	setUIDs(t, me, me)
	f = ReadOrganization(path, nil)
	wantFile(t, f, StatusOK, 8, 0)
	lists := listsJSON(t, Merge(File{}, f)).(map[string]any)
	if len(lists) != 6 {
		t.Fatalf("lists = %v", lists)
	}
	for key, list := range lists {
		items := list.([]any)
		if len(items) == 0 {
			t.Errorf("%s is empty", key)
		}
		for _, item := range items {
			if src := item.(map[string]any)["source"]; src != "organization" {
				t.Errorf("%s has the source %v", key, src)
			}
		}
	}
}

func TestReadOrganizationChecks(t *testing.T) {
	me := os.Geteuid()
	for _, tt := range []struct {
		name     string
		dirMode  os.FileMode
		fileMode os.FileMode
		status   Status
	}{
		{"mode 0644 in 0755", 0o755, 0o644, StatusOK},
		{"mode 0664", 0o755, 0o664, StatusUnsafe},
		{"mode 0646", 0o755, 0o646, StatusUnsafe},
		{"folder with mode 0775", 0o775, 0o644, StatusUnsafe},
		{"folder with mode 0757", 0o757, 0o644, StatusUnsafe},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setUIDs(t, me, me)
			f := ReadOrganization(writePolicy(t, exampleFile, tt.dirMode, tt.fileMode), nil)
			if f.Status != tt.status {
				t.Errorf("status = %s, want %s", f.Status, tt.status)
			}
		})
	}
}

// TestReadOrganizationLink: a symbolic link gives unsafe, also a link to a file
// that passes each check, and a link to no file.
func TestReadOrganizationLink(t *testing.T) {
	me := os.Geteuid()
	setUIDs(t, me, me)
	target := writePolicy(t, exampleFile, 0o755, 0o644)
	wantFile(t, ReadOrganization(target, nil), StatusOK, 8, 0)
	dir := filepath.Dir(writePolicy(t, "", 0o755, 0o644))
	for name, to := range map[string]string{"link.md": target, "dangling.md": filepath.Join(dir, "no-file")} {
		link := filepath.Join(dir, name)
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		f := ReadOrganization(link, nil)
		wantFile(t, f, StatusUnsafe, 0, 0)
		wantEmpty(t, f)
	}
}

// TestReadRules pins the checks of each file: safefile tests each check, so a rule
// that drops one shows here. The folder of the organization file needs the root
// owner (TestOpenFolderOwner), and the user file can be a link.
func TestReadRules(t *testing.T) {
	setUIDs(t, 501, 0)
	if got, want := userRule(), (safefile.Rule{Owner: 501, Mask: 0o022}); got != want {
		t.Errorf("user rule = %+v, want %+v", got, want)
	}
	if got, want := orgRule(), (safefile.Rule{Owner: 0, Mask: 0o022, DirOwner: true, NoLink: true}); got != want {
		t.Errorf("organization rule = %+v, want %+v", got, want)
	}
}

// tableNames is a set of names in the form that the daemon gives to Parse: each
// tool that an item can ban is true, and browser_status is false.
var tableNames = map[string]bool{"navigate": true, "tab_open": true, "eval_js": true, "network_read": true, "browser_status": false}

// TestParseBlockTools is the section "## Block tools" (spec 17.6, S15). A tool item
// that is taken is in Tools and in no count, an item that is left out is counted
// with its line, each item counts for the limits, and the lists of a hello do not
// change (AM10).
func TestParseBlockTools(t *testing.T) {
	const one = "## Block tools\n- navigate\n"
	navigate := []string{"navigate"}
	for _, tt := range []struct {
		name, text string
		tools      map[string]bool
		status     Status
		want       []string
		skipped    int
		lines      []int
	}{
		{"the head", one, tableNames, StatusOK, navigate, 0, nil},
		{"the head in lower case with two spaces", "## block  tools\n- navigate\n", tableNames, StatusOK, navigate, 0, nil},
		{"the head in upper case", "## BLOCK TOOLS\n- navigate\n", tableNames, StatusOK, navigate, 0, nil},
		{"lower case", "## Block tools\n- Eval_JS\n", tableNames, StatusOK, []string{"eval_js"}, 0, nil},
		{"file order", "## Block tools\n- tab_open\n- navigate\n", tableNames, StatusOK, []string{"tab_open", "navigate"}, 0, nil},
		// The fourth item has U+212A, whose lower case is the ASCII letter k.
		{"items that are left out", "## Block tools\n- no_such_tool\n- browser_status\n- \n- networ\u212a_read\n- navigate\n",
			tableNames, StatusOK, navigate, 4, []int{2, 3, 4, 5}},
		{"nil names", one, nil, StatusOK, nil, 1, []int{2}},
		{"a second item with one name", "## Block tools\n- navigate\n- Navigate\n- navigate\n", tableNames, StatusOK, navigate, 0, nil},
		{"2,000 items", items("Block tools", MaxItems, "navigate"), tableNames, StatusOK, navigate, 0, nil},
		{"2,001 items", items("Block tools", MaxItems+1, "navigate"), tableNames, StatusTooLarge, nil, 0, nil},
		{"2,001 items in two sections", items("Block", MaxItems, "a.example") + items("Block tools", 1, "navigate"),
			tableNames, StatusTooLarge, nil, 0, nil},
		{"an item of 101 bytes", items("Block tools", 1, strings.Repeat("a", MaxItemBytes+1)), tableNames, StatusTooLarge, nil, 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := Parse([]byte(tt.text), proto.SourceUser, tt.tools)
			wantFile(t, f, tt.status, 0, tt.skipped)
			if !slices.Equal(f.Tools, tt.want) {
				t.Errorf("tools = %v, want %v", f.Tools, tt.want)
			}
			if !slices.Equal(f.SkippedLines, tt.lines) {
				t.Errorf("lines = %v, want %v", f.SkippedLines, tt.lines)
			}
			if tt.status != StatusOK {
				wantEmpty(t, f)
			}
		})
	}

	t.Run("only the section", func(t *testing.T) {
		f := Parse([]byte(one), proto.SourceUser, tableNames)
		wantFile(t, f, StatusOK, 0, 0)
		if len(f.Tools) != 1 || !reflect.DeepEqual(f.Lists, proto.Lists{}) {
			t.Errorf("tools = %v, lists = %+v", f.Tools, f.Lists)
		}
		const empty = `{"block":[],"names":[],"autocomplete":[],"paths":[],"block_categories":[],"category_sites":[]}`
		if got := listsJSON(t, Merge(f, File{})); !reflect.DeepEqual(got, decoded(t, empty)) {
			t.Errorf("lists = %v, want %s", got, empty)
		}
	})
	t.Run("beside the six sections", func(t *testing.T) {
		f := Parse([]byte(exampleFile+"\n"+one), proto.SourceUser, tableNames)
		wantFile(t, f, StatusOK, 8, 0)
		if !slices.Equal(f.Tools, navigate) {
			t.Errorf("tools = %v", f.Tools)
		}
		if got, want := listsJSON(t, Merge(f, File{})), decoded(t, exampleLists); !reflect.DeepEqual(got, want) {
			t.Errorf("lists = %v\nwant    %v", got, want)
		}
	})
	t.Run("the two readers pass the names on", func(t *testing.T) {
		me := os.Geteuid()
		if me == 0 {
			t.Skip("the test user is root, so the owner check proves nothing")
		}
		setUIDs(t, me, me)
		path := writePolicy(t, one, 0o755, 0o644)
		for name, f := range map[string]File{"user": ReadUser(path, tableNames), "organization": ReadOrganization(path, tableNames)} {
			if f.Status != StatusOK || !slices.Equal(f.Tools, navigate) {
				t.Errorf("%s: status %s, tools %v", name, f.Status, f.Tools)
			}
		}
	})
}

// guideSample returns the policy sample of docs/user/GUIDE.md: the text of the first
// fenced block with the info string markdown after the heading "## The policy file".
// A fenced block with another info string is passed over whole. A line of a fenced
// block is never read as a heading, so the "## " sections of the sample itself do
// not end the part.
func guideSample(t *testing.T, text string) string {
	t.Helper()
	const fence = "```"
	var sample strings.Builder
	inPart, inFence, inSample := false, false, false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		switch {
		case inSample && line == fence:
			return sample.String()
		case inSample:
			sample.WriteString(line + "\n")
		case strings.HasPrefix(line, fence):
			inSample = inPart && !inFence && line == fence+"markdown"
			inFence = !inFence
		case inFence: // A line of another fenced block is passed over.
		case line == "## The policy file":
			inPart = true
		case inPart && strings.HasPrefix(line, "## "):
			t.Fatal(`docs/user/GUIDE.md: the part "The policy file" has no markdown fence`)
		}
	}
	if !inPart {
		t.Fatal(`docs/user/GUIDE.md has no heading "## The policy file"`)
	}
	t.Fatal(`docs/user/GUIDE.md: the part "The policy file" has no markdown fence with an end`)
	return ""
}

// TestGuideSampleParses gives the policy sample of the user guide to Parse (#508). A
// person copies that sample, and a sample that the reader leaves out in part fails
// with no error: the count user_policy_skipped of browser_status is the only sign. So
// the reader must take each item, and "## Block tools" must ban eval_js.
func TestGuideSampleParses(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "user", "GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	f := Parse([]byte(guideSample(t, string(data))), proto.SourceUser, tableNames)
	if f.Status != StatusOK || f.Skipped != 0 || f.Rules < 1 {
		t.Errorf("the sample of docs/user/GUIDE.md: status %s, %d rules, %d left out at lines %v; want ok, at least 1 rule, and 0 left out",
			f.Status, f.Rules, f.Skipped, f.SkippedLines)
	}
	if !slices.Contains(f.Tools, "eval_js") {
		t.Errorf("the sample of docs/user/GUIDE.md bans %v, want eval_js", f.Tools)
	}
}
