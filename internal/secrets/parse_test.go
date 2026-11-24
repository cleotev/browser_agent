package secrets

import (
	"maps"
	"testing"
)

// TestHeadingMatch is the table of the heading match (D49, ruling R4).
func TestHeadingMatch(t *testing.T) {
	for _, tt := range []struct {
		heading, site string
		want          bool
	}{
		{"example.com", "example.com", true},
		{"www.example.com", "example.com", true},
		{"EXAMPLE.com", "example.com", true},
		{"https://example.com/login", "example.com", true},
		{"HTTP://Example.com/", "example.com", true},
		{"  example.com  ", "example.com", true},
		{"notexample.com", "example.com", false},
		{"example.com.evil.test", "example.com", false},
		{"example.com", "www.example.com", false},
		{"127.0.0.1:8765", "127.0.0.1:8765", true},
		{"127.0.0.1:8765", "127.0.0.1", false},
		{"127.0.0.1", "127.0.0.1:8765", false},
		{"127.0.0.1:8766", "127.0.0.1:8765", false},
		{"localhost:8765", "localhost:8765", true},
		{"[::1]:8765", "[::1]:8765", true},
		{"bücher.example", "xn--bcher-kva.example", false},
		{"bücher.example", "bücher.example", false},
		{"xn--bcher-kva.example", "xn--bcher-kva.example", true},
		// U+212A has the ASCII k as its lower case, and only A to Z change.
		{"Key.example", "key.example", false},
		{"", "example.com", false},
		{"example.com", "", false},
		{"ftp://example.com", "example.com", false},
	} {
		if got := matches(headingHost(tt.heading), tt.site); got != tt.want {
			t.Errorf("heading %q, site %q: match %v, want %v", tt.heading, tt.site, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	const text = "\xef\xbb\xbf- **Early:** x\n" +
		"## www.example.com\r\n" +
		"- **Password:** S3cret-7f3a  \r\n" +
		"- **password:** second\n" +
		"- **User name:**   alice\n" +
		"- **Empty:**\n" +
		"text that is no entry\n" +
		"  - **Indented:** x\n" +
		"-**NoSpace:** x\n" +
		"- **NoColon** x\n" +
		"- **:** no key\n" +
		"### Third level\n" +
		"- **Pin:** 1234\n" +
		"## https://Other.example/login\n" +
		"- **Password:** other value: with ** marks\n"
	got := parse([]byte(text))
	want := []section{
		{host: "www.example.com", values: map[string]string{"password": "S3cret-7f3a", "user name": "alice", "empty": "", "pin": "1234"}},
		{host: "other.example", values: map[string]string{"password": "other value: with ** marks"}},
	}
	if len(got) != len(want) {
		t.Fatalf("sections = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].host != want[i].host || !maps.Equal(got[i].values, want[i].values) {
			t.Errorf("section %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestParseNotASCIIHeading: a heading that is not ASCII is still a section, with no
// host, so its entries do not join the section before it.
func TestParseNotASCIIHeading(t *testing.T) {
	got := parse([]byte("## a.example\n- **Password:** a\n## bücher.example\n- **Password:** b\n"))
	if len(got) != 2 || got[1].host != "" || got[1].values["password"] != "b" || got[0].values["password"] != "a" {
		t.Errorf("sections = %+v", got)
	}
}
