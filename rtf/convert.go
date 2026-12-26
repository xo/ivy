package rtf

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/artborder"
	"github.com/xo/ivy/internal/charset"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
)

// documentName is the path of the XHTML document in the FS of the source.
const documentName = "index.xhtml"

// styleSheet is the style sheet of the format. The conversion writes the
// formatting of each element in its style attribute, and the rules of each
// section after this style sheet. Word draws no ligature, and breaks a
// word longer than the line at the end of the line, but not in a table.
// The last line of a page stays on it only when it fits, also an empty
// line, as in the files of Word (D52). Word draws the borders of a table
// row that a page breaks at the break, on both pages, so the tables and
// the cells clone their decoration.
const styleSheet = `html { font-family: serif; font-size: 12pt; line-height: 1.15; -ivy-page-top-space: discard; font-kerning: none; font-variant-ligatures: none }
body { margin: 0; counter-reset: note }
p { margin: 0; white-space: pre-wrap; overflow-wrap: break-word; orphans: 1; widows: 1; tab-size: 36pt }
table { border-collapse: collapse; border-spacing: 0; table-layout: fixed; box-decoration-break: clone }
td { padding: 0 5.4pt; vertical-align: top; border: none; box-decoration-break: clone }
td p { overflow-wrap: normal }
a { color: inherit; text-decoration: none }
.pg::before { content: counter(page) }
.pgs::before { content: counter(pages) }
.fn { float: footnote; counter-increment: note; -ivy-line-rule: auto }
::footnote-call { content: counter(note); vertical-align: super; font-size: 0.65em; line-height: inherit }
::footnote-marker { content: none }
.fnref::before { content: counter(note) }
@page {
  @footnote { margin-top: 6pt; padding-top: 3pt; border-top: 0.5pt solid black }
  @top-center { width: 100%; vertical-align: top; text-align: left }
  @bottom-center { width: 100%; vertical-align: bottom; text-align: left }
}
`

// destination is what the text of a group is.
type destination int

// The destinations that the conversion reads.
const (
	// destText is text that the document shows: the body, a header, a
	// footnote, a cell or the result of a field.
	destText destination = iota
	destSkip
	destFontTable
	destColorTable
	destInfo
	destInfoText
	destPict
	destFieldInst
	// destShape is the instruction of a shape, \shpinst. Its text is left
	// out, and its picture is shown.
	destShape
	// destShapeName is the name of a property of a shape, \sn, and
	// destShapeValue its value, \sv.
	destShapeName
	destShapeValue
	// destStyleSheet is the style sheet, \stylesheet, whose styles the
	// conversion keeps.
	destStyleSheet
	// destPanose is the PANOSE number of a font of the font table,
	// \panose, in hexadecimal.
	destPanose
	// destListTable is the list table or the list override table, and
	// destLevelText the text of a level of a list, \leveltext.
	destListTable
	destLevelText
)

// charProps are the properties of the characters.
type charProps struct {
	font                    int
	size                    int
	bold, italic, underline bool
	strike, caps, smallCaps bool
	hidden                  bool
	color, background       int
	vertical                int
	spacing                 int
	highlight               int
	// kerning is the size in half points from which the text kerns, from
	// \kerning, or 0 for no kerning.
	kerning int
	// fontEA is the font of the double-byte characters, which \dbch\af
	// sets, or -1, and langEA the language of the East Asian text, an LCID
	// from \langfe, or 0.
	fontEA, langEA int
	// lang is the language of the text, an LCID from \lang, or 0 for the
	// language of \deflang.
	lang int
}

