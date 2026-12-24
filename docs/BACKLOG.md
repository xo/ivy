# Backlog

This document holds the work that is known and not done, with where it came
from. When an item is done, delete it, and record anything that was decided
in `docs/decisions/`.

## Units in progress

A unit is one package, or one file of a port with its tests. Claim a unit
here before you start it, with the date. When the change is committed,
delete the claim.

No unit is in progress on 2026-12-24.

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
   files. D102 now places the tables of `float-t-loop2` and `float-t-nofit`
   as Word does. The meaning of inside and outside on the vertical axis is
   not measured. Source: `msdoc`, `docx`, `odf` and the layout, D60.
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
    text (`internal/drawingml/wordart.go`). Round 22 found one in
    `tdf147485-forcepoint.docx`.
    Source: `docx`, 2026-11-29.
44. Compare more WordArt of DrawingML with PowerPoint. The warps of
    `internal/drawingml` come from `presetTextWarpDefinitions.xml`, and only
    page 1 and page 2 of `libreoffice/pptx/slides-3x2.pptx`, an arch and a
    wave, are measured. PowerPoint keeps each glyph of an arch rigid, where
    ivy bends it, so the glyphs at the ends of a tight arch are narrower
    than in PowerPoint. The buttons draw as plain text, and the bands of
    textDeflateInflate and textDeflateInflateDeflate share the lines evenly,
    which is not measured. Source: `internal/drawingml`, 2026-11-29.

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
    2. The layout draws the thin borders of `poi/xls/36947.xls`,
       `poi/xls/external-name.xls`, `poi/xls/landscape-a4-drawing.xls`,
       `poi/xlsx/structured-refs-lots-with-lookups.xlsx` and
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
      only.
    - ivy extends the print range for a text that overflows the last
      column, as `poi/xls/28772.xls` and
      `poi/xls/basic-expense-template-2011.xls` show. Find the rule of
      Excel with more files.
    - Find the height of a row on the screen in pixels for the fonts
      other than Arial 8, which is 15 pixels (`poi/xls/57925.xls`).
    - Find the padding of a wrapped cell. `poi/xls/42464-exp-ptg-ok.xls`
      needs at least 4 pixels, and `poi/xls/51626.xls` looks closer to 2.

    The Windows VM lacks Aptos Narrow, so the references of
    `repo/xlsx/chart-data-table.xlsx`, the treemaps and the sunburst are
    about 15% too wide. Source: the review,
    2026-11-29.

54. Lay out the text of Word as Word does in these cases:
    - Word places the bar of the footer of
      `libreoffice/docx/tdf164905.docx` from the bottom margin about 8
      points higher than the margin. Find why.
    - Word keeps "(Y/N)" whole, where D77 lets a line break after "/"
      (`libreoffice/docx/tdf138612.docx`). It needs more files.
    - The synthetic small capitals of Word measure about 0.74 of the size
      (`tdf136588`), where the layout takes 0.8 as LibreOffice does.
    - `tdf112352.docx` and `mixed-orientation.docx` disagree on whether
      Word gives a line to the empty paragraph that ends a section of
      columns.
    - Word seems to add the bottom of `wp:effectExtent` to the line of an
      inline group. The footer group of `libreoffice/docx/tdf149546.docx`
      follows two tabs, and it is 3 pixels lower in ivy than in Word.
    - The lines of `poi/docx/stress017.docx` (Arial of 12 points, a line of
      276 auto) drift by 3 to 4 pixels over page 1, so the line of the
      e-mail address goes to page 2.
    - ivy does not read `w:altName`. Word draws the Franklin Gothic Book of
      `poi/docx/stress023.docx` with Corbel, its alternative name.
    - msdoc and rtf can set `-ivy-trailing-height` too.
    - Find whether Word shrinks the spaces of justified lines in the modes
      11 to 14 of docx and in RTF. Only mode 15 shows it.
    - Find the meaning of the flag fExpShRtn of msdoc with a .doc that has
      a line break in a justified paragraph.
    - Column 2 of page 1 of
      `libreoffice/docx/tdf104061-table-section-columns.docx` is about 10
      pixels higher than in Word around its title lines, so the cell with
      "www.clarerotary.org.au" fits on page 1 in ivy, and the row
      "Tonight's Meeting" stays in column 1. Word draws Engravers MT with
      Palatino Linotype Bold. ivy takes Aptos Serif, and then Liberation
      Serif.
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
    - Two floats of
      `tdf153613-anchored-after-pg-break5.rtf` placed from their paragraph
      cannot sit side by side within their distances of wrap.
    - Word puts the floating table of `repo/doc/float-t-bottom.doc` 7
      pixels to the left of ivy, and the table of `float-t-bottom.docx` 6
      pixels to the right of ivy.
    - Word puts the text of `libreoffice/doc/tdf80635-page-right-rtl.doc`
      beside its floating table, which is right to left and aligned to the
      page. ivy puts the text below the table.
    - Measure steps 3 and 4 of the build of D102, the rows that a table
      takes again and the return to the anchor, with more files of Word.
      Only `float-t-late`, `float-t-loop2` and `float-t-loop3` show them.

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
      Office reference. `poi/ppt/defense-final.ppt` has the same fill and a
      reference of PowerPoint, and ivy matches it within one level, so the
      shading of LibreOffice is probably wrong. The images of PowerPoint of
      D109 can settle it.
    - The fill of a turned shape with `fUseShapeAnchor` (pages 1, 2, 13 and
      15 of `41246-2.ppt`): no model of the rotation gives the pinwheel of
      the bars of LibreOffice. It needs a reference of PowerPoint.
    - The text of page 9 of `poi/ppt/6afff8111a22b118d1ed4eba5007c153de0b0ad7.ppt`
      comes from the list of slides with explicit bold and red, and
      LibreOffice draws it plain and black. On page 7 the line spacing of
      LibreOffice is tighter than in ivy. It needs a reference of
      PowerPoint.

    Source: the review, 2026-11-29.

57. Settle these points of the review of D80:
    - Settle page 17 of `pdfjs/pdf/calrgb.pdf`. Its CalRGB space has the
      WhitePoint [2 1 1.7] and the BlackPoint [3 2 1]. ivy, MuPDF, Chrome,
      Poppler and Ghostscript draw five different pages. ivy follows pdf.js,
      which hayro ports. ISO 32000 gives no formula that uses BlackPoint.
    - pdf.js does not apply TR2 in
      `pdfjs/pdf/perf-structure-transfer-functions.pdf`, the second panel
      from the top. Chrome and Ghostscript apply it, as ivy does. A row of
      `pdf/pdfjs` can record it.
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
    - calibre takes the language of the book for the font of CJK text,
      and gives a text file no language, so it takes MS Gothic for
      `gutenberg/txt/pg24264.txt` where ivy takes YaHei. It needs
      `Source.Language` and the order of Fontconfig for text without an
      East Asian language.
    - calibre removes the fake margins: the `margin-left: 2em` of an
      element goes for every element of the same computed style when one
      of them holds 5 or more blocks, as in the header and footer divs of
      Gutenberg.
    - In the PDF of calibre of `testfb2book.fb2`, an element overflows the
      page area by about 0.016 pixels. Chromium then lays out the page at
      721 pixels on Letter and scales it by 0.74998, so the lines drift from
      page 39. This is item 15, shrink to fit.
    - The selector `:has(> a > b)` with two combinators never matches in
      cssselect2 of okage, and `:has(> a:has(> b))` does.

    epub, mobi and HTMLZ lay out with the media type screen, as calibre
    does. Source: the review, 2026-11-29.

