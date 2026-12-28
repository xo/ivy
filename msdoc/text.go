package msdoc

import (
	"context"
	"fmt"
	"iter"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/charset"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/msole"
)

// piece is a piece of the piece table: a run of characters in the stream
// WordDocument (MS-DOC 2.9.177).
type piece struct {
	cpStart, cpEnd uint32
	fc             uint32
	compressed     bool
	prm            uint16
}

// fkpRun is a run of the formatted disk pages: the bytes [fcStart, fcEnd) of
// the stream WordDocument have the properties grpprl. For a paragraph, istd
// is its style.
type fkpRun struct {
	fcStart, fcEnd uint32
	istd           int
	grpprl         []byte
}

// run is a run of text of a paragraph with its character properties.
type run struct {
	text string
	chp  chp
	// pic is the picture of the run, when the run is a picture and not
	// text.
	pic *picture
	// drawn is a picture, a text box or a shape of Office Drawing that
	// floats on the page, note the footnote or the endnote of a reference,
	// and noteMark is set for the number of a note at the start of its
	// text.
	drawn    *drawn
	note     *note
	noteMark bool
}

// The characters of the private use area that stand for the result of a
// field that the layout writes: the number of the page and the number of
// the pages, and the check box of a form field, empty or checked.
const (
	runePage       = '\uE001'
	runePages      = '\uE002'
	runeBox        = '\uE003'
	runeBoxChecked = '\uE004'
)

// field is a field of the text, from its character 0x13 to its character
// 0x15.
type field struct {
	// code is set while the characters are those of the code of the field,
	// before its character 0x14.
	code  bool
	instr strings.Builder
	// skip drops the result of the field, which the layout writes itself.
	skip bool
	// data is the place in the stream Data of the FFData of a form field,
	// plus 1, or 0 for another field.
	data uint32
}

// paragraph is a paragraph of the main document.
type paragraph struct {
	runs []run
	pap  pap
	// end is the character that ends the paragraph: 0x0D, or 0x07 for the
	// end of a cell or of a row of a table.
	end byte
	// pageBreak is set when a page break or a section break comes before
	// the paragraph, and columnBreak when a column break comes before it.
	pageBreak, columnBreak bool
	// cp is the character position of the mark of the paragraph.
	cp uint32
	// mark holds the character properties of the mark of the paragraph,
	// which give an empty paragraph the height of its line.
	mark chp
	// joinPrev and joinNext are set for a paragraph that shares the box of
	// its borders with the paragraph before it or after it, and gapBefore
	// is the spacing in twips in the box before a paragraph that joins the
	// box of the paragraph before it.
	joinPrev, joinNext bool
	gapBefore          int
}

// parser reads the text and the properties of a document.
type parser struct {
	s      *streams
	cfg    ivy.Config
	lim    ivy.Limits
	pieces []piece
	grpprl [][]byte
	chpx   []fkpRun
	papx   []fkpRun
	styles *styleSheet
	fonts  []font
	// ansi maps a byte of a compressed piece to its character.
	ansi [256]rune
	// paraBefore is the spacing before the current paragraph at the top
	// of its box, in points, which boxStyle sets.
	paraBefore float64
	// dbcs is the label of the code page of two bytes of a document of
	// Word 6 for Chinese, Japanese or Korean, such as "big5", or "". pairs
	// keeps the characters of the pairs of bytes that it decoded.
	dbcs  string
	pairs map[uint16]rune
	// pictures holds the pictures by their offset in the stream Data,
	// olePictures those of the OLE objects by the numbers of their
	// storages, media their files, and objects the objects of the shapes
	// of Office Drawing.
	pictures    map[uint32]*picture
	olePictures map[uint32]*picture
	media       []media
	objects     map[string]layout.Object
	// blipMemory is the size of the pictures that firstEntry read, which
	// stays within MaxMemory (D125).
	blipMemory int64
	// lists holds the lists of a document of Word 97, or nil.
	lists *lists
	// page is the page of the section that the conversion writes,
	// columns the number of its columns, and columnGap the space between
	// them in twips.
	page      page
	columns   int
	columnGap int
	// headerTop is the distance of the box of the header that the
	// conversion writes from the top of the paper in twips, or 0 outside
	// a header.
	headerTop int
	// pageShapes is set while the conversion writes a footer. It holds
	// the shapes of the footer that the margin or the page places, which
	// go into the header (shapeBuilder).
	pageShapes *strings.Builder
	// flow is set while the conversion writes a paragraph of the main
	// document out of a table and a frame.
	flow bool
	// inCell is set while the conversion writes the paragraphs of a cell
	// of a table, and cellShapes once it writes a shape that the cell
	// places (cellPlaced).
	inCell, cellShapes bool
	// notes holds the ranges of the text of the footnotes and of the
	// endnotes by the characters of their references, once read.
	notes []map[uint32][2]uint32
	// mark is the HTML of the number of the note that the conversion
	// writes, and inline is set while it writes a footnote, whose
	// paragraphs are in a paragraph. endnotes holds the HTML of the
	// endnotes, and endnoteCount their number.
	mark   string
	inline bool
	// pictureLine is set while it writes a paragraph whose only content is
	// pictures in the line.
	pictureLine bool
	// tabLine is set while it writes a paragraph whose only text is tabs,
	// in lines of a multiple of a single line (tabLine).
	tabLine bool
	// spacing is the spacing of the lines of the paragraph that it
	// writes.
	spacing lineSpacing
	// addSpacing is set when Word adds the spacing after a paragraph and
	// the spacing before the next one (addsSpacing).
	addSpacing bool
	// joinBorder is set, for the start and for the end, while it writes a
	// run whose border joins the border of the run before or after it.
	joinBorder   [2]bool
	endnotes     strings.Builder
	endnoteCount int
	// drawing holds the shapes and the pictures of Office Drawing, once
	// read, spas their FSPAs by the characters of their anchors, and txbxs
	// the ranges of the text of the text boxes by the ids of their shapes,
	// for the main document and for the headers.
	drawing *drawing
	spas    [2]map[uint32][]byte
	txbxs   [2]map[uint32][2]uint32
	// fontDB holds the fonts of the program, once read, and hasFonts
	// holds whether the program has each font, by the lower case name.
	fontDB   *svg.FontDatabase
	hasFonts map[string]bool
}

