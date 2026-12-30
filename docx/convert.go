package docx

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"path"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/artborder"
	"github.com/xo/ivy/internal/drawingml"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/formula"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
	"github.com/xo/ivy/internal/ooxml"
)

// documentName is the path of the XHTML document in the FS of the source.
const documentName = "index.xhtml"

// styleSheet is the style sheet of the format. The conversion writes the
// formatting of each element in its style attribute, and the rules of each
// section after this style sheet. The separators of the footnotes and of
// the endnotes are lines 144 points long, as Word draws them. Word breaks
// a word longer than the line at the end of the line
// (libreoffice/docx/tdf159032.docx), but not in a table, whose column
// grows for it (libreoffice/docx/tdf79272-strict-dxa.docx). The columns of
// a table of a fixed layout do not grow, so Word breaks the word there, as
// "Количество" in the tables of poi/docx/bug65649.docx. The cells of such a
// table set overflow-wrap, and their paragraphs inherit it. Word draws the
// borders of a cell that
// a page break splits on both pages, so the tables and the cells clone
// their borders, as in LibreOffice
// (libreoffice/docx/floattable-next-leaf-in-section.docx). The blocks of a
// section whose columns run from right to left are left to right, unless
// they set their own direction, and so are the cells of a table whose
// columns run from right to left.
const styleSheet = `html { font-family: serif; font-size: 10pt; line-height: 1.17; -ivy-page-top-space: discard; font-kerning: none; font-variant-ligatures: none }
body { margin: 0; counter-reset: note; -ivy-text-autospace: ideograph-alpha ideograph-numeric }
p { margin: 0; white-space: pre-wrap; overflow-wrap: break-word; orphans: 2; widows: 2 }
.rtl > * { direction: ltr }
table.rtl td { direction: ltr }
.fit p { white-space: pre }
.frame > :last-child { flex-grow: 1 }
table { border-collapse: collapse; border-spacing: 0; box-decoration-break: clone }
td { padding: 0; vertical-align: top; border: none; box-decoration-break: clone }
td { overflow-wrap: normal }
td p { overflow-wrap: inherit }
a { color: inherit; text-decoration: none }
img { vertical-align: baseline }
p.pictures img, p.pictures > .group, p.pictures > span > .group, p.pictures > .bdr, p.pictures > .eff { vertical-align: bottom }
.pg::before { content: counter(page) }
.pg-lower-roman::before { content: counter(page, lower-roman) }
.pg-upper-roman::before { content: counter(page, upper-roman) }
.pg-lower-alpha::before { content: counter(page, lower-alpha) }
.pg-upper-alpha::before { content: counter(page, upper-alpha) }
.pgs::before { content: counter(pages) }
.fn { float: footnote; counter-increment: note; -ivy-line-rule: auto }
::footnote-call { content: counter(note); vertical-align: super; font-size: 0.65em; line-height: inherit }
::footnote-marker { content: none }
.fnref::before { content: counter(note) }
.endnote-ref { vertical-align: super; font-size: 0.65em }
.endnotes { break-before: auto; margin-top: 12pt; border-top: 0.5pt solid transparent; background: linear-gradient(black, black) border-box no-repeat; background-size: 144pt 0.5pt; padding-top: 6pt; -ivy-line-numbers: none }
@page {
  @footnote { margin-top: 6pt; padding-top: 3pt; border-top: 0.5pt solid transparent; background: linear-gradient(black, black) border-box no-repeat; background-size: 144pt 0.5pt }
  @top-center { width: 100%; vertical-align: top; text-align: left }
  @bottom-center { width: 100%; vertical-align: bottom; text-align: left }
}
`

