// This file is not in github.com/mgilbir/gowemf. ivy added it to its copy
// (internal/gowemf/README.md, change 31).

package gowemf

import (
	"math"
	"slices"
)

// The dashes of an EMF+ pen, as GDI+ draws them in round 30 of the review,
// with pens 6 pixels wide:
//
//   - GDI+ dashes a closed figure as an open figure that starts at the
//     start of its closing side, the line from its last point to its first
//     point. If the last point is the first point and ends a line, that
//     line is the closing side. If it ends a curve, the figure has no
//     closing side. The two ends of the open figure take the dash cap, and
//     the figure has no line caps.
//   - A dash ends where its figure ends. GDI+ leaves out a dash that has
//     no length on the figure.
//   - An end of a dash that is less than half a width from the start or
//     the end of an open figure takes the line cap of that end of the
//     figure. The other ends of the dashes take the dash cap. An end of a
//     figure under a custom cap takes the dash cap.

// dashSeg is a line or a cubic curve of a figure, in the destination
// space: the start and the end of a line, or the start, the two control
// points and the end of a curve.
type dashSeg struct {
	pts   [4]Point
	cubic bool
}

// end returns the end of g.
func (g dashSeg) end() Point {
	if g.cubic {
		return g.pts[3]
	}
	return g.pts[1]
}

// at returns the point of g at the parameter t.
func (g dashSeg) at(t float64) Point {
	if g.cubic {
		return cubicAt(g.pts[0], g.pts[1], g.pts[2], g.pts[3], t)
	}
	a, b := g.pts[0], g.pts[1]
	return Point{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t}
}

// dashFigure is a figure of a path.
type dashFigure struct {
	start  Point
	segs   []dashSeg
	closed bool
}

// dashFigures returns the figures of path. A segment after a close starts
// a figure at the start of the closed one.
func dashFigures(path Path) []dashFigure {
	var figs []dashFigure
	k := 0
	var cur, start Point
	fresh := true
	add := func(g dashSeg) {
		if fresh {
			figs = append(figs, dashFigure{start: cur})
			fresh = false
		}
		f := &figs[len(figs)-1]
		f.segs = append(f.segs, g)
		cur = g.end()
	}
	for _, v := range path.Verbs {
		switch v {
		case PathMoveTo:
			cur, start = path.Points[k], path.Points[k]
			figs = append(figs, dashFigure{start: cur})
			fresh = false
			k++
		case PathLineTo:
			add(dashSeg{pts: [4]Point{cur, path.Points[k]}})
			k++
		case PathCubicTo:
			add(dashSeg{pts: [4]Point{cur, path.Points[k], path.Points[k+1], path.Points[k+2]}, cubic: true})
			k += 3
		case PathClose:
			if !fresh {
				figs[len(figs)-1].closed = true
			}
			cur, fresh = start, true
		}
	}
	return figs
}

// seamed returns the closed figure f as the open figure that GDI+ dashes:
// it starts with the closing side.
func (f dashFigure) seamed() dashFigure {
	if !f.closed || len(f.segs) == 0 {
		return f
	}
	segs := f.segs
	last := segs[len(segs)-1]
	var closing dashSeg
	switch end := last.end(); {
	case end != f.start:
		closing = dashSeg{pts: [4]Point{end, f.start}}
	case !last.cubic && len(segs) > 1:
		closing, segs = last, segs[:len(segs)-1]
	default:
		return dashFigure{start: f.start, segs: segs}
	}
	return dashFigure{start: closing.pts[0], segs: append([]dashSeg{closing}, segs...)}
}

// appendTo appends the open figure f to path.
func (f dashFigure) appendTo(path *Path) {
	path.Verbs = append(path.Verbs, PathMoveTo)
	path.Points = append(path.Points, f.start)
	for _, g := range f.segs {
		if g.cubic {
			path.Verbs = append(path.Verbs, PathCubicTo)
			path.Points = append(path.Points, g.pts[1], g.pts[2], g.pts[3])
			continue
		}
		path.Verbs = append(path.Verbs, PathLineTo)
		path.Points = append(path.Points, g.pts[1])
	}
}

