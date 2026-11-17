package daemon

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// family is one emoji of 5 code points (3 people joined by 2 ZWJ). The label rule
// counts code points, as the schema maxLength does, so 8 of it fit and 1 more
// code point does not.
const family = "\U0001F468‍\U0001F469‍\U0001F467"

func TestLabelFits(t *testing.T) {
	families := strings.Repeat(family, 8)
	if n := utf8.RuneCountInString(families); n != 40 {
		t.Fatalf("the family label has %d code points, want 40", n)
	}
	tests := []struct {
		name, label string
		want        bool
	}{
		{"empty", "", false},
		{"one", "x", true},
		{"40 ASCII", strings.Repeat("a", 40), true},
		{"41 ASCII", strings.Repeat("a", 41), false},
		{"40 code points, more bytes", families, true},
		{"41 code points", families + "a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := labelFits(tt.label); got != tt.want {
				t.Errorf("labelFits(%q) = %v, want %v", tt.label, got, tt.want)
			}
		})
	}
}
