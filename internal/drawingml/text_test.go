package drawingml

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
)

// parse parses the XML s, in the namespaces of DrawingML.
func parse(t *testing.T, s string) roxmltree.Node {
	t.Helper()
	doc, err := roxmltree.Parse(`<root xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` + s + `</root>`)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := doc.RootElement().FirstElementChild()
	if !ok {
		t.Fatal("no element")
	}
	return e
}

// testTheme is a theme with the colors and the fonts of Office.
var testTheme = &Theme{
	Colors: map[string]color.NRGBA{
		"dk1": {0, 0, 0, 255}, "lt1": {255, 255, 255, 255},
		"dk2": {0x44, 0x54, 0x6a, 255}, "lt2": {0xe7, 0xe6, 0xe6, 255},
		"accent1": {0x44, 0x72, 0xc4, 255}, "accent2": {0xed, 0x7d, 0x31, 255},
	},
	Major: Fonts{Latin: "Calibri Light"},
	Minor: Fonts{Latin: "Calibri"},
}

func TestColors(t *testing.T) {
	c := &Colors{Theme: testTheme}
	for _, tc := range []struct {
		xml  string
		want color.NRGBA
	}{
		{`<a:srgbClr val="FF0000"/>`, color.NRGBA{255, 0, 0, 255}},
		{`<a:schemeClr val="tx1"/>`, color.NRGBA{0, 0, 0, 255}},
		{`<a:schemeClr val="bg1"/>`, color.NRGBA{255, 255, 255, 255}},
		// the values that PowerPoint shows for accent1 darker 50 percent and
		// lighter 40 percent
		{`<a:schemeClr val="accent1"><a:lumMod val="50000"/></a:schemeClr>`, color.NRGBA{0x20, 0x38, 0x64, 255}},
		{`<a:schemeClr val="accent1"><a:lumMod val="60000"/><a:lumOff val="40000"/></a:schemeClr>`, color.NRGBA{0x8f, 0xaa, 0xdc, 255}},
		{`<a:srgbClr val="0000FF"><a:alpha val="50000"/></a:srgbClr>`, color.NRGBA{0, 0, 255, 128}},
		{`<a:prstClr val="dkBlue"/>`, color.NRGBA{0, 0, 139, 255}},
		{`<a:sysClr val="windowText" lastClr="111111"/>`, color.NRGBA{0x11, 0x11, 0x11, 255}},
		{`<a:hslClr hue="0" sat="100000" lum="50000"/>`, color.NRGBA{255, 0, 0, 255}},
		{`<a:scrgbClr r="100000" g="0" b="0"/>`, color.NRGBA{255, 0, 0, 255}},
		{`<a:srgbClr val="808080"><a:shade val="50000"/></a:srgbClr>`, color.NRGBA{0x5d, 0x5d, 0x5d, 255}},
		{`<a:srgbClr val="FF0000"><a:inv/></a:srgbClr>`, color.NRGBA{0, 255, 255, 255}},
		// the stops of a gradient of SmartArt in the PDF of PowerPoint: the
		// saturation goes past 1 before the channels are limited
		{`<a:srgbClr val="F79646"><a:tint val="50000"/><a:satMod val="300000"/></a:srgbClr>`, color.NRGBA{0xff, 0xbe, 0x86, 255}},
		{`<a:srgbClr val="F79646"><a:tint val="37000"/><a:satMod val="300000"/></a:srgbClr>`, color.NRGBA{0xff, 0xd0, 0xaa, 255}},
		{`<a:srgbClr val="F79646"><a:tint val="15000"/><a:satMod val="350000"/></a:srgbClr>`, color.NRGBA{0xff, 0xeb, 0xdb, 255}},
	} {
		got, ok := c.Of(parse(t, tc.xml))
		if !ok {
			t.Errorf("%s: no color", tc.xml)
			continue
		}
		n := got.NRGBA()
		d := func(a, b uint8) bool { return int(a) > int(b)+2 || int(b) > int(a)+2 }
		if d(n.R, tc.want.R) || d(n.G, tc.want.G) || d(n.B, tc.want.B) || d(n.A, tc.want.A) {
			t.Errorf("%s: expected %v, got %v", tc.xml, tc.want, n)
		}
	}
	// a color map swaps the dark and the light colors
	c = &Colors{Theme: testTheme, Map: map[string]string{"bg1": "dk1", "tx1": "lt1"}}
	if got, _ := c.Of(parse(t, `<a:schemeClr val="tx1"/>`)); got.NRGBA() != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("expected tx1 white with the map, got %v", got.NRGBA())
	}
	// phClr is the color of a style reference
	c = c.WithPlaceholder(RGBA{0, 1, 0, 1})
	if got, _ := c.Of(parse(t, `<a:schemeClr val="phClr"/>`)); got.NRGBA() != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("expected phClr green, got %v", got.NRGBA())
	}
}

