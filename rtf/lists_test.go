package rtf

import (
	"strings"
	"testing"
)

// TestListNumbers checks that a paragraph of a list takes its number from
// the list table, as Word does, and not from \listtext, as in the files
// libreoffice/rtf/cjklist*.rtf. A level starts again after the level above
// it, \listoverridestartat starts a list again, and a paragraph without
// \listtext gets its bullet with the font of its level.
func TestListNumbers(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\ansicpg950\deff0{\fonttbl{\f0 Calibri;}{\f1\fcharset136 PMingLiU;}{\f3\fcharset2 Symbol;}}
{\*\listtable{\list\listtemplateid1
{\listlevel\levelnfc24\levelnfcn24\leveljc0\levelfollow0\levelstartat1{\leveltext\'02\'00.;}{\levelnumbers\'01;}\fi-480\li480}
{\listlevel\levelnfc0\levelnfcn0\leveljc0\levelfollow1\levelstartat1{\leveltext\'04\'00-\'01);}{\levelnumbers\'01\'03;}}
\listid10}
{\list\listtemplateid2{\listlevel\levelnfc23\levelfollow0{\leveltext\'01\u-3913 ?;}\f3}\listid20}
{\list\listtemplateid3{\listlevel\levelnfc16\levelfollow2\levelstartat1{\leveltext\'01\'00;}}\listid30}}
{\*\listoverridetable{\listoverride\listid10\listoverridecount0\ls1}{\listoverride\listid20\listoverridecount0\ls2}
{\listoverride\listid30\listoverridecount1{\lfolevel\listoverridestartat\levelstartat10}\ls3}}
{\listtext\f1 \'a4\'40.\tab}\pard\fi-480\li480\ls1 a\par
{\listtext\f1 \'a4\'47.\tab}\pard\fi-480\li480\ls1 b\par
\pard\ls1\ilvl1 c\par
\pard\ls1\ilvl0 d\par
\pard\ls1\ilvl1 e\par
\pard\ls2 f\par
\pard\ls3 g\par
\pard\ls0 h\par}`))
	for _, want := range []string{
		// The number of PMingLiU has the line of Microsoft JhengHei, which
		// Word draws for it (D111).
		`PMingLiU&quot;, serif; font-size: 12pt; line-height: 1.7291; -ivy-line-multiple: 1 center">가.</span>	<span`,
		`">나.</span>	<span`,
		`">나-1)</span> <span`,
		`">다.</span>	<span`,
		`">다-1)</span> <span`,
		`Symbol&quot;, serif; font-size: 12pt">•</span>	<span`,
		`">壱拾</span><span`,
		`12pt">h</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if strings.Contains(html, "一") {
		t.Errorf("expected no number of \\listtext:\n%s", html)
	}
}

// TestLineGrid checks that the lines of a section with a grid of lines
// snap to it, as Word draws libreoffice/rtf/cjklist16.rtf: a line of
// single spacing takes as many lines of the grid as its tallest run needs
// (-ivy-line-grid), and a line of a multiple spacing takes as many as its
// font needs, times the multiple. A paragraph with \nosnaplinegrid, and a
// section without \sectspecifyl, keep their lines.
func TestLineGrid(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\deff0{\fonttbl{\f0 Calibri;}}
\sectd\sectlinegrid360\sectspecifyl
\pard a\par
\pard\fs48 b\par
\pard\plain\sl480\slmult1 c\par
\pard\nosnaplinegrid d\par
\sect\sectd\sectlinegrid360 e\par}`))
	paras := strings.Split(html, "<p ")[1:]
	if len(paras) != 6 {
		t.Fatalf("got %d paragraphs, want 6:\n%s", len(paras), html)
	}
	// the paragraph that \sect ends is empty
	paras = append(paras[:4], paras[5])
	for i, want := range []string{
		"line-height: 1.2207; -ivy-line-grid: 18pt",
		"line-height: 1.2207; -ivy-line-grid: 18pt",
		"line-height: 36pt; -ivy-line-rule: exact; -ivy-line-multiple: 2",
		"line-height: 1.22",
		"line-height: 1.22",
	} {
		if !strings.Contains(paras[i], want) {
			t.Errorf("paragraph %d: expected %q in\n%s", i, want, paras[i])
		}
	}
}

// TestEastAsianFontName checks that the name of a font of a code page of
// East Asia decodes in that code page, and that the text of 新細明體 takes
// the line of PMingLiU-ExtB, 1.3, as Word gives it, where its Hangul takes
// the line of Malgun Gothic (libreoffice/rtf/cjklist16.rtf and
// cjklist24.rtf).
func TestEastAsianFontName(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\ansicpg950\deff0{\fonttbl{\f0 Calibri;}`+
		`{\f1\fcharset136 \'b7\'73\'b2\'d3\'a9\'fa\'c5\'e9{\*\falt PMingLiU};}}
\pard {\f1\uc1≷7?}x\par
\pard {\f1\uc1\u-21504?}x\par}`))
	paras := strings.Split(html, "<p ")[1:]
	if len(paras) != 2 {
		t.Fatalf("got %d paragraphs, want 2:\n%s", len(paras), html)
	}
	for i, want := range []string{"line-height: 1.3000", "line-height: 1.7291"} {
		if !strings.Contains(paras[i], `font-family: &quot;新細明體&quot;`) || !strings.Contains(paras[i], want) {
			t.Errorf("paragraph %d: expected 新細明體 and %q in\n%s", i, want, paras[i])
		}
	}
}

// TestDefaultTab checks that \deftab gives the distance of the default tab
// stops, which the tab after a number wider than its hanging indent goes
// to, as in libreoffice/rtf/cjklist16.rtf.
func TestDefaultTab(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\deftab480{\fonttbl{\f0 Arial;}}\pard a\par}`))
	if !strings.Contains(html, "tab-size: 24pt") {
		t.Errorf("expected the default stops of 24 points:\n%s", html)
	}
}

// TestListOverrideFormat checks that a level of an override with
// \listoverrideformat takes the format of its \listlevel, and with
// \listoverridestartat its first number, and that the other levels and
// the other overrides of the list keep the format of the list table.
func TestListOverrideFormat(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\deff0{\fonttbl{\f0 Calibri;}}
{\*\listtable{\list\listtemplateid1
{\listlevel\levelnfc0\levelfollow1\levelstartat1{\leveltext\'02\'00.;}{\levelnumbers\'01;}}
{\listlevel\levelnfc4\levelfollow1\levelstartat1{\leveltext\'02\'01);}{\levelnumbers\'01;}}
\listid10}}
{\*\listoverridetable{\listoverride\listid10\listoverridecount0\ls1}
{\listoverride\listid10\listoverridecount1{\lfolevel\listoverridestartat\listoverrideformat
{\listlevel\levelnfc1\levelfollow1\levelstartat4{\leveltext\'03(\'00);}{\levelnumbers\'02;}}}\ls2}}
\pard\ls1 a\par
\pard\ls2 b\par
\pard\ls2 c\par
\pard\ls2\ilvl1 d\par}`))
	for _, want := range []string{
		`">1.</span> <span`,
		`">(IV)</span> <span`,
		`">(V)</span> <span`,
		`">a)</span> <span`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
}
