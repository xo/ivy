// This file is not a port. It holds the four rules of the layout of Word
// that D77 adds, which CSS cannot give. Only the formats of Word set them,
// but the text of PowerPoint also sets -ivy-line-break 'word97':
//
//   - -ivy-space-shrink lets the spaces of a justified line shrink, so that
//     the line takes more text before it breaks, see shrinkSplit.
//   - -ivy-line-rule gives each line the exact height of the line height
//     of its block, see exactLine.
//   - -ivy-line-grid gives each line as many lines of a grid as its
//     content needs, see snapLine.
//   - -ivy-line-break selects the line breaks of Word, see
//     tailorWordBreaks.
//   - -ivy-break-justify justifies a line that ends in a forced break, see
//     lastLine.

package layout

import (
	"maps"
	"math"
	"strings"
	"unicode"
)

// maxShrinkTries bounds the layouts of a line that -ivy-space-shrink adds.
const maxShrinkTries = 3

// lastLine reports whether text-align-last aligns a line, which resumeAt
// continues, or ends the block when it is nil. A line that ends in a
// forced break is a last line, but not with -ivy-break-justify 'justify',
// as Word justifies a line that ends in a break of text wrapping (D77).
func lastLine(line *Box, resumeAt skipStack, preservedLineBreak bool) bool {
	if resumeAt == nil {
		return true
	}
	return preservedLineBreak && !isStr(line.Style.Get("break_justify"), "justify")
}

// hasSpaceShrink reports whether the spaces of the lines of style can
// shrink, with -ivy-space-shrink.
func hasSpaceShrink(style *Style) bool {
	return !isStr(style.Get("space_shrink"), "none")
}

// spaceShrink returns the largest width in pixels by which a space of a
// text of style can shrink, from -ivy-space-shrink: a part of the width
// of the space, or a part of the font size.
func spaceShrink(style *Style) float64 {
	switch v := style.Get("space_shrink").(type) {
	case Float:
		return float64(v) * num(style.Get("font_size"))
	case Dimension:
		if v.Unit != "%" {
			return 0
		}
		layout := CreateLayout(" ", style, nil, 0)
		line, _, _ := layout.FirstLine()
		width, _ := lineSize(line, style)
		return v.Value / 100 * width
	}
	return 0
}

// lineShrink returns the width in pixels by which the spaces of the texts
// of a line box or an inline box can shrink. The spaces at the end of the
// line count only when trailing is true.
func lineShrink(box *Box, trailing bool) float64 {
	total := 0.0
	var last *Box
	var walk func(box *Box)
	walk = func(box *Box) {
		for _, child := range box.Children {
			if !child.IsInNormalFlow() {
				continue
			}
			switch child.Kind {
			case KindText:
				if n := countExpandableSpaces(child); n > 0 {
					total += float64(n) * spaceShrink(child.Style)
				}
				last = child
			case KindInline:
				walk(child)
			default:
				last = nil
			}
		}
	}
	walk(box)
	if last != nil && !trailing {
		if n := trailingSpaces(box); n > 0 {
			total -= float64(n) * spaceShrink(last.Style)
		}
	}
	return max(total, 0)
}

// lastText returns the last text box in the normal flow of a line box or
// an inline box, or nil when the line ends with another box.
func lastText(box *Box) *Box {
	for box.Kind == KindLine || box.Kind == KindInline {
		var next *Box
		for i := len(box.Children) - 1; i >= 0; i-- {
			if box.Children[i].IsInNormalFlow() {
				next = box.Children[i]
				break
			}
		}
		if next == nil {
			return nil
		}
		box = next
	}
	if box.Kind != KindText {
		return nil
	}
	return box
}

