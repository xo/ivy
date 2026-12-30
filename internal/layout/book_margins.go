package layout

import (
	"runtime"
	"strings"
	"sync"
)

// fakeMarginMin is the least number of text blocks inside an element whose
// margins removeFakeMargins removes.
const fakeMarginMin = 5

// fakeMarginProperties are the properties whose computed values make the
// key of the style of an element for removeFakeMargins. The key holds an
// inherited property only when its value is not the value of the parent,
// except the font size, which it always holds.
var fakeMarginProperties = [...]string{
	"display", "margin_left", "margin_right", "margin_top", "margin_bottom",
	"padding_left", "padding_right", "padding_top", "padding_bottom",
	"font_size", "font_weight", "font_style", "text_align", "text_indent",
	"color", "background_color", "font_family", "line_height",
	"letter_spacing", "word_spacing", "text_transform", "white_space",
	"font_variant_caps", "text_decoration_line", "width", "height",
	"float", "border_top_width", "border_right_width", "border_bottom_width",
	"border_left_width", "border_top_style", "border_right_style",
	"border_bottom_style", "border_left_style",
}

// fakeMargins holds the blocks that can have fake margins of each document
// of a book (fakeMarginKeys). A book makes it lazily, and it is safe for
// concurrent use.
type fakeMargins struct {
	mu    sync.Mutex
	index map[string]int
	docs  []*fakeMarginDoc

	// once makes sides, the keys of the whole book, from the blocks of
	// all its documents.
	once  sync.Once
	sides fakeMarginSides
}

// fakeMarginDoc holds the blocks that can have fake margins of a document
// of a book, which the book finds once.
type fakeMarginDoc struct {
	once   sync.Once
	blocks []fakeMarginBlock
}

// fakeMarginBlock is a div that holds at least fakeMarginMin text blocks
// (findFakeMargins).
type fakeMarginBlock struct {
	// depth is the number of the ancestors of the div.
	depth int
	// left and right are its left and right margins as the book writes
	// them (writtenMargin).
	left, right string
	// leftSet and rightSet report whether the margins are not zero and
	// not auto.
	leftSet, rightSet bool
	// key is the key of its style (fakeMarginStyleKey).
	key string
}

// fakeMarginSides holds the keys of the styles that lose their left margin
// and the keys of the styles that lose their right margin
// (bookFakeMargins).
type fakeMarginSides struct {
	left, right map[string]bool
}

// doc returns the blocks of the document at path, or nil when path is not
// a document of the book.
func (f *fakeMargins) doc(src Source, path string) *fakeMarginDoc {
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
		return nil
	}
	return f.docs[i]
}

// fakeMarginKeys returns the keys of the styles with fake margins of the
// whole book. root and styleFor are the elements and the computed styles of
// the document at path, and whole is set when root is the whole document
// and not a part of it (D55). The book reads and styles each other
// document that it did not lay out yet, once, so that the first document
// that it lays out knows the fake margins of the documents after it. It
// reads them on goroutines, one for each CPU, so that the first page waits
// less.
func (b *Book) fakeMarginKeys(path string, root *Element, styleFor *StyleFor, whole bool) fakeMarginSides {
	d := b.fakeMargins.doc(b.src, path)
	if d == nil {
		return b.bookFakeMarginKeys(findFakeMargins(root, styleFor))
	}
	if whole {
		d.once.Do(func() { d.blocks = findFakeMargins(root, styleFor) })
	}
	b.fakeMargins.once.Do(func() { b.fakeMargins.sides = b.bookFakeMarginKeys(nil) })
	return b.fakeMargins.sides
}

// bookFakeMarginKeys returns the keys of the styles with fake margins of
// the documents of the book, and of the blocks extra of a document that is
// not one of them.
func (b *Book) bookFakeMarginKeys(extra []fakeMarginBlock) fakeMarginSides {
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for _, p := range b.src.Documents {
		e := b.fakeMargins.doc(b.src, p)
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			e.once.Do(func() { e.blocks = b.scanFakeMargins(p) })
		})
	}
	wg.Wait()
	docs := make([][]fakeMarginBlock, 0, len(b.src.Documents)+1)
	for _, p := range b.src.Documents {
		docs = append(docs, b.fakeMargins.doc(b.src, p).blocks)
	}
	docs = append(docs, extra)
	return bookFakeMargins(docs...)
}

