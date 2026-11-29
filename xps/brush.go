package xps

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/xo/ivy"
	"github.com/xo/ivy/icc"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/raster"
	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
)

// brush is a brush of XPS, ready to fill a path. A brush is a shader, or a
// function that draws its content, for an ImageBrush or a VisualBrush that
// does not tile.
type brush struct {
	shader okage.Shader
	// draw draws the content onto d, whose transform is ctm, in the user
	// space of the fill, without a clip.
	draw func(d display.Device, ctm okage.Transform)
	// pix keeps the pixmap of a tile alive for its pattern.
	pix *okage.Pixmap
}

// paint fills p with b on the device d, whose transform is ctm.
func (b *brush) paint(d display.Device, ctm okage.Transform, p *okage.Path, rule okage.FillRule) {
	if b.draw == nil {
		d.FillPath(p, rule, b.shader)
		return
	}
	d.Save()
	defer d.Restore()
	d.ClipPath(p, rule)
	b.draw(d, ctm)
}

// parseColor parses a color of XPS: #RRGGBB, #AARRGGBB, sc#R,G,B,
// sc#A,R,G,B, or ContextColor with the values of its profile.
func parseColor(s string) (okage.Color, error) {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "#"):
		hex := s[1:]
		if len(hex) == 6 {
			hex = "ff" + hex
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || len(hex) != 8 {
			return okage.Color{}, fmt.Errorf("color %q: %w", s, ivy.ErrFormat)
		}
		return okage.ColorFromRGBA8(uint8(v>>16), uint8(v>>8), uint8(v), uint8(v>>24)), nil
	case strings.HasPrefix(s, "sc#"):
		v, err := numbers(s[3:])
		if err != nil || (len(v) != 3 && len(v) != 4) {
			return okage.Color{}, fmt.Errorf("color %q: %w", s, ivy.ErrFormat)
		}
		a := float32(1)
		if len(v) == 4 {
			a, v = v[0], v[1:]
		}
		c, _ := okage.ColorFromRGBA(srgb(v[0]), srgb(v[1]), srgb(v[2]), clamp(a))
		return c, nil
	case strings.HasPrefix(s, "ContextColor"):
		// the values follow the URI of the profile: the alpha, then the
		// channels. ivy reads them as gray, RGB or CMYK, and ignores the
		// profile (D5). CMYK takes the default CMYK profile of ivy, a
		// profile of print as the profiles of XPS files are (D61)
		fields := strings.Fields(s)
		if len(fields) < 3 {
			return okage.Color{}, fmt.Errorf("color %q: %w", s, ivy.ErrFormat)
		}
		v, err := numbers(strings.Join(fields[2:], " "))
		if err != nil || len(v) < 2 {
			return okage.Color{}, fmt.Errorf("color %q: %w", s, ivy.ErrFormat)
		}
		a, ch := clamp(v[0]), v[1:]
		var c okage.Color
		switch len(ch) {
		case 1:
			c, _ = okage.ColorFromRGBA(clamp(ch[0]), clamp(ch[0]), clamp(ch[0]), a)
		case 3:
			c, _ = okage.ColorFromRGBA(clamp(ch[0]), clamp(ch[1]), clamp(ch[2]), a)
		default:
			c = cmykColor(clamp(ch[0]), clamp(ch[1]), clamp(ch[2]), clamp(ch[3]), a)
		}
		return c, nil
	}
	return okage.Color{}, fmt.Errorf("color %q: %w", s, ivy.ErrFormat)
}

// cmykColors holds the colors of CMYK that cmykColor converted.
var cmykColors sync.Map

// cmykColor returns the color of CMYK c, m, y and k, each from 0 to 1, with
// the alpha a, through the default CMYK profile of icc, as Windows draws a
// CMYK ContextColor of mb02.xps through its profile of US web print. It
// converts the color naively when the profile fails.
func cmykColor(c, m, y, k, a float32) okage.Color {
	px := [4]uint8{uint8(c*255 + 0.5), uint8(m*255 + 0.5), uint8(y*255 + 0.5), uint8(k*255 + 0.5)}
	rgb, ok := cmykColors.Load(px)
	if !ok {
		img := image.NewCMYK(image.Rect(0, 0, 1, 1))
		copy(img.Pix, px[:])
		v := [3]uint8{uint8((1 - c) * (1 - k) * 255), uint8((1 - m) * (1 - k) * 255), uint8((1 - y) * (1 - k) * 255)}
		if out, err := icc.ToSRGB(context.Background(), img, nil, icc.Perceptual); err == nil {
			r, g, b, _ := out.At(0, 0).RGBA()
			v = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		}
		rgb, _ = cmykColors.LoadOrStore(px, v)
	}
	v := rgb.([3]uint8)
	col, _ := okage.ColorFromRGBA(float32(v[0])/255, float32(v[1])/255, float32(v[2])/255, a)
	return col
}

