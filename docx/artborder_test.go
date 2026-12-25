package docx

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
	"github.com/xo/ivy/internal/fixture"
)

// artFS returns the pictures of the art border "test" in the form of the
// module github.com/xo/ivy/artborders: red corners of 10 by 10 pixels,
// blue sides of 20 by 10 pixels across and 10 by 20 pixels down, and a
// green line of 1 pixel on the outside edge of each side.
func artFS(t *testing.T) fs.FS {
	t.Helper()
	red := color.NRGBA{255, 0, 0, 255}
	blue := color.NRGBA{0, 0, 255, 255}
	green := color.NRGBA{0, 160, 0, 255}
	picture := func(w, h int, line func(x, y int) bool, c color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				if line != nil && line(x, y) {
					img.Set(x, y, green)
				} else {
					img.Set(x, y, c)
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	fsys := fstest.MapFS{}
	for _, corner := range []string{"topLeft", "topRight", "bottomLeft", "bottomRight"} {
		fsys["test_"+corner+".png"] = &fstest.MapFile{Data: picture(10, 10, nil, red)}
	}
	fsys["test_top.png"] = &fstest.MapFile{Data: picture(20, 10, func(_, y int) bool { return y == 0 }, blue)}
	fsys["test_bottom.png"] = &fstest.MapFile{Data: picture(20, 10, func(_, y int) bool { return y == 9 }, blue)}
	fsys["test_left.png"] = &fstest.MapFile{Data: picture(10, 20, func(x, _ int) bool { return x == 0 }, blue)}
	fsys["test_right.png"] = &fstest.MapFile{Data: picture(10, 20, func(x, _ int) bool { return x == 9 }, blue)}
	return fsys
}

// artSection is a page of 8391 by 11907 twips with margins of 1 inch and
// an art border "test" of 14 points at 4 points from the text.
const artSection = `<w:sectPr><w:pgSz w:w="8391" w:h="11907"/>` +
	`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/><w:pgBorders>` +
	`<w:top w:val="test" w:sz="14" w:space="4" w:color="auto"/><w:left w:val="test" w:sz="14" w:space="4" w:color="auto"/>` +
	`<w:bottom w:val="test" w:sz="14" w:space="4" w:color="auto"/><w:right w:val="test" w:sz="14" w:space="4" w:color="auto"/>` +
	`</w:pgBorders></w:sectPr>`

// TestPageBordersArtPictures checks that an art border of a page draws
// its corners and repeats its sides from the pictures of
// Config.ArtBorders, as Word draws the border basicWideMidline of page 1
// of poi/docx/stress004.docx: the border is as wide as its w:sz in
// points, outside its space from the text, a corner is a square as wide
// as the border, and a side holds as many whole pictures as fit, stretched
// to fill it.
func TestPageBordersArtPictures(t *testing.T) {
	buf := fixture.DOCX(`<w:p><w:r><w:t>Text</w:t></w:r></w:p>` + artSection)
	d, err := Open(t.Context(), bytes.NewReader(buf), WithConfig(ivy.Config{ArtBorders: artFS(t)}))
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
	html := string(data)
	// The border runs from 54 to 68 points from each edge. The top side
	// is 283.55 points long between the corners, which holds 10 whole
	// pictures of 28 points, and the left side 459.35 points, which holds
	// 16.
	for name, want := range map[string]int{
		"art/test_topLeft.png": 1, "art/test_bottomRight.png": 1,
		"art/test_top.png": 10, "art/test_bottom.png": 10, "art/test_left.png": 16, "art/test_right.png": 16,
	} {
		if got := strings.Count(html, `src="`+name+`"`); got != want {
			t.Errorf("%s draws %d times, want %d", name, got, want)
		}
	}
	for _, want := range []string{
		`<img src="art/test_topLeft.png" alt="" style="position: absolute; left: 54pt; top: 54pt; width: 14pt; height: 14pt"/>`,
		`<img src="art/test_top.png" alt="" style="position: absolute; left: 68pt; top: 54pt; width: 28.36pt; height: 14pt"/>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected the xhtml to hold %q", want)
		}
	}
	if strings.Contains(html, "border-top:") {
		t.Errorf("expected no line for an art border with its pictures:\n%s", html)
	}
	img := render(t, d, 0)
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
	if c := at(60, 60); c.R < 200 || c.B > 60 {
		t.Errorf("expected the red corner at (60, 60), got %v", c)
	}
	if c := at(62, 300); c.B < 200 || c.R > 60 {
		t.Errorf("expected the blue left side at (62, 300), got %v", c)
	}
	if c := at(200, 61); c.B < 200 || c.R > 60 {
		t.Errorf("expected the blue top side at (200, 61), got %v", c)
	}
	if c := at(50, 300); c.R < 250 || c.B < 250 {
		t.Errorf("expected white outside the border at (50, 300), got %v", c)
	}
}

// TestPageBordersArtMissing checks that an art border whose pictures
// Config.ArtBorders does not hold draws as a line, as without the
// pictures.
func TestPageBordersArtMissing(t *testing.T) {
	buf := fixture.DOCX(`<w:p><w:r><w:t>Text</w:t></w:r></w:p>` + strings.ReplaceAll(artSection, `"test"`, `"apples"`))
	d, err := Open(t.Context(), bytes.NewReader(buf), WithConfig(ivy.Config{ArtBorders: artFS(t)}))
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
	if html := string(data); strings.Contains(html, `src="art/`) || !strings.Contains(html, "border-top:") {
		t.Errorf("expected a line for an art border without its pictures:\n%s", html)
	}
}
