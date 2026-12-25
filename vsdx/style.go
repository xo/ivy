package vsdx

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage"

	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
)

// themed is the value of a cell that the theme gives ([MS-VSDX] 2.2.5.4.3).
const themed = "Themed"

// quickStyle holds the cells of the section Theme Properties of a shape,
// which pick the colors and the styles of the theme.
type quickStyle struct {
	lineColor, fillColor, shadowColor, fontColor              int
	lineMatrix, fillMatrix, effectsMatrix, fontMatrix, styleT int
	// variation is the cell QuickStyleVariation, whose bits change the
	// themed colors of the text, the line and the fill to contrast with
	// the background of the theme.
	variation int
	// connector reports a shape that takes the styles of the connectors.
	connector bool
}

// quick returns the theme properties of the shape.
func (b *builder) quick(s *shape) quickStyle {
	n := func(name string) int {
		return int(b.num(s, name, 100))
	}
	q := quickStyle{
		lineColor:     n("QuickStyleLineColor"),
		fillColor:     n("QuickStyleFillColor"),
		shadowColor:   n("QuickStyleShadowColor"),
		fontColor:     n("QuickStyleFontColor"),
		lineMatrix:    n("QuickStyleLineMatrix"),
		fillMatrix:    n("QuickStyleFillMatrix"),
		effectsMatrix: n("QuickStyleEffectsMatrix"),
		fontMatrix:    n("QuickStyleFontMatrix"),
		styleT:        int(b.num(s, "QuickStyleType", 0)),
		variation:     int(b.num(s, "QuickStyleVariation", 0)),
	}
	obj := int(b.num(s, "ObjType", 0))
	_, oneD := b.value(s, "BeginX")
	q.connector = obj&2 != 0 || oneD && obj&1 == 0
	return q
}

// themeColor returns the color of the theme with the index of a cell such
// as QuickStyleLineColor.
func (b *builder) themeColor(idx int) drawingml.RGBA {
	return b.theme.color(idx, b.variantColor)
}

// color reads the value of a cell of a color: "#RRGGBB", an index of the
// color table, or RGB(r, g, b). It returns false for "Themed" and for
// any other value.
func (b *builder) color(v string) (drawingml.RGBA, bool) {
	v = strings.TrimSpace(v)
	if v == "" || v == themed {
		return drawingml.RGBA{}, false
	}
	if strings.HasPrefix(v, "#") {
		c, ok := drawingml.ParseHex(v)
		return drawingml.RGBAFrom(c), ok
	}
	if args, ok := funcArgs(v, "RGB"); ok && len(args) == 3 {
		return drawingml.RGBA{R: args[0] / 255, G: args[1] / 255, B: args[2] / 255, A: 1}, true
	}
	if args, ok := funcArgs(v, "RGBA"); ok && len(args) == 4 {
		return drawingml.RGBA{R: args[0] / 255, G: args[1] / 255, B: args[2] / 255, A: 1 - args[3]/255}, true
	}
	if i, err := strconv.Atoi(v); err == nil {
		if c, ok := b.dr.colors[i]; ok {
			return c, true
		}
		return drawingml.Black, true
	}
	return drawingml.RGBA{}, false
}

// cellColor returns the color of the cell of the shape with the name, with
// the transparency of the cell trans. A themed color comes from theme,
// which returns false when the theme does not give it.
func (b *builder) cellColor(s *shape, name, trans string, theme func() (drawingml.RGBA, bool)) (drawingml.RGBA, bool) {
	v, _ := b.value(s, name)
	c, ok := b.color(v)
	if !ok {
		if v != themed || theme == nil {
			if v == "" {
				return drawingml.RGBA{}, false
			}
			return drawingml.Black, true
		}
		if c, ok = theme(); !ok {
			return drawingml.RGBA{}, false
		}
		if tv, _ := b.value(s, trans); tv == themed {
			return c, true
		}
	}
	if t := b.num(s, trans, 0); t > 0 {
		c = c.WithAlpha(1 - min(t, 1))
	}
	return c, true
}

// The bits of QuickStyleVariation that change a themed color, as the cell
// QuickStyleVariation of [MS-VSDX] says.
const (
	variationText = 0x2
	variationLine = 0x4
	variationFill = 0x8
)

// background returns the background color of the theme. A theme without
// vt:bkgnd gives its color lt1, and no theme gives white.
func (t *theme) background() drawingml.RGBA {
	switch {
	case t == nil:
		return drawingml.White
	case t.hasBkgnd:
		return t.bkgnd
	}
	return t.color(1, 0)
}

// luminance returns the luminance of c in the HSL color space, from 0 to 1.
func luminance(c drawingml.RGBA) float64 {
	return (max(c.R, c.G, c.B) + min(c.R, c.G, c.B)) / 2
}

