package fontdb

import (
	"math"
	"testing"

	"github.com/xo/okage/svg"
)

// TestWidthScale checks that WidthScale narrows the face that draws a
// narrow font of Windows that the database lacks, and leaves the face of a
// wide font, of a substitute and of an alias as it is (D111, D114).
func TestWidthScale(t *testing.T) {
	db, _ := repoFonts(t)
	sans, ok := db.Query(svg.FontQuery{
		Families: []svg.FontFamily{{Kind: svg.FontFamilySansSerif}},
		Weight:   400,
		Stretch:  svg.DefaultFontStretch(),
	})
	if !ok || postScriptName(t, db, sans) != "LiberationSans" {
		t.Fatalf("expected Liberation Sans as the sans-serif family")
	}
	bold, ok := Styled(db, sans, 700, false)
	if !ok || bold == sans {
		t.Fatalf("expected Liberation Sans Bold")
	}
	avg, ok := averageWidth(db, sans)
	// Liberation Sans has the widths of Arial: 904 of 2048 units.
	if !ok || math.Abs(avg-904.0/2048) > 0.001 {
		t.Errorf("expected the average width of Arial, got: %v %t", avg, ok)
	}
	tests := []struct {
		family string
		id     svg.FontKey
		exp    float64
	}{
		// 686 / 904 of the width of Arial
		{"Rockwell Condensed", sans, 0.759},
		// the bold face of a font with a bold face takes the scale of its
		// regular face
		{"Rockwell Condensed", bold, 0.759},
		// a font whose name gives a bold weight takes the scale of the
		// face that ivy draws for it: 768 / 904 of the regular face, and
		// 768 / 980 of the bold face, which Publisher files draw (D114)
		{"Franklin Gothic Demi Cond", sans, 0.850},
		{"Franklin Gothic Demi Cond", bold, 0.784},
		// a bold run of a font without a bold face takes the scale of the
		// bold face: 864 / 904 and 864 / 980 (D114)
		{"Franklin Gothic Book", sans, 0.956},
		{"Franklin Gothic Book", bold, 0.882},
		// 834 / 904
		{"Gill Sans MT", sans, 0.923},
		{" gill sans mt ", sans, 0.923},
		// wider than Arial
		{"Verdana", sans, 1},
		{"Century Gothic", sans, 1},
		// Arial itself, a substitute of D24, and the narrow substitute of
		// D110
		{"Arial", sans, 1},
		{"Arial Narrow", sans, 1},
		{"Liberation Sans", sans, 1},
		// not a font of Windows
		{"No Such Font", sans, 1},
	}
	for _, test := range tests {
		if s := WidthScale(db, test.id, test.family); math.Abs(s-test.exp) > 0.001 {
			t.Errorf("%q: expected %v, got: %v", test.family, test.exp, s)
		}
	}
}
