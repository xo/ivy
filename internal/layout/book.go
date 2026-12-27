// This file is not a port. It puts the documents of a whole Source on pages,
// one after the other, for the formats of ebooks. Upstream lays out one
// document at a time.

package layout

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/fontdb"
)

// maxLoadedDocuments is the number of documents of a book whose layout a
// Book keeps. A document past it is laid out again when a page of it is
// asked for. The pages that a program holds stay valid.
const maxLoadedDocuments = 4

// pointsPerPixel converts the CSS pixels of a page to points.
const pointsPerPixel = 0.75

// BookOptions are the options of NewBook.
type BookOptions struct {
	// Limits bound the work on the book. A zero field takes its default.
	Limits ivy.Limits
	// Logger receives the log of the book, or nil.
	Logger *slog.Logger
	// Fonts are the fonts of the book, or nil for the default fonts: the
	// fonts of FontFiles, then the Go fonts, then the fonts of the system
	// when SystemFonts is set.
	Fonts *svg.FontDatabase
	// FontFiles holds font files that come before the Go fonts, such as the
	// fonts of the module github.com/xo/ivy/fonts, or nil. A program gives
	// them with ivy.Config.Fonts (D24). It is ignored when Fonts is set.
	FontFiles fs.FS
	// SystemFonts adds the fonts of the system to the default fonts. It is
	// ignored when Fonts is set.
	SystemFonts bool
	// FontConfig is a font configuration that the book shares with other
	// books, or nil for a configuration of its own. The books that share a
	// configuration take turns: each one holds the lock of the
	// configuration while it lays out or draws a page (D54). Fonts,
	// FontFiles and SystemFonts are ignored when FontConfig is set.
	//
	// If a book draws an object that draws another book, such as a slide
	// in a document, the two books must not share a configuration. The
	// lock is not reentrant, so the inner book would wait for ever.
	FontConfig *FontConfiguration
	// Links gives the links, the anchors and the bookmarks of the pages to
	// a device that takes them, such as the PDF device of pdfenc (D58). A
	// format sets it for the pages of its document, and not for a book that
	// another page draws inside it, such as the text of a shape.
	Links bool
}

// NewFontConfiguration returns a font configuration of the fonts and the
// limits of o, which books can share with FontConfig.
func (o BookOptions) NewFontConfiguration() *FontConfiguration {
	lim := o.Limits.WithDefaults()
	db, first := o.Fonts, 0
	if db == nil {
		log := o.Logger
		if log == nil {
			log = slog.New(slog.DiscardHandler)
		}
		db, first = fontdb.Load(o.FontFiles, o.SystemFonts, lim, log)
	}
	return NewFontConfiguration(db, FontConfigurationOptions{
		Limits:     lim,
		Logger:     o.Logger,
		FirstFaces: first,
	})
}

// Book is a paged document over the documents of a Source. It lays out the
// documents in their order, with the style sheets of the Source as user
// style sheets and one FontConfiguration for the whole book. The pages are
// numbered across the book, from 0.
//
// The layout is lazy: Page(n) lays out only the documents and the pages up to
// page n. Each document is one document of upstream. counter(page) goes on
// across the documents, and counter(pages) is the number of pages of the
// whole book (D43). When a document uses counter(pages), the book lays out
// the documents after it before it gives a page of that document. The book
// takes the number of pages of a document to be the same whatever the
// number of its first page.
//
// When the Source has a Splitter, the book lays out each part of a long
// document as a document of its own, and drops the pages of a part that
// the parts before it and after it keep (D55).
//
// A document that cannot be read or laid out is logged and left out, so a
// book with one bad chapter still opens. If no document gives a page, the
// book returns the first error.
//
// A Book and its pages are safe for concurrent use. The mutex of its font
// configuration serializes the layout and the drawing, because the styles
// and the fonts are not safe for concurrent use. The books that share a
// configuration share its mutex (D54).
type Book struct {
	// mu is the mutex of fc.
	mu   *sync.Mutex
	src  Source
	opts BookOptions
	lim  ivy.Limits
	log  *slog.Logger
	fc   *FontConfiguration
	docs []*bookDocument
	// loaded holds the documents whose layout is kept, the most recent
	// last.
	loaded []*bookDocument
	// loads counts the documents that the book read and laid out, for the
	// tests of the laziness.
	loads int
	// taken counts the lines that the documents of countAll took from their
	// galleys, for the tests (D57).
	taken int
	// err is the first error of a document that the book left out.
	err error
	// recordings holds the pages that Render recorded, the most recent
	// last.
	recordings []*recording
	// paths holds the path of each document of the source, as
	// DocumentPath gives it, and toc holds the bookmarks of the table of
	// contents by the name of their target, or is nil.
	paths map[string]bool
	toc   map[string][]TOCBookmark
	// formulas keeps the formulas of MathML of the documents.
	formulas FormulaCache
	// fakeMargins keeps the styles with fake margins of the documents
	// (removeFakeMargins).
	fakeMargins fakeMargins
}

// maxRecordings is the number of recorded pages that a book keeps.
const maxRecordings = 4

// recording is a page that bookPage.Render drew into a list of commands, at
// a transform whose translation is less than a pixel. The bands of a page
// that RenderImage draws replay one recording, each moved by a whole number
// of pixels (D47).
type recording struct {
	box   *Box
	t     okage.Transform
	scale float64
	list  *display.List
	// err is nil or the *ivy.PartialError of the drawing.
	err error
}

