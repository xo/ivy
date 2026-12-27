package rtf

import (
	"path"
	"strings"
)

// skipped are the destinations that the conversion leaves out with their
// content.
var skipped = map[string]bool{
	"revtbl":  true,
	"rsidtbl": true, "generator": true, "nonshppict": true, "objdata": true,
	"objclass": true, "objname": true, "themedata": true, "colorschememapping": true,
	"datastore": true, "latentstyles": true, "xmlnstbl": true, "mmathPr": true,
	"annotation": true, "atnid": true, "atnauthor": true, "atndate": true, "txe": true,
	"xe": true, "tc": true, "bkmkstart": true, "bkmkend": true, "filetbl": true,
	"pgdsctbl": true, "docvar": true, "userprops": true, "private": true,
	"template": true, "fchars": true, "lchars": true, "pn": true, "pnseclvl": true,
	"pntxta": true, "pntxtb": true, "listpicture": true, "aftncn": true, "aftnsep": true,
	"aftnsepc": true, "ftncn": true, "ftnsep": true, "ftnsepc": true, "background": true,
	"wgrffmtfilter": true, "defchp": true, "defpap": true, "mhtmltag": true, "htmltag": true,
	"oldcprops": true, "oldpprops": true, "oldtprops": true, "oldsprops": true,
	"panose": true, "falt": true, "fontemb": true, "fontfile": true, "keywords": true,
	"doccomm": true, "comment": true, "hlinkbase": true, "buptim": true, "printim": true,
	"nonesttables": true,
}

// infoText are the fields of \info whose text the conversion keeps.
var infoText = map[string]bool{"title": true, "subject": true, "author": true, "operator": true, "company": true}

// word handles a control word.
func (c *converter) word(s *state, t token) {
	starred := c.starred
	c.starred = false
	if c.destination(s, t, starred) {
		return
	}
	switch s.dest {
	case destShape:
		c.shapeWord(t)
		return
	case destListTable:
		c.listWord(t)
		return
	case destLevelText:
		if t.word == "u" || t.word == "uc" {
			c.charWord(s, t)
		}
		return
	}
	if s.dest == destSkip || s.dest == destShapeName {
		return
	}
	if s.dest == destStyleSheet {
		c.styleWord(s, t)
		return
	}
	switch s.dest {
	case destFontTable:
		c.fontWord(s, t)
		return
	case destColorTable:
		c.colorWord(t)
		return
	case destPict:
		c.pictWord(s.pict, t)
		return
	case destInfo, destInfoText:
		if v := c.infoDates[s.info]; v != nil {
			i := map[string]int{"yr": 0, "mo": 1, "dy": 2, "hr": 3, "min": 4}
			if k, ok := i[t.word]; ok {
				v[k] = t.param
			}
		}
		return
	}
	if s.dest == destFieldInst {
		return
	}
	switch t.word {
	case "brdrt", "brdrb", "brdrl", "brdrr", "brdrbtw", "brdrbar", "box":
		// a border of a paragraph, not of a cell
		c.row.side = 0
	case "pgbrdrt", "pgbrdrb", "pgbrdrl", "pgbrdrr", "clbrdrt", "clbrdrb", "clbrdrl", "clbrdrr":
		// a border of the page or of a cell, not of the paragraph
		s.par.side = 0
	case "brdrnone":
		if c.row.side != 0 {
			// the border of a cell that the border word before it starts
			c.tableWord(token{word: "brdrnil"})
			return
		}
	}
	if c.pageBorderWord(t) {
		return
	}
	switch t.word {
	case "s":
		// A style that is not based on the style Normal does not take its
		// widow and orphan control, as in LibreOffice.
		s.par.widow = c.widowCtl
		c.applyStyle(s, 'p', t.param)
		return
	case "cs":
		c.applyStyle(s, 'c', t.param)
		return
	}
	if c.charWord(s, t) {
		s.setDirect(t)
		return
	}
	if c.paraWord(s, t) || c.tableWord(t) || c.sectionWord(t) {
		return
	}
	c.special(s, t)
}

