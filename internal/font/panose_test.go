package font

import "testing"

// TestNearestWindows checks the fonts that Word draws for the fonts of the
// corpus of the review that Windows does not have (D91).
func TestNearestWindows(t *testing.T) {
	for _, tt := range []struct {
		name   string
		panose Panose
		want   string
	}{
		// poi/doc/bug47958.doc
		{"Futura Lt BT", Panose{2, 11, 4, 2, 2, 2, 4, 2, 3, 3}, "Century Gothic"},
		{"Futura Md BT", Panose{2, 11, 8, 2, 2, 2, 4, 2, 2, 4}, "Century Gothic"},
		{"Futura Hv BT", Panose{2, 11, 7, 2, 2, 2, 4, 2, 2, 4}, "Century Gothic"},
		// libreoffice/doc/tdf91632-layout-in-cell-d.doc
		{"Liberation Serif", Panose{2, 2, 6, 3, 5, 4, 5, 2, 3, 4}, "Times New Roman"},
		{"Liberation Sans", Panose{2, 11, 6, 4, 2, 2, 2, 2, 2, 4}, "Arial"},
		{"no digits", Panose{2}, ""},
		{"no family kind", Panose{0, 11, 6, 4, 2, 2, 2, 2, 2, 4}, ""},
	} {
		got, ok := NearestWindows(tt.panose, Signature{})
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("%s: got %q, %t, want %q", tt.name, got, ok, tt.want)
		}
	}
}

// TestNearestMonospaced checks that a monospaced font takes a monospaced
// font of Windows, and not Arial Narrow, for the PANOSE number of Consolas.
func TestNearestMonospaced(t *testing.T) {
	name, ok := NearestWindows(Panose{2, 11, 6, 9, 2, 2, 4, 3, 2, 4}, Signature{})
	if !ok {
		t.Fatal("got no font")
	}
	for _, f := range windowsFonts {
		if f.name == name && f.panose[panoseProportion] != panoseMonospaced {
			t.Errorf("got %s, %v, want a monospaced font", name, f.panose)
		}
	}
}

// TestWindowsHas checks the names of the table of the fonts of Windows.
func TestWindowsHas(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"Century Gothic", true},
		{"century gothic", true},
		{"Symbol", true},
		{"Futura Md BT", false},
		{"Liberation Serif", false},
	} {
		if got := WindowsHas(tt.name); got != tt.want {
			t.Errorf("%s: got %t, want %t", tt.name, got, tt.want)
		}
	}
}

// TestPanoseGeneric checks the generic families of the fonts of the table
// of the fonts of Windows.
func TestPanoseGeneric(t *testing.T) {
	for _, tt := range []struct {
		name string
		want string
	}{
		{"Garamond", "serif"},
		{"garamond", "serif"},
		{"Century Gothic", "sans-serif"},
		{"Courier New", "monospace"},
	} {
		p, ok := WindowsPanose(tt.name)
		if !ok {
			t.Errorf("%s: expected the font in the table", tt.name)
			continue
		}
		if got, _ := p.Generic(); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
	if _, ok := WindowsPanose("Futura Md BT"); ok {
		t.Error("expected no PANOSE number for a font outside the table")
	}
	if _, ok := (Panose{3}).Generic(); ok {
		t.Error("expected no generic family for a script font")
	}
}
