package daemon

import (
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
)

func TestCheckURL(t *testing.T) {
	tests := []struct {
		url  string
		code proto.ErrorCode // "" means the URL passes.
	}{
		{url: "http://a/"},
		{url: "https://example.com/x?y=1#z"},
		{url: "HTTPS://a/"},
		{url: "about:blank"},
		{url: "ABOUT:blank", code: proto.CodeBadArgs},
		{url: "about:BLANK", code: proto.CodeBadArgs},
		{url: "data:x", code: proto.CodeBadArgs},
		{url: "DATA:x", code: proto.CodeBadArgs},
		{url: "data:text/html,<b>x</b>", code: proto.CodeBadArgs},
		{url: "example.com", code: proto.CodeBadArgs},
		{url: "localhost:8080", code: proto.CodeBadArgs},
		{url: "javascript:x", code: proto.CodeBadArgs},
		{url: "ftp://a/", code: proto.CodeBadArgs},
		{url: "about:srcdoc", code: proto.CodeBadArgs},
		{url: "about:blank#x", code: proto.CodeBadArgs},
		{url: "about:newtab", code: proto.CodeBadArgs},
		{url: "http://", code: proto.CodeBadArgs},
		{url: "http:a", code: proto.CodeBadArgs},
		{url: "http://a/\n", code: proto.CodeBadArgs},
		{url: " http://a/", code: proto.CodeBadArgs},
		{url: ":x", code: proto.CodeBadArgs},
		{url: "1a:x", code: proto.CodeBadArgs},
		{url: "", code: proto.CodeBadArgs},
		{url: "chrome://x", code: proto.CodeNotAttachable},
		{url: "Chrome://x", code: proto.CodeNotAttachable},
		{url: "chrome-extension://x", code: proto.CodeNotAttachable},
		{url: "devtools://x", code: proto.CodeNotAttachable},
		{url: "view-source:x", code: proto.CodeNotAttachable},
		{url: "file:///x", code: proto.CodeNotAttachable},
	}
	for _, tt := range tests {
		for _, history := range []bool{false, true} {
			got := checkURL(tt.url, history)
			if tt.code == "" {
				if got != nil {
					t.Errorf("checkURL(%q) = %v, want pass", tt.url, got)
				}
				continue
			}
			if got == nil || got.Code != tt.code {
				t.Errorf("checkURL(%q) = %v, want %s", tt.url, got, tt.code)
				continue
			}
			if got.Fix == "" {
				t.Errorf("checkURL(%q) has no fix", tt.url)
			}
			if tt.url != "" && (strings.Contains(got.Message, tt.url) || strings.Contains(got.Fix, tt.url)) {
				t.Errorf("checkURL(%q): the text echoes the URL: %v, fix %q", tt.url, got, got.Fix)
			}
		}
	}
}

func TestHistoryWordsOnlyNavigate(t *testing.T) {
	for _, word := range []string{"back", "forward"} {
		if got := checkURL(word, true); got != nil {
			t.Errorf("navigate %q = %v, want pass", word, got)
		}
		got := checkURL(word, false)
		if got == nil || got.Code != proto.CodeBadArgs {
			t.Errorf("tab_open %q = %v, want bad_args", word, got)
			continue
		}
		if strings.Contains(got.Fix, word) {
			t.Errorf("tab_open %q: the fix offers the word: %q", word, got.Fix)
		}
	}
	for _, word := range []string{"BACK", "back ", "Forward"} {
		if got := checkURL(word, true); got == nil {
			t.Errorf("navigate %q passed", word)
		}
	}
}
