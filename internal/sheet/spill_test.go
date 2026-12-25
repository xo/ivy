package sheet

import (
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy"
)

// spillSheet returns a sheet of Excel whose cell A1 holds a text of about
// 230 points, which goes past its column of 48 points, on a page that
// holds two columns.
func spillSheet() *Sheet {
	page := DefaultPage
	page.Width = 2*48 + page.Left + page.Right + 10
	return &Sheet{
		Name: "Spill", DefaultColWidth: 48, DefaultRowHeight: 15, Page: page,
		Rows: []Row{
			{Index: 0, Cells: []Cell{{Col: 0, Text: strings.Repeat("abcdefgh ", 7)}}},
			{Index: 1, Cells: []Cell{{Col: 0, Text: "x"}}},
		},
	}
}

// TestSpillColumns checks that Excel prints the columns that a text goes
// into past its cell, cuts the text at the edge of each band of columns,
// and shows the rest of the text in the next band, as page 3 of
// poi/xls/28772.xls shows.
func TestSpillColumns(t *testing.T) {
	sh := spillSheet()
	w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
	r, ok := w.usedRange()
	if !ok || r.Col1 < 4 {
		t.Fatalf("expected the used range to reach column E, got: %+v", r)
	}
	src, err := (&Workbook{Sheets: []*Sheet{sh}, Excel: true}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		// the first band cuts the text at its edge
		`<td class="c" colspan="2">abcdefgh`,
		// the second band shows the text from its second band of columns
		`<span class="cr" style="transform:translateX(-96pt)">abcdefgh`,
		`<span class="cr" style="transform:translateX(-192pt)">abcdefgh`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
	// the bands of the text end at its row
	if n := strings.Count(doc, "<table "); n < 3 || strings.Count(doc, `<span class="cr"`) != n-1 {
		t.Errorf("expected the rest of the text in each band after the first, got %d tables:\n%s", n, doc)
	}
	// LibreOffice prints the columns of the text too
	w = newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, FromA1: true}, sh, ivy.Limits{}.WithDefaults())
	if r, _ := w.usedRange(); r.Col1 < 4 {
		t.Errorf("expected the used range of LibreOffice to reach column E, got: %+v", r)
	}
	// a sheet of another program keeps its used range
	w = newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}}, sh, ivy.Limits{}.WithDefaults())
	if r, _ := w.usedRange(); r.Col1 != 0 {
		t.Errorf("expected the used range to end at column A, got: %+v", r)
	}
}

