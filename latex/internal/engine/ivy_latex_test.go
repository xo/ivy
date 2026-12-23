package engine

import (
	"slices"
	"strings"
	"testing"
)

// indentedLine reports whether the line of page 0 of doc that starts with
// the character ch starts with the box of \parindent, and whether it found
// the line.
func indentedLine(doc *Doc, ch rune) (indented, found bool) {
	var walk func(b *boxNode) (bool, bool)
	walk = func(b *boxNode) (bool, bool) {
		for i, n := range b.list {
			switch c := n.(type) {
			case charNode:
				if c.ch == ch && i <= 1 && b.kind == hbox {
					_, box := b.list[0].(*boxNode)
					return i == 1 && box, true
				}
			case *boxNode:
				if ok, found := walk(c); found {
					return ok, true
				}
			}
		}
		return false, false
	}
	return walk(doc.pages[0])
}

func TestIvyEndpe(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
Before the list.
\begin{itemize}\item One.\end{itemize}
Xafter the list, in the same paragraph.
\begin{itemize}\item Two.\end{itemize}

Yafter a blank line.
\begin{verbatim}
Code.
\end{verbatim}
Zafter the verbatim.
\end{document}`, goFaces)
	// the text right after the list goes on without an indent, and a blank
	// line starts an indented paragraph
	tests := []struct {
		ch   rune
		want bool
	}{
		{'B', true},
		{'X', false},
		{'Y', true},
		{'Z', false},
	}
	for _, test := range tests {
		indented, found := indentedLine(doc, test.ch)
		if !found {
			t.Fatalf("expected a line that starts with %q", test.ch)
		}
		if indented != test.want {
			t.Errorf("expected the line of %q indented %t, got %t", test.ch, test.want, indented)
		}
	}
}

func TestIvyLogos(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}\LaTeX\end{document}`, goFaces)
	r := drawPage(t, doc, 0)
	var sizeL, sizeA float32
	for i, s := range r.text {
		switch {
		case strings.HasPrefix(s, "L"):
			sizeL = r.size[i]
		case s == "A":
			sizeA = r.size[i]
		}
	}
	if sizeL == 0 || sizeA == 0 || sizeA >= sizeL {
		t.Errorf("expected a small A after the L, got: %q %v", r.text, r.size)
	}
}

func TestIvyPageNumbers(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\pagestyle{plain}\begin{document}
\pagenumbering{roman}A\newpage B\newpage
\pagenumbering{arabic}C\newpage D\newpage\setcounter{page}{7}E
\end{document}`, goFaces)
	want := []string{"i", "ii", "1", "2", "7"}
	if doc.PageCount() != len(want) {
		t.Fatalf("expected %d pages, got %d", len(want), doc.PageCount())
	}
	for i, w := range want {
		r := drawPage(t, doc, i)
		if len(r.text) == 0 || r.text[len(r.text)-1] != w {
			t.Errorf("expected the number %q on page %d, got: %q", w, i+1, r.text)
		}
	}
}

func TestIvyNoBlankPage(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
A\newpage\thispagestyle{empty}\markboth{x}{y}\clearpage B
\end{document}`, goFaces)
	if n := doc.PageCount(); n != 2 {
		t.Errorf("expected 2 pages, got %d", n)
	}
}

func TestIvyFancyLeftmark(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\usepackage{fancyhdr}
\pagestyle{fancy}\fancyhf{}\fancyhead[L]{\leftmark}\fancyfoot[C]{\thepage}
\renewcommand{\footrulewidth}{0.4pt}
\begin{document}\makeatletter\sectionmark{Alpha}Text.\newpage More text.\end{document}`, goFaces)
	r := drawPage(t, doc, 1)
	if !slices.ContainsFunc(r.text, func(s string) bool { return strings.Contains(s, "ALPHA") }) {
		t.Errorf("expected the mark of the section in the head, got: %q", r.text)
	}
}

func TestIvyBabelProvide(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\usepackage{babel}\babelprovide[import,main]{french}
\begin{document}\contentsname. \chaptername.\end{document}`, goFaces)
	r := drawPage(t, doc, 0)
	if !strings.Contains(strings.Join(r.text, " "), "mati") {
		t.Errorf("expected the French name of the contents, got: %q", r.text)
	}
}

func TestIvyOpenBox(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\begin{proof}A proof.\end{proof}
\end{document}`, goFaces)
	list := drawPage(t, doc, 0).String()
	// the open box is four rules, where a filled square is one
	if n := strings.Count(list, "fill"); n < 4 {
		t.Errorf("expected the four rules of the open box, got:\n%s", list)
	}
}

// TestIvyFootnoteLeading makes sure that the lines of a note take the
// \baselineskip of \footnotesize, and not the one of the text.
func TestIvyFootnoteLeading(t *testing.T) {
	t.Parallel()
	class := []byte(`\ProvidesClass{article}
\renewcommand\footnotesize{\@setfontsize\footnotesize{8pt}{9.5}}
\renewcommand\@makefntext[1]{\parindent 1em\noindent\hbox to 1.8em{\hss\@makefnmark}#1}`)
	doc, err := Compile(t.Context(), []byte(`\documentclass{article}\begin{document}
Body.\footnote{Xone\\Ytwo}
\end{document}`), RunOptions{
		Faces:   latinModern(t),
		Resolve: func(name string) ([]byte, bool) { return class, name == "article.cls" },
	})
	if err != nil {
		t.Fatal(err)
	}
	gs := drawGlyphs(t, doc, 0)
	x, y := findGlyph(t, gs, "X"), findGlyph(t, gs, "Y")
	if d := y.y - x.y; !near(d, 9.5, 0.25) {
		t.Errorf("expected the lines of the note 9.50 apart, got %.2f", d)
	}
}

// TestIvyAmSLogo makes sure that \AmS sets its three letters.
func TestIvyAmSLogo(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}\AmS-\LaTeX\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	if len(gs) < 8 {
		t.Errorf("expected the logo of the AMS before the one of LaTeX, got: %q", glyphText(gs))
	}
}