// bookDocument is a document of a book.
type bookDocument struct {
	path string
	// doc is the layout of the document, or nil when it is not loaded.
	doc *Document
	// count is the number of pages of the document, or -1 when it is not
	// known yet.
	count int
	// failed is set when the layout of the document failed after count
	// pages. The document keeps these pages.
	failed bool
	// before is the number of pages of the documents before it, which
	// the counter page of the document starts from.
	before int
	// after is the number of pages of the documents after it, which the
	// counter pages adds, or -1 when it is not known yet.
	after int

	// part is the part of a long document that the document is, or nil
	// (D55). source is the index of the long document in Source.Documents.
	part   *Part
	source int
	// starts is set when the part is known to start at a page: it is the
	// first part, or the probe row of the part before it starts a page.
	starts bool
	// probed is set when the layout found the end of the part. probeOK
	// is set when its probe row starts a page, and probeRow is the row
	// that the next part starts at otherwise.
	probed   bool
	probeOK  bool
	probeRow int
	// loading is set while the book reads and lays out the document, so
	// that the document does not wait for itself.
	loading bool
	// scale is the scale of the pages of the document, more than 1 when
	// the book shrinks it (D92), or 0 when it is not known yet.
	scale float64

	// pageRows holds the row that each page of a part starts at, or -1,
	// when the layout of the whole part found it (Document.pageStarts).
	pageRows []int
	// tail is the part that starts at the page tailFrom of the part and
	// ends where the part ends, or nil (tailPage). parent is the part of a
	// tail.
	tail     *bookDocument
	tailFrom int
	parent   *bookDocument
}

// NewBook returns the book of the documents of src. It reads no document
// yet.
func NewBook(src Source, opts BookOptions) *Book {
	lim := opts.Limits.WithDefaults()
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	fc := opts.FontConfig
	if fc == nil {
		fc = opts.NewFontConfiguration()
	}
	b := &Book{
		mu:   &fc.mu,
		src:  src,
		opts: opts,
		lim:  lim,
		log:  log,
		fc:   fc,
	}
	if opts.Links {
		b.paths = map[string]bool{}
		for _, path := range src.Documents {
			b.paths[DocumentPath(path)] = true
		}
		b.toc = tocBookmarks(src.TOC, lim)
	}
	docs := src.Documents
	// The documents are bounded as the pages are: each one has a page at
	// least.
	if n := b.maxPages(); len(docs) > n {
		log.Warn("layout: book with too many documents", "documents", len(docs), "max", n)
		docs = docs[:n]
	}
	var lines *bookLines
	if src.Splitter != nil {
		lines = &bookLines{b: b}
	}
	for i, path := range docs {
		var parts []Part
		if src.Splitter != nil {
			parts = src.Splitter.Split(path, lines)
		}
		if len(parts) == 0 {
			b.docs = append(b.docs, &bookDocument{path: path, count: -1, after: -1, source: i})
			continue
		}
		for k := range parts {
			b.docs = append(b.docs, b.newPart(parts[k], i, k == 0))
		}
	}
	return b
}

// tocBookmarks returns the bookmarks of the entries of toc by the name of
// the anchor of their target, or nil when toc has no entry. It keeps at
// most MaxObjects entries.
func tocBookmarks(toc []TOCEntry, lim ivy.Limits) map[string][]TOCBookmark {
	if len(toc) == 0 {
		return nil
	}
	m := map[string][]TOCBookmark{}
	for i, e := range toc[:min(len(toc), lim.MaxObjects)] {
		if e.Level < 1 || e.Label == "" {
			continue
		}
		p, frag, _ := strings.Cut(e.Target, "#")
		name := DocumentPath(p)
		if frag != "" {
			name += "#" + frag
		}
		m[name] = append(m[name], TOCBookmark{Index: i, Level: e.Level, Label: e.Label})
	}
	return m
}

// newPart returns the document of the part p of the long document of the
// index source in Source.Documents. starts is set for its first part.
func (b *Book) newPart(p Part, source int, starts bool) *bookDocument {
	return &bookDocument{path: p.Path, count: -1, after: -1, part: &p, source: source, starts: starts}
}

// maxPages is the number of pages of a book: the bound of the pages of one
// document of Document.
func (b *Book) maxPages() int {
	return max(1, b.lim.MaxObjects/16)
}

// PageCount lays out the whole book and returns the number of its pages.
func (b *Book) PageCount(ctx context.Context) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.countAll(ctx, b.docs, b.nextDocument())
	for i := range b.docs {
		if err := b.fix(ctx, i); err != nil {
			return 0, err
		}
		bd := b.docs[i]
		b.place(bd, n)
		count, err := b.count(ctx, bd)
		if err != nil {
			return 0, err
		}
		n += count
		if n > b.maxPages() {
			return 0, fmt.Errorf("book of more than %d pages: %w", b.maxPages(), ivy.ErrLimit)
		}
	}
	if n == 0 && b.err != nil {
		return 0, b.err
	}
	return n, nil
}

