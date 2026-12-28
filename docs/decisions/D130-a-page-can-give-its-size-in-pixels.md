# D130. A page can give its size in pixels

Status: Decided.

`ivy.RenderImage` makes the image of a page `ceil(points × dpi / 72)`
pixels wide and high. ddjvu, the reference program of DjVu, gives a page a
size of its own: it takes the floor of each side, and then the floor of one
side from the ratio of the other. Round 28 of the review built that size in
`djvu`, but the package could not use it, because `ivy.RenderImage` sets
the size of the image. So the pages of the books of DjVu are 1 or 2 pixels
larger than the pages of ddjvu. Drawn at the size of ddjvu, page 47 of
`archive-org/djvu/maudinelriven00thomgoog.djvu` measures 1.72 in place of
5.39.

## The decision

The maintainers decided on 2026-12-27:

1. The root package `ivy` gets an optional interface of a page, as D11
   allows a new capability:

   ```go
   // PixelSizer is a page that gives its size in pixels at a resolution
   // (D130).
   type PixelSizer interface {
   	// PixelSize returns the size of the page in pixels at dpi dots per
   	// inch, after its rotation. A zero size keeps the size that
   	// RenderImage gives a page.
   	PixelSize(dpi float32) image.Point
   }
   ```

2. `ivy.RenderImage` and `ivy.RenderPages` make the image of a page that is
   a `PixelSizer` the size that `PixelSize` returns, and map the page onto
   the whole image. A page without the interface keeps the size of today.
3. Only `djvu` implements the interface, with the size that ddjvu gives a
   scaled page.
4. `docs/API.md` holds the interface.

## Notes

On 2026-12-28 the maintainers added this note. `pdf` can implement
`PixelSizer` too, for a page that renders a page box other than the
CropBox, such as the MediaBox of D31. The size is the size that MuPDF
gives: the page box rounded out on the pixel grid of the CropBox. Then the
shift of case 2 of D129 can come back.
