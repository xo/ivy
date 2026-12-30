package docx

import (
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/ooxml"
)

// cellStyle holds the properties that a table style gives to the
// paragraphs and the runs of a cell.
type cellStyle struct {
	ppr, rpr props
}

// tag is an inline element that is open: its start tag and its name.
type tag struct {
	start, name string
	// ltr is set on the span that holds the runs from left to right of a
	// paragraph from right to left (runDirection).
	ltr bool
}

// block converts a block of the body, of a cell, of a note or of a header.
func (c *converter) block(n roxmltree.Node, tc *cellStyle) {
	if c.check() != nil {
		return
	}
	switch n.TagName().Name() {
	case "p":
		c.paragraph(n, tc)
	case "tbl":
		c.table(n)
	case "sdt":
		if content, ok := child(n, "sdtContent"); ok {
			c.blocks(content, tc)
		}
	case "customXml", "ins", "moveTo", "sdtContent", "txbxContent":
		c.blocks(n, tc)
	case "AlternateContent":
		if choice, ok := alternative(n); ok {
			c.blocks(choice, tc)
		}
	case "altChunk":
		c.log.Debug("docx: alternative content left out")
	}
}

// blocks converts the children of n as blocks.
func (c *converter) blocks(n roxmltree.Node, tc *cellStyle) {
	if !c.enter() {
		return
	}
	defer c.leave()
	last, skip := cellEnd(n)
	frame := ""
	var group []roxmltree.Node
	for e := range n.Children() {
		if !e.IsElement() || skip && e.ID() == last {
			continue
		}
		e, ok := c.nextBlock(e, tc, &group, last, skip)
		if !ok {
			continue
		}
		c.openFrame(e, tc, &frame)
		c.block(e, tc)
	}
	c.closeFrame(&frame)
}

// nextBlock takes the block e of a sequence of blocks, and returns the
// block to convert. It is not ok when e waits in group for the next
// block, because Word joins them, see joinsNext. The returned block is
// then the paragraph of joinGroup, and joinBefore and joinAfter hold the
// paragraphs of group around it. last is the block of a cell that the
// conversion leaves out when skip is set.
func (c *converter) nextBlock(e roxmltree.Node, tc *cellStyle, group *[]roxmltree.Node, last roxmltree.NodeID, skip bool) (roxmltree.Node, bool) {
	c.joinBefore, c.joinAfter = nil, nil
	if c.joinsNext(e, tc, last, skip) {
		*group = append(*group, e)
		return roxmltree.Node{}, false
	}
	if len(*group) == 0 {
		return e, true
	}
	*group = append(*group, e)
	e, c.joinBefore, c.joinAfter = c.joinGroup(*group, tc)
	*group = nil
	return e, true
}

// markJoin returns how Word joins the paragraph p with the next paragraph:
// "deleted" when the mark of p is deleted, "hidden" when its mark is
// hidden, or "" when Word does not join them. Word shows the final text,
// with the deleted text left out, and leaves out the hidden text.
func (c *converter) markJoin(p roxmltree.Node, tc *cellStyle) string {
	ppr, ok := child(p, "pPr")
	if !ok {
		return ""
	}
	mark := props{}
	if r, ok := child(ppr, "rPr"); ok {
		if _, ok := child(r, "del"); ok {
			return "deleted"
		}
		if _, ok := child(r, "moveFrom"); ok {
			return "deleted"
		}
		mark = parseRPr(r)
	}
	if c.runBase(p, tc).over(mark).on("vanish") {
		return "hidden"
	}
	return ""
}

// runBase returns the properties of the runs of the paragraph p, from
// the defaults of the document, the cell tc and the style of p.
func (c *converter) runBase(p roxmltree.Node, tc *cellStyle) props {
	rpr := c.styles.rDefault
	if tc != nil {
		rpr = rpr.over(tc.rpr)
	}
	style := ""
	if ppr, ok := child(p, "pPr"); ok {
		style = parsePPr(ppr)["pStyle"]
	}
	if st := c.styles.get(style, "paragraph"); st != nil {
		rpr = rpr.over(st.rpr)
	}
	return rpr
}

// joinsNext reports whether Word joins the block e with the next block, as
// one paragraph: e and the next block are paragraphs, the mark of e is
// deleted or hidden, and neither ends a section or is in a frame. last is
// the block of a cell that the conversion leaves out when skip is set.
func (c *converter) joinsNext(e roxmltree.Node, tc *cellStyle, last roxmltree.NodeID, skip bool) bool {
	if e.TagName().Name() != "p" || hasSectPr(e) || hasFrame(e) || c.markJoin(e, tc) == "" {
		return false
	}
	next, ok := e.NextSiblingElement()
	return ok && next.TagName().Name() == "p" && !hasSectPr(next) && !hasFrame(next) && (!skip || next.ID() != last)
}

// joined returns the paragraphs that Word joins with the block e, with e,
// in their order, see joinsNext. The cell style does not count.
func (c *converter) joined(e roxmltree.Node) []roxmltree.Node {
	start := e
	for i := 0; i < maxJoined; i++ {
		prev, ok := start.PrevSiblingElement()
		if !ok || !c.joinsNext(prev, nil, 0, false) {
			break
		}
		start = prev
	}
	group := []roxmltree.Node{start}
	for n := start; len(group) < 2*maxJoined && c.joinsNext(n, nil, 0, false); {
		n, _ = n.NextSiblingElement()
		group = append(group, n)
	}
	return group
}

// maxJoined bounds the paragraphs that joined looks at on each side.
const maxJoined = 64

// shown returns the block that Word shows for the block e: the paragraph
// of joinGroup when e is joined with other paragraphs, else e.
func (c *converter) shown(e roxmltree.Node) roxmltree.Node {
	group := c.joined(e)
	if len(group) == 1 {
		return e
	}
	p, _, _ := c.joinGroup(group, nil)
	return p
}

// prevBlock returns the block before the block p, as Word shows them:
// the paragraphs that Word joins count as one.
func (c *converter) prevBlock(p roxmltree.Node) (roxmltree.Node, bool) {
	prev, ok := c.joined(p)[0].PrevSiblingElement()
	if !ok {
		return roxmltree.Node{}, false
	}
	return c.shown(prev), true
}

// nextBlockOf returns the block after the block p, as Word shows them: the
// paragraphs that Word joins count as one.
func (c *converter) nextBlockOf(p roxmltree.Node) (roxmltree.Node, bool) {
	group := c.joined(p)
	next, ok := group[len(group)-1].NextSiblingElement()
	if !ok {
		return roxmltree.Node{}, false
	}
	return c.shown(next), true
}

// hasFrame reports whether the paragraph p has a w:framePr.
func hasFrame(p roxmltree.Node) bool {
	ppr, ok := child(p, "pPr")
	if !ok {
		return false
	}
	_, ok = child(ppr, "framePr")
	return ok
}

// joinGroup returns the paragraph whose properties the paragraphs of group
// take when Word joins them into one, with the paragraphs before it and
// after it. Each paragraph of group but the last has a mark that is
// deleted or hidden, see markJoin.
//
// A paragraph whose mark is deleted joins the next paragraph, and takes
// its properties, as when the mark is deleted in Word. Word shows a
// paragraph whose mark is hidden on one line with the next paragraph,
// and the line has the properties of the first of them that shows text.
// When none shows text, it has the properties of the last
// (libreoffice/docx/merge-hidden-redline.docx and
// libreoffice/docx/hidden-para-separator.docx).
func (c *converter) joinGroup(group []roxmltree.Node, tc *cellStyle) (p roxmltree.Node, before, after []roxmltree.Node) {
	at, start := len(group)-1, 0
	for i, e := range group {
		if i < len(group)-1 && c.markJoin(e, tc) == "deleted" {
			continue
		}
		// group[start:i+1] is one paragraph, with the properties of e
		if c.showsText(group[start:i+1], tc) {
			at = i
			break
		}
		start = i + 1
	}
	return group[at], group[:at], group[at+1:]
}

// showsText reports whether one of the paragraphs ps shows a character or
// an object that is not hidden and not deleted.
func (c *converter) showsText(ps []roxmltree.Node, tc *cellStyle) bool {
	for _, p := range ps {
		base := c.runBase(p, tc)
		for d := range p.Descendants() {
			if !d.IsElement() || !contentNames[d.TagName().Name()] {
				continue
			}
			if c.visibleContent(d, p, base) {
				return true
			}
		}
	}
	return false
}

// visibleContent reports whether the content d of the paragraph p, whose
// runs have the properties base, is neither deleted nor hidden.
func (c *converter) visibleContent(d, p roxmltree.Node, base props) bool {
	for a := d; a.ID() != p.ID(); {
		switch a.TagName().Name() {
		case "del", "moveFrom", "pPr":
			return false
		case "r":
			if c.runProps(a, base).on("vanish") {
				return false
			}
		}
		parent, ok := a.ParentElement()
		if !ok {
			return false
		}
		a = parent
	}
	return true
}

// openFrame opens the frame of the block e, and closes the frame of the
// blocks before when e is not in it. frame is the key of the open frame,
// or "". The paragraphs of the same frame share a block, see frameOf.
func (c *converter) openFrame(e roxmltree.Node, tc *cellStyle, frame *string) {
	key, style := "", ""
	if tc == nil && e.TagName().Name() == "p" {
		key, style = c.frameOf(e)
	}
	if key == *frame {
		return
	}
	c.closeFrame(frame)
	if key != "" {
		c.w.WriteString(`<div class="frame" style="` + attrText(style) + `">`)
	}
	*frame = key
}

// closeFrame closes the frame of the key frame, when it is not "".
func (c *converter) closeFrame(frame *string) {
	if *frame != "" {
		c.w.WriteString("</div>")
		*frame = ""
	}
}

