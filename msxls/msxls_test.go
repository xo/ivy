package msxls

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image/color"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/msole"
)

// The passwords of the test files.
const (
	loPassword  = "secret"
	msoPassword = "Password1234_"
	xorPassword = "123456789012345"
)

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	buf, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return buf
}

// sheets returns the HTML documents that d makes for the layout, without
// the spans that move the text of the cells (unshift).
func sheets(t *testing.T, d *Document) []string {
	t.Helper()
	src, err := d.source(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(src.Documents))
	for _, name := range src.Documents {
		buf, err := fs.ReadFile(src.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, unshift(string(buf)))
	}
	return out
}

// unshift returns the HTML document doc without the spans that move the
// text of a cell to the baseline of Excel, so that a test compares the
// cells and their text.
func unshift(doc string) string {
	const start = `<span class="t" style="top:`
	var b strings.Builder
	for {
		i := strings.Index(doc, start)
		if i < 0 {
			b.WriteString(doc)
			return b.String()
		}
		j := strings.Index(doc[i:], `">`)
		if j < 0 {
			b.WriteString(doc)
			return b.String()
		}
		b.WriteString(doc[:i])
		rest := doc[i+j+2:]
		// the end tag of the span, after the spans that it holds
		depth, k := 0, 0
		for {
			o, c := strings.Index(rest[k:], "<span"), strings.Index(rest[k:], "</span>")
			if c < 0 {
				return b.String() + rest
			}
			if o >= 0 && o < c {
				depth++
				k += o + len("<span")
				continue
			}
			if depth == 0 {
				k += c
				break
			}
			depth--
			k += c + len("</span>")
		}
		doc = rest[:k] + rest[k+len("</span>"):]
	}
}

func TestOpen(t *testing.T) {
	d, err := Format.Open(t.Context(), bytes.NewReader(readFile(t, "sheet.xls")), ivy.Config{})
	if err != nil {
		t.Fatal(err)
	}
	doc := d.(*Document)
	info, err := doc.Describe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "Ivy test sheet" || len(info.Authors) != 1 || info.Authors[0] != "Ivy Tester" {
		t.Errorf("expected the title and the author, got: %+v", info)
	}
	if names := doc.Sheets(); len(names) != 2 || names[0] != "Numbers" || names[1] != "Second" {
		t.Errorf("expected the sheets Numbers and Second, got: %q", names)
	}
	docs := sheets(t, doc)
	if len(docs) != 2 {
		t.Fatalf("expected 2 documents, got: %d", len(docs))
	}
	for _, want := range []string{
		`<td class="s21 c">Name</td>`,
		">3.14159</td>",
		">4.14159</td>",
		">1,234,567.89</td>",
		">25.00%</td>",
		">2023-03-15</td>",
		">one!</td>",
		">TRUE</td>",
		`colspan="2">Merged across</td>`,
		`@top-center{content:"Numbers"`,
		`content:"Page " counter(page)`,
		"size:612pt 792pt",
	} {
		if !strings.Contains(docs[0], want) {
			t.Errorf("expected %q in the first sheet:\n%s", want, docs[0])
		}
	}
	if !strings.Contains(docs[1], "Second sheet é") || !strings.Contains(docs[1], ">-42</td>") {
		t.Errorf("expected the cells of the second sheet:\n%s", docs[1])
	}
	n, err := doc.PageCount(t.Context())
	if err != nil || n != 2 {
		t.Fatalf("expected 2 pages, got: %d, %v", n, err)
	}
	p, err := doc.Page(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := p.Size(); w != 612 || h != 792 {
		t.Errorf("expected a page of 612x792, got: %gx%g", w, h)
	}
	if _, err := ivy.RenderImage(t.Context(), p, 36, color.White); err != nil {
		t.Fatal(err)
	}
}

func TestPassword(t *testing.T) {
	tests := []struct {
		name, password, text string
	}{
		{"rc4_password.xls", loPassword, "Merged across"},
		{"rc4cryptoapi_password.xls", msoPassword, "lorem ipsum"},
		{"xor_password.xls", xorPassword, ">415</td>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := readFile(t, tt.name)
			if _, err := Open(t.Context(), bytes.NewReader(buf)); !errors.Is(err, ivy.ErrPassword) {
				t.Errorf("expected ivy.ErrPassword without a password, got: %v", err)
			}
			if _, err := Open(t.Context(), bytes.NewReader(buf), WithConfig(ivy.Config{Password: "wrong"})); !errors.Is(err, ivy.ErrPassword) {
				t.Errorf("expected ivy.ErrPassword for a wrong password, got: %v", err)
			}
			cfg := ivy.Config{PasswordFunc: func(_ context.Context, attempt int) (string, error) {
				if attempt < 2 {
					return "wrong", nil
				}
				return tt.password, nil
			}}
			d, err := Open(t.Context(), bytes.NewReader(buf), WithConfig(cfg))
			if err != nil {
				t.Fatal(err)
			}
			if docs := sheets(t, d); !strings.Contains(docs[0], tt.text) {
				t.Errorf("expected %q in the sheet:\n%s", tt.text, docs[0])
			}
		})
	}
}

