package review

import (
	"context"
	"log/slog"
	"strings"
	"testing"
)

// TestHighlightShiki makes sure that the review colors code as Shiki does
// with the theme github-light-default, for the tokens that the table
// shikiColors maps, and for the tokens that the review tells apart by their
// place. Shiki 4.6.0 gave the colors of the cases.
func TestHighlightShiki(t *testing.T) {
	h := highlighter(context.Background(), slog.Default())
	for _, tc := range []struct{ lang, code, want string }{
		{"go", "x := 1\n", `<span style="color: #cf222e">:=</span>`},
		{"go", "var n int\n", `<span style="color: #cf222e">int</span>`},
		{"go", "type T struct{}\n", `<span style="color: #953800">T</span>`},
		{"go", "var p *int = nil\n", `<span style="color: #0550ae">nil</span>`},
		{"json", `{"a": 1}`, `<span style="color: #116329">&#34;a&#34;</span>`},
		{"python", "# note\n", `<span style="color: #6e7781"># note</span>`},
		// the names of functions in Go
		{"go", "func main() {}\n", `<span style="color: #8250df">main</span>`},
		{"go", "func f() { g(x) }\n", `<span style="color: #8250df">g</span>`},
		{"go", "func f() { fmt.Println(x) }\n", `<span style="color: #8250df">Println</span>`},
		{"go", "func (s *S) Start() {}\n", `<span style="color: #8250df">Start</span>`},
		// * in SQL
		{"sql", "SELECT * FROM t;", `<span style="color: #cf222e">*</span>`},
		{"sql", "SELECT count(*) FROM t;", `(</span><span style="color: #cf222e">*</span>`},
		// the classes in Python: a definition, a base class and a call
		{"python", "class Foo(Bar):\n    pass\n", `<span style="color: #953800">Foo</span>`},
		{"python", "class Foo(Bar):\n    pass\n", `<span style="color: #0550ae">Bar</span>`},
		{"python", "x = Foo(1)\n", `<span style="color: #1f2328">Foo</span>`},
		{"python", "print(x)\n", `<span style="color: #0550ae">print</span>`},
		// the classes in JavaScript
		{"javascript", "class A extends B {}\n", `<span style="color: #953800">A</span>`},
		{"javascript", "class A extends B {}\n", `<span style="color: #0550ae">B</span>`},
		{"javascript", "x = new Foo();\n", `<span style="color: #8250df">Foo</span>`},
		{"javascript", "x = Foo.create();\n", `<span style="color: #1f2328">Foo</span>`},
		// $ in bash
		{"bash", "echo $HOME\n", `<span style="color: #1f2328">$HOME</span>`},
		{"bash", "echo $1\n", `<span style="color: #953800">$1</span>`},
		{"bash", "ls -l\n", `<span style="color: #953800">ls</span>`},
		{"bash", "echo x\n", `<span style="color: #0550ae">echo</span>`},
	} {
		got, ok := h(tc.lang, tc.code)
		if !ok || !strings.Contains(got, tc.want) {
			t.Errorf("%s %q: expected %s, got: %v %s", tc.lang, tc.code, tc.want, ok, got)
		}
	}
}
