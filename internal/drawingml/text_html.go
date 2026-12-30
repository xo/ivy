package drawingml

import (
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/fontdb"
)

// The defaults of a text body, from ECMA-376 Part 1, 21.1.2.1.1 and
// 21.1.2.3.9.
const (
	// defaultInsetX and defaultInsetY are the insets of a text box, 0.1
	// and 0.05 inches.
	defaultInsetX = 7.2
	defaultInsetY = 3.6
	// defaultSize is the size of a run without a size.
	defaultSize = 18.0
	// pictureBullet is the height of the picture of a bullet, for a
	// bullet of the size 1. PowerPoint draws the pictures of 15 and of 12
	// pixels of page 42 of custom-geometry.ppt of the corpus 16 points
	// high, for a text of 24 points.
	pictureBullet = 2.0 / 3
	// lineFactor is the height of a line of single spacing, for a size of
	// 1. PowerPoint draws a line of 100 percent at about 1.2 times the size
	// of its text.
	lineFactor = 1.2
	// fontLineFactor is lineFactor for TextBody.FontLines: the ascent and
	// the descent of the fonts of LibreOffice are about 1.17 times their
	// size, from 1.12 for Liberation Sans to 1.16 for DejaVu Sans.
	fontLineFactor = 1.17
	// overflowLines is the height of the page of a text body, past its
	// box, in multiples of the height of the box, so that the text that
	// overflows the box still draws.
	overflowLines = 4
)

// TextBox is a text body that is ready for the layout: a document of HTML
// on a page, and the place of the page in the box of the text.
type TextBox struct {
	// HTML is the document.
	HTML string
	// Width and Height are the size of the page in points.
	Width, Height float64
	// Transform maps the page onto the box of the text.
	Transform okage.Transform
}

// Box returns the text body as a document of HTML for the box of the size
// w by h points. theme gives the fonts of the theme, and can be nil. It
// returns false for a body without text, or a box without area.
func (tb *TextBody) Box(theme *Theme, w, h float64) (TextBox, bool) {
	if tb.Empty() || !(w > 0 && h > 0) {
		return TextBox{}, false
	}
	b := tb.Body
	l, t := b.Insets[0].Or(defaultInsetX), b.Insets[1].Or(defaultInsetY)
	r, bt := b.Insets[2].Or(defaultInsetX), b.Insets[3].Or(defaultInsetY)
	iw, ih := max(w-l-r, 1), max(h-t-bt, 1)
	m := okage.TransformFromTranslate(float32(l), float32(t))
	pw, ph := iw, ih
	switch b.Vert.Or("horz") {
	case "vert", "eaVert", "wordArtVert", "mongolianVert", "wordArtVertRtl":
		// the lines go down, and the page turns clockwise
		pw, ph = ih, iw
		m = okage.TransformFromTranslate(float32(l+iw), float32(t)).PreRotate(90)
	case "vert270":
		pw, ph = ih, iw
		m = okage.TransformFromTranslate(float32(l), float32(t+ih)).PreRotate(-90)
	}
	if rot := b.Rotation.Or(0); rot != 0 && !math.IsNaN(rot) {
		m = okage.TransformFromRotateAt(float32(rot), float32(w/2), float32(h/2)).PreConcat(m)
	}
	page := max(ph*overflowLines, ph+720)
	row := ph
	if vert := b.Vert.Or("horz"); vert == "horz" || vert == "" {
		// The insets can be taller than the box. PowerPoint then puts
		// the middle or the bottom of the text where the insets put it,
		// above the bottom of the box, and the text goes past the top.
		switch short := h - t - bt - ih; b.Anchor.Or("t") {
		case "ctr":
			m = m.PreTranslate(0, float32(short/2))
		case "b":
			m = m.PreTranslate(0, float32(short))
		}
	}
	switch b.Anchor.Or("t") {
	case "ctr":
		// the text that overflows a box goes past its top and its bottom
		// by the same amount, so the row is taller than the box by the
		// same space above and below
		extra := (page - ph) / 2
		row, page = ph+2*extra, ph+2*extra
		m = m.PreTranslate(0, float32(-extra))
	case "b":
		// the text that overflows goes past the top of the box
		extra := page - ph
		row = page
		m = m.PreTranslate(0, float32(-extra))
	}
	doc := tb.html(theme, pw, row, page)
	return TextBox{HTML: doc, Width: pw, Height: page, Transform: m}, true
}

// html writes the document of the text body on a page of the width w and
// the height page, with the text in the top h points.
func (tb *TextBody) html(theme *Theme, w, h, page float64) string {
	var sb strings.Builder
	b := tb.Body
	scale := b.FontScale.Or(1)
	reduction := b.LineReduction.Or(0)
	whiteSpace := "pre-wrap"
	if !b.Wrap.Or(true) {
		whiteSpace = "pre"
	}
	fmt.Fprintf(&sb, `<!DOCTYPE html><html%s><head><meta charset="utf-8"><style>
@page { size: %spt %spt; margin: 0 }
html, body { margin: 0; padding: 0 }
table { border-collapse: collapse; border-spacing: 0; table-layout: fixed; width: 100%% }
td { padding: 0; overflow-wrap: break-word }
p { margin: 0; white-space: %s; overflow-wrap: break-word; %s%s%s%s%s }
span.b { display: inline-block; text-indent: 0; white-space: pre; line-height: 0 }
</style></head><body>`, tb.langAttr(), num(w), num(page), whiteSpace, tb.hyphens(), kerning(tb.NoKerning), ligatures(tb.NoLigatures), winBaseline(tb.WinBaseline), word97Breaks(tb.Word97Breaks))
	align := "top"
	switch b.Anchor.Or("t") {
	case "ctr":
		align = "middle"
	case "b":
		align = "bottom"
	}
	fmt.Fprintf(&sb, `<table><tr style="height:%spt"><td style="vertical-align:%s">`, num(h), align)
	if cols := b.Columns.Or(1); cols > 1 && b.FillColumns.Or(false) {
		fmt.Fprintf(&sb, `<div style="column-count:%d;column-gap:%spt;column-fill:auto;height:%spt">`, cols, num(b.ColumnGap.Or(0)), num(h))
	} else if cols > 1 {
		fmt.Fprintf(&sb, `<div style="column-count:%d;column-gap:%spt">`, cols, num(b.ColumnGap.Or(0)))
	} else if end := tb.lastDescent(scale, reduction); end > 0 && align != "top" {
		fmt.Fprintf(&sb, `<div style="margin-bottom:-%spt">`, num(end))
	} else {
		sb.WriteString("<div>")
	}
	for i := range tb.Paragraphs {
		writeParagraph(&sb, &tb.Paragraphs[i], theme, scale, reduction, i == 0, i == len(tb.Paragraphs)-1, tb)
	}
	sb.WriteString("</div></td></tr></table></body></html>")
	return sb.String()
}

// winDescent is usWinDescent of the fonts of Windows in ems, about that of
// Arial, Times New Roman and Tahoma (0.21 to 0.22 em).
const winDescent = 0.215

