package msdoc

import (
	"strings"
	"testing"
)

// TestHyphenation checks that the style sheet hyphenates a document with
// the flag fAutoHyphen of the Dop, with the hyphenation zone of its
// dxaHotZ, and that a paragraph with sprmPFNoAutoHyph is not hyphenated
// (D112).
func TestHyphenation(t *testing.T) {
	for _, tt := range []struct {
		name string
		b5   byte
		want string
	}{
		{"none", 0x08, ""},
		{"fAutoHyphen", 0x18, "hyphens: auto;\n  hyphenate-limit-chars: auto 2 3;\n  hyphenate-limit-zone: 21.25pt;"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dop := make([]byte, 18)
			dop[5] = tt.b5
			dop[14] = 425 & 0xff
			dop[15] = 425 >> 8
			p := testParser(dop, nil)
			p.s.fib.fcLcb[fcDop] = [2]uint32{0, uint32(len(dop))}
			sheet := p.css(page{})
			if tt.want == "" && strings.Contains(sheet, "hyphens") {
				t.Errorf("expected no hyphenation:\n%s", sheet)
			}
			if tt.want != "" && !strings.Contains(sheet, tt.want) {
				t.Errorf("expected %q:\n%s", tt.want, sheet)
			}
			var pp pap
			applyPap(&pp, sprm{op: sprmPFNoAutoHyph, operand: []byte{1}})
			p.styles = parseStyles(nil, 0)
			var b strings.Builder
			p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "x", chp: defaultChp()}}})
			if got := strings.Contains(b.String(), "hyphens: manual"); got != (tt.want != "") {
				t.Errorf("got a paragraph without hyphenation %t: %s", got, b.String())
			}
			// the text of a hyphenated document without a language is in
			// American English
			wantLang := map[bool]string{true: "en-US", false: ""}[tt.want != ""]
			if got := p.textLang(""); got != wantLang {
				t.Errorf("got the language %q, want %q", got, wantLang)
			}
			if got := p.textLang("de"); got != "de" {
				t.Errorf("got the language %q, want de", got)
			}
		})
	}
}
