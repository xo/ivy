// This file is not in github.com/mgilbir/gowemf. ivy added it to its copy
// (internal/gowemf/README.md, change 29).

package gowemf

import (
	"math"
	"slices"
)

// The dashes of an EMF+ pen, as GDI+ draws them in round 28 of the review,
// with pens 4 and 6 pixels wide and lines of 300 pixels:
//
//   - A pen with the round dash cap draws each dash from its start to its
//     end less one width of the pen, with a round cap of half a width at
//     each side. A dash keeps its length, and moves back by half a width.
//     The ends of a figure keep the line caps of the pen. The end of a
//     figure under a custom cap takes the round dash cap.
//   - The dashes start at the base of the start cap: at BaseInset for a
//     path cap, and at Height / Width for an adjustable arrow, in units of
//     the cap, filled or not. So the dashes after an open chevron start
//     one width of the pen later, for an arrow 3 wide and 3 high.
//   - The part of a dash under a filled path cap whose path turns
//     clockwise is a hole in the cap, as on a solid pen. A gap under the
//     cap leaves the cap filled.

// plusDashCapRound and plusDashCapTriangle are the round and the
// triangle dash caps of MS-EMFPLUS 2.1.1.4.
const (
	plusDashCapRound    = 2
	plusDashCapTriangle = 3
)

// maxDashSpans is the largest number of dashes under a cap that cut a
// hole in it. A cap over more dashes is filled.
const maxDashSpans = 64

// flatOrRound reports whether the line cap c is flat or round.
func flatOrRound(c LineCap) bool { return c == CapFlat || c == CapRound }

// roundDashes gives the dashes of s the round dash cap. Each dash is one
// width shorter, and the gap after it one width longer, so that a round cap
// of half a width at each side keeps the length of the dash. flatStart and
// flatEnd say that the start and the end of each figure keep a flat line
// cap.
func roundDashes(s *Stroke, flatStart, flatEnd bool) {
	shortenDashes(s)
	s.Cap, s.EndCap = CapRound, 0
	s.flatEnds = [2]bool{flatStart, flatEnd}
}

// triangleDashes gives the dashes of s the triangle dash cap. The dashes
// are as short as round dashes, and the triangles take the place of the
// round caps. The stroke draws the dashes with flat caps, and
// fillDashTriangles fills the triangles. GDI+ gives the triangles the
// same extents as the round caps in round 29 of the review (change 30).
func triangleDashes(s *Stroke) {
	shortenDashes(s)
	s.triDashes = true
}

// shortenDashes makes each dash of s one width shorter, and the gap after
// it one width longer.
func shortenDashes(s *Stroke) {
	if len(s.Dashes)%2 == 1 {
		s.Dashes = append(s.Dashes, s.Dashes...)
	}
	short := s.Width * 1e-3
	for i := 0; i+1 < len(s.Dashes); i += 2 {
		body := max(s.Dashes[i]-s.Width, short)
		s.Dashes[i+1] = max(s.Dashes[i+1]+s.Dashes[i]-body, 0)
		s.Dashes[i] = body
	}
}

// dashCapExtent returns how far the cap of each dash of s goes past the
// end of the dash: half a width for the round and the triangle dash caps.
func (s *Stroke) dashCapExtent() float64 {
	if s.Cap == CapRound || s.triDashes {
		return s.Width / 2
	}
	return 0
}

// trimFlatEnds returns path with the ends of its open figures that keep a
// flat line cap under round dashes shortened by half a width of the pen,
// so that the round cap of the dash ends where the figure ends, and the
// length by which it shortened the start of the figures. skip leaves out
// the start or the end. The starts are shortened only when each figure
// has room for it.
func trimFlatEnds(path Path, s *Stroke, skip [2]bool) (Path, float64) {
	toPen, ok := invertMatrix(s.Transform)
	if !ok || s.flatEnds == ([2]bool{}) {
		return path, 0
	}
	half := s.Width / 2
	fits := func(e capEnd) bool {
		if !e.line {
			return false
		}
		seg := toPen.Apply(Point{e.at.X - path.Points[e.other].X, e.at.Y - path.Points[e.other].Y})
		return math.Hypot(seg.X, seg.Y) > s.Width
	}
	figs := openEnds(path, toPen)
	start := s.flatEnds[0] && !skip[0]
	for _, fig := range figs {
		start = start && fits(fig[0])
	}
	out := Path{Verbs: path.Verbs, Points: slices.Clone(path.Points)}
	for _, fig := range figs {
		for i, e := range fig {
			if i == 0 && !start || i == 1 && (!s.flatEnds[1] || skip[1] || !fits(e)) {
				continue
			}
			u := unit(e.out)
			back := s.Transform.Apply(Point{-u.X * half, -u.Y * half})
			out.Points[e.index] = Point{e.at.X + back.X, e.at.Y + back.Y}
		}
	}
	if start {
		return out, half
	}
	return out, 0
}

