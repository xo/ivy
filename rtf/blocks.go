package rtf

import (
	"bytes"
	"encoding/hex"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/ivy/internal/ebook"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// lineRatios are the heights of a single line of the fonts that documents
// use most, as a multiple of the font size.
var lineRatios = map[string]float64{
	"calibri": 1.2207, "carlito": 1.2207, "cambria": 1.1719, "caladea": 1.1719,
	"arial": 1.1499, "liberation sans": 1.1499, "helvetica": 1.1499,
	"arial narrow": 1.1499, "nimbus sans narrow": 1.1499,
	"times new roman": 1.1499, "liberation serif": 1.1499, "times": 1.1499,
	"courier new": 1.1328, "liberation mono": 1.1328, "courier": 1.1328,
	"verdana": 1.2153, "tahoma": 1.207,
	// the fonts of Windows that documents use besides, from the ascent,
	// the descent and the line gap of their hhea tables
	"arial black": 1.4102, "comic sans ms": 1.3936, "consolas": 1.1709,
	"constantia": 1.2207, "candara": 1.2207, "franklin gothic medium": 1.1338,
	"georgia": 1.1362, "impact": 1.2197, "lucida console": 1,
	"lucida sans unicode": 1.5366, "microsoft sans serif": 1.1318,
	"palatino linotype": 1.3491, "segoe ui": 1.3301, "trebuchet ms": 1.1611,
	"century gothic": 1.2261, "urw gothic": 1.2261,
}

// escape writes s to b with the characters of XML escaped. It leaves out
// the characters that XML 1.0 does not allow.
func escape(b *strings.Builder, s string, attr bool) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch {
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '&':
			b.WriteString("&amp;")
		case r == '"' && attr:
			b.WriteString("&quot;")
		case r == '\t':
			if attr {
				b.WriteString("&#9;")
			} else {
				b.WriteRune(r)
			}
		case r < 0x20, r == 0xfffe, r == 0xffff, r == utf8.RuneError && size == 1:
		default:
			b.WriteRune(r)
		}
	}
}

// attrText returns s escaped for an attribute.
func attrText(s string) string {
	var b strings.Builder
	escape(&b, s, true)
	return b.String()
}

// pt formats a length in twips as points for CSS.
func pt(twips int) string {
	return num(float64(twips)/20) + "pt"
}

// num formats a number for CSS, with 2 decimals at most.
func num(v float64) string {
	return strconv.FormatFloat(float64(int64(v*100+map[bool]float64{true: -0.5, false: 0.5}[v < 0]))/100, 'f', -1, 64)
}

// lineNum returns the value of line-height of the multiple v of the font
// size, with 4 decimals, as the package docx gives it. num keeps 2, which
// makes a line of Calibri 0.3% too low.
func lineNum(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e4)/1e4, 'f', -1, 64)
}

// css builds the declarations of a style attribute.
type css struct {
	b strings.Builder
}

// set adds the declaration name: value.
func (c *css) set(name, value string) {
	if value == "" {
		return
	}
	if c.b.Len() > 0 {
		c.b.WriteString("; ")
	}
	c.b.WriteString(name + ": " + value)
}

// String returns the declarations.
func (c *css) String() string {
	return c.b.String()
}

// color returns the color i of the color table, or "".
func (c *converter) color(i int) string {
	if i <= 0 || i >= len(c.colors) {
		return ""
	}
	return c.colors[i]
}

// family returns the value of font-family of the font f, and the name of
// the font that draws it: the name of f, or the font that Word draws for
// it (substitute).
func (c *converter) family(f int) (string, string) {
	family := c.families(f)
	if family == "" {
		return "", ""
	}
	if sub := c.substitute(c.fonts[f]); sub != "" {
		return family, sub
	}
	return family, strings.TrimSpace(c.fonts[f].name)
}

// substitute returns the font that Word draws for the font e when neither
// the program nor Windows has it: the font of Windows with the nearest
// PANOSE number of \panose (D91), or "". A font of another character set
// than ANSI or the default, such as of East Asia, takes "": Word finds a
// font of that script.
func (c *converter) substitute(e *fontEntry) string {
	if e == nil {
		return ""
	}
	if e.sub != nil {
		return *e.sub
	}
	sub := ""
	name := strings.TrimSpace(e.name)
	var p ivyfont.Panose
	if b, err := hex.DecodeString(e.panose); err == nil && len(b) == len(p) && e.charset <= 1 &&
		name != "" && !ivyfont.WindowsHas(name) && !c.hasFont(name) {
		copy(p[:], b)
		// a font table of RTF gives no signature
		sub, _ = ivyfont.NearestWindows(p, ivyfont.Signature{})
	}
	e.sub = &sub
	return sub
}

// fontCharset returns the value of -ivy-font-charset of the font f: 0 for
// a font of the font table that Office draws in another font, else "".
// Word draws the text of Arial Unicode MS, which neither the program nor
// the Windows VM of the review has, in Arial with any \fcharset or none.
// It draws its East Asian text in MS Gothic for the \fcharset 128
// (eastAsianSubstitute), else in the East Asian font of Word, Yu Gothic
// for Japanese (the c134 probes of round 24). The layout draws it in
// Arial for the charset 0 (D104).
func (c *converter) fontCharset(f int) string {
	e, ok := c.fonts[f]
	if !ok {
		return ""
	}
	if _, ok := ivyfont.OfficeSubstitute(e.name); !ok {
		return ""
	}
	return "0"
}

// eastAsianSubstitute returns the font that Word draws the East Asian text
// of the font e in, when Office draws e in another font and the \fcharset
// of e is Japanese, such as MS Gothic for Arial Unicode MS of the charset
// 128, or "" (fontCharset). The probes measured no other charset.
func eastAsianSubstitute(e *fontEntry) string {
	if eastAsianCharsets[e.charset] != "ja" {
		return ""
	}
	if _, ok := ivyfont.OfficeSubstitute(e.name); !ok {
		return ""
	}
	sub, _ := ivyfont.OfficeCharsetSubstitute(e.name, e.charset)
	return sub
}

// hasFont reports whether the fonts of the program hold the font name.
func (c *converter) hasFont(name string) bool {
	key := strings.ToLower(name)
	if v, ok := c.hasFonts[key]; ok {
		return v
	}
	if c.fontDB == nil {
		c.fontDB = fontdb.Of(c.d.cfg)
	}
	if c.hasFonts == nil {
		c.hasFonts = map[string]bool{}
	}
	_, ok := fontdb.Find(c.fontDB, name, 400, false)
	c.hasFonts[key] = ok
	return ok
}

// families returns the value of font-family of the fonts, in order, with
// the generic family of the first font that the font table names, or "".
func (c *converter) families(fonts ...int) string {
	var b strings.Builder
	generic := ""
	for _, f := range fonts {
		e, ok := c.fonts[f]
		if !ok || strings.TrimSpace(e.name) == "" {
			continue
		}
		if generic == "" {
			generic = e.generic
			if generic == "" || generic == "symbol" {
				generic = "serif"
			}
		}
		b.WriteByte('"')
		for _, r := range strings.TrimSpace(e.name) {
			if r == '"' || r == '\\' {
				b.WriteByte('\\')
			}
			if r >= 0x20 && r != 0x7f {
				b.WriteRune(r)
			}
		}
		b.WriteString(`", `)
		if sub := c.substitute(e); sub != "" {
			b.WriteString(`"` + sub + `", `)
		}
		if sub := eastAsianSubstitute(e); sub != "" {
			b.WriteString(`"` + sub + `", `)
		}
	}
	if generic == "" {
		return ""
	}
	return b.String() + generic
}

// The values of \fcharset of the East Asian fonts, and their languages.
var eastAsianCharsets = map[int]string{128: "ja", 129: "ko", 134: "zh-CN", 136: "zh-TW"}

