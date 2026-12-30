package msppt

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/odraw"
)

// baseType returns the type of text whose master style a type of text
// inherits: the title for a center title, and the body for the other
// bodies.
func baseType(kind uint32) uint32 {
	switch kind {
	case txCenterTitle:
		return txTitle
	case txCenterBody, txHalfBody, txQuarterBody:
		return txBody
	}
	return kind
}

// levelStyle returns the style of the level of a type of text: the
// defaults of the document, the style of the master for the base type, and
// the style of the master for the type. A level of a master style holds
// only what differs from the level above it, so a level takes the styles
// of the levels above it first, as PowerPoint shows them: the second level
// of a body has the bullet of the first level. box says that the text is
// in a shape of a slide that is not a placeholder. Its text of the type
// Other takes only the defaults of the document, and not the style of the
// master, as PowerPoint draws it. A level takes the levels above it of
// the style of type Other of the document too: the text boxes of
// poi/ppt/br-com-diversas-palestras-nelson-20-20-temas-20-diversos-20-.ppt
// have the lines of 100 percent and the text of 24 points of the first
// level of the document at each level, and not the lines of 93 percent of
// the master. PowerPoint writes them so when it saves the file as a .pptx
// file. pptx does the same with the other style of a master.
func (b *builder) levelStyle(kind uint32, level int, box bool) levelStyle {
	level = max(0, min(level, masterLevels-1))
	if kind >= txTypes {
		kind = txOther
	}
	if box && kind == txOther {
		st := b.d.doc.defaults[0]
		for l := 1; l <= level; l++ {
			st.over(&b.d.doc.other[l])
		}
		return st
	}
	st := b.d.doc.defaults[level]
	if b.master == nil {
		return st
	}
	m := b.master.mainMaster()
	base := baseType(kind)
	if m.hasStyle[base] {
		for l := range level + 1 {
			st.over(&m.styles[base][l])
		}
	}
	if kind != base && m.hasStyle[kind] {
		for l := range level + 1 {
			st.over(&m.styles[kind][l])
		}
	}
	return st
}

// textColor resolves a ColorIndexStruct (MS-PPT 2.12.2): an RGB value, or an
// index of the color scheme.
func (b *builder) textColor(v uint32) (drawingml.RGBA, bool) {
	switch idx := v >> 24; {
	case idx == 0xFE:
		return rgb(uint8(v), uint8(v>>8), uint8(v>>16)), true
	case idx < 8:
		return b.scheme[idx], true
	}
	return drawingml.RGBA{}, false
}

// font returns the name of the font i of the font collection.
func (b *builder) font(i int) (string, bool) {
	if i < 0 || i >= len(b.d.doc.fonts) || b.d.doc.fonts[i] == "" {
		return "", false
	}
	return b.d.doc.fonts[i], true
}

// textShadowOffset is the distance of the shadow of a text from the
// glyphs, and the radius of its blur, in points.
const textShadowOffset = 3

// textShadowAlpha is the opacity of the shadow of a text.
const textShadowAlpha = 0.4

// textShadow returns the shadow of a run whose style has the bit shadow,
// in the color col of the shadows of the color scheme. PowerPoint draws
// it 3 points down and to the right, at 45 degrees, with a blur of 3
// points, as the shadow that it gives such a run when it saves the file
// as .pptx (poi/pptx/custom-geometry.pptx). It draws the color lighter:
// the shadow of the title of page 3 of
// poi/ppt/br-com-diversas-palestras-nelson-20-20-temas-20-diversos-20-.ppt,
// in the gray 808080, darkens the slide by about a third of the
// difference.
func textShadow(col drawingml.RGBA) drawingml.Shadow {
	d := textShadowOffset * math.Sqrt2 / 2
	return drawingml.Shadow{Color: col.WithAlpha(textShadowAlpha), DX: d, DY: d, Blur: textShadowOffset, SX: 1, SY: 1}
}