// newParser reads the piece table, the formatted disk pages, the styles and
// the fonts of the document.
func newParser(s *streams, cfg ivy.Config) (*parser, error) {
	lim := cfg.Limits
	p := &parser{s: s, cfg: cfg, lim: lim, pictures: map[uint32]*picture{}}
	p.addSpacing = p.addsSpacing()
	if s.word6 {
		return p, p.readWord6()
	}
	if err := p.readClx(); err != nil {
		return nil, err
	}
	var err error
	if p.chpx, err = p.readFkps(fcPlcfBteChpx, false); err != nil {
		return nil, err
	}
	if p.papx, err = p.readFkps(fcPlcfBtePapx, true); err != nil {
		return nil, err
	}
	p.styles = parseStyles(s.part(fcStshf), lim.MaxObjects)
	p.fonts = parseFonts(s.part(fcSttbfFfn), lim.MaxObjects)
	p.lists = p.readLists()
	// a compressed piece holds the characters of code page 1252 (MS-DOC
	// 2.4.1)
	var all [256]byte
	for i := range all {
		all[i] = byte(i)
	}
	p.setCodePage(all[:], "windows-1252")
	return p, nil
}

// setCodePage maps each byte of a compressed piece to its character in the
// code page label. all holds the 256 bytes.
func (p *parser) setCodePage(all []byte, label string) {
	if isDBCS(label) {
		// the pairs decode one by one (pair). A byte that is not in a
		// pair, such as a lead byte without a valid second byte, is in
		// windows-1252: Word 6 for Chinese keeps the text of a font of
		// Latin in one byte for each character
		p.dbcs, p.pairs = label, map[uint16]rune{}
		western, _ := charset.Decode(all, "windows-1252")
		w := []rune(western)
		for i, b := range all {
			if i >= len(p.ansi) || i >= len(w) {
				break
			}
			p.ansi[i] = w[i]
			if isLead(label, b) {
				continue
			}
			if text, ok := charset.Decode([]byte{b}, label); ok {
				if r := []rune(text); len(r) == 1 && r[0] != 0xFFFD {
					p.ansi[i] = r[0]
				}
			}
		}
		return
	}
	text, ok := charset.Decode(all, label)
	if !ok {
		text, _ = charset.Decode(all, "windows-1252")
	}
	i := 0
	for _, r := range text {
		if i < len(p.ansi) {
			p.ansi[i] = r
		}
		i++
	}
}

// readWord6 reads the pieces of a document of Word 6 or Word 95. A
// document that Word did not save fast has no piece table, and its text is
// one piece from fcMin. Each character has one byte, or two bytes of
// UTF-16 when the FIB has fExtChar, as in a document of Word 95 for East
// Asia (poi/doc/bug51944.doc).
func (p *parser) readWord6() error {
	wide := p.s.fib.flags&flagExtChar != 0
	var all [256]byte
	for i := range all {
		all[i] = byte(i)
	}
	p.setCodePage(all[:], msole.CodePageLabel(p.s.codePage))
	p.readWord6Properties()
	if p.s.fib.flags&flagComplex == 0 {
		if p.s.fcMac < p.s.fcMin {
			return fmt.Errorf("word 6 document with the text from %d to %d: %w", p.s.fcMin, p.s.fcMac, ivy.ErrFormat)
		}
		// the text holds every part, from the main document to the text
		// boxes of the headers
		_, all := p.s.fib.partRange(partHeaderTextboxes)
		size := p.s.fcMac - p.s.fcMin
		if wide {
			size /= 2
		}
		p.pieces = []piece{{cpEnd: min(all, size), fc: p.s.fcMin, compressed: !wide}}
		return nil
	}
	if err := p.readClx(); err != nil {
		return err
	}
	for i := range p.pieces {
		pc := &p.pieces[i]
		// a piece of Word 6 has the offset of its bytes, without flags,
		// and its modifiers have the codes of Word 6
		pc.compressed, pc.prm = !wide, 0
	}
	return nil
}

