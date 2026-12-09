package review

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pdfjsCache returns the cache of the review, which IVY_REVIEW_CACHE
// names, by default test/review/cache. If its folder pdfjs has no
// pdfjs-dist, the test is skipped.
func pdfjsCache(t *testing.T) string {
	t.Helper()
	cache := os.Getenv("IVY_REVIEW_CACHE")
	if cache == "" {
		cache = "cache"
	}
	dir := pdfjsFolder("", cache)
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "pdfjs-dist")); err != nil {
		t.Skipf("no pdf.js in %s: README.md of test/cmd/review says how to install it, or set IVY_REVIEW_CACHE", dir)
	}
	return cache
}

// TestPDFJS draws a PDF file of nested clips with pdf.js in Chrome and with
// MuPDF, at two resolutions. The image of pdf.js must have the size of the
// page of MuPDF and look as it does. pdf.js is in the folder pdfjs of the
// cache of the review. Without it, the test is skipped.
func TestPDFJS(t *testing.T) {
	cache := pdfjsCache(t)
	for _, name := range []string{chromeProgram, "mutool", "fc-list"} {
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
		env.closeChrome()
		env.pdfjs.close()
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

// TestPDFJSTransfer draws a page with a transfer function that inverts
// each component (/TR of D96) with pdf.js in Chrome. The red fill of the
// page must become cyan, as in a browser. Under node, pdf.js drew it red.
func TestPDFJSTransfer(t *testing.T) {
	cache := pdfjsCache(t)
	if _, err := exec.LookPath(chromeProgram); err != nil {
		t.Fatalf("oracle %s is not installed: %v", chromeProgram, err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(t.TempDir(), "transfer.pdf")
	if err := os.WriteFile(in, transferPDF(), 0o644); err != nil {
		t.Fatal(err)
	}
	env, _, err := toolEnv(t.Context(), RenderOptions{Repo: repo, Cache: cache, DPI: 72}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer env.closeChrome()
	defer env.pdfjs.close()
	if env.pdfjs == nil {
		t.Fatal("expected pdf.js")
	}
	j := &refJob{refEnv: env, kind: "pdf", tmp: t.TempDir()}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	out := filepath.Join(t.TempDir(), "pdfjs.png")
	if err := env.pdfjs.draw(ctx, j, in, 1, out); err != nil {
		t.Fatal(err)
	}
	img, err := readImage(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(100, 100) {
		t.Fatalf("expected a page of 100x100 pixels, got: %v", got)
	}
	r, g, b, _ := img.At(50, 50).RGBA()
	if r>>8 > 30 || g>>8 < 225 || b>>8 < 225 {
		t.Errorf("expected cyan, the inverse of red, got: %d,%d,%d", r>>8, g>>8, b>>8)
	}
	if !env.pdfjs.used.Load() {
		t.Error("expected pdf.js to be used")
	}
}

// transferPDF returns a PDF file of one page of 100 by 100 points, filled
// red with a graphics state whose transfer function inverts each
// component.
func transferPDF() []byte {
	content := "/G0 gs 1 0 0 rg 0 0 100 100 re f"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /ExtGState << /G0 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /ExtGState /TR << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >> >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// TestFindPDFJS checks that a folder without pdf.js gives an error that
// names what is missing, and that the renderer of pdf.js is a renderer of
// the PDF file, not a conversion (D81).
func TestFindPDFJS(t *testing.T) {
	dir := t.TempDir()
	if _, err := findPDFJS(dir); err == nil || !strings.Contains(err.Error(), "pdfjs-dist") {
		t.Errorf("expected an error that names pdfjs-dist, got: %v", err)
	}
	pkg := filepath.Join(dir, "node_modules", "pdfjs-dist")
	if err := os.MkdirAll(filepath.Join(pkg, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"version": "4.10.38"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := findPDFJS(dir); err == nil || !strings.Contains(err.Error(), "pdf.mjs") {
		t.Errorf("expected an error that names pdf.mjs, got: %v", err)
	}
	for _, name := range []string{"pdf.mjs", "pdf.worker.mjs"} {
		if err := os.WriteFile(filepath.Join(pkg, "build", name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tool, err := findPDFJS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if tool.version != "4.10.38" {
		t.Errorf("expected the version 4.10.38, got: %s", tool.version)
	}
	r := tool.renderer()
	if !slices.Equal(r.tools, []string{chromeProgram}) {
		t.Errorf("expected pdf.js to run in %s, got the programs %q", chromeProgram, r.tools)
	}
	// the renderers of one PDF file are one conversion
	names := []string{"pdf/mupdf", "pdf/chrome", "pdf/" + r.id}
	if got := confidence(names, []int{0, 1, 2}, 1, DefaultThresholds); got != ConfidenceMedium {
		t.Errorf("expected a medium confidence for three renderers of one PDF file, got: %s", got)
	}
}

// TestPDFJSServer checks that the server of pdf.js serves the page, the
// files of pdfjs-dist and a PDF file that it adds, and nothing out of
// them.
func TestPDFJSServer(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "node_modules", "pdfjs-dist")
	if err := os.MkdirAll(filepath.Join(pkg, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"package.json": `{"version": "4.10.38"}`, "build/pdf.mjs": "export {};", "build/pdf.worker.mjs": ""}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(pkg, filepath.FromSlash(name)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(dir, "secret.pdf")
	if err := os.WriteFile(secret, []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	tool, err := findPDFJS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := tool.start(); err != nil {
		t.Fatal(err)
	}
	defer tool.close()
	u, remove := tool.add(secret)
	get := func(u string) (int, string, string) {
		t.Helper()
		res, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, res.Header.Get("Content-Type"), string(body)
	}
	tests := []struct {
		url, typ, body string
		status         int
	}{
		{tool.url + "/", "text/html; charset=utf-8", string(pdfjsPage), http.StatusOK},
		{tool.url + "/pdfjs/build/pdf.mjs", "text/javascript; charset=utf-8", "export {};", http.StatusOK},
		{u, "application/pdf", "%PDF-1.4", http.StatusOK},
		{tool.url + "/pdfjs/../secret.pdf", "", "", http.StatusNotFound},
		{tool.url + "/pdfjs/build", "", "", http.StatusNotFound},
		{tool.url + "/doc/0000.pdf", "", "", http.StatusNotFound},
	}
	for _, test := range tests {
		status, typ, body := get(test.url)
		if status != test.status {
			t.Errorf("%s: expected the status %d, got: %d", test.url, test.status, status)
			continue
		}
		if test.status == http.StatusOK && (typ != test.typ || body != test.body) {
			t.Errorf("%s: expected %q of the type %s, got: %q of the type %s", test.url, test.body, test.typ, body, typ)
		}
	}
	remove()
	if status, _, _ := get(u); status != http.StatusNotFound {
		t.Errorf("expected no PDF file after remove, got the status %d", status)
	}
}
