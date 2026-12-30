package msdoc

import (
	"fmt"
	"html"
	"iter"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/ebook"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// page is the size and the margins of the pages of the first section, in
// twips, 1/20 of a point.
type page struct {
	width, height            int
	top, right, bottom, left int
	// paper is the paper of the program, in points, when the section gives
	// no size, or zero. width and height hold it rounded to twips (D32).
	paper ivy.Paper
}

// letter is the page of a section that says nothing: US Letter, with the
// margins of Word 97 (MS-DOC 2.6.4).
var letter = page{width: 12240, height: 15840, top: 1440, right: 1800, bottom: 1440, left: 1800}

// defaultPage returns the page of a section that gives no size: the paper
// of the program, or the default xaPage and yaPage of the Sep of MS-DOC
// 2.6.4, US Letter in portrait. The margins of the Sep stay (D32).
func defaultPage(paper ivy.Paper) page {
	pg := letter
	if paper.Width > 0 && paper.Height > 0 {
		pg.width, pg.height = paperTwips(paper.Width), paperTwips(paper.Height)
		pg.paper = paper
	}
	return pg
}

// paperTwips returns a side of a paper in points as twips, within the
// bounds of a page.
func paperTwips(v float32) int {
	return int(math.Round(min(max(float64(v)*20, 1440), 31680)))
}

// size returns the size of the page for CSS: the paper of the program in
// exact points, which twips round, or the size in twips.
func (pg page) size() string {
	if pg.paper.Width > 0 && pg.paper.Height > 0 {
		side := func(v float32) string {
			return strconv.FormatFloat(math.Round(min(max(float64(v), 72), 1584)*100)/100, 'f', -1, 64) + "pt"
		}
		return side(pg.paper.Width) + " " + side(pg.paper.Height)
	}
	return pt(pg.width) + " " + pt(pg.height)
}

// section is a section of the document: the character where it starts,
// and its kind of break (MS-DOC 2.9.23).
type section struct {
	cp  uint32
	bkc int
}

// The kinds of the break of a section.
const (
	bkcContinuous = 0
	bkcNewPage    = 2
	bkcEvenPage   = 3
	bkcOddPage    = 4
)

// sectionList is the sections of the document, in order.
type sectionList []section

// continuous reports whether a section that is continuous starts at the
// character cp.
func (sl sectionList) continuous(cp uint32) bool {
	i := sort.Search(len(sl), func(i int) bool { return sl[i].cp >= cp })
	return i < len(sl) && sl[i].cp == cp && sl[i].bkc == bkcContinuous
}

// kind returns the kind of the break of the section that starts at the
// character cp, or bkcNewPage when no section starts there.
func (sl sectionList) kind(cp uint32) int {
	i := sort.Search(len(sl), func(i int) bool { return sl[i].cp >= cp })
	if i < len(sl) && sl[i].cp == cp {
		return sl[i].bkc
	}
	return bkcNewPage
}

// starts reports whether a section starts at the character cp.
func (sl sectionList) starts(cp uint32) bool {
	i := sort.Search(len(sl), func(i int) bool { return sl[i].cp >= cp })
	return i < len(sl) && sl[i].cp == cp
}

// sepx returns the modifiers of the section i of the PlcfSed plc of n
// sections, or nil (MS-DOC 2.8.26 and 2.9.253).
func (p *parser) sepx(plc []byte, n, i int) []byte {
	sed := plc[4*(n+1)+12*i:]
	fc := u32(sed, 2)
	word := p.s.word
	if fc == 0xFFFFFFFF || uint64(fc)+2 > uint64(len(word)) {
		return nil
	}
	cb := int(u16(word, int(fc)))
	start := int(fc) + 2
	return word[start:min(start+cb, len(word))]
}

// sedPlc returns the PlcfSed and its number of sections.
func (p *parser) sedPlc() ([]byte, int) {
	plc := p.s.part(fcPlcfSed)
	n := (len(plc) - 4) / 16
	if n < 1 {
		return nil, 0
	}
	return plc, min(n, p.lim.MaxObjects)
}

// sections reads the start and the kind of break of each section.
func (p *parser) sections() sectionList {
	plc, n := p.sedPlc()
	sl := make(sectionList, 0, n)
	for i := range n {
		sec := section{cp: u32(plc, 4*i), bkc: bkcNewPage}
		for s := range p.sectionSprms(p.sepx(plc, n, i)) {
			if s.op == sprmSBkc {
				sec.bkc = int(s.byteValue())
			}
		}
		sl = append(sl, sec)
	}
	sort.SliceStable(sl, func(i, j int) bool { return sl[i].cp < sl[j].cp })
	return sl
}

// firstPage reads the size of the pages of the first section. A section
// that gives no size takes paper, the paper of the program (D32).
func (p *parser) firstPage(paper ivy.Paper) page {
	return p.sectionPage(0, paper).page
}

// sectionPage reads the page of the section i, from the PlcfSed and its
// Sepx (MS-DOC 2.8.26 and 2.9.253): the size of its pages, its margins, the
// distances of its headers and its footers, and whether its first page has
// a header of its own. A section that gives no size takes paper, the paper
// of the program (D32).
func (p *parser) sectionPage(i int, paper ivy.Paper) sectionPage {
	def := defaultPage(paper)
	sp := sectionPage{page: def, header: 720, footer: 720, columns: 1, columnGap: 720}
	pg := &sp.page
	plc, n := p.sedPlc()
	if i >= n {
		return sp
	}
	for s := range p.sectionSprms(p.sepx(plc, n, i)) {
		v := int(uint16(s.value()))
		switch s.op {
		case sprmSXaPage:
			pg.width, pg.paper = v, ivy.Paper{}
		case sprmSYaPage:
			pg.height, pg.paper = v, ivy.Paper{}
		case sprmSDxaLeft:
			pg.left = v
		case sprmSDxaRight:
			pg.right = v
		case sprmSDyaTop:
			pg.top = int(int16(v))
		case sprmSDyaBottom:
			pg.bottom = int(int16(v))
		case sprmSDyaHdrTop:
			sp.header = v
		case sprmSDyaHdrBottom:
			sp.footer = v
		case sprmSFTitlePage:
			sp.titlePage = s.byteValue() != 0
		case sprmSFPgnRestart:
			sp.pageRestart = s.byteValue() != 0
		case sprmSPgnStart97:
			sp.pageStart = min(v, 1<<15)
		case sprmSNLnnMod:
			sp.lines.step = v
		case sprmSDxaLnn:
			sp.lines.distance = int(int16(v))
		case sprmSLnc:
			sp.lines.restart = int(s.byteValue())
		case sprmSLnnMin:
			sp.lines.min = int(int16(v))
		case sprmSCcolumns:
			// ccolM1, the number of the columns minus 1. The package takes
			// at most 16 columns, as the package docx does
			sp.columns = min(v, 15) + 1
		case sprmSDxaColumns:
			sp.columnGap = v
		case sprmSVjc:
			sp.vjc = s.byteValue()
		case sprmSBrcTop80, sprmSBrcLeft80, sprmSBrcBottom80, sprmSBrcRight80:
			sp.borders[s.op-sprmSBrcTop80] = brc80(s.operand)
		case sprmSBrcTop, sprmSBrcLeft, sprmSBrcBottom, sprmSBrcRight:
			// the size of the operand, then a Brc
			if len(s.operand) > 0 {
				sp.borders[s.op-sprmSBrcTop] = brc97(s.operand[1:])
			}
		case sprmSPgbProp:
			sp.pgbProp = v
		}
	}
	// a page must hold some text: a value out of range takes the default
	if pg.width < 1440 || pg.width > 31680 || pg.height < 1440 || pg.height > 31680 {
		pg.width, pg.height, pg.paper = def.width, def.height, def.paper
	}
	clamp := func(v, limit int) int {
		return max(0, min(abs(v), limit))
	}
	pg.left, pg.right = clamp(pg.left, pg.width/3), clamp(pg.right, pg.width/3)
	pg.top, pg.bottom = clamp(pg.top, pg.height/3), clamp(pg.bottom, pg.height/3)
	sp.header, sp.footer = clamp(sp.header, pg.height/3), clamp(sp.footer, pg.height/3)
	sp.columnGap = clamp(sp.columnGap, (pg.width-pg.left-pg.right)/max(sp.columns-1, 1))
	return sp
}

// sectionPage is the page of a section, with the distances of its header
// from the top of the paper and of its footer from the bottom, in twips,
// the numbers of its lines, the number of its columns and the space
// between them in twips, and the vertical alignment of its text.
type sectionPage struct {
	page
	header, footer int
	titlePage      bool
	// pageRestart is set when the numbers of the pages start again at
	// pageStart in the section, which is 1 when the section gives none.
	pageRestart bool
	pageStart   int
	lines       lineNumbering
	columns     int
	columnGap   int
	// vjc is the vertical alignment of the text on the pages of the
	// section, from sprmSVjc (MS-DOC 2.6.4): 0 for the top, 1 for the
	// middle, 2 to justify and 3 for the bottom.
	vjc byte
	// borders are the borders of the pages at the top, the left, the
	// bottom and the right, from sprmSBrcTop80 to sprmSBrcRight, and
	// pgbProp is the SPgbPropOperand of sprmSPgbProp (MS-DOC 2.6.4): the
	// pages that have them, and where their distances are measured from.
	borders [4]brc
	pgbProp int
}

// lineNumbering is the numbering of the lines of a section (MS-DOC 2.6.4):
// the step, nLnnMod, 0 for none, the distance of the numbers from the
// text in twips, dxaLnn, 0 for the default, when the numbers restart, lnc,
// and the first number minus 1, lnnMin.
type lineNumbering struct {
	step, distance, restart, min int
}

// The values of lnc (MS-DOC 2.9.150).
const (
	lncPerPage  = 0
	lncRestart  = 1
	lncContinue = 2
)

// css returns the value of -ivy-line-numbers of the section, or "" when
// its lines have no numbers. Word puts the numbers 0.25 inch before the
// text when dxaLnn is 0, and takes at most 100 for the step.
func (ln lineNumbering) css() string {
	if ln.step <= 0 || ln.step > 100 {
		return ""
	}
	distance := ln.distance
	if distance <= 0 || distance > 31680 {
		distance = 360
	}
	restart := "page"
	switch ln.restart {
	case lncRestart:
		restart = "section"
	case lncContinue:
		restart = "continuous"
	}
	first := min(max(ln.min, 0), 32766) + 1
	return pt(distance) + " " + strconv.Itoa(ln.step) + " " + strconv.Itoa(first) + " " + restart
}

// sectionSprms iterates over the modifiers of a section. A document of
// Word 6 or Word 95 has modifiers of one byte, which the iteration gives
// with the codes of Word 97.
func (p *parser) sectionSprms(grpprl []byte) iter.Seq[sprm] {
	if !p.s.word6 {
		return sprms(grpprl)
	}
	return word6SectionSprms(grpprl)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// pt returns a length of twips in points, for CSS.
func pt(twips int) string {
	return strconv.FormatFloat(float64(twips)/20, 'f', -1, 64) + "pt"
}

// spaceShrink is the largest part of the width of a space by which Word
// shrinks each space of a justified line, see shrinkSpaces. The spaces of
// poi/doc/bug51944.doc in Word 2024 on the Windows VM shrink by 18 % in a
// line that fits, and not by 33 % in a line that breaks earlier.
const spaceShrink = "20%"

// css returns the style sheet of the document: the page of the first
// section and the default font. The separator of the footnotes is a line
// 144 points long, as Word draws it.
//
// The root element takes the rules of the layout of Word (D77). Word keeps
// the lines of a file of Word 97 to 2003 together after a slash
// (poi/doc/53379.doc), and justifies a line that ends in a break of text
// wrapping when the Dop asks for it. Word keeps the width of the spaces of
// a justified line of such a file (poi/doc/bug50955.doc). It shrinks the
// spaces of some files of Word 95, see shrinkSpaces. Word draws no
// ligature, and breaks a word longer than the line at the end of the line
// (poi/doc/bug46610-2.doc). In a table, it breaks such a word only when
// the columns do not fit their content, see cellStyle. The last line of a
// page stays on it only when it fits, also an empty line, as Word breaks
// page 8 of poi/doc/mark-authors-table.doc (D52). Word draws the borders of
// a table row that a page breaks at the break, on both pages, so the
// tables and the cells clone their decoration.
func (p *parser) css(pg page) string {
	breakJustify := ""
	if p.expandBreaks() {
		breakJustify = "\n  -ivy-break-justify: justify;"
	}
	if p.shrinkSpaces() {
		breakJustify += "\n  -ivy-space-shrink: " + spaceShrink + ";"
	}
	breakJustify += p.hyphenationCSS()
	family := "serif"
	if st := p.styles.resolve(0, p.lim.MaxDepth); st != nil && st.stk == stkParagraph {
		if f := p.fontFamily(st.chp.ftc, st.chp.ftcEA); f != "" {
			family = f
		}
	}
	return fmt.Sprintf(`@page {
  size: %s;
  margin: %s %s %s %s;
}
html {
  font-family: %s;
  font-size: 10pt;
  tab-size: %s;
  -ivy-tab-stops: auto;
  -ivy-page-top-space: discard;
  -ivy-font-metrics: win;
  -ivy-line-break: word97;%s
  font-kerning: none;
  font-variant-ligatures: none;
}
p, h1, h2, h3, h4, h5, h6 {
  margin: 0;
  font-size: 1em;
  font-weight: normal;
  white-space: pre-wrap;
  overflow-wrap: break-word;
}
table {
  border-collapse: collapse;
  box-decoration-break: clone;
}
td {
  padding: 0;
  vertical-align: top;
  overflow-wrap: normal;
  box-decoration-break: clone;
}
td p, td h1, td h2, td h3, td h4, td h5, td h6 {
  overflow-wrap: inherit;
}
table.rtl td {
  direction: ltr;
}
.page {
  break-before: page;
}
.column {
  break-before: column;
}
.pg::before {
  content: counter(page);
}
.pgs::before {
  content: counter(pages);
}
body {
  margin: 0;
  counter-reset: note;
}
.fn {
  float: footnote;
  counter-increment: note;
  -ivy-line-rule: auto;
}
::footnote-call {
  content: counter(note);
  vertical-align: super;
  font-size: 0.65em;
  line-height: inherit;
}
::footnote-marker {
  content: none;
}
.fnref::before {
  content: counter(note);
}
.enref {
  vertical-align: super;
  font-size: 0.65em;
}
.endnotes {
  -ivy-line-numbers: none;
  margin-top: 12pt;
  border-top: 0.5pt solid black;
  padding-top: 6pt;
}
@page {
  @footnote {
    margin-top: 6pt;
    padding-top: 3pt;
    border-top: 0.5pt solid transparent;
    background: linear-gradient(black, black) border-box no-repeat;
    background-size: 144pt 0.5pt;
  }
}
`, pg.size(), pt(pg.top), pt(pg.right), pt(pg.bottom), pt(pg.left), family, pt(p.defaultTab()), breakJustify)
}

// stiLineNumber is the sti of the built-in character style Line Number,
// which Word gives the numbers of the lines.
const stiLineNumber = 40

// lineNumberFont returns the declarations of the size and the family of the
// font of the numbers of the lines, each after "; ", or "": the font of the
// style Normal, with the character style Line Number over it. The numbers
// take only the size and the family, because the paragraphs inherit the
// other properties of the section that declares the numbers.
func (p *parser) lineNumberFont() string {
	st := p.styles.resolve(0, p.lim.MaxDepth)
	if st == nil || st.stk != stkParagraph {
		return ""
	}
	c := st.chp
	for i := range p.styles.styles {
		ln := &p.styles.styles[i]
		if ln.sti != stiLineNumber || ln.stk != stkCharacter {
			continue
		}
		// a character style holds the modifiers over the font of the
		// paragraph, as in charProps
		base := c
		for s := range sprmsOf(p.s.word6, ln.chpx) {
			applyChp(&c, s, &base)
		}
		break
	}
	var s string
	if c.hps > 0 {
		s += "; font-size: " + strconv.FormatFloat(float64(c.hps)/2, 'f', -1, 64) + "pt"
	}
	if f := p.fontFamily(c.ftc, c.ftcEA); f != "" {
		s += "; font-family: " + f
		if v := p.fontCharset(c.ftc); v != "" {
			s += "; -ivy-font-charset: " + v
		}
	}
	return s
}

// lineFont returns the properties of the characters whose font and size
// the lines of the paragraph take: those of the font and the size of most
// of its text, or those of its mark when it shows no text. Word does not
// make a line of text taller for a larger mark, as the header of 5 points
// with a mark of 10 points of poi/doc/bug47958.doc shows, and the package
// docx does the same. A superscript, a subscript, hidden text and tabs do
// not count: a line of tabs has the height of the font of its mark, as the
// paragraph of two tabs of 10 points with a mark of 7 points between the
// tables of poi/doc/bug51834.doc shows (tabLine). eastAsian is true when
// most of the text of the runs of the best font is East Asian
// (eastAsianText), so that the line takes the line of its East Asian font.
func lineFont(para paragraph) (best chp, eastAsian bool) {
	type key struct {
		ftc, ftcEA, hps int
		eastAsian       bool
	}
	count := map[key]int{}
	best, most := para.mark, 0
	for _, r := range para.runs {
		if r.text == "" || r.chp.hidden || r.chp.deleted || r.chp.iss != 0 || onlyTabs(r.text) {
			continue
		}
		k := key{r.chp.ftc, r.chp.ftcEA, r.chp.hps, eastAsianText(r.text)}
		count[k] += len(r.text)
		if count[k] > most {
			best, eastAsian, most = r.chp, k.eastAsian, count[k]
		}
	}
	return best, eastAsian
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

// lineFtc returns the font whose line a run of the properties c takes.
// Word draws East Asian text with the East Asian font ftcEA, so a run of
// mostly East Asian text (eastAsian) takes the line of that font when it
// is a font of East Asia (eastAsianFont), as in the package docx. Another
// run takes the line of its font ftc.
func (p *parser) lineFtc(c chp, eastAsian bool) int {
	if eastAsian && c.ftcEA >= 0 && c.ftcEA != c.ftc && p.eastAsianFont(c.ftcEA) {
		return c.ftcEA
	}
	return c.ftc
}

// onlyTabs reports whether s holds tabs and nothing else.
func onlyTabs(s string) bool {
	return s != "" && strings.Trim(s, "\t") == ""
}

// tabLine reports whether the text of runs is tabs and nothing else. The
// tabs of such a line take no height, and the line has the height of the
// font of the mark of its paragraph (lineFont).
func tabLine(runs []run) bool {
	tabs := false
	for _, r := range runs {
		switch {
		case r.pic != nil || r.note != nil:
			return false
		case r.text == "" || r.chp.hidden || r.chp.deleted:
		case !onlyTabs(r.text):
			return false
		default:
			tabs = true
		}
	}
	return tabs
}

// fontFamily returns the font family of CSS for the font ftc, then the
// font ftcEA of the East Asian characters, or "". The layout takes a
// character that the first font does not have from the next one. When the
// program does not have the font ftc, its generic family comes before the
// font ftcEA: Word draws the text with a font of the family that the font
// table gives, and not with the East Asian font.
func (p *parser) fontFamily(ftc, ftcEA int) string {
	valid := func(i int) bool {
		return i >= 0 && i < len(p.fonts) && p.fonts[i].name != ""
	}
	var names []string
	generic := "serif"
	missing := false
	if valid(ftc) {
		names = append(names, cssFont(p.fonts[ftc].name))
		generic = p.fonts[ftc].generic
		if missing = !p.hasFont(p.fonts[ftc].name); missing {
			if sub := p.substitute(ftc); sub != "" {
				names = append(names, cssFont(sub))
			}
			names = append(names, generic)
		}
	}
	if valid(ftcEA) && (!valid(ftc) || p.fonts[ftcEA].name != p.fonts[ftc].name) {
		names = append(names, cssFont(p.fonts[ftcEA].name))
		if !valid(ftc) {
			generic = p.fonts[ftcEA].generic
		}
	}
	if len(names) == 0 {
		return ""
	}
	if missing {
		return strings.Join(names, ", ")
	}
	return strings.Join(names, ", ") + ", " + generic
}

// fontCharset returns the value of -ivy-font-charset of the font ftc: 0
// for a font that Office draws in another font, else "". Word draws Arial
// Unicode MS, which neither the program nor the Windows VM of the review
// has, in Arial whatever the charset of the font table, and its East Asian
// text in the East Asian font. The layout draws it in Arial for the
// charset 0, and in MS Gothic for the charset 128 of Excel (D104). The
// c141 probes of round 25, the c134 probes of round 24 saved by Word as
// .doc, give Arial for the charsets 0 and 128, as docx does.
func (p *parser) fontCharset(ftc int) string {
	if ftc < 0 || ftc >= len(p.fonts) {
		return ""
	}
	if _, ok := ivyfont.OfficeSubstitute(p.fonts[ftc].name); !ok {
		return ""
	}
	return "0"
}

// substitute returns the font that Word draws for the font ftc when the
// program does not have it, or "": the alternative name of the font table,
// when the program has that font or it is a font of Office, such as Times
// New Roman, else the font of wordSubstitute.
func (p *parser) substitute(ftc int) string {
	if ftc < 0 || ftc >= len(p.fonts) || p.fonts[ftc].name == "" || p.hasFont(p.fonts[ftc].name) {
		return ""
	}
	if alt := p.fonts[ftc].alt; alt != "" {
		if _, office := ivyfont.Substitute(alt); office || p.hasFont(alt) {
			return alt
		}
	}
	return p.fonts[ftc].word
}

// hasFont reports whether the fonts of the program hold the font name.
func (p *parser) hasFont(name string) bool {
	key := strings.ToLower(name)
	if v, ok := p.hasFonts[key]; ok {
		return v
	}
	if p.fontDB == nil {
		p.fontDB = fontdb.Of(p.cfg)
	}
	if p.hasFonts == nil {
		p.hasFonts = map[string]bool{}
	}
	_, ok := fontdb.Find(p.fontDB, name, 400, false)
	p.hasFonts[key] = ok
	return ok
}

// lineRatios are the heights of a single line of the fonts that documents
// use most, as a multiple of the size of the font: the ascent, the descent
// and the line gap of the font, as in the packages docx and rtf.
var lineRatios = map[string]float64{
	"calibri": 1.2207, "carlito": 1.2207, "cambria": 1.1719, "caladea": 1.1719,
	"arial": 1.1499, "liberation sans": 1.1499, "helvetica": 1.1499,
	"arial narrow": 1.1499, "nimbus sans narrow": 1.1499,
	"times new roman": 1.1499, "liberation serif": 1.1499, "times": 1.1499,
	"courier new": 1.1328, "liberation mono": 1.1328, "courier": 1.1328,
	"verdana": 1.2153, "tahoma": 1.207,
	"century gothic": 1.2261, "urw gothic": 1.2261,
	// the fonts of Windows that documents use besides, from the ascent,
	// the descent and the line gap of their hhea tables
	"arial black": 1.4102, "comic sans ms": 1.3936, "consolas": 1.1709,
	"constantia": 1.2207, "candara": 1.2207, "franklin gothic medium": 1.1338,
	"georgia": 1.1362, "impact": 1.2197, "lucida console": 1,
	"lucida sans unicode": 1.5366, "microsoft sans serif": 1.1318,
	"palatino linotype": 1.3491, "segoe ui": 1.3301, "trebuchet ms": 1.1611,
	// Word gives a line of Symbol the ascent and the descent of Symbol,
	// 1.005 em and 0.22 em, whichever font draws its characters.
	"symbol": 1.225,
}

// lineRatio returns the height of a single line of the font ftc, as a
// multiple of its size. A font that the program does not have takes the
// height of the font that Word draws for it (substitute). known is false
// for a font that neither lineRatios nor the table of the fonts of Windows
// holds, which takes 1.15. When the Dop sets fNoExtLeading, a font of the
// table of the fonts of Windows takes the height without its external
// leading (tightLine).
func (p *parser) lineRatio(ftc int) (ratio float64, known bool) {
	if ftc >= 0 && ftc < len(p.fonts) {
		if p.noExtLeading() {
			// the font that Word draws on the Windows VM, also when the
			// program has a font of the name, such as Times
			for _, name := range []string{p.fonts[ftc].name, p.substitute(ftc), p.fonts[ftc].word} {
				if r, ok := tightLine(name); ok {
					return r, true
				}
			}
		}
		if r, ok := p.fontLine(p.fonts[ftc].name); ok {
			return r, true
		}
		if word, ok := fontdb.WordEastAsian(p.fonts[ftc].name); ok {
			// the line of the East Asian font that Word draws
			return p.fontLine(word)
		}
		if r, ok := p.fontLine(p.substitute(ftc)); ok {
			return r, true
		}
	}
	return 1.15, false
}

// tightLine returns the height of a single line of the font name without
// its external leading, as a multiple of its size, and true: the
// usWinAscent and the usWinDescent of the font of the Windows VM of the
// review. A line of Times New Roman of 12 points is 13.29 points high, and
// not 13.8 (poi/doc/20-force-on-a-current-s00.doc). It returns false for a
// font that the table of the fonts of Windows does not hold.
func tightLine(name string) (float64, bool) {
	if _, ok := ivyfont.WindowsLine(name); !ok {
		return 0, false
	}
	m, _ := ivyfont.WindowsMetricsOf(name)
	if _, ok := m.EastAsianLine(); ok {
		// Word sets the line of a font of East Asia by its own rule
		return 0, false
	}
	win := int(m.WinAscent) + int(m.WinDescent)
	if m.UnitsPerEm == 0 || win <= 0 {
		return 0, false
	}
	return float64(win) / float64(m.UnitsPerEm), true
}

// fontLine returns the height of a single line of the font name, as a
// multiple of its size, and true: the height of lineRatios, else the line
// that Word gives a font of the Windows VM of the review
// (ivyfont.WindowsLine), such as 1.2207 for Corbel, else the line from
// the metrics of a font of the program that the table of the fonts of
// Windows does not hold, such as 1.362 for Noto Sans (fontdb.WordLine,
// D111). It returns false for another font.
func (p *parser) fontLine(name string) (float64, bool) {
	if r, ok := lineRatios[strings.ToLower(name)]; ok {
		return r, true
	}
	if r, ok := ivyfont.WindowsLine(name); ok {
		return r, true
	}
	if name == "" || !p.hasFont(name) {
		return 0, false
	}
	return fontdb.WordLine(p.fontDB, name)
}

// lineSpacing is the spacing of the lines of a paragraph that the package
// writes: mult times the height of a single line, and the height of a
// single line of the font of its mark, ratio, or 0 for a font that is not in
// lineRatios. mult is 0 for lines of a height in points.
type lineSpacing struct {
	mult, ratio float64
	// eastAsian is true for the line of a font of East Asia (eastAsianFont)
	eastAsian bool
}

// eastAsianFont reports whether the font ftc, or the font that Word draws
// for it (fontdb.WordEastAsian, substitute), is a font of East Asia of the Windows VM of the
// review, whose line ivyfont.WindowsMetrics.EastAsianLine gives. Word puts
// about half of the space of such a line that the font does not cover
// above its text, and the rest below, as CSS does (D111).
func (p *parser) eastAsianFont(ftc int) bool {
	if ftc < 0 || ftc >= len(p.fonts) {
		return false
	}
	word, _ := fontdb.WordEastAsian(p.fonts[ftc].name)
	for _, name := range []string{p.fonts[ftc].name, word, p.substitute(ftc)} {
		if name == "" || !ivyfont.WindowsHas(name) {
			continue
		}
		if m, ok := ivyfont.WindowsMetricsOf(name); ok {
			if _, ok := m.EastAsianLine(); ok {
				return true
			}
		}
	}
	return false
}

// eastAsianName reports whether the font name is a font of East Asia of
// the Windows VM of the review (eastAsianFont).
func eastAsianName(name string) bool {
	if name == "" || !ivyfont.WindowsHas(name) {
		return false
	}
	m, ok := ivyfont.WindowsMetricsOf(name)
	if !ok {
		return false
	}
	_, ok = m.EastAsianLine()
	return ok
}

// hangulFont returns the font that Word draws the Hangul of the text s of
// a run of the properties c with, and true, when s holds Hangul and the
// East Asian font of the run is a font of East Asia of another language
// than Korean: the Korean font of Word (fontdb.WordEastAsianLang). Word
// gives the run the line of that font, as in the packages docx and rtf
// (libreoffice/rtf/cjklist24.rtf).
func (p *parser) hangulFont(c chp, s string) (string, bool) {
	ftc := c.ftcEA
	if ftc < 0 {
		ftc = c.ftc
	}
	if ftc < 0 || ftc >= len(p.fonts) || !strings.ContainsFunc(s, func(r rune) bool { return fontdb.LangOfRune(r) == fontdb.Korean }) {
		return "", false
	}
	_, lang, ok := fontdb.ClassifyName(p.fonts[ftc].name)
	if !ok || lang == fontdb.Korean || lang == fontdb.NoLang {
		return "", false
	}
	return fontdb.WordEastAsianLang(fontdb.Korean)
}

// hangulLineHeight returns the line-height of a run whose Hangul the font
// word draws in the current paragraph, or "" for the line-height of the
// paragraph (runLineHeight). It reports false when the line of word or of
// the paragraph is not known.
func (p *parser) hangulLineHeight(word string) (string, bool) {
	sp := p.spacing
	ratio, ok := p.fontLine(word)
	if sp.mult == 0 || !ok {
		return "", false
	}
	if ratio == sp.ratio {
		return "", true
	}
	return strconv.FormatFloat(ratio*sp.mult, 'f', 4, 64), true
}

// lineMultiple returns the value of -ivy-line-multiple of the multiple v,
// with 'center' for the line of a font of East Asia.
func lineMultiple(v string, eastAsian bool) string {
	if eastAsian {
		v += " center"
	}
	return v
}

// runLineHeight returns the line-height of a run of the font ftc in the
// current paragraph, or "" for the line-height of the paragraph. Word
// gives a line the height of the tallest font in it, so a run of another
// font has the height of a line of its own font.
func (p *parser) runLineHeight(ftc int) string {
	sp := p.spacing
	if sp.mult == 0 || ftc < 0 || ftc >= len(p.fonts) || p.fonts[ftc].name == "" {
		return ""
	}
	ratio, known := p.lineRatio(ftc)
	switch {
	case known && ratio != sp.ratio:
		return strconv.FormatFloat(ratio*sp.mult, 'f', 4, 64)
	case !known && sp.mult == 1 && sp.ratio != 0:
		// a font that lineRatios does not hold has the height of its
		// ascent and its descent
		return "normal"
	}
	return ""
}

// cssFont quotes the name of a font for CSS.
func cssFont(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 {
			return -1
		}
		return r
	}, name)
	return `"` + name + `"`
}

// body converts the paragraphs into the body of an HTML document. The
// paragraphs of a table become the cells of an HTML table. A table inside a
// table becomes a table in its cell. The paragraphs of a frame
// become a block, see writeFrame. section, when it is not nil, is called
// before each paragraph, and can end the table or the frame and write the
// start of a section.
func (p *parser) body(paras []paragraph, section func(b *strings.Builder, para paragraph, closeTable func())) string {
	var b strings.Builder
	var (
		rows  []tableRow
		cells []string
		cell  strings.Builder
		// frame holds the paragraphs of the frame of the properties
		// framePap.
		frame    strings.Builder
		framePap *pap
		// rowKeep is 1 while each paragraph of the row keeps with the
		// next one, -1 after one that does not, and 0 before the first
		rowKeep int
	)
	// nested holds the paragraphs of a table in the current cell, whose
	// level of nesting is one less, which flushNested writes in the cell.
	var nested []paragraph
	flushNested := func() {
		if len(nested) > 0 {
			cell.WriteString(p.body(nested, nil))
			nested = nil
		}
	}
	closeTable := func() {
		flushNested()
		if cell.Len() > 0 {
			cells = append(cells, p.cellHTML(&cell))
			cell.Reset()
		}
		if len(cells) > 0 {
			rows = append(rows, tableRow{cells: cells})
			cells = nil
		}
		writeTable(&b, rows, p.page, p.marginTop())
		rows = nil
	}
	closeFrame := func() {
		if framePap != nil {
			p.writeFrame(&b, *framePap, frame.String())
			frame.Reset()
			framePap = nil
		}
	}
	closeBlocks := func() {
		closeTable()
		closeFrame()
	}
	paras = slices.Clone(paras)
	autoSpacing(paras)
	p.joinBoxes(paras)
	for _, para := range paras {
		// a section starts between the rows of a table at the earliest
		if section != nil && len(cells) == 0 && cell.Len() == 0 {
			section(&b, para, closeBlocks)
		}
		if !para.pap.inTable {
			closeTable()
			if !para.pap.framed {
				closeFrame()
				p.flow = section != nil
				p.writeParagraph(&b, para)
				p.flow = false
				continue
			}
			// the paragraphs of the same frame properties share a frame
			if framePap != nil && !sameFrame(*framePap, para.pap) {
				closeFrame()
			}
			if framePap == nil {
				pp := para.pap
				framePap = &pp
				if para.pageBreak || para.pap.pageBreak {
					// a block that floats does not break the page, so
					// the page breaks before the frame
					b.WriteString(`<div class="page"></div>`)
					para.pageBreak, para.pap.pageBreak = false, false
				}
			}
			p.writeParagraph(&frame, para)
			continue
		}
		closeFrame()
		if para.pap.itap >= 2 {
			// a paragraph of a table in a cell, one level down
			q := para
			q.pap.itap--
			switch {
			case q.pap.innerTtp:
				q.pap.ttp, q.pap.innerTtp, q.end = true, false, 0x07
			case q.pap.innerCell:
				q.pap.innerCell, q.end = false, 0x07
			}
			nested = append(nested, q)
			continue
		}
		afterNested := len(nested) > 0
		flushNested()
		if para.pap.ttp && para.end == 0x07 {
			// the mark of the end of a row, with the properties of the row
			cell.Reset()
			rows = append(rows, tableRow{cells: cells, tap: para.pap.tap, keepNext: rowKeep == 1})
			cells, rowKeep = nil, 0
			continue
		}
		if para.pap.innerTtp {
			continue
		}
		switch {
		case !para.pap.keepNext:
			rowKeep = -1
		case rowKeep == 0:
			rowKeep = 1
		}
		// The empty mark of the end of a cell after a table in the cell
		// takes no line, as in Word and LibreOffice (page 1 of
		// poi/doc/bug51890.doc).
		if !afterNested || para.end != 0x07 || len(para.runs) > 0 {
			inCell := p.inCell
			p.inCell = true
			p.writeParagraph(&cell, para)
			p.inCell = inCell
		}
		if para.end == 0x07 && para.pap.itap <= 1 {
			cells = append(cells, p.cellHTML(&cell))
			cell.Reset()
		}
	}
	closeBlocks()
	return b.String()
}

// cellHTML returns the HTML of a cell of a table. A cell with a shape that
// it places holds its paragraphs in a block that the shape takes its
// place from (cellPlaced).
func (p *parser) cellHTML(cell *strings.Builder) string {
	if !p.cellShapes {
		return cell.String()
	}
	p.cellShapes = false
	return `<div style="position: relative">` + cell.String() + "</div>"
}

// cellPlaced returns the style of a shape of w by h points that its cell
// places, in front of the text or behind it, as Word places a shape of a
// cell with fLayoutInCell. Its place and its alignments are from the cell
// and not from the page or the margin, and the top, the inside and the
// outside are the top of the cell.
func cellPlaced(f *floating, w, h float64) []string {
	style := []string{"position: absolute"}
	switch f.alignH {
	case 1:
		style = append(style, "left: 0")
	case 2:
		style = append(style, "left: 50%", "margin-left: "+num(-w/2)+"pt")
	case 3:
		style = append(style, "right: 0")
	default:
		style = append(style, "left: "+num(float64(f.left)/20)+"pt")
	}
	switch f.alignV {
	case 1, 4, 5:
		style = append(style, "top: 0")
	case 2:
		style = append(style, "top: 50%", "margin-top: "+num(-h/2)+"pt")
	case 3:
		style = append(style, "bottom: 0")
	default:
		style = append(style, "top: "+num(float64(f.top)/20)+"pt")
	}
	if f.behind {
		style = append(style, "z-index: -1")
	}
	return style
}

// boxStyle returns the declarations of the spacing before and after the
// paragraph, and of its borders and its shading. Word draws one box around
// the paragraphs of a group, see joinBoxes: the top border on the first,
// the bottom border on the last, and the border between paragraphs on the
// top of each other one. The spacing between the paragraphs of a group is
// in the box. The spacing before is a padding when Word adds it to the
// spacing after the paragraph before, which is a margin, but not before a
// border or a shading, which starts below the spacing, as in
// libreoffice/doc/tdf123433-fill-style-stop.doc.
func (p *parser) boxStyle(para paragraph) []string {
	pp := para.pap
	sides := paraSides(para)
	boxed := pp.shading.set
	for _, br := range sides {
		boxed = boxed || !br.none()
	}
	before, after := 0, 0
	if pp.before > 0 && pp.before < 14400 {
		before = pp.before
	}
	if pp.after > 0 && pp.after < 14400 {
		after = pp.after
	}
	p.paraBefore = 0
	if !para.joinPrev {
		p.paraBefore = float64(before) / 20
	}
	var style []string
	switch top := sides[sideTop]; {
	case para.joinPrev:
		if v := para.gapBefore + brcSpace(top); v > 0 {
			style = append(style, "padding-top: "+pt(v))
		}
	case !top.none():
		style = append(style, "padding-top: "+pt(brcSpace(top)))
		if before > 0 {
			style = append(style, "margin-top: "+pt(before))
		}
	case before > 0 && p.addSpacing && !boxed:
		style = append(style, "padding-top: "+pt(before))
	case before > 0:
		style = append(style, "margin-top: "+pt(before))
	}
	switch bottom := sides[sideBottom]; {
	case para.joinNext:
		if after > 0 {
			style = append(style, "padding-bottom: "+pt(after))
		}
	case !bottom.none():
		style = append(style, "padding-bottom: "+pt(brcSpace(bottom)))
		if after > 0 {
			style = append(style, "margin-bottom: "+pt(after))
		}
	case after > 0:
		style = append(style, "margin-bottom: "+pt(after))
	}
	for k, br := range sides {
		if br.none() {
			continue
		}
		side := [4]string{"top", "left", "bottom", "right"}[k]
		style = append(style, "border-"+side+": "+br.cssOf(br.paraWidth()))
		if lines, _ := br.lines(); lines != "" {
			style = append(style, "-ivy-border-"+side+"-lines: "+lines)
		}
		if k == sideLeft || k == sideRight {
			style = append(style, "padding-"+side+": "+pt(brcSpace(br)))
		}
	}
	if pp.shading.set {
		style = append(style, fmt.Sprintf("background-color: #%06x", pp.shading.color))
	}
	return style
}

// paraSides returns the borders that the paragraph draws at the top, the
// left, the bottom and the right. A paragraph that joins the box of the
// paragraph before it has the border between paragraphs at the top, and
// one that joins the box of the paragraph after it has no border at the
// bottom. The bar is at the left of a paragraph without a border there.
func paraSides(para paragraph) [4]brc {
	b := para.pap.borders
	sides := [4]brc{b[sideTop], b[sideLeft], b[sideBottom], b[sideRight]}
	if para.joinPrev {
		sides[sideTop] = b[sideBetween]
	}
	if para.joinNext {
		sides[sideBottom] = brc{}
	}
	if sides[sideLeft].none() {
		sides[sideLeft] = b[sideBar]
	}
	return sides
}

// paraEdges returns the widths in twips of the borders at the left and at
// the right of the paragraph, with their distances from the text, or 0 for
// a side without a border. Word draws them outside the indents.
func paraEdges(para paragraph) (left, right int) {
	sides := paraSides(para)
	edge := func(br brc) int {
		if br.none() {
			return 0
		}
		return int(math.Round(br.paraWidth()*20)) + brcSpace(br)
	}
	return edge(sides[sideLeft]), edge(sides[sideRight])
}

// brcSpace returns the distance of the border br from the text in twips,
// or 0 for no border.
func brcSpace(br brc) int {
	if br.none() {
		return 0
	}
	return 20 * br.space
}

// joinBoxes sets the fields joinPrev, joinNext and gapBefore of the
// paragraphs that share one box of borders with the paragraph before or
// after them. Word groups the paragraphs that follow each other with the
// same borders, of which one at least draws a line, or with the same
// shading and no border, and the same indents:
// in the same cell, or out of the tables in the same frame or out of the
// frames. gapBefore is the spacing between two paragraphs of a group, in
// the box: the spacing after the first one and the spacing before the
// second one, or the larger of the two without addSpacing.
func (p *parser) joinBoxes(paras []paragraph) {
	for i := 1; i < len(paras); i++ {
		a, b := &paras[i-1], &paras[i]
		bordered := false
		for _, br := range b.pap.borders {
			bordered = bordered || !br.none()
		}
		// paragraphs with the same shading and no border share a box of
		// shading too, as in the package docx
		shaded := !bordered && b.pap.shading.set && a.pap.shading == b.pap.shading
		if !bordered && !shaded || a.pap.borders != b.pap.borders || a.pap.left != b.pap.left || a.pap.right != b.pap.right ||
			a.end == 0x07 || a.pap.ttp || b.pap.ttp || a.pap.inTable != b.pap.inTable || a.pap.itap != b.pap.itap ||
			a.pap.framed != b.pap.framed || a.pap.framed && !sameFrame(a.pap, b.pap) ||
			b.pageBreak || b.pap.pageBreak || b.columnBreak {
			continue
		}
		a.joinNext, b.joinPrev = true, true
		before := 0
		if b.pap.before > 0 && b.pap.before < 14400 {
			before = b.pap.before
		}
		if !p.addSpacing && a.pap.after > 0 && a.pap.after < 14400 {
			before = max(before-a.pap.after, 0)
		}
		b.gapBefore = before
	}
}

// autoSpacing gives the paragraphs with the automatic spacing of HTML,
// sprmPFDyaBeforeAuto and sprmPFDyaAfterAuto, 14 points of spacing in
// place of dyaBefore and dyaAfter (MS-DOC 2.6.3), as Word does and as the
// package docx does. The first paragraph of the text or of a cell has none
// before, the last paragraph of a cell none after, and two paragraphs of
// lists none between them. The spacing collapses with the spacing of the
// paragraph before it unless Word adds them (addsSpacing). The rules
// around the text of poi/doc/bug51890.doc show it.
func autoSpacing(paras []paragraph) {
	const auto = 280
	cellEnd := func(pp paragraph) bool {
		return pp.end == 0x07 || pp.pap.innerCell || pp.pap.innerTtp || pp.pap.ttp
	}
	for i := range paras {
		pp := &paras[i].pap
		if pp.autoBefore {
			pp.before = auto
			if i == 0 {
				pp.before = 0
			} else if prev := paras[i-1]; cellEnd(prev) || prev.pap.itap < pp.itap ||
				prev.pap.ilfo > 0 && pp.ilfo > 0 {
				pp.before = 0
			}
		}
		if pp.autoAfter {
			pp.after = auto
			if cellEnd(paras[i]) || i+1 < len(paras) && paras[i+1].pap.ilfo > 0 && pp.ilfo > 0 {
				pp.after = 0
			}
		}
	}
}

// writeParagraph writes one paragraph: its tag, its style and its runs.
func (p *parser) writeParagraph(b *strings.Builder, para paragraph) {
	// the notes and the text boxes of the paragraph are not in the flow
	flow := p.flow
	p.flow = false
	tag := "p"
	if level := p.styles.heading(para.pap.istd); level > 0 {
		tag = "h" + strconv.Itoa(min(level, 6))
	}
	var style []string
	if p.inline {
		// a paragraph of a footnote is in the paragraph of its reference
		tag = "span"
		style = append(style, "display: block", "white-space: pre-wrap")
	}
	// a text box, or a group with text boxes, goes before the paragraph of
	// its anchor, and floats from there. A paragraph that holds only
	// objects that float has the line of its mark, as in Word. A block
	// that floats does not break the page, so the page breaks before it,
	// as the text box of page 6 of
	// libreoffice/doc/tdf36117-vertical-adjustment.doc
	if !p.inline && slices.ContainsFunc(para.runs, func(r run) bool { return r.drawn != nil && r.drawn.block() }) {
		switch {
		case para.pageBreak || para.pap.pageBreak || para.columnBreak && p.columns <= 1:
			b.WriteString(`<div class="page"></div>`)
			para.pageBreak, para.pap.pageBreak, para.columnBreak = false, false, false
		case para.columnBreak:
			b.WriteString(`<div class="column"></div>`)
			para.columnBreak = false
		}
	}
	empty := true
	for _, r := range para.runs {
		switch {
		case r.drawn != nil && r.drawn.block():
			if !p.inline {
				p.writeDrawn(b, r.drawn)
			}
		case r.drawn != nil:
		default:
			empty = false
		}
	}
	jc := para.pap.jc
	if para.pap.framed && !para.pap.inTable && para.pap.dxaWidth == 0 {
		// a frame of the width of its text at the center or at the right
		// of the column holds its text there, which the alignment of the
		// text gives, see writeFrame
		switch para.pap.dxaAbs {
		case dxaAbsCenter:
			jc = 1
		case dxaAbsRight, dxaAbsOutside:
			jc = 2
		}
	}
	switch jc {
	case 1:
		style = append(style, "text-align: center")
	case 2:
		style = append(style, "text-align: right")
	case 3, 4, 5:
		style = append(style, "text-align: justify")
	}
	// a negative indent moves the text into the margin of the page or the
	// padding of the cell, as in Word. A border at the left or at the
	// right is outside the indent, at its distance from the text
	edgeLeft, edgeRight := paraEdges(para)
	if left := para.pap.left - edgeLeft; left != 0 && abs(left) < 14400 {
		style = append(style, "margin-left: "+pt(left))
	}
	if right := para.pap.right - edgeRight; right != 0 && abs(right) < 14400 {
		style = append(style, "margin-right: "+pt(right))
	}
	if para.pap.first != 0 && abs(para.pap.first) < 14400 {
		style = append(style, "text-indent: "+pt(para.pap.first))
	}
	style = append(style, p.boxStyle(para)...)
	// a single line of Word has the ascent, the descent and the line gap
	// of the font of the line (lineFont). The layout leaves out the line
	// gap
	line, lineEA := lineFont(para)
	lineFtc := p.lineFtc(line, lineEA)
	ratio, known := p.lineRatio(lineFtc)
	size := 10.0
	if line.hps > 0 {
		size = float64(line.hps) / 2
	}
	spacing := lineSpacing{mult: 1, ratio: ratio, eastAsian: p.eastAsianFont(lineFtc)}
	switch pp := para.pap; {
	case pp.lineMult > 0:
		style = append(style, "line-height: "+strconv.FormatFloat(ratio*pp.lineMult, 'f', 3, 64))
		// Word puts the line gap of a single line above its text, and
		// the extra space of the lines below it
		multiple := lineMultiple(strconv.FormatFloat(pp.lineMult, 'f', 3, 64), spacing.eastAsian)
		if flow && pp.lineMult > 1 {
			// the last line of a page of the main document can pass the
			// bottom of the page by that extra space, as in the package
			// docx
			multiple += " last"
		}
		style = append(style, "-ivy-line-multiple: "+multiple)
		spacing.mult = pp.lineMult
	case pp.lineExact > 0:
		// the runs of a line of an exact height do not change it (D77)
		style = append(style, "line-height: "+pt(pp.lineExact), "-ivy-line-rule: exact")
		spacing.mult = 0
	case pp.lineAtLeast > 0 && float64(pp.lineAtLeast)/20 > ratio*size:
		style = append(style, "line-height: "+pt(pp.lineAtLeast))
		spacing.mult = 0
	case known:
		style = append(style, "line-height: "+strconv.FormatFloat(ratio, 'f', 4, 64))
		style = append(style, "-ivy-line-multiple: "+lineMultiple("1", spacing.eastAsian))
	default:
		spacing.ratio = 0
	}
	marker, mc, numbered := p.marker(para.pap.ilfo, para.pap.ilvl, para.mark)
	if v := p.tabStops(para.pap, numbered && strings.HasSuffix(marker, "\t")); v != "" {
		style = append(style, "-ivy-tab-stops: "+v)
	}
	// the paragraph has the font of its line, so that the strut of its
	// lines is not taller than the lines of Word
	if hps := line.hps; hps > 0 {
		style = append(style, "font-size: "+strconv.FormatFloat(float64(hps)/2, 'f', -1, 64)+"pt")
	}
	if f := p.fontFamily(line.ftc, line.ftcEA); f != "" {
		style = append(style, "font-family: "+f)
		if v := p.fontCharset(line.ftc); v != "" {
			style = append(style, "-ivy-font-charset: "+v)
		}
	}
	if para.pap.noLineNumb {
		style = append(style, "-ivy-line-numbers: none")
	}
	if para.pap.keepNext && !para.pap.inTable {
		style = append(style, "break-after: avoid")
	}
	if para.pap.keep && !para.pap.inTable {
		style = append(style, "break-inside: avoid")
	}
	if (para.pap.noWidow || para.pap.inTable) && !para.pap.keep {
		// Word does not control the widows and the orphans in a cell: a
		// paragraph of three lines of poi/doc/53379.doc leaves one line
		// for the next page
		style = append(style, "orphans: 1", "widows: 1")
	}
	if para.pap.noAutoHyph && p.autoHyphen() {
		style = append(style, "hyphens: manual")
	}
	b.WriteString("<" + tag)
	switch {
	case para.pageBreak || para.pap.pageBreak:
		b.WriteString(` class="page"`)
	case para.columnBreak && p.columns > 1:
		b.WriteString(` class="column"`)
	case para.columnBreak:
		// Word starts a new page at a column break of a section of one
		// column
		b.WriteString(` class="page"`)
	}
	if len(style) > 0 {
		b.WriteString(` style="` + html.EscapeString(strings.Join(style, "; ")) + `"`)
	}
	b.WriteString(">")
	if numbered {
		prev := p.spacing
		p.spacing = spacing
		p.writeRun(b, run{text: marker, chp: mc})
		p.spacing = prev
	}
	// a footnote writes its paragraphs within this one
	prevLine, prevTabs, prevSpacing := p.pictureLine, p.tabLine, p.spacing
	p.pictureLine, p.spacing = !numbered && pictureLine(para.runs), spacing
	p.tabLine = !numbered && spacing.mult > 0 && tabLine(para.runs)
	for i, r := range para.runs {
		p.joinBorder = [2]bool{i > 0 && joinsBorder(para.runs[i-1], r), i+1 < len(para.runs) && joinsBorder(r, para.runs[i+1])}
		p.writeRun(b, r)
	}
	p.joinBorder = [2]bool{}
	if !empty && endsWithBreak(para.runs) {
		// the line of the mark after a break has the font of the mark,
		// and only that line does, as in the package docx
		b.WriteString(p.markLine(para.mark, line))
	}
	p.pictureLine, p.tabLine, p.spacing = prevLine, prevTabs, prevSpacing
	if empty || endsWithBreak(para.runs) {
		// an empty paragraph has the line of the font of its mark. A line
		// break at the end of a paragraph starts a line of its own in
		// Word, which a break at the end of a block of HTML does not
		b.WriteString("<br>")
	}
	b.WriteString("</" + tag + ">\n")
}

// markLine returns the HTML of the line that holds only the mark of a
// paragraph, after a break at its end. The mark has the properties mark,
// and the lines of the paragraph have the font line. Word gives the mark
// its own font on that line, and a line with text does not count the mark,
// as round 21 of the review measured in Word (D119). markLine returns ""
// when the mark has the font and the size of the line.
func (p *parser) markLine(mark, line chp) string {
	if mark.hps <= 0 || mark.hps == line.hps && mark.ftc == line.ftc {
		return ""
	}
	style := []string{"font-size: " + strconv.FormatFloat(float64(mark.hps)/2, 'f', -1, 64) + "pt"}
	if f := p.fontFamily(mark.ftc, mark.ftcEA); f != "" {
		style = append(style, "font-family: "+f)
		if v := p.fontCharset(mark.ftc); v != "" {
			style = append(style, "-ivy-font-charset: "+v)
		}
	}
	if v := p.runLineHeight(mark.ftc); v != "" {
		style = append(style, "line-height: "+v)
	}
	// the layout gives an empty inline element no line, so a zero width
	// space holds the line of the font of the mark
	return `<span style="` + html.EscapeString(strings.Join(style, "; ")) + "\">\u200b</span>"
}

// endsWithBreak reports whether the last text of runs ends with a line
// break.
func endsWithBreak(runs []run) bool {
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		switch {
		case r.drawn != nil:
			continue
		case r.pic != nil || r.note != nil || r.noteMark:
			return false
		case r.text != "":
			return strings.HasSuffix(r.text, "\n")
		}
	}
	return false
}

