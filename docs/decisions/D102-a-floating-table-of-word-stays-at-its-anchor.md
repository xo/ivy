# D102. A floating table of Word stays at its anchor

Status: Decided. Amends D60. Amends D87.

D60 places a table that floats at its position on the page. When the table
does not fit in the rest of the page area, the layout moves the table up
until it fits (D87 point 1). On 2026-12-09 two chains of the review found
that Word does not do this. In `float-t-loop2.doc`, `float-t-loop3.doc`,
`float-t-late.doc` and `floattable-compat14.docx`, Word keeps the table
at its anchor, and it breaks the table across pages. The four files score
above 10 against Word.

## The decision

The maintainers decided on 2026-12-09:

1. A table that floats in `docx` or `msdoc` stays at the position that its
   anchor gives. The layout does not move it up to make it fit, except
   when the whole table fits below its anchor, as step 2 of the build
   says. The maintainers confirmed this step on 2026-12-14.
2. When such a table passes the bottom of the page area, it breaks across
   pages, as D87 points 2 to 4 say.
3. A frame of `odf` keeps the rules of D60 and D87.

## Build

The layout has the property `-ivy-float-break`. Its initial value is
`area`, which keeps the rules of D60 and D87. `docx` and `msdoc` give the
value `anchor` to each table that floats. The code is in
`internal/layout/layout_page_float.go` and `layout_page_fit.go`.

The anchor of a table is the place where the table is in the text. With
`anchor`, a table at a position from the page or from the margin works in
this way:

1. The layout measures the room between the anchor and the bottom of the
   page area.
2. When the whole table fits in that room, the table goes to its
   position, as D60 says. A table that passes the bottom of its area then
   moves up until it fits, as Word moves the table of
   `float-t-nofit.docx`.
3. Else the table goes to its position, and does not move up. The page
   keeps the rows that fit in the room, and at least one row. The rest
   goes on to the next page, as D87 says. The text before the anchor
   wraps around the rows on the page as if the whole table were there.
4. The text before the anchor can wrap around the table, so the anchor
   can move down when the page is made again. If a table that fit in step
   2 then no longer fits, the page is made again once with the rows that
   fit (`float-t-late.docx`).
5. If the rows of a table that broke change, or if the anchor leaves the
   page, the table goes to the place of its anchor in the first layout of
   the page. The page keeps the rows that fit below the anchor there
   (`float-t-loop2.docx` and `float-t-loop3.docx`).

Steps 4 and 5 follow what Word does in the three files that they name.
No other file shows these steps in Word.
