// This file is not a port. It tests the narrow substitute of D110, which
// upstream does not have.

package layout

import (
	"context"
	"image"
	"image/color"
	"math"
	"testing"
	"testing/fstest"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

// narrowRuns returns the glyph runs of the first line of text in the
// family, at 20px, with the fonts of fc.
func narrowRuns(t *testing.T, fc *FontConfiguration, family, text string) []GlyphRun {
	t.Helper()
	style := eastAsianStyleOf(fc, "", family)
	style.Set("font_size", Float(20))
	line, _, _ := CreateLayout(text, style, nil, 0).FirstLine()
	return line.GlyphRuns()
}

// runsWidth returns the sum of the advances of the glyphs of runs.
func runsWidth(runs []GlyphRun) float64 {
	w := 0.0
	for _, run := range runs {
		for _, g := range run.Glyphs {
			w += g.Advance
		}
	}
	return w
}

// TestNarrowSubstitute checks that Arial Narrow, without the font and
// without its alias, takes Liberation Sans at 0.82 of its width: the
// advances of its glyphs are 0.82 of the advances of Arial, and its runs
// carry the scale for the drawing (D110).
func TestNarrowSubstitute(t *testing.T) {
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	fc := NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
	const text = "Office documents name Arial Narrow"
	for _, family := range []string{"Arial Narrow", "ARIAL NARROW"} {
		narrow := narrowRuns(t, fc, family, text)
		arial := narrowRuns(t, fc, "Arial", text)
		if len(narrow) == 0 || len(arial) == 0 {
			t.Fatalf("%s: no glyphs", family)
		}
		if got := familyOf(t, fc, narrow[0].Font); got != "Liberation Sans" {
			t.Errorf("%s: expected Liberation Sans, got %s", family, got)
		}
		for _, run := range narrow {
			if run.WidthScale != 0.82 {
				t.Errorf("%s: expected a width scale of 0.82, got %g", family, run.WidthScale)
			}
		}
		for _, run := range arial {
			if run.WidthScale != 1 {
				t.Errorf("Arial: expected a width scale of 1, got %g", run.WidthScale)
			}
		}
		w, aw := runsWidth(narrow), runsWidth(arial)
		if math.Abs(w-0.82*aw) > 1e-6 {
			t.Errorf("%s: expected a width of %g, 0.82 of Arial, got %g", family, 0.82*aw, w)
		}
	}
}

// TestNarrowSubstituteAlias checks that the alias of Arial Narrow among
// the fonts of the system, Nimbus Sans Narrow, comes before the narrow
// substitute, and draws at its own width.
func TestNarrowSubstituteAlias(t *testing.T) {
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	db = db.Clone()
	var sans *svg.FaceInfo
	for face := range db.Faces() {
		if face.PostScriptName == "LiberationSans" {
			sans = face
		}
	}
	if sans == nil {
		t.Fatal("no Liberation Sans")
	}
	info := *sans
	info.Families = []svg.FontFamilyName{{Name: "Nimbus Sans Narrow", Language: 0x0409}}
	db.PushFaceInfo(info)
	fc := NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
	runs := narrowRuns(t, fc, "Arial Narrow", "Arial Narrow")
	if len(runs) == 0 {
		t.Fatal("no glyphs")
	}
	if got := familyOf(t, fc, runs[0].Font); got != "Nimbus Sans Narrow" {
		t.Errorf("expected Nimbus Sans Narrow, got %s", got)
	}
	if s := runs[0].WidthScale; s != 1 {
		t.Errorf("expected a width scale of 1, got %g", s)
	}
}

// inkSize returns the width and the height of the dark pixels of img.
func inkSize(img image.Image) (int, int) {
	r := img.Bounds()
	x0, x1, y0, y1 := r.Max.X, r.Min.X-1, r.Max.Y, r.Min.Y-1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if g, _, _, _ := img.At(x, y).RGBA(); g < 0x8000 {
				x0, x1 = min(x0, x), max(x1, x)
				y0, y1 = min(y0, y), max(y1, y)
			}
		}
	}
	return max(x1-x0+1, 0), max(y1-y0+1, 0)
}

