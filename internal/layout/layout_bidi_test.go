// This file is not a port. It tests the bidirectional algorithm of the
// lines, in layout_bidi.go.

package layout

import (
	"testing"
)

// bidiLeaf returns the leaf of a line whose text is text.
func bidiLeaf(t *testing.T, line *Box, text string) *Box {
	t.Helper()
	for _, leaf := range tabsLeaves(line) {
		if leaf.Text == text {
			return leaf
		}
	}
	t.Fatalf("no leaf of the line has the text %q", text)
	return nil
}

func TestBidiRunsInLTR(t *testing.T) {
	// Two runs from right to left in two spans of a paragraph from left to
	// right: the second run is at the left of the first.
	body := inlineBody(t, tabsStyle+`
      <p>a <span>אב</span><span>גד</span> b</p>`)
	line := only(t, only(t, body))
	a, first, second, b := bidiLeaf(t, line, "a "), bidiLeaf(t, line, "אב"), bidiLeaf(t, line, "גד"), bidiLeaf(t, line, " b")
	assertApprox(t, "a", a.PositionX, 0)
	assertApprox(t, "second", second.PositionX, a.PositionX+a.Width)
	assertApprox(t, "first", first.PositionX, second.PositionX+second.Width)
	assertApprox(t, " b", b.PositionX, first.PositionX+first.Width)
	if !isStr(first.Style.Get("direction"), "rtl") {
		t.Errorf("the Hebrew run has the direction %v, want rtl", first.Style.Get("direction"))
	}
}

func TestBidiRunsInRTL(t *testing.T) {
	// Two Latin spans in a paragraph from right to left keep their order
	// from left to right, and a number after Hebrew text in the same text
	// box becomes a box of its own at its left.
	body := inlineBody(t, tabsStyle+`
      <p style="direction: rtl; width: 1000px">א <span>ab</span><span>cd</span> ב 12</p>`)
	line := only(t, only(t, body))
	ab, cd := bidiLeaf(t, line, "ab"), bidiLeaf(t, line, "cd")
	assertApprox(t, "cd", cd.PositionX, ab.PositionX+ab.Width)
	number := bidiLeaf(t, line, "12")
	assertApprox(t, "12", number.PositionX, 1000-line.Width)
	if !isStr(number.Style.Get("direction"), "ltr") {
		t.Errorf("the number has the direction %v, want ltr", number.Style.Get("direction"))
	}
	right := 0.0
	for _, leaf := range tabsLeaves(line) {
		right = max(right, leaf.PositionX+leaf.Width)
	}
	assertApprox(t, "right edge", right, 1000)
}

func TestBidiTabStopsRTL(t *testing.T) {
	// The tab stops of a paragraph from right to left are measured from
	// the right edge. The number after a tab to a stop that aligns right
	// ends at the stop, at its left side, and the leader fills the tab.
	body := inlineBody(t, tabsStyle+`
      <p style="direction: rtl; -ivy-tab-stops: 200px right '.'">אב`+"\t"+`12</p>`)
	line := only(t, only(t, body))
	tab, number := bidiLeaf(t, line, "\t"), bidiLeaf(t, line, "12")
	assertApprox(t, "12", number.PositionX, 800)
	assertApprox(t, "tab", tab.PositionX, 820)
	text := bidiLeaf(t, line, "אב")
	assertApprox(t, "the text after the tab", tab.PositionX+tab.Width, text.PositionX)
	assertApprox(t, "the right edge", text.PositionX+text.Width, 1000)
}

func TestBidiIsolate(t *testing.T) {
	// A span from left to right in a paragraph from right to left is an
	// isolate: its full stop stays at the right of its text, and its
	// Hebrew words keep the order of the span from left to right, as Word
	// draws a run without w:rtl.
	body := inlineBody(t, tabsStyle+`
      <p style="direction: rtl; width: 1000px">א <span style="direction: ltr">ab. גד x הו</span></p>`)
	line := only(t, only(t, body))
	text, first, second := bidiLeaf(t, line, "ab. "), bidiLeaf(t, line, "גד"), bidiLeaf(t, line, "הו")
	if text.PositionX >= first.PositionX || first.PositionX >= second.PositionX {
		t.Errorf("the span is at %v, %v and %v, want its order from left to right", text.PositionX, first.PositionX, second.PositionX)
	}
	hebrew := bidiLeaf(t, line, "א ")
	assertApprox(t, "the Hebrew text before the span", hebrew.PositionX+hebrew.Width, 1000)
}