// setDirect records the control word t of the characters in s.direct.
// \plain clears the list. The words that are not a property of the
// characters, or that depend on \dbch, stay out of it.
func (s *state) setDirect(t token) {
	switch t.word {
	case "plain":
		s.direct = nil
		return
	case "u", "uc", "dbch", "loch", "hich", "af":
		return
	}
	// Each change makes a new list, so that the group around this one
	// keeps its own list.
	d := make([]token, 0, len(s.direct)+1)
	for _, w := range s.direct {
		if w.word != t.word {
			d = append(d, w)
		}
	}
	d = append(d, t)
	s.direct = d
}

// destination handles a control word that starts a destination. It
// returns false for another control word.
func (c *converter) destination(s *state, t token, starred bool) bool {
	w := t.word
	if s.dest == destSkip {
		// A group in a destination that is left out is left out with
		// it, whatever its control words say, such as a shape in the
		// style sheet.
		return true
	}
	switch {
	case w == "stylesheet":
		s.dest = destStyleSheet
	case w == "fonttbl":
		s.dest = destFontTable
	case w == "colortbl":
		s.dest = destColorTable
		c.colors = []string{""}
	case w == "info":
		s.dest = destInfo
	case s.dest == destInfo && (infoText[w] || w == "creatim" || w == "revtim"):
		if w == "creatim" || w == "revtim" {
			c.infoDates[w] = &[5]int{}
		}
		s.dest = destInfoText
		s.info = w
		if w == "operator" {
			s.info = "operator"
		}
	case s.dest == destInfo:
		s.dest = destSkip
	case w == "shpinst":
		if s.dest != destText && s.dest != destShape {
			// A shape is text of the document. In another destination,
			// such as the style sheet, RTF 1.9.1 has no place for it.
			s.dest = destSkip
			return true
		}
		s.dest = destShape
		c.shape = shapeData{bx: originColumn, by: originColumn}
	case w == "shpgrp":
		s.shapeGroup = true
	case w == "sn" && s.dest == destShape:
		s.dest = destShapeName
		c.shape.prop = ""
	case w == "sv" && s.dest == destShape:
		// Only the picture of the property pib is the picture of the
		// shape. The other pictures fill it, and the other values are
		// text
		if strings.TrimSpace(c.shape.prop) != "pib" {
			s.dest = destShapeValue
		}
	case w == "shprslt":
		// The result of a shape repeats the picture of \shpinst.
		s.dest = destSkip
	case w == "shptxt" && s.dest == destShape:
		s.dest = destText
		if p := c.shapeParent(); p != nil && c.floatsShape(p) {
			// the text of a text box that floats waits for the end of
			// its shape, and a shape in the text box has its own state
			c.flushBytes(s)
			outer := c.shape
			s.kind, s.outer = "shptxt", &outer
			s.target = &target{}
			s.par = c.defaultPara()
		}
	case w == "listtext" || w == "pntext":
		if s.dest != destText {
			s.dest = destSkip
			return true
		}
		c.flushBytes(s)
		s.kind = "listtext"
		s.target = &target{}
	case w == "pict":
		if s.dest != destText && s.dest != destShape {
			s.dest = destSkip
			return true
		}
		s.dest = destPict
		s.pict = &picture{scaleX: 100, scaleY: 100}
	case w == "nesttableprops":
		// the definition of a row of a table that nests, before its
		// \nestrow. The definition of the row around it comes back at
		// the end of the group
		s.kind = "nesttableprops"
		saved := c.row
		saved.cells = append([]cellDef(nil), c.row.cells...)
		s.row = &saved
	case w == "shppict":
	case w == "field":
		s.field = &field{}
	case w == "fldinst":
		s.dest = destFieldInst
	case w == "fldrslt":
		if s.dest == destText {
			c.fieldResult(s)
		}
	case w == "header" || w == "headerl" || w == "headerr" || w == "headerf" ||
		w == "footer" || w == "footerl" || w == "footerr" || w == "footerf":
		if s.dest != destText {
			s.dest = destSkip
			return true
		}
		c.flushBytes(s)
		s.kind = w
		s.target = &target{margin: true}
		s.par = c.defaultPara()
	case w == "footnote":
		if s.dest != destText || s.target != c.body && s.kind == "" && len(c.stack) > 1 && c.inNote() {
			s.dest = destSkip
			return true
		}
		c.flushBytes(s)
		s.kind = "footnote"
		s.target = &target{}
		s.par = c.defaultPara()
	case w == "panose" && s.dest == destFontTable && s.font != nil:
		s.dest = destPanose
	case w == "listtable" || w == "listoverridetable":
		s.dest = destListTable
	case s.dest == destListTable:
		return c.listDestination(s, w)
	case skipped[w]:
		s.dest = destSkip
	case s.dest == destStyleSheet:
		// another control word of the style sheet, such as \cs after \*,
		// is a word of a style
		return false
	case starred:
		// An unknown destination after \* is left out.
		s.dest = destSkip
	default:
		return false
	}
	return true
}

