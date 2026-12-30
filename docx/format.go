package docx

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/ebook"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// fontCache holds what the conversion knows of the fonts of the program.
type fontCache struct {
	// fonts reports, by the name of a font in lower case, whether the
	// program has the font.
	fonts  map[string]bool
	fontDB *svg.FontDatabase
}

// decl is a declaration of CSS.
type decl struct {
	name, value string
}

// highlights are the colors of w:highlight.
var highlights = map[string]string{
	"yellow": "#ffff00", "green": "#00ff00", "cyan": "#00ffff", "magenta": "#ff00ff",
	"blue": "#0000ff", "red": "#ff0000", "darkBlue": "#000080", "darkCyan": "#008080",
	"darkGreen": "#008000", "darkMagenta": "#800080", "darkRed": "#800000",
	"darkYellow": "#808000", "darkGray": "#808080", "lightGray": "#c0c0c0",
	"black": "#000000", "white": "#ffffff",
}

// lineRatios are the heights of a single line of the fonts that Office
// documents use most, as a multiple of the font size: the ascent, the
// descent and the line gap of the font. Word and LibreOffice multiply this
// height for the spacing of the lines, and CSS multiplies the font size.
// Arial and Times New Roman have 1.15, not the 1.1499 of their metrics:
// Word sets 40 lines of Times New Roman at 12 points 13.8021 points apart
// (the c134 probes of round 24). Word sets the lines of Aptos at 12 points
// and 278/240 lines 24.96 points apart with 8 points after them, so a
// single line of Aptos is 1.2203 (the c190 probe of round 32).
var lineRatios = map[string]float64{
	"calibri": 1.2207, "carlito": 1.2207, "calibri light": 1.2207,
	"cambria": 1.1719, "caladea": 1.1719,
	"arial": 1.15, "liberation sans": 1.15, "helvetica": 1.15,
	"arial narrow": 1.15, "nimbus sans narrow": 1.15,
	"times new roman": 1.15, "liberation serif": 1.15, "times": 1.15,
	"courier new": 1.1328, "liberation mono": 1.1328, "courier": 1.1328,
	"aptos": 1.2203, "verdana": 1.2153, "tahoma": 1.207,
	"century gothic": 1.2261, "urw gothic": 1.2261,
	// Word gives a line of Symbol the ascent and the descent of Symbol,
	// 1.005 em and 0.22 em, whichever font draws its characters.
	"symbol": 1.225,
}

// defaultLineRatio is the height of a single line of a font that is not in
// lineRatios.
const defaultLineRatio = 1.17

// font returns the name of a font of the properties: a font of the theme,
// such as "theme:minorHAnsi", resolves through the theme. An East Asian
// font of the theme that has no a:ea font takes the font of the script of
// the East Asian language of the theme fonts (Fonts.EastAsianFor).
func (c *converter) font(v string) string {
	theme, ok := strings.CutPrefix(v, "theme:")
	if !ok {
		return v
	}
	if c.theme == nil {
		return ""
	}
	switch theme {
	case "majorHAnsi", "majorAscii":
		return c.theme.Major.Latin
	case "minorHAnsi", "minorAscii":
		return c.theme.Minor.Latin
	case "majorEastAsia":
		return c.theme.Major.EastAsianFor(c.themeLang)
	case "minorEastAsia":
		return c.theme.Minor.EastAsianFor(c.themeLang)
	case "majorBidi":
		return bidiFont(c.theme.Major, c.themeBidi)
	case "minorBidi":
		return bidiFont(c.theme.Minor, c.themeBidi)
	}
	return ""
}

