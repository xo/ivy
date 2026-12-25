# D125. A limit counts each use of an object

Status: Decided.

Hard rule 10 and D5 say that a file must never crash ivy or make it hang,
and that each decoder takes its limits from `ivy.Config`. The robustness
audit of round 23 of the review, in
`~/.cache/ivy-ci/extra/robustness-audit.md`, found small files that get
past these limits. Its findings 6 to 24 are files that use one object many
times, or that make a decoder copy an object for each use. Examples are a
metafile that draws one image many times, PICT opcodes that repeat a
region or a polygon, and the shapes of Visio and Publisher that many
places use. In these findings, a decoder counts an object against
`MaxObjects` and `MaxMemory` once when it stores it, or not at all. It does
not count the uses. A small file
can then make ivy use all the memory or hang.

The LaTeX engine has limits of its own: its steps of expansion, the size
of a paragraph, its token lists and its control sequences.
`latex/latex.go` gives the engine `MaxPages` from `MaxObjects`, and since
round 23 `MaxDepth` for the depth of the nested input files. For the other
limits, the engine keeps its own values, and the context stops a run.

## The decision

The maintainers decided on 2026-12-25:

1. A limit counts each use of an object, not each object stored. When a
   file uses one object many times, each use counts against `MaxObjects`
   and `MaxMemory` of `ivy.Config`. This covers findings 6 to 24 of the
   audit.
2. The LaTeX engine takes its limits from `ivy.Config`. Its steps, its
   token lists and its control sequences count against `MaxObjects`. The
   sizes in bytes, such as the size of a paragraph, count against
   `MaxMemory`. `MaxDepth` already bounds the nested input files.
3. The public API does not change.

Round 24 of the review built the rule for findings 6 to 24 of the
robustness audit, except the loop over `odraw.Data` of `msdoc`, which
`docs/BACKLOG.md` lists.
