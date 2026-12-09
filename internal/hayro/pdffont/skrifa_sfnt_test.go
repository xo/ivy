package pdffont

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	ot "github.com/xo/okage/typesetting/font/opentype"
	"golang.org/x/image/font/gofont/goregular"
)

// This file ports no upstream file. It tests the change of sfntTables from
// skrifa.

func TestSfntTablesCut(t *testing.T) {
	data := bytes.Clone(goregular.TTF)
	numTables := int(binary.BigEndian.Uint16(data[4:]))
	// the record of the table that ends last, and that of the first table
	last, lastEnd := 0, uint32(0)
	for i := range numTables {
		rec := 12 + 16*i
		end := binary.BigEndian.Uint32(data[rec+8:]) + binary.BigEndian.Uint32(data[rec+12:])
		if end >= lastEnd {
			last, lastEnd = rec, end
		}
	}
	lastTag := ot.Tag(binary.BigEndian.Uint32(data[last:]))
	lastStart := binary.BigEndian.Uint32(data[last+8:])
	binary.BigEndian.PutUint32(data[last+12:], 0xffffffff)
	first := 12
	if first == last {
		first += 16
	}
	firstTag := ot.Tag(binary.BigEndian.Uint32(data[first:]))
	binary.BigEndian.PutUint32(data[first+8:], uint32(len(data)+1))
	tabs, err := sfntTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, exp := len(tabs[lastTag]), len(data)-int(lastStart); got != exp {
		t.Errorf("expected the table %v cut to %d bytes, got: %d", lastTag, exp, got)
	}
	if _, ok := tabs[firstTag]; ok {
		t.Errorf("expected the table %v, which starts past the end, skipped", firstTag)
	}
	// the font still reads with the cut table
	if _, err := newSfntProgram(bytes.Clone(goregular.TTF)[:len(goregular.TTF)-2], 0); err != nil {
		t.Errorf("expected a font with a short last table to read, got: %v", err)
	}
}

// TestSfntTablesUnpadded makes sure that a font whose tables have no
// padding reads, and that the reader does not change its data. ot.WriteTTF
// appends the padding of a checksum to each table, and it wrote over the
// version of the table maxp that followed the table name in the Arabic
// fonts of the file arabic-cid-truetype of pdf.js.
func TestSfntTablesUnpadded(t *testing.T) {
	ld, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	var list []ot.Table
	odd := false
	for _, tag := range ld.Tables() {
		raw, err := ld.RawTable(tag)
		if err != nil {
			t.Fatal(err)
		}
		if tag == tagCmap {
			continue
		}
		odd = odd || len(raw)%4 != 0
		list = append(list, ot.Table{Tag: tag, Content: raw})
	}
	if !odd {
		t.Fatal("expected a table with a length that is not a multiple of 4")
	}
	// ot.WriteTTF does not pad the tables. The font has no cmap table, so
	// the reader builds the font twice.
	data := ot.WriteOpentype(list, ot.TrueType)
	orig := bytes.Clone(data)
	p, err := newFontProgram(data, 0)
	if err != nil {
		t.Fatalf("expected the font to read, got: %v", err)
	}
	if !bytes.Equal(data, orig) {
		t.Error("the reader changed the data of the font")
	}
	if n := len(p.outline(36).Elements()); n == 0 {
		t.Error("expected the outline of glyph 36")
	}
}

// TestLocaFormat checks that a font whose head table gives an
// indexToLocFormat other than 0 or 1 reads its loca table by its size, as
// FreeType reads it, and that the data of the caller stays
// (pdfjs/pdf/issue2537r.pdf).
func TestLocaFormat(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "fonts", "liberation", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	tabs, err := sfntTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	head := tabs[tagHead]
	if f := binary.BigEndian.Uint16(head[50:]); f != 1 {
		t.Fatalf("expected the long offsets of loca in Liberation Sans, got the format %d", f)
	}
	binary.BigEndian.PutUint16(head[50:], 256)
	p, err := newSfntProgram(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	pen := newOutlinePath()
	gid, _ := p.unicodeGlyph('L')
	p.outline(gid, pen)
	if len(pen.path.Elements()) == 0 {
		t.Error("expected the outline of L")
	}
	if got := binary.BigEndian.Uint16(head[50:]); got != 256 {
		t.Errorf("expected the data of the caller to stay, got %d", got)
	}
}

// TestShortGlyphTables checks that a font whose maxp table gives more glyphs
// than its loca and hmtx tables hold keeps the outlines and the advances of
// the glyphs that they hold, and that a glyph past their end has no outline
// (pdfjs/pdf/bug868745.pdf).
func TestShortGlyphTables(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "fonts", "liberation", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	tabs, err := sfntTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	maxp := tabs[tagMaxp]
	n := binary.BigEndian.Uint16(maxp[4:])
	binary.BigEndian.PutUint16(maxp[4:], n+10)
	p, err := newSfntProgram(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	gid, ok := p.unicodeGlyph('L')
	if !ok {
		t.Fatal("expected the glyph of L")
	}
	pen := newOutlinePath()
	p.outline(gid, pen)
	if len(pen.path.Elements()) == 0 {
		t.Error("expected the outline of L")
	}
	if adv, ok := p.advance(gid); !ok || adv != 1139 {
		t.Errorf("expected the advance 1139 of L, got %g, %t", adv, ok)
	}
	pen = newOutlinePath()
	p.outline(GlyphID(n+5), pen)
	if len(pen.path.Elements()) != 0 {
		t.Error("expected no outline for a glyph past the end of loca")
	}
	if got := len(tabs[tagLoca]); got >= 4*(int(n)+11) {
		t.Errorf("expected the loca table of the caller to stay, got %d bytes", got)
	}
}

// TestBrokenGlyph checks that a font with a glyph that go-text cannot parse
// keeps the outlines of its other glyphs, that the broken glyph has no
// outline, and that the data of the caller stays (pdfjs/pdf/bug1175962.pdf).
func TestBrokenGlyph(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "fonts", "liberation", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	tabs, err := sfntTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Glyph 0 gives more contours than its data holds.
	glyf, loca := tabs[tagGlyf], tabs[tagLoca]
	binary.BigEndian.PutUint16(glyf[0:], 0x7fff)
	p, err := newSfntProgram(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	gid, ok := p.unicodeGlyph('L')
	if !ok {
		t.Fatal("expected the glyph of L")
	}
	pen := newOutlinePath()
	p.outline(gid, pen)
	if len(pen.path.Elements()) == 0 {
		t.Error("expected the outline of L")
	}
	if adv, ok := p.advance(gid); !ok || adv != 1139 {
		t.Errorf("expected the advance 1139 of L, got %g, %t", adv, ok)
	}
	pen = newOutlinePath()
	p.outline(0, pen)
	if len(pen.path.Elements()) != 0 {
		t.Error("expected no outline for the broken glyph 0")
	}
	if got := binary.BigEndian.Uint16(glyf[0:]); got != 0x7fff {
		t.Errorf("expected the glyf table of the caller to stay, got %#x", got)
	}
	if got := tabs[tagLoca]; !bytes.Equal(got, loca) {
		t.Error("expected the loca table of the caller to stay")
	}
}
