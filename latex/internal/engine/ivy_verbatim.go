// This file of ivy gives the short verbatim of the package shortvrb, and the
// space around the environment verbatim.
//
// \MakeShortVerb{\|} makes the character | active, and |text| then sets text
// as \verb|text| does. \DeleteShortVerb{\|} gives the character back its
// catcode of other. The classes of the LaTeX guides, such as ltxguide, and
// the classes of the documented code, such as ltxdoc, use it. Without it the
// text between the bars was read as TeX: latex2e/tex/cfgguide.tex lost each
// command that it names, and ran \setlength{\textwidth} in a quote.

package engine

// initShortVerb defines \MakeShortVerb and \DeleteShortVerb.
func (e *Engine) initShortVerb() {
	e.prim("MakeShortVerb", func(e *Engine) {
		e.scanOptStar()
		ch, ok := e.shortVerbChar()
		if !ok {
			return
		}
		e.setCat(ch, catActive, true)
		e.define(activeName(ch), &meaning{
			kind: mPrim,
			name: "MakeShortVerb",
			prim: func(e *Engine) { e.doShortVerb(ch) },
		}, true)
	})
	e.prim("DeleteShortVerb", func(e *Engine) {
		ch, ok := e.shortVerbChar()
		if !ok {
			return
		}
		if m := e.eq[activeName(ch)]; m == nil || m.name != "MakeShortVerb" {
			return
		}
		e.setCat(ch, catOther, true)
		e.define(activeName(ch), nil, true)
	})
}

// shortVerbChar reads the argument of \MakeShortVerb, a control symbol such
// as \| in a group, and returns its character.
func (e *Engine) shortVerbChar() (rune, bool) {
	ts := e.rawGroup()
	if len(ts) != 1 {
		return 0, false
	}
	t := ts[0]
	if !t.cs_ {
		return t.ch, t.ch != 0
	}
	rs := []rune(t.cs)
	if len(rs) != 1 {
		return 0, false
	}
	return rs[0], true
}

// doShortVerb sets the text up to the next delim in the font of \verb. The
// opening delim is already read. In the text of the file, the text is read
// raw, as \verb reads it. In a list of tokens, such as the argument of a
// macro, the text is the tokens up to the delim.
func (e *Engine) doShortVerb(delim rune) {
	var text string
	if e.readingList() {
		var ts []tok
		for {
			t, ok := e.getNext()
			if !ok || !t.cs_ && t.ch == delim {
				break
			}
			ts = append(ts, t)
		}
		text = e.toksToString(ts)
	} else {
		start := e.bpos
		for e.bpos < len(e.base) && e.base[e.bpos] != delim {
			e.bpos++
		}
		text = string(e.base[start:e.bpos])
		if e.bpos < len(e.base) {
			e.bpos++ // the closing delim
		}
	}
	font := e.verbFont()
	if font == nil {
		return
	}
	if !e.inPar {
		e.beginParagraph(true)
	}
	e.parList = append(e.parList, e.verbNodes(text, font, e.curSrcLine)...)
}

// readingList reports whether the next token comes from a list of tokens and
// not from the text of the file.
func (e *Engine) readingList() bool {
	for _, l := range e.lists {
		if len(l) > 0 {
			return true
		}
	}
	return false
}

// ivyVerbatimTop puts the space above a verbatim environment on the list,
// and returns the space that goes below it. \@verbatim of latex.ltx starts a
// \trivlist: \@topsepadd is \topsep, and \partopsep is added only when the
// environment starts in vertical mode. \@item adds it through \addvspace,
// and \@verbatim adds \parskip. \@endparenv adds \@topsepadd below it. The
// engine put \topsep and \partopsep without their stretch and shrink, and
// with \vskip in place of \addvspace. hmode reports whether a paragraph was
// open before the environment.
func (e *Engine) ivyVerbatimTop(hmode bool) glueSpec {
	sep := e.namedSkip("topsep")
	if !hmode {
		p := e.namedSkip("partopsep")
		sep.width += p.width
		sep.stretch += p.stretch
		sep.shrink += p.shrink
	}
	if sep.width == 0 {
		sep = glueSpec{width: e.trivlistSep()}
	}
	// \addvspace\@topsep, with \@topsep \@topsepadd plus \parskip, then
	// \addvspace{-\parskip} and \vskip\parskip
	p := e.namedSkip("parskip")
	top := sep
	top.width += p.width
	top.stretch += p.stretch
	top.shrink += p.shrink
	e.addVSpaceToPage(top)
	e.addVSpaceToPage(glueSpec{width: -p.width, stretch: -p.stretch, shrink: -p.shrink})
	e.mvl = append(e.mvl, glueNode{spec: p})
	return sep
}
