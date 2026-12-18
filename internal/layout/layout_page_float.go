// This file is not a port. It places a float of the flow of the page at a
// vertical position from the top of the page or of the page area, by the
// property -ivy-float-position, as a word processor places a frame, a
// table that floats or a shape (D60). Upstream places each float at the
// line of its anchor.
//
// A page float is a box with float: left or float: right and
// -ivy-float-position, whose formatting context is the one of the root box
// of the page. The layout lays it out without a page break and gives it
// its place on the page. When the float is above the current position of
// the flow, it covers content that the page already placed. The page maker
// then makes the page again from the same state, and places the float
// before the flow. The flow skips the float when it meets its anchor
// again. A float that a page placed before its flow stays on that page,
// also when its anchor goes to the next page. The flow of a later page
// skips it too. A page float with -ivy-float-overlap: avoid moves down
// below the page floats before it on the page that it covers.
//
// A table that floats at a position, in the formatting context of the
// page, breaks at the bottom of the page area when it passes it, as Word
// breaks a floating table. The rest goes on at the top of the next page,
// as a float that the page broke, also when the flow ends before. Word puts
// the paragraph of such a table on the page of its last part, so the page
// is made again with the float before the flow, and the flow stops before
// the anchor of the float. A page that breaks the rest again holds no
// flow. Another page float moves up until it fits, as it cannot break.
//
// A table of -ivy-float-break: anchor at a position from the page or from
// the page area keeps on its page the rows that fit between the place of
// its anchor in the flow and the bottom of the page area, as Word breaks a
// floating table (D102). The table does not move up to keep more rows,
// and the text wraps around its part on the page as if the whole table
// were there. The rows that fit can change when the page is made again,
// as the text before the anchor wraps around the table. A table that did
// not break in the first layout of the page then takes the new rows, and
// the page is made again. When the rows of a table that broke change, or
// when the anchor leaves the page, the table goes to the place of its
// anchor in the first layout of the page instead, with the rows that fit
// below it. Word does the same in float-t-loop2.docx, float-t-loop3.docx
// and float-t-late.docx.
//
// A page float with -ivy-float-follow: anchor that the page placed before
// its flow goes to the next page with its anchor, when the flow of that
// layout does not reach the block of its anchor, as LibreOffice moves a
// frame that pushes its paragraph to the next page (D88). The page is then
// made a third time without the float, and the flow stops before the
// block of its anchor, unless that block starts the page. The next page
// meets the float again.
//
// A page float with -ivy-float-page waits for the page of that number,
// when the flow meets it on a page before. That page places it before its
// flow. When the flow ends before that page, blank pages follow until
// that page, as LibreOffice adds pages for a frame anchored to a page
// after the last page.
//
// A float of -ivy-float-position in a column of a row of columns is a page
// float too, in the formatting context of its column. So is a float in a
// table cell whose position is from its line or from its block. Such a
// float does not go above the top of its column or of its cell. When it
// covers content, the page is made again, and the layout of the same
// column or of the same cell places it before the flow of the column or
// of the cell, at the same place in it. The columns and the cells are
// those of the same box of the tree, as the layout of a row of columns or
// of a table lays them out more than once.
//
// A float of -ivy-float-scope: page at a position from the page or from
// the page area, in a column, belongs to the page (D98). Its containing
// block is the page area, and the flow places it in the formatting
// context of the page. The page is always made again with the float
// before its flow, and the formatting context of each column of the page
// gets a copy of it, as for the floats of the columns before it, see
// layout_column_float.go. So the lines of every column avoid it, also
// those of the columns before the column of its anchor.

package layout

import (
	"math"
	"slices"
)

// pageFloat is a page float that the flow met: the box of the tree, a copy
// of its containing block, and the laid out box.
type pageFloat struct {
	box             *Box
	containingBlock *Box
	newBox          *Box
	// at holds the tops of the line and of the block of the float when
	// the flow met it.
	at floatAnchor
	// root is the formatting context of the float, and dx and dy the
	// place of the margin box of the float from the top left corner of
	// the content box of a column or of a cell.
	root   floatRoot
	dx, dy float64
	// waited is set for a float that waits for a later page, and pageX is
	// then the left edge of the content box of the page where the flow met
	// it.
	waited bool
	pageX  float64
	// broken is set for a float that broke at the bottom of the page.
	// anchor is then the element of the block of its line, or nil for a
	// float that is a block of the flow.
	broken bool
	anchor *Element
	// block is the element of the block of the float, for a float of
	// -ivy-float-follow: anchor of the formatting context of the page.
	block *Element
	// scoped is set for a float of a column that belongs to the page, of
	// -ivy-float-scope: page.
	scoped bool
	// split holds the rows of a table of -ivy-float-break: anchor, or is
	// nil for another float.
	split *anchorSplit
}

// anchorSplit holds the rows of a table of -ivy-float-break: anchor that
// its page keeps (D102).
type anchorSplit struct {
	// bottoms holds the bottom of each row of the body of the whole
	// table, from the top of its border box, and height the height of
	// its border box.
	bottoms []float64
	height  float64
	// room is the space between the place of the anchor in the flow and
	// the bottom of the page area, and rows the number of rows that fit
	// in it. first is the room of the first layout of the page, and
	// flowY the place of the anchor in that layout.
	room, first, flowY float64
	rows               int
	// fixed is set when the rows cannot change again: the table broke in
	// the first layout of the page, or a later layout changed its rows
	// once. atFlow is set when the table goes to the place of its anchor.
	fixed, atFlow bool
}

