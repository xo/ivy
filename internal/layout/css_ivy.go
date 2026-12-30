// This file is not a port. It holds the properties that ivy adds to the
// layout, for the formats of the word processors. Upstream does not have
// them, and a style sheet names each one with the prefix -ivy-:
//
//   - -ivy-tab-stops places the tabs of a text at the tab stops of a
//     paragraph, see layout_tabs.go.
//   - -ivy-tab-wrap gives no width to a tab at the start of a line that
//     the width wrapped, at a tab stop at the start of the line, as
//     PowerPoint places it, see placeTab.
//   - -ivy-first-line-spaces gives the spaces at the end of the first
//     line of a block their width, as PowerPoint sets the first line of a
//     paragraph from right to left with a bullet, see keepFirstLineSpaces.
//   - -ivy-margin-box-fit grows the margins of a page to hold its margin
//     boxes, see layout_page_fit.go.
//   - -ivy-static-top places an absolutely positioned box of a line from
//     the top of its block container on the page.
//   - -ivy-text-autospace adds a space between ideographs and Latin
//     letters or digits, see text_autospace.go.
//   - -ivy-page-overflow lets the last line of a page, when it has no
//     text, pass the bottom of the page by up to its descent, see
//     lineboxLayout (D52). With 'baseline', any last line can pass the
//     bottom of the page when its baseline is on the page.
//   - -ivy-line-numbers draws the numbers of the lines of a section in
//     the margin, see numberLines (D56).
//   - -ivy-line-multiple puts the line gap of a single line above the
//     text of a line, and the extra space of a multiple line spacing below
//     it, see leadingShift. With 'last', the last line of a page and of
//     each part of a table cell has no extra space, see lastLineSpace
//     (D56).
//   - -ivy-page-top-space leaves out the space before the first block of
//     a page, of a column or of the part of a split table cell after a
//     break that is not forced, see layoutContext.discardsSpaceBefore. A
//     length gives the space at the top of the part of a cell, see
//     layoutContext.spaceBeforeKept. The keywords 'page-columns' and
//     'always' give the rules of LibreOffice, see pageTopModeOf (D56).
//     The keyword 'browser' keeps the space, and moves the first line or
//     block image of a page that does not fit below it to the next page,
//     as Chromium does, see layoutContext.pushPageStart.
//   - -ivy-float-position places a float of the flow of the page at a
//     vertical position from the top of the page, of the page area, of the
//     line of its anchor or of its block, see layout_page_float.go (D60).
//   - -ivy-float-overlap moves such a float down below the floats of the
//     page that it covers, see layout_page_float.go (D60).
//   - -ivy-float-page puts such a float on the page of a number, see
//     layout_page_float.go (D60).
//   - -ivy-float-follow moves such a float to the next page with its
//     anchor when it pushes its anchor there, as LibreOffice moves a
//     frame, see layout_page_float.go (D88).
//   - -ivy-float-scope puts such a float of a column in the formatting
//     context of the page, so that the text of every column wraps around
//     it, as a word processor wraps the columns of a section around a
//     frame, see layout_page_float.go (D98).
//   - -ivy-float-break keeps on the page the rows of such a table that fit
//     below its anchor, as Word breaks a floating table, see
//     layout_page_float.go (D102).
//   - -ivy-column-footnotes puts the footnotes of each column of a row of
//     columns at the bottom of the column, as a word processor puts the
//     footnotes of a section with columns, see layout_column_footnote.go
//     (D99).
//   - -ivy-wrap-flow puts the text on both sides of a float, or on one
//     side of it, as a word processor wraps the text around a picture,
//     see layout_wrap_flow.go (D63).
//   - -ivy-wrap-shape gives such a float the polygon that the text wraps
//     around, in place of its border box, as a word processor wraps the
//     text around the wrap polygon of a picture, see layout_wrap_flow.go
//     (D63).
//   - -ivy-stroke-adjust puts the collapsed borders of a table cell on
//     whole pixels, as a spreadsheet draws its grid, see
//     drawCollapsedBorders.
//   - -ivy-line-baseline puts the baseline of a line where PowerPoint
//     puts it, from the Windows metrics of the font, see baselineShift
//     (D71).
//   - -ivy-text-outline draws the outlines of the glyphs of a text in its
//     color, and does not fill them, as Word draws the outline effect of a
//     run, see drawFirstLine.
//   - -ivy-space-shrink lets the spaces of a justified line shrink, so
//     that the line takes more text before it breaks, as Word fits the
//     text of a justified line, see layout_word_rules.go (D77).
//   - -ivy-line-rule gives each line the exact height of the line height
//     of its block, which the runs of the line do not change, as the rule
//     "exact" of Word, see layout_word_rules.go (D77).
//   - -ivy-line-break selects the line breaks of Word, see
//     layout_word_rules.go (D77).
//   - -ivy-break-justify justifies a line that ends in a forced break, as
//     Word justifies a line that ends in a break of text wrapping, see
//     layout_word_rules.go (D77).
//   - -ivy-page-align places the content of a page at the top, in the
//     middle or at the bottom of the page area, or spreads its blocks over
//     the page area, as Word aligns the text of a section vertically, see
//     layout_page_align.go (D82).
//   - -ivy-text-stroke strokes the outlines of the glyphs of a text with a
//     color and a width, over the fill of the glyphs, as PowerPoint and
//     Word draw the line of a run, see drawFirstLine (D82).
//   - -ivy-line-normal gives the normal line height of a font as Chromium
//     gives it, with the line gap of the font, as calibre sets an ebook,
//     see browserExtents. It also hangs all the white space at the end of
//     a wrapped line, as Chromium does, see TextLayout.measureLineWith.
//   - -ivy-font-fallback draws a character that no font of the text draws
//     with a font of the generic family sans-serif, as Chromium does, see
//     fontmap.browserFallback. It also gives the synthetic bold the width
//     of Chromium, see syntheticBoldWidth.
//   - -ivy-orphans-widows breaks a block that cannot satisfy both orphans
//     and widows after the lines that orphans needs, as Chromium does,
//     see widowsBrowser.
//   - -ivy-trailing-height leaves the spaces and the tabs of a line out of
//     the height of the line, as Word sets the line, see trailingExtent.
//   - -ivy-border-top-lines, -ivy-border-right-lines,
//     -ivy-border-bottom-lines and -ivy-border-left-lines give a double
//     border two or three lines of their own widths, and the gaps between
//     them, as Word draws its borders thin-thick and thick-thin, see
//     boxBorderLines (D99).
//   - -ivy-row-split gives each part of a row that a page break splits,
//     after the first part, at least the height of the row, as Word
//     gives a row of a least height, see tableLayout.
//   - -ivy-shadow-transform scales and skews the shadows of text-shadow
//     about a point of the box of the text, as PowerPoint draws a shadow
//     of perspective, see shadowTransform (D99).
//   - -ivy-font-metrics gives a face of a font of the table of the fonts
//     of Windows its usWinAscent and usWinDescent, as Word sets a line of
//     several fonts, see winExtent (D111). It also gives a line of
//     several fonts at a multiple the room of the highest font, see
//     multipleExtent.
//   - -ivy-line-grid gives each line as many lines of a grid as its
//     content needs, as Word sets the lines of a section with a grid of
//     lines, see layout_word_rules.go.
//   - -ivy-advance-grid rounds the advance of each glyph to a multiple of
//     a length, as PowerPoint rounds it to 1/8 pt before it breaks the
//     lines, see TextLayout.gridAdvance (D116).
//   - -ivy-font-charset gives the charset of Windows of the font of the
//     text, which selects the font that Office draws for a font that
//     neither the program nor Windows has, see
//     FontConfiguration.scaledChain (D104).
//   - -ivy-math-size gives a formula of MathML the x-height of the text,
//     as MathJax in calibre scales it, see validateMathSize (D90).
//   - -ivy-segment-break keeps a line feed between two characters of
//     Chinese or Japanese as a space, as calibre does, see
//     validateSegmentBreak (D127).
//   - -ivy-hyphenate-limit-lines limits the number of lines in a row that
//     end in a hyphen, as w:consecutiveHyphenLimit of Word does, see
//     validateHyphenateLimitLines (D112).
//   - -ivy-hyphenate-caps keeps a word of capital letters whole, as
//     w:doNotHyphenateCaps of Word does, see validateHyphenateCaps (D112).
//   - -ivy-text-turn turns the text of a table cell by 90 degrees, as
//     Word and LibreOffice turn the text of a cell with the text direction
//     btLr or tbRl, see layout_turn.go.
//   - -ivy-later-page names the pages that start inside a box, without a
//     page break at the start of the box, as Word gives the margins and
//     the headers of a continuous section to the pages that it starts, see
//     laterPage.
//   - -ivy-later-background-size gives the background of the parts of a
//     split box after its first part another size, as Word draws the
//     separator of the continued notes across the column, see
//     laterStyle.
//   - -ivy-letter-join joins the letters of Arabic across text boxes of
//     different fonts, as Chromium of calibre does, see
//     validateLetterJoin.
//   - -ivy-text-gradient fills the glyphs of a text with a gradient that
//     stretches over the text of each line, as PowerPoint draws a gradient
//     fill of text, see drawFirstLine.
//   - -ivy-break-borders draws at a page break inside the body of a table
//     whose borders collapse only the borders of the cells on each side of
//     the break, as Excel prints a sheet, see breakEdges.
//
// It also adds the keyword -ivy-internal-center of text-align, which
// centers a th as Chromium does, see computeTextAlign.

