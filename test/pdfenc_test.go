package test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/pdf"
	"github.com/xo/ivy/pdf/pdfenc"
	"github.com/xo/ivy/test/review"
)

// viewerDiff is the threshold of D58: the mean difference of a page of the
// written file through a viewer from the source page.
const viewerDiff = 8

// TestPDFEnc writes the first 3 pages and the last page of each document of
// the corpus of the review as a PDF file (D58). It runs qpdf --check on the
// file. It renders each page of the file with the pdf package of ivy, with
// mutool draw of MuPDF and with pdftoppm of Poppler at 72 dots for each
// inch, and compares each one with ivy.RenderImage of the source page. Each
// must match within a mean difference of 8. For a source that is a PDF file,
// a page of a viewer also passes when the viewer draws the source file
// within 8 of the written file. For a file that embeds a font, a page of a
// viewer also passes when it matches at 288 dots for each inch, scaled down
// to 72, as fineDiff says. The test also reads the text of each page and
// the fonts of the file, as textPage and pdfFonts say, and the links, the
// named destinations and the outline of the file, as checkLinks says.
//
// The files of the corpus are in the cache of the review, which
// test/cmd/review fetches. IVY_REVIEW_CACHE names the folder of the cache,
// by default review/cache. Without the cache, the test is skipped. When
// IVY_PDFENC_PNG names a folder, the test writes the pages that it compares
// there, and the written files.
//
// okage D68 lists faults of the viewers: Poppler draws a knockout group as
// a group without the flag K, and MuPDF ignores the stroke adjustment. A
// page of a file that holds a knockout group or the stroke adjustment logs
// its difference through that viewer and does not fail. pdfencDiffers
// lists the other documents that do not fail.
func TestPDFEnc(t *testing.T) {
	cache := os.Getenv("IVY_REVIEW_CACHE")
	if cache == "" {
		cache = filepath.Join("review", "cache")
	}
	if _, err := os.Stat(filepath.Join(cache, "files")); err != nil {
		t.Skipf("no cache of the corpus in %s: fetch it with test/cmd/review, or set IVY_REVIEW_CACHE", cache)
	}
	for _, name := range []string{"qpdf", "mutool", "pdftoppm"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("oracle %s is not installed: %v", name, err)
		}
	}
	entries, err := review.LoadManifest(filepath.Join("review", "corpus.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cfg := ivy.Config{Fonts: os.DirFS(filepath.Join(repo, "fonts"))}
	for _, e := range entries {
		format, ok := review.FormatFor(e.Kind)
		if e.Kind == "asset" || !ok {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			t.Parallel()
			cfg := cfg
			cfg.Password = e.Password()
			encodeCorpus(t, format, cfg, e.Path(repo, cache), e.Kind == "pdf" || e.Kind == "ai")
		})
	}
}

