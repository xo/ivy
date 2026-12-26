package docx

import (
	"math"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/ooxml"
)

// section is a section of a document, from its w:sectPr: the page, the
// columns and the references to the headers and the footers.
type section struct {
	// width, height and the margins are in points.
	width, height                                    float64
	top, right, bottom, left, header, footer, gutter float64
	cols                                             int
	colSpace                                         float64
	// bidi is set when the columns of the section run from right to left,
	// from w:bidi.
	bidi bool
	// linePitch is the pitch of the lines of the grid of the document in
	// points, from a w:docGrid of the type lines, or 0 without a grid of
	// lines.
	linePitch float64
	// typ is the type of the break that starts the section: nextPage,
	// continuous, evenPage, oddPage or nextColumn.
	typ     string
	titlePg bool
	// pageRestart is set when the numbers of the pages start again at
	// pageStart in the section, from w:pgNumType. pageFormat is the CSS
	// counter style of the numbers, such as lower-roman, or "" for
	// decimal.
	pageRestart bool
	pageStart   int
	pageFormat  string
	// refs maps "header.default", "footer.first" and the like to the id of
	// the relationship of the part.
	refs map[string]string
	// name is the name of the page of the section in the style sheet.
	name string
	// page is the section whose page the section has: the section itself,
	// or the section before a continuous section.
	page *section
	// running maps "header.default" and the like to the name of the running
	// element that the section shows.
	running map[string]string
	// borders are the borders of the pages, from w:pgBorders: top, right,
	// bottom and left, as "val sz color space", or "".
	borders [4]string
	// bordersFrom is "page" when the space of a border of the page is from
	// the edge of the page, and "text" from the text. bordersOn is
	// "allPages", "firstPage" or "notFirstPage".
	bordersFrom, bordersOn string
	// bordersShadow is set when the right or the bottom border of the
	// pages has a shadow.
	bordersShadow bool
	// bordersName is the name of the running element of the borders, or "".
	bordersName string
	// lineNumbers is the value of -ivy-line-numbers of the section, from
	// w:lnNumType, or "" when its lines have no numbers.
	lineNumbers string
	// pageAlign is the value of -ivy-page-align of the pages of the
	// section, from w:vAlign, or "" for the top (D82).
	pageAlign string
}

