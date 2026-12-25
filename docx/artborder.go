package docx

import (
	"strconv"
	"strings"

	"github.com/xo/ivy/internal/artborder"
)

// artPictures returns the pictures of Config.ArtBorders, which it adds to
// the FS of the conversion, or nil without them.
func (c *converter) artPictures() *artborder.Set {
	if c.art == nil && c.d != nil {
		c.art = artborder.NewSet(c.d.cfg.ArtBorders, c.lim.MaxMemory, c.lim.MaxPixels, func(path string, data []byte) bool {
			c.objects++
			if c.objects > c.lim.MaxObjects {
				c.log.Warn("docx: too many images, art border left out", "file", path)
				return false
			}
			c.fs.Add(path, data)
			return true
		})
	}
	return c.art
}

// artBorder returns the value of ST_Border of the border v of
// WordprocessingML, "val sz color space", such as "apples", when it is an
// art border whose pictures Config.ArtBorders holds, or "" (ECMA-376
// Part 1, 17.18.2). A value of a line, such as "single", has no pictures.
func (c *converter) artBorder(v string) string {
	f := strings.Fields(v)
	if len(f) != 4 || !c.artPictures().Has(f[0]) {
		return ""
	}
	return f[0]
}

// artSize returns the width in points of the art border v, "val sz color
// space": the size of a picture of the border. The w:sz of an art border
// is in points, from 1 to 31 (ECMA-376 Part 1, 17.6.2).
func artSize(v string) float64 {
	f := strings.Fields(v)
	if len(f) != 4 {
		return 0
	}
	return min(max(number(f[1], 0), 1), 31)
}

// artColor returns the color of the art border v, "val sz color space", as
// 0xRRGGBB, or -1 for "auto", which keeps the colors of the pictures.
func artColor(v string) int {
	f := strings.Fields(v)
	if len(f) != 4 || len(f[2]) != 6 {
		return -1
	}
	n, err := strconv.ParseUint(f[2], 16, 32)
	if err != nil {
		return -1
	}
	return int(n)
}

// writeArt writes the pictures of the art borders art of a box whose
// outside edges are at left, top, right and bottom, as Word draws them
// (artborder.Set.Layout). art holds the value of the art border of each
// side, top, right, bottom and left, or "", size the width of each side,
// and color its color, or -1.
func (c *converter) writeArt(art [4]string, size [4]float64, color [4]int, left, top, right, bottom float64) {
	for _, t := range c.artPictures().Layout(art, size, color, left, top, right, bottom) {
		c.w.WriteString(t.HTML())
	}
}
