package comic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/xo/magic/compress/rar"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/raster"
)

// rarArchive is an open RAR archive. To read a file of a solid archive, the
// reader of magic decodes the files before it. So each entry reads its whole
// file at once, and the archive keeps the last file that it read: the size
// of a page and its image then come from one decode, and pages that are read
// in order decode each file once.
type rarArchive struct {
	r   *rar.Reader
	lim ivy.Limits

	mu   sync.Mutex
	last *rar.File
	buf  []byte
}

// rarEntries lists the images of a RAR archive, and its ComicInfo.xml. If
// the archive encrypts its headers or an image, it finds the password with
// the password of cfg, or with its function PasswordFunc (D12).
func rarEntries(ctx context.Context, src ivy.Source, cfg ivy.Config, lim ivy.Limits) ([]entry, error) {
	a, err := openRAR(ctx, src, cfg, lim)
	if err != nil {
		return nil, err
	}
	if len(a.r.Files) > lim.MaxObjects {
		return nil, fmt.Errorf("archive of more than %d entries: %w", lim.MaxObjects, ivy.ErrLimit)
	}
	var entries []entry
	for _, f := range a.r.Files {
		if f.Dir || f.Link != rar.LinkNone || !isImage(f.Name) && !isComicInfo(f.Name) {
			continue
		}
		if f.UnpackedSize > lim.MaxMemory {
			return nil, fmt.Errorf("archive entry %s of %d bytes: %w", f.Name, f.UnpackedSize, ivy.ErrLimit)
		}
		entries = append(entries, entry{name: f.Name, open: func() (io.ReadCloser, error) {
			buf, err := a.read(f)
			if err != nil {
				return nil, err
			}
			return io.NopCloser(bytes.NewReader(buf)), nil
		}})
	}
	return entries, nil
}

// openRAR opens the RAR archive in src with the password of cfg. If the
// archive needs another password, it asks cfg.PasswordFunc for one, once
// for each attempt.
func openRAR(ctx context.Context, src ivy.Source, cfg ivy.Config, lim ivy.Limits) (*rarArchive, error) {
	password := cfg.Password
	for attempt := 1; ; attempt++ {
		a, err := tryRAR(src, password, lim)
		if !errors.Is(err, ivy.ErrPassword) || cfg.PasswordFunc == nil {
			return a, err
		}
		if cerr := ctx.Err(); cerr != nil {
			return nil, fmt.Errorf("unlocking rar archive: %w", cerr)
		}
		var perr error
		if password, perr = cfg.PasswordFunc(ctx, attempt); perr != nil {
			return nil, fmt.Errorf("asking for the password: %w: %w", ivy.ErrPassword, perr)
		}
	}
}

// tryRAR opens the RAR archive in src with password. If the archive
// encrypts an image, tryRAR reads the smallest one, so that a wrong password
// shows at once.
func tryRAR(src ivy.Source, password string, lim ivy.Limits) (*rarArchive, error) {
	r, err := rar.NewReader(src, src.Size(), &rar.ReaderOptions{Password: password, MaxDictionary: lim.MaxMemory})
	if err != nil {
		return nil, rarError("reading rar archive", err, false)
	}
	a := &rarArchive{r: r, lim: lim}
	var smallest *rar.File
	for _, f := range r.Files {
		if f.Encrypted && !f.Dir && isImage(f.Name) && (smallest == nil || f.PackedSize < smallest.PackedSize) {
			smallest = f
		}
	}
	if smallest != nil {
		if _, err := a.read(smallest); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// read returns the data of the file f, which it reads whole within the
// limits.
func (a *rarArchive) read(f *rar.File) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == f {
		return a.buf, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, rarError("reading "+f.Name, err, f.Encrypted)
	}
	defer rc.Close()
	buf, err := raster.ReadAll(rc, a.lim.MaxMemory)
	switch {
	case errors.Is(err, ivy.ErrLimit):
		return nil, fmt.Errorf("reading %s: %w", f.Name, err)
	case err != nil:
		return nil, rarError("reading "+f.Name, err, f.Encrypted)
	}
	a.last, a.buf = f, buf
	return buf, nil
}

// rarError wraps an error of the RAR package with the error of ivy that
// matches it. The data of an encrypted file that does not decode, or does
// not match its checksum, comes from a wrong password.
func rarError(what string, err error, encrypted bool) error {
	switch {
	case errors.Is(err, rar.ErrPassword), errors.Is(err, rar.ErrWrongPassword),
		encrypted && (errors.Is(err, rar.ErrChecksum) || errors.Is(err, rar.ErrCorrupt)):
		return fmt.Errorf("%s: %w: %w", what, ivy.ErrPassword, err)
	case errors.Is(err, rar.ErrUnsupported), errors.Is(err, rar.ErrVolume):
		return fmt.Errorf("%s: %w: %w", what, ivy.ErrUnsupported, err)
	}
	return fmt.Errorf("%s: %w: %w", what, ivy.ErrFormat, err)
}
