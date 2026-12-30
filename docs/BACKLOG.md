# Backlog

This document holds the work that is known and not done, with where it came
from. When an item is done, delete it, and record anything that was decided
in `docs/decisions/`.

## Units in progress

A unit is one package, or one file of a port with its tests. Claim a unit
here before you start it, with the date. When the change is committed,
delete the claim.

## Found by the visual review

The review command in `test/cmd/review` renders the corpus of
`test/review/corpus.tsv` beside reference programs. Its runs of 2026-11-17
found these faults. Each item names a file of the corpus.

4. Measure the page floats of D60 in Word, with the files `float-*.docx` of
   `docx/testdata` and `float-*.doc` of `msdoc/testdata`. LibreOffice 26.8
   places the floats of these files within 0.05 inch of ivy, except for two
   files. D102 now places the tables of `float-t-loop2` and `float-t-nofit`
   as Word does. The meaning of inside and outside on the vertical axis is
   not measured. Source: `msdoc`, `docx`, `odf` and the layout, D60.
7. Compare the WordArt of `internal/odraw` with PowerPoint. The warps read
   their adjust values with the defaults that LibreOffice draws. The rings
   (142, 143), the curves (152, 153) and the two mixes (166, 167) bend
   between the curves of their preset text warps, with the default adjust
   values of those warps (`envelopeNames` of `internal/odraw/warp.go`). No
   one measured how PowerPoint maps their adjust values. The buttons (147,
   151) draw as plain text. LibreOffice puts one line of 166 and 167 in the
   first band, and the bands of more lines are not known. The shift of the
   waves (adjust2) is left out, and so are fKern and gtextFShadow. A file
   with WordArt of each kind can give the size of the text along an arch.
   Source: `internal/odraw`, and round 22 of the review.
9. Put the caption "Figure 2" of `libreoffice/odt/tdf146272.odt` 4 pixels
   higher, as LibreOffice does. In LibreOffice, a line that holds objects as
   characters and no text has no descent. `odf` does this only for an object
   that is alone in its paragraph. Here the picture is followed by text that
   wraps to the next line. Source: `odf` and the layout, 2026-11-27.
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
22. Measure the line ratio of Century Gothic, 1.2261, which `docx`, `msdoc`
    and `rtf` give to Century Gothic and to URW Gothic. It is not read from
    the font. Page 1 of `poi/doc/floating-pictures.doc` matches Word with it.
    Source: `docx`, `msdoc` and `rtf`, 2026-11-25.
26. Place a frame of `odf` in an area of the page (`style:horizontal-rel`
    page, page-content, page-start-margin or page-end-margin) in a table cell,
    a frame, a header or a footer. LibreOffice 26.8 places it from the page.
    There `odf` does not know the width of the column, so ivy floats the
    frame at the edge of the column (`floatLeft` of
    `odf/text_paragraph.go`). D98 places such a frame in a section with
    columns. Source: `odf` and D63, 2026-11-27.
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
38. Measure the shapes of Office Drawing whose geometry follows
    LibreOffice with a file of PowerPoint 97 to 2003: an arc (type 19) with
    other angles, whose box holds the arc and the center of its circle, the
    head of the circular arrow (type 99), which ECMA-376 puts on the ring,
    and the U-turn arrow (type 101). PowerPoint 2016 saves these shapes as
    freeforms, so it cannot give them. The ribbons 53 and 54 match
    PowerPoint within a few pixels. Source: `internal/odraw`, 2026-11-27,
    and round 25 of the review.
39. Draw the line callouts of Excel 97 with two and three segments
    (AutoShapes 110, 111, 114, 115, 118 and 119, from `AddCallout` types 2
    and 3) as Excel does. `msxls` draws the lines of the callouts, but it
    cuts these callouts at the left. The callouts of types 1 and 4 match
    Excel. Source: `msxls` and `internal/odraw`, 2026-11-27, and round 25
    of the review.
41. The QuickDraw drawing of `internal/pict` has no reference. No file of
    the corpus has a PICT picture, and PowerPoint and Word 2016 on the VM
    cannot draw PICT. LibreOffice does not draw as QuickDraw does, so it is
    not a reference either. On 2026-12-25 the maintainers decided that the
    review keeps only the unit tests of `internal/pict`. These choices are
    not checked against QuickDraw: one last rectangle that the "same"
    opcodes of rectangles, rounded rectangles, ovals and arcs share, the
    direction of the opcode Origin, ChExtra, which the package skips,
    outline and shadow, which draw as plain text, and the arithmetic modes,
    which draw as patCopy. Source: `internal/pict`, 2026-11-27, and round
    23 of the review.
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
    The fix needs the layout. Word paints the headers and the footers
    behind a `behindDoc` picture of the body. `StackingContextFromPage` of
    `internal/layout/stacking.go` paints the margin boxes after the content
    of the root with a z-index of -1. Source: `docx` and the layout,
    2026-11-29, and round 25 of the review.

53. Print the sheets as Excel does in these cases:
    - Find the padding of a wrapped cell. `poi/xls/42464-exp-ptg-ok.xls`
      needs at least 4 pixels, and `poi/xlsx/51626.xlsx` looks closer to 2.

    The Windows VM lacks Aptos Narrow, so the references of
    `repo/xlsx/chart-data-table.xlsx`, the treemaps and the sunburst are
    about 15% too wide. The fallback font of Aptos Narrow of
    `internal/chart` is wider too, so the labels of the treemaps wrap more.
    Source: the review, 2026-11-29.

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
    - msdoc and rtf can set `-ivy-trailing-height` too.
    - Find whether Word shrinks the spaces of justified lines in the modes
      11 to 14 of docx and in RTF. Only mode 15 shows it.
    - Find the meaning of the flag fExpShRtn of msdoc with a .doc that has
      a line break in a justified paragraph.
    - Column 2 of page 1 of
      `libreoffice/docx/tdf104061-table-section-columns.docx` is about 10
      pixels higher than in Word around its title lines, so the cell with
      "www.clarerotary.org.au" fits on page 1 in ivy, and the row
      "Tonight's Meeting" stays in column 1. Word moves
      "www.clarerotary.org.au" to page 2, because its Tahoma lines are
      taller. Word draws Engravers MT with Palatino Linotype Bold. ivy takes
      Aptos Serif, and then Liberation Serif. Round 16 gave the piece of a
      split row the minimum height of the row (`-ivy-row-split: height`),
      but ivy no longer splits this row.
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
    - `poi/doc/20-force-on-a-current-s00.doc` gives 8 pages, where Word
      gives 9, and the wrap around the figure on page 1 differs. Round 23
      lowered its equations into the descent of their lines, as Word does,
      and its worst page went from 8.62 to 6.17.
    - The linked pictures of `poi/doc/bug51890.doc` (12.97) wrap the text
      in another way than Word.
    - Two floats of
      `tdf153613-anchored-after-pg-break5.rtf` placed from their paragraph
      cannot sit side by side within their distances of wrap.
    - Word puts the floating table of `repo/doc/float-t-bottom.doc` 7
      pixels to the left of ivy, and the table of `float-t-bottom.docx` 6
      pixels to the right of ivy.
    - Measure steps 3 and 4 of the build of D102, the rows that a table
      takes again and the return to the anchor, with more files of Word.
      Only `float-t-late`, `float-t-loop2` and `float-t-loop3` show them.

    Source: the review, 2026-11-29.

56. Draw PowerPoint as PowerPoint does in these cases:
    - No font of the module fonts has the mailbox of Wingdings (U+1F4EA to
      U+1F4ED, U+272D, U+2709).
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
      LibreOffice is tighter than in ivy. PowerPoint cannot open the file,
      so pages 7 and 9 have no reference of PowerPoint.

    Source: the review, 2026-11-29.

57. Settle these points of the review of D80:
    - Most mixed pages drift by more than 12 pixels, such as rows that
      grow, or hold other content. The shift search cannot change them.
    - A metafile compared by GDI+ and Inkscape has no PDF for a third vote,
      so 105 documents have a low confidence.
    - Look at the 396 documents under 3 whose new class is a fault with a
      high confidence, such as `libreoffice/docx/starbats-bullet.docx` (no
      bullets), `libreoffice/odt/table-extrusion1.odt` (no table border)
      and `poi/doc/bug45269.doc` (no frame).

    Source: the review, 2026-11-29.

59. Set the documents of text as calibre and Chrome do in these cases:
    - calibre joins indented lines too, such as a table of contents or a
      poem. D34 rule 2 keeps them, and D84 keeps D34, so the text of
      `gutenberg/txt/pg11.txt` [A4 landscape] stays about 8 lines below
      calibre (21.71).
    - The pages of long books drift: Chrome leaves one line at the top of
      the next page in place of moving a paragraph of 3 lines, and the CJK
      line heights come from the fonts of the machine of the reference.
      Round 15 fixed the half leading, the page area, the breaks before
      lists, the font sizes and the FB2 headings. Item 3 of "Left by round
      15 of the review" lists what is left.

    Source: the review, 2026-11-29.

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

    The Windows VM lacks Traditional Arabic, B Lotus and IRMitra, which
    `poi/docx/stress004.docx` and `poi/docx/stress011.docx` name. Word falls
    back to Times New Roman or Arial, and ivy to another font. Source: the
    review, 2026-11-29 to 2026-12-14.

62. Draw the drawings and the pictures as their programs do in this
    case:
    - The font "Euclid Symbol" of `poi/wmf/64716-image3.wmf` is not a
      symbol font in ivy. GDI+ falls back in the same way.

    `test/review/reference-faults.tsv` marks the references of
    `poi/vsdx/test.vsdx` (LibreOffice), `poi/wmf/santa.wmf` (GDI+),
    `poi/emf/simple-emf-windows.emf` (GDI+),
    `psd-tools/psd/32bit.psd` (ImageMagick) and `microsoft/xps/mb01.oxps`
    (libgxps) as wrong. Source: the review, 2026-11-29.

