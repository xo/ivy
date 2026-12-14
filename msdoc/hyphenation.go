package msdoc

import "strconv"

// The byte and the bit of the flag fAutoHyphen of the Dop, and the byte of
// its dxaHotZ, the hyphenation zone in twips (MS-DOC 2.7.2).
const (
	dopAutoHyphenByte = 5
	dopAutoHyphenBit  = 1 << 4
	dopHotZ           = 14
)

// autoHyphen reports whether Word hyphenates the document: the flag
// fAutoHyphen of the Dop (D112). The package does not read the flag of the
// Dop of Word 6 and Word 95.
func (p *parser) autoHyphen() bool {
	dop := p.s.part(fcDop)
	return !p.s.word6 && len(dop) > dopAutoHyphenByte && dop[dopAutoHyphenByte]&dopAutoHyphenBit != 0
}

// hyphenationCSS returns the declarations of the root element for the
// hyphenation of a document that Word hyphenates, with a new line before
// each, or "". The layout hyphenates with the patterns of the language of
// the document, from the lid of its FIB. Word leaves at least 3 letters
// after the hyphen, as in the package docx, and does not hyphenate the next
// word of a line when the space at the end of the line is narrower than
// the hyphenation zone, the dxaHotZ of the Dop.
//
// The layout has no property for the cConsecHypLim and the fHyphCapitals of
// the Dop, so the package does not read them.
func (p *parser) hyphenationCSS() string {
	if !p.autoHyphen() {
		return ""
	}
	zone := 360
	if dop := p.s.part(fcDop); len(dop) >= dopHotZ+2 {
		zone = int(u16(dop, dopHotZ))
	}
	return "\n  hyphens: auto;\n  hyphenate-limit-chars: auto 2 3;\n  hyphenate-limit-zone: " +
		strconv.FormatFloat(float64(zone)/20, 'f', -1, 64) + "pt;"
}

// defaultLang is the language of the text of a hyphenated document whose
// FIB has no language that ivy knows: the language of Word on the Windows
// VM of the review, as in the package docx.
const defaultLang = "en-US"

// textLang returns the language of the text of the document, lang, the
// language of the lid of its FIB, or defaultLang when lang is "" and Word
// hyphenates the document.
func (p *parser) textLang(lang string) string {
	if lang == "" && p.autoHyphen() {
		return defaultLang
	}
	return lang
}