// lastDescent returns the space in points under the baseline of the last
// line of the body that PowerPoint does not count in the height of the
// text, with LineBaselines. For a spacing of more than 100%, the baseline
// is at 0.75 of the line below its top, and PowerPoint ends the text at
// the baseline plus usWinDescent of the font. So the text of the anchors
// b and ctr is lower than the bottom of its last line (the slides 7 to 9
// of ls.ppt of round 21 of the review).
func (tb *TextBody) lastDescent(scale, reduction float64) float64 {
	if !tb.WinBaseline || !tb.LineBaselines || len(tb.Paragraphs) == 0 {
		return 0
	}
	p := &tb.Paragraphs[len(tb.Paragraphs)-1]
	ls := p.Style.LineSpacing
	multiple := max(1-reduction, 0.1)
	if ls.OK {
		if ls.V.Points {
			return 0
		}
		multiple = max(ls.V.Pct-reduction, 0.1)
	}
	if multiple <= 1 {
		return 0
	}
	size := 0.0
	for _, r := range p.Runs {
		if r.Text != "" {
			size = max(size, r.Style.Size.Or(defaultSize))
		}
	}
	if size == 0 {
		size = p.End.Size.Or(defaultSize)
	}
	size = scaledSize(size, scale)
	line := multiple * tb.paraLineFactor(&p.Style) * size
	return max(0.25*line-winDescent*size, 0)
}

// FlowBox is a box of a text that flows through several boxes, such as the
// linked text frames of Publisher.
type FlowBox struct {
	// W and H are the size of the box in points.
	W, H float64
	// Insets are the left, top, right and bottom insets of the text in
	// the box, in points.
	Insets [4]float64
	// Anchor is the vertical alignment of the text in the box: "t", "ctr"
	// or "b", as the attribute anchor of a:bodyPr. The empty string is
	// "t".
	Anchor string
}

// FlowHTML returns the text body as one document of HTML whose page n is
// the box n of boxes. The text that does not fit in a box goes on at the
// top of the next one. The page n draws at the origin of the box n. The
// anchor of a box places the text in it. The vertical alignment, the
// columns and the direction of the body do not apply. A paragraph can
// leave one line at the bottom of a box and one at the top of the next,
// as Publisher leaves "Then, we had to look up" at the bottom of a column
// of poi/pub/sample-newsletter.pub. It returns false for a body without
// text or without a box.
func (tb *TextBody) FlowHTML(theme *Theme, boxes []FlowBox) (string, bool) {
	if tb.Empty() || len(boxes) == 0 {
		return "", false
	}
	var sb strings.Builder
	b := tb.Body
	scale := b.FontScale.Or(1)
	reduction := b.LineReduction.Or(0)
	whiteSpace := "pre-wrap"
	if !b.Wrap.Or(true) {
		whiteSpace = "pre"
	}
	sb.WriteString(`<!DOCTYPE html><html` + tb.langAttr() + `><head><meta charset="utf-8"><style>`)
	for i, fb := range boxes {
		w, h := max(fb.W, 1), max(fb.H, 1)
		in := fb.Insets
		// a box without room for the text keeps 1 point for it
		t, bt := in[1], min(in[3], max(h-in[1]-1, 0))
		l, r := in[0], min(in[2], max(w-in[0]-1, 0))
		sel := ""
		if i > 0 {
			sel = fmt.Sprintf(" :nth(%d)", i+1)
		}
		align := ""
		switch fb.Anchor {
		case "ctr":
			align = "; -ivy-page-align: center"
		case "b":
			align = "; -ivy-page-align: bottom"
		}
		fmt.Fprintf(&sb, "\n@page%s { size: %spt %spt; margin: %spt %spt %spt %spt%s }", sel, num(w), num(h), num(t), num(r), num(bt), num(l), align)
	}
	fmt.Fprintf(&sb, `
html, body { margin: 0; padding: 0 }
p { margin: 0; white-space: %s; overflow-wrap: break-word; %s; orphans: 1; widows: 1%s%s%s%s }
span.b { display: inline-block; text-indent: 0; white-space: pre; line-height: 0 }
</style></head><body><div>`, whiteSpace, tb.hyphens(), kerning(tb.NoKerning), ligatures(tb.NoLigatures), winBaseline(tb.WinBaseline), word97Breaks(tb.Word97Breaks))
	for i := range tb.Paragraphs {
		writeParagraph(&sb, &tb.Paragraphs[i], theme, scale, reduction, i == 0, i == len(tb.Paragraphs)-1, tb)
	}
	sb.WriteString("</div></body></html>")
	return sb.String(), true
}

// hyphens returns the declarations of CSS of the elements p for the
// hyphenation of the body. A hyphenated body leaves at least 2 letters
// before the hyphen and 3 after it, as Word does in English.
func (tb *TextBody) hyphens() string {
	if !tb.Hyphenate {
		return "hyphens: none"
	}
	h := "hyphens: auto; hyphenate-limit-chars: auto 2 3"
	if tb.HyphenZone > 0 {
		h += "; hyphenate-limit-zone: " + num(tb.HyphenZone) + "pt"
	}
	return h
}

// langAttr returns the attribute lang of the element html of the body, or
// nothing for a body without a language.
func (tb *TextBody) langAttr() string {
	if tb.Lang == "" {
		return ""
	}
	return ` lang="` + html.EscapeString(tb.Lang) + `"`
}

// kerning returns the declaration of CSS of the elements p that turns the
// kerning off, or nothing.
func kerning(off bool) string {
	if off {
		return "; font-kerning: none"
	}
	return ""
}

// ligatures returns the declaration of CSS of the elements p that turns
// the common ligatures off, or nothing.
func ligatures(off bool) string {
	if off {
		return "; font-variant-ligatures: no-common-ligatures"
	}
	return ""
}

// word97Breaks returns the declaration of CSS of the elements p that breaks
// the lines as PowerPoint does, or nothing. A tab at the start of a line
// that the width wrapped takes no width in PowerPoint, and PowerPoint
// rounds the advance of each glyph to 1/8 pt (D116).
func word97Breaks(on bool) string {
	if on {
		return "; -ivy-line-break: word97; -ivy-tab-wrap: collapse; -ivy-advance-grid: 0.125pt"
	}
	return ""
}

// scaledSize returns the size of a text of the size size at the font scale
// of the autofit of its body. PowerPoint rounds a size that it scales to a
// whole point: a text of 44 points at the scale of 90 percent is 40 points
// high, and not 39.6.
func scaledSize(size, scale float64) float64 {
	if scale == 1 {
		return size
	}
	return max(math.Round(size*scale), 1)
}

// winBaseline returns the declaration of CSS of the elements p that puts
// the baseline of a line where PowerPoint puts it, or nothing (D71).
func winBaseline(on bool) string {
	if on {
		return "; -ivy-line-baseline: win"
	}
	return ""
}

