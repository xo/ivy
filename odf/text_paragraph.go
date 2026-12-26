package odf

import (
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/chart"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/odf/internal/drawpage"
)

// odtDecl is a declaration of CSS.
type odtDecl struct {
	name, value string
}

// odtColor returns a color of OpenDocument, "#rrggbb", or "" for another
// value, such as "transparent".
func odtColor(s string) string {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	if _, err := strconv.ParseUint(s[1:], 16, 32); err != nil {
		return ""
	}
	return s
}

// odtGenerics maps the generic families of OpenDocument to those of CSS.
var odtGenerics = map[string]string{
	"roman": "serif", "swiss": "sans-serif", "modern": "monospace",
	"decorative": "fantasy", "script": "cursive", "system": "sans-serif",
}

// family returns the value of font-family of the properties, or "". The
// East Asian font comes after the font of the Latin text and its generic
// family, so that it draws only the East Asian characters that these fonts
// do not hold. LibreOffice draws the Latin text of a font that it does not
// have with another Latin font, and never with the East Asian font
// (libreoffice/odt/tdf116501.odt names DejaVu Sans and Times New Roman).
func (c *odtConverter) family(p odtProps) string {
	family, generic := c.st.font(p)
	asian := c.st.asianFont(p)
	if family == "" {
		if asian == "" {
			return ""
		}
		return odtQuote(asian) + ", serif"
	}
	if asian != "" && !strings.EqualFold(asian, family) {
		return odtQuote(family) + ", " + odtGeneric(family, generic) + ", " + odtQuote(asian)
	}
	return odtQuote(family) + ", " + odtGeneric(family, generic)
}

// odtGeneric returns the generic family of CSS of the font family, from its
// generic family of OpenDocument or from its name. A family whose name
// holds "sans", such as DejaVu Sans, is a sans-serif font also when its
// generic family is roman. LibreOffice draws the font itself, so a
// program without the font must draw a sans-serif font in its place
// (libreoffice/odt/tdf116501.odt).
func odtGeneric(family, generic string) string {
	g := odtGenerics[generic]
	if g == "" || g == "serif" && strings.Contains(strings.ToLower(family), "sans") {
		g = "serif"
		lower := strings.ToLower(family)
		for _, k := range [...]string{"sans", "arial", "calibri", "carlito", "helvetica", "verdana"} {
			if strings.Contains(lower, k) {
				g = "sans-serif"
			}
		}
		if strings.Contains(lower, "mono") || strings.Contains(lower, "courier") {
			g = "monospace"
		}
	}
	return g
}

// odtTextPosition returns the vertical align and the scale of the size of
// style:text-position, such as "super 58%".
func odtTextPosition(v string) (string, float64) {
	f := strings.Fields(v)
	if len(f) == 0 {
		return "", 1
	}
	scale := 1.0
	if len(f) > 1 {
		if pct, err := strconv.ParseFloat(strings.TrimSuffix(f[1], "%"), 64); err == nil && pct > 0 && pct <= 100 {
			scale = pct / 100
		}
	}
	switch f[0] {
	case "super":
		return "super", scale
	case "sub":
		return "sub", scale
	case "0%", "0":
		return "", scale
	}
	if pct, err := strconv.ParseFloat(strings.TrimSuffix(f[0], "%"), 64); err == nil {
		switch {
		case pct > 0:
			return "super", scale
		case pct < 0:
			return "sub", scale
		}
	}
	return "", scale
}

// inherited returns the declarations of the text properties that a child
// element inherits.
func (c *odtConverter) inherited(p odtProps) []odtDecl {
	size := odtFontSize(p)
	if va, scale := odtTextPosition(p["text-position"]); va != "" {
		size *= scale
	}
	weight := "normal"
	switch w := p["font-weight"]; w {
	case "bold", "100", "200", "300", "400", "500", "600", "700", "800", "900":
		weight = w
	}
	style := "normal"
	if s := p["font-style"]; s == "italic" || s == "oblique" {
		style = "italic"
	}
	color := odtColor(p["color"])
	if color == "" {
		color = c.autoColor(p)
	}
	transform := "none"
	if t := p["text-transform"]; t == "uppercase" || t == "lowercase" || t == "capitalize" {
		transform = t
	}
	variant := "normal"
	if p["font-variant"] == "small-caps" {
		variant = "small-caps"
	}
	spacing := "normal"
	if v, ok := odtLength(p["letter-spacing"]); ok {
		spacing = odtPt(v)
	}
	return []odtDecl{
		{"font-family", c.family(p)},
		{"font-size", odtPt(size)},
		{"font-weight", weight},
		{"font-style", style},
		{"color", color},
		{"text-transform", transform},
		{"font-variant", variant},
		{"letter-spacing", spacing},
	}
}

// autoColor returns the automatic color of the text with the properties
// p: white on a dark background of the text, of its paragraph, of its
// table cell, of its frame or of its page, and black on another
// background.
func (c *odtConverter) autoColor(p odtProps) string {
	back := odtColor(p["text-background-color"])
	if back == "" {
		back = c.back
	}
	if back == "" && c.layout != nil {
		back = c.layout.color
	}
	if odtDark(back) {
		return "#ffffff"
	}
	return "#000000"
}

// odtDark reports whether LibreOffice draws the text of the automatic
// color white on the background color v, such as "#ff4000": when the
// relative luminance of v, in linear light, is below 0.3443. A test file
// of 254 backgrounds in LibreOffice 26.8 gave this rule. The text is white
// on the gray #9e9e9e (0.3419) and black on #9f9f9f (0.3467), on a
// paragraph, a span of text and a table cell. The luma of Rec. 601 does
// not give the colors of the file: the text is black on #ff7c00 (luma
// 149) and white on #a084ff (luma 159).
func odtDark(v string) bool {
	if v == "" {
		return false
	}
	n, err := strconv.ParseUint(v[1:], 16, 32)
	if err != nil {
		return false
	}
	linear := func(c uint64) float64 {
		f := float64(c&0xff) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(n>>16)+0.7152*linear(n>>8)+0.0722*linear(n) < 0.3443
}

// odtOwn returns the declarations of the text properties that a child element
// does not inherit.
func odtOwn(p odtProps) []odtDecl {
	var out []odtDecl
	var lines []string
	if u := p["text-underline-style"]; u != "" && u != "none" {
		lines = append(lines, "underline")
	}
	if l := p["text-line-through-style"]; l != "" && l != "none" {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		out = append(out, odtDecl{"text-decoration-line", strings.Join(lines, " ")})
	}
	if v := odtColor(p["text-background-color"]); v != "" {
		out = append(out, odtDecl{"background-color", v})
	}
	if va, _ := odtTextPosition(p["text-position"]); va != "" {
		out = append(out, odtDecl{"vertical-align", va})
	}
	return out
}

// spanStyle returns the style attribute of a span with the properties p in
// a parent with the properties parent.
func (c *odtConverter) spanStyle(p, parent odtProps) string {
	var s odtCSS
	s.b.WriteString(c.textStyle(p, parent))
	for _, d := range odtOwn(p) {
		s.set(d.name, d.value)
	}
	return s.String()
}

// textStyle returns the style attribute of the span of a text with the
// properties p in an element whose style has the text properties parent,
// or "" when the text needs no span. The element has the properties of
// the text that its own style does not give, such as an underline, so the
// span holds only the font of the text and its line-height.
func (c *odtConverter) textStyle(p, parent odtProps) string {
	var s odtCSS
	have := map[string]string{}
	for _, d := range c.inherited(parent) {
		have[d.name] = d.value
	}
	for _, d := range c.inherited(p) {
		if have[d.name] != d.value {
			s.set(d.name, d.value)
		}
	}
	if v := c.spanLineHeight(p, parent); v != "" {
		s.set("line-height", v)
	}
	return s.String()
}

// spanLineHeight returns the line-height of a span with the properties p
// in a parent with the properties parent, or "" when the span keeps the
// line-height of its parent. LibreOffice gives a line the height of the
// highest line of the fonts of its text, times the multiple of a
// proportional line spacing. The line-height of CSS is a multiple of the
// size of the font of the paragraph, and a span of another font family
// takes the multiple of its own font.
func (c *odtConverter) spanLineHeight(p, parent odtProps) string {
	if c.lineMultiple <= 0 {
		return ""
	}
	family, _ := c.st.font(p)
	if f, _ := c.st.font(parent); strings.EqualFold(f, family) {
		return ""
	}
	size := odtFontSize(p)
	if va, scale := odtTextPosition(p["text-position"]); va != "" {
		size *= scale
	}
	// As in paragraphStyle, LibreOffice drops the fraction of a twip.
	h := math.Floor(odtLineRatio(family, size, c.tight)*size*20*c.lineMultiple+1e-6) / 20
	return odtRatio(h / size)
}

// odtFontKeys are the properties of the font of a text, which lineFont
// takes from a run.
var odtFontKeys = [...]string{
	"font-name", "font-family", "font-family-generic", "font-size",
	"font-name-asian", "font-family-asian", "font-family-generic-asian", "font-size-asian",
}

// lineFont returns the properties p of the paragraph n with the font of its
// text that has the most characters. LibreOffice gives a line the height
// of the fonts of its text, and the font of the paragraph counts only when
// the line holds text in that font. In CSS, the font of the paragraph
// gives each line a strut, so the paragraph takes the font of most of its
// text, and a strut of another font does not make the lines higher. The
// text and the spans of the paragraph write the font of their own when it
// is not that font. A paragraph without text keeps p.
func (c *odtConverter) lineFont(n roxmltree.Node, p odtProps) odtProps {
	type font struct{ family, asian, size, asianSize string }
	count := map[font]int{}
	runs := map[font]odtProps{}
	var best odtProps
	most, nodes := 0, 0
	var walk func(n roxmltree.Node, p odtProps, depth int)
	walk = func(n roxmltree.Node, p odtProps, depth int) {
		if depth > 32 {
			return
		}
		for e := range n.Children() {
			if nodes++; nodes > 1024 {
				return
			}
			if e.IsText() {
				s, _ := e.Text()
				chars := len(strings.TrimSpace(s))
				if chars == 0 {
					continue
				}
				family, _ := c.st.font(p)
				k := font{strings.ToLower(family), strings.ToLower(c.st.asianFont(p)),
					odtPt(odtFontSize(p)), odtPt(odtSizeOf(p, "-asian"))}
				if _, ok := runs[k]; !ok {
					runs[k] = p
				}
				count[k] += chars
				if count[k] > most {
					best, most = runs[k], count[k]
				}
				continue
			}
			if !e.IsElement() {
				continue
			}
			switch name := e.TagName().Name(); {
			case name == "span":
				// a superscript or a subscript does not set the height
				// of its line
				sp := c.st.textOver(p, c.styleName(e))
				if va, _ := odtTextPosition(sp["text-position"]); sp["display"] != "none" && va == "" {
					walk(e, sp, depth+1)
				}
			case name == "note", name == "annotation", name == "frame", name == "number",
				name == "placeholder", name == "ruby-text", odtIsShape(e):
				// the text of a note, of a frame or of a comment is not
				// in the lines of the paragraph
			case name == "hidden-text" || name == "hidden-paragraph":
				if odtAttr(e, "is-hidden") != "true" {
					walk(e, p, depth+1)
				}
			default:
				// a link, or a field, which shows the text that the
				// file holds
				walk(e, p, depth+1)
			}
		}
	}
	walk(n, p, 0)
	if best == nil {
		return p
	}
	out := p.over(odtProps{})
	for _, k := range odtFontKeys {
		if v, ok := best[k]; ok {
			out[k] = v
		} else {
			delete(out, k)
		}
	}
	return out
}

// odtBox writes the borders, the paddings and the background of the
// properties p.
func odtBox(s *odtCSS, p odtProps) bool {
	boxed := false
	if v := odtSafeValue(p["border"]); v != "" && v != "none" {
		s.set("border", v)
		boxed = true
	}
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		if v := odtSafeValue(p["border-"+side]); v != "" {
			s.set("border-"+side, v)
			boxed = boxed || v != "none"
		}
	}
	if v, ok := odtLength(p["padding"]); ok && v > 0 {
		s.set("padding", odtPt(v))
	}
	for _, side := range [...]string{"top", "right", "bottom", "left"} {
		if v, ok := odtLength(p["padding-"+side]); ok && v >= 0 {
			s.set("padding-"+side, odtPt(v))
		}
	}
	if v := odtColor(p["background-color"]); v != "" {
		s.set("background-color", v)
		boxed = true
	}
	return boxed
}

