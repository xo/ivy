package docx

import (
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestHyphenation checks that a document with w:autoHyphenation gives its
// paragraphs hyphens: auto, the hyphenation zone, the limits and the
// language of their text, and that a paragraph with w:suppressAutoHyphens
// is not hyphenated (D112).
func TestHyphenation(t *testing.T) {
	settings := func(content string) fixture.WordPart {
		return fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings", content)}
	}
	styles := fixture.WordPart{ID: "rIdS", Type: "styles", Name: "word/styles.xml", Data: fixture.WordXML("w:styles",
		`<w:docDefaults><w:rPrDefault><w:rPr><w:lang w:val="en-US" w:eastAsia="zh-CN"/></w:rPr></w:rPrDefault></w:docDefaults>`)}
	body := `<w:p><w:r><w:t>Hyphenation</w:t></w:r><w:r><w:rPr><w:lang w:val="de-DE"/></w:rPr><w:t>Silbentrennung</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:suppressAutoHyphens/></w:pPr><w:r><w:t>Suppressed</w:t></w:r></w:p>`
	for _, tt := range []struct {
		name, settings string
		want, not      []string
	}{
		{"auto", `<w:autoHyphenation/>`, []string{
			`<p lang="en-US" style="`, "hyphens: auto; hyphenate-limit-chars: auto 2 3; hyphenate-limit-zone: 18pt",
			`<span lang="de-DE">Silbentrennung`, "hyphens: manual",
		}, nil},
		{"zone", `<w:autoHyphenation w:val="true"/><w:hyphenationZone w:val="425"/>`, []string{
			"hyphenate-limit-zone: 21.25pt",
		}, nil},
		{"limits", `<w:autoHyphenation/><w:consecutiveHyphenLimit w:val="2"/><w:doNotHyphenateCaps/>`, []string{
			"-ivy-hyphenate-limit-lines: 2", "-ivy-hyphenate-caps: none",
		}, nil},
		{"no limits", `<w:autoHyphenation/><w:consecutiveHyphenLimit w:val="0"/><w:doNotHyphenateCaps w:val="0"/>`,
			[]string{"hyphens: auto"}, []string{"-ivy-hyphenate"}},
		{"off", `<w:autoHyphenation w:val="false"/>`, nil, []string{"lang=", "hyphens"}},
		{"none", ``, nil, []string{"lang=", "hyphens"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, fixture.DOCX(body, styles, settings(tt.settings)))
			for _, want := range tt.want {
				if !strings.Contains(html, want) {
					t.Errorf("expected %q in:\n%s", want, html)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(html, not) {
					t.Errorf("expected no %q in:\n%s", not, html)
				}
			}
		})
	}
}

// TestHyphenationDefaultLang checks that the text without a w:val of
// w:lang in a hyphenated document is in American English, as in Word on
// the Windows VM of the review.
func TestHyphenationDefaultLang(t *testing.T) {
	settings := fixture.WordPart{ID: "rIdG", Type: "settings", Name: "word/settings.xml", Data: fixture.WordXML("w:settings", `<w:autoHyphenation/>`)}
	body := `<w:p><w:r><w:t>Hyphenation</w:t></w:r><w:r><w:rPr><w:lang w:val="de-DE"/></w:rPr><w:t>Silbentrennung</w:t></w:r></w:p>`
	html, _ := convertHTML(t, fixture.DOCX(body, settings))
	for _, want := range []string{`<p lang="en-US" style="`, `<span lang="de-DE">Silbentrennung`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in:\n%s", want, html)
		}
	}
	html, _ = convertHTML(t, fixture.DOCX(body))
	if strings.Contains(html, "lang=") {
		t.Errorf("expected no lang in a document without hyphenation:\n%s", html)
	}
}