// defaultKern is the smallest size of the text, in points, that PowerPoint
// kerns in a .ppt file.
const defaultKern = 12

// runStyle converts the style of a run.
func (b *builder) runStyle(c *cf) drawingml.RunStyle {
	var rs drawingml.RunStyle
	// a file of PowerPoint 97 has no kerning in its runs. PowerPoint kerns
	// the text of 12 points and more: the PDF files that it exports from
	// the .ppt files of the corpus move the pairs such as "To", "Wa" and
	// "y." of those sizes closer, and not those of 11 points.
	rs.Kern.Set(defaultKern)
	if c.size.ok && c.size.v >= 1 && c.size.v <= 4000 {
		rs.Size.Set(float64(c.size.v))
	}
	if c.bold.ok {
		rs.Bold.Set(c.bold.v)
	}
	if c.italic.ok {
		rs.Italic.Set(c.italic.v)
	}
	if c.underline.ok {
		rs.Underline.Set(c.underline.v)
	}
	if c.shadow.ok && c.shadow.v {
		rs.Shadow.Set(textShadow(b.scheme[schemeShadow]))
	}
	if c.font.ok {
		if name, ok := b.font(c.font.v); ok {
			rs.Latin.Set(name)
		}
	}
	if c.eaFont.ok {
		if name, ok := b.font(c.eaFont.v); ok {
			rs.EastAsian.Set(name)
		}
	}
	if c.color.ok {
		if col, ok := b.textColor(c.color.v); ok {
			rs.Paint.Set(drawingml.Solid(col))
		}
	}
	if c.position.ok && c.position.v != 0 {
		rs.Baseline.Set(float64(max(-100, min(c.position.v, 100))) / 100)
	}
	return rs
}

// spacing converts a ParaSpacing: a percentage of a line, or a negative
// number of master units.
func spacing(v int) (drawingml.Spacing, bool) {
	switch {
	case v > 0 && v <= 13200:
		return drawingml.Spacing{Pct: float64(v) / 100}, true
	case v < 0:
		return drawingml.Spacing{Points: true, Pt: float64(-v) / unitsPerPoint}, true
	}
	return drawingml.Spacing{}, false
}

// tabAtStart reports whether the paragraph p without a bullet has a tab
// stop where its first line starts. PowerPoint places a tab at the start
// of such a line at that stop, so the tab takes no space: three tabs
// before the text of page 5 of
// poi/ppt/br-com-diversas-palestras-nelson-20-20-temas-20-diversos-20-.ppt,
// with a stop at each half inch from 0, take one inch.
func tabAtStart(p *pf) bool {
	if !p.tabs.ok || (p.hasBullet.ok && p.hasBullet.v) {
		return false
	}
	for _, t := range p.tabs.v {
		if t.pos == p.indent.v {
			return true
		}
	}
	return false
}

// tabAligns are the alignments of TabStopTypeEnum of MS-PPT in
// DrawingML.
var tabAligns = []string{"l", "ctr", "r", "dec"}

// tabStops converts the tab stops of a TabStops.
func tabStops(tabs []tabStop) []drawingml.TabStop {
	stops := make([]drawingml.TabStop, 0, len(tabs))
	for _, t := range tabs {
		align := "l"
		if t.kind >= 0 && t.kind < len(tabAligns) {
			align = tabAligns[t.kind]
		}
		stops = append(stops, drawingml.TabStop{Pos: float64(t.pos) / unitsPerPoint, Align: align})
	}
	return stops
}

// The alignments of TextAlignmentEnum (MS-PPT 2.13.31).
var aligns = []string{"l", "ctr", "r", "just", "dist", "dist", "justLow"}

