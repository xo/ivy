package smartart

import (
	"math"
	"slices"
)

// layout places the layout nodes of a tree with their algorithms.
type layout struct {
	s *solver
	// steps counts the nodes that the layout placed, so that a layout
	// definition cannot make it hang.
	steps int
}

// place gives n the box x, y, w and h in the space of the diagram. The
// box sets the scale of the values of the children of n: the size of the
// box over the size that the constraints of n give.
func (l *layout) place(n *node, x, y, w, h float64) {
	w, h = finite(w), finite(h)
	n.x, n.y, n.w, n.h = finite(x), finite(y), max(w, 0), max(h, 0)
	n.placed = true
	n.fx, n.fy = 1, 1
	if n.parent != nil {
		n.fx, n.fy = n.parent.fx, n.parent.fy
	}
	if v, ok := l.s.value(n, "w"); ok && v > 0 && !math.IsInf(v, 0) {
		n.fx = n.w / v
	}
	if v, ok := l.s.value(n, "h"); ok && v > 0 && !math.IsInf(v, 0) {
		n.fy = n.h / v
	}
}

// scaled returns the value typ of c, scaled by fx along x and by fy along
// y.
func (l *layout) scaled(c *node, typ string, fx, fy float64) (float64, bool) {
	v, ok := l.s.value(c, typ)
	if !ok || math.IsInf(v, 0) {
		return v, ok
	}
	return v * axisScale(typ, fx, fy), true
}

// scaledCross returns the value typ of c, a child of a composite, as
// scaled does, but a value that refers to a value of the other axis takes
// the scale of that axis. The left of the picture of the layout vList4 is
// a tenth of the height of its box, so a box that lin shrinks along y
// moves the picture with fy (libreoffice/pptx/tdf93830.pptx). A child of
// lin keeps the scale of its axis: the space under a parent of the layout
// hierarchy4 is a part of the width of the diagram, and it shrinks with
// the height (libreoffice/pptx/smartart-children.pptx).
func (l *layout) scaledCross(c *node, typ string, fx, fy float64) (float64, bool) {
	v, ok := l.s.value(c, typ)
	if !ok || math.IsInf(v, 0) {
		return v, ok
	}
	if sv, ok := l.crossScaled(c, typ, v, fx, fy, 0); ok {
		return sv, true
	}
	return v * axisScale(typ, fx, fy), true
}

// axisScale returns the scale of a value of the type typ: fx along x, fy
// along y, and the smaller of them for any other value.
func axisScale(typ string, fx, fy float64) float64 {
	switch axisOf(typ) {
	case 'x':
		return fx
	case 'y':
		return fy
	}
	return min(fx, fy)
}

// axisOf returns the axis of the type typ of a value: x, y, or 0 for a
// value of neither axis, such as a font size.
func axisOf(typ string) byte {
	switch typ {
	case "w", "l", "r", "ctrX", "lOff", "rOff", "ctrXOff", "wOff":
		return 'x'
	case "h", "t", "b", "ctrY", "tOff", "bOff", "ctrYOff", "hOff":
		return 'y'
	}
	return 0
}

// crossScaled returns the value v, the value typ of c, scaled through the
// references of its constraint, when a reference crosses to the other
// axis. It returns false when the scale of the axis of typ is right.
func (l *layout) crossScaled(c *node, typ string, v, fx, fy float64, depth int) (float64, bool) {
	if depth > 8 || fx == fy || axisOf(typ) == 0 {
		return 0, false
	}
	if _, over := l.s.over[key{c, typ}]; over {
		return 0, false
	}
	d, ok := l.s.defs[key{c, typ}]
	if !ok {
		return l.crossDerived(c, typ, fx, fy, depth)
	}
	if !d.c.hasRef || axisOf(d.c.refType) == 0 {
		return 0, false
	}
	ref := refOf(d.c, d.target)
	if ref == nil {
		return 0, false
	}
	e, ok := l.s.eval(d)
	if !ok || math.Abs(e-v) > 1e-9*max(1, math.Abs(v)) {
		// an inequality or the content changed the value
		return 0, false
	}
	rv, ok := l.s.value(ref, d.c.refType)
	if !ok || math.IsInf(rv, 0) {
		return 0, false
	}
	if sv, ok := l.crossScaled(ref, d.c.refType, rv, fx, fy, depth+1); ok {
		return sv * d.c.fact, true
	}
	if axisOf(d.c.refType) == axisOf(typ) {
		return 0, false
	}
	return rv * axisScale(d.c.refType, fx, fy) * d.c.fact, true
}

