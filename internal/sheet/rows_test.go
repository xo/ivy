package sheet

import (
	"log/slog"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

func TestExcelRows(t *testing.T) {
	// Arial of 10 points: S = 17 pixels and P = 103 dots
	e := NewExcelRows(nil, Font{Family: "Arial", Size: 10})
	if got := e.Default(); got != 12.36 {
		t.Errorf("expected the default height 12.36, got: %v", got)
	}
	// a row of 20 points is 26.67 pixels, which Excel keeps as 26.75
	// pixels, and prints as 162 dots
	sh := &Sheet{RowDots: true, RowScale: e.Scale()}
	if got := e.Printed(20); math.Abs(got-19.388) > 0.001 || sh.grid(got) != 19.44 {
		t.Errorf("expected 19.388 and 19.44 for a row of 20 points, got: %v, %v", got, sh.grid(got))
	}
	if got := e.Printed(0); got != 0 {
		t.Errorf("expected 0 for a row of 0 points, got: %v", got)
	}
	// Calibri of 11 points: 121 dots for 20 pixels
	if got := NewExcelRows(nil, Font{Family: "Calibri"}).Scale(); math.Abs(got-calibriRowScale) > 1e-9 {
		t.Errorf("expected the scale %v, got: %v", calibriRowScale, got)
	}
	// Aptos Narrow of 11 points: Excel prints the rows of
	// repo/xlsx/chart-treemap.xlsx 127 dots high, and a row of 15 points,
	// 20 pixels, takes as many dots
	e = NewExcelRows(nil, Font{Family: "Aptos Narrow", Size: 11})
	if got := e.Default(); math.Abs(got-15.24) > 1e-9 || math.Abs(e.Printed(15)-15.24) > 1e-9 {
		t.Errorf("expected 15.24 points for the rows of Aptos Narrow, got: %v, %v", got, e.Printed(15))
	}
}

func TestRowDots(t *testing.T) {
	// the dots of the rows that Excel 2024 prints: the default fonts give
	// P / S dots for a pixel, and a row of h points is h × 4 / 3 pixels
	arial10, calibri11, arial11 := 103.0/17, 121.0/20, 114.0/19
	for _, test := range []struct {
		k, px float64
		want  float64
	}{
		{arial10, 15, 91},
		{arial10, 16, 97},
		{arial10, 32, 194},
		{arial10, 60, 363},
		{arial10, 61, 369},
		{calibri11, 20, 121},
		{calibri11, 13.1 * 4 / 3, 106},
		{arial11, 19, 114},
	} {
		if got := rowDots(test.px*test.k*72/printDPI, test.k); got != test.want {
			t.Errorf("%v pixels of %v dots: expected %v dots, got: %v", test.px, test.k, test.want, got)
		}
	}
}

func TestPrintHeight(t *testing.T) {
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	// Carlito and Liberation Sans have the vertical metrics of Calibri and
	// Arial, and give P of Excel for them
	for _, test := range []struct {
		font Font
		want int
	}{
		{Font{Family: "Calibri", Size: 8}, 90},
		{Font{Family: "Calibri", Size: 11}, 121},
		{Font{Family: "Calibri", Size: 16}, 171},
		{Font{Family: "Arial", Size: 12}, 123},
		{Font{Family: "Arial", Size: 8}, 85},
	} {
		got, ok := printHeight(db, test.font, math.Round(test.font.Size*printDPI/72))
		if !ok || got != test.want {
			t.Errorf("%s %v: expected %d dots, got: %d, %t", test.font.Family, test.font.Size, test.want, got, ok)
		}
	}
	// a font that measuredRows does not hold takes P of its face, and S of
	// P
	e := NewExcelRows(db, Font{Family: "Calibri", Size: 12})
	if e.print < 125 || e.print > 140 || e.screen != int(math.Ceil(float64(e.print)*screenDPI/printDPI)) {
		t.Errorf("unexpected P and S of Calibri of 12 points: %d, %d", e.print, e.screen)
	}
}

func TestFitUnknownFont(t *testing.T) {
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	e := NewExcelRows(db, Font{Family: "Calibri", Size: 11})
	e.Refit = true
	styles := []Style{
		DefaultStyle,
		{Font: Font{Family: "No Such Font", Size: 20}},
		{Font: Font{Family: "Arial", Size: 20}},
	}
	sh := &Sheet{
		DefaultColWidth:  48,
		DefaultRowHeight: e.printed(21),
		Rows: []Row{
			// a font that the database lacks keeps the height of the file
			{Index: 0, Height: e.printed(20), Fit: true, Cells: []Cell{{Col: 0, Text: "a", Style: 1}}},
			// a row of the default height fits again
			{Index: 3, Height: e.printed(21), Fit: true, Cells: []Cell{{Col: 0, Text: "d", Style: 1}}},
			// a height that is not a whole number of pixels fits again
			{Index: 1, Height: e.printed(19.6), Fit: true, Cells: []Cell{{Col: 0, Text: "b", Style: 1}}},
			// Liberation Sans stands for Arial, and the row fits
			{Index: 2, Height: e.printed(20), Fit: true, Cells: []Cell{{Col: 0, Text: "c", Style: 2}}},
		},
	}
	e.Fit(sh, styles)
	if got, want := sh.Rows[0].Height, e.printed(20); got != want {
		t.Errorf("row 0: expected the height of the file, %v, got: %v", want, got)
	}
	for i := 1; i < 4; i++ {
		if got := sh.Rows[i].Height; got <= e.printed(21) {
			t.Errorf("row %d: expected a fit higher than 21 pixels, got: %v", i, got)
		}
	}
}

func TestVDMX(t *testing.T) {
	// a table of version 1 with one ratio 1:1 and a group of two records:
	// 12 and 13 pixels per em
	b := []byte{
		0, 1, 0, 1, 0, 1,
		1, 1, 1, 1,
		0, 12,
		0, 2, 12, 13,
		0, 12, 0, 11, 0xFF, 0xFD,
		0, 13, 0, 12, 0xFF, 0xFC,
	}
	if h, ok := vdmxHeight(b, 13); !ok || h != 16 {
		t.Errorf("expected 16 at 13 pixels per em, got: %d, %t", h, ok)
	}
	if _, ok := vdmxHeight(b, 14); ok {
		t.Error("expected no height at 14 pixels per em")
	}
	for i := range b {
		vdmxHeight(b[:i], 13)
	}
}

func TestFit(t *testing.T) {
	e := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
	styles := []Style{
		DefaultStyle,
		{Font: Font{Family: "Calibri", Size: 16}},
		{Font: Font{Family: "Calibri", Size: 11}, Wrap: true},
		{Font: Font{Family: "Calibri", Size: 8}},
	}
	sh := &Sheet{
		DefaultColWidth: 48,
		Rows: []Row{
			// a row of 30 points with one line of the default font
			{Index: 0, Height: 29.04, Fit: true, Cells: []Cell{{Col: 0, Text: "a"}}},
			// a line of Calibri of 16 points: 28 pixels
			{Index: 1, Fit: true, Cells: []Cell{{Col: 0, Text: "b", Style: 1}}},
			// three lines of text that wraps
			{Index: 2, Fit: true, Cells: []Cell{{Col: 0, Text: "one\ntwo\nthree", Style: 2}}},
			// a merged cell of two rows does not count, and the row keeps
			// the default height
			{Index: 3, Fit: true, Cells: []Cell{{Col: 0, Text: "c", Style: 1}}},
			// a row that a person set keeps its height
			{Index: 4, Height: 29.04, Cells: []Cell{{Col: 0, Text: "d"}}},
			// an empty cell of Calibri of 16 points takes one line of 28
			// pixels, and a row without cells keeps its height
			{Index: 5, Fit: true, Cells: []Cell{{Col: 0, Style: 1}}},
			{Index: 8, Height: 30, Fit: true},
			// a line of Calibri of 8 points: the row keeps one line of
			// the default font, 20 pixels, as Excel does
			{Index: 7, Fit: true, Cells: []Cell{{Col: 0, Text: "f", Style: 3}}},
			// a height of 21 pixels in the file is close to the fit of 20
			// pixels, and stays
			{Index: 6, Height: e.printed(21), Fit: true, Cells: []Cell{{Col: 0, Text: "e"}}},
			// a height of 19.6 pixels is not a height of Excel, and the
			// row fits with Refit
			{Index: 9, Height: e.printed(19.6), Fit: true, Cells: []Cell{{Col: 0, Text: "g"}}},
			// a row of the style of Calibri of 8 points: 15 pixels
			{Index: 10, Fit: true, Style: 3, Cells: []Cell{{Col: 0, Text: "h", Style: 3}}},
		},
		Merges: []Range{{Row0: 3, Col0: 0, Row1: 4, Col1: 1}},
	}
	e.Refit = true
	e.Fit(sh, styles)
	for i, want := range []float64{14.52, e.printed(28), e.printed(60), 0, 29.04, e.printed(28), 30, e.printed(20), e.printed(21), 14.52, e.printed(15)} {
		if got := sh.Rows[i].Height; got != want {
			t.Errorf("row %d: expected %v, got: %v", i, want, got)
		}
		if sh.Rows[i].Fit {
			t.Errorf("row %d: expected Fit to be clear", i)
		}
	}
}

func TestGrow(t *testing.T) {
	// Grow keeps a row that is higher than its cells, and makes a row
	// higher for a text that needs more lines
	e := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
	if !e.IsDefault(15) || e.IsDefault(15.75) {
		t.Errorf("expected 15 points and not 15.75 to be the default height")
	}
	// Excel keeps the rows of a sheet of a whole number of pixels, up to
	// the 20 pixels of Calibri of 11 points
	for _, test := range []struct {
		ht   float64
		want bool
	}{{15, true}, {12.75, true}, {11.25, true}, {13.2, false}, {14.5, false}, {15.75, false}} {
		if got := e.KeepsRows(test.ht); got != test.want {
			t.Errorf("expected KeepsRows(%v) to be %v", test.ht, test.want)
		}
	}
	styles := []Style{
		DefaultStyle,
		{Font: Font{Family: "Calibri", Size: 11}, Wrap: true},
	}
	sh := &Sheet{
		DefaultColWidth: 48,
		Rows: []Row{
			{Index: 0, Height: e.printed(40), Fit: true, Cells: []Cell{{Col: 0, Text: "a"}}},
			{Index: 1, Height: e.printed(20), Fit: true, Cells: []Cell{{Col: 0, Text: "one\ntwo\nthree", Style: 1}}},
		},
	}
	e.Grow(sh, styles)
	for i, want := range []float64{e.printed(40), e.printed(60)} {
		if got := sh.Rows[i].Height; got != want {
			t.Errorf("row %d: expected %v, got: %v", i, want, got)
		}
	}
}

func TestPGothicWidths(t *testing.T) {
	// Windows draws MS PGothic of 15 pixels per em with its bitmaps, and a
	// kana takes its advance rounded up to a pixel
	width := pixelWidthFunc("ＭＳ Ｐゴシック", false)
	for _, test := range []struct {
		text string
		want float64
	}{
		// 0.941 em
		{"あ", 15},
		// 0.734 em
		{"ッ", 12},
		// 0.872 em, the average of the kana
		{"ぁ", 14},
		// the ideographic full stop, 0.664 em
		{"。", 10},
	} {
		if got := width(test.text, 15); got != test.want {
			t.Errorf("%q: expected %v pixels, got: %v", test.text, test.want, got)
		}
	}
	// the other fonts keep the advances of runeUnits
	if got, want := pixelWidthFunc("Calibri", false)("あ", 15), math.Round(float64(runeUnits(&calibriWidths, 'あ'))*15/2048); got != want {
		t.Errorf("expected %v pixels in Calibri, got: %v", want, got)
	}
	if got := DigitOf(Font{Family: "MS PGothic", Size: 11}, 11).Pixels; got != 8 {
		t.Errorf("expected a digit of 8 pixels in MS PGothic, got: %v", got)
	}
}

func TestWrappedLines(t *testing.T) {
	for _, test := range []struct {
		text  string
		width float64
		want  int
	}{
		{"", 100, 1},
		{"a b", 0, 1},
		{"a\nb", 100, 2},
		// "aaa bbb" is 35.63 points wide in Calibri of 11 points
		{"aaa bbb", 40, 1},
		{"aaa bbb", 30, 2},
		// a word of 47.18 points in lines of 20 points
		{"wwwwww", 20, 3},
		// the spaces at the end of a line hang past the width
		{"aaa bbb ", 35.7, 1},
		{"aaa  bbb", 30, 2},
	} {
		if got := wrappedLines(test.text, 11, test.width, TextWidth); got != test.want {
			t.Errorf("%q in %v points: expected %d lines, got: %d", test.text, test.width, test.want, got)
		}
	}
}

// TestFitColumnStyles checks that a row of a small font is lower than the
// default height only when the styles of all the columns have small fonts,
// as in the sheet "Banded rows" of
// poi/xlsx/conditional-formatting-samples.xlsx.
func TestFitColumnStyles(t *testing.T) {
	e := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
	styles := []Style{DefaultStyle, {Font: Font{Family: "Calibri", Size: 8}}}
	for _, test := range []struct {
		cols   []Col
		height float64
		want   float64
	}{
		{nil, 0, e.printed(20)},
		{[]Col{{Min: 0, Max: 9, Style: 1}}, 0, e.printed(20)},
		{[]Col{{Min: 0, Max: 9, Style: 1}, {Min: 10, Max: MaxCols - 1, Style: 1}}, 0, e.printed(15)},
		// a row with a height in the file that is close to its cells
		// keeps it, as the row 3 of the second sheet of
		// poi/xls/19599-2.xls
		{nil, e.printed(15), e.printed(15)},
	} {
		sh := &Sheet{
			DefaultColWidth: 48,
			Cols:            test.cols,
			Rows:            []Row{{Index: 0, Fit: true, Height: test.height, Cells: []Cell{{Col: 0, Text: "a", Style: 1}}}},
		}
		e.Fit(sh, styles)
		if got := sh.Rows[0].Height; got != test.want {
			t.Errorf("%v %v: expected %v, got: %v", test.cols, test.height, test.want, got)
		}
	}
}

func TestFitPixels(t *testing.T) {
	// Excel wraps on the screen: a column of 148.25 points of Arial of 10
	// points is 188 pixels, and "Total Revenue / Total Assets CmB" in
	// Arial of 9 points is 185 pixels at 12 pixels per em, as in
	// poi/xls/42464-exp-ptg-ok.xls. The text takes 2 lines, although its
	// 138 points fit in the 145.25 points of the column without the
	// padding.
	e := NewExcelRows(nil, Font{Family: "Arial", Size: 10})
	styles := []Style{
		DefaultStyle,
		{Font: Font{Family: "Arial", Size: 9}, Wrap: true},
	}
	sh := &Sheet{
		DefaultColWidth: 148.25,
		Rows: []Row{
			{Index: 0, Fit: true, Cells: []Cell{{Col: 0, Text: "Total Revenue / Total Assets CmB", Style: 1}}},
			{Index: 1, Fit: true, Cells: []Cell{{Col: 0, Text: "Total Revenue / Total Assets", Style: 1}}},
		},
	}
	e.Fit(sh, styles)
	line := float64(e.metrics(Font{Family: "Arial", Size: 9}).screen)
	// one line of Arial of 9 points is lower than a line of the default
	// font, which the row keeps
	def := float64(e.metrics(Font{Family: "Arial", Size: 10}).screen)
	for i, want := range []float64{e.printed(2 * line), e.printed(def)} {
		if got := sh.Rows[i].Height; got != want {
			t.Errorf("row %d: expected %v, got: %v", i, want, got)
		}
	}
}

func TestMeasuredFonts(t *testing.T) {
	// the exports of Excel give P of the default fonts of old workbooks
	for _, test := range []struct {
		font Font
		want float64
	}{
		{Font{Family: "Courier", Size: 9.5}, 98},
		{Font{Family: "MS Sans Serif", Size: 10}, 103},
		{Font{Family: "宋体", Size: 12}, 122},
	} {
		if got := NewExcelRows(nil, test.font).Default(); math.Abs(got-test.want*72/600) > 1e-9 {
			t.Errorf("%v: expected the default height of %v dots, got: %v points", test.font, test.want, got)
		}
	}
	// Excel fits a row of Arial of 8 points to 15 pixels, as
	// poi/xls/57925.xls prints
	e := NewExcelRows(nil, Font{Family: "Arial", Size: 10})
	if got := e.Line(Font{Family: "Arial", Size: 8}); math.Abs(got-e.printed(15)) > 1e-9 {
		t.Errorf("expected a line of Arial of 8 points of 15 pixels, got: %v points", got)
	}
	// Excel fits a row of bold Century Gothic of 10 points to 17 pixels,
	// and a row of the regular face to 18, as c112-fonts.xlsx of round 21
	// of the review shows. A bold face that the map does not hold takes
	// the measures of the regular face.
	for _, test := range []struct {
		font Font
		want float64
	}{
		{Font{Family: "Century Gothic", Size: 10, Bold: true}, 17},
		{Font{Family: "Century Gothic", Size: 10}, 18},
		{Font{Family: "Century Gothic", Size: 11, Bold: true}, 19},
		{Font{Family: "Verdana", Size: 11, Bold: true}, 19},
	} {
		if got := e.Line(test.font); math.Abs(got-e.printed(test.want)) > 1e-9 {
			t.Errorf("%v: expected a line of %v pixels, got: %v points", test.font, test.want, got)
		}
	}
}

// TestGDIWidths checks that a bold digit of Calibri of 11 points is 7
// pixels wide, as GDI gives it to Excel, so that "2005" in the column B of
// the sheet Quarters of poi/xls/conditional-formatting-samples.xls takes
// one line.
func TestGDIWidths(t *testing.T) {
	if got := pixelWidthFunc("Calibri", true)("2005", 15); got != 28 {
		t.Errorf("expected 28 pixels, got: %v", got)
	}
	if got := pixelWidthFunc("Calibri", false)("2005", 16); got != 4*math.Round(1038*16/2048.0) {
		t.Errorf("expected the rounded advances at 16 pixels, got: %v", got)
	}
}

// TestStrict checks that Strict grows a row of measured fonts whose height
// in the file is a little lower than the fit, as Excel fits the rows 8 and
// 11 of the sheet "Read Me" of poi/xls/d-star.xls from 58 to 60 pixels,
// and that a row of a font that is not measured or a higher row keeps its
// height.
func TestStrict(t *testing.T) {
	styles := []Style{
		DefaultStyle,
		{Font: Font{Family: "Calibri", Size: 11}, Wrap: true},
		{Font: Font{Family: "Times New Roman", Size: 11}, Wrap: true},
	}
	for _, strict := range []bool{false, true} {
		e := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
		e.Refit, e.Strict = true, strict
		sh := &Sheet{
			DefaultColWidth: 48,
			Rows: []Row{
				{Index: 0, Height: e.printed(58), Fit: true, Cells: []Cell{{Col: 0, Text: "one\ntwo\nthree", Style: 1}}},
				{Index: 1, Height: e.printed(58), Fit: true, Cells: []Cell{{Col: 0, Text: "one\ntwo\nthree", Style: 2}}},
				// a row a little higher than its estimate keeps its height
				{Index: 2, Height: e.printed(62), Fit: true, Cells: []Cell{{Col: 0, Text: "one\ntwo\nthree", Style: 1}}},
			},
		}
		e.Fit(sh, styles)
		first := e.printed(58)
		if strict {
			first = e.printed(60)
		}
		if got := sh.Rows[0].Height; got != first {
			t.Errorf("strict %t: expected the first row %v points high, got: %v", strict, first, got)
		}
		if got := sh.Rows[1].Height; got != e.printed(58) {
			t.Errorf("strict %t: expected the second row %v points high, got: %v", strict, e.printed(58), got)
		}
		if got := sh.Rows[2].Height; got != e.printed(62) {
			t.Errorf("strict %t: expected the third row %v points high, got: %v", strict, e.printed(62), got)
		}
	}
}

// TestRotatedRows checks the heights of the rows of a turned line of
// Calibri of 11 points that Excel 2024 fits, in pixels, as the probe
// c126-rot.xlsx of round 23 of the review gives them.
func TestRotatedRows(t *testing.T) {
	rows := NewExcelRows(nil, Font{Family: "Calibri", Size: 11})
	sh := &Sheet{Name: "Rot"}
	for _, tt := range []struct {
		angle int
		px    float64
	}{
		{1, 22}, {10, 32}, {30, 53}, {45, 64}, {60, 72}, {75, 74}, {89, 71},
		{-10, 33}, {-45, 69}, {-89, 78},
	} {
		text := "Rot ABC " + strconv.Itoa(tt.angle)
		if tt.angle < 0 {
			text = "Rot ABC " + strconv.Itoa(90-tt.angle)
		}
		st := &Style{Font: Font{Family: "Calibri", Size: 11}, Rotation: tt.angle}
		if got := rows.cellPixels(sh, &Cell{Text: text}, st); math.Abs(got-tt.px) > 1 {
			t.Errorf("%d degrees: expected %v pixels, got %v", tt.angle, tt.px, got)
		}
	}
}

func TestIndentStep(t *testing.T) {
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	// the steps that Excel 2024 prints, in dots of 600 dpi
	for _, tt := range []struct {
		font Font
		dots float64
	}{
		{Font{Family: "Arial", Size: 8}, 57},
		{Font{Family: "Arial", Size: 10}, 69},
		{Font{Family: "Calibri", Size: 11}, 63},
		{Font{Family: "Calibri", Size: 16}, 90},
		{Font{Family: "Times New Roman", Size: 12}, 75},
		{Font{Family: "Courier New", Size: 10}, 150},
	} {
		if got := NewExcelRows(db, tt.font).IndentStep() * 600 / 72; math.Abs(got-tt.dots) > 1e-6 {
			t.Errorf("%s %g: step %g dots, want %g", tt.font.Family, tt.font.Size, got, tt.dots)
		}
	}
	if got := NewExcelRows(nil, Font{Family: "Arial", Size: 10}).IndentStep(); got != IndentStep {
		t.Errorf("no fonts: step %g, want %g", got, IndentStep)
	}
	styles := []Style{{Indent: 2 * IndentStep}, {}}
	NewExcelRows(db, Font{Family: "Courier New", Size: 10}).Indents(styles)
	if math.Abs(styles[0].Indent-36) > 1e-6 || styles[1].Indent != 0 {
		t.Errorf("indents %g %g, want 36 0", styles[0].Indent, styles[1].Indent)
	}
}