// The limits of the style sheet: the number of the styles, the number of
// the control words of a style, and the depth of the styles that a style
// is based on.
const (
	maxStyles     = 4096
	maxStyleWords = 256
	maxStyleDepth = 8
)

// styleWord handles a control word of a style of the style sheet. The
// first control word of a group of the style sheet starts a style, which
// is a paragraph style until \cs says that it is a character style.
func (c *converter) styleWord(s *state, t token) {
	if s.style == nil {
		if len(c.styles) >= maxStyles {
			return
		}
		s.style = &styleEntry{kind: 'p', base: -1}
		c.styles = append(c.styles, s.style)
	}
	e := s.style
	switch t.word {
	case "s":
		e.kind, e.num = 'p', t.param
	case "cs":
		e.kind, e.num = 'c', t.param
	case "ds", "ts", "tsrowd":
		// a style of a section or of a table is not applied
		e.kind = 0
	case "sbasedon":
		e.base = t.param
	case "u", "uc", "plain", "pard":
	default:
		if len(e.words) < maxStyleWords {
			e.words = append(e.words, t)
		}
	}
}

// applyStyle applies the formatting of the style num of the kind, 'p' or
// 'c', to s. A paragraph style sets the properties of the paragraph and of
// its characters, and a character style the properties of the characters.
// The control words after \s or \cs override the style, and so do the
// control words of the characters before it, back to the last \plain. In
// Word the \fs24 of {\fs24 {\pard \s16 xxxxx}} keeps its size against the
// \fs20 of the style 16, and the \b of the style applies
// (libreoffice/rtf/tdf158978.rtf).
//
// Word writes the whole formatting of each style, and a property that a
// style leaves out has its default value, whatever the style that it is
// based on (\sbasedon) says: the style footer of the footer of
// libreoffice/rtf/tdf153195.rtf has no space after it, where the style
// Normal has 8 points. Only the widow and orphan control of the style
// Normal goes to the styles that are based on it, as in LibreOffice.
func (c *converter) applyStyle(s *state, kind byte, num int) {
	e := c.style(kind, num)
	if e == nil {
		return
	}
	if kind == 'p' && c.basedOnNormal(e) {
		s.par.widow = s.par.widow || c.normalWidow
	}
	for _, w := range e.words {
		if !c.charWord(s, w) && kind == 'p' {
			c.paraWord(s, w)
		}
	}
	for _, w := range s.direct {
		c.charWord(s, w)
	}
}

// style returns the style num of the kind, or nil.
func (c *converter) style(kind byte, num int) *styleEntry {
	for _, st := range c.styles {
		if st.kind == kind && st.num == num {
			return st
		}
	}
	return nil
}

// basedOnNormal reports whether the paragraph style e is based on the
// style Normal, the style 0, through at most maxStyleDepth styles.
func (c *converter) basedOnNormal(e *styleEntry) bool {
	for range maxStyleDepth {
		if e.num == 0 || e.base < 0 || e.base == e.num {
			return false
		}
		if e.base == 0 {
			return true
		}
		if e = c.style('p', e.base); e == nil {
			return false
		}
	}
	return false
}

