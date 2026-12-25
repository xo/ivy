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

The maintainers added on 2026-12-23:

3. When neither ivy nor the Windows VM has a font that a document names,
   ivy draws the font that Word draws on the VM. For example, Word on the
   VM draws Arial Unicode MS as MS Gothic.
4. The VM draws Calibri for Carlito, through a font substitute of Windows,
   because Carlito has the metrics of Calibri. The Word references of the
   documents that name Carlito are exported again after that.

On 2026-12-24 the maintainers decided that the substitute of point 3
depends on the charset of the font. Word draws Arial Unicode MS as Arial
in a document of charset 0, and Excel draws it as MS Gothic with charset
128. Round 21 also found that Word on the VM already draws the glyphs of
Calibri for Carlito without a substitute, so point 4 changed no reference.

On 2026-12-25 the maintainers amended the note of 2026-12-24 with the
probes of round 24. Word draws Arial Unicode MS as Arial in `docx`, with
any `w:charset`, and draws its East Asian text with Yu Gothic. Only RTF
with `\fcharset128` gives MS Gothic. Excel draws Arial Unicode MS with no
charset or charset 1 as Arial. With charset 128, Excel draws it as MS
PGothic for family 2 and as MS Gothic for family 3.