// contrast returns the themed color c of a shape whose QuickStyleVariation
// asks for a color that shows on the background of the theme. If the
// luminance of c differs from that of the background by less than 16.66%,
// a dark background gives white. A light background gives the color of c
// and alts whose luminance is the farthest from that of the background.
func (b *builder) contrast(c drawingml.RGBA, alts ...drawingml.RGBA) drawingml.RGBA {
	bg := luminance(b.theme.background())
	if math.Abs(luminance(c)-bg) >= 0.1666 {
		return c
	}
	best := drawingml.White
	if bg > 0.7292 {
		best = c
		for _, a := range alts {
			if math.Abs(luminance(a)-bg) > math.Abs(luminance(best)-bg) {
				best = a
			}
		}
	}
	best.A = c.A
	return best
}

// themeColors returns the colors of the fill and of the line of the theme
// for the shape, which contrast picks from.
func (b *builder) themeColors(q quickStyle) (fill, line drawingml.RGBA) {
	fill, line = drawingml.White, drawingml.Black
	if p, ok := b.themeFill(q); ok {
		fill = p.Mean()
	}
	if l, _, ok := b.themeLine(q); ok {
		line = l.Paint.Mean()
	}
	return fill, line
}

// themeFill returns the fill of the theme for the shape, with the color of
// QuickStyleFillColor in place of phClr.
func (b *builder) themeFill(q quickStyle) (drawingml.Paint, bool) {
	if b.theme == nil {
		return drawingml.Paint{}, false
	}
	idx := b.theme.styleIndexes(q, b.variantStyle)
	list := b.theme.fills
	if q.connector && len(b.theme.connFills) > 0 {
		list = b.theme.connFills
	}
	n, ok := pick(list, idx.fill)
	if !ok {
		return drawingml.Paint{}, false
	}
	return b.colors.WithPlaceholder(b.themeColor(q.fillColor)).PaintOf(n, nil)
}

// themeLine returns the line of the theme for the shape, and its extra
// properties, with the color of QuickStyleLineColor in place of phClr.
func (b *builder) themeLine(q quickStyle) (drawingml.Line, lineEx, bool) {
	if b.theme == nil {
		return drawingml.Line{}, lineEx{}, false
	}
	idx := b.theme.styleIndexes(q, b.variantStyle)
	list, exs := b.theme.lines, b.theme.lineEx
	if q.connector && len(b.theme.connLines) > 0 {
		list, exs = b.theme.connLines, b.theme.connLineEx
	}
	n, ok := pick(list, idx.line)
	if !ok {
		return drawingml.Line{}, lineEx{}, false
	}
	ex, ok := pick(exs, idx.line)
	if !ok {
		ex = lineEx{beginSize: 2, endSize: 2, pattern: 1}
	}
	l := b.colors.WithPlaceholder(b.themeColor(q.lineColor)).ParseLine(n, drawingml.DefaultLine(), nil)
	return l, ex, true
}

// themeFont returns the color and the style of the text of the theme for
// the shape.
func (b *builder) themeFont(q quickStyle) (drawingml.RGBA, int, bool) {
	if b.theme == nil {
		return drawingml.Black, 0, false
	}
	idx := b.theme.styleIndexes(q, b.variantStyle)
	list := b.theme.fonts
	if q.connector && len(b.theme.connFonts) > 0 {
		list = b.theme.connFonts
	}
	p, ok := pick(list, idx.font)
	if !ok || !p.color.IsElement() {
		return drawingml.Black, 0, false
	}
	// the cell QuickStyleFontColor gives the color of the placeholder of
	// the font style: a color of the scheme, or of the variant for 100 to
	// 106, as for the fills and the lines. Visio draws the title of the
	// boundary of poi/vsdx/60489.vsdx, whose font style is phClr, in the
	// first color of the variant.
	ph := b.themeColor(q.fontColor)
	c, ok := b.colors.WithPlaceholder(ph).In(p.color)
	if !ok {
		c = drawingml.Black
	}
	return c, p.style, true
}

// fill returns the fill of the shape, from the cells FillPattern,
// FillForegnd, FillBkgnd and their transparencies, from the gradient of
// Visio 2013, or from the theme.
func (b *builder) fill(s *shape, q quickStyle) drawingml.Paint {
	none := drawingml.Paint{Kind: drawingml.PaintNone}
	tp, themeOK := b.themeFill(q)
	pattern := 1
	switch v, ok := b.value(s, "FillPattern"); {
	case !ok:
	case v == themed:
		if b.theme != nil {
			idx := b.theme.styleIndexes(q, b.variantStyle)
			if p, ok := pick(b.theme.fillPatterns, idx.fill); ok && !q.connector {
				pattern = p
			}
		}
	default:
		pattern = int(parseNum(v, 1))
	}
	if pattern == 0 {
		return none
	}
	fromTheme := func() (drawingml.RGBA, bool) {
		if !themeOK {
			return drawingml.White, true
		}
		c := tp.Mean()
		if q.variation&variationFill != 0 {
			f, l := b.themeColors(q)
			c = b.contrast(c, f, l)
		}
		return c, true
	}
	fg, ok := b.cellColor(s, "FillForegnd", "FillForegndTrans", fromTheme)
	if !ok {
		fg = drawingml.White
	}
	bg, ok := b.cellColor(s, "FillBkgnd", "FillBkgndTrans", fromTheme)
	if !ok {
		bg = drawingml.White
	}
	if v, _ := b.value(s, "FillGradientEnabled"); isTrue(v) || v == themed && themeOK && tp.Kind == drawingml.PaintGradient {
		if g, ok := b.gradient(s, fg, tp, themeOK); ok {
			return g
		}
	}
	if v, _ := b.value(s, "FillForegnd"); v == themed && themeOK && pattern == 1 {
		if tp.Kind == drawingml.PaintGradient || tp.Kind == drawingml.PaintNone {
			return tp
		}
	}
	switch {
	case pattern == 1:
		return drawingml.Solid(fg)
	case pattern >= 2 && pattern <= 24:
		return drawingml.Paint{Kind: drawingml.PaintPattern, Color: fg, Background: bg, Pattern: fillPatterns[pattern-2]}
	case pattern >= 25 && pattern <= 40:
		return legacyGradient(pattern, fg, bg)
	}
	return drawingml.Solid(fg)
}