// TestCarryGridlines checks that the rest of a text takes the empty cells
// of its band also when the sheet prints its gridlines, so that no gridline
// crosses the text, as the sheet "verylong" of the probe c135-spill.xlsx of
// round 24 of the review prints in Excel 2024.
func TestCarryGridlines(t *testing.T) {
	sh := spillSheet()
	sh.Gridlines = true
	src, err := (&Workbook{Sheets: []*Sheet{sh}, Excel: true}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	want := `colspan="2"><span class="cr" style="transform:translateX(-96pt)">abcdefgh`
	if !strings.Contains(doc, want) {
		t.Errorf("expected %q in the document:\n%s", want, doc)
	}
}

// TestCarryPastData checks that Excel shows the rest of a text in a band
// of columns only when the text goes past the cells that hold a value or a
// style, as the probe c100-spill.xlsx of round 19 of the review shows in
// Excel 2024. The text goes past the column D, and less than 8 columns.
func TestCarryPastData(t *testing.T) {
	for _, test := range []struct {
		name  string
		cell  Cell
		carry bool
	}{
		{"alone", Cell{}, true},
		{"value in the band", Cell{Col: 2, Text: "x"}, true},
		{"style in the band", Cell{Col: 3, Style: 1}, true},
		{"value past the text", Cell{Col: 8, Text: "x"}, false},
		{"style past the text", Cell{Col: 9, Style: 1}, false},
	} {
		sh := spillSheet()
		sh.Rows = sh.Rows[:1]
		if test.cell.Col > 0 {
			sh.Rows = append(sh.Rows, Row{Index: 1, Cells: []Cell{test.cell}})
		}
		wb := &Workbook{Sheets: []*Sheet{sh}, Excel: true, Styles: []Style{DefaultStyle, DefaultStyle}}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		// the second band holds the columns C and D
		bands := strings.Split(document(t, src, 0), "<table ")
		if len(bands) < 3 {
			t.Fatalf("%s: expected at least 2 bands, got %d", test.name, len(bands)-1)
		}
		if got := strings.Contains(bands[2], `<span class="cr"`); got != test.carry {
			t.Errorf("%s: expected the rest of the text in the second band %t, got %t:\n%s", test.name, test.carry, got, bands[2])
		}
	}
}

// TestSpillEarlierColumn checks that the text of a column before the last
// column of the used range adds the columns that it goes into, as the sheet
// "S6 spillearly" of the probe c95-used.xlsx shows in Excel 2024, and that
// a cell with a value of no text stops it, as the formulas of the column
// BJ of the sheet EmailXpenC of poi/xls/basic-expense-template-2011.xls
// stop the text of the column BI. The text reaches at least the column E.
// A hidden row adds no columns, as the sheet "Stammdaten_2" of
// libreoffice/xls/picture-order.xls shows.
func TestSpillEarlierColumn(t *testing.T) {
	long := strings.Repeat("abcdefgh ", 7)
	for _, test := range []struct {
		name   string
		cells  []Cell
		hidden bool
		col1   int
	}{
		{"spill", []Cell{{Col: 0, Text: long}}, false, 4},
		{"stopped", []Cell{{Col: 0, Text: long}, {Col: 1, EmptyValue: true}}, false, 1},
		{"blank", []Cell{{Col: 0, Text: long}, {Col: 1}}, false, 4},
		{"hidden", []Cell{{Col: 0, Text: long}}, true, 1},
	} {
		sh := &Sheet{
			Name: "Spill", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
			Rows: []Row{
				{Index: 0, Cells: []Cell{{Col: 0, Text: "x"}, {Col: 1, Text: "y"}}},
				{Index: 1, Cells: test.cells, Hidden: test.hidden},
			},
		}
		w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
		r, _ := w.usedRange()
		if test.col1 > 1 && r.Col1 < test.col1 || test.col1 == 1 && r.Col1 != 1 {
			t.Errorf("%s: expected the used range to end at the column %d, got: %+v", test.name, test.col1, r)
		}
	}
}

// TestSpillStops checks that a text stops at the next cell that holds a
// value, also a formula that gives an empty text: its cell takes the empty
// cells up to that cell and cuts the text. A text over an empty cell that
// draws a fill goes on as before.
func TestSpillStops(t *testing.T) {
	long := strings.Repeat("abcdefgh ", 7)
	fill := DefaultStyle
	fill.Fill = color.NRGBA{R: 255, A: 255}
	for _, test := range []struct {
		name  string
		cells []Cell
		want  string
	}{
		{"empty value", []Cell{{Col: 0, Text: long}, {Col: 2, EmptyValue: true}}, `<td class="c" colspan="2">` + long + `</td>`},
		{"text", []Cell{{Col: 0, Text: long}, {Col: 2, Text: "z"}}, `<td class="c" colspan="2">` + long + `</td><td>z</td>`},
		{"fill", []Cell{{Col: 0, Text: long}, {Col: 1, Style: 1}, {Col: 2, Text: "z"}}, `<td>` + long + `</td>`},
		{"own fill", []Cell{{Col: 0, Text: long, Style: 1}, {Col: 2, Text: "z"}}, `<td class="s1">` + long + `</td>`},
		{"none", []Cell{{Col: 0, Text: long}}, `<td>` + long + `</td>`},
	} {
		sh := &Sheet{
			Name: "Spill", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
			Rows: []Row{
				{Index: 0, Cells: []Cell{{Col: 0, Text: "x"}, {Col: 5, Text: "y"}}},
				{Index: 1, Cells: test.cells},
			},
		}
		wb := &Workbook{Sheets: []*Sheet{sh}, Styles: []Style{DefaultStyle, fill}, Excel: true}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if doc := document(t, src, 0); !strings.Contains(doc, test.want) {
			t.Errorf("%s: expected %q in the document:\n%s", test.name, test.want, doc)
		}
	}
}

// TestParagraphs checks that a workbook with Paragraphs shows each line of
// a cell that does not wrap on a line of its own, and spills the text
// by its longest line, as LibreOffice prints
// libreoffice/ods/rich-text-cells.ods.
func TestParagraphs(t *testing.T) {
	text := "one\n" + strings.Repeat("abcdefgh ", 7) + "\nthree"
	for _, para := range []bool{false, true} {
		sh := &Sheet{
			Name: "Lines", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
			Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: text}}}},
		}
		wb := &Workbook{Sheets: []*Sheet{sh}, FromA1: true, Paragraphs: para}
		w := newWriter(t.Context(), wb, sh, ivy.Limits{}.WithDefaults())
		if r, _ := w.usedRange(); r.Col1 < 3 {
			t.Errorf("paragraphs %t: expected the longest line to reach column D, got: %+v", para, r)
		}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		doc := document(t, src, 0)
		if got := strings.Contains(doc, "one\nabcdefgh"); got != para {
			t.Errorf("paragraphs %t: expected the lines kept %t:\n%s", para, para, doc)
		}
	}
}

