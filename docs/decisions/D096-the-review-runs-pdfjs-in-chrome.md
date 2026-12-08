# D96. The review runs pdf.js in Chrome

Status: Decided. Amends D80.

D78 lets a fix of the port of hayro differ from hayro when PDFium and
pdf.js agree with it. On 2026-12-09 the review ran pdf.js under node. There
pdf.js applies no transfer functions and no transfers of soft masks,
because its factory of filters for node gives none, so it could not judge
`pdfjs/pdf/perf-structure-transfer-functions.pdf`.

## The decision

The maintainers decided on 2026-12-09 that the review runs pdf.js inside
headless Chrome, which the test module already runs, so that its canvas
applies the transfer functions as in a browser.
