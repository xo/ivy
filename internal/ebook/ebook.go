// Package ebook holds the code that the formats of ebooks share: the OPF
// package of EPUB, HTMLZ and TXTZ, the style sheets that give the size of the
// page and the default fonts, the decode of text, the language of a plain
// text, the head and the first image of an HTML document, and the page that
// shows a cover image.
//
// The package reads HTML with the HTML parser of okage, as the layout does
// (D7, D21).
package ebook

import (
	"fmt"
	"math"
	"strconv"

	"github.com/xo/ivy"
)

// BookStyle is the style sheet of an ebook: a page of 6 by 9 inches, the
// size of a trade paperback, and a serif font. BookStyleFor gives it on
// another paper. The style sheets of the book
// come after it, so they can change each rule that is not important.
//
// The rules match the pages that calibre makes of an ebook with the same
// page and font. They come from measurements of the PDF files of
// ebook-convert, not from the code of calibre, which is under the GPL (D7):
//
//   - calibre takes the size and the margins of the page from its options,
//     and leaves out those of the book. It also leaves out the margins of
//     the body, and its padding on the left and on the right. It keeps the
//     padding at the top and at the bottom: a padding of 2em at the top of
//     the body moves the first line down by 22.5pt. These rules are
//     important, so that the book cannot change them.
//   - The font of the text is 15px, which is 11.25pt. calibre takes a size
//     in pixels, so a font of 11pt is not possible. calibre makes it the
//     default font size of Chromium, so a book whose root element has a
//     font size of 100% or medium has text of 15px too. A format gives
//     BookFontSize to the layout as layout.Source.FontSize for this.
//   - The normal height of a line is the one that Chromium gives the font:
//     its ascent, its descent and its line gap, each rounded to a whole
//     pixel (BrowserStyle). A line of Liberation Serif at 15px is 17px
//     high, and a line of FreeSerif is 20px high.
//   - A character that no font of the text draws takes a font of the
//     generic family sans-serif, as Chromium asks Fontconfig for it
//     (BrowserStyle): DejaVu Sans for Arabic, and a Gothic face for
//     Chinese and Japanese.
//   - A heading can end a page, and a page can break before a list, as in
//     Chromium (BrowserStyle).
//   - A header cell is centered only when its row has the initial
//     alignment, as Chromium centers th (BrowserStyle).
//   - A word that is wider than the column breaks at any letter.
//   - A line feed between two characters of Chinese or Japanese is a
//     space, as in Chromium, not removed as CSS Text 3 says
//     (-ivy-segment-break: space, D127).
//   - The letters of Arabic join across spans of different fonts, as in
//     Chromium (-ivy-letter-join: any).
//   - A pre element wraps its long lines (PreStyle).
//   - A blockquote has a margin of 1em on each side, as the style sheet of
//     calibre gives it, and not the margin of 40px at the left and at the
//     right of Chromium. A rule of the book wins.
//   - The code of the generic monospace family is 16/15 of the text, as
//     Chromium draws it.
//   - An image is at most as wide as the page area, not as its block, so
//     an image in a figure with margins can be wider than the figure. A
//     video is at most as wide as its block.
//   - An image is at most as high as the page area. An SVG image is too,
//     so that a page of the cover that shows its image in an SVG of
//     height 100% shows the whole image. calibre fits such a page, and cuts
//     a high SVG in the text over two pages, which is hard to review.
//   - An element with the attribute hidden shows, with the display that it
//     has without the attribute, such as the hidden list of a table of
//     contents of EPUB 3.
//   - A line break ends the line whatever its display, as in Chromium. A
//     book can give it display: block, which would add an empty line.
var BookStyle = BookStyleFor(ivy.Paper{})

// BookStyleFor returns the style sheet of an ebook on the paper p, with the
// margins of an ebook. The zero p is the default paper of an ebook, 6 by 9
// inches (D32).
func BookStyleFor(p ivy.Paper) string {
	w, h := BookArea(p)
	return `@page {
  size: ` + PageSize(p, "6in 9in") + ` !important;
  margin: ` + bookMarginY + ` ` + pixels(calibreMarginRight(bookPaperOf(p), bookMarginXPx, true)) + ` ` + pixels(calibreMarginBottom(bookPaperOf(p), bookMarginYPx)) + ` ` + bookMarginX + ` !important;
}
html {
  font-family: serif;
  font-size: ` + strconv.Itoa(BookFontSize) + `px;
  overflow-wrap: break-word;
  -ivy-math-size: x-height;
  -ivy-segment-break: space;
  -ivy-letter-join: any;
}
` + BrowserStyle + BodyStyle + PreStyle + `pre, code, kbd, samp, tt {
  font-size: 1.0667em;
}
blockquote {
  margin: 1em;
}
video {
  max-width: 100%;
}
img, svg {
  max-width: ` + points(w) + `;
  max-height: ` + points(h) + `;
}
` + svgPageStyle + `br {
  display: inline !important;
}
` + hiddenStyle
}

