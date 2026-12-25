package engine

// This file of ivy gives the rules of booktabs their widths and their
// spaces from booktabs.sty, in the font of the table:
//
//	\heavyrulewidth = .08em   \toprule, \bottomrule
//	\lightrulewidth = .05em   \midrule
//	\cmidrulewidth  = .03em   \cmidrule
//	\abovetopsep    = 0pt     above \toprule
//	\aboverulesep   = .4ex    above \midrule, \cmidrule and \bottomrule
//	\belowrulesep   = .65ex   below \toprule, \midrule and \cmidrule
//	\belowbottomsep = 0pt     below \bottomrule
//	\cmidrulekern   = .5em    the trim of (l) and (r)
//
// The engine gave the heavy rules 0.8pt, the light rules 0.4pt, 2pt above
// and below each rule, and a trim of 3pt. On page 4 of repo/tex/report.tex
// the rules of its table were 2 to 4 pixels off the rules of pdfLaTeX, and
// the rows below each rule 1pt too high.

// bookSpace is the space of booktabs above and below a rule, and the trim
// of a \cmidrule, in sp.
type bookSpace struct {
	above, below, trim int
}

// bookRule returns the item of the rule cs of booktabs: toprule, midrule,
// bottomrule or cmidrule.
func (e *Engine) bookRule(cs string) tabItem {
	em := e.emSP()
	ex := e.exHeightSP()
	it := tabItem{
		brule:  true,
		weight: em * 8 / 100,
		book:   bookSpace{above: ex * 4 / 10, below: ex * 65 / 100},
	}
	switch cs {
	case "toprule":
		it.book.above = 0
	case "bottomrule":
		it.book.below = 0
	case "midrule":
		it.weight = em * 5 / 100
	case "cmidrule":
		it.brule, it.bcmid = false, true
		it.weight = em * 3 / 100
		it.book.trim = em / 2
	}
	return it
}

// emSP is the em of the current font: its \fontdimen6, or its size.
func (e *Engine) emSP() int {
	f := e.curFont
	if f == nil {
		return 10 * unity
	}
	if v, ok := e.fontDimens[f][6]; ok && v > 0 {
		return v
	}
	return ptToSP(f.sizePt())
}

// cmidRule builds the partial rule of the \cmidrule b, trimmed by
// \cmidrulekern on the sides that it names.
func cmidRule(b tabBuilt, ncol int, colw []int, hasRule func(int) bool) node {
	r, ok := partialColRule(b.cfrom, b.cto, ncol, colw, hasRule, b.weight, false, false).(*boxNode)
	if !ok || r == nil || len(r.list) != 2 {
		return nil
	}
	k, _ := r.list[0].(kernNode)
	rule, _ := r.list[1].(ruleNode)
	if b.btrimL {
		k.width += b.book.trim
		rule.width -= b.book.trim
	}
	if b.btrimR {
		rule.width -= b.book.trim
	}
	rule.width = max(rule.width, 0)
	return hpackSP([]node{k, rule}, packNatural, 0)
}
