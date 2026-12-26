package msdoc

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/xo/ivy"
)

// redRows returns the rows of an image that hold more than n red pixels.
func redRows(img image.Image, n int) []int {
	var rows []int
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		count := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r > 0xc000 && g < 0x4000 && bl < 0x4000 {
				count++
			}
		}
		if count > n {
			rows = append(rows, y)
		}
	}
	return rows
}

// TestSplitRowBorders checks that the borders of a row that a page breaks
// close the cells at the break, on both pages, as Word draws them. Word
// wrote testdata/split-row.doc: a table of one row of two cells with red
// borders of 3 points, whose first cell holds 70 lines.
func TestSplitRowBorders(t *testing.T) {
	buf, err := os.ReadFile(filepath.Join("testdata", "split-row.doc"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// want holds a horizontal border at the bottom of page 1, below 600
	// points, and one at the top of page 2, at the top margin of 72 points.
	for n, want := range []func(int) bool{
		func(y int) bool { return y > 600 },
		func(y int) bool { return y > 60 && y < 90 },
	} {
		p, err := d.Page(t.Context(), n)
		if err != nil {
			t.Fatal(err)
		}
		img, err := ivy.RenderImage(t.Context(), p, 72, color.White)
		if err != nil {
			t.Fatal(err)
		}
		rows := redRows(img, 300)
		found := false
		for _, y := range rows {
			found = found || want(y)
		}
		if !found {
			t.Errorf("page %d has no border at the break of the row, the borders are at the rows %v", n+1, rows)
		}
	}
}
