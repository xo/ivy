package sheet

import (
	"context"
	"image"
	"image/color"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/numfmt"
)

// testWorkbook returns a workbook of one sheet with a header row, numbers,
// a merged cell and a column of its own width.
func testWorkbook() *Workbook {
	wb := &Workbook{
		Styles: []Style{
			{Font: Font{Family: "Calibri", Size: 11}},
			{Font: Font{Family: "Calibri", Size: 11, Bold: true}, Fill: color.NRGBA{0xdd, 0xeb, 0xf7, 255},
				Borders: [4]Border{{}, {}, {Width: 0.75, Line: "solid"}, {}}, HAlign: "center"},
		},
	}
	sh := &Sheet{
		Name:             "Data",
		DefaultColWidth:  48,
		DefaultRowHeight: 15,
		Cols:             []Col{{Min: 0, Max: 0, Width: 120}},
		Rows: []Row{
			{Index: 0, Cells: []Cell{{Col: 0, Text: "Name", Style: 1}, {Col: 1, Text: "Value", Style: 1}, {Col: 2, Text: "Total", Style: 1}}},
			{Index: 1, Cells: []Cell{{Col: 0, Text: "alpha"}, {Col: 1, Text: "1.50", Kind: KindNumber}}},
			{Index: 2, Cells: []Cell{{Col: 0, Text: "beta"}, {Col: 1, Text: "-2", Kind: KindNumber, Color: color.NRGBA{255, 0, 0, 255}}}},
			{Index: 3, Cells: []Cell{{Col: 0, Text: "merged text"}}},
		},
		Merges: []Range{{Row0: 3, Col0: 0, Row1: 4, Col1: 2}},
		Page:   DefaultPage,
	}
	wb.Sheets = []*Sheet{sh}
	return wb
}

// document returns the text of document i of src.
func document(t *testing.T, src layout.Source, i int) string {
	t.Helper()
	buf, err := fs.ReadFile(src.FS, src.Documents[i])
	if err != nil {
		t.Fatal(err)
	}
	return string(buf)
}

func TestSourceHTML(t *testing.T) {
	src, err := testWorkbook().Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Documents) != 1 {
		t.Fatalf("expected 1 document, got: %q", src.Documents)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		`@page{size:612pt 792pt;margin:54pt 50.4pt 54pt 50.4pt;`,
		`@top-left{content:"Data"`,
		`<col style="width:120pt"><col style="width:48pt"><col style="width:48pt">`,
		`<td class="s1 c">Name</td>`,
		`<td class="n c">1.50</td>`,
		`<td class="n c" style="color:#ff0000">-2</td>`,
		// the rows of the merged cell keep their own heights
		`<tr><td class="c" colspan="3" rowspan="2">merged text</td></tr><tr></tr>`,
		`td.s1{font-family:"Calibri", sans-serif;font-size:11pt;font-weight:bold;background-color:#ddebf7;border-bottom:0.75pt solid #000000;text-align:center;}`,
		// the empty cell at the end of a row is left out
		`<td class="c">alpha</td><td class="n c">1.50</td></tr>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
}

// TestPrintFromA1 checks that a sheet without a print area prints from its
// cell A1, so that its empty first rows and columns take their place, as
// Excel prints the pivot tables of poi/xlsx/chart-sheet.xlsx.
func TestPrintFromA1(t *testing.T) {
	sh := &Sheet{Name: "Pivot", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 2, Cells: []Cell{{Col: 1, Text: "Year"}}}}}
	src, err := (&Workbook{Sheets: []*Sheet{sh}, Excel: true}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	want := `<tbody><tr><td colspan="2"></td></tr><tr><td colspan="2"></td></tr><tr><td></td><td>Year</td></tr>`
	if !strings.Contains(doc, want) {
		t.Errorf("expected the two empty rows and the empty column before the cell:\n%s", doc)
	}
	if strings.Count(doc, "<col ") != 2 {
		t.Errorf("expected the columns A and B:\n%s", doc)
	}
	// LibreOffice prints a sheet from its cell A1 too
	src, err = (&Workbook{Sheets: []*Sheet{sh}, FromA1: true}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, want) {
		t.Errorf("expected the two empty rows and the empty column before the cell:\n%s", doc)
	}
	// a workbook of another program prints its used range
	src, err = (&Workbook{Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, `<tbody><tr><td>Year</td></tr>`) {
		t.Errorf("expected only the used range:\n%s", doc)
	}
}

func TestMergedRows(t *testing.T) {
	// 60 cells of 3 rows of 15 points each, merged across the band: the
	// rows in which no cell ends keep their heights in the layout. 2700
	// points of rows give 4 pages of 684 points, as without the merges.
	sheet := func(merged bool) *Workbook {
		sh := &Sheet{Name: "Merged", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
		for i := range 60 {
			sh.Rows = append(sh.Rows, Row{Index: 3 * i, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 1, Text: "b"}}})
			if merged {
				sh.Merges = append(sh.Merges, Range{Row0: 3 * i, Col0: 0, Row1: 3*i + 2, Col1: 1})
			} else {
				sh.Rows = append(sh.Rows, Row{Index: 3*i + 2, Cells: []Cell{{Col: 0, Text: "c"}}})
			}
		}
		return &Workbook{Sheets: []*Sheet{sh}}
	}
	src, err := sheet(true).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if want := `<tr><td class="c" colspan="2" rowspan="3">a</td></tr><tr></tr><tr></tr><tr>`; !strings.Contains(doc, want) {
		t.Errorf("expected %q in the document:\n%s", want, doc)
	}
	plain, err := sheet(false).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, exp := pageCount(t, src), pageCount(t, plain); got != exp || got != 4 {
		t.Errorf("expected 4 pages with and without the merges, got: %d and %d", got, exp)
	}
}

func TestDefaultStyle(t *testing.T) {
	// the default style centers its cells and fills them: a cell of the
	// default style takes it, and a cell of another style undoes it
	wb := &Workbook{
		Styles: []Style{
			{Font: Font{Family: "Calibri", Size: 11}, Fill: color.NRGBA{0xff, 0xff, 0, 255}, HAlign: "center", VAlign: "center"},
			{Font: Font{Family: "Calibri", Size: 11}},
		},
	}
	sh := &Sheet{Name: "Default", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	sh.Rows = []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 1, Text: "b", Style: 1}, {Col: 2, Text: "1", Style: 1, Kind: KindNumber}}}}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		"line-height:normal;background-color:#ffff00;text-align:center;vertical-align:middle;}",
		"td.s1{font-family:\"Calibri\", sans-serif;font-size:11pt;background-color:transparent;text-align:left;vertical-align:bottom;}",
		// the alignment General of a number comes after the styles
		"td.s1{", "}\ntd.n{text-align:right}",
		`<td class="c">a</td><td class="s1 c">b</td><td class="s1 n c">1</td>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
}

