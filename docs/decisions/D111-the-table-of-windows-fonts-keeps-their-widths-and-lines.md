# D111. The table of Windows fonts keeps their widths and lines

Status: Decided. Amends D91. Amends D110. Amended by D114. Amended by D119.

D91 and D97 keep a table of the fonts of the Windows VM of the review, with
the PANOSE number and the signature of each family. Word picks a font that
the machine has by the table. The table has no widths and no line heights.

On 2026-12-14 round 13 of the review found that the widths of the fonts
that ivy draws in place of a missing font are the largest error of the
Publisher files. Gill Sans MT is 0.92 of the width of the font that ivy
draws for it, and Rockwell Condensed is 0.69. Publisher also sets the
height of a line from the OS/2 table of the font: the typographic metrics
when the table has version 2 or later, and usWinAscent and usWinDescent
when it has version 1. ivy cannot read the OS/2 table of a font that it
does not have.

## The decision

The maintainers decided on 2026-12-14:

1. The table of D91 also keeps, for each family of the Windows VM, the
   values of its regular face:
   - unitsPerEm of the table head;
   - the version of the OS/2 table, and its bit USE_TYPO_METRICS;
   - sTypoAscender, sTypoDescender and sTypoLineGap;
   - usWinAscent and usWinDescent;
   - the average width of the lowercase letters and the space, weighted
     as version 2 of the OS/2 table defines xAvgCharWidth.

   `test/cmd/panose` reads them from the fonts of the Windows VM.
2. When ivy draws a font of the table with a font of another family, and
   the average width of the font of the table is less than 0.97 of the
   average width of the face that ivy draws, ivy scales that face to the
   width of the font of the table, as D110 does. ivy does not make a face
   wider. This does not apply to a substitute of D24 or to an alias of
   `internal/fontdb`, which have the widths of the font.
3. A format that sets the height of a line from the metrics of the font,
   such as Publisher, takes the metrics of the table for a font that ivy
   does not have.
4. Arial Narrow keeps the scale of D110, which comes from the widths of
   each glyph.

Round 14 of the review built more of the decision, and the maintainers
added on 2026-12-14:

5. The table also keeps the ascender, the descender and the line gap of
   the table hhea of each family. Word gives a line of a font of the table
   the height usWinAscent plus usWinDescent, plus the part of the line gap
   of hhea that they do not cover. `docx`, `msdoc` and `rtf` take this
   height for every font of the table, also when ivy has the font, because
   the table holds the values that Word uses. Fonts without Latin
   characters, the fonts of Chinese, Japanese and Korean, and Cambria Math
   keep their own rules.
6. The fonts that the maintainers installed on the Windows VM on
   2026-12-14, such as Traditional Arabic, the IR fonts and Literata, are
   fonts of the table, as the fonts of Windows and Office are.

The maintainers added on 2026-12-16:

7. A font that ivy has, but that is not in the table, such as Noto Sans,
   takes its line from its own metrics in `docx`, `msdoc` and `rtf`. The
   line is the ascender minus the descender plus the line gap of its table
   hhea. Before, such a font had the line ratio 1.17. Round 15 of the
   review found the lines of `libreoffice/docx/tdf134063.docx` too close
   because of it. The maintainers first chose the usWin values of point
   5. Round 16 found that the Noto Sans of the system has usWin values of
   1.519 em, where the Noto Sans that Word embeds has usWin and hhea
   values of 1.362 em. The hhea values of the font of the system match
   Word, so the maintainers changed point 7 to hhea on 2026-12-16.
8. Word gives a single line of a font with an East Asian code page the
   height 1.3 times usWinAscent plus usWinDescent, with about 1.03 em above
   the baseline and 0.27 em below it. Round 16 measured it on the Windows
   VM for 13 fonts: MS Gothic and SimSun give 1.3 em, Yu Gothic 1.67 em
   and Malgun Gothic 1.73 em. The maintainers approved it on 2026-12-16.
   Round 17 built it without that change of the layout. The fonts that
   ivy uses in place of the East Asian fonts of Word take the lines of the
   fonts that the cached PDFs of Word embed: Yu Gothic for Japanese,
   Microsoft JhengHei for Traditional Chinese, Microsoft YaHei for
   Simplified Chinese and Malgun Gothic for Korean. The maintainers
   confirmed this source on 2026-12-17.

On 2026-12-25 the maintainers decided that `docx` can take the height of a
line with Office Math from the metrics of Cambria Math in the table of
this decision. It still draws the glyphs with STIX Two Math. Word gives
such a line the height of Cambria Math. It is not built yet.
