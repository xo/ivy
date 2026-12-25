package contents

import (
	"fmt"
	"slices"
)

// This file reads the stream Contents of Publisher 98, the version
// Version98. The stream holds chunks of fixed layout, not lists of blocks:
// the trailer lists the chunks, and the first 2 bytes of a chunk give its
// type. The shapes of a page, with their places, their fills and their
// lines, are chunks of the stream, because a publication of Publisher 98
// has no drawings of Office Drawing. Only poi/pub/sample98.pub of the
// corpus shows the layout, so the package reads only the parts that this
// file shows: the pages, the text frames, the tables and the rectangles,
// with their lines.

// The types of the chunks of Publisher 98.
const (
	Old98Picture = 0x02
	Old98Line    = 0x04
	Old98Rect    = 0x05
	Old98Custom  = 0x06
	Old98Ellipse = 0x07
	Old98Text    = 0x08
	Old98Table   = 0x0A
	Old98Group   = 0x0F
	old98Page    = 0x14
	old98Doc     = 0x15
	old98Palette = 0x47
)

// The offsets in the stream and in its chunks of Publisher 98.
const (
	// trailer98 is the offset of the offset of the trailer in the stream.
	trailer98 = 0x16
	// docSize98 is the offset of the width and the height of a page in
	// the chunk of the document, in EMUs, and docPages98 the offset of the
	// list of its pages.
	docSize98  = 0x14
	docPages98 = 0xB2
	// pageShapes98 is the offset of the list of the shapes in the chunk
	// of a page.
	pageShapes98 = 0x1E
	// box98 is the offset of the box of a shape: the left, the top, the
	// right and the bottom, in EMUs from the center of the page.
	box98 = 0x06
	// fillColor98 and fillType98 are the offsets of the color and the
	// kind of the fill of a shape. The kind fillSolid98 is a fill of one
	// color.
	fillColor98 = 0x20
	fillType98  = 0x28
	fillSolid98 = 2
	// lineLeft98 is the offset of the line of a shape: the width in one
	// byte, then the color. A rectangle has a line for each side, and
	// lineTop98, lineRight98 and lineBottom98 are the offsets of the other
	// three.
	lineLeft98   = 0x2A
	lineTop98    = 0x35
	lineRight98  = 0x3B
	lineBottom98 = 0x41
	// insets98 is the offset of the margins of the text of a frame: 4
	// numbers of 2 bytes in twips. textID98 is the offset of the id of
	// the story of a text frame.
	insets98 = 0x46
	textID98 = 0x58
	// The offsets of a table: the numbers of its columns and of its rows,
	// the id of its story, and the list of the ends of its columns and
	// rows, each the end in EMUs from the start of the table and a size.
	tableColumns98 = 0x4E
	tableRows98    = 0x56
	tableStory98   = 0x66
	tableSizes98   = 0x74
	// palette98 is the offset of the 8 colors of the scheme in the chunk
	// of the palette.
	palette98 = 0xA0
)

// Line98 is the line of a side of a shape of Publisher 98.
type Line98 struct {
	// Width is the width in points, or 0 for no line.
	Width float64
	// RGB is the color as 0x00BBGGRR.
	RGB uint32
}

// Old98 is the place and the look of a shape of Publisher 98, which the
// stream Contents gives.
type Old98 struct {
	// Kind is the type of the chunk of the shape, such as Old98Rect.
	Kind uint16
	// Left, Top, Right and Bottom are the box of the shape in EMUs from
	// the center of the page.
	Left, Top, Right, Bottom int64
	// Fill is the color of the fill as 0x00BBGGRR, when Filled is set.
	Fill   uint32
	Filled bool
	// Lines are the lines of the sides: left, top, right and bottom. A
	// shape that is not a rectangle has only the first.
	Lines [4]Line98
	// Insets are the margins of the text of a frame in EMUs: left, top,
	// right and bottom, when HasInsets is set.
	Insets    [4]int64
	HasInsets bool
}

// chunk98 is a chunk of the stream of Publisher 98.
type chunk98 struct {
	id, parent int
	data       []byte
}

