package drawingml

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/svg"
)

// The limits of a table.
const (
	// maxTableCells is the number of cells of a table that the package
	// draws.
	maxTableCells = 1 << 14
	// maxSpan is the largest span of a cell.
	maxSpan = 1024
)

// The parts of a table style, in the order that they apply.
var tableParts = [...]string{"wholeTbl", "band1H", "band2H", "band1V", "band2V", "lastCol", "firstCol", "lastRow", "firstRow"}

// cellStyle is the style of a cell: its fill, its borders and the style of
// its text.
type cellStyle struct {
	fill Opt[Paint]
	// borders are the left, top, right and bottom borders.
	borders [4]Opt[Line]
	text    RunStyle
}

// rowParts and colParts are the parts of a table style that cover one row
// or one column of the table.
var (
	rowParts = map[string]bool{"band1H": true, "band2H": true, "lastRow": true, "firstRow": true}
	colParts = map[string]bool{"band1V": true, "band2V": true, "lastCol": true, "firstCol": true}
)

// tablePart is a part of a table style, such as a:firstRow.
type tablePart struct {
	fill Opt[Paint]
	// borders are the left, top, right, bottom, inside horizontal and
	// inside vertical borders.
	borders [6]Opt[Line]
	text    RunStyle
}

// tableFlags are the parts of the table style that a table uses, from
// a:tblPr.
type tableFlags struct {
	firstRow, lastRow, firstCol, lastCol, bandRow, bandCol bool
}

// TableStyles gives the table styles of a package, such as the a:tblStyle
// elements of ppt/tableStyles.xml, by their ID.
type TableStyles func(id string) (roxmltree.Node, bool)

// table draws a:tbl in the box of w by h points of the space m.
func (t *Tree) table(tbl roxmltree.Node, m okage.Transform, w, h float64, pics Pictures) {
	var cols []float64
	var flags tableFlags
	var parts map[string]*tablePart
	var tableFill Opt[Paint]
	var rtl bool
	if pr, ok := child(tbl, "tblPr"); ok {
		rtl, _ = boolAttr(pr, "rtl")
		flags.firstRow, _ = boolAttr(pr, "firstRow")
		flags.lastRow, _ = boolAttr(pr, "lastRow")
		flags.firstCol, _ = boolAttr(pr, "firstCol")
		flags.lastCol, _ = boolAttr(pr, "lastCol")
		flags.bandRow, _ = boolAttr(pr, "bandRow")
		flags.bandCol, _ = boolAttr(pr, "bandCol")
		if id, ok := child(pr, "tableStyleId"); ok && t.TableStyles != nil {
			if st, ok := t.TableStyles(strings.TrimSpace(nodeText(id))); ok {
				parts = t.tableStyle(st, pics)
			}
		} else if st, ok := child(pr, "tableStyle"); ok {
			parts = t.tableStyle(st, pics)
		}
		if pt, ok := t.Colors.PaintIn(pr, pics); ok {
			tableFill.Set(pt)
		}
	}
	if g, ok := child(tbl, "tblGrid"); ok {
		for c := range g.Children() {
			if c.IsElement() && c.TagName().Name() == "gridCol" && len(cols) < maxSpan {
				cols = append(cols, max(emu(numberAttr(c, "w", 0)), 0))
			}
		}
	}
	var rows []roxmltree.Node
	for r := range tbl.Children() {
		if r.IsElement() && r.TagName().Name() == "tr" {
			rows = append(rows, r)
		}
	}
	if len(cols) == 0 || len(rows) == 0 {
		return
	}
	var list ListStyle
	if t.TableTextStyle != nil {
		if s := t.TableTextStyle(); s != nil {
			list = *s
		}
	} else if t.TextStyle != nil {
		if s := t.TextStyle(nil); s != nil {
			list = *s
		}
	}
	tab := &Table{Cols: cols, RTL: rtl}
	switch bg := parts["tblBg"]; {
	case tableFill.OK:
		tab.Fill = tableFill.V
	case bg != nil && bg.fill.OK:
		tab.Fill = bg.fill.V
	}
	cells := 0
	for ri, r := range rows {
		row := TableRow{Height: max(emu(numberAttr(r, "h", 0)), 0)}
		var tcs []roxmltree.Node
		for c := range r.Children() {
			if c.IsElement() && c.TagName().Name() == "tc" {
				tcs = append(tcs, c)
			}
		}
		for col, c := range tcs {
			if b, _ := boolAttr(c, "hMerge"); b {
				continue
			}
			if b, _ := boolAttr(c, "vMerge"); b {
				continue
			}
			cells++
			if cells > maxTableCells {
				break
			}
			// the borders of the table style at the edges of a cell that
			// spans rows or columns are those of its last row or column:
			// PowerPoint 2024 draws the right border of the table at a cell
			// of gridSpan="2" that ends in the last column
			// (libreoffice/pptx/tdf135843-inside-h.pptx)
			lastCol, lastRow := col, ri
			if v, ok := number(attr(c, "gridSpan", "")); ok && v > 1 {
				lastCol += min(int(min(v, maxSpan)), 1+mergedAfter(tcs[col+1:])) - 1
			}
			if v, ok := number(attr(c, "rowSpan", "")); ok && v > 1 {
				lastRow += int(min(v, maxSpan)) - 1
			}
			style := cellStyleAt(parts, flags, ri, col, lastRow, lastCol, len(rows), len(cols))
			cell := t.cell(c, &style, &list, pics)
			cell.ColSpan = min(cell.ColSpan, 1+mergedAfter(tcs[col+1:]))
			row.Cells = append(row.Cells, cell)
		}
		// PowerPoint draws the columns that a row has no a:tc for as white
		// cells with black borders of 1 pixel, over the borders of 0.96
		// points of the cells next to them (page 8 of
		// poi/pptx/libre-office-100610-0.pptx). A border of 1 point wins
		// over them in the collapsed borders of the layout.
		for range max(len(cols)-len(tcs), 0) {
			cells++
			if cells > maxTableCells {
				break
			}
			black := &Line{Paint: Solid(Black), Width: 1}
			row.Cells = append(row.Cells, TableCell{ColSpan: 1, RowSpan: 1, Fill: Solid(White), Borders: [4]*Line{black, black, black, black}})
		}
		tab.Rows = append(tab.Rows, row)
	}
	t.Scene.AddTable(tab, w, h, m, t.Colors.Theme)
}

