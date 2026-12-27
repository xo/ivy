package msdoc

import (
	"context"
	"fmt"
	"math/bits"
	"sort"
	"strconv"
	"strings"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/artborder"
)

// This file writes the sections of a document: each section on pages of its
// own size, with its headers and its footers (MS-DOC 2.4.4 and 2.8.11).

// The stories of the headers and the footers of a section, in the order of
// the PlcfHdd.
const (
	storyEvenHeader = iota
	storyOddHeader
	storyEvenFooter
	storyOddFooter
	storyFirstHeader
	storyFirstFooter
	storyCount
)

// storySeparators is the number of the stories of the separators of the
// notes at the start of the PlcfHdd.
const storySeparators = 6

// storyNames are the names of the running elements of the stories of the
// headers and the footers, by story. Each section writes its stories under
// these names at its start. A page shows the element that the page sets
// first, or else the one that the pages before set last, so a continuous
// section goes on with the headers of the page that it starts on, and the
// next page shows its own, as Word shows them.
var storyNames = [storyCount]string{"hdr-even", "hdr-odd", "ftr-even", "ftr-odd", "hdr-first", "ftr-first"}

// docSection is a section of the document: where it starts, its page, and
// the running elements of its headers and footers, by story, or "".
type docSection struct {
	cp   uint32
	name string
	page sectionPage
	// running holds the name of the running element of each story of the
	// section, from storyNames, and stories holds the key of the HTML of
	// each story, or "" for a story that the section does not have, whose
	// element is empty.
	running [storyCount]string
	stories [storyCount]string
	// first is 1 plus the index of the section whose page the first page
	// of the section takes, or 0: a continuous section after a section that
	// holds no paragraph goes on with the page of that section.
	first int
	// later is 1 plus the index of the section whose page a continuous
	// section of another page stays on, or 0. The pages that the section
	// starts keep the left and the right margins of that page, because
	// the element of the section gives its own margins from them.
	later int
	// art holds the pictures of the art borders of ivy.Config.ArtBorders,
	// or nil without them.
	art *artborder.Set
}

// docSections reads the sections of the document, with their pages and
// their headers and footers, and returns them with the HTML of the stories
// of their headers and footers, by the key of the story.
func (p *parser) docSections(ctx context.Context, paper ivy.Paper) ([]docSection, map[string]string, error) {
	plc, n := p.sedPlc()
	art := p.artPictures()
	if n == 0 {
		return []docSection{{name: "s1", page: p.sectionPage(0, paper), art: art}}, nil, nil
	}
	secs := make([]docSection, n)
	for i := range secs {
		secs[i] = docSection{cp: u32(plc, 4*i), page: p.sectionPage(i, paper), name: "s" + strconv.Itoa(i+1), running: storyNames, art: art}
	}
	stories := p.headerStories(n)
	running := map[string]string{}
	// a story converts once, and the sections that share it share its
	// running element
	names := map[[2]uint32]string{}
	for i := range secs {
		for k, st := range stories[i] {
			if st[1] <= st[0] {
				continue
			}
			if name, ok := names[st]; ok {
				secs[i].stories[k] = name
				continue
			}
			paras, err := p.paragraphsIn(ctx, st[0], st[1])
			if err != nil {
				return nil, nil, err
			}
			// the mark at the end of a story ends it, and shows nothing.
			// An empty paragraph before it shows a line, as the odd
			// footer of poi/doc/53446.doc does in Word
			if len(paras) > 1 && len(paras[len(paras)-1].runs) == 0 && !paras[len(paras)-1].pap.inTable {
				paras = paras[:len(paras)-1]
			}
			name := "h" + strconv.Itoa(len(names)+1)
			names[st] = name
			secs[i].stories[k] = name
			// the shapes of a header take their place from the page of the
			// section that has it first, and so do the shapes of a footer
			// that go into the header (shapeBuilder)
			page, headerTop := p.page, p.headerTop
			sp := secs[i].page
			p.page, p.headerTop = sp.page, max(min(sp.header, sp.top), 1)
			var shapes strings.Builder
			if footerOf(k) < 0 {
				// a footer
				p.pageShapes = &shapes
			}
			running[name] = p.body(paras, nil)
			running[name+shapesKey] = shapes.String()
			p.page, p.headerTop, p.pageShapes = page, headerTop, nil
		}
	}
	return secs, running, nil
}

