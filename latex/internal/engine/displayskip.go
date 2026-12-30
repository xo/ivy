// Copied from github.com/go-tex/engine, the file displayskip.go, at the commit 9f199f370f3a1b62acd2b0af7ab122a99740caeb (D62).

// Copyright (c) the go-tex/engine authors.
// SPDX-License-Identifier: BSD-3-Clause

package engine

// This file gives a displayed equation the vertical glue TeX puts around it.
//
// A display ($$…$$, \[…\], equation, align, gather, multline) is not spaced like
// an ordinary line: TeX removes the normal interline (baselineskip) glue above
// and below it and substitutes \abovedisplayskip before the display and
// \belowdisplayskip after it (10pt plus 2pt minus 5pt each at 10pt, set by
// size10.clo). The engine already loads those registers with the right values —
// \the\abovedisplayskip reads 10pt plus 2pt minus 5pt, byte-for-byte what a real
// LaTeX reports — but the layout code contributed the display box through the
// ordinary interline path, so every display was set with a ~baselineskip gap
// (≈2–4pt after the box's own height is subtracted) instead of a full 10pt above
// and below. A display therefore saved on the order of ten points of vertical
// space, and a math-heavy article — hundreds of displays — packed several extra
// pages of them, under-paginating against tectonic. placeDisplay restores the two
// skips so a display advances the page the way TeX does.

// namedSkip returns the glue held in the \skip register a \newskip-defined control
// sequence names (\abovedisplayskip, \belowdisplayskip, \topsep, …). A name that
// is not a skip register — undefined, or bound to something else — reads back as
// the zero glue, so a caller gets a harmless 0pt rather than a wrong value.
func (e *Engine) namedSkip(name string) glueSpec {
	// registerPoolSize, not len(e.skip): see topskipSpec. len asks "stored yet",
	// which answers the same unstored register two ways depending on its index.
	if m := e.eq[name]; m != nil && m.kind == mSkipRef && m.code >= 0 && m.code < registerPoolSize {
		return e.getSkip(m.code)
	}
	return glueSpec{}
}

// setNamedSkip writes the \skip register a \newskip-defined control sequence names.
// A name that is not a skip register is ignored: the kernel that allocates it may
// not have been loaded (the engine runs plain-TeX documents too), and a caller
// keeping a register in step must not care.
func (e *Engine) setNamedSkip(name string, g glueSpec) {
	if m := e.eq[name]; m != nil && m.kind == mSkipRef && m.code >= 0 && m.code < registerPoolSize {
		e.setSkip(m.code, g, true)
	}
}

// placeAlignmentDisplay is placeDisplay for an ALIGNMENT display — align, gather,
// multline. TeX does not contribute those through append_to_vlist at all: it
// appends \abovedisplayskip and then splices the alignment's own rows in directly
// (tex.web:22626-22631, "Finish an alignment in a display": link(tail):=p), so the
// space above the first row is the one the alignment's vertical list already
// carries — a full \baselineskip — rather than the append_to_vlist glue an
// ordinary display gets, which \lineskip clamps to almost nothing under a tall box.
//
// Measured against tectonic with a box of KNOWN height in the display, ink to ink
// above the first row:
//
//	                     reference   ours   ours + \baselineskip
//	align, \rule 20pt        23.28   11.28              23.28
//	align, x = y             27.36   15.36              27.36
//	\[ \rule 20pt \]         13.20   11.28                 —
//
// One \baselineskip lands on the reference to the hundredth in both, and the
// ordinary display — which must NOT get it — is already within 1.9pt.
//
// ivy: the reference of that measure started the display in vertical mode,
// where TeX first sets the empty line of a new paragraph. A display after
// the text of a paragraph has no such line, and pdfLaTeX sets the first row
// of a gather or an align as it sets an equation. top is the glue above the
// first row: \baselineskip for a display that started in vertical mode, and
// zero after text. A multline of pdfLaTeX has \jot more.
//
// ivy: amsmath sets \strut@ in each row (amsmath.sty, \align@preamble
// and \gather@), so a row is at least .7\baselineskip high and
// .3\baselineskip deep. Without it, two rows of a gather of 20pt rules
// were 3.6pt closer than in pdfLaTeX.
func (e *Engine) placeAlignmentDisplay(boxes []*boxNode, top int) {
	if e.baselineskip > 0 {
		h, d := int(0.7*float64(e.baselineskip)+0.5), int(0.3*float64(e.baselineskip)+0.5)
		for _, b := range boxes {
			if b == nil {
				continue
			}
			b.height, b.depth = max(b.height, h), max(b.depth, d)
		}
	}
	e.alignDisplay = true
	e.ivy.alignTop = top
	defer func() { e.alignDisplay = false }()
	e.placeDisplay(boxes)
}

