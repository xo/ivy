package docx

import (
	"math"
	"strconv"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/chart"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/ooxml"
)

// emuPerPoint is the number of English Metric Units in a point.
const emuPerPoint = 12700

// maxDrawingSize bounds the size of a drawing, in points.
const maxDrawingSize = 14400

// emu returns the attribute name of n, in English Metric Units, in points.
func emu(n roxmltree.Node, name string) float64 {
	v := number(ooxml.Attr(n, name), 0) / emuPerPoint
	return min(max(v, -maxDrawingSize), maxDrawingSize)
}

// descendant returns the first descendant element of n with the local name
// name.
func descendant(n roxmltree.Node, name string) (roxmltree.Node, bool) {
	for d := range n.Descendants() {
		if d.IsElement() && d.TagName().Name() == name && d != n {
			return d, true
		}
	}
	return roxmltree.Node{}, false
}

// drawing converts a w:drawing element.
func (c *converter) drawing(d roxmltree.Node) {
	for e := range d.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "inline":
			c.inlineDrawing(e)
			if c.nowrap && len(c.open) == c.nowrapDepth {
				// the number and the drawing after it stay on one line
				c.w.WriteString("</span>")
				c.nowrap = false
			}
		case "anchor":
			if c.breakAt < 0 {
				c.anchorDrawing(e)
				continue
			}
			// Word places a floating drawing after a page break of its
			// paragraph from the first line of the paragraph, before the
			// break (tdf153613-anchored-after-pg-break.docx of LibreOffice)
			w := c.w
			var b strings.Builder
			c.w = &b
			c.anchorDrawing(e)
			c.w = w
			out := w.String()
			w.Reset()
			w.WriteString(out[:c.breakAt] + b.String() + out[c.breakAt:])
			c.breakAt += b.Len()
		}
	}
}

// extent returns the size of a wp:inline or a wp:anchor element in points.
func extent(n roxmltree.Node) (float64, float64) {
	if e, ok := child(n, "extent"); ok {
		return max(emu(e, "cx"), 0), max(emu(e, "cy"), 0)
	}
	return 0, 0
}

// relativeSize returns the size of a wp:anchor element in points: the
// size in percent of an area of the page of its wp14:sizeRelH and
// wp14:sizeRelV of Word 2010, or else its wp:extent. Word takes the percent
// and not the extent
// (libreoffice/docx/tdf133670-test-relative-anchor-width-from-right-margin.docx).
func (c *converter) relativeSize(n roxmltree.Node) (float64, float64) {
	w, h := extent(n)
	sec := c.sections[c.section]
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "sizeRelH":
			pct, ok := child(e, "pctWidth")
			if !ok {
				continue
			}
			v, _ := pct.Text()
			f := number(v, 0) / 100000
			if !(f > 0) || f > 100 {
				continue
			}
			span := sec.width - sec.left - sec.right - sec.gutter
			switch ooxml.Attr(e, "relativeFrom") {
			case "page":
				span = sec.width
			case "leftMargin", "insideMargin":
				span = sec.left + sec.gutter
			case "rightMargin", "outsideMargin":
				span = sec.right
			}
			w = min(f*span, maxDrawingSize)
		case "sizeRelV":
			pct, ok := child(e, "pctHeight")
			if !ok {
				continue
			}
			v, _ := pct.Text()
			f := number(v, 0) / 100000
			if !(f > 0) || f > 100 {
				continue
			}
			span := sec.height - sec.top - sec.bottom
			switch ooxml.Attr(e, "relativeFrom") {
			case "page":
				span = sec.height
			case "topMargin", "insideMargin":
				span = sec.top
			case "bottomMargin", "outsideMargin":
				span = sec.bottom
			}
			h = min(f*span, maxDrawingSize)
		}
	}
	return w, h
}

// graphic writes the content of the a:graphic of a drawing, of width w and
// height h in points. It returns false when the drawing shows nothing that
// the conversion reads.
func (c *converter) graphic(n roxmltree.Node, w, h float64, alt string) bool {
	data, ok := descendant(n, "graphicData")
	if !ok {
		return false
	}
	for e := range data.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "pic":
			return c.picture(e, w, h, alt)
		case "wsp":
			return c.shape(e, w, h)
		case "wgp", "grpSp":
			return c.group(e, w, h)
		case "wpc":
			// A drawing canvas holds its shapes and pictures as a group
			// does, at their places from its corner.
			return c.group(e, w, h)
		case "chart":
			return c.chart(e, w, h)
		case "relIds":
			return c.diagram(e, w, h)
		}
	}
	return false
}

// picture writes a pic:pic element as an image of w by h points.
func (c *converter) picture(n roxmltree.Node, w, h float64, alt string) bool {
	blip, ok := descendant(n, "blip")
	if !ok {
		return false
	}
	id := ooxml.Attr(blip, "embed")
	r, ok := c.relationship(id)
	if !ok || r.External {
		return false
	}
	colors := &drawingml.Colors{Theme: c.theme}
	src, _ := c.imageFile(r.Target, colors.ParseRecolor(blip))
	if src == "" {
		return false
	}
	c.w.WriteString(`<img src="` + attrText(src) + `" alt="` + attrText(alt) + `" style="width: ` + pt(w) + `; height: ` + pt(h) + `"/>`)
	return true
}