// keptRows returns the number of rows of the table of s that fit in the
// space room: all of them when the whole table fits, else at least one.
func (s *anchorSplit) keptRows(room float64) int {
	if s.height <= room+1e-6 {
		return len(s.bottoms)
	}
	n := 0
	for _, bottom := range s.bottoms {
		if bottom > room+1e-6 {
			break
		}
		n++
	}
	return min(max(n, 1), len(s.bottoms))
}

// floatRoot names the formatting context of a page float: the page, a
// column of a row of columns, or a table cell.
type floatRoot struct {
	// box is nil for the page. It is the box of the tree of a row of
	// columns, or a table cell.
	box *Box
	// group is the index of the first child of the row of columns in box,
	// and column the index of the column, or -1 for a table cell.
	group, column int
}

// floatAnchor holds the tops of the line and of the part of the block of
// a page float on its page, for the positions 'line' and 'block', and the
// highest place of the float. That place is the top of the content box of
// its cell or of its column, or the top of the page area. When its block
// starts at the top of the page area, it is the top of the page. Word puts
// a picture of the first paragraph of a page above the top margin
// (libreoffice/docx/tdf97090.docx), and keeps a picture of a paragraph
// lower on the page below it
// (libreoffice/docx/tdf153613-anchored-after-pg-break.docx).
type floatAnchor struct {
	line, block, root float64
}

// pageFloatState is the state of the page floats of the page that the page
// maker makes.
type pageFloatState struct {
	// flow is set while the page lays out the flow of the root box. Only
	// the flow places a page float.
	flow bool
	// page is the page box of the page.
	page *Box
	// before holds the page floats that the page places before its flow,
	// and done the boxes of the page floats that the pages before placed.
	// The flow skips them.
	before []pageFloat
	done   []*Box
	// placed holds the page floats that the flow placed, and above those
	// of them that cover content that the page placed before them.
	placed []pageFloat
	above  []pageFloat
	// shapes holds the laid out page floats of the page, which the
	// ordinary floats do not stay below, and sources the box of the tree
	// of each of them.
	shapes  map[*Box]bool
	sources map[*Box]*Box
	// order holds the boxes of the tree of the page floats in the order
	// that the first layout of the page met them, for a second layout of
	// the page. It is nil in the first layout.
	order []*Box
	// waiting holds the page floats of -ivy-float-page that wait for a
	// later page: those that waited at the start of the page, and those
	// that the flow of the page met.
	waiting []pageFloat
	// moved holds the page floats of -ivy-float-follow: anchor that go to
	// the next page with the block of their anchor. The flow stops before
	// that block.
	moved []pageFloat
	// scoped holds the laid out floats of -ivy-float-scope: page that the
	// page placed before its flow. Each column of the page gets a copy of
	// them.
	scoped []*Box
	// rooms holds, for each table of -ivy-float-break: anchor that the
	// page placed before its flow, the space between the place of its
	// anchor in the flow of this layout and the bottom of the page area.
	rooms map[*Box]float64
	// layouts counts the layouts of pages, for the tests.
	layouts int
}

// startPageFloats starts a layout of a page that places the page floats
// before before its flow. order holds the page floats in the order that the
// first layout of the page met them, or is nil for the first layout.
// waiting holds the page floats that wait for a later page. makePageGrown
// sets the page and the floats of the pages before.
func (lc *layoutContext) startPageFloats(before []pageFloat, order []*Box, waiting []pageFloat) {
	s := &lc.pageFloats
	s.flow, s.page = false, nil
	s.before, s.done = before, nil
	s.placed, s.above = nil, nil
	s.shapes, s.sources = nil, nil
	s.order = order
	s.waiting = slices.Clone(waiting)
	s.moved, s.scoped = nil, nil
	s.rooms = nil
	s.layouts++
}

// floatPage returns the number of the page of -ivy-float-page of box, or 0
// for auto.
func floatPage(box *Box) int {
	n, _ := box.Style.Get("float_page").(Int)
	return int(n)
}

// dueFloats splits the page floats waiting that wait at the start of the
// page of the number n: the floats of that page or of a page before, which
// the page places before its flow, and the others.
func dueFloats(waiting []pageFloat, n int) (due, later []pageFloat) {
	for _, f := range waiting {
		if floatPage(f.box) <= n {
			due = append(due, f)
		} else {
			later = append(later, f)
		}
	}
	return due, later
}

// samePageFloats reports whether a and b hold the same page floats.
func samePageFloats(a, b []pageFloat) bool {
	return slices.EqualFunc(a, b, func(x, y pageFloat) bool { return x.box == y.box })
}

