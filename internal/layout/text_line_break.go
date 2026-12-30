// Copyright (c) 2011-2021, Simon Sapin and contributors.
//
// Use of this source code is governed by the BSD-3-Clause license that can be
// found in the LICENSE file.

// This file ports weasyprint/text/line_break.py: where to break the lines of
// text.
//
// Port: upstream lays out the text with a PangoLayout. The port has no
// Pango. TextLayout takes the place of the class Layout and of the
// PangoLayout that it holds: it selects the fonts with the FontDatabase of
// okage, shapes the text with go-text, finds the opportunities to break the
// lines with the segmenter of go-text (UAX #14), and breaks the first line
// as Pango does with its default wrap mode, PANGO_WRAP_WORD. split_first_line
// and the functions around it follow the Python code line by line, with the
// calls to Pango replaced by the methods of TextLayout.
//
// The hyphenation of hyphens: auto takes the patterns of TeX of the
// language of the text from internal/hyphenation, in the place of the
// dictionaries of Pyphen (D112). Text in a language without patterns is
// hyphenated only at its soft hyphens.

package layout

import (
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/xo/ivy/internal/hyphenation"
	"github.com/xo/ivy/internal/thaidict"
	"github.com/xo/okage/svg"
	"github.com/xo/okage/typesetting/di"
	"github.com/xo/okage/typesetting/font"
	"github.com/xo/okage/typesetting/segmenter"
	"github.com/xo/okage/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// pangoScale is PANGO_SCALE, the number of units of Pango in a pixel. The
// port compares the widths in these units, as Pango does.
const pangoScale = 1024

// maxShapedRunes bounds the text that one layout shapes.
//
// Port: upstream has no bound. A longer text is measured without its end.
const maxShapedRunes = 1 << 18

// maxHyphenTries bounds the soft hyphens that split_first_line tries.
const maxHyphenTries = 256

// maxHyphenatedWord bounds the runes of a word that hyphens: auto
// hyphenates, because the patterns take a time that grows with the square
// of the length of the word.
//
// Port: Pyphen has no bound.
const maxHyphenatedWord = 64

// maxShapedTexts and maxShapedBytes bound the cache of the shaped texts of a
// configuration: the number of texts and the bytes of their texts.
const (
	maxShapedTexts = 4096
	maxShapedBytes = 1 << 22
)

// shapeKey is the key of a shaped text: the font of a style, the direction,
// the text and the runes of its context, which text_shape_context.go
// gives.
type shapeKey struct {
	font          string
	rtl           bool
	text          string
	before, after string
}

// shapedText is a text shaped with the fonts of a style, in units of em.
//
// The indexes are of 32 bits, which hold maxShapedRunes runes of 4 bytes
// each, so that a shaped text takes less memory.
type shapedText struct {
	// clusters are the clusters of the text, in logical order.
	clusters []textCluster
	// runs are the runs of one face, in logical order.
	runs []shapedRun
	// ascent and descent are the metrics of the first face, for a line
	// without text, and gap is its line gap, for -ivy-line-normal.
	ascent, descent, gap float64
	// byteBase, runeBase, clusterBase and runBase are the byte, the rune,
	// the cluster and the run of the parent where a part of a parent
	// starts, in text_shape_slice.go, and 0 for a text that the shaper
	// shaped. A part shares the clusters and the glyphs of the parent, so
	// their bytes, runes, clusters and runs count from the start of the
	// parent. The methods of shapedText give them from the start of the
	// text.
	byteBase, runeBase, clusterBase, runBase int32
}

// start returns the byte where the cluster c of the text starts.
func (s *shapedText) start(c *textCluster) int {
	return int(c.start - s.byteBase)
}

// end returns the byte where the cluster c of the text ends.
func (s *shapedText) end(c *textCluster) int {
	return int(c.end - s.byteBase)
}

// runeStart returns the rune where the cluster c of the text starts.
func (s *shapedText) runeStart(c *textCluster) int {
	return int(c.runeStart - s.runeBase)
}

// run returns the run of the cluster c of the text.
func (s *shapedText) run(c *textCluster) *shapedRun {
	return &s.runs[c.run-s.runBase]
}

// cluster returns the index of the cluster of the glyph g of the text.
func (s *shapedText) cluster(g *shapedGlyph) int {
	return int(g.cluster - s.clusterBase)
}

// shapedRun is a run of one face and one direction.
type shapedRun struct {
	id     svg.FontKey
	hasID  bool
	glyphs []shapedGlyph
	// widthScale is the scale of the width of the face, such as 0.82 for
	// Liberation Sans in place of Arial Narrow, or 0 for 1 (D110). The
	// advances and the offsets of the glyphs include it.
	widthScale float64
	// ascent and descent are the metrics of the face, in em, and gap is
	// its line gap, for -ivy-line-normal.
	ascent, descent, gap float64
	// upem is the number of units in the em of the face, or 0 for no face,
	// for freetypeScale.
	upem float64
}

// shapedGlyph is a glyph of a run, in the order of the run, which is the
// visual order of the glyphs of a run from right to left.
type shapedGlyph struct {
	id      uint32
	cluster int32 // the index of the cluster in shapedText.clusters
	advance float64
	xOffset float64
	yOffset float64
}

// textCluster is a cluster of the text: the characters that the shaper
// draws together.
type textCluster struct {
	start, end int32 // bytes
	runeStart  int32
	r          rune // the first rune
	run        int32
	advance    float64
	inkTop     float64
	// unsafe is true when the shaper can give other glyphs if the text
	// breaks before the cluster: Glyph.UnsafeToBreak of okage D70.
	unsafe bool
}

// LogAttr is a PangoLogAttr: the log attributes of Pango that the port
// uses, for each rune of a text and for its end.
type LogAttr struct {
	// IsLineBreak is true when a line can break before the rune.
	IsLineBreak bool
	// IsWordStart, IsWordEnd and IsWordBoundary mark the words.
	IsWordStart    bool
	IsWordEnd      bool
	IsWordBoundary bool
}

// isParagraphSeparator reports whether r ends a paragraph of Pango. The
// separator is not in the line that it ends.
func isParagraphSeparator(r rune) bool {
	return r == '\n' || r == '\r' || r == ' '
}

// isForcedBreak reports whether r ends a line inside a paragraph of Pango.
// The character is in the line that it ends.
func isForcedBreak(r rune) bool {
	return r == '\v' || r == '\f' || r == '\u0085' || r == ' '
}

// isWhite reports whether r is white space that can hang at the end of a
// line, as the attribute is_white of Pango says.
//
// Port: a no-break space (U+00A0, U+2007 and U+202F) does not hang. In
// upstream, Pango does not let "d\u00a0" go past the width at the end of
// a text, as test_line_breaking_nbsp shows.
func isWhite(r rune) bool {
	switch r {
	case '\u00a0', '\u2007', '\u202f':
		return false
	}
	return r == '\t' || unicode.Is(unicode.Zs, r)
}

// shape shapes a text with the fonts of a style, from the cache when it
// can.
func (fc *FontConfiguration) shape(text string, style *Style) *shapedText {
	return fc.shapeIn(text, "", "", style)
}

// shapeIn is shape for a text with the runes before and after it as the
// context of the shaper. A text with a context takes no glyphs of a
// parent and is the parent of no text.
func (fc *FontConfiguration) shapeIn(text, before, after string, style *Style) *shapedText {
	rtl := isStr(style.Get("direction"), "rtl")
	font := fontStyleCacheKey(style, false)
	key := shapeKey{font, rtl, text, before, after}
	if s, ok := fc.shaped[key]; ok {
		return s
	}
	if before != "" || after != "" {
		s, _ := fc.shapeTextIn(text, before, after, style, rtl)
		fc.keepShaped(key, s, nil)
		return s
	}
	// A part of the last long text of the font takes its glyphs, in
	// text_shape_slice.go.
	pkey := parentKey{font, ValueString(style.Get("font_kerning")), rtl}
	s, inside := fc.shapeSlice(pkey, text, style)
	if s == nil && !inside && fc.shapeHint(pkey, text, style) {
		s, inside = fc.shapeSlice(pkey, text, style)
	}
	var from *shapedParent
	if s != nil {
		from = fc.parents[pkey]
	} else {
		var p *shapedParent
		s, p = fc.shapeText(text, style, rtl)
		// A part of the parent does not take the place of the parent.
		if !inside {
			fc.keepParent(pkey, p)
		}
	}
	fc.keepShaped(key, s, from)
	return s
}

// keepShaped keeps s in the cache of the shaped texts. from is the parent
// whose glyphs s takes, or nil.
func (fc *FontConfiguration) keepShaped(key shapeKey, s *shapedText, from *shapedParent) {
	text := key.text
	if len(fc.shaped) >= maxShapedTexts || fc.shapedBytes+len(text) > maxShapedBytes {
		fc.clearShaped()
	}
	fc.shaped[key] = s
	fc.shapedBytes += len(text)
	if from != nil && from.counted != fc.shapedGen {
		// A part keeps the glyphs of its parent, so the cache counts the
		// bytes of the parent once.
		from.counted = fc.shapedGen
		fc.shapedBytes += len(from.text)
	}
}

// clearShaped clears the cache of the shaped texts.
func (fc *FontConfiguration) clearShaped() {
	clear(fc.shaped)
	fc.shapedBytes = 0
	fc.shapedGen++
}

// shapeText shapes a text. It also returns the text as a parent when later
// texts can take its glyphs, or nil.
func (fc *FontConfiguration) shapeText(text string, style *Style, rtl bool) (s *shapedText, p *shapedParent) {
	return fc.shapeTextIn(text, "", "", style, rtl)
}

// shapeTextIn is shapeText for a text with the runes before and after it
// as the context of the shaper. A text with a context gives no parent.
func (fc *FontConfiguration) shapeTextIn(text, before, after string, style *Style, rtl bool) (s *shapedText, p *shapedParent) {
	runes := textRunes(&fc.shapeRunes, text, maxShapedRunes)
	// all holds the runes of the context around the runes of the text, and
	// off is the index of the first rune of the text in all.
	all, off := runes, 0
	if before != "" || after != "" {
		all = make([]rune, 0, len(runes)+2*contextRunes)
		all = append(all, []rune(before)...)
		off = len(all)
		all = append(all, runes...)
		all = append(all, []rune(after)...)
	}
	// runeToByte maps the index of each rune, and the end, to its byte.
	runeToByte := scratch(&fc.shapeBytes, len(runes)+1)
	offset := 0
	for i, r := range runes {
		runeToByte[i] = int32(offset)
		offset += utf8.RuneLen(r)
	}
	runeToByte[len(runes)] = int32(offset)
	s = &shapedText{}

	m, faces := fc.styleFontmap(style)
	primary, primaryID := m.primary()
	if primary == nil {
		// No font: each character is half the font size, as the default
		// metrics say.
		s.ascent, s.descent = 0.9, 0.3
		s.runs = []shapedRun{{ascent: s.ascent, descent: s.descent}}
		s.clusters = make([]textCluster, 0, len(runes))
		for i, r := range runes {
			s.clusters = append(s.clusters, textCluster{
				start: runeToByte[i], end: runeToByte[i+1], runeStart: int32(i), r: r,
				advance: zeroWidth(r, 0.5), inkTop: 0.5,
			})
		}
		return s, nil
	}
	s.ascent, s.descent, s.gap = m.faceExtents(primaryID, primary)
	if len(runes) == 0 {
		return s, nil
	}

	defer func() {
		// Port: a panic in the shaper is a text without fonts.
		if r := recover(); r != nil {
			fc.log.debug("Failed to shape text: %v", r)
			p = nil
			s.clusters = s.clusters[:0]
			s.runs = []shapedRun{{ascent: s.ascent, descent: s.descent, gap: s.gap}}
			for i, r := range runes {
				s.clusters = append(s.clusters, textCluster{
					start: runeToByte[i], end: runeToByte[i+1], runeStart: int32(i), r: r,
					advance: zeroWidth(r, 0.5), inkTop: 0.5,
				})
			}
		}
	}()

	direction := di.DirectionLTR
	if rtl {
		direction = di.DirectionRTL
	}
	input := shaping.Input{
		Text:      all,
		RunStart:  off,
		RunEnd:    off + len(runes),
		Direction: direction,
		Face:      primary,
		Size:      fixed.I(int(primary.Upem())),
		Language:  languageOf(style),
	}
	features := styleFeatures(style)
	// byRune holds the clusters by their first rune, until they are sorted,
	// and found tells which runes start a cluster.
	byRune := scratch(&fc.shapeClusters, len(runes))
	found := scratch(&fc.shapeFound, len(runes))
	// glyphs holds the glyphs of all the runs, so that the runs share one
	// allocation.
	glyphs := make([]shapedGlyph, 0, len(runes))
	// paragraphs counts the paragraphs, and items holds the runs of the
	// segmenter, for the parent. faceless is true when the segmenter gave a
	// run without a face.
	paragraphs, faceless := 0, false
	items := fc.shapeItems[:0]
	// The bidirectional algorithm of go-text reads one paragraph, so each
	// paragraph is split on its own.
	for start := 0; start < len(runes); {
		end := start
		for end < len(runes) && !isParagraphSeparator(runes[end]) {
			end++
		}
		if end < len(runes) {
			end++
			if runes[end-1] == '\r' && end < len(runes) && runes[end] == '\n' {
				end++
			}
		}
		input.RunStart, input.RunEnd = off+start, off+end
		start = end
		paragraphs++
		for _, item := range fc.segmenter.Split(input, faces) {
			if item.Face == nil {
				faceless = true
				continue
			}
			items = append(items, parentRun{
				start: int32(item.RunStart - off), end: int32(item.RunEnd - off),
				face: item.Face, script: item.Script, dir: item.Direction,
			})
			id := m.byFace[item.Face]
			upem := float64(item.Face.Upem())
			item.Size = fixed.I(int(item.Face.Upem()))
			item.FontFeatures = features
			if rule, ok := fc.faceRules[id]; ok {
				item.FontFeatures = append(slices.Clone(rule.features), features...)
			}
			// The glyphs of the shaper go into the buffer of the
			// configuration, since the loop copies them at once.
			out := fc.shaper.ShapeInto(item, fc.shapeGlyphs[:0])
			if cap(out.Glyphs) <= maxScratch {
				fc.shapeGlyphs = out.Glyphs[:0]
			}
			ascent, descent, gap := m.faceExtents(id, item.Face)
			// scale is the scale of the width of the face, which the
			// advances and the offsets take (D110).
			scale := m.widthScale(id)
			run := shapedRun{id: id, hasID: true, widthScale: scale, ascent: ascent, descent: descent, gap: gap, upem: upem}
			if cap(glyphs)-len(glyphs) < len(out.Glyphs) {
				glyphs = make([]shapedGlyph, 0, max(len(out.Glyphs), len(runes)+off-input.RunStart))
			}
			first := len(glyphs)
			runIndex := int32(len(s.runs))
			for _, g := range out.Glyphs {
				ci := g.TextIndex() - off
				if ci < 0 || ci >= len(runes) {
					continue
				}
				c := &byRune[ci]
				if !found[ci] {
					end := min(ci+max(g.RunesCount(), 1), len(runes))
					*c = textCluster{
						start: runeToByte[ci], end: runeToByte[end], runeStart: int32(ci), r: runes[ci],
						run: runIndex, unsafe: g.UnsafeToBreak(),
					}
					found[ci] = true
				}
				advance := float64(g.Advance) / 64 / upem * scale
				shift := 0.0
				if g.RunesCount() == 1 && g.GlyphsCount() == 1 {
					// Port: upstream has no table of widths (D114). The
					// glyph keeps the scale of its face, and sits in the
					// middle of the advance of the table.
					if a, ok := m.windowsAdvance(id, runes[ci]); ok {
						advance, shift = a, (a-advance)/2
					}
				}
				if m.browser && runes[ci] == ' ' && g.RunesCount() <= 1 {
					// Port: Pango keeps the space in the run of the face
					// of the text around it.
					if a, ok := browserSpace(m, faces, item.Face); ok {
						advance = a
					}
				}
				c.advance += advance
				c.inkTop = max(c.inkTop, float64(g.YBearing+g.YOffset)/64/upem)
				glyphs = append(glyphs, shapedGlyph{
					id:      uint32(g.GlyphID),
					cluster: int32(ci), // the first rune until the clusters are sorted
					advance: advance,
					xOffset: float64(g.XOffset)/64/upem*scale + shift,
					yOffset: float64(g.YOffset) / 64 / upem,
				})
			}
			run.glyphs = glyphs[first:len(glyphs):len(glyphs)]
			s.runs = append(s.runs, run)
		}
	}
	// Each character that the shaper left out, such as a separator of
	// paragraphs, is a cluster without width.
	count, gaps := 0, 0
	for i, r := range runes {
		if found[i] {
			count++
			continue
		}
		covered := false
		for j := i - 1; j >= 0 && j >= i-8; j-- {
			if found[j] {
				covered = byRune[j].end > runeToByte[i]
				break
			}
		}
		if !covered {
			if len(s.runs) == 0 {
				s.runs = append(s.runs, shapedRun{id: primaryID, hasID: true, ascent: s.ascent, descent: s.descent, gap: s.gap, upem: float64(primary.Upem())})
			}
			byRune[i] = textCluster{start: runeToByte[i], end: runeToByte[i+1], runeStart: int32(i), r: r}
			found[i] = true
			count++
			gaps++
		}
	}
	// Sort the clusters in the order of the text.
	index := scratch(&fc.shapeIndex, len(runes))
	s.clusters = make([]textCluster, 0, count)
	for i := range byRune {
		if found[i] {
			c := &byRune[i]
			index[i] = int32(len(s.clusters))
			c.advance = zeroWidth(c.r, c.advance)
			s.clusters = append(s.clusters, *c)
		}
	}
	for i := range s.runs {
		for j := range s.runs[i].glyphs {
			g := &s.runs[i].glyphs[j]
			g.cluster = index[g.cluster]
		}
	}
	if cap(items) <= maxScratch {
		fc.shapeItems = items[:0]
	}
	if off == 0 && len(all) == len(runes) && paragraphs == 1 && !faceless && gaps == 0 && int(runeToByte[len(runes)]) == len(text) {
		p = newShapedParent(text, s, items)
	}
	return s, p
}

// browserSpace returns the advance in em of a space in a run of the face
// f, and true, when the text takes the fallback of a browser
// (-ivy-font-fallback: browser) and f is a fallback face. The advance is
// the advance of the space of the first face of the text that draws a
// space. Chromium puts that space between the words of a fallback face: a
// space of 0.25 em of Liberation Serif between the words of DejaVu Sans,
// whose space is 0.318 em (idpf/epub/regime-anticancer-arabic.epub). It
// returns false when f is that face.
func browserSpace(m *fontmap, faces *runeFaces, f *font.Face) (float64, bool) {
	sf := faces.ResolveFace(' ')
	if sf == nil || sf == f {
		return 0, false
	}
	gid, ok := sf.NominalGlyph(' ')
	upem := float64(sf.Upem())
	if !ok || upem == 0 {
		return 0, false
	}
	return float64(sf.HorizontalAdvance(gid)) / upem * m.widthScale(m.byFace[sf]), true
}

// maxScratch bounds the items of a buffer that scratch keeps.
const maxScratch = 1 << 14

// scratch returns the first n items of the buffer *buf, set to zero. It
// grows the buffer when it is too small, so that shapeText reuses its
// buffers between the texts. It does not keep a buffer of more than
// maxScratch items.
func scratch[T any](buf *[]T, n int) []T {
	if n > maxScratch {
		return make([]T, n)
	}
	if cap(*buf) < n {
		*buf = make([]T, n)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

// textRunes returns the first runes of a text, at most limit of them, in
// the buffer *buf. It keeps the buffer for the next text when the buffer
// holds at most maxScratch runes. An invalid byte is U+FFFD, as []rune(text)
// makes it.
func textRunes(buf *[]rune, text string, limit int) []rune {
	runes := (*buf)[:0]
	for _, r := range text {
		if len(runes) == limit {
			break
		}
		runes = append(runes, r)
	}
	if cap(runes) <= maxScratch {
		*buf = runes
	}
	return runes
}

// styleFonts is the fontmap of a style, with the faces of the characters
// that it resolved. A style keeps it for one FontConfiguration, while the
// FontConfiguration reads no new @font-face rule.
type styleFonts struct {
	fc *FontConfiguration
	// rules is the number of @font-face rules of fc when the fontmap was
	// made.
	rules int
	m     *fontmap
	faces runeFaces
}

// styleFontmap returns the fontmap of a style, and the shaping.Fontmap that
// keeps the faces of its characters.
//
// Port: the segmenter of go-text asks for the face of each character of
// each line, and the fontmap looks for it again in each font of the chain.
// The style keeps the faces between the lines. A face of a character does
// not change for a style, until a new @font-face rule changes the faces of
// the families.
func (fc *FontConfiguration) styleFontmap(style *Style) (*fontmap, *runeFaces) {
	if sf := style.fonts; sf != nil && sf.fc == fc && sf.rules == len(fc.rules) {
		return sf.m, &sf.faces
	}
	sf := &styleFonts{fc: fc, rules: len(fc.rules), m: fc.newFontmap(style)}
	sf.faces.m = sf.m
	style.fonts = sf
	return sf.m, &sf.faces
}

// runeFaces is a shaping.Fontmap that keeps the face of each character
// that its fontmap resolved.
type runeFaces struct {
	m     *fontmap
	ascii [128]*font.Face
	known [128]bool
	other map[rune]*font.Face
}

// ResolveFace satisfies shaping.Fontmap.
func (rf *runeFaces) ResolveFace(r rune) *font.Face {
	if r >= 0 && r < 128 {
		if !rf.known[r] {
			rf.ascii[r], rf.known[r] = rf.m.ResolveFace(r), true
		}
		return rf.ascii[r]
	}
	if f, ok := rf.other[r]; ok {
		return f
	}
	f := rf.m.ResolveFace(r)
	if rf.other == nil {
		rf.other = map[rune]*font.Face{}
	}
	rf.other[r] = f
	return f
}

// zeroWidth returns 0 for the characters that Pango draws without width:
// the separators of paragraphs and the forced breaks. A tab gets its width
// from the tab stops.
func zeroWidth(r rune, advance float64) float64 {
	if isParagraphSeparator(r) || isForcedBreak(r) || r == '\t' {
		return 0
	}
	return advance
}

// faceExtents returns the ascent and the descent of a face, in em, as Pango
// reads them from the font.
func faceExtents(f *font.Face) (ascent, descent float64) {
	upem := float64(f.Upem())
	if upem == 0 {
		return 0.9, 0.3
	}
	extents, ok := f.FontHExtents()
	if !ok {
		return 0.9, 0.3
	}
	return float64(extents.Ascender) / upem, -float64(extents.Descender) / upem
}

// faceLineGap returns the line gap of a face, in em, for -ivy-line-normal.
func faceLineGap(f *font.Face) float64 {
	upem := float64(f.Upem())
	if upem == 0 {
		return 0
	}
	extents, ok := f.FontHExtents()
	if !ok {
		return 0
	}
	return max(float64(extents.LineGap)/upem, 0)
}

// TextLayout is the class Layout of weasyprint/text/line_break.py, with the
// PangoLayout that it holds: a text, its style, and the width where its
// lines break.
type TextLayout struct {
	// Text is the text of the layout. SetText keeps only the first line
	// and one more character.
	Text string
	// Style is the style of the text. Deactivate removes it.
	Style *Style
	// JustificationSpacing is the spacing that justifies the text.
	JustificationSpacing float64
	// FixedSpaces is the number of spaces at the start of the text that
	// take no justification spacing, as Word gives the spaces at the start
	// of a paragraph.
	FixedSpaces int
	// MaxWidth is the width that create_layout gave, or nil for None.
	MaxWidth *float64
	// FirstLineDirection is the direction of the first line: 0 for left to
	// right and 1 for right to left, the values of PangoDirection.
	FirstLineDirection int

	// The metrics of the first font, in pixels, for the decoration of the
	// text. HasDecorationMetrics is false when text-decoration-line is
	// none, the None of upstream.
	HasDecorationMetrics   bool
	Ascent                 float64
	UnderlinePosition      float64
	StrikethroughPosition  float64
	UnderlineThickness     float64
	StrikethroughThickness float64

	fc       *FontConfiguration
	fontSize float64
	// browser is true with -ivy-line-normal: browser. The advances then
	// take the scale of FreeType (pixels).
	browser bool
	// grid is the length of -ivy-advance-grid, in pixels, or 0 for none.
	grid float64
	// width is the width of pango_layout_set_width, in units of Pango, or
	// -1 for no width.
	width    int64
	wrapChar bool
	justify  bool
	shaped   *shapedText
	// ctx is the context of the text for the shaper, or nil. See
	// text_shape_context.go.
	ctx      *shapeContext
	attrs    []LogAttr
	tabWidth float64
	// autospace holds, for each cluster, whether the space of
	// -ivy-text-autospace comes after it. It is nil until autospaceAfter
	// computes it.
	autospace []bool
}

// newTextLayout is Layout.__init__ in weasyprint/text/line_break.py.
func newTextLayout(style *Style, justificationSpacing float64, maxWidth *float64) *TextLayout {
	l := &TextLayout{JustificationSpacing: justificationSpacing, width: -1}
	l.setup(style)
	l.MaxWidth = maxWidth
	return l
}

// setup is Layout.setup in weasyprint/text/line_break.py.
func (l *TextLayout) setup(style *Style) {
	l.Style = style
	l.FirstLineDirection = 0
	l.fc = fontConfigOf(style)
	l.fontSize = num(style.Get("font_size"))
	l.browser = isStr(style.Get("line_normal"), "browser")
	l.grid = 0
	// Port: upstream has no -ivy-advance-grid.
	if g := style.Get("advance_grid"); !isStr(g, "none") {
		l.grid = max(num(g), 0)
	}

	l.HasDecorationMetrics = false
	if !isStr(style.Get("text_decoration_line"), "none") {
		l.HasDecorationMetrics = true
		l.Ascent, l.UnderlinePosition, l.StrikethroughPosition = 0.9*l.fontSize, -0.1*l.fontSize, 0.3*l.fontSize
		l.UnderlineThickness, l.StrikethroughThickness = 0.05*l.fontSize, 0.05*l.fontSize
		m, _ := l.fc.styleFontmap(style)
		if f, id := m.primary(); f != nil {
			if upem := float64(f.Upem()); upem > 0 {
				ascent, _, _ := m.faceExtents(id, f)
				l.Ascent = ascent * l.fontSize
				scale := l.fontSize / upem
				l.UnderlinePosition = float64(f.LineMetric(font.UnderlinePosition)) * scale
				l.UnderlineThickness = float64(f.LineMetric(font.UnderlineThickness)) * scale
				l.StrikethroughPosition = float64(f.LineMetric(font.StrikethroughPosition)) * scale
				l.StrikethroughThickness = float64(f.LineMetric(font.StrikethroughThickness)) * scale
			}
		}
	}
}

// setWidth is pango_layout_set_width: a negative width, the -1 of Pango, is
// no width.
func (l *TextLayout) setWidth(width float64) {
	switch {
	case width < 0 || math.IsNaN(width):
		l.width = -1
	case width*pangoScale >= math.MaxInt64:
		l.width = math.MaxInt64
	default:
		l.width = int64(width * pangoScale)
	}
}

// SetText is Layout.set_text in weasyprint/text/line_break.py. justify adds
// the justification spacing to the word spacing, which the drawing needs
// and the layout does not.
func (l *TextLayout) SetText(text string, justify bool) {
	if index := strings.IndexByte(text, '\n'); index != -1 {
		// Keep only the first line plus one character, we don't need more
		_, size := utf8.DecodeRuneInString(text[index+1:])
		text = text[:index+1+size]
	}
	l.Text = text
	l.justify = justify
	l.shaped = nil
	l.attrs = nil
	l.tabWidth = 0
	l.autospace = nil
	if strings.Contains(text, "\t") {
		l.setTabs()
	}
}

// setTabs is Layout.set_tabs in weasyprint/text/line_break.py.
func (l *TextLayout) setTabs() {
	var width float64
	if n, ok := l.Style.Get("tab_size").(Int); ok {
		layout := newTextLayout(l.Style, l.JustificationSpacing, nil)
		layout.SetText(strings.Repeat(" ", min(int(n), 1<<10)), false)
		line, _, _ := layout.FirstLine()
		width, _ = lineSize(line, l.Style)
		width = math.RoundToEven(width)
	} else if d, ok := l.Style.Get("tab_size").(Dimension); ok {
		width = d.Value
	} else {
		width = num(l.Style.Get("tab_size"))
	}
	// 0 is not handled correctly by Pango
	if width <= 0 {
		width = 1.0 / pangoScale
	}
	l.tabWidth = width
}

// Deactivate is Layout.deactivate in weasyprint/text/line_break.py. It
// frees the shaped text and the style.
func (l *TextLayout) Deactivate() {
	l.Style = nil
	l.shaped = nil
	l.attrs = nil
	l.autospace = nil
}

// Reactivate is Layout.reactivate in weasyprint/text/line_break.py. It sets
// the style again and the text with the justification, for the drawing.
func (l *TextLayout) Reactivate(style *Style) {
	l.setup(style)
	l.SetText(l.Text, true)
}

// shapedText returns the shaped text of the layout.
func (l *TextLayout) shapedText() *shapedText {
	if l.shaped == nil {
		if l.ctx != nil {
			before, after := l.ctx.around(l.Text)
			l.shaped = l.fc.shapeIn(l.Text, before, after, l.Style)
		} else {
			l.shaped = l.fc.shape(l.Text, l.Style)
		}
	}
	return l.shaped
}

// LogAttrs returns the log attributes of the text of the layout, one for
// each rune and one for the end, as pango_layout_get_log_attrs_readonly
// gives them.
//
// Port: only IsLineBreak is set. The layout reads no other attribute, and
// getLogAttrs gives the words.
func (l *TextLayout) LogAttrs() []LogAttr {
	if l.attrs == nil {
		l.attrs = l.fc.lineBreaks(l.Text)
		// Port: Pango has no -ivy-line-break, see tailorWordBreaks.
		if rule := wordLineBreak(l.Style); rule != "" {
			tailorWordBreaks([]rune(l.Text), l.attrs, rule)
		}
		if browserOpenBreaks(l.Style) {
			tailorBrowserBreaks([]rune(l.Text), l.attrs)
		}
	}
	return l.attrs
}

// TextLine is a PangoLayoutLine: the first line of a layout.
type TextLine struct {
	// Length is the length of the line in bytes. A separator of
	// paragraphs that ends the line is not in it.
	Length int
	// Width and Height are the logical extents of the line, in pixels.
	Width, Height float64
	// Ascent is the distance from the top of the line to its baseline,
	// pango_layout_get_baseline of upstream.
	Ascent float64
	// InkTop is the distance from the baseline to the top of the ink of
	// the glyphs, the opposite of the y of the ink extents of Pango.
	InkTop float64
	// ResolvedDirection is the direction of the line: 0 for left to right,
	// 1 for right to left.
	ResolvedDirection int

	layout *TextLayout
	// first and last are the clusters of the line.
	first, last int
	// wrapped is true when the line breaks at an opportunity to break that
	// is not a forced break.
	wrapped bool
}

// textSpacing is the letter spacing and the word spacing of a layout, in
// pixels. The word spacing has the justification spacing when the layout
// justifies.
type textSpacing struct {
	letter, word float64
	// justify is the justification spacing in word.
	justify float64
}

// spacing returns the spacing of the layout. A line reads it once, and not
// for each cluster.
func (l *TextLayout) spacing() textSpacing {
	var sp textSpacing
	if letterSpacing := l.Style.Get("letter_spacing"); !isStr(letterSpacing, "normal") {
		sp.letter = num(letterSpacing)
	}
	sp.word = num(l.Style.Get("word_spacing"))
	if l.justify {
		// Justification is needed when drawing text but is useless
		// during layout, when it can be ignored.
		sp.word += l.JustificationSpacing
		sp.justify = l.JustificationSpacing
	}
	return sp
}

// clusterSpacing returns the spacing after the cluster i: the letter
// spacing, the word spacing after a space, and the space of
// -ivy-text-autospace.
func (l *TextLayout) clusterSpacing(i int, sp textSpacing) float64 {
	c := &l.shaped.clusters[i]
	spacing := sp.letter
	if c.r == ' ' || c.r == ' ' {
		spacing += sp.word
		if i < l.FixedSpaces {
			spacing -= sp.justify
		}
	}
	if l.autospaceAfter(i) {
		// Port: upstream has no text-autospace.
		spacing += l.fontSize * autospaceRatio
	}
	return spacing
}

// advance returns the advance of the cluster i at the position x of the
// line.
func (l *TextLayout) advance(i int, x float64, sp textSpacing) float64 {
	c := &l.shaped.clusters[i]
	if c.r == '\t' && l.tabWidth > 0 {
		next := (math.Floor(x/l.tabWidth+1e-9) + 1) * l.tabWidth
		return next - x
	}
	return l.pixels(c.advance, c.run) + l.clusterSpacing(i, sp)
}

// pixels returns the advance a in em of a glyph or a cluster of the run
// with the index run, in pixels, as gridAdvance rounds it. With
// -ivy-line-normal: browser, the advance takes the scale of FreeType
// (freetypeScale).
func (l *TextLayout) pixels(a float64, run int32) float64 {
	px := a * l.fontSize
	if l.browser && int(run) < len(l.shaped.runs) && run >= 0 {
		px *= freetypeScale(l.fontSize, l.shaped.runs[run].upem)
	}
	return l.gridAdvance(px)
}

// freetypeScale returns the ratio of the advances of FreeType to the exact
// advances, for a face with upem units in its em at the size of size
// pixels. Chromium on Linux takes the advances of the glyphs from
// FreeType, which scales the units of the face with a number of 16.16 bits
// (x_scale of FT_Size_Metrics), rounded. A face of 2048 units at 15px has
// an exact scale, and a face of 1000 units, such as FreeSerif, has a scale
// 7 millionths too large. Chromium rounds up the width of each piece of a
// line to 1/64 pixel (browserWidth), so this error moves a piece whose
// exact width is a whole unit to the next unit. The PDF files of calibre
// show it on page 65 of idpf/epub/accessible-epub-3.epub.
func freetypeScale(size, upem float64) float64 {
	s := math.Round(size * 64)
	if upem <= 0 || s <= 0 {
		return 1
	}
	return math.Round(s*65536/upem) * upem / (s * 65536)
}

// gridAdvance returns an advance in pixels rounded to the nearest multiple
// of the length of -ivy-advance-grid, as PowerPoint rounds the advance of
// each glyph to 1/8 pt before it breaks the lines (D116). It returns the
// advance as it is without the property.
func (l *TextLayout) gridAdvance(advance float64) float64 {
	if l.grid <= 0 {
		return advance
	}
	return math.Round(advance/l.grid) * l.grid
}

// FirstLine is Layout.get_first_line in weasyprint/text/line_break.py. It
// returns the first line of the layout, and the index in bytes of the start
// of the second line, with false when there is no second line.
//
// Port: the line breaks as a line of Pango with the wrap mode
// PANGO_WRAP_WORD, or PANGO_WRAP_CHAR after setWrapChar. The white space at
// the end of the line can go past the width. When no opportunity to break
// fits, the line breaks at the first opportunity after the width.
func (l *TextLayout) FirstLine() (*TextLine, int, bool) {
	s := l.shapedText()
	limit := int64(-1)
	if l.width >= 0 {
		limit = l.width
	}
	// The opportunities to break matter only for a line with a width that
	// does not break at each character.
	var attrs []LogAttr
	if limit >= 0 && !l.wrapChar {
		attrs = l.LogAttrs()
	}
	sp := l.spacing()
	line := &TextLine{layout: l, first: 0, last: 0}
	if isStr(l.Style.Get("direction"), "rtl") {
		line.ResolvedDirection = 1
	}
	l.FirstLineDirection = line.ResolvedDirection

	x := 0.0
	end := len(s.clusters)    // the first cluster after the line
	next, hasNext := 0, false // the byte where the second line starts
	lastBreak := -1           // the last cluster before which the line can break
	overflow := false
	browser := l.Style != nil && isStr(l.Style.Get("line_normal"), "browser")
loop:
	for i := range s.clusters {
		c := &s.clusters[i]
		if isParagraphSeparator(c.r) {
			end, next, hasNext = i, s.end(c), true
			if c.r == '\r' && i+1 < len(s.clusters) && s.clusters[i+1].r == '\n' {
				next = s.end(&s.clusters[i+1])
			}
			break
		}
		canBreak := false
		if i > 0 {
			r := s.runeStart(c)
			canBreak = l.wrapChar || r < len(attrs) && attrs[r].IsLineBreak
		}
		if canBreak {
			if overflow {
				// The line is too long and cannot break before: it breaks
				// at the first opportunity after the width.
				end, next, hasNext = i, s.start(c), true
				line.wrapped = true
				break
			}
			lastBreak = i
		}
		x += l.advance(i, x, sp)
		if isForcedBreak(c.r) {
			end, next, hasNext = i+1, s.end(c), true
			break
		}
		// Port: Pango sums advances in whole units of Pango, and truncates
		// the width. The port sums exact advances, and truncates the sum
		// too, so that a line as wide as the width fits. A browser rounds
		// the text up to its layout unit (browserWidth).
		if limit >= 0 && !overflow && !isWhite(c.r) && pastLimit(x, limit, browser) {
			switch {
			case l.wrapChar && i > 0:
				end, next, hasNext = i, s.start(c), true
				line.wrapped = true
				break loop
			case lastBreak > 0:
				if browser {
					lastBreak = l.breakBeforeIdeographicSpace(lastBreak, attrs)
				}
				end, next, hasNext = lastBreak, s.start(&s.clusters[lastBreak]), true
				line.wrapped = true
				break loop
			}
			overflow = true
		}
	}

	// Port: when the whole text fits but for a final space, the space goes
	// past the width, and Pango gives it no width, as for a wrapped line.
	// Chromium hangs any white space there (measureLineWith).
	if limit >= 0 && !line.wrapped && end == len(s.clusters) && end > 0 &&
		(s.clusters[end-1].r == ' ' || isWhite(s.clusters[end-1].r) && l.Style != nil && isStr(l.Style.Get("line_normal"), "browser")) &&
		int64(math.Floor(x*pangoScale)) > limit {
		line.wrapped = true
	}
	line.last = end
	if end < len(s.clusters) {
		line.Length = s.start(&s.clusters[end])
	} else {
		line.Length = len(l.Text)
	}
	l.measureLineWith(line, sp)
	return line, next, hasNext
}

// breakBeforeIdeographicSpace returns the cluster before which a line
// breaks in a browser, when the line can break before the cluster end.
// White space other than a space (U+0020), such as an ideographic space
// (U+3000), can come before end. If the line can break inside that white
// space, Chromium breaks there and not before end, even when the white
// space fits. The ideographic spaces then start the next line. A paragraph
// of gutenberg/epub/pg24264-images-3.epub starts after a line feed, which
// is a space in an ebook (D127), with two ideographic spaces.
func (l *TextLayout) breakBeforeIdeographicSpace(end int, attrs []LogAttr) int {
	s := l.shaped
	wide := false
	for i := end - 1; i > 0 && isWhite(s.clusters[i].r); i-- {
		wide = wide || s.clusters[i].r != ' '
		if r := s.runeStart(&s.clusters[i]); wide && r < len(attrs) && attrs[r].IsLineBreak {
			return i
		}
	}
	return end
}

// measureLine sets the extents of a line.
func (l *TextLayout) measureLine(line *TextLine) {
	l.shapedText()
	l.measureLineWith(line, l.spacing())
}

// measureLineWith sets the extents of a line, with the spacing of the
// layout. The layout has its shaped text.
func (l *TextLayout) measureLineWith(line *TextLine, sp textSpacing) {
	s := l.shaped
	x := 0.0
	ascent, descent := 0.0, 0.0
	// Port: Pango has no -ivy-line-normal, see browserExtents.
	browser := l.Style != nil && isStr(l.Style.Get("line_normal"), "browser")
	// Port: Pango gives a width of 0 to the final space of a line that it
	// wraps, in zero_line_final_space of pango-layout.c. Without it, words
	// that fill the width exactly break one word too early.
	hang := line.last
	if line.wrapped && line.last > line.first && s.clusters[line.last-1].r == ' ' {
		hang = line.last - 1
	}
	if browser && line.wrapped {
		// Port: Chromium hangs all the white space at the end of a
		// wrapped line, also the ideographic spaces (U+3000) of
		// gutenberg/epub/pg24264-images-3.epub, as CSS Text 3 says.
		for hang > line.first && isWhite(s.clusters[hang-1].r) {
			hang--
		}
	}
	// lastRun is the run of the last cluster, whose metrics are in ascent
	// and descent.
	lastRun := int32(-1)
	for i := line.first; i < line.last; i++ {
		c := &s.clusters[i]
		if i < hang {
			x += l.advance(i, x, sp)
		}
		if c.run != lastRun {
			lastRun = c.run
			run := s.run(c)
			a, d := run.ascent, run.descent
			if browser {
				a, d = browserExtents(a, d, run.gap, l.fontSize)
			}
			ascent, descent = max(ascent, a), max(descent, d)
		}
		line.InkTop = max(line.InkTop, c.inkTop*l.fontSize)
	}
	switch {
	case line.last > line.first:
		// Port: Pango puts the letter spacing between the characters, and
		// not after the last one. lineSize adds it, as upstream does.
		x -= sp.letter
	case browser:
		ascent, descent = browserExtents(s.ascent, s.descent, s.gap, l.fontSize)
	default:
		ascent, descent = s.ascent, s.descent
	}
	line.Width = x
	if browser {
		// browserExtents gives pixels.
		line.Ascent = ascent
		line.Height = ascent + descent
		return
	}
	line.Ascent = ascent * l.fontSize
	line.Height = (ascent + descent) * l.fontSize
}

// browserExtents returns the ascent and the descent in pixels of a face of
// the metrics ascent, descent and gap in em, at the size of size pixels,
// for -ivy-line-normal: browser. Chromium rounds the ascent, the descent
// and the line gap of a font to whole pixels, and its normal line height is
// their sum. Half of the line gap goes above the text, rounded down to a
// whole pixel, and the rest goes below it (browserLeading).
func browserExtents(ascent, descent, gap, size float64) (a, d float64) {
	a, d = math.Round(ascent*size), math.Round(descent*size)
	g := math.Round(gap * size)
	above := browserLeading(g)
	return a + above, d + g - above
}

// browserLeading returns the part of the leading of a line, the line height
// less the ascent and the descent of its font, that Chromium puts above the
// text: half of it, rounded down to a whole pixel. The rest goes below the
// text. A line of Liberation Serif at 15px has a leading of 1px, so its
// baseline is 13px below its top, as calibre shows, and not 13.5px.
func browserLeading(leading float64) float64 {
	return math.Floor(leading / 2)
}

// browserTextExtents returns the space above and below the baseline of a
// text box whose line is m, and true, when its style has
// -ivy-line-normal: browser and a normal line height. Chromium gives such
// a line the metrics of each font that it draws with, so a fallback font
// with a larger ascent or descent, such as a font of Georgian, makes the
// line higher. Pango gives the line the strut of the first font only.
//
// With another line height, Chromium places the text by the ascent and
// the descent of its first font only, and a fallback font does not move
// the line. The CJK text of gutenberg/epub/pg24264-images-3.epub has a
// line height of 1.4em, and its lines are 21px apart in calibre, also
// those with a character of Microsoft YaHei, which is higher than
// Liberation Serif.
func browserTextExtents(style *Style, lineHeight float64, m FirstLineMetrics) (top, bottom float64, ok bool) {
	if !isStr(style.Get("line_normal"), "browser") {
		return 0, 0, false
	}
	_, baseline := strut(style)
	if !isStr(style.Get("line_height"), "normal") {
		return baseline, lineHeight - baseline, true
	}
	return max(baseline, m.Baseline), max(lineHeight-baseline, m.Height-m.Baseline), true
}

// GlyphRun is a run of glyphs of one face of a line, for the drawing.
type GlyphRun struct {
	// Font is the face of the run in the FontDatabase of the
	// configuration, and HasFont is false for a text without fonts.
	Font    svg.FontKey
	HasFont bool
	// Size is the font size, in pixels.
	Size float64
	// WidthScale is the scale of the width of the glyphs of the face, such
	// as 0.82 for Liberation Sans in place of Arial Narrow, or 0 for 1
	// (D110). The advances and the positions of the glyphs include it, and
	// the drawing scales the outlines across with it.
	WidthScale float64
	// Glyphs are the glyphs, from left to right.
	Glyphs []Glyph
}

// Glyph is a glyph of a run.
type Glyph struct {
	// ID is the glyph in the face.
	ID uint32
	// X is the position of the origin of the glyph from the start of the
	// line, and Y its position from the baseline, down, in pixels.
	X, Y float64
	// Advance is the advance of the glyph, with the spacing, in pixels.
	Advance float64
	// Cluster is the byte of the text where the cluster of the glyph
	// starts, and ClusterEnd the byte where it ends.
	Cluster, ClusterEnd int
}

// GlyphRuns returns the glyphs of the line, run by run, from left to right.
//
// Port: the runs are in the logical order of the line, and in the reverse
// order for a line from right to left. upstream draws the runs of Pango,
// which reorders them with the levels of the bidirectional algorithm.
func (line *TextLine) GlyphRuns() []GlyphRun {
	l := line.layout
	s := l.shapedText()
	sp := l.spacing()
	order := make([]int, len(s.runs))
	for i := range order {
		order[i] = i
	}
	if line.ResolvedDirection == 1 {
		slices.Reverse(order)
	}
	var runs []GlyphRun
	x := 0.0
	for _, i := range order {
		run := s.runs[i]
		gr := GlyphRun{Font: run.id, HasFont: run.hasID, Size: l.fontSize, WidthScale: run.widthScale}
		lastCluster := -1
		for j := range run.glyphs {
			g := &run.glyphs[j]
			gc := s.cluster(g)
			if gc < line.first || gc >= line.last {
				continue
			}
			c := &s.clusters[gc]
			if gc != lastCluster && lastCluster >= 0 {
				x += l.clusterSpacing(lastCluster, sp)
			}
			advance := l.pixels(g.advance, int32(i))
			if c.r == '\t' {
				advance = l.advance(gc, x, sp)
			}
			gr.Glyphs = append(gr.Glyphs, Glyph{
				ID: g.id, X: x + g.xOffset*l.fontSize, Y: -g.yOffset * l.fontSize,
				Advance: advance, Cluster: s.start(c), ClusterEnd: s.end(c),
			})
			x += advance
			lastCluster = gc
		}
		if lastCluster >= 0 {
			x += l.clusterSpacing(lastCluster, sp)
		}
		if len(gr.Glyphs) > 0 {
			runs = append(runs, gr)
		}
	}
	return runs
}

// setWrapChar is pango_layout_set_wrap with PANGO_WRAP_CHAR.
func (l *TextLayout) setWrapChar() {
	l.wrapChar = true
}

// logAttrs returns the log attributes of a text: the opportunities to
// break the lines of UAX #14 from the segmenter of go-text, and its words.
//
// Port: Pango tailors the rules for some languages. The port does not.
func logAttrs(text string) []LogAttr {
	// Port: the segmenter and the runes come from logScratch, as the
	// layout reads the attributes of many short texts.
	scratch := logScratch.Get().(*logAttrsScratch)
	defer logScratch.Put(scratch)
	runes := textRunes(&scratch.runes, text, -1)
	attrs := make([]LogAttr, len(runes)+1)
	if len(runes) == 0 {
		return attrs
	}
	seg := &scratch.seg
	if len(runes) > maxScratch {
		// The segmenter keeps its buffers, so a long text gets a segmenter
		// of its own.
		seg = new(segmenter.Segmenter)
	}
	seg.Init(runes)
	setLineBreaks(seg, runes, attrs)
	words := seg.WordIterator()
	for words.Next() {
		word := words.Word()
		attrs[word.Offset].IsWordStart = true
		attrs[word.Offset].IsWordBoundary = true
		end := word.Offset + len(word.Text)
		attrs[end].IsWordEnd = true
		attrs[end].IsWordBoundary = true
	}
	return attrs
}

// logAttrsScratch holds the buffers of logAttrs and of
// getNextBreakPointFromText.
type logAttrsScratch struct {
	seg   segmenter.Segmenter
	runes []rune
	attrs []LogAttr
}

// logScratch holds the logAttrsScratch that no call of logAttrs uses.
var logScratch = sync.Pool{New: func() any { return new(logAttrsScratch) }}

// lineBreaks returns the log attributes of a text with only IsLineBreak
// set, as logAttrs sets it. It reuses the buffers of the configuration.
func (fc *FontConfiguration) lineBreaks(text string) []LogAttr {
	runes := textRunes(&fc.breakRunes, text, -1)
	attrs := make([]LogAttr, len(runes)+1)
	if len(runes) == 0 {
		return attrs
	}
	seg := &fc.breaker
	if len(runes) > maxScratch {
		// The segmenter keeps its buffers, so a long text gets a segmenter
		// of its own.
		seg = new(segmenter.Segmenter)
	}
	seg.Init(runes)
	setLineBreaks(seg, runes, attrs)
	return attrs
}

// setLineBreaks sets IsLineBreak in the attributes of the runes that seg
// holds.
//
// Port: UAX #14 gives Thai, of the class SA, no opportunity to break
// between its words. Pango breaks Thai with libthai, and Chrome with the
// dictionary of ICU. The port breaks it between the words of the
// dictionary of ICU, as Chrome does (D124).
func setLineBreaks(seg *segmenter.Segmenter, runes []rune, attrs []LogAttr) {
	lines := seg.LineIterator()
	for lines.Next() {
		line := lines.Line()
		if end := line.Offset + len(line.Text); end > 0 && end < len(runes) {
			attrs[end].IsLineBreak = true
		}
	}
	tailorSpaceBreaks(runes, attrs)
	thaidict.Breaks(runes, func(i int) { attrs[i].IsLineBreak = true })
}

// tailorSpaceBreaks allows a break after a space and before a closing
// punctuation, an infix separator or a slash: the classes CL, CP, IS and SY
// of UAX #14.
//
// Port: Pango tailors rule LB13 of UAX #14 as its "Example 7" does, so that
// the rule forbids a break before those classes only when no space comes
// before them. go-text follows LB13 as it is. Rule LB14 still holds: no
// break comes after an opening punctuation and its spaces.
func tailorSpaceBreaks(runes []rune, attrs []LogAttr) {
	for i := 1; i < len(runes); i++ {
		if runes[i-1] != ' ' || !isCloseOrInfix(runes[i]) {
			continue
		}
		j := i - 1
		for j >= 0 && runes[j] == ' ' {
			j--
		}
		if j >= 0 && unicode.Is(unicode.Ps, runes[j]) {
			continue
		}
		attrs[i].IsLineBreak = true
	}
}

// isCloseOrInfix reports whether r is of the class CL, CP, IS or SY of
// UAX #14. go-text keeps the classes in an internal package, so the table
// here stands for them.
func isCloseOrInfix(r rune) bool {
	if unicode.Is(unicode.Pe, r) {
		return true
	}
	switch r {
	case ',', '.', ':', ';', '/', '\u037e', '\u0589', '\u060c', '\u060d', '\u07f8', '\u2044',
		'\ufe10', '\ufe13', '\ufe14', '\u3001', '\u3002', '\ufe11', '\ufe12', '\ufe50', '\ufe52',
		'\uff0c', '\uff0e', '\uff61', '\uff64':
		return true
	}
	return false
}

// lineSize is line_size in weasyprint/text/line_break.py. It returns the
// logical width and height of a line, with the letter spacing of the style.
func lineSize(line *TextLine, style *Style) (width, height float64) {
	width, height = line.Width, line.Height
	if letterSpacing := style.Get("letter_spacing"); !isStr(letterSpacing, "normal") {
		width += num(letterSpacing)
	}
	if style != nil && isStr(style.Get("line_normal"), "browser") {
		width = browserWidth(width)
	}
	return width, height
}

// browserWidth returns the width w of a text in pixels as Chromium gives
// it to the line, with -ivy-line-normal: browser: rounded up to its layout
// unit, 1/64 pixel. Chromium rounds up the width of each piece of text of
// a line, the text of one element on one line, and the next piece starts
// there. The PDF files of calibre show it on page 65 of
// idpf/epub/accessible-epub-3.epub on A4: the space before a word of code
// and the last letter of the code are each 1/64 pixel wider than the sum
// of their advances, so the line is 698.03px wide and "to" goes to the
// next line. A sum less than 1/1000 of the unit past a whole unit, which
// the float arithmetic gives, stays at that unit.
func browserWidth(w float64) float64 {
	return math.Ceil(w/layoutUnit-1e-3) * layoutUnit
}

// browserLimit returns the width that a line of text can take in a
// browser, with -ivy-line-normal: browser, where width pixels are left:
// width rounded down to the layout unit of Chromium, 1/64 pixel. A width
// less than 1/1024 pixel below a unit, which the float arithmetic of the
// margins gives, such as 697.9999px on A4, keeps that unit.
func browserLimit(width float64) float64 {
	if math.IsInf(width, 0) || math.IsNaN(width) {
		return width
	}
	return math.Floor(width/layoutUnit+1.0/16) * layoutUnit
}

// pastLimit reports whether a line of the width x in pixels is wider than
// limit, the width of the layout in units of Pango. With browser, the
// width of the text rounds up to the layout unit of Chromium
// (browserWidth), and the limit rounds down to it (browserLimit).
func pastLimit(x float64, limit int64, browser bool) bool {
	if browser {
		return int64(math.Ceil(x/layoutUnit-1e-3)) > limit/(pangoScale*layoutUnit)
	}
	return int64(math.Floor(x*pangoScale)) > limit
}

// FirstLineMetrics is the result of split_first_line in
// weasyprint/text/line_break.py.
type FirstLineMetrics struct {
	// Layout is the layout of the first line.
	Layout *TextLayout
	// Length is the length in UTF-8 bytes of the first line.
	Length int
	// ResumeIndex is the number of UTF-8 bytes to skip for the next line.
	// It can be larger than Length, for a preserved new line. HasResume is
	// false when the whole text fits in one line, the None of upstream.
	ResumeIndex int
	HasResume   bool
	// Width and Height are the size of the first line, in pixels.
	Width, Height float64
	// Baseline is the baseline of the first line, from its top, in pixels.
	Baseline float64
}

// firstLineMetrics is first_line_metrics in weasyprint/text/line_break.py.
func firstLineMetrics(firstLine *TextLine, text string, layout *TextLayout, resumeAt int, hasResume, spaceCollapse bool, style *Style, hyphenated bool, hyphenationCharacter string) FirstLineMetrics {
	length := firstLine.Length
	switch {
	case hyphenated:
		length -= len(hyphenationCharacter)
	case hasResume:
		// Set an infinite width as we don't want to break lines when
		// drawing, the lines have already been split and the size may
		// differ. Rendering is also much faster when no width is set.
		layout.setWidth(-1)

		// Create layout with final text
		firstLineText := text[:min(length, len(text))]

		// Remove trailing spaces if spaces collapse
		if spaceCollapse {
			firstLineText = strings.TrimRight(firstLineText, " ")
		}

		wrapped := firstLine.wrapped
		layout.SetText(firstLineText, false)
		firstLine, _, _ = layout.FirstLine()
		length = firstLine.Length
		if wrapped && (!spaceCollapse || isStr(style.Get("line_normal"), "browser")) && !firstLine.wrapped {
			// Port: the final space of a wrapped line keeps its width of 0
			// when the spaces do not collapse, as in the first layout, and
			// so does the white space that hangs in a browser.
			firstLine.wrapped = true
			layout.measureLine(firstLine)
		}
	}

	width, height := lineSize(firstLine, style)
	baseline := firstLine.Ascent
	layout.Deactivate()
	return FirstLineMetrics{
		Layout: layout, Length: length, ResumeIndex: resumeAt, HasResume: hasResume,
		Width: width, Height: height, Baseline: baseline,
	}
}

// CreateLayout is create_layout in weasyprint/text/line_break.py. It
// returns a layout with the line breaks of Pango. maxWidth is nil for
// None.
func CreateLayout(text string, style *Style, maxWidth *float64, justificationSpacing float64) *TextLayout {
	layout := newTextLayout(style, justificationSpacing, maxWidth)

	// Make sure that max_width * Pango.SCALE == max_width * 1024 fits in a
	// signed integer. Treat bigger values same as None: unconstrained width.
	textWrap := isStrIn(style.Get("white_space"), "normal", "pre-wrap", "pre-line")
	if maxWidth != nil && textWrap && *maxWidth < 1<<21 {
		layout.setWidth(max(0, *maxWidth))
	}

	layout.SetText(text, false)
	return layout
}

// runeLen returns the number of runes of s, len() of a str of Python.
func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

// runeSlice returns s[start:end] of Python, with indexes in runes. A
// negative end is no end.
func runeSlice(s string, start, end int) string {
	i := 0
	startByte, endByte := len(s), len(s)
	if start <= 0 {
		startByte = 0
	}
	for b := range s {
		if i == start {
			startByte = b
		}
		if end >= 0 && i == end {
			endByte = b
			break
		}
		i++
	}
	if startByte > endByte {
		return ""
	}
	return s[startByte:endByte]
}

// SplitFirstLine is split_first_line in weasyprint/text/line_break.py. It
// fits as much as possible of a text in the available width for one line.
// maxWidth is nil for None, an unconstrained width.
//
// Port: upstream takes the context of the layout for the dictionaries of
// the hyphenation. The port takes the patterns of internal/hyphenation,
// which are shared.
func SplitFirstLine(text string, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum bool) FirstLineMetrics {
	return splitFirstLine(text, style, maxWidth, justificationSpacing, isLineStart, minimum, true, nil)
}

// splitFirstLine is SplitFirstLine. With autoHyphens false, the line does
// not hyphenate a word with the patterns of hyphens: auto, because the
// lines before it reach the limit of hyphenate-limit-lines. ctx is the
// context of the text for the shaper, or nil.
func splitFirstLine(text string, style *Style, maxWidth *float64, justificationSpacing float64, isLineStart, minimum, autoHyphens bool, ctx *shapeContext) FirstLineMetrics {
	// See https://www.w3.org/TR/css-text-3/#white-space-property
	whiteSpace := style.Get("white_space")
	textWrap := isStrIn(whiteSpace, "normal", "pre-wrap", "pre-line")
	spaceCollapse := isStrIn(whiteSpace, "normal", "nowrap", "pre-line")

	if maxWidth != nil && isStr(style.Get("line_normal"), "browser") {
		width := browserLimit(*maxWidth)
		maxWidth = &width
	}
	originalMaxWidth := maxWidth
	if !textWrap {
		maxWidth = nil
	}

	// Step #1: Get a draft layout with the first line.
	var layout *TextLayout
	var firstLine *TextLine
	var resumeIndex int
	var hasResume bool
	const ratio = 4 // number that almost always respects char_height / char_width > ratio
	shortText := text
	fontSize := num(style.Get("font_size"))
	if maxWidth != nil && !math.IsInf(*maxWidth, 1) && fontSize != 0 {
		// Try to use a small amount of text to avoid the whole layout. We
		// need at least one line, and one possible line break point on the
		// second line.
		wideText := ""
		if fontSize*ratio > *maxWidth {
			// Trying to find minimum or very small size, let's naively
			// split on spaces and keep one word + one letter.
			if spaceIndex := strings.IndexByte(text, ' '); spaceIndex != -1 {
				// index + space + one letter
				_, size := utf8.DecodeRuneInString(text[spaceIndex+1:])
				shortText = text[:spaceIndex+1+size]
			}
		} else {
			// Use the magic ration and hope that we’ll get the right amount
			// of text.
			n := *maxWidth / fontSize * ratio
			if n < float64(len(text)) {
				shortText = runeSlice(text, 0, int(n))
			}
			wideText = shortWideText(shortText, *maxWidth/fontSize)
		}
		draft := false
		if wideText != "" {
			layout, firstLine, resumeIndex, draft = wideDraft(wideText, style, *maxWidth, justificationSpacing, ctx)
		}
		if draft {
			// The text of the wide characters has the first line and the
			// next line break point, which the step checks below.
			shortText, text, hasResume = wideText, wideText, true
		} else {
			layout = CreateLayout(shortText, style, maxWidth, justificationSpacing)
			layout.ctx = ctx
			if shortText != text {
				// Port: the short text shapes the whole text, which the
				// next lines take their glyphs from (text_shape_slice.go).
				fc := layout.fc
				fc.hint, fc.hintStyle = text, style
				layout.shapedText()
				fc.hint, fc.hintStyle = "", nil
			}
			firstLine, resumeIndex, hasResume = layout.FirstLine()
			if !hasResume && shortText != text {
				// The small amount of text fits in one line, give up and use
				// the whole text.
				shortText = text
				layout.SetText(text, false)
				firstLine, resumeIndex, hasResume = layout.FirstLine()
			} else {
				// If the second line of the short text can break, we have the
				// next line break point required for step #3 in it, drop the
				// end of the text.
				firstLineText := shortText
				if hasResume {
					firstLineText = shortText[:min(resumeIndex, len(shortText))]
				}
				if firstLineText != shortText {
					start, end := runeLen(firstLineText)+1, runeLen(shortText)
					textEndLogAttrs := sliceAttrs(layout.LogAttrs(), start, end)
					if _, ok := getNextBreakPoint(textEndLogAttrs); ok {
						text = shortText
					}
				}
			}
		}
	} else {
		layout = CreateLayout(text, style, originalMaxWidth, justificationSpacing)
		layout.ctx = ctx
		firstLine, resumeIndex, hasResume = layout.FirstLine()
	}

	// Step #2: Don't split lines when it's not needed.
	if maxWidth == nil {
		// The first line can take all the place needed.
		return firstLineMetrics(firstLine, text, layout, resumeIndex, hasResume, spaceCollapse, style, false, "")
	}
	firstLineWidth, _ := lineSize(firstLine, style)
	if !hasResume && firstLineWidth <= *maxWidth {
		// The first line fits in the available width.
		return firstLineMetrics(firstLine, text, layout, resumeIndex, hasResume, spaceCollapse, style, false, "")
	}

	// Step #3: Try to put the first word of the second line on the first
	// line https://mail.gnome.org/archives/gtk-i18n-list/2013-September/msg00006
	// is a good thread related to this problem.
	var firstLineText, secondLineText string
	if firstLineWidth <= *maxWidth {
		// The first line fits but may have been cut too early by Pango.
		cut := len(text)
		if hasResume {
			cut = min(resumeIndex, len(text))
		}
		firstLineText = text[:cut]
		secondLineText = text[cut:]
	} else {
		// The line can't be split earlier, try to hyphenate the first
		// word.
		firstLineText = ""
		secondLineText = text
	}
	breakPoint, hasBreakPoint := 0, false
	if firstLineText != shortText {
		// Find then second line’s first break point.
		start, end := runeLen(firstLineText)+1, runeLen(shortText)
		secondLineLogAttrs := sliceAttrs(layout.LogAttrs(), start, end)
		breakPoint, hasBreakPoint = getNextBreakPoint(secondLineLogAttrs)
	}
	nextWord := secondLineText
	if hasBreakPoint {
		nextWord = runeSlice(secondLineText, 0, breakPoint)
	}
	nextWord = strings.TrimRight(nextWord, " ")
	if nextWord != "" {
		index := breakPoint
		if !hasBreakPoint || breakPoint == 0 {
			index = runeLen(secondLineText) - 1
		}
		if spaceCollapse && runeSlice(secondLineText, index, index+1) == " " {
			// Next word might fit without a space afterwards only try when
			// space collapsing is allowed.
			newFirstLineText := firstLineText + nextWord
			layout.SetText(newFirstLineText, false)
			firstLine, resumeIndex, hasResume = layout.FirstLine()
			if !hasResume {
				if firstLineText != "" {
					// The next word fits in the first line, keep the
					// layout.
					resumeIndex = len(newFirstLineText) + 1
					return firstLineMetrics(firstLine, text, layout, resumeIndex, true, spaceCollapse, style, false, "")
				}
				// Second line is None.
				resumeIndex, hasResume = firstLine.Length+1, true
				if resumeIndex >= len(text) {
					hasResume = false
				}
			}
		}
	} else if firstLineText != "" {
		// We found something on the first line but we did not find a word
		// on the next line, no need to hyphenate, we can keep the current
		// layout.
		return firstLineMetrics(firstLine, text, layout, resumeIndex, hasResume, spaceCollapse, style, false, "")
	}

	// Step #4: Try to hyphenate
	hyphens := style.Get("hyphens")
	hyphenated := false
	const softHyphen = "\u00ad"
	hyphenateCharacter := str(style.Get("hyphenate_character"))

	// Port: the patterns of TeX of internal/hyphenation take the place of
	// pyphen.language_fallback and the dictionaries of Pyphen (D112).
	lang := str(style.Get("lang"))
	dictionary := hyphenation.ForLanguage(lang)
	total, left, right := hyphenateLimitChars(style)

	autoHyphenation, manualHyphenation := false, false
	if !isStr(hyphens, "none") {
		manualHyphenation = strings.Contains(firstLineText+secondLineText, softHyphen)
	}

	// Port: the indexes of the words are in runes, as the indexes of the
	// strings of Python are. The loop sets nextWord, the variable of step
	// #3, as upstream sets next_word.
	nextTextIndex := 0
	// Port: upstream has no hyphenate-limit-lines and no
	// -ivy-hyphenate-caps (D112).
	hyphenateCaps := !isStr(style.Get("hyphenate_caps"), "none")
	if isStr(hyphens, "auto") && dictionary != nil && autoHyphens {
		// Get text until next line break opportunity.
		nextText := secondLineText
		if nextBreakPoint, ok := getNextBreakPointFromText(secondLineText, lang); ok && nextBreakPoint != 0 {
			nextText = runeSlice(nextText, 0, nextBreakPoint)
		}

		// Try all words included in this text.
		for nextText != "" {
			startWord, stopWord, ok := GetNextWordBoundaries(nextText, lang)
			if !ok {
				break
			}
			// We have a word to hyphenate.
			nextWord = runeSlice(nextText, startWord, stopWord)
			if stopWord-startWord >= total && (hyphenateCaps || !allCaps(nextWord)) {
				// This word is long enough.
				firstLineWidth, _ := lineSize(firstLine, style)
				space := *maxWidth - firstLineWidth
				limitZone := usedPercentage(style.Get("hyphenate_limit_zone"), style, *maxWidth)
				if space > limitZone || space < 0 {
					// Available space is worth the try, or the line is
					// even too long to fit: try to hyphenate.
					autoHyphenation = true
					nextTextIndex += startWord
					break
				}
			}

			// This word doesn’t work, try next one.
			nextText = runeSlice(nextText, stopWord, -1)
			nextTextIndex += stopWord
		}
	}

	// Automatic hyphenation opportunities within a word must be ignored if
	// the word contains a conditional hyphen, in favor of the conditional
	// hyphen(s).
	// See https://drafts.csswg.org/css-text-3/#valdef-hyphens-auto
	var dictionaryIterations []string
	if manualHyphenation {
		// Manual hyphenation: check that the line ends with a soft hyphen
		// and add the missing hyphen
		if strings.HasSuffix(firstLineText, softHyphen) {
			// The first line has been split on a soft hyphen
			firstLineText, secondLineText = "", firstLineText
		}
		// Port: upstream tries each soft hyphen of the text, and each try
		// lays out the text again. The port tries at most maxHyphenTries
		// of them.
		for i := len(secondLineText); i > 0 && len(dictionaryIterations) < maxHyphenTries; {
			j := strings.LastIndex(secondLineText[:i], softHyphen)
			if j < 0 {
				break
			}
			dictionaryIterations = append(dictionaryIterations, secondLineText[:j+len(softHyphen)])
			i = j
		}
	} else if autoHyphenation {
		previousWords := runeSlice(secondLineText, 0, nextTextIndex)
		for _, start := range hyphenatedStarts(dictionary, nextWord, left, right) {
			dictionaryIterations = append(dictionaryIterations, previousWords+start)
		}
	}

	var newFirstLineText, hyphenatedFirstLineText string
	if len(dictionaryIterations) > 0 {
		for _, firstWordPart := range dictionaryIterations {
			newFirstLineText = firstLineText + firstWordPart
			hyphenatedFirstLineText = newFirstLineText + hyphenateCharacter
			newLayout := CreateLayout(hyphenatedFirstLineText, style, maxWidth, justificationSpacing)
			newLayout.ctx = ctx
			newFirstLine, _, hasIndex := newLayout.FirstLine()
			newFirstLineWidth, _ := lineSize(newFirstLine, style)
			newSpace := *maxWidth - newFirstLineWidth
			hyphenated = !hasIndex && (newSpace >= 0 || firstWordPart == dictionaryIterations[len(dictionaryIterations)-1])
			if hyphenated {
				layout = newLayout
				firstLine = newFirstLine
				resumeIndex, hasResume = len(newFirstLineText), true
				break
			}
		}

		if !hyphenated && firstLineText == "" {
			// Recreate the layout with no max_width to be sure that we
			// don't break before or inside the hyphenate character
			hyphenated = true
			layout.SetText(hyphenatedFirstLineText, false)
			layout.setWidth(-1)
			firstLine, _, _ = layout.FirstLine()
			resumeIndex, hasResume = len(newFirstLineText), true
			if strings.HasPrefix(text, softHyphen) {
				resumeIndex += len(softHyphen)
			}
		}
	}

	if !hyphenated && strings.HasSuffix(firstLineText, softHyphen) {
		// Recreate the layout with no max_width to be sure that we don't
		// break inside the hyphenate-character string
		hyphenated = true
		hyphenatedFirstLineText = firstLineText + hyphenateCharacter
		layout.SetText(hyphenatedFirstLineText, false)
		layout.setWidth(-1)
		firstLine, _, _ = layout.FirstLine()
		resumeIndex, hasResume = len(firstLineText), true
	}

	// Step 5: Try to break word if it's too long for the line
	overflowWrap := style.Get("overflow_wrap")
	firstLineWidth, _ = lineSize(firstLine, style)
	space := *maxWidth - firstLineWidth
	// If we can break words and the first line is too long
	canBreak := isStr(style.Get("word_break"), "break-all") || (isLineStart &&
		(isStr(overflowWrap, "anywhere") || (isStr(overflowWrap, "break-word") && !minimum)))
	if space < 0 && canBreak {
		// Is it really OK to remove hyphenation for word-break ?
		hyphenated = false
		// TODO: Modify code to preserve W3C condition:
		// "Shaping characters are still shaped as if the word were not
		// broken"
		// The way new lines are processed in this function (one by one
		// with no memory of the last) prevents shaping characters (arabic,
		// for instance) from keeping their shape when wrapped on the next
		// line with pango layout. Maybe insert Unicode shaping characters
		// in text?
		layout.SetText(text, false)
		layout.setWidth(*maxWidth)
		layout.setWrapChar()
		var index int
		var hasIndex bool
		firstLine, index, hasIndex = layout.FirstLine()
		resumeIndex, hasResume = index, true
		if !hasIndex || index == 0 {
			resumeIndex = firstLine.Length
		}
		if resumeIndex >= len(text) {
			hasResume = false
		}
	}

	return firstLineMetrics(firstLine, text, layout, resumeIndex, hasResume, spaceCollapse, style, hyphenated, hyphenateCharacter)
}

// allCaps reports whether the letters of word are all capital letters, a
// word that -ivy-hyphenate-caps: none does not hyphenate. A word without a
// capital letter is not.
func allCaps(word string) bool {
	caps := false
	for _, r := range word {
		switch {
		case unicode.IsUpper(r) || unicode.IsTitle(r):
			caps = true
		case unicode.IsLetter(r):
			return false
		}
	}
	return caps
}

// hyphenateLimitChars returns the minimum number of runes of a word that
// hyphens: auto hyphenates, and of its parts before and after the hyphen,
// from hyphenate-limit-chars.
func hyphenateLimitChars(style *Style) (total, left, right int) {
	total, left, right = 5, 2, 2
	if t, ok := style.Get("hyphenate_limit_chars").(Tuple); ok && len(t) == 3 {
		total, left, right = int(num(t[0])), int(num(t[1])), int(num(t[2]))
	}
	return total, left, right
}

// hyphenatedStarts returns the starts of the word before each point where
// the dictionary hyphenates it, with at least left runes before the point
// and right runes after it, from the longest start to the shortest, as
// Pyphen.iterate gives them.
//
// Port: Pyphen.iterate gives the parts before and after each point, and
// the parts of the points of a dictionary that change the word. The
// patterns of TeX have no such point.
func hyphenatedStarts(dictionary *hyphenation.Dictionary, word string, left, right int) []string {
	length := runeLen(word)
	if length > maxHyphenatedWord {
		return nil
	}
	// Port: Pyphen lowers the case of the word. strings.ToLower can
	// change the number of runes of a word, and unicode.ToLower does not,
	// so that the points are the runes of the word.
	points := dictionary.Points(strings.Map(unicode.ToLower, word))
	var starts []string
	for _, point := range slices.Backward(points) {
		if point >= left && point <= length-right {
			starts = append(starts, runeSlice(word, 0, point))
		}
	}
	return starts
}

// The advances, in em, that shortWideText expects at least of the
// characters, and the runes that it keeps after the first line.
const (
	wideIdeographAdvance = 0.9
	wideKanaAdvance      = 0.75
	widePunctAdvance     = 0.5
	wideNarrowAdvance    = 0.25
	wideTextMargin       = 24
	wideBreakMargin      = 12
)

// minAdvance returns the advance, in em, that shortWideText expects at
// least of a character: 0.9 for an ideograph and a syllable of Hangul, 0.75
// for kana, 0.5 for the punctuation and the forms of CJK, and 0.25, the
// ratio of split_first_line, for the others.
func minAdvance(r rune) float64 {
	switch {
	case r < 0x3000:
		return wideNarrowAdvance
	case r >= 0x3400 && r <= 0x4dbf, r >= 0x4e00 && r <= 0x9fff, r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff, r >= 0x20000 && r <= 0x3ffff:
		return wideIdeographAdvance
	case r >= 0x3041 && r <= 0x30ff && r != 0x30a0 && r != 0x30fb:
		return wideKanaAdvance
	case r <= 0x303f, r >= 0xff01 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6:
		return widePunctAdvance
	}
	return wideNarrowAdvance
}

// shortWideText returns the start of the short text of split_first_line
// that holds the first line, when the characters of the text are wide. width
// is the width of the line, in em. It returns "" when the text is not
// shorter, or when the text has a soft hyphen or a line feed.
//
// Port: upstream lays out as many characters as a line holds when each
// character is a quarter of an em wide. A line of ideographs then lays out
// four times the characters of the line. The port first tries the
// characters that the line holds with the advances of minAdvance, and
// wideTextMargin more. wideDraft keeps this text only when the layout of
// the short text of upstream gives the same results.
func shortWideText(text string, width float64) string {
	if strings.Contains(text, "\u00ad") {
		// The hyphenation reads the soft hyphens of the whole short text.
		return ""
	}
	sum, after := 0.0, 0
	for i, r := range text {
		if r == '\n' {
			// The layout keeps the text up to the line feed, which is in
			// the short text of upstream too.
			return ""
		}
		if sum <= width {
			sum += minAdvance(r)
			continue
		}
		if after++; after > wideTextMargin {
			return text[:i]
		}
	}
	return ""
}

// wideDraft is the draft layout of step #1 of SplitFirstLine with the text
// of shortWideText. ok is false when the text does not have the first line
// and, wideBreakMargin runes before its end, the next line break point.
// Then SplitFirstLine lays out the short text of upstream.
//
// The first line must fit in the width. Then each step of SplitFirstLine
// reads the same characters of this text as of the short text of upstream,
// and the results are the same.
func wideDraft(text string, style *Style, maxWidth, justificationSpacing float64, ctx *shapeContext) (layout *TextLayout, line *TextLine, resume int, ok bool) {
	layout = CreateLayout(text, style, &maxWidth, justificationSpacing)
	layout.ctx = ctx
	line, resume, hasResume := layout.FirstLine()
	if !hasResume || resume >= len(text) {
		return nil, nil, 0, false
	}
	if width, _ := lineSize(line, style); width > maxWidth {
		return nil, nil, 0, false
	}
	start, end := runeLen(text[:resume])+1, runeLen(text)
	point, found := getNextBreakPoint(sliceAttrs(layout.LogAttrs(), start, end))
	if !found || start+point > end-wideBreakMargin {
		return nil, nil, 0, false
	}
	return layout, line, resume, true
}

// sliceAttrs returns attrs[start:end] of Python, with the bounds clamped.
func sliceAttrs(attrs []LogAttr, start, end int) []LogAttr {
	start = min(max(start, 0), len(attrs))
	end = min(max(end, start), len(attrs))
	return attrs[start:end]
}

// fontStyleCacheKey is _font_style_cache_key in
// weasyprint/text/line_break.py.
//
// Port: the style keeps the key, which upstream makes again for each line.
func fontStyleCacheKey(style *Style, includeSize bool) string {
	i, bit := 0, uint8(1)
	if includeSize {
		i, bit = 1, 2
	}
	if style.fontKeysSet&bit != 0 {
		return style.fontKeys[i]
	}
	var key string
	switch from := style.fontKeyFrom(); {
	case from != nil:
		key = fontStyleCacheKey(from, includeSize)
	case includeSize:
		key = fontStyleCacheKey(style, false) +
			ValueString(style.Get("font_size")) + ValueString(style.Get("line_height")) +
			ValueString(style.Get("line_normal"))
	default:
		key = fontKey(style)
	}
	style.fontKeys[i] = key
	style.fontKeysSet |= bit
	return key
}

// fontKeyFrom returns the style whose key of fontStyleCacheKey is the key
// of style, or nil. The properties of the key are inherited. An anonymous
// style and a computed style with inheritFrom take their values from that
// style, unless the style is a copy, whose values the layout sets.
//
// Port: upstream makes the key of each style. The styles of a book share
// most keys.
func (s *Style) fontKeyFrom() *Style {
	switch {
	case s.copied:
		return nil
	case s.kind == kindAnonymous:
		return s.ParentStyle.inheritedFrom()
	case s.kind == kindComputed:
		return s.inheritFrom
	}
	return nil
}

// fontKeyBits returns the bits of Style.fontKeysSet of the keys of
// fontStyleCacheKey that the value of a property changes.
//
// Port: Set and Delete clear only these keys, as the copy of a style that
// sets letter-spacing or line-height keeps its font.
func fontKeyBits(key string) uint8 {
	switch {
	case key == "font_size" || key == "line_height" || key == "line_normal":
		return 2
	case slices.Contains(fontKeyProperties[:], key):
		return 3
	}
	return 0
}

// Strut is strut in weasyprint/text/line_break.py. It returns the used
// value of line-height and the baseline, from the top edge of the line
// height. It satisfies TextMetrics.
func (fc *FontConfiguration) Strut(style *Style) (lineHeight, baseline float64) {
	fontSize := num(style.Get("font_size"))
	if fontSize == 0 {
		return 0, 0
	}

	key := fontStyleCacheKey(style, true)
	// Port: upstream has no -ivy-font-metrics. With 'win', the strut of a
	// line of 'center' of -ivy-line-multiple, the line of a font of East
	// Asia, has the height of an East Asian character. It then takes the
	// face and the metrics of that font (winExtent), as Word gives such a
	// line the metrics of the East Asian font and not those of the Latin
	// font before it, which draws the space.
	text := " "
	if isStr(style.Get("font_metrics"), "win") && lineMultipleHas(style, "center") {
		text = "水"
		key += "\x00ea"
	}
	if result, ok := fc.strutLayouts[key]; ok {
		return result[0], result[1]
	}

	// Port: the spacing does not change the height of the line, and a
	// spacing in lh needs the strut. Upstream recurses until RecursionError
	// for letter-spacing: 1lh.
	measured := style.Copy()
	measured.Set("letter_spacing", String("normal"))
	measured.Set("word_spacing", Int(0))
	layout := newTextLayout(measured, 0, nil)
	layout.fc = fc
	layout.SetText(text, false)
	line, _, _ := layout.FirstLine()
	metrics := firstLineMetrics(line, "", layout, 0, false, false, measured, false, "")
	textHeight, baseline := metrics.Height, metrics.Baseline
	value := style.Get("line_height")
	if isStr(value, "normal") {
		fc.strutLayouts[key] = [2]float64{textHeight, baseline}
		return textHeight, baseline
	}
	switch {
	case checkMath(value):
		lineHeight, _ = percentageFloat(value, style, fontSize)
	case isNumber(value):
		lineHeight = num(value) * fontSize
	default:
		if d, ok := value.(Dimension); ok {
			lineHeight = d.Value
		}
	}
	result := [2]float64{lineHeight, baseline + (lineHeight-textHeight)/2}
	fc.strutLayouts[key] = result
	return result[0], result[1]
}

// characterRatioKey is the key of the cache of character_ratio.
type characterRatioKey struct {
	unit string
	font string
}

// CharacterRatio is character_ratio in weasyprint/text/line_break.py. It
// returns the ratio of the font size that a unit uses. It satisfies
// TextMetrics.
func (fc *FontConfiguration) CharacterRatio(style *Style, unit string) float64 {
	var character string
	switch unit {
	case "ex":
		character = "x"
	case "cap":
		character = "O"
	case "ic":
		character = "水"
	case "ch":
		character = "0"
	default:
		// Port: upstream asserts.
		return 0.5
	}

	cacheKey := characterRatioKey{unit, fontStyleCacheKey(style, false)}
	var cache map[any]any
	if ctx := style.Context(); ctx != nil {
		if ctx.Cache == nil {
			ctx.Cache = map[any]any{}
		}
		cache = ctx.Cache
	}
	if ratio, ok := cache[cacheKey].(float64); ok {
		return ratio
	}

	// Avoid recursion for letter-spacing and word-spacing properties
	style = style.Copy()
	style.Set("letter_spacing", String("normal"))
	style.Set("word_spacing", Int(0))
	// Random big value
	style.Set("font_size", Int(1000))

	layout := newTextLayout(style, 0, nil)
	layout.fc = fc
	layout.SetText(character, false)
	line, _, _ := layout.FirstLine()

	var measure float64
	if unit == "ex" {
		measure = line.InkTop
	} else {
		// Port: upstream compares the character, and not the unit, with
		// 'cap', so cap also measures the logical width.
		measure = line.Width
	}

	// Zero means some kind of failure, fallback is 0.5.
	// We round to try keeping exact values that were altered by Pango.
	ratio := math.Round(measure/1000*1e5) / 1e5
	if ratio == 0 {
		ratio = 0.5
	}
	if cache != nil {
		cache[cacheKey] = ratio
	}
	return ratio
}

// getLogAttrs is get_log_attrs in weasyprint/text/line_break.py.
//
// Port: Pango takes the language. The rules of go-text do not depend on it.
func getLogAttrs(text, _ string) []LogAttr {
	return logAttrs(withoutBidiControls(text))
}

// withoutBidiControls returns the text with a zero width space in the
// place of each bidirectional embedding and override, as get_log_attrs
// in weasyprint/text/line_break.py does.
func withoutBidiControls(text string) string {
	// TODO: this should be removed when bidi is supported
	for _, char := range []string{"\u202a", "\u202b", "\u202c", "\u202d", "\u202e"} {
		text = strings.ReplaceAll(text, char, "\u200b")
	}
	return text
}

// getNextBreakPoint is get_next_break_point in
// weasyprint/text/line_break.py. It returns the index of the first
// attribute that can break a line, and false for None.
func getNextBreakPoint(logAttrs []LogAttr) (int, bool) {
	for i, attr := range logAttrs {
		if attr.IsLineBreak {
			return i, true
		}
	}
	return 0, false
}

// getNextBreakPointFromText is get_next_break_point_from_text in
// weasyprint/text/line_break.py.
//
// Port: the function reads only the opportunities to break, so it does not
// find the words, and it reuses the buffers of logScratch. The layout
// calls it for the letters around each child of a line.
func getNextBreakPointFromText(text, _ string) (int, bool) {
	length := runeLen(text)
	if text == "" || length < 2 {
		return 0, false
	}
	buf := logScratch.Get().(*logAttrsScratch)
	defer logScratch.Put(buf)
	runes := textRunes(&buf.runes, withoutBidiControls(text), -1)
	attrs := scratch(&buf.attrs, len(runes)+1)
	seg := &buf.seg
	if len(runes) > maxScratch {
		// The segmenter keeps its buffers, so a long text gets a segmenter
		// of its own.
		seg = new(segmenter.Segmenter)
	}
	seg.Init(runes)
	setLineBreaks(seg, runes, attrs)
	return getNextBreakPoint(sliceAttrs(attrs, 1, length))
}

// CanBreakText is can_break_text in weasyprint/text/line_break.py. It
// reports whether a line can break inside a text.
func CanBreakText(text, lang string) bool {
	_, ok := getNextBreakPointFromText(text, lang)
	return ok
}

// GetNextWordBoundaries is get_next_word_boundaries in
// weasyprint/text/line_break.py. It returns the start and the end, in
// runes, of the first word of a text, and false for None.
func GetNextWordBoundaries(text, lang string) (start, end int, ok bool) {
	if text == "" || runeLen(text) < 2 {
		return 0, 0, false
	}
	logAttrs := getLogAttrs(text, lang)
	wordStart := 0
	for i, attr := range logAttrs {
		if attr.IsWordEnd {
			return wordStart, i, true
		}
		if attr.IsWordBoundary {
			wordStart = i
		}
	}
	return 0, 0, false
}

// GetLastWordEnd is get_last_word_end in weasyprint/text/line_break.py. It
// returns the end, in runes, of the last word of a text, and false for
// None.
func GetLastWordEnd(text, lang string) (int, bool) {
	length := runeLen(text)
	if text == "" || length < 2 {
		return 0, false
	}
	logAttrs := getLogAttrs(text, lang)
	for i := len(logAttrs) - 1; i >= 0; i-- {
		if j := len(logAttrs) - 1 - i; j > 0 && logAttrs[i].IsWordEnd {
			return length - j, true
		}
	}
	return 0, false
}
