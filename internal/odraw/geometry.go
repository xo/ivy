package odraw

import (
	"math"
	"strings"

	"github.com/xo/okage"

	"github.com/xo/ivy/internal/drawingml"
)

// geoSize is the size of the space of the geometry of a shape, and of its
// adjust values.
const geoSize = 21600

// The types of shapes of MS-ODRAW 2.4.24 that are not a preset of their own.
const (
	SptNotPrimitive  = 0
	SptRectangle     = 1
	SptRoundRect     = 2
	SptLine          = 20
	SptArc           = 19
	SptStraightConn  = 32
	SptPictureFrame  = 75
	SptHostControl   = 201
	SptTextBox       = 202
	SptTextEffectMin = 136
	SptTextEffectMax = 175
)

// The types of shapes of MS-ODRAW 2.4.24 whose adjust values the package
// converts, and the ellipse.
const (
	SptEllipse       = 3
	sptTriangle      = 5
	sptParallelogram = 7
	sptHexagon       = 9
)

// presets maps the types of shapes of MS-ODRAW 2.4.24 onto the preset
// shapes of ECMA-376 that draw them. A type that it does not hold draws as
// a rectangle.
var presets = map[int]string{
	1: "rect", 2: "roundRect", 3: "ellipse", 4: "diamond", 5: "triangle",
	6: "rtTriangle", 7: "parallelogram", 8: "trapezoid", 9: "hexagon",
	10: "octagon", 11: "plus", 12: "star5", 13: "rightArrow", 14: "rightArrow",
	15: "homePlate", 16: "cube", 19: "arc", 21: "plaque", 22: "can",
	23: "donut", 33: "bentConnector2", 34: "bentConnector3",
	35: "bentConnector4", 36: "bentConnector5", 37: "curvedConnector2",
	38: "curvedConnector3", 39: "curvedConnector4", 40: "curvedConnector5",
	41: "callout1", 42: "callout2", 43: "callout3", 44: "accentCallout1",
	45: "accentCallout2", 46: "accentCallout3", 47: "borderCallout1",
	48: "borderCallout2", 49: "borderCallout3", 50: "accentBorderCallout1",
	51: "accentBorderCallout2", 52: "accentBorderCallout3", 53: "ribbon",
	54: "ribbon2", 55: "chevron", 56: "pentagon", 57: "noSmoking",
	58: "star8", 59: "star16", 60: "star32", 61: "wedgeRectCallout",
	62: "wedgeRoundRectCallout", 63: "wedgeEllipseCallout", 64: "wave",
	65: "foldedCorner", 66: "leftArrow", 67: "downArrow", 68: "upArrow",
	69: "leftRightArrow", 70: "upDownArrow", 71: "irregularSeal1",
	72: "irregularSeal2", 73: "lightningBolt", 74: "heart", 76: "quadArrow",
	77: "leftArrowCallout", 78: "rightArrowCallout", 79: "upArrowCallout",
	80: "downArrowCallout", 81: "leftRightArrowCallout",
	82: "upDownArrowCallout", 83: "quadArrowCallout", 84: "bevel",
	85: "leftBracket", 86: "rightBracket", 87: "leftBrace", 88: "rightBrace",
	89: "leftUpArrow", 90: "bentUpArrow", 91: "bentArrow", 92: "star24",
	93: "stripedRightArrow", 94: "notchedRightArrow", 95: "blockArc",
	96: "smileyFace", 97: "verticalScroll", 98: "horizontalScroll",
	99: "circularArrow", 101: "uturnArrow", 102: "curvedRightArrow",
	103: "curvedLeftArrow", 104: "curvedUpArrow", 105: "curvedDownArrow",
	106: "cloudCallout", 107: "ellipseRibbon", 108: "ellipseRibbon2",
	109: "flowChartProcess", 110: "flowChartDecision",
	111: "flowChartInputOutput", 112: "flowChartPredefinedProcess",
	113: "flowChartInternalStorage", 114: "flowChartDocument",
	115: "flowChartMultidocument", 116: "flowChartTerminator",
	117: "flowChartPreparation", 118: "flowChartManualInput",
	119: "flowChartManualOperation", 120: "flowChartConnector",
	121: "flowChartPunchedCard", 122: "flowChartPunchedTape",
	123: "flowChartSummingJunction", 124: "flowChartOr",
	125: "flowChartCollate", 126: "flowChartSort", 127: "flowChartExtract",
	128: "flowChartMerge", 129: "flowChartOfflineStorage",
	130: "flowChartOnlineStorage", 131: "flowChartMagneticTape",
	132: "flowChartMagneticDisk", 133: "flowChartMagneticDrum",
	134: "flowChartDisplay", 135: "flowChartDelay",
	176: "flowChartAlternateProcess", 177: "flowChartOffpageConnector",
	178: "callout1", 179: "accentCallout1", 180: "borderCallout1",
	181: "accentBorderCallout1",
	182: "leftRightUpArrow", 183: "sun", 184: "moon", 185: "bracketPair",
	186: "bracePair", 187: "star4", 188: "doubleWave",
	189: "actionButtonBlank", 190: "actionButtonHome",
	191: "actionButtonHelp", 192: "actionButtonInformation",
	193: "actionButtonForwardNext", 194: "actionButtonBackPrevious",
	195: "actionButtonEnd", 196: "actionButtonBeginning",
	197: "actionButtonReturn", 198: "actionButtonDocument",
	199: "actionButtonSound", 200: "actionButtonMovie",
}