// parseSection reads a w:sectPr element. A missing value takes the value
// of defaultSection. paper is the paper of the program.
func parseSection(n roxmltree.Node, paper ivy.Paper) *section {
	s := defaultSection(paper)
	twips := func(e roxmltree.Node, name string, def float64) float64 {
		v := number(ooxml.Attr(e, name), math.NaN())
		if v != v {
			return def
		}
		return math.Abs(v) / 20
	}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		switch c.TagName().Name() {
		case "pgSz":
			s.width = twips(c, "w", s.width)
			s.height = twips(c, "h", s.height)
			if ooxml.Attr(c, "orient") == "landscape" && s.width < s.height {
				s.width, s.height = s.height, s.width
			}
		case "pgMar":
			s.top = twips(c, "top", s.top)
			s.right = twips(c, "right", s.right)
			s.bottom = twips(c, "bottom", s.bottom)
			s.left = twips(c, "left", s.left)
			s.header = twips(c, "header", s.header)
			s.footer = twips(c, "footer", s.footer)
			s.gutter = twips(c, "gutter", 0)
		case "cols":
			if v, err := strconv.Atoi(ooxml.Attr(c, "num")); err == nil && v > 1 {
				s.cols = min(v, 16)
			}
			s.colSpace = twips(c, "space", s.colSpace)
			if v := ooxml.Attr(c, "equalWidth"); v == "0" || v == "false" || v == "off" {
				// Columns of their own widths have their own spaces
				// after them, and Word does not use the space of
				// w:cols. The columns of the layout have the same
				// widths, so the gap is the mean of the spaces between
				// the columns, as on page 4 of
				// libreoffice/docx/tdf123163-1.docx.
				var spaces []float64
				for col := range c.Children() {
					if col.IsElement() && col.TagName().Name() == "col" && len(spaces) < 16 {
						spaces = append(spaces, twips(col, "space", 0))
					}
				}
				if len(spaces) > 1 {
					sum := 0.0
					for _, v := range spaces[:len(spaces)-1] {
						sum += v
					}
					s.colSpace = sum / float64(len(spaces)-1)
				}
			}
		case "type":
			s.typ = ooxml.Attr(c, "val")
		case "bidi":
			s.bidi = on(ooxml.Attr(c, "val"))
		case "docGrid":
			switch ooxml.Attr(c, "type") {
			case "lines", "linesAndChars", "snapToChars":
				if v := number(ooxml.Attr(c, "linePitch"), 0) / 20; v >= 1 && v <= 1584 {
					s.linePitch = v
				}
			}
		case "lnNumType":
			s.lineNumbers = lineNumbers(c)
		case "vAlign":
			s.pageAlign = pageAligns[ooxml.Attr(c, "val")]
		case "pgNumType":
			if v, err := strconv.Atoi(ooxml.Attr(c, "start")); err == nil && v >= 0 {
				s.pageRestart, s.pageStart = true, min(v, 1<<20)
			}
			s.pageFormat = pageFormats[ooxml.Attr(c, "fmt")]
		case "titlePg":
			v := ooxml.Attr(c, "val")
			s.titlePg = v == "" || v == "1" || v == "true" || v == "on"
		case "pgBorders":
			s.bordersFrom = ooxml.Attr(c, "offsetFrom")
			s.bordersOn = ooxml.Attr(c, "display")
			p := props{}
			borders(p, "pg.", c)
			for i, side := range [...]string{"top", "right", "bottom", "left"} {
				s.borders[i] = p["pg."+side]
			}
			for e := range c.Children() {
				if e.IsElement() && (e.TagName().Name() == "right" || e.TagName().Name() == "bottom") {
					switch ooxml.Attr(e, "shadow") {
					case "1", "true", "on":
						s.bordersShadow = true
					}
				}
			}
		case "headerReference", "footerReference":
			kind := strings.TrimSuffix(c.TagName().Name(), "Reference")
			typ := ooxml.Attr(c, "type")
			if typ == "" {
				typ = "default"
			}
			s.refs[kind+"."+typ] = ooxml.Attr(c, "id")
		}
	}
	// A page smaller than 1 inch or larger than 200 inches is damaged.
	s.width = min(max(s.width, 72), 14400)
	s.height = min(max(s.height, 72), 14400)
	return s
}

// pageAligns maps the values of w:vAlign of a section (ECMA-376 Part 1,
// 17.6.23) to the values of -ivy-page-align. The value "both" spreads the
// paragraphs between the top and the bottom margins.
var pageAligns = map[string]string{
	"center": "center",
	"both":   "justify",
	"bottom": "bottom",
}

// lineNumbers returns the value of -ivy-line-numbers of a w:lnNumType
// element, or "" when the lines have no numbers (ECMA-376 Part 1,
// 17.6.8). w:countBy is the step, and the lines have no numbers without
// it, as in LibreOffice. w:distance is the distance of the numbers from
// the text, 0.25 inch by default as in Word. w:start is the first number
// minus 1, as lnnMin of Word 97, and w:restart is newPage by default.
func lineNumbers(n roxmltree.Node) string {
	step := int(number(ooxml.Attr(n, "countBy"), 0))
	if step <= 0 || step > 100 {
		return ""
	}
	distance := number(ooxml.Attr(n, "distance"), 0) / 20
	if distance <= 0 || distance > 1584 {
		distance = 18
	}
	first := int(min(max(number(ooxml.Attr(n, "start"), 0), 0), 32766)) + 1
	restart := "page"
	switch ooxml.Attr(n, "restart") {
	case "newSection":
		restart = "section"
	case "continuous":
		restart = "continuous"
	}
	return pt(distance) + " " + strconv.Itoa(step) + " " + strconv.Itoa(first) + " " + restart
}

