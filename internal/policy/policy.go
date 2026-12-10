// Package policy reads the policy file of the user and the policy file of the
// organization (spec 17.4, Policy files and block lists). A file adds rules to the
// built-in lists of the extension, and each rule carries the source of its file.
// The daemon reads both files once at start and sends the rules in its hello.
// The section "## Block tools" bans tools by name. Its items never travel: the
// daemon enforces them alone (spec 17.6, S15).
//
// A file is Markdown with "## " sections and "- " items. Each other line is
// ignored. Parse holds the item forms, and file.go holds the file checks.
package policy

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/proto"
)

// Status is the state of one policy file, as browser_status shows it.
type Status string

const (
	StatusNone     Status = "none"      // No file.
	StatusOK       Status = "ok"        // The file passed its checks. Rules and Tools hold what it gave.
	StatusUnsafe   Status = "unsafe"    // A failed owner or mode check, or a file that cannot be read.
	StatusTooLarge Status = "too_large" // Over a limit.
)

// The limits of one file (spec 17.4, Policy files, item 7).
const (
	MaxItems     = 2000    // Items in the known sections, also those left out.
	MaxItemBytes = 100     // The trimmed item in UTF-8, after the cut of a scheme.
	MaxFileBytes = 1 << 20 // The whole file.
)

// Summary is the eight policy values of browser_status and of its audit end line
// (spec 17.4, Policy files, item 8, and spec 17.6, S15). Both write it with these
// keys, so the two cannot differ. A value names no file, no path, and no item.
type Summary struct {
	User                Status `json:"user_policy"`
	Organization        Status `json:"organization_policy"`
	UserRules           int    `json:"user_policy_rules"`
	UserSkipped         int    `json:"user_policy_skipped"`
	OrganizationRules   int    `json:"organization_policy_rules"`
	OrganizationSkipped int    `json:"organization_policy_skipped"`
	// The count of the tools that "## Block tools" of each file bans. A tool item is
	// in no _rules count, and a drop of the lists of a file keeps its count (AM10).
	UserTools         int `json:"user_policy_tools"`
	OrganizationTools int `json:"organization_policy_tools"`
}

// File is the result of one policy file. A status other than StatusOK has no
// list, no tool, no count, and no line.
type File struct {
	Status  Status
	Rules   int         // The items that the reader took, but the tool items (Tools).
	Skipped int         // The item lines that it left out.
	Lists   proto.Lists // Each item has the source of the file.

	// Tools holds the tool names of "## Block tools" that the reader took, in file
	// order, each one time. They never travel: the daemon enforces them alone (spec
	// 17.6, S15).
	Tools []string

	// SkippedLines holds the 1-based line of the first items that were left out,
	// maxSkippedLines at most, for the log. A log line names a line number and
	// never the text of the file.
	SkippedLines []int
}

// The kinds of a section.
const (
	kindUnknown      = iota // Before the first section, or a "## " line with a name that is not a section.
	kindBlock               // ## Block
	kindNames               // ## Ask names
	kindAutocomplete        // ## Ask autocomplete
	kindPaths               // ## Ask paths
	kindCategories          // ## Block categories
	kindCategory            // ## Category <name>
	kindTools               // ## Block tools
)

const (
	sectionPrefix  = "## "
	itemPrefix     = "- "
	categoryPrefix = "category "
	byteOrderMark  = "\xef\xbb\xbf"

	maxSkippedLines = 20 // A file of 1 MiB can leave out some 300,000 items.
)

// categories is the set of category names (spec 17.4, Policy files, item 2).
var categories = map[string]bool{"financial": true, "adult": true, "piracy": true}