// Geometry returns the paths of the shape sh with the properties c in its
// box of w by h points, and whether its fill draws. A line and a connector
// are not filled, and an arc only when its properties fill it.
func (s *Style) Geometry(sh *Shape, c Chain, w, h float64) ([]drawingml.Path, bool) {
	box, _ := okage.RectFromXYWH(0, 0, float32(max(w, 1e-3)), float32(max(h, 1e-3)))
	rectPath := []drawingml.Path{{Path: okage.PathFromRect(box), Stroke: true}}
	if customGeometry(sh, c) {
		if paths, ok := custom(c, w, h); ok {
			return paths, true
		}
	}
	switch sh.Type {
	case SptLine, SptStraightConn:
		pb := okage.NewPathBuilder()
		pb.MoveTo(0, 0)
		pb.LineTo(float32(w), float32(h))
		p, ok := pb.Finish()
		if !ok {
			return nil, false
		}
		return []drawingml.Path{{Path: p, Fill: drawingml.FillNone, Stroke: true}}, false
	case SptNotPrimitive, SptPictureFrame, SptTextBox, SptHostControl:
		return rectPath, true
	}
	name, ok := presets[sh.Type]
	if !ok {
		return rectPath, true
	}
	g, ok := drawingml.Preset(name)
	if !ok {
		return rectPath, true
	}
	f := frameOf(sh.Type, c, w, h)
	paths, _ := drawingml.Evaluated(g, adjustOf(sh.Type, c, g.AdjustNames(), w, h), f.w, f.h, s.log())
	if len(paths) == 0 {
		return rectPath, true
	}
	if f != (frame{w: w, h: h}) {
		t := f.transform()
		for i := range paths {
			if p, ok := paths[i].Path.Transform(t); ok {
				paths[i].Path = p
			}
		}
	}
	if name == "arc" {
		// an arc fills its pie only when its properties fill it, as
		// PowerPoint draws it
		// (libreoffice/ppt/tdf122899-arc-90-to-91-clockwise.ppt)
		return paths, c.Flag(PropFillBools, FillFilled, FillUseFilled, false)
	}
	open := strings.HasPrefix(name, "bentConnector") || strings.HasPrefix(name, "curvedConnector")
	return paths, !open
}

