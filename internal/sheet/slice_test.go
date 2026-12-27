package sheet

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/layout"
)

// layers is an object that draws as a chart draws: a white fill of its
// whole box, and a blue fill over it, inset by a tenth of the box.
type layers struct {
	w, h float64
}

// Size satisfies the interface Object of the layout.
func (o layers) Size() (float64, float64) {
	return o.w, o.h
}

// Draw satisfies the interface Object of the layout.
func (o layers) Draw(_ context.Context, dev display.Device, rect okage.Rect) error {
	x, y, w, h := rect.X(), rect.Y(), rect.Width(), rect.Height()
	if r, ok := okage.RectFromXYWH(x, y, w, h); ok {
		dev.FillPath(okage.PathFromRect(r), okage.FillRuleWinding, okage.SolidColor(okage.ColorWhite))
	}
	if r, ok := okage.RectFromXYWH(x+w/10, y+h/10, w*8/10, h*8/10); ok {
		dev.FillPath(okage.PathFromRect(r), okage.FillRuleWinding, okage.SolidColor(okage.ColorFromRGBA8(0, 0, 255, 255)))
	}
	return nil
}

// TestSliceSeams draws an object that rows of a height of a part of a
// pixel cut, and counts the light pixels inside its blue fill. Where two
// rows meet, the slice of the lower row covers a part of a pixel. The fills
// of the object under the blue one must not show through there.
func TestSliceSeams(t *testing.T) {
	sh := &Sheet{Name: "Chart", DefaultColWidth: 48, DefaultRowHeight: 14.3, Page: DefaultPage}
	for i := range 30 {
		sh.Rows = append(sh.Rows, Row{Index: i})
	}
	sh.Images = []Image{{Row: 1, Col: 1, DX: 3, DY: 2, Width: 300, Height: 260, Object: "chart1"}}
	wb := &Workbook{Sheets: []*Sheet{sh}, Objects: map[string]layout.Object{"chart1": layers{300, 260}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
	page, err := book.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []float32{72, 96, 150} {
		img, err := ivy.RenderImage(t.Context(), page, dpi, color.White)
		if err != nil {
			t.Fatal(err)
		}
		if out := os.Getenv("IVY_TEST_OUT"); out != "" {
			writePNG(t, filepath.Join(out, fmt.Sprintf("slices-%v.png", dpi)), img)
		}
		box := colorBox(img, color.NRGBA{0, 0, 255, 255})
		if box.Dx() < 100 || box.Dy() < 100 {
			t.Fatalf("%v dpi: expected the blue fill, got: %v", dpi, box)
		}
		box = box.Inset(2)
		light := 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if c := nrgba(img.At(x, y)); c.R > 2 || c.G > 2 || c.B < 253 {
					light++
				}
			}
		}
		if light != 0 {
			t.Errorf("%v dpi: expected no light pixel in the blue fill %v, got: %d", dpi, box, light)
		}
	}
}