// defaultSection returns the section of a document without w:sectPr.
// ECMA-376 Part 1, 17.6.13, gives no size to a page without w:pgSz, or
// without its attributes w and h. Word takes US Letter in portrait, with
// margins of 1 inch. The paper of the program replaces US Letter, and the
// margins stay (D32).
func defaultSection(paper ivy.Paper) *section {
	s := &section{
		width: 612, height: 792, top: 72, right: 72, bottom: 72, left: 72,
		header: 36, footer: 36, cols: 1, colSpace: 36, typ: "nextPage",
		refs: map[string]string{}, running: map[string]string{},
	}
	if paper.Width > 0 && paper.Height > 0 {
		s.width = min(max(float64(paper.Width), 72), 14400)
		s.height = min(max(float64(paper.Height), 72), 14400)
	}
	return s
}

// columnWidth returns the width in points of a column of the section s:
// the width of the page area without the gutter, less the space between
// the columns, shared by the columns.
func (s *section) columnWidth() float64 {
	w := s.width - s.left - s.right - s.gutter
	if s.cols > 1 {
		w = max(w-float64(s.cols-1)*s.colSpace, 0) / float64(s.cols)
	}
	return w
}

// convertBody converts w:body. Each w:sectPr of a paragraph ends a section, and the
// w:sectPr of the body is the last section.
func (c *converter) convertBody(body roxmltree.Node) {
	ends := map[roxmltree.NodeID]bool{}
	for n := range body.Children() {
		if !n.IsElement() {
			continue
		}
		switch n.TagName().Name() {
		case "p":
			if ppr, ok := child(n, "pPr"); ok {
				if sp, ok := child(ppr, "sectPr"); ok {
					c.sections = append(c.sections, parseSection(sp, c.d.cfg.Paper))
					ends[n.ID()] = true
				}
			}
		case "sectPr":
			c.sections = append(c.sections, parseSection(n, c.d.cfg.Paper))
		}
	}
	if len(c.sections) == 0 || len(ends) == len(c.sections) {
		c.sections = append(c.sections, defaultSection(c.d.cfg.Paper))
	}
	c.startSection(0)
	i := 0
	frame := ""
	var group []roxmltree.Node
	for n := range body.Children() {
		if c.check() != nil {
			return
		}
		if !n.IsElement() {
			continue
		}
		n, ok := c.nextBlock(n, nil, &group, 0, false)
		if !ok {
			continue
		}
		c.openFrame(n, nil, &frame)
		c.block(n, nil)
		if ends[n.ID()] && i+1 < len(c.sections) {
			if len(c.anchored) > 0 {
				c.writeAnchored()
			}
			c.closeFrame(&frame)
			c.w.WriteString("</div>")
			i++
			c.startSection(i)
		}
	}
	if len(c.anchored) > 0 {
		c.writeAnchored()
	}
	c.closeFrame(&frame)
	c.w.WriteString("</div>")
}

