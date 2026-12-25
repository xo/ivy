package odf

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file come from the faults that the visual review found
// in the files of OpenDocument.

// TestTextHiddenSection checks that a hidden section shows nothing, and
// that the first page takes the master page of the first block that shows,
// even when the master page of the first page has a header.
func TestTextHiddenSection(t *testing.T) {
	body := `<text:section text:name="Help" text:display="none"><text:p text:style-name="Body">Hidden help</text:p></text:section>` +
		`<text:p text:style-name="P2">Shown on a wide page</text:p><text:p text:style-name="Body">More</text:p>`
	html, rules := odtHTML(t, odtFile(body))
	if strings.Contains(html, "Hidden help") {
		t.Error("expected the hidden section to be left out")
	}
	if n := strings.Count(html, `class="section"`); n != 1 {
		t.Errorf("expected one section of pages, got %d:\n%s", n, html)
	}
	// the master page Wide is 6 by 4 inches
	if !strings.Contains(rules, "@page m1 { size: 432pt 288pt") {
		t.Errorf("expected the first page on the master page Wide:\n%s", rules)
	}
}

// TestTextNextMaster checks that the pages after the first page of a master
// page take its next master page.
func TestTextNextMaster(t *testing.T) {
	styles := strings.Replace(odtStylesXML, `<style:master-page style:name="Wide" style:page-layout-name="pm2"/>`,
		`<style:master-page style:name="Wide" style:page-layout-name="pm2" style:next-style-name="Standard"/>`, 1)
	buf := fixture.Rezip(odtFile(`<text:p text:style-name="P2">First</text:p>`),
		fixture.Entry{Name: "styles.xml", Data: []byte(styles)})
	_, rules := odtHTML(t, buf)
	for _, want := range []string{
		// the pages after the first are on Standard, of 5 by 4 inches,
		// with its header
		"@page m1 { size: 360pt 288pt",
		"@top-center { content: element(hf1)",
		// the first page is on Wide, without a header
		"@page m1:nth(1 of m1) { size: 432pt 288pt",
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("expected %q in the rules:\n%s", want, rules)
		}
	}
}

// TestDrawTileSize checks that a bitmap that repeats takes the size of its
// pixels at its resolution, or the size of draw:fill-image-width.
func TestDrawTileSize(t *testing.T) {
	img := fixture.Image(64, 64, drawRed)
	for x := 32; x < 64; x++ {
		for y := range 64 {
			img.Set(x, y, drawBlue)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	// 64 pixels at 144 dots per inch are 32 points
	data := fixture.PNGDPI(buf.Bytes(), 144)
	for _, c := range []struct {
		name, width string
		tile        int
	}{
		{"resolution", `draw:fill-image-width="0cm" draw:fill-image-height="0cm"`, 32},
		{"width", `draw:fill-image-width="16pt" draw:fill-image-height="16pt"`, 16},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := &fixture.ODP{
				Styles: `<draw:fill-image draw:name="T" xlink:href="Pictures/t.png" xlink:type="simple"/>`,
				AutomaticStyles: drawStyles + `<style:style style:name="dpt" style:family="drawing-page"><style:drawing-page-properties draw:fill="bitmap" ` +
					`draw:fill-image-name="T" style:repeat="repeat" draw:fill-image-ref-point="top-left" ` + c.width + `/></style:style>`,
				Pages:   []string{` draw:style-name="dpt">`},
				Entries: []fixture.Entry{{Name: "Pictures/t.png", Data: data}},
			}
			out := drawRender(t, o.Bytes(), 0)
			half := c.tile / 2
			drawExpect(t, out, half/2, 4, drawRed)
			drawExpect(t, out, half+half/2, 4, drawBlue)
			drawExpect(t, out, c.tile+half/2, 4, drawRed)
		})
	}
}

// odtWith returns a text with the body, the automatic styles auto more in
// content.xml, the entries, and styles.xml changed by edit.
func odtWith(body, auto string, edit func(string) string, entries ...fixture.Entry) []byte {
	content := strings.Replace(odtContent(body), "</office:automatic-styles>", auto+"</office:automatic-styles>", 1)
	styles := odtStylesXML
	if edit != nil {
		styles = edit(styles)
	}
	all := make([]fixture.Entry, 0, 3+len(entries))
	all = append(all,
		fixture.Entry{Name: "mimetype", Data: []byte(mimePrefix + "text")},
		fixture.Entry{Name: "content.xml", Data: []byte(content)},
		fixture.Entry{Name: "styles.xml", Data: []byte(styles)},
	)
	return fixture.Zip(append(all, entries...)...)
}

// odtParagraph returns the start tag and the text of the paragraph of
// html before the text.
func odtParagraph(t *testing.T, html, text string) string {
	t.Helper()
	i := strings.Index(html, text)
	if i < 0 {
		t.Fatalf("expected %q in the html:\n%s", text, html)
	}
	return html[strings.LastIndex(html[:i], "<p "):i]
}

