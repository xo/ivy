package xlsx

import (
	"cmp"
	"image/color"
	"slices"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/sheet"
)

// This file draws the tables of a worksheet with their table styles
// (ECMA-376 Part 1, 18.5.1.5 and 18.8.40). A table style gives a
// differential format to each area of a table: the whole table, the
// stripes of the rows and of the columns, the first and the last column,
// the header row and the total row. A pivot table style formats more
// areas, such as the subtotal rows and the page fields (pivot.go). The
// built-in styles of Excel, such as TableStyleMedium2 and
// PivotStyleLight16, come from presetTableStyles.xml of ECMA-376, in
// tablestyle_table.go. A workbook can define more styles in styles.xml.
//
// The format of a cell wins over the format of its table, as in Excel. A
// font color, a bold or an italic font of the cell that is the same as in
// the default font, a cell without a fill, and a side of a cell without a
// border take the format of the table.

// tableArea is an area of a table that a table style formats. The order of
// the constants is the order in which Excel applies the formats to a table
// (ECMA-376 Part 1, 18.8.41): the format of a later area wins. A pivot
// table applies them in the order of pivotAreas.
type tableArea uint8

// The areas of a table.
const (
	areaWhole tableArea = iota
	areaColumnStripe1
	areaColumnStripe2
	areaRowStripe1
	areaRowStripe2
	areaLastColumn
	areaFirstColumn
	areaHeaderRow
	areaTotalRow
	areaFirstHeaderCell
	areaLastHeaderCell
	areaFirstTotalCell
	areaLastTotalCell
	// the areas that only a pivot table has
	areaFirstSubtotalColumn
	areaSecondSubtotalColumn
	areaThirdSubtotalColumn
	areaFirstSubtotalRow
	areaSecondSubtotalRow
	areaThirdSubtotalRow
	areaBlankRow
	areaFirstColumnSubheading
	areaSecondColumnSubheading
	areaThirdColumnSubheading
	areaFirstRowSubheading
	areaSecondRowSubheading
	areaThirdRowSubheading
	areaPageFieldLabels
	areaPageFieldValues
	numAreas
)

// areaNames are the names of the areas in ST_TableStyleType.
var areaNames = [numAreas]string{
	areaWhole: "wholeTable", areaColumnStripe1: "firstColumnStripe",
	areaColumnStripe2: "secondColumnStripe", areaRowStripe1: "firstRowStripe",
	areaRowStripe2: "secondRowStripe", areaLastColumn: "lastColumn",
	areaFirstColumn: "firstColumn", areaHeaderRow: "headerRow",
	areaTotalRow: "totalRow", areaFirstHeaderCell: "firstHeaderCell",
	areaLastHeaderCell: "lastHeaderCell", areaFirstTotalCell: "firstTotalCell",
	areaLastTotalCell: "lastTotalCell", areaFirstSubtotalColumn: "firstSubtotalColumn",
	areaSecondSubtotalColumn: "secondSubtotalColumn", areaThirdSubtotalColumn: "thirdSubtotalColumn",
	areaFirstSubtotalRow: "firstSubtotalRow", areaSecondSubtotalRow: "secondSubtotalRow",
	areaThirdSubtotalRow: "thirdSubtotalRow", areaBlankRow: "blankRow",
	areaFirstColumnSubheading: "firstColumnSubheading", areaSecondColumnSubheading: "secondColumnSubheading",
	areaThirdColumnSubheading: "thirdColumnSubheading", areaFirstRowSubheading: "firstRowSubheading",
	areaSecondRowSubheading: "secondRowSubheading", areaThirdRowSubheading: "thirdRowSubheading",
	areaPageFieldLabels: "pageFieldLabels", areaPageFieldValues: "pageFieldValues",
}

// areaOf returns the area of a name of ST_TableStyleType.
func areaOf(name string) (tableArea, bool) {
	i := slices.Index(areaNames[:], name)
	return tableArea(i), i >= 0
}

