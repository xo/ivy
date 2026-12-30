package drawingml

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
)

// The tests of this file come from the faults that the visual review found
// in the drawings of Office.

func TestPictureResolution(t *testing.T) {
	blue := color.NRGBA{0, 0, 255, 255}
	for _, c := range []struct {
		name string
		data []byte
		dpi  float64
	}{
		{"jpeg of 300 dpi", fixture.JPEGDPI(fixture.JPEG(4, 4, blue), 300), 300},
		{"png of 144 dpi", fixture.PNGDPI(fixture.PNG(4, 4, blue), 144), 144},
		{"png without a resolution", fixture.PNG(4, 4, blue), 96},
		{"not a picture", []byte("text"), 96},
	} {
		t.Run(c.name, func(t *testing.T) {
			x, y := NewPicture(c.data, ivy.Config{}).Resolution()
			if x < c.dpi-0.5 || x > c.dpi+0.5 || y < c.dpi-0.5 || y > c.dpi+0.5 {
				t.Errorf("expected %g dots per inch, got %g by %g", c.dpi, x, y)
			}
		})
	}
}

// TestTileResolution checks that a picture that repeats takes the size of
// its pixels at its resolution: 64 pixels at 144 dots per inch are 32
// points.
func TestTileResolution(t *testing.T) {
	img := fixture.Image(64, 64, color.NRGBA{255, 0, 0, 255})
	for x := 32; x < 64; x++ {
		for y := range 64 {
			img.Set(x, y, color.NRGBA{0, 0, 255, 255})
		}
	}
	data := fixture.PNGDPI(encodePNG(t, img), 144)
	pt := Paint{Kind: PaintPicture, Picture: NewPicture(data, ivy.Config{}), Opacity: 1,
		Tile: &Tile{SX: 1, SY: 1, Flip: "none", Align: "tl"}}
	s := NewScene(ivy.Config{})
	box, _ := okage.RectFromXYWH(0, 0, 64, 64)
	s.AddFigure(&Figure{
		Transform: okage.IdentityTransform(), W: 64, H: 64,
		Paths: []Path{{Path: okage.PathFromRect(box)}},
		Fill:  pt, Line: Line{Paint: Paint{Kind: PaintNone}},
	})
	pix, _ := okage.NewPixmap(64, 64)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	// the tile is 32 points across: red from 0 to 16, blue from 16 to 32,
	// and red again from 32
	for _, c := range []struct {
		x    uint32
		blue bool
	}{{8, false}, {24, true}, {40, false}, {56, true}} {
		p, _ := pix.Pixel(c.x, 8)
		if (p.Blue() > 128) != c.blue {
			t.Errorf("pixel %d: expected blue %v, got %v", c.x, c.blue, p)
		}
	}
}

func TestGroupSpace(t *testing.T) {
	// the children of a box of 10 by 20 map onto a group of 20 by 60
	s := space{m: okage.IdentityTransform(), sx: 2, sy: 3, ox: 100, oy: 200}
	x := s.place(Xfrm{X: 105, Y: 210, W: 5, H: 10, OK: true})
	if x.X != 10 || x.Y != 30 || x.W != 10 || x.H != 30 {
		t.Errorf("expected the box (10, 30) of 10 by 30, got (%g, %g) of %g by %g", x.X, x.Y, x.W, x.H)
	}
	// the identity space leaves the box as it is
	if got := rootSpace(okage.IdentityTransform()).place(Xfrm{X: 1, Y: 2, W: 3, H: 4}); got.X != 1 || got.W != 3 {
		t.Errorf("expected the same box, got %+v", got)
	}
}

// TestBoxOverflow checks that the text of a box anchored at its middle
// overflows the box by the same amount at its top and at its bottom, and
// the text anchored at the bottom overflows at the top.
func TestBoxOverflow(t *testing.T) {
	c := &Colors{Theme: testTheme}
	var list ListStyle
	for _, a := range []struct {
		anchor string
		up     bool
	}{{"t", false}, {"ctr", true}, {"b", true}} {
		body := parse(t, `<a:txBody><a:bodyPr anchor="`+a.anchor+`"/><a:p><a:r><a:t>text</a:t></a:r></a:p></a:txBody>`)
		tb := c.ParseTextBody(body, &list, nil, ParseBodyStyle(parse(t, `<a:bodyPr anchor="`+a.anchor+`"/>`)), Fields{})
		box, ok := tb.Box(testTheme, 200, 40)
		if !ok {
			t.Fatal("expected a box")
		}
		// the page of the text starts above the box when the text can
		// overflow upward
		if up := box.Transform.TY < 0; up != a.up {
			t.Errorf("anchor %s: expected the page above the box %v, got the offset %g", a.anchor, a.up, box.Transform.TY)
		}
		if a.anchor == "ctr" && !strings.Contains(box.HTML, `vertical-align:middle`) {
			t.Errorf("anchor ctr: expected the middle alignment:\n%s", box.HTML)
		}
	}
}

// TestBoxInsetsTallerThanBox checks that the middle of the text of a box
// whose insets are taller than the box is where the insets put it, above
// the bottom of the box, as on the slide of poi/pptx/with-japanese.pptx.
func TestBoxInsetsTallerThanBox(t *testing.T) {
	c := &Colors{Theme: testTheme}
	var list ListStyle
	bodyPr := `<a:bodyPr anchor="ctr" tIns="914400" bIns="914400"/>`
	body := parse(t, `<a:txBody>`+bodyPr+`<a:p><a:r><a:t>text</a:t></a:r></a:p></a:txBody>`)
	tb := c.ParseTextBody(body, &list, nil, ParseBodyStyle(parse(t, bodyPr)), Fields{})
	box, ok := tb.Box(testTheme, 200, 10)
	if !ok {
		t.Fatal("expected a box")
	}
	// the text area is 72 + (10 - 144) / 2 = 5 points below the top of
	// the box, the middle of the box, and the page is centered there
	if got := float64(box.Transform.TY) + box.Height/2; math.Abs(got-5) > 0.01 {
		t.Errorf("expected the middle of the text at 5, got %g", got)
	}
}

// encodePNG returns img as a PNG file.
func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestTextSpacing checks the spacing of the lines and the paragraphs of a
// text body, as PowerPoint draws backgrounds.pptx: a line of single
// spacing is 1.2 times the size of the text, and a space before of 20
// percent is 20 percent of that line. A break at the end of a paragraph
// starts an empty line, as in the titles of custom-geometry.ppt, as high
// as the size of the break.
func TestTextSpacing(t *testing.T) {
	c := &Colors{Theme: testTheme}
	body := parse(t, `<a:txBody><a:bodyPr/>`+
		`<a:p><a:pPr><a:spcBef><a:spcPct val="20000"/></a:spcBef></a:pPr><a:r><a:rPr sz="3200"/><a:t>one</a:t></a:r></a:p>`+
		`<a:p><a:pPr><a:spcBef><a:spcPct val="20000"/></a:spcBef></a:pPr><a:r><a:rPr sz="3200"/><a:t>two</a:t></a:r><a:br/></a:p>`+
		`</a:txBody>`)
	var list ListStyle
	tb := c.ParseTextBody(body, &list, nil, BodyStyle{}, Fields{})
	box, ok := tb.Box(testTheme, 300, 200)
	if !ok {
		t.Fatal("expected a text box")
	}
	for _, want := range []string{
		`line-height:1.2;`,
		`padding-top:7.68pt;`,
		`two</span><br><span style="font-size:18pt;`,
		`<br></span></p>`,
	} {
		if !strings.Contains(box.HTML, want) {
			t.Errorf("expected the document to hold %q:\n%s", want, box.HTML)
		}
	}
	// the first paragraph has no space before
	if n := strings.Count(box.HTML, "padding-top"); n != 1 {
		t.Errorf("expected one space before a paragraph, got %d", n)
	}
}