// stream98 is the stream of Publisher 98: its chunks by their ids, the
// ids in the order of the trailer, and the colors of the scheme.
type stream98 struct {
	chunks   map[int]*chunk98
	order    []int
	children map[int][]int
	palette  [8]uint32
	// objects counts the shapes that Read98 adds and the cells of their
	// tables, once for each use: the lists of many pages can name one
	// shape, and each one adds it again (D125).
	objects int
}

// u16 returns the number of 2 bytes at the offset at of the chunk, or 0.
func (c *chunk98) u16(at int) int {
	if at < 0 || at+2 > len(c.data) {
		return 0
	}
	return int(le.Uint16(c.data[at:]))
}

// u32 returns the number of 4 bytes at the offset at of the chunk, or 0.
func (c *chunk98) u32(at int) uint32 {
	if at < 0 || at+4 > len(c.data) {
		return 0
	}
	return le.Uint32(c.data[at:])
}

// kind returns the type of the chunk.
func (c *chunk98) kind() int {
	return c.u16(0)
}

// list returns the numbers of 2 bytes of the list at the offset at: the
// count and the capacity in 2 bytes each, the size of an item, 4 bytes,
// then the items. It returns nil if the list is not a list of numbers of
// 2 bytes.
func (c *chunk98) list(at int) []int {
	n := c.u16(at)
	if c.u16(at+4) != 2 || n > c.u16(at+2) {
		return nil
	}
	var ids []int
	for i := range n {
		o := at + 10 + 2*i
		if o+2 > len(c.data) {
			break
		}
		ids = append(ids, c.u16(o))
	}
	return ids
}

// Read98 reads the stream b of Publisher 98, with maxChunks chunks at
// most, into the model of the publication. Each shape that the document
// shows has its place and its look in Old98. It returns an error that
// wraps ErrFormat if the stream is not of Publisher 98, or if it has no
// chunk of the document.
func Read98(b []byte, maxChunks int) (*Document, error) {
	if len(b) < trailer98+4 || le.Uint16(b) != Magic || le.Uint16(b[2:]) != Version98 {
		return nil, fmt.Errorf("stream without the header of publisher 98: %w", ErrFormat)
	}
	s := read98(b, maxChunks)
	var doc *chunk98
	for _, id := range s.order {
		if c := s.chunks[id]; c.kind() == old98Doc {
			doc = c
			break
		}
	}
	if doc == nil {
		return nil, fmt.Errorf("publisher 98 contents without a document: %w", ErrFormat)
	}
	d := &Document{
		Old98:   true,
		scheme:  s.palette,
		Width:   int64(doc.u32(docSize98)),
		Height:  int64(doc.u32(docSize98 + 4)),
		Masters: make(map[int]*Page),
		Shapes:  make(map[int]*Shape),
		Frames:  make(map[int][]int),
	}
	// The list of the document holds pages that Publisher keeps for
	// itself, without shapes, as in a publication of Publisher 2000. The
	// document shows the pages with shapes, or the first page if none has
	// any.
	var first *Page
	for _, id := range doc.list(docPages98) {
		c := s.chunks[id]
		if c == nil || c.kind() != old98Page {
			continue
		}
		pg := &Page{Seq: id}
		seen := make(map[int]bool)
		for _, sid := range c.list(pageShapes98) {
			pg.Shapes = s.addShapes(d, pg.Shapes, sid, seen, 0, maxChunks)
		}
		switch {
		case len(pg.Shapes) > 0:
			d.Pages = append(d.Pages, pg)
		case first == nil:
			first = pg
		}
	}
	if len(d.Pages) == 0 && first != nil {
		d.Pages = append(d.Pages, first)
	}
	return d, nil
}

