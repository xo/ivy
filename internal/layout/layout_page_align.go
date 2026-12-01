// This file is not a port. It adds the property -ivy-page-align to the
// pages: the layout moves the content of a page down, or spreads its blocks
// over the page area, as Word aligns the text of a section vertically
// (D82).

package layout

// alignPage moves the in-flow content of the root box of a page as the
// value of -ivy-page-align of the page asks. The content of a page is the
// border boxes of its blocks, from the top of the page area to the bottom
// of the lowest block. 'center' moves the content down by half of the
// space below it, and 'bottom' by all of it. 'justify' moves each block
// after the first block down by a part of that space, so that the space
// between two blocks grows by the same amount and the last block ends at
// the bottom of the page area. A block is a block that holds lines, a
// table or another box that is not a block of blocks. A page that its
// content fills, or a page with footnotes, does not move.
func alignPage(page, root *Box, footnotes bool) {
	mode, _ := page.Style.Get("page_align").(String)
	if mode != "center" && mode != "bottom" && mode != "justify" || root == nil || footnotes {
		return
	}
	var units int
	bottom := page.ContentBoxY()
	countAlignUnits(root, &units, &bottom)
	floatsBottom(root, &bottom)
	space := page.ContentBoxY() + page.Height - bottom
	if units == 0 || !(space > 0.01) {
		return
	}
	switch mode {
	case "center":
		translateFlow(root, space/2)
	case "bottom":
		translateFlow(root, space)
	case "justify":
		if units < 2 {
			return
		}
		spreadAlignUnits(root, space/float64(units-1))
	}
}

// isAlignUnit reports whether the in-flow box b is a unit that 'justify'
// of -ivy-page-align moves as a whole: a box that is not a block whose
// in-flow children are blocks, such as a paragraph, a table or a block of
// columns.
func isAlignUnit(b *Box) bool {
	if b.Kind != KindBlock || b.IsTableWrapper || !isStr(b.Style.Get("column_width"), "auto") ||
		!isStr(b.Style.Get("column_count"), "auto") {
		return true
	}
	for _, child := range b.Children {
		if child.IsInNormalFlow() && child.IsBlockLevel() {
			return false
		}
	}
	return true
}

// countAlignUnits counts the units of the in-flow content of box into n,
// and makes bottom the bottom of their border boxes, when it is lower.
func countAlignUnits(box *Box, n *int, bottom *float64) {
	for _, child := range box.Children {
		if !child.IsInNormalFlow() || !child.IsBlockLevel() {
			continue
		}
		if isAlignUnit(child) {
			*n++
			*bottom = max(*bottom, child.BorderBoxY()+child.BorderHeight())
			continue
		}
		countAlignUnits(child, n, bottom)
	}
}

// floatsBottom makes bottom the bottom of the border box of each float of
// the content of box, when it is lower. Word counts the frames and the
// shapes that the text wraps around in the content of a page that it
// aligns (libreoffice/doc/tdf36117-vertical-adjustment.doc).
func floatsBottom(box *Box, bottom *float64) {
	for _, child := range box.AllChildren() {
		if child.IsFloated() {
			*bottom = max(*bottom, child.BorderBoxY()+child.BorderHeight())
		}
		floatsBottom(child, bottom)
	}
}

// translateFlow moves the children of box down by dy, and the floats and
// the absolutely positioned boxes of the flow with them.
func translateFlow(box *Box, dy float64) {
	for _, child := range box.Children {
		child.Translate(0, dy, false)
	}
}

// spreadAlignUnits moves the unit i of the content of box down by i times
// gap, and makes each block that holds units j to k taller by k-j times
// gap. A box out of the flow moves with the unit before it. It returns
// the number of the units of box.
func spreadAlignUnits(box *Box, gap float64) int {
	n := 0
	for _, child := range box.Children {
		if !child.IsInNormalFlow() || !child.IsBlockLevel() {
			child.Translate(0, gap*float64(max(n-1, 0)), false)
			continue
		}
		child.Translate(0, gap*float64(n), false)
		if isAlignUnit(child) {
			n++
			continue
		}
		k := spreadAlignUnits(child, gap)
		if k > 1 {
			child.Height += gap * float64(k-1)
		}
		n += k
	}
	return n
}
