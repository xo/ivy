# D123. The module fonts holds Konatu for MS PGothic

Status: Decided.

MS PGothic is a Japanese font of Windows with proportional widths. Excel
and Word documents of the review name it, and ivy does not have it.
`internal/sheet` holds the widths of 85 characters of MS PGothic, measured
from the PDF files that Excel wrote (D114, point 2). MS PGothic has 256
units to the em, an ascent of 220 and a descent of 36.

Round 22 of the review looked for a face like MS PGothic under a
permissive license. It found Konatu, Ume P Gothic, Monapo, IPAPGothic and
BIZ UDPGothic. Round 23 measured Konatu:

1. The README of Konatu gives the MIT license. The MIT license replaced
   CC-BY-SA 3.0 in December 2012.
2. Konatu has 1024 units to the em.
3. 83 of the 85 widths of MS PGothic in `internal/sheet` are within
   0.5/1000 em of the widths of Konatu.

Round 23 did not download Ume P Gothic, because its official page is gone.
Monapo, IPAPGothic and BIZ UDPGothic are not measured.

## The decision

The maintainers decided on 2026-12-25:

1. The module `github.com/xo/ivy/fonts` holds Konatu, with its license,
   under D24. The MIT license is permissive.
2. ivy draws MS PGothic with Konatu, as it draws B Lotus with IRLotus
   (D115, point 4).
3. The maintainers did not choose the folder of Konatu in the module. The
   folder sets the order in which a format looks for a face that draws a
   character (D115, point 3), and Konatu draws Japanese characters. The
   unit that builds it asks the maintainers.

Note of 2026-12-25 to point 3: the maintainers chose the folder
`fonts/word/konatu/`, for a font that Office documents name (D115, point
3). A format looks in it after the folders `droid/` and `noto/`, so Droid
Sans Fallback still draws a CJK character that the font of the text does
not draw. Round 24 of the review added Konatu to the module. fontdb draws
only MS PGothic with Konatu. Konatu does not replace the other East Asian
fonts of Windows, such as MS Gothic and MS Mincho.

Round 24 of the review built the decision. On 2026-12-25 the maintainers
kept it as built: Konatu draws MS PGothic only, not MS Gothic or MS
Mincho. Without the real MS PGothic, Konatu scores a little worse than
Droid Sans Fallback against Office, because its glyphs are heavier, but
its widths break the lines as Office does.