// read98 reads the trailer and the chunks of the stream b. The trailer is
// a count of 2 bytes, then for each chunk 2 bytes, its id and the id of
// its parent in 2 bytes each, and its offset in 4 bytes. A chunk ends
// where the next one starts.
func read98(b []byte, maxChunks int) *stream98 {
	s := &stream98{chunks: make(map[int]*chunk98), children: make(map[int][]int)}
	at := int(le.Uint32(b[trailer98:]))
	if at < 0 || at+2 > len(b) {
		return s
	}
	n := int(le.Uint16(b[at:]))
	type entry struct{ id, parent, off int }
	var es []entry
	for i := range min(n, maxChunks) {
		o := at + 2 + 10*i
		if o+10 > len(b) {
			break
		}
		off := int(le.Uint32(b[o+6:]))
		if off < 0 || off >= len(b) {
			continue
		}
		es = append(es, entry{int(le.Uint16(b[o+2:])), int(le.Uint16(b[o+4:])), off})
	}
	ends := make([]int, 0, len(es)+1)
	for _, e := range es {
		ends = append(ends, e.off)
	}
	ends = append(ends, at)
	slices.Sort(ends)
	for _, e := range es {
		// chunk ids are not always unique, and the first one wins
		if _, ok := s.chunks[e.id]; ok {
			continue
		}
		end := len(b)
		if i, _ := slices.BinarySearch(ends, e.off+1); i < len(ends) {
			end = ends[i]
		}
		if end < e.off {
			end = e.off
		}
		c := &chunk98{id: e.id, parent: e.parent, data: b[e.off:end]}
		s.chunks[e.id] = c
		s.order = append(s.order, e.id)
		s.children[e.parent] = append(s.children[e.parent], e.id)
		if c.kind() == old98Palette {
			for i := range s.palette {
				s.palette[i] = c.u32(palette98 + 4*i)
			}
		}
	}
	return s
}

// maxGroupDepth is the depth of the groups of shapes that Read98 reads.
const maxGroupDepth = 64

// addShapes adds the shape with the id to the document d and to the list
// of the shapes of a page, ids, while the shapes and the cells that it
// added are fewer than maxShapes. A group adds the shapes that it holds,
// which keep their own boxes on the page.
func (s *stream98) addShapes(d *Document, ids []int, id int, seen map[int]bool, depth, maxShapes int) []int {
	c := s.chunks[id]
	if c == nil || seen[id] || depth > maxGroupDepth || s.objects >= maxShapes {
		return ids
	}
	seen[id] = true
	s.objects++
	if _, ok := d.Shapes[id]; ok && c.kind() != Old98Group {
		// another page added the shape
		return append(ids, id)
	}
	switch c.kind() {
	case Old98Group:
		for _, k := range s.children[id] {
			ids = s.addShapes(d, ids, k, seen, depth+1, maxShapes)
		}
		return ids
	case Old98Rect, Old98Ellipse, Old98Line, Old98Text, Old98Table:
	default:
		// the package does not draw the pictures and the shapes of the
		// gallery of Publisher 98 yet
		return ids
	}
	sh := &Shape{Seq: id, Type: uint32(c.kind()), Parent: c.parent}
	o := &Old98{
		Kind:   uint16(c.kind()),
		Left:   int64(int32(c.u32(box98))),
		Top:    int64(int32(c.u32(box98 + 4))),
		Right:  int64(int32(c.u32(box98 + 8))),
		Bottom: int64(int32(c.u32(box98 + 12))),
	}
	sh.Width, sh.Height = o.Right-o.Left, o.Bottom-o.Top
	if fillType98 < len(c.data) && c.data[fillType98] == fillSolid98 {
		o.Fill, o.Filled = s.color(c.u32(fillColor98)), true
	}
	o.Lines[0] = s.line(c, lineLeft98)
	if o.Kind != Old98Line && o.Kind != Old98Ellipse {
		o.Lines[1] = s.line(c, lineTop98)
		o.Lines[2] = s.line(c, lineRight98)
		o.Lines[3] = s.line(c, lineBottom98)
	}
	switch o.Kind {
	case Old98Text:
		sh.Story, sh.HasStory = c.u16(textID98), true
		if insets98+8 <= len(c.data) {
			for i := range o.Insets {
				// a twip is 635 EMUs
				o.Insets[i] = int64(c.u16(insets98+2*i)) * 635
			}
			o.HasInsets = true
		}
		d.Frames[sh.Story] = append(d.Frames[sh.Story], id)
	case Old98Table:
		if t := table98(c, maxShapes-s.objects); t != nil {
			s.objects += len(t.Cells)
			sh.Table = t
			sh.Story, sh.HasStory = c.u16(tableStory98), true
		}
	}
	sh.Old98 = o
	d.Shapes[id] = sh
	return append(ids, id)
}