// readClx reads the CLX of the table stream: the property modifiers of the
// pieces, and the piece table (MS-DOC 2.9.38).
func (p *parser) readClx() error {
	clx := p.s.part(fcClx)
	if clx == nil {
		return fmt.Errorf("word document without a piece table: %w", ivy.ErrFormat)
	}
	for len(clx) > 0 && clx[0] == 0x01 {
		if len(clx) < 3 {
			return fmt.Errorf("damaged prc of the clx: %w", ivy.ErrFormat)
		}
		n := int(le.Uint16(clx[1:]))
		if 3+n > len(clx) {
			return fmt.Errorf("prc of %d bytes: %w", n, ivy.ErrFormat)
		}
		if len(p.grpprl) >= p.lim.MaxObjects {
			return fmt.Errorf("clx of more than %d prcs: %w", p.lim.MaxObjects, ivy.ErrLimit)
		}
		p.grpprl = append(p.grpprl, clx[3:3+n])
		clx = clx[3+n:]
	}
	if len(clx) < 5 || clx[0] != 0x02 {
		return fmt.Errorf("clx without a pcdt: %w", ivy.ErrFormat)
	}
	lcb := int(le.Uint32(clx[1:]))
	plc := clx[5:]
	if lcb < 4 || lcb > len(plc) {
		return fmt.Errorf("piece table of %d bytes: %w", lcb, ivy.ErrFormat)
	}
	plc = plc[:lcb]
	// n+1 character positions and n pieces of 8 bytes
	n := (lcb - 4) / 12
	if n > p.lim.MaxObjects {
		return fmt.Errorf("piece table of %d pieces: %w", n, ivy.ErrLimit)
	}
	p.pieces = make([]piece, 0, n)
	for i := range n {
		cpStart, cpEnd := le.Uint32(plc[4*i:]), le.Uint32(plc[4*i+4:])
		pcd := plc[4*(n+1)+8*i:]
		fc := le.Uint32(pcd[2:])
		pc := piece{cpStart: cpStart, cpEnd: cpEnd, prm: le.Uint16(pcd[6:])}
		switch {
		case p.s.word6:
			pc.fc = fc
		case fc&0x40000000 != 0:
			pc.compressed, pc.fc = true, (fc&0x3FFFFFFF)/2
		default:
			pc.fc = fc & 0x3FFFFFFF
		}
		if cpEnd <= cpStart {
			continue
		}
		p.pieces = append(p.pieces, pc)
	}
	return nil
}

// readFkps reads the formatted disk pages of the characters, or of the
// paragraphs, from the PlcBte at the pair i of the FIB (MS-DOC 2.8.25 and
// 2.8.26). Each page has 512 bytes in the stream WordDocument.
func (p *parser) readFkps(i int, para bool) ([]fkpRun, error) {
	plc := p.s.part(i)
	if n := (len(plc) - 4) / 8; n > p.lim.MaxObjects {
		return nil, fmt.Errorf("%d formatted disk pages: %w", n, ivy.ErrLimit)
	}
	return p.fkpRuns(plc, para, 4), nil
}

// fkpRuns reads the formatted disk pages of the PlcBte plc, whose page
// numbers have bteSize bytes: 4 in Word 97, and 2 in Word 6, whose pages
// of paragraphs have a BX of 7 bytes and a PAPX without the escape of a
// size of 0. It reads at most MaxObjects pages.
func (p *parser) fkpRuns(plc []byte, para bool, bteSize int) []fkpRun {
	if len(plc) < 4 {
		return nil
	}
	word6 := bteSize == 2
	bx := 13
	if word6 {
		bx = word6BxSize
	}
	n := min((len(plc)-4)/(4+bteSize), p.lim.MaxObjects)
	var runs []fkpRun
	word := p.s.word
	for k := range n {
		var pn uint32
		if word6 {
			pn = uint32(le.Uint16(plc[4*(n+1)+2*k:]))
		} else {
			pn = le.Uint32(plc[4*(n+1)+4*k:]) & 0x3FFFFF
		}
		off := int64(pn) * 512
		if off+512 > int64(len(word)) {
			continue
		}
		page := word[off : off+512]
		count := int(page[511])
		if para {
			// rgfc, then rgbx of 13 bytes each, or 7 in Word 6
			if 4*(count+1)+bx*count > 511 {
				continue
			}
			for j := range count {
				r := fkpRun{fcStart: le.Uint32(page[4*j:]), fcEnd: le.Uint32(page[4*j+4:]), istd: 0}
				bOff := 2 * int(page[4*(count+1)+bx*j])
				if bOff > 0 && bOff < 511 {
					cb := 2 * int(page[bOff])
					start := bOff + 1
					switch {
					case word6:
					case cb == 0 && bOff+1 < 511:
						cb = 2 * int(page[bOff+1])
						start = bOff + 2
					default:
						cb--
					}
					if cb >= 2 && start+cb <= 511 {
						r.istd = int(le.Uint16(page[start:]))
						r.grpprl = page[start+2 : start+cb]
					}
				}
				runs = append(runs, r)
			}
		} else {
			// rgfc, then rgb of one byte each
			if 4*(count+1)+count > 511 {
				continue
			}
			for j := range count {
				r := fkpRun{fcStart: le.Uint32(page[4*j:]), fcEnd: le.Uint32(page[4*j+4:])}
				bOff := 2 * int(page[4*(count+1)+j])
				if bOff > 0 && bOff < 511 {
					cb := int(page[bOff])
					if bOff+1+cb <= 511 {
						r.grpprl = page[bOff+1 : bOff+1+cb]
					}
				}
				runs = append(runs, r)
			}
		}
		if len(runs) > p.lim.MaxObjects {
			break
		}
	}
	slices.SortStableFunc(runs, func(a, b fkpRun) int {
		switch {
		case a.fcStart < b.fcStart:
			return -1
		case a.fcStart > b.fcStart:
			return 1
		}
		return 0
	})
	return runs
}

