// This file is not a port. It tests the families whose names end in the
// name of a width, such as DejaVu Sans Condensed (D114).

package layout

import (
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

// TestStretchFamily checks that DejaVu Sans Condensed takes the condensed
// faces of DejaVu Sans of the module github.com/xo/ivy/fonts, which okage
// knows by the family DejaVu Sans only, and that its text is narrower than
// the text of DejaVu Sans.
func TestStretchFamily(t *testing.T) {
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	fc := NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
	const text = "LibreOffice draws DejaVu Sans Condensed"
	condensed := narrowRuns(t, fc, "DejaVu Sans Condensed", text)
	normal := narrowRuns(t, fc, "DejaVu Sans", text)
	if len(condensed) == 0 || len(normal) == 0 {
		t.Fatal("no glyphs")
	}
	for name, runs := range map[string][]GlyphRun{"DejaVuSansCondensed": condensed, "DejaVuSans": normal} {
		face, ok := db.Face(runs[0].Font)
		if !ok {
			t.Fatalf("%s: no face %d", name, runs[0].Font)
		}
		if face.PostScriptName != name {
			t.Errorf("expected %s, got %s", name, face.PostScriptName)
		}
	}
	if w, nw := runsWidth(condensed), runsWidth(normal); w >= nw {
		t.Errorf("expected DejaVu Sans Condensed narrower than DejaVu Sans, got %g and %g", w, nw)
	}
}