// paraProps are the properties of a paragraph.
type paraProps struct {
	align                        byte
	left, right, first           int
	before, after                int
	line                         int
	lineMultiple                 bool
	keepNext, keepLines, pageBrk bool
	// widow is set for a paragraph with the widow and orphan control of
	// \widctlpar, which keeps 2 lines of the paragraph together at the
	// break of a page.
	widow   bool
	inTable bool
	// itap is the level of the table of the paragraph, from 1, for a
	// table that nests in a cell.
	itap    int
	shading int
	// borders holds the borders of the paragraph, at the indexes of the
	// sides, and side is the side of the border that the next border word
	// sets, a letter of borderSides, or 'x' for the four sides of \box.
	borders [sideCount]border
	side    byte
	// noLine is set for a paragraph whose lines have no numbers.
	noLine bool
	// noHyphen is set by \hyphpar0 for a paragraph that the automatic
	// hyphenation leaves out.
	noHyphen bool
	// list is the number of the list override of the paragraph, from \ls,
	// or 0, and level its level in the list, from \ilvl.
	list, level int
	// noSnap is set for a paragraph whose lines do not snap to the grid
	// of lines of the section, and grid for a paragraph whose lines snap
	// to it. The end of the paragraph sets grid, and flow for a paragraph
	// of the body out of a table, a frame and a note.
	noSnap, grid, flow bool
	// frame holds the properties of the frame of the paragraph.
	frame frameProps
	// tabs holds the tab stops of the paragraph, in the order of the
	// file, and tab the alignment and the leader of the next stop, which
	// \tx ends. A paragraph that changes the stops makes a new slice, as
	// the states of the groups share it.
	tabs []tabStop
	tab  tabStop
}

// The sides of the borders of a paragraph: the border between two
// paragraphs of the same borders, of \brdrbtw, and the bar of \brdrbar, a
// line at the side of the paragraph. borderSides holds the letters of the
// sides, in the same order.
const (
	sideTop = iota
	sideLeft
	sideBottom
	sideRight
	sideBetween
	sideBar
	sideCount
)

const borderSides = "tlbrwa"

// border is a border of a paragraph: its style, the control word of RTF
// without "brdr", such as "s" or "db", its width and its distance from the
// text in twips, and its color, an index in the color table. A border is
// drawn when on is set.
type border struct {
	on           bool
	style        string
	width, space int
	color        int
}

// tabStop is a tab stop: its position from the left edge of the column in
// twips, its alignment, 'l', 'c', 'r' or 'd' for the decimal point, or 0
// for the left, and the text that fills the tab, or "".
type tabStop struct {
	pos    int
	align  byte
	leader string
}

// maxTabs is the number of the tab stops of a paragraph, at most.
const maxTabs = 64

// sectionProps are the properties of a section, in twips.
type sectionProps struct {
	width, height            int
	left, right, top, bottom int
	header, footer           int
	cols, colSpace           int
	titlePage                bool
	breakKind                string
	// paper is set while width and height are the paper of
	// ivy.Config.Paper, which the file did not change (D32).
	paper bool
	// lineMod is the step of the numbers of the lines, or 0 for none,
	// lineX their distance from the text, 0 for the default, lineStart
	// the first number, and lineRestart when they restart: "page",
	// "section" or "continuous".
	lineMod, lineX, lineStart int
	lineRestart               string
	// pageAlign is the value of -ivy-page-align of the pages of the
	// section, from \vertalc, \vertalj or \vertalb, or "" for the top
	// (D82).
	pageAlign string
	// linePitch is the pitch of the grid of lines, from \sectlinegrid, and
	// lineGrid is set when the lines snap to it.
	linePitch int
	lineGrid  bool
	// pageBorders are the borders of the pages of the section, from
	// \pgbrdrt, \pgbrdrl, \pgbrdrb and \pgbrdrr.
	pageBorders pageBorders
}

// lineNumbers returns the value of -ivy-line-numbers of the section, or ""
// when its lines have no numbers. Word puts the numbers 0.25 inch before
// the text when \linex is 0, and takes at most 100 for the step.
func (s sectionProps) lineNumbers() string {
	if s.lineMod <= 0 || s.lineMod > 100 {
		return ""
	}
	distance := s.lineX
	if distance <= 0 {
		distance = 360
	}
	restart := s.lineRestart
	if restart == "" {
		restart = "page"
	}
	first := min(max(s.lineStart, 1), 32767)
	return pt(distance) + " " + strconv.Itoa(s.lineMod) + " " + strconv.Itoa(first) + " " + restart
}

// cellDef is the definition of a cell of a row: its right edge and its
// properties.
type cellDef struct {
	right int
	// pad holds the paddings of the cell in twips, left, right, top and
	// bottom, or -1.
	pad                       [4]int
	shading                   int
	top, bottom, left, right2 bool
	// borderWidth and borderColor are the width in twips, or 0, and the
	// index of the color, or 0, of the borders of the cell: top, right,
	// bottom and left.
	borderWidth, borderColor [4]int
	// borderStyle holds the styles of the borders of the cell, as their
	// control words without "brdr", or "" for a single line.
	borderStyle [4]string
	valign      byte
	merged      bool
	// vmerge is 'f' for the first cell of cells that merge down, \clvmgf,
	// and 'r' for a cell that the cell above covers, \clvmrg.
	vmerge byte
}

