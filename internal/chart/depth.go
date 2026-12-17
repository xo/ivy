package chart

import (
	"cmp"
	"context"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/xo/okage"

	"github.com/xo/ivy/internal/ooxml"
)

// This file draws the depth of a 3D bar chart, c:bar3DChart, as Office
// draws it with right angle axes: the front of the plot is the plot of the
// 2D chart, and its depth goes back along a slant. The floor, the side
// wall and the back wall close the plot, and each bar is a box with a
// side and a top. PowerPoint 2024 measured the rules on the test charts
// of round 16 of the review: the plot of rotX 15 and rotY 20 goes back
// sin(20°) of its depth to the right and sin(15°) of it up. A chart with
// perspective, c:rAngAx 0, draws in the same way.

// view3D is c:view3D of a 3D bar chart.
type view3D struct {
	// rotX and rotY are the angles of the view in degrees, or NaN when
	// the file does not give them.
	rotX, rotY float64
	// depth is the depth of a bar in percent of its width, c:depthPercent,
	// and height the height of the plot in percent of its width,
	// c:hPercent, or NaN for the height of the plot area.
	depth, height float64
	// perspective is the field of view of a chart with perspective in
	// half degrees, c:perspective, or NaN when the file does not give it.
	perspective float64
}

// wall is c:floor, c:sideWall or c:backWall: a plane behind the bars.
type wall struct {
	fill, line color.NRGBA
	// hasLine says that the file gives the line, which line holds, or no
	// line when it is transparent.
	hasLine bool
}

// The parts of the color of a bar that its side and its top take. A side
// is darker than the front of a bar, and a top a little less, in the
// pictures of PowerPoint.
// A floor that faces up takes floorShade.
const (
	sideShade  = 0.635
	topShade   = 0.76
	floorShade = 0.73
)

// The margins of the box of a 3D plot in its plot area, as parts of the
// width and of the height of the plot area, in the pictures of PowerPoint.
// A flat view leaves about half a percent on each side. A turned view
// leaves more, 41 percent of it at the left and 60 percent of it at the
// top.
const (
	flatMargin = 0.0052
	marginX    = 0.018
	marginY    = 0.014
	leftPart   = 0.41
	topPart    = 0.6
)

// Office2007 reports whether Office 2007 wrote the package doc: its
// extended properties name a program of Microsoft of the version 12.
func Office2007(ctx context.Context, doc *ooxml.Document) bool {
	info, err := doc.Describe(ctx)
	if err != nil {
		return false
	}
	f := strings.Fields(info.Producer)
	return len(f) >= 2 && f[0] == "Microsoft" && strings.HasPrefix(f[len(f)-1], "12.")
}

// depth is the layout of the depth of a 3D bar, line or area chart.
type depth struct {
	// dx and dy are the slant of the whole depth of the plot: its back is
	// dx to the right of its front and dy above it.
	dx, dy float64
	// front is the part of the depth before a bar, and bar the part that
	// the bar takes.
	front, bar float64
	// scene is the box of the plot with its depth.
	scene box
	// rows is the number of rows of a 3D line or area plot, and sx and sy
	// are the sines of the angles of its view about x and about y.
	rows   int
	sx, sy float64
}

// bar3D returns the first plot of 3D bars of the chart, or nil.
func (c *Chart) bar3D() *plot {
	for _, p := range c.plots {
		if p.kind == kindBar && p.bar3D && p.special == "" {
			return p
		}
	}
	return nil
}

// angles returns the sines of the angles of the view of a 3D chart: about
// x, and about y. Office 2007 turns a chart whose file gives no angles by
// 15 and 20 degrees, and later versions of Office do not turn it.
func (c *Chart) angles() (sx, sy float64) {
	rx, ry := c.view.rotX, c.view.rotY
	if math.IsNaN(rx) {
		rx = 0
		if c.office2007 {
			rx = 15
		}
	}
	if math.IsNaN(ry) {
		ry = 0
		if c.office2007 {
			ry = 20
		}
	}
	return math.Sin(rx * math.Pi / 180), math.Sin(ry * math.Pi / 180)
}

