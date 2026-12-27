# D78. A fix that PDFium and pdf.js agree on can differ from hayro

Status: Decided. Amends D14. Amended by D129.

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

On 2026-12-23 the maintainers decided that the edges of images follow
Chrome and pdf.js. Round 20 of the review found a seam between the images of
`pdf/a1-plans.pdf`, because ivy covers the edges of an image as hayro does.
Chrome and pdf.js cover them in another way, and point 2 of this decision
covers the fix.

Round 21 of the review measured the seam again on 2026-12-23, at column 528
of the page at 96 dots for each inch. ivy draws the seam 0.217 lighter and
pdf.js 0.209 lighter. Chrome draws it 0.392 darker and MuPDF 0.517 darker. No
reference draws no seam, and Chrome and pdf.js do not agree. On 2026-12-24
the maintainers decided that ivy keeps the edges of the images as pdf.js
draws them, so the seam of `a1-plans.pdf` does not change.

Round 22 of the review found that MuPDF and PDFium smooth an image that a
page enlarges by about 1.2 times, and ivy and pdf.js take the nearest
pixel. This gives `perf-images-inline.pdf` 5.66 and
`perf-images-repeated.pdf` 5.43 in the review. On 2026-12-25 the
maintainers answered question 40: ivy keeps drawing a small enlargement of
an image as pdf.js does, with the nearest pixel. MuPDF and PDFium alone do
not change point 2 of this decision.