// mergedAfter returns the number of cells of tcs, from the first, that
// a:tc merges into the cell before them with hMerge. A cell spans only the
// columns of those cells: PowerPoint draws the cell "Vermelho" of
// gridSpan="3" in one column on page 8 of poi/pptx/libre-office-100610-0.pptx,
// where the row has no merged cells after it.
func mergedAfter(tcs []roxmltree.Node) int {
	n := 0
	for _, c := range tcs {
		if b, _ := boolAttr(c, "hMerge"); !b {
			break
		}
		n++
	}
	return n
}

// cellStyleAt returns the style of the cell in the row r and the column c
// of a table of rows by cols, from the parts of its table style. The cell
// ends in the row r2 and the column c2.
func cellStyleAt(parts map[string]*tablePart, f tableFlags, r, c, r2, c2, rows, cols int) cellStyle {
	var s cellStyle
	if parts == nil {
		return s
	}
	// the rows and the columns of the bands do not count the first row
	// and the first column
	br, bc := r, c
	if f.firstRow {
		br--
	}
	if f.firstCol {
		bc--
	}
	applies := map[string]bool{
		"wholeTbl": true,
		"band1H":   f.bandRow && br >= 0 && br%2 == 0,
		"band2H":   f.bandRow && br >= 0 && br%2 == 1,
		"band1V":   f.bandCol && bc >= 0 && bc%2 == 0,
		"band2V":   f.bandCol && bc >= 0 && bc%2 == 1,
		// a cell that spans into the last column or the last row takes
		// the fill, the text and the borders of a:lastCol or a:lastRow, as
		// PowerPoint 2024 draws a cell of gridSpan="2" that ends in the
		// last column
		"lastCol":  f.lastCol && c2 == cols-1,
		"firstCol": f.firstCol && c == 0,
		"lastRow":  f.lastRow && r2 == rows-1,
		"firstRow": f.firstRow && r == 0,
	}
	for _, name := range tableParts {
		p, ok := parts[name]
		if !ok || !applies[name] {
			continue
		}
		s.fill.over(p.fill)
		s.text.Over(&p.text)
		// a border of a part is an outside border at the edge of the part,
		// and an inside border between two of its cells. A part of a row,
		// such as a:lastRow, has its top and its bottom at each of its
		// cells, and a part of a column has its left and its right there:
		// PowerPoint 2024 draws the top of a:lastRow of "Medium Style 4"
		// 2 points wide, over the inside border of a:wholeTbl
		left, top, right, bottom := p.borders[0], p.borders[1], p.borders[2], p.borders[3]
		row, col := rowParts[name], colParts[name]
		if c > 0 && !col {
			left = p.borders[5]
		}
		if c2 < cols-1 && !col {
			right = p.borders[5]
		}
		if r > 0 && !row {
			top = p.borders[4]
		}
		if r2 < rows-1 && !row {
			bottom = p.borders[4]
		}
		s.borders[0].over(left)
		s.borders[1].over(top)
		s.borders[2].over(right)
		s.borders[3].over(bottom)
	}
	return s
}