package layout

import (
	"math"
	"slices"

	"github.com/xo/okage/tinycss2"
)

// ivyPrefix is the prefix of the properties that ivy adds to the layout.
const ivyPrefix = "-ivy-"

// ivyProperties are the properties that ivy adds to the layout, by name in
// kebab case. They are only known with the prefix -ivy-.
var ivyProperties = map[string]bool{
	"tab-stops":      true,
	"tab-wrap":       true,
	"margin-box-fit": true,
	"static-top":     true,
	"text-autospace": true,
	"page-overflow":  true,
	"line-numbers":   true,
	"line-multiple":  true,
	"page-top-space": true,
	"float-position": true,
	"float-overlap":  true,
	"float-page":     true,
	"float-follow":   true,
	"float-scope":    true,
	"float-break":    true,
	"wrap-flow":      true,
	"wrap-shape":     true,
	"stroke-adjust":  true,
	"line-baseline":  true,
	"text-outline":   true,
	"space-shrink":   true,
	"line-rule":      true,
	"line-break":     true,
	"break-justify":  true,
	"page-align":     true,
	"text-stroke":    true,
	"line-normal":    true,
	"font-fallback":  true,
	"orphans-widows": true,

	"first-line-spaces": true,

	"trailing-height":  true,
	"column-footnotes": true,
	"row-split":        true,

	"border-top-lines":    true,
	"border-right-lines":  true,
	"border-bottom-lines": true,
	"border-left-lines":   true,
	"shadow-transform":    true,
	"advance-grid":        true,
	"font-metrics":        true,
	"line-grid":           true,
	"font-charset":        true,
	"math-size":           true,
	"segment-break":       true,

	"hyphenate-limit-lines": true,
	"hyphenate-caps":        true,
	"text-turn":             true,
	"later-page":            true,

	"later-background-size": true,
	"text-gradient":         true,
	"letter-join":           true,
	"break-borders":         true,
}

