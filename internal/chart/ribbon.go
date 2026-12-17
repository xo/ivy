package chart

import (
	"image/color"
	"math"
)

// The layout and the light of a 3D line or area chart with axes at right
// angles, measured on PowerPoint 2024 at 384 dpi.
const (
	// ribbonMarginX and ribbonMarginY are the parts of the width and the
	// height of the plot area that the box of the plot leaves free.
	// ribbonLeft is the part of the free width at the left.
	ribbonMarginX = 0.0098
	ribbonMarginY = 0.0094
	ribbonLeft    = 0.35
	// ribbonThick is the thickness of a ribbon in points.
	ribbonThick = 1.2
	// ribbonLabelGap is the space at the right of a point of a ribbon
	// before its label, in points, past the gap of a label of a flat line
	// (pointLabel). PowerPoint keeps it as for a marker 7 points wide,
	// though a ribbon has no markers.
	ribbonLabelGap = 3.5
	// The shade of a face is lightAmbient, and the parts of its normal to
	// the right, up and toward the eye times lightRight, lightUp and
	// lightFront. So the front of a box has the color of its series, its
	// top topShade times it and its side sideShade times it.
	lightAmbient = 0.4
	lightRight   = 0.24
	lightUp      = 0.358
	lightFront   = 0.6
)

// light returns the shade of a face whose normal goes nx to the right, ny
// up and nz toward the eye.
func light(nx, ny, nz float64) float64 {
	l := math.Hypot(math.Hypot(nx, ny), nz)
	if !(l > 0) {
		return 1
	}
	k := (lightRight*nx + lightUp*ny + lightFront*nz) / l
	return min(1, lightAmbient+max(0, k))
}

// ribbon returns the first plot of 3D lines or areas of the chart, or nil.
func (c *Chart) ribbon() *plot {
	for _, p := range c.plots {
		if p.ribbon3D && (p.kind == kindLine || p.kind == kindArea) && !p.secondary {
			return p
		}
	}
	return nil
}

// rows returns the number of rows of the 3D plot p: a row for each series
// along the axis of the series, or one row for the stacked series.
func (p *plot) rows() int {
	if p.grouping == "standard" && len(p.series) > 0 {
		return len(p.series)
	}
	return 1
}

// ribbonDepth places the box of the 3D line or area plot p in the plot
// area s, as depth3D does for the bars. A row is as deep as a category is
// wide, times depthPercent. The height of a box with an axis of the series
// is hPercent of the half of its width and of two categories for each
// pair of series, whatever the depth and the angles of the view, and
// hPercent is the height of the plot area over its width when the file
// does not give it. The height of a box with one row is hPercent of its
// width, or the height of the plot area.
func (pl *plane) ribbonDepth(p *plot, s box) {
	c := pl.c
	sx, sy := c.angles()
	if sx == 0 && sy == 0 {
		s = box{s.x0 + s.w()*flatMargin, s.y0 + s.h()*flatMargin, s.x1 - s.w()*flatMargin, s.y1 - s.h()*flatMargin}
	} else {
		left, top := ribbonLeft, topPart
		if sy < 0 {
			left = 1 - left
		}
		if sx < 0 {
			top = 1 - top
		}
		mx, my := s.w()*ribbonMarginX, s.h()*ribbonMarginY
		s = box{s.x0 + mx*left, s.y0 + my*top, s.x1 - mx*(1-left), s.y1 - my*(1-top)}
	}
	w, h := s.w(), s.h()
	rows := p.rows()
	cats := float64(max(1, pl.n))
	// r is the depth of the plot over its width
	r := c.view.depth / 100 * float64(rows) / cats
	ratio := c.view.height / 100
	if p.grouping == "standard" {
		hp := c.view.height
		if math.IsNaN(hp) {
			hp = 100 * h / w
		}
		ratio = hp / 100 * (1 + float64(2*(rows/2))/cats) / 2
	}
	fw := w / (1 + r*math.Abs(sy))
	var fh float64
	if !math.IsNaN(ratio) {
		fw = min(fw, h/(ratio+r*math.Abs(sx)))
		fh = ratio * fw
	}
	d := &depth{dx: r * fw * sy, dy: r * fw * sx, bar: 1 / (1 + p.gapDepth/100), rows: rows, sx: sx, sy: sy}
	if math.IsNaN(ratio) {
		fh = h - math.Abs(d.dy)
	}
	if !(fw > w*0.2) || !(fh > h*0.2) {
		d.dx, d.dy, fw, fh = 0, 0, w, h
	}
	ox := s.x0 + (w-fw-math.Abs(d.dx))/2 + max(-d.dx, 0)
	oy := s.y1 - (h-fh-math.Abs(d.dy))/2 - max(-d.dy, 0)
	front := box{ox, oy - fh, ox + fw, oy}
	d.scene = box{min(front.x0, front.x0+d.dx), min(front.y0, front.y0-d.dy), max(front.x1, front.x1+d.dx), max(front.y1, front.y1-d.dy)}
	pl.d3 = d
	pl.in = front
}

