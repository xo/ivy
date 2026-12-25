package sheet

import (
	"html"
	"sort"
	"strconv"
	"strings"
)

// This file follows a text that goes past its cell to the right, into the
// empty cells next to it, as Excel prints it. Excel prints the columns
// that a text of the last column of the used range reaches, in a sheet
// without a print area. It cuts a text at the right edge of a band of
// columns that another band follows, and the next band shows the rest of
// the text.

// maxSpillCols bounds the columns that a text goes past.
const maxSpillCols = 256

// spillsRight reports whether the text of a cell of the style st can go
// past the cell into the next columns: text aligned on the side of the
// column A on one line, outside a merged cell (flow).
func (w *writer) spillsRight(cell *Cell, st *Style) bool {
	if cell == nil || cell.Kind != KindText || (cell.Text == "" && len(cell.Runs) == 0) ||
		wraps(st) || st.Shrink || st.Rotation != 0 {
		return false
	}
	switch w.flow(cell, st) {
	case "", "left", "general":
		return true
	}
	return false
}

// textWidth returns the width in points of the text of a cell of the
// style st, with the padding of the cell.
func (w *writer) textWidth(cell *Cell, st *Style) float64 {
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
	family := st.Font.Family
	if family == "" {
		family = w.style(0).Font.Family
	}
	width := widthFunc(family)
	if !w.wb.Paragraphs {
		return width(text, size) + st.Indent + 2*cellPadding
	}
	// each paragraph has a line of its own
	longest := 0.0
	for line := range strings.Lines(text) {
		longest = max(longest, width(strings.TrimRight(line, "\r\n"), size))
	}
	return longest + st.Indent + 2*cellPadding
}

// inMerge reports whether a merged cell of the sheet holds the cell of the
// row r and the column c.
func (w *writer) inMerge(r, c int) bool {
	for _, m := range w.sh.Merges {
		if r >= m.Row0 && r <= m.Row1 && c >= m.Col0 && c <= m.Col1 {
			return true
		}
	}
	return false
}

// spillEnd returns the last column past the column limit that the last
// text of the row reaches, or -1 when it stays within limit. Excel prints
// the columns that a text goes into past the used range, from the last
// column, as page 3 of poi/xls/28772.xls shows, or from an earlier column:
// the sheets "S5 spilllast" and "S6 spillearly" of the probe c95-used.xlsx
// of round 18 of the review print on two pages in Excel 2024, and so does
// the footnote of the sheet "Hires by Location" of
// poi/xlsx/45540-classic-header.xlsx. A text stops at the next cell that
// holds a value (Cell.EmptyValue). The text of a hidden row adds no
// columns: Excel 2024 prints the sheet "Stammdaten_2" of
// libreoffice/xls/picture-order.xls without the columns that the formulas
// of its hidden rows 12 and 27 go into.
func (w *writer) spillEnd(row *Row, limit int) int {
	if row.Hidden {
		return -1
	}
	k := len(row.Cells) - 1
	for k >= 0 && !row.Cells[k].holds() {
		k--
	}
	if k < 0 {
		return -1
	}
	cell := &row.Cells[k]
	st := w.style(cell.Style)
	if cell.Col > limit || !w.spillsRight(cell, st) {
		return -1
	}
	c := w.textEnd(cell, st)
	// the merges are few, and the test of them comes last
	if c <= limit || w.inMerge(row.Index, cell.Col) || w.inMerge(row.Index, c) {
		return -1
	}
	return c
}

// textEnd returns the last column that the text of the cell goes into,
// at most maxSpillCols columns past its own.
func (w *writer) textEnd(cell *Cell, st *Style) int {
	left := w.textWidth(cell, st) - w.colWidth(cell.Col)
	c := cell.Col
	for left > 0.5 && c+1 < MaxCols && c-cell.Col < maxSpillCols {
		c++
		left -= w.colWidth(c)
	}
	return c
}

// carry returns the cell of the row before the column f, from the column
// col0, whose text goes past the empty cells up to f and into f, and its
// column. It returns nil when no text reaches f. Excel 2024 shows the rest
// of a text in the next band of columns only when the text goes past the
// last column that holds a value or a style (dataEnd). The probe
// c100-spill.xlsx of round 19 of the review prints a blank band when a
// cell of another row, or an empty cell with a style, is in the last
// column of the text or after it, and so does page 10 of
// poi/xlsx/45540-classic-header.xlsx. Page 2 of
// libreoffice/xls/forum-mso-en4-109082.xls shows the texts that go past
// its table.
//
// A sheet from right to left carries no text: the next band does not
// show the rest of a text.
func (w *writer) carry(row *Row, col0, f int) (*Cell, int) {
	if row == nil || f <= col0 || w.sh.RightToLeft {
		return nil, 0
	}
	if c := row.cell(f); c != nil && c.holds() {
		return nil, 0
	}
	k := sort.Search(len(row.Cells), func(i int) bool { return row.Cells[i].Col >= f }) - 1
	for k >= 0 && !row.Cells[k].holds() {
		k--
	}
	if k < 0 || row.Cells[k].Col < col0 || f-row.Cells[k].Col > maxSpillCols {
		return nil, 0
	}
	cell := &row.Cells[k]
	st := w.style(cell.Style)
	if !w.spillsRight(cell, st) || st.Fill.A != 0 || hasBorders(st) {
		return nil, 0
	}
	if w.textWidth(cell, st) <= w.spanWidth(cell.Col, f)+0.5 {
		return nil, 0
	}
	if w.dataEnd >= 0 && w.textEnd(cell, st) <= w.dataEnd {
		return nil, 0
	}
	if w.inMerge(row.Index, cell.Col) || w.inMerge(row.Index, f) {
		return nil, 0
	}
	return cell, cell.Col
}