// validateTextGradient validates -ivy-text-gradient: 'none', or a
// linear-gradient(), a radial-gradient() or an -ivy-rect-gradient() (see
// RectGradient). The layout fills the glyphs of
// a text with the gradient, stretched over the box of the text of each line
// that has the gradient: from the start of its first such text to the end
// of its last, and over the height of the line box. The property is
// inherited.
var validateTextGradient = singleToken(func(token tinycss2.Node, baseURL string) (Value, error) {
	if getKeyword(token) == "none" {
		return Tuple{String("none"), nil}, nil
	}
	if g, ok := parseRectGradient(token); ok {
		return Tuple{String("-ivy-rect-gradient"), g}, nil
	}
	image, err := getImage(token, baseURL)
	if err != nil {
		return nil, err
	}
	if t, ok := image.(Tuple); ok && len(t) == 2 && (isStr(t[0], "linear-gradient") || isStr(t[0], "radial-gradient")) {
		return t, nil
	}
	return nil, nil
})

// computeTextGradient computes -ivy-text-gradient: the lengths of its
// gradient.
func computeTextGradient(style *Style, name string, value Value) Value {
	return computeImage(style, name, value)
}

// validateMarginBoxFit validates -ivy-margin-box-fit: 'none' or 'grow'.
var validateMarginBoxFit = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "grow"
})

// validateStaticTop validates -ivy-static-top: 'auto' or 'block'. With
// 'block', the static position of an absolutely positioned box of a line
// is at the top of the part of the block container of the line on its
// page, as a word processor places a shape from the top of the paragraph
// that anchors it.
var validateStaticTop = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "block"
})

// validatePageOverflow validates -ivy-page-overflow: 'none', 'descent' or
// 'baseline'. With 'descent', the last line of a page can pass the bottom
// of the page by up to its descent when it has no text, as the line of an
// empty paragraph or of a paragraph of spaces, see lineDescent. Word keeps
// such a line on the page (D52). With 'baseline', the last line of a page
// stays on the page when its baseline is on the page, as Publisher sets
// the last line of a frame, see lineBelowBaseline. The property is
// inherited.
var validatePageOverflow = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "descent" || keyword == "baseline"
})

// validateLineNumbers validates -ivy-line-numbers: 'none', or the distance
// of the numbers from the text, the step, the first number and when the
// numbers restart, in this order, such as '18pt 1 1 page'. The distance is
// a length that is not negative. The step and the first number are
// integers from 1. The restart is 'page', 'section' or 'continuous'. Five
// keywords can follow, in any order: the side of the numbers, 'left',
// 'right', 'inner' or 'outer', 'left' by default; 'no-empty', which does
// not count the empty lines; 'reset', which makes the first line of the
// box take the first number, in the section around the box;
// 'object-bottom', which draws the number of a line that holds only
// atomic boxes at the bottom of those boxes; and 'own', which numbers the
// lines of a float, an inline block or an absolutely positioned box apart
// from the other lines. The property is inherited.
func validateLineNumbers(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) < 4 || len(tokens) > 9 {
		return nil, nil
	}
	distance, ok := getLength(tokens[0], false, false).(Dimension)
	if !ok {
		return nil, nil
	}
	var counts [2]Value
	for i, token := range tokens[1:3] {
		n, ok := getNumber(token, false, true).(Dimension)
		if !ok || n.Value < 1 || n.Value > maxLineNumber {
			return nil, nil
		}
		counts[i] = Int(n.Value)
	}
	restart := getKeyword(tokens[3])
	if !in(restart, "page", "section", "continuous") {
		return nil, nil
	}
	side, empty, reset, object, own := "", "", "", "", ""
	for _, token := range tokens[4:] {
		switch k := getKeyword(token); {
		case side == "" && in(k, "left", "right", "inner", "outer"):
			side = k
		case empty == "" && k == "no-empty":
			empty = k
		case reset == "" && k == "reset":
			reset = k
		case object == "" && k == "object-bottom":
			object = k
		case own == "" && k == "own":
			own = k
		default:
			return nil, nil
		}
	}
	if side == "" {
		side = "left"
	}
	return Tuple{distance, counts[0], counts[1], String(restart), String(side), String(empty), String(reset), String(object), String(own)}, nil
}

// computeLineNumbers computes -ivy-line-numbers: the distance in pixels.
func computeLineNumbers(style *Style, name string, value Value) Value {
	t, ok := value.(Tuple)
	if !ok || len(t) != 9 {
		return value
	}
	d, ok := t[0].(Dimension)
	if !ok {
		return value
	}
	return Tuple{Float(toPixels(d, style, name, -1)), t[1], t[2], t[3], t[4], t[5], t[6], t[7], t[8]}
}

