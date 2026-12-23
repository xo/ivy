package font

import (
	"encoding/binary"
	"slices"
	"strings"
)

// WindowsMetrics are the metrics of the regular face of a font family of
// the Windows VM of the review, in the units of its em (D111).
type WindowsMetrics struct {
	// UnitsPerEm is unitsPerEm of the table head.
	UnitsPerEm uint16
	// Version is the version of the OS/2 table.
	Version uint16
	// UseTypo is the bit USE_TYPO_METRICS of fsSelection of the OS/2 table.
	UseTypo bool
	// TypoAscender, TypoDescender and TypoLineGap are sTypoAscender,
	// sTypoDescender and sTypoLineGap of the OS/2 table. TypoDescender is
	// below 0 for a descent below the baseline.
	TypoAscender, TypoDescender, TypoLineGap int16
	// WinAscent and WinDescent are usWinAscent and usWinDescent of the OS/2
	// table. WinDescent is above 0 for a descent below the baseline.
	WinAscent, WinDescent uint16
	// Width is the average width of the lowercase letters and the space,
	// weighted as AverageWidth weighs them, or 0 when the face lacks one
	// of them.
	Width uint16
	// Ascender, Descender and LineGap are the ascender, the descender and
	// the line gap of the table hhea. Descender is below 0 for a descent
	// below the baseline. They are 0 for the fonts that only the Publisher
	// VM has, which panose read before it read the table hhea.
	Ascender, Descender, LineGap int16
	// CodePages is ulCodePageRange1 of the OS/2 table. It is 0 for the
	// fonts that only the Publisher VM has.
	CodePages uint32
}

// The bits of ulCodePageRange1 of the OS/2 table: Latin 1, and the code
// pages of East Asia.
const (
	codePageLatin1   = 1 << 0
	codePageEastAsia = 0x1F << 17
)

// WordLine returns the height of a single line of the font in Word, for a
// size of 1, and true. Word gives the line the height of the TEXTMETRIC of
// Windows: usWinAscent plus usWinDescent, and the part of the line gap of
// the table hhea that they do not cover. The table hhea covers the
// ascender, the descender and the line gap. WordLine returns false when
// m has no units of the em or no height.
func (m WindowsMetrics) WordLine() (float64, bool) {
	if m.UnitsPerEm == 0 {
		return 0, false
	}
	win := int(m.WinAscent) + int(m.WinDescent)
	if win <= 0 {
		return 0, false
	}
	hhea := int(m.Ascender) - int(m.Descender) + max(int(m.LineGap), 0)
	return float64(max(win, hhea)) / float64(m.UnitsPerEm), true
}

// LatinLine returns WordLine and true for a font with the code page Latin
// 1 and without a code page of East Asia. It returns false for another
// font, whose lines Word sets by other rules (WindowsLine), and for a font
// without code pages.
func (m WindowsMetrics) LatinLine() (float64, bool) {
	if m.CodePages&codePageLatin1 == 0 || m.CodePages&codePageEastAsia != 0 {
		return 0, false
	}
	return m.WordLine()
}

// WindowsMetrics returns the metrics of the font of the source, as the
// table of D111 holds them for a font of the Windows VM, and true: the
// units of the em of the table head, the values of the OS/2 table and the
// values of the table hhea. Width is 0. CodePages is 0 for an OS/2 table of
// version 0. It returns false when the font lacks one of the three tables,
// or when a table is too short.
func (s Source) WindowsMetrics() (WindowsMetrics, bool) {
	head, ok := s.table("head")
	if !ok || len(head) < 20 {
		return WindowsMetrics{}, false
	}
	os2, ok := s.table("OS/2")
	if !ok || len(os2) < 78 {
		return WindowsMetrics{}, false
	}
	hhea, ok := s.table("hhea")
	if !ok || len(hhea) < 10 {
		return WindowsMetrics{}, false
	}
	u16 := func(b []byte, off int) uint16 { return binary.BigEndian.Uint16(b[off:]) }
	i16 := func(b []byte, off int) int16 { return int16(u16(b, off)) }
	m := WindowsMetrics{
		UnitsPerEm:    u16(head, 18),
		Version:       u16(os2, 0),
		UseTypo:       u16(os2, 62)&fsSelectionUseTypo != 0,
		TypoAscender:  i16(os2, 68),
		TypoDescender: i16(os2, 70),
		TypoLineGap:   i16(os2, 72),
		WinAscent:     u16(os2, 74),
		WinDescent:    u16(os2, 76),
		Ascender:      i16(hhea, 4),
		Descender:     i16(hhea, 6),
		LineGap:       i16(hhea, 8),
	}
	if m.Version >= 1 && len(os2) >= 82 {
		m.CodePages = binary.BigEndian.Uint32(os2[78:])
	}
	return m, true
}

// fsSelectionUseTypo is the bit USE_TYPO_METRICS of fsSelection of the
// OS/2 table.
const fsSelectionUseTypo = 1 << 7

// WindowsMetricsOf returns the metrics of the font family of the Windows
// VM of the review, and true. It returns false when the table of D111 does
// not hold the family. The case of family does not matter.
func WindowsMetricsOf(family string) (WindowsMetrics, bool) {
	m, ok := windowsMetrics[strings.ToLower(strings.TrimSpace(family))]
	return m, ok
}