// seamedPath returns path with each closed figure as the open figure that
// GDI+ dashes.
func seamedPath(path Path) Path {
	if !slices.Contains(path.Verbs, PathClose) {
		return path
	}
	var out Path
	for _, f := range dashFigures(path) {
		f.seamed().appendTo(&out)
	}
	return out
}

// splitCubic splits the curve p at the parameter t.
func splitCubic(p [4]Point, t float64) (left, right [4]Point) {
	mix := func(a, b Point) Point { return Point{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t} }
	ab, bc, cd := mix(p[0], p[1]), mix(p[1], p[2]), mix(p[2], p[3])
	abc, bcd := mix(ab, bc), mix(bc, cd)
	m := mix(abc, bcd)
	return [4]Point{p[0], ab, abc, m}, [4]Point{m, bcd, cd, p[3]}
}

// subCubic returns the part of the curve p from the parameter t0 to t1.
func subCubic(p [4]Point, t0, t1 float64) [4]Point {
	if t1 < 1 {
		p, _ = splitCubic(p, t1)
	}
	if t0 > 0 && t1 > 0 {
		_, p = splitCubic(p, t0/t1)
	}
	return p
}

// capTriangle is the triangle cap among the line caps of strokeDashes: the
// triangle dash cap, or the triangle line cap of a dashed pen (change 32).
// It is never a cap of a stroke of the backend.
const capTriangle = CapFlat + 1

// lineCaps returns the line caps of the start and the end of the open
// figures of s.
func (s *Stroke) lineCaps() [2]LineCap {
	end := s.EndCap
	if end == 0 {
		end = s.Cap
	}
	return [2]LineCap{s.Cap, end}
}

// plusDashes strokes path with the dashed pen s. capped says that the
// start or the end of each open figure has a custom cap. closedOffset is
// the dash offset of the closed figures, which a custom cap does not move.
// grouped says that the caller drew the pen in a group of beginShape.
func (p *player) plusDashes(r Record, path Path, s *Stroke, capped [2]bool, closedOffset float64, grouped bool) (err error) {
	if s.dashCap != 0 {
		// ivy: GDI+ draws each dash with the round or the triangle cap of
		// a closed figure one width later than on an open line (change
		// 30)
		closedOffset -= s.Width
	}
	caps := s.lineCaps()
	plain := s.dashCap == 0 && (capped[0] || caps[0] == CapFlat) && (capped[1] || caps[1] == CapFlat)
	if plain && (closedOffset == s.DashOffset || !slices.Contains(path.Verbs, PathClose)) {
		// a stroke of the backend gives these dashes
		return p.backend.StrokePath(seamedPath(path), *s, p.plusCurrentClip())
	}
	if !grouped && paintTranslucent(&s.Paint) && (s.dashCap == plusDashCapTriangle || p.canShape(&s.Paint)) {
		// ivy: the dashes, their caps and their triangles go into a
		// group, so that they do not blend with each other where they
		// overlap (changes 30 and 31)
		paint, end, err := p.beginShape(r, s.Paint, "EMF+ triangle dash cap with translucent paint")
		if err != nil {
			return err
		}
		defer func() {
			if e := end(); err == nil {
				err = e
			}
		}()
		opaque := *s
		opaque.Paint = paint
		s = &opaque
	}
	return p.strokeDashes(r, path, s, capped, closedOffset)
}

