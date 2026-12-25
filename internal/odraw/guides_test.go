package odraw

import (
	"math"
	"testing"
)

// TestFormula checks the formulas of the SG records of MS-ODRAW 2.2.58.
func TestFormula(t *testing.T) {
	const fixed = 65536
	for _, c := range []struct {
		sgf        int
		p1, p2, p3 float64
		exp        float64
	}{
		{sgfSum, 1, 2, 3, 0},
		{sgfProduct, 6, 4, 3, 8},
		{sgfProduct, 6, 4, 0, 0},
		{sgfMid, 2, 6, 0, 4},
		{sgfAbsolute, -5, 0, 0, 5},
		{sgfMin, 2, 6, 0, 2},
		{sgfMax, 2, 6, 0, 6},
		{sgfIf, -1, 2, 3, 3},
		{sgfIf, 1, 2, 3, 2},
		{sgfMod, 3, 4, 0, 5},
		{sgfATan2, 1, 1, 0, 45 * fixed},
		{sgfSin, 10, 90 * fixed, 0, 10},
		{sgfCos, 10, 0, 0, 10},
		{sgfCosATan2, 10, 1, 0, 10},
		{sgfSinATan2, 10, 0, 1, 10},
		{sgfSqrt, 16, 0, 0, 4},
		{sgfSumAngle, 1, 2, 3, 1 + 5*fixed},
		{sgfEllipse, 0, 10, 5, 5},
		{sgfTan, 10, 45 * fixed, 0, 10},
	} {
		if v := formula(c.sgf, c.p1, c.p2, c.p3); math.Abs(v-c.exp) > 1e-6 {
			t.Errorf("formula %d of %g, %g, %g: expected %g, got %g", c.sgf, c.p1, c.p2, c.p3, c.exp, v)
		}
	}
}

// geometry returns the points of the paths of a custom geometry of 100 by
// 100 points with the vertices verts of 8 bytes, the segments segs and the
// formulas sgs.
func geometry(t *testing.T, verts [][2]uint32, segs []uint16, sgs [][4]uint16) [][2]float64 {
	t.Helper()
	var vb []byte
	for _, v := range verts {
		vb = le.AppendUint32(le.AppendUint32(vb, v[0]), v[1])
	}
	return geometryOf(t, vb, 8, segs, sgs)
}

// geometry16 returns the points of the paths of a custom geometry, as
// geometry does, with vertices of 4 bytes.
func geometry16(t *testing.T, verts [][2]uint16, segs []uint16, sgs [][4]uint16) [][2]float64 {
	t.Helper()
	var vb []byte
	for _, v := range verts {
		vb = le.AppendUint16(le.AppendUint16(vb, v[0]), v[1])
	}
	return geometryOf(t, vb, 0xFFF0, segs, sgs)
}

// geometryOf returns the points of the paths of a custom geometry, as
// geometry does, with the vertices vb of the size cb of IMsoArray.
func geometryOf(t *testing.T, vb []byte, cb int, segs []uint16, sgs [][4]uint16) [][2]float64 {
	t.Helper()
	array := func(n, size int, body []byte) []byte {
		b := le.AppendUint16(nil, uint16(n))
		b = le.AppendUint16(b, uint16(n))
		b = le.AppendUint16(b, uint16(size))
		return append(b, body...)
	}
	size := cb
	if cb == 0xFFF0 {
		size = 4
	}
	var sb, gb []byte
	for _, s := range segs {
		sb = le.AppendUint16(sb, s)
	}
	for _, g := range sgs {
		for _, u := range g {
			gb = le.AppendUint16(gb, u)
		}
	}
	complexes := [][]byte{array(len(vb)/size, cb, vb), array(len(segs), 2, sb)}
	ids := []uint16{PropVertices, PropSegmentInfo}
	if len(sgs) > 0 {
		complexes = append(complexes, array(len(sgs), 8, gb))
		ids = append(ids, PropGuides)
	}
	var fopt, data []byte
	for i, id := range ids {
		fopt = le.AppendUint16(fopt, id|0x8000)
		fopt = le.AppendUint32(fopt, uint32(len(complexes[i])))
		data = append(data, complexes[i]...)
	}
	var p Props
	p.Read(append(fopt, data...), len(ids))
	sh := &Shape{Type: 0, Props: p}
	paths, _ := (&Style{}).Geometry(sh, Chain{&sh.Props}, 100, 100)
	var pts [][2]float64
	for _, path := range paths {
		for _, pt := range path.Path.Points() {
			pts = append(pts, [2]float64{float64(pt.X), float64(pt.Y)})
		}
	}
	if len(pts) == 0 {
		t.Fatal("expected a path")
	}
	return pts
}

