package docx

import (
	"bytes"
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	ivyfont "github.com/xo/ivy/internal/font"
)

// The tests of this file come from the faults that the visual review found
// in the files of Word.

// letterSection is a section of a page of US Letter with margins of 1 inch,
// a header at half an inch from the top, and the default header rIdW.
const letterSection = `<w:sectPr><w:headerReference w:type="default" r:id="rIdW"/><w:pgSz w:w="12240" w:h="15840"/>` +
	`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`

// TestHeaderWatermark checks that a picture of VML in a header, which Word
// places in the middle of the page and washes out, draws there on each
// page, behind the text.
func TestHeaderWatermark(t *testing.T) {
	header := fixture.WordXML("w:hdr", `<w:p><w:r><w:pict><v:shape style="position:absolute;margin-left:0;margin-top:0;width:200pt;height:100pt;`+
		`z-index:-251657216;mso-position-horizontal:center;mso-position-horizontal-relative:margin;mso-position-vertical:center;mso-position-vertical-relative:margin">`+
		`<v:imagedata r:id="rId1" gain="19661f" blacklevel="22938f"/></v:shape></w:pict></w:r></w:p>`)
	body := `<w:p><w:r><w:t>Body text</w:t></w:r></w:p>` + letterSection
	buf := fixture.DOCX(body, fixture.WordPart{ID: "rIdW", Type: "header", Name: "word/header1.xml", Data: header})
	buf = fixture.Rezip(buf,
		fixture.Entry{Name: "word/_rels/header1.xml.rels", Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/w.png"/></Relationships>`)},
		fixture.Entry{Name: "word/media/w.png", Data: fixture.PNG(4, 2, color.NRGBA{R: 255, A: 255})},
	)
	html, _ := convertHTML(t, buf)
	// the washout changes the colors of the picture, which is a new file
	for _, want := range []string{`z-index: -1`, `src="media/2.png"`, `position: absolute`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if strings.Contains(html, `opacity`) {
		t.Errorf("expected no opacity in the xhtml:\n%s", html)
	}
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// the middle of the page area of 468 by 648 points at (72, 72) is at
	// (306, 396): a light red, whose green is 0.805 of full
	got := color.NRGBAModel.Convert(img.At(306, 396)).(color.NRGBA)
	if got.R < 240 || got.G < 150 || got.G > 215 {
		t.Errorf("expected the washed out red of the watermark at (306, 396), got %v", got)
	}
	if got := color.NRGBAModel.Convert(img.At(306, 200)).(color.NRGBA); got.G < 250 {
		t.Errorf("expected white above the watermark, got %v", got)
	}
}

// TestAutospacing checks that the automatic spacing of HTML collapses, as
// the margins of HTML do.
func TestAutospacing(t *testing.T) {
	p := `<w:p><w:pPr><w:spacing w:before="100" w:beforeAutospacing="1" w:after="100" w:afterAutospacing="1"/></w:pPr><w:r><w:t>Web</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(p+p))
	if !strings.Contains(html, `margin-top: 14pt`) || strings.Contains(html, `padding-top: 14pt`) {
		t.Errorf("expected the spacing before as a margin that collapses:\n%s", html)
	}
}

// TestParagraphSpacing checks that the spacing before a paragraph is a
// margin, which collapses with the spacing after the paragraph before, as
// Word puts the larger of the two, and a padding, which adds to it, with
// w:doNotUseHTMLParagraphAutoSpacing.
func TestParagraphSpacing(t *testing.T) {
	p := `<w:p><w:pPr><w:spacing w:before="480" w:after="480"/></w:pPr><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(p+p))
	if !strings.Contains(html, `margin-top: 24pt`) || strings.Contains(html, `padding-top: 24pt`) {
		t.Errorf("expected the spacing before as a margin that collapses:\n%s", html)
	}
	settings := fixture.WordPart{ID: "rId9", Type: "settings", Name: "word/settings.xml",
		Data: fixture.WordXML("w:settings", `<w:compat><w:doNotUseHTMLParagraphAutoSpacing/></w:compat>`)}
	html, _ = convertHTML(t, fixture.DOCX(p+p, settings))
	if !strings.Contains(html, `padding-top: 24pt`) {
		t.Errorf("expected the spacing before as a padding that adds:\n%s", html)
	}
}

// TestParagraphBorderBox checks that the paragraphs that follow each other
// with the same borders share one box, with the border between them, as in
// Word and in libreoffice/docx/tdf139948.docx, and that a border at the
// left is outside the indent.
func TestParagraphBorderBox(t *testing.T) {
	boxed := `<w:p><w:pPr><w:pBdr><w:top w:val="single" w:sz="8" w:space="4" w:color="FF0000"/>` +
		`<w:left w:val="single" w:sz="8" w:space="4" w:color="FF0000"/><w:bottom w:val="single" w:sz="8" w:space="4" w:color="FF0000"/>` +
		`<w:between w:val="dotted" w:sz="4" w:space="0" w:color="auto"/></w:pBdr><w:spacing w:before="120" w:after="240"/>` +
		`<w:ind w:left="720"/></w:pPr><w:r><w:t>Text</w:t></w:r></w:p>`
	plain := `<w:p><w:r><w:t>Plain</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(boxed+boxed+boxed+plain))
	parts := strings.Split(html, "<p ")[1:]
	if len(parts) != 4 {
		t.Fatalf("got %d paragraphs, want 4:\n%s", len(parts), html)
	}
	for i, tt := range []struct {
		want, not []string
	}{
		{[]string{"border-top: 1pt solid rgba(255,0,0,1.000)", "padding-top: 4pt", "margin-top: 6pt", "padding-bottom: 12pt", "margin-left: 31pt"}, []string{"border-bottom"}},
		{[]string{"border-top: 0.5pt dotted", "padding-bottom: 12pt"}, []string{"border-bottom", "margin-top", "padding-top"}},
		{[]string{"border-top: 0.5pt dotted", "border-bottom: 1pt solid rgba(255,0,0,1.000)", "margin-bottom: 12pt"}, nil},
		{nil, []string{"border"}},
	} {
		style := parts[i][:strings.IndexByte(parts[i], '>')]
		for _, w := range tt.want {
			if !strings.Contains(style, w) {
				t.Errorf("paragraph %d: expected %q in\n%s", i, w, style)
			}
		}
		for _, w := range tt.not {
			if strings.Contains(style, w) {
				t.Errorf("paragraph %d: did not expect %q in\n%s", i, w, style)
			}
		}
	}
}

// TestSectionEndBreak checks that an empty paragraph that ends a section
// does not break the page before it, so that the next section starts the
// next page, and no page is blank.
func TestSectionEndBreak(t *testing.T) {
	sect := `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>`
	body := `<w:p><w:r><w:t>First</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:pageBreakBefore/>` + sect + `</w:pPr></w:p>` +
		`<w:p><w:r><w:t>Second</w:t></w:r></w:p>` + sect
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	n, err := d.PageCount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("expected 2 pages, got %d", n)
	}
}

// TestLinePitch checks that the lines of a paragraph whose runs have
// another font than the paragraph have the height of a single line of the
// font of the runs: 1.1328 times 10 points for Courier New, which
// Liberation Mono replaces. A strut of the font of the paragraph makes
// them taller.
func TestLinePitch(t *testing.T) {
	text := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 12)
	body := `<w:p><w:pPr><w:spacing w:before="0" w:after="0"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/>` +
		`<w:sz w:val="20"/></w:rPr><w:t>` + text + `</w:t></w:r></w:p>` +
		`<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>`
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)), WithConfig(ivy.Config{Fonts: officeFonts(t)}))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// the tops of the lines of ink, at 72 dots per inch
	var tops []int
	inked := false
	for y := 60; y < 300; y++ {
		row := false
		for x := 72; x < 540; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r>>8 < 128 {
				row = true
				break
			}
		}
		if row && !inked {
			tops = append(tops, y)
		}
		inked = row
	}
	if len(tops) < 4 {
		t.Fatalf("expected 4 lines or more, got %d", len(tops))
	}
	pitch := float64(tops[len(tops)-1]-tops[0]) / float64(len(tops)-1)
	if pitch < 10.8 || pitch > 11.9 {
		t.Errorf("expected lines of 11.3 points, got %.2f", pitch)
	}
}

// officeFonts returns the folder of the module github.com/xo/ivy/fonts, or
// skips the test when it is missing.
func officeFonts(t *testing.T) fs.FS {
	t.Helper()
	dir := filepath.Join("..", "fonts")
	if _, err := os.Stat(filepath.Join(dir, "liberation")); err != nil {
		t.Skip("the fonts of github.com/xo/ivy/fonts are missing:", err)
	}
	return os.DirFS(dir)
}

// TestSectionEndAtPageBottom checks that an empty paragraph that ends a
// section, at the bottom of a full page, makes no blank page before the
// next section, which starts a new page (aspose/docx/rendering.docx).
func TestSectionEndAtPageBottom(t *testing.T) {
	sect := `<w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/>`
	line := `<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="280" w:lineRule="exact"/></w:pPr><w:r><w:t>Line</w:t></w:r></w:p>`
	// 46 lines of 14 points take 644 of the 648 points of the page area
	body := strings.Repeat(line, 46) +
		`<w:p><w:pPr><w:keepNext/><w:spacing w:before="0" w:after="0" w:line="280" w:lineRule="exact"/>` +
		`<w:sectPr><w:type w:val="continuous"/>` + sect + `</w:sectPr></w:pPr></w:p>` +
		`<w:p><w:r><w:t>Next section</w:t></w:r></w:p><w:sectPr>` + sect + `</w:sectPr>`
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	n, err := d.PageCount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("expected 2 pages, got %d", n)
	}
}

// TestContinuousSectionPage checks that a continuous section names the
// page of the section before, so that a page that it starts keeps the size
// and the headers of that page.
func TestContinuousSectionPage(t *testing.T) {
	body := `<w:p><w:pPr><w:sectPr>` + `<w:pgSz w:w="8391" w:h="11907"/>` + `</w:sectPr></w:pPr></w:p>` +
		`<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:type w:val="continuous"/><w:pgSz w:w="8391" w:h="11907"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if got := strings.Count(html, "page: s1"); got != 2 {
		t.Errorf("expected both sections on the page s1, got %d:\n%s", got, html)
	}
}

// TestFormCheckBox checks that the legacy form fields of Word show a check
// box, checked or not, and the entry of a drop-down list
// (poi/docx/form-footnotes.docx).
func TestFormCheckBox(t *testing.T) {
	field := func(ffData, code string) string {
		return `<w:r><w:fldChar w:fldCharType="begin"><w:ffData>` + ffData + `</w:ffData></w:fldChar></w:r>` +
			`<w:r><w:instrText xml:space="preserve"> ` + code + ` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	}
	body := `<w:p>` +
		field(`<w:checkBox><w:sizeAuto/><w:default w:val="0"/></w:checkBox>`, "FORMCHECKBOX") +
		`<w:r><w:t>No</w:t></w:r></w:p><w:p>` +
		field(`<w:checkBox><w:sizeAuto/><w:default w:val="0"/><w:checked/></w:checkBox>`, "FORMCHECKBOX") +
		`<w:r><w:t>Yes</w:t></w:r></w:p><w:p>` +
		field(`<w:ddList><w:result w:val="1"/><w:listEntry w:val="Red"/><w:listEntry w:val="Green"/></w:ddList>`, "FORMDROPDOWN") +
		`</w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if got := strings.Count(html, "<rect "); got != 2 {
		t.Errorf("expected 2 check boxes, got %d:\n%s", got, html)
	}
	if got := strings.Count(html, "<path "); got != 1 {
		t.Errorf("expected 1 checked box, got %d:\n%s", got, html)
	}
	if !strings.Contains(html, "Green") || strings.Contains(html, "Red") {
		t.Errorf("expected the entry Green of the list:\n%s", html)
	}
}

// TestHeaderHeight checks that a header taller than the top margin pushes
// the text of the page down, as in Word, and that a short footer leaves the
// bottom margin as it is (libreoffice/docx/mixed-orientation.docx).
func TestHeaderHeight(t *testing.T) {
	text := strings.Repeat("The header of the page has a long text. ", 30)
	header := fixture.WordXML("w:hdr", `<w:p><w:r><w:t>`+text+`</w:t></w:r></w:p>`)
	footer := fixture.WordXML("w:ftr", `<w:p><w:r><w:t>Footer</w:t></w:r></w:p>`)
	red := `<w:r><w:rPr><w:color w:val="FF0000"/><w:b/><w:sz w:val="48"/></w:rPr><w:t>BODY</w:t></w:r>`
	body := `<w:p>` + red + `</w:p><w:p><w:pPr><w:pageBreakBefore/></w:pPr>` + red + `</w:p>` +
		`<w:sectPr><w:headerReference w:type="default" r:id="rIdH"/>` +
		`<w:footerReference w:type="default" r:id="rIdF"/><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720"/></w:sectPr>`
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body,
		fixture.WordPart{ID: "rIdH", Type: "header", Name: "word/header1.xml", Data: header},
		fixture.WordPart{ID: "rIdF", Type: "footer", Name: "word/footer1.xml", Data: footer})))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		img := render(t, d, i)
		// The text of about 1200 characters of 10 points takes about 13
		// lines from 36 points down, and the body starts below it.
		bodyBox := redBox(img)
		if bodyBox.Empty() || bodyBox.Min.Y < 150 || bodyBox.Min.Y > 240 {
			t.Errorf("page %d: expected the body below the header, at about 190 points, got %v", i, bodyBox)
		}
		headerBox := inkBox(img, image.Rect(0, 0, 612, bodyBox.Min.Y-8))
		if headerBox.Empty() || headerBox.Min.Y > 40 || headerBox.Max.Y < 150 {
			t.Errorf("page %d: expected the header from 36 points down, got %v", i, headerBox)
		}
	}
}

