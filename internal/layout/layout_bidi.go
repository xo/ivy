// This file is not a port. It adds the bidirectional algorithm of Unicode
// (UAX #9) to the layout of the lines. Upstream gets the levels and the
// visual order of the runs of a paragraph from Pango, which the port does
// not have. Upstream then reverses the order of the boxes of each line of
// a box from right to left.

package layout

import (
	"slices"

	"github.com/xo/okage/typesetting/bidi"
)

// objectReplacement is the character that stands for an atomic inline box
// in the text of a paragraph, as the bidirectional algorithm reads it.
const objectReplacement = '\uFFFC'

// The isolates of the bidirectional algorithm that hold the content of an
// inline box whose direction is not the direction of its parent.
const (
	leftToRightIsolate = '\u2066'
	rightToLeftIsolate = '\u2067'
	popIsolate         = '\u2069'
)

// isolateStart returns the character that starts an isolate from right to
// left when rtl is true, and from left to right when it is false.
func isolateStart(rtl bool) rune {
	if rtl {
		return rightToLeftIsolate
	}
	return leftToRightIsolate
}

// splitBidi gives each paragraph of the descendants of box the levels of
// the bidirectional algorithm. A paragraph is the content of a line box
// before the layout breaks it into lines. Each text box of a paragraph
// that holds more than one level becomes one text box for each run of one
// level. Each text box and each atomic inline box keeps its level in
// bidiLevel, and a text box takes the direction of its level, so that the
// text is shaped in that direction. reorderLine then puts the boxes of each
// line in their visual order.
//
// An inline box whose direction is not the direction of its parent is an
// isolate, as an element of HTML with the attribute dir is in a browser.
// The formats of Office give a run from left to right in a paragraph from
// right to left the direction ltr in this way. CSS gives such a box an
// isolate only with unicode-bidi, which the port does not have.
//
// A paragraph from left to right without a character from right to left
// keeps its boxes as they are.
func splitBidi(box *Box) {
	if box.Kind == KindLine {
		bidiParagraph(box)
	}
	for _, child := range box.Children {
		splitBidi(child)
	}
}

// bidiParagraph gives the boxes of the paragraph of the line box line
// their levels. See splitBidi.
func bidiParagraph(line *Box) {
	rtl := isStr(line.Style.Get("direction"), "rtl")
	if !rtl && !needsBidi(line) {
		return
	}
	var text []rune
	var collect func(*Box, bool)
	collect = func(b *Box, rtl bool) {
		for _, child := range b.Children {
			switch {
			case !child.IsInNormalFlow():
			case child.Kind == KindText:
				text = append(text, []rune(child.Text)...)
			case child.IsParent() && !child.IsAtomicInlineLevel():
				if r := isStr(child.Style.Get("direction"), "rtl"); r != rtl {
					text = append(text, isolateStart(r))
					collect(child, r)
					text = append(text, popIsolate)
					continue
				}
				collect(child, rtl)
			default:
				text = append(text, objectReplacement)
			}
		}
	}
	collect(line, rtl)
	if len(text) == 0 {
		return
	}
	dir := bidi.LeftToRight
	if rtl {
		dir = bidi.RightToLeft
	}
	var p bidi.Paragraph
	runs := p.Segment(text, dir)
	levels := make([]int8, len(text))
	for i := range runs.NumRuns() {
		run := runs.Run(i)
		for j := run.Start; j < run.End && j < len(levels); j++ {
			levels[j] = int8(run.Level)
		}
	}
	// styles holds the copies of the styles of the text boxes that take
	// the other direction.
	styles := make(map[*Style]*Style)
	at := 0
	var split func(*Box, bool)
	split = func(b *Box, rtl bool) {
		var children []*Box
		for i, child := range b.Children {
			var pieces []*Box
			switch {
			case !child.IsInNormalFlow():
			case child.Kind == KindText:
				pieces = bidiPieces(child, levels, &at, styles)
			case child.IsParent() && !child.IsAtomicInlineLevel():
				if r := isStr(child.Style.Get("direction"), "rtl"); r != rtl {
					at++
					split(child, r)
					at++
				} else {
					split(child, rtl)
				}
			default:
				if at < len(levels) {
					child.bidiLevel = levels[at] + 1
				}
				at++
			}
			if len(pieces) > 1 && children == nil {
				children = append(make([]*Box, 0, len(b.Children)+len(pieces)), b.Children[:i]...)
			}
			switch {
			case len(pieces) > 1:
				children = append(children, pieces...)
			case children != nil:
				children = append(children, child)
			}
		}
		if children != nil {
			b.Children = children
		}
	}
	split(line, rtl)
}

// needsBidi reports whether a text of the inline content of box has a
// character that can give the text of a paragraph from left to right a
// level other than 0.
func needsBidi(box *Box) bool {
	for _, child := range box.Children {
		switch {
		case !child.IsInNormalFlow():
		case child.Kind == KindText:
			for _, r := range child.Text {
				if r >= 0x0590 && bidi.NeedsLevels(r) {
					return true
				}
			}
		case child.IsParent() && !child.IsAtomicInlineLevel():
			if isStr(child.Style.Get("direction"), "rtl") || needsBidi(child) {
				return true
			}
		}
	}
	return false
}