// isPageFloat reports whether the flow of the page places box as a page
// float: a float of the formatting context of the page or of a column,
// and a float of a table cell at a position from its line or its block. A
// float with -ivy-float-position in another formatting context, such as a
// float or a flex item, is an ordinary float. So is a float of a part of
// the galley, as only the pages place a page float (D57).
func (lc *layoutContext) isPageFloat(box *Box) bool {
	if !lc.pageFloats.flow || lc.lines.recorder != nil || !box.IsFloated() {
		return false
	}
	t, ok := box.Style.Get("float_position").(Tuple)
	if !ok || len(t) != 2 {
		return false
	}
	root, _, ok := lc.pageFloatRoot()
	if ok && root.column < 0 {
		return isStr(t[0], "line") || isStr(t[0], "block")
	}
	return ok
}

// pageFloatRoot returns the formatting context of the current formatting
// context and its root box, nil for the page, when it can hold a page
// float. ok is false for another formatting context.
func (lc *layoutContext) pageFloatRoot() (root floatRoot, box *Box, ok bool) {
	n := len(lc.excludedShapesRootBoxes)
	if n == 0 {
		return floatRoot{}, nil, false
	}
	switch box = lc.excludedShapesRootBoxes[n-1]; {
	case box == nil:
		return floatRoot{}, nil, true
	case box.IsColumn && lc.columnFloats.container != nil:
		s := &lc.columnFloats
		return floatRoot{box: s.container, group: s.group, column: s.index}, box, true
	case box.Kind == KindTableCell:
		return floatRoot{box: box, column: -1}, box, true
	}
	return floatRoot{}, nil, false
}

// pageFloatSkipped reports whether the flow skips the page float box: the
// page placed it before its flow, or a page before placed it.
func (lc *layoutContext) pageFloatSkipped(box *Box) bool {
	s := &lc.pageFloats
	if slices.Contains(s.done, box) {
		return true
	}
	return slices.ContainsFunc(s.before, func(f pageFloat) bool { return f.box == box })
}

// flowPageFloat lays out the page float box that the flow meets, of the
// containing block containingBlock, in a line at the height lineTop, when
// the flow is at the height flowY. inLine is set for a float of a line, and
// not of a block. It returns the laid out box, or nil when the flow skips
// the float.
func (lc *layoutContext) flowPageFloat(box, containingBlock *Box, lineTop, flowY float64, inLine bool, absoluteBoxes, fixedBoxes *[]*Box) *Box {
	if lc.pageFloatSkipped(box) {
		lc.meetAnchor(box, flowY)
		return nil
	}
	s := &lc.pageFloats
	root, rootBox, _ := lc.pageFloatRoot()
	scoped := false
	if rootBox != nil && rootBox.IsColumn && s.page != nil && pageScoped(box) {
		// The float belongs to the page (D98).
		root, rootBox, scoped = floatRoot{}, nil, true
		containingBlock = pageAreaBlock(containingBlock, s.page)
	}
	if floatPage(box) > lc.currentPage && rootBox == nil {
		// The float waits for its page.
		if !slices.ContainsFunc(s.waiting, func(f pageFloat) bool { return f.box == box }) {
			f := pageFloat{box: box, containingBlock: containingBlock.Copy(), scoped: scoped}
			if s.page != nil {
				f.waited, f.pageX = true, s.page.ContentBoxX()
			}
			s.waiting = append(s.waiting, f)
		}
		return nil
	}
	at := floatAnchor{
		line:  lineTop,
		block: containingBlock.PositionY + containingBlock.MarginTop + containingBlock.BorderTopWidth,
	}
	switch {
	case rootBox != nil:
		at.root = rootBox.ContentBoxY()
	case s.page != nil && containingBlock.PositionY <= s.page.ContentBoxY()+1e-6:
		at.root = s.page.PositionY
	case s.page != nil:
		at.root = s.page.ContentBoxY()
	default:
		at.root = math.Inf(-1)
	}
	newBox, breaks := pageFloatLayout(lc, box, containingBlock, at, rootBox == nil && !scoped, absoluteBoxes, fixedBoxes)
	var split *anchorSplit
	if !inLine && rootBox == nil && !scoped && lc.splitsAtAnchor(newBox) {
		room := lc.pageBottom - flowY
		split = &anchorSplit{bottoms: rowBottoms(newBox), height: newBox.BorderHeight(), room: room, first: room, flowY: flowY}
		split.rows = split.keptRows(room)
		split.fixed = split.rows < len(split.bottoms)
		lc.unfitAtAnchor(newBox, at, split)
	}
	if isStr(newBox.Style.Get("float_overlap"), "avoid") {
		lc.avoidPageFloats(box, newBox)
	}
	newBox, resumeAt := lc.breakPlacedFloat(box, containingBlock, newBox, split, breaks, absoluteBoxes, fixedBoxes)
	lc.addPageFloatShape(box, newBox)
	f := pageFloat{box: box, containingBlock: containingBlock.Copy(), newBox: newBox, at: at, root: root, scoped: scoped, split: split}
	if rootBox == nil && isStr(box.Style.Get("float_follow"), "anchor") {
		f.block = containingBlock.Element
	}
	if len(resumeAt) > 0 {
		lc.addBrokenOutOfFlow(newBox, box, containingBlock, resumeAt)
		lc.markPageFloatRest(newBox)
		f.broken = true
		if inLine {
			f.anchor = containingBlock.Element
		}
	}
	if rootBox != nil {
		f.dx, f.dy = newBox.PositionX-rootBox.ContentBoxX(), newBox.PositionY-rootBox.ContentBoxY()
	}
	s.placed = putPageFloat(s.placed, f)
	// The top of the margin box of the float is above the flow, so the
	// float covers content that the page placed. The layout of a row of
	// columns or of a table can meet the float more than once, and the
	// last time counts. A float that broke makes the page again too, so
	// that the flow stops before its anchor. A float that belongs to the
	// page makes the page again too, so that each column avoids it.
	s.above = slices.DeleteFunc(s.above, func(other pageFloat) bool { return other.box == box })
	if newBox.PositionY+1e-6 < flowY || f.broken || f.scoped {
		s.above = append(s.above, f)
	}
	return newBox
}