// TestTableVertical checks the text of a table cell that goes up, with
// vert="vert270", as in table-test2.pptx: the text turns in a box out of
// the flow, with lines as long as the rows of the cell, which grow to hold
// the text of their other cells.
func TestTableVertical(t *testing.T) {
	c := &Colors{Theme: testTheme}
	var list ListStyle
	text := func(s string) *TextBody {
		return c.ParseTextBody(parse(t, `<a:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="1000"/><a:t>`+s+`</a:t></a:r></a:p></a:txBody>`),
			&list, nil, BodyStyle{}, Fields{})
	}
	insets := [4]float64{7.2, 3.6, 7.2, 3.6}
	tab := &Table{
		Cols: []float64{50, 100},
		Rows: []TableRow{
			{Height: 20, Cells: []TableCell{
				{ColSpan: 1, RowSpan: 2, Insets: insets, Anchor: "t", Vert: "vert270", Text: text("up")},
				{ColSpan: 1, RowSpan: 1, Insets: insets, Anchor: "t", Text: text("a")},
			}},
			{Height: 40, Cells: []TableCell{
				{ColSpan: 1, RowSpan: 1, Insets: insets, Anchor: "t", Text: c.ParseTextBody(parse(t,
					`<a:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="1000"/><a:t>b</a:t></a:r><a:br/><a:r><a:rPr sz="1000"/><a:t>c</a:t></a:r></a:p></a:txBody>`),
					&list, nil, BodyStyle{}, Fields{})},
			}},
		},
	}
	doc, _, _ := tab.html(150, 40, testTheme)
	// the lines of the text that goes up are as long as the two rows
	// without the insets of the cell, 20 + 40 - 7.2 points, and the box is
	// as wide as the column without its insets
	for _, want := range []string{
		`transform:translate(0,52.8pt) rotate(-90deg)`,
		`width:52.8pt;`,
		`<tr style="height:35.59`,
		`up</span>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected the document to hold %q:\n%s", want, doc)
		}
	}
	// the row where the cell ends gives its height to its other cell, as
	// the layout gives the row the height of the whole cell
	if !strings.Contains(doc, `<tr><td style="vertical-align:top;padding:3.6pt 7.2pt 3.6pt 7.2pt;height:32.8pt`) {
		t.Errorf("expected the height of the row on its cell:\n%s", doc)
	}
}

// TestTableBorders checks the borders of the cells of a table, which
// PowerPoint draws on the lines of the grid: the padding of a cell is its
// inset without half of its border, an inset narrower than half of the
// border gives the rest to a negative margin of the text, and the table
// moves by half of its outer borders.
func TestTableBorders(t *testing.T) {
	c := &Colors{Theme: testTheme}
	var list ListStyle
	text := c.ParseTextBody(parse(t, `<a:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="1000"/><a:t>a</a:t></a:r></a:p></a:txBody>`),
		&list, nil, BodyStyle{}, Fields{})
	line := DefaultLine()
	line.Width, line.Paint = 2, Solid(RGBA{0, 0, 0, 1})
	tab := &Table{
		Cols: []float64{100},
		Rows: []TableRow{{Height: 20, Cells: []TableCell{{
			ColSpan: 1, RowSpan: 1, Insets: [4]float64{7.2, 0, 7.2, 3.6}, Anchor: "t", Text: text,
			Borders: [4]*Line{&line, &line, &line, &line},
		}}}},
	}
	doc, _, _ := tab.html(100, 20, testTheme)
	for _, want := range []string{
		`margin-left:-1pt;margin-top:-1pt`,
		`padding:0pt 6.2pt 2.6pt 6.2pt`,
		`<div style="margin:-1pt 0pt 0pt 0pt">`,
		`-ivy-line-baseline: win`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected the document to hold %q:\n%s", want, doc)
		}
	}
}

