package msdoc

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file come from the faults that the visual review found
// in the files of Word 6 and Word 95, and in the shading of the
// paragraphs of Word 97, against the export of Word.

// TestWord6Headers checks that a section of Word 6 has the stories of the
// bits of its grpfIhdt, after the separators of the bits of the grpfIhdt of
// the Dop, as in poi/doc/bug50955.doc.
func TestWord6Headers(t *testing.T) {
	text := "Text.\r"
	// a separator of the footnotes, then the odd header and the odd
	// footer, each with the paragraph mark that ends the story
	stories := "Sep\r\rHead\r\rFoot\r\r"
	w := make([]byte, 0x300+len(text)+len(stories), 0x500)
	le := binary.LittleEndian
	le.PutUint16(w, wIdentWord6)
	le.PutUint16(w[2:], 0x0065)
	le.PutUint32(w[word6FcMinOffset:], 0x300)
	le.PutUint32(w[word6FcMacOffset:], uint32(len(w)))
	le.PutUint32(w[word6CcpOffset:], uint32(len(text)))
	le.PutUint32(w[word6CcpOffset+8:], uint32(len(stories)))
	copy(w[0x300:], text+stories)
	pair := func(off int, b []byte) {
		le.PutUint32(w[off:], uint32(len(w)))
		le.PutUint32(w[off+4:], uint32(len(b)))
		w = append(w, b...)
	}
	// the Dop: grpfIhdt in its second byte, with the separator of the
	// footnotes
	pair(word6Dop, []byte{0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0xD0, 0x02})
	pair(word6PlcfHdd, u32s(0, 5, 11, 17, 18))
	// sprmSGprfIhdt of Word 6: the odd header and the odd footer
	sepxAt := len(w)
	w = append(w, 2, 0, 153, 0x0A)
	pair(word6PlcfSed, append(u32s(0, uint32(len(text))), sed(uint32(sepxAt))...))
	buf := fixture.CFB(fixture.CFBEntry{Name: "WordDocument", Data: w})
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	got := htmlOf(t, d)
	for _, want := range []string{"running(hdr-odd); display: flow-root\"><p", ">Head<", ">Foot<"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in the html:\n%s", want, got)
		}
	}
	if strings.Contains(got, ">Sep<") {
		t.Errorf("expected no separator in the headers:\n%s", got)
	}
}

// TestWord6Table checks that the modifiers of a row of Word 6 give the
// cells, their borders of 2 bytes and their shading, and that the cells
// that merge become one cell, as in poi/doc/bug49933.doc.
func TestWord6Table(t *testing.T) {
	// a border of 2 bytes: a width of 2 units of 0.75 point, single, of
	// the Ico 15
	brc := u16s(2 | 1<<3 | 15<<6)
	def := append(u16s(0), 3)
	def = append(def, u16s(0, 1440, 2880, 4320)...)
	for _, grf := range []uint16{1, 2, 0} {
		def = append(def, u16s(grf)...)
		for range 4 {
			def = append(def, brc...)
		}
	}
	binary.LittleEndian.PutUint16(def, uint16(len(def)-1))
	grpprl := append([]byte{24, 1, word6SprmTDefTable}, def...)
	// sprmTDefTableShd of Word 6: a solid black cell, and sprmPPc and
	// sprmPDxaAbs of a frame at the right
	grpprl = append(grpprl, 191, 2, 0x01, 0x04, 29, 0x60, 26, 0xF8, 0xFF)
	var pp pap
	for s := range word6Sprms(grpprl) {
		applyPap(&pp, s)
	}
	if !pp.inTable || pp.tap == nil || len(pp.tap.cells) != 3 {
		t.Fatalf("got the row %+v, want 3 cells in a table", pp.tap)
	}
	if b := pp.tap.cells[0].borders[0]; b.width != 1.5 || b.typ != 1 || b.color != icoColors[15] {
		t.Errorf("got the border %+v, want 1.5 points, single, dark gray", b)
	}
	if s := pp.tap.cells[0].shading; !s.set || s.color != 0 {
		t.Errorf("got the shading %+v, want black", s)
	}
	if pp.dxaAbs != dxaAbsRight || pp.pcHorz != 1 {
		t.Errorf("got the frame %d from %d, want at the right of the margin", pp.dxaAbs, pp.pcHorz)
	}
	row := mergeRow(tableRow{cells: []string{"A", "", "C"}, tap: pp.tap})
	if len(row.cells) != 2 || row.cells[1] != "C" || len(row.tap.centers) != 3 || row.tap.centers[1] != 2880 {
		t.Errorf("got the cells %q at %v, want A to 2880 and C", row.cells, row.tap.centers)
	}
}

