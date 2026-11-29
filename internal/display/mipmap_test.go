package display

import (
	"image"
	"image/color"
	"testing"

	"github.com/xo/okage"
)

// TestDrawImageThinLine checks that a smooth image drawn at a tenth of its
// size keeps a line of 2 pixels as a pale line, as the line of 2 of 160
// pixels of the art border basicWideMidline of Word, which the bilinear
// filter alone skips. A sharp image takes the nearest pixel.
func TestDrawImageThinLine(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := range 200 {
		for x := 101; x < 103; x++ {
			img.Set(x, y, color.Black)
		}
	}
	draw := func(smooth bool) *okage.Pixmap {
		pm, ok := okage.NewPixmap(20, 20)
		if !ok {
			t.Fatal("no pixmap")
		}
		pm.Fill(okage.ColorWhite)
		d := NewOkage(pm, okage.IdentityTransform())
		d.DrawImage(img, okage.TransformFromRow(0.1, 0, 0, 0.1, 0, 0), ImageOptions{Opacity: 1, Smooth: smooth})
		return pm
	}
	pm := draw(true)
	darkest := 255
	for x := range 20 {
		c, _ := pm.Pixel(uint32(x), 10)
		darkest = min(darkest, int(c.Red()))
	}
	if darkest > 240 || darkest < 120 {
		t.Errorf("the smooth line has the darkest red %d, want a pale gray", darkest)
	}
	if l := mipLevel(okage.TransformFromRow(0.1, 0, 0, 0.1, 0, 0), image.Pt(200, 200)); l != 3 {
		t.Errorf("mipLevel = %d, want 3", l)
	}
	if l := mipLevel(okage.TransformFromRow(0.6, 0, 0, 0.6, 0, 0), image.Pt(200, 200)); l != 0 {
		t.Errorf("mipLevel = %d, want 0", l)
	}
}

// TestHalve checks that halve gives the mean of each 2 by 2 pixels, and of
// fewer at the edges of an image of an odd size.
func TestHalve(t *testing.T) {
	src, ok := okage.NewPixmap(3, 1)
	if !ok {
		t.Fatal("no pixmap")
	}
	copy(src.DataMut(), []byte{0, 0, 0, 255, 200, 100, 50, 255, 10, 20, 30, 40})
	got := halve(src)
	if got.Width() != 2 || got.Height() != 1 {
		t.Fatalf("halve gives %d by %d pixels, want 2 by 1", got.Width(), got.Height())
	}
	want := []byte{100, 50, 25, 255, 10, 20, 30, 40}
	for i, v := range got.Data() {
		if v != want[i] {
			t.Fatalf("halve gives %v, want %v", got.Data(), want)
		}
	}
}
