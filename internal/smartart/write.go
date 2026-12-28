package smartart

import (
	"math"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"
)

// The namespaces of the part that the package writes.
const (
	nsMain = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsRel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsDgm  = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	nsDsp  = "http://schemas.microsoft.com/office/drawing/2008/diagram"
)

// emuPerPoint is the number of EMU in a point.
const emuPerPoint = 12700

// prefixes maps the namespaces that the part copies from the data model
// onto their prefixes. An element of another namespace is left out.
var prefixes = map[string]string{
	nsMain: "a",
	nsRel:  "r",
	nsDgm:  "dgm",
}

// emu returns the length v in points as EMU.
func emu(v float64) string {
	return strconv.FormatInt(int64(math.Round(finite(v)*emuPerPoint)), 10)
}

// writer writes a part dsp:drawing.
type writer struct {
	sb strings.Builder
}

// escape writes s with the characters of XML escaped.
func (w *writer) escape(s string) {
	for _, c := range s {
		switch c {
		case '<':
			w.sb.WriteString("&lt;")
		case '>':
			w.sb.WriteString("&gt;")
		case '&':
			w.sb.WriteString("&amp;")
		case '"':
			w.sb.WriteString("&quot;")
		default:
			if c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
				continue
			}
			w.sb.WriteRune(c)
		}
	}
}

// attrs writes the attributes of kv, a list of names and values.
func (w *writer) attrs(kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		w.sb.WriteString(" " + kv[i] + `="`)
		w.escape(kv[i+1])
		w.sb.WriteString(`"`)
	}
}

// copyNode writes the element n of the data model. edit can change the
// attributes of an element, as a list of names and values, and it can
// return false to leave the element out.
func (w *writer) copyNode(n roxmltree.Node, edit func(n roxmltree.Node, kv []string) ([]string, bool), depth int) {
	if depth > maxDepth {
		return
	}
	switch {
	case n.IsText():
		s, _ := n.Text()
		w.escape(s)
		return
	case !n.IsElement():
		return
	}
	ns, _ := n.TagName().Namespace()
	prefix, ok := prefixes[ns]
	if !ok {
		return
	}
	var kv []string
	for a := range n.Attributes() {
		name := a.Name()
		if ans, ok := a.Namespace(); ok && ans != "" {
			p, ok := prefixes[ans]
			if !ok {
				continue
			}
			name = p + ":" + name
		}
		kv = append(kv, name, a.Value())
	}
	if edit != nil {
		if kv, ok = edit(n, kv); !ok {
			return
		}
	}
	tag := prefix + ":" + n.TagName().Name()
	w.sb.WriteString("<" + tag)
	w.attrs(kv...)
	if !n.HasChildren() {
		w.sb.WriteString("/>")
		return
	}
	w.sb.WriteString(">")
	for c := range n.Children() {
		w.copyNode(c, edit, depth+1)
	}
	w.sb.WriteString("</" + tag + ">")
}

// setAttr returns the list kv with the attribute name set to value.
func setAttr(kv []string, name, value string) []string {
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i] == name {
			kv[i+1] = value
			return kv
		}
	}
	return append(kv, name, value)
}

// shapeOut is a shape of the drawing.
type shapeOut struct {
	n *node
	// z orders the shapes.
	z int
	// geometry and text report whether the shape draws its geometry and
	// its text.
	geometry, text bool
	tb             *textBox
	st             shapeStyle
	// pres is the presentation point of the shape, or nil.
	pres *point
}

// begin writes the start of the part.
func (w *writer) begin() {
	w.sb.WriteString(`<dsp:drawing xmlns:dsp="` + nsDsp + `" xmlns:a="` + nsMain + `" xmlns:r="` + nsRel + `" xmlns:dgm="` + nsDgm + `">`)
	w.sb.WriteString(`<dsp:spTree><dsp:nvGrpSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvGrpSpPr/></dsp:nvGrpSpPr><dsp:grpSpPr/>`)
}

// end writes the end of the part.
func (w *writer) end() {
	w.sb.WriteString(`</dsp:spTree></dsp:drawing>`)
}

// quarter reports whether the angle a in degrees turns a box by a quarter
// or by three quarters.
func quarter(a float64) bool {
	m := math.Mod(math.Abs(a), 180)
	return math.Abs(m-90) < 1
}

