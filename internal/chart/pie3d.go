package chart

import (
	"cmp"
	"image/color"
	"math"
	"slices"

	"github.com/xo/okage"
)

// This file draws a 3D pie, c:pie3DChart, as PowerPoint 2024 draws it. The
// pie is a disk with a thickness. It turns about its horizontal axis by
// rotX, and the camera sees it with the perspective of c:perspective. The
// rules come from the test charts of round 17 of the review, which
// PowerPoint drew on the Windows VM:
//
//   - The thickness of the pie is pieThick of its radius times
//     c:hPercent. c:depthPercent and c:rAngAx change nothing.
//   - The camera looks at the middle of the plot area. Its field of view
//     is c:perspective in quarter degrees from the middle to the top of
//     the plot area, so the eye is as far as half the height of the plot
//     area over the tangent of that angle.
//   - The pie fills pieFill of the width or of the height of the plot
//     area. Before the projection, it rises above the middle of the plot
//     area by the tangent of the field of view times the cosine of rotX to
//     the power pieRise, in radii.
//   - c:rotY turns the slices clockwise.
//   - The side of a slice takes the light of the side of a pie, which is
//     brightest at the left, and its top is a little darker than its fill.

// The measures of a 3D pie in the pictures of PowerPoint.
const (
	// pieThick is the thickness of a pie of the height 100 percent, as a
	// part of its radius.
	pieThick = 0.24
	// pieFill is the part of the plot area that a pie fills.
	pieFill = 0.9725
	// pieRise is the power of the cosine of rotX in the rise of a pie: the
	// pie rises by that cosine to this power times the tangent of a quarter
	// of the perspective, in radii, before the projection.
	pieRise = 1.4
	// pieAmbient is the light of a side that faces away from the light,
	// and pieAmbient plus pieDiffuse the light of a side that faces it.
	pieAmbient = 0.402
	pieDiffuse = 0.471
	// pieLight is the direction of the light on a side, in radians from
	// the front of the pie, with the left negative.
	pieLight = -72 * math.Pi / 180
	// pieTop is the light of the top of a pie.
	pieTop = 0.984
)

// pieView is the projection of a 3D pie of the radius 1 onto the plot
// area. In the space of the pie, x goes to the right, y up and z to the
// front, and the middle of the pie is at the origin.
type pieView struct {
	// sin and cos are of rotX.
	sin, cos float64
	// eye is the distance from the eye to the origin, or infinity for a
	// view without perspective.
	eye float64
	// thick is the thickness of the pie.
	thick float64
	// rise moves the pie up before the projection.
	rise float64
	// scale is the size of the radius in points, and cx and cy the middle
	// of the plot area.
	scale, cx, cy float64
}

// at returns the point of the plot area of the point x, y, z of the pie.
func (v *pieView) at(x, y, z float64) (float64, float64) {
	yr := y*v.cos - z*v.sin + v.rise
	zr := y*v.sin + z*v.cos
	k := 1.0
	if !math.IsInf(v.eye, 1) {
		k = v.eye / (v.eye - zr)
	}
	return v.cx + v.scale*x*k, v.cy - v.scale*yr*k
}

// faces says whether a side of the pie through the point x, z with the
// horizontal normal nx, nz faces the eye.
func (v *pieView) faces(x, z, nx, nz float64) bool {
	if math.IsInf(v.eye, 1) {
		return nz*v.cos > 1e-9
	}
	// the eye is at x 0 and this z in the space of the pie, and the
	// normal is horizontal, so its height does not count
	ez := v.rise*v.sin + v.eye*v.cos
	return -nx*x+nz*(ez-z) > 1e-9
}

// rim returns the point of the edge of a slice at the angle a, clockwise
// from the back of the pie, on the top or on the bottom of the pie, moved
// by ox, oz.
func (v *pieView) rim(a, ox, oz float64, top bool) (float64, float64) {
	y := v.thick / 2
	if !top {
		y = -y
	}
	return v.at(math.Sin(a)+ox, y, -math.Cos(a)+oz)
}