// bidiFont returns the font of complex script of the theme fonts f: its
// a:cs font, or else the font of the script of the language lang, such as
// "ar-SA", and the font of the script Arab for another language. The Latin
// text of the endnotes of libreoffice/docx/endnote-cont-separator.docx has
// the font minorBidi and the language ar-SA, and Word draws it with Arial.
func bidiFont(f drawingml.Fonts, lang string) string {
	if f.ComplexScript != "" {
		return f.ComplexScript
	}
	primary, _, _ := strings.Cut(strings.ToLower(lang), "-")
	script := "Arab"
	switch primary {
	case "he", "yi":
		script = "Hebr"
	case "th":
		script = "Thai"
	case "hi", "mr", "ne", "sa", "kok":
		script = "Deva"
	case "bn", "as":
		script = "Beng"
	case "ta":
		script = "Taml"
	case "te":
		script = "Telu"
	case "kn":
		script = "Knda"
	case "ml":
		script = "Mlym"
	case "gu":
		script = "Gujr"
	case "pa":
		script = "Guru"
	case "or":
		script = "Orya"
	case "si":
		script = "Sinh"
	case "km":
		script = "Khmr"
	case "lo":
		script = "Laoo"
	case "my":
		script = "Mymr"
	case "bo":
		script = "Tibt"
	case "syr":
		script = "Syrc"
	case "dv":
		script = "Thaa"
	case "am", "ti":
		script = "Ethi"
	}
	return f.Scripts[script]
}

// genericFamily returns the generic family of CSS of a font, from the font
// table or from its name.
func (c *converter) genericFamily(name string) string {
	lower := strings.ToLower(name)
	if g := c.generic[lower]; g != "" {
		return g
	}
	return guessGeneric(lower)
}

// guessGeneric returns the generic family of a font from its name, in lower
// case.
func guessGeneric(lower string) string {
	for _, k := range [...]string{"mono", "courier", "consol", "code"} {
		if strings.Contains(lower, k) {
			return "monospace"
		}
	}
	for _, k := range [...]string{"sans", "arial", "calibri", "carlito", "helvetica", "verdana", "tahoma", "segoe", "aptos", "gothic", "trebuchet"} {
		if strings.Contains(lower, k) {
			return "sans-serif"
		}
	}
	return "serif"
}

// family returns the value of font-family of the properties, or "".
func (c *converter) family(p props) string {
	latin := c.font(p["font"])
	ea := c.font(p["font.ea"])
	var parts []string
	if cs := c.font(p["font.cs"]); cs != "" && cs != latin && complexScript(p) {
		// Word draws each character of a run of complex script with the
		// font cs, the Latin letters too.
		parts = append(parts, quoteFamily(cs))
	}
	generic := c.genericFamily(latin)
	// When the program does not have the Latin font, its generic family
	// comes before the East Asian font: Word draws the text with a font
	// of the family that the font table gives, and not with the East
	// Asian font.
	missing := latin != "" && !c.hasFont(latin)
	if latin != "" {
		// The font that Word draws for a font that the program does not
		// have comes first, so that the generic family draws the text at
		// the width of that font (D111).
		if sub := c.substitutes[strings.ToLower(latin)]; missing && sub != "" {
			parts = append(parts, quoteFamily(sub))
		}
		parts = append(parts, quoteFamily(latin))
		if missing {
			parts = append(parts, generic)
		}
	}
	if ea != "" && ea != latin {
		parts = append(parts, quoteFamily(ea))
	}
	if len(parts) == 0 {
		return ""
	}
	if missing {
		return strings.Join(parts, ", ")
	}
	return strings.Join(parts, ", ") + ", " + generic
}

// charset returns the value of -ivy-font-charset of the properties: 0 for
// a Latin font that Office draws in another font, else "". Word draws
// Arial Unicode MS, which neither the program nor the Windows VM of the
// review has, in Arial whatever the w:charset of the font table, and its
// East Asian text in the East Asian font of Word, Yu Gothic for Japanese.
// The layout draws it in Arial for the charset 0, and in MS Gothic for
// the charset 128 of Excel (D104). The c134 probes of round 24 give Arial
// with no font table, with no w:charset, and with the charsets 00 and 80,
// and so does libreoffice/docx/tdf130088.docx with 80.
func (c *converter) charset(p props) string {
	if _, ok := ivyfont.OfficeSubstitute(c.font(p["font"])); !ok {
		return ""
	}
	return "0"
}