func TestNumberText(t *testing.T) {
	for _, tc := range []struct {
		scheme string
		n      int
		want   string
	}{
		{"arabicPeriod", 3, "3."},
		{"arabicParenR", 2, "2)"},
		{"alphaLcParenBoth", 3, "(c)"},
		{"alphaUcPeriod", 28, "BB."},
		{"romanUcPeriod", 14, "XIV."},
		{"romanLcParenR", 4, "iv)"},
		{"arabicPlain", 7, "7"},
		{"circleNumDbPlain", 1, "1."},
	} {
		if got := numberText(tc.scheme, tc.n); got != tc.want {
			t.Errorf("%s %d: expected %q, got %q", tc.scheme, tc.n, tc.want, got)
		}
	}
}

func TestBulletChar(t *testing.T) {
	for _, tc := range []struct {
		char, font, want string
		mapped           bool
	}{
		{"•", "Arial", "•", false},
		{"\uf0a7", "Wingdings", "▪", true},
		{"l", "Wingdings", "●", true},
		{"Ø", "Wingdings", "➢", true},
		{"\uf0b7", "Symbol", "•", true},
		{"\uf0ff", "", "•", true},
		{"\uf07d", "Wingdings 3", "►", true},
		{"✭", "Wingdings", "•", true},
		{"\u2722", "Wingdings", "✂", true},
		{"\u2022", "Symbol", "•", true},
		{"Š", "Wingdings", "⑩", true},
	} {
		got, mapped := bulletChar(tc.char, tc.font)
		if got != tc.want || mapped != tc.mapped {
			t.Errorf("%q in %s: expected %q %v, got %q %v", tc.char, tc.font, tc.want, tc.mapped, got, mapped)
		}
	}
}

// TestPictureBullet checks the bullet of a picture: an image of the layout,
// two thirds as high as the text, and a round bullet without a picture.
func TestPictureBullet(t *testing.T) {
	run := RunStyle{}
	run.Size.Set(24)
	p := Paragraph{Runs: []Run{{Text: "a", Style: run}}}
	p.Style.Indent.Set(-18)
	p.Style.Bullet.Set(Bullet{Kind: BulletPicture, Picture: []byte("pic")})
	var sb strings.Builder
	writeBullet(&sb, &p, &run, nil, 1, false, nil)
	if got := sb.String(); !strings.Contains(got, `<img src="data:application/octet-stream;base64,cGlj" style="height:16pt">`) {
		t.Errorf("expected an image of 16 points, got %s", got)
	}
	p.Style.Bullet.Set(Bullet{Kind: BulletPicture})
	sb.Reset()
	writeBullet(&sb, &p, &run, nil, 1, false, nil)
	if got := sb.String(); !strings.Contains(got, "•</span>") {
		t.Errorf("expected a round bullet, got %s", got)
	}
}

// testPictures is the pictures of a part, by relationship.
type testPictures map[string][]byte

// Picture satisfies Pictures.
func (p testPictures) Picture(id string) *Picture {
	if b, ok := p[id]; ok {
		return NewPicture(b, ivy.Config{})
	}
	return nil
}