// tableFormat is the format of an area of a table: a differential format,
// whose borders are the edges of the area, and the borders between the
// cells of the area. clear holds the sides top, right, bottom, left,
// vertical and horizontal that remove the border of an area before.
type tableFormat struct {
	diff                 sheet.Diff
	vertical, horizontal sheet.Border
	clear                [6]bool
}

// tableStyle is a table style: the format of each area, or nil, and the
// number of the rows or the columns of each stripe.
type tableStyle struct {
	formats [numAreas]*tableFormat
	bands   [numAreas]int
}

// maxTableStyles bounds the table styles of styles.xml.
const maxTableStyles = 1024

// maxBand bounds the number of the rows or the columns of a stripe.
const maxBand = 1 << 16

// newTableStyle returns a table style without formats, whose stripes are
// one row or one column.
func newTableStyle() *tableStyle {
	st := &tableStyle{}
	for _, a := range []tableArea{areaColumnStripe1, areaColumnStripe2, areaRowStripe1, areaRowStripe2} {
		st.bands[a] = 1
	}
	return st
}

// innerBorders reads the borders vertical and horizontal of the border of
// a dxf element.
func (s *styles) innerBorders(n roxmltree.Node) [2]sheet.Border {
	var out [2]sheet.Border
	b, ok := child(n, "border")
	if !ok {
		return out
	}
	for c := range b.Children() {
		k := -1
		switch local(c) {
		case "vertical":
			k = 0
		case "horizontal":
			k = 1
		}
		if k < 0 {
			continue
		}
		v, ok := borderStyles[attr(c, "style")]
		if !ok {
			continue
		}
		if cc, ok := child(c, "color"); ok {
			if col, ok := s.color(cc); ok {
				v.Color = col
			}
		}
		out[k] = v
	}
	return out
}

// readTableStyles reads the table styles and the pivot table styles of
// styles.xml, which name the differential formats of dxfs by their index
// from zero. A style without elements is a built-in style of Excel
// (ECMA-376 Part 1, 18.8.40), and the package takes it from
// presetTableStyles.
func (s *styles) readTableStyles(n roxmltree.Node) {
	for ts := range children(n, "tableStyle") {
		name := attr(ts, "name")
		if name == "" || (!flag(ts, "table", true) && !flag(ts, "pivot", true)) {
			continue
		}
		if len(s.tableStyles) >= maxTableStyles {
			return
		}
		st := newTableStyle()
		found := false
		for e := range children(ts, "tableStyleElement") {
			a, ok := areaOf(attr(e, "type"))
			if !ok {
				continue
			}
			if size := integer(e, "size", 1); size > 0 {
				st.bands[a] = min(size, maxBand)
			}
			i := integer(e, "dxfId", -1)
			if i < 0 || i >= len(s.dxfs) || i >= len(s.dxfInner) {
				continue
			}
			st.formats[a] = &tableFormat{diff: s.dxfs[i], vertical: s.dxfInner[i][0], horizontal: s.dxfInner[i][1]}
			found = true
		}
		if !found {
			continue
		}
		if s.tableStyles == nil {
			s.tableStyles = make(map[string]*tableStyle)
		}
		s.tableStyles[name] = st
	}
}

// tableStyle returns the table style of the name: a style of styles.xml,
// or a built-in style of Excel with the colors of the theme of the
// workbook. It returns nil for a name that it does not know.
func (s *styles) tableStyle(name string) *tableStyle {
	if name == "" {
		return nil
	}
	if st, ok := s.tableStyles[name]; ok {
		return st
	}
	i, ok := slices.BinarySearchFunc(presetTableStyles[:], name, func(p presetTableStyle, name string) int {
		return cmp.Compare(p.name, name)
	})
	if !ok {
		return nil
	}
	st := newTableStyle()
	for _, f := range presetTableStyles[i].formats {
		tf := &tableFormat{}
		if f.bold {
			tf.diff.Bold = sheet.On
		}
		tf.diff.Color = s.presetColor(f.color)
		tf.diff.Fill = s.presetColor(f.fill)
		for k := range 4 {
			tf.diff.Borders[k] = s.presetBorder(f.borders[k])
		}
		tf.vertical = s.presetBorder(f.borders[4])
		tf.horizontal = s.presetBorder(f.borders[5])
		for k, b := range f.borders {
			tf.clear[k] = b.style == "none"
		}
		st.formats[f.area] = tf
	}
	if s.tableStyles == nil {
		s.tableStyles = make(map[string]*tableStyle)
	}
	s.tableStyles[name] = st
	return st
}