// strokeDashes strokes path with the dashed pen s, dash by dash, so that
// each end of a dash takes its own cap. The backend strokes the dashes with
// flat caps, and Play fills the other caps.
func (p *player) strokeDashes(r Record, path Path, s *Stroke, capped [2]bool, closedOffset float64) error {
	clip := p.plusCurrentClip()
	toPen, ok := invertMatrix(s.Transform)
	pattern := s.Dashes
	if len(pattern)%2 == 1 {
		pattern = append(slices.Clone(pattern), pattern...)
	}
	period := 0.0
	for _, v := range pattern {
		if !(v >= 0) {
			period = math.NaN()
			break
		}
		period += v
	}
	if !ok || !(period > 0) || !finite(period) || !(s.Width > 0) || !finite(closedOffset) {
		// a stroke of the backend draws a pen that has no dashes to
		// place. It has no triangle cap
		plain := *s
		if plain.Cap == capTriangle {
			plain.Cap = CapFlat
		}
		if plain.EndCap == capTriangle {
			plain.EndCap = CapFlat
		}
		return p.backend.StrokePath(path, plain, clip)
	}
	half := s.Width / 2
	limit := p.options.MaxPathPoints
	// the dashes, which the backend strokes with flat caps, and the shapes
	// of their caps
	dashes := pathBuilder{limit: limit}
	ends := pathBuilder{limit: limit}
	sh := shape{&ends, s.Transform}
	dashCap := CapFlat
	switch s.dashCap {
	case plusDashCapRound:
		dashCap = CapRound
	case plusDashCapTriangle:
		dashCap = capTriangle
	}
	lineCaps := s.lineCaps()
	// addCap adds the cap c at the point at of the pen space, which points
	// along the unit u, and goes back into its dash by into, so that no
	// seam shows between the two
	addCap := func(c LineCap, at, u Point, into float64) {
		if c == CapFlat {
			return
		}
		n := Point{-u.Y * half, u.X * half}
		back := Point{at.X - u.X*into, at.Y - u.Y*into}
		sh.moveTo(Point{back.X + n.X, back.Y + n.Y})
		sh.lineTo(Point{at.X + n.X, at.Y + n.Y})
		switch c {
		case CapRound:
			t0, tu := math.Atan2(-n.Y, n.X), math.Atan2(-u.Y, u.X)
			d := math.Remainder(tu-t0, 2*math.Pi)
			sh.arc(at, Point{half, half}, t0, 2*d)
		case CapSquare:
			sh.lineTo(Point{at.X + n.X + u.X*half, at.Y + n.Y + u.Y*half})
			sh.lineTo(Point{at.X - n.X + u.X*half, at.Y - n.Y + u.Y*half})
		default:
			sh.lineTo(Point{at.X + u.X*half, at.Y + u.Y*half})
		}
		sh.lineTo(Point{at.X - n.X, at.Y - n.Y})
		sh.lineTo(Point{back.X - n.X, back.Y - n.Y})
		ends.close()
	}
	// a step is a piece of a segment, from the parameter t0 to t1, from a
	// to b in the pen space, with the length of the figure at its start
	type step struct {
		seg    int
		t0, t1 float64
		a, b   Point
		from   float64
		length float64
	}
	var steps []step
	for _, fig := range dashFigures(path) {
		offset := s.DashOffset
		line := [2]bool{!capped[0], !capped[1]}
		if fig.closed {
			fig, offset, line = fig.seamed(), closedOffset, [2]bool{}
		}
		steps = steps[:0]
		total := 0.0
		for i, g := range fig.segs {
			n := 1
			if g.cubic {
				n = cubicSteps(g.pts[0], g.pts[1], g.pts[2], g.pts[3])
			}
			prev := toPen.Apply(g.pts[0])
			for j := 1; j <= n; j++ {
				t := float64(j) / float64(n)
				q := toPen.Apply(g.at(t))
				l := math.Hypot(q.X-prev.X, q.Y-prev.Y)
				if l > 0 && finite(l) {
					steps = append(steps, step{i, float64(j-1) / float64(n), t, prev, q, total, l})
					total += l
				}
				prev = q
			}
		}
		if len(steps) == 0 || !finite(total) {
			continue
		}
		if float64(len(pattern))*(total/period+1) > float64(limit) {
			return failure(r.Offset, "path points", ErrLimit)
		}
		// locate returns the step at the length d of the figure: the
		// step that starts at d for the start of a dash, and the step that
		// ends at d for its end
		locate := func(d float64, start bool) int {
			k, _ := slices.BinarySearchFunc(steps, d, func(st step, d float64) int {
				if e := st.from + st.length; e < d || start && e == d {
					return -1
				}
				return 1
			})
			return min(k, len(steps)-1)
		}
		// place returns the segment and its parameter at the length d
		// in the step k, the point in the pen space, and the direction
		// of the step
		place := func(k int, d float64) (int, float64, Point, Point) {
			st := steps[k]
			f := min(max((d-st.from)/st.length, 0), 1)
			u := Point{(st.b.X - st.a.X) / st.length, (st.b.Y - st.a.Y) / st.length}
			at := Point{st.a.X + (st.b.X-st.a.X)*f, st.a.Y + (st.b.Y-st.a.Y)*f}
			return st.seg, st.t0 + (st.t1-st.t0)*f, at, u
		}
		pos := -math.Mod(math.Mod(offset, period)+period, period)
		for i := 0; pos < total; i = (i + 2) % len(pattern) {
			a, e := pos, pos+pattern[i]
			pos = e + pattern[i+1]
			a, e = max(a, 0), min(e, total)
			if !(e > a) {
				continue
			}
			sc, ec := dashCap, dashCap
			if line[0] && a < half {
				sc = lineCaps[0]
			}
			if line[1] && total-e < half {
				ec = lineCaps[1]
			}
			s0, t0, pa, ua := place(locate(a, true), a)
			s1, t1, pe, ue := place(locate(e, false), e)
			dashes.moveTo(fig.segs[s0].at(t0))
			for k := s0; k <= s1; k++ {
				g := fig.segs[k]
				from, to := 0.0, 1.0
				if k == s0 {
					from = t0
				}
				if k == s1 {
					to = t1
				}
				if g.cubic {
					c := subCubic(g.pts, from, to)
					dashes.cubicTo(c[1], c[2], c[3])
				} else {
					dashes.lineTo(g.at(to))
				}
			}
			into := min(s.Width/8, e-a)
			addCap(sc, pa, Point{-ua.X, -ua.Y}, into)
			addCap(ec, pe, ue, into)
			if dashes.err || ends.err {
				return failure(r.Offset, "path points", ErrLimit)
			}
		}
	}
	dash := *s
	dash.Dash, dash.Dashes, dash.DashOffset, dash.dashCap = DashSolid, nil, 0, 0
	dash.Cap, dash.EndCap = CapFlat, 0
	if len(dashes.path.Verbs) != 0 {
		if err := p.backend.StrokePath(dashes.path, dash, clip); err != nil {
			return err
		}
	}
	if len(ends.path.Verbs) == 0 {
		return nil
	}
	return p.backend.FillPath(ends.path, NonZero, s.Paint, clip)
}

