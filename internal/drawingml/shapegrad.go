package drawingml

import (
	"math"
	"slices"

	"github.com/xo/okage"
	"github.com/xo/okage/path"
)

// The bounds of the mesh of a gradient of the path "shape": the most edges
// of the flat outline and the most segments of a curve. shapeOuterScale is
// the size of the band out of each edge, as a scale about the focus.
const (
	maxShapeEdges   = 1024
	maxCurveSteps   = 64
	shapeOuterScale = 1.5
)

// vec is a point of the flat outline of a shape.
type vec struct{ x, y float64 }

func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y} }
func (a vec) add(b vec) vec       { return vec{a.x + b.x, a.y + b.y} }
func (a vec) scale(s float64) vec { return vec{a.x * s, a.y * s} }
func (a vec) cross(b vec) float64 { return a.x*b.y - a.y*b.x }
func (a vec) lerp(b vec, s float64) vec {
	return vec{a.x + (b.x-a.x)*s, a.y + (b.y-a.y)*s}
}

// shapeShader returns the shader of the gradient of the path "shape" in the
// outline p, over the box, as PowerPoint draws it. scale is the number of
// pixels of the device for a unit of the user space.
//
// PowerPoint draws a fan of triangles from the focus, one through the ends
// of each edge of the outline, in the order of the path. In a triangle, the
// color of a point is its place from the focus to the edge: the first stop
// at the focus, and the last one on the edge. A later triangle covers an
// earlier one. A focus rectangle with a size holds the outline shrunk into
// it, in the first stop, and each band goes from an edge of the shrunk
// outline to the edge of the outline. So with the focus in the shape, the lines of one color are
// copies of the outline, scaled about the focus. A focus out of the shape,
// such as the corner of the box of a triangle, stays there, and the
// triangles of the edges that face away from it fill the shape (slide 4 of
// pptx/testdata/path-gradients.pptx). The focus is in the box of the
// outline. A shape with curves whose box has its center out of the shape
// or on its outline, such as a moon, a donut or a blockArc, takes the
// gradient of the path "circle" with the same focus over that box, as
// PowerPoint draws it. A frame, which has no curve, keeps the fan. It
// returns false when the outline gives no mesh.
func (g *Gradient) shapeShader(p *okage.Path, box okage.Rect, scale float64) (okage.Shader, bool) {
	polys := flatten(p, scale)
	edges := 0
	for _, poly := range polys {
		edges += len(poly)
	}
	if edges < 3 || edges > maxShapeEdges {
		return nil, false
	}
	// the focus is in the box of the outline, which can be smaller than
	// the box of the shape, as for a blockArc
	lo, hi := polys[0][0], polys[0][0]
	for _, poly := range polys {
		for _, v := range poly {
			lo = vec{min(lo.x, v.x), min(lo.y, v.y)}
			hi = vec{max(hi.x, v.x), max(hi.y, v.y)}
		}
	}
	if r, ok := okage.RectFromLTRB(float32(lo.x), float32(lo.y), float32(hi.x), float32(hi.y)); ok {
		box = r
	}
	x, y := float64(box.X()), float64(box.Y())
	w, h := max(float64(box.Width()), 1e-3), max(float64(box.Height()), 1e-3)
	center := vec{x + w/2, y + h/2}
	if curved(p) && (!inside(polys, center) || edgeDistance(polys, center) < 0.01*min(w, h)) {
		c := *g
		c.Path = "circle"
		return c.shader(box)
	}
	// the outline shrinks into the focus rectangle, where the first stop
	// is. A focus that is a point shrinks it to that point
	f := g.Focus
	fx0, fx1 := x+unit(f.L)*w, x+(1-unit(f.R))*w
	fy0, fy1 := y+unit(f.T)*h, y+(1-unit(f.B))*h
	// a rectangle whose sides cross is the point at its left or top inset,
	// as PowerPoint draws the path "circle"
	fx1, fy1 = max(fx0, fx1), max(fy0, fy1)
	shrink := func(v vec) vec {
		return vec{fx0 + (v.x-x)/w*(fx1-fx0), fy0 + (v.y-y)/h*(fy1-fy0)}
	}
	return fanMesh(polys, shrink, shrink(center), g.Stops)
}

// fanMesh returns the mesh of a fan of bands, one for each edge of the
// polygons, from the edge that shrink gives for it to the edge, through the
// stops, in the order of the edges. The shrunk polygons, filled from mid,
// take the first stop, and a band out of each edge takes the last one,
// under the fan.
func fanMesh(polys [][]vec, shrink func(vec) vec, mid vec, stops []Stop) (okage.Shader, bool) {
	if len(stops) == 0 {
		return nil, false
	}
	if stops[0].Pos > 0 {
		stops = append([]Stop{{Pos: 0, Color: stops[0].Color}}, stops...)
	}
	if last := stops[len(stops)-1]; last.Pos < 1 {
		stops = append(stops[:len(stops):len(stops)], Stop{Pos: 1, Color: last.Color})
	}
	first, last := stops[0].Color, stops[len(stops)-1].Color
	vertex := func(p vec, c RGBA) okage.MeshVertex {
		return okage.MeshVertex{Point: okage.PointFromXY(float32(p.x), float32(p.y)), Color: c.Okage()}
	}
	quad := func(tris []okage.MeshTriangle, a0, b0, a1, b1 vec, c0, c1 RGBA) []okage.MeshTriangle {
		return append(tris,
			okage.MeshTriangle{vertex(a0, c0), vertex(b0, c0), vertex(b1, c1)},
			okage.MeshTriangle{vertex(a0, c0), vertex(b1, c1), vertex(a1, c1)},
		)
	}
	// the bands out of each edge take the color of the last stop, and the
	// shrunk outline the color of the first one, under the fan, so that the
	// curves of the outline between the points of the flat outline have a
	// color
	var under, fan []okage.MeshTriangle
	for _, poly := range polys {
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			ia, ib := shrink(a), shrink(b)
			if math.Abs(a.sub(ia).cross(b.sub(ia)))+math.Abs(b.sub(ia).cross(ib.sub(ia))) < 1e-9 {
				continue
			}
			oa := ia.add(a.sub(ia).scale(shapeOuterScale))
			ob := ib.add(b.sub(ib).scale(shapeOuterScale))
			under = quad(under, a, b, oa, ob, last, last)
			if math.Abs(ia.sub(mid).cross(ib.sub(mid))) > 1e-9 {
				under = append(under, okage.MeshTriangle{vertex(mid, first), vertex(ia, first), vertex(ib, first)})
			}
			for k := range len(stops) - 1 {
				s0, s1 := stops[k], stops[k+1]
				fan = quad(fan,
					ia.lerp(a, s0.Pos), ib.lerp(b, s0.Pos),
					ia.lerp(a, s1.Pos), ib.lerp(b, s1.Pos),
					s0.Color, s1.Color)
			}
		}
	}
	if len(fan) == 0 {
		return nil, false
	}
	return okage.NewMeshGradient(append(under, fan...), okage.IdentityTransform())
}

