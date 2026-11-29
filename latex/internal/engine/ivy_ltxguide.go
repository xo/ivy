// This file of ivy sets the class ltxguide of the LaTeX guides, such as
// latex2e/tex/cfgguide.tex, when the tree of a program does not hold
// ltxguide.cls. The class loads article and then sets its own layout: no
// indent and a \medskipamount between paragraphs, the contents to the level
// of the subsection with no space between its lines, a \tolerance of 500,
// the short verbatim of |, and the
// commands of the guides, such as \m{name} for a parameter. The engine loads
// article for a class that it does not find (packages.go), and then reads
// this format.

package engine

// ivyLtxguide is the format of the class ltxguide, after article.
const ivyLtxguide = `\setlength{\parindent}{0pt}
\setlength{\parskip}{\medskipamount}
\setcounter{tocdepth}{2}
\tolerance500
\let\gotex@ltxguidestarttoc\@starttoc
\def\@starttoc#1{\begingroup\parskip\z@\@plus\p@\relax\gotex@ltxguidestarttoc{#1}\endgroup}
\providecommand{\clsguide}{\LaTeXe{} for Class and Package Writers}
\providecommand{\usrguide}{\LaTeXe{} for Authors}
\providecommand{\fntguide}{\LaTeXe{} Font Selection}
\providecommand{\cfgguide}{Configuration options for \LaTeXe}
\providecommand{\cyrguide}{Cyrillic languages support in \LaTeX}
\providecommand{\modguide}{Modifying \LaTeX}
\providecommand{\sourcecode}{\LaTeX: the program}
\providecommand{\LaTeXbook}{\LaTeX: A Document Preparation System}
\providecommand{\LaTeXcomp}{The \LaTeX{} Companion}
\providecommand{\LaTeXGcomp}{The \LaTeX{} Graphics Companion}
\providecommand{\LaTeXWcomp}{The \LaTeX{} Web Companion}
\providecommand{\babel}{\textsf{babel}}
\providecommand{\ctan}{\textsc{ctan}}
\providecommand{\eg}{e.g.,~}
\providecommand{\ie}{i.e.,~}
\providecommand{\SLiTeX}{\textsc{Sli}\TeX}
\providecommand{\NFSS}{\textsf{NFSS}}
\providecommand{\URL}[1]{\texttt{#1}}
\providecommand{\m}[1]{\mbox{$\langle$\itshape #1\/$\rangle$}}
\def\arg#1{{\ttfamily\string{}\m{#1}{\ttfamily\string}}}
\providecommand{\oarg}[1]{{\ttfamily[}\m{#1}{\ttfamily]}}
\providecommand{\NEWfeature}[1]{\hskip 1sp\marginpar{\small\sffamily\raggedright New feature\\#1}}
\providecommand{\NEWdescription}[1]{\hskip 1sp\marginpar{\small\sffamily\raggedright New description\\#1}}
\MakeShortVerb{\|}
`

// loadLtxguide puts the format of ltxguide on the input. It must run before
// article is loaded: a file put on the input is read before the files put on
// it earlier, so the format then runs after article.cls, as in ltxguide.cls.
func (e *Engine) loadLtxguide() {
	e.loadTeXFile([]byte(ivyLtxguide), "gotex-ltxguide", ".sty", nil)
}
