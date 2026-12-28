package layout

import (
	"context"
	"image"
	"image/color"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
)

// glyphIDs returns the glyphs of a shaped text, in the order of the runs.
func glyphIDs(s *shapedText) []uint32 {
	var ids []uint32
	for _, r := range s.runs {
		for _, g := range r.glyphs {
			ids = append(ids, g.id)
		}
	}
	return ids
}

// TestShapeInContext checks that a letter of Arabic with the letters
// around it as its context takes the glyph that it has in the whole text,
// and the glyph of a letter alone without them.
func TestShapeInContext(t *testing.T) {
	fc := eastAsianConfig(t, false)
	style := eastAsianStyleOf(fc, "ar", "Noto Naskh Arabic")
	style.Set("direction", String("rtl"))
	whole := glyphIDs(fc.shape("ببب", style))
	middle := glyphIDs(fc.shapeIn("ب", "ب", "ب", style))
	n := len(middle)
	if n == 0 || len(whole) != 3*n {
		t.Fatalf("the text has %d glyphs and the letter %d, want 3 times as many", len(whole), n)
	}
	if !slices.Equal(middle, whole[n:2*n]) {
		t.Errorf("the letter in its context has the glyphs %v, want %v", middle, whole[n:2*n])
	}
	alone := glyphIDs(fc.shape("ب", style))
	if slices.Equal(alone, middle) {
		t.Errorf("the letter alone has the glyph of the letter in its context, %v", alone)
	}
}

// renderArabic renders the first page of a book of one paragraph of
// Arabic in Noto Naskh Arabic.
func renderArabic(t *testing.T, body string) image.Image {
	t.Helper()
	fsys := fstest.MapFS{"a.html": &fstest.MapFile{Data: []byte(`<meta charset="utf-8">` + body)}}
	style := `@page { size: 400px 60px; margin: 5px } body { margin: 0; direction: rtl; font: 30px "Noto Naskh Arabic" }`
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

// diffPixels returns the number of pixels that differ in two images of the
// same size.
func diffPixels(a, b image.Image) int {
	n := 0
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				n++
			}
		}
	}
	return n
}

// TestJoinAcrossSpans checks that the letters of Arabic join across the
// spans that change only the style, as in one text
// (poi/docx/stress004.docx). The pixels where the strokes of two boxes
// meet can differ. U+200C stops the joining, as the layout did before,
// and so does a span of another font.
func TestJoinAcrossSpans(t *testing.T) {
	whole := renderArabic(t, `<p>بببب</p>`)
	spans := renderArabic(t, `<p>بب<span style="color: black">ب</span><b style="font-weight: normal">ب</b></p>`)
	apart := renderArabic(t, "<p>بب\u200cب\u200cب</p>")
	joined, broken := diffPixels(whole, spans), diffPixels(whole, apart)
	if broken == 0 {
		t.Fatal("the letters join across U+200C, the test shows nothing")
	}
	if joined*10 > broken {
		t.Errorf("the spans differ from one text in %d pixels, and the letters that do not join in %d", joined, broken)
	}
	// Word does not join the letters of two runs of different fonts.
	fonts := renderArabic(t, `<p>بب<span style="font-family: serif">ب</span>ب</p>`)
	other := diffPixels(whole, fonts)
	if other*2 < broken {
		t.Errorf("the span of another font differs from one text in %d pixels, want about %d", other, broken)
	}
	// Chromium of calibre joins them, with -ivy-letter-join: any. No font
	// of serif draws Arabic, so the span takes Noto Naskh Arabic too, and
	// the text looks like one text.
	anyFont := renderArabic(t, `<p style="-ivy-letter-join: any">بب<span style="font-family: serif">ب</span>ب</p>`)
	if d := diffPixels(whole, anyFont); d*10 > broken {
		t.Errorf("with -ivy-letter-join: any, the span of another font differs from one text in %d pixels, and the letters that do not join in %d", d, broken)
	}
}

// TestJoinContext checks the context of the text boxes of a flow: only an
// edge whose letters join on both sides gets one, and a space or a Latin
// letter ends it. A box of combining marks takes the letters around it.
func TestJoinContext(t *testing.T) {
	tests := []struct {
		texts         []string
		before, after []string
	}{
		{[]string{"سل", "ام"}, []string{"", "سل"}, []string{"ام", ""}},
		{[]string{"سل ", "ام"}, []string{"", ""}, []string{"", ""}},
		{[]string{"ab", "cd"}, []string{"", ""}, []string{"", ""}},
		{[]string{"سلامسلام", "\u064e", "م"}, []string{"", "مسلام", "سلام\u064e"}, []string{"\u064eم", "م", ""}},
	}
	for _, test := range tests {
		var flow []*Box
		for _, text := range test.texts {
			flow = append(flow, &Box{Kind: KindText, Text: text})
		}
		linkTextFlow(flow)
		for i, b := range flow {
			e := b.extra()
			if e.shapeBefore != test.before[i] || e.shapeAfter != test.after[i] {
				t.Errorf("%q: box %d has the context %q and %q, want %q and %q",
					test.texts, i, e.shapeBefore, e.shapeAfter, test.before[i], test.after[i])
			}
		}
	}
}
