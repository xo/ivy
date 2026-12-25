package pub

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/ebook"
	"github.com/xo/ivy/pub/internal/contents"
	"github.com/xo/ivy/pub/internal/quill"
)

var le = binary.LittleEndian

// The ids of the blocks of the format of a run of text in Quill. The files
// of the corpus show them, and libmspub names them.
const (
	charBold      = 0x02
	charItalic    = 0x03
	charSize      = 0x0C
	charSuperSub  = 0x0F
	charSmallCaps = 0x13
	charAllCaps   = 0x14
	charUnderline = 0x1E
	charSpacing   = 0x1B
	charTracking  = 0x1F
	charFont      = 0x24
	charColor     = 0x44
	charBareColor = 0x2E
)

// The ids of the blocks of the format of a paragraph in Quill.
const (
	paraAlign       = 0x04
	paraFirstIndent = 0x0C
	paraLeftIndent  = 0x0D
	paraRightIndent = 0x0E
	paraSpaceBefore = 0x12
	paraSpaceAfter  = 0x13
	paraStyle       = 0x19
	paraLineSpacing = 0x34
	paraList        = 0x57
	paraTabs        = 0x32
)

// The ids of the blocks of the tab stops of a paragraph: the array of the
// stops, and the position of a stop in EMUs.
const (
	tabsStops   = 0x28
	tabPosition = 0x00
	// maxTabs is the number of the tab stops of a paragraph that the
	// package reads.
	maxTabs = 64
)

// The ids of the blocks in the block of the list of a paragraph: the
// numbering of the list, and its bullet character.
const (
	listNumbering = 0x00
	listBullet    = 0x01
)

// paraListStart is the id of the block of a paragraph that gives the first
// number of a list that starts again.
const paraListStart = 0x15

// The numberings of a list. They are values of MSONFC of [MS-DOC]: the
// files of the corpus give 0x17 to a list of bullets, and 0xFF to a
// paragraph without a list, as MSONFC does.
const (
	nfcArabic      = 0x00
	nfcUpperRoman  = 0x01
	nfcLowerRoman  = 0x02
	nfcUpperLetter = 0x03
	nfcLowerLetter = 0x04
	nfcArabicLZ    = 0x16
	nfcBullet      = 0x17
	nfcNone        = 0xFF
)

// numberSchemes maps a numbering of a list to the scheme of drawingml.
// Publisher ends a number with a period by default. An ordinal, a number
// in words and any other numbering take arabic numbers.
var numberSchemes = map[uint32]string{
	nfcArabic:      "arabicPeriod",
	nfcUpperRoman:  "romanUcPeriod",
	nfcLowerRoman:  "romanLcPeriod",
	nfcUpperLetter: "alphaUcPeriod",
	nfcLowerLetter: "alphaLcPeriod",
	nfcArabicLZ:    "arabicPeriod",
}

// The characters of the text of a story with a meaning of their own.
const (
	chParagraph = 0x0D
	chLine      = 0x0B
	chTab       = 0x09
	// chNewLine breaks the line too. Publisher draws an empty line for it
	// before the end of a paragraph, as after "mind map." of
	// poi/pub/sample-newsletter.pub and "exhibition of portraits." of
	// poi/pub/sample-brochure.pub.
	chNewLine = 0x0A
	// chField holds the place of a field in the text, such as the
	// number of the page.
	chField = '#'
)

// charField is the id of the block of the format of a run that marks a
// field. The low byte of its value is the kind of the field. The files of
// the corpus show the kinds fieldPage, in "Page #" of
// poi/pub/sample-newsletter.pub, and fieldLink, before the text of each
// hyperlink of poi/pub/sample3.pub. Publisher draws the number of the page
// for the first, and nothing for the second.
const (
	charField = 0x00
	fieldPage = 0x05
	fieldLink = 0x06
)

// defaultTab is the distance between two default tab stops, in points:
// half an inch, as Publisher puts them.
const defaultTab = 36

// fmtRun is a run of the text with one format: the end of the run, in code
// units of the whole text, and the blocks of its format.
type fmtRun struct {
	end   int
	props []byte
}