// Page returns page n of the book, from 0. It lays out the documents and the
// pages up to n. It returns an error that wraps ivy.ErrPageRange past the
// last page.
func (b *Book) Page(ctx context.Context, n int) (ivy.Page, error) {
	if n < 0 {
		return nil, fmt.Errorf("page %d: %w", n, ivy.ErrPageRange)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("laying out page %d: %w", n+1, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	offset := 0
	for i := range b.docs {
		if offset >= b.maxPages() {
			return nil, fmt.Errorf("book of more than %d pages: %w", b.maxPages(), ivy.ErrLimit)
		}
		if err := b.fix(ctx, i); err != nil {
			return nil, err
		}
		bd := b.docs[i]
		if bd.part != nil && bd.count < 0 && n-offset >= bd.part.Pages {
			// The page is past the part: count the parts up to the page at
			// the same time, as PageCount does.
			parts := b.partsTo(i, n-offset)
			b.countAll(ctx, parts, parts[len(parts)-1])
		}
		if bd.count >= 0 && n >= offset+bd.count {
			offset += bd.count
			continue
		}
		b.place(bd, offset)
		box, err := b.page(ctx, bd, n-offset)
		switch {
		case err == nil:
			// The first page of the first part of a document starts it.
			start := n == offset && (bd.part == nil || i == 0 || b.docs[i-1].source != bd.source)
			return &bookPage{book: b, box: box, n: n, doc: b.src.Documents[bd.source], start: start, scale: bd.scale}, nil
		case errors.Is(err, ErrNoPage):
			// The document has fewer pages: its count is now known.
			offset += bd.count
		default:
			return nil, err
		}
	}
	if offset == 0 && b.err != nil {
		return nil, b.err
	}
	return nil, fmt.Errorf("page %d of %d: %w", n+1, offset, ivy.ErrPageRange)
}

// load reads, styles and builds a document, and keeps it among the loaded
// documents. It returns false for a document that cannot be read, which the
// book leaves out with 0 pages. When the document uses counter(pages) in its
// content, it counts the pages of the documents after it first. When page
// is set, a document that uses counter(pages) only in its margin boxes
// counts them too. It returns the error of ctx, and an error that wraps
// ivy.ErrLimit when the book has too many pages.
func (b *Book) load(ctx context.Context, bd *bookDocument, page bool) (bool, error) {
	if bd.doc == nil {
		if err := ctx.Err(); err != nil {
			return false, fmt.Errorf("laying out %s: %w", bd.path, err)
		}
		doc, err := b.build(bd)
		if err == nil && bd.scale == 0 {
			doc, err = b.shrink(ctx, bd, doc)
			if isStop(err) {
				return false, err
			}
		}
		if err != nil {
			b.skip(bd, err)
			return false, nil
		}
		b.loads++
		bd.doc = doc
		b.keepLoaded(bd)
	} else {
		b.touch(bd)
	}
	if bd.doc.usesPages && (bd.doc.pagesInContent || page) {
		if err := b.setAfter(ctx, bd); err != nil {
			return false, err
		}
	}
	return bd.doc != nil, nil
}

// keepLoaded adds a document to the loaded documents, and drops the layout
// of the least recently used one past maxLoadedDocuments.
func (b *Book) keepLoaded(bd *bookDocument) {
	b.loaded = append(b.loaded, bd)
	if len(b.loaded) > maxLoadedDocuments {
		b.loaded[0].doc.stopGalley()
		b.loaded[0].doc = nil
		b.loaded = b.loaded[1:]
	}
}

// setAfter gives a loaded document that uses counter(pages) the number of
// pages of the documents after it. A document that uses counter(pages) only
// in its margin boxes counts its own pages first, because the parts after
// it need its end (D55), and the number of pages does not change its
// layout.
func (b *Book) setAfter(ctx context.Context, bd *bookDocument) error {
	if p := bd.parent; p != nil && bd.after < 0 {
		// A tail ends where its part ends.
		if err := b.countAfter(ctx, p); err != nil {
			return err
		}
		bd.after = p.after
	}
	if bd.after < 0 {
		doc := bd.doc
		if !doc.pagesInContent && bd.count < 0 {
			if _, err := b.count(ctx, bd); err != nil {
				return err
			}
			if bd.doc == nil {
				return nil
			}
			doc = bd.doc
		}
		// The document stays out of the loaded documents while the book
		// counts the documents after it, so that they do not drop its
		// layout.
		b.unload(bd)
		bd.loading = true
		err := b.countAfter(ctx, bd)
		bd.loading = false
		bd.doc = doc
		b.keepLoaded(bd)
		if err != nil {
			return err
		}
	}
	bd.doc.setPagesAfter(bd.after)
	return nil
}

// countAfter sets the number of pages of the documents after bd. It counts
// them from the last one, so that a document after bd that uses
// counter(pages) finds the counts of the documents after it.
func (b *Book) countAfter(ctx context.Context, bd *bookDocument) error {
	if bd.after >= 0 {
		return nil
	}
	i := len(b.docs) - 1
	for i >= 0 && b.docs[i] != bd {
		i--
	}
	var next *bookDocument
	if i+1 < len(b.docs) {
		next = b.docs[i+1]
	}
	b.countAll(ctx, b.docs[i+1:], next)
	// The parts after bd, in order, so that each one starts at a page
	// (D55).
	for j := i + 1; j < len(b.docs); j++ {
		if err := b.fix(ctx, j); err != nil {
			return err
		}
	}
	after := 0
	for _, next := range slices.Backward(b.docs[i+1:]) {
		n, err := b.count(ctx, next)
		if err != nil {
			return err
		}
		after += n
		if after > b.maxPages() {
			return fmt.Errorf("book of more than %d pages: %w", b.maxPages(), ivy.ErrLimit)
		}
	}
	bd.after = after
	return nil
}

// place sets the number of pages before a document. A loaded document
// whose number changes, which a document before it that failed later can
// make, is laid out again.
func (b *Book) place(bd *bookDocument, before int) {
	if bd.before != before {
		bd.before = before
		b.unload(bd)
	}
}

// touch moves a loaded document to the end of the loaded documents.
func (b *Book) touch(bd *bookDocument) {
	for i, l := range b.loaded {
		if l == bd {
			b.loaded = append(append(b.loaded[:i:i], b.loaded[i+1:]...), bd)
			return
		}
	}
}

// maxCountWorkers bounds the documents that countAll lays out at the same
// time, because each one holds its layout.
const maxCountWorkers = 8

// countAll counts the pages of the documents of docs whose count is not
// known, on up to one goroutine for each CPU, before PageCount walks the
// documents (D48). Each goroutine lays out a document with a font
// configuration of its own, and keeps its count. The count of a document
// does not depend on the pages before it, as place assumes.
// A document that uses counter(pages) in its content, or whose layout
// fails, keeps no count: the walk lays it out in order, as before. A
// document that uses counter(pages) only in its margin boxes keeps its
// count, because the number of pages does not change its layout (D55).
//
// A part of a long document also keeps the end that its layout finds. Its
// count is good when the probe row of the part before it starts a page,
// which fix finds in order (D55).
//
// The book keeps the layouts of the documents that keepFrom gives, from the
// document next, so that their pages are not laid out a second time. Each
// one is laid out with the number of pages before it that keepFrom expects.
// When the number is not the same, place lays out the document again. The
// other layouts are dropped, because the number of pages before them is not
// known.
//
// The galleys of the large documents take the CPUs that the goroutines of
// countAll leave idle: a budget holds one token for each CPU, each
// goroutine of countAll holds a token until it ends, and a goroutine of a
// galley holds a token while it lays out a part (D57).
func (b *Book) countAll(ctx context.Context, docs []*bookDocument, next *bookDocument) {
	var todo []*bookDocument
	for _, bd := range docs {
		if bd.count < 0 && !bd.failed && bd.doc == nil && !bd.loading {
			todo = append(todo, bd)
		}
	}
	cpus := runtime.GOMAXPROCS(0)
	workers := min(cpus, maxCountWorkers, len(todo))
	if workers < 2 {
		return
	}
	keep := b.keepFrom(todo, next)
	counts := make([]counted, len(todo))
	for i := range counts {
		counts[i].count = -1
	}
	budget := make(cpuBudget, cpus)
	var taken atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		budget <- struct{}{}
		wg.Go(func() {
			defer budget.release()
			fc := NewFontConfiguration(b.fc.prog, FontConfigurationOptions{
				Limits:     b.lim,
				Logger:     b.opts.Logger,
				FirstFaces: b.fc.first,
			})
			for {
				i := int(taken.Add(1)) - 1
				if i >= len(todo) || ctx.Err() != nil {
					return
				}
				before, ok := keep[todo[i]]
				if !ok {
					before = -1
				}
				counts[i] = b.countAlone(ctx, todo[i], fc, before, budget)
			}
		})
	}
	wg.Wait()
	for i, bd := range todo {
		c := counts[i]
		if c.scale > 0 {
			bd.scale = c.scale
		}
		b.taken += c.taken
		if c.count >= 0 {
			bd.count = c.count
			bd.probed, bd.probeOK, bd.probeRow = c.probed, c.ok, c.row
			bd.pageRows = c.pageRows
		}
	}
	// The kept layouts go before the documents that the program asked for,
	// the first one last, so that they are dropped first.
	for i, bd := range slices.Backward(todo) {
		if c := counts[i]; c.doc != nil && c.count >= 0 && len(b.loaded) < maxLoadedDocuments {
			bd.doc, bd.before = c.doc, c.before
			b.loaded = slices.Insert(b.loaded, 0, bd)
		}
	}
}

// nextDocument returns the document after the document that the program
// asked a page of last, or the first document.
func (b *Book) nextDocument() *bookDocument {
	if len(b.docs) == 0 {
		return nil
	}
	if len(b.loaded) == 0 {
		return b.docs[0]
	}
	last := b.loaded[len(b.loaded)-1]
	if last.parent != nil {
		last = last.parent
	}
	for i, bd := range b.docs {
		if bd == last && i+1 < len(b.docs) {
			return b.docs[i+1]
		}
	}
	return nil
}

// keepFrom returns the documents of todo whose layouts countAll keeps, with
// the number of pages before each one. They are the parts of long
// documents from next, in order, as many as the free places among the
// loaded documents (maxLoadedDocuments). A document that counts the
// documents after it is out of the loaded documents while it waits, and
// takes its place again after. The number of pages before a document is
// the sum of the counts of the documents before it, with Part.Pages for a
// part whose count is not known. The documents after a document whose
// number of pages is not known keep no layout.
//
// Only a part keeps its layout, because a part has no @font-face rule
// (Part): the drawing of an image or an object takes the fonts of the
// configuration of the book, and these are the fonts of the configuration
// of the goroutine. The book does not shrink a part either (D92).
func (b *Book) keepFrom(todo []*bookDocument, next *bookDocument) map[*bookDocument]int {
	if next == nil {
		return nil
	}
	free := maxLoadedDocuments - len(b.loaded)
	for _, bd := range b.docs {
		if bd.loading {
			free--
		}
	}
	if free <= 0 {
		return nil
	}
	counting := make(map[*bookDocument]bool, len(todo))
	for _, bd := range todo {
		counting[bd] = true
	}
	keep := map[*bookDocument]int{}
	before, from := 0, false
	for _, bd := range b.docs {
		from = from || bd == next
		if from && counting[bd] && bd.part != nil {
			keep[bd] = before
			if len(keep) == free {
				break
			}
		}
		switch {
		case bd.count >= 0:
			before += bd.count
		case bd.part != nil:
			before += bd.part.Pages
		default:
			return keep
		}
	}
	return keep
}

// counted is what countAlone finds of a document: its number of pages, or
// -1, and for a part, whether its probe row starts a page and the row that
// the next part starts at otherwise. scale is the scale of its pages that
// countAlone found (D92), or 0. doc is the layout that countAlone keeps,
// with before pages before it, or nil.
type counted struct {
	count  int
	probed bool
	ok     bool
	row    int
	scale  float64
	doc    *Document
	before int
	// taken is the number of lines that the pages took from the galley.
	taken int
	// pageRows is what Document.pageStarts gives for a part.
	pageRows []int
}

// countAlone lays out a document with fc, and returns its number of pages,
// or -1 when the walk of PageCount must lay it out: for counter(pages) in
// its content, an error or a panic. When before is not negative, it lays
// out the document with before pages before it, and keeps the layout. The
// galley of a large document takes the CPUs of budget (D57).
func (b *Book) countAlone(ctx context.Context, bd *bookDocument, fc *FontConfiguration, before int, budget cpuBudget) (c counted) {
	defer func() {
		if recover() != nil {
			c = counted{count: -1}
		}
	}()
	c.count = -1
	doc, err := b.buildGalley(bd.path, nil, max(before, 0), bd.part, fc, bd.scale, budget)
	if err != nil || doc.pagesInContent {
		return c
	}
	if bd.scale == 0 {
		c.scale = 1
		if b.shrinks(bd) {
			if c.scale, err = doc.shrink(ctx, b.src.MaxShrink); err != nil {
				return counted{count: -1}
			}
		}
		if c.scale > 1 {
			etree := doc.html.EtreeElement
			if doc, err = b.buildGalley(bd.path, etree, max(before, 0), bd.part, fc, c.scale, budget); err != nil {
				return counted{count: -1}
			}
		}
	}
	n, err := doc.Count(ctx)
	if err != nil {
		return c
	}
	ok, row, err := doc.Probe(ctx)
	if err != nil {
		return c
	}
	c = counted{count: n, probed: bd.part != nil, ok: ok, row: row, scale: c.scale, taken: doc.lc.lines.taken, pageRows: doc.pageStarts()}
	if before >= 0 {
		c.doc, c.before = doc, before
	}
	return c
}

// fix makes sure that the part docs[i] starts at a page (D55). When the
// probe row of the part before it does not start a page, the pages of that
// part end before the page that holds its probe row, and fix puts the part
// that Splitter.Recut gives in the place of docs[i]: it starts at the first
// row of that page, and ends where docs[i] ends. fix lays out the part
// before docs[i] when its end is not known.
func (b *Book) fix(ctx context.Context, i int) error {
	bd := b.docs[i]
	if bd.part == nil || bd.starts || i == 0 {
		return nil
	}
	prev := b.docs[i-1]
	if prev.loading && !prev.probed {
		// The part before waits for the count of the parts after it.
		return nil
	}
	if !prev.probed {
		if _, err := b.count(ctx, prev); err != nil {
			return err
		}
	}
	if !prev.probed || prev.probeOK {
		bd.starts = true
		return nil
	}
	next := b.src.Splitter.Recut(*prev.part, *bd.part, prev.probeRow)
	b.unload(bd)
	b.docs[i] = b.newPart(next, bd.source, true)
	return nil
}

// partsTo returns the parts from docs[i] that come before the page of
// index n of the long document of docs[i], from the page of docs[i], and
// the part that is expected to hold that page.
func (b *Book) partsTo(i, n int) []*bookDocument {
	j := i
	for pages := 0; j < len(b.docs) && b.docs[j].part != nil && b.docs[j].source == b.docs[i].source && pages <= n; j++ {
		pages += max(b.docs[j].part.Pages, 1)
	}
	return b.docs[i:j]
}

// build reads a document of the book, computes its styles and builds its
// boxes. A large document gets the plan of its galley, which computes the
// styles and builds the boxes again on other goroutines, over the elements
// of the document (D57).
func (b *Book) build(bd *bookDocument) (*Document, error) {
	return b.buildGalley(bd.path, nil, bd.before, bd.part, b.fc, bd.scale, nil)
}

// buildGalley is buildTree, and gives a large document the plan of its
// galley, whose goroutines take the CPUs of budget when it is not nil.
func (b *Book) buildGalley(path string, etree *Element, before int, part *Part, fc *FontConfiguration, scale float64, budget cpuBudget) (*Document, error) {
	doc, err := b.buildTree(path, etree, before, part, fc, scale, nil)
	if err == nil {
		etree := doc.html.EtreeElement
		doc.prepareGalley(func(fc *FontConfiguration, skip map[*Element]bool) (*Document, error) {
			if b.src.RemoveFakeMargins {
				// The fake margins of an element depend on the styles of
				// the elements around it.
				skip = nil
			}
			return b.buildTree(path, etree, before, part, fc, scale, skip)
		}, budget)
	}
	return doc, err
}

// shrink finds the scale of the pages of a document whose scale is not
// known, and sets it (D92). doc is the document built at the scale 1. It
// returns doc when its pages keep their size, or the document built again
// at its scale. It also builds the document again when the styles of its
// elements use counter(pages), because the book must give the document the
// number of the pages after it before its layout, and when the layout of
// doc failed, so that the pages before the failure come one by one as
// before. It returns the error of ctx, which leaves the scale unknown.
func (b *Book) shrink(ctx context.Context, bd *bookDocument, doc *Document) (*Document, error) {
	if !b.shrinks(bd) {
		bd.scale = 1
		return doc, nil
	}
	s, err := doc.shrink(ctx, b.src.MaxShrink)
	if isStop(err) {
		doc.stopGalley()
		return nil, fmt.Errorf("laying out %s: %w", bd.path, err)
	}
	bd.scale = s
	if s == 1 && err == nil && !doc.pagesInContent {
		return doc, nil
	}
	doc.stopGalley()
	return b.build(bd)
}

// shrinks reports whether the book can shrink a document (D92): the source
// has a MaxShrink of more than 1, and the document is not in NoShrink and
// is not a part of a long document.
func (b *Book) shrinks(bd *bookDocument) bool {
	return b.src.MaxShrink > 1 && bd.part == nil && !b.src.NoShrink[bd.path]
}

// fetcher returns a fetcher of the files of the source, as LoadHTML makes
// it.
func (b *Book) fetcher() *URLFetcher {
	return &URLFetcher{FS: b.src.FS, MaxSize: b.lim.MaxMemory, Objects: b.src.Objects}
}

// buildTree reads the document path, with before pages before it, as the
// part p of a long document when p is not nil, the font configuration fc,
// and the scale of its pages, which is 1 when it is 0 (D92). When etree is
// not nil, it holds the elements of the document that an earlier build
// read. The layout does not change the elements, so the builds on several
// goroutines can share them (D57). The elements of skip and their
// descendants get no style and no box. skip is nil for none.
func (b *Book) buildTree(path string, etree *Element, before int, p *Part, fc *FontConfiguration, scale float64, skip map[*Element]bool) (doc *Document, err error) {
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, fmt.Errorf("%w: panic in %s: %v", ivy.ErrFormat, path, r)
		}
	}()
	opts := HTMLOptions{MediaType: b.src.MediaType, Limits: b.lim, Logger: b.opts.Logger}
	var h *HTML
	if etree != nil {
		h = NewHTML(etree, pathToURL(path), b.fetcher(), opts)
	} else if h, err = LoadHTML(b.src, path, opts); err != nil {
		return nil, err
	}
	user := make([]CSSSource, len(b.src.StyleSheets))
	for i, text := range b.src.StyleSheets {
		user[i] = CSSSource{Text: text}
	}
	targetCollector := NewTargetCollector(h.log)
	counterStyle := CounterStyle{}
	styleFor, err := GetAllComputedStyles(h, ComputedStylesOptions{
		UserStylesheets: user,
		// The presentational hints, such as the width of an image, are on,
		// because many ebooks rely on them.
		PresentationalHints: true,
		FontConfig:          fc,
		CounterStyle:        counterStyle,
		TargetCollector:     targetCollector,
		MediumFontSize:      b.src.FontSize,
		skip:                skip,
	})
	if err != nil {
		return nil, fmt.Errorf("styling %s: %w", path, err)
	}
	if b.src.RemoveFakeMargins {
		keys := b.fakeMarginKeys(path, h.EtreeElement, styleFor, p == nil)
		removeFakeMargins(h.EtreeElement, styleFor, keys)
	}
	keepBrowserFallbacks(h.EtreeElement, styleFor, fc)
	root, footnotes, err := BuildFormattingStructure(h, styleFor, BuildOptions{
		TargetCollector: targetCollector,
		CounterStyle:    counterStyle,
		Formulas:        &b.formulas,
	})
	if err != nil {
		return nil, fmt.Errorf("building the boxes of %s: %w", path, err)
	}
	if root == nil {
		return nil, fmt.Errorf("%s has no box: %w", path, ivy.ErrFormat)
	}
	return NewDocument(h, root, styleFor, DocumentOptions{
		FontConfig:      fc,
		TargetCollector: targetCollector,
		CounterStyle:    counterStyle,
		Footnotes:       footnotes,
		PagesBefore:     before,
		Part:            p,
		Scale:           scale,
	}), nil
}

