package chart

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fontdb"
)

// exXML returns a chart of Office 2016 with one series of the layout
// layout, its categories and its values, and the parts parts after the
// series.
func exXML(title, layout, parts string, cats []string, vals []float64) []byte {
	var b strings.Builder
	b.WriteString(`<cx:chartSpace xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chartData><cx:data id="0">`)
	fmt.Fprintf(&b, `<cx:strDim type="cat"><cx:f>A</cx:f><cx:lvl ptCount="%d">`, len(cats))
	for i, c := range cats {
		fmt.Fprintf(&b, `<cx:pt idx="%d">%s</cx:pt>`, i, c)
	}
	fmt.Fprintf(&b, `</cx:lvl></cx:strDim><cx:numDim type="val"><cx:f>B</cx:f><cx:lvl ptCount="%d" formatCode="General">`, len(vals))
	for i, v := range vals {
		fmt.Fprintf(&b, `<cx:pt idx="%d">%g</cx:pt>`, i, v)
	}
	b.WriteString(`</cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart>`)
	if title != "" {
		b.WriteString(`<cx:title pos="t" align="ctr" overlay="0"><cx:tx><cx:txData><cx:v>` + title +
			`</cx:v></cx:txData></cx:tx></cx:title>`)
	}
	b.WriteString(`<cx:plotArea><cx:plotAreaRegion><cx:series layoutId="` + layout + `" uniqueId="{1}">` +
		`<cx:tx><cx:txData><cx:v>S</cx:v></cx:txData></cx:tx><cx:dataId val="0"/>` + parts + `</cx:series>` +
		`</cx:plotAreaRegion><cx:axis id="0"><cx:catScaling gapWidth="0.5"/><cx:tickLabels/></cx:axis>` +
		`<cx:axis id="1"><cx:valScaling/><cx:majorGridlines/><cx:tickLabels/></cx:axis></cx:plotArea>` +
		`</cx:chart></cx:chartSpace>`)
	return []byte(b.String())
}

func TestChartEx(t *testing.T) {
	theme := testTheme(t)
	red, green, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0xc0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	tests := []struct {
		name, layout, parts string
		cats                []string
		vals                []float64
		special             string
		colors              []color.NRGBA
	}{
		{name: "funnel", layout: "funnel", cats: []string{"a", "b", "c"}, vals: []float64{10, 6, 3},
			special: "funnel", colors: []color.NRGBA{red}},
		{name: "waterfall", layout: "waterfall", parts: `<cx:layoutPr><cx:subtotals><cx:idx val="3"/></cx:subtotals></cx:layoutPr>`,
			cats: []string{"a", "b", "c", "total"}, vals: []float64{10, -4, 3, 9},
			special: "waterfall", colors: []color.NRGBA{red, green, blue}},
		{name: "histogram", layout: "clusteredColumn", parts: `<cx:layoutPr><cx:binning intervalClosed="r"><cx:binCount val="3"/></cx:binning></cx:layoutPr>`,
			vals: []float64{1, 2, 2, 3, 3, 3, 7, 8, 9}, colors: []color.NRGBA{red}},
		{name: "box", layout: "boxWhisker", cats: []string{"x", "x", "x", "x", "y", "y", "y", "y"},
			vals: []float64{1, 2, 3, 4, 5, 6, 7, 40}, colors: []color.NRGBA{red}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, err := Parse(exXML("Title", test.layout, test.parts, test.cats, test.vals), Options{Theme: theme})
			if err != nil {
				t.Fatal(err)
			}
			if c.look != lookModern || len(c.plots) != 1 || c.plots[0].special != test.special {
				t.Fatalf("expected one plot of %q, got %d plots", test.special, len(c.plots))
			}
			pm := render(t, c, 400, 300)
			for _, col := range test.colors {
				if n := count(pm, col, 0, 0, 400, 300); n < 40 {
					t.Errorf("expected the color %v, got %d pixels", col, n)
				}
			}
			if n := ink(pm, 100, 0, 300, 30); n < 20 {
				t.Errorf("expected the ink of the title, got %d pixels", n)
			}
		})
	}
}