// find returns the run of runs that holds the byte fc, or nil.
func find(runs []fkpRun, fc uint32) *fkpRun {
	i := sort.Search(len(runs), func(i int) bool { return runs[i].fcStart > fc })
	if i == 0 {
		return nil
	}
	r := &runs[i-1]
	if fc >= r.fcEnd {
		return nil
	}
	return r
}

// pieceGrpprl returns the property modifiers of the Prm of a piece (MS-DOC
// 2.2.6.4). A Prm of one modifier is not read, as only fast saves write it.
func (p *parser) pieceGrpprl(prm uint16) []byte {
	if prm&1 == 0 {
		return nil
	}
	i := int(prm >> 1)
	if i >= len(p.grpprl) {
		return nil
	}
	return p.grpprl[i]
}

// paraProps returns the properties of the paragraph whose mark is the byte
// fc, with the modifiers of its piece.
func (p *parser) paraProps(fc uint32, pieceMods []byte) pap {
	r := find(p.papx, fc)
	istd := 0
	var grpprl []byte
	if r != nil {
		istd, grpprl = r.istd, r.grpprl
	}
	var style pap
	if st := p.styles.resolve(istd, p.lim.MaxDepth); st != nil && st.stk == stkParagraph {
		style = st.pap
	}
	// the properties of a row come from its mark, not from a style
	style.istd, style.tap = istd, nil
	pp := style
	direct := func(pp *pap) {
		for s := range sprmsOf(p.s.word6, grpprl) {
			if s.op == sprmPHugePapx {
				// the modifiers that do not fit in the page are in the
				// stream Data, with their size in 2 bytes (MS-DOC 2.9.103)
				fc := int64(uint32(s.value()))
				data := p.s.data
				if fc >= 0 && fc+2 <= int64(len(data)) {
					n := int64(le.Uint16(data[fc:]))
					for h := range sprms(data[fc+2 : min(fc+2+n, int64(len(data)))]) {
						applyPap(pp, h)
					}
				}
				continue
			}
			applyPap(pp, s)
		}
		for s := range sprmsOf(p.s.word6, pieceMods) {
			applyPap(pp, s)
		}
	}
	direct(&pp)
	// the level of a list gives its indents and its tab stops to its
	// paragraphs, after the style and before the paragraph
	if lvl := p.level(pp.ilfo, pp.ilvl); lvl != nil && len(lvl.papx) > 0 {
		pp = style
		for s := range sprms(lvl.papx) {
			if s.op != sprmPIlfo && s.op != sprmPIlvl && !isTableSprm(s.op) {
				applyPap(&pp, s)
			}
		}
		direct(&pp)
	}
	return pp
}

// charProps returns the properties of the characters of the run r of the
// formatted disk pages, which can be nil, in a paragraph of the style istd,
// with the modifiers of their piece.
func (p *parser) charProps(r *fkpRun, istd int, pieceMods []byte) chp {
	base := p.styles.defaultChp()
	if st := p.styles.resolve(istd, p.lim.MaxDepth); st != nil && st.stk == stkParagraph {
		base = st.chp
	}
	var grpprl []byte
	if r != nil {
		grpprl = r.grpprl
	}
	// a character style comes before the other modifiers
	for s := range sprmsOf(p.s.word6, grpprl) {
		if s.op != sprmCIstd {
			continue
		}
		if st := p.styles.resolve(int(uint16(s.value())), p.lim.MaxDepth); st != nil && st.stk == stkCharacter {
			cs := base
			for m := range sprmsOf(p.s.word6, st.chpx) {
				applyChp(&cs, m, &base)
			}
			base = cs
		}
	}
	c := base
	for s := range sprmsOf(p.s.word6, grpprl) {
		applyChp(&c, s, &base)
	}
	for s := range sprmsOf(p.s.word6, pieceMods) {
		applyChp(&c, s, &base)
	}
	return c
}

