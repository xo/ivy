package docx

import (
	"math"
	"strconv"

	"github.com/xo/okage/roxmltree"
)

// maxGridColumns bounds the columns of a table.
const maxGridColumns = 1024

// tableCell is a cell of a table, w:tc.
type tableCell struct {
	node roxmltree.Node
	tc   props
	// col is the first column of the grid of the cell, and span the number
	// of its columns.
	col, span int
	// rowSpan is the number of rows of a cell that w:vMerge merges, or 0 for
	// a cell that a cell above covers.
	rowSpan int
}

// tableRow is a row of a table, w:tr.
type tableRow struct {
	tr props
	// ex holds the table properties of w:tblPrEx, which the row has in
	// place of those of the table, such as its borders and its cell
	// margins.
	ex     props
	cells  []*tableCell
	header bool
}

// rowsOf returns the rows of a table, with those in a content control or a
// change.
func (c *converter) rowsOf(n roxmltree.Node, out []roxmltree.Node, depth int) []roxmltree.Node {
	if depth > 4 {
		return out
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "tr":
			out = append(out, e)
		case "sdt":
			if content, ok := child(e, "sdtContent"); ok {
				out = c.rowsOf(content, out, depth+1)
			}
		case "customXml", "ins", "moveTo":
			out = c.rowsOf(e, out, depth+1)
		}
	}
	return out
}

// cellsOf returns the cells of a row, with those in a content control.
func cellsOf(n roxmltree.Node, out []roxmltree.Node, depth int) []roxmltree.Node {
	if depth > 4 {
		return out
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "tc":
			out = append(out, e)
		case "sdt":
			if content, ok := child(e, "sdtContent"); ok {
				out = cellsOf(content, out, depth+1)
			}
		case "customXml":
			out = cellsOf(e, out, depth+1)
		}
	}
	return out
}

// anchorsTable reports whether the table t of the body floats at a position
// from the text, its w:tblpPr with vertAnchor text, in a section of one
// column. Word places such a table from the top of the paragraph after it,
// also when more than one such table comes before that paragraph, as the
// two tables of tdf97090.docx of LibreOffice show.
func (c *converter) anchorsTable(t roxmltree.Node) bool {
	if c.anchoring || c.margin != "" || c.nested > 0 || c.sections[c.section].cols > 1 || !inMainBody(t) {
		return false
	}
	pr, ok := child(t, "tblPr")
	if !ok {
		return false
	}
	pp, ok := child(pr, "tblpPr")
	return ok && attrOf(pp, "vertAnchor") == "text"
}

// inMainBody reports whether the block n is in the body of the document,
// also in a content control or a change of the body.
func inMainBody(n roxmltree.Node) bool {
	for range 8 {
		parent, ok := n.ParentElement()
		if !ok {
			return false
		}
		switch parent.TagName().Name() {
		case "body":
			return true
		case "sdt", "sdtContent", "customXml", "ins", "moveTo":
			n = parent
		default:
			return false
		}
	}
	return false
}

// writeAnchored writes the floating tables that wait for a paragraph, in
// the flow before the paragraph. A table of the body that does not float
// ends the wait, and so does the end of a section.
func (c *converter) writeAnchored() {
	tables := c.anchored
	c.anchored = nil
	c.anchoring = true
	defer func() { c.anchoring = false }()
	for _, t := range tables {
		c.table(t)
	}
}

