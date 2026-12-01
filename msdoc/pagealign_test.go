package msdoc

import (
	"strings"
	"testing"

	"github.com/xo/ivy"
)

// TestPageAlign checks that the vertical alignment of a section, sprmSVjc,
// gives the pages of the section -ivy-page-align (D82), as the sections of
// libreoffice/doc/tdf36117-vertical-adjustment.doc and the letter of
// poi/doc/57843.doc.
func TestPageAlign(t *testing.T) {
	for _, tt := range []struct {
		name  string
		word6 bool
		vjc   byte
		want  string
	}{
		{"top", false, 0, ""},
		{"center", false, 1, "-ivy-page-align: center;"},
		{"justify", false, 2, "-ivy-page-align: justify;"},
		{"bottom", false, 3, "-ivy-page-align: bottom;"},
		{"word6 center", true, 1, "-ivy-page-align: center;"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// the Sepx at the start of the stream WordDocument: its size,
			// then sprmSVjc and its operand of one byte
			sepx := []byte{3, 0, 0x1A, 0x30, tt.vjc}
			if tt.word6 {
				sepx = []byte{2, 0, 159, tt.vjc}
			}
			// the PlcfSed of one section: two CPs and a Sed whose fcSepx
			// is 0
			plc := append(u32s(0, 100), make([]byte, 12)...)
			p := testParser(plc, nil)
			p.s.word, p.s.word6 = sepx, tt.word6
			p.s.fib.fcLcb[fcPlcfSed] = [2]uint32{0, uint32(len(plc))}
			sp := p.sectionPage(0, ivy.Paper{})
			if sp.vjc != tt.vjc {
				t.Fatalf("got vjc %d, want %d", sp.vjc, tt.vjc)
			}
			sheet := p.sectionCSS([]docSection{{name: "s1", page: sp}})
			if tt.want == "" {
				if strings.Contains(sheet, "-ivy-page-align") {
					t.Errorf("expected no vertical alignment:\n%s", sheet)
				}
				return
			}
			if !strings.Contains(sheet, tt.want) {
				t.Errorf("expected %q in the style sheet:\n%s", tt.want, sheet)
			}
		})
	}
}
