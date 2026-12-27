package sheet

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
)

// A long sheet is laid out in parts (D55). The writer writes the HTML of the
// whole sheet once, and keeps the offset of each row of each table. A part
// is a slice of these rows, which the layout lays out as a document of its
// own. Its document holds the start of the document, the start of each of
// its tables up to the tag tbody, and its rows:
//
//  1. When the part starts inside a table, a copy of the first row of the
//     body of the table without its rowspan attributes, then the lead rows,
//     then the cut row with a page break before it. The table takes the
//     side borders of its first row, and the lead rows give the borders
//     and the merged cells above the cut row. The layout drops the pages
//     before the cut row.
//  2. The rows of the part.
//  3. When the part ends inside a table, the probe row, the first row of
//     the next part, and the tail rows after it. They give the borders and
//     the merged cells below the last row that the part keeps. The layout
//     drops the page that holds the probe row and the pages after it.
//
// A table starts a new page, so a part that starts with a table has no
// lead rows, and a part that ends before a table has no probe row. The last
// part holds the end of the document: the comments and the note.

// defaultPartPages is the number of pages of a part.
const defaultPartPages = 16

// maxEdgeRows is the number of lead rows or tail rows of a cut. The writer
// does not cut where a merged cell needs more.
const maxEdgeRows = 256

// partPagesKey is the key of the number of pages of a part in a context.
type partPagesKey struct{}

// WithPartPages returns a context in which Source cuts a long sheet into
// parts of about n pages, and makes no part for a sheet of fewer than 2n
// pages. A number below 1 makes no part. Without it, a part has about 16
// pages. The tests use it to compare the pages of a whole sheet with the
// pages of its parts.
func WithPartPages(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, partPagesKey{}, n)
}

// partPages returns the number of pages of a part in ctx.
func partPages(ctx context.Context) int {
	if n, ok := ctx.Value(partPagesKey{}).(int); ok {
		return n
	}
	return defaultPartPages
}

// tableSpan is a table of the body of the document of a sheet.
type tableSpan struct {
	// start, body, rowsEnd and end are offsets in the body: the start of
	// the table, the end of its start tag tbody, the start of its end tag
	// tbody and the end of the table.
	start, body, rowsEnd, end int
	// heads is the number of rows in its head, head their height and
	// headTop the width of the border at their top, in points.
	heads         int
	head, headTop float64
	// rows are the rows of its body.
	rows []rowSpan
}

// rowSpan is a row of the body of a table.
type rowSpan struct {
	// off is the offset of the row in the body of the document.
	off int
	// h is the height of the row in points, as the document gives it.
	h float64
	// top and bottom are the widths of the widest borders at the top and
	// at the bottom of its cells, in points.
	top, bottom float64
	// first and last are the first and the last row of the merged cells
	// that hold the row, or -1 when no merged cell holds it.
	first, last int
	// brk is set when the row starts a page by a manual break.
	brk bool
	// inTall is set when the row is a row of an image that shows whole in
	// its first cell, after its first row.
	inTall bool
	// lines is the index plus 1 of the set of the fonts of the lines of
	// its cells in writer.lineSets, or 0 for none.
	lines int32
	// wraps are the texts of its cells that wrap.
	wraps []wrapLine
}

// wrapLine is the text of a cell that wraps in a row that grows with its
// lines (D107).
type wrapLine struct {
	// font is the font of the text, and width the width of the content of
	// the cell, in points.
	font  layout.LineFont
	text  string
	width float64
}

// holdRows sets the rows of the merged cells that hold each row.
func (t *tableSpan) holdRows(merges []*mergeState) {
	for _, m := range merges {
		if m.first < 0 {
			continue
		}
		for k := m.first; k <= m.last && k < len(t.rows); k++ {
			r := &t.rows[k]
			if r.first < 0 || m.first < r.first {
				r.first = m.first
			}
			r.last = max(r.last, m.last)
		}
	}
}

// round2 rounds v to 2 decimals, as pt does.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// inTall reports whether the row i is a row of an image that shows whole
// in its first cell, after its first row.
func (w *writer) inTall(i int) bool {
	for _, n := range w.tall {
		if w.images[n].Row < i && i <= w.ends[n][0] {
			return true
		}
	}
	return false
}

