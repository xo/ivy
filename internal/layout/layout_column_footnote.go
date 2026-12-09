// This file is not a port. It puts the footnotes of a column of a row of
// columns with -ivy-column-footnotes: column at the bottom of that column,
// as LibreOffice and Word put the footnotes of a section with columns
// (D99). Upstream has one footnote area for each page.
//
// The layout of such a row of columns names the column that it lays out.
// A footnote whose call is in that column gets the place and the width of
// the column. The footnotes of the page without a column stay in the
// footnote area of the page, at the width of the page area. The height of
// the footnote area is the height of that area plus the largest height of
// the footnotes of one column at the width of the column. So each column
// leaves the same room at the bottom of the page. The page draws the
// footnotes of each column in an area of their own, a copy of the footnote
// area as wide as the column, at the bottom of the page area and above
// the footnotes of the page.

package layout

import (
	"cmp"
	"math"
	"slices"
)

// footnoteColumn is the place of the left edge and the width of a column
// whose footnotes go at its bottom.
type footnoteColumn struct {
	x, width float64
}

// footnoteGroup holds the footnotes of one column, or of the page when
// column is nil.
type footnoteGroup struct {
	column    *footnoteColumn
	footnotes []*Box
}

// setFootnoteColumn names the column of the index i of the laid out row of
// columns box, of columns of the width width with the gap gap between
// them, as the column of the footnotes that the layout meets, when box has
// -ivy-column-footnotes: column. It names no column otherwise.
func (lc *layoutContext) setFootnoteColumn(box *Box, i int, width, gap float64) {
	if !isStr(box.Style.Get("column_footnotes"), "column") {
		lc.footnoteColumn = nil
		return
	}
	x := box.ContentBoxX() + float64(i)*(width+gap)
	if isStr(box.Style.Get("direction"), "rtl") {
		x = box.ContentBoxX() + box.Width - float64(i+1)*width - float64(i)*gap
	}
	lc.footnoteColumn = &footnoteColumn{x: x, width: width}
}

// placeFootnote keeps the column of the footnote that the layout adds to
// the page, or no column when the layout names none.
func (lc *layoutContext) placeFootnote(footnote *Box) {
	if lc.footnoteColumn == nil {
		delete(lc.footnoteColumns, footnote)
		return
	}
	if lc.footnoteColumns == nil {
		lc.footnoteColumns = map[*Box]footnoteColumn{}
	}
	lc.footnoteColumns[footnote] = *lc.footnoteColumn
}

// footnoteGroups splits footnotes by their columns: the footnotes of the
// page first, when there are some, and then those of each column from the
// left. It returns nil when no footnote has a column.
func (lc *layoutContext) footnoteGroups(footnotes []*Box) []footnoteGroup {
	var page []*Box
	var columns []footnoteGroup
	for _, footnote := range footnotes {
		column, ok := lc.footnoteColumns[footnote]
		if !ok {
			page = append(page, footnote)
			continue
		}
		i := slices.IndexFunc(columns, func(g footnoteGroup) bool { return *g.column == column })
		if i < 0 {
			columns = append(columns, footnoteGroup{column: &column})
			i = len(columns) - 1
		}
		columns[i].footnotes = append(columns[i].footnotes, footnote)
	}
	if len(columns) == 0 {
		return nil
	}
	slices.SortStableFunc(columns, func(a, b footnoteGroup) int { return cmp.Compare(a.column.x, b.column.x) })
	if len(page) > 0 {
		columns = slices.Insert(columns, 0, footnoteGroup{footnotes: page})
	}
	return columns
}

// layoutFootnoteGroup lays out a copy of the footnote area area that holds
// the footnotes of the group g, at the width and the place of its column,
// with its top at the place of area. It returns nil when the layout gives
// no box.
func (lc *layoutContext) layoutFootnoteGroup(area *Box, g footnoteGroup, positionedBoxes *[]*Box) *Box {
	group := area.Copy()
	group.Children = g.footnotes
	group = createAnonymousBoxes(lc.builder, group.DeepCopy())
	lc.checkBuilder()
	containingBlock := area.extra().Page
	if g.column != nil {
		containingBlock = containingBlock.Copy()
		containingBlock.Width = g.column.width
		group.PositionX = g.column.x
	}
	return blockLevelLayout(lc, group, math.Inf(-1), nil, containingBlock,
		true, positionedBoxes, positionedBoxes, nil, nil, nil, false, noMaxLines).box
}

// columnFootnotesHeight returns the height of the content of the footnote
// area area when some of its footnotes have a column: the margin height of
// the area of the footnotes of the page, plus the largest margin height of
// the area of the footnotes of one column, less the margins, the borders
// and the paddings of area. ok is false when no footnote has a column.
func (lc *layoutContext) columnFootnotesHeight(area *Box) (height float64, ok bool) {
	groups := lc.footnoteGroups(area.Children)
	if groups == nil {
		return 0, false
	}
	var page, columns float64
	for _, g := range groups {
		box := lc.layoutFootnoteGroup(area, g, nil)
		if box == nil {
			continue
		}
		if g.column == nil {
			page = box.MarginHeight()
		} else {
			columns = max(columns, box.MarginHeight())
		}
	}
	extra := area.MarginTop + area.MarginBottom + area.PaddingTop + area.PaddingBottom +
		area.BorderTopWidth + area.BorderBottomWidth
	return max(page+columns-extra, 0), true
}

// layoutColumnFootnotes lays out the footnote area area of a page whose
// footnotes have columns, in the groups groups: the area of the footnotes
// of the page at the bottom of the page area, and above it an area for the
// footnotes of each column. It returns the area of the page, which has no
// children when the page has no such footnote, and the areas of the
// columns.
func (lc *layoutContext) layoutColumnFootnotes(area *Box, groups []footnoteGroup, positionedBoxes *[]*Box) (*Box, []*Box) {
	pageArea := area.Copy()
	pageArea.Children = nil
	if groups[0].column == nil {
		if box := lc.layoutFootnoteGroup(area, groups[0], positionedBoxes); box != nil {
			pageArea = box
		}
		groups = groups[1:]
	}
	bottom := 0.0
	if len(pageArea.Children) > 0 {
		pageArea.Translate(0, -pageArea.MarginHeight(), false)
		bottom = pageArea.MarginHeight()
	}
	columns := make([]*Box, 0, len(groups))
	for _, g := range groups {
		lc.spend(1)
		box := lc.layoutFootnoteGroup(area, g, positionedBoxes)
		if box == nil {
			continue
		}
		box.Translate(0, -bottom-box.MarginHeight(), false)
		columns = append(columns, box)
	}
	return pageArea, columns
}