// writeParagraph writes a paragraph as an element p. The space before the
// first paragraph of a body and the space after its last one are left
// out, as PowerPoint does: they do not move the text of a box that centers
// it. tb holds the options of the body, TightBullets and FontLines.
func writeParagraph(sb *strings.Builder, p *Paragraph, theme *Theme, scale, reduction float64, first, last bool, tb *TextBody) {
	s := &p.Style
	run := p.End
	for _, r := range p.Runs {
		if r.Text != "" {
			run = r.Style
			break
		}
	}
	size := scaledSize(run.Size.Or(defaultSize), scale)
	strut, strutFamily := strutSize(p, size, scale), fontFamily(run.Latin.Or(""), run.Generic.Or(""), theme)
	sb.WriteString(`<p style="`)
	fmt.Fprintf(sb, "font-size:%spt;font-family:%s;", num(strut), strutFamily)
	// marL and marR are the margins at the start and the end of the line, so
	// they change sides in a paragraph from right to left.
	start, end := "padding-left", "padding-right"
	if s.RTL.Or(false) {
		start, end = end, start
	}
	if v := s.MarL.Or(0); v != 0 {
		fmt.Fprintf(sb, "%s:%spt;", start, num(max(v, 0)))
	}
	if v := s.MarR.Or(0); v > 0 {
		fmt.Fprintf(sb, "%s:%spt;", end, num(v))
	}
	if v := s.Indent.Or(0); v != 0 {
		fmt.Fprintf(sb, "text-indent:%spt;", num(v))
	}
	writeTabs(sb, s)
	// a:pPr algn names the side of the box, and not the start or the end
	// of the direction of the paragraph
	switch s.Align.Or("l") {
	case "l":
		if s.RTL.Or(false) {
			sb.WriteString("text-align:left;")
		}
	case "ctr":
		sb.WriteString("text-align:center;")
		if tb.Hyphenate {
			// Publisher does not hyphenate a centered paragraph, such
			// as "This week's award recipients:" of
			// poi/pub/sample-newsletter.pub
			sb.WriteString("hyphens:manual;")
		}
	case "r":
		sb.WriteString("text-align:right;")
	case "just", "dist", "justLow", "thaiDist":
		sb.WriteString("text-align:justify;")
	}
	if s.RTL.Or(false) {
		sb.WriteString("direction:rtl;")
		if s.Bullet.OK && s.Bullet.V.Kind != BulletNone && !paragraphEmpty(p) {
			// PowerPoint keeps the spaces at the end of the first line of
			// a paragraph from right to left with a bullet, between the
			// text from left to right and the bullet (page 11 of
			// poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx)
			sb.WriteString("-ivy-first-line-spaces:keep;")
		}
	}
	// The space after a paragraph and the space before the next one add
	// up in PowerPoint, so they are paddings, which do not collapse as
	// margins do (poi/pptx/pptx2svg.pptx).
	if v, ok := spacing(s.SpaceBefore, size); ok && !first {
		fmt.Fprintf(sb, "padding-top:%spt;", num(v))
	}
	if v, ok := spacing(s.SpaceAfter, size); ok && !last {
		fmt.Fprintf(sb, "padding-bottom:%spt;", num(v))
	}
	// a line of single spacing is 1.2 times the size of its text in
	// PowerPoint, whatever the font. The line of the layout follows the
	// metrics of the font, which can be shorter, as for Carlito. The font
	// scale and the line reduction of an autofit leave a spacing in points
	// as it is (poi/pptx/pptx2svg.pptx).
	// With FontLines, a line of single spacing is as high as the ascent
	// and the descent of its fonts, the line-height normal of the layout.
	factor := tb.paraLineFactor(s)
	multiple := 0.0
	switch ls := s.LineSpacing; {
	case ls.OK && ls.V.Points:
		fmt.Fprintf(sb, "line-height:%spt;", num(ls.V.Pt))
	case tb.FontLines && !s.LineFactor.OK && reduction == 0 && (!ls.OK || ls.V.Pct == 1):
		sb.WriteString("line-height:normal;")
	case ls.OK:
		multiple = max(ls.V.Pct-reduction, 0.1)
		fmt.Fprintf(sb, "line-height:%s;", num(multiple*factor))
	default:
		multiple = max(1-reduction, 0.1)
		fmt.Fprintf(sb, "line-height:%s;", num(multiple*factor))
	}
	// A line of a spacing in percent other than 100% has its baseline where
	// PowerPoint puts it for that multiple.
	if tb.WinBaseline && tb.LineBaselines && multiple > 0 && multiple != 1 {
		fmt.Fprintf(sb, "-ivy-line-baseline:win %s;", num(multiple))
	}
	sb.WriteString(`">`)
	if paragraphEmpty(p) {
		sb.WriteString("<br></p>")
		return
	}
	writeBullet(sb, p, &run, theme, scale, tb.TightBullets, tb.Fonts)
	// text reports whether the line of the run has text before it. A
	// break makes its own line as high as its size only when the line has
	// no text, as PowerPoint does.
	text := false
	// ltr says that an element span from left to right holds the runs.
	// PowerPoint draws a run without a character from right to left from
	// left to right in a paragraph from right to left, with its spaces and
	// its punctuation: "state." keeps its period at the right (page 11 of
	// poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx). The span
	// keeps such runs together, and in their order, on a line that the
	// layout puts from right to left.
	ltr := false
	rtl := s.RTL.Or(false)
	for _, r := range p.Runs {
		if ltr && (r.Break || r.Text != "" && strings.ContainsFunc(r.Text, rtlRune)) {
			sb.WriteString("</span>")
			ltr = false
		}
		if r.Break {
			if text {
				sb.WriteString("<br>")
			} else {
				writeBreak(sb, &r.Style, theme, scale)
			}
			text = false
			continue
		}
		if r.Text == "" {
			continue
		}
		text = true
		if rtl && !ltr && !strings.ContainsFunc(r.Text, rtlRune) {
			sb.WriteString(`<span style="direction:ltr">`)
			ltr = true
		}
		sb.WriteString(`<span`)
		if lang := r.Style.Lang.Or(""); lang != "" && strings.ContainsFunc(r.Text, fontdb.IsCJK) {
			// The language selects the font of the East Asian text. The
			// span of a Latin text keeps the language of the paragraph.
			sb.WriteString(` lang="` + html.EscapeString(lang) + `"`)
		}
		sb.WriteString(` style="`)
		writeRunStyle(sb, &r.Style, theme, scale)
		if !tb.FontLines && r.Style.Baseline.Or(0) == 0 && scaledSize(r.Style.Size.Or(defaultSize), scale) <= strut &&
			fontFamily(r.Style.Latin.Or(""), r.Style.Generic.Or(""), theme) != strutFamily {
			// PowerPoint makes a line 1.2 times as high as its text,
			// whatever its fonts. A run of another font, such as Courier
			// New in a line of Tahoma, has another ascent and descent, and
			// its line would make the line of the layout higher (page 20
			// of poi/ppt/npe.ppt). A line height of 0 keeps it out of the
			// line, and the strut of the paragraph is as high.
			sb.WriteString("line-height:0;")
		}
		sb.WriteString(`">`)
		sb.WriteString(escapeText(r.Text, &r.Style))
		sb.WriteString("</span>")
	}
	if ltr {
		sb.WriteString("</span>")
	}
	if n := len(p.Runs); n > 0 && p.Runs[n-1].Break {
		// a break at the end of a paragraph starts an empty line, which a
		// last element br of HTML does not make
		end := p.End
		if !end.Size.OK {
			end = p.Runs[n-1].Style
		}
		writeBreak(sb, &end, theme, scale)
	}
	sb.WriteString("</p>")
}