// TestFooterSpaceBefore checks that the space before the first paragraph
// of a footer stays in the footer, so that the footer keeps its distance
// from the bottom of the paper, as in Word. The running element is a flow
// root, as in msdoc, rtf and odf.
func TestFooterSpaceBefore(t *testing.T) {
	footerBottom := "1440"
	bottom := func(before string) int {
		footer := fixture.WordXML("w:ftr", `<w:p><w:pPr><w:spacing w:before="`+before+`" w:after="0"/></w:pPr><w:r><w:t>Footer</w:t></w:r></w:p>`)
		body := `<w:p><w:r><w:t>Body</w:t></w:r></w:p>` +
			`<w:sectPr><w:footerReference w:type="default" r:id="rIdF"/><w:pgSz w:w="12240" w:h="15840"/>` +
			`<w:pgMar w:top="1440" w:right="1440" w:bottom="` + footerBottom + `" w:left="1440" w:header="720" w:footer="720"/></w:sectPr>`
		d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body,
			fixture.WordPart{ID: "rIdF", Type: "footer", Name: "word/footer1.xml", Data: footer})))
		if err != nil {
			t.Fatal(err)
		}
		box := inkBox(render(t, d, 0), image.Rect(0, 700, 612, 792))
		if box.Empty() {
			t.Fatalf("space before %s: expected the footer at the bottom of the page", before)
		}
		return box.Max.Y
	}
	for _, footerBottom = range []string{"1440", "720", "2880"} {
		if without, with := bottom("0"), bottom("480"); with != without {
			t.Errorf("bottom margin %s: expected the footer at the same place with 24 points of space before it, got %d and %d",
				footerBottom, with, without)
		}
	}
}

// TestDocGridLines checks that the lines of a section with a grid of lines
// take a whole number of lines of the grid.
func TestDocGridLines(t *testing.T) {
	body := `<w:p><w:r><w:rPr><w:sz w:val="22"/></w:rPr><w:t>Text</w:t></w:r></w:p>` +
		`<w:sectPr><w:docGrid w:type="lines" w:linePitch="326"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "-ivy-line-grid: 16.3pt") {
		t.Errorf("expected lines on a grid of 16.3 points:\n%s", html)
	}
}

// TestVMLShapeBox checks that a VML ellipse of the body whose position is
// absolute draws with its fill, its line and its text. The box holds the
// line of 0.75 points, which Word centers on the outline of the ellipse.
func TestVMLShapeBox(t *testing.T) {
	body := `<w:p><w:r><w:pict><v:oval style="position:absolute;margin-left:20pt;margin-top:10pt;width:140pt;height:92pt;v-text-anchor:middle" fillcolor="aqua">` +
		`<v:textbox inset="0,0,0,0"><w:txbxContent><w:p><w:r><w:t>Shape: Ellipse</w:t></w:r></w:p></w:txbxContent></v:textbox>` +
		`<w10:wrap xmlns:w10="urn:schemas-microsoft-com:office:word" type="tight"/></v:oval></w:pict></w:r><w:r><w:t>Body</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	for _, want := range []string{"float: left", "border-radius: 50%", "background-color: aqua", "margin-left: 19.63pt", "width: 140.75pt", "justify-content: center", "Shape: Ellipse"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestVMLShapes checks that each shape of one w:pict draws, as in Word.
func TestVMLShapes(t *testing.T) {
	shape := func(name, x string) string {
		return `<v:` + name + ` style="position:absolute;margin-left:` + x + `;margin-top:10pt;width:100pt;height:50pt" fillcolor="aqua">` +
			`<w10:wrap xmlns:w10="urn:schemas-microsoft-com:office:word" type="none"/></v:` + name + `>`
	}
	body := `<w:p><w:r><w:pict>` + shape("rect", "20pt") + shape("oval", "140pt") + shape("rect", "260pt") + `</w:pict></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if got := strings.Count(html, "background-color: aqua"); got != 3 {
		t.Errorf("got %d shapes, want 3:\n%s", got, html)
	}
}

// TestVMLGradient checks that a VML text box with a gradient of the focus
// 50 % draws its color at both ends and color2 in the middle, that a text
// box with text around it is drawn over the text box of the paragraph
// before it, and that a paragraph of only text boxes keeps its line, as
// Word draws libreoffice/docx/textframe-gradient.docx.
func TestVMLGradient(t *testing.T) {
	shape := func(style string) string {
		return `<w:p><w:r><w:pict><v:rect style="position:absolute;margin-left:0;margin-top:5pt;width:100pt;height:50pt" fillcolor="#d99594" stroked="f">` +
			`<v:fill color2="#c0504d" focus="50%" type="gradient"/>` +
			`<w10:wrap xmlns:w10="urn:schemas-microsoft-com:office:word"` + style + `/></v:rect></w:pict></w:r></w:p>`
	}
	html, _ := convertHTML(t, fixture.DOCX(shape("")+shape(` type="square"`)))
	if got := strings.Count(html, "background-image: linear-gradient(180deg, rgba(217,149,148,1.000), rgba(192,80,77,1.000), rgba(217,149,148,1.000))"); got != 2 {
		t.Errorf("got %d gradients, want 2:\n%s", got, html)
	}
	if !strings.Contains(html, "float: left; margin-left: 0pt; margin-right: 9pt; margin-top: 5pt; -ivy-wrap-flow: both 9pt; position: relative;") {
		t.Errorf("expected a float over the boxes out of the flow:\n%s", html)
	}
	if got := strings.Count(html, "</span><br/></p>"); got != 2 {
		t.Errorf("got %d paragraphs with a line, want 2:\n%s", got, html)
	}
}

// TestStyleWithoutID checks that a paragraph can name a style that has no
// id by its name without the spaces, as in Word
// (poi/docx/landscape-letter.docx).
func TestStyleWithoutID(t *testing.T) {
	styles := fixture.WordXML("w:styles", `<w:style><w:name w:val="Empty Cell Style"/><w:rPr><w:sz w:val="2"/></w:rPr></w:style>`)
	body := `<w:p><w:pPr><w:pStyle w:val="EmptyCellStyle"/></w:pPr><w:r><w:t>Small</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: styles}))
	if !strings.Contains(html, "font-size: 1pt") {
		t.Errorf("expected the size of the style:\n%s", html)
	}
}

