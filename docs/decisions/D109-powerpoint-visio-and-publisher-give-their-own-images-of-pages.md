# D109. PowerPoint, Visio and Publisher give their own images of pages

Status: Decided. Amends D69.

The reference `msoffice` of the review is a PDF file that Office exports.
MuPDF and Chrome then draw the PDF file as images (D69). PowerPoint can
flatten or leave out some effects when it exports a PDF file, such as
shadows, glow and soft edges. PowerPoint, Visio and Publisher can also
export a page as an image themselves, with their own renderer:
`Slide.Export` of PowerPoint, `Page.Export` of Visio and
`Page.SaveAsPicture` of Publisher. Word and Excel cannot export a page as
an image.

## The decision

The maintainers decided on 2026-12-14:

1. For the files of PowerPoint, Visio and Publisher, the reference
   `msoffice` gets the images that the application exports, one PNG image
   for each page, at the resolution of the review.
2. These images are the primary program of the reference for those kinds.
   The PDF file and its images from MuPDF and Chrome stay as the other
   programs of the reference.
3. Word and Excel keep the PDF file.
