package sheet

import (
	"math"
	"strings"
	"unicode"

	"github.com/xo/okage/svg"
	"github.com/xo/okage/typesetting/di"
	gofont "github.com/xo/okage/typesetting/font"
	"github.com/xo/okage/typesetting/language"
	"github.com/xo/okage/typesetting/shaping"
	"golang.org/x/image/math/fixed"

	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// calibriWidths are the advances of the characters of Calibri from U+0020
// to U+017F, in units of 1/2048 of the size of the font: ASCII, Latin-1
// and Latin Extended-A. Carlito, which has the metrics of Calibri, gives
// them. The controls from U+007F to U+009F and the soft hyphen are 0.
var calibriWidths = [0x180 - 0x20]uint16{
	463, 667, 821, 1020, 1038, 1464, 1397, 452, 621, 621, 1020, 1020, 511, 627, 517, 791,
	1038, 1038, 1038, 1038, 1038, 1038, 1038, 1038, 1038, 1038, 548, 548, 1020, 1020, 1020, 949,
	1831, 1185, 1114, 1092, 1260, 1000, 941, 1292, 1276, 516, 653, 1064, 861, 1751, 1322, 1356,
	1058, 1378, 1112, 941, 998, 1314, 1162, 1822, 1063, 998, 959, 628, 791, 628, 1020, 1020,
	596, 981, 1076, 866, 1076, 1019, 625, 964, 1076, 470, 490, 931, 470, 1636, 1076, 1080,
	1076, 1076, 714, 801, 686, 1076, 925, 1464, 887, 927, 809, 644, 943, 644, 1020, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	463, 667, 1020, 1038, 1020, 1038, 1020, 1020, 804, 1709, 824, 1049, 1020, 0, 1038, 807,
	694, 1020, 688, 685, 598, 1126, 1200, 517, 629, 504, 865, 1049, 1303, 1375, 1383, 949,
	1185, 1185, 1185, 1185, 1185, 1185, 1563, 1092, 1000, 1000, 1000, 1000, 516, 516, 516, 516,
	1279, 1322, 1356, 1356, 1356, 1356, 1356, 1020, 1359, 1314, 1314, 1314, 1314, 998, 1058, 1080,
	981, 981, 981, 981, 981, 981, 1583, 866, 1019, 1019, 1019, 1019, 470, 470, 470, 470,
	1076, 1076, 1080, 1080, 1080, 1080, 1080, 1020, 1084, 1076, 1076, 1076, 1076, 927, 1076, 927,
	1185, 981, 1185, 981, 1185, 981, 1092, 866, 1092, 866, 1092, 866, 1092, 866, 1260, 1164,
	1279, 1130, 1000, 1019, 1000, 1019, 1000, 1019, 1000, 1019, 1000, 1019, 1292, 964, 1292, 964,
	1292, 964, 1292, 964, 1276, 1076, 1344, 1091, 516, 470, 516, 470, 516, 470, 516, 470,
	516, 470, 1170, 960, 653, 490, 1064, 931, 931, 861, 470, 861, 470, 866, 540, 1118,
	765, 880, 507, 1322, 1076, 1322, 1076, 1322, 1076, 1186, 1287, 1076, 1356, 1080, 1356, 1080,
	1356, 1080, 1775, 1740, 1112, 714, 1112, 714, 1112, 714, 941, 801, 941, 801, 941, 801,
	941, 801, 998, 686, 998, 708, 998, 700, 1314, 1076, 1314, 1076, 1314, 1076, 1314, 1076,
	1314, 1076, 1314, 1076, 1822, 1464, 998, 927, 998, 959, 809, 959, 809, 959, 809, 497,
}

// arialWidths are the advances of the characters of Arial from U+0020 to
// U+017F, in units of 1/2048 of the size of the font, as calibriWidths.
// Liberation Sans, which has the metrics of Arial, gives them.
var arialWidths = [0x180 - 0x20]uint16{
	569, 569, 727, 1139, 1139, 1821, 1366, 391, 682, 682, 797, 1196, 569, 682, 569, 569,
	1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, 569, 569, 1196, 1196, 1196, 1139,
	2079, 1366, 1366, 1479, 1479, 1366, 1251, 1593, 1479, 569, 1024, 1366, 1139, 1706, 1479, 1593,
	1366, 1593, 1479, 1366, 1251, 1479, 1366, 1933, 1366, 1366, 1251, 569, 569, 569, 961, 1139,
	682, 1139, 1139, 1024, 1139, 1139, 569, 1139, 1139, 455, 455, 1024, 455, 1706, 1139, 1139,
	1139, 1139, 682, 1024, 569, 1139, 1024, 1479, 1024, 1024, 1024, 684, 532, 684, 1196, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	569, 682, 1139, 1139, 1139, 1139, 532, 1139, 682, 1509, 758, 1139, 1196, 0, 1509, 1131,
	819, 1124, 682, 682, 682, 1180, 1100, 682, 682, 682, 748, 1139, 1708, 1708, 1708, 1251,
	1366, 1366, 1366, 1366, 1366, 1366, 2048, 1479, 1366, 1366, 1366, 1366, 569, 569, 569, 569,
	1479, 1479, 1593, 1593, 1593, 1593, 1593, 1196, 1593, 1479, 1479, 1479, 1479, 1366, 1366, 1251,
	1139, 1139, 1139, 1139, 1139, 1139, 1821, 1024, 1139, 1139, 1139, 1139, 569, 569, 569, 569,
	1139, 1139, 1139, 1139, 1139, 1139, 1139, 1124, 1251, 1139, 1139, 1139, 1139, 1024, 1139, 1024,
	1366, 1139, 1366, 1139, 1366, 1139, 1479, 1024, 1479, 1024, 1479, 1024, 1479, 1024, 1479, 1259,
	1479, 1139, 1366, 1139, 1366, 1139, 1366, 1139, 1366, 1139, 1366, 1139, 1593, 1139, 1593, 1139,
	1593, 1139, 1593, 1139, 1479, 1139, 1479, 1139, 569, 569, 569, 569, 569, 569, 569, 455,
	569, 569, 1505, 909, 1024, 455, 1366, 1024, 1024, 1139, 455, 1139, 455, 1139, 597, 1139,
	684, 1139, 455, 1479, 1139, 1479, 1139, 1479, 1139, 1237, 1481, 1139, 1593, 1139, 1593, 1139,
	1593, 1139, 2048, 1933, 1479, 682, 1479, 682, 1479, 682, 1366, 1024, 1366, 1024, 1366, 1024,
	1366, 1024, 1251, 569, 1251, 768, 1251, 569, 1479, 1139, 1479, 1139, 1479, 1139, 1479, 1139,
	1479, 1139, 1479, 1139, 1933, 1479, 1366, 1024, 1366, 1251, 1024, 1251, 1024, 1251, 1024, 455,
}

// TextWidth returns the width in points of the text s in Calibri of the
// size size, the default font of Excel, without kerning. A character past
// the table of Calibri takes 0.5 of the size, a combining mark 0, and a
// wide character of East Asia the whole size. A format that does not lay
// out its text measures text with it.
func TextWidth(s string, size float64) float64 {
	return textWidth(&calibriWidths, s, size)
}

// ArialTextWidth returns the width in points of the text s in Arial or
// Liberation Sans of the size size, as TextWidth does for Calibri. A
// format that does not lay out its text, such as csv for the widths of its
// columns, measures text with it.
func ArialTextWidth(s string, size float64) float64 {
	return textWidth(&arialWidths, s, size)
}

// widthFunc returns the function that measures a text in the font family
// family: ArialTextWidth for Arial, Helvetica and the fonts of the same
// metrics, and TextWidth for the other fonts. Arial is about a tenth wider
// than Calibri, so a text of Arial wraps into more lines.
func widthFunc(family string) func(string, float64) float64 {
	if isArial(family) {
		return ArialTextWidth
	}
	return TextWidth
}

// isArial reports whether the font family family has the metrics of Arial.
func isArial(family string) bool {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "arial", "helvetica", "liberation sans", "arimo":
		return true
	}
	return false
}

