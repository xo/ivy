package contents

import (
	"cmp"
	"slices"
)

// The ids of the blocks of the chunk of the document.
const (
	docPages = 0x02
	docSize  = 0x12
	// docStories is the chunk of the stories, of the type ChunkStories.
	docStories = 0x20
	// docPalette is the chunk of the palette, of the type ChunkPalette.
	docPalette = 0x22
	sizeWidth  = 0x01
	sizeHeight = 0x02
)

// The ids of the blocks of the chunk of a page.
const (
	pageShapes     = 0x02
	pageBackground = 0x0A
	pageMaster     = 0x0D
	pageMasterName = 0x0E
)

// The ids of the blocks of the chunk of a shape.
const (
	shapeText   = 0x27
	shapeVAlign = 0x35
	shapeWrap   = 0x47
	shapeWidth  = 0xAA
	shapeHeight = 0xAB
	// the table
	tableRows    = 0x66
	tableColumns = 0x67
	tableCells   = 0x6B
	tableSizes   = 0x6D
)

// The ids of the blocks of the chunk of the stories.
const (
	storiesFrames = 0x01
)

// The ids of the blocks of an entry of the chunk of the frames.
const (
	frameStory = 0x01
	frameIndex = 0x02
	frameShape = 0x03
)

// EMUPerInch is the number of EMUs in an inch.
const EMUPerInch = 914400

// Document is the model of a publication that the stream gives.
type Document struct {
	// Width and Height are the size of a page in EMUs, or 0 if the stream
	// does not give it.
	Width, Height int64
	// Pages are the pages that the document shows, in their order.
	Pages []*Page
	// Masters are the master pages by their numbers.
	Masters map[int]*Page
	// Shapes are the shapes by their numbers.
	Shapes map[int]*Shape
	// Palette is the colors of the scheme of the publication, each a
	// COLORREF of the bytes red, green and blue, and whether the entry
	// gives a color.
	Palette []PaletteColor
	// Frames maps the id of a story of Quill to the numbers of the shapes
	// that its text flows through, in their order.
	Frames map[int][]int
	// Old98 reports a publication of Publisher 98, whose colors Color98
	// resolves. scheme is its 8 colors of the scheme.
	Old98  bool
	scheme [8]uint32
}

// PaletteColor is an entry of the palette.
type PaletteColor struct {
	RGB uint32
	OK  bool
}

// Page is a page or a master page.
type Page struct {
	Seq int
	// IsMaster reports a master page, and Master is the number of the
	// master page of a page, or 0.
	IsMaster bool
	Master   int
	// Shapes are the numbers of the shapes on the page, in the order of
	// the list of the page.
	Shapes []int
	// Background is the number of the shape that fills the background of
	// the page, or 0.
	Background int
}

// Shape is a shape, a picture, a text frame or a table.
type Shape struct {
	Seq    int
	Type   uint32
	Parent int
	// Story is the id of the story of Quill of a text frame or a table,
	// and HasStory reports it.
	Story    int
	HasStory bool
	// Width and Height are the size of the shape in EMUs, or 0.
	Width, Height int64
	// VAlign is the vertical alignment of the text: 0 top, 1 middle, 2
	// bottom.
	VAlign int
	// Wrap lists the shapes that the text of a frame goes around.
	Wrap []int
	// Table is the grid of a table, or nil.
	Table *Table
	// Props are the blocks of the chunk.
	Props Props
	// Old98 is the place and the look of a shape of Publisher 98, or nil.
	// A shape of a later version has them in the storage Escher.
	Old98 *Old98
}

// Table is the grid of a table.
type Table struct {
	Rows, Columns int
	// RowHeights and ColumnWidths are the sizes in EMUs.
	RowHeights, ColumnWidths []int64
	// Cells are the cells, in the order of the text of the table.
	Cells []Cell
}

// Cell is a cell of a table, with its first and last rows and columns,
// from 0.
type Cell struct {
	Row, LastRow, Column, LastColumn int
}

// Document reads the model of the publication from the chunks of the
// stream.
func (s *Stream) Document() *Document {
	d := &Document{
		Masters: make(map[int]*Page),
		Shapes:  make(map[int]*Shape),
		Frames:  make(map[int][]int),
	}
	for _, c := range s.OfType(ChunkShape) {
		d.addShape(s, c)
	}
	for _, typ := range []uint32{ChunkTable, ChunkAltShape, ChunkGroup, ChunkLogo} {
		for _, c := range s.OfType(typ) {
			d.addShape(s, c)
		}
	}
	docs := s.OfType(ChunkDocument)
	if len(docs) == 0 {
		return d
	}
	p := docs[0].Props()
	if b, ok := p[docSize]; ok {
		sp := ReadProps(b.Data)
		w, _ := sp.Value(sizeWidth)
		h, _ := sp.Value(sizeHeight)
		d.Width, d.Height = int64(w), int64(h)
	}
	if b, ok := p[docPages]; ok {
		// The list ends with pages that Publisher keeps for itself, without
		// shapes. No block that the files of the corpus show tells them from
		// a page without shapes, so the document shows the pages with
		// shapes, or the first page if none has any.
		var first *Page
		for _, seq := range Refs(b) {
			pg := s.page(seq)
			switch {
			case pg == nil:
			case pg.IsMaster:
				d.Masters[seq] = pg
			case len(pg.Shapes) > 0:
				d.Pages = append(d.Pages, pg)
			case first == nil:
				first = pg
			}
		}
		if len(d.Pages) == 0 && first != nil {
			d.Pages = append(d.Pages, first)
		}
	}
	if seq, ok := p.Value(docPalette); ok {
		d.Palette = s.palette(int(seq))
	}
	if seq, ok := p.Value(docStories); ok {
		s.frames(int(seq), d.Frames)
	}
	return d
}

