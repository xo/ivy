# D85. msdoc draws the borders of paragraphs

Status: Decided.

The export of Word to PDF draws no paragraph border in the 5 files of the
corpus that set one (`poi/doc/n325936.doc`, `fancy-foot.doc`,
`pictures-escher.doc`, `tdf36711-inline-frames.doc` and
`poi/doc/20-force-on-a-current-s00.doc`). On 2026-11-29 a chain of the
review wrote the borders and took them out again, because they made the
scores against the export worse.

## The decision

The maintainers decided on 2026-11-30 that msdoc draws the borders that a
file sets on its paragraphs (`sprmPBrcTop80` and the others), with the
border between paragraphs of the same borders, as Word shows them on the
screen. The review adds a file with paragraph borders and a reference of
Word, to find why the export leaves them out.