// lineRatio returns the height of a single line of the font of the
// properties. A Latin font of the Windows VM of the review takes the line
// that Word gives it (ivyfont.WindowsLine). A Latin font that the program
// has and that the table of the fonts of Windows does not hold takes its
// line from its own metrics, such as 1.362 for Noto Sans
// (fontdb.WordLine), and another font of the program takes 1.17 (D111). A
// Latin font that neither the program nor that VM has takes the line of
// the font that Word draws for it (wordSubstitute), else the line of the
// generic family, which is Liberation Serif, Liberation Sans or Liberation
// Mono (D28). Without a Latin font, the East Asian font gives the height,
// and so does it for a run of East Asian text (eastAsianLine). Hangul in a
// font of East Asia of another language takes the line of the Korean font
// of Word (hangulFont).
func (c *converter) lineRatio(p props) float64 {
	latin := c.font(p["font"])
	if word, ok := c.hangulFont(p); ok {
		if r, ok := c.eastAsianLine(word); ok {
			return r
		}
	}
	if p[lineEastAsian] != "" {
		if r, ok := c.eastAsianLine(c.font(p["font.ea"])); ok {
			return r
		}
	}
	names := []string{latin}
	if latin == "" {
		names = append(names, c.font(p["font.ea"]))
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if r, ok := lineRatios[strings.ToLower(name)]; ok {
			return r
		}
		if r, ok := ivyfont.WindowsLine(name); ok {
			return r
		}
		if c.hasFont(name) {
			if r, ok := fontdb.WordLine(c.fontDB, name); ok {
				return r
			}
			return defaultLineRatio
		}
	}
	if latin == "" {
		return defaultLineRatio
	}
	sub := c.substitutes[strings.ToLower(latin)]
	if office, ok := ivyfont.OfficeCharsetSubstitute(latin, 0); ok && sub == "" {
		// Arial for Arial Unicode MS, as the layout draws it (charset)
		sub = office
	}
	if r, ok := lineRatios[strings.ToLower(sub)]; ok {
		return r
	}
	if r, ok := ivyfont.WindowsLine(sub); ok {
		return r
	}
	if c.genericFamily(latin) == "monospace" {
		return lineRatios["liberation mono"]
	}
	return lineRatios["liberation serif"]
}

// lineEastAsian is the key of the properties of a run, or of the line of
// a paragraph, whose text is mostly East Asian (eastAsianText).
const lineEastAsian = "line.ea"

// lineHangul is the key of the properties of a run, or of the line of a
// paragraph, whose text holds Hangul (eastAsianText, hangulFont).
const lineHangul = "line.ko"

// eastAsianText returns the properties p of a run of the text s, with
// lineEastAsian when more than half of the bytes of s are East Asian, and
// with lineHangul when s holds Hangul.
func eastAsianText(p props, s string) props {
	if p["font.ea"] == "" {
		return p
	}
	n := 0
	hangul := false
	for _, r := range s {
		if fontdb.IsCJK(r) {
			n += utf8.RuneLen(r)
		}
		hangul = hangul || fontdb.LangOfRune(r) == fontdb.Korean
	}
	var over props
	if 2*n > len(s) {
		over = props{lineEastAsian: "1"}
	}
	if hangul {
		if over == nil {
			over = props{}
		}
		over[lineHangul] = "1"
	}
	if over == nil {
		return p
	}
	return p.over(over)
}

// hangulFont returns the font that Word draws the Hangul of a run of the
// properties p with, and true, when the text of the run holds Hangul and
// its East Asian font is a font of East Asia of another language than
// Korean: the Korean font of Word (fontdb.WordEastAsianLang). Word gives
// the run the line of that font, as in the package rtf
// (libreoffice/rtf/cjklist24.rtf).
func (c *converter) hangulFont(p props) (string, bool) {
	if p[lineHangul] == "" {
		return "", false
	}
	_, lang, ok := fontdb.ClassifyName(c.font(p["font.ea"]))
	if !ok || lang == fontdb.Korean || lang == fontdb.NoLang {
		return "", false
	}
	return fontdb.WordEastAsianLang(fontdb.Korean)
}