// setPad sets the padding of the side, 'l', 'r', 't' or 'b', in twips.
func (d *cellDef) setPad(side byte, twips int) {
	if i := strings.IndexByte("lrtb", side); i >= 0 {
		d.pad[i] = min(max(twips, 0), 14400)
	}
}

// rowDef is the definition of a row, from \trowd.
type rowDef struct {
	// pad holds the default paddings of the cells in twips, left, right,
	// top and bottom, or -1.
	pad       [4]int
	cells     []cellDef
	left, gap int
	// hasLeft is set by \trleft. indent is the indent of the table in
	// twips, from \tblind with \tblindtype3, and hasIndent is set for it.
	hasLeft, hasIndent bool
	indent, indentType int
	height             int
	align              byte
	header             bool
	// noStyle is set by \tsrowd in the definition of a row of the text.
	// Word then gives the row no table style, and a paragraph of its
	// cells takes the spacing of the style Normal, as the footer table of
	// libreoffice/rtf/tdf153195.rtf shows.
	noStyle bool
	// side is the side of the border of a cell that the next border word
	// sets, or 0.
	side byte
	// pos is the position of a table that floats.
	pos tablePos
}

// field is a field of RTF, \field.
type field struct {
	inst strings.Builder
}

// picture is a picture of RTF, \pict.
type picture struct {
	kind          string
	width, height int
	goalW, goalH  int
	scaleX        int
	scaleY        int
	hex           []byte
	half          int
	bin           []byte
}

// fontEntry is a font of the font table. panose is its PANOSE number in
// hexadecimal, and sub the font that Word draws for it, from substitute.
type fontEntry struct {
	name    string
	generic string
	charset int
	cpg     int
	panose  string
	sub     *string
}

// state is the state of a group.
type state struct {
	dest destination
	chr  charProps
	par  paraProps
	uc   int
	// target receives the text of the group.
	target *target
	// field is the field of the group, and pict its picture.
	field *field
	pict  *picture
	// font is the entry of the font table that the group defines.
	font *fontEntry
	// info is the name of the field of \info that the group holds.
	info string
	// closeLink closes a link of a field at the end of the group.
	closeLink bool
	// kind names a header, a footer or a footnote that the group holds.
	kind string
	// dbch is set after \dbch, until \loch or \hich, while \af sets the
	// font of the double-byte characters.
	dbch bool
	// row is the definition of the row of the table around a table that
	// nests, which \nesttableprops keeps.
	row *rowDef
	// style is the style of the style sheet that the group defines.
	style *styleEntry
	// shapeGroup is set in a group of shapes, \shpgrp, whose shapes stay
	// in the line. outer is the shape around the text of a text box,
	// \shptxt, which the end of the group restores.
	shapeGroup bool
	outer      *shapeData
	// direct holds the control words of the characters that the group
	// set since the last \plain, the last of each word, in order. A style
	// of \s or \cs does not override them (see applyStyle).
	direct []token
}

// styleEntry is a style of the style sheet: its kind, 'p' for a paragraph
// style and 'c' for a character style, its number, the style that it is
// based on, or -1, and the control words of its formatting.
type styleEntry struct {
	kind  byte
	num   int
	base  int
	words []token
}

// target is a flow of blocks: the body, a header, a footer or a footnote.
type target struct {
	out  bytes.Buffer
	para strings.Builder
	// run holds the text of the current run, with the properties runProps.
	run      strings.Builder
	runProps charProps
	// bytes holds the bytes of text that wait for their code page.
	bytes []byte
	// breakNext is the break before the next paragraph.
	breakNext string
	// marker is the marker of the current paragraph of a list, from
	// \listtext, and markerAt its place in para.
	marker   string
	markerAt int
	// markerChr holds the properties of the characters of the first run
	// of \listtext. first holds those of the first run of the target, and
	// hasFirst is set once the target has a run.
	markerChr charProps
	first     charProps
	hasFirst  bool
	// levels holds the tables of the target, by their level of nesting
	// from 1.
	levels []*tableLevel
	// frame is the frame whose element is open in out, or the zero value.
	frame frameProps
	// margin is set for the target of a header or a footer.
	margin bool
	// floats is the end of the shapes that float at the start of para.
	floats int
	// box is the last paragraph of the target, for the box of its
	// borders.
	box lastBox
	// lastOut and lastEnd are the buffer of the last paragraph of the
	// target and the end of that paragraph in it.
	lastOut *bytes.Buffer
	lastEnd int
	// join holds the properties of the paragraph that the next paragraph
	// joins, when a hidden mark joined them, or nil. See joinNext.
	join *paraProps
}