// TestPictureDuotone checks the colors of a:duotone: the luminance of a
// pixel takes it from the first color to the second.
func TestPictureDuotone(t *testing.T) {
	black, red := RGBA{0, 0, 0, 1}, RGBA{1, 0, 0, 1}
	for _, c := range []struct {
		in   color.NRGBA
		want color.NRGBA
	}{
		{color.NRGBA{255, 255, 255, 255}, color.NRGBA{255, 0, 0, 255}},
		{color.NRGBA{0, 0, 0, 255}, color.NRGBA{0, 0, 0, 255}},
		{color.NRGBA{255, 255, 255, 128}, color.NRGBA{255, 0, 0, 128}},
	} {
		base := NewPicture(fixture.PNG(2, 2, c.in), ivy.Config{})
		r := Recolor{Duotone: [2]RGBA{black, red}, HasDuotone: true}
		p := base.Recolor(r)
		if base.Recolor(r) != p {
			t.Error("expected the picture of the same colors once")
		}
		if err := p.decode(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(p.img.At(0, 0)).(color.NRGBA); got != c.want {
			t.Errorf("expected %v for %v, got %v", c.want, c.in, got)
		}
	}
}

// TestTextLink checks the text of a hyperlink, as PowerPoint draws the
// links of custom-geometry.pptx: the color hlink of the theme and an
// underline, when the run gives no color. The bullet keeps the color of
// the paragraph, the space after the last paragraph does not move the
// text, and the text does not kern.
func TestTextLink(t *testing.T) {
	theme := &Theme{Colors: map[string]color.NRGBA{"dk1": {0, 0, 0, 255}, "hlink": {0x05, 0x63, 0xc1, 255}}, Minor: Fonts{Latin: "Calibri"}}
	c := &Colors{Theme: theme}
	body := parse(t, `<a:txBody><a:bodyPr anchor="ctr"/><a:p><a:pPr><a:spcAft><a:spcPts val="1200"/></a:spcAft><a:buChar char="•"/></a:pPr>`+
		`<a:r><a:rPr><a:hlinkClick r:id="rId1"/></a:rPr><a:t>link</a:t></a:r>`+
		`<a:r><a:rPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill><a:hlinkClick r:id="rId1"/></a:rPr><a:t>red</a:t></a:r></a:p></a:txBody>`)
	var list ListStyle
	list[1].Run.Paint.Set(Solid(Black))
	tb := c.ParseTextBody(body, &list, nil, BodyStyle{}, Fields{})
	runs := tb.Paragraphs[0].Runs
	if got := runs[0].Style.Paint.V.Color; got != RGBAFrom(color.NRGBA{0x05, 0x63, 0xc1, 255}) || !runs[0].Style.Underline.V {
		t.Errorf("expected an underlined link of the color hlink, got %+v", runs[0].Style)
	}
	if got := runs[1].Style.Paint.V.Color; got != RGBAFrom(color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("expected a red link, got %v", got)
	}
	box, ok := tb.Box(theme, 300, 200)
	if !ok {
		t.Fatal("expected a text box")
	}
	for _, want := range []string{
		`font-kerning: none`,
		`color:rgba(0,0,0,1.000)">•</span>`,
	} {
		if !strings.Contains(box.HTML, want) {
			t.Errorf("expected the document to hold %q:\n%s", want, box.HTML)
		}
	}
	if strings.Contains(box.HTML, "padding-bottom") {
		t.Errorf("expected no space after the last paragraph:\n%s", box.HTML)
	}
}

// TestTextXfrm checks that the text of a shape of a drawing of SmartArt
// goes into the box of its dsp:txXfrm, as PowerPoint draws the diagrams of
// custom-geometry.pptx.
func TestTextXfrm(t *testing.T) {
	tree := parse(t, `<dsp:spTree xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram"><dsp:sp><dsp:spPr>`+
		`<a:xfrm><a:off x="0" y="0"/><a:ext cx="2540000" cy="1270000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></dsp:spPr>`+
		`<dsp:txBody><a:bodyPr lIns="0" tIns="0" rIns="0" bIns="0" anchor="ctr"/><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="2000"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:rPr><a:t>MM</a:t></a:r></a:p></dsp:txBody>`+
		`<dsp:txXfrm><a:off x="1270000" y="0"/><a:ext cx="1270000" cy="1270000"/></dsp:txXfrm></dsp:sp></dsp:spTree>`)
	s := NewScene(ivy.Config{})
	tr := &Tree{Ctx: t.Context(), Scene: s, Colors: &Colors{Theme: testTheme}}
	tr.Draw(tree, okage.IdentityTransform())
	pix, _ := okage.NewPixmap(200, 100)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	left, right := 0, 0
	for y := range 100 {
		for x := range 200 {
			p, _ := pix.Pixel(uint32(x), uint32(y))
			if p.Red() > 180 && p.Green() < 80 {
				if x < 100 {
					left++
				} else {
					right++
				}
			}
		}
	}
	if left > 0 || right < 20 {
		t.Errorf("expected the text in the right half, got %d red pixels on the left and %d on the right", left, right)
	}
}

// TestTextXfrmTurned checks that the text box of a shape of SmartArt that
// turns by 180 degrees, with its text box turned back by -180 degrees,
// stays where the text box is, at the top of the shape, as PowerPoint
// draws the bars of libreoffice/pptx/tdf150789.pptx.
func TestTextXfrmTurned(t *testing.T) {
	tree := parse(t, `<dsp:spTree xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram"><dsp:sp><dsp:spPr>`+
		`<a:xfrm rot="10800000"><a:off x="0" y="0"/><a:ext cx="2540000" cy="1270000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></dsp:spPr>`+
		`<dsp:txBody><a:bodyPr lIns="0" tIns="0" rIns="0" bIns="0" anchor="ctr"/><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="2000"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:rPr><a:t>MM</a:t></a:r></a:p></dsp:txBody>`+
		`<dsp:txXfrm rot="-10800000"><a:off x="0" y="0"/><a:ext cx="2540000" cy="635000"/></dsp:txXfrm></dsp:sp></dsp:spTree>`)
	s := NewScene(ivy.Config{})
	tr := &Tree{Ctx: t.Context(), Scene: s, Colors: &Colors{Theme: testTheme}}
	tr.Draw(tree, okage.IdentityTransform())
	pix, _ := okage.NewPixmap(200, 100)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	top, bottom := 0, 0
	for y := range 100 {
		for x := range 200 {
			p, _ := pix.Pixel(uint32(x), uint32(y))
			if p.Red() > 180 && p.Green() < 80 {
				if y < 50 {
					top++
				} else {
					bottom++
				}
			}
		}
	}
	if bottom > 0 || top < 20 {
		t.Errorf("expected the text in the top half, got %d red pixels at the top and %d at the bottom", top, bottom)
	}
}

// TestEffects checks the blur of a shadow and a compound line.
func TestEffects(t *testing.T) {
	s := NewScene(ivy.Config{})
	box, _ := okage.RectFromXYWH(0, 0, 40, 40)
	s.AddFigure(&Figure{
		Transform: okage.TransformFromTranslate(20, 20), W: 40, H: 40,
		Paths:  []Path{{Path: okage.PathFromRect(box)}},
		Fill:   Solid(White),
		Line:   Line{Paint: Paint{Kind: PaintNone}},
		Shadow: &Shadow{Color: Black, DX: 40, Blur: 8, SX: 1, SY: 1},
	})
	line, _ := okage.RectFromXYWH(0, 0, 60, 20)
	s.AddFigure(&Figure{
		Transform: okage.TransformFromTranslate(20, 120), W: 60, H: 20,
		Paths: []Path{{Path: okage.PathFromRect(line), Fill: FillNone, Stroke: true}},
		Fill:  Paint{Kind: PaintNone},
		Line:  Line{Paint: Solid(Black), Width: 9, Compound: "dbl", Cap: okage.LineCapButt, Join: okage.LineJoinMiter},
	})
	pix, _ := okage.NewPixmap(160, 160)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	gray := func(x, y uint32) uint8 {
		p, _ := pix.Pixel(x, y)
		return p.Red()
	}
	// the middle of the shadow is dark, and its edge is between dark and
	// white over the radius of the blur
	if g := gray(80, 40); g > 20 {
		t.Errorf("middle of the shadow: %d, expected dark", g)
	}
	if g := gray(100, 40); g < 60 || g > 200 {
		t.Errorf("edge of the shadow: %d, expected gray", g)
	}
	if g := gray(112, 40); g < 240 {
		t.Errorf("past the blur: %d, expected white", g)
	}
	// the double line of 9 points: a line of 3, a gap of 3 and a line of 3
	// across the top edge at y = 120
	if a, b, c := gray(50, 117), gray(50, 120), gray(50, 123); a > 60 || b < 200 || c > 60 {
		t.Errorf("double line: %d, %d, %d, expected dark, white, dark", a, b, c)
	}
}

// TestOverlayOwnFill checks that a fill overlay blends with the fill of its
// shape, and not with what is under the shape: a white fill at half
// opacity under a gray overlay that multiplies makes an opaque gray, and
// the red under the shape does not show through, as in the band of the
// theme Flow on page 1 of
// poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx.
func TestOverlayOwnFill(t *testing.T) {
	s := NewScene(ivy.Config{})
	box, _ := okage.RectFromXYWH(0, 0, 40, 40)
	s.AddFigure(&Figure{
		Transform: okage.IdentityTransform(), W: 40, H: 40,
		Paths: []Path{{Path: okage.PathFromRect(box)}},
		Fill:  Solid(RGBA{R: 1, A: 1}),
		Line:  Line{Paint: Paint{Kind: PaintNone}},
	})
	s.AddFigure(&Figure{
		Transform: okage.IdentityTransform(), W: 40, H: 40,
		Paths:   []Path{{Path: okage.PathFromRect(box)}},
		Fill:    Solid(RGBA{R: 1, G: 1, B: 1, A: 0.5}),
		Line:    Line{Paint: Paint{Kind: PaintNone}},
		Overlay: &Overlay{Fill: Solid(RGBA{R: 0.5, G: 0.5, B: 0.5, A: 1}), Blend: okage.BlendModeMultiply},
	})
	pix, _ := okage.NewPixmap(40, 40)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	p, _ := pix.Pixel(20, 20)
	if g := int(p.Green()); g < 115 || g > 140 || int(p.Red())-g > 8 {
		t.Errorf("expected gray, got %d %d %d", p.Red(), p.Green(), p.Blue())
	}
}

// renderPaint fills a box of w by h points with the paint and returns the
// pixels.
func renderPaint(t *testing.T, pt Paint, w, h int) *okage.Pixmap {
	t.Helper()
	s := NewScene(ivy.Config{})
	box, _ := okage.RectFromXYWH(0, 0, float32(w), float32(h))
	s.AddFigure(&Figure{
		Transform: okage.IdentityTransform(), W: float64(w), H: float64(h),
		Paths: []Path{{Path: okage.PathFromRect(box)}},
		Fill:  pt, Line: Line{Paint: Paint{Kind: PaintNone}},
	})
	pix, _ := okage.NewPixmap(uint32(w), uint32(h))
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	return pix
}

// red returns the red of the pixel at x, y.
func red(pix *okage.Pixmap, x, y uint32) int {
	p, _ := pix.Pixel(x, y)
	return int(p.Red())
}

// TestFixedGradient checks that a linear gradient with rotWithShape="0"
// keeps its angle on the page when the shape turns and flips, and lies over
// the box of the turned shape, as PowerPoint draws the slides of
// pptx/testdata/turned-gradients.pptx.
func TestFixedGradient(t *testing.T) {
	stops := []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}
	for _, tt := range []struct {
		name         string
		fixed        bool
		flipH, flipV bool
	}{
		{"turns", false, false, false},
		{"fixed", true, false, false},
		{"fixed and flipped", true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// a box of 100 by 40 points that turns by 90 degrees, 40 by 100
			// points on the page at (30, 0), with a vertical gradient
			// from white at the top to black at the bottom of the box
			g := Gradient{Angle: 90, Stops: stops, Fixed: tt.fixed}
			s := NewScene(ivy.Config{})
			box, _ := okage.RectFromXYWH(0, 0, 100, 40)
			s.AddFigure(&Figure{
				Transform: ShapeTransform(0, 30, 100, 40, 90, tt.flipH, tt.flipV), W: 100, H: 40,
				Paths: []Path{{Path: okage.PathFromRect(box)}},
				Fill:  Paint{Kind: PaintGradient, Gradient: g}, Line: Line{Paint: Paint{Kind: PaintNone}},
			})
			pix, _ := okage.NewPixmap(100, 100)
			pix.Fill(okage.ColorWhite)
			if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
				t.Fatal(err)
			}
			// fixed, the gradient goes down the page: white at the top
			// and black at the bottom, the same color across
			if tt.fixed {
				for _, p := range [][3]uint32{{32, 1, 255}, {68, 1, 255}, {32, 98, 0}, {68, 98, 0}} {
					if r := red(pix, p[0], p[1]); r < int(p[2])-12 || r > int(p[2])+12 {
						t.Errorf("at %d, %d: red %d, expected about %d", p[0], p[1], r, p[2])
					}
				}
				return
			}
			// turned with the shape, the gradient goes from the right of
			// the page to the left
			if r := red(pix, 32, 50); r > 20 {
				t.Errorf("left: red %d, expected black", r)
			}
			if r := red(pix, 68, 50); r < 235 {
				t.Errorf("right: red %d, expected white", r)
			}
		})
	}
}