59. Set the documents of text as calibre and Chrome do in these cases:
    - calibre joins indented lines too, such as a table of contents or a
      poem. D34 rule 2 keeps them, and D84 keeps D34, so the text of
      `gutenberg/txt/pg11.txt` [A4 landscape] stays about 8 lines below
      calibre (21.71).
    - Thai needs line breaks with a dictionary of words. calibre breaks
      inside words (`fbreaderj/fb2/minihelp.th.fb2`).
    - The pages of long books drift: Chrome leaves one line at the top of
      the next page in place of moving a paragraph of 3 lines, and the CJK
      line heights come from the fonts of the machine of the reference.
      Round 15 fixed the half leading, the page area, the breaks before
      lists, the font sizes and the FB2 headings. Item 5 of "Left by round
      15 of the review" lists what is left.

    Source: the review, 2026-11-29.

60. Lay out OpenDocument as LibreOffice does in these cases:
    - LibreOffice wraps the text of both columns of a section around a
      page frame (`libreoffice/odt/tdf152106.odt`).
    - Put the footnotes of a page with columns in their columns
      (`libreoffice/odt/tdf145826.odt`, 5.52).
    - Measure the threshold of the automatic color of the text with a file
      of grays between the lumas 114 and 153 (ivy takes 127.5), and take
      the backgrounds of frames and pages into account.
    - LibreOffice draws small pictures that it enlarges without smoothing,
      and ivy blurs them (`tdf148897.odt`).

    Source: the review, 2026-11-29 to 2026-12-09.
61. Lay out Word documents as Word does in these cases:
    - A floating table whose only row holds a nested table cannot split
      as a float (`libreoffice/docx/tdf170630.docx`, `tdf170620.docx`).
    - The second paragraph of `libreoffice/docx/tdf97090.docx` does not
      wrap beside the picture of the first one.
    - A table anchored to the text after a paragraph of a frame is not
      placed.
    - Find whether a table with `vertAnchor` text floats from the top of
      the next paragraph before or after its space before. Only
      `tdf97090.docx` was measured, and its paragraph has no space before.
    - The lines with math of `poi/docx/stress007.docx` are 1 to 2 pixels
      shorter than in Word.

    The Windows VM lacks Traditional Arabic, B Lotus and IRMitra, which
    `poi/docx/stress004.docx` and `poi/docx/stress011.docx` name. Word falls
    back to Times New Roman or Arial, and ivy to another font. Source: the
    review, 2026-11-29 to 2026-12-14.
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
    - The font "Euclid Symbol" of `poi/wmf/64716-image3.wmf` is not a
      symbol font in ivy. GDI+ falls back in the same way.
    - The page of `repo/eps/tiff8-preview.eps` is 22 pixels wide in ivy and
      21 in Ghostscript, from the rounding of its size.

    `test/review/reference-faults.tsv` marks the references of
    `poi/vsdx/test.vsdx` (LibreOffice), `poi/wmf/santa.wmf` (GDI+),
    `poi/emf/simple-emf-windows.emf` (GDI+),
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
    - D97: run `test/cmd/panose` on the Windows VM, so that the table of
      D91 holds the signatures of the fonts. Then make sure that
      `tdf134063.docx`, `floattable-table-row-keep.docx` and
      `floattable-deleted-anchor.docx` take Sylfaen, as Word does. The rule
      that takes the font with the fewest ranges for the first script is a
      guess. Check it against the table of the VM. On 2026-12-14 panose
      read all the fonts of `ivy-win11`, with their signatures. With that
      table, Noto
      Sans takes Bahnschrift, where Word draws Calibri, and
      `libreoffice/doc/tdf95576.doc` goes from 0.26 to 1.88 and
      `libreoffice/doc/landscape-letter-form.doc` from 4.76 to 5.97. So the
      table of the PANOSE numbers stays as it was, and only the metrics of
      D111 come from the VM. Find the rule of Word for Noto Sans before
      the table of the VM replaces it.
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
    - D106: the review leaves out the name of a sheet that
      `internal/sheet` draws when a sheet has no header and no footer.

    Source: the review chains 52 to 59, 2026-12-09.

68. Fix what the review chains 52 to 59 left:
    - `docx`: `stress007.docx`: the lines with Office Math are about 2
      points taller in Word. `stress006.docx`: page 4 drifts by one line.
    - `docx`: `fdo48718-1.docx` names Noto Sans. Word takes Calibri, and
      ivy draws another sans font.
    - `rtf` can take the tab after the number of a list, as `docx` does.
    - `rtf`: Word draws the Korean numbers of `cjklist24.rtf` and
      `cjklist25.rtf` in Malgun Gothic, which the font PMingLiU of `\dbch`
      does not cover, and gives the line 36 points at 12 points, two
      pitches of the grid. `cjklist16.rtf` uses Microsoft JhengHei and gets
      one pitch. Measure the line height of Malgun Gothic in Word before a
      run of a fallback font changes a line of the grid. Word does not open
      `forcepoint75-1.rtf`, `forcepoint76-1.rtf`,
      `forcepoint-swfootnoteframe-1.rtf` and `forcepoint92.doc`, so they
      have no reference of Word.
    - `odf`: LibreOffice fits an image as a character into a cell of a
      frame (`tdf152106.odt`, page 3).
    - `msxls`: a DEFAULTROWHEIGHT with fUnsynced can take the default
      height of the font, as `customHeight` of `xlsx` does.
    - `internal/chart`: the fallback font of Aptos Narrow is wider, so the
      labels of the treemaps wrap more.
    - The images of D109: Visio draws `poi/vsd/v5-connection-types.vsd` 16
      pixels wider than its page, because a shape goes past the page.
      Publisher rounds the size of a page down, so an A4 page is 793 by 1122
      pixels, where MuPDF gives 794 by 1123. Each run of `office2pdf.ps1`
      writes `export.tsv` of the cache again, so the run of Publisher
      replaces the lines of PowerPoint and Visio. `sources.tsv` keeps them.
    - `missing-moveto.ppt` scores 12.29 on page 2 against LibreOffice after
      the arcs of MS-ODRAW, where it scored 11.03, and its other pages
      improve. The slide looks closer to LibreOffice than before.
    - The ebooks: calibre finds the fake margins in the whole book, and ivy
      in each file (`internal/layout/book_margins.go`).

    Source: the review chains 52 to 59, 2026-12-09.

## Decided on 2026-12-23

The maintainers answered the questions of rounds 18 to 20 on 2026-12-23.
Round 21 built most of the answers. These are not built yet:

1. D118: a line thinner than a pixel covers its exact part in every
   format. It needs item 3 of "Work for okage" first.
