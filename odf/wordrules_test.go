package odf

import (
	"strings"
	"testing"
)

// TestWordSpacingMinimum checks that a justified paragraph lets its spaces
// shrink down to the part of their width that loext:word-spacing-minimum
// gives, as LibreOffice does (libreoffice/odt/tdf172674-less-hyphenation.odt),
// and that a paragraph that is not justified does not (D77).
func TestWordSpacingMinimum(t *testing.T) {
	const loext = `xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"`
	const auto = `<style:style style:name="PJ" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties ` + loext + ` fo:text-align="justify" loext:word-spacing-minimum="75%"/></style:style>` +
		`<style:style style:name="PL" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties ` + loext + ` fo:text-align="start" loext:word-spacing-minimum="75%"/></style:style>`
	body := `<text:p text:style-name="PJ">Justified</text:p><text:p text:style-name="PL">Left</text:p>`
	html, _ := odtHTML(t, odtWith(body, auto, nil))
	if p := odtParagraph(t, html, "Justified"); !strings.Contains(p, "-ivy-space-shrink: 25%") {
		t.Errorf("expected the spaces to shrink by a quarter, got: %s", p)
	}
	if p := odtParagraph(t, html, "Left"); strings.Contains(p, "-ivy-space-shrink") {
		t.Errorf("expected no shrink of the spaces, got: %s", p)
	}
}