// dashOrigin returns the distance from the start of a figure to the start
// of its dashes, for the start cap c of a pen of the width w: the base of
// the cap.
func dashOrigin(c *PlusCustomLineCap, w float64) float64 {
	switch {
	case c == nil:
		return 0
	case c.anchor == plusCapArrowAnchor:
		return arrowAnchorInset * w
	case c.anchor != 0:
		return 0
	case c.Default != nil:
		return c.Default.BaseInset * w * c.Default.WidthScale
	case c.Arrow != nil && c.Arrow.Width != 0:
		return c.Arrow.Height / c.Arrow.Width * w * c.Arrow.WidthScale
	}
	return 0
}

// dashSpans returns the parts of the dashes of s between the places from
// and to of its pattern, in order. The dashes end within the places body,
// the ends of the figure, and round dashes have their round caps beyond
// that. It returns false when more than maxDashSpans dashes are in the
// range.
func dashSpans(s *Stroke, from, to float64, body [2]float64) ([][2]float64, bool) {
	pattern := s.Dashes
	if len(pattern)%2 == 1 {
		pattern = append(slices.Clone(pattern), pattern...)
	}
	period := 0.0
	for _, v := range pattern {
		if !(v >= 0) {
			return nil, false
		}
		period += v
	}
	if !(period > 0) || !finite(period) || !(from < to) {
		return nil, false
	}
	ext := s.dashCapExtent()
	var spans [][2]float64
	for j := math.Floor((from-ext)/period) * period; j < to+ext; j += period {
		at := j
		for i := 0; i+1 < len(pattern); i += 2 {
			a, b := max(at, body[0]), min(at+pattern[i], body[1])
			at += pattern[i] + pattern[i+1]
			if a > b {
				continue
			}
			a, b = max(a-ext, from), min(b+ext, to)
			if a >= b {
				continue
			}
			if n := len(spans); n > 0 && a <= spans[n-1][1] {
				spans[n-1][1] = max(spans[n-1][1], b)
				continue
			}
			if len(spans) == maxDashSpans {
				return nil, false
			}
			spans = append(spans, [2]float64{a, b})
		}
	}
	return spans, true
}

// anchorScale returns the size of an anchor cap of the pen s: its width,
// and at least 2 device pixels, as GDI+ draws the anchors of a thinner
// pen.
func (p *player) anchorScale(s *Stroke) float64 {
	pixel := math.Sqrt(math.Abs(p.base.M11*p.base.M22 - p.base.M12*p.base.M21))
	pen := math.Sqrt(math.Abs(s.Transform.M11*s.Transform.M22 - s.Transform.M12*s.Transform.M21))
	if !(pixel > 0) || !(pen > 0) || !finite(pixel/pen) {
		return s.Width
	}
	return max(s.Width, 2*pixel/pen)
}

// plusCappedDashes strokes path with the pen s, whose dashes have the
// round or the triangle dash cap, and fills the triangles. The open
// figures keep the dashes of an open line. On a closed figure, GDI+ draws
// each dash one width later, as round 29 of the review measured on
// rectangles. The stroke and the triangles of a translucent pen go onto a
// layer with the opacity of the paint, so that they do not blend with each
// other where they overlap.
func (p *player) plusCappedDashes(r Record, path Path, s *Stroke) (err error) {
	if s.triDashes && paintTranslucent(&s.Paint) {
		gb, ok := backendAs[GroupBackend](p.backend)
		if !ok || s.Paint.Kind != PaintSolid {
			return p.unsupported(r, "EMF+ triangle dash cap with translucent paint")
		}
		opaque := *s
		opaque.Paint.Color.A = 255
		if err := gb.BeginGroup(float64(s.Paint.Color.A) / 255); err != nil {
			return err
		}
		defer func() {
			if e := gb.EndGroup(); err == nil {
				err = e
			}
		}()
		s = &opaque
	}
	open, closed := splitClosed(path)
	if len(open.Verbs) != 0 && s.flatEnds != ([2]bool{}) {
		// ivy: change 29
		var start float64
		o := *s
		open, start = trimFlatEnds(open, &o, [2]bool{})
		o.DashOffset += start
		return p.strokeCappedDashes(r, open, closed, &o, s.DashOffset, [2]bool{})
	}
	return p.strokeCappedDashes(r, open, closed, s, s.DashOffset, [2]bool{})
}

