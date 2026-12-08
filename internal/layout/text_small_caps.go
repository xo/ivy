// This file is not a port. It draws the small capitals of a face that has
// none as smaller capitals, as CSS Fonts 4, 6.5 asks: "If a given font
// does not include small capital glyphs, user agents should synthesize
// them". Upstream gets them from Pango.

package layout

import (
	"strings"
	"unicode"

	ot "github.com/xo/okage/typesetting/font/opentype"
)

// smallCapsScale is the size of a synthetic small capital, for a size of 1
// of the text. LibreOffice draws its small capitals at 80 percent of the
// size of the text.
const smallCapsScale = 0.8

// splitSmallCaps gives the letters of each text box under box that a
// synthetic small capital draws a text box of their own: the letters in
// capitals, at smallCapsScale of the size of the text. A text box with
// font-variant-caps small-caps draws its lowercase letters so, and one
// with all-small-caps all its letters. The face of the text must lack the
// OpenType feature of the value, smcp or c2sc. The other letters keep the
// size of the text.
func splitSmallCaps(box *Box) {
	if !box.IsParent() {
		return
	}
	var children []*Box
	for i, child := range box.Children {
		runs := smallCapsRuns(child)
		if runs == nil {
			splitSmallCaps(child)
			if children != nil {
				children = append(children, child)
			}
			continue
		}
		if children == nil {
			children = append(make([]*Box, 0, len(box.Children)+len(runs)), box.Children[:i]...)
		}
		children = append(children, runs...)
	}
	if children != nil {
		box.Children = children
	}
}

// smallCapsRuns returns the text boxes of the runs of the text box box,
// with synthetic small capitals, or nil when box is not such a text box.
// A character that is not a letter stays in the run before it.
func smallCapsRuns(box *Box) []*Box {
	if box.Kind != KindText || box.isTab || box.Text == "" {
		return nil
	}
	caps := box.Style.Get("font_variant_caps")
	all := isStr(caps, "all-small-caps")
	if !all && !isStr(caps, "small-caps") {
		return nil
	}
	small := func(r rune) bool {
		return unicode.IsLower(r) || all && unicode.IsUpper(r)
	}
	if strings.IndexFunc(box.Text, small) < 0 || hasSmallCaps(box.Style, all) {
		return nil
	}
	normal := box.Style.Copy()
	normal.Set("font_variant_caps", String("normal"))
	smaller := normal.Copy()
	smaller.Set("font_size", Float(num(box.Style.Get("font_size"))*smallCapsScale))
	var runs []*Box
	start, inSmall := 0, false
	add := func(end int) {
		if end <= start {
			return
		}
		text, style := box.Text[start:end], normal
		if inSmall {
			text, style = strings.ToUpper(text), smaller
		}
		run := box.CopyWithText(text)
		run.Style = style
		runs = append(runs, run)
		start = end
	}
	for i, r := range box.Text {
		if !unicode.IsLetter(r) {
			continue
		}
		if s := small(r); s != inSmall {
			add(i)
			inSmall = s
		}
	}
	add(len(box.Text))
	return runs
}

// hasSmallCaps reports whether the first face of the fonts of style has
// the OpenType feature of small capitals: c2sc for all, and smcp for the
// others. A style without a face of a font has none.
func hasSmallCaps(style *Style, all bool) bool {
	fc := fontConfigOf(style)
	if fc == nil || fc.db == nil {
		return false
	}
	ids := fc.chain(style)
	if len(ids) == 0 {
		return false
	}
	face := fc.face(ids[0], style)
	if face == nil {
		return false
	}
	tag := "smcp"
	if all {
		tag = "c2sc"
	}
	_, ok := face.GSUB.FindFeatureIndex(ot.MustNewTag(tag))
	return ok
}
