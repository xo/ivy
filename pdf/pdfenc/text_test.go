package pdfenc

import (
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage/kurbo"
	"github.com/xo/okage/pdf"

	"github.com/xo/ivy/internal/hayro/interpret"
	"github.com/xo/ivy/internal/hayro/syntax"
)

// textDevice is a device of the interpreter of hayro that keeps the text of
// the runs of glyphs of a page, as a reader of the text of a PDF file reads
// it.
type textDevice struct {
	interpret.DummyDevice
	text strings.Builder
}

// DrawGlyphRun satisfies the interpret.Device interface.
func (d *textDevice) DrawGlyphRun(run *interpret.GlyphRun, _ interpret.DrawProps, _ interpret.DrawMode) {
	for _, g := range run.Glyphs() {
		u, ok := g.AsUnicode()
		switch {
		case !ok:
		case u.IsString:
			d.text.WriteString(u.String)
		default:
			d.text.WriteRune(u.Char)
		}
	}
	d.text.WriteByte(' ')
}

// pageText returns the text of the runs of glyphs of page n of the PDF
// file, with a space after each run.
func pageText(t *testing.T, data []byte, n int) string {
	t.Helper()
	doc, err := syntax.NewPdf(data)
	if err != nil {
		t.Fatal(err)
	}
	pages := doc.Pages().Slice()
	if n >= len(pages) {
		t.Fatalf("expected at least %d pages, got: %d", n+1, len(pages))
	}
	page := pages[n]
	ctx := interpret.NewContext(interpret.TransformToKurbo(page.InitialTransform(true)),
		kurbo.NewRect(0, 0, 1000, 1000), interpret.NewInterpreterCache(), page.XRef(), interpret.DefaultInterpreterSettings())
	var d textDevice
	if err := interpret.InterpretPage(page, ctx, &d); err != nil {
		t.Fatal(err)
	}
	return d.text.String()
}

// TestOutlineText checks that the text of a run whose outlines the page
// strokes, as -ivy-text-outline draws it, goes into the file as invisible
// text in the text rendering mode 3, which a reader can search and copy,
// without a graphics state, and that the file embeds one font for it and
// for the filled text. TestScenes checks that the page looks the same.
func TestOutlineText(t *testing.T) {
	data, _ := encodeScene(t, scene{draw: drawOutline})
	if got := strings.Fields(pageText(t, data, 0)); strings.Join(got, " ") != "Filled Outlined" {
		t.Errorf("expected the text %q, got: %q", "Filled Outlined", got)
	}
	if n := strings.Count(string(data), "/FontFile2"); n != 1 {
		t.Errorf("expected one embedded font, got: %d", n)
	}
	all := string(inflated(t, data))
	if n := strings.Count(all, "3 Tr"); n != 1 {
		t.Errorf("expected one run in the text rendering mode 3, got: %d", n)
	}
	if strings.Contains(all, "/ca 0") {
		t.Error("expected no graphics state with an opacity of 0")
	}
}

// TestBaseText checks that the whole text of a cluster of Arabic goes to
// its base, and that the clusters of a text from left to right keep their
// ranges.
func TestBaseText(t *testing.T) {
	g := func(start, end int, advance float32) pdf.Glyph {
		return pdf.Glyph{TextRange: pdf.TextRange{Start: start, End: end}, XAdvance: advance}
	}
	r := func(start, end int) pdf.TextRange {
		return pdf.TextRange{Start: start, End: end}
	}
	// "بيا" with a tanween on the alef: يا is 4 bytes, the alef 2 and the
	// tanween 2. From right to left, the glyphs are the tanween, the alef,
	// the dots of the yeh, its dotless base and the beh.
	text := "بياً"
	glyphs := []pdf.Glyph{g(4, 8, 0), g(4, 8, 0.3), g(2, 4, 0), g(2, 4, 0.4), g(0, 2, 0.5)}
	baseText(glyphs, text)
	want := []pdf.TextRange{r(4, 4), r(4, 8), r(2, 2), r(2, 4), r(0, 2)}
	for i, w := range want {
		if glyphs[i].TextRange != w {
			t.Errorf("glyph %d: expected %v, got %v", i, w, glyphs[i].TextRange)
		}
	}
	// From left to right, the first glyph of a cluster keeps its text.
	glyphs = []pdf.Glyph{g(0, 2, 0.5), g(0, 2, 0), g(2, 4, 0.4)}
	baseText(glyphs, "ab")
	for i, w := range []pdf.TextRange{r(0, 2), r(0, 2), r(2, 4)} {
		if glyphs[i].TextRange != w {
			t.Errorf("left to right, glyph %d: expected %v, got %v", i, w, glyphs[i].TextRange)
		}
	}
}