// converter converts the main part of a Word file into XHTML.
type converter struct {
	d   *Document
	ctx context.Context
	lim ivy.Limits
	log *slog.Logger

	// w receives the XHTML: the body, or the endnotes.
	w *strings.Builder
	// body is the XHTML of the body.
	body strings.Builder
	fs   memfs.FS
	// sheet holds the rules of the sections.
	sheet strings.Builder

	styles    *styles
	numbering *numbering
	theme     *drawingml.Theme
	// autoColor is the color of the text of the automatic color in the
	// cell that the converter is in, or "" for black. Word draws it white
	// on a dark shading.
	autoColor string
	// generic maps the name of a font to its generic family, from the font
	// table, and substitutes to the font that Word draws when Windows does
	// not have it (wordSubstitute).
	generic     map[string]string
	substitutes map[string]string
	fontCache
	// defaultTab is the distance of the default tab stops, in points.
	defaultTab float64
	// evenOdd is set when the pages have even and odd headers.
	evenOdd bool
	// mirror is set by w:mirrorMargins: the left margin of a section is
	// inside, at the right of an even page.
	mirror bool
	// pageColor is the CSS color of the pages, from w:background, or "".
	pageColor string
	// addSpacing is set by w:doNotUseHTMLParagraphAutoSpacing of the
	// compatibility settings: Word then adds the spacing after a paragraph
	// and the spacing before the next one, where it else puts the larger
	// of the two.
	addSpacing bool
	// noExpandBreak is set by w:doNotExpandShiftReturn of the compatibility
	// settings: Word then does not justify a line that ends in a break of
	// text wrapping.
	noExpandBreak bool
	// word97Breaks is set by w:useWord97LineBreakRules of the compatibility
	// settings.
	word97Breaks bool
	// joinBefore and joinAfter are the paragraphs that Word joins with
	// the paragraph that the conversion writes next, before it and after
	// it, see joinGroup.
	joinBefore, joinAfter []roxmltree.Node
	// joinBorder is set for the run that the conversion writes when the run
	// before it, at 0, or the run after it, at 1, has the same border.
	joinBorder [2]bool
	// themeLang is the East Asian language that selects the East Asian
	// fonts of the theme: the w:eastAsia of w:themeFontLang, or else of the
	// w:lang of the default run properties.
	themeLang string
	// themeBidi is the language of complex script that selects the fonts
	// of complex script of the theme: the w:bidi of w:themeFontLang, or
	// else of the w:lang of the default run properties.
	themeBidi string
	// hyphenation holds the settings of the automatic hyphenation.
	hyphenation hyphenation
	// paraLang is the language of the text of the current paragraph, the
	// w:val of its w:lang or en-US, which its element has when the
	// document is hyphenated.
	paraLang string

	// part is the part that the conversion reads, for its relationships.
	part string
	rels map[string]map[string]ooxml.Relationship

	footnotes, endnotes map[string]roxmltree.Node
	// footnotePart and endnotePart are the parts of the notes.
	footnotePart, endnotePart string
	// endnoteText holds the endnotes that the document references, which
	// come at its end.
	endnoteText strings.Builder
	endnoteNum  int

	// files maps the name of a part to its path in fs, or to "" for a part
	// that cannot be read.
	files map[string]string
	// nowrap is set while the number of a paragraph and the drawing after
	// it are in a span that does not break, which opened when c.open held
	// nowrapDepth elements.
	nowrap      bool
	nowrapDepth int
	// recolored maps a picture with its colors changed to its path in fs,
	// or to "" for a picture whose colors cannot change.
	recolored map[recolorKey]string
	// art holds the pictures of Config.ArtBorders that the conversion
	// adds to fs.
	art *artborder.Set
	// objects counts the files and the objects of the conversion.
	objects int
	// charts are the charts that the layout draws, by name.
	charts map[string]layout.Object
	// typesetter lays out the equations, and is nil before the first
	// equation.
	typesetter *formula.Typesetter

	sections []*section
	// section is the index of the current section.
	section int
	// running maps the name of a part of a header or a footer to the name
	// of its running element.
	running map[string]string
	// margin is "header" or "footer" while the conversion reads a header or
	// a footer, and "" otherwise. The drawings of the part that float on
	// the page, such as a watermark, go to floats.
	margin string
	floats strings.Builder
	// hfHeights holds the estimate of the height of each header and each
	// footer, by the name of its running element.
	hfHeights map[string]hfHeight
	// hfHTML holds the HTML of each header and each footer, by its name.
	hfHTML map[string]string
	// hf is the estimate of the header or the footer that the conversion
	// reads, and hfTop the top of its current paragraph in it.
	hf    hfHeight
	hfTop float64
	// fills caches the colors of w14:textFill as CSS, by the XML of their
	// color element, with "" for a color that does not resolve.
	fills map[string]string
	// lineParent is the properties of the runs of the paragraph that the
	// conversion is in, with the font of its largest run, which its
	// element has. It is nil out of a paragraph.
	lineParent props
	// lineMult is the multiple of a single line that the lines of the
	// paragraph of lineParent are, or 0 for lines of a height in points
	// (runLineMultiple).
	lineMult float64

	// fields is the stack of the complex fields that are open.
	fields []*field
	// open holds the inline elements that are open in the current
	// paragraph, which a page break closes and opens again.
	open []tag
	// para is the start tag of the current paragraph, or "".
	para string
	// paraRTL is set when the current paragraph runs from right to left
	// (w:bidi).
	paraRTL bool
	// paraLeft is the left indent of the current paragraph in points.
	paraLeft float64
	// paraBefore is the spacing before the current paragraph in points,
	// when the spacing is a margin, less the spacing after the paragraph
	// before it.
	paraBefore float64
	// breakAt is the place in w where the first page break of the current
	// paragraph ends its first part, or -1. Word anchors a floating drawing
	// to the first line of its paragraph, so a drawing after the break goes
	// there.
	breakAt int
	// endBreak is the w:br of a page break that the conversion leaves out,
	// at the end of a paragraph that ends a section before a new page, or
	// nil.
	endBreak *roxmltree.Node
	// paraSeq counts the paragraphs.
	paraSeq int
	// compatMode is the compatibility mode of the settings: 15 for Word
	// 2013 and later, or 0 when the file gives none.
	compatMode int
	// floatSeq is paraSeq after the last float that the text wraps
	// around, or 0. A break that clears the floats soon after it moves
	// the mark of its paragraph below the float, see runContent.
	floatSeq int
	// nested counts the notes and the text boxes that the conversion is
	// in. A page break there is a line break.
	nested int
	// anchored holds the floating tables of the body at a position from
	// the text, which wait for the paragraph after them, see
	// anchorsTable. anchoring is set while the conversion writes them.
	anchored  []roxmltree.Node
	anchoring bool

	depth int
	deep  bool
	err   error
}

