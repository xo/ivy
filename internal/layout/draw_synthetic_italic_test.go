// This file is not a port. It tests the synthetic italic of a face that
// has no italic, which upstream gets from Pango and fontconfig.

package layout

import "testing"

// italicInk returns the number of red pixels right of the glyph of
// weasyprint.otf, a square of 48px, drawn with the font style style.
func italicInk(t *testing.T, style string) int {
	t.Helper()
	width, _, pixels := htmlToPixels(t, `
      <style>
        @font-face { src: url(weasyprint.otf); font-family: weasyprint }
        @page { size: 80px 60px }
        body { margin: 0; color: red; font: `+style+` 48px/60px weasyprint }
      </style>a`)
	n := 0
	for i, p := range pixels {
		if x := i % width; x >= 50 && p[0] > 200 && p[1] < 100 {
			n++
		}
	}
	return n
}

func TestSyntheticItalic(t *testing.T) {
	// The slant moves the top of the square to the right, past its right
	// edge.
	if n := italicInk(t, "normal"); n != 0 {
		t.Errorf("expected no ink right of the upright glyph, got %d pixels", n)
	}
	if n := italicInk(t, "italic"); n < 50 {
		t.Errorf("expected the synthetic italic to slant the glyph, got %d pixels right of it", n)
	}
	if n := italicInk(t, "oblique"); n < 50 {
		t.Errorf("expected the synthetic italic of an oblique style, got %d pixels right of it", n)
	}
	// A family with an italic face draws that face, without a synthetic
	// italic.
	if syntheticItalicOf(t, "Go") {
		t.Error("expected no synthetic italic for Go, which has an italic face")
	}
	if !syntheticItalicOf(t, "weasyprint") {
		t.Error("expected a synthetic italic for weasyprint.otf")
	}
}

// syntheticItalicOf reports whether the italic text of family draws with a
// synthetic italic.
func syntheticItalicOf(t *testing.T, family string) bool {
	t.Helper()
	pages, fc := drawTestPagesLog(t, `
      <style>
        @font-face { src: url(weasyprint.otf); font-family: weasyprint }
        body { font: italic 10px `+family+` }
      </style>a`, testBaseURL, nil)
	var italic, found bool
	pages[0].Descendants(func(b *Box) bool {
		if b.Kind == KindText && b.TextLayout != nil && !found {
			found = true
			b.TextLayout.Reactivate(b.Style)
			line, _, _ := b.TextLayout.FirstLine()
			for _, run := range line.GlyphRuns() {
				italic = fc.syntheticItalic(run.Font, b.Style)
			}
			b.TextLayout.Deactivate()
		}
		return true
	})
	if !found {
		t.Fatal("no text")
	}
	return italic
}
