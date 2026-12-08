package layout

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
)

// The tests of this file come from the faults that the visual review found
// in the documents of Office, which the layout lays out as HTML.

// reviewBook returns a book of the document doc.
func reviewBook(doc string) *Book {
	fsys := fstest.MapFS{"a.html": &fstest.MapFile{Data: []byte(doc)}}
	return NewBook(Source{FS: fsys, Documents: []string{"a.html"}}, BookOptions{})
}

// reviewPage renders page n of the book at 72 dots per inch, so that a
// pixel is a point.
func reviewPage(t *testing.T, b *Book, n int) image.Image {
	t.Helper()
	p, err := b.Page(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(context.Background(), p, 72, color.White)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// pixelAt returns the color of the pixel of img at (x, y).
func pixelAt(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// darkIn reports whether the rectangle r of img holds a dark pixel.
func darkIn(img image.Image, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if c := pixelAt(img, x, y); c.R < 100 && c.G < 100 && c.B < 100 {
				return true
			}
		}
	}
	return false
}

// TestSplitRowHeight checks that a row with a height splits at the end of a
// page, as Word and LibreOffice split it, and does not move whole to the
// next page.
func TestSplitRowHeight(t *testing.T) {
	b := reviewBook(`<!DOCTYPE html><html><head><style>@page { size: 200pt 200pt; margin: 10pt }
p { margin: 0; font-size: 12pt; line-height: 14pt } td { padding: 0 }</style></head><body>
<div style="height: 150pt"></div>
<table style="border-collapse: collapse; width: 100%"><tr style="height: 45pt"><td><p>one</p><p>two</p><p>three</p></td></tr></table>
</body></html>`)
	n, err := b.PageCount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 2 pages, got %d", n)
	}
	// the first line of the row is on the first page, below the block
	if !darkIn(reviewPage(t, b, 0), image.Rect(10, 160, 100, 175)) {
		t.Error("expected the first line of the row on the first page")
	}
}

// TestMarginBoxBehind checks that a box of a margin box with a negative
// z-index draws behind the content of the page, as the watermark of a
// header of Word does.
func TestMarginBoxBehind(t *testing.T) {
	b := reviewBook(`<!DOCTYPE html><html><head><style>@page { size: 200pt 200pt; margin: 40pt; @top-center { content: element(h); width: 100% } }
</style></head><body>
<div style="position: running(h)"><div style="position: absolute; left: 0; top: 60pt; width: 100pt; height: 60pt; background: #00ff00; z-index: -1"></div></div>
<div style="height: 50pt; background: #000000"></div>
</body></html>`)
	img := reviewPage(t, b, 0)
	// the black block of the page is over the green box
	if c := pixelAt(img, 60, 70); c.G > 60 {
		t.Errorf("expected the black block over the green box at (60, 70), got %v", c)
	}
	// the green box shows below the black block
	if c := pixelAt(img, 60, 110); c.G < 200 || c.R > 60 {
		t.Errorf("expected the green box at (60, 110), got %v", c)
	}
}

// TestJustifyPreWrap checks that a text of white-space: pre-wrap is
// justified, as the documents of Word are.
func TestJustifyPreWrap(t *testing.T) {
	b := reviewBook(`<!DOCTYPE html><html><head><style>@page { size: 300pt 200pt; margin: 20pt }
p { margin: 0; font-size: 12pt; text-align: justify; white-space: pre-wrap }</style></head><body>
<p>Some text that is long enough to wrap onto more than one line in the paragraph so that it shows justification.</p>
</body></html>`)
	img := reviewPage(t, b, 0)
	// the first line reaches the right edge of the page area, at 280
	if !darkIn(img, image.Rect(272, 20, 280, 36)) {
		t.Error("expected the first line to reach the right edge")
	}
}

// TestJustifyLeadingSpaces checks that the spaces at the start of a line of
// a justified text of pre-wrap keep their width, as Word keeps the spaces
// that indent the paragraphs of poi/doc/bug50955.doc.
func TestJustifyLeadingSpaces(t *testing.T) {
	b := reviewBook(`<!DOCTYPE html><html><head><style>@page { size: 300pt 200pt; margin: 20pt }
p { margin: 0; font-size: 12pt; line-height: 20pt; text-align: justify; white-space: pre-wrap }</style></head><body>
<p>     Some text that is long enough to wrap onto more than one line in the paragraph so that it shows justification.</p>
<p>     Short</p>
</body></html>`)
	img := reviewPage(t, b, 0)
	// left returns the first column of a dark pixel in the rows from y to
	// y+20
	left := func(y int) int {
		for x := 20; x < 280; x++ {
			if darkIn(img, image.Rect(x, y, x+1, y+20)) {
				return x
			}
		}
		return -1
	}
	// the second paragraph starts after the 3 lines of the first one
	justified, short := left(20), left(80)
	if justified < 0 || justified != short {
		t.Errorf("got the first line at %d and the short line at %d, want the same indent", justified, short)
	}
}

