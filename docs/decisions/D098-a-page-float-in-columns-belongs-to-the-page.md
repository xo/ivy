# D98. A page float in columns belongs to the page

Status: Decided. Amends D60.

D60 puts a float at a position on the page in the formatting context of
the column that holds its anchor, so it stays inside that column.
LibreOffice and Word wrap the text of every column around it, as
`libreoffice/odt/tdf152106.odt` shows.

## The decision

The maintainers decided on 2026-12-09 that a float placed at a position of
the page, inside a section with columns, belongs to the page: every column
of the page wraps its text around it.
