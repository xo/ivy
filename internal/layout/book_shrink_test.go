package layout

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
)

// shrinkBook returns a book of documents whose bodies are the bodies of
// bodies, on pages of 100 by 80 pixels with a page area of 80 by 60
// pixels, that a book shrinks by up to most (D92).
func shrinkBook(bodies []string, most float64) Source {
	fsys := fstest.MapFS{}
	docs := make([]string, len(bodies))
	for i, body := range bodies {
		docs[i] = fmt.Sprintf("c%d.xhtml", i)
		fsys[docs[i]] = &fstest.MapFile{Data: []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body>` + body + `</body></html>`)}
	}
	return Source{FS: fsys, Documents: docs, StyleSheets: []string{bookStyle}, MaxShrink: most}
}

// shrinkBodies are documents whose content is 100, 200, 80 and 200 pixels
// wide, the last one in a block whose overflow is hidden. A document of
// lines of 10 pixels follows each one, with 30 lines.
var shrinkBodies = []string{
	`<div style="width: 100px; height: 5px"></div>`,
	`<div style="width: 200px; height: 5px"></div>`,
	`<div style="height: 5px"></div>`,
	`<div style="overflow: hidden"><div style="width: 200px; height: 5px"></div></div>`,
	`<div style="width: 120px; height: 5px"></div>` + repeatLines(30),
}

// repeatLines returns n lines of text in blocks of 10 pixels.
func repeatLines(n int) string {
	s := ""
	for i := range n {
		s += fmt.Sprintf(`<div style="height: 10px">%d</div>`, i)
	}
	return s
}

// TestBookShrink checks that a book lays out a document whose content is
// wider than the page area on a page area that is that much larger, at
// most MaxShrink times, and draws its pages at the size of the page, as
// Chromium prints (D92).
func TestBookShrink(t *testing.T) {
	ctx := context.Background()
	// The scale of each document of shrinkBodies, and its number of pages:
	// the last one has 30 lines of 10 pixels and a block of 5 pixels on
	// page areas of 60 × 1.5 = 90 pixels.
	want := []float64{1.25, 1.5, 1, 1, 1.5}
	wantPages := []int{1, 1, 1, 1, 4}
	for _, count := range []bool{false, true} {
		b := NewBook(shrinkBook(shrinkBodies, ShrinkFactor), BookOptions{})
		if count {
			// PageCount counts the documents at the same time, with
			// countAlone.
			if _, err := b.PageCount(ctx); err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for i, bd := range b.docs {
			p, err := b.Page(ctx, n)
			if err != nil {
				t.Fatal(err)
			}
			bp := p.(*bookPage)
			if bd.scale != want[i] || bp.layoutScale() != want[i] {
				t.Errorf("count %t: document %d has the scale %g, page %d has %g, want %g", count, i, bd.scale, n+1, bp.layoutScale(), want[i])
			}
			if w, h := p.Size(); math.Abs(float64(w)-75) > 1e-3 || math.Abs(float64(h)-60) > 1e-3 {
				t.Errorf("count %t: page %d is %g × %g points, want 75 × 60", count, n+1, w, h)
			}
			if got, area := bp.box.Width, 80*want[i]; math.Abs(got-area) > 1e-6 {
				t.Errorf("count %t: page area of page %d is %g pixels wide, want %g", count, n+1, got, area)
			}
			pages, err := b.count(ctx, bd)
			if err != nil {
				t.Fatal(err)
			}
			if pages != wantPages[i] {
				t.Errorf("count %t: document %d has %d pages, want %d", count, i, pages, wantPages[i])
			}
			n += pages
		}
	}
}

// TestBookShrinkOff checks that a book without MaxShrink keeps the size
// of the pages of a wide document.
func TestBookShrinkOff(t *testing.T) {
	ctx := context.Background()
	b := NewBook(shrinkBook(shrinkBodies[:1], 0), BookOptions{})
	p, err := b.Page(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bp := p.(*bookPage); bp.layoutScale() != 1 || bp.box.Width != 80 {
		t.Errorf("page has the scale %g and a page area of %g pixels, want 1 and 80", bp.layoutScale(), bp.box.Width)
	}
}

// TestBookShrinkDraw checks that a shrunk page draws its content inside
// the page: a block as wide as the content of the document reaches the
// right edge of the page area, and not past it.
func TestBookShrinkDraw(t *testing.T) {
	ctx := context.Background()
	src := shrinkBook([]string{`<div style="width: 120px; height: 30px; background: black"></div>`}, ShrinkFactor)
	b := NewBook(src, BookOptions{})
	p, err := b.Page(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !inked(t, p) {
		t.Fatal("page has no ink")
	}
	img, err := ivy.RenderImage(ctx, p, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	// At 96 dpi, a pixel of CSS is a pixel of the image. The block is 120
	// pixels wide at the scale 1.5, so it spans the page area, from 10 to
	// 90, and it is 20 pixels high.
	for _, c := range []struct {
		x, y int
		ink  bool
	}{
		{11, 11, true}, {88, 11, true}, {88, 28, true},
		{92, 11, false}, {50, 33, false},
	} {
		r, g, bl, _ := img.At(c.x, c.y).RGBA()
		if ink := r < 0x8000 && g < 0x8000 && bl < 0x8000; ink != c.ink {
			t.Errorf("pixel (%d, %d) has ink %t, want %t", c.x, c.y, ink, c.ink)
		}
	}
}

// TestBookFontSize checks that Source.FontSize is the default font size of
// the documents of a book: the initial font size and the size of medium,
// with the sizes of the other keywords that calibre gives for it, and the
// minimum font size of calibre.
func TestBookFontSize(t *testing.T) {
	ctx := context.Background()
	body := `<p id="a">a</p><p id="b" style="font-size: small">b</p><p id="c" style="font-size: x-large">c</p>` +
		`<p id="d" style="font-size: medium">d</p><p id="e" style="font-size: initial">e</p>` +
		`<p id="f" style="font-size: smaller">f</p><p id="g" style="font-size: larger">g</p>` +
		`<p id="h" style="font-size: 6px">h</p><p id="i" style="font-size: 0">i</p>`
	for _, c := range []struct {
		size float64
		root string
		want map[string]float64
	}{
		{0, "", map[string]float64{"a": 16, "b": 16 * 8.0 / 9, "c": 24, "d": 16, "e": 16, "f": 16 * 8.0 / 9, "g": 16 * 6.0 / 5, "h": 6, "i": 0}},
		{15, "", map[string]float64{"a": 15, "b": 12, "c": 21, "d": 15, "e": 15, "f": 12.5, "g": 18, "h": 8, "i": 0}},
		{15, "html { font-size: 100% }", map[string]float64{"a": 15}},
		{15, "html { font-size: 62.5% }", map[string]float64{"a": 9.375}},
		{20, "", map[string]float64{"a": 20, "b": 16, "c": 28}},
	} {
		src := shrinkBook([]string{`<style>` + c.root + `</style>` + body}, 0)
		src.StyleSheets = []string{`@page { size: 400px 400px } body { margin: 0 } p { margin: 0 }`}
		src.FontSize = c.size
		p, err := NewBook(src, BookOptions{}).Page(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]float64{}
		var walk func(b *Box)
		walk = func(b *Box) {
			if b.Element != nil && b.ElementTag == "p" {
				id, _ := b.Element.Get("id")
				got[id] = num(b.Style.Get("font_size"))
			}
			for _, child := range b.Children {
				walk(child)
			}
		}
		walk(p.(*bookPage).box)
		for id, want := range c.want {
			if math.Abs(got[id]-want) > 1e-9 {
				t.Errorf("font size %g, %q: p#%s is %g pixels, want %g", c.size, c.root, id, got[id], want)
			}
		}
	}
}
