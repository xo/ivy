// This file is not a port. It adds the property text-shadow of CSS Text
// Decoration Module Level 3, which upstream does not support: the layout
// draws the shadows of a text under the text and its decorations, as
// PowerPoint draws the shadow of a run (a:outerShdw).

package layout

import (
	"image"
	"math"
	"slices"

	"github.com/xo/okage"
	"github.com/xo/okage/filter"
	"github.com/xo/okage/tinycss2"

	"github.com/xo/ivy/internal/display"
)

// maxShadowPixels is the number of pixels of the mask of a blurred text
// shadow. A larger shadow takes fewer pixels for each unit, and draws
// softer.
const maxShadowPixels = 4 << 20

// validateTextShadow validates text-shadow: 'none', or a list of shadows
// separated by commas. A shadow is two or three lengths, the offset and the
// radius of the blur, which is not negative, and a color before or after
// them, which is currentcolor when it is not given. The property is
// inherited.
func validateTextShadow(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return Tuple{}, nil
	}
	var shadows Tuple
	tokens = slices.Clone(tokens)
	for len(tokens) > 0 {
		var lengths Tuple
		var color Value
		lastLength := false
		for len(tokens) > 0 {
			token := tokens[0]
			tokens = tokens[1:]
			if tinycss2.IsLiteral(token, ",") && len(tokens) > 0 {
				break
			}
			if length := getLength(token, true, false); length != nil && (len(lengths) == 0 || lastLength) {
				lengths = append(lengths, length)
				lastLength = true
				continue
			}
			if color == nil && parseColorToken(token) != nil {
				color = Token{token}
				lastLength = false
				continue
			}
			return nil, nil
		}
		if len(lengths) < 2 || len(lengths) > 3 {
			return nil, nil
		}
		var blur Value = ZeroPixels
		if len(lengths) == 3 {
			blur = lengths[2]
		}
		if d, ok := blur.(Dimension); !ok || d.Value < 0 {
			return nil, nil
		}
		if color == nil {
			color = String("currentcolor")
		}
		shadows = append(shadows, Tuple{lengths[0], lengths[1], blur, color})
	}
	return shadows, nil
}

// computeTextShadow computes text-shadow: the lengths in pixels, and the
// colors, which the drawing resolves for currentcolor.
func computeTextShadow(style *Style, name string, values Value) Value {
	t, ok := values.(Tuple)
	if !ok {
		return values
	}
	result := make(Tuple, 0, len(t))
	for _, item := range t {
		shadow, ok := item.(Tuple)
		if !ok || len(shadow) != 4 {
			continue
		}
		result = append(result, Tuple{
			computeLength(style, name, shadow[0], -1, false),
			computeLength(style, name, shadow[1], -1, false),
			computeLength(style, name, shadow[2], -1, false),
			parseColor(shadow[3], colorSchemes(style.Get("color_scheme"))...),
		})
	}
	return result
}

// hasTextShadow reports whether the text of style has a shadow.
func hasTextShadow(style *Style) bool {
	t, _ := style.Get("text_shadow").(Tuple)
	return len(t) > 0
}

// drawTextShadows draws the shadows of text-shadow of style for the
// outlines of the glyphs of a text, in the paths, under the commands that
// the stream recorded from the command mark on. The first shadow of the
// list is on top, and the text is over all of them. box is the box of the
// text, x, y, width and height, which -ivy-shadow-transform takes its
// point from.
func drawTextShadows(s *stream, style *Style, paths []*okage.Path, mark int, box [4]float64) {
	shadows, _ := style.Get("text_shadow").(Tuple)
	if len(shadows) == 0 || len(paths) == 0 || mark < 0 || mark > len(s.ops) {
		return
	}
	pb := okage.NewPathBuilder()
	for _, p := range paths {
		pb.PushPath(p)
	}
	p, ok := pb.Finish()
	if !ok {
		return
	}
	if t, ok := shadowTransform(style, box); ok {
		if p, ok = p.Transform(t); !ok {
			return
		}
	}
	text := slices.Clone(s.ops[mark:])
	s.ops = s.ops[:mark]
	for i := len(shadows) - 1; i >= 0; i-- {
		shadow, ok := shadows[i].(Tuple)
		if !ok || len(shadow) != 4 {
			continue
		}
		color := getColor(style, "color")
		if c, ok := shadow[3].(Color); ok && c.Color != nil {
			color = c.Color
		}
		s.fillShadow(p, lengthValue(shadow[0]), lengthValue(shadow[1]), lengthValue(shadow[2]), color)
	}
	s.ops = append(s.ops, text...)
}

