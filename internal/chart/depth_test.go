package chart

import (
	"image/color"
	"strings"
	"testing"
)

// bar3DXML returns a 3D column chart with the view view and a floor, a
// side wall and a back wall of their own colors.
func bar3DXML(view string) []byte {
	cats := strCache("A", "w", "x", "y")
	wall := func(name, fill string) string {
		return `<c:` + name + `>` + solid(fill) + `</c:` + name + `>`
	}
	plot := `<c:bar3DChart><c:barDir val="col"/><c:grouping val="clustered"/>` +
		ser(0, "S", solid("FFFF00"), cats, "3", "5", "4") +
		`<c:gapWidth val="150"/>` + axisRefs + `</c:bar3DChart>`
	xml := string(chartXML("", plot, categoryAxes, ""))
	walls := `<c:view3D>` + view + `<c:rAngAx val="1"/></c:view3D>` +
		wall("floor", "0000FF") + wall("sideWall", "00FF00") + wall("backWall", "FF0000")
	return []byte(strings.Replace(xml, `<c:plotArea>`, walls+`<c:plotArea>`, 1))
}

// TestBar3D checks that a 3D column chart draws its floor, its side wall,
// its back wall and the shaded sides of its columns, as PowerPoint draws
// the chart of page 5 of
// poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx, and that a
// chart of Office 2007 whose view gives no angles turns as Office 2007
// turns it.
func TestBar3D(t *testing.T) {
	blue, green, red := color.NRGBA{B: 255, A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{R: 255, A: 255}
	floor, side := shade(blue, floorShade), shade(green, sideShade)
	columnSide := shade(color.NRGBA{R: 255, G: 255, A: 255}, sideShade)
	for _, tc := range []struct {
		name   string
		view   string
		office bool
		turned bool
	}{
		{"turned", `<c:rotX val="15"/><c:rotY val="20"/>`, false, true},
		{"default", ``, false, false},
		{"office 2007", ``, true, true},
	} {
		c, err := Parse(bar3DXML(tc.view), Options{Office2007: tc.office})
		if err != nil {
			t.Fatal(err)
		}
		pm := render(t, c, 400, 300)
		if n := count(pm, red, 0, 0, 400, 300); n < 10000 {
			t.Errorf("%s: expected the back wall, got %d red pixels", tc.name, n)
		}
		for _, k := range []struct {
			what string
			col  color.NRGBA
		}{{"the floor", floor}, {"the side wall", side}, {"the sides of the columns", columnSide}} {
			n := count(pm, k.col, 0, 0, 400, 300)
			switch {
			case tc.turned && n < 200:
				t.Errorf("%s: expected %s, got %d pixels", tc.name, k.what, n)
			case !tc.turned && n > 0:
				t.Errorf("%s: expected a flat chart without %s, got %d pixels", tc.name, k.what, n)
			}
		}
	}
}
