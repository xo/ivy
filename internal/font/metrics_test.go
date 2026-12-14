package font

import (
	"math"
	"testing"
)

func TestAverageWidth(t *testing.T) {
	w, ok := AverageWidth(func(rune) (float64, bool) { return 500, true })
	if !ok || w != 500 {
		t.Errorf("expected 500 for a monospaced face, got: %v %t", w, ok)
	}
	if _, ok := AverageWidth(func(r rune) (float64, bool) { return 500, r != 'q' }); ok {
		t.Errorf("expected false for a face without q")
	}
}

func TestWindowsMetrics(t *testing.T) {
	arial, ok := WindowsMetricsOf("Arial")
	if !ok {
		t.Fatalf("expected the metrics of Arial")
	}
	if arial.UnitsPerEm != 2048 || arial.Width != 904 {
		t.Errorf("expected 2048 units and a width of 904, got: %+v", arial)
	}
	narrow, ok := WindowsMetricsOf(" arial NARROW ")
	if !ok {
		t.Fatalf("expected the metrics of Arial Narrow")
	}
	// D110: each glyph of Arial Narrow is 0.82 of the width of Arial.
	if r := float64(narrow.Width) / float64(arial.Width); math.Abs(r-0.82) > 0.005 {
		t.Errorf("expected Arial Narrow at 0.82 of Arial, got: %.3f", r)
	}
	// D111: Publisher takes the Windows metrics of a font of version 1.
	if gill, ok := WindowsMetricsOf("Gill Sans MT"); !ok || gill.Version != 1 {
		t.Errorf("expected Gill Sans MT with an OS/2 table of version 1, got: %+v %t", gill, ok)
	}
	if _, ok := WindowsMetricsOf("No Such Font"); ok {
		t.Errorf("expected no metrics for a font that Windows lacks")
	}
}
