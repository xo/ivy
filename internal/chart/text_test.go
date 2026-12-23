package chart

import (
	"context"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// runRecorder is a device that keeps the runs of glyphs.
type runRecorder struct {
	display.List
	runs []display.GlyphRun
}

// FillGlyphs satisfies the display.Device interface.
func (r *runRecorder) FillGlyphs(run display.GlyphRun, shader okage.Shader) {
	r.runs = append(r.runs, run)
	r.List.FillGlyphs(run, shader)
}

// TestTextRuns checks that a label gives its text and the character of
// each glyph, for a writer of PDF (D58).
func TestTextRuns(t *testing.T) {
	tx := newTexter(fontdb.Default(), "Go")
	rec := &runRecorder{}
	st := textStyle{size: 10, color: color.NRGBA{A: 255}}
	tx.draw(rec, block{lines: []string{"Café 12", "Total"}, st: st}, 0, 0, alignStart, alignStart, 0)
	if len(rec.runs) != 2 {
		t.Fatalf("expected a run for each line, got %d", len(rec.runs))
	}
	run := rec.runs[0]
	if run.Text != "Café 12" || !run.TextRanges() {
		t.Fatalf("expected the text of the first line with valid ranges, got %q", run.Text)
	}
	got := make([][2]int, 0, len(run.Glyphs))
	for _, g := range run.Glyphs {
		got = append(got, [2]int{g.Start, g.End})
	}
	want := [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 5}, {5, 6}, {6, 7}, {7, 8}}
	if !slices.Equal(got, want) {
		t.Errorf("expected the ranges %v, got %v", want, got)
	}
	if _, ok := run.Face.Source(); !ok {
		t.Error("expected the face to have a source")
	}
	if rec.runs[1].Text != "Total" {
		t.Errorf("expected the text of the second line, got %q", rec.runs[1].Text)
	}
}

// TestTextNarrow checks that a label in Arial Narrow, without the font and
// its alias, takes Liberation Sans at 0.82 of its width: its advances, and
// the scale of its run for the outlines (D110).
func TestTextNarrow(t *testing.T) {
	dir := filepath.Join("..", "..", "fonts")
	if _, err := os.Stat(filepath.Join(dir, "liberation")); err != nil {
		t.Skip("the fonts of github.com/xo/ivy/fonts are missing:", err)
	}
	db := fontdb.Of(ivy.Config{Fonts: os.DirFS(dir)})
	st := textStyle{size: 10, color: color.NRGBA{A: 255}}
	narrow, arial := newTexter(db, "Arial Narrow"), newTexter(db, "Arial")
	if f := narrow.family; f.name != "Liberation Sans" || f.scale != 0.82 {
		t.Fatalf("expected Liberation Sans at 0.82, got %+v", f)
	}
	nw, aw := narrow.width("Revenue 2024", st), arial.width("Revenue 2024", st)
	if math.Abs(nw-0.82*aw) > 1e-3 {
		t.Errorf("expected a width of %g, got %g", 0.82*aw, nw)
	}
	rec := &runRecorder{}
	narrow.draw(rec, block{lines: []string{"Revenue"}, st: st}, 0, 0, alignStart, alignStart, 0)
	if len(rec.runs) != 1 || rec.runs[0].Transform != okage.TransformFromScale(0.82, 1) {
		t.Errorf("expected a run scaled to 0.82 across, got %+v", rec.runs)
	}
}

// TestTextWindowsWidth checks that a label in a narrower font of Windows
// that the program lacks takes the sans serif family at the width of that
// font, and that a wider font keeps the width of the family (D111).
func TestTextWindowsWidth(t *testing.T) {
	dir := filepath.Join("..", "..", "fonts")
	if _, err := os.Stat(filepath.Join(dir, "liberation")); err != nil {
		t.Skip("the fonts of github.com/xo/ivy/fonts are missing:", err)
	}
	db := fontdb.Of(ivy.Config{Fonts: os.DirFS(dir)})
	// 834 / 904 of the width of Liberation Sans
	if f := newTexter(db, "Gill Sans MT").family; f.name != "Liberation Sans" || math.Abs(f.scale-0.922) > 0.001 {
		t.Errorf("expected Liberation Sans at 0.922, got %+v", f)
	}
	for _, name := range []string{"Verdana", "Calibri", "Unknown Face"} {
		if f := newTexter(db, name).family; f.scale != 1 {
			t.Errorf("%s: expected a scale of 1, got %+v", name, f)
		}
	}
}

