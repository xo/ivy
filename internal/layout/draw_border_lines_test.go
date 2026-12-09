// This file is not a port. It tests -ivy-border-top-lines and the
// properties of the other sides, and -ivy-shadow-transform, which upstream
// does not support (D99).

package layout

import (
	"math"
	"testing"
)

// TestBorderLinesValues checks the values of -ivy-border-top-lines that the
// layout takes: 'none', or three or five lengths that are not negative.
func TestBorderLinesValues(t *testing.T) {
	for _, tt := range []struct {
		value string
		n     int
	}{
		{"none", 0},
		{"1px 1px 3px", 3},
		{"0.75pt 0.75pt 3pt 0.75pt 0.75pt", 5},
		{"1px 1px", 0},
		{"1px 1px 1px 1px", 0},
		{"1px -1px 3px", 0},
		{"1px red 3px", 0},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := renderPages(t, `<p style="border-top: 5px double; -ivy-border-top-lines: `+tt.value+`">x</p>`)
			_, body := pageBody(t, pages[0])
			lines, _ := body.Children[0].Style.Get("border_top_lines").(Tuple)
			if len(lines) != tt.n {
				t.Fatalf("got %d lengths, want %d", len(lines), tt.n)
			}
		})
	}
}

// TestDrawBorderLines checks that a double border with
// -ivy-border-top-lines draws its lines with their own widths, from the
// outside in, as Word draws a border thin-thick of all-gaps-word.rtf.
func TestDrawBorderLines(t *testing.T) {
	for _, tt := range []struct {
		name, lines, pixels string
	}{
		{"thin outside", "1px 1px 3px", `
            RRRRRRR
            _______
            RRRRRRR
            RRRRRRR
            RRRRRRR
            _______
            _______
        `},
		{"thick outside", "3px 1px 1px", `
            RRRRRRR
            RRRRRRR
            RRRRRRR
            _______
            RRRRRRR
            _______
            _______
        `},
		{"three lines", "1px 1px 1px 1px 1px", `
            RRRRRRR
            _______
            RRRRRRR
            _______
            RRRRRRR
            _______
            _______
        `},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertPixels(t, "border_lines_"+tt.name, tt.pixels, `
              <style>
                @page { size: 7px }
                body { margin: 0 }
                div { height: 2px; border-top: 5px double red;
                      -ivy-border-top-lines: `+tt.lines+` }
              </style>
              <body><div></div>`)
		})
	}
}

// TestDrawCollapsedBorderLines checks that a collapsed border of a table
// cell with -ivy-border-bottom-lines draws its lines from the outside of
// the cell in: the bottom border of the cell has its thin line at the
// bottom.
func TestDrawCollapsedBorderLines(t *testing.T) {
	assertPixels(t, "collapsed_border_lines", `
        _______
        _______
        RRRRRRR
        RRRRRRR
        RRRRRRR
        _______
        RRRRRRR
    `, `
      <style>
        @page { size: 7px }
        body { margin: 0 }
        table { border-collapse: collapse; width: 7px }
        td { padding: 0; height: 2px; border-bottom: 5px double red;
             -ivy-border-bottom-lines: 1px 1px 3px }
      </style>
      <table><tr><td></td></tr></table>`)
}

// TestShadowTransform checks the transform of -ivy-shadow-transform: a
// point of the box stays in place, and the others scale and skew about
// it.
func TestShadowTransform(t *testing.T) {
	pages := renderPages(t, `<p style="-ivy-shadow-transform: 1 0.5 45deg 0deg left bottom">x</p>`)
	_, body := pageBody(t, pages[0])
	tr, ok := shadowTransform(body.Children[0].Style, [4]float64{10, 20, 100, 40})
	if !ok {
		t.Fatal("expected a transform")
	}
	for _, tt := range []struct {
		x, y, wx, wy float64
	}{
		// the bottom left corner stays in place
		{10, 60, 10, 60},
		// the top left corner moves left by its height, and halves it
		{10, 20, -30, 40},
		{110, 60, 110, 60},
	} {
		x := float64(tr.SX)*tt.x + float64(tr.KX)*tt.y + float64(tr.TX)
		y := float64(tr.KY)*tt.x + float64(tr.SY)*tt.y + float64(tr.TY)
		if math.Abs(x-tt.wx) > 1e-3 || math.Abs(y-tt.wy) > 1e-3 {
			t.Errorf("(%g, %g): got (%g, %g), want (%g, %g)", tt.x, tt.y, x, y, tt.wx, tt.wy)
		}
	}
	pages = renderPages(t, `<p style="-ivy-shadow-transform: 1 1 90deg 0deg left bottom">x</p>`)
	_, body = pageBody(t, pages[0])
	if _, ok := shadowTransform(body.Children[0].Style, [4]float64{0, 0, 1, 1}); ok {
		t.Error("expected no transform for a skew of 90deg")
	}
}
