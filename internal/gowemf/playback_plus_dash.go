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
//     playback_plus_dasher.go gives the caps of the ends of the dashes
//     (change 31).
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

// shortenDashes makes each dash of s one width shorter, and the gap after
// it one width longer, for the round and the triangle dash caps. GDI+
// gives the triangles the same extents as the round caps in round 29 of
// the review (change 30).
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
	if s.dashCap != 0 {
		return s.Width / 2
	}
	return 0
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