// TestRectGradient checks that a gradient of the path "rect" from the top
// left corner has the same color along each side of a rectangle, as page 4
// of backgrounds.ppt shows in PowerPoint, and not along an ellipse.
func TestRectGradient(t *testing.T) {
	g := Gradient{Path: "rect", Focus: Insets{R: 1, B: 1}, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
	pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 200, 100)
	// the points at a quarter of the width, and at a quarter of the height,
	// below the diagonal
	for _, p := range [][2]uint32{{50, 10}, {50, 24}, {10, 25}, {30, 25}} {
		if r := red(pix, p[0], p[1]); r < 185 || r > 195 {
			t.Errorf("expected the color of a quarter of the way at %v, got %d", p, r)
		}
	}
	if r := red(pix, 199, 50); r > 4 {
		t.Errorf("expected black at the right edge, got %d", r)
	}
}

// TestRectGradientCrossedFocus checks that a gradient of the path "rect"
// whose focus rectangle has sides that cross is the point at its left and
// top insets, as PowerPoint 2024 draws the focus l 5% t 100% r 120% b 10%:
// the first stop is at the bottom edge, near the left corner.
func TestRectGradientCrossedFocus(t *testing.T) {
	g := Gradient{Path: "rect", Focus: Insets{L: 0.05, T: 1, R: 1.2, B: 0.1}, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
	pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 200, 200)
	if r := red(pix, 12, 199); r < 235 {
		t.Errorf("expected almost white at the bottom edge near the focus, got %d", r)
	}
	if r := red(pix, 0, 100); r > 20 {
		t.Errorf("expected almost black at the left edge, got %d", r)
	}
}

// TestOutlineBoxGradient checks that a figure with OutlineBox stretches a
// linear gradient over the box of its outline, as PowerPoint 2024 draws a
// custom geometry that fills the left half of its box, and that a figure
// without it stretches the gradient over the box of the shape.
func TestOutlineBoxGradient(t *testing.T) {
	g := Gradient{Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}, Scaled: true}
	for _, tt := range []struct {
		outline bool
		red     int
	}{
		{true, 0},
		{false, 128},
	} {
		half, _ := okage.RectFromXYWH(0, 0, 100, 200)
		s := NewScene(ivy.Config{})
		s.AddFigure(&Figure{
			Transform: okage.IdentityTransform(), W: 200, H: 200,
			Paths: []Path{{Path: okage.PathFromRect(half)}},
			Fill:  Paint{Kind: PaintGradient, Gradient: g}, Line: Line{Paint: Paint{Kind: PaintNone}},
			OutlineBox: tt.outline,
		})
		pix, _ := okage.NewPixmap(200, 200)
		pix.Fill(okage.ColorWhite)
		if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
			t.Fatal(err)
		}
		if r := red(pix, 99, 100); r < tt.red-12 || r > tt.red+12 {
			t.Errorf("outline box %t: expected about %d at the right side of the outline, got %d", tt.outline, tt.red, r)
		}
	}
}

// TestCircleGradient checks that a gradient of the path "circle" is a
// circle that reaches the farthest corner, and not an ellipse that
// stretches with the box, as page 3 of themes.pptx shows in PowerPoint.
func TestCircleGradient(t *testing.T) {
	g := Gradient{Path: "circle", Focus: Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
	pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 300, 100)
	// the radius is the distance to a corner, 158 points. The right edge is
	// 150 points from the center, and the bottom edge 50 points.
	if r := red(pix, 299, 50); r < 6 || r > 20 {
		t.Errorf("expected almost black at the right edge, got %d", r)
	}
	if r := red(pix, 150, 99); r < 170 || r > 180 {
		t.Errorf("expected light gray at the bottom edge, got %d", r)
	}
}

// TestCircleGradientFocusArea checks that a gradient of the path "circle"
// whose focus is a rectangle with an area starts at the corner of the focus
// that is farthest from the middle, and ends on the circle through the
// corners of the box, as PowerPoint draws the background of the theme Flow
// of poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx in its images.
func TestCircleGradientFocusArea(t *testing.T) {
	stops := []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}
	g := Gradient{Path: "circle", Focus: Insets{L: 0.65, B: 0.98}, Stops: stops}
	pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 200, 100)
	if r := red(pix, 199, 0); r < 245 {
		t.Errorf("expected white at the top right corner, got %d", r)
	}
	if l, b := red(pix, 0, 0), red(pix, 0, 99); l > 10 || b > 10 {
		t.Errorf("expected black at both left corners, got %d and %d", l, b)
	}
	// halfway along the top edge, the circle of t = 0.5 goes through
	// (100, 0): its center is at (150, 25) and its radius is 55.9 points
	if r := red(pix, 100, 0); r < 120 || r > 136 {
		t.Errorf("expected the color of 0.5 at the middle of the top edge, got %d", r)
	}
}

// TestCircleGradientTile checks that a gradient of the path "circle" ends on
// the circle through the corners of its tile rectangle. PowerPoint writes a
// gradient from the top left corner as a focus there and a tile rectangle
// that is twice as large, centered on the focus.
func TestCircleGradientTile(t *testing.T) {
	stops := []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}
	g := Gradient{Path: "circle", Focus: Insets{R: 1, B: 1}, Tile: Insets{L: -1, T: -1}, Stops: stops}
	pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 200, 100)
	if r := red(pix, 0, 0); r < 245 {
		t.Errorf("expected white at the top left corner, got %d", r)
	}
	// the radius is 223.6 points, and (100, 0) is at 0.45 of it
	if r := red(pix, 100, 0); r < 133 || r > 149 {
		t.Errorf("expected the color of 0.45 at the middle of the top edge, got %d", r)
	}
	if r := red(pix, 199, 99); r > 10 {
		t.Errorf("expected black at the bottom right corner, got %d", r)
	}
}