// fillPatterns maps the fill patterns 2 to 24 of Visio to the patterns of
// DrawingML that look the most like them.
var fillPatterns = [...]string{
	"horz", "vert", "upDiag", "dnDiag", "cross", "diagCross", "dkUpDiag", "dkDnDiag",
	"wdUpDiag", "wdDnDiag", "pct25", "pct50", "pct75", "smCheck", "lgCheck", "plaid",
	"sphere", "trellis", "shingle", "weave", "divot", "dotGrid", "smConfetti",
}

// legacyGradient returns the fill of the gradients 25 to 40 of the fill
// patterns of Visio, from the foreground fg to the background bg.
func legacyGradient(pattern int, fg, bg drawingml.RGBA) drawingml.Paint {
	g := drawingml.Gradient{Stops: []drawingml.Stop{{Pos: 0, Color: fg}, {Pos: 1, Color: bg}}}
	switch pattern {
	case 25:
		g.Angle = 0
	case 26:
		g.Stops = []drawingml.Stop{{Pos: 0, Color: bg}, {Pos: 0.5, Color: fg}, {Pos: 1, Color: bg}}
	case 27:
		g.Angle = 180
	case 28:
		g.Angle = 90
	case 29:
		g.Angle = 90
		g.Stops = []drawingml.Stop{{Pos: 0, Color: bg}, {Pos: 0.5, Color: fg}, {Pos: 1, Color: bg}}
	case 30:
		g.Angle = 270
	case 31, 32, 33, 34:
		g.Angle = float64(45 + 90*(pattern-31))
	default:
		g.Path = "circle"
		g.Focus = drawingml.Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}
	}
	return drawingml.Paint{Kind: drawingml.PaintGradient, Gradient: g}
}

// maxRows bounds the rows of a section that the package reads.
const maxRows = 1 << 16

// gradient returns the gradient fill of Visio 2013: the stops of the
// section FillGradient, in the direction of FillGradientDir and
// FillGradientAngle. A themed stop takes the gradient of the theme tp.
func (b *builder) gradient(s *shape, fg drawingml.RGBA, tp drawingml.Paint, themeOK bool) (drawingml.Paint, bool) {
	c := b.chain(s, catFill)
	var stops []drawingml.Stop
	for _, r := range c.rows("FillGradient", maxRows) {
		cv, _, _ := r.cell("GradientStopColor")
		col, ok := b.color(cv.v)
		if !ok {
			if themeOK && tp.Kind == drawingml.PaintGradient {
				return tp, true
			}
			col = fg
		}
		tv, _, _ := r.cell("GradientStopColorTrans")
		if t := parseNum(tv.v, 0); t > 0 {
			col = col.WithAlpha(1 - min(t, 1))
		}
		pv, _, _ := r.cell("GradientStopPosition")
		stops = append(stops, drawingml.Stop{Pos: min(max(parseNum(pv.v, 0), 0), 1), Color: col})
	}
	if len(stops) == 0 {
		return drawingml.Paint{}, false
	}
	g := drawingml.Gradient{Stops: stops}
	if b.num(s, "FillGradientDir", 0) == 0 {
		g.Angle = b.num(s, "FillGradientAngle", math.Pi/2) * 180 / math.Pi
	} else {
		g.Path = "circle"
		g.Focus = drawingml.Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}
	}
	return drawingml.Paint{Kind: drawingml.PaintGradient, Gradient: g}, true
}

