package pub

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/path"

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

// minWrapHeight is the height in points of the shortest part of a shape
// in a column that the text goes around.
const minWrapHeight = 1

// minSideWidth is the width in points of the narrowest room beside a shape
// that holds text in the layout: 18 points, minRoomWidth of
// internal/layout.
const minSideWidth = 18

// minLinePitch is the smallest line of the grid of a frame, in points,
// below which the frame leaves out the grid.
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
	var floats []pageFloat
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
			outs := d.exclusions(b, col, fs, pitch)
			anchor := ""
			if len(outs) == 0 {
				// a frame without shapes in it aligns its text
				anchor = bs.Anchor.Or("t")
			}
			for _, r := range outs {
				floats = append(floats, pageFloat{page: len(boxes), r: r})
			}
			boxes = append(boxes, drawingml.FlowBox{W: col.Right - col.Left, H: col.Bottom - col.Top, Anchor: anchor})
			slots = append(slots, slot{seq: seq, x: col.Left, y: col.Top})
		}
	}
	h := b.text.storyHyphenation(cs.Story)
	tb := &drawingml.TextBody{Paragraphs: paras, WinBaseline: true, Hyphenate: h.on, HyphenZone: h.zone, Lang: b.text.storyLang(cs.Story)}
	tb.Number()
	doc, ok := tb.FlowHTML(nil, boxes)
	if !ok {
		return nil
	}
	doc = spaceAfterMargins(doc)
	doc = overflowBaselines(doc)
	if len(floats) > 0 {
		doc = strings.Replace(doc, bodyStart, bodyStart+floatsHTML(floats, boxes), 1)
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

// outlineSpan returns the top and the bottom of the outline of the shape
// sh, with the properties c in the box r on the page, between left and
// right, in points. It returns false if the shape has no outline, or if no
// part of the outline is between left and right. A curve counts with its
// control points.
func (b *builder) outlineSpan(sh *odraw.Shape, c odraw.Chain, r odraw.Rect, left, right float64) (top, bottom float64, ok bool) {
	f := b.style.Figure(sh, c, r)
	if f == nil {
		return 0, 0, false
	}
	top, bottom = math.Inf(1), math.Inf(-1)
	add := func(p, q okage.Point) {
		x0, y0, x1, y1 := float64(p.X), float64(p.Y), float64(q.X), float64(q.Y)
		if x0 > x1 {
			x0, y0, x1, y1 = x1, y1, x0, y0
		}
		if x1 < left || x0 > right {
			return
		}
		for _, x := range [2]float64{max(x0, left), min(x1, right)} {
			y := y0
			if x1 > x0 {
				y = y0 + (y1-y0)*(x-x0)/(x1-x0)
			}
			top, bottom = min(top, y), max(bottom, y)
		}
	}
	for _, p := range f.Paths {
		if p.Path == nil {
			continue
		}
		pts := slices.Clone(p.Path.Points())
		f.Transform.MapPoints(pts)
		i := 0
		var start, last okage.Point
		for _, v := range p.Path.Verbs() {
			n := 0
			switch v {
			case path.PathVerbMove:
				if i < len(pts) {
					start, last = pts[i], pts[i]
				}
				i++
				continue
			case path.PathVerbLine:
				n = 1
			case path.PathVerbQuad:
				n = 2
			case path.PathVerbCubic:
				n = 3
			case path.PathVerbClose:
				add(last, start)
				last = start
				continue
			}
			for ; n > 0 && i < len(pts); n-- {
				add(last, pts[i])
				last = pts[i]
				i++
			}
		}
	}
	if top > bottom {
		return 0, 0, false
	}
	return top, bottom, true
}

// pageFloat is a part of a column that the text goes around: the box r of
// a wrap shape with its wrap distances, in points from the top left corner
// of the column, on the page of the flow of the column.
type pageFloat struct {
	page int
	r    odraw.Rect
}

// exclusions returns the parts of the column in of the shape fs that the
// text goes around, in points from the top left corner of the column: the
// boxes of the shapes of fs.Wrap with their wrap distances, within the
// column. The top and the bottom of a box are those of the part of the
// outline of the shape that is in the column. "Volume 1, Issue 1" on page
// 1 of poi/pub/sample-newsletter.pub goes below the thin end of the
// triangle at the top of the border, and not below its box.
//
// Publisher sets the text line by line, and a line that crosses a shape
// goes beside it, on each side that has room for it: "that promotes a"
// of the second column of story 1 on page 3 of
// poi/pub/sample-newsletter.pub starts right below the line before it, at
// 250.5 points, beside the picture at 260 points. So the top of a shape is
// not on a grid of lines. The text goes on a side of a shape as narrow as
// 10 points: "to" and "at" go to the right of the pagoda of page 2 of
// poi/pub/sample-brochure.pub.
// A line that has no room beside a shape moves down by whole lines. So
// the bottom of a shape without room beside it is on the grid of lines of
// the height pitch from the top of the column: the two columns of the
// story below the heading "What it means to be an American" on page 1 of
// poi/pub/sample-newsletter.pub start 3 lines of 9.66 points below the
// tops of their frames, 3.6 and 6.3 points below the heading and its
// wrap distance. A line beside a shape goes back to the whole width of the
// column below the shape. A pitch of 0 leaves out the grid.
func (d *Document) exclusions(b *builder, in odraw.Rect, fs *contents.Shape, pitch float64) []odraw.Rect {
	var outs []odraw.Rect
	for _, seq := range fs.Wrap {
		q, ok := d.placed[seq]
		if !ok || seq == fs.Seq {
			continue
		}
		c := b.chain(q.shape)
		box := d.pageRect(q.box)
		dl := float64(c.Value(propWrapLeft, 0)) / emuPerPoint
		dt := float64(c.Value(propWrapTop, 0)) / emuPerPoint
		dr := float64(c.Value(propWrapRight, 0)) / emuPerPoint
		db := float64(c.Value(propWrapBottom, 0)) / emuPerPoint
		r := odraw.Rect{Left: box.Left - dl, Top: box.Top - dt, Right: box.Right + dr, Bottom: box.Bottom + db}
		if !(r.Right > in.Left && r.Left < in.Right && r.Bottom > in.Top && r.Top < in.Bottom) {
			continue
		}
		if top, bottom, ok := b.outlineSpan(q.shape, c, box, in.Left-dr, in.Right+dl); ok {
			// the text goes around the part of the outline of the shape
			// that is in the column
			r.Top = max(r.Top, top-dt)
			r.Bottom = min(r.Bottom, bottom+db)
			if !(r.Bottom > in.Top && r.Top < in.Bottom) {
				continue
			}
		}
		bottom := r.Bottom
		if r.Left-in.Left < minSideWidth && in.Right-r.Right < minSideWidth {
			bottom = onGrid(bottom, in.Top, pitch)
		}
		out := odraw.Rect{
			Left:   max(r.Left, in.Left) - in.Left,
			Top:    max(r.Top, in.Top) - in.Top,
			Right:  min(r.Right, in.Right) - in.Left,
			Bottom: min(bottom, in.Bottom) - in.Top,
		}
		if out.Bottom-out.Top >= minWrapHeight {
			outs = append(outs, out)
		}
	}
	return outs
}

// floatsHTML returns the elements of HTML of the floats of a flow, which go
// at the start of the document of the flow: each float waits for its page,
// and the text of the page goes around it. A float on the left half of
// its column floats to the left, and one on the right half to the right,
// so that the text can go on both sides of it.
func floatsHTML(floats []pageFloat, boxes []drawingml.FlowBox) string {
	var sb strings.Builder
	for _, f := range floats {
		w := boxes[f.page].W
		side, margin := "left", f.r.Left
		if f.r.Left+f.r.Right > w {
			side, margin = "right", w-f.r.Right
		}
		fmt.Fprintf(&sb, `<div style="float: %s; margin-%s: %spt; width: %spt; height: %spt; -ivy-float-position: page %spt; -ivy-float-page: %d; -ivy-wrap-flow: both 0pt"></div>`,
			side, side, pt(margin), pt(f.r.Right-f.r.Left), pt(f.r.Bottom-f.r.Top), pt(f.r.Top), f.page+1)
	}
	return sb.String()
}

// pt returns v in the shortest form of CSS, without an exponent.
func pt(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// flowParaStyle matches the attribute style of a paragraph of the
// document of FlowHTML.
var flowParaStyle = regexp.MustCompile(`<p style="[^"]*"`)

// spaceAfterMargins returns the document doc of FlowHTML with the space
// after each paragraph as a margin, and not as a padding. The layout keeps
// the padding at the bottom of a paragraph on the page of its last line,
// and moves that line to the next frame when the padding does not fit. A
// margin at the bottom of a frame does not need to fit. Publisher sets the
// last line of a paragraph at the bottom of a frame, and leaves out the
// space after it: "for recess." and "the saxophone player." end the
// first columns of two stories on page 1 of
// poi/pub/sample-newsletter.pub. The margin does not collapse with the
// space before the next paragraph, which is a padding.
func spaceAfterMargins(doc string) string {
	return flowParaStyle.ReplaceAllStringFunc(doc, func(s string) string {
		return strings.Replace(s, ";padding-bottom:", ";margin-bottom:", 1)
	})
}

// styleEnd is the end of the style sheet of the document of FlowHTML.
const styleEnd = "</style>"

// overflowBaselines returns the document doc of FlowHTML with the rule
// baselineOverflow at the end of its style sheet.
func overflowBaselines(doc string) string {
	return strings.Replace(doc, styleEnd, baselineOverflow+styleEnd, 1)
}

// baselineOverflow is the rule of CSS that keeps the last line of a frame
// in the frame when its baseline is in the frame, as Publisher keeps it.
// On page 1 of poi/pub/sample-newsletter.pub, the fifth line of 12 points
// of the first two frames of the story "Strictly Jazz" passes the bottom
// of its frame by 0.9 points, and "ronment." passes the bottom of the
// third frame of the story of the excursion by 0.8 points. A line whose
// baseline is below the frame goes to the next frame: on page 2, "ents."
// and "view, a letter from the presi-" start the second and the third
// columns, and their baselines are 2.3 points below the bottom of the
// column before.
const baselineOverflow = "\nhtml { -ivy-page-overflow: baseline }\n"

// bodyStart is the start of the body of the document of FlowHTML, after
// which the floats of the flow go.
const bodyStart = "<body><div>"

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
