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

// plusDashCapRound is the round dash cap of MS-EMFPLUS 2.1.1.4.
const plusDashCapRound = 2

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
	if len(s.Dashes)%2 == 1 {
		s.Dashes = append(s.Dashes, s.Dashes...)
	}
	short := s.Width * 1e-3
	for i := 0; i+1 < len(s.Dashes); i += 2 {
		body := max(s.Dashes[i]-s.Width, short)
		s.Dashes[i+1] = max(s.Dashes[i+1]+s.Dashes[i]-body, 0)
		s.Dashes[i] = body
	}
	s.Cap, s.EndCap = CapRound, 0
	s.flatEnds = [2]bool{flatStart, flatEnd}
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
	ext := 0.0
	if s.Cap == CapRound {
		ext = s.Width / 2
	}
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