// placeDisplay contributes the boxes of one displayed equation to the main
// vertical list with TeX's display spacing: \abovedisplayskip above the first
// box, ordinary interline glue between the boxes of a multi-line display
// (align/gather/multline rows), and \belowdisplayskip below the last box. The
// display skips are ADDED to the ordinary interline glue, not put in its place —
// that is what after_math does (tex.web:22602 and 22614-22615) — so a display
// advances the page by the skip plus the space any box of that height would get.
// A caller must have ended the current paragraph (endParagraph) before calling;
// an empty box list is a no-op.
func (e *Engine) placeDisplay(boxes []*boxNode) {
	if len(boxes) == 0 {
		return
	}
	// \abovedisplayskip goes above the display, and the display box then follows
	// through the ORDINARY interline path. TeX does not suppress that glue: after
	// appending the skip it calls append_to_vlist for the display box like any
	// other (tex.web:22602, "shift_amount(b):=s+d; append_to_vlist(b)"), and
	// append_to_vlist adds baselineskip-prev_depth-height(b) — or \lineskip when
	// that is too small (§679). prev_depth is never set to ignore_depth around a
	// display. Suppressing it here cost a whole \baselineskip per display:
	// measured against tectonic on one \[…\] between two lines of text, baseline
	// to baseline across the display, reference 43.95pt against our 32.02pt.
	// Which PAIR of skips: the short one when the line before the display ends to
	// the left of where the display begins (tex.web:22578-22585, and
	// predisplaysize.go for the measurement that said this was never happening).
	above, below := "abovedisplayskip", "belowdisplayskip"
	pre := e.lastLinePreDisplaySize()
	if e.suppressParskip {
		// ivy: no text came after the display before this one, so the
		// paragraph that TeX resumed is empty. TeX then sets no line, and
		// \predisplaysize is -\maxdimen (tex.web §1145), which gives the
		// short skips. The engine measured the box of the display before,
		// and set two displays in a row 10pt too far apart.
		pre = -1073741823 // -\maxdimen
	}
	if !e.alignDisplay && useShortDisplaySkips(pre, displayLeftEdge(boxes[0])) {
		above, below = "abovedisplayshortskip", "belowdisplayshortskip"
	}
	// ivy: TeX puts \predisplaypenalty above the skip and changes the widow
	// penalty of the lines before to \displaywidowpenalty (tex.web §890 and
	// §1203), so a page does not break right before a display.
	e.displayWidow()
	e.mvl = append(e.mvl, penaltyNode{penalty: e.namedInt("predisplaypenalty")})
	e.mvl = append(e.mvl, glueNode{spec: e.namedSkip(above)})
	if e.alignDisplay && e.ivy.alignTop != 0 { // ivy: see placeAlignmentDisplay
		// See placeAlignmentDisplay: an alignment carries its own first-row glue.
		e.mvl = append(e.mvl, glueNode{spec: glueSpec{width: e.ivy.alignTop}})
	}
	// The rows of a multi-line display are set \jot FURTHER apart than ordinary
	// lines (3pt by default), which LaTeX does by adding \jot to \baselineskip for
	// the duration of the display. Without it the rows sat a plain \baselineskip
	// apart: measured against real LaTeX on an align of 1..4 rows, our cost rose
	// 13.6pt per row where the reference rises 16.5 — the difference is \jot to the
	// tenth of a point. It is ADDED to the interline glue, not put in its place.
	//
	// It applies BETWEEN the rows only. TeX packs the whole display into one box
	// and contributes that box with the OUTER \baselineskip (tex.web:22602); \jot
	// is what \displ@y's \openup adds inside it. So the glue above the first row
	// is the ordinary one.
	//
	// ivy: \openup\jot adds \jot to \lineskip and \lineskiplimit too
	// (plain.tex, \openup). So two rows taller than \baselineskip are
	// \lineskip plus \jot apart, 4pt by default, as in pdfLaTeX.
	savedSkip, savedLine, savedLimit := e.baselineskip, e.lineskip, e.lineskiplimit
	first := true
	for _, b := range boxes {
		if b == nil {
			continue
		}
		if !first {
			jot := e.jotSkip()
			e.baselineskip = savedSkip + jot
			e.lineskip, e.lineskiplimit = savedLine+jot, savedLimit+jot
			// ivy: the rows of a display break as \interdisplaylinepenalty says,
			// 10000 with amsmath.
			if p := e.namedInt("interdisplaylinepenalty"); p != 0 {
				e.mvl = append(e.mvl, penaltyNode{penalty: p})
			}
		}
		e.appendToPage(b)
		first = false
	}
	e.baselineskip, e.lineskip, e.lineskiplimit = savedSkip, savedLine, savedLimit
	// ivy: and \postdisplaypenalty below the display (tex.web §1205).
	if p := e.namedInt("postdisplaypenalty"); p != 0 {
		e.mvl = append(e.mvl, penaltyNode{penalty: p})
	}
	// \belowdisplayskip goes below the display; the next paragraph's first line
	// then follows it through the ordinary interline path, prev_depth being the
	// depth of the last display box (tex.web:22614-22615, then resume_after_display
	// — again, nothing resets prev_depth).
	e.mvl = append(e.mvl, glueNode{spec: e.namedSkip(below)})
	// The text after the display resumes the same paragraph in TeX, so the fresh
	// paragraph this engine starts for it must not carry a \parskip (see
	// beginParagraph). An explicit \par before that text clears the flag.
	e.suppressParskip = true
}

// jotSkip is \jot, the extra leading between the rows of a multi-line display.
// latex.ltx sets it to 3pt (l.11173) and the kernel substrate now does the same,
// so a zero reading means a document asked for zero and is honoured.
func (e *Engine) jotSkip() int {
	if v, ok := e.namedDimen("jot"); ok {
		return v
	}
	return 3 * unity
}