// paraStyle converts the style of a paragraph, with the style c of its
// runs.
func (b *builder) paraStyle(p *pf, c *cf) drawingml.ParaStyle {
	var ps drawingml.ParaStyle
	if p.align.ok && p.align.v >= 0 && p.align.v < len(aligns) {
		ps.Align.Set(aligns[p.align.v])
	}
	if p.lineSpacing.ok {
		if s, ok := spacing(p.lineSpacing.v); ok {
			ps.LineSpacing.Set(s)
		}
	}
	if p.spaceBefore.ok {
		if s, ok := spacing(p.spaceBefore.v); ok {
			ps.SpaceBefore.Set(s)
		}
	}
	if p.spaceAfter.ok {
		if s, ok := spacing(p.spaceAfter.v); ok {
			ps.SpaceAfter.Set(s)
		}
	}
	margin := float64(p.leftMargin.v) / unitsPerPoint
	if p.leftMargin.ok {
		ps.MarL.Set(margin)
	}
	if p.indent.ok {
		ps.Indent.Set(float64(p.indent.v)/unitsPerPoint - margin)
	}
	if p.defaultTab.ok && p.defaultTab.v > 0 {
		ps.DefTab.Set(float64(p.defaultTab.v) / unitsPerPoint)
	}
	if p.tabs.ok {
		ps.Tabs.Set(tabStops(p.tabs.v))
	}
	switch {
	case p.hasBullet.ok && p.hasBullet.v:
		bu, font := b.bullet(p)
		ps.Bullet.Set(bu)
		ps.BulletFont.Set(font)
		if p.bulletHasColor.v && p.bulletColor.ok {
			if col, ok := b.textColor(p.bulletColor.v); ok {
				ps.BulletColor.Set(&col)
			}
		}
		if p.bulletHasSize.v && p.bulletSize.ok {
			switch v := p.bulletSize.v; {
			case v >= 25 && v <= 400:
				ps.BulletSize.Set(&drawingml.BulletSize{Pct: float64(v) / 100})
			case v < 0 && v >= -4000:
				ps.BulletSize.Set(&drawingml.BulletSize{Points: true, Pt: float64(-v)})
			}
		}
	default:
		// the first line of a paragraph without a bullet starts at the
		// indent, and the next lines at the left margin, as PowerPoint
		// draws them. The metroBlob of a shape can give other margins.
		ps.Bullet.Set(drawingml.Bullet{Kind: drawingml.BulletNone})
	}
	ps.Run = b.runStyle(c)
	return ps
}

// The characters of the bullets and of the text of the font Wingdings that
// the package draws with a font of Unicode. 0xE8 is the arrow of
// "PASA ➔ PISA" on page 2 of poi/ppt/41246-2.ppt.
var (
	wingdingsBullets = map[uint16]string{
		0x9F: "•", 0xA7: "▪", 0x6C: "●", 0x6E: "■", 0x71: "❑", 0x75: "◆", 0xD8: "➢", 0xFC: "✓",
		0xA8: "◻", 0x76: "❖", 0xE0: "➔", 0xF0: "⇨", 0x77: "⬥", 0xA4: "◉", 0x6F: "□", 0x70: "◼",
		0xE8: "➔", 0xEF: "⇦", 0xF1: "⇧", 0xF2: "⇩", 0xFB: "✗",
	}
)

// bullet returns the bullet of the character of p, and its font. A
// character of a symbol font takes its character of Unicode and the font
// of the text, with the advance of the symbol font when
// drawingml.SymbolAdvance knows it. It keeps the symbol font and the code,
// so that the bullet draws the glyph of the symbol font when the program
// has the font.
func (b *builder) bullet(p *pf) (drawingml.Bullet, string) {
	ch := uint16(0x2022)
	if p.bulletChar.ok && p.bulletChar.v != 0 {
		ch = p.bulletChar.v
	}
	var font string
	if p.bulletHasFont.v && p.bulletFont.ok {
		font, _ = b.font(p.bulletFont.v)
	}
	lower := strings.ToLower(font)
	code := ch
	if code >= 0xF000 && code <= 0xF0FF {
		code -= 0xF000
	}
	adv, _ := drawingml.SymbolAdvance(font, rune(code))
	symbol := func(s string, adv float64) drawingml.Bullet {
		return drawingml.Bullet{Kind: drawingml.BulletChar, Char: s, Advance: adv, SymbolFont: font, SymbolCode: rune(code)}
	}
	switch {
	case strings.HasPrefix(lower, "wingdings"):
		if s, ok := wingdingsBullets[code]; ok {
			return symbol(s, adv), ""
		}
		return symbol("•", 0), ""
	case lower == "symbol":
		if r, ok := symbolChar(code); ok {
			return symbol(string(r), adv), ""
		}
		return symbol("•", 0), ""
	case ch >= 0xF000 && ch <= 0xF0FF:
		return symbol("•", 0), ""
	}
	if ch < 0x20 || (ch >= 0xD800 && ch < 0xE000) {
		return drawingml.Bullet{Kind: drawingml.BulletChar, Char: "•"}, font
	}
	return drawingml.Bullet{Kind: drawingml.BulletChar, Char: string(rune(ch))}, font
}