// field is a complex field, from its w:fldChar begin to its w:fldChar end.
type field struct {
	instr strings.Builder
	// result is set after w:fldChar separate.
	result bool
	// hide hides the result, for a field that the conversion writes itself,
	// such as PAGE.
	hide bool
	// link is the number of the paragraph that opened the link of a field
	// HYPERLINK, or 0.
	link int
	// form is the form field of the field, from its w:ffData, or nil.
	form *formField
}

// convert converts the document into a layout.Source.
func (d *Document) convert(ctx context.Context) (layout.Source, error) {
	c := &converter{
		d: d, ctx: ctx, lim: d.lim, log: d.log,
		generic:     map[string]string{},
		substitutes: map[string]string{},
		fontCache:   fontCache{fonts: map[string]bool{}},
		defaultTab:  36,
		breakAt:     -1,
		rels:        map[string]map[string]ooxml.Relationship{},
		files:       map[string]string{},
		recolored:   map[recolorKey]string{},
		running:     map[string]string{},
		charts:      map[string]layout.Object{},
		hfHeights:   map[string]hfHeight{},
		hfHTML:      map[string]string{},
	}
	c.w = &c.body
	main, err := d.doc.MainPart(d.lim)
	if err != nil {
		return layout.Source{}, err
	}
	doc, err := c.readXML(main)
	if err != nil {
		return layout.Source{}, fmt.Errorf("reading %s: %w", main, err)
	}
	c.readParts(main)
	body, ok := child(doc.RootElement(), "body")
	if !ok {
		return layout.Source{}, fmt.Errorf("%s without a body: %w", main, ivy.ErrFormat)
	}
	c.part = main
	if bg, ok := child(doc.RootElement(), "background"); ok {
		// Word fills each page with the color of w:background in its
		// PDF, also without w:displayBackgroundShape (tdf139549.docx of
		// LibreOffice).
		c.pageColor, _ = hexColor(ooxml.Attr(bg, "color"))
	}
	c.convertBody(body)
	if c.err != nil {
		return layout.Source{}, c.err
	}
	if c.deep {
		c.log.Warn("docx: content nests deeper than the limit and is left out", "limit", c.lim.MaxDepth)
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	out.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="UTF-8"/><title>`)
	info, _ := d.doc.Describe(ctx)
	escape(&out, info.Title, false)
	out.WriteString("</title></head>\n<body>")
	out.WriteString(c.body.String())
	if c.endnoteText.Len() > 0 {
		// The endnotes are on the pages of the last section
		// (libreoffice/docx/endnote-cont-separator.docx).
		if n := len(c.sections); n > 0 {
			out.WriteString(`<div class="endnotes" style="page: ` + c.sections[n-1].name + `">`)
		} else {
			out.WriteString(`<div class="endnotes">`)
		}
		out.WriteString(c.endnoteText.String())
		out.WriteString("</div>")
	}
	out.WriteString("</body></html>\n")
	if int64(out.Len()) > c.lim.MaxMemory {
		return layout.Source{}, fmt.Errorf("xhtml of more than %d bytes: %w", c.lim.MaxMemory, ivy.ErrLimit)
	}
	c.fs.Add(documentName, []byte(out.String()))
	return layout.Source{
		FS:          &c.fs,
		Documents:   []string{documentName},
		StyleSheets: []string{styleSheet, c.wordRules() + c.sheet.String()},
		Title:       info.Title,
		Objects:     c.charts,
	}, nil
}

// readXML reads and parses the part name.
func (c *converter) readXML(name string) (*roxmltree.Document, error) {
	buf, err := c.d.doc.ReadPart(name)
	if err != nil {
		return nil, err
	}
	return ooxml.ParseXML(buf, c.lim)
}

// readParts reads the parts that the main part relates to: the styles, the
// lists, the theme, the settings, the font table, the footnotes and the
// endnotes. A part that is missing or damaged is logged and left out.
func (c *converter) readParts(main string) {
	rels, err := c.d.doc.Relationships(main, c.lim)
	if err != nil {
		c.log.Warn("docx: relationships of the main part left out", "err", err)
	}
	var stylesDoc, numberingDoc *roxmltree.Document
	for _, r := range rels {
		if r.External {
			continue
		}
		var kind string
		for _, k := range [...]string{"styles", "numbering", "theme", "settings", "fontTable", "footnotes", "endnotes"} {
			if r.TypeIs(k) {
				kind = k
			}
		}
		if kind == "" {
			continue
		}
		doc, err := c.readXML(r.Target)
		if err != nil {
			c.log.Warn("docx: part left out", "part", r.Target, "err", err)
			continue
		}
		switch kind {
		case "styles":
			stylesDoc = doc
		case "numbering":
			numberingDoc = doc
		case "theme":
			if th, err := drawingml.ParseTheme(doc); err == nil {
				c.theme = th
			}
		case "settings":
			c.settings(doc.RootElement())
		case "fontTable":
			c.fontTable(doc.RootElement())
		case "footnotes", "endnotes":
			notes := map[string]roxmltree.Node{}
			for n := range doc.RootElement().Children() {
				if n.IsElement() && (n.TagName().Name() == "footnote" || n.TagName().Name() == "endnote") {
					notes[ooxml.Attr(n, "id")] = n
				}
			}
			if kind == "footnotes" {
				c.footnotes, c.footnotePart = notes, r.Target
			} else {
				c.endnotes, c.endnotePart = notes, r.Target
			}
		}
	}
	c.styles = parseStyles(stylesDoc, c.lim.MaxDepth)
	c.numbering = parseNumbering(numberingDoc)
	if c.themeLang == "" {
		c.themeLang = c.styles.rDefault["lang.ea"]
	}
	if c.themeBidi == "" {
		c.themeBidi = c.styles.rDefault["lang.bidi"]
	}
}

// settings reads the settings that the conversion uses.
func (c *converter) settings(root roxmltree.Node) {
	for n := range root.Children() {
		if !n.IsElement() || c.hyphenationSetting(n) {
			continue
		}
		switch n.TagName().Name() {
		case "defaultTabStop":
			if v := number(ooxml.Attr(n, "val"), 0); v > 0 {
				c.defaultTab = v / 20
			}
		case "evenAndOddHeaders":
			v := ooxml.Attr(n, "val")
			c.evenOdd = v == "" || v == "1" || v == "true" || v == "on"
		case "mirrorMargins":
			c.mirror = on(ooxml.Attr(n, "val"))
		case "themeFontLang":
			c.themeLang = ooxml.Attr(n, "eastAsia")
			c.themeBidi = ooxml.Attr(n, "bidi")
		case "compat":
			for e := range n.Children() {
				if !e.IsElement() {
					continue
				}
				switch e.TagName().Name() {
				case "doNotUseHTMLParagraphAutoSpacing":
					v := ooxml.Attr(e, "val")
					c.addSpacing = v == "" || v == "1" || v == "true" || v == "on"
				case "doNotExpandShiftReturn":
					c.noExpandBreak = on(ooxml.Attr(e, "val"))
				case "useWord97LineBreakRules":
					c.word97Breaks = on(ooxml.Attr(e, "val"))
				case "compatSetting":
					if ooxml.Attr(e, "name") == "compatibilityMode" {
						c.compatMode, _ = strconv.Atoi(ooxml.Attr(e, "val"))
					}
				}
			}
		}
	}
}

// on reports whether the value of an attribute w:val of a property that
// is on or off is on. An empty value is on.
func on(v string) bool {
	return v == "" || v == "1" || v == "true" || v == "on"
}

// spaceShrink is the largest part of the font size by which Word 2013 and
// later shrink each space of a justified line, before the line breaks
// earlier. The review measures it between 0.061 (Times New Roman, 12pt,
// poi/docx/bug65649.docx) and 0.064 (Arial, 10pt,
// libreoffice/docx/tdf130088.docx). A document of an earlier mode keeps
// its spaces, as Word keeps the spaces of a file of Word 97
// (poi/doc/bug50955.doc).
const spaceShrink = "0.0625"

// wordRules returns the rule of the root element that gives the rules of
// the layout of Word of the settings (D77): the shrink of the spaces of a
// justified line in Word 2013 and later, the justification of a line that
// ends in a break of text wrapping, unless w:doNotExpandShiftReturn, and
// the line breaks of Word. Word breaks after a hyphen before a digit, and
// a file in the mode of Word 2003 and earlier, or with
// w:useWord97LineBreakRules, does not break after a slash
// (libreoffice/docx/table-missing-join.docx). A file without a mode is a
// file of Word 2007. The spaces and the tabs of a line do not count in its
// height, at its end (libreoffice/docx/tdf153136.docx) or in its middle
// (libreoffice/docx/tdf164499.docx). Word on the VM of the review leaves
// them out in the mode of Word 2003 too (poi/docx/illustrative-cases.docx),
// and no line passes the bottom of the page by its descent (D52). The text
// of each font of Windows takes the metrics that Word gives it (D119).
func (c *converter) wordRules() string {
	var s css
	if c.compatMode >= 15 {
		s.set("-ivy-space-shrink", spaceShrink)
	}
	if !c.noExpandBreak {
		s.set("-ivy-break-justify", "justify")
	}
	if c.word97Breaks || c.compatMode > 0 && c.compatMode <= 11 {
		s.set("-ivy-line-break", "word97")
	} else {
		s.set("-ivy-line-break", "word")
	}
	s.set("-ivy-trailing-height", "none")
	s.set("-ivy-font-metrics", "win")
	return "html { " + s.String() + " }\n" + c.separatorRules()
}

// fontTable reads the generic family of each font of the font table, and
// the font that Word draws for it when Windows does not have it.
func (c *converter) fontTable(root roxmltree.Node) {
	for n := range root.Children() {
		if !n.IsElement() || n.TagName().Name() != "font" {
			continue
		}
		name := ooxml.Attr(n, "name")
		var panose ivyfont.Panose
		var sig ivyfont.Signature
		noSubstitute := false
		alt := ""
		for e := range n.Children() {
			if !e.IsElement() {
				continue
			}
			switch e.TagName().Name() {
			case "family":
				c.generic[strings.ToLower(name)] = map[string]string{
					"roman": "serif", "swiss": "sans-serif", "modern": "monospace",
					"script": "cursive", "decorative": "fantasy",
				}[ooxml.Attr(e, "val")]
			case "pitch":
				if ooxml.Attr(e, "val") == "fixed" {
					c.generic[strings.ToLower(name)] = "monospace"
				}
			case "charset":
				// a font of another character set than ANSI or the
				// default, such as of East Asia, takes no substitute: Word
				// finds a font of that script
				v, err := strconv.ParseUint(ooxml.Attr(e, "val"), 16, 8)
				noSubstitute = noSubstitute || err == nil && v > 1
			case "sig":
				// a font of Hebrew or Arabic takes no substitute: Word
				// finds a font of that script
				sig = fontSignature(e)
				noSubstitute = noSubstitute || ivyfont.RightToLeft(sig)
			case "panose1":
				if b, err := hex.DecodeString(ooxml.Attr(e, "val")); err == nil && len(b) == len(panose) {
					copy(panose[:], b)
				}
			case "altName":
				alt = strings.TrimSpace(ooxml.Attr(e, "val"))
			}
		}
		sub := wordSubstitute(name, panose, sig)
		if alt != "" && !ivyfont.WindowsHas(name) && ivyfont.WindowsHas(alt) {
			// Word draws the alternative name of the font table when
			// Windows has it: Corbel for Franklin Gothic Book in
			// poi/docx/stress023.docx.
			sub = alt
		}
		if sub != "" && !noSubstitute {
			c.substitutes[strings.ToLower(name)] = sub
		}
	}
}

// wordSubstitute returns the font that Word draws for the font name when
// Windows does not have it: the font of Windows for the script of the
// signature sig (D97), else the font with the nearest PANOSE number (D91),
// or "".
func wordSubstitute(name string, panose ivyfont.Panose, sig ivyfont.Signature) string {
	if ivyfont.WindowsHas(name) {
		return ""
	}
	sub, _ := ivyfont.NearestWindows(panose, sig)
	return sub
}

// fontSignature reads the signature of a font of the font table from the
// element w:sig e: the words usb0 to usb3 and csb0 and csb1, in
// hexadecimal. A word that does not parse is 0.
func fontSignature(e roxmltree.Node) ivyfont.Signature {
	var sig ivyfont.Signature
	word := func(name string) uint32 {
		v, err := strconv.ParseUint(ooxml.Attr(e, name), 16, 32)
		if err != nil {
			return 0
		}
		return uint32(v)
	}
	for i := range sig.Unicode {
		sig.Unicode[i] = word("usb" + strconv.Itoa(i))
	}
	for i := range sig.CodePages {
		sig.CodePages[i] = word("csb" + strconv.Itoa(i))
	}
	return sig
}

// check records an error if the context ends or the document grows past
// the limit of memory, and returns the first error of the conversion.
func (c *converter) check() error {
	if c.err != nil {
		return c.err
	}
	if err := c.ctx.Err(); err != nil {
		c.err = fmt.Errorf("converting docx: %w", err)
	} else if int64(c.body.Len()+c.endnoteText.Len()) > c.lim.MaxMemory {
		c.err = fmt.Errorf("xhtml of more than %d bytes: %w", c.lim.MaxMemory, ivy.ErrLimit)
	}
	return c.err
}

// enter goes one level deeper into the document. It returns false past the
// limit of depth, and the content there is left out.
func (c *converter) enter() bool {
	if c.depth >= c.lim.MaxDepth {
		c.deep = true
		return false
	}
	c.depth++
	return true
}

// leave goes one level up.
func (c *converter) leave() {
	c.depth--
}

// child returns the first child element of n with the local name name.
func child(n roxmltree.Node, name string) (roxmltree.Node, bool) {
	for c := range n.Children() {
		if c.IsElement() && c.TagName().Name() == name {
			return c, true
		}
	}
	return roxmltree.Node{}, false
}

// relationship returns the relationship id of the current part.
func (c *converter) relationship(id string) (ooxml.Relationship, bool) {
	rels, ok := c.rels[c.part]
	if !ok || rels == nil {
		rels = map[string]ooxml.Relationship{}
		list, err := c.d.doc.Relationships(c.part, c.lim)
		if err != nil {
			c.log.Debug("docx: relationships left out", "part", c.part, "err", err)
		}
		for _, r := range list {
			rels[r.ID] = r
		}
		c.rels[c.part] = rels
	}
	r, ok := rels[id]
	return r, ok
}

// file copies the part name into the FS of the source, and returns its
// path there, or false if the part cannot be read.
func (c *converter) file(name string) (string, bool) {
	if p, ok := c.files[name]; ok {
		return p, p != ""
	}
	c.files[name] = ""
	c.objects++
	if c.objects > c.lim.MaxObjects {
		c.log.Warn("docx: too many images, image left out", "part", name)
		return "", false
	}
	buf, err := c.d.doc.ReadPart(name)
	if err != nil {
		c.log.Warn("docx: image left out", "part", name, "err", err)
		return "", false
	}
	p := "media/" + strconv.Itoa(c.objects) + strings.ToLower(path.Ext(name))
	c.fs.Add(p, buf)
	c.files[name] = p
	return p, true
}
