// Package comic opens comic book archives: CBZ, a zip archive of images, CBT,
// a tar archive of images, and CBR, a RAR archive of images.
//
// Each image is a page, in the natural order of the names, so that page2.jpg
// comes before page10.jpg. The first page is the cover (D11). A CBZ file whose
// images ZipCrypto or the AES of WinZip encrypts, and a CBR file that encrypts
// its images or its headers, open with the password of ivy.Config, or with its
// function PasswordFunc (D12). A document describes the comic from its
// ComicInfo.xml. CBR reads every version of RAR from 1.3 to 7 with the package
// compress/rar of magic (D8). CB7 needs a decoder of 7z in magic.
package comic

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"iter"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // the WebP decoder, for image.Decode

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/raster"
	"github.com/xo/ivy/internal/zipdoc"
)

// Format describes the package for the registry of a program.
var Format = ivy.Format{
	Name: "comic",
	Mimes: []string{
		"application/vnd.comicbook+zip", "application/x-cbz", "application/x-cbt",
		"application/vnd.comicbook-rar", "application/x-cbr",
	},
	Exts: []string{"cbz", "cbt", "cbr"},
	Open: func(ctx context.Context, src ivy.Source, cfg ivy.Config) (ivy.Document, error) {
		return Open(ctx, src, WithConfig(cfg))
	},
}

// headerLimit is the number of bytes of an entry that a page reads to find
// the size of its image.
const headerLimit = 256 << 10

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

// Document is an open comic book archive.
type Document struct {
	lim     ivy.Limits
	entries []entry
	// comicInfo is the entry ComicInfo.xml, or nil.
	comicInfo *entry

	mu    sync.Mutex
	pages map[int]*raster.Page
}

// The capabilities of a document.
var (
	_ ivy.Pager     = (*Document)(nil)
	_ ivy.Previewer = (*Document)(nil)
	_ ivy.Describer = (*Document)(nil)
)

// entry is one image of the archive.
type entry struct {
	name string
	// open opens the encoded image.
	open func() (io.ReadCloser, error)
}

// Open opens a CBZ, a CBT or a CBR file. It returns an error that wraps
// ivy.ErrFormat if src is not a zip, a tar or a RAR archive.
func Open(ctx context.Context, src ivy.Source, opts ...Option) (_ *Document, err error) {
	defer recoverTo("opening comic book archive", &err)
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opening comic book archive: %w", err)
	}
	d := &Document{lim: o.cfg.Limits.WithDefaults(), pages: make(map[int]*raster.Page)}
	if d.entries, err = zipEntries(ctx, src, o.cfg); errors.Is(err, ivy.ErrFormat) {
		if d.entries, err = tarEntries(src, d.lim); errors.Is(err, ivy.ErrFormat) {
			d.entries, err = rarEntries(ctx, src, o.cfg, d.lim)
		}
	}
	if err != nil {
		return nil, err
	}
	d.entries = slices.DeleteFunc(d.entries, func(e entry) bool {
		if !isComicInfo(e.name) {
			return false
		}
		if d.comicInfo == nil {
			d.comicInfo = &e
		}
		return true
	})
	slices.SortStableFunc(d.entries, func(a, b entry) int {
		return naturalCompare(a.name, b.name)
	})
	return d, nil
}

// zipEntries lists the images of a zip archive, and its ComicInfo.xml. If the archive encrypts an
// image, it finds the password with the smallest one (D12).
func zipEntries(ctx context.Context, src ivy.Source, cfg ivy.Config) ([]entry, error) {
	archive, err := zipdoc.Open(src, cfg.Limits)
	if err != nil {
		return nil, err
	}
	var entries []entry
	var smallest *zip.File
	for _, f := range archive.Files() {
		if f.FileInfo().IsDir() || !isImage(f.Name) && !isComicInfo(f.Name) {
			continue
		}
		if zipdoc.Encrypted(f) && isImage(f.Name) && (smallest == nil || f.CompressedSize64 < smallest.CompressedSize64) {
			smallest = f
		}
		entries = append(entries, entry{name: f.Name, open: func() (io.ReadCloser, error) {
			buf, err := archive.Read(f)
			if err != nil {
				return nil, err
			}
			return io.NopCloser(bytes.NewReader(buf)), nil
		}})
	}
	if smallest != nil {
		if err := archive.Unlock(ctx, smallest, cfg); err != nil {
			return nil, fmt.Errorf("opening comic book archive: %w", err)
		}
	}
	return entries, nil
}