// crossDerived returns the value typ of c that no constraint gives, from
// the scaled values of its axis, as solver.derive gives it, when one of
// them crosses to the other axis.
func (l *layout) crossDerived(c *node, typ string, fx, fy float64, depth int) (float64, bool) {
	ax := axes[0]
	if axisOf(typ) == 'y' {
		ax = axes[1]
	}
	i := slices.Index(ax[:], typ)
	if i < 0 {
		return 0, false
	}
	has := func(j int) bool {
		_, ok := l.s.defs[key{c, ax[j]}]
		_, over := l.s.over[key{c, ax[j]}]
		return ok || over
	}
	crossed := false
	get := func(j int) float64 {
		v, _ := l.s.value(c, ax[j])
		if sv, ok := l.crossScaled(c, ax[j], v, fx, fy, depth+1); ok {
			crossed = true
			return sv
		}
		return v * axisScale(ax[j], fx, fy)
	}
	lo, mid, hi, size := 0, 1, 2, 3
	var out float64
	switch {
	case i == size && has(lo) && has(hi):
		out = get(hi) - get(lo)
	case i == lo && has(hi) && has(size):
		out = get(hi) - get(size)
	case i == hi && has(lo) && has(size):
		out = get(lo) + get(size)
	case i == mid && has(lo) && has(size):
		out = get(lo) + get(size)/2
	case i == mid && has(hi) && has(size):
		out = get(hi) - get(size)/2
	default:
		return 0, false
	}
	return out, crossed
}

// val returns the value typ of c, a child of n, in the box of n.
func (l *layout) val(n, c *node, typ string) (float64, bool) {
	return l.scaled(c, typ, n.fx, n.fy)
}

// valOr returns the value typ of c, a child of n, in the box of n, or def.
func (l *layout) valOr(n, c *node, typ string, def float64) float64 {
	if v, ok := l.val(n, c, typ); ok && !math.IsInf(v, 0) {
		return v
	}
	return def
}

// along returns the value typ of n along its line, horizontal or not, in
// its box, or def.
func (l *layout) along(n *node, typ string, horz bool, def float64) float64 {
	v, ok := l.s.value(n, typ)
	if !ok || math.IsInf(v, 0) {
		return def
	}
	if horz {
		return v * n.fx
	}
	return v * n.fy
}

// finite returns v, or 0 for a value that is not finite.
func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// run lays out the children of n, which has its box, and then their
// children.
func (l *layout) run(n *node, depth int) {
	if depth > maxDepth || l.steps > 1<<16 {
		return
	}
	l.steps++
	if len(n.children) > 0 {
		switch n.alg {
		case "lin":
			l.lin(n)
		case "snake":
			l.snake(n)
		case "pyra":
			l.pyra(n)
		case "cycle":
			l.cycle(n)
		case "hierRoot":
			l.hierRoot(n)
		case "hierChild":
			l.hierChild(n)
		default:
			l.composite(n)
		}
		l.connectors(n)
	}
	for _, c := range n.children {
		if !c.placed {
			l.place(c, n.x, n.y, n.w, n.h)
		}
		l.run(c, depth+1)
	}
}

// isTrans reports whether n stands for a transition, such as the space or
// the arrow between two nodes.
func isTrans(n *node) bool {
	return n.pt.typ == "sibTrans" || n.pt.typ == "parTrans"
}

// isConn reports whether the algorithm conn places n.
func isConn(n *node) bool {
	return n.alg == "conn"
}

// span returns the place and the size of the child c along one axis of
// the box of its parent, of the size full, from the values lo, ctr, hi and
// size of the axis, such as l, ctrX, r and w.
func (l *layout) span(c *node, lo, ctr, hi, size string, full, fx, fy float64) (float64, float64) {
	w, okW := l.scaledCross(c, size, fx, fy)
	a, okL := l.scaledCross(c, lo, fx, fy)
	b, okR := l.scaledCross(c, hi, fx, fy)
	m, okC := l.scaledCross(c, ctr, fx, fy)
	if okW && math.IsInf(w, 0) {
		okW = false
	}
	if !okW {
		switch {
		case okL && okR:
			w = b - a
		case okL && okC:
			w = 2 * (m - a)
		case okR && okC:
			w = 2 * (b - m)
		default:
			w = full
		}
	}
	var pos float64
	switch {
	case okL:
		pos = a
	case okC:
		pos = m - w/2
	case okR:
		pos = b - w
	}
	return pos, w
}

