// This file is not a port. It tests text-shadow, which upstream does not
// support.

package layout

import (
	"testing"
)

// TestTextShadowValues checks the values of text-shadow that the layout
// takes: two or three lengths and a color, for each shadow of a list.
func TestTextShadowValues(t *testing.T) {
	for _, tt := range []struct {
		value string
		n     int
	}{
		{"none", 0},
		{"1px 2px", 1},
		{"1px 2px 3px red", 1},
		{"red 1px 2px", 1},
		{"1px 2px red, blue 0 0 4px", 2},
		{"1px", 0},
		{"1px 2px 3px 4px", 0},
		{"1px 2px -3px", 0},
		{"1px red 2px", 0},
		{"1px 2px inset", 0},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := renderPages(t, `<p style="text-shadow: `+tt.value+`">x</p>`)
			_, body := pageBody(t, pages[0])
			shadows, _ := body.Children[0].Style.Get("text_shadow").(Tuple)
			if len(shadows) != tt.n {
				t.Fatalf("got %d shadows, want %d", len(shadows), tt.n)
			}
		})
	}
}

// TestDrawTextShadow checks that text-shadow draws the glyphs in the color
// of the shadow, moved by the offset, under the text.
func TestDrawTextShadow(t *testing.T) {
	for _, tt := range []struct {
		name, shadow, pixels string
	}{
		{"apart", "2px 2px red", `
            ______
            _BB___
            _BB___
            ___RR_
            ___RR_
            ______
        `},
		{"under", "1px 1px red", `
            ______
            _BB___
            _BBR__
            __RR__
            ______
            ______
        `},
		{"list", "1px 1px red, 2px 2px lime", `
            ______
            _BB___
            _BBR__
            __RRG_
            ___GG_
            ______
        `},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertPixels(t, "text_shadow_"+tt.name, tt.pixels, `
              <style>
                @page { size: 6px }
                body { margin: 1px; color: blue; font-family: weasyprint;
                       font-size: 2px; line-height: 1;
                       text-shadow: `+tt.shadow+` }
              </style>
              <body>a`)
		})
	}
}

// TestDrawTextShadowBlur checks that the blur of text-shadow spreads the
// shadow around the moved glyphs, and makes it lighter.
func TestDrawTextShadowBlur(t *testing.T) {
	html := `
      <style>
        @page { size: 20px }
        body { margin: 4px; color: blue; font-family: weasyprint;
               font-size: 4px; line-height: 1;
               text-shadow: 6px 6px 4px red }
      </style>
      <body>a`
	width, _, pixels := htmlToPixels(t, html)
	if width != 20 {
		t.Fatalf("got the width %d, want 20", width)
	}
	// the glyph covers (4, 4) to (8, 8), and its shadow is about
	// (10, 10) to (14, 14), with a blur of a standard deviation of 2
	// pixels around it
	at := func(x, y int) rgb { return pixels[y*20+x] }
	if c := at(5, 5); c != (rgb{0, 0, 255}) {
		t.Errorf("got the color %v of the glyph, want blue", c)
	}
	center := at(12, 12)
	if center[0] != 255 || center[1] >= 200 || center[1] == 0 {
		t.Errorf("got the color %v at the center of the shadow, want a blurred red", center)
	}
	if edge := at(15, 12); edge[1] == 255 || edge[1] <= center[1] {
		t.Errorf("got the color %v next to the shadow, want a lighter red than %v", edge, center)
	}
	if far := at(1, 18); far != (rgb{255, 255, 255}) {
		t.Errorf("got the color %v far from the shadow, want white", far)
	}
}
