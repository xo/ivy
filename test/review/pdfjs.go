package review

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
)

// pdf.js draws a page of a PDF file as Firefox does (D78). node runs the
// script pdfjs.mjs with pdfjs-dist and the canvas of @napi-rs/canvas, from
// a folder node_modules that the review finds in the folder of -pdfjs.

// pdfjsScript is pdfjs.mjs, which draws one page of a PDF file with pdf.js.
// findPDFJS writes it into the folder of the run.
//
//go:embed pdfjs.mjs
var pdfjsScript []byte

// pdfjsID is the id of the renderer of pdf.js.
const pdfjsID = "pdfjs"

// pdfjsTool is pdf.js as the review found it.
type pdfjsTool struct {
	// modules is the folder node_modules that holds pdfjs-dist and
	// @napi-rs/canvas, and script the path of pdfjs.mjs.
	modules, script string
	// version is the version of pdfjs-dist, and canvas the version of
	// @napi-rs/canvas.
	version, canvas string
}

// packageVersion returns the version of the package of node in the folder
// dir, from its package.json.
func packageVersion(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", fmt.Errorf("reading the package %s: %w", filepath.Base(dir), err)
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return "", fmt.Errorf("reading the package %s: %w", filepath.Base(dir), err)
	}
	if p.Version == "" {
		return "", fmt.Errorf("the package %s has no version", filepath.Base(dir))
	}
	return p.Version, nil
}

// findPDFJS finds node on the PATH, and pdfjs-dist and @napi-rs/canvas in
// the folder node_modules of dir. It writes pdfjs.mjs into the folder home
// of the run. It returns an error that says what is missing.
func findPDFJS(dir, home string) (*pdfjsTool, error) {
	if _, err := exec.LookPath("node"); err != nil {
		return nil, fmt.Errorf("the program node is not installed: %w", err)
	}
	modules, err := filepath.Abs(filepath.Join(dir, "node_modules"))
	if err != nil {
		return nil, fmt.Errorf("finding the folder of pdf.js: %w", err)
	}
	t := &pdfjsTool{modules: modules, script: filepath.Join(home, "pdfjs.mjs")}
	if t.version, err = packageVersion(filepath.Join(modules, "pdfjs-dist")); err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(modules, "pdfjs-dist", "legacy", "build", "pdf.mjs")); err != nil {
		return nil, fmt.Errorf("finding the build of pdfjs-dist for node: %w", err)
	}
	if t.canvas, err = packageVersion(filepath.Join(modules, "@napi-rs", "canvas")); err != nil {
		return nil, err
	}
	if err := os.WriteFile(t.script, pdfjsScript, 0o644); err != nil {
		return nil, fmt.Errorf("writing pdfjs.mjs: %w", err)
	}
	return t, nil
}

// renderer returns the page renderer of pdf.js. Its tag holds the
// versions of the two packages and a hash of the script, so that the cache
// draws the pages again when one of them changes. The key of node comes
// from its program, as for the other programs.
func (t *pdfjsTool) renderer() pageRenderer {
	sum := sha256.Sum256(fmt.Appendf(slices.Clone(pdfjsScript), "\x00%s\x00%s", t.version, t.canvas))
	return pageRenderer{
		id: pdfjsID, name: "pdf.js", tag: "v" + hex.EncodeToString(sum[:4]), tools: []string{"node"},
		render: func(ctx context.Context, j *refJob, in string, n int, out string) error {
			args := []string{t.script, t.modules, in, strconv.Itoa(n), out, strconv.Itoa(j.dpi)}
			if j.password != "" {
				args = append(args, j.password)
			}
			_, err := runTool(ctx, j.env, "", "node", args...)
			return err
		},
	}
}

// pdfjsFolder returns the folder of -pdfjs, or the folder pdfjs of the
// cache when dir is empty.
func pdfjsFolder(dir, cache string) string {
	if dir != "" {
		return dir
	}
	return filepath.Join(cache, "pdfjs")
}
