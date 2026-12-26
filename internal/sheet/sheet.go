// Package sheet puts the sheets of a spreadsheet on pages. A format reads
// its file into a Workbook: the cells with the text that they show, their
// styles, the widths of the columns, the heights of the rows, the merged
// cells and the setup of the page. Source converts the Workbook into HTML
// and CSS for the layout of D10, as printing does (D24): each sheet in
// order, each one in a document of its own.
//
// A sheet that is wider than its page is cut into bands of columns. The
// pages show the rows of the first band, then the rows of the next band, as
// Excel prints "down, then over", or the first rows of each band, then the
// next rows, as Excel prints "over, then down". The rows of the print
// titles repeat at the top of each page, and the columns of the print
// titles at the left of each band. A band ends at its last row that shows
// something, as Excel prints no page without ink. A sheet can print the
// headings of its rows and its columns on each page.
//
// The conditional formats of a sheet change the look of its cells: a
// style, a color scale, a data bar or an icon. The comments of the cells
// can follow the cells on pages of their own.
//
// xlsx, msxls, odf and csv share the package. The two formats of Excel,
// xlsx and msxls, also share the sizes of the papers, the widths of the
// columns, the heights of the rows and the codes of the headers and the
// footers of Excel: PaperSize, Digit, ExcelRows and ParseHeaderFooter.
package sheet

import (
	"image/color"
	"math"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/numfmt"
)

// MaxRows and MaxCols are the size of a sheet of Excel. A reader drops a
// cell past them.
const (
	MaxRows = 1 << 20
	MaxCols = 1 << 14
)

// Workbook is a spreadsheet: its sheets and the styles that their cells
// share.
type Workbook struct {
	// Sheets are the sheets to print, in order. A reader leaves out the
	// hidden sheets.
	Sheets []*Sheet
	// Styles are the styles of the cells. Styles[0] is the default style,
	// whose font is the font of the whole workbook. A workbook without
	// styles takes DefaultStyle.
	Styles []Style
	// Title is the title of the workbook, for the header and the footer.
	Title string
	// FileName is the file name of the workbook, from ivy.Config.Name, for
	// the field FieldFile of the header and the footer (D117).
	FileName string
	// Files are the files that the images of the sheets name, such as
	// "media/image1.png", with their content.
	Files map[string][]byte
	// Objects are the pictures that the format draws itself, such as the
	// charts, by name. An image whose Object is set shows one.
	Objects map[string]layout.Object
	// Excel is set for a workbook of Excel. Its sheets print as Excel
	// prints them: a sheet without a print area from its cell A1, and the
	// text of a footer a little above the footer margin.
	Excel bool
	// FromA1 prints a sheet without a print area from its cell A1, as
	// LibreOffice prints it, without the other changes of Excel. Without it
	// or Excel, such a sheet prints its used range.
	FromA1 bool
	// Paragraphs shows each line of the text of a cell on a line of its
	// own, also in a cell that does not wrap its text, as LibreOffice shows
	// the paragraphs of a cell. Without it, a cell that does not wrap shows
	// its text on one line, as Excel does.
	Paragraphs bool
}

