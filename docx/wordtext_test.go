package docx

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file come from the faults of the text and the pages of
// Word that the review found in the files of the middle range.

// TestLigatures checks that a run has no ligature unless w14:ligatures asks
// for them, as in Word.
func TestLigatures(t *testing.T) {
	body := `<w:p><w:r><w:t>Plain</w:t></w:r>` +
		`<w:r><w:rPr><w14:ligatures xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" w14:val="standardContextual"/></w:rPr><w:t>Liga</w:t></w:r>` +
		`<w:r><w:rPr><w14:ligatures xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" w14:val="all"/>` +
		`<w14:cntxtAlts xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"/></w:rPr><w:t>All</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	for _, want := range []string{
		"font-variant-ligatures: none",
		"font-variant-ligatures: common-ligatures no-historical-ligatures no-discretionary-ligatures no-contextual",
		"font-variant-ligatures: common-ligatures historical-ligatures discretionary-ligatures contextual",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if !strings.Contains(styleSheet, "font-variant-ligatures: none") {
		t.Errorf("expected no ligatures in the style sheet:\n%s", styleSheet)
	}
}

// TestLongWord checks that a word longer than the line breaks at the end of
// the line, as in Word (libreoffice/docx/tdf159032.docx), but not in a
// table (libreoffice/docx/tdf79272-strict-dxa.docx).
func TestLongWord(t *testing.T) {
	body := `<w:p><w:r><w:t>` + strings.Repeat("x", 300) + `</w:t></w:r></w:p>` + letterSection
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// the column of 468 points ends at 540 points
	if box := inkBox(img, image.Rect(545, 0, 612, 792)); !box.Empty() {
		t.Errorf("expected no text right of the column, got %v", box)
	}
	if box := inkBox(img, image.Rect(72, 72, 540, 792)); box.Dy() < 20 {
		t.Errorf("expected the word on several lines, got %v", box)
	}
	if !strings.Contains(styleSheet, "td { overflow-wrap: normal }") {
		t.Errorf("expected no break of a word in a table:\n%s", styleSheet)
	}
}

// TestFixedTableWord checks that a word longer than a cell of a table of a
// fixed layout breaks in the cell, as "Количество" in Word on page 22 of
// poi/docx/bug65649.docx, and that the cells of a table without a fixed
// layout and the cells of a table in such a cell do not break it.
func TestFixedTableWord(t *testing.T) {
	cell := `<w:tc><w:tcPr><w:tcW w:w="1200" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>Количество</w:t></w:r></w:p></w:tc>`
	table := func(layout, inner string) string {
		return `<w:tbl><w:tblPr><w:tblW w:w="2400" w:type="dxa"/>` + layout + `</w:tblPr>` +
			`<w:tblGrid><w:gridCol w:w="1200"/><w:gridCol w:w="1200"/></w:tblGrid><w:tr>` + cell +
			`<w:tc><w:tcPr><w:tcW w:w="1200" w:type="dxa"/></w:tcPr>` + inner + `<w:p/></w:tc></w:tr></w:tbl>`
	}
	nested := table(`<w:tblLayout w:type="fixed"/>`, table("", ""))
	html, _ := convertHTML(t, fixture.DOCX(nested+`<w:p/>`+letterSection))
	if n := strings.Count(html, "overflow-wrap: break-word"); n != 2 {
		t.Errorf("expected 2 cells that break a word, got %d:\n%s", n, html)
	}
	if !strings.Contains(styleSheet, "td p { overflow-wrap: inherit }") {
		t.Errorf("expected the paragraphs of a cell to inherit overflow-wrap:\n%s", styleSheet)
	}
}

// TestDashDotStrokedBorder checks that a border of the style dashDotStroked
// takes its whole width, as in the layout of Word, and is a solid line of
// half the tone, which looks like the thin slanted strokes of Word.
func TestDashDotStrokedBorder(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"dashDotStroked 24 auto 0", "3pt solid rgba(128,128,128,1.000)"},
		{"dashDotStroked 8 FF0000 0", "1pt solid rgba(255,128,128,1.000)"},
	} {
		if got, _ := border(tt.in); got != tt.want {
			t.Errorf("border(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestColumnSpaces checks that the gap of the columns of a section whose
// columns have their own widths is the mean of their own spaces, as on page
// 4 of libreoffice/docx/tdf123163-1.docx, and not the space of w:cols.
func TestColumnSpaces(t *testing.T) {
	section := `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/>` +
		`<w:cols w:num="3" w:space="0" w:equalWidth="0"><w:col w:w="2800" w:space="200"/><w:col w:w="2800" w:space="400"/><w:col w:w="2800" w:space="0"/></w:cols></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(`<w:p><w:r><w:t>Text</w:t></w:r></w:p>`+section))
	if !strings.Contains(html, "columns: 3; column-gap: 15pt") {
		t.Errorf("expected 3 columns with a gap of 15 points:\n%s", html)
	}
}