// indents returns the margin at the left and the indent of the first line
// of a paragraph of the style name with the properties p, in the item of a
// list list, which can be nil. The indents of a level of a list apply, but
// in the mode label-alignment, an indent that the automatic style of the
// paragraph sets wins, as the direct formatting of LibreOffice does.
func (c *odtConverter) indents(name string, p odtProps, list *odtList) (left, indent float64) {
	left, _ = odtLength(p["margin-left"])
	indent, _ = odtLength(p["text-indent"])
	if list == nil || list.lvl == nil || !list.lvl.hasLabelPosition {
		return left, indent
	}
	var own odtProps
	if st, ok := c.st.styles["paragraph/"+name]; ok && st.auto && list.lvl.labelAlignment {
		own = st.props
	}
	if _, ok := own["margin-left"]; !ok {
		left = list.lvl.marginLeft
	}
	if _, ok := own["text-indent"]; !ok {
		indent = list.lvl.textIndent
	}
	return left, indent
}

// paragraphStyle returns the style attribute of a paragraph with the
// properties p, the margin at the left left and the indent of the first
// line indent. cellTop is the spacing above the paragraph at the top of
// the part of a table cell after a page break, which contextual spacing
// does not leave out there.
func (c *odtConverter) paragraphStyle(p odtProps, left, indent, cellTop float64) string {
	var s odtCSS
	for _, d := range c.inherited(p) {
		s.set(d.name, d.value)
	}
	odtBox(&s, p)
	right, _ := odtLength(p["margin-right"])
	if left != 0 {
		s.set("margin-left", odtPt(left))
	}
	if right != 0 {
		s.set("margin-right", odtPt(right))
	}
	if indent != 0 {
		s.set("text-indent", odtPt(indent))
	}
	// LibreOffice adds the spacing below a paragraph and the spacing above
	// the next one. Both are margins. The margins of CSS collapse to the
	// larger one, so the margin above holds the two spacings, which the
	// spacing below the paragraph before cannot pass. LibreOffice leaves
	// out the spacing above a paragraph at the top of a page, except on the
	// first page and after a page break, and the spacing below a paragraph
	// at the bottom of a page. The layout discards the margins at a break
	// (margin-break), and keeps them after a page break.
	top, _ := odtLength(p["margin-top"])
	bottom, _ := odtLength(p["margin-bottom"])
	forced := c.forced
	if v := p["break-before"]; v == "page" || v == "column" {
		forced = true
	}
	if top > 0 {
		before := c.lastBottom
		if forced {
			before = 0
		}
		s.set("margin-top", odtPt(top+max(before, 0)))
		if forced {
			s.set("margin-break", "keep")
		}
	}
	if cellTop > 0 && !forced && c.cells > 0 {
		// LibreOffice keeps the spacing above the first paragraph of the
		// part of a cell after a page break, without the spacing below
		// the paragraph before it
		s.set("-ivy-page-top-space", "discard "+odtPt(cellTop)+" "+c.topSpace)
	}
	if bottom > 0 {
		s.set("margin-bottom", odtPt(bottom))
	}
	family, _ := c.st.font(p)
	size := odtFontSize(p)
	ratio := odtLineRatio(family, size, c.tight)
	c.aloneOK, c.aloneBottom, c.lineFixed, c.lineMultiple = false, 0, false, 0
	switch lh := p["line-height"]; {
	case strings.HasSuffix(lh, "%"):
		if pct, err := strconv.ParseFloat(strings.TrimSuffix(lh, "%"), 64); err == nil && pct > 0 {
			c.lineMultiple = min(pct/100, 10)
			// LibreOffice takes the percent of the height of a line in
			// twips, and drops the fraction of a twip
			h := math.Floor(ratio*size*20*min(pct/100, 10)+1e-6) / 20
			s.set("line-height", odtRatio(h/size))
			// LibreOffice puts the line gap of a single line above its
			// text, and the extra space of the lines below it. It leaves
			// that space out below the last line of a page, and below the
			// last line of each part of a table cell when the settings say
			// so, see readSettings.
			multiple := odtRatio(min(pct/100, 10))
			if pct > 100 && c.nested == 0 && !c.part && (c.cells == 0 || !c.cellSpace) {
				multiple += " last"
			}
			s.set("-ivy-line-multiple", multiple)
			c.aloneOK, c.aloneBottom = pct >= 100, max(h-ratio*size, 0)
		}
	default:
		if v, ok := odtLength(lh); ok && v > 0 {
			s.set("line-height", odtPt(v))
			c.lineFixed = true
		} else if v, ok := odtLength(p["line-height-at-least"]); ok && v > ratio*size {
			s.set("line-height", odtPt(v))
			c.aloneOK = true
		} else if v, ok := odtLength(p["line-spacing"]); ok {
			s.set("line-height", odtPt(max(ratio*size+v, 1)))
		} else {
			s.set("line-height", odtRatio(ratio))
			s.set("-ivy-line-multiple", "1")
			c.aloneOK, c.lineMultiple = true, 1
		}
	}
	if p["number-lines"] == "false" {
		s.set("-ivy-line-numbers", "none")
	} else if n, err := strconv.Atoi(p["line-number"]); err == nil && n > 0 && c.st.lineNumbers != nil {
		// text:line-number gives the number of the first line of the
		// paragraph
		s.set("-ivy-line-numbers", c.st.lineNumbers.value(min(n, 32767), true))
	}
	switch p["text-align"] {
	case "center":
		s.set("text-align", "center")
	case "end", "right":
		s.set("text-align", "right")
	case "justify":
		s.set("text-align", "justify")
		// LibreOffice shrinks the spaces of a justified line down to the
		// part of their width that loext:word-spacing-minimum gives
		// (D77)
		if v, ok := strings.CutSuffix(p["word-spacing-minimum"], "%"); ok {
			if pct, err := strconv.ParseFloat(v, 64); err == nil && pct >= 0 && pct < 100 {
				s.set("-ivy-space-shrink", strconv.FormatFloat(100-pct, 'f', -1, 64)+"%")
			}
		}
	default:
		s.set("text-align", "left")
	}
	// LibreOffice breaks no page in a note, a frame, a header or a
	// footer (libreoffice/odt/tdf148897.odt).
	for _, b := range [...]string{"break-before", "break-after"} {
		if v := p[b]; (v == "page" || v == "column") && c.nested == 0 && !c.part {
			s.set(b, v)
		}
	}
	if p["keep-with-next"] == "always" {
		s.set("break-after", "avoid")
	}
	if p["keep-together"] == "always" {
		s.set("break-inside", "avoid")
	}
	// Without fo:orphans and fo:widows, LibreOffice splits a paragraph at
	// any line.
	for _, k := range [...]string{"orphans", "widows"} {
		n, err := strconv.Atoi(p[k])
		if err != nil || n < 1 {
			n = 1
		}
		s.set(k, strconv.Itoa(min(n, 100)))
	}
	if v, ok := odtLength(p["tab-stop-distance"]); ok && v > 0 {
		s.set("tab-size", odtPt(v))
	} else {
		s.set("tab-size", "36pt")
	}
	s.set("-ivy-tab-stops", odtTabStopsCSS(p["tab-stops"], left))
	return s.String()
}

// odtTabStopsCSS returns the value of -ivy-tab-stops of the tab stops of a
// paragraph, which odtTabStops encoded, or "" for a paragraph without
// tab stops. The position of a stop of OpenDocument is from the left
// margin of the paragraph, left, as LibreOffice places it, and the layout
// measures it from the edge of the margin of the paragraph.
func odtTabStopsCSS(stops string, left float64) string {
	var b strings.Builder
	for line := range strings.Lines(stops) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 3 {
			continue
		}
		pos, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(odtPt(max(pos+left, 0)) + " " + f[1])
		if f[2] != "" {
			b.WriteString(" " + odtQuote(f[2]))
		}
	}
	return b.String()
}

// paragraph converts a text:p or a text:h element.
func (c *odtConverter) paragraph(n roxmltree.Node) {
	name := c.styleName(n)
	p := c.st.props("paragraph", name)
	if p["display"] == "none" && !c.showsContent(n, p, 0) {
		// LibreOffice hides a paragraph whose text is all hidden, with
		// text:display none (libreoffice/odt/tdf152106.odt).
		return
	}
	if v := odtColor(p["background-color"]); v != "" {
		defer func(back string) { c.back = back }(c.back)
		c.back = v
	}
	list := c.list
	c.list = nil
	defer func() { c.list = list }()
	// A heading outside a list takes its number from the outline.
	item := list
	if item == nil && n.TagName().Name() == "h" {
		item = c.outlineItem(n)
	}
	left, indent := c.indents(name, p, item)
	if list != nil && list.marker == "" && list.lvl != nil && list.lvl.hasLabelPosition && !list.lvl.labelAlignment && indent < 0 {
		// In the mode label-width-and-position, the label of a paragraph
		// without a number, such as a list header, is empty but keeps its
		// width, text:min-label-width, so its first line starts at the
		// margin as its other lines.
		indent = 0
	}
	// LibreOffice keeps the spacing above a paragraph at the top of the
	// part of a cell after a page break, also when contextual spacing
	// leaves it out.
	cellTop, _ := odtLength(p["margin-top"])
	if p["contextual-spacing"] == "true" {
		// LibreOffice leaves out the spacing between two paragraphs of
		// the same paragraph style
		style := c.st.common("paragraph", name)
		var zero odtProps
		if prev, ok := odtParagraphNear(n, false); ok && c.st.common("paragraph", c.styleName(prev)) == style {
			zero = odtProps{"margin-top": "0pt"}
		}
		if next, ok := odtParagraphNear(n, true); ok && c.st.common("paragraph", c.styleName(next)) == style {
			zero = zero.over(odtProps{"margin-bottom": "0pt"})
		}
		if zero != nil {
			p = p.over(zero)
		}
	}
	// The paragraph of a note or of a frame in the text of the paragraph
	// sets the line spacing of its own, see spanLineHeight.
	defer func(m float64) { c.lineMultiple = m }(c.lineMultiple)
	line := c.lineFont(n, p)
	// LibreOffice puts the text of a note right after its number. A
	// hanging indent puts the number in the indent and the text at the
	// margin, as the label of a list. The number is an absolute box
	// there, so that the line can break a long word after it.
	hang := 0.0
	if c.noteMark && indent < 0 {
		hang, indent = -indent, 0
	}
	c.w.WriteString(`<p style="` + odtAttrText(c.paragraphStyle(line, left, indent, cellTop)) + `">`)
	mark := c.w.Len()
	c.paraW, c.paraMark = c.w, mark
	c.paraTop, _ = odtLength(p["margin-top"])
	c.paraLine = line
	paraLeft, paraRight := c.paraLeft, c.paraRight
	defer func() { c.paraLeft, c.paraRight = paraLeft, paraRight }()
	c.paraLeft = left
	c.paraRight, _ = odtLength(p["margin-right"])
	if c.noteMark {
		c.noteMark = false
		if hang > 0 {
			c.w.WriteString(`<span class="fnref" style="position: absolute; margin-left: ` + odtPt(-hang) + `"></span>`)
		} else {
			c.w.WriteString(`<span class="fnref"></span>`)
		}
	}
	// The frames at the top of the paragraph come first, before the
	// label of the list and the text.
	top := c.topFrames(n, nil, 0)
	for _, e := range top {
		c.frame(e)
	}
	atTop := c.atTop
	defer func() { c.atTop = atTop }()
	c.atTop = top
	if item != nil && item.marker != "" {
		c.marker(item, p, line, left, indent)
		item.marker = ""
	}
	c.space = true
	if bg := odtColor(p["text-background-color"]); bg != "" {
		// The background of the text of the paragraph is behind its
		// text only, and an empty paragraph shows none.
		var inner strings.Builder
		w := c.w
		c.w = &inner
		c.inlines(n, p, line)
		c.w = w
		if inner.Len() > 0 {
			c.w.WriteString(`<span style="background-color: ` + bg + `">` + inner.String() + "</span>")
		}
	} else {
		c.inlines(n, p, line)
	}
	// A paragraph without text has the height of one line, also when it
	// holds frames anchored to it or to a character, as in LibreOffice:
	// frames that float, that are at the top of the paragraph or that have
	// the wrap run-through. The line goes below a frame at the top.
	if only, lined := c.floatsOnly(n, 0); c.w.Len() == mark || only && lined {
		c.w.WriteString("<br/>")
	}
	c.w.WriteString("</p>")
	c.lastBottom, _ = odtLength(p["margin-bottom"])
	c.forced = false
	if v := p["break-after"]; v == "page" || v == "column" {
		c.lastBottom, c.forced = 0, true
	}
}

