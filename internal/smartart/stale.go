package smartart

import (
	"strings"

	"github.com/xo/okage/roxmltree"
)

// Stale reports whether the drawing of a diagram, its shape tree
// dsp:spTree, is stale against the data model data, and so whether ivy
// lays out the diagram again, as PowerPoint does (D89). The reason says
// which part of the drawing is stale. A missing or empty tree is stale.
//
// PowerPoint lays out a diagram again from its data model when it opens a
// file. The drawing that the file keeps does not change what PowerPoint
// shows, and the export of PowerPoint shows the layout of the data model
// where the drawing differs from it. ivy keeps the drawing when it agrees
// with the data model, because the drawing is then what the layout of
// PowerPoint gives. The files of the review on 2026-12-08 show it:
//
//   - libreoffice/pptx/smartart-hprocess9-four-nodes.pptx: two shapes of
//     the drawing have no fill, so the fill reference of their style draws
//     them black. PowerPoint draws them with the colors of the diagram.
//   - libreoffice/pptx/segmented-cycle-one-color.pptx: the drawing holds
//     text that the data model lacks. PowerPoint draws the segments
//     without text.
//   - libreoffice/pptx/tdf93830.pptx: the text of three shapes has the
//     color of their fill. PowerPoint draws it with the text color of the
//     colors of the diagram.
//
// The 44 other drawings of the pptx, docx and xlsx files of the review
// pass each test, and PowerPoint, Word and Excel show them as they are.
// The tests that look for a drawing older than its data model have no
// file in the review: a shape for a point that the data model lacks, a
// presentation point for a point that the data model lacks, and a node
// that no presentation point shows, such as a node that a program added
// to the data model without a layout.
func Stale(data, tree roxmltree.Node) (reason string, stale bool) {
	if !valid(tree) || !hasShape(tree) {
		return "no shape", true
	}
	if !valid(data) {
		return "", false
	}
	d := readModel(data)
	if id, ok := d.nodeWithoutPres(); ok {
		return "the node " + id + " has no presentation point", true
	}
	var words []string
	for sp := range tree.Descendants() {
		if !sp.IsElement() || sp.TagName().Name() != "sp" {
			continue
		}
		if id := attr(sp, "modelId"); id != "" {
			pt, ok := d.points[id]
			if !ok {
				return "the shape " + id + " has no point", true
			}
			if ps, ok := child(pt, "prSet"); ok && attr(pt, "type") == "pres" {
				if a := attr(ps, "presAssocID"); a != "" {
					if _, ok := d.points[a]; !ok {
						return "the shape " + id + " presents no point", true
					}
				}
			}
		}
		if body, ok := child(sp, "txBody"); ok {
			words = appendWords(words, body)
		}
		spPr, _ := child(sp, "spPr")
		fill, hasFill := shapeFill(spPr)
		if hasGeometry(spPr) && !hasFill {
			return "a shape has no fill", true
		}
		if invisibleText(sp, fill) {
			return "the text of a shape has the color of its fill", true
		}
	}
	for _, w := range words {
		if d.words[w] == 0 {
			return "the drawing holds the word " + w + ", which the data model lacks", true
		}
		d.words[w]--
	}
	return "", false
}

// staleModel is what Stale reads of a data model.
type staleModel struct {
	// points maps the model ids onto the points, dgm:pt.
	points map[string]roxmltree.Node
	// nodes are the model ids of the nodes and the assistants.
	nodes []string
	// shown holds the model ids that a presentation point presents, by
	// presAssocID or by a connection presOf.
	shown map[string]bool
	// words counts the words of the text of the points.
	words map[string]int
}

// readModel reads the data model data for Stale.
func readModel(data roxmltree.Node) *staleModel {
	d := &staleModel{points: map[string]roxmltree.Node{}, shown: map[string]bool{}, words: map[string]int{}}
	var words []string
	for e := range data.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "ptLst":
			for pt := range e.Children() {
				if !pt.IsElement() || pt.TagName().Name() != "pt" {
					continue
				}
				id := attr(pt, "modelId")
				if id == "" {
					continue
				}
				d.points[id] = pt
				switch attrOr(pt, "type", "node") {
				case "node", "asst":
					d.nodes = append(d.nodes, id)
				case "pres":
					if ps, ok := child(pt, "prSet"); ok {
						if a := attr(ps, "presAssocID"); a != "" {
							d.shown[a] = true
						}
					}
				}
				if t, ok := child(pt, "t"); ok {
					words = appendWords(words, t)
				}
			}
		case "cxnLst":
			for c := range e.Children() {
				if c.IsElement() && c.TagName().Name() == "cxn" && attr(c, "type") == "presOf" {
					d.shown[attr(c, "srcId")] = true
				}
			}
		}
	}
	for _, w := range words {
		d.words[w]++
	}
	return d
}

// nodeWithoutPres returns the first node of the data model that no
// presentation point presents.
func (d *staleModel) nodeWithoutPres() (string, bool) {
	for _, id := range d.nodes {
		if !d.shown[id] {
			return id, true
		}
	}
	return "", false
}

// hasShape reports whether the shape tree n holds a shape.
func hasShape(n roxmltree.Node) bool {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "sp", "grpSp", "pic", "cxnSp", "graphicFrame":
			return true
		}
	}
	return false
}

// appendWords appends the words of the runs a:t under n to words.
func appendWords(words []string, n roxmltree.Node) []string {
	for e := range n.Descendants() {
		if e.IsElement() && e.TagName().Name() == "t" {
			if s, ok := e.Text(); ok {
				words = append(words, strings.Fields(s)...)
			}
		}
	}
	return words
}

// hasGeometry reports whether the shape properties spPr give a geometry.
func hasGeometry(spPr roxmltree.Node) bool {
	_, prst := child(spPr, "prstGeom")
	_, cust := child(spPr, "custGeom")
	return prst || cust
}

// shapeFill returns the fill of the shape properties spPr, and whether
// they hold one.
func shapeFill(spPr roxmltree.Node) (roxmltree.Node, bool) {
	if !valid(spPr) {
		return roxmltree.Node{}, false
	}
	for e := range spPr.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill":
			return e, true
		}
	}
	return roxmltree.Node{}, false
}

// invisibleText reports whether the text of the shape sp takes the color
// of its font reference, and that color is the solid fill fill of the
// shape.
func invisibleText(sp, fill roxmltree.Node) bool {
	if !valid(fill) || fill.TagName().Name() != "solidFill" {
		return false
	}
	fillColor, ok := firstElement(fill)
	if !ok {
		return false
	}
	style, ok := child(sp, "style")
	if !ok {
		return false
	}
	ref, ok := child(style, "fontRef")
	if !ok {
		return false
	}
	textColor, ok := firstElement(ref)
	if !ok || !sameColor(textColor, fillColor) {
		return false
	}
	body, ok := child(sp, "txBody")
	if !ok {
		return false
	}
	for r := range body.Descendants() {
		if !r.IsElement() || r.TagName().Name() != "r" {
			continue
		}
		t, ok := child(r, "t")
		if !ok {
			continue
		}
		if s, _ := t.Text(); strings.TrimSpace(s) == "" {
			continue
		}
		rPr, _ := child(r, "rPr")
		if _, own := shapeFill(rPr); !own {
			return true
		}
	}
	return false
}

// sameColor reports whether the colors a and b, such as a:schemeClr, name
// the same color before their changes, such as a tint.
func sameColor(a, b roxmltree.Node) bool {
	if a.TagName().Name() != b.TagName().Name() {
		return false
	}
	v := attr(a, "val")
	return v != "" && v == attr(b, "val")
}