// odtAfter returns the html from the text from to the text to after it.
func odtAfter(t *testing.T, html, from, to string) string {
	t.Helper()
	i := strings.Index(html, from)
	if i < 0 {
		t.Fatalf("expected %q in the html:\n%s", from, html)
	}
	j := strings.Index(html[i:], to)
	if j < 0 {
		t.Fatalf("expected %q after %q in the html:\n%s", to, from, html)
	}
	return html[i : i+j]
}

// TestTextStylesPart checks that a header takes the automatic styles of
// styles.xml, apart from the automatic styles of content.xml of the same
// names (libreoffice/odt/ooo96040-2.odt).
func TestTextStylesPart(t *testing.T) {
	edit := func(s string) string {
		return strings.ReplaceAll(s, "MP1", "P1")
	}
	html, _ := odtHTML(t, odtWith(`<text:p text:style-name="P1">Body</text:p>`, "", edit))
	if p := odtParagraph(t, html, "Page "); !strings.Contains(p, "text-align: right") || !strings.Contains(p, "font-size: 10pt") {
		t.Errorf("expected the header with P1 of styles.xml, got: %s", p)
	}
	if p := odtParagraph(t, html, "Body"); !strings.Contains(p, "text-align: center") {
		t.Errorf("expected the text with P1 of content.xml, got: %s", p)
	}
}

// TestTextTightLeading checks that the lines leave out the external
// leading of their fonts when settings.xml sets UnxForceZeroExtLeading
// (libreoffice/odt/ooo96040-2.odt).
func TestTextTightLeading(t *testing.T) {
	settings := `<?xml version="1.0" encoding="UTF-8"?><office:document-settings ` + odtNamespaces +
		` xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><office:settings><config:config-item-set config:name="ooo:configuration-settings">` +
		`<config:config-item config:name="UnxForceZeroExtLeading" config:type="boolean">true</config:config-item>` +
		`</config:config-item-set></office:settings></office:document-settings>`
	body := `<text:h text:style-name="Heading">Heading</text:h>`
	for _, c := range []struct {
		name    string
		entries []fixture.Entry
		want    string
	}{
		// Liberation Sans at 18 points: an ascent of 326 twips, a
		// descent of 76 and a leading of 12, 115% of which is 476 twips
		{"default", nil, "1.3222"},
		// without the leading, 115% of 402 twips is 462 twips
		{"tight", []fixture.Entry{{Name: "settings.xml", Data: []byte(settings)}}, "1.2833"},
	} {
		t.Run(c.name, func(t *testing.T) {
			html, _ := odtHTML(t, odtWith(body, "", nil, c.entries...))
			if p := odtParagraph(t, html, "Heading"); !strings.Contains(p, "line-height: "+c.want+";") {
				t.Errorf("expected the line height %s, got: %s", c.want, p)
			}
		})
	}
}

