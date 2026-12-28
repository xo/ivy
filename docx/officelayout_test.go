package docx

import (
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestEmptyParagraphTabs checks that the tab stops of an empty paragraph
// do not count as content, so the paragraph takes the size of its mark,
// as the spacer paragraphs of 4 points of poi/docx/form-footnotes.docx do.
func TestEmptyParagraphTabs(t *testing.T) {
	body := `<w:p><w:pPr><w:tabs><w:tab w:val="clear" w:pos="4320"/></w:tabs><w:rPr><w:sz w:val="8"/></w:rPr></w:pPr></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "font-size: 4pt") {
		t.Errorf("expected the size of the mark, 4pt:\n%s", html)
	}
}

// TestMarkerTabStop checks that the text after a number starts at a tab
// stop before the left indent, as on page 1 of
// poi/docx/form-footnotes.docx.
func TestMarkerTabStop(t *testing.T) {
	numbering := fixture.WordPart{ID: "rIdN", Type: "numbering", Name: "word/numbering.xml", Data: fixture.WordXML("w:numbering",
		`<w:abstractNum w:abstractNumId="5"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="-"/>`+
			`<w:pPr><w:tabs><w:tab w:val="num" w:pos="360"/></w:tabs><w:ind w:left="360" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum>`+
			`<w:num w:numId="9"><w:abstractNumId w:val="5"/></w:num>`)}
	for _, tt := range []struct {
		name, tabs, want string
	}{
		{"indent", ``, "-ivy-tab-stops: 18pt left"},
		{"tab", `<w:tabs><w:tab w:val="clear" w:pos="360"/><w:tab w:val="num" w:pos="252"/></w:tabs>`, "-ivy-tab-stops: 12.6pt left, 18pt left"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="9"/></w:numPr>` + tt.tabs + `</w:pPr><w:r><w:t>Text</w:t></w:r></w:p>`
			html, _ := convertHTML(t, fixture.DOCX(body, numbering))
			if !strings.Contains(html, tt.want) || !strings.Contains(html, "-"+tabEnd+"Text") {
				t.Errorf("expected %q and the tab after the number:\n%s", tt.want, html)
			}
		})
	}
}

