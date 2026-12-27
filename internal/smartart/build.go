package smartart

import (
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"
)

// node is a layout node of the tree that the layout definition makes for a
// data model: dgm:layoutNode for one point.
type node struct {
	// name is the name of the layout node.
	name string
	// pt is the point of the data model that the node stands for.
	pt *point
	// parent and children make the tree.
	parent   *node
	children []*node

	// alg is the type of the algorithm, and params are its parameters.
	alg    string
	params map[string]string
	// shape is the shape of the node.
	shape shapeDef
	// presOf are the points whose text the node shows.
	presOf []*point
	// constrs and rules are the constraints and the rules of the node.
	constrs []constraint
	rules   []rule
	// vars are the variables of the node, with those of its ancestors.
	vars map[string]string
	// styleLbl is the style label of the node.
	styleLbl string

	// cust is the size that the user gave the shape of the node.
	cust custom
	// fill is the part of its size across its line that the children of a
	// node of lin fill, when their custom sizes make them smaller than the
	// node, and 0 when they fill it. lin made the node that much smaller.
	fill float64
	// growX and growY are the factors by which lin made a composite larger
	// along its line, to hold a child that the user made larger, or 0 or
	// 1 for none. The composite places its children in the middle of the
	// box without the growth.
	growX, growY float64

	// pos and cnt place the point of the node in the set of its forEach,
	// from 1.
	pos, cnt int

	// x, y, w and h are the box of the node in the space of the diagram,
	// and placed reports whether its parent placed it.
	x, y, w, h float64
	placed     bool
	// fx and fy scale the values of the children of the node into its
	// box.
	fx, fy float64
	// rot is the rotation that an algorithm gives the node, in degrees.
	rot float64
	// adj are the adjust values that an algorithm gives the shape, and
	// geom is the preset geometry that it gives, such as the circular
	// arrow of a curved connector.
	adj  map[string]float64
	geom string
}

// shapeDef is dgm:shape of a layout node.
type shapeDef struct {
	typ       string
	rot       float64
	hideGeom  bool
	zOrderOff int
	adj       []adjust
}

// adjust is dgm:adj: the adjust value idx of the shape, as a fraction.
type adjust struct {
	idx int
	val float64
}

// param returns the parameter name of the algorithm of n, or def.
func (n *node) param(name, def string) string {
	if v, ok := n.params[name]; ok && v != "" {
		return v
	}
	return def
}

// draws reports whether n has a geometry to draw.
func (n *node) draws() bool {
	return n.shape.typ != "" && n.shape.typ != "none" && n.shape.typ != "conn" && !n.shape.hideGeom
}

// builder walks a layout definition over a data model.
type builder struct {
	m *model
	// forEach maps the name of a dgm:forEach onto it, for the attribute ref.
	forEach map[string]roxmltree.Node
	// nodes counts the layout nodes, within maxNodes.
	nodes, maxNodes int
	// depth is the depth of the walk, within maxDepth.
	depth int
	// pos is the place of the point of the current dgm:forEach in its set.
	pos, cnt int
	// rootVars are the variables that the data model gives the root.
	rootVars map[string]string
}

// maxDepth is the depth of the layout nodes and of the elements of a
// layout definition that the walk follows.
const maxDepth = 64

// build makes the tree of layout nodes of the layout definition def over
// the data model m. It returns false when def holds no layout node.
func build(m *model, def roxmltree.Node, maxNodes int) (*node, bool) {
	ln, ok := child(def, "layoutNode")
	if !ok {
		return nil, false
	}
	b := &builder{m: m, forEach: map[string]roxmltree.Node{}, maxNodes: maxNodes, pos: 1, cnt: 1}
	for e := range def.Descendants() {
		if e.IsElement() && e.TagName().Name() == "forEach" {
			if name := attr(e, "name"); name != "" {
				if _, dup := b.forEach[name]; !dup {
					b.forEach[name] = e
				}
			}
		}
	}
	// the presentation point of the root holds the variables that the
	// user set, such as dir
	b.rootVars = map[string]string{}
	p := m.pres[presKey{m.root.id, attr(ln, "name")}]
	if p == nil {
		for _, q := range m.points {
			if q.typ == "pres" && q.presAssoc == m.root.id && valid(q.presVars) {
				p = q
				break
			}
		}
	}
	if p != nil && valid(p.presVars) {
		for v := range p.presVars.Children() {
			if v.IsElement() {
				b.rootVars[v.TagName().Name()] = attr(v, "val")
			}
		}
	}
	root := b.layoutNode(ln, m.root, nil)
	return root, root != nil
}

