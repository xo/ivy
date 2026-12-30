package msdoc

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/odraw"
)

// The tests of this file come from the faults that the visual review found
// in the files of Word 97 and of Word 6, against the PDFs of Microsoft
// Word.

// u16s returns the values in 2 bytes each, little endian.
func u16s(vs ...uint16) []byte {
	var out []byte
	for _, v := range vs {
		out = binary.LittleEndian.AppendUint16(out, v)
	}
	return out
}

// testParser returns a parser of streams of a document of Word 97 with the
// table stream table, the stream Data data, and room for every pair of the
// FIB.
func testParser(table, data []byte) *parser {
	s := &streams{table: table, data: data, fib: fib{fcLcb: make([][2]uint32, 100)}}
	cfg := ivy.Config{Limits: ivy.Limits{}.WithDefaults()}
	return &parser{s: s, cfg: cfg, lim: cfg.Limits, pictures: map[uint32]*picture{}, styles: parseStyles(nil, 0)}
}

// TestTableRows checks that the rows of a table have the edges, the
// borders, the shading and the merged cells of their TAP
// (libreoffice/doc/landscape-letter-form.doc).
func TestTableRows(t *testing.T) {
	single := []byte{4, 1, 1, 0} // half a point, single, black
	tc := func(grf uint16) []byte {
		b := u16s(grf, 0)
		for range 4 {
			b = append(b, single...)
		}
		return b
	}
	defTable := func(cells ...uint16) sprm {
		// two cells of 2 and 3 inches from -108 twips
		b := append(u16s(0), 2)
		b = append(b, u16s(0xFF94, 2772, 7092)...)
		for _, grf := range cells {
			b = append(b, tc(grf)...)
		}
		binary.LittleEndian.PutUint16(b, uint16(len(b)-1))
		return sprm{op: sprmTDefTable, operand: b}
	}
	first, second := &tap{}, &tap{}
	// the first cell starts the cells that merge, and the cell below it
	// continues them
	applyTap(first, defTable(vertMergeRestart<<5, 0))
	applyTap(second, defTable(vertMergeContinue<<5, 0))
	// a solid black shading of the second cell of the first row
	applyTap(first, sprm{op: sprmTDefTableShd80, operand: append([]byte{4}, u16s(0, 1<<10|1)...)})
	applyTap(first, sprm{op: sprmTDxaGapHalf, operand: u16s(108)})
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"A1", "B1"}, tap: first}, {cells: []string{"A2", "B2"}, tap: second}}, page{}, 0)
	html := b.String()
	for _, want := range []string{
		`margin-left: -5.4pt`, `<col style="width: 144pt"/>`, `<col style="width: 216pt"/>`,
		`rowspan="2"`, `border-top: 0.5pt solid #000000`, `background-color: #000000; color: #ffffff`,
		`padding: 0pt 5.15pt 0pt 5.15pt`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the table:\n%s", want, html)
		}
	}
	if strings.Contains(html, "A2") {
		t.Errorf("expected the merged cell A2 left out:\n%s", html)
	}
}

// TestDark checks the colors on which Word draws the text of the automatic
// color white.
func TestDark(t *testing.T) {
	for _, tt := range []struct {
		rgb  uint32
		dark bool
	}{
		{0x000000, true}, {0x404040, true}, {0x00007F, true}, {0x808080, false}, {0xFFFF00, false}, {0xFFFFFF, false},
	} {
		if got := dark(tt.rgb); got != tt.dark {
			t.Errorf("%06x: expected %t, got %t", tt.rgb, tt.dark, got)
		}
	}
}

// TestMergeOtherCells checks that a cell merges with the cell below it
// that starts at the same edge, when the rows have other numbers of cells
// (poi/doc/bug47958.doc).
func TestMergeOtherCells(t *testing.T) {
	defTable := func(edges []uint16, grfs ...uint16) sprm {
		b := append(u16s(0), byte(len(grfs)))
		b = append(b, u16s(edges...)...)
		for _, grf := range grfs {
			b = append(b, u16s(grf, 0)...)
			b = append(b, make([]byte, 16)...)
		}
		binary.LittleEndian.PutUint16(b, uint16(len(b)-1))
		return sprm{op: sprmTDefTable, operand: b}
	}
	first, second := &tap{}, &tap{}
	// the second cell of the first row is the third cell of the second row
	applyTap(first, defTable([]uint16{0, 2880, 5760}, 0, vertMergeRestart<<5))
	applyTap(second, defTable([]uint16{0, 1440, 2880, 5760}, 0, 0, vertMergeContinue<<5))
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"A1", "B1"}, tap: first}, {cells: []string{"A2", "B2", "C2"}, tap: second}}, page{}, 0)
	html := b.String()
	if !strings.Contains(html, `rowspan="2"`) || strings.Contains(html, "C2") {
		t.Errorf("expected B1 to merge with C2:\n%s", html)
	}
}

// TestRunningSections checks that each section writes its headers and
// footers under the names of storyNames, so that a continuous section can
// go on with the page of the section before it, and that a section without
// a story writes nothing for it (poi/doc/bug47958.doc,
// cap-stanford-edu-profiles-viewbiosketch-facultyid-4009-name-.doc).
func TestRunningSections(t *testing.T) {
	running := map[string]string{"h1": "<header>", "h2": "<footer>"}
	var sec docSection
	sec.running[storyOddHeader], sec.stories[storyOddHeader] = storyNames[storyOddHeader], "h1"
	sec.running[storyOddFooter], sec.stories[storyOddFooter] = storyNames[storyOddFooter], "h2"
	var b strings.Builder
	writeRunning(&b, sec, running)
	want := `<div style="position: running(hdr-odd); display: flow-root"><header></div>` + "\n" +
		`<div style="position: running(ftr-odd); display: flow-root"><footer></div>` + "\n"
	if got := b.String(); got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
	// a continuous section of the same page shares its name, also with
	// other stories
	secs := []docSection{{cp: 0, name: "s1"}, {cp: 5, name: "s2"}}
	secs[0].running, secs[1].running = sec.running, sec.running
	secs[1].stories[storyOddHeader] = "h3"
	nameSections(secs, sectionList{{cp: 0, bkc: bkcNewPage}, {cp: 5, bkc: bkcContinuous}})
	if secs[1].name != "s1" {
		t.Errorf("expected the continuous section on the page s1, got %s", secs[1].name)
	}
	// a continuous section of other page borders takes a page of its own,
	// so that the pages that it starts show its borders
	secs[1].name = "s2"
	secs[1].page.borders[0] = brc{width: 1, typ: 1, set: true}
	nameSections(secs, sectionList{{cp: 0, bkc: bkcNewPage}, {cp: 5, bkc: bkcContinuous}})
	if secs[1].name != "s2" {
		t.Errorf("expected the continuous section of other page borders on the page s2, got %s", secs[1].name)
	}
}

