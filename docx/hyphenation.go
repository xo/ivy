package docx

import (
	"strconv"

	"github.com/xo/ivy/internal/ooxml"
	"github.com/xo/okage/roxmltree"
)

// defaultHyphenationZone is the hyphenation zone of a document without
// w:hyphenationZone, in points: 360 twentieths of a point (ECMA-376 Part 1,
// 17.15.1.53).
const defaultHyphenationZone = 18

// maxHyphenLimit is the largest w:consecutiveHyphenLimit that the
// conversion keeps. A larger one sets no limit in practice.
const maxHyphenLimit = 1000

// hyphenation holds the settings of the automatic hyphenation of a
// document (D112).
type hyphenation struct {
	// auto is set by w:autoHyphenation.
	auto bool
	// zone is the hyphenation zone in points, from w:hyphenationZone,
	// which hasZone tells. Word does not hyphenate the next word of a line
	// when the space at the end of the line is narrower than the zone, as
	// hyphenate-limit-zone does.
	zone    float64
	hasZone bool
	// limit is the number of lines in a row that can end in a hyphen,
	// from w:consecutiveHyphenLimit, or 0 for no limit.
	limit int
	// noCaps is set by w:doNotHyphenateCaps: Word does not hyphenate a
	// word of capital letters.
	noCaps bool
}

// hyphenationSetting reads the element n of the settings when it is a
// setting of the hyphenation, and reports whether it is.
func (c *converter) hyphenationSetting(n roxmltree.Node) bool {
	switch n.TagName().Name() {
	case "autoHyphenation":
		c.hyphenation.auto = on(ooxml.Attr(n, "val"))
	case "hyphenationZone":
		if v := number(ooxml.Attr(n, "val"), -1); v >= 0 {
			c.hyphenation.zone, c.hyphenation.hasZone = v/20, true
		}
	case "consecutiveHyphenLimit":
		// ST_DecimalNumber; 0 and a bad value set no limit.
		c.hyphenation.limit = 0
		if v := number(ooxml.Attr(n, "val"), 0); v >= 1 && v <= maxHyphenLimit {
			c.hyphenation.limit = int(v)
		}
	case "doNotHyphenateCaps":
		c.hyphenation.noCaps = on(ooxml.Attr(n, "val"))
	default:
		return false
	}
	return true
}

// hyphenationStyle returns the CSS of the hyphenation of a paragraph with
// the properties ppr. Word hyphenates the paragraphs of a document that
// sets w:autoHyphenation, except a paragraph with w:suppressAutoHyphens.
// The layout hyphenates with the patterns of the language of the text, the
// lang of the paragraph and of its runs.
//
// Word leaves at least 3 letters after the hyphen, as TeX does in English:
// it breaks iner-tially, where the patterns also allow inertial-ly
// (libreoffice/docx/tdf160518-allow-hyphenation-at-track-bottom.docx).
func (c *converter) hyphenationStyle(ppr props) string {
	switch {
	case !c.hyphenation.auto:
		return ""
	case ppr.on("suppressAutoHyphens"):
		return "hyphens: manual"
	}
	zone := float64(defaultHyphenationZone)
	if c.hyphenation.hasZone {
		zone = c.hyphenation.zone
	}
	css := "hyphens: auto; hyphenate-limit-chars: auto 2 3; hyphenate-limit-zone: " + pt(zone)
	if c.hyphenation.limit > 0 {
		css += "; -ivy-hyphenate-limit-lines: " + strconv.Itoa(c.hyphenation.limit)
	}
	if c.hyphenation.noCaps {
		css += "; -ivy-hyphenate-caps: none"
	}
	return css
}

// defaultLang is the language of the text without a w:val of w:lang in a
// hyphenated document: the language of Word on the Windows VM of the
// review.
const defaultLang = "en-US"

// textLang returns the language of the text with the w:val lang of w:lang,
// or defaultLang for text without one in a hyphenated document.
func (c *converter) textLang(lang string) string {
	if lang == "" && c.hyphenation.auto {
		return defaultLang
	}
	return lang
}

// hyphenationLang returns the attribute lang of an element of text with
// the w:val lang of w:lang, in a paragraph or a run whose parent has the
// language parent. It is "" when the document is not hyphenated, because
// the language serves only the hyphenation.
func (c *converter) hyphenationLang(lang, parent string) string {
	if lang = c.textLang(lang); !c.hyphenation.auto || lang == parent {
		return ""
	}
	return ` lang="` + attrText(lang) + `"`
}