// TestGuideVertex checks that a vertex takes the value of a formula of
// pGuides: half of the width of the geometry.
func TestGuideVertex(t *testing.T) {
	verts := [][2]uint32{{0, 0}, {guideRef, 21600}}
	segs := []uint16{segMoveTo<<13 | 1, segLineTo<<13 | 1, segEnd << 13}
	// guide 0 is the width of the geometry times 1 divided by 2
	sgs := [][4]uint16{{sgfProduct | sgCalculated1, PropGeoRight, 1, 2}}
	pts := geometry(t, verts, segs, sgs)
	if last := pts[len(pts)-1]; math.Abs(last[0]-50) > 0.01 || math.Abs(last[1]-100) > 0.01 {
		t.Errorf("expected the line to end at 50, 100, got %v", last)
	}
}

// TestSwapsSides checks the rotations whose anchor is the box turned.
func TestSwapsSides(t *testing.T) {
	for _, c := range []struct {
		rot  float64
		swap bool
	}{
		{0, false}, {44, false}, {45, true}, {134, true}, {135, false},
		{225, true}, {315, false}, {-45, false}, {-90, true}, {405, true},
		{math.NaN(), false},
	} {
		if swap := swapsSides(c.rot); swap != c.swap {
			t.Errorf("rotation %g: expected %v, got %v", c.rot, c.swap, swap)
		}
	}
}

// TestArcEscapes checks the arcs of the escapes of a path: from the left
// of the box to its right, the clockwise arc goes over the top, and the
// arc in the other direction goes under the bottom.
func TestArcEscapes(t *testing.T) {
	verts := [][2]uint32{{0, 10800}, {0, 0}, {21600, 21600}, {0, 10800}, {21600, 10800}}
	for _, c := range []struct {
		esc   uint16
		upper bool
	}{
		{escClockwiseArcTo, true},
		{escClockwiseArc, true},
		{escArcTo, false},
		{escArc, false},
	} {
		segs := []uint16{segMoveTo<<13 | 1, segEscape<<13 | c.esc<<8 | 4, segEnd << 13}
		pts := geometry(t, verts, segs, nil)
		top, bottom := math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			top, bottom = min(top, p[1]), max(bottom, p[1])
		}
		if c.upper && (top > 0.5 || bottom > 50.5) {
			t.Errorf("escape %d: expected an arc over the top, got the heights %g to %g", c.esc, top, bottom)
		}
		if !c.upper && (bottom < 99.5 || top < 49.5) {
			t.Errorf("escape %d: expected an arc under the bottom, got the heights %g to %g", c.esc, top, bottom)
		}
		if last := pts[len(pts)-1]; math.Abs(last[0]-100) > 0.01 || math.Abs(last[1]-50) > 0.01 {
			t.Errorf("escape %d: expected the arc to end at 100, 50, got %v", c.esc, last)
		}
	}
}

// nearPoint reports whether the point p is within 0.05 points of x, y.
func nearPoint(p [2]float64, x, y float64) bool {
	return math.Abs(p[0]-x) < 0.05 && math.Abs(p[1]-y) < 0.05
}

// TestAngleEllipse checks the escapes msopathEscapeAngleEllipseTo and
// msopathEscapeAngleEllipse as Word draws them: the angles are in 1/65536
// of a degree, the second one is the sweep, and a positive sweep turns
// counterclockwise.
func TestAngleEllipse(t *testing.T) {
	const fd = 65536
	verts := [][2]uint32{{0, 0}, {10800, 10800}, {4320, 2160}, {0, 90 * fd}}
	// from the right end of the ellipse to its top: 20 points right of
	// the center and 10 points above it
	segs := []uint16{segMoveTo<<13 | 1, segEscape<<13 | escAngleEllipseTo<<8 | 3, segEnd << 13}
	pts := geometry(t, verts, segs, nil)
	if !nearPoint(pts[1], 70, 50) {
		t.Errorf("expected a line from the first point to 70, 50, got %v", pts[1])
	}
	if last := pts[len(pts)-1]; !nearPoint(last, 50, 40) {
		t.Errorf("expected the arc to end at 50, 40, got %v", last)
	}
	for _, p := range pts[2:] {
		if p[1] > 50.01 {
			t.Errorf("expected the arc above the center, got %v", p)
		}
	}
	// a negative sweep turns clockwise, down to the bottom
	sweep := int32(-90 * fd)
	verts[3] = [2]uint32{0, uint32(sweep)}
	segs[1] = segEscape<<13 | escAngleEllipse<<8 | 3
	pts = geometry(t, verts[1:], segs[1:], nil)
	if !nearPoint(pts[0], 70, 50) || !nearPoint(pts[len(pts)-1], 50, 60) {
		t.Errorf("expected an arc from 70, 50 to 50, 60, got %v to %v", pts[0], pts[len(pts)-1])
	}
}

