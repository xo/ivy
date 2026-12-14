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
//   - A heading can end a page, as in Chromium (BrowserStyle).
//   - A word that is wider than the column breaks at any letter.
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
  margin: ` + bookMarginY + ` ` + bookMarginX + ` !important;
}
html {
  font-family: serif;
  font-size: ` + strconv.Itoa(BookFontSize) + `px;
  overflow-wrap: break-word;
}
` + BrowserStyle + BodyStyle + `pre, code, kbd, samp, tt {
  font-size: 1.0667em;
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

// BrowserStyle gives the text the line height and the fallback fonts of
// Chromium, which calibre and the browsers lay out with: the normal height
// of a line is the ascent, the descent and the line gap of its font, each
// rounded to a whole pixel (-ivy-line-normal: browser), and a character
// that no font of the text draws takes a font of the generic family
// sans-serif (-ivy-font-fallback: browser). The first line or image of a
// page that does not fit below the top margin of its block goes to the
// next page, and leaves that page blank (-ivy-page-top-space: browser), as
// Chromium does with an image of the height of the page in a figure. A
// heading can end a page, and it can break over two pages: the default
// style sheet of Chromium does not keep it with the next block, as the one
// of WeasyPrint does. BookStyle
// holds it. A format that calibre or Chrome converts with the page of
// PaperStyle, such as CHM, Markdown or text, adds it after PaperStyle.
const BrowserStyle = `html {
  -ivy-line-normal: browser;
  -ivy-font-fallback: browser;
  -ivy-page-top-space: browser;
}
h1, h2, h3, h4, h5, h6 {
  break-after: auto;
  break-inside: auto;
}
`

// The default paper of an ebook, and the margins of its pages in points
// and as CSS lengths.
var bookPaper = ivy.Paper{Width: 432, Height: 648}

const (
	bookMarginXPt = 36
	bookMarginYPt = 43.2
	bookMarginX   = "0.5in"
	bookMarginY   = "0.6in"
)

// bookPaperOf returns p, or the default paper of an ebook if p is zero.
func bookPaperOf(p ivy.Paper) ivy.Paper {
	if p.Width <= 0 || p.Height <= 0 {
		return bookPaper
	}
	return p
}

// BookArea returns the size in points of the page area of an ebook on the
// paper p: the page less its margins. The zero p is the default paper of an
// ebook, with a page area of 5 by 7.8 inches.
func BookArea(p ivy.Paper) (width, height float64) {
	p = bookPaperOf(p)
	return max(float64(p.Width)-2*bookMarginXPt, 1), max(float64(p.Height)-2*bookMarginYPt, 1)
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
