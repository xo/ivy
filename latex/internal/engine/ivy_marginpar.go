package engine

// This file of ivy puts the note of \marginpar in the margin, and places
// the material that a \vadjust takes out of a line.
//
// LaTeX sets the note in a \vtop of \marginparwidth (\@savemarbox), with
// no indent, no \leftskip and \sloppy (\@parboxrestore, which the engine
// leaves empty), and
// takes it out of the paragraph with \vadjust. The output routine puts the
// first baseline of the note on the baseline of the line that holds it, in
// the right margin, \marginparsep from the text (\@addmarginpar). With
// \reversemarginpar the note shows the optional argument in the left
// margin. The engine read both arguments and drew nothing.
//
// ivy does not move a note down when it would overlap the note before it
// (\marginparpush), and it does not put the note of an even page of a
// two-sided document in the left margin: the engine sets the paragraphs
// before it knows their pages.

// ivyMarginpar is the \marginpar of ivy. \gotex@marginpar puts the box in
// the margin.
const ivyMarginpar = `\catcode64=11
\long\def\gotex@mparopt[#1]#2{\gotex@ivympar{#1}{#2}}
\long\def\gotex@mpar#1{\gotex@ivympar{#1}{#1}}
\long\def\gotex@ivympar#1#2{\@bsphack
  \setbox\@tempboxa\vtop{\hsize\marginparwidth \linewidth\hsize \@parboxrestore
    \parindent\z@ \parskip\z@skip \leftskip\z@skip \rightskip\z@skip \sloppy
    \reset@font\normalsize \if@reversemargin #1\else #2\fi}%
  \gotex@marginpar\@tempboxa \@esphack}
`

// marginNoteNode is the box of a \marginpar. In a paragraph it rides an
// adjustNode out of its line.
type marginNoteNode struct {
	box  *boxNode
	left bool
}

func (marginNoteNode) isNode() {}

// initMarginpar defines \gotex@marginpar<box>, which puts the box in the
// margin beside the current line.
func (e *Engine) initMarginpar() {
	e.prim("gotex@marginpar", func(e *Engine) {
		i := e.scanInt()
		b := e.getBox(i)
		e.setBox(i, nil)
		if b == nil || e.restrictedH || e.internalVertical > 0 || e.buildingFootnote {
			return
		}
		m := e.eq["if@reversemargin"]
		n := marginNoteNode{box: b, left: m != nil && m.kind == mPrim && m.name == "iftrue"}
		if e.inPar {
			e.place(adjustNode{list: []node{n}})
			return
		}
		// Between paragraphs, the note goes beside the line before it, as
		// the \vbox{} of \@xympar ends the page of \@addmarginpar there.
		e.placeMarginNote(n, max(e.prevDepth, 0))
	})
}

// placeAdjust places n, a node of a \vadjust of the line line.
func (e *Engine) placeAdjust(n node, line *boxNode) {
	switch c := n.(type) {
	case marginNoteNode:
		e.placeMarginNote(c, line.depth)
	case hereFloatNode:
		e.placeHereFloat(c)
	default:
		e.contribute(n)
	}
}

// placeMarginNote puts the note n on the main list, with its first
// baseline depth above the end of the list, and takes no space.
func (e *Engine) placeMarginNote(n marginNoteNode, depth int) {
	sep := e.classDimen("marginparsep", 10*unity)
	x := e.hsize + sep
	if n.left {
		x = -sep - n.box.width
	}
	b := hpackSP([]node{kernNode{width: x}, n.box}, packNatural, 0)
	b.width, b.height, b.depth = 0, 0, 0
	e.mvl = append(e.mvl, kernNode{width: -depth}, b, kernNode{width: depth})
}