// inNote reports whether the current group is in a footnote.
func (c *converter) inNote() bool {
	for _, s := range c.stack {
		if s.kind == "footnote" {
			return true
		}
	}
	return false
}

// fontWord handles a control word in the font table.
func (c *converter) fontWord(s *state, t token) {
	switch t.word {
	case "f":
		e := &fontEntry{charset: -1}
		if len(c.fonts) < 4096 {
			c.fonts[t.param] = e
		}
		s.font = e
	case "froman":
		c.fontGeneric(s, "serif")
	case "fswiss":
		c.fontGeneric(s, "sans-serif")
	case "fmodern":
		c.fontGeneric(s, "monospace")
	case "fscript":
		c.fontGeneric(s, "cursive")
	case "fdecor":
		c.fontGeneric(s, "fantasy")
	case "ftech":
		c.fontGeneric(s, "symbol")
	case "fcharset":
		if s.font != nil {
			s.font.charset = t.param
		}
	case "cpg":
		if s.font != nil {
			s.font.cpg = t.param
		}
	}
}

// fontGeneric sets the generic family of the current font.
func (c *converter) fontGeneric(s *state, g string) {
	if s.font != nil {
		s.font.generic = g
	}
}

// colorWord handles a control word in the color table.
func (c *converter) colorWord(t token) {
	i := len(c.colors) - 1
	v := min(max(t.param, 0), 255)
	cur := c.colors[i]
	if cur == "" {
		cur = "#000000"
	}
	b := []byte(cur)
	hex := "0123456789abcdef"
	set := func(at int) {
		b[at], b[at+1] = hex[v>>4], hex[v&15]
	}
	switch t.word {
	case "red":
		set(1)
	case "green":
		set(3)
	case "blue":
		set(5)
	default:
		return
	}
	c.colors[i] = string(b)
}

// pictWord handles a control word of a picture.
func (c *converter) pictWord(p *picture, t token) {
	if p == nil {
		return
	}
	switch t.word {
	case "pngblip":
		p.kind = "png"
	case "jpegblip":
		p.kind = "jpg"
	case "emfblip":
		p.kind = "emf"
	case "wmetafile":
		p.kind = "wmf"
	case "dibitmap", "wbitmap", "macpict", "pmmetafile":
		p.kind = ""
	case "picw":
		p.width = t.param
	case "pich":
		p.height = t.param
	case "picwgoal":
		p.goalW = t.param
	case "pichgoal":
		p.goalH = t.param
	case "picscalex":
		p.scaleX = t.param
	case "picscaley":
		p.scaleY = t.param
	case "bin":
		if int64(t.param) <= c.lim.MaxMemory {
			p.bin = append(p.bin, c.lex.binary(t.param)...)
		} else {
			c.lex.binary(t.param)
		}
	}
}

// charWord handles a control word of the formatting of the characters. It
// returns false for another control word.
func (c *converter) charWord(s *state, t token) bool {
	on := !t.hasParam || t.param != 0
	ch := &s.chr
	switch t.word {
	case "plain":
		*ch = c.defaultChar()
	case "f":
		ch.font = t.param
	case "fs":
		if t.param > 0 && t.param < 3276 {
			ch.size = t.param
		}
	case "b":
		ch.bold = on
	case "i":
		ch.italic = on
	case "ul", "uld", "uldash", "uldb", "ulth", "ulw", "ulwave", "uldashd", "uldashdd", "ulhwave", "ulldash", "ulthd", "ulthdash":
		ch.underline = on
	case "ulnone":
		ch.underline = false
	case "strike", "striked":
		ch.strike = on
	case "caps":
		ch.caps = on
	case "scaps":
		ch.smallCaps = on
	case "v":
		ch.hidden = on
	case "cf":
		ch.color = t.param
	case "cb", "chcbpat":
		ch.background = t.param
	case "highlight":
		ch.highlight = t.param
	case "super":
		ch.vertical = 1
	case "sub":
		ch.vertical = 2
	case "nosupersub":
		ch.vertical = 0
	case "up":
		ch.vertical = map[bool]int{true: 1, false: 0}[t.param > 0]
	case "dn":
		ch.vertical = map[bool]int{true: 2, false: 0}[t.param > 0]
	case "expnd":
		ch.spacing = t.param * 5
	case "expndtw":
		ch.spacing = t.param
	case "kerning":
		ch.kerning = max(t.param, 0)
	case "dbch":
		s.dbch = true
	case "loch", "hich":
		s.dbch = false
	case "af":
		if s.dbch {
			ch.fontEA = t.param
		}
	case "langfe":
		ch.langEA = t.param
	case "lang":
		ch.lang = t.param
	case "uc":
		s.uc = min(max(t.param, 0), 16)
	case "u":
		c.unicode(s, t.param)
	default:
		return false
	}
	return true
}