// pictureLine reports whether the runs of a paragraph hold a picture in
// the line and no text other than spaces.
func pictureLine(runs []run) bool {
	pictures := false
	for _, r := range runs {
		switch {
		case r.pic != nil:
			pictures = true
		case r.drawn != nil:
		case r.note != nil || strings.TrimSpace(r.text) != "":
			return false
		}
	}
	return pictures
}

// tabLeaders maps the tlc of a tab stop to the text that fills the tab
// (the TBD of MS-DOC).
var tabLeaders = [8]string{1: ".", 2: "-", 3: "_", 4: "_", 5: "\\b7"}

// tabStops returns the value of -ivy-tab-stops of a paragraph with the
// properties pp, or "" for the default stops. The hanging indent is a stop
// too, as in Word. A paragraph of a list whose number a tab follows has
// the tab stop of the list instead, if its level gives one, as Word puts
// the text after the number there.
func (p *parser) tabStops(pp pap, numbered bool) string {
	stops := make([]tabStop, 0, len(pp.tabs)+1)
	listTab := false
	for _, t := range pp.tabs {
		switch t.jc {
		case tabList:
			listTab = true
			t.jc = tabLeft
		case tabLeft, tabCenter, tabRight, tabDecimal:
		default:
			// a bar is a line, not a stop
			continue
		}
		if t.pos > 0 && t.pos < 31680 {
			stops = append(stops, t)
		}
	}
	if pp.first < 0 && pp.left > 0 && pp.left < 31680 && p.hangingTab() && (!numbered || !listTab) {
		k, found := slices.BinarySearchFunc(stops, pp.left, func(t tabStop, pos int) int { return t.pos - pos })
		if !found {
			stops = slices.Insert(stops, k, tabStop{pos: pp.left})
		}
	}
	if len(stops) == 0 {
		return ""
	}
	var b strings.Builder
	for i, t := range stops {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(pt(t.pos))
		b.WriteString([...]string{" left", " center", " right", " decimal"}[t.jc])
		if l := tabLeaders[t.tlc]; l != "" {
			b.WriteString(" '" + l + "'")
		}
	}
	return b.String()
}