// startSection opens the element of section i, writes the rules of its
// page, and writes the running elements of its headers and its footers.
func (c *converter) startSection(i int) {
	s := c.sections[i]
	c.section = i
	var prev *section
	if i > 0 {
		prev = c.sections[i-1]
	}
	var style css
	switch {
	case prev != nil && s.typ == "continuous":
		// A continuous section stays on the page, with the page of the
		// section before. It names that page too, so that a page that it
		// starts has the size and the headers of the section before.
		s.name = prev.name
		s.page = prev.page
		style.set("page", s.name)
		// The pages that the section starts have its own top and bottom
		// margins and the distances of its headers and its footers, as
		// in Word (libreoffice/docx/mixed-orientation.docx).
		style.set("-ivy-later-page", "s"+strconv.Itoa(i+1))
		// Word gives the text of a continuous section its own left and
		// right margins, also on the page of the section before.
		if d := s.left + s.gutter - s.page.left - s.page.gutter; d != 0 {
			style.set("margin-left", pt(d))
		}
		if d := s.right - s.page.right; d != 0 {
			style.set("margin-right", pt(d))
		}
	default:
		s.name = "s" + strconv.Itoa(i+1)
		s.page = s
		style.set("page", s.name)
		switch s.typ {
		case "evenPage":
			style.set("break-before", "left")
		case "oddPage":
			style.set("break-before", "right")
		default:
			if prev != nil {
				style.set("break-before", "page")
			}
		}
	}
	if s.lineNumbers != "" {
		style.set("-ivy-line-numbers", s.lineNumbers)
		// The numbers have the font of the style LineNumber over the
		// default paragraph style. Each paragraph gives its own font.
		rpr := c.styles.rDefault
		if st := c.styles.get("", "paragraph"); st != nil {
			rpr = rpr.over(st.rpr)
		}
		if st := c.styles.get("LineNumber", "character"); st != nil {
			rpr = rpr.over(st.rpr)
		}
		for _, d := range c.inherited(rpr) {
			style.set(d.name, d.value)
		}
	}
	if s.cols > 1 {
		style.set("columns", strconv.Itoa(s.cols))
		style.set("column-gap", pt(s.colSpace))
		if i+1 >= len(c.sections) || c.sections[i+1].typ != "continuous" {
			// Word makes the columns of a section the same height only
			// before a section that continues on the same page. Else the
			// text fills each column to the bottom of the page.
			style.set("column-fill", "auto")
		}
	}
	class := "section"
	if s.cols > 1 && s.bidi {
		// The columns of a section of w:bidi run from right to left, and
		// its blocks keep their own direction
		// (libreoffice/docx/tdf135343-column-section-break-c15.docx).
		style.set("direction", "rtl")
		class += " rtl"
	}
	c.w.WriteString(`<div class="` + class + `"`)
	if style.b.Len() > 0 {
		c.w.WriteString(` style="`)
		escape(c.w, style.String(), true)
		c.w.WriteString(`"`)
	}
	c.w.WriteString(">")
	// The headers and the footers of a section that does not give its own
	// come from the section before.
	running := map[string]string{}
	if prev != nil {
		for k, v := range prev.running {
			running[k] = v
		}
	}
	for _, key := range hfKeys {
		id, ok := s.refs[key]
		if !ok {
			continue
		}
		if name, ok := c.headerFooter(id, key[:strings.IndexByte(key, '.')]); ok {
			running[key] = name
		} else {
			delete(running, key)
		}
	}
	s.running = running
	indent := ""
	if prev != nil && s.typ == "continuous" {
		// the headers and the footers of the pages that the section starts
		// have the left and the right margins of the section, see
		// laterPageRules
		if d := s.left + s.gutter - s.page.left - s.page.gutter; d > 0 {
			indent += "; margin-left: " + pt(d)
		}
		if d := s.right - s.page.right; d > 0 {
			indent += "; margin-right: " + pt(d)
		}
	}
	c.writeRunning(running, indent)
	if prev != nil && s.typ == "continuous" {
		// the section goes on with the page of the section before, and the
		// pages that it starts show its own headers and footers
		c.laterPageRules(s, "s"+strconv.Itoa(i+1))
		return
	}
	c.pageBorders(s)
	c.pageRules(s)
}