// TestTextCellLineSpacing checks that the last line of a page leaves out
// the extra space of a proportional line spacing, and that the last line
// of each part of a table cell does too when settings.xml does not set
// AddParaLineSpacingToTableCells, as in LibreOffice. It also checks that
// a paragraph of a cell keeps its own spacing above it at the top of the
// part of a cell (libreoffice/odt/landscape-a4-table.odt).
func TestTextCellLineSpacing(t *testing.T) {
	settings := func(item string) []fixture.Entry {
		return []fixture.Entry{{Name: "settings.xml", Data: []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document-settings ` + odtNamespaces +
			` xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><office:settings><config:config-item-set config:name="ooo:configuration-settings">` +
			item + `</config:config-item-set></office:settings></office:document-settings>`)}}
	}
	const auto = `<style:style style:name="PS" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:line-height="150%" fo:margin-top="4pt" fo:margin-bottom="2pt"/></style:style>`
	body := `<text:p text:style-name="PS">Body</text:p>` +
		`<table:table table:style-name="Tbl"><table:table-column table:style-name="Tbl.A"/><table:table-row><table:table-cell table:style-name="Cell">` +
		`<text:p text:style-name="PS">One</text:p><text:p text:style-name="PS">Two</text:p></table:table-cell></table:table-row></table:table>`
	item := `<config:config-item config:name="AddParaLineSpacingToTableCells" config:type="boolean">%s</config:config-item>`
	for _, tt := range []struct {
		name    string
		entries []fixture.Entry
		last    bool
	}{
		// A file without the settings takes the default of a new document.
		{"default", nil, false},
		{"older", settings(""), true},
		{"false", settings(fmt.Sprintf(item, "false")), true},
		{"true", settings(fmt.Sprintf(item, "true")), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := odtHTML(t, odtWith(body, auto, nil, tt.entries...))
			if p := odtParagraph(t, html, "Body"); !strings.Contains(p, "-ivy-line-multiple: 1.5 last;") || strings.Contains(p, "-ivy-page-top-space") {
				t.Errorf("expected the paragraph of the page to leave out the space below its last line, got: %s", p)
			}
			for _, text := range []string{"One", "Two"} {
				p := odtParagraph(t, html, text)
				if got := strings.Contains(p, "-ivy-line-multiple: 1.5 last;"); got != tt.last {
					t.Errorf("got 'last' %t for the paragraph %s of the cell, want %t: %s", got, text, tt.last, p)
				}
				if !strings.Contains(p, "-ivy-page-top-space: discard 4pt") {
					t.Errorf("expected the paragraph %s to keep its own spacing above it, got: %s", text, p)
				}
			}
		})
	}
}

// TestTextSpacing checks that the spacing above a paragraph adds to the
// spacing below the paragraph before it, and that the layout discards it
// at the top of a page, except after a page break, as LibreOffice does
// (libreoffice/odt/ooo96040-2.odt).
// TestTextPercentSize checks that a font size in percent of a text style,
// and of its parent, is a percent of the size of its paragraph, as in
// LibreOffice, and not of 12 points. The paragraph takes the size of its
// first span, which has the most characters, see lineFont.
func TestTextPercentSize(t *testing.T) {
	auto := `<style:style style:name="P9" style:family="paragraph"><style:text-properties fo:font-size="20pt"/></style:style>` +
		`<style:style style:name="T8" style:family="text"><style:text-properties fo:font-size="80%"/></style:style>` +
		`<style:style style:name="T9" style:family="text" style:parent-style-name="T8"><style:text-properties fo:font-size="50%"/></style:style>`
	body := `<text:p text:style-name="P9"><text:span text:style-name="T8">Large</text:span> <text:span text:style-name="T9">Small</text:span></text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	for _, want := range []string{`<p style="font-size: 16pt;`, `font-size: 8pt">Small`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the html:\n%s", want, html)
		}
	}
}

func TestTextSpacing(t *testing.T) {
	const auto = `<style:style style:name="PT" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:margin-top="12pt"/></style:style>` +
		`<style:style style:name="PB" style:family="paragraph" style:parent-style-name="PT"><style:paragraph-properties fo:break-before="page"/></style:style>`
	body := `<text:p text:style-name="Body">One</text:p><text:p text:style-name="PT">Two</text:p><text:p text:style-name="PB">Three</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if p := odtParagraph(t, html, "Two"); !strings.Contains(p, "margin-top: 18pt") || strings.Contains(p, "margin-break") {
		t.Errorf("expected the spacing of both paragraphs above the second, got: %s", p)
	}
	if p := odtParagraph(t, html, "Three"); !strings.Contains(p, "margin-top: 12pt") || !strings.Contains(p, "margin-break: keep") {
		t.Errorf("expected the spacing above a paragraph after a page break kept, got: %s", p)
	}
	if !strings.Contains(odtStyleSheet, "margin-break: discard") {
		t.Error("expected the style sheet to discard the margins at a break")
	}
}

// TestTextBackground checks that the background of the text of a
// paragraph is behind its text only, and that an empty paragraph shows
// none (libreoffice/odt/ooo96040-2.odt).
func TestTextBackground(t *testing.T) {
	const auto = `<style:style style:name="PH" style:family="paragraph" style:parent-style-name="Body"><style:text-properties fo:background-color="#ffff99"/></style:style>` +
		`<style:style style:name="PG" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:background-color="#00ff00"/></style:style>`
	body := `<text:p text:style-name="PH"/><text:p text:style-name="PH">Marked</text:p><text:p text:style-name="PG">Green</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if n := strings.Count(html, "#ffff99"); n != 1 || !strings.Contains(html, `<span style="background-color: #ffff99">Marked</span>`) {
		t.Errorf("expected the background behind the text only, got %d:\n%s", n, html)
	}
	if p := odtParagraph(t, html, "Green"); !strings.Contains(p, "background-color: #00ff00") {
		t.Errorf("expected the background of the paragraph, got: %s", p)
	}
}

// TestTextWindowColor checks that style:use-window-font-color gives the
// automatic color, black, over the color of the parent style
// (libreoffice/odt/ooo96040-2.odt).
func TestTextWindowColor(t *testing.T) {
	const auto = `<style:style style:name="PW" style:family="paragraph" style:parent-style-name="Body"><style:text-properties fo:color="#ffffff"/></style:style>` +
		`<style:style style:name="PA" style:family="paragraph" style:parent-style-name="PW"><style:text-properties style:use-window-font-color="true"/></style:style>`
	html, _ := odtHTML(t, odtWith(`<text:p text:style-name="PW">White</text:p><text:p text:style-name="PA">Auto</text:p>`, auto, nil))
	if p := odtParagraph(t, html, "White"); !strings.Contains(p, "color: #ffffff") {
		t.Errorf("expected the color of the style, got: %s", p)
	}
	if p := odtParagraph(t, html, "Auto"); !strings.Contains(p, "color: #000000") {
		t.Errorf("expected the automatic color, got: %s", p)
	}
}

// TestTextListHeader checks that a list header in the mode
// label-width-and-position starts its first line at the margin of the
// text, as its empty label keeps its width (libreoffice/odt/ooo96040-2.odt).
func TestTextListHeader(t *testing.T) {
	const lists = `<text:list-style style:name="LW"><text:list-level-style-bullet text:level="1" text:bullet-char="•">` +
		`<style:list-level-properties text:space-before="18pt" text:min-label-width="18pt"/></text:list-level-style-bullet></text:list-style>`
	edit := func(s string) string {
		return strings.Replace(s, "</office:styles>", lists+"</office:styles>", 1)
	}
	body := `<text:list text:style-name="LW"><text:list-header><text:p text:style-name="Body">Header</text:p></text:list-header>` +
		`<text:list-item><text:p text:style-name="Body">Item</text:p></text:list-item></text:list>`
	html, _ := odtHTML(t, odtWith(body, "", edit))
	if p := odtParagraph(t, html, "Header"); !strings.Contains(p, "margin-left: 36pt") || strings.Contains(p, "text-indent") {
		t.Errorf("expected the header at the margin of the text, got: %s", p)
	}
	if p := odtParagraph(t, html, "•"); !strings.Contains(p, "text-indent: -18pt") {
		t.Errorf("expected the item with its label before the text, got: %s", p)
	}
}

// TestTextAsianSize checks that the East Asian text takes the size of
// style:font-size-asian, and a percent of the East Asian size of its
// parent.
func TestTextAsianSize(t *testing.T) {
	const auto = `<style:style style:name="PS" style:family="paragraph" style:parent-style-name="Body"><style:text-properties fo:font-size="10pt" style:font-size-asian="14pt"/></style:style>` +
		`<style:style style:name="PP" style:family="paragraph" style:parent-style-name="PS"><style:text-properties style:font-size-asian="50%"/></style:style>`
	body := `<text:p text:style-name="PS">abc 漢字 def</text:p><text:p text:style-name="PP">半分</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	for _, want := range []string{
		`abc <span style="font-size: 14pt">漢字</span> def`,
		`<span style="font-size: 7pt">半分</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the html:\n%s", want, html)
		}
	}
}