// TestTablePropertyExceptions checks that the borders of w:tblPrEx replace
// those of the table in their row, as in the rows of
// poi/docx/form-footnotes.docx.
func TestTablePropertyExceptions(t *testing.T) {
	cell := `<w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc>`
	body := `<w:tbl><w:tblPr><w:tblBorders><w:insideV w:val="single" w:sz="8" w:space="0" w:color="auto"/></w:tblBorders></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid>` +
		`<w:tr>` + cell + cell + `</w:tr>` +
		`<w:tr><w:tblPrEx><w:tblBorders><w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/></w:tblBorders></w:tblPrEx>` + cell + cell + `</w:tr></w:tbl>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	rows := strings.Split(html, "<tr")
	if len(rows) != 3 {
		t.Fatalf("expected two rows:\n%s", html)
	}
	if !strings.Contains(rows[1], "border-right: 1pt solid") {
		t.Errorf("expected the inside border in the first row:\n%s", rows[1])
	}
	if strings.Contains(rows[2], "border-right") || strings.Contains(rows[2], "border-left") {
		t.Errorf("expected no inside border in the row with the exceptions:\n%s", rows[2])
	}
}

// tableNormalPart is a styles.xml that has only the default table style
// of Word, Normal Table, with its cell margins of 108 twips.
var tableNormalPart = fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
	`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:tblPr>`+
		`<w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>`)}

// TestTableCellMarginsDefault checks that a table of a document without a
// default table style has cells without margins, and that the default
// style gives them 108 twips, also without w:tblCellMar, as in Word.
func TestTableCellMarginsDefault(t *testing.T) {
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	styles := func(inner string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles", inner)}
	}
	for _, tt := range []struct {
		name  string
		parts []fixture.WordPart
		want  bool
	}{
		{"no styles", nil, false},
		{"default style", []fixture.WordPart{tableNormalPart}, true},
		{"default style without margins", []fixture.WordPart{styles(`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/></w:style>`)}, true},
		{"style that is not the default", []fixture.WordPart{styles(`<w:style w:type="table" w:styleId="Grid"><w:name w:val="Normal Table"/><w:tblPr>` +
			`<w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>`)}, false},
	} {
		html, _ := convertHTML(t, fixture.DOCX(body, tt.parts...))
		if got := strings.Contains(html, "padding-left: 5.4pt"); got != tt.want {
			t.Errorf("%s: cell margin = %t, want %t:\n%s", tt.name, got, tt.want, html)
		}
	}
}

// TestTableIndentCompat checks that Word 2013 and later put the edge of a
// table at its indent, and earlier versions put the text of its first
// cell there (libreoffice/docx/landscape-a4-table.docx).
func TestTableIndentCompat(t *testing.T) {
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	settings := func(mode string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings",
			`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="`+mode+`"/></w:compat>`)}
	}
	html, _ := convertHTML(t, fixture.DOCX(body, settings("14"), tableNormalPart))
	if !strings.Contains(html, "margin-left: -5.4pt") {
		t.Errorf("expected the table a cell margin to the left in mode 14:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(body, settings("15"), tableNormalPart))
	if strings.Contains(html, "margin-left: -5.4pt") {
		t.Errorf("expected the table at the margin in mode 15:\n%s", html)
	}
}

// TestFloatTableCompat checks that Word 2013 and later put the edge of a
// floating table at its tblpX, and earlier versions put the text of its
// first cell there.
func TestFloatTableCompat(t *testing.T) {
	body := `<w:tbl><w:tblPr><w:tblpPr w:vertAnchor="margin" w:horzAnchor="margin" w:tblpX="1440" w:tblpY="1440"/>` +
		`<w:tblW w:w="4320" w:type="dxa"/></w:tblPr><w:tblGrid><w:gridCol w:w="4320"/></w:tblGrid>` +
		`<w:tr><w:tc><w:p><w:r><w:t>T</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p/>`
	settings := func(mode string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings",
			`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="`+mode+`"/></w:compat>`)}
	}
	html, _ := convertHTML(t, fixture.DOCX(body, settings("14"), tableNormalPart))
	if !strings.Contains(html, " 66.6pt;") {
		t.Errorf("expected the table a cell margin to the left of tblpX in mode 14:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(body, settings("15")))
	if strings.Contains(html, "66.6pt") || !strings.Contains(html, " 72pt;") {
		t.Errorf("expected the table at tblpX in mode 15:\n%s", html)
	}
	// Word puts the edge of the table of a file that names no mode at
	// tblpX too (docx/testdata/float-t-*.docx).
	html, _ = convertHTML(t, fixture.DOCX(body))
	if strings.Contains(html, "66.6pt") || !strings.Contains(html, " 72pt;") {
		t.Errorf("expected the table at tblpX without a mode:\n%s", html)
	}
	// In mode 14, a table at the right ends its right cell margin past
	// the margin, as Word 2024 on the Windows VM puts the table of
	// libreoffice/docx/tdf97090.docx, and in mode 15 it ends at the
	// margin.
	right := strings.Replace(body, `w:tblpX="1440"`, `w:tblpXSpec="right"`, 1)
	html, _ = convertHTML(t, fixture.DOCX(right, settings("14"), tableNormalPart))
	if !strings.Contains(html, "float: right; margin: 0pt -5.4pt") {
		t.Errorf("expected the table a cell margin past the right margin in mode 14:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(right, settings("15")))
	if !strings.Contains(html, "float: right; margin: 0pt 0pt") {
		t.Errorf("expected the table at the right margin in mode 15:\n%s", html)
	}
}

// TestRunBorderOutline checks that the runs of the same border have one
// border around them, as on page 1 of aspose/docx/rendering.docx, and that
// w:outline draws the outlines of the glyphs.
func TestRunBorderOutline(t *testing.T) {
	bdr := `<w:bdr w:val="single" w:sz="8" w:space="0" w:color="FF0000"/>`
	body := `<w:p><w:r><w:t xml:space="preserve">and </w:t></w:r>` +
		`<w:r><w:rPr>` + bdr + `</w:rPr><w:t>borders,</w:t></w:r><w:proofErr w:type="spellStart"/>` +
		`<w:r><w:rPr>` + bdr + `</w:rPr><w:t xml:space="preserve"> and more</w:t></w:r>` +
		`<w:r><w:rPr><w:outline/><w:sz w:val="36"/></w:rPr><w:t>Hollow</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	// The padding holds the rest of a single line of 10 points, which is
	// 1.17 em high.
	first := `border: 1pt solid rgba(255,0,0,1.000); padding: 0.85pt 0pt; border-right: none; padding-right: 0">borders,`
	second := `border: 1pt solid rgba(255,0,0,1.000); padding: 0.85pt 0pt; border-left: none; padding-left: 0"> and more`
	for _, want := range []string{first, second, "-ivy-text-outline: 0.25pt\">Hollow"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q:\n%s", want, html)
		}
	}
}

