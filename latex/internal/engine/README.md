# engine

This folder is a copy of
[github.com/go-tex/engine](https://github.com/go-tex/engine) at the commit
`9f199f370f3a1b62acd2b0af7ab122a99740caeb`, under the BSD-3-Clause license
in `LICENSE` (D7, D62). The rules for a copy are in
[`docs/UPSTREAM.md`](../../../docs/UPSTREAM.md).

## The files

The copy holds each file of source of the root of upstream, with its name,
except the files below. Upstream also holds `hyph_en_us_patterns.txt`,
the patterns of hyphenation of American English of the hyph-utf8 package.
The file is in `internal/hyphenation`, which the layout shares (D112).

The copy also holds two folders of data of upstream, which the engine
embeds:

1. `fonts/tfm` holds the TFM files of Latin Modern and Computer Modern,
   with `LICENSE.md`. `tfm_embed.go` reads them, and `tfm_face.go` gives
   the font dimensions and the italic correction of a text font from them
   (D122).
2. `testdata/lastsizewins-texlive.txt` holds the sizes that pdfLaTeX
   measured, which `lastsizewins.go` reads.

The copy leaves out these files of upstream:

| File | Why |
| --- | --- |
| `pdfdriver.go`, `svgpdf.go`, `svgimage.go`, `mathpdf.go`, `hyperlink_internal.go`, `pdffigure.go` | They write PDF with go-pdfkit, or read a PDF figure with it. `ivy_driver.go` draws the pages on the display list, and pdf/pdfenc writes PDF (D58) |
| `image.go` | It decodes the figures with go-gfx. `ivy_image.go` holds it without the decoders and without the key `page` of `\includegraphics` |
| `lmoptical.go`, `lmfonts.go` | They embed Latin Modern. The fonts are in the module fonts (D24), and `ivy_lmoptical.go` and `ivy_lmfonts.go` take them from a program |
| `texmf.go` and the folder `texmf` | They embed classes and packages of LaTeX under the LaTeX Project Public License. A program gives them (D62) |
| the folder `fonts/lm` | Latin Modern, which is in `fonts/lm` of the module fonts |
| the tests, the folders `cmd`, `examples`, `internal` and `scripts`, and the other files of `testdata` | The tests of upstream compare files of PDF of go-pdfkit, and the commands are programs |

The files of ivy start with `ivy_`. An update of the copy takes the files of
upstream and keeps them:

| File | What it holds |
| --- | --- |
| `ivy_engine.go` | `Compile`, the function compile of `api.go` with the context, the fonts, the resolver and the math renderer of a run of ivy, the state of ivy that the step counter reads, and the limits of a run from `ivy.Config` (D125) |
| `ivy_driver.go` | the driver: the walk of the tree of boxes onto the display list of ivy (D10) |
| `ivy_svgdraw.go` | the specials of SVG and the figures in SVG, through the SVG of okage |
| `ivy_image.go` | `image.go` without go-gfx and without the reads of the disk, and `pdfSVG` of `pdffigure.go` without the rasterizer |
| `ivy_svg.go` | the parts of `mathpdf.go` and `svgimage.go` that do not use go-pdfkit. It reads the root of an SVG image with the XML parser of okage (D7), and `parseTransform` looks for the parenthesis that closes after the one that opens, where upstream slices out of range on a transform such as `a)b(c` |
| `ivy_hyperlink.go` | `hyperlink_internal.go` without the method of the PDF driver |
| `ivy_lmoptical.go`, `ivy_lmfonts.go` | the tables of the optical sizes of Latin Modern, and the files of Latin Modern and of TeX that a program gives |
| `ivy_fonts.go` | the faces of a run that the font switches of `nfss.go` reach: the slanted shape, the small capitals, the bold italic and the shapes of the sans, from the files that a program gives |
| `ivy_pdf.go` | `RenderPDF`, which returns an error |
| `ivy_math.go` | the styles of the theorems of amsthm, the number of an equation in `\normalfont`, and a display centered beside its number as TeX centers it |
| `ivy_mathbreak.go` | the breaks of a formula of the text after a relation or a binary operation, as TeX breaks it |
| `ivy_ltxguide.go` | the class ltxguide of the LaTeX guides after article, for a tree that does not hold `ltxguide.cls`: its paragraphs, its contents, its commands and the short verbatim of `\|` |
| `ivy_verbatim.go` | `\MakeShortVerb` and `\DeleteShortVerb` of shortvrb, and the space of `\@trivlist` around the environment verbatim |
| `ivy_cleardouble.go` | the blank page of `\cleardoublepage` in a two-sided document, which upstream leaves out. `footnote.go`, `pagebuilder.go`, `twocolumn.go` and `toc.go` call it, and the contents print a page number in the style of its page, such as roman |
| `ivy_setspace.go` | `\normalbaselineskip`, which a change of the font size sets in the group, as `\selectfont` of LaTeX does. `setspace.go` calls it |
| `ivy_marginpar.go` | `\marginpar` in the margin beside its line, through `\vadjust`, and the material of `\vadjust` that `paragraph.go` places below a line |
| `ivy_booktabs.go` | the widths of the rules of booktabs and the spaces around them, in the em and the ex of the font, as `booktabs.sty` gives them. `tabular.go` calls it |
| `ivy_mathcode.go` | the primitive `\mathcode`, which a file reads and sets |
| `ivy_dimen.go` | an integer constant with a unit of letters as a dimension, such as `\@m sp`. `engine.go` calls it |

## The changes

Each change of a file of upstream is marked with a comment that starts with
`ivy:`. Each file of upstream opens with a line that names the file and the
commit.

1. `font.go` imports `latex/internal/opentype`, the API of go-opentype on
   the fonts of okage, in place of go-opentype.
2. `math.go` imports `latex/internal/mathsvg`, the API of go-tex/math on
   texmath of okage (okage D78), in place of go-tex/math.
3. `libs.go` imports the copies of go-typeset/linebreak in
   `latex/internal` and of go-typeset/hyphenation in `internal`.
   `hyphenation.go` takes the patterns of American English from
   `internal/hyphenation` (D112).
4. `engine.go`, `io.go`, `packages.go`, `readpolicy.go`, `readaudit.go`,
   `floatplace.go` and `fltrace.go` import `latex/internal/nofs` in place
   of the package os. A document reads no file of the disk and no variable
   of the environment (D5). It reads the files that a program gives
   through the resolver of the options.
5. `engine.go` has the field `ivy` in `Engine`, and `stepOverrun` stops
   the run when the context of the run is done. `engine.go`,
   `primitives.go` and `enumitem.go` read the most control sequences, the
   most tokens of a replacement text and the most nodes of a paragraph
   from `nameLimit`, `tokenListLimit` and `parNodeLimit` of
   `ivy_engine.go`. These take them from the limits of `ivy.Config`
   (D125).
6. `packages.go` skips the date after `\documentclass{class}`, as it skips
   the date after `\usepackage{package}`.
7. `font.go`, `fontquery.go`, `tfm_embed.go` and `tfm_face.go` import the
   copy of go-tex/tfm in `internal/tfm` in place of go-tex/tfm (D122).
8. `floatplace.go` keeps a float of the placement `h` in the text. Since
   the commit `26cb181`, upstream takes it out of the text.
   `ivy_herefloat.go` sets it.
9. `classkernel.go` sets `\textbullet` in a box of the width of the
   bullet of TS1 in pdfLaTeX.

`accents.go` imports golang.org/x/text/unicode/norm, which the module of
ivy already requires (D7).

## What a run of ivy does not do

1. The engine changes maps of the package when it builds a run, so runs do
   not run at the same time. `Compile` waits for the run before it.
2. TikZ and pgf load the real sources only with the variable GOTEX_PGF of
   upstream, and nofs gives no variable. A picture of TikZ is a framed box,
   as upstream does by default.
3. `\includepdf` gives empty pages, because upstream rasterizes the pages
   with a renderer that a program wires.
4. A page of the environment landscape of pdflscape is not turned. The
   PDF driver of upstream writes the key `/Rotate` of the page, and the
   pages of ivy have no rotation.