// writeRunning writes the running elements of the headers and the footers
// of the section sec, with the HTML of their stories from running. Each
// element is a flow root, so that the space before its first paragraph
// stays in it. Otherwise the layout aligns a footer at the bottom without
// that space, and then adds it above the paragraph, so that the footer is
// that much lower. A header holds the shapes that the footer of its pages
// puts into it.
func writeRunning(b *strings.Builder, sec docSection, running map[string]string) {
	for k, name := range sec.running {
		if name == "" {
			continue
		}
		html := running[sec.stories[k]]
		if f := footerOf(k); f >= 0 && sec.stories[f] != "" {
			html += running[sec.stories[f]+shapesKey]
		}
		b.WriteString(`<div style="position: running(` + name + `); display: flow-root">` + html + "</div>\n")
	}
	b.WriteString(pageBorders(sec))
}

// bordersName returns the name of the running element of the borders of
// the pages of the section s.
func bordersName(s docSection) string {
	return "pb-" + s.name
}

// artPictures returns the pictures of the art borders of
// ivy.Config.ArtBorders, which it adds to the media of the document, or nil
// without them.
func (p *parser) artPictures() *artborder.Set {
	return artborder.NewSet(p.cfg.ArtBorders, p.lim.MaxMemory, p.lim.MaxPixels, func(path string, data []byte) bool {
		if len(p.media) >= p.lim.MaxObjects {
			return false
		}
		p.media = append(p.media, media{name: path, data: data})
		return true
	})
}

// pageBorders returns the HTML of the running element of the borders of
// the pages of the section s, or "" when its pages have no borders. The
// element is a box at the distance of each border from the edge of the
// page, or from the text when pgbOffsetFrom, bits 5 to 7 of pgbProp, is
// 0, as docx does for w:pgBorders. The box is in the margin box at the top
// left corner of the page, which is at the corner of the paper.
//
// A brcType of 64 or more is an art border, whose number is the type
// minus 63, as \brdrartN of RTF numbers it. Word writes its width in whole
// points in the byte of the width, which brc80 and brc97 read in eighths
// of a point. When s.art holds its pictures, the border draws them, in the
// color of the border, or in their own colors for the color 0, which is
// also the automatic color. Without them it draws a line.
func pageBorders(s docSection) string {
	pg := s.page
	var size, space [4]float64
	var art [4]string
	color := [4]int{-1, -1, -1, -1}
	drawn := false
	for i, br := range pg.borders {
		if br.none() {
			continue
		}
		drawn = true
		size[i], space[i] = br.paraWidth(), float64(br.space)
		if name := artborder.Name(int(br.typ) - 63); name != "" && s.art.Has(name) {
			art[i], size[i] = name, min(max(br.width*8, 1), 31)
			if br.color != 0 {
				color[i] = int(br.color)
			}
		}
	}
	if !drawn {
		return ""
	}
	// the sides are top, left, bottom and right
	left, top := space[1], space[0]
	right, bottom := float64(pg.width)/20-space[3], float64(pg.height)/20-space[2]
	if pg.pgbProp>>5&7 == 0 {
		// the distance is from the text to the inside of the border
		left, top = float64(pg.left)/20-space[1]-size[1], float64(pg.top)/20-space[0]-size[0]
		right, bottom = float64(pg.width-pg.right)/20+space[3]+size[3], float64(pg.height-pg.bottom)/20+space[2]+size[2]
	}
	if right-left < 1 || bottom-top < 1 {
		return ""
	}
	style := "position: absolute; left: " + num(left) + "pt; top: " + num(top) + "pt; width: " + num(right-left) +
		"pt; height: " + num(bottom-top) + "pt; box-sizing: border-box"
	lines := false
	for i, side := range [...]string{"top", "left", "bottom", "right"} {
		br := pg.borders[i]
		if br.none() || art[i] != "" {
			continue
		}
		lines = true
		style += "; border-" + side + ": " + br.cssOf(br.paraWidth())
		if v, _ := br.lines(); v != "" {
			style += "; -ivy-border-" + side + "-lines: " + v
		}
	}
	var b strings.Builder
	b.WriteString(`<div style="position: running(` + bordersName(s) + `)"><div style="position: relative; height: 0">`)
	if lines {
		b.WriteString(`<div style="` + style + `"></div>`)
	}
	// the art borders are in the order top, right, bottom and left
	var sides [4]string
	var widths [4]float64
	var colors [4]int
	for k, i := range [4]int{0, 3, 2, 1} {
		sides[k], widths[k], colors[k] = art[i], size[i], color[i]
	}
	for _, t := range s.art.Layout(sides, widths, colors, left, top, right, bottom) {
		b.WriteString(t.HTML())
	}
	b.WriteString("</div></div>\n")
	return b.String()
}

