package msdoc

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/odraw"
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

// TestFontCharset checks that Arial Unicode MS takes the charset 0 of
// -ivy-font-charset whatever the chs of its FFN, as Word draws it in Arial
// in the c141 probes of round 25, and that a font that Office draws in no
// other font takes none.
func TestFontCharset(t *testing.T) {
	ffn := func(chs byte, name string) []byte {
		b := make([]byte, 39)
		b[3] = chs
		for _, c := range utf16.Encode([]rune(name)) {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
		return append([]byte{byte(len(b))}, b...)
	}
	buf := u16s(3, 0)
	buf = append(buf, ffn(0, "Arial Unicode MS")...)
	buf = append(buf, ffn(128, "Arial Unicode MS")...)
	buf = append(buf, ffn(128, "Times New Roman")...)
	p := testParser(nil, nil)
	p.fonts = parseFonts(buf, 10)
	for ftc, want := range []string{"0", "0", ""} {
		if got := p.fontCharset(ftc); got != want {
			t.Errorf("font %d: got the charset %q, want %q", ftc, got, want)
		}
	}
}

// TestFontSignature checks the FONTSIGNATURE of an FFN after its PANOSE
// number (D97), and that a short FFN gives the words that it holds.
func TestFontSignature(t *testing.T) {
	ffn := make([]byte, 39)
	for i, v := range []uint32{0xA10006FF, 0x4000205B, 0x10, 0, 0x19F, 0} {
		binary.LittleEndian.PutUint32(ffn[15+4*i:], v)
	}
	want := ivyfont.Signature{Unicode: [4]uint32{0xA10006FF, 0x4000205B, 0x10, 0}, CodePages: [2]uint32{0x19F, 0}}
	if got := fontSignature(ffn); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	want = ivyfont.Signature{Unicode: [4]uint32{0xA10006FF}}
	if got := fontSignature(ffn[:21]); got != want {
		t.Errorf("got %v for a short FFN, want %v", got, want)
	}
}

// TestWordSubstitute checks that a font that the program does not have
// takes the font that Word draws for it: the alternative name of the font
// table when the program has that font, else the font of Windows with the
// nearest PANOSE number (D91), as in poi/doc/bug47958.doc, else Cambria for
// a roman font and Calibri for a swiss font without a PANOSE number, with
// the height of its lines, as in libreoffice/doc/tdf74328.doc. A font that
// Windows has, or whose signature names Arabic, takes no substitute.
func TestWordSubstitute(t *testing.T) {
	ffn := func(ff, chs byte, panose []byte, names ...string) []byte {
		b := make([]byte, 39)
		b[0] = 2 | 4 | ff<<4
		b[3] = chs
		copy(b[5:15], panose)
		for _, name := range names {
			for _, c := range utf16.Encode([]rune(name)) {
				b = binary.LittleEndian.AppendUint16(b, c)
			}
			b = append(b, 0, 0)
		}
		return append([]byte{byte(len(b))}, b...)
	}
	none := make([]byte, 10)
	buf := u16s(8, 0)
	buf = append(buf, ffn(1, 0, none, "Ivy Missing Roman")...)
	buf = append(buf, ffn(2, 0, none, "Ivy Missing Swiss")...)
	buf = append(buf, ffn(1, 0, []byte{2, 2, 6, 3, 5, 4, 5, 2, 3, 4}, "Ivy Missing Panose")...)
	buf = append(buf, ffn(1, 128, none, "Ivy Missing Mincho")...)
	// the program has the Go fonts without the fonts of the system
	buf = append(buf, ffn(2, 0, none, "Ivy Missing Alt", "Go")...)
	buf = append(buf, ffn(2, 0, []byte{2, 11, 4, 2, 2, 2, 4, 2, 3, 3}, "Futura Lt BT")...)
	buf = append(buf, ffn(2, 0, []byte{2, 11, 6, 4, 3, 5, 4, 4, 2, 4}, "Verdana")...)
	// a FONTSIGNATURE of Arabic, as of IRZar in poi/docx/stress004.docx
	arabic := ffn(2, 0, []byte{2, 0, 5, 6, 0, 0, 0, 2, 0, 2}, "Ivy Missing Arabic")
	binary.LittleEndian.PutUint32(arabic[1+15:], 0x2003)
	buf = append(buf, arabic...)
	p := testParser(nil, nil)
	p.fonts = parseFonts(buf, 10)
	for _, tt := range []struct {
		ftc    int
		family string
		ratio  float64
	}{
		{0, `"Ivy Missing Roman", "Cambria", serif`, 1.1719},
		{1, `"Ivy Missing Swiss", "Calibri", sans-serif`, 1.2207},
		{2, `"Ivy Missing Panose", "Times New Roman", serif`, 1.1499},
		{3, `"Ivy Missing Mincho", serif`, 1.15},
		// Go is not in the table of the fonts of Windows, so its line
		// comes from its own metrics: 2367 units of 2048 (D111)
		{4, `"Ivy Missing Alt", "Go", sans-serif`, 2367.0 / 2048},
		{5, `"Futura Lt BT", "Century Gothic", sans-serif`, 1.2261},
		{6, `"Verdana", sans-serif`, 1.2153},
		{7, `"Ivy Missing Arabic", sans-serif`, 1.15},
	} {
		if family := p.fontFamily(tt.ftc, -1); family != tt.family {
			t.Errorf("font %d: got the family %s, want %s", tt.ftc, family, tt.family)
		}
		if ratio, _ := p.lineRatio(tt.ftc); ratio != tt.ratio {
			t.Errorf("font %d: got the line ratio %g, want %g", tt.ftc, ratio, tt.ratio)
		}
	}
}

// TestSectionBreakLine checks that a section that holds only its break,
// before a continuous section, takes a line in the next section, as in
// poi/doc/bug47958.doc. A section break after the end of a row of a table,
// or alone in its paragraph at the end of a section of text, takes no
// line.
func TestSectionBreakLine(t *testing.T) {
	for _, tt := range []struct {
		text  []uint16
		paras int
		cp    uint32
	}{
		{[]uint16{0x0C, 0x0D, 'A', 0x0D}, 3, 1},
		{[]uint16{'A', 0x07, 0x07, 0x0C, 'B', 0x0D}, 3, 1},
		{[]uint16{'A', 0x0D, 0x0C, 'B', 0x0D}, 2, 1},
	} {
		n := uint32(len(tt.text))
		sepx := slices.Concat(u16s(3, sprmSBkc), []byte{bkcContinuous})
		at := uint32(slices.Index(tt.text, 0x0C)) + 1
		plc := slices.Concat(u32s(0, at, n),
			u16s(0), u32s(0xFFFFFFFF), u16s(0), u32s(0),
			u16s(0), u32s(2*n), u16s(0), u32s(0))
		p := testParser(plc, nil)
		p.s.fib.fcLcb[fcPlcfSed] = [2]uint32{0, uint32(len(plc))}
		p.s.word = slices.Concat(u16s(tt.text...), sepx)
		p.s.fib.ccpText = n
		p.pieces = []piece{{cpEnd: n}}
		paras, err := p.paragraphs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(paras) != tt.paras || paras[0].cp != tt.cp {
			t.Errorf("%v: expected %d paragraphs, the first at %d, got %+v", tt.text, tt.paras, tt.cp, paras)
		}
	}
}

// TestPictureCrop checks that the crops of a PICF make the picture smaller
// and give the crops of its shape, as in poi/doc/picture.doc, and that a
// picture of Word 6 keeps its size.
func TestPictureCrop(t *testing.T) {
	picf := make([]byte, picfSize)
	copy(picf[28:], u16s(20000, 10000, 500, 1000, 2000, 1000, 2000, 3000))
	w, h, crop := picfExtent(picf, true)
	if w != 400 || h != 300 || crop != [4]float64{0.1, 0.1, 0.1, 0.3} {
		t.Errorf("got %g by %g with the crops %v, want 400 by 300 with 0.1, 0.1, 0.1 and 0.3", w, h, crop)
	}
	if w, h, crop := picfExtent(picf, false); w != 500 || h != 500 || crop != [4]float64{} {
		t.Errorf("got %g by %g with the crops %v, want 500 by 500 without crops", w, h, crop)
	}
}

// TestHeaderShapeTop checks that a shape of a header that the margin or
// the page places, and that the text does not wrap, takes its place from
// the box of the header, as the frame of the page of poi/doc/64132.doc.
func TestHeaderShapeTop(t *testing.T) {
	p := testParser(nil, nil)
	p.page = page{width: 12240, height: 15840, top: 1440, right: 1440, bottom: 1440, left: 1440}
	for _, tt := range []struct {
		by, headerTop int
		want          string
	}{
		{0, 0, "top: 5pt"},
		{0, 720, "top: 41pt"},
		{1, 720, "top: -31pt"},
	} {
		p.headerTop = tt.headerTop
		f := floating{top: 100, by: tt.by, wr: 3}
		if style := p.floatStyle(&f, 10, 10); !slices.Contains(style, tt.want) {
			t.Errorf("by %d, header at %d: expected %q in %v", tt.by, tt.headerTop, tt.want, style)
		}
	}
}

// TestFloatPageBreak checks that the page breaks before a text box that
// goes before the paragraph of its anchor, when the paragraph starts a
// page, as the text box of page 6 of
// libreoffice/doc/tdf36117-vertical-adjustment.doc.
func TestFloatPageBreak(t *testing.T) {
	p := testParser(nil, nil)
	box := &drawn{floating: floating{wr: 3, pic: &picture{width: 10, height: 10}}, shape: &odraw.Shape{}, text: true}
	var b strings.Builder
	p.writeParagraph(&b, paragraph{pageBreak: true, runs: []run{{drawn: box}, {text: "x", chp: defaultChp()}}})
	html := b.String()
	if !strings.HasPrefix(html, `<div class="page"></div><div`) || strings.Contains(html, `<p class="page"`) {
		t.Errorf("expected the page break before the text box:\n%s", html)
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
	writeTable(&b, []tableRow{{cells: []string{"A"}, tap: row}}, page{}, 0)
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

// TestParagraphBorders checks that the paragraphs that follow each other
// with the same borders share one box, with the border between them, as in
// Word, and that the borders at the left and at the right are outside the
// indents, as in libreoffice/doc/tdf36711-inline-frames.doc and
// poi/doc/20-force-on-a-current-s00.doc.
func TestParagraphBorders(t *testing.T) {
	var pp pap
	pp.left = 720
	pp.before, pp.after = 120, 240
	for _, s := range []sprm{
		// half a point, single, black, 4 points from the text, of Word 97
		{op: sprmPBrcTop80, operand: []byte{4, 1, 1, 4}},
		{op: sprmPBrcLeft80, operand: []byte{4, 1, 1, 4}},
		// 3/4 of a point, red, of Word 2000, after the size of the operand
		{op: sprmPBrcBottom, operand: []byte{8, 0xFF, 0, 0, 0, 6, 1, 4, 0}},
		{op: sprmPBrcBetween80, operand: []byte{6, 6, 1, 0}},
	} {
		applyPap(&pp, s)
	}
	if b := pp.borders[sideBottom]; b.none() || b.color != 0xFF0000 || b.width != 0.75 || b.space != 4 {
		t.Fatalf("got the bottom border %+v, want a red line of 3/4 of a point", b)
	}
	other := pp
	other.left = 0
	text := func(s string) []run {
		return []run{{text: s, chp: defaultChp()}}
	}
	paras := []paragraph{
		{runs: text("a"), pap: pp, end: 0x0D},
		{runs: text("b"), pap: pp, end: 0x0D},
		{runs: text("c"), pap: pp, end: 0x0D},
		{runs: text("d"), pap: other, end: 0x0D},
	}
	p := testParser(nil, nil)
	html := p.body(paras, nil)
	lines := strings.Split(strings.TrimSpace(html), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d paragraphs, want 4:\n%s", len(lines), html)
	}
	for i, tt := range []struct {
		want, not []string
	}{
		{
			[]string{"margin-left: 31.5pt", "border-top: 0.5pt solid #000000", "padding-top: 4pt", "margin-top: 6pt", "padding-bottom: 12pt"},
			[]string{"border-bottom"},
		},
		{
			// the border between the paragraphs, below the spacing of 12
			// points after a, the larger of it and the 6 points before b
			[]string{"border-top: 0.75pt dotted #000000", "padding-bottom: 12pt"},
			[]string{"border-bottom", "margin-top", "padding-top"},
		},
		{
			[]string{"border-top: 0.75pt dotted", "border-bottom: 0.75pt solid #ff0000", "padding-bottom: 4pt", "margin-bottom: 12pt"},
			nil,
		},
		{
			// other indents, another box
			[]string{"border-top: 0.5pt solid #000000", "margin-left: -4.5pt"},
			nil,
		},
	} {
		for _, w := range tt.want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("paragraph %d: expected %q in\n%s", i, w, lines[i])
			}
		}
		for _, w := range tt.not {
			if strings.Contains(lines[i], w) {
				t.Errorf("paragraph %d: did not expect %q in\n%s", i, w, lines[i])
			}
		}
	}
}

// TestWord6ParagraphBorders checks that the borders of 2 bytes of the
// paragraphs of Word 6 become the borders of Word 97.
func TestWord6ParagraphBorders(t *testing.T) {
	// sprmPBrcBottom of Word 6: a single line of 3/4 of a point, blue, 1
	// point from the text
	v := uint16(1) | 1<<3 | 2<<6 | 1<<11
	var pp pap
	for s := range word6Sprms([]byte{40, byte(v), byte(v >> 8)}) {
		applyPap(&pp, s)
	}
	if b := pp.borders[sideBottom]; b.none() || b.color != icoColors[2] || b.width != 0.75 || b.space != 1 {
		t.Errorf("got the bottom border %+v, want a blue line of 3/4 of a point", b)
	}
}

// TestLongWord checks that a word longer than its line breaks at a
// character, as Word breaks it in poi/doc/bug46610-2.doc and
// poi/doc/picture.doc.
func TestLongWord(t *testing.T) {
	p := testParser(nil, nil)
	if css := p.css(letter); !strings.Contains(css, "overflow-wrap: break-word") {
		t.Errorf("expected the paragraphs to break a long word:\n%s", css)
	}
}

// TestWindowsLineRatios checks that a font of Windows that documents use
// besides the fonts of Office, such as Arial Black, has the height of its
// lines in Word, as the header of poi/doc/64132.doc shows.
func TestWindowsLineRatios(t *testing.T) {
	for name, want := range map[string]float64{"Arial Black": 1.4102, "Georgia": 1.1362, "Segoe UI": 1.3301} {
		b := make([]byte, 39)
		for _, c := range utf16.Encode([]rune(name)) {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
		p := testParser(nil, nil)
		p.fonts = parseFonts(slices.Concat(u16s(1, 0), []byte{byte(len(b))}, b), 10)
		if ratio, known := p.lineRatio(0); !known || ratio != want {
			t.Errorf("%s: got the line ratio %g, %t, want %g", name, ratio, known, want)
		}
	}
}

// TestTabLine checks that a paragraph of tabs has the line of the font of
// its mark, and that its tabs take no height, as the paragraph of two
// tabs of 10 points with a mark of 7 points of poi/doc/bug51834.doc.
func TestTabLine(t *testing.T) {
	p := testParser(nil, nil)
	tab := defaultChp()
	tab.hps = 20
	mark := defaultChp()
	mark.hps = 14
	para := paragraph{runs: []run{{text: "\t\t", chp: tab}}, mark: mark}
	if got, _ := lineFont(para); got.hps != 14 {
		t.Errorf("got the line font of %d half points, want 14 of the mark", got.hps)
	}
	para.pap.lineMult = 1
	var b strings.Builder
	p.writeParagraph(&b, para)
	html := b.String()
	if !strings.Contains(html, "font-size: 7pt") || !strings.Contains(html, `<span style="font-size: 10pt; line-height: 0">`) {
		t.Errorf("expected a line of 7 points and tabs without height:\n%s", html)
	}
	if tabLine([]run{{text: "\tx", chp: tab}}) {
		t.Error("a line of a tab and text is a line of tabs")
	}
}

// TestVerticalTextbox checks that the text of a text box whose text goes
// up turns into the box, with its anchor across the box, as the text box
// "Página 1" of the footer of poi/doc/64132.doc.
func TestVerticalTextbox(t *testing.T) {
	p := testParser(nil, nil)
	sh := &odraw.Shape{}
	sh.Props.Set(odraw.PropTextFlow, odraw.TextFlowBtoT)
	sh.Props.Set(odraw.PropAnchorText, 1)
	d := &drawn{
		floating: floating{wr: 3, pic: &picture{width: 40, height: 170}},
		shape:    sh, text: true,
		paras: []paragraph{{runs: []run{{text: "Page", chp: defaultChp()}}}},
	}
	var b strings.Builder
	p.writeDrawn(&b, d)
	html := b.String()
	for _, want := range []string{"width: 170pt; height: 40pt", "translate(0, 170pt) rotate(-90deg)",
		"padding: 7.2pt 3.6pt 7.2pt 3.6pt", "vertical-align: middle", "Page"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the html:\n%s", want, html)
		}
	}
}

// TestFooterShapes checks that a shape of a footer that the margin or the
// page places, and that the text does not wrap, goes into the header of
// the same pages, whose place does not change, as the text box of the
// footer of poi/doc/64132.doc.
func TestFooterShapes(t *testing.T) {
	p := testParser(nil, nil)
	var shapes, b strings.Builder
	p.pageShapes = &shapes
	f := &floating{by: 1}
	if got := p.shapeBuilder(&b, f, []string{"position: absolute"}); got != &shapes {
		t.Error("a shape of the page of a footer stays in the footer")
	}
	f.by = 2
	if got := p.shapeBuilder(&b, f, []string{"position: absolute"}); got != &b {
		t.Error("a shape of the paragraph of a footer leaves the footer")
	}
	sec := docSection{running: storyNames}
	sec.stories[storyOddHeader], sec.stories[storyOddFooter] = "h1", "h2"
	running := map[string]string{"h1": "<p>Head</p>", "h2": "<p>Foot</p>", "h2" + shapesKey: "<div>Box</div>"}
	writeRunning(&b, sec, running)
	if html := b.String(); !strings.Contains(html, `running(hdr-odd); display: flow-root"><p>Head</p><div>Box</div></div>`) {
		t.Errorf("expected the box of the footer in the odd header:\n%s", html)
	}
}

// TestShadingGroup checks that paragraphs with the same shading and no
// border share one box of shading, as in the package docx.
func TestShadingGroup(t *testing.T) {
	p := testParser(nil, nil)
	paras := make([]paragraph, 3)
	for i := range paras {
		paras[i].pap.shading = shd{color: 0xCCCCCC, set: true}
		paras[i].pap.after = 120
		paras[i].end = 0x0D
	}
	paras[2].pap.shading.color = 0xFFFFFF
	p.joinBoxes(paras)
	if !paras[0].joinNext || !paras[1].joinPrev || paras[1].joinNext || paras[2].joinPrev {
		t.Errorf("expected the first two paragraphs in one box: %+v", paras)
	}
}

// TestCellShapes checks that a picture in front of the text, which its
// cell places, is at the center of the cell and not at a place from the
// page, as the pictures of libreoffice/doc/tdf91632-layout-in-cell-d.doc.
func TestCellShapes(t *testing.T) {
	p := testParser(nil, nil)
	d := &drawn{
		floating: floating{wr: 3, bx: 1, by: 1, left: 422, top: 1396, pic: &picture{width: 979, height: 939}},
		posH:     2, posV: 5, inCell: true,
	}
	var b strings.Builder
	b.WriteString("<p>x</p>")
	p.inCell = true
	p.writeDrawn(&b, d)
	p.inCell = false
	html := p.cellHTML(&b)
	if !strings.HasPrefix(html, `<div style="position: relative">`) || !strings.Contains(html, "left: 50%") {
		t.Errorf("expected a block that places the shape at its center:\n%s", html)
	}
	style := cellPlaced(&floating{cell: true, alignH: 2, alignV: 5}, 50, 40)
	if got, want := strings.Join(style, "; "), "position: absolute; left: 50%; margin-left: -25pt; top: 0"; got != want {
		t.Errorf("cellPlaced = %q, want %q", got, want)
	}
	if style := cellPlaced(&floating{cell: true, left: 200, top: 100, behind: true}, 50, 40); !slices.Contains(style, "z-index: -1") || !slices.Contains(style, "left: 10pt") {
		t.Errorf("unexpected style of a shape behind the text: %q", style)
	}
}

// TestNestedTable checks that a table in a cell of a table is a table in
// that cell, and not paragraphs, as the second table of
// libreoffice/doc/tdf96277.doc.
func TestNestedTable(t *testing.T) {
	p := testParser(nil, nil)
	in := pap{inTable: true, itap: 1}
	inner := pap{inTable: true, itap: 2}
	cellEnd := inner
	cellEnd.innerCell = true
	rowEnd := inner
	rowEnd.innerTtp = true
	ttp := in
	ttp.ttp = true
	paras := []paragraph{
		{runs: []run{{text: "A", chp: defaultChp()}}, pap: in, end: '\r'},
		{runs: []run{{text: "B", chp: defaultChp()}}, pap: inner, end: '\r'},
		{pap: cellEnd, end: '\r'},
		{pap: rowEnd, end: '\r'},
		{pap: in, end: 0x07},
		{pap: ttp, end: 0x07},
	}
	html := p.body(paras, nil)
	if n := strings.Count(html, "<table"); n != 2 {
		t.Errorf("expected 2 tables, got %d:\n%s", n, html)
	}
	if j := strings.LastIndex(html, "<table"); j <= 0 || !strings.Contains(html[j:], ">B<") {
		t.Errorf("expected B in the inner table:\n%s", html)
	}
	// the empty mark of the end of the cell after the inner table takes
	// no line, as in Word and LibreOffice (page 1 of poi/doc/bug51890.doc)
	if j := strings.Index(html, "</table>"); j < 0 || !strings.HasPrefix(strings.TrimLeft(html[j+len("</table>"):], "\n"), "</td>") {
		t.Errorf("expected the end of the cell after the inner table:\n%s", html)
	}
}

// TestBorderLines checks that a border of two widths of a Brc (MS-DOC
// 2.9.16) has the lines of Word, with the thin line of thinThick inside,
// and the width of all its lines, as the PDF files of Word of
// all-gaps-word.rtf draw it (D99).
func TestBorderLines(t *testing.T) {
	for _, tt := range []struct {
		typ   byte
		lines string
		css   string
	}{
		{11, "3pt 0.75pt 0.75pt", "4.5pt double #ff0000"},
		{12, "0.75pt 0.75pt 3pt", "4.5pt double #ff0000"},
		{13, "0.75pt 0.75pt 3pt 0.75pt 0.75pt", "6pt double #ff0000"},
		{15, "1.5pt 1.5pt 3pt", "6pt double #ff0000"},
		{18, "0.75pt 3pt 1.5pt", "5.25pt double #ff0000"},
		{3, "", "6pt double #ff0000"},
	} {
		b := brc{width: 3, typ: tt.typ, color: 0xFF0000}
		if lines, _ := b.lines(); lines != tt.lines {
			t.Errorf("type %d: got the lines %q, want %q", tt.typ, lines, tt.lines)
		}
		if css := b.css(); css != tt.css {
			t.Errorf("type %d: got %q, want %q", tt.typ, css, tt.css)
		}
	}
}

// TestEastAsianLine checks that a paragraph of East Asian text in a run
// whose font is a Latin font takes the line of its East Asian font, with
// the lead of a font of East Asia (D111), and that a paragraph of Latin
// text in the same run keeps the line of the Latin font.
func TestEastAsianLine(t *testing.T) {
	p := testParser(nil, nil)
	p.fonts = []font{{name: "Times New Roman", generic: "serif"}, {name: "SimSun", generic: "serif"}}
	c := defaultChp()
	c.ftc, c.ftcEA = 0, 1
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"中文中文中文", true},
		{"Latin text", false},
	} {
		para := paragraph{runs: []run{{text: tt.text, chp: c}}, mark: c}
		para.pap.lineMult = 1.5
		var b strings.Builder
		p.writeParagraph(&b, para)
		if got := strings.Contains(b.String(), "-ivy-line-multiple: 1.500 center"); got != tt.want {
			t.Errorf("%s: got the lead of a font of East Asia %t, want %t:\n%s", tt.text, got, tt.want, b.String())
		}
	}
}

