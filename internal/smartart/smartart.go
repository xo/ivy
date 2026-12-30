package smartart

import (
	"cmp"
	"math"
	"slices"

	"github.com/xo/okage/roxmltree"
)

// Parts are the parts of a diagram, as their root elements. Style and
// Colors can be the zero node.
type Parts struct {
	// Data is dgm:dataModel, and Layout is dgm:layoutDef.
	Data, Layout roxmltree.Node
	// Style is dgm:styleDef, and Colors is dgm:colorsDef.
	Style, Colors roxmltree.Node
}

// Options are the size of a diagram and the functions that measure its
// text.
type Options struct {
	// Width and Height are the size of the frame of the diagram in points.
	Width, Height float64
	// MaxNodes is the number of the layout nodes that the layout makes at
	// most. A value of 0 or less gives 4096.
	MaxNodes int
	// Measure returns the width in points of the text in the font font of
	// the size size in points. The font "" is the minor font of the theme.
	// A nil Measure takes widths near those of Calibri.
	Measure func(text, font string, size float64, bold, italic bool) float64
	// TextRect returns the insets of the box of the text of the preset
	// geometry prst of the size w by h points, with the adjust values adj.
	// A nil TextRect takes the whole box.
	TextRect func(prst string, adj map[string]float64, w, h float64) (l, t, r, b float64)
}

// passes is the number of times that the layout lays out the diagram: a
// size of the text that the fit changes can change the sizes of the
// nodes, which can change the fit again.
const passes = 2

// Drawing lays out the diagram of the parts p, in the frame that o gives,
// and returns its shapes as the text of a part dsp:drawing. It returns
// false when the diagram has no shape.
func Drawing(p Parts, o Options) (string, bool) {
	if !valid(p.Data) || !valid(p.Layout) || !(o.Width > 0) || !(o.Height > 0) ||
		math.IsInf(o.Width, 0) || math.IsInf(o.Height, 0) {
		return "", false
	}
	maxNodes := o.MaxNodes
	if maxNodes <= 0 {
		maxNodes = 4096
	}
	m, ok := parseModel(p.Data, maxNodes)
	if !ok {
		return "", false
	}
	root, ok := build(m, p.Layout, maxNodes)
	if !ok {
		return "", false
	}
	d := &diagram{
		m:      m,
		root:   root,
		s:      newSolver(root),
		o:      o,
		mea:    measurer{measure: o.Measure},
		text:   map[*node]*textBox{},
		styles: parseStyles(p.Style, p.Colors),
	}
	d.lay()
	return d.write()
}

// nameGroups returns the nodes of text of each name of a layout node, as
// groups of equal sizes of text. PowerPoint gives each text of a layout
// node the same size, the smallest that fits: the four texts txTwo of the
// layout hierarchy4 are 30 points, where the shortest of them fits at 35
// (the diagrams of poi/pptx/custom-geometry.pptx). A text that the user
// sized keeps its size.
func nameGroups(root *node) []group {
	byName := map[string][]*node{}
	var names []string
	walk(root, func(n *node) {
		if n.alg != "tx" || n.name == "" {
			return
		}
		if _, ok := byName[n.name]; !ok {
			names = append(names, n.name)
		}
		byName[n.name] = append(byName[n.name], n)
	}, 0)
	var out []group
	for _, name := range names {
		if ns := byName[name]; len(ns) > 1 {
			out = append(out, group{typ: "primFontSz", nodes: ns})
		}
	}
	return out
}

// diagram is a diagram that the package lays out.
type diagram struct {
	m    *model
	root *node
	s    *solver
	o    Options
	mea  measurer
	// text maps each node that shows text onto its text.
	text map[*node]*textBox
	// fonts are the sizes of the text that the fit gave.
	fonts map[key]float64
	// heights are the heights of the texts that grew to hold their text,
	// before they grew.
	heights map[*node]float64
	// styles are the style labels of the style and of the colors.
	styles *styles
}

// walk calls f for n and for each node under it, depth first.
func walk(n *node, f func(n *node), depth int) {
	if depth > maxDepth {
		return
	}
	f(n)
	for _, c := range n.children {
		walk(c, f, depth+1)
	}
}

// lay lays out the tree and fits its text.
func (d *diagram) lay() {
	d.fonts = map[key]float64{}
	for range passes {
		// a pass starts again from the sizes of the text
		d.s.over = map[key]float64{}
		for k, v := range d.fonts {
			d.s.over[k] = v
		}
		d.s.over[key{d.root, "w"}] = d.o.Width
		d.s.over[key{d.root, "h"}] = d.o.Height
		clear(d.s.cache)
		walk(d.root, func(n *node) {
			n.placed, n.rot, n.adj = false, 0, nil
		}, 0)
		l := &layout{s: d.s}
		l.place(d.root, 0, 0, d.o.Width, d.o.Height)
		l.run(d.root, 0)
		clear(d.text)
		d.heights = map[*node]float64{}
		walk(d.root, func(n *node) {
			if n.alg != "tx" {
				return
			}
			if tb := d.fit(n); tb != nil {
				d.text[n] = tb
			}
		}, 0)
		d.equalize()
		for n := range d.text {
			for _, typ := range []string{"primFontSz", "secFontSz"} {
				if v, ok := d.s.over[key{n, typ}]; ok {
					d.fonts[key{n, typ}] = v
				}
			}
		}
	}
}

