package msxls

import (
	"fmt"
	"image/color"
	"testing"
)

// TestBIFF5Nearest checks the colors that Excel 2024 drew for the plot area
// of libreoffice/xls/chartx2.xls, a chart of BIFF5, with the color of its
// record AreaFormat changed to each color of the test.
func TestBIFF5Nearest(t *testing.T) {
	w := &workbook{palette: biff5Palette, version: biff5}
	for _, tc := range []struct{ in, want uint32 }{
		{0x000000, 0x000000},
		{0x111111, 0x000000},
		{0x444444, 0x424242},
		{0x888888, 0x808080},
		{0xaaaaaa, 0x969696},
		{0xcccccc, 0xc0c0c0},
		{0xe3e3e3, 0xc0c0c0},
		{0xe4e4e4, 0xe3e3e3},
		{0xeeeeee, 0xe3e3e3},
		{0xccffff, 0xffffff},
		{0xffcc99, 0xffff99},
		{0x99ccff, 0xa6caf0},
		{0x3399ff, 0x3366ff},
		{0xfedcba, 0xffffc0},
		{0x339966, 0x339933},
		{0x339933, 0x339933},
		{0xff8000, 0xffff00},
		{0x808040, 0x999933},
	} {
		t.Run(fmt.Sprintf("%06x", tc.in), func(t *testing.T) {
			got := w.nearest(rgb(tc.in))
			if got != rgb(tc.want) {
				t.Errorf("expected %06x, got: %v", tc.want, got)
			}
		})
	}
	// the record AreaFormat of the plot area of chartx2.xls: E3E3E3 on
	// black, solid
	b := []byte{0xe3, 0xe3, 0xe3, 0, 0, 0, 0, 0, 1, 0, 0, 0}
	out := w.biff5Colors(recAreaFormat, b)
	if out[0] != 0xc0 || out[1] != 0xc0 || out[2] != 0xc0 || b[0] != 0xe3 {
		t.Errorf("expected C0C0C0 in a copy of the record, got: % x and % x", out, b)
	}
}

// rgb returns the opaque color of v, 0xRRGGBB.
func rgb(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
