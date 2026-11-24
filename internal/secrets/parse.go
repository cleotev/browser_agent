package secrets

import "strings"

const (
	sectionPrefix = "## "
	entryPrefix   = "- **"
	keyEnd        = ":**"
	byteOrderMark = "\xef\xbb\xbf"
)

// section is one "## " section of the file: its heading as a host, and the first
// value of each key, by the key in ASCII lower case.
type section struct {
	host   string // "" for a heading that matches no site.
	values map[string]string
}

// parse returns the sections of a file in file order. A line "## <heading>" starts a
// section, and a line "- **<Key>:** <value>" in a section is an entry. Each other line
// is ignored, also an entry before the first section. The first entry of a key in a
// section wins.
func parse(data []byte) []section {
	var sections []section
	// Some editors put a byte order mark first, and the first line can be a section.
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), byteOrderMark), "\n") {
		if heading, ok := strings.CutPrefix(line, sectionPrefix); ok {
			sections = append(sections, section{host: headingHost(heading), values: map[string]string{}})
			continue
		}
		key, value, ok := entry(line)
		if !ok || len(sections) == 0 {
			continue
		}
		if values := sections[len(sections)-1].values; !has(values, key) {
			values[key] = value
		}
	}
	return sections
}

// entry splits an entry line into its key in ASCII lower case and its value. The key
// and the value have no space or tab at their two ends, and a line end of "\r\n"
// leaves no "\r". It reports false for a line that is no entry, or that has no key.
func entry(line string) (key, value string, ok bool) {
	rest, ok := strings.CutPrefix(line, entryPrefix)
	if !ok {
		return "", "", false
	}
	key, value, ok = strings.Cut(rest, keyEnd)
	key = trim(key)
	if !ok || key == "" {
		return "", "", false
	}
	return lowerASCII(key), trim(value), true
}

// headingHost returns a heading as a host (spec 17.4, Secrets, item 4): in ASCII lower
// case, with a leading http:// or https:// cut, and with all from the first "/" cut. A
// port stays, because the site key of an IP address or of localhost has one. It
// returns "" for a heading with a byte that is not ASCII: the extension gives each
// host in its ASCII form (xn--), so such a heading matches no site key (ruling R4).
func headingHost(heading string) string {
	host := lowerASCII(trim(heading))
	for _, scheme := range []string{"http://", "https://"} {
		if rest, ok := strings.CutPrefix(host, scheme); ok {
			host = rest
			break
		}
	}
	host, _, _ = strings.Cut(host, "/")
	if strings.ContainsFunc(host, func(r rune) bool { return r < ' ' || r >= 0x7F }) {
		return ""
	}
	return host
}

// matches reports whether the host of a heading matches the site key: it equals the
// key, or it ends with a dot and the key (D49). So www.example.com and example.com
// match the key example.com, and notexample.com does not. An empty host or key
// matches nothing.
func matches(host, site string) bool {
	site = lowerASCII(site)
	return host != "" && site != "" && (host == site || strings.HasSuffix(host, "."+site))
}

// lowerASCII returns s with only the letters A to Z in lower case (ruling R4).
func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// trim cuts spaces, tabs, and a "\r" from the two ends of s.
func trim(s string) string { return strings.Trim(s, " \t\r") }

// has reports whether values has key.
func has(values map[string]string, key string) bool {
	_, ok := values[key]
	return ok
}