// story is the range of a story in the text.
type story struct {
	id         int
	start, end int
}

// quillDoc is the text of a publication and its formats, from the stream
// Quill/QuillSub/CONTENTS.
type quillDoc struct {
	units     []uint16
	stories   []story
	charRuns  []fmtRun
	paraRuns  []fmtRun
	charStyle [][]byte
	paraStyle [][]byte
	fonts     []quillFont
	// colors are the colors of the text, each an OfficeArtCOLORREF.
	colors []uint32
	// cells maps the id of the story of a table to the ends of the text of
	// its cells, in code units from the start of the story.
	cells map[int][]int
	// hyphens maps the id of a story to its hyphenation.
	hyphens map[int]hyphenation
}

// hyphenation is the hyphenation of a story: whether Publisher hyphenates
// its lines, and its hyphenation zone in points.
type hyphenation struct {
	on   bool
	zone float64
}

// readQuill reads the stream Quill/QuillSub/CONTENTS, with maxParts parts
// of maxBytes bytes in all at most. It returns nil if the stream has no
// text.
func readQuill(data []byte, maxParts int, maxBytes int64) *quillDoc {
	bits, err := quill.AllBits(data, maxParts, maxBytes)
	if err != nil {
		return nil
	}
	q := &quillDoc{cells: make(map[int][]int)}
	textStart := -1
	var lengths, ids []int
	var tcd []*quill.Bit
	var mcld []byte
	for _, b := range bits {
		switch b.ThingType {
		case "TEXT":
			if b.Text != nil && textStart < 0 {
				q.units, textStart = b.Text.Units(), b.DataOffset
			}
		case "STRS":
			lengths = storyLengths(b.Data)
		case "SYID":
			ids = storyIDs(b.Data)
		case "STSH":
			if b.OptA == 1 {
				q.charStyle, q.paraStyle = styleSheet(b.Data)
			}
		case "FONT":
			q.fonts = fontNames(b.Data)
		case "PL  ":
			q.colors = textColors(b.Data)
		case "TCD ":
			tcd = append(tcd, b)
		case "MCLD":
			mcld = b.Data
		}
	}
	if textStart < 0 {
		return nil
	}
	for _, b := range bits {
		switch b.ThingType {
		case "FDPC":
			q.charRuns = append(q.charRuns, fdp(b.Data, textStart)...)
		case "FDPP":
			q.paraRuns = append(q.paraRuns, fdp(b.Data, textStart)...)
		}
	}
	at := 0
	for i, n := range lengths {
		if i >= len(ids) || at+n > len(q.units) || n < 0 {
			break
		}
		q.stories = append(q.stories, story{id: ids[i], start: at, end: at + n})
		at += n
	}
	q.hyphens = storyHyphens(mcld, q.stories)
	for _, b := range tcd {
		// the number of a TCD is the number of its story
		if b.OptA < len(q.stories) {
			q.cells[q.stories[b.OptA].id] = cellEnds(b.Data)
		}
	}
	return q
}

// The blocks of the settings of a story in the part MCLD.
const (
	// mcldHyphenate is the flag of the hyphenation of the story.
	mcldHyphenate = 0x00
	// mcldHyphenZone is the hyphenation zone of the story in EMUs.
	mcldHyphenZone = 0x01
)

// storyHyphens reads the hyphenation of the stories from the part MCLD:
// the number of the stories, the number of their indexes, the indexes in 4
// bytes each, then an entry for each story in the order of stories. An
// entry is a list of blocks with the settings of the story, the number of
// its frames in 4 bytes, and a list of blocks for each frame. The flag of
// the hyphenation has the type 0x0A when the story hyphenates and 0x02 when
// it does not, as poi/pub/sample-newsletter.pub and poi/pub/60685.pub show.
// The zone is 0.25 inches, the default of Publisher, in the files of the
// corpus.
func storyHyphens(b []byte, stories []story) map[int]hyphenation {
	if len(b) < 8 {
		return nil
	}
	n, m := int(le.Uint32(b)), int(le.Uint32(b[4:]))
	if m < 0 || m > (len(b)-8)/4 {
		return nil
	}
	hs := make(map[int]hyphenation)
	at := 8 + 4*m
	for i := 0; i < n && i < len(stories); i++ {
		settings := contents.List(b, at)
		if settings == nil {
			break
		}
		at += 4 + len(settings)
		h := hyphenation{on: true, zone: defaultHyphenZone}
		for blk := range contents.Blocks(settings) {
			switch blk.ID {
			case mcldHyphenate:
				h.on = flag(true, blk)
			case mcldHyphenZone:
				if v := float64(blk.Int()) / emuPerPoint; v >= 0 && v < 1000 {
					h.zone = v
				}
			}
		}
		hs[stories[i].id] = h
		if at+4 > len(b) {
			break
		}
		frames := int(le.Uint32(b[at:]))
		at += 4
		for range min(frames, len(b)) {
			f := contents.List(b, at)
			if f == nil {
				break
			}
			at += 4 + len(f)
		}
	}
	return hs
}

