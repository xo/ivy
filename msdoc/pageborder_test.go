package msdoc

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy/internal/artborder"
)

// TestPageBordersArt checks that a border of a page of the type 64, apples,
// draws the pictures of the art border, as Word 365 writes it in a file of
// Word 97: the width 24 in the byte of the width is 24 points, and the
// space 24 points from the edge of the page. A border of the type 199,
// black stars, of the color red recolors its pictures, and a border without
// its pictures draws a line.
func TestPageBordersArt(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.Set(i%4, i/4, color.NRGBA{0, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, part := range []string{"topLeft", "topRight", "bottomLeft", "bottomRight", "top", "right", "bottom", "left"} {
		fsys["apples_"+part+".png"] = &fstest.MapFile{Data: buf.Bytes()}
		fsys["starsBlack_"+part+".png"] = &fstest.MapFile{Data: buf.Bytes()}
	}
	var added []string
	art := artborder.NewSet(fsys, 1<<20, 1<<20, func(path string, _ []byte) bool {
		added = append(added, path)
		return true
	})
	// brc97 reads the byte of the width in eighths of a point
	apples := brc97([]byte{0, 0, 0, 0xFF, 24, 64, 24, 0})
	red := brc97([]byte{0xFF, 0, 0, 0, 24, 199, 24, 0})
	sec := docSection{name: "s1", page: sectionPage{page: page{width: 12240, height: 15840, top: 1440, right: 1440, bottom: 1440, left: 1440},
		borders: [4]brc{apples, apples, apples, red}, pgbProp: 0x20}, art: art}
	box := pageBorders(sec)
	for _, want := range []string{
		`<img src="art/apples_topLeft.png" alt="" style="position: absolute; left: 24pt; top: 24pt; width: 24pt; height: 24pt"/>`,
		`<img src="art/ff0000/starsBlack_right.png" alt="" style="position: absolute; left: 564pt;`,
	} {
		if !strings.Contains(box, want) {
			t.Errorf("expected %q in the borders:\n%s", want, box)
		}
	}
	if n := strings.Count(box, `src="art/apples_top.png"`); n != 21 {
		t.Errorf("expected 21 apples across the top, got: %d", n)
	}
	if strings.Contains(box, "border-top:") {
		t.Errorf("expected no line for an art border with its pictures:\n%s", box)
	}
	sec.art = nil
	if box := pageBorders(sec); strings.Contains(box, `src="art/`) || !strings.Contains(box, "border-top:") {
		t.Errorf("expected a line for an art border without its pictures:\n%s", box)
	}
}