// tarEntries lists the images of a tar archive, and its ComicInfo.xml. A tar archive has no index,
// so tarEntries reads each header once, and keeps the offset of its data.
func tarEntries(src ivy.Source, lim ivy.Limits) ([]entry, error) {
	counter := &countingReader{r: io.NewSectionReader(src, 0, src.Size())}
	tr := tar.NewReader(counter)
	var entries []entry
	for n := 0; ; n++ {
		hdr, err := tr.Next()
		switch {
		case errors.Is(err, io.EOF) && n > 0:
			return entries, nil
		case err != nil:
			return nil, fmt.Errorf("reading archive: %w: %w", ivy.ErrFormat, err)
		case n >= lim.MaxObjects:
			return nil, fmt.Errorf("archive of more than %d entries: %w", lim.MaxObjects, ivy.ErrLimit)
		}
		if hdr.Typeflag != tar.TypeReg || !isImage(hdr.Name) && !isComicInfo(hdr.Name) {
			continue
		}
		off, size := counter.n, hdr.Size
		if size > lim.MaxMemory {
			return nil, fmt.Errorf("archive entry %s of %d bytes: %w", hdr.Name, size, ivy.ErrLimit)
		}
		entries = append(entries, entry{name: hdr.Name, open: func() (io.ReadCloser, error) {
			return io.NopCloser(io.NewSectionReader(src, off, size)), nil
		}})
	}
}

// countingReader counts the bytes that it reads.
type countingReader struct {
	r io.Reader
	n int64
}

// Read satisfies the io.Reader interface.
func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	// a reader returns io.EOF as it is, so that its caller sees the end
	return n, err //nolint:wrapcheck
}