// shape writes the shape o. A shape with a turned geometry writes its
// text in a shape of its own, so that the text stays upright.
func (w *writer) shape(o shapeOut) {
	n := o.n
	rot := n.shape.rot + n.rot + n.cust.ang
	textApart := o.geometry && o.text && n.shape.rot+n.rot != 0
	if o.geometry {
		w.sb.WriteString(`<dsp:sp modelId="`)
		w.escape(n.pt.id)
		w.sb.WriteString(`"><dsp:nvSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvSpPr/></dsp:nvSpPr><dsp:spPr>`)
		x, y, cw, ch := n.x, n.y, n.w, n.h
		if quarter(n.shape.rot) {
			// the constraints give the box after the turn
			cx, cy := x+cw/2, y+ch/2
			cw, ch = ch, cw
			x, y = cx-cw/2, cy-ch/2
		}
		w.xfrm(x, y, cw, ch, rot)
		w.geometry(n)
		w.props(o.pres, textPoint(n))
		w.sb.WriteString(`</dsp:spPr>`)
		w.style(o.st)
		if o.text && !textApart {
			w.textBody(o.tb)
		}
		w.sb.WriteString(`</dsp:sp>`)
	}
	if o.text && (textApart || !o.geometry) {
		w.sb.WriteString(`<dsp:sp modelId="`)
		w.escape(n.pt.id)
		w.sb.WriteString(`"><dsp:nvSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvSpPr/></dsp:nvSpPr><dsp:spPr>`)
		w.xfrm(n.x, n.y, n.w, n.h, n.cust.ang)
		w.sb.WriteString(`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln><a:noFill/></a:ln></dsp:spPr>`)
		st := o.st
		st.fill, st.ln, st.effect = refStyle{idx: "0"}, refStyle{idx: "0"}, refStyle{idx: "0"}
		w.style(st)
		w.textBody(o.tb)
		w.sb.WriteString(`</dsp:sp>`)
	}
}

// xfrm writes a:xfrm of the box x, y, cw and ch turned by rot degrees.
func (w *writer) xfrm(x, y, cw, ch, rot float64) {
	w.sb.WriteString(`<a:xfrm`)
	if r := math.Mod(rot, 360); r != 0 {
		if r < 0 {
			r += 360
		}
		w.attrs("rot", strconv.FormatInt(int64(math.Round(r*60000)), 10))
	}
	w.sb.WriteString(`><a:off x="` + emu(x) + `" y="` + emu(y) + `"/><a:ext cx="` + emu(max(cw, 0)) + `" cy="` + emu(max(ch, 0)) + `"/></a:xfrm>`)
}

// geometry writes a:prstGeom of the shape of n.
func (w *writer) geometry(n *node) {
	prst := n.shape.typ
	switch {
	case n.geom != "":
		prst = n.geom
	case isConn(n) || prst == "conn":
		prst = "rightArrow"
	}
	w.sb.WriteString(`<a:prstGeom`)
	w.attrs("prst", prst)
	w.sb.WriteString(`><a:avLst>`)
	for _, gd := range adjustments(n) {
		w.sb.WriteString(`<a:gd`)
		w.attrs("name", gd.name, "fmla", "val "+strconv.FormatInt(int64(math.Round(gd.val)), 10))
		w.sb.WriteString(`/>`)
	}
	w.sb.WriteString(`</a:avLst></a:prstGeom>`)
}

// angleAdjusts maps the preset geometries whose adjust values hold angles
// onto the set of the indexes of those values, as bits: the values that a
// polar handle of presetShapeDefinitions.xml of ECMA-376 turns. A layout
// gives such a value in degrees, such as the wedges of the layout cycle8
// (libreoffice/pptx/segmented-cycle-one-color.pptx).
var angleAdjusts = map[string]uint{
	"arc":                    1<<1 | 1<<2,
	"blockArc":               1<<1 | 1<<2,
	"chord":                  1<<1 | 1<<2,
	"pie":                    1<<1 | 1<<2,
	"circularArrow":          1<<2 | 1<<3 | 1<<4,
	"leftCircularArrow":      1<<2 | 1<<3 | 1<<4,
	"leftRightCircularArrow": 1<<2 | 1<<3 | 1<<4,
	"mathNotEqual":           1 << 2,
}

// guide is an adjust value of a preset geometry.
type guide struct {
	name string
	val  float64
}

// adjustments returns the adjust values of the shape of n, from the layout
// definition and from the algorithm. A value of the layout is a fraction,
// and the name of its first value is adj or adj1, as the preset names it,
// so the part gives both.
func adjustments(n *node) []guide {
	var out []guide
	for _, a := range n.shape.adj {
		if a.idx < 1 || a.idx > 8 || math.IsNaN(a.val) || math.IsInf(a.val, 0) {
			continue
		}
		v := a.val * 100000
		if angleAdjusts[n.shape.typ]&(1<<a.idx) != 0 {
			// an angle in degrees, as 60000ths of a degree in [0, 360)
			v = math.Mod(a.val*60000, 21600000)
			if v < 0 {
				v += 21600000
			}
		}
		if a.idx == 1 {
			out = append(out, guide{"adj", v})
		}
		out = append(out, guide{"adj" + strconv.Itoa(a.idx), v})
	}
	for name, v := range n.adj {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, guide{name, v})
	}
	return out
}

// props writes the fill, the line and the effects that the presentation
// point pres gives the shape, such as a fill that the user chose. The model
// point whose text the shape shows gives the ones that pres does not give:
// PowerPoint draws such a fill of a model point in the drawing that it
// writes (the diagram of slide 4 of poi/pptx/60810.pptx).
func (w *writer) props(pres, model *point) {
	var fill, ln, effect bool
	for _, p := range []*point{pres, model} {
		if p == nil || !valid(p.spPr) {
			continue
		}
		for e := range p.spPr.Children() {
			if !e.IsElement() {
				continue
			}
			var done *bool
			switch e.TagName().Name() {
			case "noFill", "solidFill", "gradFill", "blipFill", "pattFill":
				done = &fill
			case "ln":
				done = &ln
			case "effectLst":
				done = &effect
			default:
				continue
			}
			if *done {
				continue
			}
			*done = true
			w.copyNode(e, nil, 0)
		}
	}
}

