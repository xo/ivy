package chart

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/xo/okage/svg"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

func TestCombination(t *testing.T) {
	cats := strCache("A", "x", "y", "z")
	xml := chartXML("Combo", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		ser(0, "Bars", solid("0000FF"), cats, "3", "5", "4")+axisRefs+`</c:barChart>`+
		`<c:lineChart><c:grouping val="standard"/>`+
		`<c:ser><c:idx val="1"/><c:order val="1"/><c:tx>`+strCache("B", "Line")+`</c:tx>`+
		`<c:spPr><a:ln w="28575"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln></c:spPr>`+
		`<c:marker><c:symbol val="none"/></c:marker>`+
		`<c:cat>`+cats+`</c:cat><c:val>`+numCache("C", "General", "1", "2", "6")+`</c:val></c:ser>`+
		`<c:marker val="1"/>`+axisRefs+`</c:lineChart>`, categoryAxes, "r")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.plots) != 2 {
		t.Fatalf("expected two plots, got %d", len(c.plots))
	}
	pm := render(t, c, 400, 300)
	for _, col := range []color.NRGBA{{0, 0, 255, 255}, {255, 0, 0, 255}} {
		if n := count(pm, col, 0, 0, 400, 300); n < 40 {
			t.Errorf("expected the color %v, got %d pixels", col, n)
		}
	}
}

func TestDoughnut(t *testing.T) {
	xml := chartXML("", `<c:doughnutChart><c:varyColors val="1"/>`+
		ser(0, "S", "", strCache("A", "a", "b"), "1", "1")+
		`<c:firstSliceAng val="90"/><c:holeSize val="60"/></c:doughnutChart>`, "", "")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 300, 300)
	// The hole is empty, and the first slice starts at three o'clock, so
	// it covers the bottom half.
	if p := at(pm, 150, 150); p != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("expected the hole at the center, got: %v", p)
	}
	red, green := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0xc0, 0, 255}
	if n := count(pm, red, 0, 160, 300, 300); n < 1000 {
		t.Errorf("expected the first slice at the bottom, got %d pixels", n)
	}
	if n := count(pm, green, 0, 0, 300, 140); n < 1000 {
		t.Errorf("expected the second slice at the top, got %d pixels", n)
	}
}

func TestBubble(t *testing.T) {
	xml := chartXML("", `<c:bubbleChart><c:varyColors val="0"/>`+
		`<c:ser><c:idx val="0"/><c:order val="0"/>`+
		`<c:xVal>`+numCache("A", "General", "1", "2", "3")+`</c:xVal>`+
		`<c:yVal>`+numCache("B", "General", "1", "3", "2")+`</c:yVal>`+
		`<c:bubbleSize>`+numCache("C", "General", "1", "4", "9")+`</c:bubbleSize></c:ser>`+
		`<c:axId val="1"/><c:axId val="2"/></c:bubbleChart>`,
		`<c:valAx><c:axId val="1"/><c:axPos val="b"/></c:valAx><c:valAx><c:axId val="2"/><c:axPos val="l"/></c:valAx>`, "")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !c.plots[0].bubbles || len(c.plots[0].series[0].sizes) != 3 {
		t.Fatalf("expected a bubble chart with sizes, got: %+v", c.plots[0])
	}
	pm := render(t, c, 300, 300)
	if n := count(pm, color.NRGBA{255, 0, 0, 255}, 0, 0, 300, 300); n < 200 {
		t.Errorf("expected the bubbles, got %d pixels", n)
	}
}

func TestDateAxis(t *testing.T) {
	xml := chartXML("", `<c:lineChart><c:grouping val="standard"/>`+
		`<c:ser><c:idx val="0"/><c:order val="0"/><c:cat>`+numCache("A", "General", "45000", "45001")+`</c:cat>`+
		`<c:val>`+numCache("B", "General", "1", "2")+`</c:val></c:ser>`+axisRefs+`</c:lineChart>`,
		`<c:dateAx><c:axId val="1"/><c:axPos val="b"/><c:numFmt formatCode="d mmm" sourceLinked="0"/></c:dateAx>`+
			`<c:valAx><c:axId val="2"/><c:axPos val="l"/></c:valAx>`, "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if cats := c.plots[0].series[0].cats; len(cats) != 2 || cats[0] != "15 Mar" || cats[1] != "16 Mar" {
		t.Errorf("expected the dates in the format of the axis, got: %q", cats)
	}
}

func TestFamily(t *testing.T) {
	db := svg.NewFontDatabase()
	db.LoadFontData(goregular.TTF)
	c, err := Parse(testCharts()[0].xml, Options{Fonts: db})
	if err != nil {
		t.Fatal(err)
	}
	if c.font != "Calibri" {
		t.Errorf("expected the font of the theme of Office, got %q", c.font)
	}
	// The database has neither Calibri nor Carlito, and no sans serif
	// family, so the chart draws with its first family.
	if f := c.family(db); f != "Go" {
		t.Errorf("expected the family Go, got %q", f)
	}
	// Without Options.Fonts, the chart draws with the fonts of the
	// program: the Go fonts by default.
	if f := c.family(fontdb.Of(ivy.Config{})); f != "Go" {
		t.Errorf("expected the sans serif family Go, got %q", f)
	}
	pm := render(t, c, 300, 200)
	if n := ink(pm, 75, 0, 225, 30); n < 30 {
		t.Errorf("expected the ink of the title in the font Go, got %d pixels", n)
	}
}