func TestFontFamily(t *testing.T) {
	def := Font{Family: "Times New Roman", Generic: "serif"}
	for _, test := range []struct {
		font Font
		exp  string
	}{
		// a family of its own is sans-serif without a generic family
		{Font{Family: "Arial"}, `"Arial", sans-serif`},
		{Font{Family: "Courier New", Generic: "monospace"}, `"Courier New", monospace`},
		// no family takes the default font
		{Font{}, `"Times New Roman", serif`},
	} {
		if got := fontFamily(test.font, def); got != test.exp {
			t.Errorf("expected %s for %+v, got: %s", test.exp, test.font, got)
		}
	}
}

// TestMergedWrap checks that a merged cell whose text wraps into more lines
// than its rows hold keeps the heights of its rows, as Excel does: 45 rows
// of 15 points fill one page of US Letter.
func TestMergedWrap(t *testing.T) {
	wb := &Workbook{Styles: []Style{
		{Font: Font{Family: "Arial", Size: 10}},
		{Font: Font{Family: "Arial", Size: 10}, Wrap: true},
	}}
	sh := &Sheet{
		Name: "Merged", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, FixedRows: true,
		Merges: []Range{{Row0: 0, Col0: 0, Row1: 1, Col1: 0}},
		Rows:   []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: strings.Repeat("word ", 40), Style: 1}}}},
	}
	for i := 2; i < 45; i++ {
		sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "x"}}})
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(document(t, src, 0), `<div class="wc" style="height:30pt;margin-bottom:-30pt"><div class="wb" style="max-height:35.43pt;line-height:11.81pt">word`) {
		t.Error("expected the text of the merged cell in a block of 3 lines")
	}
	if n := pageCount(t, src); n != 1 {
		t.Errorf("expected 1 page, got: %d", n)
	}
}

// TestMergeKeepsColumns checks that the empty cells before and after the
// columns of a merged cell from a row above stay in their own columns, as
// the legend of poi/xls/landscape-a4-drawing.xls prints.
func TestMergeKeepsColumns(t *testing.T) {
	wb := &Workbook{Styles: []Style{{Font: Font{Family: "Arial", Size: 10}}}}
	sh := &Sheet{
		Name: "Merged", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Merges: []Range{{Row0: 0, Col0: 2, Row1: 1, Col1: 3}},
		Rows: []Row{
			{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 2, Text: "m"}, {Col: 5, Text: "z"}}},
			{Index: 1, Cells: []Cell{{Col: 0, Text: "b"}, {Col: 5, Text: "y"}}},
		},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	i, j := strings.Index(doc, ">b<"), strings.Index(doc, ">y<")
	if i < 0 || j < i {
		t.Fatalf("expected the cells b and y, got: %s", doc)
	}
	// between b and y: one empty cell on each side of the merged cell
	if row := doc[i:j]; strings.Count(row, "<td></td>") != 2 || strings.Contains(row, "colspan") {
		t.Errorf("expected one empty cell on each side of the merged cell, got: %s", row)
	}
}