// TestTextFooterSpacing checks that the min-height of a footer holds its
// spacing, and that with style:dynamic-spacing the content of the footer
// takes the spacing first, as in LibreOffice
// (libreoffice/odt/tdf146272.odt).
func TestTextFooterSpacing(t *testing.T) {
	for _, tt := range []struct {
		name, props, margin, box, div string
	}{
		// The part is 72pt with its spacing of 36pt, and its line of
		// 11.7pt fits in the rest.
		{"min-height", `fo:min-height="1in" fo:margin-top="0.5in"`, "108pt", "padding-bottom: 36pt; padding-top: 36pt }", "; min-height: 36pt"},
		// The line and the spacing are taller than the min-height.
		{"content", `fo:min-height="0.5in" fo:margin-top="0.5in"`, "83.7pt", "padding-bottom: 36pt; padding-top: 36pt }", ""},
		// The content takes the spacing, and the part keeps its height.
		{"dynamic", `fo:min-height="1in" fo:margin-top="0.5in" style:dynamic-spacing="true"`, "108pt", "padding-bottom: 36pt }", "; min-height: 36pt"},
		{"dynamic content", `fo:min-height="0.1in" fo:margin-top="0.5in" style:dynamic-spacing="true"`, "47.7pt", "padding-bottom: 36pt }", ""},
		// A fixed height holds the spacing too.
		{"fixed", `svg:height="1in" fo:margin-top="0.5in"`, "108pt", "padding-bottom: 36pt }", "; min-height: 36pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			edit := func(s string) string {
				s = strings.Replace(s, `<style:header-style><style:header-footer-properties fo:min-height="0in" fo:margin-bottom="0.1in"/></style:header-style>`,
					`<style:footer-style><style:header-footer-properties `+tt.props+`/></style:footer-style>`, 1)
				s = strings.Replace(s, "<style:header>", "<style:footer>", 1)
				return strings.Replace(s, "</style:header>", "</style:footer>", 1)
			}
			html, sheet := odtHTML(t, odtWith(`<text:p>Body</text:p>`, "", edit))
			if want := "margin: 18pt 36pt " + tt.margin + " 36pt;"; !strings.Contains(sheet, want) {
				t.Errorf("expected %q, got:\n%s", want, sheet)
			}
			if want := "@bottom-center { content: element(hf1); " + tt.box; !strings.Contains(sheet, want) {
				t.Errorf("expected %q, got:\n%s", want, sheet)
			}
			if want := `<div style="position: running(hf1); display: flow-root` + tt.div + `">`; !strings.Contains(html, want) {
				t.Errorf("expected %q, got:\n%s", want, html)
			}
		})
	}
}

