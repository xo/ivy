package font

import "testing"

// The signatures of fonts of Windows and of Noto Sans, as the PDF files that
// Word exports and the font tables of LibreOffice give them.
var (
	sigArial         = Signature{[4]uint32{0xE0002EFF, 0xC000785B, 0x00000009, 0}, [2]uint32{0x400001FF, 0xFFFF0000}}
	sigCenturyGothic = Signature{[4]uint32{0x00000287, 0, 0, 0}, [2]uint32{0x2000009F, 0xDFD70000}}
	sigSegoeUI       = Signature{[4]uint32{0xE4002EFF, 0xC000E47F, 0x00000009, 0}, [2]uint32{0x200001FF, 0}}
	sigSylfaen       = Signature{[4]uint32{0x04000687, 0, 0, 0}, [2]uint32{0x2000009F, 0}}
	sigTahoma        = Signature{[4]uint32{0xE1002EFF, 0xC000605B, 0x00000029, 0}, [2]uint32{0x200101FF, 0x20280000}}
	sigTimes         = Signature{[4]uint32{0xE0002EFF, 0xC000785B, 0x00000009, 0}, [2]uint32{0x400001FF, 0xFFFF0000}}
	sigVerdana       = Signature{[4]uint32{0xA00006FF, 0x4000205B, 0x00000010, 0}, [2]uint32{0x2000019F, 0}}

	// sigNotoSans is Noto Sans in libreoffice/docx/tdf134063.docx, and
	// sigNotoSans2 in floattable-table-row-keep.docx.
	sigNotoSans  = Signature{[4]uint32{0xA10006FF, 0x4000205B, 0x00000010, 0}, [2]uint32{0x0000019F, 0}}
	sigNotoSans2 = Signature{[4]uint32{0xE4002EFF, 0xC000E47F, 0x00000009, 0}, [2]uint32{0x000001FF, 0}}
	// sigLatin is a font of Latin text alone.
	sigLatin = Signature{[4]uint32{0x00000003, 0, 0, 0}, [2]uint32{0x00000001, 0}}
	// sigThai gives Thai first.
	sigThai = Signature{[4]uint32{0x01000003, 0, 0, 0}, [2]uint32{0x00010001, 0}}
)

// signedFonts is a table of D97 with the PANOSE numbers and the signatures
// of fonts of Windows.
var signedFonts = []windowsFont{
	{"Arial", Panose{2, 11, 6, 4, 2, 2, 2, 2, 2, 4}, sigArial},
	{"Century Gothic", Panose{2, 11, 5, 2, 2, 2, 2, 2, 2, 4}, sigCenturyGothic},
	{"Segoe UI", Panose{2, 11, 5, 2, 4, 2, 4, 2, 2, 3}, sigSegoeUI},
	{"Sylfaen", Panose{1, 10, 5, 2, 5, 3, 6, 3, 3, 3}, sigSylfaen},
	{"Tahoma", Panose{2, 11, 6, 4, 3, 5, 4, 4, 2, 4}, sigTahoma},
	{"Times New Roman", Panose{2, 2, 6, 3, 5, 4, 5, 2, 3, 4}, sigTimes},
	{"Verdana", Panose{2, 11, 6, 4, 3, 5, 4, 4, 2, 4}, sigVerdana},
}

