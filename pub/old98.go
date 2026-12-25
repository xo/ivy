package pub

import (
	"github.com/xo/magic/cfb"

	"github.com/xo/ivy/internal/msole"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/pub/internal/contents"
)

// open98 sets the pages of a publication of Publisher 98 from the model
// doc of its stream Contents and from the text of the file f. A file
// without the storage Quill, or without pages, keeps its thumbnail.
func (d *Document) open98(f *cfb.File, doc *contents.Document) {
	lim := d.cfg.Limits
	if len(doc.Pages) == 0 || !msole.Has(f, streamQuill) {
		return
	}
	q, err := msole.ReadStream(f, streamQuill, lim)
	if err != nil {
		return
	}
	d.quill = readQuill(q, lim.MaxObjects, lim.MaxMemory)
	d.doc = doc
	d.escher = escher98(doc)
	d.pics = odraw.NewPictures(nil, nil, d.cfg)
}

// escher98 returns the shapes of the publication doc of Publisher 98 as
// shapes of Office Drawing, with their boxes.
func escher98(doc *contents.Document) *escher {
	e := &escher{old: make(map[int]placed, len(doc.Shapes))}
	for seq, cs := range doc.Shapes {
		o := cs.Old98
		if o == nil {
			continue
		}
		sh := &odraw.Shape{Type: odraw.SptRectangle}
		switch o.Kind {
		case contents.Old98Ellipse:
			sh.Type = odraw.SptEllipse
		case contents.Old98Line:
			sh.Type = odraw.SptLine
		case contents.Old98Text:
			sh.Type = odraw.SptTextBox
		}
		p := &sh.Props
		filled := uint32(odraw.FillUseFilled)
		if o.Filled {
			filled |= odraw.FillFilled
			p.Set(odraw.PropFillColor, o.Fill)
		}
		p.Set(odraw.PropFillBools, filled)
		line := uint32(odraw.LineUseLine)
		if l := outline98(o); l.Width > 0 {
			line |= odraw.LineLine
			p.Set(odraw.PropLineColor, l.RGB)
			p.Set(odraw.PropLineWidth, uint32(l.Width*emuPerPoint))
		}
		p.Set(odraw.PropLineBools, line)
		if o.HasInsets {
			for i, id := range []uint16{odraw.PropTextLeft, odraw.PropTextTop, odraw.PropTextRight, odraw.PropTextBottom} {
				p.Set(id, uint32(o.Insets[i]))
			}
		}
		e.old[seq] = placed{shape: sh, box: odraw.Rect{
			Left:   float64(min(o.Left, o.Right)),
			Top:    float64(min(o.Top, o.Bottom)),
			Right:  float64(max(o.Left, o.Right)),
			Bottom: float64(max(o.Top, o.Bottom)),
		}}
	}
	return e
}

// outline98 returns the line of the outline of the shape o. A rectangle
// of Publisher 98 has a line for each side. The outline takes the widest
// of them, which is each side when they are the same, as the corpus shows
// them.
func outline98(o *contents.Old98) contents.Line98 {
	l := o.Lines[0]
	for _, s := range o.Lines[1:] {
		if s.Width > l.Width {
			l = s
		}
	}
	return l
}
