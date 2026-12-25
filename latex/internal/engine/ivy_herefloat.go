// This file of ivy gives a float that LaTeX sets here, such as a
// figure[h], the space of pdfLaTeX below it. The output routine of LaTeX
// sets such a float in the running column (latex.ltx \@addtocurcol):
//
//	\vskip \intextsep  \box\@currbox  \penalty\interlinepenalty  \vskip\intextsep
//
// The float ends with \penalty\@floatpenalty on the main list, so \lastskip
// is zero after it, and the \addvspace of a heading that follows adds its
// space to \intextsep. The engine took the larger of the two, and a
// \section after a table[ht] was 12pt too high.
//
// LaTeX moves a float that does not fit here to the top of the next page.
// There a heading that follows loses its space at the break, and
// \textfloatsep comes below the float. The engine keeps the float in the
// text, and the space below it then took the larger of the two skips. That
// was near the page of pdfLaTeX, so pageTop takes it again for a float at
// the top of a page.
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

// floatSkip marks the glue above and below a float that LaTeX sets here.
type floatSkip uint8

const (
	// floatSkipBefore is the glue above the float.
	floatSkipBefore floatSkip = 1 << iota
	// floatSkipAfter is the \intextsep below the float.
	floatSkipAfter
	// floatSkipTop marks a floatSkipAfter that pageTop changed, because the
	// float is at the top of a page.
	floatSkipTop
)

// initHereFloat defines \gotex@floatskip<n>, which marks the glue at the
// end of the list as the glue above (n = 0) or below (n = 1) a float that
// LaTeX sets here.
func (e *Engine) initHereFloat() {
	e.prim("gotex@floatskip", func(e *Engine) {
		mark := floatSkipBefore
		if e.scanInt() == 1 {
			mark = floatSkipAfter
		}
		n := lastVisible(e.mvl)
		if n == 0 {
			return
		}
		if g, ok := e.mvl[n-1].(glueNode); ok {
			g.float |= mark
			e.mvl[n-1] = g
		}
	})
}

// noteFloatSkip keeps in the glue below a float that LaTeX sets here the
// largest skip of an \addvspace after it, while no box follows the float.
func (e *Engine) noteFloatSkip(g glueSpec) {
	for i := lastVisible(e.mvl) - 1; i >= 0; i-- {
		switch c := e.mvl[i].(type) {
		case glueNode:
			if c.float&floatSkipAfter == 0 {
				continue
			}
			if g.width > c.floatMax {
				c.floatMax = g.width
				e.mvl[i] = c
			}
			return
		case penaltyNode, kernNode:
			continue
		}
		if pageInert(e.mvl[i]) {
			continue
		}
		return
	}
}

// topFloatSkips changes the glue below each float that LaTeX sets here at
// the top of the page that starts at start. from is the place of the break,
// and the nodes from it to start are the nodes that the page discards. A
// float is at the top when they hold the glue above it. Then the glue below
// the float and the \addvspace after it take the larger of the two again,
// as they did before ivy added them. A float that follows such a float with
// nothing but glue between them is at the top too.
func topFloatSkips(list []node, from, start int) {
	top := false
	for _, n := range list[from:start] {
		if g, ok := n.(glueNode); ok && g.float&floatSkipBefore != 0 {
			top = true
		}
	}
	for i := start; top && i < len(list); i++ {
		g, ok := list[i].(glueNode)
		switch {
		case !ok:
			continue
		case g.float&floatSkipBefore != 0:
			// The glue above another float comes before the glue below
			// this one: the marks do not pair, so leave the page.
			return
		case g.float&floatSkipAfter == 0:
			continue
		}
		if g.float&floatSkipTop == 0 {
			if g.floatMax >= g.spec.width {
				g.spec = glueSpec{}
			} else {
				g.spec.width -= g.floatMax
			}
			g.float |= floatSkipTop
			list[i] = g
		}
		i, top = nextFloatOnTop(list, i+1)
	}
}

// nextFloatOnTop reports whether the nodes from i to the next box hold the
// glue above another float, and returns the place of that glue.
func nextFloatOnTop(list []node, i int) (int, bool) {
	for ; i < len(list); i++ {
		switch c := list[i].(type) {
		case glueNode:
			if c.float&floatSkipBefore != 0 {
				return i, true
			}
		case penaltyNode, kernNode:
		default:
			if !pageInert(c) {
				return i, false
			}
		}
	}
	return i, false
}

// hereOnly reports whether the placement toks of a float ask for h and not
// for H, the placement of the package float that LaTeX does not move.
func hereOnly(toks []tok) bool {
	h := false
	for _, t := range toks {
		if t.cs_ {
			continue
		}
		switch t.ch {
		case 'H':
			return false
		case 'h':
			h = true
		}
	}
	return h
}

// hereFloatNode is a float that LaTeX sets here, written inside a
// paragraph. It rides an adjustNode out of the line that holds it, as the
// \vadjust of \end@float takes the float out of the paragraph in
// latex.ltx:
//
//	\vadjust{\penalty -\@Miv\vbox{}\penalty\@floatpenalty}\@Esphack
//
// The output routine then sets the float below that line, and the
// paragraph goes on after it. The engine ended the paragraph at the float,
// so the text after a figure[h] started a new paragraph (t3/w.tex of the
// round 22 of the review).
type hereFloatNode struct{ box *boxNode }

func (hereFloatNode) isNode() {}

// hereInParagraph sets the body of the float env of the type kind, which a
// paragraph of the main list holds, below the line that holds it. It
// reports false, and reads nothing, outside such a paragraph.
func (e *Engine) hereInParagraph(env, kind string) bool {
	if !e.inPar || e.restrictedH || e.internalVertical > 0 || e.buildingFootnote {
		return false
	}
	e.define("@captype", &meaning{kind: mMacro, body: stringToToks(kind)}, true)
	body := e.collectEnvBody(env)
	e.beginGroup()
	e.singleSpaceUnderSetspace()
	box := e.typesetGroupToVbox(append([]tok{csTok("gotex@ivyfloatreset")}, body...))
	e.endGroup()
	box.width = e.hsize
	e.place(adjustNode{list: []node{hereFloatNode{box: box}}})
	return true
}

// placeHereFloat sets the float of n below the line before it, as
// \@addtocurcol does in the output routine of LaTeX: \intextsep, the float
// and \intextsep. The output routine starts its list with no \prevdepth,
// so no glue of \baselineskip goes above the float, and the \vadjust
// leaves \prevdepth to the line, so the line after the float takes the
// glue of \baselineskip from the depth of the line before it.
//
// \@addtocurcol ends with \vskip-\parskip, so \lastskip is zero after the
// float, and the \addvspace of a heading that follows adds its space to
// \intextsep. The empty glue does that here, as \end@float of
// \gotex@herefloat does in vertical mode.
func (e *Engine) placeHereFloat(n hereFloatNode) {
	sep := e.namedSkip("intextsep")
	e.mvl = append(e.mvl,
		glueNode{spec: sep, float: floatSkipBefore},
		n.box,
		glueNode{spec: sep, float: floatSkipAfter},
		glueNode{},
	)
}
