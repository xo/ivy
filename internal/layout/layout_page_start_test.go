package layout

import "testing"

// TestPageStart checks -ivy-page-top-space: browser. The first line or block
// image of a page that does not fit below the top margin or the top
// padding of its block goes to the next page, and the page keeps only that
// space, as in Chromium. Without the space, or with 'keep', the image stays
// on the first page.
func TestPageStart(t *testing.T) {
	for _, tt := range []struct {
		name, style string
		pages       int
		// imagePage is the page of the image, from 0, and imageY its top.
		imagePage int
		imageY    float64
	}{
		{"inline", "", 2, 1, 0},
		{"block", "img { display: block }", 2, 1, 0},
		{"padding", "div { margin: 0; padding-top: 5px }", 2, 1, 0},
		{"no space", "div { margin: 0 }", 1, 0, 0},
		{"fits", "img { height: 80px }", 1, 0, 5},
		{"keep", "html { -ivy-page-top-space: keep }", 1, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, `
      <style>
        @page { size: 100px 100px; margin: 0 }
        html { -ivy-page-top-space: browser; font-size: 10px }
        body { margin: 0 }
        div { margin: 5px 0 0 }
        img { width: 10px; height: 100px }
        `+tt.style+`
      </style>
      <div><img src="pattern.png"></div>`)
			if len(pages) != tt.pages {
				t.Fatalf("%d pages, want %d", len(pages), tt.pages)
			}
			var image *Box
			pages[tt.imagePage].Descendants(func(b *Box) bool {
				if b.IsReplaced() {
					image = b
				}
				return true
			})
			if image == nil {
				t.Fatalf("no image on page %d", tt.imagePage+1)
			}
			if y := image.BorderBoxY(); y != tt.imageY {
				t.Errorf("image at %g, want %g", y, tt.imageY)
			}
		})
	}
}
