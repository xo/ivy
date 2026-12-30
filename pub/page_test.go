package pub

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/pub/internal/contents"
)

// openPub opens the publication p.
func openPub(t *testing.T, p fixture.Publication) *Document {
	t.Helper()
	d, err := Open(t.Context(), bytes.NewReader(p.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// pubPage returns the page n of d.
func pubPage(t *testing.T, d *Document, n int) *page {
	t.Helper()
	p, err := d.Page(t.Context(), n)
	if err != nil {
		t.Fatal(err)
	}
	pg, ok := p.(*page)
	if !ok {
		t.Fatalf("expected a page of shapes, got: %T", p)
	}
	return pg
}

// render renders the page p at 72 dots per inch.
func render(t *testing.T, p ivy.Page) image.Image {
	t.Helper()
	img, err := ivy.RenderImage(t.Context(), p, 72, color.White)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// nrgba returns the color of img at x, y.
func nrgba(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// inked reports whether img has a dark pixel in the box r.
func inked(img image.Image, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := nrgba(img, x, y)
			if int(c.R)+int(c.G)+int(c.B) < 300 {
				return true
			}
		}
	}
	return false
}

// TestPages checks the pages of a publication: their size, the place of a
// shape from the client anchor of Publisher, which counts from the center
// of the page, and a color of the palette.
func TestPages(t *testing.T) {
	d := openPub(t, fixture.Publication{
		W: 200, H: 100,
		Palette: []uint32{0x000000, 0x0000FF},
		Pages: []fixture.PubPage{
			{Shapes: []fixture.PubShape{{X: 10, Y: 20, W: 30, H: 40, Fill: 0x08000001, Filled: true}}},
			{Shapes: []fixture.PubShape{{X: 150, Y: 50, W: 40, H: 40, Fill: 0x00FF00, Filled: true}}},
		},
	})
	n, err := d.PageCount(t.Context())
	if err != nil || n != 2 {
		t.Fatalf("expected 2 pages, got: %d, %v", n, err)
	}
	p := pubPage(t, d, 0)
	if w, h := p.Size(); w != 200 || h != 100 {
		t.Errorf("expected 200x100 points, got: %vx%v", w, h)
	}
	img := render(t, p)
	if got := nrgba(img, 25, 40); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("expected the red of the palette in the shape, got: %v", got)
	}
	if got := nrgba(img, 50, 40); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("expected white beside the shape, got: %v", got)
	}
	img = render(t, pubPage(t, d, 1))
	if got := nrgba(img, 170, 70); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("expected green in the shape of the second page, got: %v", got)
	}
	if _, err := d.Page(t.Context(), 2); err == nil {
		t.Error("expected an error past the last page")
	}
}

// TestDrawer checks that a page draws onto the display list (D58).
func TestDrawer(t *testing.T) {
	d := openPub(t, fixture.Publication{
		W: 100, H: 100,
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{{X: 10, Y: 10, W: 20, H: 20, Fill: 0x0000FF, Filled: true}}}},
	})
	var dev display.Device = display.NewRecording()
	if err := pubPage(t, d, 0).Draw(t.Context(), dev, 1); err != nil {
		t.Fatal(err)
	}
}

// TestText checks the text of a frame: its paragraphs come from the story
// of the frame.
func TestText(t *testing.T) {
	d := openPub(t, fixture.Publication{
		W: 300, H: 200,
		Stories: []string{"First\rSecond\r"},
		Pages:   []fixture.PubPage{{Shapes: []fixture.PubShape{{X: 20, Y: 20, W: 200, H: 100, Story: 1}}}},
	})
	if d.quill == nil || len(d.quill.stories) != 1 {
		t.Fatalf("expected one story, got: %+v", d.quill)
	}
	ts := &textStyle{q: d.quill, color: d.color}
	paras, ok := ts.storyText(1)
	if !ok || len(paras) != 2 || paras[0].Runs[0].Text != "First" || paras[1].Runs[0].Text != "Second" {
		t.Fatalf("expected the paragraphs First and Second, got: %+v", paras)
	}
	img := render(t, pubPage(t, d, 0))
	if !inked(img, image.Rect(20, 20, 220, 120)) {
		t.Error("expected the text in the frame")
	}
	if inked(img, image.Rect(0, 130, 300, 200)) {
		t.Error("expected no text below the frame")
	}
}