// TestBulletPictureRel checks that the picture of a:buBlip comes from the
// pictures of the part of the paragraph or of the list style, and that a
// bullet of another part keeps its picture, as slide 42 of
// custom-geometry.pptx and the master of key02.pptx draw them.
func TestBulletPictureRel(t *testing.T) {
	c := &Colors{}
	list := c.ParseListStyle(parse(t, `<a:lstStyle><a:lvl1pPr><a:buBlip><a:blip r:embed="rId1"/></a:buBlip></a:lvl1pPr></a:lstStyle>`))
	list.ResolvePictures(testPictures{"rId1": []byte("master")})
	if b := list[1].Bullet.V; b.Kind != BulletPicture || string(b.Picture) != "master" || b.Rel != "" {
		t.Errorf("expected the picture of the master, got %+v", b)
	}
	body := parse(t, `<a:txBody><a:bodyPr/><a:p><a:r><a:t>a</a:t></a:r></a:p>`+
		`<a:p><a:pPr><a:buBlip><a:blip r:embed="rId1"/></a:buBlip></a:pPr><a:r><a:t>b</a:t></a:r></a:p></a:txBody>`)
	tb := c.ParseTextBody(body, list, &RunStyle{}, BodyStyle{}, Fields{})
	tb.ResolvePictures(testPictures{"rId1": []byte("slide")})
	for i, want := range []string{"master", "slide"} {
		if got := string(tb.Paragraphs[i].Style.Bullet.V.Picture); got != want {
			t.Errorf("paragraph %d: expected the picture %q, got %q", i, want, got)
		}
	}
	list = c.ParseListStyle(parse(t, `<a:lstStyle><a:lvl1pPr><a:buBlip><a:blip r:embed="rId9"/></a:buBlip></a:lvl1pPr></a:lstStyle>`))
	list.ResolvePictures(testPictures{})
	if b := list[1].Bullet.V; b.Picture != nil || b.Rel != "" {
		t.Errorf("expected a round bullet without a picture, got %+v", b)
	}
}

func TestTextBody(t *testing.T) {
	c := &Colors{Theme: testTheme}
	var list ListStyle
	list.Over(c.ParseListStyle(parse(t, `<a:lstStyle><a:lvl1pPr marL="342900" indent="-342900"><a:buChar char="•"/>`+
		`<a:defRPr sz="2400"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl1pPr></a:lstStyle>`)))
	body := parse(t, `<a:txBody><a:bodyPr anchor="ctr" lIns="0"><a:normAutofit fontScale="50000" lnSpcReduction="10000"/></a:bodyPr>`+
		`<a:lstStyle><a:lvl2pPr><a:buAutoNum type="arabicParenR"/></a:lvl2pPr></a:lstStyle>`+
		`<a:p><a:r><a:rPr b="1"/><a:t>Bold &amp; &lt;tag&gt;</a:t></a:r><a:br/><a:fld type="slidenum"><a:t>#</a:t></a:fld></a:p>`+
		`<a:p><a:pPr lvl="1"/><a:r><a:t>one</a:t></a:r></a:p><a:p><a:pPr lvl="1"/><a:r><a:t>two</a:t></a:r></a:p>`+
		`<a:p><a:r><a:rPr><a:latin typeface="+mj-lt"/></a:rPr><a:t>major</a:t></a:r></a:p></a:txBody>`)
	tb := c.ParseTextBody(body, &list, nil, ParseBodyStyle(parse(t, `<a:bodyPr anchor="ctr" lIns="0"><a:normAutofit fontScale="50000" lnSpcReduction="10000"/></a:bodyPr>`)), Fields{SlideNumber: 7})
	if len(tb.Paragraphs) != 4 {
		t.Fatalf("expected 4 paragraphs, got %d", len(tb.Paragraphs))
	}
	if n := tb.Paragraphs[2].Number; n != 2 {
		t.Errorf("expected the number 2, got %d", n)
	}
	box, ok := tb.Box(testTheme, 300, 200)
	if !ok {
		t.Fatal("expected a box")
	}
	for _, want := range []string{
		`vertical-align:middle`,
		`Bold &amp; &lt;tag&gt;`,
		`>7</span>`,
		// PowerPoint puts the text right after a number without a hanging
		// indent
		`>2)</span>`,
		`font-weight:bold`,
		// the size of 24 points, at the scale of the autofit
		`font-size:12pt`,
		`&#34;Calibri&#34;, sans-serif`,
		`&#34;Calibri Light&#34;, sans-serif`,
		`min-width:27pt`,
		`line-height:1.08`,
		// a body of DrawingML puts its baselines where PowerPoint does
		`-ivy-line-baseline: win`,
	} {
		if !strings.Contains(box.HTML, want) {
			t.Errorf("expected the document to hold %q:\n%s", want, box.HTML)
		}
	}
	// a body of another format keeps the baselines of CSS
	tb.WinBaseline = false
	if box, _ := tb.Box(testTheme, 300, 200); strings.Contains(box.HTML, "-ivy-line-baseline") {
		t.Errorf("expected no -ivy-line-baseline:\n%s", box.HTML)
	}
	if box.Width != 300-defaultInsetX {
		t.Errorf("expected a page of %g points across, got %g", 300-defaultInsetX, box.Width)
	}
}

