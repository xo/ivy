# Backlog

This document holds the work that is known and not done, with where it came
from. When an item is done, delete it, and record anything that was decided
in `docs/decisions/`.

## Units in progress

A unit is one package, or one file of a port with its tests. Claim a unit
here before you start it, with the date. When the change is committed,
delete the claim.

No unit is in progress on 2026-12-09.

## Found by the visual review

The review command in `test/cmd/review` renders the corpus of
`test/review/corpus.tsv` beside reference programs. Its runs of 2026-11-17
found these faults. Each item names a file of the corpus.

1. Remove the white seam where two images of `pdfjs/pdf/a1-plans.pdf` meet at
   x = 396.6 pt. The images are in tiling patterns. The edge of the fill of
   each pattern, the clip in its cell and the edge of its image are
   antialiased at the same part of the same column of pixels, and their
   coverages multiply. MuPDF snaps a rectangular clip and the edges of an
   image to whole pixels. A test that moved the edges of each image out to
   whole pixels made the seam darker, but it stretched the images and failed
   the oracle test `image_inline_2`. Source: `internal/hayro/render`,
   2026-11-18.
2. Measure in Word whether an empty last line of a table cell can pass the
   bottom of a page by its descent. The cached Word pages of the corpus give
   no such case. LibreOffice 26 does not let it pass, in a cell or in the
   body: a test that moved the bottom of the page in steps of 0.05 points
   moved the line at its full height. D52 says that LibreOffice keeps such a
   line, and `odf` turns on `-ivy-page-overflow`. Source: `internal/layout`
   and D52, 2026-11-27.
3. Find the default height of a row on the screen, S, for a font and a size
   that `measuredRows` of `internal/sheet` does not hold. ivy takes P from the
   face that draws the font, and S as P at 96 dots per inch, rounded up. This
   S is right for 6 of the 10 measured fonts that Windows has. It is 1 to 3
   pixels low for Courier New, MS PGothic and Century Gothic, and 1 pixel high
   for Verdana. Times New Roman of 20 and 26 points is 1 to 2 pixels low in
   `poi/xlsx/landscape-a4-tables.xlsx`. Excel prints 17 of the 156 rows of set
   heights of `xlsx/testdata/row-heights-*.xlsx` 1 dot away from trunc(h × P /
   S), in both directions. Source: `internal/sheet`.
4. Measure the page floats of D60 in Word, with the files `float-*.docx` of
   `docx/testdata` and `float-*.doc` of `msdoc/testdata`. LibreOffice 26.8
   places the floats of these files within 0.05 inch of ivy, except for two
   files. In `float-t-loop2`, LibreOffice moves the anchor with the table to
   page 2, and ivy keeps the table on page 1, as D60 decides. In
   `float-t-nofit`, LibreOffice cuts the table at the bottom of the paper, and
   ivy moves it up until it fits. The meaning of inside and outside on the
   vertical axis is not measured. Source: `msdoc`, `docx`, `odf` and the
   layout, D60.
5. Compare the path gradient "shape" of a focus out of the shape with
   PowerPoint. ivy puts the first stop where the ray from the focus enters the
   shape, and the last stop where the ray leaves it. On slide 4 of
   `pptx/testdata/path-gradients.pptx`, the star of ivy differs from
   PowerPoint. ivy draws a shape whose box has its center out of the shape, or
   on its outline, with the path "circle" about that center, as PowerPoint
   draws the moon. The rule of PowerPoint for this is not known. Source:
   `internal/drawingml`.
6. Measure in Excel how it fits a row when it opens a file. ivy counts the
   lines of text that wraps with the widths of Calibri (`TextWidth`), and it
   estimates the height of rotated text. An empty cell takes one line of its
   font. A row without cells keeps its height. A row keeps the height of its
   file when that height is at most 2 pixels or 10 percent away from the fit.
   These rules come from 4 files of the corpus and are not measured. Source:
   `internal/sheet`.
7. Compare the WordArt of `internal/odraw` with PowerPoint. The warps read
   their adjust values with the defaults that LibreOffice draws. The rings
   (142, 143), the buttons (147, 151), the curves (152, 153) and the two mixes
   (166, 167) draw as plain text. LibreOffice puts one line of 166 and 167 in
   the first band, and the bands of more lines are not known. The shift of the
   waves (adjust2) is left out, and so are fKern and gtextFShadow. A file with
   WordArt of each kind can give the size of the text along an arch. Source:
   `internal/odraw`.
8. Compare a chart of Excel 97 without the records ShapePropsStream with
   Excel. `msxls` reads the theme of the record THEME, and a workbook without
   one takes the theme of Office 2007. The corpus has no such chart. Source:
   `msxls`.
9. Put the caption "Figure 2" of `libreoffice/odt/tdf146272.odt` 4 pixels
   higher, as LibreOffice does. In LibreOffice, a line that holds objects as
   characters and no text has no descent. `odf` does this only for an object
   that is alone in its paragraph. Here the picture is followed by text that
   wraps to the next line. Source: `odf` and the layout, 2026-11-27.
10. Number the lines of the frames of `odf` with `text:count-in-text-boxes`.
    LibreOffice numbers the lines of each frame from 1, apart from the count
    of the body. D56 gives no number to the lines of a float. Source: `odf`
    and D56, 2026-11-27.
11. Measure the picture effects of Word with more values. The contrast and the
    brightness of `internal/drawingml/recolor.go` come from the washout, the
    brightness of 75 percent and the contrast of 75 percent of pages 4 and 5
    of `poi/doc/floating-pictures.doc`. With a contrast below 1, Word adds
    less of the brightness, and the rule of ivy for this fits only the
    washout. On 2026-11-19 a script made pictures with 9 other values through
    COM in the Windows VM of the review, but Word 2024 stopped when the script
    saved or exported the document, so these pictures have no reference.
    Source: `internal/odraw`, 2026-11-19.
12. Measure in Word how it draws the borders of a row that a page break
    splits. `odf` gives `box-decoration-break: clone` to its tables and its
    cells, so the layout draws the borders of a split cell on both pages, as
    LibreOffice does. `docx`, `msdoc` and `rtf` keep the rule of WeasyPrint,
    with no border at the split. No file of the corpus with a reference of
    Word has a split row. Source: `docx`, `msdoc` and `rtf`, 2026-11-21.
13. Measure `w:tblOverlap` never and `allowOverlap` 0 in Word. LibreOffice
    26.8 moves a table with never below the earlier floating tables that it
    covers, and ivy does the same. LibreOffice does not move a picture with
    `allowOverlap` 0, but ivy moves it, as ECMA-376 says. Source: `docx`, the
    layout and D60, 2026-11-25.
14. Measure the narrowest part of a line next to a picture that Word fills
    with text. LibreOffice 26.8 fills a part of any width that holds the first
    word. No Word page of the corpus has a part narrower than 0.25 inch, so
    the layout leaves such a part empty. Source: the layout and D63,
    2026-11-27.
15. Decide whether an ebook makes the text of a spine file smaller when its
    content is wider than the page, as calibre does. calibre lays out such a
    file up to 1.5 times wider and scales it down, so 346 of the 498 Letter
    pages of `idpf/epub/linear-algebra.epub` show text at 1/1.5 of its size.
    ivy gives 563 pages on US Letter and 533 on A4, against 498 and 457. On
    the files that calibre does not shrink, ivy gives 77 pages against 79 on
    US Letter, and 65 against 65 on A4. The lines that hold an inline formula
    with scripts are not higher than in calibre. Source: the layout and
    `internal/formula`, 2026-11-27.
16. Measure the Arabic fields of `datasets/csv/country-codes.csv` as
    LibreOffice does. LibreOffice shapes them in its fallback font, DejaVu
    Sans on the machine of the review, and makes columns 31, 33 and 44 225.7
    points wide. `csv` measures each character in Noto Arabic and gives 251.2
    points, so the bands on A4 landscape differ from column 31 on. The other
    columns match within 0.3 points. Source: `csv`, 2026-11-27.
17. Check where Office draws the axis of categories of a waterfall chart of
    Office 2016 with negative totals. `internal/chart` puts it at the bottom
    for a box and whisker chart only. Source: `internal/chart`, 2026-11-25.
18. Give the pages that start in a continuous section of `docx` the margins of
    that section, with headers that follow them, as Word does in
    `libreoffice/docx/mixed-orientation.docx`. Since 2026-11-27 the section
    has its own left and right margins. In CSS a change of the named page
    forces a page break, so the layout needs a property that names the page of
    the later pages without a break. Source: `docx`, 2026-11-27.
19. Measure whether Word adds the top and bottom margins and the borders of
    the cells to a row of exact height. No file of the corpus with a Word page
    has such a row with cell margins: no `.docx` has `hRule="exact"`, and the
    exact rows of `libreoffice/doc/landscape-letter-form.doc` have no top or
    bottom margins. Source: `docx` and `msdoc`, 2026-11-27.
20. Color the code of the review as Shiki does where transit does not tell the
    tokens apart: the names of functions in Go, `*` in SQL, the references to
    classes in Python and JavaScript, and `$` in bash. Shiki colors them by
    their context. It needs work on the grammars of transit. Source:
    `test/review`, 2026-11-25.
21. Read more of the metroBlob (property 0x03A9) of a shape that PowerPoint
    2007 or later wrote into a .ppt file. `msppt` takes only `marL` and
    `indent` of its paragraphs, when the number of paragraphs matches.
    PowerPoint draws the whole DrawingML shape when the checksums of
    `drs/downrev.xml` (shapeCheckSum and textCheckSum) match the binary shape.
    Source: `msppt`, 2026-11-25.