2. D119: `docx` and `rtf` set `-ivy-font-metrics: win` when a round
   measures their lines with it. Round 21 tried it in `docx`: 34 documents
   got better and 19 got worse, such as `tdf164499.docx` from 5.20 to 8.07,
   so `win` is still off. Round 21 measured the line of mixed fonts in Word,
   in modes 12 and 15. A line of one font is the larger of usWinAscent plus
   usWinDescent and the hhea ascender, descender and line gap. A line of
   mixed fonts is the largest usWinAscent plus extra gap, plus the largest
   usWinDescent. The extra gap is the hhea line less the usWin line, when
   that is more than 0, and it goes above the text.
3. The maintainers keep: the rule that Publisher never hyphenates a
   centered paragraph, the change of round 20 to `7zip/chm/7zip.chm`, the
   review without Chrome above 480 dots for each inch, and
   `poi/emf/simple-emf-windows.emf` without a scored reference.

## Decided on 2026-12-24

The maintainers answered the questions of round 21 on 2026-12-24. These
answers are not built yet:

1. `docx` uses the rule `anchor` for a floating table in Word
   compatibility mode 14 too. Word splits the row at the margin, at 693.75
   points, where `anchor-overflow` keeps it to 763 points. Round 22 built it
   and took it back, because `floattable-compat14.docx` went from 0.83 to
   5.73. Word keeps the first row of that file whole past the margin. A test
   on the VM that changes the height of the row must find the rule first.
2. D119: `win` stays off in `docx` until the layout builds the rule of Word
   for a line of mixed fonts, item 2 of "Decided on 2026-12-23". Then a
   round turns `win` on and measures again.
3. D104: the substitute of Arial Unicode MS depends on the charset: Arial
   for charset 0, and MS Gothic for charset 128. Round 22 built the property
   `-ivy-font-charset` and `OfficeCharsetSubstitute` in the layout. The
   sheets and `docx` do not pass the charset yet: the charset of a font of
   `xlsx`, the `bCharSet` of a FONT record of `xls`, and `w:charset` of the
   font table of `docx`. Then the sheets measure their rows with the
   substitute. Until then the sheets keep their fonts.
4. A round measures on the VM how Excel fits the rows of a binary file when
   it opens it, and checks the rule of `ExcelRows.Strict`, which only grows
   a row. Round 22 could not start the VM. The probe is in
   `/home/ken/.cache/ivy-ci/r22-c119/vm/`: run `session.sh 1`, then
   `waitsession.sh`. It also measures the default row height and the step
   of an indent.
5. A round draws each line end of Visio on the VM, and checks whether
   PatternFlags 0x400 means a line end that does not scale. Round 22 could
   not start the VM. The script is
   `/home/ken/.cache/ivy-ci/r22-c121/vm/visioends.ps1`. Line end 5 of
   `60973.vsdx` is 12.5 by 12.5 pixels in Visio, and ivy draws it 0.8 as
   wide.
6. A round looks for a Japanese face under a permissive license with the
   metrics of MS PGothic, for the fonts module. The maintainers approve the
   face before it is added (D7, D24). Round 22 found these faces and
   measured none of them: Konatu (MIT), Ume P Gothic (the license of Ume),
   Monapo and IPAPGothic (the IPA Font License), and BIZ UDPGothic (OFL).
   The README of Konatu says that its widths match MS PGothic. MS PGothic
   has 256 units to the em, an ascent of 220 and a descent of 36.

The maintainers also decided on 2026-12-24:

- The rule of `all` of calibre is dropped. Built, it made
  `pg11-images-3.epub` worse, from 17.92 to 27.36 on Letter, and calibre
  does not seem to apply `all: inherit` to `#pg-header div` of that book.
- The change of round 21 to `testmath.tex` stays. Its pages wait for item 4
  of "Work for okage".
- The clipping of the page area of round 21 is done. The worse A4 page of
  `7zip.chm` waits for the item of the automatic table.
- The sheets keep Arial out of the advances of GDI, because
  `42464-exp-ptg-ok.xls` went from 7.15 to 17.87 with them.

## Decided on 2026-12-24, after round 22

The maintainers answered the questions of round 22 on 2026-12-24. These
answers are not built yet:

1. A unit can run `ivy-win11` beside the VMs `kmsd` and `kmsd-win11`, with
   `ALLOW_MORE_VMS=1`. It runs one VM of ivy at a time and stops it after
   use. The work on the VM of rounds 21 and 22 can go ahead.
2. D121: `ivy.Config` gives the language of a document that names none.
   The field goes in `docs/API.md` first. Then `text` uses it for
   `gutenberg/txt/pg24264.txt`.
3. A unit downloads Konatu and Ume P Gothic and measures them against MS
   PGothic. The maintainers approve a face before it goes into the fonts
   module.
4. A unit measures on the VM whether Excel puts a General text in Hebrew or
   Arabic on the right in a sheet from left to right, and the angles from 1
   to 89 degrees of upright text.
5. A unit sets `-ivy-line-baseline` in `pptx` and `msppt` and measures the
   pages against PowerPoint. The change stays only if they get better.

The maintainers keep the paragraph mark of `rtf` of round 22 and the
Markdown reference of round 22. The item of `\sN` in "Left by round 22 of
the review" fixes `tdf158978.rtf`.

## Left by round 22 of the review

Round 22 of the review, on 2026-12-24, worked on the same seven areas as
round 21. The Windows VM did not start in this round, so no unit measured
Office. Each item names its source document.

1. The layout and the fonts:
   - With `-ivy-font-metrics: win`, 44 documents of `docx` got better and 7
     got worse, such as `tdf164499.docx` from 5.20 to 8.29 and
     `stress016.docx` from 10.74 to 13.23. In `tdf164499.docx` a tab in
     Calibri sits in a line of Times at 1.5 lines, and Word gives the line
     1.5 times the line of Times only. A run of white space in another font
     adds no height. The files for the VM are in
     `/home/ken/.cache/ivy-ci/r22-c117/vm/files`.
   - Word rounds the height of a line in `docx` to whole twips: Tahoma 12
     gives 14.5 points, not 14.484. Line heights with 4 decimals made
     `tdf128198-1.docx` worse, from 0.37 to 2.85, through its floating wrap.
   - PowerPoint ends the text of the anchors b and ctr at the last baseline
     plus the usWinDescent (`ls.ppt` at 110%).
   - The space between lines of pictures with `multipleSpace` is about 2
     pixels off (`issue-51265-3`, `tdf109137`).
   - `overflow-wrap: anywhere` and `break-word` do not break across the
     spans of the tokens of code (`unbreakableBefore` and `isLineStart` of
     `layout_inline.go`). The test page is `w4.html` in the folder `wrap` of
     the scratch files of c122. Since round 22 the Markdown reference wraps
     the code in a block, so `readme.md` of goldmark went from 16.75 to
     17.18 on A4. It went from 17.28 to 12.21 on Letter.
   - Chrome does not split a row of text of a wide block table across pages.
   - Chromium does not break after "/" before a letter (page 51 of the KF8
     book of `pg11`, "org/").
   - Han text with no language takes MS Gothic first, from the order of
     Fontconfig. Then `fb2` can drop the language.
   - `all: inherit` in `blockquote.calibre22` indents 2 em in Chrome and 1
     em in ivy.
   - "grouping" wraps in Chrome on Letter in `accessible-epub-3` (a book
     area of 720.98 pixels).
