// This file of ivy starts the paragraph of a tabular in vertical mode, as
// LaTeX does. \@tabular of latex.ltx opens with \leavevmode, so a tabular
// after a blank line starts a paragraph: \parskip goes above it, and the box
// of \parindent goes before it. The engine put the box of the tabular on the
// page with neither. The author block of \maketitle is such a tabular, and in
// the class ltxguide, whose \parskip is \medskipamount, the engine set it 6pt
// too high.
//
// \fbox and \framebox open with \leavevmode too (latex.ltx), so a frame
// after a blank line is indented. The engine put it at the left margin.
//
// The body of a minipage starts in vertical mode, so the space after
// \begin{minipage}{width} does nothing. The engine started the body with
// \noindent and kept the space, and the text of the minipage was one space
// right of its place (t3/w.tex of the round 22 of the review).

package engine

// placeTabular places the box of a tabular, tabular* or tabularx, and the
// frame of \fbox or \framebox.
func (e *Engine) placeTabular(n node) {
	if e.inBody && !e.inPar && !e.restrictedH {
		e.leaveVMode()
	}
	e.place(n)
}

// trimLeadingSpaceToks returns toks without the spaces at its start.
func trimLeadingSpaceToks(toks []tok) []tok {
	for len(toks) > 0 && !toks[0].cs_ && toks[0].cat == catSpace {
		toks = toks[1:]
	}
	return toks
}
