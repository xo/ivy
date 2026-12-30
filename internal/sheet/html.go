package sheet

import (
	"context"
	"fmt"
	"html"
	"image/color"
	"log/slog"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
	"github.com/xo/ivy/internal/numfmt"
)

// Options are the options of Source.
type Options struct {
	// Limits bound the work. A zero field takes its default.
	Limits ivy.Limits
	// Logger receives the log, or nil.
	Logger *slog.Logger
	// Paper is the paper of the empty page of a workbook without sheets,
	// the paper of ivy.Config. The zero Paper keeps DefaultPage (D32).
	Paper ivy.Paper
}

// maxImages is the number of images and charts that a sheet shows.
const maxImages = 4096

// cellPadding is the padding of a cell at the left and the right, in
// points, of a sheet that is not of Excel. textWidth takes it for each
// sheet: with the padding of Excel, the text "LOWER" of the last column of
// poi/xls/36947.xls goes past its cell, and its sheet takes a band more
// than the 14 pages of Excel.
const cellPadding = 1.5

// excelPadding is the part of the padding of a cell of Excel that does not
// depend on its font, in points: 4 dots of 600 dots per inch. Excel 2024
// puts the text of a cell a quarter of a digit of its font, at the size
// that it prints, plus 4 dots, from the edge of the cell, at the left and
// at the right. It prints the text of Calibri of 8, 11 and 20 points 1.50,
// 1.86 and 3.06 points from the edge, of Arial of 8, 10 and 16 points
// 1.62, 1.86 and 2.70 points, and of Verdana of 10 points 2.10 points.
// At 50%, Calibri of 11 points is 1.14 points from the edge, and Arial of
// 8 points 1.02 points.
const excelPadding = 0.48

// numberPadding is the padding of a cell at the left and the right, in
// points, that overflow takes for a number, and generalRoom is the room
// that a number of the format General leaves inside it.
const (
	numberPadding = 1.5
	generalRoom   = 2.5
)

// footerRaise is the distance in points between the bottom of the text
// of a footer that Excel prints and the footer margin.
const footerRaise = 2

// gridColor is the color of the gridlines: light, so that they do not hide
// the borders of the cells. LibreOffice prints its grid as black lines of
// 0.1 points. A line of 0.5 points of this gray has as much ink, and on
// whole pixels at 96 dots per inch it looks as MuPDF draws the line of
// LibreOffice.
const gridColor = "#cccccc"

// Source converts the workbook into the source of the layout: one HTML
// document for each sheet that prints something, in order. A workbook that
// prints nothing gives one empty page.
//
// A sheet shows at most Limits.MaxObjects / 4 cells and rows in all, with
// the bands of its columns. A blank row, which shows no cell, counts as
// 1/64 of a row, and a sheet shows at most Limits.MaxObjects blank rows.
// At the limit, the sheet stops, its last line says so, and the log has a
// warning. The sheets after it still show.
//
// A sheet of 32 pages or more is also cut into parts of about 16 pages,
// which the book lays out on their own (D55). The Splitter of the source
// gives the parts, and its FS gives their documents.
func (wb *Workbook) Source(ctx context.Context, opts Options) (layout.Source, error) {
	lim := opts.Limits.WithDefaults()
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	var fsys memfs.FS
	src := layout.Source{FS: &fsys, Title: wb.Title, Objects: wb.Objects}
	parts := partPages(ctx)
	sheets := map[string]*parted{}
	ownObjects := false
	for name, data := range wb.Files {
		fsys.Add(name, data)
	}
	for i, sh := range wb.Sheets {
		if err := ctx.Err(); err != nil {
			return layout.Source{}, fmt.Errorf("converting sheet %q: %w", sh.Name, err)
		}
		w := newWriter(ctx, wb, sh, lim)
		w.id = strconv.Itoa(i + 1)
		doc, ok, err := w.document()
		if err != nil {
			return layout.Source{}, err
		}
		if !ok {
			continue
		}
		if w.stopped {
			log.Warn("sheet: sheet cut at the limit of the cells", "sheet", sh.Name, "max", w.max)
		}
		if w.cutText {
			log.Warn("sheet: text of the cells cut at the limit of the memory", "sheet", sh.Name)
		}
		name := "sheet" + strconv.Itoa(i+1) + ".html"
		fsys.Add(name, []byte(doc))
		if p := w.split(name, parts); p != nil {
			sheets[name] = p
		}
		for path, data := range w.files {
			fsys.Add(path, data)
		}
		if len(w.slices) > 0 {
			// the slices go in a copy of the objects of the workbook,
			// which the workbook keeps as they are
			if !ownObjects {
				src.Objects, ownObjects = maps.Clone(wb.Objects), true
				if src.Objects == nil {
					src.Objects = make(map[string]layout.Object, len(w.slices))
				}
			}
			maps.Copy(src.Objects, w.slices)
		}
		src.Documents = append(src.Documents, name)
	}
	if len(src.Documents) == 0 {
		// A workbook that prints nothing gives one empty page, of the
		// page of its first sheet.
		page := DefaultPage
		page.SetPaper(opts.Paper)
		if len(wb.Sheets) > 0 {
			page = wb.Sheets[0].Page
		}
		w := &writer{wb: wb, sh: &Sheet{Page: page}}
		var b strings.Builder
		b.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><style>")
		w.pageRule(&b)
		b.WriteString("</style></head><body></body></html>")
		fsys.Add("empty.html", []byte(b.String()))
		src.Documents = append(src.Documents, "empty.html")
	}
	if len(sheets) > 0 {
		// A long sheet is laid out in parts (D55).
		s := &splitter{fs: &fsys, sheets: sheets}
		src.FS, src.Splitter = s, s
	}
	return src, nil
}

// writer writes the HTML document of one sheet.
type writer struct {
	ctx context.Context
	wb  *Workbook
	sh  *Sheet
	// used marks the styles that the cells use.
	used map[int]bool
	// scale is the scale of the cells.
	scale float64
	// moreBands is set while the writer writes a band of columns that
	// another band follows, which cuts a text at its right edge.
	moreBands bool
	// dataEnd is the last column of the used range of Excel, or -1: the
	// cells that hold a value or a style, without the columns that their
	// texts go into. Excel shows the rest of a text in the next band of
	// columns only when the text goes past it (carry).
	dataEnd int
	// nodes counts the elements and the texts of the document, and max
	// bounds them. blank counts the blank rows, and maxBlank bounds them
	// (spendBlank). wrote is set when the row that the writer wrote last
	// wrote a cell (cells).
	nodes, max      int
	blank, maxBlank int
	wrote           bool
	// stopped is set when the sheet stopped at max.
	stopped bool
	// cutText is set when the text of the sheet went past its budget, and
	// the cells after it lost their text (limitText).
	cutText bool
	// hidden holds the indexes of the hidden rows, sorted.
	hidden []int
	// rowBreaks and colBreaks are the manual breaks.
	rowBreaks, colBreaks map[int]bool
	// images are the images of the sheet, at most maxImages, and ends
	// are the cells of their bottom right corners.
	images []Image
	ends   [][2]int
	// cond holds what the conditional formats make of the cells, by their
	// row and their column. extra holds the styles that they make, after
	// the styles of the workbook, and derived their indexes.
	cond    map[[2]int]*condResult
	extra   []Style
	derived map[derivedKey]int
	// files holds the images that the document adds, such as the icons
	// of the conditional formats.
	files map[string][]byte
	// slices holds the slices of the objects in the rows of the sheet, by
	// their names, and id names the sheet in their names.
	slices map[string]layout.Object
	id     string
	body   strings.Builder
	// tables holds the tables of body, for the parts of a long sheet. rec
	// is the table whose rows the writer records, or nil. top and bottom
	// are the widest borders at the top and at the bottom of the cells of
	// the row that the writer writes (D55).
	tables      []tableSpan
	rec         *tableSpan
	top, bottom float64
	// left is the width of the border at the left of the first cell of
	// the table that the writer writes, or -1 before its first cell.
	// shifts holds the rules that move the tables of Excel onto the grid
	// of Excel, by the ids of the tables (gridShift).
	left   float64
	shifts []string
	// running is the range of the rows that the writer writes (edges).
	running Range
	// below is the first row that shows after the print titles while the
	// writer writes the titles in the head of a table of Excel, or -1
	// (titleStyle).
	below int
	// rowFonts holds the fonts of the lines of normal height of the cells
	// of the row that the writer writes, and rowWraps the texts of its
	// cells that wrap. lineSets holds the sets of these fonts of the rows,
	// lineIndex the index of each set by its key, and lastSet the index of
	// the set of the row before.
	rowFonts  []layout.LineFont
	rowWraps  []wrapLine
	lineSets  [][]layout.LineFont
	lineIndex map[string]int32
	lastSet   int32
	// tall holds the images that show whole in their first cell, because
	// they are taller than maxSliceRows rows.
	tall []int
	// headHTML is the start of the document, up to the start tag of its
	// body.
	headHTML string
	// colLimit is the width of the widest column that the pages print, in
	// points, or 0 for no limit (colWidth).
	colLimit float64
	// headW and headH are the width of the column of the headings of the
	// rows and the height of the row of the headings of the columns, in
	// points, or 0 when the sheet does not print them (Sheet.Headings).
	headW, headH float64
}

// derivedKey names a style that conditional formats make: the style of
// the cell and what they change.
type derivedKey struct {
	style int
	diffs string
	fill  color.NRGBA
	// edges are the styles of the cells at the right and at the bottom
	// of a merged cell, plus 1, or 0 (mergeStyle)
	edges [2]int
	// bottom is the border that the bottom of a cell of the print titles
	// takes from the row below them (titleStyle)
	bottom Border
}

// newWriter returns the writer of sh.
func newWriter(ctx context.Context, wb *Workbook, sh *Sheet, lim ivy.Limits) *writer {
	w := &writer{
		ctx:       ctx,
		wb:        wb,
		sh:        sh,
		used:      make(map[int]bool),
		max:       max(64, lim.MaxObjects/4),
		maxBlank:  max(64, lim.MaxObjects),
		rowBreaks: make(map[int]bool),
		colBreaks: make(map[int]bool),
		dataEnd:   -1,
		below:     -1,
	}
	if sh.RightToLeft && len(wb.Styles) > 0 {
		// Excel draws the left border of a cell at its right in a sheet
		// from right to left, as the border of the column A of
		// libreoffice/xlsx/tdf66668.xlsx prints at the right of the page
		mirrored := *wb
		mirrored.Styles = slices.Clone(wb.Styles)
		for i := range mirrored.Styles {
			b := &mirrored.Styles[i].Borders
			b[1], b[3] = b[3], b[1]
		}
		w.wb = &mirrored
	}
	w.cutText = limitText(sh, lim.MaxMemory/textShare)
	if sh.DefaultColWidth <= 0 {
		sh.DefaultColWidth = 48
	}
	if sh.DefaultRowHeight <= 0 {
		sh.DefaultRowHeight = 15
	}
	for _, r := range sh.Rows {
		if w.rowHeight(&r) == 0 {
			w.hidden = append(w.hidden, r.Index)
		}
	}
	for _, i := range sh.RowBreaks {
		w.rowBreaks[i] = true
	}
	for _, i := range sh.ColBreaks {
		w.colBreaks[i] = true
	}
	if wb.Excel && !sh.Page.Fit {
		// Excel prints a column that is wider than the page as wide as the
		// page: its text wraps at the edge of the page, and a text that
		// goes past it goes on in the next column, on the next page, as
		// the column A of poi/xls/external-name.xls and poi/xls/d-star.xls
		// prints. The scale is the scale of the page, which a sheet that
		// fits its cells to pages does not have.
		s := sh.Page.Scale
		if s <= 0 {
			s = 1
		}
		pw, _ := w.printable()
		w.colLimit = pw / min(4, max(0.1, s))
	}
	w.cond = sh.evalCond()
	w.images = sh.Images[:min(len(sh.Images), maxImages)]
	w.ends = make([][2]int, len(w.images))
	for i, img := range w.images {
		w.ends[i][0], w.ends[i][1] = w.imageEnd(img)
		if w.ends[i][0]-img.Row >= maxSliceRows {
			w.tall = append(w.tall, i)
		}
	}
	return w
}

// colWidth returns the width of the column i that the pages print, in
// points, or 0 if it is hidden: at most colLimit.
func (w *writer) colWidth(i int) float64 {
	cw := w.sh.colWidth(i)
	if w.colLimit > 0 && cw > w.colLimit {
		return w.colLimit
	}
	return cw
}

// style returns the style of the index i, or the default style.
func (w *writer) style(i int) *Style {
	if i > 0 && i < len(w.wb.Styles) {
		return &w.wb.Styles[i]
	}
	if base := max(1, len(w.wb.Styles)); i >= base && i-base < len(w.extra) {
		return &w.extra[i-base]
	}
	if len(w.wb.Styles) > 0 {
		return &w.wb.Styles[0]
	}
	return &DefaultStyle
}

// usedRange returns the range of the cells that hold data or a visible
// style, the merged cells and the images. A cell of Excel that holds an
// empty text (Cell.EmptyValue) counts: Excel prints the pages of the
// column D of the sheets of poi/xlsx/56278.xlsx, whose cells hold only
// empty texts, without ink.
func (w *writer) usedRange() (Range, bool) {
	r := Range{Row0: math.MaxInt, Col0: math.MaxInt, Row1: -1, Col1: -1}
	add := func(row0, col0, row1, col1 int) {
		r.Row0, r.Col0 = min(r.Row0, row0), min(r.Col0, col0)
		r.Row1, r.Col1 = max(r.Row1, row1), max(r.Col1, col1)
	}
	for _, row := range w.sh.Rows {
		for _, c := range row.Cells {
			if c.holds() || w.style(c.Style).visible() {
				add(row.Index, c.Col, row.Index, c.Col)
			}
		}
	}
	for _, m := range w.sh.Merges {
		add(m.Row0, m.Col0, m.Row1, m.Col1)
	}
	for i, img := range w.images {
		add(img.Row, img.Col, w.ends[i][0], w.ends[i][1])
	}
	if (w.wb.Excel || w.wb.FromA1) && r.Row1 >= 0 {
		if w.wb.Excel {
			w.dataEnd = w.dataCols()
		}
		// Excel and LibreOffice print the columns that a text goes into
		// past its cell
		for i := range w.sh.Rows {
			if c := w.spillEnd(&w.sh.Rows[i], r.Col1); c > r.Col1 {
				r.Col1 = c
			}
		}
	}
	return r, r.Row1 >= 0
}

// dataCols returns the last column of the cells of the sheet that hold a
// value or a style of their own, or of the merged cells, or -1. A cell
// with a style that draws nothing counts too, as the cells F31 to I45 of
// the sheet "Hires by Location" of poi/xlsx/45540-classic-header.xlsx do
// in the used range of Excel.
func (w *writer) dataCols() int {
	col1 := -1
	for _, row := range w.sh.Rows {
		for _, c := range slices.Backward(row.Cells) {
			if c.Col <= col1 {
				break
			}
			if c.holds() || c.Style != 0 {
				col1 = c.Col
				break
			}
		}
	}
	for _, m := range w.sh.Merges {
		col1 = max(col1, m.Col1)
	}
	return col1
}

// imageEnd returns the cell of the bottom right corner of an image. An
// image whose bottom falls on the bottom of a row ends in the next row, as
// the anchor of Excel names that row: Excel prints the row under the chart
// of the sheet "Top Six Functions" of poi/xlsx/45540-classic-header.xlsx,
// on a page of its own.
func (w *writer) imageEnd(img Image) (int, int) {
	col, x := img.Col, img.DX+img.Width
	for range 1024 {
		cw := w.colWidth(col)
		if x <= cw || col >= MaxCols-1 {
			break
		}
		x -= cw
		col++
	}
	row, y := img.Row, img.DY+img.Height
	for range 4096 {
		rh := w.rowHeight(w.sh.row(row))
		if y < rh-1e-6 || row >= MaxRows-1 {
			break
		}
		y -= rh
		row++
	}
	return row, col
}

// clip returns r within the size of a sheet, and false if it is empty.
func clip(r Range) (Range, bool) {
	r.Row0, r.Col0 = max(r.Row0, 0), max(r.Col0, 0)
	r.Row1, r.Col1 = min(r.Row1, MaxRows-1), min(r.Col1, MaxCols-1)
	return r, r.Row0 <= r.Row1 && r.Col0 <= r.Col1
}

// document returns the HTML document of the sheet, and false if the sheet
// prints nothing.
func (w *writer) document() (string, bool, error) {
	ranges := w.sh.PrintAreas
	if len(ranges) == 0 {
		used, ok := w.usedRange()
		if !ok {
			return "", false, nil
		}
		if w.wb.Excel || w.wb.FromA1 {
			// Excel and LibreOffice print a sheet without a print area
			// from its cell A1, so the empty rows and columns before the
			// used range take their place on the page.
			used.Row0, used.Col0 = 0, 0
		}
		ranges = []Range{used}
	}
	first := true
	for _, r := range ranges {
		r, ok := clip(r)
		if !ok {
			continue
		}
		if err := w.printRange(r); err != nil {
			return "", false, err
		}
		first = false
		if w.stopped {
			break
		}
	}
	if first {
		return "", false, nil
	}
	if w.stopped {
		w.body.WriteString(`<p class="note">`)
		w.body.WriteString(html.EscapeString(fmt.Sprintf("The sheet continues past the limit of %d cells, which ivy does not show.", w.max)))
		w.body.WriteString("</p>")
	}
	w.comments()
	if w.sh.Note != "" {
		w.body.WriteString(`<p class="note">`)
		w.body.WriteString(html.EscapeString(w.sh.Note))
		w.body.WriteString("</p>")
	}
	w.headHTML = w.head()
	var b strings.Builder
	b.WriteString(w.headHTML)
	b.WriteString(w.body.String())
	b.WriteString("</body></html>\n")
	return b.String(), true, nil
}