2. Word, RTF, Word 97 and OpenDocument text:
   - `rtf`: a paragraph with text now takes the font and the size of most
     of its text for its mark. This made `tdf158978.rtf` worse, from 1.22
     to 2.66, because `\sN` applies the character words of the style, such
     as `\fs20`, through `applyStyle` of `rtf/words.go`. Word keeps the
     `\fs24` of the group.
   - `odf`: a frame with `style:vertical-rel="char"` is 7.5 points low
     (`page-remove-fly-table.odt`, which went from 3.13 to 3.71 when its
     text became exact).
   - `docx` and `msdoc`: the text of the frames of `float-f-late` and
     `float-f-bottom` is 2.1 and 2.6 points off.
   - The layout: a table of `\tpvpara` moves with its anchor, a page table
     in mode 15 moves to the next page (`c111-float-deep-15`), and with
     `tblOverlap` Word never puts a second table beside the first (x=306).
3. The sheets:
   - Excel prints the second page of a band of columns that holds only the
     rows of the print titles, and ivy leaves it out: 3 pages against 4. The
     header title is underlined in Excel and not in ivy
     (`poi/xlsx/47737.xlsx`).
   - On the page from right to left of `libreoffice/xlsx/tdf66668.xlsx`, the
     lines of the white rectangles are in other places than in Excel. ivy
     prints 2 pages of rows for each band, where LibreOffice prints 1.
   - `56278.xlsx` gives 18 pages where Excel gives 23, and
     `shared-formula-test.xls` gives 810 where Excel gives 956.
4. PowerPoint and the charts:
   - The rings and curves of the legacy WordArt types 142, 143, 152, 153,
     166 and 167 now bend, but no one measured their adjust values.
   - PowerPoint draws the missing cells of a table with thin black borders
     (page 8 of `libre-office-100610-0.pptx`).
   - A Wingdings bullet that maps to Unicode draws with the ink of the font
     of the text: ● is 0.43 em, where "l" of Wingdings is 0.58 em (page 6
     of `45541-header`).
   - The entries of a legend on the right are 1.5 em apart in PowerPoint and
     1.35 em in ivy (page 8 of aascu).
   - The width of a horizontal title of a value axis, 0.155 of the chart,
     comes from 2 files only. A title of more than one paragraph is joined
     into one line.
5. Visio, Publisher and the metafiles:
   - The last line of a frame of Publisher can pass the bottom inset by
     about 1 point (TB94 and TB95 of `sample-newsletter.pub`). The rule is
     not known. Adding the inset to the height made it worse.
   - Publisher 98: only `sample98.pub` exists, with text only, and
     Publisher cannot save in that version.
6. The fixed pages and LaTeX:
   - MuPDF and PDFium smooth a small enlargement of an image, about 1.2
     times, and ivy draws it with the nearest pixel
     (`perf-images-inline.pdf` 5.66, `perf-images-repeated.pdf` 5.43).
     pdf.js differs from both, so D78 point 2 does not allow the change.
   - The rules of booktabs on page 4 of `repo/tex/report.tex` are 2 to 4
     pixels off.
   - The centered tabular of `t3/v.tex` is 5 pixels right of pdfLaTeX.
   - pdfLaTeX keeps a paragraph whole around an [h] float (`t3/w.tex`).
   - `\normalbaselineskip` reads 30 points, the `\footskip`, while the
     pages are assembled. It must keep the value of the class.
   - A page of fancyhdr must get the headrule also when all the fields of
     the head are empty.
   - `tiff8-preview.eps` is 22 by 11 pixels where Ghostscript gives 21 by
     11 (5.95).
   - xpstopng fills the VisualBrush of `mb02.xps` wrongly (27.48), and wpf
     gives 3.4.
   - ivy draws the scaled pages of the DjVu books 2 pixels wider than
     ddjvu.
7. The ebooks and the review:
   - The language of `gutenberg/txt/pg24264.txt` needs the field of D121.

## Left by round 21 of the review

Round 21 of the review, on 2026-12-23, worked on the same seven areas as
round 20. Each item names its source document.

1. The layout and the fonts:
   - Chromium lays out a spine file of an ebook that overflows the page
     area by less than 1 pixel at the next whole pixel, and scales it back.
     The overflow comes from justified lines of more than one inline piece,
     because Chromium rounds each piece up to 1/64 pixel. A fix rounds each
     justified piece up to 1/64 pixel, lays out at the whole pixel and
     scales by 720 over the width. `calibreBookArea` can then go back to 720.
     The test pages are in `/home/ken/.cache/ivy-ci/r21-c115/widen/`.
   - An automatic table gives its first column more than its min-content
     width, where Chrome does not (`7zip/chm/7zip.chm` on A4, pages 61 to
     70). The worst page of the book on A4 went from 19.06 to 20.47 in round
     21, because the pages now line up with Chrome up to page 64.
   - PowerPoint places the baseline of a line with percent spacing above
     100% at 0.75 of the line below its top. Round 22 built the property
     `-ivy-line-baseline: win <m>` in the layout. `writeParagraph` of
     `internal/drawingml/text_html.go` must set it when `tb.WinBaseline` is
     set, and a round must measure the result. Below 100%, the baseline is at
     the larger of the line less the descent at 100% and 0.75 of the line.
     For the anchors b and ctr, the text ends at the last baseline plus the
     usWinDescent. ivy puts the baseline at usWinAscent over the sum of the
     two, so Tahoma 24 at 110% is 2.5 points low. The data is in
     `/home/ken/.cache/ivy-ci/r21-c113/vm/out1/out/lines.tsv`
     (`npe.ppt`).
   - The table of contents of `poi/docx/stress004.docx` has its tab stops
     on the wrong side in paragraphs from right to left.
   - A cell with its own fill or border still spills its text past a cell
     that holds a value (`poi/xlsx/50299.xlsx`, page 20). The layout must
     clip the text without spreading the fill.
   - The minimum width of a room beside a shape, `minRoomWidth`, is 24
     pixels, where Publisher fills a room of 10 points
     (`poi/pub/sample-newsletter.pub`).
2. Word, RTF, Word 97 and OpenDocument text:
   - `rtf`: Word moves a table of `\tpvpara` that does not fit to the next
     page as a whole, with its anchor paragraph. ivy breaks it as a float of
     CSS.
   - `docx` in mode 15: Word moves a floating table anchored to the page
     that does not fit to the next page as a whole. ivy splits it.
   - `docx`: on a small page of 318 points, Word lets the first row of a
     floating table run past the bottom margin in every mode
     (`floattable-compat14.docx`). The rule is not known.
   - Word cannot open `forcepoint92.doc`, so it has no Word reference.
3. The sheets:
   - The foot space of 1.92 points of `42464-exp-ptg-ok.xls` is still open.
4. PowerPoint and the charts:
   - In a paragraph from right to left with a bullet, PowerPoint puts the
     first line about 11 pixels further from the bullet (page 11 of the
     ae-ac-uaeu deck). The rule is not known.
   - Arabic text in the charts is put in order but not shaped.
   - PowerPoint cannot open the deck `6afff8...ppt`, so its pages 7 and 9
     have no PowerPoint reference.