// srgb converts a channel of scRGB, which is linear, to sRGB.
func srgb(v float32) float32 {
	v = clamp(v)
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return float32(1.055*math.Pow(float64(v), 1/2.4) - 0.055)
}

// clamp clamps v to the range from 0 to 1.
func clamp(v float32) float32 {
	return min(max(v, 0), 1)
}

// withAlpha returns c with its alpha multiplied by opacity.
func withAlpha(c okage.Color, opacity float32) okage.Color {
	out, _ := okage.ColorFromRGBA(c.Red(), c.Green(), c.Blue(), clamp(c.Alpha()*opacity))
	return out
}

// solid returns a brush of one color.
func solid(c okage.Color) *brush {
	return &brush{shader: okage.SolidColor(c)}
}

// brushValue returns the brush of an attribute value: a color, or a static
// resource.
func (r *renderer) brushValue(s string, res *resources, opacity float32) (*brush, error) {
	if node, ok, err := res.static(s); ok || err != nil {
		if err != nil {
			return nil, err
		}
		return r.brushNode(node, res, opacity)
	}
	c, err := parseColor(s)
	if err != nil {
		return nil, err
	}
	return solid(withAlpha(c, opacity)), nil
}

// brushOf returns the brush of the property name of n, from its attribute or
// its property element, and nil if n has none.
func (r *renderer) brushOf(n roxmltree.Node, name string, res *resources, opacity float32) (*brush, error) {
	if hasAttr(n, name) {
		return r.brushValue(attr(n, name), res, opacity)
	}
	if node, ok := property(n, name); ok {
		return r.brushNode(node, res, opacity)
	}
	return nil, nil
}

// brushNode returns the brush of a brush element.
func (r *renderer) brushNode(n roxmltree.Node, res *resources, opacity float32) (*brush, error) {
	if hasAttr(n, "Opacity") {
		opacity *= number(attr(n, "Opacity"), 1)
	}
	switch local(n) {
	case "SolidColorBrush":
		c, err := parseColor(attr(n, "Color"))
		if err != nil {
			return nil, err
		}
		return solid(withAlpha(c, opacity)), nil
	case "LinearGradientBrush", "RadialGradientBrush":
		return r.gradient(n, res, opacity)
	case "ImageBrush":
		return r.imageBrush(n, res, opacity)
	case "VisualBrush":
		return r.visualBrush(n, res, opacity)
	}
	return nil, fmt.Errorf("brush %s: %w", local(n), ivy.ErrUnsupported)
}

// brushTransform returns the transform of a brush, from its attribute
// Transform or its property element.
func (r *renderer) brushTransform(n roxmltree.Node, res *resources) okage.Transform {
	t, err := r.transformOf(n, "Transform", res)
	if err != nil {
		r.fail(err)
	}
	return t
}

// gradient returns the brush of a linear or a radial gradient.
func (r *renderer) gradient(n roxmltree.Node, res *resources, opacity float32) (*brush, error) {
	var stops []okage.GradientStop
	var last okage.Color
	if gs, ok := propertyElement(n, "GradientStops"); ok {
		type stop struct {
			offset float32
			color  okage.Color
		}
		var list []stop
		for _, s := range elements(gs) {
			c, err := parseColor(attr(s, "Color"))
			if err != nil {
				return nil, err
			}
			list = append(list, stop{clamp(number(attr(s, "Offset"), 0)), withAlpha(c, opacity)})
		}
		slices.SortStableFunc(list, func(a, b stop) int { return cmp.Compare(a.offset, b.offset) })
		for _, s := range list {
			stops = append(stops, okage.NewGradientStop(s.offset, s.color))
			last = s.color
		}
	}
	if len(stops) == 0 {
		return nil, fmt.Errorf("gradient without stops: %w", ivy.ErrFormat)
	}
	spread := okage.SpreadModePad
	switch attr(n, "SpreadMethod") {
	case "Reflect":
		spread = okage.SpreadModeReflect
	case "Repeat":
		spread = okage.SpreadModeRepeat
	}
	t := r.brushTransform(n, res)
	var shader okage.Shader
	var ok bool
	if local(n) == "LinearGradientBrush" {
		start, end := pointAttr(n, "StartPoint"), pointAttr(n, "EndPoint")
		shader, ok = okage.NewLinearGradient(start, end, stops, spread, t)
	} else {
		center, origin := pointAttr(n, "Center"), pointAttr(n, "GradientOrigin")
		rx, ry := number(attr(n, "RadiusX"), 0), number(attr(n, "RadiusY"), 0)
		if rx <= 0 || ry <= 0 {
			return nil, nil
		}
		// an ellipse is a circle of radius rx, scaled in y about the center
		scale := okage.TransformFromTranslate(center.X, center.Y).
			PreScale(1, ry/rx).
			PreConcat(okage.TransformFromTranslate(-center.X, -center.Y))
		origin.Y = center.Y + (origin.Y-center.Y)*rx/ry
		shader, ok = okage.NewRadialGradient(origin, 0, center, rx, stops, spread, t.PreConcat(scale))
	}
	if !ok {
		// a degenerate gradient fills with its last color
		return solid(last), nil
	}
	return &brush{shader: shader}, nil
}

