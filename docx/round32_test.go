package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestNoStylesDefaults checks that the text of a document without
// styles.xml takes the defaults of Word 2024: Aptos at 12 points, 8 points
// after a paragraph and lines of 1.16, as the c190 probe of round 32 shows.
func TestNoStylesDefaults(t *testing.T) {
	body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, fixture.NoStyles))
	for _, want := range []string{`font-family: &quot;Aptos&quot;`, "font-size: 12pt", "margin-bottom: 8pt", "-ivy-line-multiple: 1.16"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q without styles.xml:\n%s", want, html)
		}
	}
	html, _ = convertHTML(t, fixture.DOCX(body))
	if strings.Contains(html, "Aptos") || !strings.Contains(html, "font-size: 10pt") {
		t.Errorf("expected the defaults of WordprocessingML with an empty styles.xml:\n%s", html)
	}
}

// TestPlaceBelowSpacingAfter checks that a shape at a place from its
// paragraph takes the place from the end of the spacing after the
// paragraph before it, as the c190 probes of round 32 show: with 3 points
// after the paragraph before and 12 points before the paragraph, the shape
// starts 9 points above the lines of its paragraph.
func TestPlaceBelowSpacingAfter(t *testing.T) {
	rect := `<w:r><w:pict><v:rect style="position:absolute;margin-left:200pt;margin-top:0;width:100pt;height:30pt;z-index:1" fillcolor="black" stroked="f"><w10:wrap xmlns:w10="urn:schemas-microsoft-com:office:word" type="square"/></v:rect></w:pict></w:r>`
	for _, tt := range []struct {
		after string
		want  string
	}{
		{"0", "-ivy-float-position: block -12pt"},
		{"60", "-ivy-float-position: block -9pt"},
		{"240", "margin-top: 0"},
	} {
		body := `<w:p><w:pPr><w:spacing w:after="` + tt.after + `"/></w:pPr><w:r><w:t>Before</w:t></w:r></w:p>` +
			`<w:p><w:pPr><w:spacing w:before="240"/></w:pPr>` + rect + `<w:r><w:t>Anchor</w:t></w:r></w:p>`
		html, _ := convertHTML(t, fixture.DOCX(body))
		if tt.want == "margin-top: 0" {
			if strings.Contains(html, "-ivy-float-position") {
				t.Errorf("after %s: expected the shape at the lines of its paragraph:\n%s", tt.after, html)
			}
			continue
		}
		if !strings.Contains(html, tt.want) {
			t.Errorf("after %s: expected %q:\n%s", tt.after, tt.want, html)
		}
	}
}

// TestBottomBorderInMargin checks that the bottom border of a cell above a
// cell without a top border is in the bottom margin of the cell, and that
// the bottom border of the last row and a border between the rows are not.
func TestBottomBorderInMargin(t *testing.T) {
	row := func(tc string) string {
		return `<w:tr><w:tc><w:tcPr><w:tcBorders>` + tc + `</w:tcBorders></w:tcPr><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr>`
	}
	table := func(tbl, tc string) string {
		return `<w:tbl><w:tblPr><w:tblCellMar><w:top w:w="55" w:type="dxa"/><w:bottom w:w="55" w:type="dxa"/></w:tblCellMar><w:tblBorders>` + tbl +
			`</w:tblBorders></w:tblPr><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid>` + row(tc) + row(tc) + `</w:tbl>`
	}
	bottom := `<w:bottom w:val="single" w:sz="4"/>`
	html, _ := convertHTML(t, fixture.DOCX(table("", bottom)))
	rows := strings.Split(html, "<tr")
	if len(rows) != 3 || !strings.Contains(rows[1], "padding-bottom: 2.25pt") || !strings.Contains(rows[2], "padding-bottom: 2.75pt") {
		t.Errorf("expected the bottom border in the margin of the first row only:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(table(`<w:insideH w:val="single" w:sz="4"/>`, bottom)))
	if strings.Contains(html, "padding-bottom: 2.25pt") {
		t.Errorf("expected the border between the rows outside the margin:\n%s", html)
	}
}