5. Visio, Publisher and the metafiles:
   - Publisher stores the type of the wrap of a shape in block 0x04 of the
     chunk of the shape in the stream Contents, of type 0x10 and 2 bytes.
     With no block, the wrap is Square. 0x0003 and 0x3003 mean Through, and
     0x0000 and 0x3000 mean None. The bits 0x3000 are not known, and the
     corpus has no Tight or TopAndBottom. `pub` does not read the block
     yet.
   - The line ends of Visio other than 1, 4 and 13 are not measured. It is
     not known whether PatternFlags 0x400 means a line end that does not
     scale.
   - `60677.wmf` does not change, because MS PGothic is missing (D120).
6. The fixed pages and LaTeX:
   - `testmath.tex` gives 38 pages where pdfLaTeX gives 41, because of item
     4 of "Work for okage".
   - The references of `calrgb.pdf` disagree on pages 6, 8 to 10, 12 and 15
     to 17, with a WhitePoint of [0.2 1 0.2]. ivy matches pdf.js.
7. The ebooks and the review:
   - The language of `gutenberg/txt/pg24264.txt` needs `Source.Language`.
   - The selector `:has(> a > b)`, which needs okage.

## Left by round 20 of the review

Round 20 of the review, on 2026-12-23, worked on the layout and the fonts,
Word, RTF, Word 97 and OpenDocument text, the sheets, PowerPoint and the
charts, Visio, Publisher and the metafiles, the ebooks and the review tool,
and the fixed pages and LaTeX.

1. The layout and the fonts:
   - The MathML `mtable` with labels of `idpf/epub/linear-algebra.epub` is
     narrower than in Chromium, which gives 795 pixels, so calibre shrinks
     page 32 and ivy does not (`internal/formula`).
   - `libreoffice/docx/tdf152298.docx` puts one row less on page 1 than
     Word, which keeps row 10.1 there. A cell that spans rows with vAlign
     bottom moves the footnote to the next page through
     `reportLastFootnote`. It scores 3.33, where it scored 1.73 before round
     20 made the separator of the notes as tall as in Word.
   - A tab that falls back to a CJK font makes its line taller. `docx` now
     gives the tab line-height 0.
   - The Chinese text of `gutenberg/epub/pg24264-images-3.epub` scores about
     46 on each page. The reference draws it in a heavier font of the
     system than Droid Sans Fallback, and the lines drift.
2. Word, RTF, Word 97 and OpenDocument text:
   - `docx`: a frame without `w:w` takes the width of its text. Word gives
     a frame of one empty paragraph 12 points (`tdf124423.docx`, frame 3).
   - `docx`: in Word, the lines with Office Math are about 1.5 points taller
     (`poi/docx/stress007.docx`). Measure the lines of Cambria Math on the
     VM.
   - `docx`: Word draws the separator of the continued endnotes across the
     column. This needs a way to style the later parts of a box.
   - `msdoc`: the width and the spacing of the horizontal rules of
     `poi/doc/bug51890.doc`.
   - `poi/docx/issue-51265-3.docx` got worse in round 20, from 2.52 to
     3.14. `multipleSpace` of `layout_inline.go` adds about 3 pixels between
     two lines of pictures of one paragraph, and Word adds nothing.
3. `internal/sheet`:
   - `forum-mso-en4-134670.xlsx` got worse in round 20. Its first band of
     rows is 1 pixel lower, with fainter white lines between the rows. The
     cause is likely the change of round 20 that paints the fill of a cell
     before its borders.
4. PowerPoint and the charts:
   - `msppt`: the strands of the gradients of page 2 of `missing-moveto.ppt`
     have no reference from PowerPoint, which cannot open the file.
   - `pptx`: `stress022.pptx` has only a reference from LibreOffice, which
     draws no SmartArt there. This is likely a fault of the reference, but
     there is no evidence from PowerPoint.
5. Visio, Publisher and the metafiles:
   - Publisher 98: Publisher on `ivy-win11-pub` does not save a file
     through COM, so the VM cannot make test files of Publisher 98. Saving
     probably needs an activated Publisher, which was not confirmed. A
     maintainer can make the test files by hand.
   - The agent of `ivy-win11-pub` did not answer on its fourth start of
     2026-12-23. `test/cmd/review/vm/README.md` says how to recover.
   - Publisher: the top of a wrap shape is not on the line grid. Snapping
     it to the grid made pages 3 and 4 of `sample-newsletter.pub` worse,
     because the spacing of the paragraphs moves the lines off the grid.
   - Visio: the custom line ends are checked only at arrow size 2. The
     layout of the strings of formulas in the files of Visio 6 is not
     known, so the decoder rejects them.
   - `60677.wmf`: GDI+ draws MS PGothic from its embedded bitmaps, bold only
     at some sizes. A synthetic bold made the score worse.
   - `poi/emf/simple-emf-windows.emf` has no scored reference, because
     GDI+ and Inkscape both leave out its EMR_ALPHABLEND icon.
6. The fixed pages and LaTeX:
7. The review:
   - The reviews of `linear-algebra.epub`, `jlreq-in-japanese.epub` and
     `pg24264.txt` do not end in 5 minutes with `-j 2`. Run them with
     `-j 1` or a longer `-timeout`.

## Left by round 19 of the review

Round 19 of the review, on 2026-12-18, worked on the layout and the fonts,
Word, RTF and Word 97, the sheets, PowerPoint, Visio and Publisher, and the
ebooks and the review tool.

1. The layout and the fonts:
   - The title of `poi/pub/sample-newsletter.pub` wraps because the
     fallback for regular Rockwell Condensed is about 1% wider than
     Publisher draws it. The run is not bold, so the bold-face scale of
     D114 does not apply.
   - calibre shrinks page 32 of `idpf/epub/linear-algebra.epub`, and ivy
     does not. The text of `idpf/epub/accessible-epub-3.epub` drifts by
     about 10 lines.
2. `internal/sheet`:
   - In `libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx`, Excel keeps
     rows 19 and 20 at the default 12.75 pt, so their Palatino font does
     not set their height. The change has no visible effect.
   - Office 2024 on Windows has no Arial Unicode MS, and Excel draws it
     with MS Gothic (`poi/xlsx/54524.xlsx`).
3. Visio:
   - `poi/vsd/v5-connection-types.vsd` shows only its thumbnail, which has
     no text. Its pages need a decision to read the files of Visio 5 (D94).
4. The review:
   - Since 2026-11-29, Word on the VM takes Cambria for Noto Sans and
     Carlito, where it took Calibri or Sylfaen. A new export of a document
     that names a missing font changes its font.
     `libreoffice/docx/tdf172156.docx` keeps its reference of 2026-11-29.

## Left by round 18 of the review

Round 18 of the review, on 2026-12-17, worked on the layout and the line
metrics of fonts, Word with D117, the sheets, PowerPoint, Publisher and the
charts, and the ebooks and the review tool.

1. The layout and the fonts:
   - Word gives a line of mixed fonts the largest usWinAscent plus the
     largest usWinDescent of its fonts, and the paragraph mark counts only
     on its own line (`libreoffice/rtf/tdf108947.rtf` against
     `libreoffice/rtf/tdf158978.rtf`). Round 18 built
     `-ivy-font-metrics: win`, which only `msdoc` sets. With it, `docx` and
     `rtf` got better in some files and worse in others, such as
     `libreoffice/docx/tdf164499.docx` (2.34 to 3.60). How Word places the
     extra line gap of hhea, and the rule of the paragraph mark, are not
     known yet.
   - The layout does not read the property `all`. ivy justifies the license
     items of `gutenberg/epub/pg11-images-3.epub` (page 52), which set
     `all: initial`, and calibre does not. Round 19 found that calibre
     ignores `all` for its own cascade and only resets the inherited
     properties, and that the rule of CSS made the book much worse (A4 7.61
     to 27.9). The code is in
     `/home/ken/.cache/ivy-ci/r19-c98/dbg/css_all_test.go.saved`.
