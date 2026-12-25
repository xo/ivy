package xlsx

import (
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/sheet"
)

// pivotBook returns a workbook of one sheet with a pivot table of A3:B7
// in outline form, of two row fields, with a page field in A1:B1. Row 4
// is an item of the first field, rows 5 and 6 are items of the second
// field and row 7 holds the grand totals. style is the name of its pivot
// table style.
func pivotBook(t *testing.T, style string) *sheet.Workbook {
	t.Helper()
	pivot := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="P" cacheId="0" outline="1">` +
		`<location ref="A3:B7" firstHeaderRow="1" firstDataRow="1" firstDataCol="1" rowPageCount="1" colPageCount="1"/>` +
		`<rowFields count="2"><field x="0"/><field x="1"/></rowFields>` +
		`<rowItems count="4"><i><x/></i><i r="1"><x/></i><i r="1"><x v="1"/></i><i t="grand"><x/></i></rowItems>` +
		`<colItems count="1"><i/></colItems><pageFields count="1"><pageField fld="2" hier="-1"/></pageFields>` +
		`<pivotTableStyleInfo name="` + style + `" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="0" showLastColumn="1"/></pivotTableDefinition>`
	cell := func(ref, text string) string {
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + text + `</t></is></c>`
	}
	book := fixture.XLSXBook{
		Sheets: []fixture.XLSXSheet{{
			Name: "Pivot",
			Body: `<sheetData>` +
				`<row r="1">` + cell("A1", "Page") + cell("B1", "(All)") + `</row>` +
				`<row r="3">` + cell("A3", "Labels") + cell("B3", "Sum") + `</row>` +
				`<row r="4">` + cell("A4", "x") + `<c r="B4"><v>3</v></c></row>` +
				`<row r="5">` + cell("A5", "y") + `<c r="B5"><v>1</v></c><c r="C5"><v>9</v></c></row>` +
				`<row r="6">` + cell("A6", "z") + `<c r="B6"><v>2</v></c></row>` +
				`<row r="7">` + cell("A7", "Total") + `<c r="B7"><v>3</v></c></row>` +
				`</sheetData>`,
			Rels: `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable" Target="../pivotTables/pivotTable1.xml"/>`,
		}},
		Extra: []fixture.Entry{{Name: "xl/pivotTables/pivotTable1.xml", Data: []byte(pivot)}},
	}
	d := open(t, fixture.XLSX(book), ivy.Config{})
	wb, err := d.workbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

// TestPivotStyle checks that the cells of a pivot table take the formats
// of PivotStyleLight16, as Excel prints the pivot tables of
// poi/xlsx/pivot-table.xlsx: a light fill and a line below the page field
// and the header row, a bold item of the first field with a line below
// it, and bold grand totals on a light fill with a line above them. The
// other cells keep their style.
func TestPivotStyle(t *testing.T) {
	wb := pivotBook(t, "PivotStyleLight16")
	accent1 := rgb(0x4472c4)
	light, line := sheet.Tint(accent1, 0.8), sheet.Tint(accent1, 0.4)
	tests := []struct {
		r, c        int
		bold, fill  bool
		top, bottom bool
	}{
		{0, 0, false, true, false, true},
		{0, 1, false, true, false, true},
		{2, 0, true, true, false, true},
		{2, 1, true, true, false, true},
		{3, 0, true, false, false, true},
		{3, 1, true, false, false, true},
		{4, 0, false, false, false, false},
		{5, 1, false, false, false, false},
		{6, 0, true, true, true, false},
		{6, 1, true, true, true, false},
	}
	for _, test := range tests {
		st, ok := cellStyle(wb, test.r, test.c)
		if !ok {
			t.Errorf("cell %d,%d: expected a cell", test.r, test.c)
			continue
		}
		if st.Font.Bold != test.bold {
			t.Errorf("cell %d,%d: expected bold %t, got: %t", test.r, test.c, test.bold, st.Font.Bold)
		}
		if fill := st.Fill.A != 0; fill != test.fill || (fill && !near(st.Fill, light)) {
			t.Errorf("cell %d,%d: expected fill %t, got: %v", test.r, test.c, test.fill, st.Fill)
		}
		for k, want := range map[int]bool{0: test.top, 2: test.bottom} {
			b := st.Borders[k]
			if (b.Width > 0) != want || (want && !near(b.Color, line)) {
				t.Errorf("cell %d,%d: expected side %d %t, got: %+v", test.r, test.c, k, want, b)
			}
		}
	}
	if st, _ := cellStyle(wb, 4, 2); st.Fill.A != 0 || st.Font.Bold {
		t.Errorf("expected no format outside the pivot table, got: %+v", st)
	}
}

// TestPivotStyleClear checks that a side without a style of a pivot table
// style removes the line that an earlier area gives: PivotStyleMedium21
// draws lines between the columns of the whole table, and none in the
// header row.
func TestPivotStyleClear(t *testing.T) {
	wb := pivotBook(t, "PivotStyleMedium21")
	head, _ := cellStyle(wb, 2, 0)
	body, _ := cellStyle(wb, 4, 0)
	if head.Borders[1].Width != 0 || head.Borders[3].Width != 0 {
		t.Errorf("expected no lines between the columns of the header, got: %+v", head.Borders)
	}
	if body.Borders[1].Width == 0 || body.Borders[3].Width == 0 {
		t.Errorf("expected lines between the columns of the body, got: %+v", body.Borders)
	}
}

// TestPivotNoStyle checks that a pivot table without a style name, or with
// a name that the workbook does not define, keeps the styles of its cells.
func TestPivotNoStyle(t *testing.T) {
	for _, style := range []string{"", "Unknown"} {
		wb := pivotBook(t, style)
		for r := range 7 {
			if st, ok := cellStyle(wb, r, 0); ok && (st.Font.Bold || st.Fill.A != 0) {
				t.Errorf("style %q, row %d: expected the style of the cell, got: %+v", style, r, st)
			}
		}
	}
}
