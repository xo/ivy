package psd

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/xo/ivy"
)

func read(t testing.TB, name string) []byte {
	t.Helper()
	buf, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return buf
}

func TestOpen(t *testing.T) {
	tests := []struct {
		name string
		size image.Point
	}{
		{"rgba8.psd", image.Pt(64, 48)},
		{"cmyk8.psd", image.Pt(64, 48)},
		{"deep16.psd", image.Pt(96, 64)},
		{"rgb8bit.psd", image.Pt(64, 64)},
		{"psd_nocompat.psd", image.Pt(64, 64)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			d, err := Open(t.Context(), bytes.NewReader(read(t, test.name)))
			if err != nil {
				t.Fatal(err)
			}
			page, err := d.Page(t.Context(), 0)
			if err != nil {
				t.Fatal(err)
			}
			img, err := ivy.RenderImage(t.Context(), page, 72, nil)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Size() != test.size {
				t.Errorf("expected %v, got: %v", test.size, img.Bounds().Size())
			}
			if blank(img) {
				t.Error("expected an image, got a blank page")
			}
		})
	}
}

// blank reports whether every pixel of img has one color.
func blank(img image.Image) bool {
	b := img.Bounds()
	first := color.RGBAModel.Convert(img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.RGBAModel.Convert(img.At(x, y)) != first {
				return false
			}
		}
	}
	return true
}

// TestDeep16OnManyCores holds the fix of the copy. Upstream splits the lines
// of an image of 16 bits at the wrong offsets when it decodes on more than
// one goroutine, and fails on deep16.psd.
func TestDeep16OnManyCores(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	img, err := Decode(bytes.NewReader(read(t, "deep16.psd")))
	if err != nil {
		t.Fatal(err)
	}
	// the gradient runs from yellow at the top to navy at the bottom
	top := color.NRGBAModel.Convert(img.At(48, 0)).(color.NRGBA)
	bottom := color.NRGBAModel.Convert(img.At(48, 63)).(color.NRGBA)
	if top.R < 240 || top.G < 240 || top.B > 15 {
		t.Errorf("expected yellow at the top, got: %v", top)
	}
	if bottom.R > 15 || bottom.G > 15 || bottom.B < 112 || bottom.B > 144 {
		t.Errorf("expected navy at the bottom, got: %v", bottom)
	}
}

func TestComposite(t *testing.T) {
	// psd_nocompat.psd holds no merged image, so its page is a composite of
	// its layers. psd_compat.psd of upstream is the same image, saved with a
	// merged image. The two agree within the tolerance of a review (D5),
	// because the composite leaves out the blend modes and the masks
	d, err := Open(t.Context(), bytes.NewReader(read(t, "psd_nocompat.psd")))
	if err != nil {
		t.Fatal(err)
	}
	if hasMergedImage(d.cfg) {
		t.Fatal("expected a file without a merged image")
	}
	got, err := Decode(bytes.NewReader(read(t, "psd_nocompat.psd")))
	if err != nil {
		t.Fatal(err)
	}
	want, err := Decode(bytes.NewReader(read(t, "psd_compat.psd")))
	if err != nil {
		t.Fatal(err)
	}
	if diff := meanDiff(got, want); diff > 16 {
		t.Errorf("expected the composite near the merged image, got a mean difference of %.1f", diff)
	}
}

// meanDiff returns the mean absolute difference of the channels of a and b,
// over a white background, from 0 to 255.
func meanDiff(a, b image.Image) float64 {
	var sum, n float64
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			ca, cb := overWhite(a.At(x, y)), overWhite(b.At(x, y))
			for i := range ca {
				sum += abs(ca[i] - cb[i])
				n++
			}
		}
	}
	return sum / n
}