func TestFixedRows(t *testing.T) {
	wb := &Workbook{Styles: []Style{
		{Font: Font{Family: "Arial", Size: 10}},
		{Font: Font{Family: "Arial", Size: 20}},
		{Font: Font{Family: "Arial", Size: 10}, Wrap: true},
	}}
	sh := &Sheet{
		Name: "Fixed", DefaultColWidth: 48, DefaultRowHeight: 12.75, Page: DefaultPage, FixedRows: true,
		Rows: []Row{
			// a line of 20 points in a row of 12.75 points
			{Index: 0, Cells: []Cell{{Col: 0, Text: "big", Style: 1}, {Col: 1, Text: "small"}}},
			// a text that wraps in a row of one line, and in a row of two
			{Index: 1, Cells: []Cell{{Col: 0, Text: "one\ntwo", Style: 2}}},
			{Index: 2, Height: 30, Cells: []Cell{{Col: 0, Text: "one\ntwo", Style: 2}}},
			// a line of 20 points that can go past its cell, which Excel
			// cuts at the top and the bottom of its row
			{Index: 3, Cells: []Cell{{Col: 0, Text: "big", Style: 1}}},
		},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		`<td class="s1 c" style="line-height:12.75pt">big</td><td>small</td>`,
		`<td class="s2 c" style="vertical-align:top"><div class="wc" style="height:12.75pt;margin-bottom:-12.75pt"><div class="wb" style="max-height:11.81pt;line-height:11.81pt">one` + "\n" + `two</div></div></td>`,
		`<tr style="height:30pt"><td class="s2 c" style="vertical-align:top"><div class="wc" style="height:30pt;margin-bottom:-30pt"><div class="wb" style="max-height:35.43pt;line-height:11.81pt">one` + "\n" + `two</div></div></td>`,
		`<span class="lc" style="height:12.75pt">big</span>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
	// without FixedRows, the rows grow for their text
	sh.FixedRows = false
	if src, err = wb.Source(t.Context(), Options{}); err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); strings.Contains(doc, "line-height:12.75pt") || strings.Contains(doc, "white-space:pre;overflow-wrap:normal\"") {
		t.Errorf("expected the rows to grow:\n%s", doc)
	}
}

func TestHeaderScale(t *testing.T) {
	wb := &Workbook{Styles: []Style{{Font: Font{Family: "Calibri", Size: 10}}}}
	sh := &Sheet{
		Name: "Scaled", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows:   []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "x"}}}},
		Header: ParseHeaderFooter("&CTitle"),
	}
	sh.Page.Scale = 0.5
	wb.Sheets = []*Sheet{sh}
	for _, test := range []struct {
		scale bool
		exp   string
	}{
		{false, "font-size:10pt"},
		{true, "font-size:5pt"},
	} {
		sh.Page.ScaleHeaderFooter = test.scale
		src, err := wb.Source(t.Context(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if doc := document(t, src, 0); !strings.Contains(doc, `@top-center{content:"Title";vertical-align:top;padding-top:21.6pt;white-space:pre;font-family:"Calibri", sans-serif;`+test.exp+";}") {
			t.Errorf("expected the header with %s:\n%s", test.exp, doc)
		}
	}
}

// TestHeaderFileName checks that the field &F of Excel prints the file
// name of the workbook, and the title stays apart from it (D117).
func TestHeaderFileName(t *testing.T) {
	wb := &Workbook{Styles: []Style{{Font: Font{Family: "Calibri", Size: 10}}}, Title: "Title", FileName: "book.xlsx"}
	sh := &Sheet{
		Name: "Named", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows:   []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "x"}}}},
		Footer: ParseHeaderFooter("&CFile &F"),
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, `@bottom-center{content:"File " "book.xlsx";`) {
		t.Errorf("expected the footer with the file name:\n%s", doc)
	}
}

func TestSourceEmpty(t *testing.T) {
	wb := &Workbook{Sheets: []*Sheet{{Name: "Empty", Page: DefaultPage}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Documents) != 1 || src.Documents[0] != "empty.html" {
		t.Fatalf("expected one empty page, got: %q", src.Documents)
	}
	book := layout.NewBook(src, layout.BookOptions{})
	if n, err := book.PageCount(t.Context()); err != nil || n != 1 {
		t.Errorf("expected 1 page, got: %d, %v", n, err)
	}
}

func TestSetPaper(t *testing.T) {
	page := DefaultPage
	page.SetPaper(ivy.Paper{})
	if page != DefaultPage {
		t.Errorf("expected the zero paper to keep the page, got: %+v", page)
	}
	page.SetPaper(ivy.A4.Landscape())
	exp := DefaultPage
	exp.Width, exp.Height, exp.Landscape = float64(ivy.A4.Width), float64(ivy.A4.Height), true
	if page != exp {
		t.Errorf("expected %+v, got: %+v", exp, page)
	}
	// a workbook without sheets takes the paper of the options
	src, err := (&Workbook{}).Source(t.Context(), Options{Paper: ivy.A4.Landscape()})
	if err != nil {
		t.Fatal(err)
	}
	if doc := document(t, src, 0); !strings.Contains(doc, "@page{size:841.89pt 595.28pt;margin:54pt 50.4pt 54pt 50.4pt;") {
		t.Errorf("expected A4 in landscape with the margins of Excel, got:\n%s", doc)
	}
}

func TestBands(t *testing.T) {
	wb := &Workbook{}
	sh := &Sheet{Name: "Wide", DefaultColWidth: 100, DefaultRowHeight: 15, Page: DefaultPage}
	cells := make([]Cell, 0, 12)
	for c := range 12 {
		cells = append(cells, Cell{Col: c, Text: "x"})
	}
	sh.Rows = []Row{{Index: 0, Cells: cells}}
	sh.TitleCols = &Span{First: 0, Last: 0}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// The page is 511.2 points wide: 5 columns of 100 points in a band,
	// then the title column and 4 more.
	if n := strings.Count(doc, `<table class="sh"`); n != 3 {
		t.Errorf("expected 3 bands, got: %d", n)
	}
	pages := pageCount(t, src)
	if pages != 3 {
		t.Errorf("expected 3 pages, got: %d", pages)
	}

	sh.Page.Fit, sh.Page.FitWidth = true, 1
	src, err = wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc = document(t, src, 0)
	if n := strings.Count(doc, `<table class="sh"`); n != 1 {
		t.Errorf("expected 1 band when the sheet fits one page across, got: %d", n)
	}
	// 511.2 / 1200 is 42.6%, and Excel fits at a whole percent
	if !strings.Contains(doc, `<col style="width:42pt">`) {
		t.Errorf("expected the columns at the scale 0.42:\n%s", doc)
	}
}

func TestLimit(t *testing.T) {
	wb := &Workbook{}
	sh := &Sheet{Name: "Long", Page: DefaultPage}
	for r := range 1000 {
		sh.Rows = append(sh.Rows, Row{Index: r, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 1, Text: "b"}}})
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{Limits: ivy.Limits{MaxObjects: 1000}})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !strings.Contains(doc, "past the limit of 250 cells") {
		t.Error("expected the note of the limit")
	}
	if n := strings.Count(doc, "<tr"); n > 90 {
		t.Errorf("expected at most 90 rows, got: %d", n)
	}
}

// TestLimitBlank checks that a blank row counts as 1/64 of a node, and that
// a sheet of blank rows still stops at Limits.MaxObjects blank rows.
func TestLimitBlank(t *testing.T) {
	wb := &Workbook{}
	sh := &Sheet{Name: "Blank", Page: DefaultPage}
	sh.Rows = []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}}}, {Index: 3999, Cells: []Cell{{Col: 0, Text: "b"}}}}
	wb.Sheets = []*Sheet{sh}
	// 4000 rows, of which 3998 are blank: they count as 63 nodes, less than
	// the 1000 of the limit, and they are fewer than the 4000 blank rows of
	// the limit
	opts := Options{Limits: ivy.Limits{MaxObjects: 4000}}
	src, err := wb.Source(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if strings.Contains(doc, "past the limit") {
		t.Error("expected no note of the limit")
	}
	if n := strings.Count(doc, "<tr"); n != 4000 {
		t.Errorf("expected 4000 rows, got: %d", n)
	}
	// 4500 blank rows are more than the limit: the sheet stops after the
	// blank row past it
	sh.Rows[1].Index = 4501
	if src, err = wb.Source(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	doc = document(t, src, 0)
	if !strings.Contains(doc, "past the limit") {
		t.Error("expected the note of the limit")
	}
	if n := strings.Count(doc, "<tr"); n != 4002 {
		t.Errorf("expected 4002 rows, got: %d", n)
	}
}

func TestCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := testWorkbook().Source(ctx, Options{}); err == nil {
		t.Error("expected the error of the context")
	}
}

// pageCount lays out src and returns the number of its pages.
func pageCount(t *testing.T, src layout.Source) int {
	t.Helper()
	book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
	n, err := book.PageCount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// officeFonts returns the folder of the module github.com/xo/ivy/fonts,
// or nil when it is missing.
func officeFonts(t *testing.T) fs.FS {
	t.Helper()
	dir := filepath.Join("..", "..", "fonts")
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	return os.DirFS(dir)
}

func TestRender(t *testing.T) {
	src, err := testWorkbook().Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	book := layout.NewBook(src, layout.BookOptions{FontFiles: officeFonts(t)})
	page, err := book.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := page.Size(); w != 612 || h != 792 {
		t.Errorf("expected a page of 612x792 points, got: %vx%v", w, h)
	}
	img, err := ivy.RenderImage(t.Context(), page, 72, color.White)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("IVY_TEST_OUT"); out != "" {
		writePNG(t, filepath.Join(out, "sheet.png"), img)
	}
	// The fill of the header row is at the top left of the page, inside
	// the margins: 50.4 points from the left, 54 from the top.
	fill := color.NRGBA{0xdd, 0xeb, 0xf7, 255}
	if got := nrgba(img.At(60, 60)); !near(got, fill) {
		t.Errorf("expected the fill %v at (60, 60), got: %v", fill, got)
	}
	// the text of the first row is drawn
	if !hasInk(img, image.Rect(50, 54, 170, 69)) {
		t.Error("expected the text of the header row")
	}
	// nothing past the three columns
	if hasInk(img, image.Rect(270, 54, 560, 300)) {
		t.Error("expected no ink right of the columns")
	}
}

func TestNumberTooWide(t *testing.T) {
	wb := &Workbook{Sheets: []*Sheet{{
		Name: "Narrow", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: "12345678901234", Kind: KindNumber},
			{Col: 1, Text: "1,234.50", Kind: KindNumber},
			{Col: 2, Text: "a text that is too wide"},
		}}},
	}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// a number that is too wide shows signs #, as in Excel, and text
	// does not
	if !strings.Contains(doc, `<td class="n c">#######</td><td class="n c">1,234.50</td><td>a text that is too wide</td>`) {
		t.Errorf("expected the signs # of the wide number:\n%s", doc)
	}
}

func TestGeneralTooWide(t *testing.T) {
	// Excel shows a number of the format General with fewer decimals in
	// a narrow column, as libreoffice/xls/forum-en-29552.xls prints
	wb := &Workbook{Styles: []Style{{Font: Font{Family: "Arial", Size: 10}}}, Sheets: []*Sheet{{
		Name: "General", DefaultColWidth: 37.85, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: "1.143261423", Kind: KindNumber, Value: 1.143261423},
			{Col: 1, Text: "12345678901", Kind: KindNumber, Value: 12345678901},
			{Col: 2, Text: "1.14", Kind: KindNumber, Value: 1.143261423},
		}}},
	}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !strings.Contains(doc, `<td class="n c">1.1433</td><td class="n c">1E+10</td><td class="n c">1.14</td>`) {
		t.Errorf("expected the numbers of General with fewer digits:\n%s", doc)
	}
}

