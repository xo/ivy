# D81. The review counts one vote for each conversion

Status: Decided. Amends D80. Amended by D86.

D80 drops a reference that the other references disagree with. On
2026-11-29 the review counted one vote for each program that draws a PDF.
The export of Microsoft Office is one PDF that MuPDF and Chrome both draw,
so its two votes always agree. LibreOffice was the outlier on 460 pages,
also where LibreOffice was right.

Most pages of the class "mixed" held an element that moved by more than 6
pixels: the review saw a missing element and an extra element of the same
shape.

## The decision

The maintainers decided on 2026-11-30:

1. The outlier rule counts one vote for each conversion of the document,
   such as the export of Office or the export of LibreOffice. The programs
   that draw the same PDF give one vote together, from the median of their
   pages.
2. The review has the class "moved". It pairs a missing element and an
   extra element of the same shape and size within a page, and counts the
   pair as moved, not as missing and extra. A page with only moved
   elements is in the class moved, not in the class mixed.