// rtlRune reports whether r is a letter of a script from right to left.
func rtlRune(r rune) bool {
	return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic)
}

// strutSize returns the font size of the element p of a paragraph whose
// first run has the size size: the smallest size of its runs and of its
// breaks. The layout makes each line at least as high as the line of the
// font size of the element. PowerPoint makes a line as high as the largest
// run on it, or as high as its break when it has no text. So a line of 24
// points after a run of 44 points is not 44 points high (page 1 of
// poi/ppt/bug61881.ppt).
func strutSize(p *Paragraph, size, scale float64) float64 {
	if paragraphEmpty(p) {
		return size
	}
	for _, r := range p.Runs {
		if r.Break || r.Text != "" {
			size = min(size, scaledSize(r.Style.Size.Or(defaultSize), scale))
		}
	}
	return size
}

// defaultTab is the distance between two default tab stops, one inch, the
// default of a:pPr defTabSz (ECMA-376 Part 1, 21.1.2.2.7) and of the
// defaultTabSize of a .ppt file.
const defaultTab = 72.0

// tabAligns maps the alignments of the tab stops to the keywords of
// -ivy-tab-stops.
var tabAligns = map[string]string{"l": "left", "ctr": "center", "r": "right", "dec": "decimal"}

// writeTabs writes the tab stops of a paragraph with the style s: its
// custom stops, then the default stops, every inch from the left of the
// box unless defTabSz says otherwise, as PowerPoint places them. The left
// margin of a paragraph with a hanging indent is a stop too, so that a tab
// at the start of a line without a bullet goes to the text of the lines
// with bullets (page 20 of
// poi/ppt/62d2ecd89aeb715b07072d4f8a8734f4dbeb5c10.ppt). Each tab is a
// box of its own, so a tab at the end of a line does not take the word
// before it to the next line, and a tab that passes the end of the line
// goes to the next one (page 28 of poi/ppt/bug61881.ppt).
func writeTabs(sb *strings.Builder, s *ParaStyle) {
	tab := s.DefTab.Or(defaultTab)
	if !(tab > 0) {
		tab = defaultTab
	}
	fmt.Fprintf(sb, "tab-size:%spt;-ivy-tab-stops:", num(tab))
	n := 0
	stop := func(pos float64, align string) {
		if n > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(sb, "%spt %s", num(pos), align)
		n++
	}
	hanging := s.MarL.Or(0) > 0 && s.Indent.Or(0) < 0
	for _, t := range s.Tabs.V {
		if t.Pos < 0 {
			continue
		}
		align, ok := tabAligns[t.Align]
		if !ok {
			align = "left"
		}
		stop(t.Pos, align)
		if t.Pos == s.MarL.V {
			hanging = false
		}
	}
	if hanging {
		stop(s.MarL.V, "left")
	}
	if n == 0 {
		sb.WriteString("auto")
	}
	sb.WriteByte(';')
}

// writeBreak writes a break with the style s that ends an empty line, in
// an element span, so that the line is as high as its size.
func writeBreak(sb *strings.Builder, s *RunStyle, theme *Theme, scale float64) {
	sb.WriteString(`<span style="`)
	writeRunStyle(sb, s, theme, scale)
	sb.WriteString(`"><br></span>`)
}

// lineFactor returns the height of a line of single spacing of the body,
// for a size of 1.
func (tb *TextBody) lineFactor() float64 {
	if tb.FontLines {
		return fontLineFactor
	}
	return lineFactor
}

// paraLineFactor returns the height of a line of single spacing of the
// paragraph of the style s, for a size of 1: its LineFactor, or the line
// of the body.
func (tb *TextBody) paraLineFactor(s *ParaStyle) float64 {
	if f := s.LineFactor; f.OK && f.V > 0 {
		return f.V
	}
	return tb.lineFactor()
}

// lineHeights returns the height of the lines of the text body in points,
// with a line for each paragraph and for each break, and the spaces
// between the paragraphs. A line that wraps does not count. A line of
// single spacing is lineFactor times the size of its text.
func (tb *TextBody) lineHeights() float64 {
	scale := tb.Body.FontScale.Or(1)
	total := 0.0
	for i := range tb.Paragraphs {
		p := &tb.Paragraphs[i]
		size := 0.0
		lines := 1
		for _, r := range p.Runs {
			switch {
			case r.Break:
				lines++
			case r.Text != "":
				size = max(size, r.Style.Size.Or(defaultSize))
			}
		}
		if size == 0 {
			// an empty paragraph takes the size of its end
			size = p.End.Size.Or(defaultSize)
		}
		size = scaledSize(size, scale)
		line := size * tb.paraLineFactor(&p.Style)
		if ls := p.Style.LineSpacing; ls.OK && ls.V.Points {
			line = ls.V.Pt
		} else if ls.OK {
			line *= ls.V.Pct
		}
		total += float64(lines) * line
		if v, ok := spacing(p.Style.SpaceBefore, size); ok && i > 0 {
			total += v
		}
		if v, ok := spacing(p.Style.SpaceAfter, size); ok && i < len(tb.Paragraphs)-1 {
			total += v
		}
	}
	return total
}

// spacing returns the space before or after a paragraph in points. A
// percentage is of a line of single spacing, 1.2 times the size of the
// text, as PowerPoint draws it: a space of 20 percent before a paragraph of
// 32 points is 7.68 points. LibreOffice takes the percentage of the size.
func spacing(o Opt[Spacing], size float64) (float64, bool) {
	if !o.OK {
		return 0, false
	}
	if o.V.Points {
		return o.V.Pt, true
	}
	return o.V.Pct * size * lineFactor, true
}

