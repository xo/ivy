// Copyright (c) The Hayro Authors.
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports hayro src/path.rs.

package render

import (
	"math"

	"github.com/xo/okage"
	"github.com/xo/okage/kurbo"

	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/hayro/interpret"
	"github.com/xo/ivy/internal/hayro/kurboext"
)

// minDashPeriod is MIN_DASH_PERIOD in hayro src/path.rs.
const minDashPeriod = 0.1

// strokeProperties is Renderer::set_stroke_properties in hayro
// src/path.rs. It returns the stroke of okage for the properties, drawn
// with the transform of the drawing.
//
// Port: upstream sets a stroke of kurbo on the context. A dash array of
// okage has an even length, so the port repeats an array of odd length, as
// PDF reads it. A dash array that okage refuses draws no dashes.
//
// Port (D118): upstream widens a stroke thinner than a pixel to a pixel,
// and the outline of text to a quarter of a pixel, outside a pattern and a
// Type 3 glyph. The port keeps the width, and the device covers the exact
// part of each pixel, as MuPDF does. A width of 0, the thinnest line that
// the device can draw, is a hairline of okage, one pixel wide, outside a
// pattern and a Type 3 glyph.
func (r *renderer) strokeProperties(props *interpret.StrokeProps, transform kurbo.Affine) okage.Stroke {
	minFactor := maxFactor(transform)
	lineWidth := rustMaxF32(props.LineWidth, 0.01/minFactor)
	transformedWidth := lineWidth * minFactor
	if !(props.LineWidth > 0) && !r.insidePattern && !r.inType3Glyph {
		lineWidth = 0
	}
	// At most one pixel wide, round caps and joins look like square and
	// bevel ones and are cheaper.
	isThin := transformedWidth <= 1
	stroke := okage.Stroke{
		Width:      lineWidth,
		MiterLimit: props.MiterLimit,
		LineCap:    okage.LineCapButt,
		LineJoin:   okage.LineJoinMiter,
	}
	switch props.LineCap {
	case kurboext.CapRound:
		stroke.LineCap = okage.LineCapRound
		if isThin {
			stroke.LineCap = okage.LineCapSquare
		}
	case kurboext.CapSquare:
		stroke.LineCap = okage.LineCapSquare
	}
	switch props.LineJoin {
	case kurboext.JoinRound:
		stroke.LineJoin = okage.LineJoinRound
		if isThin {
			stroke.LineJoin = okage.LineJoinBevel
		}
	case kurboext.JoinBevel:
		stroke.LineJoin = okage.LineJoinBevel
	}
	var dashPeriod float32
	for _, n := range props.DashArray {
		dashPeriod += float32(math.Abs(float64(n)))
	}
	if dashPeriod*minFactor >= minDashPeriod {
		dashes := props.DashArray
		if len(dashes)%2 == 1 {
			dashes = append(append([]float32(nil), dashes...), dashes...)
		}
		if dash, ok := okage.NewStrokeDash(dashes, props.DashOffset); ok {
			stroke.Dash = dash
		}
	}
	return stroke
}

// strokePath is Renderer::stroke_path in hayro src/path.rs.
func (r *renderer) strokePath(path *kurboext.BezPath, props interpret.DrawProps, strokeProps *interpret.StrokeProps, isText bool) {
	stroke := r.strokeProperties(strokeProps, props.Transform)
	extent := float64(stroke.Width) / 2 * math.Max(float64(stroke.MiterLimit), math.Sqrt2)
	bbox := kurboext.RectInflate(controlBox(path), extent, extent)
	if r.missesTarget(props.Transform.TransformRectBbox(bbox)) {
		return
	}
	end := r.applyDrawProps(props.SoftMask, props.BlendMode)
	defer end()
	shader, clips := r.setPaint(props.Paint, props.Transform, path.BoundingBox, true, float64(stroke.Width))
	if shader == nil {
		return
	}
	defer r.popPaintClips(r.pushPaintClips(clips, interpret.FillRuleNonZero))
	r.dev.Save()
	defer r.dev.Restore()
	r.dev.Concat(toTransform(props.Transform))
	adjust := strokeAdjust(strokeProps, isText)
	// Port (D118): a stroke thinner than a pixel goes to the device as a
	// stroke, which covers the exact part of each pixel, and not as the
	// outline of upstream, which a fill covers with a grid of samples.
	if !adjust && float64(stroke.Width)*float64(maxFactor(props.Transform)) >= 1 {
		if outline := singleSegmentOutline(path, &stroke); outline != nil {
			r.dev.FillPath(outline, okage.FillRuleWinding, shader)
			return
		}
	}
	p := toPath(path)
	if p == nil {
		return
	}
	if adjust {
		display.StrokeAdjusted(r.dev, p, stroke, shader)
		return
	}
	r.dev.StrokePath(p, stroke, shader)
}

