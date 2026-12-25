# D113. The ebooks follow calibre at the cover and at a Chinese indent

Status: Decided. Amends D68.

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
