package msdoc

import (
	"iter"

	ivyfont "github.com/xo/ivy/internal/font"
)

// This file reads the properties of the characters, the paragraphs and the
// tables of a document of Word 6 or Word 95. Their modifiers have codes of
// one byte, which the iteration gives with the codes and the operands of
// Word 97, and their formatted disk pages and their style sheet differ a
// little from those of Word 97.

// The pairs of offsets and sizes of the FIB of Word 6 that the package
// reads, at their offsets in the FIB.
const (
	word6Stshf        = 0x60
	word6PlcfBteChpx  = 0xB8
	word6PlcfBtePapx  = 0xC0
	word6SttbfFfn     = 0xD0
	word6BxSize       = 7
	word6StdBaseSize  = 8
	word6SprmVariable = -1
	word6SprmTable    = -2
	// word6SprmCSymbol is sprmCSymbol of Word 6. Its operand is its size,
	// 3, then the index of the font in 2 bytes and the character in 1
	// byte, where the CSymbolOperand of Word 97 has the character in 2
	// bytes. Sprm 73 before it is sprmCChse, of 3 bytes.
	word6SprmCSymbol = 74
	// word6SprmCPicLocation is sprmCPicLocation of Word 6, whose operand
	// starts with its size, 4, before the offset of the picture.
	word6SprmCPicLocation = 68
	// The modifiers of the paragraphs and the tables of Word 6 whose
	// operands hold borders of 2 bytes, where those of Word 97 hold a Brc80
	// of 4 bytes: the borders of a paragraph from sprmPBrcTop to
	// sprmPBrcBar, and those of the tables, whose cells have a TC of 10
	// bytes, where a TC80 has 20 bytes.
	word6SprmPBrcTop       = 38
	word6SprmPBrcBar       = 43
	word6SprmTTableBorders = 187
	word6SprmTDefTable     = 190
	word6SprmTSetBrc       = 193
	word6TcSize            = 10
	tc80Size               = 20
)

// word6Sprms97 maps the codes of the modifiers of Word 6 that the package
// reads to the codes of Word 97.
var word6Sprms97 = map[byte]uint16{
	2: sprmPIstd, 5: sprmPJc, 7: sprmPFKeep, 8: sprmPFKeepFollow, 9: sprmPFPageBreak, 14: sprmPFNoLineNumb,
	15: sprmPChgTabsPapx, 16: sprmPDxaRight, 17: sprmPDxaLeft,
	19: sprmPDxaLeft1, 20: sprmPDyaLine, 21: sprmPDyaBefore, 22: sprmPDyaAfter, 23: sprmPChgTabs,
	24: sprmPFInTable, 25: sprmPFTtp, 26: sprmPDxaAbs, 27: sprmPDyaAbs, 28: sprmPDxaWidth, 29: sprmPPc,
	37: sprmPWr, word6SprmPBrcTop: sprmPBrcTop80, 39: sprmPBrcLeft80, 40: sprmPBrcBottom80, 41: sprmPBrcRight80,
	42: sprmPBrcBetween80, word6SprmPBrcBar: sprmPBrcBar80, 47: sprmPShd80, 48: sprmPDyaFromText, 49: sprmPDxaFromText, 51: sprmPFWidowCtl,
	182: sprmTJc, 184: sprmTDxaGapHalf, 185: sprmTFCantSplit, 186: sprmTTableHeader, word6SprmTTableBorders: sprmTTableBorders80,
	189: sprmTDyaRowHeight, word6SprmTDefTable: sprmTDefTable, 191: sprmTDefTableShd80, word6SprmTSetBrc: sprmTSetBrc80,
	word6SprmCPicLocation: sprmCPicLocation, 71: sprmCFData, word6SprmCSymbol: sprmCSymbol, 80: sprmCIstd, 85: sprmCFBold, 86: sprmCFItalic, 87: sprmCFStrike,
	90: sprmCFSmallCaps, 91: sprmCFCaps, 92: sprmCFVanish, 93: sprmCRgFtc0, 94: sprmCKul,
	96: sprmCDxaSpace, 98: sprmCIco, 99: sprmCHps, 101: sprmCHpsPos, 104: sprmCIss, 117: sprmCFSpec,
}

