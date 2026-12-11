// Copyright (c) The Hayro Authors.
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports hayro src/image.rs.

package render

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"

	"github.com/xo/okage"
	"github.com/xo/okage/kurbo"

	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/hayro/interpret"
)

// maxResizedSide is (u16::MAX / 2) of hayro src/image.rs: the largest
// width or height of a resized image.
const maxResizedSide = math.MaxUint16 / 2

// resampling is RESAMPLING_FUNCTION in hayro src/image.rs: the kernel of
// Hermite. It has no negative weights, so a resampled color that is
// premultiplied never passes its alpha.
//
// Port: upstream resizes with the crate pic_scale. The port resizes with
// golang.org/x/image/draw and the same kernel.
var resampling = &xdraw.Kernel{Support: 1, At: hermite}

// hermite is the cubic of Hermite, a cubic of B 0 and C 0.
func hermite(t float64) float64 {
	t = math.Abs(t)
	if t >= 1 {
		return 0
	}
	return (2*t-3)*t*t + 1
}

// solidColorImage is SolidColorImage in hayro src/image.rs. It is an image
// of one paint, with the size of its alpha channel.
//
// Port: upstream holds a color of RGB, and draws its alpha in a layer. The
// port holds the shader, which the display device fills through the
// alpha channel as a stencil, so that a solid image can also carry a
// pattern.
type solidColorImage struct {
	shader      okage.Shader
	width       uint32
	height      uint32
	interpolate bool
}

// renderImageData is RenderImageData in hayro src/image.rs. One of rgb,
// luma and solid is set.
//
// Port: key is the key of the decoded image in the cache of the
// interpreter, when cached is true. The renderer keeps the pixels that it
// draws for the image in the same cache.
type renderImageData struct {
	rgb    *interpret.RGBData
	luma   *interpret.LumaData
	solid  *solidColorImage
	key    interpret.Key128
	cached bool
}

// newRenderImageData is the From implementation of RenderImageData for
// ImageData in hayro src/image.rs.
func newRenderImageData(data interpret.ImageData) renderImageData {
	return renderImageData{rgb: data.RGB, luma: data.Luma}
}

// width is RenderImageData::width in hayro src/image.rs.
func (d renderImageData) width() uint32 {
	switch {
	case d.rgb != nil:
		return d.rgb.Width
	case d.luma != nil:
		return d.luma.Width
	case d.solid != nil:
		return d.solid.width
	}
	return 0
}

// height is RenderImageData::height in hayro src/image.rs.
func (d renderImageData) height() uint32 {
	switch {
	case d.rgb != nil:
		return d.rgb.Height
	case d.luma != nil:
		return d.luma.Height
	case d.solid != nil:
		return d.solid.height
	}
	return 0
}

// interpolate is RenderImageData::interpolate in hayro src/image.rs.
func (d renderImageData) interpolate() bool {
	switch {
	case d.rgb != nil:
		return d.rgb.Interpolate
	case d.luma != nil:
		return d.luma.Interpolate
	case d.solid != nil:
		return d.solid.interpolate
	}
	return false
}

// drawImageWithAlphaMask is Renderer::draw_image_with_alpha_mask in hayro
// src/image.rs. It draws an image whose alpha channel has another size or
// another interpolation. t is the transform of the image.
//
// Port: upstream draws the image in a layer, and the alpha channel in a
// second layer that composes with DestIn. The port draws the image in a
// group with a soft mask of type alpha, whose content is the alpha channel.
func (r *renderer) drawImageWithAlphaMask(data renderImageData, alpha interpret.LumaData, t kurbo.Affine) {
	imgWidth, imgHeight := data.width(), data.height()
	maskTransform := t.Mul(kurbo.AffineScaleNonUniform(
		float64(imgWidth)/float64(alpha.Width),
		float64(imgHeight)/float64(alpha.Height),
	))
	maskImage := renderImageData{solid: &solidColorImage{
		shader:      okage.SolidColor(okage.ColorBlack),
		width:       alpha.Width,
		height:      alpha.Height,
		interpolate: alpha.Interpolate,
	}, key: data.key, cached: data.cached}
	r.dev.BeginGroup(display.Group{
		Opacity:  1,
		Isolated: true,
		Mask: &display.Mask{
			Type: okage.MaskTypeAlpha,
			Content: func(d display.Device) {
				// No recursion: the size and the interpolation of the solid
				// image always match alpha.
				r.child(d).drawImage(maskImage, &alpha, maskTransform)
			},
		},
	})
	r.drawImage(data, nil, t)
	r.dev.EndGroup()
}