// layoutNode makes the layout node of def for the point pt.
func (b *builder) layoutNode(def roxmltree.Node, pt *point, parent *node) *node {
	if b.nodes >= b.maxNodes || b.depth >= maxDepth {
		return nil
	}
	b.nodes++
	n := &node{
		name:     attr(def, "name"),
		pt:       pt,
		parent:   parent,
		params:   map[string]string{},
		styleLbl: attr(def, "styleLbl"),
		pos:      b.pos,
		cnt:      b.cnt,
		cust:     custom{scaleX: 1, scaleY: 1},
	}
	if p := b.m.pres[presKey{pt.id, n.name}]; p != nil {
		n.cust = p.cust
	}
	if parent != nil {
		n.vars = maps.Clone(parent.vars)
		if n.styleLbl == "" {
			n.styleLbl = parent.styleLbl
		}
	} else {
		n.vars = maps.Clone(b.rootVars)
	}
	b.depth++
	b.content(n, def, pt)
	b.depth--
	if parent == nil {
		maps.Copy(n.vars, b.rootVars)
	}
	return n
}

// content reads the children of the element el of the layout node n, for
// the point pt.
func (b *builder) content(n *node, el roxmltree.Node, pt *point) {
	if b.depth >= maxDepth {
		return
	}
	for e := range el.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "layoutNode":
			if c := b.layoutNode(e, pt, n); c != nil {
				n.children = append(n.children, c)
			}
		case "forEach":
			b.forEachNode(n, e, pt)
		case "choose":
			b.choose(n, e, pt)
		case "alg":
			n.alg = attr(e, "type")
			n.params = map[string]string{}
			for p := range e.Children() {
				if p.IsElement() && p.TagName().Name() == "param" {
					n.params[attr(p, "type")] = attr(p, "val")
				}
			}
		case "shape":
			n.shape = parseShape(e)
		case "presOf":
			n.presOf = b.selectPoints(pt, e)
		case "constrLst":
			for c := range e.Children() {
				if c.IsElement() && c.TagName().Name() == "constr" {
					n.constrs = append(n.constrs, parseConstraint(c, n))
				}
			}
		case "ruleLst":
			for c := range e.Children() {
				if c.IsElement() && c.TagName().Name() == "rule" {
					n.rules = append(n.rules, parseRule(c, n))
				}
			}
		case "varLst":
			for v := range e.Children() {
				if v.IsElement() {
					n.vars[v.TagName().Name()] = attr(v, "val")
				}
			}
		}
	}
}

// forEachNode walks dgm:forEach el for the points that it selects from pt.
func (b *builder) forEachNode(n *node, el roxmltree.Node, pt *point) {
	if ref := attr(el, "ref"); ref != "" {
		if r, ok := b.forEach[ref]; ok {
			el = r
		}
	}
	pts := b.selectPoints(pt, el)
	hide := attrOr(el, "hideLastTrans", "true")
	pos, cnt := b.pos, b.cnt
	// pos and revPos count the points in the order of the data model,
	// also when a negative step walks them from the end: PowerPoint gives
	// the box of the layout process4, which walks its nodes back from the
	// last, to the last node, whose revPos is 1 (page 28 of
	// poi/pptx/stress022.pptx).
	steps := strings.Fields(attr(el, "step"))
	back := len(steps) > 0 && atoiOr(steps[len(steps)-1], 1) < 0
	b.depth++
	for i, p := range pts {
		if (hide == "true" || hide == "1") && isLastTrans(p) {
			continue
		}
		b.pos, b.cnt = i+1, len(pts)
		if back {
			b.pos = len(pts) - i
		}
		b.content(n, el, p)
	}
	b.depth--
	b.pos, b.cnt = pos, cnt
}

// isLastTrans reports whether p is the sibling transition after the last
// child of its parent.
func isLastTrans(p *point) bool {
	if p.typ != "sibTrans" || p.parent == nil {
		return false
	}
	items := p.parent.items
	for i := len(items) - 1; i >= 0; i-- {
		if items[i] == p {
			return true
		}
		if isNode(items[i]) {
			return false
		}
	}
	return false
}

