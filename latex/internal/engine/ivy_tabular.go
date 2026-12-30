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
// \underline of LaTeX opens with $, and \sout of ulem with \leavevmode, so
// they start a paragraph too. The engine also places \textoverline here.

package engine

// placeTabular places the box of a tabular, tabular* or tabularx, the frame
// of \fbox or \framebox, and the box of a decoration such as \underline.
func (e *Engine) placeTabular(n node) {
	if e.inBody && !e.inPar && !e.restrictedH {
		e.leaveVMode()
	}
	e.place(n)
}
