package drawingml

import "testing"

// TestBuiltinTableStyle checks the built-in table styles of PowerPoint.
func TestBuiltinTableStyle(t *testing.T) {
	if n := len(builtinTableStyles()); n != 74 {
		t.Errorf("got %d built-in table styles, want 74", n)
	}
	cases := []struct {
		id, name string
	}{
		{"{793D81CF-94F2-401A-BA57-92F5A7B2D0C5}", "Medium Style 1"},
		{" {5c22544a-7ee6-4342-b048-85bdc9fd1c3a} ", "Medium Style 2 - Accent 1"},
		{"{2D5ABB26-0587-4C30-8999-92F81FD0307C}", "No Style, No Grid"},
		{"{46F890A9-2807-4EBB-B81D-B2AA78EC7F39}", "Dark Style 2 - Accent 5/Accent 6"},
	}
	for _, c := range cases {
		n, ok := BuiltinTableStyle(c.id)
		if !ok {
			t.Errorf("%s: no style", c.id)
			continue
		}
		if got := attr(n, "styleName", ""); got != c.name {
			t.Errorf("%s: got the style %q, want %q", c.id, got, c.name)
		}
	}
	if _, ok := BuiltinTableStyle("{00000000-0000-0000-0000-000000000000}"); ok {
		t.Error("an unknown ID gave a style")
	}
}

// TestCellStyleBorders checks the borders that the parts of a table style
// give a cell: the top of a:lastRow is at each cell of the last row, over
// the inside border of a:wholeTbl, and a cell that spans to the last
// column takes the right border of the table.
func TestCellStyleBorders(t *testing.T) {
	line := func(w float64) Opt[Line] { return Opt[Line]{V: Line{Width: w}, OK: true} }
	whole := &tablePart{}
	whole.borders[2] = line(1)
	whole.borders[4] = line(0.5)
	whole.borders[5] = line(0.25)
	last := &tablePart{}
	last.borders[1] = line(2)
	parts := map[string]*tablePart{"wholeTbl": whole, "lastRow": last}
	f := tableFlags{lastRow: true}

	s := cellStyleAt(parts, f, 2, 0, 2, 0, 3, 3)
	if got := s.borders[1]; !got.OK || got.V.Width != 2 {
		t.Errorf("got the top %+v of the last row, want 2", got)
	}
	s = cellStyleAt(parts, f, 1, 0, 1, 0, 3, 3)
	if got := s.borders[1]; !got.OK || got.V.Width != 0.5 {
		t.Errorf("got the top %+v of the middle row, want 0.5", got)
	}
	s = cellStyleAt(parts, f, 0, 1, 0, 2, 3, 3)
	if got := s.borders[2]; !got.OK || got.V.Width != 1 {
		t.Errorf("got the right %+v of a cell that spans to the last column, want 1", got)
	}
	s = cellStyleAt(parts, f, 0, 0, 0, 0, 3, 3)
	if got := s.borders[2]; !got.OK || got.V.Width != 0.25 {
		t.Errorf("got the right %+v of the first cell, want 0.25", got)
	}
}

// TestCellStyleSpanLast checks that a cell that spans into the last column
// or the last row takes the fill of a:lastCol or a:lastRow, as PowerPoint
// 2024 draws it. A cell that ends before the last column and the last row
// takes neither.
func TestCellStyleSpanLast(t *testing.T) {
	fill := func(c RGBA) *tablePart {
		return &tablePart{fill: Opt[Paint]{V: Solid(c), OK: true}}
	}
	red, blue, white := RGBA{R: 1, A: 1}, RGBA{B: 1, A: 1}, White
	parts := map[string]*tablePart{"wholeTbl": fill(white), "lastCol": fill(red), "lastRow": fill(blue)}
	f := tableFlags{lastCol: true, lastRow: true}
	cases := []struct {
		r, c, r2, c2 int
		want         RGBA
	}{
		{1, 2, 1, 3, red},
		{2, 1, 3, 1, blue},
		{2, 2, 3, 3, blue},
		{1, 1, 1, 2, white},
	}
	for _, c := range cases {
		s := cellStyleAt(parts, f, c.r, c.c, c.r2, c.c2, 4, 4)
		if got := s.fill.V.Color; !s.fill.OK || got != c.want {
			t.Errorf("cell %d,%d to %d,%d: got the fill %v, want %v", c.r, c.c, c.r2, c.c2, got, c.want)
		}
	}
}

// TestCollapsedBorders checks the widths of the collapsed borders of the
// cells: the wider border of two cells next to each other counts for both,
// also next to a cell with a span of rows.
func TestCollapsedBorders(t *testing.T) {
	line := func(w float64) *Line { return &Line{Paint: Solid(Black), Width: w} }
	tab := &Table{
		Cols: []float64{50, 50},
		Rows: []TableRow{
			{Cells: []TableCell{
				{ColSpan: 1, RowSpan: 2, Borders: [4]*Line{2: line(1)}},
				{ColSpan: 1, RowSpan: 1, Borders: [4]*Line{3: line(3)}},
			}},
			{Cells: []TableCell{
				{ColSpan: 1, RowSpan: 1, Borders: [4]*Line{0: line(2), 1: line(1)}},
			}},
		},
	}
	edges := collapsedBorders(tab)
	for _, tt := range []struct {
		r, i, side int
		want       float64
	}{
		{1, 0, 1, 3},
		{0, 1, 3, 3},
		{0, 0, 2, 2},
		{1, 0, 0, 2},
		{0, 1, 0, 1},
		{0, 0, 0, 0},
	} {
		if got := edges[tt.r][tt.i][tt.side]; got != tt.want {
			t.Errorf("row %d, cell %d, side %d: got %v, want %v", tt.r, tt.i, tt.side, got, tt.want)
		}
	}
}
