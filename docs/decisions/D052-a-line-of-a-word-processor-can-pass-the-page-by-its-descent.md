# D52. A line of a word processor can pass the page by its descent

Status: Decided.

Word and LibreOffice keep the last line of a page on the page when it
passes the bottom of the page by less than its descent. On page 3 of
`poi/docx/illustrative-cases.docx`, three short paragraphs after a table
pass the bottom by 1.9 points, and the descent of the last line is 2.4
points. The layout of WeasyPrint moves the last paragraph to the next page,
so the pages of ivy drift from the pages of Word. The maintainers asked on
2026-11-18 for a rule of the layout.

The maintainers decided:

1. The layout gets a property of its own, in `css_ivy.go`, that lets the
   last line of a page pass the bottom of the page by up to its descent,
   when the line has no text: an empty paragraph, or a paragraph of spaces.
   The property is off by default.
2. `docx`, `msdoc`, `odf` and `rtf` turn the property on for their
   documents. HTML, EPUB and the other formats of the web keep the rule of
   WeasyPrint.

The first build let every last line pass by its descent. Word moves a line
of text that passes the bottom by less than its descent: the heading
"Annemarie and Keith" on page 1 of `poi/docx/illustrative-cases.docx`, and a
line on page 2 of `poi/docx/drawing.docx`. So `drawing.docx` had 21 pages in
place of 20. On 2026-11-18 the maintainers limited the rule to lines without
text, and both documents then break their pages as Word does.

On 2026-12-23 the maintainers decided that an empty last paragraph follows
Word. Word moves an empty last paragraph to an earlier page than ivy does.
A round of the review first measures the rule on the Windows VM with test
files, and then changes the rule of point 1 to the rule of Word.

Round 21 of the review measured the rule with 83 test files in Word on
the Windows VM. Each file fills a Letter page with lines of exactly 14
points and ends with a last paragraph whose line ends from 2.2 points
above to 15.8 points below the bottom of the page. Word gives every last
line the same rule, with or
without text: the line stays on the page only when it fits, with less than
0.15 points of tolerance. An empty paragraph, a paragraph of spaces and a
paragraph of text move at the same point, also after a table. The descent
of point 1 does not exist in Word.

Word also leaves the spaces and the tabs out of the height of a line in
the mode of Word 2003, so a paragraph of only spaces and tabs takes the
height of its paragraph mark. On page 3 of
`poi/docx/illustrative-cases.docx`, the paragraph of spaces and tabs of 11
points after the table is 9.2 points high in Word, the height of its mark
of 8 points. That is why its three paragraphs fit on the page, and not the
descent. So `docx` does not turn on the property of point 1 any more. It
leaves the spaces and the tabs at the end of a line out of its height in
every mode of Word, and it gives a paragraph of only spaces and tabs the
font of its mark, as an empty paragraph has. `illustrative-cases.docx` keeps its 4 pages and
`drawing.docx` its 20 pages. `msdoc`, `rtf` and `odf` keep the property
until their documents are measured.