// TestHangulLine checks that a run of Hangul in a font of East Asia of
// another language than Korean takes the line of the Korean font of Word,
// Malgun Gothic, with the lead of a font of East Asia, as in the packages
// docx and rtf, and that a run of Han text in the same font does not.
func TestHangulLine(t *testing.T) {
	p := testParser(nil, nil)
	p.fonts = []font{{name: "Times New Roman", generic: "serif"}, {name: "SimSun", generic: "serif"}}
	c := defaultChp()
	c.ftc, c.ftcEA = 0, 1
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"가나", true},
		{"中文", false},
	} {
		para := paragraph{runs: []run{{text: "Latin text of the line ", chp: c}, {text: tt.text, chp: c}}, mark: c}
		var b strings.Builder
		p.writeParagraph(&b, para)
		got := strings.Contains(b.String(), "line-height: 1.7291; -ivy-line-multiple: 1.000 center")
		if got != tt.want {
			t.Errorf("%s: got the line of Malgun Gothic %t, want %t:\n%s", tt.text, got, tt.want, b.String())
		}
	}
	// In a paragraph of the line of Malgun Gothic, the Hangul keeps that
	// line, and does not take the line of SimSun.
	p.fonts[0] = font{name: "Malgun Gothic", generic: "sans-serif"}
	ko := c
	ko.ftc, ko.ftcEA = 0, 0
	para := paragraph{runs: []run{{text: "Latin text of the line ", chp: ko}, {text: "가나", chp: c}}, mark: ko}
	var b strings.Builder
	p.writeParagraph(&b, para)
	html := b.String()
	i := strings.Index(html, "가나")
	if i < 0 {
		t.Fatalf("expected the Hangul:\n%s", html)
	}
	if span := html[strings.LastIndex(html[:i], "<span"):i]; strings.Contains(span, "line-height") {
		t.Errorf("expected the line of the paragraph for the Hangul, got:\n%s", html)
	}
}