// table converts a w:tbl element.
func (c *converter) table(t roxmltree.Node) {
	if !c.enter() {
		return
	}
	defer c.leave()
	if c.anchorsTable(t) {
		// A break that clears the floats in the paragraph after the table
		// clears it.
		c.anchored = append(c.anchored, t)
		c.floatSeq = c.paraSeq
		return
	}
	if len(c.anchored) > 0 && !c.anchoring && inMainBody(t) {
		c.writeAnchored()
	}
	direct := props{}
	if pr, ok := child(t, "tblPr"); ok {
		direct = parseTblPr(pr)
	}
	st := c.styles.get(direct["tblStyle"], "table")
	if st == nil {
		st = &style{ppr: props{}, rpr: props{}, tbl: props{}, tc: props{}}
	}
	tp := st.tbl.over(direct)
	if c.styles.defaults["table"] == "" {
		// Without a default table style, such as in a document without
		// styles.xml, Word gives the cells no margins. The default style
		// gives them 108 twips at the left and the right, also when it
		// has no w:tblCellMar, as the c183 probe of round 31 shows.
		tp = props{"mar.left": "0", "mar.right": "0"}.over(tp)
	}
	if _, ok := tp["look.firstRow"]; !ok {
		tp = tp.over(props{"look.firstRow": "1", "look.firstColumn": "1", "look.noVBand": "1"})
	}
	var grid []float64
	if g, ok := child(t, "tblGrid"); ok {
		for col := range g.Children() {
			if col.IsElement() && col.TagName().Name() == "gridCol" && len(grid) < maxGridColumns {
				grid = append(grid, max(number(attrOf(col, "w"), 0)/20, 0))
			}
		}
	}
	rows := c.readRows(t, &grid)
	if len(rows) == 0 {
		return
	}
	cols := len(grid)

	var s css
	total := 0.0
	for _, w := range grid {
		total += w
	}
	switch w := tp.num("tblW", 0); {
	case tp["tblW.type"] == "pct" && w > 0:
		s.set("width", num(min(w/50, 100))+"%")
	case tp["tblW.type"] == "dxa" && w > 0:
		s.set("width", pt(w/20))
	case total > 0:
		s.set("width", pt(total))
	}
	if total > 0 {
		s.set("table-layout", "fixed")
	}
	// The columns of a table of w:bidiVisual run from right to left, and
	// its cells keep their own direction (libreoffice/docx/table-rtl.docx)
	rtl := tp.on("bidiVisual")
	if rtl {
		s.set("direction", "rtl")
	}
	floats := c.floatTable(&s, t, tp, total)
	if v, ok := hexColor(tp["shd"]); ok {
		s.set("background-color", v)
	}
	if !floats {
		if starts := rowRuns(tp, rows); starts != nil {
			c.tableRuns(st, tp, rows, grid, starts, s.String(), rtl, c.tableRoom(t, tp, total), c.columnRoom(t, tp, total))
			c.markFloat(t)
			return
		}
		c.alignTable(&s, tp, rtl, c.tableRoom(t, tp, total), c.columnRoom(t, tp, total))
	}
	if c.keepsWithNext(rows[len(rows)-1]) {
		s.set("break-after", "avoid")
	}
	c.w.WriteString(`<table` + pick(rtl, ` class="rtl"`, "") + ` style="` + attrText(s.String()) + `">`)
	if total > 0 {
		c.w.WriteString("<colgroup>")
		for _, w := range grid {
			c.w.WriteString(`<col style="width: ` + pt(w) + `"/>`)
		}
		c.w.WriteString("</colgroup>")
	}
	inHead := rows[0].header && c.headFits(rows)
	// Header rows that do not fit on a page do not repeat, but Word keeps
	// them together: it starts them on the next page when they do not fit
	// below the text before the table, and breaks them only on a page that
	// cannot hold them (tdf88496.docx of LibreOffice)
	inGroup := rows[0].header && !inHead
	switch {
	case inHead:
		c.w.WriteString("<thead>")
	case inGroup:
		c.w.WriteString(`<tbody style="break-inside: avoid">`)
	default:
		c.w.WriteString("<tbody>")
	}
	for r, row := range rows {
		if c.check() != nil {
			return
		}
		if (inHead || inGroup) && !row.header {
			c.w.WriteString(pick(inHead, "</thead><tbody>", "</tbody><tbody>"))
			inHead, inGroup = false, false
		}
		c.row(st, tp, rows, r, cols)
	}
	if inHead {
		c.w.WriteString("</thead></table>")
	} else {
		c.w.WriteString("</tbody></table>")
	}
	c.markFloat(t)
}

// markFloat marks the place of the table t for the paragraphs after it,
// when the table has a w:tblpPr. Word floats the table, also at a
// position from its paragraph, where ivy keeps it in the flow.
func (c *converter) markFloat(t roxmltree.Node) {
	if pr, ok := child(t, "tblPr"); ok {
		if _, ok := child(pr, "tblpPr"); ok {
			c.floatSeq = c.paraSeq
		}
	}
}

// rowAlign returns the alignment of the row of a table of the properties
// tp, from the w:jc of the table or of the w:tblPrEx of the row: left,
// center or right.
func rowAlign(tp props, row *tableRow) string {
	switch v := tp.over(row.ex)["jc"]; v {
	case "center":
		return v
	case "right", "end":
		return "right"
	}
	return "left"
}

// rowRuns returns the first row of each run of rows of the same alignment
// of a table of the properties tp, when the w:tblPrEx of its rows give
// them more than one alignment, or nil. Word aligns each row by itself,
// with the columns of w:gridBefore and w:gridAfter, as the rows Diary
// Dates of page 2 of
// libreoffice/docx/tdf104061-table-section-columns.docx and tables of
// Word 2024 on the Windows VM show. A run does not start inside the rows
// of a cell that spans more rows, and a table with header rows has one
// run.
func rowRuns(tp props, rows []*tableRow) []int {
	starts := []int{0}
	end := 0
	for r, row := range rows {
		if row.header {
			return nil
		}
		if r > 0 && end <= r && rowAlign(tp, row) != rowAlign(tp, rows[r-1]) {
			starts = append(starts, r)
		}
		for _, cell := range row.cells {
			if cell.rowSpan > 1 {
				end = max(end, r+cell.rowSpan)
			}
		}
	}
	if len(starts) == 1 {
		return nil
	}
	return starts
}