// frameOf returns the key and the style of the frame of the paragraph p,
// from the w:framePr of its properties, or "" for a paragraph that is not
// in such a frame. The paragraphs of the same key share the frame. Only a
// frame at a position from the margin, from the page or from the text,
// with text around it or above and below it, in the body of a section of
// one column, is a frame here. It floats at its position, see
// pageFloatCSS (D60). A frame
// of the width of its text takes the width of the column. A frame of a
// drop cap in the text floats at the left, and a drop cap in the margin
// stays a paragraph.
//
// A frame at the top of the text after it, at the left or at the right
// of its column, floats at that side, also in a header or a footer. It
// takes the width of its text when it has none. Word and LibreOffice put
// the number of the page in such a frame at the right of the header,
// beside the text of the header (poi/docx/word-with-attachments.docx).
func (c *converter) frameOf(p roxmltree.Node) (key, style string) {
	ppr, ok := child(p, "pPr")
	if !ok {
		return "", ""
	}
	fp, ok := child(ppr, "framePr")
	if !ok {
		return "", ""
	}
	attr := func(name string) string { return attrOf(fp, name) }
	if key, style, ok := textFrame(attr); ok {
		return key, style
	}
	if c.margin != "" {
		return "", ""
	}
	if attr("dropCap") == "drop" {
		// A drop cap floats at the left of the paragraph after it, which
		// wraps around it for the lines of its height, as in Word
		// (tdf150200.docx of LibreOffice).
		var s css
		s.set("float", "left")
		s.set("margin-right", pt(min(max(number(attr("hSpace"), 0)/20, 0), 720)))
		return "dropCap " + strconv.Itoa(c.paraSeq), s.String()
	}
	if d := attr("dropCap"); d != "" && d != "none" || attr("wrap") == "none" {
		return "", ""
	}
	sec := c.sections[c.section]
	position := ""
	switch y, align := number(attr("y"), 0)/20, attr("yAlign"); attr("vAnchor") {
	case "text":
		// A frame at a place from the text is below the top of the
		// paragraph after it, which is the place of the frame in the
		// flow (libreoffice/docx/tdf124423.docx).
		if align == "" || align == "inline" {
			position = "line " + pt(min(max(y, -maxDrawingSize), maxDrawingSize))
		}
	case "":
		// Word places a frame without w:vAnchor from the margin, as
		// pcVert 0 of MS-DOC does (libreoffice/docx/tdf112287.docx).
		position = c.position("margin", align, y)
	default:
		position = c.position(attr("vAnchor"), align, y)
	}
	if position == "" || sec.cols > 1 {
		return "", ""
	}
	colWidth := sec.width - sec.left - sec.right - sec.gutter
	w := min(max(number(attr("w"), 0)/20, 0), maxDrawingSize)
	if w == 0 {
		w = colWidth
	}
	x := anchorX(attr("hAnchor"), attr("xAlign"), number(attr("x"), 0)/20, w, colWidth, sec)
	h := min(max(number(attr("h"), 0)/20, 0), maxDrawingSize)
	hs := min(max(number(attr("hSpace"), 0)/20, 0), 720)
	vs := min(max(number(attr("vSpace"), 0)/20, 0), 720)
	var s css
	s.set("width", pt(w))
	switch {
	case h > 0 && attr("hRule") == "exact":
		s.set("height", pt(h))
	case h > 0:
		s.set("min-height", pt(h))
	}
	if h > 0 {
		// The last paragraph fills the height of the frame, so that the
		// box of its borders is the frame, as in Word
		// (libreoffice/docx/tdf112287.docx). See the class frame of the
		// style sheet.
		s.set("display", "flex")
		s.set("flex-direction", "column")
	}
	pageFloatCSS(&s, x, w, colWidth, [4]float64{vs, hs, vs, hs}, attr("wrap") != "notBeside", position)
	var k strings.Builder
	for _, name := range [...]string{"w", "h", "hRule", "wrap", "vAnchor", "hAnchor", "x", "xAlign", "y", "yAlign", "hSpace", "vSpace"} {
		k.WriteString(attr(name))
		k.WriteByte(0)
	}
	return k.String(), s.String()
}

// inFrame reports whether the paragraph p is in a frame, see frameOf.
func (c *converter) inFrame(p roxmltree.Node) bool {
	key, _ := c.frameOf(p)
	return key != ""
}

// textFrame returns the key and the style of a frame at the top of the
// text after it, at the left or at the right of its column, from the
// attributes attr of its w:framePr, see frameOf. ok is false for another
// frame.
func textFrame(attr func(string) string) (key, style string, ok bool) {
	side := attr("xAlign")
	switch {
	case side != "left" && side != "right",
		attr("vAnchor") != "" && attr("vAnchor") != "text",
		attr("hAnchor") != "" && attr("hAnchor") != "margin" && attr("hAnchor") != "text",
		attr("dropCap") != "" && attr("dropCap") != "none",
		attr("wrap") == "none" || attr("wrap") == "notBeside",
		attr("yAlign") != "" && attr("yAlign") != "inline",
		math.Abs(number(attr("y"), 0)) > 20:
		return "", "", false
	}
	hs := min(max(number(attr("hSpace"), 0)/20, 0), 720)
	var s css
	s.set("float", side)
	if side == "left" {
		s.set("margin-right", pt(hs))
	} else {
		s.set("margin-left", pt(hs))
	}
	if w := min(max(number(attr("w"), 0)/20, 0), maxDrawingSize); w > 0 {
		s.set("width", pt(w))
	}
	if h := min(max(number(attr("h"), 0)/20, 0), maxDrawingSize); h > 0 {
		s.set(pick(attr("hRule") == "exact", "height", "min-height"), pt(h))
	}
	key = "text"
	for _, name := range [...]string{"w", "h", "hRule", "wrap", "hAnchor", "xAlign", "hSpace"} {
		key += "\x00" + attr(name)
	}
	return key, s.String(), true
}

// inTextFrame reports whether the paragraph p is in a frame at the top of
// the text after it, see textFrame. Such a frame floats beside the text,
// and adds nothing to the height of a header or a footer.
func inTextFrame(p roxmltree.Node) bool {
	ppr, ok := child(p, "pPr")
	if !ok {
		return false
	}
	fp, ok := child(ppr, "framePr")
	if !ok {
		return false
	}
	_, _, ok = textFrame(func(name string) string { return attrOf(fp, name) })
	return ok
}

// cellEnd returns the empty paragraph that ends the cell n after a table,
// which takes no height in Word, and false when there is none. A cell must
// end with a paragraph, so Word writes one after a table that ends a cell.
func cellEnd(n roxmltree.Node) (roxmltree.NodeID, bool) {
	if n.TagName().Name() != "tc" {
		return 0, false
	}
	prev, last := "", ""
	var id roxmltree.NodeID
	var p roxmltree.Node
	for e := range n.Children() {
		if e.IsElement() {
			prev, last = last, e.TagName().Name()
			id, p = e.ID(), e
		}
	}
	if prev == "tbl" && last == "p" && empty(p) {
		return id, true
	}
	return 0, false
}

// alternative returns the content of mc:AlternateContent that the
// conversion uses: the first mc:Choice, else the mc:Fallback.
func alternative(n roxmltree.Node) (roxmltree.Node, bool) {
	if choice, ok := child(n, "Choice"); ok {
		return choice, true
	}
	return child(n, "Fallback")
}

// wordSpaces are the spaces that Word leaves out of the height of a line
// at its end: a space, a tab, an en space, an em space and a four-per-em
// space, as -ivy-trailing-height of the layout.
const wordSpaces = " \t   "

// contentNames are the elements of a paragraph that show something.
var contentNames = map[string]bool{
	"t": true, "tab": true, "ptab": true, "drawing": true, "pict": true, "object": true,
	"sym": true, "br": true, "cr": true, "footnoteReference": true, "endnoteReference": true,
	"fldSimple": true, "noBreakHyphen": true, "oMath": true,
}

// empty reports whether the paragraph p shows nothing but its mark. The
// properties of p do not count, so a w:tab of its w:tabs is no content.
func empty(p roxmltree.Node) bool {
	for e := range p.Children() {
		if !e.IsElement() || e.TagName().Name() == "pPr" {
			continue
		}
		for d := range e.Descendants() {
			if d.IsElement() && contentNames[d.TagName().Name()] {
				return false
			}
		}
	}
	return true
}

