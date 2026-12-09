package pub

import (
	"bytes"
	"encoding/binary"

	"github.com/xo/okage/svg"
	ot "github.com/xo/okage/typesetting/font/opentype"

	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// The limits of the height of a line of single spacing of a font, for a
// size of 1, that the package takes from the font. A font outside them
// takes the line of the text body of drawingml.
const (
	minLineFactor = 0.5
	maxLineFactor = 3
)

// fontFace is a font of the part FONT as ivy draws it: the family that the
// layout finds for it, and the height of a line of single spacing of
// Publisher for a size of 1, or 0 when the face does not give it.
type fontFace struct {
	family string
	line   float64
}

// fontFaces resolves the fonts of a publication against the font database
// of the configuration, once for each font.
type fontFaces struct {
	db *svg.FontDatabase
	// faces holds the face of each font of the part FONT by its index, and
	// def the face of a run without a font. lines holds the line of each
	// family of faces.
	faces map[int]fontFace
	def   *fontFace
	lines map[string]float64
}

// face returns the face of the font f with the index i of the part FONT.
// A font that the database does not have falls back on the generic family
// of its family, such as Liberation Serif for Garamond, a roman font.
func (ff *fontFaces) face(i int, f quillFont) fontFace {
	if fc, ok := ff.faces[i]; ok {
		return fc
	}
	fc := ff.resolve(f)
	if ff.faces == nil {
		ff.faces = make(map[int]fontFace)
		ff.lines = make(map[string]float64)
	}
	ff.faces[i] = fc
	if _, ok := ff.lines[fc.family]; !ok {
		ff.lines[fc.family] = fc.line
	}
	return fc
}

// line returns the height of a line of single spacing of the family of a
// run, for a size of 1, or 0 when the family does not give it. An empty
// family is the family of a run without a font.
func (ff *fontFaces) line(family string) float64 {
	if family == "" {
		return ff.defaultFace().line
	}
	return ff.lines[family]
}

// defaultFace returns the face of a run without a font: the generic family
// sans-serif, which drawingml gives such a run.
func (ff *fontFaces) defaultFace() fontFace {
	if ff.def == nil {
		fc := ff.resolve(quillFont{family: familySwiss})
		fc.family = ""
		ff.def = &fc
	}
	return *ff.def
}

// resolve returns the face of the font f.
func (ff *fontFaces) resolve(f quillFont) fontFace {
	fc := fontFace{family: f.name}
	if ff.db == nil {
		return fc
	}
	if f.name != "" {
		if id, ok := fontdb.Find(ff.db, f.name, 400, false); ok {
			fc.line = typoLine(ff.db, id)
			return fc
		}
	}
	generic := svg.FontFamily{Kind: genericKind(f)}
	id, ok := ff.db.Query(svg.FontQuery{
		Families: []svg.FontFamily{generic},
		Weight:   400,
		Stretch:  svg.DefaultFontStretch(),
	})
	if !ok {
		return fc
	}
	if name := ff.db.FamilyName(generic); name != "" {
		fc.family = name
	}
	fc.line = typoLine(ff.db, id)
	return fc
}

// genericKind returns the generic family of CSS of the font f of the part
// FONT, from its family. Publisher does not give the family of some fonts,
// such as Garamond in poi/pub/sample-brochure.pub. Such a font takes the
// generic family of its PANOSE number in the table of D91, when the table
// holds it. Any other font takes sans-serif.
func genericKind(f quillFont) svg.FontFamilyKind {
	family := f.family
	if family == 0 {
		if p, ok := ivyfont.WindowsPanose(f.name); ok {
			switch g, _ := p.Generic(); g {
			case "serif":
				family = familyRoman
			case "monospace":
				family = familyModern
			}
		}
	}
	switch family {
	case familyRoman:
		return svg.FontFamilySerif
	case familyModern:
		return svg.FontFamilyMonospace
	}
	return svg.FontFamilySansSerif
}

// The offsets of the values of the table OS/2 and of the table head that
// typoLine reads.
const (
	os2TypoAscender  = 68
	os2TypoDescender = 70
	os2TypoLineGap   = 72
	headUnitsPerEm   = 18
)

// typoLine returns the height of a line of single spacing of Publisher for
// the face id, for a size of 1, or 0. Publisher sets the lines of a font
// at sTypoAscender - sTypoDescender + sTypoLineGap of its table OS/2. The
// references of Publisher show it: 1.059 times the size for Times New
// Roman in poi/pub/sample2-2010.pub, 1.088 for Arial and 1.070 for Georgia
// Bold in poi/pub/sample-brochure.pub. The ascent and the descent of the
// table hhea give 1.107, 1.117 and 1.136.
func typoLine(db *svg.FontDatabase, id svg.FontID) (line float64) {
	// go-text can panic on a malformed font (D5, D18).
	defer func() {
		if recover() != nil {
			line = 0
		}
	}()
	data, index, ok := db.FaceData(id)
	if !ok {
		return 0
	}
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil || int(index) >= len(loaders) {
		return 0
	}
	os2, err := loaders[index].RawTable(ot.MustNewTag("OS/2"))
	if err != nil || len(os2) < os2TypoLineGap+2 {
		return 0
	}
	head, err := loaders[index].RawTable(ot.MustNewTag("head"))
	if err != nil || len(head) < headUnitsPerEm+2 {
		return 0
	}
	upem := float64(binary.BigEndian.Uint16(head[headUnitsPerEm:]))
	ascent := float64(int16(binary.BigEndian.Uint16(os2[os2TypoAscender:])))
	descent := float64(int16(binary.BigEndian.Uint16(os2[os2TypoDescender:])))
	gap := float64(int16(binary.BigEndian.Uint16(os2[os2TypoLineGap:])))
	if upem <= 0 {
		return 0
	}
	line = (ascent - descent + max(gap, 0)) / upem
	if line < minLineFactor || line > maxLineFactor {
		return 0
	}
	return line
}
