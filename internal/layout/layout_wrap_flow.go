// This file is not a port. It lays out the lines next to a float of
// -ivy-wrap-flow, as a word processor wraps the text on both sides of a
// picture or on one side of it (D63). Upstream has no such property.
//
// A line next to such a float has rooms: the parts of the line between the
// floats. The layout puts a line in the first room that holds its minimum
// width. When the line ends, the next line goes in the next room at the
// same height. When no room is left, the next line starts below the row.
// Each part of a row is a line box of its own.

package layout

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// minRoomWidth is the width in pixels of the narrowest room that holds
// text next to a float of -ivy-wrap-flow: 0.25 inch. LibreOffice 26.8
// puts text in a room of any width that holds the first word of the line,
// such as a room of 4 points that holds an "i" of 12 points. The pages of
// Word of the corpus have no such room, so the width of Word is not
// measured (D63).
const minRoomWidth = 24

// lineRow is a row of lines next to a float of -ivy-wrap-flow: the height
// y of the row, the room from start to end of the last line of the row,
// and the bottom of the row. The next line of the row goes in a room after
// that one, at the height y. When no such room holds the line, the line
// goes to the bottom of the row. bandY and bandH are the top and the
// height of the text of the first line of the row (lineTextBand), and
// baseline is the height of its baseline. A word processor sets the parts
// of a row on one baseline. So each line of the row is cut next to that
// text, and a line with a lower strut sees the rooms of the row and goes
// down to the baseline of the row.
type lineRow struct {
	y, start, end, bottom float64
	bandY, bandH          float64
	baseline              float64
}

// room is a part of a line between the floats, from start to end.
type room struct {
	start, end float64
}

// wrapFlow returns the keyword and the distance of -ivy-wrap-flow of a
// float, or "" for auto.
func wrapFlow(box *Box) (string, float64) {
	t, ok := box.Style.Get("wrap_flow").(Tuple)
	if !ok || len(t) < 2 {
		return "", 0
	}
	return str(t[0]), num(t[1])
}

// wrapMargin reports whether a float of -ivy-wrap-flow has the keyword
// margin: a line that starts after the float, when the float covers the
// start of the line, starts after the float, its distance and the margin
// of its paragraph at the start side, as LibreOffice 26.8 starts it (D63).
func wrapMargin(box *Box) bool {
	t, ok := box.Style.Get("wrap_flow").(Tuple)
	return ok && len(t) == 3 && isStr(t[2], "margin")
}

// wrapTouch is the distance in pixels by which a polygon of the keyword
// line can pass above the top of a line and still cut it: a polygon whose
// bottom is at the top of the line cuts the line. Word 2013 and later cuts
// the line below a polygon that ends at its top, and not the line below a
// polygon that ends 1 point above it (the probes ra-t-00, ra-t-36 and
// sd-t-m1 of unit c183, round 31). The distance takes the small errors
// of the sums of the heights of the lines and of the floats.
const wrapTouch = 0.05

// wrapShape returns the points of the polygon of -ivy-wrap-shape of a
// float, x and y in pixels from the top left corner of its border box, or
// nil for none. A percentage is of the width or of the height of the
// border box.
func wrapShape(box *Box) []float64 {
	t, ok := box.Style.Get("wrap_shape").(Tuple)
	if ok && len(t) > 0 && isStr(t[len(t)-1], "line") {
		t = t[:len(t)-1]
	}
	if !ok || len(t) < 6 || len(t)%2 != 0 {
		return nil
	}
	points := make([]float64, len(t))
	for i, v := range t {
		switch v := v.(type) {
		case Float:
			points[i] = float64(v)
		case Dimension:
			if v.Unit != "%" {
				return nil
			}
			size := box.BorderWidth()
			if i%2 == 1 {
				size = box.BorderHeight()
			}
			points[i] = v.Value * size / 100
		default:
			return nil
		}
	}
	return points
}

// wrapShapeLine reports whether the polygon of -ivy-wrap-shape of a float
// has the keyword line.
func wrapShapeLine(box *Box) bool {
	t, ok := box.Style.Get("wrap_shape").(Tuple)
	return ok && len(t) > 0 && isStr(t[len(t)-1], "line")
}