// shape writes a wps:wsp element of w by h points: its text box, or a box
// with its fill and its line.
func (c *converter) shape(n roxmltree.Node, w, h float64) bool {
	var s css
	s.set("display", "inline-block")
	s.set("box-sizing", "border-box")
	s.set("width", pt(w))
	// Word keeps the height of a text box, and its text can pass the
	// bottom, unless a:spAutoFit makes the box as high as its text
	// (tdf158349-sd-tstream-state-stack.docx of LibreOffice).
	if body, ok := child(n, "bodyPr"); ok {
		if _, ok := child(body, "spAutoFit"); ok {
			s.set("min-height", pt(h))
		} else {
			s.set("height", pt(h))
		}
	} else {
		s.set("min-height", pt(h))
	}
	s.set("vertical-align", "top")
	colors := &drawingml.Colors{Theme: c.theme}
	fill, line := "", ""
	lineWidth := 0.75
	if sp, ok := child(n, "spPr"); ok {
		for e := range sp.Children() {
			if !e.IsElement() {
				continue
			}
			switch e.TagName().Name() {
			case "solidFill":
				if v, ok := colors.In(e); ok {
					fill = v.CSS()
				}
			case "noFill":
				fill = "none"
			case "ln":
				if v := number(ooxml.Attr(e, "w"), 0) / emuPerPoint; v > 0 {
					lineWidth = min(v, 12)
				}
				if _, ok := child(e, "noFill"); ok {
					line = "none"
				} else if f, ok := child(e, "solidFill"); ok {
					if v, ok := colors.In(f); ok {
						line = v.CSS()
					}
				}
			}
		}
	}
	// The style of the shape gives the fill and the line that its
	// properties do not give.
	if st, ok := child(n, "style"); ok {
		if ref, ok := child(st, "fillRef"); ok && fill == "" && ooxml.Attr(ref, "idx") != "0" {
			if v, ok := colors.In(ref); ok {
				fill = v.CSS()
			}
		}
		if ref, ok := child(st, "lnRef"); ok && line == "" && ooxml.Attr(ref, "idx") != "0" {
			if v, ok := colors.In(ref); ok {
				line = v.CSS()
			}
		}
	}
	txbx, hasText := descendant(n, "txbxContent")
	figure := ""
	if drawnShape(n) {
		// a shape of another geometry than a rectangle, or with a fill
		// that CSS has not, draws as a figure behind its text box
		figure = c.shapeFigure(n, w, h)
	}
	switch {
	case figure != "":
		s.set("position", "relative")
		s.set("z-index", "0")
	default:
		if fill != "" && fill != "none" {
			s.set("background-color", fill)
		}
		if line != "" && line != "none" {
			s.set("border", pt(lineWidth)+" solid "+line)
		}
		if !hasText && (fill == "" || fill == "none") && (line == "" || line == "none") {
			return false
		}
	}
	if body, ok := child(n, "bodyPr"); ok {
		pad := func(name string, def float64) string {
			v := ooxml.Attr(body, name)
			if v == "" {
				return pt(def)
			}
			return pt(max(number(v, 0)/emuPerPoint, 0))
		}
		s.set("padding", pad("tIns", 3.6)+" "+pad("rIns", 7.2)+" "+pad("bIns", 3.6)+" "+pad("lIns", 7.2))
	}
	c.w.WriteString(`<span style="` + attrText(s.String()) + `">`)
	if figure != "" {
		c.w.WriteString(figure)
	}
	if hasText {
		c.nestedBlocks(txbx, c.part, c.w)
	}
	c.w.WriteString("</span>")
	return true
}

// drawnShape reports whether the wps:wsp element n draws as a figure of
// internal/drawingml: a geometry other than a rectangle, such as a star or
// an arrow, or a fill of a gradient, a pattern or a picture.
func drawnShape(n roxmltree.Node) bool {
	sp, ok := child(n, "spPr")
	if !ok {
		return false
	}
	for e := range sp.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "prstGeom":
			if p := ooxml.Attr(e, "prst"); p != "" && p != "rect" {
				return true
			}
		case "custGeom", "gradFill", "pattFill", "blipFill":
			return true
		}
	}
	return false
}

// shapeFigure draws the wps:wsp element n in a box of w by h points with
// internal/drawingml, and returns the element of the layout object that
// holds the figure, at the top left of the box of the shape and behind its
// text, or "" when the shape draws nothing. The object is larger than the
// box by a bleed on each side, which holds the outline.
func (c *converter) shapeFigure(n roxmltree.Node, w, h float64) string {
	if !(w > 0) || !(h > 0) {
		return ""
	}
	c.objects++
	if c.objects > c.lim.MaxObjects {
		return ""
	}
	const bleed = 12.0
	obj := &sceneObject{scene: drawingml.NewScene(c.d.cfg), w: w + 2*bleed, h: h + 2*bleed}
	t := &drawingml.Tree{
		Ctx:      c.ctx,
		Config:   c.d.cfg,
		Scene:    obj.scene,
		Colors:   &drawingml.Colors{Theme: c.theme},
		Pictures: c.partPictures(c.part),
	}
	t.DrawShape(n, w, h, okage.TransformFromTranslate(bleed, bleed))
	if obj.scene.Len() == 0 {
		return ""
	}
	name := "shape" + strconv.Itoa(len(c.charts)+1)
	c.charts[name] = obj
	return `<img src="` + attrText(layout.ObjectURL(name)) + `" alt="" style="position: absolute; left: ` + pt(-bleed) +
		`; top: ` + pt(-bleed) + `; width: ` + pt(w+2*bleed) + `; height: ` + pt(h+2*bleed) + `; z-index: -1"/>`
}

