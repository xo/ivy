package docx

import (
	"bytes"
	"fmt"
	"image/png"
	"io"
	"math"
	"strings"
)

// artPicture is a picture of an art border in the FS of the conversion,
// with its size in pixels.
type artPicture struct {
	path string
	w, h int
}

// maxArtTiles is the number of pictures that a side of an art border
// repeats at most.
const maxArtTiles = 500

// artPicture returns the picture name of Config.ArtBorders, such as
// "apples_top.png", copied into the FS of the conversion, or false when
// the file is missing or is not a PNG file.
func (c *converter) artPicture(name string) (artPicture, bool) {
	if c.art == nil {
		c.art = map[string]artPicture{}
	}
	if p, ok := c.art[name]; ok {
		return p, p.path != ""
	}
	c.art[name] = artPicture{}
	fsys := c.d.cfg.ArtBorders
	if fsys == nil {
		return artPicture{}, false
	}
	c.objects++
	if c.objects > c.lim.MaxObjects {
		c.log.Warn("docx: too many images, art border left out", "file", name)
		return artPicture{}, false
	}
	buf, err := readArt(c, name)
	if err != nil {
		c.log.Debug("docx: art border left out", "file", name, "err", err)
		return artPicture{}, false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > c.lim.MaxPixels {
		c.log.Debug("docx: art border left out", "file", name, "err", err)
		return artPicture{}, false
	}
	p := artPicture{path: "art/" + name, w: cfg.Width, h: cfg.Height}
	c.fs.Add(p.path, buf)
	c.art[name] = p
	return p, true
}

// readArt reads the file name of Config.ArtBorders, within the memory of
// the limits.
func readArt(c *converter, name string) ([]byte, error) {
	f, err := c.d.cfg.ArtBorders.Open(name)
	if err != nil {
		return nil, fmt.Errorf("opening the art border %s: %w", name, err)
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, c.lim.MaxMemory+1))
	if err != nil {
		return nil, fmt.Errorf("reading the art border %s: %w", name, err)
	}
	if int64(len(buf)) > c.lim.MaxMemory {
		return nil, fmt.Errorf("the art border %s is larger than %d bytes", name, c.lim.MaxMemory)
	}
	return buf, nil
}

// artBorder returns the value of ST_Border of the border v of
// WordprocessingML, "val sz color space", such as "apples", when it is an
// art border whose pictures Config.ArtBorders holds, or "" (ECMA-376
// Part 1, 17.18.2). A value of a line, such as "single", has no pictures.
func (c *converter) artBorder(v string) string {
	f := strings.Fields(v)
	if len(f) != 4 || c.d == nil || c.d.cfg.ArtBorders == nil {
		return ""
	}
	for _, r := range f[0] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return ""
		}
	}
	if _, ok := c.artPicture(f[0] + "_top.png"); !ok {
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

// artSides are the sides of a box, in the order of the borders of a page,
// with the parts of their pictures.
var artSides = [4]string{"top", "right", "bottom", "left"}

// writeArt writes the pictures of the art borders art of a box whose
// outside edges are at left, top, right and bottom, as Word draws them. art
// holds the value of the art border of each side, top, right, bottom and
// left, or "", and size the width of each side. A corner is a picture as
// wide as its sides, from the art border of the top or the bottom side, or
// else of the left or the right side. Each side repeats its picture
// between the corners: a whole number of times, as many as fit best at the
// width of the side, stretched to fill the side.
func (c *converter) writeArt(art [4]string, size [4]float64, left, top, right, bottom float64) {
	// corner returns the value and the size of the corner of the side h
	// (top or bottom) and the side v (left or right)
	corner := func(h, v int) (string, float64, float64) {
		w, ht := size[v], size[h]
		if art[v] == "" {
			w = ht
		}
		if art[h] == "" {
			ht = w
		}
		if art[h] != "" {
			return art[h], w, ht
		}
		return art[v], w, ht
	}
	type box struct {
		x, y, w, h float64
	}
	var corners [4]box
	for i, k := range [4]struct {
		h, v int
		part string
	}{{0, 3, "topLeft"}, {0, 1, "topRight"}, {2, 1, "bottomRight"}, {2, 3, "bottomLeft"}} {
		val, w, h := corner(k.h, k.v)
		b := box{x: left, y: top, w: w, h: h}
		if k.v == 1 {
			b.x = right - w
		}
		if k.h == 2 {
			b.y = bottom - h
		}
		corners[i] = b
		if val != "" {
			c.artImage(val+"_"+k.part+".png", b.x, b.y, b.w, b.h)
		}
	}
	for i, val := range art {
		if val == "" {
			continue
		}
		p, ok := c.artPicture(val + "_" + artSides[i] + ".png")
		if !ok {
			continue
		}
		// the side runs between its corners
		horizontal := i == 0 || i == 2
		var from, to, at, length float64
		switch i {
		case 0:
			from, to, at = corners[0].x+corners[0].w, corners[1].x, top
		case 1:
			from, to, at = corners[1].y+corners[1].h, corners[2].y, right-size[i]
		case 2:
			from, to, at = corners[3].x+corners[3].w, corners[2].x, bottom-size[i]
		case 3:
			from, to, at = corners[0].y+corners[0].h, corners[3].y, left
		}
		if horizontal {
			length = size[i] * float64(p.w) / float64(p.h)
		} else {
			length = size[i] * float64(p.h) / float64(p.w)
		}
		if to-from < 0.5 || length <= 0 {
			continue
		}
		n := min(max(math.Round((to-from)/length), 1), maxArtTiles)
		step := (to - from) / n
		for k := range int(n) {
			// the pictures meet at the same rounded edge
			s, e := round(from+float64(k)*step), round(from+float64(k+1)*step)
			if horizontal {
				c.artTile(p.path, s, at, e-s, size[i])
			} else {
				c.artTile(p.path, at, s, size[i], e-s)
			}
		}
	}
}

// artImage writes the picture name of Config.ArtBorders at x and y, w by
// h points.
func (c *converter) artImage(name string, x, y, w, h float64) {
	if p, ok := c.artPicture(name); ok {
		c.artTile(p.path, x, y, w, h)
	}
}

// artTile writes the picture of the path src of the FS at x and y, w by h
// points.
func (c *converter) artTile(src string, x, y, w, h float64) {
	c.w.WriteString(`<img src="` + attrText(src) + `" alt="" style="position: absolute; left: ` + pt(x) +
		`; top: ` + pt(y) + `; width: ` + pt(w) + `; height: ` + pt(h) + `"/>`)
}