// presetColor returns a color of a preset table style, or transparent for
// no color.
func (s *styles) presetColor(c presetColor) color.NRGBA {
	if c.theme == 0 {
		return color.NRGBA{}
	}
	v, _ := s.themeColor(int(c.theme)-1, c.tint)
	return v
}

// presetBorder returns a side of a border of a preset table style.
func (s *styles) presetBorder(b presetBorder) sheet.Border {
	v, ok := borderStyles[b.style]
	if !ok {
		return sheet.Border{}
	}
	v.Color = s.presetColor(b.color)
	return v
}

// presetColor is a color of the theme in a preset table style: the index
// of the color in SpreadsheetML plus 1, or 0 for no color, and its tint.
type presetColor struct {
	theme uint8
	tint  float64
}

// presetBorder is a side of a border of a preset table style: its style,
// such as "thin", "none" to remove the side, or "" to keep it, and its
// color.
type presetBorder struct {
	style string
	color presetColor
}

// presetFormat is the format of an area of a preset table style: a bold
// font, the color of the font, the fill, and the sides of the border, top,
// right, bottom, left, vertical and horizontal.
type presetFormat struct {
	area        tableArea
	bold        bool
	color, fill presetColor
	borders     [6]presetBorder
}

// presetTableStyle is a built-in table style of Excel.
type presetTableStyle struct {
	name    string
	formats []presetFormat
}

// tableStyleKey is a style of a cell with the format of a table.
type tableStyleKey struct {
	base int
	diff sheet.Diff
}

// applyTableStyles gives the cells of the tables of the worksheet sh the
// formats of their table styles. A cell of a table that the sheet does not
// hold, and that the style fills or borders, becomes an empty cell. The
// rows of sh must be sorted.
func (b *book) applyTableStyles(sh *sheet.Sheet, tables []table) {
	added := false
	for i := range tables {
		t := &tables[i]
		st := b.styles.tableStyle(t.style)
		if st == nil {
			continue
		}
		format := func(r, c int) sheet.Diff { return t.cellFormat(st, r, c) }
		if b.applyFormats(sh, t.ref, format) {
			added = true
		}
	}
	if added {
		sh.Sort()
	}
}

// applyFormats gives the cells of the range ref of sh the formats that
// format returns. It reports whether it added cells or rows, which leave
// sh to sort.
func (b *book) applyFormats(sh *sheet.Sheet, ref sheet.Range, format func(r, c int) sheet.Diff) bool {
	cols := ref.Col1 - ref.Col0 + 1
	// a damaged table can be the whole sheet
	last := min(ref.Row1, ref.Row0+max(1, b.lim.MaxObjects/cols)-1)
	k, _ := slices.BinarySearchFunc(sh.Rows, ref.Row0, func(r sheet.Row, i int) int { return cmp.Compare(r.Index, i) })
	added := false
	var rows []sheet.Row
	for r := ref.Row0; r <= last; r++ {
		var row *sheet.Row
		if k < len(sh.Rows) && sh.Rows[k].Index == r {
			row = &sh.Rows[k]
			k++
		}
		var extra []sheet.Cell
		i := 0
		for c := ref.Col0; c <= ref.Col1; c++ {
			d := format(r, c)
			if row != nil {
				for i < len(row.Cells) && row.Cells[i].Col < c {
					i++
				}
				if i < len(row.Cells) && row.Cells[i].Col == c {
					row.Cells[i].Style = b.tableCellStyle(row.Cells[i].Style, d)
					continue
				}
			}
			if !visible(d) || b.cells >= b.lim.MaxObjects {
				continue
			}
			b.cells++
			base := sheetStyle(sh, row, c)
			extra = append(extra, sheet.Cell{Col: c, Style: b.tableCellStyle(base, d)})
		}
		if len(extra) == 0 {
			continue
		}
		added = true
		if row != nil {
			row.Cells = append(row.Cells, extra...)
		} else {
			rows = append(rows, sheet.Row{Index: r, Cells: extra})
		}
	}
	sh.Rows = append(sh.Rows, rows...)
	return added
}

