package review

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExternalImages(t *testing.T) {
	cache := t.TempDir()
	e := Entry{Name: "pptx/a.pptx", Kind: "pptx"}
	x := externals[0]
	if x.id != "msoffice" || x.images == "" {
		t.Fatalf("expected the reference of Microsoft Office with images, got: %+v", x)
	}
	base := x.imageBase(cache, e)
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, w := range []int{20, 30} {
		if err := writePNG(pagePNG(base, n+1), page(w, 40, 0)); err != nil {
			t.Fatal(err)
		}
	}
	env := &refEnv{cache: cache, dpi: 96}
	j := &refJob{refEnv: env, kind: "pptx", hash: strings.Repeat("ab", 32), tmp: t.TempDir()}
	// the images without the PDF file
	g, err := j.prepareExternal(t.Context(), x, e)
	if err != nil || g == nil {
		t.Fatalf("expected the reference, got: %+v %v", g, err)
	}
	if g.pages != 2 || !g.noFile || len(g.renderers) != 1 || g.renderers[0].id != imageRendererID {
		t.Fatalf("expected 2 pages of the images alone, got: %d %+v", g.pages, g.renderers)
	}
	if g.images == nil || g.images.Pages != 2 || g.images.File != "msoffice-png/pptx/a.pptx.p<N>.png" {
		t.Errorf("expected the images in the report, got: %+v", g.images)
	}
	png, err := g.job.renderPage(t.Context(), g.prep, g.renderers[0], false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img, err := readImage(png)
	if err != nil || img.Bounds().Dx() != 30 {
		t.Errorf("expected the image of page 2, got: %v %v", img, err)
	}
	if _, err := g.job.renderPage(t.Context(), g.prep, g.renderers[0], false, 3); err == nil {
		t.Error("expected no page 3")
	}
	// the images stop at the first page without an image
	if err := writePNG(pagePNG(base, 4), page(20, 40, 0)); err != nil {
		t.Fatal(err)
	}
	if g, err := j.prepareExternal(t.Context(), x, e); err != nil || g == nil || g.pages != 2 {
		t.Fatalf("expected 2 pages, got: %+v %v", g, err)
	} else if _, err := g.job.renderPage(t.Context(), g.prep, g.renderers[0], false, 4); err == nil {
		t.Error("expected no page 4")
	}
	// new images draw the page again
	if err := writePNG(pagePNG(base, 2), page(50, 40, 0)); err != nil {
		t.Fatal(err)
	}
	if g, err = j.prepareExternal(t.Context(), x, e); err != nil || g == nil {
		t.Fatalf("expected the reference, got: %+v %v", g, err)
	}
	png, err = g.job.renderPage(t.Context(), g.prep, g.renderers[0], false, 2)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := readImage(png); err != nil || img.Bounds().Dx() != 50 {
		t.Errorf("expected the new image of page 2, got: %v %v", img, err)
	}
	// another resolution
	env.dpi = 72
	if g, err := j.prepareExternal(t.Context(), x, e); err == nil || g == nil || g.images == nil || g.images.Error == "" {
		t.Errorf("expected an error at 72 dpi, got: %+v %v", g, err)
	}
	env.dpi = 96
	// Word has no images
	if g, err := j.prepareExternal(t.Context(), x, Entry{Name: "pptx/a.pptx", Kind: "docx"}); g != nil || err != nil {
		t.Errorf("expected no reference of a docx file, got: %+v %v", g, err)
	}
	// no image of page 1: no reference
	if g, err := j.prepareExternal(t.Context(), x, Entry{Name: "pptx/b.pptx", Kind: "pptx"}); g != nil || err != nil {
		t.Errorf("expected no reference, got: %+v %v", g, err)
	}
}

func TestPickRenderersImages(t *testing.T) {
	rs := []pageRenderer{imageRenderer("Microsoft Office", "a", strings.Repeat("0", 64), 1), mupdfRenderer, splashRenderer}
	ids := func(rs []pageRenderer) []string {
		out := make([]string, 0, len(rs))
		for _, pr := range rs {
			out = append(out, pr.id)
		}
		return out
	}
	tests := []struct {
		all, primary bool
		exp          []string
	}{
		{false, true, []string{imageRendererID, "mupdf", "chrome"}},
		{false, false, []string{imageRendererID, "mupdf"}},
		{true, true, slices.Concat([]string{imageRendererID}, ids(pdfRenderers), []string{"chrome"})},
	}
	for _, test := range tests {
		if got := ids(pickRenderers(rs, test.all, test.primary, nil)); !slices.Equal(got, test.exp) {
			t.Errorf("all %t, primary %t: expected %v, got: %v", test.all, test.primary, test.exp, got)
		}
	}
	if id := primaryRenderer(pickRenderers(rs, false, true, nil)); id != imageRendererID {
		t.Errorf("expected the images to give the worst number, got: %s", id)
	}
	if name := rendererName(imageRendererID); name != "Microsoft Office" {
		t.Errorf("expected the name of the program, got: %s", name)
	}
}