// tabLeaders maps the control word of the leader of a tab stop to the text
// that fills the tab, as in the package msdoc. A middle dot is an escape
// of CSS.
var tabLeaders = map[string]string{"tldot": ".", "tlmdot": "\\b7", "tlhyph": "-", "tlul": "_", "tlth": "_", "tleq": "="}

// paraWord handles a control word of the formatting of a paragraph. It
// returns false for another control word.
func (c *converter) paraWord(s *state, t token) bool {
	p := &s.par
	switch t.word {
	case "pard":
		*p = c.defaultPara()
	case "hyphpar":
		p.noHyphen = t.hasParam && t.param == 0
	case "ql":
		p.align = 'l'
	case "qc":
		p.align = 'c'
	case "qr":
		p.align = 'r'
	case "qj", "qd":
		p.align = 'j'
	case "li", "lin":
		p.left = t.param
	case "ri", "rin":
		p.right = t.param
	case "fi":
		p.first = t.param
	case "sb":
		p.before = t.param
	case "sa":
		p.after = t.param
	case "sl":
		p.line = t.param
	case "slmult":
		p.lineMultiple = t.param != 0
	case "noline":
		p.noLine = true
	case "widctlpar":
		p.widow = true
	case "nowidctlpar":
		p.widow = false
	case "widowctrl":
		c.widowCtl, p.widow = true, true
	case "keepn":
		p.keepNext = true
	case "keep":
		p.keepLines = true
	case "pagebb":
		p.pageBrk = true
	case "intbl":
		p.inTable = true
	case "ls":
		p.list = min(max(t.param, 0), 1<<20)
	case "ilvl":
		p.level = min(max(t.param, 0), 8)
	case "nosnaplinegrid":
		p.noSnap = true
	case "itap":
		p.itap = min(max(t.param, 0), maxNesting)
		p.inTable = p.itap > 0
	case "cbpat":
		p.shading = t.param
	case "brdrt", "brdrl", "brdrb", "brdrr", "brdrbtw", "brdrbar":
		i := borderWords[t.word]
		p.side, p.borders[i] = borderSides[i], border{on: true}
	case "box":
		p.side = 'x'
		for i := range sideBetween {
			p.borders[i] = border{on: true}
		}
	case "tqc", "tqr", "tqdec":
		p.tab.align = map[string]byte{"tqc": 'c', "tqr": 'r', "tqdec": 'd'}[t.word]
	case "tldot", "tlmdot", "tlhyph", "tlul", "tlth", "tleq":
		p.tab.leader = tabLeaders[t.word]
	case "tx":
		if t.param > 0 && t.param < 31680 && len(p.tabs) < maxTabs {
			p.tab.pos = t.param
			p.tabs = append(p.tabs[:len(p.tabs):len(p.tabs)], p.tab)
		}
		p.tab = tabStop{}
	case "tb":
		// a bar is a line, not a stop
		p.tab = tabStop{}
	case "brdrnone":
		p.setBorder(func(b *border) { b.on = false })
	case "brdrw", "brsp", "brdrcf":
		if p.side == 0 || c.row.side != 0 {
			// the width or the color of the border of a cell
			return false
		}
		v := min(max(t.param, 0), 1440)
		p.setBorder(func(b *border) {
			switch t.word {
			case "brdrw":
				b.width = v
			case "brsp":
				b.space = v
			default:
				b.color = t.param
			}
		})
	default:
		if style, ok := strings.CutPrefix(t.word, "brdr"); ok && p.side != 0 && c.row.side == 0 && borderStyles[style] {
			p.setBorder(func(b *border) { b.style = style })
			return true
		}
		return p.frame.word(t)
	}
	return true
}

