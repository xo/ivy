// This file of ivy sets the body and the caption of a float as LaTeX sets
// them. The float placer of the engine places a float that asks for h, such
// as a figure[h], as a float, as go-tex/engine does since its commit
// 26cb181: at its place in the text when it fits there, and else as a float
// that asks for ht (D122).
//
// \@xfloat of LaTeX sets the body of a float with \@parboxrestore, with no
// indent. A float that does not say \centering is set at the left, and
// \@makecaption centers a caption of one line by itself. The engine set
// the body of every float centered, so a table[h] with no \centering
// was in the middle of the page (t3/w.tex of the round 22 of the review).
//
// \gotex@ivycaption is the test of \@makecaption of article.cls: a caption
// that fits on one line is centered in a box of \hsize, and a longer one
// is set as a paragraph. \@caption runs \@parboxrestore around it, so the
// \centering of the float does not center the lines of a long caption. The
// two captions of the engine set their text with it.

package engine

// ivyFloat is the format of the floats of ivy.
const ivyFloat = `\catcode64=11
\def\gotex@ivyfloatreset{\parindent\z@}
\long\def\gotex@ivycaption#1{\begingroup
  \leftskip\z@skip \rightskip\z@skip \parfillskip\z@ \@plus 1fil\relax \parindent\z@
  \setbox\@tempboxa\hbox{#1}%
  \ifdim\wd\@tempboxa>\hsize #1\par\else\hb@xt@\hsize{\hfil\box\@tempboxa\hfil}\fi
  \endgroup}
\def\gotex@caption@untyped#1{\par\vskip\abovecaptionskip
  \gotex@ivycaption{\captionfont #1}\par\vskip\belowcaptionskip}
\long\def\gotex@caption@typed#1#2{\par\gotex@caption@pre
  \global\expandafter\advance\csname c@\@captype\endcsname by1\relax
  \edef\@currentlabel{\csname the\@captype\endcsname}\edef\@currentreftype{\@captype}%
  \begingroup\def\label##1{}\edef\gotex@capname{#1}\expandafter\endgroup
  \expandafter\def\expandafter\@currentlabelname\expandafter{\gotex@capname}%
  \@tocentry{\@captype}{1}{\csname the\@captype\endcsname}{#1}%
    {\gotex@ivycaption{\captionfont{\captionlabelfont\csname fnum@\@captype\endcsname:} #2}}%
  \par\gotex@caption@post}
`