// page reads the page or the master page with the number seq, or returns
// nil.
func (s *Stream) page(seq int) *Page {
	c := s.Chunk(seq)
	if c == nil || c.Type != ChunkPage {
		return nil
	}
	p := c.Props()
	pg := &Page{Seq: seq}
	if b, ok := p[pageMasterName]; ok && b.String() != "" {
		pg.IsMaster = true
	}
	if v, ok := p.Value(pageMaster); ok && p[pageMaster].Type != TypeNoRef {
		pg.Master = int(v)
	}
	if b, ok := p[pageShapes]; ok {
		pg.Shapes = Refs(b)
	}
	if v, ok := p.Value(pageBackground); ok {
		pg.Background = int(v)
	}
	return pg
}

// addShape adds the shape of the chunk c.
func (d *Document) addShape(s *Stream, c *Chunk) {
	p := c.Props()
	sh := &Shape{Seq: c.Seq, Type: c.Type, Parent: c.Parent, Props: p}
	if v, ok := p.Value(shapeText); ok {
		sh.Story, sh.HasStory = int(v), true
	}
	if v, ok := p.Value(shapeWidth); ok {
		sh.Width = int64(int32(v))
	}
	if v, ok := p.Value(shapeHeight); ok {
		sh.Height = int64(int32(v))
	}
	if v, ok := p.Value(shapeVAlign); ok {
		sh.VAlign = int(v)
	}
	if b, ok := p[shapeWrap]; ok {
		sh.Wrap = Refs(b)
	}
	if c.Type == ChunkTable {
		sh.Table = s.table(p)
	}
	d.Shapes[c.Seq] = sh
}

// table reads the grid of a table, or returns nil.
func (s *Stream) table(p Props) *Table {
	rows, ok1 := p.Value(tableRows)
	cols, ok2 := p.Value(tableColumns)
	sizes, ok3 := p[tableSizes]
	if !ok1 || !ok2 || !ok3 || rows == 0 || cols == 0 || rows > 1<<12 || cols > 1<<12 {
		return nil
	}
	t := &Table{Rows: int(rows), Columns: int(cols)}
	for e := range sizes.Children() {
		for b := range e.Children() {
			if b.ID != 0x02 {
				continue
			}
			if len(t.ColumnWidths) < t.Columns {
				t.ColumnWidths = append(t.ColumnWidths, int64(int32(b.Value)))
			} else if len(t.RowHeights) < t.Rows {
				t.RowHeights = append(t.RowHeights, int64(int32(b.Value)))
			}
		}
	}
	if len(t.ColumnWidths) != t.Columns || len(t.RowHeights) != t.Rows {
		return nil
	}
	if seq, ok := p.Value(tableCells); ok {
		if c := s.Chunk(int(seq)); c != nil && c.Type == ChunkCells {
			t.Cells = cells(c.Props())
		}
	}
	return t
}

// cells reads the cells of a chunk of the cells of a table.
func cells(p Props) []Cell {
	var cs []Cell
	for e := range p[0x02].Children() {
		cp := ReadProps(e.Data)
		var c Cell
		if v, ok := cp.Value(0x01); ok {
			c.Row = int(v)
		}
		if v, ok := cp.Value(0x02); ok {
			c.LastRow = int(v)
		}
		if v, ok := cp.Value(0x03); ok {
			c.Column = int(v)
		}
		if v, ok := cp.Value(0x04); ok {
			c.LastColumn = int(v)
		}
		cs = append(cs, c)
	}
	return cs
}

// palette reads the colors of the chunk of the palette.
func (s *Stream) palette(seq int) []PaletteColor {
	c := s.Chunk(seq)
	if c == nil || c.Type != ChunkPalette {
		return nil
	}
	var pal []PaletteColor
	for b := range c.Props()[0x02].Children() {
		if len(pal) >= 1<<16 {
			break
		}
		var pc PaletteColor
		if b.Type == TypeList {
			pc.RGB, pc.OK = ReadProps(b.Data).Value(0x01)
		}
		pal = append(pal, pc)
	}
	return pal
}

// frames reads the frames of the stories from the chunk of the stories,
// into m.
func (s *Stream) frames(seq int, m map[int][]int) {
	c := s.Chunk(seq)
	if c == nil || c.Type != ChunkStories {
		return
	}
	fseq, ok := c.Props().Value(storiesFrames)
	if !ok {
		return
	}
	fc := s.Chunk(int(fseq))
	if fc == nil || fc.Type != ChunkFrames {
		return
	}
	type frame struct{ story, index, shape int }
	var fs []frame
	for e := range fc.Props()[0x02].Children() {
		p := ReadProps(e.Data)
		story, ok1 := p.Value(frameStory)
		shape, ok2 := p.Value(frameShape)
		if !ok1 || !ok2 {
			continue
		}
		idx, _ := p.Value(frameIndex)
		fs = append(fs, frame{int(story), int(idx), int(shape)})
	}
	slices.SortStableFunc(fs, func(a, b frame) int {
		return cmp.Or(cmp.Compare(a.story, b.story), cmp.Compare(a.index, b.index))
	})
	for _, f := range fs {
		m[f.story] = append(m[f.story], f.shape)
	}
}