// spacesOnly reports whether the paragraph p shows only spaces and tabs of
// wordSpaces, besides its mark.
func spacesOnly(p roxmltree.Node) bool {
	for e := range p.Children() {
		if !e.IsElement() || e.TagName().Name() == "pPr" {
			continue
		}
		for d := range e.Descendants() {
			if !d.IsElement() || !contentNames[d.TagName().Name()] {
				continue
			}
			switch d.TagName().Name() {
			case "tab", "ptab":
			case "t":
				if v, _ := d.Text(); strings.Trim(v, wordSpaces) != "" {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// clearOnly returns the value of the CSS property clear for the paragraph
// p when its only content is a break of a line that clears the floats, such
// as `<w:br w:clear="all"/>`, or "". Word puts the line of such a break
// beside the floats, where it shows nothing, and the mark of the paragraph
// on a line below them (page 2 of aspose/docx/rendering.docx).
func clearOnly(p roxmltree.Node) string {
	v := ""
	for e := range p.Children() {
		if !e.IsElement() || e.TagName().Name() == "pPr" {
			continue
		}
		for d := range e.Descendants() {
			if !d.IsElement() || !contentNames[d.TagName().Name()] {
				continue
			}
			if d.TagName().Name() != "br" || v != "" {
				return ""
			}
			switch ooxml.Attr(d, "clear") {
			case "all":
				v = "both"
			case "left", "right":
				v = ooxml.Attr(d, "clear")
			default:
				return ""
			}
		}
	}
	return v
}

// styleID returns the id of the style of the paragraph p, or "".
func styleID(p roxmltree.Node) string {
	if ppr, ok := child(p, "pPr"); ok {
		if s, ok := child(ppr, "pStyle"); ok {
			return ooxml.Attr(s, "val")
		}
	}
	return ""
}

// startsWithDrawing reports whether the first content of the paragraph p
// is an inline drawing, before any text.
func startsWithDrawing(p roxmltree.Node) bool {
	for d := range p.Descendants() {
		if !d.IsElement() {
			continue
		}
		switch d.TagName().Name() {
		case "t", "delText", "instrText":
			if s, _ := d.Text(); s != "" {
				return false
			}
		case "tab", "sym", "br", "cr":
			return false
		case "inline":
			return true
		}
	}
	return false
}

// numbered reports whether the element n is a paragraph of a list: a
// w:p whose properties or style give a numbering other than 0.
func (c *converter) numbered(n roxmltree.Node) bool {
	if n.TagName().Name() != "p" {
		return false
	}
	id := c.paraProps(n)["numId"]
	return id != "" && id != "0"
}

// paraProps returns the properties of the paragraph n with those of its
// style and of the defaults.
func (c *converter) paraProps(n roxmltree.Node) props {
	direct := props{}
	if ppr, ok := child(n, "pPr"); ok {
		direct = parsePPr(ppr)
	}
	merged := c.styles.pDefault
	if st := c.styles.get(direct["pStyle"], "paragraph"); st != nil {
		merged = merged.over(st.ppr)
	}
	return merged.over(direct)
}

// shadeGroup reports whether the element n is a paragraph with the shading
// shd and no border. Word joins paragraphs next to each other with the same
// shading into one block, and shades the space between them, as the empty
// shaded paragraphs over a picture of tdf161718.docx of LibreOffice show.
func (c *converter) shadeGroup(n roxmltree.Node, shd string) (props, bool) {
	if n.TagName().Name() != "p" || shd == "" || shd == "none" {
		return nil, false
	}
	pp := c.paraProps(n)
	if pp["shd"] != shd {
		return nil, false
	}
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		if v, _ := border(pp["bdr."+side]); v != "" {
			return nil, false
		}
	}
	return pp, true
}

// boxKey returns the properties of the element n when it is a paragraph
// with a border, with the key of its borders and its indents. Word draws
// one box around the paragraphs that follow each other with the same key.
func (c *converter) boxKey(n roxmltree.Node) (props, string, bool) {
	if n.TagName().Name() != "p" {
		return nil, "", false
	}
	pp := c.paraProps(n)
	on := false
	var b strings.Builder
	for _, side := range [...]string{"top", "left", "bottom", "right", "between", "bar"} {
		v := pp["bdr."+side]
		if w, _ := border(v); w != "" {
			on = true
		}
		b.WriteString(v + "|")
	}
	b.WriteString(pp["ind.left"] + "|" + pp["ind.right"])
	// The paragraphs of another frame, or of no frame, have a box of
	// their own (libreoffice/docx/tdf124423.docx).
	if ppr, ok := child(n, "pPr"); ok {
		if fp, ok := child(ppr, "framePr"); ok {
			for a := range fp.Attributes() {
				b.WriteString("|" + a.Name() + "=" + a.Value())
			}
		}
	}
	return pp, b.String(), on
}

// boxJoins reports whether the paragraph p shares the box of its borders
// with the paragraph before it and with the paragraph after it, and gives
// the spacing after the paragraph before it, in points. A break of the
// page before a paragraph starts a new box.
func (c *converter) boxJoins(p roxmltree.Node) (prev, next bool, prevAfter float64) {
	pp, key, ok := c.boxKey(p)
	if !ok {
		return false, false, 0
	}
	if n, ok := c.prevBlock(p); ok && !pp.on("pageBreakBefore") {
		if np, k, ok := c.boxKey(n); ok && k == key {
			prev, prevAfter = true, np.num("spacing.after", 0)/20
		}
	}
	if n, ok := c.nextBlockOf(p); ok {
		if np, k, ok := c.boxKey(n); ok && k == key && !np.on("pageBreakBefore") {
			next = true
		}
	}
	return prev, next, prevAfter
}

// paragraph converts a w:p element.
func (c *converter) paragraph(p roxmltree.Node, tc *cellStyle) {
	// The paragraphs that Word joins with p, see joinGroup. The paragraphs
	// of a text box in p are not joined with them.
	joinBefore, joinAfter := c.joinBefore, c.joinAfter
	c.joinBefore, c.joinAfter = nil, nil
	joined := len(joinBefore)+len(joinAfter) > 0
	if !joined && c.endsBeforePage(p) {
		return
	}
	if t, ok := c.hf.tops[p.ID()]; ok && c.margin != "" {
		c.hfTop = t
	}
	direct, mark := props{}, props{}
	if ppr, ok := child(p, "pPr"); ok {
		direct = parsePPr(ppr)
		if r, ok := child(ppr, "rPr"); ok {
			mark = parseRPr(r)
		}
	}
	sppr, srpr := props{}, props{}
	if st := c.styles.get(direct["pStyle"], "paragraph"); st != nil {
		sppr, srpr = st.ppr, st.rpr
	}
	tblP, tblR := props{}, props{}
	if tc != nil {
		tblP, tblR = tc.ppr, tc.rpr
	}
	base := c.styles.pDefault.over(tblP).over(sppr)
	merged := base.over(direct)
	var marker string
	var lvl *level
	if id := merged["numId"]; id != "" && id != "0" {
		ilvl, _ := strconv.Atoi(merged["ilvl"])
		if m, l, ok := c.numbering.next(id, ilvl, c.styles); ok {
			marker, lvl = m, l
		}
	}
	ppr := base
	if lvl != nil {
		ppr = ppr.over(lvl.ppr)
		if _, ok := direct["numId"]; !ok {
			ppr = ppr.over(c.styles.numberingIndent(direct["pStyle"]))
		}
	}
	ppr = ppr.over(direct)
	rpr := c.styles.rDefault.over(tblR).over(srpr)
	isEmpty := empty(p)
	for _, j := range slices.Concat(joinBefore, joinAfter) {
		isEmpty = isEmpty && empty(j)
	}
	if isEmpty || !joined && floatsOnly(p) {
		// The line of a paragraph that shows only its mark, or only
		// drawings that float, has the font of the mark, as in Word
		// (tdf158349-sd-tstream-state-stack.docx of LibreOffice).
		rpr = rpr.over(mark)
	}
	if rpr.on("vanish") && isEmpty {
		return
	}
	// The paragraph takes the font of its largest run, so that the strut
	// of its lines has the height of a line of that run, as the lines of
	// Word have. A strut of another font makes the lines taller. The runs
	// take their properties from rpr, and write the font of their own when
	// it is not the font of the paragraph.
	line := c.lineFont(p, rpr)
	if !isEmpty && !joined && spacesOnly(p) {
		// Word gives a paragraph of only spaces and tabs the height of
		// its mark, as an empty paragraph (D52).
		line = c.lineFont(p, rpr.over(mark))
	}
	lineParent, lineMult := c.lineParent, c.lineMult
	c.lineParent, c.lineMult = line, c.runLineMultiple(ppr, line)
	defer func() { c.lineParent, c.lineMult = lineParent, lineMult }()

	style, before := c.paragraphStyle(p, ppr, line)
	if v := clearOnly(p); v != "" && c.floatSeq > 0 && c.paraSeq+1-c.floatSeq <= 3 {
		if style != "" {
			style += "; "
		}
		style += "clear: " + v
	}
	if v := c.hyphenationStyle(ppr); v != "" {
		if style != "" {
			style += "; "
		}
		style += v
	}
	lang := c.hyphenationLang(rpr["lang"], "")
	paraLang := c.paraLang
	c.paraLang = c.textLang(rpr["lang"])
	defer func() { c.paraLang = paraLang }()
	start := `<p` + lang + ` style="` + attrText(style) + `">`
	pictures := !joined && pictureOnly(p)
	if pictures {
		start = `<p class="pictures"` + lang + ` style="` + attrText(style) + `">`
	}
	para, open, breakAt, paraLeft, paraBefore, endBreak, paraRTL := c.para, c.open, c.breakAt, c.paraLeft, c.paraBefore, c.endBreak, c.paraRTL
	left, _ := physicalIndents(ppr)
	c.para, c.open, c.breakAt, c.paraLeft, c.paraBefore, c.endBreak, c.paraRTL = start, nil, -1, left, before, nil, ppr.on("bidi")
	if br, ok := c.endPageBreak(p); ok {
		c.endBreak = &br
	}
	c.paraSeq++
	defer func() {
		c.para, c.open, c.breakAt, c.paraLeft, c.paraBefore, c.endBreak, c.paraRTL = para, open, breakAt, paraLeft, paraBefore, endBreak, paraRTL
	}()
	if len(c.anchored) > 0 && !c.anchoring && inMainBody(p) {
		// The floating tables before the paragraph float from its top,
		// as Word places them.
		c.writeAnchored()
	}
	c.w.WriteString(start)
	mark0 := c.w.Len()
	if lvl != nil && marker != "" {
		mr := rpr.over(mark).over(lvl.rpr)
		height := ""
		if font := c.font(mr["font"]); isSymbolFont(font) {
			if strings.EqualFold(font, "symbol") {
				// Word gives the line of a bullet of Symbol the height of
				// a line of Symbol, which is higher than a line of most
				// fonts, as on page 2 of poi/docx/form-footnotes.docx.
				height = c.lineHeight(ppr, mr)
			}
			codes, ok := symbolCodes(lvl.text)
			if lvl.format == "bullet" && ok && c.drawsAll(font, codes) {
				// The program has the symbol font, which draws the
				// bullet as Word does.
				marker = codes
			} else {
				// The marker holds Unicode characters, which the font of
				// the text draws.
				mr["font"] = rpr["font"]
			}
		} else if font != c.font(line["font"]) && c.lineRatio(mr)*fontSize(mr) <= c.lineRatio(line)*fontSize(line) {
			// Word gives a line the height of the highest line of its
			// fonts. A marker of a font with a lower line, such as Courier
			// New, does not make the line higher, as on page 3 of
			// aspose/docx/rendering.docx. In CSS, its descent can.
			height = "0"
		}
		if startsWithDrawing(p) {
			// Word never breaks the line after the number, also when the
			// picture after it overflows the line, as the chart of
			// poi/docx/chartex.docx does
			c.w.WriteString(`<span style="white-space: nowrap">`)
			c.nowrap, c.nowrapDepth = true, len(c.open)
		}
		if pictures {
			// the pictures sit at the bottom of the line, and the number
			// sits on their baseline, as in Word
			height = "bottom"
		}
		c.marker(marker, lvl, ppr, mr, rpr, height)
	}
	for _, j := range joinBefore {
		c.inlines(j, c.runBase(j, tc))
	}
	c.inlines(p, rpr)
	for _, j := range joinAfter {
		c.inlines(j, c.runBase(j, tc))
	}
	for i := len(c.open) - 1; i >= 0; i-- {
		c.w.WriteString("</" + c.open[i].name + ">")
	}
	if c.nowrap {
		c.w.WriteString("</span>")
		c.nowrap = false
	}
	switch {
	case c.w.Len() == mark0:
		// An empty paragraph takes the height of one line, as in Word.
		c.w.WriteString("<br/>")
	case (lvl == nil || marker == "") && !joined && floatsOnly(p):
		// A paragraph of floats has no line in HTML. In Word, its mark
		// is on a line.
		c.w.WriteString("<br/>")
	case endsWithBreak(c.w.String()[mark0:]):
		// In Word, the mark of a paragraph after a break of a line is on
		// a line of its own. In HTML, a break at the end of a block
		// starts no line.
		c.w.WriteString(c.markLine(line, rpr.over(mark)))
	}
	c.w.WriteString("</p>")
}

// markLine returns the HTML of the line that holds only the mark of a
// paragraph, after a break of a line. The paragraph has the font line, and
// the mark has the properties mark. Word gives the mark its own font on
// such a line, and only there. A line with text does not count the mark,
// as round 21 of the review measured in Word, in the compatibility modes
// 12 and 15 (D119).
func (c *converter) markLine(line, mark props) string {
	mr := line.over(props{})
	same := true
	for _, k := range [...]string{"font", "font.ea", "sz"} {
		if v, ok := mark[k]; ok && v != line[k] {
			mr[k], same = v, false
		}
	}
	if same {
		return "<br/>"
	}
	// The layout gives an empty inline element no line, so a zero width
	// space holds the line of the font of the mark.
	return `<span style="` + attrText(c.runStyle(mr, line)) + "\">\u200b</span>"
}

// endsWithBreak reports whether the HTML s ends with a break of a line,
// before the end tags of its inline elements.
func endsWithBreak(s string) bool {
	for {
		i := strings.LastIndex(s, "</")
		if i < 0 || !strings.HasSuffix(s, ">") {
			break
		}
		switch s[i+2 : len(s)-1] {
		case "span", "a", "sup", "sub":
			s = s[:i]
			continue
		}
		break
	}
	return strings.HasSuffix(s, "<br/>")
}

// attrText returns s escaped for an attribute.
func attrText(s string) string {
	var b strings.Builder
	escape(&b, s, true)
	return b.String()
}

// hasSectPr reports whether the paragraph p ends a section, with a
// w:sectPr in its w:pPr.
func hasSectPr(p roxmltree.Node) bool {
	ppr, ok := child(p, "pPr")
	if !ok {
		return false
	}
	_, ok = child(ppr, "sectPr")
	return ok
}

// endsBeforePage reports whether the paragraph p only ends a section of
// the body, with nothing in it. Its line shows nothing, and the layout
// leaves it out. Word keeps such a paragraph on the page of its section,
// even when the bottom of the page has no room for its line, and the line
// would otherwise make a blank page before the next section. Word gives
// no line to such a paragraph before a continuous section either, of
// another number of columns
// (libreoffice/docx/tdf135343-column-section-break-c15.docx) or of the
// same, as Word 2024 on the Windows VM shows in the modes 11, 12 and 15.
// Before a continuous section of the same number of columns, such a
// paragraph keeps its line when it is the whole section, as the empty
// section of page 2 of aspose/docx/rendering.docx, or when it follows a
// table, as the paragraph after the first table of
// libreoffice/docx/floattable-next-leaf-in-section.docx, which Word puts
// on 4 pages.
func (c *converter) endsBeforePage(p roxmltree.Node) bool {
	if c.margin != "" || c.nested > 0 || c.section+1 >= len(c.sections) || !hasSectPr(p) || !empty(p) {
		return false
	}
	if parent, ok := p.ParentElement(); !ok || parent.TagName().Name() != "body" {
		return false
	}
	if next := c.sections[c.section+1]; next.typ == "continuous" && next.cols == c.sections[c.section].cols {
		prev, ok := p.PrevSiblingElement()
		return ok && prev.TagName().Name() == "p" && !hasSectPr(prev)
	}
	return true
}

// endPageBreak returns the page break at the end of the paragraph p, after
// all its content, when p ends a section of the body and the next section
// starts a new page. The new page of the section is the page of the
// break, and Word makes no blank page for the mark of p after the break
// (page 3 of libreoffice/docx/tdf32363.docx).
func (c *converter) endPageBreak(p roxmltree.Node) (roxmltree.Node, bool) {
	if c.margin != "" || c.nested > 0 || c.section+1 >= len(c.sections) || !hasSectPr(p) ||
		c.sections[c.section+1].typ == "continuous" {
		return roxmltree.Node{}, false
	}
	if parent, ok := p.ParentElement(); !ok || parent.TagName().Name() != "body" {
		return roxmltree.Node{}, false
	}
	var last roxmltree.Node
	found := false
	for e := range p.Children() {
		if !e.IsElement() || e.TagName().Name() == "pPr" {
			continue
		}
		for d := range e.Descendants() {
			if !d.IsElement() || !contentNames[d.TagName().Name()] {
				continue
			}
			found = d.TagName().Name() == "br" && ooxml.Attr(d, "type") == "page"
			last = d
		}
	}
	return last, found
}

// lineFont returns the properties rpr of the runs of the paragraph p with
// the font and the size of most of its text. A run of a larger font makes
// its own line taller, as in Word. A paragraph without text, such as one of
// pictures and breaks, takes the font of its first run that shows
// something. Word gives the lines of such a paragraph the height of that
// font, as on page 9 of poi/docx/drawing.docx. A run of complex script
// counts with its font cs and its size w:szCs, which draw it, as the Arabic
// text of poi/docx/stress011.docx shows. A run of mostly East Asian text
// gives the line the line of its East Asian font (lineEastAsian).
func (c *converter) lineFont(p roxmltree.Node, rpr props) props {
	type font struct {
		font, ea, sz string
		// eastAsian is true for a run of mostly East Asian text, and
		// hangul for a run that holds Hangul
		eastAsian, hangul bool
		// cs is the font and the size of a run of complex script, which
		// draws with them
		cs string
	}
	count := map[font]int{}
	runs := map[font]props{}
	var best, first props
	most := 0
	n := 0
	for d := range p.Descendants() {
		if !d.IsElement() || d.TagName().Name() != "r" || inDrawing(d, p) {
			continue
		}
		if n++; n > 256 {
			break
		}
		chars, shows, blank := 0, false, true
		var text strings.Builder
		for t := range d.Children() {
			if !t.IsElement() {
				continue
			}
			name := t.TagName().Name()
			switch name {
			case "t":
				v, _ := t.Text()
				chars += len(v)
				text.WriteString(v)
				blank = blank && strings.Trim(v, wordSpaces) == ""
			case "tab", "ptab":
			default:
				blank = blank && !contentNames[name]
			}
			shows = shows || contentNames[name]
		}
		if blank {
			// Word does not count the spaces and the tabs at the end of a
			// line in its height, so a run of only spaces or tabs does not
			// give the paragraph its font (libreoffice/docx/tdf153136.docx).
			// In the mode of Word 2003 too, such a paragraph takes the
			// height of its mark (poi/docx/illustrative-cases.docx, D52).
			continue
		}
		if chars == 0 && (!shows || first != nil) {
			continue
		}
		run := rpr
		if r, ok := child(d, "rPr"); ok {
			direct := parseRPr(r)
			if id := direct["rStyle"]; id != "" {
				if st := c.styles.get(id, "character"); st != nil {
					run = run.over(st.rpr)
				}
			}
			run = run.over(direct)
		}
		if run.on("vanish") || run["vertAlign"] == "superscript" || run["vertAlign"] == "subscript" {
			continue
		}
		if chars == 0 {
			first = run
			continue
		}
		// Word gives a line of East Asian text the line of the East Asian
		// font that draws it (lineRatio)
		run = eastAsianText(run, text.String())
		k := font{font: run["font"], ea: run["font.ea"], sz: run["sz"], eastAsian: run[lineEastAsian] != "", hangul: run[lineHangul] != ""}
		if complexScript(run) {
			k.cs = run["font.cs"] + "/" + run["szCs"]
		}
		if _, ok := runs[k]; !ok {
			runs[k] = run
		}
		count[k] += chars
		if count[k] > most {
			best, most = runs[k], count[k]
		}
	}
	if best == nil {
		best = first
	}
	if best == nil {
		return rpr
	}
	out := rpr.over(props{})
	for _, k := range [...]string{"font", "font.ea", "sz", "font.cs", "szCs", "rtl", "cs", lineEastAsian, lineHangul} {
		if v, ok := best[k]; ok {
			out[k] = v
		} else {
			delete(out, k)
		}
	}
	return out
}

// pictureOnly reports whether the paragraph p shows pictures and no text.
// Word puts the bottom of a picture on a line without text at the bottom of
// the line, which is as high as the picture or as a line of the font, as on
// page 9 of poi/docx/drawing.docx.
func pictureOnly(p roxmltree.Node) bool {
	pictures := false
	for d := range p.Descendants() {
		if !d.IsElement() {
			continue
		}
		switch d.TagName().Name() {
		case "drawing", "pict", "object":
			if !pictures {
				r, ok := d.ParentElement()
				// A drawing of mc:AlternateContent is in mc:Choice or
				// mc:Fallback, in the run (the header of
				// poi/docx/stress017.docx).
				for ok && (r.TagName().Name() == "Choice" || r.TagName().Name() == "Fallback" || r.TagName().Name() == "AlternateContent") {
					r, ok = r.ParentElement()
				}
				pictures = ok && r.TagName().Name() == "r" && !inDrawing(r, p)
			}
		case "t":
			if v, _ := d.Text(); v != "" {
				if r, ok := d.ParentElement(); ok && !inDrawing(r, p) {
					return false
				}
			}
		case "sym", "fldSimple", "oMath", "footnoteReference", "endnoteReference":
			if !inDrawing(d, p) {
				return false
			}
		}
	}
	return pictures
}

// floatsOnly reports whether the content of the paragraph p is only
// drawings that float beside the text: anchored drawings with text around
// them or without wrap. A VML shape, a drawing above and below the text
// and any other content make it false.
func floatsOnly(p roxmltree.Node) bool {
	n := 0
	var walk func(e roxmltree.Node) bool
	walk = func(e roxmltree.Node) bool {
		for d := range e.Children() {
			if !d.IsElement() {
				continue
			}
			switch name := d.TagName().Name(); {
			case name == "pPr" || name == "rPr" || name == "Fallback":
			case name == "drawing":
				a, ok := child(d, "anchor")
				if !ok {
					return false
				}
				if _, ok := child(a, "wrapTopAndBottom"); ok {
					return false
				}
				n++
			case name == "pict":
				if !vmlFloats(d) {
					return false
				}
				n++
			case contentNames[name] || name == "object":
				return false
			default:
				if !walk(d) {
					return false
				}
			}
		}
		return true
	}
	return walk(p) && n > 0
}

// vmlFloats reports whether the VML picture pict holds only shapes out of
// the flow: shapes at an absolute position that the text does not go
// above and below. A paragraph of such shapes keeps its line in Word, as
// the paragraphs of the text boxes of
// libreoffice/docx/textframe-gradient.docx do.
func vmlFloats(pict roxmltree.Node) bool {
	n := 0
	for e := range pict.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "shapetype":
			continue
		case "rect", "roundrect", "oval", "shape", "group", "line":
		default:
			return false
		}
		if vmlStyle(e)["position"] != "absolute" {
			return false
		}
		if w, ok := child(e, "wrap"); ok && ooxml.Attr(w, "type") == "topAndBottom" {
			return false
		}
		n++
	}
	return n > 0
}

// inDrawing reports whether the run r of the paragraph p is in a drawing or
// a text box of p, which has paragraphs of its own.
func inDrawing(r, p roxmltree.Node) bool {
	for a := range r.Ancestors() {
		if a == p {
			return false
		}
		switch a.TagName().Name() {
		case "drawing", "pict", "object", "txbxContent":
			return true
		}
	}
	return false
}

// inCell reports whether the paragraph p is in a cell of a table.
func inCell(p roxmltree.Node) bool {
	parent, ok := p.ParentElement()
	return ok && parent.TagName().Name() == "tc"
}

// inTable reports whether the paragraph p is in a table, at any depth.
func inTable(p roxmltree.Node) bool {
	for a := range p.Ancestors() {
		if a.IsElement() && a.TagName().Name() == "tc" {
			return true
		}
	}
	return false
}

// inBody reports whether the paragraph p is in the body of the document.
func inBody(p roxmltree.Node) bool {
	parent, ok := p.ParentElement()
	return ok && parent.TagName().Name() == "body"
}

// physicalIndents returns the indents in points of a paragraph with the
// properties ppr at its left and at its right side. Word reads left and
// right of w:ind as the start and the end of the paragraph, so a paragraph
// of right-to-left text (w:bidi) has its left indent at the right, as
// ECMA-376 Part 1, 17.3.1.12 says (poi/docx/stress004.docx).
func physicalIndents(ppr props) (left, right float64) {
	left, right = ppr.num("ind.left", 0)/20, ppr.num("ind.right", 0)/20
	if ppr.on("bidi") {
		return right, left
	}
	return left, right
}

// prevAfter returns the spacing after the paragraph before the paragraph
// p in points, or 0 when the block before p is not a paragraph.
func (c *converter) prevAfter(p roxmltree.Node) float64 {
	prev, ok := c.prevBlock(p)
	if !ok || prev.TagName().Name() != "p" {
		return 0
	}
	pp := c.paraProps(prev)
	if pp.on("contextualSpacing") && styleID(prev) == styleID(p) {
		return 0
	}
	if pp.on("spacing.afterAutospacing") {
		return 14
	}
	return pp.num("spacing.after", 0) / 20
}

// paragraphStyle returns the style attribute of a paragraph with the
// properties ppr, whose runs have the properties rpr, and its spacing
// before in points when the spacing is a margin, less the spacing after
// the paragraph before it, or 0.
func (c *converter) paragraphStyle(p roxmltree.Node, ppr, rpr props) (string, float64) {
	var s css
	for _, d := range c.inherited(rpr) {
		s.set(d.name, d.value)
	}
	left, right := physicalIndents(ppr)
	indent := ppr.num("ind.firstLine", 0)/20 - ppr.num("ind.hanging", 0)/20
	before := ppr.num("spacing.before", 0) / 20
	after := ppr.num("spacing.after", 0) / 20
	// The automatic spacing of HTML is 14 points, which collapses with the
	// spacing of the paragraph before, as the margins of HTML do. The first
	// paragraph of a cell or of the body has none before, and the last
	// paragraph of a cell none after.
	// Word leaves out the automatic spacing between two paragraphs of
	// lists, as HTML puts no margin between the items of a list.
	autoBefore := ppr.on("spacing.beforeAutospacing")
	if autoBefore {
		before = 14
		if prev, ok := c.prevBlock(p); !ok && (inCell(p) || inBody(p)) || ok && prev.TagName().Name() == "tcPr" ||
			ok && c.numbered(prev) && c.numbered(p) {
			before = 0
		}
	}
	if ppr.on("spacing.afterAutospacing") {
		after = 14
		if next, ok := c.nextBlockOf(p); !ok && inCell(p) || ok && c.numbered(next) && c.numbered(p) {
			after = 0
		}
	}
	if ppr.on("contextualSpacing") {
		id := styleID(p)
		if prev, ok := c.prevBlock(p); ok && prev.TagName().Name() == "p" && styleID(prev) == id {
			before = 0
		}
		if next, ok := c.nextBlockOf(p); ok && next.TagName().Name() == "p" && styleID(next) == id {
			after = 0
		}
	}
	// A paragraph in a box of borders with the paragraph before it has
	// the border between them at the top, and the spacing between them in
	// the box. Word draws a border at the left or at the right outside the
	// indent, at its distance from the text.
	joinPrev, joinNext, prevAfter := c.boxJoins(p)
	boxed := ppr["shd"] != "" && ppr["shd"] != "none"
	topSpace, hasTop := 0.0, false
	bottomSpace, hasBottom := 0.0, false
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		key := side
		switch {
		case side == "top" && joinPrev:
			key = "between"
		case side == "bottom" && joinNext:
			continue
		}
		v, space := border(ppr["bdr."+key])
		if v == "" {
			continue
		}
		boxed = true
		s.set("border-"+side, v)
		if lines := borderLines(ppr["bdr."+key]); lines != "" {
			s.set("-ivy-border-"+side+"-lines", lines)
		}
		width, _ := borderLine(ppr["bdr."+key])
		switch side {
		case "top":
			topSpace, hasTop = space, true
		case "bottom":
			bottomSpace, hasBottom = space, true
		case "left":
			left -= space + width
		case "right":
			right -= space + width
		}
		if side != "top" {
			s.set("padding-"+side, pt(space))
		}
	}
	switch {
	case joinNext:
		if after > 0 {
			s.set("padding-bottom", pt(after))
		}
		after = 0
	case hasBottom && after > 0 && c.margin == "" && c.inFrame(p):
		// The box of the borders of the last paragraph of a frame holds
		// its spacing after, as in Word (libreoffice/docx/tdf124423.docx).
		s.set("padding-bottom", pt(bottomSpace+after))
		after = 0
	}
	switch {
	case joinPrev:
		gap := before
		if !c.addSpacing {
			gap = max(before-prevAfter, 0)
		}
		if gap+topSpace > 0 {
			s.set("padding-top", pt(gap+topSpace))
		}
		before = 0
	case hasTop:
		s.set("padding-top", pt(topSpace))
	}
	if left != 0 {
		s.set("margin-left", pt(left))
	}
	if right != 0 {
		s.set("margin-right", pt(right))
	}
	if indent != 0 {
		s.set("text-indent", pt(indent))
	}
	// Between two paragraphs, Word puts the larger of the spacing after
	// the first one and the spacing before the second one, as the margins
	// of CSS collapse. With addSpacing, Word adds the two, and the spacing
	// before is a padding, which does not collapse with the margin of the
	// spacing after. A paragraph with a border or a shading keeps a margin,
	// which its border and its shading do not hold. The spacing after is a
	// margin, which the bottom of a page cuts, as in Word.
	// A paragraph in a group of the same shading holds the space to the
	// next one of the group in its shading, and the next one adds none
	if _, ok := c.shadeGroup(p, ppr["shd"]); ok {
		if prev, ok := c.prevBlock(p); ok {
			if _, ok := c.shadeGroup(prev, ppr["shd"]); ok {
				before = 0
			}
		}
		if next, ok := c.nextBlockOf(p); ok {
			if np, ok := c.shadeGroup(next, ppr["shd"]); ok {
				// The next paragraph of the same style with
				// w:contextualSpacing adds no spacing before it
				nb := np.num("spacing.before", 0) / 20
				if np.on("contextualSpacing") && styleID(next) == styleID(p) {
					nb = 0
				}
				if gap := max(after, nb); gap > 0 {
					s.set("padding-bottom", pt(gap))
				}
				after = 0
			}
		}
	}
	margin := 0.0
	if before > 0 {
		s.set(pick(boxed || autoBefore || !c.addSpacing, "margin-top", "padding-top"), pt(before))
		if boxed || autoBefore || !c.addSpacing {
			margin = before
		}
		if !c.addSpacing {
			// Word starts the paragraph below the spacing after of the
			// paragraph before it, and the margins collapse, so the
			// paragraph starts only the rest of its spacing before above
			// its lines, as the c190 probes of round 32 show.
			margin = max(margin-c.prevAfter(p), 0)
		}
	}
	if after > 0 {
		s.set("margin-bottom", pt(after))
	}
	if v, ok := hexColor(ppr["shd"]); ok {
		s.set("background-color", v)
	}
	s.set("line-height", c.lineHeight(ppr, rpr))
	s.set("-ivy-line-grid", c.lineGrid(ppr))
	if ppr["spacing.lineRule"] == "exact" && ppr.num("spacing.line", 0) > 0 {
		// The runs of a line of an exact height do not change it (D77)
		s.set("-ivy-line-rule", "exact")
	}
	if m := c.lineMultiple(ppr); m != "" {
		// Word puts the line gap of a single line above its text, and the
		// extra space of the lines below it
		v := c.lineMultipleValue(m, rpr)
		if mult, _ := strconv.ParseFloat(m, 64); mult > 1 && c.nested == 0 && c.margin == "" && !inTable(p) {
			// The last line of a page of the body can pass the bottom of
			// the page by that extra space. Word keeps a line on the
			// page when its single line fits: a paragraph of 32 points
			// with a spacing of 1.67 lines stays with 40 points of room,
			// where its single line of 39.06 points fits, and moves with
			// 38 points (libreoffice/docx/calendar5.docx)
			v += " last"
		}
		s.set("-ivy-line-multiple", v)
	}
	if ppr.on("suppressLineNumbers") {
		s.set("-ivy-line-numbers", "none")
	}
	// A paragraph of right-to-left text (w:bidi) starts at the right. Word
	// reads left and right of w:jc as start and end, as it reads start and
	// end, so a paragraph of w:bidi with left is at the right.
	rtl := ppr.on("bidi")
	if rtl {
		s.set("direction", "rtl")
	}
	start, end := "left", "right"
	if rtl {
		start, end = end, start
	}
	switch ppr["jc"] {
	case "center":
		s.set("text-align", "center")
	case "right", "end":
		s.set("text-align", end)
	case "both", "distribute", "lowKashida", "mediumKashida", "highKashida", "thaiDistribute":
		s.set("text-align", "justify")
	default:
		s.set("text-align", start)
	}
	// An empty paragraph that only ends a section does not break the page
	// before it, as in LibreOffice: the section after it starts the page.
	if ppr.on("pageBreakBefore") && (!empty(p) || !hasSectPr(p)) {
		s.set("break-before", "page")
	}
	if ppr.on("keepNext") {
		s.set("break-after", "avoid")
	}
	if ppr.on("keepLines") {
		s.set("break-inside", "avoid")
	}
	if v, ok := ppr["widowControl"]; ok && !ppr.on("widowControl") && v != "" {
		s.set("orphans", "1")
		s.set("widows", "1")
	}
	s.set("tab-size", pt(c.defaultTab))
	s.set("-ivy-tab-stops", tabStops(ppr))
	// Word adds a space between East Asian text and Latin text, and
	// between East Asian text and digits, unless w:autoSpaceDE and
	// w:autoSpaceDN turn it off (ECMA-376 Part 1, 17.3.1.2 and 17.3.1.3).
	// The style sheet turns both on.
	if v, ok := autospace(ppr); ok {
		s.set("-ivy-text-autospace", v)
	}
	return s.String(), margin
}

// autospace returns the value of -ivy-text-autospace of a paragraph with
// the properties ppr, and false when it is the value of the style sheet,
// with both spaces.
func autospace(ppr props) (string, bool) {
	off := func(name string) bool {
		_, ok := ppr[name]
		return ok && !ppr.on(name)
	}
	var v []string
	if !off("autoSpaceDE") {
		v = append(v, "ideograph-alpha")
	}
	if !off("autoSpaceDN") {
		v = append(v, "ideograph-numeric")
	}
	switch len(v) {
	case 2:
		return "", false
	case 0:
		return "none", true
	}
	return v[0], true
}

// tabLeaders maps the leaders of the tab stops of Word to the text that
// fills a tab (ECMA-376 Part 1, 17.18.85).
var tabLeaders = map[string]string{
	"dot":        ".",
	"hyphen":     "-",
	"underscore": "_",
	"heavy":      "_",
	"middleDot":  "\b7",
}

// tabStops returns the value of -ivy-tab-stops of a paragraph with the
// properties ppr: its custom tab stops, from the left margin, and the
// hanging indent, which Word uses as a stop too. Without a stop, it is
// "auto", so that the default stops of tab-size also start at the left
// margin, as in Word.
func tabStops(ppr props) string {
	type stop struct {
		pos           int
		align, leader string
	}
	var stops []stop
	for k, v := range ppr {
		pos, ok := strings.CutPrefix(k, "tab.")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(pos)
		if err != nil {
			continue
		}
		val, leader, _ := strings.Cut(v, " ")
		align := ""
		switch val {
		case "left", "start", "num":
			align = "left"
		case "right", "end":
			align = "right"
		case "center", "decimal":
			align = val
		default:
			// "clear" removes a stop, and "bar" draws a line that is not
			// a stop.
			continue
		}
		stops = append(stops, stop{n, align, tabLeaders[leader]})
	}
	if hanging := ppr.num("ind.hanging", 0); hanging > 0 {
		left := int(ppr.num("ind.left", 0))
		if !slices.ContainsFunc(stops, func(s stop) bool { return s.pos == left }) {
			stops = append(stops, stop{left, "left", ""})
		}
	}
	if len(stops) == 0 {
		return "auto"
	}
	slices.SortFunc(stops, func(a, b stop) int { return a.pos - b.pos })
	// Word keeps at most 64 custom stops in a paragraph.
	stops = stops[:min(len(stops), 64)]
	var b strings.Builder
	for i, s := range stops {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(pt(float64(s.pos) / 20))
		b.WriteString(" " + s.align)
		if s.leader != "" {
			b.WriteString(" '" + s.leader + "'")
		}
	}
	return b.String()
}

// lineHeight returns the value of line-height of a paragraph.
func (c *converter) lineHeight(ppr, rpr props) string {
	line := ppr.num("spacing.line", 240)
	ratio := c.lineRatio(rpr)
	switch ppr["spacing.lineRule"] {
	case "exact":
		if line > 0 {
			return pt(line / 20)
		}
	case "atLeast":
		if line/20 > ratio*fontSize(rpr) {
			return pt(line / 20)
		}
		return lineNum(ratio)
	}
	if line <= 0 {
		line = 240
	}
	// On a grid of lines, Word gives a line as many lines of the grid as
	// its font needs, and multiplies them for the spacing (ECMA-376 Part 1,
	// 17.6.5). A single line takes as many lines of the grid as its
	// tallest run needs (-ivy-line-grid of the layout, lineGrid).
	if pitch := c.gridPitch(ppr); pitch > 0 && line != 240 {
		n := math.Ceil(ratio*fontSize(rpr)/pitch - 0.01)
		return pt(n * pitch * min(line/240, 10))
	}
	return lineNum(min(line/240, 10) * ratio)
}

// lineGrid returns the value of -ivy-line-grid of a paragraph, the pitch
// of the grid of lines for a single line on a grid, or "". Word gives a
// line of Times New Roman and of a font of East Asia as many lines of the
// grid as its tallest run needs: 18 pt for Times New Roman and MS Gothic
// at 12 pt, and 36 pt for Times New Roman and Malgun Gothic at 10.5 pt, on
// a grid of 18 pt (the c134 probes of round 24). It puts the line gap of
// the line above its text, as a single line has it, and the line in the
// middle of its lines of the grid: a line of Times New Roman at 20 pt has
// its baseline 25.17 pt below the top of its 36 pt.
//
// The property is inherited, so another paragraph of a section with a
// grid, such as a paragraph of a text box in a paragraph on the grid, has
// 'none'.
func (c *converter) lineGrid(ppr props) string {
	if c.linePitch() <= 0 {
		return ""
	}
	pitch := c.gridPitch(ppr)
	switch ppr["spacing.lineRule"] {
	case "", "auto":
	default:
		return "none"
	}
	if line := ppr.num("spacing.line", 240); pitch <= 0 || line > 0 && line != 240 {
		return "none"
	}
	return pt(pitch)
}

// lineMultiple returns the value of -ivy-line-multiple of a paragraph
// whose lines are a multiple of a single line, or "" for lines of a height
// in points. A line of the rule "atLeast" that is not higher than a single
// line is a single line, which does not snap to the grid of lines. A
// higher line of the rule "atLeast" has its extra space above the text, as
// a single line has its line gap, so its value is 1 too: the text of the
// lines of libreoffice/docx/tdf97090.docx is 2.4 points lower in Word than
// in the middle of the line. Word puts the line gap of a single line on a
// grid of lines above its text, and the line in the middle of its lines of
// the grid (lineGrid), so its value is 1. Word centers the text of a line
// of a multiple on a grid in the line, as CSS does, so that line has no
// value: a line of MS Gothic at 10.5 pt at 1.5 lines on a grid of 18 pt
// has its text 4.5 pt lower than a single line.
func (c *converter) lineMultiple(ppr props) string {
	line := ppr.num("spacing.line", 240)
	switch ppr["spacing.lineRule"] {
	case "", "auto":
	case "atLeast":
		return "1"
	default:
		return ""
	}
	if line <= 0 {
		line = 240
	}
	if line != 240 && c.gridPitch(ppr) > 0 {
		return ""
	}
	return num(min(line/240, 10))
}

// gridPitch returns the pitch of the grid of lines that the lines of a
// paragraph snap to, or 0.
func (c *converter) gridPitch(ppr props) float64 {
	if c.margin != "" || ppr["snapToGrid"] == "0" || ppr["snapToGrid"] == "false" || ppr["snapToGrid"] == "off" {
		return 0
	}
	return c.linePitch()
}

// linePitch returns the pitch of the grid of lines of the current
// section, or 0.
func (c *converter) linePitch() float64 {
	if c.section < len(c.sections) {
		return c.sections[c.section].linePitch
	}
	return 0
}

// marker writes the marker of a paragraph of a list, with the properties
// mr, in a paragraph with the properties ppr whose runs have the properties
// rpr. A line that is not
// "" is the line-height of the marker. The line "bottom" puts the marker at
// the bottom of the line, in a paragraph of pictures.
func (c *converter) marker(text string, lvl *level, ppr, mr, rpr props, line string) {
	var s css
	suffix, tab := "", false
	switch lvl.suffix {
	case "space":
		suffix = " "
	case "nothing":
	default:
		tab = true
	}
	if hanging := ppr.num("ind.hanging", 0) / 20; tab && c.nowrap && hanging > 0 {
		// Before a picture as wide as the rest of the line, the layout
		// does not move the tab to its stop, and Word does. The number is
		// then a box that ends at the stop (poi/docx/chartex.docx).
		s.set("display", "inline-block")
		s.set("min-width", pt(markerTab(ppr)-(ppr.num("ind.left", 0)/20-hanging)))
		s.set("text-indent", "0")
		tab = false
	}
	switch line {
	case "":
	case "bottom":
		s.set("vertical-align", "bottom")
	default:
		s.set("line-height", line)
	}
	style := s.String()
	if mr["font.ea"] != "" && strings.ContainsFunc(text, func(r rune) bool { return fontdb.LangOfRune(r) == fontdb.Korean }) {
		// a Hangul number takes the line of the font that draws it
		// (hangulFont)
		mr = mr.over(props{lineHangul: "1"})
	}
	run := c.runStyle(mr, rpr)
	if line != "" && line != "bottom" {
		// The line of the number, such as 0 for Courier New or the line
		// of Symbol, replaces the line of the font of the run.
		var kept []string
		for d := range strings.SplitSeq(run, "; ") {
			if !strings.HasPrefix(d, "line-height:") {
				kept = append(kept, d)
			}
		}
		run = strings.Join(kept, "; ")
	}
	if run != "" {
		if style != "" {
			style += "; "
		}
		style += run
	}
	c.w.WriteString(`<span style="` + attrText(style) + `">`)
	escapeSymbols(c.w, text+suffix)
	if tab {
		// The tab after the number goes to the next tab stop, which can
		// be the hanging indent (tabStops). A number wider than the
		// hanging indent pushes the text to the stop after it, as in
		// Word (libreoffice/docx/text-number-list.docx). The tab draws
		// nothing, so it gives no height to the line, whatever font of
		// the list of fonts draws it.
		c.w.WriteString(`<span style="line-height: 0">` + "\t" + `</span>`)
	}
	c.w.WriteString("</span>")
}

// markerTab returns the place in points where the text after the number of
// a paragraph with the properties ppr and a hanging indent starts: the
// first tab stop between the start of the number and the left indent, else
// the left indent, as in Word.
func markerTab(ppr props) float64 {
	left := ppr.num("ind.left", 0) / 20
	start := left - ppr.num("ind.hanging", 0)/20
	stop := left
	for k, v := range ppr {
		pos, ok := strings.CutPrefix(k, "tab.")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(pos)
		if err != nil {
			continue
		}
		switch val, _, _ := strings.Cut(v, " "); val {
		case "left", "start", "num":
			if x := float64(n) / 20; x > start && x < stop {
				stop = x
			}
		}
	}
	return stop
}

// inlines converts the inline content of n: the runs, the links, the
// fields and the changes.
func (c *converter) inlines(n roxmltree.Node, base props) {
	if !c.enter() {
		return
	}
	defer c.leave()
	var last roxmltree.NodeID
	for e := range n.Children() {
		if !e.IsElement() || e.ID() <= last {
			continue
		}
		switch e.TagName().Name() {
		case "r":
			if id, ok := c.rtlRuns(e, base); ok {
				last = id
				continue
			}
			c.run(e, base)
		case "hyperlink":
			c.hyperlink(e, base)
		case "fldSimple":
			c.simpleField(e, base)
		case "ins", "moveTo", "smartTag", "customXml", "dir", "bdo", "sdtContent":
			c.inlines(e, base)
		case "sdt":
			if content, ok := child(e, "sdtContent"); ok {
				c.inlines(content, base)
			}
		case "AlternateContent":
			if choice, ok := alternative(e); ok {
				c.inlines(choice, base)
			}
		case "oMath", "oMathPara":
			c.math(e, base)
		}
	}
}

// text writes a run of text with the properties p in a paragraph whose
// runs have the properties base.
func (c *converter) text(s string, p, base props) {
	if s == "" || c.fieldHidden() || p.on("vanish") {
		return
	}
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	lang, style := c.textAttrs(s, p, base)
	if style == "" && lang == "" {
		escape(c.w, s, false)
		return
	}
	if style != "" {
		style = ` style="` + attrText(style) + `"`
	}
	c.w.WriteString(`<span` + lang + style + `>`)
	escape(c.w, s, false)
	c.w.WriteString("</span>")
}

// textAttrs returns the attribute lang and the declarations of the style
// of the span of the text s of a run with the properties p, in a paragraph
// whose runs have the properties base.
func (c *converter) textAttrs(s string, p, base props) (lang, style string) {
	style = c.runStyle(eastAsianText(p, s), base)
	// The East Asian language selects the font of the East Asian text.
	lang = c.hyphenationLang(p["lang"], c.paraLang)
	if v := p["lang.ea"]; v != "" && strings.ContainsFunc(s, fontdb.IsCJK) {
		lang = ` lang="` + attrText(v) + `"`
	}
	return lang, style
}

// rtlRuns writes the text of the run r with w:rtl and of the runs with
// w:rtl after it that look the same, as one span. The layout shapes the
// text of each span apart, so the letters of Arabic at the end of a run
// would not join the letters of the next run, which Word joins, as in
// the table of contents of poi/docx/stress004.docx. It returns the ID of
// the last run that it wrote, and false when r has no such run after it.
func (c *converter) rtlRuns(r roxmltree.Node, base props) (roxmltree.NodeID, bool) {
	p := c.runProps(r, base)
	text, ok := rtlRunText(r, p)
	if !ok || c.fieldHidden() {
		return 0, false
	}
	lang, style := c.textAttrs(text, p, base)
	var sb strings.Builder
	sb.WriteString(text)
	last := r.ID()
	for e := range r.NextSiblings() {
		if !e.IsElement() || e.ID() == r.ID() {
			continue
		}
		name := e.TagName().Name()
		if name == "proofErr" || name == "bookmarkStart" || name == "bookmarkEnd" {
			continue
		}
		if name != "r" {
			break
		}
		t, ok := rtlRunText(e, c.runProps(e, base))
		if !ok {
			break
		}
		if l, s := c.textAttrs(t, c.runProps(e, base), base); l != lang || s != style {
			break
		}
		sb.WriteString(t)
		last = e.ID()
	}
	if last == r.ID() {
		return 0, false
	}
	join := c.joinBorder
	c.joinBorder = [2]bool{}
	defer func() { c.joinBorder = join }()
	c.runDirection(r, p)
	c.text(sb.String(), p, base)
	return last, true
}

// rtlRunText returns the text of the run r with the properties p, and
// true, when r has w:rtl, no border and only text.
func rtlRunText(r roxmltree.Node, p props) (string, bool) {
	if !p.on("rtl") || p["bdr"] != "" || p.on("vanish") {
		return "", false
	}
	var sb strings.Builder
	for e := range r.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "t":
			s, _ := e.Text()
			sb.WriteString(s)
		case "rPr", "lastRenderedPageBreak":
		default:
			return "", false
		}
	}
	return sb.String(), sb.Len() > 0
}

