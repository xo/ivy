# D83. ivy draws the pages of binary Visio and Publisher files

Status: Decided. Amends D30. Amended by D94.

D30 gives the pages of the Visio files of Office Open XML (vsdx), and only
the thumbnail and the properties of a binary Visio file (vsd) and of a
Publisher file (pub). On 2026-11-29 the review scored the kind vsd at a mean
of 13.4 and the kind pub at 24.1, because a thumbnail is not a page.

## The decision

The maintainers decided on 2026-11-30 that ivy draws the pages of binary
Visio files and of Publisher files, as phase 10 of `docs/PLAN.md`:

1. vsd reads the binary Visio format into the model of `vsdx`, and draws
   it with the code of vsdx. The plan of phase 10 names the documentation
   of the format that ivy follows.
2. pub reads the drawings, the text and the pages of Publisher and draws
   them on the display list, with the text through the layout. The plan of
   phase 10 names the documentation of this format too.
3. The plan of phase 10 gives its estimate before any code is written. A
   project under the GPL, the LGPL or the AGPL, such as libvisio and
   libmspub, is an oracle only (D7, D13).
