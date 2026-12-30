package layout

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
)

// TestRemoveFakeMargins checks the rules of calibre for fake margins, from
// probes of calibre: a div that holds 5 text blocks or more, at any depth,
// loses its left and right margins when the other such divs of its level
// have the same margins, and so does each element with its style. The
// text blocks keep their own margins.
func TestRemoveFakeMargins(t *testing.T) {
	ps := func(n int, tag string) string {
		return strings.Repeat("<"+tag+">x</"+tag+">", n)
	}
	tests := []struct {
		name string
		body string
		exp  map[string]float64
	}{
		{"3 paragraphs", `<div id="a" class="m">` + ps(3, "p") + `</div>`, map[string]float64{"a": 48}},
		{"4 paragraphs", `<div id="a" class="m">` + ps(4, "p") + `</div>`, map[string]float64{"a": 48}},
		{"5 paragraphs", `<div id="a" class="m">` + ps(5, "p") + `</div>`, map[string]float64{"a": 0}},
		{"5 divs", `<div id="a" class="m">` + ps(5, "div") + `</div>`, map[string]float64{"a": 0}},
		{"grandparent", `<div id="a" class="m"><div>` + ps(5, "p") + `</div></div>`, map[string]float64{"a": 0}},
		{"great-grandparent", `<div id="a" class="m"><div><div>` + ps(5, "p") + `</div></div></div>`, map[string]float64{"a": 0}},
		{"nested", `<div id="a" class="m"><div>` + ps(2, "p") + `</div><div>` + ps(2, "p") + `</div><div>` + ps(2, "p") + `</div></div>`, map[string]float64{"a": 0}},
		{"siblings", strings.Repeat(`<p class="m">x</p>`, 19) + `<p id="a" class="m">x</p>`, map[string]float64{"a": 48}},
		{"section", `<section id="a" class="m">` + ps(6, "p") + `</section>`, map[string]float64{"a": 48}},
		{"list", `<ul id="a" class="m">` + strings.Repeat(`<li><p>x</p></li>`, 6) + `</ul>`, map[string]float64{"a": 48}},
		{"div of a list", `<div id="a" class="m"><ul>` + strings.Repeat(`<li><p>x</p></li>`, 6) + `</ul></div>`, map[string]float64{"a": 0}},
		{"dd", `<dl>` + strings.Repeat(`<dd>x</dd>`, 9) + `<dd id="a">x</dd></dl>`, map[string]float64{"a": 40}},
		// A text block with the style of a block with fake margins loses
		// its margins too, and one with another font size keeps them.
		{"same style", `<div class="m">` + ps(5, "p") + `</div><div id="a" class="m">x</div><div id="b" class="m" style="font-size: 20px">x</div>`, map[string]float64{"a": 0, "b": 60}},
		// An inherited value does not change the style, and a value of the
		// element itself does.
		{"inherited", `<div class="m">` + ps(5, "p") + `</div><div style="font-weight: bold; text-align: center; color: red"><div id="a" class="m">x</div></div>`, map[string]float64{"a": 0}},
		// The divs of a level with other margins keep their margins.
		{"two margins", `<div id="a" class="m">` + ps(30, "p") + `</div><div id="b" class="n">` + ps(6, "p") + `</div>`, map[string]float64{"a": 48, "b": 64}},
		{"no margin", `<div>` + ps(6, "p") + `</div><div id="a" class="m">` + ps(6, "p") + `</div>`, map[string]float64{"a": 48}},
		{"few paragraphs", `<div class="n">` + ps(4, "p") + `</div><div id="a" class="m">` + ps(6, "p") + `</div>`, map[string]float64{"a": 0}},
		{"headings", `<div class="n">` + ps(6, "h2") + `</div><div id="a" class="m">` + ps(6, "p") + `</div>`, map[string]float64{"a": 0}},
		{"levels", `<div id="a" class="m">` + ps(6, "p") + `</div><div><div id="b" class="n">` + ps(6, "p") + `</div></div>`, map[string]float64{"a": 48, "b": 0}},
		{"inside", `<div id="a" class="m">` + ps(6, "p") + `<div id="b" class="n">` + ps(6, "p") + `</div></div>`, map[string]float64{"a": 0, "b": 0}},
		// calibre compares the margins as they are written: 3em and 48px
		// differ, and the classes of the two margins differ.
		{"written", `<div id="a" class="m">` + ps(6, "p") + `</div><div id="b" style="margin-left: 48px">` + ps(6, "p") + `</div>`, map[string]float64{"a": 48, "b": 48}},
		{"written style", `<div class="m">` + ps(5, "p") + `</div><div id="a" style="margin-left: 48px">x</div>`, map[string]float64{"a": 48}},
		// The class of a section in calibre has no display, so a section
		// does not share the class of a div.
		{"section style", `<div class="m">` + ps(5, "p") + `</div><section id="a" class="m">x</section><section id="b" class="m">` + ps(6, "p") + `</section>`, map[string]float64{"a": 48, "b": 48}},
		// So do article, aside and the other elements that calibre gives
		// no display.
		{"article style", `<div class="m">` + ps(5, "p") + `</div><article id="a" class="m">x</article><aside id="b" class="m">x</aside><nav id="c" class="m">x</nav><header id="d" class="m">x</header><footer id="e" class="m">x</footer><main id="f" class="m">x</main><figcaption id="g" class="m">x</figcaption><div id="h" class="m">x</div>`, map[string]float64{"a": 48, "b": 48, "c": 48, "d": 48, "e": 48, "f": 48, "g": 48, "h": 0}},
		{"own color", `<div class="m">` + ps(5, "p") + `</div><div id="a" class="m" style="color: red">x</div><div id="b" class="m" style="line-height: 2">x</div><div id="c" class="m" style="border: 1px solid">x</div>`, map[string]float64{"a": 48, "b": 48, "c": 48}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := fakeHTML(t, `<style>.m { margin-left: 3em } .n { margin-left: 4em } p, div { margin-top: 0 } dd { margin-left: 40px }</style><body>`+test.body, "", nil)
			styleFor := computedStyles(t, h, ComputedStylesOptions{})
			removeFakeMargins(h.EtreeElement, styleFor, bookFakeMargins(findFakeMargins(h.EtreeElement, styleFor)))
			for id, exp := range test.exp {
				var el *Element
				for e := range h.EtreeElement.Iter() {
					if v, _ := e.Get("id"); v == id {
						el = e
					}
				}
				if got, _ := styleFor.Get(el, "").Get("margin_left").(Dimension); got.Value != exp {
					t.Errorf("%s: expected %vpx, got %s", id, exp, ValueString(got))
				}
			}
		})
	}
}