// Sheet is one sheet. The indexes of the rows and the columns count from 0.
type Sheet struct {
	// Name is the name of the sheet, as its tab shows it.
	Name string
	// DefaultColWidth and DefaultRowHeight are the sizes of a column and of
	// a row without a size of their own, in points.
	DefaultColWidth, DefaultRowHeight float64
	// Cols holds the columns with a size or a style of their own, sorted
	// by Min, without overlaps.
	Cols []Col
	// Rows holds the rows with a cell, a size or a style, sorted by Index,
	// each index once.
	Rows []Row
	// Merges are the merged cells.
	Merges []Range
	// Page is the setup of the page.
	Page Page
	// Gridlines draws the light lines between the cells.
	Gridlines bool
	// Headings prints the headings of the rows and the columns, as Excel
	// prints them: the number of each row at its left and the letters of
	// each column above it, on each page.
	Headings bool
	// RightToLeft prints the columns from right to left, as Excel prints a
	// sheet that it shows from right to left: the column A is at the right
	// of the page, and the left border of a cell is at its right. A text
	// of the alignment General goes to the right of its cell when its
	// first letter with a direction is of a script from right to left,
	// such as Hebrew. A text goes past its cell into the next columns, on
	// their side.
	RightToLeft bool
	// PrintAreas are the ranges to print. Without one, the page shows the
	// cells that hold data or a visible style.
	PrintAreas []Range
	// TitleRows and TitleCols are the print titles, or nil.
	TitleRows, TitleCols *Span
	// RowBreaks and ColBreaks are the manual page breaks: the index of a
	// row or a column that starts a new page.
	RowBreaks, ColBreaks []int
	// Header and Footer are the header and the footer of the pages.
	Header, Footer HeaderFooter
	// Images are the images and the charts of the sheet.
	Images []Image
	// Note is a line that the page shows after the cells, such as the
	// note that a reader stopped at a limit.
	Note string
	// FixedRows keeps the height of each row, as Excel prints it: a line of
	// text that is higher than its row crosses the edges of the row. Without
	// it, the row grows to hold the line.
	FixedRows bool
	// RowScale is the ratio of the height of a line of text that Excel
	// prints to its height on the screen, for the lines of a row whose
	// height FixedRows keeps (ExcelRows.Scale). 0 takes 0.968, the scale
	// of Calibri of 11 points.
	RowScale float64
	// Lines gives the height of a line of a text that wraps, as Excel
	// prints it, in a sheet whose FixedRows is set (ExcelRows.Line).
	// Without it, a line takes the normal height of its font.
	Lines *ExcelRows
	// RowDots rounds the height of each row to a whole dot of 600 dots per
	// inch, as Excel prints the grid of the cells. A picture across the
	// rows takes their heights without the rounding.
	RowDots bool
	// CondFormats are the conditional formats of the cells.
	CondFormats []CondFormat
	// Comments are the comments of the cells, which the pages show after
	// the cells when Page.CommentsAtEnd is set, as Excel prints them, or
	// as LibreOffice prints them when the workbook is not of Excel.
	Comments []Comment
}

// Comment is the comment of a cell: its author and its text.
type Comment struct {
	Row, Col     int
	Author, Text string
}

// Range is a rectangle of cells, from the cell (Row0, Col0) to the cell
// (Row1, Col1), inclusive.
type Range struct {
	Row0, Col0, Row1, Col1 int
}

// Span is a run of rows or columns, from First to Last, inclusive.
type Span struct {
	First, Last int
}

// Col is a run of columns with the same size and style.
type Col struct {
	// Min and Max are the first and the last index of the run.
	Min, Max int
	// Width is the width in points, or 0 for the default width.
	Width float64
	// Hidden hides the columns.
	Hidden bool
	// Style is the style of the cells of the columns that the sheet does
	// not hold, or 0.
	Style int
}

// Row is a row of a sheet.
type Row struct {
	Index int
	// Height is the height in points, or 0 for the default height. The
	// layout makes a row taller when its text needs it.
	Height float64
	// Hidden hides the row.
	Hidden bool
	// Fit asks ExcelRows.Fit to fit the height of the row to its cells.
	Fit bool
	// ThickBottom is set for a row of Excel that has thickBot of
	// SpreadsheetML or fExDes of the record ROW of BIFF8: a cell of the
	// row or the top of a cell below it has a medium or a thicker border.
	// Excel prints the text at the bottom of its cells higher (textShift).
	ThickBottom bool
	// Style is the style of the cells of the row that the sheet does not
	// hold, or 0.
	Style int
	// Cells are the cells of the row, sorted by Col, each column once.
	Cells []Cell
}

// Kind is the kind of the value of a cell. The alignment General aligns a
// number to the right, a boolean and an error to the center, and text to
// the left.
type Kind uint8

// The kinds of the values.
const (
	KindText Kind = iota
	KindNumber
	KindBool
	KindError
)

