# D114. The fonts hold DejaVu Sans, and a width comes from the drawn face

Status: Decided. Amends D24. Amends D111.

Round 13 of the review, on 2026-12-14, raised three questions about the
widths of fonts:

1. LibreOffice draws some OpenDocument files in DejaVu Sans, its default
   font. ivy does not have it and draws Liberation Sans, which is
   narrower. D111 only makes a face narrower, so it cannot help. This is
   the main cause left in `birt-min.odt`, `tdf116501.odt` and
   `abi11870-2.odt`.
2. `internal/sheet` holds the widths of 85 characters of MS PGothic, a
   commercial font, measured from the PDF files that Excel wrote. It
   already holds such tables for Calibri and Arial. With only the average
   width, 0.872 em, the header of `landscape-a4-japanese.xls` takes one
   line where Excel gives two.
3. D111 compares the width of a missing font with the regular face of the
   family that ivy draws. Franklin Gothic Demi Cond is drawn bold, so its
   scale of 0.849 comes from the wrong face.

## The decision

The maintainers decided on 2026-12-14:

1. The module `github.com/xo/ivy/fonts` holds the four faces of DejaVu
   Sans and the four faces of DejaVu Sans Condensed in `fonts/word/dejavu`,
   with their license. They are in `fonts/word` for the reason of point 3
   of D115. The fonts of DejaVu are
   under the license of Bitstream Vera, and the changes of DejaVu are in
   the public domain. Both are permissive. `internal/fontdb` finds the
   family DejaVu Sans in them. The source is the latest release of
   github.com/dejavu-fonts/dejavu-fonts.
2. ivy can keep the widths of the characters of a commercial font, measured
   from the PDF files that an Office program wrote. Such a table holds
   numbers only, and never the outlines of the font.
3. D111 compares the width of a missing font with the face that ivy draws
   for it: the bold face for a bold font, and the italic face for an
   italic font.
4. Aptos keeps the scale that D111 gives it, 0.9696 of Liberation Sans.

Round 18 of the review found that the title of
`poi/pub/sample-newsletter.pub` wraps, because the fallback for Rockwell
Condensed bold takes the scale of the regular face. On 2026-12-17 the
maintainers confirmed that point 3 covers a bold condensed fallback: it
takes the width scale of the bold face. It is not built yet.

On 2026-12-23 the maintainers decided that point 3 also covers a bold run
of a font that has only a regular face. ivy draws that run with a synthetic
bold, and the run takes the width scale of the bold face.

On 2026-12-24 the maintainers accepted a table of widths that comes from
the PDF of the program that made the reference, when the Windows VM lacks
the font. Round 21 took the advances of Rockwell Condensed from the font
subsets of the PDF that Publisher wrote of `sample-newsletter.pub`.