// showsContent reports whether the paragraph n, whose text has the
// properties p, shows any content: text that a span shows, a frame, a
// shape or a note. It looks at most 64 levels deep.
func (c *odtConverter) showsContent(n roxmltree.Node, p odtProps, depth int) bool {
	if depth > 64 {
		return true
	}
	for e := range n.Children() {
		if e.IsText() {
			if s, _ := e.Text(); p["display"] != "none" && s != "" {
				return true
			}
			continue
		}
		if !e.IsElement() {
			continue
		}
		switch name := e.TagName().Name(); {
		case name == "span" || name == "a":
			if c.showsContent(e, c.st.textOver(p, c.styleName(e)), depth+1) {
				return true
			}
		case name == "s" || name == "tab" || name == "line-break" || name == "soft-page-break" ||
			strings.HasSuffix(name, "mark") || strings.HasSuffix(name, "mark-start") || strings.HasSuffix(name, "mark-end"):
			// spaces, breaks and marks of hidden text show nothing
		default:
			return true
		}
	}
	return false
}

// topFrames appends to frames the frames of the paragraph n that go at
// its top, and returns them. It looks in the text of n and in its spans
// and links, at most 64 levels deep. See topFrame.
func (c *odtConverter) topFrames(n roxmltree.Node, frames []roxmltree.Node, depth int) []roxmltree.Node {
	if depth > 64 {
		return frames
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "frame":
			if c.topFrame(e) {
				frames = append(frames, e)
			}
		case "span", "a":
			frames = c.topFrames(e, frames, depth+1)
		}
	}
	return frames
}

// topFrame reports whether the frame n goes at the top of its paragraph:
// a frame that the paragraph anchors, without wrap, at the top of the
// paragraph or of its content. LibreOffice puts such a frame there, also
// when text comes before it in the paragraph, and the text of the
// paragraph starts below the frame.
func (c *odtConverter) topFrame(n roxmltree.Node) bool {
	if odtAttr(n, "anchor-type") != "paragraph" {
		return false
	}
	g := c.graphic(n)
	if g["wrap"] != "none" {
		return false
	}
	if rel := g["vertical-rel"]; rel != "paragraph" && rel != "paragraph-content" {
		return false
	}
	y, _ := odtLength(odtAttr(n, "y"))
	return g["vertical-pos"] == "top" || g["vertical-pos"] == "from-top" && y == 0
}

// floatsOnly reports whether the paragraph n, or its span or link n,
// holds no text and no object as a character, at most 64 levels deep.
// lined is set when it holds a frame or a shape anchored to the paragraph
// or to a character.
func (c *odtConverter) floatsOnly(n roxmltree.Node, depth int) (only, lined bool) {
	if depth > 64 {
		return false, false
	}
	for e := range n.Children() {
		switch {
		case e.IsText():
			if t, _ := e.Text(); strings.TrimSpace(t) != "" {
				return false, false
			}
		case !e.IsElement() || odtAloneElements[e.TagName().Name()]:
		case e.TagName().Name() == "span" || e.TagName().Name() == "a":
			ok, l := c.floatsOnly(e, depth+1)
			if !ok {
				return false, false
			}
			lined = lined || l
		case e.TagName().Name() == "frame" || odtIsShape(e):
			switch odtAttr(e, "anchor-type") {
			case "as-char":
				return false, false
			case "paragraph", "char":
				lined = true
			}
		default:
			return false, false
		}
	}
	return true, lined
}

// odtParagraphNear returns the paragraph after the paragraph n, or before
// it when next is false, in the same text: a text:p or a text:h, which can
// be in a list. It returns false when a table or the end of the text, such
// as the end of a cell, comes first.
func odtParagraphNear(n roxmltree.Node, next bool) (roxmltree.Node, bool) {
	sibling := func(e roxmltree.Node) (roxmltree.Node, bool) {
		if next {
			return e.NextSiblingElement()
		}
		return e.PrevSiblingElement()
	}
	cur := n
	for range 64 {
		for e, ok := sibling(cur); ok; e, ok = sibling(e) {
			if p, found := odtParagraphIn(e, next, 0); found {
				return p, true
			}
			if name := e.TagName().Name(); name != "soft-page-break" && !odtListElement(e) {
				return roxmltree.Node{}, false
			}
		}
		// the paragraphs after the list that holds n
		parent, ok := cur.Parent()
		if !ok || !parent.IsElement() || !odtListElement(parent) {
			break
		}
		cur = parent
	}
	return roxmltree.Node{}, false
}

// odtParagraphIn returns e if it is a paragraph, or else the first
// paragraph of the list e, or its last when next is false.
func odtParagraphIn(e roxmltree.Node, next bool, depth int) (roxmltree.Node, bool) {
	switch e.TagName().Name() {
	case "p", "h":
		return e, true
	}
	if !odtListElement(e) || depth > 64 {
		return roxmltree.Node{}, false
	}
	var last roxmltree.Node
	found := false
	for c := range e.Children() {
		if !c.IsElement() {
			continue
		}
		if p, ok := odtParagraphIn(c, next, depth+1); ok {
			if next {
				return p, true
			}
			last, found = p, true
		}
	}
	return last, found
}

// odtListElement reports whether e is a text:list, or an item or a header
// of one.
func odtListElement(e roxmltree.Node) bool {
	switch e.TagName().Name() {
	case "list", "list-item", "list-header":
		return true
	}
	return false
}

// odtOutlineKey is the key of the counters of the headings in
// odtConverter.counters. No list style has this name.
const odtOutlineKey = "\x00outline"

// outlineItem counts the heading n, a text:h outside a list, and returns
// the list item that gives its number from the text:outline-style. It
// returns nil if the heading has no number.
func (c *odtConverter) outlineItem(n roxmltree.Node) *odtList {
	levels := c.st.outline
	level := 1
	if v, err := strconv.Atoi(odtAttr(n, "outline-level")); err == nil {
		level = v
	}
	if levels == nil || level < 1 || level > 10 || odtAttr(n, "is-list-header") == "true" {
		return nil
	}
	lvl := levels[level-1]
	if lvl == nil {
		return nil
	}
	counters, ok := c.counters[odtOutlineKey]
	if !ok {
		counters = &[10]int{}
		c.counters[odtOutlineKey] = counters
	}
	i := level - 1
	switch v, err := strconv.Atoi(odtAttr(n, "start-value")); {
	case odtAttr(n, "restart-numbering") == "true" && err == nil:
		counters[i] = v - 1
	case odtAttr(n, "restart-numbering") == "true", counters[i] == 0:
		counters[i] = lvl.start - 1
	}
	counters[i]++
	for j := level; j < 10; j++ {
		counters[j] = 0
	}
	// A heading under a level that has no heading yet counts that level
	// once: LibreOffice numbers the headings of level 2 before the first
	// heading of level 1 as 1.1, and that heading as 2, as on page 3 of
	// libreoffice/odt/tdf142694-1.odt.
	for j := range i {
		if counters[j] == 0 {
			counters[j] = 1
			if levels[j] != nil {
				counters[j] = max(levels[j].start, 1)
			}
		}
	}
	marker := odtListMarker(levels, lvl, counters, i)
	if marker == "" {
		return nil
	}
	return &odtList{level: i, marker: marker, lvl: lvl}
}

// marker writes the marker of the first paragraph of an item of a list,
// whose paragraph has the properties p, the text properties parent in its
// style, the margin left and the indent of its first line indent. A label that follows a tab ends at the tab stop of the level when
// the stop is after the start of the line, else at the margin.
func (c *odtConverter) marker(list *odtList, p, parent odtProps, left, indent float64) {
	var s odtCSS
	text := list.marker
	// space is the width from the start of the line to the text after
	// the label, or 0
	space := 0.0
	switch list.lvl.followedBy {
	case "space":
		text += " "
	case "nothing":
	default:
		switch {
		case list.lvl.hasTabStop && list.lvl.tabStop > left+indent:
			space = list.lvl.tabStop - left - indent
		case -indent > 0:
			space = -indent
		default:
			text += "\t"
		}
	}
	shift := ""
	switch list.lvl.labelAlign {
	case "end", "right":
		shift = "-100%"
	case "center":
		shift = "-50%"
	}
	if shift != "" && space > 0 {
		// The label ends, or has its center, at the start of the line,
		// and the text after it starts at the stop. The box of the label
		// has no width, and the label moves to the left as it is drawn.
		// The label does not wrap in the box of no width, so that a label
		// with a space, such as " 1)", takes one line
		// (libreoffice/odt/tdf146272.odt).
		mp := c.markerProps(list, p)
		c.w.WriteString(`<span style="display: inline-block; width: 0; text-indent: 0"><span style="` +
			odtAttrText("display: inline-block; white-space: nowrap; transform: translateX("+shift+")"+joinStyle(c.spanStyle(mp, parent))) + `">`)
		odtEscape(c.w, text, false)
		c.w.WriteString(`</span></span><span style="display: inline-block; width: ` + odtPt(space) + `"></span>`)
		return
	}
	if space > 0 {
		s.set("display", "inline-block")
		s.set("min-width", odtPt(space))
		s.set("text-indent", "0")
	}
	mp := c.markerProps(list, p)
	style := s.String()
	if span := c.spanStyle(mp, parent); span != "" {
		if style != "" {
			style += "; "
		}
		style += span
	}
	c.w.WriteString(`<span style="` + odtAttrText(style) + `">`)
	odtEscape(c.w, text, false)
	c.w.WriteString("</span>")
}

// markerProps returns the properties of the text of the marker of the
// list item list in a paragraph with the properties p.
func (c *odtConverter) markerProps(list *odtList, p odtProps) odtProps {
	mp := p.over(list.lvl.props)
	if v := list.lvl.props["font-name"]; v != "" && list.lvl.bullet != "" {
		// A bullet of a symbol font holds a character of Unicode, which the
		// font of the text draws.
		if fam, _ := c.st.font(odtProps{"font-name": v}); strings.Contains(strings.ToLower(fam), "symbol") || strings.Contains(strings.ToLower(fam), "dings") {
			mp["font-name"] = p["font-name"]
		}
	}
	return mp
}

// joinStyle returns the declarations s after a declaration: "; " and s,
// or "" when s is empty.
func joinStyle(s string) string {
	if s == "" {
		return ""
	}
	return "; " + s
}

// text writes text with the properties p, with its runs of white space
// collapsed to one space, as OpenDocument says. The East Asian language of
// p goes on the CJK text, so that its characters take the faces of that
// language.
func (c *odtConverter) text(s string, p odtProps) {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !c.space {
				b.WriteByte(' ')
				c.space = true
			}
			continue
		}
		b.WriteRune(r)
		c.space = false
	}
	text := b.String()
	if !strings.ContainsFunc(text, fontdb.IsCJK) {
		odtEscape(c.w, text, false)
		return
	}
	lang := odtAsianLang(p)
	if lang != "" {
		c.w.WriteString(`<span lang="` + odtAttrText(lang) + `">`)
	}
	// The East Asian text takes its own size, style:font-size-asian.
	west, asian := odtFontSize(p), odtSizeOf(p, "-asian")
	if asian == west {
		odtEscape(c.w, text, false)
	} else {
		if va, scale := odtTextPosition(p["text-position"]); va != "" {
			asian *= scale
		}
		for len(text) > 0 {
			cjk := strings.IndexFunc(text, fontdb.IsCJK)
			if cjk < 0 {
				odtEscape(c.w, text, false)
				break
			}
			odtEscape(c.w, text[:cjk], false)
			text = text[cjk:]
			end := strings.IndexFunc(text, func(r rune) bool { return !fontdb.IsCJK(r) })
			if end < 0 {
				end = len(text)
			}
			c.w.WriteString(`<span style="font-size: ` + odtPt(asian) + `">`)
			odtEscape(c.w, text[:end], false)
			c.w.WriteString("</span>")
			text = text[end:]
		}
	}
	if lang != "" {
		c.w.WriteString("</span>")
	}
}

// spaced writes the spaces or the tab s, with the properties p, in an
// element whose style has the text properties parent.
func (c *odtConverter) spaced(s string, p, parent odtProps) {
	if style := c.textStyle(p, parent); style != "" {
		c.w.WriteString(`<span style="` + odtAttrText(style) + `">` + s + "</span>")
		return
	}
	c.w.WriteString(s)
}

