package formula

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/texmath"
)

// mathml parses a formula of MathML, the elements xml in a math element,
// into the elements of the package.
func mathml(t *testing.T, xml string) *Element {
	t.Helper()
	doc, err := roxmltree.Parse(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + xml + `</math>`)
	if err != nil {
		t.Fatal(err)
	}
	var conv func(n roxmltree.Node) *Element
	conv = func(n roxmltree.Node) *Element {
		e := &Element{Name: n.TagName().Name(), Attrs: map[string]string{}}
		for a := range n.Attributes() {
			e.Attrs[a.Name()] = a.Value()
		}
		for c := range n.Children() {
			if c.IsElement() {
				e.Children = append(e.Children, conv(c))
			} else if s, ok := c.Text(); ok {
				e.Text += s
			}
		}
		return e
	}
	return conv(doc.RootElement())
}

func TestMathML(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		xml  string
		want texmath.List
	}{
		{
			name: "fraction",
			xml:  `<mfrac><mi>a</mi><mrow><mi>b</mi><mo>+</mo><mn>1</mn></mrow></mfrac>`,
			want: texmath.List{texmath.Fraction{
				Num: italic("a"),
				Den: texmath.List{italic("b"), upright(texmath.Bin, "+"), upright(texmath.Ord, "1")},
			}},
		},
		{
			name: "roots",
			xml:  `<msqrt><mi>x</mi></msqrt><mroot><mi>y</mi><mn>3</mn></mroot>`,
			want: texmath.List{
				texmath.Radical{Body: italic("x")},
				texmath.Radical{Body: italic("y"), Degree: upright(texmath.Ord, "3")},
			},
		},
		{
			name: "sub and superscript",
			xml:  `<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>`,
			want: texmath.List{texmath.Scripts{Base: italic("x"), Sub: italic("i"), Sup: upright(texmath.Ord, "2")}},
		},
		{
			name: "sum",
			xml:  `<munderover><mo>∑</mo><mrow><mi>k</mi><mo>=</mo><mn>0</mn></mrow><mi>n</mi></munderover><mi>k</mi>`,
			want: texmath.List{
				texmath.Scripts{
					Base: texmath.Atom{Class: texmath.Op, Text: "∑", Variant: texmath.Upright, Large: true},
					Sub:  texmath.List{italic("k"), upright(texmath.Rel, "="), upright(texmath.Ord, "0")},
					Sup:  italic("n"),
				},
				italic("k"),
			},
		},
		{
			name: "matrix in fences",
			xml:  `<mrow><mo>(</mo><mtable><mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd><mtd><mi>d</mi></mtd></mtr></mtable><mo>)</mo></mrow>`,
			want: texmath.List{texmath.Atom{Class: texmath.Ord, Body: texmath.Delimited{
				Open: '(', Close: ')',
				Body: texmath.List{texmath.Array{
					Kind: texmath.ArrayMatrix,
					Rows: [][]texmath.Node{{italic("a"), italic("b")}, {italic("c"), italic("d")}},
				}},
			}}},
		},
		{
			name: "mfenced",
			xml:  `<mfenced open="[" close="]"><mi>a</mi><mi>b</mi></mfenced>`,
			want: texmath.List{texmath.Atom{Class: texmath.Ord, Body: texmath.Delimited{
				Open: '[', Close: ']',
				Body: texmath.List{italic("a"), upright(texmath.Punct, ","), italic("b")},
			}}},
		},
		{
			name: "function and class of TeX4ht",
			xml:  `<mi>sin</mi><mo>&#x2061;</mo><mi>x</mi><mo class="MathClass-rel">|</mo><mi>y</mi>`,
			want: texmath.List{
				texmath.Atom{Class: texmath.Op, Body: texmath.List{
					upright(texmath.Ord, "s"), upright(texmath.Ord, "i"), upright(texmath.Ord, "n"),
				}, Limits: texmath.LimitsSide},
				italic("x"), upright(texmath.Rel, "|"), italic("y"),
			},
		},
		{
			name: "accent",
			xml:  `<mover><mi>x</mi><mo>^</mo></mover>`,
			want: texmath.List{texmath.Accent{Base: italic("x"), Accent: 'ˆ'}},
		},
		{
			name: "text with no-break spaces",
			xml:  "<mtext>\n  </mtext><mtext>  times \n x </mtext>",
			want: texmath.List{texmath.TextRun{Text: " "}, texmath.TextRun{Text: " times  x"}},
		},
	}
	ts, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		got, block := MathML(mathml(t, tt.xml))
		if block {
			t.Errorf("%s: expected an inline formula", tt.name)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: expected\n%#v\ngot\n%#v", tt.name, tt.want, got)
		}
		if _, err := ts.Layout(got, 12, texmath.Text, okage.ColorBlack); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestMathMLBlock(t *testing.T) {
	t.Parallel()
	e := mathml(t, `<mi>x</mi>`)
	e.Attrs["display"] = "block"
	if _, block := MathML(e); !block {
		t.Errorf("expected a formula of display block")
	}
}

