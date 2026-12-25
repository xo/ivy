package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestLineNumbers checks that a section gives the numbers of its lines to
// the layout from w:lnNumType, and that a paragraph can leave its lines
// out (D56).
func TestLineNumbers(t *testing.T) {
	for _, tt := range []struct {
		name, lnNumType, want string
	}{
		// w:start is the first number minus 1, and the distance is 0.25
		// inch by default. The numbers have the font of the document.
		{"all", `<w:lnNumType w:countBy="5" w:distance="720" w:start="9" w:restart="newSection"/>`, `-ivy-line-numbers: 36pt 5 10 section; font-size: 10pt`},
		{"default", `<w:lnNumType w:countBy="1"/>`, `-ivy-line-numbers: 18pt 1 1 page`},
		{"continuous", `<w:lnNumType w:countBy="2" w:restart="continuous"/>`, `-ivy-line-numbers: 18pt 2 1 continuous`},
		// Without w:countBy, the lines have no numbers, as in LibreOffice.
		{"no step", `<w:lnNumType w:distance="720"/>`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:r><w:t>Numbered</w:t></w:r></w:p><w:p><w:pPr><w:suppressLineNumbers/></w:pPr><w:r><w:t>Left out</w:t></w:r></w:p>` +
				`<w:sectPr>` + tt.lnNumType + `</w:sectPr>`
			html, _ := convertHTML(t, fixture.DOCX(body))
			if tt.want == "" {
				if strings.Contains(html, "-ivy-line-numbers: 18pt") || strings.Contains(html, "-ivy-line-numbers: 36pt") {
					t.Errorf("expected no numbers, got:\n%s", html)
				}
				return
			}
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q, got:\n%s", tt.want, html)
			}
			if !strings.Contains(html, "-ivy-line-numbers: none") {
				t.Errorf("expected a paragraph without numbers, got:\n%s", html)
			}
		})
	}
}

// TestLineMultiple checks that a paragraph with a multiple line spacing
// puts the extra space below its text, that a single line and a line of
// the rule atLeast put their line gap above their text, and that the
// pages leave out the space before a paragraph at their top (D56).
func TestLineMultiple(t *testing.T) {
	body := `<w:p><w:pPr><w:spacing w:line="360" w:lineRule="auto"/></w:pPr><w:r><w:t>Spaced</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:spacing w:line="360" w:lineRule="exact"/></w:pPr><w:r><w:t>Exact</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Single</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:spacing w:line="120" w:lineRule="atLeast"/></w:pPr><w:r><w:t>Small</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:spacing w:line="720" w:lineRule="atLeast"/></w:pPr><w:r><w:t>Tall</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if n := strings.Count(html, "-ivy-line-multiple: 1.5"); n != 1 {
		t.Errorf("expected the multiple 1.5 once, got %d:\n%s", n, html)
	}
	// A line of the rule atLeast has its extra space above its text,
	// as a single line has its line gap (libreoffice/docx/tdf97090.docx).
	if n := strings.Count(html, "-ivy-line-multiple: 1;"); n != 3 {
		t.Errorf("expected the multiple 1 three times, for the single line, the small line and the tall line, got %d:\n%s", n, html)
	}
	if !strings.Contains(styleSheet, "-ivy-page-top-space: discard") {
		t.Error("expected the style sheet to leave out the space before a paragraph at the top of a page")
	}
}

// TestLineMultipleGrid checks that a single line on a grid of lines has
// its line gap above its text and takes the lines of the grid that its
// tallest run needs, and that the text of a line of a multiple on the grid
// is in the middle of the line, as in Word (the c134 probes of round 24).
func TestLineMultipleGrid(t *testing.T) {
	body := `<w:p><w:r><w:t>Single</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:spacing w:line="480" w:lineRule="auto"/></w:pPr><w:r><w:t>Double</w:t></w:r></w:p>` +
		`<w:sectPr><w:docGrid w:type="lines" w:linePitch="326"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "-ivy-line-grid: 16.3pt; -ivy-line-multiple: 1;") {
		t.Errorf("expected the grid and the multiple 1 for a single line on the grid:\n%s", html)
	}
	if strings.Contains(html, "-ivy-line-multiple: 2") || !strings.Contains(html, "-ivy-line-grid: none") {
		t.Errorf("expected neither the multiple 2 nor the grid for the double line:\n%s", html)
	}
}

// TestLastLine checks that a paragraph of the body with lines of a
// multiple above 1 has 'last', so that its last line on a page can pass the
// bottom of the page by the extra space below its text. Word keeps the
// empty last paragraph of 32 points with a spacing of 1.67 lines on a page
// with 40 points of room, where its single line of 39.06 points fits, and
// moves it with 38 points of room (libreoffice/docx/calendar5.docx). A
// paragraph of a cell does not have 'last'.
func TestLastLine(t *testing.T) {
	body := `<w:p><w:pPr><w:spacing w:line="400" w:lineRule="auto"/></w:pPr><w:r><w:t>Body</w:t></w:r></w:p>` +
		`<w:tbl><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc>` +
		`<w:p><w:pPr><w:spacing w:line="400" w:lineRule="auto"/></w:pPr><w:r><w:t>Cell</w:t></w:r></w:p>` +
		`</w:tc></w:tr></w:tbl>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if n := strings.Count(html, " last"); n != 1 {
		t.Errorf("expected 'last' once, for the paragraph of the body, got %d:\n%s", n, html)
	}
}

// TestMarkLine checks that the line of the mark after a break of a line
// has the font of the mark, and that the lines of text do not count the
// mark, as Word sets them.
func TestMarkLine(t *testing.T) {
	for _, tt := range []struct {
		name, mark, want string
	}{
		{"larger mark", `<w:sz w:val="72"/>`, "<br/><span style=\"font-size: 36pt\">\u200b</span></p>"},
		{"same mark", `<w:sz w:val="24"/>`, "<br/><br/></p>"},
	} {
		html, _ := convertHTML(t, fixture.DOCX(`<w:p><w:pPr><w:rPr>`+tt.mark+`</w:rPr></w:pPr>`+
			`<w:r><w:rPr><w:sz w:val="24"/></w:rPr><w:t>Text</w:t><w:br/></w:r></w:p>`))
		if !strings.Contains(html, tt.want) {
			t.Errorf("%s: expected %q in\n%s", tt.name, tt.want, html)
		}
		if i := strings.Index(html, "Text"); i >= 0 && strings.Contains(html[strings.LastIndex(html[:i], "<p"):i], "font-size: 36pt") {
			t.Errorf("%s: the paragraph has the size of the mark:\n%s", tt.name, html)
		}
	}
}