// word6SprmSizes holds the sizes of the operands of the modifiers of the
// paragraphs, the characters, the pictures and the tables of Word 6:
// a size, 0 for no operand, word6SprmVariable for a size in the first
// byte, and word6SprmTable for a size in the first 2 bytes. A code that is
// not in the table stops the iteration, as its size is not known.
var word6SprmSizes = map[byte]int{
	2: 2, 3: word6SprmVariable, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 1, 10: 1, 11: 1,
	12: word6SprmVariable, 13: 1, 14: 1, 15: word6SprmVariable, 16: 2, 17: 2, 18: 2,
	19: 2, 20: 4, 21: 2, 22: 2, 23: word6SprmVariable, 24: 1, 25: 1, 26: 2, 27: 2,
	28: 2, 29: 1, 30: 2, 31: 2, 32: 2, 33: 2, 34: 2, 35: 2, 36: 2, 37: 1, 38: 2,
	39: 2, 40: 2, 41: 2, 42: 2, 43: 2, 44: 1, 45: 2, 46: 2, 47: 2, 48: 2, 49: 2,
	50: 1, 51: 1, 52: word6SprmVariable,
	65: 1, 66: 1, 67: 1, 68: word6SprmVariable, 69: 2, 70: 4, 71: 1, 72: 2, 73: 3,
	74: word6SprmVariable, 75: 1, 80: 2, 81: word6SprmVariable, 82: 0, 83: 0, 85: 1,
	86: 1, 87: 1, 88: 1, 89: 1, 90: 1, 91: 1, 92: 1, 93: 2, 94: 1, 95: 3, 96: 2,
	97: 2, 98: 1, 99: 2, 100: 1, 101: 2, 102: 1, 103: word6SprmVariable, 104: 1,
	105: word6SprmVariable, 106: word6SprmVariable, 107: 2,
	108: word6SprmVariable, 109: 2, 110: 2, 117: 1, 118: 1,
	119: 1, 120: word6SprmVariable, 121: 2, 122: 2, 123: 2, 124: 2,
	182: 2, 183: 2, 184: 2, 185: 1, 186: 1, 187: 12, 188: word6SprmVariable, 189: 2,
	190: word6SprmTable, 191: word6SprmVariable, 192: 4, 193: 5, 194: 4, 195: 2,
	196: 4, 197: 2, 198: 2, 199: 5, 200: 4,
}

// word6Sprms iterates over the modifiers of the paragraphs and of the
// characters of Word 6 or Word 95 in grpprl, with the codes of Word 97. It
// gives a modifier that the package does not read with the code 0.
func word6Sprms(grpprl []byte) iter.Seq[sprm] {
	return func(yield func(sprm) bool) {
		for len(grpprl) >= 1 {
			code := grpprl[0]
			rest := grpprl[1:]
			n, ok := word6SprmSizes[code]
			if !ok {
				return
			}
			switch n {
			case word6SprmVariable:
				if len(rest) < 1 {
					return
				}
				n = 1 + int(rest[0])
			case word6SprmTable:
				if len(rest) < 2 {
					return
				}
				n = int(le.Uint16(rest)) + 1
			}
			if n > len(rest) {
				return
			}
			s := sprm{op: word6Sprms97[code], operand: rest[:n]}
			switch code {
			case word6SprmCSymbol:
				s.operand = nil
				if n == 4 {
					s.operand = []byte{rest[1], rest[2], rest[3], 0}
				}
			case word6SprmCPicLocation:
				s.operand = nil
				if n == 5 {
					s.operand = rest[1:5]
				}
			case word6SprmPBrcTop, word6SprmPBrcTop + 1, word6SprmPBrcTop + 2, word6SprmPBrcTop + 3,
				word6SprmPBrcTop + 4, word6SprmPBrcBar:
				s.operand = word6Brc80(rest)
			case word6SprmTTableBorders:
				// six borders, after the size of the operand of Word 97
				s.operand = []byte{24}
				for k := range 6 {
					s.operand = append(s.operand, word6Brc80(rest[2*k:])...)
				}
			case word6SprmTDefTable:
				s.operand = word6DefTable(rest[:n])
			case word6SprmTSetBrc:
				// the first cell, the cell after the last, the sides and
				// the border
				s.operand = append([]byte{7, rest[0], rest[1], rest[2]}, word6Brc80(rest[3:])...)
			}
			if !yield(s) {
				return
			}
			grpprl = rest[n:]
		}
	}
}