// svgPageStyle gives the html and the body elements the height of the page
// area when the body holds only an SVG image, alone or in one block, as
// calibre does. The
// block and an SVG of height 100%, as in the page of the cover of a book of
// Project Gutenberg, then fill the page area, and the SVG centers its image.
// Each :has() holds one combinator, because the selectors of okage do not
// match a relative selector with two, such as :has(> a > b).
const svgPageStyle = `html:has(> body:has(> svg:only-child)),
html:has(> body:has(> :only-child:has(> svg:only-child))),
body:has(> svg:only-child),
body:has(> :only-child:has(> svg:only-child)) {
  height: 100%;
}
`

// hiddenStyle gives an element with the attribute hidden the display of the
// default style sheet of the layout without it. The rules are in the user
// origin, so they win over the display: none of the default style sheet.
const hiddenStyle = `[hidden] {
  display: inline;
}
:is(address, article, aside, blockquote, body, center, dd, details, dir, div, dl, dt, frame, frameset, fieldset, figure, figcaption, footer, form, h1, h2, h3, h4, h5, h6, header, hgroup, hr, html, legend, listing, main, menu, nav, ol, p, plaintext, pre, section, summary, ul, xmp)[hidden] {
  display: block;
}
li[hidden] {
  display: list-item;
}
table[hidden] {
  display: table;
}
caption[hidden] {
  display: table-caption;
}
colgroup[hidden] {
  display: table-column-group;
}
col[hidden] {
  display: table-column;
}
thead[hidden] {
  display: table-header-group;
}
tbody[hidden] {
  display: table-row-group;
}
tfoot[hidden] {
  display: table-footer-group;
}
tr[hidden] {
  display: table-row;
}
:is(td, th)[hidden] {
  display: table-cell;
}
:is(colgroup, col, thead, tbody, tfoot, tr, td, th)[hidden] {
  visibility: visible;
}
`

// BookFontSize is the font size of the text of an ebook in pixels, which
// BookStyle gives the root element. It is the default font size of the
// browser too, so a format sets layout.Source.FontSize to it with
// BookStyle.
const BookFontSize = 15

// BookMediaType is the media type of the style sheets of an ebook. calibre
// applies the rules of @media screen of a book and leaves out those of
// @media print, as a reading system does, so an ebook takes the rules that
// its author made for the screen. calibre also applies the rules of @media
// amzn-kf8, the media type of a Kindle of the format KF8, and of @media
// not print.
const BookMediaType = "screen, amzn-kf8"

// BodyStyle is the rule of the body that calibre applies to each book and
// each document that it converts: the body has no margin, and no padding on
// the left and on the right. BookStyle holds it. A format that calibre
// converts with the page of PaperStyle, such as CHM, Markdown or text, adds
// it after PaperStyle. Without it, the body of HTML has a margin of 8px,
// and the text starts 6pt to the right of the text of calibre.
const BodyStyle = `body {
  margin: 0 !important;
  padding-left: 0 !important;
  padding-right: 0 !important;
}
`

// PreStyle wraps the long lines of a pre element, as calibre does with each
// book and each document that it converts. In calibre, a line of a pre
// element of EPUB or HTML that is wider than the page breaks at a space,
// and a pre element with the style white-space: pre does not. So the rule
// is not important, and a white-space of the book wins. BookStyle holds
// it. Without it, a long line of a pre element makes the layout shrink the
// whole document, as Chromium does, and the text of each page is smaller
// than in calibre.
const PreStyle = `pre {
  white-space: pre-wrap;
}
`

// ClipStyle clips the content of a page to its page area, as Chromium does
// when it prints: a heading with a negative margin-left loses the part of
// its text that is left of the page area, as in the PDF files of calibre of
// 7zip/chm/7zip.chm. The overflow of the root element goes to the page
// (CSS 2, 11.1.1), and the page clips its content to its padding box, the
// page area. A format adds it after BrowserStyle. A cover page that shows
// its image over the margins must not take it.
const ClipStyle = `html {
  overflow: hidden;
}
`

