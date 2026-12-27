// Package layout is the layout of D10: a port of the layout of WeasyPrint
// (D15, D21). It lays out documents of HTML and CSS onto pages.
//
// The port is done in stages. On 2026-11-16 the package holds Source, the
// input that each format gives it, Book, and stages A, B, C and D. Stage A
// is the document tree, the parts of html.py and urls.py that read a
// document, and the cascade of css/, which computes the style of each
// element, pseudo-element and page. Stage B is the box tree of
// formatting_structure/, the fonts and the line breaks of text/, and the
// images of images.py. Stage C is the layout of layout/: Document lays out
// the boxes on pages. Stage D is the drawing of draw/ and stacking.py:
// DrawPage draws a page onto the display list of D10. Book puts the
// documents of a whole Source on pages, for the formats. The images also
// read EMF and WMF, and a Source can give objects that a format draws
// itself, such as charts. README.md lists the files and the differences
// from upstream.
package layout

import (
	"context"
	"io/fs"

	"github.com/xo/okage"

	"github.com/xo/ivy/internal/display"
)

// Source is a flow of text that a format converts into HTML and CSS, for the
// layout to put on pages. Each format makes a Source from its own structure,
// such as the spine of an EPUB file or the body of a FictionBook file.
type Source struct {
	// FS holds the documents and their resources: the style sheets, the
	// images and the fonts that the documents link to. A link in a document
	// is a path in FS, relative to that document.
	FS fs.FS

	// Documents are the paths in FS of the documents, in the order of
	// reading. A document whose path ends in .xhtml, .xht or .xml is read as
	// XHTML. Any other document is read as HTML.
	Documents []string

	// StyleSheets are style sheets of the format, as CSS text. The layout
	// applies them after its own default style sheet and before the style
	// sheets of the documents. A format sets the default fonts and the size
	// of the page here, with @page.
	StyleSheets []string

	// MediaType is the media type that the @media rules and the media
	// attributes of the documents match, such as "screen", or "" for
	// "print". It can hold more than one media type, separated by commas,
	// such as "screen, amzn-kf8".
	MediaType string

	// Title is the title of the whole work, if the format knows it.
	Title string

	// Objects are the pictures that the format draws itself, such as the
	// charts of an Office document, by name. An <img> element whose src is
	// ObjectURL(name), or an <object> element whose data is ObjectURL(name),
	// shows the object. A name holds only ASCII letters, digits, "-", "_"
	// and ".". The layout reads no file for an object.
	Objects map[string]Object

	// Splitter cuts the long documents into parts that a Book lays out on
	// their own, or nil (D55).
	Splitter Splitter

	// TOC is the table of contents of the work, in its order, or nil. When
	// it holds an entry, a Book gives a bookmark at the target of each
	// entry, and the headings give no bookmark (D58).
	TOC []TOCEntry

	// FontSize is the default font size of a browser that the documents
	// take, in pixels, or 0 for 16 pixels: the initial font size, and the
	// size of the keyword medium (ComputedStylesOptions.MediumFontSize).
	// calibre sets it for an ebook with its option --pdf-default-font-size.
	FontSize float64

	// MaxShrink is the most that a Book shrinks a document whose content
	// is wider than the page area, as Chromium does when it prints, such
	// as 1.5, or 0 for no shrink (D92). See ShrinkFactor.
	MaxShrink float64
	// NoShrink holds the paths of the documents that a Book does not
	// shrink, or nil. A format puts here the pages that it makes itself to
	// show an image over the margins of the page, such as a cover page.
	NoShrink map[string]bool

	// RemoveFakeMargins removes the left and right margins of the blocks
	// that hold the paragraphs of a book, as calibre does when it converts
	// a book. See removeFakeMargins.
	RemoveFakeMargins bool
}

// ShrinkFactor is the most that Chromium shrinks a document whose content
// is wider than the page when it prints: the setting
// printingMaximumShrinkFactor of Blink. calibre converts an ebook to PDF
// with Chromium, so the ebooks set Source.MaxShrink to it (D92).
const ShrinkFactor = 1.5

// TOCEntry is an entry of the table of contents of a Source.
type TOCEntry struct {
	// Label is the text of the entry.
	Label string
	// Level is the depth of the entry in the table, from 1.
	Level int
	// Target is the path in FS of a document of Documents, with the
	// fragment "#id" of an element of that document, or without a fragment
	// for the start of the document. The fragment is not escaped, so
	// "#a%20b" names the id "a%20b".
	Target string
}