// visible reports whether the format d shows in an empty cell.
func visible(d sheet.Diff) bool {
	if d.Fill.A != 0 {
		return true
	}
	for _, s := range d.Borders {
		if s.Width > 0 {
			return true
		}
	}
	return false
}

// sheetStyle returns the style of an empty cell of the column c in the
// row, which can be nil: the style of the row, or of the column.
func sheetStyle(sh *sheet.Sheet, row *sheet.Row, c int) int {
	if row != nil && row.Style != 0 {
		return row.Style
	}
	for _, col := range sh.Cols {
		if c >= col.Min && c <= col.Max {
			return col.Style
		}
	}
	return 0
}

// cellFormat returns the format that the table style st gives to the cell
// of the row r and the column c of the table.
func (t *table) cellFormat(st *tableStyle, r, c int) sheet.Diff {
	var d sheet.Diff
	for a := range numAreas {
		f := st.formats[a]
		if f == nil {
			continue
		}
		if area, ok := t.area(st, a, r, c); ok {
			f.apply(&d, area, r, c)
		}
	}
	return d
}

// apply adds the format f of the area to the format d of the cell of the
// row r and the column c of the area.
func (f *tableFormat) apply(d *sheet.Diff, area sheet.Range, r, c int) {
	fd := &f.diff
	if fd.Color.A != 0 {
		d.Color = fd.Color
	}
	if fd.Fill.A != 0 {
		d.Fill = fd.Fill
	}
	if fd.Bold != sheet.Keep {
		d.Bold = fd.Bold
	}
	if fd.Italic != sheet.Keep {
		d.Italic = fd.Italic
	}
	if fd.Strike != sheet.Keep {
		d.Strike = fd.Strike
	}
	if fd.Underline != 0 {
		d.Underline = fd.Underline
	}
	// the borders of the edges of the area, and between its cells
	sides := [4]sheet.Border{f.horizontal, f.vertical, f.horizontal, f.vertical}
	cleared := [4]bool{f.clear[5], f.clear[4], f.clear[5], f.clear[4]}
	edges := [4]bool{r == area.Row0, c == area.Col1, r == area.Row1, c == area.Col0}
	for k := range 4 {
		if edges[k] {
			sides[k], cleared[k] = fd.Borders[k], f.clear[k]
		}
		switch {
		case sides[k].Width > 0:
			d.Borders[k] = sides[k]
		case cleared[k]:
			d.Borders[k] = sheet.Border{}
		}
	}
}

