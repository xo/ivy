package review

import (
	"context"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/xo/ivy/markdown"
	"github.com/xo/transit"
	"github.com/xo/transit/grammars/bash"
	"github.com/xo/transit/grammars/c"
	"github.com/xo/transit/grammars/cpp"
	golang "github.com/xo/transit/grammars/go"
	htmlgrammar "github.com/xo/transit/grammars/html"
	"github.com/xo/transit/grammars/java"
	"github.com/xo/transit/grammars/javascript"
	"github.com/xo/transit/grammars/json"
	"github.com/xo/transit/grammars/python"
	"github.com/xo/transit/grammars/ruby"
	"github.com/xo/transit/grammars/rust"
	"github.com/xo/transit/grammars/sql"
	"github.com/xo/transit/grammars/typescript/typescript"
	"github.com/xo/transit/styles"
)

// The review gives markdown a highlighter of code with transit and the
// style "github" of transit, as iv does (D73).
// markdown-it in Chrome, the reference of Markdown, colors the code with
// Shiki and the light theme of GitHub.

// codeStyle is the style of transit that colors the code.
const codeStyle = "github"

// codeLanguage is a grammar of transit that colors a fenced code block.
type codeLanguage struct {
	// names are the names of the language in an info string, in lower
	// case. The first is the name of the grammar.
	names    []string
	language func() *transit.Language
	queries  fs.FS
	// files are the files of the highlight query in queries, in the order of
	// the tree-sitter.json of the grammar. Of two patterns on one node, the
	// later one wins.
	files []string
	// query compiles the query once, and goroutines share it.
	query func() (*transit.Query, error)
	// colors maps a capture name to the color of Shiki for this language,
	// where it differs from shikiColors. The review looks a name up in
	// colors first, as shikiColor does.
	colors map[string]string
	// keep holds the capture names that a later pattern on the same node
	// does not replace. The query of Go captures each identifier as a
	// variable after it captures the name of a function, and Shiki colors
	// the name of a function.
	keep map[string]bool
	// rename, when it is set, gives the capture name of node n from its
	// place in the tree, as Shiki colors a token by its context. It returns
	// name when the place changes nothing, and "" to drop the capture.
	rename func(n transit.Node, name string, src []byte) string
}

// codeLanguages are the languages that the review colors: the grammars of
// iv. The SQL dialects of transit that are close to standard SQL use the
// grammar of SQL.
var codeLanguages = []*codeLanguage{
	{
		names: []string{"bash", "sh", "shell", "zsh"}, language: bash.Language, queries: bash.Queries,
		// transit D151: highlights-xo.scm comes after the copied query
		files:  []string{"queries/highlights.scm", "queries/highlights-xo.scm"},
		colors: map[string]string{"function.call": "#953800", "function.builtin": "#0550ae"},
		rename: bashCapture,
	},
	{names: []string{"c", "h"}, language: c.Language, queries: c.Queries},
	{
		names: []string{"cpp", "c++", "cc", "cxx", "hpp"}, language: cpp.Language, queries: cpp.Queries,
		files: []string{"queries/c/highlights.scm", "queries/highlights.scm"},
	},
	{
		names: []string{"go", "golang"}, language: golang.Language, queries: golang.Queries,
		keep: map[string]bool{"function": true, "function.method": true, "function.builtin": true},
	},
	{names: []string{"html", "htm"}, language: htmlgrammar.Language, queries: htmlgrammar.Queries},
	{names: []string{"java"}, language: java.Language, queries: java.Queries},
	{
		names: []string{"javascript", "js", "jsx", "mjs", "cjs"}, language: javascript.Language, queries: javascript.Queries,
		files:  []string{"queries/highlights.scm", "queries/highlights-jsx.scm", "queries/highlights-params.scm"},
		colors: map[string]string{"constant": "#0550ae", "type.inherited": "#0550ae"},
		rename: javascriptCapture,
	},
	{names: []string{"json", "jsonc"}, language: json.Language, queries: json.Queries},
	{
		names: []string{"python", "py", "python3"}, language: python.Language, queries: python.Queries,
		colors: map[string]string{
			"constant": "#0550ae", "function.builtin": "#0550ae", "type.builtin": "#0550ae", "type.inherited": "#0550ae",
		},
		rename: pythonCapture,
	},
	{names: []string{"ruby", "rb"}, language: ruby.Language, queries: ruby.Queries},
	{names: []string{"rust", "rs"}, language: rust.Language, queries: rust.Queries},
	{
		names: []string{
			"sql", "mysql", "mariadb", "postgres", "postgresql", "pgsql", "psql", "plpgsql",
			"sqlite", "sqlite3", "mssql", "sqlserver", "tsql", "t-sql", "oracle", "plsql",
		},
		language: sql.Language, queries: sql.Queries,
		// the query captures * as punctuation.special, and Shiki colors it
		// as an operator
		colors: map[string]string{"punctuation.special": "#cf222e"},
	},
	{
		names: []string{"typescript", "ts", "mts", "cts"}, language: typescript.Language, queries: typescript.Queries,
		files: []string{"queries/highlights.scm", "queries/javascript/highlights.scm"},
	},
}

