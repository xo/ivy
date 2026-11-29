# D78. A fix that PDFium and pdf.js agree on can differ from hayro

Status: Decided. Amends D14.

`docs/UPSTREAM.md` says that a deliberate difference from the source of a
port is a decision of the maintainers. On 2026-11-29 commit 1ffe62d made two
such differences in the port of hayro:

1. A page that is a transparency group (`/Group` with `/S /Transparency`)
   draws in an isolated group. hayro draws onto a transparent pixmap, and
   ivy draws onto the target of the caller, which is often white. A blend
   mode such as Difference then blended with the white.
2. An array of four transfer functions (`/TR`) that holds the name
   `/Identity` keeps its other functions. hayro drops the whole array. This
   is a fault of hayro (the branch "TR" | "TR2" of `state.rs`).

MuPDF, PDFium and pdf.js draw both cases as ivy now does.

## The decision

The maintainers decided on 2026-11-29:

1. Both differences stay.
2. From now on, a fix of the port of hayro can differ from hayro without a
   new decision when PDFium and pdf.js draw the case as the fix does. The
   code holds a comment `Port:` that says how hayro differs and names the
   programs that agree, and a test shows the case.
3. Any other difference from hayro is still a decision of the maintainers.
4. ivy posts nothing to hayro (rule 13 of `AGENTS.md`).