// odtSafeLink reports whether a link of a document can be a link of the
// layout: a URL of the web or of mail.
func odtSafeLink(href string) bool {
	lower := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// inlines converts the inline content of n, whose text has the properties
// p, in an element whose style has the text properties parent.
func (c *odtConverter) inlines(n roxmltree.Node, p, parent odtProps) {
	if !c.enter() {
		return
	}
	defer c.leave()
	for e := range n.Children() {
		if e.IsText() {
			if p["display"] == "none" {
				// text:display none hides the text of the style
				continue
			}
			s, _ := e.Text()
			if style := c.textStyle(p, parent); style != "" && strings.TrimSpace(s) != "" {
				c.w.WriteString(`<span style="` + odtAttrText(style) + `">`)
				c.text(s, p)
				c.w.WriteString("</span>")
			} else {
				c.text(s, p)
			}
			continue
		}
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "span":
			sp := c.st.textOver(p, c.styleName(e))
			if sp["display"] == "none" {
				continue
			}
			if style := c.spanStyle(sp, parent); style != "" {
				c.w.WriteString(`<span style="` + odtAttrText(style) + `">`)
				c.inlines(e, sp, sp)
				c.w.WriteString("</span>")
			} else {
				c.inlines(e, sp, parent)
			}
		case "s":
			count := 1
			if v, err := strconv.Atoi(odtAttr(e, "c")); err == nil && v > 1 {
				count = min(v, 1024)
			}
			c.spaced(strings.Repeat(" ", count), p, parent)
			c.space = false
		case "tab":
			// the leader of a tab takes the font of the tab
			c.spaced("\t", p, parent)
			c.space = true
		case "line-break":
			c.w.WriteString("<br/>")
			c.space = true
		case "a":
			// The text of a link takes the text properties of the style of
			// the link, text:style-name, as the text of a span does, such
			// as Index Link in a table of contents. LibreOffice draws a
			// link that the reader did not visit, so ivy does not read
			// text:visited-style-name.
			href := odtAttr(e, "href")
			safe := odtSafeLink(href)
			if safe {
				c.w.WriteString(`<a href="` + odtAttrText(href) + `">`)
			}
			ap := c.st.textOver(p, c.styleName(e))
			if style := c.spanStyle(ap, parent); style != "" {
				c.w.WriteString(`<span style="` + odtAttrText(style) + `">`)
				c.inlines(e, ap, ap)
				c.w.WriteString("</span>")
			} else {
				c.inlines(e, ap, parent)
			}
			if safe {
				c.w.WriteString("</a>")
			}
		case "note":
			c.note(e)
		case "page-number":
			c.w.WriteString(`<span class="pg"></span>`)
			c.space = false
		case "page-count":
			c.w.WriteString(`<span class="pgs"></span>`)
			c.space = false
		case "file-name":
			// the name of the file of ivy.Config, without its folder, in
			// place of the text that the file keeps (D117)
			name := c.d.cfg.Name
			if name == "" || odtAttr(e, "fixed") == "true" || p["display"] == "none" {
				c.inlines(e, p, parent)
				continue
			}
			switch odtAttr(e, "display") {
			case "path":
				continue
			case "name":
				name = strings.TrimSuffix(name, path.Ext(name))
			}
			if style := c.textStyle(p, parent); style != "" {
				c.w.WriteString(`<span style="` + odtAttrText(style) + `">`)
				c.text(name, p)
				c.w.WriteString("</span>")
			} else {
				c.text(name, p)
			}
		case "frame":
			if !slices.Contains(c.atTop, e) {
				c.frame(e)
			}
		case "ruby":
			if base, ok := odtChild(e, "ruby-base"); ok {
				c.inlines(base, p, parent)
			}
		case "bookmark", "bookmark-start", "bookmark-end", "reference-mark", "reference-mark-start",
			"reference-mark-end", "soft-page-break", "change", "change-start", "change-end",
			"annotation", "annotation-end", "toc-mark", "alphabetical-index-mark", "user-index-mark":
		case "number":
			// text:number holds the number of a list item or a heading,
			// which the conversion counts itself.
		case "placeholder":
			// LibreOffice shows the text of a placeholder on the screen,
			// and does not print it.
		case "hidden-text", "hidden-paragraph":
			if odtAttr(e, "is-hidden") != "true" {
				c.inlines(e, p, parent)
			}
		default:
			if odtIsShape(e) {
				c.shape(e)
				continue
			}
			// A field, such as text:date or text:sequence, shows the text
			// that the file holds. A link around a frame, draw:a, shows its
			// frame.
			c.inlines(e, p, parent)
		}
	}
}

// listBlock converts a text:list.
func (c *odtConverter) listBlock(n roxmltree.Node) {
	style := odtAttr(n, "style-name")
	level := 0
	outer := c.list
	if outer != nil {
		level = outer.level + 1
		if style == "" {
			style = outer.style
		}
	}
	if level >= 10 || !c.enter() {
		c.deep = c.deep || level >= 10
		return
	}
	defer c.leave()
	levels := c.st.lists[style]
	counters, ok := c.counters[style]
	if !ok {
		counters = &[10]int{}
		c.counters[style] = counters
	}
	if level == 0 && odtAttr(n, "continue-numbering") != "true" && odtAttr(n, "continue-list") == "" {
		*counters = [10]int{}
	}
	for item := range n.Children() {
		if !item.IsElement() {
			continue
		}
		name := item.TagName().Name()
		if name != "list-item" && name != "list-header" {
			continue
		}
		var lvl *odtListLevel
		if levels != nil {
			lvl = levels[level]
		}
		if lvl == nil {
			lvl = &odtListLevel{bullet: "•", followedBy: "listtab", textIndent: -18, marginLeft: 36 * float64(level+1), hasLabelPosition: true, display: 1, start: 1, props: odtProps{}}
		}
		marker := ""
		if name == "list-item" {
			if v, err := strconv.Atoi(odtAttr(item, "start-value")); err == nil {
				counters[level] = v - 1
			} else if counters[level] == 0 {
				counters[level] = lvl.start - 1
			}
			counters[level]++
			for i := level + 1; i < 10; i++ {
				counters[i] = 0
			}
			marker = odtListMarker(levels, lvl, counters, level)
		}
		for e := range item.Children() {
			if !e.IsElement() {
				continue
			}
			c.list = &odtList{style: style, level: level, marker: marker, lvl: lvl}
			marker = ""
			if e.TagName().Name() == "list" {
				c.list.marker = ""
			}
			c.block(e)
		}
		c.list = outer
	}
	c.list = outer
}

// odtListMarker returns the text of the marker of an item of a list at the
// level.
func odtListMarker(levels *[10]*odtListLevel, lvl *odtListLevel, counters *[10]int, level int) string {
	if lvl.bullet != "" {
		return lvl.bullet
	}
	if lvl.format == "" {
		return lvl.prefix + lvl.suffix
	}
	var parts []string
	for i := max(level-lvl.display+1, 0); i <= level; i++ {
		format := lvl.format
		if levels != nil && levels[i] != nil && levels[i].format != "" {
			format = levels[i].format
		}
		parts = append(parts, odtNumber(max(counters[i], 1), format))
	}
	return lvl.prefix + strings.Join(parts, ".") + lvl.suffix
}

// odtNumber writes n in the number format of OpenDocument: "1", "a", "A",
// "i" or "I".
func odtNumber(n int, format string) string {
	switch format {
	case "a", "A":
		if n <= 0 {
			return strconv.Itoa(n)
		}
		s := strings.Repeat(string(rune('a'+(n-1)%26)), min((n-1)/26+1, 64))
		if format == "A" {
			s = strings.ToUpper(s)
		}
		return s
	case "i", "I":
		s := odtRoman(n)
		if format == "I" {
			s = strings.ToUpper(s)
		}
		return s
	}
	return strconv.Itoa(n)
}

// odtRoman writes n in lower case Roman numerals, or in decimal outside 1
// to 3999.
func odtRoman(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, r := range [...]struct {
		v int
		s string
	}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
		for n >= r.v {
			b.WriteString(r.s)
			n -= r.v
		}
	}
	return b.String()
}

// note converts a text:note: a footnote at the foot of its page, or an
// endnote at the end of the text.
func (c *odtConverter) note(n roxmltree.Node) {
	body, ok := odtChild(n, "note-body")
	if !ok || !c.enter() {
		return
	}
	defer c.leave()
	space, list, last := c.space, c.list, c.lastBottom
	c.list = nil
	c.nested++
	c.lastBottom = 0
	defer func() {
		c.space, c.list, c.lastBottom = space, list, last
		c.nested--
	}()
	if odtAttr(n, "note-class") == "endnote" {
		c.endnoteNum++
		mark := odtRoman(c.endnoteNum)
		c.w.WriteString(`<span style="vertical-align: super; font-size: 0.58em">` + mark + "</span>")
		w := c.w
		c.w = &c.endnotes
		c.w.WriteString(`<div><span style="float: left; margin-right: 6pt">` + mark + "</span>")
		c.blocks(body)
		c.w.WriteString("</div>")
		c.w = w
		return
	}
	c.w.WriteString(`<span class="fn">`)
	c.noteMark = true
	c.blocks(body)
	c.noteMark = false
	c.w.WriteString("</span>")
}

// table converts a table:table.
func (c *odtConverter) table(n roxmltree.Node) {
	if !c.enter() {
		return
	}
	defer c.leave()
	list := c.list
	c.list = nil
	defer func() { c.list = list }()
	p := c.st.props("table", c.styleName(n))
	var columns []odtColumn
	var rows []roxmltree.Node
	var headerRows int
	c.tableParts(n, &columns, &rows, &headerRows, 0)
	if len(rows) == 0 {
		return
	}
	var s odtCSS
	// widths are the widths of the columns, in points, or in percentages of
	// the width of the table when rel is set.
	widths, rel := odtColumnWidths(columns)
	total := 0.0
	for _, w := range widths {
		total += w
	}
	w, ok := odtLength(p["width"])
	ok = ok && w > 0
	if p["align"] == "margins" {
		// LibreOffice gives a table with table:align margins the width
		// between its margins, and ignores its style:width. Its columns
		// keep their share of the width (odf/testdata/table-relative.odt).
		ok = false
		if !rel && total > 0 {
			for i := range widths {
				widths[i] *= 100 / total
			}
			rel, total = true, 100
		}
	}
	if ok && !rel && total > 0 && math.Abs(total-w) > 0.5 {
		// LibreOffice gives the columns of a table whose columns are not
		// as wide as the table their share of the width of the table
		// (libreoffice/odt/birt-min.odt).
		for i := range widths {
			widths[i] *= w / total
		}
		total = w
	}
	// LibreOffice cuts a table that is wider than its cell at the right
	// edge of the cell. The columns keep their widths, and the part of
	// the table past the edge does not show (libreoffice/odt/birt-min.odt).
	clip := !rel && c.area.holds(c) && max(total, w) > c.area.width+0.5
	switch {
	case ok:
		s.set("width", odtPt(w))
	case rel || p["align"] == "margins":
		// LibreOffice gives a table without a width and with relative
		// columns the width between its margins, whatever its
		// table:align, and so it does for a table with table:align
		// margins.
		left, _ := odtLength(p["margin-left"])
		right, _ := odtLength(p["margin-right"])
		s.set("width", odtCalc(100, -min(max(left+right, -14400), 14400)))
	case total > 0:
		s.set("width", odtPt(total))
	}
	if total > 0 {
		s.set("table-layout", "fixed")
	}
	switch p["align"] {
	case "center":
		s.set("margin-left", "auto")
		s.set("margin-right", "auto")
	case "right":
		s.set("margin-left", "auto")
	default:
		if v, ok := odtLength(p["margin-left"]); ok && v != 0 {
			s.set("margin-left", odtPt(v))
		}
	}
	// The spacing above the table adds to the spacing below the
	// paragraph before it, as for a paragraph.
	if v, ok := odtLength(p["margin-top"]); ok && v > 0 {
		forced := c.forced || p["break-before"] == "page"
		if forced {
			s.set("margin-top", odtPt(v))
			s.set("margin-break", "keep")
		} else {
			s.set("margin-top", odtPt(v+c.lastBottom))
		}
	}
	c.forced = false
	bottom, ok := odtLength(p["margin-bottom"])
	if ok && bottom > 0 {
		s.set("margin-bottom", odtPt(bottom))
	}
	if v := odtColor(p["background-color"]); v != "" {
		s.set("background-color", v)
	}
	if clip {
		c.w.WriteString(`<div style="overflow: hidden">`)
		defer c.w.WriteString("</div>")
	}
	c.w.WriteString(`<table style="` + odtAttrText(s.String()) + `">`)
	defer func() { c.lastBottom = max(bottom, 0) }()
	if total > 0 {
		c.w.WriteString("<colgroup>")
		for _, w := range widths {
			v := odtPt(w)
			if rel {
				v = odtNum(w) + "%"
			}
			c.w.WriteString(`<col style="width: ` + v + `"/>`)
		}
		c.w.WriteString("</colgroup>")
	}
	if headerRows > 0 {
		c.w.WriteString("<thead>")
	} else {
		c.w.WriteString("<tbody>")
	}
	colWidths := c.colWidths
	defer func() { c.colWidths = colWidths }()
	c.colWidths = nil
	if !rel && total > 0 {
		c.colWidths = widths
	}
	for i, row := range rows {
		if c.check() != nil {
			return
		}
		if i == headerRows && headerRows > 0 {
			c.w.WriteString("</thead><tbody>")
		}
		c.row(row, len(columns))
	}
	if headerRows > 0 && headerRows >= len(rows) {
		// a table of header rows only, as tdf141079.odt of LibreOffice
		// has, closes its head and has an empty body
		c.w.WriteString("</thead><tbody>")
	}
	c.w.WriteString("</tbody></table>")
}