// Cell is a cell of a row.
type Cell struct {
	Col int
	// Text is the text that the cell shows, such as a number formatted
	// with its format code.
	Text string
	// Runs is the rich text of the cell. If it is set, the cell shows it
	// in the place of Text.
	Runs []Run
	// Style is the index of the style of the cell in Workbook.Styles.
	Style int
	Kind  Kind
	// Value is the number of a cell of KindNumber, which the conditional
	// formats compare.
	Value float64
	// AsText aligns a number of the alignment General to the left, as
	// text. Excel does so for a number whose format is text only, "@".
	AsText bool
	// Color is the color of the section of the format code, such as
	// [Red], or transparent.
	Color color.NRGBA
	// Fill is set when the format code fills the width of the cell at the
	// offset FillAt in bytes of Text, as "*" does (numfmt.Result.Fill):
	// the text before it is at the left of the cell, and the rest at the
	// right.
	Fill   bool
	FillAt int
	// Pads are the spaces of Text that take the width of a digit or of
	// a character, as the placeholder ? and _ of a format code give them
	// (numfmt.Result.Pads).
	Pads []numfmt.Pad
	// EmptyValue is set for a cell that holds a value without text, such
	// as a formula that gives an empty text. The text of a cell before it
	// stops at it, as Excel stops the text of the column BI of the sheet
	// EmailXpenC of poi/xls/basic-expense-template-2011.xls at the
	// formulas of the column BJ.
	EmptyValue bool
}

// holds reports whether the cell holds a value: a text, or a value without
// text that stops the text of the cells before it.
func (c *Cell) holds() bool {
	return c.Text != "" || len(c.Runs) > 0 || c.EmptyValue
}

// Run is a run of rich text.
type Run struct {
	Text string
	// Font is the font of the run, or nil for the font of the cell.
	Font *Font
}

// Style is the style of a cell.
type Style struct {
	Font Font
	// Fill is the color of the background, or transparent.
	Fill color.NRGBA
	// Borders are the borders: top, right, bottom and left.
	Borders [4]Border
	// HAlign is the horizontal alignment: "" for General, "left",
	// "center", "right", "justify", "fill", "distributed" or
	// "centerContinuous".
	HAlign string
	// VAlign is the vertical alignment: "" or "bottom", "top", "center",
	// "justify" or "distributed".
	VAlign string
	// Wrap breaks the text into lines.
	Wrap bool
	// Indent is the indent of the text in points (IndentStep). The scale
	// of the page does not apply to it, as Excel prints it.
	Indent float64
	// Rotation is the angle of the text in degrees, counterclockwise, from
	// -90 to 90, or 255 for letters stacked from top to bottom.
	Rotation int
	// Shrink makes the text smaller to fit the cell.
	Shrink bool
}

// Font is a font of a cell.
type Font struct {
	// Family is the name of the family, such as "Calibri".
	Family string
	// Fallback is the family that draws the characters that Family does
	// not have, or "": the font of the file when Family is the font of
	// the theme, such as MS PGothic for the Japanese text of a Calibri
	// cell.
	Fallback string
	// Generic is the generic family that follows Family: "serif",
	// "sans-serif" or "monospace". It is "sans-serif" when empty.
	Generic string
	// Size is the size in points, or 0 for the size of the default style.
	Size                 float64
	Bold, Italic, Strike bool
	// Underline is 0 for none, 1 for a single line and 2 for a double
	// line.
	Underline int
	// Color is the color of the text, or transparent for black.
	Color color.NRGBA
	// VertAlign is 0, or 1 for superscript and 2 for subscript.
	VertAlign int
	// Charset is the charset of Windows of the font, such as 128 for
	// SHIFTJIS, when HasCharset is set. It selects the font that Office
	// draws for a font that neither ivy nor Windows has (D104).
	Charset    uint8
	HasCharset bool
}

// Border is a side of the border of a cell.
type Border struct {
	// Width is the width in points, or 0 for none.
	Width float64
	// Line is "solid", "dashed", "dotted" or "double".
	Line string
	// Color is the color, or transparent for black.
	Color color.NRGBA
}

