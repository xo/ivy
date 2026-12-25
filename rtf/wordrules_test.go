package rtf

import (
	"strings"
	"testing"
)

// The tests of this file check the rules of the layout of Word of D77.

// TestWordRules checks that the style sheet gives the line breaks of Word,
// of Word 97 with \lnbrkrule, the justification of a line that ends in
// \line with \expshrtn, and the metrics of the fonts of Windows (D119).
func TestWordRules(t *testing.T) {
	for _, tt := range []struct {
		name, header string
		want, not    []string
	}{
		{"none", ``, []string{"-ivy-line-break: word;", "-ivy-font-metrics: win"}, []string{"-ivy-break-justify"}},
		{"expshrtn", `\expshrtn`, []string{"-ivy-line-break: word;", "-ivy-break-justify: justify", "-ivy-font-metrics: win"}, nil},
		{"lnbrkrule", `\lnbrkrule`, []string{"-ivy-line-break: word97;", "-ivy-font-metrics: win"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, sheet := convertHTML(t, []byte(`{\rtf1\ansi`+tt.header+`\qj Text\line More\par}`))
			for _, want := range tt.want {
				if !strings.Contains(sheet, want) {
					t.Errorf("expected %q in the style sheet:\n%s", want, sheet)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(sheet, not) {
					t.Errorf("expected no %q in the style sheet:\n%s", not, sheet)
				}
			}
		})
	}
}

// TestExactLineRule checks that a paragraph of a negative \sl has lines of
// an exact height, which its runs do not change, as all the lines of
// libreoffice/rtf/tdf136587-no-style-name.rtf.
func TestExactLineRule(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\sl-240 Small {\fs48 Big}\par\pard\sl240 Auto\par}`))
	if strings.Count(html, "-ivy-line-rule: exact") != 1 {
		t.Errorf("expected one paragraph of exact lines:\n%s", html)
	}
}
