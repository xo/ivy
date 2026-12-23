package pub

import (
	"cmp"
	"context"
	"errors"
	"math"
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

// minLinePitch is the smallest line of the grid of a frame, in points,
// below which the parts of the frame leave out the grid.
const minLinePitch = 1

// lineFactor is the height of a line of single spacing of a paragraph
// without a line factor, for a size of 1, as drawingml draws it.
const lineFactor = 1.2

// placed is a shape of the storage Escher with its box, in EMUs from the
// center of its page.
type placed struct {
	shape *odraw.Shape
	box   odraw.Rect
}

// index maps the number of the chunk of each shape of the drawings to the
// shape and its box.
func (e *escher) index() map[int]placed {
	if e.old != nil {
		return e.old
	}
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
	pitch := linePitch(paras)
	var boxes []drawingml.FlowBox
	var slots []slot
	for _, seq := range frames {
		p, ok := d.placed[seq]
		fs := d.doc.Shapes[seq]
		if !ok || fs == nil {
			continue
		}
		var bs drawingml.BodyStyle
		c := b.chain(p.shape)
		b.bodyStyle(&bs, fs, c)
		for _, col := range d.columns(b, p, &bs) {
			bands := d.bands(b, col, fs, pitch)
			anchor := ""
			if len(bands) == 1 {
				// a frame without shapes in it aligns its text
				anchor = bs.Anchor.Or("t")
			}
			for _, r := range bands {
				boxes = append(boxes, drawingml.FlowBox{W: r.Right - r.Left, H: r.Bottom - r.Top, Anchor: anchor})
				slots = append(slots, slot{seq: seq, x: r.Left, y: r.Top})
			}
		}
	}
	h := b.text.storyHyphenation(cs.Story)
	tb := &drawingml.TextBody{Paragraphs: paras, WinBaseline: true, Hyphenate: h.on, HyphenZone: h.zone, Lang: b.text.storyLang(cs.Story)}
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

// columns returns the columns of the frame p, with the body style bs of
// its text, in points on the page, from the left: the box of the frame
// within its insets, split into the columns of bs.
func (d *Document) columns(b *builder, p placed, bs *drawingml.BodyStyle) []odraw.Rect {
	box := d.pageRect(p.box)
	ins := odraw.BodyStyle(b.chain(p.shape)).Insets
	in := odraw.Rect{
		Left:   box.Left + ins[0].Or(0),
		Top:    box.Top + ins[1].Or(0),
		Right:  box.Right - ins[2].Or(0),
		Bottom: box.Bottom - ins[3].Or(0),
	}
	if in.Right-in.Left < 1 || in.Bottom-in.Top < 1 {
		return nil
	}
	n := bs.Columns.Or(1)
	gap := max(bs.ColumnGap.Or(0), 0)
	w := (in.Right - in.Left - gap*float64(n-1)) / float64(n)
	if n < 2 || w < 1 {
		return []odraw.Rect{in}
	}
	cols := make([]odraw.Rect, n)
	for i := range cols {
		l := in.Left + float64(i)*(w+gap)
		cols[i] = odraw.Rect{Left: l, Top: in.Top, Right: l + w, Bottom: in.Bottom}
	}
	return cols
}

// linePitch returns the height in points of a line of the paragraph of
// paras with the most text, the body of a story, or 0. A line of single
// spacing is the line factor of the paragraph times the size of its
// first run with text.
func linePitch(paras []drawingml.Paragraph) float64 {
	best, pitch := 0, 0.0
	for i := range paras {
		p := &paras[i]
		n := 0
		size := 0.0
		for _, r := range p.Runs {
			if r.Text == "" {
				continue
			}
			if size == 0 {
				size = r.Style.Size.Or(0)
			}
			n += len(r.Text)
		}
		if n <= best || size <= 0 {
			continue
		}
		line := size * p.Style.LineFactor.Or(lineFactor)
		switch ls := p.Style.LineSpacing; {
		case ls.OK && ls.V.Points:
			line = ls.V.Pt
		case ls.OK:
			line *= ls.V.Pct
		}
		if line > 0 {
			best, pitch = n, line
		}
	}
	return pitch
}

// onGrid returns the first line at or below y of the grid of lines of the
// height pitch from top. A y within a 100th of a point above a line is on
// that line. A pitch under minLinePitch leaves y as it is.
func onGrid(y, top, pitch float64) float64 {
	if pitch < minLinePitch {
		return y
	}
	return top + math.Ceil((y-top)/pitch-0.01/pitch)*pitch
}

// bands returns the parts of the column in of the shape fs that hold its
// text, from the top: the column without the shapes that the text goes
// around. Beside a shape, the text goes on each side that has room for
// it, the left side first.
//
// Publisher sets the text line by line, on a grid of lines of the height
// pitch from the top of the column. A line that crosses a shape without
// room beside it moves down by whole lines. So a part below a shape
// starts on the first line of the grid below the shape: the first column
// of story 2 of poi/pub/sample-newsletter.pub starts 3 points below its
// heading, and the third one 6 points below it. A pitch of 0 leaves out
// the grid.
func (d *Document) bands(b *builder, in odraw.Rect, fs *contents.Shape, pitch float64) []odraw.Rect {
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
		bottom := onGrid(r.Bottom, in.Top, pitch)
		ys = append(ys, max(in.Top, min(r.Top, in.Bottom)), max(in.Top, min(bottom, in.Bottom)))
	}
	slices.Sort(ys)
	ys = slices.Compact(ys)
	var bands []odraw.Rect
	// last holds the indexes in bands of the parts of the interval before
	last := []int(nil)
	for i := 0; i+1 < len(ys); i++ {
		y0, y1 := ys[i], ys[i+1]
		if y1-y0 < minBandHeight {
			continue
		}
		spans := freeSpans(in.Left, in.Right, y0, y1, outs)
		if len(spans) == 0 {
			last = nil
			continue
		}
		if len(spans) == len(last) && bands[last[0]].Bottom == y0 && sameSpans(spans, bands, last) {
			for _, k := range last {
				bands[k].Bottom = y1
			}
			continue
		}
		last = last[:0:0]
		for _, sp := range spans {
			last = append(last, len(bands))
			bands = append(bands, odraw.Rect{Left: sp.l, Top: y0, Right: sp.r, Bottom: y1})
		}
	}
	return bands
}

// span is a part of a line from left to right, l to r.
type span struct{ l, r float64 }

// sameSpans reports whether spans are the left and right sides of the
// bands with the indexes idx.
func sameSpans(spans []span, bands []odraw.Rect, idx []int) bool {
	for i, k := range idx {
		if bands[k].Left != spans[i].l || bands[k].Right != spans[i].r {
			return false
		}
	}
	return true
}

// freeSpans returns the spans from left to right that none of the boxes
// outs covers between y0 and y1, in order, without the spans narrower than
// minBandWidth. Publisher puts text on each side of a shape that leaves
// room for it, as the text on both sides of the pagoda of
// poi/pub/sample-brochure.pub shows.
func freeSpans(left, right, y0, y1 float64, outs []odraw.Rect) []span {
	var blocked []span
	for _, o := range outs {
		if o.Bottom > y0 && o.Top < y1 {
			blocked = append(blocked, span{max(o.Left, left), min(o.Right, right)})
		}
	}
	slices.SortFunc(blocked, func(a, b span) int {
		return cmp.Compare(a.l, b.l)
	})
	var free []span
	at := left
	for _, s := range append(blocked, span{right, right}) {
		if s.l-at >= minBandWidth {
			free = append(free, span{at, s.l})
		}
		at = max(at, s.r)
	}
	return free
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
