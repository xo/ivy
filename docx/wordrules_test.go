package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file check the rules of the layout of Word of D77.

// TestWordRules checks that the style sheet gives the rules of the layout
// of Word from the settings: the shrink of the spaces of a justified line
// in mode 15 (libreoffice/docx/tdf130088.docx), the justification of a
// line that ends in a break unless w:doNotExpandShiftReturn
// (poi/docx/bug65649.docx), the break after a hyphen before a digit
// (libreoffice/docx/floattable-next-leaf-in-section.docx), and the line
// breaks of Word 97 in mode 11 or with w:useWord97LineBreakRules.
func TestWordRules(t *testing.T) {
	settings := func(compat string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings", `<w:compat>`+compat+`</w:compat>`)}
	}
	mode := func(m string) string {
		return `<w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="` + m + `"/>`
	}
	body := `<w:p><w:pPr><w:jc w:val="both"/></w:pPr><w:r><w:t>Text</w:t><w:br/><w:t>More</w:t></w:r></w:p>`
	for _, tt := range []struct {
		name, compat string
		want, not    []string
	}{
		{"15", mode("15"), []string{"-ivy-space-shrink: 0.0625", "-ivy-break-justify: justify", "-ivy-line-break: word;", "-ivy-trailing-height: none"}, nil},
		{"14", mode("14"), []string{"-ivy-break-justify: justify", "-ivy-line-break: word;", "-ivy-trailing-height: none"}, []string{"-ivy-space-shrink"}},
		{"11", mode("11"), []string{"-ivy-line-break: word97", "-ivy-trailing-height: none"}, []string{"-ivy-space-shrink"}},
		{"none", "", []string{"-ivy-line-break: word;", "-ivy-trailing-height: none"}, []string{"-ivy-space-shrink", "-ivy-page-overflow"}},
		{"word97", mode("15") + `<w:useWord97LineBreakRules/>`, []string{"-ivy-line-break: word97"}, nil},
		{"shift return", mode("15") + `<w:doNotExpandShiftReturn/>`, nil, []string{"-ivy-break-justify"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, sheet := convertHTML(t, fixture.DOCX(body, settings(tt.compat)))
			for _, want := range tt.want {
				if !strings.Contains(sheet, want) {
					t.Errorf("expected %q in the style sheet:\n%s", want, sheet)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(sheet, not) {
					t.Errorf("expected no %q in the style sheet:\n%s", not, sheet)
				}
			}
		})
	}
}

// TestTrailingSpaceFont checks that a run of only spaces or tabs does not
// give a paragraph its font, so that a space of a large font does not make
// the line taller, as in libreoffice/docx/tdf153136.docx, and that a run
// of text does. Word on the VM of the review does the same in the mode of
// Word 2003 (poi/docx/illustrative-cases.docx, D52).
func TestTrailingSpaceFont(t *testing.T) {
	big := `<w:rPr><w:sz w:val="96"/></w:rPr>`
	mode15 := fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings",
		`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat>`)}
	for _, tt := range []struct {
		name, runs string
		mode15     bool
		big        bool
	}{
		{"space", `<w:r>` + big + `<w:t xml:space="preserve"> ` + "\u2003" + `</w:t></w:r>`, true, false},
		{"tab", `<w:r>` + big + `<w:tab/></w:r>`, true, false},
		{"text", `<w:r>` + big + `<w:t xml:space="preserve">Big </w:t></w:r>`, true, true},
		{"no-break space", `<w:r>` + big + `<w:t>` + "\u00a0" + `</w:t></w:r>`, true, true},
		{"space of Word 2003", `<w:r>` + big + `<w:t xml:space="preserve"> </w:t></w:r>`, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var parts []fixture.WordPart
			if tt.mode15 {
				parts = append(parts, mode15)
			}
			html, _ := convertHTML(t, fixture.DOCX(`<w:p>`+tt.runs+`</w:p>`, parts...))
			_, p, _ := strings.Cut(html, "<p ")
			p, _, _ = strings.Cut(p, ">")
			if got := strings.Contains(p, "font-size: 48pt"); got != tt.big {
				t.Errorf("got the font of the run in the paragraph %t, want %t:\n%s", got, tt.big, p)
			}
		})
	}
}

// TestSpacesMarkFont checks that a paragraph of only spaces and tabs takes
// the font of its mark, as an empty paragraph does. Word gives such a
// paragraph of spaces of 24 points and a mark of 8 points the height of the
// mark (D52).
func TestSpacesMarkFont(t *testing.T) {
	big := `<w:rPr><w:sz w:val="48"/></w:rPr>`
	for _, tt := range []struct {
		name, runs string
		want       string
	}{
		{"spaces", `<w:r>` + big + `<w:t xml:space="preserve">  </w:t><w:tab/></w:r>`, "font-size: 8pt"},
		{"empty", ``, "font-size: 8pt"},
		{"text", `<w:r>` + big + `<w:t>Big</w:t></w:r>`, "font-size: 24pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := `<w:p><w:pPr><w:rPr><w:sz w:val="16"/></w:rPr></w:pPr>` + tt.runs + `</w:p>`
			html, _ := convertHTML(t, fixture.DOCX(p))
			_, par, _ := strings.Cut(html, "<p ")
			par, _, _ = strings.Cut(par, ">")
			if !strings.Contains(par, tt.want) {
				t.Errorf("expected %q in the paragraph:\n%s", tt.want, par)
			}
		})
	}
}

// TestExactLineRule checks that a paragraph of lines of the rule "exact"
// keeps their height whatever the size of its runs, and that a paragraph
// of the rule "auto" does not.
func TestExactLineRule(t *testing.T) {
	p := `<w:p><w:pPr><w:spacing w:line="240" w:lineRule="exact"/></w:pPr><w:r><w:t>Small</w:t></w:r><w:r><w:rPr><w:sz w:val="48"/></w:rPr><w:t>Big</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:t>Auto</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(p))
	if strings.Count(html, "-ivy-line-rule: exact") != 1 {
		t.Errorf("expected one paragraph of exact lines:\n%s", html)
	}
}
