package pub

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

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

// TestBands checks the parts of a frame around the shapes in it.
func TestBands(t *testing.T) {
	outs := []odraw.Rect{{Left: 0, Top: 40, Right: 60, Bottom: 60}}
	l, r, ok := freeSpan(0, 100, 40, 60, outs)
	if !ok || l != 60 || r != 100 {
		t.Errorf("expected the span from 60 to 100, got: %v %v %v", l, r, ok)
	}
	if _, _, ok := freeSpan(0, 100, 40, 60, []odraw.Rect{{Left: 0, Top: 0, Right: 90, Bottom: 100}}); ok {
		t.Error("expected no span narrower than the limit")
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
	q := &quillDoc{fonts: []string{"Arial", "Garamond"}, colors: []uint32{0x08000001}}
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