// borders adds the borders of a cell of the style of the index style to
// the widest borders of the row, and keeps the border at the left of the
// first cell of the table.
func (w *writer) borders(style int) {
	if w.rec == nil {
		return
	}
	st := w.style(style)
	side := func(k int) float64 {
		if bd := st.Borders[k]; bd.Width > 0 {
			return round2(w.borderWidth(bd, w.scale))
		}
		if w.sh.Gridlines {
			return round2(max(0.5, 0.5*w.scale))
		}
		return 0
	}
	w.top = max(w.top, side(0))
	w.bottom = max(w.bottom, side(2))
	if w.left < 0 {
		w.left = side(3)
	}
}

// cellLines adds the fonts of the lines of the text of a cell of the style
// st to the fonts of the row, when the writer records the rows. A cell
// whose text is raised or lowered adds none, because its lines are higher.
func (w *writer) cellLines(cell *Cell, st *Style) {
	if w.rec == nil || st.Font.VertAlign != 0 {
		return
	}
	for _, r := range cell.Runs {
		if r.Font != nil && r.Font.VertAlign != 0 {
			return
		}
	}
	def := w.style(0).Font
	w.addLine(st.Font, def)
	for _, r := range cell.Runs {
		if r.Font == nil {
			continue
		}
		// a run takes the family and the size of the cell that it does
		// not set, as content writes it
		f := *r.Font
		if f.Family == "" {
			f.Family, f.Generic = st.Font.Family, st.Font.Generic
		}
		if f.Size <= 0 {
			f.Size = st.Font.Size
		}
		w.addLine(f, def)
	}
}

// addLine adds the font f to the fonts of the lines of the row, as fontCSS
// writes it with the default font def, when the writer records the rows.
func (w *writer) addLine(f, def Font) {
	if w.rec == nil {
		return
	}
	family, generic := families(f, def)
	lf := w.lineFont(f, def, false)
	for _, l := range w.rowFonts {
		if sameFont(l, lf, family, generic) {
			return
		}
	}
	w.rowFonts = append(w.rowFonts, w.lineFont(f, def, true))
}

// lineFont returns the font of a line of the font f, as fontCSS writes it
// with the default font def, with its families when withFamilies is set.
func (w *writer) lineFont(f, def Font, withFamilies bool) layout.LineFont {
	size := f.Size
	if size <= 0 {
		size = def.Size
	}
	if size <= 0 {
		size = 11
	}
	lf := layout.LineFont{Size: round2(size * w.scale), Bold: f.Bold, Italic: f.Italic}
	if withFamilies {
		family, generic := families(f, def)
		lf.Families = []string{generic}
		if family != "" {
			lf.Families = []string{family, generic}
		}
	}
	return lf
}

// cellWrap adds the text of a cell of the style st in the columns cols,
// whose text wraps, to the texts that wrap in the row, when the writer
// records the rows. Only a text of the font of the cell, without the
// spaces of a number format, counts.
func (w *writer) cellWrap(cell *Cell, st *Style, cols []int) {
	if w.rec == nil || !st.Wrap || cell.Kind != KindText || len(cell.Runs) > 0 || len(cell.Pads) > 0 ||
		st.Font.VertAlign != 0 || cell.Fill || strings.TrimSpace(cell.Text) == "" {
		return
	}
	width := 0.0
	for _, c := range cols {
		width += w.colWidth(c) * w.scale
	}
	// the half of the collapsed border at each side is in the cell
	side := func(k int) float64 {
		if bd := st.Borders[k]; bd.Width > 0 {
			return w.borderWidth(bd, w.scale)
		}
		if w.sh.Gridlines {
			return max(0.5, 0.5*w.scale)
		}
		return 0
	}
	if w.wb.Excel {
		width -= w.sidePadding(st, 3) + w.sidePadding(st, 1)
	} else {
		width -= 2*cellPadding*w.scale + max(0, st.Indent)
	}
	width -= side(1)/2 + side(3)/2
	if !(width > 0) {
		return
	}
	w.rowWraps = append(w.rowWraps, wrapLine{font: w.lineFont(st.Font, w.style(0).Font, true), text: cell.Text, width: width})
}

// sameFont reports whether the font l is the font f of the families family
// and generic, as addLine makes it.
func sameFont(l, f layout.LineFont, family, generic string) bool {
	if l.Size != f.Size || l.Bold != f.Bold || l.Italic != f.Italic {
		return false
	}
	if family == "" {
		return len(l.Families) == 1 && l.Families[0] == generic
	}
	return len(l.Families) == 2 && l.Families[0] == family && l.Families[1] == generic
}