// word6Brc80 returns the Brc80 of 4 bytes of the border of 2 bytes of Word
// 6 at the start of b: the width of a line in units of 0.75 point in its
// 3 low bits, the type in the next 2, a shadow bit, the color, an Ico, in
// the next 5, and the distance from the text in points in the high 5. A
// width of 6 or 7 is a dotted or a dashed line of the smallest width.
func word6Brc80(b []byte) []byte {
	if len(b) < 2 {
		return make([]byte, 4)
	}
	v := le.Uint16(b)
	if v == 0 {
		return make([]byte, 4)
	}
	if v == 0xFFFF {
		return []byte{0xFF, 0xFF, 0xFF, 0xFF}
	}
	width, typ := byte(v&7)*6, byte(v>>3&3)
	switch v & 7 {
	case 6, 7:
		width, typ = 6, byte(v&7)
	}
	if typ == 0 {
		return make([]byte, 4)
	}
	return []byte{width, typ, byte(v >> 6 & 0x1F), byte(v>>11&0x1F) | byte(v>>5&1)<<5}
}

// word6DefTable returns the operand of sprmTDefTable of Word 97 for the
// operand b of sprmTDefTable of Word 6: its size in 2 bytes, the number of
// the cells, their n+1 edges, and a TC80 for each TC of 10 bytes of Word
// 6, whose four borders have 2 bytes.
func word6DefTable(b []byte) []byte {
	if len(b) < 3 {
		return nil
	}
	n := min(int(b[2]), sprmTDefTableMaxCells)
	head := 3 + 2*(n+1)
	if head > len(b) {
		return nil
	}
	out := make([]byte, head, head+tc80Size*n)
	copy(out, b[:head])
	tcs := b[head:]
	for i := range n {
		tc := make([]byte, tc80Size)
		if len(tcs) >= word6TcSize*(i+1) {
			old := tcs[word6TcSize*i:]
			// fFirstMerged and fMerged, the bits of horzMerge
			tc[0] = old[0] & 3
			for k := range 4 {
				copy(tc[4+4*k:], word6Brc80(old[2+2*k:]))
			}
		}
		out = append(out, tc...)
	}
	le.PutUint16(out, uint16(len(out)-1))
	return out
}

// sprmsOf iterates over the modifiers of grpprl of a document of Word 97,
// or of Word 6 or Word 95 when word6 is set.
func sprmsOf(word6 bool, grpprl []byte) iter.Seq[sprm] {
	if word6 {
		return word6Sprms(grpprl)
	}
	return sprms(grpprl)
}

// readWord6Properties reads the formatted disk pages, the style sheet and
// the fonts of a document of Word 6 or Word 95, from the pairs of offsets
// and sizes of its FIB. A part that is missing gives no properties.
func (p *parser) readWord6Properties() {
	word := p.s.word
	pair := func(off int) []byte {
		fc, lcb := uint64(u32(word, off)), uint64(u32(word, off+4))
		if lcb == 0 || fc+lcb > uint64(len(word)) {
			return nil
		}
		return word[fc : fc+lcb]
	}
	p.chpx = p.fkpRuns(pair(word6PlcfBteChpx), false, 2)
	p.papx = p.fkpRuns(pair(word6PlcfBtePapx), true, 2)
	p.styles = parseStylesOf(pair(word6Stshf), p.lim.MaxObjects, true)
	if wIdent := u16(word, 0); wIdent != wIdentWord6 {
		// Word gives a character of the editions of Word 6 and Word 95
		// for Chinese, Japanese and Korean 12 points without a size, and
		// 10 points in the other files of Word 6 and Word 95
		// (poi/doc/bug51944.doc, wIdent 0xA699)
		p.styles.hps = 24
	}
	p.fonts = parseWord6Fonts(pair(word6SttbfFfn), p.lim.MaxObjects)
}

// parseWord6Fonts reads the fonts of the table of fonts of Word 6: its size
// in 2 bytes, then FFNs whose names are in single bytes from their byte 6.
func parseWord6Fonts(buf []byte, maxFonts int) []font {
	if len(buf) < 2 {
		return nil
	}
	end := min(int(le.Uint16(buf)), len(buf))
	var out []font
	for off := 2; off < end && len(out) < maxFonts; {
		cb := int(buf[off]) + 1
		ffn := buf[off:min(off+cb, end)]
		off += cb
		f := font{generic: "serif", charset: -1}
		if len(ffn) > 1 {
			f.generic = generics[ffn[1]>>4&7]
		}
		if len(ffn) > 4 {
			// the chs of the FFN of Word 6, after its weight
			f.charset = int(ffn[4])
		}
		if len(ffn) > 6 {
			name := ffn[6:]
			for i, c := range name {
				if c == 0 {
					name = name[:i]
					break
				}
			}
			// the name is in code page 1252, whose letters of a name are
			// those of Latin-1
			r := make([]rune, len(name))
			for i, c := range name {
				r[i] = rune(c)
			}
			f.name = ivyfont.WindowsFamily(string(r))
		}
		out = append(out, f)
	}
	return out
}