// TestRunBorderDrawing checks that the border of a run goes around its
// inline drawing, at the distance of the border, and not around a line of
// the font, as on page 2 of libreoffice/docx/pie-chart-data-labels.docx.
func TestRunBorderDrawing(t *testing.T) {
	img := fixture.WordPart{ID: "rIdI", Type: "image", Name: "word/media/a.png", Data: fixture.PNG(4, 4, color.White)}
	body := `<w:p><w:r><w:rPr><w:bdr w:val="thinThickSmallGap" w:sz="24" w:space="2" w:color="000080" w:frame="1"/></w:rPr>` +
		`<w:drawing><wp:inline><wp:extent cx="1270000" cy="635000"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>` +
		`<pic:blipFill><a:blip r:embed="rIdI"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, img))
	want := `<span class="bdr" style="display: inline-block; line-height: 0; text-indent: 0; border: 4.5pt double rgba(0,0,128,1.000); padding: 2pt; -ivy-border-top-lines: 3pt 0.75pt 0.75pt`
	if !strings.Contains(html, want) {
		t.Errorf("expected %q:\n%s", want, html)
	}
}

// TestRowHeightMargins checks that a row of a least height takes the top
// and the bottom margins of its cells on top of that height, as Word does
// in poi/docx/landscape-letter.docx, and that a row of an exact height
// takes only the bottom margin, as Word 2024 on the Windows VM does. A row
// of a least height also gives -ivy-row-split: height.
func TestRowHeightMargins(t *testing.T) {
	row := func(rule string) string {
		return `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:trPr><w:trHeight w:val="282"` + rule + `/></w:trPr>` +
			`<w:tc><w:tcPr><w:tcMar><w:top w:w="39" w:type="dxa"/><w:bottom w:w="39" w:type="dxa"/></w:tcMar></w:tcPr>` +
			`<w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	}
	html, _ := convertHTML(t, fixture.DOCX(row("")))
	if !strings.Contains(html, `<tr style="-ivy-row-split: height; height: 18pt">`) {
		t.Errorf("expected a row of 14.1 + 3.9 points:\n%s", html)
	}
	html, _ = convertHTML(t, fixture.DOCX(row(` w:hRule="exact"`)))
	if !strings.Contains(html, `<tr style="height: 16.05pt">`) {
		t.Errorf("expected a row of 14.1 + 1.95 points:\n%s", html)
	}
}

// TestRowHeightBorders checks that a row of a least height takes the
// halves of the borders above and below it on top of that height, so that
// the height is between the borders, as Word does on page 1 of
// poi/docx/form-footnotes.docx, and that a row of an exact height holds
// the border above it and not the border below it, as Word 2024 on the
// Windows VM does.
func TestRowHeightBorders(t *testing.T) {
	table := func(rule string) string {
		row := `<w:tr><w:trPr><w:trHeight w:val="602"` + rule + `/></w:trPr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr>`
		return `<w:tbl><w:tblPr><w:tblBorders><w:top w:val="double" w:sz="6" w:space="0" w:color="auto"/>` +
			`<w:insideH w:val="single" w:sz="6" w:space="0" w:color="auto"/></w:tblBorders></w:tblPr>` +
			`<w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid>` + row + row + row + `</w:tbl>`
	}
	html, _ := convertHTML(t, fixture.DOCX(table("")))
	// The first row has the double border of 2.25 points above it, the
	// second row the borders of 0.75 point, and the last row no border
	// below it.
	for _, want := range []string{`<tr style="-ivy-row-split: height; height: 31.6pt">`, `<tr style="-ivy-row-split: height; height: 30.85pt">`, `<tr style="-ivy-row-split: height; height: 30.48pt">`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q:\n%s", want, html)
		}
	}
	html, _ = convertHTML(t, fixture.DOCX(table(` w:hRule="exact"`)))
	// The layout puts half of each border in each row, so the first row
	// gives back half of the double border above it and takes half of
	// the border below it, and the last row has no border below it.
	for _, want := range []string{`<tr style="height: 29.35pt">`, `<tr style="height: 30.1pt">`, `<tr style="height: 29.73pt">`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q:\n%s", want, html)
		}
	}
}

// TestPictureLines checks that a paragraph of pictures and breaks takes
// the font of its runs, not of its style, and puts its pictures at the
// bottom of their lines, as the banner on page 9 of poi/docx/drawing.docx.
func TestPictureLines(t *testing.T) {
	run := `<w:r><w:rPr><w:sz w:val="17"/></w:rPr>`
	body := `<w:p>` + strings.Replace(inlineImage, "<w:r>", run, 1) + run + `<w:br/></w:r>` +
		strings.Replace(inlineImage, "<w:r>", run, 1) + `</w:p><w:p>` + inlineImage + `<w:r><w:t>text</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, imagePart))
	// The second paragraph has text, so its picture stays on the baseline.
	if strings.Count(html, `<p class="pictures" style="`) != 1 || !strings.Contains(html, "font-size: 8.5pt") {
		t.Errorf("expected one paragraph of pictures of 8.5 points:\n%s", html)
	}
	// A picture in mc:AlternateContent is in its run too, as in the header
	// of poi/docx/stress017.docx.
	alternate := strings.Replace(strings.Replace(inlineImage, "<w:drawing>", `<mc:AlternateContent><mc:Choice Requires="wpg"><w:drawing>`, 1),
		"</w:drawing>", `</w:drawing></mc:Choice><mc:Fallback><w:pict/></mc:Fallback></mc:AlternateContent>`, 1)
	html, _ = convertHTML(t, fixture.DOCX(`<w:p>`+alternate+`</w:p>`, imagePart))
	if !strings.Contains(html, `<p class="pictures" style="`) {
		t.Errorf("expected a paragraph of pictures for a picture of mc:AlternateContent:\n%s", html)
	}
}

