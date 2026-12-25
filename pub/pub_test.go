package pub

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
)

// publication returns a Publisher file with a thumbnail in EMF.
func publication() []byte {
	e := fixture.NewEMF(100, 200)
	e.Select(e.Brush(color.NRGBA{0, 128, 0, 255}, -1))
	e.Select(fixture.Stock(8))
	e.Rectangle(0, 0, 100, 200)
	sum := fixture.Summary{
		Title:           []byte("Flyer"),
		Author:          []byte("Ann"),
		ThumbnailTag:    -1,
		ThumbnailFormat: fixture.ClipEnhMetafile,
		Thumbnail:       e.Bytes(),
	}
	return fixture.CFB(
		fixture.CFBEntry{Name: "\x05SummaryInformation", Data: sum.Bytes()},
		fixture.CFBEntry{Name: "Contents", Data: make([]byte, 64)},
		fixture.CFBEntry{Name: "Quill", Storage: true, Children: []fixture.CFBEntry{{Name: "QuillSub", Storage: true}}},
	)
}

func TestOpen(t *testing.T) {
	d, err := Format.Open(t.Context(), bytes.NewReader(publication()), ivy.Config{})
	if err != nil {
		t.Fatal(err)
	}
	info, err := d.(ivy.Describer).Describe(t.Context())
	if err != nil || info.Title != "Flyer" || len(info.Authors) != 1 || info.Authors[0] != "Ann" {
		t.Errorf("expected the title and the author, got: %+v, %v", info, err)
	}
	img, err := ivy.BestPreview(t.Context(), d, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(128, 256) {
		t.Errorf("expected 128x256, got: %v", img.Bounds().Size())
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(t.Context(), bytes.NewReader([]byte("plain text, not a publication"))); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ivy.ErrFormat, got: %v", err)
	}
	other := fixture.CFB(fixture.CFBEntry{Name: "WordDocument", Data: []byte("x")})
	if _, err := Open(t.Context(), bytes.NewReader(other)); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ivy.ErrFormat for another compound file, got: %v", err)
	}
	none := fixture.CFB(fixture.CFBEntry{Name: "Contents", Data: []byte("x")})
	d, err := Open(t.Context(), bytes.NewReader(none))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ivy.BestPreview(t.Context(), d, image.Point{}); !errors.Is(err, ivy.ErrNoPreview) {
		t.Errorf("expected ivy.ErrNoPreview, got: %v", err)
	}
}

func FuzzOpen(f *testing.F) {
	f.Add(publication())
	f.Add(fixture.Publication{
		W: 200, H: 100,
		Palette: []uint32{0x0000FF},
		Stories: []string{"One\rTwo\r", "Three\r"},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 10, Y: 10, W: 50, H: 50, Fill: 0x08000000, Filled: true},
			{X: 10, Y: 10, W: 80, H: 40, Story: 1, Wrap: []int{0}},
			{X: 100, Y: 10, W: 80, H: 40, Story: 1},
			{X: 10, Y: 60, W: 80, H: 30, Story: 2},
		}}},
	}.Bytes())
	// a publication of Publisher 98, for Read98
	f.Add(fixture.Publication{
		V98: true,
		W:   200, H: 100,
		Stories: []string{"One\rTwo\r"},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 10, Y: 10, W: 80, H: 40, Story: 1},
			{X: 100, Y: 10, W: 50, H: 50, Fill: 0x00FF00, Filled: true},
		}}},
	}.Bytes())
	cfg := ivy.Config{Limits: ivy.Limits{MaxMemory: 4 << 20, MaxPixels: 1 << 20, MaxObjects: 10000, MaxDepth: 16}}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Open(t.Context(), bytes.NewReader(data), WithConfig(cfg))
		if err != nil {
			if strings.Contains(err.Error(), "panic") {
				t.Fatal(err)
			}
			return
		}
		_, _ = d.Describe(t.Context())
		n, err := d.PageCount(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for i := range min(n, 4) {
			p, err := d.Page(t.Context(), i)
			if err != nil {
				if strings.Contains(err.Error(), "panic") {
					t.Fatal(err)
				}
				continue
			}
			if _, err := ivy.RenderImage(t.Context(), p, 8, color.White); err != nil && strings.Contains(err.Error(), "panic") {
				t.Fatal(err)
			}
		}
		for p, err := range d.Previews(t.Context()) {
			if err != nil {
				return
			}
			if _, err := p.Decode(t.Context()); err != nil && strings.Contains(err.Error(), "panic") {
				t.Fatal(err)
			}
		}
	})
}