// head returns the start of the document, up to the start tag of its body.
func (w *writer) head() string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(w.sh.Name))
	b.WriteString("</title><style>\n")
	w.css(&b)
	b.WriteString("</style></head><body>")
	return b.String()
}

// comments writes the comments of the cells on pages after the cells, as
// Excel prints them at the end of a sheet: the cell, the author and the
// text of each comment, in the order of the rows.
func (w *writer) comments() {
	sh := w.sh
	if !sh.Page.CommentsAtEnd || len(sh.Comments) == 0 || w.stopped {
		return
	}
	list := slices.Clone(sh.Comments)
	slices.SortStableFunc(list, func(a, b Comment) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Col - b.Col
	})
	if !w.wb.Excel {
		// LibreOffice lists the comments by column, then by row
		slices.SortStableFunc(list, func(a, b Comment) int { return a.Col - b.Col })
	}
	def := w.style(0).Font
	var font strings.Builder
	fontCSS(&font, def, def, 1)
	class := "cm"
	if !w.wb.Excel {
		class = "cn"
	}
	w.body.WriteString(`<div class="` + class + `" style="` + html.EscapeString(font.String()) + `">`)
	for _, c := range list {
		if !w.spend(2) {
			break
		}
		if !w.wb.Excel {
			// LibreOffice prints the name of the cell and the text of the
			// comment, without its author
			w.body.WriteString("<p><span>" + html.EscapeString(CellName(c.Row, c.Col)) + ":</span>" + html.EscapeString(c.Text) + "</p>")
			continue
		}
		text := c.Text
		if c.Author != "" {
			text = c.Author + ":\n" + text
		}
		w.body.WriteString("<p>Cell: " + html.EscapeString(CellName(c.Row, c.Col)) + "\nComment: " + html.EscapeString(text) + "</p>")
	}
	w.body.WriteString("</div>")
}

// noteIndent is the distance of the text of a comment from the left margin
// on the pages of the comments of LibreOffice, in points, measured on the
// PDF files of LibreOffice 26.8.
const noteIndent = 47.8

// notesPage writes the rule @page of the pages of the comments of a sheet
// that is not of Excel. LibreOffice prints them without the header and the
// footer, from the margins of the page.
func (w *writer) notesPage(b *strings.Builder) {
	if !w.sh.Page.CommentsAtEnd || len(w.sh.Comments) == 0 || w.wb.Excel {
		return
	}
	p := w.sh.Page
	b.WriteString("@page notes{margin:" + pt(max(0, p.Top)) + " " + pt(max(0, p.Right)) + " " +
		pt(max(0, p.Bottom)) + " " + pt(max(0, p.Left)) + ";")
	for _, side := range []string{"top", "bottom"} {
		for _, part := range []string{"left", "center", "right"} {
			b.WriteString("@" + side + "-" + part + "{content:none}")
		}
	}
	b.WriteString("}\n")
	b.WriteString("div.cn{page:notes;break-before:page;white-space:pre-wrap}\n" +
		"div.cn p{margin:0 0 10pt;padding-left:" + pt(noteIndent) + ";text-indent:-" + pt(noteIndent) + "}\n" +
		"div.cn span{display:inline-block;width:" + pt(noteIndent) + ";text-indent:0}\n")
}

// CellName returns the name of the cell of the row and the column, from 0,
// such as B3.
func CellName(row, col int) string {
	var letters []byte
	for c := col + 1; c > 0; c = (c - 1) / 26 {
		letters = append([]byte{byte('A' + (c-1)%26)}, letters...)
	}
	return string(letters) + strconv.Itoa(row+1)
}

// spend counts n nodes, and reports whether the sheet can still write
// them.
func (w *writer) spend(n int) bool {
	if w.nodes+n > w.max {
		w.stopped = true
		return false
	}
	w.nodes += n
	return true
}

// blankShare is the number of blank rows that count as one node. A page of
// blank rows counts less than one node.
const blankShare = 64

// spendBlank counts a blank row: a row that writes only the empty cell that
// spans its band. It reports whether the sheet can still write rows. A
// sheet writes at most maxBlank blank rows, so that a sheet of blank pages
// still stops: Excel prints the blank pages of the 130 columns and the
// 32770 rows of poi/xls/shared-formula-test.xls, 10729 pages, of which 5
// have ink.
func (w *writer) spendBlank() bool {
	if w.blank >= w.maxBlank {
		w.stopped = true
		return false
	}
	w.blank++
	if w.blank%blankShare == 1 {
		return w.spend(1)
	}
	return true
}

// paper returns the width and the height of the paper, turned for
// landscape.
func (w *writer) paper() (float64, float64) {
	p := w.sh.Page
	pw, ph := p.Width, p.Height
	if pw <= 0 || ph <= 0 {
		pw, ph = DefaultPage.Width, DefaultPage.Height
	}
	if p.Landscape != (pw > ph) {
		pw, ph = ph, pw
	}
	return pw, ph
}

// printable returns the width and the height of the area of the page
// within its margins, at least an inch each, without the areas of the
// header and the footer, and without the inset of a page of Excel.
func (w *writer) printable() (float64, float64) {
	pw, ph := w.paper()
	p := w.sh.Page
	return max(72, pw-p.Left-p.Right-w.inset()), max(72, ph-p.Top-p.Bottom-w.areas()-w.inset())
}

// excelInset is the space between the margins of a page of Excel that its
// cells do not take, in points: 8 dots of 600 dots per inch, across and
// down. 40 rows of 121 dots fit on a page whose margins leave 8 + 4840
// dots, and not on a page whose margins leave one dot less. The 44 rows of
// the first page of poi/xls/42464-exp-ptg-ok.xls take 6200 dots of the
// 6324 dots between the margins, and the next row of 121 dots goes to the
// next page. Excel 2024 fits poi/xlsx/structured-refs-lots-with-lookups.xlsx
// to the width of the page less the inset.
const excelInset = 0.96

// excelOrigin is how far Excel 2024 puts the text of a cell right of and
// below the place that its padding and its line give it from the margins,
// in points: 4.5 dots. The text of the cells of 88 sheets of the corpus
// with one page is 0.57 points lower and 0.51 points more to the right in
// Excel than in the layout without excelOrigin, the median of each. Excel
// moves the text by the same distance at 50%, 100% and 200%.
const excelOrigin = 4.5 * 72 / printDPI

// textOrigin returns how far the text of a cell goes right of and below
// the place that its padding and its line give it in the cell, in points:
// the gridlines take the grid of excelOrigin on each side (grid).
func (w *writer) textOrigin() (x, y float64) {
	gx, gy := w.grid()
	return excelOrigin - gx, excelOrigin - gy
}

// grid returns how far the gridlines of a sheet of Excel fall right of the
// left margin and below the top margin, in points: excelGrid, or 0 on a
// side where Excel centers the cells on the page. The paths and the text
// of poi/xls/legal-portrait.xls, which Excel centers across and down, and
// of the 3 sheets of poi/xls/57925.xls, which Excel centers across, print
// as Excel prints them without excelGrid.
func (w *writer) grid() (x, y float64) {
	if !w.wb.Excel {
		return 0, 0
	}
	x, y = excelGrid, excelGrid
	if w.sh.Page.CenterH {
		x = 0
	}
	if w.sh.Page.CenterV {
		y = 0
	}
	return x, y
}

// inset returns the width and the height of a page that its cells do not
// take: excelInset for Excel, else 0.
func (w *writer) inset() float64 {
	if w.wb.Excel {
		return excelInset
	}
	return 0
}

// areas returns the height of the areas of the header and the footer, at
// the scale of the cells when they scale with the cells.
func (w *writer) areas() float64 {
	p := w.sh.Page
	return (max(p.HeaderArea, 0) + max(p.FooterArea, 0)) * w.areaScale()
}

// areaScale returns the scale of the areas of the header and the footer.
func (w *writer) areaScale() float64 {
	if w.sh.Page.ScaleHeaderFooter && w.scale > 0 {
		return w.scale
	}
	return 1
}

// printRange writes the tables of the range r: one for each band of
// columns.
func (w *writer) printRange(r Range) error {
	sh := w.sh
	var cols []int
	width := 0.0
	for c := r.Col0; c <= r.Col1; c++ {
		if cw := w.colWidth(c); cw > 0 {
			cols = append(cols, c)
			width += cw
		}
	}
	if len(cols) == 0 {
		return nil
	}
	var titleCols []int
	if t := sh.TitleCols; t != nil {
		for c := max(0, t.First); c <= min(t.Last, MaxCols-1); c++ {
			if w.colWidth(c) > 0 {
				titleCols = append(titleCols, c)
			}
		}
	}
	w.setHeadings(r)
	w.scale = w.scaleFor(r, width+w.headW)
	bands := w.bands(cols, titleCols)
	if w.sh.Page.OverThenDown && len(bands) > 1 {
		return w.overThenDown(r, bands, titleCols)
	}
	for i, band := range bands {
		// Excel prints no page without ink after the last page with ink:
		// the last band ends at its last row that shows something. The
		// other bands keep their rows, with their pages without ink.
		// Excel prints the 5 bands of the 6 of
		// libreoffice/xlsx/tdf130959.xlsx down to the last row of the
		// sheet, although 3 of them show nothing after the row 14, and only
		// the first page of the last band. Each page of a band whose print
		// titles show something has ink: Excel prints the second page of
		// the last band of the sheet "Sheet 2" of poi/xlsx/47737.xlsx,
		// which holds only the rows of its print titles.
		br := r
		if i == len(bands)-1 {
			own := band
			if i > 0 && len(titleCols) > 0 {
				own = slices.DeleteFunc(slices.Clone(band), func(c int) bool { return slices.Contains(titleCols, c) })
			}
			if last := w.lastRow(r, own); last >= r.Row0 && !w.titlesShow(own) {
				br.Row1 = last
			}
		}
		w.moreBands = i+1 < len(bands)
		if err := w.table(br, band); err != nil {
			return err
		}
		if w.stopped {
			break
		}
	}
	return nil
}

// setHeadings sets headW and headH for the range r. Excel prints the
// headings in the font of the default style, and in a row of the default
// height. The column of the headings of the rows is 2/3 of a digit wider
// than the number of the last row of r, and at least 3 digits wide: the
// sheets of the probes c135-head-*.xlsx of round 24 of the review, in Arial
// 10, Calibri 11, Times New Roman 12 and Verdana 10, print the column as
// wide for 1, 2 and 3 digits, and 1 digit wider for each digit after.
func (w *writer) setHeadings(r Range) {
	w.headW, w.headH = 0, 0
	if !w.sh.Headings {
		return
	}
	digits := max(3, len(strconv.Itoa(r.Row1+1)))
	w.headW = (float64(digits) + 2.0/3) * DigitOf(w.style(0).Font, 11).Print
	w.headH = w.sh.grid(w.sh.DefaultRowHeight)
}

// colLetters returns the letters of the column col, from 0, such as AB.
func colLetters(col int) string {
	name := CellName(0, col)
	return name[:len(name)-1]
}

// overThenDown writes the tables of the range r in the order over, then
// down: the rows that fit on a page, in each band, then the next rows. The
// writer finds the rows of each page from their heights, which the rows of
// Excel keep. A table that shows nothing has no page.
func (w *writer) overThenDown(r Range, bands [][]int, titleCols []int) error {
	for _, rows := range w.rowPages(r, true) {
		for i, band := range bands {
			own := band
			if i > 0 && len(titleCols) > 0 {
				own = slices.DeleteFunc(slices.Clone(band), func(c int) bool { return slices.Contains(titleCols, c) })
			}
			last := w.lastRow(rows, own)
			if last < rows.Row0 {
				continue
			}
			w.moreBands = i+1 < len(bands)
			if err := w.table(rows, band); err != nil {
				return err
			}
			if w.stopped {
				return nil
			}
		}
	}
	return nil
}

// rowPages cuts the rows of the range r into the runs of rows that fit on
// a page, below the rows of the print titles. A run that starts at or
// before the print titles holds them in place, as Excel prints them
// (titlesInPlace). A manual break starts a run when breaks is set. A run
// leaves 2 points free for the borders of the table.
func (w *writer) rowPages(r Range, breaks bool) []Range {
	sh := w.sh
	_, ph := w.printable()
	full := ph/w.scale - 2 - w.headH
	avail := full
	if t := sh.TitleRows; t != nil {
		for i := max(0, t.First); i <= min(t.Last, MaxRows-1) && i-t.First < 4096; i++ {
			avail -= w.rowHeight(sh.row(i))
		}
	}
	full, avail = max(full, 1), max(avail, 1)
	var out []Range
	run := r
	used := 0.0
	inPlace := w.titlesInPlace(run.Row0, r.Row1)
	ri := sort.Search(len(sh.Rows), func(i int) bool { return sh.Rows[i].Index >= r.Row0 })
	for i := r.Row0; i <= r.Row1; i++ {
		var row *Row
		for ri < len(sh.Rows) && sh.Rows[ri].Index < i {
			ri++
		}
		if ri < len(sh.Rows) && sh.Rows[ri].Index == i {
			row = &sh.Rows[ri]
		}
		h := w.rowHeight(row)
		if w.isTitle(i) && !inPlace {
			h = 0
		}
		room := avail
		if inPlace {
			room = full
		}
		if i > run.Row0 && ((used > 0 && used+h > room) || (breaks && w.rowBreaks[i] && h > 0)) {
			run.Row1 = i - 1
			out = append(out, run)
			run.Row0, used = i, 0
			inPlace = w.titlesInPlace(i, r.Row1)
			if w.isTitle(i) && !inPlace {
				h = 0
			}
		}
		used += h
	}
	run.Row1 = r.Row1
	return append(out, run)
}

// titlesInPlace reports whether a page that starts at the row row0, of
// rows that end at the row row1, holds the rows of the print titles in
// place: Excel prints the rows of a page that starts at or before the
// print titles in their order, and prints the print titles above the rows
// of the later pages only.
func (w *writer) titlesInPlace(row0, row1 int) bool {
	t := w.sh.TitleRows
	return t != nil && row0 <= t.First && t.Last <= row1
}

// titlesShow reports whether the rows of the print titles show something
// in the columns of band, which are sorted.
func (w *writer) titlesShow(band []int) bool {
	t := w.sh.TitleRows
	if t == nil || len(band) == 0 {
		return false
	}
	r := Range{Row0: max(0, t.First), Row1: min(t.Last, MaxRows-1), Col0: band[0], Col1: band[len(band)-1]}
	return r.Row0 <= r.Row1 && w.lastRow(r, band) >= r.Row0
}

// lastRow returns the last row of the range r that shows something in the
// columns of band, or r.Row0-1 when no row does: a cell with text, with an
// empty text (usedRange) or with a style that draws, a merged cell, or an
// image. The columns of band are
// sorted. A sheet that prints the headings shows each
// row, with its heading, as the first band of
// libreoffice/xlsx/tdf136721-letter-sized-paper.xlsx prints.
func (w *writer) lastRow(r Range, band []int) int {
	if len(band) == 0 {
		return r.Row0 - 1
	}
	if w.sh.Headings {
		return r.Row1
	}
	in := func(c0, c1 int) bool {
		k := sort.SearchInts(band, c0)
		return k < len(band) && band[k] <= c1
	}
	last := r.Row0 - 1
	for _, m := range w.sh.Merges {
		if m.Row0 <= r.Row1 && m.Row1 >= r.Row0 && in(m.Col0, m.Col1) {
			last = max(last, min(m.Row1, r.Row1))
		}
	}
	for i, img := range w.images {
		if img.Row <= r.Row1 && w.ends[i][0] >= r.Row0 && in(img.Col, w.ends[i][1]) {
			last = max(last, min(w.ends[i][0], r.Row1))
		}
	}
	hi := sort.Search(len(w.sh.Rows), func(i int) bool { return w.sh.Rows[i].Index > r.Row1 })
	for i := hi - 1; i >= 0 && w.sh.Rows[i].Index > last && w.sh.Rows[i].Index >= r.Row0; i-- {
		row := &w.sh.Rows[i]
		if row.Hidden {
			continue
		}
		if row.Style != 0 && w.style(row.Style).visible() {
			return row.Index
		}
		for _, c := range row.Cells {
			if in(c.Col, c.Col) && (c.holds() || w.style(c.Style).visible()) {
				return row.Index
			}
		}
		if w.wb.Excel {
			if cell, _ := w.carry(row, r.Col0, band[0]); cell != nil {
				return row.Index
			}
		}
	}
	return last
}

