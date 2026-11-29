package engine

import (
	"strings"
	"testing"
)

// glyphText joins the text of the glyphs gs.
func glyphText(gs []glyph) string {
	var b strings.Builder
	for _, g := range gs {
		b.WriteString(g.text)
	}
	return b.String()
}

// findGlyph returns the first glyph of gs whose text is text.
func findGlyph(t *testing.T, gs []glyph, text string) glyph {
	t.Helper()
	i, ok := find(gs, 0, text)
	if !ok {
		t.Fatalf("expected the glyph %q, got: %q", text, glyphText(gs))
	}
	return gs[i]
}

// findGlue reports whether the tree of boxes b holds the glue g.
func findGlue(b *boxNode, g glueSpec) bool {
	for _, n := range b.list {
		switch c := n.(type) {
		case glueNode:
			if c.spec.width == g.width && c.spec.stretch == g.stretch && c.spec.shrink == g.shrink {
				return true
			}
		case *boxNode:
			if findGlue(c, g) {
				return true
			}
		}
	}
	return false
}

// TestIvyShortVerb makes sure that the class ltxguide sets the text
// between two bars as \verb does, and that the text is not run as TeX.
func TestIvyShortVerb(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{ltxguide}\begin{document}
Set |\input@path| and |\setlength{\textwidth}{1pt}| here, and
\textit{|a.cfg|} too.
\end{document}`, latinModern(t))
	text := glyphText(drawGlyphs(t, doc, 0))
	for _, want := range []string{`\input@path`, `\setlength{\textwidth}{1pt}`, "a.cfg", "here,"} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q on the page, got: %q", want, text)
		}
	}
}

// TestIvyLtxguideParagraphs makes sure that a paragraph of the class
// ltxguide has no indent and a \medskipamount above it.
func TestIvyLtxguideParagraphs(t *testing.T) {
	t.Parallel()
	// a class article of its own, so that the class ltxguide runs after it
	article := []byte(`\ProvidesClass{article}\setlength\parindent{15pt}
\setlength\parskip{0pt plus 1pt}\setlength\medskipamount{6pt plus 2pt minus 2pt}`)
	resolve := func(name string) ([]byte, bool) {
		return article, name == "article.cls"
	}
	doc, err := Compile(t.Context(), []byte(`\documentclass{ltxguide}\begin{document}
Alpha.

Bravo.
\end{document}`), RunOptions{Faces: latinModern(t), Resolve: resolve})
	if err != nil {
		t.Fatal(err)
	}
	gs := drawGlyphs(t, doc, 0)
	a, b := findGlyph(t, gs, "A"), findGlyph(t, gs, "B")
	if a.x != b.x {
		t.Errorf("expected both paragraphs at the margin %.2f, got Bravo at %.2f", a.x, b.x)
	}
	// \baselineskip 12pt and \parskip 6pt plus 2pt minus 2pt
	if d := b.y - a.y; !near(d, 18, 2.5) {
		t.Errorf("expected 18pt between the paragraphs, got %.2f", d)
	}
}

// TestIvyUnnumberedContents makes sure that a section without a number of
// \setcounter{secnumdepth}{0} is in the contents, as in LaTeX.
func TestIvyUnnumberedContents(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\setcounter{secnumdepth}{0}\begin{document}
\tableofcontents
\section{Alpha}
Text.
\end{document}`, goFaces)
	text := strings.Join(drawPage(t, doc, 0).text, " ")
	if n := strings.Count(text, "Alpha"); n != 2 {
		t.Errorf("expected Alpha in the contents and in the heading, got %d in: %q", n, text)
	}
}