// laterPageRules writes the rules of the page name, of the pages that the
// continuous section s starts. Word gives such a page the top and the
// bottom margins of the section, and the distances of its headers and its
// footers. Its text keeps the left and the right margins of the section
// on the paper of the page of the section before, as in the Word 2024 PDF
// of a test file with a continuous section of other margins. The text of
// the section has those margins in the layout already, as the margins of
// its element over the page of the section before, so the page keeps the
// left and the right margins of that page, and the elements of its headers
// and its footers have the margins of the difference, see writeRunning.
func (c *converter) laterPageRules(s *section, name string) {
	page := *s
	page.name = name
	page.width, page.height = s.page.width, s.page.height
	page.left, page.right, page.gutter = s.page.left, s.page.right, s.page.gutter
	page.bordersName, page.bordersOn = s.page.bordersName, s.page.bordersOn
	page.titlePg, page.pageRestart = false, false
	c.pageRules(&page)
}

// hfKeys are the keys of the headers and the footers of a section.
var hfKeys = [...]string{
	"header.default", "header.first", "header.even",
	"footer.default", "footer.first", "footer.even",
}

// hfSlot returns the name of the running element of the header or the
// footer of the key, such as "header-default" for "header.default".
func hfSlot(key string) string {
	return strings.Replace(key, ".", "-", 1)
}

// writeRunning writes the running elements of the headers and the footers
// of a section, from running, under the name of each kind, and an empty
// element for a kind that the section does not have. Each section writes
// them at its start, and a page shows the element that it sets first, or
// else the one that the pages before set last. So a continuous section goes
// on with the headers of the page that it starts on, and the next page
// shows its own, as Word shows them. Each element is a flow root, so that
// the space before its first paragraph stays in it. Otherwise a footer
// that the layout aligns at the bottom of its box moves down by that space.
// indent holds more declarations of the elements, such as their margins.
func (c *converter) writeRunning(running map[string]string, indent string) {
	for _, key := range hfKeys {
		c.w.WriteString(`<div style="position: running(` + hfSlot(key) + `); display: flow-root` + indent + `">`)
		if name, ok := running[key]; ok {
			c.w.WriteString(c.hfHTML[name])
		}
		c.w.WriteString("</div>")
	}
}

// headerFooter converts the part of a header or a footer, keeps its HTML in
// hfHTML, and returns its name. margin is "header" or "footer".
func (c *converter) headerFooter(id, margin string) (string, bool) {
	r, ok := c.relationship(id)
	if !ok || r.External {
		return "", false
	}
	if name, ok := c.running[r.Target]; ok {
		return name, name != ""
	}
	c.running[r.Target] = ""
	doc, err := c.readXML(r.Target)
	if err != nil {
		c.log.Warn("docx: header or footer left out", "part", r.Target, "err", err)
		return "", false
	}
	name := "hf" + strconv.Itoa(len(c.running))
	c.running[r.Target] = name
	part := c.part
	c.part = r.Target
	defer func() { c.part = part }()
	// The drawings that float on the page are in a box of no height at the
	// edge of the margin box that is next to the page area: the top of the
	// box of a header, which aligns its content to the top, and the bottom
	// of the box of a footer, which aligns its content to the bottom.
	sec := c.sections[c.section]
	height, tops := c.partHeight(doc.RootElement(), sec.width-sec.left-sec.right-sec.gutter)
	c.hfHeights[name] = hfHeight{height: height, tops: tops}
	prev, prevHF := c.margin, c.hf
	c.margin, c.hf, c.hfTop = margin, c.hfHeights[name], 0
	c.floats.Reset()
	defer func() { c.margin, c.hf = prev, prevHF }()
	var body strings.Builder
	w := c.w
	c.w = &body
	frame := ""
	var group []roxmltree.Node
	for n := range doc.RootElement().Children() {
		if !n.IsElement() {
			continue
		}
		if n, ok := c.nextBlock(n, nil, &group, 0, false); ok {
			c.openFrame(n, nil, &frame)
			c.block(n, nil)
		}
	}
	c.closeFrame(&frame)
	c.w = w
	floats := ""
	if c.floats.Len() > 0 {
		floats = `<div style="position: relative; height: 0">` + c.floats.String() + "</div>"
	}
	if margin == "header" {
		c.hfHTML[name] = floats + body.String()
	} else {
		c.hfHTML[name] = body.String() + floats
	}
	return name, true
}