// textWidth returns the width in points of the text s of the size size,
// with the advances of widths from U+0020 to U+017F.
func textWidth(widths *[0x180 - 0x20]uint16, s string, size float64) float64 {
	units := 0
	for _, r := range s {
		units += runeUnits(widths, r)
	}
	return float64(units) * size / 2048
}

// runeUnits returns the advance of r in units of 1/2048 of the size of the
// font, with the advances of widths from U+0020 to U+017F.
func runeUnits(widths *[0x180 - 0x20]uint16, r rune) int {
	switch {
	case r >= 0x20 && r < 0x180:
		return int(widths[r-0x20])
	case r >= 0x300 && r <= 0x36f, r == 0x200b, r == 0xfeff:
		// combining marks and characters without a width
		return 0
	case fontdb.IsCJK(r) && (r < 0xff61 || r > 0xffdc):
		// the half-width forms are half as wide
		return 2048
	case r >= 0x180:
		return 1024
	}
	return 0
}

// Measure measures text in Arial or Liberation Sans as ArialTextWidth
// does, and measures a character past U+017F with the advance of a face of
// a font database: the face of the family when it draws the character, then
// the face of the fallback family, and else the face that Covering finds,
// which the layout draws it with too. A character that no face draws takes
// the width that ArialTextWidth gives it. A Measure is not safe for
// concurrent use.
type Measure struct {
	db    *svg.FontDatabase
	first int
	// base is the face of the family, and hasBase is set when db holds it.
	base    svg.FontKey
	hasBase bool
	// fallback is the face of the fallback family, and hasFallback is set
	// when db holds it.
	fallback    svg.FontKey
	hasFallback bool
	faces       map[svg.FontKey]*font.Face
	// ems holds the advance of each character past U+017F, in ems, or -1
	// for a character that no face draws.
	ems map[rune]float64
	// shaped holds whether the shaper measures a character in the face of
	// the fallback family (shapes).
	shaped map[rune]bool
	// shapeFace is the face of the fallback family for the shaper, and
	// shapeDone is set when shapeFace was read.
	shapeFace *gofont.Face
	shapeDone bool
	shaper    shaping.HarfbuzzShaper
	runes     []rune
}

