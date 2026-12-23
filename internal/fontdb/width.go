package fontdb

import (
	"sync"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/font"
)

// maxWidthScale is the largest scale of the width that WidthScale gives
// below 1. A face that is less than 3 percent wider than the font that it
// draws keeps its width (D111).
const maxWidthScale = 0.97

// maxAverageWidths bounds the faces whose average width averageWidth
// keeps. A face past the bound is measured again on each call.
const maxAverageWidths = 256

// averageWidths holds the average width of each face that averageWidth
// measured, in ems, by the key of its source, or 0 for a face without one.
var averageWidths = struct {
	sync.Mutex
	m map[font.SourceKey]float64
}{m: map[font.SourceKey]float64{}}

// WidthScale returns the scale of the width that the face id of db draws
// the font family with, when db does not hold that family (D111). It is
// the average width of the family in the table of the fonts of Windows
// (font.WindowsMetricsOf) over the average width of the regular face of
// the family of id (font.AverageWidth), when that share is less than 0.97.
// For a font whose name gives a bold weight or the italic style
// (font.NameStyle), the bold or italic face of id takes the place of the
// regular face, when ivy draws id bold or italic (D114). The bold face also
// takes its place for a bold text of a font without a bold face
// (font.WindowsRegularOnly).
// It is 1 otherwise, because ivy does not make a face wider.
//
// WidthScale also returns 1 for a family that the table does not hold, for
// a family whose substitute (font.Substitute) or alias (Alias) has the
// widths of the font, for a family with a narrow substitute
// (font.NarrowSubstitute), which has a scale of its own (D110), and when
// id is a face of the family itself. The scale applies to the advances and
// to the outlines of the glyphs, and not to their height.
func WidthScale(db *svg.FontDatabase, id svg.FontKey, family string) float64 {
	m, ok := font.WindowsMetricsOf(family)
	if !ok || m.Width == 0 || m.UnitsPerEm == 0 {
		return 1
	}
	if _, ok := font.Substitute(family); ok {
		return 1
	}
	if _, ok := Alias(family); ok {
		return 1
	}
	if _, _, ok := font.NarrowSubstitute(family); ok {
		return 1
	}
	face, ok := db.Face(id)
	if !ok {
		return 1
	}
	key := familyKey(family)
	for _, f := range face.Families {
		if familyKey(f.Name) == key {
			return 1
		}
	}
	// The table holds the regular face of the font, so the regular face of
	// the family of id gives the scale of each of its faces. A font whose
	// name gives a bold weight or the italic style, such as Franklin Gothic
	// Demi Cond, which Publisher files draw bold, takes the face that ivy
	// draws for it (D114). So does a bold text of a font without a bold
	// face, such as Franklin Gothic Book, which Office and ivy draw with a
	// synthetic bold.
	bold, italic := font.NameStyle(family)
	weight := uint16(400)
	if bold || (face.Weight >= 600 && font.WindowsRegularOnly(family)) {
		weight = face.Weight
	}
	if base, ok := Styled(db, id, weight, italic && face.Style != svg.FontStyleNormal); ok {
		id = base
	}
	avg, ok := averageWidth(db, id)
	if !ok {
		return 1
	}
	if s := float64(m.Width) / float64(m.UnitsPerEm) / avg; s > 0 && s < maxWidthScale {
		return s
	}
	return 1
}

// averageWidth returns the average width of the face id of db, in ems, as
// font.AverageWidth gives it, and true. It returns false when the face
// lacks a glyph of the average, or when db cannot parse it. It measures
// each face once.
func averageWidth(db *svg.FontDatabase, id svg.FontKey) (float64, bool) {
	src, cached := Source(db, id, nil)
	key := src.Key()
	if cached {
		averageWidths.Lock()
		w, ok := averageWidths.m[key]
		averageWidths.Unlock()
		if ok {
			return w, w > 0
		}
	}
	w := 0.0
	if f := NewFace(db, id, nil); f != nil {
		avg, ok := font.AverageWidth(func(r rune) (float64, bool) {
			g, ok := f.Glyph(r)
			if !ok || g == 0 {
				return 0, false
			}
			return float64(f.Advance(g)), true
		})
		if ok && avg > 0 {
			w = avg
		}
	}
	if cached {
		averageWidths.Lock()
		if len(averageWidths.m) < maxAverageWidths {
			averageWidths.m[key] = w
		}
		averageWidths.Unlock()
	}
	return w, w > 0
}