// putPageFloat puts f in floats, in the place of an earlier layout of the
// same box.
func putPageFloat(floats []pageFloat, f pageFloat) []pageFloat {
	for i, other := range floats {
		if other.box == f.box {
			floats[i] = f
			return floats
		}
	}
	return append(floats, f)
}

// addPageFloatShape adds the laid out page float newBox of the box box to
// the excluded shapes of the current formatting context.
func (lc *layoutContext) addPageFloatShape(box, newBox *Box) {
	lc.appendExcludedShape(newBox)
	s := &lc.pageFloats
	if s.shapes == nil {
		s.shapes, s.sources = map[*Box]bool{}, map[*Box]*Box{}
	}
	s.shapes[newBox] = true
	s.sources[newBox] = box
}

// placePageFloatsBefore lays out the page floats that the page places
// before its flow, in the formatting context of the root box, and returns
// them. A float with -ivy-float-overlap: avoid keeps the place that the
// first layout of the page gave it, as the floats before it that it
// avoided can come later in this layout. A float that waited for the page
// has no such place.
//
// The page floats of a column or of a table cell are placed by
// placeLocalFloatsBefore.
func (lc *layoutContext) placePageFloatsBefore(absoluteBoxes, fixedBoxes *[]*Box) []*Box {
	s := &lc.pageFloats
	boxes := make([]*Box, 0, len(s.before))
	for i, f := range s.before {
		if f.root.box != nil {
			continue
		}
		lc.spend(1)
		f.box.PositionY = s.page.ContentBoxY()
		containingBlock := f.containingBlock
		if dx := s.page.ContentBoxX() - f.pageX; f.waited && dx != 0 {
			// The float waited for this page, whose page area can have
			// other margins than the page where the flow met the float,
			// such as a left page. The float keeps its place in the page
			// area.
			containingBlock = containingBlock.Copy()
			containingBlock.PositionX += dx
		}
		newBox, breaks := pageFloatLayout(lc, f.box, containingBlock, f.at, !f.scoped, absoluteBoxes, fixedBoxes)
		lc.unfitAtAnchor(newBox, f.at, f.split)
		switch {
		case f.split != nil && f.split.atFlow:
			// The table goes to the place of its anchor (D102).
			newBox.Translate(0, f.split.flowY+newBox.MarginTop-newBox.BorderBoxY(), false)
		case f.newBox != nil && isStr(newBox.Style.Get("float_overlap"), "avoid"):
			newBox.Translate(0, f.newBox.BorderBoxY()-newBox.BorderBoxY(), false)
		}
		newBox, resumeAt := lc.breakPlacedFloat(f.box, containingBlock, newBox, f.split, breaks, absoluteBoxes, fixedBoxes)
		if f.split != nil {
			// The flow stops before the anchor of a table that broke.
			s.before[i].broken = len(resumeAt) > 0
		}
		lc.addPageFloatShape(f.box, newBox)
		if len(resumeAt) > 0 {
			lc.addBrokenOutOfFlow(newBox, f.box, containingBlock, resumeAt)
			lc.markPageFloatRest(newBox)
		}
		if f.scoped {
			s.scoped = append(s.scoped, newBox)
		}
		boxes = append(boxes, newBox)
	}
	return boxes
}

// stopsBefore reports whether the flow stops before its child box, as box
// is the anchor of a page float that the page placed before its flow and
// that broke at the bottom of the page: the float itself, or the block of
// its line. The flow stops before the block of a float that goes to the
// next page with it too.
func (lc *layoutContext) stopsBefore(box *Box) bool {
	s := &lc.pageFloats
	if !s.flow || lc.lines.recorder != nil {
		return false
	}
	if slices.ContainsFunc(s.moved, func(f pageFloat) bool { return box.Element == f.block && box.IsInNormalFlow() }) {
		return true
	}
	return slices.ContainsFunc(s.before, func(f pageFloat) bool {
		if !f.broken || f.root.box != nil {
			return false
		}
		if f.anchor != nil {
			return box.Element == f.anchor && box.IsInNormalFlow()
		}
		return box == f.box
	})
}