// NewMeasure returns a Measure for the family of db, whose first faces
// come from the font files of a program (fontdb.Load). The family fallback,
// or "", draws the characters that family does not draw, before the face
// that Covering finds. A nil db gives the widths of ArialTextWidth.
func NewMeasure(db *svg.FontDatabase, first int, family, fallback string) *Measure {
	m := &Measure{
		db:     db,
		first:  first,
		faces:  make(map[svg.FontKey]*font.Face),
		ems:    make(map[rune]float64),
		shaped: make(map[rune]bool),
	}
	if db != nil {
		m.base, m.hasBase = fontdb.Find(db, family, 400, false)
		if fallback != "" {
			m.fallback, m.hasFallback = fontdb.Find(db, fallback, 400, false)
		}
	}
	return m
}

// ArialTextWidth returns the width in points of the text s of the size
// size.
func (m *Measure) ArialTextWidth(s string, size float64) float64 {
	units := 0.0
	for _, r := range s {
		units += m.units(r)
	}
	return units * size / 2048
}

// PixelTextWidth returns the width in points of the text s as LibreOffice
// measures the text of a cell on the screen: each character is a whole
// number of pixels wide in a font of ppem pixels to the em, and a pixel is
// pixel points wide. A word of a complex script, such as Arabic, that the
// face of the family does not draw is shaped in the face of the fallback
// family, as LibreOffice shapes it in its fallback font, and each of its
// glyphs is a whole number of pixels wide.
func (m *Measure) PixelTextWidth(s string, ppem, pixel float64) float64 {
	px := 0.0
	run := m.runes[:0]
	for _, r := range s {
		if m.shapes(r, len(run) > 0) {
			run = append(run, r)
			continue
		}
		if len(run) > 0 {
			px += m.shapedPixels(run, ppem)
			run = run[:0]
		}
		px += math.Round(m.units(r) * ppem / 2048)
	}
	if len(run) > 0 {
		px += m.shapedPixels(run, ppem)
	}
	m.runes = run[:0]
	return px * pixel
}

// shapes reports whether the shaper measures r in the face of the fallback
// family: r is a letter of a complex script, or a mark after such a letter
// when inRun is set, that the face of the family does not draw and the
// face of the fallback family draws.
func (m *Measure) shapes(r rune, inRun bool) bool {
	if r < 0x300 || !m.hasFallback {
		return false
	}
	mark := unicode.In(r, unicode.Mn, unicode.Me)
	if mark && !inRun {
		return false
	}
	if v, ok := m.shaped[r]; ok {
		return v
	}
	if len(m.shaped) >= maxMeasured {
		return false
	}
	v := (mark || !simpleScripts[language.LookupScript(r)]) &&
		(!m.hasBase || m.advance(m.base, r) < 0) && m.advance(m.fallback, r) >= 0
	m.shaped[r] = v
	return v
}

