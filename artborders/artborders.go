// Package artborders holds the pictures of the art borders of Word, from
// ECMA-376 Part 1, 5th edition (D79). An art border draws a page border as
// a row of pictures, such as apples or stars, where w:pgBorders of a Word
// document names a value of ST_Border such as "apples".
//
// A program gives the pictures to a format with the field ArtBorders of
// ivy.Config:
//
//	cfg := ivy.Config{Fonts: fonts.FS(), ArtBorders: artborders.FS()}
//
// Without them, a format draws an art border as a line.
//
// The pictures are in their own module, so that a program that does not
// import it does not hold them. They make a program larger by about 1.2 MB.
package artborders

import (
	"bufio"
	"bytes"
	"embed"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"
)

// files holds the pictures, each once, the map of the names and the
// notice.
//
//go:embed png files.tsv NOTICE
var files embed.FS

// FS returns the pictures of the art borders and the notice of Ecma. The
// root holds the file NOTICE and 8 PNG files for each of the 165 art
// borders of ST_Border (ECMA-376 Part 1, 17.18.2), named by the value and
// the part of the border, such as "apples_topLeft.png":
//
//   - topLeft, topRight, bottomLeft and bottomRight are the corners.
//   - top, bottom, left and right are the sides, which a format repeats
//     between the corners.
//
// Each picture draws the same pixels as the file of
// OfficeOpenXML-WordprocessingMLArtBorders.zip of ECMA-376 with the same
// name. The module stores each picture once, with a palette, so the bytes
// of a file differ from those of ECMA-376. NOTICE holds the source, the
// hashes and the copyright notice of Ecma.
//
// Each call returns the same value, so a format can keep the pictures that
// it read from it.
func FS() fs.FS {
	return load()
}

// load reads files.tsv once.
var load = sync.OnceValue(func() *artFS {
	a := &artFS{stored: map[string]string{}}
	b, err := files.ReadFile("files.tsv")
	if err != nil {
		panic("artborders: " + err.Error())
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Scan()
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 2 {
			continue
		}
		a.stored[f[0]] = "png/" + f[1]
		a.names = append(a.names, f[0])
	}
	a.names = append(a.names, "NOTICE")
	a.stored["NOTICE"] = "NOTICE"
	slices.Sort(a.names)
	return a
})

// artFS is the file system of FS. It maps each name to the file that holds
// its picture.
type artFS struct {
	// stored maps a name of the root to its path in files.
	stored map[string]string
	// names are the names of the root, in order.
	names []string
}

// The interfaces that artFS implements.
var (
	_ fs.ReadDirFS  = (*artFS)(nil)
	_ fs.ReadFileFS = (*artFS)(nil)
	_ fs.StatFS     = (*artFS)(nil)
)

// Open satisfies the fs.FS interface.
func (a *artFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return &rootDir{a: a}, nil
	}
	p, ok := a.stored[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	f, err := files.Open(p)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &file{File: f, name: name}, nil
}

// ReadFile satisfies the fs.ReadFileFS interface.
func (a *artFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrInvalid}
	}
	p, ok := a.stored[name]
	if !ok {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	b, err := files.ReadFile(p)
	if err != nil {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: err}
	}
	return b, nil
}

// Stat satisfies the fs.StatFS interface.
func (a *artFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return rootInfo{}, nil
	}
	p, ok := a.stored[name]
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	fi, err := fs.Stat(files, p)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return fileInfo{FileInfo: fi, name: name}, nil
}

// ReadDir satisfies the fs.ReadDirFS interface. Only the root is a
// folder.
func (a *artFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if name != "." {
		if _, ok := a.stored[name]; ok {
			return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return a.entries(0, len(a.names))
}

// entries returns the entries of the root from the name i to the name j.
func (a *artFS) entries(i, j int) ([]fs.DirEntry, error) {
	out := make([]fs.DirEntry, 0, j-i)
	for _, n := range a.names[i:j] {
		fi, err := a.Stat(n)
		if err != nil {
			return nil, err
		}
		out = append(out, fs.FileInfoToDirEntry(fi))
	}
	return out, nil
}

// file is a file of artFS: a file of files under its name in the root.
type file struct {
	fs.File
	name string
}

// Stat satisfies the fs.File interface.
func (f *file) Stat() (fs.FileInfo, error) {
	fi, err := f.File.Stat()
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: f.name, Err: err}
	}
	return fileInfo{FileInfo: fi, name: f.name}, nil
}

// Read satisfies the fs.File interface.
func (f *file) Read(b []byte) (int, error) {
	n, err := f.File.Read(b)
	if errors.Is(err, io.EOF) {
		return n, io.EOF
	}
	if err != nil {
		return n, &fs.PathError{Op: "read", Path: f.name, Err: err}
	}
	return n, nil
}

// fileInfo is the fs.FileInfo of a file of files under its name in the
// root.
type fileInfo struct {
	fs.FileInfo
	name string
}

// Name satisfies the fs.FileInfo interface.
func (fi fileInfo) Name() string { return fi.name }

// rootDir is the root of artFS, as a file.
type rootDir struct {
	a *artFS
	// next is the index of the next name that ReadDir returns.
	next int
}

// The interfaces that rootDir implements.
var _ fs.ReadDirFile = (*rootDir)(nil)

func (d *rootDir) Stat() (fs.FileInfo, error) { return rootInfo{}, nil }

func (d *rootDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: errors.New("is a directory")}
}

func (d *rootDir) Close() error { return nil }

// ReadDir satisfies the fs.ReadDirFile interface.
func (d *rootDir) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := len(d.a.names) - d.next
	if n > 0 && rest == 0 {
		return nil, io.EOF
	}
	if n <= 0 || n > rest {
		n = rest
	}
	out, err := d.a.entries(d.next, d.next+n)
	if err != nil {
		return nil, err
	}
	d.next += n
	return out, nil
}

// rootInfo is the fs.FileInfo of the root of artFS.
type rootInfo struct{}

func (rootInfo) Name() string       { return "." }
func (rootInfo) Size() int64        { return 0 }
func (rootInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (rootInfo) ModTime() time.Time { return time.Time{} }
func (rootInfo) IsDir() bool        { return true }
func (rootInfo) Sys() any           { return nil }