// customGeometry reports whether the shape sh with the properties c draws
// its custom geometry. A shape of a preset type, such as an arc, whose
// vertices have no segments draws its preset, as PowerPoint draws it:
// LibreOffice writes the parameters of the arc in the vertices
// (libreoffice/ppt/tdf122899-arc-90-to-91-clockwise.ppt).
func customGeometry(sh *Shape, c Chain) bool {
	if c.Complex(PropVertices) == nil {
		return false
	}
	if _, ok := presets[sh.Type]; ok && c.Complex(PropSegmentInfo) == nil {
		return false
	}
	return true
}

// TextRect returns the box of the text of a shape of the type of sh with
// the properties c and the size w by h points: the text rectangle of its
// preset geometry, such as the rectangle inside an ellipse, or the whole
// box. A shape of custom geometry and a text box have the whole box.
func (s *Style) TextRect(sh *Shape, c Chain, w, h float64) okage.Rect {
	box, _ := okage.RectFromXYWH(0, 0, float32(max(w, 1e-3)), float32(max(h, 1e-3)))
	if customGeometry(sh, c) {
		return box
	}
	name, ok := presets[sh.Type]
	if !ok {
		return box
	}
	g, ok := drawingml.Preset(name)
	if !ok {
		return box
	}
	f := frameOf(sh.Type, c, w, h)
	_, text := drawingml.Evaluated(g, adjustOf(sh.Type, c, g.AdjustNames(), w, h), f.w, f.h, s.log())
	if f == (frame{w: w, h: h}) {
		return text
	}
	x0, y0 := f.point(text.Left(), text.Top())
	x1, y1 := f.point(text.Right(), text.Bottom())
	r, ok := okage.RectFromLTRB(min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1))
	if !ok {
		return box
	}
	return r
}

// The types of the segments of a path of MS-ODRAW 2.4.30.
const (
	segLineTo  = 0
	segCurveTo = 1
	segMoveTo  = 2
	segClose   = 3
	segEnd     = 4
	segEscape  = 5
)

// The escapes of a path that the package reads (MSOPATHESCAPE, MS-ODRAW
// 2.4.31).
const (
	escAngleEllipseTo = 0x01
	escAngleEllipse   = 0x02
	escArcTo          = 0x03
	escArc            = 0x04
	escClockwiseArcTo = 0x05
	escClockwiseArc   = 0x06
	escQuadrantX      = 0x07
	escQuadrantY      = 0x08
	escQuadBezier     = 0x09
	escNoFill         = 0x0A
	escNoLine         = 0x0B
)

// arc is an arc of the escapes msopathEscapeArcTo, msopathEscapeArc,
// their clockwise forms and msopathEscapeAngleEllipse: a part of the
// ellipse at cx, cy with the radii rx and ry, in the space of the geometry.
// The y axis goes down, so the clockwise direction is the one of the
// growing angles, as on the page.
type arc struct {
	cx, cy, rx, ry float64
	clockwise      bool
}

// add adds the arc to pb, from the point where the ray from the center to
// x0, y0 meets the ellipse, to the point where the ray to x1, y1 meets it.
// page maps a point of the space of the geometry onto the box. When join
// is set, a line goes from the current point to the start of the arc, and
// otherwise the arc starts a new subpath. An arc whose two rays are the
// same is the whole ellipse, as the arcs of GDI are. add returns the end
// of the arc, in the space of the geometry.
func (a arc) add(pb *okage.PathBuilder, page func(x, y float64) (float32, float32), x0, y0, x1, y1 float64, join bool) (float64, float64) {
	// the angle of the ellipse of the point where a ray meets it
	angle := func(x, y float64) float64 {
		return math.Atan2((y-a.cy)*a.rx, (x-a.cx)*a.ry)
	}
	t0, t1 := angle(x0, y0), angle(x1, y1)
	sweep := math.Mod(t1-t0, 2*math.Pi)
	if !a.clockwise {
		sweep = math.Mod(t0-t1, 2*math.Pi)
	}
	if sweep <= 1e-9 {
		sweep += 2 * math.Pi
	}
	if !a.clockwise {
		sweep = -sweep
	}
	return a.sweep(pb, page, t0, sweep, join)
}