// fontRange returns the size of the text that the shrinking type of n
// starts at, the smallest size that its rule allows, and that type.
func (d *diagram) fontRange(n *node) (float64, float64, string) {
	typ := "primFontSz"
	r, hasRule := d.s.rule(n, typ)
	if r2, ok := d.s.rule(n, "secFontSz"); ok && !hasRule {
		typ, r, hasRule = "secFontSz", r2, true
	}
	top, ok := d.s.value(n, typ)
	if !ok || !(top > 0) || math.IsInf(top, 0) {
		top = defaultFontSize
		if _, has := d.s.defs[key{n, typ}]; !has && !hasRule {
			r, hasRule = rule{val: 5}, true
		}
	}
	lo := top
	if hasRule && !math.IsNaN(r.val) {
		lo = min(max(r.val, minFontSize), top)
	}
	return top, lo, typ
}

// fit returns the text of the node n with the largest size that fits its
// box, within the rules of n, or nil for a node without text.
func (d *diagram) fit(n *node) *textBox {
	paras := paragraphs(n)
	if len(paras) == 0 {
		return nil
	}
	top, lo, typ := d.fontRange(n)
	for sz := top; sz > lo; sz-- {
		if tb, ok := d.compose(n, paras, typ, sz); ok {
			d.grow(n, tb)
			return tb
		}
	}
	tb, _ := d.compose(n, paras, typ, lo)
	d.grow(n, tb)
	return tb
}

// room returns the height that a text of a row of the algorithm lin can
// grow to, when its rule lets its height grow without end, or 0. The
// texts of the layout BarList grow up from the bottom of the diagram to
// hold their text, and the size of the text shrinks only for a word that
// does not fit across (libreoffice/pptx/bar-list.pptx).
func (d *diagram) room(n *node) float64 {
	p := n.parent
	if p == nil || p.alg != "lin" || n.shape.rot != 0 {
		return 0
	}
	if r, ok := d.s.rule(n, "h"); !ok || !math.IsInf(r.val, 1) {
		return 0
	}
	if dir := p.param("linDir", "fromL"); dir != "fromL" && dir != "fromR" {
		return 0
	}
	return max(p.h, n.h)
}

// grow makes the box of the text n as tall as its text tb, within the
// room of n, at the place across the line that nodeVertAlign of its
// parent gives.
func (d *diagram) grow(n *node, tb *textBox) {
	base, ok := d.heights[n]
	if !ok {
		base = n.h
	}
	room := d.room(n)
	if tb == nil || room <= base {
		return
	}
	d.heights[n] = base
	th, _ := d.mea.height(tb.paras, n.w-tb.lMarg-tb.rMarg)
	h := max(min(th+tb.tMarg+tb.bMarg, room), base)
	p := n.parent
	n.y = p.y + (p.h-h)*align(p.param("nodeVertAlign", "mid"))
	n.h = h
}

// compose sets the size sz of the type typ of n, and returns the text of
// n with it, and whether the text fits the box of n.
func (d *diagram) compose(n *node, paras []para, typ string, sz float64) (*textBox, bool) {
	d.s.set(n, typ, sz)
	prim := d.s.valueOr(n, "primFontSz", sz)
	sec, ok := d.s.value(n, "secFontSz")
	if !ok || !(sec > 0) || math.IsInf(sec, 0) {
		sec = prim * childRatio
	}
	if typ == "primFontSz" {
		d.s.set(n, "primFontSz", prim)
	}
	tb := &textBox{paras: slices.Clone(paras)}
	children := false
	for i := range tb.paras {
		p := &tb.paras[i]
		if p.level == 0 {
			p.size = prim
		} else {
			p.size = sec
		}
		if p.custT {
			p.size = paraSize(*p, p.size)
		}
		if p.level > 0 || p.bullet {
			children = true
		}
	}
	// a margin that no constraint gives is defaultMargin of the size of
	// the first paragraph
	def := 0.0
	if len(tb.paras) > 0 {
		def = defaultMargin * tb.paras[0].size
	}
	tb.lMarg = max(d.s.valueOr(n, "lMarg", def), 0)
	tb.rMarg = max(d.s.valueOr(n, "rMarg", def), 0)
	tb.tMarg = max(d.s.valueOr(n, "tMarg", def), 0)
	tb.bMarg = max(d.s.valueOr(n, "bMarg", def), 0)
	if children {
		tb.algn = alignOf(n.param("shpTxLTRAlignCh", "l"))
		tb.anchor = anchorOf(n.param("txAnchorVertCh", "t"))
	} else {
		tb.algn = alignOf(n.param("parTxLTRAlign", "ctr"))
		tb.anchor = anchorOf(n.param("txAnchorVert", "mid"))
	}
	w, h := n.w, n.h
	if n.draws() && n.shape.rot == 0 && d.o.TextRect != nil {
		l, t, r, b := d.o.TextRect(n.shape.typ, adjMap(n), w, h)
		w, h = w-l-r, h-t-b
	}
	if room := d.room(n); room > h {
		h = room
	}
	aw := w - tb.lMarg - tb.rMarg
	ah := h - tb.tMarg - tb.bMarg
	th, fits := d.mea.height(tb.paras, aw)
	return tb, fits && th <= ah*(1+1e-6)
}

