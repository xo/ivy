package layout

// Port: upstream has no -ivy-break-borders. With 'cell', a table whose
// borders collapse draws at a page break inside its body only the borders
// that the cells at the break give on that side. The last row of a page
// draws at its bottom the bottom borders of its own cells, and the first
// row of the next page draws at its top the top borders of its own cells.
// Excel prints a sheet so: a cell prints its own borders on its own page,
// and the top border of the cell below does not print at the bottom of the
// page above it. The table draws its own border on each page too, as Excel
// prints a frame around the cells of each page of a sheet that prints its
// gridlines or its headings.

// breakEdges returns the borders that a fragment of table draws at its top
// and at its bottom where a page break cuts its body, from left to right,
// or nil for a side that has no such break or when the table does not have
// -ivy-break-borders 'cell'. headerRows and footerRows are the rows of the
// head and of the foot that the fragment repeats, bodyRowsOffset is the
// number of the rows of the body that the earlier pages hold, and
// originalGridHeight is the number of the rows of the whole table.
func breakEdges(table *Box, gridWidth, headerRows, footerRows, bodyRowsOffset, originalGridHeight int) (top, bottom []CollapsedBorder) {
	if !isStr(table.Style.Get("break_borders"), "cell") {
		return nil, nil
	}
	var rows []*Box
	for _, group := range table.Children {
		rows = append(rows, group.Children...)
	}
	first, last := headerRows, len(rows)-footerRows-1
	if first > last {
		return nil, nil
	}
	ltr := isStr(table.Style.Get("direction"), "ltr")
	// edge returns the borders of side of the cells of the rows from
	// row0 to row1 that start (top) or end (bottom) at the row at, and
	// of the row at itself.
	edge := func(side string, at, row0, row1 int, out []CollapsedBorder) []CollapsedBorder {
		if out == nil {
			own := collapsedBorder(table.Style, side)
			if own.Width == 0 {
				own = CollapsedBorder{score: [3]float64{0, 0, borderStyleScores["none"]}, Style: "none", Color: transparent}
			}
			out = make([]CollapsedBorder, gridWidth)
			for i := range out {
				out[i] = own
			}
		}
		set := func(x int, b CollapsedBorder) {
			if !ltr {
				x = gridWidth - 1 - x
			}
			if x >= 0 && x < gridWidth && lessScore(out[x].score, b.score) {
				out[x] = b
			}
		}
		for i := max(row0, 0); i <= row1 && i < len(rows); i++ {
			for _, cell := range rows[i].Children {
				t := cell.table()
				if (side == "top" && i != at) || (side == "bottom" && i+max(t.Rowspan, 1)-1 != at) {
					continue
				}
				b := collapsedBorder(cell.Style, side)
				for x := t.GridX; x < t.GridX+max(t.Colspan, 1); x++ {
					set(x, b)
				}
			}
		}
		b := collapsedBorder(rows[at].Style, side)
		for x := range gridWidth {
			set(x, b)
		}
		return out
	}
	if bodyRowsOffset > 0 {
		top = edge("top", first, first, first, nil)
		if headerRows > 0 {
			top = edge("bottom", headerRows-1, 0, headerRows-1, top)
		}
	}
	if bodyRowsOffset+last+1 < originalGridHeight-footerRows {
		bottom = edge("bottom", last, first, last, nil)
		if footerRows > 0 {
			bottom = edge("top", last+1, last+1, last+1, bottom)
		}
	}
	return top, bottom
}