// skip leaves out a document that failed with err, with 0 pages.
func (b *Book) skip(bd *bookDocument, err error) {
	b.log.Warn("layout: document left out", "path", bd.path, "err", err)
	b.keep(bd, err)
	bd.count = 0
	bd.failed = true
	b.ended(bd)
}

// ended sets the end of a part whose layout failed: the next part keeps the
// start that Splitter.Split gave it.
func (b *Book) ended(bd *bookDocument) {
	bd.probed, bd.probeOK = true, true
}

// keep keeps the first error of a document that the book left out or cut.
// An error that is not an error of ivy, such as a file of the source that
// cannot be read, wraps ivy.ErrFormat.
func (b *Book) keep(bd *bookDocument, err error) {
	if b.err != nil {
		return
	}
	for _, known := range []error{ivy.ErrFormat, ivy.ErrLimit, ivy.ErrDRM, ivy.ErrUnsupported, ivy.ErrPassword} {
		if errors.Is(err, known) {
			b.err = fmt.Errorf("laying out %s: %w", bd.path, err)
			return
		}
	}
	b.err = fmt.Errorf("laying out %s: %w: %w", bd.path, ivy.ErrFormat, err)
}

// isStop reports whether err stops the book: the error of a context.
func isStop(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// page returns page i of a document. It returns an error that wraps
// ErrNoPage when the document has fewer pages, and sets its count.
func (b *Book) page(ctx context.Context, bd *bookDocument, i int) (*Box, error) {
	if bd.count >= 0 && i >= bd.count {
		return nil, ErrNoPage
	}
	if box, ok, err := b.tailPage(ctx, bd, i); ok || err != nil {
		return box, err
	}
	ok, err := b.load(ctx, bd, true)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNoPage
	}
	box, err := bd.doc.Page(ctx, i)
	switch {
	case err == nil:
		return box, nil
	case isStop(err):
		// The layout stopped in the middle of a page: lay out the document
		// again next time.
		b.unload(bd)
		return nil, fmt.Errorf("laying out %s: %w", bd.path, err)
	case errors.Is(err, ErrNoPage):
		if bd.count < 0 {
			if _, err := b.count(ctx, bd); err != nil {
				return nil, err
			}
		}
		return nil, ErrNoPage
	case bd.failed:
		// The document failed before at a later page. A new layout gives
		// the pages before.
		b.unload(bd)
		if ok, err := b.load(ctx, bd, true); err != nil || !ok {
			return nil, cmpErr(err, ErrNoPage)
		}
		if box, err := bd.doc.Page(ctx, i); err == nil {
			return box, nil
		}
		return nil, ErrNoPage
	}
	// The document fails at page i: it keeps the pages before.
	b.log.Warn("layout: document cut", "path", bd.path, "page", i+1, "err", err)
	b.keep(bd, err)
	bd.count = i
	bd.failed = true
	b.ended(bd)
	return nil, ErrNoPage
}

