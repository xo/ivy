package msdoc

import (
	"unicode/utf16"

	ivyfont "github.com/xo/ivy/internal/font"
)

// The kinds of a style, the stk of MS-DOC 2.9.304.
const (
	stkParagraph = 1
	stkCharacter = 2
	stkTable     = 3
	stkList      = 4
)

// style is a style of the style sheet, with its properties resolved through
// the styles that it is based on.
type style struct {
	// sti is the identifier of a built-in style, such as 1 for "heading 1".
	sti    int
	stk    int
	base   int
	papx   []byte
	chpx   []byte
	chp    chp
	pap    pap
	done   bool
	inWork bool
}

// styleSheet is the style sheet of a document (MS-DOC 2.9.271).
type styleSheet struct {
	styles []style
	// ftc is the default font, from rgftcStandardChpStsh, or -1, and
	// ftcEA the default font of the East Asian characters, or -1.
	ftc, ftcEA int
	// word6 is set for the style sheet of Word 6 or Word 95.
	word6 bool
	// hps is the size of a character without a size, in half points, or 0
	// for the 10 points of defaultChp.
	hps int
}

// defaultChp returns the properties of a character without a style.
func defaultChp() chp {
	return chp{hps: 20, ftc: -1, ftcEA: -1, istd: -1}
}

// defaultChp returns the properties of a character of the style sheet ss
// without a style: its default fonts, and its default size.
func (ss *styleSheet) defaultChp() chp {
	c := defaultChp()
	c.ftc, c.ftcEA = ss.ftc, ss.ftcEA
	if ss.hps > 0 {
		c.hps = ss.hps
	}
	return c
}

// parseStyles reads the style sheet in buf. It reads what fits, and a
// damaged sheet gives fewer styles.
func parseStyles(buf []byte, maxStyles int) *styleSheet {
	return parseStylesOf(buf, maxStyles, false)
}

// parseStylesOf reads the style sheet in buf, of Word 6 or Word 95 when
// word6 is set, whose names have one byte for each character.
func parseStylesOf(buf []byte, maxStyles int, word6 bool) *styleSheet {
	ss := &styleSheet{ftc: -1, ftcEA: -1, word6: word6}
	cbStshi := int(u16(buf, 0))
	if cbStshi < 4 || 2+cbStshi > len(buf) {
		return ss
	}
	stshi := buf[2 : 2+cbStshi]
	cstd := min(int(u16(stshi, 0)), maxStyles)
	cbBase := int(u16(stshi, 2))
	if len(stshi) >= 14 {
		ss.ftc = int(u16(stshi, 12))
	}
	if len(stshi) >= 16 && !word6 {
		ss.ftcEA = int(u16(stshi, 14))
	}
	off := 2 + cbStshi
	ss.styles = make([]style, 0, min(cstd, len(buf)/2))
	for range cstd {
		if off+2 > len(buf) {
			break
		}
		cb := int(u16(buf, off))
		off += 2
		if off+cb > len(buf) {
			break
		}
		ss.styles = append(ss.styles, parseStd(buf[off:off+cb], cbBase, word6))
		off += cb
	}
	return ss
}

// parseStd reads one STD: its StdfBase, its name and its UPXs. The base of
// an STD of Word 6 has 8 bytes, and its name one byte for each character.
func parseStd(b []byte, cbBase int, word6 bool) style {
	st := style{base: -1}
	minBase := 10
	if word6 {
		minBase = word6StdBaseSize
	}
	if len(b) < minBase || cbBase < minBase || cbBase > len(b) {
		st.stk = 0
		return st
	}
	st.sti = int(u16(b, 0) & 0x0FFF)
	st.stk = int(u16(b, 2) & 0x000F)
	st.base = int(u16(b, 2) >> 4)
	if st.base == 0x0FFF {
		st.base = -1
	}
	cupx := int(u16(b, 4) & 0x000F)
	off := cbBase
	// the name: a count of characters, the characters and a nul
	if word6 {
		if off < len(b) {
			off += 1 + int(b[off]) + 1
		}
		// the UPXs start at an even offset
		off += off % 2
	} else {
		cch := int(u16(b, off))
		off += 2 + 2*cch + 2
	}
	upx := make([][]byte, 0, cupx)
	for range cupx {
		if off+2 > len(b) {
			break
		}
		n := int(u16(b, off))
		off += 2
		if off+n > len(b) {
			break
		}
		upx = append(upx, b[off:off+n])
		off += n + n%2
	}
	switch st.stk {
	case stkParagraph:
		if len(upx) > 0 && len(upx[0]) >= 2 {
			// a UpxPapx starts with the istd
			st.papx = upx[0][2:]
		}
		if len(upx) > 1 {
			st.chpx = upx[1]
		}
	case stkCharacter:
		if len(upx) > 0 {
			st.chpx = upx[0]
		}
	case stkTable:
		if len(upx) > 1 && len(upx[1]) >= 2 {
			st.papx = upx[1][2:]
		}
		if len(upx) > 2 {
			st.chpx = upx[2]
		}
	}
	return st
}

// resolve returns the style istd with its properties, after those of the
// styles that it is based on. A loop of bases ends at the style that closes
// it. depth bounds the chain.
func (ss *styleSheet) resolve(istd, depth int) *style {
	if istd < 0 || istd >= len(ss.styles) {
		return nil
	}
	st := &ss.styles[istd]
	if st.done || st.inWork || depth <= 0 {
		return st
	}
	st.inWork = true
	c := ss.defaultChp()
	p := pap{istd: istd}
	if b := ss.resolve(st.base, depth-1); b != nil && b.done && b.stk == st.stk {
		c, p = b.chp, b.pap
		p.istd = istd
	}
	base := c
	for s := range sprmsOf(ss.word6, st.chpx) {
		applyChp(&c, s, &base)
	}
	for s := range sprmsOf(ss.word6, st.papx) {
		applyPap(&p, s)
	}
	p.istd = istd
	st.chp, st.pap = c, p
	st.done, st.inWork = true, false
	return st
}