// tableRuns writes the rows of a table as one table for each run of rows
// of the same alignment, which starts at the rows of starts. base holds
// the declarations of the table without its alignment, and room and
// colRoom are those of alignTable. The last table keeps the table with
// the block after it, as table does.
func (c *converter) tableRuns(st *style, tp props, rows []*tableRow, grid []float64, starts []int, base string, rtl bool, room, colRoom float64) {
	total := 0.0
	for _, w := range grid {
		total += w
	}
	for i, start := range starts {
		end := len(rows)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		var s css
		s.b.WriteString(base)
		c.alignTable(&s, tp.over(rows[start].ex), rtl, room, colRoom)
		if end == len(rows) && c.keepsWithNext(rows[end-1]) {
			s.set("break-after", "avoid")
		}
		c.w.WriteString(`<table` + pick(rtl, ` class="rtl"`, "") + ` style="` + attrText(s.String()) + `">`)
		if total > 0 {
			c.w.WriteString("<colgroup>")
			for _, w := range grid {
				c.w.WriteString(`<col style="width: ` + pt(w) + `"/>`)
			}
			c.w.WriteString("</colgroup>")
		}
		c.w.WriteString("<tbody>")
		for r := start; r < end; r++ {
			if c.check() != nil {
				return
			}
			c.row(st, tp, rows, r, len(grid))
		}
		c.w.WriteString("</tbody></table>")
	}
}

// keepsWithNext reports whether the first paragraph of each cell of the row
// has w:keepNext. Word then keeps the table on the page of the block after
// it, as on page 2 of poi/docx/bug65649.docx, where the table joins a chain
// of such paragraphs that is longer than a page. The paragraphs after the
// first one do not count: the row of a heading 5 and a list moves with the
// paragraph after the table to page 3 of poi/docx/form-footnotes.docx.
func (c *converter) keepsWithNext(row *tableRow) bool {
	n := 0
	for _, cell := range row.cells {
		for p := range cell.node.Children() {
			if !p.IsElement() || p.TagName().Name() != "p" {
				continue
			}
			if !c.paraProps(p).on("keepNext") {
				return false
			}
			n++
			break
		}
	}
	return n > 0
}

// columnRoom returns the width of the column of the body less the width
// of the table t of the properties tp, whose grid is total points wide, as
// tableRoom, also in a section of columns, or NaN.
func (c *converter) columnRoom(t roxmltree.Node, tp props, total float64) float64 {
	if c.margin != "" || !inMainBody(t) || c.section >= len(c.sections) {
		return math.NaN()
	}
	w := total
	if tw := tp.num("tblW", 0); tp["tblW.type"] == "dxa" && tw > 0 {
		w = tw / 20
	}
	if tp["tblW.type"] == "pct" || !(w > 0) {
		return math.NaN()
	}
	return c.sections[c.section].columnWidth() - w
}

// tableRoom returns the width of the column of the body less the width of
// the table t of the properties tp, whose grid is total points wide, or NaN
// for a table in a cell, in a header or in a section of columns, or of a
// width in percent.
func (c *converter) tableRoom(t roxmltree.Node, tp props, total float64) float64 {
	if c.margin != "" || !inMainBody(t) || c.section >= len(c.sections) {
		return math.NaN()
	}
	sec := c.sections[c.section]
	w := total
	if tw := tp.num("tblW", 0); tp["tblW.type"] == "dxa" && tw > 0 {
		w = tw / 20
	}
	if sec.cols > 1 || tp["tblW.type"] == "pct" || !(w > 0) {
		return math.NaN()
	}
	return sec.width - sec.left - sec.right - sec.gutter - w
}

