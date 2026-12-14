# D91. Word replaces a missing font by its PANOSE number

Status: Decided. Amended by D97. Amended by D104. Amended by D111.

Word draws a font that the machine lacks with the nearest font that the
machine has, by the PANOSE number in the font table of the document. Futura
became Century Gothic in `poi/doc/bug47958.doc`. On 2026-12-08 msdoc took
Cambria for a roman font and Calibri for the rest, when the font table gave
no alternative.

## The decision

The maintainers decided on 2026-12-08:

1. ivy keeps a table of the PANOSE numbers of the fonts of the Windows VM of
   the review: the name and the ten numbers of each font, and no data of a
   font.
2. The formats of Word pick the font of the table with the nearest PANOSE
   number for a missing font, as Word does, and draw it with the font that
   ivy has for that name.