// eastAsianFont reports whether the properties p have an East Asian font
// other than the font of the run: the font of \dbch\af, if it has the
// \fcharset of an East Asian font.
func (c *converter) eastAsianFont(p charProps) bool {
	if p.fontEA < 0 || p.fontEA == p.font {
		return false
	}
	e, ok := c.fonts[p.fontEA]
	if !ok || strings.TrimSpace(e.name) == "" {
		return false
	}
	_, cjk := eastAsianCharsets[e.charset]
	return cjk
}

// eastAsianLang returns the language of the East Asian text of the
// properties p: the language of \langfe, else the language of the
// \fcharset of the East Asian font, or "".
func (c *converter) eastAsianLang(p charProps) string {
	if p.langEA > 0 && p.langEA != 1024 {
		if v := ebook.LCIDLanguage(uint32(p.langEA)); v != "" {
			return v
		}
	}
	for _, f := range [...]int{p.fontEA, p.font} {
		if e, ok := c.fonts[f]; ok {
			if v, cjk := eastAsianCharsets[e.charset]; cjk {
				return v
			}
		}
	}
	return ""
}

// runStyle returns the style attribute of a run with the properties p. A
// paragraph has the font and the size of \plain, so a run states the
// properties that differ from \plain.
func (c *converter) runStyle(p charProps) string {
	var s css
	if ea := c.eastAsianFont(p); ea {
		// the East Asian font comes after the font of the run, and the
		// layout takes a character that the first font does not have from
		// it
		s.set("font-family", c.families(p.font, p.fontEA))
	} else if family, _ := c.family(p.font); family != "" {
		s.set("font-family", family)
	}
	s.set("-ivy-font-charset", c.fontCharset(p.font))
	// A run states its font and its size, since its paragraph has those of
	// its mark.
	size := float64(p.size) / 2
	if p.vertical != 0 {
		size *= 0.65
	}
	s.set("font-size", num(size)+"pt")
	if p.bold {
		s.set("font-weight", "bold")
	}
	if p.italic {
		s.set("font-style", "italic")
	}
	if v := c.color(p.color); v != "" {
		s.set("color", v)
	}
	var lines []string
	if p.underline {
		lines = append(lines, "underline")
	}
	if p.strike {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		s.set("text-decoration-line", strings.Join(lines, " "))
	}
	if v := c.color(p.highlight); v != "" {
		s.set("background-color", v)
	} else if v := c.color(p.background); v != "" {
		s.set("background-color", v)
	}
	if p.caps {
		s.set("text-transform", "uppercase")
	} else if p.smallCaps {
		s.set("font-variant-caps", "small-caps")
	}
	switch p.vertical {
	case 1:
		s.set("vertical-align", "super")
	case 2:
		s.set("vertical-align", "sub")
	}
	if p.spacing != 0 {
		s.set("letter-spacing", pt(p.spacing))
	}
	if p.kerning > 0 && p.size >= p.kerning {
		// Word kerns only the text of \kerning, from its size up.
		s.set("font-kerning", "normal")
	}
	return s.String()
}

// paraStyle returns the style attribute of a paragraph with the properties
// p, whose mark has the properties ch, at the place bx in a box of
// borders.
func (c *converter) paraStyle(p paraProps, ch charProps, brk string, bx box) string {
	var s css
	if brk != "" {
		s.set("break-before", brk)
	}
	c.hyphenationStyle(&s, p)
	// The paragraph has the font and the size of its mark, which give the
	// least height of its lines, as in Word, and its runs state theirs.
	family, name := c.family(ch.font)
	charset := c.fontCharset(ch.font)
	if family == "" {
		family, _ = c.family(c.docFont)
		charset = c.fontCharset(c.docFont)
	}
	s.set("font-family", family)
	s.set("-ivy-font-charset", charset)
	size := float64(ch.size) / 2
	if size <= 0 {
		size = 12
	}
	s.set("font-size", num(size)+"pt")
	// Word draws a border at the left or at the right outside the
	// indent, at its distance from the text
	sides := paraSides(p, bx)
	if left := p.left - c.borderEdge(sides[sideLeft]); left != 0 {
		s.set("margin-left", pt(left))
	}
	if right := p.right - c.borderEdge(sides[sideRight]); right != 0 {
		s.set("margin-right", pt(right))
	}
	if p.first != 0 {
		s.set("text-indent", pt(p.first))
	}
	if c.defTab > 0 && c.defTab != 720 {
		s.set("tab-size", pt(c.defTab))
	}
	s.set("-ivy-tab-stops", tabStops(p))
	boxed := p.shading > 0
	for _, b := range sides {
		boxed = boxed || b.on
	}
	// With \htmautsp, the spacing before is a margin, which collapses with
	// the margin of the spacing after, as Word puts the larger of the two.
	// Else it is a padding, which does not collapse, as Word adds the two.
	// A paragraph with a border or a shading keeps a margin, which its
	// border and its shading do not hold. The spacing after is a margin,
	// which the bottom of a page cuts, as in Word.
	// A paragraph in a box of borders with the paragraph before it holds
	// the spacing between them in the box, below the border between them.
	switch top := sides[sideTop]; {
	case bx.joinPrev:
		if v := bx.gap + borderSpace(top); v > 0 {
			s.set("padding-top", pt(v))
		}
	case top.on:
		s.set("padding-top", pt(borderSpace(top)))
		if p.before > 0 {
			s.set("margin-top", pt(p.before))
		}
	case p.before > 0:
		s.set(map[bool]string{true: "margin-top", false: "padding-top"}[boxed || c.htmlSpacing], pt(p.before))
	}
	switch bottom := sides[sideBottom]; {
	case bx.joinNext:
		if p.after > 0 {
			s.set("padding-bottom", pt(p.after))
		}
	case bottom.on:
		s.set("padding-bottom", pt(borderSpace(bottom)))
		if p.after > 0 {
			s.set("margin-bottom", pt(p.after))
		}
	case p.after > 0:
		s.set("margin-bottom", pt(p.after))
	}
	for k, b := range sides {
		if !b.on {
			continue
		}
		side := [...]string{"top", "left", "bottom", "right"}[k]
		v, _ := c.borderCSS(b)
		s.set("border-"+side, v)
		if lines := borderLines(b); lines != "" {
			s.set("-ivy-border-"+side+"-lines", lines)
		}
		if k == sideLeft || k == sideRight {
			s.set("padding-"+side, pt(borderSpace(b)))
		}
	}
	if v := c.color(p.shading); v != "" {
		s.set("background-color", v)
	}
	ratio, ok := c.fontLine(name)
	if !ok {
		ratio = 1.15
	}
	// On a grid of lines, Word gives a line as many lines of the grid as
	// its tallest run needs, and multiplies them for the spacing. It
	// centers the text of a single line in its lines of the grid, as CSS
	// does.
	pitch := 0.0
	if p.grid && c.section.lineGrid && c.section.linePitch > 0 && !p.noSnap {
		pitch = float64(c.section.linePitch) / 20
	}
	switch {
	case pitch > 0 && (p.line == 0 || p.line == 240 && p.lineMultiple):
		// each line takes the lines of the grid of its runs
		s.set("line-height", lineNum(ratio))
		s.set("-ivy-line-grid", num(pitch)+"pt")
	case pitch > 0 && p.line > 0 && p.lineMultiple:
		mult := 1.0
		if p.line > 0 {
			mult = min(float64(p.line)/240, 10)
		}
		s.set("line-height", num(math.Ceil(ratio*size/pitch-0.01)*pitch*mult)+"pt")
		// the fonts of the runs do not change the height of the lines
		s.set("-ivy-line-rule", "exact")
		if mult > 1 && p.flow {
			s.set("-ivy-line-multiple", num(mult)+" last")
		} else if mult > 1 {
			s.set("-ivy-line-multiple", num(mult))
		}
	case p.line > 0 && p.lineMultiple:
		s.set("line-height", lineNum(min(float64(p.line)/240, 10)*ratio))
		// Word puts the line gap of a single line above its text, and
		// the extra space of the lines below it
		multiple := lineMultiple(min(float64(p.line)/240, 10), eastAsianName(name))
		if p.flow && p.line > 240 {
			// the last line of a page of the body can pass the bottom of
			// the page by that extra space, as in the package docx
			multiple += " last"
		}
		s.set("-ivy-line-multiple", multiple)
	case p.line > 0 && float64(p.line)/20 > ratio*size:
		s.set("line-height", pt(p.line))
	case p.line < 0:
		// the runs of a line of an exact height do not change it (D77)
		s.set("line-height", pt(-p.line))
		s.set("-ivy-line-rule", "exact")
	default:
		s.set("line-height", lineNum(ratio))
		s.set("-ivy-line-multiple", lineMultiple(1, eastAsianName(name)))
	}
	switch p.align {
	case 'c':
		s.set("text-align", "center")
	case 'r':
		s.set("text-align", "right")
	case 'j':
		s.set("text-align", "justify")
	}
	if p.pageBrk && brk == "" {
		s.set("break-before", "page")
	}
	if p.keepNext {
		s.set("break-after", "avoid")
	}
	if p.keepLines {
		s.set("break-inside", "avoid")
	}
	if p.widow {
		s.set("orphans", "2")
		s.set("widows", "2")
	}
	if p.noLine {
		s.set("-ivy-line-numbers", "none")
	}
	return s.String()
}