// depth3D places the box of the 3D plot p in the plot area s, and sets the
// inner box of pl to the front of the box. The depth of the plot is the
// width of a bar and its gaps before and behind it, gapDepth, times
// depthPercent.
func (pl *plane) depth3D(p *plot, s box) {
	c := pl.c
	sx, sy := c.angles()
	if sx == 0 && sy == 0 {
		s = box{s.x0 + s.w()*flatMargin, s.y0 + s.h()*flatMargin, s.x1 - s.w()*flatMargin, s.y1 - s.h()*flatMargin}
	} else {
		left, top := leftPart, topPart
		if sy < 0 {
			left = 1 - left
		}
		if sx < 0 {
			top = 1 - top
		}
		mx, my := s.w()*marginX, s.h()*marginY
		s = box{s.x0 + mx*left, s.y0 + my*top, s.x1 - mx*(1-left), s.y1 - my*(1-top)}
	}
	w, h := s.w(), s.h()
	groups := len(p.series)
	if p.grouping == "stacked" || p.grouping == "percentStacked" || groups == 0 {
		groups = 1
	}
	ov := p.overlap
	if math.IsNaN(ov) {
		ov = 0
	}
	slots := float64(max(1, pl.n))
	if !pl.between && pl.n > 1 {
		slots = float64(pl.n - 1)
	}
	gd := p.gapDepth / 100
	// r is the depth of the plot over the length of its axis of categories
	r := c.view.depth / 100 * (1 + gd) / (float64(groups) - float64(groups-1)*ov/100 + p.gap/100) / slots
	d := &depth{front: gd / (1 + gd) / 2, bar: 1 / (1 + gd)}
	var fw, fh float64
	if pl.horizontal {
		fh = h / (1 + r*math.Abs(sx))
		d.dx, d.dy = r*fh*sy, r*fh*sx
		fw = w - math.Abs(d.dx)
	} else {
		fw = w / (1 + r*math.Abs(sy))
		if hp := c.view.height; !math.IsNaN(hp) {
			fw = min(fw, h/(hp/100+r*math.Abs(sx)))
			fh = hp / 100 * fw
		}
		d.dx, d.dy = r*fw*sy, r*fw*sx
		if math.IsNaN(c.view.height) {
			fh = h - math.Abs(d.dy)
		}
	}
	if !(fw > w*0.2) || !(fh > h*0.2) {
		// a depth that leaves too little of the front draws flat
		d.dx, d.dy, fw, fh = 0, 0, w, h
	}
	// the box takes the middle of the plot area
	ox := s.x0 + (w-fw-math.Abs(d.dx))/2 + max(-d.dx, 0)
	oy := s.y1 - (h-fh-math.Abs(d.dy))/2 - max(-d.dy, 0)
	front := box{ox, oy - fh, ox + fw, oy}
	d.scene = box{min(front.x0, front.x0+d.dx), min(front.y0, front.y0-d.dy), max(front.x1, front.x1+d.dx), max(front.y1, front.y1-d.dy)}
	pl.d3 = d
	pl.in = front
}

