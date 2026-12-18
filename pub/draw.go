package pub

import (
	"context"
	"errors"
	"fmt"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/pub/internal/contents"
)

// emuPerPoint is the number of EMUs in a point.
const emuPerPoint = 12700

// The properties of the columns of a text frame, in the tertiary
// properties of its shape.
const (
	propColumns   = 0x008C
	propColumnGap = 0x008D
)

// defaultPageSize is the size of a page in EMUs when the stream Contents
// gives none: the letter size of 8.5 by 11 inches.
var defaultPageSize = [2]int64{8.5 * contents.EMUPerInch, 11 * contents.EMUPerInch}

// builder builds the scene of a page.
type builder struct {
	d     *Document
	scene *drawingml.Scene
	style *odraw.Style
	text  *textStyle
	// w and h are the size of the page in EMUs.
	w, h float64
	// figures are the figures of the scene, in order, for the tests.
	figures []*drawingml.Figure
}

// pageSize returns the size of the pages in EMUs.
func (d *Document) pageSize() (float64, float64) {
	w, h := d.doc.Width, d.doc.Height
	if w <= 0 || h <= 0 || w > 1<<36 || h > 1<<36 {
		w, h = defaultPageSize[0], defaultPageSize[1]
	}
	return float64(w), float64(h)
}

// color resolves a color of Publisher: an index of the palette of the
// publication when its high byte is 8, else the bytes red, green and blue.
func (d *Document) color(v uint32) drawingml.RGBA {
	if v>>24 == 0x08 {
		return d.paletteColor(v & 0xFFFFFF)
	}
	return odraw.RGB(uint8(v), uint8(v>>8), uint8(v>>16))
}

// paletteColor returns the color i of the palette. An entry without a color
// is black.
func (d *Document) paletteColor(i uint32) drawingml.RGBA {
	if int64(i) < int64(len(d.doc.Palette)) {
		if pc := d.doc.Palette[i]; pc.OK {
			return odraw.RGB(uint8(pc.RGB), uint8(pc.RGB>>8), uint8(pc.RGB>>16))
		}
	}
	return drawingml.Black
}

// buildPage builds the page n, with its master page behind it.
func (d *Document) buildPage(ctx context.Context, n int) (*page, error) {
	w, h := d.pageSize()
	b := &builder{d: d, scene: drawingml.NewScene(d.cfg), w: w, h: h}
	b.style = &odraw.Style{
		Scheme:     d.paletteColor,
		Picture:    d.picture,
		Background: drawingml.White,
		Log:        d.cfg.Log(),
		Fonts:      d.fonts(),
	}
	if d.quill != nil {
		if d.faces == nil {
			d.faces = &fontFaces{db: d.fonts()}
		}
		b.text = &textStyle{q: d.quill, color: d.color, faces: d.faces, page: n + 1}
		if d.doc.Old98 {
			b.text.old98 = true
			b.text.bare = func(v uint32) drawingml.RGBA {
				c := d.doc.Color98(v)
				return odraw.RGB(uint8(c), uint8(c>>8), uint8(c>>16))
			}
		}
	}
	pg := &page{scene: b.scene, w: w / emuPerPoint, h: h / emuPerPoint, n: n}
	defer func() {
		pg.figures = b.figures
	}()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("reading page %d: %w", n+1, err)
	}
	b.fillPage(drawingml.Solid(drawingml.White))
	if n >= len(d.doc.Pages) {
		return pg, nil
	}
	p := d.doc.Pages[n]
	if m, ok := d.doc.Masters[p.Master]; ok {
		b.addShapes(m)
	}
	b.addShapes(p)
	return pg, nil
}

// add adds the figure f to the scene.
func (b *builder) add(f *drawingml.Figure) {
	b.figures = append(b.figures, f)
	b.scene.AddFigure(f)
}

// fillPage fills the whole page with pt.
func (b *builder) fillPage(pt drawingml.Paint) {
	w, h := b.w/emuPerPoint, b.h/emuPerPoint
	box, ok := okage.RectFromXYWH(0, 0, float32(w), float32(h))
	if !ok {
		return
	}
	b.add(&drawingml.Figure{
		Transform: okage.IdentityTransform(),
		W:         w,
		H:         h,
		Paths:     []drawingml.Path{{Path: okage.PathFromRect(box)}},
		Fill:      pt,
		Line:      drawingml.Line{Paint: drawingml.Paint{Kind: drawingml.PaintNone}},
	})
}