// BrowserStyle gives the text the line height and the fallback fonts of
// Chromium, which calibre and the browsers lay out with: the normal height
// of a line is the ascent, the descent and the line gap of its font, each
// rounded to a whole pixel (-ivy-line-normal: browser), and a character
// that no font of the text draws takes a font of the generic family
// sans-serif (-ivy-font-fallback: browser). The first line or image of a
// page that does not fit below the top margin of its block goes to the
// next page, and leaves that page blank (-ivy-page-top-space: browser), as
// Chromium does with an image of the height of the page in a figure. A
// block whose lines cannot satisfy both orphans and widows at a page
// break keeps the lines that orphans needs on the page, as Chromium breaks
// a paragraph of 3 lines with 2 lines on the page, and does not go to the
// next page whole (-ivy-orphans-widows: browser). A
// heading can end a page, and it can break over two pages: the default
// style sheet of Chromium does not keep it with the next block, as the one
// of WeasyPrint does. A page can break before a list too, as in Chromium:
// the default style sheet of WeasyPrint keeps a list with the block before
// it, so the last lines of that block go to the next page with the list.
// BookStyle holds it. A format that calibre or Chrome converts with the page of
// PaperStyle, such as CHM, Markdown or text, adds it after PaperStyle.
const BrowserStyle = `html {
  -ivy-line-normal: browser;
  -ivy-font-fallback: browser;
  -ivy-page-top-space: browser;
  -ivy-orphans-widows: browser;
}
h1, h2, h3, h4, h5, h6 {
  break-after: auto;
  break-inside: auto;
}
ol, ul {
  break-before: auto;
}
th {
  text-align: -ivy-internal-center;
}
`

// The default paper of an ebook, and the margins of its pages in points
// and as CSS lengths. calibre gets margins of 0.5 inch at the sides and 0.6
// inch at the top and the bottom. Chromium rounds each margin of a page
// down to a whole pixel, so the margin of 0.6 inch, 57.6px, is 57px, as the
// PDF files of calibre show: the first line of a page is 0.6px higher than
// with 57.6px, and a page holds 1.2px more.
var bookPaper = ivy.Paper{Width: 432, Height: 648}

const (
	bookMarginXPt = 36
	bookMarginXPx = 48
	bookMarginYPt = 42.75
	bookMarginX   = "0.5in"
	bookMarginY   = "57px"
)

// bookMarginYPx is the margin of an ebook at the top and at the bottom of a
// page, in pixels.
const bookMarginYPx = 57

// calibreMarginBottom returns the margin in pixels at the bottom of a page
// of the paper p that gives the page the height of the page area of
// calibre, when the page has a margin of m whole pixels at the top and at
// the bottom. calibre prints on a page whose height is the height of the
// paper rounded down to a whole point, and then to a whole pixel. Its page
// of A4, 841.89pt high, is 1121px high, and not 1122.52px, so its page
// area is 1.52px lower than the paper less the margins. The margin at the
// bottom takes these 1.52px. The PDF files of calibre show it on A4, A4 in
// landscape, US Letter and the paper of 6 by 9 inches.
func calibreMarginBottom(p ivy.Paper, m float64) float64 {
	h := paperHeight(p)
	return m + h*96/72 - math.Round(math.Floor(h)*96/72)
}

// paperHeight returns the height of the paper p in points, as PageSize
// writes it. The float32 841.89 is 841.8900146, and with it the page area
// of A4 is a little lower than 1007px, so a line that ends at the bottom
// of the page area does not fit.
func paperHeight(p ivy.Paper) float64 {
	h, err := strconv.ParseFloat(strconv.FormatFloat(float64(p.Height), 'f', -1, 32), 64)
	if err != nil {
		return float64(p.Height)
	}
	return h
}

// calibreMarginRight returns the margin in pixels at the right of a page
// of the paper p that gives the page the width of the page area of
// calibre, when the page has a margin of m whole pixels at the left and at
// the right. The PDF files of calibre 9.19 show these steps, for any width
// that they tested:
//
//  1. The width of the paper is rounded to 0.01 mm, and then rounded down
//     to a whole point (calibrePoints).
//  2. This width is rounded to a dot of 300 dots per inch, with a half dot
//     rounded down. The PDF file has this width.
//  3. The page area is this width less the margins, rounded up to a whole
//     pixel.
//
// The page area of A4 is then 698px wide, and not 697.71px, and the one of
// A4 in landscape is 1026px wide, and not 1026.52px. US Letter and the
// paper of 6 by 9 inches keep their width.
//
// With book set, the page area is the one of a book (calibreBookArea).
func calibreMarginRight(p ivy.Paper, m float64, book bool) float64 {
	w := float64(p.Width) * 96 / 72
	dots := math.Ceil(calibrePoints(float64(p.Width))*300/72 - 0.5)
	area := (dots - m*2*300/96) * 96 / 300
	if book {
		area = calibreBookArea(area)
	} else {
		area = math.Ceil(area - 1e-9)
	}
	return max(w-m-area, 0)
}

