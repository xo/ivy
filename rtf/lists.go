package rtf

import (
	"strings"

	"github.com/xo/ivy/internal/charset"
	"github.com/xo/ivy/internal/wordnum"
)

// This file reads the list table and the list override table of RTF 1.9.1,
// and writes the number or the bullet of each paragraph of a list from
// them, as Word does. Word does not read \listtext, which holds the
// number that the program that wrote the file gave to the paragraph.

// The limits of the lists: the number of the lists and of the overrides,
// the number of the levels of a list, the length of the text of a level,
// and the number of the control words of the characters of a level.
const (
	maxLists      = 4096
	maxLevels     = 9
	maxLevelText  = 64
	maxLevelWords = 64
)

// listLevel is a level of a list.
type listLevel struct {
	nfc   int
	start int
	// follow is what follows the number: 0 for a tab, 1 for a space and 2
	// for nothing.
	follow int
	// legal is set when the numbers of the other levels are decimal in
	// the number of the level, and noRestart when the level does not
	// start again after a level above it.
	legal, noRestart bool
	// length is the number of the characters of the text of the level,
	// from its first byte, and text the parts of its text, which a
	// placeholder from 0 to 8 for the number of a level ends.
	length int
	text   []levelPart
	// font is the font of the text, from \f, or -1, and words the control
	// words of the properties of its characters.
	font  int
	words []token
}

// levelPart is a part of the text of a level: bytes in the code page of
// its font, or a character of \u.
type levelPart struct {
	bytes []byte
	r     rune
}

// rtfList is a list of the list table.
type rtfList struct {
	id     int
	levels []*listLevel
}

// listOverride is an override of the list override table, which the
// paragraphs name with \ls. starts holds the first numbers of the levels
// that it starts again, from \listoverridestartat, formats the levels
// whose format it changes, from \listoverrideformat, and used is set once
// a paragraph used it.
type listOverride struct {
	list    int
	starts  map[int]int
	formats map[int]*listLevel
	used    bool
	// level is the level of the current \lfolevel, or -1. startAt and
	// format are set by \listoverridestartat and \listoverrideformat in
	// it.
	level   int
	startAt bool
	format  bool
}

// levelAt returns the level k of the list l, with the format of the
// override o, if o changes it.
func (o *listOverride) levelAt(l *rtfList, k int) *listLevel {
	if f := o.formats[k]; f != nil {
		return f
	}
	return l.levels[k]
}

// listTable holds the lists of a document, the overrides by \ls, and the
// counters of each list by its id.
type listTable struct {
	lists     map[int]*rtfList
	overrides map[int]*listOverride
	counts    map[int]*[maxLevels]int
	started   map[int]*[maxLevels]bool
	// list, level and override are the list, the level and the override
	// that the tables define now.
	list     *rtfList
	level    *listLevel
	override *listOverride
	// overrideID is the \ls of the current override.
	overrideID int
}

// newListTable returns an empty list table.
func newListTable() *listTable {
	return &listTable{
		lists: map[int]*rtfList{}, overrides: map[int]*listOverride{},
		counts: map[int]*[maxLevels]int{}, started: map[int]*[maxLevels]bool{},
	}
}

// listDestination handles a control word of the list tables that starts a
// group. It returns false for another control word.
func (c *converter) listDestination(s *state, w string) bool {
	lt := c.lists
	switch w {
	case "list":
		lt.override = nil
		lt.list, lt.level = nil, nil
		if len(lt.lists) < maxLists {
			lt.list = &rtfList{}
		}
	case "listlevel":
		lt.level = nil
		if o := lt.override; o != nil {
			// The level of an override is a new format of the level with
			// \listoverrideformat. Else only its \levelstartat counts.
			if o.format && o.level >= 0 && o.level < maxLevels {
				lt.level = &listLevel{start: 1, font: -1}
				if o.formats == nil {
					o.formats = map[int]*listLevel{}
				}
				o.formats[o.level] = lt.level
			}
			return true
		}
		if lt.list == nil || len(lt.list.levels) >= maxLevels {
			s.dest = destSkip
			return true
		}
		lt.level = &listLevel{start: 1, font: -1}
		lt.list.levels = append(lt.list.levels, lt.level)
	case "leveltext":
		if lt.level == nil || lt.level.text != nil {
			s.dest = destSkip
			return true
		}
		lt.level.text = []levelPart{}
		s.dest = destLevelText
	case "listoverride":
		lt.list, lt.level = nil, nil
		lt.override, lt.overrideID = nil, 0
		if len(lt.overrides) < maxLists {
			lt.override = &listOverride{level: -1}
		}
	case "lfolevel":
		lt.level = nil
		if o := lt.override; o != nil {
			o.level++
			o.startAt, o.format = false, false
		}
	case "levelnumbers", "listname", "liststylename", "listpicture":
		s.dest = destSkip
	default:
		return false
	}
	return true
}