// eastAsianLine returns the height of a single line of the East Asian font
// name, and true, when it is a font of East Asia of the Windows VM of the
// review (ivyfont.WindowsMetrics.EastAsianLine), or when Word draws such a
// font for it (wordSubstitute, fontdb.WordEastAsian). It returns false for
// another font, whose text takes the line of the Latin font.
func (c *converter) eastAsianLine(name string) (float64, bool) {
	if name == "" {
		return 0, false
	}
	word, _ := fontdb.WordEastAsian(name)
	for _, n := range [...]string{name, c.substitutes[strings.ToLower(name)], word} {
		if n == "" || !ivyfont.WindowsHas(n) {
			continue
		}
		if m, ok := ivyfont.WindowsMetricsOf(n); ok {
			if r, ok := m.EastAsianLine(); ok {
				return r, true
			}
		}
	}
	return 0, false
}

// eastAsianLead reports whether the line of the properties p is the line
// of a font of East Asia (eastAsianLine). Word puts about half of the
// space of such a line that the font does not cover above its text, and
// the rest below, as CSS does: the East Asian text of 11 points of MS
// Gothic in libreoffice/docx/tdf133647-unicode.docx has 1.02 em of its line
// of 1.3 em above its baseline, and 0.28 em below it (D111).
func (c *converter) eastAsianLead(p props) bool {
	if word, ok := c.hangulFont(p); ok {
		if _, ok := c.eastAsianLine(word); ok {
			return true
		}
	}
	name := c.font(p["font"])
	if p[lineEastAsian] != "" || name == "" {
		name = c.font(p["font.ea"])
	}
	_, ok := c.eastAsianLine(name)
	return ok
}

// lineMultipleValue returns the value of -ivy-line-multiple of the
// multiple m of a single line for a run or a line of the properties p,
// with 'center' for the line of a font of East Asia (eastAsianLead).
func (c *converter) lineMultipleValue(m string, p props) string {
	if c.eastAsianLead(p) {
		return m + " center"
	}
	return m
}

// runLineMultiple returns the multiple of a single line that the lines of
// a paragraph with the properties ppr are, when the font of its line has
// the properties line, or 0 for lines of a height in points: lines of an
// exact height, lines of a least height above a single line, and lines on
// a grid of lines other than single lines (lineHeight, lineGrid).
func (c *converter) runLineMultiple(ppr, line props) float64 {
	n := ppr.num("spacing.line", 240)
	switch ppr["spacing.lineRule"] {
	case "", "auto":
	case "atLeast":
		if n/20 > c.lineRatio(line)*fontSize(line) {
			return 0
		}
		return 1
	default:
		return 0
	}
	if c.gridPitch(ppr) > 0 {
		if v := c.lineGrid(ppr); v != "" && v != "none" {
			return 1
		}
		return 0
	}
	if n <= 0 {
		n = 240
	}
	return min(n/240, 10)
}

// hasFont reports whether the fonts of the program hold the font name.
func (c *converter) hasFont(name string) bool {
	key := strings.ToLower(name)
	if v, ok := c.fonts[key]; ok {
		return v
	}
	if c.fontDB == nil {
		c.fontDB = fontdb.Of(c.d.cfg)
	}
	_, ok := fontdb.Find(c.fontDB, name, 400, false)
	c.fonts[key] = ok
	return ok
}

// drawsAll reports whether the font name of the program draws each
// character of s.
func (c *converter) drawsAll(name, s string) bool {
	if s == "" || !c.hasFont(name) {
		return false
	}
	id, ok := fontdb.Find(c.fontDB, name, 400, false)
	if !ok {
		return false
	}
	for _, r := range s {
		if !fontdb.Draws(c.fontDB, id, r) {
			return false
		}
	}
	return true
}

// complexScript reports whether a run takes the properties of complex
// script, as Word gives them to a run of right-to-left text (w:rtl) and to
// a run that w:cs marks: w:bCs, w:iCs, w:szCs and the font cs of w:rFonts.
func complexScript(p props) bool {
	return p.on("rtl") || p.on("cs")
}