// validateLineMultiple validates -ivy-line-multiple: 'none' or a number
// that is not negative, the multiple of a single line that the line height
// of a word processor is. The keywords 'last' and 'center' can follow the
// number, in any order. With 'last', the last line of a page, and the last
// line of each part of a table cell, has no extra space below its text, as
// in LibreOffice. With 'center', half of the line gap of the single line
// goes above the text and half below it, as Word sets a font of East Asia.
// The value is the number, or a tuple of the number and the keywords. The
// property is inherited.
func validateLineMultiple(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) < 1 || len(tokens) > 3 {
		return nil, nil
	}
	n, ok := getNumber(tokens[0], false, false).(Dimension)
	if !ok {
		return nil, nil
	}
	if len(tokens) == 1 {
		return Float(n.Value), nil
	}
	value := Tuple{Float(n.Value)}
	for _, token := range tokens[1:] {
		keyword := getKeyword(token)
		if keyword != "last" && keyword != "center" || slices.Contains(value[1:], Value(String(keyword))) {
			return nil, nil
		}
		value = append(value, String(keyword))
	}
	return value, nil
}

// validateLineBaseline validates -ivy-line-baseline: 'normal', or 'win'
// and an optional number that is above 0, such as 'win 1.1'. With 'win',
// the baseline of a line is at the share of the height of the line that
// the Windows ascent of the font takes of the Windows ascent and descent,
// as in PowerPoint (D71). The number is the multiple of a single line that
// the line is, its spacing in percent over 100, which moves the baseline
// as PowerPoint does, see baselineShift. The property is inherited.
func validateLineBaseline(tokens []tinycss2.Node, _ string) (Value, error) {
	switch getSingleKeyword(tokens) {
	case "normal":
		return String("normal"), nil
	case "win":
		return String("win"), nil
	}
	if len(tokens) != 2 || getKeyword(tokens[0]) != "win" {
		return nil, nil
	}
	n, ok := getNumber(tokens[1], false, false).(Dimension)
	if !ok || !(n.Value > 0) {
		return nil, nil
	}
	return Tuple{String("win"), Float(n.Value)}, nil
}

// validateLineNormal validates -ivy-line-normal: 'auto' or 'browser'.
// With 'browser', the normal line height of a font is the sum of its
// ascent, its descent and its line gap, each rounded to a whole pixel, as
// in Chromium, and half of the line gap goes above the text, and the white
// space at the end of a wrapped line, such as the ideographic spaces
// (U+3000), has no width. With 'auto', the height is the ascent and the
// descent, and only a final space (U+0020) of a wrapped line has no width,
// as in Pango. The property is inherited.
var validateLineNormal = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "browser"
})

// validateFontMetrics validates -ivy-font-metrics: 'auto' or 'win'. With
// 'win', the ascent and the descent of a face that draws a Latin font of
// the table of the fonts of Windows are usWinAscent and usWinDescent of
// that font, as Word gives a line the largest of each of its fonts. The
// property is inherited (D111).
var validateFontMetrics = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "win"
})

// validateFontCharset validates -ivy-font-charset: 'auto' or an integer
// from 0 to 255, the charset of Windows of the font of the text, as a word
// processor or a sheet names it, such as 128 for SHIFTJIS. The charset
// selects the font that Office draws for a font that neither the program
// nor Windows has (ivyfont.OfficeCharsetSubstitute, D104). The property is
// inherited.
func validateFontCharset(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "auto" {
		return String("auto"), nil
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	n, ok := getNumber(tokens[0], false, false).(Dimension)
	if !ok || n.Value != math.Trunc(n.Value) || n.Value < 0 || n.Value > 255 {
		return nil, nil
	}
	return Float(n.Value), nil
}

// validateSegmentBreak validates -ivy-segment-break: 'auto' or 'space'.
// With 'auto', a line feed of white-space normal or nowrap between two
// characters of Chinese or Japanese goes, as CSS Text 3 says (D68). With
// 'space', it is a space like any other line feed, as in Chromium of
// calibre (D127). The property is inherited.
var validateSegmentBreak = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "space"
})

// validateLetterJoin validates -ivy-letter-join: 'font' or 'any'. With
// 'font', the letters of Arabic join across two text boxes only when the
// boxes have the same font, as in Word. With 'any', they join across text
// boxes of different fonts too, as in Chromium of calibre. The property is
// inherited.
var validateLetterJoin = singleKeyword(func(keyword string) bool {
	return keyword == "font" || keyword == "any"
})

// validateFontFallback validates -ivy-font-fallback: 'auto' or 'browser'.
// With 'browser', a character that no font of the text draws takes a font
// of the generic family sans-serif, as Chromium of calibre takes it: a
// Gothic face for an East Asian character, and else the first family of
// the families of Fontconfig for sans-serif that draws it, such as DejaVu
// Sans. With 'browser', a synthetic bold also takes the width of Chromium,
// see syntheticBoldWidth. The property is inherited.
var validateFontFallback = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "browser"
})

// validateOrphansWidowsMode validates -ivy-orphans-widows: 'css' or
// 'browser'. With 'browser', a block whose lines cannot satisfy both
// orphans and widows at a page break keeps the lines that orphans needs
// on the page, and the next page takes the rest, as Chromium breaks a
// paragraph of 3 lines with 2 lines on the page. With 'css', the whole
// block goes to the next page, as in WeasyPrint. The property is
// inherited.
var validateOrphansWidowsMode = singleKeyword(func(keyword string) bool {
	return keyword == "css" || keyword == "browser"
})

