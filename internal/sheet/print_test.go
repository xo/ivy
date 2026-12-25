package sheet

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/xo/ivy"
)

func TestWideColumn(t *testing.T) {
	// The column A is 600 points wide, and the page 511.2 points, 510.24
	// points without the inset of Excel. Excel
	// prints it as wide as the page, and the text that goes past it goes on
	// in the column B, on the next page, as poi/xls/external-name.xls
	// prints.
	text := strings.Repeat("Fill in your competitions ", 30)
	sh := &Sheet{
		Name: "Wide", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Cols: []Col{{Min: 0, Max: 0, Width: 600}},
		Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: text}}}},
	}
	wb := &Workbook{Excel: true, Sheets: []*Sheet{sh}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !strings.Contains(doc, `<col style="width:510.24pt">`) {
		t.Errorf("expected the column as wide as the page:\n%s", doc)
	}
	if n := strings.Count(doc, `<table class="sh"`); n < 2 {
		t.Errorf("expected the text to go on in a second band, got %d bands", n)
	}

	// Without Excel, the column keeps its width.
	wb.Excel = false
	src, err = wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, `<col style="width:600pt">`) {
		t.Errorf("expected the column of 600 points:\n%s", doc)
	}
}

func TestExcelInset(t *testing.T) {
	// Excel keeps 8 dots of the height between the margins from the
	// cells. Rows of 121 dots fill a page of 8 + 47 × 121 dots between
	// the margins, 683.4 points, and not a page of one dot less.
	for _, test := range []struct {
		bottom float64
		rows   int
	}{
		{54.6, 47},
		{54.72, 46},
	} {
		sh := &Sheet{Name: "Rows", DefaultColWidth: 48, DefaultRowHeight: 14.52, Page: DefaultPage}
		sh.Page.Bottom = test.bottom
		for r := range test.rows + 1 {
			sh.Rows = append(sh.Rows, Row{Index: r, Cells: []Cell{{Col: 0, Text: "x"}}})
		}
		src, err := (&Workbook{Excel: true, Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		// the gridlines go 0.48 points right of and below the margins,
		// and the rest of the inset to the bottom and the right margins
		if doc := document(t, src, 0); !strings.Contains(doc, "margin:54.48pt 50.88pt "+pt(test.bottom+0.48)+" 50.88pt;") {
			t.Errorf("expected the inset of 0.96 points in the margins:\n%s", doc[:min(len(doc), 400)])
		}
		if n := pageCount(t, src); n != 2 {
			t.Errorf("bottom margin %v: expected 2 pages, got: %d", test.bottom, n)
		}
		sh.Rows = sh.Rows[:test.rows]
		if src, err = (&Workbook{Excel: true, Sheets: []*Sheet{sh}}).Source(t.Context(), Options{}); err != nil {
			t.Fatal(err)
		}
		if n := pageCount(t, src); n != 1 {
			t.Errorf("bottom margin %v: expected %d rows on 1 page, got: %d pages", test.bottom, test.rows, n)
		}
	}
}

func TestBandsWithoutInk(t *testing.T) {
	// Two bands of one column, and 100 rows of 15 points: 45 rows on a
	// page. Excel prints each band but the last down to the last row with
	// ink of the sheet, and the last band down to its own last row with
	// ink, as libreoffice/xlsx/tdf130959.xlsx shows.
	for _, test := range []struct {
		long, short int
		want        int
	}{
		{1, 0, 6},
		{0, 1, 4},
	} {
		sh := &Sheet{Name: "Bands", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
			Cols: []Col{{Min: 0, Max: 1, Width: 400}}}
		for r := range 100 {
			cells := []Cell{{Col: test.long, Text: "x"}}
			if r == 0 {
				cells = append(cells, Cell{Col: test.short, Text: "y"})
				slices.SortFunc(cells, func(a, b Cell) int { return a.Col - b.Col })
			}
			sh.Rows = append(sh.Rows, Row{Index: r, Cells: cells})
		}
		src, err := (&Workbook{Excel: true, Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if n := pageCount(t, src); n != test.want {
			t.Errorf("rows in the column %d: expected %d pages, got: %d", test.long, test.want, n)
		}
	}
}

func TestHeadings(t *testing.T) {
	sh := &Sheet{
		Name: "Headings", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, Headings: true,
		Rows: []Row{
			{Index: 0, Cells: []Cell{{Col: 0, Text: "Start"}}},
			{Index: 8, Cells: []Cell{{Col: 27, Text: "End"}}},
		},
	}
	wb := &Workbook{Excel: true, Sheets: []*Sheet{sh}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// the column of the headings is 3 2/3 digits of Calibri of 11 points
	// wide for rows of 1 to 3 digits
	digit := DigitOf(DefaultStyle.Font, 11).Print
	width := pt((3 + 2.0/3) * digit)
	for _, want := range []string{
		`<colgroup><col style="width:` + width + `"><col style="width:48pt">`,
		`<thead><tr><td class="hd"></td><td class="hd">A</td><td class="hd">B</td>`,
		`<td class="hd">AB</td></tr></thead>`,
		`<tr><td class="hd">1</td><td>Start</td>`,
		// each band prints all the rows, with their headings
		`<td class="hd">9</td><td colspan="10"></td></tr></tbody></table>`,
		"td.hd{",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the sheet:\n%s", want, doc)
		}
	}
	// each band has its headings
	if n, bands := strings.Count(doc, `<td class="hd"></td>`), strings.Count(doc, `<table class="sh"`); n != bands || n < 2 {
		t.Errorf("expected the headings in each of the bands, got %d headings and %d bands", n, bands)
	}
	// a row of 4 digits makes the column 1 digit wider
	sh.Rows[1].Index = 999
	src, err = wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := `<colgroup><col style="width:` + pt((4+2.0/3)*digit) + `">`
	if doc := document(t, src, 0); !strings.Contains(doc, want) {
		t.Errorf("expected %q in the sheet of 1000 rows:\n%s", want, doc)
	}
}

func TestImageEndOnBoundary(t *testing.T) {
	// An image whose bottom falls on the bottom of the row 1 ends in the
	// row 2, as the anchor of Excel names it, and a little higher image
	// ends in the row 1.
	sh := &Sheet{Name: "Image", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	wb := &Workbook{Excel: true, Sheets: []*Sheet{sh}}
	w := newWriter(t.Context(), wb, sh, ivy.Limits{}.WithDefaults())
	if row, _ := w.imageEnd(Image{Width: 10, Height: 30}); row != 2 {
		t.Errorf("expected the image to end in the row 2, got: %d", row)
	}
	if row, _ := w.imageEnd(Image{Width: 10, Height: 29.5}); row != 1 {
		t.Errorf("expected the image to end in the row 1, got: %d", row)
	}
}

func TestRightToLeftBorders(t *testing.T) {
	// In a sheet from right to left, the styles of the writer hold the
	// left border at the right. The right border of the last column of a
	// merged cell, and the left border of a conditional format, go at the
	// left and at the right.
	thick := Border{Width: 2.25, Line: "solid"}
	wb := &Workbook{Excel: true, Styles: []Style{
		{Font: Font{Family: "Calibri", Size: 11}},
		{Font: Font{Family: "Calibri", Size: 11}, Borders: [4]Border{{}, thick, {}, {}}},
	}}
	sh := &Sheet{Name: "RTL", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, RightToLeft: true}
	wb.Sheets = []*Sheet{sh}
	w := newWriter(t.Context(), wb, sh, ivy.Limits{}.WithDefaults())
	st := w.style(w.mergeStyle(0, 1, 0))
	if st.Borders[3] != thick || st.Borders[1].Width != 0 {
		t.Errorf("expected the right border of the last column at the left, got: %+v", st.Borders)
	}
	d := &Diff{Borders: [4]Border{{}, {}, {}, thick}}
	if b := applyDiffs(DefaultStyle, []*Diff{d}, color.NRGBA{}, true).Borders; b[1] != thick || b[3].Width != 0 {
		t.Errorf("expected the left border of the format at the right, got: %+v", b)
	}
	if b := applyDiffs(DefaultStyle, []*Diff{d}, color.NRGBA{}, false).Borders; b[3] != thick {
		t.Errorf("expected the left border of the format at the left, got: %+v", b)
	}
}
