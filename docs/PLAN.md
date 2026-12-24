# ivy Plan

This document holds the plan of ivy: its purpose, its scope, its
architecture, its testing, its phases and its open questions. The decisions
are in [`decisions/`](decisions/README.md). The design of the API is in
[`API.md`](API.md). The survey of the formats, with the estimates, is in
[`FORMATS.md`](FORMATS.md).

## Status

On 2026-11-17 phases 1 to 6 are done. The root package holds the document
API of `API.md`, the display list and the fonts of D10 hold the drawing of a
page description, and XPS renders, as the section of phase 2 below says. PDF
renders, as the section of phase 3 says. The layout of HTML and CSS puts the
ebooks on pages, as the section of phase 4 says. The Office formats give
their pages, as the section of phase 5 says, and DjVu gives its pages, as
the section of phase 6 says. Phase 7 was done on 2026-11-21: `pdf/pdfenc`
writes the pages of a document as a PDF file, with the text that a reader
can search and copy, the links and the outline (D58). Phases 8a and 8b were
done on 2026-11-21: the package `latex` sets LaTeX and plain TeX (D62, D65).
On 2026-11-25 part of phase 8d came: `internal/formula` draws the equations
of Office Math, MathML and OpenDocument with `texmath` of okage. These
formats open, as the section of phase 1 below says:
OpenDocument, Word, Excel and PowerPoint in Office Open XML, iWork,
OpenRaster, Krita, PostScript and EPS, the RAW files of cameras, comic book
archives in zip and in tar, and Photoshop. The maintainers decided D1 to D15,
and the decisions were consolidated before the first commit (D4). The work
that phase 1 left is in `BACKLOG.md`. The open questions are at the end of
this document.

## Purpose

ivy decodes, renders and encodes the file formats that a program shows as
images, in pure Go (D1). iv is the first program that uses it. For many of
these formats, iv runs an outside program or links a library through cgo
today. Each one is a dependency that a person must install, and the outside
programs are slow to start:

| Decoder of iv | What it uses | Formats | The package of ivy that replaces it |
| --- | --- | --- | --- |
| `calibre` | `ebook-convert`, about 1.5 seconds for each book | EPUB, MOBI, AZW, AZW3, FictionBook | `epub`, `mobi`, `fb2`, and the other ebooks |
| `gxps` | `xpstopng`, about 300 ms for each page | XPS, OpenXPS | `xps` |
| `libreoffice` | `soffice`, a second or more | the Office formats, RTF, CSV, Publisher, Visio, WordPerfect | `docx`, `xlsx`, `pptx`, `odf`, `rtf`, `msdoc`, `msxls`, `msppt`, and the previews |
| `vips-pdf` and `poppler` | libvips through cgo, then `pdftoppm` | PDF, with its password | `pdf` |
| `psd` | `oov/psd` in Go, then libvips | Photoshop | `psd` |
| `blitz` | the Rust engine Blitz through cgo | HTML, Markdown and text | `html`, `markdown`, `text`, once the layout exists |

ivy also adds formats that iv does not show today: PostScript, EPS, Adobe
Illustrator, DjVu, EMF, WMF, OpenRaster, Krita, iWork, camera RAW, and the
icons of disk images, applications and packages. `FORMATS.md` lists each
one.

A rendering is good enough when a person can review the document with it
(D5). ivy is not a replacement for the program that made a document.

## Scope

In scope:

1. Each format in `FORMATS.md` that is not in the long tail, in the order of
   the phases below.
2. The files that a password protects, for each format with a public method
   of encryption (D12).
3. The DRM that ivy can decode, as D12 says. The DRM that needs a key is in a
   module of its own.

Later, as D1 says: an encoder, when a program needs one, and each format of
the long tail, when a user asks for it.

Out of scope:

1. Editing a document, filling in a form, and selecting or searching text.
2. Exact fidelity to the program that made a document (D5).
3. The formats that iv decodes already and keeps: the images that the
   standard library of Go and libvips decode, fonts, the icons of a Windows
   executable, and the cover art of audio and video.

## Architecture

### The repositories

ivy decodes. okage draws, and magic identifies and decompresses (D8). A
program finds the type of a file with magic, opens it with the package of ivy
for that type, and gets pages that draw with okage:

