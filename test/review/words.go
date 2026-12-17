package review

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
)

// Word is a word of a page, for the shift of the text of D80.
type Word struct {
	Text string
	// Box is the left, the top, the right and the bottom of the word, in
	// fractions of the width and of the height of the page.
	Box [4]float64
	// Line is the number of the line of the word on its page, from 0.
	Line int
}

// key returns the text of w that the alignment compares: in lower case,
// without the punctuation at its ends, the characters that draw nothing
// and the ligatures of Latin letters. It is empty for a word of
// punctuation only.
func (w Word) key() string {
	s := strings.ToLower(latinLigatures.Replace(w.Text))
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s)
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) })
}

// latinLigatures replaces the ligatures of Latin letters with their
// letters, as a reader of the text of a PDF file writes them.
var latinLigatures = strings.NewReplacer("ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi",
	"ﬄ", "ffl", "ﬅ", "st", "ﬆ", "st")

// textKinds reports whether the page of ivy of a document of the kind
// gives its words to the review: the formats that ivy lays out or that
// draw runs of glyphs with their text. ivy draws the glyphs of a PDF or
// PostScript file without their text, and an image has no text (D64).
func textKind(kind string) bool {
	switch routeFor(kind) {
	case pdfRoute, gsRoute, djvuRoute, magickRoute, rasterRoute, noRoute, inkscapeRoute:
		return false
	}
	return true
}

// pdfText reports whether the page of ivy of a document of the kind takes
// the words of the PDF file that ivy draws, for the shift search of D86.
// ivy draws the glyphs of a PDF file without their text, at the places that
// the file gives them, so pdftotext gives the words of the file at those
// places for the two pages (item 57 of the backlog). A missing element that
// a shift pairs must then keep its words at their places, and a line of
// text cannot pair with the line next to it.
func pdfText(kind string) bool {
	return routeFor(kind) == pdfRoute
}

// pageWords returns the words of the runs of glyphs that page draws, in
// the order of the runs, with their lines. It returns nil for a page that
// has no display list.
func pageWords(ctx context.Context, page ivy.Page) ([]Word, error) {
	d, ok := page.(display.Drawer)
	if !ok {
		return nil, nil
	}
	w, h := page.Size()
	clip, ok := okage.RectFromXYWH(0, 0, w, h)
	if !ok {
		return nil, nil
	}
	c := &wordDevice{page: clip, w: w, h: h, state: wordState{t: okage.IdentityTransform(), clip: clip}}
	if err := d.Draw(ctx, c, 1); err != nil {
		if _, partial := errors.AsType[*ivy.PartialError](err); !partial {
			return nil, fmt.Errorf("drawing the words of the page: %w", err)
		}
	}
	setLines(c.words)
	return c.words, nil
}

// wordDevice is a device that keeps the words of the runs of glyphs, with
// their boxes on the page.
type wordDevice struct {
	words []Word
	// page is the box of the page, and w and h its size.
	page  okage.Rect
	w, h  float32
	state wordState
	stack []wordState
	// hidden counts the groups of opacity 0, from the outer one.
	hidden int
}

// wordState is the transform and the bounds of the clip on the page.
// empty is true when the clip is empty.
type wordState struct {
	t     okage.Transform
	clip  okage.Rect
	empty bool
}

// Save satisfies the display.Device interface.
func (c *wordDevice) Save() {
	c.stack = append(c.stack, c.state)
}

// Restore satisfies the display.Device interface.
func (c *wordDevice) Restore() {
	if n := len(c.stack); n > 0 {
		c.state = c.stack[n-1]
		c.stack = c.stack[:n-1]
	}
}

// Concat satisfies the display.Device interface.
func (c *wordDevice) Concat(t okage.Transform) {
	c.state.t = c.state.t.PreConcat(t)
}

// ClipPath satisfies the display.Device interface.
func (c *wordDevice) ClipPath(p *okage.Path, _ okage.FillRule) {
	if p == nil {
		c.state.empty = true
		return
	}
	b, ok := p.Bounds().Transform(c.state.t)
	if !ok {
		return
	}
	clip, ok := c.state.clip.Intersect(b)
	if !ok {
		c.state.empty = true
		return
	}
	c.state.clip = clip
}

func (*wordDevice) FillPath(*okage.Path, okage.FillRule, okage.Shader)           {}
func (*wordDevice) StrokePath(*okage.Path, okage.Stroke, okage.Shader)           {}
func (*wordDevice) DrawImage(image.Image, okage.Transform, display.ImageOptions) {}
func (*wordDevice) FillMask(*image.Alpha, okage.Transform, display.ImageOptions, okage.Shader) {
}

// BeginGroup satisfies the display.Device interface. A group of opacity 0
// shows nothing.
func (c *wordDevice) BeginGroup(g display.Group) {
	c.Save()
	if c.hidden > 0 || !(g.Opacity > 0) {
		c.hidden++
	}
}

