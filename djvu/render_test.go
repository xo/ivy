package djvu

import (
	"image"
	"image/color"
	"testing"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/djvu/internal/doc"
)

func TestBlock(t *testing.T) {
	// a foreground reduced by 12 has the center of its pixel 0 at 6, and
	// each of its pixels colors the 12 pixels of the page that it covers
	tests := []struct {
		pos  float64
		want int32
	}{
		{-3, 0},
		{0.5, 0},
		{11.5, 0},
		{12.5, 1},
		{23.5, 1},
		{24.5, 2},
		{1000, 9},
	}
	for _, test := range tests {
		if got := block(test.pos, 6, 12, 10); got != test.want {
			t.Errorf("at %g: expected %d, got: %d", test.pos, test.want, got)
		}
	}
}

func TestDdjvuSize(t *testing.T) {
	// ddjvu takes the floor of each side, then the floor of one side from
	// the ratio of the other
	tests := []struct {
		w, h, dpi int
		res       float32
		want      image.Point
	}{
		{1148, 1373, 300, 96, image.Pt(367, 438)},
		{1275, 1650, 300, 96, image.Pt(408, 528)},
		{1200, 1600, 300, 150, image.Pt(600, 800)},
		{1148, 1373, 300, 400, image.Point{}},
	}
	for _, test := range tests {
		in := doc.Info{Width: test.w, Height: test.h, DPI: test.dpi}
		if got := ddjvuSize(okage.TransformFromScale(test.res/72, test.res/72), in); got != test.want {
			t.Errorf("%dx%d at %g dpi: expected %v, got: %v", test.w, test.h, test.res, test.want, got)
		}
	}
}

func TestDdjvuShaped(t *testing.T) {
	// ivy.RenderImage maps a page of 1148 by 1373 pixels at 300 dpi onto
	// the 367 by 438 pixels of PixelSize, which is a ddjvu size. At 96 dpi
	// with one scale, the page covers 367.36 by 439.36 pixels, which is not
	in := doc.Info{Width: 1148, Height: 1373, DPI: 300}
	w, h := float32(1148)*72/300, float32(1373)*72/300
	if !ddjvuShaped(okage.TransformFromScale(367/w, 438/h), in, image.Pt(367, 438)) {
		t.Error("expected the stretched page to have the ddjvu shape")
	}
	if ddjvuShaped(okage.TransformFromScale(96.0/72, 96.0/72), in, image.Pt(368, 440)) {
		t.Error("expected the page at one scale not to have the ddjvu shape")
	}
	if ddjvuShaped(okage.TransformFromScale(1148/w, 1373/h), in, image.Pt(1148, 1373)) {
		t.Error("expected the page at its own size not to have the ddjvu shape")
	}
}

func TestPixelSize(t *testing.T) {
	d := open(t, "bundled.djvu", ivy.Config{})
	defer d.Close()
	page, err := d.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	p := page.(*Page)
	in := p.p.Info
	want := ddjvuSize(okage.TransformFromScale(96.0/72, 96.0/72), in)
	if in.Rotate == 90 || in.Rotate == 270 {
		want.X, want.Y = want.Y, want.X
	}
	if want == (image.Point{}) {
		t.Fatalf("expected page 1 of %dx%d at %d dpi to reduce at 96 dpi", in.Width, in.Height, in.DPI)
	}
	if got := p.PixelSize(96); got != want {
		t.Errorf("expected %v, got: %v", want, got)
	}
	img, err := ivy.RenderImage(t.Context(), page, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != want {
		t.Errorf("expected an image of %v, got: %v", want, got)
	}
	// above the resolution of the page, the page keeps its own size
	if got := p.PixelSize(float32(2 * in.DPI)); got != (image.Point{}) {
		t.Errorf("expected a zero size at %d dpi, got: %v", 2*in.DPI, got)
	}
}

func TestBilinear(t *testing.T) {
	// a ramp of 4 pixels scaled to 2 takes the mean of each pair
	src := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x, v := range []uint8{0, 100, 200, 250} {
		src.Pix[4*x], src.Pix[4*x+1], src.Pix[4*x+2], src.Pix[4*x+3] = v, v, v, 0xff
	}
	out := bilinear(src, image.Pt(2, 1))
	if got := []uint8{out.Pix[0], out.Pix[4]}; got[0] != 50 || got[1] != 225 {
		t.Errorf("expected [50 225], got: %v", got)
	}
}