// writeBullet writes the bullet of a paragraph, in a box as wide as the
// hanging indent. tight is TextBody.TightBullets, and fonts is
// TextBody.Fonts.
func writeBullet(sb *strings.Builder, p *Paragraph, first *RunStyle, theme *Theme, scale float64, tight bool, fonts *svg.FontDatabase) {
	s := &p.Style
	if !s.Bullet.OK {
		return
	}
	b := s.Bullet.V
	var text string
	font, generic := first.Latin.Or(""), first.Generic.Or("")
	switch b.Kind {
	case BulletChar:
		var mapped bool
		text, mapped = bulletChar(b.Char, s.BulletFont.Or(""))
		if !mapped && s.BulletFont.Or("") != "" {
			font, generic = s.BulletFont.V, ""
		}
	case BulletNumber:
		text = numberText(b.Scheme, p.Number)
	case BulletPicture:
		text = "•"
	default:
		return
	}
	size := scaledSize(first.Size.Or(defaultSize), scale)
	if bs := s.BulletSize.V; s.BulletSize.OK && bs != nil {
		if bs.Points {
			size = scaledSize(bs.Pt, scale)
		} else {
			size *= bs.Pct
		}
	}
	color := first.Paint.Or(Solid(Black)).Mean()
	if first.Link.Or(false) {
		// the bullet of a paragraph that starts with a hyperlink keeps the
		// color of the text of the paragraph
		color = s.Run.Paint.Or(Solid(Black)).Mean()
	}
	if bc := s.BulletColor.V; s.BulletColor.OK && bc != nil {
		color = *bc
	}
	width := max(-s.Indent.Or(0), 0)
	// the text starts at the hanging indent, or right after a bullet that
	// is wider, as PowerPoint draws "10." on page 22 of custom-geometry.ppt.
	// Without a hanging indent, PowerPoint puts the text right after the
	// bullet ("•Latency" on page 27 of poi/ppt/bug61881.ppt, and page 3 of
	// poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx), with
	// TightBullets. Else a space keeps the text from the bullet.
	space := ""
	if width == 0 && !tight {
		space = " "
	}
	if b.Kind == BulletPicture && len(b.Picture) > 0 {
		// the picture stands on the baseline, as PowerPoint draws it. The
		// layout finds the type of the picture from its bytes.
		fmt.Fprintf(sb, `<span class="b" style="min-width:%spt;font-size:%spt"><img src="data:application/octet-stream;base64,%s" style="height:%spt">%s</span>`,
			num(width), num(size), base64.StdEncoding.EncodeToString(b.Picture), num(size*pictureBullet), space)
		return
	}
	if family, r, ok := symbolGlyph(b, s.BulletFont.Or(""), fonts); ok {
		// the glyph of the symbol font takes its own advance
		fmt.Fprintf(sb, `<span class="b" style="min-width:%spt;font-size:%spt;font-family:%s;color:%s">%s%s</span>`,
			num(width), num(size), cssString(family), color.CSS(), html.EscapeString(string(r)), space)
		return
	}
	glyph := html.EscapeString(text)
	if adv, ok := bulletAdvance(b, s.BulletFont.Or("")); ok {
		// The character of a symbol font draws with the font of the text,
		// but it keeps the advance of the symbol font, as PowerPoint draws
		// the bullet "u" of Wingdings of poi/ppt/54332a.ppt
		inner := ""
		if b.Advance == 0 && wingdingsDisc(b.Char, s.BulletFont.Or("")) {
			// The disc "l" of Wingdings is 0.58 em wide, and ● of Arial
			// 0.43 em, so the disc draws larger, as PowerPoint draws it
			// on page 6 of poi/pptx/45541-header.pptx. A line height of 0
			// keeps the larger size out of the line.
			inner = fmt.Sprintf(";font-family:Arial;font-size:%spt;line-height:0", num(size*wingdingsDiscInk/arialDiscInk))
		}
		glyph = fmt.Sprintf(`<span style="display:inline-block;min-width:%spt%s">%s</span>`, num(math.Round(adv*size*1000)/1000), inner, glyph)
	}
	fmt.Fprintf(sb, `<span class="b" style="min-width:%spt;font-size:%spt;font-family:%s;color:%s">%s%s</span>`,
		num(width), num(size), fontFamily(font, generic, theme), color.CSS(), glyph, space)
}

// wingdingsDiscInk and arialDiscInk are the widths of the ink in ems of the
// disc "l" of Wingdings, from the images of PowerPoint, and of ● (U+25CF)
// of Arial, which Liberation Sans has too.
const (
	wingdingsDiscInk = 0.58
	arialDiscInk     = 0.43
)

// wingdingsDisc says whether the character char of the font is the disc
// "l" of Wingdings.
func wingdingsDisc(char, font string) bool {
	r, _ := utf8.DecodeRuneInString(char)
	if r >= 0xf000 && r <= 0xf0ff {
		r -= 0xf000
	}
	return r == 0x6c && strings.EqualFold(font, "wingdings")
}

// wingdingsAdvances holds the advances of the characters of Wingdings that
// bullets use, in ems, by their codes. They come from the table hmtx of
// wingding.ttf of Windows.
var wingdingsAdvances = map[rune]float64{
	0x2d: 1.1714, 0x6c: 0.7466, 0x6e: 0.7466, 0x6f: 0.8911, 0x70: 0.8911,
	0x71: 0.8911, 0x74: 0.7466, 0x75: 0.9863, 0x76: 0.8911, 0x77: 0.5776,
	0x9f: 0.4575, 0xa1: 0.8911, 0xa2: 0.8911, 0xa7: 0.4575, 0xa8: 0.8911,
	0xd8: 0.7944, 0xe0: 0.9795, 0xe8: 1.0674, 0xf0: 0.8911, 0xfb: 0.6353,
	0xfc: 0.7856,
}

// SymbolAdvance returns the advance in ems of the character of the code
// r of the symbol font, from 0x20 to 0xFF, when the package knows it: the
// characters of Wingdings of wingdingsAdvances, the bullet of Symbol (0xB7,
// 0.46 em) and the triangle of Wingdings 3 (0x7D, 0.53 em, from the PDF
// files of Office).
func SymbolAdvance(font string, r rune) (float64, bool) {
	switch strings.ToLower(font) {
	case "wingdings":
		a, ok := wingdingsAdvances[r]
		return a, ok
	case "symbol":
		return 0.46, r == 0xb7
	case "wingdings 3":
		return 0.53, r == 0x7d
	}
	return 0, false
}

// symbolGlyph returns the symbol font of the bullet b and the character of
// the private area from U+F020 to U+F0FF that draws its glyph, and true,
// when db has that font and the font draws the character. A symbol font
// maps its codes to that area. font is ParaStyle.BulletFont. A character
// of Unicode in a symbol font takes the code of symbolCode, as PowerPoint
// draws the mailbox 0x2D of Wingdings for U+272D.
func symbolGlyph(b Bullet, font string, db *svg.FontDatabase) (string, rune, bool) {
	if b.Kind != BulletChar || db == nil {
		return "", 0, false
	}
	code := b.SymbolCode
	if b.SymbolFont != "" {
		font = b.SymbolFont
	} else {
		r, _ := utf8.DecodeRuneInString(b.Char)
		if r == utf8.RuneError || !symbolFont(font) && (r < 0xf000 || r > 0xf0ff) {
			return "", 0, false
		}
		if r >= 0xf000 && r <= 0xf0ff {
			r -= 0xf000
		}
		code = symbolCode(r)
	}
	if font == "" || code < 0x20 || code > 0xff {
		return "", 0, false
	}
	id, ok := fontdb.Find(db, font, 400, false)
	if !ok || !fontdb.Draws(db, id, 0xf000+code) {
		return "", 0, false
	}
	return font, 0xf000 + code, true
}

