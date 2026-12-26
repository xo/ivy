package layout

import (
	"encoding/binary"
	"hash/maphash"
	"strings"
	"sync"

	"github.com/xo/okage"
	"github.com/xo/okage/texmath"

	"github.com/xo/ivy/internal/formula"
)

// This file ports no file of WeasyPrint, which draws no MathML. It draws a
// math element of MathML as a replaced box, whose picture internal/formula
// lays out with texmath (D62).

// nsMathML is the namespace of MathML.
const nsMathML = "http://www.w3.org/1998/Math/MathML"

// mathTag is the tag of a math element.
const mathTag = "{" + nsMathML + "}math"

// maxMathDepth is the depth of the elements of a formula that the layout
// reads. A deeper element draws nothing.
const maxMathDepth = 64

// handleMath handles a math element of MathML. The formula is an inline
// replaced box, whose baseline sits on the baseline of the line. A formula
// with the attribute display="block" is a line of its own, centered. A
// formula that cannot be laid out keeps the boxes of its text. The size of
// the formula is the font size of the element, or with -ivy-math-size:
// x-height the size that gives it the x-height of the text
// (validateMathSize).
func handleMath(b *builder, element *Element, box *Box, _ string) []*Box {
	m := b.math
	b.math = mathLayout{}
	if m.element != element {
		m = b.layoutMath(element, box)
	}
	if m.obj == nil {
		return []*Box{box}
	}
	image := &ObjectImage{Name: "math", Object: m.obj}
	inline := box.Style.Copy()
	inline.Set("display", tupleOf("inline", "flow"))
	inline.Set("vertical_align", Float(-m.obj.Depth()/0.75))
	replaced := newReplacedBox(KindInlineReplaced, element.Tag, inline, element, image)
	if !m.block {
		return []*Box{replaced}
	}
	outer := box.Style.Copy()
	outer.Set("display", tupleOf("block", "flow"))
	outer.Set("text_align_all", String("center"))
	outer.Set("text_align_last", String("center"))
	outer.Set("text_indent", Dimension{0, "px"})
	return []*Box{makeBox(element.Tag, outer, []*Box{replaced}, element)}
}

// mathLayout is a formula that layoutMath laid out for a math element: the
// object of the formula, or nil when the formula cannot be laid out, and
// whether it is a block.
type mathLayout struct {
	element *Element
	obj     *formula.Object
	block   bool
}

// layoutMath lays out the formula of a math element, with the style of its
// box.
func (b *builder) layoutMath(element *Element, box *Box) mathLayout {
	m := mathLayout{element: element}
	if b.typesetter == nil {
		ts, err := formula.New()
		if err != nil {
			b.log.warning("Failed to load the math font: %v", err)
			return m
		}
		b.typesetter = ts
	}
	// The font size is in px, and the object is in points.
	size := num(box.Style.Get("font_size")) * 0.75
	if isStr(box.Style.Get("math_size"), "x-height") {
		if x := b.typesetter.XHeight(); x > 0 {
			size *= characterRatio(box.Style, "ex") / x
		}
	}
	color := mathColor(box.Style)
	var key formulaKey
	if b.formulas != nil {
		key = formulaKey{sum: formulaSum(element), size: size, color: color}
		if f, ok := b.formulas.get(key); ok {
			m.obj, m.block = f.obj, f.block
			return m
		}
	}
	list, block := formula.MathML(mathElement(element, 0))
	style := texmath.Text
	if block {
		style = texmath.Display
	}
	obj, err := b.typesetter.Layout(list, size, style, color)
	if err != nil {
		b.log.warning("Failed to lay out a formula: %v", err)
		return m
	}
	m.obj, m.block = obj, block
	b.formulas.put(key, m)
	return m
}

// maxFormulas is the number of formulas of a FormulaCache.
const maxFormulas = 4096

// FormulaCache keeps the formulas of MathML that the builds of the
// documents of a book laid out, so that a formula is laid out once. The
// count of a book, the galley and the pages each build a document, and
// they all take the formulas of the cache (D48, D57). A FormulaCache is
// safe for concurrent use, and the objects of formula are too. The zero
// value is an empty cache.
//
// Port: upstream draws no MathML.
type FormulaCache struct {
	mu sync.Mutex
	m  map[formulaKey]mathLayout
}

// formulaKey is the key of a formula: the hashes of the tree of its
// elements, its size and its color, the inputs of Typesetter.Layout. The
// tree gives the style.
type formulaKey struct {
	sum   [2]uint64
	size  float64
	color okage.Color
}

// get returns the formula of the key, and whether the cache holds it.
func (c *FormulaCache) get(key formulaKey) (mathLayout, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.m[key]
	return f, ok
}

// put keeps the formula of the key, without its element. A nil cache keeps
// nothing.
func (c *FormulaCache) put(key formulaKey, f mathLayout) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= maxFormulas {
		c.m = map[formulaKey]mathLayout{}
	}
	f.element = nil
	c.m[key] = f
}