// TestLinkedFrames checks that the text that does not fit in a frame goes
// on in the next frame of its story, and that the text past the last frame
// does not draw, as Publisher hides it.
func TestLinkedFrames(t *testing.T) {
	long := strings.Repeat("word word word word\r", 30)
	d := openPub(t, fixture.Publication{
		W: 400, H: 300,
		Stories: []string{long},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 10, Y: 10, W: 150, H: 60, Story: 1},
			{X: 210, Y: 10, W: 150, H: 60, Story: 1},
		}}},
	})
	img := render(t, pubPage(t, d, 0))
	if !inked(img, image.Rect(10, 10, 160, 70)) || !inked(img, image.Rect(210, 10, 360, 70)) {
		t.Error("expected the text in both frames")
	}
	if inked(img, image.Rect(0, 80, 400, 300)) {
		t.Error("expected no text below the frames")
	}
	f := d.flows[1]
	if f == nil || len(f.slots) != 2 || f.slots[1].x <= f.slots[0].x {
		t.Fatalf("expected a flow through two frames, got: %+v", f)
	}
}

// TestLinkedColumns checks that a linked frame puts its text in its
// columns, and that the last frame aligns its text as Publisher does.
func TestLinkedColumns(t *testing.T) {
	long := strings.Repeat("word word\r", 12)
	d := openPub(t, fixture.Publication{
		W: 400, H: 300,
		Stories: []string{long},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 10, Y: 10, W: 200, H: 60, Story: 1, Columns: 2, ColumnGap: 20},
			{X: 250, Y: 10, W: 100, H: 280, Story: 1, VAlign: 2},
		}}},
	})
	img := render(t, pubPage(t, d, 0))
	f := d.flows[1]
	if f == nil || len(f.slots) != 3 || f.slots[1].x < 100 || f.slots[2].x < 250 {
		t.Fatalf("expected two columns and a frame, got: %+v", f)
	}
	if !inked(img, image.Rect(10, 10, 100, 70)) || !inked(img, image.Rect(120, 10, 210, 70)) {
		t.Error("expected the text in both columns")
	}
	if inked(img, image.Rect(250, 10, 350, 60)) || !inked(img, image.Rect(250, 240, 350, 290)) {
		t.Error("expected the text at the bottom of the last frame")
	}
}

// TestWrap checks that the text of a frame goes around the shapes that the
// frame lists.
func TestWrap(t *testing.T) {
	d := openPub(t, fixture.Publication{
		W: 300, H: 300,
		Stories: []string{strings.Repeat("word word word word word\r", 20)},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 10, Y: 60, W: 200, H: 50, Fill: 0xFF0000, Filled: true},
			{X: 10, Y: 10, W: 200, H: 200, Story: 1, Wrap: []int{0}},
		}}},
	})
	img := render(t, pubPage(t, d, 0))
	for y := 62; y < 108; y++ {
		if c := nrgba(img, 100, y); c != (color.NRGBA{0, 0, 255, 255}) {
			t.Fatalf("expected the blue shape without text at y %d, got: %v", y, c)
		}
	}
	if !inked(img, image.Rect(10, 115, 210, 210)) {
		t.Error("expected the text below the shape")
	}
}

// TestOutlineSpan checks the part of the outline of a right triangle that
// is between two x, with and without a vertical flip.
func TestOutlineSpan(t *testing.T) {
	b := &builder{style: &odraw.Style{Background: drawingml.White}}
	r := odraw.Rect{Left: 0, Top: 0, Right: 100, Bottom: 20}
	for _, tt := range []struct {
		flags       uint32
		left, right float64
		top, bottom float64
		ok          bool
	}{
		{0, 0, 10, 0, 20, true},
		{0, 90, 100, 18, 20, true},
		{odraw.FSPFlipV, 90, 100, 0, 2, true},
		{0, 110, 120, 0, 0, false},
	} {
		sh := &odraw.Shape{Type: 6, Flags: tt.flags}
		top, bottom, ok := b.outlineSpan(sh, odraw.Chain{&sh.Props}, r, tt.left, tt.right)
		if ok != tt.ok || math.Abs(top-tt.top) > 0.01 || math.Abs(bottom-tt.bottom) > 0.01 {
			t.Errorf("flags %#x, from %g to %g: expected %g, %g, %t, got: %g, %g, %t", tt.flags, tt.left, tt.right, tt.top, tt.bottom, tt.ok, top, bottom, ok)
		}
	}
}