// slice3D is a slice of a 3D pie: the angles from a0 to a1, clockwise
// from the back with a0 < a1, its move out of the pie, and its color.
type slice3D struct {
	a0, a1 float64
	ox, oz float64
	col    color.NRGBA
	// i is the point of the slice.
	i int
}

// pieLight returns the light of a side of a pie whose normal is at the
// angle phi from the front, with the left negative.
func pieLightOf(phi float64) float64 {
	return pieAmbient + pieDiffuse*max(0, math.Cos(phi-pieLight))
}

// fitPie returns the view of the pie of the slices in the plot area b.
// Office turns a pie of a file of Office 2007 whose view gives no rotX by
// 15 degrees, as Excel draws the pies of
// poi/xlsx/45540-classic-header.xlsx.
func (c *Chart) fitPie(b box, slices3D []slice3D) *pieView {
	rx := c.rotX
	if math.IsNaN(c.view.rotX) && c.office2007 {
		rx = 15
	}
	theta := rx * math.Pi / 180
	persp := c.view.perspective
	if math.IsNaN(persp) {
		persp = 30
	}
	thick := pieThick
	if h := c.view.height; !math.IsNaN(h) {
		thick *= h / 100
	}
	v := &pieView{sin: math.Sin(theta), cos: math.Cos(theta), eye: math.Inf(1), thick: thick, cx: (b.x0 + b.x1) / 2, cy: (b.y0 + b.y1) / 2}
	eye := math.Inf(1)
	tan := math.Tan(persp / 4 * math.Pi / 180)
	if persp > 0 {
		eye = b.h() / 2 / tan
	}
	v.scale = 1
	if persp > 0 {
		v.rise = math.Pow(math.Abs(v.cos), pieRise) * tan
	}
	bounds := func() box {
		r := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		add := func(x, y float64) {
			r.x0, r.y0 = min(r.x0, x), min(r.y0, y)
			r.x1, r.y1 = max(r.x1, x), max(r.y1, y)
		}
		for _, s := range slices3D {
			n := max(2, int(math.Ceil((s.a1-s.a0)/(2*math.Pi)*96)))
			for _, top := range []bool{true, false} {
				add(v.at(s.ox, v.thick/2, s.oz))
				for j := 0; j <= n; j++ {
					add(v.rim(s.a0+(s.a1-s.a0)*float64(j)/float64(n), s.ox, s.oz, top))
				}
			}
		}
		return r
	}
	// the size of the pie sets the distance of the eye in its space, so
	// the fit takes a few rounds
	for range 30 {
		v.eye = eye / v.scale
		r := bounds()
		if !r.ok() {
			return nil
		}
		k := min(b.w()*pieFill/r.w(), b.h()*pieFill/r.h())
		v.scale *= k
		if math.Abs(k-1) < 1e-7 {
			break
		}
	}
	v.eye = eye / v.scale
	if !(v.scale > 0) || math.IsInf(v.scale, 0) {
		return nil
	}
	return v
}

