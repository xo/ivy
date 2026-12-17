package font

import (
	"math"
	"os"
	"testing"
)

func TestAverageWidth(t *testing.T) {
	w, ok := AverageWidth(func(rune) (float64, bool) { return 500, true })
	if !ok || w != 500 {
		t.Errorf("expected 500 for a monospaced face, got: %v %t", w, ok)
	}
	if _, ok := AverageWidth(func(r rune) (float64, bool) { return 500, r != 'q' }); ok {
		t.Errorf("expected false for a face without q")
	}
}

func TestWindowsMetrics(t *testing.T) {
	arial, ok := WindowsMetricsOf("Arial")
	if !ok {
		t.Fatalf("expected the metrics of Arial")
	}
	if arial.UnitsPerEm != 2048 || arial.Width != 904 {
		t.Errorf("expected 2048 units and a width of 904, got: %+v", arial)
	}
	narrow, ok := WindowsMetricsOf(" arial NARROW ")
	if !ok {
		t.Fatalf("expected the metrics of Arial Narrow")
	}
	// D110: each glyph of Arial Narrow is 0.82 of the width of Arial.
	if r := float64(narrow.Width) / float64(arial.Width); math.Abs(r-0.82) > 0.005 {
		t.Errorf("expected Arial Narrow at 0.82 of Arial, got: %.3f", r)
	}
	// D111: Publisher takes the Windows metrics of a font of version 1.
	if gill, ok := WindowsMetricsOf("Gill Sans MT"); !ok || gill.Version != 1 {
		t.Errorf("expected Gill Sans MT with an OS/2 table of version 1, got: %+v %t", gill, ok)
	}
	if _, ok := WindowsMetricsOf("No Such Font"); ok {
		t.Errorf("expected no metrics for a font that Windows lacks")
	}
}

// TestWordLine checks the height of a single line of Word: usWinAscent and
// usWinDescent, and the line gap of the table hhea that they do not cover.
func TestWordLine(t *testing.T) {
	tests := []struct {
		family string
		exp    float64
	}{
		// usWinAscent and usWinDescent cover the line gap, as in
		// poi/docx/stress023.docx
		{"Corbel", 1.2207},
		{"Calibri", 1.2207},
		// the line gap of 87 units comes on top
		{"Times New Roman", 1.1499},
		{"Arial", 1.1499},
		// a font of the VM since 2026-12-14
		{"Traditional Arabic", 1.4946},
	}
	for _, test := range tests {
		if r, ok := WindowsLine(test.family); !ok || math.Abs(r-test.exp) > 0.0001 {
			t.Errorf("%s: expected %v, got: %v %t", test.family, test.exp, r, ok)
		}
	}
	// Only the Publisher VM has Franklin Gothic Book, so Word on the VM of
	// the review draws another font for it.
	if r, ok := WindowsLine("Franklin Gothic Book"); ok {
		t.Errorf("expected no line of Word for Franklin Gothic Book, got: %v", r)
	}
	// A font of the Publisher VM has no values of hhea, so its line is
	// usWinAscent and usWinDescent.
	if m, ok := WindowsMetricsOf("Franklin Gothic Book"); !ok {
		t.Errorf("expected the metrics of Franklin Gothic Book")
	} else if r, ok := m.WordLine(); !ok || math.Abs(r-2322.0/2048) > 0.0001 {
		t.Errorf("expected the line of usWinAscent and usWinDescent, got: %v %t", r, ok)
	}
	// Word sets the lines of the equations of Cambria Math by other rules,
	// and gives Symbol no line of its own.
	for _, family := range []string{"Cambria Math", "Symbol"} {
		if r, ok := WindowsLine(family); ok {
			t.Errorf("%s: expected no line of Word, got: %v", family, r)
		}
	}
	// A line of a font of East Asia is 1.3 times usWinAscent plus
	// usWinDescent, as Word 2024 gives it (D111).
	for _, test := range []struct {
		family string
		exp    float64
	}{
		{"MS Gothic", 1.3},
		{"SimSun", 1.3},
		{"PMingLiU-ExtB", 1.3},
		{"Malgun Gothic", 1.3 * 2724 / 2048},
		{"Yu Gothic", 1.3 * 2636 / 2048},
	} {
		if r, ok := WindowsLine(test.family); !ok || math.Abs(r-test.exp) > 0.0001 {
			t.Errorf("%s: expected %v, got: %v %t", test.family, test.exp, r, ok)
		}
	}
	if _, ok := (WindowsMetrics{}).WordLine(); ok {
		t.Errorf("expected no line without units of the em")
	}
}

func TestNameStyle(t *testing.T) {
	tests := []struct {
		family       string
		bold, italic bool
	}{
		{"Franklin Gothic Demi Cond", true, false},
		{"franklin gothic HEAVY", true, false},
		{"Franklin Gothic Medium", false, false},
		{"Harlow Solid Italic", false, true},
		{"Arial", false, false},
	}
	for _, test := range tests {
		if bold, italic := NameStyle(test.family); bold != test.bold || italic != test.italic {
			t.Errorf("%s: expected %t %t, got: %t %t", test.family, test.bold, test.italic, bold, italic)
		}
	}
}

// TestSourceWindowsMetrics checks the metrics that a font file gives, as
// the table of D111 holds them for a font of the Windows VM.
func TestSourceWindowsMetrics(t *testing.T) {
	data, err := os.ReadFile("../../fonts/carlito/Carlito-Regular.ttf")
	if err != nil {
		t.Skipf("no fonts module: %v", err)
	}
	m, ok := Source{Data: data}.WindowsMetrics()
	if !ok {
		t.Fatalf("expected the metrics of Carlito")
	}
	calibri, _ := WindowsMetricsOf("Calibri")
	// Carlito has the Windows metrics of Calibri, and its table hhea
	// holds them too.
	if m.UnitsPerEm != calibri.UnitsPerEm || m.WinAscent != calibri.WinAscent || m.WinDescent != calibri.WinDescent ||
		m.TypoAscender != calibri.TypoAscender || m.Ascender != 1950 || m.Descender != -550 || m.LineGap != 0 {
		t.Errorf("expected the Windows metrics of Calibri, got: %+v", m)
	}
	if r, ok := m.LatinLine(); !ok || math.Abs(r-1.2207) > 0.0001 {
		t.Errorf("expected a line of 1.2207, got: %v %t", r, ok)
	}
	if _, ok := (Source{Data: data[:100]}).WindowsMetrics(); ok {
		t.Errorf("expected no metrics for a cut font")
	}
	if _, ok := (WindowsMetrics{UnitsPerEm: 1000, WinAscent: 800, WinDescent: 200}).LatinLine(); ok {
		t.Errorf("expected no line for a font without code pages")
	}
}