// scaleFor returns the scale of the cells of the range r, whose printed
// columns are width points wide.
func (w *writer) scaleFor(r Range, width float64) (s float64) {
	// the heights of the rows without the rounding of a scale
	w.scale = 0
	p := w.sh.Page
	if !p.Fit {
		s := p.Scale
		if s <= 0 {
			s = 1
		}
		return min(4, max(0.1, s))
	}
	pw, ph := w.paper()
	// Excel leaves the inset at the left of the cells and twice the inset
	// in the height of each page
	pw, ph = max(72, pw-p.Left-p.Right-w.inset()), max(72, ph-p.Top-p.Bottom-2*w.inset())
	defer func() {
		// Excel fits the cells at a whole percent
		s = max(0.1, math.Floor(s*100+1e-9)/100)
		if p.FitHeight > 0 {
			s = w.fitRows(r, s, p.FitHeight)
		}
	}()
	s = 1.0
	if p.FitWidth > 0 && width > 0 {
		s = min(s, float64(p.FitWidth)*pw/width)
	}
	if p.FitHeight > 0 {
		// Each page holds the areas of the header and the footer, at the
		// scale of the cells when they scale with the cells.
		n := float64(p.FitHeight)
		areas := max(p.HeaderArea, 0) + max(p.FooterArea, 0)
		if h := w.fitHeight(r, p.FitHeight); h > 0 && p.ScaleHeaderFooter {
			s = min(s, n*ph/(h+n*areas))
		} else if h > 0 {
			s = min(s, n*max(ph-areas, 1)/h)
		}
	}
	return s
}

// maxFitRows bounds the rows that fitRows cuts into pages.
const maxFitRows = 1 << 16

// fitRows returns the largest scale, in whole percents up to s, at which
// the rows of the range r print on n pages. The rows of the print titles
// repeat on each page and a row does not break, so the scale that fits the
// height of the rows can need a page more. Excel ignores the manual breaks
// when it fits the cells to pages.
func (w *writer) fitRows(r Range, s float64, n int) float64 {
	if r.Row1-r.Row0 >= maxFitRows {
		return s
	}
	fits := func(pct int) bool {
		w.scale = float64(pct) / 100
		return len(w.rowPages(r, false)) <= n
	}
	defer func(old float64) { w.scale = old }(w.scale)
	hi := int(math.Round(s * 100))
	if hi <= 10 || fits(hi) {
		return s
	}
	// the largest percent that fits, between 10 and hi
	lo := 10
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return float64(lo) / 100
}

// height returns the height of the rows of r in points.
func (w *writer) height(r Range) float64 {
	sh := w.sh
	n := r.Row1 - r.Row0 + 1
	h := 0.0
	for i := range sh.Rows {
		row := &sh.Rows[i]
		if row.Index < r.Row0 || row.Index > r.Row1 {
			continue
		}
		n--
		h += w.rowHeight(row)
	}
	return h + float64(n)*w.rowHeight(nil)
}

// fitHeight returns the height of the rows of r that Excel fits to n
// pages, in points: the printed heights of the rows, and the print titles
// once for each page. Excel 2024 saves the scale that it fits in the file,
// and 9 sheets of 1 and 2 pages, with print titles or without, take that
// scale, with twice the inset off the height of the page. It fits
// libreoffice/xlsx/tdf58243.xlsx, with a title row, to 2 pages at 51%, and
// libreoffice/xlsx/tdf148820.xlsx to a page at 74%.
func (w *writer) fitHeight(r Range, n int) float64 {
	sh := w.sh
	h := w.height(r)
	if t := sh.TitleRows; t != nil {
		h += float64(n) * w.height(Range{Row0: max(0, t.First), Row1: min(t.Last, MaxRows-1)})
	}
	return h
}

// bands cuts the columns into the bands that fit the width of the page,
// with the title columns in each band after the first. A manual break of
// a column starts a band.
func (w *writer) bands(cols, titleCols []int) [][]int {
	pw, _ := w.printable()
	avail := pw/w.scale - w.headW
	titleWidth := 0.0
	for _, c := range titleCols {
		titleWidth += w.colWidth(c)
	}
	var bands [][]int
	var band []int
	used := 0.0
	for _, c := range cols {
		cw := w.colWidth(c)
		if len(band) > 0 && (used+cw > avail+0.01 || w.colBreaks[c]) {
			bands = append(bands, band)
			band, used = nil, 0
		}
		if len(band) == 0 && len(bands) > 0 && len(titleCols) > 0 && !slices.Contains(titleCols, c) {
			band = append(band, titleCols...)
			used = titleWidth
		}
		if !slices.Contains(band, c) {
			band = append(band, c)
			used += cw
		}
	}
	if len(band) > 0 {
		bands = append(bands, band)
	}
	for _, b := range bands {
		slices.Sort(b)
	}
	return bands
}

// pt formats a length in points for CSS.
func pt(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) + "pt"
}

