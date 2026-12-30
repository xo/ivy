package smartart

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/okage/roxmltree"
)

const (
	// lineSpacing is the line spacing of the text of a diagram, a:lnSpc.
	lineSpacing = 0.9
	// lineFactor is the height of a line of single spacing, for a size of
	// 1.
	lineFactor = 1.2
	// spaceAfterParent and spaceAfterChild are the space after a paragraph
	// of the first level and of a lower level, for a size of 1.
	spaceAfterParent = 0.35
	spaceAfterChild  = 0.15
	// childRatio is the size of the text of a lower level, for a size of
	// 1 of the first level, when the layout gives no secondary size.
	childRatio = 0.78
	// defaultMargin is a margin of the text that no constraint gives,
	// for a size of 1. The drawings of PowerPoint inset the text of the
	// layout process4 by 0.56 of its size on each side that the layout does
	// not constrain: 8.4 points for a text of 15 points
	// (libreoffice/pptx/tdf150789.pptx), and 9 points at the left of the
	// text of 16 points on page 11 of poi/pptx/stress022.pptx. The tiles of
	// matrix1 in its part drawing13.xml take 0.56 of 26 points, and the
	// center tile takes the constraint 0.3.
	defaultMargin = 0.56
	// bulletIndent is the indent of a level of bullets, for a size of 1,
	// before bulletStep rounds it. PowerPoint indents a bullet of 24 points
	// by 18 points, and one of 12 points by 9 points
	// (libreoffice/pptx/tdf93830.pptx, poi/pptx/60810.pptx).
	bulletIndent = 0.75
	// bulletStep is the step in points of the indent of a bullet: a
	// sixteenth of an inch, 4.5 points.
	bulletStep = 4.5
	// defaultFontSize is the size of the text that no constraint gives.
	defaultFontSize = 65
	// minFontSize is the smallest size of the text that a rule can give.
	minFontSize = 1
)

// para is a paragraph of the text of a layout node.
type para struct {
	// src is the paragraph, a:p.
	src roxmltree.Node
	// level is the level of the paragraph, from 0 for the first one.
	level int
	// bullet reports whether the paragraph has a bullet, and indent is
	// the number of the indents of its bullet.
	bullet bool
	indent int
	// custT reports whether the runs keep their sizes.
	custT bool
	// size is the size of the text in points.
	size float64
}

// textBox is the text of a layout node, after the fit.
type textBox struct {
	paras []para
	// lMarg, tMarg, rMarg and bMarg are the margins in points.
	lMarg, tMarg, rMarg, bMarg float64
	// algn is the alignment of the paragraphs, and anchor the anchor of
	// the text.
	algn, anchor string
}

// paragraphs returns the paragraphs of the points that n shows.
func paragraphs(n *node) []para {
	pts := make([]*point, 0, len(n.presOf))
	minDepth := math.MaxInt
	for _, p := range n.presOf {
		if !isNode(p) && p.typ != "doc" {
			continue
		}
		if !p.hasText() {
			continue
		}
		pts = append(pts, p)
		minDepth = min(minDepth, p.depth)
	}
	start := atoiOr(n.param("stBulletLvl", "2"), 2)
	var out []para
	for _, p := range pts {
		lvl := min(p.depth-minDepth, 8)
		for e := range p.text.Children() {
			if !e.IsElement() || e.TagName().Name() != "p" {
				continue
			}
			out = append(out, para{
				src:    e,
				level:  lvl,
				bullet: lvl+1 >= start,
				indent: lvl + 2 - start,
				custT:  p.custT,
			})
		}
	}
	return out
}

// textRun is a run of the text of a paragraph, for the measure.
type textRun struct {
	text       string
	size       float64
	font       string
	bold, ital bool
	lineBreak  bool
}

// runsOf returns the runs of the paragraph p, with the size size for a run
// without a size of its own.
func runsOf(p para, size float64) []textRun {
	var out []textRun
	for e := range p.src.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "r", "fld":
			r := textRun{size: size}
			if pr, ok := child(e, "rPr"); ok {
				if p.custT {
					if sz := parseFloat(attr(pr, "sz"), 0); sz > 0 {
						r.size = sz / 100
					}
				}
				r.bold = attr(pr, "b") == "1" || attr(pr, "b") == "true"
				r.ital = attr(pr, "i") == "1" || attr(pr, "i") == "true"
				if l, ok := child(pr, "latin"); ok {
					r.font = attr(l, "typeface")
				}
			}
			if t, ok := child(e, "t"); ok {
				r.text, _ = t.Text()
			}
			out = append(out, r)
		case "br":
			out = append(out, textRun{lineBreak: true, size: size})
		}
	}
	return out
}

