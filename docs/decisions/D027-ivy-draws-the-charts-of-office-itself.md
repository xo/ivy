# D27. ivy draws the charts of Office itself

Status: Decided. Amends D24.

D24 item 6 drew the charts of DrawingML and OpenDocument with zuzu: ivy
turned a chart into a spec of Vega-Lite, and zuzu laid it out. On
2026-11-17 the visual review showed that those charts look too different
from the charts of Office and LibreOffice, in their axes, their spacing,
their labels and their legends. zuzu follows the look of Vega, and an
Office chart has a look of its own.

The maintainers decided:

1. `internal/chart` lays out and draws the charts of Office itself, onto
   the display list (D10), as Office and LibreOffice draw them: the plot
   area, the axes with their ticks, their gridlines and their labels, the
   series, the data labels, the title and the legend.
2. ivy does not use zuzu for the charts of documents, and `go.mod` does not
   require zuzu.
3. The parsers of the chart parts and the API of `internal/chart` stay, so
   the formats that draw charts do not change.

Round 16 of the review drew the depth of 3D bar charts, with the walls and
the floor. When a chart gives no angles in view3D, PowerPoint on the
Windows VM turns a chart of a file of Office 2007 by 15 and 20 degrees,
and draws the chart of a later version flat. ivy finds Office 2007 by the
AppVersion 12.x of docProps/app.xml. The maintainers confirmed this test on
2026-12-16. A synthetic bold in a chart takes the same weight as the
synthetic bold of the layout.

Round 17 of the review drew the 3D pies with their perspective, and the
depth of the 3D line and area charts with axes at right angles (rAngAx 1).
PowerPoint drew small test decks on the Windows VM, and these rules come
from its pictures:

1. A 3D pie is a disk as thick as 0.24 of its radius, times hPercent.
   depthPercent and rAngAx change nothing for a pie. When the file gives
   no perspective, it is 30. When a file of Office 2007 gives no rotX,
   Office turns the pie by 15 degrees.
2. The camera of a 3D pie looks at the middle of the plot area. The eye is
   as far as half the height of the plot area over the tangent of a
   quarter of the perspective, in degrees. The pie fills 0.9725 of the
   width or of the height of the plot area.
3. When the file does not place the plot area of a 3D pie, the plot area
   is 3.94 points smaller on each side than the one of a flat chart. When
   the labels of a 3D pie are at bestFit or outEnd, the plot area keeps
   room for them: 2.62 times their size at the left and at the right, and
   1.55 times their size at the top and at the bottom.
   PowerPoint keeps this room even when all the labels fit in the pie.
4. A row of a 3D line or area chart is as deep as a category is wide,
   times depthPercent. Each series has a row of its own when the chart has
   an axis of the series, and the stacked series share one row.
5. The height of the box of a chart with an axis of the series is
   hPercent of the half of its width plus two categories for each pair of
   series. When the file gives no hPercent, hPercent is the height of the
   plot area over its width.
6. A line draws as a ribbon in its row, less the gap of the depth, and an
   area as a slab. The shade of a face is 0.4 plus 0.24 times the part of
   its normal to the right, 0.358 times the part up and 0.6 times the part
   toward the eye. This light gives the shades of the walls and of the
   bars of round 16.