64. Finish phase 9, the layout of SmartArt (D76, D89):
    - custLinFactNeighborX and Y: find the size whose fraction the move
      is.
    - The rule w with fact in lin: PowerPoint shrinks the spaces of
      sibTrans to 13% and the nodes to 46% in hProcess9, where ivy shrinks
      both evenly. One sample is not enough.
    - The accent shapes of pyra, hierAlign and the styles of the branches,
      and the rotation of the text (autoTxRot, txDir, vertical text).
    - orgChart1 and AccentedPicture differ from PowerPoint by 11 to 100%.
      Round 23 made a composite inside lin grow to fit a scaled child, and
      drew vList3, hierarchy4, BarList and custAng as PowerPoint does.
    - The fill of a picture with negative insets of fillRect, and the
      small pictures that PowerPoint scales by the nearest neighbor
      (`libreoffice/pptx/tdf93830.pptx`).
    - A built-in layout without its part is still left out (D76 point 2).
    - D97: find the rule of Word for Noto Sans. On 2026-12-14
      `test/cmd/panose` read all the fonts of `ivy-win11`, with their
      signatures. With that table, Noto Sans takes Bahnschrift, where Word
      draws Calibri, and `libreoffice/doc/tdf95576.doc` goes from 0.26 to
      1.88 and `libreoffice/doc/landscape-letter-form.doc` from 4.76 to
      5.97. So the table of the PANOSE numbers stays as it was, and only the
      metrics of D111 come from the VM. The table of the VM replaces it only
      after the rule is found. `fdo48718-1.docx` also names Noto Sans, and
      ivy draws another sans font. Since 2026-11-29 Word on the VM takes
      Cambria for Noto Sans and Carlito, where it took Calibri or Sylfaen,
      so a new export of a document that names a missing font changes its
      font. `libreoffice/docx/tdf172156.docx` keeps its reference of
      2026-11-29. The rule that takes the font with the fewest ranges for
      the first script is a guess too. Check it against the table of the
      VM with `tdf134063.docx`, `floattable-table-row-keep.docx` and
      `floattable-deleted-anchor.docx`, which take Sylfaen in Word.
    - D98 and D99 are on only for `odf`. A section of `docx` with columns
      (`w:cols` of `w:sectPr`) can turn on `-ivy-float-scope` and
      `-ivy-column-footnotes` too. In `poi/docx/stress014.docx`, a frame
      with `framePr vAnchor="page" y="12526"` in a section of 2 columns
      stays at the top of column 1, and LibreOffice puts it at the bottom
      of the page. Page columns of `odf` (`style:columns` of a page layout)
      have no footnotes of each column. All the footnote areas of the
      columns take the height of the tallest, and the separator of a column
      is faint (`libreoffice/odt/tdf145826.odt`, 5.52).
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
      Round 25 of the review counted about 60 sheets whose label of the
      name counts as extra ink, such as `poi/xls/simple.xls`,
      `poi/xlsx/simple-normal.xlsx`, `poi/xlsx/comments.xlsx`,
      `poi/xls/d-star.xls` and `libreoffice/xls/cell-borders.xls`.

    Source: the review chains 52 to 59, 2026-12-09.

68. Fix what the review chains 52 to 59 left:
    - `docx`: `stress006.docx`: page 4 drifts by one line.
    - `rtf` puts a tab after the number of a list (`rtf/lists.go`), but it
      lacks two rules of `docx` (`docx/paragraph.go`). The tab of `docx`
      has `line-height: 0`, so a fallback font of the tab gives no height
      to the line. Before a picture as wide as the rest of the line, the
      number of `docx` is a box that ends at the tab stop
      (`poi/docx/chartex.docx`).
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
    - The images of D109: Visio draws `poi/vsd/v5-connection-types.vsd` 16
      pixels wider than its page, because a shape goes past the page.
      Publisher rounds the size of a page down, so an A4 page is 793 by 1122
      pixels, where MuPDF gives 794 by 1123. Each run of `office2pdf.ps1`
      writes `export.tsv` of the cache again, so the run of Publisher
      replaces the lines of PowerPoint and Visio. `sources.tsv` keeps them.
    - `missing-moveto.ppt` scores 12.29 on page 2 against LibreOffice after
      the arcs of MS-ODRAW, where it scored 11.03, and its other pages
      improve. The slide looks closer to LibreOffice than before.
      PowerPoint cannot open the file, so the strands of the gradients of
      page 2 have no reference of PowerPoint.
    - The ebooks: calibre finds the fake margins in the whole book, and ivy
      in each file (`internal/layout/book_margins.go`).

    Source: the review chains 52 to 59, 2026-12-09.

## Decided on 2026-12-23

The maintainers answered the questions of rounds 18 to 20 on 2026-12-23.
Round 21 built most of the answers, and round 25 of the review built
D118.

The maintainers keep the rule that Publisher never hyphenates a centered
paragraph, the change of round 20 to `7zip/chm/7zip.chm`, the review
without Chrome above 480 dots for each inch, and
`poi/emf/simple-emf-windows.emf` without a scored reference. GDI+ and
Inkscape both leave out the EMR_ALPHABLEND icon of that file.

## Decided on 2026-12-24

The maintainers answered the questions of round 21 on 2026-12-24. These
answers are not built yet:

1. `docx` uses the rule `anchor` for a floating table in Word
   compatibility mode 14 too. Word splits the row at the margin, at 693.75
   points, where `anchor-overflow` keeps it to 763 points. Round 22 built it
   and took it back, because `floattable-compat14.docx` went from 0.83 to
   5.73. Round 23 measured 31 variants of the table on the VM. Word moves a
   floating table up when the whole table fits. When it does not fit, Word
   splits the row about 40 points below the margin on a page of 318
   points, and at the margin on a page of 792 points. Word moves a table
   with no `tblpX` up, and it does not move a table with `tblpX="0"`.
   Round 24 found that Word places the table in the same place with no
   `tblpX`, with "0", with "200" and with center, as ivy does. On
   2026-12-25 the maintainers dropped the rule of a missing `tblpX`.
   The files and the pages of Word are in `~/.cache/ivy-ci/r23-c125/vm/`.
2. A round measures on the VM how Excel fits the rows of a binary file when
   it opens it, and checks the rule of `ExcelRows.Strict`, which only grows
   a row. Round 23 ran the probe of round 22 and did not settle the rule.
   The rows that Excel fits depend on the version in the BOF record of the
   file, and a new probe must find how. The data of Excel is in
   `~/.cache/ivy-ci/r23-c126/vm/out-c119/`, and
   `~/.cache/ivy-ci/r23-c126/rowrule.py` compares it with the ROW records
   of the files. Round 23 measured and built the step of an indent, three
   spaces of the default font at 600 dots per inch
   (`ExcelRows.IndentStep`), and the height of a row of rotated text. These
   rules of `internal/sheet` are not measured:
   - ivy counts the lines of text that wraps with the widths of Calibri
     (`TextWidth`). An empty cell takes one line of its font. A row
     without cells keeps its height. A row keeps the height of its file
     when that height is at most 2 pixels or 10 percent away from the fit.
     These rules come from 4 files of the corpus.
   - `msxls` follows DEFAULTROWHEIGHT. A DEFAULTROWHEIGHT with fUnsynced
     can take the default height of the font, as `customHeight` of `xlsx`
     does. No evidence shows when Excel fits the rows of an xlsx file
     again. The MS PGothic rows of `poi/xlsx/50299.xlsx` print lower than
     in Excel.
   - ivy finds the default height of a row on the screen, S, for a font
     and a size that `measuredRows` does not hold. It takes P from the face
     that draws the font, and S as P at 96 dots per inch, rounded up. This
     S is right for 6 of the 10 measured fonts that Windows has. It is 1 to
     3 pixels low for Courier New, MS PGothic and Century Gothic, and 1
     pixel high for Verdana. Times New Roman of 20 and 26 points is 1 to 2
     pixels low in `poi/xlsx/landscape-a4-tables.xlsx`. Arial 8 is 15
     pixels (`poi/xls/57925.xls`). Excel prints 17 of the 156 rows of set
     heights of `xlsx/testdata/row-heights-*.xlsx` 1 dot away from trunc(h
     × P / S), in both directions.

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

The maintainers keep the paragraph mark of `rtf` of round 22 and the
Markdown reference of round 22.

## Decided on 2026-12-25, after round 24

The maintainers answered the questions of round 24 on 2026-12-25. Round 25
of the review built these answers.

The maintainers also decided on 2026-12-25:

- `poi/docx/stress007.docx` keeps the line of Office Math of round 24.
- `internal/chart` keeps `Options.Style` as the sign that Office made a
  chart.
- The worst page of `idpf/epub/linear-algebra.epub` on A4 landscape, from
  32.65 to 32.78, is drift, not a worse page. Its old worst page is fixed.

## Decided on 2026-12-25

The maintainers answered the questions of round 23 on 2026-12-25. These
answers are not built yet:

1. Port `BrotliDecode` of hayro, `a7153e9f185f`, with the decoder of Brotli
   that magic is adding. Take it when magic tags that decoder (D8). Source:
   round 23 of the review and `~/.cache/ivy-ci/extra/upstream-audit.md`.
2. The maintainers will install the TeX Live packages pgf,
   `collection-latexextra` and `repstopdf` on the machine of the review.
   Item 3 of "Found by the review of LaTeX" names the items that wait for
   them. Source: round 23 of the review.

The maintainers also decided on 2026-12-25:

- The change of round 23 to `libreoffice/doc/line-numbers.doc` stays,
  because round 23 lowers its equations as Word does. The fault of the
  layout stays in item 1 of "Left by round 23 of the review".
- PICT has no reference. The review keeps only the unit tests of
  `internal/pict` (item 41 of the visual review).
- Visio keeps a line shorter than the setback under an open line end, and
  ivy hides it under a solid line end. Visio draws the page of
  `poi/vsd/44501e.vsd` as ivy does, so the maintainers accept it.
