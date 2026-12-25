package engine

// This file of ivy places the head and the foot of fancyhdr, with their
// rules, as fancyhdr.sty does.
//
// fancyhdr ends each field that is not empty with \strut (\f@nch@def). The
// head is a \vbox to \headheight that holds the line of the fields, then
// \headruleskip, then \headrule, which is a rule followed by \vskip of minus
// its width. The baseline of the head is then the depth of a strut above the
// rule, and the rule hangs below the box of the head. The foot is a \vbox
// that holds \footrule, then \footruleskip, then the line of the fields.
//
// The engine set the head with no strut, then 2pt and the rule under the
// box, and the foot with 2pt between the rule and the line. On page 5 of
// repo/tex/report.tex the head was 6px lower than in pdfLaTeX, the text 4px
// lower and the rule of the foot 9px lower.

// fancyStrut gives the box of a field that is not empty the height and the
// depth of \strut at least: .7 and .3 of \baselineskip, which is that of
// \normalsize when the engine puts the pages together, as in \@outputpage.
func (e *Engine) fancyStrut(b *boxNode, toks []tok) {
	if len(toks) == 0 {
		return
	}
	b.height = max(b.height, e.baselineskip*7/10)
	b.depth = max(b.depth, e.baselineskip*3/10)
}

// fancyHeadBox puts the line of the head in a \vbox to \headheight with
// \headruleskip and \headrule under it, as \f@nch@head does. The box has no
// depth, and the rule hangs below it.
func (e *Engine) fancyHeadBox(line *boxNode) *boxNode {
	list := []node{glueNode{spec: glueSpec{stretch: unity, stretchOrder: 1}}, line}
	if w, ok := e.ruleWidth("headruleskip"); ok && w > 0 {
		list = append(list, glueNode{spec: glueSpec{width: w}})
	}
	// \headrule ends with glue, so the depth of the line is inside the box
	// also when \headrulewidth is 0pt
	if e.headRule > 0 {
		list = append(list, ruleNode{width: e.hsize, height: e.headRule})
	}
	list = append(list, glueNode{spec: glueSpec{width: -e.headRule}})
	b := vpackSP(list, packTo, e.bandDimen("headheight", 12*unity))
	b.depth = 0
	return b
}

// fancyFootBox puts \footrule and \footruleskip above the line of the foot,
// as \f@nch@foot does. \footruleskip is .3\normalbaselineskip unless the
// document defines it.
func (e *Engine) fancyFootBox(line *boxNode) *boxNode {
	if e.footRule <= 0 {
		return line
	}
	skip, ok := e.ruleWidth("footruleskip")
	if !ok {
		skip = e.baselineskip * 3 / 10
	}
	return vpackSP([]node{
		ruleNode{width: e.hsize, height: e.footRule},
		glueNode{spec: glueSpec{width: skip}},
		line,
	}, packNatural, 0)
}

// fancyEmptyLine is the line of a head or a foot of the style fancy whose
// fields are all empty. fancyhdr still sets the box of the head with its
// \headrule, and the box of the foot with its \footrule. The engine drew no
// rule on such a page, or the head of \@oddhead that the class defined.
func (e *Engine) fancyEmptyLine() *boxNode {
	return hpackSP(nil, packTo, e.hsize)
}