// maxTableColumns bounds the columns of a table, since a column can repeat.
const maxTableColumns = 1024

// odtColumn is a column of a table: its style:column-width in points and
// its style:rel-column-width, or 0 when it has none.
type odtColumn struct {
	width, rel float64
}

// odtColumnWidths returns the widths of the columns of a table in points,
// from their style:column-width. When a column has no style:column-width
// and each column has a style:rel-column-width, as LibreOffice writes a
// table with table:align margins, it returns the relative widths as
// percentages of the width of the table, and rel is set.
func odtColumnWidths(columns []odtColumn) (widths []float64, rel bool) {
	widths = make([]float64, len(columns))
	absolute, relative, sum := true, true, 0.0
	for i, col := range columns {
		widths[i] = col.width
		absolute = absolute && col.width > 0
		relative = relative && col.rel > 0
		sum += col.rel
	}
	if absolute || !relative || len(columns) == 0 {
		return widths, false
	}
	for i, col := range columns {
		widths[i] = col.rel / sum * 100
	}
	return widths, true
}

// tableParts reads the columns and the rows of a table, with those in
// groups.
func (c *odtConverter) tableParts(n roxmltree.Node, columns *[]odtColumn, rows *[]roxmltree.Node, headerRows *int, depth int) {
	if depth > 4 {
		return
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "table-column":
			repeat := 1
			if v, err := strconv.Atoi(odtAttr(e, "number-columns-repeated")); err == nil && v > 1 {
				repeat = v
			}
			p := c.st.props("table-column", c.styleName(e))
			w, _ := odtLength(p["column-width"])
			col := odtColumn{width: max(w, 0)}
			if v, err := strconv.ParseFloat(strings.TrimSuffix(p["rel-column-width"], "*"), 64); err == nil && v > 0 && v < 1e9 {
				col.rel = v
			}
			for range min(repeat, maxTableColumns-len(*columns)) {
				*columns = append(*columns, col)
			}
		case "table-columns", "table-column-group", "table-header-columns":
			c.tableParts(e, columns, rows, headerRows, depth+1)
		case "table-header-rows":
			before := len(*rows)
			c.tableParts(e, columns, rows, headerRows, depth+1)
			if before == 0 {
				*headerRows = len(*rows)
			}
		case "table-rows", "table-row-group":
			c.tableParts(e, columns, rows, headerRows, depth+1)
		case "table-row":
			repeat := 1
			if v, err := strconv.Atoi(odtAttr(e, "number-rows-repeated")); err == nil && v > 1 {
				repeat = min(v, 64)
			}
			for range repeat {
				if len(*rows) < c.lim.MaxObjects {
					*rows = append(*rows, e)
				}
			}
		}
	}
}

// row converts a table:table-row.
func (c *odtConverter) row(n roxmltree.Node, columns int) {
	p := c.st.props("table-row", c.styleName(n))
	var s odtCSS
	defer func(h float64) { c.rowHeight = h }(c.rowHeight)
	c.rowHeight = 0
	if v, ok := odtLength(p["row-height"]); ok && v > 0 {
		s.set("height", odtPt(v))
		c.rowHeight = v
	} else if v, ok := odtLength(p["min-row-height"]); ok && v > 0 {
		s.set("height", odtPt(v))
	}
	c.w.WriteString(`<tr style="` + odtAttrText(s.String()) + `">`)
	// cells counts the columns of the cells of the row, and of the
	// covered cells that are not in the columns of a cell before them.
	// spanned counts the covered cells that a cell before them spans.
	cells, spanned := 0, 0
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		name := e.TagName().Name()
		if name != "table-cell" && name != "covered-table-cell" {
			continue
		}
		repeat := 1
		if v, err := strconv.Atoi(odtAttr(e, "number-columns-repeated")); err == nil && v > 1 {
			repeat = v
		}
		for range repeat {
			if cells >= maxTableColumns {
				break
			}
			if name == "covered-table-cell" {
				if spanned > 0 {
					spanned--
				} else {
					cells++
				}
				continue
			}
			span := 1
			if v, err := strconv.Atoi(odtAttr(e, "number-columns-spanned")); err == nil && v > 1 {
				span = min(v, maxTableColumns)
			}
			c.cell(e, c.cellWidth(cells, span))
			cells += span
			spanned = span - 1
		}
	}
	if cells > 0 && cells < columns {
		// LibreOffice fills a row that has fewer cells than the table
		// has columns with empty cells. Each holds an empty paragraph of
		// the default paragraph style, whose line can make the row
		// higher (libreoffice/odt/birt-min.odt).
		multiple := c.lineMultiple
		c.cells++
		c.lastBottom = 0
		style := odtAttrText(c.paragraphStyle(c.st.props("paragraph", "Standard"), 0, 0, 0))
		c.cells--
		c.lineMultiple = multiple
		c.w.WriteString(strings.Repeat(`<td><p style="`+style+`"><br/></p></td>`, min(columns, maxTableColumns)-cells))
	}
	c.w.WriteString("</tr>")
}

// odtCellArea is the area of a table cell that the converter writes: its
// width in points, the width inside its padding and its borders, and the
// depths of the cells and of the frames of the converter in it.
type odtCellArea struct {
	width, inner  float64
	cells, nested int
}

// holds reports whether the content that c writes is right in the cell of
// the area, and not in a cell or a frame inside it, and whether the area
// has a width.
func (a odtCellArea) holds(c *odtConverter) bool {
	return a.width > 0 && a.cells == c.cells && a.cells > 0 && a.nested == c.nested
}

// cellWidth returns the width of a cell that spans span columns from the
// column first of the table whose rows c writes, or 0 when it is not known.
func (c *odtConverter) cellWidth(first, span int) float64 {
	if first+span > len(c.colWidths) {
		return 0
	}
	w := 0.0
	for _, v := range c.colWidths[first : first+span] {
		w += v
	}
	return w
}

// cell converts a table:table-cell of the width width in points, or 0
// when the width is not known.
func (c *odtConverter) cell(n roxmltree.Node, width float64) {
	p := c.st.props("table-cell", c.styleName(n))
	var s odtCSS
	odtBox(&s, p)
	switch p["vertical-align"] {
	case "middle":
		s.set("vertical-align", "middle")
	case "bottom":
		s.set("vertical-align", "bottom")
	}
	// LibreOffice turns the text of a cell of the writing mode tb-rl, or
	// of bt-lr, which it writes as loext:writing-mode.
	turn := map[string]string{"bt-lr": "left", "tb-rl": "right", "tb": "right"}[p["writing-mode"]]
	if turn != "" {
		s.set("-ivy-text-turn", turn)
	}
	c.w.WriteString("<td")
	for _, a := range [...][2]string{{"number-columns-spanned", "colspan"}, {"number-rows-spanned", "rowspan"}} {
		if v, err := strconv.Atoi(odtAttr(n, a[0])); err == nil && v > 1 {
			c.w.WriteString(` ` + a[1] + `="` + strconv.Itoa(min(v, maxTableColumns)) + `"`)
		}
	}
	c.w.WriteString(` style="` + odtAttrText(s.String()) + `">`)
	// LibreOffice cuts the content of a cell at the bottom of a row of a
	// fixed height, style:row-height, which holds the padding and the
	// borders of the cell (libreoffice/odt/tdf152106.odt).
	clip := c.rowHeight > 0 && odtAttr(n, "number-rows-spanned") == "" && turn == ""
	if clip {
		h := c.rowHeight
		for _, side := range [...]string{"top", "bottom"} {
			h -= odtPadding(p, side) + odtBorderWidth(p, side)
		}
		c.w.WriteString(`<div style="max-height: ` + odtPt(max(h, 0)) + `; overflow: hidden">`)
	}
	mark := c.w.Len()
	c.lastBottom = 0
	c.cells++
	if v := odtColor(p["background-color"]); v != "" {
		defer func(back string) { c.back = back }(c.back)
		c.back = v
	}
	area := c.area
	inner := width
	for _, side := range [...]string{"left", "right"} {
		inner -= odtPadding(p, side) + odtBorderWidth(p, side)
	}
	c.area = odtCellArea{width: width, inner: max(inner, 0), cells: c.cells, nested: c.nested}
	c.blocks(n)
	c.area = area
	c.cells--
	if c.w.Len() == mark {
		c.w.WriteString("<p><br/></p>")
	}
	if clip {
		c.w.WriteString("</div>")
	}
	c.w.WriteString("</td>")
}

// odtPadding returns the padding in points of the side of a box with the
// properties p.
func odtPadding(p odtProps, side string) float64 {
	v, ok := odtLength(p["padding-"+side])
	if !ok {
		v, _ = odtLength(p["padding"])
	}
	return max(v, 0)
}

// odtBorderWidth returns the width in points of the border of the side of
// a box with the properties p, the first length of its value.
func odtBorderWidth(p odtProps, side string) float64 {
	v, ok := p["border-"+side]
	if !ok {
		v = p["border"]
	}
	for f := range strings.FieldsSeq(v) {
		if w, ok := odtLength(f); ok {
			return max(w, 0)
		}
	}
	return 0
}

// frame converts a draw:frame: an image, a text box or an object, inline
// or anchored.
func (c *odtConverter) frame(n roxmltree.Node) {
	w, _ := odtLength(odtAttr(n, "width"))
	h, _ := odtLength(odtAttr(n, "height"))
	if v, ok := odtLength(odtAttr(n, "min-height")); ok && h == 0 {
		h = v
	}
	w, h = min(max(w, 0), 14400), min(max(h, 0), 14400)
	x, _ := odtLength(odtAttr(n, "x"))
	y, _ := odtLength(odtAttr(n, "y"))
	g := c.graphic(n)
	w, h = c.relativeSize(n, g, w, h)
	c.place(n, x, y, w, g, func() { c.frameContent(n, w, h, g) })
}

// relativeSize returns the width and the height of the frame n of the
// width w and the height h, with the graphic properties g. LibreOffice
// gives a frame with style:rel-width a percentage of the width of its
// area: the paragraph area, or the page with loext:rel-width-rel page. With
// style:rel-height scale, the height keeps the ratio of the frame
// (libreoffice/odt/tdf148897.odt). The frame keeps its size when the
// converter does not know the width of the area, see floatLeft.
func (c *odtConverter) relativeSize(n roxmltree.Node, g odtProps, w, h float64) (float64, float64) {
	v, ok := strings.CutSuffix(odtAttr(n, "rel-width"), "%")
	pct, err := strconv.ParseFloat(v, 64)
	if !ok || err != nil || pct <= 0 || pct > 100 {
		return w, h
	}
	pg := c.layout
	if pg == nil || pg.columns > 1 || c.columns > 0 || c.cells > 0 || c.nested > 0 || c.part {
		return w, h
	}
	area := pg.width - pg.left - pg.right
	if g["rel-width-rel"] == "page" {
		area = pg.width
	}
	rw := min(max(area*pct/100, 0), 14400)
	if odtAttr(n, "rel-height") == "scale" && w > 0 {
		h = min(h*rw/w, 14400)
	}
	return rw, h
}

// graphic returns the graphic properties of the frame or the shape n. A
// frame or a shape without style:wrap has the wrap parallel, as in
// LibreOffice 26.8.
func (c *odtConverter) graphic(n roxmltree.Node) odtProps {
	g := c.st.props("graphic", c.styleName(n))
	if g["wrap"] == "" {
		g = g.over(odtProps{"wrap": "parallel"})
	}
	return g
}

// odtFloatPosition returns the value of -ivy-float-position of a frame with
// wrap at y points from the top of its area, from the graphic properties g:
// the page for style:vertical-rel page, and the page area for page-content
// (D60). It returns "" for a frame of another vertical-rel, which floats
// at its paragraph.
func odtFloatPosition(g odtProps, y float64) string {
	area := ""
	switch g["vertical-rel"] {
	case "page":
		area = "page "
	case "page-content":
		area = "margin "
	default:
		return ""
	}
	switch g["vertical-pos"] {
	case "top":
		return area + "top"
	case "middle":
		return area + "center"
	case "bottom":
		return area + "bottom"
	}
	return area + odtPt(y)
}