// TestCellGrid tests the tables of TeX4ht, which MathJax draws as a grid of
// plain cells.
func TestCellGrid(t *testing.T) {
	t.Parallel()
	label := `<mtd columnalign="right" class="align-label"/><mtd class="align-label"><mspace width="2em"/></mtd>`
	row := func(odd, even string) string {
		return `<mtr><mtd columnalign="right" class="align-odd">` + odd + `</mtd><mtd class="align-even">` +
			even + `</mtd>` + label + `</mtr>`
	}
	intertext := func(s string) string {
		return `<mtr><mtd columnspan="4" class="intertext"><mtext>` + s + `</mtext></mtd></mtr>`
	}
	table := func(rows ...string) string {
		return `<mtable columnalign="left" class="align-star">` + strings.Join(rows, "") + `</mtable>`
	}
	ts, err := New()
	if err != nil {
		t.Fatal(err)
	}
	// width returns the width of the formula xml at the size 10, in which
	// 1em is 10.
	width := func(xml string) float64 {
		t.Helper()
		list, _ := MathML(mathml(t, xml))
		obj, err := ts.Layout(list, 10, texmath.Text, okage.ColorBlack)
		if err != nil {
			t.Fatal(err)
		}
		w, _ := obj.Size()
		return w
	}
	near := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s: expected a width of %.2f, got %.2f", name, want, got)
		}
	}
	odd, even := `<mi>x</mi><mo>+</mo><mi>y</mi>`, `<mo>=</mo><mn>4</mn>`
	// The columns of the odd and the even cells and of the two labels
	// are 0.8em apart, and the second label holds 2em.
	plain := width(table(row(odd, even)))
	near("labels", plain, width(odd)+width(`<mrow/>`+even)+2*10+3*8)
	list, _ := MathML(mathml(t, table(row(odd, even))))
	a, ok := list[0].(texmath.Array)
	if !ok || a.Kind != texmath.ArrayArray || len(a.Rows) != 1 || len(a.Rows[0]) != 4 {
		t.Fatalf("expected a grid of one row of 4 cells, got %#v", list)
	}
	if want := []texmath.Align{texmath.AlignRight, texmath.AlignLeft, texmath.AlignRight, texmath.AlignLeft}; !reflect.DeepEqual(a.Align, want) {
		t.Errorf("expected the alignments %v, got %v", want, a.Align)
	}
	// A short intertext is in the first column, at the left, and the
	// grid keeps its width.
	near("short intertext", width(table(row(odd, even), intertext("a"), row(odd, even))), plain)
	list, _ = MathML(mathml(t, table(row(odd, even), intertext("a"))))
	if _, ok := list[0].(texmath.Overlay); !ok {
		t.Errorf("expected an intertext over the grid, got %#v", list)
	}
	// A long intertext widens the first column only: MathJax ignores
	// columnspan.
	long := "and so on, and so on, and so on"
	near("long intertext", width(table(row(odd, even), intertext(long))),
		width(`<mtext>`+long+`</mtext>`)+width(`<mrow/>`+even)+2*10+3*8)
	// Two rows of plain text are 1em and 0.43em high each: the strut of a
	// cell and its padding.
	list, _ = MathML(mathml(t, table(row(odd, even), row(odd, even))))
	obj, err := ts.Layout(list, 10, texmath.Text, okage.ColorBlack)
	if err != nil {
		t.Fatal(err)
	}
	if _, h := obj.Size(); math.Abs(h-28.6) > 0.01 {
		t.Errorf("expected two rows of a height of 28.60, got %.2f", h)
	}
	// A matrix of TeX4ht has the same grid.
	near("matrix", width(`<mtable class="array"><mtr><mtd class="array" columnalign="center"><mn>1</mn></mtd>`+
		`<mtd class="array" columnalign="center"><mn>2</mn></mtd></mtr></mtable>`), width(`<mn>12</mn>`)+8)
}