// walls draws the planes behind the bars of a 3D plot: the floor, the side
// wall and the back wall. The floor of a chart of bars that go to the right
// is at the left, and the side wall at the bottom, as Office draws them.
func (pl *plane) walls() {
	c := pl.c
	d := pl.d3
	f := pl.in
	if c.plotFill.A > 0 {
		pl.cv.rect(d.scene, c.plotFill, color.NRGBA{}, 0)
	}
	back := box{f.x0 + d.dx, f.y0 - d.dy, f.x1 + d.dx, f.y1 - d.dy}
	pl.plane3D(c.backWall, [][2]float64{{back.x0, back.y0}, {back.x1, back.y0}, {back.x1, back.y1}, {back.x0, back.y1}}, false, 1)
	// the plane of the axis of categories, and the one of the axis of
	// values
	catPlane := [][2]float64{{f.x0, f.y1}, {f.x1, f.y1}, {f.x1 + d.dx, f.y1 - d.dy}, {f.x0 + d.dx, f.y1 - d.dy}}
	valPlane := [][2]float64{{f.x0, f.y1}, {f.x0, f.y0}, {f.x0 + d.dx, f.y0 - d.dy}, {f.x0 + d.dx, f.y1 - d.dy}}
	floor, side := catPlane, valPlane
	floorK, sideK := floorShade, sideShade
	if pl.horizontal {
		floor, side = valPlane, catPlane
		floorK, sideK = sideK, floorK
	}
	if d.dx > 0 && !pl.horizontal || d.dy > 0 && pl.horizontal {
		// the side wall shows only from its inside
		pl.plane3D(c.sideWall, side, false, sideK)
	}
	pl.plane3D(c.floor, floor, true, floorK)
}

// plane3D draws a plane of a 3D plot, the polygon pts, with the fill of w
// in the shade k and the line of w. A floor without a line of its own has
// the gray line of Office.
func (pl *plane) plane3D(w wall, pts [][2]float64, floor bool, k float64) {
	line := w.line
	if floor && !w.hasLine {
		line = officeGray
	}
	if w.fill.A == 0 && line.A == 0 {
		return
	}
	p := polygon(pts)
	if p == nil {
		return
	}
	pl.cv.fill(p, shade(w.fill, k))
	pl.cv.stroke(p, line, thin, "", false)
}

// polygon returns the closed path through pts, or nil.
func polygon(pts [][2]float64) *okage.Path {
	var pb okage.PathBuilder
	for i, q := range pts {
		if i == 0 {
			pb.MoveTo(float32(q[0]), float32(q[1]))
		} else {
			pb.LineTo(float32(q[0]), float32(q[1]))
		}
	}
	pb.Close()
	p, _ := pb.Finish()
	return p
}

// gridline3D draws a gridline of a 3D plot whose line on the front of the
// plot goes from x0, y0, at the floor or the side wall, to x1, y1: on the
// back wall, and across the floor or the side wall to the front.
func (pl *plane) gridline3D(x0, y0, x1, y1 float64, col color.NRGBA) {
	d := pl.d3
	pl.cv.line(x0, y0, x0+d.dx, y0-d.dy, col, thin)
	pl.cv.line(x0+d.dx, y0-d.dy, x1+d.dx, y1-d.dy, col, thin)
}

// box3D is a bar of a 3D plot.
type box3D struct {
	b                  box
	fill, line         color.NRGBA
	width              float64
	shape              string
	primary, secondary float64
}

// add3D adds the bar b of the color fill to the bars of a 3D plot, which
// draw3D draws in order.
func (pl *plane) add3D(bars []box3D, b box, fill, line color.NRGBA, width float64, shape string) []box3D {
	d := pl.d3
	sx, sy := 1.0, 1.0
	if d.dx < 0 {
		sx = -1
	}
	if d.dy < 0 {
		sy = -1
	}
	// a bar that is nearer to the side that the depth goes to draws
	// later, so that it covers the side and the top of the bar before it
	k := box3D{b: b, fill: fill, line: line, width: width, shape: shape}
	if pl.horizontal {
		k.primary, k.secondary = -b.y1*sy, b.x0*sx
	} else {
		k.primary, k.secondary = b.x0*sx, -b.y1*sy
	}
	return append(bars, k)
}

// draw3D draws the bars of a 3D plot: the bars that are farther from the
// eye first.
func (pl *plane) draw3D(bars []box3D) {
	slices.SortStableFunc(bars, func(a, b box3D) int {
		if c := cmp.Compare(a.primary, b.primary); c != 0 {
			return c
		}
		return cmp.Compare(a.secondary, b.secondary)
	})
	for _, k := range bars {
		pl.bar3D(k)
	}
}