// addShapes adds the shapes of the page p, in the order of the drawings of
// the storage Escher.
func (b *builder) addShapes(p *contents.Page) {
	on := make(map[int]bool, len(p.Shapes))
	for _, s := range p.Shapes {
		on[s] = true
	}
	lim := b.d.cfg.Limits
	if old := b.d.escher.old; old != nil {
		// a publication of Publisher 98 draws its shapes in the order of
		// the list of the page
		for _, s := range p.Shapes {
			if pl, ok := old[s]; ok && b.scene.Len() < lim.MaxObjects {
				b.addShape(pl.shape, s, pl.box)
			}
		}
		return
	}
	for _, dr := range b.d.escher.drawings {
		if dr.Root == nil {
			continue
		}
		for _, top := range dr.Root.Children {
			seq, ok := shapeSeq(top)
			if !ok || !on[seq] || top.Flags&odraw.FSPDeleted != 0 {
				continue
			}
			if !top.IsGroup() {
				if r, ok := clientAnchor(top); ok && b.scene.Len() < lim.MaxObjects {
					b.addShape(top, seq, r)
				}
				continue
			}
			odraw.Walk(top, nil, clientAnchor, func(sh *odraw.Shape, t *odraw.Transform) {
				if sh.HasAnchor && b.scene.Len() < lim.MaxObjects {
					seq, _ := shapeSeq(sh)
					b.addShape(sh, seq, t.Apply(sh.Anchor))
				}
			})
		}
	}
}

// chain returns the properties of the shape sh, then the default
// properties of the drawing group.
func (b *builder) chain(sh *odraw.Shape) odraw.Chain {
	return odraw.Chain{&sh.Props, &b.d.escher.defaults}
}

// addShape adds the shape sh of the chunk seq in the box r, in EMUs from
// the center of the page.
func (b *builder) addShape(sh *odraw.Shape, seq int, r odraw.Rect) {
	c := b.chain(sh)
	if odraw.Hidden(c) {
		return
	}
	x, y := b.w/2, b.h/2
	box := odraw.Rect{
		Left:   (r.Left + x) / emuPerPoint,
		Top:    (r.Top + y) / emuPerPoint,
		Right:  (r.Right + x) / emuPerPoint,
		Bottom: (r.Bottom + y) / emuPerPoint,
	}
	cs := b.d.doc.Shapes[seq]
	if cs != nil && cs.Table != nil {
		b.addTable(sh, c, cs, box)
		return
	}
	f := b.style.Figure(sh, c, box)
	if f == nil {
		return
	}
	var fl *flow
	if cs != nil && cs.HasStory && b.text != nil {
		frames := b.d.doc.Frames[cs.Story]
		if b.usesFlow(cs, c) {
			fl = b.d.flowOf(b, cs)
		}
		if fl == nil && (len(frames) < 2 || frames[0] == cs.Seq) {
			// a story without a flow goes in its first frame
			f.Text = b.textBody(cs, c)
		}
	}
	b.add(f)
	if fl != nil {
		b.addFlow(fl, cs)
	}
}

// textBody returns the text of the frame cs, with the properties c of its
// shape, or nil.
func (b *builder) textBody(cs *contents.Shape, c odraw.Chain) *drawingml.TextBody {
	paras, ok := b.text.storyText(cs.Story)
	if !ok || len(paras) == 0 {
		return nil
	}
	h := b.text.storyHyphenation(cs.Story)
	tb := &drawingml.TextBody{Body: odraw.BodyStyle(c), Paragraphs: paras, WinBaseline: true, Hyphenate: h.on, HyphenZone: h.zone, Lang: b.text.storyLang(cs.Story)}
	tb.Number()
	b.bodyStyle(&tb.Body, cs, c)
	return tb
}

// bodyStyle sets the vertical alignment and the columns of the text of the
// frame cs, with the properties c of its shape.
func (b *builder) bodyStyle(bs *drawingml.BodyStyle, cs *contents.Shape, c odraw.Chain) {
	switch cs.VAlign {
	case 1:
		bs.Anchor.Set("ctr")
	case 2:
		bs.Anchor.Set("b")
	default:
		bs.Anchor.Set("t")
	}
	if n, ok := c.Get(propColumns); ok && n > 1 && n < 64 {
		bs.Columns.Set(int(n))
		bs.ColumnGap.Set(float64(int32(c.Value(propColumnGap, 0))) / emuPerPoint)
		// Publisher fills a column to the bottom of the frame before the
		// next one, as the columns of "Our Excursion to the Zoo" of
		// poi/pub/sample-newsletter.pub show
		bs.FillColumns.Set(true)
	}
}

