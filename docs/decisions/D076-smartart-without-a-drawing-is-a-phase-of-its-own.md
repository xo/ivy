# D76. SmartArt without a drawing is a phase of its own

Status: Decided. Amended by D89.

A file of PowerPoint, Word or Excel keeps a drawing of each SmartArt in a
part `dsp:drawing`, and ivy draws that part. A file that another program
writes can hold only the data model, the layout definition, the style and
the colors of the diagram. ivy then leaves the diagram out. Question 33
asked whether ivy must lay out such a diagram. On 2026-11-29 five pptx files
of the review were such files, and four of them were among the ten worst
pptx files, such as `libreoffice/pptx/smartart-font-size.pptx` at 55.8
against PowerPoint.

## The decision

The maintainers decided on 2026-11-29 that ivy lays out SmartArt that has
no drawing, as a phase of its own, phase 9 of `docs/PLAN.md`.

1. The layout follows ECMA-376 Part 1, 21.4: the algorithms `lin`,
   `snake`, `pyra`, `cycle`, `hierChild`, `hierRoot`, `tx`, `sp`, `conn`
   and `composite`, and the constraints, the rules, the variables and the
   shapes of a layout definition.
2. ivy reads the layout definition from the part of the file
   (`diagrams/layoutN.xml`). A file that names a built-in layout without
   the part gets the diagram left out, as today, until a later decision.
3. The drawing of a file still wins. ivy lays out a diagram only when its
   drawing is missing or empty, such as the 24 empty drawings of
   `poi/pptx/stress022.pptx`.
4. The layout is a package of its own under `internal/`, which
   `internal/drawingml` calls. It gives the shapes of the diagram as the
   shapes of a drawing, so the code that draws a drawing draws them.
5. The style and the colors of the diagram (`dgm:styleDef`,
   `dgm:colorsDef`) give the fills, the lines and the text of the shapes.

Question 33 is answered.