// encodeCorpus writes the pages of the document at path as a PDF file, and
// compares them.
func encodeCorpus(t *testing.T, format ivy.Format, cfg ivy.Config, path string, isPDF bool) {
	ctx := t.Context()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("file not in the cache: %v", err)
	}
	doc, err := review.OpenIvy(ctx, format, bytes.NewReader(data), cfg, path)
	if err != nil {
		t.Skipf("ivy does not open the file: %v", err)
	}
	defer doc.Close()
	pager, ok := doc.(ivy.Pager)
	if !ok {
		t.Skip("the document has no pages")
	}
	n, err := pager.PageCount(ctx)
	if err != nil || n == 0 {
		t.Skipf("the document has no pages: %v", err)
	}
	var numbers []int
	for i := range min(n, 3) {
		numbers = append(numbers, i)
	}
	if n > 3 {
		numbers = append(numbers, n-1)
	}
	var buf bytes.Buffer
	err = pdfenc.Encode(ctx, &buf, doc, pdfenc.WithConfig(cfg), pdfenc.WithPages(numbers...))
	if _, partial := errors.AsType[*ivy.PartialError](err); err != nil && !partial {
		t.Fatalf("encoding: %v", err)
	} else if partial {
		t.Logf("encoded in part: %v", err)
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	if err := os.WriteFile(out, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if msg, err := exec.CommandContext(ctx, "qpdf", "--check", out).CombinedOutput(); err != nil {
		// qpdf exits with 3 for a warning
		if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 3 {
			t.Errorf("qpdf --check: %v: %s", err, lastLines(string(msg), 5))
		} else {
			t.Logf("qpdf --check warns: %s", lastLines(string(msg), 5))
		}
	}
	checkLinks(t, out, pager, numbers)
	fonts, badFonts, err := pdfFonts(ctx, out)
	if err != nil {
		t.Error(err)
	}
	for _, f := range badFonts {
		t.Errorf("pdffonts: expected each font embedded and a subset, got: %s", f)
	}
	t.Logf("pdfenc fonts: %d", fonts)
	knockout := bytes.Contains(buf.Bytes(), []byte("/K true"))
	adjust := bytes.Contains(buf.Bytes(), []byte("/SA true"))
	written, err := pdf.Open(ctx, bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("opening the written file: %v", err)
	}
	defer written.Close()
	for i, num := range numbers {
		src, err := pager.Page(ctx, num)
		if err != nil {
			t.Fatal(err)
		}
		_, drawer := src.(display.Drawer)
		want, err := ivy.RenderImage(ctx, src, 72, color.White)
		if want == nil {
			t.Fatalf("page %d: rendering the source: %v", num+1, err)
		}
		page, err := written.Page(ctx, i)
		if err != nil {
			t.Fatalf("page %d: %v", num+1, err)
		}
		got, err := ivy.RenderImage(ctx, page, 72, color.White)
		if got == nil {
			t.Fatalf("page %d: rendering the written page: %v", num+1, err)
		}
		ivyDiff := cropDiff(got, want)
		line := fmt.Sprintf("pdfenc: page %d drawer=%t ivy=%.2f", num+1, drawer, ivyDiff)
		textPage(t, out, src, i+1, num+1)
		why, differs := pdfencDiffers[strings.TrimPrefix(t.Name(), "TestPDFEnc/")]
		switch {
		case ivyDiff >= 0 && ivyDiff <= viewerDiff:
		case differs:
			t.Logf("page %d: not compared through ivy: %s", num+1, why)
		default:
			t.Errorf("page %d: expected the written page within a mean difference of %d through ivy, got %.2f", num+1, viewerDiff, ivyDiff)
		}
		images := map[string]image.Image{"source": want, "ivy": got}
		for _, v := range viewers {
			img, err := v.render(ctx, out, i+1, false, 72)
			if err != nil {
				t.Errorf("page %d: %v", num+1, err)
				continue
			}
			images[v.name] = img
			diff := cropDiff(img, want)
			line += fmt.Sprintf(" %s=%.2f", v.name, diff)
			same := -1.0
			if isPDF {
				if orig, err := v.render(ctx, path, num+1, true, 72); err == nil {
					same = cropDiff(img, orig)
					line += fmt.Sprintf(" %s-source=%.2f", v.name, same)
				}
			}
			fine := -1.0
			if !(diff >= 0 && diff <= viewerDiff) && fonts > 0 {
				fine = fineDiff(ctx, v, out, i+1, src)
				line += fmt.Sprintf(" %s-fine=%.2f", v.name, fine)
			}
			switch {
			case diff >= 0 && diff <= viewerDiff:
			case fine >= 0 && fine <= viewerDiff:
				t.Logf("page %d: %s places the glyphs of the fonts on the pixels at 72 dots for each inch", num+1, v.name)
			case same >= 0 && same <= viewerDiff:
				t.Logf("page %d: %s draws the source file as differently", num+1, v.name)
			case v.name == "mupdf" && adjust:
				t.Logf("page %d: not compared through mutool, which ignores the stroke adjustment", num+1)
			case v.name == "poppler" && knockout:
				t.Logf("page %d: not compared through pdftoppm, which draws no knockout group", num+1)
			case differs:
				t.Logf("page %d: not compared through %s: %s", num+1, v.name, why)
			default:
				t.Errorf("page %d: expected the page of %s within a mean difference of %d, got %.2f", num+1, v.name, viewerDiff, diff)
			}
		}
		t.Log(line)
		if dir := os.Getenv("IVY_PDFENC_PNG"); dir != "" {
			base := filepath.Join(dir, strings.NewReplacer("/", "_").Replace(t.Name())+"-"+strconv.Itoa(num+1))
			for name, img := range images {
				writePNG(t, base+"-"+name+".png", img)
			}
		}
	}
	if dir := os.Getenv("IVY_PDFENC_PNG"); dir != "" {
		name := strings.NewReplacer("/", "_").Replace(t.Name()) + ".pdf"
		if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// fineScale is the scale of the resolution of fineDiff.
const fineScale = 4

// fineDiff renders page n, from 1, of the PDF file at path through v, and
// src, at 4 times 72 dots for each inch. It scales both down to 72 dots
// for each inch, and returns their mean difference, or -1. A viewer puts
// each glyph of a font on the grid of the pixels, and a small text then
// differs from its paths by up to half a pixel at 72 dots for each inch. At
// the finer resolution, the glyphs differ only where the paths differ.
func fineDiff(ctx context.Context, v viewer, path string, n int, src ivy.Page) float64 {
	img, err := v.render(ctx, path, n, false, 72*fineScale)
	if err != nil {
		return -1
	}
	// a page that draws in part gives its image and an error
	want, _ := ivy.RenderImage(ctx, src, 72*fineScale, color.White)
	if want == nil {
		return -1
	}
	return cropDiff(scaleDown(img, fineScale), scaleDown(want, fineScale))
}

// scaleDown returns img scaled down by f, with the mean of each square of
// f by f pixels over white.
func scaleDown(img image.Image, f int) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()/f, b.Dy()/f))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [3]float64
			for dy := range f {
				for dx := range f {
					c := overWhite(img.At(b.Min.X+x*f+dx, b.Min.Y+y*f+dy))
					for i := range sum {
						sum[i] += c[i]
					}
				}
			}
			n := float64(f * f)
			out.Set(x, y, color.RGBA{R: uint8(sum[0]/n + 0.5), G: uint8(sum[1]/n + 0.5), B: uint8(sum[2]/n + 0.5), A: 255})
		}
	}
	return out
}