// lineHang returns the width in pixels of the spaces at the end of a
// line, which hang past its end with pre-wrap, and which
// removeLastWhitespace removes otherwise.
func lineHang(lc *layoutContext, line *Box) float64 {
	box := lastText(line)
	if box == nil || isStrIn(box.Style.Get("white_space"), "pre", "break-spaces") {
		return 0
	}
	n := trailingSpaces(&Box{Kind: KindLine, Children: []*Box{box}})
	if n == 0 || n == len(box.Text) {
		return 0
	}
	trimmed := box.CopyWithText(box.Text[:len(box.Text)-n])
	newBox, _, _, _ := splitTextBoxWidth(lc, trimmed, nil, 0, true)
	if newBox == nil {
		return 0
	}
	return max(box.Width-newBox.Width, 0)
}

// shrinkSplit lays out a justified line of -ivy-space-shrink again, with
// more room at its end, while the spaces of the text that the room adds
// can shrink to hold it in the width, as Word fits the text of a
// justified line (D77). split lays out the line that ends at maxX and
// gives its absolute, fixed, placeholder and waiting float boxes. It
// returns the first split when the line takes no more text.
func (lc *layoutContext) shrinkSplit(first inlineSplit, maxX float64, split func(maxX float64) (inlineSplit, [4][]*Box)) (inlineSplit, [4][]*Box, bool) {
	best := first
	var lists [4][]*Box
	found := false
	room := 0.0
	for range maxShrinkTries {
		// The room is the shrink of the spaces of the line and of the
		// space at its end, which the next word puts inside the line. A
		// line that takes the words of the room can shrink by as much.
		shrink := lineShrink(best.box, true)
		if last := lastText(best.box); last != nil && trailingSpaces(best.box) == 0 {
			// The space where the line breaks is not in the line.
			shrink += spaceShrink(last.Style)
		}
		if shrink <= room+1e-6 {
			break
		}
		room = shrink
		lc.spend(1)
		placed := maps.Clone(lc.lineFloats.placed)
		next, nextLists := split(maxX + room)
		if len(lc.lineFloats.added) > 0 {
			// A float of -ivy-wrap-flow that the room brings keeps the
			// line as it was.
			lc.lineFloats.added = nil
			lc.lineFloats.placed = placed
			break
		}
		if lastLine(next.box, next.resumeAt, next.preservedLineBreak) {
			// The last line is not justified, so its spaces do not
			// shrink.
			break
		}
		end := next.box.PositionX + next.box.Width - lineHang(lc, next.box)
		if end-lineShrink(next.box, false) > maxX*(1+1e-9) {
			break
		}
		if skipEqual(next.resumeAt, best.resumeAt) {
			break
		}
		best, lists, found = next, nextLists, true
	}
	return best, lists, found
}

// skipEqual reports whether two skip stacks resume at the same place.
func skipEqual(a, b skipStack) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		w, ok := b[k]
		if !ok || !skipEqual(v, w) {
			return false
		}
	}
	return true
}

// snapLine returns the top and the bottom of a line on the grid of lines of
// -ivy-line-grid of style, from the top and the bottom of its content. The
// line takes as many lines of the grid as its content needs, and its
// content is in the middle of them, as Word gives a line on a grid as many
// lines of the grid as its tallest run needs (libreoffice/rtf/cjklist24.rtf).
// A content that passes a whole number of lines by less than 1% of a line
// keeps that number. It returns top and bottom as they are without the
// property, and for a line without height.
func snapLine(style *Style, top, bottom float64) (float64, float64) {
	pitch := num(style.Get("line_grid"))
	h := bottom - top
	if !(pitch > 0) || !(h > 0) {
		return top, bottom
	}
	grid := max(math.Ceil(h/pitch-0.01), 1) * pitch
	top -= (grid - h) / 2
	return top, top + grid
}

// exactBaseline is the place of the baseline of a line of -ivy-line-rule
// 'exact', as a part of the height of the line from its top. Word puts the
// baseline of an exact line 80% of its height below its top, whatever its
// fonts and their sizes: lines of 10 to 48 points with Arial and Times New
// Roman of 10 to 20 points in the c183 probe of round 31. CSS puts the
// half-leading of the strut above the text.
const exactBaseline = 0.8