// Page is the setup of the page of a sheet. The sizes are in points.
type Page struct {
	// Width and Height are the size of the paper in portrait.
	Width, Height float64
	// Landscape turns the paper.
	Landscape bool
	// Top, Right, Bottom and Left are the margins.
	Top, Right, Bottom, Left float64
	// Header and Footer are the distances of the header from the top of
	// the paper and of the footer from its bottom.
	Header, Footer float64
	// Scale is the scale of the cells, such as 0.5, or 0 for 1. Excel
	// takes a scale from 10% to 400%.
	Scale float64
	// Fit sets the scale so that the cells fit on FitWidth pages across
	// and FitHeight pages down. A count of 0 sets no bound.
	Fit                 bool
	FitWidth, FitHeight int
	// CenterH centers the cells on the page across, and CenterV centers
	// them down the page.
	CenterH, CenterV bool
	// ScaleHeaderFooter scales the text of the header and the footer with
	// the cells, as Excel does unless a sheet asks otherwise.
	ScaleHeaderFooter bool
	// HeaderArea and FooterArea are the heights of the areas of the header
	// and the footer between the margins and the cells, as OpenDocument
	// has them. With ScaleHeaderFooter, the scale of the cells scales
	// them too, as LibreOffice does.
	HeaderArea, FooterArea float64
	// OverThenDown prints the pages in the order over, then down: the
	// first rows of each band of columns, then the next rows. Without it,
	// the pages go down, then over: all the rows of the first band, then
	// of the next band.
	OverThenDown bool
	// CommentsAtEnd prints the comments of the cells on pages after the
	// cells.
	CommentsAtEnd bool
}

// HeaderFooter is a header or a footer: the text of its three parts.
type HeaderFooter struct {
	Left, Center, Right []Field
	// Font is the font of the text, or nil for the font of the default
	// style.
	Font *Font
}

// Empty reports whether the header or the footer shows nothing.
func (hf HeaderFooter) Empty() bool {
	return len(hf.Left) == 0 && len(hf.Center) == 0 && len(hf.Right) == 0
}

// FieldKind is the kind of a field of a header or a footer.
type FieldKind uint8

// The kinds of the fields. The page and the date of the printing are not
// known, so a date and a time are left out.
const (
	FieldText FieldKind = iota
	FieldPage
	FieldPages
	FieldSheet
	FieldTitle
	FieldFile
)

// Field is a piece of a header or a footer: text, or a field that the page
// fills.
type Field struct {
	Kind FieldKind
	Text string
}

// Image is an image or a chart on a sheet, anchored at a cell.
type Image struct {
	// Row and Col are the cell of the top left corner.
	Row, Col int
	// DX and DY are the offset of the corner in the cell, in points.
	DX, DY float64
	// Width and Height are the size, in points.
	Width, Height float64
	// Path is the path of the image in Workbook.Files, or "".
	Path string
	// Object is the name of the picture in Workbook.Objects, or "".
	Object string
	// Label is the text of a frame that stands for a picture that the
	// package cannot show, such as a chart, when Path and Object are
	// empty.
	Label string
}

// DefaultStyle is the default style of a workbook without styles: Calibri
// of 11 points, the default font of Excel.
var DefaultStyle = Style{Font: Font{Family: "Calibri", Size: 11}}

// The sizes of a US Letter and an A4 page, in points.
const (
	LetterWidth  = 612
	LetterHeight = 792
	A4Width      = 595.28
	A4Height     = 841.89
)

// DefaultPage is the page of Excel: US Letter, with the margins Normal.
var DefaultPage = Page{
	Width: LetterWidth, Height: LetterHeight,
	Top: 54, Bottom: 54, Left: 50.4, Right: 50.4,
	Header: 21.6, Footer: 21.6,
}

// SetPaper sets the paper of the page to paper, the paper of a program
// for a sheet whose file gives none, in the orientation of paper. The
// margins stay. A zero paper keeps the page (D32). A side of the paper
// stays from 1 inch to 200 inches.
func (p *Page) SetPaper(paper ivy.Paper) {
	if !(paper.Width > 0) || !(paper.Height > 0) {
		return
	}
	portrait := paper.Portrait()
	p.Width = min(max(float64(portrait.Width), 72), 14400)
	p.Height = min(max(float64(portrait.Height), 72), 14400)
	p.Landscape = paper.Width > paper.Height
}

// visible reports whether the style draws something in an empty cell: a
// fill or a border.
func (s *Style) visible() bool {
	if s.Fill.A != 0 {
		return true
	}
	for _, b := range s.Borders {
		if b.Width > 0 {
			return true
		}
	}
	return false
}