// TestShading checks the colors of the patterns of shading.
func TestShading(t *testing.T) {
	for _, test := range []struct {
		v   uint16
		exp shd
	}{
		{0, shd{}},
		// clear with a background of yellow
		{7 << 5, shd{color: 0xFFFF00, set: true}},
		// solid black
		{1<<10 | 1, shd{color: 0, set: true}},
		// 50% of an automatic black over an automatic white
		{8 << 10, shd{color: 0x808080, set: true}},
	} {
		if got := shd80(test.v); got != test.exp {
			t.Errorf("shd80(%#x): expected %+v, got %+v", test.v, test.exp, got)
		}
	}
}

// TestWord6Sprms checks that the modifiers of Word 6 give the properties
// of the characters, with the codes of Word 97 (poi/doc/word95.doc).
func TestWord6Sprms(t *testing.T) {
	// sprmCFBold, sprmCHps of 12 points, sprmCIco red, a modifier of
	// Word 6 that the package does not read, and sprmCIss superscript
	grpprl := []byte{85, 1, 99, 24, 0, 98, 6, 97, 9, 4, 104, 1}
	c := defaultChp()
	base := c
	for s := range word6Sprms(grpprl) {
		applyChp(&c, s, &base)
	}
	if !c.bold || c.hps != 24 || !c.hasColor || c.color != 0xFF0000 || c.iss != 1 {
		t.Errorf("expected bold red superscript text of 12 points, got %+v", c)
	}
	// a code of an unknown size stops the iteration
	n := 0
	for range word6Sprms([]byte{85, 1, 250, 1, 86, 1}) {
		n++
	}
	if n != 1 {
		t.Errorf("expected 1 modifier before the unknown code, got %d", n)
	}
}

// TestLists checks the numbers and the bullets of the lists
// (libreoffice/doc/line-numbers.doc).
func TestLists(t *testing.T) {
	level := func(nfc byte, text ...uint16) []byte {
		b := make([]byte, lvlfSize, lvlfSize+2+2*len(text))
		binary.LittleEndian.PutUint32(b, 1)
		b[4] = nfc
		b = append(b, u16s(uint16(len(text)))...)
		return append(b, u16s(text...)...)
	}
	lstf := func(lsid uint32, simple bool) []byte {
		b := make([]byte, lstfSize)
		binary.LittleEndian.PutUint32(b, lsid)
		if simple {
			b[26] = 1
		}
		return b
	}
	// a list of numbers "1." and "1.1." on two levels, and a simple list of
	// bullets of Symbol
	plf := append(u16s(2), lstf(7, false)...)
	plf = append(plf, lstf(9, true)...)
	lvls := append(level(0, 0, '.'), level(0, 0, '.', 1, '.')...)
	for range 7 {
		lvls = append(lvls, level(0, 0)...)
	}
	lvls = append(lvls, level(nfcBullet, 0xF0B7)...)
	lfo := func(lsid uint32) []byte {
		b := make([]byte, lfoSize)
		binary.LittleEndian.PutUint32(b, lsid)
		return b
	}
	plfLfo := append(binary.LittleEndian.AppendUint32(nil, 2), lfo(7)...)
	plfLfo = append(plfLfo, lfo(9)...)
	table := append(append([]byte{}, plf...), lvls...)
	lfoAt := len(table)
	table = append(table, plfLfo...)
	p := testParser(table, nil)
	p.s.fib.fcLcb[fcPlfLst] = [2]uint32{0, uint32(len(plf))}
	p.s.fib.fcLcb[fcPlfLfo] = [2]uint32{uint32(lfoAt), uint32(len(plfLfo))}
	p.lists = p.readLists()
	var got []string
	for _, para := range [][2]int{{1, 0}, {1, 1}, {1, 1}, {1, 0}, {1, 1}, {2, 0}} {
		text, _, ok := p.marker(para[0], para[1], defaultChp())
		if !ok {
			t.Fatalf("expected a marker for the list %d, level %d", para[0], para[1])
		}
		got = append(got, strings.TrimSuffix(text, "\t"))
	}
	if exp := "1. 1.1. 1.2. 2. 2.1. •"; strings.Join(got, " ") != exp {
		t.Errorf("expected the markers %q, got %q", exp, strings.Join(got, " "))
	}
	for _, test := range []struct {
		n   int
		nfc byte
		exp string
	}{{4, 1, "IV"}, {9, 2, "ix"}, {28, 3, "BB"}, {3, 4, "c"}, {7, 22, "07"}} {
		if got := formatNumber(test.n, test.nfc); got != test.exp {
			t.Errorf("formatNumber(%d, %d): expected %q, got %q", test.n, test.nfc, test.exp, got)
		}
	}
}

// TestHeaderStories checks that each section takes the stories of its
// headers and its footers from the PlcfHdd, and that a section without a
// story takes the story of the section before it.
func TestHeaderStories(t *testing.T) {
	// the 6 stories of the separators, then 6 stories for each of the two
	// sections: the second section has an odd footer of its own only
	cps := []uint32{0, 0, 0, 0, 0, 0, 0, 0, 5, 5, 10, 10, 10, 10, 10, 10, 15, 15, 15, 16}
	p := testParser(u32s(cps...), nil)
	p.s.fib.fcLcb[fcPlcfHdd] = [2]uint32{0, uint32(4 * len(cps))}
	p.s.fib.ccpText, p.s.fib.ccpFtn, p.s.fib.ccpHdd = 100, 20, 16
	got := p.headerStories(2)
	base := uint32(120)
	if got[0][storyOddHeader] != [2]uint32{base, base + 5} || got[0][storyOddFooter] != [2]uint32{base + 5, base + 10} {
		t.Errorf("expected the odd header and footer of the first section, got %v", got[0])
	}
	if got[1][storyOddHeader] != got[0][storyOddHeader] {
		t.Errorf("expected the second section to take the odd header of the first, got %v", got[1])
	}
	if got[1][storyOddFooter] != [2]uint32{base + 10, base + 15} {
		t.Errorf("expected the odd footer of the second section, got %v", got[1])
	}
}