func TestNumberAsText(t *testing.T) {
	wb := &Workbook{Sheets: []*Sheet{{
		Name: "Codes", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: "12209", Kind: KindNumber, Value: 12209, AsText: true},
			{Col: 1, Text: "12209", Kind: KindNumber, Value: 12209},
		}}},
	}}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	// a number of the format "@" goes to the left, as text
	if !strings.Contains(doc, `<td class="c">12209</td><td class="n c">12209</td>`) {
		t.Errorf("expected the number as text on the left:\n%s", doc)
	}
}

func TestParseHeaderFooter(t *testing.T) {
	hf := ParseHeaderFooter(`&CPage &P of &N&&&R&D &T&KFF0000x`)
	if len(hf.Center) != 5 || hf.Center[2].Text != " of " || hf.Center[3].Kind != FieldPages || hf.Center[4].Text != "&" {
		t.Errorf("unexpected center: %+v", hf.Center)
	}
	if len(hf.Right) != 1 || hf.Right[0].Text != " x" {
		t.Errorf("unexpected right: %+v", hf.Right)
	}
	if hf.Font != nil {
		t.Errorf("expected no font, got: %+v", hf.Font)
	}
	hf = ParseHeaderFooter(`&L&"Arial,Bold"&12&A`)
	if len(hf.Left) != 1 || hf.Left[0].Kind != FieldSheet {
		t.Errorf("unexpected left: %+v", hf.Left)
	}
	if f := hf.Font; f == nil || f.Family != "Arial" || !f.Bold || f.Size != 12 {
		t.Errorf("expected Arial, bold, 12 points, got: %+v", f)
	}
}