// TestIvyNegatedSkip makes sure that -\skip negates the stretch and the
// shrink of the skip, as scan_glue does.
func TestIvyNegatedSkip(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\hsize=100pt \skip0=3pt plus 2pt minus 1pt \skip2=-\skip0
A\par\vskip\skip2 B\par\bye`, goFaces)
	want := glueSpec{width: -3 * unity, stretch: -2 * unity, shrink: -unity}
	if !findGlue(doc.pages[0], want) {
		t.Errorf("expected the glue -3pt plus -2pt minus -1pt on the page")
	}
}

// TestIvyThanksMark makes sure that the mark of \thanks is in the title,
// and that its note has the same mark.
func TestIvyThanksMark(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\title{Title}
\author{Author\thanks{Note.}}\date{}
\begin{document}\maketitle
Body.
\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	author, body := findGlyph(t, gs, "A"), findGlyph(t, gs, "B")
	var marks []glyph
	for _, g := range gs {
		if g.text == "*" || g.text == "∗" {
			marks = append(marks, g)
		}
	}
	if len(marks) != 2 {
		t.Fatalf("expected two marks, got %d in: %q", len(marks), glyphText(gs))
	}
	if !near(marks[0].y, author.y, 8) || marks[0].y >= body.y {
		t.Errorf("expected the mark on the line of the author at %.2f, got %.2f", author.y, marks[0].y)
	}
	if marks[1].y <= body.y {
		t.Errorf("expected the note below the body, got the mark at %.2f", marks[1].y)
	}
}

// TestIvyListAfterSkip makes sure that a list after a skip larger than its
// \topsep adds no space and no \parskip, as \@item does.
func TestIvyListAfterSkip(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\setlength{\parskip}{6pt}
Alpha.\par\vskip 20pt
\begin{center}Bravo.\end{center}
\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	a, b := findGlyph(t, gs, "A"), findGlyph(t, gs, "B")
	// the 20pt and \baselineskip 12pt
	if d := b.y - a.y; !near(d, 32, 1.5) {
		t.Errorf("expected 32pt between the lines, got %.2f", d)
	}
}

// TestIvyTheoremAfterHeading makes sure that a theorem right after a
// heading adds no skip, and that a blank line after the head of a theorem
// ends no paragraph.
func TestIvyTheoremAfterHeading(t *testing.T) {
	t.Parallel()
	const src = `\documentclass{article}\newtheorem{thm}{Theorem}\begin{document}
\section{Head}\label{s:head}
\begin{thm}

Xbody.
\end{thm}
\end{document}`
	// a \section of \@startsection, as in article.cls
	article := []byte(`\ProvidesClass{article}\@ifundefined{c@section}{\newcounter{section}}{}
\def\section{\@startsection{section}{1}{\z@}{-3.5ex \@plus -1ex \@minus -.2ex}%
{2.3ex \@plus.2ex}{\normalfont\Large\bfseries}}`)
	compile := func(src string) []glyph {
		doc, err := Compile(t.Context(), []byte(src), RunOptions{
			Faces:   latinModern(t),
			Resolve: func(name string) ([]byte, bool) { return article, name == "article.cls" },
		})
		if err != nil {
			t.Fatal(err)
		}
		return drawGlyphs(t, doc, 0)
	}
	gs := compile(src)
	head, x := findGlyph(t, gs, "T"), findGlyph(t, gs, "X")
	if head.y != x.y {
		t.Errorf("expected the body on the line of the head at %.2f, got %.2f", head.y, x.y)
	}
	// the theorem starts where a paragraph after the heading starts
	gs2 := compile(strings.NewReplacer(`\begin{thm}`, "", `\end{thm}`, "").Replace(src))
	h, h2, x2 := findGlyph(t, gs, "H"), findGlyph(t, gs2, "H"), findGlyph(t, gs2, "X")
	if d1, d2 := head.y-h.y, x2.y-h2.y; !near(d1, d2, 0.5) {
		t.Errorf("expected the theorem %.2f below the heading, as a paragraph, got %.2f", d2, d1)
	}
}

// TestIvyVerbatimSize makes sure that a verbatim environment takes the
// size in force.
func TestIvyVerbatimSize(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\begin{footnotesize}
\begin{verbatim}
Xverb
\end{verbatim}
\end{footnotesize}
\end{document}`, latinModern(t))
	if x := findGlyph(t, drawGlyphs(t, doc, 0), "X"); x.size != 8 {
		t.Errorf("expected the verbatim at 8pt, got %.2f", x.size)
	}
}

func TestReplaceHdotsfor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src, exp string
		ok       bool
	}{
		{`a\\\hdotsfor[2]{4}\\b`, `a\\\cdots&\cdots&\cdots&\cdots\\b`, true},
		{`\hdotsfor3`, `\cdots&\cdots&\cdots`, true},
		{`\hdotsforx`, `\hdotsforx`, false},
		{`\hdotsfor{x}`, ``, false},
	}
	for _, test := range tests {
		got, ok := replaceHdotsfor(test.src)
		if ok != test.ok || ok && got != test.exp {
			t.Errorf("replaceHdotsfor(%q): expected %q %t, got %q %t", test.src, test.exp, test.ok, got, ok)
		}
	}
}
