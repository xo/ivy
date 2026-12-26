package xlsx

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/sheet"
)

// contentTypes is a minimal [Content_Types].xml.
var contentTypes = fixture.Entry{Name: "[Content_Types].xml", Data: []byte("<Types/>")}

func TestOpenLibreOffice(t *testing.T) {
	buf, err := os.ReadFile(filepath.Join("testdata", "sheet.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	// LibreOffice writes no thumbnail into an Office Open XML file
	if _, err := ivy.BestPreview(t.Context(), d, image.Point{}); !errors.Is(err, ivy.ErrNoPreview) {
		t.Errorf("expected ErrNoPreview, got: %v", err)
	}
}

func TestThumbnail(t *testing.T) {
	buf := fixture.Zip(
		contentTypes,
		fixture.Entry{Name: "docProps/thumbnail.jpeg", Data: fixture.JPEG(40, 30, color.White)},
	)
	d, err := Format.Open(t.Context(), bytes.NewReader(buf), ivy.Config{})
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.BestPreview(t.Context(), d, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(40, 30) {
		t.Errorf("expected 40x30, got: %v", img.Bounds().Size())
	}
}

func TestThumbnailEMF(t *testing.T) {
	buf := fixture.Zip(contentTypes, fixture.Entry{Name: "docProps/thumbnail.emf", Data: []byte("emf")})
	d, err := Open(t.Context(), bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ivy.BestPreview(t.Context(), d, image.Point{}); !errors.Is(err, ivy.ErrNoPreview) {
		t.Errorf("expected ErrNoPreview until the EMF reader, got: %v", err)
	}
}

func TestDescribe(t *testing.T) {
	book := testBook()
	book.Extra = append(book.Extra, fixture.Entry{Name: "docProps/core.xml", Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">` +
		`<dc:title>Budget</dc:title><dc:creator>A writer</dc:creator></cp:coreProperties>`)})
	d := open(t, fixture.XLSX(book), ivy.Config{})
	info, err := d.Describe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "Budget" || len(info.Authors) != 1 || info.Authors[0] != "A writer" {
		t.Errorf("expected the title and the creator, got: %+v", info)
	}
	// a file without core properties says nothing
	if info, err := open(t, fixture.XLSX(testBook()), ivy.Config{}).Describe(t.Context()); err != nil || info.Title != "" {
		t.Errorf("expected no information and no error, got: %+v, %v", info, err)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(t.Context(), bytes.NewReader(fixture.Zip(fixture.Entry{Name: "a"}))); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
	cfb := append([]byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}, make([]byte, 504)...)
	if _, err := Open(t.Context(), bytes.NewReader(cfb)); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected ErrFormat for a damaged compound file, got: %v", err)
	}
}

func FuzzOpen(f *testing.F) {
	buf, err := os.ReadFile(filepath.Join("testdata", "sheet.xlsx"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(buf)
	f.Add(fixture.Zip(contentTypes, fixture.Entry{Name: "docProps/thumbnail.png", Data: fixture.PNG(4, 4, color.Black)}))
	f.Add(fixture.XLSX(testBook()))
	f.Add(fixture.XLSX(chartSheetBook("FF0000")))
	f.Add(fixture.XLSX(longBook(120)))
	cfg := ivy.Config{Limits: ivy.Limits{MaxMemory: 1 << 20, MaxPixels: 1 << 16, MaxObjects: 1 << 14}}
	f.Fuzz(func(t *testing.T, buf []byte) {
		// parts of 1 page, so that a sheet of 2 pages is laid out in parts
		// (D55)
		ctx := sheet.WithPartPages(t.Context(), 1)
		d, err := Open(ctx, bytes.NewReader(buf), WithConfig(cfg))
		if err != nil {
			return
		}
		for p, err := range d.Previews(ctx) {
			if err != nil {
				break
			}
			_, _ = p.Decode(ctx)
		}
		// the first page of the sheets
		page, err := d.Page(ctx, 0)
		if err != nil {
			return
		}
		_, _ = ivy.RenderImage(ctx, page, 8, color.White)
		// the last page
		if n, err := d.PageCount(ctx); err == nil {
			if page, err := d.Page(ctx, n-1); err == nil {
				_, _ = ivy.RenderImage(ctx, page, 8, color.White)
			}
		}
	})
}

// longBook returns a workbook of a sheet of n rows over several pages, with
// merged cells, print titles, a manual break and a footer with the number
// of pages.
func longBook(n int) fixture.XLSXBook {
	var rows strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d"><v>%d</v></c><c r="B%d" t="inlineStr"><is><t>row %d</t></is></c></row>`, i, i, i, i, i)
	}
	return fixture.XLSXBook{Sheets: []fixture.XLSXSheet{{Name: "Long", Body: `<sheetPr><pageSetUpPr fitToPage="0"/></sheetPr>` +
		`<sheetData>` + rows.String() + `</sheetData>` +
		`<mergeCells count="2"><mergeCell ref="A40:A50"/><mergeCell ref="B90:C93"/></mergeCells>` +
		`<pageMargins left="0.5" right="0.5" top="1" bottom="1" header="0.4" footer="0.4"/>` +
		`<headerFooter><oddFooter>&amp;CPage &amp;P of &amp;N</oddFooter></headerFooter>` +
		`<rowBreaks count="1" manualBreakCount="1"><brk id="70" max="16383" man="1"/></rowBreaks>`}},
		Names: `<definedName name="_xlnm.Print_Titles" localSheetId="0">Long!$1:$1</definedName>`,
	}
}

// TestLongBookParts checks that the pages of a sheet in parts of 1 page
// are the pages of the whole sheet (D55).
func TestLongBookParts(t *testing.T) {
	buf := fixture.XLSX(longBook(120))
	hashes := func(n int) []string {
		ctx := sheet.WithPartPages(t.Context(), n)
		d, err := Open(ctx, bytes.NewReader(buf))
		if err != nil {
			t.Fatal(err)
		}
		count, err := d.PageCount(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, count)
		for i := range count {
			page, err := d.Page(ctx, i)
			if err != nil {
				t.Fatal(err)
			}
			img, err := ivy.RenderImage(ctx, page, 36, color.White)
			if err != nil {
				t.Fatal(err)
			}
			h := sha256.New()
			b := img.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					r, g, bl, _ := img.At(x, y).RGBA()
					_, _ = h.Write([]byte{byte(r >> 8), byte(g >> 8), byte(bl >> 8)})
				}
			}
			out = append(out, string(h.Sum(nil)))
		}
		return out
	}
	want := hashes(0)
	if len(want) < 3 {
		t.Fatalf("expected 3 pages or more, got %d", len(want))
	}
	if got := hashes(1); !slices.Equal(got, want) {
		t.Errorf("expected the pages of the whole sheet, got %d pages that differ from %d", len(got), len(want))
	}
}

// TestSchemeFont checks that a font of the scheme of the theme takes the
// Latin font of the theme, with the font of the file for the characters
// that the font of the theme does not have, as in poi/xlsx/50299.xlsx.
func TestSchemeFont(t *testing.T) {
	theme := &drawingml.Theme{Minor: drawingml.Fonts{Latin: "Calibri"}, Major: drawingml.Fonts{Latin: "Cambria"}}
	s := newStyles(theme)
	for _, test := range []struct {
		font, family, fallback string
	}{
		{`<font><sz val="11"/><name val="ＭＳ Ｐゴシック"/><family val="3"/><scheme val="minor"/></font>`, "Calibri", "ＭＳ Ｐゴシック"},
		{`<font><name val="宋体"/><scheme val="major"/></font>`, "Cambria", "宋体"},
		{`<font><name val="Calibri"/><scheme val="minor"/></font>`, "Calibri", ""},
		{`<font><name val="Arial"/></font>`, "Arial", ""},
		{`<font><name val="Arial"/><scheme val="none"/></font>`, "Arial", ""},
	} {
		f := s.font(mustRoot(t, test.font))
		if f.Family != test.family || f.Fallback != test.fallback {
			t.Errorf("%s: expected %q and %q, got %q and %q", test.font, test.family, test.fallback, f.Family, f.Fallback)
		}
	}
	if f := newStyles(nil).font(mustRoot(t, `<font><name val="Arial"/><scheme val="minor"/></font>`)); f.Family != "Arial" {
		t.Errorf("expected Arial without a theme, got %q", f.Family)
	}
}

// TestFontCharset checks that a font with no charset, or of the charset 1,
// takes the charset 0, as Excel substitutes Arial Unicode MS with Arial in
// the probe c135-aum.xlsx of round 24 of the review, and that a font of
// another charset keeps it.
func TestFontCharset(t *testing.T) {
	s := newStyles(nil)
	for _, test := range []struct {
		font    string
		charset uint8
	}{
		{`<font><name val="Arial Unicode MS"/></font>`, 0},
		{`<font><name val="Arial Unicode MS"/><charset val="1"/></font>`, 0},
		{`<font><name val="Arial Unicode MS"/><charset val="128"/></font>`, 128},
	} {
		if f := s.font(mustRoot(t, test.font)); !f.HasCharset || f.Charset != test.charset {
			t.Errorf("%s: expected the charset %d, got %d (%t)", test.font, test.charset, f.Charset, f.HasCharset)
		}
	}
}

func TestNoStylesPart(t *testing.T) {
	// a workbook without a styles part shows in Arial of 11 points, as
	// Excel shows poi/xlsx/56278.xlsx, and a styles part without fonts
	// keeps Calibri of 11 points
	body := `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c></row></sheetData>`
	for _, test := range []struct {
		styles string
		want   sheet.Font
	}{
		{"", sheet.Font{Family: "Arial", Size: 11}},
		{`<cellXfs count="1"><xf/></cellXfs>`, sheet.Font{Family: "Calibri", Size: 11}},
	} {
		book := fixture.XLSXBook{Styles: test.styles, Sheets: []fixture.XLSXSheet{{Name: "S", Body: body}}}
		wb, err := open(t, fixture.XLSX(book), ivy.Config{}).workbook(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if f := wb.Styles[0].Font; f.Family != test.want.Family || f.Size != test.want.Size {
			t.Errorf("styles %q: expected %s of %g points, got %s of %g", test.styles, test.want.Family, test.want.Size, f.Family, f.Size)
		}
	}
}

// mustRoot returns the root element of the XML text s.
func mustRoot(t *testing.T, s string) roxmltree.Node {
	t.Helper()
	doc, err := roxmltree.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return doc.RootElement()
}

// TestCellText checks that the text of a t without xml:space="preserve"
// loses its white space at the start and at the end, as Excel shows E14 of
// the second sheet of libreoffice/xlsx/tdf118668.xlsx, and that a t with it
// and an escape keep theirs.
func TestCellText(t *testing.T) {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	tests := []struct{ xml, want string }{
		{`<t ` + ns + `>41.49618,52.892124` + "\n" + `</t>`, "41.49618,52.892124"},
		{`<t ` + ns + `>  a b  </t>`, "a b"},
		{`<t ` + ns + ` xml:space="preserve">a` + "\n" + `</t>`, "a\n"},
		{`<t ` + ns + `>a_x000A_</t>`, "a\n"},
	}
	for _, tt := range tests {
		doc, err := roxmltree.Parse(tt.xml)
		if err != nil {
			t.Fatal(err)
		}
		if got := cellText(doc.RootElement()); got != tt.want {
			t.Errorf("cellText(%q): expected %q, got: %q", tt.xml, tt.want, got)
		}
	}
}
