package rtf

import (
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

// TestRunLines checks that a run of a font with taller lines than the font
// of the mark of its paragraph has the height of a line of its own font,
// times the multiple of the spacing, and that lines of a height in points
// leave it out, as in libreoffice/rtf/tdf108947.rtf. A font of the name
// of a character set takes the font that Windows draws for it.
func TestRunLines(t *testing.T) {
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi\deff0{\fonttbl{\f0 Times New Roman Cyr;}{\f1 Tahoma;}}
\pard{\f1 single}\par
\pard\sl480\slmult1{\f1 double}\par
\pard\sl-300{\f1 exact}\par}`))
	for _, want := range []string{
		`font-family: &quot;Times New Roman&quot;`,
		`font-size: 12pt; line-height: 1.2070">single`,
		`font-size: 12pt; line-height: 2.4140">double`,
		`font-size: 12pt">exact`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in the xhtml:\n%s", want, html)
		}
	}
	if strings.Contains(html, lineMarkSep) {
		t.Errorf("expected no mark of a line in the xhtml:\n%s", html)
	}
}
