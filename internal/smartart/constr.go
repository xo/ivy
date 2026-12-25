package smartart

import (
	"math"

	"github.com/xo/okage/roxmltree"
)

// constraint is dgm:constr of a layout node.
type constraint struct {
	typ, forRel, forName, ptType           string
	refType, refFor, refForName, refPtType string
	op                                     string
	val, fact                              float64
	// hasVal and hasRef report whether the constraint gives a value or a
	// reference. A constraint with neither gives 0, and any other
	// constraint of the same type wins over it.
	hasVal, hasRef bool
	// owner is the layout node whose list holds the constraint.
	owner *node
	// order is the place of the constraint in the layout definition.
	order int
}

// rule is dgm:rule of a layout node: how far the layout can change the
// value of a constraint, such as the smallest size of the text.
type rule struct {
	typ, forRel, forName, ptType string
	val, fact, max               float64
	owner                        *node
}

// parseConstraint reads dgm:constr of the layout node n.
func parseConstraint(e roxmltree.Node, n *node) constraint {
	c := constraint{
		typ:        attr(e, "type"),
		forRel:     attrOr(e, "for", "self"),
		forName:    attr(e, "forName"),
		ptType:     attrOr(e, "ptType", "all"),
		refType:    attrOr(e, "refType", "none"),
		refFor:     attrOr(e, "refFor", "self"),
		refForName: attr(e, "refForName"),
		refPtType:  attrOr(e, "refPtType", "all"),
		op:         attrOr(e, "op", "none"),
		val:        parseFloat(attr(e, "val"), 0),
		fact:       parseFloat(attr(e, "fact"), 1),
		owner:      n,
	}
	c.hasVal = attr(e, "val") != ""
	c.hasRef = c.refType != "none"
	if math.IsNaN(c.val) {
		c.val, c.hasVal = 0, false
	}
	if math.IsNaN(c.fact) {
		c.fact = 1
	}
	return c
}

// parseRule reads dgm:rule of the layout node n.
func parseRule(e roxmltree.Node, n *node) rule {
	return rule{
		typ:     attr(e, "type"),
		forRel:  attrOr(e, "for", "self"),
		forName: attr(e, "forName"),
		ptType:  attrOr(e, "ptType", "all"),
		val:     parseFloat(attr(e, "val"), math.NaN()),
		fact:    parseFloat(attr(e, "fact"), math.NaN()),
		max:     parseFloat(attr(e, "max"), math.NaN()),
		owner:   n,
	}
}

// key names a value of a layout node, such as its width.
type key struct {
	n   *node
	typ string
}

// def is the constraint that gives a value to a layout node.
type def struct {
	c      *constraint
	target *node
	// rank orders the constraints of a value. The highest one wins.
	rank int
}

// solver gives the values of the constraints of a tree of layout nodes.
// It computes a value when the layout asks for it, so the order of the
// constraints in the layout definition does not matter.
type solver struct {
	defs  map[key]def
	ineqs map[key][]def
	rules map[key]rule
	// groups are the layout nodes whose value of a type must be equal,
	// from a constraint with the operator equ.
	groups []group
	// equal maps a value of a node onto the nodes whose value of the same
	// type must be equal to it, for a node that no constraint gives the
	// value.
	equal map[key][]*node
	over  map[key]float64
	cache map[key]float64
	busy  map[key]bool
	steps int
	// loops counts the values that a loop of references left out. A value
	// that a loop changed is not kept in the cache.
	loops int
}

// group is a set of layout nodes whose value typ must be equal.
type group struct {
	typ   string
	nodes []*node
}

// maxSteps is the number of values that a solver computes before it gives
// up on the rest, so that a layout definition cannot make it hang.
const maxSteps = 1 << 20

