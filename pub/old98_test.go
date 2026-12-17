package pub

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestOld98 checks the pages of a publication of Publisher 98: the pages
// with shapes, a rectangle with its fill and its line, and the text of a
// story in its frames.
func TestOld98(t *testing.T) {
	long := strings.Repeat("word word word word\r", 30)
	d := openPub(t, fixture.Publication{
		V98: true,
		W:   400, H: 300,
		Stories: []string{"First\rSecond\r", long},
		Pages: []fixture.PubPage{
			{Shapes: []fixture.PubShape{
				{X: 20, Y: 20, W: 200, H: 100, Story: 1},
				{X: 250, Y: 150, W: 100, H: 100, Fill: 0x00FF00, Filled: true},
			}},
			{Shapes: []fixture.PubShape{
				{X: 10, Y: 10, W: 150, H: 60, Story: 2},
				{X: 210, Y: 10, W: 150, H: 60, Story: 2},
			}},
		},
	})
	if n, err := d.PageCount(t.Context()); err != nil || n != 2 {
		t.Fatalf("expected 2 pages, got: %d, %v", n, err)
	}
	p := pubPage(t, d, 0)
	if w, h := p.Size(); w != 400 || h != 300 {
		t.Errorf("expected 400x300 points, got: %vx%v", w, h)
	}
	img := render(t, p)
	if !inked(img, image.Rect(20, 20, 220, 120)) {
		t.Error("expected the text in the frame")
	}
	if got := nrgba(img, 300, 200); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("expected green in the rectangle, got: %v", got)
	}
	if !inked(img, image.Rect(248, 190, 253, 210)) {
		t.Error("expected the line of the rectangle")
	}
	img = render(t, pubPage(t, d, 1))
	if !inked(img, image.Rect(10, 10, 160, 70)) || !inked(img, image.Rect(210, 10, 360, 70)) {
		t.Error("expected the text of the story in both frames")
	}
	if inked(img, image.Rect(0, 80, 400, 300)) {
		t.Error("expected no text below the frames")
	}
}