// linePatterns maps the line patterns 2 to 23 of Visio to dashes, in
// multiples of the width of the line.
var linePatterns = [...][]float64{
	{4, 3}, {1, 3}, {4, 3, 1, 3}, {4, 3, 1, 3, 1, 3}, {4, 3, 4, 3, 1, 3}, {8, 3},
	{8, 3, 1, 3}, {8, 3, 1, 3, 1, 3}, {2, 2}, {1, 1}, {2, 1, 1, 1}, {2, 1, 1, 1, 1, 1},
	{2, 1, 2, 1, 1, 1}, {6, 2}, {6, 2, 1, 2}, {6, 2, 1, 2, 1, 2}, {4, 1}, {1, 2},
	{4, 1, 1, 1}, {4, 1, 1, 1, 1, 1}, {4, 1, 4, 1, 1, 1}, {3, 2},
}

// arrows are the arrows at the ends of the line of a shape, with their
// sizes from 0 to 6, and the masters that draw the custom line ends.
type arrows struct {
	begin, beginSize, end, endSize int
	beginEnd, endEnd               *customEnd
}

// customArrow is the line end that a master draws, which the formula
// USE("name") of the cell of the line end names.
const customArrow = 254

// customEnd is a line end that a master draws: the geometry of the first
// shape of the master, in inches from its pin, LocPinX and LocPinY, and
// its fill. The x axis of the master points along the line, toward the
// end of the line.
type customEnd struct {
	fill, line []subpath
	paint      drawingml.Paint
	// width is the width in points of the line of the shape of the master.
	width float64
	// scaled reports an end that scales with the width of the line and
	// the size of the arrow.
	scaled bool
}

// line returns the line of the shape and its arrows, from the cells
// LineWeight, LineColor, LinePattern, LineCap and the arrows, or from the
// theme.
func (b *builder) line(s *shape, q quickStyle) (drawingml.Line, arrows) {
	tl, ex, themeOK := b.themeLine(q)
	l := drawingml.DefaultLine()
	l.Join = okage.LineJoinRound
	l.Cap = okage.LineCapRound
	pattern := 1
	switch v, ok := b.value(s, "LinePattern"); {
	case !ok:
	case v == themed:
		if themeOK {
			pattern = ex.pattern
		}
	default:
		pattern = int(parseNum(v, 1))
	}
	if pattern == 0 {
		return l, arrows{}
	}
	switch v, ok := b.value(s, "LineWeight"); {
	case v == themed && themeOK:
		l.Width = tl.Width
	case ok && v != themed:
		l.Width = min(max(parseNum(v, 0)*72, 0), 1000)
	}
	fromTheme := func() (drawingml.RGBA, bool) {
		if !themeOK {
			return drawingml.Black, true
		}
		c := tl.Paint.Mean()
		if q.variation&variationLine != 0 {
			f, l := b.themeColors(q)
			c = b.contrast(c, f, l)
		}
		return c, true
	}
	c, ok := b.cellColor(s, "LineColor", "LineColorTrans", fromTheme)
	if !ok {
		c = drawingml.Black
	}
	l.Paint = drawingml.Solid(c)
	if v, _ := b.value(s, "LineGradientEnabled"); isTrue(v) {
		for _, r := range b.chain(s, catLine).rows("LineGradient", 1) {
			cv, _, _ := r.cell("GradientStopColor")
			if col, ok := b.color(cv.v); ok {
				l.Paint = drawingml.Solid(col)
			}
		}
	}
	if pattern >= 2 && pattern-2 < len(linePatterns) {
		l.Dash = linePatterns[pattern-2]
	}
	switch v, _ := b.value(s, "LineCap"); {
	case v == themed && themeOK:
		l.Cap = tl.Cap
	case v == "1", v == "2":
		l.Cap = okage.LineCapSquare
	}
	a := arrows{
		begin:     b.themedInt(s, "BeginArrow", 0, themeOK, ex.begin),
		beginSize: b.themedInt(s, "BeginArrowSize", 2, themeOK, ex.beginSize),
		end:       b.themedInt(s, "EndArrow", 0, themeOK, ex.end),
		endSize:   b.themedInt(s, "EndArrowSize", 2, themeOK, ex.endSize),
	}
	if a.begin == customArrow {
		a.beginEnd = b.customEnd(s, "BeginArrow")
	}
	if a.end == customArrow {
		a.endEnd = b.customEnd(s, "EndArrow")
	}
	return l, a
}

// customEnd returns the line end that the formula USE("name") of the cell
// with the name of the shape s names, or nil: the first shape of the
// master with that name.
func (b *builder) customEnd(s *shape, name string) *customEnd {
	c, _, ok := b.chain(s, category(name)).cell(name)
	if !ok {
		return nil
	}
	n, ok := useName(c.f)
	if !ok {
		return nil
	}
	id, ok := b.dr.masterNames[n]
	if !ok {
		return nil
	}
	ms := b.dr.master(id)
	if ms == nil || ms.err != nil || len(ms.shapes) == 0 {
		return nil
	}
	sh := ms.shapes[0]
	w, h := b.num(sh, "Width", 0), b.num(sh, "Height", 0)
	if !(w > 0 && h > 0) {
		return nil
	}
	fill, line := b.geometry(sh, w, h)
	m := translate(-b.num(sh, "LocPinX", w/2), -b.num(sh, "LocPinY", h/2))
	move := func(subs []subpath) []subpath {
		out := make([]subpath, len(subs))
		for i, sp := range subs {
			out[i] = subpath{start: m.apply(sp.start), closed: sp.closed, segs: make([]seg, len(sp.segs))}
			for k, sg := range sp.segs {
				out[i].segs[k] = seg{op: sg.op, p: [3]pt{m.apply(sg.p[0]), m.apply(sg.p[1]), m.apply(sg.p[2])}}
			}
		}
		return out
	}
	width := 0.72
	if v, ok := b.value(sh, "LineWeight"); ok && v != themed {
		width = min(max(parseNum(v, 0.01)*72, 0), 1000)
	}
	return &customEnd{fill: move(fill), line: move(line), paint: b.fill(sh, b.quick(sh)), width: width, scaled: b.dr.scaledEnds[id]}
}