// biff builds a workbook stream of BIFF8 from its records.
type biff struct {
	buf []byte
}

func (b *biff) record(typ uint16, data ...[]byte) int {
	at := len(b.buf)
	body := bytes.Join(data, nil)
	b.buf = binary.LittleEndian.AppendUint16(b.buf, typ)
	b.buf = binary.LittleEndian.AppendUint16(b.buf, uint16(len(body)))
	b.buf = append(b.buf, body...)
	return at
}

func u16(v ...int) []byte {
	var out []byte
	for _, x := range v {
		out = binary.LittleEndian.AppendUint16(out, uint16(x))
	}
	return out
}

func u32(v ...int) []byte {
	var out []byte
	for _, x := range v {
		out = binary.LittleEndian.AppendUint32(out, uint32(x))
	}
	return out
}

func float(v float64) []byte {
	return binary.LittleEndian.AppendUint64(nil, math.Float64bits(v))
}

// workbook returns a workbook of one wide sheet, with a shared string that
// goes on in a CONTINUE record in UTF-16.
func syntheticWorkbook(t *testing.T, cols int) []byte {
	t.Helper()
	var b biff
	b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0, 0))
	b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recFont, u16(240, 0x02, 0x7FFF, 700, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recFormat, u16(164), u16(6), []byte{0}, []byte("0.0\"x\""))
	b.record(recXF, u16(0, 0), make([]byte, 16))
	b.record(recXF, u16(1, 164), []byte{0, 0, 2}, make([]byte, 13))
	pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{5, 0}, []byte("Wide!"))
	// the second string starts in the SST and goes on in a CONTINUE
	// record, in UTF-16
	b.record(recSST, u32(2, 2), u16(3), []byte{0}, []byte("abc"), u16(4), []byte{0}, []byte("de"))
	b.record(recContinue, []byte{1}, u16('f', 0x0416))
	b.record(recEOF)
	sheet := len(b.buf)
	binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(sheet))
	b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
	b.record(recColInfo, u16(0, cols-1, 20*256, 0, 0, 0))
	b.record(recLabelSST, u16(0, 0, 0), u32(0))
	b.record(recLabelSST, u16(0, cols-1, 0), u32(1))
	b.record(recNumber, u16(1, 0, 1), float(2.5))
	b.record(recRK, u16(1, 1, 0), u32(123<<2|2))
	b.record(recMulRK, u16(2, 0), u16(0), u32(1<<2|3), u16(0), u32(5<<2|2), u16(1))
	b.record(recBoolErr, u16(3, 0, 0), []byte{0x07, 1})
	b.record(recFormula, u16(4, 0, 0), []byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}, u16(0), u32(0))
	b.record(recString, u16(5), []byte{0}, []byte("hello"))
	b.record(recMergeCells, u16(1), u16(5, 6, 0, 2))
	b.record(recRow, u16(6, 0, 1, 300, 0, 0, 0x0040, 15))
	b.record(recLabelSST, u16(5, 0, 0), u32(0))
	// a chart inside the sheet, whose records are not cells
	b.record(recBOF, u16(biff8, 0x20, 0, 0), u32(0, 0))
	b.record(recNumber, u16(9, 9, 0), float(99))
	b.record(recEOF)
	b.record(recEOF)
	return fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})
}

