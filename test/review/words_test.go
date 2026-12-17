package review

import (
	"context"
	"image"
	"image/color"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/text"
)

// words returns the words of s, each on its own line when lines is true,
// else on one line, with boxes in their order.
func words(s string, lines bool) []Word {
	fields := strings.Fields(s)
	out := make([]Word, 0, len(fields))
	for i, f := range fields {
		w := Word{Text: f, Box: [4]float64{float64(i) * 0.1, 0.1, float64(i)*0.1 + 0.08, 0.12}}
		if lines {
			w.Box = [4]float64{0.1, 0.1 + float64(i)*0.05, 0.3, 0.12 + float64(i)*0.05}
			w.Line = i
		}
		out = append(out, w)
	}
	return out
}

func TestWordKey(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Hello,", "hello"}, {"(\uFB01ne)", "fine"}, {"soft\u00ADhyphen", "softhyphen"}, {"\u2014", ""}, {"a-b", "a-b"},
	} {
		if got := (Word{Text: tc.in}).key(); got != tc.want {
			t.Errorf("expected the key of %q to be %q, got: %q", tc.in, tc.want, got)
		}
	}
}

func TestAlignWords(t *testing.T) {
	a := words("the quick brown fox jumps over the lazy dog", false)
	b := words("the quick red fox jumps over lazy dog today", false)
	got := alignWords(a, b)
	want := []int{0, 1, -1, 3, 4, 5, 7, 8, -1}
	if !slices.Equal(got, want) {
		t.Errorf("expected the matches %v, got: %v", want, got)
	}
	if got := alignWords(nil, b); slices.ContainsFunc(got, func(i int) bool { return i >= 0 }) {
		t.Errorf("expected no match without words, got: %v", got)
	}
}

// TestAlignWordsTable compares alignWords with the alignment of the whole
// table of directions, on random words with many ties.
func TestAlignWordsTable(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		a, b := randomWords(r, r.IntN(60)), randomWords(r, r.IntN(60))
		if got, want := alignWords(a, b), alignWordsTable(a, b); !slices.Equal(got, want) {
			t.Fatalf("expected the matches %v, got: %v", want, got)
		}
	}
}

// randomWords returns n words of a few letters, some with an empty key.
func randomWords(r *rand.Rand, n int) []Word {
	out := make([]Word, n)
	for i := range out {
		out[i].Text = string(rune("abcd,"[r.IntN(5)]))
	}
	return out
}

// alignWordsTable is the alignWords of round 16 of the review, which
// keeps the table of the directions of all the cells.
func alignWordsTable(a, b []Word) []int {
	ka, kb := make([]string, len(a)), make([]string, len(b))
	for i, w := range a {
		ka[i] = w.key()
	}
	for i, w := range b {
		kb[i] = w.key()
	}
	n, m := len(a), len(b)
	match := make([]int, m)
	for j := range match {
		match[j] = -1
	}
	if n == 0 || m == 0 {
		return match
	}
	const (
		diag = iota
		up
		left
	)
	from := make([]uint8, (n+1)*(m+1))
	prev := make([]int32, m+1)
	cur := make([]int32, m+1)
	for j := 1; j <= m; j++ {
		prev[j] = -int32(j)
		from[j] = left
	}
	for i := 1; i <= n; i++ {
		cur[0] = -int32(i)
		from[i*(m+1)] = up
		for j := 1; j <= m; j++ {
			s := int32(-1)
			if ka[i-1] != "" && ka[i-1] == kb[j-1] {
				s = 2
			}
			best, dir := prev[j-1]+s, uint8(diag)
			if v := prev[j] - 1; v > best {
				best, dir = v, up
			}
			if v := cur[j-1] - 1; v > best {
				best, dir = v, left
			}
			cur[j] = best
			from[i*(m+1)+j] = dir
		}
		prev, cur = cur, prev
	}
	for i, j := n, m; i > 0 && j > 0; {
		switch from[i*(m+1)+j] {
		case diag:
			if ka[i-1] != "" && ka[i-1] == kb[j-1] {
				match[j-1] = i - 1
			}
			i--
			j--
		case up:
			i--
		default:
			j--
		}
	}
	return match
}