// drawImage is Renderer::draw_image in hayro src/image.rs. t is the
// transform of the image: it maps its pixels to the space of the target.
//
// Port: upstream draws the image at t. The port first moves an edge of an
// image that keeps the axes onto a whole pixel when it is very near it. See
// gridFit.
//
// Port: upstream builds a pixmap of RGBA, which it resizes in the formats
// of luma, RGB or RGBA. The port builds an image of RGBA, premultiplied, and
// resizes it, as buildImagePixels says. A solid image becomes the stencil
// of FillMask. The data of an image shorter than its size draws nothing.
// With KeepGlyphImages, the image of a glyph of Type 3 keeps its size and
// gets no margin.
func (r *renderer) drawImage(data renderImageData, alpha *interpret.LumaData, t kurbo.Affine) {
	imgWidth, imgHeight := data.width(), data.height()
	if imgWidth == 0 || imgHeight == 0 {
		return
	}
	if !r.inType3Glyph {
		t = gridFit(t, imgWidth, imgHeight)
	}
	xAdvance, yAdvance := interpret.XYAdvances(t)
	xScale, yScale := float32(xAdvance.Hypot()), float32(yAdvance.Hypot())
	interpolate := data.interpolate() || r.global.forceImageInterpolation
	if alpha != nil && (alpha.Width != imgWidth || alpha.Height != imgHeight ||
		(alpha.Interpolate || r.global.forceImageInterpolation) != interpolate) {
		if alpha.Width == 0 || alpha.Height == 0 {
			return
		}
		r.drawImageWithAlphaMask(data, *alpha, t)
		return
	}
	smooth := interpolate
	keep := r.inType3Glyph && r.global.keepGlyphImages
	needsResize := !keep && (xScale < 1 || yScale < 1)
	newWidth, newHeight := imgWidth, imgHeight
	if needsResize {
		newWidth = resizedSide(imgWidth, xScale)
		newHeight = resizedSide(imgHeight, yScale)
		if r.inType3Glyph {
			smooth = true
		}
	}
	if !r.inType3Glyph && smoothsEnlargement(xScale, yScale) {
		smooth = true
	}
	n := int(imgWidth) * int(imgHeight)
	if alpha != nil && len(alpha.Data) < n {
		return
	}
	if data.solid != nil && alpha == nil {
		return
	}
	var img xdraw.Image
	if data.solid != nil {
		if mask := r.stencilImage(data, alpha, newWidth, newHeight); mask != nil {
			img = mask
		}
	} else if rgba := r.imagePixels(data, alpha, newWidth, newHeight); rgba != nil {
		img = rgba
	}
	if img == nil {
		return
	}
	additional := kurbo.IdentityAffine
	if newWidth != imgWidth || newHeight != imgHeight {
		additional = kurbo.AffineScaleNonUniform(
			float64(imgWidth)/float64(newWidth),
			float64(imgHeight)/float64(newHeight),
		)
	}
	// Pad the images of glyphs of Type 3 with transparent pixels, so that
	// the sampling of the edges does not make them look bold.
	if r.inType3Glyph && !keep {
		img = padImage(img)
		additional = additional.Mul(kurbo.AffineTranslate(kurbo.NewVec2(-2, -2)))
	}
	opts := display.ImageOptions{Opacity: 1, Smooth: smooth}
	r.dev.Save()
	defer r.dev.Restore()
	r.dev.Concat(toTransform(t))
	if mask, ok := img.(*image.Alpha); ok {
		r.dev.FillMask(mask, toTransform(additional), opts, data.solid.shader)
		return
	}
	r.dev.DrawImage(img, toTransform(additional), opts)
}