// lineSet returns the index plus 1 of the set of the fonts of the lines of
// the row in lineSets, or 0 when the row has none.
func (w *writer) lineSet() int32 {
	if len(w.rowFonts) == 0 {
		return 0
	}
	// most rows have the fonts of the row before them
	if k := w.lastSet; k > 0 && slices.EqualFunc(w.lineSets[k-1], w.rowFonts, func(a, b layout.LineFont) bool {
		return a.Size == b.Size && a.Bold == b.Bold && a.Italic == b.Italic && slices.Equal(a.Families, b.Families)
	}) {
		return k
	}
	var key strings.Builder
	for _, l := range w.rowFonts {
		key.WriteString(strings.Join(l.Families, "\x00") + "\x01" + strconv.FormatFloat(l.Size, 'g', -1, 64) +
			"\x01" + strconv.FormatBool(l.Bold) + strconv.FormatBool(l.Italic) + "\x02")
	}
	k, ok := w.lineIndex[key.String()]
	if !ok {
		if w.lineIndex == nil {
			w.lineIndex = map[string]int32{}
		}
		w.lineSets = append(w.lineSets, slices.Clone(w.rowFonts))
		k = int32(len(w.lineSets))
		w.lineIndex[key.String()] = k
	}
	w.lastSet = k
	return k
}

// pos is a place in the tables of a sheet: the row r of the table t. The
// row 0 is the start of the table, and the table len(tables) is the end of
// the document.
type pos struct {
	t, r int
}

// parted is a sheet that the layout lays out in parts.
type parted struct {
	// name is the path of the document of the whole sheet, and base the
	// start of the paths of its parts.
	name, base string
	// head is the start of the document, up to the start tag of its body.
	// body is the body, and tail the offset of the end of its last table.
	head, body string
	tail       int
	tables     []tableSpan
	// parts are the parts of the sheet, and pages the number of pages that
	// the writer expects each one to keep.
	parts []pos
	pages []int
	// lineSets are the sets of the fonts of the lines of the rows, which
	// rowSpan.lines names. avail is the height of the area of a page, in
	// points, and n the number of pages of a part.
	lineSets [][]layout.LineFont
	avail    float64
	n        int
	// mu guards parts and pages, which Split sets.
	mu sync.Mutex
}

// split returns the parts of the document of the sheet, which the writer
// wrote, or nil when the sheet has fewer than 2n pages. The parts take the
// heights of the rows. Split cuts them again with the heights of the lines
// of the fonts of the book.
func (w *writer) split(name string, n int) *parted {
	if n < 1 || len(w.tables) == 0 {
		return nil
	}
	p := &parted{
		name:     name,
		base:     strings.TrimSuffix(name, ".html"),
		head:     w.headHTML,
		body:     w.body.String(),
		tail:     w.tables[len(w.tables)-1].end,
		tables:   w.tables,
		lineSets: w.lineSets,
		avail:    w.pageHeight(),
		n:        n,
	}
	var total int
	p.parts, p.pages, total = p.cut(p.heights(nil))
	if total < 2*n || len(p.parts) < 2 {
		return nil
	}
	return p
}

// heights returns the height of each row of each table, in points. A row
// is as high as its height, or as its highest line of text with the halves
// of the borders at its top and at its bottom, when lines is not nil.
func (p *parted) heights(lines layout.LineHeights) [][]float64 {
	// sets holds the height of the highest line of each set of fonts, or
	// -1 when it is not known yet.
	sets := make([]float64, len(p.lineSets))
	for i := range sets {
		sets[i] = -1
	}
	line := func(k int32) float64 {
		if lines == nil || k <= 0 || int(k) > len(sets) {
			return 0
		}
		if sets[k-1] < 0 {
			sets[k-1] = 0
			for _, f := range p.lineSets[k-1] {
				sets[k-1] = max(sets[k-1], lines.LineHeight(f))
			}
		}
		return sets[k-1]
	}
	// wrapped returns the height of the highest text that wraps in the
	// row, or 0
	tl, _ := lines.(layout.TextLines)
	wrapped := func(row *rowSpan) float64 {
		if tl == nil {
			return 0
		}
		h := 0.0
		for _, c := range row.wraps {
			if n := tl.TextLines(c.font, c.text, c.width); n > 0 {
				h = max(h, float64(n)*lines.LineHeight(c.font))
			}
		}
		return h
	}
	heights := make([][]float64, len(p.tables))
	for t := range p.tables {
		tb := &p.tables[t]
		hs := make([]float64, len(tb.rows))
		for r := range tb.rows {
			row := &tb.rows[r]
			hs[r] = row.h
			if l := max(line(row.lines), wrapped(row)); l > 0 {
				// the borders between two rows collapse into the wider one
				top := max(row.top, tb.above(r))
				bottom := row.bottom
				if r+1 < len(tb.rows) {
					bottom = max(bottom, tb.rows[r+1].top)
				}
				hs[r] = max(hs[r], l+top/2+bottom/2)
			}
		}
		heights[t] = hs
	}
	return heights
}