// useName returns the name of the master of the formula USE("name"), and
// false for any other formula.
func useName(f string) (string, bool) {
	f = strings.TrimSpace(f)
	if len(f) < 7 || !strings.EqualFold(f[:4], "USE(") || f[4] != '"' || !strings.HasSuffix(f, `")`) {
		return "", false
	}
	n := f[5 : len(f)-2]
	if strings.Contains(strings.ReplaceAll(n, `""`, ""), `"`) {
		return "", false
	}
	return strings.ReplaceAll(n, `""`, `"`), true
}

// themedInt returns the integer of the cell with the name, the value of
// the theme th for a themed cell, or def.
func (b *builder) themedInt(s *shape, name string, def int, themeOK bool, th int) int {
	v, ok := b.value(s, name)
	switch {
	case !ok:
		return def
	case v == themed:
		if themeOK {
			return th
		}
		return def
	}
	return int(parseNum(v, float64(def)))
}

// shadow returns the shadow of the shape, from the cells ShdwPattern,
// ShdwForegnd and the offsets, or nil. The shadows of the effects of the
// theme are left out.
func (b *builder) shadow(s *shape) *drawingml.Shadow {
	v, _ := b.value(s, "ShdwPattern")
	if v == themed || parseNum(v, 0) == 0 {
		return nil
	}
	if show, _ := b.value(s, "ShapeShdwShow"); show == "2" {
		return nil
	}
	c, ok := b.cellColor(s, "ShdwForegnd", "ShdwForegndTrans", nil)
	if !ok {
		c = drawingml.Black
	}
	dx, dy := b.num(s, "ShapeShdwOffsetX", 0), b.num(s, "ShapeShdwOffsetY", 0)
	if dx == 0 && dy == 0 {
		dx, dy = parseNum(b.pageCell("ShdwOffsetX"), 0.125), parseNum(b.pageCell("ShdwOffsetY"), -0.125)
	}
	if math.Abs(dx) > 100 || math.Abs(dy) > 100 {
		return nil
	}
	return &drawingml.Shadow{Color: c, DX: dx * 72, DY: -dy * 72, SX: 1, SY: 1}
}

// arrowBase is the unit of a line end of each size from 0 to 6, in points,
// before the width of its line: 0.02, 0.025, 0.035, 0.045, 0.055, 0.125
// and 0.25 inch. The unit of a line end is this size plus the width of the
// line. Visio 2016 draws each line end from 1 to 45 in this unit on lines
// of 0.72, 2 and 6 points, and its export to SVG gives the unit as the
// scale of each marker.
var arrowBase = [...]float64{1.44, 1.8, 2.52, 3.24, 3.96, 9, 18}

// arrowUnit returns the unit in points of a line end of the size on a line
// of the width w points.
func arrowUnit(size int, w float64) float64 {
	return arrowBase[min(max(size, 0), len(arrowBase)-1)] + max(w, 0)
}

// lineEnd is a line end of Visio. fill is the path that Visio fills and
// line the path that it strokes with the line, in the unit of the line
// end, with x going back from the tip along the line and y to the left of
// it. A path holds the commands M, L, C and Z of SVG, and the command O x
// r, a circle of the radius r with its center at x on the line. setback is
// the length, in the same unit, that the line stops before its end. The
// paths and the setbacks are those of the export to SVG of Visio 2016,
// which draws the line ends 8 and 35 to 38 only on the page: 8 is the line
// end 19 filled, and 35 to 38 are 31 to 34 with the circle filled. The
// export draws the line ends 23 and 42 in another way than the page, and
// the paths of those two come from the page: 23 is 2 units wide, and 42 is
// the circle of 41 filled.
type lineEnd struct {
	fill, line string
	setback    float64
}

