# D82. The layout aligns a page vertically and strokes the outline of text

Status: Decided.

The review of 2026-11-29 found two features that the layout cannot express:

1. Word can center the text of a page vertically, or put it at the
   bottom, or justify it between the margins (`sprmSVjc` of msdoc,
   `\vertalc` of RTF and `w:vAlign` of docx), as `poi/doc/57843.doc` does.
2. PowerPoint draws a run that has a line (`a:ln`) with its fill and a
   stroke in the color of the line (`libreoffice/pptx/tdf114848.pptx`).
   Word has the same with `w14:textOutline`.

## The decision

The maintainers decided on 2026-11-30 that the layout takes two properties
that start with `-ivy-`, which only the formats that need them set:

1. A property gives the vertical alignment of the content of a page: top,
   center, bottom or justify. docx, msdoc and rtf set it for each section.
2. A property gives a text a stroke of a color and a width, drawn over its
   fill. pptx, msppt, docx and the other formats of Office set it.

A document of HTML or of an ebook does not set them.