// choose walks the first branch of dgm:choose el whose condition holds.
func (b *builder) choose(n *node, el roxmltree.Node, pt *point) {
	for e := range el.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "if":
			if b.holds(n, e, pt) {
				b.depth++
				b.content(n, e, pt)
				b.depth--
				return
			}
		case "else":
			b.depth++
			b.content(n, e, pt)
			b.depth--
			return
		}
	}
}

// holds reports whether the condition of dgm:if el holds for the point pt
// of the layout node n.
func (b *builder) holds(n *node, el roxmltree.Node, pt *point) bool {
	op, val := attr(el, "op"), attr(el, "val")
	switch attr(el, "func") {
	case "var":
		v, ok := n.vars[attr(el, "arg")]
		if !ok || v == "" {
			v = varDefault(attr(el, "arg"))
		}
		return compare(v, op, val)
	case "cnt":
		return compareNum(float64(len(b.selectPoints(pt, el))), op, val)
	case "pos":
		return compareNum(float64(b.pos), op, val)
	case "revPos":
		return compareNum(float64(b.cnt-b.pos+1), op, val)
	case "posEven":
		return compareNum(float64(1-b.pos%2), op, val)
	case "posOdd":
		return compareNum(float64(b.pos%2), op, val)
	case "depth":
		return compareNum(float64(pt.depth), op, val)
	case "maxDepth":
		d := 0
		for _, p := range b.selectPoints(pt, el) {
			d = max(d, p.depth)
		}
		return compareNum(float64(d), op, val)
	}
	return false
}

// varDefault returns the value of the variable name when the layout gives
// none.
func varDefault(name string) string {
	switch name {
	case "dir":
		return "norm"
	case "hierBranch":
		return "std"
	case "bulletEnabled", "orgChart":
		return "false"
	case "chMax", "chPref":
		return "-1"
	case "resizeHandles":
		return "rel"
	case "animOne":
		return "one"
	case "animLvl":
		return "none"
	}
	return ""
}

// compare compares the value v with val by the operator op.
func compare(v, op, val string) bool {
	a, errA := strconv.ParseFloat(v, 64)
	if _, errC := strconv.ParseFloat(val, 64); errA == nil && errC == nil {
		return compareNum(a, op, val)
	}
	if bv, ok := boolOf(v); ok {
		if bc, ok := boolOf(val); ok {
			v, val = strconv.FormatBool(bv), strconv.FormatBool(bc)
		}
	}
	switch op {
	case "equ":
		return v == val
	case "neq":
		return v != val
	}
	return false
}

// boolOf returns the boolean of s.
func boolOf(s string) (bool, bool) {
	switch s {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	}
	return false, false
}

// compareNum compares the number v with val by the operator op.
func compareNum(v float64, op, val string) bool {
	c, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil {
		if b, ok := boolOf(val); ok {
			c = 0
			if b {
				c = 1
			}
		} else {
			return false
		}
	}
	switch op {
	case "equ":
		return v == c
	case "neq":
		return v != c
	case "gt":
		return v > c
	case "lt":
		return v < c
	case "gte":
		return v >= c
	case "lte":
		return v <= c
	}
	return false
}

// selectPoints returns the points that the attributes axis, ptType, st,
// cnt and step of el select from pt, as dgm:forEach, dgm:if and dgm:presOf
// give them. Each item of the lists is a step from the points of the step
// before.
func (b *builder) selectPoints(pt *point, el roxmltree.Node) []*point {
	axes := strings.Fields(attr(el, "axis"))
	if len(axes) == 0 {
		return nil
	}
	types := strings.Fields(attr(el, "ptType"))
	sts := strings.Fields(attr(el, "st"))
	cnts := strings.Fields(attr(el, "cnt"))
	steps := strings.Fields(attr(el, "step"))
	set := []*point{pt}
	for i, axis := range axes {
		var next []*point
		for _, p := range set {
			pts := filterType(axisPoints(b.m, p, axis), item(types, i, "all"))
			pts = window(pts, atoiOr(item(sts, i, ""), 1), atoiOr(item(cnts, i, ""), 0), atoiOr(item(steps, i, ""), 1))
			next = append(next, pts...)
			if len(next) > 1<<14 {
				break
			}
		}
		set = next
	}
	return set
}

