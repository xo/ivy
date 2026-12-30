package fontdb

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage/svg"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/xo/ivy"
)

// repoFonts returns the fonts of the module github.com/xo/ivy/fonts, from
// its folder in the repository. It skips the test when the folder is not
// there, such as in the module cache.
func repoFonts(t *testing.T) (*svg.FontDatabase, int) {
	t.Helper()
	const dir = "../../fonts"
	if _, err := os.Stat(dir + "/droid/DroidSansFallback.ttf"); err != nil {
		t.Skipf("no fonts module: %v", err)
	}
	return Load(os.DirFS(dir), false, ivy.Limits{}.WithDefaults(), testLogger())
}

// postScriptName returns the PostScript name of the face id of db.
func postScriptName(t *testing.T, db *svg.FontDatabase, id svg.FontKey) string {
	t.Helper()
	face, ok := db.Face(id)
	if !ok {
		t.Fatalf("no face %d", id)
	}
	return face.PostScriptName
}

// TestFamilyCandidates checks the families that a font name can name.
func TestFamilyCandidates(t *testing.T) {
	tests := []struct {
		name string
		exp  []string
	}{
		{"Arial", []string{"Arial"}},
		{"ArialMT", []string{"ArialMT", "Arial"}},
		{"Arial,Bold", []string{"Arial,Bold", "Arial"}},
		{"Arial-BoldMT", []string{"Arial-BoldMT", "Arial"}},
		{"TimesNewRomanPSMT", []string{"TimesNewRomanPSMT", "TimesNewRoman", "Times New Roman"}},
		{"TimesNewRomanPS-BoldItalicMT", []string{"TimesNewRomanPS-BoldItalicMT", "TimesNewRomanPS", "TimesNewRoman", "Times New Roman"}},
		{"CourierNewPSMT", []string{"CourierNewPSMT", "CourierNew", "Courier New"}},
		{"MS-Mincho", []string{"MS-Mincho", "MS"}},
		{"Times New Roman", []string{"Times New Roman"}},
	}
	for _, test := range tests {
		if got := familyCandidates(test.name); !slices.Equal(got, test.exp) {
			t.Errorf("%s: expected %q, got: %q", test.name, test.exp, got)
		}
	}
}

// TestFind checks that Find finds a font by the name that a document gives,
// or its substitute, among the fonts of the module github.com/xo/ivy/fonts.
func TestFind(t *testing.T) {
	db, _ := repoFonts(t)
	tests := []struct {
		name   string
		weight uint16
		italic bool
		exp    string
	}{
		{"ArialMT", 400, false, "LiberationSans"},
		{"Arial,Bold", 700, false, "LiberationSans-Bold"},
		{"Helvetica-Oblique", 400, true, "LiberationSans-Italic"},
		{"TimesNewRomanPS-BoldItalicMT", 700, true, "LiberationSerif-BoldItalic"},
		{"CourierNewPSMT", 400, false, "LiberationMono"},
		{"Calibri", 400, false, "Carlito-Regular"},
		{"Cambria-Bold", 700, false, "Caladea-Bold"},
		{"Carlito-Italic", 400, true, "Carlito-Italic"},
		{"LiberationSerif", 400, false, "LiberationSerif"},
		{"Droid Sans Fallback", 400, false, "DroidSansFallback"},
		{"IRMitra", 400, false, "IRMitra"},
		{"Literata", 700, false, "Literata-Bold"},
		{"B Lotus", 400, false, "IRLotus"},
		{"B Lotus", 700, false, "IRLotus-Bold"},
		{"MS PGothic", 400, false, "Konatu"},
		{"ＭＳ Ｐゴシック", 400, false, "Konatu"},
		{"Konatu", 700, false, "Konatu"},
		{"DejaVu Sans", 400, false, "DejaVuSans"},
		{"DejaVu Sans", 700, false, "DejaVuSans-Bold"},
		{"DejaVu Sans", 400, true, "DejaVuSans-Oblique"},
		{"DejaVu Sans", 700, true, "DejaVuSans-BoldOblique"},
		{"DejaVuSans-Bold", 700, false, "DejaVuSans-Bold"},
		{"DejaVu Sans Condensed", 400, false, "DejaVuSansCondensed"},
		{"DejaVu Sans Condensed", 700, false, "DejaVuSansCondensed-Bold"},
		{"DejaVu Sans Condensed", 400, true, "DejaVuSansCondensed-Oblique"},
		{"DejaVu Sans Condensed", 700, true, "DejaVuSansCondensed-BoldOblique"},
		{"DejaVu Sans Semi-Condensed", 400, false, "DejaVuSansCondensed"},
	}
	for _, test := range tests {
		id, ok := Find(db, test.name, test.weight, test.italic)
		if !ok {
			t.Errorf("%s: expected %s, found nothing", test.name, test.exp)
			continue
		}
		if got := postScriptName(t, db, id); got != test.exp {
			t.Errorf("%s: expected %s, got: %s", test.name, test.exp, got)
		}
	}
	for _, name := range []string{"", "SegoeUI", "MS-Mincho", "KozMinPr6N-Regular", "Liberation Sans Condensed", "DejaVu Sans Expanded"} {
		if id, ok := Find(db, name, 400, false); ok {
			t.Errorf("%q: expected nothing, got: %s", name, postScriptName(t, db, id))
		}
	}
}

