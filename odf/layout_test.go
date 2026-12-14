package odf

import (
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestTextSectionMaster checks that a text that starts with a section
// starts on the master page of the first paragraph of the section, and
// that the section goes on in the element of the next master page
// (libreoffice/odt/tdf152307.odt).
func TestTextSectionMaster(t *testing.T) {
	const auto = `<style:style style:name="S1" style:family="section"><style:section-properties fo:background-color="#ff0000"/></style:style>`
	body := `<text:section text:style-name="S1" text:name="A"><text:p text:style-name="P2">First</text:p>` +
		`<text:p text:style-name="Body">Two</text:p><text:p text:style-name="P2">Three</text:p></text:section>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if strings.Count(html, `class="section"`) != 2 {
		t.Errorf("expected two elements of master pages, got:\n%s", html)
	}
	if n := strings.Count(html, "background-color: #ff0000"); n != 2 {
		t.Errorf("expected the section in both master pages, got %d:\n%s", n, html)
	}
	if !strings.Contains(odtAfter(t, html, "Two", "Three"), "background-color: #ff0000") {
		t.Errorf("expected the section to open again before Three, got:\n%s", html)
	}
}

// TestTextTopSpaceSetting checks that a paragraph of a cell discards its
// spacing above it at the top of every page and column when settings.xml
// sets AddParaTableSpacingAtStart to false, and only after a break that is
// not forced otherwise, as in LibreOffice (libreoffice/odt/tdf152307.odt).
func TestTextTopSpaceSetting(t *testing.T) {
	settings := `<?xml version="1.0" encoding="UTF-8"?><office:document-settings ` + odtNamespaces +
		` xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><office:settings><config:config-item-set config:name="ooo:configuration-settings">` +
		`<config:config-item config:name="AddParaTableSpacingAtStart" config:type="boolean">false</config:config-item>` +
		`</config:config-item-set></office:settings></office:document-settings>`
	const auto = `<style:style style:name="PS" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:margin-top="4pt"/></style:style>`
	body := `<table:table table:style-name="Tbl"><table:table-column table:style-name="Tbl.A"/><table:table-row><table:table-cell table:style-name="Cell">` +
		`<text:p text:style-name="PS">One</text:p></table:table-cell></table:table-row></table:table>`
	for _, tt := range []struct {
		name    string
		entries []fixture.Entry
		want    string
	}{
		{"default", nil, "-ivy-page-top-space: discard 4pt page-columns"},
		{"false", []fixture.Entry{{Name: "settings.xml", Data: []byte(settings)}}, "-ivy-page-top-space: discard 4pt always"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := odtHTML(t, odtWith(body, auto, nil, tt.entries...))
			if p := odtParagraph(t, html, "One"); !strings.Contains(p, tt.want) {
				t.Errorf("expected %q, got: %s", tt.want, p)
			}
		})
	}
}

// TestTextHiddenParagraph checks that a paragraph whose text is all
// hidden with text:display none does not show, and that a span that
// shows its text keeps the paragraph (libreoffice/odt/tdf152106.odt).
func TestTextHiddenParagraph(t *testing.T) {
	const auto = `<style:style style:name="PH" style:family="paragraph" style:parent-style-name="Body"><style:text-properties text:display="none"/></style:style>` +
		`<style:style style:name="TS" style:family="text"><style:text-properties text:display="true"/></style:style>`
	body := `<text:p text:style-name="PH">Hidden<text:s/><text:bookmark text:name="b"/></text:p>` +
		`<text:p text:style-name="PH">Gone <text:span text:style-name="TS">Shown</text:span></text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if strings.Contains(html, "Hidden") || strings.Contains(html, "Gone") {
		t.Errorf("expected no hidden text, got:\n%s", html)
	}
	if strings.Count(html, "<p ") != 2 {
		// the header and the paragraph with the span
		t.Errorf("expected two paragraphs, got:\n%s", html)
	}
	odtParagraph(t, html, "Shown")
}

// TestTextFixedRow checks that a cell of a row of a fixed height cuts its
// content at the bottom of the row, inside the padding and the borders of
// the cell, and that a row of a least height does not
// (libreoffice/odt/tdf152106.odt).
func TestTextFixedRow(t *testing.T) {
	const auto = `<style:style style:name="RF" style:family="table-row"><style:table-row-properties style:row-height="30pt"/></style:style>` +
		`<style:style style:name="RM" style:family="table-row"><style:table-row-properties style:min-row-height="30pt"/></style:style>`
	row := func(style, text string) string {
		return `<table:table-row table:style-name="` + style + `"><table:table-cell table:style-name="Cell"><text:p>` + text + `</text:p></table:table-cell></table:table-row>`
	}
	body := `<table:table table:style-name="Tbl"><table:table-column table:style-name="Tbl.A"/>` + row("RF", "Fixed") + row("RM", "Least") + `</table:table>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	// 30 points less 2 points of padding and half a point of border on
	// each side
	if s := odtAfter(t, html, `<tr style="height: 30pt">`, "Fixed"); !strings.Contains(s, `<div style="max-height: 25pt; overflow: hidden">`) {
		t.Errorf("expected the cell to cut its content, got: %s", s)
	}
	if s := odtAfter(t, html, "Fixed", "Least"); strings.Count(s, "max-height") != 0 {
		t.Errorf("expected the cell of the least height not to cut its content, got: %s", s)
	}
}

// TestTextCellFrameCenter checks that a frame that leaves its cell,
// with the wrap none, is at the center of the paragraph area when
// style:horizontal-pos is center, as in LibreOffice
// (libreoffice/odt/tdf116501.odt).
func TestTextCellFrameCenter(t *testing.T) {
	const auto = `<style:style style:name="frc" style:family="graphic"><style:graphic-properties style:wrap="none" style:flow-with-text="false" ` +
		`style:horizontal-pos="center" style:horizontal-rel="paragraph" style:vertical-pos="top" style:vertical-rel="paragraph"/></style:style>`
	body := `<table:table table:style-name="Tbl"><table:table-column table:style-name="Tbl.A"/><table:table-row><table:table-cell table:style-name="Cell">` +
		`<text:p><draw:frame draw:style-name="frc" text:anchor-type="paragraph" svg:width="36pt" svg:height="18pt"><draw:image xlink:href="Pictures/red.png"/></draw:frame>Text</text:p>` +
		`</table:table-cell></table:table-row></table:table>`
	html, _ := odtHTML(t, odtWith(body, auto, nil, fixture.Entry{Name: "Pictures/red.png", Data: fixture.PNG(4, 2, color.Black)}))
	// The column takes the width of the table, 216 points, less 2 points
	// of padding and half a point of border on each side: (211 - 36) / 2
	// is 87.5 points.
	if p := odtParagraph(t, html, "Text"); !strings.Contains(p, "position: absolute; margin-left: 87.5pt") {
		t.Errorf("expected the frame at the center of the cell, got: %s", p)
	}
}

// TestTextSansGeneric checks that a font whose name says it is sans
// serif falls back to sans-serif, also when its generic family is roman,
// and that the East Asian font comes after the generic family
// (libreoffice/odt/tdf116501.odt).
func TestTextSansGeneric(t *testing.T) {
	edit := func(s string) string {
		s = strings.Replace(s, "</office:font-face-decls>",
			`<style:font-face style:name="DejaVu Sans" svg:font-family="'DejaVu Sans'" style:font-family-generic="roman"/>`+
				`<style:font-face style:name="Mincho" svg:font-family="'MS Mincho', serif"/></office:font-face-decls>`, 1)
		return s
	}
	const auto = `<style:style style:name="PD" style:family="paragraph" style:parent-style-name="Body"><style:text-properties style:font-name="DejaVu Sans" style:font-name-asian="Mincho"/></style:style>`
	html, _ := odtHTML(t, odtWith(`<text:p text:style-name="PD">Wide text</text:p>`, auto, edit))
	want := `font-family: &quot;DejaVu Sans&quot;, sans-serif, &quot;MS Mincho&quot;`
	if p := odtParagraph(t, html, "Wide text"); !strings.Contains(p, want) {
		t.Errorf("expected %q, got: %s", want, p)
	}
}
