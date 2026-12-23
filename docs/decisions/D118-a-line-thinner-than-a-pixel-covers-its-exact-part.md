# D118. A line thinner than a pixel covers its exact part

Status: Decided. Amends D14.

ivy draws a line thinner than a pixel in three ways on 2026-12-23. The
layout draws it at its exact width, so the line covers part of a pixel and
looks light. The PDF reader of ivy widens it to one pixel, as hayro does.
`vsdx` widens a line of Visio to one pixel. MuPDF, the main reference for
PDF, covers the exact part of the pixel. The PDF writer test therefore
lists sheets whose thin borders differ between ivy and the PDF that ivy
writes. Excel prints its borders 8, 16 and 24 dots wide, and ivy cannot
draw that difference while thin lines are widened.

The maintainers decided on 2026-12-23:

1. A line that is thinner than a pixel covers its exact part of each
   pixel, in every format, as MuPDF draws it. No format widens such a line
   to one pixel.
2. The rule lives in one place, the device of okage, so that every format
   gets it. The work is item 3 of "Work for okage" in `docs/BACKLOG.md`.
3. The PDF reader of ivy stops widening thin lines. This differs from
   hayro, and this decision allows it, as D78 allows a fix that PDFium and
   pdf.js agree on.
4. When the rule is built, the entries with the reason `thinStrokes` in
   `test/pdfenc_test.go` are deleted.