// newSolver reads the constraints and the rules of the tree root.
func newSolver(root *node) *solver {
	s := &solver{
		defs:  map[key]def{},
		ineqs: map[key][]def{},
		rules: map[key]rule{},
		equal: map[key][]*node{},
		over:  map[key]float64{},
		cache: map[key]float64{},
		busy:  map[key]bool{},
	}
	order := 0
	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		if depth > maxDepth {
			return
		}
		for i := range n.constrs {
			c := &n.constrs[i]
			order++
			c.order = order
			targets := targetsOf(n, c.forRel, c.forName, c.ptType)
			if c.op == "equ" && len(targets) > 1 {
				if c.typ == "primFontSz" || c.typ == "secFontSz" {
					s.groups = append(s.groups, group{typ: c.typ, nodes: targets})
				} else if !c.hasRef && !c.hasVal {
					for _, t := range targets {
						s.equal[key{t, c.typ}] = targets
					}
				}
			}
			for _, t := range targets {
				k := key{t, c.typ}
				d := def{c: c, target: t, rank: rank(c, t)}
				if (c.op == "lte" || c.op == "gte") && (c.hasRef || c.hasVal) {
					s.ineqs[k] = append(s.ineqs[k], d)
					continue
				}
				if c.op == "equ" && !c.hasRef && !c.hasVal {
					// the constraint only makes the values of its
					// targets equal
					continue
				}
				if old, ok := s.defs[k]; !ok || d.rank >= old.rank {
					s.defs[k] = d
				}
			}
		}
		for _, r := range n.rules {
			for _, t := range targetsOf(n, r.forRel, r.forName, r.ptType) {
				s.rules[key{t, r.typ}] = r
			}
		}
		for _, c := range n.children {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	s.groups = append(s.groups, nameGroups(root)...)
	return s
}

// rank returns the rank of the constraint c for the layout node t. A
// constraint that gives a value or a reference wins over one that gives
// neither, and the constraint of the nearest layout node wins.
func rank(c *constraint, t *node) int {
	r := 0
	if c.hasVal || c.hasRef {
		r = 1 << 20
	}
	dist := 0
	for p := t; p != nil && p != c.owner && dist < 1<<10; p = p.parent {
		dist++
	}
	return r - dist<<8
}

// targetsOf returns the layout nodes that the attributes for, forName and
// ptType of a constraint or a rule of n select.
func targetsOf(n *node, rel, name, ptType string) []*node {
	var out []*node
	match := func(c *node) bool {
		return (name == "" || c.name == name) && matchType(c.pt, ptType)
	}
	switch rel {
	case "self", "":
		if match(n) {
			out = append(out, n)
		}
	case "ch":
		for _, c := range n.children {
			if match(c) {
				out = append(out, c)
			}
		}
	case "des":
		var walk func(p *node, depth int)
		walk = func(p *node, depth int) {
			if depth > maxDepth {
				return
			}
			for _, c := range p.children {
				if match(c) {
					out = append(out, c)
				}
				walk(c, depth+1)
			}
		}
		walk(n, 0)
	}
	return out
}

// set fixes the value typ of n, as an algorithm places the node.
func (s *solver) set(n *node, typ string, v float64) {
	k := key{n, typ}
	if old, ok := s.over[k]; ok && old == v {
		return
	}
	s.over[k] = v
	clear(s.cache)
}

// value returns the value typ of n, and false when nothing gives it.
func (s *solver) value(n *node, typ string) (float64, bool) {
	k := key{n, typ}
	if v, ok := s.over[k]; ok {
		return v, true
	}
	if v, ok := s.cache[k]; ok {
		return v, !math.IsNaN(v)
	}
	if s.busy[k] || s.steps > maxSteps {
		s.loops++
		return 0, false
	}
	s.steps++
	s.busy[k] = true
	loops := s.loops
	v, ok := math.NaN(), false
	if d, has := s.defs[k]; has {
		v, ok = s.eval(d)
	}
	// a size of INF takes the size of the content, such as the height of
	// parentLin of the layout list1, which is the height of its text
	if c, has := s.content(n, typ); has && (!ok || c > v || math.IsInf(v, 1)) {
		v, ok = c, true
	}
	if !ok {
		v, ok = s.derive(n, typ)
	}
	if !ok {
		// the value of a node that must be equal to it
		for _, o := range s.equal[k] {
			if _, has := s.defs[key{o, typ}]; o != n && has {
				if v, ok = s.value(o, typ); ok {
					break
				}
			}
		}
	}
	ineqs := s.ineqs[k]
	if ok && pinned(ineqs) {
		// a bound below and a bound above of the same reference leave
		// the value of the equality, as PowerPoint gives the negative
		// space of the layout list1 half the height of its text
		ineqs = nil
	}
	for _, d := range ineqs {
		r, has := s.eval(d)
		if !has {
			continue
		}
		switch {
		case !ok:
			v, ok = r, true
		case d.c.op == "lte":
			v = min(v, r)
		case d.c.op == "gte":
			v = max(v, r)
		}
	}
	delete(s.busy, k)
	if !ok || math.IsNaN(v) {
		v, ok = math.NaN(), false
	}
	if s.loops == loops {
		s.cache[k] = v
	}
	return v, ok
}

// pinned reports whether the inequalities of a value are an lte and a gte
// of the same reference and factor.
func pinned(ineqs []def) bool {
	if len(ineqs) != 2 {
		return false
	}
	a, b := ineqs[0].c, ineqs[1].c
	return a.op != b.op && a.refType == b.refType && a.refFor == b.refFor &&
		a.refForName == b.refForName && a.refPtType == b.refPtType && a.fact == b.fact && a.val == b.val
}

// content returns the width or the height, as typ says, that the children
// of n take, when n grows to hold them: a node whose rule lets the value
// grow without end, and the size across the line of the algorithm lin.
func (s *solver) content(n *node, typ string) (float64, bool) {
	if (typ != "w" && typ != "h") || len(n.children) == 0 {
		return 0, false
	}
	grow := false
	if r, ok := s.rules[key{n, typ}]; ok && math.IsInf(r.val, 1) {
		grow = true
	}
	along := false
	if n.alg == "lin" || n.alg == "hierChild" {
		dir := n.param("linDir", "fromL")
		horz := dir == "fromL" || dir == "fromR"
		along = horz == (typ == "w")
	} else if !grow {
		return 0, false
	}
	if along && !grow {
		// a node of lin in the line of another lin takes the size of its
		// children along its line, when no constraint gives it: the
		// branch of the layout hierarchy4 is as tall as its text and the
		// branches under it, with their custom sizes, and the line of
		// the branches shrinks them all by the same scale (the diagrams
		// of poi/pptx/custom-geometry.pptx). In a composite, such a node
		// takes the box that the composite gives it.
		if _, has := s.defs[key{n, typ}]; has || n.parent == nil || n.parent.alg != "lin" {
			return 0, false
		}
	}
	total, ok := 0.0, false
	for _, c := range n.children {
		if isEmpty(c) {
			continue
		}
		v, has := s.value(c, typ)
		if !has || math.IsInf(v, 0) {
			continue
		}
		ok = true
		if along {
			if typ == "w" {
				v *= c.cust.scaleX
			} else {
				v *= c.cust.scaleY
			}
			// a line across the line of n takes the part that its
			// children of custom sizes fill, as lin places it: the
			// columns of the layout hierarchy4 are as wide as their texts
			// that the user made narrower
			if n.alg == "lin" {
				v *= s.fill(c, typ == "w")
			}
			total += v
		} else {
			total = max(total, v)
		}
	}
	return total, ok
}

// eval returns the value that the constraint d gives.
func (s *solver) eval(d def) (float64, bool) {
	c := d.c
	if !c.hasRef {
		return c.val, true
	}
	var r float64
	if ref := refOf(c, d.target); ref != nil {
		v, ok := s.value(ref, c.refType)
		if !ok {
			return 0, false
		}
		r = v
	} else {
		v, ok := s.missing(c, 0)
		if !ok {
			return 0, false
		}
		r = v
	}
	v := r * c.fact
	if fontSize(c.refType) && !fontSize(c.typ) && !margin(c.typ) {
		// a size from a font size takes the points of the font size as
		// millimeters: the parent text of the layout list1 of 30 points
		// is 0.82 * 30 millimeters high in the drawing of PowerPoint
		// (libreoffice/pptx/smartart-preserve.pptx). A margin of the
		// text stays in points: the margin 0.3 of the layout default is
		// 19.5 points for a text of 65 points (poi/pptx/smartart.pptx).
		v *= pointsPerMM
	}
	if math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// missing returns the value that c refers to when the tree has no node
// of the name refForName: the value that a constraint of the owner of c
// gives a node of that name. PowerPoint keeps the spaces of the layout
// hierarchy4 between the children of a single root, sibSpaceTwo, at half
// of the space sibSpaceOne between the roots, which the diagram lacks
// (the diagrams of poi/pptx/custom-geometry.pptx). depth counts the
// missing nodes of a chain of references.
func (s *solver) missing(c *constraint, depth int) (float64, bool) {
	if c.refForName == "" || c.owner == nil || depth > 8 || s.steps > maxSteps {
		return 0, false
	}
	s.steps++
	for i := range c.owner.constrs {
		o := &c.owner.constrs[i]
		if o == c || o.forName != c.refForName || o.typ != c.refType ||
			(o.op != "none" && o.op != "equ") || (!o.hasVal && !o.hasRef) {
			continue
		}
		if !o.hasRef {
			return o.val, true
		}
		if o.refFor == o.forRel && o.refForName == o.forName && o.refPtType == o.ptType {
			// a value of the missing node from another of its values
			continue
		}
		var r float64
		if ref := refOf(o, nil); ref != nil {
			v, ok := s.value(ref, o.refType)
			if !ok {
				return 0, false
			}
			r = v
		} else {
			v, ok := s.missing(o, depth+1)
			if !ok {
				return 0, false
			}
			r = v
		}
		v := r * o.fact
		if math.IsNaN(v) {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

// pointsPerMM is the number of points in a millimeter.
const pointsPerMM = 72 / 25.4

// margin reports whether the type of a constraint is a margin of the text.
func margin(typ string) bool {
	return typ == "lMarg" || typ == "rMarg" || typ == "tMarg" || typ == "bMarg"
}

// fontSize reports whether the type of a constraint is a font size.
func fontSize(typ string) bool {
	return typ == "primFontSz" || typ == "secFontSz"
}

// refOf returns the layout node that the constraint c refers to, for its
// target t, or nil.
func refOf(c *constraint, t *node) *node {
	if c.refFor == c.forRel && c.refForName == c.forName && c.refPtType == c.ptType {
		// the constraint refers to its own target, such as the height of
		// each node from its width
		return t
	}
	refs := targetsOf(c.owner, c.refFor, c.refForName, c.refPtType)
	if len(refs) == 0 {
		if c.refFor == "self" {
			return c.owner
		}
		return nil
	}
	return refs[0]
}

// valueOr returns the value typ of n, or def.
func (s *solver) valueOr(n *node, typ string, def float64) float64 {
	if v, ok := s.value(n, typ); ok && !math.IsInf(v, 0) {
		return v
	}
	return def
}

// rule returns the rule typ of n.
func (s *solver) rule(n *node, typ string) (rule, bool) {
	r, ok := s.rules[key{n, typ}]
	return r, ok
}

// axes names the values of each axis of a box: the start, the middle, the
// end and the size.
var axes = [2][4]string{{"l", "ctrX", "r", "w"}, {"t", "ctrY", "b", "h"}}

// derive returns a value of the box of n that no constraint gives, from
// the other values of its axis, such as the width from the left and the
// right.
func (s *solver) derive(n *node, typ string) (float64, bool) {
	for _, ax := range axes {
		i := -1
		for j, t := range ax {
			if t == typ {
				i = j
			}
		}
		if i < 0 {
			continue
		}
		has := func(j int) bool {
			_, ok := s.defs[key{n, ax[j]}]
			_, over := s.over[key{n, ax[j]}]
			return ok || over
		}
		get := func(j int) float64 {
			v, _ := s.value(n, ax[j])
			return v
		}
		lo, mid, hi, size := 0, 1, 2, 3
		switch i {
		case size:
			switch {
			case has(lo) && has(hi):
				return get(hi) - get(lo), true
			case has(lo) && has(mid):
				return 2 * (get(mid) - get(lo)), true
			case has(hi) && has(mid):
				return 2 * (get(hi) - get(mid)), true
			}
		case lo:
			switch {
			case has(hi) && has(size):
				return get(hi) - get(size), true
			case has(mid) && has(size):
				return get(mid) - get(size)/2, true
			}
		case hi:
			switch {
			case has(lo) && has(size):
				return get(lo) + get(size), true
			case has(mid) && has(size):
				return get(mid) + get(size)/2, true
			}
		case mid:
			switch {
			case has(lo) && has(size):
				return get(lo) + get(size)/2, true
			case has(hi) && has(size):
				return get(hi) - get(size)/2, true
			case has(lo) && has(hi):
				return (get(lo) + get(hi)) / 2, true
			}
		}
	}
	return 0, false
}
