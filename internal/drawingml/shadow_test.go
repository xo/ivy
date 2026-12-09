package drawingml

import (
	"strings"
	"testing"

	"github.com/xo/ivy"
)

// TestTextShadow checks that a:outerShdw of the properties of a run gives
// the run a text-shadow with the offset, the blur and the color of the
// shadow, that a shadow of perspective is scaled and skewed about the
// point of its alignment, and that a shadow of a text without a fill and
// an empty list of effects draw no shadow (libreoffice/pptx/tdf114848.pptx,
// poi/pptx/keyframes.pptx).
func TestTextShadow(t *testing.T) {
	c := &Colors{Theme: testTheme}
	for _, tt := range []struct {
		name, rPr string
		want      string
	}{
		{"down", `<a:rPr><a:effectLst><a:outerShdw blurRad="38100" dist="38100" dir="5400000">` +
			`<a:srgbClr val="000000"/></a:outerShdw></a:effectLst></a:rPr>`,
			"text-shadow:0pt 3pt 3pt rgba(0,0,0,1.000);"},
		{"halo", `<a:rPr><a:effectLst><a:outerShdw blurRad="63500"><a:srgbClr val="000000">` +
			`<a:alpha val="70000"/></a:srgbClr></a:outerShdw></a:effectLst></a:rPr>`,
			"text-shadow:0pt 0pt 5pt rgba(0,0,0,0.700);"},
		{"perspective", `<a:rPr><a:effectLst><a:outerShdw blurRad="60007" dist="200025" dir="15000000" sy="30000" kx="-1800000">` +
			`<a:prstClr val="black"/></a:outerShdw></a:effectLst></a:rPr>`,
			"rgba(0,0,0,1.000);-ivy-shadow-transform:1 0.3 -30deg 0deg center bottom;"},
		{"perspective left", `<a:rPr><a:effectLst><a:outerShdw dist="38100" dir="5400000" sx="120000" ky="600000" algn="tl">` +
			`<a:prstClr val="black"/></a:outerShdw></a:effectLst></a:rPr>`,
			"text-shadow:0pt 3pt 0pt rgba(0,0,0,1.000);-ivy-shadow-transform:1.2 1 0deg 10deg left top;"},
		{"no fill", `<a:rPr><a:ln w="18000"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln><a:noFill/>` +
			`<a:effectLst><a:outerShdw blurRad="25500" dist="23000"><a:srgbClr val="000000"/></a:outerShdw></a:effectLst></a:rPr>`, ""},
		{"empty", `<a:rPr><a:effectLst/></a:rPr>`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := c.ParseRunStyle(parse(t, tt.rPr))
			var sb strings.Builder
			writeRunStyle(&sb, &s, testTheme, 1)
			got := sb.String()
			if tt.want == "" {
				if strings.Contains(got, "text-shadow") {
					t.Errorf("expected no shadow: %s", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("expected %q: %s", tt.want, got)
			}
		})
	}
}

// TestButtonArch checks that the warp textButton draws a text of one
// paragraph as the arch up of the same angle, and a text of more
// paragraphs flat (libreoffice/pptx/tdf116350-texteffects.pptx).
func TestButtonArch(t *testing.T) {
	c := &Colors{Theme: testTheme}
	body := func(prst string) *TextBody {
		t.Helper()
		n := parse(t, `<a:txBody><a:bodyPr><a:prstTxWarp prst="`+prst+`"><a:avLst><a:gd name="adj" fmla="val 11982772"/></a:avLst></a:prstTxWarp></a:bodyPr>`+
			`<a:p><a:r><a:rPr sz="1800"/><a:t>FontEffectArcUp</a:t></a:r></a:p></a:txBody>`)
		pr, _ := child(n, "bodyPr")
		var list ListStyle
		return c.ParseTextBody(n, &list, nil, ParseBodyStyle(pr), Fields{})
	}
	button, arch := body("textButton"), body("textArchUp")
	if !button.warped() {
		t.Fatal("expected a warp for one paragraph")
	}
	s := NewScene(ivy.Config{})
	got, want := s.wordArt(button, testTheme, 200, 100), s.wordArt(arch, testTheme, 200, 100)
	if len(got) == 0 || len(got) != len(want) {
		t.Fatalf("expected %d paths, got %d", len(want), len(got))
	}
	gb, _ := got[0].path.ComputeTightBounds()
	wb, _ := want[0].path.ComputeTightBounds()
	if gb != wb {
		t.Errorf("expected the bounds %v of the arch, got %v", wb, gb)
	}
	if tb := warpBody(t, `<a:bodyPr><a:prstTxWarp prst="textButton"/></a:bodyPr>`); tb.warped() {
		t.Error("expected no warp for two paragraphs")
	}
}
