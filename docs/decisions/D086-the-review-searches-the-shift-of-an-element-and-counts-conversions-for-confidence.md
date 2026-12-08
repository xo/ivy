# D86. The review searches the shift of an element, and counts conversions for confidence

Status: Decided. Amends D81. Amended by D93.

D81 gave the review the class "moved", which pairs a missing element and an
extra element of the same shape. On 2026-12-02 it paired only 7 pages of
2741. Most elements move by less than their own size, such as a title 7
pixels to the left, and leave edges of other shapes at their two ends, so a
match of shapes cannot pair them.

## The decision

The maintainers decided on 2026-12-02:

1. The review searches the shift of an element on the map of distances, up
   to a small limit, such as 12 pixels. A shift pairs a missing element
   and an extra element only when their text agrees, where the text is
   known, so a missing word stays missing.
2. A page whose faults are all moved words or moved elements is in the
   class reflow, not mixed.
3. A page has a high confidence only when two conversions agree. Two
   programs that draw one PDF, such as MuPDF and Chrome on the export of
   Office, give a medium confidence.