// tableStyle reads a:tblStyle.
func (t *Tree) tableStyle(n roxmltree.Node, pics Pictures) map[string]*tablePart {
	parts := make(map[string]*tablePart)
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		p := &tablePart{}
		if e.TagName().Name() == "tblBg" {
			// the background of the table holds a fill or a reference to a
			// fill of the theme, as Themed Style 2 does
			t.cellPart(e, p, pics)
			parts["tblBg"] = p
			continue
		}
		for c := range e.Children() {
			if !c.IsElement() {
				continue
			}
			switch c.TagName().Name() {
			case "tcTxStyle":
				p.text = t.cellText(c)
			case "tcStyle":
				t.cellPart(c, p, pics)
			}
		}
		parts[e.TagName().Name()] = p
	}
	return parts
}

// cellText reads a:tcTxStyle.
func (t *Tree) cellText(n roxmltree.Node) RunStyle {
	var s RunStyle
	switch attr(n, "b", "") {
	case "on":
		s.Bold.Set(true)
	case "off":
		s.Bold.Set(false)
	}
	switch attr(n, "i", "") {
	case "on":
		s.Italic.Set(true)
	case "off":
		s.Italic.Set(false)
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "font":
			if l, ok := child(e, "latin"); ok {
				s.Latin.Set(attr(l, "typeface", ""))
			}
		case "fontRef":
			switch attr(e, "idx", "") {
			case "major":
				s.Latin.Set("+mj-lt")
			case "minor":
				s.Latin.Set("+mn-lt")
			}
			if v, ok := t.Colors.In(e); ok {
				s.Paint.Set(Solid(v))
			}
		default:
			if v, ok := t.Colors.Of(e); ok {
				s.Paint.Set(Solid(v))
			}
		}
	}
	return s
}

// cellPart reads a:tcStyle into the part p.
func (t *Tree) cellPart(n roxmltree.Node, p *tablePart, pics Pictures) {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "fill":
			if pt, ok := t.Colors.PaintIn(e, pics); ok {
				p.fill.Set(pt)
			}
		case "fillRef":
			idx := int(min(max(numberAttr(e, "idx", 0), 0), 2000))
			colors := t.Colors
			if v, ok := t.Colors.In(e); ok {
				colors = t.Colors.WithPlaceholder(v)
			}
			if f, ok := t.Colors.Theme.FillStyle(idx); ok {
				if pt, ok := colors.PaintOf(f, t.Colors.Theme.StylePictures()); ok {
					p.fill.Set(pt)
				}
			}
		case "tcBdr":
			for b := range e.Children() {
				if !b.IsElement() {
					continue
				}
				i := -1
				switch b.TagName().Name() {
				case "left":
					i = 0
				case "top":
					i = 1
				case "right":
					i = 2
				case "bottom":
					i = 3
				case "insideH":
					i = 4
				case "insideV":
					i = 5
				}
				if i < 0 {
					continue
				}
				if l, ok := t.borderLine(b, pics); ok {
					p.borders[i].Set(l)
				}
			}
		}
	}
}

// borderLine reads a border of a table style, which holds a:ln or a:lnRef.
func (t *Tree) borderLine(n roxmltree.Node, pics Pictures) (Line, bool) {
	if ln, ok := child(n, "ln"); ok {
		return t.Colors.ParseLine(ln, DefaultLine(), pics), true
	}
	if ref, ok := child(n, "lnRef"); ok {
		idx := int(min(max(numberAttr(ref, "idx", 0), 0), 2000))
		colors := t.Colors
		if v, ok := t.Colors.In(ref); ok {
			colors = t.Colors.WithPlaceholder(v)
		}
		if e, ok := t.Colors.Theme.LineStyle(idx); ok {
			return colors.ParseLine(e, DefaultLine(), pics), true
		}
	}
	return Line{}, false
}

