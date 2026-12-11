package display

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/xo/okage"
)

// groupMasks returns the soft masks of TestGroupDrawn: none, a mask of
// luminosity with a key, a mask of alpha, and a mask of luminosity over a
// gray backdrop with a transfer function.
func groupMasks() []*Mask {
	var invert [256]uint8
	for i := range invert {
		invert[i] = uint8(255 - i)
	}
	return []*Mask{
		nil,
		{
			Type: okage.MaskTypeLuminance,
			Content: func(d Device) {
				d.FillPath(rect(0, 0, 24, 32), okage.FillRuleWinding, solid(255, 255, 255, 255))
				d.FillPath(rect(24, 0, 24, 32), okage.FillRuleWinding, solid(100, 100, 100, 255))
			},
			Key: "luminosity",
		},
		{
			Type: okage.MaskTypeAlpha,
			Content: func(d Device) {
				d.FillPath(rect(8, 6, 30, 20), okage.FillRuleWinding, solid(0, 0, 0, 150))
			},
		},
		{
			Type:     okage.MaskTypeLuminance,
			Backdrop: okage.ColorFromRGBA8(128, 128, 128, 255),
			Transfer: &invert,
			Content: func(d Device) {
				d.FillPath(rect(0, 0, 20, 32), okage.FillRuleWinding, solid(0, 0, 0, 255))
			},
		},
	}
}

// groupImage returns an image of 4 by 4 pixels with each alpha.
func groupImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			a := uint8(60 * (x + y) / 2)
			img.SetRGBA(x, y, color.RGBA{a, 0, a / 2, a})
		}
	}
	return img
}

// groupScene draws a scene with the group g onto d. The scene has a
// backdrop that is partly transparent, the group inside a clip when clip is
// true, and in the group objects that cover small parts of the clip, nested
// groups, a clip, an image and an object outside the clip. A second group
// then uses the layers of the first one again.
func groupScene(d Device, g Group, inner okage.BlendMode, clip bool) {
	d.FillPath(rect(0, 0, 30, 32), okage.FillRuleWinding, solid(255, 220, 0, 255))
	d.FillPath(rect(0, 10, 48, 8), okage.FillRuleWinding, solid(0, 60, 255, 100))
	d.Save()
	if clip {
		d.ClipPath(rect(2.5, 2, 41, 27.5), okage.FillRuleWinding)
	}
	d.BeginGroup(g)
	d.FillPath(rect(6, 4, 8, 6), okage.FillRuleWinding, solid(255, 0, 0, 200))
	d.BeginGroup(Group{Opacity: 1, Blend: inner})
	d.FillPath(rect(10, 8, 10, 10), okage.FillRuleWinding, solid(0, 255, 255, 180))
	d.EndGroup()
	d.BeginGroup(Group{Opacity: 0.7, Blend: okage.BlendModeLuminosity, Isolated: !g.Isolated, Knockout: !g.Knockout})
	pb := okage.NewPathBuilder()
	pb.MoveTo(22, 20)
	pb.LineTo(34, 26)
	pb.LineTo(40, 18)
	if p, ok := pb.Finish(); ok {
		stroke := okage.DefaultStroke()
		stroke.Width = 2.5
		d.StrokePath(p, stroke, solid(0, 160, 40, 220))
	}
	d.DrawImage(groupImage(), okage.TransformFromRow(2, 0, 0, 2, 31, 3), ImageOptions{Opacity: 0.9, Smooth: true})
	d.BeginGroup(Group{Opacity: 1, Blend: okage.BlendModeDifference})
	d.FillPath(rect(33, 6, 4, 4), okage.FillRuleWinding, solid(255, 255, 255, 255))
	d.EndGroup()
	d.EndGroup()
	d.Save()
	d.ClipPath(rect(1, 25, 4, 4), okage.FillRuleWinding)
	d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, solid(120, 0, 200, 160))
	d.Restore()
	d.FillPath(rect(60, 40, 4, 4), okage.FillRuleWinding, solid(0, 0, 0, 255))
	// a group that draws nothing
	d.BeginGroup(Group{Opacity: 1, Blend: inner, Isolated: true})
	d.EndGroup()
	d.EndGroup()
	d.Restore()
	d.BeginGroup(g)
	d.FillPath(rect(26, 12, 7, 7), okage.FillRuleWinding, solid(200, 100, 0, 230))
	d.EndGroup()
}