// writeRun writes a run of text in a span with its character properties,
// or the image of a picture.
func (p *parser) writeRun(b *strings.Builder, r run) {
	switch {
	case r.drawn != nil:
		if !r.drawn.block() {
			p.writeDrawn(b, r.drawn)
		}
		return
	case r.note != nil:
		p.writeNote(b, r.note)
		return
	}
	if r.pic != nil {
		b.WriteString(`<img src="` + html.EscapeString(r.pic.name) + `" alt=""`)
		switch pad := r.pic.pad; {
		case r.pic.rule > 0 && r.pic.width > 0:
			// a horizontal rule is as wide as its part of the width of
			// the text of the page, and its alignment places it in the
			// line, past the ends of the line when it is wider
			w := r.pic.width
			if pg := p.page; pg.width > pg.left+pg.right {
				w = r.pic.rule * float64(pg.width-pg.left-pg.right) / 20
			}
			left := fmt.Sprintf("calc(50%% - %.2fpt)", w/2+pad)
			switch r.pic.ruleAlign {
			case 0:
				left = fmt.Sprintf("-%.2fpt", pad)
			case 2:
				left = fmt.Sprintf("calc(100%% - %.2fpt)", w+pad)
			}
			fmt.Fprintf(b, ` style="width: %.2fpt; height: %.2fpt; margin: -%.2fpt -%.2fpt -%.2fpt %s"`, w+2*pad, r.pic.height+2*pad, pad, pad, pad, left)
		case r.pic.width > 0 && pad == 0 && r.chp.hpsPos != 0:
			// the picture of sprmCHpsPos goes up or down from the
			// baseline, as the equations of
			// poi/doc/20-force-on-a-current-s00.doc, which Word lowers by
			// 2 and 4 points into the descent of their lines
			fmt.Fprintf(b, ` style="width: %.2fpt; height: %.2fpt; vertical-align: %s"`, r.pic.width, r.pic.height, pt(10*r.chp.hpsPos))
		case pad > 0:
			// the object of a shape is larger than the shape by its bleed,
			// which takes no room in the line
			fmt.Fprintf(b, ` style="width: %.2fpt; height: %.2fpt; margin: -%.2fpt"`, r.pic.width+2*pad, r.pic.height+2*pad, pad)
		case r.pic.width > 0 && p.pictureLine:
			// Word ends a line of pictures at the bottom of the pictures,
			// without the descent of the text below them
			fmt.Fprintf(b, ` style="width: %.2fpt; height: %.2fpt; vertical-align: text-bottom"`, r.pic.width, r.pic.height)
		case r.pic.width > 0:
			fmt.Fprintf(b, ` style="width: %.2fpt; height: %.2fpt"`, r.pic.width, r.pic.height)
		}
		b.WriteString("/>")
		return
	}
	var style []string
	c := r.chp
	if c.bold {
		style = append(style, "font-weight: bold")
	}
	if c.italic {
		style = append(style, "font-style: italic")
	}
	var deco []string
	if c.underline {
		deco = append(deco, "underline")
	}
	if c.strike {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		style = append(style, "text-decoration: "+strings.Join(deco, " "))
	}
	if c.caps {
		style = append(style, "text-transform: uppercase")
	} else if c.smallCaps {
		style = append(style, "font-variant-caps: small-caps")
	}
	if c.hps > 0 {
		size := strconv.FormatFloat(float64(c.hps)/2, 'f', -1, 64) + "pt"
		if c.iss == 1 || c.iss == 2 {
			size = strconv.FormatFloat(float64(c.hps)/3, 'f', 1, 64) + "pt"
		}
		style = append(style, "font-size: "+size)
	}
	// Word raises or lowers the text within the line, which does not grow
	switch c.iss {
	case 1:
		style = append(style, "vertical-align: super", "line-height: 0")
	case 2:
		style = append(style, "vertical-align: sub", "line-height: 0")
	default:
		if p.tabLine {
			style = append(style, "line-height: 0")
			break
		}
		ftc := p.lineFtc(c, eastAsianText(r.text))
		v := p.borderLineHeight(c)
		eastAsian := p.eastAsianFont(ftc)
		// Hangul takes the line of the Korean font of Word, also when it
		// is the line of the paragraph, and not the line of the font of
		// the run, as in the packages docx and rtf
		korean := false
		if word, ok := p.hangulFont(c, r.text); ok && v == "" {
			v, korean = p.hangulLineHeight(word)
			eastAsian = eastAsianName(word)
		}
		if v == "" && !korean {
			v = p.runLineHeight(ftc)
		}
		if v != "" {
			style = append(style, "line-height: "+v)
		}
		if sp := p.spacing; sp.mult > 0 && sp.ratio != 0 && eastAsian != sp.eastAsian {
			style = append(style, "-ivy-line-multiple: "+lineMultiple(strconv.FormatFloat(sp.mult, 'f', 3, 64), !sp.eastAsian))
		}
	}
	if c.hpsPos != 0 && c.iss != 1 && c.iss != 2 {
		// the text of sprmCHpsPos goes up or down from the baseline
		style = append(style, "vertical-align: "+pt(10*c.hpsPos))
	}
	style = append(style, p.borderStyle(c)...)
	if c.spacing != 0 {
		style = append(style, "letter-spacing: "+pt(c.spacing))
	}
	size := c.hps
	if size == 0 {
		size = 20
	}
	if c.hpsKern > 0 && size >= c.hpsKern {
		// Word kerns only the text of sprmCHpsKern, from its size up
		style = append(style, "font-kerning: normal")
	}
	if c.hasColor {
		style = append(style, fmt.Sprintf("color: #%06x", c.color))
	}
	if c.hasHighlight {
		style = append(style, fmt.Sprintf("background-color: #%06x", c.highlight))
	}
	if f := p.fontFamily(c.ftc, c.ftcEA); f != "" {
		style = append(style, "font-family: "+f)
		if v := p.fontCharset(c.ftc); v != "" {
			style = append(style, "-ivy-font-charset: "+v)
		}
	}
	text := html.EscapeString(p.symbolText(c.ftc, r.text))
	if r.noteMark {
		text = p.mark
	}
	color := "#000000"
	if c.hasColor {
		color = fmt.Sprintf("#%06x", c.color)
	}
	text = strings.NewReplacer("\n", "<br>", string(runePage), `<span class="pg"></span>`,
		string(runePages), `<span class="pgs"></span>`, string(notdefRune), notdefBox,
		string(runeBox), checkBoxSVG(color, false), string(runeBoxChecked), checkBoxSVG(color, true)).Replace(text)
	// the East Asian language selects the font of the East Asian text,
	// as in the package docx
	lang := ""
	if c.lidEA != 0 && strings.ContainsFunc(r.text, fontdb.IsCJK) {
		if v := ebook.LCIDLanguage(uint32(c.lidEA)); v != "" {
			lang = ` lang="` + html.EscapeString(v) + `"`
		}
	}
	if len(style) == 0 && lang == "" {
		b.WriteString(text)
		return
	}
	b.WriteString(`<span` + lang)
	if len(style) > 0 {
		b.WriteString(` style="` + html.EscapeString(strings.Join(style, "; ")) + `"`)
	}
	b.WriteString(">")
	b.WriteString(text)
	b.WriteString("</span>")
}