// TestSliceMerged draws an object across merged cells: a merged cell of
// two rows that starts left of the object, and a merged cell of one row
// that starts at its first column. The merged cell shows the slice of the
// rows that it covers, so the blue fill shows no band of the white fill or
// of the page.
func TestSliceMerged(t *testing.T) {
	sh := &Sheet{Name: "Chart", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	for i := range 30 {
		sh.Rows = append(sh.Rows, Row{Index: i})
	}
	sh.Merges = []Range{{Row0: 5, Col0: 0, Row1: 6, Col1: 8}, {Row0: 10, Col0: 1, Row1: 10, Col1: 3}}
	sh.Images = []Image{{Row: 1, Col: 1, DX: 3, DY: 2, Width: 300, Height: 260, Object: "chart1"}}
	wb := &Workbook{Sheets: []*Sheet{sh}, Objects: map[string]layout.Object{"chart1": layers{300, 260}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
	page, err := book.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(t.Context(), page, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	box := colorBox(img, color.NRGBA{0, 0, 255, 255}).Inset(2)
	if box.Dy() < 200 {
		t.Fatalf("expected the blue fill, got: %v", box)
	}
	light := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		if c := nrgba(img.At(box.Min.X+box.Dx()/2, y)); c.R > 2 || c.G > 2 || c.B < 253 {
			light++
		}
	}
	if light != 0 {
		t.Errorf("expected no light pixel down the blue fill %v, got: %d", box, light)
	}
}

// colorBox returns the bounds of the pixels of img of the color col.
func colorBox(img image.Image, col color.NRGBA) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if nrgba(img.At(x, y)) == col {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// TestFrameSeams draws the frame of a chart that rows of a height of a part
// of a pixel cut, over the gridlines of the rows, and counts the pixels
// inside its gray fill that show a seam, as TestSliceSeams does for an
// object.
func TestFrameSeams(t *testing.T) {
	sh := &Sheet{Name: "Chart", DefaultColWidth: 48, DefaultRowHeight: 14.3, Gridlines: true, Page: DefaultPage}
	for i := range 30 {
		sh.Rows = append(sh.Rows, Row{Index: i})
	}
	sh.Images = []Image{{Row: 1, Col: 1, DX: 3, DY: 2, Width: 300, Height: 260, Label: "Chart"}}
	wb := &Workbook{Sheets: []*Sheet{sh}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
	page, err := book.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, dpi := range []float32{72, 96, 150} {
		img, err := ivy.RenderImage(t.Context(), page, dpi, color.White)
		if err != nil {
			t.Fatal(err)
		}
		if out := os.Getenv("IVY_TEST_OUT"); out != "" {
			writePNG(t, filepath.Join(out, fmt.Sprintf("frame-%v.png", dpi)), img)
		}
		box := areaBox(img, color.NRGBA{0xf2, 0xf2, 0xf2, 255})
		if box.Dx() < 100 || box.Dy() < 100 {
			t.Fatalf("%v dpi: expected the fill of the frame, got: %v", dpi, box)
		}
		// the left third of the fill, beside the label at the top center
		box = box.Inset(2)
		box.Max.X = box.Min.X + box.Dx()/3
		seam := 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if c := nrgba(img.At(x, y)); c != (color.NRGBA{0xf2, 0xf2, 0xf2, 255}) {
					seam++
				}
			}
		}
		if seam != 0 {
			t.Errorf("%v dpi: expected only the fill in the frame %v, got: %d other pixels", dpi, box, seam)
		}
	}
}

// areaBox returns the bounds of the pixels of img of the color col that
// start a square of 5 by 5 pixels of the color, so that the smoothed
// pixels of a line of another color do not count.
func areaBox(img image.Image, col color.NRGBA) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y-4; y++ {
		for x := b.Min.X; x < b.Max.X-4; x++ {
			if nrgba(img.At(x, y)) == col && nrgba(img.At(x+4, y)) == col &&
				nrgba(img.At(x, y+4)) == col && nrgba(img.At(x+4, y+4)) == col {
				box = box.Union(image.Rect(x, y, x+5, y+5))
			}
		}
	}
	return box
}

// TestFillUnderBorders draws a filled cell with thick borders, with and
// without a picture in it, and compares the borders down the middle of the
// cell. The cell of the picture is positioned, and its fill must not cover
// the inner half of its borders, as the merged cells of
// libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx showed.
func TestFillUnderBorders(t *testing.T) {
	thick := Border{Width: 3, Line: "solid"}
	fill := color.NRGBA{204, 193, 218, 255}
	styles := []Style{{}, {Fill: fill, Borders: [4]Border{thick, thick, thick, thick}}}
	column := func(picture bool) []color.NRGBA {
		t.Helper()
		sh := &Sheet{Name: "Fill", DefaultColWidth: 100, DefaultRowHeight: 30, Page: DefaultPage}
		sh.Rows = []Row{
			{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 3, Text: "b"}}},
			{Index: 1, Cells: []Cell{{Col: 1, Style: 1}, {Col: 2, Style: 1}}},
			{Index: 2, Cells: []Cell{{Col: 0, Text: "c"}, {Col: 3, Text: "d"}}},
		}
		sh.Merges = []Range{{Row0: 1, Col0: 1, Row1: 1, Col1: 2}}
		wb := &Workbook{Styles: styles, Sheets: []*Sheet{sh}, Excel: true}
		if picture {
			sh.Images = []Image{{Row: 1, Col: 1, DX: 70, DY: 8, Width: 20, Height: 14, Object: "chart1"}}
			wb.Objects = map[string]layout.Object{"chart1": layers{20, 14}}
		}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
		page, err := book.Page(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}
		img, err := ivy.RenderImage(t.Context(), page, 96, color.White)
		if err != nil {
			t.Fatal(err)
		}
		box := colorBox(img, fill)
		if box.Empty() {
			t.Fatalf("picture %v: expected the fill of the cell", picture)
		}
		x := box.Min.X + 10
		var col []color.NRGBA
		for y := box.Min.Y - 8; y < box.Max.Y+8; y++ {
			col = append(col, nrgba(img.At(x, y)))
		}
		return col
	}
	want, got := column(false), column(true)
	if len(want) != len(got) {
		t.Fatalf("expected a fill of %d pixels, got: %d", len(want)-16, len(got)-16)
	}
	// the positioned cell of the picture draws the inner halves of its
	// borders a second time, over their smoothed edges, so a pixel can be
	// darker, but never lighter
	for i := range want {
		if w, g := want[i], got[i]; g.R > w.R || g.G > w.G || g.B > w.B {
			t.Errorf("pixel %d: expected %v or darker, got: %v", i, w, g)
		}
	}
}