// TestODFGradients checks the paths of the gradients of OpenDocument, as
// LibreOffice draws them: a radial path is a circle of the diagonal of the
// box, an ellipsoid one stretches with the box, a square one is the square
// of the longer side, and the angle turns a square.
func TestODFGradients(t *testing.T) {
	center := Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}
	for _, tt := range []struct {
		path      string
		angle     float64
		x, y, red int
	}{
		// the radius is half the diagonal, 158 points
		{"radial", 0, 299, 50, 13},
		{"radial", 0, 150, 99, 175},
		// the ellipse goes through the corners: both points are at 0.71
		// of its radii
		{"ellipsoid", 0, 299, 50, 75},
		{"ellipsoid", 0, 150, 99, 75},
		// the square has sides of 300 points
		{"square", 0, 299, 50, 0},
		{"square", 0, 150, 99, 170},
		{"rectangular", 0, 150, 99, 0},
		// turned by 45 degrees, the square holds the box, with sides of
		// 283 points, and the point is at a quarter of the way
		{"square", 45, 150, 99, 191},
	} {
		g := Gradient{Path: tt.path, Angle: tt.angle, Focus: center, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
		pix := renderPaint(t, Paint{Kind: PaintGradient, Gradient: g}, 300, 100)
		if r := red(pix, uint32(tt.x), uint32(tt.y)); r < tt.red-8 || r > tt.red+8 {
			t.Errorf("%s at %g degrees: expected about %d at (%d, %d), got %d", tt.path, tt.angle, tt.red, tt.x, tt.y, r)
		}
	}
}

// TestShapeGradient checks that a gradient of the path "shape" follows the
// outline of the shape, as PowerPoint draws it on the slides of
// pptx/testdata/path-gradients.pptx: the lines of one color are copies of
// the outline, scaled about the focus. A moon, whose box has its center on
// its outline, takes the path "circle" about that center.
func TestShapeGradient(t *testing.T) {
	center := Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}
	g := Gradient{Path: "shape", Focus: center, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
	for _, tt := range []struct {
		prst      string
		x, y, red int
	}{
		// the focus is white, and the point halfway from the focus to the
		// left side of the triangle is gray: the path "rect" gives a
		// quarter of the way
		{"triangle", 100, 100, 255},
		{"triangle", 75, 100, 128},
		{"triangle", 100, 150, 128},
		{"triangle", 50, 150, 128},
		// a pixel next to the inner corner of the star at the top left is
		// almost black, as the tips of the star
		{"star5", 77, 78, 15},
		// the point is 60 points from the center, and the radius of the
		// circle is 141 points
		{"moon", 40, 100, 146},
	} {
		geom, _ := Preset(tt.prst)
		paths, _ := Evaluated(geom, nil, 200, 200, nil)
		s := NewScene(ivy.Config{})
		s.AddFigure(&Figure{
			Transform: okage.IdentityTransform(), W: 200, H: 200, Paths: paths,
			Fill: Paint{Kind: PaintGradient, Gradient: g}, Line: Line{Paint: Paint{Kind: PaintNone}},
		})
		pix, _ := okage.NewPixmap(200, 200)
		pix.Fill(okage.ColorWhite)
		if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
			t.Fatal(err)
		}
		if r := red(pix, uint32(tt.x), uint32(tt.y)); r < tt.red-10 || r > tt.red+10 {
			t.Errorf("%s: expected about %d at (%d, %d), got %d", tt.prst, tt.red, tt.x, tt.y, r)
		}
	}
}

// TestShapeGradientFocusOut checks that a gradient of the path "shape"
// whose focus is out of the shape keeps the focus there, and draws a fan of
// triangles from it through the edges, as PowerPoint draws the star, the
// circle, the triangle and the moon of slide 4 of
// pptx/testdata/path-gradients.pptx.
func TestShapeGradientFocusOut(t *testing.T) {
	g := Gradient{Path: "shape", Focus: Insets{R: 1, B: 1}, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
	for _, tt := range []struct {
		prst      string
		x, y, red int
	}{
		// below the line from the focus at (0, 0) to the corner at (200,
		// 200), the color changes only with y, from the focus to the base
		{"triangle", 100, 150, 64},
		{"triangle", 60, 133, 85},
		{"triangle", 100, 197, 4},
		// above it, the color goes from the focus to the right side
		{"triangle", 100, 100, 128},
		{"triangle", 110, 60, 51},
		// two triangles of the star cover the point, and the later one in
		// the order of the path wins: the earlier one gives 14
		{"star5", 110, 50, 106},
		// the color goes from the focus to the far side of the circle
		{"ellipse", 32, 32, 207},
		{"ellipse", 100, 100, 106},
		// the box of a moon has its center on the outline, so the moon
		// takes the path "circle" from the focus
		{"moon", 40, 100, 149},
	} {
		geom, _ := Preset(tt.prst)
		paths, _ := Evaluated(geom, nil, 200, 200, nil)
		s := NewScene(ivy.Config{})
		s.AddFigure(&Figure{
			Transform: okage.IdentityTransform(), W: 200, H: 200, Paths: paths,
			Fill: Paint{Kind: PaintGradient, Gradient: g}, Line: Line{Paint: Paint{Kind: PaintNone}},
		})
		pix, _ := okage.NewPixmap(200, 200)
		pix.Fill(okage.ColorWhite)
		if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
			t.Fatal(err)
		}
		if r := red(pix, uint32(tt.x), uint32(tt.y)); r < tt.red-12 || r > tt.red+12 {
			t.Errorf("%s: expected about %d at (%d, %d), got %d", tt.prst, tt.red, tt.x, tt.y, r)
		}
	}
}

// TestTwoStops checks that a gradient of DrawingML with two stops at 0 and 1
// mixes in linear light along the curve of sigma, as PowerPoint draws it,
// and that the other gradients keep their stops.
func TestTwoStops(t *testing.T) {
	c := &Colors{Theme: testTheme}
	stop := func(pos, clr string) string {
		return `<a:gs pos="` + pos + `">` + clr + `</a:gs>`
	}
	black, white := `<a:srgbClr val="000000"/>`, `<a:srgbClr val="FFFFFF"/>`
	faint := `<a:srgbClr val="FFFFFF"><a:alpha val="20000"/></a:srgbClr>`
	for _, tc := range []struct {
		stops string
		n     int
	}{
		{stop("0", black) + stop("100000", white), sigmaSteps + 1},
		{stop("20000", black) + stop("100000", white), 2},
		{stop("0", black) + stop("100000", faint), 2},
		{stop("0", black) + stop("50000", `<a:srgbClr val="FF0000"/>`) + stop("100000", white), 3},
	} {
		pt, ok := c.PaintOf(parse(t, `<a:gradFill><a:gsLst>`+tc.stops+`</a:gsLst></a:gradFill>`), nil)
		if !ok || len(pt.Gradient.Stops) != tc.n {
			t.Errorf("%s: expected %d stops, got %d", tc.stops, tc.n, len(pt.Gradient.Stops))
		}
	}
	// a quarter of the way, sigma mixes 14 percent of white in linear
	// light, as the samples of PowerPoint show
	stops := ShadeStops([]Stop{{Pos: 0, Color: Black}, {Pos: 1, Color: White}}, true, true)
	q := stops[sigmaSteps/4]
	if lin := math.Pow(q.Color.R, 2.2); q.Pos != 0.25 || lin < 0.13 || lin > 0.15 {
		t.Errorf("expected 14 percent of white at 0.25, got %g at %g", lin, q.Pos)
	}
}