// overWhite returns the color c over white, in 8 bits for each channel.
func overWhite(c color.Color) [3]float64 {
	r, g, b, a := c.RGBA()
	white := float64(0xffff - a)
	return [3]float64{(float64(r) + white) / 257, (float64(g) + white) / 257, (float64(b) + white) / 257}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreview(t *testing.T) {
	d, err := Open(t.Context(), bytes.NewReader(read(t, "rgb8bit.psd")))
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.BestPreview(t.Context(), d, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size.X == 0 || size.X > 160 {
		t.Errorf("expected a small thumbnail, got: %v", size)
	}
	d, err = Open(t.Context(), bytes.NewReader(read(t, "rgba8.psd")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ivy.BestPreview(t.Context(), d, image.Point{}); !errors.Is(err, ivy.ErrNoPreview) {
		t.Errorf("expected ErrNoPreview, got: %v", err)
	}
}

func TestImageDecode(t *testing.T) {
	img, name, err := image.Decode(bytes.NewReader(read(t, "rgba8.psd")))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := img.(*image.NRGBA); !ok || name != "psd" {
		t.Errorf("expected an *image.NRGBA of psd, got: %T %s", img, name)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(read(t, "deep16.psd")))
	if err != nil || cfg.Width != 96 || cfg.Height != 64 {
		t.Errorf("expected 96x64, got: %+v %v", cfg, err)
	}
}

func TestErrors(t *testing.T) {
	if _, err := Open(t.Context(), bytes.NewReader([]byte("8BPS"))); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
	cfg := ivy.Config{Limits: ivy.Limits{MaxPixels: 100}}
	if _, err := Open(t.Context(), bytes.NewReader(read(t, "rgba8.psd")), WithConfig(cfg)); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit, got: %v", err)
	}
	cfg = ivy.Config{Limits: ivy.Limits{MaxMemory: 1000}}
	if _, err := Open(t.Context(), bytes.NewReader(read(t, "rgba8.psd")), WithConfig(cfg)); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit, got: %v", err)
	}
	broken := read(t, "rgba8.psd")
	broken = broken[:len(broken)-1000]
	d, err := Open(t.Context(), bytes.NewReader(broken))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := d.Page(t.Context(), 0)
	if _, err := ivy.RenderImage(t.Context(), page, 72, nil); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
}

// layeredFile returns a PSD file of 2 by 1 pixels of 8 bits, in the color
// mode mode, with the color mode data data, the planes of its merged image,
// and one empty layer that holds the additional layer information key with
// the bytes info.
func layeredFile(mode uint16, data []byte, key string, info []byte, planes [][]byte) []byte {
	be := binary.BigEndian
	b := append([]byte("8BPS"), 0, 1, 0, 0, 0, 0, 0, 0)
	b = be.AppendUint16(b, uint16(len(planes)))
	b = be.AppendUint32(b, 1)
	b = be.AppendUint32(b, 2)
	b = be.AppendUint16(b, 8)
	b = be.AppendUint16(b, mode)
	b = be.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	// no image resources
	b = be.AppendUint32(b, 0)
	// the extra data of the layer: no mask, no blending ranges, an empty
	// name padded to 4 bytes, and the additional layer information
	extra := make([]byte, 12)
	extra = append(extra, "8BIM"+key...)
	extra = be.AppendUint32(extra, uint32(len(info)))
	extra = append(extra, info...)
	// one layer of no channels
	layer := be.AppendUint16(nil, 1)
	layer = append(layer, make([]byte, 18)...)
	layer = append(layer, "8BIMnorm\xff\x00\x00\x00"...)
	layer = be.AppendUint32(layer, uint32(len(extra)))
	layer = append(layer, extra...)
	b = be.AppendUint32(b, uint32(4+len(layer)))
	b = be.AppendUint32(b, uint32(len(layer)))
	b = append(b, layer...)
	// the merged image, not compressed
	b = append(b, 0, 0)
	for _, p := range planes {
		b = append(b, p...)
	}
	return b
}

// palette returns the color mode data of an indexed image, whose color 1 is
// red.
func palette() []byte {
	p := make([]byte, 768)
	p[1] = 0xff
	return p
}

// divider is a section divider setting of a layer that is not a group, in
// the normal blend mode.
var divider = []byte("\x00\x00\x00\x008BIMnorm")

// TestBrokenFiles checks that a file that upstream reads past its slices
// returns an error, and does not crash ivy (D5).
func TestBrokenFiles(t *testing.T) {
	red := [][]byte{{1, 0}}
	d, err := Open(t.Context(), bytes.NewReader(layeredFile(2, palette(), "luni", nil, red)))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := d.Page(t.Context(), 0)
	img, err := ivy.RenderImage(t.Context(), page, 72, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(0, 0).RGBA(); r>>8 != 0xff || g != 0 || b != 0 {
		t.Errorf("expected red, got: %v", img.At(0, 0))
	}
	// an indexed image whose palette holds 1 color
	if _, err := Open(t.Context(), bytes.NewReader(layeredFile(2, []byte{1, 2, 3}, "luni", nil, red))); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("short palette: expected ErrFormat, got: %v", err)
	}
	rgb := [][]byte{{1, 2}, {3, 4}, {5, 6}}
	// color mode data of 2^32-1 bytes, a negative int of 32 bits
	huge := layeredFile(3, nil, "luni", nil, rgb)
	binary.BigEndian.PutUint32(huge[26:], 0xffffffff)
	if _, err := Open(t.Context(), bytes.NewReader(huge)); !errors.Is(err, ivy.ErrFormat) || !strings.Contains(err.Error(), "limit") {
		t.Errorf("huge color mode data: expected ErrFormat, got: %v", err)
	}
	for _, key := range []string{"lsct", "lsdk"} {
		for n := range 4 {
			d, err := Open(t.Context(), bytes.NewReader(layeredFile(3, nil, key, divider[:n], rgb)))
			if err != nil {
				t.Fatal(err)
			}
			page, _ := d.Page(t.Context(), 0)
			if _, err := ivy.RenderImage(t.Context(), page, 72, nil); !errors.Is(err, ivy.ErrFormat) {
				t.Errorf("%s of %d bytes: expected ErrFormat, got: %v", key, n, err)
			}
		}
		d, err := Open(t.Context(), bytes.NewReader(layeredFile(3, nil, key, divider, rgb)))
		if err != nil {
			t.Fatal(err)
		}
		page, _ := d.Page(t.Context(), 0)
		if _, err := ivy.RenderImage(t.Context(), page, 72, nil); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
}

func FuzzOpen(f *testing.F) {
	for _, name := range []string{"rgba8.psd", "deep16.psd", "rgb8bit.psd"} {
		f.Add(read(f, name))
	}
	// a file with a spot channel, an alpha channel and an alternate color
	alt := binary.BigEndian.AppendUint32([]byte{0, 1, 0, 1}, 7)
	f.Add(psdFile(2, 1, [][]byte{{255, 0}, {255, 0}, {255, 0}, {0, 255}, {0, 0}}, map[uint16][]byte{
		resAlphaIDs: append(binary.BigEndian.AppendUint32(nil, 7), 0, 0, 0, 9),
		resDisplayInfo: displayInfoRes(
			displayEntry(colorStruct(3), 30, kindSpot),
			displayEntry(colorStruct(spaceRGB, 0xffff), 50, 1),
		),
		resAltSpotColors: append(alt, colorStruct(spaceLab, 5000, 0xf000, 0x1000)...),
	}))
	// an indexed image, a group of layers, and the files of TestBrokenFiles
	rgb := [][]byte{{1, 2}, {3, 4}, {5, 6}}
	f.Add(layeredFile(2, palette(), "luni", nil, [][]byte{{1, 0}}))
	f.Add(layeredFile(2, []byte{1, 2, 3}, "luni", nil, [][]byte{{1, 0}}))
	f.Add(layeredFile(3, nil, "lsct", divider, rgb))
	f.Add(layeredFile(3, nil, "lsct", divider[:2], rgb))
	f.Add(layeredFile(3, nil, "lsdk", nil, rgb))
	huge := layeredFile(3, nil, "luni", nil, rgb)
	binary.BigEndian.PutUint32(huge[26:], 0xffffffff)
	f.Add(huge)
	cfg := ivy.Config{Limits: ivy.Limits{MaxMemory: 1 << 20, MaxPixels: 1 << 16}}
	f.Fuzz(func(t *testing.T, buf []byte) {
		// a recover turns a panic into an error, and the test fails on it
		panicked := func(err error) {
			if err != nil && strings.Contains(err.Error(), "panic") {
				t.Fatal(err)
			}
		}
		d, err := Open(t.Context(), bytes.NewReader(buf), WithConfig(cfg))
		if err != nil {
			panicked(err)
			return
		}
		page, err := d.Page(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ivy.RenderImage(t.Context(), page, 72, nil)
		panicked(err)
		for p, err := range d.Previews(t.Context()) {
			if err == nil {
				_, err = p.Decode(t.Context())
			}
			panicked(err)
		}
	})
}