// group writes a group of shapes and pictures of w by h points. Each child
// takes its place in the group from its transform.
func (c *converter) group(n roxmltree.Node, w, h float64) bool {
	if !c.enter() {
		return false
	}
	defer c.leave()
	scaleX, scaleY, offX, offY := 1.0, 1.0, 0.0, 0.0
	if pr, ok := child(n, "grpSpPr"); ok {
		if xfrm, ok := child(pr, "xfrm"); ok {
			if off, ok := child(xfrm, "chOff"); ok {
				offX, offY = emu(off, "x"), emu(off, "y")
			}
			if ext, ok := child(xfrm, "chExt"); ok {
				if cw := emu(ext, "cx"); cw > 0 {
					scaleX = w / cw
				}
				if ch := emu(ext, "cy"); ch > 0 {
					scaleY = h / ch
				}
			}
		}
	}
	c.w.WriteString(`<span class="group" style="display: inline-block; position: relative; width: ` + pt(w) + `; height: ` + pt(h) + `">`)
	drew := false
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		name := e.TagName().Name()
		if name != "wsp" && name != "pic" && name != "grpSp" && name != "wgp" {
			continue
		}
		x, y, cw, ch := 0.0, 0.0, 0.0, 0.0
		if xfrm, ok := descendant(e, "xfrm"); ok {
			if off, ok := child(xfrm, "off"); ok {
				x, y = emu(off, "x"), emu(off, "y")
			}
			if ext, ok := child(xfrm, "ext"); ok {
				cw, ch = emu(ext, "cx"), emu(ext, "cy")
			}
		}
		c.w.WriteString(`<span style="position: absolute; left: ` + pt((x-offX)*scaleX) + `; top: ` + pt((y-offY)*scaleY) + `">`)
		cw, ch = max(cw*scaleX, 0), max(ch*scaleY, 0)
		switch name {
		case "wsp":
			drew = c.shape(e, cw, ch) || drew
		case "pic":
			drew = c.picture(e, cw, ch, "") || drew
		default:
			drew = c.group(e, cw, ch) || drew
		}
		c.w.WriteString("</span>")
	}
	c.w.WriteString("</span>")
	return drew
}

// chart writes a chart of DrawingML of w by h points, as an object of the
// layout that internal/chart draws. A chart that cannot be read is logged
// and left out.
func (c *converter) chart(n roxmltree.Node, w, h float64) bool {
	r, ok := c.relationship(ooxml.Attr(n, "id"))
	if !ok || r.External {
		return false
	}
	c.objects++
	if c.objects > c.lim.MaxObjects {
		return false
	}
	buf, err := c.d.doc.ReadPart(r.Target)
	var ch *chart.Chart
	if err == nil {
		ch, err = chart.Parse(buf, chart.Options{
			Theme:      c.theme,
			Config:     c.d.cfg,
			Fonts:      fontdb.Of(c.d.cfg),
			Style:      func() []byte { return chart.StylePart(c.d.doc, r.Target, c.lim) },
			Office2007: chart.Office2007(c.ctx, c.d.doc),
			Width:      w,
			Height:     h,
		})
	}
	if err != nil {
		c.log.Warn("docx: chart left out", "part", r.Target, "err", err)
		return false
	}
	name := "chart" + strconv.Itoa(len(c.charts)+1)
	c.charts[name] = ch
	c.w.WriteString(`<img src="` + attrText(layout.ObjectURL(name)) + `" alt="" style="width: ` + pt(w) + `; height: ` + pt(h) + `"/>`)
	return true
}

// inlineDrawing converts a wp:inline element.
func (c *converter) inlineDrawing(n roxmltree.Node) {
	w, h := extent(n)
	g, ok := child(n, "graphic")
	if !ok {
		return
	}
	rot := pictureRotation(g)
	top, right, bottom, left := effectExtent(n)
	if rot == 0 && (!isPicture(g) || top == 0 && right == 0 && bottom == 0 && left == 0) {
		c.graphic(g, w, h, docAlt(n))
		return
	}
	// wp:effectExtent gives the room that the effects of the picture,
	// such as a shadow, take around it in the line. Word puts the picture
	// 6 points to the right and 12 points lower for an effectExtent of 6
	// points at the left and 12 at the top, and the line is 36 points
	// higher for 12 points at the top and 24 at the bottom, as the c141
	// probe of round 25 shows. A turned picture keeps its box, and the
	// room holds its turned corners
	// (libreoffice/docx/tdf143475-rotated-word2007image-inline.docx).
	// Word gives no room to the effectExtent of 9 points of the group of
	// shapes of libreoffice/docx/tdf147485-forcepoint.docx, which has no
	// effects, so only a picture takes it.
	var s css
	s.set("display", "inline-block")
	s.set("line-height", "0")
	// The bottom of the room is on the baseline, as the bottom of a
	// picture: an inline block that is not visible outside has its
	// baseline at the bottom of its margin.
	s.set("overflow", "hidden")
	s.set("margin", pt(top)+" "+pt(right)+" "+pt(bottom)+" "+pt(left))
	if rot != 0 {
		s.set("transform", "rotate("+num(rot)+"deg)")
	}
	c.w.WriteString(`<span class="eff" style="` + attrText(s.String()) + `">`)
	c.graphic(g, w, h, docAlt(n))
	c.w.WriteString("</span>")
}

// pictureRotation returns the angle in degrees by which the a:xfrm of the
// picture of a:graphic g turns it, or 0.
func pictureRotation(g roxmltree.Node) float64 {
	data, ok := child(g, "graphicData")
	if !ok {
		return 0
	}
	pic, ok := child(data, "pic")
	if !ok {
		return 0
	}
	sp, ok := child(pic, "spPr")
	if !ok {
		return 0
	}
	xfrm, ok := child(sp, "xfrm")
	if !ok {
		return 0
	}
	rot := math.Mod(number(ooxml.Attr(xfrm, "rot"), 0)/60000, 360)
	if rot != rot {
		return 0
	}
	return rot
}

// isPicture reports whether the a:graphic g holds a picture (pic:pic).
func isPicture(g roxmltree.Node) bool {
	data, ok := child(g, "graphicData")
	if !ok {
		return false
	}
	_, ok = child(data, "pic")
	return ok
}

// docAlt returns the description of a drawing, for the alternate text of
// its image.
func docAlt(n roxmltree.Node) string {
	if pr, ok := child(n, "docPr"); ok {
		if d := ooxml.Attr(pr, "descr"); d != "" {
			return d
		}
		return ooxml.Attr(pr, "name")
	}
	return ""
}

// position is the position of an anchored drawing on one axis.
type position struct {
	relative, align string
	offset          float64
	set             bool
}

