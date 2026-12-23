package sheet

import (
	"log/slog"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

// gridBook returns a workbook of Excel with one sheet of rows, whose
// default font is Arial of 10 points, and the styles: 1 Arial of 9 points
// with a medium border, 2 the same that wraps, 3 Arial of 9 points, 4
// Arial of 9 points that wraps.
func gridBook(t *testing.T, rows []Row) *Workbook {
	t.Helper()
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	lines := NewExcelRows(db, Font{Family: "Arial", Size: 10})
	medium := Border{Width: 1.5, Line: "solid"}
	arial9 := Font{Family: "Arial", Size: 9}
	wb := &Workbook{Excel: true, Styles: []Style{
		{Font: Font{Family: "Arial", Size: 10}},
		{Font: arial9, Borders: [4]Border{medium, medium, medium, medium}},
		{Font: arial9, Borders: [4]Border{medium, medium, medium, medium}, Wrap: true},
		{Font: arial9},
		{Font: arial9, Wrap: true},
	}}
	wb.Sheets = []*Sheet{{
		Name: "Grid", DefaultColWidth: 48, DefaultRowHeight: 12.36, Page: DefaultPage,
		FixedRows: true, Lines: lines, RowScale: lines.Scale(), Rows: rows,
	}}
	return wb
}

// TestExcelGrid checks that the gridlines of a sheet of Excel fall
// excelGrid right of and below the margins, with the borders of the first
// row and of the first cell centered on them, but at the margin of a side
// that Excel centers.
func TestExcelGrid(t *testing.T) {
	wb := gridBook(t, []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "boxed", Style: 1}}}})
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// the margins of DefaultPage, with excelGrid and the rest of the inset
	for _, want := range []string{
		`@page{size:612pt 792pt;margin:54.48pt 50.88pt 54.48pt 50.88pt;`,
		`<table class="sh" id="g0"`,
		`#g0{position:relative;top:-0.75pt;left:-0.75pt}`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in:\n%s", want, doc)
		}
	}
	// a sheet that Excel centers across keeps the left margin
	wb.Sheets[0].Page.CenterH = true
	if src, err = wb.Source(t.Context(), Options{}); err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, "margin:54.48pt 51.36pt 54.48pt 50.4pt;") {
		t.Errorf("expected the left margin without the grid:\n%s", doc[:min(len(doc), 400)])
	}
	wb.Sheets[0].Page.CenterH = false
	// a workbook of another program keeps the margins and its tables
	wb.Excel = false
	src, err = wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc = document(t, src, 0)
	if strings.Contains(doc, `id="g0"`) || !strings.Contains(doc, "margin:54pt 50.4pt 54pt 50.4pt;") {
		t.Errorf("expected the margins of the page and no shift:\n%s", doc)
	}
}

// TestThickBottom checks that a text at the bottom of a row with
// ThickBottom goes up by thickLift, and by twice thickLift when it wraps.
func TestThickBottom(t *testing.T) {
	rows := []Row{
		{Index: 0, Cells: []Cell{{Col: 0, Text: "UI Hg", Style: 3}}},
		{Index: 1, ThickBottom: true, Cells: []Cell{{Col: 0, Text: "UI Hg", Style: 3}}},
		{Index: 2, Cells: []Cell{{Col: 0, Text: "UI Hg", Style: 4}}},
		{Index: 3, ThickBottom: true, Cells: []Cell{{Col: 0, Text: "UI Hg", Style: 4}}},
	}
	src, err := gridBook(t, rows).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	got := shiftOf(t, doc)
	if len(got) != 2 {
		t.Fatalf("expected 2 shifts, got %v:\n%s", got, doc)
	}
	if d := got[0] - got[1]; math.Abs(d-thickLift) > 0.011 {
		t.Errorf("expected the text of the thick row %v higher, got %v", thickLift, d)
	}
	// the block of the lines that wrap takes the shift as its bottom
	ms := regexp.MustCompile(`class="wb" style="[^"]*bottom:(-?[0-9.]+)pt`).FindAllStringSubmatch(doc, -1)
	wrapped := make([]float64, 0, len(ms))
	for _, m := range ms {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		wrapped = append(wrapped, v)
	}
	if len(wrapped) != 2 {
		t.Fatalf("expected 2 blocks that wrap, got %v:\n%s", wrapped, doc)
	}
	if d := wrapped[1] - wrapped[0]; math.Abs(d-2*thickLift) > 0.011 {
		t.Errorf("expected the wrapped text of the thick row %v higher, got %v", 2*thickLift, d)
	}
}

// TestStandardHeight checks the height of a row without a record: the
// default height of a whole number of pixels, or else the default height
// of the default font.
func TestStandardHeight(t *testing.T) {
	rows := NewExcelRows(nil, Font{Family: "Arial", Size: 10})
	for _, tt := range []struct {
		ht, want float64
	}{
		{14.1, rows.Default()},
		{13.2, rows.Default()},
		{15.85, rows.Default()},
		{0, rows.Default()},
		{15, rows.Printed(15)},
		{11.25, rows.Printed(11.25)},
	} {
		if got := rows.Standard(tt.ht); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("Standard(%v) = %v, want %v", tt.ht, got, tt.want)
		}
	}
}

// TestEdges checks that a cell that wraps under a cell with a wider border
// at its bottom keeps the room inside the collapsed border.
func TestEdges(t *testing.T) {
	rows := []Row{
		{Index: 0, Cells: []Cell{{Col: 0, Text: "boxed", Style: 1}}},
		{Index: 1, Cells: []Cell{{Col: 0, Text: "under", Style: 4}}},
	}
	src, err := gridBook(t, rows).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// the row of 12.36 points less the half of the medium border above
	if want := `<div class="wc" style="height:11.61pt;`; !strings.Contains(doc, want) {
		t.Errorf("expected %q in:\n%s", want, doc)
	}
}

// TestHairBorder checks that a hair border of Excel keeps its width of one
// dot, and that the border of another program is at least half a point
// wide.
func TestHairBorder(t *testing.T) {
	hair := Border{Width: 0.12, Line: "solid"}
	for _, excel := range []bool{true, false} {
		wb := &Workbook{Excel: excel, Styles: []Style{{}, {Borders: [4]Border{hair, hair, hair, hair}}}}
		wb.Sheets = []*Sheet{{Name: "Hair", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
			Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "x", Style: 1}}}}}}
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		want := "border-top:0.5pt solid"
		if excel {
			want = "border-top:0.12pt solid"
		}
		if doc := document(t, src, 0); !strings.Contains(doc, want) {
			t.Errorf("excel %v: expected %q in:\n%s", excel, want, doc)
		}
	}
}
