package fontdb

import "testing"

// TestWeightFamily checks that a family name that ends in the name of a
// weight gives the family without it and the weight, as the title in
// Calibri Light of page 1 of poi/pptx/libre-office-100610-0.pptx needs.
func TestWeightFamily(t *testing.T) {
	for _, tt := range []struct {
		name, family string
		weight       uint16
		ok           bool
	}{
		{"Calibri Light", "Calibri", 300, true},
		{"Segoe UI Semibold", "Segoe UI", 600, true},
		{"Segoe UI Semi-Bold", "Segoe UI", 600, true},
		{"Arial Black", "Arial", 900, true},
		{" Helvetica Neue Thin ", "Helvetica Neue", 100, true},
		{"Calibri", "", 0, false},
		{"Light", "", 0, false},
		{"Times New Roman", "", 0, false},
	} {
		family, weight, ok := WeightFamily(tt.name)
		if family != tt.family || weight != tt.weight || ok != tt.ok {
			t.Errorf("%q: got %q %d %t, want %q %d %t", tt.name, family, weight, ok, tt.family, tt.weight, tt.ok)
		}
	}
}
