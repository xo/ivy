# D131. A book takes the whole pixels of its area and 1px

Status: Decided. Amends D113.

D113 gives every book the content width of calibre, rounded down to a
whole pixel, and 63/64 px more. On US Letter that is 720.98 px. Round 30
of the review found a line that this width does not hold. On page 337 of
`gutenberg/epub/pg24264-images-3.epub` on US Letter, calibre fits a line
of 720.996 px on one line: 47 ideographs of 15 px, two quotation marks and
a space of Liberation Serif. In ivy the last ideograph goes to the next
line, and each page after it moves. Pages 48 and 266 show the same fault.

## The decision

The maintainers decided on 2026-12-28 that a book takes the whole pixels
of its area and 1 px more, in place of 63/64 px. This gives 721 px on US
Letter, 698 px on A4 and 1026 px on A4 in landscape. The rest of D113
stays. A file with no justified text keeps the width of calibre, as
before.

The unit that builds the rule measures every ebook of the review on the
three papers, and gives the pages that get worse in the notes below.

## The measures

Round 31 of the review built the rule on 2026-12-28 and measured every
EPUB, MOBI, AZW3 and FictionBook file of the review on the three papers,
with each page. These are the worst scores of the books that changed by
0.01 or more:

| Book | Letter | A4 | A4 landscape |
| --- | --- | --- | --- |
| `pg24264-images-3.epub` | 25.60 to 13.88 | 25.65 to 25.65 | 21.03 to 21.03 |
| `childrens-literature.epub` | 2.61 to 2.50 | 4.51 to 4.51 | 3.74 to 3.73 |
| `regime-anticancer-arabic.epub` | 2.70 to 2.70 | 3.95 to 3.98 | 2.31 to 2.31 |
| `pg11-images-3.epub` | 4.52 to 4.53 | 7.61 to 7.61 | 6.48 to 6.47 |
| `pg11-images.mobi` | 3.64 to 3.64 | 3.94 to 3.95 | 3.96 to 3.96 |
| `pg11-images-kf8.mobi` | 10.88 to 10.88 | 4.49 to 4.49 | 3.88 to 3.87 |
| `image.fb2` | 3.11 to 3.13 | 2.33 to 2.33 | 2.41 to 2.39 |
| `karenina.fb2` | 3.11 to 3.13 | 2.53 to 2.54 | 2.41 to 2.39 |
| `testfb2book.fb2` | 3.92 to 3.92 | 4.38 to 4.38 | 3.22 to 3.21 |

No book changed its number of pages. On US Letter, pages 47 to 51, 266
and 338 of `pg24264-images-3.epub` go from about 44 to about 25 against
MuPDF, because the last ideograph of a line stays on its line, as in
calibre. On A4 in landscape most pages get a little better.

On A4 almost every page of a justified book gets worse by 0.01 to 0.05,
and on US Letter many pages get worse by up to 0.14. The text does not
move to another line on these pages. Only the justified glyphs move by a
part of a pixel. One page moves a word: on page 65 of
`accessible-epub-3.epub` on A4, the word "to" now fits at the end of a
line, and calibre puts it on the next line. That page goes from 4.80 to
5.72.
