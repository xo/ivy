// This file is not a port. It turns the text of a table cell by 90
// degrees, as Word and LibreOffice turn the text of a cell with the text
// direction btLr or tbRl. Upstream has no -ivy-text-turn.

package layout

// turnedBottomSpace is the bottom space of the layout of the content of a
// turned cell. The content never breaks across pages, so the space is far
// above the page.
const turnedBottomSpace = -1e7

// cellTurn holds the layout of the content of a table cell whose text
// -ivy-text-turn turns.
type cellTurn struct {
	// original is the cell before its layout, which tableLayout lays out
	// again when the row is higher than the lines of the cell.
	original *Box
	// turn is "left", which turns the text by 90 degrees counterclockwise,
	// or "right", which turns it clockwise. align is the vertical-align of
	// the cell, which places the turned text across the cell.
	turn, align string
	// length is the length of the lines of the content, and thickness the
	// height of the content before the turn.
	length, thickness float64
	// paddingBottom is the bottom padding of the cell before tableLayout
	// gives the cell the height of its row.
	paddingBottom float64
	// absoluteBoxes and fixedBoxes are the boxes that the layout of the
	// content found.
	absoluteBoxes, fixedBoxes []*Box
}

// turnedLayout lays out the content of cell as a block whose lines are
// length long, without page breaks. It returns the cell that the layout
// gives, or nil, with the absolutely placed and the fixed boxes of its
// content.
func turnedLayout(lc *layoutContext, cell *Box, length float64) (*Box, []*Box, []*Box) {
	width, height, style := cell.Width, cell.Height, cell.Style
	cell.Width, cell.Height = length, Auto
	if !isStr(style.Get("height"), "auto") {
		styleCopy := style.Copy()
		styleCopy.Set("height", String("auto"))
		cell.Style = styleCopy
	}
	var absoluteBoxes, fixedBoxes []*Box
	result := blockContainerLayout(lc, cell, turnedBottomSpace, nil, true,
		&absoluteBoxes, &fixedBoxes, nil, nil, nil, false, noMaxLines)
	cell.Width, cell.Height, cell.Style = width, height, style
	return result.box, absoluteBoxes, fixedBoxes
}

// turnCell lays out a table cell whose text -ivy-text-turn turns. The
// lines of the cell are as long as its longest paragraph, up to the
// height of the page area, and the cell is as high as its lines are long.
// The layout of the row turns the content, see finishTurn.
func turnCell(lc *layoutContext, cell *Box, turn string) *Box {
	computedHeight := cell.Height
	length := 0.0
	for _, child := range cell.Children {
		if !child.IsAbsolutelyPositioned() && !child.IsNote() {
			length = max(length, maxContentWidth(lc, child, true))
		}
	}
	vertical := cell.PaddingTop + cell.PaddingBottom + cell.BorderTopWidth + cell.BorderBottomWidth
	if room := lc.pageBottom - lc.pageTop - vertical; room > 0 {
		length = min(length, room)
	}
	box, absoluteBoxes, fixedBoxes := turnedLayout(lc, cell, length)
	if box == nil {
		box = cell.CopyWithChildren(nil)
		box.Height = 0
	}
	align := ""
	if v := box.Style.Get("vertical_align"); isStrIn(v, "middle", "bottom") {
		align = str(v)
	}
	t := &cellTurn{
		original:      cell,
		turn:          turn,
		align:         align,
		length:        length,
		thickness:     box.Height,
		paddingBottom: box.PaddingBottom,
		absoluteBoxes: absoluteBoxes,
		fixedBoxes:    fixedBoxes,
	}
	box.Width, box.Height = cell.Width, length
	box.ownTable().computedHeight = computedHeight
	box.ownTable().contentHeight = length
	if computedHeight != Auto {
		box.Height = max(length, computedHeight)
	}
	box.ownTable().Empty = len(box.InFlowOrFloatedChildren()) == 0
	box.ownTable().turn = t
	return box
}

// finishTurn turns the content of a cell that turnCell laid out, once the
// row gives the cell its height. When the cell is higher than the lines
// of its content, the lines take the height of the cell, so that a line
// that is centered stays in the middle of the cell. The content goes in an
// anonymous block with a transform. Its first line is at the left of the
// cell for "left", and at the right for "right", unless the vertical-align
// of the cell moves it across the cell. It adds the absolutely placed and
// the fixed boxes of the content to absoluteBoxes and fixedBoxes.
func finishTurn(lc *layoutContext, cell *Box, absoluteBoxes, fixedBoxes *[]*Box) {
	t := cell.table().turn
	height := cell.Height + cell.PaddingBottom - t.paddingBottom
	cell.PaddingBottom, cell.Height = t.paddingBottom, height
	children, length, thickness := cell.Children, t.length, t.thickness
	abs, fixed := t.absoluteBoxes, t.fixedBoxes
	if height > length+0.01 {
		if box, a, f := turnedLayout(lc, t.original, height); box != nil {
			dx, dy := cell.ContentBoxX()-box.ContentBoxX(), cell.ContentBoxY()-box.ContentBoxY()
			for _, child := range box.Children {
				child.Translate(dx, dy, false)
			}
			children, length, thickness = box.Children, height, box.Height
			abs, fixed = a, f
		}
	}
	*absoluteBoxes = append(*absoluteBoxes, abs...)
	*fixedBoxes = append(*fixedBoxes, fixed...)
	across := 0.0
	switch t.align {
	case "middle":
		across = (cell.Width - thickness) / 2
	case "bottom":
		across = cell.Width - thickness
	}
	// The matrix maps the block of the lines into the content box of the
	// cell: along the lines up from the bottom for "left", and down from
	// the top for "right".
	m := Tuple{Float(0), Float(-1), Float(1), Float(0), Float(across), Float(length)}
	if t.turn == "right" {
		m = Tuple{Float(0), Float(1), Float(-1), Float(0), Float(cell.Width - across), Float(0)}
	}
	block := anonymousFrom(KindBlock, cell, children)
	style := block.Style.Copy()
	style.Set("transform", Tuple{Tuple{String("matrix"), m}})
	style.Set("transform_origin", Tuple{Float(0), Float(0)})
	block.Style = style
	block.PositionX, block.PositionY = cell.ContentBoxX(), cell.ContentBoxY()
	block.Width, block.Height = length, thickness
	cell.Children = []*Box{block}
}