// TestNumberingStyleIndent checks that the indent of a paragraph style that
// sets a numbering comes before the indent of its level, and the indent of
// the level before the indent of the style that the style is based on
// (libreoffice/docx/tdf164905.docx).
func TestNumberingStyleIndent(t *testing.T) {
	styles := fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:pPr><w:ind w:firstLine="567"/></w:pPr></w:style>`+
			`<w:style w:type="paragraph" w:styleId="Own"><w:basedOn w:val="Normal"/><w:pPr><w:numPr><w:numId w:val="2"/></w:numPr><w:ind w:left="0" w:firstLine="0"/></w:pPr></w:style>`+
			`<w:style w:type="paragraph" w:styleId="Level"><w:basedOn w:val="Normal"/><w:pPr><w:numPr><w:numId w:val="2"/></w:numPr></w:pPr></w:style>`)}
	for _, tt := range []struct {
		name, ppr string
		level     bool
	}{
		{"style", `<w:pStyle w:val="Own"/>`, false},
		{"level", `<w:pStyle w:val="Level"/>`, true},
		{"direct", `<w:pStyle w:val="Own"/><w:numPr><w:numId w:val="2"/></w:numPr>`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:pPr>` + tt.ppr + `</w:pPr><w:r><w:t>Heading</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(body, styles, numberingPart))
			// the level has a left indent of 36 points and a hanging
			// indent of 18, and Normal an indent of the first line
			if got := strings.Contains(html, "margin-left: 36pt") && strings.Contains(html, "text-indent: -18pt"); got != tt.level {
				t.Errorf("expected the indent of the level %t, got %t:\n%s", tt.level, got, html)
			}
			if strings.Contains(html, "text-indent: 28.35pt") {
				t.Errorf("expected no indent of Normal:\n%s", html)
			}
		})
	}
}

// TestEndnoteMark checks that the w:endnoteRef of an endnote writes its
// mark in the format of its run, that the separator of the endnotes is 144
// points long, as in Word (aspose/docx/rendering.docx), and that the
// endnotes are on the pages of the last section.
func TestEndnoteMark(t *testing.T) {
	notes := fixture.WordPart{ID: "rIdE", Type: "endnotes", Name: "word/endnotes.xml", Data: fixture.WordXML("w:endnotes",
		`<w:endnote w:id="1"><w:p><w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:endnoteRef/></w:r><w:r><w:t xml:space="preserve"> The note.</w:t></w:r></w:p></w:endnote>`)}
	body := `<w:p><w:r><w:t>Text</w:t></w:r><w:r><w:endnoteReference w:id="1"/></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, notes))
	if !strings.Contains(html, `<div class="endnotes" style="page: s1">`) {
		t.Errorf("expected the endnotes on the pages of the last section:\n%s", html)
	}
	_, note, ok := strings.Cut(html, `<div class="endnote">`)
	if !ok {
		t.Fatalf("expected the endnote in the xhtml:\n%s", html)
	}
	if !strings.Contains(note, `vertical-align: super`) || !strings.Contains(note, `>i</span>`) || strings.Contains(note, "float") {
		t.Errorf("expected the mark i of the run in the endnote, got %s", note)
	}
	if !strings.Contains(styleSheet, "background-size: 144pt 0.5pt; padding-top: 6pt") {
		t.Errorf("expected a separator of 144 points for the endnotes:\n%s", styleSheet)
	}
}

// TestBidiThemeFont checks that the font minorBidi of a theme without a:cs
// takes the font of the script of the language w:bidi
// (libreoffice/docx/endnote-cont-separator.docx).
func TestBidiThemeFont(t *testing.T) {
	theme := fixture.WordPart{ID: "rIdT", Type: "theme", Name: "word/theme/theme1.xml", Data: []byte(`<?xml version="1.0"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office"><a:themeElements>
<a:fontScheme name="Office"><a:majorFont><a:latin typeface="Calibri Light"/><a:cs typeface=""/><a:font script="Arab" typeface="Times New Roman"/></a:majorFont>
<a:minorFont><a:latin typeface="Calibri"/><a:cs typeface=""/><a:font script="Arab" typeface="Arial"/><a:font script="Hebr" typeface="David"/></a:minorFont></a:fontScheme>
</a:themeElements></a:theme>`)}
	settings := func(bidi string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings", `<w:themeFontLang w:val="en-US" w:bidi="`+bidi+`"/>`)}
	}
	body := `<w:p><w:r><w:rPr><w:rFonts w:asciiTheme="minorBidi" w:hAnsiTheme="minorBidi"/></w:rPr><w:t>Note</w:t></w:r></w:p>`
	for _, tt := range []struct{ bidi, want string }{{"ar-SA", "Arial"}, {"he-IL", "David"}} {
		html, _ := convertHTML(t, fixture.DOCX(body, theme, settings(tt.bidi)))
		if !strings.Contains(html, "font-family: &quot;"+tt.want+"&quot;") {
			t.Errorf("expected the font %s for %s:\n%s", tt.want, tt.bidi, html)
		}
	}
}