// symbolFont reports whether font is a symbol font of Windows or of the
// Mac whose characters bullets use.
func symbolFont(font string) bool {
	switch strings.ToLower(font) {
	case "wingdings", "wingdings 2", "wingdings 3", "symbol", "webdings", "monotype sorts", "zapfdingbats":
		return true
	}
	return false
}

// bulletAdvance returns the advance in ems of the bullet b in the symbol
// font, when the bullet draws with the font of the text: Bullet.Advance,
// or SymbolAdvance of a character of a symbol font.
func bulletAdvance(b Bullet, font string) (float64, bool) {
	if b.Kind != BulletChar {
		return 0, false
	}
	if b.Advance > 0 {
		return b.Advance, true
	}
	r, _ := utf8.DecodeRuneInString(b.Char)
	if r >= 0xf000 && r <= 0xf0ff {
		r -= 0xf000
	}
	return SymbolAdvance(font, r)
}

// writeRunStyle writes the declarations of CSS of the style of a run.
func writeRunStyle(sb *strings.Builder, s *RunStyle, theme *Theme, scale float64) {
	size := scaledSize(s.Size.Or(defaultSize), scale)
	kern := s.Kern.Or(0) > 0 && size >= s.Kern.Or(0)
	if b := s.Baseline.Or(0); b != 0 {
		// PowerPoint moves a superscript or a subscript off the baseline
		// and does not make its line higher (page 20 of
		// poi/ppt/bug58733-671884.ppt). A relative position moves the run
		// without the layout of the line, and a line height of 0 keeps its
		// size out of the line.
		fmt.Fprintf(sb, "position:relative;top:%spt;line-height:0;", num(-b*size))
		size *= 2.0 / 3
	}
	fmt.Fprintf(sb, "font-size:%spt;", num(size))
	if kern {
		sb.WriteString("font-kerning:normal;")
	}
	font := s.Latin.Or("")
	if font == "" || strings.HasPrefix(font, "+") && theme == nil {
		font = s.EastAsian.Or(font)
	}
	family := fontFamily(font, s.Generic.Or(""), theme)
	if ea := s.EastAsian.Or(""); ea != "" {
		// An East Asian font, such as MS Mincho, draws the East Asian
		// characters that the Latin font does not draw.
		latin := ThemeFont(font, theme)
		ea = ThemeFontLang(ea, theme, s.Lang.Or(""))
		if _, _, ok := fontdb.ClassifyName(ea); ok && ea != latin {
			family = cssString(ea) + ", sans-serif"
			if latin != "" {
				family = cssString(latin) + ", " + family
			}
		}
	}
	fmt.Fprintf(sb, "font-family:%s;", family)
	if s.Bold.Or(false) {
		sb.WriteString("font-weight:bold;")
	}
	if s.Italic.Or(false) {
		sb.WriteString("font-style:italic;")
	}
	var deco []string
	if s.Underline.Or(false) {
		deco = append(deco, "underline")
	}
	if s.Strike.Or(false) {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		sb.WriteString("text-decoration:" + strings.Join(deco, " ") + ";")
	}
	if s.Caps.Or("none") == "small" {
		sb.WriteString("font-variant:small-caps;")
	}
	if v := s.Spacing.Or(0); v != 0 {
		fmt.Fprintf(sb, "letter-spacing:%spt;", num(v))
	}

	paint := s.Paint.Or(Solid(Black))
	color := paint.Mean()
	if paint.Kind == PaintNone {
		color = RGBA{}
	}
	sb.WriteString("color:" + color.CSS() + ";")
	if v, ok := textGradient(paint); ok {
		sb.WriteString(v)
	}
	if v, ok := textStroke(s, scale); ok {
		sb.WriteString(v)
	}
	if v, ok := textShadow(s); ok {
		sb.WriteString(v)
	}
	if h := s.Highlight; h.OK {
		sb.WriteString("background-color:" + h.V.CSS() + ";")
	}
}

// textGradient returns the declaration of -ivy-text-gradient of a run whose
// paint is a linear gradient or a gradient along a path, and true.
// PowerPoint 2024 stretches the gradient over the text of each line:
// across the advances of the text of the line, and over the height of the
// line. A gradient of the path "circle" is a circle around its focus that
// reaches the farthest corner of that box. Along the diagonal from the
// focus, it gives the colors of the circles that PowerPoint draws from the
// focus to the circle through the corners. A gradient of the path "rect"
// or "shape" is the mesh of the path "rect" over that box, the
// -ivy-rect-gradient of the layout: PowerPoint draws both paths so for
// text (the decks gtr-*.pptx of round 32 of the review). It returns false
// for another paint, which draws its mean color, and for a gradient of
// those paths with a stop that is not opaque.
func textGradient(pt Paint) (string, bool) {
	g := pt.Gradient
	if pt.Kind != PaintGradient || len(g.Stops) < 2 {
		return "", false
	}
	var sb strings.Builder
	switch g.Path {
	case "":
		sb.WriteString("-ivy-text-gradient:linear-gradient(")
		sb.WriteString(gradientDirection(g.Angle, g.Scaled))
	case "circle":
		fx, fy := focusPoint(g.Focus.L, g.Focus.R), focusPoint(g.Focus.T, g.Focus.B)
		fmt.Fprintf(&sb, "-ivy-text-gradient:radial-gradient(circle farthest-corner at %s%% %s%%", num(100*unit(fx)), num(100*unit(fy)))
	case "rect", "shape":
		for _, s := range g.Stops {
			if s.Color.A < 1 {
				return "", false
			}
		}
		// a rectangle whose sides cross, such as l 5% r 120%, is the
		// point at its left or top inset, as Gradient.shader draws it
		f := g.Focus
		l, t := unit(f.L), unit(f.T)
		r, b := max(l, 1-unit(f.R)), max(t, 1-unit(f.B))
		fmt.Fprintf(&sb, "-ivy-text-gradient:-ivy-rect-gradient(%s%% %s%% %s%% %s%%", num(100*l), num(100*t), num(100*r), num(100*b))
	default:
		return "", false
	}
	for _, s := range g.Stops {
		sb.WriteString("," + s.Color.CSS() + " " + num(100*unit(s.Pos)) + "%")
	}
	sb.WriteString(");")
	return sb.String(), true
}

// gradientDirection returns the direction of CSS of a linear gradient at
// the angle of DrawingML, in degrees clockwise from the x axis. A diagonal
// of a scaled gradient goes from corner to corner of the box, as a corner
// keyword of CSS does.
func gradientDirection(angle float64, scaled bool) string {
	a := math.Mod(angle, 360)
	if a < 0 {
		a += 360
	}
	if scaled {
		switch a {
		case 45:
			return "to bottom right"
		case 135:
			return "to bottom left"
		case 225:
			return "to top left"
		case 315:
			return "to top right"
		}
	}
	return num(a+90) + "deg"
}

