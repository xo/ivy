# D119. A word processor sets its lines with the metrics of Windows

Status: Decided. Amends D111.

The layout has a property of its own, `-ivy-font-metrics`, in
`internal/layout/css_ivy.go`. It takes the value `auto` or `win`, and it is
inherited. With `win`, a face that draws a Latin font of the table of the
Windows fonts (D111) gets the usWinAscent and the usWinDescent of that font.
Word gives a line of several fonts the largest usWinAscent plus the largest
usWinDescent of its fonts. With `auto`, the layout takes the ascent and the
descent of the table hhea, as WeasyPrint does. Rounds 16 to 19 of the review
built the property, and no decision recorded it.

The maintainers decided on 2026-12-23:

1. `-ivy-font-metrics` is a property of the layout, as point 1 of D52 makes
   a property of the layout for a rule of Word.
2. A format of a word processor of Microsoft sets `win`: `msdoc` does on
   2026-12-23, and `docx` and `rtf` set it when a round of the review
   measures their lines with it. Every other format keeps `auto`.
3. A font of East Asia, a font without the code page Latin 1 and Cambria
   Math keep the rules of point 8 of D111, and `win` does not apply to
   them.
4. A font that is not in the table keeps the metrics of point 7 of D111.
5. Word places the line gap of a line of mixed fonts by a rule that no
   round has measured yet. A round that measures it on the Windows VM adds
   the rule to this decision.

## Notes

Round 21 measured the lines of mixed fonts in Word, in the compatibility
modes 12 and 15, with single spacing. These are the rules of point 5:

1. Word gives a line of one font the larger of two heights: usWinAscent
   plus usWinDescent, and the ascender, the descender and the line gap of
   the table hhea.
2. Word gives a line of mixed fonts the largest usWinAscent plus the extra
   gap of its font, plus the largest usWinDescent. The extra gap is the
   line of the table hhea less the line of usWinAscent and usWinDescent,
   when that is more than 0. It goes above the text.
3. The font of the paragraph mark counts only on a line without text.

Round 22 found that the layout already gives this line with `win`, because
each inline box puts its line gap above its text with
`-ivy-line-multiple`. The data cannot tell this rule from the rule that
takes the gap of the font with the largest usWinAscent. No round measured
a line of mixed fonts with a multiple above 1.