// textBody converts a text with its style, in a shape with the properties
// c. The text of a slide number takes the number of the slide. props9 are
// the picture bullets and the automatic numbers of the paragraphs, which
// the first run of a paragraph selects. box says that the shape is a shape
// of a slide that is not a placeholder, as levelStyle takes it.
func (b *builder) textBody(t *text, c odraw.Chain, props9 []pf9, box bool) *drawingml.TextBody {
	units := t.units
	if len(units) == 0 {
		return nil
	}
	tb := &drawingml.TextBody{Body: odraw.BodyStyle(c), NoKerning: true, NoLigatures: true, WinBaseline: true, LineBaselines: true, Word97Breaks: true, TightBullets: true}
	n := len(units)
	if t.styleLen > 0 {
		n = t.styleLen
	}
	paras, chars := readStyleRuns(t.style, n)
	fields := make(map[int]bool, len(t.fields))
	for _, f := range t.fields {
		fields[f] = true
	}
	metas := make(map[int]bool, len(t.metas))
	for _, f := range t.metas {
		metas[f] = true
	}
	paraEnds, charEnds := runEnds(paras), runEnds(chars)
	// runAt returns the run of runs that holds the character i, and the
	// offset of its end
	runAt := func(runs []styleRun, ends []int, i int) (*styleRun, int) {
		k := sort.SearchInts(ends, i+1)
		if k >= len(runs) && t.styleLen > 0 && len(runs) > 0 {
			// the text replaces the text of the style, whose last run goes
			// on to its end
			return &runs[len(runs)-1], len(units) + 1
		}
		if k >= len(runs) {
			return nil, len(units) + 1
		}
		return &runs[k], ends[k]
	}
	maxParas := b.d.cfg.Limits.MaxObjects
	for start := 0; start <= len(units) && len(tb.Paragraphs) < maxParas; {
		end := start
		for end < len(units) && units[end] != '\r' {
			end++
		}
		level := 0
		var own pf
		if r, _ := runAt(paras, paraEnds, start); r != nil {
			level, own = r.level, r.pf
		}
		ls := b.levelStyle(t.kind, level, box)
		p := ls.pf
		// the ruler of the text gives the margins of its levels, and its
		// tab stops
		if r := t.ruler.levels[max(0, min(level, masterLevels-1))]; r.margin.ok || r.indent.ok {
			p.leftMargin.over(r.margin)
			p.indent.over(r.indent)
		}
		p.defaultTab.over(t.ruler.defaultTab)
		p.tabs.over(t.ruler.tabs)
		p.over(&own)
		para := drawingml.Paragraph{Level: max(0, min(level, masterLevels-1)), Style: b.paraStyle(&p, &ls.cf)}
		if p.hasBullet.ok && p.hasBullet.v && len(props9) > 0 {
			k := 0
			if r, _ := runAt(chars, charEnds, start); r != nil && r.cf.pp9rt.ok {
				k = r.cf.pp9rt.v
			}
			if k < len(props9) {
				if bu, ok := b.bullet9(&props9[k]); ok {
					para.Style.Bullet.Set(bu)
				}
			}
		}
		// the first tab of the paragraph goes to the stop at the start of
		// its line and takes no space. A line of tabs alone keeps its
		// tabs, so that it keeps the height of its text (page 16 of
		// poi/ppt/br-com-diversas-palestras-nelson-20-20-temas-20-diversos-20-.ppt)
		first := start
		if first < end && units[first] == '\t' && tabAtStart(&p) &&
			slices.ContainsFunc(units[start:end], func(u uint16) bool { return u != '\t' }) {
			first++
		}
		for i := first; i < end; {
			var cc cf
			runEnd := end
			if r, e := runAt(chars, charEnds, i); r != nil {
				cc, runEnd = r.cf, min(e, end)
			}
			full := ls.cf
			full.over(&cc)
			rs := b.runStyle(&full)
			link, linkEnd := t.linkAt(i)
			runEnd = min(runEnd, linkEnd)
			lang, langEnd := t.langAt(i, b.d.doc.lang)
			runEnd = min(runEnd, langEnd)
			if lang != "" {
				rs.Lang.Set(lang)
			}
			if link {
				// a hyperlink takes the color of the scheme for the
				// hyperlinks, and an underline, as PowerPoint draws it
				rs.Paint.Set(drawingml.Solid(b.scheme[schemeHyperlink]))
				rs.Underline.Set(true)
				rs.Link.Set(true)
			}
			symbol := strings.EqualFold(rs.Latin.V, "symbol")
			if symbol {
				// the characters of the font Symbol take their characters of
				// Unicode, in the font of the text
				rs.Latin = drawingml.Opt[string]{}
			}
			var sb strings.Builder
			j := i
			for ; j < runEnd; j++ {
				u := units[j]
				switch {
				case u == 0x0B:
					if sb.Len() > 0 {
						para.Runs = append(para.Runs, drawingml.Run{Text: sb.String(), Style: rs})
						sb.Reset()
					}
					para.Runs = append(para.Runs, drawingml.Run{Break: true, Style: rs})
					continue
				case fields[j] && u == '*':
					sb.WriteString(strconv.Itoa(b.number))
					continue
				case metas[j] && u == '*':
					// the footer of a slide whose headers and footers give
					// no text for it (poi/ppt/41246-2.ppt)
					continue
				case u == '\t':
					sb.WriteByte('\t')
					continue
				case u < 0x20:
					continue
				}
				if symbol {
					if r, ok := symbolChar(u); ok {
						sb.WriteRune(r)
						continue
					}
				}
				if u >= 0xF000 && u <= 0xF0FF {
					// a character of a symbol font in the private area
					// takes the symbol font of the run, as PowerPoint draws
					// it
					sb.WriteRune(b.privateChar(u, &full))
					continue
				}
				if utf16.IsSurrogate(rune(u)) && j+1 < runEnd {
					if r := utf16.DecodeRune(rune(u), rune(units[j+1])); r != 0xFFFD {
						sb.WriteRune(r)
						j++
						continue
					}
				}
				sb.WriteRune(rune(u))
			}
			if sb.Len() > 0 {
				para.Runs = append(para.Runs, drawingml.Run{Text: sb.String(), Style: rs})
			}
			para.End = rs
			i = max(j, i+1)
		}
		if start == end {
			full := ls.cf
			if r, _ := runAt(chars, charEnds, start); r != nil {
				full.over(&r.cf)
			}
			para.End = b.runStyle(&full)
		}
		tb.Paragraphs = append(tb.Paragraphs, para)
		start = end + 1
	}
	tb.Number()
	return tb
}