// validatePageTopSpace validates -ivy-page-top-space: 'keep', 'browser'
// or 'discard'. With 'browser', the space stays, as with 'keep', and the
// first line or block image of a page goes to the next page when it does
// not fit below the space, as in Chromium.
// With 'discard', a block of the flow of the page that starts a page after
// a break that is not forced has no space before it, as a paragraph of
// Word (D56). So does a block at the top of a column after a break that is
// not forced. A length that is not negative can follow 'discard': a block
// at the top of the part of a split table cell takes that length as its
// space before it, as a paragraph of LibreOffice keeps its own space above
// it there. The keyword 'page-columns' or 'always' can follow 'discard'
// too, before or after the length. With 'page-columns', a block at the top
// of a column loses the space before it only when the page of the column
// starts after a break that is not forced, as in LibreOffice. With
// 'always', the first block of each page and of each column loses it, also
// on the first page and after a forced break, as in LibreOffice when the
// setting AddParaTableSpacingAtStart of a document is false. The value is
// the keyword, or a tuple of 'discard', the length (0 when there is none)
// and 'page-columns', 'always' or an empty string. The property is
// inherited.
func validatePageTopSpace(tokens []tinycss2.Node, _ string) (Value, error) {
	switch keyword := getSingleKeyword(tokens); keyword {
	case "keep", "browser", "discard":
		return String(keyword), nil
	}
	if len(tokens) < 2 || len(tokens) > 3 || getKeyword(tokens[0]) != "discard" {
		return nil, nil
	}
	var length Value
	var columns String
	for _, token := range tokens[1:] {
		if keyword := getKeyword(token); (keyword == "page-columns" || keyword == "always") && columns == "" {
			columns = String(keyword)
			continue
		}
		d, ok := getLength(token, false, false).(Dimension)
		if !ok || length != nil {
			return nil, nil
		}
		length = d
	}
	if length == nil {
		length = Dimension{Value: 0, Unit: "px"}
	}
	return Tuple{String("discard"), length, columns}, nil
}

// computePageTopSpace computes -ivy-page-top-space: the length in pixels.
func computePageTopSpace(style *Style, name string, value Value) Value {
	if t, ok := value.(Tuple); ok && len(t) == 3 {
		if d, ok := t[1].(Dimension); ok {
			return Tuple{t[0], Float(toPixels(d, style, name, -1)), t[2]}
		}
	}
	return value
}

// validateFloatPosition validates -ivy-float-position: 'auto', or 'page'
// or 'margin' and a length, 'top', 'center' or 'bottom', in any order,
// such as 'margin 1in' or 'bottom page', or 'line' or 'block' and a
// length, such as 'line -10pt'. The value is a tuple of the keyword of the
// area and of the length or the keyword of the position. The length can
// be negative. The property is not inherited (D60).
func validateFloatPosition(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "auto" {
		return String("auto"), nil
	}
	if len(tokens) != 2 {
		return nil, nil
	}
	var area, position Value
	for _, token := range tokens {
		switch keyword := getKeyword(token); {
		case in(keyword, "page", "margin", "line", "block"):
			if area != nil {
				return nil, nil
			}
			area = String(keyword)
		case in(keyword, "top", "center", "bottom"):
			if position != nil {
				return nil, nil
			}
			position = String(keyword)
		default:
			length, ok := getLength(token, true, false).(Dimension)
			if !ok || position != nil {
				return nil, nil
			}
			position = length
		}
	}
	if area == nil || position == nil {
		return nil, nil
	}
	if _, ok := position.(String); ok && in(string(area.(String)), "line", "block") {
		return nil, nil
	}
	return Tuple{area, position}, nil
}

// maxFloatPage is the largest number of a page of -ivy-float-page. A
// larger number is this one. The pages after the end of the flow that wait
// for a page float are blank pages, so the bound keeps their number low.
const maxFloatPage = 1000

// validateFloatPage validates -ivy-float-page: 'auto', or an integer of 1
// or more, the number of the page of a page float of -ivy-float-position.
// The property is not inherited (D60).
var validateFloatPage = singleToken(func(token tinycss2.Node, _ string) (Value, error) {
	if getKeyword(token) == "auto" {
		return String("auto"), nil
	}
	if n, ok := positiveInteger(token).(Int); ok {
		return min(n, Int(maxFloatPage)), nil
	}
	return nil, nil
})

// validateFloatOverlap validates -ivy-float-overlap: 'allow' or 'avoid'.
// With 'avoid', a page float of -ivy-float-position moves down below the
// page floats before it that it covers, as LibreOffice moves a table
// with w:tblOverlap 'never'. The property is not inherited (D60).
var validateFloatOverlap = singleKeyword(func(keyword string) bool {
	return keyword == "allow" || keyword == "avoid"
})

// validateFloatFollow validates -ivy-float-follow: 'none' or 'anchor'.
// With 'anchor', a page float of -ivy-float-position that pushes the block
// of its anchor to the next page goes to that page with it, as LibreOffice
// moves a frame with its paragraph. The property is not inherited (D88).
var validateFloatFollow = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "anchor"
})

// validateFloatScope validates -ivy-float-scope: 'auto' or 'page'. With
// 'page', a page float of -ivy-float-position 'page' or 'margin' in a
// column of a row of columns belongs to the page: its containing block is
// the page area, and the lines of every column of the page avoid it, as
// LibreOffice and Word wrap the text of each column of a section around
// a frame at a position of the page. The property is not inherited (D98).
var validateFloatScope = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "page"
})