// pageRules writes the rules of the page of a section.
func (c *converter) pageRules(s *section) {
	box := func(key string) string {
		if _, ok := s.running[key]; !ok {
			return "none"
		}
		return "element(" + hfSlot(key) + ")"
	}
	// header returns the rules of the headers and the footers of the kind.
	header := func(kind string) string {
		return "@top-center { content: " + box("header."+kind) + "; padding-top: " + pt(s.header) + " } " +
			"@bottom-center { content: " + box("footer."+kind) + "; padding-bottom: " + pt(s.footer) + " }"
	}
	// Word puts the text of a page below its header, and above its
	// footer: the top of the text is the larger of the top margin and the
	// distance of the header from the top of the paper plus the height of
	// the header, and the same holds for the footer at the bottom. The
	// layout makes the margins of a page larger when its header or its
	// footer needs it.
	w := &c.sheet
	w.WriteString("@page " + s.name + " { size: " + pt(s.width) + " " + pt(s.height) +
		"; margin: " + pt(s.top) + " " + pt(s.right) + " " + pt(s.bottom) + " " + pt(s.left+s.gutter) +
		"; -ivy-margin-box-fit: grow; ")
	if s.pageAlign != "" {
		w.WriteString("-ivy-page-align: " + s.pageAlign + "; ")
	}
	if c.pageColor != "" {
		w.WriteString("background-color: " + c.pageColor + "; ")
	}
	w.WriteString(header("default"))
	if s.bordersName != "" && s.bordersOn != "firstPage" {
		w.WriteString(" " + c.bordersBox(s.bordersName))
	}
	w.WriteString(" }\n")
	if c.evenOdd {
		w.WriteString("@page " + s.name + ":left { " + header("even") + " }\n")
	}
	if c.mirror {
		// an even page has the margins of w:mirrorMargins the other way
		// round, with the gutter inside (libreoffice/docx/fdo73541.docx)
		w.WriteString("@page " + s.name + ":left { margin-left: " + pt(s.right) + "; margin-right: " + pt(s.left+s.gutter) + " }\n")
	}
	if s.titlePg || s.bordersName != "" && s.bordersOn != "" && s.bordersOn != "allPages" {
		first := header(pick(s.titlePg, "first", "default"))
		switch {
		case s.bordersName != "" && s.bordersOn == "firstPage":
			first += " " + c.bordersBox(s.bordersName)
		case s.bordersName != "" && s.bordersOn == "notFirstPage":
			first += " @top-left-corner { content: none }"
		}
		w.WriteString("@page " + s.name + ":nth(1 of " + s.name + ") { " + first + " }\n")
	}
	if s.pageRestart {
		// the first page of the section takes the number, and the pages
		// after it count on, as the page that sets the counter does not
		// add one to it
		w.WriteString("@page " + s.name + ":nth(1 of " + s.name + ") { counter-set: page " + strconv.Itoa(s.pageStart) + " }\n")
	}
}

