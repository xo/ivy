package pub

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/xo/ivy/internal/drawingml"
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

// listBullet is the id of the block of the bullet character in the block
// of the list of a paragraph.
const listBullet = 0x01

// The characters of the text of a story with a meaning of their own.
const (
	chParagraph = 0x0D
	chLine      = 0x0B
	chTab       = 0x09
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
	fonts     []string
	// colors are the colors of the text, each an OfficeArtCOLORREF.
	colors []uint32
	// cells maps the id of the story of a table to the ends of the text of
	// its cells, in code units from the start of the story.
	cells map[int][]int
}

// readQuill reads the stream Quill/QuillSub/CONTENTS. It returns nil if the
// stream has no text.
func readQuill(data []byte, maxParts int) *quillDoc {
	bits, err := quill.AllBits(data, maxParts)
	if err != nil {
		return nil
	}
	q := &quillDoc{cells: make(map[int][]int)}
	textStart := -1
	var lengths, ids []int
	var tcd []*quill.Bit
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
	for _, b := range tcd {
		// the number of a TCD is the number of its story
		if b.OptA < len(q.stories) {
			q.cells[q.stories[b.OptA].id] = cellEnds(b.Data)
		}
	}
	return q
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

// fontNames reads the names of the fonts from the part FONT: the number of
// the fonts after 4 bytes, then after 12 more bytes the offset of each font
// from the byte 20. A font has the length of its name in 2 bytes, then the
// name in UTF-16.
func fontNames(b []byte) []string {
	if len(b) < 20 {
		return nil
	}
	n := int(le.Uint32(b[4:]))
	var names []string
	for i := 0; i < n && 20+4*i+4 <= len(b); i++ {
		off := 20 + int(le.Uint32(b[20+4*i:]))
		if off < 0 || off+2 > len(b) {
			names = append(names, "")
			continue
		}
		l := int(le.Uint16(b[off:]))
		if off+2+2*l > len(b) {
			names = append(names, "")
			continue
		}
		u := make([]uint16, l)
		for j := range u {
			u[j] = le.Uint16(b[off+2+2*j:])
		}
		names = append(names, strings.TrimRight(string(utf16.Decode(u)), "\x00"))
	}
	return names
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
		if size < 4 || at+size > len(b) {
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
}

// flag reports whether a block of the type of a flag is set. The type 0x08
// clears it and the type 0x0A sets it.
func flag(b contents.Block) bool {
	return b.Type&0x02 != 0
}

// runStyle sets the fields of s that the blocks props give.
func (ts *textStyle) runStyle(s *drawingml.RunStyle, props []byte) {
	for b := range contents.Blocks(props) {
		switch b.ID {
		case charBold:
			s.Bold.Set(flag(b))
		case charItalic:
			s.Italic.Set(flag(b))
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
			if flag(b) {
				s.Caps.Set("small")
			}
		case charAllCaps:
			if flag(b) {
				s.Caps.Set("all")
			}
		case charFont:
			if i, ok := fontIndex(b); ok && i < len(ts.q.fonts) && ts.q.fonts[i] != "" {
				s.Latin.Set(ts.q.fonts[i])
			}
		case charColor:
			for c := range b.Children() {
				if c.ID == 0x00 {
					ts.setColor(s, int(c.Value))
					break
				}
			}
		case charBareColor:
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
// first block of its list fontLatin.
func fontIndex(b contents.Block) (int, bool) {
	for c := range b.Children() {
		if c.ID != fontLatin {
			continue
		}
		for v := range c.Children() {
			return int(v.Value), true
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
			s.Bullet.Set(listBulletOf(b))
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
// paragraph: a character, or a number when the list gives no character.
func listBulletOf(b contents.Block) drawingml.Bullet {
	for c := range b.Children() {
		if c.ID == listBullet && c.Value != 0 && c.Value < 0x110000 {
			r := rune(c.Value)
			if r == 0xB7 {
				// the bullet of the font Symbol
				r = '•'
			}
			return drawingml.Bullet{Kind: drawingml.BulletChar, Char: string(r)}
		}
	}
	return drawingml.Bullet{Kind: drawingml.BulletNumber, Scheme: "arabicPeriod", Start: 1}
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
	flush := func() {
		if cur != nil && len(text) > 0 {
			cur.Runs = append(cur.Runs, drawingml.Run{Text: string(utf16.Decode(text)), Style: runStyle})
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
			if len(q.charStyle) > 0 {
				ts.runStyle(&base, q.charStyle[0])
			}
			if k > 0 && k < len(q.charStyle) {
				ts.runStyle(&base, q.charStyle[k])
			}
			runProps = nil
			runStyle = base
		}
		cp := propsAt(q.charRuns, i)
		if !slices.Equal(cp, runProps) || len(text) == 0 && len(cur.Runs) == 0 {
			flush()
			runProps = cp
			runStyle = base
			ts.runStyle(&runStyle, cp)
		}
		switch c := q.units[i]; c {
		case chParagraph:
			flush()
			cur.End = runStyle
			cur = nil
		case chLine:
			flush()
			cur.Runs = append(cur.Runs, drawingml.Run{Break: true, Style: runStyle})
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
	}
	return paras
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