// heading returns the level of a heading, 1 to 9, of the paragraph style
// istd, or 0. The built-in styles 1 to 9 are "heading 1" to "heading 9".
func (ss *styleSheet) heading(istd int) int {
	if istd < 0 || istd >= len(ss.styles) {
		return 0
	}
	if sti := ss.styles[istd].sti; sti >= 1 && sti <= 9 {
		return sti
	}
	return 0
}

// font is a font of the table of fonts: its name, the generic family of CSS
// that is closest to it, its alternative name, the font that Word draws
// when Windows has neither (wordSubstitute), and its charset of Windows,
// the chs of its FFN, or -1.
type font struct {
	name, generic string
	alt, word     string
	charset       int
}

// The generic families of the ff of an FFN (MS-DOC 2.9.85).
var generics = [8]string{"serif", "serif", "sans-serif", "monospace", "cursive", "fantasy", "serif", "serif"}

// wordSubstitute returns the font that Word draws for the font name that
// Windows does not have, or "". Word draws the font of Windows with the
// nearest PANOSE number (D91, ivyfont.NearestWindows), such as Century
// Gothic for Futura Md BT in poi/doc/bug47958.doc and Times New Roman for
// Liberation Serif in libreoffice/doc/tdf91632-layout-in-cell-d.doc. For an
// FFN that gives no PANOSE number past the family kind, Word 2007 and later
// draw a roman font with Cambria, and a swiss font or a font of no family
// with Calibri, as the export of Word shows for "Linux Libertine G" of
// libreoffice/doc/tdf74328.doc, "Noto Serif" of libreoffice/doc/i120158.doc
// and "Andika Compact" of libreoffice/doc/landscape-a4-certificate.doc. ff
// is the family of the FFN, chs its character set, panose its 10 bytes of
// PANOSE and sig its FONTSIGNATURE, whose script comes before the PANOSE
// number (D97). A font with another character set, such as of East Asia,
// takes "": Word finds a font of that script.
func wordSubstitute(name string, ff, chs byte, panose []byte, sig ivyfont.Signature) string {
	if chs > 1 || ivyfont.WindowsHas(name) {
		return ""
	}
	var p ivyfont.Panose
	copy(p[:], panose)
	if sub, ok := ivyfont.NearestWindows(p, sig); ok {
		return sub
	}
	for _, b := range panose[1:] {
		if b != 0 {
			return ""
		}
	}
	switch ff {
	case 1:
		return "Cambria"
	case 0, 2:
		return "Calibri"
	}
	return ""
}

// parseFonts reads the fonts of the table SttbfFfn (MS-DOC 2.9.284). The
// name of a font starts at byte 39 of its FFN. A font such as Times New
// Roman Cyr takes the name of the font that Windows draws for it.
func parseFonts(buf []byte, maxFonts int) []font {
	if len(buf) < 4 {
		return nil
	}
	n := min(int(u16(buf, 0)), maxFonts)
	off := 4
	if u16(buf, 0) == 0xFFFF {
		// an extended table: the count follows
		n = min(int(u16(buf, 2)), maxFonts)
		off = 6
	}
	names := make([]font, 0, min(n, len(buf)/40))
	for range n {
		if off >= len(buf) {
			break
		}
		cb := int(buf[off]) + 1
		ffn := buf[off+1 : min(off+cb, len(buf))]
		off += cb
		var name, alt []uint16
		i := 39
		for ; i+1 < len(ffn); i += 2 {
			c := le.Uint16(ffn[i:])
			if c == 0 {
				break
			}
			name = append(name, c)
		}
		for i += 2; i+1 < len(ffn); i += 2 {
			c := le.Uint16(ffn[i:])
			if c == 0 {
				break
			}
			alt = append(alt, c)
		}
		f := font{
			name:    ivyfont.WindowsFamily(string(utf16.Decode(name))),
			alt:     string(utf16.Decode(alt)),
			generic: "serif",
			charset: -1,
		}
		if len(ffn) > 0 {
			f.generic = generics[ffn[0]>>4&7]
		}
		if len(ffn) > 3 {
			f.charset = int(ffn[3])
		}
		// a FONTSIGNATURE after the PANOSE number that names Hebrew or
		// Arabic takes no substitute: Word draws the font with a font of
		// that script
		sig := fontSignature(ffn)
		if len(ffn) >= 15 && !ivyfont.RightToLeft(sig) {
			f.word = wordSubstitute(f.name, ffn[0]>>4&7, ffn[3], ffn[5:15], sig)
		}
		names = append(names, f)
	}
	return names
}

// fontSignature reads the FONTSIGNATURE of the FFN ffn (MS-DOC 2.9.85),
// after its PANOSE number: the four words fsUsb and the two words fsCsb. A
// word past the end of ffn is 0.
func fontSignature(ffn []byte) ivyfont.Signature {
	var sig ivyfont.Signature
	word := func(i int) uint32 {
		off := 15 + 4*i
		if off+4 > len(ffn) {
			return 0
		}
		return le.Uint32(ffn[off:])
	}
	for i := range sig.Unicode {
		sig.Unicode[i] = word(i)
	}
	for i := range sig.CodePages {
		sig.CodePages[i] = word(len(sig.Unicode) + i)
	}
	return sig
}