// strokeCappedDashes strokes the open figures of a path with the pen s,
// and its closed figures with the dash offset offset less one width, and
// fills the triangles of a pen with the triangle dash cap. capped says
// that the start or the end of each open figure has a custom cap.
func (p *player) strokeCappedDashes(r Record, open, closed Path, s *Stroke, offset float64, capped [2]bool) error {
	clip := p.plusCurrentClip()
	if len(open.Verbs) != 0 {
		if err := p.backend.StrokePath(open, *s, clip); err != nil {
			return err
		}
		if s.triDashes {
			if err := p.fillDashTriangles(r, open, s, capped, clip); err != nil {
				return err
			}
		}
	}
	if len(closed.Verbs) == 0 {
		return nil
	}
	c := *s
	c.DashOffset = offset - s.Width
	if err := p.backend.StrokePath(closed, c, clip); err != nil {
		return err
	}
	if s.triDashes {
		return p.fillDashTriangles(r, closed, &c, [2]bool{}, clip)
	}
	return nil
}

// splitClosed returns the open figures and the closed figures of path.
func splitClosed(path Path) (open, closed Path) {
	k := 0
	for i := 0; i < len(path.Verbs); {
		j, n, shut := i+1, 1, false
		for ; j < len(path.Verbs) && path.Verbs[j] != PathMoveTo; j++ {
			switch path.Verbs[j] {
			case PathLineTo:
				n++
			case PathCubicTo:
				n += 3
			case PathClose:
				shut = true
			}
		}
		out := &open
		if shut {
			out = &closed
		}
		out.Verbs = append(out.Verbs, path.Verbs[i:j]...)
		out.Points = append(out.Points, path.Points[k:k+n]...)
		i, k = j, k+n
	}
	return open, closed
}

// fillDashTriangles fills the triangles of the dashes of s on path. capped
// says that the start or the end of each open figure has a custom cap.
func (p *player) fillDashTriangles(r Record, path Path, s *Stroke, capped [2]bool, clip Clip) error {
	tri, ok := dashTriangles(path, s, capped, p.options.MaxPathPoints)
	if !ok {
		return failure(r.Offset, "path points", ErrLimit)
	}
	if len(tri.Points) == 0 {
		return nil
	}
	return p.backend.FillPath(tri, NonZero, s.Paint, clip)
}

