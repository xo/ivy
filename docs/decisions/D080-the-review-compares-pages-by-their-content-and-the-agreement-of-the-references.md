# D80. The review compares pages by their content and the agreement of the references

Status: Decided. Amends D69. Amended by D81. Amended by D96. Amended by D103. Amended by D106.

On 2026-11-29 the review of `test/cmd/review` scored a page with the mean
difference of the blurred gray images of ivy and of a reference. A page
scored its worst reference, and a document scored its worst page. The
review of 2026-11-29 showed five faults of this score:

1. One wrong reference ruled a page. MuPDF draws a blank page for
   `pdfjs/pdf/colorspace-cos.pdf`, where Chrome and Poppler agree with ivy,
   and the page scored 29.
2. A line that moves to the next page made each later page score high,
   although a person reads the document without a problem (D5).
3. The fonts and the antialiasing of each program gave each document a
   different floor of noise.
4. A small missing element, such as a border or a picture, scored low. A
   large fill with a slightly other color scored high.
5. The score did not name the class of a fault.

The maintainers asked the flagship models of OpenAI and Google how to
compare the pages and how to use several references. Both gave the same
design.

## The decision

The maintainers decided on 2026-11-29 that the review compares pages in
this way. The test module holds all of it (D13). The thresholds start at the
values below, and the review sets them from the pages of the corpus.

1. The references of a page agree first. With three or more references,
   the review measures the difference of each pair. A reference whose
   median difference to the others is more than 2.5 times the smallest
   median, and more than 2%, is an outlier. The review shows it, and it
   does not count. With two references that disagree, the page has a low
   confidence.
2. The references that count give a band for each pixel: the smallest and
   the largest value of the references, widened by one pixel (a 3 by 3
   erosion and dilation) and by a tolerance of the gray level. A pixel of
   ivy inside the band has no difference. With one reference, the widening
   alone gives the band.
3. A page has a vector of scores, not one score:
   - missing content and extra content, from the edge maps of ivy and of
     the references, with a distance transform: the mean distance from each
     edge of one image to the nearest edge of the other, capped at 10
     pixels. A connected element of the reference that ivy does not have
     counts at least a minimum area, so that a small missing border counts;
   - the shift of the text, from the words of ivy and of the reference
     aligned with Needleman-Wunsch: the words that are on another line or
     on another page;
   - the style: the difference of the colors of the areas that both images
     have, with the edges of a fault left out.
4. The pages of ivy and of a reference are aligned by their text and their
   ink before the review compares them, so a document whose page count
   differs compares each page of ivy with the page that holds its content.
5. Each page gets a class: pass, missing content, extra content, reflow,
   style, or mixed. A document shows the number of pages of each class and
   its worst page that has a high confidence.
6. The review keeps the score of today beside the new scores until the new
   scores have been compared with it on the whole corpus.