func TestSynthetic(t *testing.T) {
	d, err := Open(t.Context(), bytes.NewReader(syntheticWorkbook(t, 12)))
	if err != nil {
		t.Fatal(err)
	}
	docs := sheets(t, d)
	if len(docs) != 1 {
		t.Fatalf("expected 1 sheet, got: %d", len(docs))
	}
	got := docs[0]
	for _, want := range []string{
		">abc</td>",
		">defЖ</td>",
		// the line of 12 points is higher than the default row of 12.36
		// points, and keeps its height
		`<td class="s1 c" style="line-height:12.36pt">2.5x</td>`,
		">123</td>",
		">0.01</td>",
		">5</td>",
		">#DIV/0!</td>",
		">hello</td>",
		`colspan="3" rowspan="2"`,
		"font-weight:bold;font-style:italic",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in the sheet:\n%s", want, got)
		}
	}
	if n := strings.Count(got, `<table class="sh"`); n != 3 {
		t.Errorf("expected 3 bands of columns, got: %d", n)
	}
	if strings.Contains(got, ">99<") {
		t.Error("expected no cell of the chart")
	}
	if n, err := d.PageCount(t.Context()); err != nil || n != 3 {
		t.Errorf("expected 3 pages, got: %d, %v", n, err)
	}
}

// setupWorkbook returns a workbook of one sheet with a number, and the
// record SETUP of the sheet when setup is not nil.
func setupWorkbook(setup []byte) []byte {
	var b biff
	b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0, 0))
	b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recXF, u16(0, 0), make([]byte, 16))
	pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{5, 0}, []byte("Paper"))
	b.record(recEOF)
	binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(len(b.buf)))
	b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
	b.record(recNumber, u16(0, 0, 0), float(1))
	if setup != nil {
		b.record(recSetup, setup)
	}
	b.record(recEOF)
	return fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})
}

func TestPaper(t *testing.T) {
	landscape := ivy.A4.Landscape()
	// the record SETUP: iPaperSize, iScale, iPageStart, iFitWidth,
	// iFitHeight, the flags, iRes, iVRes, numHdr, numFtr and iCopies
	setup := func(paper, flags int) []byte {
		b := u16(paper, 100, 1, 1, 1, flags, 600, 600)
		b = append(b, float(0.3)...)
		b = append(b, float(0.3)...)
		return append(b, u16(1)...)
	}
	for _, test := range []struct {
		name  string
		buf   []byte
		paper ivy.Paper
		exp   ivy.Paper
	}{
		{"default", setupWorkbook(nil), ivy.Paper{}, ivy.Letter},
		{"no setup", setupWorkbook(nil), landscape, landscape},
		{"fNoPls", setupWorkbook(setup(5, 0x0004)), landscape, landscape},
		{"fNoOrient", setupWorkbook(setup(0, 0x0040)), landscape, landscape},
		{"landscape only", setupWorkbook(setup(0, 0)), ivy.A4, landscape},
		{"own paper", setupWorkbook(setup(5, 0x0002)), landscape, ivy.Legal},
		{"own paper in landscape", setupWorkbook(setup(5, 0)), ivy.A4, ivy.Legal.Landscape()},
		{"own paper without orientation", setupWorkbook(setup(5, 0x0040)), landscape, ivy.Legal},
	} {
		t.Run(test.name, func(t *testing.T) {
			d, err := Open(t.Context(), bytes.NewReader(test.buf), WithConfig(ivy.Config{Paper: test.paper}))
			if err != nil {
				t.Fatal(err)
			}
			fixture.CheckPaper(t, d, test.exp)
		})
	}
}