// polygonSpan returns the part of the polygon of points, at x0 and y0, that
// is next to a line box at the height y and h high: the left and the right
// of the part, and the bottom of the polygon. ok is false when the
// polygon is not next to the line box, by the rule of collides.
func polygonSpan(points []float64, x0, y0, y, h float64) (start, end, bottom float64, ok bool) {
	n := len(points) / 2
	top, bottom := math.Inf(1), math.Inf(-1)
	for i := range n {
		top, bottom = min(top, y0+points[2*i+1]), max(bottom, y0+points[2*i+1])
	}
	if !collides(top, bottom, y, h) {
		return 0, 0, bottom, false
	}
	// the part of each edge between the top and the bottom of the line
	// box gives the part of the polygon next to it
	lo, hi := max(y, top), min(y+h, bottom)
	start, end = math.Inf(1), math.Inf(-1)
	for i := range n {
		j := (i + 1) % n
		x1, y1 := x0+points[2*i], y0+points[2*i+1]
		x2, y2 := x0+points[2*j], y0+points[2*j+1]
		a, b := max(min(y1, y2), lo), min(max(y1, y2), hi)
		if a > b {
			continue
		}
		if y1 == y2 {
			start, end = min(start, x1, x2), max(end, x1, x2)
			continue
		}
		for _, v := range [2]float64{a, b} {
			x := x1 + (x2-x1)*(v-y1)/(y2-y1)
			start, end = min(start, x), max(end, x)
		}
	}
	if start > end {
		return 0, 0, bottom, false
	}
	return start, end, bottom, true
}

// wrapsFlow reports whether a float of the current formatting context has
// -ivy-wrap-flow.
func (lc *layoutContext) wrapsFlow() bool {
	for _, shape := range lc.excludedShapes() {
		if side, _ := wrapFlow(shape); side != "" {
			return true
		}
	}
	return false
}

// collides reports whether a shape from top to bottom is next to a box
// from y to y+h. It is the test of avoid_collisions in upstream.
func collides(top, bottom, y, h float64) bool {
	return (top < y && y < bottom) ||
		(top < y+h && y+h < bottom) ||
		(top >= y && bottom <= y+h)
}

