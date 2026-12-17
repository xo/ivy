package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rowText holds the words of a row of a document: the words of the page of
// ivy and the words of the page of the reference, with ivyOK and refOK
// true when the review knows them.
type rowText struct {
	ivy, ref     []Word
	ivyOK, refOK bool
}

// docScoring holds what scoreDoc needs besides the report of the document.
type docScoring struct {
	// root is the folder of the report, which the paths of the images of
	// the cells are relative to.
	root string
	// scale is the resolution of the images divided by 96 dots per inch,
	// and dpi the resolution.
	scale float64
	dpi   int
	th    Thresholds
	// text holds the words of each row of the CropBox, in their order.
	text []rowText
	// pdfs maps the id of a reference to its PDF file, for the vote of
	// Poppler, and password is the password of the PDF file of the
	// reference "pdf".
	pdfs     map[string]string
	password string
}

// cropRows returns the rows of d without the rows of the MediaBox.
func cropRows(d *DocReport) []*PageRow {
	var rows []*PageRow
	for _, r := range d.Rows {
		if r.Box == "" {
			rows = append(rows, r)
		}
	}
	return rows
}

// scoreDoc compares each page of ivy of d with the references as D80 says,
// and sets the scores of the rows and the sums of d.
func scoreDoc(ctx context.Context, d *DocReport, ds docScoring) {
	d.Classes, d.Class, d.Severity, d.WorstPage, d.Confidence = nil, "", -1, 0, ""
	rows := cropRows(d)
	if len(rows) == 0 {
		return
	}
	for len(ds.text) < len(rows) {
		ds.text = append(ds.text, rowText{})
	}
	tx := alignText(rows, ds.text)
	align := alignPages(d, rows, tx, ds)
	pages := map[int]bool{}
	for _, r := range rows {
		pages[r.Page] = true
	}
	ivyPages := d.Pages
	if d.Preview {
		ivyPages = 1
	}
	for i, row := range rows {
		row.Score = nil
		if ctx.Err() != nil {
			return
		}
		q := align[i]
		refRow := rows[q]
		refs, names, faults := loadRefs(ds.root, refRow)
		ivyImg := loadImage(ds.root, row.Ivy)
		if ivyImg == nil && len(refs) == 0 {
			continue
		}
		valid := 0
		for k, img := range refs {
			if img != nil && !faults[k] {
				valid++
			}
		}
		if valid == 0 {
			if ivyImg != nil && d.RefPages >= 0 && row.Page > d.RefPages {
				// the reference has fewer pages
				size := ivyImg.Bounds().Size()
				s := &PageScore{Confidence: ConfidenceHigh, RefsDiff: -1, ExtraArea: 100, ExtraParts: 1, Size: size,
					MissingOutsideText: -1, ExtraOutsideText: -1, MovedOutsideText: -1, ExtraBoxes: []image.Rectangle{{Max: size}}}
				s.Classify(ds.th)
				row.Score = s
			}
			continue
		}
		refs, names, faults, votes := addVotes(ctx, d, refRow, refs, names, faults, ds)
		in := pageImages{ivy: ivyImg, refs: refs, names: names, faults: faults, scale: ds.scale}
		t := ds.text[i]
		if tx != nil && t.ivyOK && ds.text[q].refOK {
			in.ivyWords, in.refWords = tx.matched(i, q)
			in.ivyText, in.refText = nonNil(t.ivy), nonNil(ds.text[q].ref)
		}
		s := scorePage(in, ds.th)
		if s == nil {
			continue
		}
		s.Votes = votes
		if q != i {
			s.RefPage = refRow.Page
		}
		if tx != nil && t.ivyOK && ds.text[q].refOK {
			s.Text = tx.shift(i, q, rows, pages, ivyPages, d.RefPages)
		}
		s.Classify(ds.th)
		row.Score = s
	}
	sumDoc(d, rows)
}

// nonNil returns words, or an empty slice for nil words: the words of a
// page whose text is known.
func nonNil(words []Word) []Word {
	if words == nil {
		return []Word{}
	}
	return words
}

