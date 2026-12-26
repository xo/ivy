package layout

import (
	"testing"

	"github.com/xo/okage/svg"
)

// TestBrowserLineNormal checks the normal line height of
// -ivy-line-normal: browser. Liberation Serif has an ascent of 1825, a
// descent of 443 and a line gap of 87 units of 2048, so at 15px Chromium
// rounds them to 13, 3 and 1 pixels: a line of 17px. The half of the line
// gap above the text is rounded down, so the baseline is at 13px, as in
// calibre. Pango takes the ascent and the descent only.
func TestBrowserLineNormal(t *testing.T) {
	fc := eastAsianConfig(t, false)
	tests := []struct {
		size             float64
		mode             string
		height, baseline float64
	}{
		{15, "browser", 17, 13},
		{20, "browser", 23, 18},
		{15, "auto", 15 * (1825 + 443) / 2048.0, 15 * 1825 / 2048.0},
	}
	for _, test := range tests {
		style := eastAsianStyleOf(fc, "", "Liberation Serif")
		style.Set("font_size", Float(test.size))
		style.Set("line_normal", String(test.mode))
		height, baseline := fc.Strut(style)
		if !closeTo(height, test.height) || !closeTo(baseline, test.baseline) {
			t.Errorf("%vpx %s: expected %v and %v, got %v and %v", test.size, test.mode, test.height, test.baseline, height, baseline)
		}
	}
}

// TestBrowserTextExtents checks that a line of a fallback font with a
// larger ascent or descent than the first font is higher with
// -ivy-line-normal: browser and a normal line height, as in Chromium, and
// that it keeps the strut of the first font otherwise.
func TestBrowserTextExtents(t *testing.T) {
	fc := eastAsianConfig(t, false)
	style := eastAsianStyleOf(fc, "", "Liberation Serif")
	style.Set("font_size", Float(15))
	style.Set("line_normal", String("browser"))
	lineHeight, _ := fc.Strut(style)
	// A line of a fallback font 16px above its baseline and 6px below it.
	m := FirstLineMetrics{Height: 22, Baseline: 16}
	top, bottom, ok := browserTextExtents(style, lineHeight, m)
	if !ok || !closeTo(top, 16) || !closeTo(bottom, 6) {
		t.Errorf("tall fallback: expected 16 and 6, got %v and %v (%t)", top, bottom, ok)
	}
	// A line of a smaller font keeps the strut, 13px and 4px.
	m = FirstLineMetrics{Height: 10, Baseline: 8}
	top, bottom, ok = browserTextExtents(style, lineHeight, m)
	if !ok || !closeTo(top, 13) || !closeTo(bottom, 4) {
		t.Errorf("small font: expected 13 and 4, got %v and %v (%t)", top, bottom, ok)
	}
	// A line height of 1.4 keeps the strut of the first font, 21px with
	// its baseline 2px below 13px, also for the tall fallback font.
	style.Set("line_height", Float(1.4))
	lineHeight, _ = fc.Strut(style)
	m = FirstLineMetrics{Height: 22, Baseline: 16}
	top, bottom, ok = browserTextExtents(style, lineHeight, m)
	if !ok || !closeTo(top, 15) || !closeTo(bottom, 6) {
		t.Errorf("line height 1.4: expected 15 and 6, got %v and %v (%t)", top, bottom, ok)
	}
	style.Set("line_height", String("normal"))
	style.Set("line_normal", String("auto"))
	if _, _, ok := browserTextExtents(style, lineHeight, m); ok {
		t.Error("-ivy-line-normal: auto takes the extents of the fonts")
	}
}

// TestBrowserUnknownFamilies checks that -ivy-font-fallback: browser skips
// ui-monospace, as Chromium on Linux does, so that the next family of
// font-family applies, and that the generic family applies otherwise.
func TestBrowserUnknownFamilies(t *testing.T) {
	fc := eastAsianConfig(t, false)
	tests := []struct {
		fallback string
		exp      bool
	}{
		{"browser", true},
		{"auto", false},
	}
	for _, test := range tests {
		style := eastAsianStyleOf(fc, "", "ui-monospace", "Liberation Serif")
		style.Set("font_fallback", String(test.fallback))
		chain := fc.chain(style)
		if len(chain) == 0 {
			t.Fatalf("%s: no face", test.fallback)
		}
		if got := familyOf(t, fc, chain[0]) == "Liberation Serif"; got != test.exp {
			t.Errorf("%s: expected Liberation Serif first %t, got %s", test.fallback, test.exp, familyOf(t, fc, chain[0]))
		}
	}
}

// closeTo reports whether a and b differ by less than 1/1000 of a pixel.
func closeTo(a, b float64) bool {
	return a-b < 1e-3 && b-a < 1e-3
}

