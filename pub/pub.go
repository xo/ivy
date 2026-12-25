// Package pub opens the publications of Microsoft Publisher, .pub files,
// for their pages and their previews.
//
// A publication is a Compound File, which the package cfb of magic reads.
// The package gives its thumbnail and its properties, from the stream
// "\x05SummaryInformation", and draws it with internal/metafile when it is
// in EMF or WMF.
//
// The pages of a publication of Publisher 2000 to 2010 come from three
// places (D83, D94). The stream Contents gives the pages, the master
// pages, the size of the page, the shapes of each page, the frames that a
// story flows through, the tables and the palette (pub/internal/contents).
// The storage Escher gives the shapes in Office Drawing, which
// internal/odraw reads, with their places, and the pictures. The stream
// Quill/QuillSub/CONTENTS gives the text of the stories, its formats, the
// styles and the fonts (pub/internal/quill). The package draws each page on
// the display list, with its master page behind it, as msppt draws a slide,
// and the text of the frames through the layout. A publication of
// Publisher 98 has no drawings in its storage Escher, and its stream
// Contents gives the places and the looks of the shapes. The package draws
// its text frames, its tables and its rectangles, and leaves out its other
// shapes. A file of Publisher 97, without the storage Quill, gives its
// thumbnail only.
package pub

import (
	"context"
	"fmt"
	"iter"
	"sync"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/ebook"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/msole"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/pub/internal/contents"
)

// Format describes the package for the registry of a program.
var Format = ivy.Format{
	Name:  "pub",
	Mimes: []string{"application/vnd.ms-publisher", "application/x-mspublisher"},
	Exts:  []string{"pub"},
	Open: func(ctx context.Context, src ivy.Source, cfg ivy.Config) (ivy.Document, error) {
		return Open(ctx, src, WithConfig(cfg))
	},
}

// Option is an option of Open.
type Option func(*options)

type options struct {
	cfg ivy.Config
}

// WithConfig sets the configuration that every format shares.
func WithConfig(cfg ivy.Config) Option {
	return func(o *options) {
		o.cfg = cfg
	}
}

// The streams of a publication.
const (
	streamContents = "Contents"
	streamQuill    = "Quill/QuillSub/CONTENTS"
	streamEscher   = "Escher/EscherStm"
	streamDelay    = "Escher/EscherDelayStm"
)

// Document is an open Publisher file.
type Document struct {
	cfg     ivy.Config
	summary msole.Summary
	// doc is the model of the stream Contents, quill the text, and escher
	// the shapes. doc is nil for a publication without pages.
	doc    *contents.Document
	quill  *quillDoc
	escher *escher
	pics   *odraw.Pictures

	// mu guards the pictures and the flows, which the pages load as they
	// are built.
	mu sync.Mutex
	// flows maps the id of a story that flows through linked frames to
	// its layout, or to nil when it has none. placed maps the number of
	// the chunk of a shape to its shape of the storage Escher. fontConfig
	// is the font configuration of the flows.
	flows      map[int]*flow
	placed     map[int]placed
	fontConfig *layout.FontConfiguration
	// fontDB is the font database of the configuration, which draws the
	// text of WordArt. fontsOnce reads it on first use.
	fontsOnce sync.Once
	fontDB    *svg.FontDatabase
	// faces resolves the fonts of the text against fontDB. The lock of d
	// guards it.
	faces *fontFaces
	// ctx is the context of the page that is being built.
	ctx context.Context
}

// The capabilities of a document.
var (
	_ ivy.Pager     = (*Document)(nil)
	_ ivy.Previewer = (*Document)(nil)
	_ ivy.Describer = (*Document)(nil)
)