// hex formats a color for CSS.
func hex(c color.NRGBA) string {
	if c.A == 0 {
		return "#000000"
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// quote returns s as a string of CSS.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\A `)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\%x `, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// fontFamily returns the value of font-family for f.
func fontFamily(f Font, def Font) string {
	family, generic := families(f, def)
	if family == "" {
		return generic
	}
	fallback := f.Fallback
	if f.Family == "" {
		fallback = def.Fallback
	}
	if fallback != "" && fallback != family {
		return quote(family) + ", " + quote(fallback) + ", " + generic
	}
	return quote(family) + ", " + generic
}

// families returns the family and the generic family of the font f, with
// the family of def when f has none. The generic family follows the
// family: a font with a family of its own and no generic family is
// sans-serif.
func families(f Font, def Font) (family, generic string) {
	family, generic = f.Family, f.Generic
	if family == "" {
		family = def.Family
		if generic == "" {
			generic = def.Generic
		}
	}
	if generic == "" {
		generic = "sans-serif"
	}
	return family, generic
}

// fontCSS writes the declarations of the font f, at the scale s. def is
// the font of the default style.
func fontCSS(b *strings.Builder, f, def Font, s float64) {
	size := f.Size
	if size <= 0 {
		size = def.Size
	}
	if size <= 0 {
		size = 11
	}
	b.WriteString("font-family:" + fontFamily(f, def) + ";font-size:" + pt(size*s) + ";")
	if f.Bold {
		b.WriteString("font-weight:bold;")
	}
	if f.Italic {
		b.WriteString("font-style:italic;")
	}
	var deco []string
	switch f.Underline {
	case 1:
		deco = append(deco, "underline")
	case 2:
		deco = append(deco, "underline")
	}
	if f.Strike {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		b.WriteString("text-decoration:" + strings.Join(deco, " ") + ";")
		if f.Underline == 2 {
			b.WriteString("text-decoration-style:double;")
		}
	}
	if f.Color.A != 0 {
		b.WriteString("color:" + hex(f.Color) + ";")
	}
	if f.HasCharset {
		// the layout draws a font that neither ivy nor Windows has with
		// the font that Office draws for it in the charset (D104)
		b.WriteString("-ivy-font-charset:" + strconv.Itoa(int(f.Charset)) + ";")
	}
	b.WriteString(vertAlignCSS(f, def, s))
}

// vertAlignCSS returns the declarations that raise the text of a
// superscript font f, or lower the text of a subscript one, at 0.7 of its
// size at the scale s. def is the default font. It returns "" for another
// font.
func vertAlignCSS(f, def Font, s float64) string {
	size := f.Size
	if size <= 0 {
		size = def.Size
	}
	if size <= 0 {
		size = 11
	}
	switch f.VertAlign {
	case 1:
		return "vertical-align:super;font-size:" + pt(size*s*0.7) + ";"
	case 2:
		return "vertical-align:sub;font-size:" + pt(size*s*0.7) + ";"
	}
	return ""
}

// css writes the style sheet of the document.
func (w *writer) css(b *strings.Builder) {
	w.pageRule(b)
	def := w.style(0)
	s := w.scale
	b.WriteString("html,body{margin:0;padding:0}\n")
	b.WriteString("table.sh{table-layout:fixed;border-collapse:collapse;border-spacing:0;")
	fontCSS(b, def.Font, def.Font, s)
	// Excel and LibreOffice print at a page break only the borders that
	// the cells on each side of the break hold. The probe brk.xlsx of
	// round 31 of the review prints so in Excel 2024, and in LibreOffice
	// once it is saved as ods.
	b.WriteString("-ivy-break-borders:cell;")
	if f := w.frame(); f > 0 {
		// the layout draws the border of the table on each page
		// (breakEdges)
		b.WriteString("border:" + pt(f) + " solid #000000;")
	}
	if w.sh.Page.CenterH {
		b.WriteString("margin-left:auto;margin-right:auto;")
	}
	if w.sh.RightToLeft {
		// the layout puts the first column at the right, and the table
		// at the right margin. The text of a cell keeps its own order.
		b.WriteString("direction:rtl;margin-left:auto;")
	}
	b.WriteString("}\n")
	b.WriteString("table.sh+table.sh{break-before:page}\n")
	for _, rule := range w.shifts {
		b.WriteString(rule)
	}
	b.WriteString("tr{break-inside:avoid;height:" + pt(w.rowHeight(nil)*s) + "}\n")
	b.WriteString("tr.pb{break-before:page}\n")
	// a cell of Excel takes its padding from its style (styleCSS)
	pad := "0 " + pt(w.padding(def, s))
	if w.wb.Excel {
		pad = "0"
	}
	b.WriteString("td{padding:" + pad + ";vertical-align:bottom;white-space:pre;text-align:left;overflow:visible;line-height:normal;")
	if w.sh.RightToLeft {
		b.WriteString("direction:ltr;")
	}
	if w.sh.Gridlines {
		// the gridlines fall on whole pixels, as a spreadsheet draws them
		b.WriteString("border:" + pt(max(0.5, 0.5*s)) + " solid " + gridColor + ";-ivy-stroke-adjust:pixels;")
	}
	// the cells of the default style take its fill, its borders and its
	// alignment
	w.styleCSS(b, def, false)
	b.WriteString("}\n")
	b.WriteString("td.c{overflow:hidden}\ntd.a{position:relative}\ndiv.fb{position:absolute;z-index:-1}\n")
	if w.sh.Headings {
		b.WriteString("td.hd{padding:0;text-align:center;overflow:hidden;background-color:transparent;border:" +
			pt(max(0.5, headingBorder*s)) + " solid #000000}\n")
	}
	// Excel draws the pictures, the shapes and the charts over the cells:
	// the white rectangles of libreoffice/xlsx/tdf66668.xlsx hide the text
	// of the cells under them. The z-index of 1 of each picture puts it
	// over a cell that clips its text, which is a stacking context of its
	// own, later in the table.
	b.WriteString("div.cl{position:absolute;left:0;top:0;overflow:hidden;z-index:1}\ndiv.wc{overflow:hidden;position:relative}\n")
	if w.sh.RightToLeft {
		b.WriteString("div.cl{left:auto;right:0}\n")
	}
	b.WriteString("div.wt,div.wm,div.wb{position:absolute;left:0;right:0;overflow:hidden}\ndiv.wt{top:0}\n")
	b.WriteString("div.wm{top:50%;transform:translateY(-50%)}\ndiv.wb{bottom:0}\n")
	b.WriteString("div.db,img.ic{position:absolute}\nspan.t{position:relative}\n")
	b.WriteString("span.lc{display:inline-block;overflow:hidden;vertical-align:top}\n")
	b.WriteString("span.r{display:inline-block}\nspan.cr{display:inline-block}\nspan.fl{float:left;position:relative}\nspan.pd{visibility:hidden}\n")
	b.WriteString("span.sl,span.sb,span.sr{display:inline-block;width:0}\nspan.sl>span,span.sb>span,span.sr>span{display:inline-block}\n")
	b.WriteString("span.sl>span{transform:translateX(-100%)}\nspan.sb>span{transform:translateX(-50%)}\n")
	b.WriteString("div.ph{position:absolute;z-index:1;border:0.75pt solid #808080;background:#f2f2f2;color:#404040;font-size:9pt;white-space:normal;text-align:center;overflow:hidden}\ndiv.pl{border-color:transparent;background:none}\n")
	b.WriteString("p.note{margin:6pt 0 0;font-family:sans-serif;font-size:9pt;color:#606060}\n")
	b.WriteString("div.cm{break-before:page;white-space:pre-wrap}\ndiv.cm p{margin:0 0 10pt}\n")
	w.notesPage(b)
	ids := make([]int, 0, len(w.used))
	for i := range w.used {
		ids = append(ids, i)
	}
	slices.Sort(ids)
	for _, i := range ids {
		b.WriteString("td.s" + strconv.Itoa(i) + "{")
		w.styleCSS(b, w.style(i), true)
		b.WriteString("}\n")
	}
	// the alignment General of a number and of a boolean, after the
	// styles, which can undo the alignment of the default style
	b.WriteString("td.n{text-align:right}\ntd.x{text-align:center}\n")
}

// styleCSS writes the declarations of the style st. own is set for a style
// other than the default style: it writes the font too, and it undoes what
// the default style sets on each cell and st does not. The cells of the
// default style take the font of the table.
func (w *writer) styleCSS(b *strings.Builder, st *Style, own bool) {
	s := w.scale
	def := w.style(0)
	if own {
		// a cell is not raised or lowered: the text of a cell of a
		// superscript or a subscript font goes in a span (content)
		f := st.Font
		f.VertAlign = 0
		fontCSS(b, f, def.Font, s)
		w.resetCSS(b, st, def)
	}
	if st.Fill.A != 0 {
		b.WriteString("background-color:" + hex(st.Fill) + ";")
	}
	for k, side := range [4]string{"top", "right", "bottom", "left"} {
		bd := st.Borders[k]
		if bd.Width <= 0 {
			continue
		}
		line := bd.Line
		if line == "" {
			line = "solid"
		}
		b.WriteString("border-" + side + ":" + pt(w.borderWidth(bd, s)) + " " + line + " " + hex(bd.Color) + ";")
	}
	switch st.HAlign {
	case "center", "centerContinuous", "distributed":
		b.WriteString("text-align:center;")
	case "right":
		b.WriteString("text-align:right;")
	case "left", "fill":
		b.WriteString("text-align:left;")
	case "justify":
		b.WriteString("text-align:justify;")
	}
	switch st.VAlign {
	case "top":
		b.WriteString("vertical-align:top;")
	case "center", "justify", "distributed":
		b.WriteString("vertical-align:middle;")
	}
	if wraps(st) {
		b.WriteString("white-space:pre-wrap;overflow-wrap:break-word;")
	}
	if w.wb.Excel {
		// the padding of a cell depends on its font and on its borders
		b.WriteString("padding-left:" + pt(w.sidePadding(st, 3)) + ";padding-right:" + pt(w.sidePadding(st, 1)) + ";")
	} else if st.Indent > 0 {
		side := "left"
		if st.HAlign == "right" {
			side = "right"
		}
		b.WriteString("padding-" + side + ":" + pt(cellPadding*s+st.Indent) + ";")
	}
}

// padding returns the padding of a cell of the style st at the left and at
// the right, in points, at the scale s: excelPadding and a quarter of a
// digit of its font at that scale for a workbook of Excel, else cellPadding
// at that scale.
func (w *writer) padding(st *Style, s float64) float64 {
	if !w.wb.Excel {
		return cellPadding * s
	}
	def := w.style(0).Font
	f := st.Font
	if f.Family == "" {
		f.Family = def.Family
	}
	size := f.Size
	if size <= 0 {
		size = def.Size
	}
	if !(size > 0) || size > 409 {
		size = 11
	}
	f.Size = min(409, size*s)
	return DigitOf(f, 11).Print/4 + excelPadding
}

// excelTextTop is the space between the top of a cell of Excel and the
// box of its text, when the text sits at the top of the cell, in points:
// 3.5 dots of 600 dots per inch.
const excelTextTop = 3.5 * 72 / printDPI

// textShift returns how far the text of a cell of the style st goes down
// from where the layout puts it, in points at the scale of the cells, so
// that its baseline is where Excel 2024 prints it, or 0. height is the
// height of the cell, in points without the scale. shrunk is the size of
// a font that shrinks to fit the cell, and lineH the height of the line
// that the cell sets, at the scale of the cells, or 0. The layout puts a
// line of a font of the normal height in the box of the ascent and the
// descent of hhea of the font, and a line of the height lineH around the
// middle of that box. Excel puts it in the box of usWinAscent and
// usWinDescent of OS/2, with the external leading over usWinAscent, at
// the size of the font on the printer:
//
//   - At the top of a cell, the box of Excel starts excelTextTop below the
//     middle of the gridline.
//   - In the middle of a cell, the box of Excel without its leading has
//     its middle in the middle of the cell.
//   - At the bottom of a cell, the box of Excel, with its leading under
//     usWinDescent, ends 5.5 dots above the middle of the gridline at
//     100%, 1.5 dots at 50% and 15.5 dots at 200%. A font that is lower
//     than the default font of the workbook takes the box of the default
//     font under its baseline. In a row that holds the box of the font
//     and the gap, but not the box of the default font, the box, with
//     usWinAscent, starts at the middle of the gridline at the top, and
//     Excel cuts the bottom of the text: the rows of 102 dots of Arial of
//     10 points under Calibri of 11 points of poi/xls/mr-extra-lines.xls
//     and poi/xls/45365-2.xls print so. A text in a row lower than its box
//     and the gap keeps its place at the bottom, and Excel cuts its top,
//     as the rows of 72 to 115 dots of Calibri of 11 points of
//     c90-scale.xlsx and the rows of 6 to 10 points of c90-low.xlsx of the
//     review show. In a row with Row.ThickBottom, which thick is, the text
//     goes up by thickLift.
//
// The rules put the baselines of Calibri, Cambria, Arial, Verdana and Times
// New Roman of 8 to 22 points within 0.25 points of Excel, at 50%, 100%
// and 200%. They move Calibri of 11 points at the bottom 0.66 points up,
// and at the top 2.48 points down. Then the text goes down by textOrigin.
func (w *writer) textShift(cell *Cell, st *Style, height, shrunk, lineH float64, thick bool) float64 {
	if !w.wb.Excel || w.sh.Lines == nil || st.Rotation != 0 {
		return 0
	}
	s := w.scale
	_, origin := w.textOrigin()
	def := w.style(0).Font
	defSize := def.Size
	if !(defSize > 0) {
		defSize = 11
	}
	f := st.Font
	if f.Family == "" {
		f.Family, f.Generic = def.Family, def.Generic
	}
	size := f.Size
	if !(size > 0) {
		size = defSize
	}
	// the largest font of the runs, as room takes it
	for _, r := range cell.Runs {
		if r.Font != nil && r.Font.Size > size {
			family, generic := f.Family, f.Generic
			f = *r.Font
			if f.Family == "" {
				f.Family, f.Generic = family, generic
			}
			size = r.Font.Size
		}
	}
	if shrunk > 0 {
		size = shrunk / s
	}
	bx, ok := w.sh.Lines.box(f, min(409, size)*s)
	if !ok {
		return 0
	}
	// extra is the leading that Excel gives the font past its face, which
	// goes under the text
	extra := measuredLead(f, size, math.Round(min(409, size)*s*printDPI/72)) * 72 / printDPI
	// half is the half of the line box of the layout, and up the part of
	// the line from its middle to its baseline
	half := (bx.ascent + bx.descent) / 2
	if lineH > 0 {
		half = lineH / 2
	}
	up := (bx.ascent - bx.descent) / 2
	// inside returns the part of the gridline or the border of the side
	// k of the cell inside the cell
	inside := func(k int) float64 {
		if bd := st.Borders[k]; bd.Width > 0 {
			return w.borderWidth(bd, s) / 2
		}
		if w.sh.Gridlines {
			return max(0.5, 0.5*s) / 2
		}
		return 0
	}
	switch st.VAlign {
	case "top":
		return origin + bx.above + bx.lead + excelTextTop - (inside(0) + half + up)
	case "center":
		return origin + ((bx.above-bx.below)-(bx.ascent-bx.descent))/2
	case "", "bottom":
		below := bx.below + bx.lead + extra
		db, ok := w.sh.Lines.box(def, defSize*s)
		db.lead += measuredLead(def, defSize, math.Round(defSize*s*printDPI/72)) * 72 / printDPI
		if ok {
			below = max(below, db.below+db.lead)
		}
		// the gap of 1.5, 5.5 and 15.5 dots at 50%, 100% and 200%
		gap := 8*s - 2.5
		if s > 1 {
			gap = 10*s - 4.5
		}
		gap = max(0, gap) * 72 / printDPI
		shift := origin + inside(2) + half - up - (below + gap)
		if height*s >= bx.winAbove+bx.lead+bx.below+extra+gap {
			// the baseline of the box at the top of the cell, less the
			// baseline that the layout gives the text at the bottom
			top := origin + bx.winAbove + bx.lead - (height*s - inside(2) - half + up)
			shift = max(shift, top)
		}
		if thick {
			lift := thickLift
			if wraps(st) {
				lift *= 2
			}
			shift -= lift * s
		}
		return shift
	}
	return 0
}

// thickLift is how far Excel 2024 prints a line of text at the bottom of
// a cell of a row with Row.ThickBottom higher than in another row, at 100%,
// in points: 8 dots, and 16 dots for a text that wraps. It prints the text
// at the top and in the middle of the cell at the same place. The rows of
// 12, 12.75 and 20 points of bold Arial of 9 points of c105-thick.xlsx of
// the review, with no border and with a medium and a thick border, and the
// first row of the sheet "Pilot Loans" of poi/xls/42464-exp-ptg-ok.xls
// print so.
const thickLift = 8.0 * 72 / printDPI

// sidePadding returns the padding of the side k of a cell of the style st,
// 1 for the right and 3 for the left, at the scale of the cells, in points.
// Excel puts the text at a distance from the middle of the gridline or the
// border, and the layout from the inside of the border, which takes half
// of its width inside the cell. The indent of the cell goes on the side of
// its alignment.
func (w *writer) sidePadding(st *Style, k int) float64 {
	s := w.scale
	pad := w.padding(st, s)
	if bd := st.Borders[k]; bd.Width > 0 {
		pad -= w.borderWidth(bd, s) / 2
	} else if w.sh.Gridlines {
		pad -= max(0.5, 0.5*s) / 2
	}
	if st.Indent > 0 && (k == 1) == (st.HAlign == "right") {
		pad += st.Indent
	}
	// the text moves right by textOrigin
	origin, _ := w.textOrigin()
	if k == 3 {
		pad += origin
	} else {
		pad -= origin
	}
	return max(0, pad)
}

// resetCSS writes the declarations that undo on a cell of the style st what
// the default style def sets on each cell, when st does not set it.
func (w *writer) resetCSS(b *strings.Builder, st, def *Style) {
	if def.Fill.A != 0 && st.Fill.A == 0 {
		b.WriteString("background-color:transparent;")
	}
	grid := "none"
	if w.sh.Gridlines {
		grid = pt(max(0.5, 0.5*w.scale)) + " solid " + gridColor
	}
	for k, side := range [4]string{"top", "right", "bottom", "left"} {
		if def.Borders[k].Width > 0 && st.Borders[k].Width <= 0 {
			b.WriteString("border-" + side + ":" + grid + ";")
		}
	}
	if def.HAlign != "" && st.HAlign == "" {
		// a number of the alignment General goes to the right with the
		// class n, which comes after the styles
		b.WriteString("text-align:left;")
	}
	if def.VAlign != "" && def.VAlign != "bottom" && (st.VAlign == "" || st.VAlign == "bottom") {
		b.WriteString("vertical-align:bottom;")
	}
	if wraps(def) && !wraps(st) {
		b.WriteString("white-space:pre;overflow-wrap:normal;")
	}
	if def.Indent > 0 && st.Indent <= 0 && !w.wb.Excel {
		b.WriteString("padding:0 " + pt(cellPadding*w.scale) + ";")
	}
}

// wraps reports whether the text of a cell of the style st breaks into
// lines.
func wraps(st *Style) bool {
	return st.Wrap || st.VAlign == "justify" || st.VAlign == "distributed" || st.HAlign == "justify" || st.HAlign == "distributed"
}

// borderWidth returns the width in points of the border bd at the scale
// s: at least half a point, so that a border shows at a small scale. A
// border thinner than half a point keeps its width: Excel prints the hair
// borders of poi/xls/landscape-a4-drawing.xls one dot wide, 0.12 points,
// and LibreOffice prints its hairlines 0.1 points wide (odf).
func (w *writer) borderWidth(bd Border, s float64) float64 {
	width := max(bd.Width*s, min(0.5, bd.Width))
	if bd.Line == "double" {
		width = max(width, 2.25*s)
	}
	return width
}

// pageRule writes the rule @page of the sheet, with its header and its
// footer.
func (w *writer) pageRule(b *strings.Builder) {
	p := w.sh.Page
	pw, ph := w.paper()
	top := max(0, p.Top) + max(p.HeaderArea, 0)*w.areaScale()
	bottom := max(0, p.Bottom) + max(p.FooterArea, 0)*w.areaScale()
	// The cells start at the top margin and at the left margin, and the
	// inset goes to the bottom margin and to the right margin, so that a
	// page holds the rows and the columns that Excel prints on it. Excel
	// puts the gridlines right of and below the margins (grid), so the
	// margins of a sheet of Excel take the grid from the inset. The
	// header and the footer stay at their places in the margins, which
	// take the inset.
	in := w.inset()
	gx, gy := w.grid()
	left, right := max(0, p.Left)+gx, max(0, p.Right)+in-gx
	if w.sh.RightToLeft {
		// the cells start at the right margin
		left, right = max(0, p.Left)+in-gx, max(0, p.Right)+gx
	}
	b.WriteString("@page{size:" + pt(pw) + " " + pt(ph) + ";margin:" +
		pt(top+gy) + " " + pt(right) + " " + pt(bottom+in-gy) + " " + pt(left) + ";")
	header, footer := w.sh.Header, w.sh.Footer
	if header.Empty() && footer.Empty() && w.sh.Name != "" {
		// The name of the sheet, small and light, tells a reader which
		// sheet a page shows. It is not ink that a printout has.
		b.WriteString("@top-left{content:" + quote(w.sh.Name) +
			";vertical-align:top;padding-top:" + pt(max(0, min(p.Header, top-10))) +
			";font-family:sans-serif;font-size:8pt;color:#909090}")
	}
	w.marginBoxes(b, header, "top", p.Header, top)
	w.marginBoxes(b, footer, "bottom", p.Footer, bottom)
	b.WriteString("}\n")
}

// marginBoxes writes the margin boxes of a header or a footer. edge is the
// distance of the text from the edge of the paper, and margin the margin
// of the page on that side.
func (w *writer) marginBoxes(b *strings.Builder, hf HeaderFooter, side string, edge, margin float64) {
	if hf.Empty() {
		return
	}
	def := w.style(0).Font
	font := def
	if hf.Font != nil {
		font = *hf.Font
	}
	align := "top"
	if side == "bottom" {
		align = "bottom"
	}
	if side == "bottom" && w.wb.Excel {
		// Excel prints the text of a footer 2 points higher than a line
		// that ends at the footer margin, in Calibri 11, Times New Roman
		// 11 and 12 (poi/xlsx/header-footer.xlsx and the footers of
		// poi/xls/basic-expense-template-2011.xls and
		// poi/xls/conditional-formatting-samples.xls).
		edge += footerRaise
	}
	if side == "top" && w.wb.Excel && w.sh.Lines != nil {
		// Excel prints a line of a header as high as a line of a cell
		// that wraps (ExcelRows.Line), with the room above the text: 3.5
		// points lower than a line that starts at the header margin, in
		// Calibri 11 (poi/xlsx/header-footer.xlsx)
		size := font.Size
		if !(size > 0) {
			size = def.Size
		}
		if size > 0 {
			s := 1.0
			if w.sh.Page.ScaleHeaderFooter && w.scale > 0 {
				s = w.scale
			}
			edge += max(0, w.sh.Lines.Line(font)-size) * s
		}
	}
	for _, part := range []struct {
		name   string
		fields []Field
	}{{"left", hf.Left}, {"center", hf.Center}, {"right", hf.Right}} {
		if len(part.fields) == 0 {
			continue
		}
		var content []string
		for _, f := range part.fields {
			switch f.Kind {
			case FieldText:
				content = append(content, quote(f.Text))
			case FieldPage:
				content = append(content, "counter(page)")
			case FieldPages:
				content = append(content, "counter(pages)")
			case FieldSheet:
				content = append(content, quote(w.sh.Name))
			case FieldTitle:
				content = append(content, quote(w.wb.Title))
			case FieldFile:
				content = append(content, quote(w.wb.FileName))
			}
		}
		b.WriteString("@" + side + "-" + part.name + "{content:" + strings.Join(content, " ") +
			";vertical-align:" + align + ";padding-" + side + ":" + pt(max(0, min(edge, margin-10))) +
			";white-space:pre;")
		s := 1.0
		if w.sh.Page.ScaleHeaderFooter && w.scale > 0 {
			s = w.scale
		}
		fontCSS(b, font, def, s)
		b.WriteString("}")
	}
}

// table writes the table of the range r for the columns of band. The rows
// of the print titles go in its head. When r starts at or before the print
// titles, the rows of its first page go in a table of their own, with the
// print titles in place, and the head of the next table repeats them on
// the later pages (titlesInPlace).
func (w *writer) table(r Range, band []int) error {
	if !w.titlesInPlace(r.Row0, r.Row1) {
		return w.tableOf(r, band, true)
	}
	first := w.rowPages(r, true)[0]
	// The next table starts at no merged cell: the layout cuts a merged
	// cell at the end of a page as Excel does, and the parts of a long
	// sheet repeat the first row of a table (D55).
	for moved := true; moved; {
		moved = false
		for _, m := range w.sh.Merges {
			if m.Row0 > w.sh.TitleRows.Last && m.Row0 <= first.Row1 && m.Row1 > first.Row1 {
				first.Row1, moved = m.Row0-1, true
			}
		}
	}
	if err := w.tableOf(first, band, false); err != nil || first.Row1 >= r.Row1 || w.stopped {
		return err
	}
	r.Row0 = first.Row1 + 1
	return w.tableOf(r, band, true)
}

// tableOf writes the table of the range r for the columns of band, with
// the rows of the print titles in its head when titles is set, or else
// with the rows of the print titles in place.
func (w *writer) tableOf(r Range, band []int, titles bool) error {
	sh := w.sh
	if !w.spend(2 + len(band)) {
		return nil
	}
	b := &w.body
	span := tableSpan{start: b.Len()}
	b.WriteString(`<table class="sh"`)
	shift := ""
	if w.wb.Excel {
		shift = "g" + strconv.Itoa(len(w.tables))
		b.WriteString(` id="` + shift + `"`)
	}
	w.left = -1
	total := w.headW
	for _, c := range band {
		total += w.colWidth(c)
	}
	b.WriteString(` style="width:` + pt(total*w.scale))
	if top := w.centerTop(r); top > 0 {
		b.WriteString(";margin-top:" + pt(top))
	}
	b.WriteString(`"`)
	b.WriteString("><colgroup>")
	if w.headW > 0 {
		b.WriteString(`<col style="width:` + pt(w.headW*w.scale) + `">`)
	}
	for _, c := range band {
		b.WriteString(`<col style="width:` + pt(w.colWidth(c)*w.scale) + `">`)
	}
	b.WriteString("</colgroup>")
	// the head holds the headings of the columns and the print titles,
	// which repeat on each page
	var head Range
	hasTitles := false
	if t := sh.TitleRows; t != nil && titles {
		head = Range{Row0: max(0, t.First), Row1: min(t.Last, MaxRows-1), Col0: r.Col0, Col1: r.Col1}
		hasTitles = head.Row0 <= head.Row1
	}
	if w.headH > 0 || hasTitles {
		b.WriteString("<thead>")
		if w.headH > 0 {
			w.columnHeadings(band)
			span.heads, span.head, span.headTop = 1, round2(w.headH*w.scale), headingBorder
		}
		if hasTitles {
			var rec tableSpan
			w.rec = &rec
			if w.wb.Excel {
				w.below = w.nextShown(head.Row1 + 1)
			}
			err := w.rows(head, band, false)
			w.rec, w.below = nil, -1
			if err != nil {
				return err
			}
			span.heads += len(rec.rows)
			for _, row := range rec.rows {
				span.head += row.h
			}
			if w.headH == 0 && len(rec.rows) > 0 {
				span.headTop = rec.rows[0].top
			}
		}
		b.WriteString("</thead>")
	}
	b.WriteString("<tbody>")
	span.body = b.Len()
	w.rec = &span
	err := w.rows(r, band, sh.TitleRows != nil && titles)
	w.rec = nil
	span.rowsEnd = b.Len()
	b.WriteString("</tbody></table>")
	span.end = b.Len()
	if shift != "" {
		w.gridShift(shift, &span)
	}
	w.tables = append(w.tables, span)
	return err
}

// excelGrid is how far Excel 2024 prints the gridlines of a sheet right of
// the left margin and below the top margin, in points: 4 dots of 600 dots
// per inch, the half of excelInset. Excel prints each border with its
// middle on the gridline, at 50%, 100% and 200%. The text of a cell takes
// its place from the gridline, whatever the width of the border. The
// layout puts the first gridline of a table at half the width of the
// border of its first row below its top, and at half the width of the
// border of its first cell right of its left, so that the borders do not
// stick out of the table. The pages of the sheets of c105-grid.xlsx of the
// review, with no border, a thin, a medium and a thick border and the
// gridlines, print so.
const excelGrid = excelInset / 2

// gridShift adds the rule of the table of the id name, which moves the
// table of span up and left by the half of the widths of its borders at the
// top and at the left, so that its first gridline falls on the margin of
// the page. The rule @page moves the margins by the grid (pageRule). The
// table moves on each page, so that a page whose first row has a border of
// another width keeps the difference of the halves. A table that Excel
// centers on a side stays at its place on that side: the layout centers
// its borders, and Excel its gridlines, which is the same.
func (w *writer) gridShift(name string, span *tableSpan) {
	top, left := 0.0, max(0, w.left)
	if w.headH > 0 || w.headW > 0 {
		hd := max(0.5, headingBorder*w.scale)
		if w.headH > 0 {
			top = hd
		}
		if w.headW > 0 {
			left = hd
		}
	}
	if w.headH == 0 {
		switch {
		case span.heads > 0:
			top = span.headTop
		case len(span.rows) > 0:
			top = span.rows[0].top
		}
	}
	if f := w.frame(); f > 0 {
		top, left = max(top, f), max(left, f)
	}
	if w.sh.Page.CenterV {
		top = 0
	}
	if w.sh.Page.CenterH {
		left = 0
	}
	if top <= 0 && left <= 0 {
		return
	}
	if w.sh.RightToLeft {
		// the first column is at the right
		left = -left
	}
	w.shifts = append(w.shifts, "#"+name+"{position:relative;top:"+pt(-top/2)+";left:"+pt(-left/2)+"}\n")
}

// headingBorder is the width in points of the lines around the headings of
// the rows and the columns, and of the frame of a page (frame): 8 dots of
// 600 dots per inch, as Excel 2024 prints the probe c191-hd.xlsx of round
// 32 of the review.
const headingBorder = 0.96

// frame returns the width in points of the frame that Excel prints around
// the cells of each page of a sheet that prints its gridlines or its
// headings, or 0. The frame has the width of the lines of the headings,
// and its middle is on the outer gridlines, as the sheets of
// c191-hd.xlsx print with headings, with gridlines and with both.
func (w *writer) frame() float64 {
	if !w.wb.Excel || (!w.sh.Gridlines && !w.sh.Headings) {
		return 0
	}
	return max(0.5, headingBorder*w.scale)
}

// columnHeadings writes the row of the headings of the columns of band,
// after the corner above the headings of the rows.
func (w *writer) columnHeadings(band []int) {
	if !w.spend(2 + len(band)) {
		return
	}
	b := &w.body
	b.WriteString(`<tr><td class="hd"></td>`)
	for _, c := range band {
		b.WriteString(`<td class="hd">` + colLetters(c) + "</td>")
	}
	b.WriteString("</tr>")
}

// rowHeading writes the heading of the row i, h points high, when the
// sheet prints the headings. A row lower than a line of the font holds a
// lower line, as Excel cuts the number.
func (w *writer) rowHeading(i int, h float64) {
	if w.headW <= 0 {
		return
	}
	b := &w.body
	b.WriteString(`<td class="hd"`)
	size := w.style(0).Font.Size
	if size <= 0 {
		size = DefaultStyle.Font.Size
	}
	if avail := (h - headingBorder) * w.scale; size*w.scale*1.22 > avail {
		b.WriteString(` style="line-height:` + pt(max(0.1, avail)) + `"`)
	} else {
		def := w.style(0).Font
		w.addLine(def, def)
	}
	b.WriteString(">" + strconv.Itoa(i+1) + "</td>")
}

// centerTop returns the space above the table of the rows of r, in points,
// that centers the rows down the page, or 0. Only the rows that fit on one
// page, without a manual break, are centered.
func (w *writer) centerTop(r Range) float64 {
	if !w.sh.Page.CenterV {
		return 0
	}
	h := w.height(r) + w.headH
	if t := w.sh.TitleRows; t != nil && (t.First < r.Row0 || t.Last > r.Row1) {
		h += w.height(Range{Row0: max(0, t.First), Row1: min(t.Last, MaxRows-1)})
	}
	for i := r.Row0 + 1; i <= r.Row1; i++ {
		if w.rowBreaks[i] {
			return 0
		}
	}
	// Excel centers the rows between the margins, without the inset. The
	// rows leave 2 points for the borders of the table, as rowPages does.
	_, ph := w.printable()
	top := min((ph+w.inset()-h*w.scale)/2, ph-2-h*w.scale)
	if top <= 0 {
		return 0
	}
	return top
}

// rowHeight returns the height of the row r, or of a row that the sheet
// does not hold for nil, in points without the scale of the cells. With
// RowDots, Excel prints a row of d dots at the scale s as d × s dots,
// rounded half up: the rows of 109 dots of c90-scale.xlsx of the review
// print as 55 dots at 50%, and the rows of 115 dots as 81 dots at 70%.
func (w *writer) rowHeight(r *Row) float64 {
	h := w.sh.rowHeight(r)
	s := w.scale
	if !w.sh.RowDots || !(h > 0) || !(s > 0) || s == 1 {
		return h
	}
	return math.Floor(h*printDPI/72*s+0.5+1e-6) * 72 / printDPI / s
}

// isTitle reports whether the row i is a row of the print titles.
func (w *writer) isTitle(i int) bool {
	t := w.sh.TitleRows
	return t != nil && i >= t.First && i <= t.Last
}

// printed counts the rows from row0 to row1 that the table shows: the rows
// that are not hidden, and not titles when skipTitles is set.
func (w *writer) printed(row0, row1 int, skipTitles bool) int {
	if row1 < row0 {
		return 0
	}
	n := row1 - row0 + 1
	lo := sort.SearchInts(w.hidden, row0)
	hi := sort.SearchInts(w.hidden, row1+1)
	n -= hi - lo
	if t := w.sh.TitleRows; skipTitles && t != nil {
		a, z := max(row0, t.First), min(row1, t.Last)
		if a <= z {
			n -= z - a + 1
			lo := sort.SearchInts(w.hidden, a)
			hi := sort.SearchInts(w.hidden, z+1)
			n += hi - lo
		}
	}
	return max(n, 0)
}

// mergeState is a merged cell in a table.
type mergeState struct {
	m Range
	// started is set when the table wrote the cell of the merge.
	started bool
	// cols are the indexes in the band of its columns.
	lo, hi int
	// first and last are the first and the last row of the merge among
	// the rows that the writer records, or -1.
	first, last int
}

// rows writes the rows of the range r for the columns of band.
// skipTitles leaves out the rows of the print titles.
func (w *writer) rows(r Range, band []int, skipTitles bool) error {
	sh := w.sh
	w.running = r
	// The merges that cross the range and the band.
	var merges []*mergeState
	for _, m := range sh.Merges {
		if m.Row1 < r.Row0 || m.Row0 > r.Row1 || m.Row0 > m.Row1 || m.Col0 > m.Col1 {
			continue
		}
		lo := sort.SearchInts(band, m.Col0)
		hi := sort.SearchInts(band, m.Col1+1)
		if lo >= hi {
			continue
		}
		merges = append(merges, &mergeState{m: m, lo: lo, hi: hi, first: -1, last: -1})
	}
	slices.SortFunc(merges, func(a, b *mergeState) int { return a.m.Row0 - b.m.Row0 })
	if rec := w.rec; rec != nil {
		defer rec.holdRows(merges)
	}
	var active []*mergeState
	next := 0
	cover := make([]*mergeState, len(band))
	text := make([]bool, len(band))
	// own is the index of the first column of the band that is not a
	// column of the print titles, where the text of an earlier band goes on
	own := -1
	if w.wb.Excel {
		own = w.ownFirst(band)
	}
	// The rows of the sheet from r.Row0.
	ri := sort.Search(len(sh.Rows), func(i int) bool { return sh.Rows[i].Index >= r.Row0 })
	firstRow := true
	for i := r.Row0; i <= r.Row1; i++ {
		if (i-r.Row0)%1024 == 0 {
			if err := w.ctx.Err(); err != nil {
				return fmt.Errorf("converting sheet %q: %w", sh.Name, err)
			}
		}
		var row *Row
		for ri < len(sh.Rows) && sh.Rows[ri].Index < i {
			ri++
		}
		if ri < len(sh.Rows) && sh.Rows[ri].Index == i {
			row = &sh.Rows[ri]
		}
		h := w.rowHeight(row)
		if h == 0 || (skipTitles && w.isTitle(i)) {
			continue
		}
		// The merges of the row.
		for next < len(merges) && merges[next].m.Row0 <= i {
			active = append(active, merges[next])
			next++
		}
		active = slices.DeleteFunc(active, func(m *mergeState) bool { return m.m.Row1 < i })
		clear(cover)
		for _, m := range active {
			for k := m.lo; k < m.hi; k++ {
				if cover[k] == nil {
					cover[k] = m
				}
			}
		}
		before := w.nodes
		if !w.spend(1) {
			return nil
		}
		if rec := w.rec; rec != nil {
			k := len(rec.rows)
			for _, m := range active {
				if m.first < 0 {
					m.first = k
				}
				m.last = k
			}
			rec.rows = append(rec.rows, rowSpan{
				off: w.body.Len(), h: round2(h * w.scale), brk: w.rowBreaks[i] && !firstRow,
				first: -1, last: -1, inTall: w.inTall(i),
			})
			w.top, w.bottom = 0, 0
			w.rowFonts = w.rowFonts[:0]
		}
		w.body.WriteString("<tr")
		if w.rowBreaks[i] && !firstRow {
			w.body.WriteString(` class="pb"`)
		}
		if h != w.rowHeight(nil) {
			w.body.WriteString(` style="height:` + pt(h*w.scale) + `"`)
		}
		w.body.WriteString(">")
		firstRow = false
		w.rowHeading(i, h)
		for k, c := range band {
			text[k] = cover[k] != nil
			if cell := row.cell(c); cell != nil && cell.holds() {
				text[k] = true
			}
		}
		var cr *carried
		if own >= 0 && cover[own] == nil {
			if cell, src := w.carry(row, r.Col0, band[own]); cell != nil {
				cr = &carried{cell: cell, src: src, k: own}
				text[own] = true
			}
		}
		ok := w.cells(i, row, band, cover, text, skipTitles, cr)
		if ok && !w.wrote && cr == nil && w.headW == 0 {
			// a blank row gives back what it spent, and counts as a blank
			// row
			w.nodes = before
			ok = w.spendBlank()
		}
		w.body.WriteString("</tr>")
		if rec := w.rec; rec != nil {
			last := &rec.rows[len(rec.rows)-1]
			last.top, last.bottom = w.top, w.bottom
			last.lines = w.lineSet()
			last.wraps, w.rowWraps = w.rowWraps, nil
		}
		if !ok {
			return nil
		}
	}
	return nil
}

// cellStyle returns the style of the cell of the column c in row: its own
// style, or else the style of the row or of the column.
func (w *writer) cellStyle(row *Row, cell *Cell, c int) int {
	if cell != nil {
		return cell.Style
	}
	if row != nil && row.Style != 0 {
		return row.Style
	}
	if col := w.sh.col(c); col != nil {
		return col.Style
	}
	return 0
}

// carried is the text of a cell of an earlier band that goes on in the
// column of the index k of a band: the cell and its column.
type carried struct {
	cell   *Cell
	src, k int
}

// cells writes the cells of the row i, with the text cr of an earlier
// band, or nil. It returns false when the sheet stops at its limit.
func (w *writer) cells(i int, row *Row, band []int, cover []*mergeState, text []bool, skipTitles bool, cr *carried) bool {
	b := &w.body
	// empty counts the empty cells that the row has not written yet, and
	// wrote is set when the row wrote a cell.
	empty := 0
	wrote := false
	defer func() { w.wrote = wrote }()
	flush := func() bool {
		if empty == 0 {
			return true
		}
		if !w.spend(1) {
			return false
		}
		if empty == 1 {
			b.WriteString("<td></td>")
		} else {
			b.WriteString(`<td colspan="` + strconv.Itoa(empty) + `"></td>`)
		}
		w.borders(0)
		empty = 0
		return true
	}
	for k := 0; k < len(band); k++ {
		c := band[k]
		m := cover[k]
		if cr != nil && k == cr.k && m == nil && w.plain(i, row, band, k) {
			if !flush() || !w.spend(1) {
				return false
			}
			wrote = true
			k += w.writeCarry(cr.cell, cr.src, band, k, row) - 1
			continue
		}
		srcRow, srcCol := i, c
		colspan, rowspan := 1, 1
		if m != nil {
			if m.started || k != m.lo {
				// the empty cells before a merged cell of an earlier row
				// end at it: one cell across it would take the columns
				// after it, and move the cells of the row to the left, as
				// the rows under the title of poi/xls/landscape-a4-drawing.xls
				// moved
				if !flush() {
					return false
				}
				continue
			}
			m.started = true
			colspan = m.hi - m.lo
			rowspan = w.printed(i, min(m.m.Row1, MaxRows-1), skipTitles)
			srcRow, srcCol = m.m.Row0, m.m.Col0
		}
		var cell *Cell
		srcRowp := row
		if srcRow != i {
			srcRowp = w.sh.row(srcRow)
		}
		cell = srcRowp.cell(srcCol)
		style := w.cellStyle(srcRowp, cell, srcCol)
		if m != nil && w.wb.Excel && (m.hi-m.lo > 1 || m.m.Row1 > m.m.Row0) {
			rc, br := band[m.hi-1], min(m.m.Row1, MaxRows-1)
			bottom := w.sh.row(br)
			style = w.mergeStyle(style, w.cellStyle(srcRowp, srcRowp.cell(rc), rc), w.cellStyle(bottom, bottom.cell(srcCol), srcCol))
		}
		res := w.cond[[2]int{srcRow, srcCol}]
		if res != nil {
			style = w.derive(style, res)
		}
		if last := i; w.below >= 0 {
			if m != nil {
				last = min(m.m.Row1, MaxRows-1)
			}
			if last == w.sh.TitleRows.Last {
				style = w.titleStyle(style, srcCol)
			}
		}
		imgs := w.imagesAt(i, k, band, m)
		hasText := cell != nil && (cell.Text != "" || len(cell.Runs) > 0)
		before, after, split := w.splitMerge(cell, w.style(style), m, band)
		// a cell with a picture does not cut its text
		split = split && len(imgs) == 0
		if m != nil && w.firstCol(m.m) != c && !split {
			// the text of a merge that spans bands shows in its first band
			hasText = false
		}
		if m == nil && !hasText && len(imgs) == 0 && !w.sh.Gridlines && !w.style(style).visible() {
			empty++
			continue
		}
		if !flush() {
			return false
		}
		// a cell counts once, with its text
		if !w.spend(1) {
			return false
		}
		wrote = true
		if style != 0 {
			w.used[style] = true
		}
		w.borders(style)
		st := w.style(style)
		var class []string
		if style != 0 {
			class = append(class, "s"+strconv.Itoa(style))
		}
		if hasText && st.HAlign == "" {
			switch {
			case cell.Kind == KindNumber && !cell.AsText && w.wb.Excel && st.Rotation == -90:
				// Excel puts a number of the alignment General that goes
				// down, at -90 degrees, at the left of its cell, as a
				// text, as the sheet "rot" of the probe c135-rot.xlsx of
				// round 24 of the review prints
			case cell.Kind == KindNumber && !cell.AsText:
				class = append(class, "n")
			case cell.Kind == KindBool, cell.Kind == KindError:
				class = append(class, "x")
			case w.align(cell, st) == "right":
				class = append(class, "n")
			}
		}
		spill := w.spill(cell, st, m, k, text)
		// Excel cuts a text at the right edge of a band that another band
		// follows: the cell takes the empty cells up to the edge, and cuts
		// its text
		cut := w.wb.Excel && w.moreBands && hasText && m == nil && spill == "right" && len(imgs) == 0 && !marksOf(res) && w.cutAtBand(i, row, cell, st, band, k)
		if cut {
			colspan = len(band) - k
		}
		// a text stops at the next cell that holds a value: the cell takes
		// the empty cells up to it, and cuts its text. A cell with a fill
		// or a border keeps its width, so that the fill does not spread,
		// as poi/xlsx/50299.xlsx shows
		stop := 0
		if !cut && hasText && m == nil && spill == "right" && len(imgs) == 0 && !marksOf(res) && !w.sh.Gridlines && !st.visible() {
			stop = w.stopAt(i, row, cell, st, band, k, text)
		}
		if stop > 1 {
			colspan = stop
		}
		clipped := cut || stop > 1 || m != nil || st.Wrap || (hasText && cell.Kind != KindText) ||
			(k+1 < len(band) && text[k+1] && spill != "left") ||
			(hasText && w.flow(cell, st) != "" && w.flow(cell, st) != "left" && w.flow(cell, st) != "general" && spill == "") ||
			// Excel cuts a text at the right edge of a band that another
			// band follows
			(w.wb.Excel && w.moreBands && hasText && k+colspan == len(band) && w.spillsRight(cell, st) && w.mayOverflow(cell, st, band[k:k+colspan]))
		marks := res != nil && hasText && (res.bar != nil || res.icon != nil)
		if len(imgs) > 0 || marks {
			class = append(class, "a")
		}
		if clipped && len(imgs) == 0 {
			class = append(class, "c")
		}
		b.WriteString("<td")
		if len(class) > 0 {
			b.WriteString(` class="` + strings.Join(class, " ") + `"`)
		}
		if colspan > 1 {
			b.WriteString(` colspan="` + strconv.Itoa(colspan) + `"`)
		}
		if rowspan > 1 {
			b.WriteString(` rowspan="` + strconv.Itoa(rowspan) + `"`)
		}
		var inline []string
		// normal is set while the lines of the text of the cell have the
		// normal height of their fonts
		normal := hasText && rowspan == 1 && !marks && st.Rotation == 0
		// shrunk is the size of a font that shrinks, and lineH the height
		// that the cell sets for its line of text, at the scale of the
		// cells, or 0
		shrunk, lineH := 0.0, 0.0
		// h is the height of the cell. The rows of a merged cell keep
		// their heights in the layout, so a line can take the height of
		// them all
		h := w.rowHeight(srcRowp)
		if rowspan > 1 {
			h = w.spanHeight(i, m.m.Row1, skipTitles)
		}
		if hasText && cell.Color.A != 0 {
			inline = append(inline, "color:"+hex(cell.Color))
		}
		if _, ok := fillAt(cell, st, wraps(st)); hasText && ok && !marks {
			// the fill of the format takes the width of the cell, and the
			// text after it is at the right, whatever the alignment
			inline = append(inline, "text-align:right")
		}
		if hasText && st.Shrink && !st.Wrap {
			if f := w.shrink(cell, st, band[k:k+colspan], h); f > 0 {
				inline = append(inline, "font-size:"+pt(f))
				normal, shrunk = false, f
				if w.wb.Excel {
					// the padding of Excel is of the font it prints
					small := *st
					small.Font.Size = f / w.scale
					inline = append(inline, "padding-left:"+pt(w.sidePadding(&small, 3)), "padding-right:"+pt(w.sidePadding(&small, 1)))
				}
			}
		}
		wrap := wraps(st)
		// geo is st with the borders that the layout draws at the top
		// and at the bottom of the cell, and last the row at its bottom
		last := i
		if rowspan > 1 {
			last = min(m.m.Row1, MaxRows-1)
		}
		geo := st
		if w.wb.Excel {
			geo = w.edges(st, srcRow, last, band[k:k+colspan])
		}
		// box is the block of the lines of a text that wraps in rows
		// that keep their heights, or the zero box
		var box wrapBox
		if hasText && w.sh.FixedRows {
			if wrap && st.Rotation == 0 {
				box = w.wrapBox(cell, geo, h)
				lineH = box.line
				// the block starts at the top of the cell (wrapped)
				inline = append(inline, "vertical-align:top")
			}
			if lh := w.lineHeight(cell, geo, h, wrap); lh > 0 {
				inline = append(inline, "line-height:"+pt(lh))
				normal, lineH = false, lh
			}
		}
		if normal && !wrap {
			w.cellLines(cell, st)
		}
		if normal && wrap && box.n == 0 && lineH == 0 && shrunk == 0 && len(imgs) == 0 {
			w.cellWrap(cell, st, band[k:k+colspan])
		}
		// fill is the block that paints the fill of a positioned cell
		// (fillBlock), or ""
		fill := ""
		if (len(imgs) > 0 || marks) && st.Fill.A != 0 {
			fill = w.fillBlock(st, geo, h)
			inline = append(inline, "background-color:transparent")
		}
		if len(inline) > 0 {
			b.WriteString(` style="` + strings.Join(inline, ";") + `"`)
		}
		b.WriteString(">")
		b.WriteString(fill)
		over := false
		if marks {
			markHeight := w.rowHeight(srcRowp)
			if rowspan > 1 {
				markHeight = w.spanHeight(i, m.m.Row1, skipTitles)
			}
			if w.marks(res, markHeight, band[k:k+colspan]) {
				hasText = false
			} else {
				// the text goes over the bar, and after the icon
				b.WriteString(`<span class="t"`)
				if res.icon != nil {
					b.WriteString(` style="padding-left:` + pt(iconRoom(markHeight)*w.scale) + `"`)
				}
				b.WriteString(">")
				over = true
			}
		}
		shift := 0.0
		if hasText && !marks {
			bottom := w.sh.row(last)
			thick := bottom != nil && bottom.ThickBottom
			shift = round2(w.textShift(cell, geo, h, shrunk, lineH, thick))
		}
		// low is set for a text whose font is larger than its row, in a
		// cell that does not cut its text: a block of the height of the
		// row cuts the text at the top and at the bottom, as Excel 2024
		// cuts it, and lets it go past the cell on the side. A line that
		// only fills its row keeps its place: the letters of Arial of 10
		// points fit in a row of 12.75 points.
		low := hasText && !marks && box.n == 0 && lineH > 0 && (!clipped || len(imgs) > 0)
		if low {
			size, avail := w.room(cell, geo, h)
			low = lineH >= avail-0.01 && size*w.scale > avail
		}
		if low {
			b.WriteString(`<span class="lc" style="height:` + pt(lineH) + `">`)
		}
		hashes := ""
		if hasText {
			hashes = w.overflow(cell, st, band[k:k+colspan])
		}
		if at, ok := fillAt(cell, st, wrap); hasText && ok && at > 0 && hashes == "" && !low && !marks && box.n == 0 {
			// the text before the fill of the format floats at the left
			// of the cell, outside the span that moves the text, and the
			// rest stays at the right
			left, right := splitAt(cell, at)
			b.WriteString(`<span class="fl"`)
			if shift != 0 {
				b.WriteString(` style="top:` + pt(shift) + `"`)
			}
			b.WriteString(">")
			w.content(&left, st, wrap)
			b.WriteString("</span>")
			cell = &right
		}
		if shift != 0 && box.n == 0 {
			b.WriteString(`<span class="t" style="top:` + pt(shift) + `">`)
		}
		if hasText {
			switch {
			case hashes != "":
				b.WriteString(hashes)
			case split && !marks:
				w.splitText(cell, st, before, after, wrap)
			case w.anchored(cell, st, m) && w.mayOverflow(cell, st, band[k:k+colspan]):
				// an inline block of no width takes the place of the end
				// or the middle of the text, and its text moves back by
				// the whole or the half of its width, so that it goes
				// past the cell on the left or on both sides, or is cut
				// on both sides as Excel cuts it
				side := "l"
				if w.align(cell, st) != "right" {
					side = "b"
				}
				b.WriteString(`<span class="s` + side + `"><span>`)
				w.content(cell, st, wrap)
				b.WriteString("</span></span>")
			case box.n > 0:
				w.wrapped(cell, st, box, shift)
			default:
				w.content(cell, st, wrap)
			}
		}
		if shift != 0 && box.n == 0 {
			b.WriteString("</span>")
		}
		if low {
			b.WriteString("</span>")
		}
		if over {
			b.WriteString("</span>")
		}
		for _, img := range imgs {
			w.image(img)
		}
		b.WriteString("</td>")
		k += colspan - 1
	}
	if empty > 0 && wrote && !w.style(0).visible() {
		// The empty cells at the end of a row draw nothing, so the row
		// leaves them out, which saves their styles and their boxes. They
		// still count, so that the sheet stops at the same cell.
		return w.spend(1)
	}
	return flush()
}

// spill returns the side to which the text of the cell of the column
// band[k] goes past the cell, into the empty cells next to it, as Excel
// shows it: "right" for text that is aligned left, "left" for text that is
// aligned right, "both" for centered text, or "" for none. The sides are
// those of flow: "right" is the side of the next columns. text says which
// cells of the band hold text or a merged cell. Text that is aligned right
// or centered stays in the band.
func (w *writer) spill(cell *Cell, st *Style, m *mergeState, k int, text []bool) string {
	if cell == nil || m != nil || cell.Kind != KindText || (cell.Text == "" && len(cell.Runs) == 0) ||
		wraps(st) || st.Shrink || st.Rotation != 0 {
		return ""
	}
	prev := k > 0 && !text[k-1]
	next := k+1 < len(text) && !text[k+1]
	switch w.flow(cell, st) {
	case "", "left", "general":
		if next {
			return "right"
		}
	case "right":
		if prev {
			return "left"
		}
	case "center", "centerContinuous":
		if prev && next {
			return "both"
		}
	}
	return ""
}

// derive returns the index of the style that the conditional formats of
// res make of the style of the index style.
func (w *writer) derive(style int, res *condResult) int {
	if len(res.diffs) == 0 && res.fill.A == 0 {
		return style
	}
	var key strings.Builder
	for _, d := range res.diffs {
		fmt.Fprintf(&key, "%p,", d)
	}
	k := derivedKey{style: style, diffs: key.String(), fill: res.fill}
	if i, ok := w.derived[k]; ok {
		return i
	}
	if len(w.extra) >= maxDerived {
		return style
	}
	if w.derived == nil {
		w.derived = map[derivedKey]int{}
	}
	w.extra = append(w.extra, applyDiffs(*w.style(style), res.diffs, res.fill, w.sh.RightToLeft))
	i := max(1, len(w.wb.Styles)) + len(w.extra) - 1
	w.derived[k] = i
	return i
}

// splitMerge reports whether the text of a merged cell of Excel that spans
// bands shows in each band, as Excel prints the title of the sheet Home of
// poi/xlsx/conditional-formatting-samples.xlsx: the text takes its place
// in the whole merge, and each page shows the part of it over its columns.
// before and after are the widths of the columns of the merge before and
// after the band, in points. A text that wraps, shrinks or turns shows in
// the first band only.
func (w *writer) splitMerge(cell *Cell, st *Style, m *mergeState, band []int) (before, after float64, split bool) {
	if !w.wb.Excel || m == nil || m.lo >= m.hi || cell == nil || cell.Kind != KindText ||
		(cell.Text == "" && len(cell.Runs) == 0) || wraps(st) || st.Shrink || st.Rotation != 0 {
		return 0, 0, false
	}
	for c := m.m.Col0; c < band[m.lo] && c < MaxCols; c++ {
		before += w.colWidth(c)
	}
	for c := band[m.hi-1] + 1; c <= m.m.Col1 && c < MaxCols; c++ {
		after += w.colWidth(c)
	}
	return before, after, before+after > 0
}

// splitText writes the text of a merged cell that spans bands
// (splitMerge). An inline block of no width takes the place of the start,
// the middle or the end of the text, as for anchored, and the margin of
// the text in it moves the text by the columns of the merge before and
// after the band. The cell cuts the text. The block keeps the line
// narrower than the cell, so the cell aligns the block, not the text.
func (w *writer) splitText(cell *Cell, st *Style, before, after float64, wrap bool) {
	b := &w.body
	side, shift := "r", -before
	switch w.align(cell, st) {
	case "right":
		side, shift = "l", after
	case "center", "centerContinuous":
		side, shift = "b", (after-before)/2
	}
	b.WriteString(`<span class="s` + side + `"><span style="margin-left:` + pt(round2(shift*w.scale)) + `">`)
	w.content(cell, st, wrap)
	b.WriteString("</span></span>")
}

// mergeStyle returns the style of a merged cell of Excel of the style
// style: Excel draws the right border of its cell at the right, of the
// style right, and the bottom border of its cell at the bottom, of the
// style bottom, as poi/xlsx/structured-refs-lots-with-lookups.xlsx shows.
// In a sheet from right to left, the last column and its right border are
// at the left.
// A merged cell keeps a border of its own where those cells have none.
func (w *writer) mergeStyle(style, right, bottom int) int {
	st := w.style(style)
	// the side of the last column: the right, or the left in a sheet from
	// right to left, whose styles hold the right border at the left
	side := 1
	if w.sh.RightToLeft {
		side = 3
	}
	r, b := w.style(right).Borders[side], w.style(bottom).Borders[2]
	if r.Width <= 0 {
		r = st.Borders[side]
	}
	if b.Width <= 0 {
		b = st.Borders[2]
	}
	if r == st.Borders[side] && b == st.Borders[2] {
		return style
	}
	k := derivedKey{style: style, edges: [2]int{right + 1, bottom + 1}}
	if i, ok := w.derived[k]; ok {
		return i
	}
	if len(w.extra) >= maxDerived {
		return style
	}
	if w.derived == nil {
		w.derived = map[derivedKey]int{}
	}
	merged := *st
	merged.Borders[side], merged.Borders[2] = r, b
	w.extra = append(w.extra, merged)
	i := max(1, len(w.wb.Styles)) + len(w.extra) - 1
	w.derived[k] = i
	return i
}

// iconSize returns the size of the icon of a conditional format in a row
// of the height h, and iconRoom the room that the text leaves for it.
func iconSize(h float64) float64 { return max(1, min(h-2, 12)) }

func iconRoom(h float64) float64 { return iconSize(h) + 1.5 }

// titleStyle returns the style of a cell of the last row of the print
// titles in the column c, in the head of a table: Excel prints at the
// bottom of the titles on each page the line that they share with the row
// below them in the sheet, the wider of the bottom border of the cell and
// the top border of the cell below (w.below). Then it prints the top
// border of the first row of the page over that line. The probes
// c191-pt.xlsx and c191-pt2.xlsx of round 32 of the review print so in
// Excel 2024. LibreOffice prints only the bottom border of the titles.
func (w *writer) titleStyle(style, c int) int {
	st := w.style(style)
	row := w.sh.row(w.below)
	top := w.style(w.cellStyle(row, row.cell(c), c)).Borders[0]
	own := st.Borders[2]
	if top.Width <= 0 || (own.Width > 0 && w.borderWidth(top, 1) <= w.borderWidth(own, 1)) {
		return style
	}
	k := derivedKey{style: style, bottom: top}
	if i, ok := w.derived[k]; ok {
		return i
	}
	if len(w.extra) >= maxDerived {
		return style
	}
	if w.derived == nil {
		w.derived = map[derivedKey]int{}
	}
	joined := *st
	joined.Borders[2] = top
	w.extra = append(w.extra, joined)
	i := max(1, len(w.wb.Styles)) + len(w.extra) - 1
	w.derived[k] = i
	return i
}

// nextShown returns the first row from i on that shows, among the next 64
// rows, or -1.
func (w *writer) nextShown(i int) int {
	for n := 0; n < 64 && i < MaxRows; n, i = n+1, i+1 {
		if w.rowHeight(w.sh.row(i)) > 0 {
			return i
		}
	}
	return -1
}

// maxDerived is the number of the styles that the conditional formats of
// a sheet make.
const maxDerived = 4096

// marks writes the data bar and the icon of the conditional formats of a
// cell of the height h in the columns cols, such as a merged cell. It
// reports whether they hide the text of the cell.
func (w *writer) marks(res *condResult, h float64, cols []int) bool {
	s := w.scale
	width := 0.0
	for _, c := range cols {
		width += w.colWidth(c)
	}
	b := &w.body
	hide := false
	left := 1.5
	if ic := res.icon; ic != nil && w.spend(1) {
		size := iconSize(h)
		path := iconPath(ic.set.Name, ic.index, ic.count)
		if w.files == nil {
			w.files = map[string][]byte{}
		}
		if _, ok := w.files[path]; !ok {
			w.files[path] = iconSVG(ic.set.Name, ic.index, ic.count)
		}
		b.WriteString(`<img class="ic" src="` + html.EscapeString(path) + `" alt="" style="left:` + pt(left*s) +
			";top:" + pt((h-size-1)*s) + ";width:" + pt(size*s) + ";height:" + pt(size*s) + `">`)
		hide = ic.hide
	}
	if bar := res.bar; bar != nil && w.spend(1) {
		// Excel draws a bar from a tenth of the cell to nine tenths
		length := (width - 3) * (0.1 + 0.8*min(max(bar.frac, 0), 1))
		fill := "background-color:" + hex(bar.bar.Color)
		if bar.bar.Gradient {
			// the gradient does not repeat: a box of a part of a pixel
			// would show the start of a second gradient at its end
			fill = "background-image:linear-gradient(to right," + hex(bar.bar.Color) + ",#ffffff);background-repeat:no-repeat"
		}
		b.WriteString(`<div class="db" style="left:` + pt(1.5*s) + ";top:" + pt(1.5*s) + ";width:" + pt(max(0, length)*s) +
			";height:" + pt(max(0, h-3)*s) + ";" + fill + `"></div>`)
		hide = hide || bar.bar.HideValue
	}
	return hide
}

// anchored reports whether the text of a cell is aligned right or
// centered on one line on the page (align), and so holds its place at its
// end or at its middle when it is wider than its cell.
func (w *writer) anchored(cell *Cell, st *Style, m *mergeState) bool {
	if cell == nil || m != nil || cell.Kind != KindText || wraps(st) || st.Shrink || st.Rotation != 0 {
		return false
	}
	a := w.align(cell, st)
	return a == "right" || a == "center" || a == "centerContinuous"
}

// align returns the alignment of the text of a cell of the style st on the
// page: the alignment of the style. In a sheet of Excel, a text of the
// alignment General goes to the right when it starts with a letter of a
// script from right to left, such as Hebrew (leadsRTL), in both
// directions of the sheet. In a sheet of another program, it goes to the
// right when its first letter with a direction is of such a script (rtlText),
// in both directions of the sheet: LibreOffice prints the Arabic names of
// datasets/csv/country-codes.csv at the right of their cells in a sheet
// from left to right. A text of the alignment
// General that goes up goes to the right in every sheet of Excel. align
// returns "" or "general" for a number of the alignment General: the class
// n of the cell puts it at the right in every sheet, as the numbers of
// libreoffice/xls/forum-mso-en4-368528.xls print.
func (w *writer) align(cell *Cell, st *Style) string {
	if cell == nil || cell.Kind != KindText || (st.HAlign != "" && st.HAlign != "general") {
		return st.HAlign
	}
	// Excel puts a text of the alignment General that goes up, at 90
	// degrees, at the right of its cell, as the headings of the columns
	// A to F of poi/xlsx/47737.xlsx print
	if w.wb.Excel && st.Rotation == 90 {
		return "right"
	}
	// and a text that goes down, at -1 to -89 degrees, as the probe
	// c126-rot.xlsx of round 23 of the review prints
	if w.wb.Excel && st.Rotation < 0 && st.Rotation > -90 {
		return "right"
	}
	if w.wb.Excel {
		if leadsRTL(cell) {
			return "right"
		}
	} else if rtlText(cell) {
		return "right"
	}
	return st.HAlign
}

// leadsRTL reports whether the first letter of the text of a cell is a
// letter of a script from right to left, and no sign from U+0021 to U+002F
// ("!" to "/") or LEFT-TO-RIGHT MARK comes before it. Excel skips the other
// characters before the first letter: the digits, the spaces and the other
// signs, such as "@", "?", "[", "§" and "€". Excel puts a text of the
// alignment General that starts so at the right of its cell, and any other
// text at the left, in a sheet from left to right and in a sheet from
// right to left, whatever its reading order: the probe c126-rtl.xlsx of
// round 23 of the review prints "שלום abc" and "123 שלום" at the right,
// and "abc שלום", "(שלום)" and "- مرحبا" at the left. The sheets "ltr" and
// "rtl" of the probe c142-at.xlsx of round 25 print "@שלום", "@@שלום",
// "1@שלום", "?שלום", ":שלום", "`שלום", "{שלום", "~שלום", "§שלום" and the
// text after a no-break space at the right, and "@(שלום", "@-שלום",
// "!שלום", "'שלום", "-שלום", "/שלום", "1.5 שלום", "@abc" and the text
// after a LEFT-TO-RIGHT MARK at the left.
func leadsRTL(cell *Cell) bool {
	text := cell.Text
	if len(cell.Runs) > 0 {
		var b strings.Builder
		for _, r := range cell.Runs {
			b.WriteString(r.Text)
		}
		text = b.String()
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r):
			return rtlLetter(r)
		case r >= '!' && r <= '/', r == '\u200e':
			return false
		}
	}
	return false
}