func TestGroupDrawn(t *testing.T) {
	// a group composites only on the pixels that its objects drew, and the
	// pixels must stay the same as when it composites on the bounds of its
	// clip
	var failed int
	masks := groupMasks()
	for blend := okage.BlendModeClear; blend <= okage.BlendModeLuminosity; blend++ {
		for _, opacity := range []float32{1, 0.5} {
			for mi, mask := range masks {
				for _, flags := range []struct{ isolated, knockout bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
					g := Group{Opacity: opacity, Blend: blend, Isolated: flags.isolated, Knockout: flags.knockout, Mask: mask}
					inner := okage.BlendModeMultiply + okage.BlendMode(mi)
					clip := mi%2 == 0
					name := fmt.Sprintf("%v opacity %v mask %d isolated %t knockout %t", blend, opacity, mi, flags.isolated, flags.knockout)
					want, d := newDevice(t, 48, 32, okage.IdentityTransform())
					d.whole = true
					groupScene(d, g, inner, clip)
					got, d := newDevice(t, 48, 32, okage.IdentityTransform())
					groupScene(d, g, inner, clip)
					if !bytes.Equal(got.Data(), want.Data()) {
						t.Errorf("%s: expected the same pixels as the composite on the bounds of the clip", name)
						failed++
					}
					for i, layer := range d.free {
						if slices.ContainsFunc(layer.Data(), func(b byte) bool { return b != 0 }) {
							t.Errorf("%s: expected the free layer %d transparent", name, i)
							failed++
						}
					}
					if failed > 10 {
						t.Fatal("too many failures")
					}
				}
			}
		}
	}
}

// maskScene draws onto d groups with soft masks, the blend mode and the
// opacity, each on a small part of a clip. The masks hold gradients, an
// image and a group with a mask of its own. Three groups then use a mask
// with a key on other pixels. maskScene returns the number of times that
// the content of the mask with the key drew.
func maskScene(t *testing.T, d Device, blend okage.BlendMode, opacity float32) int {
	t.Helper()
	stops := []okage.GradientStop{
		okage.NewGradientStop(0, okage.ColorFromRGBA8(255, 255, 255, 255)),
		okage.NewGradientStop(0.6, okage.ColorFromRGBA8(90, 30, 200, 160)),
		okage.NewGradientStop(1, okage.ColorFromRGBA8(0, 0, 0, 40)),
	}
	linear, ok := okage.NewLinearGradient(okage.PointFromXY(3.3, 1.7), okage.PointFromXY(43.1, 29.9), stops, okage.SpreadModeReflect, okage.IdentityTransform())
	if !ok {
		t.Fatal("expected a gradient")
	}
	radial, ok := okage.NewRadialGradient(okage.PointFromXY(19.2, 11.4), 2.1, okage.PointFromXY(21.7, 13.1), 17.3, stops, okage.SpreadModePad, okage.IdentityTransform())
	if !ok {
		t.Fatal("expected a gradient")
	}
	inner := &Mask{
		Type: okage.MaskTypeLuminance,
		Content: func(d Device) {
			d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, radial)
		},
	}
	masks := []*Mask{
		{
			Type: okage.MaskTypeLuminance,
			Content: func(d Device) {
				d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, linear)
			},
		},
		{
			Type: okage.MaskTypeAlpha,
			Content: func(d Device) {
				d.FillPath(rect(1.5, 0.5, 44, 30), okage.FillRuleEvenOdd, radial)
				d.DrawImage(groupImage(), okage.TransformFromRow(9.3, 0.4, -0.7, 7.1, 2.2, 1.9), ImageOptions{Opacity: 0.8, Smooth: true})
			},
		},
		{
			Type:     okage.MaskTypeLuminance,
			Backdrop: okage.ColorFromRGBA8(60, 60, 60, 255),
			Content: func(d Device) {
				d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, linear)
				d.BeginGroup(Group{Opacity: 0.8, Blend: okage.BlendModeMultiply, Mask: inner})
				d.FillPath(rect(4.4, 3.6, 36.2, 22.5), okage.FillRuleWinding, solid(250, 240, 10, 255))
				d.EndGroup()
			},
		},
	}
	var keyed int
	shared := &Mask{
		Type: okage.MaskTypeLuminance,
		Content: func(d Device) {
			keyed++
			d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, radial)
		},
		Key: "shared",
	}
	d.FillPath(rect(0, 0, 48, 32), okage.FillRuleWinding, solid(255, 220, 0, 255))
	d.FillPath(rect(0, 9.5, 48, 8), okage.FillRuleWinding, solid(0, 60, 255, 100))
	d.Save()
	d.ClipPath(rect(1.3, 0.7, 44.2, 29.1), okage.FillRuleWinding)
	for i, m := range masks {
		x := 11 * float32(i)
		d.BeginGroup(Group{Opacity: opacity, Blend: blend, Mask: m})
		d.FillPath(rect(3.7+x, 4.2, 7.9, 6.6), okage.FillRuleWinding, solid(255, 0, 0, 200))
		d.FillPath(rect(5.1+x, 15.3, 4.4, 9.2), okage.FillRuleWinding, linear)
		d.EndGroup()
	}
	// the first group draws the shared mask on its pixels, the second on
	// the bounds of the clip, and the third takes it from the cache
	for _, x := range []float32{2.6, 30.4, 17.2} {
		d.BeginGroup(Group{Opacity: opacity, Blend: blend, Mask: shared})
		d.FillPath(rect(x, 20.1, 9.3, 6.2), okage.FillRuleWinding, solid(0, 160, 40, 220))
		d.EndGroup()
	}
	d.Restore()
	return keyed
}