// movedPageFloats returns the page floats of -ivy-float-follow: anchor that
// the laid out page placed before its flow, and whose block the flow of
// the page does not hold, as the float pushed it to the next page (D88).
func (lc *layoutContext) movedPageFloats(page *Box) []pageFloat {
	s := &lc.pageFloats
	if !slices.ContainsFunc(s.before, func(f pageFloat) bool { return f.block != nil }) {
		return nil
	}
	// held holds the elements of the boxes of the flow of the page, and
	// not those of the floats and of the absolute boxes.
	held := map[*Element]bool{}
	var walk func(*Box)
	walk = func(b *Box) {
		if b.IsFloated() || b.IsAbsolutelyPositioned() {
			return
		}
		held[b.Element] = true
		for _, child := range b.Children {
			walk(child)
		}
	}
	walk(page)
	var moved []pageFloat
	for _, f := range s.before {
		if f.block != nil && !held[f.block] {
			moved = append(moved, f)
		}
	}
	return moved
}

// placeLocalFloatsBefore lays out the page floats that the page places
// before the flow of the column or of the table cell whose formatting
// context the layout just created, of the root box root, and returns
// them. Each float gets the place in the column or in the cell that the
// first layout of the page gave it. The caller adds them to the children
// of the laid out root box.
func (lc *layoutContext) placeLocalFloatsBefore(root *Box, absoluteBoxes, fixedBoxes *[]*Box) []*Box {
	s := &lc.pageFloats
	if len(s.before) == 0 || !s.flow || lc.lines.recorder != nil {
		return nil
	}
	key, rootBox, ok := lc.pageFloatRoot()
	if !ok || rootBox != root || key.box == nil {
		return nil
	}
	var boxes []*Box
	for _, f := range s.before {
		if f.root != key {
			continue
		}
		lc.spend(1)
		newBox, _ := pageFloatLayout(lc, f.box, f.containingBlock, f.at, false, absoluteBoxes, fixedBoxes)
		newBox.Translate(root.ContentBoxX()+f.dx-newBox.PositionX, root.ContentBoxY()+f.dy-newBox.PositionY, false)
		lc.addPageFloatShape(f.box, newBox)
		boxes = append(boxes, newBox)
	}
	return boxes
}

// finishPageFloats returns the boxes of the page floats of the pages up to
// the page whose root box is root: done, the floats that the page placed
// before its flow, and the floats that the flow placed and that the page
// holds. A float whose anchor the page did not keep, such as the anchor in
// a line that went to the next page, is not on the page. It also keeps in
// above only the floats that the page holds.
func (lc *layoutContext) finishPageFloats(root *Box) []*Box {
	s := &lc.pageFloats
	s.flow = false
	if len(s.before) == 0 && len(s.placed) == 0 {
		return s.done
	}
	held := map[*Box]bool{}
	if len(s.placed) > 0 {
		root.Descendants(func(d *Box) bool {
			held[d] = true
			return true
		})
	}
	done := slices.Clip(s.done)
	for _, f := range s.before {
		done = append(done, f.box)
	}
	for _, f := range s.placed {
		if held[f.newBox] && !slices.Contains(done, f.box) {
			done = append(done, f.box)
		}
	}
	s.above = slices.DeleteFunc(s.above, func(f pageFloat) bool { return !held[f.newBox] })
	return done
}

// pageFloatLayout lays out the page float box of the containing block
// containingBlock without a page break, as the footnote area, and gives it
// its place on the page. When breaks is set, a table that does not fit in
// its area keeps its place, also when it passes the bottom of the page
// area, and the layout reports that breakPageFloat must break it there. A
// table at a position from its line or from its block never fits in its
// area, as it has none. Word moves a table at a position from the page or
// from the margin up until it fits, and breaks a table that is taller than
// its area (float-t-nofit.docx and libreoffice/docx/tdf172156.docx).
//
// Port: upstream places a float at the line of its anchor, below the
// floats before it and beside them. A page float is at the position of
// -ivy-float-position. A float that passes the bottom of its area moves up
// until it fits, but not above the top of the area. A negative length can
// put the float above the top of the area. The float keeps the
// side of its float value and its margins in its containing block. The
// layout does not move it for the other floats, so two page floats can
// cover each other, unless its -ivy-float-overlap is 'avoid'.
func pageFloatLayout(lc *layoutContext, box, containingBlock *Box, at floatAnchor, breaks bool, absoluteBoxes, fixedBoxes *[]*Box) (*Box, bool) {
	lc.enter()
	defer lc.leave()
	newBox, _ := floatBoxLayout(lc, box, containingBlock, absoluteBoxes, fixedBoxes, math.Inf(-1), nil, false)
	y := lc.pageFloatTop(newBox, at, true)
	breaks = breaks && newBox.IsTableWrapper && !lc.pageFloatFits(newBox)
	if top := lc.pageFloatTop(newBox, at, false); breaks && top < lc.pageBottom {
		y = top
	}
	x := containingBlock.ContentBoxX()
	if floatsRight(newBox) {
		x += containingBlock.Width - newBox.MarginWidth()
	}
	newBox.Translate(x-newBox.PositionX, y-newBox.MarginTop-newBox.PositionY, false)
	return newBox, breaks
}

