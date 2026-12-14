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
   D68 stay.
2. An ebook adds one blank page after its cover in the case that calibre
   does, as fact 2 says.
3. `:lang()` keeps matching `xml:lang`, as the specifications of XHTML and
   of CSS say. The review records the difference of calibre in
   `jlreq-in-japanese.epub` as a fault of calibre (D103).
