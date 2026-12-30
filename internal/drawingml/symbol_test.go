package drawingml

import (
	"encoding/binary"
	"sort"
	"strings"
	"testing"

	"github.com/xo/okage/svg"
)

// TestSymbolBullet checks that a bullet of a symbol font draws the glyph of
// that font when the font database has it, with the code of symbolCode,
// and a character of Unicode when it does not.
func TestSymbolBullet(t *testing.T) {
	db := svg.NewFontDatabase()
	if ids := db.LoadFontData(symbolFontData("Wingdings", 0x2d, 0x6c)); len(ids) != 1 {
		t.Fatalf("expected one face of the test font, got: %d", len(ids))
	}
	run := RunStyle{}
	run.Size.Set(20)
	tests := []struct {
		name     string
		char     string
		font     string
		symFont  string
		symCode  rune
		db       *svg.FontDatabase
		contains string
	}{
		{"mailbox of U+272D", "✭", "Wingdings", "", 0, db, `font-family:&#34;Wingdings&#34;;color:rgba(0,0,0,1.000)">&#xf02d;`},
		{"private area", "\uf06c", "Wingdings", "", 0, db, `font-family:&#34;Wingdings&#34;;color:rgba(0,0,0,1.000)">&#xf06c;`},
		{"code of a format", "●", "", "Wingdings", 0x6c, db, `&#xf06c;`},
		{"no font database", "✭", "Wingdings", "", 0, nil, `>•</span>`},
		{"character the font lacks", "ü", "Wingdings", "", 0, db, `✔`},
		{"font that the database lacks", "§", "Wingdings 2", "", 0, db, `▪`},
		{"font that is not a symbol font", "-", "Arial", "", 0, db, `>-</span>`},
	}
	for _, tc := range tests {
		p := Paragraph{Runs: []Run{{Text: "a", Style: run}}}
		p.Style.Indent.Set(-18)
		p.Style.Bullet.Set(Bullet{Kind: BulletChar, Char: tc.char, SymbolFont: tc.symFont, SymbolCode: tc.symCode})
		p.Style.BulletFont.Set(tc.font)
		var sb strings.Builder
		writeBullet(&sb, &p, &run, nil, 1, false, tc.db)
		got := strings.ReplaceAll(sb.String(), "\uf02d", "&#xf02d;")
		got = strings.ReplaceAll(got, "\uf06c", "&#xf06c;")
		if !strings.Contains(got, tc.contains) {
			t.Errorf("%s: expected %s, got %s", tc.name, tc.contains, got)
		}
	}
}

// symbolFontData returns a TrueType font of the family name whose table
// cmap is a symbol cmap of Windows (platform 3, encoding 0), with an empty
// glyph for the character U+F000 plus each of codes.
func symbolFontData(name string, codes ...rune) []byte {
	be := binary.BigEndian
	n := len(codes) + 1
	head := make([]byte, 54)
	be.PutUint32(head[0:], 0x00010000)
	be.PutUint32(head[12:], 0x5F0F3CF5)
	be.PutUint16(head[18:], 1000)
	be.PutUint16(head[50:], 0)
	hhea := make([]byte, 36)
	be.PutUint32(hhea[0:], 0x00010000)
	be.PutUint16(hhea[4:], 800)
	be.PutUint16(hhea[6:], 0xFF38)
	be.PutUint16(hhea[34:], uint16(n))
	maxp := make([]byte, 32)
	be.PutUint32(maxp[0:], 0x00010000)
	be.PutUint16(maxp[4:], uint16(n))
	hmtx := make([]byte, 4*n)
	for i := range n {
		be.PutUint16(hmtx[4*i:], 600)
	}
	loca := make([]byte, 2*(n+1))
	// cmap: one subtable of format 4 with a segment of one character for
	// each code, and the last segment 0xFFFF.
	sorted := append([]rune(nil), codes...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	segs := len(sorted) + 1
	sub := make([]byte, 14+8*segs+2)
	be.PutUint16(sub[0:], 4)
	be.PutUint16(sub[2:], uint16(len(sub)))
	be.PutUint16(sub[6:], uint16(2*segs))
	ends, starts := sub[14:], sub[14+2*segs+2:]
	deltas, offsets := starts[2*segs:], starts[4*segs:]
	for i, c := range sorted {
		r := uint16(0xF000 + c)
		be.PutUint16(ends[2*i:], r)
		be.PutUint16(starts[2*i:], r)
		be.PutUint16(deltas[2*i:], uint16(i+1)-r)
		be.PutUint16(offsets[2*i:], 0)
	}
	be.PutUint16(ends[2*(segs-1):], 0xFFFF)
	be.PutUint16(starts[2*(segs-1):], 0xFFFF)
	be.PutUint16(deltas[2*(segs-1):], 1)
	cmap := make([]byte, 12, 12+len(sub))
	be.PutUint16(cmap[2:], 1)
	be.PutUint16(cmap[4:], 3)
	be.PutUint16(cmap[6:], 0)
	be.PutUint32(cmap[8:], 12)
	cmap = append(cmap, sub...)
	// name: the family (1), the subfamily (2) and the PostScript name (6)
	// in UTF-16 of Windows
	var strs []byte
	rec := func(id uint16, s string) []byte {
		r := make([]byte, 12)
		be.PutUint16(r[0:], 3)
		be.PutUint16(r[2:], 1)
		be.PutUint16(r[4:], 0x409)
		be.PutUint16(r[6:], id)
		be.PutUint16(r[8:], uint16(2*len(s)))
		be.PutUint16(r[10:], uint16(len(strs)))
		for _, c := range s {
			strs = be.AppendUint16(strs, uint16(c))
		}
		return r
	}
	recs := append(append(rec(1, name), rec(2, "Regular")...), rec(6, strings.ReplaceAll(name, " ", ""))...)
	nameT := make([]byte, 6)
	be.PutUint16(nameT[2:], 3)
	be.PutUint16(nameT[4:], uint16(6+len(recs)))
	nameT = append(append(nameT, recs...), strs...)
	os2 := make([]byte, 78)
	be.PutUint16(os2[4:], 400)
	be.PutUint16(os2[6:], 5)
	post := make([]byte, 32)
	be.PutUint32(post[0:], 0x00030000)
	tables := []struct {
		tag  string
		data []byte
	}{
		{"OS/2", os2}, {"cmap", cmap}, {"glyf", nil}, {"head", head}, {"hhea", hhea},
		{"hmtx", hmtx}, {"loca", loca}, {"maxp", maxp}, {"name", nameT}, {"post", post},
	}
	out := make([]byte, 12+16*len(tables))
	be.PutUint32(out[0:], 0x00010000)
	be.PutUint16(out[4:], uint16(len(tables)))
	for i, tb := range tables {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		r := out[12+16*i:]
		copy(r, tb.tag)
		be.PutUint32(r[8:], uint32(len(out)))
		be.PutUint32(r[12:], uint32(len(tb.data)))
		out = append(out, tb.data...)
	}
	return out
}
