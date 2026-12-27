package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// tabEnd is the end of the number of a list that a tab follows.
const tabEnd = `<span style="line-height: 0">` + "\t" + `</span></span>`

// TestFrameAnchor checks where a frame of w:framePr floats: a frame without
// w:vAnchor at its place from the margin, as in
// libreoffice/docx/tdf112287.docx, and a frame at a place from the text
// below the top of its place in the flow, as in
// libreoffice/docx/tdf124423.docx.
func TestFrameAnchor(t *testing.T) {
	for _, tt := range []struct {
		name, anchor, want string
	}{
		// Without w:vAnchor, y is from the top margin, 72 points below
		// the top of the page.
		{"none", ``, "-ivy-float-position: page 108pt"},
		{"text", ` w:vAnchor="text"`, "-ivy-float-position: line 36pt"},
		{"page", ` w:vAnchor="page"`, "-ivy-float-position: page 36pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:pPr><w:framePr w:w="2880" w:h="720" w:wrap="around"` + tt.anchor + ` w:hAnchor="page" w:x="1440" w:y="720"/></w:pPr>` +
				`<w:r><w:t>Frame</w:t></w:r></w:p><w:p><w:r><w:t>Text</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(body))
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the xhtml:\n%s", tt.want, html)
			}
			if !strings.Contains(html, `<div class="frame" style=`) || !strings.Contains(html, "display: flex; flex-direction: column") {
				t.Errorf("expected a frame whose last paragraph fills its height:\n%s", html)
			}
		})
	}
}

// TestFrameBorderBox checks that two frames of the same borders have a
// box each, and that the box of the last paragraph of a frame holds its
// spacing after, as in libreoffice/docx/tdf124423.docx.
func TestFrameBorderBox(t *testing.T) {
	border := `<w:pBdr><w:top w:val="single" w:sz="6" w:space="1" w:color="auto"/><w:bottom w:val="single" w:sz="6" w:space="1" w:color="auto"/></w:pBdr>`
	frame := func(y string) string {
		return `<w:p><w:pPr><w:framePr w:wrap="around" w:vAnchor="text" w:hAnchor="page" w:x="654" w:y="` + y + `"/>` + border +
			`<w:spacing w:after="160"/></w:pPr></w:p>`
	}
	html, _ := convertHTML(t, fixture.DOCX(frame("69")+frame("1704")+`<w:p/>`))
	if n := strings.Count(html, `<div class="frame"`); n != 2 {
		t.Errorf("expected 2 frames, got %d:\n%s", n, html)
	}
	if !strings.Contains(html, "padding-bottom: 9pt") {
		t.Errorf("expected the spacing after in the box of the border:\n%s", html)
	}
}

// TestSectionBreakColumns checks that the empty paragraph that holds the
// break of a section of one column takes no line before a continuous
// section of two columns, as in Word
// (libreoffice/docx/tdf135343-column-section-break-c15.docx), nor before a
// continuous section of one column, as Word 2024 on the Windows VM shows.
func TestSectionBreakColumns(t *testing.T) {
	sect := func(typ, cols string) string {
		return `<w:sectPr><w:type w:val="` + typ + `"/><w:pgSz w:w="12240" w:h="15840"/>` +
			`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:cols w:num="` + cols + `" w:space="720"/></w:sectPr>`
	}
	for _, tt := range []struct {
		name, cols string
		want       int
	}{
		{"same", "1", 2},
		{"other", "2", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:r><w:t>One</w:t></w:r></w:p><w:p><w:pPr>` + sect("continuous", "1") + `</w:pPr></w:p>` +
				`<w:p><w:r><w:t>Two</w:t></w:r></w:p>` + sect("continuous", tt.cols)
			html, _ := convertHTML(t, fixture.DOCX(body))
			if n := strings.Count(html, "<p "); n != tt.want {
				t.Errorf("expected %d paragraphs, got %d:\n%s", tt.want, n, html)
			}
		})
	}
	// A section of only an empty paragraph keeps its line, as the empty
	// section of page 2 of aspose/docx/rendering.docx.
	body := `<w:p><w:pPr>` + sect("continuous", "1") + `</w:pPr><w:r><w:t>One</w:t></w:r></w:p><w:p><w:pPr>` + sect("continuous", "1") + `</w:pPr></w:p>` +
		`<w:p><w:r><w:t>Two</w:t></w:r></w:p>` + sect("continuous", "1")
	html, _ := convertHTML(t, fixture.DOCX(body))
	if n := strings.Count(html, "<p "); n != 3 {
		t.Errorf("expected 3 paragraphs in a document with an empty section, got %d:\n%s", n, html)
	}
	// The paragraph after a table keeps its line, as in
	// libreoffice/docx/floattable-next-leaf-in-section.docx.
	body = `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>One</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:pPr>` + sect("continuous", "1") + `</w:pPr></w:p><w:p><w:r><w:t>Two</w:t></w:r></w:p>` + sect("continuous", "1")
	html, _ = convertHTML(t, fixture.DOCX(body))
	if n := strings.Count(html, "<p "); n != 3 {
		t.Errorf("expected 3 paragraphs in a document with a table, got %d:\n%s", n, html)
	}
}