// converter converts RTF into XHTML.
type converter struct {
	d   *Document
	ctx context.Context
	lim ivy.Limits
	log *slog.Logger
	lex lexer

	fs     memfs.FS
	sheet  strings.Builder
	body   *target
	fonts  map[int]*fontEntry
	colors []string
	// fontDB is the font database of the program, and hasFonts caches
	// hasFont.
	fontDB   *svg.FontDatabase
	hasFonts map[string]bool
	// docFont is the default font, and codePage the code page of the file.
	docFont  int
	codePage string
	// htmlSpacing is set by \htmautsp: Word then puts the larger of the
	// spacing after a paragraph and the spacing before the next one
	// between them, where it else adds the two.
	htmlSpacing bool
	// widowCtl is set by \widowctrl, which turns on the widow and orphan
	// control of every paragraph, and normalWidow by \widctlpar in the
	// style Normal, the style 0, which a paragraph without \s has.
	widowCtl, normalWidow bool
	// expandBreaks is set by \expshrtn: Word then justifies a line that
	// ends in \line. word97Breaks is set by \lnbrkrule, the line breaks of
	// Word 97.
	expandBreaks, word97Breaks bool
	// hyphenation holds the settings of the automatic hyphenation, and
	// defLang is the language of the text, an LCID from \deflang, or 0.
	hyphenation hyphenation
	defLang     int

	stack []*state
	// skipped counts the groups past the limit of depth, which the
	// conversion skips.
	skipped int
	// skip is the number of characters to skip after \uN.
	skip int
	// high is a high surrogate of \uN that waits for its low surrogate.
	high rune
	// starred is set after \*, until the next control word.
	starred bool
	// styles holds the styles of the style sheet.
	styles []*styleEntry
	// shape is the shape of the current group \shpinst, and fixed the
	// images of the WordArt of the headers and the footers, which wait for
	// the element of their section.
	shape     shapeData
	fixed     []string
	fixedSeen map[string]bool

	doc     sectionProps
	section sectionProps
	row     rowDef
	// sectionNum counts the sections, and open is set while a section is
	// open.
	sectionNum int
	open       bool
	running    map[string]string
	hfNum      int
	files      int

	// pageName is the name of the page of the last section that started
	// a page, and pageSection holds its properties. A continuous section
	// stays on that page, and later is set while the open section is such
	// a section.
	pageName    string
	pageSection sectionProps
	later       bool

	// art holds the pictures of Config.ArtBorders that the conversion
	// adds to fs, and bordered is set when the open section has borders
	// of its pages.
	art      *artborder.Set
	bordered bool

	// lists holds the list table and the counters of the lists.
	lists *listTable
	// defTab is the distance of the default tab stops in twips, from
	// \deftab, or 0 for 720.
	defTab int

	infoFields map[string]string
	infoDates  map[string]*[5]int
	err        error
	deep       bool
	// done is set when the group of the file, {\rtf1 ...}, ends. The
	// bytes after it are not part of the file, and Word and LibreOffice
	// do not read them.
	done bool
}

// newConverter returns a converter of the file of d.
func newConverter(ctx context.Context, d *Document) *converter {
	c := &converter{
		d: d, ctx: ctx, lim: d.lim, log: d.log,
		lex:        lexer{data: d.data},
		body:       &target{},
		fonts:      map[int]*fontEntry{},
		colors:     []string{""},
		codePage:   "windows-1252",
		running:    map[string]string{},
		infoFields: map[string]string{},
		infoDates:  map[string]*[5]int{},
		lists:      newListTable(),
	}
	// RTF 1.9.1 gives a paper of 12240 by 15840 twips, US Letter in
	// portrait, to a file without \paperw and \paperh. The paper of the
	// program replaces that default, and the margins stay (D32).
	c.doc = sectionProps{width: 12240, height: 15840, left: 1800, right: 1800, top: 1440, bottom: 1440, header: 720, footer: 720, cols: 1, colSpace: 720}
	if p := d.cfg.Paper; p.Width > 0 && p.Height > 0 {
		c.doc.width, c.doc.height = paperTwips(p.Width), paperTwips(p.Height)
		c.doc.paper = true
	}
	c.section = c.doc
	return c
}