// TestStretchFamily checks the family and the stretch of a family name
// that ends in the name of a width.
func TestStretchFamily(t *testing.T) {
	tests := []struct {
		name    string
		family  string
		stretch svg.FontStretch
		ok      bool
	}{
		{"DejaVu Sans Condensed", "DejaVu Sans", svg.FontStretchCondensed, true},
		{"Roboto Semi Condensed", "Roboto", svg.FontStretchSemiCondensed, true},
		{"Roboto Semi-Condensed", "Roboto", svg.FontStretchSemiCondensed, true},
		{"Fira Sans Extra Condensed", "Fira Sans", svg.FontStretchExtraCondensed, true},
		{"Univers Expanded", "Univers", svg.FontStretchExpanded, true},
		{"Condensed", "", 0, false},
		{"DejaVu Sans", "", 0, false},
		{"Arial Narrow", "", 0, false},
	}
	for _, test := range tests {
		family, stretch, ok := StretchFamily(test.name)
		if family != test.family || stretch != test.stretch || ok != test.ok {
			t.Errorf("%s: expected %q, %v, %v, got: %q, %v, %v", test.name, test.family, test.stretch, test.ok, family, stretch, ok)
		}
	}
}

// TestFindAlias checks that Find takes the alias of a font that the
// database does not hold, and the font itself when the database holds it.
func TestFindAlias(t *testing.T) {
	db := fakeDB(
		[]svg.FontFamilyName{{Name: "URW Gothic", Language: lcidEnglish}},
	)
	id, ok := Find(db, "Century Gothic", 400, false)
	if !ok || id != 0 {
		t.Errorf("expected URW Gothic for Century Gothic, got: %d %t", id, ok)
	}
	db.PushFaceInfo(fakeFace(svg.FontFamilyName{Name: "Century Gothic", Language: lcidEnglish}))
	id, ok = Find(db, "Century Gothic", 400, false)
	if !ok || id != 1 {
		t.Errorf("expected Century Gothic, got: %d %t", id, ok)
	}
	if alias, ok := Alias(" CENTURY GOTHIC "); !ok || alias != "URW Gothic" {
		t.Errorf("expected URW Gothic, got: %q %t", alias, ok)
	}
	if alias, ok := Alias("Arial Narrow"); !ok || alias != "Nimbus Sans Narrow" {
		t.Errorf("expected Nimbus Sans Narrow, got: %q %t", alias, ok)
	}
	if alias, ok := Alias("Century Schoolbook"); !ok || alias != "C059" {
		t.Errorf("expected C059, got: %q %t", alias, ok)
	}
	if alias, ok := Alias("Arial"); ok {
		t.Errorf("expected no alias for Arial, got: %q", alias)
	}
}

