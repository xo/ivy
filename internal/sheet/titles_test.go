package sheet

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/layout"
)

// TestTitleBottomJoin prints a sheet whose print titles have no border,
// and whose first row below them has a thick red top border. Excel 2024
// prints that border under the titles on each page, as the sheet t3top of
// the probe c191-pt2.xlsx of round 32 of the review shows. LibreOffice
// prints it only on the first page.
func TestTitleBottomJoin(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	thick := Border{Width: 3, Line: "solid", Color: red}
	styles := []Style{{}, {Borders: [4]Border{thick, {}, {}, {}}}}
	// reds returns the number of the red rows of pixels in the top quarter
	// of each of the first two pages
	reds := func(excel bool) [2]int {
		t.Helper()
		sh := &Sheet{Name: "Titles", DefaultColWidth: 60, DefaultRowHeight: 15, Page: DefaultPage}
		sh.Rows = append(sh.Rows, Row{Index: 0, Cells: []Cell{{Col: 0, Text: "title"}}})
		sh.Rows = append(sh.Rows, Row{Index: 1, Cells: []Cell{{Col: 0, Text: "row 2", Style: 1}, {Col: 1, Style: 1}}})
		for i := 2; i < 40; i++ {
			sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "row"}}})
		}
		sh.TitleRows = &Span{First: 0, Last: 0}
		sh.RowBreaks = []int{20}
		wb := &Workbook{Styles: styles, Sheets: []*Sheet{sh}, Excel: excel}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
		var out [2]int
		for p := range out {
			page, err := book.Page(t.Context(), p)
			if err != nil {
				t.Fatal(err)
			}
			img, err := ivy.RenderImage(t.Context(), page, 96, color.White)
			if err != nil {
				t.Fatal(err)
			}
			out[p] = redRows(img)
		}
		return out
	}
	if got := reds(true); got[0] == 0 || got[1] != got[0] {
		t.Errorf("Excel: expected the same red line on both pages, got rows: %v", got)
	}
	if got := reds(false); got[0] == 0 || got[1] != 0 {
		t.Errorf("LibreOffice: expected a red line on the first page only, got rows: %v", got)
	}
}

// TestFrame checks that a sheet of Excel that prints its gridlines or its
// headings has a frame of 0.96 points around its cells, as Excel 2024
// prints the probe c191-hd.xlsx of round 32 of the review, and that other
// sheets have none.
func TestFrame(t *testing.T) {
	const frame = "border:0.96pt solid #000000;"
	for _, tc := range []struct {
		excel, grid, head, want bool
	}{
		{true, true, false, true},
		{true, false, true, true},
		{true, false, false, false},
		{false, true, false, false},
	} {
		sh := &Sheet{Name: "Frame", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, Gridlines: tc.grid, Headings: tc.head,
			Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "x"}}}}}
		wb := &Workbook{Excel: tc.excel, Styles: []Style{{}}, Sheets: []*Sheet{sh}}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		doc := document(t, src, 0)
		i := strings.Index(doc, "table.sh{")
		j := strings.Index(doc[max(i, 0):], "}")
		if i < 0 || j < 0 {
			t.Fatalf("expected the rule table.sh in:\n%s", doc)
		}
		if got := strings.Contains(doc[i:i+j], frame); got != tc.want {
			t.Errorf("%+v: expected the frame %v, got: %s", tc, tc.want, doc[i:i+j+1])
		}
	}
}

// redRows returns the number of the rows of pixels in the top quarter of
// img that hold a red pixel.
func redRows(img image.Image) int {
	b := img.Bounds()
	n := 0
	for y := b.Min.Y; y < b.Min.Y+b.Dy()/4; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := nrgba(img.At(x, y)); c.R > 200 && c.G < 80 && c.B < 80 {
				n++
				break
			}
		}
	}
	return n
}