// alignTable sets the alignment of a table of the properties tp in its
// column. A table in the center that is wider than its column passes both
// sides of the column by the same width, as in Word, when colRoom, the
// width of the column less the width of the table, is known, and not NaN. The start of a table whose columns run from right to left, rtl,
// is at the right, and Word reads left and right of w:jc as start and end,
// as for a paragraph of w:bidi. Such a table at its start takes the margin
// at the left of room, the width of the column less the width of the
// table, so that it ends at the right of the column also when it is wider
// than the column, as in libreoffice/docx/table-rtl.docx. The margin is
// auto when room is NaN.
func (c *converter) alignTable(s *css, tp props, rtl bool, room, colRoom float64) {
	start, side := "margin-left", "mar.left"
	if rtl {
		start, side = "margin-right", "mar.right"
	}
	switch tp["jc"] {
	case "center":
		if colRoom < 0 {
			s.set("margin-left", pt(colRoom/2))
			break
		}
		s.set("margin-left", "auto")
		s.set("margin-right", "auto")
	case "right", "end":
		s.set(start, "auto")
	default:
		// Before Word 2013, the text of the first cell lines up with the
		// text around the table, so the table starts a cell margin to
		// the left. Word 2013 and later put the edge of the table at its
		// indent.
		outdent := 0.0
		if c.compatMode < 15 {
			outdent = tp.num(side, 108) / 20
		}
		ind := tp.num("tblInd", 0)/20 - outdent
		if tp["tblInd.type"] != "dxa" && tp["tblInd.type"] != "" {
			ind = -outdent
		}
		switch {
		case rtl && !math.IsNaN(room):
			s.set("margin-left", pt(room-ind))
		case rtl:
			s.set("margin-left", "auto")
			if ind != 0 {
				s.set("margin-right", pt(ind))
			}
		case ind != 0:
			s.set("margin-left", pt(ind))
		}
	}
}

// floatTable sets the declarations of the table t of the properties tp,
// whose grid is total points wide, when its w:tblpPr places it at a
// position from the margin or from the page, in the body of a section of
// one column, and reports whether it did (D60). The text wraps around the
// table. A table at a position from the text floats at that position from
// the flow before the paragraph after it, which is the top of that
// paragraph, see anchorsTable. A table with w:tblOverlap "never" moves down
// below the floats of the page that it covers. A table at a position from
// the margin or from the page breaks where it passes the bottom of the
// page area from the place of its anchor in the text, as Word breaks it
// (D102).
func (c *converter) floatTable(s *css, t roxmltree.Node, tp props, total float64) bool {
	pr, ok := child(t, "tblPr")
	if !ok || c.margin != "" {
		return false
	}
	pp, ok := child(pr, "tblpPr")
	if !ok {
		return false
	}
	sec := c.sections[c.section]
	y := number(attrOf(pp, "tblpY"), 0) / 20
	position := c.position(attrOf(pp, "vertAnchor"), attrOf(pp, "tblpYSpec"), y)
	if c.anchoring && attrOf(pp, "vertAnchor") == "text" {
		position = "line " + pt(min(max(y, -maxDrawingSize), maxDrawingSize))
	}
	if position == "" || sec.cols > 1 {
		return false
	}
	colWidth := sec.width - sec.left - sec.right - sec.gutter
	w := total
	if tw := tp.num("tblW", 0); tp["tblW.type"] == "dxa" && tw > 0 {
		w = tw / 20
	}
	x := anchorX(attrOf(pp, "horzAnchor"), attrOf(pp, "tblpXSpec"), number(attrOf(pp, "tblpX"), 0)/20, w, colWidth, sec)
	// Before Word 2013, the text of the cells lines up with the place of
	// the table, so the table starts a cell margin to the left, as a
	// table in the flow, as in libreoffice/docx/floattable-compat14.docx.
	// The text beside the table does not move with it: it starts
	// rightFromText after the place of the table and its width. Word 2013
	// and later put the edge of the table at its place, and so does Word
	// for a file that names no compatibility mode, such as the test files
	// float-t-*.docx. A table at the right ends a right cell margin past
	// its place, and a table in the center moves by half the difference
	// of the two margins, as tables of Word 2024 on the Windows VM show in
	// the modes 12 and 14, and the table of page 1 of
	// libreoffice/docx/tdf97090.docx.
	shift := 0.0
	if c.compatMode > 0 && c.compatMode < 15 {
		left, right := tp.num("mar.left", 108)/20, tp.num("mar.right", 108)/20
		switch attrOf(pp, "tblpXSpec") {
		case "right", "outside":
			x += right
		case "center":
			x -= (left - right) / 2
		default:
			shift = left
			x -= shift
		}
	}
	var dist [4]float64
	for i, name := range [...]string{"topFromText", "rightFromText", "bottomFromText", "leftFromText"} {
		dist[i] = min(max(number(attrOf(pp, name), 0)/20, 0), 720)
	}
	dist[1] += min(max(shift, 0), 720)
	pageFloatCSS(s, x, w, colWidth, dist, true, position)
	// The table keeps on its page the rows that fit below its anchor
	// (D102). In compatibility mode 14, Word keeps whole the row that
	// passes the bottom of the page area.
	floatBreak := "anchor"
	if c.compatMode == 14 {
		floatBreak = "anchor-overflow"
	}
	s.set("-ivy-float-break", floatBreak)
	if e, ok := child(pr, "tblOverlap"); ok && attrOf(e, "val") == "never" {
		s.set("-ivy-float-overlap", "avoid")
	}
	return true
}