// adjMap returns the adjust values of the shape of n by their names.
func adjMap(n *node) map[string]float64 {
	m := map[string]float64{}
	for _, g := range adjustments(n) {
		m[g.name] = g.val
	}
	return m
}

// alignOf returns the alignment of a:pPr for a text alignment of the
// layout.
func alignOf(a string) string {
	switch a {
	case "l", "r", "ctr", "just", "dist":
		return a
	}
	return "ctr"
}

// anchorOf returns the anchor of a:bodyPr for a vertical anchor of the
// layout.
func anchorOf(a string) string {
	switch a {
	case "t", "b":
		return a
	}
	return "ctr"
}

// equalize gives the nodes of each group of equal sizes of text the
// smallest of their sizes.
func (d *diagram) equalize() {
	for _, g := range d.s.groups {
		small := math.Inf(1)
		for _, n := range g.nodes {
			if _, ok := d.text[n]; !ok {
				continue
			}
			if v, ok := d.s.value(n, g.typ); ok {
				small = min(small, v)
			}
		}
		if math.IsInf(small, 0) {
			continue
		}
		for _, n := range g.nodes {
			if _, ok := d.text[n]; !ok {
				continue
			}
			if v, ok := d.s.value(n, g.typ); ok && v > small {
				_, _, typ := d.fontRange(n)
				if typ != g.typ {
					d.s.set(n, g.typ, small)
					typ = g.typ
				}
				if tb, _ := d.compose(n, paragraphs(n), typ, small); tb != nil {
					d.text[n] = tb
					d.grow(n, tb)
				}
			}
		}
	}
}

// write writes the shapes of the tree as a part dsp:drawing.
func (d *diagram) write() (string, bool) {
	sty := d.styles
	type labelCount struct {
		ids map[string]int
	}
	labels := map[string]*labelCount{}
	var shapes []shapeOut
	order := 0
	walk(d.root, func(n *node) {
		tb := d.text[n]
		if !n.placed || (!n.draws() && tb == nil && !(isConn(n) && n.w > 0)) {
			return
		}
		lbl := d.label(n)
		lc := labels[lbl]
		if lc == nil {
			lc = &labelCount{ids: map[string]int{}}
			labels[lbl] = lc
		}
		if _, ok := lc.ids[n.pt.id]; !ok {
			lc.ids[n.pt.id] = len(lc.ids)
		}
		shapes = append(shapes, shapeOut{
			n:        n,
			z:        order + n.shape.zOrderOff,
			geometry: n.draws() || (isConn(n) && n.w > 0),
			text:     tb != nil,
			tb:       tb,
			pres:     d.m.pres[presKey{n.pt.id, n.name}],
		})
		order++
	}, 0)
	if len(shapes) == 0 {
		return "", false
	}
	for i := range shapes {
		n := shapes[i].n
		lbl := d.label(n)
		idx, cnt := labels[lbl].ids[n.pt.id], len(labels[lbl].ids)
		if p := shapes[i].pres; p != nil && p.hasPresStyle && p.presStyleCnt > 0 {
			idx, cnt = p.presStyleIdx, p.presStyleCnt
		}
		shapes[i].st = sty.of(lbl, idx, cnt)
	}
	// a shape that zOrderOff moves onto the place of another shape goes
	// past it: the text of the layout process4, with a zOrderOff of 1,
	// draws over the arrow that follows it (page 28 of
	// poi/pptx/stress022.pptx)
	slices.SortStableFunc(shapes, func(a, b shapeOut) int {
		if c := cmp.Compare(a.z, b.z); c != 0 {
			return c
		}
		return cmp.Compare(a.n.shape.zOrderOff, b.n.shape.zOrderOff)
	})
	var w writer
	w.begin()
	for _, s := range shapes {
		w.shape(s)
	}
	w.end()
	return w.sb.String(), true
}

// label returns the style label of the shape of n.
func (d *diagram) label(n *node) string {
	if n.styleLbl != "" {
		return n.styleLbl
	}
	if p := d.m.pres[presKey{n.pt.id, n.name}]; p != nil && p.presStyleLbl != "" {
		return p.presStyleLbl
	}
	switch n.pt.typ {
	case "sibTrans":
		return "sibTrans2D1"
	case "parTrans":
		return "parChTrans1D1"
	}
	return "node1"
}