// row returns the row of the index i, or nil.
func (sh *Sheet) row(i int) *Row {
	lo, hi := 0, len(sh.Rows)
	for lo < hi {
		m := (lo + hi) / 2
		if sh.Rows[m].Index < i {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(sh.Rows) && sh.Rows[lo].Index == i {
		return &sh.Rows[lo]
	}
	return nil
}

// col returns the run of columns that holds the index i, or nil.
func (sh *Sheet) col(i int) *Col {
	lo, hi := 0, len(sh.Cols)
	for lo < hi {
		m := (lo + hi) / 2
		if sh.Cols[m].Max < i {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(sh.Cols) && sh.Cols[lo].Min <= i && i <= sh.Cols[lo].Max {
		return &sh.Cols[lo]
	}
	return nil
}

// cell returns the cell of the column c in the row r, or nil.
func (r *Row) cell(c int) *Cell {
	if r == nil {
		return nil
	}
	lo, hi := 0, len(r.Cells)
	for lo < hi {
		m := (lo + hi) / 2
		if r.Cells[m].Col < c {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(r.Cells) && r.Cells[lo].Col == c {
		return &r.Cells[lo]
	}
	return nil
}

// colWidth returns the width of the column i in points, or 0 if it is
// hidden.
func (sh *Sheet) colWidth(i int) float64 {
	if c := sh.col(i); c != nil {
		if c.Hidden {
			return 0
		}
		if c.Width > 0 {
			return c.Width
		}
		if c.Width < 0 {
			return 0
		}
	}
	return sh.DefaultColWidth
}

// rowHeight returns the height of the row r in the grid of the cells, in
// points, or 0 if it is hidden: with RowDots, in whole dots.
func (sh *Sheet) rowHeight(r *Row) float64 {
	return sh.grid(sh.exactHeight(r))
}

// grid returns the height h of a row in the grid of the cells: with
// RowDots, in whole dots of 600 dots per inch, as Excel prints it (rowDots).
func (sh *Sheet) grid(h float64) float64 {
	if !sh.RowDots || !(h > 0) {
		return h
	}
	scale := sh.RowScale
	if !(scale > 0) {
		scale = calibriRowScale
	}
	return rowDots(h, scale*printDPI/screenDPI) * 72 / printDPI
}

// rowDots returns the dots that Excel prints for a row of h points, which
// are px × k dots, with k = P / S dots for a pixel (ExcelRows). Excel
// keeps the height of a row in quarters of a pixel, and prints a row of q
// pixels as trunc(q × k + 1/8) dots. Excel 2024 prints the rows of 11 to 80
// pixels of the default fonts Arial of 10 points, Calibri of 11 points and
// Arial of 11 points so, and the rows of 9.9, 12.6, 13.1, 15.4 and 20.1
// points, which TestRowDots holds. A row of 15 pixels of Arial of 10 points
// is 90.88 dots, and Excel prints 91. A row of 61 pixels is 369.59 dots,
// and Excel prints 369.
func rowDots(h, k float64) float64 {
	px := math.Round(h*printDPI/72/k*4) / 4
	return math.Floor(px*k + 0.125 + 1e-6)
}

// exactHeight returns the height of the row r in points, without the
// rounding of RowDots, or 0 if it is hidden.
func (sh *Sheet) exactHeight(r *Row) float64 {
	if r == nil {
		return sh.DefaultRowHeight
	}
	if r.Hidden {
		return 0
	}
	if r.Height > 0 {
		return r.Height
	}
	if r.Height < 0 {
		return 0
	}
	return sh.DefaultRowHeight
}

// ColWidth returns the width of the column i in points, or 0 if it is
// hidden. The columns must be sorted, as Sort sorts them.
func (sh *Sheet) ColWidth(i int) float64 {
	return sh.colWidth(i)
}

// RowHeight returns the height of the row i in points, or 0 if it is
// hidden, without the rounding of RowDots: the height that a picture across
// the row takes. The rows must be sorted, as Sort sorts them.
func (sh *Sheet) RowHeight(i int) float64 {
	return sh.exactHeight(sh.row(i))
}

// Sort sorts the rows of the sheet, the cells of each row and the
// columns, and merges the rows and the cells with the same index, the
// later one first. A reader that reads them out of order calls it.
func (sh *Sheet) Sort() {
	sortRows(sh)
}
