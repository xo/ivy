package drawingml

import (
	"math"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
)

// This file bends text onto the preset text warps of ECMA-376 (Part 1,
// 20.1.10.76, ST_TextShapeType), such as textArchUp and textWave1. The
// types of text effects of Office Drawing (MS-ODRAW 2.4.24) have the same
// shapes, and internal/odraw bends its WordArt with the same warps. The
// shapes and the defaults of their adjust values follow LibreOffice, which
// draws both. The package draws the warps that it does not know as plain
// text: the rings, the buttons, the curves and the two mixes of inflate and
// deflate.

// Warp maps a point of the text, u from the left and v from the top of its
// box, each from 0 to 1, onto the box of the shape, x from the left and y
// from the top, each from 0 to 1.
type Warp func(u, v float64) (x, y float64)

// TextWarp is a preset text warp of a text body, from a:prstTxWarp.
type TextWarp struct {
	// Preset is the name of the warp, such as "textArchUp".
	Preset string
	// Adjust holds the adjust values adj, adj1 and adj2, as the file gives
	// them. A value that the file does not give is NaN.
	Adjust [2]float64
}

// warpPreset is a preset text warp that the package bends.
type warpPreset struct {
	// arch is set for a warp that puts its text along an arc. Its first
	// value is an angle in degrees, clockwise from the right with y down.
	arch bool
	// def holds the defaults of the values that TextWarpOf takes, as
	// LibreOffice draws them. A value that is not the angle of an arch is a
	// share of the side of the box, from 0 to 1.
	def []float64
	// file holds the defaults of the adjust values in a file of
	// DrawingML, in 100000ths of the side of the box. An adjust value of a
	// file scales the default of def by its share of this default.
	file []float64
}

// warpPresets holds the preset text warps that the package bends, by name.
var warpPresets = map[string]warpPreset{
	"textPlain":            {def: []float64{0.5}, file: []float64{50000}},
	"textStop":             {def: []float64{0.125}, file: []float64{25000}},
	"textTriangle":         {def: []float64{0.5}, file: []float64{50000}},
	"textTriangleInverted": {def: []float64{0.5}, file: []float64{50000}},
	"textChevron":          {def: []float64{0.25}, file: []float64{25000}},
	"textChevronInverted":  {def: []float64{0.75}, file: []float64{75000}},
	"textArchUp":           {arch: true, def: []float64{180}},
	"textArchDown":         {arch: true, def: []float64{0}},
	"textCircle":           {arch: true, def: []float64{-179}},
	"textArchUpPour":       {arch: true, def: []float64{180, 0.25}, file: []float64{0, 50000}},
	"textArchDownPour":     {arch: true, def: []float64{0, 0.25}, file: []float64{0, 50000}},
	"textCirclePour":       {arch: true, def: []float64{-179, 0.25}, file: []float64{0, 50000}},
	"textCascadeUp":        {def: []float64{0.4444}, file: []float64{44444}},
	"textCascadeDown":      {def: []float64{0.4444}, file: []float64{44444}},
	"textWave1":            {def: []float64{0.065}, file: []float64{12500}},
	"textWave2":            {def: []float64{0.065}, file: []float64{12500}},
	"textDoubleWave1":      {def: []float64{0.065}, file: []float64{6250}},
	"textWave4":            {def: []float64{0.065}, file: []float64{6250}},
	"textInflate":          {def: []float64{0.1363}, file: []float64{18750}},
	"textDeflate":          {def: []float64{0.375}, file: []float64{18750}},
	"textInflateBottom":    {def: []float64{0.6917}, file: []float64{60000}},
	"textDeflateBottom":    {def: []float64{0.5313}, file: []float64{50000}},
	"textInflateTop":       {def: []float64{0.3035}, file: []float64{40000}},
	"textDeflateTop":       {def: []float64{0.4688}, file: []float64{50000}},
	"textFadeRight":        {def: []float64{0.3333}, file: []float64{33333}},
	"textFadeLeft":         {def: []float64{0.3333}, file: []float64{33333}},
	"textFadeUp":           {def: []float64{0.3333}, file: []float64{33333}},
	"textFadeDown":         {def: []float64{0.3333}, file: []float64{33333}},
	"textSlantUp":          {def: []float64{0.5556}, file: []float64{55556}},
	"textSlantDown":        {def: []float64{0.5556}, file: []float64{44444}},
	"textCanUp":            {def: []float64{0.8571}, file: []float64{85000}},
	"textCanDown":          {def: []float64{0.1429}, file: []float64{14286}},
}