// TestFloatsHTML checks the floats of the shapes that the text of a flow
// goes around: a shape on the right half of its column floats to the
// right, and each float waits for the page of its column.
func TestFloatsHTML(t *testing.T) {
	boxes := []drawingml.FlowBox{{W: 100, H: 200}, {W: 100, H: 200}}
	got := floatsHTML([]pageFloat{
		{page: 0, r: odraw.Rect{Left: 10, Top: 20, Right: 40, Bottom: 50}},
		{page: 1, r: odraw.Rect{Left: 60, Top: 0, Right: 90, Bottom: 25.5}},
	}, boxes)
	for _, want := range []string{
		"float: left; margin-left: 10pt; width: 30pt; height: 30pt; -ivy-float-position: page 20pt; -ivy-float-page: 1;",
		"float: right; margin-right: 10pt; width: 30pt; height: 25.5pt; -ivy-float-position: page 0pt; -ivy-float-page: 2;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in the floats, got: %s", want, got)
		}
	}
}

// TestLineGrid checks the grid of lines of a story: its pitch comes from
// the paragraph with the most text, and the part of a frame below a shape
// starts on a line of the grid.
func TestLineGrid(t *testing.T) {
	var short, long drawingml.Paragraph
	short.Runs = []drawingml.Run{{Text: "head"}}
	short.Runs[0].Style.Size.Set(20)
	long.Runs = []drawingml.Run{{Text: "a longer body"}}
	long.Runs[0].Style.Size.Set(10)
	if got := linePitch([]drawingml.Paragraph{short, long}); math.Abs(got-12) > 1e-9 {
		t.Errorf("expected a pitch of 12 points, got: %v", got)
	}
	long.Style.LineSpacing.Set(drawingml.Spacing{Points: true, Pt: 15})
	if got := linePitch([]drawingml.Paragraph{short, long}); got != 15 {
		t.Errorf("expected a pitch of 15 points, got: %v", got)
	}
	if got := linePitch(nil); got != 0 {
		t.Errorf("expected no pitch, got: %v", got)
	}
	for _, c := range []struct {
		y, want float64
	}{
		{35, 40},
		{40, 40},
		{40.005, 40},
		{40.5, 50},
	} {
		if got := onGrid(c.y, 10, 10); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("expected %v on the grid for %v, got: %v", c.want, c.y, got)
		}
	}
	if got := onGrid(35, 10, 0); got != 35 {
		t.Errorf("expected no grid for a pitch of 0, got: %v", got)
	}
}

// TestWrapBothSides checks that the text of a frame goes on both sides of
// a shape in the middle of the frame, as Publisher puts it.
func TestWrapBothSides(t *testing.T) {
	d := openPub(t, fixture.Publication{
		W: 300, H: 300,
		Stories: []string{strings.Repeat("word word word word word\r", 40)},
		Pages: []fixture.PubPage{{Shapes: []fixture.PubShape{
			{X: 90, Y: 60, W: 40, H: 100, Fill: 0xFF0000, Filled: true},
			{X: 10, Y: 10, W: 210, H: 200, Story: 1, Wrap: []int{0}},
		}}},
	})
	img := render(t, pubPage(t, d, 0))
	if !inked(img, image.Rect(12, 70, 85, 150)) || !inked(img, image.Rect(135, 70, 218, 150)) {
		t.Error("expected the text on both sides of the shape")
	}
}

// TestThumbnailPage checks that a publication without pages shows its
// thumbnail on one page, at the width of a letter page.
func TestThumbnailPage(t *testing.T) {
	d, err := Open(t.Context(), bytes.NewReader(publication()))
	if err != nil {
		t.Fatal(err)
	}
	n, err := d.PageCount(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("expected one page, got: %d, %v", n, err)
	}
	p, err := d.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := p.Size(); w != 612 || h != 1224 {
		t.Errorf("expected 612x1224 points, got: %vx%v", w, h)
	}
	img := render(t, p)
	if got := nrgba(img, 300, 600); got.G < 100 || got.R > 50 {
		t.Errorf("expected the green of the thumbnail, got: %v", got)
	}
}