// run converts a w:r element.
func (c *converter) run(r roxmltree.Node, base props) {
	p := c.runProps(r, base)
	join := c.joinBorder
	c.joinBorder = [2]bool{}
	if bdr := p["bdr"]; bdr != "" {
		prev, prevOK := siblingRun(r, false)
		next, nextOK := siblingRun(r, true)
		c.joinBorder = [2]bool{
			prevOK && c.runProps(prev, base)["bdr"] == bdr,
			nextOK && c.runProps(next, base)["bdr"] == bdr,
		}
	}
	defer func() { c.joinBorder = join }()
	c.runDirection(r, p)
	c.runContent(r, p, base)
}

// runDirection opens or closes the span from left to right before the run
// r, with the properties p, of a paragraph from right to left (w:bidi).
// Word draws the runs without w:rtl of such a paragraph as an isolate from
// left to right, and a span with the direction ltr is an isolate in the
// layout, as in internal/drawingml/text_html.go. One span holds the runs
// that follow each other. A run of text from right to left, or a run with
// w:rtl, closes it. A run that holds more than text, such as a drawing or
// a note, closes it too, so that the span holds only text.
func (c *converter) runDirection(r roxmltree.Node, p props) {
	if !c.paraRTL || c.para == "" {
		return
	}
	text, ok := runText(r)
	switch {
	case !ok:
		c.endLTR()
	case text == "" || c.fieldHidden() || p.on("vanish"):
	case p.on("rtl") || strings.ContainsFunc(text, rtlRune):
		c.endLTR()
	case !slices.ContainsFunc(c.open, func(t tag) bool { return t.ltr }):
		c.openTag(`<span style="direction: ltr">`, "span")
		c.open[len(c.open)-1].ltr = true
	}
}