// TestTightBullets checks that the text of a paragraph of PowerPoint
// without a hanging indent starts right after its bullet ("•Latency" on page
// 27 of poi/ppt/bug61881.ppt), and that other bodies keep a space.
func TestTightBullets(t *testing.T) {
	run := RunStyle{}
	run.Size.Set(18)
	p := Paragraph{Runs: []Run{{Text: "Latency", Style: run}}}
	p.Style.Bullet.Set(Bullet{Kind: BulletChar, Char: "•"})
	for _, tc := range []struct {
		tight bool
		want  string
	}{
		{true, ">•</span>"},
		{false, ">• </span>"},
	} {
		var sb strings.Builder
		writeBullet(&sb, &p, &run, nil, 1, tc.tight, nil)
		if !strings.Contains(sb.String(), tc.want) {
			t.Errorf("tight %v: expected %q, got %s", tc.tight, tc.want, sb.String())
		}
	}
}

// TestSymbolBulletAdvance checks that a bullet of a symbol font that draws
// with the font of the text keeps the advance of the symbol font: the "u"
// of Wingdings of poi/ppt/54332a.ppt is 0.9863 em wide, and the text
// starts after it.
func TestSymbolBulletAdvance(t *testing.T) {
	run := RunStyle{}
	run.Size.Set(20)
	for _, tc := range []struct {
		bullet Bullet
		font   string
		want   string
	}{
		{Bullet{Kind: BulletChar, Char: ""}, "Wingdings", "min-width:19.726pt\">◆</span>"},
		{Bullet{Kind: BulletChar, Char: "·"}, "Symbol", "min-width:9.2pt\">•</span>"},
		{Bullet{Kind: BulletChar, Char: "◆", Advance: 0.5}, "", "min-width:10pt\">◆</span>"},
		// the disc of Wingdings draws larger than ● of Arial, out of the
		// line
		{Bullet{Kind: BulletChar, Char: "l"}, "Wingdings", "min-width:14.932pt;font-family:Arial;font-size:26.97"},
	} {
		p := Paragraph{Runs: []Run{{Text: "Network", Style: run}}}
		p.Style.Bullet.Set(tc.bullet)
		if tc.font != "" {
			p.Style.BulletFont.Set(tc.font)
		}
		var sb strings.Builder
		writeBullet(&sb, &p, &run, nil, 1, true, nil)
		if !strings.Contains(sb.String(), tc.want) {
			t.Errorf("%q of %q: expected %s, got %s", tc.bullet.Char, tc.font, tc.want, sb.String())
		}
	}
	var sb strings.Builder
	p := Paragraph{Runs: []Run{{Text: "Network", Style: run}}}
	p.Style.Bullet.Set(Bullet{Kind: BulletChar, Char: "•"})
	writeBullet(&sb, &p, &run, nil, 1, true, nil)
	if strings.Contains(sb.String(), "inline-block") {
		t.Errorf("expected a bullet of a font of text without an advance, got %s", sb.String())
	}
}

// TestLineSizes checks that the element p of a paragraph takes the
// smallest size of its runs, so that a line of 24 points after a run of 44
// points is not 44 points high, and that a break makes an empty line as
// high as its size, as on page 1 of poi/ppt/bug61881.ppt. A break that
// ends a line with text does not make the line higher
// (libreoffice/ppt/tdf169705.ppt).
func TestLineSizes(t *testing.T) {
	size := func(v float64) RunStyle {
		var s RunStyle
		s.Size.Set(v)
		return s
	}
	p := Paragraph{Runs: []Run{
		{Text: "Causality", Style: size(44)},
		{Break: true, Style: size(40)},
		{Break: true, Style: size(40)},
		{Text: "FDA", Style: size(24)},
	}}
	var sb strings.Builder
	writeParagraph(&sb, &p, nil, 1, 0, true, true, &TextBody{})
	s := sb.String()
	if !strings.HasPrefix(s, `<p style="font-size:24pt;`) {
		t.Errorf("expected the element p of 24 points, got %s", s)
	}
	if !strings.Contains(s, `Causality</span><br><span style="font-size:40pt;`) {
		t.Errorf("expected a plain break after the text, then a break of 40 points, got %s", s)
	}
}

// TestTabStops checks that the tabs of a paragraph go to the default stops
// of PowerPoint, every inch, each in a box of its own, so that a tab at the
// end of a line does not take the word before it to the next line (page 28
// of poi/ppt/bug61881.ppt).
func TestTabStops(t *testing.T) {
	var sb strings.Builder
	writeParagraph(&sb, &Paragraph{Runs: []Run{{Text: "7% valproate \t\t"}}}, nil, 1, 0, true, true, &TextBody{})
	if s := sb.String(); !strings.Contains(s, "tab-size:72pt;-ivy-tab-stops:auto;") {
		t.Errorf("expected tab stops of 72 points, got %s", s)
	}
}

// TestCustomTabStops checks that a:tabLst and defTabSz of a:pPr give the
// tab stops of a paragraph, and that a negative stop is left out.
func TestCustomTabStops(t *testing.T) {
	var c Colors
	s := c.ParseParaStyle(parse(t, `<a:pPr xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" defTabSz="457200">`+
		`<a:tabLst><a:tab pos="914400" algn="r"/><a:tab pos="-12700"/><a:tab pos="304800" algn="dec"/><a:tab pos="1828800" algn="bad"/></a:tabLst></a:pPr>`))
	if s.DefTab.V != 36 || len(s.Tabs.V) != 4 || s.Tabs.V[0] != (TabStop{72, "r"}) || s.Tabs.V[3].Align != "l" {
		t.Fatalf("expected the default stops of 36 points and four stops, got %v %+v", s.DefTab, s.Tabs)
	}
	var sb strings.Builder
	writeParagraph(&sb, &Paragraph{Style: s, Runs: []Run{{Text: "a\tb"}}}, nil, 1, 0, true, true, &TextBody{})
	if got := sb.String(); !strings.Contains(got, "tab-size:36pt;-ivy-tab-stops:72pt right,24pt decimal,144pt left;") {
		t.Errorf("expected the custom tab stops, got %s", got)
	}
	// the left margin of a hanging indent is a stop, once
	var h ParaStyle
	h.MarL.Set(22.5)
	h.Indent.Set(-22.5)
	sb.Reset()
	writeTabs(&sb, &h)
	if got := sb.String(); got != "tab-size:72pt;-ivy-tab-stops:22.5pt left;" {
		t.Errorf("expected a stop at the left margin, got %s", got)
	}
	h.Tabs.Set([]TabStop{{Pos: 22.5, Align: "r"}})
	sb.Reset()
	writeTabs(&sb, &h)
	if got := sb.String(); got != "tab-size:72pt;-ivy-tab-stops:22.5pt right;" {
		t.Errorf("expected the custom stop at the left margin, got %s", got)
	}
}

// TestAutofitPointSpacing checks that the font scale of an autofit leaves
// a line spacing in points as it is, as PowerPoint draws
// poi/pptx/pptx2svg.pptx.
func TestAutofitPointSpacing(t *testing.T) {
	var p Paragraph
	p.Style.LineSpacing.Set(Spacing{Points: true, Pt: 30})
	p.Runs = []Run{{Text: "text"}}
	var sb strings.Builder
	writeParagraph(&sb, &p, nil, 0.85, 0.1, true, true, &TextBody{})
	if s := sb.String(); !strings.Contains(s, "line-height:30pt;") {
		t.Errorf("expected a line of 30 points, got %s", s)
	}
}

