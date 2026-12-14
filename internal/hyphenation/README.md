# hyphenation

This folder is a copy of
[github.com/go-typeset/hyphenation](https://github.com/go-typeset/hyphenation)
at the commit `d9d3c0ca2e61e69ca9fa7252ec732164d6b6e436`, the tag `v1.0.1`,
under the BSD-3-Clause license in `LICENSE` (D7, D62). The rules for a copy
are in [`docs/UPSTREAM.md`](../../docs/UPSTREAM.md).

It is the algorithm of Liang, which finds where a hyphen can fall in a word.
Two packages call it (D112):

1. The engine of TeX in `latex/internal/engine` calls it through `libs.go`
   of the engine, with the patterns that the engine loads.
2. The layout in `internal/layout` calls it for the text whose `hyphens`
   is `auto`, through `ForLanguage`, with the patterns of the language of
   the text.

## The files

The folder holds each Go file of the root of upstream, with its tests, with
the same names. The copy leaves out `README.md`, `renovate.json` and
`c.out`. Upstream holds no file of patterns.

The files of ivy start with `ivy_`. An update of the copy keeps them:

| File | What it holds |
| --- | --- |
| `ivy_patterns.go` | `EnglishUS`, the patterns of `hyph_en_us_patterns.txt`, the files `hyph-*.tex`, and `ForLanguage`, which gives the `Dictionary` of a language: its patterns and its exceptions |
| `ivy_patterns_test.go` | the tests of `ivy_patterns.go` |
| `hyph_en_us_patterns.txt` | the patterns of American English of the hyph-utf8 package (hyph-en-us, ushyphmax.tex), which came with the copy of go-tex/engine. Its notice allows a copy and a change of the file, with the notice |

## The patterns of hyph-utf8

The folder also holds files of the hyph-utf8 package, from
[github.com/hyphenation/tex-hyphen](https://github.com/hyphenation/tex-hyphen)
at the commit `5684c0f51c0b81133db2efbe60a408b4155a3ff5`, in the folder
`hyph-utf8/tex/generic/hyph-utf8/patterns/tex` (D112). The files have no
change. Each one holds its notice and its license at its top.
`NOTICE-hyph-utf8.txt` repeats them, and `LPPL-1.3c.txt` holds the text of
the LaTeX Project Public License.

| File | Language | Tags of `ForLanguage` | License |
| --- | --- | --- | --- |
| `hyph-de-1996.tex` | German, reformed spelling | `de`, `de-DE`, `de-AT`, `de-CH` and each other `de-` tag | MIT |
| `hyph-nl.tex` | Dutch | `nl`, `nl-NL`, `nl-BE` and each other `nl-` tag | MIT |
| `hyph-ru.tex` | Russian | `ru` and each `ru-` tag | LPPL 1.2 or later. ivy takes 1.3c |
| `hyph-sk.tex` | Slovak | `sk` and each `sk-` tag | MIT |

ivy does not hold the patterns of Hungarian, `hyph-hu.tex`. Their license
is MPL 1.1, GPL 2.0 or LGPL 2.1, and hard rule 6 of `AGENTS.md` forbids
the GPL and the LGPL.

`parseTeX` reads the patterns of `\patterns{...}` and the exceptions of
`\hyphenation{...}`. A dictionary loads on its first use. The German file,
the largest, loads in about 10 ms.

## The changes

Each file of upstream opens with a line that names the file and the commit.
The copy has no other change.
