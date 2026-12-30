package fontdb

import (
	"strings"
	"unicode"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/font"
)

// Find returns the face of db for the font that a document names and does
// not embed, such as the BaseFont of a PDF font. name can be a PostScript
// name, such as ArialMT or TimesNewRomanPS-BoldMT, or a family with a
// style, such as Arial,Bold. weight and italic select the face of the
// family.
//
// Find looks for, in this order:
//
//  1. The face with the PostScript name, in any case.
//  2. A family of the name, without its style and its suffix of Monotype
//     (MT, PSMT). Find compares the letters and the digits of the names
//     only, in any case. TimesNewRomanPSMT finds Times New Roman.
//  3. The family of the substitute of such a family, such as Liberation
//     Sans for Arial (font.Substitute), then the family of its alias among
//     the fonts of the system, such as URW Gothic for Century Gothic
//     (Alias).
//  4. The family of the narrow substitute of such a family, such as
//     Liberation Sans for Arial Narrow (font.NarrowSubstitute). FindScaled
//     gives the scale of its width, which the face must be drawn with.
//  5. The family without the name of its weight, at that weight, such as
//     Calibri at 300 for Calibri Light (WeightFamily), or without the name
//     of its width, at that width, such as the condensed faces of DejaVu
//     Sans for DejaVu Sans Condensed (StretchFamily).
//  6. For an East Asian font, such as MS Mincho or ＭＳ 明朝, an East Asian
//     face of db of the same kind and language (ClassifyName and
//     EastAsian.Families) that draws the Probe of the language.
//
// The names of a family include the names in other languages that the name
// table of a font holds, such as ＭＳ 明朝 for MS Mincho, and Find compares
// the full-width forms of the Latin letters as their ASCII forms.
//
// It returns false if db holds none of them.
func Find(db *svg.FontDatabase, name string, weight uint16, italic bool) (svg.FontKey, bool) {
	id, _, ok := FindScaled(db, name, weight, italic)
	return id, ok
}

// FindScaled is Find, and also returns the scale of the width of the face:
// the share of its width that the face draws the font with, such as 0.82
// for Liberation Sans in place of Arial Narrow, and 1 for any other face
// (D110). The scale applies to the advances and to the outlines of the
// glyphs, and not to their height.
func FindScaled(db *svg.FontDatabase, name string, weight uint16, italic bool) (svg.FontKey, float64, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, 0, false
	}
	families := map[string]string{}
	for face := range db.Faces() {
		if strings.EqualFold(face.PostScriptName, name) {
			return face.ID, 1, true
		}
		for _, f := range face.Families {
			k := familyKey(f.Name)
			if _, ok := families[k]; !ok && k != "" {
				families[k] = f.Name
			}
		}
	}
	candidates := familyCandidates(name)
	query := func(family string) (svg.FontKey, bool) {
		q := svg.FontQuery{
			Families: []svg.FontFamily{{Kind: svg.FontFamilyNamed, Name: family}},
			Weight:   weight,
			Stretch:  svg.DefaultFontStretch(),
		}
		if italic {
			q.Style = svg.FontStyleItalic
		}
		return db.Query(q)
	}
	for _, c := range candidates {
		if family, ok := families[familyKey(c)]; ok {
			if id, ok := query(family); ok {
				return id, 1, true
			}
		}
	}
	for _, substitute := range [...]func(string) (string, bool){font.Substitute, Alias} {
		for _, c := range candidates {
			sub, ok := substitute(c)
			if !ok {
				continue
			}
			if family, ok := families[familyKey(sub)]; ok {
				if id, ok := query(family); ok {
					return id, 1, true
				}
			}
		}
	}
	for _, c := range candidates {
		sub, scale, ok := font.NarrowSubstitute(c)
		if !ok {
			continue
		}
		if family, ok := families[familyKey(sub)]; ok {
			if id, ok := query(family); ok {
				return id, scale, true
			}
		}
	}
	if base, w, ok := WeightFamily(name); ok {
		if weight == 400 {
			weight = w
		}
		return FindScaled(db, base, weight, italic)
	}
	if base, stretch, ok := StretchFamily(name); ok {
		if id, _, ok := FindScaled(db, base, weight, italic); ok {
			if face, ok := db.Face(id); ok && len(face.Families) != 0 {
				q := svg.FontQuery{
					Families: []svg.FontFamily{{Kind: svg.FontFamilyNamed, Name: face.Families[0].Name}},
					Weight:   weight,
					Stretch:  stretch,
				}
				if italic {
					q.Style = svg.FontStyleItalic
				}
				if id, ok := db.Query(q); ok && HasStretch(db, id, stretch) {
					return id, 1, true
				}
			}
		}
	}
	kind, lang, ok := ClassifyName(name)
	if !ok {
		return 0, 0, false
	}
	probe := Probe(lang)
	for _, family := range NewEastAsian(db, 0, db.Len()).Families(kind, lang) {
		if id, ok := query(family); ok && Draws(db, id, probe) {
			return id, 1, true
		}
	}
	return 0, 0, false
}

