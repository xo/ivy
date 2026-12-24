package chart

import (
	"math"
	"strings"
	"testing"
)

func TestAutoScale(t *testing.T) {
	fixed := newAxis()
	fixed.min, fixed.max, fixed.major = 0, 25, 5
	logAxis := newAxis()
	logAxis.logBase = 10
	tests := []struct {
		name            string
		lo, hi          float64
		a               axis
		count           int
		min, max, major float64
	}{
		{"columns", 0, 8.2, newAxis(), 10, 0, 9, 1},
		{"lines from zero", 1, 17, newAxis(), 10, 0, 18, 2},
		{"headroom", 0, 5, newAxis(), 8, 0, 6, 1},
		{"short axis", 0, 9, newAxis(), 5, 0, 10, 2},
		{"negative", -3, 14, newAxis(), 10, -4, 16, 2},
		{"far from zero", 90, 100, newAxis(), 10, 88, 102, 2},
		{"all negative", -5, -1, newAxis(), 10, -6, 0, 1},
		{"one value", 5, 5, newAxis(), 10, 0, 6, 1},
		{"zero", 0, 0, newAxis(), 10, 0, 1, 0.1},
		{"no data", math.NaN(), math.NaN(), newAxis(), 10, 0, 1, 0.1},
		{"fixed", 3, 7, fixed, 10, 0, 25, 5},
		{"log", 3, 2000, logAxis, 10, 1, 10000, 10},
		{"large", 0, 1234567, newAxis(), 8, 0, 1400000, 200000},
		{"small", 0.001, 0.0047, newAxis(), 10, 0, 0.005, 0.0005},
	}
	for _, test := range tests {
		s := autoScale(test.lo, test.hi, test.a, test.count)
		if !near(s.min, test.min) || !near(s.max, test.max) || !near(s.major, test.major) {
			t.Errorf("%s: expected %g to %g by %g, got %g to %g by %g", test.name,
				test.min, test.max, test.major, s.min, s.max, s.major)
		}
	}
}

// near says whether two numbers are equal but for the rounding.
func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*max(1, math.Abs(a), math.Abs(b))
}

func TestScaleTicks(t *testing.T) {
	s := autoScale(0, 0.95, newAxis(), 10)
	ticks := s.ticks(false)
	if len(ticks) != 11 || ticks[3] != 0.3 || ticks[10] != 1 {
		t.Errorf("expected the ticks 0 to 1 by 0.1, got: %v", ticks)
	}
	// A major unit that gives more ticks than the limit takes an
	// automatic unit.
	a := newAxis()
	a.major = 1e-9
	s = autoScale(0, 1e9, a, 10)
	if n := len(s.ticks(false)); n > 11 {
		t.Errorf("expected at most 11 ticks, got %d", n)
	}
	if n := len(s.ticks(true)); n > maxTicks {
		t.Errorf("expected at most %d minor ticks, got %d", maxTicks, n)
	}
	// A huge span stays finite.
	s = autoScale(-1e300, 1e300, newAxis(), 10)
	if math.IsInf(s.min, 0) || math.IsInf(s.max, 0) || len(s.ticks(false)) > maxTicks {
		t.Errorf("expected a finite scale, got %+v", s)
	}
}

func TestPercentAxis(t *testing.T) {
	p := &plot{kind: kindBar, grouping: "percentStacked"}
	a := percentAxis(newAxis(), []*plot{p}, false, 0)
	s := autoScale(0, 1, a, 10)
	if s.min != 0 || s.max != 1 || !near(s.major, 0.1) {
		t.Errorf("expected 0 to 100 percent by 10, got %+v", s)
	}
}

// TestLabelWidth checks that the labels along a horizontal axis take the
// width of the next round value above the largest value: PowerPoint gives
// the values up to 8.2 of poi/pptx/bar-chart.pptx, on an axis of 311 points
// with labels of 18 points, the labels 0 to 10 with a major unit of 2.
func TestLabelWidth(t *testing.T) {
	c, err := Parse(tableChart("0", "bar"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	cv := &canvas{c: c, t: newTexter(c.fontDatabase(), c.font), w: 480, h: 320}
	pl := &plane{cv: cv, c: c}
	st := textStyle{size: 18}
	w := pl.labelWidth(1.2, 8.2, "", st)
	if want := cv.t.width("10", st); w != want {
		t.Errorf("expected the width of 10, %g, got %g", want, w)
	}
	s := autoScale(1.2, 8.2, newAxis(), intervals(311, st, true, w, false))
	if s.min != 0 || s.max != 10 || s.major != 2 {
		t.Errorf("expected 0 to 10 by 2, got %+v", s)
	}
}

// TestFlatValueTitle checks that the title of a vertical axis of values
// with rot="0" draws horizontal, wrapped to 0.155 of the width of the
// chart, at the place of its c:manualLayout, as PowerPoint draws page 34 of
// poi/pptx/stress021.pptx, and that a title without rot draws turned.
func TestFlatValueTitle(t *testing.T) {
	axes := func(bodyPr string) string {
		return strings.Replace(categoryAxes, `<c:majorGridlines/>`, `<c:majorGridlines/><c:title><c:tx><c:rich>`+bodyPr+
			`<a:p><a:r><a:rPr sz="1400"/><a:t>Volume of the oxygen in ml</a:t></a:r></a:p></c:rich></c:tx>`+
			`<c:layout><c:manualLayout><c:xMode val="edge"/><c:yMode val="edge"/><c:x val="0.02"/><c:y val="0.2"/></c:manualLayout></c:layout>`+
			`<c:overlay val="0"/></c:title>`, 1)
	}
	plot := `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>` +
		ser(0, "S", "", strCache("A", "a", "b"), "1", "2") + axisRefs + `</c:barChart>`
	for _, tc := range []struct {
		bodyPr string
		flat   bool
	}{
		{`<a:bodyPr rot="0" vert="horz"/>`, true},
		{`<a:bodyPr/>`, false},
		{`<a:bodyPr rot="-5400000" vert="horz"/>`, false},
	} {
		c, err := Parse(chartXML("", plot, axes(tc.bodyPr), ""), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !c.val.hasTitleAt || c.val.titleAt != [2]float64{0.02, 0.2} {
			t.Errorf("%s: expected the title at 0.02, 0.2, got %v", tc.bodyPr, c.val.titleAt)
		}
		cv := &canvas{c: c, t: newTexter(c.fontDatabase(), c.font), w: 400, h: 300}
		pl := &plane{cv: cv, c: c}
		b, ok := pl.flatValTitle()
		if ok != tc.flat {
			t.Errorf("%s: expected flat %v, got %v", tc.bodyPr, tc.flat, ok)
			continue
		}
		if !ok {
			continue
		}
		if len(b.lines) < 2 {
			t.Errorf("%s: expected the title on more lines, got %q", tc.bodyPr, b.lines)
		}
		for _, l := range b.lines {
			if w := cv.t.width(l, b.st); w > 62 && strings.Contains(l, " ") {
				t.Errorf("%s: expected lines of at most 62 points, got %q of %g", tc.bodyPr, l, w)
			}
		}
	}
}
