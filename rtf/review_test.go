package rtf

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
)

// The tests of this file come from the faults that the visual review found
// in the RTF files against the export of Word.

// TestTabStops checks that a paragraph has the tab stops of \tx, with the
// alignment and the leader of the words before each, in the order of
// their positions, and the hanging indent as a stop, as in
// libreoffice/rtf/tdf136587-no-style-name.rtf.
func TestTabStops(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
\pard\tqr\tldot\tx9000\tqc\tx4500\tb100 a	b	c\par
\pard\li720\fi-360\tx2880 d	e\par
\pard f\par}`))
	for _, want := range []string{
		`-ivy-tab-stops: 225pt center, 450pt right '.'`,
		`-ivy-tab-stops: 36pt left, 144pt left`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if strings.Count(html, "-ivy-tab-stops") != 2 {
		t.Errorf("expected the default stops in the last paragraph:\n%s", html)
	}
}

// TestPanoseSubstitute checks that a font that the program and Windows do
// not have draws with the font of Windows with the nearest PANOSE number of
// \panose, with the height of its lines, as Word draws Century Gothic for
// Futura Md BT (D91). A font of the symbol character set takes no
// substitute.
func TestPanoseSubstitute(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0\fswiss\fcharset0 Futura Md BT{\*\panose 020b0802020204020204};}
{\f1\fswiss\fcharset2{\*\panose 020b0802020204020204}Ivy Missing Symbol;}}
\pard\f0 Futura\par
\pard\f1 Symbol\par}`))
	for _, want := range []string{
		`&quot;Futura Md BT&quot;, &quot;Century Gothic&quot;, sans-serif`,
		`&quot;Ivy Missing Symbol&quot;, sans-serif`,
		`line-height: 1.2261;`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestEndBreak checks that a line break at the end of a paragraph starts a
// line of its own, as in Word and in libreoffice/rtf/tdf108947.rtf.
func TestEndBreak(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
\pard{\f0 Joe\line }\par
\pard And\par}`))
	if !strings.Contains(html, `Joe</span><br/><br/></p>`) {
		t.Errorf("expected a line after the break:\n%s", html)
	}
}

// TestParagraphBorders checks that the paragraphs that follow each other
// with the same borders share one box, with the border between them, that
// a border has the style, the width, the color and the distance from the
// text of its words, outside the indent, and that the words of the border
// of a cell do not change the border of the paragraph.
func TestParagraphBorders(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\colortbl;\red255\green0\blue0;}
\pard\li720\sb120\sa240\box\brdrs\brdrw20\brsp80\brdrcf1\brdrbtw\brdrdot\brdrw10 a\par
b\par
\pard\li720\sb120\sa240\box\brdrs\brdrw20\brsp80\brdrcf1\brdrbtw\brdrdot\brdrw10 c\par
\pard\box\brdrdb\brdrw10 d\par
\trowd\clbrdrt\brdrs\brdrw40\cellx2000\pard\intbl\brdrb\brdrs e\cell\row
\pard f\par}`))
	parts := strings.Split(html, "<p ")[1:]
	paras := make([]string, 0, len(parts))
	for _, p := range parts {
		paras = append(paras, p[:strings.IndexByte(p, '>')])
	}
	if len(paras) != 6 {
		t.Fatalf("got %d paragraphs, want 6:\n%s", len(paras), html)
	}
	for i, tt := range []struct {
		want, not []string
	}{
		{
			[]string{"margin-left: 31pt", "border-top: 1pt solid #ff0000", "padding-top: 4pt", "margin-top: 6pt", "padding-bottom: 12pt", "border-left: 1pt solid #ff0000; padding-left: 4pt"},
			[]string{"border-bottom", "margin-bottom"},
		},
		{
			// the border between the paragraphs, after the spacing of
			// both
			[]string{"border-top: 0.5pt dotted black", "padding-top: 6pt", "padding-bottom: 12pt"},
			[]string{"border-bottom", "margin-top"},
		},
		{
			[]string{"border-top: 0.5pt dotted black", "border-bottom: 1pt solid #ff0000", "padding-bottom: 4pt", "margin-bottom: 12pt"},
			nil,
		},
		{
			// other borders, another box
			[]string{"border-top: 1.5pt double black", "border-bottom: 1.5pt double black", "margin-left: -1.5pt"},
			nil,
		},
		{
			[]string{"border-bottom: 0.5pt solid black"},
			[]string{"border-top"},
		},
		{nil, []string{"border"}},
	} {
		for _, w := range tt.want {
			if !strings.Contains(paras[i], w) {
				t.Errorf("paragraph %d: expected %q in\n%s", i, w, paras[i])
			}
		}
		for _, w := range tt.not {
			if strings.Contains(paras[i], w) {
				t.Errorf("paragraph %d: did not expect %q in\n%s", i, w, paras[i])
			}
		}
	}
	if !strings.Contains(html, "border-top: 2pt solid") {
		t.Errorf("expected the top border of 2 points of the cell:\n%s", html)
	}
}