// attrOf returns the attribute of n with the local name name.
func attrOf(n roxmltree.Node, name string) string {
	for a := range n.Attributes() {
		if a.Name() == name {
			return a.Value()
		}
	}
	return ""
}

// readRows reads the rows and the cells of a table, places each cell on the
// grid, and resolves the vertical merges. It widens the grid for a row
// with more columns.
func (c *converter) readRows(t roxmltree.Node, grid *[]float64) []*tableRow {
	var rows []*tableRow
	for _, tr := range c.rowsOf(t, nil, 0) {
		if len(rows) >= c.lim.MaxObjects {
			break
		}
		row := &tableRow{tr: props{}, ex: props{}}
		col := 0
		if ex, ok := child(tr, "tblPrEx"); ok {
			row.ex = parseTblPr(ex)
		}
		if pr, ok := child(tr, "trPr"); ok {
			for e := range pr.Children() {
				if !e.IsElement() {
					continue
				}
				switch e.TagName().Name() {
				case "trHeight":
					row.tr["height"] = attrOf(e, "val")
					row.tr["hRule"] = attrOf(e, "hRule")
				case "tblHeader":
					v := attrOf(e, "val")
					row.header = v == "" || v == "1" || v == "true" || v == "on"
				case "gridBefore":
					if v, err := strconv.Atoi(attrOf(e, "val")); err == nil && v > 0 {
						col = min(v, maxGridColumns)
					}
				case "cantSplit":
					row.tr["cantSplit"] = "1"
				}
			}
		}
		for _, tc := range cellsOf(tr, nil, 0) {
			cell := &tableCell{node: tc, tc: props{}, col: col, span: 1, rowSpan: 1}
			if pr, ok := child(tc, "tcPr"); ok {
				cell.tc = parseTcPr(pr)
			}
			if v, err := strconv.Atoi(cell.tc["gridSpan"]); err == nil && v > 1 {
				cell.span = min(v, maxGridColumns)
			}
			if cell.tc["hMerge"] == "continue" && len(row.cells) > 0 {
				row.cells[len(row.cells)-1].span += cell.span
				col += cell.span
				continue
			}
			col += cell.span
			if col > maxGridColumns {
				break
			}
			row.cells = append(row.cells, cell)
		}
		for len(*grid) < col {
			*grid = append(*grid, 0)
		}
		rows = append(rows, row)
	}
	// A cell with w:vMerge restart spans the cells with w:vMerge continue
	// below it, in the same column.
	for r, row := range rows {
		for _, cell := range row.cells {
			if cell.tc["vMerge"] == "continue" {
				if r > 0 && covered(rows[r-1], cell.col) {
					cell.rowSpan = 0
				}
				continue
			}
			if cell.tc["vMerge"] != "restart" {
				continue
			}
			for below := r + 1; below < len(rows); below++ {
				next := cellAt(rows[below], cell.col)
				if next == nil || next.tc["vMerge"] != "continue" {
					break
				}
				cell.rowSpan++
			}
		}
	}
	return rows
}

// cellAt returns the cell of a row that starts at the column col, or nil.
func cellAt(row *tableRow, col int) *tableCell {
	for _, cell := range row.cells {
		if cell.col == col {
			return cell
		}
	}
	return nil
}

// covered reports whether a row has a merged cell at the column col.
func covered(row *tableRow, col int) bool {
	cell := cellAt(row, col)
	return cell != nil && (cell.tc["vMerge"] == "restart" || cell.tc["vMerge"] == "continue")
}