// fontSize returns the size of the font of the properties in points.
func fontSize(p props) float64 {
	sz := p.num("sz", 20) / 2
	if complexScript(p) && p["szCs"] != "" {
		sz = p.num("szCs", 20) / 2
	}
	if sz <= 0 || sz > 1638 {
		sz = 10
	}
	return sz
}

// color returns the color of the text of the properties as CSS.
func (c *converter) color(p props) string {
	// The fill of w14:textFill draws the glyphs in place of w:color.
	if v, ok := c.fillColor(p["textFill"]); ok {
		return v
	}
	if v, ok := hexColor(p["color"]); ok {
		return v
	}
	if t := p["color.theme"]; t != "" {
		if v, ok := c.theme.Color(t); ok {
			return drawingml.RGBAFrom(v).CSS()
		}
	}
	if c.autoColor != "" {
		return c.autoColor
	}
	return "#000000"
}

// fillColor returns the color of a color element of textFill as CSS, with
// the colors of the theme.
func (c *converter) fillColor(text string) (string, bool) {
	if text == "" {
		return "", false
	}
	if v, ok := c.fills[text]; ok {
		return v, v != ""
	}
	v := ""
	if doc, err := roxmltree.Parse(text); err == nil {
		if rgba, ok := (&drawingml.Colors{Theme: c.theme}).Of(doc.RootElement()); ok {
			v = rgba.CSS()
		}
	}
	if c.fills == nil {
		c.fills = map[string]string{}
	}
	c.fills[text] = v
	return v, v != ""
}

// textStroke returns the value of -ivy-text-stroke of the properties, from
// w14:textOutline: the width and the color of the line that Word draws over
// the fill of the glyphs, or "none". A line of the width 0 is the thinnest
// line (D82).
func (c *converter) textStroke(p props) string {
	w, color, ok := strings.Cut(p["textOutline"], " ")
	if !ok {
		return "none"
	}
	width := number(w, 0) / 12700
	if width <= 0 {
		width = 0.25
	}
	if v, ok := hexColor(color); ok {
		return pt(width) + " " + v
	}
	if t, ok := strings.CutPrefix(color, "theme:"); ok {
		if v, ok := c.theme.Color(t); ok {
			return pt(width) + " " + drawingml.RGBAFrom(v).CSS()
		}
	}
	return "none"
}

// ligatures returns the value of font-variant-ligatures of the properties.
// Word draws no ligature and no contextual alternate unless w14:ligatures
// and w14:cntxtAlts of Word 2010 ask for them. Without them, the ligatures
// of Carlito make a text with many "t" about 4 percent narrower than in
// Word (libreoffice/docx/floattable-heading-split.docx). A value of
// w14:ligatures joins the names of its ligatures, such as
// "standardContextual", or is "all". CSS sets the contextual ligatures,
// the feature clig, with the standard ones.
func ligatures(p props) string {
	v := strings.ToLower(p["ligatures"])
	if v == "all" {
		v = "standardhistoricaldiscretional"
	}
	var out []string
	if strings.Contains(v, "standard") || strings.Contains(v, "contextual") {
		out = append(out, "common-ligatures")
	}
	if strings.Contains(v, "historical") {
		out = append(out, "historical-ligatures")
	}
	if strings.Contains(v, "discretional") {
		out = append(out, "discretionary-ligatures")
	}
	if p.on("cntxtAlts") {
		out = append(out, "contextual")
	}
	if len(out) == 0 {
		return "none"
	}
	// A feature that the list does not name is on by default in CSS.
	for _, off := range [...]string{"no-common-ligatures", "no-historical-ligatures", "no-discretionary-ligatures", "no-contextual"} {
		if !slices.Contains(out, off[3:]) {
			out = append(out, off)
		}
	}
	return strings.Join(out, " ")
}