// char is a character of the main document and the byte of the stream
// WordDocument that holds it.
type char struct {
	r     rune
	cp    uint32
	fc    uint32
	piece int
}

// chars iterates over the characters of the document from the character
// position from to the position to, in the order of the pieces. The pieces
// of a valid document do not overlap, so the document has fewer characters
// than the stream WordDocument has bytes. The iteration stops there, so
// that pieces that repeat the same bytes cannot make it long.
func (p *parser) chars(from, to uint32) iter.Seq[char] {
	return func(yield func(char) bool) {
		p.charsIn(from, to, yield)
	}
}

// charsIn is the iteration of chars.
func (p *parser) charsIn(from, limit uint32, yield func(char) bool) {
	word := p.s.word
	budget := len(word)
	for i, pc := range p.pieces {
		if pc.cpStart >= limit {
			return
		}
		if pc.cpEnd <= from {
			continue
		}
		end := min(pc.cpEnd, limit)
		for cp := max(pc.cpStart, from); cp < end; cp++ {
			if budget--; budget < 0 {
				return
			}
			k := cp - pc.cpStart
			var c char
			c.piece, c.cp = i, cp
			if pc.compressed {
				c.fc = pc.fc + k
				if uint64(c.fc) >= uint64(len(word)) {
					break
				}
				c.r = p.ansi[word[c.fc]]
				if p.dbcs != "" && cp+1 < end && uint64(c.fc)+1 < uint64(len(word)) {
					if r, ok := p.pair(word[c.fc], word[c.fc+1]); ok {
						// a character of two bytes takes two positions, as
						// in Word 6 for Chinese, Japanese and Korean
						c.r = r
						if !yield(c) {
							return
						}
						cp++
						continue
					}
				}
			} else {
				c.fc = pc.fc + 2*k
				if uint64(c.fc)+2 > uint64(len(word)) {
					break
				}
				c.r = rune(le.Uint16(word[c.fc:]))
				if p.s.word6 && p.s.fib.flags&flagExtChar != 0 {
					c.r = p.wideRune(le.Uint16(word[c.fc:]))
				} else if c.r >= 0xD800 && c.r < 0xDC00 && uint64(c.fc)+4 <= uint64(len(word)) {
					lo := rune(le.Uint16(word[c.fc+2:]))
					if lo >= 0xDC00 && lo < 0xE000 && cp+1 < end {
						c.r = 0x10000 + (c.r-0xD800)<<10 + (lo - 0xDC00)
						if !yield(c) {
							return
						}
						cp++
						continue
					}
				}
			}
			if !yield(c) {
				return
			}
		}
	}
}

// paragraphs reads the text of the main document into paragraphs.
func (p *parser) paragraphs(ctx context.Context) ([]paragraph, error) {
	return p.paragraphsIn(ctx, 0, p.s.fib.ccpText)
}