// TestMarkLine checks that the line of the mark after a break at the end of
// a paragraph has the font of the mark, and that the paragraph does not.
func TestMarkLine(t *testing.T) {
	p := testParser(nil, nil)
	p.fonts = []font{{name: "Times New Roman", generic: "serif"}}
	c, mark := defaultChp(), defaultChp()
	c.ftc, mark.ftc = 0, 0
	c.hps, mark.hps = 24, 72
	para := paragraph{runs: []run{{text: "text\n", chp: c}}, mark: mark}
	var b strings.Builder
	p.writeParagraph(&b, para)
	html := b.String()
	if !strings.Contains(html, "<span style=\"font-size: 36pt; font-family: &#34;Times New Roman&#34;, serif\">\u200b</span><br></p>") {
		t.Errorf("expected the line of the mark of 36 points:\n%s", html)
	}
	if i := strings.Index(html, ">"); strings.Contains(html[:i], "font-size: 36pt") {
		t.Errorf("the paragraph has the size of the mark:\n%s", html)
	}
}

// TestLastLine checks that a paragraph of the main document with lines of
// a multiple above 1 has 'last', so that its last line on a page can pass
// the bottom of the page by the extra space below its text, as in Word
// (libreoffice/docx/calendar5.docx), and that a paragraph of a header, a
// note or a text box does not.
func TestLastLine(t *testing.T) {
	p := testParser(nil, nil)
	para := paragraph{runs: []run{{text: "text", chp: defaultChp()}}, mark: defaultChp()}
	para.pap.lineMult = 2
	section := func(*strings.Builder, paragraph, func()) {}
	if html := p.body([]paragraph{para}, section); !strings.Contains(html, "-ivy-line-multiple: 2.000 last") {
		t.Errorf("expected 'last' in the main document:\n%s", html)
	}
	if html := p.body([]paragraph{para}, nil); strings.Contains(html, " last") {
		t.Errorf("expected no 'last' out of the main document:\n%s", html)
	}
}

