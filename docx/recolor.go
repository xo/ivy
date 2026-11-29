package docx

import (
	"bytes"
	"image/png"
	"strconv"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/ooxml"
	"github.com/xo/ivy/internal/raster"
)

// recolorKey names a picture with its colors changed.
type recolorKey struct {
	part string
	r    drawingml.Recolor
}

// vmlRecolor returns the change of the colors of the picture of the
// v:imagedata d: its gain and its black level, which are the contrast and
// the brightness of Office Drawing (MS-ODRAW 2.3.23.10 and 2.3.23.11), and
// its gray and its black and white. Word washes a watermark out with a
// gain of 0.3 and a black level of 0.35, which gives 0.3 x + 0.805 to each
// channel x.
func vmlRecolor(d roxmltree.Node) drawingml.Recolor {
	var r drawingml.Recolor
	if g, ok := vmlFraction(ooxml.Attr(d, "gain")); ok && g >= 0 && g != 1 {
		r.Contrast = drawingml.ContrastOf(g)
	}
	if b, ok := vmlFraction(ooxml.Attr(d, "blacklevel")); ok {
		// the black level is half the brightness
		r.Bright = max(-1, min(2*b, 1))
	}
	switch {
	case vmlTrue(ooxml.Attr(d, "bilevel")):
		r.BiLevel, r.Threshold = true, 0.5
	case vmlTrue(ooxml.Attr(d, "grayscale")):
		r.Gray = true
	}
	return r
}

// vmlTrue reports whether the boolean of VML s is true.
func vmlTrue(s string) bool {
	return s == "t" || s == "true" || s == "on" || s == "1"
}

// imageFile returns the path in fs of the picture of the part name with
// its colors changed by r, as a PNG file, and true. For an r that changes
// nothing, it returns the file of the part. It returns false when it
// cannot change the colors, such as for a metafile, and then the path of
// the file of the part, which is "" when the part cannot be read.
func (c *converter) imageFile(name string, r drawingml.Recolor) (string, bool) {
	if r.Zero() {
		p, _ := c.file(name)
		return p, true
	}
	k := recolorKey{name, r}
	if p, ok := c.recolored[k]; ok {
		if p != "" {
			return p, true
		}
		p, _ := c.file(name)
		return p, false
	}
	c.recolored[k] = ""
	p, ok := c.file(name)
	if !ok {
		return "", false
	}
	buf, err := c.d.doc.ReadPart(name)
	if err != nil {
		return p, false
	}
	img, err := raster.Decode(c.ctx, buf, c.lim)
	if err != nil {
		return p, false
	}
	c.objects++
	if c.objects > c.lim.MaxObjects {
		return p, false
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, r.Apply(img)); err != nil {
		return p, false
	}
	q := "media/" + strconv.Itoa(c.objects) + ".png"
	c.fs.Add(q, out.Bytes())
	c.recolored[k] = q
	return q, true
}
