# D110. Arial Narrow is Liberation Sans at 82 percent of its width

Status: Decided. Amends D24. Amended by D111.

D24 gives each font of Microsoft Office a font of the module
`github.com/xo/ivy/fonts` with the same widths, such as Liberation Sans for
Arial. The module has no font with the widths of Arial Narrow. Liberation
Sans Narrow has them, but only its releases 1.07.5 and 1.07.6 hold it, and
they are under the GPL version 2. Liberation 2.00 and later, under the SIL
Open Font License, left it out. D7 does not allow the GPL in ivy. Nimbus
Sans Narrow, of the URW base 35 fonts, is under the AGPL.

On 2026-12-14 round 13 of the review found that Publisher, Word and Excel
files name Arial Narrow, and that ivy draws it with a font of normal width.
The PDF file that Word made of `poi/doc/53379.doc` embeds both Arial and
Arial Narrow. Each glyph of Arial Narrow in it is 0.820 of the width of the
same glyph of Arial.

## The decision

The maintainers decided on 2026-12-14:

1. When ivy does not have Arial Narrow and does not have the alias of
   `internal/fontdb` for it, ivy draws Arial Narrow with Liberation Sans,
   scaled to 82 percent of its width. The advances of the glyphs and the
   outlines of the glyphs are both scaled. The height does not change.
2. The fonts module does not hold Liberation Sans Narrow.
3. Another font can get a scale of its width in the same way, but only with
   a decision of its own and a measurement of the widths of the font of
   Windows.

Round 16 of the review found that Nimbus Sans Narrow, the alias of the
system, has a larger descent than Arial Narrow: 0.282 em, where Arial
Narrow has 0.212 em. The bullet lines of `poi/doc/saved-by-table.doc` are
18.02 pt apart, where Word gives 17.04 pt. On 2026-12-16 the maintainers
kept the alias. The layout must take the vertical metrics of Arial Narrow
from the table of D111 when it draws the alias.

Round 17 of the review built it: a face that the layout draws through an
alias or a substitute takes the ascent, the descent and the line gap of the
named font from the table of D111, except under `-ivy-font-fallback:
browser`. `poi/doc/saved-by-table.doc` went from 19.22 to 5.51.