// canShape reports whether beginShape can draw the paint p as one shape.
func (p *player) canShape(paint *Paint) bool {
	if !paintTranslucent(paint) {
		return true
	}
	if paint.Kind == PaintSolid {
		_, ok := backendAs[GroupBackend](p.backend)
		return ok
	}
	_, ok := backendAs[KnockoutBackend](p.backend)
	return ok
}

// beginShape starts a group in which the shapes of one pen draw as one
// shape, if its paint is translucent. GDI+ draws the line, the dashes and
// the caps of a pen as one shape, so a translucent paint covers each pixel
// once where they overlap. A solid color goes onto a layer with its
// opacity, and the shapes take the opaque color. Another paint goes into a
// knockout group. beginShape returns the paint to draw with and the
// function that ends the group, and reports what when the backend can do
// neither (changes 26, 30 and 31).
func (p *player) beginShape(r Record, paint Paint, what string) (Paint, func() error, error) {
	none := func() error { return nil }
	if !paintTranslucent(&paint) {
		return paint, none, nil
	}
	if paint.Kind == PaintSolid {
		if gb, ok := backendAs[GroupBackend](p.backend); ok {
			if err := gb.BeginGroup(float64(paint.Color.A) / 255); err != nil {
				return paint, none, err
			}
			paint.Color.A = 255
			return paint, gb.EndGroup, nil
		}
	} else if kb, ok := backendAs[KnockoutBackend](p.backend); ok {
		if err := kb.BeginKnockout(); err != nil {
			return paint, none, err
		}
		return paint, kb.EndKnockout, nil
	}
	return paint, none, p.unsupported(r, what)
}