func TestColumnWidths(t *testing.T) {
	// Calibri of 11 points has a digit of 7 pixels on the screen, and of
	// 47 dots at 600 dots per inch. The default column of 8.43 characters
	// is 64 pixels, and Excel prints it 51.6 points wide.
	calibri := DigitOf(Font{Family: "Calibri", Size: 11}, 10)
	if calibri != (Digit{Pixels: 7, Print: 5.64}) {
		t.Errorf("expected a digit of 7 pixels and 5.64 points, got: %+v", calibri)
	}
	if got := calibri.Column(9.140625); math.Abs(got-51.566) > 0.01 {
		t.Errorf("expected the default column of 51.57 points, got: %v", got)
	}
	if got := calibri.DefaultColumn(8); math.Abs(got-51.566) > 0.01 {
		t.Errorf("expected the default column of 51.57 points from the base width, got: %v", got)
	}
	// a font without a size takes the default size: Arial of 10 points
	// has a digit of 7 pixels and of 46 dots, and Excel prints a column
	// of 80 pixels 63.1 points wide
	arial := DigitOf(Font{Family: "Arial"}, 10)
	if arial != (Digit{Pixels: 7, Print: 5.52}) {
		t.Errorf("expected a digit of 7 pixels and 5.52 points for Arial of 10 points, got: %+v", arial)
	}
	if got := arial.DefaultColumn(10); math.Abs(got-63.086) > 0.01 {
		t.Errorf("expected a column of 63.09 points, got: %v", got)
	}
	// Century Gothic of 9 points has a digit of 6.65 pixels, which Excel
	// rounds to 7, and of 42 dots: Excel prints a column of 22.43
	// characters 113.04 points wide
	gothic := DigitOf(Font{Family: "Century Gothic", Size: 9}, 11)
	if gothic != (Digit{Pixels: 7, Print: 5.04}) {
		t.Errorf("expected a digit of 7 pixels and 5.04 points for Century Gothic of 9 points, got: %+v", gothic)
	}
	if got := gothic.Column(22.42578125); math.Abs(got-113.04) > 0.01 {
		t.Errorf("expected a column of 113.04 points, got: %v", got)
	}
	for _, chars := range []float64{0, -1, math.NaN()} {
		if got := arial.Column(chars); got != 0 {
			t.Errorf("expected no width for %v characters, got: %v", chars, got)
		}
	}
	if w, h, ok := PaperSize(9); !ok || w != 595.28 || h != 841.89 {
		t.Errorf("expected A4, got: %v by %v, %v", w, h, ok)
	}
	if _, _, ok := PaperSize(1000); ok {
		t.Error("expected no paper 1000")
	}
}