// dark reports whether Word draws the text of the automatic color white on
// the shading s, such as "1F497D": when its luma is below 40 percent.
func dark(s string) bool {
	v, ok := drawingml.ParseHex(s)
	if !ok {
		return false
	}
	return 299*int(v.R)+587*int(v.G)+114*int(v.B) < 102*1000
}

// hexColor returns the color of a value of WordprocessingML, such as
// "1F497D", as CSS. It returns false for "auto" and for another value.
func hexColor(s string) (string, bool) {
	v, ok := drawingml.ParseHex(s)
	if !ok {
		return "", false
	}
	return drawingml.RGBAFrom(v).CSS(), true
}

// inherited returns the declarations of the properties of a run that a
// child element inherits: the font, the size, the weight, the style, the
// color, the case and the stroke of the glyphs.
func (c *converter) inherited(p props) []decl {
	size := fontSize(p)
	if va := p["vertAlign"]; va == "superscript" || va == "subscript" {
		size *= 0.65
	}
	bold, italic := p.on("b"), p.on("i")
	if complexScript(p) {
		bold, italic = p.on("bCs"), p.on("iCs")
	}
	out := []decl{
		{"font-family", c.family(p)},
		{"-ivy-font-charset", c.charset(p)},
		{"font-size", pt(size)},
		{"font-weight", map[bool]string{true: "bold", false: "normal"}[bold]},
		{"font-style", map[bool]string{true: "italic", false: "normal"}[italic]},
		{"color", c.color(p)},
		{"text-transform", map[bool]string{true: "uppercase", false: "none"}[p.on("caps")]},
		{"font-variant-caps", map[bool]string{true: "small-caps", false: "normal"}[p.on("smallCaps") && !p.on("caps")]},
		{"font-variant-ligatures", ligatures(p)},
	}
	out = append(out, decl{"-ivy-text-stroke", c.textStroke(p)})
	spacing := p.num("spacing", 0) / 20
	if spacing != 0 {
		out = append(out, decl{"letter-spacing", pt(spacing)})
	} else {
		out = append(out, decl{"letter-spacing", "normal"})
	}
	// Word kerns only the text of w:kern, from its size in half points up.
	if kern := p.num("kern", 0); kern > 0 && fontSize(p)*2 >= kern {
		out = append(out, decl{"font-kerning", "normal"})
	} else {
		out = append(out, decl{"font-kerning", "none"})
	}
	return out
}

// own returns the declarations of the properties of a run that a child
// element does not inherit: the lines, the highlight and the position.
func own(p props) []decl {
	var out []decl
	var lines []string
	style := ""
	if u := p["u"]; u != "" && u != "none" {
		lines = append(lines, "underline")
		switch {
		case u == "double":
			style = "double"
		case strings.HasPrefix(u, "dot"):
			style = "dotted"
		case strings.HasPrefix(u, "dash"):
			style = "dashed"
		case strings.HasPrefix(u, "wav"):
			style = "wavy"
		}
	}
	if p.on("strike") || p.on("dstrike") {
		lines = append(lines, "line-through")
		if p.on("dstrike") && style == "" {
			style = "double"
		}
	}
	if len(lines) > 0 {
		out = append(out, decl{"text-decoration-line", strings.Join(lines, " ")})
		if style != "" {
			out = append(out, decl{"text-decoration-style", style})
		}
	}
	if h, ok := highlights[p["highlight"]]; ok {
		out = append(out, decl{"background-color", h})
	} else if v, ok := hexColor(p["shd"]); ok {
		out = append(out, decl{"background-color", v})
	}
	if p.on("outline") {
		// Word draws the outlines of the glyphs in the color of the text,
		// about a 72nd of the size of the font wide, and does not fill
		// them.
		out = append(out, decl{"-ivy-text-outline", pt(fontSize(p) / 72)})
	}
	switch p["vertAlign"] {
	case "superscript":
		out = append(out, decl{"vertical-align", "super"})
	case "subscript":
		out = append(out, decl{"vertical-align", "sub"})
	default:
		if pos := p.num("position", 0) / 2; pos != 0 {
			out = append(out, decl{"vertical-align", pt(pos)})
		}
	}
	return out
}