// lineMarkSep ends the marks of the heights of the lines of the runs,
// which runLines replaces. XML does not allow it, so the text of a run
// never holds it.
const lineMarkSep = "\x01"

// lineRatio returns the height of a single line of the font f, as a
// multiple of its size, and false for a font that fontLine does not know.
func (c *converter) lineRatio(f int) (float64, bool) {
	e, ok := c.fonts[f]
	if !ok {
		return 0, false
	}
	ratio, ok := c.fontLine(e.name)
	if word, east := fontdb.WordEastAsian(e.name); !ok && east {
		// the line of the East Asian font that Word draws
		return c.fontLine(word)
	}
	if !ok {
		ratio, ok = c.fontLine(c.substitute(e))
	}
	return ratio, ok
}

// fontLine returns the height of a single line of the font name, as a
// multiple of its size, and true: the height of lineRatios, else the line
// that Word gives a font of the Windows VM of the review
// (ivyfont.WindowsLine), such as 1.2207 for Corbel, else the line from
// the metrics of a font of the program that the table of the fonts of
// Windows does not hold, such as 1.362 for Noto Sans (fontdb.WordLine,
// D111). It returns false for another font.
func (c *converter) fontLine(name string) (float64, bool) {
	name = strings.TrimSpace(name)
	if r, ok := lineRatios[strings.ToLower(name)]; ok {
		return r, true
	}
	if r, ok := ivyfont.WindowsLine(name); ok {
		return r, true
	}
	if name == "" || !c.hasFont(name) {
		return 0, false
	}
	return fontdb.WordLine(c.fontDB, name)
}