// runEnds returns the offset of the end of each run.
func runEnds(runs []styleRun) []int {
	ends := make([]int, len(runs))
	end := 0
	for i, r := range runs {
		end += r.count
		ends[i] = end
	}
	return ends
}

// privateChar returns the character of Unicode of the character u of the
// private area from 0xF000, which is the character u-0xF000 of the symbol
// font of the style c: Symbol by default. A character of a font that the
// package does not map is a bullet.
func (b *builder) privateChar(u uint16, c *cf) rune {
	font := "Symbol"
	if c.symFont.ok {
		if name, ok := b.font(c.symFont.v); ok {
			font = name
		}
	}
	lower := strings.ToLower(font)
	switch {
	case lower == "symbol":
		if r, ok := symbolChar(u); ok {
			return r
		}
	case strings.HasPrefix(lower, "wingdings"):
		if s, ok := wingdingsBullets[u-0xF000]; ok {
			r, _ := utf8.DecodeRuneInString(s)
			return r
		}
	}
	return '•'
}

// symbolChars maps the characters of the font Symbol from 0x20 onto
// Unicode, as the encoding of the font Symbol of Adobe does.
var symbolChars = [...]rune{
	' ', '!', '∀', '#', '∃', '%', '&', '∋', '(', ')', '∗', '+', ',', '−', '.', '/',
	'0', '1', '2', '3', '4', '5', '6', '7', '8', '9', ':', ';', '<', '=', '>', '?',
	'≅', 'Α', 'Β', 'Χ', 'Δ', 'Ε', 'Φ', 'Γ', 'Η', 'Ι', 'ϑ', 'Κ', 'Λ', 'Μ', 'Ν', 'Ο',
	'Π', 'Θ', 'Ρ', 'Σ', 'Τ', 'Υ', 'ς', 'Ω', 'Ξ', 'Ψ', 'Ζ', '[', '∴', ']', '⊥', '_',
	'‾', 'α', 'β', 'χ', 'δ', 'ε', 'φ', 'γ', 'η', 'ι', 'ϕ', 'κ', 'λ', 'μ', 'ν', 'ο',
	'π', 'θ', 'ρ', 'σ', 'τ', 'υ', 'ϖ', 'ω', 'ξ', 'ψ', 'ζ', '{', '|', '}', '∼', ' ',
}

