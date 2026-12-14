# D108. The worst score falls back to Chrome when MuPDF is wrong

Status: Decided. Amends D103.

D103 lets a row of `test/review/reference-faults.tsv` name one program of a
reference, such as `pdf/mupdf`. The review then leaves out the score of
that program. The worst score of a PDF document comes only from MuPDF, the
first program of the reference `pdf`. On 2026-12-14 unit c60 of the review
recorded seven PDF documents that MuPDF draws wrong. Those documents then
had no worst score, so the mean of the kind pdf left them out.

## The decision

The maintainers decided on 2026-12-14:

1. When a row of `reference-faults.tsv` leaves out MuPDF on a page of a PDF
   document, the worst score of that page comes from Chrome.
2. In every other case, Chrome stays out of the worst score, as before.
3. When Chrome is also left out or has no page, the page has no worst
   score.