// defaultHyphenZone is the hyphenation zone of Publisher, 0.25 inches in
// points.
const defaultHyphenZone = 18

// storyHyphenation returns the hyphenation of the story id. A story that
// the part MCLD does not give hyphenates with the default zone, as a new
// text box of Publisher does.
func (ts *textStyle) storyHyphenation(id int) hyphenation {
	if h, ok := ts.q.hyphens[id]; ok {
		return h
	}
	return hyphenation{on: true, zone: defaultHyphenZone}
}

// storyLengths reads the lengths of the stories, in code units, from the
// part STRS: the number of the stories, the size of a header after 4
// bytes, then the lengths.
func storyLengths(b []byte) []int {
	if len(b) < 8 {
		return nil
	}
	n := int(le.Uint32(b))
	at := 4 + int(le.Uint32(b[4:]))
	var ls []int
	for i := 0; i < n && at >= 0 && at+4 <= len(b); i++ {
		ls = append(ls, int(le.Uint32(b[at:])))
		at += 4
	}
	return ls
}

// storyIDs reads the ids of the stories from the part SYID: 4 bytes, the
// number of the ids, then the ids.
func storyIDs(b []byte) []int {
	if len(b) < 8 {
		return nil
	}
	n := int(le.Uint32(b[4:]))
	var ids []int
	for i := 0; i < n && 8+4*i+4 <= len(b); i++ {
		ids = append(ids, int(le.Uint32(b[8+4*i:])))
	}
	return ids
}

// cellEnds reads the ends of the text of the cells of a table from a part
// TCD: the number of the cells less one, then after 12 bytes the end of
// each cell, before the character that ends it.
func cellEnds(b []byte) []int {
	if len(b) < 4 {
		return nil
	}
	n := int(le.Uint32(b)) + 1
	var ends []int
	for i := 0; i < n && 12+4*i+4 <= len(b); i++ {
		ends = append(ends, int(le.Uint32(b[12+4*i:])))
	}
	return ends
}

// fdp reads a page of formats of runs, FDPC or FDPP: the number of the
// runs in 2 bytes, 6 bytes, the end of each run as an offset in the
// stream, then the offset of the format of each run in the page, in 2
// bytes, or 0 for a run without a format. textStart is the offset of the
// text in the stream.
func fdp(b []byte, textStart int) []fmtRun {
	if len(b) < 8 {
		return nil
	}
	n := int(le.Uint16(b))
	if 8+6*n > len(b) {
		return nil
	}
	runs := make([]fmtRun, 0, n)
	for i := range n {
		end := (int(le.Uint32(b[8+4*i:])) - textStart) / 2
		off := int(le.Uint16(b[8+4*n+2*i:]))
		var props []byte
		if off > 0 {
			props = contents.List(b, off)
		}
		runs = append(runs, fmtRun{end: end, props: props})
	}
	return runs
}

// styleSheet reads the formats of the styles from the second part STSH:
// the number of the formats after 4 bytes, then after 12 more bytes the
// offset of each format from the byte 20. A format has 2 bytes, then the
// blocks. The formats of a style come in pairs: the format of its
// characters, then of its paragraphs.
func styleSheet(b []byte) (chars, paras [][]byte) {
	if len(b) < 20 {
		return nil, nil
	}
	n := int(le.Uint32(b[4:]))
	for i := 0; i < n && 20+4*i+4 <= len(b); i++ {
		off := 20 + int(le.Uint32(b[20+4*i:])) + 2
		props := contents.List(b, off)
		if i%2 == 0 {
			chars = append(chars, props)
		} else {
			paras = append(paras, props)
		}
	}
	return chars, paras
}