// TestMissingFontLine checks that a font that the program does not have
// takes the height of a line of the font that draws it instead, Liberation
// Serif, as Word does with Times New Roman (poi/docx/illustrative-cases.docx).
func TestMissingFontLine(t *testing.T) {
	body := `<w:p><w:r><w:rPr><w:rFonts w:ascii="Perpetua No Such Font" w:hAnsi="Perpetua No Such Font"/></w:rPr><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "line-height: 1.15") {
		t.Errorf("expected the line of Liberation Serif:\n%s", html)
	}
}

// TestPanoseSubstitute checks that a font that the program and Windows do
// not have draws with the font of Windows with the nearest PANOSE number of
// the font table, with the height of its lines, as Word draws Century
// Gothic for Futura Md BT (D91). A font of another character set, or whose
// signature names Arabic, as IRZar of poi/docx/stress004.docx, takes no
// substitute.
func TestPanoseSubstitute(t *testing.T) {
	fonts := fixture.WordPart{ID: "rIdF", Type: "fontTable", Name: "word/fontTable.xml", Data: fixture.WordXML("w:fonts", `
<w:font w:name="Futura Md BT"><w:panose1 w:val="020B0802020204020204"/><w:charset w:val="00"/><w:family w:val="swiss"/></w:font>
<w:font w:name="Ivy Missing Mincho"><w:panose1 w:val="020B0802020204020204"/><w:charset w:val="80"/><w:family w:val="swiss"/></w:font>
<w:font w:name="IRZar"><w:panose1 w:val="02000506000000020002"/><w:charset w:val="00"/><w:family w:val="auto"/>`+
		`<w:sig w:usb0="00002003" w:usb1="00000000" w:usb2="00000000" w:usb3="00000000" w:csb0="00000041" w:csb1="00000000"/></w:font>`)}
	run := func(font string) string {
		return `<w:p><w:r><w:rPr><w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `"/></w:rPr><w:t>Text</w:t></w:r></w:p>`
	}
	html, _ := convertHTML(t, fixture.DOCX(run("Futura Md BT")+run("Ivy Missing Mincho")+run("IRZar"), fonts))
	if !strings.Contains(html, `&quot;Century Gothic&quot;, &quot;Futura Md BT&quot;, sans-serif`) || !strings.Contains(html, "line-height: 1.2261;") {
		t.Errorf("expected Century Gothic before Futura Md BT, with its line:\n%s", html)
	}
	if !strings.Contains(html, `&quot;Ivy Missing Mincho&quot;, sans-serif`) {
		t.Errorf("expected no substitute for a font of East Asia:\n%s", html)
	}
	if !strings.Contains(html, `&quot;IRZar&quot;, serif`) {
		t.Errorf("expected no substitute for a font of Arabic:\n%s", html)
	}
}

// TestFontCharset checks that a font that has a substitute of Office gives
// the charset 0 to the layout whatever its w:charset, so that Arial Unicode
// MS takes Arial, as in Word (D104), and that another font gives none.
func TestFontCharset(t *testing.T) {
	fonts := fixture.WordPart{ID: "rIdF", Type: "fontTable", Name: "word/fontTable.xml", Data: fixture.WordXML("w:fonts", `
<w:font w:name="Arial Unicode MS"><w:charset w:val="80"/><w:family w:val="swiss"/></w:font>
<w:font w:name="Times New Roman"><w:charset w:val="00"/><w:family w:val="roman"/></w:font>`)}
	run := func(font string) string {
		return `<w:p><w:r><w:rPr><w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `"/></w:rPr><w:t>Text</w:t></w:r></w:p>`
	}
	html, _ := convertHTML(t, fixture.DOCX(run("Arial Unicode MS")+run("Times New Roman"), fonts))
	if !strings.Contains(html, "-ivy-font-charset: 0") {
		t.Errorf("expected the charset 0 for Arial Unicode MS:\n%s", html)
	}
	if n := strings.Count(html, "-ivy-font-charset"); n != 1 {
		t.Errorf("expected the charset on the paragraph of Arial Unicode MS only, got %d:\n%s", n, html)
	}
}

// TestFontSignature checks the signature of a font of the font table, as
// Noto Sans of libreoffice/docx/tdf134063.docx gives it, which picks the
// font of Windows for its script (D97).
func TestFontSignature(t *testing.T) {
	doc, err := roxmltree.Parse(`<w:sig xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`w:usb0="A10006FF" w:usb1="4000205B" w:usb2="00000010" w:usb3="00000000" w:csb0="0000019F" w:csb1="none"/>`)
	if err != nil {
		t.Fatal(err)
	}
	want := ivyfont.Signature{Unicode: [4]uint32{0xA10006FF, 0x4000205B, 0x10, 0}, CodePages: [2]uint32{0x19F, 0}}
	if got := fontSignature(doc.RootElement()); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestPageBorders checks that the borders of the pages of a section draw
// at their space from the edge of the paper (aspose/docx/rendering.docx).
func TestPageBorders(t *testing.T) {
	body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="8391" w:h="11907"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:pgBorders w:offsetFrom="page">` +
		`<w:top w:val="single" w:sz="24" w:space="24" w:color="92D050"/><w:left w:val="single" w:sz="24" w:space="24" w:color="92D050"/>` +
		`<w:bottom w:val="single" w:sz="24" w:space="24" w:color="92D050"/><w:right w:val="single" w:sz="24" w:space="24" w:color="92D050"/>` +
		`</w:pgBorders></w:sectPr>`
	buf := fixture.DOCX(body)
	html, sheet := convertHTML(t, buf)
	if !strings.Contains(html, "position: running(pb1)") || !strings.Contains(sheet, "@top-left-corner { content: element(pb1)") {
		t.Fatalf("expected the borders of the page:\n%s\n%s", sheet, html)
	}
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// the left border of 3 points at 24 points from the edge, at 72 dots
	// per inch, half way down the page
	got := color.NRGBAModel.Convert(img.At(25, 300)).(color.NRGBA)
	if got.G < 150 || got.R > 200 || got.B > 120 {
		t.Errorf("expected the green border at (25, 300), got %v", got)
	}
	if got := color.NRGBAModel.Convert(img.At(40, 300)).(color.NRGBA); got.R < 250 {
		t.Errorf("expected white inside the border, got %v", got)
	}
}

// TestPageBordersArt checks that a wide art border of a page, at a space
// from the text, draws a line of 3 sevenths of its size in the middle of
// the border outside that space, as Word draws it on page 1 of
// poi/docx/stress004.docx.
func TestPageBordersArt(t *testing.T) {
	side := `w:val="basicWideMidline" w:sz="14" w:space="4" w:color="auto"`
	body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="8391" w:h="11907"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:pgBorders>` +
		`<w:top ` + side + `/><w:left ` + side + `/><w:bottom ` + side + `/><w:right ` + side + `/></w:pgBorders></w:sectPr>`
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// The border is 14 points wide, from 54 to 68 points from the left
	// edge, and its line of 6 points from 58 to 64 points.
	dark := func(x, y int) bool {
		c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		return c.R < 60
	}
	for x, want := range map[int]bool{56: false, 59: true, 63: true, 66: false} {
		if got := dark(x, 300); got != want {
			t.Errorf("dark at (%d, 300) = %t, want %t", x, got, want)
		}
	}
}

// TestDropCap checks that the paragraph of a drop cap floats at the left
// of the paragraph after it (tdf150200.docx of LibreOffice).
func TestDropCap(t *testing.T) {
	body := `<w:p><w:pPr><w:framePr w:dropCap="drop" w:lines="3" w:wrap="around" w:vAnchor="text" w:hAnchor="text" w:hSpace="72"/></w:pPr>` +
		`<w:r><w:rPr><w:sz w:val="96"/></w:rPr><w:t>D</w:t></w:r></w:p><w:p><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, `<div class="frame" style="float: left; margin-right: 3.6pt"><p`) {
		t.Errorf("expected the drop cap in a float:\n%s", html)
	}
}

// TestFooterDrawingTop checks that a drawing that a paragraph of a footer
// places starts at the top of the paragraph, with the height of the
// paragraphs of the footer below it.
func TestFooterDrawingTop(t *testing.T) {
	c := &converter{sections: []*section{defaultSection(ivy.Paper{})}, margin: "footer"}
	c.hf = hfHeight{height: 40}
	c.hfTop = 10
	// the footer of 40 points ends 36 points above the bottom of the
	// paper of 792 points, and the paragraph starts 10 points into it: 726
	// points from the top of the paper, 654 from the top of the page area
	if got := c.paragraphTop(); got != 654 {
		t.Errorf("expected the paragraph at 654 points, got %g", got)
	}
}

