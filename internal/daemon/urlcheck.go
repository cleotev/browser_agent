package daemon

import (
	"net/url"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// checkURL applies the scheme rules of spec 17.1. It is the one check for navigate
// and tab_open, and allowHistory admits the words back and forward for navigate.
// No text echoes the URL. It returns nil for a URL that may go to the browser.
func checkURL(raw string, allowHistory bool) *proto.Error {
	if allowHistory && (raw == "back" || raw == "forward") {
		return nil
	}
	fix := "Set url to " + urlForm + "."
	if allowHistory {
		fix = "Set url to " + historyForm + "."
	}
	scheme, _, found := strings.Cut(raw, ":")
	if !found || !validScheme(scheme) {
		return new(fieldRefusal("url has no scheme", fix))
	}
	switch strings.ToLower(scheme) {
	case "data":
		return new(fieldRefusal("a data URL cannot open in a top frame",
			"Set url to an http or https URL."))
	case "chrome", "chrome-extension", "devtools", "view-source", "file":
		return new(proto.MustError(proto.CodeNotAttachable, "the debugger cannot attach to this kind of page",
			"Use an http or https URL, or ask the user to open this page.", proto.SourceBuiltin))
	case "about":
		if raw != "about:blank" {
			return new(fieldRefusal("about:blank is the only about page", fix))
		}
	case "http", "https":
		if u, err := url.Parse(raw); err != nil || u.Host == "" {
			return new(fieldRefusal("url has no valid host", fix))
		}
	default:
		return new(fieldRefusal("this URL scheme is not allowed", fix))
	}
	return nil
}

// validScheme reports whether s has the form of RFC 3986: a letter, then letters,
// digits, +, -, or dot.
func validScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
		case i > 0 && ('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return false
		}
	}
	return s != ""
}
