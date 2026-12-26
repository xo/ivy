package drawingml

import (
	"math"
	"strings"
	"testing"

	"github.com/xo/okage"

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
	for _, prst := range []string{"textNoShape", "textButton", "textUnknown"} {
		if tb := warpBody(t, `<a:bodyPr><a:prstTxWarp prst="`+prst+`"/></a:bodyPr>`); tb.warped() {
			t.Errorf("%s: expected no warp", prst)
		}
	}
	tb = warpBody(t, `<a:bodyPr><a:prstTxWarp prst="textArchUp"/></a:bodyPr>`)
	if a := tb.Body.Warp.V.archAngle(); a != 180 {
		t.Errorf("expected the default angle of 180 degrees, got %g", a)
	}
}

// TestWaveWarp checks that the curves of textWave1 come from
// presetTextWarpDefinitions.xml, and that its shift slants the text.
func TestWaveWarp(t *testing.T) {
	nan := math.NaN()
	wp := envelopeWarp(TextWarp{Preset: "textWave1", Adjust: [2]float64{nan, nan}}, 200, 100)
	if wp == nil {
		t.Fatal("expected a warp")
	}
	// adj1 is 12500: the ends of the top curve are at 12.5% of the height,
	// and the bottom curve mirrors it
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
	other := envelopeWarp(TextWarp{Preset: "textWave2", Adjust: [2]float64{nan, nan}}, 200, 100)
	if _, y := other(0.25, 0); !(y > 0.125) {
		t.Errorf("textWave2: expected the top to go down at a quarter, got %g", y)
	}
	// a negative shift moves the top curve right of the bottom curve
	sh := envelopeWarp(TextWarp{Preset: "textWave1", Adjust: [2]float64{12500, -5000}}, 200, 100)
	tx, _ := sh(0, 0)
	bx, _ := sh(0, 1)
	if !(tx > bx) {
		t.Errorf("expected the shift to slant the text, got the top at %g and the bottom at %g", tx, bx)
	}
}

// TestEnvelopeWarps checks that each preset text warp of two or more paths
// gives a warp that keeps the text near its box, and that the arches and
// the buttons give none.
func TestEnvelopeWarps(t *testing.T) {
	nan := math.NaN()
	for _, g := range warpGeometries {
		wp := envelopeWarp(TextWarp{Preset: g.name, Adjust: [2]float64{nan, nan}}, 200, 100)
		switch {
		case archCurves[g.name] || strings.HasPrefix(g.name, "textButton"):
			if wp != nil {
				t.Errorf("%s: expected no envelope", g.name)
			}
			continue
		case wp == nil:
			t.Errorf("%s: expected an envelope", g.name)
			continue
		}
		for _, uv := range [][2]float64{{0, 0}, {0.5, 0.5}, {1, 1}} {
			x, y := wp(uv[0], uv[1])
			if math.IsNaN(x) || math.IsNaN(y) || x < -0.1 || x > 1.1 || y < -0.1 || y > 1.1 {
				t.Errorf("%s: (%g, %g) maps out of the box to (%g, %g)", g.name, uv[0], uv[1], x, y)
			}
		}
	}
}

// TestWarpAdvance checks that the text of a warp fits its advance to the
// box, with the spaces at its end, as PowerPoint draws "Text Wave 1 " on
// page 2 of libreoffice/pptx/tdf114848.pptx: the ink ends short of the
// right of the box.
func TestWarpAdvance(t *testing.T) {
	s := NewScene(ivy.Config{})
	right := func(text string) float32 {
		t.Helper()
		c := &Colors{Theme: testTheme}
		body := parse(t, `<a:txBody><a:bodyPr><a:prstTxWarp prst="textWave1"><a:avLst/></a:prstTxWarp></a:bodyPr>`+
			`<a:p><a:r><a:rPr sz="5400"/><a:t>`+text+`</a:t></a:r></a:p></a:txBody>`)
		pr, _ := child(body, "bodyPr")
		var list ListStyle
		paths := s.wordArt(c.ParseTextBody(body, &list, nil, ParseBodyStyle(pr), Fields{}), testTheme, 300, 100)
		if len(paths) == 0 {
			t.Fatal("expected the paths of the text")
		}
		b, ok := paths[0].path.ComputeTightBounds()
		if !ok {
			t.Fatal("expected the bounds of the text")
		}
		return b.Right()
	}
	full, spaced := right("Text Wave 1"), right("Text Wave 1 ")
	if !(full > 290) || !(spaced < full-5) {
		t.Errorf("expected the text to end near 300 without a space and short of it with one, got %g and %g", full, spaced)
	}
}