// shapesKey ends the key of the HTML of the shapes that a footer puts into
// the header (shapeBuilder), after the key of the footer.
const shapesKey = "/shapes"

// footerOf returns the footer story of the pages of the header story k,
// or -1 when k is a footer.
func footerOf(k int) int {
	switch k {
	case storyEvenHeader:
		return storyEvenFooter
	case storyOddHeader:
		return storyOddFooter
	case storyFirstHeader:
		return storyFirstFooter
	}
	return -1
}

// headerStories returns the ranges of the characters of the six stories of
// the headers and the footers of each of the n sections. A section without
// a story takes the story of the section before it.
func (p *parser) headerStories(n int) [][storyCount][2]uint32 {
	out := make([][storyCount][2]uint32, n)
	plc := p.s.part(fcPlcfHdd)
	if len(plc) < 8 || p.s.fib.ccpHdd == 0 {
		return out
	}
	cps := len(plc) / 4
	base := p.s.fib.ccpText + p.s.fib.ccpFtn
	index := p.storyIndex(n)
	for i := range n {
		for k := range storyCount {
			if j := index(i, k); j >= 0 && j+1 < cps {
				a, b := u32(plc, 4*j), u32(plc, 4*j+4)
				if a < b && b <= p.s.fib.ccpHdd {
					out[i][k] = [2]uint32{base + a, base + b}
					continue
				}
			}
			if i > 0 {
				out[i][k] = out[i-1][k]
			}
		}
	}
	return out
}

// storyIndex returns a function that gives the index in the PlcfHdd of the
// story k of the section i of the n sections, or -1 for a story that the
// section does not have. The PlcfHdd of Word 97 holds the six stories of
// the separators of the notes, then six stories for each section. That of
// Word 6 and Word 95 holds only the stories whose bit is set: the
// separators of the bits of the grpfIhdt of the Dop, then the stories of
// each section of the bits of the grpfIhdt of its Sepx, in the order of
// the stories.
func (p *parser) storyIndex(n int) func(i, k int) int {
	if !p.s.word6 {
		return func(i, k int) int {
			return storySeparators + storyCount*i + k
		}
	}
	plc, count := p.sedPlc()
	index := make([][storyCount]int, n)
	j := 0
	if dop := p.s.part(fcDop); len(dop) > 1 {
		j = bits.OnesCount8(dop[1])
	}
	for i := range index {
		var grpf byte
		if i < count {
			for s := range p.sectionSprms(p.sepx(plc, count, i)) {
				if s.op == sprmSGprfIhdt {
					grpf = s.byteValue()
				}
			}
		}
		for k := range storyCount {
			index[i][k] = -1
			if grpf&(1<<k) != 0 {
				index[i][k] = j
				j++
			}
		}
	}
	return func(i, k int) int {
		return index[i][k]
	}
}

// sectionCSS returns the rules of the pages of the sections.
func (p *parser) sectionCSS(secs []docSection) string {
	var b strings.Builder
	for i, s := range secs {
		if i > 0 && s.name == secs[i-1].name {
			continue
		}
		pg := s.page
		if s.later > 0 && s.later <= len(secs) {
			o := secs[s.later-1].page
			pg.left, pg.right = o.left, o.right
		}
		rules := s.boxRules
		// Word puts the text of a page below its header, and above its
		// footer: the top of the text is the larger of the top margin and
		// the distance of the header from the top of the paper plus the
		// height of the header, and the same holds for the footer at the
		// bottom. The layout makes the margins of a page larger when its
		// header or its footer needs it.
		// pgbApplyTo, the first 3 bits of pgbProp, puts the borders of the
		// pages on all the pages of the section, on its first page only,
		// or on all its pages but the first
		borders, firstBorders := "", ""
		if pageBorders(s) != "" {
			box := " @top-left-corner { content: element(" + bordersName(s) + "); vertical-align: top; text-align: left; padding: 0 }"
			switch pg.pgbProp & 7 {
			case 1:
				firstBorders = box
			case 2:
				borders, firstBorders = box, " @top-left-corner { content: none }"
			default:
				borders = box
			}
		}
		fmt.Fprintf(&b, "@page %s { size: %s; margin: %s %s %s %s; -ivy-margin-box-fit: grow;%s %s%s }\n", s.name, pg.size(),
			pt(pg.top), pt(pg.right), pt(pg.bottom), pt(pg.left), pageAlign(pg.vjc), rules(storyOddHeader, storyOddFooter, 0, 0), borders)
		if p.facingPages() {
			fmt.Fprintf(&b, "@page %s:left { %s }\n", s.name, rules(storyEvenHeader, storyEvenFooter, 0, 0))
		}
		if s.page.titlePage || firstBorders != "" {
			first := rules(storyOddHeader, storyOddFooter, 0, 0)
			if s.page.titlePage {
				first = rules(storyFirstHeader, storyFirstFooter, 0, 0)
			}
			fmt.Fprintf(&b, "@page %s:nth(1 of %s) { %s%s }\n", s.name, s.name, first, firstBorders)
		}
		if s.first > 0 && s.first <= len(secs) {
			// the first page has the margins, the header and the footer of
			// the section that starts it
			f := secs[s.first-1]
			header, footer := storyOddHeader, storyOddFooter
			if f.page.titlePage {
				header, footer = storyFirstHeader, storyFirstFooter
			}
			// The text keeps the margins at the left and the right of its
			// own section, and the header and the footer keep those of
			// the first section
			fp := f.page
			fmt.Fprintf(&b, "@page %s:nth(1 of %s) { margin: %s %s %s %s; %s }\n", s.name, s.name,
				pt(fp.top), pt(pg.right), pt(fp.bottom), pt(pg.left),
				f.boxRules(header, footer, fp.left-pg.left, fp.right-pg.right))
		}
		if s.page.pageRestart {
			// the first page of the section takes the number, and the
			// pages after it count on
			fmt.Fprintf(&b, "@page %s:nth(1 of %s) { counter-set: page %d }\n", s.name, s.name, max(s.page.pageStart, 1))
		}
	}
	return b.String()
}

