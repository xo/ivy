package vsd

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/vsdx/internal/hdgf"
)

// tokens returns the tokens of a formula: bytes, and numbers as the token
// 0x20 and 8 bytes.
func tokens(parts ...any) []byte {
	var b []byte
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			b = append(b, byte(p))
		case uint32:
			b = binary.LittleEndian.AppendUint32(b, p)
		case float64:
			b = append(b, 0x20)
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(p))
		}
	}
	return b
}

func TestDecodeFormula(t *testing.T) {
	tests := []struct {
		name string
		b    []byte
		want string
		ok   bool
	}{
		{"product", tokens(0x75, uint32(0x60000002), 0.5, tokMul, tokEnd), "Width*0.5", true},
		{"sheet", tokens(0x74, uint32(0x60000003), uint32(5), 0.5, tokMul, tokEnd), "Sheet.5!Height*0.5", true},
		{"guard", tokens(0x75, uint32(0x6000000c), 0x75, uint32(0x6000000a), tokSub, 0x80, uint32(0x40000041), tokEnd), "GUARD(EndX-BeginX)", true},
		{"nested", tokens(0x75, uint32(0x6000000a), 0x75, uint32(0x6000000c), tokAdd, 2.0, tokDiv, tokEnd), "(BeginX+EndX)/2", true},
		{"negative", tokens(0x75, uint32(0x60000002), -1.5, tokMul, tokEnd), "Width*(-1.5)", true},
		{"integer", tokens(0x62, 3, 0, tokEnd), "3", true},
		{"unknown cell", tokens(0x75, uint32(0x60000099), tokEnd), "", false},
		{"unknown token", tokens(0x99, tokEnd), "", false},
		{"two terms", tokens(1.0, 2.0, tokEnd), "", false},
		{"no end", tokens(1.0), "", false},
		{"short operator", tokens(1.0, tokAdd, tokEnd), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeFormula(tt.b)
			if got != tt.want || ok != tt.ok {
				t.Errorf("expected %q, %v, got: %q, %v", tt.want, tt.ok, got, ok)
			}
		})
	}
}

func TestReadFormulas(t *testing.T) {
	def := chunkDefs[0x8b]
	data := fixture.VSDNums(1, 2)
	data = append(data, 0)
	f := tokens(0x75, uint32(0x60000002), 1.0, tokMul, tokEnd)
	block := binary.LittleEndian.AppendUint32(nil, uint32(6+len(f)))
	block = append(append(block, 2, 0), f...)
	data = append(data, block...)
	cells := make(map[string]Cell)
	readCells(def, data, cells)
	readFormulas(def, data, 19, cells)
	if got := cells["X"]; got.V != "1" || got.F != "Width*1" {
		t.Errorf("expected the cell X 1 with Width*1, got: %+v", got)
	}
	if got := cells["Y"]; got.V != "2" || got.F != "" {
		t.Errorf("expected the cell Y 2, got: %+v", got)
	}
}

func TestReadCellsColor(t *testing.T) {
	cells := make(map[string]Cell)
	// a color of the table, then a color with its value and a
	// transparency of 51
	readCells(chunkDef{cells: []cellDef{col("A", 0), col("B", 5)}}, []byte{4, 0, 0, 0, 0, 0, 0x12, 0x34, 0x56, 51}, cells)
	if got := cells["A"].V; got != "4" {
		t.Errorf("expected the color 4, got: %q", got)
	}
	if got := cells["B"].V; got != "#123456" {
		t.Errorf("expected the color #123456, got: %q", got)
	}
	if got := cells["BTrans"].V; got != "0.2" {
		t.Errorf("expected the transparency 0.2, got: %q", got)
	}
}