```text
bytes ──> magic ──> mime type ──> ivy/<format> ──> document ──> page ──> okage.Pixmap
```

ivy reuses the parsers, the fonts and the geometry of okage, and the
decompression of magic, before it ports or copies code (D7). The work that
ivy needs from okage and from magic is in [`BACKLOG.md`](BACKLOG.md), under
the name of each repository.

### The packages and the API

D6 puts each decoder and each encoder in a package of its own, and D10 puts
the shared layers in `internal/`. [`API.md`](API.md) holds the expected
layout of the packages, the document API of D11, and an example of how iv
uses it.

### The display list

The display list is the form of a page description (D10). Its commands
follow the operators of PDF, because PDF is the largest format that uses it
and the others reduce to a subset of PDF:

1. Save and restore the state, and set the transform.
2. Fill and stroke a path, with a color, a gradient, a shading or a pattern.
3. Clip with a path.
4. Draw an image, with a mask.
5. Draw a run of glyphs from a font of the font layer.
6. Begin and end a group, with its opacity, its blend mode and its soft mask.

The device that draws with okage is the main device. The `Device` of
hayro-interpret is the model for it (D14). The layout draws its pages through
the same device (D15).

### The layout

A flow of text becomes HTML and CSS, and the layout puts it on pages (D10).
EPUB, the HTML of MOBI and CHM, FictionBook, Markdown, HTML, text, Word,
OpenDocument Text and RTF go through it. Each one converts its own structure
into HTML, with a style sheet that sets the default fonts and the page size.

The layout is a port of the layout of WeasyPrint (D15). It paginates with
`@page`. It parses XML, HTML and CSS with the parsers of okage, and it shapes
text with the text API of okage, on the copy of go-text in okage (D7, D28). Where a parser of okage
lacks something, the work goes to okage (D8).

### Go 1.27

D9 says that ivy uses generics and the features of Go 1.27 where they help.
The hot loops that are candidates for SIMD are the conversions of color
spaces, the planar channels of PSD, and the inverse wavelet transforms of
DjVu and JPEG 2000. Each SIMD path keeps a scalar path, and the two agree
within the tolerance of a review (D9).

## Testing plan

1. Each package has unit tests with small files in its `testdata/`. Git does
   not change them (`.gitattributes`).
2. Each decoder has a fuzz test of Go, and runs under the limits of its
   configuration (D5).
3. A test of each format package lists its imports with `go list -deps`, and
   fails if it links a package that it does not need (D6).
4. A test of each SIMD loop compares it with its scalar path (D9).
5. The test module compares ivy with the oracles within a tolerance. The
   corpus comes from the sources that ivy ports, such as the test files of
   hayro. A maintainer runs it by hand, and CI does not run it (D13).
6. `docs_test.go` and `skills_test.go` hold the setup of D2, as in the other
   `xo` repositories.

## Phases

The order comes from the survey in `FORMATS.md`. Each phase gives iv a
result that it can use. The estimates are the survey estimates, in months of
work for one engineer with coding agents. The phases and the track of the
containers add up to the 41 to 59 months of the core in `FORMATS.md`.

### Phase 0. The plan and the rules

This document, the design of the API, the decisions, the survey and the
setup of D2. Phase 0 ends when this plan is committed.

### Phase 1. The harness and the previews (3 to 4 months, done)

The root package of `API.md`, `docs_test.go`, `skills_test.go`, a test of
the imports of D6, the CI workflow and the test module. Then the previews of
D11 that are PNG, JPEG or TIFF: OpenDocument, Office Open XML, iWork,
OpenRaster, Krita, the TIFF and EPSI previews of EPS, camera RAW, and the
comic book archives in zip and in tar. PSD, with the 16-bit files fixed. A
preview in EMF or WMF waits for phase 5, and CBR and CB7 wait for the
approval of their outside packages (D6, D7).

Phase 1 delivered these packages, on 2026-11-16:

