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
// at 0.862 of its radius with Options.PieRoom, as PowerPoint draws it, and
// that a pie with labels at ctr, or without the option, keeps its size.
func TestPieRoom(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	area := func(xml []byte, room bool) int {
		t.Helper()
		c, err := Parse(xml, Options{PieRoom: room})
		if err != nil {
			t.Fatal(err)
		}
		return count(render(t, c, 400, 300), red, 0, 0, 400, 300)
	}
	labels := `<c:dLbls><c:dLblPos val="bestFit"/><c:showVal val="1"/></c:dLbls>`
	full := area(pieXML(labels), false)
	small := area(pieXML(labels), true)
	if r := float64(small) / float64(full); math.Abs(r-pieRoomScale*pieRoomScale) > 0.03 {
		t.Errorf("expected the pie at %g of its area, got: %g", pieRoomScale*pieRoomScale, r)
	}
	ctr := strings.Replace(labels, "bestFit", "ctr", 1)
	// the text of the labels covers a few pixels
	near := func(n int) bool { return math.Abs(float64(n-full)) < float64(full)/100 }
	if n := area(pieXML(ctr), true); !near(n) {
		t.Errorf("expected the full pie for the labels at ctr, got %d pixels, not %d", n, full)
	}
	if n := area(pieXML(""), true); !near(n) {
		t.Errorf("expected the full pie without labels, got %d pixels, not %d", n, full)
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