// TestAngleEllipseHugeSweep checks that a sweep of many turns draws one
// full turn, with at most four curves, as D125 asks.
func TestAngleEllipseHugeSweep(t *testing.T) {
	verts := [][2]uint32{{10800, 10800}, {4320, 2160}, {0, 0x7FFFFFFF}}
	segs := []uint16{segEscape<<13 | escAngleEllipse<<8 | 3, segEnd << 13}
	pts := geometry(t, verts, segs, nil)
	// the first point and three points for each curve
	if len(pts) > 1+3*4 {
		t.Errorf("expected at most 4 curves for a sweep of 32767 degrees, got %d points", len(pts))
	}
	if !nearPoint(pts[0], 70, 50) || !nearPoint(pts[len(pts)-1], 70, 50) {
		t.Errorf("expected a full turn from 70, 50, got %v to %v", pts[0], pts[len(pts)-1])
	}
}

// TestQuadrants checks the escapes msopathEscapeEllipticalQuadrantX and
// msopathEscapeEllipticalQuadrantY: the first quarter starts along its
// axis, and the next one along the other axis.
func TestQuadrants(t *testing.T) {
	verts := [][2]uint16{{0, 10800}, {10800, 0}, {21600, 10800}}
	for _, c := range []struct {
		esc uint16
		// the point of the curve that the first control point lies on the
		// side of
		ctrl [2]float64
	}{
		{escQuadrantX, [2]float64{27.6, 50}},
		{escQuadrantY, [2]float64{0, 22.4}},
	} {
		segs := []uint16{segMoveTo<<13 | 1, segEscape<<13 | c.esc<<8 | 2, segEnd << 13}
		pts := geometry16(t, verts, segs, nil)
		if len(pts) != 7 {
			t.Fatalf("escape %d: expected a point and two curves, got %v", c.esc, pts)
		}
		if !nearPoint(pts[1], c.ctrl[0], c.ctrl[1]) {
			t.Errorf("escape %d: expected the first control point at %v, got %v", c.esc, c.ctrl, pts[1])
		}
		if !nearPoint(pts[3], 50, 0) || !nearPoint(pts[6], 100, 50) {
			t.Errorf("escape %d: expected the curves to end at 50, 0 and 100, 50, got %v and %v", c.esc, pts[3], pts[6])
		}
	}
}

// TestQuadraticBezier checks the escape msopathEscapeQuadraticBezier: two
// control points give two curves that meet half way between them.
func TestQuadraticBezier(t *testing.T) {
	verts := [][2]uint32{{0, 21600}, {0, 0}, {21600, 0}, {21600, 21600}}
	segs := []uint16{segMoveTo<<13 | 1, segEscape<<13 | escQuadBezier<<8 | 3, segEnd << 13}
	pts := geometry(t, verts, segs, nil)
	if len(pts) != 7 {
		t.Fatalf("expected a point and two curves, got %v", pts)
	}
	if !nearPoint(pts[3], 50, 0) || !nearPoint(pts[6], 100, 100) {
		t.Errorf("expected the curves to end at 50, 0 and 100, 100, got %v and %v", pts[3], pts[6])
	}
}

// TestGuideVertex16 checks that a coordinate of a vertex of 4 bytes from
// 0x8000 takes the value of a formula.
func TestGuideVertex16(t *testing.T) {
	verts := [][2]uint16{{0, 0}, {0x8000, 21600}}
	segs := []uint16{segMoveTo<<13 | 1, segLineTo<<13 | 1, segEnd << 13}
	sgs := [][4]uint16{{sgfProduct | sgCalculated1, PropGeoRight, 1, 2}}
	pts := geometry16(t, verts, segs, sgs)
	if last := pts[len(pts)-1]; !nearPoint(last, 50, 100) {
		t.Errorf("expected the line to end at 50, 100, got %v", last)
	}
}