// TestTextFill checks that the fill of w14:textFill colors the glyphs of a
// run in place of w:color, with the color of the stop of a gradient
// nearest to its middle and the transforms of the color, as the orange
// titles of libreoffice/docx/tdf164905.docx.
func TestTextFill(t *testing.T) {
	const ns = `xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"`
	for _, tt := range []struct {
		name, fill, want string
	}{
		{"solid", `<w14:solidFill><w14:srgbClr w14:val="00FF00"/></w14:solidFill>`, "rgba(0,255,0,1.000)"},
		{"gradient", `<w14:gradFill><w14:gsLst><w14:gs w14:pos="0"><w14:srgbClr w14:val="000000"/></w14:gs>` +
			`<w14:gs w14:pos="60000"><w14:srgbClr w14:val="FF8000"/></w14:gs><w14:gs w14:pos="100000"><w14:srgbClr w14:val="FFFFFF"/></w14:gs>` +
			`</w14:gsLst><w14:lin w14:ang="5400000" w14:scaled="0"/></w14:gradFill>`, "rgba(255,128,0,1.000)"},
		{"transform", `<w14:solidFill><w14:srgbClr w14:val="FF0000"><w14:alpha w14:val="50000"/></w14:srgbClr></w14:solidFill>`, "rgba(255,0,0,0.500)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			run := `<w:p><w:r><w:rPr><w:color w:val="0000FF"/><w14:textFill ` + ns + `>` + tt.fill + `</w14:textFill></w:rPr><w:t>Fill</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(run))
			if !strings.Contains(html, "color: "+tt.want) || strings.Contains(html, "rgba(0,0,255") {
				t.Errorf("expected the color %s in the xhtml:\n%s", tt.want, html)
			}
		})
	}
}

// TestSectionColumnsRTL checks that the columns of a section of w:bidi run
// from right to left, and that its paragraphs stay left to right, as in
// libreoffice/docx/tdf135343-column-section-break-c15.docx.
func TestSectionColumnsRTL(t *testing.T) {
	body := `<w:p><w:r><w:t>RTL</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:cols w:num="3" w:space="720"/><w:bidi/></w:sectPr>`
	html, sheet := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, `<div class="section rtl" style="page: s1; columns: 3; column-gap: 36pt; column-fill: auto; direction: rtl">`) {
		t.Errorf("expected a section of columns from right to left:\n%s", html)
	}
	if !strings.Contains(styleSheet+sheet, ".rtl > * { direction: ltr }") {
		t.Errorf("expected the blocks of the section from left to right")
	}
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// the text is in the right column, which starts at 72 + 2 * (156 + 12)
	// points
	box := inkBox(img, img.Bounds())
	if box.Min.X < 400 {
		t.Errorf("expected the text in the right column, got the ink at %v", box)
	}
}

// TestVMLCanvas checks that a drawing canvas of VML in a line is a box of
// the size of its group, with its text box at its place in the coordinates
// of the group, as in poi/docx/word-with-attachments.docx.
func TestVMLCanvas(t *testing.T) {
	body := `<w:p><w:r><w:pict><v:group editas="canvas" style="width:126pt;height:99pt" coordorigin="3834,5690" coordsize="1976,1533">` +
		`<v:shape style="position:absolute;left:3834;top:5690;width:1976;height:1533"/>` +
		`<v:shape style="position:absolute;left:4257;top:5969;width:1130;height:1115"><v:textbox><w:txbxContent>` +
		`<w:p><w:r><w:t>Canvas</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></v:group></w:pict></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	// 126 points for 1976: the text box is 72.05 points wide at 27 points
	// from the left
	for _, want := range []string{
		`<span style="display: inline-block; position: relative; width: 126pt; height: 99pt">`,
		`position: absolute; left: 26.97pt; top: 18.02pt; width: 72.05pt; height: 72.01pt`,
		`Canvas`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestInlineRotation checks that a turned picture in a line turns about
// its center and takes the room of wp:effectExtent around it, as in
// libreoffice/docx/tdf143475-rotated-word2007image-inline.docx.
func TestInlineRotation(t *testing.T) {
	body := `<w:p><w:r><w:t>a</w:t></w:r><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">` +
		`<wp:extent cx="2162175" cy="723265"/><wp:effectExtent l="0" t="781050" r="0" b="762635"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>` +
		`<pic:blipFill><a:blip r:embed="rIdP"/></pic:blipFill><pic:spPr><a:xfrm rot="4500000"><a:off x="0" y="0"/><a:ext cx="2162175" cy="723265"/></a:xfrm>` +
		`</pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	buf := fixture.DOCX(body)
	buf = fixture.Rezip(buf,
		fixture.Entry{Name: "word/_rels/document.xml.rels", Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rIdP" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/p.png"/></Relationships>`)},
		fixture.Entry{Name: "word/media/p.png", Data: fixture.PNG(4, 2, color.NRGBA{R: 255, A: 255})},
	)
	html, _ := convertHTML(t, buf)
	want := `<span class="eff" style="display: inline-block; line-height: 0; overflow: hidden; margin: 61.5pt 0pt 60.05pt 0pt; transform: rotate(75deg)"><img `
	if !strings.Contains(html, want) {
		t.Errorf("expected %q in the xhtml:\n%s", want, html)
	}
}

// TestPageBordersShadow checks that the shadow of the borders of a page
// draws a black band outside the right and the bottom borders, as Word
// does on the A5 page of aspose/docx/rendering.docx.
func TestPageBordersShadow(t *testing.T) {
	side := `w:val="single" w:sz="24" w:space="24" w:color="92D050" w:shadow="1"`
	body := `<w:p><w:r><w:t>Text</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="8391" w:h="11907"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:pgBorders w:offsetFrom="page">` +
		`<w:top ` + side + `/><w:left ` + side + `/><w:bottom ` + side + `/><w:right ` + side + `/></w:pgBorders></w:sectPr>`
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, d, 0)
	// The right border of 3 points ends 24 points from the right edge of
	// the paper of 419.55 points, and the bottom border 24 points from the
	// bottom edge of 595.35 points. The shadow is the 3 points after them.
	dark := func(x, y int) bool {
		c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		return c.R < 60 && c.G < 60 && c.B < 60
	}
	for _, p := range [][2]int{{397, 300}, {200, 573}, {395, 573}} {
		if !dark(p[0], p[1]) {
			t.Errorf("expected the shadow at %v, got %v", p, img.At(p[0], p[1]))
		}
	}
	for _, p := range [][2]int{{21, 300}, {200, 22}, {397, 26}} {
		if dark(p[0], p[1]) {
			t.Errorf("expected no shadow at %v", p)
		}
	}
}

// TestVMLShapeNextPage checks that a VML shape that the part of a paragraph
// on the next page anchors is placed from the top of that part, as in Word
// (libreoffice/docx/mixed-orientation.docx).
func TestVMLShapeNextPage(t *testing.T) {
	text := strings.Repeat("The paragraph goes on to the next page. ", 160)
	shape := `<w:r><w:pict><v:rect style="position:absolute;margin-left:92pt;margin-top:81pt;width:50pt;height:30pt" fillcolor="#ff0000"/></w:pict></w:r>`
	body := `<w:p><w:r><w:t>` + text + `</w:t></w:r>` + shape + `<w:r><w:t>End.</w:t></w:r></w:p>` + tabsSection
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "-ivy-static-top: block") {
		t.Errorf("expected the shape to start at the top of its paragraph:\n%s", html)
	}
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	if box := redBox(render(t, d, 0)); !box.Empty() {
		t.Errorf("expected no shape on the first page, got %v", box)
	}
	// The part of the paragraph on the second page starts at the top
	// margin of 72 points.
	if box := redBox(render(t, d, 1)); box.Min.Y < 150 || box.Min.Y > 156 || box.Min.X < 162 || box.Min.X > 166 {
		t.Errorf("expected the shape at (164, 153), got %v", box)
	}
}

// TestVMLShapeColumn checks that a VML shape is placed from the left of the
// column of its anchor, and that the columns of the last section are not
// balanced, as in Word: the rectangle of page 2 of
// libreoffice/docx/mixed-orientation.docx is in the column where its
// paragraph ends.
func TestVMLShapeColumn(t *testing.T) {
	text := strings.Repeat("The text fills the first column. ", 130)
	shape := `<w:r><w:pict><v:rect style="position:absolute;margin-left:20pt;margin-top:30pt;width:50pt;height:30pt" fillcolor="#ff0000"/></w:pict></w:r>`
	section := `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:cols w:num="2" w:space="720"/></w:sectPr>`
	body := `<w:p><w:r><w:t>` + text + `</w:t></w:r>` + shape + `</w:p>` + section
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "column-fill: auto") {
		t.Errorf("expected the columns of the last section to fill in turn:\n%s", html)
	}
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	// The second column starts at 72 + 216 + 36 = 324 points.
	if box := redBox(render(t, d, 0)); box.Min.X < 342 || box.Min.X > 346 || box.Min.Y < 100 || box.Min.Y > 104 {
		t.Errorf("expected the shape at (344, 102) in the second column, got %v", box)
	}
}