// TestExcelLines checks the lines of a text that wraps in a sheet of
// Excel: as high as Excel prints a line of Calibri of 11 points, 14.52
// points, and the indent of a cell, which the scale of the page does not
// change.
func TestExcelLines(t *testing.T) {
	rows := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
	if got := rows.Line(Font{}); math.Abs(got-14.52) > 1e-9 {
		t.Errorf("expected a line of 14.52 points, got: %g", got)
	}
	styles := []Style{
		{Font: Font{Family: "Calibri", Size: 11}},
		{Font: Font{Family: "Calibri", Size: 11}, Wrap: true},
		{Font: Font{Family: "Calibri", Size: 11}, Indent: 2 * IndentStep},
	}
	sh := &Sheet{Name: "Lines", DefaultColWidth: 48, DefaultRowHeight: 14.52, Page: DefaultPage,
		FixedRows: true, Lines: rows, Rows: []Row{
			{Index: 0, Height: 43.56, Cells: []Cell{{Col: 0, Text: "one two three", Style: 1}}},
			{Index: 1, Cells: []Cell{{Col: 0, Text: "indent", Style: 2}}},
		}}
	sh.Page.Scale = 0.5
	src, err := (&Workbook{Styles: styles, Sheets: []*Sheet{sh}, Excel: true}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		// three lines of 14.52 points at half the size
		`<div class="wb" style="max-height:21.78pt;line-height:7.26pt">one two three</div>`,
		// the padding of Calibri of 5.5 points, a quarter of a digit of
		// 23 dots and 4 dots, and the indent of two steps, less the
		// 0.48 points of excelGrid in the margin
		`padding-left:17.73pt;`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the sheet:\n%s", want, doc)
		}
	}
}

// TestLimitText checks that a cell keeps at most the characters of a cell
// of Excel, and that the cells past the budget of the text lose their text.
func TestLimitText(t *testing.T) {
	long := strings.Repeat("é", maxCellChars+10)
	sh := &Sheet{Rows: []Row{
		{Index: 0, Cells: []Cell{{Col: 0, Text: long}, {Col: 1, Runs: []Run{{Text: long}, {Text: "more"}}}}},
		{Index: 1, Cells: []Cell{{Col: 0, Text: "short"}}},
	}}
	if limitText(sh, 1<<30) {
		t.Error("expected no cut within the budget")
	}
	if n := utf8.RuneCountInString(sh.Rows[0].Cells[0].Text); n != maxCellChars {
		t.Errorf("expected %d characters, got %d", maxCellChars, n)
	}
	runs := sh.Rows[0].Cells[1].Runs
	if n := utf8.RuneCountInString(runs[0].Text); n != maxCellChars || runs[1].Text != "" {
		t.Errorf("expected the runs cut at %d characters, got %d and %q", maxCellChars, n, runs[1].Text)
	}
	sh = &Sheet{Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "abcdef"}, {Col: 1, Text: "ghi"}}}}}
	if !limitText(sh, 7) || sh.Rows[0].Cells[0].Text != "abcdef" || sh.Rows[0].Cells[1].Text != "" {
		t.Errorf("expected the second cell to lose its text past the budget, got %+v", sh.Rows[0].Cells)
	}
}