// tailPage returns page i of the part bd from its tail, and true, when the
// layout of the part is not kept and its page i starts at a row. The tail
// is the part that Splitter.Recut gives from that row to the end of bd. So
// a page far into a long sheet, after PageCount dropped the layout of its
// part, lays out its tail and not the pages of the part before it. The
// tail is one of the loaded documents, and the next pages of the part come
// from it. It returns false when bd has its layout, or when the page does
// not start at a row: the book then lays out the whole part.
func (b *Book) tailPage(ctx context.Context, bd *bookDocument, i int) (*Box, bool, error) {
	if bd.doc != nil || bd.part == nil || bd.failed || bd.count < 0 || b.src.Splitter == nil {
		return nil, false, nil
	}
	t := bd.tail
	if t == nil || t.doc == nil || i < bd.tailFrom || t.before != bd.before+bd.tailFrom || t.scale != bd.scale {
		if i <= 0 || i >= len(bd.pageRows) || bd.pageRows[i] < 0 {
			return nil, false, nil
		}
		next := b.src.Splitter.Recut(*bd.part, *bd.part, bd.pageRows[i])
		if next.Path == bd.part.Path {
			return nil, false, nil
		}
		if t != nil {
			b.unload(t)
		}
		t = &bookDocument{
			path: next.Path, count: -1, after: -1, part: &next, source: bd.source, starts: true,
			before: bd.before + i, scale: bd.scale, parent: bd,
		}
		bd.tail, bd.tailFrom = t, i
	}
	box, err := b.page(ctx, t, i-bd.tailFrom)
	switch {
	case err == nil:
		return box, true, nil
	case isStop(err):
		return nil, true, err
	}
	// The tail does not give the page: lay out the whole part.
	b.unload(t)
	bd.tail = nil
	return nil, false, nil
}