// TestHorizontalRule checks that a horizontal line of Word draws as a box
// of the width of the column, as on page 1 of poi/docx/drawing.docx.
func TestHorizontalRule(t *testing.T) {
	body := `<w:p><w:r><w:pict><v:rect style="width:0;height:1.5pt" o:hralign="center" o:hrstd="t" o:hr="t" fillcolor="#aca899" stroked="f"/></w:pict></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body))
	if !strings.Contains(html, "width: 100%; height: 1.5pt; background-color: rgba(172,168,153,1.000)") {
		t.Errorf("expected a line of the width of the column:\n%s", html)
	}
}

// TestVMLPicture checks that a VML picture at a position on the page is a
// box at that position, behind the text, as on page 4 of
// aspose/docx/rendering.docx. The box holds its line, whose middle is on
// the outline of the picture.
func TestVMLPicture(t *testing.T) {
	img := fixture.WordPart{ID: "rIdI", Type: "image", Name: "word/media/a.png", Data: fixture.PNG(4, 4, color.White)}
	body := `<w:p><w:r><w:pict><v:shape style="position:absolute;margin-left:486pt;margin-top:27pt;width:101.25pt;height:101.25pt;z-index:-2;` +
		`mso-position-horizontal-relative:page;mso-position-vertical-relative:page" stroked="t"><v:imagedata r:id="rIdI"/></v:shape></w:pict></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, img))
	for _, want := range []string{"position: absolute", "z-index: -1", "width: 102pt", "border: 0.75pt solid #000000", `<img src="`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q:\n%s", want, html)
		}
	}
}

