# D129. PDF fills a shading to whole pixels and floors the pixel grid

Status: Decided. Amends D78.

D78 lets a fix of the port of hayro differ from hayro when PDFium and
pdf.js draw the case as the fix does. Round 28 of the review found two
cases where MuPDF and Chrome, which draws with PDFium, agree, and pdf.js
does not:

1. A rectangle that a shading pattern fills covers whole pixels. ivy and
   pdf.js cover the pixels at its edges in part. This gives most of the
   score of `hayro/pdf/pattern-shading-type2-many.pdf`.
2. The pixel grid starts at the floor of the origin of the crop box on the
   device. ivy starts it at the origin itself. So a crop box at a part of a
   pixel, such as the crop box (61.2, 28.8) of
   `pdfjs/pdf/freeculture.pdf`, gives ivy a grey first column and row.

D78 does not cover these cases, because pdf.js does not draw them as the
fix does.

## The decision

The maintainers decided on 2026-12-27:

1. PDF follows MuPDF and Chrome in both cases. A rectangle that a shading
   pattern fills covers whole pixels, and the pixel grid starts at the
   floor of the origin of the crop box on the device.
2. The code holds a comment `Port:` that says how hayro differs and names
   this decision, and a test shows each case, as point 2 of D78 says.
3. Point 3 of D78 holds for any other difference from hayro.

## Notes

Round 30 of the review built the first case on 2026-12-27, and measured
MuPDF 1.28.7 and Chrome with test pages at 96 dots for each inch:

1. MuPDF and Chrome fill each pixel that a rectangle with a shading
   pattern touches. ivy now does the same in `internal/hayro/render`, when
   the transform keeps the rectangle straight. A rectangle in a tiling
   pattern or in a glyph of Type 3 keeps its exact edges.
2. MuPDF puts the origin of the CropBox at the origin of its device. So a
   page that renders its CropBox starts the pixel grid at the CropBox
   itself, as ivy did before. A bar at 100 points on a CropBox at 61.2
   points covers the same parts of the pixels in MuPDF and in ivy.
3. When MuPDF renders another page box, such as the MediaBox of D31, it
   keeps that grid, and the page box starts at the floor of its place on
   the grid. The image of MuPDF is then 1 pixel larger, such as 817 by
   1057 pixels for the MediaBox of 612 by 792 points of
   `pdfjs/pdf/freeculture.pdf`, where `ivy.RenderImage` makes 816 by 1056.
4. Round 30 moved such a page box in `pdf` onto the grid of MuPDF. The
   pixels then matched MuPDF better: the mean difference of the MediaBox
   of page 1 of `freeculture.pdf` went from 11.13 to 2.99. But the review
   scales a page of ivy to the size of the reference first, and that
   stretch moved the page again. The MediaBox rows of the file got worse in
   the review, from 5.11 to 8.78 at the worst. So round 30 did not keep
   this part. It needs the size of MuPDF too, and D130 lets only `djvu`
   give a size of its own. This is a question for the maintainers.
5. The grey first column and row of page 1 of `freeculture.pdf` come from
   the edges of its image. MuPDF moves the edges of an image to whole
   pixels, and ivy keeps them as pdf.js draws them (D78).
