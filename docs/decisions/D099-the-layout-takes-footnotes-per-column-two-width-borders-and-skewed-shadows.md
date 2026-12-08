# D99. The layout takes footnotes per column, borders of two widths and skewed shadows

Status: Decided.

The review of 2026-12-09 found three features of the Office formats that
the layout cannot express:

1. LibreOffice and Word put the footnotes of a section with columns at the
   bottom of each column (`libreoffice/odt/tdf145826.odt`). The layout has
   one area of footnotes for each page.
2. Word draws the borders thin-thick and thick-thin (`tnth*`, `thtn*`) as
   two lines of two widths. CSS has only an even double line.
3. PowerPoint skews and scales the shadow of a text (`sx`, `sy`, `kx` of
   `a:outerShdw`, `libreoffice/pptx/tdf114848.pptx`). CSS `text-shadow` only
   moves and blurs it.

## The decision

The maintainers decided on 2026-12-09 that the layout takes all three:

1. An area of footnotes at the bottom of each column, which the formats set
   for a section with columns.
2. A property that gives a border two lines of two widths and the space
   between them.
3. A property that skews and scales a text shadow.

Each property starts with `-ivy-`, and only the formats that need it set
it.