// readPosition reads wp:positionH or wp:positionV.
func readPosition(n roxmltree.Node) position {
	p := position{relative: ooxml.Attr(n, "relativeFrom")}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "align":
			s, _ := e.Text()
			p.align = strings.TrimSpace(s)
		case "posOffset":
			s, _ := e.Text()
			p.offset = min(max(number(s, 0)/emuPerPoint, -maxDrawingSize), maxDrawingSize)
			p.set = true
		}
	}
	return p
}

// floatPosition returns the value of -ivy-float-position of a drawing at y
// points from the top of the margin or of the page, as relative says, or at
// the alignment align (D60). It returns "" for a drawing at its paragraph
// or at its line. The package puts inside at the top and outside at the
// bottom, which is not measured.
func floatPosition(relative, align string, y float64) string {
	area := ""
	switch relative {
	case "page":
		area = "page "
	case "margin":
		area = "margin "
	default:
		return ""
	}
	switch align {
	case "top", "inside":
		return area + "top"
	case "center":
		return area + "center"
	case "bottom", "outside":
		return area + "bottom"
	}
	return area + pt(y)
}

// position returns floatPosition of a drawing, a frame or a table in the
// body. Word measures a position from the margin from the top margin of
// the section, also when a tall header moves the text below it, as in
// libreoffice/doc/tdf96277.doc, so such a position is from the page. In a
// header or a footer, the position stays from the margin box.
func (c *converter) position(relative, align string, y float64) string {
	switch align {
	case "top", "inside", "center", "bottom", "outside":
	default:
		if top := c.sections[c.section].top; relative == "margin" && c.margin == "" && top > 0 {
			return floatPosition("page", "", y+top)
		}
	}
	return floatPosition(relative, align, y)
}

// pageFloatCSS sets the declarations of a table or a frame of the width w at
// x points in a column of colWidth points, which floats at position, with
// the distances dist from the text at the top, the right, the bottom and
// the left (D60). It floats to the side of the column where it is. When it
// leaves less than half an inch of the column beside it, or when wrap is
// false, it floats at the left with a margin to the right side of the
// column, so that no line fits beside it.
func pageFloatCSS(s *css, x, w, colWidth float64, dist [4]float64, wrap bool, position string) {
	x = min(max(x, -maxDrawingSize), maxDrawingSize)
	rest := colWidth - x - w
	switch {
	case !wrap || max(x, rest) < 36 || colWidth-w < 36:
		s.set("float", "left")
		s.set("margin", pt(dist[0])+" "+pt(max(rest, 0))+" "+pt(dist[2])+" "+pt(x))
	case x+w/2 > colWidth/2:
		s.set("float", "right")
		s.set("margin", pt(dist[0])+" "+pt(rest)+" "+pt(dist[2])+" "+pt(dist[3]))
	default:
		s.set("float", "left")
		s.set("margin", pt(dist[0])+" "+pt(dist[1])+" "+pt(dist[2])+" "+pt(x))
	}
	s.set("-ivy-float-position", position)
}

// anchorX returns the place in points from the left of the column of a
// table or a frame of the width w at x points from the column, the margin
// or the page, as anchor says, or at the alignment align, in a column of
// colWidth points of the section sec.
func anchorX(anchor, align string, x, w, colWidth float64, sec *section) float64 {
	if anchor == "page" {
		x -= sec.left + sec.gutter
	}
	switch align {
	case "left", "inside":
		x = 0
	case "center":
		x = (colWidth - w) / 2
	case "right", "outside":
		x = colWidth - w
	}
	return x
}