// codeNames maps each name of a language to its grammar.
var codeNames = func() map[string]*codeLanguage {
	m := make(map[string]*codeLanguage)
	for _, l := range codeLanguages {
		if l.files == nil {
			l.files = []string{"queries/highlights.scm"}
		}
		l.query = sync.OnceValues(l.compile)
		for _, name := range l.names {
			m[name] = l
		}
	}
	return m
}()

// compile joins the files of the highlight query in order, and compiles
// them as one query.
func (l *codeLanguage) compile() (*transit.Query, error) {
	var b strings.Builder
	for _, name := range l.files {
		buf, err := fs.ReadFile(l.queries, name)
		if err != nil {
			return nil, fmt.Errorf("reading highlight query %s of %s: %w", name, l.names[0], err)
		}
		b.Write(buf)
		b.WriteByte('\n')
	}
	q, err := transit.NewQuery(l.language(), b.String())
	if err != nil {
		return nil, fmt.Errorf("compiling highlight query of %s: %w", l.names[0], err)
	}
	return q, nil
}

// highlighter returns a markdown.Highlighter that colors code with transit
// and the style codeStyle. It keeps a parser and a query cursor, so one
// document uses it, and goroutines must not share it. ctx is the context of
// the parses, without its cancel.
func highlighter(ctx context.Context, log *slog.Logger) markdown.Highlighter {
	style, ok := styles.Get(codeStyle)
	if !ok {
		log.Warn("review highlighter: no style", "style", codeStyle)
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	parser, cursor := transit.NewParser(), transit.NewQueryCursor()
	return func(lang, code string) (string, bool) {
		l, ok := codeNames[strings.ToLower(lang)]
		if !ok {
			return "", false
		}
		s, err := colorCode(ctx, parser, cursor, style, l, code)
		if err != nil {
			log.Warn("review highlighter", "lang", lang, "err", err)
			return "", false
		}
		return s, true
	}
}

// colorCode returns code as HTML, with a span for each run of bytes that
// have the same capture name, and a style in style.
func colorCode(ctx context.Context, parser *transit.Parser, cursor *transit.QueryCursor, style *styles.Style, l *codeLanguage, code string) (string, error) {
	q, err := l.query()
	if err != nil {
		return "", err
	}
	if err := parser.SetLanguage(l.language()); err != nil {
		return "", fmt.Errorf("setting language %s: %w", l.names[0], err)
	}
	src := []byte(code)
	tree, err := parser.Parse(ctx, src, nil)
	if err != nil {
		return "", fmt.Errorf("parsing %s: %w", l.names[0], err)
	}
	// capture holds the capture name of each byte. The captures come in the
	// order of the nodes, so a later capture is inside an earlier one or
	// after it, or a later pattern on the same node: the last one wins.
	capture := make([]string, len(src))
	root, names := tree.RootNode(), q.CaptureNames()
	cursor.SetByteRange(root.StartByte(), root.EndByte())
	// last is the node of the last capture, and lastName its name
	var last transit.Node
	var lastName string
	for m, i := range cursor.Captures(ctx, q, root, src) {
		c := m.Captures[i]
		name := names[c.Index]
		if strings.HasPrefix(name, "_") {
			// the name of a predicate, not of a style
			continue
		}
		if l.keep[lastName] && c.Node.Equal(last) {
			continue
		}
		last, lastName = c.Node, name
		if l.rename != nil {
			if name = l.rename(c.Node, name, src); name == "" {
				continue
			}
		}
		end := min(c.Node.EndByte(), len(capture))
		if name == "type" && l.names[0] != "rust" && builtinTypes[string(src[c.Node.StartByte():end])] {
			name = "type.builtin"
		}
		for j := c.Node.StartByte(); j < end; j++ {
			// Shiki colors the key of a JSON object apart from a string
			if name == "string" && capture[j] == "string.special.key" {
				continue
			}
			capture[j] = name
		}
	}
	var b strings.Builder
	for start := 0; start < len(src); {
		end := start + 1
		for end < len(src) && capture[end] == capture[start] {
			end++
		}
		text := html.EscapeString(string(src[start:end]))
		if css := captureCSS(style, l, capture[start]); css != "" {
			b.WriteString(`<span style="` + css + `">` + text + `</span>`)
		} else {
			b.WriteString(text)
		}
		start = end
	}
	return b.String(), nil
}

// shikiColors maps a capture name of transit to the color that Shiki gives
// the same token with its theme github-light-default, where the style
// "github" of transit colors it in another way (D70, D73). The review looks
// up a capture name as styles.Style.Lookup does: the whole name, then each
// shorter prefix by dots. A capture without a prefix here keeps the color of
// the style. An empty color leaves the token in the color of the text.
//
// The colors of Shiki come from its scopes of TextMate, which depend on the
// grammar. The table follows them where most languages agree: Shiki colors
// an operator like a keyword, the names of functions purple, the names of
// types brown, the built-in values and this blue, the escapes of a string
// red and the references to a variable black. A language can give other
// colors in codeLanguage.colors, and codeLanguage.rename can tell apart the
// tokens that a query of transit captures with one name, where Shiki colors
// them by their context.
var shikiColors = map[string]string{
	"comment":            "#6e7781",
	"operator":           "#cf222e",
	"keyword.operator":   "#cf222e",
	"keyword.directive":  "#cf222e",
	"preproc":            "#cf222e",
	"custom_directive":   "#cf222e",
	"function":           "#8250df",
	"method":             "#8250df",
	"constructor":        "#8250df",
	"decorator":          "#8250df",
	"special":            "#8250df",
	"module.builtin":     "#8250df",
	"boolean":            "#0550ae",
	"constant.builtin":   "#0550ae",
	"constant.language":  "#0550ae",
	"constant.null":      "#0550ae",
	"variable.builtin":   "#0550ae",
	"parameter.builtin":  "#0550ae",
	"type":               "#953800",
	"type.builtin":       "#cf222e",
	"variable":           "#1f2328",
	"variable.parameter": "#953800",
	"parameter":          "#953800",
	"escape":             "#cf222e",
	"string.escape":      "#cf222e",
	"string.special.key": "#116329",
	"tag":                "#116329",
	"tag.attribute":      "#0550ae",
	"label":              "#953800",
}

// builtinTypes are the names of the types that the languages of the review
// define. The queries of transit capture them as any other type, and Shiki
// colors them like a keyword, where it colors the type of a program brown.
var builtinTypes = map[string]bool{
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true,
	"string": true, "bool": true, "byte": true, "rune": true, "error": true, "any": true,
	"char": true, "short": true, "long": true, "float": true, "double": true, "void": true,
	"signed": true, "unsigned": true, "size_t": true, "number": true, "boolean": true,
	"object": true, "symbol": true, "bigint": true, "never": true, "unknown": true,
}

// shikiColor returns the color of Shiki for a capture name of the language
// l, if l.colors or shikiColors holds one. It looks up the whole name, then
// each shorter prefix by dots, in l.colors and then in shikiColors.
func shikiColor(l *codeLanguage, name string) (string, bool) {
	for _, m := range []map[string]string{l.colors, shikiColors} {
		for n := name; ; {
			if c, ok := m[n]; ok {
				return c, true
			}
			i := strings.LastIndexByte(n, '.')
			if i < 0 {
				break
			}
			n = n[:i]
		}
	}
	return "", false
}

// captureCSS returns the declarations of the style of a capture name of the
// language l, or "" for no capture name or a capture without a style.
func captureCSS(style *styles.Style, l *codeLanguage, name string) string {
	if name == "" {
		return ""
	}
	if c, ok := shikiColor(l, name); ok {
		return "color: " + c
	}
	e := style.Lookup(name)
	var decls []string
	if e.Fg.IsSet() {
		r, g, b := e.Fg.RGB()
		decls = append(decls, fmt.Sprintf("color: #%02x%02x%02x", r, g, b))
	}
	if e.Bold {
		decls = append(decls, "font-weight: bold")
	}
	if e.Italic {
		decls = append(decls, "font-style: italic")
	}
	if e.Underline {
		decls = append(decls, "text-decoration: underline")
	}
	return strings.Join(decls, "; ")
}

// The rename functions below follow the colors that Shiki gives with its
// theme github-light-default, as the test TestHighlightShiki records them.
// The grammars of TextMate that Shiki uses color a name by its place, where
// the queries of transit color it by its spelling.

// fieldIs reports whether n is the child of p in the field name.
func fieldIs(p transit.Node, name string, n transit.Node) bool {
	c, ok := p.ChildByFieldName(name)
	return ok && c.Equal(n)
}

// inside reports whether n has an ancestor of the kind kind.
func inside(n transit.Node, kind string) bool {
	for p, ok := n.Parent(); ok; p, ok = p.Parent() {
		if p.Kind() == kind {
			return true
		}
	}
	return false
}

// allCaps matches a name in capitals, which the grammar of JavaScript of
// Shiki colors as a constant.
var allCaps = regexp.MustCompile(`^[A-Z][A-Z\d_$]*$`)

// pythonTypes are the built-in types of Python, which Shiki colors blue in
// a type hint.
var pythonTypes = map[string]bool{
	"bool": true, "bytearray": true, "bytes": true, "complex": true, "dict": true, "float": true,
	"frozenset": true, "int": true, "list": true, "memoryview": true, "object": true, "range": true,
	"set": true, "str": true, "tuple": true, "type": true,
}

// pythonCapture renames the captures of Python. Shiki colors the name of a
// class brown and each name in its list of base classes blue. It colors a
// call of a function, such as Foo(x), a class in a type hint and any other
// reference to a class in the color of the text. The query of transit
// colors a name with a capital letter as a constructor, a call as a
// function and a type hint as a type. Shiki also colors -> in the color of
// the text.
func pythonCapture(n transit.Node, name string, src []byte) string {
	switch n.Kind() {
	case "->":
		return ""
	case "identifier":
	default:
		return name
	}
	p, ok := n.Parent()
	if !ok {
		return name
	}
	// a base class, such as a.Base or metaclass=M in class C(a.Base, metaclass=M)
	for q := p; ; {
		if k := q.Kind(); k == "argument_list" {
			if g, ok := q.Parent(); ok && g.Kind() == "class_definition" {
				return "type.inherited"
			}
			break
		} else if k != "attribute" && k != "keyword_argument" {
			break
		}
		if q, ok = q.Parent(); !ok {
			break
		}
	}
	switch {
	case p.Kind() == "class_definition" && fieldIs(p, "name", n):
		return "type"
	case p.Kind() == "type" && pythonTypes[n.Text(src)]:
		return "type.builtin"
	case name == "constructor", name == "function" && p.Kind() == "call", p.Kind() == "type":
		return "variable"
	}
	return name
}

// javascriptCapture renames the captures of JavaScript. Shiki colors the
// name of a class and the right side of instanceof brown, the class after
// extends blue, and the class of new purple. It colors a name in capitals
// and the name of a const blue, as a constant, and any other reference to
// a class, and console, in the color of the text. The query of transit
// colors each name with a capital letter as a constructor, and console as
// a built-in variable.
func javascriptCapture(n transit.Node, name string, src []byte) string {
	k := n.Kind()
	if k != "identifier" && k != "property_identifier" {
		return name
	}
	p, ok := n.Parent()
	if !ok {
		return name
	}
	switch pk := p.Kind(); {
	case (pk == "class_declaration" || pk == "class") && fieldIs(p, "name", n):
		return "type"
	case pk == "class_heritage":
		return "type.inherited"
	case pk == "member_expression":
		g, ok := p.Parent()
		switch {
		case !ok:
		case g.Kind() == "class_heritage" && fieldIs(p, "property", n):
			// React.Component
			return "type.inherited"
		case g.Kind() == "class_heritage":
			return "type"
		case g.Kind() == "new_expression" && fieldIs(g, "constructor", p) && fieldIs(p, "property", n):
			// new Foo.Bar()
			return "constructor"
		}
	case pk == "binary_expression" && fieldIs(p, "right", n):
		if op, ok := p.ChildByFieldName("operator"); ok && op.Kind() == "instanceof" {
			return "type"
		}
	case pk == "new_expression" && fieldIs(p, "constructor", n):
		return "constructor"
	case pk == "variable_declarator" && name == "variable" && fieldIs(p, "name", n):
		if g, ok := p.Parent(); ok && g.Kind() == "lexical_declaration" {
			if c, ok := g.Child(0); ok && c.Kind() == "const" {
				return "constant"
			}
		}
	}
	if name == "variable.builtin" && n.Text(src) == "console" {
		return "variable"
	}
	if name == "constructor" {
		if allCaps.MatchString(n.Text(src)) {
			return "constant"
		}
		return "variable"
	}
	return name
}

// bashBuiltins are the commands that the shell runs itself, which Shiki
// colors blue. It colors the name of any other command brown.
var bashBuiltins = map[string]bool{
	"alias": true, "bg": true, "bind": true, "break": true, "builtin": true, "caller": true, "cd": true,
	"command": true, "compgen": true, "complete": true, "continue": true, "declare": true, "dirs": true,
	"disown": true, "echo": true, "enable": true, "eval": true, "exec": true, "exit": true, "false": true,
	"fc": true, "fg": true, "getopts": true, "hash": true, "help": true, "history": true, "jobs": true,
	"kill": true, "let": true, "local": true, "logout": true, "mapfile": true, "popd": true, "printf": true,
	"pushd": true, "pwd": true, "read": true, "readarray": true, "readonly": true, "return": true, "set": true,
	"shift": true, "shopt": true, "source": true, "suspend": true, "test": true, "times": true, "trap": true,
	"true": true, "type": true, "typeset": true, "ulimit": true, "umask": true, "unalias": true, "wait": true,
}

// bashCapture renames the captures of bash. Shiki colors the $ of a
// variable with the variable: $HOME in the color of the text, and a special
// variable, such as $1 or $@, brown, or blue inside a string. It colors ${
// and } in the color of the text, or of the string around them, the name of
// a command brown, or blue for a command of the shell itself, and && in the
// color of the text.
func bashCapture(n transit.Node, name string, src []byte) string {
	switch n.Kind() {
	case "$", "special_variable_name", "variable_name":
		p, ok := n.Parent()
		if !ok || p.Kind() != "simple_expansion" {
			return name
		}
		v, ok := p.NamedChild(0)
		if !ok || v.Kind() != "special_variable_name" && strings.Trim(v.Text(src), "0123456789") != "" {
			return name
		}
		if inside(n, "string") {
			return "variable.builtin"
		}
		return "variable.parameter"
	case "&&":
		return ""
	case "expansion":
		if name == "embedded" && inside(n, "string") {
			return ""
		}
	case "${", "}":
		if name == "punctuation.special" {
			return ""
		}
	case "command_name":
		if bashBuiltins[n.Text(src)] {
			return "function.builtin"
		}
		return "function.call"
	}
	return name
}
