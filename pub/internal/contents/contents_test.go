package contents

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/msole"
)

func TestBlocks(t *testing.T) {
	buf := []byte{
		0x01, 0x22, 0x78, 0x56, 0x34, 0x12, // a value of 4 bytes
		0x02, 0x12, 0x34, 0x12, // a value of 2 bytes
		0x03, 0x08, // a flag
		0x04, 0x88, 10, 0, 0, 0, 0x00, 0x22, 7, 0, 0, 0, // a container
		0x05, 0x88, 200, 0, 0, 0, // a container that the data cuts
	}
	var got []Block
	for b := range Blocks(buf) {
		got = append(got, b)
	}
	if len(got) != 4 {
		t.Fatalf("expected 4 blocks, got: %+v", got)
	}
	if got[0].Value != 0x12345678 || got[1].Value != 0x1234 || got[2].Type != 0x08 {
		t.Errorf("expected the values, got: %+v", got[:3])
	}
	var kids []Block
	for b := range got[3].Children() {
		kids = append(kids, b)
	}
	if !got[3].IsContainer() || len(kids) != 1 || kids[0].Value != 7 {
		t.Errorf("expected a container with the value 7, got: %+v", kids)
	}
	p := ReadProps(buf)
	if v, ok := p.Value(0x01); !ok || v != 0x12345678 || !p.Has(0x04) || p.Has(0x05) {
		t.Errorf("expected the blocks by their ids, got: %+v", p)
	}
}

func TestList(t *testing.T) {
	buf := []byte{0xFF, 8, 0, 0, 0, 1, 2, 3, 4}
	if got := List(buf, 1); !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Errorf("expected the 4 bytes of the list, got: %v", got)
	}
	if got := List(buf, 7); got != nil {
		t.Errorf("expected no list past the end, got: %v", got)
	}
	// a size past the end takes the rest of the bytes
	buf[1] = 100
	if got := List(buf, 1); !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Errorf("expected the rest of the bytes, got: %v", got)
	}
}

// stream returns the stream Contents of the publication p.
func stream(t *testing.T, p fixture.Publication) []byte {
	t.Helper()
	lim := ivy.Limits{}.WithDefaults()
	f, err := msole.Open(bytes.NewReader(p.Bytes()), lim)
	if err != nil {
		t.Fatal(err)
	}
	b, err := msole.ReadStream(f, "Contents", lim)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDocument(t *testing.T) {
	b := stream(t, fixture.Publication{
		W: 612, H: 792,
		Palette: []uint32{0x0000FF, 0x00FF00},
		Pages: []fixture.PubPage{
			{Shapes: []fixture.PubShape{{W: 10, H: 20, Story: 3}, {W: 30, H: 40, Story: 3, Wrap: []int{0}}}},
			{},
		},
	})
	s, err := Read(b, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != Version2000 {
		t.Errorf("expected the version 0x2C, got: %#x", s.Version)
	}
	d := s.Document()
	if d.Width != 612*12700 || d.Height != 792*12700 {
		t.Errorf("expected the letter size, got: %d x %d", d.Width, d.Height)
	}
	// the page without shapes is one that Publisher keeps for itself
	if len(d.Pages) != 1 || len(d.Pages[0].Shapes) != 2 {
		t.Fatalf("expected one page with two shapes, got: %+v", d.Pages)
	}
	first, second := d.Pages[0].Shapes[0], d.Pages[0].Shapes[1]
	sh := d.Shapes[second]
	if sh == nil || !sh.HasStory || sh.Story != 3 || sh.Width != 30*12700 || !slices.Equal(sh.Wrap, []int{first}) {
		t.Errorf("expected the frame of the story 3 around the first shape, got: %+v", sh)
	}
	if !slices.Equal(d.Frames[3], []int{first, second}) {
		t.Errorf("expected the two frames of the story, got: %v", d.Frames[3])
	}
	if len(d.Palette) != 2 || d.Palette[1] != (PaletteColor{RGB: 0x00FF00, OK: true}) {
		t.Errorf("expected the palette, got: %+v", d.Palette)
	}
}

func TestReadErrors(t *testing.T) {
	if _, err := Read([]byte("no magic"), 10); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
	b := make([]byte, 0x40)
	le.PutUint16(b, Magic)
	le.PutUint16(b[2:], Version98)
	le.PutUint32(b[trailerOffset:], 0x20)
	le.PutUint32(b[0x20:], 4)
	if _, err := Read(b, 10); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat without a directory, got: %v", err)
	}
	s, err := Read(stream(t, fixture.Publication{W: 1, H: 1, Pages: []fixture.PubPage{{}}}), 2)
	if err != nil || len(s.order) != 2 {
		t.Errorf("expected the limit of the chunks, got: %v", err)
	}
}
