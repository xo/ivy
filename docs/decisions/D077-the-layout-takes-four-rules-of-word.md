# D77. The layout takes four rules of Word

Status: Decided. Amended by D116.

The review of 2026-11-29 found four ways in which Word lays out text that
the layout of ivy cannot express. Each one moves the lines and the pages of
documents of `docx`, `doc` and `rtf` away from Word:

1. Word fits 0.3 to 1.2% more text on a justified line than the advances of
   the font allow. It shrinks the spaces between the words of the line. A
   line of Arial of 351.8 points fits in 347.55 points in
   `libreoffice/docx/tdf130088.docx`.
2. A line of an exact height (a negative `\sl` of RTF, or the rule "exact"
   of Word) keeps that height in Word when its runs mix font sizes. In ivy
   it grows.
3. Word 97 never breaks a line after "/" (`poi/doc/53379.doc`).
4. Word justifies a line that ends in a break of text wrapping (`w:br`),
   unless the document sets `doNotExpandShiftReturn` (`poi/docx/bug65649.docx`).

## The decision

The maintainers decided on 2026-11-29 that the layout takes all four rules,
as properties that only the formats of Word set:

1. A property gives the largest part by which the layout can shrink the
   spaces of a justified line before it breaks the line earlier. The
   formats of Word set the value that the review measures against Word.
2. A property gives a line an exact height, which the runs of the line do
   not change.
3. A property selects the line breaks of Word 97, which do not break after
   "/".
4. A property justifies a line that ends in a forced break, but not the
   last line of the paragraph.

Each property starts with `-ivy-`, as the other properties of the layout
that CSS does not have. A document of HTML or of an ebook does not set them,
so its lines do not change.