// EndGroup satisfies the display.Device interface.
func (c *wordDevice) EndGroup() {
	if c.hidden > 0 {
		c.hidden--
	}
	c.Restore()
}

// FillGlyphs satisfies the display.Device interface. A glyph counts when
// the middle of its box is inside the clip and the page. The box of a
// glyph is its advance along the baseline, from 0.8 em above it to 0.2 em
// below it.
func (c *wordDevice) FillGlyphs(run display.GlyphRun, _ okage.Shader) {
	if c.hidden > 0 || c.state.empty || run.Face == nil || !run.TextRanges() || len(run.Glyphs) == 0 || !(run.Size > 0) {
		return
	}
	// boxes holds the left, top, right and bottom of the glyphs of the
	// cluster that starts at each byte of the text
	boxes := make([][4]float32, len(run.Text))
	has := make([]bool, len(run.Text))
	for _, g := range run.Glyphs {
		if g.ID == 0 || g.Start >= g.End {
			continue
		}
		adv := run.Face.Advance(g.ID) * run.Size
		corners := [4]okage.Point{{X: 0, Y: -0.8 * run.Size}, {X: adv, Y: -0.8 * run.Size}, {X: adv, Y: 0.2 * run.Size}, {X: 0, Y: 0.2 * run.Size}}
		var r [4]float32
		for k := range corners {
			p := corners[k]
			run.Transform.MapPoint(&p)
			p.X += g.X - run.Transform.TX
			p.Y += g.Y - run.Transform.TY
			c.state.t.MapPoint(&p)
			if k == 0 {
				r = [4]float32{p.X, p.Y, p.X, p.Y}
				continue
			}
			r = joinBox(r, [4]float32{p.X, p.Y, p.X, p.Y})
		}
		mx, my := (r[0]+r[2])/2, (r[1]+r[3])/2
		clip := c.state.clip
		if mx < clip.Left() || mx > clip.Right() || my < clip.Top() || my > clip.Bottom() {
			continue
		}
		if i := g.Start; has[i] {
			boxes[i] = joinBox(boxes[i], r)
		} else {
			boxes[i], has[i] = r, true
		}
	}
	// the words of the text: the runs of characters between the spaces
	// whose glyphs the page shows
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		var r [4]float32
		ok := false
		for i := start; i < end; i++ {
			switch {
			case !has[i]:
			case !ok:
				r, ok = boxes[i], true
			default:
				r = joinBox(r, boxes[i])
			}
		}
		if ok {
			c.words = append(c.words, Word{Text: run.Text[start:end], Box: [4]float64{
				float64(r[0] / c.w), float64(r[1] / c.h), float64(r[2] / c.w), float64(r[3] / c.h),
			}})
		}
		start = -1
	}
	for i, r := range run.Text {
		if unicode.IsSpace(r) {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(run.Text))
}

// joinBox returns the box that holds the boxes a and b, each the left, the
// top, the right and the bottom.
func joinBox(a, b [4]float32) [4]float32 {
	return [4]float32{min(a[0], b[0]), min(a[1], b[1]), max(a[2], b[2]), max(a[3], b[3])}
}

// setLines numbers the lines of words, in their order: a word starts a new
// line when its middle is out of the height of the word before it, or when
// it starts before the start of that word.
func setLines(words []Word) {
	line := 0
	for i := range words {
		if i > 0 {
			p, w := words[i-1].Box, words[i].Box
			mid := (w[1] + w[3]) / 2
			if mid < p[1] || mid > p[3] || w[0] < p[0]-(p[3]-p[1]) {
				line++
			}
		}
		words[i].Line = line
	}
}

// pdfWords returns the words of page n, from 1, of the PDF file at path,
// with their lines, as pdftotext of Poppler reads them from the CropBox. A
// file with a password takes password, and another file an empty one.
func pdfWords(ctx context.Context, path, password string, n int) ([]Word, error) {
	page := strconv.Itoa(n)
	args := []string{"-tsv", "-cropbox", "-enc", "UTF-8", "-f", page, "-l", page}
	if password != "" {
		args = append(args, "-upw", password)
	}
	cmd := exec.CommandContext(ctx, "pdftotext", append(args, path, "-")...)
	killGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	killRest(cmd)
	if err != nil {
		return nil, fmt.Errorf("running pdftotext: %w", err)
	}
	return parseTSV(string(out))
}

// parseTSV reads the words of the output of pdftotext -tsv: a header, then
// a line for each page, flow, line and word, with the level, the page, the
// paragraph, the block, the line, the word, the left, the top, the width,
// the height, the confidence and the text, separated by tabs. The page
// gives the size of the boxes.
func parseTSV(out string) ([]Word, error) {
	var words []Word
	var w, h float64
	line := -1
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 12 || f[0] == "level" {
			continue
		}
		var box [4]float64
		for i := range box {
			v, err := strconv.ParseFloat(f[6+i], 64)
			if err != nil {
				return nil, fmt.Errorf("reading the text of pdftotext: %w", err)
			}
			box[i] = v
		}
		switch f[0] {
		case "1":
			w, h = box[2], box[3]
		case "4":
			line++
		case "5":
			if !(w > 0) || !(h > 0) {
				continue
			}
			words = append(words, Word{
				Text: strings.Join(f[11:], "\t"),
				Box:  [4]float64{box[0] / w, box[1] / h, (box[0] + box[2]) / w, (box[1] + box[3]) / h},
				Line: max(line, 0),
			})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading the text of pdftotext: %w", err)
	}
	return words, nil
}

