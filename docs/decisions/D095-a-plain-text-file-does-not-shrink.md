# D95. A plain text file does not shrink

Status: Decided. Amends D92.

D92 shrinks a file of an ebook that is wider than its page. To find how
wide a file is, the book lays out the whole file before its first page. A
plain text file is one file, so a long text file in iv waited for its whole
layout before it showed a page. A plain text file wraps its long lines, so
its content is rarely wider than the page.

## The decision

The maintainers decided on 2026-12-09 that a plain text file does not
shrink. A TXTZ file, which is an ebook, and the other ebooks of D92 still
shrink.