// circleFan returns the shader of the path "circle" whose focus f is out of
// the circle c of the radius r, where the last stop is. A point takes its
// place from the focus to the far side of the circle, on the ray from the
// focus, as PowerPoint 2024 draws a focus of l -20% t -20% r 120% b 120%.
// A radial gradient of two circles leaves such a point out of its cone.
func circleFan(f, c vec, r float64, stops []Stop) (okage.Shader, bool) {
	const n = 128
	poly := make([]vec, n)
	for i := range poly {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / n)
		// the polygon holds the circle
		poly[i] = c.add(vec{cos, sin}.scale(r / math.Cos(math.Pi/n)))
	}
	return fanMesh([][]vec{poly}, func(vec) vec { return f }, f, stops)
}

// curved reports whether the path p has a curve.
func curved(p *okage.Path) bool {
	return slices.ContainsFunc(p.Verbs(), func(v path.PathVerb) bool {
		return v == path.PathVerbQuad || v == path.PathVerbCubic
	})
}

// flatten returns the subpaths of p as polygons, with each curve cut into
// segments of about 4 pixels at scale pixels for a unit.
func flatten(p *okage.Path, scale float64) [][]vec {
	if p == nil {
		return nil
	}
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	var polys [][]vec
	var poly []vec
	end := func() {
		if len(poly) >= 3 {
			polys = append(polys, poly)
		}
		poly = nil
	}
	pts := p.Points()
	at := func(i int) vec { return vec{float64(pts[i].X), float64(pts[i].Y)} }
	cur := vec{}
	i := 0
	curve := func(ctrl []vec) {
		length := 0.0
		prev := cur
		for _, c := range ctrl {
			length += math.Hypot(c.x-prev.x, c.y-prev.y)
			prev = c
		}
		n := int(min(maxCurveSteps, max(1, math.Ceil(length*scale/4))))
		p0 := cur
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			var q vec
			if len(ctrl) == 2 {
				a, b := p0.lerp(ctrl[0], t), ctrl[0].lerp(ctrl[1], t)
				q = a.lerp(b, t)
			} else {
				a, b, c := p0.lerp(ctrl[0], t), ctrl[0].lerp(ctrl[1], t), ctrl[1].lerp(ctrl[2], t)
				q = a.lerp(b, t).lerp(b.lerp(c, t), t)
			}
			poly = append(poly, q)
		}
		cur = ctrl[len(ctrl)-1]
	}
	for _, v := range p.Verbs() {
		switch v {
		case path.PathVerbMove:
			if i >= len(pts) {
				return polys
			}
			end()
			cur = at(i)
			poly = append(poly, cur)
			i++
		case path.PathVerbLine:
			if i >= len(pts) {
				return polys
			}
			cur = at(i)
			poly = append(poly, cur)
			i++
		case path.PathVerbQuad:
			if i+2 > len(pts) {
				return polys
			}
			curve([]vec{at(i), at(i + 1)})
			i += 2
		case path.PathVerbCubic:
			if i+3 > len(pts) {
				return polys
			}
			curve([]vec{at(i), at(i + 1), at(i + 2)})
			i += 3
		case path.PathVerbClose:
			end()
		}
		if len(poly) > maxShapeEdges {
			return nil
		}
	}
	end()
	return polys
}

// inside reports whether the point p is in the polygons, by the rule even
// odd.
func inside(polys [][]vec, p vec) bool {
	in := false
	for _, poly := range polys {
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			if (a.y > p.y) != (b.y > p.y) && p.x < a.x+(p.y-a.y)/(b.y-a.y)*(b.x-a.x) {
				in = !in
			}
		}
	}
	return in
}

// edgeDistance returns the distance from the point p to the nearest edge of
// the polygons.
func edgeDistance(polys [][]vec, p vec) float64 {
	best := math.Inf(1)
	for _, poly := range polys {
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			d := b.sub(a)
			t := 0.0
			if l := d.x*d.x + d.y*d.y; l > 0 {
				t = min(1, max(0, (p.sub(a).x*d.x+p.sub(a).y*d.y)/l))
			}
			q := a.lerp(b, t)
			best = min(best, math.Hypot(p.x-q.x, p.y-q.y))
		}
	}
	return best
}
