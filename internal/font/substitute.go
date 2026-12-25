package font

import "strings"

// substitutes maps the family of a font of Microsoft Office, in lower case,
// to the family of a font with the same metrics that the module
// github.com/xo/ivy/fonts holds (D24). It also maps B Lotus, a Persian font
// of Borna Rayaneh that no file with a license gives, to IRLotus, another
// font of the Lotus design, under the SIL Open Font License (D115). The
// widths of B Lotus were not measured, so IRLotus can break lines in other
// places. It maps MS PGothic, a Japanese font of Windows, by its English
// and its Japanese name, to Konatu, under the MIT License (D123). 83 of the
// 85 widths of MS PGothic that internal/sheet holds are within 0.5/1000 em
// of the widths of Konatu.
var substitutes = map[string]string{
	"arial":           "Liberation Sans",
	"helvetica":       "Liberation Sans",
	"times new roman": "Liberation Serif",
	"times":           "Liberation Serif",
	"courier new":     "Liberation Mono",
	"courier":         "Liberation Mono",
	"calibri":         "Carlito",
	"cambria":         "Caladea",
	"b lotus":         "IRLotus",
	"ms pgothic":      "Konatu",
	"ｍｓ ｐゴシック":        "Konatu",
}

// Substitute returns the family of a font that has the same metrics as the
// font of the family, such as Carlito for Calibri, and true. It returns
// false when it knows no such font. The case of family does not matter.
//
// The families that it returns are the fonts of the module
// github.com/xo/ivy/fonts, which a program gives with ivy.Config.Fonts. A
// format uses a substitute only when the document does not embed the font,
// and only when Config.Fonts holds the substitute (D24).
func Substitute(family string) (string, bool) {
	s, ok := substitutes[strings.ToLower(strings.TrimSpace(family))]
	return s, ok
}

// narrowSubstitutes maps the family of a font of Microsoft Office, in lower
// case, to the family of a font of the module github.com/xo/ivy/fonts that
// draws it at a share of its width, and that share (D110).
var narrowSubstitutes = map[string]struct {
	family string
	scale  float64
}{
	// Each glyph of Arial Narrow, Arial Narrow Bold, Arial Narrow Italic
	// and Arial Narrow Bold Italic is 0.820 of the width of the glyph of
	// Arial of the same style, in the widths of the fonts that Word puts in
	// the PDF file of poi/doc/53379.doc and poi/doc/saved-by-table.doc.
	"arial narrow": {"Liberation Sans", 0.82},
}

// NarrowSubstitute returns the family of a font that draws the font of the
// family when it is scaled to a share of its width, such as Liberation Sans
// for Arial Narrow, that share, such as 0.82, and true. The scale applies
// to the advances and to the outlines of the glyphs, and not to their
// height. It returns false when it knows no such font. The case of family
// does not matter.
//
// A format uses such a substitute only when the program has neither the
// font nor its alias among the fonts of the system, and only when
// Config.Fonts holds the substitute (D110).
func NarrowSubstitute(family string) (string, float64, bool) {
	s, ok := narrowSubstitutes[strings.ToLower(strings.TrimSpace(family))]
	return s.family, s.scale, ok
}

// officeSubstitutes maps the family of a font that neither the Windows VM
// of the review nor the fonts of ivy have, in lower case, to the family of
// the font of the VM that Office draws for it (D104). The PDF files of
// Office in the cache of the review embed these fonts, and Word on the VM
// draws them for a document without a table of fonts.
var officeSubstitutes = map[string]string{
	// Excel draws the text of poi/xlsx/54524.xlsx in MS Gothic.
	"arial unicode ms": "MS Gothic",
	// Excel draws poi/xls/45365-2.xls, poi/xlsx/51626.xlsx and
	// poi/xls/external-name.xls in Arial, and Word draws
	// poi/doc/57603-seven-columns.doc in Arial.
	"geneva": "Arial",
	"helv":   "Arial",
}

// officeCharsetSubstitutes maps the family of a font of officeSubstitutes,
// in lower case, to the family that Office draws for it in each charset of
// Windows that it knows (D104). Word draws Arial Unicode MS as Arial in a
// document of the charset 0 (ANSI), and Excel draws it as MS Gothic with
// the charset 128 (SHIFTJIS).
var officeCharsetSubstitutes = map[string]map[int]string{
	"arial unicode ms": {0: "Arial", 128: "MS Gothic"},
}

// OfficeSubstitute returns the family of the font of the Windows VM of the
// review that Office draws for the font family, which neither the VM nor
// the fonts of ivy have, such as MS Gothic for Arial Unicode MS, and true
// (D104). It returns false when it knows no such font. The case of family
// does not matter.
//
// The layout draws the text of a font with it only when the program does
// not have the font. The sheets measure the widths of the columns of a font
// with no face with it too, through OfficeCharsetSubstitute. fontdb.Find
// does not use it, so the metafiles, which GDI draws with the font
// substitutes of Windows, keep their faces.
func OfficeSubstitute(family string) (string, bool) {
	s, ok := officeSubstitutes[strings.ToLower(strings.TrimSpace(family))]
	return s, ok
}

// OfficeCharsetSubstitute returns OfficeSubstitute of the font family in
// the charset of Windows of the font, such as Arial for Arial Unicode MS
// in the charset 0 and MS Gothic in the charset 128 (D104). A charset that
// is below 0, or that the table does not hold for the family, gives the
// substitute of OfficeSubstitute.
func OfficeCharsetSubstitute(family string, charset int) (string, bool) {
	if s, ok := officeCharsetSubstitutes[strings.ToLower(strings.TrimSpace(family))][charset]; ok {
		return s, true
	}
	return OfficeSubstitute(family)
}

// windowsBases are the fonts that Windows gives the names of its character
// sets to, in lower case, with their names.
var windowsBases = map[string]string{
	"arial":           "Arial",
	"courier new":     "Courier New",
	"times new roman": "Times New Roman",
}

// windowsSets are the names of the character sets that Windows adds to the
// name of a font, in lower case.
var windowsSets = []string{" baltic", " ce", " cyr", " greek", " tur"}

// WindowsFamily returns the family of the font that Windows draws for the
// font family. The key FontSubstitutes of the registry of Windows maps a
// font of the name of a character set, such as Times New Roman Cyr or Arial
// CE, to its font, such as Times New Roman or Arial. Documents of Word 97
// and RTF files name such fonts. WindowsFamily returns the family itself
// for any other name.
func WindowsFamily(family string) string {
	key := strings.ToLower(strings.TrimSpace(family))
	for _, set := range windowsSets {
		if base, ok := strings.CutSuffix(key, set); ok {
			if name, ok := windowsBases[base]; ok {
				return name
			}
		}
	}
	return family
}