// rowDepth returns the depths of the front and of the back of the ribbon
// or the slab of the row k, as fractions of the depth of the plot. It
// takes the middle of its row, less the gap of the depth.
func (d *depth) rowDepth(k int) (z0, z1 float64) {
	n := float64(max(1, d.rows))
	c := (float64(k) + 0.5) / n
	half := d.bar / n / 2
	return c - half, c + half
}

// at returns the point x, y of the front of the plot moved back by z, a
// fraction of the depth of the plot.
func (d *depth) at(p [2]float64, z float64) [2]float64 {
	return [2]float64{p[0] + d.dx*z, p[1] - d.dy*z}
}

// top returns the normal of the face that goes back from the edge a to
// b, with y up, and whether the eye sees its upper side. The normal is the
// one of the side that the eye sees.
func (d *depth) top(a, b [2]float64) (nx, ny float64, upper bool) {
	nx, ny = b[1]-a[1], b[0]-a[0]
	if ny < 0 || ny == 0 && nx < 0 {
		nx, ny = -nx, -ny
	}
	// the eye looks from sy to the right, sx up and 1 toward the front
	upper = nx*d.sy+ny*d.sx > 0
	if !upper {
		nx, ny = -nx, -ny
	}
	return nx, ny, upper
}

// ribbonRows returns the series of a 3D plot in the order that they draw:
// from the back row to the front one, or from the first series to the last
// one in one row.
func ribbonRows(p *plot, rows int) []int {
	out := make([]int, len(p.series))
	for i := range out {
		out[i] = i
		if rows > 1 {
			out[i] = len(out) - 1 - i
		}
	}
	return out
}

// face fills the polygon pts with the color col.
func (pl *plane) face(col color.NRGBA, pts ...[2]float64) {
	if p := polygon(pts); p != nil && col.A > 0 {
		pl.cv.fill(p, col)
	}
}

// segments returns the order of the segments of a ribbon or a slab of n
// points, from the one farthest from the eye.
func (d *depth) segments(n int) []int {
	out := make([]int, max(0, n-1))
	for i := range out {
		out[i] = i
		if d.dx < 0 {
			out[i] = len(out) - 1 - i
		}
	}
	return out
}

// lines3D draws the series of a 3D line plot as ribbons: a strip as deep
// as its row less the gap of the depth, along the line, with a thin front.
// The eye sees the top of a strip, or its bottom when it rises steeply.
func (pl *plane) lines3D(p *plot) {
	d := pl.d3
	stacked := p.grouping == "stacked" || p.grouping == "percentStacked"
	var highs [][]float64
	if stacked {
		_, highs = pl.stack(p)
	}
	for _, k := range ribbonRows(p, d.rows) {
		s := p.series[k]
		row := 0
		if d.rows > 1 {
			row = k
		}
		z0, z1 := d.rowDepth(row)
		col := s.color
		if s.noFill && s.hasLine {
			col = s.line
		}
		if col.A == 0 {
			continue
		}
		thick := ribbonThick
		if s.lineWidth > 0 {
			thick = s.lineWidth
		}
		n := min(pl.n, max(len(s.vals), len(s.cats)))
		lab := labelsOf(p, s)
		var run [][2]float64
		flush := func() {
			for _, i := range d.segments(len(run)) {
				a, b := run[i], run[i+1]
				nx, ny, _ := d.top(a, b)
				pl.face(shade(col, light(nx, ny, 0)), d.at(a, z0), d.at(b, z0), d.at(b, z1), d.at(a, z1))
				fa, fb := d.at(a, z0), d.at(b, z0)
				pl.face(col, fa, fb, [2]float64{fb[0], fb[1] + thick}, [2]float64{fa[0], fa[1] + thick})
			}
			run = run[:0]
		}
		for i := range n {
			v := value(s, i)
			if stacked && k < len(highs) && i < len(highs[k]) {
				v = highs[k][i]
			}
			if math.IsNaN(v) && pl.c.blanks == "zero" {
				v = 0
			}
			if math.IsNaN(v) {
				if !s.span && pl.c.blanks != "span" {
					flush()
				}
				continue
			}
			x, y := pl.pt(pl.center(i), v, false)
			run = append(run, [2]float64{x, y})
			// PowerPoint puts the label of a point at the right of the
			// point in the middle of the depth of its ribbon
			t, ok := tagOf(lab, i, func(l labels) string {
				return labelText(l, seriesName(s), pl.catName(s, i), value(s, i), math.NaN(), s.format)
			})
			if ok {
				at := d.at([2]float64{x, y}, (z0+z1)/2)
				pl.pointLabel(t, at[0], pl.inside(t, at[1]), ribbonLabelGap)
			}
		}
		flush()
	}
}