| Package | What a document gives |
| --- | --- |
| `odf` | the thumbnail of an OpenDocument file |
| `docx`, `xlsx`, `pptx` | the thumbnail of an Office Open XML file, in PNG, JPEG or GIF |
| `iwork` | the previews of Pages, Keynote and Numbers |
| `ora` | the merged image of OpenRaster and Krita as one page, the thumbnail, and `image.Decode` |
| `ps` | the TIFF preview of DOS EPS, the EPSI preview, and the DSC comments |
| `camera` | the JPEG images of CR2, CR3, NEF, ARW, DNG, ORF, RW2, PEF, SRW and RAF, the make, the model and the date, and `image.Decode` for the formats with a magic of their own |
| `comic` | each image of a CBZ or a CBT file as a page, and the first page as the cover |
| `psd` | the image of PSD and PSB as one page, the layers of a file without a merged image, the thumbnail, and `image.Decode` |

The test module compares `psd` with ImageMagick. iv can now drop `oov/psd`.
That change is work for iv, in `BACKLOG.md`.

### The containers with icons (7 to 10 months, beside the phases)

DMG, IPA, APK, MSI, the macOS applications and installers, the Linux
packages, the disc images and the other containers of `FORMATS.md`. Most of
them depend only on the root package, so this work can run beside any
phase, after phase 1. DMG comes first, because the maintainers named it. It
waits for LZFSE and ADC in magic (D8). An icon of APK in vector XML waits for
the display list of phase 2.

### Phase 2. The display list, the fonts and XPS (3.5 to 5 months, done)

`internal/display`, the okage device, the first part of `internal/font`, and
`xps`. iv can drop `xpstopng`.

Phase 2 delivered these packages, on 2026-11-16:

| Package | What it holds |
| --- | --- |
| `internal/display` | the `Device` of the display list, a `List` that records it, and the device that draws with okage, with its clips and its groups |
| `internal/font` | the fonts of go-text: the map from characters to glyphs, the advances, and the outlines |
| `xps` | XPS and OpenXPS: each page, the thumbnail, and the core properties |

`xps` reads its parts with `roxmltree` of okage, which phase 2 made public in
okage (okage D47). Its pages match `xpstopng` within the tolerance of a
review in the test module. A VisualBrush, an OpacityMask, a sideways run of
glyphs and an image in JPEG XR are left out, and their page returns an
`*ivy.PartialError`.

### Phase 3. PDF (6.5 to 10 months, done)

The port of hayro onto the display list, with its encryption, its fonts, its
image decoders and moxcms (D14). Illustrator files that are compatible with
PDF. iv drops libvips and `pdftoppm` for PDF.

Phase 3 delivered these packages, on 2026-11-16:

| Package | What it holds |
| --- | --- |
| `pdf` | PDF and Illustrator compatible with PDF: each page, the thumbnails, the document information and the password (D12) |
| `internal/hayro/syntax`, `postscript`, `cmap`, `pdffont`, `interpret` | the ports of hayro-syntax, hayro-postscript, hayro-cmap, hayro-font and hayro-interpret (D16) |
| `internal/hayro/render` | the port of the crate hayro, which draws onto the display list (D20) |
| `internal/hayro/kurboext` | the parts of kurbo that the port needs and that okage does not port |
| `internal/ccitt`, `internal/jbig2`, `internal/jpeg2000` | the ports of hayro-ccitt, hayro-jbig2 and hayro-jpeg2000 (D17) |
| `internal/moxcms` | the subset of moxcms that hayro uses (D16) |

On 2026-11-17 the ports of hayro moved from `pdf/internal/` to
`internal/hayro/`, so that the interpreter of PostScript uses them too (D29).

`internal/display` grew groups with a blend mode and a soft mask, images that
a transform places, and image masks. `pdffont` reads TrueType and CFF with
go-text, and it does not hint glyphs (D19). The pages match the pages of hayro within a
mean difference of 1.5. pdftoppm draws 11 of the 63 test pages in another
way, and the other pages match pdftoppm within the tolerance of a review in
the test module. The work that is left is under "Left by phase 3" in
`BACKLOG.md`.

### Phase 4. The layout and the ebooks (8 to 10.5 months, done)

`internal/layout`, the port of WeasyPrint (D15), and the work in okage that
it needs. Then EPUB, FictionBook, Markdown, HTML and text, then MOBI, AZW3,
AZW4 and CHM. MOBI and CHM wait for their decompression in magic (D8). iv
drops `ebook-convert` and `blitz`.

Phase 4 delivered these packages, on 2026-11-16:

| Package | What it holds |
| --- | --- |
| `epub` | EPUB 2, EPUB 3 and kepub: the pages, the cover and the metadata. It undoes the obfuscation of fonts |
| `mobi` | MOBI, PRC, AZW and AZW3 through the layout, and AZW4 through `pdf`: the pages, the cover and the metadata |
| `fb2` | FictionBook 2, as XML or in a zip archive: the pages, the cover and the metadata |
| `chm` | Compiled HTML Help: the pages, the title and the language |
| `html` | HTML and HTMLZ: the pages, the cover of an HTMLZ file and the metadata |
| `text` | text and TXTZ: the pages, the cover of a TXTZ file and the metadata of a TXTZ file |
| `markdown` | Markdown, with the extensions of GitHub, footnotes and definition lists: the pages and the title |
| `internal/layout` | the port of the cascade, the boxes, the text, the layout, the drawing and the stacking of WeasyPrint 70.0, and the book that puts a whole ebook on pages (D15, D21) |
| `internal/ebook`, `internal/memfs`, `internal/charset` | the code that the ebooks share, a file system in memory, and the encodings of the Encoding Standard |
| `internal/goldmark` | the copy of goldmark (D7, D21) |

okage holds the parsers that the layout needs: a port of tinyhtml5 (okage
D49), ports of tinycss2 and cssselect2 (okage D50), and the readers of
WOFF, WOFF2 and EOT (okage D51). magic holds the decoders of PalmDoc,
HUFF/CDIC and LZX (magic D61). The layout shapes text with go-text
directly, because the text API of okage does not give the clusters that
the breaks of the lines need. The layout puts a page on the display list,
and okage draws it. A book lays out its documents only as far as the page
that a program asks for.

The port runs 1333 of the test functions of WeasyPrint, and 1271 of them
pass. The skipped tests need hyphenation, color glyphs, profiles of CMYK,
small capitals in the test fonts, or the PDF file of upstream. The pages
of an EPUB file match the pages of calibre within the tolerance of a
review in the test module. The work that is left is under "Left by phase 4"
in `BACKLOG.md` and under "Open problems" in `internal/layout/README.md`.

### Phase 5. The Office formats (11 to 18 months, done)

EMF and WMF, then the slides, the documents, the spreadsheets, RTF, the
previews and the text of the binary formats, and the encryption of
MS-OFFCRYPTO and OpenDocument. iv drops `soffice`. D24 holds the choices:
a copy of gowemf for EMF and WMF, a public reader of Compound Files in
magic, a module of fonts with the metrics of the Office fonts, the preset
shapes of ECMA-376, Blowfish from `golang.org/x/crypto`, charts with zuzu
(which D27 replaced with charts that ivy draws itself),
and every sheet of a spreadsheet.

Phase 5 delivered these packages, on 2026-11-17:

| Package | What it holds |
| --- | --- |
| `emf` | EMF, EMF+ and WMF, also compressed |
| `docx`, `odf`, `rtf` | the pages of Word, OpenDocument text and RTF, through the layout |
| `xlsx`, `odf`, `csv` | every sheet of Excel and OpenDocument, and CSV, as tables on pages |
| `pptx`, `odf` | one page for each slide or drawing, on the display list |
| `msdoc`, `msxls`, `msppt` | the text and the sheets of the binary formats through the layout, the slides on the display list with `internal/drawingml`, their thumbnails, and their RC4 and XOR encryption |
| `vsdx` | the pages of Visio on the display list (D30), and the thumbnails and the properties of every Visio file |
| `pub` | the thumbnails and the properties of Publisher |
| `fonts` | a module of fonts with the metrics of the fonts of Office (D24) |
| `internal/gowemf`, `internal/metafile` | the copy of gowemf, and the playback of a metafile onto the display list |
| `internal/drawingml`, `odf/internal/drawpage` | the shapes, the colors, the fills, the pictures and the text of slides |
| `internal/chart` | the charts, which ivy lays out and draws as Office does (D27) |
| `internal/sheet`, `internal/numfmt` | the sheets as HTML tables, and the number formats of Excel |
| `internal/offcrypto`, `odf/internal/odfcrypt` | the encryption of MS-OFFCRYPTO and of OpenDocument |
| `internal/msole`, `internal/fontdb` | the code of the binary formats, and the font database of a program |