// TestCellWordBreak checks that the cells of a table whose columns do not
// fit their content break a word longer than the cell, as Word breaks
// "Route" in the table of the toxicology of poi/doc/53379.doc, and that
// the cells of a table of sprmTFAutofit do not.
func TestCellWordBreak(t *testing.T) {
	for _, autofit := range []bool{false, true} {
		row := &tap{}
		applyTap(row, sprm{op: sprmTDefTable, operand: slices.Concat(u16s(25), []byte{1}, u16s(0, 720), make([]byte, 20))})
		if autofit {
			applyTap(row, sprm{op: sprmTFAutofit, operand: []byte{1}})
		}
		var b strings.Builder
		writeTable(&b, []tableRow{{cells: []string{"Route"}, tap: row}}, page{}, 0)
		if got := strings.Contains(b.String(), "overflow-wrap: break-word"); got == autofit {
			t.Errorf("autofit %t: got the break of a long word %t:\n%s", autofit, got, b.String())
		}
	}
	if css := testParser(nil, nil).css(letter); !strings.Contains(css, "td p, td h1, td h2, td h3, td h4, td h5, td h6 {\n  overflow-wrap: inherit;") {
		t.Errorf("expected the paragraphs of a cell to inherit overflow-wrap:\n%s", css)
	}
}

