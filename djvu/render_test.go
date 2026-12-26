package djvu

import "testing"

func TestBlock(t *testing.T) {
	// a foreground reduced by 12 has the center of its pixel 0 at 6, and
	// each of its pixels colors the 12 pixels of the page that it covers
	tests := []struct {
		pos  float64
		want int32
	}{
		{-3, 0},
		{0.5, 0},
		{11.5, 0},
		{12.5, 1},
		{23.5, 1},
		{24.5, 2},
		{1000, 9},
	}
	for _, test := range tests {
		if got := block(test.pos, 6, 12, 10); got != test.want {
			t.Errorf("at %g: expected %d, got: %d", test.pos, test.want, got)
		}
	}
}