// paragraphsIn reads the text from the character position from to the
// position to into paragraphs. It drops the codes of the fields and keeps
// their results, and drops the hidden and the deleted text. The result of
// the field PAGE or NUMPAGES becomes a character that the layout replaces
// with the number.
func (p *parser) paragraphsIn(ctx context.Context, from, to uint32) ([]paragraph, error) {
	var (
		paras   []paragraph
		cur     paragraph
		text    strings.Builder
		runChp  chp
		haveRun bool
		fields  []*field
		pending []char
		total   int
		secs    = p.sections()
		errAt   error
	)
	mainEnd := p.s.fib.ccpText
	hdrStart, hdrEnd := p.s.fib.partRange(partHeaders)
	flushRun := func() {
		if haveRun && text.Len() > 0 {
			cur.runs = append(cur.runs, run{text: text.String(), chp: runChp})
		}
		text.Reset()
		haveRun = false
	}
	hidden := func() bool {
		for _, f := range fields {
			if f.code || f.skip {
				return true
			}
		}
		return false
	}
	// pageField adds the character of the number of the page for the field
	// f, if it is PAGE or NUMPAGES, at the character c. For the field
	// FILENAME in a header or a footer, it adds the characters of the file
	// name of ivy.Config, which Word prints there in place of the result
	// that the file keeps. Word keeps the result of the field in the body
	// (poi/doc/bug44431.doc, D117).
	pageField := func(f *field, c char) bool {
		code := strings.Fields(strings.ToUpper(f.instr.String()))
		if len(code) == 0 {
			return false
		}
		switch code[0] {
		case "FILENAME":
			if p.cfg.Name == "" || c.cp < hdrStart || c.cp >= hdrEnd {
				return false
			}
			if !hidden() {
				for _, r := range fieldCase(f.instr.String(), wordFileName(p.cfg.Name)) {
					c.r = r
					pending = append(pending, c)
				}
			}
			return true
		case "PAGE":
			c.r = runePage
		case "NUMPAGES", "SECTIONPAGES":
			c.r = runePages
		case "FORMCHECKBOX":
			checked, ok := p.checkBox(f.data)
			if !ok {
				return false
			}
			c.r = runeBox
			if checked {
				c.r = runeBoxChecked
			}
		default:
			return false
		}
		if !hidden() {
			pending = append(pending, c)
		}
		return true
	}
	// writePara ends the paragraph of the characters chars at the mark
	// mark, with the properties pp of the paragraph and mc of the mark.
	writePara := func(mark char, pp pap, mc chp, chars []char) {
		cur.pap, cur.cp, cur.mark = pp, mark.cp, mc
		// the properties of the characters wait for those of the paragraph,
		// which come at its end
		// the characters of one run of one piece share their properties
		var (
			lastRun   *fkpRun
			lastPiece = -1
			cp        chp
		)
		for _, c := range chars {
			if r := find(p.chpx, c.fc); r != lastRun || c.piece != lastPiece || lastPiece < 0 {
				cp = p.charProps(r, cur.pap.istd, p.pieceGrpprl(p.pieces[c.piece].prm))
				lastRun, lastPiece = r, c.piece
			}
			if cp.hidden || cp.deleted {
				continue
			}
			if c.r == 0x08 && cp.special {
				// the anchor of a shape of Office Drawing
				if c.cp < mainEnd || c.cp >= hdrStart && c.cp < hdrEnd {
					d, err := p.drawnAt(ctx, c.cp, c.cp >= mainEnd)
					if err != nil {
						errAt = err
					}
					if d != nil {
						flushRun()
						cur.runs = append(cur.runs, run{chp: cp, drawn: d})
					}
				}
				continue
			}
			if c.r == 0x02 && cp.special {
				// the reference of a footnote or of an endnote, or the
				// number of a note at the start of its text
				flushRun()
				if c.cp >= mainEnd {
					cur.runs = append(cur.runs, run{chp: cp, noteMark: true})
					continue
				}
				n, err := p.readNote(ctx, c.cp)
				if err != nil {
					errAt = err
				}
				if n != nil {
					cur.runs = append(cur.runs, run{chp: cp, note: n})
				}
				continue
			}
			if c.r == 0x01 && cp.special {
				// a picture of the stream Data
				if pic := p.picture(ctx, cp); pic != nil {
					flushRun()
					cur.runs = append(cur.runs, run{chp: cp, pic: pic})
				}
				continue
			}
			rc, r := cp, c.r
			if cp.symbol && (cp.special || c.r == '(') {
				// a symbol that the character stands for, which the font
				// of sprmCSymbol draws. The character of a symbol is "(",
				// and Word draws the symbol also when its fSpec is not set
				// (poi/doc/53379.doc)
				rc.ftc, r = cp.symbolFtc, p.symbolChar(cp.symbolFtc, cp.symbolCode)
			}
			s, ok := visible(r)
			if !ok {
				continue
			}
			if !haveRun || rc != runChp {
				flushRun()
				runChp, haveRun = rc, true
			}
			text.WriteString(s)
		}
		flushRun()
		cur.end = byte(mark.r)
		if (mc.hidden || mc.deleted) && len(cur.runs) == 0 && !cellMark(mark, pp) {
			// a paragraph whose mark Word hides or deletes and that shows
			// nothing takes no line. Its breaks go to the next paragraph
			cur = paragraph{pageBreak: cur.pageBreak, columnBreak: cur.columnBreak}
			return
		}
		paras = append(paras, cur)
		cur = paragraph{}
	}
	// held is set while the paragraph of the first heldN characters of
	// pending waits for the next paragraph, because its mark heldMark is
	// deleted. Word joins such a paragraph to the next one, which gives
	// the properties of the paragraph and the style of the characters
	// (poi/doc/53446.doc). It does not join a paragraph to a table, or a
	// cell to the text after its table. A paragraph whose mark is hidden
	// keeps the style of its characters, and takes no line when it shows
	// nothing (poi/doc/53379.doc). When a deleted table is between the
	// paragraph and the next one, crossed is set. Word then gives the
	// paragraph the properties of the next one, and the next one keeps a
	// line of its own (page 8 of poi/doc/53446.doc).
	var (
		held     bool
		crossed  bool
		heldN    int
		heldMark char
		heldPap  pap
		heldChp  chp
	)
	writeHeld := func() {
		if held {
			writePara(heldMark, heldPap, heldChp, pending[:heldN])
			pending = append(pending[:0], pending[heldN:]...)
			held = false
		}
	}
	endPara := func(mark char) {
		mods := p.pieceGrpprl(p.pieces[mark.piece].prm)
		pp := p.paraProps(mark.fc, mods)
		mc := p.charProps(find(p.chpx, mark.fc), pp.istd, mods)
		cell := cellMark(mark, pp)
		switch {
		case cell && mc.deleted:
			// a cell or a row that Word deletes with its row, so that its
			// text joins the paragraph after the row
			crossed = crossed || held
			return
		case !cell && mc.deleted:
			// a paragraph of another table level, such as one in a row
			// that Word deletes, joins the paragraph that waits
			if !held || tableLevel(heldPap) == tableLevel(pp) {
				held, crossed, heldN, heldMark, heldPap, heldChp = true, false, len(pending), mark, pp, mc
			} else {
				crossed = true
			}
			return
		}
		if held && tableLevel(heldPap) != tableLevel(pp) {
			writeHeld()
		}
		if held && crossed {
			writePara(mark, pp, mc, pending[:heldN])
			pending = append(pending[:0], pending[heldN:]...)
		}
		held, crossed = false, false
		writePara(mark, pp, mc, pending)
		pending = pending[:0]
	}
	for c := range p.chars(from, to) {
		total++
		if total%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("reading word document: %w", err)
			}
		}
		switch c.r {
		case 0x13:
			if len(fields) < p.lim.MaxDepth {
				fields = append(fields, &field{code: true})
			}
			continue
		case 0x14:
			if len(fields) > 0 {
				f := fields[len(fields)-1]
				if f.code {
					f.code = false
					f.skip = pageField(f, c)
				}
			}
			continue
		case 0x15:
			if len(fields) > 0 {
				f := fields[len(fields)-1]
				fields = fields[:len(fields)-1]
				if f.code {
					// a field without a result
					pageField(f, c)
				}
			}
			continue
		case 0x0D, 0x07:
			endPara(c)
			if errAt != nil {
				return nil, errAt
			}
			if len(paras) > p.lim.MaxObjects {
				return nil, fmt.Errorf("more than %d paragraphs: %w", p.lim.MaxObjects, ivy.ErrLimit)
			}
			continue
		case 0x0C:
			if hidden() {
				continue
			}
			// a page break ends the text before it, and the text after it
			// starts on a new page. A section break does the same, unless
			// the next section is continuous
			switch {
			case len(pending) > 0:
				mark := c
				mark.r = 0x0D
				endPara(mark)
			case secs.starts(c.cp) && secs.continuous(c.cp+1):
				// a section that holds only its break, before a
				// continuous section, takes a line, as Word draws it
				// (poi/doc/bug47958.doc). The line goes to the next
				// section, whose page Word goes on with (firstPages). A
				// break alone in its paragraph at the end of a section of
				// text takes no line, as in
				// libreoffice/doc/tdf166503-do-not-use-html-paragraph-auto-spacing.doc
				mark := c
				mark.r = 0x0D
				mark.cp++
				endPara(mark)
			case secs.starts(c.cp) && secs.starts(c.cp+1):
				// a section that holds only its break, before a section
				// on a new page, takes a page of its own with an empty
				// line, as the first page of libreoffice/doc/tdf112118.doc
				// shows the borders of its section in Word
				mark := c
				mark.r = 0x0D
				endPara(mark)
			}
			if !secs.continuous(c.cp + 1) {
				cur.pageBreak = true
			}
			continue
		case 0x0E:
			if hidden() {
				continue
			}
			// a column break ends the text before it too, and the text
			// after it starts in the next column
			if len(pending) > 0 {
				mark := c
				mark.r = 0x0D
				endPara(mark)
			}
			cur.columnBreak = true
			continue
		}
		if len(fields) > 0 {
			if f := fields[len(fields)-1]; f.code {
				if c.r == 0x01 && f.data == 0 {
					// the FFData of a form field
					if cp := p.charProps(find(p.chpx, c.fc), 0, p.pieceGrpprl(p.pieces[c.piece].prm)); cp.data {
						f.data = cp.picLocation + 1
					}
				}
				if f.instr.Len() < 256 {
					f.instr.WriteRune(c.r)
				}
				continue
			}
		}
		if hidden() {
			continue
		}
		pending = append(pending, c)
	}
	if len(pending) > 0 && (!held || len(pending) > heldN) {
		last := pending[len(pending)-1]
		last.r = 0x0D
		endPara(last)
	}
	writeHeld()
	if errAt != nil {
		return nil, errAt
	}
	return paras, nil
}

