# D127. The ebooks keep a line feed between CJK characters as a space

Status: Decided. Amends D68.

Point 3 of D68 makes the layout remove a line feed between two characters
of Chinese or Japanese, as CSS Text 3 says. On 2026-12-26 round 26 of the
review compared the Chinese book `gutenberg/epub/pg24264-images-3.epub`
with calibre, the reference of the ebooks (D90).

## The facts

1. calibre keeps such a line feed as a space. Without point 3 of D68, ivy
   gives 438 pages on Letter, the same count as calibre. With point 3, ivy
   gives 443 pages. The mean score of the pages of the book falls from
   32.33 to 18.44 without point 3.
2. calibre keeps all the lines of the book 21px apart, with
   `line-height: 1.4em`. ivy made each line that holds a character of a
   fallback font, such as Microsoft YaHei, 22 to 22.5px high.
3. With `-ivy-font-fallback: browser`, calibre gives a CJK character with
   no language MS Gothic, then Microsoft YaHei, then Microsoft JhengHei.
   This is the order of `65-nonlatin.conf` of fontconfig. The calibre PDF
   files of `pg24264-images-3.epub` and `fbreaderj/fb2/minihelp.zh.fb2`
   use it.
4. With the rules of points 2 and 3 and without point 3 of D68, the mean
   score of the book on Letter is 15.03. The worst page, page 353, gets
   worse, because it ends half way down and calibre fills it.

## The decision

On 2026-12-26 the maintainers decided:

1. The book style of the ebooks keeps a line feed between two characters
   of Chinese or Japanese as a space, as calibre does. The other formats
   keep point 3 of D68. A property of the layout that only the book style
   sets gives this rule, as D90 does for its two properties.
2. With `-ivy-line-normal: browser` and a line height that is not
   `normal`, a text box takes the strut of its first font. A fallback font
   then does not move the line, as in Chromium.
3. With `-ivy-font-fallback: browser`, a CJK character with no language
   takes MS Gothic, then Microsoft YaHei, then Microsoft JhengHei, as in
   fact 3.

The patches of points 2 and 3 are `c152-line-height.patch` and
`c152-all.patch` of round 26. They wait for point 1, because each of them
alone makes the worst page of the book worse.

The maintainers also decided that `fb2` keeps the language of the book on
its HTML. calibre gives the HTML of an FB2 book no language, so its CJK
text takes MS Gothic. The note of 2026-12-17 in D34 chose the font of the
language over calibre for a text file, and `fb2` follows that note.

On 2026-12-26 round 27 of the review built the three points. Point 1 is
the property `-ivy-segment-break: space`, which the book style of
`internal/ebook` sets. Points 2 and 3 are the two patches of round 26.
With them, `pg24264-images-3.epub` gives 438 pages on Letter, as calibre
does, in place of 443. The mean score of its pages falls from 32.33 to
15.03. The worst page is now page 353, at 43.09 in place of 36.62. The
text of ivy is about two lines ahead of calibre at that page, so a rule of
dashes at the end of a chapter goes to the end of page 352 in ivy and to
the top of page 353 in calibre.