// imageBrush returns the brush of an image. Its Viewbox in the image maps
// onto its Viewport in the space of the brush. The units of a Viewbox are
// 1/96 of an inch of the image, at the resolution that the image gives. If
// the image gives none, ivy takes the units as pixels at 96 dots per inch,
// unless the Viewbox starts at the origin, and then it covers the whole
// image (D5).
func (r *renderer) imageBrush(n roxmltree.Node, res *resources, opacity float32) (*brush, error) {
	ir := r.doc.image(r.ctx, resolve(r.part, attr(n, "ImageSource")))
	if ir.err != nil {
		return nil, ir.err
	}
	img := ir.img
	viewbox, ok1 := parseRect(attr(n, "Viewbox"))
	viewport, ok2 := parseRect(attr(n, "Viewport"))
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("image brush without a viewbox or a viewport: %w", ivy.ErrFormat)
	}
	size := img.Bounds().Size()
	unitX, unitY := float32(1), float32(1)
	switch {
	case ir.dpiX > 0 && ir.dpiY > 0:
		unitX, unitY = float32(96/ir.dpiX), float32(96/ir.dpiY)
	case viewbox.X() == 0 && viewbox.Y() == 0:
		unitX, unitY = viewbox.Width()/float32(size.X), viewbox.Height()/float32(size.Y)
	}
	sx, sy := viewport.Width()/viewbox.Width(), viewport.Height()/viewbox.Height()
	dst, ok := okage.RectFromXYWH(
		viewport.X()-viewbox.X()*sx, viewport.Y()-viewbox.Y()*sy,
		float32(size.X)*unitX*sx, float32(size.Y)*unitY*sy,
	)
	if !ok {
		return nil, fmt.Errorf("image brush of an empty image: %w", ivy.ErrFormat)
	}
	t := r.brushTransform(n, res)
	content := func(d display.Device, _ okage.Transform, _ okage.Rect, opacity float32) {
		d.DrawImage(img, display.RectTransform(size, dst), display.ImageOptions{Opacity: opacity, Smooth: true})
	}
	mode := attr(n, "TileMode")
	if mode == "" || mode == "None" {
		return r.once(viewport, t, opacity, content), nil
	}
	// the pixels of the image are the tile when the image fills the
	// viewport
	var base *okage.Pixmap
	if near(dst, viewport) {
		var err error
		if base, err = raster.Pixmap(img); err != nil {
			return nil, err
		}
	}
	return r.tile(viewport, t, mode, opacity, base, content)
}

// near reports whether the rectangles a and b are the same, to a part in a
// thousand of their size.
func near(a, b okage.Rect) bool {
	eps := 1e-3 * max(a.Width(), a.Height(), b.Width(), b.Height())
	return abs(a.Left()-b.Left()) <= eps && abs(a.Top()-b.Top()) <= eps &&
		abs(a.Right()-b.Right()) <= eps && abs(a.Bottom()-b.Bottom()) <= eps
}

// abs returns the absolute value of v.
func abs(v float32) float32 {
	return float32(math.Abs(float64(v)))
}

// propertyElement returns the property element <owner.name> of n itself.
func propertyElement(n roxmltree.Node, name string) (roxmltree.Node, bool) {
	want := local(n) + "." + name
	for _, c := range elements(n) {
		if local(c) == want {
			return c, true
		}
	}
	return roxmltree.Node{}, false
}

// pointAttr parses the point of the attribute name of n, "x,y".
func pointAttr(n roxmltree.Node, name string) okage.Point {
	v, err := numbers(attr(n, name))
	if err != nil || len(v) != 2 {
		return okage.Point{}
	}
	return okage.PointFromXY(v[0], v[1])
}

// number parses a number, and returns def if s is not a number.
func number(s string, def float32) float32 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 32)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return float32(v)
}