// borderWords maps the control words of the borders of a paragraph to
// their sides.
var borderWords = map[string]int{
	"brdrt": sideTop, "brdrl": sideLeft, "brdrb": sideBottom, "brdrr": sideRight,
	"brdrbtw": sideBetween, "brdrbar": sideBar,
}

// borderStyles holds the styles of the borders of RTF 1.9.1 that the
// package reads, as their control words without "brdr".
var borderStyles = map[string]bool{
	"s": true, "th": true, "sh": true, "db": true, "dot": true, "dash": true, "hair": true,
	"dashsm": true, "dashd": true, "dashdd": true, "dashdotstr": true, "triple": true,
	"tnthsg": true, "thtnsg": true, "tnthtnsg": true, "tnthmg": true, "thtnmg": true,
	"tnthtnmg": true, "tnthlg": true, "thtnlg": true, "tnthtnlg": true, "wavy": true,
	"wavydb": true, "emboss": true, "engrave": true, "inset": true, "outset": true, "frame": true,
}

// setBorder calls set for the border of the side that the last border
// word started, or for the four sides of \box.
func (p *paraProps) setBorder(set func(b *border)) {
	if p.side == 'x' {
		for i := range sideBetween {
			set(&p.borders[i])
		}
		return
	}
	if i := strings.IndexByte(borderSides, p.side); i >= 0 {
		set(&p.borders[i])
	}
}

// tableWord handles a control word of a table. It returns false for
// another control word.
func (c *converter) tableWord(t token) bool {
	r := &c.row
	cell := func() *cellDef {
		if len(r.cells) == 0 || r.cells[len(r.cells)-1].right != -1 {
			if len(r.cells) >= 1024 {
				return &cellDef{}
			}
			r.cells = append(r.cells, cellDef{right: -1, pad: [4]int{-1, -1, -1, -1}})
		}
		return &r.cells[len(r.cells)-1]
	}
	switch t.word {
	case "trowd":
		*r = rowDef{gap: 108, pad: [4]int{-1, -1, -1, -1}}
	case "trleft":
		r.left, r.hasLeft = t.param, true
	case "tblind":
		r.indent, r.hasIndent = t.param, true
	case "tblindtype":
		r.indentType = t.param
	case "trgaph":
		r.gap = t.param
	case "trrh":
		r.height = t.param
	case "trqc":
		r.align = 'c'
	case "trqr":
		r.align = 'r'
	case "trhdr":
		r.header = true
	case "tsrowd":
		r.noStyle = true
	case "cellx":
		cell().right = t.param
		r.side = 0
	case "clcbpat":
		cell().shading = t.param
	case "clbrdrt":
		cell().top, r.side = true, 't'
	case "clbrdrb":
		cell().bottom, r.side = true, 'b'
	case "clbrdrl":
		cell().left, r.side = true, 'l'
	case "clbrdrr":
		cell().right2, r.side = true, 'r'
	case "brdrtbl", "brdrnil":
		// a cell border with no line (RTF 1.9.1, "Table definitions")
		if r.side != 0 {
			d := cell()
			switch r.side {
			case 't':
				d.top = false
			case 'b':
				d.bottom = false
			case 'l':
				d.left = false
			case 'r':
				d.right2 = false
			}
			r.side = 0
		}
	case "clvertalc":
		cell().valign = 'c'
	case "clvertalb":
		cell().valign = 'b'
	case "clmrg":
		cell().merged = true
	case "clvmgf":
		cell().vmerge = 'f'
	case "clvmrg":
		cell().vmerge = 'r'
	case "clpadr", "clpadb":
		cell().setPad(t.word[5], t.param)
	case "clpadl":
		// Word reads \clpadl as the top padding and \clpadt as the left
		// padding, the reverse of their names. The cells of
		// libreoffice/rtf/landscape-a4-table.rtf have \clpadt108, and Word
		// prints them with 5.4 points of padding at the left.
		cell().setPad('t', t.param)
	case "clpadt":
		cell().setPad('l', t.param)
	case "brdrw", "brdrcf":
		// the width or the color of the border of a cell that the border
		// word before it starts
		i := strings.IndexByte("trbl", r.side)
		if i < 0 {
			return false
		}
		if t.word == "brdrw" {
			cell().borderWidth[i] = min(max(t.param, 0), 255)
		} else {
			cell().borderColor[i] = t.param
		}
	case "trpaddl", "trpaddr", "trpaddt", "trpaddb":
		r.pad[strings.IndexByte("lrtb", t.word[6])] = min(max(t.param, 0), 14400)
	default:
		if style, ok := strings.CutPrefix(t.word, "brdr"); ok && borderStyles[style] {
			// the style of the border of a cell that the border word
			// before it starts
			i := strings.IndexByte("trbl", r.side)
			if i < 0 {
				return false
			}
			cell().borderStyle[i] = style
			return true
		}
		return r.pos.word(t)
	}
	return true
}

