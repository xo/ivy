package drawingml

import (
	"context"
	"errors"
	"math"
	"strings"
	"unicode"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// This file draws the text of a text body with a preset text warp, such as
// the WordArt of PowerPoint (a:prstTxWarp, ECMA-376 Part 1, 20.1.9.19). The
// text draws as the outlines of its glyphs, with the fill and the outline
// of each run, bent by the warp (warp.go). Each paragraph is one line, and
// the lines fill the box of the text as the WordArt of internal/odraw does:
// each line fills its share of the height, and the longest line fills the
// width.

// maxWordArtRunes bounds the characters of the text of a warp.
const maxWordArtRunes = 4096

// artPath is an outline of the glyphs of a run of the text of a warp, with
// the fill and the outline of the run.
type artPath struct {
	path  *okage.Path
	paint Paint
	line  Line
	// shadow is the outer shadow of the run, or nil.
	shadow *Shadow
}

// warped reports whether the text body draws with a preset text warp.
func (tb *TextBody) warped() bool {
	w := tb.Body.Warp
	if !w.OK {
		return false
	}
	if archCurves[w.V.Preset] || tb.buttonArch() {
		return true
	}
	g, ok := warpGeometry(w.V.Preset)
	return ok && len(g.paths) >= 2 && len(g.paths)%2 == 0 && !strings.HasPrefix(w.V.Preset, "textButton")
}

// buttonArch reports whether the text body draws with the warp textButton
// as an arch up. The warp puts the first paragraph along the arc at the
// top of the button, the second along the line across its middle and the
// third along the arc at its bottom. PowerPoint draws a text of one
// paragraph along the top arc, as the arch up of the same angle draws it
// (libreoffice/pptx/tdf116350-texteffects.pptx). A text of more
// paragraphs draws flat.
func (tb *TextBody) buttonArch() bool {
	return tb.Body.Warp.OK && tb.Body.Warp.V.Preset == "textButton" && len(tb.Paragraphs) == 1
}

// wordArtOp returns the operation that draws the text body of the figure f
// with its warp, in the box r of the text in the box of the shape, or nil
// when the text draws nothing. The warp takes the whole box, without the
// insets of the text, as in PowerPoint.
func (s *Scene) wordArtOp(f *Figure, r okage.Rect) sceneOp {
	w, h := float64(r.Width()), float64(r.Height())
	if !(w > 0) || !(h > 0) {
		return nil
	}
	paths := s.wordArt(f.Text, f.Theme, w, h)
	if len(paths) == 0 {
		return nil
	}
	box, ok := okage.RectFromXYWH(0, 0, float32(w), float32(h))
	if !ok {
		return nil
	}
	m := f.TextTransform.PreTranslate(r.X(), r.Y())
	return drawOp(m, func(ctx context.Context, dev display.Device, scale float64) error {
		for _, p := range paths {
			drawArtShadow(dev, p, scale)
		}
		var errs []error
		for _, p := range paths {
			if p.paint.Visible() {
				if err := p.paint.FillPath(ctx, dev, p.path, okage.FillRuleWinding, box, scale); err != nil {
					errs = append(errs, err)
				}
			}
			if p.line.Visible() {
				p.line.StrokePath(dev, p.path, box)
			}
		}
		return errors.Join(errs...)
	})
}

// drawArtShadow draws the outer shadow of the outline p of the glyphs of a
// run of a warp, under all the glyphs of the warp, as PowerPoint draws the
// shadow of a run (page 1 of libreoffice/pptx/tdf114848.pptx). The
// shadow covers the fill and the line of the glyphs. A skewed shadow is
// left out, as in textShadow.
func drawArtShadow(dev display.Device, p artPath, scale float64) {
	sh := p.shadow
	if sh == nil || sh.Color.A == 0 || sh.KX != 0 || sh.KY != 0 ||
		math.Abs(sh.SX-1) > maxShadowScale || math.Abs(sh.SY-1) > maxShadowScale {
		return
	}
	var paths []*okage.Path
	var stroke []bool
	if p.paint.Visible() {
		paths, stroke = append(paths, p.path), append(stroke, false)
	}
	if p.line.Visible() {
		paths, stroke = append(paths, p.path), append(stroke, true)
	}
	if len(paths) == 0 {
		return
	}
	dev.Save()
	defer dev.Restore()
	dev.Concat(okage.TransformFromTranslate(float32(sh.DX), float32(sh.DY)))
	if blurredShadow(dev, paths, stroke, p.line.stroke(), sh.Color, sh.Blur, scale) {
		return
	}
	shader := okage.SolidColor(sh.Color.Okage())
	for i, q := range paths {
		if stroke[i] {
			dev.StrokePath(q, p.line.stroke(), shader)
		} else {
			dev.FillPath(q, okage.FillRuleWinding, shader)
		}
	}
}

// wordArt returns the outlines of the glyphs of the text body tb in its
// box of w by h points, bent by its warp.
func (s *Scene) wordArt(tb *TextBody, theme *Theme, w, h float64) []artPath {
	db := fontdb.Of(s.cfg)
	faces := map[faceKey]*font.Face{}
	var lines []artLine
	widest, advWidest, total := float32(0), float32(0), float32(0)
	budget := maxWordArtRunes
	for i := range tb.Paragraphs {
		p := &tb.Paragraphs[i]
		var runs []artPath
		pen, size := float32(0), float32(0)
		for _, r := range p.Runs {
			if r.Break || r.Text == "" {
				continue
			}
			face := wordArtFace(db, faces, ThemeFontLang(r.Style.Latin.Or(""), theme, r.Style.Lang.Or("")), r.Style.Bold.Or(false), r.Style.Italic.Or(false))
			if face == nil {
				continue
			}
			text := r.Text
			if r.Style.Caps.Or("none") != "none" {
				text = strings.ToUpper(text)
			}
			sz := float32(r.Style.Size.Or(18))
			size = max(size, sz)
			var q *okage.Path
			q, pen, budget = glyphOutlines(face, text, sz, pen, budget)
			if q == nil {
				continue
			}
			paint := r.Style.Paint.Or(Solid(Black))
			ap := artPath{path: q, paint: paint, line: r.Style.Outline.Or(Line{Paint: Paint{Kind: PaintNone}})}
			if sh := r.Style.Shadow; sh.OK {
				ap.shadow = &sh.V
			}
			runs = append(runs, ap)
		}
		if len(runs) == 0 {
			continue
		}
		var b okage.Rect
		for k, r := range runs {
			rb, ok := r.path.ComputeTightBounds()
			if !ok {
				continue
			}
			if k == 0 || b.Width() == 0 && b.Height() == 0 {
				b = rb
			} else if u, ok := okage.RectFromLTRB(min(b.Left(), rb.Left()), min(b.Top(), rb.Top()), max(b.Right(), rb.Right()), max(b.Bottom(), rb.Bottom())); ok {
				b = u
			}
		}
		if !(b.Width() > 0) || !(b.Height() > 0) {
			continue
		}
		l := artLine{runs: runs, b: b, size: size, align: p.Style.Align.Or("l")}
		// PowerPoint fits the advance of the line to the box, with the
		// spaces at its end: "Text Wave 1 " of page 2 of
		// libreoffice/pptx/tdf114848.pptx ends 15 pixels short of the
		// right of its box
		l.left, l.right = min(0, b.Left()), max(pen, b.Right())
		lines = append(lines, l)
		widest = max(widest, b.Width())
		advWidest = max(advWidest, l.right-l.left)
		total += b.Height()
	}
	if len(lines) == 0 || widest == 0 {
		return nil
	}
	tw := tb.Body.Warp.V
	if tb.buttonArch() {
		tw.Preset = "textArchUp"
	}
	if archCurves[tw.Preset] {
		return archText(lines, tw, widest, w, h, tb.Body.FromWordArt.Or(false))
	}
	// the baselines of the lines are a line pitch apart, and the text from
	// the top of the first line to the bottom of the last fills the height
	bases := make([]float32, len(lines))
	for i := 1; i < len(lines); i++ {
		bases[i] = bases[i-1] + lines[i].size*archPitch
	}
	first, last := lines[0].b.Top(), bases[len(lines)-1]+lines[len(lines)-1].b.Bottom()
	if !(last > first) {
		return nil
	}
	sy := float32(h) / (last - first)
	var out []artPath
	for i, l := range lines {
		lw := l.right - l.left
		sx := float32(w) / advWidest
		x := float32(0)
		switch l.align {
		case "just", "dist", "justLow":
			sx = float32(w) / lw
		case "ctr":
			x = (float32(w) - lw*sx) / 2
		case "r":
			x = float32(w) - lw*sx
		}
		t := okage.TransformFromRow(sx, 0, 0, sy, x-l.left*sx, (bases[i]-first)*sy)
		for _, r := range l.runs {
			if q, ok := r.path.Transform(t); ok {
				r.path = q
				out = append(out, r)
			}
		}
	}
	if wp := envelopeWarp(tw, w, h); wp != nil {
		for i := range out {
			if q, ok := WarpPath(out[i].path, wp, w, h); ok {
				out[i].path = q
			}
		}
	}
	return out
}

// artLine is a paragraph of the text of a warp: the outlines of its runs
// at their sizes on one baseline, their bounds, the largest size of a run
// and the alignment.
type artLine struct {
	runs []artPath
	b    okage.Rect
	// left and right are the ends of the advance of the line, with the
	// ink that passes them.
	left, right float32
	size        float32
	align       string
}

// archCurves holds the preset text warps whose text follows one arc of the
// ellipse of the box: the first line runs along the arc, and the other
// lines stack outward from it.
var archCurves = map[string]bool{
	"textArchUp":   true,
	"textArchDown": true,
	"textCircle":   true,
}

// The line pitch and the ascent of a line of the text of an arch, as shares
// of its size.
const (
	archPitch  = 1.2
	archAscent = 0.9
)

// archText returns the outlines of the lines of the text of the arch tw in
// a box of w by h points, whose widest line is widest points wide. As
// PowerPoint draws them, the text keeps the shape of its glyphs: the
// baseline of the first line runs along the arc of the ellipse of the box,
// and the other lines stack outward from the first, out of the box. The
// text of a WordArt object of an older Office, stretch, scales so that the
// widest line fills the arc (libreoffice/pptx/slides-3x2.pptx). Other text
// keeps its size, and shrinks only to fit the arc. It starts where the
// alignment of its first paragraph puts it on the arc
// (libreoffice/pptx/tdf116350-texteffects.pptx).
func archText(lines []artLine, tw TextWarp, widest float32, w, h float64, stretch bool) []artPath {
	height := float32(0)
	for _, l := range lines {
		height += l.size * archPitch
	}
	if !(height > 0) {
		return nil
	}
	// ECMA-376 gives the angle as the direction of the end of the arc from
	// the center (Part 1, 20.1.9.3), but PowerPoint ends the arc at that
	// angle of the parameter of the ellipse, which sweeps less on a wide
	// box: 254 degrees in place of 293 on page 1 of
	// libreoffice/pptx/slides-3x2.pptx
	angle := tw.archAngle()
	up := tw.Preset != "textArchDown"
	// The arc of an arch up runs clockwise from the angle to its mirror
	// about the top, 540 degrees less the angle, the long way round when
	// the angle is past the top, as the guides of
	// presetTextWarpDefinitions.xml give it (the blue text of
	// libreoffice/pptx/tdf116350-texteffects.pptx). The arc of an arch
	// down runs counterclockwise from 180 degrees less the angle to the
	// angle, and the arc of a circle clockwise from the angle to its
	// mirror about the right.
	base := 180.0
	if tw.Preset == "textCircle" {
		base = 360
	}
	sweep := math.Mod(base-2*angle, 360)
	if sweep <= 0 {
		sweep += 360
	}
	if math.IsNaN(sweep) {
		sweep = 180
	}
	span := sweep * math.Pi / 180
	mid := -angle*math.Pi/180 - span/2
	if !up {
		mid = (angle-180)*math.Pi/180 + span/2
	}
	el := newEllipseArc(w/2, h/2, mid, span, up)
	scale := el.length / float64(widest)
	if math.IsNaN(scale) || !(scale > 0) {
		return nil
	}
	// lead is the length of the arc before the text
	lead := 0.0
	if !stretch && scale > 1 {
		scale = 1
		lead = (el.length - float64(widest)) * arcAlign(lines[0].align)
	}
	// out returns the distance out of the ellipse of the point y below the
	// first baseline of the text: toward the tops of the glyphs of an arch
	// up, and toward their bottoms for an arch down
	out := func(y float64) float64 {
		if up {
			return -y * scale
		}
		return y * scale
	}
	var paths []artPath
	top, first := float32(0), lines[0].size*archAscent
	for _, l := range lines {
		x := float32(0)
		switch l.align {
		case "ctr":
			x = (widest - l.b.Width()) / 2
		case "r":
			x = widest - l.b.Width()
		}
		base := top + l.size*archAscent
		top += l.size * archPitch
		// each line runs by its length along the ellipse through its
		// baseline, so that the lines out of the first keep their
		// spacing
		d := out(float64(base - first))
		line := el
		if d != 0 && w/2+d > 0 && h/2+d > 0 {
			line = newEllipseArc(w/2+d, h/2+d, mid, span, up)
		}
		start := lead * line.length / el.length
		wp := Warp(func(u, v float64) (float64, float64) {
			px, py := line.at(start+u*float64(widest)*scale, out(v*float64(height)-float64(base)))
			return 0.5 + px/w, 0.5 + py/h
		})
		t := okage.TransformFromTranslate(x-l.b.Left(), base)
		for _, r := range l.runs {
			q, ok := r.path.Transform(t)
			if !ok {
				continue
			}
			if q, ok = WarpPath(q, wp, float64(widest), float64(height)); !ok {
				continue
			}
			if q, ok = q.Transform(okage.TransformFromScale(float32(w)/widest, float32(h)/height)); ok {
				r.path = q
				paths = append(paths, r)
			}
		}
	}
	return paths
}

// arcAlign returns the share of the free length of an arc before a text of
// the alignment a: 0 for the start, 0.5 for the middle and 1 for the end.
func arcAlign(a string) float64 {
	switch a {
	case "ctr":
		return 0.5
	case "r":
		return 1
	}
	return 0
}

// ellipseSteps is the number of the pieces of an arc that measure its
// length.
const ellipseSteps = 256

// ellipseArc is an arc of the ellipse of the radii rx and ry about the
// origin, with y down, which the text of an arch follows.
type ellipseArc struct {
	rx, ry float64
	// start is the angle of the start of the arc, counterclockwise from
	// the right, and dir is 1 for an arc that goes counterclockwise and -1
	// for one that goes clockwise.
	start, dir, span float64
	// lengths holds the length of the arc at each of the steps of its angle.
	lengths [ellipseSteps + 1]float64
	length  float64
}

// newEllipseArc returns the arc of the ellipse of the radii rx and ry over
// span radians about the direction mid. It goes clockwise when up is set,
// and counterclockwise when it is not.
func newEllipseArc(rx, ry, mid, span float64, up bool) *ellipseArc {
	e := &ellipseArc{rx: rx, ry: ry, start: mid - span/2, dir: 1, span: span}
	if up {
		e.start, e.dir = mid+span/2, -1
	}
	prevX, prevY := e.point(0)
	for i := 1; i <= ellipseSteps; i++ {
		x, y := e.point(float64(i) / ellipseSteps)
		e.lengths[i] = e.lengths[i-1] + math.Hypot(x-prevX, y-prevY)
		prevX, prevY = x, y
	}
	e.length = e.lengths[ellipseSteps]
	return e
}

// angle returns the angle at the share t of the arc.
func (e *ellipseArc) angle(t float64) float64 {
	return e.start + e.dir*e.span*t
}

// point returns the point at the share t of the arc.
func (e *ellipseArc) point(t float64) (float64, float64) {
	a := e.angle(t)
	return e.rx * math.Cos(a), -e.ry * math.Sin(a)
}

// at returns the point at the length l along the arc, moved by off points
// out of the ellipse along its normal. A length beyond the ends of the arc
// goes on along the ellipse.
func (e *ellipseArc) at(l, off float64) (float64, float64) {
	var t float64
	switch {
	case !(e.length > 0):
	case l <= 0:
		t = l / e.length
	case l >= e.length:
		t = l / e.length
	default:
		i := min(sortSearch(e.lengths[:], l), ellipseSteps)
		lo, hi := e.lengths[max(i-1, 0)], e.lengths[i]
		f := 0.0
		if hi > lo {
			f = (l - lo) / (hi - lo)
		}
		t = (float64(max(i-1, 0)) + f) / ellipseSteps
	}
	a := e.angle(t)
	x, y := e.rx*math.Cos(a), -e.ry*math.Sin(a)
	// the outward normal of the ellipse
	nx, ny := e.ry*math.Cos(a), -e.rx*math.Sin(a)
	if n := math.Hypot(nx, ny); n > 0 {
		x, y = x+off*nx/n, y+off*ny/n
	}
	return x, y
}

// sortSearch returns the index of the first value of the ascending values
// that is at least v, or len(values).
func sortSearch(values []float64, v float64) int {
	lo, hi := 0, len(values)
	for lo < hi {
		m := (lo + hi) / 2
		if values[m] < v {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// faceKey names a face of the text of a warp.
type faceKey struct {
	name         string
	bold, italic bool
}

// wordArtFace returns the face of the font name of db, or of the sans serif
// family, or nil. faces keeps the faces that it finds.
func wordArtFace(db *svg.FontDatabase, faces map[faceKey]*font.Face, name string, bold, italic bool) *font.Face {
	k := faceKey{name, bold, italic}
	if f, ok := faces[k]; ok {
		return f
	}
	weight := uint16(400)
	if bold {
		weight = 700
	}
	id, ok := fontdb.Find(db, name, weight, italic)
	if !ok {
		q := svg.FontQuery{
			Families: []svg.FontFamily{{Kind: svg.FontFamilySansSerif}},
			Weight:   weight,
			Stretch:  svg.DefaultFontStretch(),
		}
		if italic {
			q.Style = svg.FontStyleItalic
		}
		id, ok = db.Query(q)
	}
	var f *font.Face
	if ok {
		f = fontdb.NewFace(db, id, nil)
	}
	faces[k] = f
	return f
}

// glyphOutlines returns the outlines of the glyphs of text in the face at
// size points, on the baseline from the pen, the pen after the text, and
// what is left of the budget of characters. It returns a nil path when the
// text draws nothing.
func glyphOutlines(face *font.Face, text string, size, pen float32, budget int) (*okage.Path, float32, int) {
	pb := okage.NewPathBuilder()
	for _, r := range text {
		if budget <= 0 {
			break
		}
		budget--
		if unicode.IsControl(r) {
			continue
		}
		gid, ok := face.Glyph(r)
		if !ok {
			continue
		}
		if o := face.Outline(gid); o != nil {
			// Transform changes the path, and the face keeps its outlines
			if q, ok := o.Clone().Transform(okage.TransformFromRow(size, 0, 0, size, pen, 0)); ok {
				pb.PushPath(q)
			}
		}
		pen += face.Advance(gid) * size
		if math.IsInf(float64(pen), 0) || math.IsNaN(float64(pen)) {
			break
		}
	}
	p, ok := pb.Finish()
	if !ok {
		return nil, pen, budget
	}
	return p, pen, budget
}
