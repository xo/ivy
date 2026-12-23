// This file is not a port. It tests the scale of the width of D111, which
// upstream does not have.

package layout

import (
	"math"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

// widthRuns returns the glyph runs of the first line of text in the
// families, at 20px, with the fonts of fc.
func widthRuns(t *testing.T, fc *FontConfiguration, text string, families ...string) []GlyphRun {
	t.Helper()
	style := eastAsianStyleOf(fc, "", families...)
	style.Set("font_size", Float(20))
	line, _, _ := CreateLayout(text, style, nil, 0).FirstLine()
	return line.GlyphRuns()
}

// TestWindowsWidth checks that the face of the generic family that draws a
// font of Windows that the program lacks takes the width of that font when
// the font is narrower, and keeps its width otherwise (D111).
func TestWindowsWidth(t *testing.T) {
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	fc := NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
	const text = "Publisher files name Gill Sans MT"
	arial := runsWidth(widthRuns(t, fc, text, "Arial"))
	tests := []struct {
		families []string
		exp      float64
	}{
		// 834 / 904 of the width of Liberation Sans
		{[]string{"Gill Sans MT", "sans-serif"}, 0.922},
		{[]string{"Rockwell Condensed", "No Such Font", "sans-serif"}, 0.758},
		// the default serif family at the end of the chain
		{[]string{"Rockwell Condensed"}, 0.835},
		// wider than Liberation Sans
		{[]string{"Verdana", "sans-serif"}, 1},
		// a family that the document names and that the program has
		{[]string{"Gill Sans MT", "Arial", "sans-serif"}, 1},
		{[]string{"Gill Sans MT", "Liberation Sans", "sans-serif"}, 1},
		// a substitute of D24
		{[]string{"Arial", "sans-serif"}, 1},
		// not a font of Windows
		{[]string{"No Such Font", "sans-serif"}, 1},
	}
	for _, test := range tests {
		runs := widthRuns(t, fc, text, test.families...)
		if len(runs) == 0 {
			t.Fatalf("%v: no glyphs", test.families)
		}
		for _, run := range runs {
			s := run.WidthScale
			if s == 0 {
				s = 1
			}
			if math.Abs(s-test.exp) > 0.001 {
				t.Errorf("%v: expected a width scale of %g, got %g", test.families, test.exp, s)
			}
		}
		if test.families[len(test.families)-1] == "sans-serif" {
			if w := runsWidth(runs); math.Abs(w-test.exp*arial) > 0.02*arial {
				t.Errorf("%v: expected a width of %g, got %g", test.families, test.exp*arial, w)
			}
		}
	}
	// the characters of the table of widths of Rockwell Condensed take
	// their advances from it: 20858 of 2048 units at 20px (D114)
	runs := widthRuns(t, fc, "Living and Learning in Class X", "Rockwell Condensed", "sans-serif")
	if w := runsWidth(runs); math.Abs(w-20*20858.0/2048) > 0.01 {
		t.Errorf("Rockwell Condensed: expected a width of %g, got %g", 20*20858.0/2048, w)
	}
	// the fallback of a browser keeps the width of the face (D90)
	style := eastAsianStyleOf(fc, "", "Gill Sans MT", "sans-serif")
	style.Set("font_fallback", String("browser"))
	if _, scales, _ := fc.scaledChain(style); scales != nil {
		t.Errorf("browser: expected no scale, got %v", scales)
	}
}
