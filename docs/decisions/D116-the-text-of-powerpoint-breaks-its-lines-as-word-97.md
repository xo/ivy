# D116. The text of PowerPoint breaks its lines as Word 97

Status: Decided. Amends D77.

Point 3 of D77 gives the Word formats the line breaks of Word 97 through the
property `-ivy-line-break: word97`. Those rules do not break a line after
"/", and they break a line after "-" before a digit. The text of PowerPoint
broke its lines by the rules of Unicode, so ivy broke the paths and the
addresses on page 20 of `poi/ppt/npe.ppt` where PowerPoint does not.

On 2026-12-14, round 14 of the review made test files in PowerPoint on the
Windows VM and read their lines through COM. In a text box and in a table
cell, of a .pptx and of a .ppt file, PowerPoint did not break after "/"
before a letter, and it broke "abcd-55555555" after the "-". Both are the
rules of `word97`.

## The decision

The maintainers decided on 2026-12-14:

1. The text of `pptx` and of `msppt`, in text boxes, shapes and table
   cells, sets `-ivy-line-break: word97`, as the Word formats do.
2. The text of DrawingML in a Word document or a sheet keeps the line
   breaks of its format.

Round 17 of the review found that PowerPoint rounds the advance of each
glyph to 1/8 pt before it breaks the lines. With that rounding, a model
gives every break of PowerPoint on pages 4, 6 and 7 of
`poi/ppt/br-com-diversas-palestras-nelson-20-20-temas-20-diversos-20-.ppt`.
On 2026-12-17 the maintainers approved a property of the layout that rounds
the advances in this way, which only `pptx` and `msppt` set.