// padImage returns a copy of img, an image of RGBA or an image of alpha,
// with 2 transparent pixels on each side.
func padImage(img xdraw.Image) xdraw.Image {
	b := img.Bounds()
	r := image.Rect(0, 0, b.Dx()+4, b.Dy()+4)
	var padded xdraw.Image
	if _, ok := img.(*image.Alpha); ok {
		padded = image.NewAlpha(r)
	} else {
		padded = image.NewRGBA(r)
	}
	xdraw.Copy(padded, image.Pt(2, 2), img, b, xdraw.Src, nil)
	return padded
}

// imagePixels returns the pixels of the image with the alpha channel, as an
// image of RGBA, premultiplied, of newWidth by newHeight pixels. It returns
// nil when the data is shorter than the size. The caller must not change
// the pixels.
//
// Port: upstream builds and resizes the pixels at each draw. The port keeps
// them in the cache of the decoded images, because each band of a page
// draws the same image at the same size (D47).
func (r *renderer) imagePixels(data renderImageData, alpha *interpret.LumaData, newWidth, newHeight uint32) *image.RGBA {
	build := func() (any, int64, bool) {
		rgba := buildImagePixels(data, alpha, newWidth, newHeight)
		if rgba == nil {
			return nil, 0, false
		}
		return rgba, int64(len(rgba.Pix)), true
	}
	rgba, _ := r.derivedPixels(data, alpha != nil, newWidth, newHeight, build).(*image.RGBA)
	return rgba
}

// stencilImage returns the alpha channel of a solid image, resized to
// newWidth by newHeight pixels, as the stencil of FillMask. The caller must
// not change the pixels.
//
// Port: the port keeps the stencil in the cache of the decoded images, as
// imagePixels keeps the pixels of an image, so that a band does not take
// the stencil out of an image of RGBA at each draw.
func (r *renderer) stencilImage(data renderImageData, alpha *interpret.LumaData, newWidth, newHeight uint32) *image.Alpha {
	build := func() (any, int64, bool) {
		n := int(data.width()) * int(data.height())
		mask := stencilPixels(alpha.Data[:n], data.width(), data.height(), newWidth, newHeight)
		return mask, int64(len(mask.Pix)), true
	}
	mask, _ := r.derivedPixels(data, true, newWidth, newHeight, build).(*image.Alpha)
	return mask
}

// derivedPixels returns the value that build makes for the image data at
// newWidth by newHeight pixels, from the cache of the decoded images when
// the data is cached. It returns nil when build fails.
func (r *renderer) derivedPixels(data renderImageData, hasAlpha bool, newWidth, newHeight uint32, build func() (any, int64, bool)) any {
	if !data.cached || r.global.cache == nil {
		v, _, ok := build()
		if !ok {
			return nil
		}
		return v
	}
	var solid, withAlpha uint64
	if data.solid != nil {
		solid = 1
	}
	if hasAlpha {
		withAlpha = 1
	}
	params := []uint64{solid, withAlpha, uint64(newWidth), uint64(newHeight)}
	v, ok := r.global.cache.InterpreterCache.DerivedImage(data.key, params, r.global.imageBudget, build, r.global.keepImages)
	if !ok {
		return nil
	}
	return v
}

