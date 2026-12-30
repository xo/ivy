package layout

import (
	"github.com/xo/okage"
	"github.com/xo/okage/tinycss2"
)

// RectGradient is the gradient of the function -ivy-rect-gradient() of
// -ivy-text-gradient: a gradient along the path "rect" of DrawingML, which
// PowerPoint draws for a gradient fill of text along the paths "rect" and
// "shape". The first stop is on the edge of the focus, a rectangle of the
// box, and the last stop on the edge of the box.
//
// Port: upstream has no -ivy-text-gradient.
type RectGradient struct {
	// Focus is the left, top, right and bottom edges of the focus, as
	// fractions of the width and the height of the box.
	Focus [4]float64
	// Positions are the positions of the stops from 0 to 1, in order, and
	// Colors their colors.
	Positions []float64
	Colors    []okage.Color
}

func (*RectGradient) isValue() {}

// GetIntrinsicSize satisfies Image. The gradient has no intrinsic size.
func (g *RectGradient) GetIntrinsicSize(_, _ float64) IntrinsicSize {
	return IntrinsicSize{}
}

// parseRectGradient parses the function token
// -ivy-rect-gradient(<left> <top> <right> <bottom>, <color> <percentage>,
// ...), whose first four percentages are the edges of the focus from the
// left and the top of the box, followed by at least two color stops with
// their positions. It returns false for another token.
func parseRectGradient(token tinycss2.Node) (*RectGradient, bool) {
	f := newFunction(token)
	if !f.ok || f.name != "-ivy-rect-gradient" {
		return nil, false
	}
	groups := f.splitCommaGroups(false)
	if len(groups) < 3 || len(groups[0]) != 4 {
		return nil, false
	}
	g := &RectGradient{}
	for i, tok := range groups[0] {
		v, ok := rectPercentage(tok)
		if !ok {
			return nil, false
		}
		g.Focus[i] = min(max(v, 0), 1)
	}
	last := 0.0
	for _, tokens := range groups[1:] {
		if len(tokens) != 2 {
			return nil, false
		}
		c, ok := parseColorToken(tokens[0]).(Color)
		if !ok || c.Color == nil {
			return nil, false
		}
		pos, ok := rectPercentage(tokens[1])
		if !ok {
			return nil, false
		}
		// a stop before the one before it moves to it, as in CSS
		pos = max(min(max(pos, 0), 1), last)
		last = pos
		r, gr, b, alpha := srgbOf(c.Color)
		oc, ok := okage.ColorFromRGBA(float32(r), float32(gr), float32(b), float32(alpha))
		if !ok {
			return nil, false
		}
		g.Positions = append(g.Positions, pos)
		g.Colors = append(g.Colors, oc)
	}
	return g, true
}

// rectPercentage returns the value of a token of a percentage as a fraction.
func rectPercentage(token tinycss2.Node) (float64, bool) {
	d, ok := getLength(token, true, true).(Dimension)
	if !ok || d.Unit != "%" {
		return 0, false
	}
	return d.Value / 100, true
}

// shader returns the shader of g stretched over box (x, y, width, height),
// at the alpha from 0 to 1.
func (g *RectGradient) shader(box [4]float64, alpha float64) (okage.Shader, bool) {
	ts := okage.TransformFromTranslate(float32(box[0]), float32(box[1])).PreScale(float32(box[2]), float32(box[3]))
	colors := g.Colors
	if alpha < 1 {
		colors = make([]okage.Color, len(g.Colors))
		for i, c := range g.Colors {
			colors[i] = okage.ColorFromRGBAUnchecked(c.Red(), c.Green(), c.Blue(), c.Alpha()*float32(alpha))
		}
	}
	f := g.Focus
	return RectMesh(g.Positions, colors, f[0], f[1], max(f[0], f[2]), max(f[1], f[3]), ts)
}

// rectMargin is the size of the band around the box of a gradient of the
// path "rect", in units of the box, that takes the color of the last stop.
// A stroke or a path that goes out of the box draws there.
const rectMargin = 1000