// cut returns the parts of the sheet, with the rows of the heights that
// heights gives, the number of pages that each part keeps, and the number
// of pages of the sheet.
func (p *parted) cut(heights [][]float64) (parts []pos, pages []int, total int) {
	since := 0
	start := func(c pos) {
		if since >= p.n && (c.r == 0 || p.cuttable(c)) {
			parts = append(parts, c)
			pages = append(pages, since)
			since = 0
		}
		if len(parts) == 0 {
			parts = append(parts, pos{c.t, 0})
		}
		since++
		total++
	}
	for t := range p.tables {
		tb := &p.tables[t]
		if len(tb.rows) == 0 {
			// A table without rows shows its head on a page.
			start(pos{t, 0})
			continue
		}
		for r := 0; r < len(tb.rows); {
			start(pos{t, r})
			r = tb.pageEnd(r, heights[t], p.avail)
		}
	}
	pages = append(pages, since)
	return parts, pages, total
}

// above returns the width of the border at the bottom of the row before
// the row r, or 0.
func (t *tableSpan) above(r int) float64 {
	if r == 0 {
		return 0
	}
	return t.rows[r-1].bottom
}

// pageEnd returns the row after the last row of the page that starts at
// the row r. The rows are as high as heights gives, and avail is the height
// of the area of the page. A page holds the head, the half of the border
// at the top of the table, and its rows up to a manual break. The half of
// the border at the bottom of the table counts only on the page where the
// table ends: when it does not fit there, the layout lays out the page
// again with room for it, and the page ends earlier.
func (t *tableSpan) pageEnd(r int, heights []float64, avail float64) int {
	top := t.headTop
	if t.heads == 0 {
		top = max(t.rows[r].top, t.above(r))
	}
	fill := func(avail float64) (end int, used float64) {
		used = heights[r]
		end = r + 1
		for end < len(t.rows) && !t.rows[end].brk && fits(top/2+t.head+used+heights[end], avail) {
			used += heights[end]
			end++
		}
		return end, used
	}
	end, used := fill(avail)
	if bottom := t.rows[len(t.rows)-1].bottom; end == len(t.rows) && !fits(top/2+t.head+used+bottom/2, avail) {
		end, _ = fill(avail - bottom/2)
	}
	return end
}

// fits reports whether a height of need points fits in avail points, as
// the layout compares them.
func fits(need, avail float64) bool {
	return need <= avail*(1+1e-9)+1e-6
}

// pageHeight returns the height of the area of a page, in points, as the
// rule @page gives it.
func (w *writer) pageHeight() float64 {
	p := w.sh.Page
	_, ph := w.paper()
	top := max(0, p.Top) + max(p.HeaderArea, 0)*w.areaScale()
	bottom := max(0, p.Bottom) + max(p.FooterArea, 0)*w.areaScale() + w.inset()
	return round2(ph) - round2(top) - round2(bottom)
}

// cuttable reports whether a part can start at the row c.r of the table
// c.t, which is not its first row: the lead rows and the tail rows of the
// cut are at most maxEdgeRows rows, and the row is not a row of an image
// that shows whole in its first cell, after its first row.
func (p *parted) cuttable(c pos) bool {
	tb := &p.tables[c.t]
	if tb.rows[c.r].inTall {
		return false
	}
	lead, tail := tb.edges(c.r)
	return c.r-lead <= maxEdgeRows && tail-c.r <= maxEdgeRows
}

// edges returns the first lead row of a cut at the row r of the table, and
// the last tail row: the row before r, from one row before the first row
// of each merged cell that holds it, and the row r, up to one row after
// the last row of each merged cell that holds it.
func (t *tableSpan) edges(r int) (lead, tail int) {
	lead = r - 1
	if f := t.rows[r-1].first; f >= 0 {
		lead = max(0, min(lead, f-1))
	}
	tail = r
	if l := t.rows[r].last; l >= 0 {
		tail = min(len(t.rows)-1, max(tail, l+1))
	}
	return lead, tail
}

