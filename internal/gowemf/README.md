# gowemf

This folder is a copy of [github.com/mgilbir/gowemf](https://github.com/mgilbir/gowemf)
at the commit `377668cb7b13`, under the MIT license in `LICENSE` (D7, D24).
`THIRD_PARTY_NOTICES.md` is the file of upstream. It keeps the notices of
the Windows code pages and of the Unicode data that the tables come from.
The rules for a copy are in [`docs/UPSTREAM.md`](../../docs/UPSTREAM.md).

gowemf reads WMF, EMF and EMF+ files, and plays their records through a
small interface. The package `internal/metafile` of ivy implements the
interface on the display list (D10).

## The files

Each copied file has the same path as in upstream.

| Folder | What it holds |
| --- | --- |
| the root | the reader of the records, the decoders of the bitmaps, the color management, the playback, and their tests |
| `internal/bidi` | the bidirectional algorithm of Unicode, for the text, and its tests |
| `internal/raster` | a small rasterizer that only the tests of the playback use |

Three files are files of ivy, not of upstream:
`playback_plus_string.go` draws the EMF+ DrawString record (change 11),
`playback_glyph_text.go` finds the text of glyph indexes (change 19), and
`ivy_test.go` holds the tests of the changes 6 to 11, 13 to 17, 19, 20 and 21.

The copy leaves out these files of upstream:

1. The folders `cmd`, `tools` and `rendercheck`. They are a command, the
   programs of the oracles in Java and C#, and a module of tests that
   imports an outside package.
2. The folders `internal/corpus`, `internal/corpusfetch`, `internal/oracle`,
   `internal/bidigen`, `internal/codepagegen` and `internal/codepage`. They
   download files from the network, run outside programs, or generate the
   tables.
3. The tests `corpus_test.go`, `oracle_test.go`, `render_oracle_test.go`
   and `windows_oracle_test.go`. They read downloaded files, or run Java,
   LibreOffice or Windows.
4. The files of the project: `go.mod`, `go.sum`, `Makefile`, `.gitignore`,
   `README.md`, `AGENTS.md`, `COVERAGE.md`, `ORACLES.md`, and the folders
   `.github` and `.claude`.

The copy imports only the standard library, its own packages,
`internal/moxcms` and the root package of ivy.

## The changes

Each change is marked in the code with a comment that starts with `ivy:`.

1. The imports of `github.com/mgilbir/gowemf/internal/...` name the copy,
   `github.com/xo/ivy/internal/gowemf/internal/...`.
2. `color_transform.go` and `color_pixels.go` use `internal/moxcms`, not
   golittlecms, so the copy adds no module to `go.mod` (D24). The names and
   the checks of the ICC profiles stay. These parts change:
   - A calibrated RGB space of a DIB or of an EMF record becomes a small ICC
     profile of version 4, with its colorants adapted to the white of the
     PCS by the Bradford transform. moxcms reads it as any other profile.
   - moxcms has no black point compensation. The option
     `BlackPointCompensation` changes nothing.
   - moxcms has no proofing transform. `NewProofingColorTransform` checks
     its arguments, and then returns `ErrUnsupported`.
   - An error of moxcms is wrapped with `ErrMalformed`, `ErrLimit` or
     `ErrUnsupported` of gowemf, after the error of ivy that it wraps.
3. The tests build their ICC profiles by hand, because moxcms writes no
   profile. `TestSoftProofingIdentity` expects `ErrUnsupported`.
4. `codepage_test.go` leaves out `TestCodePageTables` and `TestDBCSTables`,
   and `internal/bidi/bidi_test.go` leaves out `TestTables`, `TestBidiTest`
   and `TestBidiCharacterTest`. They read files that upstream downloads, or
   run the Go command.
5. A comment of `color_pixels_test.go` no longer names the illuminant of
   the PCS by its short name, which the tests of ivy read as the number of
   a decision.
6. `emf.go` and `wmf.go` read the framing of a file as Windows does, not
   as strictly as MS-EMF and MS-WMF write it. Upstream refuses these files:
   - The count of records in the header of an EMF file is not checked.
   - The maximum size of a record in the header of a WMF file is not
     checked.
   - A file can have bytes after its EOF record. A size in the header that
     is smaller than the data is not an error. A larger size is still an
     error, because the file is cut short. Change 16 gives the one
     exception.
   - A file can end without an EOF record, if its last record ends at the
     end of the data.
7. `stream.go` and `stream_wmf.go` drop a record that Windows ignores, and
   give the other records to the visitor. Upstream returns `ErrMalformed`
   for these records:
   - the selection or the deletion of an object that does not exist, or of
     a stock object that cannot be deleted
   - the selection with SelectObject of a palette or a color space
   - a reference to an object of another type, such as a brush in place of
     a region, in WMF, EMF and EMF+ records
   - the change of a palette that is not selected, or that was deleted
   - the creation of a WMF object when the table is full, or of an EMF
     object with a handle outside the table. An EMF object with a handle
     in use replaces the object.
   - a WMF SelectClipRegion record names a slot without an object. It
     removes the clipping region, as SelectClipRgn does with a null region.
     The player does the same in `playback_records.go`.
8. `decode_wmf.go` reads a WMF ExtTextOut record that is too short for all
   its advances. The text has no advances, and takes the advances of its
   font.
9. `playback_state.go` and `playback_fills.go` read a WMF pattern brush of
   the style BS_PATTERN that holds a DIB in place of a Bitmap16, as Stata
   writes it. A monochrome DIB takes the colors of the device context, and
   another DIB is a DIB pattern.
10. `playback_records.go` and `playback_fills.go` pass two more kinds of
    drawing to a `RasterBackend`, a backend that reads its destination.
    Upstream reports them as not supported for every backend:
    - the inversion of a region, for the records WMF InvertRegion and
      EMR_INVERTRGN
    - a fill with a mix mode (ROP2) that combines the brush with the
      destination, such as R2_MASKPEN or R2_XORPEN. Change 18 adds the
      stroke.
11. `playback_plus.go` draws the EMF+ DrawString record with
    `plusDrawString` of `playback_plus_string.go`. MS-EMFPLUS does not
    define the layout of GDI+, so the layout is close, not exact: lines
    break at line feeds and at spaces, the margins are fractions of the em,
    and the tracking multiplies the advances. A vertical format turns the
    layout a quarter turn clockwise. Upstream reports the record as not
    supported.
12. The tests of upstream that expect `ErrMalformed` for the cases of
    changes 6 and 7, or that expect DrawString or the tiled source of
    change 17 to be reported, expect the behavior of ivy. Each such test has a comment that starts with `ivy:`.
13. `decode_emf.go` does not compare the field nRgnSize of the region data
    of an EMF record with the count of its rectangles. nRgnSize is the size
    of a buffer, which Windows lets be 0, and some writers make it larger,
    such as 168 bytes for one rectangle. The rectangles must still fit in
    the record.
14. `playback_nested.go` and `playback_plus.go` place the source rectangle
    of an EMF+ DrawImage of a metafile in the coordinates of the bounds of
    the metafile, as GDI+ does. The bounds are the frame of an EMF in
    pixels, or the bounds of a placeable WMF, and they need not start at
    0. A source rectangle can be outside the image by a rounding error of
    float32, up to 0.001 pixel.
15. `decode_wmf.go` reads a WMF CreateFontIndirect record whose face name
    has fewer than 32 bytes, as MathType writes it.
16. `wmf.go` reads a WMF without a placeable header whose header gives a
    size 22 bytes larger than the data. A WMF picture of the store of
    Office Drawing counts the placeable header that the store removed.
17. `playback_plus.go` draws the source rectangle of an EMF+ DrawImage of
    a bitmap that is outside the bitmap, with the wrap mode of its image
    attributes, as GDI+ does. A tile mode fills the rectangle with the
    bitmap as a pattern. The clamp mode fills the part outside the bitmap
    with the clamp color, and then draws the bitmap. Upstream reports the
    record as not supported. A metafile image is still reported.
18. `playback_records.go` passes a stroke with a mix mode (ROP2) that
    combines the pen with the destination to a `RasterBackend`, in the
    field `Stroke` of `RasterDraw`. `playback_nested.go` places the pen of
    such a stroke in a nested metafile. With an opaque background, the
    gaps of a styled pen stay as they are, as GDI+ draws
    `emf/testdata/emf-rop2-dash.emf`. GDI fills them with the background
    color through the mix mode. Before round 27 of the review, ivy
    reported such a stroke.
19. `playback_glyph_text.go` finds the text of a record that names its
    glyphs by index, and the player draws that text in place of the
    indexes (ivy D53). The indexes belong to the font that the metafile
    names, and the backend draws with another font. Two records give the
    text:
    - An EMF text record just before or after an EMR_EXTTEXTOUTW or an
      EMR_SMALLTEXTOUT with ETO_GLYPH_INDEX. It must have the same
      reference point, the same font and the same advances. Only the
      records that set the text color, the background color and the
      background mode can come between the two.
    - The Unicode text records of the GDI fallback of an EMF+
      DrawDriverString with glyph indexes, in an EMF+ Dual file. The
      comment of the record holds no other drawing record.

    The text must have one character for each glyph, in a script that
    needs no shaping, from left to right. Otherwise the indexes stay.
    `playback.go` and `playback_nested.go` find the text before the
    playback, and `playback_text.go` and `playback_plus_text.go` use it.
    The spacing of the record does not change.
20. `dib.go` reads a packed DIB of 8 bits or less with DIB_RGB_COLORS and
    no count of colors, whose pixels fill the record without a color
    table. The DIB takes the colors of the selected logical palette, and
    an index past the palette is black. PowerPoint writes such a DIB in
    the WMF thumbnail of a presentation. `playback_fills.go` gives the
    selected palette to the parser of a DIB with DIB_RGB_COLORS for it.
    Upstream reads the start of the pixels as the color table, and then
    finds the pixels too short. Without a selected palette, the DIB stays
    malformed.
21. `emf.go` and `emfplus.go` read an EMF+ metafile that a group of
    EMR_COMMENT_BEGINGROUP and EMR_COMMENT_ENDGROUP holds (MS-EMF
    2.3.3.4.1), with its own EMF+ header and its own end of file. The end
    of file of the group ends only the metafile of the group. A second
    header outside a group is still malformed. PowerPoint draws the chart
    of `poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx`, whose
    EMF holds such a group. Upstream refuses the second header.
22. `playback_nested.go` counts each slot of the object table of an
    embedded metafile as a record of `PlayOptions.MaxEmbeddedRecords`, for
    each draw of the metafile. Each draw allocates the table again, and a
    metafile of a header and a table of 65535 objects costs about 3.5 MB.
    Upstream counts only the records of the metafile, so many draws of
    such a metafile spend memory without a limit (D125).
23. `playback_plus_anchor.go`, `playback_plus.go`, `playback_plus_caps.go`
    and `plus_caps.go` draw the EMF+ line caps that MS-EMFPLUS 2.1.1.17
    does not size: the triangle and the square, round, diamond and arrow
    anchors. Each one is a filled shape at the end of the figure, with the
    sizes that GDI+ draws in `emf/testdata/emfplus-caps.emf`. The
    triangle and the arrow anchor go half a width over the line, so that
    no seam shows between them. The square
    anchor is larger than the square of the width of the line that
    MS-EMFPLUS gives it, as LibreOffice also draws it. The cap goes
    through the code of the custom caps, so change 26 also covers it.
    Upstream reports
    the triangle and the round, diamond and arrow anchors, and draws the
    square anchor as a square cap.
24. `playback_plus.go` draws an EMF+ metafile image whose source
    rectangle goes outside the image as the image alone, whatever the wrap
    mode of its image attributes. GDI+ draws
    `emf/testdata/emfplus-tile.emf` so for the wrap modes Tile,
    TileFlipXY and Clamp with an opaque color. Before this change, ivy
    reported the record. A bitmap keeps the wrap mode of change 17.
25. `playback_plus_caps.go` draws two custom line caps as GDI+ draws
    them in `emf/testdata/emfplus-custom-caps.emf`. An adjustable arrow
    that is not filled is an open chevron: the pen strokes its two sides
    and not its base, and the line goes on to its vertex. A path cap whose
    base cap is the triangle ends the line flat and adds the triangle of
    change 23. Before this change, ivy outlined the whole arrow, and
    reported the cap with the triangle.
26. `playback_plus.go`, `playback_plus_caps.go`, `playback_bitmap.go` and
    `playback_nested.go` draw the custom line caps of a dashed, a compound
    and a translucent pen, as GDI+ draws them in round 27 of the review.
    The caps of a dashed or a compound pen are solid. With a solid pen,
    the part of the line under a filled path cap is a hole in the cap
    when the path of the cap turns clockwise, because GDI+ fills the line
    and the cap together with the nonzero winding rule. A translucent pen with a solid color draws the line and its caps
    opaque onto a layer with the opacity of the color, through the new
    interface `GroupBackend`, so that they do not blend with each other
    where they overlap. Upstream reports these pens. ivy still reports a
    custom cap on a pen of zero width, a translucent pen that is not a
    solid color, and a backend without `GroupBackend`.
27. `playback_plus_string.go` lays out EMF+ DrawString closer to GDI+, as
    GDI+ draws `emf/testdata/emfplus-strings.emf` in round 27 of the
    review. The lines of a vertical format go from left to right, and
    from right to left with RightToLeft. The characters of a line take
    the order of the Unicode Bidirectional Algorithm, with the paragraph
    level of RightToLeft. A line wider than its rectangle is trimmed by
    characters or by words, as the Trimming of the format asks, and the
    default format trims by characters. Before this change, the first
    line of a vertical format was at the right, the characters kept their
    logical order, and the rectangle clipped a long line.
28. `playback_state.go` makes a styled pen of CreatePen (dash, dot, dash
    dot and dash dot dot) a pen of one pixel when its width is 1 or less,
    with the dashes of a pixel of the device, as GDI and GDI+ draw
    `emf/testdata/emf-rop2-dash.emf`. A wider styled pen is solid, as the
    reference of CreatePen says. Before this change, a styled pen of width
    1 took dashes of one unit, which looked solid.
29. `playback_plus_dash.go`, `playback_plus.go`, `playback_plus_caps.go`
    and `playback.go` draw the dashes and the caps of an EMF+ pen as GDI+
    draws them in round 28 of the review. A pen with the round dash cap
    draws each dash one width shorter, with a round cap of half a width at
    each side. The dashes start at the base of the start cap: at BaseInset
    for a path cap, and at Height divided by Width for an adjustable
    arrow, filled or not. The dashes under a filled path cap that turns
    clockwise are holes in it, as the line of a solid pen is. GDI+ strokes
    an open chevron with the width of the pen times the width scale of
    the cap. An anchor of a pen narrower than 2 device pixels is 2 device
    pixels wide. A pen that has dashes and no line style draws the dashes,
    as the dash style Custom. Before this change, ivy reported the round
    dash cap, started the dashes at the end of the line or at the base of
    a filled arrow, filled the cap over a dashed line, and drew the other
    pens solid. The triangle dash cap is still reported.
30. `playback_plus_dash.go`, `playback_plus.go`, `playback_plus_caps.go`
    and `playback.go` draw the triangle dash cap of an EMF+ pen, as GDI+
    draws it in round 29 of the review. Each dash is one width shorter, as
    with the round dash cap, and has a triangle half a width long at each
    end. The ends of an open figure stay flat and cut a triangle that goes
    past them. The end of a figure under a custom cap takes a triangle.
    The dashes start again at the start of each figure. On a closed
    figure, GDI+ draws each dash with the round or the triangle cap one
    width later than on an open line, and ivy does so too. Before this
    change, ivy reported the triangle dash cap, and drew the dashes of a
    closed figure as on an open line.
31. `playback_plus_dasher.go`, `playback_plus_dash.go`, `playback_plus.go`,
    `playback_plus_caps.go`, `playback_bitmap.go` and `playback_nested.go`
    draw the dashes of an EMF+ pen as GDI+ draws them in round 30 of the
    review. GDI+ dashes a closed figure as an open figure that starts at
    the start of its closing side, the line from its last point to its
    first point. Its two ends take the dash cap. A dash ends where its
    figure ends, and GDI+ leaves out a dash that has no length on the
    figure. An end of a dash that is less than half a width from an end of
    an open figure takes the line cap of that end, and the other ends of
    the dashes take the dash cap. So the flat, round and square line caps
    now draw with each dash cap. The backend strokes such dashes with flat
    caps, and Play fills the round, square and triangle caps. A pen whose
    translucent paint is not a solid color draws its line, its dashes and
    its caps in a group of the new interface `KnockoutBackend`, as one
    shape. Before this change, ivy dashed a closed figure from its first
    point, shortened the flat ends of round dashes, dropped a round dash
    that started near a flat end, and reported the line caps of a dashed
    pen and the translucent paint that is not solid.
32. `playback.go`, `playback_plus.go`, `playback_plus_caps.go`,
    `playback_plus_dasher.go` and `internal/raster/raster.go` draw the line
    joins and the triangle cap of an EMF+ pen as GDI+ draws them in round
    31 of the review. GDI+ cuts the miter of the join Miter (0) at the
    miter limit, at the limit times half the width from the corner. It
    bevels the miter of the join MiterClipped (3) there. The new join
    `JoinMiterClip` of a stroke gives the first, and `JoinMiter` gives the
    second. The joins of the arrow caps and of the custom caps follow the
    same rule. GDI+ draws a miter limit below 1 as 1. The triangle cap of
    a dashed pen is a line cap of its dashes, as the flat, the round and
    the square caps are. Only an end of a dash that is less than half a
    width from an end of the line takes it, so an end of the line in a gap
    has no triangle. GDI+ draws the anchors at each end of a dashed line,
    in a gap too, and ivy already did so. Before this change, ivy beveled
    the miter of the join Miter, reported the join MiterClipped, and drew
    the triangle of a dashed pen at each end of the line.