// lineRooms returns the rooms of a line box at the height y and h high, in
// the order of the text of the containing block, and the bottoms of the
// floats next to it. The floats without -ivy-wrap-flow bound the line, as
// in avoidCollisions. A float with -ivy-wrap-flow cuts the line at its
// border box and its distance, or at the part of the polygon of its
// -ivy-wrap-shape next to the text of the line (textBand) and its
// distance. A polygon of the keyword line cuts the line next to the band
// of multipleBand, as a rectangle does, and also when its bottom is at the
// top of the line (wrapTouch). A room narrower than minRoomWidth next to
// such a float holds no text. bounds is the room of the line without the
// floats of -ivy-wrap-flow. laidOut reports that box is a line that the
// layout laid out, whose text has its place in the line (lineTextBand).
// When row is not nil, the line is a part of the row, and a polygon cuts
// it next to the text of the row.
func (lc *layoutContext) lineRooms(box, containingBlock *Box, y, h float64, laidOut bool, row *lineRow) (rooms []room, bottoms []float64, bounds room) {
	ltr := containingDirection(containingBlock) == "ltr"
	left, right := containingBlock.ContentBoxX(), containingBlock.ContentBoxX()+containingBlock.Width
	left += box.MarginLeft
	right -= box.MarginRight
	type cut struct {
		side       string
		start, end float64
		margin     bool
	}
	var cuts []cut
	for _, shape := range lc.excludedShapes() {
		side, distance := wrapFlow(shape)
		if side == "" {
			top, bottom := shape.PositionY, shape.PositionY+shape.MarginHeight()
			if !collides(top, bottom, y, h) {
				continue
			}
			bottoms = append(bottoms, bottom)
			switch floatValue := str(shape.Style.Get("float")); {
			case floatValue == "left", floatValue == "inline-start" && ltr, floatValue == "inline-end" && !ltr:
				left = max(left, shape.PositionX+shape.MarginWidth())
			case floatValue == "right", floatValue == "inline-end" && ltr, floatValue == "inline-start" && !ltr:
				right = min(right, shape.PositionX)
			}
			continue
		}
		x, top := shape.BorderBoxX(), shape.BorderBoxY()
		start, end, bottom := x, x+shape.BorderWidth(), top+shape.BorderHeight()
		if points := wrapShape(shape); points != nil {
			var ok bool
			ty, th := textBand(box, y, h)
			line := wrapShapeLine(shape)
			switch {
			case line:
				ty, th = multipleBand(box, y, h)
				ty, th = ty-wrapTouch, th+wrapTouch
			case row != nil:
				ty, th = row.bandY, row.bandH
			case laidOut:
				ty, th = lineTextBand(box, y, h)
			}
			if start, end, bottom, ok = polygonSpan(points, x, top, ty, th); !ok {
				continue
			}
			if line {
				// A line at the bottom of the polygon still touches it,
				// so a line that goes below the polygon goes a little
				// lower.
				bottom += wrapTouch
			}
		} else if by, bh := multipleBand(box, y, h); !collides(top, bottom, by, bh) {
			continue
		}
		bottoms = append(bottoms, bottom)
		cuts = append(cuts, cut{side, start - distance, end + distance, wrapMargin(shape)})
	}
	bounds = room{left, right}
	if len(cuts) == 0 {
		return []room{bounds}, bottoms, bounds
	}
	free := []room{bounds}
	for _, c := range cuts {
		// A float of the keyword margin that covers the start of the
		// line moves the text after it by the margin of the paragraph at
		// the start side.
		if c.margin {
			marginLeft, marginRight := paragraphMargins(containingBlock)
			if ltr && c.start <= left && c.end > left {
				c.end += max(marginLeft, 0)
			} else if !ltr && c.end >= right && c.start < right {
				c.start -= max(marginRight, 0)
			}
		}
		// start and end keep the text on one side of the float: the side
		// of the start or of the end of the line
		switch {
		case c.side == "start" && ltr, c.side == "end" && !ltr:
			c.end = math.Inf(1)
		case c.side == "end" && ltr, c.side == "start" && !ltr:
			c.start = math.Inf(-1)
		case c.side == "maximum":
			if c.start-left >= right-c.end {
				c.end = math.Inf(1)
			} else {
				c.start = math.Inf(-1)
			}
		}
		var next []room
		for _, r := range free {
			if c.end <= r.start || c.start >= r.end {
				next = append(next, r)
				continue
			}
			if c.start > r.start {
				next = append(next, room{r.start, c.start})
			}
			if c.end < r.end {
				next = append(next, room{c.end, r.end})
			}
		}
		free = next
	}
	for _, r := range free {
		if r.end-r.start >= minRoomWidth {
			rooms = append(rooms, r)
		}
	}
	slices.SortFunc(rooms, func(a, b room) int {
		if ltr {
			return cmp.Compare(a.start, b.start)
		}
		return cmp.Compare(b.start, a.start)
	})
	return rooms, bottoms, bounds
}

// textBand returns the top and the height of the text of the line box
// box at the height y and h high. A line of -ivy-line-multiple 1 that is
// higher than its text, such as a line of at least a height of Word, has
// all its extra space above the text (leadingShift). Word keeps such a
// line at full width beside the polygon of a picture that only that space
// overlaps, in a file in the mode of Word 2010 or earlier
// (libreoffice/docx/tdf97090.docx). In the mode of Word 2013, Word cuts
// it, see the keyword line of -ivy-wrap-shape. Another line returns
// multipleBand.
func textBand(box *Box, y, h float64) (float64, float64) {
	m, _, ok := lineMultipleOf(box.Style)
	if !ok || m != 1 || lineMultipleHas(box.Style, "center") {
		return multipleBand(box, y, h)
	}
	textHeight := strutTextHeight(box.Style)
	if textHeight <= 0 || textHeight >= h {
		return y, h
	}
	return y + h - textHeight, textHeight
}

// multipleBand returns the top and the height of the line box box at the
// height y and h high without the extra space of -ivy-line-multiple below
// its text. A line of a multiple m above 1 has the part of its height above
// a single line below its text, see lastLineSpace. Word keeps a line at
// full width beside a float that only that space overlaps, for a
// rectangle and for a polygon, as the c183 probe of round 31 shows for
// lines of 1.5 and 2. Another line returns y and h. A line of an exact
// height or of at least a height is cut by a rectangle next to its whole
// height, also above its text.
func multipleBand(box *Box, y, h float64) (float64, float64) {
	m, _, ok := lineMultipleOf(box.Style)
	if !ok || m <= 1 || lineMultipleHas(box.Style, "center") {
		return y, h
	}
	return y, h / m
}