// cellMark reports whether the mark of a paragraph with the properties pp
// ends a cell or a row of a table.
func cellMark(mark char, pp pap) bool {
	return mark.r == 0x07 || pp.ttp || pp.innerCell || pp.innerTtp
}

// tableLevel returns the depth of the table of a paragraph with the
// properties pp, or 0 for a paragraph outside a table.
func tableLevel(pp pap) int {
	if !pp.inTable {
		return 0
	}
	return max(pp.itap, 1)
}

// visible returns the text of the character r in a paragraph, or false for
// a character that has no text, such as the anchor of a picture.
func visible(r rune) (string, bool) {
	switch r {
	case 0x0B, '\n':
		return "\n", true
	case 0x09:
		return "\t", true
	case 0x1E:
		return "\u2011", true
	case 0x1F:
		return "\u00AD", true
	}
	if r < 0x20 || r == 0xFFFE || r == 0xFFFF || !utf8.ValidRune(r) {
		return "", false
	}
	return string(r), true
}

// checkBox reads the FFData of a check box at data-1 in the stream Data,
// after the header of a NilPICFAndBinData (MS-DOC 2.9.75, 2.9.169). It
// reports whether the box is checked, and false for a field that is not a
// check box or whose FFData is missing.
func (p *parser) checkBox(data uint32) (checked, ok bool) {
	d := p.s.data
	if data == 0 || p.s.word6 || uint64(data)-1+6 > uint64(len(d)) {
		return false, false
	}
	off := int(data - 1)
	lcb, cbHeader := int(le.Uint32(d[off:])), int(le.Uint16(d[off+4:]))
	ff := off + cbHeader
	if cbHeader != 0x44 || lcb < cbHeader+12 || off+lcb > len(d) || le.Uint32(d[ff:]) != 0xFFFFFFFF {
		return false, false
	}
	bits := le.Uint16(d[ff+4:])
	if bits&3 != 1 {
		return false, false
	}
	switch res := bits >> 2 & 0x1F; res {
	case 0, 1:
		return res == 1, true
	}
	// iRes 25 takes the default state, wDef, after the name of the field
	name := ff + 10
	if name+2 > off+lcb {
		return false, true
	}
	def := name + 2 + 2*int(le.Uint16(d[name:])) + 2
	if def+2 > off+lcb {
		return false, true
	}
	return le.Uint16(d[def:]) == 1, true
}

