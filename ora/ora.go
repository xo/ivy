// Package ora opens OpenRaster and Krita files.
//
// Both formats are zip archives that hold the layers of an image and the
// merged image, mergedimage.png. A document has one page, the merged image,
// and gives the thumbnail of the file as its preview (D11). A Krita file
// describes itself in documentinfo.xml: its title, its author, its subject,
// its language and its dates. The stack.xml of OpenRaster holds no such
// facts, only the size of the image and its layers. The package also
// registers both formats with the package image, so that image.Decode reads
// the merged image.
package ora

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"iter"
	"strings"
	"time"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/raster"
	"github.com/xo/ivy/internal/zipdoc"
)

// The mime types that the mimetype entry of a file declares.
const (
	mimeORA   = "image/openraster"
	mimeKrita = "application/x-krita"
)

// Format describes the package for the registry of a program.
var Format = ivy.Format{
	Name:  "ora",
	Mimes: []string{mimeORA, mimeKrita},
	Exts:  []string{"ora", "kra"},
	Open: func(ctx context.Context, src ivy.Source, cfg ivy.Config) (ivy.Document, error) {
		return Open(ctx, src, WithConfig(cfg))
	},
}

// zipHeader matches the local header of the first entry of a zip archive, up
// to its name, when the entry has no extra field.
const zipHeader = "PK\x03\x04??????????????????????\x08\x00\x00\x00"

func init() {
	image.RegisterFormat("ora", zipHeader+"mimetype"+mimeORA, Decode, DecodeConfig)
	image.RegisterFormat("kra", zipHeader+"mimetype"+mimeKrita, Decode, DecodeConfig)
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

// Document is an open OpenRaster or Krita file.
type Document struct {
	archive *zipdoc.Archive
	mime    string
	page    *raster.Page
}

// The capabilities of a document.
var (
	_ ivy.Pager     = (*Document)(nil)
	_ ivy.Previewer = (*Document)(nil)
	_ ivy.Describer = (*Document)(nil)
)

// Open opens an OpenRaster or a Krita file. It returns an error that wraps
// ivy.ErrFormat if src is neither.
func Open(ctx context.Context, src ivy.Source, opts ...Option) (_ *Document, err error) {
	defer recoverTo("opening ora", &err)
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opening ora: %w", err)
	}
	archive, err := zipdoc.Open(src, o.cfg.Limits)
	if err != nil {
		return nil, err
	}
	f := archive.Find("mimetype")
	if f == nil {
		return nil, fmt.Errorf("zip archive without mimetype: %w", ivy.ErrFormat)
	}
	buf, err := archive.Read(f)
	if err != nil {
		return nil, err
	}
	d := &Document{archive: archive, mime: strings.TrimSpace(string(buf))}
	if d.mime != mimeORA && d.mime != mimeKrita {
		return nil, fmt.Errorf("mime type %q: %w", d.mime, ivy.ErrFormat)
	}
	merged := archive.Find("mergedimage.png")
	if merged == nil {
		return nil, fmt.Errorf("%s without mergedimage.png: %w", d.mime, ivy.ErrFormat)
	}
	size, err := archive.Config(merged)
	if err != nil {
		return nil, err
	}
	if err := raster.CheckPixels(size, o.cfg.Limits); err != nil {
		return nil, err
	}
	d.page = raster.NewPage(size, func(ctx context.Context) (_ image.Image, err error) {
		defer recoverTo("decoding mergedimage.png", &err)
		return archive.Decode(ctx, merged)
	})
	return d, nil
}

// Mime returns the mime type that the file declares: "image/openraster" or
// "application/x-krita".
func (d *Document) Mime() string {
	return d.mime
}

// Close satisfies the ivy.Document interface.
func (d *Document) Close() error {
	return nil
}

// PageCount satisfies the ivy.Pager interface. A file has one page.
func (d *Document) PageCount(context.Context) (int, error) {
	return 1, nil
}

// Page satisfies the ivy.Pager interface. Page 0 is the merged image.
func (d *Document) Page(_ context.Context, n int) (ivy.Page, error) {
	if n != 0 {
		return nil, ivy.ErrPageRange
	}
	return d.page, nil
}

