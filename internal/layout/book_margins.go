package layout

import (
	"strings"
)

// fakeMarginMin is the least number of text blocks of a group whose
// margins removeFakeMargins removes, and fakeMarginShare the least share
// of the text blocks of the document.
const (
	fakeMarginMin   = 5
	fakeMarginShare = 0.5
)

// removeFakeMargins removes the fake margins of the document root, as
// calibre does. styleFor gives the computed styles.
//
// Some books give a left or a right margin to each paragraph, in place of a
// margin of the page. calibre removes such margins when it converts a book,
// with its option --remove-fake-margins, which is on by default. Project
// Gutenberg gives each div of the license at the end of a book a left
// margin of 2em, and calibre shows them as wide as the page. These rules
// come from the pages of calibre, not from its code, which is under the
// GPL (D7):
//
//   - A text block is an element of display block that holds text or an
//     inline element itself, such as a paragraph.
//   - The text blocks of a document with the same left and right margins
//     make a group. A margin of auto is not a fake margin.
//   - A group whose margins are not both zero, and that holds at least
//     fakeMarginMin text blocks and fakeMarginShare of the text blocks of
//     the document, loses its left and right margins.
//
// A group with another font size has other margins in pixels, so the
// headings of the license of Project Gutenberg, at 110 percent, keep their
// margin, as in calibre. The cascade shares one computed style between
// elements with the same style, so an element that is not a text block and
// shares the style of a text block of such a group loses its margins too.
//
// Port: calibre finds the groups in the whole book. A book lays out each
// document on its own, so the groups are those of one document, and the
// two divs of the header of Project Gutenberg keep their margins.
func removeFakeMargins(root *Element, styleFor *StyleFor) {
	type group struct {
		styles []*Style
		n      int
	}
	groups := map[string]*group{}
	total := 0
	stack := []*Element{root}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		style := styleFor.Get(e, "")
		if style == nil {
			continue
		}
		if isTextBlock(e, style, styleFor) {
			total++
			if key, ok := fakeMarginKey(style); ok {
				g := groups[key]
				if g == nil {
					g = &group{}
					groups[key] = g
				}
				g.n++
				g.styles = append(g.styles, style)
			}
		}
		stack = append(stack, e.Children...)
	}
	for _, g := range groups {
		if g.n < fakeMarginMin || float64(g.n) < fakeMarginShare*float64(total) {
			continue
		}
		for _, style := range g.styles {
			style.Set("margin_left", ZeroPixels)
			style.Set("margin_right", ZeroPixels)
		}
	}
}

// isTextBlock reports whether e, with the computed style style, is a text
// block: an element of display block, not a list item or a table, that
// holds text or an inline element itself.
func isTextBlock(e *Element, style *Style, styleFor *StyleFor) bool {
	display, ok := style.Get("display").(Tuple)
	if !ok || len(display) != 2 || !isStr(display[0], "block") || !isStr(display[1], "flow") {
		return false
	}
	if strings.TrimSpace(e.Text) != "" {
		return true
	}
	for _, child := range e.Children {
		if strings.TrimSpace(child.Tail) != "" {
			return true
		}
		if s := styleFor.Get(child, ""); s != nil && tupleHas(s.Get("display"), "inline") {
			return true
		}
	}
	return false
}

// fakeMarginKey returns the key of the group of a style: its left and right
// margins. It returns false when both margins are zero, or when one of them
// is auto.
func fakeMarginKey(style *Style) (string, bool) {
	left, lok := style.Get("margin_left").(Dimension)
	right, rok := style.Get("margin_right").(Dimension)
	if !lok || !rok || left.Value == 0 && right.Value == 0 {
		return "", false
	}
	return ValueString(left) + " " + ValueString(right), true
}
