package vsd

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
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
		{"use", tokens(tokString, 3, 0x41, 0, 0x22, 0, 0x62, 0, 0, 0, tokCallN, uint32(1), uint32(0x4000008b), tokEnd), `USE("A""b")`, true},
		{"use of two", tokens(tokString, 0, 0, 0, tokString, 0, 0, 0, tokCallN, uint32(2), uint32(0x4000008b), tokEnd), `USE("","")`, true},
		{"guard of a count", tokens(1.0, tokCallN2, uint32(1), uint32(0x40000041), tokEnd), "GUARD(1)", true},
		{"guard of a wrong count", tokens(1.0, 1.0, tokCallN2, uint32(2), uint32(0x40000041), tokEnd), "", false},
		{"use without a count", tokens(tokString, 0, 0, 0, 0x80, uint32(0x4000008b), tokEnd), "", false},
		{"short string", tokens(tokString, 3, 0x41, 0), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeFormula(tt.b, 11)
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
	readFormulas(def, data, 19, 11, cells)
	if got := cells["X"]; got.V != "1" || got.F != "Width*1" {
		t.Errorf("expected the cell X 1 with Width*1, got: %+v", got)
	}
	if got := cells["Y"]; got.V != "2" || got.F != "" {
		t.Errorf("expected the cell Y 2, got: %+v", got)
	}
	if _, ok := decodeFormula(tokens(tokString, 0, 0, 0, tokEnd), 6); ok {
		t.Error("expected no string in a formula of Visio 6")
	}
}

// TestReadFormulasLine checks that a chunk Line keeps only the formulas of
// its arrows, such as USE("Generalization Arrow").
func TestReadFormulasLine(t *testing.T) {
	def := chunkDefs[0x85]
	data := make([]byte, 35)
	data[25] = 254
	use := tokens(tokString, 1, 0x47, 0, 0, 0, tokCallN, uint32(1), uint32(0x4000008b), tokEnd)
	weight := tokens(1.0, tokEnd)
	for ix, f := range map[byte][]byte{5: use, 0: weight} {
		block := binary.LittleEndian.AppendUint32(nil, uint32(6+len(f)))
		data = append(append(append(data, block...), 2, ix), f...)
	}
	cells := make(map[string]Cell)
	readCells(def, data, cells)
	readFormulas(def, data, 35, 11, cells)
	if got := cells["BeginArrow"]; got.V != "254" || got.F != `USE("G")` {
		t.Errorf("expected the cell BeginArrow 254 with USE, got: %+v", got)
	}
	if got := cells["LineWeight"]; got.F != "" {
		t.Errorf("expected the cell LineWeight without a formula, got: %+v", got)
	}
}

func TestReadNameIDX(t *testing.T) {
	data := binary.LittleEndian.AppendUint32(nil, 3)
	for _, e := range [][3]uint32{{12, 13, 0}, {14, 14, 2}} {
		for _, v := range e {
			data = binary.LittleEndian.AppendUint32(data, v)
		}
		data = append(data, 0)
	}
	got := readNameIDX(data, 100)
	want := []nameIDX{{12, 13, 0}, {14, 14, 2}}
	if !slices.Equal(got, want) {
		t.Errorf("expected %v, got: %v", want, got)
	}
	if got := readNameIDX(data, 1); len(got) != 1 {
		t.Errorf("expected 1 entry within the limit, got: %v", got)
	}
	if got := readNameIDX(data[:3], 100); got != nil {
		t.Errorf("expected no entry, got: %v", got)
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

// fieldData returns the data of a chunk of a field of Visio 11: the unit,
// the value or the ID of the name of a string, the ID of the name of the
// picture, and the blocks of the formulas.
func fieldData(unit byte, v float64, str, format int32, blocks ...[]byte) []byte {
	data := make([]byte, 54)
	data[7] = unit
	if unit == unitString {
		binary.LittleEndian.PutUint32(data[8:], uint32(str))
	} else {
		binary.LittleEndian.PutUint64(data[8:], math.Float64bits(v))
	}
	binary.LittleEndian.PutUint32(data[18:], uint32(format))
	for _, b := range blocks {
		data = binary.LittleEndian.AppendUint32(data, uint32(6+len(b)))
		data = append(data, 2, 2)
		data = append(data, b...)
	}
	return data
}

func TestReadField(t *testing.T) {
	// the picture "<,%>0.00u" in UTF-16LE
	pct := make([]byte, 0, 20)
	for _, c := range "<,%>0.00u\x00" {
		pct = append(pct, byte(c), 0)
	}
	names := map[int]string{0: "dddddd", 1: "@+", 2: "p. nom", 3: "esc(7)", 4: "{<200>}", 5: "{{dd.MM.yyyy}}", 6: "c"}
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"long date", fieldData(unitDate, 39260, 0, 0), "Wednesday, June 27, 2007"},
		{"capitals", fieldData(unitString, 0, 2, 1), "P. NOM"},
		{"centimeters", fieldData(unitCentimeters, 1/2.54, 0, 3), "1.00 cm"},
		{"office date", fieldData(unitDate, 43623, 0, 4), "6/7/2019"},
		{"date picture", fieldData(unitDate, 43623, 0, 5), "07.06.2019"},
		{"fieldpicture", fieldData(unitDate, 43623, 0, -1, tokens(0x62, 21, 0, tokCall, uint32(fieldPictureFn), tokEnd)), "Friday, June 7, 2019"},
		{"picture string", fieldData(0x20, 1, 0, -3, append(append([]byte{tokString, 10}, pct...), tokEnd)), "100.00%"},
		{"no picture", fieldData(0x20, 2.5, 0, -1), "2.5"},
		{"general date", fieldData(unitDate, 43623.5, 0, 6), "6/7/2019 12:00:00 PM"},
		{"angle", fieldData(unitDMS, math.Pi/180*(1+1.0/60), 0, -1), "1 deg 1 min 0 sec"},
		{"formula first", fieldData(unitDate, 43623, 0, 0, tokens(0x62, 20, 0, tokCall, uint32(fieldPictureFn), tokEnd)), "6/7/2019"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, ok := readField(tt.data, 11)
			if !ok {
				t.Fatal("expected a field")
			}
			if got, _ := f.text(names); got != tt.want {
				t.Errorf("expected %q, got: %q", tt.want, got)
			}
		})
	}
}

