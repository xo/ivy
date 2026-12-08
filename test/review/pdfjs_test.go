package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPDFJS draws a PDF file of nested clips with pdf.js and with MuPDF, at
// two resolutions. The image of pdf.js must have the size of the
// page of MuPDF and look as it does. pdf.js is in the folder pdfjs of the
// cache of the review, which IVY_REVIEW_CACHE names, by default
// test/review/cache. Without it, the test is skipped.
func TestPDFJS(t *testing.T) {
	cache := os.Getenv("IVY_REVIEW_CACHE")
	if cache == "" {
		cache = "cache"
	}
	dir := pdfjsFolder("", cache)
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "pdfjs-dist")); err != nil {
		t.Skipf("no pdf.js in %s: README.md of test/cmd/review says how to install it, or set IVY_REVIEW_CACHE", dir)
	}
	for _, name := range []string{"node", "mutool", "fc-list"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("oracle %s is not installed: %v", name, err)
		}
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(repo, "internal", "hayro", "interpret", "testdata", "clip_path_nested.pdf")
	for _, dpi := range []int{96, 150} {
		env, notes, err := toolEnv(t.Context(), RenderOptions{Repo: repo, Cache: cache, DPI: dpi}, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if env.pdfjs == nil {
			t.Fatalf("expected pdf.js, got the notes: %q", notes)
		}
		j := &refJob{refEnv: env, kind: "pdf", tmp: t.TempDir()}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		out := t.TempDir()
		pdfjs, mupdf := filepath.Join(out, "pdfjs.png"), filepath.Join(out, "mupdf.png")
		if err := env.pdfjs.renderer().render(ctx, j, in, 1, pdfjs); err != nil {
			t.Fatalf("%d dpi: %v", dpi, err)
		}
		if err := mutoolDraw(ctx, j, nil, in, 1, mupdf); err != nil {
			t.Fatalf("%d dpi: %v", dpi, err)
		}
		cancel()
		a, err := readImage(pdfjs)
		if err != nil {
			t.Fatal(err)
		}
		b, err := readImage(mupdf)
		if err != nil {
			t.Fatal(err)
		}
		if sizeDiffers(a.Bounds().Size(), b.Bounds().Size()) {
			t.Errorf("%d dpi: expected the size of MuPDF %v, got: %v", dpi, b.Bounds().Size(), a.Bounds().Size())
		}
		m, _ := Compare(a, b, false)
		if m.Blurred > 3 {
			t.Errorf("%d dpi: expected pdf.js to look as MuPDF, got a blurred difference of %.2f", dpi, m.Blurred)
		}
	}
}

// TestFindPDFJS checks that a folder without pdf.js gives an error that
// names what is missing, and that the renderer of pdf.js is a renderer of
// the PDF file, not a conversion (D81).
func TestFindPDFJS(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatalf("oracle node is not installed: %v", err)
	}
	dir := t.TempDir()
	if _, err := findPDFJS(dir, t.TempDir()); err == nil || !strings.Contains(err.Error(), "pdfjs-dist") {
		t.Errorf("expected an error that names pdfjs-dist, got: %v", err)
	}
	pkg := filepath.Join(dir, "node_modules", "pdfjs-dist")
	if err := os.MkdirAll(filepath.Join(pkg, "legacy", "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"package.json": `{"version": "4.10.38"}`, "legacy/build/pdf.mjs": ""} {
		if err := os.WriteFile(filepath.Join(pkg, filepath.FromSlash(name)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := findPDFJS(dir, t.TempDir()); err == nil || !strings.Contains(err.Error(), "canvas") {
		t.Errorf("expected an error that names @napi-rs/canvas, got: %v", err)
	}
	canvas := filepath.Join(dir, "node_modules", "@napi-rs", "canvas")
	if err := os.MkdirAll(canvas, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(canvas, "package.json"), []byte(`{"version": "0.1.69"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	tool, err := findPDFJS(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	if tool.version != "4.10.38" || tool.canvas != "0.1.69" {
		t.Errorf("expected the versions 4.10.38 and 0.1.69, got: %s and %s", tool.version, tool.canvas)
	}
	if _, err := os.Stat(filepath.Join(home, "pdfjs.mjs")); err != nil {
		t.Errorf("expected pdfjs.mjs in the folder of the run: %v", err)
	}
	// the renderers of one PDF file are one conversion
	names := []string{"pdf/mupdf", "pdf/chrome", "pdf/" + tool.renderer().id}
	if got := confidence(names, []int{0, 1, 2}, 1, DefaultThresholds); got != ConfidenceMedium {
		t.Errorf("expected a medium confidence for three renderers of one PDF file, got: %s", got)
	}
}