// rtlLetter reports whether r is a letter of a script from right to left.
func rtlLetter(r rune) bool {
	return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko)
}

// flow returns the alignment of the text of a cell of the style st along
// the columns, where "left" is the side of the column A: the alignment on
// the page (align), mirrored in a sheet from right to left. The text goes
// past its cell to the side of its flow (spill).
func (w *writer) flow(cell *Cell, st *Style) string {
	a := w.align(cell, st)
	if !w.sh.RightToLeft {
		return a
	}
	switch a {
	case "right":
		return "left"
	case "", "general", "left":
		return "right"
	}
	return a
}

// rtlText reports whether the first letter of the text of a cell that has
// a direction is of a script from right to left.
func rtlText(cell *Cell) bool {
	if len(cell.Runs) == 0 {
		rtl, _ := firstStrong(cell.Text)
		return rtl
	}
	for _, r := range cell.Runs {
		if rtl, ok := firstStrong(r.Text); ok {
			return rtl
		}
	}
	return false
}

// firstStrong reports whether the first letter of s is of a script from
// right to left, and whether s has a letter.
func firstStrong(s string) (rtl, ok bool) {
	for _, r := range s {
		switch {
		case rtlLetter(r):
			return true, true
		case unicode.IsLetter(r):
			return false, true
		}
	}
	return false, false
}

