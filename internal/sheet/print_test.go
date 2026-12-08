package sheet

import (
	"strings"
	"testing"

	"github.com/xo/ivy"
)

func TestWideColumn(t *testing.T) {
	// The column A is 600 points wide, and the page 511.2 points. Excel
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
	if !strings.Contains(doc, `<col style="width:511.2pt">`) {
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

func TestBottomSlack(t *testing.T) {
	// A page of Letter with the margins Normal holds 684 points of rows.
	// Excel leaves 1 point free at the bottom, so 46 rows of 14.85 points,
	// 683.1 points, take a second page.
	sh := &Sheet{Name: "Rows", DefaultColWidth: 48, DefaultRowHeight: 14.85, Page: DefaultPage}
	for r := range 46 {
		sh.Rows = append(sh.Rows, Row{Index: r, Cells: []Cell{{Col: 0, Text: "x"}}})
	}
	wb := &Workbook{Excel: true, Sheets: []*Sheet{sh}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, "margin:54pt 50.4pt 55pt 50.4pt;") {
		t.Errorf("expected 1 point more of bottom margin:\n%s", doc[:min(len(doc), 400)])
	}
	if n := pageCount(t, src); n != 2 {
		t.Errorf("expected 2 pages, got: %d", n)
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
	// the column of the headings is 4 digits of Calibri of 11 points wide
	width := pt(4 * DigitOf(DefaultStyle.Font, 11).Print)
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
