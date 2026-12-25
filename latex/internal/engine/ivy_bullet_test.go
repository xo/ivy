package engine

import (
	"strings"
	"testing"
)

// TestIvyTextBullet makes sure that \textbullet, the label of itemize in
// the standard classes, is as wide as the bullet of TS1 in pdfLaTeX, and
// not as wide as the bullet of Latin Modern (item 10 of "Found by the
// review of LaTeX").
func TestIvyTextBullet(t *testing.T) {
	t.Parallel()
	doc := ivyCompile(t, `\documentclass{article}\begin{document}
\setbox0\hbox{\textbullet}A\the\wd0
\end{document}`, latinModern(t))
	if text := glyphText(drawGlyphs(t, doc, 0)); !strings.Contains(text, "A4.99878pt") {
		t.Errorf("expected a bullet 4.99878pt wide, got %q", text)
	}
}
