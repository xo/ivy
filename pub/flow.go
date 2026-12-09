package pub

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/pub/internal/contents"
)

// flowName is the name of the document of a flow in its file system.
const flowName = "story.html"

// The properties of the space between a shape and the text that goes
// around it (MS-ODRAW 2.3.4).
const (
	propWrapLeft   = 0x0384
	propWrapTop    = 0x0385
	propWrapRight  = 0x0386
	propWrapBottom = 0x0387
)

// The limits of the parts of a frame that the text goes around: the
// narrowest and the shortest part, in points, that holds text.
const (
	minBandWidth  = 24
	minBandHeight = 1
)

// placed is a shape of the storage Escher with its box, in EMUs from the
// center of its page.
type placed struct {
	shape *odraw.Shape
	box   odraw.Rect
}

// index maps the number of the chunk of each shape of the drawings to the
// shape and its box.
func (e *escher) index() map[int]placed {
	m := make(map[int]placed)
	for _, dr := range e.drawings {
		if dr.Root == nil {
			continue
		}
		for _, top := range dr.Root.Children {
			if !top.IsGroup() {
				if seq, ok := shapeSeq(top); ok {
					if r, ok := clientAnchor(top); ok {
						m[seq] = placed{shape: top, box: r}
					}
				}
				continue
			}
			odraw.Walk(top, nil, clientAnchor, func(sh *odraw.Shape, t *odraw.Transform) {
				if seq, ok := shapeSeq(sh); ok && sh.HasAnchor {
					m[seq] = placed{shape: sh, box: t.Apply(sh.Anchor)}
				}
			})
		}
	}
	return m
}

// slot is a part of a frame that holds a page of a flow: the frame and the
// top left corner of the part on the page, in points.
type slot struct {
	seq  int
	x, y float64
}

// flow is the text of a story laid out in the parts of its frames: the
// frames that the story flows through, without the shapes that the text
// goes around. Page n of the book is the slot n.
type flow struct {
	book  *layout.Book
	slots []slot
}

// usesFlow reports whether the text of the frame cs, with the properties
// c of its shape, goes through a flow: the text of linked frames, and the
// text of a frame at the top of its box, without columns, which goes
// around other shapes and stops at the bottom of the frame as Publisher
// stops it.
func (b *builder) usesFlow(cs *contents.Shape, c odraw.Chain) bool {
	if len(b.d.doc.Frames[cs.Story]) > 1 {
		return true
	}
	bs := odraw.BodyStyle(c)
	if n, ok := c.Get(propColumns); ok && n > 1 {
		return false
	}
	if rot, ok := c.Get(odraw.PropRotation); ok && rot != 0 {
		return false
	}
	return cs.VAlign == 0 && bs.Anchor.Or("t") == "t" && bs.Vert.Or("horz") == "horz"
}

// flowOf returns the flow of the story of the frame cs, or nil. The lock
// of d must be held.
func (d *Document) flowOf(b *builder, cs *contents.Shape) *flow {
	if f, ok := d.flows[cs.Story]; ok {
		return f
	}
	d.flows[cs.Story] = nil
	if d.placed == nil {
		d.placed = d.escher.index()
	}
	paras, ok := b.text.storyText(cs.Story)
	if !ok || len(paras) == 0 {
		return nil
	}
	frames := d.doc.Frames[cs.Story]
	if len(frames) == 0 {
		frames = []int{cs.Seq}
	}
	var boxes []drawingml.FlowBox
	var slots []slot
	for _, seq := range frames {
		p, ok := d.placed[seq]
		fs := d.doc.Shapes[seq]
		if !ok || fs == nil {
			continue
		}
		for _, r := range d.bands(b, p, fs) {
			boxes = append(boxes, drawingml.FlowBox{W: r.Right - r.Left, H: r.Bottom - r.Top})
			slots = append(slots, slot{seq: seq, x: r.Left, y: r.Top})
		}
	}
	tb := &drawingml.TextBody{Paragraphs: paras, WinBaseline: true}
	tb.Number()
	doc, ok := tb.FlowHTML(nil, boxes)
	if !ok {
		return nil
	}
	var fsys memfs.FS
	fsys.Add(flowName, []byte(doc))
	opts := layout.BookOptions{
		Limits:      d.cfg.Limits,
		Logger:      d.cfg.Logger,
		FontFiles:   d.cfg.Fonts,
		SystemFonts: d.cfg.SystemFonts,
	}
	if d.fontConfig == nil {
		d.fontConfig = opts.NewFontConfiguration()
	}
	opts.FontConfig = d.fontConfig
	f := &flow{
		book:  layout.NewBook(layout.Source{FS: &fsys, Documents: []string{flowName}}, opts),
		slots: slots,
	}
	d.flows[cs.Story] = f
	return f
}