// TestLigatureText checks that a glyph that draws two letters of Arabic,
// such as a lam-alef, gets its letters in the order of the page, and that a
// letter keeps its mark.
func TestLigatureText(t *testing.T) {
	// "الأ": the alef, and the lam-alef with a hamza as one glyph
	text := "الأ"
	glyphs := []pdf.Glyph{
		{TextRange: pdf.TextRange{Start: 2, End: 6}, XAdvance: 0.5},
		{TextRange: pdf.TextRange{Start: 0, End: 2}, XAdvance: 0.3},
	}
	out := ligatureText(glyphs, text)
	if got := out[glyphs[0].TextRange.Start:glyphs[0].TextRange.End]; got != "أل" {
		t.Errorf("lam-alef: expected %q, got %q", "أل", got)
	}
	if got := out[glyphs[1].TextRange.Start:glyphs[1].TextRange.End]; got != "ا" {
		t.Errorf("alef: expected %q, got %q", "ا", got)
	}
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"لَا", "الَ", true},
		{"اً", "اً", false},
		{"fi", "fi", false},
		{"שׁל", "לשׁ", true},
	} {
		got, ok := turnLetters(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("turnLetters(%q): expected %q, %t, got %q, %t", c.in, c.want, c.ok, got, ok)
		}
	}
}

// TestBaseTextMixed checks that a cluster of Arabic gives its text to its
// base in a run that also holds a number, which is not a run from right to
// left.
func TestBaseTextMixed(t *testing.T) {
	// "1 تُ": the digit, the space, and the damma and the teh of a cluster
	text := "1 تُ"
	glyphs := []pdf.Glyph{
		{TextRange: pdf.TextRange{Start: 0, End: 1}, XAdvance: 0.5},
		{TextRange: pdf.TextRange{Start: 1, End: 2}, XAdvance: 0.25},
		{TextRange: pdf.TextRange{Start: 2, End: 6}},
		{TextRange: pdf.TextRange{Start: 2, End: 6}, XAdvance: 0.4},
	}
	baseText(glyphs, text)
	if glyphs[2].TextRange != (pdf.TextRange{Start: 2, End: 2}) || glyphs[3].TextRange != (pdf.TextRange{Start: 2, End: 6}) {
		t.Errorf("expected the teh to take the text of the cluster, got %v and %v", glyphs[2].TextRange, glyphs[3].TextRange)
	}
}

// TestTextWords checks that a run that holds Hebrew goes into the file one
// word and one space at a time, in the order of its text, and that a run
// from left to right is one string.
func TestTextWords(t *testing.T) {
	// "אב גד" from right to left: the glyphs of גד, the space, and of אב
	text := "אב גד"
	r := func(start, end int) pdf.Glyph {
		return pdf.Glyph{TextRange: pdf.TextRange{Start: start, End: end}}
	}
	glyphs := []pdf.Glyph{r(7, 9), r(5, 7), r(4, 5), r(2, 4), r(0, 2)}
	got := textWords(glyphs, text)
	want := [][2]int{{3, 5}, {2, 3}, {0, 2}}
	if !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
	ltr := []pdf.Glyph{r(0, 1), r(1, 2), r(2, 3)}
	if got := textWords(ltr, "a b"); !slices.Equal(got, [][2]int{{0, 3}}) {
		t.Errorf("left to right: expected one string, got %v", got)
	}
	// "אב 12": the digits stay from left to right after the space, at the
	// left of the page, and come last in the text
	mixed := []pdf.Glyph{r(5, 6), r(6, 7), r(4, 5), r(2, 4), r(0, 2)}
	if got, want := textWords(mixed, "אב 12"), [][2]int{{3, 5}, {2, 3}, {0, 2}}; !slices.Equal(got, want) {
		t.Errorf("mixed: expected %v, got %v", want, got)
	}
	// "אב >)": the brackets are from right to left, ) at the left
	brackets := []pdf.Glyph{r(6, 7), r(5, 6), r(4, 5), r(2, 4), r(0, 2)}
	if got, want := textWords(brackets, "אב >)"), [][2]int{{3, 5}, {2, 3}, {1, 2}, {0, 1}}; !slices.Equal(got, want) {
		t.Errorf("brackets: expected %v, got %v", want, got)
	}
	// "a >)" in a line from right to left, with the brackets at the left
	latin := []pdf.Glyph{r(3, 4), r(2, 3), r(1, 2), r(0, 1)}
	if got, want := textWords(latin, "a >)"), [][2]int{{3, 4}, {2, 3}, {1, 2}, {0, 1}}; !slices.Equal(got, want) {
		t.Errorf("latin: expected %v, got %v", want, got)
	}
}
