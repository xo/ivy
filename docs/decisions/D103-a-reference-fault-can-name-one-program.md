# D103. A reference fault can name one program

Status: Decided. Amends D80. Amended by D108.

`test/review/reference-faults.tsv` records a fault of a reference (D80). A
row names a whole reference, such as `pdf`, which covers MuPDF, Chrome and
pdf.js together. On 2026-12-09 chain 53 of the review found that MuPDF
draws six documents wrong, and that these documents make most of the mean
of the kind pdf. Chrome and pdf.js draw them right, and ivy matches them.
A row cannot leave out MuPDF alone.

## The decision

The maintainers decided on 2026-12-09:

1. A row of `reference-faults.tsv` can name one program of a reference,
   such as `pdf/mupdf`.
2. The review then leaves out the score of that program for the document,
   and keeps the scores of the other programs of the reference.
3. A row that names a whole reference works as before.
