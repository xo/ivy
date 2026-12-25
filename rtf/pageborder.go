package rtf

import (
	"strconv"
	"strings"

	"github.com/xo/ivy/internal/artborder"
)

// This file reads the borders of the pages of a section, from \pgbrdrt,
// \pgbrdrl, \pgbrdrb and \pgbrdrr (RTF 1.9.1), and writes them as a box in
// the margin box at the top left corner of each page, as the packages docx
// and msdoc do.

// pageBorders are the borders of the pages of a section.
type pageBorders struct {
	// sides holds the border of each side, top, left, bottom and right,
	// from the border words after its \pgbrdr word, and art the number of
	// the art border of each side, from \brdrartN, or 0.
	sides [4]border
	art   [4]int
	// opt is the value of \pgbrdroptN, which holds the PGB of MS-DOC
	// 2.9.205: bits 0 to 2 say which pages have the borders, and bits 5 to
	// 7 are 1 when the borders are measured from the edge of the page,
	// and 0 when they are measured from the text.
	opt int
	// side is 1 plus the index of the side of the last \pgbrdr word, or 0
	// after another word that starts a border.
	side int
}

// pageBorderSides maps the control words of the borders of the pages to
// their sides.
var pageBorderSides = map[string]int{"pgbrdrt": 0, "pgbrdrl": 1, "pgbrdrb": 2, "pgbrdrr": 3}

// pageBorderWord handles a control word of the borders of the pages of
// the section: a \pgbrdr word, or a border word after it. It returns false
// for another word, which also ends the border words of the side. Word
// writes \pgbrdrhead and \pgbrdrfoot, which put the header and the footer
// inside the borders, and ivy leaves them out.
func (c *converter) pageBorderWord(t token) bool {
	pb := &c.section.pageBorders
	if i, ok := pageBorderSides[t.word]; ok {
		// the border words after it are of the page, not of a cell
		pb.side, pb.sides[i], pb.art[i] = i+1, border{on: true}, 0
		c.row.side = 0
		return true
	}
	switch t.word {
	case "pgbrdropt":
		pb.opt = t.param
		return true
	case "pgbrdrhead", "pgbrdrfoot", "pgbrdrsnap":
		return true
	}
	if pb.side == 0 {
		return false
	}
	b := &pb.sides[pb.side-1]
	switch t.word {
	case "brdrw":
		b.width = min(max(t.param, 0), 1440)
	case "brsp":
		b.space = min(max(t.param, 0), 31*20)
	case "brdrcf":
		b.color = t.param
	case "brdrart":
		pb.art[pb.side-1] = min(max(t.param, 0), 1000)
	case "brdrnone":
		b.on = false
	default:
		if style, ok := strings.CutPrefix(t.word, "brdr"); ok && borderStyles[style] {
			b.style = style
			return true
		}
		pb.side = 0
		return false
	}
	return true
}

// pageBordersName returns the name of the running element of the borders
// of the pages of the section n.
func pageBordersName(n int) string {
	return "pb" + strconv.Itoa(n)
}

// pageBordersBox returns the rule of the margin box of the borders of the
// pages of the section n.
func pageBordersBox(n int) string {
	return "@top-left-corner { content: element(" + pageBordersName(n) + "); vertical-align: top; text-align: left; padding: 0 }"
}

// pageBorderRules returns the rules of the margin box of the borders of
// the pages of the current section n, for all its pages and for its first
// page, or "" for both when its pages have no borders. Bits 0 to 2 of
// \pgbrdropt put the borders on all the pages of the section, on its
// first page only, or on all its pages but the first.
func (c *converter) pageBorderRules(n int, drawn bool) (all, first string) {
	if !drawn {
		return "", ""
	}
	box := " " + pageBordersBox(n)
	switch c.section.pageBorders.opt & 7 {
	case 1:
		return "", box
	case 2:
		return box, " @top-left-corner { content: none }"
	}
	return box, ""
}

// pageSize returns the width and the height of the pages of the section in
// points, as the rule @page of closeSection gives them.
func (c *converter) pageSize() (float64, float64) {
	sec := c.section
	w := float64(min(max(sec.width, 1440), 288000)) / 20
	h := float64(min(max(sec.height, 1440), 288000)) / 20
	if sec.paper {
		p := c.d.cfg.Paper.Portrait()
		if w > h {
			p = p.Landscape()
		}
		w, h = min(max(float64(p.Width), 72), 14400), min(max(float64(p.Height), 72), 14400)
	}
	return w, h
}