// endLTR closes the span of runDirection when it is the last element that
// is open.
func (c *converter) endLTR() {
	if n := len(c.open); n > 0 && c.open[n-1].ltr {
		c.closeTag()
	}
}

// runText returns the text of the w:t elements of the run r. It reports
// false when r holds an element other than text, a tab, a break of a line
// or the parts of a field.
func runText(r roxmltree.Node) (string, bool) {
	var sb strings.Builder
	for e := range r.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "t":
			s, _ := e.Text()
			sb.WriteString(s)
		case "rPr", "tab", "noBreakHyphen", "softHyphen", "lastRenderedPageBreak", "fldChar", "instrText", "delText", "delInstrText":
		case "br":
			if t := ooxml.Attr(e, "type"); t != "" && t != "textWrapping" {
				return "", false
			}
		default:
			return "", false
		}
	}
	return sb.String(), true
}

// rtlRune reports whether r is a letter of a script from right to left.
func rtlRune(r rune) bool {
	return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic)
}

// runProps returns the properties of the run r in a paragraph whose runs
// have the properties base: its character style, then its own properties.
func (c *converter) runProps(r roxmltree.Node, base props) props {
	direct := props{}
	if rpr, ok := child(r, "rPr"); ok {
		direct = parseRPr(rpr)
	}
	p := base
	// Word draws the entries of a table of contents without the style
	// Hyperlink of their links, in the color of their paragraphs
	// (aspose/docx/rendering.docx, libreoffice/docx/tdf164905.docx and
	// poi/docx/stress004.docx).
	if id := direct["rStyle"]; id != "" && (id != "Hyperlink" || !c.inTOC()) {
		if st := c.styles.get(id, "character"); st != nil {
			p = p.over(st.rpr)
		}
	}
	return p.over(direct)
}

