package sheet

import (
	"regexp"
	"strings"
	"testing"
)

// TestRightToLeft checks that a sheet from right to left prints its column
// A at the right of the page, as Excel prints
// libreoffice/xls/forum-mso-en4-368528.xls: the table goes from right to
// left, a text of Hebrew of the alignment General goes to the right as a
// number does, a text of Latin letters stays at the left, and the left
// border of a cell is at its right.
func TestRightToLeft(t *testing.T) {
	left := Style{Borders: [4]Border{3: {Width: 1, Line: "solid"}}}
	sh := &Sheet{
		Name: "RTL", DefaultColWidth: 48, DefaultRowHeight: 15, Page: DefaultPage, RightToLeft: true,
		Rows: []Row{{Index: 0, Cells: []Cell{
			{Col: 0, Text: "abc"},
			{Col: 1, Text: "שלום"},
			{Col: 2, Text: "5", Kind: KindNumber},
			{Col: 3, Text: "x", Style: 1},
		}}},
	}
	wb := &Workbook{Sheets: []*Sheet{sh}, Styles: []Style{{}, left}, Excel: true}
	src, err := wb.Source(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := document(t, src, 0)
	if !regexp.MustCompile(`table\.sh\{[^}]*direction:rtl;margin-left:auto`).MatchString(doc) {
		t.Errorf("expected a table from right to left at the right margin:\n%s", doc)
	}
	if !regexp.MustCompile(`td\{[^}]*direction:ltr`).MatchString(doc) {
		t.Errorf("expected the cells to keep the order of their text:\n%s", doc)
	}
	for _, want := range []string{`<td class="n( c)?">שלום`, `<td class="n( c)?">5`} {
		if !regexp.MustCompile(want).MatchString(doc) {
			t.Errorf("expected %q in the document:\n%s", want, doc)
		}
	}
	if !regexp.MustCompile(`<td( class="c")?>abc`).MatchString(doc) {
		t.Errorf("expected the text of Latin letters at the left of its cell:\n%s", doc)
	}
	rule := regexp.MustCompile(`td\.s1\{[^}]*\}`).FindString(doc)
	if !strings.Contains(rule, "border-right:") || strings.Contains(rule, "border-left:") {
		t.Errorf("expected the left border at the right of the cell, got: %s", rule)
	}
	// the styles of the workbook stay as they are
	if wb.Styles[1].Borders[3].Width != 1 || wb.Styles[1].Borders[1].Width != 0 {
		t.Errorf("expected the styles of the workbook unchanged, got: %+v", wb.Styles[1].Borders)
	}
}
