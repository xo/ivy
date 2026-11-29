package xlsx

import (
	"strconv"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/sheet"
)

// tableBook returns a workbook of one sheet with a table of A1:C5: a
// header row, three rows of numbers and a total row that holds only A5.
// D2 is outside the table. info is the tableStyleInfo element of the
// table, and styles the styles part.
func tableBook(t *testing.T, styles, info string) *sheet.Workbook {
	t.Helper()
	var rows strings.Builder
	rows.WriteString(`<row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c><c r="B1" t="inlineStr"><is><t>b</t></is></c><c r="C1" t="inlineStr"><is><t>c</t></is></c></row>`)
	for i := 2; i <= 4; i++ {
		n := strconv.Itoa(i)
		rows.WriteString(`<row r="` + n + `"><c r="A` + n + `"><v>1</v></c><c r="B` + n + `"><v>2</v></c><c r="C` + n + `"><v>3</v></c>`)
		if i == 2 {
			rows.WriteString(`<c r="D2"><v>4</v></c>`)
		}
		rows.WriteString(`</row>`)
	}
	rows.WriteString(`<row r="5"><c r="A5" t="inlineStr"><is><t>Total</t></is></c></row>`)
	tbl := `<?xml version="1.0" encoding="UTF-8"?><table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" ref="A1:C5" totalsRowCount="1">` +
		`<tableColumns count="3"><tableColumn id="1" name="a"/><tableColumn id="2" name="b"/><tableColumn id="3" name="c"/></tableColumns>` +
		info + `</table>`
	book := fixture.XLSXBook{
		Styles: styles,
		Sheets: []fixture.XLSXSheet{{
			Name: "Table",
			Body: `<sheetData>` + rows.String() + `</sheetData><tableParts count="1"><tablePart r:id="rId1"/></tableParts>`,
			Rels: `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/>`,
		}},
		Extra: []fixture.Entry{{Name: "xl/tables/table1.xml", Data: []byte(tbl)}},
	}
	d := open(t, fixture.XLSX(book), ivy.Config{})
	wb, err := d.workbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

// cellStyle returns the style of the cell of the row r and the column c
// of the first sheet of wb, and false when the sheet does not hold the
// cell.
func cellStyle(wb *sheet.Workbook, r, c int) (sheet.Style, bool) {
	for _, row := range wb.Sheets[0].Rows {
		if row.Index != r {
			continue
		}
		for _, cell := range row.Cells {
			if cell.Col == c {
				return wb.Styles[cell.Style], true
			}
		}
	}
	return sheet.Style{}, false
}

// tableTestStyles are the styles of a workbook with the table style
// Mine: a red font and lines between the rows of the whole table, an
// italic header row that is not bold, and first column stripes of two
// columns with a green fill.
const tableTestStyles = `<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border/></borders>` +
	`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellXfs>` +
	`<dxfs count="3"><dxf><font><color rgb="FFFF0000"/></font><border><horizontal style="thin"><color rgb="FF0000FF"/></horizontal></border></dxf>` +
	`<dxf><font><b val="0"/><i/></font></dxf>` +
	`<dxf><fill><patternFill patternType="solid"><bgColor rgb="FF00FF00"/></patternFill></fill></dxf></dxfs>` +
	`<tableStyles count="2"><tableStyle name="Mine" pivot="0" count="3"><tableStyleElement type="wholeTable" dxfId="0"/>` +
	`<tableStyleElement type="headerRow" dxfId="1"/><tableStyleElement type="firstColumnStripe" size="2" dxfId="2"/></tableStyle>` +
	`<tableStyle name="TableStyleLight1" pivot="0" count="0"/></tableStyles>`

// TestPresetTableStyle checks that a table takes the formats of the
// built-in style TableStyleMedium9: the header row, the stripes of the
// rows, the total row, the borders between the cells, and the empty cells
// of the total row.
func TestPresetTableStyle(t *testing.T) {
	wb := tableBook(t, "", `<tableStyleInfo name="TableStyleMedium9" showFirstColumn="0" showLastColumn="0" showRowStripes="1" showColumnStripes="0"/>`)
	accent1, white := rgb(0x4472c4), rgb(0xffffff)
	head, _ := cellStyle(wb, 0, 0)
	if head.Fill != accent1 || !head.Font.Bold || head.Font.Color != white {
		t.Errorf("expected a bold white header on accent1, got: %+v", head)
	}
	if b := head.Borders[2]; b.Width != 2.25 || b.Color != white {
		t.Errorf("expected a thick white line under the header, got: %+v", b)
	}
	for r, tint := range map[int]float64{1: 0.6, 2: 0.8, 3: 0.6} {
		st, _ := cellStyle(wb, r, 1)
		if want := sheet.Tint(accent1, tint); !near(st.Fill, want) {
			t.Errorf("row %d: expected the fill %v, got: %v", r+1, want, st.Fill)
		}
		if st.Borders[1].Color != white || st.Borders[3].Color != white {
			t.Errorf("row %d: expected white lines between the columns, got: %+v", r+1, st.Borders)
		}
	}
	first, _ := cellStyle(wb, 1, 0)
	if first.Borders[3].Width != 0 {
		t.Errorf("expected no line at the left of the table, got: %+v", first.Borders[3])
	}
	for c := range 3 {
		st, ok := cellStyle(wb, 4, c)
		if !ok || st.Fill != accent1 || st.Borders[0].Width != 2.25 {
			t.Errorf("column %d: expected a total row on accent1 with a thick line, got: %v %+v", c, ok, st)
		}
	}
	if out, _ := cellStyle(wb, 1, 3); out.Fill.A != 0 {
		t.Errorf("expected no fill outside the table, got: %v", out.Fill)
	}
}

// TestCustomTableStyle checks a table style of styles.xml: the format of a
// cell wins, a header row turns the bold font off, the lines between the
// rows, and stripes of two columns.
func TestCustomTableStyle(t *testing.T) {
	info := `<tableStyleInfo name="Mine" showFirstColumn="0" showLastColumn="0" showRowStripes="0" showColumnStripes="1"/>`
	wb := tableBook(t, tableTestStyles, info)
	head, _ := cellStyle(wb, 0, 0)
	if head.Font.Bold || !head.Font.Italic || head.Font.Color != rgb(0xff0000) {
		t.Errorf("expected a red italic header that is not bold, got: %+v", head.Font)
	}
	green := rgb(0x00ff00)
	for c, want := range []bool{true, true, false} {
		st, _ := cellStyle(wb, 2, c)
		if (st.Fill == green) != want {
			t.Errorf("column %d: expected the green stripe %t, got: %v", c, want, st.Fill)
		}
		if st.Borders[0].Color != rgb(0x0000ff) || st.Borders[2].Color != rgb(0x0000ff) {
			t.Errorf("column %d: expected blue lines between the rows, got: %+v", c, st.Borders)
		}
	}
	// the header row and the total row have no stripes, and the top of the
	// table no line
	if st, _ := cellStyle(wb, 0, 0); st.Fill.A != 0 || st.Borders[0].Width != 0 {
		t.Errorf("expected a header without a stripe and a line at its top, got: %+v", st)
	}
	if st, _ := cellStyle(wb, 4, 0); st.Fill.A != 0 || st.Borders[2].Width != 0 {
		t.Errorf("expected a total row without a stripe and a line at its bottom, got: %+v", st)
	}
}

// TestTableStyleCellWins checks that the bold font and the fill of a cell
// win over its table style, and that a style with a format is added once.
func TestTableStyleCellWins(t *testing.T) {
	def := sheet.Font{Family: "Calibri", Size: 11}
	bold := def
	bold.Bold = true
	b := &book{styles: &styles{cells: []sheet.Style{{Font: def}, {Font: bold}, {Font: def, Fill: rgb(0xffff00)}}}}
	d := sheet.Diff{Bold: sheet.Off, Italic: sheet.On, Fill: rgb(0x00ff00)}
	i := b.tableCellStyle(1, d)
	if f := b.styles.cells[i].Font; !f.Bold || !f.Italic {
		t.Errorf("expected the bold font of the cell, in italic, got: %+v", f)
	}
	if st := b.styles.cells[i]; st.Fill != rgb(0x00ff00) {
		t.Errorf("expected the fill of the table, got: %v", st.Fill)
	}
	j := b.tableCellStyle(2, d)
	if st := b.styles.cells[j]; st.Fill != rgb(0xffff00) {
		t.Errorf("expected the yellow fill of the cell, got: %v", st.Fill)
	}
	if again := b.tableCellStyle(2, d); again != j || len(b.styles.cells) != 5 {
		t.Errorf("expected the style %d once, got: %d of %d styles", j, again, len(b.styles.cells))
	}
}

// TestTableStyleNames checks a table without a style name, whose cells
// keep their styles, and a tableStyle of styles.xml without elements,
// which is the built-in style of its name.
func TestTableStyleNames(t *testing.T) {
	wb := tableBook(t, "", `<tableStyleInfo showRowStripes="1"/>`)
	if _, ok := cellStyle(wb, 4, 1); ok {
		t.Error("expected no cell B5 in a table without a style")
	}
	if st, _ := cellStyle(wb, 0, 0); st.Fill.A != 0 || st.Font.Bold {
		t.Errorf("expected a header without a format, got: %+v", st)
	}
	wb = tableBook(t, tableTestStyles, `<tableStyleInfo name="TableStyleLight1" showRowStripes="1"/>`)
	if st, _ := cellStyle(wb, 0, 0); !st.Font.Bold || st.Borders[2].Width == 0 {
		t.Errorf("expected the bold header of TableStyleLight1 with a line under it, got: %+v", st)
	}
}

func TestStripe(t *testing.T) {
	tests := []struct {
		i, n1, n2  int
		lo, hi     int
		second, ok bool
	}{
		{0, 1, 1, 0, 0, false, true},
		{1, 1, 1, 1, 1, true, true},
		{1, 1, 1, 1, 1, false, false},
		{1, 2, 1, 0, 1, false, true},
		{2, 2, 1, 2, 2, true, true},
		{4, 2, 1, 3, 4, false, true},
	}
	for _, test := range tests {
		lo, hi, ok := stripe(test.i, test.n1, test.n2, test.second)
		if lo != test.lo || hi != test.hi || ok != test.ok {
			t.Errorf("stripe(%d, %d, %d, %t): expected %d, %d, %t, got: %d, %d, %t",
				test.i, test.n1, test.n2, test.second, test.lo, test.hi, test.ok, lo, hi, ok)
		}
	}
}