// inTOC reports whether the conversion is in the result of a field TOC.
func (c *converter) inTOC() bool {
	for _, f := range c.fields {
		if code, _ := fieldCode(f.instr.String()); f.result && code == "TOC" {
			return true
		}
	}
	return false
}

// siblingRun returns the run of text next to the run r, after it if next
// is set, else before it, and true. The marks of a bookmark or of a
// proofing error between them do not count. It returns false when no run
// of text is next to r. A run that holds a drawing, a picture or a note is
// not a run of text.
func siblingRun(r roxmltree.Node, next bool) (roxmltree.Node, bool) {
	n := r
	for {
		var ok bool
		if next {
			n, ok = n.NextSiblingElement()
		} else {
			n, ok = n.PrevSiblingElement()
		}
		if !ok {
			return roxmltree.Node{}, false
		}
		switch n.TagName().Name() {
		case "bookmarkStart", "bookmarkEnd", "proofErr", "permStart", "permEnd":
			continue
		case "r":
			for e := range n.Children() {
				if !e.IsElement() {
					continue
				}
				switch e.TagName().Name() {
				case "drawing", "pict", "object", "footnoteReference", "endnoteReference":
					return roxmltree.Node{}, false
				}
			}
			return n, true
		}
		return roxmltree.Node{}, false
	}
}