// quillFont is a font of the part FONT: its name, and its family, as the
// family of a LOGFONT of Windows gives it (FF_ROMAN is 1, FF_SWISS 2,
// FF_MODERN 3, FF_SCRIPT 4 and FF_DECORATIVE 5), or 0 when the part does
// not give it.
type quillFont struct {
	name   string
	family byte
}

// The families of the fonts of the part FONT, as a LOGFONT of Windows
// gives them. The files of the corpus show them: Times New Roman, Garamond
// and Rockwell Condensed are roman, and Tahoma and Franklin Gothic Book are
// swiss.
const (
	familyRoman  = 1
	familySwiss  = 2
	familyModern = 3
)

// fontNames reads the fonts from the part FONT: the number of the fonts
// after 4 bytes, then after 12 more bytes the offset of each font from the
// byte 20. A font has the length of its name in 2 bytes, the name in
// UTF-16, 2 bytes, then the family of the font and its pitch in a byte
// each.
func fontNames(b []byte) []quillFont {
	if len(b) < 20 {
		return nil
	}
	n := int(le.Uint32(b[4:]))
	var fonts []quillFont
	for i := 0; i < n && 20+4*i+4 <= len(b); i++ {
		off := 20 + int(le.Uint32(b[20+4*i:]))
		if off < 0 || off+2 > len(b) {
			fonts = append(fonts, quillFont{})
			continue
		}
		l := int(le.Uint16(b[off:]))
		end := off + 2 + 2*l
		if end > len(b) {
			fonts = append(fonts, quillFont{})
			continue
		}
		u := make([]uint16, l)
		for j := range u {
			u[j] = le.Uint16(b[off+2+2*j:])
		}
		f := quillFont{name: strings.TrimRight(string(utf16.Decode(u)), "\x00")}
		if end+3 < len(b) {
			f.family = b[end+2]
		}
		fonts = append(fonts, f)
	}
	return fonts
}

// textColors reads the colors of the text from the part "PL  ": the
// number of the colors, 8 bytes, then a list of blocks for each color. The
// block 1 of a list is the color.
func textColors(b []byte) []uint32 {
	if len(b) < 12 {
		return nil
	}
	n := int(le.Uint32(b))
	var cs []uint32
	at := 12
	for i := 0; i < n && at+4 <= len(b); i++ {
		size := int(le.Uint32(b[at:]))
		// size > len(b)-at, because the sum can overflow an int of 32 bits
		if size < 4 || size > len(b)-at {
			break
		}
		v, _ := contents.ReadProps(b[at+4 : at+size]).Value(0x01)
		cs = append(cs, v)
		at += size
	}
	return cs
}

// textStyle turns the formats of Quill into the styles of drawingml, with
// the fonts and the colors of the publication.
type textStyle struct {
	q *quillDoc
	// color resolves an OfficeArtCOLORREF of the text.
	color func(v uint32) drawingml.RGBA
	// faces resolves the fonts of the text, or is nil to take their names
	// as they are.
	faces *fontFaces
	// page is the number of the page of the text, from 1, or 0 when it is
	// not known.
	page int
	// bare resolves the color that a run of Publisher 98 gives itself,
	// or is nil. A run of a later version gives the index of a color of
	// the part PL.
	bare func(v uint32) drawingml.RGBA
	// old98 reports the text of a publication of Publisher 98.
	old98 bool
}

// font returns the face of the font i of the part FONT, and false for a
// font that the part does not name.
func (ts *textStyle) font(i int) (fontFace, bool) {
	if i < 0 || i >= len(ts.q.fonts) || ts.q.fonts[i].name == "" {
		return fontFace{}, false
	}
	if ts.faces == nil {
		return fontFace{family: ts.q.fonts[i].name}, true
	}
	return ts.faces.face(i, ts.q.fonts[i]), true
}