// WarpDefaults returns the defaults of the values of the preset text warp
// name for TextWarpOf, or nil for a warp that the package does not bend.
func WarpDefaults(name string) []float64 {
	p, ok := warpPresets[name]
	if !ok {
		return nil
	}
	return p.def
}

// IsArch reports whether the preset text warp name puts its text along an
// arc, whose first value is an angle.
func IsArch(name string) bool {
	return warpPresets[name].arch
}

// parseTextWarp reads a:prstTxWarp.
func parseTextWarp(n roxmltree.Node) TextWarp {
	w := TextWarp{Preset: attr(n, "prst", ""), Adjust: [2]float64{math.NaN(), math.NaN()}}
	if e, ok := child(n, "avLst"); ok {
		for gd := range e.Children() {
			if !gd.IsElement() || gd.TagName().Name() != "gd" {
				continue
			}
			v, ok := guideValue(attr(gd, "fmla", ""))
			if !ok {
				continue
			}
			switch attr(gd, "name", "") {
			case "adj", "adj1":
				w.Adjust[0] = v
			case "adj2":
				w.Adjust[1] = v
			}
		}
	}
	return w
}

// guideValue returns the value of a formula "val n" of a guide.
func guideValue(f string) (float64, bool) {
	const prefix = "val "
	if len(f) <= len(prefix) || f[:len(prefix)] != prefix {
		return 0, false
	}
	v, ok := number(f[len(prefix):])
	return v, ok && !math.IsInf(v, 0)
}

// values returns the values of the warp w for TextWarpOf, or nil for a warp
// that the package does not bend. The angle of an arch is in 60000ths of
// a degree, and the other values scale the defaults of LibreOffice.
func (w TextWarp) values() []float64 {
	p, ok := warpPresets[w.Preset]
	if !ok {
		return nil
	}
	v := make([]float64, len(p.def))
	for i, def := range p.def {
		v[i] = def
		a := w.Adjust[min(i, len(w.Adjust)-1)]
		if math.IsNaN(a) {
			continue
		}
		switch {
		case i == 0 && p.arch:
			v[i] = a / 60000
		case i < len(p.file) && p.file[i] != 0:
			v[i] = min(max(def*a/p.file[i], 0), 1)
		}
	}
	return v
}

// envelope returns the warp that puts the text between the curves top and
// bottom, which give a y for each x.
func envelope(top, bottom func(u float64) float64) Warp {
	return func(u, v float64) (float64, float64) {
		t := top(u)
		return u, t + v*(bottom(u)-t)
	}
}

// flat returns the curve of a line at y.
func flat(y float64) func(float64) float64 {
	return func(float64) float64 { return y }
}

// peak returns the curve from y+a at the ends to y in the middle, in
// straight lines.
func peak(y, a float64) func(float64) float64 {
	return func(u float64) float64 { return y + a*math.Abs(2*u-1) }
}

// stop returns the curve from y+a at the ends to y from a third to two
// thirds of the width, in straight lines, as the side of an octagon.
func stop(y, a float64) func(float64) float64 {
	return func(u float64) float64 { return y + a*max(1-3*u, 3*u-2, 0) }
}

// bulge returns the curve from y+a at the ends to y in the middle, along a
// parabola.
func bulge(y, a float64) func(float64) float64 {
	return func(u float64) float64 { return y + a*(2*u-1)*(2*u-1) }
}

// wave returns the curve of n periods of a sine wave about y, which goes
// up by a first.
func wave(y, a, n float64) func(float64) float64 {
	return func(u float64) float64 { return y - a*math.Sin(2*math.Pi*n*u) }
}

// slope returns the straight curve from y0 at the left to y1 at the right.
func slope(y0, y1 float64) func(float64) float64 {
	return func(u float64) float64 { return y0 + (y1-y0)*u }
}

// fade returns the warp that narrows the text toward the top, or toward
// the bottom when down is set, by a of the width on each side.
func fade(a float64, down bool) Warp {
	return func(u, v float64) (float64, float64) {
		f := 1 - v
		if down {
			f = v
		}
		return 0.5 + (u-0.5)*(1-2*a*f), v
	}
}

