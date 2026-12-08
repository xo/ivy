# D88. A page frame of OpenDocument goes with its anchor

Status: Decided. Amends D60.

D60 keeps a page float on its page. LibreOffice moves a paragraph and the
frame that it anchors to the next page together, when the frame pushes the
paragraph there, as pages 3 and 4 of `libreoffice/odt/tdf148897.odt` show
(30.1 on 2026-12-08).

## The decision

The maintainers decided on 2026-12-08 that odf follows LibreOffice: a page
float of odf that pushes its anchor paragraph to the next page goes to the
next page with it. The other formats keep D60.