// TestFindNarrow checks that FindScaled draws Arial Narrow with Liberation
// Sans at 0.82 of its width when the database holds neither Arial Narrow
// nor its alias, and that the alias and the font itself come first (D110).
func TestFindNarrow(t *testing.T) {
	db := fakeDB(
		[]svg.FontFamilyName{{Name: "Liberation Sans", Language: lcidEnglish}},
	)
	for _, name := range []string{"Arial Narrow", "ArialNarrow", "ArialNarrow-Bold"} {
		id, scale, ok := FindScaled(db, name, 400, false)
		if !ok || id != 0 || scale != 0.82 {
			t.Errorf("%s: expected Liberation Sans at 0.82, got: %d %g %t", name, id, scale, ok)
		}
	}
	if id, scale, ok := FindScaled(db, "Arial", 400, false); !ok || id != 0 || scale != 1 {
		t.Errorf("Arial: expected Liberation Sans at 1, got: %d %g %t", id, scale, ok)
	}
	if id, ok := Find(db, "Arial Narrow", 400, false); !ok || id != 0 {
		t.Errorf("Find: expected Liberation Sans for Arial Narrow, got: %d %t", id, ok)
	}
	db.PushFaceInfo(fakeFace(svg.FontFamilyName{Name: "Nimbus Sans Narrow", Language: lcidEnglish}))
	if id, scale, ok := FindScaled(db, "Arial Narrow", 400, false); !ok || id != 1 || scale != 1 {
		t.Errorf("expected Nimbus Sans Narrow at 1, got: %d %g %t", id, scale, ok)
	}
	db.PushFaceInfo(fakeFace(svg.FontFamilyName{Name: "Arial Narrow", Language: lcidEnglish}))
	if id, scale, ok := FindScaled(db, "ArialNarrow", 400, false); !ok || id != 2 || scale != 1 {
		t.Errorf("expected Arial Narrow at 1, got: %d %g %t", id, scale, ok)
	}
}

// TestCovering checks that Covering finds Droid Sans Fallback of the module
// github.com/xo/ivy/fonts for a character of each CJK collection, and
// nothing in the Go fonts.
func TestCovering(t *testing.T) {
	db, first := repoFonts(t)
	for _, r := range []rune{'あ', '这', '這', '한'} {
		id, ok := Covering(db, first, r)
		if !ok {
			t.Errorf("%q: expected Droid Sans Fallback, found nothing", r)
			continue
		}
		if got := postScriptName(t, db, id); got != "DroidSansFallback" {
			t.Errorf("%q: expected DroidSansFallback, got: %s", r, got)
		}
	}
	if id, ok := Covering(db, first, 'A'); !ok || id >= svg.FontKey(first) {
		t.Errorf("'A': expected a face of the font files, got: %d, %v", id, ok)
	}
	// The layout looks for the fallback of a character with the selector
	// of okage, after the faces of the style, such as Carlito for Calibri.
	carlito, ok := Find(db, "Calibri", 700, false)
	if !ok {
		t.Fatal("expected Carlito")
	}
	if id, ok := db.SelectFallback('漢', nil, []svg.FontKey{carlito}); !ok ||
		postScriptName(t, db, id) != "DroidSansFallback" {
		t.Errorf("expected the selector of the layout to find DroidSansFallback, got: %d, %v", id, ok)
	}
	if id, ok := Covering(Default(), 0, 'あ'); ok {
		t.Errorf("expected no Go font to draw 'あ', got: %d", id)
	}
}