// eastAsianName reports whether the font name is a font of East Asia of
// the Windows VM of the review, whose line ivyfont.WindowsMetrics
// .EastAsianLine gives. Word puts about half of the space of such a line
// that the font does not cover above its text, and the rest below, as CSS
// does (D111).
func eastAsianName(name string) bool {
	name = strings.TrimSpace(name)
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

// eastAsianLine reports whether the font f, or the font that Word draws
// for it (fontdb.WordEastAsian, substitute), is a font of East Asia
// (eastAsianName).
func (c *converter) eastAsianLine(f int) bool {
	e, ok := c.fonts[f]
	if !ok {
		return false
	}
	word, _ := fontdb.WordEastAsian(e.name)
	return eastAsianName(e.name) || eastAsianName(word) || eastAsianName(c.substitute(e))
}

// lineMultiple returns the value of -ivy-line-multiple of the multiple
// mult, with 'center' for the line of a font of East Asia.
func lineMultiple(mult float64, eastAsian bool) string {
	if eastAsian {
		return num(mult) + " center"
	}
	return num(mult)
}

// lineMark returns the mark of the height of a single line of the font of
// a run of the text s with the properties p (lineFont), for the style of
// the run, or "". The properties of the paragraph of the run are known
// only at its end, where runLines replaces the mark. The mark of a font of
// East Asia ends with "c" (eastAsianLine). Hangul in a font of East Asia of
// another language takes the line of the Korean font of Word (hangulFont).
// The mark also holds the font of the run, its size in half points and the
// number of its characters that are not spaces, which give the font of the
// lines of the paragraph. The size of a raised or a lowered run is 0,
// as such a run does not give it.
func (c *converter) lineMark(p charProps, s string) string {
	f := c.lineFont(p, s)
	ratio, ok := c.lineRatio(f)
	eastAsian := c.eastAsianLine(f)
	if word, found := c.hangulFont(f, s); found {
		if r, has := c.fontLine(word); has {
			ratio, ok, eastAsian = r, true, eastAsianName(word)
		}
	}
	if !ok {
		return ""
	}
	mark := strconv.FormatFloat(ratio, 'f', 4, 64)
	if eastAsian {
		mark += "c"
	}
	size := p.size
	if p.vertical != 0 {
		size = 0
	}
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	mark += " " + strconv.Itoa(p.font) + " " + strconv.Itoa(size) + " " + strconv.Itoa(n)
	return lineMarkSep + mark + lineMarkSep
}

// hangulFont returns the font that Word draws the Hangul of the text s
// with, and true, when the font f is a font of East Asia of another
// language than Korean: the Korean font of Word
// (fontdb.WordEastAsianLang). Word gives the run the line of that font:
// the Hangul numbers of 新細明體 in libreoffice/rtf/cjklist24.rtf take two
// lines of the grid, where the Han numbers of cjklist16 take one.
func (c *converter) hangulFont(f int, s string) (string, bool) {
	e, ok := c.fonts[f]
	if !ok || !strings.ContainsFunc(s, func(r rune) bool { return fontdb.LangOfRune(r) == fontdb.Korean }) {
		return "", false
	}
	_, lang, ok := fontdb.ClassifyName(e.name)
	if !ok {
		var tag string
		if tag, ok = eastAsianCharsets[e.charset]; ok {
			lang = fontdb.ParseLang(tag)
		}
	}
	if !ok || lang == fontdb.Korean || lang == fontdb.NoLang {
		return "", false
	}
	return fontdb.WordEastAsianLang(fontdb.Korean)
}

// runLines replaces the marks of lineMark in the HTML of a paragraph with
// the properties p, whose mark has the properties ch, and returns the
// properties of the font of the lines of the paragraph. Word gives a line
// the height of the tallest font in it, so a run of another font has the
// height of a line of its own font, times the multiple of the spacing of
// the lines. Lines of a height in points leave the marks out. Word gives
// the font of the mark only to a line without text, so a paragraph with
// text takes the font and the size of most of its text, as in the package
// docx (libreoffice/rtf/tdf108947.rtf). A paragraph that ends with a line
// break keeps the font of its mark, which its last line, without text,
// takes.
func (c *converter) runLines(para string, p paraProps, ch charProps) (string, charProps) {
	if !strings.Contains(para, lineMarkSep) {
		return para, ch
	}
	if !endsWithBreak(strings.ReplaceAll(para, lineMarkSep, "")) {
		if f, size, ok := mostText(para); ok {
			ch.font, ch.size = f, size
		}
	}
	mult := 0.0
	switch {
	case p.line == 0:
		mult = 1
	case p.line > 0 && p.lineMultiple:
		mult = min(float64(p.line)/240, 10)
	}
	own, ok := c.lineRatio(ch.font)
	if !ok {
		own = 1.15
	}
	ownEastAsian := c.eastAsianLine(ch.font)
	var b strings.Builder
	for {
		start := strings.Index(para, lineMarkSep)
		if start < 0 {
			break
		}
		end := strings.Index(para[start+1:], lineMarkSep)
		if end < 0 {
			break
		}
		end += start + 1
		b.WriteString(para[:start])
		mark, _, _ := strings.Cut(para[start+1:end], " ")
		mark, eastAsian := strings.CutSuffix(mark, "c")
		if ratio, err := strconv.ParseFloat(mark, 64); err == nil && mult > 0 && ratio != own {
			b.WriteString("; line-height: " + strconv.FormatFloat(ratio*mult, 'f', 4, 64))
		}
		if mult > 0 && eastAsian != ownEastAsian {
			// a run of a font of East Asia has half of the line gap of
			// its single line above its text, and a run of another font
			// has all of it
			b.WriteString("; -ivy-line-multiple: " + lineMultiple(mult, eastAsian))
		}
		para = para[end+1:]
	}
	b.WriteString(strings.ReplaceAll(para, lineMarkSep, ""))
	return b.String(), ch
}

// mostText returns the font and the size in half points of most of the
// text of the runs of the marks of lineMark in the HTML of a paragraph. It
// returns false when no run of a known font and size has text, and when
// most of the text has the line of a font of East Asia, which the line of
// the paragraph does not take (eastAsianLine).
func mostText(para string) (font, size int, ok bool) {
	type key struct {
		font, size int
		eastAsian  bool
	}
	count := map[key]int{}
	var best key
	most := 0
	for i, part := range strings.Split(para, lineMarkSep) {
		if i%2 == 0 {
			continue
		}
		fields := strings.Fields(part)
		if len(fields) != 4 {
			continue
		}
		f, err1 := strconv.Atoi(fields[1])
		sz, err2 := strconv.Atoi(fields[2])
		n, err3 := strconv.Atoi(fields[3])
		if err1 != nil || err2 != nil || err3 != nil || sz <= 0 || n <= 0 {
			continue
		}
		k := key{f, sz, strings.HasSuffix(fields[0], "c")}
		count[k] += n
		if count[k] > most {
			best, most = k, count[k]
		}
	}
	return best.font, best.size, most > 0 && !best.eastAsian
}

// tabStops returns the value of -ivy-tab-stops of a paragraph with the
// properties p, or "" for the default stops. The stops are in the order of
// their positions, and the last stop at a position wins. The hanging
// indent is a stop too, as in Word.
func tabStops(p paraProps) string {
	stops := slices.Clone(p.tabs)
	if p.first < 0 && p.left > 0 && p.left < 31680 {
		stops = append([]tabStop{{pos: p.left}}, stops...)
	}
	if len(stops) == 0 {
		return ""
	}
	slices.SortStableFunc(stops, func(a, b tabStop) int { return a.pos - b.pos })
	var b strings.Builder
	for i, t := range stops {
		if i+1 < len(stops) && stops[i+1].pos == t.pos {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(pt(t.pos))
		switch t.align {
		case 'c':
			b.WriteString(" center")
		case 'r':
			b.WriteString(" right")
		case 'd':
			b.WriteString(" decimal")
		default:
			b.WriteString(" left")
		}
		if t.leader != "" {
			b.WriteString(" '" + t.leader + "'")
		}
	}
	return b.String()
}

// endParagraph ends the current paragraph of the target of s. A
// paragraph out of the table of its level closes the tables that nest
// deeper.
func (c *converter) endParagraph(s *state) {
	c.flushBytes(s)
	t := s.target
	c.flushRun(t)
	if t.join != nil {
		// the paragraph takes the properties of the paragraph that it
		// joins, when both are at the same level of tables
		if paraLevel(*t.join) == paraLevel(s.par) {
			par := s.par
			s.par = *t.join
			defer func() { s.par = par }()
		}
		t.join = nil
	}
	s.par.grid = t == c.body
	c.listMarker(s)
	lvl := paraLevel(s.par)
	if lvl > 0 && c.row.noStyle {
		c.normalSpacing(&s.par)
	}
	c.closeTables(t, lvl)
	out := &t.out
	if lvl > 0 {
		out = &t.level(lvl).cell
	}
	frame := c.paraFrame(t, s.par, lvl)
	s.par.flow = t == c.body && lvl == 0 && !frame.set && !c.inNote()
	if frame != t.frame {
		c.closeFrame(t)
	}
	if t == c.body && lvl == 0 {
		c.openSection()
	}
	if frame != t.frame {
		c.openFrame(t, frame)
	}
	if t.breakNext == "page" && c.floatsBeforeBreak(t, out) {
		// the paragraph held only its shapes, and its mark stays on the
		// line of the break, so the break goes to the next paragraph
		return
	}
	var bx box
	if joinBox(&t.box, out, s.par, frame, t.breakNext) {
		// the paragraph before shares the box, with no border at its
		// bottom and its spacing after in the box
		l := &t.box
		l.bx.joinNext = true
		out.Truncate(l.at)
		out.WriteString(`<p style="` + attrText(c.paraStyle(l.par, l.chr, l.brk, l.bx)) + `"` + l.rest)
		bx.joinPrev, bx.gap = true, s.par.before
		if c.htmlSpacing {
			bx.gap = max(s.par.before-l.par.after, 0)
		}
	}
	at := out.Len()
	brk := t.breakNext
	// a paragraph that holds only shapes that float has the line of its
	// mark, as in Word
	floats := t.floats > 0 && t.floats == t.para.Len() && t.marker == ""
	para, line := c.runLines(marker(t), s.par, s.chr)
	out.WriteString(`<p style="` + attrText(c.paraStyle(s.par, line, brk, bx)) + `"`)
	rest := out.Len()
	out.WriteString(">")
	t.breakNext = ""
	if para == "" {
		out.WriteString("<br/>")
	} else {
		out.WriteString(para)
		if floats || endsWithBreak(para) {
			// a line break at the end of a paragraph starts a line of
			// its own in Word, which a break at the end of a block of
			// HTML does not
			out.WriteString("<br/>")
		}
	}
	out.WriteString("</p>")
	t.lastOut, t.lastEnd = out, out.Len()
	t.para.Reset()
	t.floats = 0
	t.box = lastBox{}
	for _, b := range s.par.borders {
		if b.on {
			html := string(out.Bytes()[at:])
			t.box = lastBox{
				out: out, at: at, html: html, rest: html[rest-at:],
				par: s.par, chr: line, brk: brk, bx: bx, frame: frame,
			}
			break
		}
	}
}

// joinNext reports whether the paragraph of the target of s goes on in the
// next paragraph, because \par is hidden. Word shows a paragraph whose mark
// is hidden on one line with the next paragraph. The line has the
// properties of the first of them that shows text, or of the last when
// none shows text (libreoffice/rtf/hidden-para-separator.rtf). A
// paragraph of a list keeps its mark.
func (c *converter) joinNext(s *state) bool {
	t := s.target
	if !s.chr.hidden || t.marker != "" {
		return false
	}
	c.flushBytes(s)
	c.flushRun(t)
	if t.join == nil && t.para.Len() > 0 {
		par := s.par
		t.join = &par
	}
	return true
}

// floatsBeforeBreak moves the shapes that float at the start of the
// current paragraph of t, after a page break, to the end of the paragraph
// of the break, which is the last paragraph of out. Word places them from
// the line of the break, before the break, and keeps there the mark of a
// paragraph that holds only such shapes
// (libreoffice/rtf/tdf153613-anchored-after-pg-break5.rtf). It reports
// whether the paragraph held only the shapes, and then resets it.
func (c *converter) floatsBeforeBreak(t *target, out *bytes.Buffer) bool {
	para := t.para.String()
	at := min(t.floats, len(para))
	if at == 0 || t.marker != "" || t.box.out != nil || t.lastOut != out || t.lastEnd != out.Len() {
		return false
	}
	// Only the end of out changes, so that a file of many such breaks
	// takes time in proportion to its size.
	html := out.Bytes()
	if !bytes.HasSuffix(html, []byte("</p>")) {
		return false
	}
	end := len(html) - len("</p>")
	if bytes.HasSuffix(html[:end], []byte("<br/>")) {
		end -= len("<br/>")
	}
	tail := string(html[end:])
	out.Truncate(end)
	out.WriteString(para[:at])
	out.WriteString(tail)
	t.lastEnd = out.Len()
	t.para.Reset()
	t.para.WriteString(para[at:])
	t.floats = 0
	if para[at:] != "" {
		return false
	}
	t.para.Reset()
	return true
}

// box is the place of a paragraph in a box of borders that it shares with
// the paragraphs before and after it. joinPrev and joinNext are set when it
// shares the box with the paragraph before it or after it, and gap is the
// spacing in twips in the box before a paragraph of joinPrev.
type box struct {
	joinPrev, joinNext bool
	gap                int
}

// lastBox is the last paragraph of a target with a border, which waits for
// the next paragraph, so that the two share a box when they have the same
// borders. out is the buffer of the paragraph, or nil when the last
// paragraph has no border, html its XHTML from at, and rest its XHTML
// after the style.
type lastBox struct {
	out   *bytes.Buffer
	at    int
	html  string
	rest  string
	par   paraProps
	chr   charProps
	brk   string
	bx    box
	frame frameProps
}

// paraSides returns the borders of the paragraph p at the top, the left,
// the bottom and the right, at the place bx in a box. A paragraph that
// shares the box of the paragraph before it has the border between
// paragraphs at the top, and one that shares the box of the paragraph
// after it has no border at the bottom. The bar is at the left of a
// paragraph without a border there.
func paraSides(p paraProps, bx box) [4]border {
	b := p.borders
	sides := [4]border{b[sideTop], b[sideLeft], b[sideBottom], b[sideRight]}
	if bx.joinPrev {
		sides[sideTop] = b[sideBetween]
	}
	if bx.joinNext {
		sides[sideBottom] = border{}
	}
	if !sides[sideLeft].on {
		sides[sideLeft] = b[sideBar]
	}
	return sides
}

// borderCSS returns the value of CSS of the border b, and its width in
// twips. A border without \brdrw has the width of half a point. A double
// line has three times the width of its line, and a line of \brdrth twice
// its width. A border thin-thick or thick-thin has the width of its lines,
// see borderLines.
func (c *converter) borderCSS(b border) (string, int) {
	w := b.width
	if w <= 0 {
		w = 10
	}
	style := "solid"
	if _, total := ebook.WordBorderLines(b.style, float64(min(w, 120))/20); total > 0 {
		color := c.color(b.color)
		if color == "" {
			color = "black"
		}
		w = int(math.Round(total * 20))
		return pt(w) + " double " + color, w
	}
	switch {
	case b.style == "db" || b.style == "triple" || strings.HasPrefix(b.style, "tnth") || strings.HasPrefix(b.style, "thtn"):
		style = "double"
		w *= 3
	case b.style == "th":
		w *= 2
	case b.style == "dot":
		style = "dotted"
	case strings.HasPrefix(b.style, "dash"):
		style = "dashed"
	}
	w = min(w, 120)
	color := c.color(b.color)
	if color == "" {
		color = "black"
	}
	return pt(w) + " " + style + " " + color, w
}

// borderLines returns the value of -ivy-border-top-lines of the border b,
// or "" for a border that is not thin-thick, thick-thin or
// thin-thick-thin (D99).
func borderLines(b border) string {
	w := b.width
	if w <= 0 {
		w = 10
	}
	lines, _ := ebook.WordBorderLines(b.style, float64(min(w, 120))/20)
	return lines
}

// borderEdge returns the width of the border b with its distance from the
// text, in twips, or 0 for no border.
func (c *converter) borderEdge(b border) int {
	if !b.on {
		return 0
	}
	_, w := c.borderCSS(b)
	return w + borderSpace(b)
}

// borderSpace returns the distance of the border b from the text in twips,
// or 0 for no border.
func borderSpace(b border) int {
	if !b.on {
		return 0
	}
	return b.space
}

// joinBox reports whether the paragraph p shares the box of its borders
// with the last paragraph l, in the frame f. Word groups the paragraphs
// that follow each other in the same cell, or out of the tables in the same
// frame, with the same borders, of which one at least draws a line, and the
// same indents. A break of the page before p starts a new box.
func joinBox(l *lastBox, out *bytes.Buffer, p paraProps, f frameProps, brk string) bool {
	if l.out == nil || l.out != out || out.Len() != l.at+len(l.html) || brk != "" || p.pageBrk {
		return false
	}
	a := l.par
	if a.borders != p.borders || a.left != p.left || a.right != p.right || paraLevel(a) != paraLevel(p) || l.frame != f {
		return false
	}
	return string(out.Bytes()[l.at:]) == l.html
}

// endsWithBreak reports whether the HTML of a paragraph ends with a line
// break, before the ends of its elements.
func endsWithBreak(para string) bool {
	for {
		s, ok := strings.CutSuffix(para, "</span>")
		if !ok {
			s, ok = strings.CutSuffix(para, "</a>")
		}
		if !ok {
			return strings.HasSuffix(para, "<br/>")
		}
		para = s
	}
}

// tableLevel is the table of a target at one level of nesting: the rows
// that wait for the end of the table, the cells of the current row, and
// the blocks of the current cell.
type tableLevel struct {
	open bool
	row  []string
	cell bytes.Buffer
	rows []tableRow
}

// maxNesting is the deepest level of the tables that nest. A table that
// nests deeper is part of the table at that level.
const maxNesting = 16

// level returns the table of the level n of t, from 1.
func (t *target) level(n int) *tableLevel {
	n = min(max(n, 1), maxNesting)
	for len(t.levels) < n {
		t.levels = append(t.levels, &tableLevel{})
	}
	return t.levels[n-1]
}

// paraLevel returns the level of the table of a paragraph with the
// properties p, from 1, or 0 for a paragraph out of a table.
func paraLevel(p paraProps) int {
	if !p.inTable {
		return 0
	}
	return min(max(p.itap, 1), maxNesting)
}

// cellLevel returns the level of the table of the cell or the row that
// \cell or \row ends, or \nestcell or \nestrow when nested is set.
func cellLevel(p paraProps, nested bool) int {
	if !nested {
		return 1
	}
	return max(paraLevel(p), 2)
}

// normalSpacing gives p the spacing of the style Normal where p has
// none of its own: the spacing before and after it and the spacing of
// its lines. Word does so for a paragraph in a cell of a row without a
// table style.
func (c *converter) normalSpacing(p *paraProps) {
	normal := &state{chr: c.defaultChar(), par: c.defaultPara()}
	c.applyStyle(normal, 'p', 0)
	n := normal.par
	if p.before == 0 {
		p.before = n.before
	}
	if p.after == 0 {
		p.after = n.after
	}
	if p.line == 0 {
		p.line, p.lineMultiple = n.line, n.lineMultiple
	}
}

// endCell ends the current cell of a row of a table at the level of
// cellLevel.
func (c *converter) endCell(s *state, nested bool) {
	c.flushBytes(s)
	t := s.target
	c.flushRun(t)
	lvl := cellLevel(s.par, nested)
	if t.para.Len() > 0 || c.row.noStyle {
		s.par.inTable = true
		s.par.itap = max(s.par.itap, lvl)
		c.endParagraph(s)
	}
	c.closeTables(t, lvl)
	l := t.level(lvl)
	if len(l.row) < 1024 {
		l.row = append(l.row, l.cell.String())
	}
	l.cell.Reset()
}

// endRow ends the current row of a table at the level of cellLevel, with
// the definition of the row. The rows of a table wait for its end, as the
// edges of the cells of all its rows make its columns.
func (c *converter) endRow(s *state, nested bool) {
	c.flushBytes(s)
	t := s.target
	c.flushRun(t)
	lvl := cellLevel(s.par, nested)
	l := t.level(lvl)
	if t.para.Len() > 0 || l.cell.Len() > 0 {
		c.endCell(s, nested)
	}
	c.closeTables(t, lvl)
	if !l.open {
		if t == c.body && lvl == 1 {
			c.openSection()
		}
		l.open = true
	}
	def := c.row
	def.cells = append([]cellDef(nil), c.row.cells...)
	if len(l.rows) < c.lim.MaxObjects {
		l.rows = append(l.rows, tableRow{def: def, cells: append([]string(nil), l.row...)})
	}
	l.row = l.row[:0]
}

// tableRow is a row of a table that waits for the end of the table: its
// definition and the XHTML of its cells.
type tableRow struct {
	def   rowDef
	cells []string
}

// edges returns the edges of the cells of the row r, in twips, one more
// than its cells.
func (r *rowDef) edges() []int {
	out := make([]int, 0, len(r.cells)+1)
	out = append(out, r.leftEdge())
	for _, cell := range r.cells {
		out = append(out, max(cell.right, out[len(out)-1]))
	}
	return out
}

// leftEdge returns the left edge of the row r in twips: \trleft, or else
// the indent of \tblind less the left padding of the cells. The indent
// puts the text of the first cell, and not its edge, at that place. Word
// places the table of the footer of libreoffice/rtf/tdf153195.rtf, which
// has \tblind-1134 and no \trleft, at the left edge of -1242 twips of the
// tables of its body.
func (r *rowDef) leftEdge() int {
	if r.hasLeft || !r.hasIndent || r.indentType != 3 {
		return r.left
	}
	pad := r.gap
	if r.pad[0] >= 0 {
		pad = r.pad[0]
	}
	return r.indent - pad
}

// closeTable closes the tables of a target.
func (c *converter) closeTable(t *target) {
	c.closeTables(t, 0)
}

// closeTables closes the tables of t that nest deeper than the level lvl,
// the deepest first. A table that nests goes into the current cell of the
// table around it.
func (c *converter) closeTables(t *target, lvl int) {
	for n := len(t.levels); n > lvl; n-- {
		l := t.levels[n-1]
		if !l.open {
			continue
		}
		out := &t.out
		float := false
		if n > 1 {
			out = &t.level(n - 1).cell
		} else {
			c.closeFrame(t)
			float = t == c.body && c.section.cols <= 1 && !c.inNote()
		}
		c.writeTable(out, l, float)
	}
}

// writeTable closes the table l, and writes its rows to out. Each cell
// covers the columns between its edges, as in Word, where each row has
// cells of its own. When float is set, a table whose first row has a
// position floats there, see tableFloatCSS. float is set for a table of
// the body, out of another table, in a section of one column.
func (c *converter) writeTable(out *bytes.Buffer, l *tableLevel, float bool) {
	l.open = false
	rows := l.rows
	l.rows = nil
	if len(rows) == 0 {
		return
	}
	var all []int
	for i := range rows {
		all = append(all, rows[i].def.edges()...)
	}
	sort.Ints(all)
	var grid []int
	for _, x := range all {
		if len(grid) == 0 || x-grid[len(grid)-1] >= 40 {
			grid = append(grid, x)
		}
	}
	column := func(x int) int {
		k := sort.SearchInts(grid, x)
		if k > 0 && (k == len(grid) || x-grid[k-1] < grid[k]-x) {
			k--
		}
		return k
	}
	first := rows[0].def
	var st css
	if len(grid) > 1 {
		st.set("width", pt(grid[len(grid)-1]-grid[0]))
	}
	switch {
	case float && first.pos.set && len(grid) > 1:
		// the padding to the left of the first cell and to the right
		// of the last cell
		var pad [2]int
		for k := range pad {
			pad[k] = first.gap
			cell := 0
			if k == 1 {
				cell = len(first.cells) - 1
			}
			if len(first.cells) > 0 && first.cells[cell].pad[k] >= 0 {
				pad[k] = first.cells[cell].pad[k]
			} else if first.pad[k] >= 0 {
				pad[k] = first.pad[k]
			}
		}
		c.tableFloatCSS(&st, first.pos, grid[len(grid)-1]-grid[0], pad)
	case first.align == 'c':
		st.set("margin-left", "auto")
		st.set("margin-right", "auto")
	case first.align == 'r':
		st.set("margin-left", "auto")
	default:
		if len(grid) > 0 && grid[0] != 0 {
			st.set("margin-left", pt(grid[0]))
		}
	}
	out.WriteString(`<table style="` + attrText(st.String()) + `">`)
	if len(grid) > 1 {
		out.WriteString("<colgroup>")
		for k := 1; k < len(grid); k++ {
			out.WriteString(`<col style="width: ` + pt(grid[k]-grid[k-1]) + `"/>`)
		}
		out.WriteString("</colgroup>")
	}
	// the rows of \trhdr at the start of the table repeat at the top of
	// each page, and the cells of the header rows merge among themselves
	head := 0
	for head < len(rows) && rows[head].def.header {
		head++
	}
	if head > 0 && head < len(rows) {
		out.WriteString("<thead>")
		for i := range rows[:head] {
			c.writeRow(out, rows[:head], i, column, len(grid) > 1)
		}
		out.WriteString("</thead>")
		rows = rows[head:]
	}
	out.WriteString("<tbody>")
	for i := range rows {
		c.writeRow(out, rows, i, column, len(grid) > 1)
	}
	out.WriteString("</tbody></table>")
}

// defaultCellPadding is the padding at the left and the right of a cell
// that gives none, in twips: the padding of td in styleSheet.
const defaultCellPadding = 108

// rowSpan returns the number of rows from the row k that the cell of the
// row k whose left edge is x covers: the cell, and the cells of \clvmrg
// at the same edge in the rows below it.
func rowSpan(rows []tableRow, k, x int) int {
	n := 1
	for _, row := range rows[k+1:] {
		edges := row.def.edges()
		merged := false
		for i, d := range row.def.cells {
			if abs(edges[i]-x) < 40 {
				merged = d.vmerge == 'r'
				break
			}
		}
		if !merged {
			break
		}
		n++
	}
	return n
}

// topBorderAt reports whether the cell of the row whose left edge is x
// has a top border.
func topBorderAt(row tableRow, x int) bool {
	edges := row.def.edges()
	for i, d := range row.def.cells {
		if abs(edges[i]-x) < 40 {
			return d.top
		}
	}
	return false
}

// writeRow writes the row k of the rows of a table. column returns the
// column of the grid at an edge, when grid is set.
func (c *converter) writeRow(out *bytes.Buffer, rows []tableRow, k int, column func(int) int, grid bool) {
	row := rows[k]
	r := row.def
	edges := r.edges()
	var rs css
	if r.height != 0 {
		h := r.height
		if h < 0 {
			h = -h
		} else {
			// \trrh of a least height: Word gives the part of a split row
			// on the next page the whole height of the row too.
			rs.set("-ivy-row-split", "height")
		}
		rs.set("height", pt(h))
	}
	out.WriteString(`<tr style="` + attrText(rs.String()) + `">`)
	// Word puts the text of every cell of a row below the largest top
	// padding of the row, and above its largest bottom padding, as tables
	// of Word 2024 on the Windows VM show, with a padding in one cell only.
	// A cell that merges down keeps its own bottom padding
	top, bottom := -1, -1
	for i, def := range r.cells {
		if i < len(row.cells) && !def.merged && def.vmerge != 'r' {
			v := def.pad[2]
			if v < 0 {
				v = r.pad[2]
			}
			top = max(top, v)
			if def.vmerge != 'f' {
				v = def.pad[3]
				if v < 0 {
					v = r.pad[3]
				}
				bottom = max(bottom, v)
			}
		}
	}
	at := 0
	if grid {
		if k := column(edges[0]); k > 0 {
			out.WriteString(`<td colspan="` + strconv.Itoa(k) + `" style="border: none"></td>`)
			at = k
		}
	}
	for i, html := range row.cells {
		var cs css
		span, vspan := 1, 1
		if i < len(r.cells) {
			def := r.cells[i]
			// the cells that \clmrg merges into this one
			end := i + 1
			for end < len(r.cells) && end < len(row.cells) && r.cells[end].merged {
				end++
			}
			if grid {
				span = max(column(edges[end])-at, 1)
			} else {
				span = end - i
			}
			if def.merged {
				continue
			}
			if def.vmerge == 'r' {
				// a cell that the cell above covers
				at += span
				continue
			}
			if def.vmerge == 'f' {
				vspan = rowSpan(rows, k, edges[i])
			}
			// widths holds the width of the border of each side in twips,
			// in the order top, right, bottom and left, or 0
			var widths [4]int
			for k, b := range [...]struct {
				on   bool
				side string
			}{{def.top, "top"}, {def.right2, "right"}, {def.bottom, "bottom"}, {def.left, "left"}} {
				if !b.on {
					continue
				}
				// \brdrw gives the width of the line, and a line without
				// it is half a point wide.
				bd := border{on: true, style: def.borderStyle[k], width: def.borderWidth[k], color: def.borderColor[k]}
				var v string
				v, widths[k] = c.borderCSS(bd)
				cs.set("border-"+b.side, v)
				if lines := borderLines(bd); lines != "" {
					cs.set("-ivy-border-"+b.side+"-lines", lines)
				}
			}
			if v := c.color(def.shading); v != "" {
				cs.set("background-color", v)
			}
			// Word draws the bottom border of a cell in its bottom
			// padding when the cell below has no top border, and the
			// border adds to the height of the row only by the part that
			// is wider than the padding, as the c190 probes of round 32
			// and the rows of libreoffice/rtf/tdf121623.rtf show. The
			// bottom border of the last row adds its whole width. The
			// layout adds the whole border, so the padding gives it back.
			inPadding := widths[2] > 0 && def.vmerge != 'f' && k+1 < len(rows) && !topBorderAt(rows[k+1], edges[i])
			switch def.valign {
			case 'c':
				cs.set("vertical-align", "middle")
			case 'b':
				cs.set("vertical-align", "bottom")
			}
			for k, side := range [...]string{"left", "right", "top", "bottom"} {
				v := def.pad[k]
				if v < 0 {
					v = r.pad[k]
				}
				if v < 0 && k < 2 {
					v = r.gap
				}
				switch {
				case k == 2:
					v = max(v, top)
				case k == 3 && def.vmerge != 'f':
					v = max(v, bottom)
					if inPadding {
						v = max(v-widths[2], 0)
					}
				}
				if k < 2 {
					// Word draws a border on the line between two cells,
					// and keeps the whole cell for the padding and the
					// text. The layout takes half of a collapsed border
					// from the cell, so the padding gives it back
					if v < 0 {
						v = defaultCellPadding
					}
					v = max(v-widths[3-2*k]/2, 0)
				}
				if v >= 0 {
					cs.set("padding-"+side, pt(v))
				}
			}
		}
		at += span
		out.WriteString("<td")
		if span > 1 {
			out.WriteString(` colspan="` + strconv.Itoa(span) + `"`)
		}
		if vspan > 1 {
			out.WriteString(` rowspan="` + strconv.Itoa(vspan) + `"`)
		}
		out.WriteString(` style="` + attrText(cs.String()) + `">`)
		if html == "" {
			html = "<p><br/></p>"
		}
		out.WriteString(html + "</td>")
	}
	out.WriteString("</tr>")
}

// endTarget ends the paragraph, the rows and the tables of a target.
func (c *converter) endTarget(t *target) {
	c.flushRun(t)
	if t.para.Len() > 0 {
		s := &state{dest: destText, chr: t.runProps, par: c.defaultPara(), target: t}
		if t == c.body {
			c.openSection()
		}
		c.endParagraph(s)
	}
	if len(t.levels) > 0 && (len(t.levels[0].row) > 0 || t.levels[0].cell.Len() > 0) {
		s := &state{dest: destText, chr: t.runProps, par: paraProps{inTable: true}, target: t}
		c.endRow(s, false)
	}
	c.closeTable(t)
	c.closeFrame(t)
}

// openSection opens the element of the current section, if it is not open.
func (c *converter) openSection() {
	if c.open {
		return
	}
	c.open = true
	c.sectionNum++
	name := "s" + strconv.Itoa(c.sectionNum)
	var s css
	switch {
	case c.sectionNum > 1 && c.section.breakKind == "none":
		// A continuous section (\sbknone) stays on the page of the
		// section before, and names that page. The pages that it starts
		// take its own name, with its size, margins and headers, as in
		// Word.
		s.set("page", c.pageName)
		s.set("-ivy-later-page", name)
		c.later = true
		// Word gives the text of a continuous section its own left and
		// right margins, also on the page of the section before.
		if d := c.section.left - c.pageSection.left; d != 0 {
			s.set("margin-left", pt(d))
		}
		if d := c.section.right - c.pageSection.right; d != 0 {
			s.set("margin-right", pt(d))
		}
	default:
		s.set("page", name)
		c.pageName, c.pageSection, c.later = name, c.section, false
		if c.sectionNum > 1 {
			switch c.section.breakKind {
			case "left", "right":
				s.set("break-before", c.section.breakKind)
			default:
				s.set("break-before", "page")
			}
		}
	}
	if c.section.cols > 1 {
		s.set("columns", strconv.Itoa(c.section.cols))
		s.set("column-gap", pt(c.section.colSpace))
	}
	if v := c.section.lineNumbers(); v != "" {
		s.set("-ivy-line-numbers", v)
	}
	// The headers and the footers of the section before stay, until the
	// section gives its own.
	c.body.out.WriteString(`<div class="section" style="` + attrText(s.String()) + `">`)
	c.bordered = c.writePageBorders(c.sectionNum)
	c.writeFixed()
}

// writeFixed writes the images of the WordArt of the headers and the
// footers into the open section, where they show on each page.
func (c *converter) writeFixed() {
	if !c.open {
		return
	}
	for _, html := range c.fixed {
		c.body.out.WriteString(html)
	}
	c.fixed = nil
}

// closeSection closes the element of the current section, and writes the
// rules of its pages.
func (c *converter) closeSection() {
	if !c.open {
		return
	}
	c.open = false
	sec := c.section
	if c.later {
		// The pages that a continuous section starts keep the left and
		// the right margins of the page that it stays on, because its
		// element gives its own margins from them.
		sec.left, sec.right = c.pageSection.left, c.pageSection.right
	}
	name := "s" + strconv.Itoa(c.sectionNum)
	box := func(kinds ...string) string {
		for _, k := range kinds {
			if r, ok := c.running[k]; ok {
				return "element(" + r + ")"
			}
		}
		return "none"
	}
	width := min(max(sec.width, 1440), 288000)
	height := min(max(sec.height, 1440), 288000)
	// Word puts the text of a page below its header: the top of the text
	// is the larger of the top margin and the distance of the header from
	// the top of the paper plus the height of the header, and the same
	// holds for the footer at the bottom. The layout makes the margins of
	// a page larger when its header or its footer needs it.
	top, bottom := sec.top, sec.bottom
	fit := "none"
	if len(c.running) > 0 {
		fit = "grow"
	}
	margins := func(header, footer string) string {
		return "@top-center { content: " + header + "; padding-top: " + pt(min(sec.header, sec.top)) + " } " +
			"@bottom-center { content: " + footer + "; padding-bottom: " + pt(min(sec.footer, sec.bottom)) + " }"
	}
	size := pt(width) + " " + pt(height)
	if sec.paper {
		// The paper of the program, in the orientation of the section, as
		// exact points that twips round.
		p := c.d.cfg.Paper.Portrait()
		if width > height {
			p = p.Landscape()
		}
		size = num(min(max(float64(p.Width), 72), 14400)) + "pt " + num(min(max(float64(p.Height), 72), 14400)) + "pt"
	}
	all, first := c.pageBorderRules(c.sectionNum, c.bordered)
	c.sheet.WriteString("@page " + name + " { size: " + size +
		"; margin: " + pt(top) + " " + pt(sec.right) + " " + pt(bottom) + " " + pt(sec.left) +
		"; -ivy-margin-box-fit: " + fit + "; " + pageAlign(sec.pageAlign) +
		margins(box("header", "headerr"), box("footer", "footerr")) + all + " }\n")
	if _, ok := c.running["headerl"]; ok {
		c.sheet.WriteString("@page " + name + ":left { " + margins(box("headerl", "header"), box("footerl", "footer")) + " }\n")
	}
	switch {
	case sec.titlePage:
		c.sheet.WriteString("@page " + name + ":nth(1 of " + name + ") { " + margins(box("headerf"), box("footerf")) + first + " }\n")
	case first != "":
		c.sheet.WriteString("@page " + name + ":nth(1 of " + name + ") {" + first + " }\n")
	}
	c.closeFrame(c.body)
	c.body.out.WriteString("</div>")
}

// pageAlign returns the declaration of -ivy-page-align of the value v, with
// a space after it, or "" for the top (D82).
func pageAlign(v string) string {
	if v == "" {
		return ""
	}
	return "-ivy-page-align: " + v + "; "
}

// endNested writes a header, a footer or a footnote that a group ended.
func (c *converter) endNested(parent, s *state) {
	html := s.target.out.String()
	if s.kind == "footnote" {
		c.inline(parent, `<span class="fn">`+html+`</span>`)
		return
	}
	// A header or a footer is a running element at the start of its
	// section.
	c.closeFrame(c.body)
	c.openSection()
	c.writeFixed()
	c.hfNum++
	name := "hf" + strconv.Itoa(c.hfNum)
	c.running[s.kind] = name
	// the element is a flow root, so that the space before its first
	// paragraph stays in it, and a footer that the layout aligns at the
	// bottom of its box does not move down by that space
	c.body.out.WriteString(`<div style="position: running(` + name + `); display: flow-root">` + html + `</div>`)
}

// listText writes the text of the marker of a paragraph of a list, from
// \listtext or \pntext. A marker of white space only is left out. A tab
// after the marker goes to the hanging indent of the paragraph.
func (c *converter) listText(parent, s *state) {
	html := s.target.para.String()
	plain := html
	for {
		start := strings.IndexByte(plain, '<')
		end := strings.IndexByte(plain, '>')
		if start < 0 || end < start {
			break
		}
		plain = plain[:start] + plain[end+1:]
	}
	if strings.TrimSpace(plain) == "" {
		return
	}
	c.flushBytes(parent)
	c.flushRun(parent.target)
	parent.target.marker = html
	parent.target.markerAt = parent.target.para.Len()
	parent.target.markerChr = s.target.first
}

// marker returns the paragraph of t with its marker. The tab after the
// marker goes to the hanging indent, which tabStops makes a stop, or to the
// next stop after the marker, as in Word.
func marker(t *target) string {
	para := t.para.String()
	html := t.marker
	at := min(t.markerAt, len(para))
	t.marker = ""
	if html == "" {
		return para
	}
	return para[:at] + html + para[at:]
}

// endPicture writes a picture that a group \pict ended.
func (c *converter) endPicture(parent *state, p *picture) {
	data := p.bin
	if len(data) == 0 {
		data = p.hex
	}
	if p.kind == "" || len(data) == 0 || parent.dest != destText && parent.dest != destShape || parent.chr.hidden {
		return
	}
	c.files++
	if c.files > c.lim.MaxObjects {
		return
	}
	name := "media/" + strconv.Itoa(c.files) + "." + p.kind
	c.fs.Add(name, append([]byte(nil), data...))
	// The size of the picture is the size of its shape, or its goal size
	// in twips, scaled.
	w := p.goalW * max(p.scaleX, 1) / 100
	h := p.goalH * max(p.scaleY, 1) / 100
	if w <= 0 || h <= 0 {
		// A picture without a goal size takes \picw and \pich: pixels for
		// a bitmap, and hundredths of a millimeter for a metafile.
		w, h = p.width*15, p.height*15
		if p.kind == "emf" || p.kind == "wmf" {
			w, h = p.width*1440/2540, p.height*1440/2540
		}
	}
	if parent.dest == destShape {
		// the picture of a shape that floats waits for the end of the
		// shape, which places it. Another one stays in its line, with the
		// size of its shape
		if p := c.shapeParent(); p != nil && c.floatsShape(p) {
			c.shape.pic, c.shape.picW, c.shape.picH = name, w, h
			return
		}
		if sw, sh := c.shape.box[2]-c.shape.box[0], c.shape.box[3]-c.shape.box[1]; sw > 0 && sh > 0 {
			w, h = sw, sh
		}
	}
	var s css
	sizeCSS(&s, w, h)
	c.inline(parent, imgHTML(name, s.String()))
}

// sizeCSS sets the width and the height of a box of w by h twips. It sets
// neither when w or h is not more than 0.
func sizeCSS(s *css, w, h int) {
	if w > 0 && h > 0 {
		s.set("width", pt(min(w, 288000)))
		s.set("height", pt(min(h, 288000)))
	}
}

// imgHTML returns the element of the picture name with the declarations
// style.
func imgHTML(name, style string) string {
	return `<img src="` + name + `" alt="" style="` + attrText(style) + `"/>`
}

// symbolChars maps the characters of the font Symbol to Unicode.
var symbolChars = map[rune]rune{
	'a': 'α', 'b': 'β', 'c': 'χ', 'd': 'δ', 'e': 'ε', 'f': 'φ', 'g': 'γ', 'h': 'η',
	'i': 'ι', 'k': 'κ', 'l': 'λ', 'm': 'μ', 'n': 'ν', 'p': 'π', 'q': 'θ', 'r': 'ρ',
	's': 'σ', 't': 'τ', 'u': 'υ', 'w': 'ω', 'x': 'ξ', 'y': 'ψ', 'z': 'ζ',
	'D': 'Δ', 'F': 'Φ', 'G': 'Γ', 'L': 'Λ', 'P': 'Π', 'Q': 'Θ', 'S': 'Σ', 'W': 'Ω',
	0xa3: '≤', 0xa5: '∞', 0xae: '→', 0xb0: '°', 0xb1: '±', 0xb3: '≥', 0xb4: '×',
	0xb7: '•', 0xb8: '÷', 0xb9: '≠', 0xbb: '≈', 0xd6: '√', 0xe5: '∑',
}

// symbolRune returns the Unicode character of a character of a symbol
// font. A character that it does not know is a bullet above 0x7f.
func symbolRune(r rune) rune {
	if u, ok := symbolChars[r]; ok {
		return u
	}
	if r >= 0x80 {
		return '•'
	}
	return r
}

// abs returns the absolute value of v.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