// TestRunStyle checks the formats of the runs and of the paragraphs of
// Quill.
func TestRunStyle(t *testing.T) {
	q := &quillDoc{fonts: []quillFont{{name: "Arial"}, {name: "Garamond", family: familyRoman}}, colors: []uint32{0x08000001}}
	pal := []contents.PaletteColor{{}, {RGB: 0x0000FF, OK: true}}
	doc := &Document{doc: &contents.Document{Palette: pal}}
	ts := &textStyle{q: q, color: doc.color}
	var props []byte
	props = append(props, charBold, 0x0A, charItalic, 0x08)
	props = append(props, charSize, 0x22)
	props = le.AppendUint32(props, 12*12700)
	// the fonts: the list 1 names Arial, the Latin list 2 Garamond
	props = append(props, charFont, 0x8A, 24, 0, 0, 0,
		0x01, 0x88, 8, 0, 0, 0, 0x00, 0x18, 0, 0,
		0x02, 0x88, 8, 0, 0, 0, 0x00, 0x18, 1, 0)
	props = append(props, charColor, 0x8A, 10, 0, 0, 0, 0x00, 0x22, 0, 0, 0, 0)
	var s drawingml.RunStyle
	ts.runStyle(&s, props)
	if !s.Bold.Or(false) || s.Italic.Or(true) || s.Size.Or(0) != 12 || s.Latin.Or("") != "Garamond" {
		t.Errorf("expected bold, not italic, 12 points and Garamond, got: %+v", s)
	}
	if c := s.Paint.Or(drawingml.Paint{}).Color; c != odraw.RGB(255, 0, 0) {
		t.Errorf("expected the red of the palette, got: %v", c)
	}
	var ps drawingml.ParaStyle
	para := []byte{paraAlign, 0x12, 2, 0}
	para = append(para, paraLineSpacing, 0x22)
	para = le.AppendUint32(para, 96*12700*3/2|2)
	para = append(para, paraList, 0x8A, 10, 0, 0, 0, 0x01, 0x22, 0xB7, 0, 0, 0)
	paraStyleOf(&ps, para)
	if ps.Align.Or("") != "ctr" {
		t.Errorf("expected a centered paragraph, got: %+v", ps.Align)
	}
	if sp := ps.LineSpacing.Or(drawingml.Spacing{}); sp.Points || sp.Pct < 1.49 || sp.Pct > 1.51 {
		t.Errorf("expected the line spacing of 1.5 lines, got: %+v", sp)
	}
	if b := ps.Bullet.Or(drawingml.Bullet{}); b.Kind != drawingml.BulletChar || b.Char != "•" {
		t.Errorf("expected a bullet, got: %+v", b)
	}
}

// TestFlagToggle checks that a flag of a run without the bit typeAbsolute
// toggles the flag of its style, as "Hindsight" of
// poi/pub/sample-brochure.pub turns the bold of its style off.
func TestFlagToggle(t *testing.T) {
	ts := &textStyle{q: &quillDoc{}}
	for _, tt := range []struct {
		style bool
		typ   byte
		want  bool
	}{
		{false, 0x0A, true},
		{true, 0x08, false},
		{true, 0x02, false},
		{false, 0x02, true},
		{true, 0x00, true},
	} {
		var s drawingml.RunStyle
		s.Bold.Set(tt.style)
		ts.runStyle(&s, []byte{charBold, tt.typ})
		if got := s.Bold.Or(false); got != tt.want {
			t.Errorf("bold %t, type %#x: got %t, want %t", tt.style, tt.typ, got, tt.want)
		}
	}
}

