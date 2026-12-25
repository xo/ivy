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

// shiftOf returns the shift of the text of the cells of doc, in the order
// of the cells.
func shiftOf(t *testing.T, doc string) []float64 {
	t.Helper()
	ms := regexp.MustCompile(`<span class="t" style="top:(-?[0-9.]+)pt`).FindAllStringSubmatch(doc, -1)
	out := make([]float64, 0, len(ms))
	for _, m := range ms {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// TestTextShiftLow checks the baseline of a text at the bottom of a row too
// low for the box of Excel: Arial of 10 points in rows of 12.24 points
// under the default font Calibri of 11 points, as in
// poi/xls/mr-extra-lines.xls. Excel puts the box at the top of the cell,
// which is lower than the bottom rule puts it. A text of a font that
// shrinks to fit its cell, and a line of a fixed height, also take a
// shift.
func TestTextShiftLow(t *testing.T) {
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	rows := NewExcelRows(db, Font{Family: "Calibri", Size: 11})
	wb := &Workbook{Excel: true, Styles: []Style{
		{Font: Font{Family: "Calibri", Size: 11}},
		{Font: Font{Family: "Arial", Size: 10}},
		{Font: Font{Family: "Arial", Size: 10}, Shrink: true},
	}}
	sh := &Sheet{
		Name: "Low", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage,
		FixedRows: true, Lines: rows, RowScale: rows.Scale(),
		Rows: []Row{
			{Index: 0, Height: 12.24, Cells: []Cell{{Col: 0, Text: "low", Style: 1}}},
			{Index: 1, Height: 30, Cells: []Cell{{Col: 0, Text: "high", Style: 1}}},
			{Index: 2, Height: 30, Cells: []Cell{{Col: 0, Text: "a text that shrinks to fit", Style: 2}}},
		},
	}
	wb.Sheets = []*Sheet{sh}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	got := shiftOf(t, doc)
	if len(got) != 3 {
		t.Fatalf("expected 3 shifts, got %v:\n%s", got, doc)
	}
	// the high row takes the box of Calibri under the baseline, and the
	// low row the box of Arial from the top of the cell
	if !(got[0] > got[1]) {
		t.Errorf("expected the text of the low row lower than the rule of the bottom, got %v", got)
	}
	if !strings.Contains(doc, "font-size:") {
		t.Errorf("expected a font that shrinks:\n%s", doc)
	}
}

func TestVDMXRecord(t *testing.T) {
	b := []byte{
		0, 1, 0, 1, 0, 1,
		1, 1, 1, 1,
		0, 12,
		0, 2, 12, 13,
		0, 12, 0, 11, 0xFF, 0xFD,
		0, 13, 0, 12, 0xFF, 0xFC,
	}
	if yMax, yMin, ok := vdmxRecord(b, 13); !ok || yMax != 12 || yMin != -4 {
		t.Errorf("expected 12 and -4 at 13 pixels per em, got: %d, %d, %t", yMax, yMin, ok)
	}
}

// TestShrinkTurned checks that a text turned by 90 degrees shrinks to the
// height of its cell, not to the width of its column, as LibreOffice
// prints the label "1.50% # bag" of libreoffice/ods/landscape-letter-form.ods.
func TestShrinkTurned(t *testing.T) {
	sh := &Sheet{Name: "Turn", DefaultColWidth: 20, DefaultRowHeight: 15, Page: DefaultPage}
	wb := &Workbook{Sheets: []*Sheet{sh}}
	w := newWriter(t.Context(), wb, sh, ivy.Limits{}.WithDefaults())
	w.scale = 1
	cell := &Cell{Text: "1.50% # bag"}
	st := &Style{Font: Font{Size: 10}, Shrink: true}
	if f := w.shrink(cell, st, []int{0}, 80); f == 0 {
		t.Error("expected the text to shrink to its column of 20 points")
	}
	st.Rotation = 90
	if f := w.shrink(cell, st, []int{0}, 80); f != 0 {
		t.Errorf("expected the turned text to fit the height of 80 points, got a font of %g points", f)
	}
}

// TestUpright checks that a text of one line turned by 90 degrees takes
// the width of a line in its cell, goes up from the bottom of its cell,
// and goes to the right with the alignment General in a sheet of Excel, as
// Excel prints the headings of the row 5 of poi/xlsx/47737.xlsx.
func TestUpright(t *testing.T) {
	sh := &Sheet{Name: "Up", DefaultColWidth: 20, DefaultRowHeight: 15, Page: DefaultPage}
	w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
	w.scale = 1
	cell := &Cell{Text: "Heading", Kind: KindText}
	st := &Style{Font: Font{Family: "Arial", Size: 10}, Rotation: 90}
	css := w.rotateCSS(cell, st)
	m := regexp.MustCompile(`^margin-left:-([0-9.]+)pt;margin-right:-([0-9.]+)pt;transform:translateY\(-([0-9.]+)pt\) rotate\(-90deg\)$`).FindStringSubmatch(css)
	if m == nil || m[1] != m[2] || m[1] != m[3] {
		t.Errorf("expected equal margins and a shift up, got: %s", css)
	}
	if got := w.align(cell, st); got != "right" {
		t.Errorf("expected the alignment right, got: %q", got)
	}
	st.VAlign = "center"
	if css := w.rotateCSS(cell, st); !strings.HasSuffix(css, ";transform:rotate(-90deg)") {
		t.Errorf("expected no shift of a centered text, got: %s", css)
	}
	// at 45 degrees, the box of the turned line, which is narrower than
	// the line, moves to the left of the cell, in its middle
	st.Rotation = 45
	if css := w.rotateCSS(cell, st); !regexp.MustCompile(`^transform:translate\(-[0-9.]+pt,0pt\) rotate\(-45deg\)$`).MatchString(css) {
		t.Errorf("expected a shift to the left at 45 degrees, got: %s", css)
	}
	if got := w.align(cell, st); got != "" {
		t.Errorf("expected the alignment General at 45 degrees, got: %q", got)
	}
	// at -45 degrees, the text of the alignment General goes to the right,
	// and the box to the bottom, as the probe c126-rot.xlsx prints
	st.Rotation, st.VAlign = -45, ""
	if got := w.align(cell, st); got != "right" {
		t.Errorf("expected the alignment right at -45 degrees, got: %q", got)
	}
	if css := w.rotateCSS(cell, st); !regexp.MustCompile(`^transform:translate\([0-9.]+pt,-[0-9.]+pt\) rotate\(45deg\)$`).MatchString(css) {
		t.Errorf("expected a shift to the right and up at -45 degrees, got: %s", css)
	}
}

// TestLeadsRTL checks the texts of the alignment General that Excel puts at
// the right of a cell, in a sheet from left to right and in a sheet from
// right to left, as the probes c126-rtl.xlsx of round 23, c135-rtl.xlsx of
// round 24 and c142-at.xlsx of round 25 of the review print them.
func TestLeadsRTL(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		sh := &Sheet{Name: "Sheet", DefaultColWidth: 20, DefaultRowHeight: 15, Page: DefaultPage, RightToLeft: rtl}
		w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
		st := &Style{}
		for text, exp := range map[string]string{
			"שלום עולם":     "right",
			"مرحبا بالعالم": "right",
			"שלום abc":      "right",
			"123 שלום":      "right",
			" שלום":         "right",
			"@שלום":         "right",
			"abc שלום":      "",
			"(שלום)":        "",
			"...שלום":       "",
			"#1 שלום":       "",
			"- مرحبا":       "",
			"abc def":       "",
			"@@שלום":        "right",
			"1@שלום":        "right",
			"?שלום":         "right",
			"{שלום":         "right",
			"§שלום":         "right",
			"\u00a0שלום":    "right",
			"@(שלום":        "",
			"@-שלום":        "",
			"-שלום":         "",
			"'שלום":         "",
			"1.5 שלום":      "",
			"\u200eשלום":    "",
			"@abc":          "",
		} {
			if got := w.align(&Cell{Text: text, Kind: KindText}, st); got != exp {
				t.Errorf("%q, from right to left %t: expected %q, got %q", text, rtl, exp, got)
			}
		}
	}
}

// TestFirstStrongRTL checks that a sheet of another program than Excel puts
// a text of the alignment General at the right of a cell when its first
// letter is of a script from right to left, in both directions of the
// sheet, as LibreOffice prints datasets/csv/country-codes.csv.
func TestFirstStrongRTL(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		sh := &Sheet{Name: "Sheet", DefaultColWidth: 20, DefaultRowHeight: 15, Page: DefaultPage, RightToLeft: rtl}
		w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}}, sh, ivy.Limits{}.WithDefaults())
		st := &Style{}
		for text, exp := range map[string]string{
			"جمهورية السنغال": "right",
			"* دولة فلسطين":   "right",
			"שלום abc":        "right",
			"abc שלום":        "",
			"abc def":         "",
			"123":             "",
		} {
			if got := w.align(&Cell{Text: text, Kind: KindText}, st); got != exp {
				t.Errorf("%q, from right to left %t: expected %q, got %q", text, rtl, exp, got)
			}
		}
		if got := w.align(&Cell{Text: "مرحبا", Kind: KindText}, &Style{HAlign: "left"}); got != "left" {
			t.Errorf("from right to left %t: expected the alignment of the style, got %q", rtl, got)
		}
	}
}

