# D121. The configuration gives the language of a document

Status: Decided.

The language of a document picks the font of its CJK text, its
hyphenation and its line breaks. Many documents name no language, such as
a text file. `gutenberg/txt/pg24264.txt` of the review is in Chinese, and
it names its language only in the header of Project Gutenberg. Rounds 21
and 22 of the review found that a format cannot give such a document a
language without a change to the public API.

## The decision

The maintainers decided on 2026-12-24:

1. `ivy.Config` holds an optional language of the document, as a BCP 47
   tag, such as `zh` or `ja`. A program that knows the language gives it.
2. A format uses this language only when the document names no language
   of its own. A language that the document names wins.
3. Without it, a format keeps its own rule, as today.

The field and its comment go in `docs/API.md` before the code, as D11
asks.