// pageAlign returns the declaration of -ivy-page-align, with a space
// before it, for the vertical alignment vjc of a section, or "" for the
// top (D82).
func pageAlign(vjc byte) string {
	switch vjc {
	case 1:
		return " -ivy-page-align: center;"
	case 2:
		return " -ivy-page-align: justify;"
	case 3:
		return " -ivy-page-align: bottom;"
	}
	return ""
}

// boxRules returns the rules of the margin boxes of a page of the section:
// the header story header at the top and the footer story footer at the
// bottom. left and right are how much larger the margins of the section
// are than those of the page, in twips. The boxes then keep the width
// between the margins of the section: a box at the center of the page
// takes the padding that moves its content to the margin of the section.
func (s docSection) boxRules(header, footer, left, right int) string {
	box := func(k int) string {
		if s.running[k] == "" {
			return "none"
		}
		return "element(" + s.running[k] + ")"
	}
	width := "100%"
	if left != 0 || right != 0 {
		width = pt(s.page.width - s.page.left - s.page.right)
		switch {
		case left > right:
			width += "; padding-left: " + pt(left-right)
		case right > left:
			width += "; padding-right: " + pt(right-left)
		}
	}
	return fmt.Sprintf("@top-center { content: %s; padding-top: %s; vertical-align: top; width: %s; text-align: left } "+
		"@bottom-center { content: %s; padding-bottom: %s; vertical-align: bottom; width: %s; text-align: left }",
		box(header), pt(min(s.page.header, s.page.top)), width, box(footer), pt(min(s.page.footer, s.page.bottom)), width)
}

// firstPages sets the field first of each continuous section after
// sections that hold no paragraph: Word goes on with the page that the
// first of them starts, with its margins and its header. used reports
// whether a section holds a paragraph.
func firstPages(secs []docSection, sl sectionList, used func(int) bool) {
	for i := 1; i < len(secs); i++ {
		if used(i-1) || !sl.continuous(secs[i].cp) || secs[i].name == secs[i-1].name {
			continue
		}
		secs[i].first = i
		if f := secs[i-1].first; f > 0 {
			secs[i].first = f
		}
	}
}

// nameSections gives a continuous section of the same page as the section
// before the name of that page, so that it stays on the page.
func nameSections(secs []docSection, sl sectionList) {
	for i := 1; i < len(secs); i++ {
		prev, s := secs[i-1], secs[i]
		if sl.continuous(s.cp) && samePage(prev.page, s.page) && prev.running == s.running {
			secs[i].name = prev.name
		}
	}
}

// samePage reports whether the pages of two sections have the same size,
// margins and page borders, so that a continuous section can go on with
// the page of the section before it. The places of its headers and footers
// and its title page are those of the section before, as Word keeps the
// page that the section starts on. A continuous section of other page
// borders takes a page of its own, so that the pages that it starts show
// its borders, as in the package docx.
func samePage(a, b sectionPage) bool {
	if a.page != b.page {
		return false
	}
	bordered := func(s sectionPage) bool {
		for _, br := range s.borders {
			if !br.none() {
				return true
			}
		}
		return false
	}
	if !bordered(a) && !bordered(b) {
		return true
	}
	return a.borders == b.borders && a.pgbProp == b.pgbProp
}