// TestPictureRaised checks that a picture of sprmCHpsPos goes down from
// the baseline by its position, as Word lowers the equations of
// poi/doc/20-force-on-a-current-s00.doc.
func TestPictureRaised(t *testing.T) {
	p := testParser(nil, nil)
	c := defaultChp()
	c.hpsPos = -8
	var b strings.Builder
	p.writeRun(&b, run{pic: &picture{name: "media/1.wmf", width: 62, height: 12}, chp: c})
	if want := `style="width: 62.00pt; height: 12.00pt; vertical-align: -4pt"`; !strings.Contains(b.String(), want) {
		t.Errorf("expected %q, got:\n%s", want, b.String())
	}
}

// TestAutoSpacing checks the automatic spacing of sprmPFDyaBeforeAuto and
// sprmPFDyaAfterAuto: 14 points, none before the first paragraph or after
// the last paragraph of a cell, and none between two paragraphs of lists
// (poi/doc/bug51890.doc).
func TestAutoSpacing(t *testing.T) {
	auto := pap{autoBefore: true, autoAfter: true, before: 100, after: 100}
	list := auto
	list.ilfo = 1
	paras := []paragraph{
		{pap: auto, end: 13},
		{pap: auto, end: 13},
		{pap: list, end: 13},
		{pap: list, end: 13},
		{pap: auto, end: 0x07},
		{pap: pap{before: 100, after: 100}, end: 13},
	}
	autoSpacing(paras)
	want := [][2]int{{0, 280}, {280, 280}, {280, 0}, {0, 280}, {280, 0}, {100, 100}}
	for i, w := range want {
		if got := [2]int{paras[i].pap.before, paras[i].pap.after}; got != w {
			t.Errorf("paragraph %d: expected the spacing %v, got %v", i, w, got)
		}
	}
}