// row returns the HTML of the row r of the table t.
func (p *parted) row(t, r int) string {
	tb := &p.tables[t]
	end := tb.rowsEnd
	if r+1 < len(tb.rows) {
		end = tb.rows[r+1].off
	}
	return p.body[tb.rows[r].off:end]
}

// path returns the path of the part from the place from to the place to.
func (p *parted) path(from, to pos) string {
	return p.base + ".part." + strconv.Itoa(from.t) + "." + strconv.Itoa(from.r) + "." +
		strconv.Itoa(to.t) + "." + strconv.Itoa(to.r) + ".html"
}

// places returns the places of the part of the path name, and false when
// name is not the path of a part of the sheet.
func (p *parted) places(name string) (from, to pos, ok bool) {
	rest, ok := strings.CutPrefix(name, p.base+".part.")
	if !ok {
		return pos{}, pos{}, false
	}
	rest, ok = strings.CutSuffix(rest, ".html")
	if !ok {
		return pos{}, pos{}, false
	}
	fields := strings.Split(rest, ".")
	if len(fields) != 4 {
		return pos{}, pos{}, false
	}
	var v [4]int
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return pos{}, pos{}, false
		}
		v[i] = n
	}
	from, to = pos{v[0], v[1]}, pos{v[2], v[3]}
	if !p.valid(from) || !p.valid(to) || !before(from, to) {
		return pos{}, pos{}, false
	}
	return from, to, true
}

// valid reports whether c is a place in the tables of the sheet.
func (p *parted) valid(c pos) bool {
	if c.t == len(p.tables) {
		return c.r == 0
	}
	return c.t < len(p.tables) && (c.r == 0 || c.r < len(p.tables[c.t].rows))
}

// before reports whether the place a comes before the place b.
func before(a, b pos) bool {
	return a.t < b.t || (a.t == b.t && a.r < b.r)
}

// part returns the part from the place from to the place to, which keeps
// about pages pages.
func (p *parted) part(from, to pos, pages int) layout.Part {
	cut, probe := p.write(nil, from, to, nil)
	return layout.Part{Path: p.path(from, to), Cut: cut, Probe: probe, Pages: pages}
}

// write writes the document of the part from the place from to the place
// to into b, when b is not nil. It returns the indexes of its cut row and
// of its probe row among its rows, or -1. When places is not nil, it holds
// the place of each row of the document, or a place with a negative table
// for a row that the part does not keep.
func (p *parted) write(b *strings.Builder, from, to pos, places *[]pos) (cut, probe int) {
	cut, probe = -1, -1
	rows := 0
	add := func(s string, at pos) {
		if b != nil {
			b.WriteString(s)
		}
		if places != nil {
			*places = append(*places, at)
		}
		rows++
	}
	none := pos{-1, -1}
	if b != nil {
		b.WriteString(p.head)
	}
	for t := from.t; t < len(p.tables) && before(pos{t, 0}, to); t++ {
		tb := &p.tables[t]
		r0, r1 := 0, len(tb.rows)
		if t == from.t {
			r0 = from.r
		}
		if t == to.t {
			r1 = to.r
		}
		if b != nil {
			b.WriteString(p.body[tb.start:tb.body])
		}
		for range tb.heads {
			if places != nil {
				*places = append(*places, none)
			}
			rows++
		}
		if r0 > 0 {
			add(noRowspan(p.row(t, 0)), none)
			lead, _ := tb.edges(r0)
			for r := lead; r < r0; r++ {
				add(p.row(t, r), none)
			}
			cut = rows
			add(breakBefore(p.row(t, r0)), pos{t, r0})
			r0++
		}
		for r := r0; r < r1; r++ {
			add(p.row(t, r), pos{t, r})
		}
		if r1 < len(tb.rows) {
			probe = rows
			_, tail := tb.edges(r1)
			for r := r1; r <= tail; r++ {
				add(p.row(t, r), none)
			}
		}
		if b != nil {
			b.WriteString(p.body[tb.rowsEnd:tb.end])
		}
	}
	if b != nil {
		if to.t >= len(p.tables) {
			b.WriteString(p.body[p.tail:])
		}
		b.WriteString("</body></html>\n")
	}
	return cut, probe
}