22. Measure the line ratio of Century Gothic, 1.2261, which `docx` and `msdoc`
    give to Century Gothic and to URW Gothic. It is not read from the font.
    Page 1 of `poi/doc/floating-pictures.doc` matches Word with it. Source:
    `docx` and `msdoc`, 2026-11-25.
23. Draw the fills and the borders of the pivot styles of `xlsx`, such as
    PivotStyleLight16. See `poi/xlsx/pivot-table.xlsx`. `xlsx` draws the
    table styles from `xlsx/testdata/ecma/presetTableStyles.xml`, and the
    file also holds the pivot styles. Its generator must take them too.
    Source: `xlsx`, 2026-11-25 and 2026-11-29.
24. Measure the step of the indent of Excel with more fonts.
    `sheet.IndentStep` is 8.25 points, which fits Arial 10, and Excel does not
    scale it with the page. Century Gothic 9 gives about 9 points. Source:
    `internal/sheet`, 2026-11-25.
25. Put the boxes of a footnote of an ebook from right to left when the
    document is from right to left. On page 17 of
    `idpf/epub/regime-anticancer-arabic.epub`, the root has `dir="rtl"`, and
    the text of the page is from right to left. The footnote puts "[1]" at the
    left and the year at the right, as a line from left to right does. Source:
    the layout, 2026-11-26.
26. Place a frame of `odf` in an area of the page (`style:horizontal-rel`
    page, page-content, page-start-margin or page-end-margin) in a table cell,
    a frame, a header, a footer or a section with columns. LibreOffice 26.8
    places it from the page. A frame at `svg:x` 5 inches from the page,
    anchored in column 1 of a section, goes into column 2, and the text of
    column 2 wraps around it. The layout has no horizontal position from the
    page, so ivy floats the frame at the edge of the column. Source: `odf` and
    D63, 2026-11-27.
27. Measure the files `float-*.rtf` of `rtf/testdata` in Word, with a picture
    that has `\shpbymargin`, `posh`, `posv` or `\shpwr1`, which LibreOffice
    26.8 ignores. A frame without `\pvmrg`, `\pvpg` or `\pvpara` takes its
    place from the margin, as in LibreOffice, and a frame without a wrap word
    wraps around, as the default of sprmPWr of MS-DOC says. LibreOffice puts
    the text above and below such a frame. Source: `rtf`, D60 and D63,
    2026-11-27.
28. Measure in Word a drawing of `wp:wrapTopAndBottom` from its paragraph in a
    section with columns. It is still a block at its anchor. Source: `docx`
    and D60, 2026-11-27.
29. Measure in Word why it puts the table INSTRUCTIONS of
    `poi/docx/form-footnotes.docx` on page 3. By its size it fits on page 2:
    the table ends at about 733.5 points, and the body ends at 737.3 points.
    The only row of the table holds a paragraph "Heading 5" with keepNext.
    Word can keep such a row with the paragraph after the table. Source:
    `docx`, 2026-11-27.
30. Decide the size of the math of MathML next to the text. MathJax in calibre
    scales a formula so that its x-height matches the x-height of the text, so
    the math of `idpf/epub/linear-algebra.epub` is about 1.2 times larger in
    calibre than in ivy. ivy sets the math at the font size of the text.
    Source: `internal/formula` and the layout, 2026-11-27.
31. Wrap no text around a frame in a header or a footer of `odf`, as
    LibreOffice 26.8 does. ivy wraps the text of the header around the frame
    of `odf/testdata/float-center.odt`. Source: `odf`, 2026-11-27.
32. Give a table of `odf` with `table:align` margins the width between its
    margins, also when it has `style:width`, as LibreOffice 26.8 does. In
    `odf/testdata/table-relative.odt`, LibreOffice ignored a `style:width` of
    4 inches on such a table and wrote the table without it. ivy uses
    `style:width`. Source: `odf`, 2026-11-27.
33. Center the line of a VML shape on its outline, as Word does. ivy draws the
    line as a CSS border inside the box. On pages 1 and 2 of
    `libreoffice/docx/mixed-orientation.docx`, the ellipse and the rectangle
    are 0.375 point to the right of those of Word. Source: `docx`, 2026-11-27.
34. Read the top of `wp:effectExtent`, and the effects of a drawing with the
    wrap top and bottom. No file of the corpus has one. Source: `docx`,
    2026-11-27.
35. Read sprmPFWidowControl (0x2431) of `msdoc`, and its sprm of Word 6.
    `msdoc` keeps 2 lines together in every paragraph, from the CSS default. A
    `.doc` file that LibreOffice 26.8 saves without the control writes
    sprmPFWidowControl 0, and LibreOffice then leaves 1 line of a paragraph at
    the bottom of a column. Measure the default of Word on a cached page
    before you change it. Source: `msdoc`, 2026-11-27.
36. Measure how Word and Excel move or shrink a pie with automatic layout to
    make room for the labels outside it. ivy shrinks the pie until the widest
    label fits. No cached page of Office shows a pie with automatic layout and
    labels outside it. Word keeps a label that its manual offset puts out of
    the chart 3.75 points inside the side of the chart, on page 2 of
    `libreoffice/docx/pie-chart-data-labels.docx`. Source: `internal/chart`,
    2026-11-27.
37. Draw the border of a run, `w:bdr` with `w:frame`, around an inline drawing
    of `docx`. On page 2 of `libreoffice/docx/pie-chart-data-labels.docx`,
    Word draws a border of thinThickSmallGap of 3 points around the chart, and
    ivy draws none. Source: `docx`, 2026-11-27.
38. Measure in PowerPoint the shapes of Office Drawing whose geometry follows
    LibreOffice: the ribbons 53 and 54, which map to ribbon and ribbon2, an
    arc with other angles, whose box holds the arc and the center of its
    circle, the head of the circular arrow, which ECMA-376 puts on the ring,
    and the U-turn arrow. Source: `internal/odraw`, 2026-11-27.
39. Draw the line of a line callout (41 to 52, 178 to 181) of Excel 97.
    `msxls` draws nothing of the line that goes left of the box, though
    `Bleed` now holds it. Source: `msxls`, 2026-11-27.
40. Draw a PICT picture of Office Drawing as a vector picture. `odraw.Data`
    turns it into a PNG at 4 pixels per point, with the Go fonts only, because
    `drawingml.Picture`, the layout and the recoloring read only raster,
    metafile and SVG data. `pict.Open` and `Picture.Draw` give the display
    list. The fonts of `ivy.Config` do not reach `odraw.Data`. Source:
    `internal/pict`, 2026-11-27.
41. Compare the QuickDraw drawing of `internal/pict` with a reference. No file
    of the corpus has a PICT picture, and LibreOffice does not load the test
    pictures. These choices are not checked against any reference: one last
    rectangle that the "same" opcodes of rectangles, rounded rectangles, ovals
    and arcs share, the direction of the opcode Origin, ChExtra, which the
    package skips, outline and shadow, which draw as plain text, and the
    arithmetic modes, which draw as patCopy. Source: `internal/pict`,
    2026-11-27.
42. Let `wordCollector` of `test/pdfenc_text_test.go` implement
    `display.GlyphStroker`, so that the text test of the corpus checks the
    words of outlined text. Source: `test`, 2026-11-27.
43. Bend the WordArt of a `wps` shape of `docx` with its preset text warp
    (`a:prstTxWarp` of `wps:bodyPr`). `docx` draws the text box of a shape
    through HTML, and only the shapes of `internal/drawingml` bend their
    text (`internal/drawingml/wordart.go`). No file of the corpus has one.
    Source: `docx`, 2026-11-29.
44. Compare more WordArt of DrawingML with PowerPoint. The warps of
    `internal/drawingml` come from `presetTextWarpDefinitions.xml`, and only
    page 1 and page 2 of `libreoffice/pptx/slides-3x2.pptx`, an arch and a
    wave, are measured. PowerPoint keeps each glyph of an arch rigid, where
    ivy bends it, so the glyphs at the ends of a tight arch are narrower
    than in PowerPoint. The buttons draw as plain text, and the bands of
    textDeflateInflate and textDeflateInflateDeflate share the lines evenly,
    which is not measured. Source: `internal/drawingml`, 2026-11-29.

45. Read the piece table of a fast-saved document of Word 95 for Chinese,
    Japanese or Korean (wIdent 0xA697 to 0xA699). `msdoc` reads its text in
    the code page of the summary information, with the characters of two
    bytes, but `poi/doc/bug51944.doc` loses some of its paragraphs, which
    Word 95 for Chinese saved fast. Source: `msdoc`, 2026-11-29.

46. Draw a picture behind the text (`behindDoc`) of `docx` that starts above
    the page area from its place. In `libreoffice/docx/tdf161718.docx`, a
    picture at -58.1 points from its paragraph at the top of the page starts
    at 12.75 points in LibreOffice. The layout puts it at 18.7 points, but
    the page shows it from the top of the page area, at 70.85 points.
    Source: `docx` and the layout, 2026-11-29.

49. Draw the lines that are thinner than a pixel in one way. The PDF reader
    widens a stroke that is thinner than a pixel to a pixel, as hayro does,
    and the layout draws a thin line at its width. This gives two
    differences in `TestPDFEnc`, which lists the files in `pdfencDiffers`:
    1. The written file of `pdfjs/pdf/issue7454.pdf` holds the lines of its
       table as fills of 0.25 points, so ivy and MuPDF draw them grey, and
       ivy draws the source black.
    2. The layout draws the thin borders of `poi/xls/36947.xls` and of
       `libreoffice/odt/tables-move-backwards.odt` grey, and the PDF reader
       draws the same strokes of the written file black.

    Source: the test module, 2026-11-29.

