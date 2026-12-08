// This file is not a port. It shrinks a document of a Book whose content is
// wider than its page, as Chromium does when it prints (D92). Upstream lets
// such content pass the right edge of the page.

package layout

import (
	"context"
	"math"
)

// Chromium lays out a document on pages once. Then it takes, for each
// page, the right edge of the scrollable overflow of its page area over
// the width of the page area. When the largest of these ratios is more
// than 1, Chromium lays out the document again on page areas that are
// that ratio, at most printingMaximumShrinkFactor, times wider and
// higher, and draws them that ratio smaller: CalculateOverflowShrinkForPrinting
// and LocalFrameView::ForceLayoutForPagination of Blink. calibre prints
// each file of the spine of an ebook on its own, so each document of a
// Book has its own ratio.
//
// Chromium keeps the margins of the page and its margin boxes at their
// size, and scales only the page area. The port scales the whole page box,
// which gives the same page area, and draws the whole page smaller. Only
// the text of the margin boxes is smaller than in Chromium, and the formats
// that shrink their documents give their pages no margin boxes.

// scalePage makes the size, the margins, the borders and the paddings of a
// page box s times larger.
func scalePage(page *Box, s float64) {
	for _, v := range []*float64{
		&page.Width, &page.Height,
		&page.MarginTop, &page.MarginRight, &page.MarginBottom, &page.MarginLeft,
		&page.PaddingTop, &page.PaddingRight, &page.PaddingBottom, &page.PaddingLeft,
		&page.BorderTopWidth, &page.BorderRightWidth, &page.BorderBottomWidth, &page.BorderLeftWidth,
	} {
		*v *= s
	}
}

// pageOverflow returns the ratio of the right edge of the content of a
// page to the width of its page area, from the left edge of the page area,
// or 1 when the content fits. The content is the border boxes of the boxes
// of the page that a box whose overflow is not visible does not clip, and
// not its margin boxes, as the scrollable overflow of the page area of
// Chromium.
func pageOverflow(page *Box) float64 {
	if !(page.Width > 0) {
		return 1
	}
	left := page.ContentBoxX()
	right := left + page.Width
	stack := make([]*Box, 0, len(page.Children))
	for _, child := range page.Children {
		if child.Kind != KindMargin {
			stack = append(stack, child)
		}
	}
	for len(stack) > 0 {
		box := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if box.Kind == kindSize {
			continue
		}
		if r := box.BorderBoxX() + box.BorderWidth(); r > right && !math.IsInf(r, 0) {
			right = r
		}
		if box.Style != nil && !isStr(box.Style.Get("overflow"), "visible") {
			continue
		}
		stack = append(stack, box.Children...)
	}
	if right-left-page.Width < layoutUnit {
		return 1
	}
	return (right - left) / page.Width
}

// layoutUnit is the unit of the lengths of the layout of Chromium, 1/64
// pixel. pageOverflow leaves out an overflow less than one unit, which the
// rounding of the port can give where Chromium gives none.
const layoutUnit = 1.0 / 64

// shrink returns the scale that a document of a book laid out at the scale
// 1 needs, as Chromium finds it: the largest ratio of pageOverflow of its
// pages, at most most, or 1 when its content fits. It lays out the whole
// document. A document of a part (D55) is not shrunk, because the parts of
// a long document must have one scale, and the scale of the whole document
// is not known.
func (d *Document) shrink(ctx context.Context, most float64) (float64, error) {
	if !(most > 1) || d.part != nil {
		return 1, nil
	}
	if _, err := d.Count(ctx); err != nil {
		return 1, err
	}
	s := 1.0
	for _, page := range d.pages {
		s = max(s, pageOverflow(page))
		if s >= most {
			return most, nil
		}
	}
	return s, nil
}