func TestHistogram(t *testing.T) {
	c, err := Parse(exXML("", "clusteredColumn", `<cx:layoutPr><cx:binning intervalClosed="r"><cx:binSize val="3"/></cx:binning></cx:layoutPr>`,
		nil, []float64{1, 2, 2, 3, 3, 3, 7, 8, 9}), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := c.plots[0].series[0]
	exp := []string{"[1, 4]", "(4, 7]", "(7, 10]"}
	if strings.Join(s.cats, "|") != strings.Join(exp, "|") || len(s.vals) != 3 || s.vals[0] != 6 || s.vals[1] != 1 || s.vals[2] != 2 {
		t.Errorf("expected the bins %q with 6, 1 and 2 values, got %q and %v", exp, s.cats, s.vals)
	}
}

func TestQuartile(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5, 6, 7, 8}
	if q := quartile(xs, 0.25, false); q != 2.25 {
		t.Errorf("expected the first quartile 2.25 of QUARTILE.EXC, got %g", q)
	}
	if q := quartile(xs, 0.25, true); q != 2.75 {
		t.Errorf("expected the first quartile 2.75 of QUARTILE.INC, got %g", q)
	}
	if q := quartile(xs, 0.5, false); q != 4.5 {
		t.Errorf("expected the median 4.5, got %g", q)
	}
}

