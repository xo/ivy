package metafile

import (
	"image/color"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/gowemf"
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

// TestDrawTextRuns checks the text of the runs and the clusters of their
// glyphs, for a writer of PDF (D58): a surrogate pair, a letter of Hebrew
// with its point, and a run of glyph indexes, which has no text.
func TestDrawTextRuns(t *testing.T) {
	rec := &runRecorder{}
	dst, _ := okage.RectFromXYWH(0, 0, 100, 100)
	pic := &Picture{lim: ivy.Limits{}.WithDefaults(), log: ivy.Config{}.Log()}
	b := newBackend(t.Context(), rec, dst, pic)
	b.pic.fonts = newFontSet(nil, officeFonts(t))
	font := gowemf.FontRequest{FaceName: "Liberation Sans", Height: -10}
	paint := gowemf.Paint{Kind: gowemf.PaintSolid, Color: color.NRGBA{A: 255}}
	draw := func(units []uint16, levels []uint8, glyphs bool) {
		t.Helper()
		run := gowemf.TextRun{Font: font, Text: units, Levels: levels, Glyphs: glyphs, Transform: gowemf.Identity(), Paint: paint}
		for i := range units {
			run.Origins = append(run.Origins, gowemf.Point{X: float64(10 * i)})
			run.Advances = append(run.Advances, 10)
		}
		if err := b.DrawText(run, nil); err != nil {
			t.Fatal(err)
		}
	}
	draw(utf16.Encode([]rune("a\U0001D400b")), nil, false)
	draw(utf16.Encode([]rune("שָל")), []uint8{1, 1, 1}, false)
	draw([]uint16{36, 37}, nil, true)
	// Liberation Sans lacks U+1D400, so a fallback face draws it in a run
	// of its own
	if len(rec.runs) != 5 {
		t.Fatalf("expected 5 runs, got %d", len(rec.runs))
	}
	for i, want := range []struct {
		text   string
		ranges [][2]int
	}{
		{"a", [][2]int{{0, 1}}},
		{"\U0001D400", [][2]int{{0, 4}}},
		{"b", [][2]int{{0, 1}}},
		{"שָל", [][2]int{{0, 4}, {0, 4}, {4, 6}}},
		{"", [][2]int{{0, 0}, {0, 0}}},
	} {
		run := rec.runs[i]
		got := make([][2]int, 0, len(run.Glyphs))
		for _, g := range run.Glyphs {
			got = append(got, [2]int{g.Start, g.End})
		}
		slices.SortFunc(got, func(a, b [2]int) int { return a[0] - b[0] })
		if run.Text != want.text || !slices.Equal(got, want.ranges) {
			t.Errorf("run %d: expected %q %v, got %q %v", i, want.text, want.ranges, run.Text, got)
		}
		if want.text != "" && !run.TextRanges() {
			t.Errorf("run %d: expected valid ranges", i)
		}
	}
}

// TestDrawTextFallback checks that the characters that the face of a run
// lacks, such as Arabic in Carlito, take a fallback face, and that the text
// of each part of the run is its own.
func TestDrawTextFallback(t *testing.T) {
	rec := &runRecorder{}
	dst, _ := okage.RectFromXYWH(0, 0, 100, 100)
	pic := &Picture{lim: ivy.Limits{}.WithDefaults(), log: ivy.Config{}.Log()}
	b := newBackend(t.Context(), rec, dst, pic)
	b.pic.fonts = newFontSet(nil, officeFonts(t))
	units := utf16.Encode([]rune("ab سلام c"))
	run := gowemf.TextRun{
		Font:      gowemf.FontRequest{FaceName: "Calibri", Height: -10},
		Text:      units,
		Transform: gowemf.Identity(),
		Paint:     gowemf.Paint{Kind: gowemf.PaintSolid, Color: color.NRGBA{A: 255}},
	}
	for i := range units {
		run.Origins = append(run.Origins, gowemf.Point{X: float64(10 * i)})
		run.Advances = append(run.Advances, 10)
	}
	m, err := b.MeasureText(run)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Advances) != len(units) || m.Advances[3] <= 0 {
		t.Fatalf("expected an advance for each element, got %v", m.Advances)
	}
	if err := b.DrawText(run, nil); err != nil {
		t.Fatal(err)
	}
	if len(rec.runs) != 3 {
		t.Fatalf("expected 3 runs, got %d", len(rec.runs))
	}
	for i, want := range []string{"ab ", "سلام ", "c"} {
		if rec.runs[i].Text != want {
			t.Errorf("run %d: expected %q, got %q", i, want, rec.runs[i].Text)
		}
		for _, g := range rec.runs[i].Glyphs {
			if g.ID == 0 {
				t.Errorf("run %d: expected no empty glyph", i)
			}
		}
	}
	if rec.runs[0].Face == rec.runs[1].Face || rec.runs[0].Face != rec.runs[2].Face {
		t.Error("expected the Arabic text in a face of its own")
	}
}

func TestRunText(t *testing.T) {
	text, offsets := runText([]uint16{'a', 0xD835, 0xDC00, 0xD800, 'b'})
	if text != "a\U0001D400�b" || !slices.Equal(offsets, []int{0, 1, 5, 5, 8, 9}) {
		t.Errorf("expected the text and the offsets of the units, got %q %v", text, offsets)
	}
}

// TestDrawTextStandardGlyphs checks that the glyph indexes of Times New
// Roman, which the database does not hold, draw their characters with its
// substitute, and that the glyph indexes of Calibri draw nothing.
func TestDrawTextStandardGlyphs(t *testing.T) {
	rec := &runRecorder{}
	dst, _ := okage.RectFromXYWH(0, 0, 100, 100)
	pic := &Picture{lim: ivy.Limits{}.WithDefaults(), log: ivy.Config{}.Log()}
	b := newBackend(t.Context(), rec, dst, pic)
	b.pic.fonts = newFontSet(nil, officeFonts(t))
	paint := gowemf.Paint{Kind: gowemf.PaintSolid, Color: color.NRGBA{A: 255}}
	draw := func(face string, glyphs []uint16) {
		t.Helper()
		run := gowemf.TextRun{Font: gowemf.FontRequest{FaceName: face, Height: -10}, Text: glyphs, Glyphs: true, Transform: gowemf.Identity(), Paint: paint}
		for i := range glyphs {
			run.Origins = append(run.Origins, gowemf.Point{X: float64(10 * i)})
			run.Advances = append(run.Advances, 10)
		}
		if err := b.DrawText(run, nil); err != nil {
			t.Fatal(err)
		}
	}
	// "Gl" in the standard order
	draw("Times New Roman", []uint16{0x2a, 0x4f})
	draw("Calibri", []uint16{0x2a, 0x4f})
	draw("Arial", []uint16{0x2a, 300})
	if len(rec.runs) != 1 || rec.runs[0].Text != "Gl" {
		t.Fatalf("expected the run \"Gl\", got %+v", rec.runs)
	}
}