func TestSceneText(t *testing.T) {
	c := &Colors{Theme: testTheme}
	body := parse(t, `<a:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="4000"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:rPr><a:t>MMMM</a:t></a:r></a:p></a:txBody>`)
	var list ListStyle
	tb := c.ParseTextBody(body, &list, nil, BodyStyle{}, Fields{})
	s := NewScene(ivy.Config{})
	box, _ := okage.RectFromXYWH(0, 0, 200, 100)
	s.AddFigure(&Figure{
		Transform:     okage.TransformFromTranslate(10, 10),
		TextTransform: okage.TransformFromTranslate(10, 10),
		W:             200,
		H:             100,
		Paths:         []Path{{Path: okage.PathFromRect(box), Stroke: true}},
		Fill:          Solid(RGBA{0, 0, 1, 0.2}),
		Line:          DefaultLine(),
		Text:          tb,
	})
	pix, _ := okage.NewPixmap(220, 120)
	pix.Fill(okage.ColorWhite)
	if err := s.Render(t.Context(), pix, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	red := 0
	for y := range 120 {
		for x := range 220 {
			p, _ := pix.Pixel(uint32(x), uint32(y))
			if p.Red() > 180 && p.Green() < 80 && p.Blue() < 120 {
				red++
			}
		}
	}
	if red < 50 {
		t.Errorf("expected red text, got %d red pixels", red)
	}
	// a device that records the commands holds the box and the glyphs of
	// the text
	var l display.List
	if err := s.Draw(t.Context(), &l, okage.IdentityTransform()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.String(), "fill [0 0 200 100]") {
		t.Errorf("expected the fill of the box, got:\n%s", l.String())
	}
	if !strings.Contains(l.String(), "glyphs 4 ") {
		t.Errorf("expected the glyphs of the text, got:\n%s", l.String())
	}
	// the glyphs replay onto a pixmap as the render draws them
	replay, _ := okage.NewPixmap(220, 120)
	replay.Fill(okage.ColorWhite)
	l.Replay(display.NewOkage(replay, okage.IdentityTransform()))
	if !slices.Equal(replay.Data(), pix.Data()) {
		t.Error("the replay of the commands differs from the render")
	}
}

// TestScaledSize checks that a size at the font scale of an autofit is a
// whole point, as PowerPoint draws it.
func TestScaledSize(t *testing.T) {
	for _, tt := range []struct {
		size, scale, want float64
	}{
		{44, 0.9, 40},
		{46, 0.775, 36},
		{47, 0.775, 36},
		{26, 0.775, 20},
		{10.5, 1, 10.5},
		{1, 0.1, 1},
	} {
		if got := scaledSize(tt.size, tt.scale); got != tt.want {
			t.Errorf("scaledSize(%g, %g) = %g, want %g", tt.size, tt.scale, got, tt.want)
		}
	}
}

// TestRTLAlign checks that a paragraph from right to left with algn="l" is
// on the left side of the box, and that one without algn is on its right
// side as well, because "l" is the default of algn.
func TestRTLAlign(t *testing.T) {
	for _, tt := range []struct {
		align string
		set   bool
		exp   string
	}{
		{"l", true, "text-align:left;"},
		{"", false, "text-align:left;"},
		{"r", true, "text-align:right;"},
	} {
		p := &Paragraph{}
		p.Style.RTL.Set(true)
		if tt.set {
			p.Style.Align.Set(tt.align)
		}
		var sb strings.Builder
		writeParagraph(&sb, p, testTheme, 1, 0, true, true, &TextBody{})
		if s := sb.String(); !strings.Contains(s, tt.exp) || !strings.Contains(s, "direction:rtl;") {
			t.Errorf("algn %q: expected %s with direction:rtl, got %s", tt.align, tt.exp, s)
		}
	}
}

// TestRTLMargins checks that marL and marR of a paragraph from right to left
// are the padding at its right and at its left, because they are the margins
// at the start and the end of its lines.
func TestRTLMargins(t *testing.T) {
	for _, tt := range []struct {
		rtl  bool
		exp  string
		exp2 string
	}{
		{false, "padding-left:10pt;", "padding-right:20pt;"},
		{true, "padding-right:10pt;", "padding-left:20pt;"},
	} {
		p := &Paragraph{}
		p.Style.RTL.Set(tt.rtl)
		p.Style.MarL.Set(10)
		p.Style.MarR.Set(20)
		var sb strings.Builder
		writeParagraph(&sb, p, testTheme, 1, 0, true, true, &TextBody{})
		if s := sb.String(); !strings.Contains(s, tt.exp) || !strings.Contains(s, tt.exp2) {
			t.Errorf("rtl %t: expected %s and %s, got %s", tt.rtl, tt.exp, tt.exp2, s)
		}
	}
}

// TestTextStroke checks that a:ln of the properties of a run gives the run
// -ivy-text-stroke in the color of its paint and its width, at the scale of
// the autofit, that a line of the width 0 is the thinnest line, and that a
// line without a paint or of a:noFill draws nothing (D82,
// libreoffice/pptx/tdf114848.pptx).
func TestTextStroke(t *testing.T) {
	c := &Colors{Theme: testTheme}
	for _, tt := range []struct {
		name, rPr string
		scale     float64
		want      string
	}{
		{"solid", `<a:rPr><a:ln w="25400"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:ln></a:rPr>`, 1,
			"-ivy-text-stroke:2pt rgba(255,255,255,1.000);"},
		{"scale", `<a:rPr><a:ln w="25400"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:ln></a:rPr>`, 0.5,
			"-ivy-text-stroke:1pt rgba(68,114,196,1.000);"},
		{"thin", `<a:rPr><a:ln w="0"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln></a:rPr>`, 1,
			"-ivy-text-stroke:0.25pt rgba(255,0,0,1.000);"},
		{"no paint", `<a:rPr><a:ln w="11430"/></a:rPr>`, 1, ""},
		{"no fill", `<a:rPr><a:ln w="11430"><a:noFill/></a:ln></a:rPr>`, 1, ""},
		{"none", `<a:rPr/>`, 1, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := c.ParseRunStyle(parse(t, tt.rPr))
			var sb strings.Builder
			writeRunStyle(&sb, &s, testTheme, tt.scale)
			got := sb.String()
			if tt.want == "" {
				if strings.Contains(got, "-ivy-text-stroke") {
					t.Errorf("expected no stroke: %s", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("expected %q: %s", tt.want, got)
			}
		})
	}
}

// TestWord97Breaks checks that a text body and a table with Word97Breaks
// break the lines as PowerPoint does, with -ivy-line-break 'word97', and
// that a text body without it keeps the breaks of the layout. As in
// PowerPoint, "abcd-55555555" breaks after the hyphen.
func TestWord97Breaks(t *testing.T) {
	const decl = "-ivy-line-break: word97"
	tb := &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "abcd/efgh"}}}}, Word97Breaks: true}
	if box, _ := tb.Box(testTheme, 300, 200); !strings.Contains(box.HTML, decl) {
		t.Errorf("expected %q:\n%s", decl, box.HTML)
	}
	if doc, _ := tb.FlowHTML(testTheme, []FlowBox{{W: 300, H: 200}}); !strings.Contains(doc, decl) {
		t.Errorf("expected %q in the flow:\n%s", decl, doc)
	}
	tab := &Table{Cols: []float64{100}, Rows: []TableRow{{Height: 20, Cells: []TableCell{{Text: tb}}}}}
	if doc, _, _ := tab.html(100, 20, testTheme); !strings.Contains(doc, decl) {
		t.Errorf("expected %q in the table:\n%s", decl, doc)
	}
	tb.Word97Breaks = false
	if box, _ := tb.Box(testTheme, 300, 200); strings.Contains(box.HTML, "-ivy-line-break") {
		t.Errorf("expected no -ivy-line-break:\n%s", box.HTML)
	}
	// the text of 130 points or so does not fit in the box of 110 points,
	// and the digits do. It draws as the text with a break after the
	// hyphen only with Word97Breaks.
	render := func(word97 bool, runs ...Run) []uint8 {
		body := &TextBody{Paragraphs: []Paragraph{{Runs: runs}}, Word97Breaks: word97}
		box, ok := body.Box(testTheme, 110, 100)
		if !ok {
			t.Fatal("expected a box")
		}
		s := NewScene(ivy.Config{})
		s.AddHTML(box.HTML, box.Width, box.Height, box.Transform)
		return renderScene(t, s, 110, 100)
	}
	broken := render(true, Run{Text: "abcd-"}, Run{Break: true}, Run{Text: "55555555"})
	if !slices.Equal(render(true, Run{Text: "abcd-55555555"}), broken) {
		t.Error("expected a break after the hyphen with Word97Breaks")
	}
	if slices.Equal(render(false, Run{Text: "abcd-55555555"}), broken) {
		t.Error("expected no break after the hyphen without Word97Breaks")
	}
}

