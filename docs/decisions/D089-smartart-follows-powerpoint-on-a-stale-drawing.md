# D89. SmartArt follows PowerPoint on a stale drawing

Status: Decided. Amends D76. Amended by D100.

D76 point 3 says that the drawing that a file keeps of a SmartArt wins, and
that ivy lays out a diagram only when its drawing is missing or empty.
PowerPoint lays a diagram out again from its data model when the drawing is
stale, as `libreoffice/pptx/smartart-hprocess9-four-nodes.pptx` shows
(25.5 on 2026-12-08).

## The decision

The maintainers decided on 2026-12-08 that ivy follows what PowerPoint does:
it lays out a diagram again when PowerPoint does, and keeps the drawing when
PowerPoint keeps it. The work finds the rule of PowerPoint from the files of
the corpus and from files made for the test, such as a drawing that does
not match the number of nodes of its data model, and records the rule in
`internal/smartart`.
