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

## Notes

Round 25 of the review built the rule on 2026-12-25, with `CoverageExact`
of okage v0.27.1 (okage D121):

1. The device of okage in `internal/display` strokes a path with
   `CoverageExact`. A stroke with the stroke adjustment of PDF or PostScript
   keeps the rule of `Paint.StrokeAdjust`, as point 3 of okage D121 says.
2. The device draws a stroke thinner than 0.2 pixels 0.2 pixels wide.
   MuPDF 1.28.7 draws a line of 0.01 to 0.2 pixels with about 0.2 pixels
   of ink, at 72 and at 288 dots for each inch. So a thin line does not
   disappear.
3. A width of 0 stays a hairline of okage, one pixel wide. PDF and
   PostScript give a width of 0 to the thinnest line that the device can
   draw. On 2026-12-25 the maintainers kept this rule after a measure at 72
   and 288 dots for each inch: Chrome, pdf.js, Poppler Splash, Poppler
   Cairo and Ghostscript without anti-aliasing draw a width of 0 one pixel
   wide, and the pixels of ivy are the pixels of pdf.js. Only MuPDF draws
   it 0.2 pixels wide, and Ghostscript with anti-aliasing draws it 0.27 to
   0.54 pixels wide.
4. The PDF reader, the interpreter of PostScript and the line ends of
   `vsdx` keep the width of a line. The PDF reader strokes a line of one
   segment that is thinner than a pixel, and does not fill its outline.
5. The entries with the reason `thinStrokes` are deleted. The entry of
   `pdfjs/pdf/issue7454.pdf` stays with another reason: the text of the
   file is paths, which Poppler fills darker than ivy and MuPDF.
