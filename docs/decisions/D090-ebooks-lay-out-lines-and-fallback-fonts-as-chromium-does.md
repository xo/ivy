# D90. Ebooks lay out lines and fallback fonts as Chromium does

Status: Decided.

calibre converts an ebook to PDF with Chromium. On 2026-12-08 chain 41 of
the review added two properties of the layout, which only the ebooks and
the formats of text set:

1. `-ivy-line-normal: browser` gives the normal line height that Chromium
   gives: the ascent, the descent and the line gap of the font, each
   rounded to a pixel. A fallback font with taller metrics makes its line
   higher. It replaces the fixed line height of 1.1333 of the book style.
2. `-ivy-font-fallback: browser` takes the fallback font in the order of
   Fontconfig, such as DejaVu Sans for a missing character, and MS Gothic,
   YaHei, JhengHei or Malgun for an East Asian character with a language.

Both default to `auto`, so the other formats do not change.

## The decision

The maintainers decided on 2026-12-08 that both properties stay, and that
epub, mobi, fb2, chm, Markdown and text files set them.

On 2026-12-25 the maintainers decided that an ebook follows the scale of
the math of MathJax in calibre. MathJax scales a formula so that its
x-height matches the x-height of the text. The math of
`idpf/epub/linear-algebra.epub` is about 1.2 times larger in calibre than
in ivy, because ivy sets the math at the font size of the text. A new
property of the layout turns the scale on. The book style sets it, so that
an HTML file does not take it. Round 24 built it as the property
`-ivy-math-size: x-height`.