// paperTwips returns a side of a paper in points as twips, within the
// bounds of a page.
func paperTwips(v float32) int {
	return int(math.Round(min(max(float64(v)*20, 1440), 288000)))
}

// defaultChar returns the properties of \plain.
func (c *converter) defaultChar() charProps {
	return charProps{font: c.docFont, size: 24, fontEA: -1}
}

// defaultPara returns the properties of \pard. LibreOffice turns on the
// widow and orphan control of a paragraph only with \widctlpar, in the
// paragraph, in its style or in the style Normal, or with \widowctrl.
func (c *converter) defaultPara() paraProps {
	return paraProps{align: 'l', widow: c.widowCtl || c.normalWidow}
}

// top returns the state of the current group.
func (c *converter) top() *state {
	return c.stack[len(c.stack)-1]
}

// convert converts the file into a layout.Source.
func (c *converter) convert() (layout.Source, error) {
	c.stack = []*state{{dest: destText, chr: c.defaultChar(), par: c.defaultPara(), uc: 1, target: c.body}}
	work := 0
	for !c.done {
		t := c.lex.next()
		if t.kind == tokenEOF {
			break
		}
		work++
		if work%4096 == 0 {
			if err := c.check(); err != nil {
				return layout.Source{}, err
			}
		}
		c.token(t)
		if c.err != nil {
			return layout.Source{}, c.err
		}
	}
	for len(c.stack) > 1 {
		c.closeGroup()
	}
	c.endTarget(c.body)
	if c.sectionNum == 0 {
		// A file without text has one empty page.
		c.openSection()
		c.body.out.WriteString("<p><br/></p>")
	}
	c.closeSection()
	if err := c.check(); err != nil {
		return layout.Source{}, err
	}
	if c.deep {
		c.log.Warn("rtf: groups nest deeper than the limit and are left out", "limit", c.lim.MaxDepth)
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	out.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="UTF-8"/><title></title></head>` + "\n<body" + c.bodyLang() + ">")
	out.WriteString(c.body.out.String())
	out.WriteString("</body></html>\n")
	c.fs.Add(documentName, []byte(out.String()))
	return layout.Source{
		FS:          &c.fs,
		Documents:   []string{documentName},
		StyleSheets: []string{styleSheet, c.wordRules() + c.sheet.String()},
	}, nil
}

// wordRules returns the rule of the root element that gives the rules of
// the layout of Word of the document (D77): the justification of a line
// that ends in \line with \expshrtn, and the line breaks of Word, which
// break after a hyphen before a digit, and with \lnbrkrule do not break
// after a slash. The text of each font of Windows takes the metrics that
// Word gives it (D119).
func (c *converter) wordRules() string {
	rules := "-ivy-line-break: word"
	if c.word97Breaks {
		rules = "-ivy-line-break: word97"
	}
	rules += "; -ivy-font-metrics: win"
	if c.expandBreaks {
		rules += "; -ivy-break-justify: justify"
	}
	return "html { " + rules + " }\n"
}

// check records an error if the context ends or the document grows past
// the limit of memory.
func (c *converter) check() error {
	if c.err != nil {
		return c.err
	}
	if err := c.ctx.Err(); err != nil {
		c.err = fmt.Errorf("converting rtf: %w", err)
	} else if int64(c.body.out.Len()+c.body.para.Len()) > c.lim.MaxMemory {
		c.err = fmt.Errorf("xhtml of more than %d bytes: %w", c.lim.MaxMemory, ivy.ErrLimit)
	}
	return c.err
}

// token handles a token.
func (c *converter) token(t token) {
	switch t.kind {
	case tokenOpen:
		c.skip = 0
		if c.skipped == 0 {
			c.flushBytes(c.top())
		}
		if c.skipped > 0 || len(c.stack) >= c.lim.MaxDepth {
			if c.skipped == 0 {
				c.deep = true
			}
			c.skipped++
			return
		}
		s := *c.top()
		s.closeLink, s.kind, s.info, s.row, s.outer = false, "", "", nil, nil
		c.stack = append(c.stack, &s)
		return
	case tokenClose:
		c.skip = 0
		if c.skipped > 0 {
			c.skipped--
			return
		}
		if len(c.stack) > 1 {
			c.closeGroup()
			c.done = len(c.stack) == 1
		}
		return
	}
	if c.skipped > 0 {
		return
	}
	// The bytes of text decode with the font of the text, so a control
	// word, which can change the font, decodes them first.
	if t.kind == tokenWord {
		c.flushBytes(c.top())
	}
	if c.skip > 0 {
		switch t.kind {
		case tokenText:
			n := min(c.skip, len(t.text))
			c.skip -= n
			t.text = t.text[n:]
			if len(t.text) == 0 {
				return
			}
		default:
			c.skip--
			return
		}
	}
	s := c.top()
	switch t.kind {
	case tokenText:
		c.text(s, t.text)
	case tokenSymbol:
		c.symbol(s, t)
	case tokenWord:
		c.word(s, t)
	}
}

// text handles a run of text in the destination of s.
func (c *converter) text(s *state, b []byte) {
	switch s.dest {
	case destText:
		if !s.chr.hidden {
			s.target.bytes = append(s.target.bytes, b...)
		}
	case destFontTable:
		if s.font == nil {
			return
		}
		str := string(b)
		end := false
		if i := strings.IndexByte(str, ';'); i >= 0 {
			str, end = str[:i], true
		}
		if len(s.font.name) < 256 {
			s.font.name += str
		}
		if end {
			// The bytes of a name such as 新細明體 are in the code page of
			// its font. A name that is UTF-8 already stays as it is.
			if !utf8.ValidString(s.font.name) {
				s.font.name = c.decodeName([]byte(s.font.name), s.font)
			}
			// Windows draws a font such as Times New Roman Cyr with its
			// font, Times New Roman
			s.font.name = ivyfont.WindowsFamily(s.font.name)
		}
	case destPanose:
		if s.font != nil && len(s.font.panose) < 2*len(ivyfont.Panose{}) {
			s.font.panose += strings.TrimSpace(string(b))
		}
	case destColorTable:
		for _, ch := range b {
			if ch == ';' && len(c.colors) < 1<<16 {
				c.colors = append(c.colors, "")
			}
		}
	case destInfoText:
		if v := c.infoFields[s.info]; len(v) < 4096 {
			c.infoFields[s.info] = v + c.decode(b, s)
		}
	case destPict:
		c.pictHex(s.pict, b)
	case destLevelText:
		c.levelText(b, 0)
	case destFieldInst:
		if s.field != nil && s.field.inst.Len() < 4096 {
			s.field.inst.Write(b)
		}
	case destShapeName:
		if len(c.shape.prop) < 64 {
			c.shape.prop += string(b)
		}
	case destShapeValue:
		c.shapeValue(c.decode(b, s))
	}
}

// pictHex adds the hexadecimal digits of b to the data of a picture.
func (c *converter) pictHex(p *picture, b []byte) {
	if p == nil {
		return
	}
	for _, ch := range b {
		v := hexValue(ch)
		if v < 0 {
			continue
		}
		if int64(len(p.hex)) >= c.lim.MaxMemory {
			return
		}
		if p.half%2 == 0 {
			p.hex = append(p.hex, byte(v<<4))
		} else {
			p.hex[len(p.hex)-1] |= byte(v)
		}
		p.half++
	}
}

// symbol handles a control symbol.
func (c *converter) symbol(s *state, t token) {
	switch t.word {
	case "'":
		if len(t.text) == 1 {
			c.text(s, t.text)
		}
	case "*":
		// The next control word is a destination that the conversion
		// skips if it does not know it.
		c.starred = true
	case "~":
		c.runes(s, "\u00a0")
	case "-":
		c.runes(s, "\u00ad")
	case "_":
		c.runes(s, "\u2011")
	case "{", "}", "\\":
		c.text(s, []byte(t.word))
	case "|", ":":
	}
}

// runes writes text that is already Unicode.
func (c *converter) runes(s *state, text string) {
	if s.dest != destText || s.chr.hidden {
		switch s.dest {
		case destInfoText:
			c.infoFields[s.info] += text
		case destShapeValue:
			c.shapeValue(text)
		case destLevelText:
			for _, r := range text {
				c.levelText(nil, r)
			}
		}
		return
	}
	c.flushBytes(s)
	c.addText(s, text)
}

// flushBytes decodes the bytes of text that wait in the target of s.
func (c *converter) flushBytes(s *state) {
	t := s.target
	if t == nil || len(t.bytes) == 0 {
		return
	}
	text := c.decode(t.bytes, s)
	t.bytes = t.bytes[:0]
	c.addText(s, text)
}

// addText adds text with the properties of s to the current run.
func (c *converter) addText(s *state, text string) {
	t := s.target
	if text == "" {
		return
	}
	if t.run.Len() > 0 && t.runProps != s.chr {
		c.flushRun(t)
	}
	if t.run.Len() == 0 {
		t.runProps = s.chr
		if !t.hasFirst {
			t.first, t.hasFirst = s.chr, true
		}
	}
	t.run.WriteString(text)
}

// fontCodePage returns the label of the encoding of the font f.
func (c *converter) fontCodePage(f int) string {
	e, ok := c.fonts[f]
	if !ok {
		return c.codePage
	}
	return c.entryCodePage(e)
}

// entryCodePage returns the label of the encoding of the font entry e.
func (c *converter) entryCodePage(e *fontEntry) string {
	if e.cpg > 0 {
		if l := codePageLabel(e.cpg); l != "" {
			return l
		}
	}
	if l, ok := charsetLabels[e.charset]; ok {
		if l == "" {
			return c.codePage
		}
		return l
	}
	return c.codePage
}

// charsetLabels maps the values of \fcharset to the labels of the Encoding
// Standard. An empty label is the code page of the file.
var charsetLabels = map[int]string{
	0: "", 1: "", 2: "symbol", 77: "macintosh", 128: "shift_jis", 129: "euc-kr",
	130: "euc-kr", 134: "gbk", 136: "big5", 161: "windows-1253", 162: "windows-1254",
	163: "windows-1258", 177: "windows-1255", 178: "windows-1256", 186: "windows-1257",
	204: "windows-1251", 222: "windows-874", 238: "windows-1250", 255: "ibm866",
}

// codePageLabel returns the label of the Encoding Standard for a code page
// of Windows, or "".
func codePageLabel(cp int) string {
	if cp == 874 || cp >= 1250 && cp <= 1258 {
		return "windows-" + strconv.Itoa(cp)
	}
	switch cp {
	case 932:
		return "shift_jis"
	case 936:
		return "gbk"
	case 949:
		return "euc-kr"
	case 950:
		return "big5"
	case 10000:
		return "macintosh"
	case 866:
		return "ibm866"
	case 65001:
		return "utf-8"
	case 437, 850:
		return "windows-1252"
	}
	return ""
}

// decodeName decodes the bytes of the name of the font entry e in the
// code page of e. The name of a symbol font takes the code page of the
// file.
func (c *converter) decodeName(b []byte, e *fontEntry) string {
	label := c.entryCodePage(e)
	if label == "symbol" {
		label = c.codePage
	}
	name, ok := charset.Decode(b, label)
	if !ok {
		name, _ = charset.Decode(b, "windows-1252")
	}
	return name
}

// decode decodes bytes of text in the code page of the font of s.
func (c *converter) decode(b []byte, s *state) string {
	label := c.fontCodePage(s.chr.font)
	if label == "symbol" {
		var sb strings.Builder
		for _, ch := range b {
			sb.WriteRune(symbolRune(rune(ch)))
		}
		return sb.String()
	}
	text, ok := charset.Decode(b, label)
	if !ok {
		text, _ = charset.Decode(b, "windows-1252")
	}
	return text
}

// flushRun writes the current run of a target into its paragraph.
func (c *converter) flushRun(t *target) {
	if t.run.Len() == 0 {
		return
	}
	style := c.runStyle(t.runProps)
	lang := c.hyphenationLang(t.runProps)
	// the East Asian language selects the font of the East Asian text,
	// as in the package docx
	if strings.ContainsFunc(t.run.String(), fontdb.IsCJK) {
		if v := c.eastAsianLang(t.runProps); v != "" {
			lang = ` lang="` + attrText(v) + `"`
		}
	}
	if style != "" || lang != "" {
		t.para.WriteString(`<span` + lang)
		if style != "" {
			t.para.WriteString(` style="` + attrText(style) + c.lineMark(t.runProps, t.run.String()) + `"`)
		}
		t.para.WriteString(">")
	}
	escape(&t.para, t.run.String(), false)
	if style != "" || lang != "" {
		t.para.WriteString("</span>")
	}
	t.run.Reset()
}

// lineFont returns the font whose line a run of the text s with the
// properties p takes. Word draws East Asian text with the East Asian font
// of \dbch\af, so a run whose text is mostly East Asian takes the line of
// that font when it is a font of East Asia (eastAsianLine), as in the
// package docx. Another run takes the line of its font.
func (c *converter) lineFont(p charProps, s string) int {
	if c.eastAsianFont(p) && eastAsianText(s) && c.eastAsianLine(p.fontEA) {
		return p.fontEA
	}
	return p.font
}

// eastAsianText reports whether more than half of the bytes of s are East
// Asian characters, as in the package docx.
func eastAsianText(s string) bool {
	n := 0
	for _, r := range s {
		if fontdb.IsCJK(r) {
			n += utf8.RuneLen(r)
		}
	}
	return 2*n > len(s)
}

// closeGroup ends the current group.
func (c *converter) closeGroup() {
	s := c.top()
	c.flushBytes(s)
	c.stack = c.stack[:len(c.stack)-1]
	parent := c.top()
	switch {
	case s.dest == destPict && s.pict != nil && s.pict != parent.pict:
		c.endPicture(parent, s.pict)
	case s.kind == "nesttableprops" && s.row != nil:
		c.row = *s.row
	case s.dest == destShape && parent.dest != destShape:
		c.endShape(parent)
	case s.kind == "listtext" && s.target != parent.target:
		c.flushRun(s.target)
		c.listText(parent, s)
	case s.kind == "shptxt" && s.outer != nil:
		c.endTarget(s.target)
		c.shape = *s.outer
		c.shape.text, c.shape.hasText = s.target.out.String(), true
	case s.kind != "" && s.target != parent.target:
		c.endTarget(s.target)
		c.endNested(parent, s)
	case s.closeLink:
		c.flushBytes(parent)
		c.flushRun(parent.target)
		parent.target.para.WriteString("</a>")
	case s.dest == destFontTable && s.font != nil && s.font != parent.font:
		// A font entry in a group of its own ends here.
	case s.dest == destStyleSheet && parent.dest != destStyleSheet:
		// A paragraph without \s has the widow and orphan control of the
		// style Normal.
		normal := &state{chr: c.defaultChar(), par: c.defaultPara()}
		c.applyStyle(normal, 'p', 0)
		c.normalWidow = normal.par.widow
		parent.par.widow = parent.par.widow || c.normalWidow
	}
	if s.dest == destColorTable && parent.dest != destColorTable && len(c.colors) > 1 && c.colors[len(c.colors)-1] == "" {
		c.colors = c.colors[:len(c.colors)-1]
	}
}

// info returns what the group \info says.
func (c *converter) info() ivy.Info {
	info := ivy.Info{
		Title:   strings.TrimSpace(c.infoFields["title"]),
		Subject: strings.TrimSpace(c.infoFields["subject"]),
	}
	if a := strings.TrimSpace(c.infoFields["author"]); a != "" {
		info.Authors = []string{a}
	}
	date := func(v *[5]int) time.Time {
		if v == nil || v[0] <= 0 || v[1] < 1 || v[1] > 12 || v[2] < 1 || v[2] > 31 {
			return time.Time{}
		}
		return time.Date(v[0], time.Month(v[1]), v[2], min(max(v[3], 0), 23), min(max(v[4], 0), 59), 0, 0, time.UTC)
	}
	info.Created = date(c.infoDates["creatim"])
	info.Modified = date(c.infoDates["revtim"])
	return info
}

// unicode handles \uN.
func (c *converter) unicode(s *state, n int) {
	if n < 0 {
		n += 65536
	}
	r := rune(n)
	c.skip = s.uc
	switch {
	case utf16.IsSurrogate(r) && r < 0xdc00:
		c.high = r
		return
	case utf16.IsSurrogate(r):
		if c.high != 0 {
			r = utf16.DecodeRune(c.high, r)
		}
		c.high = 0
	default:
		c.high = 0
	}
	if s.dest == destText && s.target != nil {
		label := c.fontCodePage(s.chr.font)
		if label == "symbol" && r >= 0xf020 && r <= 0xf0ff {
			r = symbolRune(r - 0xf000)
		}
	}
	if s.dest == destFieldInst && s.field != nil {
		s.field.inst.WriteRune(r)
		return
	}
	c.runes(s, string(r))
}