// anchorDrawing converts a wp:anchor element. A drawing that text wraps
// around floats to the side of the column where it is. A drawing that text
// does not wrap is placed on the page. A drawing above and below text is a
// block. A drawing with text around it or above and below it, at a
// position from the margin or from the page, floats at that position, also
// in a column (D60). A drawing above and below text then has a margin to
// the right side of the column, so that no line fits beside it. Such a
// drawing with allowOverlap off moves down below the floats of the page
// that it covers. A drawing above its line or its paragraph floats there,
// but not above the top of the page area, as in Word, and the text before
// its paragraph on the page wraps around it
// (tdf153613-anchored-after-pg-break.docx of LibreOffice). In a table
// cell, only a drawing with layoutInCell does so, and not above the top of
// the cell.
// The text wraps around a drawing on the sides of its wrapText, so that
// the text is on both sides of a drawing in the middle of the column (D63).
func (c *converter) anchorDrawing(n roxmltree.Node) {
	w, h := c.relativeSize(n)
	g, ok := child(n, "graphic")
	if !ok {
		return
	}
	var ph, pv position
	wrap, wrapText, polygon := "wrapNone", "", ""
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch name := e.TagName().Name(); name {
		case "positionH":
			ph = readPosition(e)
		case "positionV":
			pv = readPosition(e)
		case "AlternateContent":
			// A place in percent of wp14:pctPosHOffset is in an
			// mc:Choice, and its mc:Fallback holds the same place in
			// EMU, which Word writes (poi/docx/60316.docx).
			if fb, ok := child(e, "Fallback"); ok {
				if p, ok := child(fb, "positionH"); ok {
					ph = readPosition(p)
				}
				if p, ok := child(fb, "positionV"); ok {
					pv = readPosition(p)
				}
			}
		case "wrapNone", "wrapSquare", "wrapTight", "wrapThrough", "wrapTopAndBottom":
			wrap, wrapText = name, ooxml.Attr(e, "wrapText")
			if name == "wrapTight" || name == "wrapThrough" {
				polygon = wrapPolygon(e, w, h)
			}
		}
	}
	sec := c.sections[c.section]
	colWidth := sec.columnWidth()
	x := ph.offset
	switch ph.relative {
	case "page":
		x -= sec.left + sec.gutter
	case "leftMargin", "insideMargin":
		x -= sec.left
	}
	// an alignment is within the area that relativeFrom names: the page,
	// one of its margins, or the column, from the left of the column
	base, span := 0.0, colWidth
	switch ph.relative {
	case "page":
		base, span = -(sec.left + sec.gutter), sec.width
	case "leftMargin", "insideMargin":
		base, span = -(sec.left + sec.gutter), sec.left+sec.gutter
	case "rightMargin", "outsideMargin":
		base, span = sec.width-sec.left-sec.gutter-sec.right, sec.right
	}
	switch ph.align {
	case "left", "inside":
		x = base
	case "right", "outside":
		x = base + span - w
	case "center":
		x = base + (span-w)/2
	}
	distL, distR := emu(n, "distL"), emu(n, "distR")
	distT, distB := emu(n, "distT"), emu(n, "distB")
	effT, effR, effB, effL := effectExtent(n)
	if (wrap == "wrapSquare" || wrap == "wrapTight" || wrap == "wrapThrough") && sec.cols <= 1 && !anchoredInCell(n) &&
		ph.relative != "column" && ph.relative != "character" && (x+w+effR+distR <= 0 || x-effL-distL >= colWidth) {
		// A drawing that the text wraps around, at a place from the page
		// or a margin in the margin beside the column, does not reach the
		// lines, and Word keeps the width of the column for them (the
		// contact details of poi/docx/60316.docx). Such a drawing is
		// placed as one without wrap. Word moves a drawing at a place
		// from the column into the column (page 9 of
		// poi/docx/drawing.docx).
		wrap = "wrapNone"
	}
	// The text wraps around the border box of a float of -ivy-wrap-flow,
	// so the effects of a drawing that the text wraps around, such as a
	// shadow, are its padding. Word keeps the picture at its place, and
	// the text wraps around the effects, as the c141 probe of round 25
	// shows. A wrap polygon is around the picture, and a drawing at an
	// alignment keeps the effects at the top and the bottom out of its
	// box.
	var padT, padR, padB, padL float64
	if (wrap == "wrapSquare" || wrap == "wrapTight" || wrap == "wrapThrough") && polygon == "" {
		padR, padL = effR, effL
		if pv.align == "" {
			padT, padB = effT, effB
		}
	}
	// Word measures a place from the paragraph from the top of the
	// paragraph, above its spacing before, as the c183 probe of round 31
	// shows for a drawing and a VML shape. The layout puts the spacing
	// before in the margin of the block, so paraOffset is the place from
	// the top of the lines of the paragraph.
	paraOffset := pv.offset
	if pv.relative == "paragraph" {
		paraOffset -= c.paraBefore
	}
	position := ""
	if c.margin == "" {
		position = c.position(pv.relative, pv.align, pv.offset-padT)
		// A drawing with wrapTopAndBottom lower in its paragraph keeps the
		// lines of the paragraph that fit above it there, as the c141
		// probe of round 25 shows. A drawing above the top of the lines
		// of its paragraph, also one in the spacing before, floats from
		// the top of the paragraph.
		if (paraOffset < 0 || pv.offset > 0 && wrap == "wrapTopAndBottom") && pv.align == "" && wrap != "wrapNone" {
			switch v := ooxml.Attr(n, "layoutInCell"); {
			case anchoredInCell(n) && v != "1" && v != "true":
			case pv.relative == "line":
				position = "line " + pt(pv.offset-padT)
			case pv.relative == "paragraph":
				// Word measures the place from the top of the
				// paragraph, above its spacing before, which the
				// layout puts in the margin of the block
				// (libreoffice/docx/tdf97090.docx).
				position = "block " + pt(pv.offset-c.paraBefore-padT)
			}
		}
	}
	overlap := ooxml.Attr(n, "allowOverlap")
	avoid := position != "" && (overlap == "0" || overlap == "false")
	if c.margin != "" {
		// a drawing of a header or a footer has its place on the page,
		// whatever its wrap: the text of the header does not move it
		// (tdf124600b.docx of LibreOffice)
		c.marginDrawing(g, w, h, x, pv, docAlt(n))
		return
	}
	var s css
	switch {
	case wrap == "wrapTopAndBottom" && position != "":
		s.set("float", "left")
		s.set("margin-left", pt(x))
		s.set("margin-right", pt(max(colWidth-x-w, 0)))
		// The effects of the drawing and its distances from the text
		// are in the margin of the float, which the text does not enter.
		// The place of the float is the top of the picture.
		s.set("margin-top", pt(distT+effT))
		s.set("margin-bottom", pt(distB+effB))
		s.set("-ivy-float-position", position)
		if avoid {
			s.set("-ivy-float-overlap", "avoid")
		}
	case wrap == "wrapSquare" || wrap == "wrapTight" || wrap == "wrapThrough":
		c.floatSeq = c.paraSeq
		// The effects of the drawing, such as a shadow, are part of the
		// box that the text wraps around.
		if x+w/2 > colWidth/2 && !crossesColumn(sec, x, w) {
			s.set("float", "right")
			// Word moves a drawing that goes out of the page at the right
			// to the left until it ends at the edge of the page, and the
			// layout cuts it at the edge of the page
			s.set("margin-right", pt(max(colWidth-x-w-effR, rightRoom(sec))+effR-padR))
			s.set("margin-left", pt(distL+effL-padL))
		} else {
			s.set("float", "left")
			// Word moves a drawing at a place left of the column until
			// its effects start at the column. A drawing at a place in the
			// column stays there, and its effects can pass the left of the
			// column, as the c141 probe of round 25 shows.
			left := x
			if x < 0 {
				left = max(x-effL, 0) + effL
			}
			s.set("margin-left", pt(left-padL))
			s.set("margin-right", pt(distR+effR-padR))
		}
		s.set("margin-bottom", pt(distB+effB-padB))
		if padT != 0 || padR != 0 || padB != 0 || padL != 0 {
			s.set("padding", pt(padT)+" "+pt(padR)+" "+pt(padB)+" "+pt(padL))
		}
		switch {
		case position != "":
			s.set("margin-top", pt(distT))
			s.set("-ivy-float-position", position)
			if avoid {
				s.set("-ivy-float-overlap", "avoid")
			}
		case (pv.relative == "paragraph" || pv.relative == "line") && paraOffset > 0:
			s.set("margin-top", pt(paraOffset-padT))
		case padT != 0:
			s.set("margin-top", pt(-padT))
		}
		s.set("-ivy-wrap-flow", wrapFlow(wrapText)+" "+pt(max(distL, distR)))
		if polygon != "" {
			s.set("-ivy-wrap-shape", polygon+c.wrapShapeLine())
		}
	case wrap == "wrapTopAndBottom":
		// Word puts the picture at its place from the paragraph, and the
		// text that its distance and its effects at the top cover moves
		// below it. The text below starts after the distance and the
		// effects at the bottom, as the c141 probe of round 25 shows. The
		// layout keeps the lines before the block, so the block starts at
		// the picture.
		s.set("display", "block")
		s.set("margin-left", pt(max(x, 0)))
		if (pv.relative == "paragraph" || pv.relative == "line") && pv.offset > 0 {
			s.set("margin-top", pt(pv.offset))
		}
		s.set("margin-bottom", pt(distB+effB))
	default:
		if c.margin != "" {
			c.marginDrawing(g, w, h, x, pv, docAlt(n))
			return
		}
		s.set("position", "absolute")
		inCell := anchoredInCell(n) && (ooxml.Attr(n, "layoutInCell") == "1" || ooxml.Attr(n, "layoutInCell") == "true")
		if (sec.cols > 1 || inCell) && ph.relative == "column" && pv.relative != "line" {
			// The containing block of the box is the page area, and not
			// the column or the cell of its paragraph. So the box starts
			// at the start of the lines of its paragraph, on the top of
			// the paragraph, and its margin moves it from the column or
			// the cell (tdf104061-table-section-columns.docx of
			// LibreOffice).
			s.set("margin-left", pt(x-c.paraLeft))
			s.set("-ivy-static-top", "block")
		} else {
			s.set("left", pt(x))
		}
		switch pv.relative {
		case "page":
			s.set("top", pt(pv.offset-sec.top))
		case "margin", "topMargin":
			s.set("top", pt(pv.offset))
		default:
			if paraOffset != 0 {
				s.set("margin-top", pt(paraOffset))
			}
		}
		if v := ooxml.Attr(n, "behindDoc"); v == "1" || v == "true" {
			s.set("z-index", "-1")
		}
	}
	s.set("width", pt(w))
	// The exact line height of the paragraph of the anchor holds only its
	// lines. The box of the drawing keeps its own height, which the text
	// wraps around.
	s.set("-ivy-line-rule", "auto")
	if data, ok := descendant(g, "graphicData"); ok {
		if _, ok := child(data, "pic"); ok {
			// The box of a picture is the picture, as in Word, and not a
			// line of the font of its paragraph that holds it.
			s.set("line-height", "0")
		}
	}
	// The first line of the box does not take the indent of the first
	// line of its paragraph, which CSS inherits.
	s.set("text-indent", "0")
	c.w.WriteString(`<span style="` + attrText(s.String()) + `">`)
	c.graphic(g, w, h, docAlt(n))
	c.w.WriteString("</span>")
}