// listWord handles a control word of the list tables.
func (c *converter) listWord(t token) {
	lt := c.lists
	if o := lt.override; o != nil {
		switch t.word {
		case "listid":
			o.list = t.param
		case "ls":
			if t.param > 0 && lt.overrides[t.param] == nil {
				lt.overrideID = t.param
				lt.overrides[t.param] = o
			}
		case "listoverridestartat":
			o.startAt = true
		case "listoverrideformat":
			o.format = true
		case "levelstartat":
			// the first number of the level of an \lfolevel, or of the
			// level of its new format with \listoverridestartat
			if o.level >= 0 && o.level < maxLevels && (lt.level == nil || o.startAt) {
				if o.starts == nil {
					o.starts = map[int]int{}
				}
				o.starts[o.level] = t.param
			}
		}
		if lt.level == nil || t.word == "listid" || t.word == "ls" {
			return
		}
	}
	if t.word == "listid" && lt.list != nil {
		lt.list.id = t.param
		if _, ok := lt.lists[t.param]; !ok {
			lt.lists[t.param] = lt.list
		}
		return
	}
	l := lt.level
	if l == nil {
		return
	}
	switch t.word {
	case "levelnfc", "levelnfcn":
		l.nfc = t.param
	case "levelstartat":
		l.start = t.param
	case "levelfollow":
		l.follow = t.param
	case "levellegal":
		l.legal = !t.hasParam || t.param != 0
	case "levelnorestart":
		l.noRestart = !t.hasParam || t.param != 0
	case "f":
		l.font = t.param
		fallthrough
	default:
		if t.word != "u" && t.word != "uc" && len(l.words) < maxLevelWords {
			l.words = append(l.words, t)
		}
	}
}

// levelText adds text of \leveltext to the current level. The first byte
// is the number of its characters.
func (c *converter) levelText(b []byte, r rune) {
	l := c.lists.level
	if l == nil || len(l.text) >= maxLevelText {
		return
	}
	if len(l.text) == 0 && l.length == 0 && len(b) > 0 {
		l.length = int(b[0]) + 1
		b = b[1:]
		if len(b) == 0 {
			return
		}
	}
	if b != nil {
		l.text = append(l.text, levelPart{bytes: append([]byte(nil), b...)})
		return
	}
	l.text = append(l.text, levelPart{r: r})
}

// levelRunes returns the characters of the text of the level l, without
// the count at its start, with the placeholders of the numbers as the
// characters from 0 to 8.
func (c *converter) levelRunes(l *listLevel) []rune {
	font := l.font
	if font < 0 {
		font = c.docFont
	}
	label := c.fontCodePage(font)
	var out []rune
	for _, p := range l.text {
		if p.bytes == nil {
			r := p.r
			if label == "symbol" && r >= 0xf020 && r <= 0xf0ff {
				r = symbolRune(r - 0xf000)
			}
			out = append(out, r)
			continue
		}
		b := p.bytes
		for len(b) > 0 {
			// a byte below a space is a placeholder or a control, and
			// the bytes between them decode in the code page of the font
			i := 0
			for i < len(b) && b[i] >= 0x20 {
				i++
			}
			if i > 0 {
				out = append(out, []rune(c.decodeLabel(b[:i], label))...)
			}
			if i < len(b) {
				out = append(out, rune(b[i]))
				i++
			}
			b = b[i:]
		}
	}
	if n := l.length - 1; n >= 0 && n < len(out) {
		out = out[:n]
	} else if i := strings.LastIndexByte(string(out), ';'); i >= 0 {
		out = []rune(string(out)[:i])
	}
	return out
}

