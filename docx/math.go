package docx

import (
	"strconv"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/texmath"

	"github.com/xo/ivy/internal/drawingml"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/formula"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/ooxml"
)

// math writes an equation of Office Math, an m:oMath or an m:oMathPara
// element. An m:oMathPara holds display equations, aligned by its m:jc,
// centered by default. Word puts all of its m:oMath elements on one line
// (the c134 probes of round 24). An m:oMath alone in its paragraph is a
// display equation too, centered, as in Word. Another m:oMath in the text
// is an inline equation, whose baseline sits on the baseline of the line.
func (c *converter) math(n roxmltree.Node, base props) {
	if n.TagName().Name() != "oMathPara" {
		if !loneMath(n) {
			c.equation(n, base, texmath.Text)
			return
		}
		c.w.WriteString(`<span style="display: block; text-align: center; text-indent: 0">`)
		c.equation(n, base, texmath.Display)
		c.w.WriteString("</span>")
		return
	}
	align := "center"
	if pr, ok := child(n, "oMathParaPr"); ok {
		if jc, ok := child(pr, "jc"); ok {
			switch ooxml.Attr(jc, "val") {
			case "left":
				align = "left"
			case "right":
				align = "right"
			}
		}
	}
	c.w.WriteString(`<span style="display: block; text-align: ` + align + `; text-indent: 0">`)
	for e := range n.Children() {
		if e.IsElement() && e.TagName().Name() == "oMath" {
			c.equation(e, base, texmath.Display)
		}
	}
	c.w.WriteString("</span>")
}

// loneMath reports whether the m:oMath element n is the only content of
// its paragraph: the paragraph holds no other equation, and no text, tab,
// break, picture or other content of WordprocessingML.
func loneMath(n roxmltree.Node) bool {
	p, ok := n.ParentElement()
	for ok && p.TagName().Name() != "p" {
		switch p.TagName().Name() {
		case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent":
			p, ok = p.ParentElement()
		default:
			return false
		}
	}
	if !ok {
		return false
	}
	equations := 0
	for d := range p.Descendants() {
		if !d.IsElement() {
			continue
		}
		switch name := d.TagName().Name(); {
		case name == "oMath" || name == "oMathPara":
			equations++
		case contentNames[name] && isWord(d):
			if v, _ := d.Text(); name != "t" || v != "" {
				return false
			}
		}
	}
	return equations == 1
}

// equation writes the m:oMath element n in the style, as an object of the
// layout that internal/formula lays out and draws. The size and the color
// of the equation are those of its first run. An equation that cannot be
// laid out is written as its text, in italics.
func (c *converter) equation(n roxmltree.Node, base props, style texmath.Style) {
	p := base
	if r, ok := firstRun(n); ok {
		for e := range r.Children() {
			if e.IsElement() && e.TagName().Name() == "rPr" && isWord(e) {
				p = p.over(parseRPr(e))
			}
		}
	}
	if c.fieldHidden() || p.on("vanish") {
		return
	}
	if c.typesetter == nil {
		ts, err := formula.New()
		if err != nil {
			c.log.Warn("docx: equations written as text", "err", err)
		}
		c.typesetter = ts
	}
	tree, ok := formula.OMML(n, c.lim.MaxDepth)
	if !ok || c.typesetter == nil || c.objects >= c.lim.MaxObjects {
		c.mathText(n, base)
		return
	}
	obj, err := c.typesetter.Layout(tree, fontSize(p), style, c.mathColor(p))
	if err != nil {
		c.log.Warn("docx: equation written as text", "err", err)
		c.mathText(n, base)
		return
	}
	c.objects++
	name := "math" + strconv.Itoa(len(c.charts)+1)
	c.charts[name] = obj
	w, h := obj.Size()
	depth := obj.Depth()
	var top, bottom float64
	if c.lineMult > 0 {
		top, bottom = c.mathRoom(fontSize(p), h-depth, depth, style == texmath.Display)
	}
	var margin string
	if top > 0 || bottom > 0 {
		margin = "; margin: " + pt(top) + " 0 " + pt(bottom)
	}
	// The baseline of a picture is the bottom of its margin.
	c.w.WriteString(`<img src="` + attrText(layout.ObjectURL(name)) + `" alt="" style="width: ` + pt(w) +
		`; height: ` + pt(h) + `; vertical-align: ` + pt(-depth-bottom) + margin + `"/>`)
}