// sweep adds to pb the part of the ellipse of the arc that starts at the
// angle t0 and turns by the angle sweep, in radians: clockwise on the page
// when sweep is positive. page and join are those of add. sweep returns
// the end of the part, in the space of the geometry.
func (a arc) sweep(pb *okage.PathBuilder, page func(x, y float64) (float32, float32), t0, sweep float64, join bool) (float64, float64) {
	at := func(t float64) (float32, float32) {
		return page(a.cx+a.rx*math.Cos(t), a.cy+a.ry*math.Sin(t))
	}
	sx, sy := at(t0)
	if join {
		pb.LineTo(sx, sy)
	} else {
		pb.MoveTo(sx, sy)
	}
	// A sweep of more than a full turn is a full turn, as in
	// internal/drawingml, so that a formula of a huge angle does not make
	// a curve for each quarter turn (D125).
	if math.IsNaN(sweep) {
		sweep = 0
	}
	sweep = min(max(sweep, -2*math.Pi), 2*math.Pi)
	// a cubic curve for each part of at most 90 degrees
	parts := int(math.Ceil(math.Abs(sweep) / (math.Pi / 2)))
	if parts == 0 {
		return a.cx + a.rx*math.Cos(t0), a.cy + a.ry*math.Sin(t0)
	}
	step := sweep / float64(parts)
	k := 4.0 / 3 * math.Tan(step/4)
	for i := range parts {
		ta := t0 + step*float64(i)
		tb := ta + step
		ca, sa := math.Cos(ta), math.Sin(ta)
		cb, sb := math.Cos(tb), math.Sin(tb)
		x1, y1 := page(a.cx+a.rx*(ca-k*sa), a.cy+a.ry*(sa+k*ca))
		x2, y2 := page(a.cx+a.rx*(cb+k*sb), a.cy+a.ry*(sb-k*cb))
		x3, y3 := at(tb)
		pb.CubicTo(x1, y1, x2, y2, x3, y3)
	}
	t1 := t0 + sweep
	return a.cx + a.rx*math.Cos(t1), a.cy + a.ry*math.Sin(t1)
}