// borderStyle returns the declarations of the border of the characters c
// of a run, or nil. Word draws the border around a single line of the
// font, at the distance br.space from it. The layout gives the content of
// an inline box the height of the font size, in the middle of the line,
// so the padding at the top and at the bottom holds the rest of the
// single line. Word draws one border around the runs of the same border,
// so the border has no side where joinBorder joins it to the run before
// or after it.
func (p *parser) borderStyle(c chp) []string {
	br := c.border
	if br.none() {
		return nil
	}
	ratio, _ := p.lineRatio(c.ftc)
	size := 10.0
	if c.hps > 0 {
		size = float64(c.hps) / 2
	}
	space := float64(br.space)
	style := []string{"border: " + br.css(),
		"padding: " + num((ratio-1)/2*size+space) + "pt " + num(space) + "pt"}
	if lines, _ := br.lines(); lines != "" {
		for _, side := range [...]string{"top", "right", "bottom", "left"} {
			style = append(style, "-ivy-border-"+side+"-lines: "+lines)
		}
	}
	if p.joinBorder[0] {
		style = append(style, "border-left: none", "padding-left: 0")
	}
	if p.joinBorder[1] {
		style = append(style, "border-right: none", "padding-right: 0")
	}
	return style
}

// checkBoxSVG returns the check box of a form field in the color color:
// Word draws a square of the size of the text, with a cross in it when
// the box is checked, as in the package docx.
func checkBoxSVG(color string, checked bool) string {
	s := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" style="width: 0.9em; height: 0.9em; vertical-align: -0.1em">` +
		`<rect x="0.3" y="0.3" width="9.4" height="9.4" fill="none" stroke="` + color + `" stroke-width="0.6"/>`
	if checked {
		s += `<path d="M0.3 0.3L9.7 9.7M9.7 0.3L0.3 9.7" stroke="` + color + `" stroke-width="0.6"/>`
	}
	return s + "</svg>"
}