func TestBoxAxis(t *testing.T) {
	// the box goes from below zero to above it, and the axis of the
	// categories is at the bottom of the plot, as Office draws it, so
	// that its light line does not cross the box at zero
	c, err := Parse(exXML("", "boxWhisker", "", []string{"x", "x", "x", "x", "x", "x", "x", "x"}, []float64{-9, -6, -3, 3, 6, 9, 12, 15}),
		Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 400, 300)
	red := color.NRGBA{255, 0, 0, 255}
	x0, y0, x1, y1 := 400, 300, 0, 0
	for y := range 300 {
		for x := range 400 {
			if count(pm, red, x, y, x+1, y+1) == 1 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1-x0 < 20 || y1-y0 < 40 {
		t.Fatalf("expected the box, got (%d, %d)-(%d, %d)", x0, y0, x1, y1)
	}
	light := 0
	for y := y0 + 2; y < y1-2; y++ {
		for x := x0 + 2; x < x1-2; x++ {
			if p := at(pm, x, y); p.R > 200 && p.G > 30 {
				light++
			}
		}
	}
	if light != 0 {
		t.Errorf("expected no light pixel in the box (%d, %d)-(%d, %d), got: %d", x0, y0, x1, y1, light)
	}
}

func TestChartExFrame(t *testing.T) {
	for _, layout := range []string{"regionMap"} {
		c, err := Parse(exXML("Map", layout, "", []string{"a", "b"}, []float64{1, 2}), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if c.unsupported == "" {
			t.Errorf("%s: expected a frame", layout)
		}
		pm := render(t, c, 300, 200)
		if n := ink(pm, 50, 0, 250, 30); n < 20 {
			t.Errorf("%s: expected the ink of the title, got %d pixels", layout, n)
		}
	}
}

func TestRadar(t *testing.T) {
	cats := strCache("A", "a", "b", "c", "d", "e")
	xml := chartXML("", `<c:radarChart><c:radarStyle val="marker"/>`+
		ser(0, "One", "", cats, "4", "3", "5", "2", "4")+ser(1, "Two", "", cats, "1", "2", "1", "3", "2")+
		axisRefs+`</c:radarChart>`, categoryAxes, "r")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	if c.plots[0].kind != kindRadar {
		t.Fatalf("expected a radar chart, got the kind %d", c.plots[0].kind)
	}
	pm := render(t, c, 300, 300)
	for _, col := range []color.NRGBA{{255, 0, 0, 255}, {0, 0xc0, 0, 255}} {
		if n := count(pm, col, 0, 0, 240, 300); n < 40 {
			t.Errorf("expected the color %v, got %d pixels", col, n)
		}
	}
}

func TestStock(t *testing.T) {
	cats := strCache("A", "d1", "d2", "d3")
	noLine := `<c:spPr><a:ln><a:noFill/></a:ln></c:spPr>`
	xml := chartXML("", `<c:stockChart>`+
		ser(0, "High", noLine, cats, "9", "8", "7")+ser(1, "Low", noLine, cats, "2", "3", "1")+
		ser(2, "Close", noLine, cats, "5", "6", "4")+`<c:hiLowLines/>`+axisRefs+`</c:stockChart>`, categoryAxes, "")
	c, err := Parse(xml, Options{Theme: testTheme(t), Width: 150, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !c.plots[0].hiLow {
		t.Fatal("expected the high-low lines")
	}
	pm := render(t, c, 600, 400)
	// The high-low lines are black and vertical, in the middle of each
	// category.
	if n := count(pm, color.NRGBA{0, 0, 0, 255}, 0, 0, 600, 400); n < 300 {
		t.Errorf("expected the high-low lines, got %d pixels", n)
	}
}

func TestSecondaryAxis(t *testing.T) {
	cats := strCache("A", "x", "y", "z")
	xml := chartXML("", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		ser(0, "Bars", solid("0000FF"), cats, "3", "5", "4")+axisRefs+`</c:barChart>`+
		`<c:lineChart><c:grouping val="standard"/>`+ser(1, "Line", "", cats, "1000", "3000", "2000")+
		`<c:axId val="3"/><c:axId val="4"/></c:lineChart>`,
		categoryAxes+`<c:catAx><c:axId val="3"/><c:delete val="1"/><c:axPos val="b"/><c:crossAx val="4"/></c:catAx>`+
			`<c:valAx><c:axId val="4"/><c:delete val="0"/><c:axPos val="r"/><c:crosses val="max"/><c:crossAx val="3"/></c:valAx>`, "")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.plots) != 2 || !c.plots[1].secondary || !c.val2.present {
		t.Fatalf("expected a line on the secondary axis, got %d plots", len(c.plots))
	}
	pm := render(t, c, 400, 300)
	// The labels of the secondary axis are at the right.
	if n := ink(pm, 360, 20, 400, 280); n < 30 {
		t.Errorf("expected the labels of the secondary axis, got %d pixels", n)
	}
	if n := count(pm, color.NRGBA{0, 0xc0, 0, 255}, 0, 0, 400, 300); n < 40 {
		t.Errorf("expected the line, got %d pixels", n)
	}
}

func TestPointLabels(t *testing.T) {
	cats := strCache("A", "a", "b")
	dLbls := `<c:dLbls><c:dLbl><c:idx val="1"/><c:layout><c:manualLayout><c:x val="0.1"/><c:y val="0.05"/></c:manualLayout></c:layout>` +
		`<c:tx><c:rich><a:bodyPr/><a:p><a:r><a:t>Own text</a:t></a:r></a:p></c:rich></c:tx><c:showVal val="1"/></c:dLbl>` +
		`<c:dLbl><c:idx val="0"/><c:delete val="1"/></c:dLbl><c:showVal val="1"/></c:dLbls>`
	xml := chartXML("", `<c:pieChart><c:varyColors val="1"/>`+
		strings.Replace(ser(0, "S", "", cats, "1", "3"), "</c:ser>", dLbls+"</c:ser>", 1)+`</c:pieChart>`, "", "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	l := c.plots[0].series[0].labels
	pt := l.points[1]
	if pt == nil || !pt.hasText || pt.lines[0] != "Own text" || pt.dx != 0.1 || !l.points[0].deleted {
		t.Fatalf("expected the labels of the points, got %+v", l.points)
	}
	tg, ok := tagOf(l, 1, func(labels) string { return "auto" })
	if !ok || tg.lines[0] != "Own text" || tg.dy != 0.05 {
		t.Errorf("expected the own text of the point, got %+v", tg)
	}
	if _, ok := tagOf(l, 0, func(labels) string { return "auto" }); ok {
		t.Error("expected no label on a deleted point")
	}
	render(t, c, 300, 200)
}

// TestEdgeLabels checks the label of a point whose manual layout is in the
// mode edge: its left and top sides go at x and y of the chart, as Excel
// places the labels of the pie of poi/xlsx/45540-classic-header.xlsx. The
// label takes the number format of the labels of its series.
func TestEdgeLabels(t *testing.T) {
	cats := strCache("A", "a", "b")
	dLbls := `<c:dLbls><c:dLbl><c:idx val="0"/><c:layout><c:manualLayout><c:xMode val="edge"/><c:yMode val="edge"/>` +
		`<c:x val="0.75"/><c:y val="0.2"/></c:manualLayout></c:layout><c:showPercent val="1"/></c:dLbl>` +
		`<c:numFmt formatCode="0.0%" sourceLinked="0"/><c:showPercent val="1"/></c:dLbls>`
	xml := chartXML("", `<c:pieChart><c:varyColors val="1"/>`+
		strings.Replace(ser(0, "S", "", cats, "1", "3"), "</c:ser>", dLbls+"</c:ser>", 1)+`</c:pieChart>`, "", "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	l := c.plots[0].series[0].labels
	if pt := l.points[0]; pt == nil || !pt.xEdge || !pt.yEdge || pt.dx != 0.75 || pt.dy != 0.2 {
		t.Fatalf("expected a label in the mode edge, got %+v", l.points[0])
	}
	tg, ok := tagOf(l, 0, func(l labels) string { return labelText(l, "S", "a", 1, 0.25, "") })
	if !ok || len(tg.lines) != 1 || tg.lines[0] != "25.0%" {
		t.Fatalf("expected the percent in the format of the series, got %+v", tg)
	}
	cv := &canvas{w: 400, h: 200, t: newTexter(fontdb.Default(), "Go")}
	b := block{lines: tg.lines, st: textStyle{size: 10}}
	w, h := cv.t.size(b)
	x, y := tg.at(cv, b, 10, 10, alignStart, alignCenter)
	if math.Abs(x-300) > 1e-9 || math.Abs(y-(40+h/2)) > 1e-9 {
		t.Errorf("expected the label at (300, %v), got (%v, %v)", 40+h/2, x, y)
	}
	if x, _ := tg.at(cv, b, 10, 10, alignEnd, alignCenter); math.Abs(x-(300+w)) > 1e-9 {
		t.Errorf("expected the right side of the label at %v, got %v", 300+w, x)
	}
	render(t, c, 400, 200)
}

// TestRichLabel checks that each run of the rich text of a label keeps its
// own style: the name is regular, and the percent takes the bold of the
// body.
func TestRichLabel(t *testing.T) {
	cats := strCache("A", "a", "b")
	dLbls := `<c:dLbls><c:dLbl><c:idx val="1"/><c:tx><c:rich><a:bodyPr/><a:p><a:pPr><a:defRPr sz="1100" b="1"/></a:pPr>` +
		`<a:r><a:rPr sz="1100" b="0"/><a:t>Name</a:t></a:r><a:r><a:rPr sz="1100"/><a:t>` + "\n" + `8%</a:t></a:r>` +
		`</a:p></c:rich></c:tx><c:showVal val="1"/></c:dLbl><c:showVal val="1"/></c:dLbls>`
	xml := chartXML("", `<c:pieChart><c:varyColors val="1"/>`+
		strings.Replace(ser(0, "S", "", cats, "1", "3"), "</c:ser>", dLbls+"</c:ser>", 1)+`</c:pieChart>`, "", "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	l := c.plots[0].series[0].labels
	tg, ok := tagOf(l, 1, func(labels) string { return "auto" })
	if !ok || !slices.Equal(tg.lines, []string{"Name", "8%"}) || len(tg.spans) != 2 {
		t.Fatalf("expected two lines of rich text, got %+v", tg)
	}
	if !tg.st.bold {
		t.Errorf("expected the bold of the body as the style of the label, got %+v", tg.st)
	}
	tx := newTexter(fontdb.Default(), "Go")
	rec := &runRecorder{}
	tx.draw(rec, block{lines: tg.lines, st: tg.st, spans: tg.spans}, 0, 0, alignStart, alignStart, 0)
	if len(rec.runs) != 2 || rec.runs[0].Text != "Name" || rec.runs[1].Text != "8%" {
		t.Fatalf("expected a run for each line, got %d runs", len(rec.runs))
	}
	regular, _, _ := tx.face(textStyle{})
	bold, _, _ := tx.face(textStyle{bold: true})
	if rec.runs[0].Face != regular || rec.runs[1].Face != bold {
		t.Errorf("expected a regular name and a bold percent")
	}
	render(t, c, 300, 200)
}

// TestWrapSpans checks that the lines of rich text break at the spaces,
// and that a word keeps the part of each of its runs.
func TestWrapSpans(t *testing.T) {
	tx := newTexter(fontdb.Default(), "Go")
	st := textStyle{size: 10, color: color.NRGBA{A: 255}}
	bold := textStyle{bold: true, hasBold: true}
	in := [][]span{{{text: "Systems Moderni", st: textStyle{}}, {text: "zation 6%", st: bold}}}
	maxW := tx.spanWidth([]span{{text: "Moderni"}, {text: "zation 6%", st: bold}}, st) + 0.5
	got := tx.wrapSpans(in, st, maxW)
	if lines := spanLines(got); !slices.Equal(lines, []string{"Systems", "Modernization 6%"}) {
		t.Fatalf("expected two lines, got %q", lines)
	}
	if len(got[1]) != 2 || got[1][0].text != "Moderni" || got[1][1].text != "zation 6%" || got[1][1].st != bold {
		t.Errorf("expected the runs of the word, got %+v", got[1])
	}
	if got := tx.wrapSpans([][]span{nil}, st, maxW); len(got) != 1 || got[0] != nil {
		t.Errorf("expected an empty line, got %+v", got)
	}
}

func TestPie3D(t *testing.T) {
	xml := chartXML("", `<c:pie3DChart><c:varyColors val="1"/>`+
		ser(0, "S", "", strCache("A", "a", "b"), "1", "1")+`</c:pie3DChart>`, "", "")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 400, 300)
	// The pie is an ellipse of about half the height of its width, at
	// the angle of view of 30 degrees, and it is a little above the
	// middle of the chart.
	red := color.NRGBA{255, 0, 0, 255}
	if n := count(pm, red, 0, 0, 400, 25); n > 0 {
		t.Errorf("expected nothing at the top, got %d pixels of red", n)
	}
	if n := count(pm, red, 0, 265, 400, 300); n > 0 {
		t.Errorf("expected nothing at the bottom, got %d pixels of red", n)
	}
	if n := count(pm, red, 0, 0, 400, 300); n < 1000 {
		t.Errorf("expected the first slice, got %d pixels", n)
	}
}

// TestPie3DSide checks that a 3D pie draws the side of its slices below
// them in a darker color, and fills the plot area around the pie, as
// PowerPoint draws the pies of page 2 of
// poi/pptx/libre-office-100610-0.pptx.
func TestPie3DSide(t *testing.T) {
	xml := chartXML("", `<c:pie3DChart><c:varyColors val="1"/>`+
		ser(0, "S", "", strCache("A", "a", "b"), "1", "1")+`</c:pie3DChart>`,
		`<c:spPr><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></c:spPr>`, "")
	c, err := Parse(xml, Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 300, 300)
	// the first slice is the right half of the pie, at the angle of view
	// of 30 degrees, and its side is below the right half of the ellipse,
	// shaded from the light at the left
	side := func(x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if c := at(pm, x, y); c.R > 60 && c.R < 230 && c.G < 20 && c.B < 20 {
					n++
				}
			}
		}
		return n
	}
	if n := side(150, 150, 300, 300); n < 300 {
		t.Errorf("expected the side of the first slice, got %d pixels", n)
	}
	if n := side(0, 0, 300, 120); n > 0 {
		t.Errorf("expected no side at the back of the pie, got %d pixels", n)
	}
	green := color.NRGBA{0, 255, 0, 255}
	if n := count(pm, green, 0, 0, 300, 300); n < 1000 {
		t.Errorf("expected the fill of the plot area, got %d pixels", n)
	}
	if got := at(pm, 2, 2); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("expected white out of the plot area, got %v", got)
	}
}

func TestODFSheetRange(t *testing.T) {
	doc := strings.Replace(odfChart, `chart:values-cell-range-address="local-table.B2:.B4"`,
		`chart:values-cell-range-address="'My Sheet'.$D$5:'My Sheet'.$D$7"`, 1)
	doc = strings.Replace(doc, `<table:table-cell office:value-type="float" office:value="3"/>`,
		`<table:table-cell office:value-type="float" office:value="3"><draw:g><svg:desc>'My Sheet'.$D$5:'My Sheet'.$D$7</svg:desc></draw:g></table:table-cell>`, 1)
	c, err := ParseODF([]byte(doc), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := c.plots[0].series[0]
	if len(s.vals) != 3 || s.vals[0] != 3 || s.vals[1] != 5 || s.vals[2] != 1 {
		t.Errorf("expected the values of the range of the sheet, got %v", s.vals)
	}
	if got := splitRanges("'A B'.C1:'A B'.C2 'D'.E1"); len(got) != 2 || got[0] != "'A B'.C1:'A B'.C2" {
		t.Errorf("expected two ranges, got %q", got)
	}
}

func TestLabelText(t *testing.T) {
	l := labels{value: true, category: true, percent: true, format: "0.0"}
	if got := labelText(l, "S", "Cat", 1.25, 0.5, ""); got != "Cat, 1.3, 50%" {
		t.Errorf("expected the parts of the label, got %q", got)
	}
	l.separator, l.hasSep = "\n", true
	if got := labelText(l, "S", "Cat", 2, math.NaN(), ""); got != "Cat\n2.0" {
		t.Errorf("expected the parts on their own lines, got %q", got)
	}
}

// TestFunnelSeries checks that a funnel draws its first series only, with
// the gap of its axis and without labels that the series does not ask
// for, and that a hidden series draws nothing.
func TestFunnelSeries(t *testing.T) {
	buf := string(exXML("", "funnel", "", []string{"a", "b"}, []float64{10, 6}))
	buf = strings.Replace(buf, `</cx:series></cx:plotAreaRegion>`, `</cx:series>`+
		`<cx:series layoutId="funnel" hidden="1"><cx:tx><cx:txData><cx:v>Hidden</cx:v></cx:txData></cx:tx><cx:dataId val="0"/></cx:series>`+
		`<cx:series layoutId="funnel"><cx:tx><cx:txData><cx:v>Second</cx:v></cx:txData></cx:tx><cx:dataId val="0"/></cx:series></cx:plotAreaRegion>`, 1)
	c, err := Parse([]byte(buf), Options{Theme: testTheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.plots) != 1 || len(c.plots[0].series) != 1 || c.plots[0].series[0].name != "S" {
		t.Fatalf("expected one plot of the first series, got: %d plots", len(c.plots))
	}
	pl := c.plots[0]
	if pl.gap != 50 {
		t.Errorf("expected the gap of 50%% of the axis, got: %v", pl.gap)
	}
	if pl.series[0].labels.set {
		t.Error("expected no labels")
	}
	// a hidden series of another layout draws nothing either
	buf = strings.Replace(string(exXML("", "waterfall", "", []string{"a"}, []float64{1})), `<cx:series layoutId="waterfall"`, `<cx:series layoutId="waterfall" hidden="1"`, 1)
	if c, err = Parse([]byte(buf), Options{Theme: testTheme(t)}); err != nil {
		t.Fatal(err)
	}
	if len(c.plots) != 0 {
		t.Errorf("expected no plot, got: %d", len(c.plots))
	}
}

// TestChartExStyle checks that a chart of Office 2016 without cx:spPr takes
// the fill and the line of its chart area from its style part.
func TestChartExStyle(t *testing.T) {
	style := `<cs:chartStyle xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:cs="http://schemas.microsoft.com/office/drawing/2012/chartStyle" id="381">` +
		`<cs:chartArea mods="allowNoFillOverride allowNoLineOverride"><cs:lnRef idx="0"/><cs:fillRef idx="0"/>` +
		`<cs:spPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill><a:ln w="9525"><a:solidFill>` +
		`<a:srgbClr val="D9D9D9"/></a:solidFill></a:ln></cs:spPr></cs:chartArea></cs:chartStyle>`
	buf := exXML("Title", "funnel", "", []string{"a", "b"}, []float64{2, 1})
	white, gray := color.NRGBA{255, 255, 255, 255}, color.NRGBA{0xd9, 0xd9, 0xd9, 255}
	tests := []struct {
		name         string
		buf          []byte
		style        string
		fill, border color.NRGBA
	}{
		{"style", buf, style, white, gray},
		{"no style", buf, "", color.NRGBA{}, color.NRGBA{}},
		{"broken style", buf, "<cs:chartStyle", color.NRGBA{}, color.NRGBA{}},
		{"own spPr", []byte(strings.Replace(string(buf), `</cx:chart>`,
			`</cx:chart><cx:spPr><a:noFill/><a:ln><a:noFill/></a:ln></cx:spPr>`, 1)),
			style, color.NRGBA{}, color.NRGBA{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			opts := Options{Theme: testTheme(t)}
			if test.style != "" {
				opts.Style = func() []byte { return []byte(test.style) }
			}
			c, err := Parse(test.buf, opts)
			if err != nil {
				t.Fatal(err)
			}
			if c.fill != test.fill || c.border != test.border {
				t.Errorf("expected the fill %v and the border %v, got %v and %v", test.fill, test.border, c.fill, c.border)
			}
		})
	}
}

// TestChartExEmptyTitle checks that a title without text shows "Chart
// Title", with or without the name of a series, as PowerPoint draws the
// waterfall of libreoffice/pptx/forum-mso-de-138303.pptx and a waterfall
// with a named series.
func TestChartExEmptyTitle(t *testing.T) {
	buf := strings.Replace(string(exXML("", "waterfall", "", []string{"a"}, []float64{1})), `<cx:plotArea>`, `<cx:title pos="t" align="ctr" overlay="0"/><cx:plotArea>`, 1)
	for _, c := range []struct {
		name, buf string
	}{
		{"Chart Title", buf},
		{"Chart Title", strings.Replace(buf, `<cx:tx><cx:txData><cx:v>S</cx:v></cx:txData></cx:tx>`, "", 1)},
	} {
		ch, err := Parse([]byte(c.buf), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(ch.title) != 1 || ch.title[0] != c.name {
			t.Errorf("expected the title %q, got %q", c.name, ch.title)
		}
	}
	ch, err := Parse(exXML("", "waterfall", "", []string{"a"}, []float64{1}), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if ch.title != nil {
		t.Errorf("expected no title without cx:title, got %q", ch.title)
	}
}

// TestWaterfallConnectors checks that a waterfall joins its bars with
// lines in the color of the gridlines, as PowerPoint draws
// libreoffice/pptx/forum-mso-de-138303.pptx, unless the file hides them.
func TestWaterfallConnectors(t *testing.T) {
	gray := func(parts string) int {
		c, err := Parse(exXML("", "waterfall", parts, []string{"a", "b", "c", "d"}, []float64{10, -4, 3, 2}), Options{Theme: testTheme(t)})
		if err != nil {
			t.Fatal(err)
		}
		return count(render(t, c, 400, 300), gridGray, 0, 0, 400, 300)
	}
	on := gray("")
	off := gray(`<cx:layoutPr><cx:visibility connectorLines="0"/></cx:layoutPr>`)
	if on < off+40 {
		t.Errorf("expected the connector lines, got %d gray pixels with them and %d without", on, off)
	}
}

// TestWaterfallValueLine checks that a waterfall draws the line of its
// axis of values, a vertical line in the color of the gridlines, as
// PowerPoint draws libreoffice/pptx/forum-mso-de-138303.pptx.
func TestWaterfallValueLine(t *testing.T) {
	column := func(layout string) int {
		c, err := Parse(exXML("", layout, "", []string{"a", "b", "c", "d"}, []float64{10, -4, 3, 2}), Options{Theme: testTheme(t)})
		if err != nil {
			t.Fatal(err)
		}
		pm := render(t, c, 400, 300)
		// the tallest column of gray pixels in the left half
		best := 0
		for x := range 200 {
			best = max(best, count(pm, gridGray, x, 0, x+1, 300))
		}
		return best
	}
	if n := column("waterfall"); n < 150 {
		t.Errorf("expected the line of the axis of values of a waterfall, got a column of %d gray pixels", n)
	}
}

// TestWaterfallLabelGap checks that the labels of the axes of a waterfall
// keep the room that PowerPoint adds to them.
func TestWaterfallLabelGap(t *testing.T) {
	fall := &plane{c: &Chart{plots: []*plot{{special: "waterfall"}}}}
	bars := &plane{c: &Chart{plots: []*plot{{}}}}
	if d := fall.labelGap(axis{}, true) - bars.labelGap(axis{}, true); d != waterfallGap {
		t.Errorf("expected %g points more room for the labels of a waterfall, got %g", waterfallGap, d)
	}
}
