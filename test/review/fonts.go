package review

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// userFontDirs are the folders of the fonts of a person, relative to the
// home folder, that fontconfig and okage read on Linux.
var userFontDirs = []string{".fonts", filepath.Join(".local", "share", "fonts")}

// DefaultFontDirs returns the folders of the fonts of the person who runs
// the command, which exist: ~/.fonts and ~/.local/share/fonts of the home
// folder of the account. It takes the home folder from the account, not
// from HOME, because the review can run with another HOME, such as in a
// sandbox. The references and ivy then see the fonts that the person sees
// in a session of their own.
func DefaultFontDirs() []string {
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		return nil
	}
	var dirs []string
	for _, d := range userFontDirs {
		p := filepath.Join(u.HomeDir, d)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			dirs = append(dirs, p)
		}
	}
	return dirs
}

// fontFS is the fs.FS of the fonts that the review gives ivy as
// ivy.Config.Fonts: the font files of the repository at its root, and each
// font folder of -font-dirs in a folder of its own, "dir-1" and on. One
// value serves the whole run, so that the documents share the database of
// its fonts.
type fontFS struct {
	repo fs.FS
	dirs []fs.FS
}

// The interfaces that fontFS implements.
var _ fs.ReadDirFS = (*fontFS)(nil)

// newFontFS returns the fonts of the folder repo, the fonts of the
// repository, and of the folders dirs.
func newFontFS(repo string, dirs []string) *fontFS {
	f := &fontFS{repo: os.DirFS(repo)}
	for _, d := range dirs {
		f.dirs = append(f.dirs, os.DirFS(d))
	}
	return f
}

// split returns the file system and the name in it of name. ok is false
// for the root.
func (f *fontFS) split(name string) (fs.FS, string, bool) {
	first, rest, _ := strings.Cut(name, "/")
	if n, found := strings.CutPrefix(first, "dir-"); found {
		for i := range f.dirs {
			if n == fmt.Sprint(i+1) {
				if rest == "" {
					rest = "."
				}
				return f.dirs[i], rest, true
			}
		}
	}
	return f.repo, name, name != "."
}

// Open satisfies the fs.FS interface.
func (f *fontFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return &rootDir{f: f}, nil
	}
	fsys, rest, _ := f.split(name)
	file, err := fsys.Open(rest)
	if err != nil {
		return nil, fmt.Errorf("opening the font file %s: %w", name, err)
	}
	return file, nil
}

// ReadDir satisfies the fs.ReadDirFS interface. The root holds the files of
// the repository, and a folder for each font folder.
func (f *fontFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if name != "." {
		fsys, rest, _ := f.split(name)
		entries, err := fs.ReadDir(fsys, rest)
		if err != nil {
			return nil, fmt.Errorf("reading the font folder %s: %w", name, err)
		}
		return entries, nil
	}
	entries, err := fs.ReadDir(f.repo, ".")
	if err != nil {
		return nil, fmt.Errorf("reading the fonts of the repository: %w", err)
	}
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), "dir-") })
	for i := range f.dirs {
		entries = append(entries, fs.FileInfoToDirEntry(dirInfo(fmt.Sprintf("dir-%d", i+1))))
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

// rootDir is the root folder of a fontFS, as a file.
type rootDir struct {
	f    *fontFS
	read bool
}

func (d *rootDir) Stat() (fs.FileInfo, error) { return dirInfo("."), nil }

func (d *rootDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: errors.New("is a directory")}
}

func (d *rootDir) Close() error { return nil }

// ReadDir satisfies the fs.ReadDirFile interface.
func (d *rootDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if d.read {
		if n > 0 {
			return nil, io.EOF
		}
		return nil, nil
	}
	d.read = true
	return d.f.ReadDir(".")
}

// dirInfo is the fs.FileInfo of a folder of a fontFS that is not on the
// disk.
type dirInfo string