// shadowTransform returns the transform of -ivy-shadow-transform of style
// for the outlines of a text in the box, x, y, width and height, and true,
// or false for 'none'. The transform skews the outlines about the point of
// the box of the property, then scales them about it: the horizontal skew
// moves a point by the tangent of its angle times its height above the
// point. PowerPoint draws the shadow of perspective of a line of text so,
// before it moves the shadow by its offset, as the title of page 1 of
// libreoffice/pptx/tdf114848.pptx shows (D99).
func shadowTransform(style *Style, box [4]float64) (okage.Transform, bool) {
	t, ok := style.Get("shadow_transform").(Tuple)
	if !ok || len(t) != 6 {
		return okage.Transform{}, false
	}
	sx, sy, kx, ky := num(t[0]), num(t[1]), num(t[2]), num(t[3])
	ox := box[0] + box[2]*map[string]float64{"left": 0, "center": 0.5, "right": 1}[str(t[4])]
	oy := box[1] + box[3]*map[string]float64{"top": 0, "center": 0.5, "bottom": 1}[str(t[5])]
	for _, v := range [...]float64{sx, sy, kx, ky, ox, oy} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return okage.Transform{}, false
		}
	}
	// (x, y) maps onto (ox + sx*(x-ox + kx*(y-oy)), oy + sy*(y-oy + ky*(x-ox)))
	a, b, c, d := sx, sy*ky, sx*kx, sy
	e := ox - a*ox - c*oy
	f := oy - b*ox - d*oy
	return okage.TransformFromRow(float32(a), float32(b), float32(c), float32(d), float32(e), float32(f)), true
}

// fillShadow fills the area of the path p, moved by dx and dy, with color.
// A blur that is not 0 blurs the area with a Gaussian blur whose standard
// deviation is half the blur, as CSS asks for a shadow. The blur draws a
// mask at the resolution of the device.
func (s *stream) fillShadow(p *okage.Path, dx, dy, blur float64, color *tinycss2.Color) {
	if p == nil || math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return
	}
	saved := s.state.fill
	s.setColor(color, false)
	shader := s.shader(s.state.fill)
	s.state.fill = saved
	if shader == nil {
		return
	}
	scale := math.Sqrt(math.Abs(s.absolute().Determinant()))
	if mask, t, ok := shadowMask(p, dx, dy, blur, scale); ok {
		s.record(func(d display.Device) {
			if sh := shader(); sh != nil {
				d.FillMask(mask, t, display.ImageOptions{Opacity: 1, Smooth: true}, sh)
			}
		})
		return
	}
	t := okage.TransformFromTranslate(float32(dx), float32(dy))
	s.record(func(d display.Device) {
		if sh := shader(); sh != nil {
			d.Save()
			d.Concat(t)
			d.FillPath(p, okage.FillRuleWinding, sh)
			d.Restore()
		}
	})
}

// shadowMask returns the area of p, moved by dx and dy and blurred with
// the standard deviation of half of blur, as a mask of scale pixels for a
// unit, and the transform from the pixels of the mask onto the user space.
// A large mask takes fewer pixels for each unit. It returns false for no
// blur, or for a mask that it cannot make.
func shadowMask(p *okage.Path, dx, dy, blur, scale float64) (*image.Alpha, okage.Transform, bool) {
	if !(blur > 0) || !(scale > 0) || math.IsInf(blur, 0) || math.IsInf(scale, 0) {
		return nil, okage.Transform{}, false
	}
	// the blur spreads the shadow by about three standard deviations on
	// each side
	b := p.Bounds()
	margin := 1.5 * blur
	minX, minY := float64(b.Left())+dx-margin, float64(b.Top())+dy-margin
	maxX, maxY := float64(b.Right())+dx+margin, float64(b.Bottom())+dy+margin
	res := scale
	if px := (maxX - minX) * (maxY - minY) * res * res; px > maxShadowPixels {
		res *= math.Sqrt(maxShadowPixels / px)
	}
	w, h := math.Ceil((maxX-minX)*res), math.Ceil((maxY-minY)*res)
	if !(w >= 1 && h >= 1) || w*h > 2*maxShadowPixels {
		return nil, okage.Transform{}, false
	}
	m, ok := okage.NewMask(uint32(w), uint32(h))
	if !ok {
		return nil, okage.Transform{}, false
	}
	toMask := okage.TransformFromRow(float32(res), 0, 0, float32(res), float32((dx-minX)*res), float32((dy-minY)*res))
	m.FillPath(p, okage.FillRuleWinding, true, toMask)
	if px := blur / 2 * res; px > 0.25 {
		filter.BlurMask(m, px, px)
	}
	alpha := &image.Alpha{Pix: m.DataMut(), Stride: int(w), Rect: image.Rect(0, 0, int(w), int(h))}
	toUser := okage.TransformFromRow(float32(1/res), 0, 0, float32(1/res), float32(minX), float32(minY))
	return alpha, toUser, true
}