53. Print the sheets as Excel does in these cases:
    - Excel prints an empty band for the empty cells of "Hires by
      Location" of `poi/xlsx/45540-classic-header.xlsx` (columns E to I,
      with wrap or italic), and not for centered cells (`54288.xlsx` rows
      90 to 94) or cells with the font of a link. Find the rule.
    - The free space at the foot of a page of Excel lies between 0.54 and
      1.56 points. `poi/xls/42464-exp-ptg-ok.xls` breaks with 1.92, maybe
      from the errors of the fitted heights of its rows.
    - The width of the column of row numbers is measured from one file
      only. The footer code &F (the name of the file) prints nothing.
    - The rows in MS PGothic of `poi/xls/landscape-a4-japanese.xls` (22.43)
      are higher than in Excel.
    - ivy extends the print range for a text that overflows the last
      column, as `poi/xls/28772.xls` and
      `poi/xls/basic-expense-template-2011.xls` show. Find the rule of
      Excel with more files.
    - Find the height of a row on the screen in pixels for the fonts
      other than Arial 8, which is 15 pixels (`poi/xls/57925.xls`).
    - Find the padding of a wrapped cell. `poi/xls/42464-exp-ptg-ok.xls`
      needs at least 4 pixels, and `poi/xls/51626.xls` looks closer to 2.
    - The thin borders of xls print darker and thicker than in Excel
      (`poi/xls/landscape-a4-drawing.xls`).

    The Windows VM lacks Aptos Narrow, so the references of
    `repo/xlsx/chart-data-table.xlsx`, the treemaps and the sunburst are
    about 15% too wide. Source: the review,
    2026-11-29.

54. Lay out the text of Word as Word does in these cases:
    - Word places the bar of the footer of
      `libreoffice/docx/tdf164905.docx` from the bottom margin about 8
      points higher than the margin. Find why.
    - Word places the picture of `tdf97090.docx` from the top of its
      paragraph before its space before, above the top margin, and the
      layout clamps it to the top of the page area.
    - Word keeps "(Y/N)" whole, where D77 lets a line break after "/"
      (`libreoffice/docx/tdf138612.docx`). It needs more files.
    - The synthetic small capitals of Word measure about 0.74 of the size
      (`tdf136588`), where the layout takes 0.8 as LibreOffice does.
    - `tdf112352.docx` and `mixed-orientation.docx` disagree on whether
      Word gives a line to the empty paragraph that ends a section of
      columns.
    - A line that holds only inline pictures seems to get no descent of
      the font in Word (`poi/docx/stress017.docx`).
    - msdoc and rtf can set `-ivy-trailing-height` too.
    - Find whether Word shrinks the spaces of justified lines in the modes
      11 to 14 of docx and in RTF. Only mode 15 shows it.
    - Find the meaning of the flag fExpShRtn of msdoc with a .doc that has
      a line break in a justified paragraph.
    - Column 2 of page 1 of
      `libreoffice/docx/tdf104061-table-section-columns.docx` is about 10
      pixels higher than in Word around its title lines, so the cell with
      "www.clarerotary.org.au" fits on page 1 in ivy, and the row
      "Tonight's Meeting" stays in column 1.
    - Find whether `msdoc`, `rtf` and `odf` also cap the distance of the
      header at the margin, as `docx` did before 2026-11-29.

    Source: the review, 2026-11-29.

55. Lay out Word 97 to 2003 and RTF as Word does in these cases:
    - The export of Word to PDF draws no paragraph border in any format,
      but it keeps their space: 9 doc files and 5 docx files of the corpus
      show it, such as `poi/doc/n325936.doc` and
      `libreoffice/docx/tdf139948.docx`. The review needs a reference of
      Word made on the screen, or through another export, for paragraph
      borders.
    - Check `sprmSGprfIhdt` (0x3014, from the Word 6 code 153) and the
      offsets of the stream `\x03PIC` (the size at 20 and 24, the scale at
      44 and 48, measured from one file) against [MS-DOC].
    - The body lines of Times New Roman of 12 points of
      `poi/doc/20-force-on-a-current-s00.doc` are about 13.1 points high in
      Word, and 13.8 in ivy.
    - The linked pictures of `poi/doc/bug51890.doc` (12.97) wrap the text
      in another way than Word.
    - Word gives the cells of the footer table of
      `libreoffice/rtf/tdf153195.rtf` 8 points of space after them, and
      not those of the body. Two floats of
      `tdf153613-anchored-after-pg-break5.rtf` placed from their paragraph
      cannot sit side by side within their distances of wrap.
    - Word puts the floating table of `repo/doc/float-t-loop2.doc`,
      `float-t-loop3.doc` and `float-t-late.doc` at the place of its anchor
      in the text, and breaks it, even above the anchor.

    Source: the review, 2026-11-29.

56. Draw PowerPoint as PowerPoint does in these cases:
    - The text of `poi/ppt/npe.ppt`, with a line spacing of 110%, is 3 to 4
      pixels lower than in PowerPoint. A space below the line fits npe.ppt
      but breaks `poi/pptx/60810.pptx` at 150%. Find the rule of
      PowerPoint for a spacing in percent.
    - At 110% the first line of `npe.ppt` is higher in PowerPoint by about
      0.1 times 1.2 times the size times the ratio of winAscent.
    - `with-textbox.ppt` at 130% is 4 pixels off, where the rule of the
      first line predicts 12, and the files at 150% match the current rule.
      Measure them with `mutool stext`. No font of the module fonts has
      the mailbox of Wingdings (U+1F4EA to U+1F4ED, U+272D, U+2709).
    - textButton with two or three paragraphs draws flat. A shape with no
      fill and no line probably gives its shadow to its text.
    - The shading of `fillShadeScale` on page 1 of `poi/ppt/41246-2.ppt`
      differs from LibreOffice, which shades in a line. The file has no
      Office reference.

    Source: the review, 2026-11-29.

57. Settle these points of the review of D80:
    - `test/review/reference-faults.tsv` marks a whole reference, not one
      program that draws it, so a fault of pdf.js alone cannot be marked.
      MuPDF draws six documents wrong, and they make most of the mean of
      pdf: `perf-text-transformed.pdf`, `pattern-shading-type6-2.pdf`,
      `colorspace-cos.pdf`, `colorspace-atan.pdf`, `forms.pdf` and
      `issue13316-reduced.pdf`.
    - Chrome and pdf.js draw no hatched backdrop through the knockout
      groups of `pdfjs/pdf/knockout-groups.pdf`, and MuPDF and ivy do.
    - Most mixed pages drift by more than 12 pixels, such as rows that
      grow, or hold other content. The shift search cannot change them.
    - A metafile compared by GDI+ and Inkscape has no PDF for a third vote,
      so 105 documents have a low confidence.
    - Look at the 396 documents under 3 whose new class is a fault with a
      high confidence, such as `libreoffice/docx/starbats-bullet.docx` (no
      bullets), `libreoffice/odt/table-extrusion1.odt` (no table border)
      and `poi/doc/bug45269.doc` (no frame).

    Source: the review, 2026-11-29.

58. Set the ebooks as calibre does in these cases:
    - D68 keeps a line break before "\n　　", and calibre does not. It
      gives most of the extra pages of `gutenberg/epub/pg24264-images-3.epub`
      (444 where calibre gives 421).
    - calibre reads XHTML as HTML, so `xml:lang` does not count for
      `:lang()`. ivy counts it, so `html:lang(ja)` of jlreq applies only
      in ivy.
    - calibre takes the language of the book for the font of CJK text,
      and gives a text file no language, so it takes MS Gothic for
      `gutenberg/txt/pg24264.txt` where ivy takes YaHei. It needs
      `Source.Language` and the order of Fontconfig for text without an
      East Asian language.
    - calibre removes the fake margins: the `margin-left: 2em` of an
      element goes for every element of the same computed style when one
      of them holds 5 or more blocks, as in the header and footer divs of
      Gutenberg.
    - The text area of calibre is about 1 pixel wider than the page less
      its margins (721 pixels on Letter), so `testfb2book.fb2` drifts.
      Measure how Chromium rounds the page area.
    - The style sheet of `7zip/chm/7zip.chm` has a brace that is never
      closed, which the nesting of CSS of Chromium reads in another way.
    - The cache key of the references holds the path of the repository, so
      a review from a worktree runs calibre again.
    - The selector `:has(> a > b)` with two combinators never matches in
      cssselect2 of okage, and `:has(> a:has(> b))` does.

    epub, mobi and HTMLZ lay out with the media type screen, as calibre
    does. Source: the review, 2026-11-29.

59. Set the documents of text as calibre and Chrome do in these cases:
    - calibre joins indented lines too, such as a table of contents or a
      poem. D34 rule 2 keeps them, and D84 keeps D34, so the text of
      `gutenberg/txt/pg11.txt` [A4 landscape] stays about 8 lines below
      calibre (21.71).
    - Markdown wraps code lines where Chrome lets them run past the page,
      and keeps a heading with the next block. Both move the pages.
    - Thai needs line breaks with a dictionary of words. calibre breaks
      inside words.
    - The pages of long books drift: the text of calibre can be up to
      about 1 pixel wider than the page less its margins, Chrome leaves
      one line at the top of the next page in place of moving a paragraph
      of 3 lines, and the CJK line heights come from the fonts of the
      machine of the reference.
    - `gutenberg/txt/pg24264.txt` has about 55000 paragraphs, and its PDF
      takes 1 GB to write. A review of the kind txt needs `-j 1` under a
      cap of 6 GB.

    Source: the review, 2026-11-29.