func TestRowHeights(t *testing.T) {
	var b biff
	b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0, 0))
	b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recXF, u16(0, 0), make([]byte, 16))
	pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{5, 0}, []byte("Heights"))
	b.record(recEOF)
	binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(len(b.buf)))
	b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
	// the record DefColWidth gives columns of 10 digits: 80 pixels
	b.record(recDefColWidth, u16(10))
	// a row of 30 points without fUnsynced, which Excel fits to its cells
	// again, and a row of 20 points that a person set
	b.record(recRow, u16(0, 0, 1, 600, 0, 0, 0, 15))
	b.record(recRow, u16(1, 0, 1, 400, 0, 0, 0x0040, 15))
	b.record(recNumber, u16(0, 0, 0), float(1))
	b.record(recNumber, u16(1, 0, 0), float(2))
	b.record(recNumber, u16(2, 0, 0), float(3))
	b.record(recEOF)
	d, err := Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})))
	if err != nil {
		t.Fatal(err)
	}
	doc := sheets(t, d)[0]
	// Excel prints a row of Arial of 10 points, 17 pixels, as 103 dots, so
	// the row of 20 points, 26.67 pixels, which it keeps as 26.75 pixels,
	// as 162 dots. It prints the columns in digits of 46 dots: 80 / 7 *
	// 5.52 points
	for _, want := range []string{
		`<col style="width:63.09pt">`,
		`<tbody><tr><td class="n c">1</td>`,
		`<tr style="height:19.44pt"><td class="n c">2</td>`,
		`tr{break-inside:avoid;height:12.36pt}`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in the sheet:\n%s", want, doc)
		}
	}
}

func TestOpenErrors(t *testing.T) {
	stream := func(data []byte) []byte {
		return fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: data})
	}
	var xor biff
	xor.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0, 0))
	xor.record(recFilePass, u16(0, 0x1234, 0x5678))
	xor.record(recEOF)
	tests := []struct {
		name string
		buf  []byte
		want error
	}{
		{"not a compound file", []byte("plain text, not a workbook"), ivy.ErrFormat},
		{"no workbook", fixture.CFB(fixture.CFBEntry{Name: "Other", Data: []byte("x")}), ivy.ErrFormat},
		{"no bof", stream([]byte{1, 2, 3, 4, 5, 6, 7, 8}), ivy.ErrFormat},
		{"biff4", stream([]byte{0x09, 0x04, 6, 0, 0, 0, 0x10, 0}), ivy.ErrUnsupported},
		{"xor obfuscation", stream(xor.buf), ivy.ErrPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Open(t.Context(), bytes.NewReader(tt.buf)); !errors.Is(err, tt.want) {
				t.Errorf("expected %v, got: %v", tt.want, err)
			}
		})
	}
	if _, err := Open(t.Context(), bytes.NewReader(syntheticWorkbook(t, 3)), WithConfig(ivy.Config{Limits: ivy.Limits{MaxObjects: 4}})); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected ivy.ErrLimit, got: %v", err)
	}
}

func TestRK(t *testing.T) {
	tests := []struct {
		v    uint32
		want float64
	}{
		{123<<2 | 2, 123},
		{uint32(0xFFFFFFFC) | 2, -1},
		{12345<<2 | 3, 123.45},
		{uint32(math.Float64bits(2.5)>>32) &^ 3, 2.5},
	}
	for _, tt := range tests {
		if got := rk(tt.v); got != tt.want {
			t.Errorf("expected %v for %#x, got: %v", tt.want, tt.v, got)
		}
	}
}

func FuzzOpen(f *testing.F) {
	for _, name := range []string{"sheet.xls", "rc4_password.xls", "plain.xls", "xor_password.xls"} {
		f.Add(readFile(f, name))
	}
	f.Add(drawingWorkbook(fixture.PNG(4, 2, color.NRGBA{0, 0, 255, 255})))
	f.Add(printWorkbook([][]byte{builtinName(namePrintArea, 1, area3d(0, 3, 0, 3))}))
	f.Add(condWorkbook())
	chart, _ := chartSheetWorkbook()
	f.Add(chart)
	cfg := ivy.Config{
		Password: loPassword,
		// the password of the XOR obfuscation, after the password of RC4
		PasswordFunc: func(_ context.Context, attempt int) (string, error) {
			if attempt > 1 {
				return "", ivy.ErrPassword
			}
			return xorPassword, nil
		},
		Limits: ivy.Limits{MaxMemory: 4 << 20, MaxPixels: 1 << 20, MaxObjects: 10000, MaxDepth: 16},
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Open(t.Context(), bytes.NewReader(data), WithConfig(cfg))
		if err != nil {
			if strings.Contains(err.Error(), "panic") {
				t.Fatal(err)
			}
			return
		}
		_, _ = d.Describe(t.Context())
		for p, err := range d.Previews(t.Context()) {
			if err == nil {
				_, _ = p.Decode(t.Context())
			}
		}
		if _, err := d.source(t.Context()); err != nil && strings.Contains(err.Error(), "panic") {
			t.Fatal(err)
		}
	})
}