magic holds the public reader of Compound Files, `magic/cfb` (magic D62).
The layout reads EMF and WMF, draws the
objects of a format such as a chart, and draws a page of a book onto a
device. The test module compares the pages of each kind with LibreOffice.
The work that is left is under "Left by phase 5" in `BACKLOG.md`. An
OpenDocument file that LibreOffice encrypts with Argon2id opens (D25).

### Phase 6. DjVu (1 to 2 months, done)

A copy of the decoders of DjVu from dejapdf, after the backlog examines
them (D26).

Phase 6 delivered these packages, on 2026-11-17:

| Package | What it holds |
| --- | --- |
| `djvu` | the pages of single and bundled DjVu documents, with shared dictionaries, G4 masks, JPEG layers, palettes, rotation and gamma, the thumbnails and the metadata |
| `djvu/internal` | the copy of the decoders of dejapdf: `iff`, `zp`, `bzz`, `jb2`, `iw44` and the document model `doc` |

The test module compares each page with ddjvu of DjVuLibre, within a mean
difference of 1.6. An indirect document returns `ErrUnsupported` (D26).
The work that is left is under "Left by phase 6" in `BACKLOG.md`.

### Phase 7. PDF output, done

The package `pdf/pdfenc` writes the pages of a document as a PDF file,
through the PDF writer of okage (D58). Each estimate is for one agent with
a maintainer, and assumes okage v0.17.0, which holds okage D68.

| Phase | What it gives | Estimate |
| --- | --- | --- |
| 7a. The API and the device | `Encode`, `EncodePages` and their options, the PDF device, the raster fallback, `display.Drawer` and the method `Draw` of each page type, the raster pages as images, the metadata, the limits, the errors, `FuzzEncode`, the round trip in CI, and the oracles of MuPDF, Poppler and qpdf. The glyphs are paths | 3 to 5 weeks |
| 7b. Fonts and text | `GlyphRun.Text` and the clusters, the source of `font.Face`, the font database with the bytes of its faces, the text of the layout, XPS, the metafiles and the charts, `fsType`, and the tests of the text | 3 to 4 weeks |
| 7c. Links and the outline | `display.Linker` and `display.Bookmarker`, the port of the rest of `weasyprint/anchors.py`, the tables of contents of the books, the links and the outline of `pdf`, `xps` and `djvu`, and the named destinations | 3 to 5 weeks |

A later decision can add the Type 3 fonts from outlines for `pdf` and
`ps`, invisible text for the text layer of DjVu, a picture that goes into
the file without a new encode, and a writer that streams its pages.

Phase 7a was done on 2026-11-19. The work that is left is under "Left by
phase 7a" in `BACKLOG.md`. Phase 7b was done on 2026-11-19, as "The build
of phase 7b" in D58 says. The work that is left is under "Left by phase
7b" in `BACKLOG.md`. Phase 7c was done on 2026-11-21, as "The build of
phase 7c" in D58 says. The work that is left is under "Left by phase 7c" in
`BACKLOG.md`.

### Phase 8. LaTeX (8 to 13 weeks)

ivy reads and writes LaTeX with a copy of `go-tex/engine` that draws with
okage (D62). okage holds the layout of math (okage D78, `texmath`), which zuzu
also uses. Each estimate is for one agent with a maintainer.

| Phase | What it gives | Estimate |
| --- | --- | --- |
| 8a. The copy and the driver | `latex/internal/engine` without `go-pdfkit` and `go-gfx`, the driver from the tree of boxes to the display list, the specials of SVG, the figures through the decoders of ivy, a context and the limits | 2 to 3 weeks |
| 8b. The fonts | `fontFace` on the fonts of okage, Latin Modern in the module `fonts`, and the helpers of okage for the metrics, the kerning and the ligatures | 1 to 2 weeks |
| 8c. The package | `latex/` with the document API of D11, the classes and packages from `ivy.Config`, the fuzz test, the corpus, and real TeX as an oracle | 1.5 to 2 weeks |
| 8d. The math | the math of the engine, and the equations of Office Math, MathML and OpenDocument, through the layout of math of okage, after its release | 1 to 2 weeks in ivy, and 3 to 5 weeks in okage at the same time |
| 8e. The writer | `latex/latexenc`, which writes the HTML of a document of the layout as LaTeX | not estimated |

