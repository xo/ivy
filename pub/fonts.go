package pub

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"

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

// fontFace is a font of the part FONT as ivy draws it: its family, and the
// height of a line of single spacing of Publisher for a size of 1, or 0
// when the face does not give it. generic is the generic family of CSS
// that draws a font that ivy lacks, such as serif, or "" for a font that
// ivy has. The layout draws such a font with the face of its generic
// family, at the width of the font when the table of the fonts of Windows
// holds it (D111). avg is the average width of its characters for a size
// of 1, or 0. bold reports a font that ivy lacks and whose name gives a
// bold weight, such as Franklin Gothic Demi Cond, which ivy draws with the
// bold face of its generic family.
type fontFace struct {
	family  string
	generic string
	line    float64
	avg     float64
	bold    bool
}

// fontFaces resolves the fonts of a publication against the font database
// of the configuration, once for each font.
type fontFaces struct {
	db *svg.FontDatabase
	// faces holds the face of each font of the part FONT by its index, and
	// def the face of a run without a font.
	faces map[int]fontFace
	def   *fontFace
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
	}
	ff.faces[i] = fc
	return fc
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
			fc.line, fc.avg = fontMetrics(ff.db, id, false)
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
	fc.generic = genericNames[generic.Kind]
	fc.bold = boldName(f.name)
	if m, ok := ivyfont.WindowsMetricsOf(f.name); ok {
		// the table OS/2 of the font of Windows (D111)
		if line, avg, ok := windowsMetrics(m); ok {
			fc.line, fc.avg = line, avg
			if avg == 0 {
				_, fc.avg = fontMetrics(ff.db, id, true)
			}
			return fc
		}
	}
	// ivy does not know the table OS/2 of another font that it lacks. Most
	// fonts of the corpus have the version 1, so Publisher sets their lines
	// at their Windows metrics.
	fc.line, fc.avg = fontMetrics(ff.db, id, f.name != "")
	return fc
}

// genericNames are the names of CSS of the generic families of
// genericKind.
var genericNames = map[svg.FontFamilyKind]string{
	svg.FontFamilySerif:     "serif",
	svg.FontFamilySansSerif: "sans-serif",
	svg.FontFamilyMonospace: "monospace",
}

// windowsMetrics returns the height of a line of single spacing of
// Publisher and the average width of the characters of the font of
// Windows with the metrics m, for a size of 1, as fontMetrics reads them
// from a font, and true. The average width is 0 when the table OS/2 of the
// font has the version 3 or later, whose xAvgCharWidth is the average of
// all its glyphs, and not the average of m. It returns false when m gives
// no line within the limits.
//
// The table gives the lines that the references of Publisher show: 1.160
// times the size for Gill Sans MT in poi/pub/sample-brochure.pub, 1.134
// for Franklin Gothic Book in poi/pub/sample-newsletter.pub and 1.125 for
// Garamond in poi/pub/60685.pub, of the version 1, and 1.070 for Georgia,
// of the version 3.
func windowsMetrics(m ivyfont.WindowsMetrics) (line, avg float64, ok bool) {
	upem := float64(m.UnitsPerEm)
	if upem <= 0 {
		return 0, 0, false
	}
	if m.Version >= 2 || m.UseTypo {
		line = (float64(m.TypoAscender) - float64(m.TypoDescender) + max(float64(m.TypoLineGap), 0)) / upem
	} else {
		line = (float64(m.WinAscent) + float64(m.WinDescent)) / upem
	}
	if line < minLineFactor || line > maxLineFactor {
		return 0, 0, false
	}
	if m.Version < 3 {
		avg = float64(m.Width) / upem
	}
	return line, avg, true
}

// boldWeights are the words of the name of a font that give a weight of 600
// or more, in lower case.
var boldWeights = []string{"demi", "demibold", "semibold", "bold", "extrabold", "ultrabold", "heavy", "black"}

// boldName reports whether a word of the font name gives a bold weight,
// such as Demi in Franklin Gothic Demi Cond or Heavy in Franklin Gothic
// Heavy.
func boldName(name string) bool {
	for w := range strings.FieldsSeq(strings.ToLower(name)) {
		if slices.Contains(boldWeights, w) {
			return true
		}
	}
	return false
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
// fontMetrics reads.
const (
	os2Version       = 0
	os2AvgCharWidth  = 2
	os2TypoAscender  = 68
	os2TypoDescender = 70
	os2TypoLineGap   = 72
	os2WinAscent     = 74
	os2WinDescent    = 76
	headUnitsPerEm   = 18
)

// fontMetrics returns the height of a line of single spacing of Publisher
// for the face id and the average width of its characters, for a size of
// 1, or 0 for each value that the face does not give.
//
// Publisher sets the lines of a font whose table OS/2 has the version 2 or
// later at sTypoAscender - sTypoDescender + sTypoLineGap. The references
// of Publisher show it: 1.059 times the size for Times New Roman in
// poi/pub/sample2-2010.pub, 1.088 for Arial and 1.070 for Georgia Bold in
// poi/pub/sample-brochure.pub. The ascent and the descent of the table
// hhea give 1.107, 1.117 and 1.136. Publisher sets the lines of a font
// whose table OS/2 has the version 0 or 1 at usWinAscent + usWinDescent:
// 1.160 for Gill Sans MT in poi/pub/sample-brochure.pub, 1.134 for
// Franklin Gothic Book in poi/pub/sample-newsletter.pub and 1.125 for
// Garamond in poi/pub/60685.pub. The typographic values of these fonts
// give 1.070. When win is set, fontMetrics takes the Windows metrics for
// any version.
func fontMetrics(db *svg.FontDatabase, id svg.FontKey, win bool) (line, avg float64) {
	// go-text can panic on a malformed font (D5, D18).
	defer func() {
		if recover() != nil {
			line, avg = 0, 0
		}
	}()
	fd, ok := db.Load(id)
	data, index := fd.Data, fd.Index
	if !ok {
		return 0, 0
	}
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil || int(index) >= len(loaders) {
		return 0, 0
	}
	os2, err := loaders[index].RawTable(ot.MustNewTag("OS/2"))
	if err != nil || len(os2) < os2WinDescent+2 {
		return 0, 0
	}
	head, err := loaders[index].RawTable(ot.MustNewTag("head"))
	if err != nil || len(head) < headUnitsPerEm+2 {
		return 0, 0
	}
	upem := float64(binary.BigEndian.Uint16(head[headUnitsPerEm:]))
	if upem <= 0 {
		return 0, 0
	}
	if win || binary.BigEndian.Uint16(os2[os2Version:]) < 2 {
		ascent := float64(binary.BigEndian.Uint16(os2[os2WinAscent:]))
		descent := float64(binary.BigEndian.Uint16(os2[os2WinDescent:]))
		line = (ascent + descent) / upem
	} else {
		ascent := float64(int16(binary.BigEndian.Uint16(os2[os2TypoAscender:])))
		descent := float64(int16(binary.BigEndian.Uint16(os2[os2TypoDescender:])))
		gap := float64(int16(binary.BigEndian.Uint16(os2[os2TypoLineGap:])))
		line = (ascent - descent + max(gap, 0)) / upem
	}
	avg = float64(int16(binary.BigEndian.Uint16(os2[os2AvgCharWidth:]))) / upem
	if avg <= 0 || avg > 2 {
		avg = 0
	}
	if line < minLineFactor || line > maxLineFactor {
		line = 0
	}
	return line, avg
}