// composite places each child of n where its constraints put it, in the
// box of n. A set of children that is larger than the box shrinks to fit.
func (l *layout) composite(n *node) {
	bw, bh := n.w, n.h
	fx, fy := n.fx, n.fy
	ox, oy := 0.0, 0.0
	// gx and gy are the room that the growth of n gives its children
	// around the box without the growth
	gx, gy := 0.0, 0.0
	if n.growX > 0 && n.growX != 1 {
		bw /= n.growX
		fx /= n.growX
		gx = math.Abs(n.w-bw) / 2
		ox = (n.w - bw) / 2
	}
	if n.growY > 0 && n.growY != 1 {
		bh /= n.growY
		fy /= n.growY
		gy = math.Abs(n.h-bh) / 2
		oy = (n.h - bh) / 2
	}
	if ar := parseFloat(n.param("ar", "0"), 0); ar > 0 && bw > 0 && bh > 0 {
		// the children take the box of the ratio ar in the box of n
		w2 := min(bw, bh*ar)
		h2 := w2 / ar
		ox, oy = ox+(bw-w2)/2, oy+(bh-h2)/2
		fx, fy = fx*w2/bw, fy*h2/bh
		bw, bh = w2, h2
	}
	type box struct {
		c          *node
		x, y, w, h float64
	}
	for _, c := range n.children {
		if !isConn(c) {
			l.bound(n, c, bw, bh, fx, fy)
		}
	}
	var boxes []box
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range n.children {
		if isConn(c) {
			continue
		}
		x, w := l.span(c, "l", "ctrX", "r", "w", bw, fx, fy)
		y, h := l.span(c, "t", "ctrY", "b", "h", bh, fx, fy)
		x += fx * (l.s.valueOr(c, "lOff", 0) + l.s.valueOr(c, "ctrXOff", 0))
		y += fy * (l.s.valueOr(c, "tOff", 0) + l.s.valueOr(c, "ctrYOff", 0))
		w += fx * l.s.valueOr(c, "wOff", 0)
		h += fy * l.s.valueOr(c, "hOff", 0)
		x, y, w, h = customBox(c.cust, x, y, w, h)
		boxes = append(boxes, box{c, x, y, w, h})
		minX, minY = min(minX, x), min(minY, y)
		maxX, maxY = max(maxX, x+w), max(maxY, y+h)
	}
	s, dx, dy := 1.0, 0.0, 0.0
	if len(boxes) > 0 && maxX > minX && maxY > minY {
		tol := 1e-3 * max(bw, bh, 1)
		if minX < -gx-tol || minY < -gy-tol || maxX > bw+gx+tol || maxY > bh+gy+tol {
			// the children do not fit: they shrink, and their box takes
			// the middle of the box of n
			s = min((bw+2*gx)/(maxX-minX), (bh+2*gy)/(maxY-minY))
			dx = (bw-(maxX-minX)*s)/2 - minX*s
			dy = (bh-(maxY-minY)*s)/2 - minY*s
		} else if n.growX > 0 || n.growY > 0 {
			// the children of a composite in a line of lin that grew, and
			// that do not fill its box, take the place of horzAlign and
			// vertAlign as a group, the middle by default, as PowerPoint
			// centers the picture and the text of each row of the layout
			// vList3 (poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx).
			// The pyramid of the layout pyramid2 stays at the left
			// (poi/pptx/stress022.pptx).
			if a := n.param("horzAlign", "ctr"); a != "none" {
				dx = (bw-(maxX-minX))*align(a) - minX
			}
			if a := n.param("vertAlign", "mid"); a != "none" {
				dy = (bh-(maxY-minY))*align(a) - minY
			}
		}
	}
	for _, b := range boxes {
		l.place(b.c, n.x+ox+dx+b.x*s, n.y+oy+dy+b.y*s, b.w*s, b.h*s)
	}
}

// bound fixes the width and the height of c, a child of the composite n,
// in the box of n, of the size bw by bh, when an inequality lte of c
// against n holds them: the inequality holds in the box of n, and a size
// that a constraint makes equal to the other size of c takes the other
// one with it. PowerPoint draws the picture of each row of the layout
// vList3 as tall and as wide as the row, where the constraints give it a
// third of the width of the diagram
// (poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx).
func (l *layout) bound(n, c *node, bw, bh, fx, fy float64) {
	for _, typ := range [...]string{"w", "h"} {
		v, ok := l.scaledCross(c, typ, fx, fy)
		if !ok || math.IsInf(v, 0) {
			continue
		}
		limit := math.Inf(1)
		for _, d := range l.s.ineqs[key{c, typ}] {
			if d.c.op != "lte" || refOf(d.c, c) != n {
				continue
			}
			switch d.c.refType {
			case "w":
				limit = min(limit, d.c.fact*bw)
			case "h":
				limit = min(limit, d.c.fact*bh)
			}
		}
		if !(v > limit) || !(limit > 0) {
			continue
		}
		scale, other, oscale := fx, "h", fy
		if typ == "h" {
			scale, other, oscale = fy, "w", fx
		}
		l.s.set(c, typ, limit/scale)
		if d, ok := l.s.defs[key{c, typ}]; ok && d.c.op == "equ" && d.c.refType == other &&
			refOf(d.c, c) == c && d.c.fact > 0 {
			l.s.set(c, other, limit/d.c.fact/oscale)
		}
	}
}

// customBox returns the box x, y, w, h of a child of a composite, scaled
// about its middle by the custom scale cust. PowerPoint draws a text box
// of the layout vList5 whose user made it 0.57 times as wide so
// (poi/pptx/60810.pptx).
func customBox(cust custom, x, y, w, h float64) (float64, float64, float64, float64) {
	if cust.scaleX == 1 && cust.scaleY == 1 {
		return x, y, w, h
	}
	cx, cy := x+w/2, y+h/2
	w, h = w*cust.scaleX, h*cust.scaleY
	return cx - w/2, cy - h/2, w, h
}

// align returns the fraction of the free space before a set of nodes, for
// the alignment a, such as l, ctr or r.
func align(a string) float64 {
	switch a {
	case "l", "t":
		return 0
	case "r", "b":
		return 1
	}
	return 0.5
}