// TestFakeMarginSides checks that calibre removes the left and the right
// margins on their own: two divs with a left margin of 3em lose it, and the
// one with a right margin of 5px keeps it, because the other has none.
func TestFakeMarginSides(t *testing.T) {
	ps := strings.Repeat("<p>x</p>", 6)
	h := fakeHTML(t, `<style>div { margin: 0 0 0 3em } #b { margin-right: 5px }</style><body><div id="a">`+ps+`</div><div id="b">`+ps+`</div>`, "", nil)
	styleFor := computedStyles(t, h, ComputedStylesOptions{})
	removeFakeMargins(h.EtreeElement, styleFor, bookFakeMargins(findFakeMargins(h.EtreeElement, styleFor)))
	for e := range h.EtreeElement.Iter() {
		id, _ := e.Get("id")
		if id == "" {
			continue
		}
		style := styleFor.Get(e, "")
		left, _ := style.Get("margin_left").(Dimension)
		right, _ := style.Get("margin_right").(Dimension)
		expRight := 0.0
		if id == "b" {
			expRight = 5
		}
		if left.Value != 0 || right.Value != expRight {
			t.Errorf("%s: expected margins of 0 and %vpx, got %v and %v", id, expRight, left.Value, right.Value)
		}
	}
}

// TestBookFakeMargins checks that a document of a book loses the margins of
// the styles with fake margins of the other documents, before and after
// it, as the license of Project Gutenberg takes the style of the div of its
// header, and that it keeps them alone.
func TestBookFakeMargins(t *testing.T) {
	const span = `<span style="display: inline-block; width: 40px; height: 20px; background: black"></span>`
	const style = `@page { size: 200px 300px; margin: 0 } body { margin: 0 } div.pg { margin: 0 0 0 50px } p { margin: 0 }`
	header := `<div class="pg">` + strings.Repeat(`<p>x</p>`, 6) + `</div>`
	license := strings.Repeat(`<div class="pg">`+span+`</div>`, 6)
	tests := []struct {
		name string
		docs []string
		exp  int
	}{
		{"license alone", []string{license}, 50},
		{"header and license", []string{header, license}, 0},
		{"license and header", []string{license, header}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			var paths []string
			for i, doc := range test.docs {
				path := fmt.Sprintf("d%d.html", i)
				fsys[path] = &fstest.MapFile{Data: []byte(doc)}
				paths = append(paths, path)
			}
			b := NewBook(Source{FS: fsys, Documents: paths, StyleSheets: []string{style}, RemoveFakeMargins: true}, BookOptions{})
			page := 0
			if test.docs[0] != license {
				page = 1
			}
			p, err := b.Page(context.Background(), page)
			if err != nil {
				t.Fatal(err)
			}
			img, err := ivy.RenderImage(context.Background(), p, 96, color.White)
			if err != nil {
				t.Fatal(err)
			}
			if got := inkBox(img).Min.X; got != test.exp {
				t.Errorf("expected the license at %dpx, got %dpx", test.exp, got)
			}
		})
	}
}