// defaultFace returns the face of a run without a font.
func (ts *textStyle) defaultFace() fontFace {
	if ts.faces == nil {
		return fontFace{}
	}
	return ts.faces.defaultFace()
}

// runFace returns the face of the font of the blocks props, and false when
// props give no font that the part FONT names.
func (ts *textStyle) runFace(props []byte) (fontFace, bool) {
	b, ok := contents.ReadProps(props)[charFont]
	if !ok {
		return fontFace{}, false
	}
	i, ok := ts.fontIndex(b)
	if !ok {
		return fontFace{}, false
	}
	return ts.font(i)
}

// The limits of the tracking of a run, as a fraction of the normal spacing
// of its characters. Publisher gives 0 to 600 percent.
const (
	minTracking = 0
	maxTracking = 6
)

// trackingOf returns the tracking of the blocks props, as a fraction of the
// normal spacing of the characters, and false when props do not give it.
// The block holds tenths of a percent: 1250 is the Very Loose tracking of
// 125 percent.
func trackingOf(props []byte) (float64, bool) {
	v, ok := contents.ReadProps(props).Value(charTracking)
	if !ok {
		return 0, false
	}
	t := float64(v&0xFFFF) / 1000
	if t < minTracking || t > maxTracking {
		return 0, false
	}
	return t, true
}

// track adds the tracking t of a run in the face fc to the spacing of its
// characters. Publisher adds t - 1 times the average width of the
// characters of the font to each character: 0.68 points to "PAGE 2" in
// Franklin Gothic Demi Cond of 8 points, with the tracking of 125 percent,
// in poi/pub/sample-newsletter.pub, and 0.58 points to "May 23" in Arial
// Narrow of 13.56 points and 0.84 points to "Portraits" in Georgia Bold
// of 13.56 points, with 112.5 percent, in poi/pub/sample-brochure.pub. ivy
// takes the average width of the face that it draws.
func track(s *drawingml.RunStyle, fc fontFace, t float64) {
	size := s.Size.Or(0)
	if t == 1 || fc.avg <= 0 || size <= 0 {
		return
	}
	s.Spacing.Set(s.Spacing.Or(0) + (t-1)*fc.avg*size)
}

// The bits of the type of a block of a flag of a run, such as bold. A
// block whose type has typeAbsolute sets the flag to typeOn: the type 0x0A
// sets it and 0x08 clears it. A block without typeAbsolute toggles the
// flag of the style when it has typeOn: the type 0x02 makes a run of a
// bold style regular, as "Hindsight" of poi/pub/sample-brochure.pub shows.
const (
	typeOn       = 0x02
	typeAbsolute = 0x08
)

// flag returns the value of the flag of a run that the block b gives, over
// the value cur of the style of the run.
func flag(cur bool, b contents.Block) bool {
	on := b.Type&typeOn != 0
	if b.Type&typeAbsolute != 0 {
		return on
	}
	return cur != on
}

// runStyle sets the fields of s that the blocks props give.
func (ts *textStyle) runStyle(s *drawingml.RunStyle, props []byte) {
	for b := range contents.Blocks(props) {
		switch b.ID {
		case charBold:
			s.Bold.Set(flag(s.Bold.Or(false), b))
		case charItalic:
			s.Italic.Set(flag(s.Italic.Or(false), b))
		case charSize:
			if v := float64(int32(b.Value)) / 12700; v > 0 && v < 4000 {
				s.Size.Set(v)
			}
		case charUnderline:
			s.Underline.Set(b.Value&0xFF != 0)
		case charSuperSub:
			switch b.Value {
			case 1:
				s.Baseline.Set(0.33)
			case 2:
				s.Baseline.Set(-0.25)
			}
		case charSmallCaps:
			if flag(s.Caps.Or("") == "small", b) {
				s.Caps.Set("small")
			} else if s.Caps.Or("") == "small" {
				s.Caps.Set("none")
			}
		case charAllCaps:
			if flag(s.Caps.Or("") == "all", b) {
				s.Caps.Set("all")
			} else if s.Caps.Or("") == "all" {
				s.Caps.Set("none")
			}
		case charFont:
			if i, ok := ts.fontIndex(b); ok {
				if fc, ok := ts.font(i); ok && fc.family != "" {
					s.Latin.Set(fc.family)
					s.Generic.Set(fc.generic)
					if fc.bold {
						s.Bold.Set(true)
					}
				}
			}
		case charSpacing:
			// the spacing in EMUs, such as 2.5 points in "Striving to
			// Achieve" of poi/pub/sample-newsletter.pub
			if v := float64(int32(b.Value)) / 12700; v > -100 && v < 100 {
				s.Spacing.Set(v)
			}
		case charColor:
			for c := range b.Children() {
				if c.ID == 0x00 {
					ts.setColor(s, int(c.Value))
					break
				}
			}
		case charBareColor:
			if ts.bare != nil {
				s.Paint.Set(drawingml.Solid(ts.bare(b.Value)))
				break
			}
			ts.setColor(s, int(b.Value))
		}
	}
}

