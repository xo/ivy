package chart

import (
	"image/color"
	"math"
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

// ribbonXML returns a 3D line or area chart of the kind with three series
// along an axis of the series, turned by 15 and 20 degrees, with the walls
// of bar3DXML. The series have a fill and no line.
func ribbonXML(kind, grouping string) []byte {
	cats := strCache("A", "w", "x", "y", "z")
	wall := func(name, fill string) string {
		return `<c:` + name + `>` + solid(fill) + `</c:` + name + `>`
	}
	noLine := func(hex string) string {
		return `<c:spPr><a:solidFill><a:srgbClr val="` + hex + `"/></a:solidFill><a:ln><a:noFill/></a:ln></c:spPr>`
	}
	plot := `<c:` + kind + `><c:grouping val="` + grouping + `"/>` +
		ser(0, "S0", noLine("FFFF00"), cats, "1", "4", "3", "2") +
		ser(1, "S1", noLine("FF00FF"), cats, "4", "3", "2", "1") +
		ser(2, "S2", noLine("00FFFF"), cats, "3", "2", "1", "4") +
		`<c:axId val="1"/><c:axId val="2"/><c:axId val="3"/></c:` + kind + `>`
	axes := categoryAxes + `<c:serAx><c:axId val="3"/><c:scaling><c:orientation val="minMax"/></c:scaling>` +
		`<c:delete val="0"/><c:axPos val="b"/><c:crossAx val="2"/></c:serAx>`
	xml := string(chartXML("", plot, axes, ""))
	walls := `<c:view3D><c:rotX val="15"/><c:rotY val="20"/><c:rAngAx val="1"/></c:view3D>` +
		wall("floor", "0000FF") + wall("sideWall", "00FF00") + wall("backWall", "FF0000")
	return []byte(strings.Replace(xml, `<c:plotArea>`, walls+`<c:plotArea>`, 1))
}

// TestRibbon3D checks that a 3D line chart draws its series in the color
// of their fill as ribbons, with the tops that descend lighter than the
// bottoms that rise steeply, and that a 3D area chart draws the fronts of
// its slabs in the colors of the series and their tops shaded, as
// PowerPoint draws them.
func TestRibbon3D(t *testing.T) {
	yellow := color.NRGBA{255, 255, 0, 255}
	c, err := Parse(ribbonXML("line3DChart", "standard"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if p := c.ribbon(); p == nil || p.rows() != 3 {
		t.Fatal("expected a plot of three rows")
	}
	pm := render(t, c, 400, 300)
	top := shade(yellow, light(1, 2, 0))
	if n := count(pm, top, 0, 0, 400, 300); n < 100 {
		t.Errorf("expected the tops of the ribbon, got %d pixels", n)
	}
	if n := count(pm, shade(yellow, lightAmbient), 0, 0, 400, 300); n < 20 {
		t.Errorf("expected the bottom of the ribbon where it rises, got %d pixels", n)
	}
	c, err = Parse(ribbonXML("area3DChart", "standard"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	pm = render(t, c, 400, 300)
	if n := count(pm, yellow, 0, 0, 400, 300); n < 2000 {
		t.Errorf("expected the front of the first slab, got %d pixels", n)
	}
	if n := count(pm, shade(yellow, light(1, 0, 0)), 0, 0, 400, 300); n < 20 {
		t.Errorf("expected the end of the first slab, got %d pixels", n)
	}
}

// TestLight checks that the light of a 3D chart gives the shades of the
// faces of a box that Office draws.
func TestLight(t *testing.T) {
	for _, tc := range []struct {
		nx, ny, nz, want float64
	}{
		{0, 0, 1, 1},
		{1, 0, 0, sideShade},
		{0, 1, 0, topShade},
		{-1, 0, 0, lightAmbient},
	} {
		if got := light(tc.nx, tc.ny, tc.nz); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("expected %g for %g, %g, %g, got: %g", tc.want, tc.nx, tc.ny, tc.nz, got)
		}
	}
}