// TestBreakBeforeMark checks that a break of a line at the end of a
// paragraph gives the mark of the paragraph a line of its own, as in Word,
// and that a break that clears a float just before it does not
// (aspose/docx/rendering.docx). A break that clears no float is a break of
// a line (page 2 of poi/docx/drawing.docx).
func TestBreakBeforeMark(t *testing.T) {
	clearing := `<w:p><w:r><w:br w:type="textWrapping" w:clear="all"/></w:r></w:p>`
	body := `<w:p><w:r><w:t>Text</w:t><w:br/><w:br/></w:r></w:p>` + clearing
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "Text</span><br/><br/><br/></p>") && !strings.Contains(html, "Text<br/><br/><br/></p>") {
		t.Errorf("expected a third break for the mark of the paragraph:\n%s", html)
	}
	if strings.Contains(html, `<br class="clear"/>`) || !strings.Contains(html, `"><br/><br/></p>`) {
		t.Errorf("expected a line for the mark after a break that clears no float:\n%s", html)
	}
	float := `<w:tbl><w:tblPr><w:tblpPr w:vertAnchor="text" w:tblpX="2880" w:tblpY="1"/></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	html, _ = convertHTML(t, fixture.DOCX(float+`<w:p/>`+clearing))
	if !strings.Contains(html, `<br class="clear"/></p>`) {
		t.Errorf("expected no break after a break that clears a float:\n%s", html)
	}
}

// TestTextAnchoredTables checks that the tables of w:tblpPr with vertAnchor
// text float at tblpY from the top of the paragraph after them, also when
// two of them come before that paragraph, as the two tables of
// libreoffice/docx/tdf97090.docx do. A table at the end of the body
// floats from the flow. Such a table that is longer than the page goes on
// to the next pages, and the paragraph after it goes on the page of its
// last part (libreoffice/docx/floattable-leftover-para-portion.docx).
func TestTextAnchoredTables(t *testing.T) {
	table := func(y string, rows int) string {
		var b strings.Builder
		b.WriteString(`<w:tbl><w:tblPr><w:tblpPr w:vertAnchor="text" w:horzAnchor="margin" w:tblpXSpec="right" w:tblpY="` + y + `"/>` +
			`<w:tblW w:w="2880" w:type="dxa"/></w:tblPr><w:tblGrid><w:gridCol w:w="2880"/></w:tblGrid>`)
		for i := range rows {
			b.WriteString(`<w:tr><w:tc><w:p><w:r><w:t>Row ` + strconv.Itoa(i+1) + `</w:t></w:r></w:p></w:tc></w:tr>`)
		}
		b.WriteString(`</w:tbl>`)
		return b.String()
	}
	para := `<w:p><w:r><w:t>Anchor</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(para+table("941", 2)+table("-36", 1)+para+table("20", 1)+letterSection))
	if n := strings.Count(html, `-ivy-float-position: line`); n != 3 {
		t.Errorf("expected 3 tables that float from the text, got %d:\n%s", n, html)
	}
	for _, want := range []string{`float: right`, `-ivy-float-position: line 47.05pt`, `-ivy-float-position: line -1.8pt`, `-ivy-float-position: line 1pt`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if i, j := strings.Index(html, `line -1.8pt`), strings.LastIndex(html, `Anchor`); i < 0 || i > j {
		t.Errorf("expected the tables before the second paragraph:\n%s", html)
	}

	// 60 rows of a table that floats take more than one page.
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(para+table("0", 60)+para+letterSection)))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := d.PageCount(t.Context()); err != nil || n < 2 {
		t.Errorf("got %d pages, %v, want the rows of the table on 2 pages or more", n, err)
	}
}

