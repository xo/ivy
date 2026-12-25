package rtf

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/xo/ivy"
)

// artFS returns black square pictures of 4 by 4 pixels for the art borders
// names, in the form of the module github.com/xo/ivy/artborders.
func artFS(t *testing.T, names ...string) fs.FS {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.Set(i%4, i/4, color.NRGBA{0, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, name := range names {
		for _, part := range []string{"topLeft", "topRight", "bottomLeft", "bottomRight", "top", "right", "bottom", "left"} {
			fsys[name+"_"+part+".png"] = &fstest.MapFile{Data: buf.Bytes()}
		}
	}
	return fsys
}

// pageBorderSample is a page of US Letter with margins of 1 inch, as Word
// writes the art borders of a page: apples 24 points wide, measured from
// the edge of the page, and a second section with black stars in red, 16
// points wide, measured from the text, on its first page only.
const pageBorderSample = `{\rtf1\ansi{\colortbl;\red255\green0\blue0;}\paperw12240\paperh15840\margl1440\margr1440\margt1440\margb1440` +
	`\pgbrdrhead\pgbrdrfoot\sectd\pgbrdropt32\pgbrdrt\brdrart1\brdrw60\brsp480 \pgbrdrl\brdrart1\brdrw60\brsp480 ` +
	`\pgbrdrb\brdrart1\brdrw60\brsp480 \pgbrdrr\brdrart1\brdrw60\brsp480 Apples\par\sect` +
	`\sectd\pgbrdropt1\pgbrdrt\brdrart136\brdrw40\brsp20\brdrcf1 \pgbrdrl\brdrart136\brdrw40\brsp80\brdrcf1 ` +
	`\pgbrdrb\brdrart136\brdrw40\brsp20\brdrcf1 \pgbrdrr\brdrart136\brdrw40\brsp80\brdrcf1 Stars\par` +
	`\sect\sectd\pgbrdrt\brdrs\brdrw10\brsp20 \pgbrdrb\brdrs\brdrw10\brsp20 Line\par}`

// TestPageBordersArt checks that \pgbrdrt, \pgbrdrl, \pgbrdrb and \pgbrdrr
// with \brdrartN draw the pictures of the art borders of
// ivy.Config.ArtBorders, as Word draws them: \brdrw60 is 24 points,
// \pgbrdropt32 measures the borders from the edge of the page, \brdrcf
// recolors the pictures, and \pgbrdropt1 puts them on the first page of the
// section only.
func TestPageBordersArt(t *testing.T) {
	d, err := Open(t.Context(), strings.NewReader(pageBorderSample), WithConfig(ivy.Config{ArtBorders: artFS(t, "apples", "starsBlack")}))
	if err != nil {
		t.Fatal(err)
	}
	src, err := d.source(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(src.FS, documentName)
	if err != nil {
		t.Fatal(err)
	}
	html, sheet := string(data), src.StyleSheets[1]
	for _, want := range []string{
		`<img src="art/apples_topLeft.png" alt="" style="position: absolute; left: 24pt; top: 24pt; width: 24pt; height: 24pt"/>`,
		`<img src="art/ff0000/starsBlack_topLeft.png" alt="" style="position: absolute; left: 52pt; top: 55pt; width: 16pt; height: 16pt"/>`,
		`@page s1 { size: 612pt 792pt;`,
		`@top-left-corner { content: element(pb1);`,
		`@page s2:nth(1 of s2) { @top-left-corner { content: element(pb2);`,
		`border-top: 0.5pt solid black`,
	} {
		if !strings.Contains(html+sheet, want) {
			t.Errorf("expected %q:\n%s\n%s", want, html, sheet)
		}
	}
	// 21 apples across the top and 28 down the left, as Word draws them
	for name, want := range map[string]int{"art/apples_top.png": 21, "art/apples_left.png": 28} {
		if got := strings.Count(html, `src="`+name+`"`); got != want {
			t.Errorf("%s draws %d times, want %d", name, got, want)
		}
	}
	if strings.Contains(html, "border-top: 3pt") {
		t.Errorf("expected no line for an art border with its pictures:\n%s", html)
	}
	if _, err := fs.Stat(src.FS, "art/ff0000/starsBlack_top.png"); err != nil {
		t.Errorf("expected the red picture of the black stars: %v", err)
	}
	// without the pictures, an art border draws a line
	html, _ = convertHTML(t, []byte(pageBorderSample))
	if strings.Contains(html, `src="art/`) || !strings.Contains(html, "border-top: 1pt solid black") {
		t.Errorf("expected a line for an art border without its pictures:\n%s", html)
	}
}