// TestRunLines checks that a paragraph with text takes the font of most
// of its text, as Word gives the font of the mark only to a line without
// text (libreoffice/rtf/tdf108947.rtf). A paragraph that ends with a line
// break keeps the font of its mark, and a run of a font with taller lines
// than that font has the height of a line of its own font, times the
// multiple of the spacing. Lines of a height in points leave it out. A font
// of the name of a character set takes the font that Windows draws for it.
func TestRunLines(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\deff0{\fonttbl{\f0 Times New Roman Cyr;}{\f1 Tahoma;}}
\pard{\f1 single}\par
\pard\sl480\slmult1{\f1 double}\line\par
\pard\sl-300{\f1 exact}\line\par
\pard{\f1 more}{\fs20 x}\par}`))
	for _, want := range []string{
		`<p style="font-family: &quot;Tahoma&quot;, serif; font-size: 12pt; line-height: 1.207; -ivy-line-multiple: 1"><span style="font-family: &quot;Tahoma&quot;, serif; font-size: 12pt">single`,
		`<p style="font-family: &quot;Times New Roman&quot;, serif; font-size: 12pt; line-height: 2.2998;`,
		`font-size: 12pt; line-height: 2.4140">double`,
		`font-size: 12pt">exact`,
		`<p style="font-family: &quot;Tahoma&quot;, serif; font-size: 12pt; line-height: 1.207;`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if strings.Contains(html, lineMarkSep) {
		t.Errorf("expected no mark of a line in the xhtml:\n%s", html)
	}
}

// TestShapeGeometry checks that a shape without a picture and a text draws
// its rectangle or its line on the page, as the frames of the tables of
// libreoffice/rtf/tdf133437.rtf, and that a line of no width gets the
// width of its line. A shape of another type draws nothing.
func TestShapeGeometry(t *testing.T) {
	d, err := Open(t.Context(), bytes.NewReader([]byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
\pard a{\shp{\*\shpinst\shpleft840\shptop2720\shpright11220\shpbottom3280\shpbxpage\shpbypage\shpwr3\shpwrk0\shpfblwtxt1{\sp{\sn shapeType}{\sv 1}}{\sp{\sn fFilled}{\sv 0}}}}
{\shp{\*\shpinst\shpleft1840\shptop2720\shpright1840\shpbottom3280\shpbxpage\shpbypage\shpwr3\shpwrk0\shpfblwtxt1{\sp{\sn shapeType}{\sv 20}}}}
{\shp{\*\shpinst\shpleft0\shptop0\shpright100\shpbottom100\shpbxpage\shpbypage\shpwr3{\sp{\sn shapeType}{\sv 136}}}}\par}`)))
	if err != nil {
		t.Fatal(err)
	}
	src, err := d.source(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	html, err := fs.ReadFile(src.FS, documentName)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(html), `<img src="media/`); n != 2 {
		t.Fatalf("expected the images of 2 shapes, got %d:\n%s", n, html)
	}
	for name, want := range map[string]string{
		"media/1.svg": `<rect x="0.38" y="0.38" width="518.25" height="27.25" fill="none" stroke="#000000" stroke-width="0.75"/>`,
		"media/2.svg": `<line x1="0.38" y1="0" x2="0.38" y2="28" fill="none" stroke="#000000" stroke-width="0.75"/>`,
	} {
		svg, err := fs.ReadFile(src.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), want) {
			t.Errorf("expected %q in %s:\n%s", want, name, svg)
		}
	}
}

// TestLongWord checks that a word longer than its line breaks at a
// character, as Word breaks it.
func TestLongWord(t *testing.T) {
	if !strings.Contains(styleSheet, "overflow-wrap: break-word") {
		t.Errorf("expected the paragraphs to break a long word:\n%s", styleSheet)
	}
}