// TestFloatInMargin checks that a float in the margin, which leaves the
// whole width to the lines beside it, does not move a line that is wider
// than the width below it, as a frame of Word in the margin of
// libreoffice/doc/tdf36711-inline-frames.doc does not.
func TestFloatInMargin(t *testing.T) {
	body := blockBody(t, `
      <style>
        @page { size: 400px 400px; margin: 0 0 0 150px }
        body { margin: 0 }
        p { margin: 0; font-size: 10px }
      </style>
      <div style="width: 100px; float: left; margin: 0 10px 10px -140px"><p>x y</p></div>
      <p>`+strings.Repeat("w", 60)+`</p>`)
	if len(body.Children) != 2 || len(body.Children[1].Children) == 0 {
		t.Fatalf("got %d children of the body, want the float and the paragraph", len(body.Children))
	}
	if y := body.Children[1].Children[0].PositionY; y != 0 {
		t.Errorf("got the line at %g, want it beside the float at 0", y)
	}
}

// TestCellAbsolute checks that a box of a cell that is absolutely
// positioned at the top of the cell stays there when the cell aligns its
// content to the bottom.
func TestCellAbsolute(t *testing.T) {
	b := reviewBook(`<!DOCTYPE html><html><head><style>@page { size: 200pt 200pt; margin: 10pt }</style></head><body>
<table style="border-collapse: collapse; width: 100pt"><tr style="height: 150pt"><td style="position: relative; vertical-align: bottom; padding: 0">
<div style="position: absolute; left: 0; top: 0; width: 50pt; height: 20pt; background: #000000"></div></td></tr></table>
</body></html>`)
	img := reviewPage(t, b, 0)
	if !darkIn(img, image.Rect(15, 12, 50, 28)) {
		t.Error("expected the box at the top of the cell")
	}
	if darkIn(img, image.Rect(15, 140, 50, 160)) {
		t.Error("expected no box at the bottom of the cell")
	}
}

// TestBreakWordAfterMarker checks that overflow-wrap: break-word breaks a
// long word after the marker of a footnote, which holds no break
// opportunity, as the long word of a footnote of
// libreoffice/odt/tdf145826.odt breaks in LibreOffice. A word after a
// space still goes to the next line whole.
func TestBreakWordAfterMarker(t *testing.T) {
	word := strings.Repeat("z", 100)
	pages := renderPages(t, `
    <style>
      @page { size: 100px 100px }
      body { font-family: weasyprint; font-size: 2px; line-height: 1; overflow-wrap: break-word }
      .fn { float: footnote }
    </style>
    <p>a<span class="fn">`+word+`</span> <span>b </span>`+word+`</p>`)
	var area *Box
	for _, child := range pages[0].Children {
		if child.Kind == KindFootnoteArea {
			area = child
		}
	}
	if area == nil || len(area.Children) != 1 {
		t.Fatal("expected a footnote area with one footnote")
	}
	if lines := area.Children[0].Children; len(lines) != 3 || lines[0].Width > 100 {
		t.Errorf("got %d lines of the footnote, want the word in 3 lines of at most 100px", len(lines))
	}
	html := unpack(t, pages[0], 2)[0]
	p := unpack(t, unpack(t, html, 1)[0], 1)[0]
	var first strings.Builder
	if len(p.Children) > 0 {
		p.Children[0].Descendants(func(d *Box) bool {
			first.WriteString(d.Text)
			return true
		})
	}
	if len(p.Children) != 3 || first.String() != "a1 b" {
		t.Errorf("got %d lines of the paragraph and the first line %q, want the first line a1 b and the word in 2 lines", len(p.Children), first.String())
	}
}

// TestSyntheticSmallCaps checks that a face without small capitals draws
// the lowercase letters of small-caps as smaller capitals, as LibreOffice
// draws the headings of libreoffice/odt/tdf116501.odt, and all the letters
// of all-small-caps. Go Regular has no small capitals. The test font
// weasyprint has them, and draws them itself.
func TestSyntheticSmallCaps(t *testing.T) {
	pages := renderPages(t, `
    <style>
      @page { size: 200px 100px }
      body { font-family: Go; font-size: 10px; line-height: 1 }
    </style>
    <p style="font-variant: small-caps">Ab, cD</p><p style="font-variant-caps: all-small-caps">Ab</p>
    <p style="font-variant: small-caps; font-family: weasyprint">Ab</p>`)
	html := unpack(t, pages[0], 1)[0]
	body := unpack(t, html, 1)[0]
	if len(body.Children) != 3 {
		t.Fatalf("got %d paragraphs, want 3", len(body.Children))
	}
	for i, want := range []string{"A:10 B, C:8 D:10", "AB:8", "Ab:10"} {
		var got []string
		body.Children[i].Descendants(func(d *Box) bool {
			if d.Kind == KindText {
				got = append(got, fmt.Sprintf("%s:%g", d.Text, num(d.Style.Get("font_size"))))
			}
			return true
		})
		if s := strings.Join(got, " "); s != want {
			t.Errorf("paragraph %d: got the runs %q, want %q", i, s, want)
		}
	}
}