// lin places the children of n in a line. The children that do not fit
// shrink along the line, and a size that the layout gives from that size,
// such as a height from a width, shrinks with it.
func (l *layout) lin(n *node) {
	dir := n.param("linDir", "fromL")
	horz := dir == "fromL" || dir == "fromR"
	prim, cross := "w", "h"
	avail, availCross := n.w, n.h
	if !horz {
		prim, cross = "h", "w"
		avail, availCross = n.h, n.w
	}
	var kids []*node
	for _, c := range n.children {
		// a connector takes its space in the line, and connectors
		// places it between its nodes
		if isEmpty(c) {
			// a node that holds nothing takes no space
			l.place(c, n.x, n.y, 0, 0)
			continue
		}
		kids = append(kids, c)
	}
	if len(kids) == 0 {
		return
	}
	sizes := func() ([]float64, float64, float64, float64) {
		ps := make([]float64, len(kids))
		known, unknown := 0.0, 0
		for i, c := range kids {
			// a negative size is a negative space: the next node goes
			// back over the node before it, as the child text of the
			// layout list1 goes under the middle of its parent text
			v, ok := l.val(n, c, prim)
			if !ok || math.IsInf(v, 0) {
				ps[i] = math.NaN()
				unknown++
				continue
			}
			if horz {
				v *= c.cust.scaleX
			} else {
				v *= c.cust.scaleY
			}
			if f := l.s.fill(c, horz); f < 1 {
				v *= f
				c.fill = f
			}
			ps[i] = v
			known += v
		}
		beg := max(l.along(n, "begPad", horz, 0), 0)
		end := max(l.along(n, "endPad", horz, 0), 0)
		if unknown > 0 {
			share := (avail - known - beg - end) / float64(unknown)
			if share <= 0 {
				share = avail / float64(len(kids))
			}
			for i := range ps {
				if math.IsNaN(ps[i]) {
					ps[i] = share
					known += share
				}
			}
		}
		return ps, known, beg, end
	}
	ps, total, beg, end := sizes()
	scale := 1.0
	if t := total + beg + end; t > avail*(1+1e-9) && t > 0 {
		// the line shrinks to fit the box
		scale = avail / t
		for i := range ps {
			ps[i] *= scale
		}
		total, beg, end = total*scale, beg*scale, end*scale
	}
	total = l.grow(kids, ps, total, avail-beg-end, horz)
	qs := make([]float64, len(kids))
	for i, c := range kids {
		q, ok := l.val(n, c, cross)
		if ok && l.derived(c, cross, prim) {
			// a size that the layout gives from the size along the line
			// shrinks with it
			q *= scale
		}
		given := ok && !math.IsInf(q, 0) && q >= 0 && q <= availCross
		if !given {
			q = availCross
		}
		if d, ok := l.s.defs[key{c, cross}]; ok && d.c.refType == "primFontSz" {
			given = false
		}
		if horz {
			q *= c.cust.scaleY
		} else {
			q *= c.cust.scaleX
		}
		if n.fill > 0 {
			q /= n.fill
		}
		// a shape whose constraint gives its size across the line, and
		// that the user made larger, can be wider than the line:
		// PowerPoint draws the texts of the layout pyramid2 2.4 times as
		// wide as their list, and the child texts of the layout process4
		// 1.33 times as tall as their row (pages 3 and 28 of
		// poi/pptx/stress022.pptx). The parent texts of the layout list1,
		// whose height comes from the size of their text, stay in their
		// row (page 14).
		limit := availCross
		if given {
			limit *= max(1, crossScale(c, horz))
		}
		qs[i] = min(q, limit)
	}
	// a line that does not fill the box starts where linDir starts it,
	// unless horzAlign or vertAlign aligns it
	var free float64
	if horz {
		free = (avail - total - beg - end) * align(n.param("horzAlign", "l"))
	} else {
		free = (avail - total - beg - end) * align(n.param("vertAlign", "t"))
	}
	crossAlign := align(n.param("nodeVertAlign", "mid"))
	if !horz {
		crossAlign = align(n.param("nodeHorzAlign", "ctr"))
	}
	at := max(free, 0) + beg
	for i, c := range kids {
		off := (availCross - qs[i]) * crossAlign
		var x, y, w, h float64
		switch dir {
		case "fromL":
			x, y, w, h = n.x+at, n.y+off, ps[i], qs[i]
		case "fromR":
			x, y, w, h = n.x+n.w-at-ps[i], n.y+off, ps[i], qs[i]
		case "fromT":
			x, y, w, h = n.x+off, n.y+at, qs[i], ps[i]
		default:
			x, y, w, h = n.x+off, n.y+n.h-at-ps[i], qs[i], ps[i]
		}
		x, y = l.move(n, kids, ps, qs, i, horz, x, y, w, h)
		l.place(c, x, y, w, h)
		at += ps[i]
	}
}

// crossScale returns the custom scale of c across a line, horizontal or
// not.
func crossScale(c *node, horz bool) float64 {
	if horz {
		return c.cust.scaleY
	}
	return c.cust.scaleX
}