// effectExtent returns the space that wp:effectExtent of the wp:anchor or
// wp:inline element n adds to the top, the right, the bottom and the left
// of a drawing for its effects, such as a shadow, in points. On page 9 of
// poi/docx/drawing.docx, a picture has 1.5 points of effects on its left.
// Word draws it 1.5 points from the left of its column, and the text
// beside it starts 1.5 points further right.
func effectExtent(n roxmltree.Node) (top, right, bottom, left float64) {
	e, ok := child(n, "effectExtent")
	if !ok {
		return 0, 0, 0, 0
	}
	side := func(name string) float64 {
		return min(max(emu(e, name), 0), maxDrawingSize)
	}
	return side("t"), side("r"), side("b"), side("l")
}

// anchoredInCell reports whether the paragraph of the drawing n is in a
// cell of a table.
func anchoredInCell(n roxmltree.Node) bool {
	for p, ok := n.ParentElement(); ok; p, ok = p.ParentElement() {
		if p.TagName().Name() == "p" {
			return inCell(p)
		}
	}
	return false
}

// maxWrapPoints is the largest number of points of a wrap polygon that
// the layout takes.
const maxWrapPoints = 1024

// wrapPolygon returns the value of -ivy-wrap-shape for the wp:wrapPolygon
// of the wrap element n of a drawing of w by h points, or "" when it has
// none (D63). Word writes the points of the polygon in a square of 21600
// by 21600 over the extent of the drawing, and not in EMU. Word wraps the
// text of a tight or through wrap around the polygon.
func wrapPolygon(n roxmltree.Node, w, h float64) string {
	poly, ok := child(n, "wrapPolygon")
	if !ok {
		return ""
	}
	var xy []float64
	for e := range poly.Children() {
		if !e.IsElement() {
			continue
		}
		if name := e.TagName().Name(); name == "start" || name == "lineTo" {
			xy = append(xy, number(ooxml.Attr(e, "x"), 0), number(ooxml.Attr(e, "y"), 0))
		}
		if len(xy) > 2*maxWrapPoints {
			return ""
		}
	}
	return polygonShape(xy, w, h)
}

// polygonShape returns the value of -ivy-wrap-shape for the points xy, x
// and y pairs in a square of 21600 by 21600 over a drawing of w by h
// points, or "" for fewer than 3 points or more than maxWrapPoints.
func polygonShape(xy []float64, w, h float64) string {
	if len(xy) < 6 || len(xy) > 2*maxWrapPoints {
		return ""
	}
	parts := make([]string, 0, len(xy)/2)
	for i := 0; i+1 < len(xy); i += 2 {
		x := min(max(xy[i], -1e6), 1e6) * w / 21600
		y := min(max(xy[i+1], -1e6), 1e6) * h / 21600
		parts = append(parts, pt(x)+" "+pt(y))
	}
	return "polygon(" + strings.Join(parts, ", ") + ")"
}