// pageFloatFits reports whether the laid out page float box is not taller
// than the area of its -ivy-float-position: the page box or the page area.
// A float at a position from its line or from its block has no area.
func (lc *layoutContext) pageFloatFits(box *Box) bool {
	page := lc.pageFloats.page
	t, _ := box.Style.Get("float_position").(Tuple)
	if page == nil || len(t) != 2 {
		return true
	}
	switch {
	case isStr(t[0], "page"):
		return box.BorderHeight() <= page.MarginHeight()+1e-6
	case isStr(t[0], "margin"):
		return box.BorderHeight() <= page.Height+1e-6
	}
	return false
}

// breakPageFloat breaks the laid out page float newBox of the box box and
// of the containing block containingBlock at the bottom of the page area,
// when it is a table that starts above the bottom and passes it, as Word
// breaks a floating table. It returns the box on the page and where the
// rest resumes, or newBox and nil. When the first row of the body of the
// table, or its part before a break, does not fit on the page, a table
// that is not taller than the page area moves up until it fits instead,
// and does not break. A table that the layout cannot break stays at its
// place. The float of a column or of a cell does not break.
func (lc *layoutContext) breakPageFloat(box, containingBlock, newBox *Box, absoluteBoxes, fixedBoxes *[]*Box) (*Box, skipStack) {
	top := newBox.BorderBoxY()
	page := lc.pageFloats.page
	if !newBox.IsTableWrapper || page == nil || top >= lc.pageBottom || top+newBox.BorderHeight() <= lc.pageBottom+1e-6 {
		return newBox, nil
	}
	limit := wholeRowRoom(newBox, lc.pageBottom-top, lc.pageEdge-top)
	if limit >= newBox.BorderHeight()-1e-6 {
		return newBox, nil
	}
	lc.enter()
	defer lc.leave()
	// The table is laid out again at its place, so that the rows that fit
	// stay on the page.
	removePlaceholders(lc, []*Box{newBox}, absoluteBoxes, fixedBoxes)
	x, y := newBox.PositionX, newBox.PositionY
	box.PositionY = y
	brokenBox, resumeAt := floatBoxLayout(lc, box, containingBlock, absoluteBoxes, fixedBoxes, min(lc.pageBottom-top-limit, 0), nil, false)
	if row := firstBodyRow(brokenBox); len(resumeAt) > 0 && newBox.BorderHeight() <= page.Height && limit <= lc.pageBottom-top+1e-6 &&
		(row == nil || row.BorderBoxY()+row.BorderHeight() > lc.pageBottom+1e-6) {
		removePlaceholders(lc, []*Box{brokenBox}, absoluteBoxes, fixedBoxes)
		y += min(lc.pageBottom-newBox.BorderHeight()-top, 0)
		box.PositionY = y
		brokenBox, _ = floatBoxLayout(lc, box, containingBlock, absoluteBoxes, fixedBoxes, math.Inf(-1), nil, false)
		resumeAt = nil
	}
	brokenBox.Translate(x-brokenBox.PositionX, y-brokenBox.PositionY, false)
	return brokenBox, resumeAt
}

// splitsAtAnchor reports whether the laid out page float box is a table of
// -ivy-float-break: anchor at a position from the page or from the page
// area, whose page keeps the rows that fit below its anchor (D102).
func (lc *layoutContext) splitsAtAnchor(box *Box) bool {
	if !box.IsTableWrapper || lc.pageFloats.page == nil || isStr(box.Style.Get("float_break"), "area") {
		return false
	}
	t, _ := box.Style.Get("float_position").(Tuple)
	return len(t) == 2 && (isStr(t[0], "page") || isStr(t[0], "margin"))
}

// unfitAtAnchor moves the laid out table newBox back to the place that its
// -ivy-float-position gives, when it does not fit below its anchor. Such a
// table breaks there, and does not move up to fit in its area (D102).
func (lc *layoutContext) unfitAtAnchor(newBox *Box, at floatAnchor, split *anchorSplit) {
	if split == nil || split.height <= split.room+1e-6 {
		return
	}
	newBox.Translate(0, lc.pageFloatTop(newBox, at, false)-newBox.BorderBoxY(), false)
}

// breakPlacedFloat breaks the laid out page float newBox of the box box and
// of the containing block containingBlock at its place. A table of split
// that does not fit below its anchor keeps the rows that fit there, see
// breakAtAnchor. Else a float that breaks, as pageFloatLayout reports,
// breaks at the bottom of the page area, see breakPageFloat. It returns
// the box on the page and where the rest resumes, or nil.
func (lc *layoutContext) breakPlacedFloat(box, containingBlock, newBox *Box, split *anchorSplit, breaks bool, absoluteBoxes, fixedBoxes *[]*Box) (*Box, skipStack) {
	switch {
	case split != nil && split.height > split.room+1e-6:
		return lc.breakAtAnchor(box, containingBlock, newBox, split.room, absoluteBoxes, fixedBoxes)
	case breaks:
		return lc.breakPageFloat(box, containingBlock, newBox, absoluteBoxes, fixedBoxes)
	}
	return newBox, nil
}

