package xlsx

import (
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/sheet"
)

// This file draws the pivot tables of a worksheet (ECMA-376 Part 1, 18.10)
// with their pivot table styles. The worksheet holds the cells that Excel
// computed, and the pivot table gives them the formats of its style, such
// as PivotStyleLight16: the whole table, the header rows, the row of the
// grand totals, the stripes, the first column, the subheadings and the
// subtotals of the rows, the subtotals of the columns, the blank rows and
// the page fields. The package does not format the subheadings of the
// columns.

// pivotAreas are the areas of a pivot table style in the order in which
// Excel applies their formats (ECMA-376 Part 1, 18.8.41): the format of a
// later area wins. A pivot table has no last column of a table: the grand
// totals of its columns have no area of their own in the styles of Excel.
var pivotAreas = [...]tableArea{
	areaWhole,
	areaPageFieldLabels,
	areaPageFieldValues,
	areaColumnStripe1,
	areaColumnStripe2,
	areaRowStripe1,
	areaRowStripe2,
	areaFirstColumn,
	areaHeaderRow,
	areaFirstHeaderCell,
	areaFirstSubtotalColumn,
	areaSecondSubtotalColumn,
	areaThirdSubtotalColumn,
	areaBlankRow,
	areaFirstSubtotalRow,
	areaSecondSubtotalRow,
	areaThirdSubtotalRow,
	areaFirstRowSubheading,
	areaSecondRowSubheading,
	areaThirdRowSubheading,
	areaTotalRow,
}

// pivotKind is the kind of a row or a column of the body of a pivot table.
type pivotKind uint8

// The kinds of the rows and the columns of a pivot table.
const (
	// the zero kind is an item of the data
	_ pivotKind = iota
	// pivotSubheading is an item that has the items of the next field
	// below it, on rows of their own
	pivotSubheading
	pivotSubtotal
	pivotBlank
	pivotGrand
)

// pivotItem is a row or a column of the body of a pivot table: its kind,
// and the level of its field, from 0.
type pivotItem struct {
	kind  pivotKind
	level int
}

// pivot is a pivot table of a worksheet.
type pivot struct {
	// ref is the range of the table, without its page fields. The rows
	// from head and the columns from data are the body of the table.
	ref        sheet.Range
	head, data int
	// rows and cols are the rows and the columns of the body, from head
	// and from data.
	rows, cols []pivotItem
	// pages is the first row of the page fields, and npages the number of
	// their rows, in the first two columns of the table.
	pages, npages int
	// the areas of the style that apply (pivotTableStyleInfo)
	rowHeaders, colHeaders, rowStripes, colStripes bool
}

// maxPivotTables bounds the pivot tables of a worksheet.
const maxPivotTables = 256

// applyPivotTables gives the cells of each pivot table of the worksheet
// part the formats of its style. The rows of sh must be sorted.
func (b *book) applyPivotTables(sh *sheet.Sheet, part string) {
	// sheetRel reads the relationships of the part
	b.sheetRel(part, "")
	n := 0
	added := false
	for _, r := range b.partRels[part] {
		if r.External || !r.TypeIs("pivotTable") {
			continue
		}
		if n++; n > maxPivotTables {
			break
		}
		doc, err := b.parsePart(r.Target)
		if err != nil {
			continue
		}
		root := doc.RootElement()
		info, ok := child(root, "pivotTableStyleInfo")
		if !ok {
			continue
		}
		st := b.styles.tableStyle(attr(info, "name"))
		if st == nil {
			continue
		}
		p, ok := readPivot(root, info)
		if !ok {
			continue
		}
		ref := p.ref
		if p.npages > 0 {
			ref.Row0 = p.pages
		}
		format := func(r, c int) sheet.Diff { return p.cellFormat(st, r, c) }
		if b.applyFormats(sh, ref, format) {
			added = true
		}
	}
	if added {
		sh.Sort()
	}
}

// readPivot reads the layout of the pivot table of the element
// pivotTableDefinition, with its style information info.
func readPivot(root, info roxmltree.Node) (*pivot, bool) {
	loc, ok := child(root, "location")
	if !ok {
		return nil, false
	}
	ref, ok := parseRange(attr(loc, "ref"))
	if !ok {
		return nil, false
	}
	p := &pivot{
		ref:        ref,
		head:       min(ref.Row0+max(0, integer(loc, "firstDataRow", 0)), ref.Row1+1),
		data:       min(ref.Col0+max(0, integer(loc, "firstDataCol", 0)), ref.Col1+1),
		rowHeaders: flag(info, "showRowHeaders", false),
		colHeaders: flag(info, "showColHeaders", false),
		rowStripes: flag(info, "showRowStripes", false),
		colStripes: flag(info, "showColStripes", false),
	}
	// a layout in outline or compact form puts each item on a row of its
	// own, and the items with items below them are subheadings
	outline := flag(root, "outline", false) || flag(root, "compact", true)
	if items, ok := child(root, "rowItems"); ok {
		p.rows = pivotItems(items, fieldCount(root, "rowFields"), outline, ref.Row1-p.head+1)
	}
	if items, ok := child(root, "colItems"); ok {
		p.cols = pivotItems(items, fieldCount(root, "colFields"), false, ref.Col1-p.data+1)
	}
	// the page fields are in one column of fields, above the table and a
	// blank row
	if pf, ok := child(root, "pageFields"); ok && integer(loc, "colPageCount", 1) <= 1 {
		n := 0
		for range children(pf, "pageField") {
			n++
		}
		if rows := integer(loc, "rowPageCount", n); rows == n && n > 0 && ref.Row0-n-1 >= 0 {
			p.pages, p.npages = ref.Row0-n-1, n
		}
	}
	return p, true
}