// mayOverflow reports whether the text of a cell can be wider than its
// columns. It measures the text in Calibri, with a margin for the fonts
// that are wider.
func (w *writer) mayOverflow(cell *Cell, st *Style, cols []int) bool {
	size := st.Font.Size
	if size <= 0 {
		size = w.style(0).Font.Size
	}
	if size <= 0 {
		size = 11
	}
	text := cell.Text
	if len(cell.Runs) > 0 {
		var b strings.Builder
		for _, r := range cell.Runs {
			b.WriteString(r.Text)
		}
		text = b.String()
	}
	width := -2 * w.padding(st, 1)
	for _, c := range cols {
		width += w.colWidth(c)
	}
	return TextWidth(text, size)*1.25 > width
}

// lineHeight returns the height of the line of the text of a cell in rows
// of the height h, or 0 for the height of its font. Excel keeps the height
// of a row and lets the text cross its edges (Sheet.FixedRows). The layout
// makes a row taller for a line of text, so a line of text that is higher
// than its row gets the height of the row, less its borders. The lines of a
// text that wraps, and a rotated text, keep their heights.
func (w *writer) lineHeight(cell *Cell, st *Style, h float64, wrap bool) float64 {
	if wrap || st.Rotation != 0 || h <= 0 {
		return 0
	}
	size, avail := w.room(cell, st, h)
	s := w.scale
	// the normal height of a line is from 1.15 to 1.22 times the size of
	// the font, such as with Arial and Calibri, and up to 1.5 times with
	// the fonts of East Asia
	normal := 1.22
	if eastAsian(cell) {
		normal = 1.5
	}
	if size*s*normal <= avail {
		return 0
	}
	return max(0.1, min(avail, size*s*1.15))
}

