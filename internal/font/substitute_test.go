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
		"MS PGothic":      "Konatu",
		"ＭＳ Ｐゴシック":        "Konatu",
		"MS Gothic":       "",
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

// TestOfficeSubstitute checks the fonts that Office draws for a font that
// neither the Windows VM nor ivy has (D104). Each substitute is a font of
// the VM, and no substitute has a substitute of its own.
func TestOfficeSubstitute(t *testing.T) {
	t.Parallel()
	for family, want := range map[string]string{
		"Arial Unicode MS":   "MS Gothic",
		" arial unicode ms ": "MS Gothic",
		"Helv":               "Arial",
		"GENEVA":             "Arial",
		"MS Gothic":          "",
		"Arial":              "",
		"":                   "",
	} {
		got, ok := OfficeSubstitute(family)
		if got != want || ok != (want != "") {
			t.Errorf("OfficeSubstitute(%q) = %q, %t, expected %q", family, got, ok, want)
		}
	}
	for family, sub := range officeSubstitutes {
		if WindowsHas(family) {
			t.Errorf("the VM has %q, which has the substitute %q", family, sub)
		}
		if !WindowsHas(sub) {
			t.Errorf("the VM does not have %q, the substitute of %q", sub, family)
		}
		if next, ok := OfficeSubstitute(sub); ok {
			t.Errorf("the substitute %q of %q has the substitute %q", sub, family, next)
		}
	}
}

// TestOfficeCharsetSubstitute checks the substitute of Arial Unicode MS in
// each charset (D104).
func TestOfficeCharsetSubstitute(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		family  string
		charset int
		want    string
	}{
		{"Arial Unicode MS", 0, "Arial"},
		{"arial unicode ms", 128, "MS Gothic"},
		{"Arial Unicode MS", -1, "MS Gothic"},
		{"Arial Unicode MS", 134, "MS Gothic"},
		{"Helv", 0, "Arial"},
		{"Arial", 0, ""},
	} {
		got, ok := OfficeCharsetSubstitute(tt.family, tt.charset)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("OfficeCharsetSubstitute(%q, %d) = %q, %t, expected %q", tt.family, tt.charset, got, ok, tt.want)
		}
	}
	for family, subs := range officeCharsetSubstitutes {
		if _, ok := officeSubstitutes[family]; !ok {
			t.Errorf("%q has substitutes by charset and no substitute", family)
		}
		for charset, sub := range subs {
			if !WindowsHas(sub) {
				t.Errorf("the VM does not have %q, the substitute of %q in the charset %d", sub, family, charset)
			}
		}
	}
}