// setColor sets the color of the text to the color i of the part PL.
func (ts *textStyle) setColor(s *drawingml.RunStyle, i int) {
	if i < 0 || i >= len(ts.q.colors) || ts.color == nil {
		return
	}
	s.Paint.Set(drawingml.Solid(ts.color(ts.q.colors[i])))
}

// fontLatin is the id of the list of the font of the Latin script in the
// block of fonts of a format. The other lists give the fonts of the other
// scripts. The files of the corpus show it: a run in a font of the Latin
// script sets this list, and a run that only sets the font of another
// script does not.
const fontLatin = 0x02

// fontIndex returns the index of the Latin font of a block of fonts: the
// first block of its list fontLatin. Publisher 98 gives the index of the
// font of each script in a block of 2 bytes instead of a list, and its id
// is the id of the list times 8 (poi/pub/sample98.pub). Only the text of
// Publisher 98 reads that block.
func (ts *textStyle) fontIndex(b contents.Block) (int, bool) {
	for c := range b.Children() {
		switch {
		case c.ID == fontLatin && c.IsContainer():
			for v := range c.Children() {
				return int(v.Value), true
			}
		case c.ID == fontLatin<<3 && !c.IsContainer() && ts.old98:
			return int(c.Value), true
		}
	}
	return 0, false
}

// paraStyleOf sets the fields of s that the blocks props give.
func paraStyleOf(s *drawingml.ParaStyle, props []byte) {
	for b := range contents.Blocks(props) {
		switch b.ID {
		case paraAlign:
			switch b.Value & 0xFF {
			case 1:
				s.Align.Set("r")
			case 2:
				s.Align.Set("ctr")
			case 6:
				s.Align.Set("just")
			default:
				s.Align.Set("l")
			}
		case paraFirstIndent:
			s.Indent.Set(float64(int32(b.Value)) / 12700)
		case paraLeftIndent:
			s.MarL.Set(float64(int32(b.Value)) / 12700)
		case paraRightIndent:
			s.MarR.Set(float64(int32(b.Value)) / 12700)
		case paraSpaceBefore:
			s.SpaceBefore.Set(drawingml.Spacing{Points: true, Pt: float64(int32(b.Value)) / 12700})
		case paraSpaceAfter:
			s.SpaceAfter.Set(drawingml.Spacing{Points: true, Pt: float64(int32(b.Value)) / 12700})
		case paraList:
			start, ok := contents.ReadProps(props).Value(paraListStart)
			if !ok || start < 1 || start > 32767 {
				start = 1
			}
			s.Bullet.Set(listBulletOf(b, int(start)))
		case paraTabs:
			if tabs := tabStops(b); len(tabs) > 0 {
				s.Tabs.Set(tabs)
			}
		case paraLineSpacing:
			v := b.Value
			switch {
			case v&1 != 0:
				// points, in eighths of an EMU
				s.LineSpacing.Set(drawingml.Spacing{Points: true, Pt: float64(v-1) / 8 / 12700})
			case v&2 != 0:
				// lines, as the EMUs of a line of a font of 96 points
				s.LineSpacing.Set(drawingml.Spacing{Pct: float64(v-2) / 12700 / 96})
			}
		}
	}
}