// conditions returns the conditional parts of a table style that apply to
// the cell at the row r and the column col, in their order of priority,
// the last one first.
func conditions(tp props, rows []*tableRow, r, col, span, cols int) []string {
	var out []string
	look := func(name string) bool { return tp.on("look." + name) }
	first, last := look("firstRow"), look("lastRow")
	firstCol, lastCol := look("firstColumn"), look("lastColumn")
	// Word gives the format of the first row to each header row at the top
	// of the table, which repeats on each page, and the bands start after
	// them, as the 8 header rows of tdf88496.docx of LibreOffice show
	heads := 1
	for heads < len(rows) && rows[0].header && rows[heads].header {
		heads++
	}
	size := max(int(tp.num("tblStyleRowBandSize", 1)), 1)
	if !look("noVBand") {
		c := col
		if firstCol {
			c--
		}
		if c >= 0 {
			out = append(out, []string{"band1Vert", "band2Vert"}[(c/size)%2])
		}
	}
	if !look("noHBand") {
		i := r
		if first {
			i -= heads
		}
		if i >= 0 && (!last || r != len(rows)-1) {
			out = append(out, []string{"band1Horz", "band2Horz"}[(i/size)%2])
		}
	}
	if firstCol && col == 0 {
		out = append(out, "firstCol")
	}
	if lastCol && col+span == cols {
		out = append(out, "lastCol")
	}
	if first && r < heads {
		out = append(out, "firstRow")
	}
	if last && r == len(rows)-1 {
		out = append(out, "lastRow")
	}
	top, bottom := r == 0, r == len(rows)-1
	left, right := col == 0, col+span == cols
	switch {
	case top && left:
		out = append(out, "nwCell")
	case top && right:
		out = append(out, "neCell")
	case bottom && left:
		out = append(out, "swCell")
	case bottom && right:
		out = append(out, "seCell")
	}
	return out
}

// row converts row r of a table.
func (c *converter) row(st *style, tp props, rows []*tableRow, r, cols int) {
	row := rows[r]
	table := tp
	// The exceptions of the row replace the properties of the table.
	tp = tp.over(row.ex)
	var s css
	exact := 0.0
	if h := number(row.tr["height"], 0) / 20; h > 0 {
		if row.tr["hRule"] != "exact" {
			// Word gives a row of a least height the top and the bottom
			// margins and borders of its cells on top of that height.
			above, below := rowBorders(st, table, rows, r, cols)
			h += min(rowMargins(tp, row)+above+below, 1584)
			// Word gives the part of a split row on the next page the
			// whole height of the row too.
			s.set("-ivy-row-split", "height")
		} else {
			h = exactRowHeight(st, table, tp, rows, r, cols, h)
			exact = h
		}
		s.set("height", pt(h))
	}
	if row.tr["cantSplit"] != "" {
		s.set("break-inside", "avoid")
	}
	if r+1 < len(rows) && c.keepsWithNext(row) {
		// Word keeps the row on the page of the row after it, as the
		// row of a heading on page 2 of
		// tdf104061-table-section-columns.docx of LibreOffice.
		s.set("break-after", "avoid")
	}
	if s.b.Len() > 0 {
		c.w.WriteString(`<tr style="` + attrText(s.String()) + `">`)
	} else {
		c.w.WriteString("<tr>")
	}
	top, bottom := rowPadding(st, tp, rows, r, cols)
	next := 0
	for _, cell := range row.cells {
		if cell.col > next {
			// The columns of w:gridBefore, or of a gap in the row, hold
			// no cell, so that each cell is in its columns of the grid
			// (tdf104061-table-section-columns.docx of LibreOffice).
			c.w.WriteString(`<td colspan="` + strconv.Itoa(cell.col-next) + `"></td>`)
		}
		next = cell.col + cell.span
		if cell.rowSpan == 0 {
			continue
		}
		c.cell(st, tp, rows, r, cols, cell, exact, top, bottom)
	}
	c.w.WriteString("</tr>")
}

// exactRowHeight returns the height in the layout of row r of a table, of
// the exact height h in points, from the style st, the properties table of
// the table and the properties tp of the row. Word holds the top border
// and the top margin of the cells of the row in h, and adds the bottom
// margin of the cells below h. The border below the row belongs to the
// next row, and the border below the last row is added below it. Tables
// with exact rows in Word 2024 on the Windows VM show it: 6 rows of 36
// points with a bottom margin of 14.4 points are 50.4 points apart, and
// with a top margin, a top border or a border between the rows they are
// 36 points apart. The layout collapses the borders, and puts half of
// each border between two rows in each row, so the row takes half of the
// border below it and gives back half of the border above it.
func exactRowHeight(st *style, table, tp props, rows []*tableRow, r, cols int, h float64) float64 {
	bottom := 0.0
	for _, cell := range rows[r].cells {
		bottom = max(bottom, cell.tc.num("mar.bottom", tp.num("mar.bottom", 0))/20)
	}
	above, below := rowBorders(st, table, rows, r, cols)
	return min(max(h+min(bottom, 1584)+below-above, 0.05), 3168)
}

// rowMargins returns the sum of the largest top and the largest bottom
// margins of the cells of the row, in points, from the properties tp of
// the table and the properties of each cell, as every cell of a row takes
// them in Word (see rowPadding).
func rowMargins(tp props, row *tableRow) float64 {
	top, bottom := 0.0, 0.0
	for _, cell := range row.cells {
		top = max(top, cell.tc.num("mar.top", tp.num("mar.top", 0)))
		bottom = max(bottom, cell.tc.num("mar.bottom", tp.num("mar.bottom", 0)))
	}
	return min((top+bottom)/20, 1584)
}

