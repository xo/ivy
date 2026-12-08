# D92. A book shrinks a file wider than its page

Status: Decided. Amended by D95.

Chromium shrinks a file of an ebook whose content is wider than the page, by
up to 1.5 times, before it puts the file on pages. calibre prints with
Chromium, so the linear algebra book of the review has 457 pages in calibre
and 533 in ivy (2026-12-08).

## The decision

The maintainers decided on 2026-12-08 that the book layout of
`internal/layout` shrinks a file of an ebook whose content is wider than the
page, as Chromium does, by up to 1.5 times.
