# D100. Word and Excel follow the SmartArt rule of PowerPoint

Status: Decided. Amends D89.

D89 follows PowerPoint, which lays out every diagram again from its data
model when it opens a file. The review has no stale diagram of Word or of
Excel to show what they do.

## The decision

The maintainers decided on 2026-12-09 that docx and xlsx follow the same
rule as pptx, as `internal/drawingml` already does, until a file shows
that Word or Excel does otherwise.