// item returns the item i of list, or def.
func item(list []string, i int, def string) string {
	if i < len(list) {
		return list[i]
	}
	return def
}

// atoiOr returns the integer s, or def.
func atoiOr(s string, def int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

// window returns the points of pts from st, from 1, every step points, at
// most cnt of them, or all for a cnt of 0. A negative st counts from the
// end.
func window(pts []*point, st, cnt, step int) []*point {
	if st < 0 {
		st = len(pts) + st + 1
	}
	if st < 1 {
		st = 1
	}
	if step == 0 {
		step = 1
	}
	var out []*point
	if step > 0 {
		for i := st - 1; i < len(pts); i += step {
			out = append(out, pts[i])
			if cnt > 0 && len(out) == cnt {
				break
			}
		}
	} else {
		for i := st - 1; i >= 0 && i < len(pts); i += step {
			out = append(out, pts[i])
			if cnt > 0 && len(out) == cnt {
				break
			}
		}
	}
	return out
}

// filterType returns the points of pts of the type typ, as ST_ElementType
// names it.
func filterType(pts []*point, typ string) []*point {
	if typ == "all" || typ == "" {
		return pts
	}
	var out []*point
	for _, p := range pts {
		if matchType(p, typ) {
			out = append(out, p)
		}
	}
	return out
}

// matchType reports whether the point p has the type typ.
func matchType(p *point, typ string) bool {
	switch typ {
	case "", "all":
		return true
	case "node", "norm":
		return p.typ == "node"
	case "nonNorm":
		return p.typ != "node"
	case "nonAsst":
		return p.typ != "asst"
	}
	return p.typ == typ
}

// axisPoints returns the points of the axis axis of p.
func axisPoints(m *model, p *point, axis string) []*point {
	switch axis {
	case "self":
		return []*point{p}
	case "ch":
		return p.items
	case "des":
		var out []*point
		descendants(p, &out, 0)
		return out
	case "desOrSelf":
		out := []*point{p}
		descendants(p, &out, 0)
		return out
	case "par":
		if p.parent != nil {
			return []*point{p.parent}
		}
	case "ancst", "ancstOrSelf":
		var out []*point
		if axis == "ancstOrSelf" {
			out = append(out, p)
		}
		for q := p.parent; q != nil && len(out) < 256; q = q.parent {
			out = append(out, q)
		}
		return out
	case "root":
		return []*point{m.root}
	case "followSib", "follow":
		if p.parent == nil {
			return nil
		}
		items := p.parent.items
		var out []*point
		for i, q := range items {
			if q != p {
				continue
			}
			for _, s := range items[i+1:] {
				out = append(out, s)
				if axis == "follow" {
					descendants(s, &out, 0)
				}
			}
			break
		}
		return out
	case "precedSib", "preced":
		if p.parent == nil {
			return nil
		}
		items := p.parent.items
		var out []*point
		for i, q := range items {
			if q != p {
				continue
			}
			for j := i - 1; j >= 0; j-- {
				out = append(out, items[j])
				if axis == "preced" {
					descendants(items[j], &out, 0)
				}
			}
			break
		}
		return out
	}
	return nil
}

// descendants appends the points under p to out, depth first.
func descendants(p *point, out *[]*point, depth int) {
	if depth > 256 || len(*out) > 1<<14 {
		return
	}
	for _, c := range p.items {
		*out = append(*out, c)
		descendants(c, out, depth+1)
	}
}

// parseShape reads dgm:shape.
func parseShape(e roxmltree.Node) shapeDef {
	s := shapeDef{
		typ:       attr(e, "type"),
		rot:       parseFloat(attr(e, "rot"), 0),
		zOrderOff: atoi(attr(e, "zOrderOff")),
	}
	s.hideGeom = attr(e, "hideGeom") == "1" || attr(e, "hideGeom") == "true"
	if l, ok := child(e, "adjLst"); ok {
		for a := range l.Children() {
			if a.IsElement() && a.TagName().Name() == "adj" {
				s.adj = append(s.adj, adjust{idx: atoi(attr(a, "idx")), val: parseFloat(attr(a, "val"), 0)})
			}
		}
	}
	return s
}

// parseFloat returns the number s, or def. INF is the infinity.
func parseFloat(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	switch s {
	case "":
		return def
	case "INF":
		return math.Inf(1)
	case "-INF":
		return math.Inf(-1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}