// runStyle returns the style attribute of a run with the properties p in a
// parent with the properties parent.
func (c *converter) runStyle(p, parent props) string {
	if c.lineParent != nil {
		// the element of the paragraph has the font of its largest run
		parent = parent.over(props{})
		for _, k := range [...]string{"font", "font.ea", "sz"} {
			if v, ok := c.lineParent[k]; ok {
				parent[k] = v
			} else {
				delete(parent, k)
			}
		}
	}
	var s css
	have := map[string]string{}
	for _, d := range c.inherited(parent) {
		have[d.name] = d.value
	}
	for _, d := range c.inherited(p) {
		if have[d.name] != d.value {
			s.set(d.name, d.value)
		}
	}
	if c.lineParent != nil && c.lineMult > 0 {
		// Word gives a line the largest single line of its fonts, so a
		// run of another font has the line of its own font, times the
		// multiple of the paragraph, as in the packages msdoc and rtf
		// (-ivy-line-fonts of the layout)
		if r := c.lineRatio(p); r != c.lineRatio(c.lineParent) {
			s.set("line-height", lineNum(r*c.lineMult))
		}
		if lead := c.eastAsianLead(p); lead != c.eastAsianLead(c.lineParent) {
			s.set("-ivy-line-multiple", c.lineMultipleValue(num(c.lineMult), p))
		}
	}
	for _, d := range own(p) {
		s.set(d.name, d.value)
	}
	for _, d := range c.runBorder(p) {
		s.set(d.name, d.value)
	}
	return s.String()
}

// runBorder returns the declarations of the border of a run with the
// properties p (w:bdr), or nil. Word draws the border around a single line
// of the font, at the distance of the border from it. The layout gives the
// content of an inline box the height of the font size, in the middle of
// the line, so the padding at the top and at the bottom holds the rest of
// the single line. Word draws one border around the runs of the same
// border, so the border has no side where joinBorder joins it to the run
// before or after it, as in the package msdoc.
func (c *converter) runBorder(p props) []decl {
	value, space := border(p["bdr"])
	if value == "" {
		return nil
	}
	size := fontSize(p)
	out := []decl{
		{"border", value},
		{"padding", pt((c.lineRatio(p)-1)/2*size+space) + " " + pt(space)},
	}
	if lines := borderLines(p["bdr"]); lines != "" {
		for _, side := range [...]string{"top", "right", "bottom", "left"} {
			out = append(out, decl{"-ivy-border-" + side + "-lines", lines})
		}
	}
	if c.joinBorder[0] {
		out = append(out, decl{"border-left", "none"}, decl{"padding-left", "0"})
	}
	if c.joinBorder[1] {
		out = append(out, decl{"border-right", "none"}, decl{"padding-right", "0"})
	}
	return out
}

// drawingBorder returns the style of the box of the border of a run with
// the properties p (w:bdr) around its inline drawing d, or "". Word draws
// the border around the drawing, at the distance of the border from it,
// and not around a line of the font. On page 2 of
// libreoffice/docx/pie-chart-data-labels.docx, Word draws a border of
// thinThickSmallGap of 3 points around a chart. In a paragraph of pictures
// alone, the line is as high as the box of the border, as the c141 probe
// of round 25 shows, so the box takes the class bdr, which sits at the
// bottom of the line.
func (c *converter) drawingBorder(d roxmltree.Node, p props) string {
	value, space := border(p["bdr"])
	if value == "" {
		return ""
	}
	if _, ok := child(d, "inline"); !ok {
		return ""
	}
	var s css
	s.set("display", "inline-block")
	s.set("line-height", "0")
	s.set("text-indent", "0")
	s.set("border", value)
	s.set("padding", pt(space))
	if lines := borderLines(p["bdr"]); lines != "" {
		for _, side := range [...]string{"top", "right", "bottom", "left"} {
			s.set("-ivy-border-"+side+"-lines", lines)
		}
	}
	if c.joinBorder[0] {
		s.set("border-left", "none")
		s.set("padding-left", "0")
	}
	if c.joinBorder[1] {
		s.set("border-right", "none")
		s.set("padding-right", "0")
	}
	return s.String()
}

