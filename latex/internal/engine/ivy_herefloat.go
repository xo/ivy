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

package engine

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
