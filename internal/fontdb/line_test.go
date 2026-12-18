package fontdb

import (
	"math"
	"testing"
)

// TestWordLine checks the line of the fonts of the program that the table
// of the fonts of Windows does not hold, from their table hhea (D111).
func TestWordLine(t *testing.T) {
	db, _ := repoFonts(t)
	tests := []struct {
		family string
		exp    float64
	}{
		{"Carlito", 1.2207},
		// with the line gap of 67 units of hhea
		{"Liberation Sans", 1.1499},
		// the table hhea, not usWinAscent and usWinDescent, which give
		// 1.3 em
		{"Caladea", 1.15},
	}
	for _, test := range tests {
		if r, ok := WordLine(db, test.family); !ok || math.Abs(r-test.exp) > 0.0001 {
			t.Errorf("%s: expected %v, got: %v %t", test.family, test.exp, r, ok)
		}
	}
	for _, family := range []string{
		// a font of the table, whose line comes from the table
		"Calibri",
		"Arial",
		// a font without the code page Latin 1
		"Noto Naskh Arabic",
		// a font of East Asia
		"Droid Sans Fallback",
		// a font that the program lacks
		"No Such Font",
	} {
		if r, ok := WordLine(db, family); ok {
			t.Errorf("%s: expected no line, got: %v", family, r)
		}
	}
}

// TestWordEastAsian checks the fonts whose lines Word gives the East Asian
// fonts that the Windows VM of the review does not have.
func TestWordEastAsian(t *testing.T) {
	for _, test := range []struct {
		name string
		exp  string
		ok   bool
	}{
		// the font of Extension B, of the same design
		{"新細明體", "PMingLiU-ExtB", true},
		{"PMingLiU", "PMingLiU-ExtB", true},
		{"細明體", "MingLiU-ExtB", true},
		// the font of the language
		{"ＭＳ 明朝", "Yu Gothic", true},
		{"Malgun Gothic", "", false},
		{"바탕", "Malgun Gothic", true},
		// a font that the VM has
		{"PMingLiU-ExtB", "", false},
		{"Calibri", "", false},
	} {
		if v, ok := WordEastAsian(test.name); v != test.exp || ok != test.ok {
			t.Errorf("%q: expected %q %t, got: %q %t", test.name, test.exp, test.ok, v, ok)
		}
	}
}
