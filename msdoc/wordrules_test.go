package msdoc

import (
	"strings"
	"testing"
)

// The tests of this file check the rules of the layout of Word of D77.

// TestWordRules checks that the style sheet gives the line breaks of Word
// 97, which keep the text after a slash on the line (poi/doc/53379.doc),
// the justification of a line that ends in a break of text wrapping with
// the flag fExpShRtn of the Dop, and the shrink of the spaces of a
// justified line of a file of Word 95 with the flag fDntBlnSbDbWid, as
// Word breaks the lines of poi/doc/bug51944.doc, and not of a file of Word
// 97 (poi/doc/64132.doc).
func TestWordRules(t *testing.T) {
	for _, tt := range []struct {
		name    string
		copts60 byte
		nFib    uint16
		justify bool
		shrink  bool
	}{
		{"none", 0, nFibWord97, false, false},
		{"fExpShRtn", 0x20, nFibWord97, true, false},
		{"fDntBlnSbDbWid", 0x80, nFibWord97, false, false},
		{"fDntBlnSbDbWid of Word 95", 0x80, 104, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dop := make([]byte, 12)
			dop[9] = tt.copts60
			p := testParser(dop, nil)
			p.s.fib.fcLcb[fcDop] = [2]uint32{0, uint32(len(dop))}
			p.s.fib.nFib = tt.nFib
			sheet := p.css(page{})
			if !strings.Contains(sheet, "-ivy-line-break: word97") {
				t.Errorf("expected the line breaks of Word 97:\n%s", sheet)
			}
			if got := strings.Contains(sheet, "-ivy-break-justify: justify"); got != tt.justify {
				t.Errorf("got the justification of a line that ends in a break %t, want %t:\n%s", got, tt.justify, sheet)
			}
			if got := strings.Contains(sheet, "-ivy-space-shrink: 20%"); got != tt.shrink {
				t.Errorf("got the shrink of the spaces %t, want %t:\n%s", got, tt.shrink, sheet)
			}
		})
	}
}

// TestExactLineRule checks that a paragraph of an exact line spacing, a
// negative dyaLine without fMultLinespace, has lines of an exact height,
// which its runs do not change.
func TestExactLineRule(t *testing.T) {
	for _, tt := range []struct {
		name    string
		operand []byte
		exact   bool
	}{
		{"exact", []byte{0x10, 0xff, 0, 0}, true},
		{"at least", []byte{0xf0, 0x00, 0, 0}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var pp pap
			applyPap(&pp, sprm{op: sprmPDyaLine, operand: tt.operand})
			p := &parser{styles: parseStyles(nil, 0)}
			var b strings.Builder
			p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "x", chp: defaultChp()}}})
			if got := strings.Contains(b.String(), "-ivy-line-rule: exact"); got != tt.exact {
				t.Errorf("got exact lines %t, want %t: %s", got, tt.exact, b.String())
			}
		})
	}
}