// validateFloatBreak validates -ivy-float-break: 'area', 'anchor' or
// 'anchor-overflow'. With 'anchor', a table of -ivy-float-position 'page'
// or 'margin' keeps on its page the rows that fit between the place of its
// anchor in the flow and the bottom of the page area, and it does not move
// up to fit, as Word breaks a floating table. 'anchor-overflow' also keeps
// whole the row that starts above that bottom and ends below it, above
// the bottom edge of the page, as Word does in compatibility mode 14
// (wholeRowRoom). The property is not
// inherited (D102).
var validateFloatBreak = singleKeyword(func(keyword string) bool {
	return keyword == "area" || keyword == "anchor" || keyword == "anchor-overflow"
})

// validateTextTurn validates -ivy-text-turn: 'none', 'left' or 'right'.
// With 'left', the lines of a table cell go up from the bottom of the
// cell, as the text direction btLr of Word sets them. With 'right', they
// go down from the top, as tbRl sets them. The cell is as high as its
// longest line, and the property only applies to a table cell. The
// property is not inherited.
var validateTextTurn = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "left" || keyword == "right"
})

// validateLaterBackgroundSize validates -ivy-later-background-size: 'none'
// or a value of background-size. With a value of background-size, each
// part of a box that a page or a column break splits, after the first
// part, has the background size of the value. The property is not
// inherited.
func validateLaterBackgroundSize(tokens []tinycss2.Node, baseURL string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	return validateBackgroundSize(tokens, baseURL)
}

// validateRowSplit validates -ivy-row-split: 'auto' or 'height'. With
// 'height', each part of a table row that a page break splits, after the
// first part, is at least as high as the height of the row, as Word gives
// the part of a split row of a least height on the next page the whole
// height of the row. The property is not inherited.
var validateRowSplit = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "height"
})

// validateBreakBorders validates -ivy-break-borders: 'collapse' or 'cell'.
// With 'cell', a table whose borders collapse draws at a page break inside
// its body only the bottom borders of the cells of the last row of a page,
// and only the top borders of the cells of the first row of the next page,
// as Excel prints a sheet. The property is not inherited.
var validateBreakBorders = singleKeyword(func(keyword string) bool {
	return keyword == "collapse" || keyword == "cell"
})

// validateColumnFootnotes validates -ivy-column-footnotes: 'page' or
// 'column'. With 'column', the footnotes of a column of a row of columns
// go at the bottom of the column, in an area as wide as the column, as
// LibreOffice and Word put the footnotes of a section with columns. The
// property is not inherited (D99).
var validateColumnFootnotes = singleKeyword(func(keyword string) bool {
	return keyword == "page" || keyword == "column"
})

// computeFloatPosition computes -ivy-float-position: a length in pixels.
func computeFloatPosition(style *Style, name string, value Value) Value {
	t, ok := value.(Tuple)
	if !ok || len(t) != 2 {
		return value
	}
	if d, ok := t[1].(Dimension); ok {
		return Tuple{t[0], Float(toPixels(d, style, name, -1))}
	}
	return value
}

// validateWrapFlow validates -ivy-wrap-flow: 'auto', or 'both', 'start',
// 'end' or 'maximum', an optional length that is not negative and the
// optional keyword 'margin', in any order, such as 'both 9pt'. The value
// is a tuple of the keyword and of the length, which is 0 when the value
// has none, and then 'margin' when the value has it. The property is not
// inherited (D63).
func validateWrapFlow(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "auto" {
		return String("auto"), nil
	}
	if len(tokens) == 0 || len(tokens) > 3 {
		return nil, nil
	}
	var side, distance Value
	margin := false
	for _, token := range tokens {
		switch keyword := getKeyword(token); {
		case in(keyword, "both", "start", "end", "maximum"):
			if side != nil {
				return nil, nil
			}
			side = String(keyword)
			continue
		case keyword == "margin":
			if margin {
				return nil, nil
			}
			margin = true
			continue
		}
		length, ok := getLength(token, false, false).(Dimension)
		if !ok || distance != nil {
			return nil, nil
		}
		distance = length
	}
	if side == nil {
		return nil, nil
	}
	if distance == nil {
		distance = Dimension{Value: 0, Unit: "px"}
	}
	if margin {
		return Tuple{side, distance, String("margin")}, nil
	}
	return Tuple{side, distance}, nil
}

// computeWrapFlow computes -ivy-wrap-flow: the length in pixels.
func computeWrapFlow(style *Style, name string, value Value) Value {
	t, ok := value.(Tuple)
	if !ok || len(t) < 2 {
		return value
	}
	if d, ok := t[1].(Dimension); ok {
		out := slices.Clone(t)
		out[1] = Float(toPixels(d, style, name, -1))
		return out
	}
	return value
}

// maxWrapShapePoints is the largest number of points of the polygon of
// -ivy-wrap-shape.
const maxWrapShapePoints = 1024