// TestNoLigatures checks that a text body and a table with NoLigatures
// turn the common ligatures off, as PowerPoint draws "ti" of Calibri on
// page 5 of poi/pptx/custom-geometry.pptx, and that a text body without it
// keeps them.
func TestNoLigatures(t *testing.T) {
	const decl = "font-variant-ligatures: no-common-ligatures"
	tb := &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "education"}}}}, NoLigatures: true}
	if box, _ := tb.Box(testTheme, 300, 200); !strings.Contains(box.HTML, decl) {
		t.Errorf("expected %q:\n%s", decl, box.HTML)
	}
	if doc, _ := tb.FlowHTML(testTheme, []FlowBox{{W: 300, H: 200}}); !strings.Contains(doc, decl) {
		t.Errorf("expected %q in the flow:\n%s", decl, doc)
	}
	tab := &Table{Cols: []float64{100}, Rows: []TableRow{{Height: 20, Cells: []TableCell{{Text: tb}}}}}
	if doc, _, _ := tab.html(100, 20, testTheme); !strings.Contains(doc, decl) {
		t.Errorf("expected %q in the table:\n%s", decl, doc)
	}
	tb.NoLigatures = false
	if box, _ := tb.Box(testTheme, 300, 200); strings.Contains(box.HTML, "font-variant-ligatures") {
		t.Errorf("expected the ligatures:\n%s", box.HTML)
	}
}

