# D106. The review ignores the name of a sheet

Status: Decided. Amends D80.

When a sheet has no header and no footer, `internal/sheet` draws the name
of the sheet in small gray letters at the top left of each page. The name
tells a reader which sheet a page shows. Excel does not print it. On
2026-12-09 chain 56 of the review found that many pages of xls that are
nearly blank count as extra only because of this name.

## The decision

The maintainers decided on 2026-12-09:

1. ivy keeps the name of the sheet on its pages.
2. The review leaves the name out when it compares a page of a sheet with
   its references.
