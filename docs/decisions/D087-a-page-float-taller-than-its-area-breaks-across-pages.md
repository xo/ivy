# D87. A page float taller than its area breaks across pages

Status: Decided. Amends D60. Amended by D102.

D60 point 5 lays out a page float without a page break, so a floating table
of docx that is taller than the rest of the page lost its rest
(`libreoffice/docx/floattable-negative-height.docx` went from 10 pages to 2).
Word breaks such a table across pages. On 2026-12-08 chain 34 of the review
made the layout break it, and docx floats the tables whose `w:tblpPr` has
`vertAnchor` text.

## The decision

The maintainers decided on 2026-12-08:

1. A table at a page or margin position that is taller than its area breaks
   at the bottom of the area. A table that fits in its area still moves up
   until it fits, as D60 says and as Word does.
2. A table at a line or block position breaks whenever it passes the bottom
   of the page area.
3. The text that follows the table goes on the page of the last part of the
   table.
4. A page that holds only the rest of a table takes the page name of the
   page before it.
5. A page float stays on its page when a keep with the next block moves the
   paragraph after it to the next page.
6. docx floats a table whose `w:tblpPr` has `vertAnchor` text at `tblpY`
   from the top of the next paragraph, also when several tables share that
   paragraph.