- `internal/drawingml` keeps its usWinDescent of 0.215 em until the layout
  gives it the metrics of a font (item 4 of "Left by round 23 of the
  review").
- `tika/ai/test-ai-ps.ai` keeps its blank page, because a program always
  gets at least one page.
- `Info` does not report `Config.Language`.
- The picture that PowerPoint stored for the two vList5 diagrams of
  `poi/pptx/60810.pptx` is stale: its rows have 0.75 of their height. The
  maintainers count it as a fault of the reference. The diagrams are on
  slide 22, which the file hides, so the review does not score them and
  `test/review/reference-faults.tsv` needs no row. A unit that compares
  SmartArt with the stored pictures must not follow these two.
- `gutenberg/txt/pg24264.txt` gets the note `lang=ja` in
  `test/review/corpus.tsv` (D121). With `ja`, round 23 found the worst
  page on A4 worse, from 17.63 to 22.44, and page 1 better, from 8.35 to
  2.16.

## Decided on 2026-12-30, after round 32

The maintainers answered the questions of round 32 on 2026-12-30.

1. A new decision amends D131 with the rule of Chromium: a book lays out
   at the page area rounded up to a whole pixel (720 px on Letter), and a
   line fits when it is at most 1/64 px wider. When content passes that
   width, the book lays out again at ceil(area / scale) and draws at that
   scale. A4 and A4 landscape keep their widths. A later round writes the
   decision and builds it. (round 32, c194)
2. The rounding of each piece of text to 1/64 px stays, although pages 49
   to 58 of `idpf/epub/accessible-epub-3.epub` on Letter get a little
   worse until item 1 is built. (round 32, c194)
3. The sheets keep the border widths that Excel prints: 0.96, 1.92 and
   2.88 points. (round 32, c191)
4. A docx without `styles.xml` keeps the rule of Word 2024, Aptos 12 pt
   with 8 pt after each paragraph. `poi/docx/deep-table-cell.docx` has a
   reference fault for LibreOffice. (round 32, c190)
5. okage gets an option that turns the cramped styles of TeX off, and
   `internal/formula` uses it for the equations of Office, MathML and
   OpenDocument. LaTeX keeps them. Then okage gets a tag, and ivy
   requires it. A maintainer approves each push. (round 32, c195)
6. A unit saves the probes of the wrap polygons in compatibility mode 14,
   and as doc and rtf, in Word on the VM, and follows the result for
   `docx`, `msdoc` and `rtf`. (round 32, c189)
7. A unit measures the insets of the text of each SmartArt layout in
   PowerPoint on the VM, such as venn2, and gives each layout its own
   default. (round 32, c192)

## Decided on 2026-12-28, after round 31

The maintainers answered the questions of round 31 on 2026-12-28. Round
32 built items 4 and 5. These answers stay.

1. The baseline of a line of exact height stays at 80% of the line
   height in `docx`, `msdoc` and `rtf`, as Word draws it. (round 31,
   c183)
2. D131 holds for every paper: a book takes the whole pixels of its area
   and 1 px, also on A4, until a unit finds the justify width of calibre
   on each paper. Round 32 measured it, see item 5 of "Left by round 32".
   (round 31, c187)
3. A `pdf` page keeps the scale of each size that `PixelSize` gave, so
   that `RenderImage` does not stretch it. D130 gets no second method.
   (round 31, c188)
4. `-ivy-break-borders` needs no decision of its own. It follows Excel
   inside D53, as item 35 of the README of `internal/layout`. (round 31,
   c184)

## Decided on 2026-12-28, after round 30

The maintainers answered the questions of round 30 on 2026-12-28. Round
31 built the answers, with D131 and a note in D130. This is left.

1. The shrink of the spaces of a justified line for `fDntBlnSbDbWid`
   stays, for Word 95 files only. Measure more Word 95 files when the
   corpus has them. (round 30, c176)

## Decided on 2026-12-26, after round 27

The maintainers answered the questions of round 27 on 2026-12-26:

1. The PostScript interpreter runs a program again at each new resolution
   when the program reads the device, at most 3 more times for each
   document. The maintainers accepted that cost. It is built.
2. A ROP2 stroke of a metafile with a styled pen and an opaque background
   leaves its gaps open, as GDI+ plays it. GDI+ is the reference. It is
   built.
3. `djvu` gives a scaled page the size that ddjvu gives it, and then the
   reduction of ddjvu by a whole number with bilinear scaling. Round 28
   built both, but `ivy.RenderImage` still makes the page 1 or 2 pixels
   larger than ddjvu, so the scaling of ddjvu runs only when the sizes
   match. Round 30 gave djvu the size of ddjvu through D130. Source:
   round 27, c160.
4. Round 28 exported `poi/pptx/stress022.pptx` again from PowerPoint 2024
   and made it the reference of the review. It is built.
5. PowerPoint stretches every gradient over the box of the filled paths.
   Round 28 measured it and built it.
6. A maintainer looks at Visio on the VM, which hangs in
   `Documents.OpenEx`. The Visio items wait until a maintainer says that
   it works. Source: round 27, c158.

## Decided on 2026-12-26

The maintainers answered the questions of round 26 on 2026-12-26. Round 27
built the answers: D127 in the book style and the layout, the resolution of
the rendering in the PostScript interpreter, and the line numbers of the
frames of `odf`.

The maintainers installed djvulibre and libgxps on arch-qdbp on
2026-12-26, so the oracles of the test module run there.

## Left by round 32 of the review

Round 32 of the review, on 2026-12-29, built the items of round 31 in
seven lanes, and moved ivy to okage v0.28.2. The items name the documents
that show them.

1. The layout:
   - The rule of Word 2013 for wrap polygons (the keyword `line` of
     `-ivy-wrap-shape`) depends on the compatibility mode. The only proof
     is `libreoffice/docx/tdf97090.docx`, which is in mode 14. Save the
     probes `sa-t-*` and `ra-t-00` of `~/.cache/ivy-ci/r31-c183/vm/` in
     mode 14, and as doc and rtf, to confirm it. `msdoc` and `rtf` keep
     the old rule. (round 32, c189)
   - The rule of `-ivy-page-overflow: baseline` comes from the frames of
     one file, `poi/pub/sample-newsletter.pub`. A frame with a line in a
     large font would show whether Publisher measures the baseline or the
     bottom of the text. (round 32, c193)
2. Word and RTF:
   - `docx`: in `libreoffice/docx/textframe-gradient.docx`, the layout
     draws the absolute text box "foo" over the float "bar", which has
     `position: relative`. Word draws "bar" on top, because its VML
     z-index is higher. (round 32, c190)
   - `msdoc`: Word draws the bottom border of a cell in its bottom padding
     when the cell below has no top border (probes `ob-*` of
     `~/.cache/ivy-ci/r32-c190/vm/`). `docx` and `rtf` do this, and
     `msdoc` does not. (round 32, c190)
   - `rtf`: with `\htmautsp`, a place from the paragraph starts below the
     spacing after of the paragraph before, as in `docx` (probes `pa-*`).
     (round 32, c190)
   - `docx`: on page 2 of `form-footnotes.docx`, the row that moves to the
     new page has a top border of 2.25 pt in Word, the top border of its
     `w:tblPrEx`. ivy draws the inside border of 0.75 pt. A fix needs a
     choice of the layout at a page break. (rounds 30 and 32, c176 and
     c190)
3. The sheets:
   - When the bottom border of the print titles and the top border of the
     first row of a later page have the same width, Excel and LibreOffice
     print the border of the row. ivy keeps the border of the titles
     (sheet `tie` of `~/.cache/ivy-ci/r32-c191/vm/out2`). (round 32, c191)
   - Excel and LibreOffice print both lines under the print titles, so a
     thin top border of a row shows inside a thick border of the titles
     (sheet `thick-thin`). ivy draws only the wider line. (round 32, c191)
   - `odf`: LibreOffice prints the borders of `landscape-a4-table.ods` and
     `landscape-letter-form.ods` at 75 to 82 % of their width, so 1.25 pt
     prints as 0.94 pt. (round 32, c191)
4. PowerPoint and the drawings:
   - `poi/pptx/stress022.pptx`: PowerPoint justifies Arabic with kashida
     (page 25). The rows of process4 on page 28 are too short. PowerPoint
     does not move a child of a composite by `custLinFactNeighborX` (pages
     6 and 8). (rounds 31 and 32, c185 and c192)
   - In ivy's PDF, the WordArt of page 1 of `tdf114848` is plain text
     without its gradient. (round 31, c185)
   - PowerPoint draws an empty box for the Wingdings bullet U+272D of a
     paragraph of Verdana runs, the fourth bullet of
     `poi/pptx/pptx2svg.pptx`. ivy draws the mailbox. (rounds 29 to 32)
   - `pub`: `FlowHTML` gives no font database to its text bodies, so a
     symbol bullet of Publisher draws the round bullet. (round 32, c192)
5. The corpus hash of round 32 found pages that got worse and that no
   unit named: pages 2 and 3 of `libreoffice/docx/floattable-negative-height.docx`
   (2.16 to 2.75 and 2.89 to 3.52), pages 2 and 3 of `poi/xls/56563b.xls`
   (4.45 to 4.99), page 1 of
   `libreoffice/docx/redline-image-anchored.docx` (8.79 to 9.14), page 4 of
   `poi/xlsx/45540-classic-header.xlsx` (3.43 to 3.67) and page 1 of
   `libreoffice/rtf/tdf116358.rtf` (0.06 to 0.29). Find which change of
   round 32 causes each. The scores are in `~/.cache/ivy-ci/r32/rev-base`
   and `rev-merged`. (round 32, the lead)
6. The ebooks: calibre 9.19 lays out a book at the page area rounded up
   (720 px on Letter, 698 px on A4, 1026 px on A4 landscape), and a line
   fits when it is at most 1/64 px wider. When any content passes that
   width, Chromium lays the book out again at ceil(area / scale), which is
   721 px on Letter, and draws it smaller. With D131, ivy always takes 721
   px on Letter, so `idpf/epub/accessible-epub-3.epub` on Letter differs
   from calibre on 31 pages, against 11 pages at 720 px. Also,
   `calibreMarginRight` rounds half a dot down, and calibre rounds it up.
   The probes are in `~/.cache/ivy-ci/r32-c194/probe`. (round 32, c194)
7. Chromium rounds up each justified piece of text, so a justified line
   with spans ends past the width, up to 721.17 px on Letter. Rounding
   `box.Width + extraSpace` up in `addWordSpacingFixed` made the probe
   worse. (round 32, c194)
8. The metafiles: GDI+ draws a small miter or bevel piece, with a notch on
   the inner side, where a flat dash ends on a corner. It depends on the
   rounding of GDI+ (row L-end of `~/.cache/ivy-ci/r31-c186/vm/out1` and
   row L-end-user of `out2`). ivy draws no piece. (rounds 30 and 31, c179
   and c186)
9. LaTeX and the formulas:
   - On page 1 of `latex2e/tex/testmath.tex`, the lines above the display
     `\prod^n_{j=1}` are 1 or 2 pixels higher than in pdfLaTeX, because a
     part of the page is shorter. The document has 39 pages, and pdfLaTeX
     has 41. (rounds 28 to 32, c195)
   - With the cramped styles of okage D129, the superscript of a numerator
     in Office Math, as in `aspose/docx/office-math.docx`, is lower than
     in Word. (round 32, c195)
   - texmath takes the heights of the MATH font, and pdfLaTeX the heights
     of the TFM files: the minus of cmsy10 is 0.83 pt deep in its TFM, so
     `\sqrt{b^2-4ac}` takes a larger radical in pdfLaTeX. (round 32, okage
     D129)

## Left by round 27 of the review

Round 27 of the review, on 2026-12-26, worked on seven lanes on the machine
arch-qdbp, with Word, Excel, PowerPoint and Visio on the Windows VM. The
items name the documents that show them.

1. The layout:
   - A float with `-ivy-line-numbers: own` that breaks over two pages
     counts from its first number again on the second page. (round 27,
     c155)
   - No test covers the leaders of `layout_leader.go` in lines from right
     to left. (round 27, c154)
   - `gutenberg/epub/pg24264-images-3.epub` on Letter: pages 4 to 35 are
     one line off from calibre, because of the fallback font of the
     header. Round 28 fixed the
     drift before page 352. (round 27, c159, and round 28, c166)
   - `idpf/epub/jlreq-in-japanese.epub` gives 463, 443 and 583 pages, where
     calibre gives 440, 418 and 536. (round 27, c159)
2. Word, RTF, Word 97 and OpenDocument text:
   - `docx`: Word draws "12.5%" in a run with `w:rtl` as "%12.5", which
     UAX #9 does not give. (round 27, c154)
   - `msdoc`: Word keeps the paragraph "Rapidement, vous allez avoir une
     liste" of `poi/doc/bug51890.doc` whole on page 1. Before round 27 ivy
     put three of its lines on page 2, and since the split cells of `msdoc`
     draw their borders on both pages, ivy puts all four there. Page 2 went
     from 12.53 to 12.96, and pages 1 and 3 got better. Page 3 of
     `libreoffice/doc/floattable-then-table.doc` went from 4.83 to 4.98 for
     the same reason. (round 27, c154)
3. The sheets and their charts:
   - Draw a row of optimal height of `odf` whose cells wrap at the height
     that LibreOffice fits. ivy keeps the height of the file. (round 27,
     c156)
   - Fit a row of optimal height of `odf` with runs of more than one size.
     Rows 11 and 13 of `libreoffice/ods/rich-text-cells.ods` give 19.67 pt
     in ivy and 18.66 pt in LibreOffice. (round 27, c156)
   - Page 1 of `libreoffice/ods/landscape-a4-table.ods` went from 5.82 to
     6.24, although its rows now have the heights of LibreOffice. The table
     ends 1 px lower than in LibreOffice. (round 27, c156)
   - A hairline border of 0.06 pt: LibreOffice draws 0.1 pt and ivy 0.5 pt.
     The references disagree. (round 27, c156)
   - The charts of pages 3, 4, 7 and 8 of `libreoffice/ods/many-charts.ods`
     score 5 to 6.6 (`internal/chart`). (round 27, c156)
   - Excel draws the BIFF5 chart colors 222222 as 424242 and 666666 as
     808080, which the rule of the nearest color of the palette does not
     give (`msxls`). (round 27, c156)
4. PowerPoint:
   - A justified first line from right to left with a bullet keeps the gap
     of its trailing spaces in PowerPoint, but not in ivy. (round 27, c157)
   - With `algn="l"` from right to left, PowerPoint keeps the bullet at its
     indent, and ivy puts it next to the text. (round 27, c157)
   - With `marL="0"` and `indent="0"`, ivy adds a space after the bullet
     and wraps the line earlier than PowerPoint. (round 27, c157)
   - A long word that does not break leaves the bullet alone on its line in
     ivy. (round 27, c157)

## Left by round 26 of the review

Round 26 of the review, on 2026-12-26, worked on seven lanes on the machine
arch-qdbp. No unit used an Office program, so the items that need Word,
Excel or Visio wait for the Windows VM. The items name the documents that
show them.

1. The layout:
   - ivy does not turn the text of a text box or a frame. With
     `wps:bodyPr vert="vert"` and `a:spAutoFit`, Word keeps the height of
     the box and fits its width to the turned text (`tdf124754.docx`,
     `tdf127825.docx`). The VML box of `tbrl-frame-vml.docx` with
     `layout-flow:vertical` has a fixed size. The layout needs
     `-ivy-text-turn` on a block of a definite height. (round 26, c147)
   - A turned cell gives an automatic table layout the widths of its text
     before the turn, not after it (`tableCellMinMaxContentWidth`). (round
     26, c147)
   - `style:direction="ttb"` on a cell of `odf`, which stacks the letters,
     is not built. (round 26, c147)
   - Measure in Word whether the text of a turned cell breaks across pages,
     and whether a row of exact height limits the line of a turned cell.
     (round 26, c147)
   - A line that holds only inline objects needs no descent, as in
     LibreOffice. `odf` cannot know where the lines break. The caption
     "Figure 2" of `libreoffice/odt/tdf146272.odt` needs this rule (item 9
     of the visual review). (round 26, c148)
   - A frame of `odf` in a table cell or in a frame, with
     `style:horizontal-rel` set to an area of the page, takes its place
     across from the page and down from its line. This needs a keyword of
     the layout (item 26 of the visual review). (round 26, c148)
   - With `-ivy-line-normal: browser`, justify CJK text between its
     characters, as Chromium does in `minihelp.zh.fb2`, `minihelp.ja.fb2`
     and `pg24264-images-3.epub`. (round 26, c152)
2. Word and RTF:
   - `docx` gives joined paragraphs no list numbers of their own. When a
     joined paragraph has another style, its runs take the style of the
     paragraph that Word shows. (round 26, c148)
3. The sheets and their charts:
   - Excel prints the gridlines of page 22 of
     `poi/xls/conditional-formatting-samples.xls` as black lines, with a
     frame around the printed range. ivy draws #cccccc and no frame
     (`internal/sheet`). (round 26, c149)
   - A merged cell that spans two pages and holds a picture, such as row 6
     of the sheet "Home" of `poi/xlsx/conditional-formatting-samples.xlsx`,
     prints its text on the first page only (`internal/sheet`). (round 26,
     c149)
   - The plot area of a BIFF8 chart with the records of Excel 2007, such
     as `poi/xls/simple-scatter-chart.xls`, is about 8 points taller in ivy
     than in Excel (`msxls`, `internal/chart`). (round 26, c149)
4. OpenDocument presentations and drawings:
   - The gradient of a table cell of Impress goes the other way from the
     gradient of a shape with the same angle (`table-cell-fill.odp`). One
     sample cannot tell a mirrored angle from an angle plus 180 degrees.
     (round 26, c150)
   - LibreOffice draws text with an automatic color in white over a dark
     picture. The footer of `slide-tile-background.odp` is white there,
     and ivy draws it black. (round 26, c150)
   - The date field of `slide-tile-background.odp` is left out. (round 26,
     c150)
   - The smiley of `preset-shapes.odp` has the modifier 14510, and its
     equations give a frown. LibreOffice draws a smile. (round 26, c150)
   - LibreOffice shades the octagon and diamond bevels of
     `preset-shapes.odp`, of the types `col-60da8460` and `col-502ad400`.
     ivy does not match on these names. (round 26, c150)
5. Visio:
   - Visio draws the connectors 115, 123 and 131 of `poi/vsdx/60489.vsdx`
     in black, and ivy draws them in blue. Measure in Visio which cell
     gives the color. The black connectors lack the `ShapeRouteStyle` 16
     and the `ConLineRouteExt` 1 of the blue ones. On 2026-12-26 Visio on
     the VM hung in `Documents.OpenEx`, and round 27 did not measure it.
     The formulas of the theme that round 24 inferred (the monotone
     variant, TINT and SHADE) wait for the same fix. (round 26, c151, and
     round 27, c158)
   - `poi/vsd/v5-connection-types.vsd` is a Visio 5 file, so it shows
     only its thumbnail, which has no text. It is the worst vsd page, at
     4.46. On 2026-12-26 the maintainers kept the thumbnail (D94). (round
     26, c151)
6. The ebooks:
   - With `lang=ja`, a character of `gutenberg/txt/pg24264.txt` that MS
     Gothic does not draw takes Yu Gothic, which is higher. calibre takes
     Microsoft YaHei, and its lines are 28px apart. ivy gives 28 to 34px.
     (round 26, c152)
7. PostScript and XPS:
   - MuPDF draws the VisualBrush path of `microsoft/xps/mb02.xps` as ivy
     does, and WPF draws nothing. If the cause in WPF can be shown, add a
     row to `test/review/reference-faults.tsv`. (round 26, c153)

## Left by round 25 of the review

Round 25 of the review, on 2026-12-25, worked on seven lanes. The Windows
VM `ivy-win11` ran beside the VMs `kmsd` and `kmsd-win11`. The items name
the documents that show them.

1. The layout and the fonts:
   - `msdoc` (the settings of fAutoHyphen) and `rtf` (`\hyphconsec` and
     `\hyphcaps`) can set `-ivy-hyphenate-limit-lines` and
     `-ivy-hyphenate-caps`, as `docx` does. Point 2 of D112 allows it.
     (round 25, c140)
   - With `wp:wrapTopAndBottom`, or with effects at the top of a square
     wrap, Word moves the lines above the anchor paragraph that `distT`
     and the effects cover. The layout keeps these lines in place.
     (round 25, c141)
   - An absolutely placed box with `translateY` near the bottom of the
     page loses the lines past the end of the page. The wm cell of
     `poi/xls/landscape-a4-drawing.xls` shows one line, and Excel shows
     two (`internal/layout`). (round 25, c142)
2. Word, RTF and Word 97:
   - On page 1 of `libreoffice/docx/mixed-orientation.docx`, Word wraps
     the text beside the ellipse, and ivy does not. (round 25, c141)
   - Word draws the picture of `libreoffice/docx/tdf97090.docx` lighter
     than ivy. No effect in the XML explains it. (round 25, c141)
   - Word gives the thin line and the gap of a thinThickSmallGap border
     0.72 points each, and ivy gives them 0.75 points. (round 25, c141)
   - Word draws the VML boxes of `libreoffice/docx/tdf123622.docx` 0.4
     points lower than ivy. Probe whether Word rounds the top margin to
     whole pixels. (round 25, c141)
   - Probe whether Word ignores `wp:effectExtent` for every drawing that
     is not a picture. Only `libreoffice/docx/tdf147485-forcepoint.docx`
     shows it. (round 25, c141)
3. The sheets:
   - The LibreOffice of the review draws the Arabic fields of
     `datasets/csv/country-codes.csv` narrower than DejaVu Sans, but it
     makes the columns as wide as DejaVu Sans does. (round 25, c142)
4. The charts:
   - Word bends the leader line of a pie at the line of the label that is
     nearest to the pie, not at the middle of the label. Word also draws
     a short line to "Reporting Compliance" on page 2 of
     `libreoffice/docx/pie-chart-data-labels.docx`, and ivy draws none.
     (round 25, c143)
   - ivy places the manual label of `libreoffice/docx/tdf138018.docx` far
     from the place that Word gives it. (round 25, c143)
   - Excel did not open the files of the probe with a waterfall chart of
     Office 2016, so the room of a waterfall chart in Excel is not
     measured. (round 25, c143)
   - Measure in PowerPoint whether the gap of 3.5 points between an axis
     and its labels also holds for the other charts of Office 2016: the
     histogram, the Pareto chart and the box and whisker chart. Only the
     waterfall chart has the gap now. (round 25, c143)
5. The art borders and the metafiles:
   - Some art borders do not follow the rule of the recoloring. southwest
     keeps the color c1c1c1, and quadrants maps 878700 to ff8700. The
     anti-aliased pixels differ too (`internal/artborder`). (round 25,
     c144)
   - Probe in Word whether an art border of a .doc file with the color
     auto differs from an art border with the color black. (round 25,
     c144)
   - Probe in Word whether Word clips or squeezes an art border picture
     that is longer than its side. (round 25, c144)
6. The review:
   - The colors of code of `test/review/highlight.go` need work on the
     grammars of transit, another repository. The maintainers file it.
     Shiki colors these tokens, and transit does not tell them apart. In
     SQL, Shiki colors the names of tables and columns as types, and the
     functions of the user as functions. In Go, it colors the name of a
     package, the path of an import, the parameters and the receivers. In
     bash, it colors the operators `=` and `||`, and the targets of a
     redirect as strings. It also colors the escape `%d` and `->` of C,
     the namespace `std` and `<<` of C++, and `implements`, the type
     annotations and the built-in types of TypeScript. (round 25, c145)
7. The review counted the faults of the 282 documents under 3 of rounds 10
   to 24. These are the most common faults after the name of a sheet,
   which item 67 of the visual review holds:
   - The charts: the plot area, the scale of an axis, the wrap of the
     labels and the legend. tdf134659, tdf136061, tdf129095, tdf75659,
     chart.docx, xaxis-labelbreak.docx, tdf40260.odt, tdf125334.odt,
     charttable.odt, tdf136816.odt, 49096.xls and simple-scatter-chart.xls
     show it. (round 25, c145)
   - ivy places or splits floating tables in the wrong place. The
     floattable-compat14 files -body, -header, -rowsplit, -move-master,
     -widow, -overlap, -vertoffset and -multi-col, float-t-loop2.docx and
     float-f-late.doc show it. (round 25, c145)
   - ivy anchors or aligns text boxes and shapes in the wrong place.
     tdf131922, tdf131775, anchor-id, wps-char-color, fdo74401, n758883,
     tdf168777, tdf115094 and tdf173671-textline-top.doc show it. (round
     25, c145)
   - The fields and the content controls differ from Word. tdf124986,
     customxml-two-data-stores, tdf151548.doc, tdf150166, tdf81507,
     sdt-header, landscape-a4-table, tdf141964-num-id0.rtf and
     datetime.ppt show it. (round 25, c145)
   - The separators and the places of footnotes and endnotes differ.
     inline-endnote-and-section.odt, endnote-cont-separator,
     test-footnote, inline-endnote-and-footnote.doc, tdf54465.odt and
     tdf130817.rtf show it. (round 25, c145)
   - ivy does not draw some VML, WordArt, shapes and images. fdo43641,
     fdo78300, sorted-objs-insert, tdf135653, tdf95707.rtf
     and math-mso2007.rtf show it. (round 25, c145)
   - Thin borders are too light, and some border styles are missing.
     table-extrusion1.odt, table-extrusion2.odt, bug45269.doc,
     tdf106390.odt, border-types.odt and the double borders of
     cell-borders.xls show it. (round 25, c145)
   - The numbers of lists differ. The list text of cp950 is garbled in
     cp950listleveltext2.rtf and cp950-list-levels.rtf. tdf104239,
     number-portion-format.odt, tdf77747.ppt, spellout-numbering.odt and
     starbats-bullet show it too. (round 25, c145)
8. PDF, PostScript and LaTeX:
   - A link underline of 0.67 pixel in `pdfjs/pdf/bug1978317.pdf` is
     lighter than in MuPDF (`internal/hayro/render`). Its worst page went
     from 0.82 to 1.21. (round 25, c146)
   - `latex/internal/engine` puts an [h] float at the top of a page as a
     top float. pdfLaTeX sets it about 12 points lower than an [H] float,
     and the engine sets it about 3 points lower. (round 25, c146)

## Left by round 24 of the review

Round 24 of the review, on 2026-12-25, worked on seven lanes. The Windows
VM `ivy-win11` ran beside the VMs `kmsd` and `kmsd-win11`. The items name
the documents that show them.

1. The layout and the fonts:
   - A display formula of MathML that is taller than the space left on a
     page moves whole to the next page. Chrome breaks an `mtable` between
     its rows. Page 41 of `idpf/epub/linear-algebra.epub` on Letter is half
     blank (`internal/layout`).
   - The tables of MathML are about 0.92 as wide as in calibre, because
     STIX Two Math is narrower than the TeX font of MathJax
     (`internal/formula`).
   - Find what makes calibre widen a book of lines of one piece.
     `fbreaderj/fb2/testfb2book.fb2` lays out at 721 pixels in calibre, but no
     justified line passes 720 pixels under the rounding of Chromium.
     `gutenberg/mobi/pg11-images-kf8.mobi` on A4 widens files in ivy that
     calibre does not widen. The sum of the advances of Chromium in floats
     of 32 bits is one possible cause. The note of 2026-12-25 on D113
     gives the scores of the trial, and
     `~/.cache/ivy-ci/r24-c138/item15-chromium-rule.patch` holds its code.
2. Word, RTF and Word 97:
   - The display equations of Office Math differ from those of Word,
     because ivy draws STIX Two Math and Word draws Cambria Math. Tall
     displays are 3.0 to 3.5 points short, the subscripts are 0.32 points
     too deep, and the top of the matrix of `poi/docx/stress007.docx` is
     2.35 points too tall.
   - Word draws the East Asian text of Arial Unicode MS with the line of
     Yu Gothic, 20.04 points, or of MS Gothic for charset 128, 15.60
     points. ivy gives 13.9 points. No document of the corpus shows it.
     The probes are in `~/.cache/ivy-ci/r24-c134/vm/out1/`.
   - Malgun Gothic at 10.5 points needs 18.18 points. On a grid of 18
     points, Word gives it 2 lines, and the rule of 1% of `snapLine` keeps
     1 line.
   - In mode 15, Word moves the second row of the probe
     `c134-ft-t-08-x0-15` to page 2. ivy keeps the row on page 1, below the
     margin. The probes are in `~/.cache/ivy-ci/r24-c134/`.
3. The sheets:
   - Excel draws a centered text that spills to the right when the cell to
     its left holds a value, and the print range grows to the end of the
     text. ivy clips the text at the cell. The probe is
     `~/.cache/ivy-ci/r24-c135/vm/files/c135-spill.xlsx`.
   - Excel draws Arial Unicode MS with charset 128 as MS PGothic for
     family 2 and as MS Gothic for family 3. Its East Asian fallback for
     Arial Unicode MS is MS Gothic, where ivy uses Yu Gothic
     (`internal/font`).
   - The height of a wrapped row matches Excel, but ivy can draw on one
     line a text that Excel breaks. Excel breaks at a GDI width of 132
     pixels in a column of 140 pixels, as "aaaaaaaaaaaaaaaaaa i" of the
     probe `c135-wrapw-cal.xlsx` shows. Round 25 of the review found that
     the room depends on the font and the size. Calibri 11 and Arial 10
     wrap at 64, 132 and 267 pixels in columns of 70, 140 and 280 pixels,
     and Calibri 20 wraps at 128 pixels in a column of 140 pixels. The
     estimate of the rows (136 of 140 pixels) and the layout (about 134.7
     pixels) also disagree (`internal/sheet`).
   - ivy draws the row numbers of the headings about 0.6 points to the
     left of those of Excel.
   - A General number at -45 degrees is 3 points to the right of where
     Excel prints it.
5. The metafiles and Visio:
   - Visio still fails to export the picture of
     `poi/vsd/visio-with-embedded.vsd` on the VM.
6. LaTeX:
   - Turn the pages of the environment landscape of pdflscape. Upstream
     writes /Rotate (93132cd), and the pages of ivy have no rotation.
   - Find why `latex2e/tex/testmath.tex` breaks its pages in other places
     since go-tex/engine 9f199f3. Its mean severity went from 115.0 to
     117.4. The likely commits are 7c573d7, 3f432ec, 70f60f2 and de2abf2.
7. These documents got worse in round 24:
   - `poi/docx/stress007.docx`, from 3.24 to 4.33. Before the change, two
     errors canceled: its text lines were 1.5 to 1.9 points too high, and
     its matrix line was 2.4 points too tall. The text lines are now
     within 0.4 points of Word (item 2). The maintainers keep the change.
     With the fonts of ivy alone, as `test/cmd/perf` draws it, it now gives
     2 pages where Word gives 1.
   - `libreoffice/docx/floattable-negative-height.docx`, from 2.00 to
     2.13, `floattable-anchor-next-page.docx`, from 0.91 to 0.96, and
     `tdf159032.docx`, from 0.79 to 0.81. No cause is recorded.
   - `libreoffice/docx/tdf137154.docx`, from 0.68 to 0.77. Its pie and its
     labels match Word within one pixel.

## Left by round 23 of the review

Round 23 of the review, on 2026-12-24 and 2026-12-25, worked on seven
lanes and two extra units: the crash fixes, and the ports of hayro and
moxcms. The Windows VM `ivy-win11` ran beside the VMs `kmsd` and
`kmsd-win11`. The items name the documents that show them.

1. The layout and the fonts:
   - Word does not round the height of a line to whole twips. On the VM,
     Tahoma 13 gives 15.690 points in Word, against 15.691 without a
     rounding. The rule of round 22, Tahoma 12 at 14.5 points, is wrong.
     On the files of the VM, the line steps of ivy are within about 0.12
     points of Word.
   - A picture that is lowered in a line of `-ivy-line-multiple` 1.5 does
     not make the line deeper, as it does in Word
     (`libreoffice/doc/line-numbers.doc`).
   - The layout measures a float block before the margin that collapses
     with it (`libreoffice/rtf/tdf153613-anchored-after-pg-break5.rtf`,
     item 55 of the visual review).
   - A Han character that MS Gothic does not have falls back to a taller
     font, which makes its line taller.
   - `gutenberg/epub/pg11-images-3.epub` fits one more word in a justified
     line than calibre on Letter.
   - The sheets show light seams of 1 pixel between cells with a fill.
2. Word, RTF, Word 97 and OpenDocument text:
   - The ruby lines of `libreoffice/docx/tdf49073.docx` in Yu Gothic are not
     as in Word.
   - `rtf`: the line grid of the files `libreoffice/rtf/cjklist*.rtf`,
     whose marker font is missing. The VM has no PMingLiU (D120).
   - `docx`: Word draws the paragraph borders of a frame of `w:framePr`
     about 2 points outside the width of the frame, and ivy does not
     (`repo/docx/float-f-late.docx`).
   - `msdoc`: after a nested table, the empty paragraph at the end of a
     cell takes almost no height in Word. ivy gives each such row 13 to 28
     points more (`poi/doc/bug51890.doc`). The pages of Word from the VM are
     in `~/.cache/ivy-ci/r23-c125/vm/out1/`.
3. The sheets:
   - The pivot tables: the subheadings of the columns, the classic outline
     of `xls`, and the indents of the compact form.
   - The visual order of text from right to left in the reading orders 1
     and 2 of a cell.
   - ivy prints the name of a sheet as its header where Excel prints no
     header (D106, item 67 of the visual review).
   - `csv` does not take `Config.Language` (D121), because
     `internal/sheet` has no hook for a style.
4. PowerPoint, SmartArt and the charts:
   - custLinFactNeighborX and Y (item 64) need a sample that PowerPoint
     makes on the VM. `SmartArtLayouts` of PowerPoint is empty when a
     script runs through `test/cmd/review/vm/windows/run-as-user.ps1`, so
     round 23 made none.
   - SmartArt: the text desTx of the layout hList1, and the algorithms
     hierRoot and hierChild of the layout orgChart1.
   - Office draws the square of an entry of a legend 0.525 em wide.
     `legend` of `internal/chart/draw.go` makes the symbol 0.6 em wide.
   - `internal/drawingml` takes usWinDescent as a constant of 0.215 em
     (`winDescent` of `internal/drawingml/text_html.go`). It must read
     usWinDescent of the font when the layout gives the metrics of a font.
     On 2026-12-25 the maintainers kept the constant until then.
5. Visio, Publisher and the pictures:
   - Publisher lets the last line of a frame pass the bottom by 2.5 to 5
     points in TB94 of `poi/pub/sample-newsletter.pub` (item 5 of "Left by
     round 22 of the review"). The data is in
     `~/.cache/ivy-ci/r23-c128/vm/out-2/pubfit/`.
   - `vsdx`: the place of PatternFlags in a binary `.vsd` file is not
     known, so no custom line end of a binary file scales with its line.
6. LaTeX:
   - `\marginparpush`, and the notes in the left margin of a twoside
     document.
   - The engine defers a [t] float to a float page at the end of the
     document.
   - The indent after `\chapter` that a `\newpage` follows.
   - An [h] float at the top of a page merges its skip with the next one,
     16 pixels.
   - The engine sets an [H] float 1 point higher than pdfLaTeX.
   - The engine reads `\reversemarginpar` at the output routine, not at
     the note.
8. hayro and moxcms. Round 23 ported 19 fixes of hayro and 1 of moxcms,
   with the rows of `docs/upstream/hayro.tsv` and
   `docs/upstream/moxcms.tsv`. The row of `docs/upstream/upstreams.tsv`
   stays, because the port is partial. These commits of the audit,
   `~/.cache/ivy-ci/extra/upstream-audit.md`, are not ported:
   - #1934 and #1945: skip a stray `>>`, `]` or `}` in a dictionary, an
     array or a content stream.
   - #2180: the abbreviated keys of an inline image.
   - #2030 and #2031: JPEG 2000 with a buffer of the wrong size, and the
     alpha of indexed JPX images.
   - `BrotliDecode` of hayro, `a7153e9f185f`. It needs a decoder of
     Brotli in Go, and magic is adding one. ivy ports it when magic tags
     that decoder (D8). Item 5 of "Decided on 2026-12-25" holds the work.
   - All the fixes of the rendering in the audit: fonts, Type 3 glyphs,
     text, patterns and shadings, paths, optional content, functions,
     images, JPEG 2000, JBIG2 and PostScript.
9. These documents got worse in round 23:
    - `libreoffice/doc/line-numbers.doc`, from 2.47 to 10.19. Round 23
      lowers its equations as Word does, and the layout does not make their
      lines deeper (item 1). The maintainers keep the change.
    - `libreoffice/docx/floattable-nested-rowspan.docx`, from 7.55 to 8.57.
      Its only reference is LibreOffice.
    - `libreoffice/rtf/forcepoint75-1.rtf`, a file of a fuzzer, from 39.96
      to 52.39. It now gives 6 pages, as LibreOffice does.
    - `poi/pptx/stress022.pptx`, whose worst page, page 25, went from 27.75
      to 40.42, with `-ivy-line-baseline`. Its only reference is
      LibreOffice. The property made 41 documents better, such as
      `poi/ppt/npe.ppt`, which went from 12.84 to 6.85, and 5 worse.
    - `libreoffice/docx/tdf121663.docx`, from 2.43 to 2.88, and
      `poi/docx/sample.docx`, from 1.13 to 1.49, through the line ratio
      with 2 decimals (item 2).
    - The 9 files `libreoffice/rtf/cjklist*.rtf`, by about 0.24 each,
      because the VM has no PMingLiU (D120, item 2).
    - `libreoffice/docx/tdf49073.docx`, by about 0.24, through its ruby
      lines in Yu Gothic (item 2).
    - `poi/doc/bug47742.doc`, from 1.28 to 1.38. No cause is recorded.

## Left by round 22 of the review

Round 22 of the review, on 2026-12-24, worked on the same seven areas as
round 21. The Windows VM did not start in this round, so no unit measured
Office. Each item names its source document.

1. The layout and the fonts:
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
     Fontconfig. Then `fb2` can drop the language. calibre gives a text
     file no language, so it takes MS Gothic for
     `gutenberg/txt/pg24264.txt`, where ivy takes YaHei.
   - `all: inherit` in `blockquote.calibre22` indents 2 em in Chrome and 1
     em in ivy.
   - "grouping" wraps in Chrome on Letter in `accessible-epub-3` (a book
     area of 720.98 pixels).
2. Word, RTF, Word 97 and OpenDocument text:
   - `odf`: a frame with `style:vertical-rel="char"` is 7.5 points low
     (`page-remove-fly-table.odt`, which went from 3.13 to 3.71 when its
     text became exact).
   - `docx` and `msdoc`: the text of the frames of `float-f-late` and
     `float-f-bottom` is 2.1 and 2.6 points off. Round 23 wrapped the text
     of `msdoc` around the box of a text box without the bleed of its line,
     as Word does, and `repo/doc/float-f-late.doc` went from 2.97 to 2.58.
     Item 2 of "Left by round 23 of the review" names the borders of the
     frame of `docx`.
   - The layout: with `tblOverlap`, Word never puts a second table beside
     the first (x=306).
3. The sheets:
   - On the page from right to left of `libreoffice/xlsx/tdf66668.xlsx`, the
     lines of the white rectangles are in other places than in Excel. ivy
     prints 2 pages of rows for each band, where LibreOffice prints 1.
4. PowerPoint and the charts:
   - The width of a horizontal title of a value axis, 0.155 of the chart,
     comes from 2 files only. A title of more than one paragraph is joined
     into one line.
5. Visio, Publisher and the metafiles:
   - The last line of a frame of Publisher can pass the bottom inset by
     about 1 point (TB94 and TB95 of `sample-newsletter.pub`). The rule is
     not known. Adding the inset to the height made it worse.
6. The fixed pages and LaTeX:
   - `repo/eps/tiff8-preview.eps` is 22 by 11 pixels where Ghostscript
     gives 21 by 11 (5.95), from the rounding of its size. Round 23 kept
     the rounding up of `test/review/chrome.go`, because it matches MuPDF
     on purpose.
   - xpstopng fills the VisualBrush of `microsoft/xps/mb02.xps` wrongly
     (27.48), and wpf gives 3.4. WPF draws nothing for the VisualBrush path
     at the bottom right of the page, and ivy and libgxps draw it.
   - ivy draws the scaled pages of the DjVu books 2 pixels wider than
     ddjvu.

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
     The test pages are in `~/.cache/ivy-ci/r21-c115/widen/`. In the PDF of
     calibre of `testfb2book.fb2`, an element overflows the page area by
     about 0.016 pixels. Chromium then lays out the page at 721 pixels on
     Letter and scales it by 0.74998, so the lines drift from page 39.
   - An automatic table gives its first column more than its min-content
     width, where Chrome does not (`7zip/chm/7zip.chm` on A4, pages 61 to
     70). The worst page of the book on A4 went from 19.06 to 20.47 in round
     21, because the pages now line up with Chrome up to page 64.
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
     that does not fit to the next page as a whole. ivy splits it
     (`c111-float-deep-15`).
3. PowerPoint and the charts:
   - Arabic text in the charts is put in order but not shaped.
4. Visio, Publisher and the metafiles:
   - Publisher stores the type of the wrap of a shape in block 0x04 of the
     chunk of the shape in the stream Contents, of type 0x10 and 2 bytes.
     With no block, the wrap is Square. 0x0003 and 0x3003 mean Through, and
     0x0000 and 0x3000 mean None. The bits 0x3000 are not known, and the
     corpus has no Tight or TopAndBottom. `pub` does not read the block
     yet.
   - `60677.wmf` does not change, because MS PGothic is missing (D120).
     GDI+ draws MS PGothic from its embedded bitmaps, bold only at some
     sizes. A synthetic bold made the score worse.

## Left by round 20 of the review

Round 20 of the review, on 2026-12-23, worked on the layout and the fonts,
Word, RTF, Word 97 and OpenDocument text, the sheets, PowerPoint and the
charts, Visio, Publisher and the metafiles, the ebooks and the review tool,
and the fixed pages and LaTeX.

1. The layout and the fonts:
   - `libreoffice/docx/tdf152298.docx` puts one row less on page 1 than
     Word, which keeps row 10.1 there. A cell that spans rows with vAlign
     bottom moves the footnote to the next page through
     `reportLastFootnote`. It scores 3.33, where it scored 1.73 before round
     20 made the separator of the notes as tall as in Word.
   - The Chinese text of `gutenberg/epub/pg24264-images-3.epub` scores about
     46 on each page. The reference draws it in a heavier font of the
     system than Droid Sans Fallback, and the lines drift. Its lines are 20
     pixels high in ivy and 21 in calibre. With point 1 of D113, the book
     gives 386 pages on A4, where calibre gives 421. Point 3 of D68 also
     removes the spaces of about 5 pages.
2. Word, RTF, Word 97 and OpenDocument text:
   - `docx`: a frame without `w:w` takes the width of its text. Word gives
     a frame of one empty paragraph 12 points (`tdf124423.docx`, frame 3).
   - `docx`: in Word, the lines with Office Math are about 1.5 points taller
     (`poi/docx/stress007.docx`). Measure the lines of Cambria Math on the
     VM. The rounds disagree on the size: earlier rounds gave 1 to 2 pixels
     and about 2 points.
   - `msdoc`: the width and the spacing of the horizontal rules of
     `poi/doc/bug51890.doc`.
   - `poi/docx/issue-51265-3.docx` got worse in round 20, from 2.52 to
     3.14. `multipleSpace` of `layout_inline.go` adds about 3 pixels between
     two lines of pictures of one paragraph, and Word adds nothing. Round 22
     measured about 2 pixels, in `issue-51265-3` and `tdf109137`.
3. `internal/sheet`:
   - `forum-mso-en4-134670.xlsx` got worse in round 20. Its first band of
     rows is 1 pixel lower, with fainter white lines between the rows. The
     cause is likely the change of round 20 that paints the fill of a cell
     before its borders.
4. PowerPoint and the charts:
   - `pptx`: `stress022.pptx` has only a reference from LibreOffice, which
     draws no SmartArt there. This is likely a fault of the reference, but
     there is no evidence from PowerPoint. PowerPoint gives no image and no
     PDF file of it. Its SmartArt fills follow the drawing that PowerPoint
     wrote for slide 4 of `poi/pptx/60810.pptx`.
5. Visio, Publisher and the metafiles:
   - The agent of `ivy-win11-pub` did not answer on its fourth start of
     2026-12-23. `test/cmd/review/vm/README.md` says how to recover.
   - Publisher: the top of a wrap shape is not on the line grid. Snapping
     it to the grid made pages 3 and 4 of `sample-newsletter.pub` worse,
     because the spacing of the paragraphs moves the lines off the grid.
   - Visio: the layout of the strings of formulas in the files of Visio 6
     is not known, so the decoder rejects them.
6. The review:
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
   - The text of `idpf/epub/accessible-epub-3.epub` drifts by about 10
     lines.
2. `internal/sheet`:
   - In `libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx`, Excel keeps
     rows 19 and 20 at the default 12.75 pt, so their Palatino font does
     not set their height. The change has no visible effect.
3. Visio:
   - `poi/vsd/v5-connection-types.vsd` shows only its thumbnail, which has
     no text. Its pages need a decision to read the files of Visio 5 (D94).

## Left by round 18 of the review

Round 18 of the review, on 2026-12-17, worked on the layout and the line
metrics of fonts, Word with D117, the sheets, PowerPoint, Publisher and the
charts, and the ebooks and the review tool.

1. Word, RTF and Word 97:
   - Round 18 measured on the VM that Word does not move the last
     footnotes to the next page for a chain of paragraphs that keep with
     the next one, and that LibreOffice never moves them in OpenDocument
     text. The rule that ivy builds for Word did not show in these test
     files either. The files are in `~/.cache/ivy-ci/r18-c94/vm/`.
2. PowerPoint, Publisher and the charts:
   - Publisher 98 does not read its pictures (WMF), its custom shapes, the
     rotation and the flips, the merged cells of tables and the master
     pages (D94). `poi/pub/sample98.pub`, the only Publisher 98 file of the
     corpus, has none of them, and it holds text only. This needs more
     files. Publisher cannot save a file in the version of Publisher 98,
     and Publisher on `ivy-win11-pub` does not save a file through COM.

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
2. The fonts of Word:
   - `poi/docx/stress011.docx` draws its Arabic with Noto Naskh Arabic,
     whose letters are 0.593 em wide, where Traditional Arabic gives 0.462
     em. ivy gives 33 pages, where Word gives 27. The cached reference of
     Word, of 2026-12-18, has 27 pages. Round 14 wrote 42 pages for Word,
     and the reference does not show that count. A scale for a fallback
     face of a script needs the widths in the table of D111 and a change of
     the layout. The scale of D111 does not apply to the face of a script
     fallback now, and most lines have exact heights.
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
     pt, where the limit is 505.15 pt. This waited for
     `-ivy-font-metrics: win` in `msdoc` text, which `msdoc` sets on all
     its text since 2026-12-17 (`msdoc/html.go`). Measure the line again.
2. `internal/sheet`:
   - `libreoffice/xlsx/tdf58243.xlsx` now fits at 51%, as in Excel. Round
     15 also saw one row less on page 1. That was not checked again.
3. Ebooks:
   - How calibre rounds the page height of the papers that round 15 did
     not test is not known.

## Left by round 14 of the review

Round 14 of the review, on 2026-12-14, built D112 to D114 and D116, and
fixed the turned gradients of `msppt`.

1. Hyphenation (D112):
   - Hungarian has no patterns. `hyph-hu.tex` of hyph-utf8 offers only MPL
     1.1, GPL 2.0 or LGPL 2.1 (hard rule 6). It needs patterns under
     another license.
2. Fonts (D111, D114):
   - Word likely gives a run of complex script the line of its `w:cs`
     font. No cached page showed a gain yet.
   - `boldName` of `pub/fonts.go` repeats `font.NameStyle`, and `pub` can
     call it.
3. PowerPoint:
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
     `sample-newsletter.pub`. Publisher also fills the two sides of a shape
     line by line, and ivy fills the left side, then the right side. A fix
     needs a flow of two passes or exclusions in `internal/layout`.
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
5. The fonts of D110 and D111:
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
   profile itself until then. Item 10 of D61 says that `icc` exports no
   function that finds an embedded profile. D126 replaces that item: build
   `func Embedded(data []byte) ([]byte, error)` as D126 says. Source: item
   10 of D61, D126, and round 25 of the review.
3. An image in PQ or HLG looks dark after `FromCICP`, because moxcms has no
   tone mapping. A tone mapping for iv needs a decision of the maintainers
   first. Source: item 9 of D61.

## LaTeX

From the request of the maintainers of 2026-11-20. D62 decides how ivy
reads and writes LaTeX, and phase 8 of `PLAN.md` gives its steps.

1. Write LaTeX with `latex/latexenc`, phase 8e of `PLAN.md`: the HTML of a
   document of the layout as LaTeX source. Nothing of it is built. Source: the
   maintainers and D62, 2026-11-20.
2. Draw the equations of Office Math of `pptx` (`a14:m`) and the formula
   objects of the presentations, the spreadsheets and the drawings of `odf`.
   Today `docx`, `html`, `epub` and the text documents of `odf` draw their
   equations, through `internal/formula`. Source: the build of 2026-11-25.
3. Give the equations the math font of the document when the font database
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
8. The tests of the test module and the review command give the folder
   `fonts` to the formats with `os.DirFS`, and the folder now holds `lm`,
   which `fonts.FS` leaves out (D65). Only `test/cmd/perf` hides it, so
   that its hashes stay those of `fonts.FS`. Hide it in the others too:
   `newFontFS` of `test/review/fonts.go`, `test/galley_test.go` and
   `test/cmd/gallery/main.go`. The review now gives
   Latin Modern to a TeX document through `Config.TeX` too. Round 23 did
   not hide it in `test/review/render.go` and `test/galley_test.go`,
   because hiding `lm` only from ivy makes ivy and calibre differ. Source:
   phase 8a, 2026-11-21, and round 23 of the review.
9. Report what the engine skips. In the mode that ivy uses, the engine skips
   a command or a package that it does not model, and the page loses that
   part with no error. The engine counts the skipped commands, and
   `latex/latex.go` logs the count at the level debug. Give the program the
   list of what was skipped, for example through `Describe`, and count it in
   the review. Source: the README of go-tex/engine, 2026-11-21.
10. Load the real files of the packages that the engine emulates: `geometry`,
    `tikz`, `hyperref`, `graphicx` and the font encodings. The engine has its
    own code for the common uses of each, and other uses of them are lost.
    Source: the README of go-tex/engine, 2026-11-21.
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

1. Make the engine faster on `latex2e/tex/rotex.tex` with `-tex dist`. One
   run takes about 260 seconds, and the other documents wait for it,
   because `Compile` runs one engine at a time (item 5 of "Left by phase
   8a"). With `-tex base` it takes 2 seconds. Source: the review of LaTeX,
   2026-11-21.
2. Give a slide of beamer its size, 128 by 96 millimeters, and its theme.
   ivy draws the 23 frames of `beamer/tex/beamerexample-conference-talk.tex`
   as pages of US Letter with the text of the frames only. Give a picture
   of the class standalone the size of the picture.
   `janosh/tex/multilayer-perceptron.tex` is a small framed box at the top
   of a page of US Letter (item 4 of "Left by phase 8a"). Source: the
   review of LaTeX, 2026-11-21.
3. The maintainers will install pgf, the packages of
   `collection-latexextra` and `repstopdf` in the TeX Live of the machine
   of the review (2026-12-25). Until then, the documents of beamer and of
   TikZ have no reference, because they need pgf. A document that loads
   `standalone.cls`, `csquotes.sty` or `imakeidx.sty` has no reference. A
   document with an EPS figure, such as `latex2e/tex/rotex.tex` and
   `latex2e/tex/grfguide.tex`, has no reference, because it needs
   `repstopdf`. Item 2 of this list and item 4 of "Left by phase 8a" wait
   for these references. When the packages are installed,
   run `render` with `-retry`. Source: the review of LaTeX, 2026-11-21,
   and the maintainers, 2026-12-25.
4. Keep a box of `\vbox{\hbox{X}}` as wide as its content in a centered
   paragraph. `contribute` of the engine wraps any box under a `\leftskip` of
   fil to `\hsize`. Source: the review of LaTeX, 2026-11-25.
5. Make `\upshape` and `\normalfont` change only the shape, not the series and
   the family: `\textbf{\emph{x}}` loses its bold today. Add the italic
   correction after `\textit` and `\emph`, about 0.7 to 0.8 points, as
   pdfLaTeX does. Source: the review of LaTeX, 2026-11-25.
7. Find the widths of `latex2e/tex/testmath.tex` that differ from pdfLaTeX,
   such as `\eqref`. Its page breaks follow the heights of the displays.
   Round 21 counted 38 pages where pdfLaTeX gives 41, and item 4 of "Work
   for okage" gives the cause. Source: the review of LaTeX, 2026-11-25 and
   2026-11-29.
8. Leave out the extra `\baselineskip` above the first row of an alignment
   display (gather, align) in `placeAlignmentDisplay`. A gather after a line
   is 45 pixels below it in ivy and 28 in pdfLaTeX. Let a display that is too
   wide shrink its math glue, as pdfLaTeX does. Source: the review of LaTeX,
   2026-11-25.
9. Indent a paragraph that starts with math, and give the proof of amsthm
   `\topsep` 6pt plus 6pt in place of `\medskip`. Read the spaces, the
   indent, the punctuation and the head spec of `\newtheoremstyle`. Source:
   the review of LaTeX, 2026-11-25.
10. Put a footnote after the line that holds its mark, not after its
    paragraph. It needs an insert node in the paragraph builder of the
    engine. Source: the review of LaTeX, 2026-11-25.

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
2. Draw the depth of a 3D line and area chart. They draw as their 2D form.
   Round 16 of the review drew the depth of 3D bar charts, and round 17 the
   3D pie (`internal/chart/pie3d.go`). Source: `internal/chart`.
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

## Left by the pages of Visio

The pages of Visio came on 2026-11-17 (D30).

1. `vsdx`: draw an OLE object that has no picture, and the theme effects
   other than the shadow: the bevel, the glow and the reflection. No sample
   is in the corpus.

## Left by phase 10

Phase 10 gave the pages of binary Visio and Publisher files on 2026-12-09
(D83, D94, D101). Against Visio and Publisher, the mean of vsd went from
13.4 to 1.3, and the mean of pub from 24.1 to 5.2. Both meet the goals of
the phase, under 5 for vsd and under 12 for pub. The mean of vsd leaves
out `poi/vsd/visio-with-embedded.vsd`. Visio cannot export it, and
`test/review/reference-faults.tsv` records the faults of LibreOffice, its
only reference. Two pub files stayed above 10 on 2026-12-09:
`sample-newsletter.pub` and `60685.pub`. `sample98.pub` showed only its
thumbnail then. D94 now gives it its pages.

1. `vsdx`: the IDs of the functions of a formula of a field in a binary
   file are not known, so NOW, PAGENUMBER and PAGECOUNT are not evaluated.
   The file keeps the last result, and ivy shows it.
2. `vsdx`: a field does not format the units of an area, such as acres,
   square centimeters and hectares.
3. `vsdx`: the order of the styles of a shape (fill at offset 34, line at
   42, text at 50) comes from a file of libvisio,
   `tdf154379-DrawingUnits-type.vsd`, and not from a document. The table
   of POI puts the line style at 34.
4. `pub`: no block of the stream Contents marks the pages that Publisher
   keeps for itself. A page of the publication has the blocks 0x01 and
   0x02, and the pages that Publisher keeps have neither, so ivy shows the
   pages with shapes. The list of the pages ends with four such entries.
5. `pub`: [MS-DOC] describes the STSH, BTEC, BTEP and FKP of Word, not
   their layout in Quill. ivy learned the layout from the corpus.
6. The plan names `link-at10.pub`, `link-at20.pub` and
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

1. Find why Poppler 26.11 draws the tiles of the background of page 3 of
   `poi/ppt/backgrounds.ppt` at another phase than ivy and MuPDF in the file
   of pdfenc. A tiling pattern in a simple group draws at the same phase in
   both viewers. Source: `TestPDFEnc` of the test module.
2. Write the glyphs of a Type 3 font of bitmaps as a Type 3 font of the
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

1. Give the text layer of DjVu to a program and to pdfenc. `doc.Page.Text`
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
4. Read the lists and the text boxes of a file of Word 6 or Word 95.
   `msdoc` reads the headers, the footers and the pictures of Word 6 since
   2026-11-30 (`msdoc/fib.go`). It reads no ANLD of the lists of Word 6,
   and the FIB of Word 6 gives it no place of the text boxes. Source:
   `msdoc`.
5. Draw what `msppt` does not draw yet: the pictures of a file that a password
   protects, notes, comments, the charts of MS Graph and Excel, and OLE
   objects other than their pictures. The corpus has no file of PowerPoint 97
   to 2003 with a chart. Read the picture bullets and the numbers of the
   master styles (TextMasterStyle9Atom) and of the texts of the slide list
   (OutlineTextProps9Container). Grow a shape with fFitShapeToText in a file
   that another program wrote. Source: `msppt`.
6. Compare the pages of `msdoc`, `msxls` and `msppt` with LibreOffice in
   the test module. Source: `msdoc`, `msxls` and `msppt`.
7. Draw an annotation of the spreadsheets of `odf` that is shown on the
   sheet (`office:display="true"`), as LibreOffice prints it. Round 27
   prints the annotations on pages after the cells. Source: `odf`.
8. Draw the objects of OpenDocument that only an SVM picture shows, and
   `fo:clip` of the pictures of a text. No permissive decoder of SVM is
   known, and D45 lets it wait. Source: `odf`.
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

1. Read the profiles of colors when the layout draws, with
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
3. Allocate less in the boxes of a book. Since round 28 the builder makes no
   boxes inside a MathML formula, and the box slab of
   `idpf/epub/linear-algebra.epub` went from 578 to 75 MB a run. The text
   boxes that hold only white space stay, because the collapsible spaces of
   `ProcessWhitespace` go from one text box into the first text of the next
   block. Most of the rest comes from okage: `texmath.place`,
   `cssselect2.(*ElementWrapper).IterSubtree` and `roxmltree.parse` (see
   "Work for okage"). Source: `internal/layout` and okage, 2026-12-11, and
   round 28, c161.
5. Make the masks of the clips of a sheet cheaper to fill. On 2026-12-11 the
   masks of the clips take about 8 percent of the time of the pages of
   `poi/xls/legal-portrait.xls` and `poi/xls/landscape-a4-drawing.xls`.
   `OkageDevice` makes the mask of a clip at its first use. A rectangle that
   covers each pixel of the clip in full or not at all clips with
   `NewRectMask` (okage D86) or with no new mask. Most of the other clips of
   a sheet are the rectangles of the cells, whose sides are not on the grid
   of the pixels, and the trapezoids of the sides of the borders. Each costs
   a `Mask.FillPath` of okage, about 7 microseconds, mostly the scan
   conversion and the pipeline that each fill compiles. Item 2 of "Work for
   okage" asks for a cheaper fill. Source: `internal/display`, 2026-12-11.
8. Shape again fewer parts of a paragraph. Since round 28 a line that
   starts at a cluster that HarfBuzz marks as unsafe takes the glyphs of the
   parent when the first word shapes the same on its own (`sameStart`). The
   end of a line before a kerned space still shapes again. Source:
   `internal/layout`, 2026-12-11, and round 28, c161.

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
   Excel. Round 32 gave `internal/sheet` the widths that Excel prints,
   0.96, 1.92 and 2.88 points for thin, medium and thick. okage D121 decided on 2026-12-23 that okage gives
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
   `~/.cache/ivy-ci/r21-c115/okage-incell-newline.patch`. Source:
   round 21 of the review, 2026-12-23.
6. Match a relative selector with two combinators in `:has()`, such as
   `:has(> a > b)`. `cssselect2` of okage never matches it, and
   `:has(> a:has(> b))` matches. `relation.matches` of
   `cssselect2/relational.go` tests the whole selector `a > b` on each
   child, so the child must be `b`, and its parent must be `a`. Source:
   the review of the ebooks, 2026-11-29, and round 21 of the review.
7. Give `texmath` an option for a fixed `\scriptspace` in points, as TeX
   adds after a subscript or a superscript. Today
   `latex/internal/mathsvg` passes `SpaceAfterScript` in the units of the
   font in its place. Source: round 24 of the review (c139), 2026-12-25.
8. Allocate less in `texmath.place`, `cssselect2.(*ElementWrapper).IterSubtree`
   and `roxmltree.parse`. In round 28 they took 18%, 15% and 7% of the
   bytes that `idpf/epub/linear-algebra.epub` allocates. Source: round 28
   of the review (c161), 2026-12-27.

## Work for magic

Each item is a request to magic (D8).

1. A decoder of 7z, for CB7 files in `comic` (D128). bodgit/sevenzip,
   under the BSD-3-Clause license, is a reader of 7z in Go. Source: the
   package `comic`, 2026-12-26.
2. A decoder of ACE, for CBA files in `comic` (D128). acefile, under the
   BSD-2-Clause license, is a reader of ACE 1.0 and 2.0 in Python, with
   passwords and every mode of ACE 2.0. Its author wrote it from the
   technical note of 1998 on ACE 1.2, not from the code of UnACE. It can be
   the source of a port. Source: the package `comic`, 2026-12-26.
3. The package `container` can name a RAR archive of images as CBR, as it
   names a zip archive of images as CBZ (magic D65). Source: the package
   `comic`, 2026-12-26.