// tabStops returns the tab stops of the block of the tab stops of a
// paragraph, as stops to the left.
func tabStops(b contents.Block) []drawingml.TabStop {
	var tabs []drawingml.TabStop
	for c := range b.Children() {
		if c.ID != tabsStops {
			continue
		}
		for e := range c.Children() {
			for v := range e.Children() {
				if v.ID == tabPosition && len(tabs) < maxTabs {
					tabs = append(tabs, drawingml.TabStop{Pos: float64(int32(v.Value)) / 12700, Align: "l"})
				}
			}
		}
	}
	return tabs
}

// listBulletOf returns the bullet of the block of the list of a
// paragraph: a character, a number of its numbering from start, or no
// bullet for the numbering nfcNone.
func listBulletOf(b contents.Block, start int) drawingml.Bullet {
	nfc := uint32(nfcArabic)
	for c := range b.Children() {
		switch c.ID {
		case listNumbering:
			nfc = c.Value
		case listBullet:
			if c.Value == 0 || c.Value >= 0x110000 {
				continue
			}
			r := rune(c.Value)
			if r == 0xB7 {
				// the bullet of the font Symbol
				r = '•'
			}
			return drawingml.Bullet{Kind: drawingml.BulletChar, Char: string(r)}
		}
	}
	switch scheme, ok := numberSchemes[nfc]; {
	case nfc == nfcNone || nfc == nfcBullet:
		return drawingml.Bullet{Kind: drawingml.BulletNone}
	case ok:
		return drawingml.Bullet{Kind: drawingml.BulletNumber, Scheme: scheme, Start: start}
	}
	return drawingml.Bullet{Kind: drawingml.BulletNumber, Scheme: "arabicPeriod", Start: start}
}

// propsAt returns the blocks of the format of the run of runs that holds
// the code unit i, or nil.
func propsAt(runs []fmtRun, i int) []byte {
	k, _ := slices.BinarySearchFunc(runs, i+1, func(r fmtRun, t int) int {
		if r.end < t {
			return -1
		}
		if r.end > t {
			return 1
		}
		return 0
	})
	if k < len(runs) {
		return runs[k].props
	}
	return nil
}

// styleIndex returns the style of the format of a paragraph, from 0.
func styleIndex(props []byte) int {
	if v, ok := contents.ReadProps(props).Value(paraStyle); ok {
		return int(v)
	}
	return 0
}

// paragraphs returns the paragraphs of the text from the code unit start to
// end of the whole text.
func (ts *textStyle) paragraphs(start, end int) []drawingml.Paragraph {
	q := ts.q
	var paras []drawingml.Paragraph
	var cur *drawingml.Paragraph
	var text []uint16
	var runStyle drawingml.RunStyle
	var runProps []byte
	var base drawingml.RunStyle
	// baseFace and baseTrack are the face and the tracking of the style of
	// the paragraph, and face and tracking those of the run. lines holds
	// the line of each paragraph, from the face of its first run with
	// text, or else of its end.
	var baseFace, face fontFace
	var baseTrack, tracking float64
	var lines []float64
	lineSet := false
	flush := func() {
		if cur != nil && len(text) > 0 {
			cur.Runs = append(cur.Runs, drawingml.Run{Text: string(utf16.Decode(text)), Style: runStyle})
			if !lineSet {
				lines[len(lines)-1], lineSet = face.line, true
			}
		}
		text = text[:0]
	}
	for i := start; i < end && i < len(q.units); i++ {
		if cur == nil {
			pp := propsAt(q.paraRuns, i)
			k := styleIndex(pp)
			paras = append(paras, drawingml.Paragraph{})
			cur = &paras[len(paras)-1]
			cur.Style.DefTab.Set(defaultTab)
			if k < len(q.paraStyle) {
				paraStyleOf(&cur.Style, q.paraStyle[k])
			}
			paraStyleOf(&cur.Style, pp)
			base = drawingml.RunStyle{}
			baseFace, baseTrack = ts.defaultFace(), 1
			for j, props := range q.charStyle {
				if j > 0 && j != k {
					continue
				}
				ts.runStyle(&base, props)
				if fc, ok := ts.runFace(props); ok {
					baseFace = fc
				}
				if t, ok := trackingOf(props); ok {
					baseTrack = t
				}
			}
			lines = append(lines, 0)
			lineSet = false
			runProps = nil
			runStyle = base
		}
		cp := propsAt(q.charRuns, i)
		if !slices.Equal(cp, runProps) || len(text) == 0 && len(cur.Runs) == 0 {
			flush()
			runProps = cp
			runStyle = base
			ts.runStyle(&runStyle, cp)
			face, tracking = baseFace, baseTrack
			if fc, ok := ts.runFace(cp); ok {
				face = fc
			}
			if t, ok := trackingOf(cp); ok {
				tracking = t
			}
			track(&runStyle, face, tracking)
		}
		switch c := q.units[i]; c {
		case chParagraph:
			flush()
			cur.End = runStyle
			if !lineSet {
				lines[len(lines)-1] = face.line
			}
			cur = nil
		case chLine, chNewLine:
			flush()
			cur.Runs = append(cur.Runs, drawingml.Run{Break: true, Style: runStyle})
		case chField:
			text = ts.field(text, cp)
		default:
			if c < 0x20 && c != chTab {
				continue
			}
			text = append(text, c)
		}
	}
	flush()
	if cur != nil {
		cur.End = runStyle
		if !lineSet {
			lines[len(lines)-1] = face.line
		}
	}
	for i := range paras {
		setLineFactor(&paras[i], lines[i])
	}
	return paras
}