// thinTextStroke is the width in points of the stroke of a text whose line
// has the width 0, the thinnest line.
const thinTextStroke = 0.25

// textStroke returns the declaration of -ivy-text-stroke of the line of the
// glyphs of a run, a:ln of its properties, and true. PowerPoint draws the
// line over the fill of the glyphs, centered on their outlines, in the
// color of its paint, and the mean color of a gradient stands for it here.
// It returns false for a run without a line, or with a line of a:noFill,
// which is the line of a:ln without a paint (D82).
func textStroke(s *RunStyle, scale float64) (string, bool) {
	line := s.Outline.V
	if !s.Outline.OK || !line.Paint.Visible() {
		return "", false
	}
	c := line.Paint.Mean()
	if c.A == 0 {
		return "", false
	}
	width := line.Width
	if width <= 0 {
		width = thinTextStroke
	}
	if scale > 0 && scale < 1 {
		width *= scale
	}
	return "-ivy-text-stroke:" + num(width) + "pt " + c.CSS() + ";", true
}

// maxShadowScale is the largest difference from 1 of the scale of the
// shadow of a text that the shadow of CSS stands for without
// -ivy-shadow-transform.
const maxShadowScale = 0.05

// maxShadowSkew is the largest skew of the shadow of a text, in degrees. A
// shadow of a larger skew is left out.
const maxShadowSkew = 89

// shadowAligns maps the alignments of a:outerShdw onto the points of the
// box of -ivy-shadow-transform.
var shadowAligns = map[string]string{
	"tl": "left top", "t": "center top", "tr": "right top",
	"l": "left center", "ctr": "center center", "r": "right center",
	"bl": "left bottom", "b": "center bottom", "br": "right bottom",
}

// textShadow returns the declarations of text-shadow of the outer shadow
// of the glyphs of a run, a:outerShdw of its properties, and true.
// PowerPoint draws the shadow under the glyphs, moved and blurred as the
// shadow of a shape. A shadow of perspective, which is skewed or scaled,
// takes -ivy-shadow-transform: PowerPoint skews and scales it about the
// point of its alignment in the box of each line of the text (page 1 of
// libreoffice/pptx/tdf114848.pptx). It returns false for a run without a
// shadow, and for the shadow of a text without a fill, which is the
// shadow of the line of the glyphs only (page 28 of
// poi/pptx/keyframes.pptx).
func textShadow(s *RunStyle) (string, bool) {
	sh := s.Shadow.V
	if !s.Shadow.OK || !s.Paint.Or(Solid(Black)).Visible() || sh.Color.A == 0 ||
		!(math.Abs(sh.KX) <= maxShadowSkew) || !(math.Abs(sh.KY) <= maxShadowSkew) {
		return "", false
	}
	// the offset in thousandths of a point, without the error of the
	// sine and the cosine of its direction
	pt := func(v float64) string { return num(math.Round(v*1000)/1000) + "pt " }
	out := "text-shadow:" + pt(sh.DX) + pt(sh.DY) + pt(sh.Blur) + sh.Color.CSS() + ";"
	if sh.KX != 0 || sh.KY != 0 || math.Abs(sh.SX-1) > maxShadowScale || math.Abs(sh.SY-1) > maxShadowScale {
		align, ok := shadowAligns[sh.Align]
		if !ok {
			align = shadowAligns["b"]
		}
		out += "-ivy-shadow-transform:" + num(sh.SX) + " " + num(sh.SY) + " " +
			num(sh.KX) + "deg " + num(sh.KY) + "deg " + align + ";"
	}
	return out, true
}

// escapeText escapes the text of a run for HTML, with the capitals of its
// style.
func escapeText(text string, s *RunStyle) string {
	if s.Caps.Or("none") == "all" {
		text = strings.ToUpper(text)
	}
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\v':
			return '\n'
		case r == utf8.RuneError, r < 0x20 && r != '\t' && r != '\n':
			return -1
		}
		return r
	}, text)
	text = html.EscapeString(text)
	return strings.ReplaceAll(text, "\n", "<br>")
}

// fontFamily returns the value of font-family for a typeface, with the
// typefaces of the theme resolved, such as "+mn-lt", and a generic family
// after it: generic when it is serif or monospace, and sans-serif
// otherwise.
func fontFamily(face, generic string, theme *Theme) string {
	switch generic {
	case "serif", "monospace":
	default:
		generic = "sans-serif"
	}
	face = ThemeFont(face, theme)
	if face == "" {
		return "sans-serif"
	}
	return cssString(face) + ", " + generic
}

// ThemeFont returns the typeface that face names: the face itself, or for
// a typeface of the theme such as "+mj-lt" or "+mn-ea", the font of the
// theme. An empty face is the minor Latin font of the theme.
func ThemeFont(face string, theme *Theme) string {
	return ThemeFontLang(face, theme, "")
}

// ThemeFontLang returns the typeface that face names, as ThemeFont does,
// for a run of the language lang. An East Asian font of the theme, such as
// "+mn-ea", takes the font of the script of lang when the theme gives no
// a:ea font (Fonts.EastAsianFor).
func ThemeFontLang(face string, theme *Theme, lang string) string {
	if face != "" && !strings.HasPrefix(face, "+") {
		return face
	}
	if theme == nil {
		return ""
	}
	fonts := theme.Minor
	if strings.HasPrefix(face, "+mj") {
		fonts = theme.Major
	}
	switch {
	case strings.HasSuffix(face, "-ea"):
		if ea := fonts.EastAsianFor(lang); ea != "" {
			return ea
		}
	case strings.HasSuffix(face, "-cs"):
		if fonts.ComplexScript != "" {
			return fonts.ComplexScript
		}
	}
	return fonts.Latin
}

// cssString returns s as a string of CSS, in double quotes.
func cssString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\%x ", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return html.EscapeString(b.String())
}

