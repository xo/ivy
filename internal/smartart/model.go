package smartart

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"
)

// point is a point of the data model, dgm:pt.
type point struct {
	// id is the model id.
	id string
	// typ is the type: node, asst, doc, parTrans, sibTrans or pres.
	typ string
	// text is dgm:t, and spPr is dgm:spPr. They can be the zero node.
	text, spPr roxmltree.Node
	// presVars is dgm:presLayoutVars of a presentation point.
	presVars roxmltree.Node
	// custT is true when the text keeps the sizes of its runs.
	custT bool

	// presName, presAssoc and presStyleLbl come from the property set of
	// a presentation point.
	presName, presAssoc, presStyleLbl string
	// presStyleIdx and presStyleCnt place the point in its style label.
	presStyleIdx, presStyleCnt int
	hasPresStyle               bool
	// cust is the size that the user gave the shape of a presentation
	// point.
	cust custom

	// parent is the point that holds the point in the tree.
	parent *point
	// items are the points under the point, in order: for each child the
	// parent transition, the child and the sibling transition.
	items []*point
	// depth is 0 for the document point, 1 for its nodes, and so on.
	depth int
}

// hasText reports whether the text of the point holds a character.
func (p *point) hasText() bool {
	if !valid(p.text) {
		return false
	}
	for e := range p.text.Descendants() {
		if e.IsElement() && e.TagName().Name() == "t" {
			if s, ok := e.Text(); ok && s != "" {
				return true
			}
		}
	}
	return false
}

// custom is the size that the user gave a shape, from the attributes
// custScaleX and custScaleY of dgm:prSet, and the move of a shape in a
// line of lin. ivy leaves out the moves of the other shapes: a move of -87
// percent of the parent text of the layout hList1 leaves the text in its
// place in the drawing of PowerPoint (poi/pptx/custom-geometry.pptx), so
// the move is not a part of the box of the parent.
type custom struct {
	// scaleX and scaleY scale the size of the shape, 1 for none.
	scaleX, scaleY float64
	// linX and linY move the shape by its own size before scaleX and
	// scaleY, from custLinFactX and custLinFactY. nearX and nearY move it
	// by the size of its neighbor in the line, from custLinFactNeighborX
	// and custLinFactNeighborY. The four are 0 for none.
	linX, linY, nearX, nearY float64
	// ang turns the shape and its text, in degrees, from custAng.
	// PowerPoint turns a hexagon of the layout AlternatingHexagons by its
	// own 90 degrees and the custAng of 318.7 degrees, to 48.7 degrees
	// (libreoffice/pptx/smartart-rotated-text.pptx).
	ang float64
}

// parseCustom reads the custom size and angle of the property set ps. A
// scale is in thousandths of a percent, and an angle in 60000ths of a
// degree.
func parseCustom(ps roxmltree.Node) custom {
	scale := func(name string) float64 {
		v := parseFloat(attr(ps, name), 100000) / 100000
		if !(v > 0.01) || v > 100 {
			return 1
		}
		return v
	}
	ang := math.Mod(parseFloat(attr(ps, "custAng"), 0)/60000, 360)
	if math.IsNaN(ang) || math.IsInf(ang, 0) {
		ang = 0
	}
	move := func(name string) float64 {
		v := parseFloat(attr(ps, name), 0) / 100000
		if !(math.Abs(v) <= maxMove) {
			return 0
		}
		return v
	}
	return custom{
		scaleX: scale("custScaleX"), scaleY: scale("custScaleY"),
		linX: move("custLinFactX"), linY: move("custLinFactY"),
		nearX: move("custLinFactNeighborX"), nearY: move("custLinFactNeighborY"),
		ang: ang,
	}
}

// maxMove is the largest move of a shape in a line, in sizes of the shape.
const maxMove = 100

// connection is a connection of the data model, dgm:cxn.
type connection struct {
	typ                string
	src, dest          string
	srcOrd             int
	parTrans, sibTrans string
	order              int
}

// presKey finds the presentation point of a layout node: the point that it
// presents, and the name of the layout node.
type presKey struct {
	assoc, name string
}

// model is a data model, dgm:dataModel, as a tree of points.
type model struct {
	points map[string]*point
	// root is the document point.
	root *point
	// pres maps a layout node onto its presentation point.
	pres map[presKey]*point
	// bg and whole are dgm:bg and dgm:whole.
	bg, whole roxmltree.Node
}