// decodeLabel decodes bytes of text in the encoding label, or in the
// symbols of the font Symbol for "symbol".
func (c *converter) decodeLabel(b []byte, label string) string {
	if label == "symbol" {
		var sb strings.Builder
		for _, ch := range b {
			sb.WriteRune(symbolRune(rune(ch)))
		}
		return sb.String()
	}
	text, ok := charset.Decode(b, label)
	if !ok {
		text, _ = charset.Decode(b, "windows-1252")
	}
	return text
}

// listMarker counts the paragraph of s in its list, and gives it the
// marker that Word draws, from the list table. The number of a paragraph
// with \listtext takes the properties of the characters of its first run.
// A bullet of \listtext stays. A paragraph without \listtext takes the
// properties of the characters of its mark, with those of its level.
func (c *converter) listMarker(s *state) {
	t := s.target
	text, lvl, ok := c.listNumber(s.par)
	if !ok {
		return
	}
	if t.marker != "" && (lvl.nfc == wordnum.Bullet || lvl.nfc == wordnum.None) {
		return
	}
	chr := t.markerChr
	if t.marker == "" {
		tmp := &state{dest: destSkip, chr: s.chr, uc: 1}
		for _, w := range lvl.words {
			c.charWord(tmp, w)
		}
		chr = tmp.chr
		chr.hidden = false
		t.markerAt = min(t.floats, t.para.Len())
	}
	if strings.TrimSpace(text) == "" {
		t.marker = ""
		return
	}
	run := &target{}
	c.addText(&state{dest: destText, chr: chr, target: run, uc: 1}, text)
	c.flushRun(run)
	html := run.para.String()
	switch lvl.follow {
	case 0:
		html += "\t"
	case 1:
		html += " "
	}
	t.marker = html
}

// listNumber counts a paragraph with the properties p in its list, and
// returns the text of its number and its level. It returns false for a
// paragraph out of a list, and for a list that the tables do not hold.
func (c *converter) listNumber(p paraProps) (string, *listLevel, bool) {
	lt := c.lists
	if p.list <= 0 {
		return "", nil, false
	}
	o := lt.overrides[p.list]
	if o == nil {
		return "", nil, false
	}
	l := lt.lists[o.list]
	if l == nil || len(l.levels) == 0 {
		return "", nil, false
	}
	counts, started := lt.counts[o.list], lt.started[o.list]
	if counts == nil {
		counts, started = &[maxLevels]int{}, &[maxLevels]bool{}
		lt.counts[o.list], lt.started[o.list] = counts, started
	}
	if !o.used {
		// the first paragraph of an override starts its levels again
		o.used = true
		for k, v := range o.starts {
			counts[k], started[k] = v-1, true
		}
	}
	ilvl := min(p.level, len(l.levels)-1)
	lvl := o.levelAt(l, ilvl)
	if started[ilvl] {
		counts[ilvl]++
	} else {
		counts[ilvl], started[ilvl] = lvl.start, true
	}
	for k := ilvl + 1; k < len(l.levels); k++ {
		if !o.levelAt(l, k).noRestart {
			started[k] = false
		}
	}
	var b strings.Builder
	for _, r := range c.levelRunes(lvl) {
		if r >= maxLevels {
			b.WriteRune(r)
			continue
		}
		k := int(r)
		if k >= len(l.levels) {
			continue
		}
		n := counts[k]
		if !started[k] {
			n = o.levelAt(l, k).start
		}
		nfc := o.levelAt(l, k).nfc
		if lvl.legal {
			nfc = wordnum.Decimal
		}
		b.WriteString(wordnum.Format(n, nfc))
	}
	return b.String(), lvl, true
}