// TestTextFrameSpacing checks three rules of LibreOffice for frames
// (libreoffice/odt/ooo96040-2.odt, libreoffice/odt/tdf146272.odt): a text
// box leaves out the spacing below its last paragraph, a frame at the top
// of its paragraph moves up into the spacing above the paragraph, also
// when text comes before it, and an object alone in its paragraph sets the
// height of its line.
func TestTextFrameSpacing(t *testing.T) {
	const auto = `<style:style style:name="Top" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:margin-top="12pt"/></style:style>` +
		`<style:style style:name="fr1" style:family="graphic"><style:graphic-properties style:wrap="none" style:vertical-pos="top" style:vertical-rel="paragraph"/></style:style>`
	img := func(anchor string) string {
		return `<draw:frame draw:style-name="fr1" text:anchor-type="` + anchor + `" svg:width="1in" svg:height="0.5in"><draw:image xlink:href="Pictures/red.png"/></draw:frame>`
	}
	body := `<text:p text:style-name="Body"><draw:frame text:anchor-type="as-char" svg:width="2in"><draw:text-box>` +
		`<text:p text:style-name="Body">Boxed</text:p></draw:text-box></draw:frame> text</text:p>` +
		`<text:p text:style-name="Top">` + img("paragraph") + `Below</text:p>` +
		`<text:p text:style-name="Top">Before` + img("paragraph") + `</text:p>` +
		`<text:p text:style-name="Body">` + img("as-char") + `</text:p>`
	red := fixture.Entry{Name: "Pictures/red.png", Data: fixture.PNG(40, 20, color.NRGBA{R: 255, A: 255})}
	html, _ := odtHTML(t, odtWith(body, auto, nil, red))
	if !strings.Contains(html, `Boxed</p><div style="margin-top: -6pt"></div></span>`) {
		t.Errorf("expected the text box without the spacing below its paragraph, got:\n%s", html)
	}
	if p := odtParagraph(t, html, "Below"); !strings.Contains(p, `<span style="display: block; margin-top: -12pt`) ||
		!strings.Contains(p, `style="display: block; width: 72pt; height: 36pt"`) {
		t.Errorf("expected the frame in the spacing above its paragraph, got: %s", p)
	}
	// A frame after text goes at the top of its paragraph too.
	if p := odtParagraph(t, html, "Before"); !strings.Contains(p, `<span style="display: block; margin-top: -12pt; text-indent: 0; width: 72pt">`) {
		t.Errorf("expected the frame after the text at the top of its paragraph, got: %s", p)
	}
	// The line of Body is 115% of 13.8pt, 15.86pt, which adds 2.06pt
	// below the picture.
	if !strings.Contains(html, `<span><img src="media/1.png" alt="" style="vertical-align: top; margin-bottom: 2.06pt; width: 72pt; height: 36pt"/></span></p>`) {
		t.Errorf("expected the picture at the top of its line, got:\n%s", html)
	}
}