// addTable adds the table of the shape sh with the grid of cs in the box
// r in points: the shape, then each cell with its text.
func (b *builder) addTable(sh *odraw.Shape, c odraw.Chain, cs *contents.Shape, r odraw.Rect) {
	if f := b.style.Figure(sh, c, r); f != nil {
		b.add(f)
	}
	t := cs.Table
	xs := make([]float64, t.Columns+1)
	ys := make([]float64, t.Rows+1)
	xs[0], ys[0] = r.Left, r.Top
	for i, w := range t.ColumnWidths {
		xs[i+1] = xs[i] + float64(w)/emuPerPoint
	}
	for i, h := range t.RowHeights {
		ys[i+1] = ys[i] + float64(h)/emuPerPoint
	}
	if b.text == nil || !cs.HasStory {
		return
	}
	var start, end int
	for _, s := range b.d.quill.stories {
		if s.id == cs.Story {
			start, end = s.start, s.end
		}
	}
	ends := b.d.quill.cells[cs.Story]
	at := start
	for i, cell := range t.Cells {
		if i >= len(ends) || b.scene.Len() >= b.d.cfg.Limits.MaxObjects {
			break
		}
		cellEnd := min(start+ends[i], end)
		paras := b.text.paragraphs(at, cellEnd)
		// the text of the next cell starts after the character that ends
		// this one
		at = cellEnd + 1
		if cell.Row < 0 || cell.Column < 0 || cell.LastRow >= t.Rows || cell.LastColumn >= t.Columns || cell.LastRow < cell.Row || cell.LastColumn < cell.Column {
			continue
		}
		box := odraw.Rect{Left: xs[cell.Column], Top: ys[cell.Row], Right: xs[cell.LastColumn+1], Bottom: ys[cell.LastRow+1]}
		w, h := box.Right-box.Left, box.Bottom-box.Top
		if len(paras) == 0 || w <= 0 || h <= 0 {
			continue
		}
		tb := &drawingml.TextBody{Paragraphs: paras, WinBaseline: true}
		for k := range tb.Body.Insets {
			tb.Body.Insets[k].Set(36576.0 / emuPerPoint)
		}
		tb.Body.Anchor.Set("t")
		b.add(&drawingml.Figure{
			Transform:     okage.TransformFromTranslate(float32(box.Left), float32(box.Top)),
			TextTransform: okage.TransformFromTranslate(float32(box.Left), float32(box.Top)),
			W:             w,
			H:             h,
			Fill:          drawingml.Paint{Kind: drawingml.PaintNone},
			Line:          drawingml.Line{Paint: drawingml.Paint{Kind: drawingml.PaintNone}},
			Text:          tb,
		})
	}
}

// picture returns the picture of the entry pib of the store of pictures,
// from 1, with the color key transparent when keyed is set, or nil.
func (d *Document) picture(pib int, key uint32, keyed bool) *drawingml.Picture {
	return d.pics.Get(d.ctx, pib, key, keyed)
}

// page is a page of a publication.
type page struct {
	scene *drawingml.Scene
	w, h  float64
	n     int
	// figures are the figures of the scene, for the tests.
	figures []*drawingml.Figure
}

// The interfaces that a page implements.
var (
	_ ivy.Page       = (*page)(nil)
	_ display.Drawer = (*page)(nil)
)

// Size satisfies the ivy.Page interface: the size of the page in points.
func (p *page) Size() (float32, float32) {
	return float32(p.w), float32(p.h)
}

// Render satisfies the ivy.Page interface.
func (p *page) Render(ctx context.Context, dst *okage.Pixmap, t okage.Transform) error {
	return p.draw(ctx, display.NewOkage(dst, t), t)
}

// Draw satisfies the display.Drawer interface (D58).
func (p *page) Draw(ctx context.Context, d display.Device, res float32) error {
	d.Save()
	defer d.Restore()
	return p.draw(ctx, d, okage.TransformFromScale(res, res))
}

// draw draws the page onto dev, whose user space is the space of the page
// in points. t maps that space onto the pixels of the target.
func (p *page) draw(ctx context.Context, dev display.Device, t okage.Transform) (err error) {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	defer func() {
		if r := recover(); r != nil {
			err = &ivy.PartialError{Err: fmt.Errorf("rendering page %d: panic: %v: %w", p.n+1, r, ivy.ErrFormat)}
		}
	}()
	if box, ok := okage.RectFromXYWH(0, 0, float32(p.w), float32(p.h)); ok {
		dev.ClipPath(okage.PathFromRect(box), okage.FillRuleWinding)
	}
	err = p.scene.Draw(ctx, dev, t)
	if pe, ok := errors.AsType[*ivy.PartialError](err); ok {
		return &ivy.PartialError{Err: fmt.Errorf("rendering page %d: %w", p.n+1, pe.Err)}
	}
	if err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	return nil
}