// Open opens a Publisher file. It returns an error that wraps ivy.ErrFormat
// if src is not a Compound File with the storage Quill or the stream
// Contents of Publisher.
func Open(ctx context.Context, src ivy.Source, opts ...Option) (d *Document, err error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opening publisher file: %w", err)
	}
	defer ebook.Recover("opening publisher file", &err)
	cfg := o.cfg
	cfg.Limits = cfg.Limits.WithDefaults()
	f, err := msole.Open(src, cfg.Limits)
	if err != nil {
		return nil, err
	}
	if _, err := f.Lookup("Quill"); err != nil && !msole.Has(f, streamContents) {
		return nil, fmt.Errorf("compound file without the storage Quill of publisher: %w", ivy.ErrFormat)
	}
	summary, err := msole.ReadSummary(f, cfg.Limits)
	if err != nil {
		return nil, err
	}
	d = &Document{cfg: cfg, summary: summary, flows: make(map[int]*flow)}
	lim := cfg.Limits
	// a publication whose pages cannot be read keeps its thumbnail
	b, err := msole.ReadStream(f, streamContents, lim)
	if err != nil {
		return d, nil
	}
	if doc, err := contents.Read98(b, lim.MaxObjects); err == nil {
		d.open98(f, doc)
		return d, nil
	}
	s, err := contents.Read(b, lim.MaxObjects)
	if err != nil || s.Version != contents.Version2000 || !msole.Has(f, streamEscher) {
		return d, nil
	}
	esc, err := msole.ReadStream(f, streamEscher, lim)
	if err != nil {
		return d, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opening publisher file: %w", err)
	}
	d.doc = s.Document()
	if len(d.doc.Pages) == 0 {
		d.doc = nil
		return d, nil
	}
	d.escher = readEscher(esc, lim.MaxObjects, lim.MaxDepth)
	if q, err := msole.ReadStream(f, streamQuill, lim); err == nil {
		d.quill = readQuill(q, lim.MaxObjects, lim.MaxMemory)
	}
	var delay []byte
	if msole.Has(f, streamDelay) {
		// a publication whose pictures are too large shows its pages
		// without them
		delay, _ = msole.ReadStream(f, streamDelay, lim)
	}
	d.pics = odraw.NewPictures(d.escher.store, delay, cfg)
	return d, nil
}

// fonts returns the font database of the configuration of d.
func (d *Document) fonts() *svg.FontDatabase {
	d.fontsOnce.Do(func() {
		d.fontDB = fontdb.Of(d.cfg)
	})
	return d.fontDB
}

// Close satisfies the ivy.Document interface.
func (d *Document) Close() error {
	return nil
}

// Previews satisfies the ivy.Previewer interface. It lists the thumbnail of
// the summary information.
func (d *Document) Previews(ctx context.Context) iter.Seq2[ivy.Preview, error] {
	return d.summary.Previews(ctx, d.cfg)
}

// Describe satisfies the ivy.Describer interface. It returns the
// properties of the summary information.
func (d *Document) Describe(ctx context.Context) (ivy.Info, error) {
	if err := ctx.Err(); err != nil {
		return ivy.Info{}, fmt.Errorf("describing publisher file: %w", err)
	}
	return d.summary.Info, nil
}

// PageCount satisfies the ivy.Pager interface. A publication of Publisher
// 97, or one whose pages cannot be read, has one page with its thumbnail
// (D5, D94), or no page if it has no thumbnail.
func (d *Document) PageCount(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("counting pages: %w", err)
	}
	return d.pageCount(ctx), nil
}

// pageCount returns the number of the pages of d.
func (d *Document) pageCount(ctx context.Context) int {
	if d.doc != nil {
		return len(d.doc.Pages)
	}
	if d.hasPreview(ctx) {
		return 1
	}
	return 0
}

// Page satisfies the ivy.Pager interface. It builds the page n, from 0.
func (d *Document) Page(ctx context.Context, n int) (p ivy.Page, err error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("reading page %d: %w", n+1, err)
	}
	count := d.pageCount(ctx)
	if n < 0 || n >= count {
		return nil, fmt.Errorf("page %d of %d: %w", n+1, count, ivy.ErrPageRange)
	}
	if d.doc == nil {
		return d.thumbPage(ctx)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	defer ebook.Recover("reading publisher page", &err)
	d.ctx = ctx
	defer func() {
		d.ctx = nil
	}()
	pg, err := d.buildPage(ctx, n)
	if err != nil {
		return nil, err
	}
	return pg, nil
}
