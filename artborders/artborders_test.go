package artborders

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy/artborders/internal/ecma"
)

// parts are the parts of an art border.
var parts = [...]string{"topLeft", "top", "topRight", "left", "right", "bottomLeft", "bottom", "bottomRight"}

// row is a file of the module: a row of files.tsv with its row of
// sums.tsv.
type row struct {
	name, file, sha256, pixels string
}

// rows returns the rows of files.tsv, with their sums from sums.tsv.
func rows(t *testing.T) []row {
	t.Helper()
	b, err := files.ReadFile("files.tsv")
	if err != nil {
		t.Fatal(err)
	}
	sums, err := os.ReadFile("sums.tsv")
	if err != nil {
		t.Fatal(err)
	}
	read := func(b []byte, n int) [][]string {
		var out [][]string
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Scan()
		for sc.Scan() {
			f := strings.Split(sc.Text(), "\t")
			if len(f) != n {
				t.Fatalf("the row %q has %d fields, want %d", sc.Text(), len(f), n)
			}
			out = append(out, f)
		}
		return out
	}
	fl, sl := read(b, 2), read(sums, 3)
	if len(fl) != len(sl) {
		t.Fatalf("files.tsv has %d rows, and sums.tsv %d", len(fl), len(sl))
	}
	out := make([]row, 0, len(fl))
	for i, f := range fl {
		if sl[i][0] != f[0] {
			t.Fatalf("row %d of files.tsv is %s, and of sums.tsv %s", i+1, f[0], sl[i][0])
		}
		out = append(out, row{f[0], f[1], sl[i][1], sl[i][2]})
	}
	return out
}

// TestFS tests that FS is a valid file system, with NOTICE and 8 pictures
// for each of 165 borders.
func TestFS(t *testing.T) {
	fsys := FS()
	if fsys != FS() {
		t.Error("FS returns another value on each call")
	}
	if err := fstest.TestFS(fsys, "NOTICE", "apples_topLeft.png", "palmsColor_top.png", "waveline_left.png"); err != nil {
		t.Fatal(err)
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	borders := map[string]int{}
	for _, e := range entries {
		if e.Name() == "NOTICE" {
			continue
		}
		border, part, ok := strings.Cut(strings.TrimSuffix(e.Name(), ".png"), "_")
		if !ok {
			t.Errorf("the file %s is not a picture of a border", e.Name())
		}
		borders[border]++
		found := false
		for _, p := range parts {
			found = found || p == part
		}
		if !found {
			t.Errorf("the file %s has the part %q", e.Name(), part)
		}
	}
	if len(borders) != 165 || len(entries) != 1321 {
		t.Errorf("FS holds %d borders in %d files, want 165 in 1321", len(borders), len(entries))
	}
	for b, n := range borders {
		if n != 8 {
			t.Errorf("the border %s has %d pictures, want 8", b, n)
		}
	}
	notice, err := fs.ReadFile(fsys, "NOTICE")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{ecma.PartSHA256, ecma.ArtSHA256, "COPYRIGHT NOTICE\n© Ecma International"} {
		if !bytes.Contains(notice, []byte(s)) {
			t.Errorf("NOTICE does not hold %q", s)
		}
	}
}

// TestPixels tests that each picture of FS draws the pixels of the file of
// ECMA-376 that sums.tsv gives.
func TestPixels(t *testing.T) {
	fsys := FS()
	rs := rows(t)
	if len(rs) != 1320 {
		t.Fatalf("files.tsv has %d rows, want 1320", len(rs))
	}
	stored := map[string]bool{}
	for _, r := range rs {
		b, err := fs.ReadFile(fsys, r.name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ecma.PixelSum(b)
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		if got != r.pixels {
			t.Errorf("%s: the pixels have the sum %s, want %s", r.name, got, r.pixels)
		}
		stored[r.file] = true
	}
	// each file of the folder png holds a picture
	entries, err := files.ReadDir("png")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !stored[e.Name()] {
			t.Errorf("png/%s holds no picture of files.tsv", e.Name())
		}
	}
}

// TestECMA compares the pictures of FS with the files of the ZIP of
// ECMA-376 at the path of the environment variable IVY_ECMA376: the ZIP of
// Part 1, or the ZIP of the art borders. It skips without it.
func TestECMA(t *testing.T) {
	name := os.Getenv("IVY_ECMA376")
	if name == "" {
		t.Skip("IVY_ECMA376 does not give the ZIP of ECMA-376 Part 1")
	}
	orig, _, err := ecma.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	rs := rows(t)
	if len(orig) != len(rs) {
		t.Errorf("the ZIP holds %d files, and files.tsv %d", len(orig), len(rs))
	}
	fsys := FS()
	for _, r := range rs {
		b, ok := orig[r.name]
		if !ok {
			t.Errorf("the ZIP does not hold %s", r.name)
			continue
		}
		if s := ecma.Sum(b); s != r.sha256 {
			t.Errorf("%s: the file of the ZIP has the SHA-256 %s, want %s", r.name, s, r.sha256)
		}
		want, err := ecma.PixelSum(b)
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		mine, err := fs.ReadFile(fsys, r.name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ecma.PixelSum(mine)
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		if got != want || want != r.pixels {
			t.Errorf("%s: the pixels have the sum %s, the ZIP %s and sums.tsv %s", r.name, got, want, r.pixels)
		}
	}
}
