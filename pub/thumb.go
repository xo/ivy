package pub

import (
	"context"
	"fmt"
	"image"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/raster"
)

// thumbWidth is the width in points of the page that shows the thumbnail of
// a publication without pages: the width of a letter page.
const thumbWidth = 612

// hasPreview reports whether the summary information of d has a preview.
func (d *Document) hasPreview(ctx context.Context) bool {
	for _, err := range d.summary.Previews(ctx, d.cfg) {
		return err == nil
	}
	return false
}

// thumbPage returns a page that shows the thumbnail of d, scaled to the
// width of a letter page.
func (d *Document) thumbPage(ctx context.Context) (ivy.Page, error) {
	img, err := ivy.BestPreview(ctx, d, image.Point{})
	if err != nil {
		return nil, fmt.Errorf("reading the thumbnail of the publication: %w", err)
	}
	size := img.Bounds().Size()
	if size.X <= 0 || size.Y <= 0 {
		return nil, fmt.Errorf("empty thumbnail: %w", ivy.ErrFormat)
	}
	inner := raster.NewPage(size, func(context.Context) (image.Image, error) {
		return img, nil
	})
	return &thumbPage{inner: inner, scale: thumbWidth / float32(size.X), size: size}, nil
}

// thumbPage is a page that shows the thumbnail of a publication, scaled.
type thumbPage struct {
	inner *raster.Page
	scale float32
	size  image.Point
}

// Size satisfies the ivy.Page interface.
func (p *thumbPage) Size() (float32, float32) {
	return float32(p.size.X) * p.scale, float32(p.size.Y) * p.scale
}

// Render satisfies the ivy.Page interface.
func (p *thumbPage) Render(ctx context.Context, dst *okage.Pixmap, t okage.Transform) error {
	return p.inner.Render(ctx, dst, t.PreScale(p.scale, p.scale))
}