// Splitter cuts a long document of a Source, such as a long sheet, into
// parts. A Book lays out each part as a document of its own, so that the
// first page of the document does not wait for the whole document, and
// PageCount lays out the parts at the same time (D55). A Splitter must be
// safe for concurrent use.
type Splitter interface {
	// Split returns the parts of the document path, in order, or nil when
	// the book lays out the document whole. lines gives the heights of the
	// lines of text, which can make a row higher than its height.
	Split(path string, lines LineHeights) []Part
	// Recut returns the part that takes the place of next, the part after
	// part, when the probe row of part does not start a page. row is the
	// first row of the page that holds the probe row of part. The new part
	// starts at that row and ends where next ends. The book also gives a
	// part as both part and next, with the row that a page of the part
	// starts at, for the tail of the part from that page (Book.tailPage).
	Recut(part, next Part, row int) Part
}

// LineHeights gives a Splitter the heights of the lines of text, as the
// layout of the book lays them out with its fonts.
type LineHeights interface {
	// LineHeight returns the height in points of a line of text of the
	// font f whose line-height is normal: the strut of a block of that
	// font. It returns 0 when the font has no line.
	LineHeight(f LineFont) float64
}

// TextLines is an optional interface of LineHeights. It gives a Splitter
// the number of lines of a text that wraps, so that the Splitter can
// predict the height of a row whose text wraps.
type TextLines interface {
	// TextLines returns the number of lines of text in a block of the
	// font f, width points wide, whose white-space is pre-wrap and whose
	// overflow-wrap is break-word. It returns 0 when it cannot count them.
	TextLines(f LineFont, text string, width float64) int
}

// LineFont is a font of a line of text, for LineHeights.
type LineFont struct {
	// Families are the families of the property font-family, in order,
	// with a generic family such as sans-serif.
	Families []string
	// Size is the size of the font in points.
	Size float64
	// Bold and Italic are set for the font-weight bold and the
	// font-style italic.
	Bold, Italic bool
}

// Part is a part of a long document (D55). A row of a part is an element
// tr of its document. The rows are counted in tree order, from 0.
//
// The document of a part has no @font-face rule, because the book can draw
// the pages of a part that it laid out with another font configuration
// (D48).
//
// The document of a part holds more rows than the pages that the book
// keeps. The rows before the cut row keep the borders and the merged cells
// above the cut row as the whole document has them. The probe row and the
// rows after it keep the borders and the merged cells below the last row
// that the part keeps.
type Part struct {
	// Path is the path in FS of the HTML document of the part.
	Path string
	// Cut is the cut row, or -1 for none. The book drops the pages before
	// the page that starts at the cut row.
	Cut int
	// Probe is the probe row, or -1 for none. The book drops the page that
	// holds the probe row and the pages after it. When the probe row does
	// not start that page, the book asks Splitter.Recut for the next part.
	Probe int
	// Pages is the number of pages that the format expects the book to
	// keep of the part.
	Pages int
}

// ObjectScheme is the scheme of the URL of an object of Source.Objects. No
// file of the FS of a Source has such a URL, because the URL of a file has
// the scheme file.
const ObjectScheme = "ivy-object"

// ObjectURL returns the URL of the object of Source.Objects with the name
// name, such as "ivy-object:chart1".
func ObjectURL(name string) string {
	return ObjectScheme + ":" + name
}

// Object is a picture that a format draws itself, such as a chart. The
// layout places it as a replaced element, as it places an image, and draws
// it with Draw. An Object must be safe for concurrent use, because the pages
// of a book can be drawn at the same time.
type Object interface {
	// Size returns the intrinsic size of the object in points, 1/72 of an
	// inch. If the width or the height is zero or less, the object has no
	// intrinsic size, and the layout gives it the size of the style of its
	// element, or 300 by 150 CSS pixels.
	Size() (width, height float64)
	// Draw draws the object onto dev, into the rectangle rect of the user
	// space of dev. The y axis of the user space points down. Draw must
	// leave the state of dev as it found it, so it saves and restores the
	// state of dev around a change. It returns an *ivy.PartialError when it
	// draws the object in part, and the error of ctx when ctx ends. The
	// layout logs any other error, and draws the page in part.
	Draw(ctx context.Context, dev display.Device, rect okage.Rect) error
}
