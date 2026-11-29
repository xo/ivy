package drawingml

import (
	"math"
	"testing"

	"github.com/xo/ivy"
)

// warpBody returns a text body of two paragraphs with the preset text warp
// of the body properties bodyPr.
func warpBody(t *testing.T, bodyPr string) *TextBody {
	t.Helper()
	c := &Colors{Theme: testTheme}
	body := parse(t, `<a:txBody>`+bodyPr+`<a:p><a:r><a:rPr sz="1800"/><a:t>This is a long first line.</a:t></a:r></a:p>`+
		`<a:p><a:r><a:rPr sz="1800"/><a:t>Short</a:t></a:r></a:p></a:txBody>`)
	pr, _ := child(body, "bodyPr")
	var list ListStyle
	return c.ParseTextBody(body, &list, nil, ParseBodyStyle(pr), Fields{})
}

// TestParseTextWarp checks that a:prstTxWarp gives the warp and its adjust
// values, and that textNoShape and an unknown warp draw no warp.
func TestParseTextWarp(t *testing.T) {
	tb := warpBody(t, `<a:bodyPr><a:prstTxWarp prst="textWave1"><a:avLst><a:gd name="adj1" fmla="val 12500"/>`+
		`<a:gd name="adj2" fmla="val -5661"/></a:avLst></a:prstTxWarp></a:bodyPr>`)
	w := tb.Body.Warp.V
	if !tb.warped() || w.Preset != "textWave1" || w.Adjust != [2]float64{12500, -5661} {
		t.Errorf("expected textWave1 with 12500 and -5661, got %+v", w)
	}
	for _, prst := range []string{"textNoShape", "textRingInside"} {
		if tb := warpBody(t, `<a:bodyPr><a:prstTxWarp prst="`+prst+`"/></a:bodyPr>`); tb.warped() {
			t.Errorf("%s: expected no warp", prst)
		}
	}
	tb = warpBody(t, `<a:bodyPr><a:prstTxWarp prst="textArchUp"/></a:bodyPr>`)
	if v := tb.Body.Warp.V.values(); len(v) != 1 || v[0] != 180 {
		t.Errorf("expected the default angle of 180 degrees, got %v", v)
	}
}

// TestWaveWarp checks that the edges of the wave of textWave1 are the top
// and the bottom of the shape wave, and that its shift slants the text.
func TestWaveWarp(t *testing.T) {
	nan := math.NaN()
	wp := waveWarp(TextWarp{Preset: "textWave1", Adjust: [2]float64{nan, nan}}, 200, 100)
	if wp == nil {
		t.Fatal("expected a warp")
	}
	// adj1 is 12500: the ends of the top edge are at 12.5% of the height,
	// and the bottom edge mirrors it
	if x, y := wp(0, 0); math.Abs(x) > 1e-6 || math.Abs(y-0.125) > 1e-3 {
		t.Errorf("expected the top left at (0, 0.125), got (%g, %g)", x, y)
	}
	if x, y := wp(1, 1); math.Abs(x-1) > 1e-6 || math.Abs(y-0.875) > 1e-3 {
		t.Errorf("expected the bottom right at (1, 0.875), got (%g, %g)", x, y)
	}
	// the wave goes up and then down along the top
	if _, y := wp(0.25, 0); !(y < 0.125) {
		t.Errorf("expected the top to go up at a quarter, got %g", y)
	}
	if _, y := wp(0.75, 0); !(y > 0.125) {
		t.Errorf("expected the top to go down at three quarters, got %g", y)
	}
	flip := waveWarp(TextWarp{Preset: "textWave2", Adjust: [2]float64{nan, nan}}, 200, 100)
	if _, y := flip(0.25, 0); !(y > 0.125) {
		t.Errorf("textWave2: expected the top to go down at a quarter, got %g", y)
	}
	// a negative shift moves the top edge right of the bottom edge
	sh := waveWarp(TextWarp{Preset: "textWave1", Adjust: [2]float64{12500, -5000}}, 200, 100)
	tx, _ := sh(0, 0)
	bx, _ := sh(0, 1)
	if !(tx > bx) {
		t.Errorf("expected the shift to slant the text, got the top at %g and the bottom at %g", tx, bx)
	}
}

// TestArchText checks that the first baseline of the text of an arch runs
// along the ellipse of the box, that the widest line fills the arc, and that
// the second line stacks out of the box.
func TestArchText(t *testing.T) {
	s := NewScene(ivy.Config{})
	tb := warpBody(t, `<a:bodyPr><a:prstTxWarp prst="textArchDown"><a:avLst><a:gd name="adj" fmla="val 0"/></a:avLst></a:prstTxWarp></a:bodyPr>`)
	paths := s.wordArt(tb, testTheme, 200, 100)
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths, got %d", len(paths))
	}
	first, ok := paths[0].path.ComputeTightBounds()
	if !ok {
		t.Fatal("expected the bounds of the first line")
	}
	// an arch down from 0 degrees spans the bottom half of the ellipse,
	// and the glyphs stand inside it
	if first.Left() < -5 || first.Right() > 205 || first.Bottom() > 106 || first.Top() < 40 {
		t.Errorf("expected the first line on the bottom half of the ellipse, got %v", first)
	}
	second, ok := paths[1].path.ComputeTightBounds()
	if !ok {
		t.Fatal("expected the bounds of the second line")
	}
	// the second line is short, and it starts at the left end of the arc
	if !(second.Left() < 0) {
		t.Errorf("expected the second line out of the box at the left, got %v", second)
	}
}

// TestEllipseArc checks the length of an arc of a circle, and the points
// along it and out of it.
func TestEllipseArc(t *testing.T) {
	e := newEllipseArc(10, 10, -math.Pi/2, math.Pi, false)
	if math.Abs(e.length-10*math.Pi) > 0.01 {
		t.Errorf("expected a length of %g, got %g", 10*math.Pi, e.length)
	}
	// the arc goes counterclockwise under the bottom, from the left
	if x, y := e.at(0, 0); math.Abs(x+10) > 1e-6 || math.Abs(y) > 1e-6 {
		t.Errorf("expected the start at (-10, 0), got (%g, %g)", x, y)
	}
	if x, y := e.at(e.length/2, 2); math.Abs(x) > 0.05 || math.Abs(y-12) > 0.05 {
		t.Errorf("expected the middle 2 points out at (0, 12), got (%g, %g)", x, y)
	}
}
