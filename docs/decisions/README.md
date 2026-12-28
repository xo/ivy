# Decisions

Every decision of this project is a file in this folder, named by its number
and its title. This table is the index. Find the number here, then open the
file.

Each file opens with its status. `Decided` means that the maintainers chose
it. `Proposed` means that it waits for the maintainers. A decision that
changes an earlier one says so in its status, as `Amends D3`, and the earlier
one says it back, as `Amended by D9`. Read the status before the decision.

A bare number, such as D3, names a decision in this folder. A decision of
another repository names that repository, such as dbmeta D110 or okage D16.

A new decision gets the next number and a file of its own. Add its row here.
An open question is not a decision. It goes at the end of
[`../PLAN.md`](../PLAN.md) until the maintainers answer it.

The decisions were consolidated on 2026-11-16, before the first commit (D4).

| # | Decision | Status |
| --- | --- | --- |
| D1 | [ivy decodes, renders and encodes file formats in pure Go](D001-ivy-decodes-renders-and-encodes-file-formats-in-pure-go.md) | Decided |
| D2 | [ivy is set up for coding agents as dbmeta D110 says](D002-ivy-is-set-up-for-coding-agents-as-dbmeta-d110-says.md) | Decided |
| D3 | [The plan and the rules come before any code](D003-the-plan-and-the-rules-come-before-any-code.md) | Decided |
| D4 | [Each decision is a file of its own](D004-each-decision-is-a-file-of-its-own.md) | Decided |
| D5 | [A rendering is good enough for a quick review](D005-a-rendering-is-good-enough-for-a-quick-review.md) | Decided |
| D6 | [Each decoder and each encoder is a package of its own](D006-each-decoder-and-each-encoder-is-a-package-of-its-own.md) | Decided |
| D7 | [ivy reuses okage and magic, then copies permissive code](D007-ivy-reuses-okage-and-magic-then-copies-permissive-code.md) | Decided. Amended by D42 |
| D8 | [okage draws, and magic identifies and decompresses](D008-okage-draws-and-magic-identifies-and-decompresses.md) | Decided. Amended by D50 |
| D9 | [ivy uses generics and the features of Go 1.27](D009-ivy-uses-generics-and-the-features-of-go-1-27.md) | Decided |
| D10 | [The formats share four layers](D010-the-formats-share-four-layers.md) | Decided |
| D11 | [The document API is a small document with capabilities](D011-the-document-api-is-a-small-document-with-capabilities.md) | Decided |
| D12 | [Encrypted files take a password, and DRM is decoded where it is possible](D012-encrypted-files-take-a-password-and-drm-is-decoded-where-it-is-possible.md) | Decided |
| D13 | [The test module holds the oracles, and runs by hand](D013-the-test-module-holds-the-oracles-and-runs-by-hand.md) | Decided. Amended by D69 |
| D14 | [ivy reads PDF as a port of hayro and moxcms](D014-ivy-reads-pdf-as-a-port-of-hayro-and-moxcms.md) | Decided. Amended by D16. Amended by D20. Amended by D78. Amended by D118 |
| D15 | [The layout is a port of WeasyPrint on the parsers of okage](D015-the-layout-is-a-port-of-weasyprint-on-the-parsers-of-okage.md) | Decided. Amended by D112 |
| D16 | [The port of hayro uses Go, and ports a subset of moxcms](D016-the-port-of-hayro-uses-go-and-ports-a-subset-of-moxcms.md) | Decided. Amends D14. Amended by D17. Amended by D20. Amended by D61 |
| D17 | [ivy ports all of hayro-ccitt, and decodes JPEG with Go](D017-ivy-ports-all-of-hayro-ccitt-and-decodes-jpeg-with-go.md) | Decided. Amends D16 |
| D18 | [A port can guard against hostile input](D018-a-port-can-guard-against-hostile-input.md) | Decided |
| D19 | [ivy does not hint glyphs, for now](D019-ivy-does-not-hint-glyphs-for-now.md) | Decided |
| D20 | [The crate hayro is ported onto the display list](D020-the-crate-hayro-is-ported-onto-the-display-list.md) | Decided. Amends D14. Amends D16 |
| D21 | [Phase 4 builds its parsers in okage and its decoders in magic](D021-phase-4-builds-its-parsers-in-okage-and-its-decoders-in-magic.md) | Decided |
| D22 | [A program can give the folder of a Markdown or HTML file](D022-a-program-can-give-the-folder-of-a-markdown-or-html-file.md) | Decided |
| D23 | [A program can ask for the fonts of the system](D023-a-program-can-ask-for-the-fonts-of-the-system.md) | Decided |
| D24 | [Phase 5 copies gowemf and draws charts with zuzu](D024-phase-5-copies-gowemf-and-draws-charts-with-zuzu.md) | Decided. Amended by D27. Amended by D110. Amended by D114 |
| D25 | [ivy derives the keys of OpenDocument with Argon2id](D025-ivy-derives-the-keys-of-opendocument-with-argon2id.md) | Decided |
| D26 | [ivy reads DjVu with a copy of the decoders of dejapdf](D026-ivy-reads-djvu-with-a-copy-of-the-decoders-of-dejapdf.md) | Decided. Amended by D38 |
| D27 | [ivy draws the charts of Office itself](D027-ivy-draws-the-charts-of-office-itself.md) | Decided. Amends D24 |
| D28 | [ivy reads fonts with the typesetting of okage, and fills small glyphs finely](D028-ivy-reads-fonts-with-the-typesetting-of-okage-and-fills-small-glyphs-finely.md) | Decided. Amended by D46 |
| D29 | [ivy interprets PostScript](D029-ivy-interprets-postscript.md) | Decided |
| D30 | [vsdx draws the pages of Visio](D030-vsdx-draws-the-pages-of-visio.md) | Decided. Amended by D83 |
| D31 | [pdf can render another page box](D031-pdf-can-render-another-page-box.md) | Decided |
| D32 | [A program chooses the paper of a document without one](D032-a-program-chooses-the-paper-of-a-document-without-one.md) | Decided. Amended by D33 |
| D33 | [An ebook takes the paper of the configuration](D033-an-ebook-takes-the-paper-of-the-configuration.md) | Decided. Amends D32 |
| D34 | [A text file joins the lines of a paragraph](D034-a-text-file-joins-the-lines-of-a-paragraph.md) | Decided. Amended by D67. Amended by D68 |
| D35 | [ivy.Info has the publisher and the identifier](D035-ivy-info-has-the-publisher-and-the-identifier.md) | Decided |
| D36 | [csv has an option for its separator, and does not guess dates](D036-csv-has-an-option-for-its-separator-and-does-not-guess-dates.md) | Decided |
| D37 | [The text and the outline of a document wait for one capability](D037-the-text-and-the-outline-of-a-document-wait-for-one-capability.md) | Decided |
| D38 | [An indirect DjVu document opens from a folder that a program gives](D038-an-indirect-djvu-document-opens-from-a-folder-that-a-program-gives.md) | Decided. Amends D26 |
| D39 | [pdf refuses a file larger than the memory limit](D039-pdf-refuses-a-file-larger-than-the-memory-limit.md) | Decided |
| D40 | [msppt does not read PowerPoint 95](D040-msppt-does-not-read-powerpoint-95.md) | Decided |
| D41 | [A fuzz test makes an input smaller for 2 seconds at most](D041-a-fuzz-test-makes-an-input-smaller-for-2-seconds-at-most.md) | Decided |
| D42 | [A rewrite of the bytes of HTML is not a second reader of HTML](D042-a-rewrite-of-the-bytes-of-html-is-not-a-second-reader-of-html.md) | Decided. Amends D7 |
| D43 | [The layout lays out the whole document when a page needs the later pages](D043-the-layout-lays-out-the-whole-document-when-a-page-needs-the-later-pages.md) | Decided |
| D44 | [ivy does not aim at TinyGo](D044-ivy-does-not-aim-at-tinygo.md) | Decided |
| D45 | [The backlog drops ivy.Cache, keeps JPEG XR, and waits on JPEG and SVM](D045-the-backlog-drops-ivy-cache-keeps-jpeg-xr-and-waits-on-jpeg-and-svm.md) | Decided |
| D46 | [ivy fills small glyphs with the coverage of okage](D046-ivy-fills-small-glyphs-with-the-coverage-of-okage.md) | Decided. Amends D28 |
| D47 | [A large page renders in bands on goroutines](D047-a-large-page-renders-in-bands-on-goroutines.md) | Decided |
| D48 | [A book counts its documents at the same time](D048-a-book-counts-its-documents-at-the-same-time.md) | Decided. Amended by D55. Amended by D107 |
| D49 | [A PDF document keeps its decoded images](D049-a-pdf-document-keeps-its-decoded-images.md) | Decided |
| D50 | [ivy changes okage and magic itself](D050-ivy-changes-okage-and-magic-itself.md) | Decided. Amends D8 |
| D51 | [msdoc draws its shapes with internal/odraw](D051-msdoc-draws-its-shapes-with-internal-odraw.md) | Decided |
| D52 | [A line of a word processor can pass the page by its descent](D052-a-line-of-a-word-processor-can-pass-the-page-by-its-descent.md) | Decided |
| D53 | [A metafile draws glyph indexes through their text](D053-a-metafile-draws-glyph-indexes-through-their-text.md) | Decided |
| D54 | [The text bodies of a scene share a font configuration](D054-the-text-bodies-of-a-scene-share-a-font-configuration.md) | Decided |
| D55 | [A long sheet is laid out in parts that end at a probe row](D055-a-long-sheet-is-laid-out-in-parts-that-end-at-a-probe-row.md) | Decided. Amends D48. Amended by D107 |
| D56 | [The layout follows Word in three places for word processors](D056-the-layout-follows-word-in-three-places-for-word-processors.md) | Decided. Amended by D59 |
| D57 | [The lines of a large document are laid out ahead on goroutines](D057-the-lines-of-a-large-document-are-laid-out-ahead-on-goroutines.md) | Decided. Amended by D107 |
| D58 | [pdfenc writes the pages of a document as PDF through okage](D058-pdfenc-writes-the-pages-of-a-document-as-pdf-through-okage.md) | Decided |
| D59 | [The space before is left out at the top of a column](D059-the-space-before-is-left-out-at-the-top-of-a-column.md) | Decided. Amends D56 |
| D60 | [The layout places a float at a position on the page](D060-the-layout-places-a-float-at-a-position-on-the-page.md) | Decided. Amended by D87. Amended by D88. Amended by D98. Amended by D102 |
| D61 | [The package icc converts the colors of an image to sRGB](D061-the-package-icc-converts-the-colors-of-an-image-to-srgb.md) | Decided. Amends D16. Amended by D126 |
| D62 | [ivy reads and writes LaTeX with a copy of go-tex/engine](D062-ivy-reads-and-writes-latex-with-a-copy-of-go-tex-engine.md) | Decided |
| D63 | [The layout wraps the text on both sides of a float](D063-the-layout-wraps-the-text-on-both-sides-of-a-float.md) | Decided |
| D64 | [A page gives its text and its places through one capability](D064-a-page-gives-its-text-and-its-places-through-one-capability.md) | Decided |
| D65 | [A program gives LaTeX its TeX files and its folder](D065-a-program-gives-latex-its-tex-files-and-its-folder.md) | Decided |
| D66 | [A program gives LaTeX the job name of a document](D066-a-program-gives-latex-the-job-name-of-a-document.md) | Decided |
| D67 | [A rule line of a text file stands alone](D067-a-rule-line-of-a-text-file-stands-alone.md) | Decided. Amends D34 |
| D68 | [Chinese and Japanese text keeps its lines](D068-chinese-and-japanese-text-keeps-its-lines.md) | Decided. Amends D34. Amended by D84. Amended by D113. Amended by D127 |
| D69 | [The review shows one or two oracles for each kind](D069-the-review-shows-one-or-two-oracles-for-each-kind.md) | Decided. Amends D13. Amended by D70. Amended by D80. Amended by D109 |
| D70 | [markdown-it in Chrome is the reference of Markdown](D070-markdown-it-in-chrome-is-the-reference-of-markdown.md) | Decided. Amends D69 |
| D71 | [The layout puts the baseline of a slide where PowerPoint does](D071-the-layout-puts-the-baseline-of-a-slide-where-powerpoint-does.md) | Decided |
| D72 | [The module fonts holds Latin Modern Sans](D072-the-module-fonts-holds-latin-modern-sans.md) | Decided |
| D73 | [A program gives markdown its highlighter of code](D073-a-program-gives-markdown-its-highlighter-of-code.md) | Decided |
| D74 | [The module fonts holds Noto fonts for the other scripts](D074-the-module-fonts-holds-noto-fonts-for-the-other-scripts.md) | Decided |
| D75 | [The module fonts holds the slanted and the small capital faces of Latin Modern](D075-the-module-fonts-holds-the-slanted-and-the-small-capital-faces-of-latin-modern.md) | Decided |
| D76 | [SmartArt without a drawing is a phase of its own](D076-smartart-without-a-drawing-is-a-phase-of-its-own.md) | Decided. Amended by D89 |
| D77 | [The layout takes four rules of Word](D077-the-layout-takes-four-rules-of-word.md) | Decided. Amended by D116 |
| D78 | [A fix that PDFium and pdf.js agree on can differ from hayro](D078-a-fix-that-pdfium-and-pdfjs-agree-on-can-differ-from-hayro.md) | Decided. Amends D14. Amended by D129 |
| D79 | [The art borders of Word are a module of their own](D079-the-art-borders-of-word-are-a-module-of-their-own.md) | Decided |
| D80 | [The review compares pages by their content and the agreement of the references](D080-the-review-compares-pages-by-their-content-and-the-agreement-of-the-references.md) | Decided. Amends D69. Amended by D81. Amended by D96. Amended by D103. Amended by D106 |
| D81 | [The review counts one vote for each conversion](D081-the-review-counts-one-vote-for-each-conversion.md) | Decided. Amends D80. Amended by D86 |
| D82 | [The layout aligns a page vertically and strokes the outline of text](D082-the-layout-aligns-a-page-vertically-and-strokes-the-outline-of-text.md) | Decided |
| D83 | [ivy draws the pages of binary Visio and Publisher files](D083-ivy-draws-the-pages-of-binary-visio-and-publisher-files.md) | Decided. Amends D30. Amended by D94 |
| D84 | [Ebooks take the media screen, and a CJK text file joins its English lines](D084-ebooks-take-the-media-screen-and-a-cjk-text-file-joins-its-english-lines.md) | Decided. Amends D68 |
| D85 | [msdoc draws the borders of paragraphs](D085-msdoc-draws-the-borders-of-paragraphs.md) | Decided |
| D86 | [The review searches the shift of an element, and counts conversions for confidence](D086-the-review-searches-the-shift-of-an-element-and-counts-conversions-for-confidence.md) | Decided. Amends D81. Amended by D93 |
| D87 | [A page float taller than its area breaks across pages](D087-a-page-float-taller-than-its-area-breaks-across-pages.md) | Decided. Amends D60. Amended by D102 |
| D88 | [A page frame of OpenDocument goes with its anchor](D088-a-page-frame-of-opendocument-goes-with-its-anchor.md) | Decided. Amends D60 |
| D89 | [SmartArt follows PowerPoint on a stale drawing](D089-smartart-follows-powerpoint-on-a-stale-drawing.md) | Decided. Amends D76. Amended by D100 |
| D90 | [Ebooks lay out lines and fallback fonts as Chromium does](D090-ebooks-lay-out-lines-and-fallback-fonts-as-chromium-does.md) | Decided |
| D91 | [Word replaces a missing font by its PANOSE number](D091-word-replaces-a-missing-font-by-its-panose-number.md) | Decided. Amended by D97. Amended by D104. Amended by D111 |
| D92 | [A book shrinks a file wider than its page](D092-a-book-shrinks-a-file-wider-than-its-page.md) | Decided. Amended by D95 |
| D93 | [A page of moved elements is reflow](D093-a-page-of-moved-elements-is-reflow.md) | Decided. Amends D86 |
| D94 | [Phase 10 ports POI and reads libvisio and libmspub](D094-phase-10-ports-poi-and-reads-libvisio-and-libmspub.md) | Decided. Amends D83 |
| D95 | [A plain text file does not shrink](D095-a-plain-text-file-does-not-shrink.md) | Decided. Amends D92 |
| D96 | [The review runs pdf.js in Chrome](D096-the-review-runs-pdfjs-in-chrome.md) | Decided. Amends D80 |
| D97 | [Word matches a missing font by its Unicode signature too](D097-word-matches-a-missing-font-by-its-unicode-signature-too.md) | Decided. Amends D91 |
| D98 | [A page float in columns belongs to the page](D098-a-page-float-in-columns-belongs-to-the-page.md) | Decided. Amends D60 |
| D99 | [The layout takes footnotes per column, borders of two widths and skewed shadows](D099-the-layout-takes-footnotes-per-column-two-width-borders-and-skewed-shadows.md) | Decided |
| D100 | [Word and Excel follow the SmartArt rule of PowerPoint](D100-word-and-excel-follow-the-smartart-rule-of-powerpoint.md) | Decided. Amends D89 |
| D101 | [The ports of POI follow chained tables and guard against loops](D101-the-ports-of-poi-follow-chained-tables-and-guard-loops.md) | Decided |
| D102 | [A floating table of Word stays at its anchor](D102-a-floating-table-of-word-stays-at-its-anchor.md) | Decided. Amends D60. Amends D87 |
| D103 | [A reference fault can name one program](D103-a-reference-fault-can-name-one-program.md) | Decided. Amends D80. Amended by D108 |
| D104 | [Word uses a font that ivy has](D104-word-uses-a-font-that-ivy-has.md) | Decided. Amends D91 |
| D105 | [A text file keeps the language that ivy guesses](D105-a-text-file-keeps-the-language-that-ivy-guesses.md) | Decided |
| D106 | [The review ignores the name of a sheet](D106-the-review-ignores-the-name-of-a-sheet.md) | Decided. Amends D80 |
| D107 | [The count of a book keeps more of its work](D107-the-count-of-a-book-keeps-more-of-its-work.md) | Decided. Amends D48. Amends D55. Amends D57 |
| D108 | [The worst score falls back to Chrome when MuPDF is wrong](D108-the-worst-score-falls-back-to-chrome-when-mupdf-is-wrong.md) | Decided. Amends D103 |
| D109 | [PowerPoint, Visio and Publisher give their own images of pages](D109-powerpoint-visio-and-publisher-give-their-own-images-of-pages.md) | Decided. Amends D69 |
| D110 | [Arial Narrow is Liberation Sans at 82 percent of its width](D110-arial-narrow-is-liberation-sans-at-82-percent-of-its-width.md) | Decided. Amends D24. Amended by D111 |
| D111 | [The table of Windows fonts keeps their widths and lines](D111-the-table-of-windows-fonts-keeps-their-widths-and-lines.md) | Decided. Amends D91. Amends D110. Amended by D114. Amended by D119 |
| D112 | [Word documents hyphenate with the patterns of TeX](D112-word-documents-hyphenate-with-the-patterns-of-tex.md) | Decided. Amends D15 |
| D113 | [The ebooks follow calibre at the cover and at a Chinese indent](D113-the-ebooks-follow-calibre-at-the-cover-and-at-a-chinese-indent.md) | Decided. Amends D68. Amended by D131 |
| D114 | [The fonts hold DejaVu Sans, and a width comes from the drawn face](D114-the-fonts-hold-dejavu-sans-and-a-width-comes-from-the-drawn-face.md) | Decided. Amends D24. Amends D111 |
| D115 | [The module fonts holds the IR fonts and Literata](D115-the-module-fonts-holds-the-ir-fonts-and-literata.md) | Decided |
| D116 | [The text of PowerPoint breaks its lines as Word 97](D116-the-text-of-powerpoint-breaks-its-lines-as-word-97.md) | Decided. Amends D77 |
| D117 | [The configuration gives the file name of a document](D117-the-configuration-gives-the-file-name-of-a-document.md) | Decided |
| D118 | [A line thinner than a pixel covers its exact part](D118-a-line-thinner-than-a-pixel-covers-its-exact-part.md) | Decided. Amends D14 |
| D119 | [A word processor sets its lines with the metrics of Windows](D119-a-word-processor-sets-its-lines-with-the-metrics-of-windows.md) | Decided. Amends D111 |
| D120 | [A change can make a page worse when only a font is missing](D120-a-change-can-make-a-page-worse-when-only-a-font-is-missing.md) | Decided |
| D121 | [The configuration gives the language of a document](D121-the-configuration-gives-the-language-of-a-document.md) | Decided |
| D122 | [The engine of LaTeX takes its TFM files and go-tex/tfm](D122-the-engine-of-latex-takes-its-tfm-files-and-go-tex-tfm.md) | Decided |
| D123 | [The module fonts holds Konatu for MS PGothic](D123-the-module-fonts-holds-konatu-for-ms-pgothic.md) | Decided |
| D124 | [The layout breaks Thai lines with the dictionary of ICU](D124-the-layout-breaks-thai-lines-with-the-dictionary-of-icu.md) | Decided |
| D125 | [A limit counts each use of an object](D125-a-limit-counts-each-use-of-an-object.md) | Decided |
| D126 | [The package icc reads the profile that an image embeds](D126-the-package-icc-reads-the-profile-that-an-image-embeds.md) | Decided. Amends D61 |
| D127 | [The ebooks keep a line feed between CJK characters as a space](D127-the-ebooks-keep-a-line-feed-between-cjk-characters-as-a-space.md) | Decided. Amends D68 |
| D128 | [The package comic reads CBR with the RAR reader of magic](D128-the-package-comic-reads-cbr-with-the-rar-reader-of-magic.md) | Decided |
| D129 | [PDF fills a shading to whole pixels and floors the pixel grid](D129-pdf-fills-a-shading-to-whole-pixels-and-floors-the-pixel-grid.md) | Decided. Amends D78 |
| D130 | [A page can give its size in pixels](D130-a-page-can-give-its-size-in-pixels.md) | Decided |
| D131 | [A book takes the whole pixels of its area and 1px](D131-a-book-takes-the-whole-pixels-of-its-area-and-1px.md) | Decided. Amends D113 |