Phase 8a and phase 8b were done on 2026-11-21, with the math of the
engine of phase 8d, as "The build of phase 8a" in D62 says. The work that
is left is under "Left by phase 8a" in `BACKLOG.md`. D65 says how a program
gives the files of TeX. On 2026-11-25 phase 8d gave the equations of Office
Math in `docx`, of MathML in `html` and `epub`, and the formulas of the text
documents of `odf`, through the package `internal/formula`. The equations of
`pptx` and the formulas of the other documents of `odf` are under "LaTeX" in
`BACKLOG.md`.

The phases can overlap. Phase 2 and the start of phase 4 do not depend on
each other, and the previews of phase 1 can continue while phase 2 starts.
The long tail is not a phase. Each format of it waits until a user asks for
it (D1). The first one is the interpreter of PostScript (D29). From
2026-11-17 it gives the pages of PostScript and EPS files.

### Phase 9. SmartArt (D76, 5 to 8 weeks)

ivy lays out a diagram of SmartArt whose file holds no drawing, from the
layout definition of the file, with the algorithms of ECMA-376 Part 1, 21.4
(D76). Each estimate is for one agent with a maintainer.

| Phase | What it gives | Estimate |
| --- | --- | --- |
| 9a. The model | the data model, the layout definition, the style and the colors of a diagram read with the XML parser of okage, the points and the connections as a tree, and the variables, the rules and the constraints of each node | 1 to 2 weeks |
| 9b. The algorithms | `lin`, `snake`, `pyra`, `cycle`, `hierChild`, `hierRoot`, `tx`, `sp`, `conn` and `composite`, with the constraints, as a package under `internal/` | 3 to 4 weeks |
| 9c. The drawing | the shapes of the layout as the shapes of a drawing of `internal/drawingml`, with the fills, the lines and the text of the style and the colors, for pptx, docx and xlsx, and the corpus with its tests | 1 to 2 weeks |

### Phase 10. The pages of binary Visio and Publisher files (D83, 10 to 18 weeks)

ivy draws the pages of binary Visio files (vsd) with the model and the
drawing of `vsdx`, and the pages of Publisher files (pub) on the display
list (D83). On 2026-11-30 the review scored vsd at a mean of 13.4 and pub at
24.1, from their thumbnails. D94 answers the questions of the phase.

Microsoft publishes no specification of either binary format. On
2026-12-08 the Office File Formats of the Open Specifications hold no
[MS-VSD] and no [MS-PUB]. [MS-VSDX] describes only the Visio files of
Office Open XML. [MS-VGSFF] describes the web drawings of Visio Services
(`.vdw`), not the binary drawing. The notes of Apache POI say that
Microsoft had no plan to document Publisher in 2009 and in 2016.

ivy follows these sources for binary Visio:

| Source | License | What it describes | What ivy does with it |
| --- | --- | --- | --- |
| [MS-VSDX], and the ShapeSheet reference of Visio 2010 and 2013 on Microsoft Learn | open specification and documentation | the meaning of each cell, row and section of a ShapeSheet. A binary file holds the same ShapeSheets | ivy follows them, as `vsdx` does |
| The DatadiagramML schema of Visio 2002 to 2010 (`.vdx`), on Microsoft Learn | documentation | the XML form of a binary file. Microsoft says that a `.vsd` file saves as a `.vdx` file and loses nothing | the names and the nesting of the objects of a binary file: the document, the styles, the masters, the pages, the shapes and their text |
| Apache POI HDGF, `org.apache.poi.hdgf` of `poi-scratchpad` | Apache-2.0 (Java) | the stream `VisioDocument`: its header and its trailer, the pointers to the streams, the compression of a stream, the headers of the chunks of Visio 5, 6 and 11, and the text | a port, with the approval of question 34 (D7) |
| `chunks_parse_cmds.tbl` of POI, from vsdump 0.0.45 | GPLv3 or Apache-2.0, at the choice of the user | the offsets of the cells in about 100 types of chunks, such as XForm, Line, Fill, TextBlock, Char, Para and the rows of Geometry | used under Apache-2.0, as POI uses it, with the approval of question 34 |
| libvisio | MPL-2.0. Its older releases had three licenses | the only reader of every version | an oracle only (D83). LibreOffice draws the references of the review with it. Question 35 asks about it |

