package layout

import "testing"

// TestFirstLineSpaces checks that -ivy-first-line-spaces 'keep' gives the
// space at the end of the first line of a paragraph from right to left its
// width, between the text from left to right and the bullet, as PowerPoint
// sets it. The later lines keep their space hanging.
func TestFirstLineSpaces(t *testing.T) {
	for _, tt := range []struct {
		keep  string
		first float64
	}{
		{"hang", 70},
		{"keep", 50},
	} {
		pages := renderPages(t, `<style>@page{size:400px 300px;margin:0} p{margin:0;white-space:pre-wrap;font-family:weasyprint;font-size:20px} span.b{display:inline-block;white-space:pre}</style>
<p style="padding-right:30px;text-indent:-20px;text-align:right;direction:rtl;-ivy-first-line-spaces:`+tt.keep+`"><span class="b" style="min-width:20px">x</span><span style="direction:ltr">aaa bbb ccc ddd eee fff ggg hhh</span></p>`)
		html := pages[0].Children[0]
		p := html.Children[0].Children[0]
		if len(p.Children) != 2 {
			t.Fatalf("%s: expected 2 lines, got %d", tt.keep, len(p.Children))
		}
		first, second := p.Children[0], p.Children[1]
		bullet, text := first.Children[0], first.Children[1]
		if bullet.PositionX != 370 || text.PositionX != tt.first {
			t.Errorf("%s: expected the bullet at 370 and the text at %v, got %v and %v", tt.keep, tt.first, bullet.PositionX, text.PositionX)
		}
		if x := second.Children[0].PositionX; x != 70 {
			t.Errorf("%s: expected the second line at 70, got %v", tt.keep, x)
		}
	}
}