// TestArchText checks that the first baseline of the text of an arch runs
// along the ellipse of the box, that the widest line of a WordArt object
// fills the arc, and that the second line stacks out of the box.
func TestArchText(t *testing.T) {
	s := NewScene(ivy.Config{})
	tb := warpBody(t, `<a:bodyPr fromWordArt="1"><a:prstTxWarp prst="textArchDown"><a:avLst><a:gd name="adj" fmla="val 0"/></a:avLst></a:prstTxWarp></a:bodyPr>`)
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

// TestArchTextSize checks that the text of an arch that is not a WordArt
// object keeps its size, and that an arch up whose angle is past the top
// runs the long way round, clockwise from the angle, as PowerPoint draws
// libreoffice/pptx/tdf116350-texteffects.pptx.
func TestArchTextSize(t *testing.T) {
	s := NewScene(ivy.Config{})
	bounds := func(bodyPr string, w, h float64) okage.Rect {
		t.Helper()
		paths := s.wordArt(warpBody(t, bodyPr), testTheme, w, h)
		if len(paths) == 0 {
			t.Fatal("expected the paths of the text")
		}
		b, ok := paths[0].path.ComputeTightBounds()
		if !ok {
			t.Fatal("expected the bounds of the first line")
		}
		return b
	}
	// the first line of 18 points along the top of a box of 600 by 300
	// points: it starts at the left end of the arc, and does not reach
	// the top of the box
	b := bounds(`<a:bodyPr><a:prstTxWarp prst="textArchUp"><a:avLst/></a:prstTxWarp></a:bodyPr>`, 600, 300)
	if b.Left() > 10 || b.Right() > 300 || b.Top() < 10 {
		t.Errorf("expected the text at its size at the start of the arc, got %v", b)
	}
	// stretched, it fills the whole arc
	b = bounds(`<a:bodyPr fromWordArt="1"><a:prstTxWarp prst="textArchUp"><a:avLst/></a:prstTxWarp></a:bodyPr>`, 600, 300)
	if b.Right() < 580 || b.Top() > 0 {
		t.Errorf("expected the text over the whole arc, got %v", b)
	}
	// from 307 degrees, the arc goes down the right side: the text starts
	// near the top right and goes below the middle of the box
	b = bounds(`<a:bodyPr><a:prstTxWarp prst="textArchUp"><a:avLst><a:gd name="adj" fmla="val 18422138"/></a:avLst></a:prstTxWarp></a:bodyPr>`, 200, 100)
	if b.Bottom() < 60 || b.Right() < 180 {
		t.Errorf("expected the text down the right side of the ellipse, got %v", b)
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

// TestTableBackground checks that the background of a table style, which
// Themed Style 2 gives as a reference to a fill of the theme, fills a table
// that gives no fill of its own.
func TestTableBackground(t *testing.T) {
	st := parse(t, `<a:tblStyle styleId="x"><a:tblBg><a:fill><a:solidFill><a:srgbClr val="4472C4"/></a:solidFill></a:fill></a:tblBg>`+
		`<a:wholeTbl><a:tcStyle><a:fill><a:noFill/></a:fill></a:tcStyle></a:wholeTbl></a:tblStyle>`)
	tr := &Tree{Colors: &Colors{Theme: testTheme}}
	parts := tr.tableStyle(st, nil)
	bg, ok := parts["tblBg"]
	if !ok || !bg.fill.OK || bg.fill.V.Kind != PaintSolid {
		t.Fatalf("expected a solid background, got %+v", bg)
	}
	if c := bg.fill.V.Color; math.Round(c.R*255) != 0x44 || math.Round(c.G*255) != 0x72 || math.Round(c.B*255) != 0xC4 {
		t.Errorf("expected the color 4472C4, got %v", c)
	}
}

// TestTableGradient checks that a background of a table that is a
// gradient, as the fill of the theme of Themed Style 1, goes over the whole
// grid, and is not the mean of its colors (bnc480256.pptx of LibreOffice).
func TestTableGradient(t *testing.T) {
	red, blue := RGBA{R: 1, A: 1}, RGBA{B: 1, A: 1}
	tab := &Table{
		Cols: []float64{100},
		Rows: []TableRow{{Height: 50, Cells: []TableCell{{}}}, {Height: 50, Cells: []TableCell{{}}}},
		Fill: Paint{Kind: PaintGradient, Gradient: Gradient{Stops: []Stop{{Pos: 0, Color: red}, {Pos: 1, Color: blue}}, Angle: 90}},
	}
	s := NewScene(ivy.Config{})
	s.AddTable(tab, 100, 100, okage.IdentityTransform(), testTheme)
	pix, _ := okage.NewPixmap(100, 100)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	top, _ := pix.Pixel(50, 3)
	bottom, _ := pix.Pixel(50, 96)
	if top.Red() < 200 || top.Blue() > 60 || bottom.Blue() < 200 || bottom.Red() > 60 {
		t.Errorf("expected red at the top and blue at the bottom, got %v and %v", top, bottom)
	}
}

// TestCellGradient checks that a cell whose fill is a gradient draws it in
// its own box, under a table background of one color, and that the input
// keeps its fill (table-cell-fill.odp of LibreOffice).
func TestCellGradient(t *testing.T) {
	red, blue, green := RGBA{R: 1, A: 1}, RGBA{B: 1, A: 1}, RGBA{G: 1, A: 1}
	grad := Paint{Kind: PaintGradient, Gradient: Gradient{Stops: []Stop{{Pos: 0, Color: red}, {Pos: 1, Color: blue}}, Angle: 0}}
	tab := &Table{
		Cols: []float64{50, 50},
		Rows: []TableRow{{Height: 100, Cells: []TableCell{{Fill: grad}, {}}}},
		Fill: Solid(green),
	}
	s := NewScene(ivy.Config{})
	s.AddTable(tab, 100, 100, okage.IdentityTransform(), testTheme)
	if tab.Rows[0].Cells[0].Fill.Kind != PaintGradient {
		t.Fatal("expected the table to keep the fill of its cell")
	}
	pix, _ := okage.NewPixmap(100, 100)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	left, _ := pix.Pixel(3, 50)
	right, _ := pix.Pixel(46, 50)
	other, _ := pix.Pixel(75, 50)
	if left.Red() < 200 || right.Blue() < 200 || right.Red() > 60 || other.Green() < 200 || other.Red() > 60 {
		t.Errorf("expected red to blue in the first cell and green in the second, got %v, %v and %v", left, right, other)
	}
}

// TestNearestGeometry checks that the custom geometry of a layout wins over
// the preset geometry of its master, so that a placeholder of the slide
// takes the paths of the layout (custgeom-nofill-path.pptx of LibreOffice).
func TestNearestGeometry(t *testing.T) {
	layout := parse(t, `<a:sp><a:spPr><a:custGeom><a:pathLst><a:path w="2" h="1"><a:moveTo><a:pt x="0" y="0"/></a:moveTo>`+
		`<a:lnTo><a:pt x="1" y="0"/></a:lnTo><a:lnTo><a:pt x="1" y="1"/></a:lnTo><a:close/></a:path></a:pathLst></a:custGeom></a:spPr></a:sp>`)
	master := parse(t, `<a:sp><a:spPr><a:prstGeom prst="ellipse"/></a:spPr></a:sp>`)
	sp := &shapeProps{chain: []Inherited{{Node: layout}, {Node: master}}}
	e, _, ok := sp.findFirst(nil, "prstGeom", "custGeom")
	if !ok || e.TagName().Name() != "custGeom" {
		t.Fatalf("expected the custom geometry of the layout, got %v", e.TagName().Name())
	}
	tr := &Tree{}
	if p := tr.preset(sp, nil); p != "" {
		t.Errorf("expected no preset for a custom geometry, got %q", p)
	}
}
