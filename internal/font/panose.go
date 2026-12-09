package font

import "strings"

// Panose is the PANOSE number of a font: its ten digits, from the family
// kind to the x-height, as the OS/2 table of a font and the font table of a
// document of Word give them. A digit of 0 matches any value, and a digit
// of 1 fits no value.
type Panose [10]byte

// windowsFont is a family of the fonts of the Windows VM of the review,
// with the PANOSE number of its regular face.
type windowsFont struct {
	name   string
	panose Panose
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
// D91 does not hold the family. The case of family does not matter.
func WindowsPanose(family string) (Panose, bool) {
	key := strings.ToLower(strings.TrimSpace(family))
	for _, f := range windowsFonts {
		if strings.ToLower(f.name) == key {
			return f.panose, true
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
// review whose PANOSE number is nearest to p, and true. Word draws a font
// that Windows does not have with that font, as Century Gothic for Futura
// Md BT in poi/doc/bug47958.doc (D91). It returns false when p gives no
// family kind, or no digit past the family kind.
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
func NearestWindows(p Panose) (string, bool) {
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
	for _, f := range windowsFonts {
		if f.panose[0] != p[0] {
			continue
		}
		if c := panoseCost(p, f.panose); bestCost < 0 || c < bestCost {
			best, bestCost = f.name, c
		}
	}
	return best, bestCost >= 0
}

// The bits of the Unicode ranges of Hebrew and Arabic in the first word of
// the font signature of a font (usb0 of the OS/2 table, and of FONTSIGNATURE
// of Windows).
const (
	usbHebrew = 1 << 11
	usbArabic = 1 << 13
)

// RightToLeft reports whether the first word usb0 of the Unicode ranges of
// the signature of a font holds Hebrew or Arabic. Word draws the text of
// such a font with a font of its script, and not with the font of
// NearestWindows, as Arial and Times New Roman for IRZar in
// poi/docx/stress004.docx.
func RightToLeft(usb0 uint32) bool {
	return usb0&(usbHebrew|usbArabic) != 0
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