// sectionWord handles a control word of the document or of a section. It
// returns false for another control word.
func (c *converter) sectionWord(t token) bool {
	d, s := &c.doc, &c.section
	twips := min(max(t.param, 0), 288000)
	switch t.word {
	case "paperw":
		d.width, s.width = twips, twips
		d.paper, s.paper = false, false
	case "paperh":
		d.height, s.height = twips, twips
		d.paper, s.paper = false, false
	case "margl":
		d.left, s.left = twips, twips
	case "margr":
		d.right, s.right = twips, twips
	case "margt":
		d.top, s.top = twips, twips
	case "margb":
		d.bottom, s.bottom = twips, twips
	case "pgwsxn":
		s.width, s.paper = twips, false
	case "pghsxn":
		s.height, s.paper = twips, false
	case "marglsxn":
		s.left = twips
	case "margrsxn":
		s.right = twips
	case "margtsxn":
		s.top = twips
	case "margbsxn":
		s.bottom = twips
	case "headery":
		s.header = twips
	case "footery":
		s.footer = twips
	case "cols":
		s.cols = min(max(t.param, 1), 16)
	case "colsx":
		s.colSpace = twips
	case "titlepg":
		s.titlePage = true
	case "linemod":
		s.lineMod = min(max(t.param, 0), 100)
	case "linex":
		s.lineX = twips
	case "sectlinegrid":
		s.linePitch = twips
	case "sectspecifyl", "sectspecifycl", "sectspecifygen":
		s.lineGrid = true
	case "sectdefaultcl":
		s.lineGrid = false
	case "linestarts":
		s.lineStart = min(max(t.param, 1), 32767)
	case "lineppage":
		s.lineRestart = "page"
	case "linerestart":
		s.lineRestart = "section"
	case "linecont":
		s.lineRestart = "continuous"
	case "landscape", "lndscpsxn":
		if s.width < s.height {
			s.width, s.height = s.height, s.width
		}
	case "vertalt":
		s.pageAlign = ""
	case "vertalc":
		s.pageAlign = "center"
	case "vertalj":
		s.pageAlign = "justify"
	case "vertalb":
		s.pageAlign = "bottom"
	case "sbknone":
		s.breakKind = "none"
	case "sbkpage", "sbkcol":
		s.breakKind = "page"
	case "sbkeven":
		s.breakKind = "left"
	case "sbkodd":
		s.breakKind = "right"
	case "sectd":
		header, footer := s.header, s.footer
		*s = *d
		s.header, s.footer = header, footer
		s.cols, s.titlePage, s.breakKind = 1, false, ""
	case "ansicpg":
		if l := codePageLabel(t.param); l != "" {
			c.codePage = l
		}
	case "mac":
		c.codePage = "macintosh"
	case "deff":
		c.docFont = t.param
	case "deftab":
		c.defTab = min(max(t.param, 0), 31680)
	case "htmautsp":
		c.htmlSpacing = true
	case "expshrtn":
		c.expandBreaks = true
	case "lnbrkrule":
		c.word97Breaks = true
	case "deflang":
		c.defLang = t.param
	case "hyphauto":
		c.hyphenation.auto = !t.hasParam || t.param != 0
	case "hyphhotz":
		if t.param >= 0 {
			c.hyphenation.zone, c.hyphenation.hasZone = t.param, true
		}
	default:
		return false
	}
	return true
}