// TestNumberDown checks that a sheet of Excel puts a number of the
// alignment General at -90 degrees at the left of its cell, and at 90
// degrees at the right, as the probe c135-rot.xlsx of round 24 of the
// review prints them.
func TestNumberDown(t *testing.T) {
	wb := &Workbook{Excel: true, Styles: []Style{{}, {Rotation: -90}, {Rotation: 90}}}
	wb.Sheets = []*Sheet{{
		Name: "Rot", DefaultColWidth: 48, DefaultRowHeight: 60, Page: DefaultPage,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: "12345", Kind: KindNumber, Value: 12345, Style: 1},
			{Col: 1, Text: "67890", Kind: KindNumber, Value: 67890, Style: 2},
		}}},
	}}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	for _, test := range []struct {
		class string
		exp   bool
	}{
		{`class="s1 n`, false},
		{`class="s2 n`, true},
	} {
		if got := strings.Contains(doc, test.class); got != test.exp {
			t.Errorf("expected %s in the document %t, got: %t\n%s", test.class, test.exp, got, doc)
		}
	}
}

// TestRowAtScale checks that a row of 109 dots prints as 55 dots at 50%
// and 76 dots at 70%, as Excel prints the rows of 13.5 points of Calibri of
// 11 points.
func TestRowAtScale(t *testing.T) {
	sh := &Sheet{Name: "Scale", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, RowDots: true,
		Rows: []Row{{Index: 0, Height: 109 * 72.0 / printDPI}}}
	w := newWriter(t.Context(), &Workbook{Sheets: []*Sheet{sh}, Excel: true}, sh, ivy.Limits{}.WithDefaults())
	for _, test := range []struct {
		scale float64
		dots  float64
	}{
		{1, 109},
		{0.5, 55},
		{0.7, 76},
	} {
		w.scale = test.scale
		if got := w.rowHeight(&sh.Rows[0]) * test.scale * printDPI / 72; math.Abs(got-test.dots) > 1e-6 {
			t.Errorf("at %g: expected %g dots, got: %g", test.scale, test.dots, got)
		}
	}
}