// scanFakeMargins reads and styles the document at path, and returns its
// blocks that can have fake margins, or nil when it cannot be read or has
// no div that can have fake margins. It runs on a goroutine of its own, so it recovers from a panic.
func (b *Book) scanFakeMargins(path string) (blocks []fakeMarginBlock) {
	defer func() {
		if r := recover(); r != nil {
			blocks = nil
		}
	}()
	h, err := LoadHTML(b.src, path, HTMLOptions{MediaType: b.src.MediaType, Limits: b.lim, Logger: b.opts.Logger})
	if err != nil || !mayHaveFakeMargins(h.EtreeElement) {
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

// mayHaveFakeMargins reports whether a div of root holds at least
// fakeMarginMin elements p or div, the elements that can be text blocks.
// It needs no style, so that a document without such a div is not styled.
func mayHaveFakeMargins(root *Element) bool {
	// Each frame counts the elements p and div inside its element, in the
	// order of a walk after the children.
	type frame struct {
		e     *Element
		next  int
		count int
	}
	stack := []frame{{e: root}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next < len(top.e.Children) {
			top.next++
			stack = append(stack, frame{e: top.e.Children[top.next-1]})
			continue
		}
		f := *top
		stack = stack[:len(stack)-1]
		if f.e.Tag == "div" && f.count >= fakeMarginMin {
			return true
		}
		if len(stack) > 0 {
			parent := &stack[len(stack)-1]
			parent.count += f.count
			if f.e.Tag == "p" || f.e.Tag == "div" {
				parent.count++
			}
		}
	}
	return false
}

// bookFakeMargins returns the keys of the styles with fake margins of a
// book, from the blocks that can have fake margins of each of its
// documents (findFakeMargins). The blocks of the same depth make a level.
// When all the blocks of a level have the same left margin, and it is not
// zero, their styles lose their left margin. The right margin follows the
// same rule on its own.
func bookFakeMargins(docs ...[]fakeMarginBlock) fakeMarginSides {
	type level struct {
		left, right map[string]bool
		blocks      []fakeMarginBlock
	}
	levels := map[int]*level{}
	for _, blocks := range docs {
		for _, bl := range blocks {
			l := levels[bl.depth]
			if l == nil {
				l = &level{left: map[string]bool{}, right: map[string]bool{}}
				levels[bl.depth] = l
			}
			l.left[bl.left] = true
			l.right[bl.right] = true
			l.blocks = append(l.blocks, bl)
		}
	}
	sides := fakeMarginSides{left: map[string]bool{}, right: map[string]bool{}}
	for _, l := range levels {
		for _, bl := range l.blocks {
			if len(l.left) == 1 && bl.leftSet {
				sides.left[bl.key] = true
			}
			if len(l.right) == 1 && bl.rightSet {
				sides.right[bl.key] = true
			}
		}
	}
	return sides
}

// removeFakeMargins removes the fake margins of the elements of root, as
// calibre does. styleFor gives the computed styles, and sides holds the
// keys of the styles with fake margins (fakeMarginKeys).
//
// Some books give a left or a right margin to a block that holds the text,
// in place of a margin of the page. calibre removes such margins when it
// converts a book, with its option --remove-fake-margins, which is on by
// default. These rules come from probes of calibre of 2026-12-27, not from
// its code, which is under the GPL (D7):
//
//   - A text block is a p or a div that holds text or an inline element
//     itself. A heading, a blockquote or a list item does not count.
//   - A div that holds at least fakeMarginMin text blocks, at any depth,
//     can have fake margins, whatever its margins, even none. Another
//     element, such as a blockquote, a section or a dd, cannot. A div
//     with 5 paragraphs, or with a div or a blockquote of 5 paragraphs,
//     can have fake margins, and a div with 4 paragraphs cannot.
//   - The divs that can have fake margins and have the same number of
//     ancestors make a level, in the whole book. When all of them have
//     the same left margin, it is fake. Two such divs of the same level
//     with a left margin of 11px and 12px, or of 11px and 0, keep their
//     margins, even with 30 paragraphs in the first and 6 in the second.
//     A div of another level does not count. The right margin follows the
//     same rule on its own.
//   - calibre gives each element a class of its style. Each element with
//     the style of an element with a fake margin, in any document of the
//     book, loses that margin too.
//
// Project Gutenberg gives each div of the header and of the license at the
// end of a book a left margin of 2em. The div of the header that holds the
// title, the author and the other facts of the book holds 6 paragraphs, so
// it has fake margins, and the divs of the license, which have its style,
// are as wide as the page in calibre. A book with only the license keeps
// its margins.
//
// The key of a style is made of the properties of fakeMarginProperties
// (fakeMarginStyleKey). calibre compares the margins as they are written,
// so a div of 11px and a div of 0.6875em at 16px keep their margins, and
// they do not share a class. calibre gives a section a class without
// display block, so a section keeps a margin of 2em when a div with a
// margin of 2em loses it. Probes of calibre of 2026-12-27 show both. A
// probe of 2026-12-28 shows the same for the other elements of
// calibreNoDisplay, such as article and aside.
func removeFakeMargins(root *Element, styleFor *StyleFor, sides fakeMarginSides) {
	if len(sides.left) == 0 && len(sides.right) == 0 {
		return
	}
	type item struct {
		e      *Element
		parent *Style
	}
	stack := []item{{e: root}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		style := styleFor.Get(it.e, "")
		if style == nil {
			continue
		}
		// The key reads the margins before they change, and the children
		// do not inherit them.
		key := fakeMarginStyleKey(it.e, style, it.parent)
		for _, c := range it.e.Children {
			stack = append(stack, item{c, style})
		}
		if !hasMargins(style) {
			continue
		}
		if sides.left[key] {
			style.Set("margin_left", ZeroPixels)
		}
		if sides.right[key] {
			style.Set("margin_right", ZeroPixels)
		}
	}
}

// findFakeMargins returns the divs of root that can have fake margins.
// styleFor gives the computed styles.
func findFakeMargins(root *Element, styleFor *StyleFor) []fakeMarginBlock {
	var found []fakeMarginBlock
	if root == nil || styleFor == nil {
		return nil
	}
	// Each frame counts the text blocks inside its element, in the order
	// of a walk after the children.
	type frame struct {
		e      *Element
		style  *Style
		parent *Style
		next   int
		blocks int
	}
	style := styleFor.Get(root, "")
	if style == nil {
		return nil
	}
	stack := []frame{{e: root, style: style}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next < len(top.e.Children) {
			c := top.e.Children[top.next]
			top.next++
			if s := styleFor.Get(c, ""); s != nil && !tupleHas(s.Get("display"), "none") {
				stack = append(stack, frame{e: c, style: s, parent: top.style})
			}
			continue
		}
		f := *top
		stack = stack[:len(stack)-1]
		if f.blocks >= fakeMarginMin && f.e.Tag == "div" && isBlock(f.style) {
			left, lok := f.style.Get("margin_left").(Dimension)
			right, rok := f.style.Get("margin_right").(Dimension)
			found = append(found, fakeMarginBlock{
				depth:    len(stack),
				left:     writtenMargin(f.style, "margin_left"),
				right:    writtenMargin(f.style, "margin_right"),
				leftSet:  lok && rok && left.Value != 0,
				rightSet: lok && rok && right.Value != 0,
				key:      fakeMarginStyleKey(f.e, f.style, f.parent),
			})
		}
		if len(stack) > 0 {
			parent := &stack[len(stack)-1]
			parent.blocks += f.blocks
			if (f.e.Tag == "p" || f.e.Tag == "div") && isTextBlock(f.e, f.style, styleFor) {
				parent.blocks++
			}
		}
	}
	return found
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

// fakeMarginStyleKey returns the key of the style of e for
// removeFakeMargins: the computed values of fakeMarginProperties, with the
// margins as the book writes them (writtenMargin). parent is the style of
// the parent, or nil for the root. calibre gives each element a class of
// the properties that its own rules set, and not of the properties that it
// inherits, so the key leaves out an inherited value that is the value of
// the parent. Probes of calibre of 2026-12-27 show that a bold, centered,
// italic or monospace parent does not change the class of a child, and
// that a color, a font family, a line height, a border, a background, a
// letter spacing, a text decoration or a width of its own does. They also
// show that the class of a section has no display, so the key of a
// section is not the key of a div.
func fakeMarginStyleKey(e *Element, style, parent *Style) string {
	var b strings.Builder
	for _, name := range fakeMarginProperties {
		switch {
		case name == "display" && calibreNoDisplay[e.Tag]:
			b.WriteString("none of calibre")
		case name == "margin_left" || name == "margin_right":
			b.WriteString(writtenMargin(style, name))
		case parent != nil && name != "font_size" && Inherited[name] && ValueString(style.Get(name)) == ValueString(parent.Get(name)):
		default:
			b.WriteString(ValueString(style.Get(name)))
		}
		b.WriteByte(0)
	}
	return b.String()
}

// calibreNoDisplay are the elements whose class in calibre has no display,
// as for an element that calibre does not know, so that the class of such
// an element with a margin of 2em is not the class of a div with that
// margin. A probe of calibre 9.19 of 2026-12-28 shows it for each of these
// elements, which the default style sheet gives the display of a div. It
// shows display: block in the class of a div, a p, a blockquote, an
// address, a center, a form, a menu and a dir.
var calibreNoDisplay = map[string]bool{
	"article": true, "aside": true, "details": true, "dialog": true,
	"fieldset": true, "figcaption": true, "figure": true, "footer": true,
	"header": true, "hgroup": true, "legend": true, "listing": true,
	"main": true, "nav": true, "plaintext": true, "search": true,
	"section": true, "summary": true, "xmp": true,
}

// writtenMargin returns the margin key of a style as the book writes it,
// such as 11px or 0.6875em, as calibre compares the margins
// (removeFakeMargins). A margin of zero gives "0", and a margin that the
// cascade does not give as a length, such as auto or a value of var(),
// gives its computed value.
func writtenMargin(style *Style, key string) string {
	computed := style.Get(key)
	if d, ok := computed.(Dimension); ok && d.Value == 0 {
		return "0"
	}
	if c, ok := style.cascaded[key]; ok {
		if d, ok := c.value.(Dimension); ok {
			return ValueString(d)
		}
	}
	return ValueString(computed)
}
