// Copied from github.com/mgilbir/gowemf, file playback_plus_caps.go, at commit
// 377668cb7b13 (D7, docs/UPSTREAM.md). Its MIT license is in
// internal/gowemf/LICENSE.

package gowemf

import "math"

// Custom line caps (MS-EMFPLUS 2.2.1.2) are drawn only with
// PlayOptions.CustomLineCaps, because neither MS-EMFPLUS nor Microsoft's
// GDI+ reference defines their geometry. The interpretation used, unverified
// against Windows:
//
//   - A cap is built in cap space: the origin is the end point of the figure
//     and +y points outward along the line (back along the first segment for
//     a start cap); +x is +y turned a quarter clockwise in pen space as
//     displayed. Cap units are the pen width times the cap's WidthScale.
//   - A path cap fills its fill path with the winding rule, or strokes its
//     line path with the pen width and the cap's stroke caps and join; when
//     both are present the line path wins, as Microsoft's CustomLineCap
//     reference states. The figure itself ends with the cap's BaseCap and is
//     shortened by BaseInset cap units.
//   - An adjustable arrow has its vertex at the end point, its base Width
//     cap units wide and Height cap units back along the line, and the
//     base's midpoint moved MiddleInset units toward the vertex (Microsoft's
//     AdjustableArrowCap reference). It is filled, and the figure ends flat
//     at the base midpoint. When FillState is clear, the pen strokes its
//     two sides as an open chevron, and the figure goes on to the vertex
//     (ivy: change 25).
//   - A path cap whose BaseCap is the triangle ends the figure flat and
//     adds the triangle of a pen without a custom cap (ivy: change 25).
//   - The caps of a dashed or a compound pen are solid. With a solid pen,
//     the part of the figure under a filled path cap whose path turns
//     clockwise is a hole in the cap, as GDI+ fills the figure and the cap
//     together with the nonzero winding rule. A translucent pen draws the figure and its caps as one shape
//     (ivy: change 26).

// plusCustomCaps checks a pen's custom caps and returns the base caps used
// for the figure's own ends.
func (p *player) plusCustomCaps(r Record, pen PlusPen, startCap, endCap LineCap) (caps [2]*PlusCustomLineCap, base [2]LineCap, err error) {
	base = [2]LineCap{startCap, endCap}
	if !p.options.CustomLineCaps {
		return caps, base, p.unsupported(r, "EMF+ custom line cap")
	}
	for i, c := range [2]struct {
		value  uint32
		custom *PlusCustomLineCap
	}{{pen.StartCap, pen.CustomStartCap}, {pen.EndCap, pen.CustomEndCap}} {
		if (c.value == 0xff) != (c.custom != nil) {
			return caps, base, p.unsupported(r, "EMF+ custom line cap data without LineCapTypeCustom, or the reverse")
		}
		if c.custom == nil {
			continue
		}
		caps[i] = c.custom
		switch {
		case c.custom.Default != nil:
			d := c.custom.Default
			b, ok := plusCaps[d.BaseCap]
			if d.BaseCap == plusCapTriangle {
				// ivy: the figure ends flat, and plusDrawCaps adds the
				// triangle (change 25)
				b, ok = CapFlat, true
			}
			if !ok {
				return caps, base, p.unsupported(r, "EMF+ custom line cap with an unspecified base cap")
			}
			_, okS := plusCaps[d.StrokeStartCap]
			_, okE := plusCaps[d.StrokeEndCap]
			if d.Flags&3 == 0 || (d.Flags&2 != 0 && (!okS || !okE || d.StrokeJoin > 2)) {
				return caps, base, p.unsupported(r, "EMF+ custom line cap without a drawable path")
			}
			if !finite(d.BaseInset) || !finite(d.WidthScale) || !finite(d.StrokeMiterLimit) {
				return caps, base, malformed(r.Offset, "non-finite EMF+ custom line cap")
			}
			base[i] = b
		case c.custom.Arrow != nil:
			a := c.custom.Arrow
			if !finite(a.Width) || !finite(a.Height) || !finite(a.MiddleInset) || !finite(a.WidthScale) || !finite(a.LineMiterLimit) {
				return caps, base, malformed(r.Offset, "non-finite EMF+ arrow cap")
			}
			if a.LineJoin > 2 {
				return caps, base, p.unsupported(r, "EMF+ arrow cap with a clipped miter join")
			}
			base[i] = CapFlat
		default:
			return caps, base, malformed(r.Offset, "EMF+ custom line cap")
		}
	}
	return caps, base, nil
}

