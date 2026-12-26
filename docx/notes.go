package docx

import (
	"maps"
	"slices"
	"strings"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/ooxml"
)

// nestedBlocks converts the content of a note or of a text box into w, from the
// part part. A paragraph there is not the paragraph around it.
func (c *converter) nestedBlocks(n roxmltree.Node, part string, w *strings.Builder) {
	if !c.enter() {
		return
	}
	defer c.leave()
	saved, savedPart, para, open, fields := c.w, c.part, c.para, c.open, c.fields
	c.w, c.part, c.para, c.open, c.fields = w, part, "", nil, nil
	c.nested++
	defer func() {
		c.w, c.part, c.para, c.open, c.fields = saved, savedPart, para, open, fields
		c.nested--
	}()
	var group []roxmltree.Node
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		if e, ok := c.nextBlock(e, nil, &group, 0, false); ok {
			c.block(e, nil)
		}
	}
}

// footnote writes the footnote id, which the layout puts at the foot of
// the page.
func (c *converter) footnote(id string) {
	n, ok := c.footnotes[id]
	if !ok {
		return
	}
	c.w.WriteString(`<span class="fn">`)
	c.nestedBlocks(n, c.footnotePart, c.w)
	c.w.WriteString("</span>")
}

// endnote writes the mark of the endnote id, and converts the endnote to
// the end of the document. Word numbers the endnotes in lower case Roman
// numerals. The w:endnoteRef of the endnote writes its mark, in the format
// of its run, as Word does.
func (c *converter) endnote(id string, p, base props) {
	n, ok := c.endnotes[id]
	if !ok {
		return
	}
	c.endnoteNum++
	mark := roman(c.endnoteNum)
	c.w.WriteString(`<span class="endnote-ref"`)
	if style := c.runStyle(p, base); style != "" {
		c.w.WriteString(` style="` + attrText(style) + `"`)
	}
	c.w.WriteString(">" + mark + "</span>")
	if c.nested > 0 {
		return
	}
	c.endnoteText.WriteString(`<div class="endnote">`)
	c.nestedBlocks(n, c.endnotePart, &c.endnoteText)
	c.endnoteText.WriteString("</div>")
}

// separatorLine is where Word draws the line of the separator of the
// notes, as a part of the height of a single line of its paragraph from
// its top: 8.07 points of a line of Calibri of 11 points, 13.43 points
// high, in the PDF of Word 2024. The paragraph of the separator takes its
// height above the notes, whatever the size of the run of the separator.
const separatorLine = 0.6

// separatorRules returns the rules of the separators of the footnotes and
// of the endnotes: the height of the paragraph of the separator of each,
// with its line 0.5 points thick at the place of separatorLine. The
// separator of the endnotes follows the spacing after the last paragraph
// of the text, as in Word (libreoffice/docx/endnote-cont-separator.docx).
// On the next pages, Word puts the separator of continuation above the
// endnotes, which is as high, so each part of the endnotes clones it. The
// line of that separator goes across the column.
func (c *converter) separatorRules() string {
	var b strings.Builder
	h, y := c.separatorHeight(c.footnotes)
	b.WriteString("@page { @footnote { margin-top: 0; border-top: none; padding-top: " + pt(h) + "; background-position: 0 " + pt(y) + " } }\n")
	h, y = c.separatorHeight(c.endnotes)
	b.WriteString(".endnotes { margin-top: 0; border-top: none; padding-top: " + pt(h) + "; background-position: 0 " + pt(y) + "; box-decoration-break: clone; -ivy-later-background-size: 100% 0.5pt }\n")
	return b.String()
}

// separatorHeight returns the height of the paragraph of the separator in
// the map of notes, and the top of its line. Without a separator, the
// paragraph has the default properties.
func (c *converter) separatorHeight(notes map[string]roxmltree.Node) (h, y float64) {
	ppr, rpr := c.styles.pDefault, c.styles.rDefault
	for _, id := range slices.Sorted(maps.Keys(notes)) {
		n := notes[id]
		if ooxml.Attr(n, "type") != "separator" {
			continue
		}
		p, ok := child(n, "p")
		if !ok {
			break
		}
		direct, mark := props{}, props{}
		if pp, ok := child(p, "pPr"); ok {
			direct = parsePPr(pp)
			if r, ok := child(pp, "rPr"); ok {
				mark = parseRPr(r)
			}
		}
		if st := c.styles.get(direct["pStyle"], "paragraph"); st != nil {
			ppr, rpr = ppr.over(st.ppr), rpr.over(st.rpr)
		}
		ppr, rpr = ppr.over(direct), rpr.over(mark)
		break
	}
	single := fontSize(rpr) * c.lineRatio(rpr)
	line := min(max(ppr.num("spacing.line", 240), 0), 31680) / 20
	switch ppr["spacing.lineRule"] {
	case "exact":
		h = line
	case "atLeast":
		h = max(single, line)
	default:
		h = single * line / 12
	}
	before := min(max(ppr.num("spacing.before", 0), 0), 31680) / 20
	after := min(max(ppr.num("spacing.after", 0), 0), 31680) / 20
	return before + h + after, before + separatorLine*single - 0.25
}
