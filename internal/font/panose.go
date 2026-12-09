package font

import "strings"

// Panose is the PANOSE number of a font: its ten digits, from the family
// kind to the x-height, as the OS/2 table of a font and the font table of a
// document of Word give them. A digit of 0 matches any value, and a digit
// of 1 fits no value.
type Panose [10]byte

// windowsFont is a family of the fonts of the Windows VM of the review,
// with the PANOSE number and the signature of its regular face.
type windowsFont struct {
	name   string
	panose Panose
	sig    Signature
}

// usable reports whether p can match another PANOSE number: it has a
// family kind and no digit of 0 (any) past it. Such a number would match
// any font. A font of the table of D97 can have another number when its
// signature gives a script, as Sylfaen has.
func (p Panose) usable() bool {
	if p[0] < 2 {
		return false
	}
	for _, b := range p[1:] {
		if b == 0 {
			return false
		}
	}
	return true
}

// WindowsHas reports whether the Windows VM of the review has the font
// family. The case of family does not matter.
func WindowsHas(family string) bool {
	key := strings.ToLower(strings.TrimSpace(family))
	for _, f := range windowsFonts {
		if strings.ToLower(f.name) == key {
			return true
		}
	}
	for _, name := range windowsOthers {
		if strings.ToLower(name) == key {
			return true
		}
	}
	return false
}

// WindowsPanose returns the PANOSE number of the font family of the
// Windows VM of the review, and true. It returns false when the table of
// D91 does not hold the family, or holds it without a usable number. The
// case of family does not matter.
func WindowsPanose(family string) (Panose, bool) {
	key := strings.ToLower(strings.TrimSpace(family))
	for _, f := range windowsFonts {
		if strings.ToLower(f.name) == key {
			return f.panose, f.panose.usable()
		}
	}
	return Panose{}, false
}

// Generic returns the generic family of CSS of a font of the PANOSE number
// p: "serif" for a serif style of Latin text, "sans-serif" for a sans
// serif style, and "monospace" for a monospaced proportion. It returns
// false when p does not give it.
func (p Panose) Generic() (string, bool) {
	if p[0] != 2 {
		return "", false
	}
	if p[panoseProportion] == panoseMonospaced {
		return "monospace", true
	}
	switch serifClass(p[panoseSerif]) {
	case 0:
		if p[panoseSerif] >= 2 {
			return "serif", true
		}
	case 1:
		return "sans-serif", true
	}
	return "", false
}

// NearestWindows returns the family of the font of the Windows VM of the
// review that Word draws for a font that Windows does not have, with the
// PANOSE number p and the signature sig, and true. A signature that gives a
// script past Latin, Greek and Cyrillic takes the font of Windows for that
// script, as scriptFont says (D97). Else the font is the one whose PANOSE
// number is nearest to p, as Century Gothic for Futura Md BT in
// poi/doc/bug47958.doc (D91). A zero signature, or a table without
// signatures, gives the font of the nearest PANOSE number. It returns false
// when no font of the signature matches and p gives no family kind, or no
// digit past the family kind.
//
// Only a font of the same family kind can match. The distance adds a
// penalty for each digit that differs. A digit of 0 in p costs nothing. A
// change between a monospaced proportion and another costs the most, so
// that Consolas takes a monospaced font. A change between a serif style
// and a sans serif style, a change of the
// proportion and a digit of 1 (no fit) that the other number does not
// share cost the most, then each step of the contrast, then each step of
// the weight and each other digit that differs. The first font of the
// table wins a tie. The costs come from the substitutes of Word in the
// corpus of the review: Futura Lt BT, Md BT and Hv BT all become Century
// Gothic in poi/doc/bug47958.doc, so a step of the contrast costs more than
// a step of the weight.
func NearestWindows(p Panose, sig Signature) (string, bool) {
	return nearest(windowsFonts[:], p, sig)
}