// TestNumbering checks the numberings of the lists of paragraphs.
func TestNumbering(t *testing.T) {
	list := func(nfc uint32) []byte {
		b := []byte{paraList, 0x8A, 10, 0, 0, 0, listNumbering, 0x22}
		return le.AppendUint32(b, nfc)
	}
	for _, tt := range []struct {
		props []byte
		kind  drawingml.BulletKind
		want  string
		start int
	}{
		{list(nfcUpperRoman), drawingml.BulletNumber, "romanUcPeriod", 1},
		{list(nfcLowerLetter), drawingml.BulletNumber, "alphaLcPeriod", 1},
		{append(list(nfcArabic), paraListStart, 0x22, 5, 0, 0, 0), drawingml.BulletNumber, "arabicPeriod", 5},
		{list(nfcNone), drawingml.BulletNone, "", 0},
	} {
		var ps drawingml.ParaStyle
		paraStyleOf(&ps, tt.props)
		b := ps.Bullet.Or(drawingml.Bullet{Kind: drawingml.BulletChar})
		if b.Kind != tt.kind || b.Scheme != tt.want || b.Start != tt.start {
			t.Errorf("% x: got %+v, want the scheme %q from %d", tt.props, b, tt.want, tt.start)
		}
	}
}

// TestFontFaces checks the fonts of a publication: a font that the
// database holds keeps its name and gives the height of its line, and a
// font that it does not hold takes a generic family by its class.
func TestFontFaces(t *testing.T) {
	for _, tt := range []struct {
		f    quillFont
		want svg.FontFamilyKind
	}{
		{quillFont{name: "Garamond"}, svg.FontFamilySerif},
		{quillFont{name: "No Such Font", family: familyRoman}, svg.FontFamilySerif},
		{quillFont{name: "No Such Font", family: familyModern}, svg.FontFamilyMonospace},
		{quillFont{name: "No Such Font"}, svg.FontFamilySansSerif},
	} {
		if got := genericKind(tt.f); got != tt.want {
			t.Errorf("%+v: got %v, want %v", tt.f, got, tt.want)
		}
	}
	d := &Document{}
	ff := &fontFaces{db: d.fonts()}
	fc := ff.face(0, quillFont{name: "Go"})
	if fc.family != "Go" || fc.line < 1 || fc.line > 1.5 {
		t.Errorf("expected the line of the font Go, got: %+v", fc)
	}
	missing := ff.face(1, quillFont{name: "No Such Font Demi Cond"})
	if missing.family == "" || missing.line < 1 || !missing.bold {
		t.Errorf("expected a bold generic face with a line, got: %+v", missing)
	}
	if fc := ff.face(2, quillFont{name: "No Such Font Book"}); fc.bold {
		t.Errorf("expected a regular face, got: %+v", fc)
	}
	// a font of Windows that ivy lacks takes the line and the average width
	// of the table of D111, and the layout draws it with its generic family
	for _, tt := range []struct {
		f             quillFont
		generic       string
		line, avg     float64
		avgOfFallback bool
	}{
		{quillFont{name: "Gill Sans MT", family: familySwiss}, "sans-serif", (1903 + 472) / 2048.0, 834 / 2048.0, false},
		{quillFont{name: "Garamond"}, "serif", (1765 + 539) / 2048.0, 793 / 2048.0, false},
		// the table OS/2 of Georgia has the version 3, so its line has the
		// typographic metrics and its average width is not in the table
		{quillFont{name: "Georgia", family: familyRoman}, "serif", (1549 + 444 + 198) / 2048.0, 0, true},
	} {
		fc := ff.resolve(tt.f)
		if fc.family != tt.f.name || fc.generic != tt.generic || math.Abs(fc.line-tt.line) > 1e-9 {
			t.Errorf("%s: expected %s with a line of %g, got: %+v", tt.f.name, tt.generic, tt.line, fc)
		}
		if tt.avgOfFallback && fc.avg <= 0 || !tt.avgOfFallback && math.Abs(fc.avg-tt.avg) > 1e-9 {
			t.Errorf("%s: expected an average width of %g, got: %+v", tt.f.name, tt.avg, fc)
		}
	}
	gill := &textStyle{q: &quillDoc{fonts: []quillFont{{name: "Gill Sans MT"}}}, faces: &fontFaces{db: ff.db}}
	var gs drawingml.RunStyle
	gill.runStyle(&gs, []byte{charFont, 0x8A, 14, 0, 0, 0, 0x02, 0x88, 8, 0, 0, 0, 0x00, 0x18, 0, 0})
	if gs.Latin.Or("") != "Gill Sans MT" || gs.Generic.Or("") != "sans-serif" {
		t.Errorf("expected Gill Sans MT and sans-serif, got: %+v", gs)
	}
	// a paragraph takes the line of the font of its first run with text
	font := []byte{charFont, 0x8A, 14, 0, 0, 0, 0x02, 0x88, 8, 0, 0, 0, 0x00, 0x18, 0, 0}
	q := &quillDoc{
		units:    utf16.Encode([]rune("text\r")),
		fonts:    []quillFont{{name: "Go"}},
		charRuns: []fmtRun{{end: 5, props: font}},
	}
	ts := &textStyle{q: q, faces: ff}
	paras := ts.paragraphs(0, 5)
	if len(paras) != 1 || paras[0].Style.LineFactor.Or(0) != fc.line {
		t.Errorf("expected the line factor %g of the font, got: %+v", fc.line, paras)
	}
}