// viewer renders page n, from 1, of the PDF file at path at dpi dots for
// each inch. source is true for a source file of the corpus, whose crop box
// is the page, as in ivy.
type viewer struct {
	name   string
	render func(ctx context.Context, path string, n int, source bool, dpi int) (image.Image, error)
}

// viewers are MuPDF and Poppler.
var viewers = []viewer{
	{name: "mupdf", render: func(ctx context.Context, path string, n int, _ bool, dpi int) (image.Image, error) {
		return mutoolPage(ctx, path, n, dpi)
	}},
	{name: "poppler", render: func(ctx context.Context, path string, n int, source bool, dpi int) (image.Image, error) {
		args := []string{"-png", "-r", strconv.Itoa(dpi), "-f", strconv.Itoa(n), "-l", strconv.Itoa(n), "-singlefile"}
		if source {
			args = append(args, "-cropbox")
		}
		return run(ctx, "pdftoppm", append(args, path)...)
	}},
}

// pdfencDiffers lists the documents of the corpus whose written pages ivy or
// a viewer draws in another way than ivy draws the source, and why. On
// 2026-11-19, each one looked the same as the source to a person. The test
// logs their difference through ivy and the viewers, and does not compare
// it.
var pdfencDiffers = map[string]string{
	"archive-org/djvu/ivanovskaiakolo00istogoog.djvu": scanDiffers,
	"archive-org/djvu/maudinelriven00thomgoog.djvu":   scanDiffers,
	"archive-org/djvu/memoirupontopog00smygoog.djvu":  scanDiffers,
	"dejapdf/djvu/bundled.djvu":                       scanDiffers,
	"dejapdf/djvu/pdf2djvu.djvu":                      scanDiffers,
	"dejapdf/djvu/shared-dict.djvu":                   scanDiffers,
	"fbreaderj/fb2/testfb2book.fb2":                   pictureDiffers,
	"idpf/epub/accessible-epub-3.epub":                pictureDiffers,
	"libreoffice/docx/tdf130088.docx":                 denseDiffers,
	"libreoffice/odp/slide-tile-background.odp":       pictureDiffers,
	"libreoffice/odt/horizontal-multilevel.odt":       mupdfTurned,
	"libreoffice/odt/tables-move-backwards.odt":       thinStrokes,
	"libreoffice/odt/tdf122800.odt":                   mupdfTurned,
	"libreoffice/odt/tdf127304.odt":                   mupdfTurned,
	"libreoffice/odt/tdf152106.odt": "page 4 is a picture of a gradient over the whole page, which Poppler scales " +
		"with another filter than ivy and MuPDF",
	"libreoffice/pptx/tdf128206.pptx":    mupdfTurned,
	"pdfjs/pdf/copy-paste-ligatures.pdf": textDiffers,
	"pdfjs/pdf/issue16316.pdf":           textDiffers,
	"pdfjs/pdf/issue7454.pdf": "the lines of the table are strokes of 0.25 points, which ivy widens to a pixel on the " +
		"screen, and which the written file holds as fills that no viewer widens (BACKLOG.md item 49)",
	"pdfjs/pdf/perf-patterns-tiling-colored.pdf":                               "Poppler draws the tiles of the fine patterns at another phase than ivy and MuPDF",
	"pdfjs/pdf/perf-text-cff.pdf":                                              textDiffers,
	"pdfjs/pdf/perf-text-labels.pdf":                                           textDiffers,
	"pdfjs/pdf/text-cjk-nonembedded.pdf":                                       textDiffers,
	"pdfjs/pdf/text-office-nonembedded.pdf":                                    textDiffers,
	"poi/doc/cap-stanford-edu-profiles-viewbiosketch-facultyid-4009-name-.doc": denseDiffers,
	"poi/ppt/backgrounds.ppt":                                                  "Poppler draws the tiles of the background at another phase than ivy and MuPDF",
	"poi/xls/36947.xls":                                                        thinStrokes,
	"poi/xls/external-name.xls":                                                thinStrokes,
	"poi/xls/landscape-a4-drawing.xls":                                         thinStrokes,
	"poi/xlsx/structured-refs-lots-with-lookups.xlsx":                          thinStrokes,
	"poi/xlsx/poc-shared-strings.xlsx": "a crafted file whose cells hold the most text that the limits let through: " +
		"small dense text, as textDiffers says",
	"repo/pdf/font-type3-widths-with-matrix.pdf": "the glyphs of the Type 3 font are image masks, which the written file holds as " +
		"the same image masks on the page. A pixel of a glyph is less than a pixel at 72 dots for each inch, and ivy, " +
		"MuPDF and Poppler each scale the image of a Type 3 glyph down in another way than an image of the page",
	"ripgrep-all/fb2/wasteland.fb2": pictureDiffers,
}

