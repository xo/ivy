package layout

import (
	"math"
	"testing"
)

// TestBrowserWidth checks that -ivy-line-normal: browser rounds the width of
// a piece of text up to 1/64 pixel, as Chromium does in calibre, and that a
// line fits when that width fits.
// "Bua" in Liberation Serif at 15px is 3299 units of 2048, 24.1626px, and
// calibre places the next piece at 24.171875px. "xxxx" is 30px, on the
// unit, and keeps its width.
func TestBrowserWidth(t *testing.T) {
	fc := eastAsianConfig(t, false)
	tests := []struct {
		text, mode string
		exp        float64
	}{
		{"Bua", "browser", 1547.0 / 64},
		{"Bua", "auto", 15 * 3299 / 2048.0},
		{"xxxx", "browser", 30},
	}
	for _, test := range tests {
		style := eastAsianStyleOf(fc, "", "Liberation Serif")
		style.Set("font_size", Float(15))
		style.Set("line_normal", String(test.mode))
		m := SplitFirstLine(test.text, style, nil, 0, true, false)
		if !closeTo(m.Width, test.exp) {
			t.Errorf("%s %s: expected %v, got %v", test.text, test.mode, test.exp, m.Width)
		}
	}
	// "Bua Bua" fits in its width rounded up to 1/64 pixel, and not in
	// half of 1/64 or 1/64 less.
	style := eastAsianStyleOf(fc, "", "Liberation Serif")
	style.Set("font_size", Float(15))
	style.Set("line_normal", String("auto"))
	units := math.Ceil(SplitFirstLine("Bua Bua", style, nil, 0, true, false).Width * 64)
	if units <= 0 {
		t.Fatal("no width")
	}
	style.Set("line_normal", String("browser"))
	for _, test := range []struct {
		width  float64
		resume bool
	}{
		{units / 64, false},
		{(units - 0.5) / 64, true},
		{(units - 1) / 64, true},
	} {
		width := test.width
		if m := SplitFirstLine("Bua Bua", style, &width, 0, true, false); m.HasResume != test.resume {
			t.Errorf("width %v: expected a second line %t, got %t", width, test.resume, m.HasResume)
		}
	}
}

// TestFreetypeScale checks the scale of the advances of FreeType: exact for
// 2048 units at 15px, and 62915/65536 of 1/64 pixel for each unit of a
// face of 1000 units at 15px, in place of 62914.56.
func TestFreetypeScale(t *testing.T) {
	tests := []struct {
		size, upem, exp float64
	}{
		{15, 2048, 1},
		{15, 1000, 62915 / 62914.56},
		{16, 1024, 1},
		{15, 0, 1},
	}
	for _, test := range tests {
		if got := freetypeScale(test.size, test.upem); math.Abs(got-test.exp) > 1e-12 {
			t.Errorf("%vpx, %v units: expected %v, got %v", test.size, test.upem, test.exp, got)
		}
	}
}