// Parse reads the text of a policy file and gives each item this source. It
// returns StatusOK or StatusTooLarge. The limits count only the items of the
// known sections: an item under an unknown section, or before the first section,
// is left out and counted, and it never travels. tools holds the names that a
// "## Block tools" item can have. An item with another name is left out and
// counted, as an item that does not fit its section, so with a nil tools each item
// of that section is left out.
func Parse(data []byte, source proto.ErrorSource, tools map[string]bool) File {
	if len(data) > MaxFileBytes {
		return File{Status: StatusTooLarge}
	}
	f := File{Status: StatusOK}
	kind, category, items, number := kindUnknown, "", 0, 0
	// Some editors put a byte order mark first, and the first line can be a section.
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), byteOrderMark), "\n") {
		number++
		if name, ok := strings.CutPrefix(line, sectionPrefix); ok {
			kind, category = sectionOf(name)
			continue
		}
		text, ok := strings.CutPrefix(line, itemPrefix)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		taken := false
		if kind != kindUnknown {
			if kind == kindBlock || kind == kindCategory {
				text = cutScheme(text)
			}
			if items++; items > MaxItems || len(text) > MaxItemBytes {
				return File{Status: StatusTooLarge}
			}
			if kind == kindTools && f.addTool(text, tools) {
				// A tool item that is taken is no rule, because it never travels
				// (AM10). len(f.Tools) is the count of the tools.
				continue
			}
			taken = kind != kindTools && plainText(text) && addItem(&f.Lists, kind, category, text, source)
		}
		if taken {
			f.Rules++
		} else {
			if f.Skipped++; len(f.SkippedLines) < maxSkippedLines {
				f.SkippedLines = append(f.SkippedLines, number)
			}
		}
	}
	return f
}

// plainText reports whether text is UTF-8 with no control character. JSON writes
// a control character as 6 bytes, so a file of them at the limits would make a
// hello too large, and the lists of that file would go out empty (of both files,
// for an organization file; spec 17.4, Policy files, item 7). Without them
// an item has at most 2 bytes on the wire for each byte in the file, and two
// files at the limits fit in a hello (TestHelloAtLimitsSeals).
func plainText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7F })
}

// Merge returns the lists of a hello: the items of the user file, then the items
// of the organization file, each in file order. Each of the six lists is not nil,
// so each key goes out, as [] when it is empty.
func Merge(user, organization File) proto.Lists {
	u, o := user.Lists, organization.Lists
	return proto.Lists{
		Block:           join(u.Block, o.Block),
		Names:           join(u.Names, o.Names),
		Autocomplete:    join(u.Autocomplete, o.Autocomplete),
		Paths:           join(u.Paths, o.Paths),
		BlockCategories: join(u.BlockCategories, o.BlockCategories),
		CategorySites:   join(u.CategorySites, o.CategorySites),
	}
}

// SkippedText returns the line numbers of the items that f left out, for one log
// line. It holds the first numbers and the count of the rest.
func (f File) SkippedText() string {
	var b strings.Builder
	for i, n := range f.SkippedLines {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(n))
	}
	if more := f.Skipped - len(f.SkippedLines); more > 0 {
		b.WriteString(" and " + strconv.Itoa(more) + " more")
	}
	return b.String()
}

