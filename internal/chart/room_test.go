package chart

import (
	"image/color"
	"math"
	"strings"
	"testing"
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