// symbolHigh maps the characters of the font Symbol from 0xA0.
var symbolHigh = map[uint16]rune{
	0xA1: 'ϒ', 0xA2: '′', 0xA3: '≤', 0xA4: '⁄', 0xA5: '∞', 0xA6: 'ƒ', 0xA7: '♣',
	0xA8: '♦', 0xA9: '♥', 0xAA: '♠', 0xAB: '↔', 0xAC: '←', 0xAD: '↑', 0xAE: '→',
	0xAF: '↓', 0xB0: '°', 0xB1: '±', 0xB2: '″', 0xB3: '≥', 0xB4: '×', 0xB5: '∝',
	0xB6: '∂', 0xB7: '•', 0xB8: '÷', 0xB9: '≠', 0xBA: '≡', 0xBB: '≈', 0xBC: '…',
	0xC5: '⊕', 0xC6: '∅', 0xC7: '∩', 0xC8: '∪', 0xC9: '⊃', 0xCA: '⊇', 0xCB: '⊄',
	0xCC: '⊂', 0xCD: '⊆', 0xCE: '∈', 0xCF: '∉', 0xD0: '∠', 0xD1: '∇', 0xD6: '√',
	0xD7: '⋅', 0xD8: '¬', 0xD9: '∧', 0xDA: '∨', 0xDB: '⇔', 0xDC: '⇐', 0xDD: '⇑',
	0xDE: '⇒', 0xDF: '⇓', 0xE5: '∑', 0xF2: '∫',
}

// symbolChar returns the character of Unicode of the character u of the
// font Symbol, which can be in the private area from 0xF000.
func symbolChar(u uint16) (rune, bool) {
	if u >= 0xF000 && u <= 0xF0FF {
		u -= 0xF000
	}
	switch {
	case u >= 0x20 && u < 0x80:
		return symbolChars[u-0x20], true
	case u >= 0xA0 && u <= 0xFF:
		r, ok := symbolHigh[u]
		return r, ok
	}
	return 0, false
}