// RectMesh returns the shader of a gradient of the path "rect" of
// DrawingML over the unit square, which ts maps onto the box. pos are the
// positions of the stops from 0 to 1, in order, and colors their colors.
// The focus is the rectangle from l, t to r, b in the unit square. The
// first stop is on the edge of the focus, and the last one on the edge of
// the box. A stop between them is on the rectangle that is that fraction
// of the way from the focus to the box. Lines from the corners of the
// focus to the corners of the box join the four sides, as PowerPoint draws
// them.
//
// In each of the four parts between the focus and the box, the fraction is
// linear in the distance from the side of the focus. A mesh of triangles
// with a color at each corner then draws each band between two stops
// exactly. It returns false without two stops.
//
// Port: upstream has no -ivy-text-gradient.
func RectMesh(pos []float64, colors []okage.Color, l, t, r, b float64, ts okage.Transform) (okage.Shader, bool) {
	if len(pos) < 2 || len(pos) != len(colors) {
		return nil, false
	}
	type stop struct {
		pos   float64
		color okage.Color
	}
	stops := make([]stop, 0, len(pos)+2)
	if pos[0] > 0 {
		stops = append(stops, stop{0, colors[0]})
	}
	for i := range pos {
		stops = append(stops, stop{pos[i], colors[i]})
	}
	if pos[len(pos)-1] < 1 {
		stops = append(stops, stop{1, colors[len(colors)-1]})
	}
	if l > r {
		l, r = (l+r)/2, (l+r)/2
	}
	if t > b {
		t, b = (t+b)/2, (t+b)/2
	}
	type pt struct{ x, y float64 }
	at := func(p pt) okage.Point {
		return okage.PointFromXY(float32(p.x), float32(p.y))
	}
	lerp := func(p, q pt, s float64) okage.Point {
		return at(pt{p.x + (q.x-p.x)*s, p.y + (q.y-p.y)*s})
	}
	vertex := func(p okage.Point, c okage.Color) okage.MeshVertex {
		return okage.MeshVertex{Point: p, Color: c}
	}
	// each side goes from the edge p to the edge q of the focus, and
	// from the corner P to the corner Q of the box
	sides := [4][4]pt{
		{{l, t}, {r, t}, {0, 0}, {1, 0}},
		{{r, t}, {r, b}, {1, 0}, {1, 1}},
		{{r, b}, {l, b}, {1, 1}, {0, 1}},
		{{l, b}, {l, t}, {0, 1}, {0, 0}},
	}
	tris := make([]okage.MeshTriangle, 0, 8*len(stops)+10)
	first, last := stops[0].color, stops[len(stops)-1].color
	// the focus takes the color of the first stop
	tris = append(tris,
		okage.MeshTriangle{vertex(at(pt{l, t}), first), vertex(at(pt{r, t}), first), vertex(at(pt{r, b}), first)},
		okage.MeshTriangle{vertex(at(pt{l, t}), first), vertex(at(pt{r, b}), first), vertex(at(pt{l, b}), first)},
	)
	for _, sd := range sides {
		p, q, cp, cq := sd[0], sd[1], sd[2], sd[3]
		for i := range len(stops) - 1 {
			s0, s1 := stops[i], stops[i+1]
			a0, b0 := lerp(p, cp, s0.pos), lerp(q, cq, s0.pos)
			a1, b1 := lerp(p, cp, s1.pos), lerp(q, cq, s1.pos)
			tris = append(tris,
				okage.MeshTriangle{vertex(a0, s0.color), vertex(b0, s0.color), vertex(b1, s1.color)},
				okage.MeshTriangle{vertex(a0, s0.color), vertex(b1, s1.color), vertex(a1, s1.color)},
			)
		}
		// the band out of the box takes the color of the last stop
		const m = rectMargin
		op := pt{cp.x + (cp.x-0.5)*2*m, cp.y + (cp.y-0.5)*2*m}
		oq := pt{cq.x + (cq.x-0.5)*2*m, cq.y + (cq.y-0.5)*2*m}
		tris = append(tris,
			okage.MeshTriangle{vertex(at(cp), last), vertex(at(cq), last), vertex(at(oq), last)},
			okage.MeshTriangle{vertex(at(cp), last), vertex(at(oq), last), vertex(at(op), last)},
		)
	}
	return okage.NewMeshGradient(tris, ts)
}