// cell reads a:tc.
func (t *Tree) cell(c roxmltree.Node, style *cellStyle, list *ListStyle, pics Pictures) TableCell {
	cell := TableCell{
		ColSpan: 1,
		RowSpan: 1,
		Insets:  [4]float64{defaultInsetX, defaultInsetY, defaultInsetX, defaultInsetY},
		Anchor:  "t",
		Fill:    style.fill.Or(Paint{Kind: PaintNone}),
	}
	if v, ok := number(attr(c, "gridSpan", "")); ok && v > 1 {
		cell.ColSpan = int(min(v, maxSpan))
	}
	if v, ok := number(attr(c, "rowSpan", "")); ok && v > 1 {
		cell.RowSpan = int(min(v, maxSpan))
	}
	borders := style.borders
	if pr, ok := child(c, "tcPr"); ok {
		for i, name := range [...]string{"marL", "marT", "marR", "marB"} {
			if v, ok := number(attr(pr, name, "")); ok {
				cell.Insets[i] = min(max(emu(v), 0), 1000)
			}
		}
		cell.Anchor = attr(pr, "anchor", "t")
		cell.Vert = attr(pr, "vert", "horz")
		if pt, ok := t.Colors.PaintIn(pr, pics); ok {
			cell.Fill = pt
		}
		for i, name := range [...]string{"lnL", "lnT", "lnR", "lnB"} {
			if e, ok := child(pr, name); ok {
				base := borders[i].Or(DefaultLine())
				borders[i].Set(t.Colors.ParseLine(e, base, pics))
			}
		}
	}
	for i := range borders {
		if borders[i].OK {
			l := borders[i].V
			cell.Borders[i] = &l
		}
	}
	if body, ok := child(c, "txBody"); ok {
		run := style.text
		cell.Text = t.Colors.ParseTextBody(body, list, &run, BodyStyle{}, t.Fields)
		cell.Text.Word97Breaks = t.Word97Breaks
		cell.Text.LineBaselines = t.LineBaselines
		cell.Text.ResolvePictures(pics)
	}
	return cell
}

// Table is a table of cells with text, which a scene lays out as a table of
// HTML.
type Table struct {
	// Cols are the widths of the columns, in points.
	Cols []float64
	Rows []TableRow
	// Fill is the fill behind the cells.
	Fill Paint
	// RTL puts the first column on the right, as a:tblPr rtl does.
	RTL bool

	// fonts is TextBody.Fonts of the text of the cells, which a Scene
	// sets on a copy of the table.
	fonts *svg.FontDatabase
}

// TableRow is a row of a table.
type TableRow struct {
	// Height is the least height of the row, in points.
	Height float64
	Cells  []TableCell
}

// TableCell is a cell of a table.
type TableCell struct {
	// ColSpan and RowSpan are the columns and the rows that the cell
	// covers, from 1.
	ColSpan, RowSpan int
	Fill             Paint
	// Borders are the left, top, right and bottom borders, or nil.
	Borders [4]*Line
	// Insets are the left, top, right and bottom insets, in points.
	Insets [4]float64
	// Anchor is "t", "ctr" or "b".
	Anchor string
	// Vert is the direction of the text, as in BodyStyle. An empty value
	// is "horz".
	Vert string
	// Text is the text of the cell, or nil.
	Text *TextBody
}

