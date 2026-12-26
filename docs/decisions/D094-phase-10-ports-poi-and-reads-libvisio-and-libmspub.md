# D94. Phase 10 ports POI and reads libvisio and libmspub

Status: Decided. Amends D83.

The plan of phase 10 (`docs/PLAN.md`) asked questions 34 to 38 before its
code starts. D83 rule 3 named libvisio and libmspub as projects under the
GPL or the LGPL. On 2026-12-08 both are under MPL-2.0, and only
`ShapeFlags.h` of libmspub carries MPL-1.1, GPL-2+ or LGPL-2+.

## The decision

The maintainers decided on 2026-12-08:

1. Question 34: ivy ports the stream layers of Apache POI HDGF and HPBF,
   under Apache-2.0, and takes the chunk table `chunks_parse_cmds.tbl` of
   POI under its Apache-2.0 option. Each port keeps its license and its
   notice in its folder (D7, `docs/UPSTREAM.md`).
2. Question 35: libvisio and libmspub are a reference to read, to learn the
   formats, and oracles of the test module. ivy copies no code of them.
   This corrects the license that D83 rule 3 names.
3. Question 36: the binary reader of Visio goes in `vsdx/internal`, with no
   change of the public API.
4. Question 37: phase 10 reads Visio 2000 to 2010 and the Publisher files
   that hold Office Drawing. Older files keep their thumbnails.
5. Question 38: Visio and Office 2021 with Publisher are installed on the
   Windows VM of the review, which exports the references of vsd and pub.

Questions 34 to 38 are answered.

Round 18 of the review built a reader for the stream Contents of Publisher
98, which holds no Office Drawing. It reads the pages, the text frames with
their stories, the linked frames, the tables, the rectangles and the
colors. `poi/pub/sample98.pub` went from 16.27, with its thumbnail, to 0.90,
with its 2 pages. On 2026-12-17 the maintainers changed point 4: a file of
Publisher 98 shows its pages. The pictures, the custom shapes, the
rotation, the merged cells and the master pages of Publisher 98 are not
read yet.

On 2026-12-26 the maintainers kept point 4. A Visio file older than Visio
2000 keeps its thumbnail. `poi/vsd/v5-connection-types.vsd`, a Visio 5
file, is the only such file in the corpus.
