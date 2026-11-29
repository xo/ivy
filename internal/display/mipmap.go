package display

import (
	"image"
	"math"

	"github.com/xo/okage"
)

// maxMipLevel is the number of times that the device halves an image at
// most.
const maxMipLevel = 16

// mipKey names an image of DrawImage halved level times.
type mipKey struct {
	img   image.Image
	level int
}

// mipLevel returns the number of times that DrawImage halves an image of
// size that the transform t draws, so that the bilinear filter samples
// each pixel of the target from no more than two pixels of the halved
// image across. Without it, the filter skips the pixels between its
// samples, and a thin line of a picture drawn at less than half its size
// disappears, such as the line of an art border of Word.
func mipLevel(t okage.Transform, size image.Point) int {
	sx := math.Hypot(float64(t.SX), float64(t.KY))
	sy := math.Hypot(float64(t.KX), float64(t.SY))
	s := max(sx, sy)
	if s <= 0 || s != s {
		return 0
	}
	k := 0
	for s <= 0.5 && size.X>>k > 1 && size.Y>>k > 1 && k < maxMipLevel {
		s *= 2
		k++
	}
	return k
}

// mipmap returns the pixmap pm of img halved level times, with a box
// filter on the premultiplied pixels. The device keeps each level.
func (d *OkageDevice) mipmap(img image.Image, pm *okage.Pixmap, level int) *okage.Pixmap {
	if level <= 0 {
		return pm
	}
	key := mipKey{img, level}
	if v, ok := d.images.Load(key); ok {
		m, _ := v.(*okage.Pixmap)
		return m
	}
	src := d.mipmap(img, pm, level-1)
	if src == nil {
		return nil
	}
	m := halve(src)
	v, _ := d.images.LoadOrStore(key, m)
	m, _ = v.(*okage.Pixmap)
	return m
}

// halve returns the pixmap src at half its size, rounded up. Each pixel is
// the mean of the 2 by 2 pixels of src that it covers, or of fewer at the
// right and the bottom edges.
func halve(src *okage.Pixmap) *okage.Pixmap {
	w, h := int(src.Width()), int(src.Height())
	w2, h2 := (w+1)/2, (h+1)/2
	dst, ok := okage.NewPixmap(uint32(w2), uint32(h2))
	if !ok {
		return nil
	}
	s, out := src.Data(), dst.DataMut()
	for y := range h2 {
		y0, y1 := 2*y, min(2*y+1, h-1)
		for x := range w2 {
			x0, x1 := 2*x, min(2*x+1, w-1)
			n := uint32((x1 - x0 + 1) * (y1 - y0 + 1))
			o := 4 * (y*w2 + x)
			for c := range 4 {
				sum := uint32(s[4*(y0*w+x0)+c])
				if x1 != x0 {
					sum += uint32(s[4*(y0*w+x1)+c])
				}
				if y1 != y0 {
					sum += uint32(s[4*(y1*w+x0)+c])
					if x1 != x0 {
						sum += uint32(s[4*(y1*w+x1)+c])
					}
				}
				out[o+c] = uint8((sum + n/2) / n)
			}
		}
	}
	return dst
}