// formulaSeeds are the seeds of the two hashes of formulaSum.
var formulaSeeds = [2]maphash.Seed{maphash.MakeSeed(), maphash.MakeSeed()}

// formulaSum returns two hashes of the elements of a formula that
// mathElement reads: the tag, the attributes, the text and the children of
// each element, with the tails of the children.
func formulaSum(e *Element) [2]uint64 {
	var h [2]maphash.Hash
	var n [8]byte
	write := func(s string) {
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		for i := range h {
			_, _ = h[i].Write(n[:])
			_, _ = h[i].WriteString(s)
		}
	}
	var walk func(e *Element, depth int)
	walk = func(e *Element, depth int) {
		write(e.Tag)
		write(e.Text)
		for _, a := range e.Attrib {
			write(a.Name)
			write(a.Value)
		}
		write("(")
		for _, c := range e.Children {
			write(c.Tail)
			if depth < maxMathDepth {
				walk(c, depth+1)
			}
		}
		write(")")
	}
	for i := range h {
		h[i].SetSeed(formulaSeeds[i])
	}
	walk(e, 0)
	return [2]uint64{h[0].Sum64(), h[1].Sum64()}
}

// skipMathChildren reports whether the builder can leave out the boxes of
// the text and of the children of the math element of box. handleMath
// drops them when it lays out the formula, so the builder lays out the
// formula first, and keeps it for handleMath. The builder still makes the
// boxes when the formula cannot be laid out, or when a box of a
// descendant changes the build outside the formula: a counter, an anchor,
// a footnote, a note, a running element, a named string, a bookmark, or a
// ::before or ::after with content, which can change the depth of the
// quotes.
func (b *builder) skipMathChildren(element *Element, box *Box) bool {
	if box.ElementTag != mathTag || !b.plainMath(element) {
		return false
	}
	b.math = b.layoutMath(element, box)
	return b.math.obj != nil
}

// plainMath reports whether the boxes of the descendants of element change
// nothing out of their own boxes, see skipMathChildren.
func (b *builder) plainMath(element *Element) bool {
	for _, child := range element.Children {
		style := b.styleFor(child, "")
		if style == nil || Equal(style.Get("display"), displayNone) {
			continue
		}
		if !plainMathStyle(style) {
			return false
		}
		for _, pseudo := range [...]string{"before", "after"} {
			ps := b.styleFor(child, pseudo)
			if ps != nil && !Equal(ps.Get("display"), displayNone) &&
				!isStrIn(ps.Get("content"), "normal", "inhibit", "none") {
				return false
			}
		}
		if !b.plainMath(child) {
			return false
		}
	}
	return true
}

// plainMathStyle reports whether the box of a style changes nothing out of
// the box, see skipMathChildren.
func plainMathStyle(style *Style) bool {
	if tupleHas(style.Get("display"), "list-item") || truthy(style.Get("anchor")) ||
		isStr(style.Get("float"), "footnote") || positionFunction(style.Get("position")) != "" ||
		!isStr(style.Get("string_set"), "none") || !isStr(style.Get("bookmark_level"), "none") {
		return false
	}
	for _, name := range [...]string{"counter_reset", "counter_set", "counter_increment"} {
		v := style.Get(name)
		if isStr(v, "auto") {
			continue
		}
		if t, ok := v.(Tuple); ok && len(t) > 0 {
			return false
		}
	}
	return true
}

// validateMathSize validates -ivy-math-size: 'auto' or 'x-height'. With
// 'auto', a formula of MathML is set at the font size of its element. With
// 'x-height', the size is scaled so that the x-height of the math font is
// the x-height of the font of the element, its unit ex. MathJax, which
// calibre draws MathML with, scales a formula so: a formula in a text of
// Liberation Sans is 1.195 times the font size in MathJax, whose font has
// an x-height of 0.442 em, and 1.116 times in STIX Two Math, whose
// x-height is 0.473 em. The property is inherited (D90).
var validateMathSize = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "x-height"
})

// mathElement returns the element e of MathML, and its children, for
// internal/formula. The text of an element is its text and the tails of its
// children.
func mathElement(e *Element, depth int) *formula.Element {
	name, _ := e.localName()
	out := &formula.Element{Name: name, Attrs: make(map[string]string, len(e.Attrib))}
	for _, a := range e.Attrib {
		out.Attrs[a.Name] = a.Value
	}
	var text strings.Builder
	text.WriteString(e.Text)
	for _, c := range e.Children {
		text.WriteString(c.Tail)
		if depth < maxMathDepth {
			out.Children = append(out.Children, mathElement(c, depth+1))
		}
	}
	out.Text = text.String()
	return out
}

// mathColor returns the color of the text of the style.
func mathColor(style *Style) okage.Color {
	r, g, b, alpha := srgbOf(getColor(style, "color"))
	c, ok := okage.ColorFromRGBA(float32(r), float32(g), float32(b), float32(alpha))
	if !ok {
		return okage.ColorBlack
	}
	return c
}