// aliases maps the family of a font of Microsoft Office, in lower case, to
// the family of a font with the same metrics that the fonts of the system
// can hold, and the module github.com/xo/ivy/fonts does not.
var aliases = map[string]string{
	// URW Gothic, of the URW base 35 fonts, has the widths of ITC Avant
	// Garde Gothic, as Century Gothic has.
	"century gothic": "URW Gothic",
	// Nimbus Sans Narrow, of the same fonts, has the widths of Helvetica
	// Narrow, as Arial Narrow has, as in poi/doc/saved-by-table.doc.
	"arial narrow": "Nimbus Sans Narrow",
	// C059, of the same fonts, is a Century Schoolbook, as on page 10 of
	// poi/pptx/stress022.pptx.
	"century schoolbook": "C059",
}

// Alias returns the family of a font of the system that has the same
// metrics as the font of the family, such as URW Gothic for Century Gothic,
// and true. It returns false when it knows no such font. The case of family
// does not matter. A program uses the alias only when it does not have the
// font.
func Alias(family string) (string, bool) {
	s, ok := aliases[strings.ToLower(strings.TrimSpace(family))]
	return s, ok
}

// weightNames maps the names of the weights that a family name of the
// table name of a font can end in, in lower case, to their weights.
var weightNames = map[string]uint16{
	"thin":       100,
	"extralight": 200,
	"ultralight": 200,
	"light":      300,
	"semilight":  350,
	"medium":     500,
	"semibold":   600,
	"demibold":   600,
	"extrabold":  800,
	"black":      900,
	"heavy":      900,
}

// WeightFamily returns the family and the weight of a family name that
// ends in the name of a weight, such as Calibri and 300 for Calibri Light,
// and true. A face of a weight other than regular and bold, such as
// Calibri Light, has two families in the table name of the font: the
// family of its style, Calibri Light (name ID 1), and its typographic
// family, Calibri (name ID 16). The font database of okage knows the face
// by its typographic family only, so a document that names Calibri Light
// finds it with the family Calibri and the weight 300. It returns false for
// a name without such an end.
func WeightFamily(name string) (string, uint16, bool) {
	name = strings.TrimSpace(name)
	i := strings.LastIndexByte(name, ' ')
	if i <= 0 {
		return "", 0, false
	}
	w, ok := weightNames[strings.ToLower(strings.ReplaceAll(name[i+1:], "-", ""))]
	if !ok {
		return "", 0, false
	}
	return strings.TrimSpace(name[:i]), w, true
}

// stretchNames maps the names of the widths that a family name of the
// table name of a font can end in, in lower case and without spaces and
// hyphens, to their stretches.
var stretchNames = map[string]svg.FontStretch{
	"ultracondensed": svg.FontStretchUltraCondensed,
	"extracondensed": svg.FontStretchExtraCondensed,
	"condensed":      svg.FontStretchCondensed,
	"semicondensed":  svg.FontStretchSemiCondensed,
	"semiexpanded":   svg.FontStretchSemiExpanded,
	"expanded":       svg.FontStretchExpanded,
	"extraexpanded":  svg.FontStretchExtraExpanded,
	"ultraexpanded":  svg.FontStretchUltraExpanded,
}

// StretchFamily returns the family and the stretch of a family name that
// ends in the name of a width, such as DejaVu Sans and condensed for DejaVu
// Sans Condensed, and true. A face of DejaVu Sans Condensed has two
// families in the table name of the font: the family of its style, DejaVu
// Sans Condensed (name ID 1), and its typographic family, DejaVu Sans (name
// ID 16). The font database of okage knows the face by its typographic
// family only, with the width of the face, so a document that names DejaVu
// Sans Condensed finds it with the family DejaVu Sans and the stretch
// condensed. The width can be one or two words, such as Semi Condensed or
// Semi-Condensed. It returns false for a name without such an end.
func StretchFamily(name string) (string, svg.FontStretch, bool) {
	name = strings.TrimSpace(name)
	words := strings.Fields(name)
	for n := 2; n >= 1; n-- {
		if len(words) <= n {
			continue
		}
		key := strings.ToLower(strings.ReplaceAll(strings.Join(words[len(words)-n:], ""), "-", ""))
		if stretch, ok := stretchNames[key]; ok {
			return strings.Join(words[:len(words)-n], " "), stretch, true
		}
	}
	return "", 0, false
}