// breakAtAnchor lays out again the table newBox of the box box and of the
// containing block containingBlock at its place, and keeps the rows that
// fit in the space room below its top, and above the bottom of the page
// area. The first row stays when it does not fit (D102). The text wraps
// around the part on the page as if the whole table were there, down to
// the bottom of the page area, as Word wraps the text of
// float-t-late.docx. It returns the box on the page and where the rest
// resumes, or nil.
func (lc *layoutContext) breakAtAnchor(box, containingBlock, newBox *Box, room float64, absoluteBoxes, fixedBoxes *[]*Box) (*Box, skipStack) {
	lc.enter()
	defer lc.leave()
	top := newBox.BorderBoxY()
	wrapBottom := min(top+newBox.BorderHeight(), lc.pageBottom)
	removePlaceholders(lc, []*Box{newBox}, absoluteBoxes, fixedBoxes)
	x, y := newBox.PositionX, newBox.PositionY
	box.PositionY = y
	bottomSpace := max(lc.pageBottom-top-room, 0)
	if limit := wholeRowRoom(newBox, lc.pageBottom-top-bottomSpace, lc.pageEdge-top); limit > lc.pageBottom-top-bottomSpace {
		bottomSpace = lc.pageBottom - top - limit
	}
	brokenBox, resumeAt := floatBoxLayout(lc, box, containingBlock, absoluteBoxes, fixedBoxes, bottomSpace, nil, false)
	brokenBox.Translate(x-brokenBox.PositionX, y-brokenBox.PositionY, false)
	if bottom := brokenBox.BorderBoxY() + brokenBox.BorderHeight(); len(resumeAt) > 0 && wrapBottom > bottom {
		brokenBox.MarginBottom += wrapBottom - bottom
	}
	return brokenBox, resumeAt
}

// wholeRowRoom returns the space below the top of the laid out table
// newBox that its page keeps, for the space room: room, or the bottom of
// the row of the body that starts in room and ends below it, when the
// table has -ivy-float-break: anchor-overflow and that row ends above edge,
// the space to the bottom edge of the page. Word keeps such a row of a
// floating table of compatibility mode 14 whole, and lets it pass the
// bottom of the page area into the margin
// (libreoffice/docx/floattable-compat14.docx). It splits a row that is
// longer (libreoffice/docx/floattable-table-row-keep.docx).
func wholeRowRoom(newBox *Box, room, edge float64) float64 {
	if !isStr(newBox.Style.Get("float_break"), "anchor-overflow") {
		return room
	}
	top := 0.0
	for _, bottom := range rowBottoms(newBox) {
		if bottom > room+1e-6 {
			if top < room-1e-6 && bottom <= edge+1e-6 {
				return bottom
			}
			break
		}
		top = bottom
	}
	return room
}

// rowBottoms returns the bottom of each row of the body of the laid out
// table box, from the top of its border box.
func rowBottoms(box *Box) []float64 {
	var bottoms []float64
	top := box.BorderBoxY()
	var walk func(*Box)
	walk = func(b *Box) {
		for _, child := range b.Children {
			switch {
			case child.table().IsHeader || child.table().IsFooter:
			case child.Kind == KindTableRow:
				bottoms = append(bottoms, child.BorderBoxY()+child.BorderHeight()-top)
			default:
				walk(child)
			}
		}
	}
	walk(box)
	return bottoms
}

// meetAnchor records the space between the place y of the anchor of the
// table box in the flow and the bottom of the page area, when box is a
// table of -ivy-float-break: anchor that the page placed before its flow
// (D102).
func (lc *layoutContext) meetAnchor(box *Box, y float64) {
	s := &lc.pageFloats
	if !s.flow || lc.lines.recorder != nil {
		return
	}
	if !slices.ContainsFunc(s.before, func(f pageFloat) bool { return f.box == box && f.split != nil }) {
		return
	}
	if s.rooms == nil {
		s.rooms = map[*Box]float64{}
	}
	s.rooms[box] = lc.pageBottom - y
}

// nextAnchorSplits returns the page floats before, which the layout of the
// page just placed before its flow, for the next layout of the page, and
// whether the page needs it. A table of -ivy-float-break: anchor whose
// rows do not fit below its anchor in this layout takes the rows that fit
// there, once. When the rows change again, when its anchor left the page,
// or when last is set, the table goes to the place of its anchor in the
// first layout of the page instead, with the rows that fit below it
// (D102).
func (lc *layoutContext) nextAnchorSplits(before []pageFloat, last bool) ([]pageFloat, bool) {
	rooms := lc.pageFloats.rooms
	var next []pageFloat
	for i, f := range before {
		if f.split == nil || f.split.atFlow {
			continue
		}
		room, met := rooms[f.box]
		rows := f.split.keptRows(room)
		if met && rows == f.split.rows {
			continue
		}
		if next == nil {
			next = slices.Clone(before)
		}
		split := *f.split
		if !met || split.fixed || last {
			split.atFlow, split.room = true, split.first
			split.rows = split.keptRows(split.first)
		} else {
			split.fixed, split.room, split.rows = true, room, rows
		}
		next[i].split = &split
	}
	if next == nil {
		return before, false
	}
	return next, true
}

// firstBodyRow returns the first row of the laid out table box that is not
// in a header or a footer, or nil.
func firstBodyRow(box *Box) *Box {
	for _, child := range box.Children {
		switch {
		case child.table().IsHeader || child.table().IsFooter:
		case child.Kind == KindTableRow:
			return child
		default:
			if row := firstBodyRow(child); row != nil {
				return row
			}
		}
	}
	return nil
}