// odtWrapFlow returns the value of -ivy-wrap-flow of a frame with wrap,
// from the graphic properties g: the side of the text of style:wrap, and
// the larger of the left and the right margins, which are the distance
// of the text from the frame (D63). LibreOffice 26.8 starts a line after
// a frame that covers the start of the line at the frame, plus the
// distance, plus the margin of the paragraph, so the value has the
// keyword margin.
func odtWrapFlow(g odtProps) string {
	side := "both"
	switch g["wrap"] {
	case "left":
		side = "start"
	case "right":
		side = "end"
	case "biggest", "dynamic":
		// LibreOffice 26.8 puts the text of the optimal wrap, dynamic,
		// on the larger side of the frame only
		side = "maximum"
	}
	left, _ := odtLength(g["margin-left"])
	right, _ := odtLength(g["margin-right"])
	return side + " " + odtPt(min(max(left, right, 0), 14400)) + " margin"
}

// floatLeft returns the place of a frame or a shape of the width w that
// floats, at svg:x x, with the graphic properties g. left is the distance
// of its left edge from the left edge of its containing block, and width
// is the width of that block, in points. The block of a frame anchored to
// the page is the column, and the block of another frame is the content of
// its paragraph. The block of a frame that belongs to the page, in a
// section with columns, is the page area, see pageScoped. ok is false when
// the converter does not know the width of the column: in a table cell, a
// frame, a header, a footer or a section with columns.
func (c *odtConverter) floatLeft(anchor string, g odtProps, x, w float64) (left, width float64, ok bool) {
	pg := c.layout
	scoped := c.pageScoped(anchor, g)
	if pg == nil || pg.columns > 1 || c.columns > 0 && !scoped || c.cells > 0 || c.nested > 0 || c.part {
		return 0, 0, false
	}
	col := pg.width - pg.left - pg.right
	var pl, pr float64
	if anchor != "page" && !scoped {
		pl, pr = c.paraLeft, c.paraRight
	}
	width = col - pl - pr
	rel := g["horizontal-rel"]
	if rel == "" && anchor == "page" {
		rel = "page"
	}
	// The area of style:horizontal-rel, from the left edge of the block.
	// The paragraph area holds the margins of the paragraph, and the
	// content area of the paragraph does not.
	var areaLeft, areaWidth float64
	switch rel {
	case "page":
		areaLeft, areaWidth = -pg.left-pl, pg.width
	case "page-start-margin":
		areaLeft, areaWidth = -pg.left-pl, pg.left
	case "page-end-margin":
		areaLeft, areaWidth = col-pl, pg.right
	case "paragraph-content", "char":
		areaLeft, areaWidth = 0, width
	case "paragraph-start-margin":
		areaLeft, areaWidth = -pl, pl
	case "paragraph-end-margin":
		areaLeft, areaWidth = width, pr
	default:
		// page-content, paragraph, and the areas of a frame, which a
		// frame outside a frame does not have
		areaLeft, areaWidth = -pl, col
	}
	// LibreOffice aligns the frame with its fo:margin-left and
	// fo:margin-right in the area, and puts the frame itself at svg:x.
	marginLeft, _ := odtLength(g["margin-left"])
	marginRight, _ := odtLength(g["margin-right"])
	marginLeft, marginRight = min(max(marginLeft, 0), 14400), min(max(marginRight, 0), 14400)
	switch g["horizontal-pos"] {
	case "left", "inside":
		left = areaLeft + marginLeft
	case "right", "outside":
		left = areaLeft + areaWidth - w - marginRight
	case "center":
		left = areaLeft + marginLeft + (areaWidth-w-marginLeft-marginRight)/2
	default:
		left = areaLeft + x
	}
	return min(max(left, -14400), 14400), width, true
}

// pageScoped reports whether a frame anchored by anchor, with the graphic
// properties g, in a section with columns, belongs to the page, as
// LibreOffice wraps the text of every column around it (D98): a frame
// anchored to the page, or a frame at a position from the page or from
// the page area whose style:horizontal-rel is the page, the page area or
// a margin of the page. The page area is then its containing block. The
// section is in the flow of the page: not in a table cell, a frame, a
// header or a footer, and the page itself has one column.
func (c *odtConverter) pageScoped(anchor string, g odtProps) bool {
	pg := c.layout
	if pg == nil || pg.columns > 1 || c.columns == 0 || c.cells > 0 || c.nested > 0 || c.part {
		return false
	}
	if anchor == "page" {
		return true
	}
	if odtFloatPosition(g, 0) == "" {
		return false
	}
	switch g["horizontal-rel"] {
	case "page", "page-content", "page-start-margin", "page-end-margin":
		return true
	}
	return false
}

// floatEdge returns the side and the margin of a frame or a shape that
// floats at svg:x x, with the graphic properties g, when the converter
// does not know the width of the column: in a table cell, a frame, a
// header, a footer or a section with columns. See floatLeft. The frame
// floats to the left, with a margin from the left edge of the content of
// its paragraph, or to the right, with a margin from the right edge. ok is
// false when the place needs the width of the column: for a frame at the
// center, in an area of the page, or anchored to the page.
func (c *odtConverter) floatEdge(anchor string, g odtProps, x float64) (side string, margin float64, ok bool) {
	if anchor == "page" {
		return "", 0, false
	}
	// The distances of the left and the right edges of the area of
	// style:horizontal-rel inside the content of the paragraph. The
	// paragraph area holds the margins of the paragraph.
	var areaLeft, areaRight float64
	switch g["horizontal-rel"] {
	case "paragraph-content", "char":
	case "paragraph", "":
		areaLeft, areaRight = -c.paraLeft, -c.paraRight
	default:
		return "", 0, false
	}
	marginLeft, _ := odtLength(g["margin-left"])
	marginRight, _ := odtLength(g["margin-right"])
	marginLeft, marginRight = min(max(marginLeft, 0), 14400), min(max(marginRight, 0), 14400)
	switch g["horizontal-pos"] {
	case "left", "inside":
		margin = areaLeft + marginLeft
	case "right", "outside":
		return "right", min(max(areaRight+marginRight, -14400), 14400), true
	case "center":
		return "", 0, false
	default:
		margin = areaLeft + x
	}
	return "left", min(max(margin, -14400), 14400), true
}

// pageFloatPosition returns the value of -ivy-float-position of a frame
// anchored to the page at y points from the top of its area, with the
// graphic properties g, or "" when the frame stays an absolute box: in a
// table cell, a frame, a header or a footer (D60), or when its
// style:vertical-rel is not the page or the page area. In a section with
// columns, the frame belongs to the page (D98). The caller keeps a frame
// with the wrap run-through absolute too.
func (c *odtConverter) pageFloatPosition(g odtProps, y float64) string {
	if _, _, ok := c.floatLeft("page", g, 0, 0); !ok {
		return ""
	}
	if g["vertical-rel"] == "" {
		g = g.over(odtProps{"vertical-rel": "page"})
	}
	return odtFloatPosition(g, y)
}

// pageFloat sets the style s of a frame or a shape of the width w that is
// anchored to the page, at svg:x x, with the graphic properties g. The
// frame floats at its position on the page (D60). The text wraps around it
// on the sides of style:wrap (D63). See floatSide for a frame with the
// wrap none.
func (c *odtConverter) pageFloat(s *odtCSS, g odtProps, x, w float64, position string) {
	c.floatSide(s, "page", g, x, w)
	odtFloatMargins(s, g)
	s.set("-ivy-float-position", position)
	if c.pageScoped("page", g) {
		s.set("-ivy-float-scope", "page")
	}
	if g["wrap"] != "none" {
		s.set("-ivy-wrap-flow", odtWrapFlow(g))
	}
}

// odtFloatMargins sets the margins at the top and at the bottom of the
// style s of a frame that floats at a position, with the graphic
// properties g: fo:margin-top and fo:margin-bottom are the distances of
// the text above and below the frame.
func odtFloatMargins(s *odtCSS, g odtProps) {
	if v, ok := odtLength(g["margin-top"]); ok && v > 0 {
		s.set("margin-top", odtPt(min(v, 14400)))
	}
	if v, ok := odtLength(g["margin-bottom"]); ok && v > 0 {
		s.set("margin-bottom", odtPt(min(v, 14400)))
	}
}

// floatSide sets the side and the margins at the left and at the right of
// the style s of a frame or a shape of the width w that floats, anchored
// by anchor at svg:x x, with the graphic properties g. The frame floats to
// the side of the column where its center is, and its margin gives its
// place, so that the text can go on both sides of it (D63). A frame with
// the wrap none has a margin to the other side of its containing block,
// so that no line fits beside it.
func (c *odtConverter) floatSide(s *odtCSS, anchor string, g odtProps, x, w float64) {
	none := g["wrap"] == "none"
	if left, width, ok := c.floatLeft(anchor, g, x, w); ok {
		switch {
		case none:
			s.set("float", "left")
			s.set("margin-left", odtPt(left))
			s.set("margin-right", odtPt(min(max(width-left-w, 0), 14400)))
		case left+w/2 > width/2:
			s.set("float", "right")
			if v := width - left - w; v != 0 {
				s.set("margin-right", odtPt(v))
			}
		default:
			s.set("float", "left")
			if left != 0 {
				s.set("margin-left", odtPt(left))
			}
		}
		return
	}
	// Without the width of the column, the margin is a percentage of the
	// width of the containing block, pct, plus a length, pt.
	side := "left"
	var pct, pt float64
	if sd, m, ok := c.floatEdge(anchor, g, x); ok {
		side, pt = sd, m
	} else if m, ok := c.floatCenter(anchor, g, w); ok {
		pct, pt = 50, m
	} else if g["horizontal-pos"] == "right" || g["wrap"] == "left" {
		side = "right"
	}
	s.set("float", side)
	if pct != 0 || pt != 0 {
		s.set("margin-"+side, odtCalc(pct, pt))
	}
	if none {
		other := "right"
		if side == "right" {
			other = "left"
		}
		s.set("margin-"+other, odtCalc(100-pct, -pt-w))
	}
}

// odtCalc returns the CSS of pct percent plus pt points.
func odtCalc(pct, pt float64) string {
	switch {
	case pct == 0:
		return odtPt(pt)
	case pt == 0:
		return odtNum(pct) + "%"
	case pt < 0:
		return "calc(" + odtNum(pct) + "% - " + odtPt(-pt) + ")"
	}
	return "calc(" + odtNum(pct) + "% + " + odtPt(pt) + ")"
}

// floatCenter returns the margin at the left of a frame or a shape of the
// width w at the center of an area of its paragraph, with the graphic
// properties g, when the converter does not know the width of the column.
// See floatLeft. The margin is 50% of the width of the content of the
// paragraph plus the returned length. ok is false for a frame at another
// place, in another area, or anchored to the page.
func (c *odtConverter) floatCenter(anchor string, g odtProps, w float64) (pt float64, ok bool) {
	if anchor == "page" || g["horizontal-pos"] != "center" {
		return 0, false
	}
	// The widths of the area of style:horizontal-rel outside the content
	// of the paragraph, at the left and at the right.
	var areaLeft, areaRight float64
	switch g["horizontal-rel"] {
	case "paragraph-content", "char":
	case "paragraph", "":
		areaLeft, areaRight = c.paraLeft, c.paraRight
	default:
		return 0, false
	}
	marginLeft, _ := odtLength(g["margin-left"])
	marginRight, _ := odtLength(g["margin-right"])
	marginLeft, marginRight = min(max(marginLeft, 0), 14400), min(max(marginRight, 0), 14400)
	return min(max((areaRight-areaLeft+marginLeft-marginRight-w)/2, -14400), 14400), true
}

// floatCarrier reports whether a frame anchored to the page number page
// that stays an absolute box can wait for its page. The layout places
// only a float on a later page (D60), so a float of no size carries the
// absolute box there. It can when the frame is in the flow of the page:
// not in a table cell, a frame, a header, a footer or a section with
// columns.
func (c *odtConverter) floatCarrier(page int) bool {
	_, _, ok := c.floatLeft("page", odtProps{}, 0, 0)
	return ok && c.columns == 0 && page > 1
}