// field appends to text the character chField of a run with the format
// props: the number of the page for a field of the page, nothing for the
// mark of a hyperlink, and the character itself otherwise.
func (ts *textStyle) field(text []uint16, props []byte) []uint16 {
	v, ok := contents.ReadProps(props).Value(charField)
	switch {
	case ok && v&0xFF == fieldPage && ts.page > 0:
		for _, r := range strconv.Itoa(ts.page) {
			text = append(text, uint16(r))
		}
		return text
	case ok && v&0xFF == fieldLink:
		return text
	}
	return append(text, chField)
}

// setLineFactor sets the height of a line of single spacing of the
// paragraph p to the line of the font of its first run with text, as
// drawingml takes the size of the paragraph from that run. A line of 0
// leaves the line of drawingml.
func setLineFactor(p *drawingml.Paragraph, line float64) {
	if line > 0 {
		p.Style.LineFactor.Set(line)
	}
}

// charLocale is the id of the block of the format of a run that gives the
// language of its text as an LCID, as libmspub reads it.
const charLocale = 0x12

// defaultLang is the language of a text whose runs give none: the
// language of Publisher on the Windows VM of the review.
const defaultLang = "en-US"

// lang returns the language of the text from the code unit start to end
// of the whole text, as a tag of BCP 47: the language of its first run
// that gives one, or else of the first style that gives one, or else
// defaultLang.
func (ts *textStyle) lang(start, end int) string {
	langOf := func(props []byte) string {
		v, ok := contents.ReadProps(props).Value(charLocale)
		if !ok {
			return ""
		}
		return ebook.LCIDLanguage(v)
	}
	// a run holds the code units before its end, and the runs go in the
	// order of their ends
	for _, r := range ts.q.charRuns {
		if r.end <= start {
			continue
		}
		if l := langOf(r.props); l != "" {
			return l
		}
		if r.end >= end {
			break
		}
	}
	for _, props := range ts.q.charStyle {
		if l := langOf(props); l != "" {
			return l
		}
	}
	return defaultLang
}

// storyLang returns the language of the story id, as lang does.
func (ts *textStyle) storyLang(id int) string {
	for _, s := range ts.q.stories {
		if s.id == id {
			return ts.lang(s.start, s.end)
		}
	}
	return defaultLang
}

// storyText returns the paragraphs of the story id, and false if the
// publication has no such story.
func (ts *textStyle) storyText(id int) ([]drawingml.Paragraph, bool) {
	for _, s := range ts.q.stories {
		if s.id == id {
			return ts.paragraphs(s.start, s.end), true
		}
	}
	return nil, false
}