// AddTable adds a table in the box of w by h points, with the transform m
// from the box onto the space of the scene. theme gives the fonts of the
// theme to the text, and can be nil.
func (s *Scene) AddTable(tab *Table, w, h float64, m okage.Transform, theme *Theme) {
	if len(tab.Cols) == 0 || len(tab.Rows) == 0 {
		return
	}
	cells := cellRects(tab)
	if tab.Fill.Visible() && (tab.Fill.Kind != PaintSolid || len(cells) > 0) {
		// PowerPoint draws a background of the table that is not one
		// color, such as the gradient of the fill of the theme of Themed
		// Style 1, over the whole grid, under the cells
		// (libreoffice/pptx/bnc480256.pptx). The document of the table
		// then has no background, so that it does not hide the cells that
		// are not one color either.
		var tw, th float64
		for _, c := range tab.Cols {
			tw += c
		}
		for _, r := range rowHeights(tab) {
			th += r
		}
		if r, ok := okage.RectFromXYWH(0, 0, float32(tw), float32(th)); ok {
			s.AddFigure(&Figure{Transform: m, W: tw, H: th, Paths: []Path{{Path: okage.PathFromRect(r)}}, Fill: tab.Fill})
		}
		bg := *tab
		bg.Fill = Paint{}
		tab = &bg
	}
	if len(cells) > 0 {
		// a cell that is not one color, such as a gradient or a picture,
		// draws its fill in its own box under the text, as LibreOffice and
		// PowerPoint draw it (libreoffice/odp/table-cell-fill.odp). The
		// document of the table then has no background for the cell.
		cp := *tab
		cp.Rows = slices.Clone(tab.Rows)
		cloned := make([]bool, len(cp.Rows))
		for _, c := range cells {
			row := &cp.Rows[c.row]
			if !cloned[c.row] {
				row.Cells = slices.Clone(row.Cells)
				cloned[c.row] = true
			}
			if r, ok := okage.RectFromXYWH(0, 0, float32(c.w), float32(c.h)); ok {
				s.AddFigure(&Figure{Transform: m.PreTranslate(float32(c.x), float32(c.y)), W: c.w, H: c.h, Paths: []Path{{Path: okage.PathFromRect(r)}}, Fill: row.Cells[c.cell].Fill})
			}
			row.Cells[c.cell].Fill = Paint{}
		}
		tab = &cp
	}
	withFonts := *tab
	withFonts.fonts = s.fontDB()
	doc, pageW, page := withFonts.html(w, h, theme)
	s.AddHTML(doc, pageW, page, m)
}

// cellBox is the box of a cell of a table whose fill is not one color: the
// index of its row and of the cell in the row, and its box in the grid.
type cellBox struct {
	row, cell  int
	x, y, w, h float64
}

// cellRects returns the boxes of the cells of tab whose fill is visible and
// is not one color, in the grid of the columns and of the heights of
// rowHeights. The columns go from the right when the table is RTL.
func cellRects(tab *Table) []cellBox {
	var list []cellBox
	heights := rowHeights(tab)
	var tableW float64
	for _, c := range tab.Cols {
		tableW += c
	}
	// busy holds, for each column, the first row that a cell above with a
	// span of rows leaves free, as in html
	busy := make([]int, len(tab.Cols))
	y := 0.0
	for ri, r := range tab.Rows {
		col := 0
		for ci := range r.Cells {
			c := &r.Cells[ci]
			for col < len(busy) && busy[col] > ri {
				col++
			}
			span := min(max(c.ColSpan, 1), len(busy)-min(col, len(busy)))
			rows := min(max(c.RowSpan, 1), len(tab.Rows)-ri)
			x, w := 0.0, 0.0
			for j := range col {
				x += tab.Cols[j]
			}
			for j := col; j < col+span; j++ {
				w += tab.Cols[j]
				busy[j] = ri + rows
			}
			col += span
			if !c.Fill.Visible() || c.Fill.Kind == PaintSolid {
				continue
			}
			h := 0.0
			for _, v := range heights[ri : ri+rows] {
				h += v
			}
			if tab.RTL {
				x = tableW - x - w
			}
			list = append(list, cellBox{row: ri, cell: ci, x: x, y: y, w: w, h: h})
		}
		y += heights[ri]
	}
	return list
}

