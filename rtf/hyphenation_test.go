package rtf

import (
	"strings"
	"testing"
)

// TestHyphenation checks that a file with \hyphauto gives its paragraphs
// hyphens: auto, the hyphenation zone and the language of their text, and
// that a paragraph with \hyphpar0 is not hyphenated (D112).
func TestHyphenation(t *testing.T) {
	body := `\pard\plain\lang1033 Hyphenation {\lang1031 Silbentrennung}\par` +
		`\pard\hyphpar0\plain Suppressed\par}`
	for _, tt := range []struct {
		name, header string
		want, not    []string
	}{
		{"auto", `\deflang1033\hyphauto`, []string{
			`<body lang="en-US">`, "hyphens: auto; hyphenate-limit-chars: auto 2 3; hyphenate-limit-zone: 18pt",
			`<span lang="de" style="font-size: 12pt">Silbentrennung`, "hyphens: manual",
		}, nil},
		{"zone", `\deflang1033\hyphauto1\hyphhotz425`, []string{"hyphenate-limit-zone: 21.25pt"}, nil},
		{"default", `\hyphauto`, []string{`<body lang="en-US">`, `<span lang="de" style="font-size: 12pt">Silbentrennung`}, nil},
		{"off", `\deflang1033\hyphauto0`, nil, []string{"lang=", "hyphens"}},
		{"none", `\deflang1033`, nil, []string{"lang=", "hyphens"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, _ := convertHTML(t, []byte(`{\rtf1\ansi`+tt.header+body))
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
