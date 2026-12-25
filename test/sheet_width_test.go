package test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/sheet"
)

// TestMeasureShaped checks that a Measure shapes Arabic text in DejaVu
// Sans, the fallback font of LibreOffice, with each glyph a whole number of
// pixels wide. LibreOffice makes the column of this field of
// datasets/csv/country-codes.csv 225.7 points wide: 281 pixels of 0.7722
// points, and a padding of 8.7 points.
func TestMeasureShaped(t *testing.T) {
	db, first := fontdb.Load(os.DirFS(filepath.Join("..", "fonts")), false, ivy.Limits{}.WithDefaults(), nil)
	const s = "المملكة المتحدة لبريطانيا العظمى وآيرلندا الشمالية"
	m := sheet.NewMeasure(db, first, "Liberation Sans", "DejaVu Sans")
	if got, exp := m.PixelTextWidth(s, 13, 0.7722), 281*0.7722; math.Abs(got-exp) > 1e-9 {
		t.Errorf("expected %g, got: %g", exp, got)
	}
	// without the fallback, each character takes its advance in the face
	// that draws it
	if got := sheet.NewMeasure(db, first, "Liberation Sans", "").PixelTextWidth(s, 13, 0.7722); math.Abs(got-281*0.7722) < 1 {
		t.Errorf("expected another width without the fallback, got: %g", got)
	}
	// a Latin text keeps the widths of Liberation Sans
	if got, exp := m.PixelTextWidth("Hello", 13, 0.7722), sheet.NewMeasure(db, first, "Liberation Sans", "").PixelTextWidth("Hello", 13, 0.7722); got != exp {
		t.Errorf("expected %g for Latin text, got: %g", exp, got)
	}
}