// parseModel reads the data model n. It returns false when the model holds
// no document point.
func parseModel(n roxmltree.Node, maxPoints int) (*model, bool) {
	m := &model{points: map[string]*point{}, pres: map[presKey]*point{}}
	var cxns []connection
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "ptLst":
			for pt := range e.Children() {
				if !pt.IsElement() || pt.TagName().Name() != "pt" || len(m.points) >= maxPoints {
					continue
				}
				p := parsePoint(pt)
				if p.id == "" {
					continue
				}
				if _, dup := m.points[p.id]; dup {
					continue
				}
				m.points[p.id] = p
				if p.typ == "doc" && m.root == nil {
					m.root = p
				}
				if p.typ == "pres" && p.presName != "" {
					m.pres[presKey{p.presAssoc, p.presName}] = p
				}
			}
		case "cxnLst":
			for c := range e.Children() {
				if !c.IsElement() || c.TagName().Name() != "cxn" || len(cxns) >= 4*maxPoints {
					continue
				}
				cxns = append(cxns, connection{
					typ:      attrOr(c, "type", "parOf"),
					src:      attr(c, "srcId"),
					dest:     attr(c, "destId"),
					srcOrd:   atoi(attr(c, "srcOrd")),
					parTrans: attr(c, "parTransId"),
					sibTrans: attr(c, "sibTransId"),
					order:    len(cxns),
				})
			}
		case "bg":
			m.bg = e
		case "whole":
			m.whole = e
		}
	}
	if m.root == nil {
		return nil, false
	}
	slices.SortStableFunc(cxns, func(a, b connection) int {
		return cmp.Or(cmp.Compare(a.srcOrd, b.srcOrd), cmp.Compare(a.order, b.order))
	})
	for _, c := range cxns {
		if c.typ != "parOf" {
			continue
		}
		src, dest := m.points[c.src], m.points[c.dest]
		if src == nil || dest == nil || dest.parent != nil || dest == m.root || src == dest {
			continue
		}
		if isAncestor(dest, src) {
			continue
		}
		if t := m.points[c.parTrans]; t != nil && t.parent == nil && t != m.root {
			t.parent = src
			src.items = append(src.items, t)
		}
		dest.parent = src
		src.items = append(src.items, dest)
		if t := m.points[c.sibTrans]; t != nil && t.parent == nil && t != m.root {
			t.parent = src
			src.items = append(src.items, t)
		}
	}
	m.setDepth(m.root, 0, 0)
	return m, true
}

// isAncestor reports whether a is p or an ancestor of p.
func isAncestor(a, p *point) bool {
	for i := 0; p != nil && i < 1<<16; i++ {
		if p == a {
			return true
		}
		p = p.parent
	}
	return false
}

// setDepth sets the depth of p and of the points under it.
func (m *model) setDepth(p *point, depth, guard int) {
	if guard > 256 {
		return
	}
	p.depth = depth
	for _, c := range p.items {
		d := depth
		if isNode(c) {
			d++
		}
		m.setDepth(c, d, guard+1)
	}
}

// isNode reports whether p is a node or an assistant.
func isNode(p *point) bool {
	return p.typ == "node" || p.typ == "asst"
}

// parsePoint reads dgm:pt.
func parsePoint(n roxmltree.Node) *point {
	p := &point{id: attr(n, "modelId"), typ: attrOr(n, "type", "node"), cust: custom{scaleX: 1, scaleY: 1}}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "prSet":
			p.custT = attr(e, "custT") == "1" || attr(e, "custT") == "true"
			p.presName = attr(e, "presName")
			p.presAssoc = attr(e, "presAssocID")
			p.presStyleLbl = attr(e, "presStyleLbl")
			p.cust = parseCustom(e)
			if s := attr(e, "presStyleIdx"); s != "" {
				p.presStyleIdx = atoi(s)
				p.presStyleCnt = atoi(attr(e, "presStyleCnt"))
				p.hasPresStyle = true
			}
			if v, ok := child(e, "presLayoutVars"); ok {
				p.presVars = v
			}
		case "spPr":
			p.spPr = e
		case "t":
			p.text = e
		}
	}
	return p
}

// valid reports whether n is a node of a document, and not the zero node.
func valid(n roxmltree.Node) bool {
	return n.Document() != nil
}

// attr returns the attribute name of n, whatever its namespace, or "".
func attr(n roxmltree.Node, name string) string {
	for a := range n.Attributes() {
		if a.Name() == name {
			return a.Value()
		}
	}
	return ""
}

// attrOr returns the attribute name of n, or def when it is missing or
// empty.
func attrOr(n roxmltree.Node, name, def string) string {
	if s := attr(n, name); s != "" {
		return s
	}
	return def
}

// atoi returns the integer s, or 0.
func atoi(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return v
}

// child returns the first child element of n with the local name name.
func child(n roxmltree.Node, name string) (roxmltree.Node, bool) {
	if !valid(n) {
		return roxmltree.Node{}, false
	}
	for e := range n.Children() {
		if e.IsElement() && e.TagName().Name() == name {
			return e, true
		}
	}
	return roxmltree.Node{}, false
}
