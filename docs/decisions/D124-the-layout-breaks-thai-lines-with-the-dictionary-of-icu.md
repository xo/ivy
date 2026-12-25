# D124. The layout breaks Thai lines with the dictionary of ICU

Status: Decided.

Thai text puts no space between its words. A layout must know the words to
break a line of Thai between two words. The layout of ivy has no list of
Thai words, so it does not know where a Thai word ends. The review shows it in
`fbreaderj/fb2/minihelp.th.fb2` (item 59 of the visual review in
`docs/BACKLOG.md`, and round 23 of the review).

Two sources of Thai words exist:

1. libthai, under the LGPL. Hard rule 6 keeps it out of ivy.
2. `thaidict`, the Thai dictionary of ICU, under the Unicode-3.0 license.
   The license is permissive.

## The decision

The maintainers decided on 2026-12-25:

1. ivy copies the dictionary `thaidict` of ICU into `internal/`, with its
   license, under D7.
2. The layout breaks the lines of Thai text between the words of the
   dictionary.
3. libthai stays out of ivy (hard rule 6).

Round 25 of the review built the decision. `internal/thaidict` holds
`thaidict.txt` of ICU 79.1, at the commit
`ddc6b66926bfac6036144ca9902992a0d6d50af9`, with the license of ICU. The
program embeds the words in a packed form of 60135 bytes. The layout breaks
a run of Thai between the words that the rules of ThaiBreakEngine of ICU
find with the dictionary. The breaks are the same as those of ICU 78.3 in
Node.js for the Thai text of `fbreaderj/fb2/minihelp.th.fb2`.