// TestFitScale checks the scale that fits the rows to a page: Excel
// takes twice its inset off the height of the page. 100 rows of 15.16
// points fit to the 684 points of a letter page at 44%, and not at 45%.
func TestFitScale(t *testing.T) {
	sh := &Sheet{Name: "Fit", DefaultColWidth: 48, DefaultRowHeight: 15.16, Page: DefaultPage}
	sh.Page.Fit, sh.Page.FitWidth, sh.Page.FitHeight = true, 1, 1
	for i := range 100 {
		sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "x"}}})
	}
	for _, test := range []struct {
		excel bool
		scale float64
	}{
		{true, 0.44},
		{false, 0.45},
	} {
		w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: test.excel}, sh, ivy.Limits{}.WithDefaults())
		if s := w.scaleFor(Range{Row0: 0, Col0: 0, Row1: 99, Col1: 0}, 48); s != test.scale {
			t.Errorf("Excel %v: expected the scale %v, got %v", test.excel, test.scale, s)
		}
	}
}

// TestFitRowsToPages checks that the rows fit on the pages that the fit
// to pages asks for, with the rows of the print titles on each page, as
// libreoffice/xlsx/tdf58243.xlsx shows.
func TestFitRowsToPages(t *testing.T) {
	sh := &Sheet{Name: "Fit", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		TitleRows: &Span{First: 0, Last: 0}}
	sh.Page.Fit, sh.Page.FitWidth, sh.Page.FitHeight = true, 1, 2
	sh.Rows = append(sh.Rows, Row{Index: 0, Height: 200, Cells: []Cell{{Col: 0, Text: "Title"}}})
	for i := 1; i <= 80; i++ {
		sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "x"}}})
	}
	w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
	r := Range{Row0: 0, Col0: 0, Row1: 80, Col1: 0}
	w.scale = w.scaleFor(r, 48)
	if n := len(w.rowPages(r, false)); n > 2 {
		t.Errorf("expected the rows on 2 pages at the scale %v, got %d pages", w.scale, n)
	}
	// the height of the rows alone gives a scale at which the titles of
	// the second page push the last rows to a third page
	_, ph := w.paper()
	ph -= sh.Page.Top + sh.Page.Bottom
	if s := 2 * ph / w.height(r); w.scale >= s {
		t.Errorf("expected a scale below %v, got %v", s, w.scale)
	}
}
