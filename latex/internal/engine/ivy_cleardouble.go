// This file of ivy gives \cleardoublepage its blank page. In latex.ltx,
//
//	\def\cleardoublepage{\clearpage\if@twoside \ifodd\c@page\else
//	  \hbox{}\newpage\if@twocolumn\hbox{}\newpage\fi\fi\fi}
//
// a two-sided document starts the next page on a right-hand page, and ships
// a blank page with the style of the page when that page would be even. The
// engine numbers the pages in the page builder, after it reads the whole
// document, so upstream leaves the blank page out (latex.go). ivy puts a
// clearDoubleNode on the list after the \clearpage, and the page that it
// starts asks for the blank page when it assembles. The book class gives
// \frontmatter, \mainmatter and each \chapter of an openright book a
// \cleardoublepage, so a book of pdfLaTeX has more pages than the engine
// gave it.

package engine

// ivyClearDouble is the format of \cleardoublepage.
const ivyClearDouble = `\catcode64=11
\def\cleardoublepage{\clearpage\gotex@ivycleardouble}
\catcode64=12\relax
`

// clearDoubleNode asks for the page that holds it to be an odd page of a
// two-sided document. It is the request of \cleardoublepage, which lands on
// the page after the break of its \clearpage.
type clearDoubleNode struct{}

func (clearDoubleNode) isNode() {}

// initClearDouble defines \gotex@ivycleardouble, which puts a
// clearDoubleNode on the main vertical list.
func (e *Engine) initClearDouble() {
	e.prim("gotex@ivycleardouble", func(e *Engine) {
		if !e.inPar {
			e.contribute(clearDoubleNode{})
		}
	})
}

// takeClearDouble reports whether the vertical list holds a
// clearDoubleNode, and returns the list without them.
func takeClearDouble(vlist []node) (bool, []node) {
	found := false
	var rest []node
	for i, n := range vlist {
		if _, ok := n.(clearDoubleNode); ok {
			if !found {
				rest = append([]node(nil), vlist[:i]...)
			}
			found = true
			continue
		}
		if found {
			rest = append(rest, n)
		}
	}
	if !found {
		return false, vlist
	}
	return true, rest
}

// hasClearDouble reports whether the vertical list holds a clearDoubleNode.
func hasClearDouble(vlist []node) bool {
	for _, n := range vlist {
		if _, ok := n.(clearDoubleNode); ok {
			return true
		}
	}
	return false
}

// blankBefore reports whether a page that asks for an odd page, and whose
// folio is folio, needs a blank page before it: in a two-sided document,
// when the folio is even.
func (e *Engine) blankBefore(odd bool, folio int) bool {
	return odd && folio%2 == 0 && e.twoside()
}

// blankPage returns the blank page of \cleardoublepage, with the folio folio:
// its \hbox{} on a page of the style of the document, with its head and its
// foot.
func (e *Engine) blankPage(folio int) *boxNode {
	b := e.assemblePageBox([]node{&boxNode{kind: hbox}}, folio, true)
	if b != nil {
		b.pageShift = e.pageMarginShift(folio)
	}
	return b
}

// withBlankPages returns the pages with the blank pages of \cleardoublepage
// before the pages that asked for them.
func (e *Engine) withBlankPages(pages []*boxNode) []*boxNode {
	if len(e.ivy.blankBefore) == 0 {
		return pages
	}
	out := make([]*boxNode, 0, len(pages)+len(e.ivy.blankBefore))
	for _, p := range pages {
		if b, ok := e.ivy.blankBefore[p]; ok && b != nil {
			out = append(out, b)
		}
		out = append(out, p)
	}
	return out
}