// num formats a number for CSS.
func num(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// symbolBullets maps the characters of the symbol fonts of Windows that
// bullets use to Unicode, by the code of the character in the font.
var symbolBullets = map[rune]string{
	0x6c: "●", 0x6e: "■", 0x71: "❑", 0x75: "◆", 0x76: "❖", 0x77: "⬥",
	0xa7: "▪", 0xa8: "◻", 0xb7: "•", 0xd8: "➢", 0xe0: "➢", 0xe8: "➔",
	0xf0: "⇨", 0xfc: "✔", 0xfb: "✘", 0x2d: "–", 0x6f: "□", 0x70: "◼",
	0x9f: "•", 0xa1: "○", 0xa2: "◉",
}

// bulletChar returns the character of a bullet in Unicode. A character of
// a symbol font, such as Wingdings, becomes the character of Unicode that
// looks the same, and the bullet then draws with the font of the text: it
// returns true for it.
func bulletChar(char, font string) (string, bool) {
	r, _ := utf8.DecodeRuneInString(char)
	if r == utf8.RuneError {
		return "•", true
	}
	symbol := symbolFont(font)
	if r >= 0xf000 && r <= 0xf0ff {
		r -= 0xf000
		symbol = true
	}
	if !symbol {
		return string(r), false
	}
	r = symbolCode(r)
	if strings.EqualFold(font, "wingdings") {
		if s, ok := wingdingsBullets[r]; ok {
			return s, true
		}
	}
	if strings.EqualFold(font, "wingdings 3") {
		if s, ok := wingdings3Bullets[r]; ok {
			return s, true
		}
	}
	if f := strings.ToLower(font); f == "monotype sorts" || f == "zapfdingbats" {
		if d, ok := dingbat(r); ok {
			return string(d), true
		}
	}
	if s, ok := symbolBullets[r]; ok {
		return s, true
	}
	return "•", true
}

// dingbatsLow holds the characters of Unicode of the codes 0x6C to 0x7E of
// the font ZapfDingbats, and of Monotype Sorts, which has the same
// characters. The other codes from 0x21 are U+2700 plus the code less
// 0x20, except those of dingbatsOther.
var dingbatsLow = [...]rune{
	'●', '❍', '■', '❏', '❐', '❑', '❒', '▲', '▼', '◆', '❖', '◗', '❘', '❙', '❚', '❛', '❜', '❝', '❞',
}

// dingbatsOther holds the codes from 0x21 to 0x6B of ZapfDingbats whose
// characters are not in the block Dingbats of Unicode.
var dingbatsOther = map[rune]rune{0x25: '☎', 0x2A: '☛', 0x2B: '☞', 0x48: '★'}

// dingbat returns the character of Unicode of the code r of the font
// ZapfDingbats or Monotype Sorts, as the Dingbats block of Unicode orders
// them: 0xE4 is "➤" (page 3 of
// poi/ppt/6afff8111a22b118d1ed4eba5007c153de0b0ad7.ppt).
func dingbat(r rune) (rune, bool) {
	switch {
	case r >= 0x21 && r < 0x6C:
		if d, ok := dingbatsOther[r]; ok {
			return d, true
		}
		return 0x2700 + r - 0x20, true
	case r >= 0x6C && r <= 0x7E:
		return dingbatsLow[r-0x6C], true
	case r >= 0xA1 && r <= 0xA7:
		return 0x2761 + r - 0xA1, true
	case r >= 0xA8 && r <= 0xAB:
		return []rune{'♣', '♦', '♥', '♠'}[r-0xA8], true
	case r >= 0xAC && r <= 0xB5:
		return 0x2460 + r - 0xAC, true
	case r >= 0xB6 && r <= 0xD4:
		return 0x2776 + r - 0xB6, true
	case r == 0xD5:
		return '→', true
	case r == 0xD6:
		return '↔', true
	case r == 0xD7:
		return '↕', true
	case r >= 0xD8 && r <= 0xEF, r >= 0xF1 && r <= 0xFE:
		return 0x2798 + r - 0xD8, true
	}
	return 0, false
}

// cp1252 maps the characters of the codes 0x80 to 0x9F of Windows-1252 to
// their codes.
var cp1252 = map[rune]rune{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88,
	'‰': 0x89, 'Š': 0x8a, '‹': 0x8b, 'Œ': 0x8c, 'Ž': 0x8e, '‘': 0x91, '’': 0x92, '“': 0x93,
	'”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9a, '›': 0x9b,
	'œ': 0x9c, 'ž': 0x9e, 'Ÿ': 0x9f,
}

// symbolCode returns the code in a symbol font of the character r of a
// bullet above 0xFF. PowerPoint draws a character of Windows-1252 with its
// code: U+2013 of Wingdings is its code 0x96 and U+0160 its code 0x8A, the
// circled 10. It draws another character with its low byte: U+272D of
// Wingdings is the mailbox 0x2D on the slide of poi/pptx/pptx2svg.pptx.
// PowerPoint draws a missing glyph in place of the mailbox when the text
// names its font, such as Verdana, as the test file of round 29 of the
// review shows, and ivy draws the bullet of the code in both cases.
func symbolCode(r rune) rune {
	if r <= 0xff {
		return r
	}
	if c, ok := cp1252[r]; ok {
		return c
	}
	return r & 0xff
}

// wingdingsBullets maps the characters of Wingdings that symbolBullets
// does not hold, or holds for another symbol font, to Unicode, as the
// mapping of Wingdings of Unicode 7.0 gives them. The mailboxes 0x2C to
// 0x2F, and the other pictures that only the fonts of color emoji hold,
// draw the round bullet: an emoji draws large and in its own colors, and
// not in the color of the bullet (poi/pptx/pptx2svg.pptx).
var wingdingsBullets = map[rune]string{
	0x22: "✂", 0x23: "✁", 0x29: "✆", 0x2c: "•", 0x2d: "•", 0x2e: "•", 0x2f: "•",
	0x80: "⓪", 0x81: "①", 0x82: "②", 0x83: "③", 0x84: "④", 0x85: "⑤", 0x86: "⑥", 0x87: "⑦",
	0x88: "⑧", 0x89: "⑨", 0x8a: "⑩",
}

// wingdings3Bullets maps the characters of Wingdings 3 that bullets use,
// whose codes mean other characters in Wingdings, to Unicode: the
// triangle that points to the right of the themes of Office.
var wingdings3Bullets = map[rune]string{
	0x7d: "►",
}

// numberText returns the text of the number n of an automatic bullet with
// the scheme, such as "3." for arabicPeriod or "(c)" for alphaLcParenBoth.
func numberText(scheme string, n int) string {
	var digits, rest string
	switch {
	case strings.HasPrefix(scheme, "alphaLc"):
		digits, rest = alpha(n, 'a'), scheme[len("alphaLc"):]
	case strings.HasPrefix(scheme, "alphaUc"):
		digits, rest = alpha(n, 'A'), scheme[len("alphaUc"):]
	case strings.HasPrefix(scheme, "romanLc"):
		digits, rest = strings.ToLower(roman(n)), scheme[len("romanLc"):]
	case strings.HasPrefix(scheme, "romanUc"):
		digits, rest = roman(n), scheme[len("romanUc"):]
	case strings.HasPrefix(scheme, "arabic"):
		digits, rest = strconv.Itoa(n), scheme[len("arabic"):]
	default:
		digits = strconv.Itoa(n)
		rest = "Period"
	}
	switch rest {
	case "ParenR":
		return digits + ")"
	case "ParenBoth":
		return "(" + digits + ")"
	case "Plain", "DbPlain":
		return digits
	case "Minus":
		return "- " + digits + " -"
	}
	return digits + "."
}

// alpha returns n in letters, as a, b, ..., z, aa, bb.
func alpha(n int, first rune) string {
	if n < 1 {
		return string(first)
	}
	n--
	return strings.Repeat(string(first+rune(n%26)), min(n/26+1, 32))
}

// roman returns n in Roman numerals.
func roman(n int) string {
	if n < 1 || n >= 4000 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, d := range [...]struct {
		v int
		s string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for n >= d.v {
			b.WriteString(d.s)
			n -= d.v
		}
	}
	return b.String()
}