// matched returns the words of the page of ivy of row r that the
// alignment matches with a word of the reference, and the words of the
// page of the reference of row q that it matches with a word of ivy. The
// faults that these words cover are words that moved. Each slice is empty,
// not nil, when the page has no such word, because its text is known.
func (tx *docText) matched(r, q int) (ivy, ref []Word) {
	ivy, ref = []Word{}, []Word{}
	for j, i := range tx.match {
		if i < 0 {
			continue
		}
		if tx.refRow[j] == q {
			ref = append(ref, tx.ref[j])
		}
		if tx.ivyRow[i] == r {
			ivy = append(ivy, tx.ivy[i])
		}
	}
	return ivy, ref
}

// sumDoc sets the sums of d from the scores of its rows: the number of the
// pages of each class, and the worst page. The worst page is the worst
// page with a high confidence when it has a fault, else the worst page
// with a medium confidence when it has a fault, else the worst page with a
// fault, else the worst page with a high or then a medium confidence, else
// the worst page. So a fault of a page with a low confidence shows, but a
// fault with a higher confidence comes first (D80, D86).
func sumDoc(d *DocReport, rows []*PageRow) {
	var high, medium, fault, top *PageRow
	worse := func(r, than *PageRow) bool { return than == nil || r.Score.Severity > than.Score.Severity }
	for _, r := range rows {
		s := r.Score
		if s == nil {
			continue
		}
		if d.Classes == nil {
			d.Classes = map[string]int{}
		}
		d.Classes[s.Class]++
		if s.Confidence == ConfidenceHigh && worse(r, high) {
			high = r
		}
		if s.Confidence == ConfidenceMedium && worse(r, medium) {
			medium = r
		}
		if s.Class != ClassPass && worse(r, fault) {
			fault = r
		}
		if worse(r, top) {
			top = r
		}
	}
	faulty := func(r *PageRow) bool { return r != nil && r.Score.Class != ClassPass }
	var worst *PageRow
	switch {
	case faulty(high):
		worst = high
	case faulty(medium):
		worst = medium
	case fault != nil:
		worst = fault
	case high != nil:
		worst = high
	case medium != nil:
		worst = medium
	default:
		worst = top
	}
	if worst != nil {
		d.Class, d.Severity, d.WorstPage, d.Confidence = worst.Score.Class, worst.Score.Severity, worst.Page, worst.Score.Confidence
	}
}

// loadImage reads the image of the cell c, or returns nil.
func loadImage(root string, c *Cell) image.Image {
	if c == nil || c.Image == "" {
		return nil
	}
	img, err := readImage(filepath.Join(root, filepath.FromSlash(c.Image)))
	if err != nil {
		return nil
	}
	return img
}

// loadRefs reads the images of the references of row, with their columns
// and their faults.
func loadRefs(root string, row *PageRow) (refs []image.Image, names []string, faults []bool) {
	for _, c := range row.Refs {
		refs = append(refs, loadImage(root, c))
		names = append(names, c.Ref+"/"+c.Renderer)
		faults = append(faults, c.Fault != "")
	}
	return refs, names, faults
}

// voteRenderer is the column of the vote of Poppler, after the id of the
// reference.
const voteRenderer = "splash-vote"

// addVotes adds a third renderer to each conversion of the page whose two
// renderers disagree, so that the rule of the outliers can tell which
// renderer is wrong: the PDF file of the conversion drawn by Poppler
// Splash (D81). Two conversions that disagree get no vote, because Poppler
// draws the PDF file of one of them and always agrees with it. It writes
// each image next to the images of the row and returns their paths in the
// report.
func addVotes(ctx context.Context, d *DocReport, row *PageRow, refs []image.Image, names []string, faults []bool, ds docScoring) ([]image.Image, []string, []bool, []string) {
	var convs []string
	groups := map[string][]int{}
	for k, img := range refs {
		if img == nil || faults[k] {
			continue
		}
		c := row.Refs[k].Ref
		if _, ok := groups[c]; !ok {
			convs = append(convs, c)
		}
		groups[c] = append(groups[c], k)
	}
	var votes []string
	for _, c := range convs {
		g := groups[c]
		if len(g) != 2 || ds.pdfs[c] == "" || ds.dpi <= 0 {
			continue
		}
		if m, _ := Compare(refs[g[1]], refs[g[0]], false); m.Blurred <= ds.th.Disagree {
			continue
		}
		pw := ""
		if c == pdfRoute.id {
			pw = ds.password
		}
		rel := filepath.ToSlash(filepath.Join("d", d.ID, fmt.Sprintf("p%d-%s-%s", row.Page, c, voteRenderer)))
		base := filepath.Join(ds.root, filepath.FromSlash(rel))
		img, err := splashPage(ctx, ds.pdfs[c], pw, row.Page, ds.dpi, base)
		if err != nil {
			continue
		}
		refs, names, faults = append(refs, img), append(names, c+"/"+voteRenderer), append(faults, false)
		votes = append(votes, rel+".png")
	}
	return refs, names, faults, votes
}

