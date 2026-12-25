package contents

import (
	"errors"
	"testing"
)

// chunks98 are the chunks of a stream of Publisher 98 for a test: each
// one its id, the id of its parent and its bytes.
type chunks98 []struct {
	id, parent int
	data       []byte
}

// stream returns the stream of the chunks, with the trailer after them.
func (cs chunks98) stream() []byte {
	b := make([]byte, 0x20)
	le.PutUint16(b, Magic)
	le.PutUint16(b[2:], Version98)
	offs := make([]int, len(cs))
	for i, c := range cs {
		offs[i] = len(b)
		b = append(b, c.data...)
	}
	le.PutUint32(b[trailer98:], uint32(len(b)))
	b = le.AppendUint16(b, uint16(len(cs)))
	for i, c := range cs {
		b = le.AppendUint16(b, 0)
		b = le.AppendUint16(b, uint16(c.id))
		b = le.AppendUint16(b, uint16(c.parent))
		b = le.AppendUint32(b, uint32(offs[i]))
	}
	return b
}

// chunk98Data returns a chunk of the type kind and the size n, with the
// values of vals at their offsets: a uint16, a uint32, an int32, a byte or
// a list of ids of 2 bytes.
func chunk98Data(kind, n int, vals map[int]any) []byte {
	b := make([]byte, n)
	le.PutUint16(b, uint16(kind))
	for at, v := range vals {
		switch v := v.(type) {
		case uint16:
			le.PutUint16(b[at:], v)
		case uint32:
			le.PutUint32(b[at:], v)
		case int32:
			le.PutUint32(b[at:], uint32(v))
		case byte:
			b[at] = v
		case []int:
			le.PutUint16(b[at:], uint16(len(v)))
			le.PutUint16(b[at+2:], uint16(len(v)))
			le.PutUint16(b[at+4:], 2)
			for i, id := range v {
				le.PutUint16(b[at+10+2*i:], uint16(id))
			}
		}
	}
	return b
}