// special handles the control words that write: the breaks, the tabs, the
// marks and the ends of paragraphs, of cells, of rows and of sections.
func (c *converter) special(s *state, t token) {
	text := map[string]string{
		"tab": "\t", "emdash": "—", "endash": "–", "lquote": "‘",
		"rquote": "’", "ldblquote": "“", "rdblquote": "”", "bullet": "•",
		"emspace": "\u2003", "enspace": "\u2002", "qmspace": "\u2005", "zwj": "\u200d",
		"zwnj": "\u200c", "ltrmark": "\u200e", "rtlmark": "\u200f", "zwbo": "\u200b",
	}
	if v, ok := text[t.word]; ok {
		c.runes(s, v)
		return
	}
	if s.dest != destText {
		return
	}
	switch t.word {
	case "par":
		if !c.joinNext(s) {
			c.endParagraph(s)
		}
	case "line":
		c.inline(s, "<br/>")
	case "page":
		c.endParagraph(s)
		s.target.breakNext = "page"
	case "column":
		c.endParagraph(s)
		s.target.breakNext = "column"
	case "cell", "nestcell":
		c.endCell(s, t.word == "nestcell")
	case "row", "nestrow":
		c.endRow(s, t.word == "nestrow")
	case "sect":
		if s.target == c.body {
			// Word writes no empty paragraph for a \sect right after the
			// \par of the last paragraph of a section, also before a
			// continuous section, as Word 2024 on the Windows VM shows.
			// A section that holds nothing yet keeps its paragraph.
			c.flushBytes(s)
			c.flushRun(s.target)
			t := s.target
			if !c.open || t.para.Len() > 0 || t.marker != "" || t.breakNext != "" || t.join != nil || paraLevel(s.par) > 0 {
				c.endParagraph(s)
			}
			c.endTarget(c.body)
			c.closeSection()
		}
	case "chpgn":
		c.inline(s, `<span class="pg"></span>`)
	case "chftn":
		if c.inNote() {
			c.inline(s, `<span class="fnref"></span>`)
		}
	}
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

// inline writes an element into the current paragraph of s.
func (c *converter) inline(s *state, html string) {
	c.flushBytes(s)
	c.flushRun(s.target)
	s.target.para.WriteString(html)
}

// fieldResult starts the result of a field: the number of the page, a
// link, or the text of the result.
func (c *converter) fieldResult(s *state) {
	if s.field == nil {
		return
	}
	f := strings.Fields(s.field.inst.String())
	if len(f) == 0 {
		return
	}
	switch strings.ToUpper(f[0]) {
	case "PAGE":
		c.inline(s, `<span class="pg"></span>`)
		s.dest = destSkip
	case "NUMPAGES", "SECTIONPAGES":
		c.inline(s, `<span class="pgs"></span>`)
		s.dest = destSkip
	case "FILENAME":
		// In a header or a footer, Word prints the name of the file that
		// it opened, and not the result that the file keeps (D117)
		if name := c.d.cfg.Name; name != "" && s.target.margin && !s.chr.hidden {
			c.flushBytes(s)
			c.addText(s, fieldCase(s.field.inst.String(), wordFileName(name)))
			s.dest = destSkip
		}
	case "HYPERLINK":
		for _, a := range f[1:] {
			if strings.HasPrefix(a, `\`) {
				continue
			}
			href := strings.Trim(a, `"`)
			lower := strings.ToLower(href)
			if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
				c.inline(s, `<a href="`+attrText(href)+`">`)
				s.closeLink = true
			}
			break
		}
	}
}
