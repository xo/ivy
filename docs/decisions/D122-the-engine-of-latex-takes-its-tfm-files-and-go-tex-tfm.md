# D122. The engine of LaTeX takes its TFM files and go-tex/tfm

Status: Decided.

`latex/internal/engine` is a copy of go-tex/engine (D62). The audit of the
upstreams of round 23 of the review, in
`~/.cache/ivy-ci/extra/upstream-audit.md`, found two changes of the engine
that need a decision before ivy takes them. Both come from the commit
`fc9135c790b6` of 2026-12-19:

1. The engine embeds 1.5 MB of TFM files in `fonts/tfm`. A TFM file holds
   the metrics of a font of TeX, and no outlines. `fonts/tfm/LICENSE.md`
   says that the Latin Modern TFM files are under the GUST Font License,
   which ivy already accepts (D62, D65). It says that the Computer Modern
   TFM files are under the license of Knuth, which TeX Live calls `knuth`.
   No decision of ivy covered the license of Knuth.
2. The engine requires `github.com/go-tex/tfm`, a reader of TFM files under
   the BSD-3-Clause license. A copy of it is an outside package (hard rule
   5). Its description says that it is pure Go, and nobody read its code
   yet.

## The decision

The maintainers decided on 2026-12-25:

1. ivy updates its copy of go-tex/engine to the newest commit of upstream,
   with the TFM files of `fonts/tfm` and their license file.
2. The maintainers accept the license of Knuth for the Computer Modern TFM
   files. The Latin Modern TFM files stay under the GUST Font License.
3. The maintainers approve go-tex/tfm as an outside package under hard rule
   5 and D7. ivy copies it into `internal/`, with its license. The unit that
   copies it first reads its code and makes sure that it is pure Go, as
   hard rule 5 asks.
4. The update follows `docs/UPSTREAM.md`, and it keeps the fixes of ivy in
   the copy, such as the fix of `parseTransform` (item 1 of "Left by phase
   8a" of `docs/BACKLOG.md`).

Round 24 of the review built the update, to go-tex/engine 9f199f370f3a.
The TFM files stay in `latex/internal/engine/fonts/tfm`, where upstream
keeps them, and not in the module fonts: they hold metrics, not glyphs.
The maintainers decided this on 2026-12-25. Round 24 kept the [h] floats
in the text, where upstream now takes them out as floats. On 2026-12-25
the maintainers decided that ivy follows upstream. Round 25 built it: the
float placer of the engine places an [h] float as upstream does, and the
code of ivy that set it in the text is gone.