// noRowspan returns the HTML of a row without its rowspan attributes. The
// text of a cell cannot hold them, because the writer escapes the quotes.
func noRowspan(row string) string {
	const attr = ` rowspan="`
	var b strings.Builder
	for {
		i := strings.Index(row, attr)
		if i < 0 {
			break
		}
		b.WriteString(row[:i])
		row = row[i+len(attr):]
		if j := strings.IndexByte(row, '"'); j >= 0 {
			row = row[j+1:]
		}
	}
	b.WriteString(row)
	return b.String()
}

// breakBefore returns the HTML of a row with a page break before it.
func breakBefore(row string) string {
	if strings.HasPrefix(row, `<tr class="pb"`) {
		return row
	}
	return `<tr class="pb"` + strings.TrimPrefix(row, "<tr")
}

// splitter holds the long sheets of a workbook. It is the Splitter of the
// source, and the file system of the source, which gives the documents of
// the parts. It is safe for concurrent use.
type splitter struct {
	fs     *memfs.FS
	sheets map[string]*parted
	// recuts counts the calls of Recut for a probe row that fails, and
	// tails the calls for the tail of a part, for the tests.
	recuts, tails atomic.Int64
}

// The interfaces that splitter satisfies.
var (
	_ layout.Splitter = (*splitter)(nil)
	_ fs.FS           = (*splitter)(nil)
)

// Split satisfies the layout.Splitter interface.
func (s *splitter) Split(path string, lines layout.LineHeights) []layout.Part {
	p := s.sheets[path]
	if p == nil {
		return nil
	}
	cuts, pages, _ := p.cut(p.heights(lines))
	p.mu.Lock()
	p.parts, p.pages = cuts, pages
	p.mu.Unlock()
	if len(cuts) < 2 {
		return nil
	}
	parts := make([]layout.Part, len(cuts))
	for i, from := range cuts {
		to := pos{len(p.tables), 0}
		if i+1 < len(cuts) {
			to = cuts[i+1]
		}
		parts[i] = p.part(from, to, pages[i])
	}
	return parts
}

// Recut satisfies the layout.Splitter interface.
func (s *splitter) Recut(part, next layout.Part, row int) layout.Part {
	if part.Path == next.Path {
		s.tails.Add(1)
	} else {
		s.recuts.Add(1)
	}
	p := s.sheetOf(part.Path)
	if p == nil {
		return next
	}
	from, _, ok := p.places(part.Path)
	_, to, nextOK := p.places(next.Path)
	if !ok || !nextOK {
		return next
	}
	if row >= 0 {
		var places []pos
		_, end, _ := p.places(part.Path)
		p.write(nil, from, end, &places)
		if row < len(places) && places[row].t >= 0 && before(from, places[row]) && before(places[row], to) {
			from = places[row]
		}
	}
	return p.part(from, to, next.Pages+1)
}

// sheetOf returns the sheet of the path of a part, or nil.
func (s *splitter) sheetOf(name string) *parted {
	base, _, ok := strings.Cut(name, ".part.")
	if !ok {
		return nil
	}
	return s.sheets[base+".html"]
}

// Open satisfies the fs.FS interface. It gives the document of a part, and
// the files of the workbook.
func (s *splitter) Open(name string) (fs.File, error) {
	if p := s.sheetOf(name); p != nil {
		if from, to, ok := p.places(name); ok {
			var b strings.Builder
			p.write(&b, from, to, nil)
			return &partFile{Reader: bytes.NewReader([]byte(b.String())), name: name}, nil
		}
	}
	f, err := s.fs.Open(name)
	if err != nil {
		return nil, fmt.Errorf("opening %s of the workbook: %w", name, err)
	}
	return f, nil
}

// partFile is the document of a part.
type partFile struct {
	*bytes.Reader
	name string
}

// Stat satisfies the fs.File interface.
func (f *partFile) Stat() (fs.FileInfo, error) { return f, nil }

// Close satisfies the fs.File interface.
func (f *partFile) Close() error { return nil }

// Name satisfies the fs.FileInfo interface.
func (f *partFile) Name() string { return f.name[strings.LastIndexByte(f.name, '/')+1:] }

// Mode satisfies the fs.FileInfo interface.
func (f *partFile) Mode() fs.FileMode { return 0o444 }

// ModTime satisfies the fs.FileInfo interface.
func (f *partFile) ModTime() time.Time { return time.Time{} }

// IsDir satisfies the fs.FileInfo interface.
func (f *partFile) IsDir() bool { return false }

// Sys satisfies the fs.FileInfo interface.
func (f *partFile) Sys() any { return nil }