// maxPageWords bounds the words of a page that the alignment reads, so
// that the time of Needleman-Wunsch stays short.
const maxPageWords = 1500

// alignWords aligns the words a with the words b with the algorithm of
// Needleman-Wunsch: a match of two equal keys scores 2, and a mismatch and
// a gap score -1. It returns, for each word of b, the index of its match in
// a, or -1. A word with an empty key matches nothing.
//
// A table of the directions of all the cells takes len(a)×len(b) bytes,
// which is gigabytes for a long book. alignWords keeps instead the scores
// of one row of the table in each band of rows, and computes the
// directions of one band at a time again when it traces the path back, from
// the last band to the first. The path is the path of the whole table, and
// the memory grows as the square root of len(a), times len(b).
func alignWords(a, b []Word) []int {
	ka, kb := alignKeys(a, b)
	n, m := len(a), len(b)
	match := make([]int, m)
	for j := range match {
		match[j] = -1
	}
	if n == 0 || m == 0 {
		return match
	}
	// band is the number of rows of a band: about the square root of 4n,
	// so that the checkpoints of 4 bytes a cell and the directions of a
	// band of 1 byte a cell take about the same memory.
	band := 1
	for band*band < 4*n {
		band++
	}
	bands := (n + band - 1) / band
	// check holds the row of the scores before the first row of each band:
	// row 0 of the table for the first band.
	check := make([]int32, bands*(m+1))
	row := make([]int32, m+1)
	next := make([]int32, m+1)
	for j := 1; j <= m; j++ {
		row[j] = -int32(j)
	}
	for i := 1; i <= n; i++ {
		if (i-1)%band == 0 {
			copy(check[(i-1)/band*(m+1):], row)
		}
		alignRow(ka[i-1], kb, i, row, next, nil)
		row, next = next, row
	}
	from := make([]uint8, band*m)
	i, j := n, m
	for k := bands - 1; k >= 0 && i > 0 && j > 0; k-- {
		// the rows first+1 to last of the table are the band k
		first := k * band
		last := min(first+band, n)
		copy(row, check[k*(m+1):(k+1)*(m+1)])
		for r := first + 1; r <= last; r++ {
			alignRow(ka[r-1], kb, r, row, next, from[(r-first-1)*m:(r-first)*m])
			row, next = next, row
		}
		for i > first && j > 0 {
			switch from[(i-first-1)*m+j-1] {
			case alignDiag:
				if ka[i-1] == kb[j-1] {
					match[j-1] = i - 1
				}
				i--
				j--
			case alignUp:
				i--
			default:
				j--
			}
		}
	}
	return match
}

// The directions of a cell of the table of alignWords.
const (
	alignDiag = iota
	alignUp   // a gap in b: a word of a alone
	alignLeft // a gap in a: a word of b alone
)

// alignKeys returns the keys of the words a and b as numbers: two words
// have the same number when they have the same key. A word with an empty
// key takes -1 in a and -2 in b, so that it matches nothing.
func alignKeys(a, b []Word) ([]int32, []int32) {
	ids := map[string]int32{}
	keys := func(words []Word, empty int32) []int32 {
		out := make([]int32, len(words))
		for i, w := range words {
			k := w.key()
			if k == "" {
				out[i] = empty
				continue
			}
			id, ok := ids[k]
			if !ok {
				id = int32(len(ids))
				ids[k] = id
			}
			out[i] = id
		}
		return out
	}
	return keys(a, -1), keys(b, -2)
}

// alignRow computes row i of the table of alignWords into cur, from the
// row before it in prev, for the key ka of word i-1 of a and the keys kb of
// b. When from is not nil, it takes the direction of each cell of the row
// from column 1.
func alignRow(ka int32, kb []int32, i int, prev, cur []int32, from []uint8) {
	prev, cur = prev[:len(kb)+1], cur[:len(kb)+1]
	// diag is the cell above and to the left, and left the cell to the left
	left := -int32(i)
	cur[0] = left
	diag := prev[0]
	for j, k := range kb {
		up := prev[j+1]
		best, dir := diag-1, uint8(alignDiag)
		if ka == k {
			best = diag + 2
		}
		if up-1 > best {
			best, dir = up-1, alignUp
		}
		if left-1 > best {
			best, dir = left-1, alignLeft
		}
		cur[j+1] = best
		if from != nil {
			from[j] = dir
		}
		left, diag = best, up
	}
}
