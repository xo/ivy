package msdoc

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

// The tests of this file come from the faults that the visual review found
// in the files of Word 97 against the export of Word.

// TestWindowsFonts checks that a font of the name of a character set, such
// as Times New Roman Cyr, takes the name of the font that Windows draws for
// it, with the height of its lines, as in poi/doc/bug50955.doc.
func TestWindowsFonts(t *testing.T) {
	ffn := func(name string) []byte {
		b := make([]byte, 39)
		for _, c := range utf16.Encode([]rune(name)) {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
		return append([]byte{byte(len(b))}, b...)
	}
	buf := u16s(2, 0)
	buf = append(buf, ffn("Times New Roman Cyr")...)
	buf = append(buf, ffn("Arial CE")...)
	fonts := parseFonts(buf, 10)
	if len(fonts) != 2 || fonts[0].name != "Times New Roman" || fonts[1].name != "Arial" {
		t.Fatalf("got the fonts %v, want Times New Roman and Arial", fonts)
	}
	p := testParser(nil, nil)
	p.fonts = fonts
	if ratio, known := p.lineRatio(0); !known || ratio != 1.1499 {
		t.Errorf("got the line ratio %g, %t, want 1.1499 of Times New Roman", ratio, known)
	}
}

// TestCellPadding checks that the padding of sprmTCellPadding comes over
// the padding of sprmTCellPaddingDflt, whatever their order, and that the
// padding at the left and the right gives back half of the border, which
// the layout takes from the cell, as in poi/doc/bug51834.doc.
func TestCellPadding(t *testing.T) {
	def := append(append(u16s(0), 1), u16s(0xFF94, 9900)...)
	cell := u16s(0, 0)
	for range 4 {
		cell = append(cell, 8, 1, 1, 0) // a single line of 1 point
	}
	def = append(def, cell...)
	binary.LittleEndian.PutUint16(def, uint16(len(def)-1))
	row := &tap{}
	for _, s := range []sprm{
		{op: sprmTDefTable, operand: def},
		// the cell: 0 at the top and the bottom, 108 twips at the left
		// and the right
		{op: sprmTCellPadding, operand: []byte{6, 0, 1, 0x05, 3, 0, 0}},
		{op: sprmTCellPadding, operand: []byte{6, 0, 1, 0x0A, 3, 108, 0}},
		// the row: 0 on all sides
		{op: sprmTCellPaddingDflt, operand: []byte{6, 0, 1, 0x0F, 3, 0, 0}},
	} {
		applyTap(row, s)
	}
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"A"}, tap: row}}, page{})
	if html, want := b.String(), "padding: 0pt 4.9pt 0pt 4.9pt"; !strings.Contains(html, want) {
		t.Errorf("expected %q in the table:\n%s", want, html)
	}
}

// TestAddSpacing checks that the spacing before a paragraph is a padding,
// which does not collapse with the spacing after the paragraph before,
// when the Dop has the flag fDontUseHTMLParagraphAutoSpacing or is older
// than a Dop2000, as in poi/doc/53379.doc.
func TestAddSpacing(t *testing.T) {
	for _, tt := range []struct {
		name string
		dop  []byte
		want bool
	}{
		{"dop97", make([]byte, 500), true},
		{"dop2000", make([]byte, 544), false},
		{"flag", append(make([]byte, coptsHTMLSpacingByte), coptsHTMLSpacingBit, 0, 0, 0), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := testParser(tt.dop, nil)
			p.s.fib.fcLcb[fcDop] = [2]uint32{0, uint32(len(tt.dop))}
			if got := p.addsSpacing(); got != tt.want {
				t.Errorf("got %t, want %t", got, tt.want)
			}
		})
	}
	p := testParser(nil, nil)
	p.addSpacing = true
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pap: pap{before: 120, after: 120}, runs: []run{{text: "x"}}})
	if html := b.String(); !strings.Contains(html, "padding-top: 6pt; margin-bottom: 6pt") {
		t.Errorf("expected the spacing before as a padding:\n%s", html)
	}
}

// TestEndBreak checks that a line break at the end of a paragraph starts a
// line of its own, as in Word.
func TestEndBreak(t *testing.T) {
	p := testParser(nil, nil)
	var b strings.Builder
	p.writeParagraph(&b, paragraph{runs: []run{{text: "Joe Drew\n"}}})
	if html := b.String(); !strings.HasSuffix(html, "Joe Drew<br><br></p>\n") {
		t.Errorf("expected a line after the break:\n%s", html)
	}
}