func TestFormatNumber(t *testing.T) {
	tests := []struct {
		v    float64
		unit int
		pic  string
		want string
	}{
		{1234.5, 0x20, "#,##0.00", "1,234.50"},
		{0.5, 0x20, "0.####", "0.5"},
		{-1, 0x20, "0", "-1"},
		{math.Pi / 6, unitAngle, "0.# u", "30 deg"},
		{1, unitInches, "<,mm>0 U", "25 MM"},
		{0.25, 0x20, "0%", "25%"},
		{3, 0x20, `0 "pages"`, "3 pages"},
	}
	for _, tt := range tests {
		if got := formatNumber(tt.v, tt.unit, tt.pic); got != tt.want {
			t.Errorf("formatNumber(%v, %d, %q): expected %q, got: %q", tt.v, tt.unit, tt.pic, tt.want, got)
		}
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

// TestReadSharedPages makes sure that Read counts each use of a stream of
// chunks against the limits: the pointers of 64 pages name the stream of
// one page, which Read reads once for each pointer (D125).
func TestReadSharedPages(t *testing.T) {
	v := drawing(11)
	first := v.Pages[0]
	first.BackPage = -1
	v.Pages = slices.Repeat([]fixture.VSDPage{first}, 64)
	doc := v.Document()
	// the pointers of the pages: the type 0x15, then 4 bytes of 0, the
	// offset, the length and the format 0xd1 of a foreground page
	var ptrs []int
	for i := 0; i+18 <= len(doc); i++ {
		if binary.LittleEndian.Uint32(doc[i:]) == 0x15 && binary.LittleEndian.Uint32(doc[i+4:]) == 0 && binary.LittleEndian.Uint16(doc[i+16:]) == 0xd1 {
			ptrs = append(ptrs, i)
		}
	}
	if len(ptrs) != 64 {
		t.Fatalf("expected 64 pointers of pages, got: %d", len(ptrs))
	}
	for _, p := range ptrs[1:] {
		copy(doc[p:p+18], doc[ptrs[0]:ptrs[0]+18])
	}
	got, err := Read(t.Context(), doc, ivy.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 64 {
		t.Fatalf("expected 64 pages, got: %d", len(got.Pages))
	}
	// the chunks of one page fit in the limit, and those of 64 uses do not
	lim := ivy.Limits{MaxObjects: 200}
	if _, err := Read(t.Context(), drawing(11).Document(), lim); err != nil {
		t.Fatalf("expected no error for one page, got: %v", err)
	}
	if _, err := Read(t.Context(), doc, lim); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected %v, got: %v", ivy.ErrLimit, err)
	}
}

// TestDecodeFormulaLong makes sure that a long chain of operators decodes
// in a time that grows with its tokens, and that a formula whose text is
// longer than maxFormulaBytes fails (D125).
func TestDecodeFormulaLong(t *testing.T) {
	// Width+Width+... in postfix order, with a sum after each term
	b := tokens(0x75, uint32(0x60000002))
	for range 20000 {
		b = append(b, tokens(0x75, uint32(0x60000002), tokAdd)...)
	}
	if _, ok := decodeFormula(append(b, tokEnd), 11); ok {
		t.Errorf("expected a formula of more than %d bytes to fail", maxFormulaBytes)
	}
	b = tokens(0x75, uint32(0x60000002))
	for range 1000 {
		b = append(b, tokens(1.0, tokMul)...)
	}
	got, ok := decodeFormula(append(b, tokEnd), 11)
	want := "(" + strings.Repeat("(", 998) + "Width*1" + strings.Repeat(")*1", 998) + ")*1"
	if !ok || got != want {
		t.Errorf("expected %d bytes, got: %d bytes, %v", len(want), len(got), ok)
	}
}

// TestNumberPictureLong makes sure that a picture of many digits shows
// maxPictureDigits digits at most (D125).
func TestNumberPictureLong(t *testing.T) {
	got := numberPicture(1234.5, strings.Repeat("#,", 100000)+"0."+strings.Repeat("0", 100000))
	want := "1,234." + "5" + strings.Repeat("0", maxPictureDigits-1)
	if got != want {
		t.Errorf("expected %q, got: %q", want, got)
	}
	if got := numberPicture(1234567, "#,##0"); got != "1,234,567" {
		t.Errorf("expected 1,234,567, got: %q", got)
	}
	if got := numberPicture(123, "#,##0"); got != "123" {
		t.Errorf("expected 123, got: %q", got)
	}
}