// TestRelativeSize checks that a drawing takes the size in percent of
// wp14:sizeRelH and wp14:sizeRelV, and not its extent
// (libreoffice/docx/tdf133670-test-relative-anchor-width-from-right-margin.docx).
func TestRelativeSize(t *testing.T) {
	body := `<w:p><w:r><w:drawing><wp:anchor xmlns:wp14="http://schemas.microsoft.com/office/word/2010/wordprocessingDrawing" behindDoc="0" distL="0" distR="0" distT="0" distB="0">` +
		`<wp:positionH relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		`<wp:extent cx="635000" cy="635000"/><wp:wrapNone/><wp:docPr id="1" name="Shape 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
		`<wp14:sizeRelH relativeFrom="rightMargin"><wp14:pctWidth>50000</wp14:pctWidth></wp14:sizeRelH>` +
		`<wp14:sizeRelV relativeFrom="margin"><wp14:pctHeight>0</wp14:pctHeight></wp14:sizeRelV>` +
		`</wp:anchor></w:drawing></w:r></w:p>` + letterSection
	html, _ := convertHTML(t, fixture.DOCX(body))
	// half of the right margin of 72 points
	if !strings.Contains(html, "width: 36pt") {
		t.Errorf("expected the width of half the right margin:\n%s", html)
	}
}

// TestDefaultStyleName checks that the style of the name Normal is the
// default style of the paragraphs of a file without w:default
// (libreoffice/docx/no-default.docx).
func TestDefaultStyleName(t *testing.T) {
	styles := fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
		`<w:style w:type="paragraph" w:styleId="Standard"><w:name w:val="Normal"/><w:rPr><w:color w:val="FF00FF"/></w:rPr></w:style>`)}
	html, _ := convertHTML(t, fixture.DOCX(`<w:p><w:r><w:t>Text</w:t></w:r></w:p>`, styles))
	if !strings.Contains(html, "color: rgba(255,0,255,1.000)") {
		t.Errorf("expected the color of Normal:\n%s", html)
	}
}

// TestMirrorMargins checks that an even page of w:mirrorMargins has the
// margins the other way round, with the gutter inside
// (libreoffice/docx/fdo73541.docx).
func TestMirrorMargins(t *testing.T) {
	settings := fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings", `<w:mirrorMargins/>`)}
	body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="2880" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="360"/></w:sectPr>`
	_, sheet := convertHTML(t, fixture.DOCX(body, settings))
	if want := ":left { margin-left: 144pt; margin-right: 90pt }"; !strings.Contains(sheet, want) {
		t.Errorf("expected %q in the rules:\n%s", want, sheet)
	}
	_, sheet = convertHTML(t, fixture.DOCX(body))
	if strings.Contains(sheet, ":left") {
		t.Errorf("expected no rule of the even pages without w:mirrorMargins:\n%s", sheet)
	}
}

// TestTOCHyperlink checks that the links of a table of contents do not
// take the style Hyperlink, as in Word (aspose/docx/rendering.docx), and
// that a link out of it does.
func TestTOCHyperlink(t *testing.T) {
	styles := fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
		`<w:style w:type="character" w:styleId="Hyperlink"><w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>`)}
	link := `<w:hyperlink w:anchor="_Toc1"><w:r><w:rPr><w:rStyle w:val="Hyperlink"/></w:rPr><w:t>Entry</w:t></w:r></w:hyperlink>`
	toc := `<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> TOC \o "1-3" \h </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r>` + link + `</w:p><w:p><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(toc, styles))
	if strings.Contains(html, "rgba(5,99,193") {
		t.Errorf("expected the entry of the table of contents without the color of Hyperlink:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(`<w:p>`+link+`</w:p>`, styles))
	if !strings.Contains(html, "rgba(5,99,193") {
		t.Errorf("expected a link with the color of Hyperlink:\n%s", html)
	}
}
