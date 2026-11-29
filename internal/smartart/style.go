package smartart

import (
	"math"

	"github.com/xo/okage/roxmltree"
)

// styles holds the style labels of the style definition, dgm:styleDef, and
// of the color definition, dgm:colorsDef, of a diagram.
type styles struct {
	style  map[string]roxmltree.Node
	colors map[string]roxmltree.Node
}

// parseStyles reads the style definition style and the color definition
// colors. Either can be the zero node.
func parseStyles(style, colors roxmltree.Node) *styles {
	s := &styles{style: map[string]roxmltree.Node{}, colors: map[string]roxmltree.Node{}}
	read := func(root roxmltree.Node, into map[string]roxmltree.Node) {
		if !valid(root) {
			return
		}
		for e := range root.Children() {
			if e.IsElement() && e.TagName().Name() == "styleLbl" {
				if name := attr(e, "name"); name != "" {
					if _, dup := into[name]; !dup {
						into[name] = e
					}
				}
			}
		}
	}
	read(style, s.style)
	read(colors, s.colors)
	return s
}

// shapeStyle is the style of a shape: the index of each reference to the
// theme, and its color.
type shapeStyle struct {
	ln, fill, effect, font refStyle
}

// refStyle is a reference to the theme, such as a:fillRef, with its color.
type refStyle struct {
	idx   string
	color roxmltree.Node
}

// of returns the style of the style label lbl for the shape idx of cnt
// shapes of that label.
func (s *styles) of(lbl string, idx, cnt int) shapeStyle {
	st := shapeStyle{
		ln:     refStyle{idx: "2"},
		fill:   refStyle{idx: "1"},
		effect: refStyle{idx: "0"},
		font:   refStyle{idx: "minor"},
	}
	if e, ok := s.label(s.style, lbl); ok {
		if sty, ok := child(e, "style"); ok {
			for r := range sty.Children() {
				if !r.IsElement() {
					continue
				}
				ref := refStyle{idx: attr(r, "idx")}
				if c, ok := firstElement(r); ok {
					ref.color = c
				}
				switch r.TagName().Name() {
				case "lnRef":
					st.ln = ref
				case "fillRef":
					st.fill = ref
				case "effectRef":
					st.effect = ref
				case "fontRef":
					st.font = ref
				}
			}
		}
	}
	if e, ok := s.label(s.colors, lbl); ok {
		pick := func(list string, ref *refStyle) {
			if l, ok := child(e, list); ok {
				if c, ok := pickColor(l, idx, cnt); ok {
					ref.color = c
				}
			}
		}
		pick("fillClrLst", &st.fill)
		pick("linClrLst", &st.ln)
		pick("effectClrLst", &st.effect)
		pick("txFillClrLst", &st.font)
	}
	return st
}

// label returns the style label lbl of the map m. A label that the map
// lacks takes the label of its kind, such as node1 for node0.
func (s *styles) label(m map[string]roxmltree.Node, lbl string) (roxmltree.Node, bool) {
	if e, ok := m[lbl]; ok {
		return e, true
	}
	for _, f := range fallbackLabels(lbl) {
		if e, ok := m[f]; ok {
			return e, true
		}
	}
	return roxmltree.Node{}, false
}

// fallbackLabels returns the labels that stand for the label lbl.
func fallbackLabels(lbl string) []string {
	switch {
	case lbl == "node0" || lbl == "lnNode1" || lbl == "vennNode1" || lbl == "alignNode1":
		return []string{"node1"}
	case len(lbl) > 4 && lbl[:4] == "node":
		return []string{"node1"}
	case len(lbl) > 8 && lbl[:8] == "sibTrans":
		return []string{"sibTrans2D1"}
	}
	return []string{"node1"}
}

// firstElement returns the first child element of n.
func firstElement(n roxmltree.Node) (roxmltree.Node, bool) {
	for e := range n.Children() {
		if e.IsElement() {
			return e, true
		}
	}
	return roxmltree.Node{}, false
}

// pickColor returns the color of the list l, such as dgm:fillClrLst, for
// the shape idx of cnt, by the method of the list.
func pickColor(l roxmltree.Node, idx, cnt int) (roxmltree.Node, bool) {
	var colors []roxmltree.Node
	for e := range l.Children() {
		if e.IsElement() {
			colors = append(colors, e)
		}
	}
	k := len(colors)
	if k == 0 {
		return roxmltree.Node{}, false
	}
	idx = max(idx, 0)
	switch attrOr(l, "meth", "repeat") {
	case "span":
		if cnt <= 1 || k == 1 {
			return colors[0], true
		}
		i := int(math.Round(float64(min(idx, cnt-1)) * float64(k-1) / float64(cnt-1)))
		return colors[min(i, k-1)], true
	case "cycle":
		if k == 1 {
			return colors[0], true
		}
		period := 2 * (k - 1)
		i := idx % period
		if i >= k {
			i = period - i
		}
		return colors[i], true
	}
	return colors[idx%k], true
}