// custom returns the paths of the custom geometry of the properties c: its
// vertices, and the segments that join them (MS-ODRAW 2.3.6).
func custom(c Chain, w, h float64) ([]drawingml.Path, bool) {
	verts := Array(c.Complex(PropVertices), 4)
	if len(verts) == 0 {
		return nil, false
	}
	left := float64(int32(c.Value(PropGeoLeft, 0)))
	top := float64(int32(c.Value(PropGeoTop, 0)))
	right := float64(int32(c.Value(PropGeoRight, geoSize)))
	bottom := float64(int32(c.Value(PropGeoBottom, geoSize)))
	sx, sy := w/nonzero(right-left), h/nonzero(bottom-top)
	gv := guides(c, w, h)
	coord := func(u uint32) float64 {
		if u >= guideRef && u-guideRef < maxGuides {
			if i := int(u - guideRef); i < len(gv) {
				return gv[i]
			}
			return 0
		}
		return float64(int32(u))
	}
	// coord16 returns the value of a coordinate of a vertex of 4 bytes. The
	// values from 0x8000 to 0x807F take the value of a formula, as the
	// values from 0x80000000 do in a vertex of 8 bytes. Word writes
	// vertices of 8 bytes when a path uses a formula, so no file of Word
	// shows this form.
	coord16 := func(u uint16) float64 {
		if u >= guideRef>>16 && u-guideRef>>16 < maxGuides {
			return coord(guideRef + uint32(u-guideRef>>16))
		}
		return float64(int16(u))
	}
	// geo returns the vertex i in the space of the geometry
	geo := func(i int) (float64, float64, bool) {
		if i < 0 || i >= len(verts) {
			return 0, 0, false
		}
		v := verts[i]
		switch {
		case len(v) < 4:
			// a vertex of a malformed file
			return 0, 0, false
		case len(v) >= 8:
			return coord(le.Uint32(v)), coord(le.Uint32(v[4:])), true
		}
		return coord16(le.Uint16(v)), coord16(le.Uint16(v[2:])), true
	}
	// page maps a point of the space of the geometry onto the box
	page := func(x, y float64) (float32, float32) {
		return float32((x - left) * sx), float32((y - top) * sy)
	}
	segs := Array(c.Complex(PropSegmentInfo), 2)
	var paths []drawingml.Path
	pb := okage.NewPathBuilder()
	fill, stroke := true, true
	started := false
	// curX and curY are the current point, in the space of the geometry
	var curX, curY float64
	flush := func() {
		if !started {
			return
		}
		if p, ok := pb.Finish(); ok {
			fm := drawingml.FillNorm
			if !fill {
				fm = drawingml.FillNone
			}
			paths = append(paths, drawingml.Path{Path: p, Fill: fm, Stroke: stroke})
		}
		pb = okage.NewPathBuilder()
		fill, stroke, started = true, true, false
	}
	moveTo := func(x, y float64) {
		px, py := page(x, y)
		pb.MoveTo(px, py)
		curX, curY, started = x, y, true
	}
	// lineTo draws a line to x, y, or starts a subpath there
	lineTo := func(x, y float64) {
		if !started {
			moveTo(x, y)
			return
		}
		px, py := page(x, y)
		pb.LineTo(px, py)
		curX, curY = x, y
	}
	cubicTo := func(x1, y1, x2, y2, x3, y3 float64) {
		ax, ay := page(x1, y1)
		bx, by := page(x2, y2)
		ex, ey := page(x3, y3)
		pb.CubicTo(ax, ay, bx, by, ex, ey)
		curX, curY = x3, y3
	}
	// quadTo draws a quadratic curve to x, y with the control point qx, qy
	quadTo := func(qx, qy, x, y float64) {
		cubicTo(curX+(qx-curX)*2/3, curY+(qy-curY)*2/3, x+(qx-x)*2/3, y+(qy-y)*2/3, x, y)
	}
	vi := 0
	if len(segs) == 0 {
		// without segments, the vertices make one line
		for i := range verts {
			x, y, _ := geo(i)
			lineTo(x, y)
		}
		flush()
		return paths, len(paths) > 0
	}
	for _, s := range segs {
		if len(s) < 2 {
			// a segment of a malformed file
			continue
		}
		v := le.Uint16(s)
		typ, n := int(v>>13), int(v&0x1FFF)
		switch typ {
		case segMoveTo:
			if x, y, ok := geo(vi); ok {
				moveTo(x, y)
			}
			vi++
		case segLineTo:
			for k := 0; k < max(n, 1) && vi < len(verts); k++ {
				if x, y, ok := geo(vi); ok {
					lineTo(x, y)
				}
				vi++
			}
		case segCurveTo:
			for k := 0; k < max(n, 1) && vi < len(verts); k++ {
				x1, y1, ok1 := geo(vi)
				x2, y2, ok2 := geo(vi + 1)
				x3, y3, ok3 := geo(vi + 2)
				if ok1 && ok2 && ok3 && started {
					cubicTo(x1, y1, x2, y2, x3, y3)
				}
				vi += 3
			}
		case segClose:
			if started {
				pb.Close()
			}
		case segEnd:
			flush()
		case segEscape:
			n := int(v & 0xFF)
			switch esc := int(v>>8) & 0x1F; esc {
			case escNoFill:
				fill = false
			case escNoLine:
				stroke = false
			case escArcTo, escArc, escClockwiseArcTo, escClockwiseArc:
				// four vertices for each arc
				for k := 0; k+4 <= n; k += 4 {
					x0, y0, ok0 := geo(vi + k)
					x1, y1, ok1 := geo(vi + k + 1)
					x2, y2, ok2 := geo(vi + k + 2)
					x3, y3, ok3 := geo(vi + k + 3)
					if !ok0 || !ok1 || !ok2 || !ok3 {
						break
					}
					a := arc{
						cx: (x0 + x1) / 2, cy: (y0 + y1) / 2,
						rx: math.Abs(x1-x0) / 2, ry: math.Abs(y1-y0) / 2,
						clockwise: esc == escClockwiseArcTo || esc == escClockwiseArc,
					}
					join := started && (esc == escArcTo || esc == escClockwiseArcTo)
					curX, curY = a.add(pb, page, x2, y2, x3, y3, join)
					started = true
				}
			case escAngleEllipseTo, escAngleEllipse:
				// three vertices for each ellipse: the center, the radii,
				// and the start angle and the sweep in 1/65536 of a
				// degree, counterclockwise, as Word writes them
				for k := 0; k+3 <= n; k += 3 {
					x0, y0, ok0 := geo(vi + k)
					rx, ry, ok1 := geo(vi + k + 1)
					start, sweep, ok2 := geo(vi + k + 2)
					if !ok0 || !ok1 || !ok2 {
						break
					}
					a := arc{cx: x0, cy: y0, rx: math.Abs(rx), ry: math.Abs(ry)}
					join := started && esc == escAngleEllipseTo
					// the y axis goes down, so a counterclockwise angle is
					// negative for sweep
					curX, curY = a.sweep(pb, page, -fdRadians(start), -fdRadians(sweep), join)
					started = true
				}
			case escQuadrantX, escQuadrantY:
				// a quarter of an ellipse to each vertex, which starts
				// along the x axis or the y axis, and then along the
				// other axis in turn
				for k := range n {
					x, y, ok := geo(vi + k)
					if !ok {
						break
					}
					if !started {
						moveTo(x, y)
						continue
					}
					// the corner of the box of the quarter that the two
					// tangents meet at
					qx, qy := x, curY
					if (esc == escQuadrantY) == (k%2 == 0) {
						qx, qy = curX, y
					}
					cubicTo(curX+(qx-curX)*kappa, curY+(qy-curY)*kappa, x+(qx-x)*kappa, y+(qy-y)*kappa, x, y)
				}
			case escQuadBezier:
				// the control points of quadratic curves, and their end,
				// as in a glyph of TrueType: the middle of two control
				// points is a point of the path
				var ps [][2]float64
				for k := range n {
					x, y, ok := geo(vi + k)
					if !ok {
						break
					}
					ps = append(ps, [2]float64{x, y})
				}
				if len(ps) == 0 {
					break
				}
				last := ps[len(ps)-1]
				if !started {
					moveTo(last[0], last[1])
				}
				if len(ps) == 1 {
					lineTo(last[0], last[1])
					break
				}
				for i := range len(ps) - 1 {
					ex, ey := last[0], last[1]
					if i < len(ps)-2 {
						ex, ey = (ps[i][0]+ps[i+1][0])/2, (ps[i][1]+ps[i+1][1])/2
					}
					quadTo(ps[i][0], ps[i][1], ex, ey)
				}
			}
			vi += n
		default:
			vi += int(v & 0xFF)
		}
		if vi > len(verts) {
			break
		}
	}
	flush()
	return paths, len(paths) > 0
}

// kappa is the distance of the control points of a cubic curve that draws
// a quarter of an ellipse, as a part of the radius.
const kappa = 0.5522847498

// fdRadians returns in radians an angle in 1/65536 of a degree.
func fdRadians(v float64) float64 {
	return v / 65536 * math.Pi / 180
}