// splashPage draws page n, from 1, of the PDF file pdf with Poppler Splash
// at dpi, from its CropBox, into the PNG file base.png, and returns it.
func splashPage(ctx context.Context, pdf, password string, n, dpi int, base string) (image.Image, error) {
	// The file can be a hard link to the image of the earlier report of
	// Score, which must not change.
	if err := os.Remove(base + ".png"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("removing the earlier vote: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	page := strconv.Itoa(n)
	args := []string{"-r", strconv.Itoa(dpi), "-aa", "yes", "-aaVector", "yes", "-cropbox", "-f", page, "-l", page, "-singlefile", "-png"}
	if password != "" {
		args = append(args, "-upw", password)
	}
	cmd := exec.CommandContext(ctx, "pdftoppm", append(args, pdf, base)...)
	killGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	killRest(cmd)
	if err != nil {
		return nil, fmt.Errorf("running pdftoppm: %w", err)
	}
	return readImage(base + ".png")
}

// docText is the words of the rendered pages of a document, each list of
// the pages in the order of the rows, with the row of each word, aligned
// with Needleman-Wunsch.
type docText struct {
	ivy, ref       []Word
	ivyRow, refRow []int
	// match holds, for each word of ref, the index of its match in ivy, or
	// -1.
	match []int
}

// alignText aligns the words of the pages of ivy with the words of the
// pages of the reference, or returns nil when no row has both.
func alignText(rows []*PageRow, text []rowText) *docText {
	tx := &docText{}
	both := false
	for i := range rows {
		t := text[i]
		if t.ivyOK && t.refOK {
			both = true
		}
		if t.ivyOK {
			for _, w := range t.ivy[:min(len(t.ivy), maxPageWords)] {
				tx.ivy = append(tx.ivy, w)
				tx.ivyRow = append(tx.ivyRow, i)
			}
		}
		if t.refOK {
			for _, w := range t.ref[:min(len(t.ref), maxPageWords)] {
				tx.ref = append(tx.ref, w)
				tx.refRow = append(tx.refRow, i)
			}
		}
	}
	if !both {
		return nil
	}
	tx.match = alignWords(tx.ivy, tx.ref)
	return tx
}

// pairs returns the number of the words of the reference on row q that the
// alignment matches with a word of ivy on row r.
func (tx *docText) pairs(r, q int) int {
	n := 0
	for j, i := range tx.match {
		if i >= 0 && tx.refRow[j] == q && tx.ivyRow[i] == r {
			n++
		}
	}
	return n
}

// count returns the number of the words with a key of row r of the rows
// of words rowOf.
func count(words []Word, rowOf []int, r int) int {
	n := 0
	for i, w := range words {
		if rowOf[i] == r && w.key() != "" {
			n++
		}
	}
	return n
}

// shift returns the shift of the words of the page of ivy of row r from
// the words of the page of the reference of row q. pages are the rendered
// pages, ivyPages and refPages the numbers of the pages of the two
// documents. A word at the start or the end of the page of the reference
// that the alignment does not match counts as a word on another page when
// the page next to it on that side is not rendered, because the review
// cannot see that page.
func (tx *docText) shift(r, q int, rows []*PageRow, pages map[int]bool, ivyPages, refPages int) *TextShift {
	t := &TextShift{IvyWords: count(tx.ivy, tx.ivyRow, r), RefWords: count(tx.ref, tx.refRow, q)}
	var idx []int
	for j, w := range tx.ref {
		if tx.refRow[j] == q && w.key() != "" {
			idx = append(idx, j)
		}
	}
	firstMatch, lastMatch := -1, -1
	for k, j := range idx {
		if tx.match[j] >= 0 {
			if firstMatch < 0 {
				firstMatch = k
			}
			lastMatch = k
		}
	}
	// the line of ivy of the most words of each line of the reference
	votes := map[[2]int]int{}
	for _, j := range idx {
		if i := tx.match[j]; i >= 0 && tx.ivyRow[i] == r {
			votes[[2]int{tx.ref[j].Line, tx.ivy[i].Line}]++
		}
	}
	major := map[int]int{}
	best := map[int]int{}
	for k, v := range votes {
		if v > best[k[0]] || (v == best[k[0]] && k[1] < major[k[0]]) {
			best[k[0]], major[k[0]] = v, k[1]
		}
	}
	for _, j := range idx {
		i := tx.match[j]
		if i < 0 {
			continue
		}
		t.Matched++
		if tx.ivyRow[i] != r {
			t.OtherPage++
			continue
		}
		a, b := tx.ivy[i], tx.ref[j]
		height := max(a.Box[3]-a.Box[1], b.Box[3]-b.Box[1])
		dy := math.Abs((a.Box[1]+a.Box[3])/2 - (b.Box[1]+b.Box[3])/2)
		if a.Line != major[b.Line] || dy > height {
			t.OtherLine++
		}
	}
	for j, i := range tx.match {
		if i >= 0 && tx.ivyRow[i] == r && tx.ivy[i].key() != "" {
			t.IvyMatched++
			if tx.refRow[j] != q {
				t.IvyOtherPage++
			}
		}
	}
	if firstMatch < 0 {
		return t
	}
	ivyPage, refPage := rows[r].Page, rows[q].Page
	hidden := func(page, total int) bool {
		return page >= 1 && (total < 0 || page <= total) && !pages[page]
	}
	if hidden(refPage+1, refPages) || hidden(ivyPage+1, ivyPages) {
		n := len(idx) - 1 - lastMatch
		t.Matched += n
		t.OtherPage += n
	}
	if hidden(refPage-1, refPages) || hidden(ivyPage-1, ivyPages) {
		t.Matched += firstMatch
		t.OtherPage += firstMatch
	}
	return t
}

// alignPages returns, for each row of rows, the row of the references that
// its page of ivy compares with. When ivy and the references have as many
// pages, it is the row itself. Else each page of ivy takes the page of the
// references that holds its words, or its ink when the pages have no
// words, in the order of the pages (D80).
func alignPages(d *DocReport, rows []*PageRow, tx *docText, ds docScoring) []int {
	align := make([]int, len(rows))
	for i := range align {
		align[i] = i
	}
	ivyPages := d.Pages
	if d.Preview {
		ivyPages = 1
	}
	if ivyPages == d.RefPages || ivyPages <= 0 || d.RefPages <= 0 || len(rows) < 2 {
		return align
	}
	n := len(rows)
	hasIvy := make([]bool, n)
	hasRef := make([]bool, n)
	thumbs := make([]image.Image, n)
	refThumbs := make([]image.Image, n)
	for i, row := range rows {
		if img := loadImage(ds.root, row.Ivy); img != nil {
			hasIvy[i] = true
			thumbs[i] = small(img)
		}
		for _, c := range row.Refs {
			if c.Fault != "" {
				continue
			}
			if img := loadImage(ds.root, c); img != nil {
				hasRef[i] = true
				refThumbs[i] = small(img)
				break
			}
		}
	}
	sim := make([][]float64, n)
	for r := range n {
		sim[r] = make([]float64, n)
		if !hasIvy[r] {
			continue
		}
		for q := range n {
			if !hasRef[q] {
				continue
			}
			var v float64
			ni, nr := 0, 0
			text := tx != nil && ds.text[r].ivyOK && ds.text[q].refOK
			if text {
				ni, nr = count(tx.ivy, tx.ivyRow, r), count(tx.ref, tx.refRow, q)
			}
			// the words decide when one of the pages has words, and the
			// ink decides when the words are not known or too few
			if text && max(ni, nr) >= ds.th.MinWords {
				v = float64(tx.pairs(r, q)) / float64(max(ni, nr))
			} else {
				m, _ := Compare(thumbs[r], refThumbs[q], false)
				v = max(0, 1-m.Blurred/40)
			}
			if q == r {
				// the page itself wins a tie
				v += 0.02
			}
			sim[r][q] = v
		}
	}
	// the best assignment of the rows with a page of ivy to the rows of
	// the references, each one at most once and in their order. A row that
	// takes no row of the references keeps its own row and adds nothing,
	// such as a page of ivy past the last page of the references.
	var best []int
	bestSum := -1.0
	cur := make([]int, n)
	var walk func(r, from int, sum float64)
	walk = func(r, from int, sum float64) {
		if r == n {
			if sum > bestSum {
				bestSum, best = sum, slices.Clone(cur)
			}
			return
		}
		if !hasIvy[r] {
			cur[r] = r
			walk(r+1, from, sum)
			return
		}
		for q := from; q < n; q++ {
			if !hasRef[q] {
				continue
			}
			cur[r] = q
			walk(r+1, q+1, sum+sim[r][q])
		}
		cur[r] = r
		walk(r+1, from, sum)
	}
	if n <= 8 {
		walk(0, 0, 0)
	}
	if best == nil {
		return align
	}
	return best
}

// small returns img at a quarter of its size, for the alignment of the
// pages by their ink.
func small(img image.Image) image.Image {
	b := img.Bounds()
	return scaleTo(flatten(img), image.Pt(max(1, b.Dx()/4), max(1, b.Dy()/4)))
}

// ScoreOptions configure Score.
type ScoreOptions struct {
	// Repo is the root of the repository of ivy, and Cache the cache folder
	// of the files and of the references.
	Repo, Cache string
	// From is the folder of an earlier report, which Score only reads, and
	// Out the folder of the new report.
	From, Out string
	// Match and Kinds select the documents, as RenderOptions does.
	Match *regexp.Regexp
	Kinds []string
	// Jobs is the number of documents at the same time.
	Jobs int
	// Text gives the comparison the words of the pages: ivy opens each
	// document again to read them, and pdftotext reads the PDF files of
	// the references.
	Text bool
	// Timeout bounds the work of ivy on one document.
	Timeout time.Duration
	// SystemFonts and FontDirs give ivy the fonts of the render, see
	// RenderOptions.
	SystemFonts bool
	FontDirs    []string
	// Worst is the number of the worst documents of each group that
	// index.html shows, see RenderOptions.
	Worst int
	// Thresholds are the thresholds of the comparison.
	Thresholds Thresholds
	// Log receives one line for each document. A nil Log writes nothing.
	Log io.Writer
}

// Score compares the pages of the earlier report in opts.From again as D80
// says, without rendering a page, and writes the report with the scores
// into opts.Out. The folder of each document of the new report gets a hard
// link to each image of the earlier one, so opts.From does not change.
func Score(ctx context.Context, opts ScoreOptions) (*Report, error) {
	if opts.From == "" || opts.Out == "" {
		return nil, errors.New("the folders of the reports are not set")
	}
	from, err := filepath.Abs(opts.From)
	if err != nil {
		return nil, fmt.Errorf("finding the earlier report: %w", err)
	}
	out, err := filepath.Abs(opts.Out)
	if err != nil {
		return nil, fmt.Errorf("finding the new report: %w", err)
	}
	if from == out {
		return nil, errors.New("the new report must go into another folder than the earlier one")
	}
	data, err := os.ReadFile(filepath.Join(from, "report.json"))
	if err != nil {
		return nil, fmt.Errorf("reading the earlier report: %w", err)
	}
	var rep Report
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, fmt.Errorf("reading the earlier report: %w", err)
	}
	if err := checkOut(out); err != nil {
		return nil, err
	}
	if opts.Jobs <= 0 {
		opts.Jobs = 1
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 2 * time.Minute
	}
	if opts.Thresholds == (Thresholds{}) {
		opts.Thresholds = DefaultThresholds
	}
	docs := rep.Docs[:0]
	for _, d := range rep.Docs {
		if opts.Match != nil && !opts.Match.MatchString(d.Name) {
			continue
		}
		if len(opts.Kinds) != 0 && !contains(opts.Kinds, d.Kind) {
			continue
		}
		docs = append(docs, d)
	}
	rep.Docs = docs
	start := time.Now()
	fonts := newFontFS(filepath.Join(opts.Repo, "fonts"), opts.FontDirs)
	ropts := RenderOptions{Repo: opts.Repo, Cache: opts.Cache, SystemFonts: opts.SystemFonts, FontDirs: opts.FontDirs, DPI: rep.DPI}
	work := make(chan *DocReport)
	var mu sync.Mutex
	done := 0
	var wg sync.WaitGroup
	for range opts.Jobs {
		wg.Go(func() {
			for d := range work {
				t := time.Now()
				err := scoreFromDisk(ctx, d, from, out, rep.DPI, ropts, fonts, opts)
				mu.Lock()
				done++
				if opts.Log != nil {
					msg := ""
					if err != nil {
						msg = " " + err.Error()
					}
					_, _ = fmt.Fprintf(opts.Log, "[%d/%d] %-5s worst %6.2f  class %-7s severity %6.2f  %5.1fs  %s%s\n",
						done, len(docs), d.Kind, d.Worst, d.Class, d.Severity, time.Since(t).Seconds(), d.Name, msg)
				}
				mu.Unlock()
			}
		})
	}
	for _, d := range docs {
		select {
		case work <- d:
		case <-ctx.Done():
		}
	}
	close(work)
	wg.Wait()
	rep.Kinds = sumKinds(rep.Docs)
	rep.Counts = map[string]int{}
	for _, d := range rep.Docs {
		rep.Counts[d.Status]++
	}
	th := opts.Thresholds
	rep.Thresholds = &th
	rep.ScoredFrom = from
	rep.Notes = append(rep.Notes, fmt.Sprintf("The scores of D80 come from the images of %s, in %.0f s.", from, time.Since(start).Seconds()))
	if err := writeReport(out, &rep, opts.Worst); err != nil {
		return &rep, err
	}
	if err := ctx.Err(); err != nil {
		return &rep, fmt.Errorf("scoring: %w", err)
	}
	return &rep, nil
}

// scoreFromDisk links the images of the document d of the report in from
// into out, reads the words of its pages, and scores it.
func scoreFromDisk(ctx context.Context, d *DocReport, from, out string, dpi int, ropts RenderOptions, fonts fs.FS, opts ScoreOptions) error {
	src, dst := filepath.Join(from, "d", d.ID), filepath.Join(out, "d", d.ID)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("making the folder of the document: %w", err)
	}
	entries, err := os.ReadDir(src)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading the folder of the document: %w", err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			if err := linkOrCopy(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
	}
	rows := cropRows(d)
	ds := docScoring{root: out, dpi: dpi, scale: float64(dpi) / 96, th: opts.Thresholds, password: d.Password()}
	e := entryOf(d)
	if r := routeFor(d.Kind); r.native {
		ds.scale = 1
	}
	ds.pdfs = refPDFs(e, rows, from, opts.Repo, opts.Cache)
	ds.text = make([]rowText, len(rows))
	if opts.Text && (textKind(d.Kind) || pdfText(d.Kind)) && (d.Status == StatusOK || d.Status == StatusPartial) {
		readText(ctx, d, e, rows, ds, ropts, fonts, opts.Timeout)
	}
	scoreDoc(ctx, d, ds)
	return nil
}