60. Lay out OpenDocument as LibreOffice does in these cases:
    - LibreOffice wraps the text of both columns of a section around a
      page frame (`libreoffice/odt/tdf152106.odt`).
    - Put the footnotes of a page with columns in their columns
      (`libreoffice/odt/tdf145826.odt`, 10.86). Column 2 also drops the
      space before its first heading, where LibreOffice keeps it.
    - Measure the threshold of the automatic color of the text with a file
      of grays between the lumas 114 and 153 (ivy takes 127.5), and take
      the backgrounds of frames and pages into account.
    - LibreOffice draws small pictures that it enlarges without smoothing,
      and ivy blurs them (`tdf148897.odt`).

    The MuPDF reference of `libreoffice/odt/tdf122800.odt` is wrong (the
    Chrome reference scores 2.6), and the cache holds failed references of
    LibreOffice for some odt documents, such as `tdf152307.odt`. Source:
    the review, 2026-11-29 to 2026-12-09.
61. Lay out Word documents as Word does in these cases:
    - A floating table whose only row holds a nested table cannot split
      as a float (`libreoffice/docx/tdf170630.docx`, `tdf170620.docx`).
    - Word breaks the table of `libreoffice/docx/floattable-compat14.docx`
      although it fits in its area. Measure the compatibility mode of Word
      2010.
    - The second paragraph of `libreoffice/docx/tdf97090.docx` does not
      wrap beside the picture of the first one.
    - A table anchored to the text after a paragraph of a frame is not
      placed.
    - Find whether a table with `vertAnchor` text floats from the top of
      the next paragraph before or after its space before. Only
      `tdf97090.docx` was measured, and its paragraph has no space before.
    - The header of `poi/docx/stress017.docx` with a text box of
      `wrapTopAndBottom` is 3 to 7 pixels too high, and the last line goes
      to page 2.
    - The lines with math of `poi/docx/stress007.docx` are 1 to 2 pixels
      shorter than in Word.

    The Windows VM lacks Noto Sans
    (`libreoffice/docx/floattable-deleted-anchor.docx`) and Traditional
    Arabic (`poi/docx/stress011.docx`). Source: the review, 2026-11-29 and
    2026-12-08.
62. Draw the drawings and the pictures as their programs do in these
    cases:
    - Draw the pages of binary Visio files (`vsd`) and of Publisher files,
      such as `poi/vsd/visio-with-embedded.vsd` (52.80) and
      `poi/pub/sample-newsletter.pub` (54.14), as phase 10 of
      `docs/PLAN.md` (D83, D94). Install Visio and Office 2021 with
      Publisher on the Windows VM first, for the references.
    - The formulas of vsdx need THEMEVAL, LUM and LUMDIFF for colors, in
      `vsdx/eval.go`. The frame of `poi/vsdx/test.vsdx` stays gray where
      Visio draws it blue.
    - WPF draws nothing for the VisualBrush path at the bottom right of
      the page of `microsoft/xps/mb02.xps`, and ivy and libgxps draw it.
    - `tika/ai/test-ai-ps.ai` holds only comments: Ghostscript gives no
      page, and ivy gives one blank page.
    - GDI+ draws the text of `poi/emf/simple-emf-windows.emf` bold and the
      edges of its AlphaBlend icons opaque. Inkscape scores 13.3.
    - The font "Euclid Symbol" of `poi/wmf/64716-image3.wmf` is not a
      symbol font in ivy. GDI+ falls back in the same way.
    - The page of `repo/eps/tiff8-preview.eps` is 22 pixels wide in ivy and
      21 in Ghostscript, from the rounding of its size.

    `test/review/reference-faults.tsv` marks the references of
    `poi/vsdx/test.vsdx` (LibreOffice), `poi/wmf/santa.wmf` (GDI+),
    `psd-tools/psd/32bit.psd` (ImageMagick) and `microsoft/xps/mb01.oxps`
    (libgxps) as wrong. Source: the review, 2026-11-29.

63. Draw the art borders of Word in these cases:
    - msdoc and rtf draw no page borders (`sprmSBrc*` and `\pgbrdr`), so
      they need page borders before art borders.
    - An art border does not take `w:color`. Word recolors the black
      borders.
    - Word can round down the number of pictures of a side, not to the
      nearest. `poi/docx/stress004.docx` cannot tell the two apart.
    - The corners of babyRattle, heartBalloon, iceCreamCones and
      paperClips are not square, and ivy stretches them to a square. Check
      this against Word.
    - The corpus has no other document with an art border. Add one with
      apples or stars and a reference of Word.

    Source: chain 27 of the review,
    2026-11-29.

64. Finish phase 9, the layout of SmartArt (D76, D89):
    - custLinFactNeighborX and Y: find the size whose fraction the move
      is.
    - The rule w with fact in lin: PowerPoint shrinks the spaces of
      sibTrans to 13% and the nodes to 46% in hProcess9, where ivy shrinks
      both evenly. One sample is not enough.
    - The accent shapes of pyra, hierAlign and the styles of the branches,
      and the rotation of the text (autoTxRot, txDir, vertical text).
    - A composite inside lin does not grow to fit a scaled child, and
      hierarchy4, orgChart1 and AccentedPicture differ from PowerPoint by
      11 to 100%.
    - The fill of a picture with negative insets of fillRect, and the
      small pictures that PowerPoint scales by the nearest neighbor
      (`libreoffice/pptx/tdf93830.pptx`).
    - A built-in layout without its part is still left out (D76 point 2).
    - `near()` of `xlsx/util_test.go` uses an unsigned subtraction, so it
      is always true.

    Source: the review, 2026-11-29 to 2026-12-09.

66. Finish the decisions of 2026-12-09:
    - D97: run `test/cmd/panose` on the Windows VM, so that the table of
      D91 holds the signatures of the fonts. Then make sure that
      `tdf134063.docx`, `floattable-table-row-keep.docx` and
      `floattable-deleted-anchor.docx` take Sylfaen, as Word does. The rule
      that takes the font with the fewest ranges for the first script is a
      guess. Check it against the table of the VM.
    - D98 and D99 are on only for `odf`. A section of `docx` with columns
      (`w:cols` of `w:sectPr`) can turn on `-ivy-float-scope` and
      `-ivy-column-footnotes` too. Page columns of `odf` (`style:columns`
      of a page layout) have no footnotes of each column. All the
      footnote areas of the columns take the height of the tallest, and
      the separator of a column is faint.
    - D99: Word puts the top border of a row inside the row
      (`all-gaps-word.rtf`). The double border of Word is 3 times the
      width, without the minimum of 1.5 points of ivy. The outset, inset,
      emboss and engrave borders have no gray shades. The origin of a
      skewed shadow is a rough fit, and `drawArtShadow` skips a skewed
      shadow.

    Source: the review chains 52 to 59, 2026-12-09.

67. Build the decisions of 2026-12-09, second part:
    - D102: a floating table of `docx` and `msdoc` stays at its anchor and
      breaks across pages (`float-t-loop2.doc`, `float-t-loop3.doc`,
      `float-t-late.doc` and `floattable-compat14.docx`).
    - D103: a row of `test/review/reference-faults.tsv` can name one
      program, such as `pdf/mupdf`. Then record the six documents of pdf
      that MuPDF draws wrong (item 57).
    - D104: install on the Windows VM the fonts that the documents of item
      68 name, or record their references as faults.
    - D106: the review leaves out the name of a sheet that
      `internal/sheet` draws when a sheet has no header and no footer.
    - The maintainers allow the download of MS-ODRAW, the Open
      Specification of Microsoft, for the guide formulas and the arcs of
      the paths of Office Drawing (item 68, `msppt`).

    Source: the review chains 52 to 59, 2026-12-09.