// borderLineHeight returns the line-height of a run of the characters c
// with a border, or "" for a run without a border. Word makes the line of
// such a run higher by the width of the border and its distance from the
// text, above and below the text. A line of an exact height or of a least
// height keeps its height.
func (p *parser) borderLineHeight(c chp) string {
	br := c.border
	sp := p.spacing
	if br.none() || sp.mult == 0 {
		return ""
	}
	ratio, _ := p.lineRatio(c.ftc)
	size := 10.0
	if c.hps > 0 {
		size = float64(c.hps) / 2
	}
	return num(ratio*sp.mult*size+2*(br.cssWidth()+float64(br.space))) + "pt"
}

// joinsBorder reports whether the run a is text with a border, and the run
// b after it text with the same border.
func joinsBorder(a, b run) bool {
	text := func(r run) bool {
		return r.pic == nil && r.drawn == nil && r.note == nil && !r.noteMark
	}
	return text(a) && text(b) && !a.chp.border.none() && a.chp.border == b.chp.border
}

// floatStyle returns the style of an object of w by h points that floats
// on the page. An object that text wraps around floats to the side of the
// column where it is, an object above and below text is a block, and an
// object that text does not wrap is placed on the page, as the package
// docx does. An object at a position from the margin or from the page,
// with text around it or above and below it, floats at that position
// (D60). In a section with columns, an object above and below text from
// its paragraph or its line floats from the top of the part of its
// paragraph in the column, or from the top of its line, as docx places
// it. An object above and below text that floats has a margin to the
// right side of its column, so that no line fits beside it. The text wraps
// around an object on the sides of its wrk, at the distances of its
// dxWrapDistLeft and dxWrapDistRight, 9 points by default, so that the
// text is on both sides of an object in the middle of the column (D63).
func (p *parser) floatStyle(f *floating, w, h float64) []string {
	pg := p.page
	if pg.width == 0 {
		pg = letter
	}
	col := float64(pg.width-pg.left-pg.right) / 20
	if p.columns > 1 {
		col = max((col-float64(p.columnGap)/20*float64(p.columns-1))/float64(p.columns), 0)
	}
	x := float64(f.left) / 20
	if f.bx == 1 {
		x -= float64(pg.left) / 20
	}
	y := float64(f.top) / 20
	if f.by == 1 {
		y -= float64(pg.top) / 20
	}
	// Word measures a place from the paragraph from the top of the
	// paragraph, above its spacing before, as the c183 probe of round 31
	// shows. paraY is the place from the top of the lines of the
	// paragraph of a shape of the paragraph. A text box goes before its
	// paragraph, so its place is from the top of the paragraph already.
	paraY := y
	if f.by == 2 && !f.line && !f.textbox {
		paraY -= p.paraBefore
	}
	wr := f.wr
	if wr != 1 && wr != 3 && max(x, col-x-w) < 36 {
		// Word puts the text below an object that leaves less than half
		// an inch beside it
		wr = 1
	}
	var position string
	switch f.by {
	case 0:
		position = "-ivy-float-position: margin " + num(y) + "pt"
		if top := p.marginTop(); top > 0 {
			// Word measures from the top margin of the section, also
			// below a tall header (floatPosition)
			position = "-ivy-float-position: page " + num(y+float64(top)/20) + "pt"
		}
	case 1:
		position = "-ivy-float-position: page " + num(float64(f.top)/20) + "pt"
	case 2:
		if wr == 1 && p.columns > 1 {
			area := "block "
			if f.line {
				area = "line "
			}
			position = "-ivy-float-position: " + area + num(y) + "pt"
		}
	}
	var style []string
	switch {
	case wr == 1 && position != "":
		style = append(style, "float: left", "margin-left: "+num(x)+"pt", "margin-right: "+num(max(col-x-w, 0))+"pt", position)
	case wr == 1:
		style = append(style, "display: block", "margin-left: "+num(max(x, 0))+"pt")
		if f.by == 2 && y > 0 {
			// Word measures the distance from the top of the paragraph,
			// below the space after the paragraph before it. A padding
			// does not collapse with that space, as a margin does.
			style = append(style, "padding-top: "+num(y)+"pt")
		}
	case wr == 3 && f.cell:
		p.cellShapes = true
		style = append(style, cellPlaced(f, w, h)...)
	case wr == 3:
		style = append(style, "position: absolute", "left: "+num(x)+"pt")
		switch {
		case f.by == 2:
			style = append(style, "margin-top: "+num(paraY)+"pt")
		case p.headerTop > 0:
			// the box of a header is at the distance of the header from
			// the top of the paper, and a shape of the header that the
			// margin or the page places takes its place from that box, as
			// the frame of the page of poi/doc/64132.doc
			style = append(style, "top: "+num(y+float64(pg.top-p.headerTop)/20)+"pt")
		default:
			style = append(style, "top: "+num(y)+"pt")
		}
		switch {
		case f.behind:
			style = append(style, "z-index: -1")
		case f.z > 0 && p.headerTop == 0:
			// Word draws the shapes in the order of their drawing, and
			// not in the order of their anchors (libreoffice/doc/tdf96277.doc)
			style = append(style, "z-index: "+strconv.Itoa(f.z))
		}
	default:
		// The bleed of the object of a shape at the side of the column
		// passes the side, as the line of a text box at the margin.
		bleed := 0.0
		if f.pic != nil {
			bleed = f.pic.pad
		}
		distL, distR := f.wrapDist()
		if x+w/2 > col/2 {
			style = append(style, "float: right", "margin-right: "+num(max(col-x-w, -bleed))+"pt", "margin-left: "+num(distL)+"pt")
		} else {
			style = append(style, "float: left", "margin-left: "+num(max(x, -bleed))+"pt", "margin-right: "+num(distR)+"pt")
		}
		switch {
		case position != "":
			style = append(style, position)
		case f.by == 2 && paraY > 0:
			style = append(style, "margin-top: "+num(paraY)+"pt")
		case f.by == 2 && paraY < 0:
			// A shape above the top of the lines of its paragraph floats
			// from the top of the paragraph, as in docx.
			style = append(style, "-ivy-float-position: block "+num(paraY)+"pt")
		}
		style = append(style, "-ivy-wrap-flow: "+wrapSide(f.wrk)+" "+num(max(distL, distR))+"pt")
	}
	return append(style, "width: "+num(w)+"pt", "height: "+num(h)+"pt")
}

// wrapSide returns the keyword of -ivy-wrap-flow for the wrk of an FSPA:
// the side of the text that wraps around an object (D63).
func wrapSide(wrk int) string {
	switch wrk {
	case 1:
		return "start"
	case 2:
		return "end"
	case 3:
		return "maximum"
	}
	return "both"
}