// sectionOf returns the index of the section that holds the character cp.
func sectionOf(secs []docSection, cp uint32) int {
	i := sort.Search(len(secs), func(i int) bool { return secs[i].cp > cp })
	return max(i-1, 0)
}

// defaultTab returns the distance between the default tab stops, in
// twips: the dxaTab of the Dop, or half an inch (MS-DOC 2.7.2). The Dop
// of Word 6 and Word 95 has the same fields up to dxaTab.
func (p *parser) defaultTab() int {
	dop := p.s.part(fcDop)
	if v := int(u16(dop, 10)); v >= 20 && v <= 31680 {
		return v
	}
	return 720
}

// hangingTab reports whether the hanging indent of a paragraph is a tab
// stop: the flag fNoTabForInd of the Copts60 of the Dop is not set
// (MS-DOC 2.7.2). The package does not read the flag of the Dop of Word 6
// and Word 95, whose hanging indent is a tab stop.
func (p *parser) hangingTab() bool {
	dop := p.s.part(fcDop)
	return p.s.word6 || len(dop) < 9 || dop[8]&1 == 0
}

// expandBreaks reports whether Word justifies a line of a justified
// paragraph that ends in a break of text wrapping: the flag fExpShRtn of
// the Copts60 of the Dop, bit 5 of its byte 9 (MS-DOC 2.7.2). The Dop of
// Word 6 and Word 95 has the Copts60 at the same place.
func (p *parser) expandBreaks() bool {
	dop := p.s.part(fcDop)
	return len(dop) > 9 && dop[9]&0x20 != 0
}

// shrinkSpaces reports whether Word shrinks the spaces of a justified line
// before it breaks the line earlier: a file of Word 6 or Word 95 with the
// flag fDntBlnSbDbWid of the Copts60 of the Dop, bit 7 of its byte 9
// (MS-DOC 2.7.2), which does not balance the widths of the characters of
// one byte and two bytes. The Dop of Word 6 and Word 95 has the Copts60 at
// the same place. Word 2024 on the Windows VM breaks the lines of
// poi/doc/bug51944.doc, a file of Word 95 with the flag, as ivy does only
// when the flag is off. Most files of Word 97 set the flag too, and Word
// keeps their spaces (poi/doc/64132.doc).
func (p *parser) shrinkSpaces() bool {
	dop := p.s.part(fcDop)
	return p.s.fib.nFib < nFibWord97 && len(dop) > 9 && dop[9]&0x80 != 0
}

// noExtLeading reports whether Word leaves the external leading of the
// fonts out of the height of a line: the flag fNoExtLeading of the Copts80
// of the Dop, bit 3 of its byte 86 (MS-DOC 2.7.3). The package does not
// read the flag of the Dop of Word 6 and Word 95.
func (p *parser) noExtLeading() bool {
	if p.s == nil {
		return false
	}
	dop := p.s.part(fcDop)
	return !p.s.word6 && len(dop) > 86 && dop[86]&0x08 != 0
}

// coptsHTMLSpacing is the byte and the bit of the flag
// fDontUseHTMLParagraphAutoSpacing of the Copts of a Dop2000, whose Copts
// starts at byte 508 of the Dop (MS-DOC 2.7.6 and 2.7.11).
const (
	coptsHTMLSpacingByte = 512
	coptsHTMLSpacingBit  = 1 << 2
)

// addsSpacing reports whether Word adds the spacing after a paragraph and
// the spacing before the next one, as Word 97 does: the flag
// fDontUseHTMLParagraphAutoSpacing of the Dop is set, or the Dop is older
// than a Dop2000 and has no such flag. Otherwise Word puts the larger of
// the two between the paragraphs, as the margins of CSS collapse.
func (p *parser) addsSpacing() bool {
	dop := p.s.part(fcDop)
	return len(dop) <= coptsHTMLSpacingByte || dop[coptsHTMLSpacingByte]&coptsHTMLSpacingBit != 0
}

// facingPages reports whether the even pages have headers and footers of
// their own: the flag fFacingPages of the Dop (MS-DOC 2.7.2).
func (p *parser) facingPages() bool {
	dop := p.s.part(fcDop)
	return len(dop) > 0 && dop[0]&1 != 0
}