68. Fix what the review chains 52 to 59 left:
    - `docx`: the picture of `tdf97090.docx` is 5.9 points low. Word can
      measure the offset of a paragraph from above its space before.
      `stress007.docx`: the lines with Office Math are about 2 points
      taller in Word. `stress006.docx`: page 4 drifts by one line.
      `endnote-cont-separator.docx`: the separator of the endnotes is about
      4 points too high. `tdf164905.docx`: Word updated the PAGEREF fields
      when it exported the reference, so the reference is wrong.
    - `docx`: the Windows VM has no Noto Sans for `tdf134063.docx`,
      `tdf152983-1-min.docx`, `floattable-deleted-anchor.docx` and
      `floattable-table-row-keep.docx`, no Franklin Gothic Book for
      `stress023.docx`, and no Liberation Serif for `table-indent.docx` and
      probably `fdo48718-1.docx`. Record them in
      `test/review/reference-faults.tsv`, or install the fonts.
    - `docx` can take the number formats of `internal/wordnum` for Chinese,
      Japanese and Korean, and the tab after the number of `rtf`.
    - `rtf`: read `\listoverrideformat`. Word gives the Korean lines of
      `cjklist24.rtf` and `cjklist25.rtf` two pitches of the grid, because
      its fallback font is taller. Word does not open the files
      `forcepoint102.rtf`, `forcepoint75-1.rtf`, `forcepoint76-1.rtf`,
      `forcepoint-swfootnoteframe-1.rtf` and `uxtsorel.rtf`, and
      `forcepoint92.doc`, so they have no reference of Word.
    - `msdoc`: a rectangle covers the text box "Leima" of `tdf96277.doc`,
      because the order of the two shapes is wrong. `bug51890.doc` misses
      a picture.
    - `odf`: LibreOffice keeps the space before the first paragraph at the
      top of column 2 of a section (`tdf145826.odt`). It fits an image as
      a character into a cell of a frame (`tdf152106.odt`, page 3). A
      frame in a cell of `tdf116501.odt` is too low, and a text box of its
      page 2 is missing.
    - `msxls`: a DEFAULTROWHEIGHT with fUnsynced can take the default
      height of the font, as `customHeight` of `xlsx` does.
    - `internal/chart`: a series without a name is "Series 1" in ivy and
      "Series1" in Excel, in every chart format. The fallback font of
      Aptos Narrow is wider, so the labels of the treemaps wrap more.
    - `msppt`: read the guide formulas and the arcs of the paths of
      MS-ODRAW, for the rays of `missing-moveto.ppt`. Get a reference of
      PowerPoint for the gradient of `41246-2.ppt`. The reference of
      LibreOffice of `stress022.pptx` draws an empty SmartArt.
    - The ebooks: calibre finds the fake margins in the whole book, and ivy
      in each file. calibre adds a blank page after the cover of
      `accessible-epub-3.epub` in A4 landscape. The style sheet of
      Markdown keeps a heading with the next block, and Chrome does not.
      The text area of calibre is about 1 pixel wider for
      `testfb2book.fb2`.
    - The review: `text-cjk-nonembedded.pdf` is now missing, because
      Chrome and pdf.js draw its text with Droid Sans Fallback, which is
      bolder than the font of ivy and MuPDF.

    Source: the review chains 52 to 59, 2026-12-09.

## Left by the package icc

From the request of the maintainers of 2026-11-20 for the package `icc`
(D61).

1. Port the transforms of 16 bits of moxcms, `create_transform_16bit`, so
   that `icc` converts the colors of an image of 16 bits with 16 bits. It
   converts them with 8 bits now, and keeps the alpha of 16 bits. Source:
   item 4 of D61.
2. Read the ICC profile that an image file embeds, and export it from
   `icc`: the APP2 segments `ICC_PROFILE` of JPEG, which can split a profile
   across several segments, the `iCCP` chunk of PNG, the TIFF tag 34675 and
   the `ICCP` chunk of WebP. ivy reads none of them now. The reader of TIFF
   in `internal/gowemf` reads the tag 34675 only for the bitmaps of a
   metafile, and it refuses most TIFF files before the tag. iv reads the
   profile itself until then. Source: item 10 of D61.
3. An image in PQ or HLG looks dark after `FromCICP`, because moxcms has no
   tone mapping. A tone mapping for iv needs a decision of the maintainers
   first. Source: item 9 of D61.

## LaTeX

From the request of the maintainers of 2026-11-20. D62 decides how ivy
reads and writes LaTeX, and phase 8 of `PLAN.md` gives its steps.

1. Read LaTeX: put a `.tex` document on pages, with its macros, classes,
   packages, math, tables, figures, cross-references and bibliography.
   Phases 8a and 8b give the package `latex`. "Left by phase 8a" holds
   what is left. Source: the maintainers, 2026-11-20.
2. Write LaTeX with `latex/latexenc`, phase 8e of `PLAN.md`: the HTML of a
   document of the layout as LaTeX source. Nothing of it is built. Source: the
   maintainers and D62, 2026-11-20.
3. Draw the equations of Office Math of `pptx` (`a14:m`) and the formula
   objects of the presentations, the spreadsheets and the drawings of `odf`.
   Today `docx`, `html`, `epub` and the text documents of `odf` draw their
   equations, through `internal/formula`. Source: the build of 2026-11-25.
4. Give the equations the math font of the document when the font database
   holds it, such as Cambria Math for Word. Today every equation takes STIX
   Two Math of okage. Source: the build of 2026-11-25.

## Left by phase 8a

The build of phase 8a of 2026-11-21 left these items. D62 and D65 say what
was built.

1. `parseTransform` of `mathpdf.go` of upstream panics on a transform of a
   special such as `a)b(c`, which the fuzz test of `latex` found. `ivy_svg.go`
   holds the fix. ivy posts nothing to go-tex/engine (`AGENTS.md`, rule 13),
   so an update of the copy checks whether upstream changed `parseTransform`,
   and keeps the fix of ivy until it does. Source: phase 8a, 2026-11-21.
2. The engine loses the text of a document that loads the `amsmath.sty` of TeX
   Live, as `latex/testdata/math.tex` does with the tree
   `/usr/share/texmf-dist/tex`. With the files that upstream embeds, it does
   not. Find the cause in the copy of the engine. ivy posts nothing to
   go-tex/engine (`AGENTS.md`, rule 13). Source: phase 8a, 2026-11-21.
3. Draw the pages of `\includepdf` with the package `pdf`, as the figures
   are drawn. Today they are empty, because upstream rasterizes them with a
   renderer that a program wires. Source: phase 8a, 2026-11-21.
4. Load the real pgf and TikZ, which upstream loads only with its variable
   GOTEX_PGF, and add `pgfsys-gotex.def` of upstream, under BSD-3-Clause,
   to the files that the resolver gives. Today a picture of TikZ is a
   framed box. Source: phase 8a, 2026-11-21.
5. Run more than one engine at a time. The engine changes maps of its
   package when it builds a run, such as `expandableSet` in
   `primitives.go`, `etexif.go` and `readstreams.go`, so `Compile` runs
   one engine at a time. A change of upstream that builds those maps once
   lifts the limit. Source: phase 8a, 2026-11-21.
6. Map the limits of `ivy.Config` onto the limits of the engine: the steps
   of expansion, the depth of the input and the size of a paragraph. Today
   the engine keeps its own limits, and the context stops a run. Source:
   phase 8a, 2026-11-21.
7. Update the copy from upstream, which merges about 10 changes each day,
   as `docs/UPSTREAM.md` says. Source: D62.
8. The tests of the test module and the review command give the folder
   `fonts` to the formats with `os.DirFS`, and the folder now holds `lm`,
   which `fonts.FS` leaves out (D65). `test/cmd/perf` hides it, so that its
   hashes stay those of `fonts.FS`. Hide it in the others too, such as
   `test/review/render.go` and `test/galley_test.go`. The review now gives
   Latin Modern to a TeX document through `Config.TeX` too. Source: phase
   8a, 2026-11-21.
9. Report what the engine skips. In the mode that ivy uses, the engine skips
   a command or a package that it does not model, and the page loses that
   part with no error. Give the program the list of what was skipped, for
   example through `Describe`, and count it in the review. Source: the README
   of go-tex/engine, 2026-11-21.
10. Load the real files of the packages that the engine emulates: `geometry`,
    `tikz`, `hyperref`, `graphicx` and the font encodings. The engine has its
    own code for the common uses of each, and other uses of them are lost.
    Source: the README of go-tex/engine, 2026-11-21.
11. Put a `\marginpar` note in the margin, and break the page at a
    `\pagebreak` inside a paragraph. Both need the primitive `\vadjust`, which
    the engine does not have. Today the note is not placed in the margin, and
    the break inside a paragraph has no effect. Source: the README of
    go-tex/engine, 2026-11-21.
12. Hyphenate languages other than American English. The copy holds only the
    patterns of American English. The patterns of other languages come from
    hyph-utf8 under several licenses, so a program can give them, or the
    maintainers choose which ones ivy holds. Source: phase 8a, 2026-11-21.
13. Find the documents that stop early. By the count of upstream, about one
    real paper in a thousand still stops before its end, and the step limits
    can stop a long figure of pgf, such as the output of tikzDevice. Measure
    this on the corpus of LaTeX documents of the review. Source: the README of
    go-tex/engine, 2026-11-21.
14. Draw a formula that holds a command that `texmath` of okage (okage D78)
    does not know. Today the engine drops that one formula. Count these
    formulas in the review, and ask okage for the commands that real documents
    use. Source: phase 8a, 2026-11-21.

## Found by the review of LaTeX

The review of 2026-11-21 renders the 14 TeX documents of
`test/review/corpus.tsv` beside pdfLaTeX of TeX Live 2026, with `-tex base`.
Each item names a file of the corpus.

1. Leave the blank pages of `openright` in the class book. `\cleardoublepage`
   acts as `\clearpage`, so `repo/tex/livre.tex` gives 6 pages where pdfLaTeX
   gives 11. Source: the review of LaTeX, 2026-11-25.
2. Set a document of a class that the tree of `-tex base` does not hold.
   `latex2e/tex/cfgguide.tex` uses the class ltxguide: ivy shows the
   characters `|` of its short verbatim, numbers the sections, and gives 18
   pages where pdfLaTeX gives 12. With `-tex dist`, the engine loads
   `ltxguide.cls` and loses the text: it gives 2 pages. The same happens to
   `latex2e/tex/grfguide.tex`, 51 pages with `base` and 2 with `dist`. It is
   item 2 of "Left by phase 8a" with other files. Source: the review of
   LaTeX, 2026-11-21.