// buildImagePixels builds the pixels of imagePixels.
//
// Port: upstream multiplies the colors by the alpha channel, and then
// resizes the colors and the alpha channel. The port resizes the colors and
// the alpha channel each on its own, and then multiplies them, as MuPDF and
// Poppler do. A color then keeps its weight where the alpha channel is low.
// In pdfjs/pdf/a1-plans.pdf, the colors of the plans are black where their
// alpha channel is 0, and the thin lines are then as dark as in MuPDF.
//
// The colors of an image of luma, and the alpha channel, resize as one
// channel each, with resizeGray. A solid image does not come here: its
// alpha channel is the stencil of stencilImage.
func buildImagePixels(data renderImageData, alpha *interpret.LumaData, newWidth, newHeight uint32) *image.RGBA {
	imgWidth, imgHeight := data.width(), data.height()
	resize := newWidth != imgWidth || newHeight != imgHeight
	n := int(imgWidth) * int(imgHeight)
	if data.luma != nil && resize && len(data.luma.Data) < n {
		return nil
	}
	if !resize || alpha == nil {
		if data.luma != nil && resize {
			return resizeGray(data.luma.Data[:n], imgWidth, imgHeight, newWidth, newHeight)
		}
		rgba := premultipliedImage(data, alpha, imgWidth, imgHeight)
		if rgba == nil {
			return nil
		}
		return resizeImage(rgba, newWidth, newHeight)
	}
	var colors *image.RGBA
	if data.luma != nil {
		colors = resizeGray(data.luma.Data[:n], imgWidth, imgHeight, newWidth, newHeight)
	} else {
		if colors = premultipliedImage(data, nil, imgWidth, imgHeight); colors == nil {
			return nil
		}
		colors = resizeImage(colors, newWidth, newHeight)
	}
	mask := stencilPixels(alpha.Data[:n], imgWidth, imgHeight, newWidth, newHeight)
	pix := colors.Pix
	for i := 0; i < len(pix); i += 4 {
		a := uint16(mask.Pix[i/4])
		pix[i] = div255(uint16(pix[i]) * a)
		pix[i+1] = div255(uint16(pix[i+1]) * a)
		pix[i+2] = div255(uint16(pix[i+2]) * a)
		pix[i+3] = uint8(a)
	}
	return colors
}

// resizeImage returns rgba resized to width by height pixels with the kernel
// of resampling, or rgba when it has that size.
func resizeImage(rgba *image.RGBA, width, height uint32) *image.RGBA {
	if rgba.Rect.Dx() == int(width) && rgba.Rect.Dy() == int(height) {
		return rgba
	}
	resized := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	resampling.Scale(resized, resized.Rect, rgba, rgba.Rect, xdraw.Src, nil)
	return resized
}

// gridTolerance is the largest distance, in pixels of the target, from an
// edge of an image to a whole pixel that gridFit moves the edge onto.
const gridTolerance = 1.0 / 64

// gridFit returns t with each edge of an image of width by height pixels
// that is within gridTolerance of a whole pixel of the target moved onto
// that pixel, when t keeps the axes or turns them by a multiple of 90
// degrees. Otherwise it returns t.
//
// Port: upstream has no such step. A scale in float32 puts an edge that a
// document places on a whole pixel a little past it. The resize then gives
// the image one more pixel, and it draws a little smaller and blurred, as
// the pages of pdfjs/pdf/codecs-ccitt.pdf did.
func gridFit(t kurbo.Affine, width, height uint32) kurbo.Affine {
	a, b, c, d, e, f := t[0], t[1], t[2], t[3], t[4], t[5]
	w, h := float64(width), float64(height)
	switch {
	case b == 0 && c == 0:
		a, e = fitAxis(a, e, w)
		d, f = fitAxis(d, f, h)
	case a == 0 && d == 0:
		b, f = fitAxis(b, f, w)
		c, e = fitAxis(c, e, h)
	default:
		return t
	}
	fit := kurbo.Affine{a, b, c, d, e, f}
	if !fit.IsFinite() || fit.Determinant() == 0 {
		return t
	}
	return fit
}

// fitAxis returns the scale k and the offset off of one direction of an
// image of n pixels, with each edge that is within gridTolerance of a whole
// pixel moved onto it. A pixel p of the image is at k*p + off.
func fitAxis(k, off, n float64) (float64, float64) {
	start, end := snapEdge(off), snapEdge(k*n+off)
	if !(start != end) {
		return k, off
	}
	return (end - start) / n, start
}

// snapEdge returns v moved onto the nearest whole number when it is within
// gridTolerance of it, and v otherwise.
func snapEdge(v float64) float64 {
	if r := math.Round(v); math.Abs(v-r) <= gridTolerance {
		return r
	}
	return v
}

