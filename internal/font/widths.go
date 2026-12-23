package font

import "strings"

// windowsWidths are the advances of the characters of a font of the
// Windows VMs of the review, in the units of its em, measured from the PDF
// files that an Office program wrote (D114). They hold numbers only, and
// never the outlines of the font.
type windowsWidths struct {
	unitsPerEm    uint16
	regular, bold map[rune]uint16
}

// windowsWidthTables holds the widths of the fonts that ivy does not have
// and that it draws with another face, by the family in lower case.
var windowsWidthTables = map[string]windowsWidths{
	// The subsets of Rockwell Condensed and Rockwell Condensed Bold that
	// Publisher embeds in the PDF file of poi/pub/sample-newsletter.pub.
	// The Windows VM of Word does not have the font.
	"rockwell condensed": {
		unitsPerEm: 2048,
		regular: map[rune]uint16{
			' ': 682, '!': 342, '"': 727, '(': 469, ')': 469, ',': 342, '-': 532, '.': 342,
			'A': 938, 'B': 874, 'C': 831, 'E': 811, 'H': 961, 'I': 532, 'J': 532, 'K': 918,
			'L': 768, 'M': 1217, 'O': 854, 'P': 854, 'S': 788, 'T': 874, 'U': 938, 'W': 1280,
			'X': 938, 'Y': 897,
			'a': 768, 'b': 788, 'c': 705, 'd': 768, 'e': 705, 'f': 512, 'g': 768, 'h': 768,
			'i': 449, 'k': 748, 'l': 406, 'm': 1130, 'n': 788, 'o': 705, 'p': 768, 'r': 575,
			's': 641, 't': 512, 'u': 788, 'v': 831, 'w': 1174, 'x': 682, 'y': 831, 'z': 705,
		},
		bold: map[rune]uint16{
			' ': 682, '!': 598, '"': 971, '\'': 487, ',': 598, '.': 598, ':': 598,
			'M': 1493, 'T': 1087,
			'a': 1004, 'c': 897, 'd': 981, 'e': 874, 'f': 618, 'g': 1004, 'h': 1067, 'i': 618,
			'k': 961, 'l': 575, 'm': 1579, 'n': 1087, 'o': 981, 'p': 981, 'q': 981, 'r': 705,
			's': 748, 't': 618, 'u': 1067, 'w': 1260, 'y': 918,
			'’': 598, '“': 1067, '”': 1067,
		},
	},
}

// HasWindowsWidths reports whether the table of D114 holds the widths of
// the characters of the font family. The case of family does not matter.
func HasWindowsWidths(family string) bool {
	_, ok := windowsWidthTables[strings.ToLower(strings.TrimSpace(family))]
	return ok
}

// WindowsAdvance returns the advance of the character r in the bold or the
// regular face of the font family, in ems, and true, as the table of D114
// holds it. It returns false when the table does not hold the family, or
// holds it without r. The case of family does not matter.
func WindowsAdvance(family string, bold bool, r rune) (float64, bool) {
	t, ok := windowsWidthTables[strings.ToLower(strings.TrimSpace(family))]
	if !ok || t.unitsPerEm == 0 {
		return 0, false
	}
	m := t.regular
	if bold {
		m = t.bold
	}
	w, ok := m[r]
	if !ok {
		return 0, false
	}
	return float64(w) / float64(t.unitsPerEm), true
}