// Previews satisfies the ivy.Previewer interface. It lists the thumbnail of
// an OpenRaster file, or the preview of a Krita file.
func (d *Document) Previews(ctx context.Context) iter.Seq2[ivy.Preview, error] {
	return recoverPreviews(d.archive.Previews(ctx,
		zipdoc.Candidate{Kind: ivy.Thumbnail, Name: "Thumbnails/thumbnail.png"},
		zipdoc.Candidate{Kind: ivy.Thumbnail, Name: "preview.png"},
	))
}

// Describe satisfies the ivy.Describer interface. It reads the
// documentinfo.xml of a Krita file. An OpenRaster file has no facts.
func (d *Document) Describe(ctx context.Context) (_ ivy.Info, err error) {
	defer recoverTo("describing "+d.mime, &err)
	if err := ctx.Err(); err != nil {
		return ivy.Info{}, fmt.Errorf("describing %s: %w", d.mime, err)
	}
	f := d.archive.Find("documentinfo.xml")
	if d.mime != mimeKrita || f == nil {
		return ivy.Info{}, nil
	}
	doc, err := d.archive.ParseXML(f)
	if err != nil {
		return ivy.Info{}, fmt.Errorf("reading documentinfo.xml: %w", err)
	}
	var info ivy.Info
	var name, creator string
	for c := range doc.RootElement().Children() {
		switch c.TagName().Name() {
		case "about":
			info.Title = zipdoc.ChildText(c, "title")
			info.Subject = zipdoc.ChildText(c, "subject")
			info.Language = zipdoc.ChildText(c, "language")
			info.Created = kritaDate(zipdoc.ChildText(c, "creation-date"))
			info.Modified = kritaDate(zipdoc.ChildText(c, "date"))
			creator = zipdoc.ChildText(c, "initial-creator")
		case "author":
			name = zipdoc.ChildText(c, "full-name")
		}
	}
	if name == "" {
		name = creator
	}
	if name != "" {
		info.Authors = []string{name}
	}
	return info, nil
}

// kritaDate parses a date of documentinfo.xml, such as
// "2024-05-01T10:20:30", which has no zone. It returns the zero time for
// another text.
func kritaDate(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// Decode reads an OpenRaster or a Krita file from r, and returns its merged
// image. It reads at most ivy.DefaultMaxMemory bytes.
func Decode(r io.Reader) (image.Image, error) {
	d, err := openReader(r)
	if err != nil {
		return nil, err
	}
	return d.archive.Decode(context.Background(), d.archive.Find("mergedimage.png"))
}

// DecodeConfig returns the size of the merged image of the OpenRaster or
// Krita file in r, and the color model of a PNG image.
func DecodeConfig(r io.Reader) (image.Config, error) {
	d, err := openReader(r)
	if err != nil {
		return image.Config{}, err
	}
	w, h := d.page.Size()
	return image.Config{Width: int(w), Height: int(h), ColorModel: color.NRGBAModel}, nil
}

// recoverTo turns a panic into an error that wraps ivy.ErrFormat, and sets
// *err to it. An entry point of the package defers it, because a file must
// never crash ivy (D5). A fuzz test still sees the panic in the text of the
// error.
func recoverTo(what string, err *error) {
	if p := recover(); p != nil {
		*err = fmt.Errorf("%s: panic: %v: %w", what, p, ivy.ErrFormat)
	}
}

// recoverPreviews returns the previews of seq, whose Decode recovers from a
// panic.
func recoverPreviews(seq iter.Seq2[ivy.Preview, error]) iter.Seq2[ivy.Preview, error] {
	return func(yield func(ivy.Preview, error) bool) {
		for p, err := range seq {
			if decode := p.Decode; decode != nil {
				p.Decode = func(ctx context.Context) (_ image.Image, err error) {
					defer recoverTo("decoding preview", &err)
					return decode(ctx)
				}
			}
			if !yield(p, err) {
				return
			}
		}
	}
}

// openReader reads r to its end, and opens it.
func openReader(r io.Reader) (*Document, error) {
	buf, err := raster.ReadAll(r, ivy.DefaultMaxMemory)
	if err != nil {
		return nil, err
	}
	return Open(context.Background(), bytes.NewReader(buf))
}
