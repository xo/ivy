# D112. Word documents hyphenate with the patterns of TeX

Status: Decided. Amends D15.

D15 gives the layout no hyphenation, because a review does not need it
(D5). Word hyphenates a document that sets `w:autoHyphenation` in its
settings. ivy then breaks the lines of such a document in other places
than Word, and its pages drift from those of Word. On 2026-12-09 the review
found this in `poi/docx/stress004.docx`, `stress011.docx` and other Word
documents.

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
