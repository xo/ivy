package font

import "strings"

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
}

// WindowsMetricsOf returns the metrics of the font family of the Windows
// VM of the review, and true. It returns false when the table of D111 does
// not hold the family. The case of family does not matter.
func WindowsMetricsOf(family string) (WindowsMetrics, bool) {
	m, ok := windowsMetrics[strings.ToLower(strings.TrimSpace(family))]
	return m, ok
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