// avoidPageFloats moves the laid out page float newBox of the box box down
// until its border box covers no border box of the page floats before it
// on the page, for -ivy-float-overlap: avoid. The floats before it are the
// floats that the flow met before it. The box moves below each float that
// it covers, so it moves at most once for each float. It can pass the
// bottom of its area.
//
// LibreOffice 26.8 moves a table with w:tblOverlap 'never' in the same
// way, also below a table that allows the overlap. Word is not measured.
func (lc *layoutContext) avoidPageFloats(box, newBox *Box) {
	list := lc.currentShapes()
	if list == nil {
		return
	}
	s := &lc.pageFloats
	// index returns the place of a page float in the order of the first
	// layout of the page.
	index := func(b *Box) int {
		if i := slices.Index(s.order, b); i >= 0 {
			return i
		}
		return len(s.order)
	}
	for moved := true; moved; {
		moved = false
		for _, other := range list.boxes {
			src := s.sources[other]
			if src == nil || src == box || s.order != nil && index(src) >= index(box) || !bordersCross(newBox, other) {
				continue
			}
			lc.spend(1)
			newBox.Translate(0, other.BorderBoxY()+other.BorderHeight()-newBox.BorderBoxY(), false)
			moved = true
		}
	}
}

// bordersCross reports whether the border boxes of a and b cover a common
// area.
func bordersCross(a, b *Box) bool {
	const eps = 1e-6
	return a.BorderBoxX()+eps < b.BorderBoxX()+b.BorderWidth() && b.BorderBoxX()+eps < a.BorderBoxX()+a.BorderWidth() &&
		a.BorderBoxY()+eps < b.BorderBoxY()+b.BorderHeight() && b.BorderBoxY()+eps < a.BorderBoxY()+a.BorderHeight()
}

// pageFloatTop returns the top of the border box of the laid out page
// float box, from its -ivy-float-position on the page of the state. A
// position from the line or from the block of the float, at, is not above
// the top of its formatting context. When fit is set, a float that passes
// the bottom of its area moves up until it fits.
func (lc *layoutContext) pageFloatTop(box *Box, at floatAnchor, fit bool) float64 {
	page := lc.pageFloats.page
	t, _ := box.Style.Get("float_position").(Tuple)
	if page == nil || len(t) != 2 {
		return box.BorderBoxY()
	}
	if isStr(t[0], "line") || isStr(t[0], "block") {
		v, _ := t[1].(Float)
		top := at.block
		if isStr(t[0], "line") {
			top = at.line
		}
		return max(top+float64(v), at.root)
	}
	top, bottom := page.ContentBoxY(), page.ContentBoxY()+page.Height
	if isStr(t[0], "page") {
		top, bottom = page.PositionY, page.PositionY+page.MarginHeight()
	}
	height := box.BorderHeight()
	var y float64
	switch v := t[1].(type) {
	case Float:
		y = top + float64(v)
	case String:
		switch v {
		case "center":
			y = top + (bottom-top-height)/2
		case "bottom":
			y = bottom - height
		default:
			y = top
		}
	}
	if fit && y+height > bottom {
		y = min(y, max(bottom-height, top))
	}
	if _, ok := t[1].(String); ok {
		// A float at the center or at the bottom of an area that is
		// lower than the float starts at the top of the area.
		y = max(y, top)
	}
	return y
}

// pageScoped reports whether the page float box of a column belongs to
// the page: it has -ivy-float-scope: page and a position from the page or
// from the page area (D98).
func pageScoped(box *Box) bool {
	if !isStr(box.Style.Get("float_scope"), "page") {
		return false
	}
	t, _ := box.Style.Get("float_position").(Tuple)
	return len(t) == 2 && (isStr(t[0], "page") || isStr(t[0], "margin"))
}

// pageAreaBlock returns a copy of the containing block containingBlock of a
// float that belongs to the page, whose content box has the left edge and
// the width of the page area of the page box page (D98).
func pageAreaBlock(containingBlock, page *Box) *Box {
	block := containingBlock.Copy()
	block.MarginLeft, block.MarginRight = 0, 0
	block.PaddingLeft, block.PaddingRight = 0, 0
	block.BorderLeftWidth, block.BorderRightWidth = 0, 0
	block.PositionX, block.Width = page.ContentBoxX(), page.Width
	return block
}

// floatsRight reports whether the float box floats to the right of its
// containing block.
func floatsRight(box *Box) bool {
	floatValue := box.Style.Get("float")
	direction := box.Style.Get("direction")
	return isStr(floatValue, "right") ||
		(isStr(direction, "ltr") && isStr(floatValue, "inline-end")) ||
		(isStr(direction, "rtl") && isStr(floatValue, "inline-start"))
}

// lastOrdinaryShape returns the last excluded shape of shapes that is not
// a page float or the copy of a float of a column before, or nil.
func (lc *layoutContext) lastOrdinaryShape(shapes []*Box) *Box {
	for i := len(shapes) - 1; i >= 0; i-- {
		if !lc.pageFloats.shapes[shapes[i]] && !lc.isColumnFloat(shapes[i]) {
			return shapes[i]
		}
	}
	return nil
}