// inlinePicture returns a PICFAndOfficeArtData of a picture of 2 by 1
// inches at 50% and 100%, whose PICF the records follow.
func inlinePicture(records ...[]byte) []byte {
	body := bytes.Join(records, nil)
	picf := make([]byte, picfSize, picfSize+len(body))
	binary.LittleEndian.PutUint32(picf, uint32(picfSize+len(body)))
	binary.LittleEndian.PutUint16(picf[4:], picfSize)
	binary.LittleEndian.PutUint16(picf[28:], 2880)
	binary.LittleEndian.PutUint16(picf[30:], 1440)
	binary.LittleEndian.PutUint16(picf[32:], 500)
	binary.LittleEndian.PutUint16(picf[34:], 1000)
	return append(picf, body...)
}

// TestInlinePicture checks that the character of a picture gives the
// picture of the stream Data, at its size (libreoffice/doc/line-numbers.doc),
// and that a picture with a crop draws as an object of internal/odraw.
func TestInlinePicture(t *testing.T) {
	png := fixture.PNG(4, 2, color.NRGBA{R: 255, A: 255})
	// an OfficeArtBlipPNG of one identifier and a tag
	blip := append(u16s(0x6E0<<4, odraw.RecBlipPNG), binary.LittleEndian.AppendUint32(nil, uint32(16+1+len(png)))...)
	blip = append(blip, make([]byte, 17)...)
	blip = append(blip, png...)
	// an OfficeArtFBSE with the blip in it
	fbse := make([]byte, 36, 36+len(blip))
	fbse = append(fbse, blip...)
	entry := rec(2, 0, odraw.RecFBSE, fbse)
	// the entry in a container, and the entry after the shape of the
	// picture, whose pib is the index of the store of the document and
	// which shows the lower half of the picture
	half := uint32(0x8000)
	shape := fsp(1025, odraw.SptPictureFrame, 0xA00, []uint32{odraw.PropPib, 5, odraw.PropCropTop, half})
	data := append([]byte{0, 0}, inlinePicture(rec(0xF, 0, odraw.RecSpContainer, entry))...)
	at := uint32(len(data))
	data = append(data, inlinePicture(shape, entry)...)
	p := testParser(nil, data)
	pic := p.picture(t.Context(), chp{special: true, picLocation: 2})
	if pic == nil {
		t.Fatal("expected a picture")
	}
	if pic.width != 72 || pic.height != 72 {
		t.Errorf("expected a picture of 72 by 72 points, got %g by %g", pic.width, pic.height)
	}
	if len(p.media) != 1 || !bytes.Equal(p.media[0].data, png) || !strings.HasSuffix(p.media[0].name, ".png") {
		t.Errorf("expected the PNG file in the media, got %d files", len(p.media))
	}
	pic = p.picture(t.Context(), chp{special: true, picLocation: at})
	if pic == nil || !strings.HasPrefix(pic.name, "ivy-object:") || pic.width != 72 || pic.pad != 2 {
		t.Fatalf("expected the object of the picture, got %+v", pic)
	}
	r := renderObject(t, p, pic.name, 1)
	if got := r.at(38, 38); got != [4]uint8{0xff, 0, 0, 0xff} {
		t.Errorf("expected the red picture, got %v", got)
	}
	var b strings.Builder
	p.writeRun(&b, run{pic: pic})
	if want := `style="width: 76.00pt; height: 76.00pt; margin: -2.00pt"`; !strings.Contains(b.String(), want) {
		t.Errorf("expected %q, got: %s", want, b.String())
	}
}

// TestExactRowHeight checks that a row of an exact height does not grow
// with the empty paragraph after the text of a cell, as in Word: the cell
// "Jan 2009 – Dec 2009" on page 2 of
// libreoffice/doc/landscape-letter-form.doc.
func TestExactRowHeight(t *testing.T) {
	exact, least := &tap{}, &tap{}
	applyTap(exact, sprm{op: sprmTDyaRowHeight, operand: u16s(0xFEAC)}) // -340
	applyTap(least, sprm{op: sprmTDyaRowHeight, operand: u16s(340)})
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"<p>Jan 2009</p><p><br></p>"}, tap: exact}, {cells: []string{"B"}, tap: least}}, page{}, 0)
	html := b.String()
	if !strings.Contains(html, `<div style="display: flow-root; height: 17pt"><p>Jan 2009</p><p><br></p></div>`) {
		t.Errorf("expected the cell of the exact row in a block of its height:\n%s", html)
	}
	if strings.Count(html, "<div") != 1 {
		t.Errorf("expected the row of a least height to grow:\n%s", html)
	}
	// Word adds the bottom padding of the cells to the exact height, and
	// holds the top padding in it, as in Word 2024 on the Windows VM.
	padded := &tap{rowHeight: -720, padding: [4]int{144, 0, 288, 0}, hasPadding: [4]bool{true, false, true, false}}
	b.Reset()
	writeTable(&b, []tableRow{{cells: []string{"<p>A</p>"}, tap: padded}}, page{}, 0)
	html = b.String()
	for _, want := range []string{`<tr style="height: 50.4pt">`, `<div style="display: flow-root; height: 28.8pt">`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q:\n%s", want, html)
		}
	}
}