// HasStretch reports whether the face id of db is narrower than normal for
// a stretch narrower than normal, and wider than normal for a stretch wider
// than normal. The query of okage gives the face of the nearest width, which
// is a face of the normal width when the family has no other, so a program
// that asks for DejaVu Sans Condensed takes the face only when HasStretch
// is true.
func HasStretch(db *svg.FontDatabase, id svg.FontKey, stretch svg.FontStretch) bool {
	face, ok := db.Face(id)
	if !ok {
		return false
	}
	switch {
	case stretch < svg.FontStretchNormal:
		return face.Stretch < svg.FontStretchNormal
	case stretch > svg.FontStretchNormal:
		return face.Stretch > svg.FontStretchNormal
	}
	return face.Stretch == svg.FontStretchNormal
}

// familyKey returns the key of a family name: its letters and digits in
// lower case, with the full-width forms as their ASCII forms.
func familyKey(name string) string {
	var b strings.Builder
	for _, r := range foldWidth(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// familyCandidates returns the families that a font name can name, the
// most exact first: the name, the name without its style after a comma or
// a hyphen, without the suffix MT, PSMT or PS, and with a space before each
// capital letter that follows a small letter.
func familyCandidates(name string) []string {
	out := []string{name}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !strings.EqualFold(s, out[len(out)-1]) {
			out = append(out, s)
		}
	}
	base := name
	if i := strings.IndexByte(base, ','); i > 0 {
		base = base[:i]
		add(base)
	}
	if i := strings.IndexByte(base, '-'); i > 0 {
		base = base[:i]
		add(base)
	}
	for _, suffix := range []string{"PSMT", "MT", "PS"} {
		if s, ok := strings.CutSuffix(base, suffix); ok && s != "" {
			base = s
			add(base)
			break
		}
	}
	add(splitWords(base))
	return out
}

// splitWords puts a space before each capital letter that follows a small
// letter, so that TimesNewRoman becomes Times New Roman.
func splitWords(s string) string {
	var b strings.Builder
	prev := rune(0)
	for _, r := range s {
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

// Covering returns the first face of db that draws r. It looks at the
// faces of the font files first, the first faces of db that Load counts,
// then at the other faces with the fallback selector of okage, which the
// layout uses too. Of the faces of the font files, it takes the first
// regular face that draws r, and else the first face that draws r, so that
// NotoNaskhArabic-Bold.ttf does not come before NotoNaskhArabic-Regular.ttf
// (D74). It returns false if no face draws r.
func Covering(db *svg.FontDatabase, first int, r rune) (svg.FontKey, bool) {
	var base, found svg.FontKey
	hasBase, hasFound := false, false
	i := 0
	for face := range db.Faces() {
		if i < first && Draws(db, face.ID, r) {
			if face.Weight == 400 && face.Style == svg.FontStyleNormal {
				return face.ID, true
			}
			if !hasFound {
				found, hasFound = face.ID, true
			}
		}
		if i >= first && !hasBase {
			base, hasBase = face.ID, true
		}
		i++
	}
	if hasFound {
		return found, true
	}
	if !hasBase {
		return 0, false
	}
	// The selector leaves out the face that it gets, and looks for a face
	// of the same style. base is the first Go font, which is regular and
	// draws no CJK character.
	id, ok := db.SelectFallback(r, nil, []svg.FontKey{base})
	return id, ok
}

// Styled returns the face of the family of the face id with a weight, and
// italic or not, as the font database matches them. It returns false if db
// holds no such face. A program that draws a character with the face that
// Covering gives takes the face of the style of the text with it, such as
// the bold face of a family of Noto for bold text (D74).
func Styled(db *svg.FontDatabase, id svg.FontKey, weight uint16, italic bool) (svg.FontKey, bool) {
	face, ok := db.Face(id)
	if !ok || len(face.Families) == 0 {
		return 0, false
	}
	q := svg.FontQuery{
		Families: []svg.FontFamily{{Kind: svg.FontFamilyNamed, Name: face.Families[0].Name}},
		Weight:   weight,
		Stretch:  svg.DefaultFontStretch(),
	}
	if italic {
		q.Style = svg.FontStyleItalic
	}
	return db.Query(q)
}

// Draws reports whether the face id of db draws r. It reads the character
// map that db keeps for each font file, and it does not parse the whole
// face (okage D57).
func Draws(db *svg.FontDatabase, id svg.FontKey, r rune) (ok bool) {
	// go-text can panic on a malformed font (D5, D18).
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	g, ok := db.NominalGlyph(id, r)
	return ok && g != 0
}