func TestRowThickAndStandard(t *testing.T) {
	// a record DEFAULTROWHEIGHT without fUnsynced of 14.1 points, not a
	// whole number of pixels, gives the rows without a record the 17
	// pixels of Arial of 10 points, as Excel prints the rows 2, 3, 5 and 21
	// of poi/xls/test-excel-5.xls. The first row has fExDes.
	var b biff
	b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0x100c9, 0x406))
	b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recXF, u16(0, 0), make([]byte, 16))
	pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{5, 0}, []byte("Heights"))
	b.record(recEOF)
	binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(len(b.buf)))
	b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
	b.record(recDefaultRowHeight, u16(0, 282))
	b.record(recRow, u16(0, 0, 1, 255, 0, 0, 0, 15|0x2000))
	b.record(recRow, u16(2, 0, 1, 255, 0, 0, 0, 15))
	b.record(recNumber, u16(0, 0, 0), float(1))
	b.record(recNumber, u16(2, 0, 0), float(2))
	b.record(recEOF)
	d, err := Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})))
	if err != nil {
		t.Fatal(err)
	}
	book, err := d.wb.book(t.Context(), "", d.cfg)
	if err != nil {
		t.Fatal(err)
	}
	sh := book.Sheets[0]
	if len(sh.Rows) != 2 || !sh.Rows[0].ThickBottom || sh.Rows[1].ThickBottom {
		t.Errorf("expected fExDes on the first row only, got %+v", sh.Rows)
	}
	if got := sh.DefaultRowHeight; math.Abs(got-12.36) > 0.001 {
		t.Errorf("expected the default height of Arial of 10 points, 12.36, got %v", got)
	}
}

// TestRightToLeft checks that the record WINDOW2 with fRightToLeft gives a
// sheet from right to left, as in
// libreoffice/xls/forum-mso-en4-368528.xls, and that a sheet without it
// stays from left to right.
func TestRightToLeft(t *testing.T) {
	for _, grbit := range []int{0x06B6, 0x06F6} {
		var b biff
		b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0x100c9, 0x406))
		b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
		b.record(recXF, u16(0, 0), make([]byte, 16))
		pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{3, 0}, []byte("RTL"))
		b.record(recEOF)
		binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(len(b.buf)))
		b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
		b.record(recNumber, u16(0, 0, 0), float(1))
		b.record(recWindow2, u16(grbit, 0, 0, 64, 0, 0, 0, 0, 0))
		b.record(recEOF)
		d, err := Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})))
		if err != nil {
			t.Fatal(err)
		}
		book, err := d.wb.book(t.Context(), "", d.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := book.Sheets[0].RightToLeft, grbit&0x0040 != 0; got != want {
			t.Errorf("grbit %#x: expected right to left %t, got %t", grbit, want, got)
		}
	}
}

