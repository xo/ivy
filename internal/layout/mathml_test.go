package layout

import (
	"image"
	"testing"
	"testing/fstest"
)

// inkIn returns the box of the pixels of img in r that are darker than
// mid grey.
func inkIn(img image.Image, r image.Rectangle) image.Rectangle {
	var box image.Rectangle
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if (cr+cg+cb)/3 < 0x8000 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// redIn returns the box of the red pixels of img in r.
func redIn(img image.Image, r image.Rectangle) image.Rectangle {
	var box image.Rectangle
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if cr > 0xe000 && cg < 0x6000 && cb < 0x6000 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// TestMathML checks that an inline formula of MathML sits on the baseline
// of its line, and that a formula of display="block" is centered on a line
// of its own, in XHTML and in HTML.
func TestMathML(t *testing.T) {
	const body = `<p>Let <math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>x</mi><mn>2</mn></msup></math></p>` +
		`<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mfrac><mi>a</mi><mi>b</mi></mfrac></math>`
	for _, name := range []string{"a.xhtml", "a.html"} {
		doc := `<html xmlns="http://www.w3.org/1999/xhtml"><body>` + body + `</body></html>`
		src := Source{
			FS:          fstest.MapFS{name: &fstest.MapFile{Data: []byte(doc)}},
			Documents:   []string{name},
			StyleSheets: []string{`@page { size: 300px 200px; margin: 0 } body, p { margin: 0 } body { font-size: 20px } math { color: red }`},
		}
		img := renderSource(t, src)
		// "Let" is the only ink at the left of the page.
		let := inkIn(img, image.Rect(0, 0, 30, 200))
		if let.Empty() {
			t.Fatalf("%s: expected the ink of Let", name)
		}
		inline := redIn(img, image.Rect(let.Max.X, 0, 300, let.Max.Y+3))
		if inline.Empty() || abs(inline.Max.Y-let.Max.Y) > 1 || inline.Min.Y >= let.Min.Y {
			t.Errorf("%s: expected x squared on the baseline of Let at %v, got %v", name, let, inline)
		}
		block := redIn(img, image.Rect(0, let.Max.Y+4, 300, 200))
		if mid := (block.Min.X + block.Max.X) / 2; block.Empty() || mid < 147 || mid > 153 || block.Dy() < 30 {
			t.Errorf("%s: expected a fraction centered at 150 px, got %v", name, block)
		}
	}
}

// TestMathSize checks that -ivy-math-size: x-height gives the letter x of a
// formula the height of the letter x of the text, and that 'auto' sets the
// formula at the font size of the text (D90).
func TestMathSize(t *testing.T) {
	const doc = `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>x <math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math></p></body></html>`
	for _, test := range []struct {
		mode string
		same bool
	}{
		{"auto", false},
		{"x-height", true},
	} {
		src := Source{
			FS:          fstest.MapFS{"a.xhtml": &fstest.MapFile{Data: []byte(doc)}},
			Documents:   []string{"a.xhtml"},
			StyleSheets: []string{`@page { size: 300px 200px; margin: 0 } body, p { margin: 0 } body { font-size: 80px; -ivy-math-size: ` + test.mode + ` } math { color: red }`},
		}
		img := renderSource(t, src)
		text := inkIn(img, image.Rect(0, 0, 60, 200))
		math := redIn(img, image.Rect(text.Max.X, 0, 300, 200))
		if text.Empty() || math.Empty() {
			t.Fatalf("%s: expected two letters x, got %v and %v", test.mode, text, math)
		}
		if same := abs(text.Dy()-math.Dy()) <= 1; same != test.same {
			t.Errorf("%s: expected the same height %t, got %d px for the text and %d px for the formula", test.mode, test.same, text.Dy(), math.Dy())
		}
	}
}

// TestMathSkipsChildren checks that the builder makes no boxes in a formula
// that it lays out, and that it still makes them when a box of the formula
// changes a counter out of the formula.
func TestMathSkipsChildren(t *testing.T) {
	const math = `<p><math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi>x</mi> <mo>+</mo> <mn>1</mn></mrow></math></p>`
	for _, test := range []struct {
		style string
		skip  bool
		after string
	}{
		{``, true, "0"},
		{`mi { counter-increment: c }`, false, "1"},
		{`mo::before { content: open-quote }`, false, "0"},
	} {
		source := `<style>body { counter-reset: c } ` + test.style + ` p::after { content: counter(c) }</style>` + math
		p := parseBase(t, source, testBaseURL, nil)
		boxes := p.builder.elementToBoxRoot(p.html.EtreeElement)
		if len(boxes) != 1 {
			t.Fatalf("%q: element_to_box gives %d boxes", test.style, len(boxes))
		}
		var replaced, after *Box
		boxes[0].Descendants(func(b *Box) bool {
			switch {
			case b.Kind == KindInlineReplaced:
				replaced = b
			case b.ElementTag == "p::after":
				after = b
			}
			return true
		})
		if replaced == nil {
			t.Errorf("%q: expected the formula as a replaced box", test.style)
		}
		text := ""
		if after != nil {
			after.Descendants(func(b *Box) bool {
				text += b.Text
				return true
			})
		}
		if text != test.after {
			t.Errorf("%q: expected the counter %s after the formula, got %q", test.style, test.after, text)
		}
		// The math element has 6 elements and 2 texts in it.
		if skipped := p.builder.boxes < 8; skipped != test.skip {
			t.Errorf("%q: expected the boxes of the formula skipped: %t, got %d boxes", test.style, test.skip, p.builder.boxes)
		}
	}
}

// TestFormulaCache checks that the builds of a book take a formula of the
// same tree, size, style and color from the cache, and lay out the others.
func TestFormulaCache(t *testing.T) {
	const f = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mfrac><mi>a</mi><mi>b</mi></mfrac></math>`
	const g = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mfrac><mi>a</mi><mi>c</mi></mfrac></math>`
	source := `<p>` + f + f + `<span style="font-size: 30px">` + f + `</span>` + g + `</p>`
	cache := &FormulaCache{}
	objects := make([][]Object, 0, 2)
	for range 2 {
		p := parseBase(t, source, testBaseURL, nil)
		p.builder.formulas = cache
		boxes := p.builder.elementToBoxRoot(p.html.EtreeElement)
		var objs []Object
		for _, root := range boxes {
			root.Descendants(func(b *Box) bool {
				if b.Kind == KindInlineReplaced {
					if img, ok := b.extra().Replacement.(*ObjectImage); ok {
						objs = append(objs, img.Object)
					}
				}
				return true
			})
		}
		if len(objs) != 4 {
			t.Fatalf("expected 4 formulas, got %d", len(objs))
		}
		objects = append(objects, objs)
	}
	first := objects[0]
	if first[0] != first[1] {
		t.Errorf("expected the same formula from the cache")
	}
	if first[0] == first[2] || first[0] == first[3] || first[2] == first[3] {
		t.Errorf("expected other formulas for another size and another tree")
	}
	for i := range first {
		if objects[1][i] != first[i] {
			t.Errorf("formula %d: expected the formula of the first build", i)
		}
	}
}