// TestRowTopMargin checks that every cell of a row takes the largest top
// margin of the row, as Word 2024 on the Windows VM puts the text of every
// cell below it.
func TestRowTopMargin(t *testing.T) {
	doc := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr>` +
		`<w:tc><w:tcPr><w:tcMar><w:top w:w="720" w:type="dxa"/></w:tcMar></w:tcPr><w:p><w:r><w:t>Left</w:t></w:r></w:p></w:tc>` +
		`<w:tc><w:tcPr><w:tcMar><w:top w:w="100" w:type="dxa"/></w:tcMar></w:tcPr><w:p><w:r><w:t>Right</w:t></w:r></w:p></w:tc>` +
		`</w:tr></w:tbl>`
	html, _ := convertHTML(t, fixture.DOCX(doc))
	if n := strings.Count(html, "padding-top: 36pt"); n != 2 {
		t.Errorf("expected 2 cells with a top margin of 36 points, got %d:\n%s", n, html)
	}
}

// TestRowBottomMargin checks that every cell of a row takes the largest
// bottom margin of the row, as Word 2024 on the Windows VM keeps it below
// the text of a cell aligned to the bottom, and that a row of a least
// height grows by the largest top and bottom margins of its cells.
func TestRowBottomMargin(t *testing.T) {
	doc := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr>` +
		`<w:trPr><w:trHeight w:val="400"/></w:trPr>` +
		`<w:tc><w:tcPr><w:tcMar><w:top w:w="200" w:type="dxa"/><w:bottom w:w="720" w:type="dxa"/></w:tcMar></w:tcPr><w:p><w:r><w:t>Left</w:t></w:r></w:p></w:tc>` +
		`<w:tc><w:tcPr><w:tcMar><w:top w:w="400" w:type="dxa"/></w:tcMar><w:vAlign w:val="bottom"/></w:tcPr><w:p><w:r><w:t>Right</w:t></w:r></w:p></w:tc>` +
		`</w:tr></w:tbl>`
	html, _ := convertHTML(t, fixture.DOCX(doc))
	if n := strings.Count(html, "padding-bottom: 36pt"); n != 2 {
		t.Errorf("expected 2 cells with a bottom margin of 36 points, got %d:\n%s", n, html)
	}
	// 20 points of height, 20 points of top margin and 36 of bottom margin
	if !strings.Contains(html, "height: 76pt") {
		t.Errorf("expected a row of 76 points:\n%s", html)
	}
}

// TestRowAlignRuns checks that the rows of a table whose w:tblPrEx give
// them another alignment are a table of their own, aligned by itself with
// its w:gridBefore, as Word 2024 on the Windows VM aligns each row, and
// that a table in the center that is wider than its column passes both
// sides of the column by the same width.
func TestRowAlignRuns(t *testing.T) {
	row := func(ex, text string) string {
		return `<w:tr>` + ex + `<w:trPr><w:gridBefore w:val="1"/></w:trPr><w:tc><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p></w:tc></w:tr>`
	}
	center := `<w:tblPrEx><w:jc w:val="center"/></w:tblPrEx>`
	doc := `<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr><w:tblGrid><w:gridCol w:w="400"/><w:gridCol w:w="4000"/></w:tblGrid>` +
		row("", "A") + row(center, "B") + row(center, "C") + `</w:tbl>`
	html, _ := convertHTML(t, fixture.DOCX(doc))
	if n := strings.Count(html, "<table"); n != 2 {
		t.Fatalf("expected 2 tables, got %d:\n%s", n, html)
	}
	second := html[strings.LastIndex(html, "<table"):]
	if !strings.Contains(second, "margin-left: auto; margin-right: auto") || !strings.Contains(second, ">B<") || !strings.Contains(second, ">C<") || strings.Contains(second, ">A<") {
		t.Errorf("expected the rows B and C in a table in the center:\n%s", html)
	}
	wide := `<w:tbl><w:tblPr><w:jc w:val="center"/></w:tblPr><w:tblGrid><w:gridCol w:w="10000"/></w:tblGrid>` +
		`<w:tr><w:tc><w:p><w:r><w:t>W</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	html, _ = convertHTML(t, fixture.DOCX(wide))
	if !strings.Contains(html, "margin-left: -") {
		t.Errorf("expected the wide table to pass the left side of the column:\n%s", html)
	}
}
