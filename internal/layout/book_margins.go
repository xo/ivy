package layout

import (
	"strings"
	"sync"
)

// fakeMarginMin is the least number of text blocks inside an element whose
// margins removeFakeMargins removes.
const fakeMarginMin = 5

// fakeMarginProperties are the properties whose computed values make the
// key of the style of an element for removeFakeMargins.
var fakeMarginProperties = [...]string{
	"display", "margin_left", "margin_right", "margin_top", "margin_bottom",
	"padding_left", "padding_right", "font_size", "font_weight",
	"font_style", "text_align", "text_indent",
}

// fakeMargins holds the keys of the styles with fake margins of each
// document of a book (fakeMarginKeys). A book makes it lazily, and it is
// safe for concurrent use.
type fakeMargins struct {
	mu    sync.Mutex
	index map[string]int
	docs  []*fakeMarginDoc
}

// fakeMarginDoc holds the keys of the styles with fake margins of a
// document of a book, which the book finds once.
type fakeMarginDoc struct {
	once sync.Once
	keys map[string]bool
}

// doc returns the keys of the document at path, and its index in the
// documents of the book, or -1 when path is not a document of the book.
func (f *fakeMargins) doc(src Source, path string) (*fakeMarginDoc, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.index == nil {
		f.index = make(map[string]int, len(src.Documents))
		f.docs = make([]*fakeMarginDoc, len(src.Documents))
		for i, p := range src.Documents {
			if _, ok := f.index[p]; !ok {
				f.index[p] = i
			}
			f.docs[i] = &fakeMarginDoc{}
		}
	}
	i, ok := f.index[path]
	if !ok {
		return nil, -1
	}
	return f.docs[i], i
}

// fakeMarginKeys returns the keys of the styles with fake margins of the
// document at path and of the documents of the book before it. root and
// styleFor are the elements and the computed styles of that document, and
// whole is set when root is the whole document and not a part of it
// (D55). The book reads and styles each document before it that it did
// not lay out yet.
func (b *Book) fakeMarginKeys(path string, root *Element, styleFor *StyleFor, whole bool) map[string]bool {
	own := findFakeMargins(root, styleFor)
	d, n := b.fakeMargins.doc(b.src, path)
	if d == nil {
		return own
	}
	if whole {
		d.once.Do(func() { d.keys = own })
	}
	keys := map[string]bool{}
	for i := range n {
		e, _ := b.fakeMargins.doc(b.src, b.src.Documents[i])
		e.once.Do(func() { e.keys = b.scanFakeMargins(b.src.Documents[i]) })
		for k := range e.keys {
			keys[k] = true
		}
	}
	for k := range own {
		keys[k] = true
	}
	return keys
}

// scanFakeMargins reads and styles the document at path, and returns the
// keys of its styles with fake margins, or nil when it cannot be read.
func (b *Book) scanFakeMargins(path string) map[string]bool {
	h, err := LoadHTML(b.src, path, HTMLOptions{MediaType: b.src.MediaType, Limits: b.lim, Logger: b.opts.Logger})
	if err != nil {
		return nil
	}
	user := make([]CSSSource, len(b.src.StyleSheets))
	for i, text := range b.src.StyleSheets {
		user[i] = CSSSource{Text: text}
	}
	// The margins in em need the font size, and no font.
	styleFor, err := GetAllComputedStyles(h, ComputedStylesOptions{
		UserStylesheets:     user,
		PresentationalHints: true,
		MediumFontSize:      b.src.FontSize,
	})
	if err != nil {
		return nil
	}
	return findFakeMargins(h.EtreeElement, styleFor)
}