// line returns the line at the offset at of the chunk c. The width is a
// byte: a number of points up to 0x80, else 0x81 for no line and the
// fractions of a point above it, by steps of a quarter of a point that
// skip each fourth step.
func (s *stream98) line(c *chunk98, at int) Line98 {
	if at+5 > len(c.data) {
		return Line98{}
	}
	w := int(c.data[at])
	var q int
	switch {
	case w == 0x81:
	case w > 0x81:
		q = (w-0x81)/3*4 + (w-0x81)%3 + 1
	default:
		q = w * 4
	}
	if q == 0 {
		return Line98{}
	}
	return Line98{Width: float64(q) / 4, RGB: s.color(c.u32(at + 1))}
}

// color resolves a color of Publisher 98 into 0x00BBGGRR.
func (s *stream98) color(v uint32) uint32 {
	return color98(v, &s.palette)
}

// Color98 resolves a color of the text of a publication of Publisher 98
// into 0x00BBGGRR.
func (d *Document) Color98(v uint32) uint32 {
	return color98(v, &d.scheme)
}

// color98 resolves a color of Publisher 98 into 0x00BBGGRR, with the
// colors of the scheme of the publication. The high byte 0xC0 or 0xE0
// selects a color of the scheme by the low byte, 0x20 or 0x90 gives the
// bytes red, green and blue, and 0x00 or 0x80 selects a color of the fixed
// list of Publisher by the low byte. A color of the scheme is in one of
// the two other forms.
func color98(v uint32, scheme *[8]uint32) uint32 {
	if hi := v >> 24; hi == 0xC0 || hi == 0xE0 {
		i := int(v & 0xFF)
		if i >= len(scheme) {
			return 0
		}
		v = scheme[i]
	}
	switch v >> 24 {
	case 0x20, 0x90:
		return v & 0xFFFFFF
	case 0x00, 0x80:
		if c, ok := basic98[v&0xFF]; ok {
			return c
		}
	}
	return 0
}

// basic98 is a part of the fixed list of the colors of Publisher 98, as
// 0x00BBGGRR: the 16 colors of Windows, and the blue of the hyperlinks of
// poi/pub/sample98.pub, which the native image of Publisher draws as
// #0066FF. Publisher has more, which the corpus does not show.
var basic98 = map[uint32]uint32{
	0x00: 0x000000, 0x01: 0xFFFFFF, 0x02: 0x0000FF, 0x03: 0x00FF00,
	0x04: 0xFF0000, 0x05: 0x00FFFF, 0x06: 0xFFFF00, 0x07: 0xFF00FF,
	0x08: 0x808080, 0x09: 0xC0C0C0, 0x0A: 0x000080, 0x0B: 0x008000,
	0x0C: 0x800000, 0x0D: 0x008080, 0x0E: 0x808000, 0x0F: 0x800080,
	0x1E: 0xFF6600,
}

// table98 reads the grid of the table of the chunk c, or returns nil, also
// for a table of more than maxCells cells. The list of the sizes holds the
// columns, then the rows, each as the end from the start of the table and
// a size. The ends give the places of the cells.
func table98(c *chunk98, maxCells int) *Table {
	cols, rows := c.u16(tableColumns98), c.u16(tableRows98)
	n := c.u16(tableSizes98)
	if cols == 0 || rows == 0 || cols > 1<<12 || rows > 1<<12 || cols*rows > maxCells || n != cols+rows || c.u16(tableSizes98+4) != 8 {
		return nil
	}
	ends := make([]int64, 0, n)
	for i := range n {
		at := tableSizes98 + 10 + 8*i
		if at+8 > len(c.data) {
			return nil
		}
		ends = append(ends, int64(int32(c.u32(at))))
	}
	t := &Table{Rows: rows, Columns: cols}
	sizes := func(e []int64) []int64 {
		out := make([]int64, len(e))
		var prev int64
		for i, v := range e {
			out[i] = max(0, v-prev)
			prev = v
		}
		return out
	}
	t.ColumnWidths = sizes(ends[:cols])
	t.RowHeights = sizes(ends[cols:])
	// Publisher 98 keeps the merged cells in other chunks, which the
	// corpus does not show: the table is a grid of single cells, by rows
	for r := range rows {
		for k := range cols {
			t.Cells = append(t.Cells, Cell{Row: r, LastRow: r, Column: k, LastColumn: k})
		}
	}
	return t
}