// simpleScripts are the scripts whose characters are their glyphs. The
// other scripts, such as Arabic or Devanagari, need the shaper.
var simpleScripts = map[language.Script]bool{
	language.Latin: true, language.Greek: true, language.Cyrillic: true,
	language.Common: true, language.Inherited: true, language.Han: true,
	language.Hiragana: true, language.Katakana: true, language.Hangul: true,
	language.Bopomofo: true, language.Unknown: true,
}

// shapedPixels returns the width in pixels of the run of characters run,
// shaped in the face of the fallback family in a font of ppem pixels to
// the em, with each glyph a whole number of pixels wide. A run that the
// shaper cannot shape takes the widths of its characters.
func (m *Measure) shapedPixels(run []rune, ppem float64) (px float64) {
	perRune := func() float64 {
		px := 0.0
		for _, r := range run {
			px += math.Round(m.units(r) * ppem / 2048)
		}
		return px
	}
	face := m.shapeFont()
	if face == nil {
		return perRune()
	}
	defer func() {
		// go-text can panic on a malformed font (D5, D18)
		if recover() != nil {
			px = perRune()
		}
	}()
	upem := float64(face.Upem())
	if upem <= 0 {
		upem = 1000
	}
	script := language.Common
	for _, r := range run {
		if s := language.LookupScript(r); s.Strong() {
			script = s
			break
		}
	}
	dir := di.DirectionLTR
	if rtlLetter(run[0]) {
		dir = di.DirectionRTL
	}
	out := m.shaper.Shape(shaping.Input{
		Text:      run,
		RunEnd:    len(run),
		Direction: dir,
		Face:      face,
		Size:      fixed.I(int(upem)),
		Script:    script,
	})
	// the shaper gives its advances in 1/64 of a unit of the font
	for _, g := range out.Glyphs {
		px += math.Round(float64(g.Advance) / 64 / upem * ppem)
	}
	return px
}

// shapeFont returns the face of the fallback family for the shaper, or nil.
func (m *Measure) shapeFont() *gofont.Face {
	if !m.shapeDone {
		m.shapeDone = true
		func() {
			defer func() {
				// go-text can panic on a malformed font (D5, D18)
				if recover() != nil {
					m.shapeFace = nil
				}
			}()
			if face, ok := m.db.NewFace(m.fallback, nil); ok {
				m.shapeFace = face
			}
		}()
	}
	return m.shapeFace
}

// units returns the advance of r in units of 1/2048 em.
func (m *Measure) units(r rune) float64 {
	if r >= 0x180 {
		if em := m.em(r); em >= 0 {
			return em * 2048
		}
	}
	return float64(runeUnits(&arialWidths, r))
}

// em returns the advance of r in ems, or -1 when no face draws r.
func (m *Measure) em(r rune) float64 {
	if m.db == nil {
		return -1
	}
	if em, ok := m.ems[r]; ok {
		return em
	}
	if len(m.ems) >= maxMeasured {
		return -1
	}
	em := -1.0
	if m.hasBase {
		em = m.advance(m.base, r)
	}
	if em < 0 && m.hasFallback {
		em = m.advance(m.fallback, r)
	}
	if em < 0 {
		if id, ok := fontdb.Covering(m.db, m.first, r); ok {
			em = m.advance(id, r)
		}
	}
	m.ems[r] = em
	return em
}

// advance returns the advance of r in the face id, in ems, or -1 when the
// face does not draw r.
func (m *Measure) advance(id svg.FontKey, r rune) float64 {
	face, ok := m.faces[id]
	if !ok {
		face = fontdb.NewFace(m.db, id, nil)
		m.faces[id] = face
	}
	if face == nil {
		return -1
	}
	g, ok := face.Glyph(r)
	if !ok || g == 0 {
		return -1
	}
	return float64(face.Advance(g))
}

// maxMeasured is the number of characters that a Measure looks up in the
// faces. The other characters take the widths of ArialTextWidth.
const maxMeasured = 4096