// TestTextLineFont checks that a paragraph takes the font of most of its
// text, so that the strut of its lines has the height of a line of that
// font, as the lines of LibreOffice have. The text in the font of the
// paragraph, and its tab, write that font, with the line-height of that
// font (repo/odt/float-f-late.odt, libreoffice/odt/tdf116501.odt and
// libreoffice/odt/tox-update-wrong-pages.odt).
func TestTextLineFont(t *testing.T) {
	const auto = `<style:style style:name="PC" style:family="paragraph" style:parent-style-name="Standard">` +
		`<style:paragraph-properties fo:line-height="100%"/><style:text-properties fo:font-family="Calibri" fo:font-size="11pt"/></style:style>` +
		`<style:style style:name="T1" style:family="text"><style:text-properties fo:font-family="'Liberation Serif'" fo:font-size="12pt"/></style:style>`
	body := `<text:p text:style-name="PC"><text:span text:style-name="T1">Serif text of the line</text:span><text:tab/>7</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	p := odtParagraph(t, html, "Serif text")
	// A line of Liberation Serif of 12 points is 13.8 points high.
	if !strings.Contains(p, `<p style="font-family: &quot;Liberation Serif&quot;, serif; font-size: 12pt;`) ||
		!strings.Contains(p, "line-height: 1.15;") {
		t.Errorf("expected the paragraph in the font of its span, got: %s", p)
	}
	// A line of Calibri of 11 points is 13.4 points high.
	for _, want := range []string{
		`<span style="font-family: &quot;Calibri&quot;, sans-serif; font-size: 11pt; line-height: 1.2182">` + "\t</span>",
		`<span style="font-family: &quot;Calibri&quot;, sans-serif; font-size: 11pt; line-height: 1.2182">7</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the html:\n%s", want, html)
		}
	}
}

// TestTextPageColor checks that the color of a page layout fills its
// pages, from draw:fill or from fo:background-color, and that draw:fill
// none fills nothing (libreoffice/odt/tdf92714-toc-page-break.odt).
func TestTextPageColor(t *testing.T) {
	for _, tt := range []struct {
		name, props, want string
	}{
		{"fill", `draw:fill="solid" draw:fill-color="#ffdbb6" fo:background-color="#ffdbb6"`, "background-color: #ffdbb6; "},
		{"background", `fo:background-color="#ffdbb6"`, "background-color: #ffdbb6; "},
		{"none", `draw:fill="none" fo:background-color="#ffdbb6"`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			edit := func(s string) string {
				return strings.Replace(s, `fo:page-width="5in"`, `fo:page-width="5in" `+tt.props, 1)
			}
			_, rules := odtHTML(t, odtWith(`<text:p text:style-name="Body">Text</text:p>`, "", edit))
			if got := strings.Contains(rules, "background-color"); got != (tt.want != "") || !strings.Contains(rules, tt.want) {
				t.Errorf("expected %q in the rules of the page, got:\n%s", tt.want, rules)
			}
		})
	}
}

// TestTextShortRow checks that a row with fewer cells than the columns of
// its table, counting the columns that a cell spans, ends with empty cells
// that hold an empty paragraph of the default paragraph style, as in
// LibreOffice (libreoffice/odt/birt-min.odt).
func TestTextShortRow(t *testing.T) {
	body := `<table:table><table:table-column table:number-columns-repeated="4"/>` +
		`<table:table-row><table:table-cell table:number-columns-spanned="2"><text:p>Wide</text:p></table:table-cell><table:covered-table-cell/></table:table-row>` +
		`<table:table-row><table:table-cell><text:p>A</text:p></table:table-cell><table:table-cell><text:p>B</text:p></table:table-cell>` +
		`<table:table-cell><text:p>C</text:p></table:table-cell><table:table-cell><text:p>D</text:p></table:table-cell></table:table-row></table:table>`
	html, _ := odtHTML(t, odtWith(body, "", nil))
	rows := strings.Split(html, "<tr")
	if len(rows) != 3 {
		t.Fatalf("expected 2 rows, got:\n%s", html)
	}
	if n := strings.Count(rows[1], "<td"); n != 3 || strings.Count(rows[1], "<td><p style=") != 2 {
		t.Errorf("expected the wide cell and 2 empty cells, got %d cells: %s", n, rows[1])
	}
	if n := strings.Count(rows[2], "<td"); n != 4 {
		t.Errorf("expected 4 cells in the full row, got %d: %s", n, rows[2])
	}
}

// TestTextFrameSize checks the sizes of the text boxes: a text box without
// fo:min-height has a fixed height and does not show its text below it, a
// text box without a width shrinks to fit its text, and a frame with
// style:rel-width takes its percentage of the width of the paragraph area,
// with its ratio (libreoffice/odt/tdf123898.odt, tdf135035.odt and
// tdf148897.odt).
func TestTextFrameSize(t *testing.T) {
	box := func(attrs, boxAttrs string) string {
		return `<draw:frame text:anchor-type="as-char" ` + attrs + `><draw:text-box ` + boxAttrs + `><text:p>Boxed</text:p></draw:text-box></draw:frame>`
	}
	body := `<text:p text:style-name="Body">` + box(`svg:width="2in" svg:height="0.5in"`, "") + `</text:p>` +
		`<text:p text:style-name="Body">` + box(`svg:width="2in" svg:height="0.5in"`, `fo:min-height="0.5in"`) + `</text:p>` +
		`<text:p text:style-name="Body"><draw:frame text:anchor-type="paragraph" svg:x="1in">` +
		`<draw:text-box fo:min-height="0.1in" fo:min-width="0.1in"><text:p>Auto</text:p></draw:text-box></draw:frame>Text</text:p>` +
		`<text:p text:style-name="Body"><draw:frame text:anchor-type="paragraph" svg:width="4in" svg:height="2in" style:rel-width="50%" style:rel-height="scale">` +
		`<draw:image xlink:href="Pictures/red.png"/></draw:frame>Picture</text:p>`
	red := fixture.Entry{Name: "Pictures/red.png", Data: fixture.PNG(40, 20, color.NRGBA{R: 255, A: 255})}
	html, _ := odtHTML(t, odtWith(body, "", nil, red))
	if !strings.Contains(html, "width: 144pt; height: 36pt; overflow: hidden") {
		t.Errorf("expected a text box of a fixed height, got:\n%s", html)
	}
	if !strings.Contains(html, "width: 144pt; min-height: 36pt") {
		t.Errorf("expected a text box that grows, got:\n%s", html)
	}
	if p := odtAfter(t, html, "</p>", "Auto"); strings.Contains(p, "width: 0pt") || !strings.Contains(p, "min-width: 7.2pt") {
		t.Errorf("expected a text box that fits its text, got: %s", p)
	}
	// The page area of the master page Standard is 4 inches wide, and half
	// of it is 2 inches, with the height in the ratio of the frame.
	if !strings.Contains(html, "width: 144pt; height: 72pt") {
		t.Errorf("expected the picture at half the width of the page area, got:\n%s", html)
	}
}

// TestTextFramePlace checks the places of the frames that LibreOffice puts
// at their svg:y below the top of their paragraph, and on the page: a
// frame with a wrap below the top of its paragraph floats at its position
// from the block, and a picture with the wrap run-through at the middle of
// the page is an absolute box at that place, behind the text
// (libreoffice/odt/tdf148897.odt and tdf152106.odt).
func TestTextFramePlace(t *testing.T) {
	const auto = `<style:style style:name="fr1" style:family="graphic"><style:graphic-properties style:wrap="left" ` +
		`style:vertical-pos="from-top" style:vertical-rel="paragraph" style:horizontal-pos="from-left" style:horizontal-rel="paragraph"/></style:style>` +
		`<style:style style:name="fr2" style:family="graphic"><style:graphic-properties style:wrap="run-through" style:run-through="background" ` +
		`style:vertical-pos="middle" style:vertical-rel="page" style:horizontal-pos="center" style:horizontal-rel="page"/></style:style>`
	img := func(style, attrs string) string {
		return `<draw:frame draw:style-name="` + style + `" text:anchor-type="char" ` + attrs + `><draw:image xlink:href="Pictures/red.png"/></draw:frame>`
	}
	body := `<text:p text:style-name="Body">Wrapped` + img("fr1", `svg:y="1in" svg:width="1in" svg:height="1in"`) + `</text:p>` +
		`<text:p text:style-name="Body">Behind` + img("fr2", `svg:width="5in" svg:height="4in"`) + `</text:p>`
	red := fixture.Entry{Name: "Pictures/red.png", Data: fixture.PNG(40, 20, color.NRGBA{R: 255, A: 255})}
	html, _ := odtHTML(t, odtWith(body, auto, nil, red))
	if p := odtAfter(t, html, "Wrapped", "</p>"); !strings.Contains(p, "-ivy-float-position: block 72pt") {
		t.Errorf("expected the frame at 1 inch from its block, got: %s", p)
	}
	// The page of Standard is 5 by 4 inches, with its page area 0.5 inch
	// from the left edge, and below its header, 36.9 points from the top.
	if p := odtAfter(t, html, "Behind", "</p>"); !strings.Contains(p, "position: absolute; top: -36.9pt; left: -36pt; z-index: -1") {
		t.Errorf("expected the picture on the whole page, behind the text, got: %s", p)
	}
}

// TestTextFrameChar checks that a frame with the wrap none at the start of
// its paragraph, at svg:y from the character, is that far above the
// baseline of the line, as LibreOffice places the frame of
// libreoffice/odt/page-remove-fly-table.odt: 9.05 points of the ascent of
// Liberation Sans at 10 points, less 0.66 cm.
func TestTextFrameChar(t *testing.T) {
	const auto = `<style:style style:name="fr1" style:family="graphic"><style:graphic-properties style:wrap="none" ` +
		`style:vertical-pos="from-top" style:vertical-rel="char" style:horizontal-pos="center" style:horizontal-rel="paragraph"/></style:style>` +
		`<style:style style:name="P1" style:family="paragraph"><style:text-properties fo:font-family="'Liberation Sans'" fo:font-size="10pt"/></style:style>`
	body := `<text:p text:style-name="P1"><draw:frame draw:style-name="fr1" text:anchor-type="char" svg:y="0.66cm" svg:width="1in" svg:height="1in">` +
		`<draw:image xlink:href="Pictures/red.png"/></draw:frame>After</text:p>`
	red := fixture.Entry{Name: "Pictures/red.png", Data: fixture.PNG(40, 20, color.NRGBA{R: 255, A: 255})}
	html, _ := odtHTML(t, odtWith(body, auto, nil, red))
	if p := odtParagraph(t, html, "After"); !strings.Contains(p, "margin-top: -9.66pt") {
		t.Errorf("expected the frame 9.66 points above the paragraph, got: %s", p)
	}
}

// TestTextNoteBreak checks that a paragraph of a note does not break the
// page, as in LibreOffice, and that a long word breaks at the end of its
// line (libreoffice/odt/tdf148897.odt and tdf145826.odt).
func TestTextNoteBreak(t *testing.T) {
	const auto = `<style:style style:name="PB" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:break-before="page"/></style:style>`
	body := `<text:p text:style-name="Body">Text<text:note text:note-class="footnote"><text:note-body>` +
		`<text:p text:style-name="PB">Note</text:p></text:note-body></text:note></text:p><text:p text:style-name="PB">Second</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if p := odtParagraph(t, html, "Note"); strings.Contains(p, "break-before") {
		t.Errorf("expected no page break in the note, got: %s", p)
	}
	if p := odtParagraph(t, html, "Second"); !strings.Contains(p, "break-before: page") {
		t.Errorf("expected the page break of the paragraph, got: %s", p)
	}
	if !strings.Contains(odtStyleSheet, "overflow-wrap: break-word") {
		t.Error("expected the long words to break")
	}
}

// TestTextNoteNumber checks that the text of a note follows its number
// without a space, and that a hanging indent puts the number in the indent
// and the text at the margin, as LibreOffice draws the notes of
// libreoffice/odt/tdf148897.odt and tdf145826.odt.
func TestTextNoteNumber(t *testing.T) {
	const auto = `<style:style style:name="Hang" style:family="paragraph"><style:paragraph-properties fo:margin-left="17pt" fo:text-indent="-17pt"/></style:style>`
	body := `<text:p text:style-name="Body">A<text:note text:note-class="footnote"><text:note-body><text:p>Plain</text:p></text:note-body></text:note>` +
		`B<text:note text:note-class="footnote"><text:note-body><text:p text:style-name="Hang">Hanging</text:p></text:note-body></text:note></text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if !strings.Contains(html, `<span class="fnref"></span>Plain`) {
		t.Errorf("expected the number right before the text, got: %s", odtParagraph(t, html, "Plain"))
	}
	if !strings.Contains(html, `margin-left: 17pt; line-height`) || !strings.Contains(html, `<span class="fnref" style="position: absolute; margin-left: -17pt"></span>Hanging`) {
		t.Errorf("expected the number in the hanging indent and the text at the margin, got: %s", odtParagraph(t, html, "Hanging"))
	}
	if strings.Contains(odtStyleSheet, ".fnref {") {
		t.Error("expected no space after the number")
	}
}

// TestTextFrameLeavesCell checks that a frame in a table cell that does not
// follow the text flow and has no wrap is an absolute box at its place from
// its paragraph, so that the cell does not grow, as in LibreOffice
// (libreoffice/odt/tdf116830.odt). A frame that follows the text flow
// still floats in its cell.
func TestTextFrameLeavesCell(t *testing.T) {
	const auto = `<style:style style:name="out" style:family="graphic"><style:graphic-properties style:flow-with-text="false" style:run-through="background"/></style:style>` +
		`<style:style style:name="in" style:family="graphic"><style:graphic-properties style:flow-with-text="true"/></style:style>`
	frame := func(style, text string) string {
		return `<table:table><table:table-column/><table:table-row><table:table-cell><text:p><draw:frame draw:style-name="` + style +
			`" text:anchor-type="paragraph" svg:x="20pt" svg:y="-10pt" svg:width="72pt" svg:height="72pt"><draw:text-box><text:p>` + text +
			`</text:p></draw:text-box></draw:frame></text:p></table:table-cell></table:table-row></table:table>`
	}
	html, _ := odtHTML(t, odtWith(frame("out", "Out")+frame("in", "In"), auto, nil))
	cells := strings.Split(html, "<td")
	if len(cells) != 3 {
		t.Fatalf("got %d cells, want 2", len(cells)-1)
	}
	if !strings.Contains(cells[1], `<span style="position: absolute; margin-top: -10pt; margin-left: 20pt`) {
		t.Errorf("expected an absolute box at its place from its paragraph, got: %s", cells[1])
	}
	if !strings.Contains(cells[2], `<span style="float: left`) {
		t.Errorf("expected a float, got: %s", cells[2])
	}
}

