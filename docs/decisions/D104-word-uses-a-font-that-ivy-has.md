# D104. Word uses a font that ivy has

Status: Decided. Amends D91.

D91 and D97 replace a font that a Word document names and that ivy does
not have. On 2026-12-09 chain 59 of the review found documents that name
Noto Sans. The review host has Noto Sans, so ivy draws it. The Windows VM
does not have it, so Word replaces it with Sylfaen. The scores of these
documents then come from a font that Windows lacks.

## The decision

The maintainers decided on 2026-12-09:

1. A Word format uses a font that ivy has, as the document names it. ivy
   does not act as though the font were missing because Windows does not
   have it.
2. When the Windows VM lacks a font that a document of the corpus names,
   install the font on the VM, or record the reference of the document in
   `test/review/reference-faults.tsv`.
