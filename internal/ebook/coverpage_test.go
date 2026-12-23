package ebook

import (
	"context"
	"image"
	"image/color"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/layout"
)

// imageBook returns the pages of a book whose only document is the image
// page of an image of w by h pixels, with the style sheet of an ebook.
func imageBook(t *testing.T, w, h int) (*Pages, Source) {
	t.Helper()
	page := "images/cover-page.xhtml"
	fsys := fstest.MapFS{
		"images/a cover.png": &fstest.MapFile{Data: fixture.PNG(w, h, color.Black)},
		page:                 &fstest.MapFile{Data: ImagePage(ImagePageLink(page, "images/a cover.png"), "A & B", ivy.Paper{})},
	}
	src := func(context.Context) (layout.Source, error) {
		return layout.Source{FS: fsys, Documents: []string{page}, StyleSheets: []string{BookStyle}}, nil
	}
	return new(Pages), src
}

func TestImagePage(t *testing.T) {
	for name, tt := range map[string]struct {
		w, h int
		// ink is the part of the page that the image covers, in pixels
		// of 96 dpi on a page of 576 by 864 pixels.
		ink image.Rectangle
	}{
		"same shape": {60, 90, image.Rect(0, 0, 576, 864)},
		"wide":       {200, 100, image.Rect(0, 288, 576, 576)},
		"tall":       {100, 300, image.Rect(144, 0, 432, 864)},
	} {
		t.Run(name, func(t *testing.T) {
			pages, src := imageBook(t, tt.w, tt.h)
			n, err := pages.PageCount(t.Context(), src, ivy.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Fatalf("expected one page, got: %d", n)
			}
			p, err := pages.Page(t.Context(), src, ivy.Config{}, 0)
			if err != nil {
				t.Fatal(err)
			}
			if w, h := p.Size(); w != 6*72 || h != 9*72 {
				t.Errorf("expected a page of 6 by 9 inches, got: %g by %g", w, h)
			}
			img, err := ivy.RenderImage(t.Context(), p, 96, color.White)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 576, 864) {
				t.Fatalf("expected an image of 576 by 864 pixels, got: %v", img.Bounds())
			}
			// a pixel inside the image is black, and a pixel outside it
			// is white, with a margin of 3 pixels for the edges
			in := tt.ink.Inset(3)
			out := 0
			for y := range 864 {
				for x := range 576 {
					dark := gray(img.At(x, y)) < 0x4000
					inside := image.Pt(x, y).In(in)
					outside := !image.Pt(x, y).In(tt.ink.Inset(-3))
					switch {
					case inside && !dark, outside && dark:
						out++
					}
				}
			}
			if out > 0 {
				t.Errorf("expected the image scaled to fit in %v, got %d pixels out of place", tt.ink, out)
			}
		})
	}
}

// gray returns the luminance of c, from 0 to 0xffff.
func gray(c color.Color) uint32 {
	r, g, b, _ := c.RGBA()
	return (r + g + b) / 3
}

func TestImagePageLink(t *testing.T) {
	for _, tt := range []struct {
		page, name, want string
	}{
		{"cover-page.xhtml", "images/a b.jpg", "./images/a%20b.jpg"},
		{"OEBPS/cover-page.xhtml", "OEBPS/images/cover.jpg", "./images/cover.jpg"},
		{"OEBPS/Images/p1-page.xhtml", "OEBPS/Images/p1.svg", "./p1.svg"},
		{"a/b/page.xhtml", "c/d.png", "./../../c/d.png"},
		{"page.xhtml", "c:d.png", "./c:d.png"},
	} {
		if got := ImagePageLink(tt.page, tt.name); got != tt.want {
			t.Errorf("ImagePageLink(%q, %q): expected %q, got: %q", tt.page, tt.name, tt.want, got)
		}
		if got, ok := Resolve(path.Dir(tt.page), ImagePageLink(tt.page, tt.name)); !ok || got != tt.name {
			t.Errorf("expected the link of %q from %q to resolve to it, got: %q", tt.name, tt.page, got)
		}
	}
}