// arc returns the warp that puts the text along the ellipse of the box,
// over span radians about the direction mid, which is counterclockwise
// from the right. The text goes clockwise over the top when up is set, and
// counterclockwise under the bottom when it is not. The top of the glyphs
// points out of the ellipse over the top, and into it under the bottom.
// The text takes the band of the share t of the radius at the edge of the
// ellipse.
func arc(mid, span, t float64, up bool) Warp {
	return func(u, v float64) (float64, float64) {
		theta, rho := mid+span/2-span*u, 1-t*v
		if !up {
			theta, rho = mid-span/2+span*u, 1-t*(1-v)
		}
		return 0.5 + 0.5*rho*math.Cos(theta), 0.5 - 0.5*rho*math.Sin(theta)
	}
}

// arcSweep returns the span in radians of an arc whose text is symmetric
// about the direction mid, in degrees clockwise from the right with y
// down, and starts at the angle a in degrees.
func arcSweep(mid, a float64) float64 {
	d := math.Mod(a-mid, 360)
	switch {
	case d > 180:
		d -= 360
	case d <= -180:
		d += 360
	}
	if math.IsNaN(d) {
		return math.Pi
	}
	return min(2*math.Abs(d), 360) * math.Pi / 180
}

// The bands of the text along an arc: at most maxBand of the radius, and
// at least minBand.
const (
	maxBand = 0.6
	minBand = 0.05
)

// curveBand returns the band of a line of text along an arc of span
// radians around the box of w by h points, for a text whose height is
// aspect times its width: the text keeps its shape.
func curveBand(span, aspect, w, h float64) float64 {
	r := min(w, h) / 2
	if !(r > 0) {
		return minBand
	}
	// the length of the arc on the ellipse, with the mean of its radii
	length := span * (w + h) / 4
	t := length * aspect / r
	if math.IsNaN(t) {
		return minBand
	}
	return min(max(t, minBand), maxBand)
}

// pourBand returns the band of a warp that pours its text into the ring
// between the edge of the ellipse and the inner radius a, as a share of the
// side of the box.
func pourBand(a float64) float64 {
	return min(max(1-2*a, minBand), 1)
}

// TextWarpOf returns the preset text warp name with the values v, in a box
// of w by h points, for a text whose height is aspect times its width, or
// nil for a warp that draws its text plain. v holds the values of
// WarpDefaults, and a missing value takes its default.
func TextWarpOf(name string, v []float64, aspect, w, h float64) Warp {
	p, ok := warpPresets[name]
	if !ok {
		return nil
	}
	val := func(i int) float64 {
		if i < len(v) && !math.IsNaN(v[i]) {
			return v[i]
		}
		return p.def[i]
	}
	a := val(0)
	switch name {
	case "textPlain":
		return envelope(flat(0), flat(1))
	case "textStop":
		return envelope(stop(0, a), stop(1, -a))
	case "textTriangle":
		return envelope(peak(0, a), flat(1))
	case "textTriangleInverted":
		return envelope(flat(0), peak(1, a-1))
	case "textChevron":
		return envelope(peak(0, a), peak(1-a, a))
	case "textChevronInverted":
		return envelope(peak(1-a, a-1), peak(1, a-1))
	case "textArchUp":
		span := arcSweep(270, a)
		return arc(math.Pi/2, span, curveBand(span, aspect, w, h), true)
	case "textArchDown":
		span := arcSweep(90, a)
		return arc(-math.Pi/2, span, curveBand(span, aspect, w, h), false)
	case "textCircle":
		span := arcSweep(0, a)
		return arc(0, span, curveBand(span, aspect, w, h), true)
	case "textArchUpPour":
		return arc(math.Pi/2, arcSweep(270, a), pourBand(val(1)), true)
	case "textArchDownPour":
		return arc(-math.Pi/2, arcSweep(90, a), pourBand(val(1)), false)
	case "textCirclePour":
		return arc(0, arcSweep(0, a), pourBand(val(1)), true)
	case "textCascadeUp":
		return envelope(slope((1-a)/4, 0), slope(1, a))
	case "textCascadeDown":
		return envelope(slope(0, (1-a)/4), slope(a, 1))
	case "textWave1":
		return envelope(wave(a, a, 1), wave(1-a, a, 1))
	case "textWave2":
		return envelope(wave(a, -a, 1), wave(1-a, -a, 1))
	case "textDoubleWave1":
		return envelope(wave(a, a, 2), wave(1-a, a, 2))
	case "textWave4":
		return envelope(wave(a, -a, 2), wave(1-a, -a, 2))
	case "textInflate":
		return envelope(bulge(0, a), bulge(1, -a))
	case "textDeflate":
		return envelope(bulge(a, -a), bulge(1-a, a))
	case "textInflateBottom":
		return envelope(flat(0), bulge(1, a-1))
	case "textDeflateBottom":
		return envelope(flat(0), bulge(a, 1-a))
	case "textInflateTop":
		return envelope(bulge(0, a), flat(1))
	case "textDeflateTop":
		return envelope(bulge(a, -a), flat(1))
	case "textFadeRight":
		return envelope(slope(0, a), slope(1, 1-a))
	case "textFadeLeft":
		return envelope(slope(a, 0), slope(1-a, 1))
	case "textFadeUp":
		return fade(a, false)
	case "textFadeDown":
		return fade(a, true)
	case "textSlantUp":
		return envelope(slope(a, 0), slope(1, 1-a))
	case "textSlantDown":
		return envelope(slope(0, 1-a), slope(a, 1))
	case "textCanUp":
		return envelope(bulge(0, 1-a), bulge(a, 1-a))
	case "textCanDown":
		return envelope(bulge(a, -a), bulge(1, -a))
	}
	return nil
}

