# D113. The ebooks follow calibre at the cover and at a Chinese indent

Status: Decided. Amends D68. Amended by D131.

On 2026-12-09 the review of the ebooks found three places where ivy and
calibre differ:

1. Point 2 of D68 starts a new line at a line feed that ideographic spaces
   follow. calibre does not. This gives most of the extra pages of
   `gutenberg/epub/pg24264-images-3.epub`: 444 pages in ivy and 421 in
   calibre.
2. calibre adds one blank page after a generated cover when the image of
   the cover, scaled to the width of the page less 72 points, is taller
   than the page. It never adds more than one. `accessible-epub-3.epub`
   shows it in A4 landscape, and 12 sizes of paper were measured.
3. calibre reads XHTML as HTML, so the attribute `xml:lang` does not count
   for the selector `:lang()`. ivy counts it, as an XHTML reader such as
   Apple Books or Readium does. In the corpus only
   `idpf/epub/jlreq-in-japanese.epub` shows it: its rule
   `html:lang(ja) { line-height: 1.5 }` applies in ivy and not in calibre.

## The decision

The maintainers decided on 2026-12-14:

1. Point 2 of D68 is removed. A line feed that ideographic spaces follow is
   a line feed like any other, as CSS and calibre say. Points 1 and 3 of
   D68 stay. The maintainers kept this point on 2026-12-14, after round
   14 of the review found that it makes the pages of
   `pg24264-images-3.epub` worse until the line height of its Chinese text
   matches calibre.
2. An ebook breaks its pages before an image as calibre does. Round 14 of
   the review found that the blank page of fact 2 does not come from the
   cover. calibre draws through Chromium, and Chromium moves the first line
   or block image of a page to the next page when a top margin, border or
   padding is above it and the line does not fit below that space. The
   page before keeps only that space. The layout does the same for an
   ebook, with the value `browser` of `-ivy-page-top-space`. The
   maintainers confirmed this rule on 2026-12-14.
3. `:lang()` keeps matching `xml:lang`, as the specifications of XHTML and
   of CSS say. The review records the difference of calibre in
   `jlreq-in-japanese.epub` as a fault of calibre (D103).

Round 16 of the review found the content width of calibre: it rounds the
paper to 0.01 mm, then down to a whole point, then to a dot at 300 dpi,
takes off the margins and rounds up to a whole pixel. A4 gives 698 px. A
book whose justified line almost fills the width takes 63/64 px more, such
as 720.98 px on Letter. ivy cannot yet tell such a book from the others. On
2026-12-16 the maintainers chose that every book takes the wider width
until the layout can tell them apart.

On 2026-12-25 the maintainers decided that a unit can replace the rule of
the wider width with the rule of Chromium. Chromium rounds each justified
piece of a line up to 1/64 pixel. With that rule, every book takes the
width of calibre again, such as 720 px on Letter. The unit that builds the
rule writes the amendment of this decision, with its measures. It is not
built yet.

On 2026-12-25 round 24 of the review built the rule and measured it. It
did not keep the rule, because the books got worse on the whole. In that
build, each justified piece of a line took its width rounded up to 1/64
pixel. A file with a line past the width took a page area of whole
pixels, with the width rounded up and the height rounded down, and the
scale of D92. Every book took the width of calibre, such as 720 px on
Letter. These are the worst scores of the review before and after:

| Book | Letter | A4 | A4 landscape |
| --- | --- | --- | --- |
| `testfb2book.fb2` | 3.92 to 27.42, and 75 pages, not 74 | 4.38 to 4.38 | 3.22 to 3.22 |
| `pg11-images-kf8.mobi` | 10.88 to 2.84 | 4.49 to 31.09 | 9.85 to 16.48 |
| `regime-anticancer-arabic.epub` | 2.70 to 4.65 | 3.95 to 3.97 | 2.31 to 2.31 |
| `accessible-epub-3.epub` | 23.38 to 20.72 | 9.30 to 9.30 | 15.40 to 15.40 |
| `linear-algebra.epub` | 29.24 to 28.43 | 29.17 to 29.17 | 32.65 to 32.65 |

The pages of `7zip.chm` and of the readme of goldmark did not change.

In `testfb2book.fb2`, 1675 of the 1676 justified lines hold one piece of
text. Under the rule, such a line never passes its width, so ivy does not
widen the book. calibre lays it out 721 px wide. In `pg11-images-kf8.mobi`
on A4, ivy widens the file of pages 9 to 11, and calibre does not. One
cause that can explain both books is the arithmetic of Chromium. It adds
the advances of the glyphs in 32-bit floats, and the error of that sum can
push a line one unit past its width. ivy cannot repeat that error. With an
allowance of 0.02 unit for it, `testfb2book.fb2` widens as in calibre. But
the file that holds pages 29 and 30 of `pg11-images-kf8.mobi` on Letter
then widens too, and calibre does not widen it. On 2026-12-25 the
maintainers kept the wider width of 2026-12-16 until ivy finds the rule of
calibre.
