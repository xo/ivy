package pptx

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/ooxml"
)

// controls draws the pictures of the ActiveX controls of the slide, the
// p:control elements of p:cSld/p:controls. PowerPoint draws the picture
// that the file keeps of a control: the p:pic of the control, which
// PowerPoint 2010 and later write, or else the v:imagedata of the shape of
// the legacy VML drawing whose o:spid names the control, in the box of the
// style of that shape. Page 26 of poi/pptx/keyframes.pptx shows a Windows
// Media Player so.
func (s *slide) controls() {
	cSld, ok := child(s.root, "cSld")
	if !ok {
		return
	}
	list, ok := child(cSld, "controls")
	if !ok {
		return
	}
	for c := range list.Children() {
		if !c.IsElement() {
			continue
		}
		switch c.TagName().Name() {
		case "control":
			s.control(c)
		case "AlternateContent":
			// the choice names the control by its spid, and the fallback
			// holds it with its picture
			if fb, ok := child(c, "Fallback"); ok {
				if ctl, ok := child(fb, "control"); ok {
					s.control(ctl)
					continue
				}
			}
			if ch, ok := child(c, "Choice"); ok {
				if ctl, ok := child(ch, "control"); ok {
					s.control(ctl)
				}
			}
		}
	}
}

// control draws the picture of the control c.
func (s *slide) control(c roxmltree.Node) {
	if _, ok := child(c, "pic"); ok {
		s.tree(s.pics, false).Draw(c, okage.IdentityTransform())
		return
	}
	spid := ooxml.Attr(c, "spid")
	if spid == "" || s.pics == nil {
		return
	}
	shape, target, ok := s.vmlShape("_x0000_s" + spid)
	if !ok {
		return
	}
	x, y, w, h, ok := vmlBox(ooxml.Attr(shape, "style"))
	if !ok {
		return
	}
	var pic *drawingml.Picture
	for d := range shape.Children() {
		if d.IsElement() && d.TagName().Name() == "imagedata" {
			pic = s.p.picturesOf(target).Picture(ooxml.Attr(d, "relid"))
			break
		}
	}
	if pic == nil {
		return
	}
	g, _ := drawingml.Preset("rect")
	paths, _ := drawingml.Evaluated(g, nil, w, h, s.cfg.Log())
	s.scene.AddFigure(&drawingml.Figure{
		Transform: okage.TransformFromTranslate(float32(x), float32(y)),
		W:         w,
		H:         h,
		Paths:     paths,
		Fill:      drawingml.Paint{Kind: drawingml.PaintPicture, Opacity: 1, Picture: pic},
	})
}

// vmlShape returns the v:shape of the legacy VML drawings of the slide
// whose ID or o:spid is id, with the name of its part.
func (s *slide) vmlShape(id string) (roxmltree.Node, string, bool) {
	for _, r := range s.pics.rels {
		if r.External || !strings.HasSuffix(r.Type, "/vmlDrawing") {
			continue
		}
		doc, err := s.p.part(r.Target)
		if err != nil {
			s.cfg.Log().Debug("pptx: VML drawing left out", "part", r.Target, "err", err)
			continue
		}
		for e := range doc.RootElement().Descendants() {
			if e.IsElement() && e.TagName().Name() == "shape" && (ooxml.Attr(e, "id") == id || ooxml.Attr(e, "spid") == id) {
				return e, r.Target, true
			}
		}
	}
	return roxmltree.Node{}, "", false
}

// vmlBox returns the box of the style of a VML shape in points: its left,
// top, width and height. It returns false for a style without a width or
// a height.
func vmlBox(style string) (x, y, w, h float64, ok bool) {
	for decl := range strings.SplitSeq(style, ";") {
		name, value, found := strings.Cut(decl, ":")
		if !found {
			continue
		}
		v, ok := vmlLength(strings.TrimSpace(value))
		if !ok {
			continue
		}
		switch strings.TrimSpace(name) {
		case "left", "margin-left":
			x = v
		case "top", "margin-top":
			y = v
		case "width":
			w = v
		case "height":
			h = v
		}
	}
	return x, y, w, h, w > 0 && h > 0
}

// vmlLength parses a length of CSS of a VML style in points. A number
// without a unit is in pixels.
func vmlLength(s string) (float64, bool) {
	units := []struct {
		suffix string
		scale  float64
	}{
		{"pt", 1}, {"in", 72}, {"cm", 72 / 2.54}, {"mm", 72 / 25.4}, {"px", 0.75}, {"pc", 12}, {"", 0.75},
	}
	for _, u := range units {
		if !strings.HasSuffix(s, u.suffix) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
		if err != nil {
			return 0, false
		}
		return v * u.scale, true
	}
	return 0, false
}

// vmlText returns the text of a legacy VML drawing without the markers of
// its conditional sections, such as "<![if gte mso 9]>" and "<![endif]>",
// which are not XML.
func vmlText(buf []byte) []byte {
	if !bytes.Contains(buf, []byte("<![if")) {
		return buf
	}
	var out []byte
	for {
		i := bytes.Index(buf, []byte("<!["))
		if i < 0 {
			return append(out, buf...)
		}
		out = append(out, buf[:i]...)
		rest := buf[i:]
		if !bytes.HasPrefix(rest, []byte("<![if")) && !bytes.HasPrefix(rest, []byte("<![endif]>")) {
			// a CDATA section stays
			out = append(out, rest[:3]...)
			buf = rest[3:]
			continue
		}
		end := bytes.IndexByte(rest, '>')
		if end < 0 {
			return out
		}
		buf = rest[end+1:]
	}
}