// dashTriangles returns the triangles of the triangle dash cap of s on
// path, as GDI+ draws them in round 29 of the review: one at each end of a
// dash, which points out of the dash and is half a width long. Each
// triangle goes on into its dash by a little, so that no seam shows
// between the two. The ends of an open figure stay flat and cut the
// triangles that go past them, but a dash takes its triangle at an end
// that capped names. A closed figure joins its last dash to its first, as the stroke
// does, and the dashes start again at the start of each figure. It
// returns false when the triangles need more than limit points.
func dashTriangles(path Path, s *Stroke, capped [2]bool, limit uint64) (Path, bool) {
	toPen, ok := invertMatrix(s.Transform)
	pattern := s.Dashes
	if !ok || len(pattern) < 2 || len(pattern)%2 != 0 || !(s.Width > 0) {
		return Path{}, true
	}
	period := 0.0
	for _, v := range pattern {
		if !(v >= 0) {
			return Path{}, true
		}
		period += v
	}
	if !(period > 0) || !finite(period) || !finite(s.DashOffset) {
		return Path{}, true
	}
	half := s.Width / 2
	b := pathBuilder{limit: limit}
	sh := shape{&b, s.Transform}
	// emit adds the triangle at the point at of the pen space, which
	// points along the unit u, and goes back into its dash by into. room
	// is the length of the figure past at: a flat end of the figure cuts
	// the triangle there.
	emit := func(at, u Point, into, room float64) {
		if !(room > s.Width*1e-6) {
			return
		}
		n := Point{-u.Y * half, u.X * half}
		back := Point{at.X - u.X*into, at.Y - u.Y*into}
		sh.moveTo(Point{back.X + n.X, back.Y + n.Y})
		sh.lineTo(Point{at.X + n.X, at.Y + n.Y})
		if room < half {
			// the side of the cut is narrower than the base by the part of
			// the triangle that it leaves out
			f := 1 - room/half
			tip := Point{at.X + u.X*room, at.Y + u.Y*room}
			sh.lineTo(Point{tip.X + n.X*f, tip.Y + n.Y*f})
			sh.lineTo(Point{tip.X - n.X*f, tip.Y - n.Y*f})
		} else {
			sh.lineTo(Point{at.X + u.X*half, at.Y + u.Y*half})
		}
		sh.lineTo(Point{at.X - n.X, at.Y - n.Y})
		sh.lineTo(Point{back.X - n.X, back.Y - n.Y})
		b.close()
	}
	figure := func(pts []Point, closed bool) bool {
		if closed && len(pts) > 0 && pts[len(pts)-1] != pts[0] {
			pts = append(pts, pts[0])
		}
		// the segments of a length, with the length of the figure at the
		// end of each
		type seg struct {
			from, dir Point
			end, len  float64
		}
		var segs []seg
		total := 0.0
		for i := 1; i < len(pts); i++ {
			d := Point{pts[i].X - pts[i-1].X, pts[i].Y - pts[i-1].Y}
			l := math.Hypot(d.X, d.Y)
			if !(l > 0) || !finite(l) {
				continue
			}
			total += l
			segs = append(segs, seg{pts[i-1], Point{d.X / l, d.Y / l}, total, l})
		}
		if len(segs) == 0 {
			return true
		}
		if float64(len(pattern))*(total/period+1) > float64(limit) {
			return false
		}
		// at returns the point at t and the direction of the figure there,
		// from the segment after t for a start, and before it for an end.
		at := func(t float64, start bool) (Point, Point) {
			k, _ := slices.BinarySearchFunc(segs, t, func(g seg, t float64) int {
				if g.end < t || start && g.end == t {
					return -1
				}
				return 1
			})
			k = min(k, len(segs)-1)
			g := segs[k]
			f := t - (g.end - g.len)
			return Point{g.from.X + g.dir.X*f, g.from.Y + g.dir.Y*f}, g.dir
		}
		into := func(l float64) float64 { return min(s.Width/8, l) }
		// the room before the start and after the end of the figure: none
		// at a flat end, and no limit at a capped end or on a closed figure
		rooms := [2]float64{0, 0}
		for i := range rooms {
			if closed || capped[i] {
				rooms[i] = math.Inf(1)
			}
		}
		startIn, endIn := false, false
		var firstLen, lastLen float64
		// a dash that ends or starts within eps of an end of the figure
		// ends or starts there
		eps := s.Width * 1e-6
		pos := -math.Mod(math.Mod(s.DashOffset, period)+period, period)
		for i := 0; pos < total-eps; i = (i + 2) % len(pattern) {
			a, e := pos, pos+pattern[i]
			pos = e + pattern[i+1]
			if e <= eps {
				continue
			}
			if a <= eps {
				startIn, firstLen = true, e
			} else {
				q, u := at(a, true)
				emit(q, Point{-u.X, -u.Y}, into(pattern[i]), a+rooms[0])
			}
			if e >= total-eps {
				endIn, lastLen = true, total-a
			} else {
				q, u := at(e, false)
				emit(q, u, into(pattern[i]), total-e+rooms[1])
			}
			if b.err {
				return false
			}
		}
		if startIn && (closed && !endIn || !closed && capped[0]) {
			q, u := at(0, true)
			emit(q, Point{-u.X, -u.Y}, into(firstLen), rooms[0])
		}
		if endIn && (closed && !startIn || !closed && capped[1]) {
			q, u := at(total, false)
			emit(q, u, into(lastLen), rooms[1])
		}
		return !b.err
	}
	var pts []Point
	k := 0
	var cur Point
	for _, v := range path.Verbs {
		switch v {
		case PathMoveTo:
			if !figure(pts, false) {
				return Path{}, false
			}
			cur = path.Points[k]
			pts = append(pts[:0], toPen.Apply(cur))
			k++
		case PathLineTo:
			cur = path.Points[k]
			pts = append(pts, toPen.Apply(cur))
			k++
		case PathCubicTo:
			c1, c2, end := path.Points[k], path.Points[k+1], path.Points[k+2]
			n := cubicSteps(cur, c1, c2, end)
			for j := 1; j <= n; j++ {
				pts = append(pts, toPen.Apply(cubicAt(cur, c1, c2, end, float64(j)/float64(n))))
			}
			cur = end
			k += 3
		case PathClose:
			if !figure(pts, true) {
				return Path{}, false
			}
			// a line after the close starts a figure at the start of
			// the closed one
			if len(pts) > 0 {
				pts = append(pts[:0], pts[0])
			}
		}
	}
	if !figure(pts, false) {
		return Path{}, false
	}
	return b.path, true
}