// validateWrapShape validates -ivy-wrap-shape: 'none', or a polygon of at
// least 3 points, such as 'polygon(0 0, 10px 0, 10px 20px)', and the
// optional keyword 'line' after it. Each point is a length from the left
// and a length from the top of the border box of the float, and a length
// can be negative. A percentage is of the width of the border box for the
// first length of a point, and of its height for the second. The value is
// a tuple of the lengths, two for each point, and then 'line' when the
// value has it. The property applies to a float with -ivy-wrap-flow, and
// is not inherited (D63).
func validateWrapShape(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	line := false
	if len(tokens) == 2 && getKeyword(tokens[1]) == "line" {
		tokens, line = tokens[:1], true
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	f, ok := tokens[0].(*tinycss2.FunctionBlock)
	if !ok || f.LowerName != "polygon" {
		return nil, nil
	}
	parts := splitOnComma(f.Arguments)
	if len(parts) < 3 || len(parts) > maxWrapShapePoints {
		return nil, nil
	}
	out := make(Tuple, 0, 2*len(parts))
	for _, part := range parts {
		part = removeWhitespace(part)
		if len(part) != 2 {
			return nil, nil
		}
		for _, token := range part {
			length, ok := getLength(token, true, true).(Dimension)
			if !ok {
				return nil, nil
			}
			out = append(out, length)
		}
	}
	if line {
		out = append(out, String("line"))
	}
	return out, nil
}

// computeWrapShape computes -ivy-wrap-shape: the lengths in pixels. A
// percentage stays a percentage, which wrapShape resolves.
func computeWrapShape(style *Style, name string, value Value) Value {
	t, ok := value.(Tuple)
	if !ok {
		return value
	}
	out := make(Tuple, len(t))
	for i, v := range t {
		if i == len(t)-1 && isStr(v, "line") {
			out[i] = v
			continue
		}
		d, ok := v.(Dimension)
		if !ok {
			return String("none")
		}
		if d.Unit == "%" {
			out[i] = d
			continue
		}
		out[i] = Float(toPixels(d, style, name, -1))
	}
	return out
}

// validateStrokeAdjust validates -ivy-stroke-adjust: 'none' or 'pixels'.
// With 'pixels', a collapsed border that a box gives to the grid of its
// table is drawn with the stroke adjustment of PDF: on a device of pixels,
// it is a whole number of pixels wide, at least 1, and its edges fall on
// the borders of the pixels. A thin line then covers one row or one column
// of pixels, and does not spread over two light ones. The property is not
// inherited.
var validateStrokeAdjust = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "pixels"
})

// validateTextOutline validates -ivy-text-outline: 'none', or the width of
// the outlines of the glyphs, a length that is not negative. The property
// is inherited.
func validateTextOutline(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	if d, ok := getLength(tokens[0], false, false).(Dimension); ok {
		return d, nil
	}
	return nil, nil
}

// validateAdvanceGrid validates -ivy-advance-grid: 'none', or a length
// that is not negative, the step to which the layout rounds the advance of
// each glyph. A length of 0 is 'none'. The property is inherited (D116).
func validateAdvanceGrid(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	if d, ok := getLength(tokens[0], false, false).(Dimension); ok {
		return d, nil
	}
	return nil, nil
}

// validateSpaceShrink validates -ivy-space-shrink: 'none', a percentage of
// the width of a space, or a number, a multiple of the font size of the
// text. It is the largest part by which each space of a justified line can
// shrink, so that the line takes more text before it breaks. The property
// is inherited (D77).
var validateSpaceShrink = singleToken(func(token tinycss2.Node, _ string) (Value, error) {
	if getKeyword(token) == "none" {
		return String("none"), nil
	}
	if p, ok := getPercentage(token, false).(Dimension); ok {
		return Dimension{Value: min(p.Value, 100), Unit: "%"}, nil
	}
	if n, ok := getNumber(token, false, false).(Dimension); ok {
		return Float(min(n.Value, 1)), nil
	}
	return nil, nil
})

// validateLineRule validates -ivy-line-rule: 'auto' or 'exact'. With
// 'exact', each line of a block has the line height of the block, whatever
// the line heights and the vertical alignment of its inline boxes, and its
// baseline is 80% of that height below its top, as in Word. The property
// is inherited (D77).
var validateLineRule = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "exact"
})

// validateLineGrid validates -ivy-line-grid: 'none', or the pitch of the
// grid of lines, a length that is not negative. A pitch of 0 is 'none'.
// The property is inherited.
func validateLineGrid(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	if d, ok := getLength(tokens[0], false, false).(Dimension); ok {
		return d, nil
	}
	return nil, nil
}

// validateLineBreak validates -ivy-line-break: 'auto', 'word' or 'word97'.
// With 'word', a line can break after a hyphen-minus between a letter or a
// digit and a digit, as Word breaks it. With 'word97', a line also does
// not break after a slash, as Word 97 does not. The property is inherited
// (D77).
var validateLineBreak = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "word" || keyword == "word97"
})

// validateHyphenateLimitLines validates -ivy-hyphenate-limit-lines:
// 'no-limit' or an integer from 1, the hyphenate-limit-lines of CSS Text
// Module Level 4. With an integer, hyphens: auto does not hyphenate the
// next line of a block after that many lines in a row that end in a
// hyphen, as Word limits the consecutive hyphens of a document. The
// property is inherited (D112).
func validateHyphenateLimitLines(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "no-limit" {
		return String("no-limit"), nil
	}
	if len(tokens) != 1 {
		return nil, nil
	}
	if n, ok := numberValue(getNumber(tokens[0], false, true), true).(Int); ok && n >= 1 {
		return n, nil
	}
	return nil, nil
}

// validateHyphenateCaps validates -ivy-hyphenate-caps: 'auto' or 'none'.
// With 'none', hyphens: auto does not hyphenate a word whose letters are
// all capital letters, as Word does with w:doNotHyphenateCaps. The
// property is inherited (D112).
var validateHyphenateCaps = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "none"
})

// validateBreakJustify validates -ivy-break-justify: 'none' or 'justify'.
// With 'justify', a line of a justified block that ends in a forced break
// is justified too, but the last line of the block is not. The property is
// inherited (D77).
var validateBreakJustify = singleKeyword(func(keyword string) bool {
	return keyword == "none" || keyword == "justify"
})

