// This file is not a port. It gives each text box the characters of the
// text boxes around it, so that HarfBuzz joins the letters of Arabic
// across the inline boxes.
//
// Port: Pango shapes the text of each text box by itself, so a letter of
// Arabic at the end of a span does not join the letter at the start of the
// next span. Chromium and Word join the letters of two runs that change
// the style and not the font. Chromium also joins the letters of two runs
// of different fonts, and Word does not. The layout gives the shaper the
// characters of the boxes before and after a box as its context: of the
// boxes of the same font, or of any box with -ivy-letter-join: any.
// HarfBuzz reads the context only for the joining of the letters, so the
// glyphs change only at the start and at the end of the box.

package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/okage/typesetting/language"
)

// contextRunes is the number of runes of the context on each side of a
// text, contextLength of the harfbuzz package of okage.
const contextRunes = 5

// shapeContext is the context of a text that the layout breaks into lines.
// text is the whole text, from the start of the first line. before holds
// the runes before text, and after holds the runes after its end. A
// layout of a line, whose text starts text, takes the runes after the
// line from text and after.
type shapeContext struct {
	before, text, after string
}

// around returns the runes before and after the text of a layout.
func (c *shapeContext) around(text string) (before, after string) {
	switch {
	case text == c.text:
		return c.before, c.after
	case strings.HasPrefix(c.text, text):
		after = headRunes(c.text[len(text):], contextRunes)
		if utf8.RuneCountInString(after) < contextRunes {
			after = headRunes(after+c.after, contextRunes)
		}
		return c.before, after
	}
	// A text that is not a part of the text, such as a word with a
	// hyphen, has no runes after it.
	return c.before, ""
}

// textContext returns the context of the text of a text box from the byte
// skip, or nil when the box joins no letters of the boxes around it.
func textContext(box *Box, skip int) *shapeContext {
	e := box.extra()
	if e.shapeBefore == "" && e.shapeAfter == "" {
		return nil
	}
	skip = min(max(skip, 0), len(box.Text))
	before := e.shapeBefore
	if skip > 0 {
		before = tailRunes(box.Text[:skip], contextRunes)
		if n := utf8.RuneCountInString(before); n < contextRunes {
			before = tailRunes(e.shapeBefore, contextRunes-n) + before
		}
	}
	return &shapeContext{before: before, text: box.Text[skip:], after: e.shapeAfter}
}

// headRunes returns the first n runes of s.
func headRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// tailRunes returns the last n runes of s.
func tailRunes(s string, n int) string {
	i := len(s)
	for ; i > 0 && n > 0; n-- {
		_, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
	}
	return s[i:]
}

// joinsRune reports whether r is a letter of a script whose letters join,
// or a character that joins them, U+200D or U+0640.
func joinsRune(r rune) bool {
	return r >= 0x0600 && (r == 0x200d || r == 0x0640 || joins(language.LookupScript(r)))
}

// edgeJoins reports whether the first rune of s, or its last rune when
// last is true, that is not a combining mark joins letters. A text of
// combining marks only takes the joining of the letters around it, so it
// joins too.
func edgeJoins(s string, last bool) bool {
	for s != "" {
		var r rune
		var size int
		if last {
			r, size = utf8.DecodeLastRuneInString(s)
			s = s[:len(s)-size]
		} else {
			r, size = utf8.DecodeRuneInString(s)
			s = s[size:]
		}
		if !unicode.Is(unicode.Mn, r) {
			return joinsRune(r)
		}
	}
	return true
}

// setTextContexts gives each text box of the inline formatting contexts
// of box the runes of the text boxes before and after it, when both hold
// letters that join. A box that is not an inline box or a text box, such
// as an inline-block, an image or a float, ends the context.
func setTextContexts(box *Box) {
	var flow []*Box
	collectTextFlows(box, &flow)
	linkTextFlow(flow)
}

// collectTextFlows appends the text boxes of the inline content of box to
// flow, and links each flow that a box of another kind ends.
func collectTextFlows(box *Box, flow *[]*Box) {
	if !box.IsParent() {
		return
	}
	for _, child := range box.Children {
		switch {
		case child.Kind == KindText:
			if child.Text != "" {
				*flow = append(*flow, child)
			}
		case child.Kind == KindInline && child.IsInNormalFlow():
			collectTextFlows(child, flow)
		default:
			linkTextFlow(*flow)
			*flow = (*flow)[:0]
			var inner []*Box
			collectTextFlows(child, &inner)
			linkTextFlow(inner)
		}
	}
}

// linkTextFlow sets the context of each text box of a flow, when the
// letters on each side of the edge between two boxes join and the two
// boxes can join (canJoin).
func linkTextFlow(flow []*Box) {
	if len(flow) < 2 {
		return
	}
	// before holds the last runes of the boxes before the box.
	before := ""
	for i, b := range flow {
		if before != "" && edgeJoins(before, true) && edgeJoins(b.Text, false) && canJoin(flow[i-1], b) {
			b.ownExtra().shapeBefore = before
		}
		if utf8.RuneCountInString(b.Text) >= contextRunes {
			before = tailRunes(b.Text, contextRunes)
		} else {
			before = tailRunes(before+b.Text, contextRunes)
		}
	}
	// after holds the first runes of the boxes after the box.
	after := ""
	for i := len(flow) - 1; i >= 0; i-- {
		b := flow[i]
		if after != "" && edgeJoins(after, false) && edgeJoins(b.Text, true) && canJoin(b, flow[i+1]) {
			b.ownExtra().shapeAfter = after
		}
		if utf8.RuneCountInString(b.Text) >= contextRunes {
			after = headRunes(b.Text, contextRunes)
		} else {
			after = headRunes(b.Text+after, contextRunes)
		}
	}
}

// canJoin reports whether the letters of two text boxes next to each other
// can join: when the boxes draw with the same font, at any size, or when
// both have -ivy-letter-join: any. Word does not join the letters of two
// runs of different fonts (poi/docx/stress004.docx). Chromium of calibre
// joins them, so the book style of an ebook sets any.
func canJoin(a, b *Box) bool {
	return anyJoin(a) && anyJoin(b) || sameFont(a, b)
}

// anyJoin reports whether a text box has -ivy-letter-join: any.
func anyJoin(box *Box) bool {
	return box.Style != nil && isStr(box.Style.Get("letter_join"), "any")
}

// sameFont reports whether two text boxes draw with the same font, at
// any size.
func sameFont(a, b *Box) bool {
	if a.Style == nil || b.Style == nil {
		return a.Style == b.Style
	}
	return fontStyleCacheKey(a.Style, false) == fontStyleCacheKey(b.Style, false)
}