// polygonPercent returns the value of -ivy-wrap-shape for the points xy,
// x and y pairs in a square of 21600 by 21600 over a drawing, as
// percentages of its box, or "" for fewer than 3 points or more than
// maxWrapPoints.
func polygonPercent(xy []float64) string {
	if len(xy) < 6 || len(xy) > 2*maxWrapPoints {
		return ""
	}
	parts := make([]string, 0, len(xy)/2)
	for i := 0; i+1 < len(xy); i += 2 {
		x := min(max(xy[i], -1e6), 1e6) / 216
		y := min(max(xy[i+1], -1e6), 1e6) / 216
		parts = append(parts, num(x)+"% "+num(y)+"%")
	}
	return "polygon(" + strings.Join(parts, ", ") + ")"
}

// rightRoom returns the smallest right margin of a drawing that floats at
// the right of its column: minus the margin of the page at the right, so
// that the drawing ends at most at the edge of the page, in a section of
// one column. A section with columns keeps the drawing in its column.
func rightRoom(sec *section) float64 {
	if sec.cols > 1 {
		return 0
	}
	return -max(sec.right, 0)
}

// crossesColumn reports whether a drawing of the width w at x points from
// the left of its column crosses the right side of the column, in a
// section with columns. Such a drawing floats at the left of the column,
// with a margin that gives its place, so that its border box keeps its
// place on the page. The lines of the later columns avoid it as the lines
// of its column do (D60, D63).
func crossesColumn(sec *section, x, w float64) bool {
	return sec.cols > 1 && x+w > sec.columnWidth()
}

// wrapFlow returns the keyword of -ivy-wrap-flow for the side of the text
// around a drawing: the wrapText of wp:wrapSquare, wp:wrapTight and
// wp:wrapThrough, or the side of the w10:wrap of a VML shape (D63).
func wrapFlow(side string) string {
	switch side {
	case "left":
		return "start"
	case "right":
		return "end"
	case "largest":
		return "maximum"
	}
	return "both"
}