// html returns the table as a document of HTML for a box of w by h points,
// and the size of the page of the document.
func (tab *Table) html(w, h float64, theme *Theme) (string, float64, float64) {
	tableW := 0.0
	for _, c := range tab.Cols {
		tableW += c
	}
	pageW := max(tableW, w, 1)
	page := max(h*overflowLines, h+720)
	noKerning, noLigatures, win, word97 := false, false, false, false
	for _, r := range tab.Rows {
		for _, c := range r.Cells {
			noKerning = noKerning || c.Text != nil && c.Text.NoKerning
			noLigatures = noLigatures || c.Text != nil && c.Text.NoLigatures
			win = win || c.Text != nil && c.Text.WinBaseline
			word97 = word97 || c.Text != nil && c.Text.Word97Breaks
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<!DOCTYPE html><html><head><meta charset="utf-8"><style>
@page { size: %spt %spt; margin: 0 }
html, body { margin: 0; padding: 0 }
table { border-collapse: collapse; border-spacing: 0; table-layout: fixed }
td { overflow-wrap: break-word; padding: 0; direction: ltr }
p { margin: 0; white-space: pre-wrap; overflow-wrap: break-word; hyphens: none%s%s%s%s }
span.b { display: inline-block; text-indent: 0; white-space: pre; line-height: 0 }
</style></head><body><table style="width:%spt`, num(pageW), num(page), kerning(noKerning), ligatures(noLigatures), winBaseline(win), word97Breaks(word97), num(tableW))
	// the collapsed borders of CSS put half of the outer borders out of the
	// grid, and PowerPoint draws the grid at the place of the frame
	if left, top := outerBorders(tab); left > 0 || top > 0 {
		fmt.Fprintf(&sb, ";margin-left:%spt;margin-top:%spt", num(-left/2), num(-top/2))
	}
	if c := tab.Fill.Mean(); tab.Fill.Visible() && c.A > 0 {
		sb.WriteString(";background-color:" + c.CSS())
	}
	if tab.RTL {
		// the columns go from right to left, and the text of each cell
		// keeps the direction of its paragraphs (page 41 of
		// poi/pptx/stress021.pptx)
		sb.WriteString(";direction:rtl")
	}
	sb.WriteString(`"><colgroup>`)
	for _, c := range tab.Cols {
		fmt.Fprintf(&sb, `<col style="width:%spt">`, num(c))
	}
	sb.WriteString("</colgroup>")
	// busy holds, for each column, the first row that a cell above with a
	// span of rows leaves free
	busy := make([]int, len(tab.Cols))
	heights := rowHeights(tab)
	edges := collapsedBorders(tab)
	// ends holds the rows where a cell with a span of rows ends
	ends := make([]bool, len(tab.Rows))
	for ri, r := range tab.Rows {
		// a row where a cell with a span of rows ends gives its height to
		// its other cells: the layout gives such a row the height of the
		// whole cell, and not of its part in the row
		cellHeight := false
		if ends[ri] {
			for _, c := range r.Cells {
				cellHeight = cellHeight || c.RowSpan <= 1
			}
		}
		if cellHeight {
			sb.WriteString("<tr>")
		} else {
			fmt.Fprintf(&sb, `<tr style="height:%spt">`, num(r.Height))
		}
		col := 0
		for i := range r.Cells {
			c := &r.Cells[i]
			for col < len(busy) && busy[col] > ri {
				col++
			}
			span := min(max(c.ColSpan, 1), len(busy)-min(col, len(busy)))
			rows := min(max(c.RowSpan, 1), len(tab.Rows)-ri)
			// the size of the cell, for a text that goes down or up
			var cw, ch float64
			for j := col; j < col+span; j++ {
				cw += tab.Cols[j]
				busy[j] = ri + rows
			}
			for _, h := range heights[ri : ri+rows] {
				ch += h
			}
			col += span
			if rows > 1 {
				ends[ri+rows-1] = true
			}
			least := 0.0
			if cellHeight && rows == 1 {
				least = max(r.Height-c.Insets[1]-c.Insets[3], 0)
			}
			if tab.fonts != nil && c.Text != nil && c.Text.Fonts == nil {
				cell, body := *c, *c.Text
				body.Fonts = tab.fonts
				cell.Text = &body
				c = &cell
			}
			writeCell(&sb, c, cw, ch, least, edges[ri][i], theme)
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString("</table></body></html>")
	return sb.String(), pageW, page
}

// outerBorders returns the width of the widest left border of the cells of
// the first column, and of the widest top border of the cells of the first
// row.
func outerBorders(tab *Table) (left, top float64) {
	width := func(l *Line) float64 {
		if l == nil || !l.Visible() {
			return 0
		}
		return max(l.Width, 0.5)
	}
	for ri, r := range tab.Rows {
		if len(r.Cells) > 0 {
			left = max(left, width(r.Cells[0].Borders[0]))
		}
		if ri == 0 {
			for _, c := range r.Cells {
				top = max(top, width(c.Borders[1]))
			}
		}
	}
	return left, top
}

// borderWidth returns the width of a border in the layout, or 0 if it is
// not drawn.
func borderWidth(l *Line) float64 {
	if l == nil || !l.Visible() {
		return 0
	}
	return max(l.Width, 0.5)
}

// collapsedBorders returns, for each cell of each row of a table, the
// width of its left, top, right and bottom borders in the collapsed
// borders of CSS: the widest of its own border and of the borders of the
// cells next to it on that side. The layout puts half of that width in the
// cell. The cells go in the grid as Table.html puts them.
func collapsedBorders(tab *Table) [][][4]float64 {
	edges := make([][][4]float64, len(tab.Rows))
	cols := len(tab.Cols)
	// busy holds, for each column, the first row that a cell above with a
	// span of rows leaves free. at holds the row and the index of the cell
	// in the column, and end the last row of that cell.
	type place struct{ r, i int }
	busy := make([]int, cols)
	at := make([]place, cols)
	end := make([]int, cols)
	for x := range end {
		end[x] = -1
	}
	width := func(p place, side int) float64 {
		return borderWidth(tab.Rows[p.r].Cells[p.i].Borders[side])
	}
	grow := func(p place, side int, w float64) {
		e := &edges[p.r][p.i][side]
		*e = max(*e, w)
	}
	for ri, r := range tab.Rows {
		edges[ri] = make([][4]float64, len(r.Cells))
		for i, c := range r.Cells {
			for side, l := range c.Borders {
				edges[ri][i][side] = borderWidth(l)
			}
		}
		col := 0
		var placed []int
		for i, c := range r.Cells {
			for col < cols && busy[col] > ri {
				col++
			}
			span := min(max(c.ColSpan, 1), cols-min(col, cols))
			rows := min(max(c.RowSpan, 1), len(tab.Rows)-ri)
			p := place{ri, i}
			for x := col; x < col+span; x++ {
				// the cell above
				if end[x] == ri-1 {
					a := at[x]
					grow(a, 3, width(p, 1))
					grow(p, 1, width(a, 3))
				}
				busy[x], at[x], end[x] = ri+rows, p, ri+rows-1
			}
			if span > 0 {
				placed = append(placed, col, col+span-1)
			}
			col += span
		}
		// the cells on the left and on the right, which can be cells
		// above with a span of rows
		for k := 0; k < len(placed); k += 2 {
			x0, x1 := placed[k], placed[k+1]
			p := at[x0]
			if x0 > 0 && end[x0-1] >= ri {
				a := at[x0-1]
				grow(a, 2, width(p, 0))
				grow(p, 0, width(a, 2))
			}
			if x1+1 < cols && end[x1+1] >= ri && at[x1+1].r < ri {
				a := at[x1+1]
				grow(a, 0, width(p, 2))
				grow(p, 2, width(a, 0))
			}
		}
	}
	return edges
}

// rowHeights returns the heights of the rows of a table, for the length of
// the lines of a vertical text: the height of the row in the file, or the
// height of the text of its horizontal cells, if it is more. A row grows
// to hold its text, and the height of the file is the least height. The
// height of a text counts a line for each paragraph and each break, so a
// line that wraps does not count.
func rowHeights(tab *Table) []float64 {
	heights := make([]float64, len(tab.Rows))
	for i, r := range tab.Rows {
		heights[i] = r.Height
		for _, c := range r.Cells {
			if c.RowSpan > 1 || c.Text == nil || c.Vert != "" && c.Vert != "horz" {
				continue
			}
			heights[i] = max(heights[i], c.Insets[1]+c.Insets[3]+c.Text.lineHeights())
		}
	}
	return heights
}

// writeCell writes a cell as an element td. w and h are the size of the
// columns and the rows of the cell. least is the least height of the text
// of the cell, or 0. edges are the widths of its collapsed borders.
func writeCell(sb *strings.Builder, c *TableCell, w, h, least float64, edges [4]float64, theme *Theme) {
	sb.WriteString("<td")
	if c.ColSpan > 1 {
		fmt.Fprintf(sb, ` colspan="%d"`, min(c.ColSpan, maxSpan))
	}
	if c.RowSpan > 1 {
		fmt.Fprintf(sb, ` rowspan="%d"`, min(c.RowSpan, maxSpan))
	}
	anchor := "top"
	switch c.Anchor {
	case "ctr":
		anchor = "middle"
	case "b":
		anchor = "bottom"
	}
	// PowerPoint draws a border on the line of the grid, over the inset of
	// the cell. The collapsed border of CSS puts half of it in the cell,
	// and it is the wider of the borders of the two cells. So the padding
	// is the inset without half of the collapsed border: the cells under
	// the first row of "Medium Style 2", with its bottom of 3 points, keep
	// the inset of PowerPoint 2024 (page 30 of
	// poi/pptx/custom-geometry.pptx). An inset that is narrower than half
	// of the own border of the cell gives the rest to a negative margin of
	// the text. A wider border of the cell next to it pushes the text: the
	// cells of marT="0" under the first row of 3 points of page 9 of
	// poi/pptx/stress022.pptx.
	in := c.Insets
	var over [4]float64
	for i, e := range edges {
		if e > 0 {
			own := borderWidth(c.Borders[i])
			if in[i] < own/2 {
				over[i] = own/2 - in[i]
			}
			in[i] = max(in[i]-e/2, 0)
		}
	}
	fmt.Fprintf(sb, ` style="vertical-align:%s;padding:%spt %spt %spt %spt`, anchor, num(in[1]), num(in[2]), num(in[3]), num(in[0]))
	if least > 0 {
		sb.WriteString(";height:" + num(least) + "pt")
	}
	if c.Fill.Visible() {
		sb.WriteString(";background-color:" + c.Fill.Mean().CSS())
	}
	for i, side := range [...]string{"left", "top", "right", "bottom"} {
		l := c.Borders[i]
		if l == nil || !l.Visible() {
			continue
		}
		kind := "solid"
		switch {
		case len(l.Dash) >= 2:
			kind = "dashed"
			if l.Dash[0] <= 1 {
				kind = "dotted"
			}
		case l.Compound == "dbl" && l.Width >= 1.5:
			// two lines of a third of the width, as PowerPoint 2024 draws
			// the top of a:lastRow of "Medium Style 3"
			kind = "double"
		}
		fmt.Fprintf(sb, ";border-%s:%spt %s %s", side, num(max(l.Width, 0.5)), kind, l.Paint.Mean().CSS())
	}
	sb.WriteString(`">`)
	wrap := over != [4]float64{}
	if wrap {
		fmt.Fprintf(sb, `<div style="margin:%spt %spt %spt %spt">`, num(0-over[1]), num(0-over[2]), num(0-over[3]), num(0-over[0]))
	}
	if c.Text != nil {
		if !writeVertical(sb, c, w, h, theme) {
			for i := range c.Text.Paragraphs {
				writeParagraph(sb, &c.Text.Paragraphs[i], theme, 1, 0, i == 0, i == len(c.Text.Paragraphs)-1, c.Text)
			}
		}
	}
	if wrap {
		sb.WriteString("</div>")
	}
	sb.WriteString("</td>")
}

// writeVertical writes the text of a cell whose text goes down or up, such
// as with vert="vert270", and returns false for a horizontal text. w and h
// are the size of the columns and the rows of the cell. The text is in a
// box that turns, with lines as long as the rows of the cell are high, as
// PowerPoint draws it. The box is out of the flow, so it does not change
// the size of the cell.
func writeVertical(sb *strings.Builder, c *TableCell, w, h float64, theme *Theme) bool {
	in := c.Insets
	// length is the length of a line, and across is the width of the cell
	// without its insets
	length := max(h-in[1]-in[3], 1)
	across := max(w-in[0]-in[2], 1)
	var turn string
	switch c.Vert {
	case "vert", "eaVert", "wordArtVert", "mongolianVert", "wordArtVertRtl":
		// the lines go down, and the first line is on the right
		turn = "translate(" + num(across) + "pt,0) rotate(90deg)"
	case "vert270":
		// the lines go up, and the first line is on the left
		turn = "translate(0," + num(length) + "pt) rotate(-90deg)"
	default:
		return false
	}
	align := "top"
	switch c.Anchor {
	case "ctr":
		align = "middle"
	case "b":
		align = "bottom"
	}
	fmt.Fprintf(sb, `<div style="position:relative;height:%spt">`, num(length))
	fmt.Fprintf(sb, `<table style="position:absolute;left:0;top:0;width:%spt;transform-origin:0 0;transform:%s"><tr style="height:%spt"><td style="vertical-align:%s">`,
		num(length), turn, num(across), align)
	for i := range c.Text.Paragraphs {
		writeParagraph(sb, &c.Text.Paragraphs[i], theme, 1, 0, i == 0, i == len(c.Text.Paragraphs)-1, c.Text)
	}
	sb.WriteString("</td></tr></table></div>")
	return true
}