// TestTableIndent checks that a row without \trleft takes its left edge
// from \tblind less the padding of its cells, as the table of the footer
// of libreoffice/rtf/tdf153195.rtf, and that \trleft comes first.
func TestTableIndent(t *testing.T) {
	for _, tt := range []struct {
		row, want string
	}{
		{`\trowd\trpaddl108\tblind-1134\tblindtype3\cellx3266`, "margin-left: -62.1pt"},
		{`\trowd\trleft-500\trpaddl108\tblind-1134\tblindtype3\cellx3266`, "margin-left: -25pt"},
		{`\trowd\trgaph70\tblind720\tblindtype3\cellx3266`, "margin-left: 32.5pt"},
	} {
		html, _ := convertHTML(t, []byte(`{\rtf1\ansi `+tt.row+`\pard\intbl a\cell\row\pard b\par}`))
		if !strings.Contains(html, tt.want) {
			t.Errorf("%s: expected %q in the xhtml:\n%s", tt.row, tt.want, html)
		}
	}
}

// TestWindowsLineRatios checks that a font of Windows that documents use
// besides the fonts of Office, such as Arial Black, has the height of its
// lines in Word.
func TestWindowsLineRatios(t *testing.T) {
	for name, want := range map[string]float64{"arial black": 1.4102, "georgia": 1.1362, "segoe ui": 1.3301} {
		if got := lineRatios[name]; got != want {
			t.Errorf("%s: got the line ratio %g, want %g", name, got, want)
		}
	}
}

// TestBorderLines checks that the borders thin-thick and thick-thin of a
// paragraph and of a cell have the width of their lines, and the lines of
// Word, from the outside in, as the PDF files of Word of all-gaps-word.rtf
// draw them (D99).
func TestBorderLines(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
\pard\brdrt\brdrtnthsg\brdrw60 a\par
\trowd\clbrdrt\brdrthtnlg\brdrw60\cellx2000\pard\intbl b\cell\row
\pard c\par}`))
	for _, want := range []string{
		"border-top: 4.5pt double black",
		"-ivy-border-top-lines: 3pt 0.75pt 0.75pt",
		"border-top: 5.25pt double black",
		"-ivy-border-top-lines: 0.75pt 3pt 1.5pt",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}

// TestRowWithoutTableStyle checks that the paragraphs of the cells of a row
// whose definition holds \tsrowd take the spacing of the style Normal, also
// in an empty cell, as Word draws the footer table of
// libreoffice/rtf/tdf153195.rtf, and those of a row with a table style do
// not.
func TestRowWithoutTableStyle(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Calibri;}}
{\stylesheet{\ql\sa160\sl259\slmult1 Normal;}{\*\ts15\tsrowd\ql Table Grid;}}
\trowd\ts15\tsrowd\cellx2000\cellx4000\pard\plain\intbl\yts15 a\cell \cell\row
\trowd\ts15\cellx2000\pard\plain\intbl\yts15 b\cell\row
\pard c\par}`))
	cells := strings.Split(html, "<td")[1:]
	if len(cells) != 3 {
		t.Fatalf("got %d cells, want 3:\n%s", len(cells), html)
	}
	for i, want := range []bool{true, true, false} {
		if got := strings.Contains(cells[i], "margin-bottom: 8pt"); got != want {
			t.Errorf("cell %d: got the spacing of Normal %t, want %t:\n%s", i, got, want, cells[i])
		}
	}
}

// TestEndOfFile checks that the text after the group of the file is left
// out, as Word and LibreOffice leave out the copies of the end of
// libreoffice/rtf/forcepoint102.rtf after its last brace.
func TestEndOfFile(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}\pard a\par}b\par}{c\par}`))
	if !strings.Contains(html, ">a</span>") || strings.Contains(html, ">b") || strings.Contains(html, ">c") {
		t.Errorf("expected only the text of the group of the file:\n%s", html)
	}
}

// TestStyleSheetText checks that the style sheet shows none of its groups,
// also a shape, a field or a group that an unknown destination leaves out,
// as RTF 1.9.1 has no text in the style sheet. The style sheet of
// libreoffice/rtf/uxtsorel.rtf holds the shapes of the whole document.
func TestStyleSheetText(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
{\stylesheet{\s0 Normal;}{\shp{\*\shpinst\shpleft0\shptop0\shpright3000\shpbottom1000{\sp{\sn shapeType}{\sv 202}}{\shptxt box\par}}}
{\field{\*\fldinst PAGE}{\fldrslt 1}}{\*\unknown{\shp{\*\shpinst{\shptxt skipped\par}}}}}
\pard body\par}`))
	for _, bad := range []string{"box", "skipped", `class="pg"`} {
		if strings.Contains(html, bad) {
			t.Errorf("expected no %q in the xhtml:\n%s", bad, html)
		}
	}
	if !strings.Contains(html, ">body</span>") {
		t.Errorf("expected the body:\n%s", html)
	}
}