// validateTrailingHeight validates -ivy-trailing-height: 'auto' or 'none'.
// With 'none', the boxes of a line that hold only spaces, tabs, en spaces,
// em spaces or four-per-em spaces do not count in the height of the line,
// at its end, at its start or in its middle, as Word sets the line. The
// property is inherited.
var validateTrailingHeight = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "none"
})

// validateTabWrap validates -ivy-tab-wrap: 'auto' or 'collapse'. With
// 'collapse', the first tab at the start of a line that the width wrapped
// takes no width when a tab stop is at the start of the line, as
// PowerPoint places it. A tab after a forced line break or after a line
// that ends in a tab keeps its width. The property is inherited.
var validateTabWrap = singleKeyword(func(keyword string) bool {
	return keyword == "auto" || keyword == "collapse"
})

// validateFirstLineSpaces validates -ivy-first-line-spaces: 'hang' or
// 'keep'. With 'keep', the spaces at the end of the first line of a block
// keep their width, where white-space pre-wrap hangs them. The property is
// inherited.
var validateFirstLineSpaces = singleKeyword(func(keyword string) bool {
	return keyword == "hang" || keyword == "keep"
})

// validatePageAlign validates -ivy-page-align: 'top', 'center', 'bottom'
// or 'justify'. A page rule sets it. With 'center' or 'bottom', the layout
// moves the content of the page down by half of the space below it or by
// all of it. With 'justify', the layout spreads that space between the
// blocks of the page. The property is not inherited (D82).
var validatePageAlign = singleKeyword(func(keyword string) bool {
	return keyword == "top" || keyword == "center" || keyword == "bottom" || keyword == "justify"
})

// validateTextStroke validates -ivy-text-stroke: 'none', or the width of
// the stroke, a length that is not negative, and a color, which is
// currentcolor when it is not given. The layout draws the stroke over the
// fill of the glyphs, centered on their outlines. The property is
// inherited (D82).
func validateTextStroke(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) < 1 || len(tokens) > 2 {
		return nil, nil
	}
	width, ok := getLength(tokens[0], false, false).(Dimension)
	if !ok {
		return nil, nil
	}
	var color Value = String("currentcolor")
	if len(tokens) == 2 {
		if color = parseColorToken(tokens[1]); color == nil {
			return nil, nil
		}
	}
	return Tuple{width, color}, nil
}

// computeTextStroke computes -ivy-text-stroke: the width in pixels, and the
// color as it is, which the drawing resolves for currentcolor (D82).
func computeTextStroke(style *Style, name string, value Value) Value {
	t, ok := value.(Tuple)
	if !ok || len(t) != 2 {
		return value
	}
	return Tuple{computeLength(style, name, t[0], -1, true), t[1]}
}

// maxBorderLines is the largest number of lines of a value of
// -ivy-border-top-lines and the other sides.
const maxBorderLines = 3

// validateBorderLines validates -ivy-border-top-lines and the properties of
// the other sides: 'none', or the widths of the lines and of the gaps
// between them, from the outside of the border to its inside, such as
// '0.75pt 0.75pt 3pt' for a thin line, a gap and a thick line. The value
// holds 3 or 5 lengths that are not negative: two or three lines. It
// applies to a border of the style double, which keeps its width: the
// lines and the gaps share it in the ratios of their lengths, see
// boxBorderLines. The property is not inherited (D99).
func validateBorderLines(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) != 3 && len(tokens) != 2*maxBorderLines-1 {
		return nil, nil
	}
	out := make(Tuple, len(tokens))
	for i, token := range tokens {
		d, ok := getLength(token, false, false).(Dimension)
		if !ok {
			return nil, nil
		}
		out[i] = d
	}
	return out, nil
}

// maxShadowTransform is the largest scale and the largest tangent of a skew
// of -ivy-shadow-transform.
const maxShadowTransform = 100

// validateShadowTransform validates -ivy-shadow-transform: 'none', or the
// scales of the shadows of a text, the horizontal and the vertical one,
// two numbers, then their skews, the horizontal and the vertical one, two
// angles between -90deg and 90deg, then the point of the box of the text
// that stays in place, 'left', 'center' or 'right' and 'top', 'center' or
// 'bottom', such as '1 0.3 -30deg 0deg left bottom'. The value is a tuple
// of the scales, the tangents of the skews and the two keywords. The
// property is inherited (D99).
func validateShadowTransform(tokens []tinycss2.Node, _ string) (Value, error) {
	if getSingleKeyword(tokens) == "none" {
		return String("none"), nil
	}
	if len(tokens) != 6 {
		return nil, nil
	}
	out := make(Tuple, 0, 6)
	for _, token := range tokens[:2] {
		n, ok := getNumber(token, true, false).(Dimension)
		if !ok || math.Abs(n.Value) > maxShadowTransform {
			return nil, nil
		}
		out = append(out, Float(n.Value))
	}
	for _, token := range tokens[2:4] {
		a, ok := getAngle(token)
		if !ok || !(math.Abs(a) < math.Pi/2) {
			return nil, nil
		}
		t := math.Tan(a)
		if math.Abs(t) > maxShadowTransform {
			return nil, nil
		}
		out = append(out, Float(t))
	}
	x, y := getKeyword(tokens[4]), getKeyword(tokens[5])
	if !in(x, "left", "center", "right") || !in(y, "top", "center", "bottom") {
		return nil, nil
	}
	return append(out, String(x), String(y)), nil
}