// spanWidth returns the width in points of the columns from c0 up to c1,
// without c1.
func (w *writer) spanWidth(c0, c1 int) float64 {
	width := 0.0
	for c := c0; c < c1; c++ {
		width += w.colWidth(c)
	}
	return width
}

// hasBorders reports whether the style draws a border.
func hasBorders(st *Style) bool {
	for _, b := range st.Borders {
		if b.Width > 0 {
			return true
		}
	}
	return false
}

// ownFirst returns the index in band of its first column that is not a
// column of the print titles, or -1.
func (w *writer) ownFirst(band []int) int {
	t := w.sh.TitleCols
	for k, c := range band {
		if t == nil || c < t.First || c > t.Last {
			return k
		}
	}
	return -1
}

// writeCarry writes the cell of the column band[k] of the row, which shows
// the rest of the text of the cell of the column src, and the empty cells
// after it that the text goes into. It returns the number of the columns
// of the cell. The cell spans the empty cells also when the sheet prints
// its gridlines: Excel prints no gridline under the text, in the next
// bands too, as the sheet "verylong" of the probe c135-spill.xlsx of round
// 24 of the review shows.
func (w *writer) writeCarry(cell *Cell, src int, band []int, k int, row *Row) int {
	st := w.style(cell.Style)
	off := w.spanWidth(src, band[k])
	left := w.textWidth(cell, st) - off - w.colWidth(band[k])
	span := 1
	for k+span < len(band) && left > 0.5 {
		c := band[k+span]
		next := row.cell(c)
		if next != nil && (next.holds() || w.style(next.Style).visible()) {
			break
		}
		if w.inMerge(row.Index, c) || (next == nil && w.style(w.cellStyle(row, nil, c)).visible()) {
			break
		}
		left -= w.colWidth(c)
		span++
	}
	b := &w.body
	class := "c"
	if cell.Style != 0 {
		w.used[cell.Style] = true
		class = "s" + strconv.Itoa(cell.Style) + " c"
	}
	b.WriteString(`<td class="` + class + `"`)
	if span > 1 {
		b.WriteString(` colspan="` + strconv.Itoa(span) + `"`)
	}
	if cell.Color.A != 0 {
		b.WriteString(` style="color:` + html.EscapeString(hex(cell.Color)) + `"`)
	}
	b.WriteString(`><span class="cr" style="transform:translateX(-` + pt(off*w.scale) + `)">`)
	w.content(cell, st, false)
	b.WriteString("</span></td>")
	w.borders(0)
	return span
}

// plain reports whether the cell of the column band[k] of the row i shows
// nothing of its own: no text, no style that draws and no image.
func (w *writer) plain(i int, row *Row, band []int, k int) bool {
	cell := row.cell(band[k])
	if cell != nil && cell.holds() {
		return false
	}
	if w.style(w.cellStyle(row, cell, band[k])).visible() || w.cond[[2]int{i, band[k]}] != nil {
		return false
	}
	return len(w.imagesAt(i, k, band, nil)) == 0
}

// marksOf reports whether the conditional formats of res draw a data bar
// or an icon.
func marksOf(res *condResult) bool {
	return res != nil && (res.bar != nil || res.icon != nil)
}

// stopAt returns the number of the columns from band[k] up to the next
// column of the band that holds a value (text), when the text of the cell
// of the column band[k] of the row i goes past the empty cells between,
// and these cells show nothing of their own. It returns 0 otherwise. Excel
// stops the text at that column, also when it holds a formula that gives
// an empty text (Cell.EmptyValue), and LibreOffice does the same.
func (w *writer) stopAt(i int, row *Row, cell *Cell, st *Style, band []int, k int, text []bool) int {
	j := k + 1
	for j < len(band) && !text[j] {
		j++
	}
	if j == len(band) || j == k+1 {
		return 0
	}
	if w.textWidth(cell, st) <= w.bandWidth(band[k:j])+0.5 {
		return 0
	}
	for c := k + 1; c < j; c++ {
		if !w.plain(i, row, band, c) {
			return 0
		}
	}
	return j - k
}

// bandWidth returns the width in points of the columns cols.
func (w *writer) bandWidth(cols []int) float64 {
	width := 0.0
	for _, c := range cols {
		width += w.colWidth(c)
	}
	return width
}

// cutAtBand reports whether the text of the cell of the column band[k] of
// the row i goes past the right edge of the band, over cells that show
// nothing of their own.
func (w *writer) cutAtBand(i int, row *Row, cell *Cell, st *Style, band []int, k int) bool {
	width := 0.0
	for _, c := range band[k:] {
		width += w.colWidth(c)
	}
	if w.textWidth(cell, st) <= width+0.5 {
		return false
	}
	for j := k + 1; j < len(band); j++ {
		if !w.plain(i, row, band, j) {
			return false
		}
	}
	return true
}
