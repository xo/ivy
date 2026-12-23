# D120. A change can make a page worse when only a font is missing

Status: Decided.

A round of the review keeps a change only when it makes no document worse
against its reference. Some documents name a font that neither ivy nor the
reference machine has, such as `poi/rtf/cjklist24.rtf` in round 18. A rule
that is right can then make such a document worse, because the reference
draws another font than ivy.

The maintainers decided on 2026-12-23:

1. A change that follows the reference program can be merged when it
   makes a document worse only because a font that the document names is
   missing from ivy and from the reference machine.
2. The unit that makes the change shows that the font is the cause, for
   example with the same document and a font that both have.
3. The document goes into `docs/BACKLOG.md`, with the font and the score
   before and after the change.