// rowBorders returns half of the widest border above row r of a table and
// half of the widest border below it, in points, from the style st and the
// properties table of the table. A row of a least height in Word holds
// that height between the borders, as on page 1 of
// poi/docx/form-footnotes.docx. The layout collapses the borders of the
// cells, and puts half of each border between two rows in each row.
func rowBorders(st *style, table props, rows []*tableRow, r, cols int) (above, below float64) {
	// edge returns the widest border at the top or at the bottom, by
	// side, of the cells of row i that start or end in that row.
	edge := func(i int, side string) float64 {
		if i < 0 || i >= len(rows) {
			return 0
		}
		tp := table.over(rows[i].ex)
		w := 0.0
		for _, cell := range rows[i].cells {
			if cell.rowSpan == 0 || side == "bottom" && cell.rowSpan > 1 {
				continue
			}
			_, tc := cellProps(st, tp, rows, i, cols, cell)
			v, _ := borderLine(cellBorders(tp, tc, rows, i, cols, cell)[side])
			w = max(w, v)
		}
		return w
	}
	top := max(edge(r, "top"), edge(r-1, "bottom"))
	bottom := max(edge(r, "bottom"), edge(r+1, "top"))
	return top / 2, bottom / 2
}

// cellProps returns the style of the text of a cell of row r of a table,
// and the properties of the cell, with the conditional formatting of the
// style st of the table.
func cellProps(st *style, tp props, rows []*tableRow, r, cols int, cell *tableCell) (*cellStyle, props) {
	cs := &cellStyle{ppr: st.ppr, rpr: st.rpr}
	tc := st.tc
	for _, name := range conditions(tp, rows, r, cell.col, cell.span, cols) {
		if cond, ok := st.conds[name]; ok {
			cs.ppr = cs.ppr.over(cond.ppr)
			cs.rpr = cs.rpr.over(cond.rpr)
			tc = tc.over(cond.tc)
		}
	}
	return cs, tc.over(cell.tc)
}

// cellBorders returns the borders of a cell of row r of a table by side,
// from the properties tp of the table and the properties tc of the cell.
func cellBorders(tp, tc props, rows []*tableRow, r, cols int, cell *tableCell) map[string]string {
	last := r+cell.rowSpan-1 >= len(rows)-1
	sides := map[string]string{
		"top":    pick(r == 0, tp["tbl.top"], tp["tbl.insideH"]),
		"bottom": pick(last, tp["tbl.bottom"], tp["tbl.insideH"]),
		"left":   pick(cell.col == 0, tp["tbl.left"], tp["tbl.insideV"]),
		"right":  pick(cell.col+cell.span >= cols, tp["tbl.right"], tp["tbl.insideV"]),
	}
	for side := range sides {
		if o, ok := tc["tc."+side]; ok {
			sides[side] = o
		}
	}
	return sides
}

// rowPadding returns the largest top margin of the cells that start in
// row r of a table, and the largest bottom margin of the cells that start
// and end in it, in twips. Word puts the text of every cell of a row below
// the largest top margin of the row, as on page 1 of
// libreoffice/doc/tdf91632-layout-in-cell-d.doc, where only the left cell
// has a top margin. Word 2024 on the Windows VM keeps the largest bottom
// margin of the row below the text of every cell too: the text of a cell
// aligned to the bottom ends above the bottom margin of the cell beside
// it, and a row is as high as its highest text and that margin.
func rowPadding(st *style, tp props, rows []*tableRow, r, cols int) (top, bottom float64) {
	for _, cell := range rows[r].cells {
		if cell.rowSpan == 0 {
			continue
		}
		_, tc := cellProps(st, tp, rows, r, cols, cell)
		top = max(top, tc.num("mar.top", tp.num("mar.top", 0)))
		if cell.rowSpan == 1 {
			bottom = max(bottom, tc.num("mar.bottom", tp.num("mar.bottom", 0)))
		}
	}
	return top, bottom
}

