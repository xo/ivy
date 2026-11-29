package font

import "strings"

// substitutes maps the family of a font of Microsoft Office, in lower case,
// to the family of a font with the same metrics that the module
// github.com/xo/ivy/fonts holds (D24).
var substitutes = map[string]string{
	"arial":           "Liberation Sans",
	"helvetica":       "Liberation Sans",
	"times new roman": "Liberation Serif",
	"times":           "Liberation Serif",
	"courier new":     "Liberation Mono",
	"courier":         "Liberation Mono",
	"calibri":         "Carlito",
	"cambria":         "Caladea",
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