// writePageBorders writes the running element of the borders of the pages
// of the current section n, and reports whether it wrote one. The element
// is a box at the distance of each border from the edge of the page, or
// from the text, as the package msdoc writes it. An art border whose
// pictures ivy.Config.ArtBorders holds draws its pictures, and another
// one draws a line 1 point wide. The \brdrw of an art border is its width
// in points times 2.5: Word writes \brdrw60 for 24 points.
func (c *converter) writePageBorders(n int) bool {
	pb := c.section.pageBorders
	var lines, art [4]string
	var size, space [4]float64
	color := [4]int{-1, -1, -1, -1}
	drawn := false
	for i, b := range pb.sides {
		if !b.on {
			continue
		}
		space[i] = float64(b.space) / 20
		if pb.art[i] > 0 {
			if name := artborder.Name(pb.art[i]); name != "" && c.artPictures().Has(name) {
				art[i], color[i] = name, c.rgb(b.color)
				size[i], drawn = min(max(float64(b.width)/2.5, 1), 31), true
				continue
			}
			b.style, b.width = "s", 20
		}
		if b.style == "" {
			continue
		}
		css, w := c.borderCSS(b)
		lines[i], size[i], drawn = css, float64(w)/20, true
	}
	if !drawn {
		return false
	}
	width, height := c.pageSize()
	sec := c.section
	// the sides are top, left, bottom and right
	left, top := space[1], space[0]
	right, bottom := width-space[3], height-space[2]
	if pb.opt>>5&7 == 0 {
		// the distance is from the text to the inside of the border
		left, top = float64(sec.left)/20-space[1]-size[1], float64(sec.top)/20-space[0]-size[0]
		right, bottom = width-float64(sec.right)/20+space[3]+size[3], height-float64(sec.bottom)/20+space[2]+size[2]
	}
	if right-left < 1 || bottom-top < 1 {
		return false
	}
	var st css
	st.set("position", "absolute")
	st.set("left", num(left)+"pt")
	st.set("top", num(top)+"pt")
	st.set("width", num(right-left)+"pt")
	st.set("height", num(bottom-top)+"pt")
	st.set("box-sizing", "border-box")
	for i, side := range [...]string{"top", "left", "bottom", "right"} {
		if lines[i] != "" {
			st.set("border-"+side, lines[i])
		}
	}
	out := &c.body.out
	out.WriteString(`<div style="position: running(` + pageBordersName(n) + `)"><div style="position: relative; height: 0">`)
	if lines != [4]string{} {
		out.WriteString(`<div style="` + attrText(st.String()) + `"></div>`)
	}
	// the art borders are in the order top, right, bottom and left
	var sides [4]string
	var widths [4]float64
	var colors [4]int
	for k, i := range [4]int{0, 3, 2, 1} {
		sides[k], widths[k], colors[k] = art[i], size[i], color[i]
	}
	for _, t := range c.artPictures().Layout(sides, widths, colors, left, top, right, bottom) {
		out.WriteString(t.HTML())
	}
	out.WriteString(`</div></div>`)
	return true
}

// rgb returns the color i of the color table as 0xRRGGBB, or -1 for the
// automatic color.
func (c *converter) rgb(i int) int {
	v, ok := strings.CutPrefix(c.color(i), "#")
	if !ok {
		return -1
	}
	n, err := strconv.ParseUint(v, 16, 32)
	if err != nil {
		return -1
	}
	return int(n)
}

// artPictures returns the pictures of Config.ArtBorders, which it adds to
// the FS of the conversion, or nil without them.
func (c *converter) artPictures() *artborder.Set {
	if c.art == nil {
		c.art = artborder.NewSet(c.d.cfg.ArtBorders, c.lim.MaxMemory, c.lim.MaxPixels, func(path string, data []byte) bool {
			c.files++
			if c.files > c.lim.MaxObjects {
				c.log.Warn("rtf: too many images, art border left out", "file", path)
				return false
			}
			c.fs.Add(path, data)
			return true
		})
	}
	return c.art
}