3. Make the engine faster on `latex2e/tex/rotex.tex` with `-tex dist`. One
   run takes about 260 seconds, and the other documents wait for it,
   because `Compile` runs one engine at a time (item 5 of "Left by phase
   8a"). With `-tex base` it takes 2 seconds. Source: the review of LaTeX,
   2026-11-21.
4. Give a slide of beamer its size, 128 by 96 millimeters, and its theme.
   ivy draws the 23 frames of `beamer/tex/beamerexample-conference-talk.tex`
   as pages of US Letter with the text of the frames only. Give a picture
   of the class standalone the size of the picture.
   `janosh/tex/multilayer-perceptron.tex` is a small framed box at the top
   of a page of US Letter (item 4 of "Left by phase 8a"). Source: the
   review of LaTeX, 2026-11-21.
5. Install pgf, the packages of `collection-latexextra` and `repstopdf` in
   the TeX Live of the machine of the review. Without pgf, the documents
   of beamer and of TikZ have no reference. Without `standalone.cls`,
   `csquotes.sty` and `imakeidx.sty`, a document that loads them has no
   reference. Without `repstopdf`, a document with an EPS figure has no
   reference, such as `latex2e/tex/rotex.tex` and
   `latex2e/tex/grfguide.tex`. Then run `render` with `-retry`. Source: the
   review of LaTeX, 2026-11-21.
6. Give a tabular in vertical mode the `\parskip` of a paragraph. The engine
   starts no paragraph for it, so the author block on page 1 of
   `latex2e/tex/cfgguide.tex` is 6 points higher than in pdfLaTeX. The
   engine sets the class ltxguide, which the base tree does not hold, in
   `ivy_ltxguide.go`. Give a paragraph of an item `\parsep`, not the
   `\parskip` outside the list. Source: the review of LaTeX, 2026-11-25 and
   2026-11-29.
7. Keep a box of `\vbox{\hbox{X}}` as wide as its content in a centered
   paragraph. `contribute` of the engine wraps any box under a `\leftskip` of
   fil to `\hsize`. Source: the review of LaTeX, 2026-11-25.
8. Make `\upshape` and `\normalfont` change only the shape, not the series and
   the family: `\textbf{\emph{x}}` loses its bold today. Add the italic
   correction after `\textit` and `\emph`, about 0.7 to 0.8 points, as
   pdfLaTeX does. Draw a roman bold italic with `lmroman10-bolditalic`, which
   the module fonts does not hold. Source: the review of LaTeX, 2026-11-25.
9. Give a mark of `\section[short]{long}` the short title, and read the short
   title in a class that calls `\@sect` itself. Draw the leader dots of a
   contents entry in roman when its title switches to sans. Source: the review
   of LaTeX, 2026-11-25.
10. Find the widths of `latex2e/tex/testmath.tex` that differ from pdfLaTeX,
    such as `\eqref`. Its page breaks follow the heights of the displays,
    which items 3 and 4 of "Work for okage" hold: ivy gives 39 pages where
    pdfLaTeX gives 41. The engine sets `\hdotsfor` as a row of `\cdots`
    until item 5 of "Work for okage" is done. Source: the review of LaTeX,
    2026-11-25 and 2026-11-29.
11. Leave out the extra `\baselineskip` above the first row of an alignment
    display (gather, align) in `placeAlignmentDisplay`. A gather after a line
    is 45 pixels below it in ivy and 28 in pdfLaTeX. Let a display that is too
    wide shrink its math glue, as pdfLaTeX does. Source: the review of LaTeX,
    2026-11-25.
12. Indent a paragraph that starts with math, and give the proof of amsthm
    `\topsep` 6pt plus 6pt in place of `\medskip`. Read the spaces, the
    indent, the punctuation and the head spec of `\newtheoremstyle`. Source:
    the review of LaTeX, 2026-11-25.
13. Take `\fontdimen5` of each face of Latin Modern from the TFM of Computer
    Modern: lmr10 gives 4.31 points where cmr10 gives 4.30554. Place an [h]
    float with `\intextsep` (`repo/tex/report.tex` page 4). Put a footnote
    after the line that holds its mark, not after its paragraph. Set the
    bullet of itemize as pdfLaTeX does: ivy's is wider and starts 2.8 points
    to the left. Source: the review of LaTeX, 2026-11-25.

## Left by the charts

1. Draw the region map of Office 2016. It draws as a frame with its
   title. Excel takes the shapes of the regions from the Bing Maps
   service of Microsoft, and no data under a license that ivy can bundle
   gives the same shapes. Excel keeps the answers of the service in the
   chart part, in `cx:geoCache`: XML that raw deflate compresses, with the
   polygons in the point compression of Bing Maps, and the copyrights of
   Microsoft and OpenStreetMap. ivy can draw the map from that cache, and
   bundle nothing. The maintainers decide whether ivy draws data of the
   service from a file. `libreoffice/xlsx/region-map.xlsx` holds such a
   cache. Source: `internal/chart` (D27).
2. Draw the depth of a 3D chart. A 3D pie draws as a flat ellipse, and the
   other 3D charts as their 2D form. Source: `internal/chart`.
3. Find how Excel places the label of a trendline. In
   `repo/xlsx/chart-trendline-labels.xlsx`, Excel puts the right side of the
   label 9.0 points left of the end of the line in the scatter chart, and 15.2
   points left of it in the column chart, whose bars are 12.4 points wide. It
   puts the middle of the label 0.8 to 3.2 points below the end. ivy uses 9
   points for every chart. A chart of each type with a label is needed to find
   the rule. Source: `internal/chart`, 2026-11-24.
4. Place the label of a trendline of OpenDocument at its `svg:x` and `svg:y`,
   and give it the number format of its style. ivy puts it where Excel puts
   it, with the number format of Excel. Source: `internal/chart`, 2026-11-24.
5. Compare the trendline of a chart of Excel 97 to 2003 whose line is
   automatic with Excel. `msxls` draws it as a thin black line, and Excel was
   not measured. Source: `msxls`, 2026-11-25.

## Left by the CJK fonts of the system

On 2026-11-17 the layout and `internal/fontdb` came to take the East Asian
fonts of the system, by their local names too, and a system face of the
language of the text for a CJK character, when `Config.SystemFonts` is on.
The formats give the layout their East Asian fonts and languages.

1. Check the synthetic bold of the layout on
   `fbreaderj/fb2/minihelp.zh.fb2`, with SimSun. Source: the layout.

## Left by the pages of Visio

The pages of Visio came on 2026-11-17 (D30).

1. `vsdx`: compute THEMEVAL with arguments. The package uses the V value
   of such a cell.
2. `vsdx`: draw an OLE object that has no picture, and the theme effects
   other than the shadow: the bevel, the glow and the reflection. No sample
   is in the corpus.

## Left by phase 10

Phase 10 gave the pages of binary Visio and Publisher files on 2026-12-09
(D83, D94, D101). Against Visio and Publisher, the mean of vsd went from
13.4 to 1.3, and the mean of pub from 24.1 to 5.2. Both meet the goals of
the phase, under 5 for vsd and under 12 for pub. The mean of vsd leaves
out `poi/vsd/visio-with-embedded.vsd`. Visio cannot export it, and
`test/review/reference-faults.tsv` records the faults of LibreOffice, its
only reference. Three pub files stay above 10: `sample98.pub` (Publisher
98, which keeps its thumbnail), `sample-newsletter.pub` and `60685.pub`.

1. `vsdx`: the IDs of the functions of a formula of a field in a binary
   file are not known, so NOW, PAGENUMBER and PAGECOUNT are not evaluated.
   The file keeps the last result, and ivy shows it.
2. `vsdx`: a custom line end (BeginArrow 254, with USE() of a master) is
   drawn as a filled triangle. Visio draws it hollow, and draws the arrow
   of a navigable association open, as in `poi/vsd/44501e.vsd`.
3. `vsdx`: a field does not format the units of an area, such as acres,
   square centimeters and hectares.
4. `vsdx`: the order of the styles of a shape (fill at offset 34, line at
   42, text at 50) comes from a file of libvisio,
   `tdf154379-DrawingUnits-type.vsd`, and not from a document. The table
   of POI puts the line style at 34.
5. `pub`: Publisher fills the two sides of a shape line by line. ivy fills
   the left side, then the right side.
6. `pub`: Publisher hyphenates the text. The layout has no hyphenation
   (D15).
7. `pub`: a condensed font, such as Rockwell Condensed or Franklin Gothic
   Condensed, falls back to a wide sans-serif font. The PANOSE table of
   D91 has no Gill Sans, Rockwell or Elephant.
8. `pub`: no block of the stream Contents marks the pages that Publisher
   keeps for itself. A page of the publication has the blocks 0x01 and
   0x02, and the pages that Publisher keeps have neither, so ivy shows the
   pages with shapes. The list of the pages ends with four such entries.
9. `pub`: [MS-DOC] describes the STSH, BTEC, BTEP and FKP of Word, not
   their layout in Quill. ivy learned the layout from the corpus.
10. The plan names `link-at10.pub`, `link-at20.pub` and
    `link-at0-and10.pub` as tests of linked frames. They test hyperlinks.
    `sample-newsletter.pub` holds the linked frames of the corpus.

## Left by phase 7c

1. Give the links of the text of a shape, such as a link of a slide of
   `pptx` or of a drawing of `odf`. The book of a text body does not set
   `BookOptions.Links`, so such a text gives no link. Source:
   `internal/drawingml`, D58.
2. Give the quad points of a link annotation of PDF. `pdf` gives the
   rectangle `/Rect` of each link, so a link that covers two lines of text
   covers the space between them too. Source: `pdf/links.go`.
3. Give the links of PDF that go to another file (`/GoToR`) or start a
   program (`/Launch`), and the actions of a `Next` chain. `pdf` gives only
   `URI` and `GoTo`. Source: `pdf/links.go`.
4. Read the links of a PDF file only for the pages that a writer asks for.
   Today the first `Draw` onto a device that takes links reads the
   annotations of every page, to find the explicit destinations that the
   links use. On a file of many pages and many links, that read comes
   before the first page. Source: `pdf/links.go`.
5. Give a link of XPS to a name that `PageContent.LinkTargets` does not
   list. Today `xps` makes an anchor only of a name that LinkTargets lists,
   because some files put a Name on every element. A link to any other
   name is dropped. Source: `xps/links.go`.
6. Give the links of the elements of a `VisualBrush` in XPS. Today the walk
   of a visual gives no link. Source: `xps/links.go`.
7. Give a link of a DjVu file the point of its target, not only the top of
   the page. NAVM and maparea name a page and no point, so every link and
   bookmark of `djvu` goes to the top of its target page. Source:
   `djvu/links.go`.
8. Give the highlights and the comments of a maparea of DjVu, such as
   `(hilite)`, `(border)` and the text of the comment. `djvu` gives only the
   URL and the box of the shape. Source: `djvu/internal/doc/links.go`.
9. In a KF8 book, give an `id` to the element at a `kindle:pos:fid`
   position that has only an `aid`, as calibre does. Today a link or an
   entry of the table of contents that targets such an element goes to
   the start of its part. Source: `mobi/kf8.go`, `links.position`.
10. Read the table of contents of a MOBI 6 book without an NCX index from
    the page that the "toc" reference of its guide names. Today such a book
    gives no bookmarks. Source: `mobi/mobi6.go`.

## Left by phase 7b

1. Give the text of a `Glyphs` element of XPS whose fill is a
   `VisualBrush`. `xps` fills the outlines of such a run as a path, so the
   run has no text in a PDF file. Source: `xps/page.go`.
2. Give the text of a color glyph and of a bitmap glyph of the layout, such
   as an emoji. The layout draws such a glyph as an image, so it has no
   text in a PDF file. The writer of okage can draw the glyphs of the tables
   `COLR`, `sbix`, `CBDT` and `SVG` as a Type 3 font with their text.
   Source: `internal/layout/draw_text.go`.
3. Keep the text of a group that the PDF device draws as pixels, such as a
   group of a blend mode that PDF does not have. The device can draw the
   text again over the pixels as invisible text. Source: `pdf/pdfenc`.
4. Remove the second drawing of the pages in pdfenc when the subset of a font
   fails, and use the check of the ranges of `DrawGlyphs` that okage exports.
   Since okage D80 the writer of okage draws such a font as paths with its
   text as invisible text, so the fallback of pdfenc in `encoder.failedFonts`
   no longer runs. The writer gives one subset to fonts of one name, so when a
   font fails, another font of the same name is drawn as paths too. Source:
   `pdf/pdfenc` and okage D80, 2026-11-21.

## Left by phase 7a

1. Keep a thin line thin at every resolution in a PDF file. The port of
   hayro widens a stroke of less than one pixel of its target to one pixel,
   and so does the interpreter of PostScript (`minLinePixels`). `Draw`
   draws at the resolution of `WithRasterDPI`, so such a line is 0.24 points
   wide in the file at 300 dots for each inch, and a viewer at 72 dots for
   each inch draws it lighter than `Render` does. A stroke of width 0 is the
   thinnest line of the viewer at each resolution. Source: `pdf/pdfenc`,
   `internal/hayro/render`, `ps/internal/graphics`.
2. Find why Poppler 26.11 draws the tiles of the background of page 3 of
   `poi/ppt/backgrounds.ppt` at another phase than ivy and MuPDF in the file
   of pdfenc. A tiling pattern in a simple group draws at the same phase in
   both viewers. Source: `TestPDFEnc` of the test module.
3. Write the glyphs of a Type 3 font of bitmaps as a Type 3 font of the
   written file. `Page.Draw` of `pdf` gives the image mask of each glyph with
   the pixels of the file, and pdfenc writes it as an image mask of the page.
   At 72 dots for each inch, ivy, MuPDF and Poppler each scale the image of a
   Type 3 glyph down in another way than an image of the page. So
   `repo/pdf/font-type3-widths-with-matrix.pdf` differs by 13.9 through ivy,
   27.5 through MuPDF and 39.4 through Poppler, and `pdfencDiffers` of the
   test module lists it. At 300 dots for each inch, the written page differs
   from the source page by 0 through ivy, 3.8 through MuPDF and 8.3 through
   Poppler. The writer of okage makes a Type 3 font only from the glyphs of
   a font file. Source: `pdf` and `pdf/pdfenc`, 2026-11-19.

## Left by phase 6

1. Read the outline (NAVM) and the links of the annotations of DjVu, when
   the API has a capability for them. D37 waits for one capability for
   every format. Source: phase 6.
2. Give the text layer of DjVu to a program and to pdfenc. `doc.Page.Text`
   in `djvu/internal/doc` reads it into zones, and no code calls it yet.
   D64 decides the capability `ivy.Texter`, in the phases 64a, 64b and 64c.
   Source: phase 6.

## Left by phase 5

1. Test the XOR obfuscation of Word with a file that Word wrote. `msdoc`
   decodes it, and only a test that obfuscates `text.doc` with the key of
   ivy covers it. Source: the encryption of phase 5.
2. Read an OpenDocument file of old StarOffice whose password hash has the
   fault of SHA-1 for some lengths. `odf` tries the password in UTF-8, then
   in windows-1252. Source: the encryption of phase 5.
3. The layout of EMF+ DrawString, and its vertical format, are close to GDI+,
   not exact. Source: `internal/gowemf`.
4. Read the headers, the footers, the lists, the pictures and the text boxes
   of a file of Word 6 or Word 95. Source: `msdoc`. The corpus has no file of
   Word 6 or Word 95 with a header, and LibreOffice cannot write one. The FIB
   of Word 6 has ccpHdd at 0x3C and fcPlcfhdd at 0xB0, and the PlcfHdd lists
   only the stories that grpfIhdt of each section sets.
5. Draw what `msppt` does not draw yet: the pictures of a file that a password
   protects, notes, comments, the charts of MS Graph and Excel, and OLE
   objects other than their pictures. The corpus has no file of PowerPoint 97
   to 2003 with a chart. Read the picture bullets and the numbers of the
   master styles (TextMasterStyle9Atom) and of the texts of the slide list
   (OutlineTextProps9Container). Grow a shape with fFitShapeToText in a file
   that another program wrote. Source: `msppt`.
6. Compare the pages of `msdoc`, `msxls` and `msppt` with LibreOffice in
   the test module. Source: `msdoc`, `msxls` and `msppt`.
7. Draw the annotations of the spreadsheets of `odf`. Source: `odf`.
8. Draw the objects of OpenDocument that only an SVM picture shows, and
   `fo:clip` of the pictures of a text. No permissive decoder of SVM is
   known, and D45 lets it wait. Source: `odf`.
9. Compare the custom caps and the arrows of EMF+ lines with GDI+.
   `internal/gowemf` draws them with a geometry that MS-EMFPLUS does not
   define. Draw the triangle cap and the anchor caps (round, diamond and
   arrow), which gowemf reports. Source: `internal/gowemf`.
10. Draw a stroke with a mix mode (ROP2) that reads the page with a styled pen
    in OPAQUE mode, and the source of an EMF+ DrawImage of a metafile outside
    the metafile with a tile mode. `internal/gowemf` reports them. The blend
    modes of the raster operations are exact for black and white masks only.
    Source: `internal/metafile` and `internal/gowemf`.
11. Take a fallback face for the characters that the face of a run of a
    metafile lacks, such as Arabic in Carlito. The run draws the empty glyph
    of its face. Source: `internal/metafile`.
12. Test change 19 of `internal/gowemf` (D53) with a metafile that a program
    wrote. The corpus of the review has no record that names its glyphs by
    index, so only synthetic records test the text of the indexes. Add to the
    corpus an EMF from a printer driver or from Uniscribe, and an EMF+ Dual
    file with DrawDriverString. Source: D53.
13. Blur the reflection of DrawingML by its blurRad, and keep the reflection
    of a turned shape upright when rotWithShape is 0. `internal/drawingml`
    draws the reflection of a shape and its text through a soft mask, without
    a blur, and turns it with the shape. Source: `internal/drawingml`,
    2026-11-19.
14. Measure the glow and the soft edge of PowerPoint for more radii. ivy grows
    the shape by half the radius of a glow and blurs it with a standard
    deviation of a sixth of the radius. It makes the shape smaller by 0.8
    times the radius of a soft edge and blurs it with a standard deviation of
    a third of the radius. These rules come from a glow of 18 points and a
    soft edge of 10 points of `pptx/testdata/effects.pptx`. Source:
    `internal/drawingml`, 2026-11-19.

## Left by phase 4

1. Read the NCX and the guide of a MOBI file, and the table of contents of
   an EPUB, when the API has a capability for a table of contents (D37).
   Source: the packages `mobi` and `epub`.
2. Read the profiles of colors when the layout draws, with
   `internal/moxcms`. DeviceCMYK, Lab and `@color-profile` become sRGB
   without a profile. Source: stage D of the layout.

## Left by phase 3

1. Decode a JPEG that `image/jpeg` refuses: truncated, of 12 bits, or with
   arithmetic coding (D17). It needs a copy of `image/jpeg` or a port of
   zune-jpeg, and D45 lets it wait. Source: the port of hayro-syntax.
2. If the maintainers decide again on hinting (D19), the measurement can run
   again: a small Rust program renders each page with hayro in
   `upstream/hayro`, with `RenderSettings.hinting` on and off, and a small
   Go program counts the pixels of ink that differ. Source: D19.
3. Read a PDF file through the `io.ReaderAt` of its source. `pdf.Open` reads
   the whole file into memory, and D39 refuses a file larger than
   `Limits.MaxMemory`. The port works on one `[]byte`, so a reader that
   pages needs a rewrite of its reader and its xref layer. Source: the
   package `pdf`.
4. Compare the pages of ivy with the pages of hayro in the test module. On
   2026-11-16, a scratch program rendered the 63 test files of
   `internal/hayro/interpret` with hayro, and ivy matched each page within a
   mean difference of 1.5. pdftoppm draws 11 of those pages in another way,
   so `TestPDF` does not compare them. Source: phase 3.

## Left by phase 2

1. Decode the images of XPS in JPEG XR. No permissive decoder in Go is
   known. D45 keeps this item. Source: phase 2.

## Left by phase 1

1. Check the previews of the maker notes of Olympus with a real ORF file.
   The tests build the files in memory. Source: `camera`, 2026-11-17.

## Left by the speed of 2026-11-18

The measurement of the speed of 2026-11-18 and D47 left these items. Each
time is for a page at 96 dpi.

1. Predict the height of a row whose line of text is higher than the row.
   `internal/sheet` predicts the page breaks of a long sheet from the heights
   of its rows (D55). At a small scale, such as fit to page at 30%, the line
   of the font and the halves of the borders make a row of 4.5 points about
   4.53 points high. Then the probe row of each part does not start a page,
   and the book lays out the parts one after the other. Text that wraps does
   the same. Source: `internal/sheet`.
2. Draw the soft masks of `hayro/pdf/tile-clamp-bug.pdf` faster. A group
   now draws its soft mask only on the pixels that it composites, but in
   this document each group covers almost all of the clip of its band. So
   `softMask` is still about a quarter of the time. The time goes to the
   content of the masks: the luminosity masks that `applyDrawProps` gives
   to each drawing, and the alpha mask of an image with an SMask in
   `drawImageWithAlphaMask`, which has no key for the cache. Find whether
   the mask of the image can have a key, or draw it without a group.
   Source: `internal/hayro/render` and `internal/display`.
3. Allocate less in the boxes of a book. On 2026-11-21 `PageCount` of
   `idpf/epub/linear-algebra.epub` allocates 1,716 MB in 12.3 million
   objects, down from 2,088 MB in 23.3 million with okage at 5e860c67. Most
   of the rest comes from three places:
   - The lines. `splitInlineBox` of `layout_inline.go` makes about 1.9
     million objects for each count: the lists `waitingChildren`,
     `childWaitingFloats` and `newChildren`, the copies of the boxes, and
     the set of the removed sides that `Box.Copy` makes for each copy.
   - The text boxes of white space. About 400,000 of the 524,000 text
     boxes hold only white space, and `inlineInBlock` drops most of them.
     The layout cannot leave them out, because the collapsible spaces of
     `ProcessWhitespace` go from one text box to the next. The builder now
     makes them in blocks, without a new string, and a box is 352 bytes.
   - okage: `roxmltree` and `cssselect2`. okage D105 made them allocate
     less, and `internal/layout` gives the children of an element with
     `AppendChildren`. On 2026-11-26 one run of `test/cmd/perf` on
     `linear-algebra.epub` allocated 1,252 MB in 6.18 million objects. It
     allocated 1,268 MB in 7.24 million objects without `AppendChildren`.

   `zipdoc.Archive.Read` also reads each file of a book with
   `raster.ReadAll`, whose buffer grows as it reads. The size of the entry
   can give the size of the buffer. Source: `internal/layout`,
   `internal/zipdoc` and okage, 2026-11-21.
4. Render each page of a long sheet without a second layout of its parts.
   `PageCount` lays out the parts on goroutines and drops their layouts (D48),
   so the pages after it lay out each part again, with its lead page and its
   probe page. On 2026-11-18 the mean time of a page of
   `datasets/csv/world-cities.csv` went from 32.5 ms to 36.9 ms, and of
   `poi/xlsx/many-merges.xlsx` from 25.6 ms to 28.8 ms. Source:
   `internal/layout`.
5. Make the clips of a sheet cheaper. Each clip of `OkageDevice.ClipPath`
   makes a mask of the size of its band, and a clip in a clip clones the mask.
   On the pages of `poi/xls/legal-portrait.xls` and
   `poi/xls/landscape-a4-drawing.xls`, which take about 140 ms and 117 ms,
   `ClipPath` is about a quarter of the time. In
   `poi/xls/basic-expense-template-2011.xls`, `NewMask` and `Mask.Clone` make
   about 80% of the bytes that the pages allocate. A rectangle under a
   transform without a turn can clip without a mask, or the mask can cover
   only the bounds of the clip. Source: `internal/display`. A picture that
   rows cut has a clip for each row and for the strip of each row, so a page
   of `poi/xlsx/picture.xlsx` takes about 12 percent more time with the
   strips.
6. Give the galley of D57 the CPUs that `countAll` of D48 leaves idle. The
   galley does not start for the documents that `countAll` counts at the same
   time, so a book of many documents gets no galley for its count. Source:
   D57, 2026-11-19.
7. Take more lines from the galley of D57. The galley keeps no line that holds
   an image, an inline-block or a footnote call, and each part reads, styles
   and builds the document again (open point 1 of D57). The floats of
   `pg1342-images.html` keep the pages on one goroutine for about a fifth of
   its lines. Its count went from 1.2 s to 0.76 s, and the count of
   `pg24264.txt` went from 1.3 s to 0.44 s. Source: D57, 2026-11-19.
8. Make the test `TestGalley` of the test module faster. It takes about 8
   minutes on the whole corpus, so it runs only when `IVY_REVIEW_CACHE` is
   set, and CI does not run it. Source: D57, 2026-11-19.
9. Shape each text of a paragraph once. A text that is the start or the end
   of the last long text that the layout shaped for a font takes the glyphs
   of that text (okage D70, `internal/layout/text_shape_slice.go`). Two kinds
   of texts still shape again. The short text of the next line starts in the
   last text and ends after it. A text in the middle of the last text, such
   as a word for the minimum width of a box, also shapes again. So the layout
   still shapes about 1.3 characters for each character of the lines of
   `pg1342-images.html`, and about 1.6 for `pg24264.txt`. A last text that
   holds the whole paragraph, or a cut at each end of a part, can give these
   texts their glyphs too. Source: `internal/layout`, 2026-11-19.
10. Find why the line breaks of page 3 of `idpf/epub/accessible-epub-3.epub`
    change between okage v0.18.0 and the commit `5e860c67` of okage. Four
    lines break at another word, such as "are" and "registered". The book sets
    its text in its own FreeSerif. The shaping of each of these lines, the
    advances of the glyphs and the flags unsafe-to-break are the same in both
    versions, so the cause is in another part of the layout of the line: the
    break opportunities of the segmenter, the loading of a font of
    `@font-face`, or the shaping of okage D77. No other page of the corpus
    changes. Source: the update to okage `5e860c67`, 2026-11-21.

## Work for okage

Each item is a request to okage (D8). Ask a maintainer, as `AGENTS.md` says.

1. Give the ligature of a sequence of more than two glyphs in `typesetting`,
   for the engine of D62. `Font.LigaturePair` finds only a ligature of two
   glyphs, and Latin Modern sets "ffl" as one ligature of three glyphs. Today
   `latex/internal/opentype` shapes such a sequence to find it. The kerning
   and the ligature of a pair come from `Face.KernPair` and
   `Font.LigaturePair` (okage D95). Source: D62, 2026-11-20, and
   `latex/internal/opentype`, 2026-11-28.
2. Keep the glyphs of a `glyf` table when one glyph does not parse.
   `tables.ParseGlyf` of `typesetting` returns an error for the whole table
   when `ParseGlyph` fails on one glyph, and `font.NewFont` then drops the
   table. The subset of `pdfjs/pdf/bug1175962.pdf` has a glyph 0 of 10
   bytes, only its header, so ivy draws none of the glyphs of the page.
   FreeType and pdf.js keep the other glyphs. okage already keeps a glyph
   whose range is out of the table as a glyph without an outline (okage
   D67), and a glyph that does not parse can be one too. Until then,
   `internal/hayro/pdffont/skrifa_sfnt.go` builds the tables again with
   each broken glyph empty. Delete `emptyBrokenGlyphs` when okage keeps
   the glyphs. Source: the review, 2026-11-29.
3. Place the tall parentheses of a pmatrix of four rows in `texmath`. They
   are out of place and clipped in `latex2e/tex/testmath.tex`. Source: the
   review of LaTeX, 2026-11-29.
4. Give a display with the limits of `\sum` and split rows the height and
   the depth of pdfLaTeX in `texmath`. They are 2 to 4 points shorter, such
   as 10.4 and 12.2 points where pdfLaTeX gives 10.5 and 14.2 points.
   Source: the review of LaTeX, 2026-11-29.
5. Add `\hdotsfor` to `texmath`. Source: the review of LaTeX, 2026-11-29.

## Work for magic

Each item is a request to magic (D8). No item is open on 2026-11-19.