// pie3D draws a 3D pie into the plot area b.
func (cv *canvas) pie3D(b box) {
	c := cv.c
	p := c.plots[0]
	if len(p.series) == 0 {
		cv.frame(b)
		return
	}
	s := p.series[0]
	total := 0.0
	for _, v := range s.vals {
		if !math.IsNaN(v) {
			total += math.Abs(v)
		}
	}
	cv.rect(b, c.plotFill, c.plotBorder, thin)
	if total == 0 {
		return
	}
	dir := 1.0
	if p.ccw {
		dir = -1
	}
	start := p.firstAngle
	if r := c.view.rotY; !math.IsNaN(r) {
		start += r
	}
	start *= math.Pi / 180
	var parts []slice3D
	a := start
	for i, val := range s.vals {
		if math.IsNaN(val) || val == 0 {
			continue
		}
		d := math.Abs(val) / total * 2 * math.Pi
		a0, a1 := a, a+dir*d
		a = a1
		sl := slice3D{a0: min(a0, a1), a1: max(a0, a1), col: c.pointColor(s, i, p.varyColors), i: i}
		if e := explodeOf(s, i); e > 0 {
			mid := (a0 + a1) / 2
			sl.ox, sl.oz = e*math.Sin(mid), -e*math.Cos(mid)
		}
		parts = append(parts, sl)
	}
	v := c.fitPie(b, parts)
	if v == nil {
		return
	}
	// the slices that are farther from the eye draw first
	slices.SortStableFunc(parts, func(x, y slice3D) int {
		return cmp.Compare(-math.Cos((x.a0+x.a1)/2)+x.oz, -math.Cos((y.a0+y.a1)/2)+y.oz)
	})
	line := cv.outline(s)
	if line.A == 0 && c.look == lookModern {
		line = color.NRGBA{255, 255, 255, 255}
	}
	apart := false
	for _, sl := range parts {
		apart = apart || sl.ox != 0 || sl.oz != 0
	}
	for _, sl := range parts {
		if s.noFill {
			continue
		}
		if apart {
			cv.pieCuts(v, sl)
		}
		cv.pieSide(v, sl)
		top := v.topPath(sl)
		cv.fill(top, shade(sl.col, pieTop))
		cv.stroke(top, line, outlineWidth, "", true)
	}
	cv.pie3DLabels(v, p, s, start, dir)
}

// topPath returns the path of the top of the slice sl.
func (v *pieView) topPath(sl slice3D) *okage.Path {
	pb := okage.NewPathBuilder()
	full := sl.a1-sl.a0 >= 2*math.Pi-1e-9
	n := max(2, int(math.Ceil((sl.a1-sl.a0)/(2*math.Pi)*192)))
	for j := 0; j <= n; j++ {
		x, y := v.rim(sl.a0+(sl.a1-sl.a0)*float64(j)/float64(n), sl.ox, sl.oz, true)
		if j == 0 && full {
			pb.MoveTo(float32(x), float32(y))
		} else {
			if j == 0 {
				cx, cy := v.at(sl.ox, v.thick/2, sl.oz)
				pb.MoveTo(float32(cx), float32(cy))
			}
			pb.LineTo(float32(x), float32(y))
		}
	}
	pb.Close()
	p, ok := pb.Finish()
	if !ok {
		return nil
	}
	return p
}

// pieSide draws the parts of the side of the slice sl that face the eye,
// each as one path with a gradient of the light of the side from its left
// to its right.
func (cv *canvas) pieSide(v *pieView, sl slice3D) {
	n := max(2, int(math.Ceil((sl.a1-sl.a0)/(2*math.Pi)*192)))
	var run []float64
	flush := func() {
		if len(run) >= 2 {
			cv.sideRun(v, sl, run)
		}
		run = run[:0]
	}
	for j := 0; j < n; j++ {
		b0 := sl.a0 + (sl.a1-sl.a0)*float64(j)/float64(n)
		b1 := sl.a0 + (sl.a1-sl.a0)*float64(j+1)/float64(n)
		m := (b0 + b1) / 2
		if v.faces(math.Sin(m)+sl.ox, -math.Cos(m)+sl.oz, math.Sin(m), -math.Cos(m)) {
			if len(run) == 0 {
				run = append(run, b0)
			}
			run = append(run, b1)
		} else {
			flush()
		}
	}
	flush()
}