// pageRect returns the box r, in EMUs from the center of the page, in
// points from the top left corner of the page.
func (d *Document) pageRect(r odraw.Rect) odraw.Rect {
	w, h := d.pageSize()
	return odraw.Rect{
		Left:   (r.Left + w/2) / emuPerPoint,
		Top:    (r.Top + h/2) / emuPerPoint,
		Right:  (r.Right + w/2) / emuPerPoint,
		Bottom: (r.Bottom + h/2) / emuPerPoint,
	}
}

// bands returns the parts of the frame p of the shape fs that hold its
// text, from the top: the box of the frame within its insets, without the
// shapes that the text goes around. A part goes on the wider side of the
// shapes beside it.
func (d *Document) bands(b *builder, p placed, fs *contents.Shape) []odraw.Rect {
	box := d.pageRect(p.box)
	bs := odraw.BodyStyle(b.chain(p.shape))
	in := odraw.Rect{
		Left:   box.Left + bs.Insets[0].Or(0),
		Top:    box.Top + bs.Insets[1].Or(0),
		Right:  box.Right - bs.Insets[2].Or(0),
		Bottom: box.Bottom - bs.Insets[3].Or(0),
	}
	if in.Right-in.Left < 1 || in.Bottom-in.Top < 1 {
		return nil
	}
	var outs []odraw.Rect
	for _, seq := range fs.Wrap {
		q, ok := d.placed[seq]
		if !ok || seq == fs.Seq {
			continue
		}
		c := b.chain(q.shape)
		r := d.pageRect(q.box)
		r.Left -= float64(c.Value(propWrapLeft, 0)) / emuPerPoint
		r.Top -= float64(c.Value(propWrapTop, 0)) / emuPerPoint
		r.Right += float64(c.Value(propWrapRight, 0)) / emuPerPoint
		r.Bottom += float64(c.Value(propWrapBottom, 0)) / emuPerPoint
		if r.Right > in.Left && r.Left < in.Right && r.Bottom > in.Top && r.Top < in.Bottom {
			outs = append(outs, r)
		}
	}
	if len(outs) == 0 {
		return []odraw.Rect{in}
	}
	ys := []float64{in.Top, in.Bottom}
	for _, r := range outs {
		ys = append(ys, max(in.Top, min(r.Top, in.Bottom)), max(in.Top, min(r.Bottom, in.Bottom)))
	}
	slices.Sort(ys)
	ys = slices.Compact(ys)
	var bands []odraw.Rect
	for i := 0; i+1 < len(ys); i++ {
		y0, y1 := ys[i], ys[i+1]
		if y1-y0 < minBandHeight {
			continue
		}
		l, r, ok := freeSpan(in.Left, in.Right, y0, y1, outs)
		if !ok {
			continue
		}
		if n := len(bands); n > 0 && bands[n-1].Bottom == y0 && bands[n-1].Left == l && bands[n-1].Right == r {
			bands[n-1].Bottom = y1
			continue
		}
		bands = append(bands, odraw.Rect{Left: l, Top: y0, Right: r, Bottom: y1})
	}
	return bands
}

// freeSpan returns the widest span from left to right that none of the
// boxes outs covers between y0 and y1, and false if it is narrower than
// minBandWidth.
func freeSpan(left, right, y0, y1 float64, outs []odraw.Rect) (float64, float64, bool) {
	type span struct{ l, r float64 }
	var blocked []span
	for _, o := range outs {
		if o.Bottom > y0 && o.Top < y1 {
			blocked = append(blocked, span{max(o.Left, left), min(o.Right, right)})
		}
	}
	slices.SortFunc(blocked, func(a, b span) int {
		return cmp.Compare(a.l, b.l)
	})
	best, at := span{}, left
	for _, s := range append(blocked, span{right, right}) {
		if s.l-at > best.r-best.l {
			best = span{at, s.l}
		}
		at = max(at, s.r)
	}
	return best.l, best.r, best.r-best.l >= minBandWidth
}

// addFlow adds the text of the frame cs from the flow f.
func (b *builder) addFlow(f *flow, cs *contents.Shape) {
	for n, s := range f.slots {
		if s.seq != cs.Seq {
			continue
		}
		m := okage.TransformFromTranslate(float32(s.x), float32(s.y))
		b.scene.Add(m, func(ctx context.Context, dev display.Device, scale float64) error {
			err := f.book.Draw(ctx, n, dev, okage.IdentityTransform(), scale)
			if errors.Is(err, ivy.ErrPageRange) {
				// the story ends in an earlier part
				return nil
			}
			return err
		})
	}
}