// textPoint returns the first model point whose text the node n shows and
// that has shape properties, or nil.
func textPoint(n *node) *point {
	for _, p := range n.presOf {
		if isNode(p) && valid(p.spPr) {
			return p
		}
	}
	return nil
}

// style writes dsp:style of st.
func (w *writer) style(st shapeStyle) {
	w.sb.WriteString(`<dsp:style>`)
	ref := func(tag string, r refStyle) {
		w.sb.WriteString(`<a:` + tag)
		w.attrs("idx", r.idx)
		w.sb.WriteString(`>`)
		if valid(r.color) {
			w.copyNode(r.color, nil, 0)
		} else if tag != "fontRef" {
			w.sb.WriteString(`<a:scrgbClr r="0" g="0" b="0"/>`)
		}
		w.sb.WriteString(`</a:` + tag + `>`)
	}
	ref("lnRef", st.ln)
	ref("fillRef", st.fill)
	ref("effectRef", st.effect)
	ref("fontRef", st.font)
	w.sb.WriteString(`</dsp:style>`)
}

// textBody writes dsp:txBody of the text tb.
func (w *writer) textBody(tb *textBox) {
	if tb == nil {
		return
	}
	w.sb.WriteString(`<dsp:txBody><a:bodyPr`)
	w.attrs("spcFirstLastPara", "0", "vert", "horz", "wrap", "square",
		"lIns", emu(tb.lMarg), "tIns", emu(tb.tMarg), "rIns", emu(tb.rMarg), "bIns", emu(tb.bMarg),
		"numCol", "1", "spcCol", "1270", "anchor", tb.anchor, "anchorCtr", "0")
	w.sb.WriteString(`><a:noAutofit/></a:bodyPr><a:lstStyle/>`)
	for _, p := range tb.paras {
		w.paragraph(p, tb.algn)
	}
	w.sb.WriteString(`</dsp:txBody>`)
}

// paragraph writes the paragraph p with the alignment algn. The alignment
// and the direction that a:pPr of the data model gives win over those of
// the layout, as PowerPoint 2024 justifies the texts of algn="just" of the
// layout pyramid2 of pages 3 and 25 of poi/pptx/stress022.pptx, where the
// layout centers them.
func (w *writer) paragraph(p para, algn string) {
	size := p.size
	w.sb.WriteString(`<a:p><a:pPr`)
	if p.bullet {
		ind := bulletIndentOf(size)
		w.attrs("marL", emu(ind*float64(p.indent)), "indent", emu(-ind))
	}
	var rtl string
	if pr, ok := child(p.src, "pPr"); ok {
		switch a := attr(pr, "algn"); a {
		case "l", "ctr", "r", "just", "justLow", "dist", "thaiDist":
			algn = a
		}
		switch v := attr(pr, "rtl"); v {
		case "1", "true", "0", "false":
			rtl = v
		}
	}
	w.attrs("lvl", strconv.Itoa(min(p.level, 8)), "algn", algn, "defTabSz", emu(3.5*size))
	if rtl != "" {
		w.attrs("rtl", rtl)
	}
	aft := spaceAfterParent
	if p.level > 0 {
		aft = spaceAfterChild
	}
	w.sb.WriteString(`><a:lnSpc><a:spcPct val="` + strconv.Itoa(int(lineSpacing*100000)) + `"/></a:lnSpc>`)
	w.sb.WriteString(`<a:spcBef><a:spcPct val="0"/></a:spcBef><a:spcAft><a:spcPct val="` + strconv.Itoa(int(aft*100000)) + `"/></a:spcAft>`)
	if p.bullet {
		w.sb.WriteString(`<a:buChar char="•"/>`)
	} else {
		w.sb.WriteString(`<a:buNone/>`)
	}
	w.sb.WriteString(`</a:pPr>`)
	sz := strconv.Itoa(int(math.Round(size * 100)))
	edit := func(n roxmltree.Node, kv []string) ([]string, bool) {
		switch n.TagName().Name() {
		case "rPr", "endParaRPr":
			if !p.custT || attrIn(kv, "sz") == "" {
				kv = setAttr(kv, "sz", sz)
			}
			kv = setAttr(kv, "kern", "1200")
		case "hlinkClick", "hlinkMouseOver", "extLst":
			return nil, false
		}
		return kv, true
	}
	for e := range p.src.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "r", "br", "fld":
			w.copyNode(e, edit, 0)
		}
	}
	if e, ok := child(p.src, "endParaRPr"); ok {
		w.copyNode(e, edit, 0)
	}
	w.sb.WriteString(`</a:p>`)
}

// attrIn returns the value of the attribute name of the list kv, or "".
func attrIn(kv []string, name string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i] == name {
			return kv[i+1]
		}
	}
	return ""
}