// renderGlyph renders the glyph W at 200px in the family, with the fonts
// of the module github.com/xo/ivy/fonts.
func renderGlyph(t *testing.T, family string) image.Image {
	t.Helper()
	fsys := fstest.MapFS{"a.html": &fstest.MapFile{Data: []byte(`<p>W</p>`)}}
	style := `@page { size: 300px 260px; margin: 10px } body { margin: 0; font: 200px ` + family + ` }`
	b := NewBook(Source{FS: fsys, Documents: []string{"a.html"}, StyleSheets: []string{style}}, BookOptions{FontFiles: officeFonts(t)})
	p, err := b.Page(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(context.Background(), p, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// TestNarrowSubstituteDraw checks that the drawing scales the outline of a
// glyph of Arial Narrow across, so that its ink is 0.82 of the ink of the
// glyph of Arial, and that the height of the ink does not change (D110).
func TestNarrowSubstituteDraw(t *testing.T) {
	narrow, nh := inkSize(renderGlyph(t, "'Arial Narrow'"))
	arial, ah := inkSize(renderGlyph(t, "Arial"))
	if arial == 0 {
		t.Fatal("no ink")
	}
	if ratio := float64(narrow) / float64(arial); math.Abs(ratio-0.82) > 0.01 {
		t.Errorf("expected the ink of Arial Narrow at 0.82 of Arial, got %d / %d = %.3f", narrow, arial, ratio)
	}
	if nh != ah {
		t.Errorf("expected the ink of Arial Narrow as high as Arial, got %d and %d", nh, ah)
	}
}

// TestNarrowSubstituteOthers checks that a family without a narrow
// substitute keeps the width of its face, such as an East Asian font that
// takes another East Asian face.
func TestNarrowSubstituteOthers(t *testing.T) {
	fc := eastAsianConfig(t, true)
	for _, family := range []string{"SimHei", "Arial", "Comic Sans MS"} {
		if _, scales, _ := fc.scaledChain(eastAsianStyleOf(fc, "", family)); scales != nil {
			t.Errorf("%s: expected no scale, got %v", family, scales)
		}
	}
	runs := narrowRuns(t, fc, "SimHei", "家家业务")
	if w := runsWidth(runs); w != 80 {
		t.Errorf("SimHei: expected a width of 80, got %g", w)
	}
}

// TestNamedExtents checks that a face that draws a font of the table of
// D111 in its place, through the narrow substitute or an alias, gives the
// line the ascent and the descent of the named font, and that a face of
// the family and the fallback of a browser keep the metrics of the face
// (D110). Arial Narrow has an ascent of 1916 and a descent of 434 in 2048
// units of the em, where Liberation Sans has 1854 and 434.
func TestNamedExtents(t *testing.T) {
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	db = db.Clone()
	var sans *svg.FaceInfo
	for face := range db.Faces() {
		if face.PostScriptName == "LiberationSans" {
			sans = face
		}
	}
	if sans == nil {
		t.Fatal("no Liberation Sans")
	}
	info := *sans
	info.Families = []svg.FontFamilyName{{Name: "Nimbus Sans Narrow", Language: 0x0409}}
	db.PushFaceInfo(info)
	fc := NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
	for _, tt := range []struct {
		family, fallback string
		ascent           float64
	}{
		{"Arial Narrow", "auto", 1916},
		{"Nimbus Sans Narrow", "auto", 1854},
		{"Liberation Sans", "auto", 1854},
		{"Arial Narrow", "browser", 1854},
	} {
		style := eastAsianStyleOf(fc, "", tt.family)
		style.Set("font_size", Float(2048))
		style.Set("font_fallback", String(tt.fallback))
		line, _, _ := CreateLayout("Arial", style, nil, 0).FirstLine()
		if math.Abs(line.Ascent-tt.ascent) > 1e-6 || math.Abs(line.Height-tt.ascent-434) > 1e-6 {
			t.Errorf("%s, %s: expected an ascent of %g and a height of %g, got %g and %g",
				tt.family, tt.fallback, tt.ascent, tt.ascent+434, line.Ascent, line.Height)
		}
	}
}