// removeFakeMargins removes the fake margins of the elements of root, as
// calibre does. styleFor gives the computed styles, and keys are the keys
// of the styles with fake margins (fakeMarginKeys).
//
// Some books give a left or a right margin to a block that holds the text,
// in place of a margin of the page. calibre removes such margins when it
// converts a book, with its option --remove-fake-margins, which is on by
// default. These rules come from probes of calibre of 2026-12-27, not from
// its code, which is under the GPL (D7):
//
//   - A text block is an element of display block that holds text or an
//     inline element itself, such as a paragraph.
//   - An element of display block with a left or a right margin that is
//     not zero and not auto, and that holds at least fakeMarginMin text
//     blocks, at any depth, has fake margins. A div with 5 paragraphs, or
//     with a div of 5 paragraphs, loses its margins, and a div with 4
//     paragraphs keeps them.
//   - The text blocks keep their own margins, such as 20 paragraphs with
//     a margin-left of 3em, or the dd of a dl.
//   - A list, such as a ul with 6 list items that each hold a paragraph,
//     keeps its margins. The paragraphs of its items count for the blocks
//     around it.
//   - calibre gives each element a class of its style. Each element with
//     the style of an element with fake margins, in any document of the
//     book, loses its left and right margins too.
//
// Project Gutenberg gives each div of the header and of the license at the
// end of a book a left margin of 2em. The div of the header that holds the
// title, the author and the other facts of the book holds 6 paragraphs, so
// it has fake margins, and the divs of the license, which have its style,
// are as wide as the page in calibre. A book with only the license keeps
// its margins.
//
// Port: calibre finds the styles in the whole book. ivy lays out each
// document on its own, so a document takes the styles of itself and of
// the documents before it. The key of a style is made of the properties
// of fakeMarginProperties.
func removeFakeMargins(root *Element, styleFor *StyleFor, keys map[string]bool) {
	if len(keys) == 0 {
		return
	}
	stack := []*Element{root}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		style := styleFor.Get(e, "")
		if style == nil {
			continue
		}
		if hasMargins(style) && keys[fakeMarginStyleKey(style)] {
			style.Set("margin_left", ZeroPixels)
			style.Set("margin_right", ZeroPixels)
		}
		stack = append(stack, e.Children...)
	}
}

// findFakeMargins returns the keys of the styles of the elements of root
// with fake margins. styleFor gives the computed styles.
func findFakeMargins(root *Element, styleFor *StyleFor) map[string]bool {
	keys := map[string]bool{}
	if root == nil || styleFor == nil {
		return keys
	}
	// Each frame counts the text blocks inside its element, in the order
	// of a walk after the children.
	type frame struct {
		e      *Element
		style  *Style
		next   int
		blocks int
	}
	style := styleFor.Get(root, "")
	if style == nil {
		return keys
	}
	stack := []frame{{e: root, style: style}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next < len(top.e.Children) {
			c := top.e.Children[top.next]
			top.next++
			if s := styleFor.Get(c, ""); s != nil && !tupleHas(s.Get("display"), "none") {
				stack = append(stack, frame{e: c, style: s})
			}
			continue
		}
		f := *top
		stack = stack[:len(stack)-1]
		if f.blocks >= fakeMarginMin && isBlock(f.style) && hasMargins(f.style) && !holdsListItems(f.e, styleFor) {
			keys[fakeMarginStyleKey(f.style)] = true
		}
		if len(stack) > 0 {
			parent := &stack[len(stack)-1]
			parent.blocks += f.blocks
			if isTextBlock(f.e, f.style, styleFor) {
				parent.blocks++
			}
		}
	}
	return keys
}

// holdsListItems reports whether an element holds a list item, as a list
// such as ul does.
func holdsListItems(e *Element, styleFor *StyleFor) bool {
	for _, child := range e.Children {
		if s := styleFor.Get(child, ""); s != nil && tupleHas(s.Get("display"), "list-item") {
			return true
		}
	}
	return false
}

// isBlock reports whether a style is of display block.
func isBlock(style *Style) bool {
	display, ok := style.Get("display").(Tuple)
	return ok && len(display) == 2 && isStr(display[0], "block") && isStr(display[1], "flow")
}

// isTextBlock reports whether e, with the computed style style, is a text
// block: an element of display block, not a list item or a table, that
// holds text or an inline element itself.
func isTextBlock(e *Element, style *Style, styleFor *StyleFor) bool {
	if !isBlock(style) {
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

// hasMargins reports whether a style has a left or a right margin that is
// not zero. It returns false when one of them is auto.
func hasMargins(style *Style) bool {
	left, lok := style.Get("margin_left").(Dimension)
	right, rok := style.Get("margin_right").(Dimension)
	return lok && rok && (left.Value != 0 || right.Value != 0)
}

// fakeMarginStyleKey returns the key of a style for removeFakeMargins: the
// computed values of fakeMarginProperties.
func fakeMarginStyleKey(style *Style) string {
	var b strings.Builder
	for _, name := range fakeMarginProperties {
		b.WriteString(ValueString(style.Get(name)))
		b.WriteByte(0)
	}
	return b.String()
}