2. Word, RTF and Word 97:
   - Round 18 measured on the VM that Word does not move the last
     footnotes to the next page for a chain of paragraphs that keep with
     the next one, and that LibreOffice never moves them in OpenDocument
     text. The rule that ivy builds for Word did not show in these test
     files either. The files are in `/home/ken/.cache/ivy-ci/r18-c94/vm/`.
3. PowerPoint, Publisher and the charts:
   - Publisher 98 does not read its pictures (WMF), its custom shapes, the
     rotation and the flips, the merged cells of tables and the master
     pages (D94). `poi/pub/sample98.pub`, the only Publisher 98 file of the
     corpus, has none of them, so this needs more files and the VM
     `ivy-win11-pub`.

## Left by round 17 of the review

Round 17 of the review, on 2026-12-17, worked on the layout and the line
metrics of fonts, Word 97 and Word, the sheets, PowerPoint and the charts,
and the ebooks and the review tool.

1. `internal/sheet`:
   - `libreoffice/ods/landscape-letter-form.ods` went from 5.60 to 7.77
     when ivy began to draw its print range. The form holds a date field,
     which shows today's date. The reference shows the date of the file.
   - The VM has no Dotum, so Excel draws it as Arial there. The
     maintainers keep those references (2026-12-17).

## Left by round 16 of the review

Round 16 of the review, on 2026-12-16, worked on the fonts of Word, the
layout, the sheets, PowerPoint with the charts and SmartArt, and the
ebooks.

1. The layout:
   - The native image of PowerPoint draws the synthetic bold thinner than
     its PDF does, about a 78th of the size. `poi/ppt/bug55030.ppt` got
     worse by 0.03, because PowerPoint draws its text with a real bold
     face.
   - calibre justifies a book to the whole pixels plus 63/64 px, and lets
     lines fit in that width, only when a justified line of the book
     almost fills the width. ivy gives every book that width (D113), so
     `idpf/epub/accessible-epub-3.epub` (Letter 20.72 to 23.38) and
     `gutenberg/mobi/pg11-images-kf8.mobi` (4.37 to 10.88) got worse.
   - When a table row breaks across pages, Chrome splits the description
     cell and puts two of its lines on the first page. ivy moves the whole
     cell to the next page (`7zip/chm/7zip.chm`, Letter page 22).
   - Chrome draws a horizontal scrollbar about 15 px tall under a `pre`
     with `overflow: auto` whose code runs past the block
     (`goldmark/md/readme.md`). ivy wraps the code instead.
2. The fonts of Word:
   - `poi/docx/stress011.docx` draws its Arabic with Noto Naskh Arabic,
     whose letters are 0.593 em wide, where Traditional Arabic gives 0.462
     em. Word gives 27 pages. A scale for a fallback face of a script needs
     the widths in the table of D111 and a change of the layout.
3. PowerPoint and the charts:
   - The horizontal 3D bars of `poi/pptx/libre-office-100610-0.pptx`, page
     2, have about 4.5% more side margin in PowerPoint. No rule is known,
     and the maintainers chose not to fit this one file.
   - Draw 3D bar and line charts with `rAngAx` 0 as a true 3D rotation,
     with no perspective when `perspective` is 0. No document of the corpus
     uses it.

## Left by round 15 of the review

Round 15 of the review, on 2026-12-14, worked on the drift of long ebooks,
Word 97 to 2003, Word and OpenDocument text, the sheets and PowerPoint.

1. `msdoc`:
   - `poi/doc/53379.doc`: Word wraps the right column of the property list
     on page 4 narrower. Word ends the line at 506.57 pt and ivy at 506.09
     pt, where the limit is 505.15 pt. This waits for `-ivy-font-metrics:
     win` in `msdoc` text.
   - `poi/doc/20-force-on-a-current-s00.doc` gives 8 pages, where Word gives
     9, and the wrap around the figure on page 1 differs.
2. `docx`, `odf` and the layout:
   - `libreoffice/docx/tdf104061-table-section-columns.docx`: round 16
     gave the piece of a split row the minimum height of the row
     (`-ivy-row-split: height`), but ivy no longer splits this row. Word
     moves "www.clarerotary.org.au" to page 2, because its Tahoma lines
     are taller.
   - `poi/docx/stress014.docx`: a frame with `framePr vAnchor="page"
     y="12526"` in a section of 2 columns stays at the top of column 1.
     LibreOffice puts it at the bottom of the page. The layout cannot place
     a page float in columns (D60 point 6).
3. `internal/sheet`:
   - `libreoffice/xlsx/tdf58243.xlsx` now fits at 51%, as in Excel. Round
     15 also saw one row less on page 1. That was not checked again.
4. Ebooks:
   - How calibre rounds the page height of the papers that round 15 did
     not test is not known.

## Left by round 14 of the review

Round 14 of the review, on 2026-12-14, built D112 to D114 and D116, and
fixed the turned gradients of `msppt`.

1. Hyphenation (D112):
   - Hungarian has no patterns. `hyph-hu.tex` of hyph-utf8 offers only MPL
     1.1, GPL 2.0 or LGPL 2.1 (hard rule 6). It needs patterns under
     another license.
   - `w:consecutiveHyphenLimit` and `w:doNotHyphenateCaps` have no
     property in the layout.
2. Ebooks (D113): the Chinese text of
   `gutenberg/epub/pg24264-images-3.epub` has lines of 20 px in ivy and
   21 px in calibre. With point 1 of D113, the book gives 386 pages on A4,
   where calibre gives 421, and its worst score went from 23.95 to 33.64.
   Point 3 of D68 also removes the spaces of about 5 pages.
3. Fonts (D111, D114):
   - `poi/docx/stress011.docx`: ivy draws its Arabic with a fallback face
     that is much wider than Traditional Arabic. The scale of D111 does not
     apply to the face of a script fallback, and most lines have exact
     heights. It gives 33 pages, where Word gives 42.
   - Word likely gives a run of complex script the line of its `w:cs`
     font. No cached page showed a gain yet.
   - Word's line height for the fonts of Chinese, Japanese and Korean is
     not known. MS Gothic is 1.4 em in `tdf133647-unicode.docx`.
   - `boldName` of `pub/fonts.go` repeats `font.NameStyle`, and `pub` can
     call it.
4. PowerPoint:
   - Path gradients with `path="shape"` and the focus outside the shape.
     PowerPoint keeps the focus at the corner of the box and draws a fan of
     triangles from it through the vertices. ivy moves the focus into the
     shape (`repo/pptx/path-gradients.pptx`, slide 4).
   - PowerPoint broke "www.example.com" after the first "." in a test
     file of round 14. It can be a forced break, and no rule follows it
     yet.
   - The rule of round 14 for turned gradients (fUseShapeAnchor, the
     metroBlob, and fillAngle modulo 180) also reaches the turned shaded
     fills of `msxls`, `msdoc` and `pub`. No document of theirs changed,
     and no test file of Word, Excel or Publisher shows it yet.