ivy follows these sources for Publisher:

| Source | License | What it describes | What ivy does with it |
| --- | --- | --- | --- |
| [MS-ODRAW] | open specification | the streams `Escher/EscherStm` and `Escher/EscherDelayStm`. In the corpus, `EscherStm` starts with an OfficeArtDggContainer, and `EscherDelayStm` holds the pictures in WMF, EMF and JPEG | `internal/odraw` reads them already for `msppt`, `msxls` and `msdoc` |
| [MS-DOC] | open specification | the parts STSH, BTEC and BTEP of `Quill/QuillSub/CONTENTS` have the names of the style sheet and of the bin tables of [MS-DOC] | phase 10b first finds how far [MS-DOC] describes them |
| Apache POI HPBF, `org.apache.poi.hpbf` of `poi-scratchpad`, and its notes "A Guide to the Publisher File Format" | Apache-2.0 (Java) | the streams of a file, the table of the parts of `Quill/QuillSub/CONTENTS` (the header CHNKINK, then TEXT, STSH, FDPC, FDPP, FONT, TCD, PLC and others), the text in UTF-16, and the hyperlinks | a port, with the approval of question 34 (D7) |
| libmspub | MPL-2.0. The file `ShapeFlags.h` is under MPL-1.1, GPL-2+ or LGPL-2+ | the only reader of every version | an oracle only (D83). Question 35 asks about it |

No source that ivy can follow describes the stream `Contents` of
Publisher. POI says that it cannot read it. The stream holds the pages,
the size of the page, the frames and their places, and the colors and the
fonts. It also links the frames to the text and to the shapes. The notes
of POI show that a change to the size of a text box changes `Contents` and
not the storage `Escher`. Phase 10b learns the stream from the files of the
corpus, against the pages of LibreOffice. It is the largest risk of the
phase.

The review holds 8 vsd files and 11 pub files, all from Apache POI. The
review compares them only with LibreOffice, because the Windows VM has no
Visio and Office 2024 has no Publisher (question 38). The byte at 0x1A of
the stream `VisioDocument` gives the version of a vsd file:

| Files | Version | Score on 2026-11-30 |
| --- | --- | --- |
| `visio-with-embedded.vsd` (a chart, a table and a picture of OLE), `44501e.vsd` (a diagram of UML), `short-chunk1.vsd`, `short-chunk2.vsd`, `short-chunk3.vsd` | 11, Visio 2003 to 2010 | 52.8, 28.9, 0, 0 and 0.1. LibreOffice draws the three short-chunk files as blank pages, so their scores tell nothing |
| `test-visio43688.vsd`, `44501c.vsd` | 6, Visio 2000 and 2002 | 10.9. `44501c.vsd` gives no page that the review scores |
| `v5-connection-types.vsd` | 5, Visio 5 | 0.9 |

Ten of the pub files hold their shapes in the storage `Escher`, and their
stream `Contents` starts with the version 0x2C. They score from 13.5 to
54.1. `sample98.pub` has an empty storage `Escher`, and its stream
`Contents` starts with the version 0x22. It scores 16.4. The review thus
measures pub on eleven files, but vsd on only three. The drawing of `vsdx`
also has only two vsdx files in the review.

Each estimate is for one agent with a maintainer. It assumes the answers
that questions 34 to 38 propose.

