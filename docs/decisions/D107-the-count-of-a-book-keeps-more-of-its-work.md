# D107. The count of a book keeps more of its work

Status: Decided. Amends D48. Amends D55. Amends D57.

D48 says that `countAll` keeps the count of a document and drops its
layout. So a program that asks for a page after `PageCount` lays out each
part of a long sheet again. D55 says that `internal/sheet` predicts the page
breaks of a table from the heights of its rows and the half widths of its
outer borders. At a small scale, the line of a font and the halves of the
borders make a row higher than its height. Then the probe row of a part
does not start a page, and the book lays out the parts one after the other.
D57 starts the galley of a large document only in the walk of `PageCount`,
so a document that `countAll` counts gets no galley. Each part of the galley
reads and parses the document again. A line that holds a box with
`position: absolute` or `fixed` stays out of the galley. Items 1, 4, 6 and 7
of "Left by the speed of 2026-11-18" in `BACKLOG.md` came from these rules.

The maintainers decided on 2026-12-11 to keep the rules below.

## The parts of a sheet

1. `countAll` keeps the layouts of the parts that come after the page that
   the program asked for. It keeps as many as there are free places among
   the 4 loaded documents, and a document that is loading takes a place.
   It lays out each one with the number of pages before it that the counts
   and `Part.Pages` predict. If the real number differs, the book lays out
   the part again. A page farther than these parts lays out its part again,
   because a layout of every part holds every row in memory.
2. A part has no `@font-face` rule. So its pages draw the same with the
   font configuration of the book as with the configuration of the
   goroutine that laid it out.
3. The book gives the normal line height of a font to `internal/sheet`
   through `LineHeights`. A row is as high as the larger of its own height
   and its highest normal line, plus half of the collapsed border above it
   and half of the border below it. A cell that spans rows, wraps, turns,
   has a superscript or a subscript, or has its own font size or line
   height in the style does not count.
4. The half of the border at the bottom of a table counts only on the page
   where the table ends. If it does not fit there, the page fills again
   with room for it, as the layout does.

## The galley

5. `countAll` makes a budget of one token for each CPU. Each goroutine of
   `countAll` holds a token while it runs. A goroutine of a galley holds a
   token while it lays out a part. So the galley of a large document starts
   inside `countAll`, and takes the CPUs that the count leaves idle. A page
   that waits for a part gives its token back while it waits.
6. A part of the galley takes the element tree of the document, and does
   not read or parse the HTML again. It still styles and builds its boxes.
7. A line that holds a box with `position: absolute` or `fixed` can come
   from the galley, unless the box has `-ivy-static-top: block`. A line
   that holds the placeholder of such a box is still laid out by the pages.
   A line whose boxes have cached counter values can come from the galley,
   with a copy of the values.
8. `TestGalley` of the test module compares a hash of the drawing commands
   of each page, at a resolution of 1, and not the pixels. It skips a
   document in which no galley starts.

## What it gives

On 2026-12-11 no sheet of the corpus has a probe row that fails. Before,
sheet 3 of `poi/xlsx/structured-refs-lots-with-lookups.xlsx` had 15. Its
count went from 820 ms to 243 ms. A page far into `poi/xlsx/many-merges.xlsx`
went from about 50 ms to between 33 and 38 ms. The pages and their pixels
of every sheet, ebook and text document of the corpus are the same.

The count of `pg1342-images.html` went from 287 ms to 152 ms, and of
`pg24264.txt` from 462 ms to 390 ms. `TestGalley` went from 1,836 s to 171 s
on the whole corpus. With the galley off, the drawing commands of all 13,471
pages of the corpus that go through the layout are the same.

A cell whose text wraps can still make a row higher than the prediction,
because `internal/sheet` cannot know the line breaks without the layout. The
galley does not pay in a book of many documents of about 80 pages each,
such as `pg24264-images-3.epub`. Its count takes the same time and
allocates 1,020 MB instead of 877 MB, because the pages reach most parts
before the parts are ready.