func TestBuildText(t *testing.T) {
	text := []rune("ab\ncd￼e")
	items := buildText(text, []rowCount{{0, 1}, {1, 0}}, []rowCount{{0, 3}, {1, 0}}, true)
	want := []TextItem{
		{Kind: CharMark, IX: 0}, {Kind: ParaMark, IX: 0}, {Kind: TextRun, Text: "a"},
		{Kind: CharMark, IX: 1}, {Kind: TextRun, Text: "b\n"},
		{Kind: ParaMark, IX: 1}, {Kind: TextRun, Text: "cd"},
		{Kind: FieldMark, IX: 0}, {Kind: TextRun, Text: "e"},
	}
	if len(items) != len(want) {
		t.Fatalf("expected %+v, got: %+v", want, items)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Errorf("item %d: expected %+v, got: %+v", i, want[i], items[i])
		}
	}
}

func TestReadField(t *testing.T) {
	data := make([]byte, 20)
	data[7] = unitString
	binary.LittleEndian.PutUint32(data[8:], 3)
	cells := make(map[string]Cell)
	if id, ok := readField(data, cells); !ok || id != 3 {
		t.Errorf("expected the name 3, got: %d, %v", id, ok)
	}
	data[7] = unitDate
	binary.LittleEndian.PutUint64(data[8:], math.Float64bits(45000))
	if _, ok := readField(data, cells); ok || cells["Value"].V != "3/15/2023" {
		t.Errorf("expected the date 3/15/2023, got: %q", cells["Value"].V)
	}
}

func TestBMPFile(t *testing.T) {
	// a DIB of 1 by 1 pixel of 8 bits with 2 colors of the palette
	dib := make([]byte, 40+8+4)
	binary.LittleEndian.PutUint32(dib, 40)
	binary.LittleEndian.PutUint16(dib[14:], 8)
	binary.LittleEndian.PutUint32(dib[32:], 2)
	b := bmpFile(dib)
	if string(b[:2]) != "BM" || binary.LittleEndian.Uint32(b[10:]) != 14+48 {
		t.Errorf("unexpected header % x", b[:14])
	}
	if got := dibBitsOffset([]byte{1, 2}); got != 2 {
		t.Errorf("expected 2, got: %d", got)
	}
}

func TestPresentation(t *testing.T) {
	wmf := []byte{1, 0, 9, 0, 0, 3}
	b := binary.LittleEndian.AppendUint32(nil, 0xffffffff)
	b = binary.LittleEndian.AppendUint32(b, cfMetafilePict)
	b = binary.LittleEndian.AppendUint32(b, 4)
	for range 6 {
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(wmf)))
	b = append(b, wmf...)
	if got := presentation(b); string(got) != string(wmf) {
		t.Errorf("expected % x, got: % x", wmf, got)
	}
	if got := presentation(b[:30]); got != nil {
		t.Errorf("expected nothing, got: % x", got)
	}
	ole := fixture.CFB(fixture.CFBEntry{Name: "\x02OlePres000", Data: b})
	if got := olePicture(ole, ivy.Limits{}); string(got) != string(wmf) {
		t.Errorf("expected % x, got: % x", wmf, got)
	}
}

