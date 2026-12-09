package vsdx

import (
	"bytes"
	"context"
	"image/color"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
)

// binaryFile returns a binary drawing of the version: a page of 4 by 4
// inches with a red shape at (1, 3) and an instance of a green master at
// (3, 1), and a background page with a yellow shape at (1, 1).
func binaryFile(version int) []byte {
	rect := func(id uint32, x, y float64, color uint32) []fixture.VSDChunk {
		return append([]fixture.VSDChunk{
			fixture.VSDShape(0x48, id, 1, -1, -1, -1, 0, 0, 0),
			fixture.VSDXForm(2, x, y, 1, 1),
			fixture.VSDFill(2, color),
			fixture.VSDLine(2, 0.01, 0, 0),
		}, fixture.VSDRect(2, 1, 1)...)
	}
	page := rect(1, 1, 3, 0xff0000)
	page = append(page, fixture.VSDText(2, version, "Red\n"))
	page = append(page, fixture.VSDShape(0x48, 2, 1, -1, 0, 1, -1, -1, -1), fixture.VSDXForm(2, 3, 1, 1, 1))
	master := append([]fixture.VSDChunk{
		fixture.VSDShape(0x48, 0xffffffff, 0, -1, -1, -1, 0, 0, 0),
		fixture.VSDFill(1, 0x00ff00),
		fixture.VSDLine(1, 0.01, 0, 0),
	}, fixture.VSDRect(1, 1, 1)...)
	v := fixture.VSD{
		Version: version,
		Colors:  []uint32{0x000000, 0xffffff},
		Fonts:   []string{"Arial"},
		Styles: [][]fixture.VSDChunk{{
			fixture.VSDStyle(0, -1, -1, -1), fixture.VSDLine(2, 0.01, 0, 1), fixture.VSDFill(2, 0xffffff),
		}},
		Masters: []fixture.VSDMaster{{Shapes: [][]fixture.VSDChunk{master}}},
		Pages: []fixture.VSDPage{
			{Width: 4, Height: 4, BackPage: 1, Chunks: page},
			{Width: 4, Height: 4, Background: true, BackPage: -1, Chunks: rect(1, 1, 1, 0xffff00)},
		},
	}
	return v.Bytes()
}

func TestBinaryPages(t *testing.T) {
	for _, version := range []int{6, 11} {
		d, err := Format.Open(t.Context(), bytes.NewReader(binaryFile(version)), ivy.Config{})
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		pager, ok := d.(ivy.Pager)
		if !ok {
			t.Fatalf("version %d: expected a pager, got: %T", version, d)
		}
		if n, err := pager.PageCount(t.Context()); err != nil || n != 1 {
			t.Fatalf("version %d: expected 1 page, got: %d, %v", version, n, err)
		}
		p, err := pager.Page(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}
		img, err := ivy.RenderImage(t.Context(), p, 72, color.White)
		if err != nil {
			t.Fatal(err)
		}
		check(t, img, point{0.7, 3.3, red}, point{3, 1, green}, point{1, 1, yellow}, point{3, 3, white})
	}
}

func TestBinaryPreviewOnly(t *testing.T) {
	// a file of Visio 5 and a file without foreground pages keep their
	// thumbnails
	for _, v := range []fixture.VSD{{Version: 5}, {Pages: []fixture.VSDPage{{Background: true, BackPage: -1}}}} {
		d, err := Format.Open(t.Context(), bytes.NewReader(v.Bytes()), ivy.Config{})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := d.(ivy.Pager); ok {
			t.Errorf("version %d: expected no pages", v.Version)
		}
	}
}

func TestBinaryCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Open(ctx, bytes.NewReader(binaryFile(11))); err == nil {
		t.Error("expected an error")
	}
}