// TestSpacing checks the spacing of the characters of a run: the block of
// the spacing in EMUs, and the tracking, which adds a part of the average
// width of the characters of the font.
func TestSpacing(t *testing.T) {
	d := &Document{}
	ff := &fontFaces{db: d.fonts()}
	fc := ff.face(0, quillFont{name: "Go"})
	if fc.avg <= 0 {
		t.Fatalf("expected the average width of the font Go, got: %+v", fc)
	}
	var props []byte
	props = append(props, charSize, 0x22)
	props = le.AppendUint32(props, 10*12700)
	props = append(props, charSpacing, 0x22)
	props = le.AppendUint32(props, 31750)
	props = append(props, charTracking, 0x1A, 0xE2, 0x04)
	props = append(props, charFont, 0x8A, 14, 0, 0, 0, 0x02, 0x88, 8, 0, 0, 0, 0x00, 0x18, 0, 0)
	q := &quillDoc{
		units:    utf16.Encode([]rune("a\nb\r")),
		fonts:    []quillFont{{name: "Go"}},
		charRuns: []fmtRun{{end: 4, props: props}},
	}
	ts := &textStyle{q: q, faces: ff}
	paras := ts.paragraphs(0, 4)
	if len(paras) != 1 || len(paras[0].Runs) != 3 || !paras[0].Runs[1].Break {
		t.Fatalf("expected a run, a break and a run, got: %+v", paras)
	}
	want := 2.5 + 0.25*fc.avg*10
	if got := paras[0].Runs[0].Style.Spacing.Or(0); math.Abs(got-want) > 1e-9 {
		t.Errorf("expected the spacing %g, got: %g", want, got)
	}
}

// TestFDP checks a page of the formats of runs: the ends of the runs, in
// code units of the text, and their formats.
func TestFDP(t *testing.T) {
	b := make([]byte, 64)
	le.PutUint16(b, 2)
	// the text starts at the byte 0x200 of the stream
	le.PutUint32(b[8:], 0x200+2*5)
	le.PutUint32(b[12:], 0x200+2*9)
	le.PutUint16(b[16:], 0)
	le.PutUint16(b[18:], 32)
	copy(b[32:], []byte{8, 0, 0, 0, charBold, 0x0A, 0, 0})
	runs := fdp(b, 0x200)
	if len(runs) != 2 || runs[0].end != 5 || runs[1].end != 9 || runs[0].props != nil || len(runs[1].props) != 4 {
		t.Fatalf("expected two runs, got: %+v", runs)
	}
	if got := propsAt(runs, 6); len(got) != 4 {
		t.Errorf("expected the format of the second run, got: %v", got)
	}
	if got := propsAt(runs, 20); got != nil {
		t.Errorf("expected no format past the runs, got: %v", got)
	}
}

// TestField checks the fields of the text: the number of the page for a
// field of the page, and nothing for the mark of a hyperlink.
func TestField(t *testing.T) {
	ts := &textStyle{q: &quillDoc{}, page: 12}
	for _, tt := range []struct {
		props []byte
		want  string
	}{
		{[]byte{charField, 0x12, fieldPage, 0xFF}, "12"},
		{[]byte{charField, 0x12, fieldLink, 0x6D}, ""},
		{nil, "#"},
	} {
		if got := string(utf16.Decode(ts.field(nil, tt.props))); got != tt.want {
			t.Errorf("% x: got %q, want %q", tt.props, got, tt.want)
		}
	}
}

