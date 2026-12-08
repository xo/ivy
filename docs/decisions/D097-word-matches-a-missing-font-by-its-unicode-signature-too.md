# D97. Word matches a missing font by its Unicode signature too

Status: Decided. Amends D91.

D91 picks the font with the nearest PANOSE number for a missing font. Word
also takes the scripts that a font covers into account: Noto Sans became
Sylfaen in two LibreOffice docx files of the review.

## The decision

The maintainers decided on 2026-12-09 that the table of D91 also holds the
Unicode and code page signatures of each font (`ulUnicodeRange` and
`ulCodePageRange` of the OS/2 table), and that the formats of Word prefer a
font whose signature covers the text, as Word does.