// TestRowSplitHeight checks that a row of a least height, a positive
// \trrh, gives -ivy-row-split: height, so that the part of the row on the
// next page keeps the height of the row, and that an exact row does not.
func TestRowSplitHeight(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}
\trowd\trrh400\cellx2000\pard\intbl a\cell\row
\trowd\trrh-400\cellx2000\pard\intbl b\cell\row
\pard c\par}`))
	rows := strings.Split(html, "<tr")[1:]
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2:\n%s", len(rows), html)
	}
	for i, want := range []bool{true, false} {
		row, _, _ := strings.Cut(rows[i], ">")
		if got := strings.Contains(row, "-ivy-row-split: height"); got != want || !strings.Contains(row, "height: 20pt") {
			t.Errorf("row %d: got -ivy-row-split %t, want %t:\n%s", i, got, want, row)
		}
	}
}

// TestContinuousSection checks that a continuous section (\sbknone) stays
// on the page of the section before, with its own name for the pages that
// it starts and its own left margin, and that the section after it, which
// breaks the page, takes its own page.
func TestContinuousSection(t *testing.T) {
	src := `{\rtf1\ansi\margl1440\margr1440 One\par\sect\sectd\sbknone\cols2\margl2880 Two\par\sect\sectd Three\par}`
	html, sheet := convertHTML(t, []byte(src))
	for _, want := range []string{
		`<div class="section" style="page: s1">`,
		`<div class="section" style="page: s1; -ivy-later-page: s2; margin-left: 72pt; columns: 2;`,
		`<div class="section" style="page: s3; break-before: page">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected the xhtml to hold %q, got %s", want, html)
		}
	}
	// the pages that the section starts keep the left margin of the page
	// of the section before, as its element gives its own margin
	if !strings.Contains(sheet, "@page s2 { size: 612pt 792pt; margin: 72pt 72pt 72pt 72pt;") {
		t.Errorf("expected the rules of the pages of the continuous section, got %s", sheet)
	}
}

// TestSectAfterPar checks that a \sect right after a \par writes no empty
// paragraph, as Word 2024 on the Windows VM shows no line for it, and that
// a \sect after an empty paragraph keeps that paragraph.
func TestSectAfterPar(t *testing.T) {
	src := `{\rtf1\ansi One\par\sect\sectd\sbknone Two\par\par\sect\sectd\sbknone Three\sect\sectd\sbknone Four\par}`
	html, _ := convertHTML(t, []byte(src))
	if n := strings.Count(html, "<p "); n != 5 {
		t.Errorf("expected 5 paragraphs, with one empty, got %d:\n%s", n, html)
	}
}

// TestContinuousSectionBorders checks that the pages that a continuous
// section starts show the borders of its pages, and that the page of the
// section before keeps its own.
func TestContinuousSectionBorders(t *testing.T) {
	src := `{\rtf1\ansi One\par\sect\sectd\sbknone\pgbrdrt\brdrs\brdrw20\brsp480 Two\par}`
	html, sheet := convertHTML(t, []byte(src))
	if !strings.Contains(html, `<div style="position: running(pb2)">`) {
		t.Errorf("expected the running element of the borders of the section, got %s", html)
	}
	before, after, ok := strings.Cut(sheet, "@page s2 {")
	if !ok || !strings.Contains(after, "element(pb2)") {
		t.Errorf("expected the borders on the pages of the continuous section, got %s", sheet)
	}
	if strings.Contains(before, "element(pb2)") {
		t.Errorf("expected no borders on the page of the section before, got %s", sheet)
	}
}

// TestRowTopPadding checks that every cell of a row takes the largest top
// padding of the row, as Word 2024 on the Windows VM puts the text of every
// cell below it. \clpadl is the top padding in Word.
func TestRowTopPadding(t *testing.T) {
	src := `{\rtf1\ansi\trowd\clpadl720\clpadfl3\cellx2000\clpadl100\clpadfl3\cellx4000\pard\intbl Left\cell Right\cell\row}`
	html, _ := convertHTML(t, []byte(src))
	if n := strings.Count(html, "padding-top: 36pt"); n != 2 {
		t.Errorf("expected 2 cells with a top padding of 36 points, got %d:\n%s", n, html)
	}
}

// TestRowBottomPadding checks that every cell of a row takes the largest
// bottom padding of the row, of a cell or of the row, as Word 2024 on the
// Windows VM keeps it below the text of a cell aligned to the bottom, and
// that a cell that merges down keeps its own.
func TestRowBottomPadding(t *testing.T) {
	src := `{\rtf1\ansi\trowd\trpaddb200\trpaddfb3\clpadb720\clpadfb3\cellx2000\clvertalb\cellx4000\clvmgf\cellx6000` +
		`\pard\intbl Left\cell Right\cell Down\cell\row` +
		`\trowd\cellx2000\cellx4000\clvmrg\cellx6000\pard\intbl A\cell B\cell\cell\row}`
	html, _ := convertHTML(t, []byte(src))
	if n := strings.Count(html, "padding-bottom: 36pt"); n != 2 {
		t.Errorf("expected 2 cells with a bottom padding of 36 points, got %d:\n%s", n, html)
	}
	if n := strings.Count(html, "padding-bottom: 10pt"); n != 1 {
		t.Errorf("expected the cell that merges down to keep the bottom padding of the row, got %d:\n%s", n, html)
	}
}

// TestRowTopPaddingOverRow checks that the top padding of the cells comes
// over the top padding of the row, so that cells of a top padding of 0 in
// a row of another top padding keep 0, as in libreoffice/rtf/165717.rtf.
func TestRowTopPaddingOverRow(t *testing.T) {
	src := `{\rtf1\ansi\trowd\trpaddt200\trpaddft3\clpadl0\clpadfl3\cellx2000\clpadl0\clpadfl3\cellx4000\pard\intbl Left\cell Right\cell\row}`
	html, _ := convertHTML(t, []byte(src))
	if strings.Contains(html, "padding-top: 10pt") {
		t.Errorf("expected no top padding of the row in the cells:\n%s", html)
	}
}

// TestHeaderTextBox checks that a text box without wrap in a header, from
// its paragraph, is out of the flow, as Word puts the text box of the
// header of libreoffice/rtf/tdf107413.rtf above the text of the header and
// not before it.
func TestHeaderTextBox(t *testing.T) {
	src := `{\rtf1\ansi{\header\pard {\shp{\*\shpinst\shpleft0\shptop100\shpright2000\shpbottom1000\shpbxcolumn\shpbypara\shpwr3` +
		`{\shptxt\pard Box\par}}}Head\par}\pard Body\par}`
	html, _ := convertHTML(t, []byte(src))
	_, header, _ := strings.Cut(html, "running(hf1)")
	before, _, ok := strings.Cut(header, "Box")
	if !ok || !strings.Contains(before, "position: absolute") || strings.Contains(before, "Head") {
		t.Errorf("expected the text box out of the flow of the header:\n%s", html)
	}
}

// TestParagraphShapeSpaceBefore checks that a shape at a place from its
// paragraph is placed from the top of the paragraph, above its spacing
// before, as Word places it.
func TestParagraphShapeSpaceBefore(t *testing.T) {
	for _, tt := range []struct {
		wr, want string
	}{
		{`\shpwr3`, "margin-top: -24pt"},
		{`\shpwr2`, "-ivy-float-position: block -24pt"},
	} {
		src := `{\rtf1\ansi\pard\sb480 {\shp{\*\shpinst\shpleft0\shptop0\shpright2000\shpbottom720\shpbxcolumn\shpbypara` + tt.wr +
			`{\sp{\sn shapeType}{\sv 1}}{\sp{\sn fillColor}{\sv 255}}{\sp{\sn fFilled}{\sv 1}}}}\par\pard Body\par}`
		html, _ := convertHTML(t, []byte(src))
		if !strings.Contains(html, tt.want) {
			t.Errorf("%s: expected %q in the xhtml:\n%s", tt.wr, tt.want, html)
		}
	}
}
