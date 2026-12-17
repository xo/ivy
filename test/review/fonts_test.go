package review

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// TestFontsConfOld makes sure that fontsConf gives the configuration that
// the review hashed before the hash of the font files, so that the old
// names of the cache stay in use. The review then hashed this
// configuration with the folder of the fontconfig cache removed.
func TestFontsConfOld(t *testing.T) {
	sum := sha256.Sum256([]byte(fontsConf("/repo/fonts", []string{"/home/u/.fonts"}, "")))
	if got, want := hex.EncodeToString(sum[:4]), "80064f3f"; got != want {
		t.Errorf("expected the old hash %s, got: %s", want, got)
	}
}

// TestFontsKeys makes sure that the key of the fonts comes from the font
// files and not from the paths of their folders.
func TestFontsKeys(t *testing.T) {
	write := func(dir, name, data string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, b, user := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		write(dir, "x.ttf", "one")
		write(dir, "noto/y.otf", "two")
	}
	write(a, "doc.go", "package fonts")
	write(user, "z.TTF", "three")
	ctx := t.Context()
	keyA, oldA, err := fontsKeys(ctx, a, a, []string{user})
	if err != nil {
		t.Fatal(err)
	}
	keyB, oldB, err := fontsKeys(ctx, b, b, []string{user})
	if err != nil {
		t.Fatal(err)
	}
	if keyA != keyB {
		t.Errorf("expected the same key for the same font files, got: %s and %s", keyA, keyB)
	}
	if len(oldA) == 0 || len(oldB) == 0 || oldA[0] == oldB[0] {
		t.Errorf("expected an old key from each path, got: %v and %v", oldA, oldB)
	}
	write(b, "noto/y.otf", "TWO")
	keyC, _, err := fontsKeys(ctx, b, b, []string{user})
	if err != nil {
		t.Fatal(err)
	}
	if keyC == keyA {
		t.Errorf("expected another key after a font file changed, got: %s", keyC)
	}
	write(user, "z.TTF", "four")
	keyD, _, err := fontsKeys(ctx, a, a, []string{user})
	if err != nil {
		t.Fatal(err)
	}
	if keyD == keyA {
		t.Errorf("expected another key after a font file of a font folder changed, got: %s", keyD)
	}
}

// TestAdoptOld makes sure that a folder of the cache with an old name stays
// in use under the new name.
func TestAdoptOld(t *testing.T) {
	refs := t.TempDir()
	old := filepath.Join(refs, "calibre-k-old1")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "done"), []byte("out.pdf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(refs, "calibre-k-new")
	if err := adoptOld(dir, []string{"calibre-k-none", "calibre-k-old1"}); err != nil {
		t.Fatal(err)
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil || string(done) != "out.pdf\n" {
		t.Errorf("expected the mark of the old folder, got: %q, %v", done, err)
	}
	// a folder that exists stays as it is
	other := filepath.Join(refs, "soffice-k-new")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := adoptOld(other, []string{"calibre-k-old1"}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(other); err != nil || !st.IsDir() {
		t.Errorf("expected the folder to stay, got: %v, %v", st, err)
	}
	// no old folder leaves the name free
	none := filepath.Join(refs, "mupdf-k-new")
	if err := adoptOld(none, []string{"mupdf-k-old1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(none); !os.IsNotExist(err) {
		t.Errorf("expected no folder, got: %v", err)
	}
}