// drawing returns a drawing of each version with a style, a master, a
// group, text and a background page.
func drawing(version int) fixture.VSD {
	shape := func(id uint32, parent, master, masterShape int) []fixture.VSDChunk {
		return []fixture.VSDChunk{fixture.VSDShape(0x48, id, 1, parent, master, masterShape, 0, 0, 0)}
	}
	page := shape(1, -1, -1, -1)
	page = append(page, fixture.VSDXForm(2, 1, 3, 1, 1), fixture.VSDFill(2, 0xff0000), fixture.VSDText(2, version, "Hi"))
	page = append(page, fixture.VSDRect(2, 1, 1)...)
	page = append(page, fixture.VSDShape(0x47, 2, 1, -1, -1, -1, 0, 0, 0), fixture.VSDXForm(2, 3, 3, 1, 1))
	page = append(page, shape(3, 2, 0, 1)...)
	page = append(page, fixture.VSDXForm(2, 0.5, 0.5, 1, 1))
	master := append([]fixture.VSDChunk{fixture.VSDShape(0x48, 0xffffffff, 0, -1, -1, -1, 0, 0, 0), fixture.VSDFill(1, 0x00ff00)}, fixture.VSDRect(1, 1, 1)...)
	return fixture.VSD{
		Version: version,
		Colors:  []uint32{0x000000, 0xffffff},
		Fonts:   []string{"Arial"},
		Styles: [][]fixture.VSDChunk{{
			fixture.VSDStyle(0, -1, -1, -1), fixture.VSDLine(2, 0.01, 0x000000, 1), fixture.VSDFill(2, 0xffffff),
		}},
		Masters: []fixture.VSDMaster{{Shapes: [][]fixture.VSDChunk{master}}},
		Pages: []fixture.VSDPage{
			{Width: 4, Height: 4, BackPage: 1, Chunks: page},
			{Width: 4, Height: 4, Background: true, BackPage: -1},
		},
	}
}

func TestRead(t *testing.T) {
	for _, version := range []int{6, 11} {
		v := drawing(version)
		doc, err := Read(t.Context(), v.Document(), ivy.Limits{})
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		if doc.Version != version || len(doc.Colors) != 2 || doc.Fonts[0] != "Arial" {
			t.Errorf("version %d: unexpected document %+v", version, doc)
		}
		if st := doc.Styles[0]; st == nil || st.Cells["LineWeight"].V != "0.01" || st.Cells["FillForegnd"].V != "#FFFFFF" {
			t.Errorf("version %d: unexpected style %+v", version, st)
		}
		if len(doc.Pages) != 2 || doc.Pages[0].BackPage != 1 || !doc.Pages[1].Background || doc.Pages[0].Background {
			t.Fatalf("version %d: unexpected pages %+v", version, doc.Pages)
		}
		p := doc.Pages[0]
		if p.Sheet.Cells["PageWidth"].V != "4" {
			t.Errorf("version %d: unexpected page sheet %+v", version, p.Sheet.Cells)
		}
		if len(p.Shapes) != 2 {
			t.Fatalf("version %d: expected 2 shapes, got: %d", version, len(p.Shapes))
		}
		s := p.Shapes[0]
		if s.ID != 1 || s.Type != "Shape" || s.Cells["PinX"].V != "1" || s.Cells["FillForegnd"].V != "#FF0000" {
			t.Errorf("version %d: unexpected shape %+v", version, s)
		}
		if len(s.Text) != 1 || s.Text[0].Text != "Hi" {
			t.Errorf("version %d: unexpected text %+v", version, s.Text)
		}
		if g := s.Sections["Geometry0"]; g == nil || len(g.Rows) != 5 || g.Rows[1].T != "LineTo" || g.Rows[2].Cells["Y"].V != "1" {
			t.Errorf("version %d: unexpected geometry %+v", version, g)
		}
		g := p.Shapes[1]
		if g.Type != "Group" || len(g.Children) != 1 || g.Children[0].Master != 0 || g.Children[0].MasterShape != 1 {
			t.Errorf("version %d: unexpected group %+v", version, g)
		}
		m := doc.Masters[0]
		if m == nil || len(m.Shapes) != 1 || m.Shapes[0].ID != 1 || m.Shapes[0].Cells["FillForegnd"].V != "#00FF00" {
			t.Errorf("version %d: unexpected master %+v", version, m)
		}
	}
}

func TestReadErrors(t *testing.T) {
	v := fixture.VSD{Version: 5}
	if _, err := Read(t.Context(), v.Document(), ivy.Limits{}); !errors.Is(err, hdgf.ErrOldVersion) {
		t.Errorf("expected %v, got: %v", hdgf.ErrOldVersion, err)
	}
	if _, err := Read(t.Context(), []byte("not visio"), ivy.Limits{}); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected %v, got: %v", ivy.ErrFormat, err)
	}
}