// maxSmoothScale is the largest number of pixels of the target for one
// pixel of an image that smoothsEnlargement smooths. It is the scale of
// pdf.js at a zoom of 100%: 96 pixels for 72 points, with a margin for the
// rounding of the transform.
const maxSmoothScale = 96.0 / 72 * 1.001

// smoothsEnlargement reports whether the renderer samples an image with
// bilinear filtering, although the image does not ask for it, because the
// transform enlarges the image by xScale and yScale, the pixels of the
// target for one pixel of the image.
//
// Port: upstream takes the nearest pixel of an image without
// /Interpolate. An image that is enlarged by a little, such as 200 pixels
// on 200 points at 96 pixels per inch, then doubles every third row and
// column, and a gradient or a text in the image gets steps. PDFium and
// pdf.js smooth such an image (getImageSmoothingEnabled of pdf.js
// src/display/canvas.js), so the port smooths it too
// (hayro/pdf/image-cmyk-icc-jpg.pdf). A larger enlargement keeps the
// nearest pixel, as in pdf.js.
func smoothsEnlargement(xScale, yScale float32) bool {
	return xScale >= 1 && yScale >= 1 && (xScale > 1 || yScale > 1) &&
		xScale <= maxSmoothScale && yScale <= maxSmoothScale
}

// resizedSide returns the side of an image of side pixels at the scale,
// as Renderer::draw_image of hayro src/image.rs computes it.
func resizedSide(side uint32, scale float32) uint32 {
	v := float64(side) * float64(scale)
	v = math.Ceil(v)
	switch {
	case !(v >= 1):
		return 1
	case v > maxResizedSide:
		return maxResizedSide
	}
	return uint32(v)
}

// resizeGray returns the gray image g of width by height pixels resized to
// newWidth by newHeight pixels with the kernel of resampling, as an image
// of RGBA whose red, green and blue are the gray and whose alpha is 255.
//
// It gives the same bytes as resizeImage on the image of RGBA of the gray,
// with an alpha of 255, but it resizes the rows as one channel instead of
// four. The kernel of golang.org/x/image/draw resizes the rows of an
// image.Gray with the same arithmetic that it uses for each channel of an
// image.RGBA. Then it resizes the columns of both in the same way. Only the
// alpha between the two steps differs: it is exactly 1 for the gray image,
// and the resize of 255 for the image of RGBA. The kernel of Hermite has no
// negative weights, so both are 1 within a few units of the last place of a
// float64. The kernel limits each color to the alpha, so a color can change
// only when it is that near to 1, and then it is 255 in both.
// TestResizeGray compares the two.
func resizeGray(g []byte, width, height, newWidth, newHeight uint32) *image.RGBA {
	src := &image.Gray{Pix: g, Stride: int(width), Rect: image.Rect(0, 0, int(width), int(height))}
	resized := image.NewRGBA(image.Rect(0, 0, int(newWidth), int(newHeight)))
	resampling.Scale(resized, resized.Rect, src, src.Rect, xdraw.Src, nil)
	return resized
}

// stencilPixels returns the alpha channel a of width by height pixels
// resized to newWidth by newHeight pixels. It resizes a as one channel with
// resizeGray. The result is the same as the alpha of resizeImage on an
// image of RGBA whose 4 channels hold a: the kernel resizes each of those
// channels in the same way, so the alpha is the same as the red, which is
// the red of resizeGray.
func stencilPixels(a []byte, width, height, newWidth, newHeight uint32) *image.Alpha {
	mask := image.NewAlpha(image.Rect(0, 0, int(newWidth), int(newHeight)))
	if newWidth == width && newHeight == height {
		copy(mask.Pix, a)
		return mask
	}
	resized := resizeGray(a, width, height, newWidth, newHeight)
	for i := range mask.Pix {
		mask.Pix[i] = resized.Pix[4*i]
	}
	return mask
}

