# D84. Ebooks take the media screen, and a CJK text file joins its English lines

Status: Decided. Amends D68.

On 2026-11-29 two chains of the review made choices that the maintainers
confirmed:

1. epub, mobi and HTMLZ lay out their style sheets with the media type
   screen. They apply `@media screen` and drop `@media print`, as calibre
   and the reading systems do. A file of HTML keeps the media type print.
2. D68 keeps the lines of a text file of Chinese or Japanese "as calibre
   does". calibre also joins the English lines of such a file into
   paragraphs, and `text` now does the same.

The maintainers also kept D34 rule 2: a text file keeps its indented
lines, such as a table of contents or a poem, although calibre joins them.

## The decision

The maintainers decided on 2026-11-30 that the three points above stand.
