package chart

import (
	"context"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/xo/okage"

	"github.com/xo/ivy/internal/display"
)

// pieXML returns a flat pie of one series in red with the labels dLbls of
// the plot.
func pieXML(dLbls string) []byte {
	cats := strCache("Sheet1!$A$2:$A$3", "A", "B")
	return chartXML("", `<c:pieChart><c:varyColors val="0"/>`+
		ser(0, "S", solid("FF0000"), cats, "1", "1")+dLbls+
		`<c:firstSliceAng val="0"/></c:pieChart>`, "", "")
}

// TestPieRoom checks that a flat pie with labels that can go outside draws
// at 0.862 of its radius, as PowerPoint and Word draw it, and that a pie
// with labels at ctr, or without labels, keeps its size.
func TestPieRoom(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	area := func(xml []byte) int {
		t.Helper()
		c, err := Parse(xml, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return count(render(t, c, 400, 300), red, 0, 0, 400, 300)
	}
	labels := `<c:dLbls><c:dLblPos val="bestFit"/><c:showVal val="1"/></c:dLbls>`
	full := area(pieXML(""))
	small := area(pieXML(labels))
	if r := float64(small) / float64(full); math.Abs(r-pieRoomScale*pieRoomScale) > 0.03 {
		t.Errorf("expected the pie at %g of its area, got: %g", pieRoomScale*pieRoomScale, r)
	}
	ctr := strings.Replace(labels, "bestFit", "ctr", 1)
	// the text of the labels covers a few pixels
	if n := area(pieXML(ctr)); math.Abs(float64(n-full)) > float64(full)/100 {
		t.Errorf("expected the full pie for the labels at ctr, got %d pixels, not %d", n, full)
	}
	// a long label outside does not make the pie smaller
	long := strings.Replace(string(pieXML(labels)), "<c:v>A</c:v>", "<c:v>"+strings.Repeat("a long name ", 12)+"</c:v>", 1)
	long = strings.Replace(long, `<c:showVal val="1"/>`, `<c:showCatName val="1"/>`, 1)
	if n := area([]byte(long)); math.Abs(float64(n-small)) > float64(small)/50 {
		t.Errorf("expected the pie with a long label at %d pixels, got %d", small, n)
	}
}

// TestCutLabel checks that a label higher than its room keeps the lines
// that fit, with an ellipsis, as Word cuts the long label of
// libreoffice/docx/outside-long-data-label.docx after 7 lines.
func TestCutLabel(t *testing.T) {
	c, err := Parse(pieXML(""), Options{})
	if err != nil {
		t.Fatal(err)
	}
	cv := &canvas{c: c, t: newTexter(c.fontDatabase(), c.font)}
	b := block{lines: strings.Fields("really really long data label 1 made even longer"), st: textStyle{size: 9}}
	got := cv.t.cut(b, 80)
	if want := "really|really|long|data|label|1|made..."; strings.Join(got.lines, "|") != want {
		t.Errorf("expected %q, got %q", want, strings.Join(got.lines, "|"))
	}
	if got := cv.t.cut(b, 200); len(got.lines) != len(b.lines) {
		t.Errorf("expected all the lines in a high room, got %q", got.lines)
	}
}

// TestRibbonLabels checks that the 3D line and area charts draw the labels
// of their points.
func TestRibbonLabels(t *testing.T) {
	labels := `<c:dLbls><c:showVal val="1"/></c:dLbls>`
	for _, kind := range []string{"line3DChart", "area3DChart"} {
		plain, err := Parse(ribbonXML(kind, "standard"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		xml := strings.ReplaceAll(string(ribbonXML(kind, "standard")), `<c:cat>`, labels+`<c:cat>`)
		labeled, err := Parse([]byte(xml), Options{})
		if err != nil {
			t.Fatal(err)
		}
		a, b := render(t, plain, 800, 600), render(t, labeled, 800, 600)
		n := 0
		for y := range 600 {
			for x := range 800 {
				if at(a, x, y) != at(b, x, y) {
					n++
				}
			}
		}
		// 12 labels of a digit
		if n < 12*20 {
			t.Errorf("%s: expected the text of the labels, got %d pixels that differ", kind, n)
		}
	}
}

// TestLabelFields checks that a field of the rich text of a data label
// shows the part of the label of its point, as Word draws
// libreoffice/docx/tdf134866.docx.
func TestLabelFields(t *testing.T) {
	dLbls := `<c:dLbls><c:dLbl><c:idx val="0"/><c:tx><c:rich><a:bodyPr/><a:p><a:r><a:t>Custom </a:t></a:r>` +
		`<a:fld id="{1}" type="PERCENTAGE"><a:t>[SZÁZALÉK]</a:t></a:fld></a:p></c:rich></c:tx>` +
		`<c:showPercent val="1"/></c:dLbl><c:showVal val="1"/></c:dLbls>`
	c, err := Parse(pieXML(dLbls), Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := c.plots[0]
	s := p.series[0]
	tg, ok := tagOf(labelsOf(p, s), 0, func(l labels) string { return labelText(l, "S", "A", 1, 0.5, s.format) })
	if !ok {
		t.Fatal("expected a label")
	}
	if got := strings.Join(tg.lines, "|"); got != "Custom 50%" {
		t.Errorf("expected Custom 50%%, got %q", got)
	}
}

// TestPieFrame checks that a flat pie draws the line of its plot area as
// the square around the pie, as PowerPoint draws
// libreoffice/pptx/pie-chart-automatic-layout.pptx.
func TestPieFrame(t *testing.T) {
	green := color.NRGBA{0, 255, 0, 255}
	frame := `<c:spPr><a:noFill/><a:ln w="25400"><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></a:ln></c:spPr>`
	cats := strCache("Sheet1!$A$2:$A$3", "A", "B")
	xml := chartXML("", `<c:pieChart><c:varyColors val="0"/>`+ser(0, "S", solid("FF0000"), cats, "1", "1")+
		`<c:firstSliceAng val="0"/></c:pieChart>`, frame, "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pm := render(t, c, 400, 300)
	// the frame is a square in the middle: none of it at the sides of the
	// chart, and a column of it at each side of the pie
	if n := count(pm, green, 0, 0, 40, 300) + count(pm, green, 360, 0, 400, 300); n != 0 {
		t.Errorf("expected no frame at the sides of the chart, got %d pixels", n)
	}
	left, right := count(pm, green, 40, 0, 200, 300), count(pm, green, 200, 0, 360, 300)
	if left < 200 || right < 200 {
		t.Errorf("expected the frame at both sides of the pie, got %d and %d pixels", left, right)
	}
}

// TestTurnedLabelInside checks that Word moves the plot in, so that the
// first label of the categories, turned by 45 degrees, ends inside the
// chart, as in libreoffice/docx/tdf138773.docx.
func TestTurnedLabelInside(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	axes := `<c:catAx><c:axId val="1"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="0"/><c:axPos val="b"/>` +
		`<c:txPr><a:bodyPr rot="-2700000" vert="horz"/><a:lstStyle/><a:p><a:pPr><a:defRPr sz="900"/></a:pPr><a:endParaRPr lang="en-US"/></a:p></c:txPr>` +
		`<c:crossAx val="2"/></c:catAx><c:valAx><c:axId val="2"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="1"/>` +
		`<c:axPos val="l"/><c:crossAx val="1"/></c:valAx>`
	firstBar := func(name string) int {
		t.Helper()
		cats := strCache("Sheet1!$A$2:$A$5", name, "b", "c", "d")
		xml := chartXML("", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:varyColors val="0"/>`+
			ser(0, "S", solid("FF0000"), cats, "1", "2", "3", "4")+`<c:axId val="1"/><c:axId val="2"/></c:barChart>`, axes, "")
		c, err := Parse(xml, Options{})
		if err != nil {
			t.Fatal(err)
		}
		pm := render(t, c, 400, 300)
		for x := range 400 {
			if count(pm, red, x, 0, x+1, 300) > 0 {
				return x
			}
		}
		return -1
	}
	short, long := firstBar("a"), firstBar("a much longer first label")
	if long < short+15 {
		t.Errorf("expected the plot to move in for a long first label, got the first bar at %d, and at %d for a short one", long, short)
	}
}

// TestLeaderElbow checks that the leader line of a label that the file
// moves away from its slice ends with a level stroke at the side of the
// label, as Excel draws it.
func TestLeaderElbow(t *testing.T) {
	cats := strCache("Sheet1!$A$2:$A$3", "A", "B")
	dLbls := `<c:dLbls><c:dLbl><c:idx val="0"/><c:layout><c:manualLayout><c:x val="0.25"/><c:y val="-0.3"/></c:manualLayout></c:layout>` +
		`<c:txPr><a:bodyPr/><a:p><a:pPr><a:defRPr sz="900"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:defRPr></a:pPr><a:endParaRPr lang="en-US"/></a:p></c:txPr>` +
		`<c:showVal val="1"/></c:dLbl><c:dLbl><c:idx val="1"/><c:delete val="1"/></c:dLbl><c:showVal val="1"/></c:dLbls>`
	xml := chartXML("", `<c:pieChart><c:varyColors val="0"/>`+
		strings.Replace(ser(0, "S", solid("0000FF"), cats, "1", "3"), "</c:ser>", dLbls+"</c:ser>", 1)+
		`<c:firstSliceAng val="0"/></c:pieChart>`, "", "")
	// level reports the longest level run of gray pixels of the leader,
	// drawn at 4 pixels a point.
	level := func() int {
		c, err := Parse(xml, Options{})
		if err != nil {
			t.Fatal(err)
		}
		pm, ok := okage.NewPixmap(1600, 1200)
		if !ok {
			t.Fatal("expected a pixmap")
		}
		pm.Fill(okage.ColorWhite)
		dev := display.NewOkage(pm, okage.TransformFromRow(4, 0, 0, 4, 0, 0))
		r, _ := okage.RectFromXYWH(0, 0, 400, 300)
		if err := c.Draw(context.Background(), dev, r); err != nil {
			t.Fatal(err)
		}
		best := 0
		for y := range 1200 {
			run := 0
			for x := range 1600 {
				p := at(pm, x, y)
				if p.R < 200 && max(p.R, p.G, p.B)-min(p.R, p.G, p.B) < 8 {
					run++
					best = max(best, run)
				} else {
					run = 0
				}
			}
		}
		return best
	}
	if n := level(); n < 16 {
		t.Errorf("expected a level end of the leader line, got a run of %d pixels", n)
	}
}

// TestNoLeaderOnPie checks that a label that the file moves onto the pie
// has no leader line, as Word draws libreoffice/docx/tdf138018.docx.
func TestNoLeaderOnPie(t *testing.T) {
	cats := strCache("Sheet1!$A$2:$A$3", "A", "B")
	dLbls := `<c:dLbls><c:dLbl><c:idx val="0"/><c:layout><c:manualLayout><c:x val="-0.2"/><c:y val="0.25"/></c:manualLayout></c:layout>` +
		`<c:showVal val="1"/></c:dLbl><c:dLbl><c:idx val="1"/><c:delete val="1"/></c:dLbl><c:showVal val="1"/></c:dLbls>`
	xml := chartXML("", `<c:pieChart><c:varyColors val="0"/>`+
		strings.Replace(ser(0, "S", solid("0000FF"), cats, "1", "3"), "</c:ser>", dLbls+"</c:ser>", 1)+
		`<c:firstSliceAng val="0"/></c:pieChart>`, "", "")
	c, err := Parse(xml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	moved := func() bool {
		cv := &canvas{c: c, t: newTexter(c.fontDatabase(), c.font), w: 400, h: 300}
		p := c.plots[0]
		return cv.pieLabels(p, p.series[0], 200, 150, 100, 0, 1, 1)[0].moved
	}
	if moved() {
		t.Error("expected no leader line to a label on the pie")
	}
	// LibreOffice draws the line
	c.look = lookLibre
	if !moved() {
		t.Error("expected a leader line to the label in LibreOffice")
	}
}