// WindowsLine returns the height of a single line of the font family in
// Word on the Windows VM of the review, for a size of 1, and true. It
// returns false when the VM does not have the family (WindowsHas), or when
// the table of D111 does not hold it. The case of family does not matter.
//
// A font of East Asia takes WindowsMetrics.EastAsianLine, and another font
// with the code page Latin 1 takes WindowsMetrics.WordLine. WindowsLine
// returns false for a font without the code page Latin 1, such as Symbol.
// It returns false for Cambria Math too. A document draws it in
// equations, which Word sets with the table MATH of the font, and its
// usWinAscent and usWinDescent give 5.58 em (aspose/docx/office-math.docx).
func WindowsLine(family string) (float64, bool) {
	if !WindowsHas(family) || strings.EqualFold(strings.TrimSpace(family), "Cambria Math") {
		return 0, false
	}
	m, ok := WindowsMetricsOf(family)
	if !ok {
		return 0, false
	}
	if r, ok := m.EastAsianLine(); ok {
		return r, true
	}
	return m.LatinLine()
}

// eastAsianLine is the height of a single line of a font of East Asia in
// Word, as a multiple of usWinAscent plus usWinDescent (D111).
const eastAsianLine = 1.3

// EastAsianLine returns the height of a single line of a font of East Asia
// in Word, for a size of 1, and true: 1.3 times usWinAscent plus
// usWinDescent (D111). A font of East Asia has a code page of Japanese,
// Chinese or Korean. Word 2024 on the Windows VM gives a line of MS Gothic,
// SimSun, MingLiU-ExtB and the other fonts of 1 em the height 1.3 em, and a
// line of Malgun Gothic, Microsoft YaHei and Yu Gothic 1.3 times their
// usWinAscent plus usWinDescent, for the Latin text and for the East Asian
// text of the font alike. It leaves out the line gap of the table hhea.
// EastAsianLine returns false for another font, and for a font without
// units of the em or without a height.
func (m WindowsMetrics) EastAsianLine() (float64, bool) {
	if m.CodePages&codePageEastAsia == 0 || m.UnitsPerEm == 0 {
		return 0, false
	}
	win := int(m.WinAscent) + int(m.WinDescent)
	if win <= 0 {
		return 0, false
	}
	return eastAsianLine * float64(win) / float64(m.UnitsPerEm), true
}

// windowsRegularOnly holds the families of the fonts of the Windows VMs of
// the review that have no bold face, in lower case. Office draws their
// bold text with a synthetic bold: the PDF files of Office in the cache of
// the review fill and stroke it.
var windowsRegularOnly = map[string]bool{
	"arial black":               true,
	"franklin gothic book":      true,
	"franklin gothic demi cond": true,
	"lucida sans unicode":       true,
	"monotype corsiva":          true,
	"ms gothic":                 true,
	"ms pgothic":                true,
	"simsun":                    true,
	"sylfaen":                   true,
	"symbol":                    true,
	"wingdings":                 true,
}

// WindowsRegularOnly reports whether the font family of the Windows VMs of
// the review has no bold face, so that Office draws its bold text with a
// synthetic bold. The case of family does not matter.
func WindowsRegularOnly(family string) bool {
	return windowsRegularOnly[strings.ToLower(strings.TrimSpace(family))]
}

// boldWords are the words of a family name that give a weight of 600 or
// more, in lower case.
var boldWords = []string{"demi", "demibold", "semibold", "bold", "extrabold", "ultrabold", "heavy", "black"}

// NameStyle reports whether a word of the family name gives a bold weight,
// such as Demi in Franklin Gothic Demi Cond, and whether a word gives the
// italic style, such as Italic in Harlow Solid Italic. The case of family
// does not matter.
func NameStyle(family string) (bold, italic bool) {
	for w := range strings.FieldsSeq(strings.ToLower(family)) {
		if slices.Contains(boldWords, w) {
			bold = true
		}
		if w == "italic" || w == "oblique" {
			italic = true
		}
	}
	return bold, italic
}

// averageWeights are the weights of the lowercase letters and the space in
// the average width of version 2 of the OS/2 table, which is xAvgCharWidth
// for a table of version 0 to 2. They add up to 1000.
var averageWeights = [...]struct {
	r rune
	w float64
}{
	{'a', 64}, {'b', 14}, {'c', 27}, {'d', 35}, {'e', 100}, {'f', 20},
	{'g', 14}, {'h', 42}, {'i', 63}, {'j', 3}, {'k', 6}, {'l', 35},
	{'m', 20}, {'n', 56}, {'o', 56}, {'p', 17}, {'q', 4}, {'r', 49},
	{'s', 56}, {'t', 71}, {'u', 31}, {'v', 10}, {'w', 18}, {'x', 3},
	{'y', 18}, {'z', 2}, {' ', 166},
}

// AverageWidth returns the average width of the lowercase letters a to z
// and the space of a face, weighted as version 2 of the OS/2 table weighs
// them for xAvgCharWidth, and true (D111). advance returns the advance of
// the glyph of a rune, and false when the face has no glyph for it.
// AverageWidth returns false when the face lacks one of the runes.
//
// Version 3 and later of the OS/2 table give xAvgCharWidth as the average
// of all the glyphs, so it cannot compare two fonts. AverageWidth gives the
// same measure for each font.
func AverageWidth(advance func(rune) (float64, bool)) (float64, bool) {
	var sum float64
	for _, a := range averageWeights {
		w, ok := advance(a.r)
		if !ok {
			return 0, false
		}
		sum += w * a.w
	}
	return sum / 1000, true
}