// TestDingbats checks the bullets of Monotype Sorts, which have the codes
// of ZapfDingbats (page 3 of
// poi/ppt/6afff8111a22b118d1ed4eba5007c153de0b0ad7.ppt).
func TestDingbats(t *testing.T) {
	for _, tc := range []struct{ char, want string }{
		{"ä", "➤"}, {"l", "●"}, {"n", "■"}, {"u", "◆"}, {"H", "★"}, {"3", "✓"}, {"¨", "♣"}, {"¬", "①"},
	} {
		if got, _ := bulletChar(tc.char, "Monotype Sorts"); got != tc.want {
			t.Errorf("%q: expected %q, got %q", tc.char, tc.want, got)
		}
	}
}

// TestDiagramBackground checks that dgm:bg of the data model of a diagram
// fills the box of its frame, under the shapes of its drawing, and that
// dgm:whole outlines it (libreoffice/pptx/bar-list.pptx).
func TestDiagramBackground(t *testing.T) {
	for _, tc := range []struct {
		data string
		n    int
	}{
		{`<dgm:bg><a:solidFill><a:srgbClr val="D0D0D0"/></a:solidFill></dgm:bg><dgm:whole/>`, 1},
		{`<dgm:bg/><dgm:whole><a:ln><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln></dgm:whole>`, 1},
		{`<dgm:bg/><dgm:whole/>`, 0},
	} {
		data := parse(t, `<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram">`+tc.data+`</dgm:dataModel>`)
		s := NewScene(ivy.Config{})
		tr := &Tree{Ctx: t.Context(), Scene: s, Colors: &Colors{Theme: testTheme}}
		tr.diagramBackground(data, okage.IdentityTransform(), 100, 50)
		if s.Len() != tc.n {
			t.Errorf("%s: expected %d figures, got %d", tc.data, tc.n, s.Len())
		}
	}
}

// TestTableRTL checks that a table of a:tblPr rtl puts its first column on
// the right, and that its cells keep the direction of their paragraphs
// (page 41 of poi/pptx/stress021.pptx).
func TestTableRTL(t *testing.T) {
	tab := &Table{Cols: []float64{50, 50}, RTL: true, Rows: []TableRow{{Height: 20, Cells: []TableCell{{}, {}}}}}
	doc, _, _ := tab.html(100, 20, nil)
	if !strings.Contains(doc, ";direction:rtl") || !strings.Contains(doc, "direction: ltr") {
		t.Errorf("expected a table from right to left with cells from left to right, got %s", doc)
	}
	tab.RTL = false
	if doc, _, _ := tab.html(100, 20, nil); strings.Contains(doc, "direction:rtl") {
		t.Errorf("expected a table from left to right, got %s", doc)
	}
}

// TestFillColumns checks that the columns of a text body with FillColumns
// fill in order to the height of the text, as LibreOffice fills the
// columns of a text box, and that the other columns keep the same height
// (libreoffice/odg/two-columns.odg).
func TestFillColumns(t *testing.T) {
	tb := &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "Text"}}}}}
	tb.Body.Columns.Set(2)
	tb.Body.ColumnGap.Set(10)
	if doc := tb.html(nil, 200, 80, 100); !strings.Contains(doc, `<div style="column-count:2;column-gap:10pt">`) {
		t.Errorf("expected balanced columns, got %s", doc)
	}
	tb.Body.FillColumns.Set(true)
	if doc := tb.html(nil, 200, 80, 100); !strings.Contains(doc, `<div style="column-count:2;column-gap:10pt;column-fill:auto;height:80pt">`) {
		t.Errorf("expected columns that fill in order, got %s", doc)
	}
}

// TestFontLines checks that a line of single spacing of a body with
// FontLines takes the height of its fonts, as LibreOffice draws the text
// of a shape (libreoffice/odg/two-columns.odg), and that a spacing of 150
// percent takes 1.17 times the size for a line.
func TestFontLines(t *testing.T) {
	tb := &TextBody{FontLines: true}
	var sb strings.Builder
	writeParagraph(&sb, &Paragraph{Runs: []Run{{Text: "a"}}}, nil, 1, 0, true, true, tb)
	if s := sb.String(); !strings.Contains(s, "line-height:normal;") {
		t.Errorf("expected the line height of the font, got %s", s)
	}
	sb.Reset()
	p := Paragraph{Runs: []Run{{Text: "a"}}}
	p.Style.LineSpacing.Set(Spacing{Pct: 1.5})
	writeParagraph(&sb, &p, nil, 1, 0, true, true, tb)
	if s := sb.String(); !strings.Contains(s, "line-height:1.755;") {
		t.Errorf("expected 1.5 times 1.17, got %s", s)
	}
	sb.Reset()
	writeParagraph(&sb, &Paragraph{Runs: []Run{{Text: "a"}}}, nil, 1, 0, true, true, &TextBody{})
	if s := sb.String(); !strings.Contains(s, "line-height:1.2;") {
		t.Errorf("expected 1.2 times the size without FontLines, got %s", s)
	}
}

// TestLineFactor checks that the line factor of a paragraph, which
// Publisher takes from the font, replaces the line of the body and the
// line of FontLines.
func TestLineFactor(t *testing.T) {
	p := Paragraph{Runs: []Run{{Text: "a"}}}
	p.Style.LineFactor.Set(1.15)
	for _, tb := range []*TextBody{{}, {FontLines: true}} {
		var sb strings.Builder
		writeParagraph(&sb, &p, nil, 1, 0, true, true, tb)
		if s := sb.String(); !strings.Contains(s, "line-height:1.15;") {
			t.Errorf("expected the line factor of the paragraph, got %s", s)
		}
	}
	p.Style.LineSpacing.Set(Spacing{Pct: 2})
	var sb strings.Builder
	writeParagraph(&sb, &p, nil, 1, 0, true, true, &TextBody{})
	if s := sb.String(); !strings.Contains(s, "line-height:2.3;") {
		t.Errorf("expected 2 times the line factor, got %s", s)
	}
}

// TestFlowHTML checks the document of a text that flows through boxes,
// such as the linked text frames of Publisher: a page for each box, with
// its size, its insets and the vertical alignment of its text.
func TestFlowHTML(t *testing.T) {
	tb := &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "text"}}}}}
	doc, ok := tb.FlowHTML(nil, []FlowBox{{W: 100, H: 50, Insets: [4]float64{1, 2, 3, 4}}, {W: 80, H: 40, Anchor: "b"}})
	if !ok {
		t.Fatal("expected a document")
	}
	for _, want := range []string{
		"@page { size: 100pt 50pt; margin: 2pt 3pt 4pt 1pt }",
		"@page :nth(2) { size: 80pt 40pt; margin: 0pt 0pt 0pt 0pt; -ivy-page-align: bottom }",
		">text<",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("expected %q in:\n%s", want, doc)
		}
	}
	if _, ok := tb.FlowHTML(nil, nil); ok {
		t.Error("expected no document without a box")
	}
	if _, ok := (&TextBody{}).FlowHTML(nil, []FlowBox{{W: 1, H: 1}}); ok {
		t.Error("expected no document without text")
	}
}

