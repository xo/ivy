# D115. The module fonts holds the IR fonts and Literata

Status: Decided.

Two Word documents of the review, `stress004.docx` and `stress011.docx`,
name fonts that ivy does not have. On 2026-12-14 the Word VM got these
fonts, and Word gave new reference pages. With the fonts, Word gives 108
pages of `stress004.docx` and 27 pages of `stress011.docx`. ivy gives 98
and 33, because it draws the text with other fonts.

The fonts are:

1. IRMitra, IRNazanin, IRNazli and IRYakout, four Persian fonts. The
   Information Technology Organization of Iran released them under the SIL
   Open Font License 1.1 in 2022.
2. Literata, a font for books from Google Fonts, under the SIL Open Font
   License 1.1.

A third font, B Lotus, is a font of Borna Rayaneh, a commercial company.
No file of it comes with a license, so ivy cannot hold it.

## The decision

The maintainers decided on 2026-12-14:

1. The module `github.com/xo/ivy/fonts` holds the 14 faces of IRLotus,
   IRMitra, IRNazanin, IRNazli and IRYakout in `fonts/word/ir`, with the
   license file of each family. They come from
   `github.com/farsi-fonts/IRFonts`.
2. The module holds the four faces of Literata 3.103 in `fonts/word/literata`,
   with its license. They come from the release 3.103 of
   `github.com/googlefonts/literata`.
3. The folder `fonts/word` holds the fonts that Office and LibreOffice
   documents name and that no font of Office replaces, such as DejaVu Sans
   (D114). A format that does not find a
   character in the font of the text takes the first face that draws it,
   in the order of the paths. `word` comes after `noto`, so that a format
   still takes Noto Naskh Arabic, and not IRMitra, for an Arabic character
   that the font of the text does not draw. `TestCoveringNoto` of
   `internal/fontdb` makes sure of it.
4. ivy draws B Lotus with IRLotus, another font of the Lotus design from
   the same source. `font.Substitute` maps the one to the other. The widths
   of B Lotus were not measured, so IRLotus can break lines in other
   places.
5. `fonts.FS` gives the new folders. `internal/fontdb` finds the families
   by their names, as it does for the other fonts of the module.
6. The files are the files of their projects, byte for byte. The license
   reserves the names of the fonts, and ivy does not change them.
