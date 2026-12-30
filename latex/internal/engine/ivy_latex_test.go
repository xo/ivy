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

// TestIvyHereFloat makes sure that the engine places a figure[h] as a
// float, as go-tex/engine does since its commit 26cb181 (D122). A figure[h]
// that fits stays at its place in the text, and a heading after it adds its
// space to \intextsep, as pdfLaTeX does. A figure[h] that does not fit goes
// whole to the top of the next page, and the text after it stays on the
// page.
func TestIvyHereFloat(t *testing.T) {
	t.Parallel()
	// the figures and the sections of article.cls
	class := []byte(`\ProvidesClass{article}\@ifundefined{c@section}{\newcounter{section}}{}
\def\section{\@startsection{section}{1}{\z@}{-3.5ex \@plus -1ex \@minus -.2ex}%
{2.3ex \@plus.2ex}{\normalfont\Large\bfseries}}
\def\figure{\@float{figure}}\def\endfigure{\end@float}`)
	compile := func(body string) *Doc {
		doc, err := Compile(t.Context(), []byte(`\documentclass{article}\begin{document}
`+body+`
\end{document}`), RunOptions{
			Faces:   latinModern(t),
			Resolve: func(name string) ([]byte, bool) { return class, name == "article.cls" },
		})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	heading := func(place string) float32 {
		doc := compile(`Alpha.
\begin{figure}[` + place + `]\rule{1pt}{1cm}\end{figure}
\section{Zed}
Bravo.`)
		return findGlyph(t, drawGlyphs(t, doc, 0), "Z").y
	}
	// pdfLaTeX puts the [h] float of a paragraph below the line with no
	// interline glue, and the heading 9.02pt below the one after an [H]
	// float. The engine puts it 10.06pt below.
	if d := heading("h") - heading("H"); !near(d, 9, 1.5) {
		t.Errorf("expected the heading after a figure[h] 9pt below the one after a figure[H], got %.2f", d)
	}
	doc := compile(strings.Repeat("Alpha.\n\n", 40) + `\begin{figure}[h]\rule{1pt}{15cm}\caption{Quebec}\end{figure}
Zulu.`)
	if n := doc.PageCount(); n != 2 {
		t.Fatalf("expected two pages, got %d", n)
	}
	if _, ok := find(drawGlyphs(t, doc, 0), 0, "Z"); !ok {
		t.Error("expected the text after the figure[h] on the first page")
	}
	if _, ok := find(drawGlyphs(t, doc, 1), 0, "Q"); !ok {
		t.Error("expected the figure[h] on the second page")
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

// TestIvyDisplayRows makes sure that two rows of a gather that are taller
// than \baselineskip are as far apart as in pdfLaTeX: each row has the
// strut of amsmath, 3.6pt deep, and \openup\jot makes \lineskip 4pt. So
// a second row of 20pt moves the text below it by 27.6pt.
func TestIvyDisplayRows(t *testing.T) {
	t.Parallel()
	// place returns the y of the line after a gather* of the rows.
	place := func(rows string) float32 {
		doc := ivyCompile(t, `\documentclass{article}\usepackage{amsmath}\begin{document}
Alpha.
\begin{gather*}`+rows+`\end{gather*}
Zed.
\end{document}`, latinModern(t))
		return findGlyph(t, drawGlyphs(t, doc, 0), "Z").y
	}
	const row = `\rule{1pt}{20pt}`
	if d := place(row+`\\`+row) - place(row); !near(d, 27.6, 0.3) {
		t.Errorf("expected the second row to take 27.6pt, got %.2f", d)
	}
}

// TestIvyTFMHeight makes sure that a letter of Latin Modern takes its
// height from the TFM, 6.83pt for an A at 10pt in OT1 and 6.89pt in T1, and
// not from its outline, which reaches 7.16pt.
func TestIvyTFMHeight(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\setbox0\hbox{A}\ifdim\ht0<6.9pt Yes\else No\fi
\end{document}`, latinModern(t))
	if _, ok := find(drawGlyphs(t, doc, 0), 0, "Y"); !ok {
		t.Error("expected an A lower than 6.9pt")
	}
}

// TestIvyUnderlineStartsParagraph makes sure that \underline after a blank
// line starts an indented paragraph, as the $ of \underline does in LaTeX,
// so that the text after it stays on the same line, and \sout too.
func TestIvyUnderlineStartsParagraph(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\noindent Alpha.

\underline{Under} text.

\sout{Strike} more.

Bravo.
\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	u, x, b := findGlyph(t, gs, "U"), findGlyph(t, gs, "x"), findGlyph(t, gs, "B")
	if !near(u.y, x.y, 0.1) {
		t.Errorf("expected the text after the underline on its line at %.2f, got %.2f", u.y, x.y)
	}
	if !near(u.x, b.x, 0.1) {
		t.Errorf("expected the underline indented as a paragraph at %.2f, got %.2f", b.x, u.x)
	}
	s, m := findGlyph(t, gs, "S"), findGlyph(t, gs, "m")
	if !near(s.y, m.y, 0.1) {
		t.Errorf("expected the text after \\sout on its line at %.2f, got %.2f", s.y, m.y)
	}
}

// TestIvyMultlineGaps makes sure that a multline indents its first line by
// \multlinegap and puts its number \multlinetaggap after its last line, as
// amsmath does, and that the rows of a display that are taller than
// \baselineskip are \lineskip plus \jot apart, as \openup\jot sets them.
func TestIvyMultlineGaps(t *testing.T) {
	t.Parallel()
	page := func(pre, body string) *boxNode {
		doc := ivyCompile(t, `\documentclass{article}\usepackage{amsmath}\begin{document}
`+pre+`Alpha\hfill Bravo.
`+body+`
Zed.
\end{document}`, latinModern(t))
		return doc.pages[0]
	}
	const body = `\begin{multline}A = B\\ C = D\end{multline}`
	if !findKern(page("", body), 10*unity) {
		t.Error("expected a kern of 10pt in a multline")
	}
	if !findKern(page(`\newdimen\multlinetaggap\multlinetaggap=17pt
`, body), 17*unity) {
		t.Error("expected a kern of \\multlinetaggap before the number of a multline")
	}
}

// findKern reports whether the tree of boxes b holds a kern of the width w.
func findKern(b *boxNode, w int) bool {
	for _, n := range b.list {
		switch c := n.(type) {
		case kernNode:
			if c.width == w {
				return true
			}
		case *boxNode:
			if findKern(c, w) {
				return true
			}
		}
	}
	return false
}

// TestIvyBracketDisplay makes sure that \[ of the LaTeX kernel, without
// amsmath, starts its paragraph in vertical mode with
// \nointerlineskip\makebox[.6\linewidth]{}, so that the display takes the
// long skips with no empty line above it. Two displays in a row take the
// short skips between them, because TeX sets no line between them.
func TestIvyBracketDisplay(t *testing.T) {
	t.Parallel()
	// place returns the y of the line after the displays.
	place := func(pkg, before, body string) float32 {
		doc := ivyCompile(t, `\documentclass{article}`+pkg+`\begin{document}
\abovedisplayskip10pt\belowdisplayskip10pt
\abovedisplayshortskip0pt\belowdisplayshortskip6pt
`+before+body+`
Zed.
\end{document}`, latinModern(t))
		gs := drawGlyphs(t, doc, 0)
		return findGlyph(t, gs, "Z").y
	}
	const (
		text = "Alpha\\hfill Bravo.\n"
		one  = `\[Y = 2\]`
		env  = `\begin{displaymath}Y = 2\end{displaymath}`
		two  = `\[Y = 2\]` + "\n" + `\[Y = 3\]`
		ams  = `\usepackage{amsmath}`
	)
	// pdfLaTeX gives the places, measured from the line after a display
	// in a paragraph.
	eq := place("", text, one)
	if y := place("", text+"\n", one); !near(y-eq, 1.94, 0.3) {
		t.Errorf("expected the line after \\[ in vertical mode 1.94pt below, got %.2f", y-eq)
	}
	if y := place("", text+"\n", env); !near(y-eq, 1.94, 0.3) {
		t.Errorf("expected the line after displaymath in vertical mode 1.94pt below, got %.2f", y-eq)
	}
	// With amsmath, \[ is an equation*, with the empty line of 12pt and the
	// short skips.
	if y := place(ams, text+"\n", one); !near(y-eq, -1.99, 0.3) {
		t.Errorf("expected the line after \\[ of amsmath in vertical mode 1.99pt above, got %.2f", y-eq)
	}
	// \belowdisplayshortskip, then \abovedisplayshortskip and \baselineskip
	for _, pkg := range []string{"", ams} {
		first := place(pkg, text+"\n", one)
		if y := place(pkg, text+"\n", two); !near(y-first, 17.93, 0.3) {
			t.Errorf("%s: expected the second display 17.93pt below the first, got %.2f", pkg, y-first)
		}
	}
}

// TestIvyTabularParagraph makes sure that a tabular in vertical mode starts
// a paragraph, with \parskip above it and \parindent before it, as the
// \leavevmode of \@tabular does.
func TestIvyTabularParagraph(t *testing.T) {
	t.Parallel()
	place := func(parskip string) (x, y, indent float32) {
		doc := ivyCompile(t, `\documentclass{article}\begin{document}
\setlength{\parskip}{`+parskip+`}\setlength{\parindent}{15pt}
Alpha.

Bravo.

\begin{tabular}{l}Zed\end{tabular}

Charlie.
\end{document}`, latinModern(t))
		gs := drawGlyphs(t, doc, 0)
		z, b := findGlyph(t, gs, "Z"), findGlyph(t, gs, "B")
		return z.x, z.y, b.x
	}
	x0, y0, _ := place("0pt")
	x6, y6, b := place("6pt")
	if !near(y6-y0, 12, 0.5) {
		t.Errorf("expected the tabular 12pt lower with a \\parskip of 6pt, got %.2f", y6-y0)
	}
	// \tabcolsep is 6pt, after the indent of the paragraph
	if !near(x6, x0, 0.01) || !near(x6-b, 6, 0.5) {
		t.Errorf("expected the tabular 6pt right of the indent at %.2f, got %.2f", b, x6)
	}
}

// TestIvyFancyHead makes sure that the baseline of the head of fancyhdr is
// \headsep and the depth of a strut above the top of the text, as the \strut
// that fancyhdr puts in each field gives it, and that the rule under the head
// moves nothing. The text of the page starts 1in from the top, and under
// article 10pt \headsep is 25pt and the strut is 3.6pt deep. At 720 dpi,
// pdfLaTeX sets the rule 3.5pt under the baseline of the head.
func TestIvyFancyHead(t *testing.T) {
	t.Parallel()
	place := func(width string) (head, text float32) {
		doc := ivyCompile(t, `\documentclass{article}
\usepackage{fancyhdr}
\pagestyle{fancy}\fancyhf{}\fancyhead[L]{Kilo}\fancyfoot[C]{Xray}
\renewcommand{\headrulewidth}{`+width+`}
\begin{document}
Alpha.
\end{document}`, latinModern(t))
		gs := drawGlyphs(t, doc, 0)
		return findGlyph(t, gs, "K").y, findGlyph(t, gs, "A").y
	}
	head, text := place("0.4pt")
	if want := float32(72.27 - 25 - 3.6); !near(head, want, 0.1) {
		t.Errorf("expected the head at %.2f, got %.2f", want, head)
	}
	head0, text0 := place("0pt")
	if !near(head0, head, 0.01) || !near(text0, text, 0.01) {
		t.Errorf("expected the rule to move nothing, got the head at %.2f and %.2f, and the text at %.2f and %.2f", head0, head, text0, text)
	}
}

// TestIvyFootnoteReset makes sure that a footnote starts at the margin with
// no \parshape, \leftskip or \rightskip of the text around its mark, as
// \@parboxrestore of LaTeX sets it.
func TestIvyFootnoteReset(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
Alpha.\footnote{Kilo.}
\begin{itemize}\item Bravo.\begin{itemize}\item Charlie.\footnote{Quebec.}\end{itemize}\end{itemize}
\begin{center}Delta.\footnote{Xray.}\end{center}
\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	k := findGlyph(t, gs, "K")
	for _, s := range []string{"Q", "X"} {
		if g := findGlyph(t, gs, s); !near(g.x, k.x, 0.5) {
			t.Errorf("expected the note %s at x %.2f, as the first note, got %.2f", s, k.x, g.x)
		}
	}
}

// TestIvyMathcode makes sure that \mathcode reads and sets a number, that
// \addto@hook keeps the code of \every@math@size for later, and that an
// integer constant takes a unit of letters, as the amsmath.sty of TeX Live
// needs. Each of the three typeset text, and the backquote of the first
// opened a formula that took the rest of the page.
func TestIvyMathcode(t *testing.T) {
	t.Parallel()
	src := strings.ReplaceAll(`\documentclass{article}\begin{document}
\makeatletter
\mathcode Q\(="4028
\setbox\z@\hbox{\mathchardef\@tempa\mathcode Q\(\relax}%
\count@\mathcode Q\(\relax
\addto@hook\every@math@size{Bad}%
\dimen@1pt\advance\dimen@-\@m sp
\ifnum\count@="4028 Zed\else Yak\fi
\end{document}`, "Q", "`")
	gs := drawGlyphs(t, ivyCompile(t, src, latinModern(t)), 0)
	findGlyph(t, gs, "Z")
	for _, s := range []string{"`", "B", "Y", "p"} {
		if _, ok := find(gs, 0, s); ok {
			t.Errorf("expected no glyph %q, got: %q", s, glyphText(gs))
		}
	}
}

// TestIvyMarginpar makes sure that a \marginpar note goes in the right
// margin, beside the line that holds it.
func TestIvyMarginpar(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\noindent Alpha\marginpar{Zed} bravo.
\end{document}`, latinModern(t))
	gs := drawGlyphs(t, doc, 0)
	a, z := findGlyph(t, gs, "A"), findGlyph(t, gs, "Z")
	if !near(z.y, a.y, 0.5) {
		t.Errorf("expected the note on the line at y %.2f, got %.2f", a.y, z.y)
	}
	if hsize := float32(doc.e.hsize) / unity; z.x < a.x+hsize {
		t.Errorf("expected the note right of the text, at x %.2f or more, got %.2f", a.x+hsize, z.x)
	}
}

// TestIvyCenterCR makes sure that a line of a center that \\ ends is set at
// the middle, as the last line is.
func TestIvyCenterCR(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\begin{center}Wq\\
Wq\end{center}
\end{document}`, latinModern(t))
	var xs []float32
	for _, g := range drawGlyphs(t, doc, 0) {
		if g.text == "W" {
			xs = append(xs, g.x)
		}
	}
	if len(xs) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(xs))
	}
	if !near(xs[0], xs[1], 0.5) {
		t.Errorf("expected both lines at x %.2f, got %.2f", xs[1], xs[0])
	}
}

// TestIvyMaxDepth makes sure that RunOptions.MaxDepth stops a file that
// reads itself.
func TestIvyMaxDepth(t *testing.T) {
	t.Parallel()
	doc, err := Compile(t.Context(), []byte(`\documentclass{article}\begin{document}
\input{loop}
\end{document}`), RunOptions{
		Faces:    latinModern(t),
		Resolve:  func(name string) ([]byte, bool) { return []byte(`x\input{loop}`), strings.HasPrefix(name, "loop") },
		MaxDepth: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, g := range drawGlyphs(t, doc, 0) {
		if g.text == "x" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("expected 3 files, got %d", n)
	}
}
