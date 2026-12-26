package odf

import (
	"math"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/sheet"
)

// optimalODS is a spreadsheet with rows of optimal height, a print range
// past the end of its table, and annotations that its page style prints.
var optimalODS = fixture.ODSBook{
	Styles: `<style:default-style style:family="table-cell"><style:text-properties style:font-name="Liberation Sans" fo:font-size="10pt"/></style:default-style>`,
	AutoStyles: `<style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="8.5in" fo:page-height="11in" ` +
		`fo:margin-top="0.5in" fo:margin-bottom="0.5in" fo:margin-left="0.5in" fo:margin-right="0.5in" style:print="annotations charts"/>` +
		`<style:header-style/><style:footer-style/></style:page-layout>`,
	MasterStyles: `<style:master-page style:name="Default" style:page-layout-name="pm1">` +
		`<style:header><text:p>Head</text:p></style:header></style:master-page>`,
	ContentStyles: `<style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="0.1in" style:use-optimal-row-height="true"/></style:style>` +
		`<style:style style:name="ro2" style:family="table-row"><style:table-row-properties style:row-height="0.1in" style:use-optimal-row-height="false"/></style:style>` +
		`<style:style style:name="ce1" style:family="table-cell"><style:text-properties fo:font-size="24pt"/></style:style>` +
		`<style:style style:name="ce2" style:family="table-cell"><style:table-cell-properties fo:padding="1.5mm"/><style:text-properties fo:font-size="12pt"/></style:style>` +
		`<style:style style:name="ce3" style:family="table-cell"><style:table-cell-properties fo:wrap-option="wrap"/></style:style>`,
	Body: `<table:table table:name="Rows" table:print-ranges="Rows.A1:Rows.B20">` +
		`<table:table-row table:style-name="ro1"><table:table-cell office:value-type="string"><text:p>small</text:p>` +
		`<office:annotation><dc:creator>Someone</dc:creator><text:p>first line</text:p><text:p>second line</text:p></office:annotation></table:table-cell></table:table-row>` +
		`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce1" office:value-type="string"><text:p>big</text:p></table:table-cell></table:table-row>` +
		`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce2"/><table:table-cell office:value-type="string"><text:p>padded</text:p></table:table-cell></table:table-row>` +
		`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce3" office:value-type="string"><text:p>wraps</text:p></table:table-cell></table:table-row>` +
		`<table:table-row table:style-name="ro2"><table:table-cell table:style-name="ce1" office:value-type="string"><text:p>fixed</text:p></table:table-cell></table:table-row>` +
		`<table:table-row table:style-name="ro1"><table:table-cell office:value-type="string"><text:p>two</text:p><text:p>lines</text:p></table:table-cell>` +
		`<table:table-cell><office:annotation><text:p>on B6</text:p></office:annotation></table:table-cell></table:table-row>` +
		`</table:table>`,
}

func TestSheetOptimalRows(t *testing.T) {
	d := openSheet(t, fixture.ODS(optimalODS), ivy.Config{})
	wb, err := d.odsWorkbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sh := wb.Sheets[0]
	// the heights that LibreOffice 26.8 gives these rows are 12.82, 29.14,
	// 21.48, the wrapped row as the file has it, the fixed row, and 23.84
	want := []float64{12.8, 29.1, 21.48, 7.2, 7.2, 24}
	if len(sh.Rows) != len(want) {
		t.Fatalf("expected %d rows, got: %d", len(want), len(sh.Rows))
	}
	for i, r := range sh.Rows {
		if math.Abs(r.Height-want[i]) > 0.1 {
			t.Errorf("row %d: expected a height of %g, got: %g", i+1, want[i], r.Height)
		}
	}
	// the print range ends at the last row of the table
	if want := []sheet.Range{{Row0: 0, Col0: 0, Row1: 5, Col1: 1}}; len(sh.PrintAreas) != 1 || sh.PrintAreas[0] != want[0] {
		t.Errorf("expected the print areas %v, got: %v", want, sh.PrintAreas)
	}
	if !sh.Page.CommentsAtEnd {
		t.Fatal("expected the comments at the end")
	}
	wantComments := []sheet.Comment{{Row: 0, Col: 0, Text: "first line\nsecond line"}, {Row: 5, Col: 1, Text: "on B6"}}
	if len(sh.Comments) != len(wantComments) {
		t.Fatalf("expected the comments %v, got: %v", wantComments, sh.Comments)
	}
	for i, c := range sh.Comments {
		if c != wantComments[i] {
			t.Errorf("comment %d: expected %v, got: %v", i, wantComments[i], c)
		}
	}
	doc := sheetDocs(t, d)[0]
	for _, s := range []string{
		"@page notes{margin:36pt 36pt 36pt 36pt;@top-left{content:none}",
		"div.cn{page:notes;break-before:page;",
		`<div class="cn"`,
		"<p><span>A1:</span>first line\nsecond line</p><p><span>B6:</span>on B6</p></div>",
	} {
		if !strings.Contains(doc, s) {
			t.Errorf("expected %q in the document", s)
		}
	}
}

func TestSheetNoAnnotations(t *testing.T) {
	// a page style that does not print the annotations lists none
	book := optimalODS
	book.AutoStyles = strings.Replace(book.AutoStyles, `style:print="annotations charts"`, `style:print="charts"`, 1)
	d := openSheet(t, fixture.ODS(book), ivy.Config{})
	wb, err := d.odsWorkbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sh := wb.Sheets[0]; sh.Page.CommentsAtEnd || len(sh.Comments) != 0 {
		t.Errorf("expected no comments, got: %v", sh.Comments)
	}
	if doc := sheetDocs(t, d)[0]; strings.Contains(doc, `<div class="cn"`) {
		t.Error("expected no list of the comments")
	}
}