// pageBorders writes the running element of the borders of the pages of
// the section s, from w:pgBorders (ECMA-376 Part 1, 17.6.10): a box at
// the space of each border from the edge of the page, or from the text. The
// box is in the margin box at the top left corner of the page, which is at
// the corner of the paper.
func (c *converter) pageBorders(s *section) {
	var lines, art [4]string
	color := [4]int{-1, -1, -1, -1}
	// size is the size of the border of each side, and inset the distance
	// from its outside to its line: the width of the line and 0, or the
	// size of an art border, whose line is in its middle. An art border
	// with its pictures has no line, and its size is that of its pictures.
	var space, size, inset [4]float64
	drawn := false
	for i, v := range s.borders {
		if art[i] = c.artBorder(v); art[i] != "" {
			_, space[i] = border(v)
			size[i], color[i], drawn = artSize(v), artColor(v), true
			continue
		}
		lines[i], space[i] = border(v)
		if lines[i] == "" {
			continue
		}
		drawn = true
		width, _ := borderLine(v)
		size[i] = width
		if f := strings.Fields(v); strings.HasPrefix(f[0], "basicWide") {
			size[i] = max(min(number(f[1], 0), 31), width)
			inset[i] = (size[i] - width) / 2
		}
	}
	if !drawn {
		return
	}
	// the space is from the edge of the paper to the outside of the border
	left, top := space[3]+inset[3], space[0]+inset[0]
	right, bottom := s.width-space[1]-inset[1], s.height-space[2]-inset[2]
	if s.bordersFrom != "page" {
		// the space is from the text to the inside of the border, outside
		// the margins, as the wide border of page 1 of
		// poi/docx/stress004.docx shows
		left, top = s.left+s.gutter-space[3]-size[3]+inset[3], s.top-space[0]-size[0]+inset[0]
		right, bottom = s.width-s.right+space[1]+size[1]-inset[1], s.height-s.bottom+space[2]+size[2]-inset[2]
	}
	if right-left < 1 || bottom-top < 1 {
		return
	}
	var st css
	st.set("position", "absolute")
	st.set("left", pt(left))
	st.set("top", pt(top))
	st.set("width", pt(right-left))
	st.set("height", pt(bottom-top))
	st.set("box-sizing", "border-box")
	for i, side := range [...]string{"top", "right", "bottom", "left"} {
		if lines[i] != "" {
			st.set("border-"+side, lines[i])
			if v := borderLines(s.borders[i]); v != "" {
				st.set("-ivy-border-"+side+"-lines", v)
			}
		}
	}
	s.bordersName = "pb" + strconv.Itoa(c.section+1)
	c.w.WriteString(`<div style="position: running(` + s.bordersName + `)"><div style="position: relative; height: 0">`)
	if s.bordersShadow {
		// Word draws the shadow of the borders as a black band as wide as
		// the border, outside the right and the bottom borders, moved
		// down and right by that width.
		var sh css
		w := 0.0
		for _, i := range [...]int{1, 2} {
			if f := strings.Fields(s.borders[i]); lines[i] != "" && len(f) == 4 {
				w = max(w, min(max(number(f[1], 4)/8, 0.25), 12))
			}
		}
		sh.set("position", "absolute")
		sh.set("left", pt(left+w))
		sh.set("top", pt(top+w))
		sh.set("width", pt(right-left))
		sh.set("height", pt(bottom-top))
		sh.set("box-sizing", "border-box")
		for _, i := range [...]int{1, 2} {
			if lines[i] != "" {
				sh.set("border-"+[...]string{"top", "right", "bottom", "left"}[i], pt(w)+" solid #000000")
			}
		}
		c.w.WriteString(`<div style="` + attrText(sh.String()) + `"></div>`)
	}
	if lines != [4]string{} {
		c.w.WriteString(`<div style="` + attrText(st.String()) + `"></div>`)
	}
	c.writeArt(art, size, color, left, top, right, bottom)
	c.w.WriteString(`</div></div>`)
}

// bordersBox returns the rule of the margin box of the borders of the page,
// whose running element is name.
func (c *converter) bordersBox(name string) string {
	return "@top-left-corner { content: element(" + name + "); vertical-align: top; text-align: left; padding: 0 }"
}

// pageFormats maps the formats of the numbers of the pages of w:pgNumType
// (ECMA-376 Part 1, 17.18.59) onto the counter styles of CSS.
var pageFormats = map[string]string{
	"lowerRoman":  "lower-roman",
	"upperRoman":  "upper-roman",
	"lowerLetter": "lower-alpha",
	"upperLetter": "upper-alpha",
}