// calibreBookArea returns the width in pixels of the page area of a book
// in calibre 9.19, from the width area of step 3 of calibreMarginRight
// before it is rounded. In most files of the books of the review, calibre
// justifies the lines to the whole pixels of area and 63/64px more, such
// as 720.98px on US Letter, and not 720px. But a line of 720.996px fits on
// page 337 of gutenberg/epub/pg24264-images-3.epub in calibre on US
// Letter: 47 ideographs of 15px, two quotation marks and a space of
// Liberation Serif. So a line fits in the whole pixels of area and 1px
// more: 721px on US Letter, 698px on A4 and 1026px on A4 in landscape. The
// PDF files show that a file takes this width when a justified line of the
// file almost fills the width of step 3. The other files, such as a file
// with no justified text, keep the width of step 3. The style sheet cannot
// tell the two apart, and a long book almost always has such a line, so a
// book takes this width (D131).
func calibreBookArea(area float64) float64 {
	return math.Floor(area+1e-9) + 1
}

// calibrePoints returns the length v in points as calibre rounds the size
// of its paper: v in millimeters rounded to 0.01 mm, then rounded down to
// a whole point.
func calibrePoints(v float64) float64 {
	mm := math.Round(v*2540/72) / 100
	return math.Floor(mm*72/25.4 + 1e-6)
}

// CalibreMarginStyle returns a rule of @page that gives a document that
// calibre converts with the page of PaperStyleFor(p), such as CHM or text,
// the page area of calibre on the paper p (calibreMarginRight and
// calibreMarginBottom). It comes after the style sheet of the page.
func CalibreMarginStyle(p ivy.Paper) string {
	if p.Width <= 0 || p.Height <= 0 {
		p = ivy.Letter
	}
	return `@page {
  margin-right: ` + pixels(calibreMarginRight(p, 72, false)) + `;
  margin-bottom: ` + pixels(calibreMarginBottom(p, 72)) + `;
}
`
}

// pixels returns v as a CSS length in pixels.
func pixels(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + "px"
}

// bookPaperOf returns p, or the default paper of an ebook if p is zero.
func bookPaperOf(p ivy.Paper) ivy.Paper {
	if p.Width <= 0 || p.Height <= 0 {
		return bookPaper
	}
	return p
}

// BookArea returns the size in points of the page area of an ebook on the
// paper p: the page less its margins, as BookStyleFor gives them. The zero
// p is the default paper of an ebook, with a page area of 5 by 7.8125
// inches.
func BookArea(p ivy.Paper) (width, height float64) {
	p = bookPaperOf(p)
	right := calibreMarginRight(p, bookMarginXPx, true) * 72 / 96
	bottom := calibreMarginBottom(p, bookMarginYPx) * 72 / 96
	return max(float64(p.Width)-bookMarginXPt-right, 1), max(paperHeight(p)-bookMarginYPt-bottom, 1)
}

// PageSize returns the value of the property size of @page for the paper
// p, such as "595.28pt 841.89pt", or def if p is zero.
func PageSize(p ivy.Paper, def string) string {
	if p.Width <= 0 || p.Height <= 0 {
		return def
	}
	return points(float64(p.Width)) + " " + points(float64(p.Height))
}

// points returns v as a CSS length in points.
func points(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 32) + "pt"
}

// PaperStyle is the style sheet of a document that is not an ebook, such as
// a web page: a page of US Letter, and a serif font. PaperStyleFor gives it
// on another paper.
var PaperStyle = PaperStyleFor(ivy.Paper{})

// PaperStyleFor returns the style sheet of a document that is not an ebook
// on the paper p, with margins of 0.75 inch. The zero p is US Letter (D32).
// The size of the page is not important, so a document that gives the size
// of its pages keeps it.
func PaperStyleFor(p ivy.Paper) string {
	return `@page {
  size: ` + PageSize(p, "letter") + `;
  margin: 0.75in;
}
html {
  font-family: serif;
  font-size: 12pt;
}
img, svg, video {
  max-width: 100%;
}
`
}

// Recover turns a panic into an error that wraps ivy.ErrFormat, and sets
// *err to it. A function defers it at a public entry point (D5, D18):
//
//	defer ebook.Recover("opening epub", &err)
//
// A fuzz test still sees the panic in the text of the error.
func Recover(what string, err *error) {
	if p := recover(); p != nil {
		*err = fmt.Errorf("%s: panic: %v: %w", what, p, ivy.ErrFormat)
	}
}