// TestKerning checks that Word kerns only the text of w:kern, from its size
// in half points up.
func TestKerning(t *testing.T) {
	body := `<w:p><w:r><w:t>Plain</w:t></w:r><w:r><w:rPr><w:kern w:val="28"/><w:sz w:val="32"/></w:rPr><w:t>Kerned</w:t></w:r>` +
		`<w:r><w:rPr><w:kern w:val="28"/><w:sz w:val="24"/></w:rPr><w:t>Small</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "font-kerning: none") {
		t.Errorf("expected no kerning by default:\n%s", html)
	}
	if n := strings.Count(html, "font-kerning: normal"); n != 1 {
		t.Errorf("expected 1 kerned run, got %d:\n%s", n, html)
	}
}

// TestEffectExtent checks that the effects of an anchored drawing are part
// of the box that the text wraps around, and that the box stays in its
// column (page 9 of poi/docx/drawing.docx).
func TestEffectExtent(t *testing.T) {
	body := `<w:p><w:r><w:drawing><wp:anchor distT="0" distB="0" distL="0" distR="0" layoutInCell="1">` +
		`<wp:positionH relativeFrom="column"><wp:posOffset>-1080135</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		`<wp:extent cx="66675" cy="85725"/><wp:effectExtent l="19050" t="0" r="12700" b="25400"/><wp:wrapSquare wrapText="bothSides"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
		`</wp:anchor></w:drawing></w:r><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	// The effects are the padding of the float, as the text wraps around
	// its border box, and the box starts at the column.
	for _, want := range []string{"float: left", "margin-left: 0pt", "margin-right: 0pt", "margin-bottom: 0pt", "padding: 0pt 1pt 2pt 1.5pt"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestEffectExtentSides checks the effects of the c141 probe of round 25,
// a picture of 144 by 72 points with an effectExtent of 6, 12, 18 and 24
// points. Word keeps a picture at the left of the column there, and the
// text wraps around the effects. A drawing with wrapTopAndBottom keeps its
// place, and the text below it starts after its effects. An inline
// picture has the effects around it in the line, and a group of shapes
// does not (libreoffice/docx/tdf147485-forcepoint.docx).
func TestEffectExtentSides(t *testing.T) {
	const ext = `<wp:extent cx="1828800" cy="914400"/><wp:effectExtent l="76200" t="152400" r="228600" b="304800"/>`
	const graphic = `<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>`
	const picture = `<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphicData></a:graphic>`
	anchor := func(wrap, voff string) string {
		return `<w:p><w:r><w:drawing><wp:anchor distT="76200" distB="0" distL="0" distR="0" layoutInCell="1">` +
			`<wp:positionH relativeFrom="column"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
			`<wp:positionV relativeFrom="paragraph"><wp:posOffset>` + voff + `</wp:posOffset></wp:positionV>` +
			ext + wrap + graphic + `</wp:anchor></w:drawing></w:r><w:r><w:t>Text</w:t></w:r></w:p>`
	}
	for _, tt := range []struct {
		name, body string
		want       []string
	}{
		{"square", anchor(`<wp:wrapSquare wrapText="bothSides"/>`, "0"), []string{
			"float: left; margin-left: -6pt; margin-right: 0pt; margin-bottom: 0pt; padding: 12pt 18pt 24pt 6pt; margin-top: -12pt",
		}},
		{"square lower", anchor(`<wp:wrapSquare wrapText="bothSides"/>`, "457200"), []string{
			"padding: 12pt 18pt 24pt 6pt; margin-top: 24pt",
		}},
		{"top and bottom", anchor(`<wp:wrapTopAndBottom/>`, "0"), []string{
			"display: block; margin-left: 0pt; margin-bottom: 24pt; width: 144pt",
		}},
		{"top and bottom lower", anchor(`<wp:wrapTopAndBottom/>`, "457200"), []string{
			"margin-top: 18pt; margin-bottom: 24pt; -ivy-float-position: block 36pt",
		}},
		{"inline", `<w:p><w:r><w:drawing><wp:inline>` + ext + picture + `</wp:inline></w:drawing></w:r></w:p>`, []string{
			`<span class="eff" style="display: inline-block; line-height: 0; overflow: hidden; margin: 12pt 18pt 24pt 6pt">`,
		}},
		{"inline group", `<w:p><w:r><w:drawing><wp:inline>` + ext + graphic + `</wp:inline></w:drawing></w:r></w:p>`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(tt.body))
			if tt.want == nil && strings.Contains(html, `class="eff"`) {
				t.Errorf("expected no room for the effects in the xhtml:\n%s", html)
			}
			for _, want := range tt.want {
				if !strings.Contains(html, want) {
					t.Errorf("expected %q in the xhtml:\n%s", want, html)
				}
			}
		})
	}
}

// TestTallTableHead checks that header rows that fill more than the page
// area do not repeat, and show once at the top of the table in a group that
// does not break, and that header rows that fit repeat on each page.
func TestTallTableHead(t *testing.T) {
	table := func(height int) string {
		row := `<w:tr><w:trPr><w:trHeight w:val="` + strconv.Itoa(height) + `"/><w:tblHeader/></w:trPr>` +
			`<w:tc><w:p><w:r><w:t>Head</w:t></w:r></w:p></w:tc></w:tr>`
		return `<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr><w:tblGrid><w:gridCol w:w="9000"/></w:tblGrid>` +
			row + row + `<w:tr><w:tc><w:p><w:r><w:t>Body</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p/>`
	}
	body := `<w:p><w:r><w:t>Before</w:t></w:r></w:p>` + table(7000) + `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if strings.Contains(html, "<thead>") {
		t.Errorf("expected no table head for header rows of 700 points, got:\n%s", html)
	}
	// the rows stay together, as Word keeps them
	if !strings.Contains(html, `<tbody style="break-inside: avoid">`) || strings.Count(html, "<tbody") != 2 {
		t.Errorf("expected the header rows in a group of their own that does not break, got:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(strings.Replace(body, table(7000), table(400), 1)))
	if !strings.Contains(html, "<thead>") {
		t.Errorf("expected a table head for header rows of 40 points, got:\n%s", html)
	}
}

// TestShapeFigure checks that a shape of Word with another geometry than a
// rectangle draws as a figure of internal/drawingml behind its text, and
// that a rectangle with a solid fill stays a box of the layout.
func TestShapeFigure(t *testing.T) {
	shape := func(geom string) string {
		return `<w:p><w:r><w:drawing><wp:inline><wp:extent cx="1270000" cy="1270000"/><wp:docPr id="1" name="S"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp>` +
			`<wps:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/></a:xfrm><a:prstGeom prst="` + geom + `"><a:avLst/></a:prstGeom>` +
			`<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></wps:spPr><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	}
	html, _ := convertHTML(t, fixture.DOCX(shape("star5")))
	if !strings.Contains(html, `src="ivy-object:shape`) {
		t.Errorf("expected a star as a figure, got:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(shape("rect")))
	if strings.Contains(html, `ivy-object:shape`) || !strings.Contains(html, "background-color") {
		t.Errorf("expected a rectangle as a box with a background, got:\n%s", html)
	}
}

// TestPageNumberStart checks that a section that starts its numbers of the
// pages again sets the counter of its first page, and that a field PAGE of a
// section with roman numbers counts in roman numbers.
func TestPageNumberStart(t *testing.T) {
	footer := fixture.WordXML("w:ftr", `<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r>`+
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`)
	body := `<w:p><w:r><w:t>Body</w:t></w:r></w:p><w:sectPr><w:footerReference w:type="default" r:id="rIdF"/>` +
		`<w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/>` +
		`<w:pgNumType w:fmt="lowerRoman" w:start="256"/></w:sectPr>`
	html, sheet := convertHTML(t, fixture.DOCX(body, fixture.WordPart{ID: "rIdF", Type: "footer", Name: "word/footer1.xml", Data: footer}))
	if !strings.Contains(sheet, "counter-set: page 256") {
		t.Errorf("expected the counter of the first page set to 256, got:\n%s", sheet)
	}
	if !strings.Contains(html, `class="pg pg-lower-roman"`) {
		t.Errorf("expected a field PAGE in roman numbers, got:\n%s", html)
	}
}

// TestDarkCellText checks that the text of the automatic color in a cell
// of a dark shading is white, as Word draws it, and that the text of a
// color of its own and the text after the table keep their colors.
func TestDarkCellText(t *testing.T) {
	cell := func(fill, run string) string {
		return `<w:tc><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="` + fill + `"/></w:tcPr><w:p>` + run + `</w:p></w:tc>`
	}
	body := `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr>` +
		cell("1F3864", `<w:r><w:t>Auto</w:t></w:r>`) +
		cell("1F3864", `<w:r><w:rPr><w:color w:val="FF0000"/></w:rPr><w:t>Red</w:t></w:r>`) +
		cell("FFFF00", `<w:r><w:t>Light</w:t></w:r>`) +
		`</w:tr></w:tbl><w:p><w:r><w:t>After</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	for word, want := range map[string]string{"Auto": "#ffffff", "Red": "rgba(255,0,0,1.000)", "Light": "#000000", "After": "#000000"} {
		i := strings.Index(html, ">"+word+"<")
		if i < 0 {
			t.Fatalf("expected %s in the xhtml:\n%s", word, html)
		}
		if j := strings.LastIndex(html[:i], "color: "); j < 0 || !strings.HasPrefix(html[j:], "color: "+want) {
			t.Errorf("%s: expected the color %s in the xhtml:\n%s", word, want, html)
		}
	}
}

// TestAnchorAfterBreak checks that a floating drawing after a page break of
// its paragraph goes into the part of the paragraph before the break, as
// Word anchors it to the first line of its paragraph, and that a drawing
// wider than its column ends at the edge of the page at the most.
func TestAnchorAfterBreak(t *testing.T) {
	anchor := `<w:r><w:drawing><wp:anchor distT="0" distB="0" distL="114300" distR="114300">` +
		`<wp:positionH relativeFrom="column"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		`<wp:extent cx="7620000" cy="635000"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
		`</wp:anchor></w:drawing></w:r>`
	body := `<w:p><w:r><w:t>One</w:t></w:r></w:p><w:p><w:r><w:br w:type="page"/></w:r>` + anchor + `</w:p>` +
		`<w:p><w:r><w:t>Two</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	i, j := strings.Index(html, "float: "), strings.Index(html, "break-before: page")
	if i < 0 || j < 0 || i > j {
		t.Errorf("expected the drawing before the page break, got:\n%s", html)
	}
	// 600 points wide in a column of 468 points, from the left of the
	// column: it moves left to end at the edge of the page, 72 points to
	// the right of the column
	if !strings.Contains(html, "float: right; margin-right: -72pt") {
		t.Errorf("expected the drawing to end at the edge of the page, got:\n%s", html)
	}
}

// TestContinuousHeaders checks that a continuous section with a header of
// its own stays on the page of the section before, and writes its header
// under the name of the default header at its start, so that the pages
// that it starts show it, as Word shows them.
func TestContinuousHeaders(t *testing.T) {
	header := func(text string) []byte {
		return fixture.WordXML("w:hdr", `<w:p><w:r><w:t>`+text+`</w:t></w:r></w:p>`)
	}
	sect := func(typ, rid string) string {
		return `<w:sectPr>` + typ + `<w:headerReference w:type="default" r:id="` + rid + `"/><w:pgSz w:w="12240" w:h="15840"/>` +
			`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`
	}
	body := `<w:p><w:pPr>` + sect("", "rIdH1") + `</w:pPr><w:r><w:t>One</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Two</w:t></w:r></w:p>` + sect(`<w:type w:val="continuous"/>`, "rIdH2")
	html, css := convertHTML(t, fixture.DOCX(body,
		fixture.WordPart{ID: "rIdH1", Type: "header", Name: "word/header1.xml", Data: header("First header")},
		fixture.WordPart{ID: "rIdH2", Type: "header", Name: "word/header2.xml", Data: header("Second header")}))
	if strings.Count(html, `style="page: s1`) != 2 || !strings.Contains(html, "-ivy-later-page: s2") {
		t.Errorf("expected both sections on the page s1, got:\n%s", html)
	}
	if strings.Count(html, `running(header-default)`) != 2 || !strings.Contains(html, "Second header") {
		t.Errorf("expected each section to write its default header, got:\n%s", html)
	}
	if !strings.Contains(css, "element(header-default)") {
		t.Errorf("expected the page to show the default header, got:\n%s", css)
	}
}

// TestHeaderDrawingPlace checks that a drawing of a header with square wrap
// has its place on the page, and that a drawing of a footer placed at the
// top of the bottom margin goes there (tdf124600b.docx and tdf164905.docx of
// LibreOffice).
func TestHeaderDrawingPlace(t *testing.T) {
	anchor := func(posV string) string {
		return `<w:p><w:r><w:drawing><wp:anchor distT="0" distB="0" distL="0" distR="0">` +
			`<wp:positionH relativeFrom="margin"><wp:posOffset>0</wp:posOffset></wp:positionH>` + posV +
			`<wp:extent cx="1270000" cy="127000"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="1" name="Box"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
			`</wp:anchor></w:drawing></w:r></w:p>`
	}
	part := func(root, posV string) []byte { return fixture.WordXML(root, anchor(posV)) }
	body := `<w:p><w:r><w:t>Body</w:t></w:r></w:p><w:sectPr><w:headerReference w:type="default" r:id="rIdH"/>` +
		`<w:footerReference w:type="default" r:id="rIdF"/><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="0" w:footer="720" w:gutter="0"/></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body,
		fixture.WordPart{ID: "rIdH", Type: "header", Name: "word/header1.xml",
			Data: part("w:hdr", `<wp:positionV relativeFrom="page"><wp:posOffset>1270000</wp:posOffset></wp:positionV>`)},
		fixture.WordPart{ID: "rIdF", Type: "footer", Name: "word/footer1.xml",
			Data: part("w:ftr", `<wp:positionV relativeFrom="bottomMargin"><wp:align>top</wp:align></wp:positionV>`)}))
	// 100 points from the top of the paper, with the header at its top
	if !strings.Contains(html, "position: absolute; left: 0pt; top: 100pt") {
		t.Errorf("expected the drawing of the header 100 points from the top of the paper, got:\n%s", html)
	}
	// at the top of the bottom margin, which is the top of the footer box
	// of 72 points, whose content is 36 points from the bottom
	if !strings.Contains(html, "position: absolute; left: 0pt; top: -36pt") {
		t.Errorf("expected the drawing of the footer at the top of the bottom margin, got:\n%s", html)
	}
}

// TestTableKeepsWithNext checks that a table whose last row starts each
// cell with a paragraph with w:keepNext stays on the page of the block
// after it, as in Word, and that a table with another first paragraph in
// its last row does not (poi/docx/bug65649.docx).
func TestTableKeepsWithNext(t *testing.T) {
	table := func(second string) string {
		return `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr>` +
			`<w:tc><w:p><w:pPr><w:keepNext/></w:pPr><w:r><w:t>One</w:t></w:r></w:p></w:tc>` +
			`<w:tc><w:p>` + second + `<w:r><w:t>Two</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p><w:r><w:t>After</w:t></w:r></w:p>`
	}
	for _, tt := range []struct {
		name, second string
		keep         bool
	}{
		{"all", `<w:pPr><w:keepNext/></w:pPr>`, true},
		{"one", ``, false},
		{"off", `<w:pPr><w:keepNext w:val="0"/></w:pPr>`, false},
		// Only the first paragraph of a cell counts
		// (poi/docx/form-footnotes.docx).
		{"first", `<w:pPr><w:keepNext/></w:pPr><w:r><w:t>Head</w:t></w:r></w:p><w:p>`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(table(tt.second)))
			_, start, _ := strings.Cut(html, "<table")
			start, _, _ = strings.Cut(start, ">")
			if got := strings.Contains(start, "break-after: avoid"); got != tt.keep {
				t.Errorf("keep = %t, want %t, in the xhtml:\n%s", got, tt.keep, html)
			}
		})
	}
}

// TestGridBefore checks that a row with w:gridBefore starts with an empty
// cell over the columns that it skips, so that its cells are in their
// columns of the grid, and that a row whose paragraphs keep with the next
// one stays with the next row (tdf104061-table-section-columns.docx of
// LibreOffice).
func TestGridBefore(t *testing.T) {
	cell := func(span, keep string) string {
		return `<w:tc><w:tcPr><w:gridSpan w:val="` + span + `"/></w:tcPr><w:p>` + keep + `<w:r><w:t>Cell</w:t></w:r></w:p></w:tc>`
	}
	body := `<w:tbl><w:tblGrid><w:gridCol w:w="1000"/><w:gridCol w:w="1000"/><w:gridCol w:w="1000"/></w:tblGrid>` +
		`<w:tr>` + cell("3", `<w:pPr><w:keepNext/></w:pPr>`) + `</w:tr>` +
		`<w:tr><w:trPr><w:gridBefore w:val="1"/></w:trPr>` + cell("2", "") + `</w:tr></w:tbl><w:p/>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	for _, want := range []string{`<tr style="break-after: avoid"><td colspan="3"`, `<tr><td colspan="1"></td><td colspan="2"`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestPageColor checks that the color of w:background fills the pages, as
// Word fills them in its PDF (tdf139549.docx of LibreOffice).
func TestPageColor(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + fixture.WordNamespaces + `>` +
		`<w:background w:color="FFFFCC"/><w:body><w:p><w:r><w:t>Text</w:t></w:r></w:p></w:body></w:document>`
	buf := fixture.Rezip(fixture.DOCX(""), fixture.Entry{Name: "word/document.xml", Data: []byte(doc)})
	_, css := convertHTML(t, buf)
	if !strings.Contains(css, "background-color: rgba(255,255,204,1.000)") {
		t.Errorf("expected the color of the pages in the style sheet:\n%s", css)
	}
}

// TestColumnDrawingNoWrap checks that a drawing without wrap at a position
// from the column, in a section of two columns, starts at the start of the
// lines of its paragraph, so that it is in the column of its paragraph,
// and not at a place from the page area, which is the first column
// (tdf104061-table-section-columns.docx of LibreOffice).
func TestColumnDrawingNoWrap(t *testing.T) {
	body := func(cols string) string {
		return `<w:p><w:pPr><w:ind w:left="400"/></w:pPr><w:r><w:drawing><wp:anchor distT="0" distB="0" distL="0" distR="0">` +
			`<wp:positionH relativeFrom="column"><wp:posOffset>1270000</wp:posOffset></wp:positionH>` +
			`<wp:positionV relativeFrom="paragraph"><wp:posOffset>127000</wp:posOffset></wp:positionV>` +
			`<wp:extent cx="635000" cy="635000"/><wp:wrapNone/><wp:docPr id="1" name="Picture 1"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
			`</wp:anchor></w:drawing></w:r><w:r><w:t>Text</w:t></w:r></w:p>` +
			`<w:sectPr><w:pgSz w:w="12240" w:h="15840"/>` +
			`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/>` +
			`<w:cols w:num="` + cols + `" w:space="720"/></w:sectPr>`
	}
	for _, tt := range []struct {
		name, cols, want string
	}{
		// 100 points from the column, less the indent of 20 points
		{"columns", "2", "position: absolute; margin-left: 80pt; -ivy-static-top: block; margin-top: 10pt"},
		{"one column", "1", "position: absolute; left: 100pt; margin-top: 10pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(body(tt.cols)))
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the xhtml:\n%s", tt.want, html)
			}
		})
	}
}

// TestFooterDistance checks that a footer is at its distance from the
// bottom of the paper, as in Word, also when the bottom margin is smaller,
// so that the layout grows the margin for it (poi/docx/stress016.docx).
func TestFooterDistance(t *testing.T) {
	footer := fixture.WordXML("w:ftr", `<w:p><w:r><w:t>Footer</w:t></w:r></w:p>`)
	body := `<w:p><w:r><w:t>Body</w:t></w:r></w:p><w:sectPr><w:footerReference w:type="default" r:id="rIdF"/><w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="240" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>`
	_, css := convertHTML(t, fixture.DOCX(body, fixture.WordPart{ID: "rIdF", Type: "footer", Name: "word/footer1.xml", Data: footer}))
	if !strings.Contains(css, "padding-bottom: 36pt") {
		t.Errorf("expected the footer 36 points from the bottom of the paper:\n%s", css)
	}
}

// TestSplitRowBorders checks that the borders of a cell that a page break
// splits are drawn on both pages, as Word draws the bottom border of the
// part of the row on page 2 and the top border of its part on page 3 of
// libreoffice/docx/floattable-next-leaf-in-section.docx.
func TestSplitRowBorders(t *testing.T) {
	var lines strings.Builder
	for range 80 {
		lines.WriteString(`<w:p><w:r><w:t>Line</w:t></w:r></w:p>`)
	}
	body := `<w:tbl><w:tblPr><w:tblBorders><w:top w:val="single" w:sz="16" w:color="000000"/>` +
		`<w:bottom w:val="single" w:sz="16" w:color="000000"/></w:tblBorders></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="6000"/></w:tblGrid><w:tr><w:tc>` + lines.String() + `</w:tc></w:tr></w:tbl><w:p/>` + letterSection
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	// The part of the row on page 2 starts at the top of the page area,
	// at 72 points, with the border above it.
	if box := inkBox(render(t, d, 1), image.Rect(90, 60, 300, 80)); box.Dx() < 200 || box.Dy() > 4 {
		t.Errorf("expected the top border of the split cell at the top of page 2, got the ink %v", box)
	}
	// The part on page 1 ends with the border below it, above the bottom
	// of the page area at 720 points.
	if box := inkBox(render(t, d, 0), image.Rect(200, 600, 300, 725)); box.Dx() < 90 || box.Min.Y < 700 {
		t.Errorf("expected the bottom border of the split cell at the bottom of page 1, got the ink %v", box)
	}
}

// TestExactRowClip checks that the content of a cell of a row of an exact
// height is cut at the bottom of the row, as Word cuts the empty
// paragraphs of 15 points in the rows of 22 points of
// poi/docx/stress001.docx, and that the next block starts below the row.
// The row takes the bottom margin of its cell below its height.
func TestExactRowClip(t *testing.T) {
	p := `<w:p><w:r><w:rPr><w:sz w:val="30"/></w:rPr><w:t>Line</w:t></w:r></w:p>`
	body := `<w:tbl><w:tblPr><w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/></w:tblCellMar></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="4000"/></w:tblGrid><w:tr><w:trPr><w:trHeight w:hRule="exact" w:val="400"/></w:trPr>` +
		`<w:tc>` + p + p + p + `</w:tc></w:tr></w:tbl><w:p><w:r><w:t>After</w:t></w:r></w:p>` + letterSection
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, `<div style="max-height: 18pt; overflow: hidden">`) {
		t.Errorf("expected the content of the cell in a box of 18 points that cuts it:\n%s", html)
	}
	d, err := Open(t.Context(), bytes.NewReader(fixture.DOCX(body)))
	if err != nil {
		t.Fatal(err)
	}
	// The row is 22 points high, from 72 to 94 points. Without the cut,
	// the three lines of 15 points end below 120 points.
	if box := inkBox(render(t, d, 0), image.Rect(72, 60, 400, 140)); box.Max.Y > 106 {
		t.Errorf("expected the row and the next line to end above 106 points, got the ink %v", box)
	}
}