// cmpErr returns err, or def when err is nil.
func cmpErr(err, def error) error {
	if err != nil {
		return err
	}
	return def
}

// unload drops the layout of a document.
func (b *Book) unload(bd *bookDocument) {
	bd.doc.stopGalley()
	bd.doc = nil
	for i, l := range b.loaded {
		if l == bd {
			b.loaded = append(b.loaded[:i], b.loaded[i+1:]...)
			return
		}
	}
}

// count returns the number of pages of a document. It lays out the whole
// document when the count is not known.
func (b *Book) count(ctx context.Context, bd *bookDocument) (int, error) {
	if bd.count >= 0 {
		return bd.count, nil
	}
	if bd.loading {
		return 0, fmt.Errorf("laying out %s: the document waits for its own count: %w", bd.path, ivy.ErrFormat)
	}
	ok, err := b.load(ctx, bd, false)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	n, err := bd.doc.Count(ctx)
	switch {
	case err == nil:
		bd.count = n
		if bd.part != nil {
			// The layout of the part is complete, so its end is known.
			ok, row, err := bd.doc.Probe(ctx)
			bd.probed, bd.probeOK, bd.probeRow = true, ok || err != nil, row
			if err == nil {
				bd.pageRows = bd.doc.pageStarts()
			}
		}
		return n, nil
	case isStop(err):
		b.unload(bd)
		return 0, fmt.Errorf("laying out %s: %w", bd.path, err)
	}
	// The whole layout failed. The pages of the first pass that the
	// document gives stay, until the first one that fails.
	b.unload(bd)
	if ok, err := b.load(ctx, bd, false); err != nil || !ok {
		return 0, err
	}
	n = 0
	for n < b.maxPages() {
		if _, err := bd.doc.Page(ctx, n); err != nil {
			if isStop(err) {
				b.unload(bd)
				return 0, fmt.Errorf("laying out %s: %w", bd.path, err)
			}
			break
		}
		n++
	}
	b.log.Warn("layout: document cut", "path", bd.path, "pages", n, "err", err)
	b.keep(bd, err)
	bd.count = n
	bd.failed = true
	b.ended(bd)
	return n, nil
}