// exactLine reports whether the lines of style have the exact height of
// their line height, with -ivy-line-rule 'exact'.
func exactLine(style *Style) bool {
	return isStr(style.Get("line_rule"), "exact")
}

// wordLineBreak returns the value of -ivy-line-break of style, or "" for
// 'auto'.
func wordLineBreak(style *Style) string {
	if style == nil {
		return ""
	}
	switch v := str(style.Get("line_break")); v {
	case "word", "word97":
		return v
	}
	return ""
}

// tailorWordBreaks tailors the opportunities to break a line of UAX #14
// in the attributes of runes for -ivy-line-break. With 'word', a line can
// break after a hyphen-minus between a letter or a digit and a digit,
// which rule LB25 of UAX #14 forbids, as Word breaks "KS-2" and the parts
// of a URL. With 'word97', a line does not break after a slash before a
// character that is not a space either, as Word 97 keeps a path or a URL
// together (D77).
func tailorWordBreaks(runes []rune, attrs []LogAttr, rule string) {
	if rule == "" {
		return
	}
	for i := 1; i < len(runes); i++ {
		switch prev := runes[i-1]; {
		case prev == '-' && i >= 2 && unicode.IsDigit(runes[i]) &&
			(unicode.IsLetter(runes[i-2]) || unicode.IsDigit(runes[i-2])):
			attrs[i].IsLineBreak = true
		case rule == "word97" && prev == '/' && !isWhite(runes[i]):
			attrs[i].IsLineBreak = false
		}
	}
}

// browserOpenBreaks reports whether the text of style breaks before an
// opening bracket as Chromium does (tailorBrowserBreaks): with
// -ivy-font-fallback: browser and white-space: normal. The text of a pre
// block keeps the breaks of UAX #14.
func browserOpenBreaks(style *Style) bool {
	return style != nil && isStr(style.Get("font_fallback"), "browser") &&
		isStr(style.Get("white_space"), "normal")
}

// tailorBrowserBreaks tailors the opportunities to break a line of UAX #14
// in the attributes of runes as Chromium does. Between two printable ASCII
// characters that are not spaces, Chromium does not follow UAX #14. It
// takes its own table of pairs, browserASCIIBreak: a line breaks after "-"
// and "?" before most characters, and after the other punctuation only
// before "(", "<", "[" or "{". So a line does not break after the slash of
// a URL, as in the license of gutenberg/epub/pg24264-images-3.epub, nor
// after "!" or "}", and it breaks "1234-5678" after the hyphen, which rule
// LB25 of UAX #14 forbids, but not "-5", whose hyphen can be a minus sign.
// It breaks "yfa={FilterID}" of 7zip/chm/7zip.chm before "{", which rule
// LB30 forbids.
func tailorBrowserBreaks(runes []rune, attrs []LogAttr) {
	for i := 1; i < len(runes); i++ {
		ok, known := browserASCIIBreak(runes[i-1], runes[i])
		if ok && runes[i-1] == '-' && isASCIIDigit(runes[i]) {
			ok = i >= 2 && (isASCIIDigit(runes[i-2]) || isASCIILetter(runes[i-2]))
		}
		if known {
			attrs[i].IsLineBreak = ok
		}
	}
}

// isASCIIDigit reports whether r is an ASCII digit.
func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isASCIILetter reports whether r is an ASCII letter.
func isASCIILetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// browserASCIIBreak reports whether Chromium can break a line between the
// characters a and b, and whether both are printable ASCII characters that
// are not spaces, for which Chromium takes its own table. A probe of
// Chromium gave the table. The pairs of each group of a break the same way.
func browserASCIIBreak(a, b rune) (ok, known bool) {
	if a <= ' ' || a > '~' || b <= ' ' || b > '~' {
		return false, false
	}
	var before string
	switch a {
	case '-':
		before = "\"#%&'(*+-0123456789<=>@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\^_`abcdefghijklmnopqrstuvwxyz{|~"
	case '?':
		before = "#$%&(*+-0123456789<=>@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\^_`abcdefghijklmnopqrstuvwxyz{|~"
	case '!', '"', '#', '%', '&', ')', '*', '+', ',', '.', ':', ';', '=', '>', '\\', ']', '|', '}', '~':
		before = "(<[{"
	}
	return strings.ContainsRune(before, b), true
}