// capEnd is one end of an open figure: the point index in the path, its
// position, the outward direction in pen space, and whether the adjoining
// segment is a line whose other end is at index other.
type capEnd struct {
	index, other int
	at           Point
	out          Point
	line         bool
}

// openEnds lists the start and end of every open figure.
func openEnds(path Path, toPen Matrix) [][2]capEnd {
	var out [][2]capEnd
	k := 0
	var first, last capEnd
	var started, hasSeg bool
	dir := func(from, to Point) Point { return toPen.Apply(Point{to.X - from.X, to.Y - from.Y}) }
	finish := func() {
		if started && hasSeg {
			out = append(out, [2]capEnd{first, last})
		}
		started, hasSeg = false, false
	}
	var cur Point
	curIndex := 0
	for _, v := range path.Verbs {
		switch v {
		case PathMoveTo:
			finish()
			cur, curIndex, started = path.Points[k], k, true
			k++
		case PathLineTo, PathCubicTo:
			n := 1
			if v == PathCubicTo {
				n = 3
			}
			pts := path.Points[k : k+n]
			end := pts[n-1]
			// Tangents at each end of the segment, skipping coincident
			// control points.
			var in, outDir Point
			for _, q := range pts {
				if q != cur {
					in = dir(cur, q)
					break
				}
			}
			for i := n - 2; i >= -1; i-- {
				q := cur
				if i >= 0 {
					q = pts[i]
				}
				if q != end {
					outDir = dir(q, end)
					break
				}
			}
			if in != (Point{}) {
				if !hasSeg {
					first = capEnd{index: curIndex, other: k, at: cur, out: Point{-in.X, -in.Y}, line: v == PathLineTo}
				}
				last = capEnd{index: k + n - 1, other: curIndex, at: end, out: outDir, line: v == PathLineTo}
				hasSeg = true
			}
			cur, curIndex = end, k+n-1
			k += n
		case PathClose:
			started, hasSeg = false, false
		}
	}
	finish()
	return out
}

func unit(v Point) Point {
	l := math.Hypot(v.X, v.Y)
	return Point{v.X / l, v.Y / l}
}