// bookPage is a page of a book.
type bookPage struct {
	book *Book
	box  *Box
	n    int
	// doc is the path of the document of the page in Source.Documents, and
	// start is set on the first page of the document.
	doc   string
	start bool
	// scale is the scale of the layout of the page, which its drawing
	// undoes (D92), or 1 or less when its document keeps the size of its
	// pages.
	scale float64
}

// The interfaces that a page implements.
var (
	_ ivy.Page       = (*bookPage)(nil)
	_ display.Drawer = (*bookPage)(nil)
)

// Size satisfies the ivy.Page interface: the size of the margin box of the
// page, in points.
func (p *bookPage) Size() (float32, float32) {
	k := pointsPerPixel / p.layoutScale()
	return float32(p.box.MarginWidth() * k), float32(p.box.MarginHeight() * k)
}

// layoutScale returns the scale of the layout of the page, 1 when its
// document keeps the size of its pages.
func (p *bookPage) layoutScale() float64 {
	if p.scale > 1 && !math.IsInf(p.scale, 0) {
		return p.scale
	}
	return 1
}

// Render satisfies the ivy.Page interface. It returns an *ivy.PartialError
// when it drew the page in part.
//
// Render records the page once into a list of commands, at t without the
// whole pixels of its translation, and replays the list onto dst moved by
// those pixels. The calls of Render for the bands of one page share the
// recording, and replay it at the same time without the lock of the book
// (D47). The commands are the same as those of a drawing at t.
func (p *bookPage) Render(ctx context.Context, dst *okage.Pixmap, t okage.Transform) error {
	x, y := float32(math.Floor(float64(t.TX))), float32(math.Floor(float64(t.TY)))
	if math.IsInf(float64(x), 0) || math.IsNaN(float64(x)) || math.IsInf(float64(y), 0) || math.IsNaN(float64(y)) {
		x, y = 0, 0
	}
	at := t
	at.TX, at.TY = t.TX-x, t.TY-y
	rec, err := p.record(ctx, at, 1)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	rec.list.Replay(display.NewOkage(dst, okage.TransformFromTranslate(x, y)))
	return rec.err
}

