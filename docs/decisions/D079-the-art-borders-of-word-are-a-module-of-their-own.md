# D79. The art borders of Word are a module of their own

Status: Decided.

A page of Word can have an art border, such as a row of apples or of stars
(`w:pgBorders` with a value such as `apples`). ECMA-376 Part 1, 5th edition,
holds the pictures of these borders in
`OfficeOpenXML-WordprocessingMLArtBorders.zip`: 1320 PNG files, about 14 MB.
`docx` draws a few art borders as lines today, and the others not at all.

## The decision

The maintainers decided on 2026-11-29:

1. The pictures go in a module of their own, `github.com/xo/ivy/artborders`,
   in the folder `artborders/`, as the fonts are in the module `fonts`
   (D6, D24). The module `github.com/xo/ivy` stays small.
2. The module keeps the PNG files of ECMA-376 byte for byte, with the
   copyright notice of Ecma and the hashes of the ZIP files, as
   `internal/drawingml/testdata/ecma` does. It can store them in a smaller
   form when the pictures stay the same pixel for pixel.
3. A program gives the pictures to ivy through `ivy.Config.ArtBorders`,
   as it gives the fonts through `ivy.Config.Fonts`. The maintainers chose
   the name on 2026-11-30. Without the module, `docx`,
   `msdoc` and `rtf` draw an art border as a line, as today.
4. The formats of Word draw an art border from its pictures: the corners
   and the sides, at the width of the border, as Word repeats them.