// room returns the largest size of the font of the text of a cell, and the
// height within the borders of rows of the height h, at the scale of the
// cells, in points.
func (w *writer) room(cell *Cell, st *Style, h float64) (size, avail float64) {
	size = st.Font.Size
	for _, r := range cell.Runs {
		if r.Font != nil {
			size = max(size, r.Font.Size)
		}
	}
	if size <= 0 {
		size = w.style(0).Font.Size
	}
	if size <= 0 {
		size = 11
	}
	s := w.scale
	borders := 0.0
	for _, k := range []int{0, 2} {
		if bd := st.Borders[k]; bd.Width > 0 {
			borders += w.borderWidth(bd, s) / 2
		} else if w.sh.Gridlines {
			borders += max(0.5, 0.5*s) / 2
		}
	}
	return size, h*s - borders
}

// wrapBox is the block of the lines of a text that wraps in rows that keep
// their heights: n lines of the height line, at the scale of the cells, in
// a cell whose height within its borders is avail.
type wrapBox struct {
	n           int
	line, avail float64
}

// wrapBox returns the block of the lines of the text of a cell that wraps,
// in rows of the printed height h. Excel puts the lines of a text that
// wraps one line apart, as high as it prints them (Sheet.Lines). Without
// Lines, a line is 1.22 times the size of the font, at the scale of the
// rows (Sheet.RowScale). Excel takes the first lines of the text that
// start inside the rows, and puts them at the top, in the middle or at the
// bottom of the cell, as one block. It cuts the block at the edges of the
// cell. Excel counts the lines in the pixels of the screen, and the borders
// of the rows do not count: it prints 2 lines of Calibri of 11 points, of
// 20 pixels, in the middle and at the bottom of rows of 40 pixels, and 3
// lines in rows of 44 and 53 pixels. It prints 3 lines of Arial of 10
// points, of 17 pixels, in rows of 35 pixels, as c95-wrap-cal11.xlsx and
// c95-wrap-arial10.xlsx of the review show.
func (w *writer) wrapBox(cell *Cell, st *Style, h float64) wrapBox {
	size, avail := w.room(cell, st, h)
	line := w.line(cell, st)
	if !(line > 0) {
		scale := w.sh.RowScale
		if !(scale > 0) {
			scale = calibriRowScale
		}
		line = size * 1.22 * scale
		if eastAsian(cell) {
			line = size * 1.5 * scale
		}
	}
	// a guess of the line misses by a tenth of it
	n := int(math.Ceil(h/line - 0.1))
	if e := w.sh.Lines; e != nil {
		// the pixels of the screen, which Excel counts
		if px := e.printed(1); px > 0 {
			n = int(math.Ceil(math.Round(h/px) / max(1, math.Round(line/px))))
		}
	}
	return wrapBox{n: min(max(1, n), maxWrapLines), line: line * w.scale, avail: max(0.1, avail)}
}

// maxWrapLines bounds the lines of a block of wrapped text.
const maxWrapLines = 4096

// wrapped writes the text of a cell that wraps in the block box. The block
// keeps the height of the cell within its own borders, from the top of the
// cell, and cuts what goes past it. Its negative margin keeps it out of the
// height of the row: the layout draws the thicker border of the next cell,
// and the rows of the header of the sheet "Pilot Loans" of
// poi/xls/42464-exp-ptg-ok.xls grew under a block that it counted. The
// cell cuts the block at its own edges. In the block, the lines go at the
// top, in the middle or at the bottom, and the block of the lines cuts the
// lines after the first box.n. shift moves the lines down to the baselines
// of Excel (textShift).
func (w *writer) wrapped(cell *Cell, st *Style, box wrapBox, shift float64) {
	b := &w.body
	b.WriteString(`<div class="wc" style="height:` + pt(box.avail) + ";margin-bottom:" + pt(-box.avail) + `">`)
	style := "max-height:" + pt(float64(box.n)*box.line) + ";line-height:" + pt(box.line)
	class, side := "wb", "bottom:"+pt(-shift)
	switch st.VAlign {
	case "top", "justify", "distributed":
		class, side = "wt", "top:"+pt(shift)
	case "center":
		class, side = "wm", "margin-top:"+pt(shift)
	}
	if shift != 0 {
		style += ";" + side
	}
	b.WriteString(`<div class="` + class + `" style="` + style + `">`)
	w.content(cell, st, true)
	b.WriteString("</div></div>")
}

// edges returns st, or a copy of st with the borders that the layout draws
// at the top and at the bottom of a cell from the row top to the row
// bottom in the columns cols: where the cell above or below it has a wider
// border on that side, the collapsed border of the layout takes it, and
// the cell keeps less room inside. The rows above and below are those of
// the rows that the writer writes, and conditional formats do not count.
func (w *writer) edges(st *Style, top, bottom int, cols []int) *Style {
	s := w.scale
	width := func(bd Border) float64 {
		if bd.Width > 0 {
			return w.borderWidth(bd, s)
		}
		if w.sh.Gridlines {
			return max(0.5, 0.5*s)
		}
		return 0
	}
	// next returns the first row from i on, by step, that shows, or -1
	next := func(i, step int) int {
		for n := 0; n < 64 && i >= w.running.Row0 && i <= w.running.Row1; n, i = n+1, i+step {
			if w.rowHeight(w.sh.row(i)) > 0 {
				return i
			}
		}
		return -1
	}
	var out *Style
	for side, j := range [2]int{next(top-1, -1), next(bottom+1, 1)} {
		if j < 0 {
			continue
		}
		k, other := 2*side, 2-2*side
		row := w.sh.row(j)
		for _, c := range cols {
			nb := w.style(w.cellStyle(row, row.cell(c), c)).Borders[other]
			cur := st.Borders[k]
			if out != nil {
				cur = out.Borders[k]
			}
			if width(nb) > width(cur)+0.001 {
				if out == nil {
					copied := *st
					out = &copied
				}
				out.Borders[k] = nb
			}
		}
	}
	if out == nil {
		return st
	}
	return out
}

// line returns the height that Excel prints for a line of the text of a
// cell that wraps, in points: the line of the largest font of its runs
// (Sheet.Lines). It returns 0 for a sheet without Lines.
func (w *writer) line(cell *Cell, st *Style) float64 {
	if w.sh.Lines == nil {
		return 0
	}
	f := st.Font
	for _, r := range cell.Runs {
		if r.Font != nil && r.Font.Size > f.Size {
			f.Family, f.Size = r.Font.Family, r.Font.Size
			if f.Family == "" {
				f.Family = st.Font.Family
			}
		}
	}
	return w.sh.Lines.Line(f)
}

// calibriRowScale is the scale of the rows of a workbook whose default font
// is Calibri of 11 points: 121 dots for 20 pixels (ExcelRows).
const calibriRowScale = 0.968

// eastAsian reports whether the text of a cell holds a character of the
// scripts of East Asia, whose fonts have higher lines.
func eastAsian(cell *Cell) bool {
	has := func(s string) bool {
		for _, r := range s {
			if r >= 0x2E80 && r <= 0xFFEF {
				return true
			}
		}
		return false
	}
	if has(cell.Text) {
		return true
	}
	for _, r := range cell.Runs {
		if has(r.Text) {
			return true
		}
	}
	return false
}

// spanHeight returns the height of the rows from row0 to row1 that the
// table shows, or 0 for a span of more than 4096 rows.
func (w *writer) spanHeight(row0, row1 int, skipTitles bool) float64 {
	if row1-row0 > 4096 {
		return 0
	}
	h := 0.0
	for i := row0; i <= row1; i++ {
		if skipTitles && w.isTitle(i) {
			continue
		}
		h += w.rowHeight(w.sh.row(i))
	}
	return h
}

// firstCol returns the first column of the merge m that is not hidden.
func (w *writer) firstCol(m Range) int {
	for c := m.Col0; c <= m.Col1 && c < MaxCols; c++ {
		if w.colWidth(c) > 0 {
			return c
		}
	}
	return m.Col0
}

// placed is an image in a cell, with its offset from the top left corner
// of the cell. A slice of an image shows only the part of the image in the
// box of clipW by clipH points at the corner of the cell.
type placed struct {
	img          Image
	dx, dy       float64
	slice        bool
	clipW, clipH float64
}

// maxSliceRows is the number of rows of an image that each show the slice
// of the image in their row. A taller image shows in its first cell only.
const maxSliceRows = 1024

// imagesAt returns the images that the cell of the row i and the column
// band[k] holds. A merged cell m holds the images of its cells.
//
// An image that covers more than one row, or more than one band of
// columns, shows as slices, one in each row in the first column of each
// band that it covers. So each page shows the part of the image on it, as
// Excel and LibreOffice print it.
func (w *writer) imagesAt(i, k int, band []int, m *mergeState) []placed {
	var out []placed
	c := band[k]
	for n, img := range w.images {
		row1, col1 := w.ends[n][0], w.ends[n][1]
		switch {
		case m == nil && img.Row == i && img.Col == c && row1 == i && w.inBand(band[k:], col1):
			// the image fits in the row and in the band
			out = append(out, placed{img: img, dx: img.DX, dy: img.DY})
		case m == nil && i >= img.Row && i <= row1 && row1-img.Row < maxSliceRows &&
			c >= img.Col && c <= col1 && (k == 0 || band[k-1] < img.Col):
			p := placed{img: img, dx: img.DX, dy: img.DY, slice: true, clipH: w.rowHeight(w.sh.row(i))}
			for cc := img.Col; cc < c && cc-img.Col < 1024; cc++ {
				p.dx -= w.colWidth(cc)
			}
			for rr := img.Row; rr < i; rr++ {
				p.dy -= w.rowHeight(w.sh.row(rr))
			}
			for j := k; j < len(band) && band[j] <= col1; j++ {
				p.clipW += w.colWidth(band[j])
			}
			out = append(out, p)
		case m == nil && img.Row == i && img.Col == c:
			// a taller image shows whole in its first cell
			out = append(out, placed{img: img, dx: img.DX, dy: img.DY})
		case m != nil && img.Row >= m.m.Row0 && img.Row <= m.m.Row1 && img.Col >= m.m.Col0 && img.Col <= m.m.Col1 &&
			img.Row >= i && img.Col >= c:
			dx, dy := img.DX, img.DY
			for cc := c; cc < img.Col; cc++ {
				dx += w.colWidth(cc)
			}
			for rr := i; rr < img.Row && rr-i < 4096; rr++ {
				dy += w.rowHeight(w.sh.row(rr))
			}
			out = append(out, placed{img: img, dx: dx, dy: dy})
		case m != nil && row1-img.Row < maxSliceRows && img.Row <= m.m.Row1 && row1 >= i &&
			img.Col <= band[m.hi-1] && col1 >= c && (k == 0 || band[k-1] < img.Col):
			// the merged cell is the first cell of the image in its rows:
			// it shows the slice of the image in all its rows, since no
			// other cell of these rows shows it. Excel prints the text
			// boxes and the arrows of the sheet "Intro" of
			// poi/xls/angelo-edu-content-files-19555-nsse-2011-multiyear-benchmark.xls
			// across its merged rows.
			p := placed{img: img, dx: img.DX, dy: img.DY, slice: true}
			for cc := img.Col; cc < c && cc-img.Col < 1024; cc++ {
				p.dx -= w.colWidth(cc)
			}
			for cc := c; cc < img.Col && cc-c < 1024; cc++ {
				p.dx += w.colWidth(cc)
			}
			for rr := img.Row; rr < i; rr++ {
				p.dy -= w.rowHeight(w.sh.row(rr))
			}
			for rr := i; rr < img.Row; rr++ {
				p.dy += w.rowHeight(w.sh.row(rr))
			}
			for rr := i; rr <= min(m.m.Row1, row1) && rr-i < maxSliceRows; rr++ {
				p.clipH += w.rowHeight(w.sh.row(rr))
			}
			for j := k; j < len(band) && band[j] <= col1; j++ {
				p.clipW += w.colWidth(band[j])
			}
			out = append(out, p)
		}
	}
	if gx, gy := w.grid(); (gx > 0 || gy > 0) && w.scale > 0 {
		// Excel puts the pictures and the shapes on the grid of the
		// margins, left of and above its gridlines: the pictures of
		// poi/xls/basic-expense-template-2011.xls print within 0.04
		// points of the margins
		for j := range out {
			out[j].dx -= gx / w.scale
			out[j].dy -= gy / w.scale
		}
	}
	return out
}

// inBand reports whether the columns of band hold every column up to col
// without a gap.
func (w *writer) inBand(band []int, col int) bool {
	for j, c := range band {
		if c == col {
			return true
		}
		if j > 0 && c != band[j-1]+1 {
			return false
		}
	}
	return false
}

// image writes an image in its cell.
func (w *writer) image(p placed) {
	if !w.spend(2) {
		return
	}
	s := w.scale
	img := p.img
	pos := w.side() + pt(p.dx*s) + ";top:" + pt(p.dy*s) + ";width:" + pt(img.Width*s) + ";height:" + pt(img.Height*s)
	b := &w.body
	if p.slice {
		if p.clipW <= 0 || p.clipH <= 0 {
			return
		}
		if img.Object != "" {
			w.objectSlice(p)
			return
		}
		if img.Path == "" {
			w.frameSlice(p)
			return
		}
		// the clip takes in the part of the picture left of and above
		// the gridlines (gridReach)
		gx, gy := w.grid()
		left, top := w.gridReach(p.dx, gx), w.gridReach(p.dy, gy)
		pos = w.side() + pt((p.dx-left)*s) + ";top:" + pt((p.dy-top)*s) + ";width:" + pt(img.Width*s) + ";height:" + pt(img.Height*s)
		b.WriteString(`<div class="cl" style="` + w.side() + pt(left*s) + ";top:" + pt(top*s) + ";width:" + pt((p.clipW-left)*s) +
			";height:" + pt((p.clipH-top)*s) + `">`)
		w.imageTag(img, pos)
		b.WriteString("</div>")
		w.strip(p)
		return
	}
	w.imageTag(img, pos)
}