// premultipliedImage returns the colors of data and the alpha channel as an
// image of RGBA, premultiplied, or nil when the data is shorter than the
// size.
func premultipliedImage(data renderImageData, alpha *interpret.LumaData, width, height uint32) *image.RGBA {
	n := int(width) * int(height)
	img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	pix := img.Pix
	switch {
	case data.rgb != nil:
		if len(data.rgb.Data) < 3*n {
			return nil
		}
		src := data.rgb.Data
		for i := range n {
			pix[4*i] = src[3*i]
			pix[4*i+1] = src[3*i+1]
			pix[4*i+2] = src[3*i+2]
			pix[4*i+3] = 255
		}
	case data.luma != nil:
		if len(data.luma.Data) < n {
			return nil
		}
		for i, g := range data.luma.Data[:n] {
			pix[4*i] = g
			pix[4*i+1] = g
			pix[4*i+2] = g
			pix[4*i+3] = 255
		}
	default:
		return nil
	}
	if alpha != nil {
		for i, a := range alpha.Data[:n] {
			pix[4*i] = div255(uint16(pix[4*i]) * uint16(a))
			pix[4*i+1] = div255(uint16(pix[4*i+1]) * uint16(a))
			pix[4*i+2] = div255(uint16(pix[4*i+2]) * uint16(a))
			pix[4*i+3] = a
		}
	}
	return img
}

// div255 is div_255 in hayro src/image.rs: an approximation of v / 255.
func div255(v uint16) uint8 {
	return uint8((uint32(v) + 255) >> 8)
}

// drawPDFImage is Renderer::draw_pdf_image in hayro src/image.rs.
func (r *renderer) drawPDFImage(img interpret.Image, props interpret.ImageDrawProps) {
	local := kurbo.NewRect(0, 0, float64(img.Width()), float64(img.Height()))
	if r.missesTarget(props.Transform.TransformRectBbox(local)) {
		return
	}
	end := r.applyDrawProps(props.SoftMask, props.BlendMode)
	defer end()
	transform := props.Transform
	x, y := interpret.XYAdvances(transform)
	target := [2]uint32{
		asU32(math.Ceil(x.Hypot() * float64(img.Width()))),
		asU32(math.Ceil(y.Hypot() * float64(img.Height()))),
	}
	switch im := img.(type) {
	case *interpret.StencilImage:
		im.WithStencil(func(stencil interpret.LumaData, paint interpret.Paint) {
			transform := transform.Mul(kurbo.AffineScaleNonUniform(float64(stencil.ScaleFactors[0]), float64(stencil.ScaleFactors[1])))
			key, cached := im.DecodedKey(target)
			if c, ok := paint.(interpret.Color); ok {
				r.drawImage(renderImageData{solid: &solidColorImage{
					shader:      colorShader(c),
					width:       stencil.Width,
					height:      stencil.Height,
					interpolate: stencil.Interpolate,
				}, key: key, cached: cached}, &stencil, transform)
				return
			}
			stencilRect := kurbo.NewRect(0, 0, float64(stencil.Width), float64(stencil.Height))
			shader, clips := r.setPaint(paint, transform, func() kurbo.Rect { return stencilRect }, false, 0)
			if shader == nil {
				return
			}
			defer r.popPaintClips(r.pushPaintClips(clips, interpret.FillRuleNonZero))
			r.drawImage(renderImageData{solid: &solidColorImage{
				shader:      shader,
				width:       stencil.Width,
				height:      stencil.Height,
				interpolate: stencil.Interpolate,
			}, key: key, cached: cached}, &stencil, transform)
		}, target)
	case *interpret.RasterImage:
		im.WithRGBA(func(data interpret.ImageData, alpha *interpret.LumaData) {
			sf := data.ScaleFactors()
			transform := transform.Mul(kurbo.AffineScaleNonUniform(float64(sf[0]), float64(sf[1])))
			rd := newRenderImageData(data)
			rd.key, rd.cached = im.DecodedKey(target)
			r.drawImage(rd, alpha, transform)
		}, target)
	}
}

// asU32 is the cast `as u32` of Rust: it saturates, and NaN becomes 0.
func asU32(x float64) uint32 {
	switch {
	case math.IsNaN(x) || x <= 0:
		return 0
	case x >= math.MaxUint32:
		return math.MaxUint32
	}
	return uint32(x)
}