// strokeAdjust reports whether a stroke has the stroke adjustment of the
// display device: when the entry SA of the graphics state is true. The
// outlines of text do not. MuPDF and Ghostscript also adjust a stroke only
// when SA is true. Poppler adjusts every stroke.
//
// Port: upstream has no stroke adjustment.
func strokeAdjust(props *interpret.StrokeProps, isText bool) bool {
	return props.StrokeAdjust && !isText
}

// fillPath is Renderer::fill_path in hayro src/path.rs.
func (r *renderer) fillPath(path *okage.Path, bbox func() kurbo.Rect, props interpret.DrawProps, fillRule interpret.FillRule) {
	if path == nil {
		return
	}
	end := r.applyDrawProps(props.SoftMask, props.BlendMode)
	defer end()
	shader, clips := r.setPaint(props.Paint, props.Transform, bbox, false, 0)
	if shader == nil {
		return
	}
	defer r.popPaintClips(r.pushPaintClips(clips, fillRule))
	r.dev.Save()
	defer r.dev.Restore()
	r.dev.Concat(toTransform(props.Transform))
	r.dev.FillPath(path, convertFillRule(fillRule), shader)
}

// drawPath is Renderer::draw_path in hayro src/path.rs.
func (r *renderer) drawPath(path *kurboext.BezPath, props interpret.DrawProps, mode interpret.DrawMode) {
	switch m := mode.(type) {
	case interpret.DrawModeFill:
		r.fillPathOrRect(path, props, m.Rule)
	case interpret.DrawModeStroke:
		r.strokePath(path, props, &m.Props, false)
	case interpret.DrawModeFillAndStroke:
		r.fillPathOrRect(path, props, m.Rule)
		r.strokePath(path, props, &m.Props, false)
	}
}

// fillPathOrRect fills path. A path that is one rectangle and that a
// shading pattern fills fills as fillRect does. Any other path fills as
// fillPath does.
func (r *renderer) fillPathOrRect(path *kurboext.BezPath, props interpret.DrawProps, fillRule interpret.FillRule) {
	if _, ok := props.Paint.(*interpret.ShadingPattern); ok {
		if rect, ok := pathRect(path); ok {
			r.fillRect(rect, props, fillRule)
			return
		}
	}
	r.fillPath(toPath(path), path.BoundingBox, props, fillRule)
}

// drawRect is Renderer::draw_rect in hayro src/path.rs.
func (r *renderer) drawRect(rect kurbo.Rect, props interpret.DrawProps, mode interpret.DrawMode) {
	switch m := mode.(type) {
	case interpret.DrawModeFill:
		r.fillRect(rect, props, m.Rule)
	case interpret.DrawModeStroke:
		path := kurboext.RectToPath(rect, 0.1)
		r.strokePath(&path, props, &m.Props, false)
	case interpret.DrawModeFillAndStroke:
		r.fillRect(rect, props, m.Rule)
		path := kurboext.RectToPath(rect, 0.1)
		r.strokePath(&path, props, &m.Props, false)
	}
}

// fillRect fills the rectangle rect of the user space.
//
// Port: upstream fills the exact rectangle. When a shading pattern fills
// the rectangle on the page, outside a tiling pattern and a glyph of Type
// 3, and the transform keeps it straight, ivy fills the whole pixels that
// it touches, rounded out, as MuPDF and Chrome do (D129,
// hayro/pdf/pattern-shading-type2-many.pdf).
func (r *renderer) fillRect(rect kurbo.Rect, props interpret.DrawProps, fillRule interpret.FillRule) {
	if _, ok := props.Paint.(*interpret.ShadingPattern); ok && !r.insidePattern && !r.inType3Glyph {
		rect = wholePixels(rect, props.Transform)
	}
	r.fillPath(rectPath(rect), func() kurbo.Rect { return rect }, props, fillRule)
}