// readText reads the words of the rows of d into ds.text: the words of
// ivy, from the document that ivy opens again, and the words of the PDF
// file of the first reference of each row that has a page there
// (rowTextSource). A page of ivy of a PDF file takes the words of the
// file (pdfText).
func readText(ctx context.Context, d *DocReport, e Entry, rows []*PageRow, ds docScoring, ropts RenderOptions, fonts fs.FS, timeout time.Duration) {
	if textSource(rows, ds.pdfs) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if pdfText(d.Kind) {
		for i, row := range rows {
			ref := rowTextSource(row, ds.pdfs)
			if ref == "" {
				continue
			}
			words, err := pdfWords(ctx, ref, ds.password, row.Page)
			if err != nil {
				continue
			}
			ds.text[i].ref, ds.text[i].refOK = words, true
			if row.Ivy != nil && row.Ivy.Image != "" {
				ds.text[i].ivy, ds.text[i].ivyOK = slices.Clone(words), true
			}
		}
		return
	}
	path := e.Path(ropts.Repo, ropts.Cache)
	cfg := ivyConfig(ropts, fonts, d.Password(), d.Paper)
	cfg.Name = filepath.Base(e.Name)
	doc, _, err := openIvy(ctx, path, d.Kind, cfg)
	if doc != nil && !errors.Is(err, errStuck) {
		defer doc.close()
	}
	if err != nil {
		return
	}
	for i, row := range rows {
		if row.Ivy != nil && row.Ivy.Image != "" {
			if words, err := doc.words(ctx, row.Page-1); err == nil {
				ds.text[i].ivy, ds.text[i].ivyOK = words, words != nil
			}
		}
		if ref := rowTextSource(row, ds.pdfs); ref != "" {
			if words, err := pdfWords(ctx, ref, "", row.Page); err == nil {
				ds.text[i].ref, ds.text[i].refOK = words, true
			}
		}
	}
}

