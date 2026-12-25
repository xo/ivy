// Package fonts holds fonts with the metrics of the fonts of Microsoft
// Office, under the SIL Open Font License 1.1 (D24). Each font has the same
// advance widths as the font of Office that it replaces, so that a line of a
// document breaks at the same word and a page holds the same lines.
//
// The package also holds Droid Sans Fallback, under the Apache License 2.0.
// It draws the Chinese, Japanese and Korean (CJK) characters that the other
// fonts do not draw.
//
// The package also holds the Noto fonts of 18 scripts that the other fonts
// do not draw, under the SIL Open Font License 1.1 (D74): Arabic, Armenian,
// Bengali, Devanagari, Ethiopic, Georgian, Gujarati, Gurmukhi, Kannada,
// Khmer, Lao, Malayalam, Myanmar, Oriya, Sinhala, Tamil, Telugu and Thai.
//
// The package also holds fonts that Word documents name and that no font of
// Office replaces, under the SIL Open Font License 1.1 (D115): the Persian
// fonts IRLotus, IRMitra, IRNazanin, IRNazli and IRYakout, and Literata. A
// format draws B Lotus, a commercial font, with IRLotus.
//
// The package also holds Konatu, a Japanese font with proportional widths,
// under the MIT License (D123). A format draws MS PGothic, a font of
// Windows, with Konatu.
//
// The package also holds DejaVu Sans and DejaVu Sans Condensed, the
// default fonts of LibreOffice (D114). Its license is the license of Bitstream Vera, and the changes of
// DejaVu are in the public domain. An OpenDocument file can name them, and
// LibreOffice draws them.
//
// The package also holds Latin Modern and Latin Modern Math, the fonts of
// TeX, under the GUST Font License (D62). TeX gives them apart from FS, so
// that the other formats do not take them for a font of Office. The package
// latex sets the text and the math of a LaTeX document with them, as TeX
// does:
//
//	cfg := ivy.Config{Fonts: fonts.FS(), TeX: fonts.TeX()}
//
// A program gives the fonts to a format with the field Fonts of ivy.Config:
//
//	cfg := ivy.Config{Fonts: fonts.FS()}
//
// The fonts, and the fonts of Office that they replace, are:
//
//   - Liberation Sans replaces Arial and Helvetica.
//   - Liberation Serif replaces Times New Roman and Times.
//   - Liberation Mono replaces Courier New and Courier.
//   - Carlito replaces Calibri.
//   - Caladea replaces Cambria.
//
// A format that lays out text uses a font of Config.Fonts when a document
// names it, or when a document names the font of Office that it replaces
// and does not embed that font. A format uses Droid Sans Fallback for a CJK
// character that the font of the text does not draw, and for the CJK text
// of a PDF file that does not embed its font. A format uses a font of Noto
// for a character of its script that the font of the text does not draw.
//
// The fonts are in their own module, so that a program that does not import
// it does not hold them. They make a program larger by about 34.4 MB.
package fonts

import (
	"embed"
	"io/fs"
)

// files holds the folders of the fonts.
//
//go:embed liberation carlito caladea droid noto word
var files embed.FS

// tex holds the folder of Latin Modern.
//
//go:embed lm
var tex embed.FS

// FS returns the font files and their licenses. Each folder holds the
// TrueType files of one project, and the license of the project. The fonts
// of Office have four styles each: regular, bold, italic and bold italic.
//
//   - The folder liberation holds Liberation Sans, Liberation Serif and
//     Liberation Mono, and the license in LICENSE.
//   - The folder carlito holds Carlito, and the license in OFL.txt.
//   - The folder caladea holds Caladea, and the license in OFL.txt.
//   - The folder droid holds Droid Sans Fallback in the regular style only,
//     and the license in NOTICE.
//   - The folder noto holds the Noto fonts of 18 scripts in the regular and
//     the bold styles, and the license in OFL.txt.
//   - The folder word/ir holds IRLotus, IRMitra, IRNazanin and IRYakout
//     in the regular, the bold and the italic styles, and IRNazli in the
//     regular and the bold styles. Each family has its license in
//     OFL-<family>.txt.
//   - The folder word/literata holds Literata in the four styles, and the
//     license in OFL.txt.
//   - The folder word/dejavu holds DejaVu Sans and DejaVu Sans Condensed in
//     the regular, the bold, the oblique and the bold oblique styles, and
//     the license in LICENSE. The family of the condensed faces is DejaVu
//     Sans, with a semi-condensed width, so a format finds DejaVu Sans
//     Condensed as DejaVu Sans at that width.
//   - The folder word/konatu holds Konatu in the regular style only, and
//     the license in LICENSE. README.txt and README_Japanese.txt of Konatu
//     name the license and the author.
//
// A format that does not find a character in the font of the text takes
// the first face that draws it, in the order of the paths. The folder word
// comes after the folder noto, so that a format takes the Noto font of a
// script, and not a font of the folder word, for a character that the font
// of the text does not draw (D115). DejaVu Sans draws Arabic and Hebrew
// too, so it is in the folder word, after the folder noto (D114). Konatu
// draws Japanese, so it is in the folder word, after the folders droid and
// noto, and a format takes Droid Sans Fallback for a CJK character that the
// font of the text does not draw (D123).
//
// Each call returns the same value, so a format can keep the fonts that it
// read from it.
func FS() fs.FS {
	return files
}

// TeX returns the fonts of TeX, in the folder lm: the OpenType files of
// Latin Modern Roman, with its slanted shape, its small capitals and its
// bold italic shape, Latin Modern Sans and Latin Modern Mono at their
// optical sizes, and Latin Modern Math. The license is in GUST-FONT-LICENSE.txt, the notices of the
// authors are in README-Latin-Modern.txt and README-Latin-Modern-Math.txt,
// and the manifests are in MANIFEST-Latin-Modern.txt and
// MANIFEST-Latin-Modern-Math.txt. A program gives them to the format latex
// with the field TeX of ivy.Config, as the tree of a TeX distribution holds
// them (D65).
//
// Each call returns the same value.
func TeX() fs.FS {
	return tex
}
