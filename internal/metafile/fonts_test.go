package metafile

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"unicode/utf16"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/gowemf"
)

// officeFonts returns the folder of the module github.com/xo/ivy/fonts. The
// main module cannot import that module, so the test reads its files.
func officeFonts(t *testing.T) ivy.Config {
	t.Helper()
	dir := filepath.Join("..", "..", "fonts")
	if _, err := os.Stat(filepath.Join(dir, "carlito")); err != nil {
		t.Skip("the fonts of github.com/xo/ivy/fonts are missing:", err)
	}
	return ivy.Config{Fonts: os.DirFS(dir)}
}

func TestFontsSubstitute(t *testing.T) {
	cfg := officeFonts(t)
	for _, c := range []struct {
		name, want string
	}{
		{"Calibri", "Carlito"},
		{"Arial", "Liberation Sans"},
		{"Times New Roman", "Liberation Serif"},
		// an unknown face takes the generic sans-serif family, which is
		// Liberation Sans with the fonts module (D28)
		{"Unknown Face", "Liberation Sans"},
	} {
		f, scale := newFontSet(nil, cfg).face(gowemf.FontRequest{FaceName: c.name})
		if f == nil || f.family != c.want || scale != 1 {
			t.Errorf("%s: expected %s, got %+v", c.name, c.want, f)
		}
	}
	// without the fonts of the program, the Go fonts draw the text
	if f, _ := newFontSet(nil, ivy.Config{}).face(gowemf.FontRequest{FaceName: "Calibri"}); f == nil || f.family != "Go" {
		t.Errorf("expected Go without Config.Fonts, got %+v", f)
	}
	// the pictures share the fonts of the same files
	if first, second := fontdb.Of(cfg), fontdb.Of(cfg); first != second {
		t.Error("expected one database for the same fonts")
	}
}

// TestFontsNarrow checks that Arial Narrow takes Liberation Sans at 0.82
// of its width, without the font and its alias, and that the glyphs of a
// run take the scale (D110).
func TestFontsNarrow(t *testing.T) {
	fs := newFontSet(nil, officeFonts(t))
	f, scale := fs.face(gowemf.FontRequest{FaceName: "Arial Narrow"})
	if f == nil || f.family != "Liberation Sans" || scale != 0.82 {
		t.Fatalf("expected Liberation Sans at 0.82, got %+v at %g", f, scale)
	}
	b := &backend{pic: &Picture{fonts: fs}}
	narrow, ok := b.font(gowemf.FontRequest{FaceName: "Arial Narrow", Height: -10})
	if !ok || narrow.scaleX != 0.82 {
		t.Errorf("expected a scale of 0.82, got %g %t", narrow.scaleX, ok)
	}
	arial, _ := b.font(gowemf.FontRequest{FaceName: "Arial", Height: -10})
	run := gowemf.TextRun{Text: utf16.Encode([]rune("Narrow"))}
	_, na, _ := narrow.glyphs(run)
	_, aa, _ := arial.glyphs(run)
	for i := range na {
		if math.Abs(na[i]-0.82*aa[i]) > 1e-4 {
			t.Errorf("%d: expected an advance of %g, got %g", i, 0.82*aa[i], na[i])
		}
	}
	// a width of the request sets the scale of any face
	if w, _ := b.font(gowemf.FontRequest{FaceName: "Arial Narrow", Height: -10, Width: 4}); math.Abs(float64(w.scaleX*w.avg*w.em)-4) > 1e-4 {
		t.Errorf("expected an average width of 4, got %g", w.scaleX*w.avg*w.em)
	}
}

// TestFontsWindowsWidth checks that the face of the generic family that
// draws a narrower font of Windows takes the width of that font, and that
// a wider font and a font that the program has keep the width of their
// face (D111).
func TestFontsWindowsWidth(t *testing.T) {
	fs := newFontSet(nil, officeFonts(t))
	for _, c := range []struct {
		name  string
		scale float32
	}{
		// 834 / 904 of the width of Liberation Sans
		{"Gill Sans MT", 0.922},
		// 793 / 822 of the width of Liberation Serif
		{"Garamond", 0.965},
		{"Verdana", 1},
		{"Calibri", 1},
		{"Unknown Face", 1},
	} {
		f, scale := fs.face(gowemf.FontRequest{FaceName: c.name})
		if f == nil || math.Abs(float64(scale-c.scale)) > 0.001 {
			t.Errorf("%s: expected a scale of %g, got %+v at %g", c.name, c.scale, f, scale)
		}
	}
}

func TestFontsLimits(t *testing.T) {
	fsys := fstest.MapFS{
		"a/bad.ttf":  {Data: []byte("not a font")},
		"a/note.txt": {Data: []byte("text")},
	}
	// a file that is not a font is left out, and the Go fonts stay
	db := fontdb.Of(ivy.Config{Fonts: fsys})
	if f, _ := (&fontSet{db: db}).face(gowemf.FontRequest{FaceName: "Arial"}); f == nil || f.family != "Go" {
		t.Errorf("expected Go, got %+v", f)
	}
}
