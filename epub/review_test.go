package epub

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/ebook/ebooktest"
	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file come from the faults that the visual review found
// in the books of EPUB, against the pages of calibre.

// oneDocumentBook returns the entries of a book of EPUB 3 without a cover,
// whose spine holds the document OEBPS/a.xhtml with the text doc.
func oneDocumentBook(doc string) []fixture.Entry {
	const opf = `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">` + uuid + `</dc:identifier>
    <dc:title>T</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="a"/></spine>
</package>`
	return []fixture.Entry{
		{Name: "mimetype", Data: []byte("application/epub+zip"), Store: true},
		{Name: "META-INF/container.xml", Data: []byte(containerXML("OEBPS/content.opf"))},
		{Name: "OEBPS/content.opf", Data: []byte(opf)},
		{Name: "OEBPS/a.xhtml", Data: []byte(doc)},
	}
}

// The page of 6 by 9 inches at 96 dots per inch, and its page area inside
// the margins of 0.5 and 0.6 inches of an ebook.
var (
	bookPage = image.Rect(0, 0, 576, 864)
	bookArea = image.Rect(48, 58, 528, 806)
)

// TestScreenMedia checks that a book takes the rules of @media screen and
// not those of @media print, as calibre does.
func TestScreenMedia(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title><style>
@media screen { div.s { height: 100px; background: black } }
@media print { div.p { height: 100px; background: black } }
</style></head><body><div class="p"></div><div class="s"></div></body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	// the block of screen is at the top of the page area, and the block of
	// print is not there
	if ink := ebooktest.Ink(img, image.Rect(60, 70, 500, 150)); ink < 30000 {
		t.Errorf("expected the black block of @media screen at the top, got %d pixels of ink", ink)
	}
	if ink := ebooktest.Ink(img, image.Rect(60, 170, 500, 250)); ink != 0 {
		t.Errorf("expected no block of @media print, got %d pixels of ink", ink)
	}
}

// TestHiddenShows checks that an element with the attribute hidden shows,
// as calibre shows the hidden lists of a table of contents of EPUB 3.
func TestHiddenShows(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head>
<body><div hidden="hidden" style="height: 100px; background: black"></div></body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	if ink := ebooktest.Ink(img, image.Rect(60, 70, 500, 150)); ink < 30000 {
		t.Errorf("expected the hidden block to show, got %d pixels of ink", ink)
	}
}

// TestNamespaceSelector checks that a selector with the prefix of an
// @namespace rule matches the attribute epub:type.
func TestNamespaceSelector(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>t</title><style>
@namespace epub "http://www.idpf.org/2007/ops";
div[epub|type~='x'] { height: 100px; background: black }
</style></head><body><div epub:type="x"></div></body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	if ink := ebooktest.Ink(img, image.Rect(60, 70, 500, 150)); ink < 30000 {
		t.Errorf("expected the block that the selector matches, got %d pixels of ink", ink)
	}
}

// TestKindleMedia checks that a book takes the rules of @media amzn-kf8
// and of @media not print, as calibre does, and not those of @media not
// screen.
func TestKindleMedia(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title><style>
@media amzn-kf8 { div.k { height: 100px; background: black } }
@media not print { div.n { height: 100px; background: black } }
@media not screen { div.s { height: 100px; background: black } }
</style></head><body><div class="k"></div><div class="s"></div><div class="n"></div></body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	if ink := ebooktest.Ink(img, image.Rect(60, 70, 500, 250)); ink < 2*30000 {
		t.Errorf("expected the blocks of @media amzn-kf8 and not print at the top, got %d pixels of ink", ink)
	}
	if ink := ebooktest.Ink(img, image.Rect(60, 270, 500, 350)); ink != 0 {
		t.Errorf("expected no block of @media not screen, got %d pixels of ink", ink)
	}
}

// TestQualifiedAttributeSelector checks that a selector of the qualified
// name epub:type matches the attribute, as calibre reads XHTML as HTML. The
// navigation document of a sample of EPUB 3 hides its list of pages so.
func TestQualifiedAttributeSelector(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>t</title><style>
nav[epub\:type~='page-list'] { display: none }
</style></head><body><nav epub:type="page-list" hidden="hidden"><div style="height: 100px; background: black"></div></nav></body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	if ink := ebooktest.Ink(img, image.Rect(60, 70, 500, 150)); ink != 0 {
		t.Errorf("expected no list of pages, got %d pixels of ink", ink)
	}
}