// plusDrawCaps strokes path with custom caps at the ends of its open
// figures: it trims the figures by the caps' insets, strokes them, then draws
// each cap.
func (p *player) plusDrawCaps(r Record, path Path, s *Stroke, caps [2]*PlusCustomLineCap) (err error) {
	toPen, ok := invertMatrix(s.Transform)
	if !ok {
		return nil // a degenerate pen draws nothing
	}
	if paintTranslucent(&s.Paint) {
		// ivy: the figure and its caps go onto a layer with the opacity of
		// the paint, so that they do not blend with each other where they
		// overlap (change 26). plusStroke checked the backend and the paint.
		gb, ok := backendAs[GroupBackend](p.backend)
		if !ok || s.Paint.Kind != PaintSolid {
			return p.unsupported(r, "EMF+ custom line cap with translucent paint")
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
	// ivy: the caps of a dashed or a compound pen are solid (change 26)
	solid := *s
	solid.Dash, solid.Dashes, solid.DashOffset, solid.Compound = DashSolid, nil, 0, nil
	trimmed := Path{Verbs: path.Verbs, Points: append([]Point(nil), path.Points...)}
	type capDraw struct {
		cap   *PlusCustomLineCap
		end   capEnd
		frame Matrix // cap space to destination offsets from the end point
		// hole is the part of the figure under a filled path cap, from
		// hole[0] to hole[1] along the line in cap space, when hole[0] is
		// less than hole[1] (ivy: change 26)
		hole [2]float64
	}
	var draws []capDraw
	for _, fig := range openEnds(path, toPen) {
		for i, end := range fig {
			c := caps[i]
			if c == nil {
				continue
			}
			u := unit(end.out)
			scale, inset := s.Width, 0.0
			switch {
			case c.anchor != 0:
				// ivy: the line ends under an arrow anchor (change 23)
				if c.anchor == plusCapArrowAnchor {
					inset = arrowAnchorInset * scale
				}
			case c.Default != nil:
				scale *= c.Default.WidthScale
				inset = c.Default.BaseInset * scale
			default:
				scale *= c.Arrow.WidthScale
				// ivy: the line of an arrow that is not filled goes on to
				// its vertex (change 25)
				if c.Arrow.Filled {
					inset = (c.Arrow.Height - c.Arrow.MiddleInset) * scale
				}
			}
			// Cap space: +y along u, +x a quarter turn clockwise from it.
			frame := Matrix{M11: u.Y * scale, M12: -u.X * scale, M21: u.X * scale, M22: u.Y * scale}.Then(s.Transform)
			if !frame.Finite() {
				return malformed(r.Offset, "non-finite EMF+ custom line cap")
			}
			if inset != 0 {
				seg := toPen.Apply(Point{end.at.X - path.Points[end.other].X, end.at.Y - path.Points[end.other].Y})
				switch {
				case end.line && math.Hypot(seg.X, seg.Y) > inset && inset > 0:
					back := s.Transform.Apply(Point{-u.X * inset, -u.Y * inset})
					trimmed.Points[end.index] = Point{end.at.X + back.X, end.at.Y + back.Y}
				case c.anchor == 0:
					return p.unsupported(r, "EMF+ custom line cap inset beyond a line segment")
				}
				// ivy: the anchor covers the end of a line that it
				// cannot shorten (change 23)
			}
			d := capDraw{cap: c, end: end, frame: frame}
			if dc := c.Default; dc != nil && dc.Flags&2 == 0 && end.line && s.Dash == DashSolid && scale > 0 {
				// ivy: the figure goes on under a filled path cap, and
				// GDI+ fills the two with the nonzero winding rule. The
				// part under a cap whose path turns clockwise in the cap
				// space, with a negative signed area, is a hole in it
				// (change 26)
				low := -dc.BaseInset
				area := 0.0
				n := dc.FillPath.Points.Len()
				for i := range n {
					a, b := dc.FillPath.Points.At(i), dc.FillPath.Points.At((i+1)%n)
					low = min(low, a.Y)
					area += a.X*b.Y - b.X*a.Y
				}
				seg := toPen.Apply(Point{end.at.X - path.Points[end.other].X, end.at.Y - path.Points[end.other].Y})
				if area < 0 && low < -dc.BaseInset && math.Hypot(seg.X, seg.Y) > -low*scale {
					back := s.Transform.Apply(Point{u.X * low * scale, u.Y * low * scale})
					trimmed.Points[end.index] = Point{end.at.X + back.X, end.at.Y + back.Y}
					d.hole = [2]float64{low, -dc.BaseInset}
				}
			}
			draws = append(draws, d)
			if c.Default != nil && c.Default.BaseCap == plusCapTriangle {
				// ivy: the triangle at the end of the shortened figure,
				// sized by the width of the pen (change 25)
				w := s.Width
				tri := Matrix{M11: u.Y * w, M12: -u.X * w, M21: u.X * w, M22: u.Y * w}.Then(s.Transform)
				if !tri.Finite() {
					return malformed(r.Offset, "non-finite EMF+ custom line cap")
				}
				draws = append(draws, capDraw{cap: anchorCap(plusCapTriangle), end: capEnd{at: trimmed.Points[end.index]}, frame: tri})
			}
		}
	}
	clip := p.plusCurrentClip()
	if err := p.backend.StrokePath(trimmed, *s, clip); err != nil {
		return err
	}
	for _, d := range draws {
		place := d.frame
		place.Dx, place.Dy = d.end.at.X, d.end.at.Y
		if d.cap.anchor != 0 {
			// ivy: change 23
			if err := p.backend.FillPath(anchorPath(d.cap.anchor, place), NonZero, s.Paint, clip); err != nil {
				return err
			}
			continue
		}
		if a := d.cap.Arrow; a != nil {
			b := pathBuilder{limit: 5}
			sh := shape{&b, place}
			sh.moveTo(Point{0, 0})
			sh.lineTo(Point{a.Width / 2, -a.Height})
			sh.lineTo(Point{0, -a.Height + a.MiddleInset})
			sh.lineTo(Point{-a.Width / 2, -a.Height})
			b.close()
			if a.Filled {
				if err := p.backend.FillPath(b.path, NonZero, s.Paint, clip); err != nil {
					return err
				}
				continue
			}
			// ivy: GDI+ draws an arrow that is not filled as an open
			// chevron, its two sides without the base (change 25)
			b = pathBuilder{limit: 5}
			sh = shape{&b, place}
			sh.moveTo(Point{a.Width / 2, -a.Height})
			sh.lineTo(Point{0, 0})
			sh.lineTo(Point{-a.Width / 2, -a.Height})
			outline := solid
			outline.Cap, outline.EndCap, outline.Join, outline.MiterLimit = CapFlat, 0, [...]LineJoin{JoinMiter, JoinBevel, JoinRound}[a.LineJoin], a.LineMiterLimit
			if err := p.backend.StrokePath(b.path, outline, clip); err != nil {
				return err
			}
			continue
		}
		dc := d.cap.Default
		if dc.Flags&2 != 0 {
			outline, err := p.plusPath(r, *dc.StrokePath, place, false)
			if err != nil {
				return err
			}
			pen := solid
			pen.Cap, pen.EndCap, pen.Join, pen.MiterLimit = plusCaps[dc.StrokeStartCap], plusCaps[dc.StrokeEndCap], [...]LineJoin{JoinMiter, JoinBevel, JoinRound}[dc.StrokeJoin], dc.StrokeMiterLimit
			if pen.EndCap == pen.Cap {
				pen.EndCap = 0
			}
			if err := p.backend.StrokePath(outline, pen, clip); err != nil {
				return err
			}
			continue
		}
		fill, err := p.plusPath(r, *dc.FillPath, place, true)
		if err != nil {
			return err
		}
		rule := NonZero
		if h := d.hole; h[0] < h[1] {
			// ivy: the bands of the figure under the cap, which the
			// alternate rule cuts out of it (change 26)
			rule = EvenOdd
			half := 0.5 / dc.WidthScale
			bands := s.Compound
			if len(bands) == 0 {
				bands = []float64{0, 1}
			}
			b := pathBuilder{limit: uint64(4 * len(bands))}
			sh := shape{&b, place}
			for i := 0; i+1 < len(bands); i += 2 {
				x0, x1 := (2*bands[i]-1)*half, (2*bands[i+1]-1)*half
				sh.moveTo(Point{x0, h[0]})
				sh.lineTo(Point{x1, h[0]})
				sh.lineTo(Point{x1, h[1]})
				sh.lineTo(Point{x0, h[1]})
				b.close()
			}
			fill.Verbs = append(fill.Verbs, b.path.Verbs...)
			fill.Points = append(fill.Points, b.path.Points...)
		}
		if err := p.backend.FillPath(fill, rule, s.Paint, clip); err != nil {
			return err
		}
	}
	return nil
}