// TestMixedFontLine checks that a run of another font in a line of
// PowerPoint does not make the line higher, as PowerPoint draws the lines
// of Courier New in Tahoma on page 20 of poi/ppt/npe.ppt: a line is 1.2
// times as high as its text, whatever its fonts.
func TestMixedFontLine(t *testing.T) {
	var tahoma, courier RunStyle
	tahoma.Latin.Set("Tahoma")
	courier.Latin.Set("Courier New")
	p := Paragraph{Runs: []Run{{Text: "a", Style: tahoma}, {Text: "b", Style: courier}}}
	tb := &TextBody{Paragraphs: []Paragraph{p}}
	box, _ := tb.Box(testTheme, 300, 200)
	if n := strings.Count(box.HTML, "line-height:0;"); n != 1 {
		t.Errorf("expected the run of Courier New without a height of its own, got %d:\n%s", n, box.HTML)
	}
	tb.FontLines = true
	if box, _ := tb.Box(testTheme, 300, 200); strings.Contains(box.HTML, "line-height:0;") {
		t.Errorf("expected the lines of the fonts:\n%s", box.HTML)
	}
}

// TestHyphenate checks the hyphenation of a body: a body that hyphenates
// gives its language and its zone, except in a centered paragraph, and
// another body does not hyphenate.
func TestHyphenate(t *testing.T) {
	var center ParaStyle
	center.Align.Set("ctr")
	tb := &TextBody{
		Paragraphs: []Paragraph{{Runs: []Run{{Text: "text"}}}, {Style: center, Runs: []Run{{Text: "title"}}}},
		Hyphenate:  true,
		HyphenZone: 18,
		Lang:       "en-GB",
	}
	box, ok := tb.Box(testTheme, 300, 200)
	if !ok {
		t.Fatal("expected a box")
	}
	flow, ok := tb.FlowHTML(testTheme, []FlowBox{{W: 100, H: 100}})
	if !ok {
		t.Fatal("expected a flow")
	}
	for _, doc := range []string{box.HTML, flow} {
		for _, want := range []string{`<html lang="en-GB">`, `hyphens: auto`, `hyphenate-limit-zone: 18pt`, `text-align:center;hyphens:manual;`} {
			if !strings.Contains(doc, want) {
				t.Errorf("expected the document to hold %q:\n%s", want, doc)
			}
		}
	}
	tb.Hyphenate, tb.Lang = false, ""
	box, _ = tb.Box(testTheme, 300, 200)
	if !strings.Contains(box.HTML, `hyphens: none`) || strings.Contains(box.HTML, `lang=`) || strings.Contains(box.HTML, `hyphens:manual`) {
		t.Errorf("expected no hyphenation and no language:\n%s", box.HTML)
	}
}