// TestNumberFormatsEastAsian checks the number formats of Chinese,
// Japanese and Korean, which wordnum writes.
func TestNumberFormatsEastAsian(t *testing.T) {
	for _, tt := range []struct {
		format string
		n      int
		want   string
	}{
		{"chineseCounting", 12, "十二"},
		{"ideographDigital", 205, "二〇五"},
		{"koreanDigital", 3, "삼"},
		{"decimalEnclosedCircle", 1, "①"},
		{"ideographTraditional", 2, "乙"},
		{"cardinalText", 4, "4"},
	} {
		if got := formatNumber(tt.n, tt.format); got != tt.want {
			t.Errorf("formatNumber(%d, %q) = %q, want %q", tt.n, tt.format, got, tt.want)
		}
	}
}

// TestNoteSeparators checks the separators of the notes: the paragraph of
// the separator takes a line of its font above the notes, with the line of
// the separator 0.6 of that line from its top, as the PDF of Word 2024
// shows. A line of Calibri of 11 points is 13.43 points high. The parts of
// the endnotes on the next pages draw the line across the column, as the
// separator of continuation of Word.
func TestNoteSeparators(t *testing.T) {
	styles := fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>`+
			`<w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`)}
	endnotes := fixture.WordPart{ID: "rIdE", Type: "endnotes", Name: "word/endnotes.xml", Data: fixture.WordXML("w:endnotes",
		`<w:endnote w:type="separator" w:id="-1"><w:p><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:separator/></w:r></w:p></w:endnote>`+
			`<w:endnote w:id="1"><w:p><w:r><w:t>Note</w:t></w:r></w:p></w:endnote>`)}
	body := `<w:p><w:r><w:t>Text</w:t></w:r><w:r><w:endnoteReference w:id="1"/></w:r></w:p>`
	_, sheet := convertHTML(t, fixture.DOCX(body, styles, endnotes))
	for _, want := range []string{
		".endnotes { margin-top: 0; border-top: none; padding-top: 13.43pt; background-position: 0 7.81pt; box-decoration-break: clone; -ivy-later-background-size: 100% 0.5pt }",
		// Without a separator, the footnotes take the default paragraph,
		// whose spacing after is 8 points and whose line is 1.08 lines.
		"@page { @footnote { margin-top: 0; border-top: none; padding-top: 22.49pt; background-position: 0 7.81pt } }",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("expected %q in the style sheets:\n%s", want, sheet)
		}
	}
}

// TestMarkerTab checks that the number of a list ends with a tab of no
// line height, which goes to the hanging indent or to the stop after it,
// as in libreoffice/docx/text-number-list.docx.
func TestMarkerTab(t *testing.T) {
	numbering := fixture.WordPart{ID: "rIdN", Type: "numbering", Name: "word/numbering.xml", Data: fixture.WordXML("w:numbering",
		`<w:abstractNum w:abstractNumId="5"><w:lvl w:ilvl="0"><w:numFmt w:val="ordinal"/><w:lvlText w:val="%1."/>`+
			`<w:pPr><w:ind w:left="480" w:hanging="480"/></w:pPr></w:lvl></w:abstractNum>`+
			`<w:num w:numId="9"><w:abstractNumId w:val="5"/></w:num>`)}
	body := `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="9"/></w:numPr></w:pPr><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, numbering))
	for _, want := range []string{
		"-ivy-tab-stops: 24pt left",
		"1st." + tabEnd + "Text",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	// Before a picture, the number is a box that ends at the stop, as in
	// poi/docx/chartex.docx.
	picture := `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="9"/></w:numPr></w:pPr><w:r><w:drawing>` +
		`<wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="635000" cy="635000"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	html, _ = convertHTML(t, fixture.DOCX(picture, numbering))
	if want := "display: inline-block; min-width: 24pt; text-indent: 0"; !strings.Contains(html, want) || strings.Contains(html, "\t") {
		t.Errorf("expected %q and no tab in the xhtml:\n%s", want, html)
	}
}
