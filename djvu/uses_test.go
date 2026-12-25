package djvu

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/djvu/internal/doc"
	"github.com/xo/ivy/djvu/internal/jb2"
)

// sameOffset returns a bundle whose n components of the type typ all name
// the one FORM chunk of data, at the offset 0.
func sameOffset(data []byte, typ doc.ComponentType, n int, lim ivy.Limits) *bundle {
	dir := &doc.Dir{Bundled: true}
	for range n {
		dir.Components = append(dir.Components, doc.Component{ID: "c", Type: typ})
	}
	return &bundle{src: bytes.NewReader(data), lim: lim.WithDefaults(), dir: dir}
}

// TestPageUses makes sure that each page that reads its whole component to
// find its INFO chunk counts the bytes against MaxMemory, also when the
// pages name one component (D125).
func TestPageUses(t *testing.T) {
	t.Parallel()
	// the INFO chunk is after a chunk of 64 KiB, past the head that a page
	// reads first
	data := form("DJVU", chunk("FILL", make([]byte, 64<<10)), chunk("INFO", info2550()))[4:]
	lim := ivy.Limits{MaxMemory: 1 << 20}
	pages, err := sameOffset(data, doc.PageComp, 8, lim).pages()
	if err != nil || len(pages) != 8 || pages[0].Err != nil || pages[0].Info.Width != 2550 {
		t.Fatalf("expected 8 pages of 2550 pixels, got: %d, %v", len(pages), err)
	}
	if _, err := sameOffset(data, doc.PageComp, 100, lim).pages(); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit, got: %v", err)
	}
}

// TestComponentUses makes sure that each thumbnail or shared component
// counts its bytes against MaxMemory, also when the components name one
// offset (D125).
func TestComponentUses(t *testing.T) {
	t.Parallel()
	data := form("THUM", chunk("TH44", make([]byte, 64<<10)))[4:]
	lim := ivy.Limits{MaxMemory: 1 << 20}
	forms, err := sameOffset(data, doc.Thumbnails, 8, lim).forms(doc.Thumbnails)
	if err != nil || len(forms) != 8 {
		t.Fatalf("expected 8 components, got: %d, %v", len(forms), err)
	}
	if _, err := sameOffset(data, doc.Thumbnails, 100, lim).forms(doc.Thumbnails); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit, got: %v", err)
	}
	if _, err := sameOffset(data, doc.SharedAnno, 100, lim).forms(doc.SharedAnno); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit for the shared annotations, got: %v", err)
	}
}

// TestBlitUses makes sure that each blit counts the pixels of its shape
// on the page against MaxMemory, also when the blits copy one shape
// (D125).
func TestBlitUses(t *testing.T) {
	t.Parallel()
	const size = 512
	shape := &jb2.Bitmap{W: size, H: size, Pix: bytes.Repeat([]byte{1}, size*size)}
	paint := func(n int) error {
		mask := &jb2.Image{W: size, H: size, Shapes: []*jb2.Bitmap{shape}, Blits: make([]jb2.Blit, n)}
		p := &Page{
			d: &Document{lim: ivy.Limits{MaxMemory: 16 << 20}.WithDefaults()},
			p: &doc.Page{Info: doc.Info{Width: size, Height: size, DPI: 300}},
		}
		out := image.NewRGBA(image.Rect(0, 0, size/4, size/4))
		return p.paintMask(t.Context(), &layers{mask: mask}, nil, out)
	}
	if err := paint(16); err != nil {
		t.Fatal(err)
	}
	if err := paint(1000); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ErrLimit, got: %v", err)
	}
}