// TestTextTableColumnShare checks that the columns of a table that are not
// as wide as the table take their share of its width, and that a cell
// cuts a table that is wider than it, as LibreOffice draws the tables of
// libreoffice/odt/birt-min.odt.
func TestTextTableColumnShare(t *testing.T) {
	const auto = `<style:style style:name="W" style:family="table"><style:table-properties style:width="300pt"/></style:style>` +
		`<style:style style:name="W.A" style:family="table-column"><style:table-column-properties style:column-width="50pt"/></style:style>` +
		`<style:style style:name="W.B" style:family="table-column"><style:table-column-properties style:column-width="100pt"/></style:style>`
	body := `<table:table table:style-name="W"><table:table-column table:style-name="W.A"/><table:table-column table:style-name="W.B"/>` +
		`<table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row></table:table>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if want := `<table style="width: 300pt; table-layout: fixed"><colgroup><col style="width: 100pt"/><col style="width: 200pt"/></colgroup>`; !strings.Contains(html, want) {
		t.Errorf("expected %q, got: %s", want, html)
	}
	// In a cell of 150 points, the table keeps its columns, and the cell
	// cuts it at its right edge.
	const outer = `<style:style style:name="O" style:family="table"><style:table-properties style:width="150pt"/></style:style>` +
		`<style:style style:name="O.A" style:family="table-column"><style:table-column-properties style:column-width="150pt"/></style:style>`
	nested := `<table:table table:style-name="O"><table:table-column table:style-name="O.A"/><table:table-row><table:table-cell>` + body +
		`</table:table-cell></table:table-row></table:table>`
	html, _ = odtHTML(t, odtWith(nested, auto+outer, nil))
	if want := `<div style="overflow: hidden"><table style="width: 300pt; table-layout: fixed"><colgroup><col style="width: 100pt"/><col style="width: 200pt"/></colgroup>`; !strings.Contains(html, want) {
		t.Errorf("expected the nested table in a box that cuts it, got: %s", html)
	}
}

// TestTextPageFrameFirst checks that a frame anchored to the page before
// the first paragraph, with paragraphs of its own, does not start the
// pages: the first page takes the master page of the first paragraph, as
// in LibreOffice (libreoffice/odt/tdf122607.odt).
func TestTextPageFrameFirst(t *testing.T) {
	body := `<draw:frame text:anchor-type="page" svg:x="36pt" svg:y="36pt" svg:width="72pt" svg:height="36pt"><draw:text-box><text:p text:style-name="Body">In the frame</text:p></draw:text-box></draw:frame>` +
		`<text:p text:style-name="P2">Shown on a wide page</text:p>`
	html, rules := odtHTML(t, odtFile(body))
	if n := strings.Count(html, `class="section"`); n != 1 {
		t.Errorf("expected one section of pages, got %d:\n%s", n, html)
	}
	// the master page Wide is 6 by 4 inches
	if !strings.Contains(rules, "@page m1 { size: 432pt 288pt") {
		t.Errorf("expected the first page on the master page Wide:\n%s", rules)
	}
}