// move returns the place x, y of the child i of kids, the nodes of the
// line of n with the sizes ps along it and qs across it, moved as its
// user moved it. PowerPoint moves a shape by custLinFactX and custLinFactY
// times its own size before its custom scale, and by custLinFactNeighborX
// and custLinFactNeighborY times the size of the next node of the line,
// or of the node before the last one, before its custom scale. It keeps
// the box w by h of a moved shape in the frame of the diagram. The test
// files that PowerPoint drew on the Windows VM in round 29 of the review
// show this: the moves of the texts of the layout pyramid2 of page 3 of
// poi/pptx/stress022.pptx add up, and the move of a text of the layout
// process4 of page 28 out of the frame stops at its edge.
func (l *layout) move(n *node, kids []*node, ps, qs []float64, i int, horz bool, x, y, w, h float64) (float64, float64) {
	c := kids[i]
	cu := c.cust
	if cu.linX == 0 && cu.linY == 0 && cu.nearX == 0 && cu.nearY == 0 {
		return x, y
	}
	j := i + 1
	if j >= len(kids) {
		j = i - 1
	}
	// own and near give the sizes of c and of its neighbor along x and y,
	// before their custom scales
	size := func(k int) (float64, float64) {
		cs := kids[k].cust
		along, across := ps[k], qs[k]
		if horz {
			return along / cs.scaleX, across / cs.scaleY
		}
		return across / cs.scaleX, along / cs.scaleY
	}
	ownW, ownH := size(i)
	nearW, nearH := 0.0, 0.0
	if j >= 0 {
		nearW, nearH = size(j)
	}
	nx := x + cu.linX*ownW + cu.nearX*nearW
	ny := y + cu.linY*ownH + cu.nearY*nearH
	root := n
	for root.parent != nil {
		root = root.parent
	}
	if nx != x {
		nx = max(min(nx, root.x+root.w-w), root.x)
	}
	if ny != y {
		ny = max(min(ny, root.y+root.h-h), root.y)
	}
	return finite(nx), finite(ny)
}

// grow makes each composite of kids, the nodes of a line of the sizes ps
// along it, larger along the line by the largest custom scale of its
// children along the line, and returns the new size of the line. The
// composites share the room that the other nodes leave, as PowerPoint
// makes the rows of the layout vList3 as tall as their texts that the
// user made 1.26 to 2.04 times as tall, and keeps the spaces between them
// (poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx). When the
// custom scales only make children smaller, the composites take the sizes
// of their scaled children and still fill the line: PowerPoint gives the
// rows of the layout process4 of page 11 of poi/pptx/stress022.pptx,
// whose texts the user made 0.09 to 0.25 times as tall, 0.16 to 0.42 of
// the line, in the test files of round 29 of the review.
func (l *layout) grow(kids []*node, ps []float64, total, room float64, horz bool) float64 {
	gs := make([]float64, len(kids))
	pool, grown, fixed := 0.0, 0.0, 0.0
	larger, smaller := false, false
	for i, c := range kids {
		c.growX, c.growY = 0, 0
		if c.alg != "composite" {
			fixed += ps[i]
			continue
		}
		// g is the largest custom scale of the children, which is
		// below 1 only when each child is smaller
		g := 0.0
		for _, k := range c.children {
			if isConn(k) {
				continue
			}
			if horz {
				g = max(g, k.cust.scaleX)
			} else {
				g = max(g, k.cust.scaleY)
			}
		}
		if g == 0 {
			g = 1
		}
		gs[i] = g
		larger = larger || g > 1
		smaller = smaller || g < 1
		pool += ps[i]
		grown += ps[i] * g
	}
	if !larger && !smaller || !(grown > 0) {
		return total
	}
	f := 1.0
	if left := room - fixed; grown > left || !larger {
		f = max(left, pool) / grown
	}
	total = fixed
	for i, c := range kids {
		if gs[i] == 0 {
			continue
		}
		ps[i] *= gs[i] * f
		total += ps[i]
		if horz {
			c.growX = gs[i]
		} else {
			c.growY = gs[i]
		}
	}
	return total
}

// fill returns the part of the size of c along a line, horizontal or not,
// that the children of c fill, when c places them across that line with
// lin and their custom sizes make all of them smaller than c, or 1. Such a
// node takes the size of its children in its line. PowerPoint draws each
// row of the layout vList5 as tall as its parent text, which the user made
// 0.47 to 0.94 times as tall, and the rows then fill the diagram (the
// diagram of page 5 of poi/pptx/stress022.pptx).
func (s *solver) fill(c *node, horz bool) float64 {
	if c.alg != "lin" || len(c.children) == 0 {
		return 1
	}
	dir := c.param("linDir", "fromL")
	if (dir == "fromL" || dir == "fromR") == horz {
		return 1
	}
	size := "h"
	if horz {
		size = "w"
	}
	full, ok := s.value(c, size)
	if !ok || !(full > 0) || math.IsInf(full, 0) {
		return 1
	}
	f, custom := 0.0, false
	for _, k := range c.children {
		if isEmpty(k) || isConn(k) {
			continue
		}
		scale := k.cust.scaleY
		if horz {
			scale = k.cust.scaleX
		}
		custom = custom || scale != 1
		v, ok := s.value(k, size)
		if !ok || math.IsInf(v, 0) || v < 0 || v > full {
			v = full
		}
		f = max(f, min(v/full*scale, 1))
	}
	if !custom || !(f > 0) {
		return 1
	}
	return f
}