// canBreakTextStyle is CanBreakText for a text of style, with the line
// breaks of -ivy-line-break and of the browser (tailorBrowserBreaks).
func canBreakTextStyle(text string, style *Style) bool {
	lang := str(style.Get("lang"))
	rule := wordLineBreak(style)
	browser := browserOpenBreaks(style)
	if rule == "" && !browser {
		return CanBreakText(text, lang)
	}
	length := runeLen(text)
	if text == "" || length < 2 {
		return false
	}
	attrs := getLogAttrs(text, lang)
	tailorWordBreaks([]rune(text), attrs, rule)
	if browser {
		tailorBrowserBreaks([]rune(text), attrs)
	}
	_, ok := getNextBreakPoint(sliceAttrs(attrs, 1, length))
	return ok
}

// hyphenLimitReached reports whether the lines in a row before the line
// that the layout places, which end in a hyphen, reach the limit of
// -ivy-hyphenate-limit-lines of style. The line then does not hyphenate a
// word with the patterns, as Word limits its consecutive hyphens (D112).
func hyphenLimitReached(lc *layoutContext, style *Style) bool {
	limit, ok := style.Get("hyphenate_limit_lines").(Int)
	return ok && lc.hyphenLines >= int(limit)
}

// endsInHyphen reports whether the last text of line ends in the
// hyphenate-character of its style, which the layout adds where it
// hyphenates a word.
func endsInHyphen(line *Box) bool {
	for line != nil {
		var last *Box
		for _, child := range line.Children {
			if child.IsInNormalFlow() {
				last = child
			}
		}
		switch {
		case last == nil:
			return false
		case last.Kind == KindText:
			hyphen := str(last.Style.Get("hyphenate_character"))
			return hyphen != "" && strings.HasSuffix(last.Text, hyphen)
		case !last.IsParent() || last.IsAtomicInlineLevel():
			return false
		}
		line = last
	}
	return false
}

// trailingSpace reports whether Word leaves r out of the height of a line
// when it ends the line: a space, a tab, an en space, an em space or a
// four-per-em space. The other spaces, such as a no-break space, count
// (libreoffice/docx/tdf153136.docx).
func trailingSpace(r rune) bool {
	switch r {
	case ' ', '\t', ' ', ' ', ' ':
		return true
	}
	return false
}

// spaceBoxes adds to set the boxes of box, a line box or an inline box,
// that hold only the spaces of trailingSpace, wherever they are in the
// line. It reports whether box holds only such boxes.
func spaceBoxes(box *Box, set map[*Box]bool) bool {
	all := true
	for _, child := range box.Children {
		if !child.IsInNormalFlow() {
			continue
		}
		switch child.Kind {
		case KindText:
			if strings.ContainsFunc(child.Text, func(r rune) bool { return !trailingSpace(r) }) {
				all = false
				continue
			}
		case KindInline:
			if !spaceBoxes(child, set) {
				all = false
				continue
			}
		default:
			all = false
			continue
		}
		set[child] = true
	}
	return all
}