// warpSteps bounds the pieces of a segment of an outline, which the warp
// bends as lines.
const (
	warpSteps = 32
	// warpStep is the length of a piece, as a share of the longer side of
	// the box
	warpStep = 1.0 / 128
)

// WarpPath returns the path p in the box of w by h points, bent by the
// warp wp. It cuts each segment into short lines, so that a straight
// segment follows the curve of the warp.
func WarpPath(p *okage.Path, wp Warp, w, h float64) (*okage.Path, bool) {
	step := max(w, h) * warpStep
	at := func(pt okage.Point) (float32, float32) {
		x, y := wp(float64(pt.X)/w, float64(pt.Y)/h)
		return float32(x * w), float32(y * h)
	}
	pieces := func(pts ...okage.Point) int {
		l := 0.0
		for i := 1; i < len(pts); i++ {
			l += math.Hypot(float64(pts[i].X-pts[i-1].X), float64(pts[i].Y-pts[i-1].Y))
		}
		n := math.Ceil(l / step)
		if math.IsNaN(n) {
			return 1
		}
		return int(min(max(n, 1), warpSteps))
	}
	pb := okage.NewPathBuilder()
	var last okage.Point
	it := p.Segments()
	for {
		seg, ok := it.Next()
		if !ok {
			break
		}
		pts := seg.Points
		switch seg.Kind {
		case okage.PathSegmentMoveTo:
			pb.MoveTo(at(pts[0]))
			last = pts[0]
		case okage.PathSegmentLineTo:
			n := pieces(last, pts[0])
			for k := 1; k <= n; k++ {
				pb.LineTo(at(lerp(last, pts[0], float32(k)/float32(n))))
			}
			last = pts[0]
		case okage.PathSegmentQuadTo:
			n := pieces(last, pts[0], pts[1])
			for k := 1; k <= n; k++ {
				pb.LineTo(at(quadAt(last, pts[0], pts[1], float32(k)/float32(n))))
			}
			last = pts[1]
		case okage.PathSegmentCubicTo:
			n := pieces(last, pts[0], pts[1], pts[2])
			for k := 1; k <= n; k++ {
				pb.LineTo(at(cubicAt(last, pts[0], pts[1], pts[2], float32(k)/float32(n))))
			}
			last = pts[2]
		case okage.PathSegmentClose:
			pb.Close()
		}
	}
	return pb.Finish()
}

// lerp returns the point the share t of the way from a to b.
func lerp(a, b okage.Point, t float32) okage.Point {
	return okage.PointFromXY(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t)
}

// quadAt returns the point at t of the quadratic curve from a over c to b.
func quadAt(a, c, b okage.Point, t float32) okage.Point {
	return lerp(lerp(a, c, t), lerp(c, b, t), t)
}