// snake places the children of n in rows or columns, with the number of
// them in a row that gives them the largest size.
func (l *layout) snake(n *node) {
	var items, spaces []*node
	for _, c := range n.children {
		switch {
		case isTrans(c):
			spaces = append(spaces, c)
		default:
			items = append(items, c)
		}
	}
	k := len(items)
	if k == 0 {
		return
	}
	row := n.param("flowDir", "row") == "row"
	w0 := l.valOr(n, items[0], "w", n.w)
	h0 := l.valOr(n, items[0], "h", n.h)
	if w0 <= 0 || h0 <= 0 {
		w0, h0 = n.w, n.h
	}
	gap := l.along(n, "sp", row, math.NaN())
	if math.IsNaN(gap) {
		gap = 0
		if len(spaces) > 0 {
			if row {
				gap = l.valOr(n, spaces[0], "w", 0)
			} else {
				gap = l.valOr(n, spaces[0], "h", 0)
			}
		}
	}
	gap = max(gap, 0)
	// the size along the flow, and the size across it
	fw, fh, fW, fH := w0, h0, n.w, n.h
	if !row {
		fw, fh, fW, fH = h0, w0, n.h, n.w
	}
	fit := func(c int) float64 {
		r := (k + c - 1) / c
		tw := float64(c)*fw + float64(c-1)*gap
		th := float64(r)*fh + float64(r-1)*gap
		return min(fW/tw, fH/th)
	}
	cols, best := 1, -1.0
	if n.param("bkpt", "endCnv") == "fixed" {
		cols = min(max(atoiOr(n.param("bkPtFixedVal", "2"), 2), 1), k)
		best = fit(cols)
	} else {
		for c := 1; c <= k; c++ {
			if s := fit(c); s > best*(1+1e-9) {
				cols, best = c, s
			}
		}
	}
	s := min(best, 1)
	if !(s > 0) {
		s = 1
	}
	fw, fh, gap = fw*s, fh*s, gap*s
	rows := (k + cols - 1) / cols
	blockW := float64(cols)*fw + float64(cols-1)*gap
	blockH := float64(rows)*fh + float64(rows-1)*gap
	gr := n.param("grDir", "tL")
	rev := n.param("contDir", "sameDir") == "revDir"
	ox, oy := (fW-blockW)/2, (fH-blockH)/2
	for i, c := range items {
		r, j := i/cols, i%cols
		inRow := min(cols, k-r*cols)
		if rev && r%2 == 1 {
			j = inRow - 1 - j
		}
		rowW := float64(inRow)*fw + float64(inRow-1)*gap
		// a short row takes the middle of the block
		u := ox + (blockW-rowW)/2 + float64(j)*(fw+gap)
		v := oy + float64(r)*(fh+gap)
		if gr == "tR" || gr == "bR" {
			u = fW - u - fw
		}
		if gr == "bL" || gr == "bR" {
			v = fH - v - fh
		}
		if row {
			l.place(c, n.x+u, n.y+v, fw, fh)
		} else {
			l.place(c, n.x+v, n.y+u, fh, fw)
		}
	}
	for i, c := range spaces {
		if i >= len(items) {
			l.place(c, n.x, n.y, 0, 0)
			continue
		}
		a := items[i]
		if row {
			l.place(c, a.x+a.w, a.y, gap, a.h)
		} else {
			l.place(c, a.x, a.y+a.h, a.w, gap)
		}
	}
}

// pyra stacks the children of n as the levels of a pyramid, the first at
// the top. A level that is a composite holds the trapezoid of the level,
// and the accent and its text at the side.
func (l *layout) pyra(n *node) {
	var levels []*node
	for _, c := range n.children {
		if !isTrans(c) && !isConn(c) {
			levels = append(levels, c)
		}
	}
	k := len(levels)
	if k == 0 {
		return
	}
	if n.param("linDir", "fromB") == "fromT" {
		for i, j := 0, k-1; i < j; i, j = i+1, j-1 {
			levels[i], levels[j] = levels[j], levels[i]
		}
	}
	ratio := min(max(l.s.valueOr(n, "pyraAcctRatio", 0), 0), 0.9)
	pw := n.w * (1 - ratio)
	lh := n.h / float64(k)
	before := n.param("pyraAcctPos", "aft") == "bef"
	px := 0.0
	if before {
		px = n.w - pw
	}
	lvlName := n.param("pyraLvlNode", "")
	bkgdName := n.param("pyraAcctBkgdNode", "")
	txName := n.param("pyraAcctTxNode", "")
	inset := pw / (2 * float64(k))
	for i, c := range levels {
		lw := pw * float64(i+1) / float64(k)
		lx := px + (pw-lw)/2
		y := float64(i) * lh
		adj := map[string]float64{"adj": inset / max(min(lw, lh), 1e-9) * 100000}
		if len(c.children) == 0 || c.alg != "composite" {
			c.adj = adj
			l.place(c, n.x+lx, n.y+y, lw, lh)
			continue
		}
		l.place(c, n.x, n.y+y, n.w, lh)
		// the values below are in the box of the composite
		c.fx, c.fy = 1, 1
		for _, g := range c.children {
			var x, w float64
			switch g.name {
			case lvlName:
				g.adj = adj
				x, w = lx, lw
			case bkgdName:
				if before {
					x, w = 0, px+pw/2
				} else {
					x, w = px+pw/2, n.w-px-pw/2
				}
			case txName:
				if before {
					x, w = 0, lx
				} else {
					x, w = lx+lw, n.w-lx-lw
				}
			default:
				continue
			}
			w = max(w, 0)
			l.s.set(g, "l", x)
			l.s.set(g, "t", 0)
			l.s.set(g, "w", w)
			l.s.set(g, "h", lh)
			l.s.set(g, "r", x+w)
			l.s.set(g, "b", lh)
			l.s.set(g, "ctrX", x+w/2)
			l.s.set(g, "ctrY", lh/2)
		}
	}
}