// join returns a then b in a new list that is never nil.
func join[T any](a, b []T) []T {
	out := make([]T, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

// sectionOf returns the kind of the section with this name, and its category for
// a Category section. The case of the name and the count of its spaces do not
// matter.
func sectionOf(name string) (kind int, category string) {
	name = strings.ToLower(strings.Join(strings.Fields(name), " "))
	switch name {
	case "block":
		return kindBlock, ""
	case "ask names":
		return kindNames, ""
	case "ask autocomplete":
		return kindAutocomplete, ""
	case "ask paths":
		return kindPaths, ""
	case "block categories":
		return kindCategories, ""
	case "block tools":
		return kindTools, ""
	}
	if c, ok := strings.CutPrefix(name, categoryPrefix); ok && categories[c] {
		return kindCategory, c
	}
	return kindUnknown, ""
}

// addItem puts one item of a known section into its list. It reports false for an
// item that does not fit the section, which stays out.
func addItem(l *proto.Lists, kind int, category, text string, source proto.ErrorSource) bool {
	switch kind {
	case kindBlock:
		host, path, ok := hostItem(text)
		if !ok {
			return false
		}
		l.Block = append(l.Block, proto.BlockItem{Host: host, Path: path, Source: source})
	case kindCategory:
		// A site of a category is a site key, which has no path.
		host, path, ok := hostItem(text)
		if !ok || path != "" {
			return false
		}
		l.CategorySites = append(l.CategorySites, proto.CategorySiteItem{Category: category, Site: host, Source: source})
	case kindNames:
		if text == "" {
			return false
		}
		l.Names = append(l.Names, proto.NameItem{Text: text, Source: source})
	case kindAutocomplete:
		value, ok := lowerASCII(text)
		if !ok || value == "" || strings.ContainsFunc(value, func(r rune) bool { return !isTokenByte(r) }) {
			return false
		}
		l.Autocomplete = append(l.Autocomplete, proto.AutocompleteItem{Value: value, Source: source})
	case kindPaths:
		// Some letters have more bytes in lower case, and the limit of an item
		// holds for the text that travels.
		text = strings.ToLower(text)
		if text == "" || len(text) > MaxItemBytes || strings.Contains(text, "/") {
			return false
		}
		l.Paths = append(l.Paths, proto.PathItem{Segment: text, Source: source})
	case kindCategories:
		name, ok := lowerASCII(text)
		if !ok || !categories[name] {
			return false
		}
		l.BlockCategories = append(l.BlockCategories, proto.BlockCategoryItem{Category: name, Source: source})
	}
	return true
}

// addTool takes one item of "## Block tools". The name is made lower case, as the
// items of the other token sections. A name that is not ASCII, or not in tools,
// stays out. A second item with one name is taken and adds nothing.
func (f *File) addTool(text string, tools map[string]bool) bool {
	name, ok := lowerASCII(text)
	if !ok || !tools[name] {
		return false
	}
	if !slices.Contains(f.Tools, name) {
		f.Tools = append(f.Tools, name)
	}
	return true
}

// cutScheme cuts http:// or https://, in any case, from the start of a host item.
// A URL is the natural first try of a person.
func cutScheme(text string) string {
	for _, scheme := range []string{"http://", "https://"} {
		if len(text) >= len(scheme) && strings.EqualFold(text[:len(scheme)], scheme) {
			return text[len(scheme):]
		}
	}
	return text
}

// hostItem splits a host item, with its scheme cut, into the host in lower case
// and the path prefix with its case. One "/" at the end of an item with no other
// path is cut. It reports false for an item that is not a host with an optional
// port and an optional path: one with a space, a "*", a "?", a "#", or a byte that
// is not ASCII.
// The extension gives a host to Chrome in a block rule, and Chrome needs ASCII
// there, so the person writes the xn-- form of a host and percent escapes in a
// path.
func hostItem(text string) (host, path string, ok bool) {
	host, rest, found := strings.Cut(text, "/")
	if found && rest != "" {
		path = "/" + rest
	}
	host, ok = lowerASCII(host)
	if !ok || !validHost(host) || strings.ContainsFunc(path, badPathRune) {
		return "", "", false
	}
	return host, path, true
}

// badPathRune reports whether r cannot be in the path prefix of a Block item: a
// space, a control character, a byte that is not ASCII, a "*", or the start of a
// query or a fragment, which is no part of a path and would never match.
func badPathRune(r rune) bool {
	return r <= ' ' || r >= 0x7F || r == '*' || r == '?' || r == '#'
}

// lowerASCII returns text in lower case. It reports false for text with a byte
// that is not ASCII, and the check comes first: the lower case of some letters
// that are not ASCII is an ASCII letter (U+212A gives k, U+0130 gives i), and
// such an item must stay out.
func lowerASCII(text string) (string, bool) {
	if strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return "", false
	}
	return strings.ToLower(text), true
}

// validHost reports whether host is a name or an IPv4 address in lower case, or
// an IPv6 address in brackets, each with an optional port. A name can end with
// one dot, which the extension drops.
func validHost(host string) bool {
	name, port := host, ""
	if strings.HasPrefix(host, "[") {
		end := strings.IndexByte(host, ']')
		if end < 2 || strings.ContainsFunc(host[1:end], func(r rune) bool {
			return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == ':' || r == '.')
		}) {
			return false
		}
		port := host[end+1:]
		return port == "" || strings.HasPrefix(port, ":") && validPort(port[1:])
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		if name, port = host[:i], host[i+1:]; !validPort(port) {
			return false
		}
	}
	// The check for two dots comes before the cut of the last dot, so a name
	// cannot end with two.
	if strings.HasPrefix(name, ".") || strings.Contains(name, "..") {
		return false
	}
	name = strings.TrimSuffix(name, ".")
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool { return !isNameByte(r) })
}

// validPort reports whether port is a decimal number from 1 to 65535.
func validPort(port string) bool {
	if len(port) == 0 || len(port) > 5 {
		return false
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

// isTokenByte reports whether r is a letter in lower case, a digit, or "-".
func isTokenByte(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-'
}

// isNameByte reports whether r can be in a host name in lower case.
func isNameByte(r rune) bool { return isTokenByte(r) || r == '.' || r == '_' }
