# D112. Word documents hyphenate with the patterns of TeX

Status: Decided. Amends D15.

D15 gives the layout no hyphenation, because a review does not need it
(D5). Word hyphenates a document that sets `w:autoHyphenation` in its
settings. ivy then breaks the lines of such a document in other places
than Word, and its pages drift from those of Word. In the review,
`libreoffice/docx/tdf160518-allow-hyphenation-at-track-bottom.docx` gives 3
pages where Word gives 2, because Word hyphenates its lines.

ivy already holds the hyphenation patterns of TeX, in
`latex/internal/hyphenation`, a copy of go-typeset under BSD-3-Clause
(D62).

## The decision

The maintainers decided on 2026-12-14:

1. The layout hyphenates text whose `hyphens` is `auto`, with the patterns
   of TeX for the language of the text. Text in a language that has no
   patterns is not hyphenated.
2. `docx` gives `hyphens: auto` to the text of a document that sets
   `w:autoHyphenation`, with the limits of the document, such as
   `w:hyphenationZone` and `w:consecutiveHyphenLimit`, where the layout has
   a property for them. `msdoc` and `rtf` can do the same for their own
   settings of hyphenation.
3. The patterns move from `latex/internal/hyphenation` to
   `internal/hyphenation`, so that the layout and the LaTeX engine share
   one copy.

Word has its own rules of hyphenation, so the lines of ivy come closer to
those of Word but do not match them.

Round 14 of the review built the decision, and the maintainers added on
2026-12-14:

4. Every variety of English, such as en-GB and en-CA, takes the American
   patterns.
5. In a document that turns hyphenation on, text with no language takes
   en-US, as Word on the Windows VM does.
6. The patterns of German, Hungarian, Dutch, Russian and Slovak come from
   hyph-utf8. Hard rule 6 holds: a file whose only license is GPL, LGPL or
   AGPL is not copied. The files of German, Dutch and Slovak are under
   MIT, and the file of Russian is under the LPPL. The file of Hungarian
   offers only MPL 1.1, GPL 2.0 or LGPL 2.1, so ivy does not hyphenate
   Hungarian.

On 2026-12-17 the maintainers chose that the text of Publisher also
hyphenates with these patterns, because Publisher hyphenates its columns.
Round 19 of the review built it in `pub` and `internal/drawingml`, with the
hyphenation zone of each story. Publisher never hyphenates a centered
paragraph, and the maintainers kept that rule on 2026-12-23.

Round 25 of the review gave the layout the properties
`-ivy-hyphenate-limit-lines` and `-ivy-hyphenate-caps`. `docx` sets them
from `w:consecutiveHyphenLimit` and `w:doNotHyphenateCaps`, as point 2
asks.