// TestBrowserFallback checks the fallback of -ivy-font-fallback: browser:
// the Gothic face of Fontconfig for the language of an East Asian
// character in a serif text, and the first
// family of the families of Fontconfig for sans-serif that draws a
// character, before the first face of the program that draws it.
func TestBrowserFallback(t *testing.T) {
	fc := eastAsianConfig(t, true)
	// A copy of the face of Noto Naskh Arabic stands for DejaVu Sans, and a
	// copy of Droid Sans Fallback for MS Gothic.
	var naskh, droid *svg.FaceInfo
	for face := range fc.db.Faces() {
		switch face.Families[0].Name {
		case "Noto Naskh Arabic":
			if face.Weight == 400 {
				naskh = face
			}
		case "Droid Sans Fallback":
			droid = face
		}
	}
	if naskh == nil || droid == nil {
		t.Fatal("no Noto Naskh Arabic or Droid Sans Fallback")
	}
	for _, c := range []struct {
		info   *svg.FaceInfo
		family string
	}{{naskh, "DejaVu Sans"}, {droid, "MS Gothic"}} {
		info := *c.info
		info.Families = []svg.FontFamilyName{{Name: c.family, Language: 0x0409}}
		fc.db.PushFaceInfo(info)
	}
	tests := []struct {
		r        rune
		lang     string
		fallback string
		exp      string
	}{
		{'漢', "ja", "auto", "MS Mincho"},
		{'漢', "ja", "browser", "MS Gothic"},
		{'漢', "", "browser", "MS Gothic"},
		{'漢', "zh-CN", "browser", "Microsoft YaHei"},
		{'가', "ko", "browser", "Malgun Gothic"},
		{'ب', "ar", "auto", "Noto Naskh Arabic"},
		{'ب', "ar", "browser", "DejaVu Sans"},
	}
	for _, test := range tests {
		style := eastAsianStyleOf(fc, test.lang, "serif")
		style.Set("font_fallback", String(test.fallback))
		m := fc.newFontmap(style)
		if got := familyOf(t, fc, m.byFace[m.ResolveFace(test.r)]); got != test.exp {
			t.Errorf("%q in %s with %s: expected %s, got %s", test.r, test.lang, test.fallback, test.exp, got)
		}
	}
}

// TestBrowserHangingSpace checks that the ideographic spaces (U+3000) at
// the end of a wrapped line have no width with -ivy-line-normal: browser,
// as Chromium hangs them in gutenberg/epub/pg24264-images-3.epub, and that
// they keep their width otherwise, as in Pango.
func TestBrowserHangingSpace(t *testing.T) {
	fc := eastAsianConfig(t, false)
	for _, test := range []struct {
		mode string
		hang bool
	}{
		{"browser", true},
		{"auto", false},
	} {
		style := eastAsianStyleOf(fc, "zh", "Droid Sans Fallback")
		style.Set("font_size", Float(10))
		style.Set("line_normal", String(test.mode))
		// two characters and two ideographic spaces of 10px, in a line
		// of 25px
		width := 25.0
		layout := CreateLayout("第一　　回目", style, &width, 0)
		line, next, ok := layout.FirstLine()
		if !ok || next != len("第一　　") {
			t.Fatalf("%s: expected a break after the spaces, got %d %t", test.mode, next, ok)
		}
		if want := map[bool]float64{true: 20, false: 40}[test.hang]; !closeTo(line.Width, want) {
			t.Errorf("%s: expected a width of %v, got %v", test.mode, want, line.Width)
		}
	}
}

// TestBrowserBreakBeforeIdeographicSpace checks that a line breaks after a
// space and before the ideographic spaces (U+3000) that follow it, also when
// the ideographic spaces fit, as Chromium breaks the line feed before a
// paragraph of gutenberg/epub/pg24264-images-3.epub. The ideographic spaces
// then start the next line. Without the space, they hang.
func TestBrowserBreakBeforeIdeographicSpace(t *testing.T) {
	fc := eastAsianConfig(t, false)
	for _, test := range []struct {
		text  string
		width float64
		next  int
	}{
		{"第一 　　回目", 25, len("第一 ")},
		{"第一　　回目", 25, len("第一　　")},
		// the ideographic spaces fit
		{"第 　　回目", 35, len("第 ")},
	} {
		style := eastAsianStyleOf(fc, "zh", "Droid Sans Fallback")
		style.Set("font_size", Float(10))
		style.Set("line_normal", String("browser"))
		layout := CreateLayout(test.text, style, &test.width, 0)
		if _, next, ok := layout.FirstLine(); !ok || next != test.next {
			t.Errorf("%q: expected a break at %d, got %d %t", test.text, test.next, next, ok)
		}
	}
}