// leavesCell reports whether the frame or the shape n, anchored by anchor
// in a table cell, with the graphic properties g, leaves the layout of
// its cell: style:flow-with-text is false, and its style:wrap is none or
// run-through, or it has none. LibreOffice does not make the cell higher
// for such a frame, and the frame can pass the bottom of the cell
// (libreoffice/odt/tdf116830.odt and tdf116501.odt).
func (c *odtConverter) leavesCell(n roxmltree.Node, anchor string, g odtProps) bool {
	if c.cells == 0 || anchor != "paragraph" && anchor != "char" || g["flow-with-text"] != "false" {
		return false
	}
	switch c.st.props("graphic", c.styleName(n))["wrap"] {
	case "", "none", "run-through":
		return true
	}
	return false
}

// charTop returns the top of a frame anchored to a character at the start
// of its paragraph, with the graphic properties g and at svg:y y from the
// character, from the top of the paragraph, and true. LibreOffice measures
// the svg:y of style:vertical-pos from-top and style:vertical-rel char up
// from the baseline of the line, so the frame of
// libreoffice/odt/page-remove-fly-table.odt at 0.66 cm is above its
// paragraph. It reports false for another frame, or for a font whose
// ascent the converter does not know (odtFontMetrics).
func (c *odtConverter) charTop(anchor string, g odtProps, y float64) (float64, bool) {
	if anchor != "char" || g["vertical-pos"] != "from-top" || g["vertical-rel"] != "char" ||
		c.w != c.paraW || c.w.Len() != c.paraMark {
		return 0, false
	}
	family, _ := c.st.font(c.paraLine)
	m, ok := odtFontMetrics[strings.ToLower(family)]
	size := odtFontSize(c.paraLine)
	if !ok || size <= 0 || size >= 1638 {
		return 0, false
	}
	// LibreOffice rounds the ascent to twips, see odtLineRatio.
	ascent := math.Round(m[0]/2048*size*20) / 20
	return min(max(ascent-y, -14400), 14400), true
}

// belowTop reports whether a frame or a shape anchored by anchor, with the
// graphic properties g, is at svg:y y below the top of its paragraph or of
// the content of its paragraph.
func (c *odtConverter) belowTop(anchor string, g odtProps, y float64) bool {
	if anchor != "paragraph" && anchor != "char" || g["vertical-pos"] != "from-top" || y <= 0 {
		return false
	}
	rel := g["vertical-rel"]
	return rel == "paragraph" || rel == "paragraph-content"
}

// place writes the box of a frame or a shape n, of the width w, at the
// position (x, y) from its anchor, with the graphic properties g. content
// writes what the box holds.
func (c *odtConverter) place(n roxmltree.Node, x, y, w float64, g odtProps, content func()) {
	anchor := odtAttr(n, "anchor-type")
	var s odtCSS
	inline := anchor == "as-char"
	// LibreOffice puts a frame anchored to the page on the page of
	// text:anchor-page-number, and not on the page where its element is
	// in the text.
	page := 1
	if v, err := strconv.Atoi(odtAttr(n, "anchor-page-number")); err == nil && v > 1 && anchor == "page" {
		page = min(v, 1000)
	}
	if pl := c.layout; anchor == "page" && pl != nil && pl.mirrored && page%2 == 0 {
		// A left page of a mirrored page layout swaps the margins at the
		// left and at the right, and LibreOffice places the frame from the
		// margins of that page.
		left := *pl
		left.left, left.right = pl.right, pl.left
		c.layout = &left
		defer func() { c.layout = pl }()
	}
	position := ""
	if anchor == "page" && g["wrap"] != "run-through" {
		position = c.pageFloatPosition(g, y)
	}
	// carrier is set for a frame anchored to a later page with the wrap
	// run-through. See floatCarrier.
	carrier := false
	onPage := !inline && anchor != "page" && anchor != "frame" && g["wrap"] == "run-through" && c.pagePlace(&s, n, g, x, y, w)
	switch {
	case inline:
	case position != "":
		c.pageFloat(&s, g, x, w, position)
		// LibreOffice adds blank pages when the text ends before the page
		// of the frame.
		if page > 1 {
			s.set("-ivy-float-page", strconv.Itoa(page))
		}
	case onPage:
	case c.part && anchor != "page" && anchor != "frame" && g["wrap"] != "run-through" && c.cells == 0 && c.nested == 1:
		// LibreOffice 26.8 wraps no text around a frame in a header or a
		// footer. The frame covers the text, at its place from its
		// paragraph (odf/testdata/float-center.odt). The content of the
		// header is as wide as the page area, see headerFooter.
		s.set("position", "absolute")
		if y != 0 {
			s.set("margin-top", odtPt(y))
		}
		c.part, c.nested = false, 0
		if left, _, ok := c.floatLeft(anchor, g, x, w); ok {
			x = left
		}
		c.part, c.nested = true, 1
		s.set("margin-left", odtPt(x))
	case anchor == "page" || anchor == "frame" || g["wrap"] == "run-through" || c.leavesCell(n, anchor, g):
		s.set("position", "absolute")
		if anchor == "page" && c.layout != nil {
			x -= c.layout.left
			y -= c.pageTop
			s.set("top", odtPt(y))
			carrier = c.floatCarrier(page)
		} else if y != 0 {
			s.set("margin-top", odtPt(y))
		}
		if anchor != "page" && anchor != "frame" && g["wrap"] != "run-through" {
			// A frame that leaves its cell is at svg:x from its
			// paragraph, where the box would be. LibreOffice centers it
			// or puts it at the right in the paragraph area
			// (libreoffice/odt/tdf116501.odt).
			if rel := g["horizontal-rel"]; c.area.holds(c) && (rel == "paragraph" || rel == "paragraph-content") {
				room := c.area.inner - c.paraLeft - c.paraRight
				switch g["horizontal-pos"] {
				case "center":
					x = (room - w) / 2
				case "right":
					x = room - w
				}
			}
			s.set("margin-left", odtPt(x))
		} else {
			s.set("left", odtPt(x))
		}
	case g["wrap"] == "none" && c.belowTop(anchor, g, y):
		// LibreOffice puts a frame with the wrap none below the top of
		// its paragraph at its svg:y, with the lines of the paragraph that
		// fit above it, and the other lines below it.
		c.floatSide(&s, anchor, g, x, w)
		top := y
		if g["vertical-rel"] == "paragraph" {
			// The paragraph area holds the spacing above the paragraph,
			// and the position of the layout is from below that spacing.
			top -= c.paraTop
		}
		s.set("-ivy-float-position", "block "+odtPt(min(max(top, -14400), 14400)))
		odtFloatMargins(&s, g)
	case g["wrap"] == "none":
		s.set("display", "block")
		// LibreOffice puts a frame at the top of its paragraph at the top
		// of the spacing above the paragraph, and the text of the
		// paragraph starts below the frame. So a frame at the start of
		// the paragraph moves up into that spacing.
		if anchor == "paragraph" && g["vertical-pos"] == "top" && g["vertical-rel"] == "paragraph" &&
			c.w == c.paraW && c.w.Len() == c.paraMark && c.paraTop > 0 {
			s.set("margin-top", odtPt(-c.paraTop))
		}
		if top, ok := c.charTop(anchor, g, y); ok {
			s.set("margin-top", odtPt(top))
		}
		switch g["horizontal-pos"] {
		case "center":
			s.set("margin-left", "auto")
			s.set("margin-right", "auto")
		case "right":
			s.set("margin-left", "auto")
		default:
			if x > 0 {
				s.set("margin-left", odtPt(x))
			}
		}
	default:
		c.floatSide(&s, anchor, g, x, w)
		if p := odtFloatPosition(g, y); p != "" {
			s.set("-ivy-float-position", p)
			if c.pageScoped(anchor, g) {
				s.set("-ivy-float-scope", "page")
			}
			// LibreOffice moves a frame that pushes its paragraph to the
			// next page to that page with it (tdf148897.odt, D88).
			s.set("-ivy-float-follow", "anchor")
		} else if c.belowTop(anchor, g, y) {
			// As with the wrap none, LibreOffice puts a frame below the
			// top of its paragraph at its svg:y, and the lines of the
			// paragraph above it stay in place (tdf148897.odt).
			top := y
			if g["vertical-rel"] == "paragraph" {
				top -= c.paraTop
			}
			s.set("-ivy-float-position", "block "+odtPt(min(max(top, -14400), 14400)))
		}
		s.set("-ivy-wrap-flow", odtWrapFlow(g))
	}
	if carrier {
		// The box of the layout that waits for the page is a float of no
		// size at the top left corner of the page area, which holds the
		// absolute box of the frame.
		c.w.WriteString(`<span style="float: left; width: 0; height: 0; -ivy-float-position: margin 0pt; -ivy-float-page: ` +
			strconv.Itoa(page) + `">`)
	}
	if !inline {
		// The first line of the box of the frame holds its content, and
		// CSS gives that line the inherited text-indent of the paragraph.
		// LibreOffice does not indent the content of a frame.
		s.set("text-indent", "0")
		if w > 0 || !odtAutoWidth(n) {
			s.set("width", odtPt(w))
		}
	}
	if inline {
		c.w.WriteString(`<span>`)
	} else {
		c.w.WriteString(`<span style="` + odtAttrText(s.String()) + `">`)
	}
	// In LibreOffice, a line that holds an object and no text has no
	// descent. The line is as tall as the object, and a multiple line
	// spacing adds its extra space below the object. So the object of a
	// paragraph without text goes at the top of its line, and its margin
	// holds that extra space.
	c.alone = ""
	if inline && c.aloneOK && odtAlone(n) {
		c.alone = "vertical-align: top; margin-bottom: " + odtPt(c.aloneBottom) + "; "
	}
	// LibreOffice keeps a line of a fixed height at that height when a
	// picture as a character is taller. The bottom of the picture stays
	// at the baseline, and the picture goes up over the lines above it.
	c.raise = inline && c.lineFixed
	content()
	c.alone, c.raise = "", false
	c.w.WriteString("</span>")
	if carrier {
		c.w.WriteString("</span>")
	}
	c.space = false
}

// pagePlace sets the style s of the frame or the shape n of the width w, at
// svg:x x and svg:y y, with the graphic properties g, to an absolute place
// on the page, and reports whether it did. LibreOffice places a frame with
// the wrap run-through and a style:vertical-rel of the page or of the page
// area there, whatever the place of its paragraph, as the picture behind
// the text of libreoffice/odt/tdf152106.odt. The containing block of the
// box is the page area. The style:horizontal-rel is the page, the page
// area or the paragraph, whose left edge the converter takes as the edge
// of the page area. It does not place a frame of a header or a footer.
func (c *odtConverter) pagePlace(s *odtCSS, n roxmltree.Node, g odtProps, x, y, w float64) bool {
	pl := c.layout
	if pl == nil || c.part || c.nested > 0 {
		return false
	}
	h, _ := odtLength(odtAttr(n, "height"))
	h = min(max(h, 0), 14400)
	// the top and the height of the area of style:vertical-rel, from the
	// top of the page area
	var top, height float64
	switch g["vertical-rel"] {
	case "page":
		top, height = -c.pageTop, pl.height
	case "page-content":
		top, height = 0, pl.height-c.pageTop-pl.bottom
	default:
		return false
	}
	switch g["vertical-pos"] {
	case "top":
	case "middle":
		top += (height - h) / 2
	case "bottom":
		top += height - h
	default:
		top += y
	}
	var left, width float64
	switch g["horizontal-rel"] {
	case "page":
		left, width = -pl.left, pl.width
	case "page-content", "paragraph", "":
		left, width = 0, pl.width-pl.left-pl.right
	default:
		return false
	}
	switch g["horizontal-pos"] {
	case "left":
	case "center":
		left += (width - w) / 2
	case "right":
		left += width - w
	default:
		left += x
	}
	s.set("position", "absolute")
	s.set("top", odtPt(min(max(top, -14400), 14400)))
	s.set("left", odtPt(min(max(left, -14400), 14400)))
	if g["run-through"] == "background" {
		s.set("z-index", "-1")
	}
	return true
}

// odtAloneElements are the elements of a paragraph that show nothing.
var odtAloneElements = map[string]bool{
	"bookmark": true, "bookmark-start": true, "bookmark-end": true, "soft-page-break": true,
	"reference-mark": true, "reference-mark-start": true, "reference-mark-end": true,
}

// odtAlone reports whether the object n is alone in its paragraph: the
// paragraph holds no text and no other object.
func odtAlone(n roxmltree.Node) bool {
	parent, ok := n.Parent()
	if !ok || !parent.IsElement() || parent.TagName().Name() != "p" && parent.TagName().Name() != "h" {
		return false
	}
	for e := range parent.Children() {
		switch {
		case e == n:
		case e.IsText():
			if t, _ := e.Text(); strings.TrimSpace(t) != "" {
				return false
			}
		case e.IsElement() && !odtAloneElements[e.TagName().Name()]:
			return false
		}
	}
	return true
}