func TestTitlesInPlace(t *testing.T) {
	// the print titles are the rows 2 and 3, below a heading: Excel prints
	// the rows of page 1 in their order, and the titles above the rows of
	// the next pages, as poi/xls/59830.xls shows
	sh := &Sheet{Name: "Titles", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	sh.TitleRows = &Span{First: 2, Last: 3}
	for i := range 120 {
		sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "r" + strconv.Itoa(i)}}})
	}
	src, err := (&Workbook{Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if n := strings.Count(doc, `<table class="sh"`); n != 2 {
		t.Errorf("expected a table for page 1 and a table for the next pages, got %d tables", n)
	}
	first, rest, _ := strings.Cut(doc, "</table>")
	if strings.Contains(first, "<thead>") || !strings.Contains(first, ">r1</td></tr><tr><td>r2</td></tr><tr><td>r3</td></tr><tr><td>r4<") {
		t.Errorf("expected the titles in place on page 1:\n%s", first)
	}
	if !strings.Contains(rest, "<thead><tr><td>r2</td></tr><tr><td>r3</td></tr></thead>") {
		t.Errorf("expected the titles in the head of the next pages:\n%s", rest)
	}
	if n := pageCount(t, src); n != 3 {
		t.Errorf("expected 3 pages, got: %d", n)
	}
}

func TestSuperscriptCell(t *testing.T) {
	// a cell of a superscript font raises its text, and not the cell: the
	// mark "a" of poi/xls/59830.xls, before a run of a normal font
	font := Font{Family: "Arial", Size: 10}
	sup := font
	sup.VertAlign = 1
	wb := &Workbook{Styles: []Style{{Font: font}, {Font: sup, HAlign: "right"}}}
	sh := &Sheet{Name: "Sup", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, Rows: []Row{{Index: 0, Cells: []Cell{{
		Col: 0, Text: "a50%", Style: 1,
		Runs: []Run{{Text: "a"}, {Text: "50%", Font: &font}},
	}}}}}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if strings.Contains(doc, "vertical-align:super;font-size:7pt;text-align") {
		t.Error("expected no vertical-align on the cell")
	}
	if !strings.Contains(doc, `<span style="vertical-align:super;font-size:7pt;">a</span><span style="font-family:&#34;Arial&#34;, sans-serif;font-size:10pt;">50%</span>`) {
		t.Errorf("expected the mark raised and the run on the baseline:\n%s", doc)
	}
}

func TestMergeEdgeBorders(t *testing.T) {
	// a merged cell of Excel draws the right border of its cell at the
	// right, as poi/xlsx/structured-refs-lots-with-lookups.xlsx shows
	thin := Border{Width: 0.75, Line: "solid"}
	medium := Border{Width: 1.5, Line: "solid"}
	wb := &Workbook{Excel: true, Styles: []Style{
		{},
		{Borders: [4]Border{0: thin, 3: thin}},
		{Borders: [4]Border{0: thin, 1: medium}},
	}}
	sh := &Sheet{
		Name: "Merged", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Merges: []Range{{Row0: 0, Col0: 0, Row1: 0, Col1: 1}},
		Rows:   []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "name", Style: 1}, {Col: 1, Style: 2}}}},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !strings.Contains(doc, `<td class="s3 c" colspan="2">name</td>`) || !strings.Contains(doc, "border-right:1.5pt solid #000000;") {
		t.Errorf("expected the merged cell with the right border of its second cell:\n%s", doc)
	}
}