// vmlLength returns a length of the style of a VML shape, such as "72pt"
// or "1in", in points.
func vmlLength(s string) float64 {
	s = strings.TrimSpace(s)
	for _, u := range [...]struct {
		suffix string
		scale  float64
	}{{"pt", 1}, {"in", 72}, {"cm", 72 / 2.54}, {"mm", 7.2 / 2.54}, {"px", 0.75}, {"pc", 12}} {
		if rest, ok := strings.CutSuffix(s, u.suffix); ok {
			v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
			if err != nil || v != v {
				return 0
			}
			return min(max(v*u.scale, 0), maxDrawingSize)
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v != v {
		return 0
	}
	// A length without a unit is in EMU in VML.
	return min(max(v/emuPerPoint, 0), maxDrawingSize)
}

// pageTop returns the top of a drawing of a header or a footer in the box
// of its floats, from its top y on the page area. The box of a header is
// at the distance of the header from the top of the paper, and the box of
// a footer at the distance of the footer from the bottom.
func (c *converter) pageTop(y float64) float64 {
	sec := c.sections[c.section]
	if c.margin == "footer" {
		return y + sec.top - (sec.height - sec.footer)
	}
	return y + sec.top - sec.header
}

// marginDrawing writes a drawing of a header or a footer that does not take
// part in the flow of the text, such as a picture watermark, at its place on
// the page. x is its place in the column, from its wp:positionH.
func (c *converter) marginDrawing(g roxmltree.Node, w, h, x float64, pv position, alt string) {
	sec := c.sections[c.section]
	areaH := sec.height - sec.top - sec.bottom
	// the frame that the position is from, from the top of the page area
	top, height := 0.0, areaH
	switch pv.relative {
	case "page":
		top, height = -sec.top, sec.height
	case "margin":
	case "topMargin":
		top, height = -sec.top, sec.top
	case "bottomMargin":
		top, height = areaH, sec.bottom
	default:
		top = c.paragraphTop()
	}
	y := top + pv.offset
	switch pv.align {
	case "top":
		y = top
	case "bottom":
		y = top + height - h
	case "center":
		y = top + (height-h)/2
	}
	var s css
	s.set("position", "absolute")
	s.set("left", pt(x))
	s.set("top", pt(c.pageTop(y)))
	s.set("width", pt(w))
	// Word draws the drawings of a header behind the text of the page
	s.set("z-index", "-1")
	w0 := c.w
	c.w = &c.floats
	defer func() { c.w = w0 }()
	c.w.WriteString(`<div style="` + attrText(s.String()) + `">`)
	c.graphic(g, w, h, alt)
	c.w.WriteString("</div>")
}

// paragraphTop returns the top of the current paragraph of a header or a
// footer on the page area. A drawing that a paragraph places takes it as
// its origin. The top of a header is at the distance of the header from the
// top of the paper, and the bottom of a footer at the distance of the footer
// from the bottom, with the estimate of its height above it.
func (c *converter) paragraphTop() float64 {
	sec := c.sections[c.section]
	if c.margin == "footer" {
		return sec.height - sec.footer - c.hf.height + c.hfTop - sec.top
	}
	return sec.header + c.hfTop - sec.top
}

// vmlStyle returns the declarations of the style of a VML shape, with
// lower case names.
func vmlStyle(n roxmltree.Node) map[string]string {
	m := map[string]string{}
	for decl := range strings.SplitSeq(ooxml.Attr(n, "style"), ";") {
		k, v, ok := strings.Cut(decl, ":")
		if ok && len(m) < 64 {
			m[strings.TrimSpace(strings.ToLower(k))] = strings.TrimSpace(v)
		}
	}
	return m
}

// vmlFraction parses a fraction of VML, such as "0.5" or "19661f", which
// is 19661/65536.
func vmlFraction(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	div := 1.0
	if rest, ok := strings.CutSuffix(s, "f"); ok {
		s, div = rest, 65536
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v != v || v < -1e9 || v > 1e9 {
		return 0, false
	}
	return v / div, true
}

// marginPict writes a VML shape of a header or a footer whose position is
// absolute, such as a picture watermark, at its place on the page. It
// returns false for a shape that flows with the text.
func (c *converter) marginPict(shape roxmltree.Node, src string, w, h, opacity float64) bool {
	st := vmlStyle(shape)
	if st["position"] != "absolute" || w <= 0 || h <= 0 {
		return false
	}
	sec := c.sections[c.section]
	areaW := sec.width - sec.left - sec.right - sec.gutter
	areaH := sec.height - sec.top - sec.bottom
	x, y := vmlLength(st["margin-left"]), vmlLength(st["margin-top"])
	if v := strings.TrimSpace(st["margin-left"]); strings.HasPrefix(v, "-") {
		x = -vmlLength(v[1:])
	}
	if v := strings.TrimSpace(st["margin-top"]); strings.HasPrefix(v, "-") {
		y = -vmlLength(v[1:])
	}
	switch st["mso-position-horizontal-relative"] {
	case "page":
		x -= sec.left + sec.gutter
	case "left-margin-area", "inner-margin-area":
		x -= sec.left
	}
	switch st["mso-position-horizontal"] {
	case "left", "inside":
		x = 0
	case "right", "outside":
		x = areaW - w
	case "center":
		x = (areaW - w) / 2
	}
	switch st["mso-position-vertical-relative"] {
	case "page":
		y -= sec.top
	case "margin", "top-margin-area":
	default:
		y += c.paragraphTop()
	}
	switch st["mso-position-vertical"] {
	case "top":
		y = 0
	case "bottom":
		y = areaH - h
	case "center":
		y = (areaH - h) / 2
	}
	var s css
	s.set("position", "absolute")
	s.set("left", pt(x))
	s.set("top", pt(c.pageTop(y)))
	s.set("width", pt(w))
	s.set("height", pt(h))
	s.set("z-index", "-1")
	if opacity < 1 {
		s.set("opacity", strconv.FormatFloat(opacity, 'f', 3, 64))
	}
	c.floats.WriteString(`<img src="` + attrText(src) + `" alt="" style="` + attrText(s.String()) + `"/>`)
	return true
}

// washout returns the opacity of a picture of VML with the gain and the
// black level of its v:imagedata, for a picture whose colors cannot change,
// such as a metafile. Word washes a watermark out with a gain g and a black
// level of (1-g)/2, which draws the picture about as with an opacity of g
// over white.
func washout(d roxmltree.Node) float64 {
	g, ok := vmlFraction(ooxml.Attr(d, "gain"))
	if !ok || !(g > 0 && g < 1) {
		return 1
	}
	if b, ok := vmlFraction(ooxml.Attr(d, "blacklevel")); !ok || b <= 0 {
		return 1
	}
	return max(g, 0.05)
}

// pict converts a w:pict or a w:object element, which hold shapes of VML:
// an image of v:imagedata or the text of v:textbox.
func (c *converter) pict(n roxmltree.Node) {
	// Word draws each shape of a w:pict, as the three shapes of one
	// w:pict of the c141 probe of round 25 show.
	drawn := false
	for e := range n.Children() {
		if e.IsElement() && (c.horizontalRule(e) || c.vmlBox(e) || c.margin == "" && c.vmlGroup(e)) {
			drawn = true
		}
	}
	if drawn {
		return
	}
	for d := range n.Descendants() {
		if !d.IsElement() {
			continue
		}
		switch d.TagName().Name() {
		case "imagedata":
			r, ok := c.relationship(ooxml.Attr(d, "id"))
			if !ok || r.External {
				continue
			}
			src, done := c.imageFile(r.Target, vmlRecolor(d))
			if src == "" {
				continue
			}
			w, h := vmlSize(d)
			opacity := 1.0
			if !done {
				// a picture whose colors cannot change, such as a
				// metafile, washes out with an opacity
				opacity = washout(d)
			}
			if c.margin != "" {
				if shape, ok := d.Parent(); ok && c.marginPict(shape, src, w, h, opacity) {
					return
				}
			}
			var s css
			if w > 0 && h > 0 {
				s.set("width", pt(w))
				s.set("height", pt(h))
			}
			if opacity < 1 {
				s.set("opacity", strconv.FormatFloat(opacity, 'f', 3, 64))
			}
			c.w.WriteString(`<img src="` + attrText(src) + `" alt="" style="` + attrText(s.String()) + `"/>`)
			return
		case "txbxContent":
			w, _ := vmlSize(d)
			var s css
			s.set("display", "inline-block")
			s.set("vertical-align", "top")
			if w > 0 {
				s.set("width", pt(w))
			}
			c.w.WriteString(`<span style="` + attrText(s.String()) + `">`)
			c.nestedBlocks(d, c.part, c.w)
			c.w.WriteString("</span>")
			return
		}
	}
}

// vmlSize returns the size of the VML shape that holds n, from its style.
func vmlSize(n roxmltree.Node) (float64, float64) {
	for a := range n.Ancestors() {
		if !a.IsElement() {
			continue
		}
		style := ooxml.Attr(a, "style")
		if style == "" {
			continue
		}
		var w, h float64
		for decl := range strings.SplitSeq(style, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			switch strings.TrimSpace(strings.ToLower(k)) {
			case "width":
				w = vmlLength(v)
			case "height":
				h = vmlLength(v)
			}
		}
		if w > 0 || h > 0 {
			return w, h
		}
	}
	return 0, 0
}