// nearest returns the font of the table fonts that Word draws for a font
// with the PANOSE number p and the signature sig, as NearestWindows says.
func nearest(fonts []windowsFont, p Panose, sig Signature) (string, bool) {
	if name, ok := scriptFont(fonts, p, sig); ok {
		return name, true
	}
	if p[0] < 2 {
		return "", false
	}
	given := false
	for _, b := range p[1:] {
		given = given || b != 0
	}
	if !given {
		return "", false
	}
	best, bestCost := "", -1
	for _, f := range fonts {
		if f.panose[0] != p[0] || !f.panose.usable() {
			continue
		}
		if c := panoseCost(p, f.panose); bestCost < 0 || c < bestCost {
			best, bestCost = f.name, c
		}
	}
	return best, bestCost >= 0
}

// The bits of the Unicode ranges of Hebrew and Arabic in the signature of a
// font.
const (
	usbHebrew = 11
	usbArabic = 13
)

// windowsSignatures reports whether the table of D91 holds the signatures
// of D97. test/cmd/panose writes them.
var windowsSignatures = hasSignatures(windowsFonts[:])

// hasSignatures reports whether a font of the table fonts has a signature.
func hasSignatures(fonts []windowsFont) bool {
	for _, f := range fonts {
		if !f.sig.IsZero() {
			return true
		}
	}
	return false
}

// RightToLeft reports whether the signature sig of a font gives Hebrew or
// Arabic as its first script. Word draws the text of such a font with a
// font of its script, and not with the font of NearestWindows, as Arial
// and Times New Roman for IRZar in poi/docx/stress004.docx. A font whose
// first script is another one, such as Armenian before Hebrew and Arabic,
// takes the font of its script, as Sylfaen for Noto Sans in
// libreoffice/docx/floattable-deleted-anchor.docx (D97). While the table
// holds no signatures, any Hebrew or Arabic of sig counts, as D91 had it.
func RightToLeft(sig Signature) bool {
	return rightToLeft(sig, windowsSignatures)
}

// rightToLeft returns RightToLeft for a table that holds signatures when
// signed is true.
func rightToLeft(sig Signature, signed bool) bool {
	if !signed {
		return sig.has(usbHebrew) || sig.has(usbArabic)
	}
	script, ok := sig.FirstScript()
	return ok && (script == usbHebrew || script == usbArabic)
}

// The indexes of the digits of a PANOSE number of Latin text.
const (
	panoseSerif = 1 + iota
	panoseWeight
	panoseProportion
	panoseContrast
)

// panoseMonospaced is the proportion of a font whose characters all have
// the same width.
const panoseMonospaced = 9

// The penalties of panoseCost.
const (
	costNoFit      = 3
	costSerifClass = 6
	costSerif      = 1
	costProportion = 3
	costMonospaced = 10
	costContrast   = 2
	costOther      = 1
	// costKind is the cost of a font of another family kind, or without a
	// usable PANOSE number, which only scriptFont can pick.
	costKind = 100
)

// panoseCost returns the distance from the PANOSE number p to the number of
// the font f of the same family kind.
func panoseCost(p, f Panose) int {
	cost := 0
	for i := 1; i < len(p); i++ {
		a, b := p[i], f[i]
		switch {
		case a == 0 || b == 0 || a == b:
			continue
		case a == 1 || b == 1:
			cost += costNoFit
		case p[0] != 2:
			// a font of another family kind than Latin text
			cost += costOther * absDiff(a, b)
		case i == panoseSerif:
			if serifClass(a) != serifClass(b) {
				cost += costSerifClass
			} else {
				cost += costSerif
			}
		case i == panoseWeight:
			cost += absDiff(a, b)
		case i == panoseContrast:
			cost += costContrast * absDiff(a, b)
		case i == panoseProportion && (a == panoseMonospaced || b == panoseMonospaced):
			cost += costMonospaced
		case i == panoseProportion:
			cost += costProportion
		default:
			cost += costOther
		}
	}
	return cost
}

// serifClass returns the class of a serif style of PANOSE: 0 for a serif,
// 1 for a sans serif, and the style itself for flared and rounded.
func serifClass(b byte) byte {
	switch {
	case b <= 10:
		return 0
	case b <= 13:
		return 1
	}
	return b
}

func absDiff(a, b byte) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