func TestWrapNearlyTwoLines(t *testing.T) {
	// Excel wraps a text of Arial of 10 points into 2 lines in rows of
	// 1.94 lines, as poi/xls/57925.xls shows
	wb := &Workbook{Excel: true, Styles: []Style{
		{Font: Font{Family: "Arial", Size: 10}},
		{Font: Font{Family: "Arial", Size: 10}, Wrap: true},
	}}
	rows := NewExcelRows(nil, Font{Family: "Arial", Size: 10})
	sh := &Sheet{
		Name: "Wrap", DefaultColWidth: 48, DefaultRowHeight: 12, Page: DefaultPage,
		FixedRows: true, Lines: rows, RowScale: rows.Scale(),
		Rows: []Row{{Index: 0, Height: 23.99, Cells: []Cell{{Col: 0, Text: "a text that wraps", Style: 1}}}},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if strings.Contains(doc, "white-space:pre;overflow-wrap:normal") || !strings.Contains(doc, `<div class="wc"`) {
		t.Errorf("expected the text in 2 lines:\n%s", doc)
	}
}

// TestFill checks that the text before the fill of a format of accounting
// floats at the left of the cell, outside the span that moves the text,
// and that the rest stays at the right, as Excel prints the "$" and the
// numbers of libreoffice/xlsx/totals-row-shown.xlsx. It also checks that a
// pad is a hidden digit.
func TestFill(t *testing.T) {
	sh := &Sheet{
		Name: "Fill", DefaultColWidth: 96, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: " $1.00 ", Kind: KindNumber, Fill: true, FillAt: 2},
			{Col: 1, Text: "2.00", Kind: KindNumber},
			{Col: 2, Text: "1.5 ", Kind: KindNumber, Pads: []numfmt.Pad{{At: 3, Width: "0"}}},
		}}},
	}
	src, err := (&Workbook{Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, want := range []string{
		`<td class="n c" style="text-align:right"><span class="fl"> $</span>1.00 </td>`,
		`<td class="n c">2.00</td>`,
		`<td class="n c">1.5<span class="pd">0</span></td>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
}

// TestTrailingNewline checks that a cell that wraps its text keeps the
// empty line after a newline at the end of the text, as Excel shows it in
// poi/xls/test-excel-5.xls, and that a cell that does not wrap drops it.
func TestTrailingNewline(t *testing.T) {
	wb := &Workbook{Excel: true, Styles: []Style{{}, {Wrap: true}}}
	sh := &Sheet{
		Name: "Newline", DefaultColWidth: 96, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{
			{Index: 0, Height: 60, Cells: []Cell{{Col: 0, Text: "wrapped\n", Style: 1}}},
			{Index: 1, Cells: []Cell{{Col: 0, Text: "plain\n"}}},
		},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !strings.Contains(doc, "wrapped\n<br>") {
		t.Errorf("expected a break after the newline of the wrapped cell:\n%s", doc)
	}
	if strings.Contains(doc, "plain\n") || strings.Contains(doc, "plain <br>") {
		t.Errorf("expected the plain cell without its newline:\n%s", doc)
	}
}

func TestHeaderUnderline(t *testing.T) {
	// the header of poi/xlsx/47737.xlsx, which Excel prints underlined
	hf := ParseHeaderFooter(`&C&"Arial,bold"&12&USF 132&U&L&R`)
	if f := hf.Font; f == nil || f.Underline != 1 || !f.Bold || f.Size != 12 {
		t.Errorf("expected Arial, bold, 12 points, underlined, got: %+v", f)
	}
	if f := ParseHeaderFooter(`&C&Ex&E`).Font; f == nil || f.Underline != 2 {
		t.Errorf("expected a double underline, got: %+v", f)
	}
}

func TestFontCharset(t *testing.T) {
	// the font of the cells of poi/xlsx/54524.xlsx, Arial Unicode MS of
	// the charset 128 (D104)
	wb := &Workbook{Styles: []Style{
		{Font: Font{Family: "Calibri", Size: 11}},
		{Font: Font{Family: "Arial Unicode MS", Size: 11, Charset: 128, HasCharset: true}},
	}}
	wb.Sheets = []*Sheet{{
		Name: "Charset", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "x", Style: 1}}}},
	}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	css := document(t, src, 0)
	if n := strings.Count(css, "-ivy-font-charset:"); n != 1 || !strings.Contains(css, "-ivy-font-charset:128;") {
		t.Errorf("expected the charset 128 once, got %d:\n%s", n, css)
	}
}

func TestEmptyTextPages(t *testing.T) {
	// the column B holds only empty texts, past the width of a page: Excel
	// prints its page without ink, as the sheets of poi/xlsx/56278.xlsx
	// show
	sh := &Sheet{Name: "Empty", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	sh.Cols = []Col{{Min: 0, Max: 1, Width: 400}}
	sh.Rows = []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 1, EmptyValue: true}}}}
	src, err := (&Workbook{Excel: true, Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := pageCount(t, src); n != 2 {
		t.Errorf("expected 2 pages, got: %d", n)
	}
}

func TestTitlesBand(t *testing.T) {
	// the last band of columns shows nothing below its print titles:
	// Excel prints each of its pages, with the titles, as the sheet
	// "Sheet 2" of poi/xlsx/47737.xlsx shows
	sh := &Sheet{Name: "Titles", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage}
	sh.Cols = []Col{{Min: 0, Max: 1, Width: 400}}
	sh.TitleRows = &Span{First: 0, Last: 0}
	sh.Rows = []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}, {Col: 1, Text: "b"}}}}
	for i := 1; i < 80; i++ {
		sh.Rows = append(sh.Rows, Row{Index: i, Cells: []Cell{{Col: 0, Text: "r" + strconv.Itoa(i)}}})
	}
	src, err := (&Workbook{Excel: true, Sheets: []*Sheet{sh}}).Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := pageCount(t, src); n != 4 {
		t.Errorf("expected 4 pages, got: %d", n)
	}
}
