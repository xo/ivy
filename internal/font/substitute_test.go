package font

import "testing"

func TestSubstitute(t *testing.T) {
	t.Parallel()
	for family, want := range map[string]string{
		"Arial":           "Liberation Sans",
		"helvetica":       "Liberation Sans",
		"Times New Roman": "Liberation Serif",
		"TIMES":           "Liberation Serif",
		"Courier New":     "Liberation Mono",
		" Courier ":       "Liberation Mono",
		"Calibri":         "Carlito",
		"Cambria":         "Caladea",
		"B Lotus":         "IRLotus",
		"Comic Sans MS":   "",
		"":                "",
	} {
		got, ok := Substitute(family)
		if got != want || ok != (want != "") {
			t.Errorf("Substitute(%q) = %q, %t, expected %q", family, got, ok, want)
		}
	}
}

func TestNarrowSubstitute(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		family, exp string
		scale       float64
	}{
		{"Arial Narrow", "Liberation Sans", 0.82},
		{" arial narrow ", "Liberation Sans", 0.82},
		{"Arial", "", 0},
		{"Nimbus Sans Narrow", "", 0},
		{"", "", 0},
	} {
		got, scale, ok := NarrowSubstitute(test.family)
		if got != test.exp || scale != test.scale || ok != (test.exp != "") {
			t.Errorf("NarrowSubstitute(%q) = %q, %g, %t, expected %q, %g", test.family, got, scale, ok, test.exp, test.scale)
		}
	}
	if _, ok := Substitute("Arial Narrow"); ok {
		t.Errorf("Substitute(%q) is true, expected false", "Arial Narrow")
	}
}

func TestWindowsFamily(t *testing.T) {
	t.Parallel()
	for family, want := range map[string]string{
		"Times New Roman Cyr": "Times New Roman",
		"Arial CE":            "Arial",
		"Courier New Baltic":  "Courier New",
		"arial greek":         "Arial",
		"Times New Roman TUR": "Times New Roman",
		"Verdana CE":          "Verdana CE",
		"Times New Roman":     "Times New Roman",
		"Cyr":                 "Cyr",
		"":                    "",
	} {
		if got := WindowsFamily(family); got != want {
			t.Errorf("WindowsFamily(%q) = %q, expected %q", family, got, want)
		}
	}
}