func (d dirInfo) Name() string       { return path.Base(string(d)) }
func (d dirInfo) Size() int64        { return 0 }
func (d dirInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (d dirInfo) ModTime() time.Time { return time.Time{} }
func (d dirInfo) IsDir() bool        { return true }
func (d dirInfo) Sys() any           { return nil }

// fontsConf returns the configuration of fontconfig of the references. It
// adds the folder fonts, the fonts of ivy, and the folders dirs to the
// configuration of the system, and keeps the cache of fontconfig in the
// folder cachedir.
func fontsConf(fonts string, dirs []string, cachedir string) string {
	var b strings.Builder
	for _, d := range dirs {
		// the escapes of HTML are those of the text of XML
		b.WriteString("\n  <dir>" + html.EscapeString(d) + "</dir>")
	}
	return `<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig>
  <include ignore_missing="yes">/etc/fonts/fonts.conf</include>
  <dir>` + fonts + `</dir>` + b.String() + `
  <!-- ivy draws the generic families with Liberation (D28), so the
       references do too. fontconfig prefers other fonts by default. -->
  <alias binding="strong"><family>serif</family><prefer><family>Liberation Serif</family></prefer></alias>
  <alias binding="strong"><family>sans-serif</family><prefer><family>Liberation Sans</family></prefer></alias>
  <alias binding="strong"><family>monospace</family><prefer><family>Liberation Mono</family></prefer></alias>
  <cachedir>` + cachedir + `</cachedir>
</fontconfig>
`
}

// fontsKeys returns the part of the names of the conversions in the cache
// that the fonts give. It is a short hash of the configuration of
// fontconfig, with a digest of the font files of each folder in place of
// its path, so that the worktrees of the repository share the cache. fonts
// is the folder of the fonts of ivy in the repository repo, and dirs are
// the other font folders.
//
// It also returns the parts that the names held before, from the paths of
// the folders: for the folder fonts, and for the folder of the fonts of the
// main worktree of repo, when its font files are the same. The cache then
// keeps the conversions of the earlier runs.
func fontsKeys(ctx context.Context, repo, fonts string, dirs []string) (string, []string, error) {
	short := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:4])
	}
	digest, err := fontsDigest(fonts)
	if err != nil {
		return "", nil, err
	}
	digests := make([]string, len(dirs))
	for i, d := range dirs {
		if digests[i], err = fontsDigest(d); err != nil {
			return "", nil, err
		}
	}
	key := short(fontsConf(digest, digests, ""))
	old := []string{short(fontsConf(fonts, dirs, ""))}
	if main := mainWorktree(ctx, repo); main != "" {
		mf := filepath.Join(main, "fonts")
		if d, err := fontsDigest(mf); err == nil && d == digest && mf != fonts {
			old = append(old, short(fontsConf(mf, dirs, "")))
		}
	}
	return key, old, nil
}

// fontExts are the extensions of the font files that fontsDigest reads.
var fontExts = []string{".ttf", ".otf", ".ttc", ".otc", ".pfa", ".pfb", ".afm", ".pcf", ".bdf", ".gz", ".woff", ".woff2"}

// fontsDigest returns the sha256 of the font files in the folder dir and
// its folders: the path of each file in dir, its size and its bytes. The
// other files, such as the Go files of the folder of the fonts of ivy, do
// not count.
func fontsDigest(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !slices.Contains(fontExts, strings.ToLower(filepath.Ext(p))) {
			return nil
		}
		return hashFontFile(h, dir, p)
	})
	if err != nil {
		return "", fmt.Errorf("reading the font folder %s: %w", dir, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// hashFontFile writes the path of the font file p in the folder dir, its
// size and its bytes to h. It skips a file that is not a regular file.
func hashFontFile(h io.Writer, dir, p string) error {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return fmt.Errorf("finding the font file %s: %w", p, err)
	}
	f, err := os.Open(p)
	if err != nil {
		return fmt.Errorf("opening the font file: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("reading the font file: %w", err)
	}
	if !st.Mode().IsRegular() {
		return nil
	}
	if _, err := fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), st.Size()); err != nil {
		return fmt.Errorf("hashing the font file %s: %w", p, err)
	}
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("reading the font file %s: %w", p, err)
	}
	return nil
}

// mainWorktree returns the root of the main worktree of the git repository
// of the folder repo, or an empty string when git does not give it.
func mainWorktree(ctx context.Context, repo string) string {
	out, err := exec.CommandContext(ctx, "git", "-C", repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	dir := strings.TrimSpace(string(out))
	if filepath.Base(dir) != ".git" {
		return ""
	}
	return filepath.Dir(dir)
}