// TestNearestSignature checks the fonts that Word draws for a missing font
// by its PANOSE number and its signature (D97).
func TestNearestSignature(t *testing.T) {
	unsigned := make([]windowsFont, len(signedFonts))
	for i, f := range signedFonts {
		unsigned[i] = windowsFont{name: f.name, panose: f.panose}
	}
	tests := []struct {
		name   string
		panose Panose
		sig    Signature
		want   string
		// wantUnsigned is the font for the table without signatures.
		wantUnsigned string
	}{
		// Word drew Noto Sans with Sylfaen, which is the most specific font
		// for Armenian, the first script of the signature
		{"Noto Sans of tdf134063", Panose{2, 11, 6, 4, 3, 5, 4, 4, 2, 4}, sigNotoSans, "Sylfaen", "Tahoma"},
		{"Noto Sans of floattable", Panose{2, 11, 5, 2, 4, 2, 4, 2, 2, 3}, sigNotoSans2, "Sylfaen", "Segoe UI"},
		// a signature without a script past Latin takes the nearest PANOSE
		// number
		{"Futura Md BT", Panose{2, 11, 8, 2, 2, 2, 4, 2, 2, 4}, sigLatin, "Century Gothic", "Century Gothic"},
		{"Liberation Serif", Panose{2, 2, 6, 3, 5, 4, 5, 2, 3, 4}, Signature{}, "Times New Roman", "Times New Roman"},
		// Tahoma alone covers Thai
		{"Thai", Panose{2, 11, 5, 2, 4, 2, 4, 2, 2, 3}, sigThai, "Tahoma", "Segoe UI"},
		// a signature gives the font of its script without a PANOSE number
		{"no PANOSE", Panose{}, sigNotoSans, "Sylfaen", ""},
		{"nothing", Panose{}, Signature{}, "", ""},
	}
	for _, tt := range tests {
		got, ok := nearest(signedFonts, tt.panose, tt.sig)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("%s: got %q, %t, want %q", tt.name, got, ok, tt.want)
		}
		// the table without signatures matches by the PANOSE number alone,
		// as before D97
		if got, _ := nearest(unsigned, tt.panose, tt.sig); got != tt.wantUnsigned {
			t.Errorf("%s, no signatures: got %q, want %q", tt.name, got, tt.wantUnsigned)
		}
		if got, _ := nearest(unsigned, tt.panose, Signature{}); got != tt.wantUnsigned {
			t.Errorf("%s, no signatures: got %q for a zero signature, want %q", tt.name, got, tt.wantUnsigned)
		}
	}
}

// TestWindowsSignatures checks that the table of the package matches as
// before D97 while it holds no signatures, until test/cmd/panose writes
// them.
func TestWindowsSignatures(t *testing.T) {
	if windowsSignatures {
		t.Skip("the table holds signatures")
	}
	for _, p := range []Panose{
		{2, 11, 6, 4, 3, 5, 4, 4, 2, 4},
		{2, 11, 5, 2, 4, 2, 4, 2, 2, 3},
		{2, 11, 8, 2, 2, 2, 4, 2, 2, 4},
	} {
		want, _ := NearestWindows(p, Signature{})
		for _, sig := range []Signature{sigNotoSans, sigNotoSans2, sigThai, sigLatin} {
			if got, _ := NearestWindows(p, sig); got != want {
				t.Errorf("%v, %v: got %q, want %q", p, sig, got, want)
			}
		}
	}
}

// TestFirstScript checks the first script of a signature past Latin, Greek
// and Cyrillic.
func TestFirstScript(t *testing.T) {
	tests := []struct {
		sig  Signature
		want int
	}{
		{sigNotoSans, 10},
		{sigSylfaen, 10},
		{sigThai, 24},
		{Signature{Unicode: [4]uint32{0x00002003}}, 13},
		{Signature{Unicode: [4]uint32{0, 0, 0x00000040}}, 70},
		{sigLatin, -1},
		{sigCenturyGothic, -1},
		{Signature{}, -1},
	}
	for _, tt := range tests {
		got, ok := tt.sig.FirstScript()
		if !ok {
			got = -1
		}
		if got != tt.want {
			t.Errorf("%v: got %d, want %d", tt.sig, got, tt.want)
		}
	}
}

// TestRightToLeft checks the fonts of Hebrew and Arabic that take no
// substitute, with a table of signatures and without one.
func TestRightToLeft(t *testing.T) {
	irzar := Signature{Unicode: [4]uint32{0x00002003}}
	tests := []struct {
		name             string
		sig              Signature
		signed, unsigned bool
	}{
		// IRZar of poi/docx/stress004.docx is an Arabic font
		{"IRZar", irzar, true, true},
		// Armenian comes before Hebrew and Arabic: Word drew Noto Sans of
		// floattable-deleted-anchor.docx with Sylfaen
		{"Noto Sans", sigNotoSans2, false, true},
		{"Latin", sigLatin, false, false},
		{"zero", Signature{}, false, false},
	}
	for _, tt := range tests {
		if got := rightToLeft(tt.sig, true); got != tt.signed {
			t.Errorf("%s: got %t with signatures, want %t", tt.name, got, tt.signed)
		}
		if got := rightToLeft(tt.sig, false); got != tt.unsigned {
			t.Errorf("%s: got %t without signatures, want %t", tt.name, got, tt.unsigned)
		}
	}
	if RightToLeft(sigNotoSans2) != rightToLeft(sigNotoSans2, windowsSignatures) {
		t.Error("expected RightToLeft to follow the table")
	}
}