// TestRichTitle checks that each run of the rich text of the title of a
// chart and of the title of an axis keeps its own style, as a label of
// rich text does. The lines of the title of an axis join with a space.
func TestRichTitle(t *testing.T) {
	axes := strings.Replace(categoryAxes, `<c:axPos val="b"/>`, `<c:axPos val="b"/><c:title><c:tx><c:rich><a:bodyPr/>`+
		`<a:p><a:r><a:rPr b="0"/><a:t>Age</a:t></a:r></a:p><a:p><a:r><a:rPr b="1"/><a:t>in years</a:t></a:r></a:p>`+
		`</c:rich></c:tx></c:title>`, 1)
	xml := chartXML(`Audit </a:t></a:r><a:r><a:t>Areas`, `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		ser(0, "S", "", strCache("A", "x", "y"), "3", "5")+axisRefs+`</c:barChart>`, axes, "")
	xml = []byte(strings.Replace(string(xml), `<a:r><a:t>Audit `, `<a:r><a:rPr b="0"/><a:t>Audit `, 1))
	c, err := Parse(xml, Options{Fonts: fontdb.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.titleSpans) != 1 || len(c.titleSpans[0]) != 2 || !slices.Equal(c.title, []string{"Audit Areas"}) {
		t.Fatalf("expected a title of two runs, got %q %+v", c.title, c.titleSpans)
	}
	if !c.titleText.bold {
		t.Errorf("expected the bold of the body as the style of the title, got %+v", c.titleText)
	}
	if c.cat.title != "Age in years" || len(c.cat.titleSpans) != 2 {
		t.Fatalf("expected an axis title of two runs on one line, got %q %+v", c.cat.title, c.cat.titleSpans)
	}
	rec := &runRecorder{}
	r, _ := okage.RectFromXYWH(0, 0, 400, 300)
	if err := c.Draw(context.Background(), rec, r); err != nil {
		t.Fatal(err)
	}
	faces := map[string]*font.Face{}
	for _, run := range rec.runs {
		faces[run.Text] = run.Face
	}
	for _, pair := range [][2]string{{"Audit ", "Areas"}, {"Age ", "in years"}} {
		a, b := faces[pair[0]], faces[pair[1]]
		if a == nil || b == nil || a == b {
			t.Errorf("expected %q and %q in two faces, got the faces %p and %p", pair[0], pair[1], a, b)
		}
	}
}

// strokeRecorder counts the paths that a device strokes.
type strokeRecorder struct {
	display.List
	strokes int
}

// StrokePath satisfies the display.Device interface.
func (r *strokeRecorder) StrokePath(p *okage.Path, st okage.Stroke, shader okage.Shader) {
	r.strokes++
	r.List.StrokePath(p, st, shader)
}

// TestSyntheticBold checks that the bold text of a family without a bold
// face draws in a synthetic bold, as PowerPoint draws the bold labels in
// Lucida Sans Unicode of page 5 of
// poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx, and that
// its regular text does not.
func TestSyntheticBold(t *testing.T) {
	db := svg.NewFontDatabase()
	db.LoadFontData(goregular.TTF)
	tx := newTexter(db, "Go")
	for _, tc := range []struct {
		bold bool
		want int
	}{{false, 0}, {true, 1}} {
		rec := &strokeRecorder{}
		st := textStyle{size: 10, bold: tc.bold, color: color.NRGBA{A: 255}}
		tx.draw(rec, block{lines: []string{"80"}, st: st}, 0, 0, alignStart, alignStart, 0)
		if rec.strokes != tc.want {
			t.Errorf("bold %v: expected %d strokes, got %d", tc.bold, tc.want, rec.strokes)
		}
	}
}

// TestVisual checks the order in which a line with text from right to left
// is drawn: the Hebrew letters from right to left, a number and a Latin
// word from left to right inside them, and the mirrored brackets.
func TestVisual(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"abc", "abc"},
		{"שלום", "םולש"},
		{"נפח 3 מ\"ל", "ל\"מ 3 חפנ"},
		{"קו (abc)", "(abc) וק"},
	}
	for _, tt := range tests {
		got := ""
		for _, sp := range visualSpans([]span{{text: tt.in}}) {
			got += sp.text
		}
		if got != tt.want {
			t.Errorf("%q: expected %q, got %q", tt.in, tt.want, got)
		}
	}
	// a line that starts from right to left draws its spans from right to
	// left
	spans := visualSpans([]span{{text: "אב "}, {text: "גד"}})
	if len(spans) != 2 || spans[0].text != "דג" || spans[1].text != " בא" {
		t.Errorf("expected the spans in the order of the line, got %+v", spans)
	}
}