// sideRun draws the side of the slice sl over the angles of run, which
// face the eye.
func (cv *canvas) sideRun(v *pieView, sl slice3D, run []float64) {
	pb := okage.NewPathBuilder()
	for j, a := range run {
		x, y := v.rim(a, sl.ox, sl.oz, true)
		if j == 0 {
			pb.MoveTo(float32(x), float32(y))
		} else {
			pb.LineTo(float32(x), float32(y))
		}
	}
	for j := len(run) - 1; j >= 0; j-- {
		x, y := v.rim(run[j], sl.ox, sl.oz, false)
		pb.LineTo(float32(x), float32(y))
	}
	pb.Close()
	path, ok := pb.Finish()
	if !ok {
		return
	}
	// the light changes along the side, and the side goes one way across
	// the plot area, so a gradient from left to right gives its light
	x0, _ := v.rim(run[0], sl.ox, sl.oz, true)
	x1, _ := v.rim(run[len(run)-1], sl.ox, sl.oz, true)
	if math.Abs(x1-x0) < 1e-3 {
		cv.fill(path, shade(sl.col, pieLightOf(math.Pi-run[0])))
		return
	}
	stops := make([]okage.GradientStop, 0, len(run))
	for _, a := range run {
		x, _ := v.rim(a, sl.ox, sl.oz, true)
		stops = append(stops, okage.NewGradientStop(float32((x-x0)/(x1-x0)), rgba(shade(sl.col, pieLightOf(math.Pi-a)))))
	}
	if x1 < x0 {
		slices.Reverse(stops)
		for i := range stops {
			x, _ := v.rim(run[len(run)-1-i], sl.ox, sl.oz, true)
			stops[i] = okage.NewGradientStop(float32((x-x1)/(x0-x1)), rgba(shade(sl.col, pieLightOf(math.Pi-run[len(run)-1-i]))))
		}
		x0, x1 = x1, x0
	}
	g, ok := okage.NewLinearGradient(okage.PointFromXY(float32(x0), 0), okage.PointFromXY(float32(x1), 0), stops, okage.SpreadModePad, okage.IdentityTransform())
	if !ok {
		cv.fill(path, shade(sl.col, pieLightOf(math.Pi-run[0])))
		return
	}
	cv.dev.FillPath(path, okage.FillRuleWinding, g)
}

// pieCuts draws the faces of the cuts of a slice that moves out of the
// pie, where they face the eye.
func (cv *canvas) pieCuts(v *pieView, sl slice3D) {
	for k, a := range []float64{sl.a0, sl.a1} {
		// the normal of the cut at a0 points to the smaller angles
		nx, nz := math.Cos(a), math.Sin(a)
		if k == 0 {
			nx, nz = -nx, -nz
		}
		if !v.faces(sl.ox, sl.oz, nx, nz) {
			continue
		}
		var pb okage.PathBuilder
		x, y := v.at(sl.ox, v.thick/2, sl.oz)
		pb.MoveTo(float32(x), float32(y))
		x, y = v.rim(a, sl.ox, sl.oz, true)
		pb.LineTo(float32(x), float32(y))
		x, y = v.rim(a, sl.ox, sl.oz, false)
		pb.LineTo(float32(x), float32(y))
		x, y = v.at(sl.ox, -v.thick/2, sl.oz)
		pb.LineTo(float32(x), float32(y))
		pb.Close()
		if p, ok := pb.Finish(); ok {
			cv.fill(p, shade(sl.col, pieLightOf(math.Atan2(nx, nz))))
		}
	}
}

// pie3DLabels draws the labels of a 3D pie. They take the places of the
// labels of a flat pie on the ellipse of the top of the pie.
func (cv *canvas) pie3DLabels(v *pieView, p *plot, s *series, start, dir float64) {
	_, back := v.at(0, v.thick/2, -1)
	_, front := v.at(0, v.thick/2, 1)
	r := 0.0
	for j := range 64 {
		x, _ := v.rim(float64(j)*math.Pi/32, 0, 0, true)
		r = max(r, math.Abs(x-v.cx))
	}
	if !(r > 0) {
		return
	}
	cy := (back + front) / 2
	k := (front - back) / (2 * r)
	tags := cv.pieLabels(p, s, v.cx, cy, r, start, dir, k)
	for _, l := range tags {
		if l.moved {
			cv.line(l.ex, l.ey, l.x, l.y, cv.c.defaultTextColor(), 0.5)
		}
		bl := l.b
		bl.center = true
		cv.t.draw(cv.dev, bl, l.x, l.y, l.align(), alignCenter, 0)
	}
}