func TestSetLines(t *testing.T) {
	ws := []Word{
		{Box: [4]float64{0.1, 0.10, 0.2, 0.12}}, {Box: [4]float64{0.25, 0.10, 0.3, 0.12}},
		{Box: [4]float64{0.1, 0.14, 0.2, 0.16}}, {Box: [4]float64{0.25, 0.141, 0.3, 0.161}},
		// a word that starts before the start of the word before it
		{Box: [4]float64{0.05, 0.141, 0.08, 0.161}},
	}
	setLines(ws)
	got := make([]int, 0, len(ws))
	for _, w := range ws {
		got = append(got, w.Line)
	}
	if want := []int{0, 0, 1, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("expected the lines %v, got: %v", want, got)
	}
}

func TestParseTSV(t *testing.T) {
	out := "level\tpage_num\tpar_num\tblock_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t612\t792\t-1\t###PAGE###\n" +
		"4\t1\t0\t0\t0\t0\t72\t72\t100\t12\t-1\t###LINE###\n" +
		"5\t1\t0\t0\t0\t0\t72\t72\t30\t12\t100\tHello\n" +
		"5\t1\t0\t0\t0\t1\t108\t72\t40\t12\t100\tworld\n" +
		"4\t1\t0\t0\t1\t0\t72\t90\t100\t12\t-1\t###LINE###\n" +
		"5\t1\t0\t0\t1\t0\t72\t90\t30\t12\t100\tagain\n"
	ws, err := parseTSV(out)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if len(ws) != 3 || ws[0].Text != "Hello" || ws[1].Line != 0 || ws[2].Line != 1 {
		t.Fatalf("expected three words on two lines, got: %+v", ws)
	}
	if want := [4]float64{72.0 / 612, 72.0 / 792, 102.0 / 612, 84.0 / 792}; ws[0].Box != want {
		t.Errorf("expected the box %v, got: %v", want, ws[0].Box)
	}
}

func TestShift(t *testing.T) {
	rows := []*PageRow{{Page: 1}, {Page: 2}, {Page: 3}, {Page: 10}}
	pages := map[int]bool{1: true, 2: true, 3: true, 10: true}
	// the reference puts "one two three" on page 1, and ivy puts "three" on
	// page 2
	text := []rowText{
		{ivy: words("one two", true), ref: words("one two three", true), ivyOK: true, refOK: true},
		{ivy: words("three four", true), ref: words("four", true), ivyOK: true, refOK: true},
		// the last words of page 3 of the reference are on page 4 of
		// ivy, which the review did not render
		{ivy: words("five six", true), ref: words("five six seven eight", true), ivyOK: true, refOK: true},
		{ivy: words("end", true), ref: words("end", true), ivyOK: true, refOK: true},
	}
	tx := alignText(rows, text)
	if tx == nil {
		t.Fatal("expected an alignment, got none")
	}
	s := tx.shift(0, 0, rows, pages, 10, 10)
	if want := (TextShift{IvyWords: 2, RefWords: 3, Matched: 3, OtherPage: 1, IvyMatched: 2}); *s != want {
		t.Errorf("expected the shift of page 1 %+v, got: %+v", want, *s)
	}
	s = tx.shift(2, 2, rows, pages, 10, 10)
	if want := (TextShift{IvyWords: 2, RefWords: 4, Matched: 4, OtherPage: 2, IvyMatched: 2}); *s != want {
		t.Errorf("expected the shift of page 3 %+v, got: %+v", want, *s)
	}
	// the words of page 2 of ivy are on page 2 of the reference, and its
	// word "three" on page 1
	s = tx.shift(1, 1, rows, pages, 10, 10)
	if s.IvyMatched != 2 || s.IvyOtherPage != 1 {
		t.Errorf("expected one word of ivy on another page, got: %+v", *s)
	}
	// a word on another line
	text = []rowText{{ivy: words("a b c d", false), ref: words("a b c d", true), ivyOK: true, refOK: true}}
	tx = alignText(rows[:1], text)
	s = tx.shift(0, 0, rows[:1], map[int]bool{1: true}, 1, 1)
	if s.Matched != 4 || s.OtherLine == 0 {
		t.Errorf("expected words on other lines, got: %+v", *s)
	}
	if alignText(rows[:1], []rowText{{ivy: words("a", true), ivyOK: true}}) != nil {
		t.Error("expected no alignment without the words of the reference")
	}
}