// fieldCount returns the number of the fields of the child name of root,
// such as rowFields.
func fieldCount(root roxmltree.Node, name string) int {
	n := 0
	if f, ok := child(root, name); ok {
		for range children(f, "field") {
			n++
		}
	}
	return n
}

// pivotItems reads the items of rowItems or colItems, at most limit. An item
// of a field before the last field is a subheading when the layout puts
// it on a row of its own.
func pivotItems(items roxmltree.Node, fields int, outline bool, limit int) []pivotItem {
	var out []pivotItem
	for i := range children(items, "i") {
		if len(out) >= limit {
			break
		}
		n := 0
		for range children(i, "x") {
			n++
		}
		it := pivotItem{level: max(0, integer(i, "r", 0)+n-1)}
		switch attr(i, "t") {
		case "", "data":
			if outline && it.level < fields-1 {
				it.kind = pivotSubheading
			}
		case "grand":
			it.kind = pivotGrand
		case "blank":
			it.kind = pivotBlank
		default:
			it.kind = pivotSubtotal
		}
		out = append(out, it)
	}
	return out
}

// item returns the item of the index i of items, or false.
func item(items []pivotItem, i int) (pivotItem, bool) {
	if i < 0 || i >= len(items) {
		return pivotItem{}, false
	}
	return items[i], true
}

// cellFormat returns the format that the pivot table style st gives to the
// cell of the row r and the column c.
func (p *pivot) cellFormat(st *tableStyle, r, c int) sheet.Diff {
	var d sheet.Diff
	for _, a := range pivotAreas {
		f := st.formats[a]
		if f == nil {
			continue
		}
		if area, ok := p.area(st, a, r, c); ok {
			f.apply(&d, area, r, c)
		}
	}
	return d
}

// area returns the cells of the area a of the pivot table that holds the
// cell of the row r and the column c, or false when the area does not hold
// the cell.
func (p *pivot) area(st *tableStyle, a tableArea, r, c int) (sheet.Range, bool) {
	ref := p.ref
	if r < ref.Row0 || r > ref.Row1 {
		// the page fields
		if r < p.pages || r >= p.pages+p.npages {
			return sheet.Range{}, false
		}
		switch {
		case a == areaPageFieldLabels && c == ref.Col0, a == areaPageFieldValues && c == ref.Col0+1:
			return cellRange(r, c), true
		}
		return sheet.Range{}, false
	}
	// the body ends before the row of the grand totals
	last := ref.Row1
	if it, ok := item(p.rows, len(p.rows)-1); ok && it.kind == pivotGrand && p.head+len(p.rows)-1 == ref.Row1 {
		last--
	}
	row, inRows := item(p.rows, r-p.head)
	col, inCols := item(p.cols, c-p.data)
	body := r >= p.head && r <= last
	whole := sheet.Range{Row0: r, Col0: ref.Col0, Row1: r, Col1: ref.Col1}
	switch a {
	case areaWhole:
		return ref, true
	case areaColumnStripe1, areaColumnStripe2:
		if !p.colStripes || !body || c < p.data {
			return sheet.Range{}, false
		}
		lo, hi, ok := stripe(c-p.data, st.bands[areaColumnStripe1], st.bands[areaColumnStripe2], a == areaColumnStripe2)
		return sheet.Range{Row0: p.head, Col0: p.data + lo, Row1: last, Col1: min(ref.Col1, p.data+hi)}, ok
	case areaRowStripe1, areaRowStripe2:
		if !p.rowStripes || !body {
			return sheet.Range{}, false
		}
		lo, hi, ok := stripe(r-p.head, st.bands[areaRowStripe1], st.bands[areaRowStripe2], a == areaRowStripe2)
		return sheet.Range{Row0: p.head + lo, Col0: ref.Col0, Row1: min(last, p.head+hi), Col1: ref.Col1}, ok
	case areaFirstColumn:
		return sheet.Range{Row0: p.head, Col0: ref.Col0, Row1: ref.Row1, Col1: p.data - 1}, p.rowHeaders && r >= p.head && c < p.data
	case areaHeaderRow:
		return sheet.Range{Row0: ref.Row0, Col0: ref.Col0, Row1: p.head - 1, Col1: ref.Col1}, p.colHeaders && r < p.head
	case areaFirstHeaderCell:
		ok := p.colHeaders && p.rowHeaders && r < p.head && c < p.data
		return sheet.Range{Row0: ref.Row0, Col0: ref.Col0, Row1: p.head - 1, Col1: p.data - 1}, ok
	case areaFirstSubtotalColumn, areaSecondSubtotalColumn, areaThirdSubtotalColumn:
		ok := r >= p.head && inCols && col.kind == pivotSubtotal && levelArea(areaFirstSubtotalColumn, col.level) == a
		return sheet.Range{Row0: p.head, Col0: c, Row1: ref.Row1, Col1: c}, ok
	case areaBlankRow:
		return whole, inRows && row.kind == pivotBlank
	case areaFirstSubtotalRow, areaSecondSubtotalRow, areaThirdSubtotalRow:
		return whole, inRows && row.kind == pivotSubtotal && levelArea(areaFirstSubtotalRow, row.level) == a
	case areaFirstRowSubheading, areaSecondRowSubheading, areaThirdRowSubheading:
		ok := p.rowHeaders && inRows && row.kind == pivotSubheading && levelArea(areaFirstRowSubheading, row.level) == a
		return whole, ok
	case areaTotalRow:
		return whole, inRows && row.kind == pivotGrand
	}
	return sheet.Range{}, false
}

// levelArea returns the area of the level of a field, from the area of
// the first level: the third level holds the levels after it too.
func levelArea(first tableArea, level int) tableArea {
	return first + tableArea(min(level, 2))
}
