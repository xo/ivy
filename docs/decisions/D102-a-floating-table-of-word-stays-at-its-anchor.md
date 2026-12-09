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
   anchor gives. The layout does not move it up to make it fit.
2. When such a table passes the bottom of the page area, it breaks across
   pages, as D87 points 2 to 4 say.
3. A frame of `odf` keeps the rules of D60 and D87.