// lineEnds are the line ends 1 to 45 of Visio.
var lineEnds = [...]lineEnd{
	1:  {line: "M 1 -1 L 0 0 L 1 1"},
	2:  {fill: "M 1 1 L 0 0 L 1 -1 Z", setback: 1},
	3:  {line: "M 2 1 L 0 0 L 2 -1"},
	4:  {fill: "M 2 1 L 0 0 L 2 -1 Z", setback: 2},
	5:  {fill: "M 2 1 L 0 0 L 1.981 -0.993 C 1.672 -0.365 1.673 0.373 1.985 1 Z", setback: 1.75},
	6:  {fill: "M 2 1 L 0 0 L 2.012 -1.006 C 2.329 -0.373 2.329 0.373 2.012 1.006 Z", setback: 2.25},
	7:  {line: "M 1.843 -0.959 C 1.438 -0.381 0.785 -0.026 0.079 -0.001 L 0.079 0.001 C 0.784 0.026 1.438 0.381 1.843 0.959"},
	8:  {fill: "M 1.951 1.125 C 1.557 0.441 1.549 -0.4 1.932 -1.091 C 1.529 -0.426 0.815 -0.014 0.039 0 C 0.815 0.014 1.529 0.426 1.929 1.091 Z", setback: 1.75},
	9:  {line: "M 1 -1 L -1 1"},
	10: {fill: "O 0 0.75", setback: 0.75},
	11: {fill: "M 0.75 -0.75 L 0.75 0.75 L -0.75 0.75 L -0.75 -0.75 Z", setback: 0.75},
	12: {line: "M 3 1 L 0 0 L 3 -1"},
	13: {fill: "M 3 1 L 0 0 L 3 -1 Z", setback: 3},
	14: {line: "M 3 -1 L 0 0 L 3 1 Z", setback: 3},
	15: {line: "M 1 -1 L 0 0 L 1 1 Z", setback: 1},
	16: {line: "M 0 0 L 2 -1 L 2 1 Z", setback: 2},
	17: {line: "M 2 1 L 0 0 L 1.981 -0.993 C 1.671 -0.362 1.673 0.378 1.988 1.007 Z", setback: 1.75},
	18: {line: "M 2 1 L 0 0 L 2.012 -1.006 C 2.329 -0.373 2.329 0.373 2.012 1.006 Z", setback: 2.25},
	19: {line: "M 1.951 1.125 C 1.557 0.441 1.549 -0.4 1.932 -1.091 C 1.529 -0.426 0.815 -0.014 0.039 0 C 0.815 0.014 1.529 0.426 1.929 1.091", setback: 1.65},
	20: {line: "O 0 0.75", setback: 0.75},
	21: {line: "M 0.75 -0.75 L 0.75 0.75 L -0.75 0.75 L -0.75 -0.75 Z", setback: 0.75},
	22: {line: "M 0 0 L 2.25 -1.125 L 4.5 0 L 2.25 1.125 Z", setback: 4.5},
	23: {line: "M 3 1 L 1 -1"},
	24: {line: "M 1.5 -0.75 L 1.5 0.75"},
	25: {line: "M 1.5 -0.75 L 1.5 0.75 M 2.25 -0.75 L 2.25 0.75"},
	26: {line: "M 1.5 -0.75 L 1.5 0.75 M 2.25 -0.75 L 2.25 0.75 M 3 -0.75 L 3 0.75"},
	27: {line: "M 0 -0.75 L 1.5 0 L 0 0.75"},
	28: {line: "M 0 -0.75 L 1.5 0 L 0 0.75 M 2 -0.75 L 2 0.75"},
	29: {line: "O 2.25 0.75 M 0 -0.75 L 1.5 0 L 0 0.75 M 1.5 0 L 0 0", setback: 3},
	30: {line: "O 2.25 0.75 M 0.75 -0.75 L 0.75 0.75 M 1.5 0 L 0 0", setback: 3},
	31: {line: "O 0.75 0.75 M 2.25 -0.75 L 2.25 0.75", setback: 1.5},
	32: {line: "O 0.75 0.75 M 2.25 -0.75 L 2.25 0.75 M 3 -0.75 L 3 0.75", setback: 1.5},
	33: {line: "O 0.75 0.75 M 2.25 -0.75 L 2.25 0.75 M 3 -0.75 L 3 0.75 M 3.75 -0.75 L 3.75 0.75", setback: 1.5},
	34: {line: "O 0.75 0.75 M 1.5 0 L 3.75 -1.15 L 6 0 L 3.75 1.15 Z", setback: 6},
	35: {fill: "O 0.75 0.75", line: "M 2.25 -0.75 L 2.25 0.75", setback: 1.5},
	36: {fill: "O 0.75 0.75", line: "M 2.25 -0.75 L 2.25 0.75 M 3 -0.75 L 3 0.75", setback: 1.5},
	37: {fill: "O 0.75 0.75", line: "M 2.25 -0.75 L 2.25 0.75 M 3 -0.75 L 3 0.75 M 3.75 -0.75 L 3.75 0.75", setback: 1.5},
	38: {fill: "O 0.75 0.75", line: "M 1.5 0 L 3.75 -1.15 L 6 0 L 3.75 1.15 Z", setback: 6},
	39: {fill: "M 0 0 L 2 -1 L 2 1 Z M 2 0 L 4 -1 L 4 1 Z", setback: 4},
	40: {line: "M 0 0 L 2 -1 L 2 1 Z M 2 0 L 4 -1 L 4 1 Z", setback: 4},
	41: {line: "O 0.75 0.75", setback: 1.5},
	42: {fill: "O 0.75 0.75", setback: 0.75},
	43: {line: "M 2 -1 L 0 0 L 2 1 M 4 -1 L 2 0 L 4 1"},
	44: {line: "M 2 -1 L 0 0 L 2 1 M 3 0.75 L 3 -0.75"},
	45: {line: "M 2 -1 L 0 0 L 2 1 M 4 -1 L 2 0 L 4 1 M 5 0.75 L 5 -0.75"},
}