// TestWord6Picture checks that a picture of Word 6 is the Windows metafile
// after its PICF of 58 bytes in the stream WordDocument, as in
// poi/doc/bug50955.doc.
func TestWord6Picture(t *testing.T) {
	wmf := append(u16s(1, 9, 0x0300), make([]byte, 12)...)
	picf := make([]byte, word6PicfSize, word6PicfSize+len(wmf))
	le := binary.LittleEndian
	le.PutUint32(picf, uint32(len(picf)+len(wmf)))
	le.PutUint16(picf[4:], word6PicfSize)
	le.PutUint16(picf[6:], 8) // MM_ANISOTROPIC
	le.PutUint16(picf[28:], 700)
	le.PutUint16(picf[30:], 700)
	le.PutUint16(picf[32:], 500)
	le.PutUint16(picf[34:], 1000)
	word := append(make([]byte, 16), append(picf, wmf...)...)
	p := testParser(nil, nil)
	p.s.word6, p.s.word = true, word
	var c chp
	for s := range word6Sprms([]byte{117, 1, word6SprmCPicLocation, 4, 16, 0, 0, 0}) {
		applyChp(&c, s, &c)
	}
	pic := p.picture(t.Context(), c)
	if pic == nil || pic.width != 17.5 || pic.height != 35 || !strings.HasSuffix(pic.name, ".wmf") {
		t.Fatalf("got the picture %+v, want a metafile of 17.5 by 35 points", pic)
	}
	if !bytes.Equal(p.media[0].data, wmf) {
		t.Errorf("got the file % x, want the metafile", p.media[0].data)
	}
}

// TestWidowControl checks that a paragraph whose sprmPFWidowControl is off
// lets one of its lines stay alone on a page, as in poi/doc/bug50955.doc.
func TestWidowControl(t *testing.T) {
	var pp pap
	for s := range word6Sprms([]byte{51, 0}) {
		applyPap(&pp, s)
	}
	p := testParser(nil, nil)
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "x"}}})
	if html := b.String(); !strings.Contains(html, "orphans: 1; widows: 1") {
		t.Errorf("expected no control of the widows:\n%s", html)
	}
}

// TestParagraphShading checks that a shading fills the paragraph, below
// its spacing before, as in libreoffice/doc/tdf123433-fill-style-stop.doc.
func TestParagraphShading(t *testing.T) {
	var pp pap
	for s := range word6Sprms([]byte{47, 2 << 5, 0}) {
		applyPap(&pp, s)
	}
	pp.before = 120
	p := testParser(nil, nil)
	p.addSpacing = true
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "x"}}})
	if html := b.String(); !strings.Contains(html, "margin-top: 6pt; background-color: #0000ff") {
		t.Errorf("expected a blue shading below the spacing:\n%s", html)
	}
}

// TestWord6FarEastSize checks that a character without a size has 12
// points in a file of Word 95 for East Asia, as Word draws
// poi/doc/bug51944.doc, and 10 points in another file of Word 6.
func TestWord6FarEastSize(t *testing.T) {
	for _, tt := range []struct {
		wIdent uint16
		want   int
	}{
		{wIdentWord6, 20},
		{wIdentWord95FarEast, 24},
	} {
		// the stream WordDocument of a file of Word 6, with the wIdent
		d, err := Open(t.Context(), bytes.NewReader(word6Section([]byte{2, 0, 142, 2})))
		if err != nil {
			t.Fatal(err)
		}
		w := bytes.Clone(d.streams.word)
		binary.LittleEndian.PutUint16(w, tt.wIdent)
		d, err = Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "WordDocument", Data: w})))
		if err != nil {
			t.Fatal(err)
		}
		if got := d.parser.charProps(nil, -1, nil).hps; got != tt.want {
			t.Errorf("wIdent %#x: expected a size of %d half points, got %d", tt.wIdent, tt.want, got)
		}
	}
}