// cell converts a cell of row r of a table. exact is the height of a row
// of an exact height in the layout, or 0. top and bottom are the largest
// top and bottom margins of the cells of the row, in twips, which every
// cell takes. A cell that spans more rows keeps its own bottom margin.
func (c *converter) cell(st *style, tp props, rows []*tableRow, r, cols int, cell *tableCell, exact, top, bottom float64) {
	cs, tc := cellProps(st, tp, rows, r, cols, cell)
	var s css
	sides := cellBorders(tp, tc, rows, r, cols, cell)
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		if b, _ := border(sides[side]); b != "" {
			s.set("border-"+side, b)
			if lines := borderLines(sides[side]); lines != "" {
				s.set("-ivy-border-"+side+"-lines", lines)
			}
		}
	}
	// Word draws the bottom border of a cell in its bottom margin when the
	// cell below has no top border, and the border adds to the height of
	// the row only by the part that is wider than the margin, as the c190
	// probes of round 32 show. The layout adds the whole border, so the
	// padding gives it back. The bottom border of the last row adds its
	// whole width.
	inMargin := 0.0
	if w, _ := borderLine(sides["bottom"]); w > 0 && exact == 0 && cell.rowSpan == 1 && r+1 < len(rows) {
		for _, below := range rows[r+1].cells {
			if below.col != cell.col || below.rowSpan == 0 {
				continue
			}
			_, btc := cellProps(st, tp, rows, r+1, cols, below)
			if top, _ := borderLine(cellBorders(tp, btc, rows, r+1, cols, below)["top"]); top == 0 {
				inMargin = w
			}
			break
		}
	}
	pad := 0.0
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		def := 0.0
		if side == "left" || side == "right" {
			def = 108
		}
		m := tp.num("mar."+side, def)
		m = tc.num("mar."+side, m)
		switch {
		case side == "top":
			m = max(m, top)
		case side == "bottom" && cell.rowSpan == 1:
			m = max(max(m, bottom)-inMargin*20, 0)
		}
		if m > 0 {
			s.set("padding-"+side, pt(m/20))
			if side == "top" || side == "bottom" {
				pad += m / 20
			}
		}
	}
	// Word cuts the content of a cell at the bottom of a row of an exact
	// height, as the empty paragraphs of 15 points in the rows of
	// poi/docx/stress001.docx show. exact is the height of the row in the
	// layout, which holds the margins and the borders of the cell, see
	// exactRowHeight.
	// Word turns the text of a cell of the text direction btLr or tbRl
	// (ECMA-376 Part 1, 17.4.72).
	turn := map[string]string{"btLr": "left", "tbRl": "right", "tbRlV": "right", "tb": "right", "tbV": "right"}[tc["textDirection"]]
	if turn != "" {
		s.set("-ivy-text-turn", turn)
	}
	clip := ""
	if exact > 0 && cell.rowSpan == 1 && turn == "" {
		bt, _ := borderLine(sides["top"])
		bb, _ := borderLine(sides["bottom"])
		clip = pt(max(exact-pad-(bt+bb)/2, 0))
	}
	autoColor := c.autoColor
	defer func() { c.autoColor = autoColor }()
	if v, ok := hexColor(tc["shd"]); ok {
		s.set("background-color", v)
		c.autoColor = pick(dark(tc["shd"]), "#ffffff", "")
	}
	if tp["tblLayout"] == "fixed" {
		s.set("overflow-wrap", "break-word")
	}
	switch tc["vAlign"] {
	case "center":
		s.set("vertical-align", "middle")
	case "bottom":
		s.set("vertical-align", "bottom")
	}
	c.w.WriteString(`<td`)
	if cell.span > 1 {
		c.w.WriteString(` colspan="` + strconv.Itoa(cell.span) + `"`)
	}
	if cell.rowSpan > 1 {
		c.w.WriteString(` rowspan="` + strconv.Itoa(cell.rowSpan) + `"`)
	}
	c.w.WriteString(` style="` + attrText(s.String()) + `">`)
	if clip != "" {
		c.w.WriteString(`<div style="max-height: ` + clip + `; overflow: hidden">`)
	}
	mark := c.w.Len()
	c.blocks(cell.node, cs)
	if c.w.Len() == mark {
		c.w.WriteString("<p><br/></p>")
	}
	if clip != "" {
		c.w.WriteString("</div>")
	}
	c.w.WriteString("</td>")
}

// pick returns a if cond is true, else b.
func pick(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// minRowHeight is the height in points that headFits gives a row without
// a height of its own: one line of text of 12 points.
const minRowHeight = 13.8

// headFits reports whether the rows at the top of a table that repeat on
// each page fit in the page area of the section. Word and LibreOffice show
// rows that do not fit once, at the top of the table, where the layout
// leaves out a table head that does not fit on a page: the 8 tall rows of
// the head of tdf88496.docx of LibreOffice fill more than a page.
func (c *converter) headFits(rows []*tableRow) bool {
	if c.section >= len(c.sections) {
		return true
	}
	sec := c.sections[c.section]
	area := sec.height - sec.top - sec.bottom
	h := 0.0
	for _, row := range rows {
		if !row.header {
			break
		}
		h += max(number(row.tr["height"], 0)/20, minRowHeight)
	}
	return h < area
}