// runContent converts the content of a run with the properties p.
func (c *converter) runContent(r roxmltree.Node, p, base props) {
	var text strings.Builder
	flush := func() {
		c.text(text.String(), p, base)
		text.Reset()
	}
	for e := range r.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "t":
			s, _ := e.Text()
			text.WriteString(s)
		case "tab", "ptab":
			text.WriteByte('\t')
		case "noBreakHyphen":
			text.WriteRune('\u2011')
		case "softHyphen":
			text.WriteRune('\u00ad')
		case "sym":
			v, err := strconv.ParseUint(ooxml.Attr(e, "char"), 16, 32)
			if err != nil || v >= 0x110000 {
				continue
			}
			if r := symbolRune(ooxml.Attr(e, "font"), rune(v)); r != notdefRune {
				text.WriteRune(r)
				continue
			}
			flush()
			if c.fieldHidden() || p.on("vanish") {
				continue
			}
			// The box takes the size and the color of the run.
			if style := c.runStyle(p, base); style != "" {
				c.w.WriteString(`<span style="` + attrText(style) + `">` + notdefBox + "</span>")
			} else {
				c.w.WriteString(notdefBox)
			}
		case "br":
			flush()
			if c.fieldHidden() || p.on("vanish") {
				continue
			}
			switch ooxml.Attr(e, "type") {
			case "page":
				if c.endBreak != nil && c.endBreak.ID() == e.ID() {
					continue
				}
				c.pageBreak("page")
			case "column":
				c.pageBreak("column")
			default:
				if v := ooxml.Attr(e, "clear"); v != "" && v != "none" && c.floatSeq > 0 && c.paraSeq-c.floatSeq <= 3 {
					// A break that clears a float just before it puts
					// the mark of its paragraph below the float, and so
					// adds no line for the mark, as in Word. The class
					// tells it from a break that does. Without such a
					// float, the break is a break of a line.
					c.w.WriteString(`<br class="clear"/>`)
					continue
				}
				c.w.WriteString("<br/>")
			}
		case "cr":
			flush()
			if !c.fieldHidden() && !p.on("vanish") {
				c.w.WriteString("<br/>")
			}
		case "fldChar":
			flush()
			c.fieldChar(e, p, base)
		case "instrText":
			if len(c.fields) > 0 {
				s, _ := e.Text()
				f := c.fields[len(c.fields)-1]
				if !f.result && f.instr.Len() < 4096 {
					f.instr.WriteString(s)
				}
			}
		case "drawing":
			flush()
			if !c.fieldHidden() && !p.on("vanish") {
				border := c.drawingBorder(e, p)
				if border != "" {
					c.w.WriteString(`<span class="bdr" style="` + attrText(border) + `">`)
				}
				c.drawing(e)
				if border != "" {
					c.w.WriteString("</span>")
				}
			}
		case "pict", "object":
			flush()
			if !c.fieldHidden() && !p.on("vanish") {
				c.pict(e)
			}
		case "footnoteReference":
			flush()
			if !c.fieldHidden() {
				c.footnote(ooxml.Attr(e, "id"))
			}
		case "endnoteReference":
			flush()
			if !c.fieldHidden() {
				c.endnote(ooxml.Attr(e, "id"), p, base)
			}
		case "AlternateContent":
			flush()
			if choice, ok := alternative(e); ok && c.enter() {
				c.runContent(choice, p, base)
				c.leave()
			}
		case "footnoteRef":
			flush()
			if !c.fieldHidden() {
				c.w.WriteString(`<span class="fnref"`)
				if style := c.runStyle(p, base); style != "" {
					c.w.WriteString(` style="` + attrText(style) + `"`)
				}
				c.w.WriteString("></span>")
			}
		case "endnoteRef":
			flush()
			if !c.fieldHidden() && c.endnoteNum > 0 {
				c.w.WriteString("<span")
				if style := c.runStyle(p, base); style != "" {
					c.w.WriteString(` style="` + attrText(style) + `"`)
				}
				c.w.WriteString(">" + roman(c.endnoteNum) + "</span>")
			}
		case "ruby":
			flush()
			if rb, ok := child(e, "rubyBase"); ok {
				c.inlines(rb, p)
			}
		}
	}
	flush()
}