// fillBlock returns the block that paints the fill of the style st in a
// cell that holds a picture or a mark, whose position is relative and whose
// height is h at the scale of the rows, with the borders of geo. In a sheet
// of Excel, the layout paints the background of such a cell over the
// collapsed borders of the table, which is positioned for its grid (grid),
// so the fill covered the inner half of the thick borders of the merged
// cells of libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx. Excel paints
// the borders over the fill. The block takes the place of the background:
// it covers the cell to the middle of its borders, as the background does,
// under the table (z-index -1). It has the height of the cell, because the
// layout places the positioned boxes of a cell before the cell takes the
// height of its row.
func (w *writer) fillBlock(st, geo *Style, h float64) string {
	s := w.scale
	var half [4]float64
	for k, bd := range geo.Borders {
		switch {
		case bd.Width > 0:
			half[k] = w.borderWidth(bd, s) / 2
		case w.sh.Gridlines:
			half[k] = max(0.5, 0.5*s) / 2
		}
	}
	// 0 - v, and not -v, so that a side without a border is 0 and not -0
	return `<div class="fb" style="top:` + pt(0-half[0]) + ";right:" + pt(0-half[1]) + ";left:" + pt(0-half[3]) +
		";height:" + pt(h*s) + ";background-color:" + hex(st.Fill) + `"></div>`
}

// side returns the property of the place of a picture across its cell:
// "left:", or "right:" in a sheet from right to left, where Excel
// measures the place of a picture from the right edge of its cell.
func (w *writer) side() string {
	if w.sh.RightToLeft {
		return "right:"
	}
	return "left:"
}

// gridReach returns d, the offset of a picture from the corner of its cell
// in points of the sheet, when the picture starts in the grid g of Excel
// before the gridline of the cell, and 0 otherwise. Excel puts the
// pictures on the margins and the gridlines excelGrid past them (grid), so
// the picture at the first row or column of a page starts before the
// gridline, and the clip of the slice takes that part in, as Excel prints
// the picture of page 4 of poi/xls/drawings.xls.
func (w *writer) gridReach(d, g float64) float64 {
	if d < 0 && w.scale > 0 && -d*w.scale <= g+0.01 {
		return d
	}
	return 0
}

// strip draws the picture of the slice p again in a strip of 2 points
// across the bottom edge of its row, when the picture goes on in the next
// row. The two rows clip the picture at the same line, and each one draws
// a part of a pixel on the line, which leaves a light seam. The strip
// draws the whole pixel. It leaves out stripInset at each side of the
// picture, whose smoothed pixels would draw twice there and leave a dark
// mark.
func (w *writer) strip(p placed) {
	img := p.img
	if p.dy+img.Height <= p.clipH+0.01 || !w.spend(2) {
		return
	}
	left := max(0, p.dx) + stripInset
	right := min(p.clipW, p.dx+img.Width) - stripInset
	if right <= left {
		return
	}
	s := w.scale
	top := p.clipH - stripHalf
	pos := w.side() + pt((p.dx-left)*s) + ";top:" + pt((p.dy-top)*s) + ";width:" + pt(img.Width*s) + ";height:" + pt(img.Height*s)
	b := &w.body
	b.WriteString(`<div class="cl" style="` + w.side() + pt(left*s) + ";top:" + pt(top*s) + ";width:" + pt((right-left)*s) +
		";height:" + pt(2*stripHalf*s) + `">`)
	w.imageTag(img, pos)
	b.WriteString("</div>")
}

// stripHalf is the half height of the strip of a slice of a picture, and
// stripInset the width that it leaves out at each side of the picture, in
// points. The inset is a pixel at 96 dots per inch.
const (
	stripHalf  = 1
	stripInset = 0.75
)

// imageTag writes the element of the image img at the position pos.
func (w *writer) imageTag(img Image, pos string) {
	b := &w.body
	switch {
	case img.Object != "":
		b.WriteString(`<img style="position:absolute;z-index:1;` + pos + `" src="` + html.EscapeString(layout.ObjectURL(img.Object)) + `" alt="">`)
	case img.Path != "":
		b.WriteString(`<img style="position:absolute;z-index:1;` + pos + `" src="` + html.EscapeString(img.Path) + `" alt="">`)
	default:
		b.WriteString(`<div class="ph" style="` + pos + `">` + html.EscapeString(img.Label) + `</div>`)
	}
}

// shrink returns the size of the font of a cell whose style shrinks its
// text to fit its columns, or 0 when the text fits. It guesses the width of
// the text from the size of the font, or measures it with the faces of
// the fonts in a sheet of Excel, where the font takes a whole number of
// dots to the em: Excel prints "Hxg shrink this long text" of Calibri of
// 11 points at 5.28 points in a column of 10 characters, in
// c90-low.xlsx of the review. A text turned by 90 degrees fits the height
// of the cell, height, instead. With Paragraphs, the longest line of the
// text must fit.
func (w *writer) shrink(cell *Cell, st *Style, cols []int, height float64) float64 {
	size := st.Font.Size
	if size <= 0 {
		size = w.style(0).Font.Size
	}
	if size <= 0 {
		size = 11
	}
	width := 0.0
	for _, c := range cols {
		width += w.colWidth(c)
	}
	if st.Rotation == 90 || st.Rotation == -90 {
		width = height
	}
	width -= 2 * w.padding(st, 1)
	if w.wb.Excel && width > 0 {
		f := st.Font
		if f.Family == "" {
			def := w.style(0).Font
			f.Family, f.Generic = def.Family, def.Generic
		}
		if need, ok := w.sh.Lines.textWidth(f, cell.Text, size); ok && need > 0 {
			if need <= width {
				return 0
			}
			// Excel prints the font at a whole number of dots to the em
			dots := math.Floor(size*width/need*w.scale*printDPI/72 + 1e-6)
			return max(1, dots) * 72 / printDPI
		}
	}
	n := utf8.RuneCountInString(cell.Text)
	if w.wb.Paragraphs {
		n = 0
		for line := range strings.Lines(cell.Text) {
			n = max(n, utf8.RuneCountInString(strings.TrimRight(line, "\r\n")))
		}
	}
	need := float64(n) * size * 0.5
	if need <= width || need <= 0 || width <= 0 {
		return 0
	}
	return max(1, size*width/need) * w.scale
}

// overflow returns the text that a number shows in the place of its own
// when it is wider than its cell, as Excel shows it, or "" when it fits: a
// number of the format General with fewer digits, or signs #. It guesses
// the width of a number of another format from the size of the font: a
// digit is about half as wide as the font is high.
func (w *writer) overflow(cell *Cell, st *Style, cols []int) string {
	if cell.Kind != KindNumber || st.Wrap || st.Shrink || st.Rotation != 0 || len(cell.Runs) > 0 {
		return ""
	}
	size := st.Font.Size
	if size <= 0 {
		size = w.style(0).Font.Size
	}
	if size <= 0 {
		size = 11
	}
	width := -2 * numberPadding
	for _, c := range cols {
		width += w.colWidth(c)
	}
	if !cell.AsText && width > 0 && cell.Text == numfmt.General(cell.Value) {
		// Excel shows a number of the format General with as many
		// decimals as fit, 2.5 points inside the padding of the cell. It
		// shows 1.143261423 as 1.1433 in a column of 37.85 points of
		// Arial of 10 points, and 4.825174825 as 4.8252 in a column of
		// 39.43 points, as libreoffice/xls/forum-en-29552.xls prints. It
		// shows 4/3 as 1.333333 in a column of 51.57 points of Calibri
		// of 11 points, as poi/xlsx/57535.xlsx prints.
		family := st.Font.Family
		if family == "" {
			family = w.style(0).Font.Family
		}
		measure := widthFunc(family)
		s := numfmt.GeneralFit(cell.Value, func(s string) bool { return measure(s, size) <= width-generalRoom })
		switch {
		case s == cell.Text:
			return ""
		case s != "":
			return s
		}
		return strings.Repeat("#", max(1, min(256, int(width/(size*0.53)))))
	}
	need := 0.0
	for _, r := range cell.Text {
		switch {
		case r >= '0' && r <= '9', r == '$', r == '#', r == '%':
			need += 0.53
		case r == '.' || r == ',' || r == ' ' || r == ':' || r == '/' || r == '-':
			need += 0.28
		default:
			need += 0.6
		}
	}
	need *= size
	if need <= width*1.05 || width <= 0 {
		return ""
	}
	return strings.Repeat("#", max(1, min(256, int(width/(size*0.53)))))
}

// fillAt returns the offset in bytes of the fill of the format of a cell
// in its text (Cell.Fill), for a text on one line without rich text. It
// reports false when the cell shows its text as usual.
func fillAt(cell *Cell, st *Style, wrap bool) (int, bool) {
	if cell == nil || !cell.Fill || cell.FillAt < 0 || cell.FillAt > len(cell.Text) || len(cell.Runs) > 0 ||
		wrap || st.Rotation != 0 {
		return 0, false
	}
	return cell.FillAt, true
}

// padded returns the HTML of the text s with its pads: a space of a pad
// is a hidden text of the width of the pad, such as a digit for the
// placeholder ? of a format. text writes the rest.
func padded(s string, pads []numfmt.Pad, text func(string) string) string {
	if len(pads) == 0 {
		return text(s)
	}
	var b strings.Builder
	at := 0
	// run holds the widths of the pads next to each other, which one
	// span takes
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			b.WriteString(`<span class="pd">` + html.EscapeString(run.String()) + "</span>")
			run.Reset()
		}
	}
	for _, p := range pads {
		if p.At < at || p.At >= len(s) || s[p.At] != ' ' || p.Width == "" {
			continue
		}
		if p.At > at {
			flush()
			b.WriteString(text(s[at:p.At]))
		}
		run.WriteString(p.Width)
		at = p.At + 1
	}
	flush()
	b.WriteString(text(s[at:]))
	return b.String()
}

// splitAt splits the text of the cell c at the offset at in bytes, with
// its pads.
func splitAt(c *Cell, at int) (left, right Cell) {
	left, right = *c, *c
	left.Text, right.Text = c.Text[:at], c.Text[at:]
	left.Pads, right.Pads = nil, nil
	for _, p := range c.Pads {
		if p.At < at {
			left.Pads = append(left.Pads, p)
		} else {
			right.Pads = append(right.Pads, numfmt.Pad{At: p.At - at, Width: p.Width})
		}
	}
	return left, right
}

// rotateCSS returns the style of the span of a rotated text. A text of one
// line that stands upright, at 90 or -90 degrees, and does not shrink,
// takes the width of a line in its cell, and its end is at the edge of the cell of its vertical
// alignment: Excel prints the headings of the row 5 of poi/xlsx/47737.xlsx
// whole, in their narrow columns, from the bottom of their cells.
func (w *writer) rotateCSS(cell *Cell, st *Style) string {
	css := "transform:rotate(" + strconv.Itoa(-st.Rotation) + "deg)"
	if st.Wrap || st.Shrink || strings.ContainsAny(cell.Text, "\r\n") {
		return css
	}
	size := st.Font.Size
	if size <= 0 {
		size = w.style(0).Font.Size
	}
	if size <= 0 {
		size = 11
	}
	long := (w.textWidth(cell, st) - st.Indent - 2*cellPadding) * w.scale
	if st.Rotation != 90 && st.Rotation != -90 {
		return w.turnCSS(cell, st, long, size*w.scale*rotatedLine)
	}
	d := (long - size*w.scale*rotatedLine) / 2
	if d <= 0 {
		return css
	}
	m := pt(-d)
	switch st.VAlign {
	case "top":
		css = "transform:translateY(" + pt(d) + ") rotate(" + strconv.Itoa(-st.Rotation) + "deg)"
	case "", "bottom":
		css = "transform:translateY(" + m + ") rotate(" + strconv.Itoa(-st.Rotation) + "deg)"
	}
	return "margin-left:" + m + ";margin-right:" + m + ";" + css
}

// turnCSS returns the style of the span of a text of one line, long points
// long and line points high, that a sheet of Excel turns by an angle other
// than 90 and -90 degrees. The layout turns the span around its middle.
// Excel puts the box around the turned line at the side of the cell of the
// alignment of the text, and at the top, the middle or the bottom of the
// cell, as the probe c126-rot.xlsx of round 23 of the review prints at
// the angles from 1 to 179 of Office Open XML. The span moves by the half
// of what that box is wider and higher than the span.
func (w *writer) turnCSS(cell *Cell, st *Style, long, line float64) string {
	rotate := "rotate(" + strconv.Itoa(-st.Rotation) + "deg)"
	if !w.wb.Excel || long <= 0 {
		return "transform:" + rotate
	}
	sin, cos := math.Sincos(float64(st.Rotation) * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	dx := (long*cos + line*sin - long) / 2
	dy := (long*sin + line*cos - line) / 2
	switch w.align(cell, st) {
	case "right":
		dx = -dx
	case "center", "centerContinuous":
		dx = 0
	}
	switch st.VAlign {
	case "top":
	case "center", "justify", "distributed":
		dy = 0
	default:
		dy = -dy
	}
	return "transform:translate(" + pt(dx) + "," + pt(dy) + ") " + rotate
}

// rotatedLine is the height of a line of text for each point of its font,
// for the line-height normal of the fonts of Office.
const rotatedLine = 1.15

// content writes the text of a cell. wrap keeps the breaks of the lines of
// a cell that wraps its text.
func (w *writer) content(cell *Cell, st *Style, wrap bool) {
	b := &w.body
	text := func(s string) string {
		if (!st.Wrap || !wrap) && !w.wb.Paragraphs {
			s = strings.ReplaceAll(s, "\r\n", " ")
			s = strings.ReplaceAll(s, "\n", " ")
		}
		return html.EscapeString(s)
	}
	// raise raises or lowers the HTML h for a superscript or a subscript
	// font
	raise := func(h string) string {
		if st.Font.VertAlign == 0 {
			return h
		}
		return `<span style="` + vertAlignCSS(st.Font, w.style(0).Font, w.scale) + `">` + h + "</span>"
	}
	// own is the text of the font of the cell
	own := func(s string) string {
		return raise(text(s))
	}
	rot := st.Rotation
	switch {
	case rot == 255:
		// the letters stacked from top to bottom
		parts := make([]string, 0, len(cell.Text))
		for _, r := range cell.Text {
			parts = append(parts, html.EscapeString(string(r)))
		}
		b.WriteString(strings.Join(parts, "\n"))
		return
	case rot != 0 && rot >= -90 && rot <= 90:
		b.WriteString(`<span class="r" style="` + w.rotateCSS(cell, st) + `">`)
		defer b.WriteString("</span>")
	}
	// Excel shows the empty last line of a text that wraps and ends in a
	// newline: a bottom-aligned text of poi/xls/test-excel-5.xls stands a
	// line higher. A break ends that line, which the layout does not make
	// of a newline at the end of a block.
	if st.Wrap && wrap && w.wb.Excel {
		last := cell.Text
		if n := len(cell.Runs); n > 0 {
			last = cell.Runs[n-1].Text
		}
		if strings.HasSuffix(last, "\n") {
			defer b.WriteString("<br>")
		}
	}
	if len(cell.Runs) == 0 {
		b.WriteString(raise(padded(cell.Text, cell.Pads, text)))
		return
	}
	def := w.style(0).Font
	for _, r := range cell.Runs {
		if r.Font == nil {
			b.WriteString(own(r.Text))
			continue
		}
		// A run takes the family, the size and the color of the cell
		// that it does not set.
		f := *r.Font
		if f.Family == "" {
			f.Family, f.Generic, f.Fallback = st.Font.Family, st.Font.Generic, st.Font.Fallback
		}
		if f.Size <= 0 {
			f.Size = st.Font.Size
		}
		if f.Color.A == 0 {
			f.Color = st.Font.Color
		}
		var css strings.Builder
		fontCSS(&css, f, def, w.scale)
		b.WriteString(`<span style="` + html.EscapeString(css.String()) + `">` + text(r.Text) + "</span>")
	}
}

// maxCellChars is the number of the characters that a cell of Excel holds
// at most.
const maxCellChars = 32767

// textShare is the share of Limits.MaxMemory that the text of the cells of
// a sheet can take: 16 MiB of the default of 512 MiB.
const textShare = 32

// limitText cuts the text of each cell of sh to maxCellChars characters,
// as Excel holds it, and drops the text of the cells after the first budget
// bytes of text. It reports whether it dropped text. A file of POI of 1 MB,
// poc-shared-strings.xlsx, has 12000 cells with one shared string of 1 MB,
// which would be 12 GB of text.
func limitText(sh *Sheet, budget int64) bool {
	cut := false
	for i := range sh.Rows {
		row := &sh.Rows[i]
		for j := range row.Cells {
			c := &row.Cells[j]
			c.Text = cellChars(c.Text, maxCellChars)
			left := maxCellChars - utf8.RuneCountInString(c.Text)
			for k := range c.Runs {
				c.Runs[k].Text = cellChars(c.Runs[k].Text, max(left, 0))
				left -= utf8.RuneCountInString(c.Runs[k].Text)
			}
			n := int64(len(c.Text))
			for _, r := range c.Runs {
				n += int64(len(r.Text))
			}
			if budget -= n; budget < 0 {
				if n > 0 {
					cut = true
				}
				c.Text, c.Runs = "", nil
			}
		}
	}
	return cut
}

// cellChars returns s cut to at most n characters.
func cellChars(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := 0
	for k := range s {
		if i == n {
			return s[:k]
		}
		i++
	}
	return s
}