func TestImagePageName(t *testing.T) {
	taken := map[string]bool{"a/b-page.xhtml": true, "a/b-page-1.xhtml": true}
	exists := func(name string) bool { return taken[name] }
	if got := ImagePageName("a/b.svg", exists); got != "a/b-page-2.xhtml" {
		t.Errorf("expected a free name, got: %q", got)
	}
	if got := ImagePageName("c.png", exists); got != "c-page.xhtml" {
		t.Errorf("expected the first name, got: %q", got)
	}
	always := func(string) bool { return true }
	if got := ImagePageName("c.png", always); got == "" {
		t.Error("expected a name when each name is taken")
	}
}

func TestIsCoverPage(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10"><image xlink:href="cover.jpg" width="10" height="10"/></svg>`
	fsys := fstest.MapFS{
		"text/page.xhtml":  {Data: []byte(`<html><head><title>A long title of the cover page</title><style>p { color: red }</style></head><body><h1 class="hidden">Cover</h1><div><img src="../img/cover.jpg" alt="The cover of the book"/></div></body></html>`)},
		"text/svg.xhtml":   {Data: []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body><svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="../img/cover.jpg"/></svg></body></html>`)},
		"text/title.xhtml": {Data: []byte(`<html><body><p>A</p><img src="../img/cover.jpg"/><h1>The Title of the Book</h1><p>By an author of many books, with a long name and a preface, and a list of the other books of the author.</p></body></html>`)},
		"text/other.xhtml": {Data: []byte(`<html><body><img src="../img/other.jpg"/></body></html>`)},
		"text/none.xhtml":  {Data: []byte(`<html><body><p>Text</p></body></html>`)},
		"text/late.xhtml":  {Data: []byte(`<html><body><p>The first chapter of the book starts here, with much more text than a page of the cover can hold.</p><img src="../img/cover.jpg"/></body></html>`)},
		"text/flow.xhtml":  {Data: []byte(`<html><body><img src="../img/cover.svg"/></body></html>`)},
		"img/cover.svg":    {Data: []byte(svg)},
	}
	for _, tt := range []struct {
		name        string
		page, shows bool
	}{
		{"text/page.xhtml", true, true},
		{"text/svg.xhtml", true, true},
		{"text/title.xhtml", false, true},
		{"text/other.xhtml", false, false},
		{"text/none.xhtml", false, false},
		{"text/late.xhtml", false, false},
		{"text/flow.xhtml", true, true},
		{"text/missing.xhtml", false, false},
	} {
		page, shows := IsCoverPage(fsys, tt.name, "img/cover.jpg", ivy.Limits{})
		if page != tt.page || shows != tt.shows {
			t.Errorf("%s: expected %t %t, got: %t %t", tt.name, tt.page, tt.shows, page, shows)
		}
	}
}

func TestImagePageTitle(t *testing.T) {
	page := ImagePage("./a.png", "A \x01 <b> & \ufffe", ivy.Paper{})
	if _, err := ParseXML(page, ivy.Limits{}); err != nil {
		t.Errorf("expected well formed XML, got: %v\n%s", err, page)
	}
}

// TestHeadingEndsPage checks that a heading can end a page, as in calibre:
// the default style sheet of Chromium does not keep a heading with the
// next block.
func TestHeadingEndsPage(t *testing.T) {
	// the page area is 748.8 pixels high. The heading ends at about 717
	// pixels, and the paragraph after it does not fit.
	doc := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>h</title></head><body>
<div style="height: 672px"></div><h2>Heading</h2><p>Text</p></body></html>`
	fsys := fstest.MapFS{"a.xhtml": &fstest.MapFile{Data: []byte(doc)}}
	src := func(context.Context) (layout.Source, error) {
		return layout.Source{FS: fsys, Documents: []string{"a.xhtml"}, StyleSheets: []string{BookStyle}}, nil
	}
	pages := new(Pages)
	n, err := pages.PageCount(t.Context(), src, ivy.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 2 pages, got: %d", n)
	}
	p, err := pages.Page(t.Context(), src, ivy.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(t.Context(), p, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	// the top margin is 57.6 pixels, so the heading is at about 748 to
	// 775 pixels of the first page
	dark := 0
	for y := 740; y < 790; y++ {
		for x := range 576 {
			if gray(img.At(x, y)) < 0x8000 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Error("expected the heading at the bottom of the first page")
	}
}

// TestPreWraps checks that a long line of a pre element wraps, as in
// calibre, and that a white-space of the book wins.
func TestPreWraps(t *testing.T) {
	line := strings.Repeat("word ", 60)
	for _, tt := range []struct {
		style string
		lines int
	}{
		{"", 3},
		{` style="white-space: pre"`, 1},
	} {
		doc := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>p</title></head><body>
<pre` + tt.style + `>` + line + `</pre></body></html>`
		fsys := fstest.MapFS{"a.xhtml": &fstest.MapFile{Data: []byte(doc)}}
		src := func(context.Context) (layout.Source, error) {
			return layout.Source{FS: fsys, Documents: []string{"a.xhtml"}, StyleSheets: []string{BookStyle}}, nil
		}
		pages := new(Pages)
		p, err := pages.Page(t.Context(), src, ivy.Config{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		img, err := ivy.RenderImage(t.Context(), p, 96, color.White)
		if err != nil {
			t.Fatal(err)
		}
		// count the rows of text: a run of rows with ink
		lines, ink := 0, false
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := false
			for x := b.Min.X; x < b.Max.X && !row; x++ {
				row = gray(img.At(x, y)) < 0x8000
			}
			if row && !ink {
				lines++
			}
			ink = row
		}
		if lines < tt.lines || (tt.lines == 1 && lines != 1) {
			t.Errorf("%q: expected %d lines, got: %d", tt.style, tt.lines, lines)
		}
	}
}

// TestClipStyle checks that ClipStyle clips a heading with a negative
// margin at the left edge of the page area, as Chromium does, and that the
// text keeps its place without it.
func TestClipStyle(t *testing.T) {
	doc := `<html><head><title>c</title></head><body><h2 style="margin-left: -40px">Heading</h2></body></html>`
	fsys := fstest.MapFS{"a.htm": &fstest.MapFile{Data: []byte(doc)}}
	for _, tt := range []struct {
		styles []string
		ink    bool
	}{
		{[]string{PaperStyle, BrowserStyle, BodyStyle}, true},
		{[]string{PaperStyle, BrowserStyle, ClipStyle, BodyStyle}, false},
	} {
		src := func(context.Context) (layout.Source, error) {
			return layout.Source{FS: fsys, Documents: []string{"a.htm"}, StyleSheets: tt.styles}, nil
		}
		p, err := new(Pages).Page(t.Context(), src, ivy.Config{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		img, err := ivy.RenderImage(t.Context(), p, 96, color.White)
		if err != nil {
			t.Fatal(err)
		}
		// the page area starts 72px from the left edge of the page
		ink := false
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y && !ink; y++ {
			for x := b.Min.X; x < 72 && !ink; x++ {
				ink = gray(img.At(x, y)) < 0x8000
			}
		}
		if ink != tt.ink {
			t.Errorf("%d style sheets: expected ink left of the page area %t, got: %t", len(tt.styles), tt.ink, ink)
		}
	}
	// a block wider than the page area still shrinks the page, so its text
	// at the right shows
	wide := `<html><head><title>w</title></head><body><div style="width: 900px; text-align: right">END</div></body></html>`
	fsys = fstest.MapFS{"a.htm": &fstest.MapFile{Data: []byte(wide)}}
	src := func(context.Context) (layout.Source, error) {
		return layout.Source{FS: fsys, Documents: []string{"a.htm"}, MaxShrink: layout.ShrinkFactor,
			StyleSheets: []string{PaperStyle, BrowserStyle, ClipStyle, BodyStyle}}, nil
	}
	p, err := new(Pages).Page(t.Context(), src, ivy.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(t.Context(), p, 96, color.White)
	if err != nil {
		t.Fatal(err)
	}
	// the text ends at the right edge of the page area, 72px from the
	// right edge of the page, and not at the right edge of the block
	b := img.Bounds()
	right := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if gray(img.At(x, y)) < 0x8000 {
				right = max(right, x)
			}
		}
	}
	if right < b.Max.X-80 || right > b.Max.X-72 {
		t.Errorf("expected the text of the wide block to end at the page area, %d, got: %d", b.Max.X-72, right)
	}
}
