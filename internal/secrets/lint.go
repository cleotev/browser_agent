package secrets

import (
	"regexp"
	"strings"
)

// Issue is one likely formatting mistake in a secrets file. It holds only a 1-based
// line number and a fixed message—never a value, key name, host, or raw line from
// the file—so callers such as lba doctor can print it safely.
type Issue struct {
	Line    int
	Message string
}

// keyNameRE matches the key name format accepted by act type_secret and form_fill:
// ASCII letters, digits, space, "_", and "-", 1 to 40 characters.
var keyNameRE = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,40}$`)

// Lint runs the safety checks of Check on the secrets file of setting and checks its
// contents for likely formatting mistakes that parse would silently ignore or reject
// at lookup time. It returns nil, ErrNotFound for a missing file, or nil, ErrUnsafe
// for a path or mode failure.
func Lint(setting string) ([]Issue, error) {
	path, err := Path(setting)
	if err != nil {
		return nil, err
	}
	data, err := read(path)
	if err != nil {
		return nil, err
	}
	return lint(data), nil
}

// lint scans data using the same line-splitting and parsing rules as parse and
// reports likely formatting issues without echoing any text from the file.
func lint(data []byte) []Issue {
	var issues []Issue
	var current map[string]bool
	text := strings.TrimPrefix(string(data), byteOrderMark)
	for i, raw := range strings.Split(text, "\n") {
		lineNum := i + 1
		line := strings.TrimSuffix(raw, "\r")
		if line == "" {
			continue
		}

		// Valid "## " section heading.
		if heading, ok := strings.CutPrefix(line, sectionPrefix); ok {
			current = map[string]bool{}
			trimmed := trim(heading)
			if trimmed == "" {
				issues = append(issues, Issue{Line: lineNum, Message: `empty section heading; use "## example.com"`})
				continue
			}
			host := headingHost(heading)
			if host == "" {
				if strings.ContainsFunc(trimmed, func(r rune) bool { return r < ' ' || r >= 0x7F }) {
					issues = append(issues, Issue{Line: lineNum, Message: `section heading has a non-ASCII or control character; use punycode (xn--...)`})
				} else {
					issues = append(issues, Issue{Line: lineNum, Message: `empty section heading; use "## example.com"`})
				}
				continue
			}
			if strings.ContainsAny(host, " \t") {
				issues = append(issues, Issue{Line: lineNum, Message: `section heading contains a space; use only the host (for example "## example.com")`})
				continue
			}
			if strings.HasSuffix(host, ":") {
				issues = append(issues, Issue{Line: lineNum, Message: `section heading is not a valid host (only http:// and https:// prefixes are stripped)`})
				continue
			}
			continue
		}

		// Valid "- **Key:** value" entry.
		if key, value, ok := entry(line); ok {
			if current == nil {
				issues = append(issues, Issue{Line: lineNum, Message: `entry appears before any "## <host>" section and is ignored`})
				continue
			}
			if !keyNameRE.MatchString(key) {
				issues = append(issues, Issue{Line: lineNum, Message: `key name can only use ASCII letters, digits, spaces, "_" and "-" (max 40 characters)`})
			}
			if current[key] {
				issues = append(issues, Issue{Line: lineNum, Message: `duplicate key in this section (only the first entry is used)`})
			} else {
				current[key] = true
				if value == "" {
					issues = append(issues, Issue{Line: lineNum, Message: `empty value counts as missing`})
				}
			}
			continue
		}

		// Likely formatting mistakes on lines that parse silently ignores.
		trimmedLeft := strings.TrimLeft(line, " \t")
		indented := len(trimmedLeft) != len(line)

		if indented {
			switch {
			case strings.HasPrefix(trimmedLeft, "##"):
				issues = append(issues, Issue{Line: lineNum, Message: `indented heading is ignored; remove leading spaces`})
			case strings.HasPrefix(trimmedLeft, "- "), strings.HasPrefix(trimmedLeft, "-**"), strings.HasPrefix(trimmedLeft, "* "):
				issues = append(issues, Issue{Line: lineNum, Message: `indented list item is ignored; remove leading spaces`})
			}
			continue
		}

		switch {
		case strings.HasPrefix(line, "###"):
			issues = append(issues, Issue{Line: lineNum, Message: `only "## " headings start a site section; "###" is ignored`})
		case strings.HasPrefix(line, "##"):
			issues = append(issues, Issue{Line: lineNum, Message: `missing space after "##"; use "## example.com"`})
		case strings.HasPrefix(line, entryPrefix):
			rest := line[len(entryPrefix):]
			switch {
			case strings.Contains(rest, "**:"):
				issues = append(issues, Issue{Line: lineNum, Message: `colon must be inside the bold markers: use "- **Key:** value"`})
			case strings.Contains(rest, keyEnd):
				issues = append(issues, Issue{Line: lineNum, Message: `entry has an empty key name; use "- **Key:** value"`})
			default:
				issues = append(issues, Issue{Line: lineNum, Message: `entry is missing ":**"; use "- **Key:** value"`})
			}
		case strings.HasPrefix(line, "-**"):
			issues = append(issues, Issue{Line: lineNum, Message: `missing space after "-"; use "- **Key:** value"`})
		case strings.HasPrefix(line, "* "):
			issues = append(issues, Issue{Line: lineNum, Message: `use "-" instead of "*" for entries: "- **Key:** value"`})
		case strings.HasPrefix(line, "- ") && strings.ContainsAny(line[2:], ":*"):
			issues = append(issues, Issue{Line: lineNum, Message: `entry must bold the key and colon: use "- **Key:** value"`})
		}
	}
	return issues
}
