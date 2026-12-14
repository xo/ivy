package font

import (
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

// WindowsMetricsOf returns the metrics of the font family of the Windows
// VM of the review, and true. It returns false when the table of D111 does
// not hold the family. The case of family does not matter.
func WindowsMetricsOf(family string) (WindowsMetrics, bool) {
	m, ok := windowsMetrics[strings.ToLower(strings.TrimSpace(family))]
	return m, ok
}

// WindowsLine returns the height of a single line of the font family in
// Word on the Windows VM of the review, for a size of 1, and true
// (WindowsMetrics.WordLine). It returns false when the VM does not have the
// family (WindowsHas), or when the table of D111 does not hold it. The case
// of family does not matter.
//
// WindowsLine returns false for a font without the code page Latin 1, such
// as Symbol, and for a font of East Asia, whose lines Word sets by other
// rules: a line of MS Gothic of 11 points is 15.4 points high in
// libreoffice/docx/tdf133647-unicode.docx, where its TEXTMETRIC gives 11
// points. It returns false for Cambria Math too. A document draws it in
// equations, which Word sets with the table MATH of the font, and its
// usWinAscent and usWinDescent give 5.58 em (aspose/docx/office-math.docx).
func WindowsLine(family string) (float64, bool) {
	if !WindowsHas(family) || strings.EqualFold(strings.TrimSpace(family), "Cambria Math") {
		return 0, false
	}
	m, ok := WindowsMetricsOf(family)
	if !ok || m.CodePages&codePageLatin1 == 0 || m.CodePages&codePageEastAsia != 0 {
		return 0, false
	}
	return m.WordLine()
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
