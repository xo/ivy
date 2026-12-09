package font

import "math/bits"

// Signature is the signature of a font: the Unicode ranges that it covers,
// ulUnicodeRange1 to 4 of the OS/2 table, and its code pages,
// ulCodePageRange1 and 2. The font table of a document of Word gives the
// same words for a font: usb0 to usb3 and csb0 and csb1 of w:sig, and the
// FONTSIGNATURE of an FFN of MS-DOC. A zero Signature is not known.
type Signature struct {
	Unicode   [4]uint32
	CodePages [2]uint32
}

// IsZero reports whether s is not known.
func (s Signature) IsZero() bool {
	return s == Signature{}
}

// has reports whether s holds the bit of the Unicode range bit.
func (s Signature) has(bit int) bool {
	return s.Unicode[bit/32]&(1<<(bit%32)) != 0
}

// ranges returns the number of Unicode ranges of s.
func (s Signature) ranges() int {
	n := 0
	for _, w := range s.Unicode {
		n += bits.OnesCount32(w)
	}
	return n
}

// scriptRanges are the bits of the Unicode ranges of the OS/2 table that
// are scripts past Latin, Greek and Cyrillic, from Armenian, and not the
// scripts of East Asia: Armenian to Balinese (10 to 27), Phags-pa (53),
// Phoenician (58), Tibetan to Mongolian (70 to 81), Yi to Deseret (83 to
// 87), Limbu to Tifinagh (93 to 98), Syloti Nagri and Linear B (100 and
// 101), Ugaritic to Kharoshthi (103 to 108), Sundanese to Cham (112 to
// 118), and Carian, Lycian and Lydian (121).
var scriptRanges = [][2]int{
	{10, 27}, {53, 53}, {58, 58}, {70, 81}, {83, 87}, {93, 98}, {100, 101}, {103, 108}, {112, 118}, {121, 121},
}

// FirstScript returns the bit of the first Unicode range of s that is a
// script past Latin, Greek and Cyrillic, such as 10 for Armenian and 11 for
// Hebrew, and true. It returns false when s has no such script.
func (s Signature) FirstScript() (int, bool) {
	for _, r := range scriptRanges {
		for bit := r[0]; bit <= r[1]; bit++ {
			if s.has(bit) {
				return bit, true
			}
		}
	}
	return 0, false
}

// scriptFont returns the font of the table fonts that Word draws for a
// missing font with the signature sig, and true, when sig gives a script
// past Latin, Greek and Cyrillic. Word takes the signature of the missing
// font as the scripts of its text, and draws the font with the font of
// Windows for the first of them, whatever the text holds: Noto Sans
// became Sylfaen in libreoffice/docx/tdf134063.docx and
// floattable-table-row-keep.docx, whose text is English. Their signatures
// give Armenian first. Segoe UI and Verdana cover Armenian too and have
// the PANOSE number of Noto Sans, but Word took Sylfaen. So the font that
// covers the script with the fewest Unicode ranges wins, as the font that
// is the most specific to the script. The nearest PANOSE number of the
// same family kind breaks a tie, then the order of the table. It returns
// false when the table has no signature that covers the script, as for a
// table with no signatures.
func scriptFont(fonts []windowsFont, p Panose, sig Signature) (string, bool) {
	script, ok := sig.FirstScript()
	if !ok {
		return "", false
	}
	best, bestRanges, bestCost := "", -1, -1
	for _, f := range fonts {
		if !f.sig.has(script) {
			continue
		}
		n, c := f.sig.ranges(), costKind
		if f.panose.usable() && f.panose[0] == p[0] {
			c = panoseCost(p, f.panose)
		}
		if bestRanges < 0 || n < bestRanges || n == bestRanges && c < bestCost {
			best, bestRanges, bestCost = f.name, n, c
		}
	}
	return best, bestRanges >= 0
}