## Left by round 13 of the review

Round 13 of the review, on 2026-12-14, worked on the sheets, OpenDocument
text, RTF, Publisher and PowerPoint, and built D110 and D111.

1. `msxls` and `internal/sheet`:
   - Find when Excel refits the rows of an xlsx file. `msxls` follows
     DEFAULTROWHEIGHT, and xlsx has no evidence yet. The MS PGothic rows of
     `poi/xlsx/50299.xlsx` print lower than in Excel.
   - Excel does not print the sheet "Example YTP 2" of
     `poi/xls/external-name.xls`. Its records match those of "CG YTP
     Template", which Excel prints.
   - Excel draws three more empty pivot rows, with borders, under the
     pivot tables of `libreoffice/xls/pivottable-ext-source-fields.xls`.
     Excel draws a pivot table again from its records, and ivy shows only
     the cells. After round 15, ivy gives 40 pages, where Excel gives 42.
   - `digitWidths` of `internal/sheet/excel.go` has no Arial Narrow. By
     D110 its digit is 0.4561 em. No workbook of the corpus has it as its
     default font.
   - `printHeight` can take the Windows metrics of the table of D111 for
     a font that ivy does not have.
2. `odf`:
   - LibreOffice shrinks the spaces of the last line of a justified
     paragraph, with loext:word-spacing-minimum. Its limit gets smaller as
     a line has more spaces: 25 percent with 6 spaces, about 14 percent
     with 17, and about 6 percent with 66. Find the rule before the layout
     follows it (`tdf173389-smart-hyphenation-nl.odt`).
   - A frame with the wrap none in a table cell pushes the text of the
     cell below it in LibreOffice. The row splits, and the frame stays on
     the page up to its edge (`tdf116501.odt`, pages 1 and 2).
   - The text beside a frame takes the margin of its own side (fo:margin-right
     0), where `-ivy-wrap-flow` takes the larger margin (`tdf152106.odt`,
     page 3).
   - The dots of the tab leader of a table of contents start right after
     the text in LibreOffice (`abi11870-2.odt`).
   - The review gives LibreOffice Linux Libertine G, which ivy does not
     have. DejaVu Sans is in the fonts module since D114.
3. `rtf`: `\sectd` and the page words inside a footnote that does not
   close change the section in ivy (`forcepoint75-1.rtf`). LibreOffice
   keeps the size of the first section for every page. Find what Word
   does.
4. `pub`:
   - Publisher sets each line beside a picture by itself. ivy cuts the
     column into bands, so up to one line of space is lost at each edge of
     a band, as under "A question and answer" on page 4 of
     `sample-newsletter.pub`. This also covers item 5 of "Left by phase
     10". A fix needs a flow of two passes or exclusions in
     `internal/layout`.
   - The space after a paragraph of a frame of DrawingML is padding-bottom,
     so it counts at the bottom of a frame. Publisher does not count it. The
     second paragraph of "Our Excursion" (story 8) of `sample-newsletter.pub`
     needs 63 points in a frame of 62.3 points and moves to the next
     column. A margin, which the layout drops at a break, would follow
     Publisher.
   - The "best fit" of Publisher sets one size for all the text of a frame:
     72 to 69.36 points in `51318.pub`, and 9 to 12 points for "Contoso Art
     Gallery" in `sample-brochure.pub`. Find the block that marks it.
   - In `51318.pub`, the lines of "I pick things up" are 1.378 em apart.
     Neither metric of the font explains it.
5. `pptx`, `msppt` and `internal/gowemf`:
   - PowerPoint gives no image and no PDF file of `stress022.pptx`. Its
     SmartArt fills follow the drawing that PowerPoint wrote for slide 4 of
     `poi/pptx/60810.pptx`.
6. The fonts of D110 and D111:
   - WordArt of `internal/drawingml` and `internal/odraw`, and the fonts
     that a PDF or PostScript file names and does not embed
     (`pdf/fonts.go`, `ps/pages.go`), do not take the scales of D110 and
     D111. The resolver of a PDF font returns only the data of the font.
   - The metafiles and the charts do not map Calibri Light to Carlito at
     the weight 300. They now draw it with Liberation Sans at 0.913 of its
     width.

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
6. Keep a box of `\vbox{\hbox{X}}` as wide as its content in a centered
   paragraph. `contribute` of the engine wraps any box under a `\leftskip` of
   fil to `\hsize`. Source: the review of LaTeX, 2026-11-25.
7. Make `\upshape` and `\normalfont` change only the shape, not the series and
   the family: `\textbf{\emph{x}}` loses its bold today. Add the italic
   correction after `\textit` and `\emph`, about 0.7 to 0.8 points, as
   pdfLaTeX does. Draw a roman bold italic with `lmroman10-bolditalic`, which
   the module fonts does not hold. Source: the review of LaTeX, 2026-11-25.
8. Give a mark of `\section[short]{long}` the short title, and read the short
   title in a class that calls `\@sect` itself. Draw the leader dots of a
   contents entry in roman when its title switches to sans. Source: the review
   of LaTeX, 2026-11-25.
9. Find the widths of `latex2e/tex/testmath.tex` that differ from pdfLaTeX,
   such as `\eqref`. Its page breaks follow the heights of the displays:
   ivy gave 39 pages where pdfLaTeX gives 41. okage v0.26.2 gives the
   displays the heights of pdfLaTeX, so count the pages again. Source: the
   review of LaTeX, 2026-11-25 and 2026-11-29.
10. Leave out the extra `\baselineskip` above the first row of an alignment
    display (gather, align) in `placeAlignmentDisplay`. A gather after a line
    is 45 pixels below it in ivy and 28 in pdfLaTeX. Let a display that is too
    wide shrink its math glue, as pdfLaTeX does. Source: the review of LaTeX,
    2026-11-25.
11. Indent a paragraph that starts with math, and give the proof of amsthm
    `\topsep` 6pt plus 6pt in place of `\medskip`. Read the spaces, the
    indent, the punctuation and the head spec of `\newtheoremstyle`. Source:
    the review of LaTeX, 2026-11-25.
12. Take `\fontdimen5` of each face of Latin Modern from the TFM of Computer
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
2. Draw the depth of a 3D pie, line and area chart. A 3D pie draws as a
   flat ellipse, and the other 3D charts as their 2D form. Round 16 of the
   review drew the depth of 3D bar charts. Source: `internal/chart`.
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
7. `pub`: no block of the stream Contents marks the pages that Publisher
   keeps for itself. A page of the publication has the blocks 0x01 and
   0x02, and the pages that Publisher keeps have neither, so ivy shows the
   pages with shapes. The list of the pages ends with four such entries.
8. `pub`: [MS-DOC] describes the STSH, BTEC, BTEP and FKP of Word, not
   their layout in Quill. ivy learned the layout from the corpus.
9. The plan names `link-at10.pub`, `link-at20.pub` and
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