// isImage reports whether name is an image that a page decodes. The files of
// macOS, such as those under __MACOSX/, are left out.
func isImage(name string) bool {
	base := path.Base(name)
	if strings.HasPrefix(base, ".") || strings.Contains(name, "__MACOSX/") {
		return false
	}
	switch strings.ToLower(path.Ext(base)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

// isComicInfo reports whether name is the file ComicInfo.xml of the
// Anansi Project, which describes a comic, at the root of the archive or in
// one folder.
func isComicInfo(name string) bool {
	return strings.EqualFold(path.Base(name), "ComicInfo.xml") && strings.Count(strings.Trim(name, "/"), "/") <= 1 &&
		!strings.Contains(name, "__MACOSX/")
}

// Describe satisfies the ivy.Describer interface. It reads the title, the
// writers, the language, the date, the publisher and the GTIN of the comic
// from its ComicInfo.xml. A comic without one has no facts. The title is the
// field Title, or the fields Series and Number. The GTIN is the field of
// ComicInfo 2.1 for an ISBN, an EAN or a UPC, and it is the identifier.
func (d *Document) Describe(ctx context.Context) (_ ivy.Info, err error) {
	defer recoverTo("describing comic", &err)
	if err := ctx.Err(); err != nil {
		return ivy.Info{}, fmt.Errorf("describing comic: %w", err)
	}
	if d.comicInfo == nil {
		return ivy.Info{}, nil
	}
	rc, err := d.comicInfo.open()
	if err != nil {
		return ivy.Info{}, err
	}
	defer rc.Close()
	buf, err := raster.ReadAll(rc, d.lim.MaxMemory)
	if err != nil {
		return ivy.Info{}, err
	}
	doc, err := zipdoc.ParseXML(buf, d.lim)
	if err != nil {
		return ivy.Info{}, fmt.Errorf("reading %s: %w", d.comicInfo.name, err)
	}
	root := doc.RootElement()
	var info ivy.Info
	info.Title = zipdoc.ChildText(root, "Title")
	if info.Title == "" {
		info.Title = strings.TrimSpace(zipdoc.ChildText(root, "Series") + " " + zipdoc.ChildText(root, "Number"))
	}
	for w := range strings.SplitSeq(zipdoc.ChildText(root, "Writer"), ",") {
		if w = strings.TrimSpace(w); w != "" {
			info.Authors = append(info.Authors, w)
		}
	}
	info.Language = zipdoc.ChildText(root, "LanguageISO")
	info.Publisher = zipdoc.ChildText(root, "Publisher")
	info.Identifier = zipdoc.ChildText(root, "GTIN")
	if year, err := strconv.Atoi(zipdoc.ChildText(root, "Year")); err == nil && year > 0 && year < 10000 {
		month, err := strconv.Atoi(zipdoc.ChildText(root, "Month"))
		if err != nil || month < 1 || month > 12 {
			month = 1
		}
		day, err := strconv.Atoi(zipdoc.ChildText(root, "Day"))
		if err != nil || day < 1 || day > 31 {
			day = 1
		}
		info.Created = time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	}
	return info, nil
}

// Close satisfies the ivy.Document interface.
func (d *Document) Close() error {
	return nil
}

// PageCount satisfies the ivy.Pager interface. It is the number of images.
func (d *Document) PageCount(context.Context) (int, error) {
	return len(d.entries), nil
}

// Page satisfies the ivy.Pager interface. It reads the size of the image, and
// decodes the image when the page renders.
func (d *Document) Page(ctx context.Context, n int) (_ ivy.Page, err error) {
	defer recoverTo("reading comic page", &err)
	if n < 0 || n >= len(d.entries) {
		return nil, ivy.ErrPageRange
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.pages[n]; ok {
		return p, nil
	}
	e := d.entries[n]
	size, err := d.config(ctx, e)
	if err != nil {
		return nil, err
	}
	p := raster.NewPage(size, func(ctx context.Context) (image.Image, error) {
		return d.decode(ctx, e)
	})
	d.pages[n] = p
	return p, nil
}

// Previews satisfies the ivy.Previewer interface. The cover is the first page.
func (d *Document) Previews(ctx context.Context) iter.Seq2[ivy.Preview, error] {
	return func(yield func(ivy.Preview, error) bool) {
		if len(d.entries) == 0 {
			return
		}
		e := d.entries[0]
		size, err := d.config(ctx, e)
		if err != nil {
			yield(ivy.Preview{}, err)
			return
		}
		yield(ivy.Preview{
			Kind: ivy.Cover,
			Size: size,
			Decode: func(ctx context.Context) (image.Image, error) {
				return d.decode(ctx, e)
			},
		}, nil)
	}
}

// config reads the size of the image of e, and checks it against the limits.
func (d *Document) config(ctx context.Context, e entry) (image.Point, error) {
	if err := ctx.Err(); err != nil {
		return image.Point{}, fmt.Errorf("reading %s: %w", e.name, err)
	}
	rc, err := e.open()
	if err != nil {
		return image.Point{}, err
	}
	defer rc.Close()
	buf, err := io.ReadAll(io.LimitReader(rc, headerLimit))
	if err != nil {
		return image.Point{}, fmt.Errorf("reading %s: %w: %w", e.name, ivy.ErrFormat, err)
	}
	size, err := raster.Config(buf)
	if err != nil {
		return image.Point{}, fmt.Errorf("page %s: %w", e.name, err)
	}
	if err := raster.CheckPixels(size, d.lim); err != nil {
		return image.Point{}, err
	}
	return size, nil
}

// decode decodes the image of e.
func (d *Document) decode(ctx context.Context, e entry) (_ image.Image, err error) {
	defer recoverTo("decoding "+e.name, &err)
	rc, err := e.open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	buf, err := raster.ReadAll(rc, d.lim.MaxMemory)
	if err != nil {
		return nil, err
	}
	return raster.Decode(ctx, buf, d.lim)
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

// naturalCompare compares two names, and compares each run of digits as a
// number, so that "page2" comes before "page10".
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := compareNumbers(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		ca, cb := strings.ToLower(a[:1]), strings.ToLower(b[:1])
		if ca != cb {
			return strings.Compare(ca, cb)
		}
		a, b = a[1:], b[1:]
	}
	return len(a) - len(b)
}

// digits returns the length of the run of digits at the start of s.
func digits(s string) int {
	n := 0
	for n < len(s) && '0' <= s[n] && s[n] <= '9' {
		n++
	}
	return n
}

// compareNumbers compares two numbers written in digits without leading
// zeros.
func compareNumbers(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