// areas3D draws the series of a 3D area plot as slabs as deep as their
// row less the gap of the depth: the tops that the eye sees, the end that
// faces it and the front.
func (pl *plane) areas3D(p *plot) {
	d := pl.d3
	stacked := p.grouping == "stacked" || p.grouping == "percentStacked"
	var lows, highs [][]float64
	if stacked {
		lows, highs = pl.stack(p)
	}
	origin := pl.origin(false)
	for _, k := range ribbonRows(p, d.rows) {
		s := p.series[k]
		row := 0
		if d.rows > 1 {
			row = k
		}
		z0, z1 := d.rowDepth(row)
		n := min(pl.n, max(len(s.vals), len(s.cats)))
		if n == 0 || s.noFill || s.color.A == 0 {
			continue
		}
		col := s.color
		top := make([][2]float64, n)
		bottom := make([][2]float64, n)
		// mids are the middles of the slab before the box cuts it
		mids := make([]float64, n)
		for i := range n {
			v, b := value(s, i), origin
			if stacked && k < len(highs) && i < len(highs[k]) {
				v, b = highs[k][i], lows[k][i]
				if math.IsNaN(v) {
					v, b = 0, 0
				}
			}
			if math.IsNaN(v) {
				v = origin
			}
			top[i][0], top[i][1] = pl.pt(pl.center(i), v, false)
			bottom[i][0], bottom[i][1] = pl.pt(pl.center(i), b, false)
			mids[i] = (top[i][1] + bottom[i][1]) / 2
			// Office cuts a slab at the top and the bottom of the box
			top[i][1] = min(max(top[i][1], pl.in.y0), pl.in.y1)
			bottom[i][1] = min(max(bottom[i][1], pl.in.y0), pl.in.y1)
		}
		// PowerPoint centers the label of a point between the top and the
		// bottom of the slab, in the middle of its depth, even when the box
		// cuts the slab
		if lab := labelsOf(p, s); lab.any() {
			for i := range n {
				v := value(s, i)
				if math.IsNaN(v) {
					continue
				}
				t, ok := tagOf(lab, i, func(l labels) string {
					return labelText(l, seriesName(s), pl.catName(s, i), v, math.NaN(), s.format)
				})
				if ok {
					at := d.at([2]float64{top[i][0], mids[i]}, (z0+z1)/2)
					pl.label(t, at[0], pl.inside(t, at[1]), alignCenter, alignCenter)
				}
			}
		}
		// the end that faces the eye
		end := n - 1
		if d.dx < 0 {
			end = 0
		}
		if d.dx != 0 {
			nx := math.Copysign(1, d.dx)
			pl.face(shade(col, light(nx, 0, 0)), d.at(top[end], z0), d.at(top[end], z1), d.at(bottom[end], z1), d.at(bottom[end], z0))
		}
		for _, i := range d.segments(n) {
			a, b := top[i], top[i+1]
			if nx, ny, upper := d.top(a, b); upper {
				pl.face(shade(col, light(nx, ny, 0)), d.at(a, z0), d.at(b, z0), d.at(b, z1), d.at(a, z1))
			}
		}
		front := make([][2]float64, 0, 2*n)
		for i := range n {
			front = append(front, d.at(top[i], z0))
		}
		for i := n - 1; i >= 0; i-- {
			front = append(front, d.at(bottom[i], z0))
		}
		pl.face(col, front...)
		if line := pl.cv.outline(s); line.A > 0 {
			if path := polygon(front); path != nil {
				width := s.lineWidth
				if !(width > 0) {
					width = outlineWidth
				}
				pl.cv.stroke(path, line, width, s.dash, true)
			}
		}
	}
}

// seriesAxis draws the names of the series of a 3D plot with rows along
// the right edge of its floor, from the front to the back.
func (pl *plane) seriesAxis(p *plot) {
	c := pl.c
	d := pl.d3
	if !c.ser.present || c.ser.deleted || d.rows < 2 {
		return
	}
	off := pl.tickOut(c.ser) + gapLabel
	x, y := pl.in.x1, pl.in.y1
	if d.dx < 0 {
		x = pl.in.x0
	}
	for k, s := range p.series {
		z0, z1 := d.rowDepth(k)
		at := d.at([2]float64{x, y}, (z0+z1)/2)
		b := block{lines: []string{seriesName(s)}, st: c.ser.text}
		if d.dx < 0 {
			pl.cv.t.draw(pl.cv.dev, b, at[0]-off, at[1], alignEnd, alignCenter, 0)
		} else {
			pl.cv.t.draw(pl.cv.dev, b, at[0]+off, at[1], alignStart, alignCenter, 0)
		}
	}
}

// inside returns the y of the middle of the label t at y, moved so that
// the label stays in the chart, as PowerPoint keeps the labels of a 3D line
// or area plot whose values go past the top of the box.
func (pl *plane) inside(t tag, y float64) float64 {
	_, h := pl.cv.t.size(block{lines: t.lines, st: t.st, spans: t.spans})
	if !(h > 0) || h >= pl.cv.h {
		return y
	}
	return min(max(y, h/2), pl.cv.h-h/2)
}