// TestRowTopPadding checks that every cell of a row takes the largest top
// and bottom paddings of the row, as Word does on page 1 of
// libreoffice/doc/tdf91632-layout-in-cell-d.doc and in a table of Word
// 2024 on the Windows VM, and that the other sides keep their own padding.
func TestRowTopPadding(t *testing.T) {
	row := &tap{gapHalf: 108, cells: []tableCell{
		{padding: [4]int{720, 0, 720, 0}, hasPadding: [4]bool{true, false, true}},
		{},
	}}
	if got := paddingOf(row, row.cells[1], 0); got != 36 {
		t.Errorf("expected a top padding of 36 points, got %g", got)
	}
	if got := paddingOf(row, row.cells[1], 2); got != 36 {
		t.Errorf("expected a bottom padding of 36 points, got %g", got)
	}
	if got := paddingOf(row, row.cells[1], 1); got != 5.4 {
		t.Errorf("expected a left padding of 5.4 points, got %g", got)
	}
}

// TestHorizontalRule checks the width and the alignment of a horizontal
// rule of Office Drawing, as in poi/doc/bug51890.doc, and that a picture
// that is not a rule gives none.
func TestHorizontalRule(t *testing.T) {
	fopt := func(props ...uint32) *odraw.Shape {
		var b []byte
		for i := 0; i < len(props); i += 2 {
			b = binary.LittleEndian.AppendUint16(b, uint16(props[i]))
			b = binary.LittleEndian.AppendUint32(b, props[i+1])
		}
		sh := &odraw.Shape{}
		sh.Props.Read(b, len(props)/2)
		return sh
	}
	rule := uint32(0x08000800)
	for _, tt := range []struct {
		name  string
		sh    *odraw.Shape
		pct   float64
		align int
	}{
		{"default", fopt(odraw.PropGroupBools, rule), 1, 0},
		{"half centered", fopt(odraw.PropGroupBools, rule, 0x0393, 500, 0x0394, 1), 0.5, 1},
		{"not used", fopt(odraw.PropGroupBools, 0x0800), 0, 0},
		{"bad alignment", fopt(odraw.PropGroupBools, rule, 0x0394, 3), 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pct, align := horizontalRule(tt.sh)
			if pct != tt.pct || align != tt.align {
				t.Errorf("got %g and %d, want %g and %d", pct, align, tt.pct, tt.align)
			}
		})
	}
}