// wholePixels returns the rectangle of the user space that covers the
// whole pixels of the device that rect touches, when transform keeps rect
// straight. Otherwise it returns rect. An edge less than 1/256 of a pixel
// into a pixel does not touch it.
func wholePixels(rect kurbo.Rect, transform kurbo.Affine) kurbo.Rect {
	a, b, c, d := transform[0], transform[1], transform[2], transform[3]
	if !(b == 0 && c == 0) && !(a == 0 && d == 0) || !invertible(transform) {
		return rect
	}
	dev := transform.TransformRectBbox(rect)
	if kurboext.RectIsZeroArea(dev) {
		return rect
	}
	whole := kurboext.RectExpand(kurboext.RectInflate(dev, -1.0/256, -1.0/256))
	return transform.Inverse().TransformRectBbox(whole)
}

// pathRect returns the rectangle of path when path is one rectangle with
// straight sides: a move, three or four lines, and a close at most.
func pathRect(path *kurboext.BezPath) (kurbo.Rect, bool) {
	els := path.Elements()
	if n := len(els); n > 0 && els[n-1].Kind == kurbo.PathElClosePath {
		els = els[:n-1]
	}
	if len(els) == 5 && els[4].Kind == kurbo.PathElLineTo && els[4].P[0] == els[0].P[0] {
		els = els[:4]
	}
	if len(els) != 4 || els[0].Kind != kurbo.PathElMoveTo {
		return kurbo.Rect{}, false
	}
	var p [4]kurbo.Point
	for i, el := range els {
		if i > 0 && el.Kind != kurbo.PathElLineTo {
			return kurbo.Rect{}, false
		}
		p[i] = el.P[0]
	}
	across := p[0].Y == p[1].Y && p[1].X == p[2].X && p[2].Y == p[3].Y && p[3].X == p[0].X
	down := p[0].X == p[1].X && p[1].Y == p[2].Y && p[2].X == p[3].X && p[3].Y == p[0].Y
	if !across && !down {
		return kurbo.Rect{}, false
	}
	return kurbo.NewRect(min(p[0].X, p[2].X), min(p[0].Y, p[2].Y), max(p[0].X, p[2].X), max(p[0].Y, p[2].Y)), true
}

// maxFactor is max_factor in hayro src/path.rs. It returns the largest
// scale of the transform along its two axes.
func maxFactor(transform kurbo.Affine) float32 {
	x, y := interpret.XYAdvances(transform)
	return float32(math.Max(x.Hypot(), y.Hypot()))
}

// singleSegmentOutline is single_segment_outline in hayro src/path.rs. It
// returns the outline of the stroke of a path of one line, without dashes
// and round caps, or nil.
func singleSegmentOutline(path *kurboext.BezPath, stroke *okage.Stroke) *okage.Path {
	if stroke.Dash != nil {
		return nil
	}
	els := path.Elements()
	if len(els) != 2 || els[0].Kind != kurbo.PathElMoveTo || els[1].Kind != kurbo.PathElLineTo {
		return nil
	}
	p0, p1 := els[0].P[0], els[1].P[0]
	d := p1.Sub(p0)
	length := d.Hypot()
	if length <= 0 || math.IsInf(length, 0) || math.IsNaN(length) {
		return nil
	}
	half := 0.5 * float64(stroke.Width)
	dir := d.Mul(1 / length)
	n := kurbo.NewVec2(-dir.Y, dir.X).Mul(half)
	a, b := p0, p1
	switch stroke.LineCap {
	case okage.LineCapSquare:
		a, b = p0.SubVec(dir.Mul(half)), p1.Add(dir.Mul(half))
	case okage.LineCapRound:
		return nil
	}
	return toPathElements([]kurbo.PathEl{
		kurbo.MoveTo(a.Add(n)),
		kurbo.LineTo(b.Add(n)),
		kurbo.LineTo(b.SubVec(n)),
		kurbo.LineTo(a.SubVec(n)),
		kurbo.ClosePath(),
	})
}

// rustMaxF32 is f32::max of Rust: it returns the other value when one is
// NaN.
func rustMaxF32(a, b float32) float32 {
	return float32(rustMax(float64(a), float64(b)))
}