// lineTextBand is textBand for the line box line that the layout laid
// out, at the height y and h high: the top and the height of its text and
// of its atomic inline boxes. Word cuts a line beside the polygon of a
// picture only next to its text. The text of a line can sit higher than
// textBand gives, such as the text of a line that the strut of a font of
// East Asia makes higher. Its line then holds a word that fits beside the
// polygon at the height of the text, as in column 3 of
// libreoffice/docx/mixed-orientation.docx. A line without text returns
// textBand.
func lineTextBand(line *Box, y, h float64) (float64, float64) {
	top, bottom := math.Inf(1), math.Inf(-1)
	for _, d := range line.descendantsList() {
		var t, b float64
		switch {
		case d.Kind == KindText && strings.TrimSpace(d.Text) != "":
			t, b = d.PositionY, d.PositionY+d.Height
		case d.IsAtomicInlineLevel():
			t, b = d.PositionY, d.PositionY+d.MarginHeight()
		default:
			continue
		}
		top, bottom = min(top, t), max(bottom, b)
	}
	if top >= bottom {
		return textBand(line, y, h)
	}
	top = min(max(top-line.PositionY, 0), h)
	bottom = min(max(bottom-line.PositionY, top), h)
	if bottom <= top {
		return textBand(line, y, h)
	}
	return y + top, bottom - top
}

// textBaseline returns the height of the lowest baseline of the text of
// the line box line, or the baseline of the line when it has no text. The
// text of a line can sit below the baseline of the line, such as a text
// of vertical-align bottom beside a taller inline box.
func textBaseline(line *Box) float64 {
	baseline := math.Inf(-1)
	for _, d := range line.descendantsList() {
		if d.Kind == KindText && strings.TrimSpace(d.Text) != "" {
			baseline = max(baseline, d.PositionY+d.Baseline)
		}
	}
	if math.IsInf(baseline, -1) {
		return line.PositionY + line.Baseline
	}
	return baseline
}

// paragraphMargins returns the margins at the left and at the right of the
// block of the lines of containingBlock: its own margins, or the margins of
// its parent when it is an anonymous block, such as the block of the lines
// of a paragraph that starts with a float.
func paragraphMargins(containingBlock *Box) (left, right float64) {
	s := containingBlock.Style
	if s.kind != kindAnonymous || s.ParentStyle == nil {
		return containingBlock.MarginLeft, containingBlock.MarginRight
	}
	p := s.ParentStyle
	return usedPercentage(p.Get("margin_left"), p, containingBlock.Width), usedPercentage(p.Get("margin_right"), p, containingBlock.Width)
}

// after reports whether the room r is after the room of the last line of
// the row, in the order of the text.
func (row *lineRow) after(r room, ltr bool) bool {
	if ltr {
		return r.start >= row.end
	}
	return r.end <= row.start
}

// avoidRooms is avoidCollisions for a line box when a float of the
// formatting context has -ivy-wrap-flow. It returns the position and the
// available width of the first room that holds the width of the line
// box. When row is not nil and the line box is at the height of the row,
// the room is after the room of the last line of the row. When no such
// room holds the line box, the line box goes to the bottom of the row.
// When no room holds it, it goes below the floats next to it, as in
// avoidCollisions. laidOut is the argument of lineRooms.
func (lc *layoutContext) avoidRooms(box, containingBlock *Box, row *lineRow, laidOut bool) (positionX, positionY, availableWidth float64) {
	ltr := containingDirection(containingBlock) == "ltr"
	positionY = box.BorderBoxY()
	// The spaces at the end of a line of pre-wrap hang past the end of
	// its room, as at the end of a column, so a room holds a line that
	// fits without them, such as a line of a word processor beside a shape
	// in another column (libreoffice/docx/mixed-orientation.docx).
	boxWidth, boxHeight := max(box.BorderWidth()-lineHang(lc, box), 0), box.BorderHeight()
	var chosen room
	for {
		lc.spend(1)
		inRow := row != nil && positionY == row.y
		var bandRow *lineRow
		h := boxHeight
		if inRow {
			// The line goes down to the baseline of the row, so it is
			// next to the floats of the whole row.
			bandRow, h = row, max(boxHeight, row.bottom-row.y)
		}
		rooms, bottoms, bounds := lc.lineRooms(box, containingBlock, positionY, h, laidOut, bandRow)
		found := false
		for _, r := range rooms {
			if (!inRow || row.after(r, ltr)) && r.end-r.start >= boxWidth {
				chosen, found = r, true
				break
			}
		}
		if found {
			break
		}
		if inRow && row.bottom > positionY {
			positionY = row.bottom
			continue
		}
		next := math.Inf(1)
		for _, bottom := range bottoms {
			if bottom > positionY {
				next = min(next, bottom)
			}
		}
		if !math.IsInf(next, 1) {
			positionY = next
			continue
		}
		// No solution, the box goes here
		chosen = bounds
		for _, r := range rooms {
			if !inRow || row.after(r, ltr) {
				chosen = r
				break
			}
		}
		break
	}
	positionX = chosen.start
	if !ltr {
		// The position of the line is the position of the cursor, at the
		// right bound.
		positionX = chosen.end
	}
	return positionX - box.MarginLeft, positionY - box.MarginTop, chosen.end - chosen.start
}