// cycle places the children of n around a circle, from the angle stAng,
// clockwise from the top, over the angle spanAng.
func (l *layout) cycle(n *node) {
	var items []*node
	for _, c := range n.children {
		if !isTrans(c) && !isConn(c) {
			items = append(items, c)
		}
	}
	k := len(items)
	if k == 0 {
		return
	}
	center := n.param("ctrShpMap", "none") == "fNode"
	var mid *node
	if center {
		mid, items = items[0], items[1:]
		k--
	}
	st := parseFloat(n.param("stAng", "0"), 0)
	span := parseFloat(n.param("spanAng", "360"), 360)
	w0 := l.valOr(n, firstOr(items, mid), "w", n.w/3)
	h0 := l.valOr(n, firstOr(items, mid), "h", n.h/3)
	size := max(w0, h0, 1e-9)
	// the radius keeps the nodes apart
	r := 0.0
	if k > 1 {
		step := span / float64(k)
		if span < 360 {
			step = span / float64(k-1)
		}
		chord := 2 * math.Sin(math.Min(step, 180)*math.Pi/360)
		if chord > 0 {
			r = size * 1.1 / chord
		}
	}
	if d := l.along(n, "diam", true, 0); d > 0 {
		r = d / 2
	}
	if center && mid != nil {
		r = max(r, (max(l.valOr(n, mid, "w", w0), l.valOr(n, mid, "h", h0))+size)/2*1.1)
	}
	type spot struct {
		c          *node
		x, y, w, h float64
	}
	var spots []spot
	if mid != nil {
		mw, mh := l.valOr(n, mid, "w", w0), l.valOr(n, mid, "h", h0)
		spots = append(spots, spot{mid, -mw / 2, -mh / 2, mw, mh})
	}
	for i, c := range items {
		step := span / float64(k)
		if span < 360 && k > 1 {
			step = span / float64(k-1)
		}
		a := (st + float64(i)*step) * math.Pi / 180
		cw, chh := l.valOr(n, c, "w", w0), l.valOr(n, c, "h", h0)
		cx, cy := r*math.Sin(a), -r*math.Cos(a)
		spots = append(spots, spot{c, cx - cw/2, cy - chh/2, cw, chh})
		if n.param("rotPath", "none") == "alongPath" {
			c.rot = st + float64(i)*step
		}
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range spots {
		minX, minY = min(minX, p.x), min(minY, p.y)
		maxX, maxY = max(maxX, p.x+p.w), max(maxY, p.y+p.h)
	}
	s := min(n.w/max(maxX-minX, 1e-9), n.h/max(maxY-minY, 1e-9), 1)
	dx := n.x + (n.w-(maxX-minX)*s)/2 - minX*s
	dy := n.y + (n.h-(maxY-minY)*s)/2 - minY*s
	for _, p := range spots {
		l.place(p.c, dx+p.x*s, dy+p.y*s, p.w*s, p.h*s)
	}
}

// firstOr returns the first node of ns, or def.
func firstOr(ns []*node, def *node) *node {
	if len(ns) > 0 {
		return ns[0]
	}
	return def
}

// hierRoot places the first child of n, the node of the root, above the
// rest, the children of the root, and makes them fit.
func (l *layout) hierRoot(n *node) {
	l.stack(n, "fromT", "ctr")
}

// hierChild places the children of n in a line, as linDir says, with the
// alignment chAlign.
func (l *layout) hierChild(n *node) {
	dir := n.param("linDir", "fromL")
	a := n.param("chAlign", "t")
	if dir == "fromT" || dir == "fromB" {
		a = n.param("chAlign", "l")
	}
	l.stack(n, dir, a)
}

// stack places the children of n in a line in the direction dir, as lin
// does, with the alignment a across the line.
func (l *layout) stack(n *node, dir, a string) {
	params := n.params
	n.params = map[string]string{"linDir": dir}
	if dir == "fromT" || dir == "fromB" {
		n.params["nodeHorzAlign"] = a
	} else {
		n.params["nodeVertAlign"] = a
	}
	l.lin(n)
	n.params = params
}

// connectors places the children of n that the algorithm conn draws: an
// arrow from the node before each of them to the node after it.
func (l *layout) connectors(n *node) {
	for i, c := range n.children {
		if !isConn(c) {
			continue
		}
		src := siblingOf(n.children, i, -1, c.param("srcNode", ""))
		dst := siblingOf(n.children, i, 1, c.param("dstNode", ""))
		if src == nil || dst == nil || !src.placed || !dst.placed {
			l.place(c, n.x, n.y, 0, 0)
			continue
		}
		if rout := c.param("connRout", "stra"); rout == "curve" || rout == "longCurve" {
			l.curve(n, c, src, dst)
			continue
		}
		x0, y0 := src.x+src.w/2, src.y+src.h/2
		x1, y1 := dst.x+dst.w/2, dst.y+dst.h/2
		dx, dy := x1-x0, y1-y0
		dist := math.Hypot(dx, dy)
		if dist == 0 {
			l.place(c, x0, y0, 0, 0)
			continue
		}
		ux, uy := dx/dist, dy/dist
		// the arrow starts at the edge of the source and ends at the edge
		// of the destination
		a := exit(src, ux, uy)
		b := exit(dst, -ux, -uy)
		length := dist - a - b
		if length <= 0 {
			length = dist * 0.2
			a = (dist - length) / 2
		}
		w := length
		if v, ok := l.val(n, c, "w"); ok && v > 0 && v < w && !math.IsInf(v, 0) {
			w = v
		}
		h := l.valOr(n, c, "h", length*0.6)
		if h <= 0 || h > 4*length {
			h = length * 0.6
		}
		mx := x0 + ux*(a+length/2)
		my := y0 + uy*(a+length/2)
		c.rot = math.Atan2(dy, dx) * 180 / math.Pi
		l.place(c, mx-w/2, my-h/2, w, h)
	}
}

// curve places the connector c of n as a circular arrow from src to dst,
// clockwise around the middle of the box of n, as the routes curve and
// longCurve of the algorithm conn give it. The layout cycle8 places its
// arrows around its wedges so (libreoffice/pptx/segmented-cycle-one-color.pptx).
// The arrow points at dst, or at src when only its start has an arrow.
func (l *layout) curve(n, c, src, dst *node) {
	cx, cy := n.x+n.w/2, n.y+n.h/2
	sx, sy := l.anchorPoint(src)
	ex, ey := l.anchorPoint(dst)
	r := math.Hypot(sx-cx, sy-cy)
	if !(r > 0) {
		l.place(c, cx, cy, 0, 0)
		return
	}
	// the height of the connector, in the scale of its diameter, is the
	// width of the head of the arrow: PowerPoint draws the arrows of the
	// layout cycle8 with a band of 0.57 of it and a head of 1.35 of it
	hd := 0.18 * r
	if d, ok := l.s.value(c, "diam"); ok && d > 0 && !math.IsInf(d, 0) {
		if h, ok := l.s.value(c, "h"); ok && h > 0 && !math.IsInf(h, 0) {
			hd = min(2*r*h/d, r)
		}
	}
	th := 0.57 * hd
	start := math.Atan2(sy-cy, sx-cx) * 180 / math.Pi
	end := math.Atan2(ey-cy, ex-cx) * 180 / math.Pi
	sweep := math.Mod(end-start+720, 360)
	if sweep < 1e-6 {
		sweep = 360
	}
	// the head is as long as the band is thick
	head := min(th/(r+th/2)*180/math.Pi, sweep/2)
	half := 1.35 * hd / 2
	size := 2 * (r + th/2 + half)
	c.geom, c.rot = "circularArrow", 0
	c.adj = map[string]float64{
		"adj1": th / size * 100000,
		"adj2": head * 60000,
		"adj5": half / size * 100000,
	}
	if c.param("begSty", "noArr") == "arr" && c.param("endSty", "arr") != "arr" {
		c.geom = "leftCircularArrow"
		c.adj["adj2"] = -head * 60000
		c.adj["adj3"] = angle60k(start + head)
		c.adj["adj4"] = angle60k(start + sweep)
	} else {
		c.adj["adj3"] = angle60k(start + sweep - head)
		c.adj["adj4"] = angle60k(start)
	}
	l.place(c, cx-size/2, cy-size/2, size, size)
}

// angle60k returns the angle a in degrees as 60000ths of a degree in
// [0, 360).
func angle60k(a float64) float64 {
	return math.Mod(math.Mod(a, 360)+360, 360) * 60000
}

// anchorPoint returns the point that the node n marks for a connector:
// the top left of a node that no constraint gives a size, such as the
// dummy points of the layout cycle8, and the middle of its box for any
// other node.
func (l *layout) anchorPoint(n *node) (float64, float64) {
	_, w := l.s.value(n, "w")
	_, h := l.s.value(n, "h")
	if !w && !h {
		return n.x, n.y
	}
	return n.x + n.w/2, n.y + n.h/2
}

// exit returns the distance from the middle of the box of n to its edge,
// in the direction ux, uy.
func exit(n *node, ux, uy float64) float64 {
	tx, ty := math.Inf(1), math.Inf(1)
	if ux != 0 {
		tx = n.w / 2 / math.Abs(ux)
	}
	if uy != 0 {
		ty = n.h / 2 / math.Abs(uy)
	}
	return min(tx, ty)
}

// siblingOf returns the node of the name name in ns, or, for no name, the
// nearest node in the direction step from i that is not a transition.
func siblingOf(ns []*node, i, step int, name string) *node {
	if name != "" {
		for _, c := range ns {
			if c.name == name {
				return c
			}
		}
	}
	for j := i + step; j >= 0 && j < len(ns); j += step {
		if !isTrans(ns[j]) && !isConn(ns[j]) {
			return ns[j]
		}
	}
	return nil
}

// derived reports whether the constraint of the value typ of c gives it
// from the value from of c itself, such as a height from the width.
func (l *layout) derived(c *node, typ, from string) bool {
	d, ok := l.s.defs[key{c, typ}]
	return ok && d.c.hasRef && d.c.refType == from && refOf(d.c, c) == c
}

// isEmpty reports whether n holds nothing to draw: no shape, no text and
// no child, as a line of children for a point without children.
func isEmpty(n *node) bool {
	if len(n.children) > 0 || n.draws() || len(n.presOf) > 0 {
		return false
	}
	switch n.alg {
	case "sp", "tx", "conn":
		return false
	}
	return true
}