// TestIvyFloatPage makes sure that deferred floats that fill
// \floatpagefraction of a page make a page of floats, before any of them
// goes on top of a page of text.
func TestIvyFloatPage(t *testing.T) {
	t.Parallel()
	// the figures of a class float, as in article.cls
	class := []byte(`\ProvidesClass{article}
\def\figure{\@float{figure}}\def\endfigure{\end@float}`)
	// the first figure goes on top of the first page, and the two others
	// do not fit in \topfraction with it, so they wait for the next page
	src := `\documentclass{article}\begin{document}
\begin{figure}\rule{1pt}{8cm}\caption{One}\end{figure}
\begin{figure}\rule{1pt}{8cm}\caption{Two}\end{figure}
\begin{figure}\rule{1pt}{8cm}\caption{Three}\end{figure}
` + strings.Repeat("Alpha.\n\n", 46) + `Zulu.
\end{document}`
	doc, err := Compile(t.Context(), []byte(src), RunOptions{
		Faces:   latinModern(t),
		Resolve: func(name string) ([]byte, bool) { return class, name == "article.cls" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := doc.PageCount(); n < 3 {
		t.Fatalf("expected three pages, got %d", n)
	}
	gs := drawGlyphs(t, doc, 1)
	if _, ok := find(gs, 0, "T"); !ok {
		t.Errorf("expected both figures on the second page, got: %q", glyphText(gs))
	}
	if _, ok := find(gs, 0, "A"); ok {
		t.Errorf("expected a page of floats, got the text: %q", glyphText(gs))
	}
}

// TestIvyHereFloat makes sure that a heading after a figure[h] adds its
// space to \intextsep, as pdfLaTeX does, and that a figure[h] at the top
// of a page keeps the larger of the two, as a figure[H] does.
func TestIvyHereFloat(t *testing.T) {
	t.Parallel()
	// the figures and the sections of article.cls
	class := []byte(`\ProvidesClass{article}\@ifundefined{c@section}{\newcounter{section}}{}
\def\section{\@startsection{section}{1}{\z@}{-3.5ex \@plus -1ex \@minus -.2ex}%
{2.3ex \@plus.2ex}{\normalfont\Large\bfseries}}
\def\figure{\@float{figure}}\def\endfigure{\end@float}`)
	heading := func(place, before string) float32 {
		doc, err := Compile(t.Context(), []byte(`\documentclass{article}\begin{document}
`+before+`\begin{figure}[`+place+`]\rule{1pt}{1cm}\end{figure}
\section{Zed}
Bravo.
\end{document}`), RunOptions{
			Faces:   latinModern(t),
			Resolve: func(name string) ([]byte, bool) { return class, name == "article.cls" },
		})
		if err != nil {
			t.Fatal(err)
		}
		return findGlyph(t, drawGlyphs(t, doc, 0), "Z").y
	}
	// \intextsep is 12pt, and the \addvspace of \section is 3.5ex
	if d := heading("h", "Alpha.\n") - heading("H", "Alpha.\n"); !near(d, 12, 0.5) {
		t.Errorf("expected the heading after a figure[h] 12pt below the one after a figure[H], got %.2f", d)
	}
	if d := heading("h", "") - heading("H", ""); !near(d, 0, 0.5) {
		t.Errorf("expected the heading after a figure[h] at the top of the page where it is after a figure[H], got %.2f", d)
	}
}

// TestIvyDisplayFirstRow makes sure that the engine sets a display as
// pdfLaTeX sets it. After the text of a paragraph, a gather takes the space
// of an equation, and a multline has \jot more. In vertical mode, TeX starts
// an empty paragraph, and the display below it takes the short skips.
func TestIvyDisplayFirstRow(t *testing.T) {
	t.Parallel()
	// place returns the y of the line after the display env.
	place := func(env, before string) float32 {
		doc := ivyCompile(t, `\documentclass{article}\usepackage{amsmath}\begin{document}
\abovedisplayskip10pt\belowdisplayskip10pt
\abovedisplayshortskip0pt\belowdisplayshortskip6pt
`+before+`\begin{`+env+`}Y = 2\end{`+env+`}
Zed.
\end{document}`, latinModern(t))
		gs := drawGlyphs(t, doc, 0)
		return findGlyph(t, gs, "Z").y
	}
	// a last line that fills the measure, so that the display takes the
	// long skips
	const text = "Alpha\\hfill Bravo.\n"
	eq := place("equation*", text)
	if y := place("gather*", text); !near(y, eq, 0.5) {
		t.Errorf("expected the line after a gather* at %.2f, as after an equation*, got %.2f", eq, y)
	}
	if y := place("multline*", text); !near(y-eq, 3, 0.5) {
		t.Errorf("expected the line after a multline* 3pt below the line after an equation*, got %.2f", y-eq)
	}
	// The empty line gives 12pt, and the short skips 14pt less.
	if y := place("equation*", text+"\n"); !near(y-eq, -2, 0.5) {
		t.Errorf("expected the line after an equation* in vertical mode 2pt above the line after one in a paragraph, got %.2f", y-eq)
	}
}