func TestRead98(t *testing.T) {
	// a table of 2 columns and 1 row: the ends of the columns and of the
	// row, each with its size
	sizes := make([]byte, 10+3*8)
	le.PutUint16(sizes, 3)
	le.PutUint16(sizes[2:], 3)
	le.PutUint16(sizes[4:], 8)
	for i, end := range []uint32{100, 300, 50} {
		le.PutUint32(sizes[10+8*i:], end)
	}
	table := chunk98Data(Old98Table, tableSizes98+len(sizes), map[int]any{
		box98: int32(0), box98 + 4: int32(0), box98 + 8: int32(300), box98 + 12: int32(50),
		tableColumns98: uint16(2), tableRows98: uint16(1), tableStory98: uint16(9),
	})
	copy(table[tableSizes98:], sizes)
	cs := chunks98{
		{1, 0, chunk98Data(old98Doc, 0x100, map[int]any{docSize98: uint32(7772400), docSize98 + 4: uint32(10058400), docPages98: []int{2, 3}})},
		// a page without shapes, which Publisher keeps for itself
		{2, 1, chunk98Data(old98Page, 0x40, map[int]any{pageShapes98: []int{}})},
		{3, 1, chunk98Data(old98Page, 0x40, map[int]any{pageShapes98: []int{4, 5, 7}})},
		// a rectangle with a solid fill of the color 2 of the scheme, a line
		// of 1 point on the left and of 0.25 point on the top
		{4, 3, chunk98Data(Old98Rect, 0x50, map[int]any{
			box98: int32(-1000), box98 + 4: int32(-2000), box98 + 8: int32(3000), box98 + 12: int32(4000),
			fillColor98: uint32(0xE0000002), fillType98: byte(fillSolid98),
			lineLeft98: byte(1), lineLeft98 + 1: uint32(0x20112233),
			lineTop98: byte(0x82), lineTop98 + 1: uint32(0x00000002),
			lineRight98: byte(0x81), lineBottom98: byte(0x81),
		})},
		// a group with a text frame
		{5, 3, chunk98Data(Old98Group, 0x20, nil)},
		{6, 5, chunk98Data(Old98Text, 0x60, map[int]any{
			box98 + 8: int32(500), box98 + 12: int32(600),
			insets98: uint16(144), insets98 + 2: uint16(72), insets98 + 4: uint16(144), insets98 + 6: uint16(72),
			textID98: uint16(8),
		})},
		{7, 3, table},
		{8, 0, chunk98Data(old98Palette, palette98+32, map[int]any{palette98 + 8: uint32(0x20ABCDEF)})},
	}
	d, err := Read98(cs.stream(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Old98 || d.Width != 7772400 || d.Height != 10058400 {
		t.Errorf("expected a page of Letter of Publisher 98, got: %t %d %d", d.Old98, d.Width, d.Height)
	}
	if len(d.Pages) != 1 || d.Pages[0].Seq != 3 {
		t.Fatalf("expected the page with shapes, got: %+v", d.Pages)
	}
	if exp := []int{4, 6, 7}; len(d.Pages[0].Shapes) != 3 || d.Pages[0].Shapes[0] != exp[0] || d.Pages[0].Shapes[1] != exp[1] || d.Pages[0].Shapes[2] != exp[2] {
		t.Errorf("expected the shapes %v, got: %v", exp, d.Pages[0].Shapes)
	}
	r := d.Shapes[4].Old98
	if r == nil || r.Left != -1000 || r.Top != -2000 || r.Right != 3000 || r.Bottom != 4000 {
		t.Fatalf("expected the box of the rectangle, got: %+v", r)
	}
	if !r.Filled || r.Fill != 0xABCDEF {
		t.Errorf("expected the fill of the scheme, got: %t %06x", r.Filled, r.Fill)
	}
	if r.Lines[0] != (Line98{Width: 1, RGB: 0x112233}) || r.Lines[1] != (Line98{Width: 0.5, RGB: 0x0000FF}) || r.Lines[2].Width != 0 {
		t.Errorf("expected the lines of the rectangle, got: %+v", r.Lines)
	}
	f := d.Shapes[6]
	if !f.HasStory || f.Story != 8 || !f.Old98.HasInsets || f.Old98.Insets != [4]int64{91440, 45720, 91440, 45720} {
		t.Errorf("expected the text frame of the story 8, got: %+v %+v", f, f.Old98)
	}
	if len(d.Frames[8]) != 1 || d.Frames[8][0] != 6 {
		t.Errorf("expected the frame of the story, got: %v", d.Frames)
	}
	tb := d.Shapes[7].Table
	if tb == nil || tb.Columns != 2 || tb.Rows != 1 || len(tb.Cells) != 2 || tb.ColumnWidths[1] != 200 || tb.RowHeights[0] != 50 {
		t.Errorf("expected the grid of the table, got: %+v", tb)
	}
	if c := d.Color98(0xE0000002); c != 0xABCDEF {
		t.Errorf("expected the color of the scheme, got: %06x", c)
	}
}

func TestRead98Errors(t *testing.T) {
	if _, err := Read98([]byte("no magic, no version"), 10); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
	cs := chunks98{{2, 0, chunk98Data(old98Page, 0x40, nil)}}
	if _, err := Read98(cs.stream(), 10); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat without a document, got: %v", err)
	}
	// a group that holds itself
	cs = chunks98{
		{1, 0, chunk98Data(old98Doc, 0x100, map[int]any{docPages98: []int{2}})},
		{2, 1, chunk98Data(old98Page, 0x40, map[int]any{pageShapes98: []int{3}})},
		{3, 3, chunk98Data(Old98Group, 0x20, nil)},
	}
	d, err := Read98(cs.stream(), 10)
	if err != nil || len(d.Pages) != 1 || len(d.Shapes) != 0 {
		t.Errorf("expected a page without shapes, got: %v %+v", err, d)
	}
}

// TestRead98Uses makes sure that Read98 counts each use of a shape and the
// cells of each table against its limit: 100 pages name one table of 64
// cells (D125).
func TestRead98Uses(t *testing.T) {
	sizes := make([]byte, 10+16*8)
	le.PutUint16(sizes, 16)
	le.PutUint16(sizes[2:], 16)
	le.PutUint16(sizes[4:], 8)
	for i := range 16 {
		le.PutUint32(sizes[10+8*i:], uint32(100*(i%8+1)))
	}
	table := chunk98Data(Old98Table, tableSizes98+len(sizes), map[int]any{
		tableColumns98: uint16(8), tableRows98: uint16(8),
	})
	copy(table[tableSizes98:], sizes)
	pages := make([]int, 100)
	for i := range pages {
		pages[i] = 2
	}
	cs := chunks98{
		{1, 0, chunk98Data(old98Doc, docPages98+10+2*len(pages), map[int]any{docPages98: pages})},
		{2, 1, chunk98Data(old98Page, 0x40, map[int]any{pageShapes98: []int{3}})},
		{3, 2, table},
	}
	d, err := Read98(cs.stream(), 80)
	if err != nil {
		t.Fatal(err)
	}
	// the first use takes 65 objects, the shape and its 64 cells, and each
	// later one takes 1
	n := 0
	for _, pg := range d.Pages {
		n += len(pg.Shapes)
	}
	if n != 16 || d.Shapes[3].Table == nil {
		t.Errorf("expected 16 uses of the table, got: %d", n)
	}
	if d, err := Read98(cs.stream(), 50); err != nil || d.Shapes[3].Table != nil {
		t.Errorf("expected a table of 64 cells to pass a limit of 50, got: %v", err)
	}
}
