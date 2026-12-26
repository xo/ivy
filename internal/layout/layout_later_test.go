// This file is not a port. It tests -ivy-later-page and
// -ivy-later-background-size.

package layout

import (
	"strings"
	"testing"
)

func TestLaterPage(t *testing.T) {
	// A page holds 5 lines of 20px. The box with -ivy-later-page starts no
	// page, and the pages that start inside it take its name, with the
	// top margin of 20px of that page. A box of another page name after it
	// starts its own page.
	pages := renderPages(t, `
      <style>
        @font-face { src: url(weasyprint.otf); font-family: weasyprint }
        @page { size: 200px 100px; margin: 0 }
        @page later { margin-top: 20px }
        @page other { margin-top: 10px }
        body { margin: 0; font: 20px/20px weasyprint }
        p { margin: 0; orphans: 1; widows: 1 }
      </style>
      <p>a</p><div style="-ivy-later-page: later">`+strings.Repeat("<p>b</p>", 10)+`</div>`+
		`<div style="page: other"><p>c</p></div>`)
	got := make([]string, 0, len(pages))
	for _, page := range pages {
		got = append(got, page.extra().PageType.Name)
	}
	if want := []string{"", "later", "later", "other"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got the page names %q, want %q", got, want)
	}
	for i, top := range [...]float64{0, 20, 20, 10} {
		html := pages[i].Children[0]
		assertApprox(t, "the top of the content", html.ContentBoxY(), top)
	}
	// page 1 holds a and 4 lines of the box, page 2 the next 4
	body := pages[1].Children[0].Children[0]
	if n := len(only(t, body).Children); n != 4 {
		t.Errorf("got %d lines on page 2, want 4", n)
	}
}

func TestLaterBackgroundSize(t *testing.T) {
	// The box breaks over two pages and clones its decoration. The part on
	// the second page has the background size of
	// -ivy-later-background-size, and the first part keeps its own.
	pages := renderPages(t, `
      <style>
        @font-face { src: url(weasyprint.otf); font-family: weasyprint }
        @page { size: 200px 100px; margin: 0 }
        body { margin: 0; font: 20px/20px weasyprint }
        p { margin: 0; orphans: 1; widows: 1 }
        div { padding-top: 10px; box-decoration-break: clone;
              background: linear-gradient(black, black) no-repeat;
              background-size: 50px 1px; -ivy-later-background-size: 100% 1px }
      </style>
      <div>`+strings.Repeat("<p>a</p>", 6)+`</div>`)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	for i, want := range [...]float64{50, 200} {
		div := pages[i].Children[0].Children[0].Children[0]
		if div.Background == nil || len(div.Background.Layers) != 1 {
			t.Fatalf("page %d: got no layer of the background", i+1)
		}
		size := div.Background.Layers[0].Size
		assertApprox(t, "the width of the background", size[0], want)
	}
}

func TestLaterPageFloatRest(t *testing.T) {
	// The rest of a page float that breaks goes on a page that takes the
	// name of -ivy-later-page, and the flow goes on on that page. The box
	// adds no page, after a first page outside the box or after a page
	// that has the name already. A page holds 10 lines.
	table := `<table class=f style="height: auto; -ivy-float-position: margin 120px; -ivy-float-break: anchor">` +
		`<tr><td style='padding: 0'>R1</td></tr><tr><td style='padding: 0'>R2</td></tr>` +
		`<tr><td style='padding: 0'>R3</td></tr><tr><td style='padding: 0'>R4</td></tr>` +
		`<tr><td style='padding: 0'>R5</td></tr><tr><td style='padding: 0'>R6</td></tr></table>`
	for _, before := range []int{7, 17} {
		plain, _ := renderPageFloats(t, pageFloatStyle+paragraphs(1, before)+table+paragraphs(100, 1))
		later, _ := renderPageFloats(t, pageFloatStyle+`<div style="-ivy-later-page: later">`+
			paragraphs(1, before)+table+paragraphs(100, 1)+`</div>`)
		if len(later) != len(plain) {
			t.Fatalf("%d lines before: got %d pages, want %d", before, len(later), len(plain))
		}
		if got, want := rowPages(later), rowPages(plain); got != want {
			t.Errorf("%d lines before: rows on the pages = %s, want %s", before, got, want)
		}
		for i, page := range later[1:] {
			if name := page.extra().PageType.Name; name != "later" {
				t.Errorf("%d lines before: page %d has the name %q, want later", before, i+2, name)
			}
		}
	}
}