// isDBCS reports whether the code page of the label has characters of two
// bytes.
func isDBCS(label string) bool {
	switch label {
	case "big5", "gbk", "shift_jis", "euc-kr":
		return true
	}
	return false
}

// isLead reports whether b starts a character of two bytes in the code page
// of the label. Big5 takes the lead bytes of standard Big5, and not those of
// its extensions, which are characters of windows-1252 in a text of Latin.
func isLead(label string, b byte) bool {
	switch label {
	case "shift_jis":
		return b >= 0x81 && b <= 0x9F || b >= 0xE0 && b <= 0xFC
	case "big5":
		return b >= 0xA1 && b <= 0xF9
	}
	return b >= 0x81 && b <= 0xFE
}

// isTrail reports whether b ends a character of two bytes in the code page
// of the label.
func isTrail(label string, b byte) bool {
	switch label {
	case "shift_jis":
		return b >= 0x40 && b <= 0xFC && b != 0x7F
	case "big5":
		return b >= 0x40 && b <= 0x7E || b >= 0xA1 && b <= 0xFE
	}
	return b >= 0x40 && b <= 0xFE && b != 0x7F
}

// wideRune returns the character of a unit of two bytes of the text of a
// document of Word 95 with fExtChar. Its low byte is a character of the
// code page, and its high byte is 0, the lead byte of a pair of the code
// page, or a value that Word left in it, such as 0x10 before the right
// quote 0x92 of windows-1252 (poi/doc/bug51944.doc).
func (p *parser) wideRune(u uint16) rune {
	hi, lo := byte(u>>8), byte(u)
	if hi != 0 && p.dbcs != "" {
		if r, ok := p.pair(hi, lo); ok {
			return r
		}
	}
	return p.ansi[lo]
}

// pair returns the character of the bytes b1 and b2 in the code page of
// two bytes of the document, and false when they are not a character of
// it.
func (p *parser) pair(b1, b2 byte) (rune, bool) {
	if !isLead(p.dbcs, b1) || !isTrail(p.dbcs, b2) {
		return 0, false
	}
	k := uint16(b1)<<8 | uint16(b2)
	if r, ok := p.pairs[k]; ok {
		return r, r != 0xFFFD
	}
	r := rune(0xFFFD)
	if text, ok := charset.Decode([]byte{b1, b2}, p.dbcs); ok {
		if rs := []rune(text); len(rs) == 1 {
			r = rs[0]
		}
	}
	p.pairs[k] = r
	return r, r != 0xFFFD
}

// wordFileName returns the file name name as the field FILENAME of Word
// prints it in a header or a footer: without its extension, as Word prints
// it on Windows, which hides the extensions of the known types by default
// (poi/doc/floating-pictures.doc, D117).
func wordFileName(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}

// fieldCase returns s in the case of the switch \* Upper or \* Lower of
// the field instruction instr.
func fieldCase(instr, s string) string {
	f := strings.Fields(instr)
	for i := 0; i+1 < len(f); i++ {
		if f[i] != `\*` {
			continue
		}
		switch strings.ToLower(f[i+1]) {
		case "upper":
			return strings.ToUpper(s)
		case "lower":
			return strings.ToLower(s)
		}
	}
	return s
}
