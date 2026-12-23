package font

import (
	"math"
	"testing"
)

// TestWindowsAdvance checks the widths of Rockwell Condensed that
// Publisher embeds in the PDF file of poi/pub/sample-newsletter.pub
// (D114). The title "Living and Learning in Class X" of 43.56 points is
// 443.66 points wide in Publisher.
func TestWindowsAdvance(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		family string
		bold   bool
		r      rune
		want   float64
	}{
		{"Rockwell Condensed", false, ' ', 682.0 / 2048},
		{" rockwell condensed ", false, 'L', 768.0 / 2048},
		{"Rockwell Condensed", true, 'T', 1087.0 / 2048},
		{"Rockwell Condensed", true, 'X', -1},
		{"Rockwell", false, 'L', -1},
	} {
		got, ok := WindowsAdvance(test.family, test.bold, test.r)
		if test.want < 0 {
			if ok {
				t.Errorf("WindowsAdvance(%q, %t, %q) = %g, expected none", test.family, test.bold, test.r, got)
			}
			continue
		}
		if !ok || math.Abs(got-test.want) > 1e-9 {
			t.Errorf("WindowsAdvance(%q, %t, %q) = %g, %t, expected %g", test.family, test.bold, test.r, got, ok, test.want)
		}
	}
	width := 0.0
	for _, r := range "Living and Learning in Class X" {
		a, ok := WindowsAdvance("Rockwell Condensed", false, r)
		if !ok {
			t.Fatalf("no advance for %q", r)
		}
		width += a * 43.56
	}
	if math.Abs(width-443.64) > 0.01 {
		t.Errorf("the title is %.2f points wide, expected 443.64", width)
	}
	if !HasWindowsWidths("Rockwell Condensed") || HasWindowsWidths("Arial") {
		t.Error("HasWindowsWidths is wrong")
	}
}

// TestWindowsRegularOnly checks the fonts that Office draws bold with a
// synthetic bold.
func TestWindowsRegularOnly(t *testing.T) {
	t.Parallel()
	for family, want := range map[string]bool{
		"Franklin Gothic Book": true,
		" monotype corsiva ":   true,
		"Rockwell Condensed":   false,
		"Arial":                false,
		"":                     false,
	} {
		if got := WindowsRegularOnly(family); got != want {
			t.Errorf("WindowsRegularOnly(%q) = %t, expected %t", family, got, want)
		}
	}
}
