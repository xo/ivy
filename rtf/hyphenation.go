package rtf

import "github.com/xo/ivy/internal/ebook"

// defaultHyphenationZone is the hyphenation zone of a file without
// \hyphhotz, in twips: a quarter of an inch, as in Word.
const defaultHyphenationZone = 360

// hyphenation holds the settings of the automatic hyphenation of a file
// (D112).
type hyphenation struct {
	// auto is set by \hyphauto.
	auto bool
	// zone is the hyphenation zone in twips, from \hyphhotz, which hasZone
	// tells. Word does not hyphenate the next word of a line when the
	// space at the end of the line is narrower than the zone, as
	// hyphenate-limit-zone does.
	zone    int
	hasZone bool
}

// hyphenationStyle adds the CSS of the hyphenation of a paragraph with the
// properties p to s, as the package docx does. Word hyphenates the
// paragraphs of a file with \hyphauto, except a paragraph with \hyphpar0.
// The layout hyphenates with the patterns of the language of the text.
//
// The layout has no property for \hyphconsec and \hyphcaps, so the
// conversion does not read them.
func (c *converter) hyphenationStyle(s *css, p paraProps) {
	switch {
	case !c.hyphenation.auto:
		return
	case p.noHyphen:
		s.set("hyphens", "manual")
		return
	}
	zone := defaultHyphenationZone
	if c.hyphenation.hasZone {
		zone = c.hyphenation.zone
	}
	// Word leaves at least 3 letters after the hyphen, as in the package
	// docx.
	s.set("hyphens", "auto")
	s.set("hyphenate-limit-chars", "auto 2 3")
	s.set("hyphenate-limit-zone", pt(zone))
}

// defaultLang is the language of the text of a hyphenated file without a
// \deflang that ivy knows: the language of Word on the Windows VM of the
// review, as in the package docx.
const defaultLang = "en-US"

// bodyLang returns the attribute lang of the body when the file is
// hyphenated: the language of \deflang, or defaultLang.
func (c *converter) bodyLang() string {
	if !c.hyphenation.auto {
		return ""
	}
	lang := defaultLang
	if v := ebook.LCIDLanguage(uint32(c.defLang)); c.defLang > 0 && v != "" {
		lang = v
	}
	return ` lang="` + attrText(lang) + `"`
}

// hyphenationLang returns the attribute lang of a run with the properties
// p: the language of its \lang, when the file is hyphenated and the
// language is not the language of \deflang, which the body has.
func (c *converter) hyphenationLang(p charProps) string {
	if !c.hyphenation.auto || p.lang <= 0 || p.lang == c.defLang {
		return ""
	}
	if v := ebook.LCIDLanguage(uint32(p.lang)); v != "" {
		return ` lang="` + attrText(v) + `"`
	}
	return ""
}
