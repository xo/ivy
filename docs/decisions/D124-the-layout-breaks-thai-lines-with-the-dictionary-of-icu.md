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

The dictionary is not built in yet. It is work for round 24 of the review.