// TestStoryHyphens checks the hyphenation of the stories from the part
// MCLD: the flag of type 0x0A hyphenates a story, the flag of type 0x02
// does not, and a story without the flag hyphenates with the default zone.
func TestStoryHyphens(t *testing.T) {
	u32 := func(v uint32) []byte { return le.AppendUint32(nil, v) }
	list := func(blocks ...byte) []byte { return append(u32(uint32(4+len(blocks))), blocks...) }
	b := make([]byte, 0, 96)
	for _, v := range []uint32{3, 3, 1, 2, 3} {
		b = append(b, u32(v)...)
	}
	// the first story hyphenates with a zone of 0.5 inches, in two frames
	b = append(b, list(mcldHyphenate, 0x0A, mcldHyphenZone, 0x22, 0xF0, 0xF9, 0x06, 0x00)...)
	b = append(b, u32(2)...)
	b = append(b, list(0x00, 0x22, 1, 0, 0, 0)...)
	b = append(b, list(0x00, 0x22, 2, 0, 0, 0)...)
	// the second story does not hyphenate
	b = append(b, list(mcldHyphenate, 0x02)...)
	b = append(b, u32(0)...)
	// the third story gives no flag
	b = append(b, list()...)
	b = append(b, u32(0)...)
	stories := []story{{id: 5}, {id: 7}, {id: 9}}
	hs := storyHyphens(b, stories)
	for id, want := range map[int]hyphenation{5: {true, 36}, 7: {false, defaultHyphenZone}, 9: {true, defaultHyphenZone}} {
		if got, ok := hs[id]; !ok || got != want {
			t.Errorf("story %d: expected %+v, got: %+v, %t", id, want, got, ok)
		}
	}
	ts := &textStyle{q: &quillDoc{hyphens: hs}}
	if got := ts.storyHyphenation(11); got != (hyphenation{true, defaultHyphenZone}) {
		t.Errorf("expected a story without an entry to hyphenate, got: %+v", got)
	}
	// a cut part gives the stories that it holds, and does not panic
	for n := range len(b) {
		_ = storyHyphens(b[:n], stories)
	}
}

// TestStoryLang checks the language of a story from the locale of its
// first run, and the default language of a story without a locale.
func TestStoryLang(t *testing.T) {
	q := &quillDoc{
		stories:  []story{{id: 2, start: 0, end: 4}, {id: 3, start: 4, end: 8}},
		charRuns: []fmtRun{{end: 4, props: []byte{charLocale, 0x22, 0x09, 0x08, 0, 0}}, {end: 8}},
	}
	ts := &textStyle{q: q}
	if got := ts.storyLang(2); got != "en-GB" {
		t.Errorf("expected en-GB, got: %q", got)
	}
	if got := ts.storyLang(3); got != defaultLang {
		t.Errorf("expected %q, got: %q", defaultLang, got)
	}
}

// TestSpaceAfterMargins checks that the space after a paragraph of a flow
// is a margin, which does not need to fit at the bottom of a frame, and
// that the text of a paragraph stays as it is.
func TestSpaceAfterMargins(t *testing.T) {
	doc := `<p style="font-size:10pt;padding-top:2pt;padding-bottom:6pt;">a;padding-bottom:1pt</p>`
	want := `<p style="font-size:10pt;padding-top:2pt;margin-bottom:6pt;">a;padding-bottom:1pt</p>`
	if got := spaceAfterMargins(doc); got != want {
		t.Errorf("got %s", got)
	}
}

// TestOverflowBaselines checks that the last line of a frame of a flow
// stays in the frame when its baseline is in the frame.
func TestOverflowBaselines(t *testing.T) {
	doc := `<html><head><style>p { margin: 0 }</style></head><body><p>a</p></body></html>`
	want := `<html><head><style>p { margin: 0 }
html { -ivy-page-overflow: baseline }
</style></head><body><p>a</p></body></html>`
	if got := overflowBaselines(doc); got != want {
		t.Errorf("got %s", got)
	}
}