// lineEndOf returns the line end kind, and false for a kind that Visio
// does not have.
func lineEndOf(kind int) (lineEnd, bool) {
	if kind <= 0 || kind >= len(lineEnds) {
		return lineEnd{}, false
	}
	return lineEnds[kind], true
}

// endPath returns the path of the commands spec of a line end, with at
// mapping a point of the unit u of the line end onto the page.
func endPath(spec string, u float64, at func(along, across float64) (float32, float32)) (*okage.Path, bool) {
	f := strings.Fields(spec)
	pb := okage.NewPathBuilder()
	num := func(i int) float64 {
		if i >= len(f) {
			return 0
		}
		v, _ := strconv.ParseFloat(f[i], 64)
		return v
	}
	for i := 0; i < len(f); {
		switch f[i] {
		case "M":
			pb.MoveTo(at(num(i+1), num(i+2)))
			i += 3
		case "L":
			pb.LineTo(at(num(i+1), num(i+2)))
			i += 3
		case "C":
			x1, y1 := at(num(i+1), num(i+2))
			x2, y2 := at(num(i+3), num(i+4))
			x, y := at(num(i+5), num(i+6))
			pb.CubicTo(x1, y1, x2, y2, x, y)
			i += 7
		case "Z":
			pb.Close()
			i++
		case "O":
			x, y := at(num(i+1), 0)
			pb.PushCircle(x, y, float32(num(i+2)*u))
			i += 3
		default:
			return nil, false
		}
	}
	return pb.Finish()
}

// drawArrow draws the line end kind of the size at the point tip, pointing
// away from the point from, with the shader sh, onto dev. w is the width of
// the line in points.
func drawArrow(dev display.Device, kind, size int, tip, from pt, w float64, sh okage.Shader) {
	d := tip.sub(from)
	l := math.Hypot(d.x, d.y)
	le, ok := lineEndOf(kind)
	if l == 0 || !ok {
		return
	}
	ux, uy := d.x/l, d.y/l
	u := arrowUnit(size, w)
	at := func(along, across float64) (float32, float32) {
		return float32(tip.x - u*(ux*along-uy*across)), float32(tip.y - u*(uy*along+ux*across))
	}
	if p, ok := endPath(le.fill, u, at); ok {
		dev.FillPath(p, okage.FillRuleWinding, sh)
	}
	if p, ok := endPath(le.line, u, at); ok {
		st := okage.DefaultStroke()
		// the width of the line, also when it is thinner than a pixel at
		// 96 dots for each inch (D118)
		st.Width = float32(max(w, 0))
		st.LineJoin = okage.LineJoinRound
		st.LineCap = okage.LineCapRound
		dev.StrokePath(p, st, sh)
	}
}

// customScale is the scale of a line end of a master that scales with its
// line, for each size from 0 to 6, for each point of the width of the line.
// Visio 2016 draws a triangle of 0.1 inch on lines of 0.72 to 6 points,
// scaled by about 0.14, 0.2, 0.26, 0.65 and 1.36 for each point at the
// sizes 2 to 6. The scales of the sizes 0 and 1 are not seen, because the
// line covers the end, and come from the same rule.
var customScale = [...]float64{0.06, 0.09, 0.14, 0.2, 0.26, 0.65, 1.36}

// draw draws the line end at the point tip, pointing away from the point
// from, with its fill and its own line, with the shader sh, onto dev. w is
// the width of the line in points. A master with the flag 0x400 of PatternFlags, and
// the master of a binary file, whose flags ivy does not read, draws the end
// at its own size, 9 by 11.25 points for the hollow triangle of the
// generalizations of poi/vsd/44501e.vsd, for each size and width, as Visio
// does. Any other master scales it by customScale of the size and by the
// width of the line. Visio draws the outline of the end with the width of
// the line of the master, 0.72 points by default, on each line.
func (ce *customEnd) draw(dev display.Device, size int, tip, from pt, w float64, sh okage.Shader) {
	d := tip.sub(from)
	l := math.Hypot(d.x, d.y)
	if l == 0 {
		return
	}
	ux, uy := d.x/l, d.y/l
	k := 72.0
	if ce.scaled {
		k *= customScale[min(max(size, 0), len(customScale)-1)] * max(w, 0)
	}
	// the x axis of the master goes along the line, and its y axis, which
	// points up, to the left of it on the page, whose y axis points down
	m := affine{a: k * ux, b: k * uy, c: k * uy, d: -k * ux, e: tip.x, f: tip.y}
	if p := path(ce.fill, m, func(sp *subpath) bool { return sp.closed }); p != nil && ce.paint.Visible() {
		dev.FillPath(p, okage.FillRuleWinding, okage.SolidColor(ce.paint.Mean().Okage()))
	}
	if p := path(ce.line, m, func(*subpath) bool { return true }); p != nil {
		st := okage.DefaultStroke()
		st.Width = float32(max(ce.width, 0.25))
		st.LineJoin = okage.LineJoinMiter
		dev.StrokePath(p, st, sh)
	}
}

