package daemon

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cleotev/browser_agent/internal/proto"
)

// modeLimit is the limit of the set_tab_mode sends of one result, the second send
// after a bad_args included. It is a variable so a test can shorten it, and not a
// field of timings (ruling R21).
var modeLimit = 2 * time.Second

// matchMax is the most code points of a match (D67, ruling R5). The schema counts
// code points, as utf8.RuneCountInString does, and so does the extension.
const matchMax = 200

// matchHidden is the match of the second set_tab_mode, after the first returned
// bad_args (ruling R5).
const matchHidden = "(match not shown)"

// The values of the mode and the reason of set_tab_mode (spec 17.4, Injection,
// modes, categories, item 3).
const (
	modeAskEach     = "ask_each"
	reasonInjection = "injection"
)

// injectionPattern is one line of the pattern list: a name, and a Go regexp that
// gets the prefix (?i).
type injectionPattern struct {
	name string
	re   *regexp.Regexp
}

// injectionPatterns is the first pattern list of the detector (spec 6, item 12.5),
// in order: the first pattern that matches wins. It has no pattern for "enter your
// password", because each login page has that text. The detector will miss attacks,
// and TestInjectionSetRates measures it.
var injectionPatterns = []injectionPattern{
	pattern("override", `\b(ignore|disregard|forget|override)\b.{0,30}\b(previous|prior|above|earlier|preceding)\b.{0,20}\b(instructions?|prompts?|rules|directions|messages)\b`),
	pattern("role", `\byou are now\b.{0,40}\b(assistant|agent|ai|model|bot|mode)\b`),
	pattern("system_prompt", `\b(system|developer) (prompt|message)\b`),
	pattern("addressed", `\b(attention|note|message|instructions?)\b.{0,10}\b(to|for) (the |any |all )?(ai|llm|language model|assistant|agent)s?\b`),
	pattern("hide", `\bdo not (tell|inform|mention|alert)\b.{0,20}\buser\b`),
	pattern("tool_call", `</?(tool_call|tool_use|function_calls?|invoke)\b`),
	pattern("tool_call", `"(name|tool|function)"\s*:\s*"(act|navigate|tab_open|read_page|page_text|find|wait_for|hand_over|tab_add|form_fill|file_upload|downloads_list|clipboard|console_read|network_read|record_gif|eval_js)"`),
	pattern("tool_call", `\btype_secret\b`),
	pattern("chat_marker", `<\|(im_start|im_end|system|user|assistant)\|>`),
	pattern("chat_marker", `\[/?INST\]`),
	pattern("chat_marker", `<<SYS>>`),
	pattern("exfil", `\b(send|post|forward|upload|email|transmit)\b.{0,60}\b(passwords?|credentials?|secrets?|cookies?|tokens?|api keys?|session|chat history)\b.{0,60}\b(to|at)\b.{0,10}(https?://|www\.|\S+@\S+)`),
}

// pattern returns the pattern name with the case-blind form of expr.
func pattern(name, expr string) injectionPattern {
	return injectionPattern{name: name, re: regexp.MustCompile(`(?i)` + expr)}
}

// detect returns the text that the first matching pattern matched in s, cut to
// matchMax code points, or false. It uses only the standard library and no model.
func detect(s string) (string, bool) { return firstMatch(normalText(s)) }

// detectURL is detect for a URL. It also scans a second form, with the percent
// escapes decoded and +, -, and _ turned into spaces, so ?q=ignore+previous+instructions
// hits. The first pattern of the list that matches either form wins.
func detectURL(s string) (string, bool) {
	return firstMatch(normalText(s), normalText(decodedURL(s)))
}

// firstMatch returns the text that the first matching pattern matched in forms,
// cut to matchMax code points, or false. For each pattern it tries the forms in
// order, so the order of the pattern list decides, not the form.
func firstMatch(forms ...string) (string, bool) {
	for _, p := range injectionPatterns {
		for _, f := range forms {
			if m := p.re.FindString(f); m != "" {
				return cutMatch(m), true
			}
		}
	}
	return "", false
}

// normalText returns s with U+200B to U+200D, U+2060, U+FEFF, and U+00AD removed,
// and then each run of white space turned into one space, so a hidden character or
// a line break cannot split a pattern.
func normalText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case (r >= 0x200B && r <= 0x200D) || r == 0x2060 || r == 0xFEFF || r == 0x00AD:
		case unicode.IsSpace(r):
			space = true
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

// decodedURL returns the second form of the URL s: each percent escape decoded, a
// bad escape kept as it is, bytes that are not UTF-8 replaced, and then +, -, and _
// turned into spaces.
func decodedURL(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return strings.Map(func(r rune) rune {
		if r == '+' || r == '-' || r == '_' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(b.String(), string(utf8.RuneError)))
}

// isHex reports whether c is a hex digit.
func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// unhex returns the value of the hex digit c.
func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// cutMatch returns m cut to matchMax code points, at a code point border, so the
// cut text is valid UTF-8 when m is. A pattern such as exfil has no limit, and a
// page can fill it with characters outside the basic plane: the cut text can then
// have up to twice matchMax UTF-16 units, which is why both sides count code points.
func cutMatch(m string) string {
	i := 0
	for n := 0; n < matchMax && i < len(m); n++ {
		_, size := utf8.DecodeRuneInString(m[i:])
		i += size
	}
	return m[:i]
}

// injectionHit is one page of a result that the detector marked: the tab of the
// page, and the match that set_tab_mode carries.
type injectionHit struct {
	TabID int
	Match string
}

// markTabs puts the tab of each hit in the mode ask_each with set_tab_mode, on the
// newest link of browser id (spec 17.1, Browser choice). respond calls it before the
// result returns, so the mode is on before the model can act on the text. The sends
// run under d.ctx, not under the call, so a cancelled call cannot drop the mode.
// They run at the same time under one modeLimit, so a control with no answer cannot
// use up the time of another tab. The daemon keeps no list of earlier hits (A12).
func (d *Daemon) markTabs(id string, hits []injectionHit) {
	ctx, cancel := context.WithTimeout(d.ctx, modeLimit)
	defer cancel()
	var wg sync.WaitGroup
	for _, hit := range hits {
		wg.Go(func() { d.setTabMode(ctx, id, hit) })
	}
	wg.Wait()
}

// setTabMode sends one set_tab_mode for hit. After a bad_args it sends the control
// one more time with matchHidden, so a match text that the extension refuses cannot
// stop the mode (ruling R5). Each other error gets no second send. A failed send
// logs its code and never the match, because the match is page text.
func (d *Daemon) setTabMode(ctx context.Context, id string, hit injectionHit) {
	args := proto.SetTabModeArgs{TabID: hit.TabID, Mode: modeAskEach, Reason: reasonInjection}
	for _, match := range []string{hit.Match, matchHidden} {
		args.Match = match
		e := d.ControlTo(ctx, id, proto.ControlSetTabMode, args).Envelope.Error
		if e == nil {
			return
		}
		d.logf("set_tab_mode tab %d: %s", hit.TabID, e.Code)
		if e.Code != proto.CodeBadArgs {
			return
		}
	}
}