// mathRoom returns the room above and below an equation of the font size,
// whose box has the height above its baseline and the depth below it.
//
// Word gives a line with an equation at least the single line of Cambria
// Math, from the table of D111: the ascent and the line gap of the font
// above the baseline, and its descent below it. A box of the equation that
// is higher or deeper makes the line higher or deeper. Below the line,
// Word adds the extra space of the multiple m of the lines of the
// paragraph: m - 1 single lines of Cambria Math, or of the font of the
// paragraph when its line is larger. The layout adds the space of the
// font below a line of text (-ivy-line-multiple), and the line of a
// display equation has no text. The c134 probes of round 24 give
// these rules for Times New Roman at 12 pt and Calibri at 11 pt, at 1,
// 1.15 and 1.5 lines, in the compatibility modes 14 and 15. The single
// line of an equation of one letter is 14.04 pt high at 12 pt, and the
// line of a display equation at 1.5 lines is 7.2 pt higher than at a
// single line.
//
// Word lays out the equation with Cambria Math, and ivy with STIX Two
// Math, so the boxes differ: a display fraction of Cambria Math is about
// 3 pt higher at 12 pt.
func (c *converter) mathRoom(size, height, depth float64, display bool) (top, bottom float64) {
	m, ok := ivyfont.WindowsMetricsOf("Cambria Math")
	if !ok || m.UnitsPerEm == 0 {
		return 0, 0
	}
	upem := float64(m.UnitsPerEm)
	ascent, descent, gap := float64(m.Ascender)/upem, -float64(m.Descender)/upem, float64(m.LineGap)/upem
	if m.UseTypo {
		ascent, descent, gap = float64(m.TypoAscender)/upem, -float64(m.TypoDescender)/upem, float64(m.TypoLineGap)/upem
	}
	gap = max(gap, 0)
	top = max((ascent+gap)*size-height, 0)
	bottom = max(descent*size-depth, 0)
	if c.lineMult <= 1 {
		return top, bottom
	}
	extra := (c.lineMult - 1) * (ascent + descent + gap) * size
	if !display {
		// The layout adds the extra space of the font of the paragraph
		// below the line, and Word that of the larger single line.
		extra = max(extra-(c.lineMult-1)*c.lineRatio(c.lineParent)*fontSize(c.lineParent), 0)
	}
	return top, bottom + extra
}

// mathText writes the text of the equation n, in italics.
func (c *converter) mathText(n roxmltree.Node, base props) {
	var text strings.Builder
	for d := range n.Descendants() {
		if d.IsElement() && d.TagName().Name() == "t" {
			s, _ := d.Text()
			text.WriteString(s)
		}
	}
	c.text(text.String(), base.over(props{"i": "1"}), base)
}

// mathColor returns the color of the text of an equation with the
// properties p, black by default.
func (c *converter) mathColor(p props) okage.Color {
	if v, ok := drawingml.ParseHex(p["color"]); ok {
		return drawingml.RGBAFrom(v).Okage()
	}
	if t := p["color.theme"]; t != "" && c.theme != nil {
		if v, ok := c.theme.Color(t); ok {
			return drawingml.RGBAFrom(v).Okage()
		}
	}
	return okage.ColorBlack
}

// isWord reports whether the element e is in the namespace of
// WordprocessingML, such as the w:rPr of a run of Office Math, which also
// holds an m:rPr.
func isWord(e roxmltree.Node) bool {
	ns, _ := e.TagName().Namespace()
	return strings.Contains(ns, "wordprocessingml")
}

// firstRun returns the first m:r element in the equation n.
func firstRun(n roxmltree.Node) (roxmltree.Node, bool) {
	for d := range n.Descendants() {
		if d.IsElement() && d.TagName().Name() == "r" {
			return d, true
		}
	}
	return roxmltree.Node{}, false
}