// TestClearBreakParagraph checks that a paragraph whose only content is a
// break that clears the floats goes below the float before it, as the
// paragraph after the table with a left indent of page 2 of
// aspose/docx/rendering.docx does in Word.
func TestClearBreakParagraph(t *testing.T) {
	float := `<w:p><w:r><w:drawing><wp:anchor behindDoc="0" distL="0" distR="0" distT="0" distB="0">` +
		`<wp:positionH relativeFrom="column"><wp:posOffset>2540000</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		`<wp:extent cx="635000" cy="635000"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
		`</wp:anchor></w:drawing></w:r><w:r><w:t>Text</w:t></w:r></w:p>`
	for _, tt := range []struct {
		name, clear, want string
	}{
		{"all", "all", "clear: both"},
		{"left", "left", "clear: left"},
		{"none", "none", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := float + `<w:p><w:r><w:br w:type="textWrapping" w:clear="` + tt.clear + `"/></w:r></w:p><w:p><w:r><w:t>After</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(body))
			if tt.want == "" && strings.Contains(html, "clear: ") || tt.want != "" && !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the xhtml:\n%s", tt.want, html)
			}
		})
	}
}

// TestFloatsOnlyLine checks that the line of a paragraph that shows only a
// drawing that floats has the font of the mark of the paragraph, as in
// Word, where the paragraph of the text box "AS" of
// tdf158349-sd-tstream-state-stack.docx of LibreOffice has the height of a
// line of 18 points.
func TestFloatsOnlyLine(t *testing.T) {
	body := `<w:p><w:pPr><w:rPr><w:sz w:val="36"/></w:rPr></w:pPr><w:r><w:drawing><wp:anchor behindDoc="1" distL="0" distR="0" distT="0" distB="0">` +
		`<wp:positionH relativeFrom="margin"><wp:align>left</wp:align></wp:positionH>` +
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		`<wp:extent cx="361666" cy="293427"/><wp:wrapNone/><wp:docPr id="1" name="Text Box 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp>` +
		`<wps:spPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></wps:spPr>` +
		`<wps:txbx><w:txbxContent><w:p><w:r><w:t>AS</w:t></w:r></w:p></w:txbxContent></wps:txbx><wps:bodyPr><a:noAutofit/></wps:bodyPr></wps:wsp>` +
		`</a:graphicData></a:graphic></wp:anchor></w:drawing></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	_, p, _ := strings.Cut(html, "<p ")
	p, _, _ = strings.Cut(p, ">")
	if !strings.Contains(p, "font-size: 18pt") {
		t.Errorf("expected the paragraph with the size of its mark, got <p %s>", p)
	}
}

// TestTextBoxHeight checks that a text box keeps its height, as Word
// keeps it, unless a:spAutoFit makes it as high as its text.
func TestTextBoxHeight(t *testing.T) {
	box := func(fit string) string {
		return `<w:p><w:r><w:drawing><wp:inline distL="0" distR="0" distT="0" distB="0"><wp:extent cx="635000" cy="254000"/><wp:docPr id="1" name="Text Box 1"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp>` +
			`<wps:spPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></wps:spPr>` +
			`<wps:txbx><w:txbxContent><w:p><w:r><w:t>Box</w:t></w:r></w:p></w:txbxContent></wps:txbx><wps:bodyPr>` + fit + `</wps:bodyPr></wps:wsp>` +
			`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	}
	for _, tt := range []struct {
		name, fit, want string
	}{
		{"no fit", `<a:noAutofit/>`, "; height: 20pt"},
		{"fit", `<a:spAutoFit/>`, "min-height: 20pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(box(tt.fit)))
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the xhtml:\n%s", tt.want, html)
			}
		})
	}
}