// area returns the cells of the area a of the table that holds the cell
// of the row r and the column c, or false when the area does not hold the
// cell. The stripes and the first and the last column apply when the
// table shows them.
func (t *table) area(st *tableStyle, a tableArea, r, c int) (sheet.Range, bool) {
	ref := t.ref
	top, bottom := ref.Row0+t.header, ref.Row1-t.totals
	header := t.header > 0 && r < top
	total := t.totals > 0 && r > bottom
	switch a {
	case areaWhole:
		return ref, true
	case areaColumnStripe1, areaColumnStripe2:
		if !t.colStripes || header || total {
			return sheet.Range{}, false
		}
		lo, hi, ok := stripe(c-ref.Col0, st.bands[areaColumnStripe1], st.bands[areaColumnStripe2], a == areaColumnStripe2)
		return sheet.Range{Row0: top, Col0: ref.Col0 + lo, Row1: bottom, Col1: min(ref.Col1, ref.Col0+hi)}, ok
	case areaRowStripe1, areaRowStripe2:
		if !t.rowStripes || header || total {
			return sheet.Range{}, false
		}
		lo, hi, ok := stripe(r-top, st.bands[areaRowStripe1], st.bands[areaRowStripe2], a == areaRowStripe2)
		return sheet.Range{Row0: top + lo, Col0: ref.Col0, Row1: min(bottom, top+hi), Col1: ref.Col1}, ok
	case areaLastColumn:
		return sheet.Range{Row0: ref.Row0, Col0: ref.Col1, Row1: ref.Row1, Col1: ref.Col1}, t.showLast && c == ref.Col1
	case areaFirstColumn:
		return sheet.Range{Row0: ref.Row0, Col0: ref.Col0, Row1: ref.Row1, Col1: ref.Col0}, t.showFirst && c == ref.Col0
	case areaHeaderRow:
		return sheet.Range{Row0: ref.Row0, Col0: ref.Col0, Row1: top - 1, Col1: ref.Col1}, header
	case areaTotalRow:
		return sheet.Range{Row0: bottom + 1, Col0: ref.Col0, Row1: ref.Row1, Col1: ref.Col1}, total
	case areaFirstHeaderCell:
		return cellRange(r, c), header && r == ref.Row0 && c == ref.Col0 && t.showFirst
	case areaLastHeaderCell:
		return cellRange(r, c), header && r == ref.Row0 && c == ref.Col1 && t.showLast
	case areaFirstTotalCell:
		return cellRange(r, c), total && r == ref.Row1 && c == ref.Col0 && t.showFirst
	case areaLastTotalCell:
		return cellRange(r, c), total && r == ref.Row1 && c == ref.Col1 && t.showLast
	}
	return sheet.Range{}, false
}

// cellRange returns the range of one cell.
func cellRange(r, c int) sheet.Range {
	return sheet.Range{Row0: r, Col0: c, Row1: r, Col1: c}
}

// stripe returns the first and the last index of the stripe that holds
// the index i of the body of a table, whose first stripes are n1 rows or
// columns and whose second stripes are n2. It reports whether that stripe
// is a second stripe when second is set, or a first stripe when it is not.
func stripe(i, n1, n2 int, second bool) (int, int, bool) {
	lo := i - i%(n1+n2)
	if i-lo < n1 {
		return lo, lo + n1 - 1, !second
	}
	return lo + n1, lo + n1 + n2 - 1, second
}

// tableCellStyle returns the index of the style base with the format d of
// a table, which it adds to the styles of the cells once.
func (b *book) tableCellStyle(base int, d sheet.Diff) int {
	s := b.styles
	if base < 0 || base >= len(s.cells) || d == (sheet.Diff{}) {
		return base
	}
	key := tableStyleKey{base, d}
	if j, ok := b.tableCells[key]; ok {
		return j
	}
	st := s.cells[base]
	def := s.cells[0].Font
	f := &st.Font
	if d.Color.A != 0 && (f.Color.A == 0 || f.Color == def.Color) {
		f.Color = d.Color
	}
	if d.Bold != sheet.Keep && f.Bold == def.Bold {
		f.Bold = d.Bold == sheet.On
	}
	if d.Italic != sheet.Keep && f.Italic == def.Italic {
		f.Italic = d.Italic == sheet.On
	}
	if d.Strike != sheet.Keep && f.Strike == def.Strike {
		f.Strike = d.Strike == sheet.On
	}
	if d.Underline != 0 && f.Underline == def.Underline {
		f.Underline = max(0, d.Underline)
	}
	if st.Fill.A == 0 {
		st.Fill = d.Fill
	}
	for k, side := range d.Borders {
		if st.Borders[k].Width == 0 {
			st.Borders[k] = side
		}
	}
	s.cells = append(s.cells, st)
	s.formats = append(s.formats, s.format(base))
	if base < len(s.codes) {
		s.codes = append(s.codes, s.codes[base])
	}
	if b.tableCells == nil {
		b.tableCells = make(map[tableStyleKey]int)
	}
	b.tableCells[key] = len(s.cells) - 1
	return len(s.cells) - 1
}
