package layout

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/xo/okage"
)

// TestDrawTextGradient checks that -ivy-text-gradient fills the glyphs of
// each line with the gradient, stretched over the text of that line: a
// short line goes from red to blue as a long line does.
func TestDrawTextGradient(t *testing.T) {
	width, height, pixels := htmlToPixels(t, `
      <style>
        @page { size: 40px 16px }
        body {
          margin: 0; color: lime; font-family: weasyprint; font-size: 8px;
          line-height: 1;
          -ivy-text-gradient: linear-gradient(to right, red, blue)
        }
      </style>
      <body>XX<br>XXXX`)
	// ink returns the first and the last pixel of the glyphs in the row y.
	ink := func(y int) (first, last rgb, ok bool) {
		for x := range width {
			p := pixels[y*width+x]
			if p == (rgb{255, 255, 255}) {
				continue
			}
			if !ok {
				first, ok = p, true
			}
			last = p
		}
		return first, last, ok
	}
	for _, y := range []int{4, 12} {
		if y >= height {
			t.Fatalf("the page is %d pixels high", height)
		}
		first, last, ok := ink(y)
		if !ok {
			t.Fatalf("row %d: no glyph", y)
		}
		if first[1] > 0 || last[1] > 0 {
			t.Errorf("row %d: got the color of the text, want the gradient: %v %v", y, first, last)
		}
		if first[0] <= 200 || first[2] >= 60 {
			t.Errorf("row %d: got %v at the start of the line, want red", y, first)
		}
		if last[2] <= 200 || last[0] >= 60 {
			t.Errorf("row %d: got %v at the end of the line, want blue", y, last)
		}
	}
}

// TestTextGradientValues checks the values of -ivy-text-gradient that the
// layout takes: none and a gradient, and not an image.
func TestTextGradientValues(t *testing.T) {
	for _, tt := range []struct {
		value string
		ok    bool
	}{
		{"none", false},
		{"linear-gradient(red, blue)", true},
		{"radial-gradient(red, blue)", true},
		{"-ivy-rect-gradient(50% 50% 50% 50%, red 0%, blue 100%)", true},
		{"-ivy-rect-gradient(50% 50% 50%, red 0%, blue 100%)", false},
		{"-ivy-rect-gradient(50% 50% 50% 50%, red 0%)", false},
		{"-ivy-rect-gradient(50% 50% 50% 50%, red, blue)", false},
		{"url(x.png)", false},
		{"red", false},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := renderPages(t, `<p style="-ivy-text-gradient: `+tt.value+`">x</p>`)
			_, body := pageBody(t, pages[0])
			if _, ok := textGradient(body.Children[0].Style); ok != tt.ok {
				t.Errorf("got the gradient %t, want %t", ok, tt.ok)
			}
		})
	}
}

// TestDrawTextGradientRuns checks that a gradient with opaque stops fills
// the runs of glyphs as a shader, so that a writer of PDF keeps their text
// (D58), and that a gradient with a stop that is not opaque paints through
// the glyphs as a clip.
func TestDrawTextGradientRuns(t *testing.T) {
	for _, tt := range []struct {
		gradient string
		shader   bool
	}{
		{"linear-gradient(to right, red, blue)", true},
		{"radial-gradient(circle farthest-corner at 0 0, red, blue)", true},
		{"-ivy-rect-gradient(50% 50% 50% 50%, red 0%, blue 100%)", true},
		{"linear-gradient(to right, red, transparent)", false},
	} {
		t.Run(tt.gradient, func(t *testing.T) {
			body := `<html xmlns="http://www.w3.org/1999/xhtml"><body><p style="-ivy-text-gradient: ` + tt.gradient + `">Gradient text</p></body></html>`
			src := Source{
				FS:          fstest.MapFS{"c.xhtml": &fstest.MapFile{Data: []byte(body)}},
				Documents:   []string{"c.xhtml"},
				StyleSheets: []string{bookStyle},
			}
			var r runRecorder
			if err := NewBook(src, BookOptions{}).Draw(context.Background(), 0, &r, okage.IdentityTransform(), 1); err != nil {
				t.Fatal(err)
			}
			var text string
			for _, run := range r.runs {
				text += run.Text
			}
			if got := text != ""; got != tt.shader {
				t.Errorf("got the runs %q, want runs %t", text, tt.shader)
			}
		})
	}
}

// TestDrawTextRectGradient checks that -ivy-rect-gradient fills the glyphs
// of a line with the gradient along the path "rect": the first stop at the
// focus in the middle of the line, and the last stop at its ends.
func TestDrawTextRectGradient(t *testing.T) {
	width, _, pixels := htmlToPixels(t, `
      <style>
        @page { size: 80px 8px }
        body {
          margin: 0; color: lime; font-family: weasyprint; font-size: 8px;
          line-height: 1;
          -ivy-text-gradient: -ivy-rect-gradient(50% 50% 50% 50%, red 0%, blue 100%)
        }
      </style>
      <body>XXXXXXXXXX`)
	y := 4
	var ink []rgb
	for x := range width {
		if p := pixels[y*width+x]; p != (rgb{255, 255, 255}) {
			ink = append(ink, p)
		}
	}
	if len(ink) < 10 {
		t.Fatalf("got %d pixels of glyphs", len(ink))
	}
	first, mid, last := ink[0], ink[len(ink)/2], ink[len(ink)-1]
	if first[1] > 0 || mid[1] > 0 {
		t.Errorf("got the color of the text, want the gradient: %v %v", first, mid)
	}
	if first[2] <= 180 || last[2] <= 180 {
		t.Errorf("got %v and %v at the ends of the line, want blue", first, last)
	}
	if mid[0] <= 180 || mid[2] >= 80 {
		t.Errorf("got %v in the middle of the line, want red", mid)
	}
}