// cubicAt returns the point at t of the cubic curve from a over c1 and c2
// to b.
func cubicAt(a, c1, c2, b okage.Point, t float32) okage.Point {
	return lerp(quadAt(a, c1, c2, t), quadAt(c1, c2, b, t), t)
}

// waveShapes maps the preset text warps whose curves are the top and the
// bottom of a preset shape onto that shape. The second warp of each pair
// waves the other way.
var waveShapes = map[string]struct {
	shape string
	flip  bool
}{
	"textWave1":       {"wave", false},
	"textWave2":       {"wave", true},
	"textDoubleWave1": {"doubleWave", false},
	"textWave4":       {"doubleWave", true},
}

// waveSteps is the number of the points of a curve of a wave.
const waveSteps = 64

// waveWarp returns the warp of the preset text warp tw in a box of w by h
// points, whose curves are the top and the bottom edges of the preset shape
// wave or doubleWave with the same adjust values (ECMA-376 Part 1, 20.1.10.56
// and 20.1.10.76): the height of the wave, and its shift, which slants the
// text. It returns nil when tw is not such a warp.
func waveWarp(tw TextWarp, w, h float64) Warp {
	ws, ok := waveShapes[tw.Preset]
	if !ok {
		return nil
	}
	g, ok := Preset(ws.shape)
	if !ok {
		return nil
	}
	var adjust []Guide
	for i, name := range [...]string{"adj1", "adj2"} {
		if a := tw.Adjust[i]; !math.IsNaN(a) {
			adjust = append(adjust, AdjustValue(name, a))
		}
	}
	s, err := g.Evaluate(w, h, adjust)
	if err != nil || len(s.Paths) == 0 {
		return nil
	}
	// the curves before the line are the top edge, from the left, and the
	// curves after it are the bottom edge, from the right
	var top, bottom []okage.Point
	edge := &top
	var last okage.Point
	it := s.Paths[0].Path.Segments()
	for {
		seg, ok := it.Next()
		if !ok {
			break
		}
		pts := seg.Points
		switch seg.Kind {
		case okage.PathSegmentMoveTo:
			last = pts[0]
			*edge = append(*edge, last)
		case okage.PathSegmentLineTo:
			edge = &bottom
			last = pts[0]
			*edge = append(*edge, last)
		case okage.PathSegmentCubicTo:
			for k := 1; k <= waveSteps; k++ {
				*edge = append(*edge, cubicAt(last, pts[0], pts[1], pts[2], float32(k)/waveSteps))
			}
			last = pts[2]
		}
	}
	if len(top) < 2 || len(bottom) < 2 {
		return nil
	}
	for i, j := 0, len(bottom)-1; i < j; i, j = i+1, j-1 {
		bottom[i], bottom[j] = bottom[j], bottom[i]
	}
	if ws.flip {
		flipEdge(top)
		flipEdge(bottom)
	}
	return func(u, v float64) (float64, float64) {
		tx, ty := edgeAt(top, u)
		bx, by := edgeAt(bottom, u)
		return (tx + v*(bx-tx)) / w, (ty + v*(by-ty)) / h
	}
}

// flipEdge mirrors the curve of a wave about the line through its ends, so
// that it waves the other way.
func flipEdge(pts []okage.Point) {
	a, b := pts[0], pts[len(pts)-1]
	for i, p := range pts {
		t := float32(i) / float32(len(pts)-1)
		y := a.Y + (b.Y-a.Y)*t
		pts[i].Y = 2*y - p.Y
	}
}

// edgeAt returns the point of the curve pts at the share u of the way
// across it, from its first point to its last.
func edgeAt(pts []okage.Point, u float64) (float64, float64) {
	x0, x1 := float64(pts[0].X), float64(pts[len(pts)-1].X)
	x := x0 + u*(x1-x0)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		if (float64(a.X) <= x) == (x <= float64(b.X)) || i == len(pts)-1 {
			f := 0.0
			if d := float64(b.X - a.X); d != 0 {
				f = min(max((x-float64(a.X))/d, 0), 1)
			}
			return x, float64(a.Y) + f*float64(b.Y-a.Y)
		}
	}
	return x, float64(pts[0].Y)
}