// bidiPieces gives the text box box the levels of its characters, from
// the index *at of levels, and moves *at past them. It returns the text
// boxes of the runs of one level when the text has more than one level,
// and nil when box stays as it is.
func bidiPieces(box *Box, levels []int8, at *int, styles map[*Style]*Style) []*Box {
	level := func(i int) int8 {
		if i >= 0 && i < len(levels) {
			return levels[i]
		}
		return 0
	}
	var pieces []*Box
	start, first := 0, *at
	add := func(text string, lv int8) *Box {
		b := box
		if len(pieces) > 0 || len(text) != len(box.Text) {
			b = box.CopyWithText(text)
		}
		b.bidiLevel = lv + 1
		if rtl := lv%2 == 1; rtl != isStr(b.Style.Get("direction"), "rtl") {
			s, ok := styles[b.Style]
			if !ok {
				s = b.Style.Copy()
				d := "ltr"
				if rtl {
					d = "rtl"
				}
				s.Set("direction", String(d))
				styles[b.Style] = s
			}
			b.Style = s
		}
		return b
	}
	for i := range box.Text {
		if i > 0 && level(*at) != level(*at-1) {
			pieces = append(pieces, add(box.Text[start:i], level(*at-1)))
			start = i
		}
		*at++
	}
	if *at == first {
		box.bidiLevel = level(first-1) + 1
		return nil
	}
	last := add(box.Text[start:], level(*at-1))
	if len(pieces) == 0 {
		return nil
	}
	return append(pieces, last)
}

// reorderLine puts the boxes of a line in the visual order of rule L2 of
// the bidirectional algorithm. The layout places the boxes of each line
// in their logical order, from the left. reorderLine then reverses each
// sequence of leaves of a level or more, from the highest level to the
// lowest odd level. A leaf is a text box or an atomic inline box. Each
// leaf keeps its width and the space before it, so the line keeps its
// width. An inline box then takes the width of the leaves that it holds.
//
// A line from left to right whose leaves are all at level 0 does not move.
func reorderLine(line *Box) {
	var base int8
	if isStr(line.Style.Get("direction"), "rtl") {
		base = 1
	}
	var leaves []*Box
	var levels []int8
	var collect func(*Box)
	collect = func(b *Box) {
		for _, child := range b.Children {
			switch {
			case !child.IsInNormalFlow():
			case child.IsParent() && !child.IsAtomicInlineLevel():
				collect(child)
			default:
				lv := base
				if child.bidiLevel > 0 {
					lv = max(child.bidiLevel-1, base)
				}
				leaves = append(leaves, child)
				levels = append(levels, lv)
			}
		}
	}
	collect(line)
	if len(leaves) == 0 {
		return
	}
	high, low := slices.Max(levels), slices.Min(levels)
	if high == 0 {
		return
	}
	if low%2 == 0 {
		low++
	}
	gaps := make([]float64, len(leaves))
	for i := 1; i < len(leaves); i++ {
		gaps[i] = leaves[i].PositionX - leaves[i-1].PositionX - leaves[i-1].MarginWidth()
	}
	order := make([]int, len(leaves))
	for i := range order {
		order[i] = i
	}
	for lv := high; lv >= low; lv-- {
		for i := 0; i < len(order); {
			if levels[order[i]] < lv {
				i++
				continue
			}
			j := i
			for j < len(order) && levels[order[j]] >= lv {
				j++
			}
			slices.Reverse(order[i:j])
			i = j
		}
	}
	x := leaves[0].PositionX
	for _, i := range order {
		x += gaps[i]
		leaves[i].Translate(x-leaves[i].PositionX, 0, false)
		x += leaves[i].MarginWidth()
	}
	for _, child := range line.Children {
		fitInline(child)
	}
}

// fitInline gives an inline box the position and the width of the leaves
// that it holds, after reorderLine moved them, and returns the left and
// the right edges of its margin box. ok is false when the box holds no
// leaf in the normal flow.
func fitInline(box *Box) (left, right float64, ok bool) {
	if !box.IsInNormalFlow() {
		return 0, 0, false
	}
	if !box.IsParent() || box.IsAtomicInlineLevel() {
		return box.PositionX, box.PositionX + box.MarginWidth(), true
	}
	for _, child := range box.Children {
		l, r, found := fitInline(child)
		if !found {
			continue
		}
		if !ok {
			left, right, ok = l, r, true
			continue
		}
		left, right = min(left, l), max(right, r)
	}
	if !ok {
		return 0, 0, false
	}
	start := box.MarginLeft + box.BorderLeftWidth + box.PaddingLeft
	end := box.MarginRight + box.BorderRightWidth + box.PaddingRight
	box.PositionX = left - start
	box.Width = right - left
	return left - start, right + end, true
}