1. Predict the height of a row whose text wraps. `internal/sheet` predicts
   the height of a row from the line height of its fonts in the book, and
   from its borders (D107). A cell whose text wraps can make its row higher
   than the prediction. Then the probe row of a part does not start a page,
   and the book lays out the parts one after the other. `TestPartsWrap` and
   `TestPartsMerged` show it. Source: `internal/sheet`, 2026-12-11.
2. Draw the soft masks of `hayro/pdf/tile-clamp-bug.pdf` faster. On
   2026-12-11 `softMask` takes about 16% of the time of a page whose images
   are in the cache. The page draws 28 soft masks, and each band draws each
   mask once, only on the pixels that it composites. So a key for the cache
   of the masks does not help. The time goes to the content of the masks, to
   `MaskFromLuminance` of okage and to the layers of the groups. The group of
   an image with an SMask keeps its pixels in a layer before the mask
   applies, as upstream does. A draw of the image without a group rounds the
   pixels in another way. okage can make `MaskFromLuminance` faster without a
   change of bits: skip the division by an alpha of 255, and take each byte
   divided by 255 from a table, as item 1 of "Work for okage" asks. Source:
   `internal/display` and okage.
3. Allocate less in the boxes of a book. On 2026-12-11 one run of
   `test/cmd/perf` on `idpf/epub/linear-algebra.epub` allocated 2,530 MB in
   14.2 million objects. About 360 MB of it is the text boxes that hold only
   white space. The layout cannot leave them out, because the collapsible
   spaces of `ProcessWhitespace` go from one text box into the first text of
   the next block. A box can go only when it does not change that state, and
   the builder does not know the state. Most of the rest comes from okage:
   `roxmltree`, `cssselect2` and `texmath`. Source: `internal/layout` and
   okage, 2026-12-11.
4. Render a far page of a long sheet without a second layout of its part.
   `countAll` keeps the layouts of the parts after the page that the program
   asked for, as many as there are free places among the 4 loaded documents
   (D107). A page farther than these parts lays out its part again. Keeping
   every layout would hold every row in memory (D55). Source:
   `internal/layout`, 2026-12-11.
5. Make the masks of the clips of a sheet cheaper to fill. On 2026-12-11 the
   masks of the clips take about 8 percent of the time of the pages of
   `poi/xls/legal-portrait.xls` and `poi/xls/landscape-a4-drawing.xls`.
   `OkageDevice` makes the mask of a clip at its first use. A rectangle that
   covers each pixel of the clip in full or not at all clips with
   `NewRectMask` (okage D86) or with no new mask. Most of the other clips of
   a sheet are the rectangles of the cells, whose sides are not on the grid
   of the pixels, and the trapezoids of the sides of the borders. Each costs
   a `Mask.FillPath` of okage, about 7 microseconds, mostly the scan
   conversion and the pipeline that each fill compiles. Item 7 of "Work for
   okage" asks for a cheaper fill. Source: `internal/display`, 2026-12-11.
6. Make the galley of D57 pay in a book of many documents. `countAll` of D48
   shares its CPUs with the galleys through a budget (D107). The pages of
   `pg24264-images-3.epub`, 13 documents of about 80 pages each, reach most
   parts before the parts are ready. Its count takes the same time and
   allocates 1,020 MB instead of 877 MB. Start a galley in `countAll` only
   when a CPU is idle, or give the first part more of the text. Source:
   D57, 2026-12-11.
7. Take more lines from the galley of D57. The galley keeps no line that
   holds an image, an inline-block, a footnote call or the placeholder of a
   positioned box, and no line next to a float. Each part takes the
   elements of the document, but styles and builds its boxes again. On
   2026-12-11 the count of `pg1342-images.html` takes 0.15 s and the count
   of `pg24264.txt` 0.39 s. Source: D57, 2026-12-11.
8. Shape again fewer parts of a paragraph. The first short text of
   `SplitFirstLine` shapes the whole text as the parent, and each line takes
   its glyphs from it (`internal/layout/text_shape_slice.go`). A cut that
   HarfBuzz marks as unsafe still shapes the part on its own. Liberation
   Sans kerns a space with T, A, V, W and Y, so a line that starts with one
   of them shapes again. This is about 4% of the shaped characters of
   `pg1342-images.html`. Source: `internal/layout`, 2026-12-11.
9. Lay out the lines of a block without a coroutine. `layout_block.go`
   starts an `iter.Pull2` coroutine for each block, and each coroutine
   grows its stack from the minimum. In a CPU profile of
   `pg1342-images.html` and `pg24264.txt`, the copies of the stacks take
   0.41 s of 13.35 s. Source: `internal/layout`, 2026-12-11.

## Work for okage

Each item is a request to okage (D8). Ask a maintainer, as `AGENTS.md` says.

1. Make `MaskFromLuminance` of `transparency.go` faster, with the same
   bits. It is about 3% of the time of a page of
   `hayro/pdf/tile-clamp-bug.pdf`. It can skip the three divisions by an
   alpha of 255, because a division by 1.0 is exact, and take each byte
   divided by 255 from a table of 256 floats. Source: item 2 of "Left by the
   speed of 2026-11-18", 2026-12-11.
2. Fill a small path into a `Mask` faster. Each `Mask.FillPath` and
   `Mask.IntersectPath` compiles the pipeline of the blitter of the mask
   again, which allocates about 3 KB. The pipeline is the same for each
   fill, so okage can compile it once. A fill of a rectangle along the axes
   can also give the bytes of the scan converter without it. `IntersectPath`
   on a mask of `NewRectMask` makes the pixels of the whole rectangle first,
   and it can make only the pixels of the path. ivy works around this in
   `clip.mask` of `internal/display`. Source: item 5 of "Left by the speed
   of 2026-11-18", 2026-12-11.

3. Draw a stroke that is thinner than a pixel with the coverage that
   MuPDF gives it, as D118 decides. A thin border of 0.72 points gets 1.1 to 1.5 pixels of
   ink at 96 dots for each inch, where MuPDF gives the 0.96 pixel of
   Excel. Until then, `internal/sheet` cannot take the widths that Excel
   prints, 8, 16 and 24 dots for thin, medium and thick, because they make
   the sheets worse. okage D121 decided on 2026-12-23 that okage gives
   this rule as `CoverageExact` of `Paint.Coverage`, and okage v0.26.4
   holds its test of the ink of thin strokes. The rule itself waits in
   the backlog of okage. Source: round 20 of the review, 2026-12-23.
4. Raise an accent over a tall letter by the height of the letter less the
   x-height, as rule 12 of Appendix G of the TeXbook says. `texmath` puts
   the tilde of `\widetilde{D}` too low, so `\left|` picks a smaller
   delimiter, and `latex2e/tex/testmath.tex` gives 38 pages where pdfLaTeX
   gives 41. Source: round 21 of the review, 2026-12-23.
5. Drop the newline after `<pre>` in a table cell, as the HTML parser
   already drops it in the body. `inCellPhase` has no override of
   `processSpaceCharacters`, and one that calls the version of `inBody`
   fixes it. With it, `7zip/chm/7zip.chm` gives the page count of Chrome on
   Letter, A4 and A4 landscape: 109, 105 and 127. The patch is in
   `/home/ken/.cache/ivy-ci/r21-c115/okage-incell-newline.patch`. Source:
   round 21 of the review, 2026-12-23.

## Work for magic

Each item is a request to magic (D8). No item is open on 2026-11-19.