// trailingExtent returns the bottom and the top of a line, from the
// bottom and the top that lineBoxVerticality gives, without the boxes that
// hold only spaces, with -ivy-trailing-height 'none'. Word does not count
// them in the height of the line, so a tab or a space of a large font at
// the end of a paragraph does not make its line taller, and a line of only
// such spaces takes the height of its block. A tab of Calibri in a line of
// Times New Roman does not make the line taller either, in the middle of
// the line (libreoffice/docx/tdf164499.docx) or at its start. A line with
// a box of vertical-align top or bottom keeps its extent.
func trailingExtent(line *Box, bottom, top float64) (float64, float64) {
	set := trailingSet(line)
	if len(set) == 0 {
		return bottom, top
	}
	// The line box itself counts, with its baseline at 0, as in
	// alignedSubtreeVerticality.
	minY := -line.Baseline
	maxY := minY + line.MarginHeight()
	var walk func(box *Box) bool
	walk = func(box *Box) bool {
		for _, child := range box.Children {
			if !child.IsInNormalFlow() || set[child] {
				continue
			}
			if isStrIn(child.Style.Get("vertical_align"), "top", "bottom") {
				return false
			}
			minY = min(minY, child.PositionY)
			maxY = max(maxY, child.PositionY+child.MarginHeight())
			if child.Kind == KindInline && !walk(child) {
				return false
			}
		}
		return true
	}
	if !walk(line) {
		return bottom, top
	}
	return maxY, minY
}

// trailingSet returns the boxes of a line that hold only spaces, with
// -ivy-trailing-height 'none', and nil otherwise.
func trailingSet(line *Box) map[*Box]bool {
	if !isStr(line.Style.Get("trailing_height"), "none") {
		return nil
	}
	set := map[*Box]bool{}
	spaceBoxes(line, set)
	return set
}

// multipleExtent returns the bottom of a line, from the bottom that
// trailingExtent gives, with -ivy-font-metrics 'win' and a multiple of
// -ivy-line-multiple above 1. Word makes a line of several fonts at the
// multiple m as high as the single line of those fonts, plus m - 1 times
// the highest single line of one of the fonts. The layout gives each
// inline box the room of its own multiple below its text, so the line
// takes the lowest bottom of the text plus the largest room below a text.
// A line of Times New Roman and Courier New at 2 lines is then 57.2 pt
// high at 24 pt, as in Word, and not 56.9 pt. The room of a box is its
// line less the larger of its text and its single line, the part of its
// line that the multiple adds. A box that is not text, such as a picture,
// has no room. A line with a box of vertical-align top or bottom keeps its
// extent.
func multipleExtent(line *Box, bottom float64) float64 {
	if !isStr(line.Style.Get("font_metrics"), "win") {
		return bottom
	}
	if m, _, ok := lineMultipleOf(line.Style); !ok || m <= 1 {
		return bottom
	}
	// A run of white space adds no height in Word, in any font and at
	// any place of the line, without -ivy-trailing-height too. A tab in
	// another face then does not move the line (the headings of
	// libreoffice/doc/line-numbers.doc).
	skip := map[*Box]bool{}
	spaceBoxes(line, skip)
	// below returns the room of the multiple below the text of a box,
	// whose text is textHeight high.
	below := func(box *Box, textHeight float64) float64 {
		m, _, ok := lineMultipleOf(box.Style)
		if !ok || m <= 1 {
			return 0
		}
		lineHeight := box.MarginHeight()
		return max(lineHeight-max(textHeight, lineHeight/m), 0)
	}
	// The strut of the line box keeps its own bottom, which bottom holds
	// already, as the font of the paragraph need not be a font of the
	// text.
	room, text := 0.0, math.Inf(-1)
	var walk func(box *Box) bool
	walk = func(box *Box) bool {
		for _, child := range box.Children {
			if !child.IsInNormalFlow() || skip[child] {
				continue
			}
			if isStrIn(child.Style.Get("vertical_align"), "top", "bottom") {
				return false
			}
			var r float64
			switch child.Kind {
			case KindText:
				r = below(child, child.Height)
			case KindInline:
				r = below(child, strutTextHeight(child.Style))
			}
			room = max(room, r)
			text = max(text, child.PositionY+child.MarginHeight()-r)
			if child.Kind == KindInline && !walk(child) {
				return false
			}
		}
		return true
	}
	if !walk(line) || math.IsInf(text, -1) {
		return bottom
	}
	return max(bottom, text+room)
}