func TestAlignPages(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, img image.Image) string {
		if err := writePNG(filepath.Join(dir, "d", name), img); err != nil {
			t.Fatal(err)
		}
		return "d/" + name
	}
	a := blankPage(color.Black, image.Rect(20, 20, 200, 40))
	b := blankPage(color.Black, image.Rect(20, 100, 120, 170))
	c := blankPage(color.Black, image.Rect(150, 20, 230, 170))
	// ivy has the pages a and c, and the references a, b and c
	rows := []*PageRow{
		{Page: 1, Ivy: &Cell{Image: write("p1-ivy.png", a)}, Refs: []*Cell{{Image: write("p1-mupdf.png", a)}}},
		{Page: 2, Ivy: &Cell{Image: write("p2-ivy.png", c)}, Refs: []*Cell{{Image: write("p2-mupdf.png", b)}}},
		{Page: 3, Ivy: &Cell{}, Refs: []*Cell{{Image: write("p3-mupdf.png", c)}}},
	}
	d := &DocReport{Pages: 2, RefPages: 3, Rows: rows}
	ds := docScoring{root: dir, th: DefaultThresholds, text: make([]rowText, 3)}
	if got, want := alignPages(d, rows, nil, ds), []int{0, 2, 2}; !slices.Equal(got, want) {
		t.Errorf("expected the alignment %v, got: %v", want, got)
	}
	d.Pages = 3
	if got, want := alignPages(d, rows, nil, ds), []int{0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("expected each page with its own with as many pages, got: %v", got)
	}
	scoreDoc(context.Background(), d, ds)
	if d.Classes[ClassPass] != 1 || rows[2].Score == nil || rows[2].Score.Class != ClassMissing {
		t.Errorf("expected a page that passes and a missing page, got: %v", d.Classes)
	}
}

func TestPageWords(t *testing.T) {
	ctx := context.Background()
	doc, err := text.Format.Open(ctx, strings.NewReader("Hello world\n\nsecond line\n"), ivy.Config{})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	defer doc.Close()
	pager, ok := doc.(ivy.Pager)
	if !ok {
		t.Fatal("expected pages")
	}
	page, err := pager.Page(ctx, 0)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	ws, err := pageWords(ctx, page)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	got := make([]string, 0, len(ws))
	for _, w := range ws {
		got = append(got, w.Text)
		if !(w.Box[0] < w.Box[2]) || !(w.Box[1] < w.Box[3]) || w.Box[0] < 0 || w.Box[3] > 1 {
			t.Errorf("expected a box inside the page, got: %v for %q", w.Box, w.Text)
		}
	}
	if want := []string{"Hello", "world", "second", "line"}; !slices.Equal(got, want) {
		t.Fatalf("expected the words %v, got: %v", want, got)
	}
	if ws[1].Line != 0 || ws[2].Line != 1 || !(ws[2].Box[1] > ws[0].Box[3]-0.001) {
		t.Errorf("expected two lines, got: %+v", ws)
	}
}

// TestRowTextSource checks that a row takes the words of the first
// reference that has a page there without a known fault, so a row past
// the last page of the export of Office takes the words of LibreOffice
// (item 57).
func TestRowTextSource(t *testing.T) {
	pdfs := map[string]string{"msoffice": "office.pdf", "soffice": "lo.pdf"}
	both := &PageRow{Refs: []*Cell{{Ref: "msoffice", Image: "a.png"}, {Ref: "msoffice", Image: "b.png"}, {Ref: "soffice", Image: "c.png"}}}
	past := &PageRow{Refs: []*Cell{{Ref: "msoffice"}, {Ref: "msoffice"}, {Ref: "soffice", Image: "c.png"}}}
	none := &PageRow{Refs: []*Cell{{Ref: "msoffice"}, {Ref: "soffice"}}}
	fault := &PageRow{Refs: []*Cell{{Ref: "msoffice", Image: "a.png", Fault: "A4 on Letter"}, {Ref: "soffice", Image: "c.png"}}}
	for _, tc := range []struct {
		row  *PageRow
		want string
	}{
		{both, "office.pdf"}, {past, "lo.pdf"}, {none, ""}, {fault, "lo.pdf"},
	} {
		if got := rowTextSource(tc.row, pdfs); got != tc.want {
			t.Errorf("expected %q, got: %q", tc.want, got)
		}
	}
}