// TestShrinkMeasured checks that a sheet of Excel shrinks a text to the
// width of its face, at a whole number of dots to the em, with the padding
// of the smaller font.
func TestShrinkMeasured(t *testing.T) {
	if _, err := os.Stat("../../fonts"); err != nil {
		t.Skip("no fonts module")
	}
	db, _ := fontdb.Load(os.DirFS("../../fonts"), false, ivy.Limits{}.WithDefaults(), slog.New(slog.DiscardHandler))
	rows := NewExcelRows(db, Font{Family: "Calibri", Size: 11})
	sh := &Sheet{Name: "Shrink", DefaultColWidth: 52.5, DefaultRowHeight: 15, Page: DefaultPage,
		FixedRows: true, Lines: rows, RowScale: rows.Scale()}
	wb := &Workbook{Sheets: []*Sheet{sh}, Excel: true, Styles: []Style{{Font: Font{Family: "Calibri", Size: 11}}}}
	w := newWriter(t.Context(), wb, sh, ivy.Limits{}.WithDefaults())
	w.scale = 1
	st := &Style{Font: Font{Family: "Calibri", Size: 11}, Shrink: true}
	f := w.shrink(&Cell{Text: "Hxg shrink this long text"}, st, []int{0}, 15)
	if dots := f * printDPI / 72; f <= 4 || f >= 7 || math.Abs(dots-math.Round(dots)) > 1e-6 {
		t.Errorf("expected a font of about 5.3 points at a whole number of dots, got: %g", f)
	}
	if f := w.shrink(&Cell{Text: "Hxg"}, st, []int{0}, 15); f != 0 {
		t.Errorf("expected a short text to keep its font, got: %g", f)
	}
}
