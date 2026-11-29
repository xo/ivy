package pdf

import (
	"image/color"
	"testing"

	"github.com/xo/ivy"
)

// The tests of this file come from the faults that the visual review found
// in the files of pdf.js.

// TestPageGroupBlend checks that a page that is a transparency group draws
// in an isolated group, so that the blend mode Difference blends with no
// backdrop and not with the white of the target. Without the group of the
// page, the white backdrop takes part
// (pdfjs/pdf/transparency-group.pdf).
func TestPageGroupBlend(t *testing.T) {
	t.Parallel()
	const content = "/GS0 gs 1 0 0 rg 10 10 80 80 re f"
	const res = "/Resources << /ExtGState << /GS0 << /BM /Difference >> >> >>"
	tests := []struct {
		name string
		page string
		want color.NRGBA
	}{
		{"group", res + " /Group << /S /Transparency /CS /DeviceRGB >>", color.NRGBA{255, 0, 0, 255}},
		{"no group", res, color.NRGBA{0, 255, 255, 255}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			d := open(t, onePage(content, test.page, ""))
			img, err := ivy.RenderImage(t.Context(), page(t, d, 0), 72, color.White)
			if err != nil {
				t.Fatal(err)
			}
			if c := rgba(img, 50, 50); c != test.want {
				t.Errorf("expected %v at (50, 50), got %v", test.want, c)
			}
			if c := rgba(img, 5, 5); c != (color.NRGBA{255, 255, 255, 255}) {
				t.Errorf("expected white at (5, 5), got %v", c)
			}
		})
	}
}

// TestTransferFunctionArray checks that an array of four transfer functions
// whose entries include the name Identity applies the other functions, and
// that the entry Identity keeps its component
// (pdfjs/pdf/perf-structure-transfer-functions.pdf).
func TestTransferFunctionArray(t *testing.T) {
	t.Parallel()
	invert := stream("/FunctionType 4 /Domain [0 1] /Range [0 1]", "{ 1 exch sub }")
	buf := build(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R "+
			"/Resources << /ExtGState << /GS0 << /TR [5 0 R /Identity 5 0 R /Identity] >> >> >> >>",
		stream("", "/GS0 gs 1 0.2 0 rg 10 10 80 80 re f"),
		invert,
		"<< >>",
	)
	d := open(t, buf)
	img, err := ivy.RenderImage(t.Context(), page(t, d, 0), 72, color.White)
	if err != nil {
		t.Fatal(err)
	}
	// red and blue invert, and green keeps 0.2
	want := color.NRGBA{0, 51, 255, 255}
	if c := rgba(img, 50, 50); c != want {
		t.Errorf("expected %v at (50, 50), got %v", want, c)
	}
}