// bar3D draws one bar of a 3D plot: its front, its side and its top, or a
// cylinder for the shapes cylinder and cone.
func (pl *plane) bar3D(k box3D) {
	d := pl.d3
	cv := pl.cv
	bx, by := d.dx*d.bar, d.dy*d.bar
	b := k.b
	b.x0, b.x1 = b.x0+d.dx*d.front, b.x1+d.dx*d.front
	b.y0, b.y1 = b.y0-d.dy*d.front, b.y1-d.dy*d.front
	if k.fill.A == 0 && k.line.A == 0 {
		return
	}
	if k.shape == "cylinder" || k.shape == "cone" {
		pl.cylinder(b, bx, by, k)
		return
	}
	face := func(pts [][2]float64, col color.NRGBA) {
		p := polygon(pts)
		if p == nil {
			return
		}
		if col.A > 0 {
			cv.fill(p, col)
		}
		if k.line.A > 0 {
			cv.stroke(p, k.line, k.width, "", false)
		}
	}
	// the side that the depth goes to, and the top or the bottom
	sideX := b.x1
	if bx < 0 {
		sideX = b.x0
	}
	topY := b.y0
	if by < 0 {
		topY = b.y1
	}
	face([][2]float64{{sideX, b.y0}, {sideX + bx, b.y0 - by}, {sideX + bx, b.y1 - by}, {sideX, b.y1}}, shade(k.fill, sideShade))
	face([][2]float64{{b.x0, topY}, {b.x1, topY}, {b.x1 + bx, topY - by}, {b.x0 + bx, topY - by}}, shade(k.fill, topShade))
	face([][2]float64{{b.x0, b.y0}, {b.x1, b.y0}, {b.x1, b.y1}, {b.x0, b.y1}}, k.fill)
}

// cylinder draws a bar of the shape cylinder: an upright cylinder whose
// ends are ellipses as wide as the bar and as high as its depth seen from
// the angle of the view. A bar of a chart of bars that go to the right
// draws as a box.
func (pl *plane) cylinder(b box, bx, by float64, k box3D) {
	cv := pl.cv
	if pl.horizontal {
		k.shape = "box"
		pl.bar3D(k)
		return
	}
	rx := math.Hypot(b.w(), bx) / 2
	ry := math.Abs(by) / 2
	cx := (b.x0+b.x1)/2 + bx/2
	top, bottom := b.y0-by/2, b.y1-by/2
	var pb okage.PathBuilder
	pb.MoveTo(float32(cx-rx), float32(top))
	pb.LineTo(float32(cx-rx), float32(bottom))
	ellipseArc(&pb, cx, bottom, rx, ry, math.Pi, 0)
	pb.LineTo(float32(cx+rx), float32(top))
	pb.Close()
	if body, ok := pb.Finish(); ok && body != nil {
		cv.fill(body, k.fill)
		if k.line.A > 0 {
			cv.stroke(body, k.line, k.width, "", false)
		}
	}
	var eb okage.PathBuilder
	eb.MoveTo(float32(cx+rx), float32(top))
	ellipseArc(&eb, cx, top, rx, ry, 0, 2*math.Pi)
	eb.Close()
	if end, ok := eb.Finish(); ok && end != nil {
		cv.fill(end, shade(k.fill, topShade))
		if k.line.A > 0 {
			cv.stroke(end, k.line, k.width, "", false)
		}
	}
}

// ellipseArc adds to pb the arc of the ellipse about cx, cy with the radii
// rx and ry from the angle a0 to a1, in radians, which grow downward.
func ellipseArc(pb *okage.PathBuilder, cx, cy, rx, ry, a0, a1 float64) {
	const steps = 24
	for i := 1; i <= steps; i++ {
		a := a0 + (a1-a0)*float64(i)/steps
		pb.LineTo(float32(cx+rx*math.Cos(a)), float32(cy+ry*math.Sin(a)))
	}
}

// shade returns the color c with its red, green and blue times k.
func shade(c color.NRGBA, k float64) color.NRGBA {
	return color.NRGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), c.A}
}
