package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file check the two properties of the layout of D82.

// TestPageAlign checks that w:vAlign of a section gives its pages
// -ivy-page-align, and that "both" spreads the paragraphs of a page.
func TestPageAlign(t *testing.T) {
	for _, tt := range []struct {
		val, want string
	}{
		{"top", ""},
		{"center", "-ivy-page-align: center;"},
		{"both", "-ivy-page-align: justify;"},
		{"bottom", "-ivy-page-align: bottom;"},
	} {
		t.Run(tt.val, func(t *testing.T) {
			body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:vAlign w:val="` + tt.val + `"/></w:sectPr>`
			_, sheet := convertHTML(t, fixture.DOCX(body))
			if tt.want == "" {
				if strings.Contains(sheet, "-ivy-page-align") {
					t.Errorf("expected no vertical alignment:\n%s", sheet)
				}
				return
			}
			if !strings.Contains(sheet, tt.want) {
				t.Errorf("expected %q in the style sheet:\n%s", tt.want, sheet)
			}
		})
	}
}

// TestTextStroke checks that w14:textOutline with a fill strokes the glyphs
// of a run over their fill, in its width and its color, and that a line of
// w14:noFill, as Word writes for most runs, draws nothing.
func TestTextStroke(t *testing.T) {
	const w14 = `xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"`
	run := func(outline string) string {
		return `<w:p><w:r><w:rPr>` + outline + `</w:rPr><w:t>Text</w:t></w:r></w:p>`
	}
	for _, tt := range []struct {
		name, outline, want string
	}{
		{"solid", `<w14:textOutline ` + w14 + ` w14:w="25400"><w14:solidFill><w14:srgbClr w14:val="FF0000"/></w14:solidFill></w14:textOutline>`,
			"-ivy-text-stroke: 2pt rgba(255,0,0,1.000)"},
		{"thin", `<w14:textOutline ` + w14 + ` w14:w="0"><w14:solidFill><w14:srgbClr w14:val="0000FF"/></w14:solidFill></w14:textOutline>`,
			"-ivy-text-stroke: 0.25pt rgba(0,0,255,1.000)"},
		{"no fill", `<w14:textOutline ` + w14 + ` w14:w="9525"><w14:noFill/></w14:textOutline>`, ""},
		{"none", ``, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(run(tt.outline)))
			if tt.want == "" {
				if strings.Contains(html, "-ivy-text-stroke: 0") || strings.Contains(html, "-ivy-text-stroke: 1") ||
					strings.Contains(html, "-ivy-text-stroke: 2") {
					t.Errorf("expected no stroke:\n%s", html)
				}
				return
			}
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q:\n%s", tt.want, html)
			}
		})
	}
}