// TestComplexScriptLine checks that a paragraph of runs of complex script
// takes their font cs and their size w:szCs for its lines, so that a line
// of an exact height does not grow, as the Arabic text of
// poi/docx/stress011.docx shows.
func TestComplexScriptLine(t *testing.T) {
	body := `<w:p><w:pPr><w:bidi/><w:spacing w:line="380" w:lineRule="exact"/></w:pPr>` +
		`<w:r><w:rPr><w:rFonts w:cs="Arial"/><w:sz w:val="20"/><w:szCs w:val="30"/><w:rtl/></w:rPr><w:t>نص عربي</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	_, p, _ := strings.Cut(html, "<p ")
	p, _, _ = strings.Cut(p, ">")
	if !strings.Contains(p, "font-size: 15pt") || !strings.Contains(p, "Arial") {
		t.Errorf("expected the paragraph with the font cs of 15 points, got <p %s>", p)
	}
}

// TestMarginDrawing checks that a drawing with square wrap in the margin
// beside the column, at a place of the mc:Fallback of an
// mc:AlternateContent, does not narrow the lines, as the contact details
// of poi/docx/60316.docx in Word, and that a drawing that reaches the
// column still floats.
func TestMarginDrawing(t *testing.T) {
	anchor := func(x string) string {
		return `<w:p><w:r><w:drawing><wp:anchor xmlns:wp14="http://schemas.microsoft.com/office/word/2010/wordprocessingDrawing" behindDoc="0" distL="91440" distR="91440" distT="0" distB="0">` +
			`<mc:AlternateContent><mc:Choice Requires="wp14"><wp:positionH relativeFrom="page"><wp14:pctPosHOffset>5900</wp14:pctPosHOffset></wp:positionH></mc:Choice>` +
			`<mc:Fallback><wp:positionH relativeFrom="page"><wp:posOffset>` + x + `</wp:posOffset></wp:positionH></mc:Fallback></mc:AlternateContent>` +
			`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
			`<wp:extent cx="635000" cy="635000"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="1" name="Picture 1"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
			`</wp:anchor></w:drawing></w:r><w:r><w:t>Text</w:t></w:r></w:p>` + letterSection
	}
	for _, tt := range []struct {
		name, x, want string
	}{
		// 12 points from the page, 50 points wide, in the margin of 72
		{"margin", "152400", "position: absolute; left: -60pt"},
		// 60 points from the page reaches the column
		{"column", "762000", "float: left"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(anchor(tt.x)))
			if !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the xhtml:\n%s", tt.want, html)
			}
		})
	}
}

// TestContextualSpacingShading checks that two paragraphs of the same
// style, with the same shading and with w:contextualSpacing, keep no
// spacing between them in their shading, as the first two paragraphs of
// libreoffice/docx/tdf97090.docx in Word.
func TestContextualSpacingShading(t *testing.T) {
	para := `<w:p><w:pPr><w:contextualSpacing w:val="true"/><w:spacing w:before="120" w:after="120"/>` +
		`<w:shd w:val="clear" w:color="auto" w:fill="FFFFFF"/></w:pPr><w:r><w:t>Text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(para+para))
	if strings.Contains(html, "padding-bottom") {
		t.Errorf("expected no spacing between the paragraphs in the xhtml:\n%s", html)
	}
}

// TestTextFrame checks that a frame at the top of the text after it, at
// the right of the margin, floats at the right with the width of its text,
// as the number of the page in the header of
// poi/docx/word-with-attachments.docx, and that a frame at a position from
// the text below it does not.
func TestTextFrame(t *testing.T) {
	for _, tt := range []struct {
		name, y string
		want    bool
	}{
		{"top", "1", true},
		{"below", "720", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:pPr><w:framePr w:wrap="around" w:vAnchor="text" w:hAnchor="margin" w:xAlign="right" w:y="` + tt.y + `"/></w:pPr>` +
				`<w:r><w:t>1</w:t></w:r></w:p><w:p><w:r><w:t>Text</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(body))
			if got := strings.Contains(html, `<div class="frame" style="float: right; margin-left: 0pt">`); got != tt.want {
				t.Errorf("float = %t, want %t, in the xhtml:\n%s", got, tt.want, html)
			}
		})
	}
}

// TestAnchorTextIndent checks that a floating drawing and a floating VML
// shape do not take the indent of the first line of their paragraph. In
// libreoffice/docx/tdf97090.docx, the picture in a paragraph with an
// indent of 18 points is at the offset from its column in Word.
func TestAnchorTextIndent(t *testing.T) {
	ind := `<w:pPr><w:ind w:firstLine="360"/></w:pPr>`
	for _, tt := range []struct {
		name, run string
	}{
		{"drawing", `<w:r><w:drawing><wp:anchor behindDoc="0" distL="0" distR="0" distT="0" distB="0">` +
			`<wp:positionH relativeFrom="column"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
			`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
			`<wp:extent cx="635000" cy="635000"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="1" name="Picture 1"/>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic>` +
			`</wp:anchor></w:drawing></w:r>`},
		{"vml", `<w:r><w:pict><v:rect style="position:absolute;margin-left:0;margin-top:0;width:50pt;height:50pt;z-index:1" fillcolor="red"/></w:pict></w:r>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(`<w:p>`+ind+tt.run+`<w:r><w:t>Text</w:t></w:r></w:p>`))
			_, span, ok := strings.Cut(html, "<span ")
			span, _, _ = strings.Cut(span, ">")
			if !ok || !strings.Contains(span, "text-indent: 0") {
				t.Errorf("expected the box without the indent, got <span %s> in the xhtml:\n%s", span, html)
			}
		})
	}
}

// TestBorderLines checks that the borders of two widths of a paragraph, a
// cell and a page have the width of their lines, and the lines of Word,
// from the outside in, as the PDF files of Word of
// pie-chart-data-labels.docx and all-gaps-word.rtf draw them (D99). The
// thick line of thickThin is inside.
func TestBorderLines(t *testing.T) {
	body := `<w:p><w:pPr><w:pBdr><w:top w:val="thinThickSmallGap" w:sz="24" w:space="1" w:color="FF0000"/></w:pBdr></w:pPr>` +
		`<w:r><w:t>a</w:t></w:r></w:p>` +
		`<w:tbl><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/>` +
		`<w:tcBorders><w:top w:val="thickThinMediumGap" w:sz="24" w:space="0" w:color="auto"/></w:tcBorders></w:tcPr>` +
		`<w:p><w:r><w:t>b</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:r><w:t>c</w:t></w:r></w:p>` +
		`<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/>` +
		`<w:pgBorders><w:left w:val="thinThickThinLargeGap" w:sz="24" w:space="24" w:color="auto"/></w:pgBorders></w:sectPr>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	for _, want := range []string{
		"border-top: 4.5pt double",
		"-ivy-border-top-lines: 3pt 0.75pt 0.75pt",
		"border-top: 6pt double",
		"-ivy-border-top-lines: 1.5pt 1.5pt 3pt",
		"border-left: 9pt double",
		"-ivy-border-left-lines: 0.75pt 3pt 1.5pt 3pt 0.75pt",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	for _, tt := range []struct {
		val   string
		width float64
		style string
	}{
		{"thinThickSmallGap 24 0 auto", 4.5, "double"},
		{"thickThinLargeGap 24 0 auto", 5.25, "double"},
		{"thinThickThinMediumGap 24 0 auto", 9, "double"},
		{"double 24 0 auto", 9, "double"},
	} {
		if w, s := borderLine(tt.val); w != tt.width || s != tt.style {
			t.Errorf("%s: got %g %s, want %g %s", tt.val, w, s, tt.width, tt.style)
		}
	}
}

// TestBidiRunsLTR checks that the runs without w:rtl of a paragraph of
// w:bidi are in one span from left to right, which the layout draws as an
// isolate, as Word does, and that a run with w:rtl and a run of Hebrew text
// close it.
func TestBidiRunsLTR(t *testing.T) {
	rtl := `<w:r><w:rPr><w:rtl/></w:rPr><w:t xml:space="preserve">نص </w:t></w:r>`
	body := `<w:p><w:pPr><w:bidi/></w:pPr>` + rtl +
		`<w:r><w:t xml:space="preserve">Hello </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>world.</w:t></w:r>` + rtl +
		`<w:r><w:t>12</w:t></w:r><w:r><w:t>שלום</w:t></w:r><w:r><w:t>a</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>plain</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	span := `<span style="direction: ltr">`
	if got := strings.Count(html, span); got != 3 {
		t.Errorf("expected 3 spans from left to right, got %d in %s", got, html)
	}
	if !strings.Contains(html, span+`Hello <span style="font-weight: bold">world.</span></span>`) {
		t.Errorf("expected the two runs from left to right in one span, got %s", html)
	}
	if !strings.Contains(html, span+"12</span>שלום"+span+"a</span>") {
		t.Errorf("expected the Hebrew run outside the spans, got %s", html)
	}
}

// TestRTLRunsJoin checks that runs with w:rtl that look the same are one
// span, so that their Arabic letters join, as in the table of contents of
// poi/docx/stress004.docx, and that a run of another look starts another.
func TestRTLRunsJoin(t *testing.T) {
	run := func(rpr, s string) string {
		return `<w:r><w:rPr>` + rpr + `<w:rtl/></w:rPr><w:t>` + s + `</w:t></w:r>`
	}
	body := `<w:p><w:pPr><w:bidi/></w:pPr>` + run(`<w:rFonts w:hint="eastAsia"/>`, "پ") +
		`<w:proofErr w:type="spellStart"/>` + run(`<w:rFonts w:hint="cs"/>`, "ی") + run("", "شگفتار") +
		run("<w:b/><w:bCs/>", "تدبر") + `</w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, ">پیشگفتار<") {
		t.Errorf("expected the three runs in one span, got %s", html)
	}
	if strings.Contains(html, "پیشگفتارتدبر") {
		t.Errorf("expected the bold run in a span of its own, got %s", html)
	}
}
