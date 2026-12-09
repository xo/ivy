// This file is not a port. It tests the footnotes of the columns of
// -ivy-column-footnotes (D99).

package layout

import (
	"strings"
	"testing"
)

func TestColumnFootnotesValidation(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  Value
	}{
		{"page", String("page")},
		{"column", String("column")},
		{"auto", String("page")},
		{"column column", String("page")},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-column-footnotes: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("column_footnotes")
			}
			return true
		})
		if got != tt.want {
			t.Errorf("-ivy-column-footnotes: %s = %v, want %s", tt.value, got, tt.want)
		}
	}
}

func TestColumnFootnotes(t *testing.T) {
	// The page area is 200px square, with two columns of 100px. Each line
	// is 20px high. The columns balance, so the calls of the footnotes F1
	// and F2 are in the first column, and the call of F3 is in the second
	// column.
	body := func(value string) string {
		return pageFloatStyle + `<style>.fn { float: footnote } ::footnote-call, ::footnote-marker { content: none }</style>` +
			`<div style="columns: 2; column-gap: 0; -ivy-column-footnotes: ` + value + `">` +
			`<p>P1<span class=fn>F1</span></p><p>P2<span class=fn>F2</span></p><p>P3<span class=fn>F3</span></p><p>P4</p></div>`
	}
	for _, tt := range []struct {
		value string
		want  []string
	}{{
		// The footnotes are in the area of the page, at its bottom.
		"page",
		[]string{"00190.00 00050.00 F1", "00210.00 00050.00 F2", "00230.00 00050.00 F3"},
	}, {
		// The footnotes of each column are at the bottom of the column.
		"column",
		[]string{"00210.00 00050.00 F1", "00230.00 00050.00 F2", "00230.00 00150.00 F3"},
	}} {
		t.Run(tt.value, func(t *testing.T) {
			pages, _ := renderPageFloats(t, body(tt.value))
			got := dumpTexts(pages)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("texts =\n%s\nwant %q", got, want)
				}
			}
		})
	}
}