// TestRowBorders checks that a row of a least height holds that height
// between its borders, and that a row of an exact height holds the border
// above it, as on page 2 of libreoffice/doc/landscape-letter-form.doc. The
// layout puts half of each border between two rows in each row.
func TestRowBorders(t *testing.T) {
	// row returns a row of one cell with borders of b eighths of a point,
	// of the height h in twips
	row := func(b byte, h uint16) *tap {
		cell := u16s(0, 0)
		for range 4 {
			cell = append(cell, b, 1, 1, 0)
		}
		def := append(append(append(u16s(0), 1), u16s(0, 2880)...), cell...)
		binary.LittleEndian.PutUint16(def, uint16(len(def)-1))
		t := &tap{}
		applyTap(t, sprm{op: sprmTDefTable, operand: def})
		applyTap(t, sprm{op: sprmTDyaRowHeight, operand: u16s(h)})
		return t
	}
	var b strings.Builder
	// an exact row of 17 points with borders of 0.5 points, a least row
	// of 17 points with a border of 2 points below it, and that row
	writeTable(&b, []tableRow{
		{cells: []string{"A"}, tap: row(4, 0xFEAC)},
		{cells: []string{"B"}, tap: row(4, 340)},
		{cells: []string{"C"}, tap: row(16, 340)},
	}, page{}, 0)
	html := b.String()
	for _, want := range []string{
		`<tr style="height: 17pt"><td style="border-top: 0.5pt solid #000000; border-left: 0.5pt solid #000000; border-bottom: 0.5pt solid #000000; border-right: 0.5pt solid #000000; padding: 0pt 0pt 0pt 0pt; overflow-wrap: break-word"><div style="display: flow-root; height: 16.5pt">A</div>`,
		`<tr style="height: 18.25pt; -ivy-row-split: height"><td style="border-top: 0.5pt solid #000000; border-left: 0.5pt solid #000000; border-bottom: 0.5pt solid #000000; border-right: 0.5pt solid #000000; padding: 0pt 0pt 0pt 0pt; overflow-wrap: break-word">B</td>`,
		`<tr style="height: 19pt; -ivy-row-split: height"><td`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the table:\n%s", want, html)
		}
	}
}