| Phase | What it gives | Estimate |
| --- | --- | --- |
| 10a. The binary Visio reader | First, a model of `vsdx` without the nodes of XML: the text of a shape with its marks of characters, paragraphs and fields, the foreign data as bytes with their type, and a theme that a file can lack. Then the stream `VisioDocument` of versions 6 and 11 read into that model: the pointers, the compression, the chunks, the cells with their values, the styles, the masters, the pages and their background pages, the color table, the names of the fonts, the text in UTF-16 or in the code page of its font, and the foreign data (EMF, WMF, bitmaps and the pictures of OLE objects). The limits of `ivy.Config`, `FuzzOpen`, and the tests on files that `internal/fixture` builds | 3 to 5 weeks |
| 10b. The Publisher reader | The parts of `Quill/QuillSub/CONTENTS`: the text, the styles, the formats of the characters and the paragraphs, the fonts and the text boxes. The shapes and the pictures of the storage `Escher` through `internal/odraw`. The stream `Contents`: the pages, the master pages, the size of the page, the frames, their places, their links to the text and to the shapes, and the colors of the scheme. The limits and `FuzzOpen` | 4 to 7 weeks |
| 10c. The drawing and the text | vsd: the pages through the drawing of `vsdx`, with the values of the cells where `vsdx` computes a formula (risk 1 below). pub: each page on the display list, with the master page behind it, the shapes through `internal/odraw` and `internal/drawingml` as `msppt` draws a slide, the pictures, the borders of the frames, the tables, and the text frames through the layout with their margins and their columns. The text that does not fit in a frame goes on in the next linked frame, as `link-at10.pub`, `link-at20.pub` and `link-at0-and10.pub` test | 2 to 4 weeks |
| 10d. The corpus and the oracles | more vsd and pub files under licenses that the review allows, the classes of D80 on each page, `test/review/reference-faults.tsv` for the pages that LibreOffice draws wrong, and the reference of Microsoft if question 38 adds it | 1 to 2 weeks |

Phases 10a and 10b do not depend on each other. Phase 10c needs the
reader of its format, and phase 10d runs beside the other three. The goal
of the phase is a mean under 5 for vsd and under 12 for pub, against
LibreOffice. A page that D80 classes as a fault of LibreOffice does not
count against that goal. For example, LibreOffice lets the text of
`sample-newsletter.pub` overflow its frames.

The phase has three more risks:

1. A binary file keeps its formulas as tokens, and no source that ivy can
   follow describes them. `vsdx` computes again a formula that a shape
   inherits from its master, such as `Width*0.5`. If an instance of a
   master changes its size and stores no rows of geometry, a vsd page
   draws the shape at the size of the master.
2. The review has few files of each format, so a fault of a class can stay
   hidden until a user opens such a file.
3. libvisio and libmspub draw the only references. A page of ivy that
   follows Visio or Publisher can score worse than a page that follows
   LibreOffice.

### The text of a page (D64, 4 to 7 weeks)

D64 gives a program the text of each page, and keeps the text of DjVu, PDF
and PostScript in a PDF file that `pdfenc` writes. Each estimate is for one
agent with a maintainer. Nothing of it is built on 2026-11-25.

| Phase | What it gives | Estimate |
| --- | --- | --- |
| 64a. The text of DjVu in PDF | `display.TextMarker`, the marks of the zones of DjVu in `Draw`, and the invisible text of the PDF device | 1 to 2 weeks |
| 64b. The capability | `ivy.Texter`, `TextSpan`, the text device and `display.TextOf`, and `Text` of each page type of the display list and of DjVu | 2 to 3 weeks |
| 64c. The text of PDF and PostScript | the marks of hayro with `AsUnicode`, the invisible runs, and the oracles of Poppler and MuPDF | 1 to 2 weeks |

Phase 64a needs no public API, and it can go first.

## Risks

`FORMATS.md` lists the risks, under "The risks". The largest one is the
estimate itself. The models disagree by six times, so phase 1 measures one
format of each kind before the maintainers commit to phases 3 to 5.

## Open questions

A question has a number, and it stays here until the maintainers answer it.
The answer becomes a decision. The questions were numbered again when the
decisions were consolidated (D4). D22 answers question 3, D23 answers question
4, and D25 answers question 5. D33 to D45 answer questions 1 and 6 to 20. D55
answers question 21, D57 answers question 22, D58 answers question 23, and
D60 answers question 24, D62 answers question 25, D63 answers question 26,
D64 answers question 27, D65 answers question 28, D67 answers question 29,
D71 answers question 30, D74 answers question 31, and D75 answers question
32, D76 answers question 33, and D94 answers questions 34 to 38. D107
answers question 39. The next question is question 41.

40. D78 point 2 lets the port of hayro change only when PDFium and pdf.js
    agree. MuPDF and PDFium smooth an image that a page enlarges by about
    1.2 times, and ivy and pdf.js take the nearest pixel. This gives
    `perf-images-inline.pdf` 5.66 and `perf-images-repeated.pdf` 5.43 in
    the review. Can ivy smooth such an enlargement as MuPDF and PDFium do,
    when pdf.js does not? Source: round 22 of the review, 2026-12-24.