// pageBreak ends the paragraph and starts it again after a break of the
// kind: page or column. The elements that are open close and open again.
func (c *converter) pageBreak(kind string) {
	if c.para == "" || c.nested > 0 {
		c.w.WriteString("<br/>")
		return
	}
	if c.breakAt < 0 {
		c.breakAt = c.w.Len()
	}
	for i := len(c.open) - 1; i >= 0; i-- {
		c.w.WriteString("</" + c.open[i].name + ">")
	}
	c.w.WriteString("</p>")
	c.para = strings.Replace(c.para, `style="`, `style="break-before: `+kind+`; `, 1)
	c.w.WriteString(c.para)
	for _, t := range c.open {
		c.w.WriteString(t.start)
	}
}

// openTag writes the start tag of an inline element and keeps it open.
func (c *converter) openTag(start, name string) {
	c.w.WriteString(start)
	c.open = append(c.open, tag{start: start, name: name})
}

// closeTag closes the inline element that openTag opened last.
func (c *converter) closeTag() {
	if len(c.open) == 0 {
		return
	}
	c.w.WriteString("</" + c.open[len(c.open)-1].name + ">")
	c.open = c.open[:len(c.open)-1]
}

// safeLink reports whether a link of a document can be a link of the
// layout: a URL of the web or of mail.
func safeLink(href string) bool {
	lower := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// hyperlink converts a w:hyperlink element.
func (c *converter) hyperlink(n roxmltree.Node, base props) {
	href := ""
	if id := ooxml.Attr(n, "id"); id != "" {
		if r, ok := c.relationship(id); ok && r.External && safeLink(r.Target) {
			href = r.Target
		}
	}
	if href == "" {
		c.inlines(n, base)
		return
	}
	c.endLTR()
	c.openTag(`<a href="`+attrText(href)+`">`, "a")
	depth := len(c.open)
	c.inlines(n, base)
	for len(c.open) >= depth {
		c.closeTag()
	}
}

// fieldCode returns the name of the field of an instruction, in upper
// case, and its first argument.
func fieldCode(instr string) (string, string) {
	f := strings.Fields(instr)
	if len(f) == 0 {
		return "", ""
	}
	arg := ""
	for _, a := range f[1:] {
		if !strings.HasPrefix(a, `\`) {
			arg = strings.Trim(a, `"`)
			break
		}
	}
	return strings.ToUpper(f[0]), arg
}

// pageField writes the number of the page or the number of the pages, for
// the field code, and returns false for another field.
func (c *converter) pageField(code string, p, base props) bool {
	class := ""
	switch code {
	case "PAGE":
		class = "pg"
		if c.section < len(c.sections) && c.sections[c.section].pageFormat != "" {
			class += " pg-" + c.sections[c.section].pageFormat
		}
	case "NUMPAGES", "SECTIONPAGES":
		class = "pgs"
	default:
		return false
	}
	c.w.WriteString(`<span class="` + class + `"`)
	if style := c.runStyle(p, base); style != "" {
		c.w.WriteString(` style="` + attrText(style) + `"`)
	}
	c.w.WriteString("></span>")
	return true
}

// nameField writes the file name of ivy.Config for the field FILENAME of
// the instruction instr in a header or a footer, with the properties p of
// its result over base, and returns false for another field, in the body or without a name
// (D117). Word prints the name of the file that it opened in a header or a
// footer, and not the result that the file keeps
// (libreoffice/docx/floattable-header.docx). It keeps the result in the
// body (poi/doc/bug44431.doc).
func (c *converter) nameField(code, instr string, p, base props) bool {
	if code != "FILENAME" || c.d.cfg.Name == "" || c.margin == "" {
		return false
	}
	c.text(fieldCase(instr, wordFileName(c.d.cfg.Name)), p, base)
	return true
}

// wordFileName returns the file name name as the field FILENAME of Word
// prints it in a header or a footer: without its extension, as Word prints
// it on Windows, which hides the extensions of the known types by default
// (poi/doc/floating-pictures.doc, D117).
func wordFileName(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}

// fieldCase returns s in the case of the switch \* Upper or \* Lower of
// the field instruction instr.
func fieldCase(instr, s string) string {
	f := strings.Fields(instr)
	for i := 0; i+1 < len(f); i++ {
		if f[i] != `\*` {
			continue
		}
		switch strings.ToLower(f[i+1]) {
		case "upper":
			return strings.ToUpper(s)
		case "lower":
			return strings.ToLower(s)
		}
	}
	return s
}

// simpleField converts a w:fldSimple element: a field of the page, or the
// result of another field.
func (c *converter) simpleField(n roxmltree.Node, base props) {
	instr := ooxml.Attr(n, "instr")
	code, _ := fieldCode(instr)
	if c.fieldHidden() {
		c.inlines(n, base)
		return
	}
	// the name takes the properties of the first run of the result
	p := base
	if r, ok := child(n, "r"); ok {
		p = c.runProps(r, base)
	}
	if c.pageField(code, base, base) || c.nameField(code, instr, p, base) {
		return
	}
	c.inlines(n, base)
}

// fieldHidden reports whether a field hides the content: the instruction
// of a field, or the result of a field that the conversion writes itself.
func (c *converter) fieldHidden() bool {
	for _, f := range c.fields {
		if !f.result || f.hide {
			return true
		}
	}
	return false
}

// fieldChar converts a w:fldChar element of a run with the properties p, in
// a paragraph whose runs have the properties base.
func (c *converter) fieldChar(e roxmltree.Node, p, base props) {
	switch ooxml.Attr(e, "fldCharType") {
	case "begin":
		if len(c.fields) < 64 {
			f := &field{}
			if ff, ok := child(e, "ffData"); ok {
				f.form = parseFormField(ff)
			}
			c.fields = append(c.fields, f)
		}
	case "separate":
		if len(c.fields) == 0 {
			return
		}
		f := c.fields[len(c.fields)-1]
		if f.result {
			return
		}
		f.result = true
		hidden := c.fieldHidden()
		code, arg := fieldCode(f.instr.String())
		switch {
		case hidden:
		case c.pageField(code, p, p), c.nameField(code, f.instr.String(), p, base):
			f.hide = true
		case c.formField(code, f.form, p, base):
			f.hide = true
		case code == "HYPERLINK" && safeLink(arg) && c.para != "":
			c.endLTR()
			c.openTag(`<a href="`+attrText(arg)+`">`, "a")
			f.link = c.paraSeq
		}
	case "end":
		if len(c.fields) == 0 {
			return
		}
		f := c.fields[len(c.fields)-1]
		c.fields = c.fields[:len(c.fields)-1]
		if !f.result && !c.fieldHidden() {
			code, _ := fieldCode(f.instr.String())
			if !c.pageField(code, p, p) && !c.nameField(code, f.instr.String(), p, base) {
				c.formField(code, f.form, p, base)
			}
		}
		// A link closes in the paragraph that opened it. The end of a
		// paragraph closes it too.
		if f.link != 0 && f.link == c.paraSeq {
			c.endLTR()
		}
		if f.link != 0 && f.link == c.paraSeq && len(c.open) > 0 && c.open[len(c.open)-1].name == "a" {
			c.closeTag()
		}
	}
}