// TestEastAsianFont checks that a run gives its East Asian font after its
// font, and the language of its East Asian text, as the package docx does.
// The test has no Times New Roman, so its generic family comes before the
// East Asian font.
func TestEastAsianFont(t *testing.T) {
	p := testParser(nil, nil)
	p.fonts = []font{{name: "Times New Roman", generic: "serif"}, {name: "SimSun", generic: "serif"}}
	c := defaultChp()
	for _, s := range []sprm{
		{op: sprmCRgFtc0, operand: u16s(0)},
		{op: sprmCRgFtc1, operand: u16s(1)},
		{op: sprmCRgLid1, operand: u16s(0x0804)},
	} {
		applyChp(&c, s, &c)
	}
	var b strings.Builder
	p.writeRun(&b, run{text: "中文 text", chp: c})
	p.writeRun(&b, run{text: "Latin", chp: c})
	html := b.String()
	for _, want := range []string{
		`<span lang="zh-CN" style="font-size: 10pt; font-family: &#34;Times New Roman&#34;, serif, &#34;SimSun&#34;">中文 text</span>`,
		`<span style="font-size: 10pt; font-family: &#34;Times New Roman&#34;, serif, &#34;SimSun&#34;">Latin</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the html:\n%s", want, html)
		}
	}
}

// TestParagraphLines checks that a negative indent moves the text into
// the padding of a cell, so that "Division/Program" of the text box of
// libreoffice/doc/landscape-letter-form.doc stays on one line, and that a
// paragraph that holds only a picture that floats keeps the line of its
// mark (libreoffice/doc/landscape-a4-certificate.doc).
func TestParagraphLines(t *testing.T) {
	p := testParser(nil, nil)
	var pp pap
	for _, s := range []sprm{
		{op: sprmPDxaLeft80, operand: u16s(0xFF3A)}, // -198
		{op: sprmPDxaLeft180, operand: u16s(198)},
	} {
		applyPap(&pp, s)
	}
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "Division/Program"}}})
	if html := b.String(); !strings.Contains(html, "margin-left: -9.9pt; text-indent: 9.9pt") {
		t.Errorf("expected the negative indent at the left:\n%s", html)
	}
	b.Reset()
	f := &drawn{floating: floating{pic: &picture{name: "media/1.png", width: 10, height: 10}, wr: 3}}
	p.writeParagraph(&b, paragraph{runs: []run{{drawn: f}}})
	if html := b.String(); !strings.HasSuffix(html, "<br></p>\n") {
		t.Errorf("expected the line of the mark after the picture:\n%s", html)
	}
	if css := p.css(letter); !strings.Contains(css, "body {\n  margin: 0;") {
		t.Errorf("expected a body without the margin of HTML:\n%s", css)
	}
}

// TestTabStops checks that a paragraph has the tab stops of its modifiers,
// with the hanging indent as a stop, and that the text after the bullet of
// a list goes to the tab stop of its level, as in
// libreoffice/doc/landscape-letter-form.doc, where the paragraph has an
// indent of 9.35 points and its level a stop at 18 points.
func TestTabStops(t *testing.T) {
	p := testParser(nil, nil)
	var pp pap
	// stops at 3 inches, centered, and at 6 inches, at the right with
	// dots, then a stop at 1 inch, which the next modifier deletes
	add := slices.Concat([]byte{13, 0, 3}, u16s(4320, 8640, 1440), []byte{tabCenter, tabRight | 1<<3, tabLeft})
	applyPap(&pp, sprm{op: sprmPChgTabsPapx, operand: add})
	applyPap(&pp, sprm{op: sprmPChgTabs, operand: append([]byte{6, 1}, append(u16s(1430, 20), 0)...)})
	if got, exp := p.tabStops(pp, false), "216pt center, 432pt right '.'"; got != exp {
		t.Errorf("expected the stops %q, got %q", exp, got)
	}
	// a hanging indent of 9.35 points, and the stop of a list at 18
	// points
	pp = pap{left: 187, first: -187}
	if got, exp := p.tabStops(pp, true), "9.35pt left"; got != exp {
		t.Errorf("expected the stop of the hanging indent %q, got %q", exp, got)
	}
	applyPap(&pp, sprm{op: sprmPChgTabs, operand: append(append([]byte{5, 0, 1}, u16s(360)...), tabList)})
	if got, exp := p.tabStops(pp, true), "18pt left"; got != exp {
		t.Errorf("expected the stop of the list %q, got %q", exp, got)
	}
	if got, exp := p.tabStops(pp, false), "9.35pt left, 18pt left"; got != exp {
		t.Errorf("expected the stops of a paragraph without a number %q, got %q", exp, got)
	}
	if css := p.css(letter); !strings.Contains(css, "tab-size: 36pt;\n  -ivy-tab-stops: auto;") {
		t.Errorf("expected the default stops of half an inch:\n%s", css)
	}
}

// TestFloatingTable checks that a table that floats is at its position
// from the margin, and from the top of its paragraph
// (libreoffice/doc/legal-table.doc).
func TestFloatingTable(t *testing.T) {
	row := &tap{}
	b := append(u16s(0), 1)
	b = append(b, u16s(0xFF94, 2772)...)
	binary.LittleEndian.PutUint16(b, uint16(len(b)-1))
	for _, s := range []sprm{
		{op: sprmTDefTable, operand: b},
		{op: sprmTPc, operand: []byte{0x60}},
		{op: sprmTDxaAbs, operand: u16s(0xF9DF)}, // -1569
		{op: sprmTDyaAbs, operand: u16s(222)},
		// the padding of the cells, which puts their text at the
		// position of the table
		{op: sprmTDxaGapHalf, operand: u16s(108)},
	} {
		applyTap(row, s)
	}
	// the table leaves less than half an inch beside it, and is a block
	var w strings.Builder
	writeTable(&w, []tableRow{{cells: []string{"A1"}, tap: row}}, page{width: 2835 + 3000 + 1134, left: 2835, right: 1134}, 0)
	html := w.String()
	for _, want := range []string{`<div style="height: 11.1pt"></div>`, `margin-left: -83.85pt`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the table:\n%s", want, html)
		}
	}
	// in a wider column, the text wraps at the right of the table, at
	// its distance from the text
	applyTap(row, sprm{op: sprmTDxaFromTextRight, operand: u16s(141)})
	w.Reset()
	writeTable(&w, []tableRow{{cells: []string{"A1"}, tap: row}}, page{width: 11906, left: 2835, right: 1134}, 0)
	html = w.String()
	if want := `float: left; margin: 11.1pt 7.05pt 0pt -83.85pt`; !strings.Contains(html, want) || strings.Contains(html, "<div") {
		t.Errorf("expected %q in the table:\n%s", want, html)
	}
}

// TestFloatBlockWide checks that a block wider than the column floats at
// the right, with the text at its left, when it passes the right side of
// the column and leaves half an inch at its left
// (libreoffice/doc/tdf80635-page-right-rtl.doc), and that it stays a block
// when it passes the left side.
func TestFloatBlockWide(t *testing.T) {
	got := floatBlock([4]int{}, 0, 1979, 5103, 4422, 0)
	if want := []string{"float: right", "margin: 0pt -133pt 0pt 0pt"}; !slices.Equal(got, want) {
		t.Errorf("expected %q, got %q", want, got)
	}
	if got := floatBlock([4]int{}, 0, -1677, 2772, 3000, 0); got != nil {
		t.Errorf("expected a block, got %q", got)
	}
}

// TestPageFloatTable checks that a table at a position from the margin or
// from the page floats at that position, for each position of sprmTPc and
// sprmTDyaAbs, and that a table too wide for text beside it fills the
// column with its margin (D60).
func TestPageFloatTable(t *testing.T) {
	def := append(u16s(0), 1)
	def = append(def, u16s(0, 2880)...)
	binary.LittleEndian.PutUint16(def, uint16(len(def)-1))
	for _, tt := range []struct {
		name   string
		pc     byte
		dyaAbs uint16
		width  int
		want   string
	}{
		{"margin", 0x00, 1440, 11906, "float: left; margin: 0pt 0pt 0pt 0pt; -ivy-float-position: margin 72pt"},
		{"page", 0x10, 1440, 11906, "float: left; margin: 0pt 0pt 0pt 0pt; -ivy-float-position: page 72pt"},
		{"top", 0x00, 0xFFFC, 11906, "-ivy-float-position: margin top"},
		{"center", 0x10, 0xFFF8, 11906, "-ivy-float-position: page center"},
		{"bottom", 0x00, 0xFFF4, 11906, "-ivy-float-position: margin bottom"},
		{"inside", 0x00, 0xFFF0, 11906, "-ivy-float-position: margin top"},
		{"outside", 0x00, 0xFFEC, 11906, "-ivy-float-position: margin bottom"},
		// a column of 3000 twips leaves no half inch beside the table
		{"narrow", 0x00, 1440, 2835 + 3000 + 1134, "float: left; margin: 0pt 6pt 0pt 0pt; -ivy-float-position: margin 72pt"},
		// the paragraph keeps the position as a margin
		{"paragraph", 0x20, 200, 11906, "float: left; margin: 10pt 0pt 0pt 0pt\""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			row := &tap{}
			for _, s := range []sprm{
				{op: sprmTDefTable, operand: def},
				{op: sprmTPc, operand: []byte{tt.pc}},
				{op: sprmTDyaAbs, operand: u16s(tt.dyaAbs)},
			} {
				applyTap(row, s)
			}
			var w strings.Builder
			writeTable(&w, []tableRow{{cells: []string{"A1"}, tap: row}}, page{width: tt.width, left: 2835, right: 1134}, 0)
			if html := w.String(); !strings.Contains(html, tt.want) || strings.Contains(html, "<div") {
				t.Errorf("expected %q in the table:\n%s", tt.want, html)
			}
		})
	}
}

// TestFrame checks that a paragraph in a frame at the right of the margin
// puts its text at the right, as the number of the page of the footers of
// libreoffice/doc/line-numbers.doc.
func TestFrame(t *testing.T) {
	p := testParser(nil, nil)
	var pp pap
	applyPap(&pp, sprm{op: sprmPDxaAbs, operand: u16s(0xFFF8)})
	applyPap(&pp, sprm{op: sprmPPc, operand: []byte{0x60}})
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pap: pp, runs: []run{{text: "2"}}})
	if html := b.String(); !strings.Contains(html, "text-align: right") {
		t.Errorf("expected the text of the frame at the right:\n%s", html)
	}
}

// TestFirstPages checks that a continuous section after a section without
// paragraphs takes the margins at the top and the bottom and the header of
// that section for its first page, as Word goes on with the page, and that
// its text keeps its own margins at the left and the right
// (poi/doc/bug47958.doc).
func TestFirstPages(t *testing.T) {
	p := testParser(nil, nil)
	narrow := page{width: 12240, height: 15840, top: 567, right: 567, bottom: 567, left: 567}
	secs := []docSection{
		{cp: 0, name: "s1", page: sectionPage{page: letter, header: 720, footer: 720}},
		{cp: 1, name: "s2", page: sectionPage{page: narrow, header: 510, footer: 510}},
	}
	secs[0].running[storyOddHeader] = "h1"
	secs[1].running[storyOddHeader] = "h1"
	sl := sectionList{{cp: 0, bkc: bkcNewPage}, {cp: 1, bkc: bkcContinuous}}
	firstPages(secs, sl, func(i int) bool { return i == 1 })
	if secs[1].first != 1 {
		t.Fatalf("expected the second section to start on the page of the first, got %d", secs[1].first)
	}
	css := p.sectionCSS(secs)
	if want := "@page s2:nth(1 of s2) { margin: 72pt 28.35pt 72pt 28.35pt; @top-center { content: element(h1); padding-top: 36pt; " +
		"vertical-align: top; width: 432pt; text-align: left }"; !strings.Contains(css, want) {
		t.Errorf("expected %q in the rules of the pages:\n%s", want, css)
	}
	// a section with paragraphs keeps its own page
	secs[1].first = 0
	firstPages(secs, sl, func(int) bool { return true })
	if secs[1].first != 0 {
		t.Errorf("expected no change after a section with paragraphs, got %d", secs[1].first)
	}
}

// TestHeaderFit checks that the pages of a section grow their margins to
// hold their headers and their footers.
func TestHeaderFit(t *testing.T) {
	p := testParser(nil, nil)
	secs := []docSection{{name: "s1", page: sectionPage{page: letter, header: 720, footer: 720}}}
	secs[0].running[storyOddHeader] = "h1"
	css := p.sectionCSS(secs)
	for _, want := range []string{"margin: 72pt 90pt 72pt 90pt; -ivy-margin-box-fit: grow;", "content: element(h1); padding-top: 36pt"} {
		if !strings.Contains(css, want) {
			t.Errorf("expected %q in the rules of the pages:\n%s", want, css)
		}
	}
}

// TestLigatures checks that Word draws no ligature, and that it breaks a
// word longer than the line at the end of the line.
func TestLigatures(t *testing.T) {
	p := testParser(nil, nil)
	css := p.css(letter)
	for _, want := range []string{"font-variant-ligatures: none;", "overflow-wrap: break-word;"} {
		if !strings.Contains(css, want) {
			t.Errorf("expected %q in the style sheet:\n%s", want, css)
		}
	}
}

// TestKerning checks that Word kerns no text, as on page 6 of
// poi/doc/floating-pictures.doc, where the first line of the paragraph
// "Tight" ends before "close". sprmCHpsKern kerns the text from its size up.
func TestKerning(t *testing.T) {
	p := testParser(nil, nil)
	if css := p.css(letter); !strings.Contains(css, "font-kerning: none;") {
		t.Errorf("expected no kerning in the style sheet:\n%s", css)
	}
	kern := defaultChp()
	applyChp(&kern, sprm{op: sprmCHpsKern, operand: u16s(24)}, &kern)
	small, large := kern, kern
	small.hps, large.hps = 20, 24
	for _, tt := range []struct {
		c    chp
		want bool
	}{
		{defaultChp(), false},
		{small, false},
		{large, true},
	} {
		var b strings.Builder
		p.writeRun(&b, run{text: "AV", chp: tt.c})
		if got := strings.Contains(b.String(), "font-kerning: normal"); got != tt.want {
			t.Errorf("expected the kerning %t at %d half points, got: %s", tt.want, tt.c.hps, b.String())
		}
	}
}

// TestListOverrides checks that an LFOLVL of an LFO gives a level of its
// list another first number, or another LVL, as the bullets of
// poi/doc/saved-by-table.doc.
func TestListOverrides(t *testing.T) {
	level := func(nfc byte, text ...uint16) []byte {
		b := make([]byte, lvlfSize, lvlfSize+2+2*len(text))
		binary.LittleEndian.PutUint32(b, 1)
		b[4] = nfc
		b = append(b, u16s(uint16(len(text)))...)
		return append(b, u16s(text...)...)
	}
	plf := append(u16s(1), make([]byte, lstfSize)...)
	binary.LittleEndian.PutUint32(plf[2:], 7)
	lvls := level(0, 0, '.')
	for range 8 {
		lvls = append(lvls, level(0, 1, '.')...)
	}
	// one LFO of the list 7 with two LFOLVLs: the first level starts at
	// 5, and the second level has a bullet of Symbol
	lfo := make([]byte, lfoSize)
	binary.LittleEndian.PutUint32(lfo, 7)
	lfo[12] = 2
	plfLfo := append(binary.LittleEndian.AppendUint32(nil, 1), lfo...)
	plfLfo = append(plfLfo, make([]byte, 4)...) // the CP of the LFOData
	plfLfo = binary.LittleEndian.AppendUint32(plfLfo, 5)
	plfLfo = append(plfLfo, 0x10, 0, 0, 0) // fStartAt, level 0
	plfLfo = binary.LittleEndian.AppendUint32(plfLfo, 0)
	plfLfo = append(plfLfo, 0x20|1, 0, 0, 0) // fFormatting, level 1
	plfLfo = append(plfLfo, level(nfcBullet, 0xF0B7)...)
	table := append(append([]byte{}, plf...), lvls...)
	lfoAt := len(table)
	table = append(table, plfLfo...)
	p := testParser(table, nil)
	p.s.fib.fcLcb[fcPlfLst] = [2]uint32{0, uint32(len(plf))}
	p.s.fib.fcLcb[fcPlfLfo] = [2]uint32{uint32(lfoAt), uint32(len(plfLfo))}
	p.lists = p.readLists()
	got := make([]string, 0, 3)
	for _, ilvl := range []int{0, 1, 0} {
		text, _, ok := p.marker(1, ilvl, defaultChp())
		if !ok {
			t.Fatalf("expected a marker for the level %d", ilvl)
		}
		got = append(got, strings.TrimSuffix(text, "\t"))
	}
	if exp := "5. • 6."; strings.Join(got, " ") != exp {
		t.Errorf("expected the markers %q, got %q", exp, strings.Join(got, " "))
	}
}

// TestCantSplit checks that a row that sprmTFCantSplit keeps together does
// not break across pages, as the rows of poi/doc/53446.doc, and that the
// paragraphs of a cell do not keep widows and orphans, as the cell of three
// lines at the end of page 16 of poi/doc/53379.doc.
func TestCantSplit(t *testing.T) {
	tp := &tap{}
	applyTap(tp, sprm{op: sprmTFCantSplit, operand: []byte{1}})
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"A1"}, tap: tp}}, page{}, 0)
	if html := b.String(); !strings.Contains(html, "break-inside: avoid") {
		t.Errorf("expected a row that does not break:\n%s", html)
	}
	if got := word6Sprms97[185]; got != sprmTFCantSplit {
		t.Errorf("expected the sprm 185 of Word 6 to be sprmTFCantSplit, got %#x", got)
	}
	p := testParser(nil, nil)
	b.Reset()
	p.writeParagraph(&b, paragraph{pap: pap{inTable: true}, runs: []run{{text: "cell"}}})
	if html := b.String(); !strings.Contains(html, "orphans: 1; widows: 1") {
		t.Errorf("expected a paragraph of a cell without the control of widows:\n%s", html)
	}
}

// TestHpsPos checks that sprmCHpsPos raises the text of a run by half
// points, as the exponents of poi/doc/20-force-on-a-current-s00.doc.
func TestHpsPos(t *testing.T) {
	c := defaultChp()
	base := defaultChp()
	applyChp(&c, sprm{op: sprmCHpsPos, operand: u16s(6)}, &base)
	p := testParser(nil, nil)
	var b strings.Builder
	p.writeRun(&b, run{text: "4", chp: c})
	if html := b.String(); !strings.Contains(html, "vertical-align: 3pt") {
		t.Errorf("expected the run 3 points up:\n%s", html)
	}
	applyChp(&c, sprm{op: sprmCHpsPos, operand: u16s(0xFFFA)}, &base)
	b.Reset()
	p.writeRun(&b, run{text: "4", chp: c})
	if html := b.String(); !strings.Contains(html, "vertical-align: -3pt") {
		t.Errorf("expected the run 3 points down:\n%s", html)
	}
}

// TestTightLine checks the line of a font without its external leading,
// which Word gives when the DOP sets fNoExtLeading, as the lines of Times
// New Roman of 13.29 points at 12 points of
// poi/doc/20-force-on-a-current-s00.doc.
func TestTightLine(t *testing.T) {
	r, ok := tightLine("Times New Roman")
	if !ok || r < 1.107 || r > 1.108 {
		t.Errorf("expected a line of 1.1074 of the font size, got %g, %t", r, ok)
	}
	if _, ok := tightLine("No Such Font"); ok {
		t.Error("expected no line of a font that Windows does not have")
	}
	dop := make([]byte, 88)
	p := testParser(dop, nil)
	p.s.fib.fcLcb[fcDop] = [2]uint32{0, uint32(len(dop))}
	if p.noExtLeading() {
		t.Error("expected the external leading of a DOP without fNoExtLeading")
	}
	dop[86] = 0x08
	if !p.noExtLeading() {
		t.Error("expected fNoExtLeading of the DOP")
	}
}

// TestWideRune checks the characters of a fast saved document of Word 95
// for Chinese, whose pieces hold two bytes for each character
// (poi/doc/bug51944.doc).
func TestWideRune(t *testing.T) {
	p := testParser(nil, nil)
	var all [256]byte
	for i := range all {
		all[i] = byte(i)
	}
	p.setCodePage(all[:], "gbk")
	for _, tt := range []struct {
		u   uint16
		exp rune
	}{
		{'A', 'A'},
		{0xD6D0, '中'},
		// Word leaves a byte before a character of windows-1252
		{0x1092, '’'},
	} {
		if got := p.wideRune(tt.u); got != tt.exp {
			t.Errorf("%#04x: expected %q, got %q", tt.u, tt.exp, got)
		}
	}
}

// TestCheckBox checks the state of a check box from its FFData in the
// stream Data: checked, not checked, or its default state (iRes 25).
func TestCheckBox(t *testing.T) {
	ffData := func(bits, def uint16) []byte {
		ff := u16s(0xFFFF, 0xFFFF, bits, 0, 20, 2, 'c', 'b', 0, def)
		b := binary.LittleEndian.AppendUint32(nil, uint32(0x44+len(ff)))
		b = binary.LittleEndian.AppendUint16(b, 0x44)
		b = append(b, make([]byte, 0x44-6)...)
		return append(b, ff...)
	}
	for _, tt := range []struct {
		name        string
		ff          []byte
		checked, ok bool
	}{
		{"checked", ffData(1|1<<2, 0), true, true},
		{"not checked", ffData(1, 1), false, true},
		{"default checked", ffData(1|25<<2, 1), true, true},
		{"default not checked", ffData(1|25<<2, 0), false, true},
		{"text", ffData(0, 0), false, false},
		{"short", ffData(1, 0)[:0x44], false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := testParser(nil, append([]byte{0, 0}, tt.ff...))
			if checked, ok := p.checkBox(3); checked != tt.checked || ok != tt.ok {
				t.Errorf("got %t, %t, want %t, %t", checked, ok, tt.checked, tt.ok)
			}
		})
	}
}

// TestPageRightTable checks that a floating table at the right or at the
// center of the page is there, and not at the right or at the center of
// the column (libreoffice/doc/tdf80635-page-right-rtl.doc).
func TestPageRightTable(t *testing.T) {
	def := append(u16s(0), 1)
	def = append(def, u16s(0, 2880)...)
	binary.LittleEndian.PutUint16(def, uint16(len(def)-1))
	for _, tt := range []struct {
		name   string
		pc     byte
		dxaAbs uint16
		want   string
	}{
		// a page of 12000 twips, with margins of 3000 and 1000 twips: the
		// table goes into the margin at the right
		{"page right", 0x90, 0xFFF8, "float: right; margin: 0pt -50pt 0pt 0pt"},
		{"page center", 0x90, 0xFFFC, "float: left; margin: 0pt 0pt 0pt 78pt"},
		{"margin right", 0x50, 0xFFF8, "float: right; margin: 0pt 0pt 0pt 0pt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			row := &tap{}
			for _, s := range []sprm{
				{op: sprmTDefTable, operand: def},
				{op: sprmTPc, operand: []byte{tt.pc}},
				{op: sprmTDxaAbs, operand: u16s(tt.dxaAbs)},
				{op: sprmTDyaAbs, operand: u16s(1440)},
			} {
				applyTap(row, s)
			}
			var w strings.Builder
			writeTable(&w, []tableRow{{cells: []string{"A1"}, tap: row}}, page{width: 12000, left: 3000, right: 1000}, 0)
			if html := w.String(); !strings.Contains(html, tt.want) {
				t.Errorf("expected %q in the table:\n%s", tt.want, html)
			}
		})
	}
}

// TestPageBorders checks the box of the borders of the pages of a section,
// from the edge of the page or from the text, and the pages that show it
// (libreoffice/doc/page-border.doc).
func TestPageBorders(t *testing.T) {
	line := brc80([]byte{0x30, 1, 0, 24})
	for _, tt := range []struct {
		name    string
		pgbProp int
		box     string
		rules   []string
	}{
		{"page", 0x20, "left: 24pt; top: 24pt; width: 564pt; height: 744pt", []string{"@page s1 { size: 612pt 792pt; margin: 72pt 90pt 72pt 90pt; -ivy-margin-box-fit: grow;", "@top-left-corner { content: element(pb-s1)"}},
		{"text", 0, "left: 60pt; top: 42pt; width: 492pt; height: 708pt", nil},
		{"first page", 1, "", []string{"@page s1:nth(1 of s1) {", "@top-left-corner { content: element(pb-s1)"}},
		{"not first page", 2, "", []string{"@page s1:nth(1 of s1) {", "@top-left-corner { content: none }"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sec := docSection{name: "s1", page: sectionPage{page: letter, borders: [4]brc{line, line, line, line}}}
			sec.page.pgbProp = tt.pgbProp
			box := pageBorders(sec)
			if !strings.Contains(box, "position: running(pb-s1)") || !strings.Contains(box, tt.box) || !strings.Contains(box, "border-left: 6pt solid #000000") {
				t.Errorf("expected %q in the borders:\n%s", tt.box, box)
			}
			p := testParser(nil, nil)
			css := p.sectionCSS([]docSection{sec})
			for _, want := range tt.rules {
				if !strings.Contains(css, want) {
					t.Errorf("expected %q in the rules:\n%s", want, css)
				}
			}
		})
	}
	if box := pageBorders(docSection{name: "s1", page: sectionPage{page: letter}}); box != "" {
		t.Errorf("got borders without borders:\n%s", box)
	}
}

// TestFileNameField checks that the field FILENAME of a header prints the
// name of ivy.Config without its extension in place of its result, that
// the field of the body keeps its result, and that a header keeps its
// result without a name (D117).
func TestFileNameField(t *testing.T) {
	body := "A \x13 FILENAME \x14old.doc\x15\r"
	head := "B \x13 FILENAME \\* Upper \x14old.doc\x15 C\x13 FILENAME \x15\r"
	text := body + head
	for _, tt := range []struct {
		name string
		want []string
	}{
		{"", []string{"A old.doc", "B old.doc C"}},
		{"report.doc", []string{"A old.doc", "B REPORT Creport"}},
	} {
		p := testParser(nil, nil)
		p.cfg.Name = tt.name
		p.s.word = []byte(text)
		p.s.fib.ccpText, p.s.fib.ccpHdd = uint32(len(body)), uint32(len(head))
		p.pieces = []piece{{cpEnd: uint32(len(text)), compressed: true}}
		for i := range p.ansi {
			p.ansi[i] = rune(i)
		}
		paras, err := p.paragraphsIn(t.Context(), 0, uint32(len(text)))
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(paras))
		for _, para := range paras {
			var b strings.Builder
			for _, r := range para.runs {
				b.WriteString(r.text)
			}
			got = append(got, b.String())
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("name %q: expected %q, got %q", tt.name, tt.want, got)
		}
	}
}

// TestBidiTable checks that a row of sprmTFBiDi runs its cells from right
// to left (libreoffice/doc/tdf80635-page-right-rtl.doc).
func TestBidiTable(t *testing.T) {
	row := &tap{centers: []int{0, 1440, 2880}, cells: make([]tableCell, 2)}
	applyTap(row, sprm{op: sprmTFBiDi, operand: []byte{1, 0}})
	var b strings.Builder
	writeTable(&b, []tableRow{{cells: []string{"A", "B"}, tap: row}}, page{}, 0)
	for _, want := range []string{`<table class="rtl"`, `direction: rtl`} {
		if html := b.String(); !strings.Contains(html, want) {
			t.Errorf("expected %q in the table:\n%s", want, html)
		}
	}
}

// TestExactRowAlign checks that the block of a cell of a row of an exact
// height is only as tall as its text, at most the row, when the cell puts
// its text at the middle or at the bottom, so that the cell can move the
// text down, as Word puts the title at the bottom of its row on page 1 of
// poi/doc/cap-stanford-edu-profiles-viewbiosketch-facultyid-4009-name-.doc.
func TestExactRowAlign(t *testing.T) {
	for _, tt := range []struct {
		align byte
		want  string
	}{
		{0, `<div style="display: flow-root; height: 17pt">`},
		{1, `<div style="display: flow-root; max-height: 17pt">`},
		{2, `<div style="display: flow-root; max-height: 17pt">`},
	} {
		exact := &tap{}
		applyTap(exact, sprm{op: sprmTDyaRowHeight, operand: u16s(0xFEAC)}) // -340
		exact.cells = []tableCell{{vertAlign: tt.align}}
		var b strings.Builder
		writeTable(&b, []tableRow{{cells: []string{"<p>A</p>"}, tap: exact}}, page{}, 0)
		if !strings.Contains(b.String(), tt.want) {
			t.Errorf("align %d: expected %q:\n%s", tt.align, tt.want, b.String())
		}
	}
}
