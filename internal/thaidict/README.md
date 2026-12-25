# thaidict

This folder holds `thaidict`, the Thai dictionary of
[ICU](https://github.com/unicode-org/icu), and the code that finds the
words of Thai text with it (D124). Thai puts no space between its words, so
the layout of `internal/layout` must know the words to break a line of Thai
between two words.

The dictionary comes from ICU at the commit
`ddc6b66926bfac6036144ca9902992a0d6d50af9`, the tag `release-79.1`. It is
under the Unicode License v3 (Unicode-3.0) in `LICENSE`, which is the file
`LICENSE` of the root of ICU, byte for byte (D7, D124). The dictionary is a
copy, and `breaks.go` is a port, so the row of ICU in
`docs/upstream/upstreams.tsv` has the kind `port`, with its ledger in
`docs/upstream/icu-thaidict.tsv`. The rules for a copy and a port are in
[`docs/UPSTREAM.md`](../../docs/UPSTREAM.md).

## The files

| File | What it holds |
| --- | --- |
| `thaidict.txt` | `icu4c/source/data/brkitr/dictionaries/thaidict.txt` of ICU, with no change: 26384 Thai words, one on each line |
| `LICENSE` | the license of ICU |
| `words.bin` | the words of `thaidict.txt` in the form that the package embeds. `go generate ./internal/thaidict` writes it again from `thaidict.txt` |
| `dict.go` | the package: `words.bin`, how it unpacks, and the search for the words at the start of a text, as `BytesDictionaryMatcher::matches` of ICU does |
| `breaks.go` | `Breaks`, a port of `ThaiBreakEngine` and `PossibleWord` of `icu4c/source/common/dictbe.cpp` of ICU at the same commit |
| `thaidict_test.go` | the tests, and `pack` and the test that write `words.bin` |

## The size

The program embeds only `words.bin`, not `thaidict.txt`. In `words.bin`
each Thai character is one byte, the code point minus U+0E00, as ICU stores
the dictionary. Each word starts with a byte of 0x80 or more that holds the
number of bytes that it shares with the word before it. DEFLATE then
compresses the words. The file is 60135 bytes, where `thaidict.txt` is
493054 bytes. The package unpacks it the first time that a text holds Thai,
into about 260 KB of memory.

## The breaks

`Breaks` finds each run of the Thai characters of the class SA of UAX #14,
U+0E01 to U+0E3A and U+0E40 to U+0E4E. It divides a run of more than 4
characters into words as `ThaiBreakEngine::divideUpDictionaryRange` does:

1. It takes the longest word at the position that a second word follows,
   and a third word after that if it can.
2. It joins a text that no word matches to the word before it, when that
   word is shorter than 3 characters, and finds the next position where a
   word can start with the sets of characters of ICU.
3. It never breaks before a combining mark, and it keeps PAIYANNOI and
   MAIYAMOK with the word before them.

On 2026-12-25 the breaks are the same as the word breaks of ICU 78.3, which
Node.js gives through `Intl.Segmenter`, for the Thai text of
`fbreaderj/fb2/minihelp.th.fb2` and for 20000 texts of random words and
characters. They differ only for a text that starts with a combining mark,
which the rules of ICU split before the dictionary sees it.