// TestRTLLatinRuns checks that the runs without a letter of a script from
// right to left of a paragraph from right to left go in one span from left
// to right, so that "state." keeps its period at the right, as PowerPoint
// draws page 11 of poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx.
// A run of Arabic stays out of the span.
func TestRTLLatinRuns(t *testing.T) {
	run := RunStyle{}
	run.Size.Set(18)
	p := Paragraph{Runs: []Run{
		{Text: "مرحبا ", Style: run},
		{Text: "Thankfully, the 5", Style: run},
		{Text: "th", Style: run},
		{Text: " postulate.", Style: run},
	}}
	p.Style.RTL.Set(true)
	var sb strings.Builder
	writeParagraph(&sb, &p, nil, 1, 0, true, true, &TextBody{})
	got := sb.String()
	if n := strings.Count(got, `<span style="direction:ltr">`); n != 1 {
		t.Fatalf("expected one span from left to right, got %d: %s", n, got)
	}
	arabic := strings.Index(got, "مرحبا")
	ltr := strings.Index(got, `<span style="direction:ltr">`)
	end := strings.LastIndex(got, "</span></span></p>")
	if arabic < 0 || ltr < arabic || end < strings.Index(got, " postulate.") {
		t.Errorf("expected the Arabic run before the span, and the Latin runs in it: %s", got)
	}
}

// TestSpanWithoutMerges checks that a cell spans only the columns of the
// cells with hMerge after it, as PowerPoint draws "Vermelho" of
// gridSpan="3" in one column on page 8 of poi/pptx/libre-office-100610-0.pptx.
func TestSpanWithoutMerges(t *testing.T) {
	row := parse(t, `<a:tr><a:tc gridSpan="3"><a:txBody><a:bodyPr/><a:p/></a:txBody></a:tc>`+
		`<a:tc gridSpan="3"><a:txBody><a:bodyPr/><a:p/></a:txBody></a:tc><a:tc hMerge="1"/><a:tc hMerge="1"/>`+
		`<a:tc gridSpan="2"><a:txBody><a:bodyPr/><a:p/></a:txBody></a:tc><a:tc hMerge="1"/><a:tc hMerge="1"/></a:tr>`)
	var tcs []roxmltree.Node
	for c := range row.Children() {
		if c.IsElement() {
			tcs = append(tcs, c)
		}
	}
	for i, want := range map[int]int{0: 0, 1: 2, 4: 2} {
		if got := mergedAfter(tcs[i+1:]); got != want {
			t.Errorf("cell %d: expected %d merged cells after it, got %d", i, want, got)
		}
	}
}

// TestLineBaselines checks that a body with WinBaseline and LineBaselines
// puts the baseline of a line of a spacing in percent where PowerPoint
// puts it, and that the text of the anchors b and ctr ends at the
// baseline of its last line plus usWinDescent (ls.pptx and ls.ppt of round
// 21 of the review).
func TestLineBaselines(t *testing.T) {
	p := Paragraph{Runs: []Run{{Text: "a"}}}
	p.Runs[0].Style.Size.Set(20)
	p.Style.LineSpacing.Set(Spacing{Pct: 2})
	tb := &TextBody{WinBaseline: true, LineBaselines: true, Paragraphs: []Paragraph{p}}
	var sb strings.Builder
	writeParagraph(&sb, &p, nil, 1, 0, true, true, tb)
	if s := sb.String(); !strings.Contains(s, "-ivy-line-baseline:win 2;") {
		t.Errorf("expected the baseline of a double line, got %s", s)
	}
	// a line of 2 times 1.2 times 20 points has its baseline 36 points
	// below its top, and the descent of the font is 4.3 points
	if got, want := tb.lastDescent(1, 0), 0.25*2*tb.lineFactor()*20-winDescent*20; math.Abs(got-want) > 1e-9 {
		t.Errorf("lastDescent = %v, want %v", got, want)
	}
	tb.LineBaselines = false
	sb.Reset()
	writeParagraph(&sb, &p, nil, 1, 0, true, true, tb)
	if s := sb.String(); strings.Contains(s, "-ivy-line-baseline:win 2") {
		t.Errorf("expected no baseline of the multiple without LineBaselines, got %s", s)
	}
	if got := tb.lastDescent(1, 0); got != 0 {
		t.Errorf("lastDescent without LineBaselines = %v, want 0", got)
	}
	tb.LineBaselines = true
	tb.Paragraphs[0].Style.LineSpacing.Set(Spacing{Pct: 1})
	if got := tb.lastDescent(1, 0); got != 0 {
		t.Errorf("lastDescent of single lines = %v, want 0", got)
	}
}

// TestShapeGradientFocusRect checks that a gradient of the path "shape"
// with a focus rectangle fills the outline shrunk into the rectangle with
// the first stop, as PowerPoint draws it, and that the outline of a blockArc
// gives the box of the focus. A focus of the path "circle" out of its circle
// gives each point its place from the focus to the far side of the circle.
func TestShapeGradientFocusRect(t *testing.T) {
	for _, tt := range []struct {
		path, prst string
		focus      Insets
		x, y, red  int
	}{
		// the focus rectangle of the square goes from 40 to 100
		{"shape", "rect", Insets{L: 0.2, T: 0.2, R: 0.5, B: 0.5}, 50, 50, 255},
		{"shape", "rect", Insets{L: 0.2, T: 0.2, R: 0.5, B: 0.5}, 95, 95, 255},
		// halfway from the shrunk outline at 100 to the edge at 200
		{"shape", "rect", Insets{L: 0.2, T: 0.2, R: 0.5, B: 0.5}, 70, 150, 128},
		// the outline of the blockArc fills the top half of the box, so
		// its center is on the inner arc, and the blockArc takes the path
		// "circle" from there
		{"shape", "blockArc", Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}, 100, 48, 250},
		// the focus is at (-40, -40), 198 from the center of the circle
		// of the radius 141, so (2, 2) is 59 from the focus, on the way
		// of 339 to the far side
		{"circle", "rect", Insets{L: -0.2, T: -0.2, R: 1.2, B: 1.2}, 2, 2, 210},
		{"circle", "rect", Insets{L: -0.2, T: -0.2, R: 1.2, B: 1.2}, 100, 100, 106},
	} {
		g := Gradient{Path: tt.path, Focus: tt.focus, Stops: []Stop{{Pos: 0, Color: White}, {Pos: 1, Color: Black}}}
		geom, _ := Preset(tt.prst)
		paths, _ := Evaluated(geom, nil, 200, 200, nil)
		s := NewScene(ivy.Config{})
		s.AddFigure(&Figure{
			Transform: okage.IdentityTransform(), W: 200, H: 200, Paths: paths,
			Fill: Paint{Kind: PaintGradient, Gradient: g}, Line: Line{Paint: Paint{Kind: PaintNone}},
		})
		pix, _ := okage.NewPixmap(200, 200)
		pix.Fill(okage.ColorWhite)
		if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
			t.Fatal(err)
		}
		if r := red(pix, uint32(tt.x), uint32(tt.y)); r < tt.red-12 || r > tt.red+12 {
			t.Errorf("%s: expected about %d at (%d, %d), got %d", tt.prst, tt.red, tt.x, tt.y, r)
		}
	}
}

// TestFocusPoint checks the focus of the path "circle" for a focus
// rectangle: the point that the box and the rectangle share when the box
// shrinks to the rectangle.
func TestFocusPoint(t *testing.T) {
	for _, tt := range []struct {
		lo, hi, exp float64
	}{
		{0.5, 0.5, 0.5},
		{0.2, 0.5, 0.2 / 0.7},
		{0.65, 0, 1},
		{0, 0.98, 0},
		{0, 0, 0.5},
		// the sides cross: the point at the inset
		{0.05, 1.2, 0.05},
		{1, 0.1, 1},
	} {
		if v := focusPoint(tt.lo, tt.hi); math.Abs(v-tt.exp) > 1e-9 {
			t.Errorf("focusPoint(%v, %v): expected %v, got %v", tt.lo, tt.hi, tt.exp, v)
		}
	}
}