// TestSVGOnlyPage checks that a document that holds only an SVG image in a
// block of height 100%, as the page of the cover of a book of Project
// Gutenberg, fills the page area, as calibre does, and that the SVG fits
// its image in the page area.
func TestSVGOnlyPage(t *testing.T) {
	d := mustOpen(t, oneDocumentBook(`<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Cover</title><style>
div { background-color: black; height: 100%; text-align: center }
</style></head><body>
  <div>
    <svg xmlns="http://www.w3.org/2000/svg" height="100%" width="100%" preserveAspectRatio="xMidYMid meet" viewBox="0 0 100 300">
      <rect width="100" height="300" fill="white"/>
    </svg>
  </div>
</body></html>`))
	img := ebooktest.RenderPage(t, d, 0)
	// the black block fills the page area to its bottom, beside the white
	// image, and nothing draws below the page area
	if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X, 780, bookArea.Min.X+50, 800)); ink != 50*20 {
		t.Errorf("expected the black block at the bottom of the page area, got %d pixels of ink", ink)
	}
	if ink := ebooktest.Ink(img, image.Rect(270, 70, 306, 790)); ink != 0 {
		t.Errorf("expected the white image in the middle of the page area, got %d pixels of ink", ink)
	}
	if ink := ebooktest.Ink(img, image.Rect(bookPage.Min.X, 820, bookPage.Max.X, bookPage.Max.Y)); ink != 0 {
		t.Errorf("expected no ink below the page area, got %d pixels", ink)
	}
}

// TestImageWiderThanBlock checks that an image wider than its block and not
// wider than the page area keeps its width, as calibre shows the
// advertisement of accessible-epub-3.epub in a figure with margins of 40px.
func TestImageWiderThanBlock(t *testing.T) {
	entries := append(oneDocumentBook(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head>
<body><div style="margin: 0 100px"><img src="pic.png" alt="" style="display: block"/></div></body></html>`),
		fixture.Entry{Name: "OEBPS/pic.png", Data: fixture.PNG(300, 20, color.Black)})
	img := ebooktest.RenderPage(t, mustOpen(t, entries), 0)
	// the image is 300px wide from the margin of 100px, past the 280px of
	// its block
	y := bookArea.Min.Y + 5
	if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X+100, y, bookArea.Min.X+400, y+10)); ink != 300*10 {
		t.Errorf("expected the image 300px wide, got %d pixels of ink", ink)
	}
}

// TestFakeMargins checks the fake margins of calibre: a div that holds 5
// paragraphs loses its left margin, and the paragraphs and a group of
// sibling divs keep their margins.
func TestFakeMargins(t *testing.T) {
	const span = `<span style="display: inline-block; width: 40px; height: 20px; background: black"></span>`
	doc := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title><style>
div, p { margin: 0 0 4px 2em; height: 20px }
div.s { margin-left: 100px; height: auto }
p { margin-left: 0 }
p.i { margin-left: 50px }
</style></head><body>
` + strings.Repeat(`<div>`+span+`</div>`, 6) + `
<div class="s">` + strings.Repeat(`<p>`+span+`</p>`, 4) + `<p class="i">` + span + `</p></div>
</body></html>`
	img := ebooktest.RenderPage(t, mustOpen(t, oneDocumentBook(doc)), 0)
	// the six divs keep their margin of 2em at 15px, 30px
	for i := range 6 {
		y := bookArea.Min.Y + 24*i + 4
		if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X, y, bookArea.Min.X+25, y+12)); ink != 0 {
			t.Errorf("div %d: expected it to keep its margin, got %d pixels of ink at the edge", i, ink)
		}
	}
	// the paragraphs of the div start at the left edge of the page
	// area
	for i := range 4 {
		y := bookArea.Min.Y + 24*(i+6) + 4
		if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X, y, bookArea.Min.X+30, y+12)); ink != 30*12 {
			t.Errorf("paragraph %d: expected it at the left edge, got %d pixels of ink", i, ink)
		}
	}
	// the last paragraph keeps its own margin of 50px
	y := bookArea.Min.Y + 24*10 + 4
	if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X, y, bookArea.Min.X+45, y+12)); ink != 0 {
		t.Errorf("expected the last paragraph to keep its margin, got %d pixels of ink at the edge", ink)
	}
	if ink := ebooktest.Ink(img, image.Rect(bookArea.Min.X+55, y, bookArea.Min.X+85, y+12)); ink != 30*12 {
		t.Errorf("expected the last paragraph after its margin, got %d pixels of ink", ink)
	}
}