func TestGroupMaskArea(t *testing.T) {
	// a group draws its soft mask only on the pixels that it composites,
	// and the pixels must stay the same as when it draws the mask on the
	// bounds of its clip, under a transform that does not move the pixels
	// by whole numbers
	tr := okage.TransformFromRow(1.37, 0.05, -0.08, 1.21, 0.29, 0.61)
	for _, blend := range []okage.BlendMode{okage.BlendModeSourceOver, okage.BlendModeMultiply, okage.BlendModeDestinationIn} {
		for _, opacity := range []float32{1, 0.6} {
			name := fmt.Sprintf("%v opacity %v", blend, opacity)
			want, d := newDevice(t, 64, 44, tr)
			d.whole = true
			if n := maskScene(t, d, blend, opacity); n != 1 {
				t.Errorf("%s: expected the shared mask drawn once on the bounds of the clip, got %d", name, n)
			}
			got, d := newDevice(t, 64, 44, tr)
			n := maskScene(t, d, blend, opacity)
			if !bytes.Equal(got.Data(), want.Data()) {
				t.Errorf("%s: expected the same pixels as the mask on the bounds of the clip", name)
			}
			// a blend mode that clears the parent composites on the
			// bounds of the clip, and draws the mask there once
			draws := 2
			if !keepsParent(blend) {
				draws = 1
			}
			if n != draws {
				t.Errorf("%s: expected the shared mask drawn %d times, got %d", name, draws, n)
			}
		}
	}
}

// clipRects returns the paths of the clips of TestClipRect: rectangles with
// sides on the grid of the pixels and off it, in both directions, partly
// outside the target, inside each other, a rectangle with a fifth point and
// a close, a circle and a triangle. The triangle is the last.
func clipRects() []*okage.Path {
	var b okage.PathBuilder
	b.MoveTo(30, 4)
	b.LineTo(30, 20)
	b.LineTo(6, 20)
	b.LineTo(6, 4)
	b.LineTo(30, 4)
	b.Close()
	closed, _ := b.Finish()
	var tri okage.PathBuilder
	tri.MoveTo(3, 3)
	tri.LineTo(30, 3)
	tri.LineTo(3, 25)
	tri.Close()
	triangle, _ := tri.Finish()
	circle, _ := okage.PathFromCircle(14.3, 11.6, 5.2)
	return []*okage.Path{
		rect(0, 0, 37, 29),
		rect(4, 3, 20, 15),
		rect(-5, -7, 20, 15),
		rect(10, 12, 40, 40),
		rect(2.5, 3, 20, 15),
		rect(5, 6, 10, 0),
		rect(50, 50, 4, 4),
		rect(3.4, 2.6, 25.2, 18.9),
		rect(1.2, 0.6, 33.5, 27.7),
		rect(-3.3, -2.7, 50, 40),
		rect(6.9, 5.1, 0.3, 12),
		rect(10.01, 9.99, 7.98, 8.02),
		closed,
		circle,
		triangle,
	}
}

// TestClipRect checks that each chain of clips gives the mask that the
// clips give as paths, where ClipPath makes a mask of NewRectMask or no mask
// for a rectangle, and that a fill through the clip draws the same pixels.
func TestClipRect(t *testing.T) {
	const w, h = 37, 29
	transforms := []okage.Transform{
		okage.IdentityTransform(),
		okage.TransformFromTranslate(3, -2),
		okage.TransformFromScale(2, 0.5),
		okage.TransformFromRow(-1, 0, 0, 1, w, 0),
		okage.TransformFromScale(0.5, 0.5),
	}
	paths := clipRects()
	var rects int
	for ti, tr := range transforms {
		for _, aliased := range []bool{false, true} {
			for i := range paths {
				for j := range paths {
					for k := range paths {
						chain := []*okage.Path{paths[i], paths[j], paths[k]}
						name := fmt.Sprintf("t%d aliased %t clips %d %d %d", ti, aliased, i, j, k)
						if checkClipRect(t, name, w, h, tr, aliased, chain) {
							rects++
						}
					}
				}
			}
		}
	}
	if rects == 0 {
		t.Error("expected a chain of clips with a mask of NewRectMask")
	}
}