// border returns the value of a border of CSS for a border of
// WordprocessingML, "val sz color space", and the space in points.
func border(v string) (string, float64) {
	width, style := borderLine(v)
	if style == "" {
		return "", 0
	}
	f := strings.Fields(v)
	color, ok := hexColor(f[2])
	if !ok {
		color = "#000000"
	}
	if f[0] == "dashDotStroked" {
		color = halfTone(f[2])
	}
	return pt(width) + " " + style + " " + color, min(number(f[3], 0), 31)
}

// halfTone returns the color of CSS of a color of WordprocessingML, such as
// "FF0000" or "auto" for black, mixed half and half with white.
func halfTone(v string) string {
	c := drawingml.Black
	if n, ok := drawingml.ParseHex(v); ok {
		c = drawingml.RGBAFrom(n)
	}
	return drawingml.RGBA{R: (c.R + 1) / 2, G: (c.G + 1) / 2, B: (c.B + 1) / 2, A: 1}.CSS()
}

// borderLine returns the width in points and the style of CSS of a border
// of WordprocessingML, "val sz color space". The style is "" for no border.
func borderLine(v string) (float64, string) {
	f := strings.Fields(v)
	if len(f) != 4 || f[0] == "nil" || f[0] == "none" {
		return 0, ""
	}
	width := number(f[1], 4) / 8
	style := "solid"
	if _, total := ebook.WordBorderLines(rtfBorderStyle(f[0]), min(max(width, 0.25), 12)); total > 0 {
		return total, "double"
	}
	switch {
	case f[0] == "double", strings.HasPrefix(f[0], "thinThick"), strings.HasPrefix(f[0], "thickThin"), f[0] == "triple":
		style = "double"
		width = max(width*3, 1.5)
	case strings.HasPrefix(f[0], "dot") && !strings.HasPrefix(f[0], "dotDash"):
		style = "dotted"
	case f[0] == "dashDotStroked":
		// Word fills the whole width of the border with thin slanted
		// strokes, which look like a line of half the tone, as the cells
		// of libreoffice/docx/tdf104061-table-section-columns.docx show.
		// The border takes its whole width in the layout of Word, so
		// border draws a solid line of half the tone.
	case strings.HasPrefix(f[0], "dash"):
		style = "dashed"
	case strings.HasPrefix(f[0], "basicWide"):
		// The size of an art border of a page is in points. Word draws
		// a wide line of 3 sevenths of the size in the border, as the
		// first page of poi/docx/stress004.docx shows.
		width = number(f[1], 0) * 3 / 7
	}
	return min(max(width, 0.25), 12), style
}

// borderLines returns the value of -ivy-border-top-lines of a border of
// WordprocessingML, "val sz color space", or "" for a border that is not
// thin-thick, thick-thin or thin-thick-thin (D99).
func borderLines(v string) string {
	f := strings.Fields(v)
	if len(f) != 4 {
		return ""
	}
	lines, _ := ebook.WordBorderLines(rtfBorderStyle(f[0]), min(max(number(f[1], 4)/8, 0.25), 12))
	return lines
}

// rtfBorderStyle returns the name of RTF of a style of a border of
// WordprocessingML of two widths (ECMA-376 Part 1, 17.18.2), such as
// "tnthsg" for thinThickSmallGap, or "".
func rtfBorderStyle(val string) string {
	var order string
	switch {
	case strings.HasPrefix(val, "thinThickThin"):
		order, val = "tnthtn", val[len("thinThickThin"):]
	case strings.HasPrefix(val, "thinThick"):
		order, val = "tnth", val[len("thinThick"):]
	case strings.HasPrefix(val, "thickThin"):
		order, val = "thtn", val[len("thickThin"):]
	default:
		return ""
	}
	switch val {
	case "SmallGap":
		return order + "sg"
	case "MediumGap":
		return order + "mg"
	case "LargeGap":
		return order + "lg"
	}
	return ""
}