// rowTextSource returns the PDF file whose words are the words of the
// references on row: the PDF file of the first reference of the row whose
// cell has an image and no known fault, from pdfs, or an empty string. A
// reference with fewer pages, such as the export of Office of a document whose
// LibreOffice has more pages, then does not leave the row without words,
// so the shift search keeps its check of the text (item 57 of the
// backlog).
func rowTextSource(row *PageRow, pdfs map[string]string) string {
	for _, c := range row.Refs {
		if p := pdfs[c.Ref]; p != "" && c.Image != "" && c.Fault == "" {
			return p
		}
	}
	return ""
}

// textSource returns the PDF file of the first reference of rows that has
// one, which gives the words of the references, or an empty string.
func textSource(rows []*PageRow, pdfs map[string]string) string {
	for _, row := range rows {
		for _, c := range row.Refs {
			if p := pdfs[c.Ref]; p != "" {
				return p
			}
		}
	}
	return ""
}

// refPDFs returns the PDF file of each reference of rows that draws a PDF
// file, by its id, for the document of the entry e of the report in the
// folder from: the file of the document for a PDF file, the file of an
// external reference, or the conversion in the cache whose folder holds
// the image of a cell, by a hard link. A conversion without such a link is
// the latest one.
func refPDFs(e Entry, rows []*PageRow, from, repo, cache string) map[string]string {
	out := map[string]string{}
	for _, row := range rows {
		for _, c := range row.Refs {
			if _, ok := out[c.Ref]; ok || c.Image == "" || !pdfRenderer(c.Renderer) {
				continue
			}
			out[c.Ref] = findPDF(e, c, from, repo, cache)
		}
	}
	return out
}