// paraSize returns the largest size of the runs of p, for the size size of
// the text.
func paraSize(p para, size float64) float64 {
	s := 0.0
	for _, r := range runsOf(p, size) {
		s = max(s, r.size)
	}
	if s == 0 {
		s = size
		if p.custT {
			if pr, ok := child(p.src, "endParaRPr"); ok {
				if sz := parseFloat(attr(pr, "sz"), 0); sz > 0 {
					s = sz / 100
				}
			}
		}
	}
	return s
}

// measurer gives the width of a text.
type measurer struct {
	measure func(text, font string, size float64, bold, italic bool) float64
}

// width returns the width of the text of the run r.
func (m measurer) width(text string, r textRun) float64 {
	if m.measure != nil {
		return m.measure(text, r.font, r.size, r.bold, r.ital)
	}
	w := 0.0
	for _, c := range text {
		switch {
		case c == ' ':
			w += 0.23
		case unicode.IsUpper(c):
			w += 0.6
		case c > 0x2e80:
			w++
		default:
			w += 0.48
		}
	}
	return w * r.size
}

// bulletIndentOf returns the indent of a level of bullets of the size
// size in points.
func bulletIndentOf(size float64) float64 {
	return max(math.Round(bulletIndent*size/bulletStep), 1) * bulletStep
}

// height returns the height of the paragraphs paras in the width w, and
// false when a word does not fit in the width.
func (m measurer) height(paras []para, w float64) (float64, bool) {
	total := 0.0
	for i, p := range paras {
		size := p.size
		indent := 0.0
		if p.bullet {
			indent = bulletIndentOf(size) * float64(p.indent)
		}
		lines, ok := m.lines(runsOf(p, size), w-indent)
		if !ok {
			return 0, false
		}
		total += float64(lines) * lineFactor * lineSpacing * paraSize(p, size)
		if i < len(paras)-1 {
			f := spaceAfterParent
			if p.level > 0 {
				f = spaceAfterChild
			}
			total += f * size
		}
	}
	return total, true
}

// lines returns the number of lines of the runs in the width w, and false
// when a word is wider than w.
func (m measurer) lines(runs []textRun, w float64) (int, bool) {
	if w <= 0 {
		return 0, false
	}
	n, x := 1, 0.0
	for _, r := range runs {
		if r.lineBreak {
			n++
			x = 0
			continue
		}
		for _, word := range splitWords(r.text) {
			ww := m.width(word, r)
			if strings.TrimSpace(word) == "" {
				x += ww
				continue
			}
			trimmed := m.width(strings.TrimRight(word, " "), r)
			if trimmed > w*(1+1e-6) {
				return 0, false
			}
			if x > 0 && x+trimmed > w*(1+1e-6) {
				n++
				x = 0
			}
			x += ww
		}
	}
	return n, true
}

// splitWords splits s after each space, so that each word keeps the
// spaces after it. A character of the scripts of Chinese, Japanese and
// Korean is a word of its own, since a line can break around it. A line
// can break after a hyphen between two letters too, as PowerPoint breaks
// "Twenty-one" (libreoffice/pptx/bar-list.pptx).
func splitWords(s string) []string {
	var out []string
	start := 0
	for i, c := range s {
		// The size comes from the bytes, not from c: an invalid byte
		// gives utf8.RuneError, which is 3 bytes long, from 1 byte.
		_, size := utf8.DecodeRuneInString(s[i:])
		next := i + size
		switch {
		case c >= 0x2e80:
			if start < i {
				out = append(out, s[start:i])
			}
			out = append(out, s[i:next])
			start = next
		case c == ' ' && next < len(s) && s[next] != ' ':
			out = append(out, s[start:next])
			start = next
		case c == '-' && i > start && next < len(s) && letterAt(s, next) && letterBefore(s, i):
			out = append(out, s[start:next])
			start = next
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// letterAt reports whether s holds a letter at the byte i.
func letterAt(s string, i int) bool {
	c, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsLetter(c)
}

// letterBefore reports whether s holds a letter just before the byte i.
func letterBefore(s string, i int) bool {
	c, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsLetter(c)
}
