package layout

import "testing"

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