// lineCollisions is avoidCollisions for a line box, or avoidRooms when a
// float of the formatting context has -ivy-wrap-flow. rooms reports the
// second case. laidOut is the argument of lineRooms.
func (lc *layoutContext) lineCollisions(box, containingBlock *Box, row *lineRow, laidOut bool) (positionX, positionY, availableWidth float64, rooms bool) {
	if lc.wrapsFlow() {
		positionX, positionY, availableWidth = lc.avoidRooms(box, containingBlock, row, laidOut)
		return positionX, positionY, availableWidth, true
	}
	positionX, positionY, availableWidth = avoidCollisions(lc, box, containingBlock, false)
	return positionX, positionY, availableWidth, false
}

// rowAfter returns the row of the line when a room after the room from
// start to end of the line is next to a float of -ivy-wrap-flow, at the
// height of the line, or nil. last is the row of the line, or nil. A
// line that is a part of the row last keeps the text of its first line.
func (lc *layoutContext) rowAfter(line, containingBlock *Box, start, end float64, last *lineRow) *lineRow {
	if line.Height <= 0 {
		return nil
	}
	ltr := containingDirection(containingBlock) == "ltr"
	row := &lineRow{y: line.PositionY, start: start, end: end}
	if last != nil && last.y == line.PositionY {
		row.bandY, row.bandH, row.baseline = last.bandY, last.bandH, last.baseline
	} else {
		last = nil
		row.bandY, row.bandH = lineTextBand(line, line.PositionY, line.Height)
		row.baseline = textBaseline(line)
	}
	rooms, _, _ := lc.lineRooms(line, containingBlock, line.PositionY, line.Height, true, last)
	for _, r := range rooms {
		if row.after(r, ltr) {
			return row
		}
	}
	return nil
}

// lineFloatState holds the floats of -ivy-wrap-flow that the layout of a
// line placed. A float of the line keeps its place when the layout lays
// out the line again.
type lineFloatState struct {
	// active is set while getNextLinebox lays out a line.
	active bool
	// placed maps the box of the tree of a float of the line to its laid
	// out box.
	placed map[*Box]*Box
	// added holds the floats that the current try of the line placed for
	// the first time.
	added []*Box
}

// wrapsLine reports whether the line places the float box of
// -ivy-wrap-flow at once, and lays out its text in the rooms next to it.
// waiting holds the floats that wait for the end of the line, which keep
// their order.
func (lc *layoutContext) wrapsLine(box *Box, waiting []*Box) bool {
	side, _ := wrapFlow(box)
	return side != "" && lc.lineFloats.active && len(waiting) == 0
}

// lineWrapFloat lays out the float box of -ivy-wrap-flow of a line, of the
// containing block containingBlock, at its place, or returns the box that
// an earlier try of the line laid out. That box is again an excluded shape
// of the formatting context.
func (lc *layoutContext) lineWrapFloat(box, containingBlock *Box, absoluteBoxes, fixedBoxes *[]*Box, bottomSpace float64) *Box {
	s := &lc.lineFloats
	if placed, ok := s.placed[box]; ok {
		if !slices.Contains(lc.excludedShapes(), placed) {
			lc.appendExcludedShape(placed)
		}
		return placed
	}
	newBox, resumeAt := floatLayout(lc, box, containingBlock, absoluteBoxes, fixedBoxes, bottomSpace, nil)
	if len(resumeAt) > 0 {
		lc.addBrokenOutOfFlow(box, box, containingBlock, resumeAt)
	}
	if s.placed == nil {
		s.placed = map[*Box]*Box{}
	}
	s.placed[box] = newBox
	s.added = append(s.added, newBox)
	return newBox
}