// TestClipRectRandom checks the chains of TestClipRect with rectangles at
// random places, some on a grid of a sixteenth of a pixel.
func TestClipRectRandom(t *testing.T) {
	const w, h = 37, 29
	rng := rand.New(rand.NewPCG(1, 2))
	coord := func(limit float32) float32 {
		v := rng.Float32()*(limit+12) - 6
		if rng.IntN(2) == 0 {
			v = float32(math.Round(float64(v)*16)) / 16
		}
		return v
	}
	paths := clipRects()
	shapes := paths[len(paths)-2:]
	for i := range 3000 {
		chain := make([]*okage.Path, 1+rng.IntN(3))
		for j := range chain {
			x0, x1 := coord(w), coord(w)
			y0, y1 := coord(h), coord(h)
			chain[j] = rect(min(x0, x1), min(y0, y1), max(x0, x1)-min(x0, x1), max(y0, y1)-min(y0, y1))
			if rng.IntN(8) == 0 {
				chain[j] = shapes[rng.IntN(len(shapes))]
			}
		}
		aliased := rng.IntN(4) == 0
		checkClipRect(t, fmt.Sprintf("random %d", i), w, h, okage.IdentityTransform(), aliased, chain)
	}
}

// TestClipLazy checks that a clip makes its mask only when an object draws
// through it, and that a rectangle that covers the whole clip of the state
// leaves the clip as it is.
func TestClipLazy(t *testing.T) {
	_, d := newDevice(t, 40, 30, okage.IdentityTransform())
	tri := clipRects()[len(clipRects())-1]
	d.ClipPath(tri, okage.FillRuleWinding)
	c := d.state.clip
	if c == nil || c.m != nil {
		t.Fatal("expected a clip without a mask")
	}
	d.FillPath(rect(35, 26, 2, 2), okage.FillRuleWinding, solid(0, 0, 0, 255))
	if c.m != nil {
		t.Error("expected no mask after a fill outside the clip")
	}
	d.ClipPath(rect(0.5, 0.5, 35, 28), okage.FillRuleWinding)
	if d.state.clip != c {
		t.Error("expected the clip of the state after a rectangle that covers it")
	}
	d.FillPath(rect(5, 5, 2, 2), okage.FillRuleWinding, solid(0, 0, 0, 255))
	if c.m == nil {
		t.Error("expected a mask after a fill inside the clip")
	}
}

// checkClipRect clips a device with the chain of paths, and compares its
// mask and a fill through it with the mask and the fill of the paths. It
// reports whether the device ends with a mask of NewRectMask.
func checkClipRect(t *testing.T, name string, w, h uint32, tr okage.Transform, aliased bool, chain []*okage.Path) bool {
	t.Helper()
	dst, d := newDevice(t, w, h, tr)
	d.SetAntiAlias(!aliased)
	var want *okage.Mask
	for _, p := range chain {
		d.ClipPath(p, okage.FillRuleWinding)
		if want == nil {
			want, _ = okage.NewMask(w, h)
			want.FillPath(p, okage.FillRuleWinding, !aliased, tr)
		} else {
			want.IntersectPath(p, okage.FillRuleWinding, !aliased, tr)
		}
	}
	shader := solid(200, 30, 90, 255)
	d.FillPath(rect(-100, -100, 300, 300), okage.FillRuleWinding, shader)
	ref, _ := okage.NewPixmap(w, h)
	pt := okage.DefaultPaint()
	pt.Shader = shader
	pt.AntiAlias = !aliased
	ref.FillPath(rect(-100, -100, 300, 300), &pt, okage.FillRuleWinding, tr, want)
	if !bytes.Equal(dst.Data(), ref.Data()) {
		t.Errorf("%s: expected the pixels of the fill through the paths", name)
	}
	wd := want.Data()
	got := make([]byte, len(wd))
	if !d.state.bounds.Empty() {
		got = d.state.clip.mask().Data()
	}
	if !bytes.Equal(got, wd) {
		t.Errorf("%s: expected the mask of the paths", name)
	}
	for i, v := range wd {
		if p := image.Pt(i%int(w), i/int(w)); v != 0 && !p.In(d.state.bounds) {
			t.Fatalf("%s: expected the bounds %v to hold the pixel %v", name, d.state.bounds, p)
		}
	}
	return d.state.clip != nil && d.state.clip.rect
}