// TestCoveringNoto checks that Covering finds the regular face of a family
// of Noto of the module github.com/xo/ivy/fonts, that Styled gives its bold
// face, and that the selector of the layout finds a face of Noto (D74).
func TestCoveringNoto(t *testing.T) {
	db, first := repoFonts(t)
	for r, want := range map[rune]string{'ب': "NotoNaskhArabic", 'क': "NotoSansDevanagari", 'ก': "NotoSansThai"} {
		id, ok := Covering(db, first, r)
		if !ok {
			t.Errorf("%q: expected %s, found nothing", r, want)
			continue
		}
		if got := postScriptName(t, db, id); got != want+"-Regular" {
			t.Errorf("%q: expected %s-Regular, got: %s", r, want, got)
		}
		bold, ok := Styled(db, id, 700, false)
		if !ok {
			t.Errorf("%q: expected the bold face of %s", r, want)
			continue
		}
		if got := postScriptName(t, db, bold); got != want+"-Bold" {
			t.Errorf("%q: expected %s-Bold, got: %s", r, want, got)
		}
	}
	// Liberation draws Hebrew, so a face of DejaVu Sans, which also draws
	// it, does not take its place (D114).
	if id, ok := Covering(db, first, 'א'); !ok || !strings.HasPrefix(postScriptName(t, db, id), "Liberation") {
		t.Errorf("'א': expected a face of Liberation, got: %d, %v", id, ok)
	}
	carlito, ok := Find(db, "Calibri", 400, false)
	if !ok {
		t.Fatal("expected Carlito")
	}
	if id, ok := db.SelectFallback('ب', nil, []svg.FontKey{carlito}); !ok ||
		!strings.HasPrefix(postScriptName(t, db, id), "NotoNaskhArabic") {
		t.Errorf("expected the selector of the layout to find NotoNaskhArabic, got: %d, %v", id, ok)
	}
}

// TestDraws checks that Draws reads the character map of a face, and that
// a table cmap that ends past the data draws nothing.
func TestDraws(t *testing.T) {
	db := svg.NewFontDatabase()
	ids := db.LoadFontData(bytes.Clone(goregular.TTF))
	if len(ids) != 1 {
		t.Fatalf("expected one face of Go Regular, got: %d", len(ids))
	}
	if !Draws(db, ids[0], 'a') {
		t.Error("expected Go Regular to draw 'a'")
	}
	if Draws(db, ids[0], 'あ') {
		t.Error("expected Go Regular not to draw 'あ'")
	}
	if Draws(db, ids[0]+1, 'a') {
		t.Error("expected no face after Go Regular")
	}
	data := bytes.Clone(goregular.TTF)
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		rec := 12 + 16*i
		if string(data[rec:rec+4]) == "cmap" {
			binary.BigEndian.PutUint32(data[rec+12:], 0xFFFFFFF0)
		}
	}
	db = svg.NewFontDatabase()
	ids = db.LoadFontData(data)
	if len(ids) == 1 && Draws(db, ids[0], 'a') {
		t.Error("expected no character in a table cmap that ends past the data")
	}
}

// TestGenericFamilies checks that the fonts module gives the generic
// families, as LibreOffice and calibre use them, and that the Go fonts stay
// the generic families without it.
func TestGenericFamilies(t *testing.T) {
	db, _ := repoFonts(t)
	for kind, exp := range map[svg.FontFamilyKind]string{
		svg.FontFamilySerif:     "Liberation Serif",
		svg.FontFamilySansSerif: "Liberation Sans",
		svg.FontFamilyMonospace: "Liberation Mono",
		svg.FontFamilyCursive:   "Go",
	} {
		if got := db.FamilyName(svg.FontFamily{Kind: kind}); got != exp {
			t.Errorf("generic family %v: expected %q, got: %q", kind, exp, got)
		}
	}
	if got := Default().FamilyName(svg.FontFamily{Kind: svg.FontFamilySerif}); got != "Go" {
		t.Errorf("default serif: expected %q, got: %q", "Go", got)
	}
}