// TestTextGradient checks the declaration of -ivy-text-gradient of a run
// with a linear gradient or a gradient along a path, and that a gradient
// along the path "rect" with a stop that is not opaque has none.
func TestTextGradient(t *testing.T) {
	stops := []Stop{{Pos: 0, Color: RGBA{R: 1, A: 1}}, {Pos: 1, Color: RGBA{B: 1, A: 1}}}
	for _, tt := range []struct {
		g    Gradient
		want string
	}{
		{Gradient{Stops: stops, Angle: 90}, "-ivy-text-gradient:linear-gradient(180deg,rgba(255,0,0,1.000) 0%,rgba(0,0,255,1.000) 100%);"},
		{Gradient{Stops: stops}, "-ivy-text-gradient:linear-gradient(90deg,"},
		{Gradient{Stops: stops, Angle: 45, Scaled: true}, "-ivy-text-gradient:linear-gradient(to bottom right,"},
		{Gradient{Stops: stops, Path: "circle", Focus: Insets{R: 1, B: 1}}, "-ivy-text-gradient:radial-gradient(circle farthest-corner at 0% 0%,rgba(255,0,0,1.000) 0%,"},
		{Gradient{Stops: stops, Path: "circle"}, "-ivy-text-gradient:radial-gradient(circle farthest-corner at 50% 50%,"},
		{Gradient{Stops: stops, Path: "rect", Focus: Insets{L: 0.5, T: 0.5, R: 0.5, B: 0.5}}, "-ivy-text-gradient:-ivy-rect-gradient(50% 50% 50% 50%,rgba(255,0,0,1.000) 0%,"},
		{Gradient{Stops: stops, Path: "shape", Focus: Insets{R: 1, B: 1}}, "-ivy-text-gradient:-ivy-rect-gradient(0% 0% 0% 0%,"},
		{Gradient{Stops: stops, Path: "rect", Focus: Insets{L: 0.2, T: 0.5, R: 0.2, B: 0.5}}, "-ivy-text-gradient:-ivy-rect-gradient(20% 50% 80% 50%,"},
		{Gradient{Stops: []Stop{stops[0], {Pos: 1, Color: RGBA{B: 1, A: 0.5}}}, Path: "rect"}, ""},
	} {
		got, ok := textGradient(Paint{Kind: PaintGradient, Gradient: tt.g})
		if ok != (tt.want != "") || !strings.HasPrefix(got, tt.want) {
			t.Errorf("%+v: got %q, want %q", tt.g, got, tt.want)
		}
	}
}