// takeAlone returns the style of an object alone in its paragraph, once,
// or "". See place.
func (c *odtConverter) takeAlone() string {
	s := c.alone
	c.alone = ""
	return s
}

// takeRaise returns the style of a picture as a character of the height h
// in a line of a fixed height, once, or "". The negative margin takes the
// height of the picture out of the line, so that the line keeps its
// height. See place.
func (c *odtConverter) takeRaise(h float64) string {
	if !c.raise {
		return ""
	}
	c.raise = false
	return "margin-top: " + odtPt(-h) + "; "
}

// odtShapes holds the local names of the shapes of the namespace draw that
// a text draws with odf/internal/drawpage.
var odtShapes = map[string]bool{
	"rect": true, "ellipse": true, "circle": true, "custom-shape": true, "polygon": true, "polyline": true,
	"path": true, "regular-polygon": true, "line": true, "connector": true, "g": true, "caption": true,
	"measure": true,
}

// odtNSDraw is the namespace of the drawings of OpenDocument.
const odtNSDraw = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"

// odtIsShape reports whether n is a shape that the conversion draws.
func odtIsShape(n roxmltree.Node) bool {
	uri, _ := n.TagName().Namespace()
	return uri == odtNSDraw && odtShapes[n.TagName().Name()]
}

// shape converts a shape of the namespace draw, such as draw:rect or a
// group draw:g, into an object of the layout that odf/internal/drawpage
// draws. The text of a shape that holds a frame or a table, such as a
// picture with its caption, goes through the layout over the shape, since
// drawpage draws only the paragraphs of a text.
func (c *odtConverter) shape(n roxmltree.Node) {
	c.objects++
	if c.objects > c.lim.MaxObjects {
		c.log.Warn("odf: too many objects, shape left out", "element", n.TagName().Name())
		return
	}
	over := odtRichText(n)
	sh, ok := c.drawShapes().Shape(c.ctx, n, !over)
	if !ok {
		return
	}
	id := "shape" + strconv.Itoa(len(c.charts)+1)
	c.charts[id] = sh
	g := c.graphic(n)
	src := odtAttrText(layout.ObjectURL(id))
	inline := odtAttr(n, "anchor-type") == "as-char"
	c.place(n, sh.X, sh.Y, sh.W, g, func() {
		var s odtCSS
		if !inline && !over {
			// a box apart from the line has no baseline
			s.set("display", "block")
		}
		if over {
			s.set("position", "absolute")
			s.set("left", "0")
			s.set("top", "0")
		}
		alone := c.takeAlone()
		s.set("width", odtPt(sh.W))
		s.set("height", odtPt(sh.H))
		if !over {
			c.w.WriteString(`<img src="` + src + `" alt="" style="` + alone + c.takeRaise(sh.H) + s.String() + `"/>`)
			return
		}
		img := `<img src="` + src + `" alt="" style="` + s.String() + `"/>`
		var box odtCSS
		box.set("display", "inline-block")
		box.set("position", "relative")
		box.set("vertical-align", "top")
		if alone != "" {
			box.set("margin-bottom", odtPt(c.aloneBottom))
		}
		box.set("width", odtPt(sh.W))
		box.set("min-height", odtPt(sh.H))
		c.w.WriteString(`<span style="` + odtAttrText(box.String()) + `">` + img)
		// The text is a positioned box, which draws over the shape.
		var text odtCSS
		text.set("display", "block")
		text.set("position", "relative")
		text.set("box-sizing", "border-box")
		text.set("width", odtPt(sh.W))
		all, _ := odtLength(g["padding"])
		pad := (sh.W - odtShapeWidth(n)) / 2
		for _, side := range [...]string{"top", "right", "bottom", "left"} {
			v, ok := odtLength(g["padding-"+side])
			if !ok {
				v = all
			}
			text.set("padding-"+side, odtPt(max(v, 0)+pad))
		}
		c.w.WriteString(`<span style="` + odtAttrText(text.String()) + `">`)
		list, last := c.list, c.lastBottom
		c.list = nil
		c.nested++
		c.lastBottom = 0
		c.blocks(n)
		c.dropLastBottom()
		c.nested--
		c.list, c.lastBottom = list, last
		c.w.WriteString("</span></span>")
	})
}

// dropLastBottom leaves out the spacing below the last paragraph or table
// of a frame, as LibreOffice does: an empty block with the negative margin
// collapses with the margin below that paragraph.
func (c *odtConverter) dropLastBottom() {
	if c.lastBottom > 0 {
		c.w.WriteString(`<div style="margin-top: ` + odtPt(-c.lastBottom) + `"></div>`)
	}
}

// odtShapeWidth returns svg:width of the shape n, or 0.
func odtShapeWidth(n roxmltree.Node) float64 {
	w, _ := odtLength(odtAttr(n, "width"))
	return max(w, 0)
}

// odtRichText reports whether the text of the shape n holds a frame or a
// table, which the drawing of its text does not show. A group has no text
// of its own.
func odtRichText(n roxmltree.Node) bool {
	if n.TagName().Name() == "g" {
		return false
	}
	for d := range n.Descendants() {
		if !d.IsElement() {
			continue
		}
		switch d.TagName().Name() {
		case "frame", "table":
			return true
		}
	}
	return false
}

// frameContent writes the content of a frame of w by h points: its first
// image, text box or chart that the conversion reads.
func (c *odtConverter) frameContent(n roxmltree.Node, w, h float64, g odtProps) {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "image":
			src, ok := "", false
			if href := odtAttr(e, "href"); href != "" {
				src, ok = c.file(href)
			} else if data, has := odtChild(e, "binary-data"); has {
				src, ok = c.binaryFile(data)
			}
			if !ok {
				continue
			}
			// A picture apart from the lines is a block, so that its box
			// does not hold the descent of a line.
			style := c.takeAlone() + c.takeRaise(h)
			if odtAttr(n, "anchor-type") != "as-char" {
				style = "display: block; "
			}
			if px, ok := c.pixels[src]; ok && px.X > 0 && px.Y > 0 && float64(px.X)*3 < w && float64(px.Y)*3 < h {
				// LibreOffice enlarges a small picture without smoothing,
				// so its pixels are squares in its PDF file. The picture
				// of 19 by 19 pixels of libreoffice/odt/tdf148897.odt
				// takes 5.5 inches. A picture here has less than 24 pixels
				// to the inch.
				style += "image-rendering: pixelated; "
			}
			c.w.WriteString(`<img src="` + odtAttrText(src) + `" alt="" style="` + style + `width: ` + odtPt(w) + `; height: ` + odtPt(h) + `"/>`)
			return
		case "text-box":
			var s odtCSS
			s.set("display", "inline-block")
			s.set("vertical-align", "top")
			if c.takeAlone() != "" {
				s.set("margin-bottom", odtPt(c.aloneBottom))
			}
			s.set("box-sizing", "border-box")
			if w > 0 {
				s.set("width", odtPt(w))
			} else if v, ok := odtLength(odtAttr(e, "min-width")); ok && v > 0 {
				s.set("min-width", odtPt(min(v, 14400)))
			}
			if odtFixedBox(n, e) && h > 0 {
				// LibreOffice does not show the text of a frame of a
				// fixed height that is below the frame
				// (libreoffice/odt/tdf123898.odt)
				s.set("height", odtPt(h))
				s.set("overflow", "hidden")
			} else {
				s.set("min-height", odtPt(h))
			}
			if odtAttr(n, "anchor-type") == "as-char" {
				// The paragraphs of the frame do not take the indent of
				// the paragraph of the frame. See place.
				s.set("text-indent", "0")
				if l := c.st.lineNumbers; l != nil && l.frames {
					// LibreOffice numbers the lines of the frame from 1
					s.set("-ivy-line-numbers", l.value(1, false)+" own")
				}
			}
			fill := odtFrameFill(g)
			odtBox(&s, fill)
			c.frameGradient(&s, n, w, h, g)
			c.w.WriteString(`<span style="` + odtAttrText(s.String()) + `">`)
			// The automatic color of the text of the frame takes the
			// background of the frame.
			defer func(back string) { c.back = back }(c.back)
			if v := odtColor(fill["background-color"]); v != "" {
				c.back = v
			}
			list, last := c.list, c.lastBottom
			c.list = nil
			c.nested++
			c.lastBottom = 0
			c.blocks(e)
			c.dropLastBottom()
			c.nested--
			c.list, c.lastBottom = list, last
			c.w.WriteString("</span>")
			return
		case "object", "object-ole":
			if c.formula(odtAttr(e, "href")) || c.chart(odtAttr(e, "href"), w, h) {
				return
			}
		}
	}
}

// odtAutoWidth reports whether the frame n is a text box without a width,
// whose width LibreOffice makes grow with its text, up to the width of
// its area. The box then shrinks to fit its text, as a float of CSS of the
// width auto does (libreoffice/odt/tdf135035.odt).
func odtAutoWidth(n roxmltree.Node) bool {
	_, ok := odtChild(n, "text-box")
	return ok && n.TagName().Name() == "frame"
}

// odtFixedBox reports whether the text box box of the frame n has a fixed
// height: neither has fo:min-height, so the frame does not grow with its
// text. A text box that goes on in the next frame of its chain,
// draw:chain-next-name, is not fixed, since its text does not flow into
// that frame here.
func odtFixedBox(n, box roxmltree.Node) bool {
	return odtAttr(n, "min-height") == "" && odtAttr(box, "min-height") == "" && odtAttr(box, "chain-next-name") == ""
}

// drawShapes returns the shapes of the text, which draw the shapes and
// the gradients of the frames.
func (c *odtConverter) drawShapes() *drawpage.Shapes {
	if c.shapes == nil {
		cfg := c.d.cfg
		cfg.Limits = c.lim
		c.shapes = drawpage.NewShapes(drawpage.Options{Config: cfg, Read: c.d.readEntry}, c.content, c.styles)
	}
	return c.shapes
}

// frameGradient sets the background of the style s of the text box of the
// frame n, of w by h points, with the graphic properties g, to the
// gradient of its draw:fill. The layout draws the gradient as an object,
// stretched over the box, which can grow with its text. It does nothing
// for another fill.
func (c *odtConverter) frameGradient(s *odtCSS, n roxmltree.Node, w, h float64, g odtProps) {
	if g["fill"] != "gradient" || c.objects >= c.lim.MaxObjects {
		return
	}
	// A frame without a height grows with its text. The object stretches
	// to the box, so its own height only sets the shape of the gradient.
	sh, ok := c.drawShapes().Gradient(c.ctx, n, w, max(h, 1))
	if !ok {
		return
	}
	c.objects++
	id := "fill" + strconv.Itoa(len(c.charts)+1)
	c.charts[id] = sh
	s.set("background-image", `url("`+layout.ObjectURL(id)+`")`)
	s.set("background-size", "100% 100%")
	s.set("background-repeat", "no-repeat")
}

// odtFrameFill returns the graphic properties g of a frame with the
// background of its draw:fill. LibreOffice writes the background of a
// frame as draw:fill solid with draw:fill-color, and it draws no
// background for draw:fill none. The other fills keep
// fo:background-color.
func odtFrameFill(g odtProps) odtProps {
	switch g["fill"] {
	case "solid":
		if v := odtColor(g["fill-color"]); v != "" {
			return g.over(odtProps{"background-color": v})
		}
	case "none":
		return g.over(odtProps{"background-color": "transparent"})
	}
	return g
}

// chart writes the embedded object href of w by h points as an object of
// the layout that internal/chart draws, if it is a chart. It returns false
// for another object, whose replacement image comes next in the frame.
func (c *odtConverter) chart(href string, w, h float64) bool {
	name := path.Clean(strings.TrimPrefix(href, "./"))
	if name == "." || strings.HasPrefix(name, "..") || strings.Contains(href, "://") {
		return false
	}
	buf, err := c.d.readEntry(c.ctx, name+"/content.xml")
	if err != nil {
		return false
	}
	c.objects++
	if c.objects > c.lim.MaxObjects {
		return false
	}
	ch, err := chart.ParseODF(buf, chart.Options{Config: c.d.cfg, Fonts: fontdb.Of(c.d.cfg), Width: w, Height: h})
	if err != nil {
		c.log.Debug("odf: object that is not a chart", "object", name, "err", err)
		return false
	}
	id := "chart" + strconv.Itoa(len(c.charts)+1)
	c.charts[id] = ch
	c.w.WriteString(`<img src="` + odtAttrText(layout.ObjectURL(id)) + `" alt="" style="width: ` + odtPt(w) + `; height: ` + odtPt(h) + `"/>`)
	return true
}