// entryOf returns the entry of the manifest of d: its name has no paper.
func entryOf(d *DocReport) Entry {
	e := d.Entry
	if d.Paper != nil {
		e.Name = strings.TrimSuffix(e.Name, " ["+d.Paper.Name+"]")
	}
	return e
}

// pdfRenderer reports whether the renderer with the id id draws a PDF file.
func pdfRenderer(id string) bool {
	return id == mupdfRenderer.id || id == splashRenderer.id || id == cairoRenderer.id || id == chromeRenderer.id || id == pdfjsID
}

// findPDF returns the PDF file that the cell c of the document of the
// entry e draws, or an empty string, as refPDFs says.
func findPDF(e Entry, c *Cell, from, repo, cache string) string {
	if c.Ref == pdfRoute.id {
		return e.Path(repo, cache)
	}
	for _, x := range externals {
		if x.id == c.Ref {
			if x.ext != ".pdf" {
				return ""
			}
			return x.file(cache, e)
		}
	}
	hash, _, err := hashFile(e.Path(repo, cache))
	if err != nil {
		return ""
	}
	dirs, _ := filepath.Glob(filepath.Join(cache, "refs", hash[:16], c.Ref+"-*"))
	img, err := os.Stat(filepath.Join(from, filepath.FromSlash(c.Image)))
	if err != nil {
		return ""
	}
	latest, latestTime := "", time.Time{}
	for _, dir := range dirs {
		done, err := os.ReadFile(filepath.Join(dir, "done"))
		if err != nil {
			continue
		}
		pdf := filepath.Join(dir, strings.TrimSpace(string(done)))
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if st, err := os.Stat(filepath.Join(dir, f.Name())); err == nil && os.SameFile(st, img) {
				return pdf
			}
		}
		if st, err := os.Stat(pdf); err == nil && st.ModTime().After(latestTime) {
			latest, latestTime = pdf, st.ModTime()
		}
	}
	return latest
}