// Draw satisfies the display.Drawer interface (D58). It draws the page as
// Book.Draw does, with the identity transform and the scale res.
func (p *bookPage) Draw(ctx context.Context, d display.Device, res float32) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	scale := float64(res)
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	rec, err := p.record(ctx, okage.IdentityTransform(), scale)
	rec.list.Replay(d)
	if err != nil {
		return err
	}
	return rec.err
}

// record returns the recording of the page at t and scale, as drawLocked
// takes them, and draws it when the book does not hold it. When the drawing
// failed, it returns an error that is not an *ivy.PartialError, with the
// recording of the commands before the error, which the book does not keep.
func (p *bookPage) record(ctx context.Context, t okage.Transform, scale float64) (*recording, error) {
	b := p.book
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, rec := range b.recordings {
		if rec.box == p.box && rec.t == t && rec.scale == scale {
			return rec, nil
		}
	}
	list := display.NewRecording()
	err := p.drawLocked(ctx, list, t, scale)
	rec := &recording{box: p.box, t: t, scale: scale, list: list, err: err}
	if _, ok := errors.AsType[*ivy.PartialError](err); err != nil && !ok {
		rec.err = nil
		return rec, err
	}
	if len(b.recordings) >= maxRecordings {
		b.recordings = slices.Delete(b.recordings, 0, len(b.recordings)-maxRecordings+1)
	}
	b.recordings = append(b.recordings, rec)
	return rec, nil
}

// Draw draws page n of the book, from 0, onto dev. t maps the points of the
// page onto the user space of dev. scale is the number of pixels of the
// device for a unit of its user space: the drawing renders the SVG images
// and the patterns of the page at that resolution. A scale that is not
// positive is 1.
//
// Draw sends the text, the paths and the images to dev as commands of the
// display list, so a device that records the commands holds the glyphs of
// the text. The clip and the groups of dev apply to the page. Draw saves
// and restores the state of dev. It returns an *ivy.PartialError when it
// drew the page in part, and an error that wraps ivy.ErrPageRange past the
// last page.
//
// Draw records the page once for t and scale, and replays the recording
// onto dev without the lock of the book. So the bands of a page that draw
// the same book share the recording, as Render does (D47), and the books
// that share a font configuration hold its lock only to record (D54). The
// commands are the same as those of a drawing onto dev.
func (b *Book) Draw(ctx context.Context, n int, dev display.Device, t okage.Transform, scale float64) error {
	page, err := b.Page(ctx, n)
	if err != nil {
		return err
	}
	p := page.(*bookPage)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	rec, err := p.record(ctx, t, scale)
	rec.list.Replay(dev)
	if err != nil {
		return err
	}
	return rec.err
}

// drawLocked draws the page onto dev, as Book.Draw does, without a
// recording. The lock of the book must be held.
func (p *bookPage) drawLocked(ctx context.Context, dev display.Device, t okage.Transform, scale float64) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &ivy.PartialError{Err: fmt.Errorf("rendering page %d: panic: %v: %w", p.n+1, r, ivy.ErrFormat)}
		}
	}()
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	// DrawPage takes the transform onto the pixels, so the device first
	// undoes the scale.
	dev.Save()
	defer dev.Restore()
	if scale != 1 {
		dev.Concat(okage.TransformFromScale(float32(1/scale), float32(1/scale)))
	}
	k := float32(pointsPerPixel / p.layoutScale())
	toDevice := t.PostScale(float32(scale), float32(scale)).PreScale(k, k)
	var links *PageLinks
	if p.book.opts.Links {
		links = &PageLinks{
			Path:       DocumentPath(p.doc),
			Start:      p.start,
			IsDocument: func(path string) bool { return p.book.paths[path] },
			TOC:        p.book.toc,
		}
	}
	err = DrawPage(ctx, dev, p.box, toDevice, DrawOptions{
		FontConfig: p.book.fc,
		Limits:     p.book.lim,
		Logger:     p.book.opts.Logger,
		Links:      links,
	})
	if pe, ok := errors.AsType[*ivy.PartialError](err); ok {
		return &ivy.PartialError{Err: fmt.Errorf("rendering page %d: %w", p.n+1, pe.Err)}
	}
	if err != nil {
		return fmt.Errorf("rendering page %d: %w", p.n+1, err)
	}
	return nil
}