func TestRowHeightsKept(t *testing.T) {
	// a sheet of a file of Excel whose record DEFAULTROWHEIGHT, without
	// fUnsynced, gives a whole number of pixels, at most the 17 pixels of
	// Arial of 10 points, keeps its rows higher than their cells, as Excel
	// keeps the rows of libreoffice/xls/pivottable-ext-source-fields.xls
	// and of libreoffice/xls/forum-mso-en4-258437.xls. Excel fits the rows
	// of the other sheets, and of a file of another program, such as
	// libreoffice/xls/formula-with-macros.xls, whose BOF has no flags of
	// the history of the file.
	for _, test := range []struct {
		name    string
		history int
		flags   int
		height  int
		want    string
	}{
		{"kept", 0x100c9, 0, 255, `<tr style="height:29.04pt"><td class="n c">1</td>`},
		{"lower", 0x100c9, 0, 240, `<tr style="height:29.04pt"><td class="n c">1</td>`},
		{"fitted", 0x100c9, 1, 255, `<tbody><tr><td class="n c">1</td>`},
		{"higher", 0x100c9, 0, 300, `<tr style="height:12.36pt"><td class="n c">1</td>`},
		// 13.2 points are not a whole number of pixels, and the sheet
		// takes the default height of Arial of 10 points
		{"pixels", 0x100c9, 0, 264, `<tbody><tr><td class="n c">1</td>`},
		{"other", 0, 0, 255, `<tbody><tr><td class="n c">1</td>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var b biff
			b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(test.history, 0x406))
			b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
			b.record(recXF, u16(0, 0), make([]byte, 16))
			pos := b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{5, 0}, []byte("Heights"))
			b.record(recEOF)
			binary.LittleEndian.PutUint32(b.buf[pos+4:], uint32(len(b.buf)))
			b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
			b.record(recDefaultRowHeight, u16(test.flags, test.height))
			// a row of 40 pixels without fUnsynced
			b.record(recRow, u16(0, 0, 1, 600, 0, 0, 0, 15))
			b.record(recNumber, u16(0, 0, 0), float(1))
			b.record(recEOF)
			d, err := Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})))
			if err != nil {
				t.Fatal(err)
			}
			if doc := sheets(t, d)[0]; !strings.Contains(doc, test.want) {
				t.Errorf("expected %q in the sheet:\n%s", test.want, doc)
			}
		})
	}
}

func TestFilePassUses(t *testing.T) {
	// each record FILEPASS decrypts the rest of the stream again, and
	// counts it against MaxMemory (D125)
	f, err := msole.Open(bytes.NewReader(readFile(t, "xor_password.xls")), ivy.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := msole.ReadStream(f, "Workbook", ivy.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var out []byte
	for off := 0; off+4 <= len(wb); {
		n := int(binary.LittleEndian.Uint16(wb[off+2:]))
		rec := wb[off : off+4+n]
		out = append(out, rec...)
		if binary.LittleEndian.Uint16(rec) == recFilePass {
			for range 4096 {
				out = append(out, rec...)
			}
			out = append(out, wb[off+4+n:]...)
			break
		}
		off += 4 + n
	}
	buf := fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: out})
	cfg := ivy.Config{Password: xorPassword, Limits: ivy.Limits{MaxMemory: 64 * int64(len(out))}}
	_, err = Open(t.Context(), bytes.NewReader(buf), WithConfig(cfg))
	if !errors.Is(err, ivy.ErrLimit) || !strings.Contains(err.Error(), "filepass") {
		t.Errorf("expected ivy.ErrLimit for the records filepass, got: %v", err)
	}
}

func TestSharedSubstream(t *testing.T) {
	// many records BOUNDSHEET name one substream of 2000 rows: each sheet
	// counts its rows against MaxObjects (D125)
	var b biff
	b.record(recBOF, u16(biff8, bofGlobals, 0, 0), u32(0, 0))
	b.record(recFont, u16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5, 0}, []byte("Arial"))
	b.record(recXF, u16(0, 0), make([]byte, 16))
	pos := make([]int, 0, 1000)
	for range 1000 {
		pos = append(pos, b.record(recBoundSheet, u32(0), []byte{0, 0}, []byte{1, 0}, []byte("S")))
	}
	b.record(recEOF)
	for _, p := range pos {
		binary.LittleEndian.PutUint32(b.buf[p+4:], uint32(len(b.buf)))
	}
	b.record(recBOF, u16(biff8, bofWorksheet, 0, 0), u32(0, 0))
	for r := range 2000 {
		b.record(recRow, u16(r, 0, 1, 300, 0, 0, 0x0040, 15))
	}
	b.record(recNumber, u16(0, 0, 0), float(1))
	b.record(recEOF)
	cfg := ivy.Config{Limits: ivy.Limits{MaxObjects: 5000}}
	d, err := Open(t.Context(), bytes.NewReader(fixture.CFB(fixture.CFBEntry{Name: "Workbook", Data: b.buf})), WithConfig(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(sheets(t, d)); n == 0 || n > 3 {
		t.Errorf("expected 1 to 3 sheets within the limit, got: %d", n)
	}
}
