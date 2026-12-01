// This file is not a port. It tests the properties of D82:
// -ivy-page-align and -ivy-text-stroke.

package layout

import (
	"testing"
)

// blockTops returns the top of the border box of each block of the body
// of a page, in the order of the document, with the blocks inside a block
// of blocks.
func blockTops(t *testing.T, page *Box) []float64 {
	t.Helper()
	_, body := pageBody(t, page)
	var out []float64
	var walk func(box *Box)
	walk = func(box *Box) {
		for _, child := range box.Children {
			if !child.IsBlockLevel() {
				continue
			}
			if len(child.Children) == 0 {
				out = append(out, child.BorderBoxY())
				continue
			}
			walk(child)
		}
	}
	walk(body)
	return out
}

// TestPageAlign checks that -ivy-page-align moves the blocks of a page down
// by half of the space below them or by all of it, or spreads that space
// between them, and that a page that its content fills does not move. The
// page area is 80px high, from 10px.
func TestPageAlign(t *testing.T) {
	blocks := `<div style="height: 10px"></div><div><div style="height: 10px"></div>` +
		`<div style="height: 10px"></div></div>`
	for _, tt := range []struct {
		name, align, body string
		want              []float64
	}{
		{"none", "", blocks, []float64{10, 20, 30}},
		{"top", "top", blocks, []float64{10, 20, 30}},
		{"center", "center", blocks, []float64{35, 45, 55}},
		{"bottom", "bottom", blocks, []float64{60, 70, 80}},
		{"justify", "justify", blocks, []float64{10, 45, 80}},
		{"justify one", "justify", `<div style="height: 10px"></div>`, []float64{10}},
		{"full", "center", `<div style="height: 40px"></div><div style="height: 40px"></div>`, []float64{10, 50}},
		{"float", "center", `<div style="float: left; width: 5px; height: 60px"></div><div style="height: 10px"></div>`,
			[]float64{20, 20}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			align := ""
			if tt.align != "" {
				align = "-ivy-page-align: " + tt.align
			}
			pages := renderPages(t, `<style>@page { size: 100px; margin: 10px; `+align+` }
				body { margin: 0 }</style>`+tt.body)
			got := blockTops(t, pages[0])
			if len(got) != len(tt.want) {
				t.Fatalf("got the tops %v, want %v", got, tt.want)
			}
			for i := range got {
				if !approx(got[i], tt.want[i]) {
					t.Fatalf("got the tops %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// TestPageAlignJustifyHeight checks that 'justify' of -ivy-page-align makes
// a block that holds two blocks taller by the space that it adds between
// them, so that its border and its background cover them.
func TestPageAlignJustifyHeight(t *testing.T) {
	pages := renderPages(t, `<style>@page { size: 100px; margin: 10px; -ivy-page-align: justify }
		body { margin: 0 }</style>
		<div><div style="height: 10px"></div><div style="height: 10px"></div></div>`)
	_, body := pageBody(t, pages[0])
	outer := body.Children[0]
	if got, want := outer.Height, 80.0; !approx(got, want) {
		t.Errorf("got the height %v of the outer block, want %v", got, want)
	}
}

// TestTextStrokeValues checks the values of -ivy-text-stroke that the
// layout takes: a width that is not negative, and a color that is
// currentcolor when it is not given.
func TestTextStrokeValues(t *testing.T) {
	for _, tt := range []struct {
		value string
		width float64
		ok    bool
	}{
		{"none", 0, false},
		{"2px red", 2, true},
		{"1.5pt", 2, true},
		{"0 red", 0, false},
		{"-1px red", 0, false},
		{"red 2px", 0, false},
		{"2px red blue", 0, false},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := renderPages(t, `<p style="color: blue; -ivy-text-stroke: `+tt.value+`">x</p>`)
			_, body := pageBody(t, pages[0])
			width, c, ok := textStroke(body.Children[0].Style)
			if ok != tt.ok || !approx(width, tt.width) {
				t.Fatalf("got the stroke %v %t, want %v %t", width, ok, tt.width, tt.ok)
			}
			if r, _, b, _ := srgbOf(c); ok && tt.value == "1.5pt" && (r != 0 || b != 1) {
				t.Errorf("got the color %v, want the blue of currentcolor", c)
			}
		})
	}
}

// TestDrawTextStroke checks that -ivy-text-stroke fills the glyphs in the
// color of the text, and strokes their outlines in the color of the stroke
// over the fill.
func TestDrawTextStroke(t *testing.T) {
	assertPixels(t, "text_stroke", `
        zzzzzzzzzzzz
        zzzzzzzzzzzz
        zzzzzzzzzzzz
        zzzzzzzzzzzz
        zzzzBBBBzzzz
        zzRzBBBBzRzz
        zzzzBBBBzzzz
        zzzzBBBBzzzz
        zzzzzzzzzzzz
        zzzzzzzzzzzz
        zzzzzzzzzzzz
        zzzzzzzzzzzz
    `, `
      <style>
        @page { size: 12px }
        body {
          margin: 2px; color: blue; font-family: weasyprint; font-size: 8px;
          line-height: 1; -ivy-text-stroke: 2px red
        }
      </style>
      <body>X`)
}