// The reasons of pdfencDiffers.
const (
	scanDiffers    = "Poppler scales the scan of the page down with another filter, and its text is darker"
	pictureDiffers = "a picture of fine detail, which the viewer scales down with another filter"
	denseDiffers   = "a page of small dense text in an embedded font, which Poppler draws lighter than ivy and MuPDF, " +
		"also at 4 times the resolution"
	thinStrokes = "the lines of the table are thinner than a pixel at 72 dots for each inch. The layout draws them at " +
		"their width, and the PDF reader of ivy widens them to a pixel, as hayro does (BACKLOG.md item 49)"
	mupdfTurned = "MuPDF 1.28 draws a text that turns by 45 degrees with huge glyphs. It draws the same text right " +
		"at 30 degrees, and the PDF file of LibreOffice of libreoffice/pptx/tdf128206.pptx in the same way"
	textDiffers = "small dense text: the glyphs of a PDF file stay paths (D58), and Poppler fills them with another " +
		"anti-aliasing than the 8 by 8 coverage of the text of ivy (D46)"
)

// mutoolPage renders page n, from 1, of the PDF file at path with mutool
// draw at dpi dots for each inch.
func mutoolPage(ctx context.Context, path string, n, dpi int) (image.Image, error) {
	out := path + "." + strconv.Itoa(n) + ".png"
	defer func() { _ = os.Remove(out) }()
	cmd := exec.CommandContext(ctx, "mutool", "draw", "-q", "-r", strconv.Itoa(dpi), "-F", "png", "-o", out, path, strconv.Itoa(n))
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("running mutool: %w: %s", err, msg)
	}
	f, err := os.Open(out)
	if err != nil {
		return nil, fmt.Errorf("opening the png of mutool: %w", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decoding the png of mutool: %w", err)
	}
	return img, nil
}

// cropDiff returns meanDiff of a and b. When their sizes differ by a pixel
// at most, as the rounding of the size of a page can make them, it compares
// the pixels that both hold, as sameSize does.
func cropDiff(a, b image.Image) float64 {
	a, b, ok := sameSize(a, b)
	if !ok {
		return -1
	}
	return meanDiff(a, b)
}

// lastLines returns the last n lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