// The gaps around the plot area of a 3D pie that the file does not place,
// in points. PowerPoint leaves pie3DInset more than a flat chart at each
// side, and more next to the title and the legend.
const (
	pie3DInset       = 3.94
	pie3DTitleGap    = 2.06
	pie3DLegendBelow = 5
	pie3DLegendSide  = 7.5
)

// pie3DArea returns the plot area of a 3D pie in the box b, which is the
// plot area itself when inner says so. The title took the top of the
// chart down to titled.y0, and the legend took titled down to area.
func pie3DArea(b box, inner bool, side float64, titled, area box) box {
	if inner {
		return b
	}
	r := box{b.x0 + pie3DInset, b.y0 + pie3DInset, b.x1 - pie3DInset, b.y1 - pie3DInset}
	if b != area {
		return r
	}
	if titled.y0 > side+1e-6 {
		r.y0 += pie3DTitleGap
	}
	switch {
	case area.y1 < titled.y1-1e-6:
		r.y1 -= pie3DLegendBelow
	case area.y0 > titled.y0+1e-6:
		r.y0 += pie3DLegendBelow
	case area.x1 < titled.x1-1e-6:
		r.x1 -= pie3DLegendSide
	case area.x0 > titled.x0+1e-6:
		r.x0 += pie3DLegendSide
	}
	if !r.ok() {
		return b
	}
	return r
}

// The room that Office keeps in the plot area of a 3D pie that the file
// does not place for the labels that can go outside the pie, at each side,
// in sizes of the text of the labels. PowerPoint keeps it for the labels
// at bestFit and outEnd, and not for the labels at ctr, even when they all
// fit in the pie (page 8 of poi/pptx/libre-office-100610-0.pptx). A flat
// pie makes room for the labels that it measures, and in PowerPoint it is
// smaller by pieRoomScale.
const (
	pieRoomX = 2.62
	pieRoomY = 1.55
)

// pieRoomScale is the scale of the radius of a flat pie or a doughnut that
// the file does not place and whose labels can go outside, in PowerPoint
// (Options.PieRoom). PowerPoint 16 on the Windows VM of the review draws
// such a pie at 0.86 of the size it draws without the labels, in a wide
// frame and in a tall one, and for labels of 10 and 18 points or with the
// names of the categories. It keeps the room even when all the labels fit
// in the slices, and it does not keep it for the labels at ctr or inEnd.
const pieRoomScale = 0.862

// roomLabels reports whether the first series of the pie p has labels
// that can go outside: the labels at bestFit, at outEnd or at the default
// place.
func roomLabels(p *plot) bool {
	if len(p.series) == 0 {
		return false
	}
	l := labelsOf(p, p.series[0])
	if !l.show() {
		return false
	}
	switch l.position {
	case "", "bestFit", "outEnd":
		return true
	}
	return false
}

// pieRoom returns the plot area b of a 3D pie less the room for its
// labels.
func (c *Chart) pieRoom(b box, inner bool) box {
	p := c.plots[0]
	if inner || p.hole > 0 || !roomLabels(p) {
		return b
	}
	size := labelsOf(p, p.series[0]).text.size
	if !(size > 0) {
		size = c.text.size
	}
	r := box{b.x0 + pieRoomX*size, b.y0 + pieRoomY*size, b.x1 - pieRoomX*size, b.y1 - pieRoomY*size}
	if r.w() < b.w()/2 || r.h() < b.h()/2 {
		return b
	}
	return r
}