// TestKeepInside checks that a label of a pie that its place puts out of
// the chart moves into the chart, as Word does, with the gap of
// pieLabelMargin, and that a label inside the chart keeps its place.
func TestKeepInside(t *testing.T) {
	labels := []pieLabel{
		// at the left of the pie, aligned by its right side
		{w: 60, h: 20, mid: -math.Pi / 2, x: 40, y: 100},
		// at the right of the pie, aligned by its left side
		{w: 60, h: 20, mid: math.Pi / 2, x: 280, y: 195},
		// in a slice, centered
		{w: 30, h: 10, inside: true, x: 150, y: 100},
	}
	keepInside(labels, 300, 200)
	if x0 := labels[0].x - labels[0].w; x0 != pieLabelMargin || labels[0].y != 100 {
		t.Errorf("expected the left label at the margin, got the left side %g and y %g", x0, labels[0].y)
	}
	if x1, y1 := labels[1].x+labels[1].w, labels[1].y+labels[1].h/2; x1 != 300-pieLabelMargin || y1 != 200-pieLabelMargin {
		t.Errorf("expected the right label at the margins, got the right side %g and the bottom %g", x1, y1)
	}
	if labels[2].x != 150 || labels[2].y != 100 {
		t.Errorf("expected the label in its slice to keep its place, got (%g, %g)", labels[2].x, labels[2].y)
	}
}

// TestOneCategoryBars checks a chart of horizontal bars with one category
// on the tick marks, crossBetween midCat: each bar takes its share of the
// whole axis, and the legend lists the series from the last one, as Office
// draws page 2 of poi/pptx/libre-office-100610-0.pptx.
func TestOneCategoryBars(t *testing.T) {
	cats := strCache("A", "one")
	plot := `<c:barChart><c:barDir val="bar"/><c:grouping val="clustered"/>` +
		ser(0, "First", solid("FF0000"), cats, "13") + ser(1, "Second", solid("00C000"), cats, "6") +
		`<c:gapWidth val="0"/>` + axisRefs + `</c:barChart>`
	axes := strings.Replace(categoryAxes, `<c:crossAx val="1"/></c:valAx>`,
		`<c:crossAx val="1"/><c:crossBetween val="midCat"/></c:valAx>`, 1)
	c, err := Parse(chartXML("", plot, axes, "b"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 400, 300)
	red, green := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 192, A: 255}
	if n := count(pm, red, 0, 0, 400, 300); n < 3000 {
		t.Errorf("expected the bar of the first series, got %d red pixels", n)
	}
	if n := count(pm, green, 0, 0, 400, 300); n < 1500 {
		t.Errorf("expected the bar of the second series, got %d green pixels", n)
	}
	cv := &canvas{c: c, t: newTexter(c.fontDatabase(), c.font), w: 400, h: 300}
	es := cv.entries()
	if len(es) != 2 || es[0].text != "Second" || es[1].text != "First" {
		t.Errorf("expected the legend Second, First, got %d entries", len(es))
	}
}

// TestSeriesName checks the name of a series without a name: Excel and
// PowerPoint name the series of c:idx 1 "Series2", without a space.
func TestSeriesName(t *testing.T) {
	if name := seriesName(&series{index: 1}); name != "Series2" {
		t.Errorf("expected Series2, got %q", name)
	}
	if name := seriesName(&series{index: 1, name: "Sales"}); name != "Sales" {
		t.Errorf("expected Sales, got %q", name)
	}
}

// TestLegendPitch checks that the entries of a legend on the right are a
// line of the text and 6 points apart, 18 points for the text of 10
// points, as Word draws libreoffice/docx/chart-prop.docx, and that the
// legend is in the middle of the chart without a title.
func TestLegendPitch(t *testing.T) {
	cats := strCache("A", "one")
	plot := `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>` +
		ser(0, "First", solid("FF0000"), cats, "13") + ser(1, "Second", solid("00C000"), cats, "6") +
		axisRefs + `</c:barChart>`
	c, err := Parse(chartXML("", plot, categoryAxes, "r"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 400, 300)
	middle := func(col color.NRGBA) float64 {
		sum, n := 0, 0
		for y := range 300 {
			if k := count(pm, col, 340, y, 400, y+1); k > 0 {
				sum += y * k
				n += k
			}
		}
		if n == 0 {
			return math.NaN()
		}
		return float64(sum) / float64(n)
	}
	red, green := middle(color.NRGBA{R: 255, A: 255}), middle(color.NRGBA{G: 192, A: 255})
	if d := green - red; math.Abs(d-18) > 0.6 {
		t.Errorf("expected the entries 18 points apart, got %v", d)
	}
	if m := (red + green) / 2; math.Abs(m-150) > 2 {
		t.Errorf("expected the legend in the middle of the chart, got %v", m)
	}
}