// trimArrows returns the subpaths subs of a line with the arrows a, with
// the line cut back from the tip of each line end by its setback, as Visio
// draws it: the line of the width w points does not show past the narrow
// tip of the arrow, as on the short lines of poi/vsd/44501e.vsd that carry
// only an arrow. m maps the coordinates of the shape onto points. Only a
// first or a last segment that is a straight line is cut. A segment
// shorter than the cut keeps its end, unless the end is filled with no
// line. subs is not changed.
func trimArrows(subs []subpath, a arrows, m affine, w float64) []subpath {
	cut := func(kind, size int) (float64, bool) {
		le, _ := lineEndOf(kind)
		return le.setback * arrowUnit(size, w), le.fill != "" && le.line == ""
	}
	begin, beginSolid := cut(a.begin, a.beginSize)
	end, endSolid := cut(a.end, a.endSize)
	// a line end of a master covers the end of the line with its fill
	if a.beginEnd != nil {
		begin = 0
	}
	if a.endEnd != nil {
		end = 0
	}
	if begin == 0 && end == 0 {
		return subs
	}
	first, last := -1, -1
	for i := range subs {
		if len(subs[i].segs) > 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || subs[first].closed && subs[last].closed {
		return subs
	}
	out := slices.Clone(subs)
	// toward returns the point of the line from p to q at the distance d
	// in points from q, and false when the line is shorter than d and the
	// end is not solid. Visio keeps 0.01 of a line as long as d, as for the
	// line end 13 of the size 6 on a line of 1 inch and 6 points. It keeps
	// the whole of a shorter line under an open end, such as the line end
	// 22 of the size 6 on a line of 1 inch and 0.72 points, and hides it
	// under a solid end, such as the line end 4 of the short lines of
	// poi/vsd/44501e.vsd.
	toward := func(p, q pt, d float64, solid bool) (pt, bool) {
		pp, qq := m.apply(p), m.apply(q)
		l := math.Hypot(qq.x-pp.x, qq.y-pp.y)
		if l == 0 || d > l*(1+1e-9) && !solid {
			return pt{}, false
		}
		t := min(d/l, 0.99)
		return pt{q.x + (p.x-q.x)*t, q.y + (p.y-q.y)*t}, true
	}
	if sp := &out[first]; begin > 0 && sp.segs[0].op == opLine {
		if np, ok := toward(sp.segs[0].p[0], sp.start, begin, beginSolid); ok {
			sp.start = np
		}
	}
	if sp := &out[last]; end > 0 && sp.segs[len(sp.segs)-1].op == opLine {
		from := sp.start
		if n := len(sp.segs); n > 1 {
			from = sp.segs[n-2].end()
		}
		if np, ok := toward(from, sp.segs[len(sp.segs)-1].p[0], end, endSolid); ok {
			sp.segs = slices.Clone(sp.segs)
			sp.segs[len(sp.segs)-1].p[0] = np
		}
	}
	return out
}

// addArrows adds the arrows of a line to the scene. m maps the coordinates
// of the shape onto the frame of the figure, and frame maps the frame onto
// the page.
func (b *builder) addArrows(subs []subpath, l drawingml.Line, a arrows, m affine, frame okage.Transform) {
	if a.begin <= 0 && a.end <= 0 || !l.Visible() {
		return
	}
	begin, beginFrom, end, endFrom, ok := ends(subs)
	if !ok {
		return
	}
	col := l.Paint.Mean()
	w := l.Width
	b.scene.Add(frame, func(_ context.Context, dev display.Device, _ float64) error {
		sh := okage.SolidColor(col.Okage())
		switch {
		case a.beginEnd != nil:
			a.beginEnd.draw(dev, a.beginSize, m.apply(begin), m.apply(beginFrom), w, sh)
		case a.begin > 0:
			drawArrow(dev, a.begin, a.beginSize, m.apply(begin), m.apply(beginFrom), w, sh)
		}
		switch {
		case a.endEnd != nil:
			a.endEnd.draw(dev, a.endSize, m.apply(end), m.apply(endFrom), w, sh)
		case a.end > 0:
			drawArrow(dev, a.end, a.endSize, m.apply(end), m.apply(endFrom), w, sh)
		}
		return nil
	})
}

// parseNum parses the value of a cell as a number, or returns def.
func parseNum(v string, def float64) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}
