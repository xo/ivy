# D105. A text file keeps the language that ivy guesses

Status: Decided.

ivy guesses the language of a plain text file from its text, and the
language picks the fonts. calibre gives a text file no language. On
2026-12-09 chain 54 of the review found that ivy sets `pg24264.txt` in
JhengHei for zh-Hant with a line pitch of 31 pixels on 915 pages. calibre
sets it in MS Gothic with a line pitch of 28 pixels on 851 pages.

## The decision

The maintainers decided on 2026-12-09 that a text file keeps the language
that ivy guesses. The fonts then fit the script of the text. The review
can show that the pages of calibre differ.
