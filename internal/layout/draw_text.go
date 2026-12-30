// Copyright (c) 2011-2021, Simon Sapin and contributors.
//
// Use of this source code is governed by the BSD-3-Clause license that can be
// found in the LICENSE file.

// This file ports weasyprint/draw/text.py: the text and its decorations.
//
// Port: upstream writes the glyphs of the runs of Pango as text operators of
// PDF, with the widths and the mapping to Unicode of each glyph. The port
// fills the outlines of the glyphs of TextLine.GlyphRuns, at the positions
// of the shaper, so the widths and the kerning of PDF are not needed. A
// glyph of the tables COLR and SVG, such as a color emoji, draws as the
// tree that okage gives for it (okage D57). A glyph without an outline that
// has a bitmap, such as an emoji of the tables CBDT and sbix, draws its
// bitmap.

package layout

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"
	"github.com/xo/okage/tinycss2"

	"github.com/xo/ivy"

	"github.com/xo/ivy/internal/display"
	ivyfont "github.com/xo/ivy/internal/font"
)

// maxEllipsisLoops bounds the words that block-ellipsis removes from a
// line.
//
// Port: upstream removes the last word until the text fits, without a
// bound. Each loop shapes the text again.
const maxEllipsisLoops = 1 << 10

// drawText is draw_text in weasyprint/draw/text.py: it draws a text box.
// blockEllipsis is nil for 'none'.
func drawText(s *stream, textbox *Box, offsetX float64, textOverflow string, blockEllipsis Value) {
	style := textbox.Style
	// Do not draw the invisible text boxes.
	if !isStr(style.Get("visibility"), "visible") || textbox.TextLayout == nil {
		return
	}
	if textbox.symbolMarker != "" {
		drawSymbolMarker(s, textbox)
		return
	}
	layout := textbox.TextLayout
	// mark is the first command of the text box, which its shadows go
	// under.
	mark := len(s.ops)

	// Draw the underline and the overline.
	textDecorationValues, _ := style.Get("text_decoration_line").(StringSet)
	textDecorationColor := getColor(style, "text_decoration_color")
	var thickness float64
	if textDecorationValues.Has("underline") || textDecorationValues.Has("overline") {
		if isStrIn(style.Get("text_decoration_thickness"), "auto", "from-font") {
			thickness = layout.UnderlineThickness
		} else {
			thickness, _ = percentageFloat(style.Get("text_decoration_thickness"), style, num(style.Get("font_size")))
		}
	}
	if textDecorationValues.Has("overline") {
		offsetY := textbox.Baseline - layout.Ascent + thickness/2
		drawTextDecoration(s, textbox, offsetX, offsetY, thickness, textDecorationColor)
	}
	if textDecorationValues.Has("underline") {
		var underlineOffset float64
		if isStr(style.Get("text_underline_offset"), "auto") {
			underlineOffset = -layout.UnderlinePosition
		} else {
			underlineOffset, _ = percentageFloat(style.Get("text_underline_offset"), style, num(style.Get("font_size")))
		}
		offsetY := textbox.Baseline + underlineOffset + thickness/2
		drawTextDecoration(s, textbox, offsetX, offsetY, thickness, textDecorationColor)
	}

	// Draw the text.
	x, y := textbox.PositionX, textbox.PositionY+textbox.Baseline
	s.setColor(getColor(style, "color"), false)
	layout.Reactivate(style)
	outlines := drawFirstLine(s, textbox, textOverflow, blockEllipsis, x, y)
	if textbox.isTab {
		// Port: upstream has no tab stops.
		drawTabLeader(s, textbox, y)
	}

	// Draw the line through.
	if textDecorationValues.Has("line-through") {
		thickness := layout.StrikethroughThickness
		offsetY := textbox.Baseline - layout.StrikethroughPosition
		drawTextDecoration(s, textbox, offsetX, offsetY, thickness, textDecorationColor)
	}
	// Port: upstream has no text-shadow.
	drawTextShadows(s, style, outlines, mark,
		[4]float64{textbox.PositionX, textbox.PositionY, textbox.Width, textbox.Height})
	layout.Deactivate()
}

// symbolMarkerPadding is kCMarkerPaddingPx of Chromium: the space in pixels
// between an outside symbol marker and the text of its list item, past the
// offset of the marker.
const symbolMarkerPadding = 7

// drawSymbolMarker draws the disc, the circle or the square of the text box
// of an outside list marker (Box.symbolMarker) as Chromium paints it
// (ListMarker::RelativeSymbolMarkerRect and InlineMarginsForOutside). With
// a the ascent of the primary font, rounded to whole pixels, and o two
// thirds of a, rounded down, the symbol is (o + 1) / 2 pixels wide and
// high, rounded down. Its left edge is o + 7 pixels before the end of the
// marker, where the text of the list item starts, and its top is
// 3 * (a - o) / 2 pixels, rounded down, below the top of the ascent. A
// circle is a stroke 1 pixel wide.
func drawSymbolMarker(s *stream, textbox *Box) {
	style := textbox.Style
	size := num(style.Get("font_size"))
	m, _ := fontConfigOf(style).styleFontmap(style)
	f, id := m.primary()
	if f == nil || size <= 0 {
		return
	}
	ascent, _, _ := m.faceExtents(id, f)
	a := math.Round(ascent * size)
	o := math.Floor(a * 2 / 3)
	width := math.Floor((o + 1) / 2)
	if width <= 0 {
		return
	}
	x := textbox.PositionX + textbox.Width - o - symbolMarkerPadding
	if isStr(style.Get("direction"), "rtl") {
		x = textbox.PositionX + o + symbolMarkerPadding - width
	}
	y := textbox.PositionY + textbox.Baseline - a + math.Floor(3*(a-o)/2)
	s.stacked(func() {
		s.setColor(getColor(style, "color"), false)
		s.setColor(getColor(style, "color"), true)
		switch textbox.symbolMarker {
		case "square":
			s.rectangle(x, y, width, width)
			s.fill(false)
		case "circle":
			ellipse(s, x, y, width, width)
			s.setLineWidth(1)
			s.stroke()
		default:
			ellipse(s, x, y, width, width)
			s.fill(false)
		}
	})
}

// ellipse adds to the path of s the ellipse in the rectangle at (x, y) of
// the size width by height, as four Bézier curves.
func ellipse(s *stream, x, y, width, height float64) {
	// k places the control points of a quarter of a circle.
	const k = 0.5522847498
	rx, ry := width/2, height/2
	cx, cy := x+rx, y+ry
	s.moveTo(cx+rx, cy)
	s.curveTo(cx+rx, cy+k*ry, cx+k*rx, cy+ry, cx, cy+ry)
	s.curveTo(cx-k*rx, cy+ry, cx-rx, cy+k*ry, cx-rx, cy)
	s.curveTo(cx-rx, cy-k*ry, cx-k*rx, cy-ry, cx, cy-ry)
	s.curveTo(cx+k*rx, cy-ry, cx+rx, cy-k*ry, cx+rx, cy)
	s.close()
}

// isNone reports whether a value of block-ellipsis is 'none'.
func isNone(v Value) bool {
	return v == nil || isStr(v, "none")
}

// drawFirstLine is draw_first_line in weasyprint/draw/text.py: it draws the
// first line of a text box, whose baseline starts at (x, y).
//
// Port: upstream returns the emojis of the line, which draw_emojis draws.
// The port draws the color glyphs and the bitmaps of the glyphs of the
// line, see the comment of the file. For a text with a shadow, it returns
// the outlines of the glyphs that it filled, see drawTextShadows.
func drawFirstLine(s *stream, textbox *Box, textOverflow string, blockEllipsis Value, x, y float64) []*okage.Path {
	layout := textbox.TextLayout
	style := textbox.Style

	// Do not draw the lines with only invisible characters.
	if strings.TrimSpace(textbox.Text) == "" {
		return nil
	}

	// The minimum font size that Pango handles.
	if num(style.Get("font_size")) < 1.0/pangoScale {
		return nil
	}

	// Port: pango_layout_set_single_paragraph_mode has no equivalent. The
	// text of a box holds no paragraph separator before its end.
	var ellipsis string
	if textOverflow == "ellipsis" || !isNone(blockEllipsis) {
		// Port: upstream asserts that the layout has a maximum width.
		if layout.MaxWidth != nil {
			maxWidth := *layout.MaxWidth
			layout.setWidth(maxWidth)
			if textOverflow == "ellipsis" {
				ellipsizeEnd(layout, maxWidth)
			} else {
				if isStr(blockEllipsis, "auto") {
					ellipsis = "…"
				} else if t, ok := blockEllipsis.(Tuple); ok && len(t) == 2 {
					// Port: upstream asserts that the value is a string.
					ellipsis = str(t[1])
				}

				// Remove the last word if hyphenated.
				newText := layout.Text
				hyphenateCharacter := str(style.Get("hyphenate_character"))
				if hyphenateCharacter != "" && strings.HasSuffix(newText, hyphenateCharacter) {
					lastWordEnd, ok := GetLastWordEnd(strings.TrimSuffix(newText, hyphenateCharacter), str(style.Get("lang")))
					if ok && lastWordEnd != 0 {
						newText = string([]rune(newText)[:lastWordEnd])
					}
				}

				layout.SetText(newText+ellipsis, true)
			}
		}
	}

	firstLine, _, hasNext := layout.FirstLine()

	if !isNone(blockEllipsis) && layout.MaxWidth != nil {
		for range maxEllipsisLoops {
			if !hasNext {
				break
			}
			text := strings.TrimSuffix(layout.Text, ellipsis)
			lastWordEnd, ok := GetLastWordEnd(text, str(style.Get("lang")))
			if !ok {
				break
			}
			newText := string([]rune(layout.Text)[:lastWordEnd])
			layout.SetText(newText+ellipsis, true)
			firstLine, _, hasNext = layout.FirstLine()
		}
	}

	runs := firstLine.GlyphRuns()
	// removeLastWhitespace strips the spaces at the end of a line of the
	// other values of white-space, and moves the line for them.
	if firstLine.ResolvedDirection == 1 && isStrIn(style.Get("white_space"), "pre-wrap", "break-spaces") {
		x -= hangingWhite(layout.Text, firstLine.Length, runs, textbox.Width)
	}
	fc := layout.fc
	// The color of the text, for the palette entry of a color glyph that
	// takes it. The alpha of the color is the opacity of the glyph.
	fill := s.state.fill
	fg := color.NRGBA{R: colorByte(fill.r), G: colorByte(fill.g), B: colorByte(fill.b), A: 0xff}
	variations := fontVariations(style)
	shadow := hasTextShadow(style)
	var outlines []*okage.Path
	for _, run := range runs {
		if !run.HasFont || fc == nil {
			continue
		}
		face := s.dc.face(fc.face(run.Font, style), fc.db, run.Font, variations)
		if face == nil {
			continue
		}
		// lo and hi are the bytes of the text that the clusters of the
		// glyphs cover.
		lo, hi := len(layout.Text), 0
		glyphs := make([]display.Glyph, 0, len(run.Glyphs))
		var bitmaps []glyphBitmap
		var colors []glyphTree
		for _, g := range run.Glyphs {
			r, _ := utf8.DecodeRuneInString(layout.Text[min(g.Cluster, len(layout.Text)):])
			if unicode.IsControl(r) {
				// Port: Pango draws a control character, such as a tab, as
				// the empty glyph PANGO_GLYPH_EMPTY. The shaper gives the
				// glyph of the font, often .notdef.
				continue
			}
			if g.ID == 0 {
				// Display .notdef and log a warning for the missing glyphs.
				if !isInvisible(r) {
					s.dc.log.warning(".notdef glyph rendered for Unicode string unsupported by fonts: \"%c\" (U+%04X)",
						r, r)
				}
			}
			// A color glyph of COLR or SVG comes first, then a bitmap, then
			// the outline, as the renderer of okage draws a glyph.
			if tree := fc.colorGlyph(run.Font, g.ID, variations, fg); tree != nil {
				colors = append(colors, glyphTree{tree, x + g.X, y + g.Y})
				continue
			}
			if face.Outline(g.ID) == nil {
				// Port: upstream draws the bitmap glyphs, such as the
				// color emojis of CBDT and sbix, with Cairo.
				if b, ok := face.Bitmap(g.ID); ok {
					bitmaps = append(bitmaps, glyphBitmap{b, x + g.X, y + g.Y})
					continue
				}
			}
			start, end := min(g.Cluster, len(layout.Text)), min(g.ClusterEnd, len(layout.Text))
			if start < end {
				lo, hi = min(lo, start), max(hi, end)
			}
			glyphs = append(glyphs, display.Glyph{ID: g.ID, X: float32(x + g.X), Y: float32(y + g.Y), Start: start, End: end})
		}
		for _, c := range colors {
			if err := s.drawColorGlyph(c.tree, c.x, c.y, run.Size); err != nil {
				s.dc.log.warning("Failed to draw a color glyph: %v", err)
			}
		}
		for _, b := range bitmaps {
			s.drawGlyphBitmap(b.bitmap, b.x, b.y, run.Size)
		}
		glyphRun := display.GlyphRun{
			Face:      face,
			Size:      float32(run.Size),
			Glyphs:    glyphs,
			Transform: okage.IdentityTransform(),
		}
		if scale := run.WidthScale; scale > 0 && scale != 1 {
			// Port: upstream has no scale of the width of a face (D110).
			glyphRun.Transform = okage.TransformFromScale(float32(scale), 1)
		}
		if fc.syntheticItalic(run.Font, style) {
			// Port: upstream has no synthetic italic, see syntheticItalic.
			glyphRun.Transform = glyphRun.Transform.PostConcat(okage.TransformFromSkew(-syntheticSlant, 0))
		}
		// Port: upstream gives Cairo the text and the clusters of the run of
		// Pango, and Cairo writes them into the PDF file. The run takes the
		// text that its clusters cover, for a writer of PDF (D58).
		setRunText(&glyphRun, layout.Text, lo, hi)
		if width, ok := textOutline(style); ok {
			// Port: upstream has no -ivy-text-outline.
			s.strokeGlyphs(glyphRun, width)
			continue
		}
		if shadow {
			if p := glyphRun.Path(); p != nil {
				outlines = append(outlines, p)
			}
		}
		if img, ok := textGradient(style); ok && s.textLine != nil {
			// Port: upstream has no -ivy-text-gradient.
			s.fillGlyphsGradient(glyphRun, img, *s.textLine, style)
		} else if fc.syntheticBold(run.Font, style) {
			// Port: upstream has no synthetic bold, see syntheticBold.
			s.fillBoldGlyphs(glyphRun, run.Size*syntheticBoldWidth(style))
		} else {
			s.fillGlyphs(glyphRun)
		}
		if width, c, ok := textStroke(style); ok {
			// Port: upstream has no -ivy-text-stroke.
			s.strokeGlyphsOver(glyphRun, width, c)
		}
	}
	return outlines
}

// hangingWhite returns the width of the white space at the end of a line
// from right to left that the width of its box leaves out, such as the
// space at the end of a line of white-space: pre-wrap, which hangs. The
// space is at the left of the line, so the line starts that much to the
// left of the box, and its other glyphs fill the box.
//
// Port: Pango draws the hanging space at the left of the box, and moves
// the other glyphs to the right by its width, over the box at the right.
func hangingWhite(text string, length int, runs []GlyphRun, width float64) float64 {
	length = min(length, len(text))
	trimmed := len(strings.TrimRightFunc(text[:length], isWhite))
	if trimmed == length {
		return 0
	}
	var total, white float64
	for _, run := range runs {
		for _, g := range run.Glyphs {
			total += g.Advance
			if g.Cluster >= trimmed && g.Cluster < length {
				white += g.Advance
			}
		}
	}
	return max(0, min(white, total-width))
}

// textOutline returns the width of the outlines of the glyphs of a text of
// style with -ivy-text-outline, and true. It returns false for a text that
// fills its glyphs.
func textOutline(style *Style) (float64, bool) {
	switch v := style.Get("text_outline").(type) {
	case Float:
		return float64(v), v > 0
	case Int:
		return float64(v), v > 0
	}
	return 0, false
}

// textGradient returns the gradient of -ivy-text-gradient of style, and
// true. It returns false for a text without a gradient.
func textGradient(style *Style) (Image, bool) {
	t, ok := style.Get("text_gradient").(Tuple)
	if !ok || len(t) != 2 {
		return nil, false
	}
	switch img := t[1].(type) {
	case *LinearGradient:
		return img, true
	case *RadialGradient:
		return img, true
	case *RectGradient:
		return img, true
	}
	return nil, false
}

// textGradientBox returns the box (x, y, width, height) of the texts of the
// line box line that have a -ivy-text-gradient: from the start of the first
// such text to the end of the last, over the height of the line box. It
// returns nil for a line without such a text. PowerPoint 2024 stretches a
// gradient fill of text in this way: a gradient from the left to the right
// goes from the start of the text of each line, at the inset of the text
// box, to the end of its advances, and a gradient from the top to the
// bottom goes over the height of each line, 1.2 em.
func textGradientBox(line *Box) *[4]float64 {
	x0, x1 := math.Inf(1), math.Inf(-1)
	var walk func(b *Box, depth int)
	walk = func(b *Box, depth int) {
		for _, c := range b.Children {
			switch c.Kind {
			case KindText:
				if _, ok := textGradient(c.Style); ok && c.TextLayout != nil {
					x0, x1 = min(x0, c.PositionX), max(x1, c.PositionX+c.Width)
				}
			case KindInline:
				if depth < maxTextGradientDepth {
					walk(c, depth+1)
				}
			}
		}
	}
	walk(line, 0)
	if !(x1 > x0) || !(line.Height > 0) {
		return nil
	}
	return &[4]float64{x0, line.PositionY, x1 - x0, line.Height}
}

// maxTextGradientDepth is the depth of the inline boxes of a line in which
// textGradientBox looks for the texts of a gradient.
const maxTextGradientDepth = 64

// fillGlyphsGradient fills the glyphs of run with the gradient img,
// stretched over box, the box of the text of the line. A gradient whose
// stops are opaque fills the glyphs as a shader, so a writer of PDF keeps
// their text (D58), and the glyphs that pass the box take the color of the
// nearest end of the gradient. Another gradient is painted through the
// glyphs as a clip, and a writer of PDF gets no text for them.
//
// Port: upstream has no -ivy-text-gradient.
func (s *stream) fillGlyphsGradient(run display.GlyphRun, img Image, box [4]float64, style *Style) {
	if len(run.Glyphs) == 0 || run.Face == nil || !(box[2] > 0) || !(box[3] > 0) {
		return
	}
	if shader, ok := textGradientShader(img, box, style, s.state.fill.alpha); ok {
		s.record(func(d display.Device) { d.FillGlyphs(run, shader) })
		return
	}
	p := run.Path()
	if p == nil {
		return
	}
	s.stacked(func() {
		s.record(func(d display.Device) { d.ClipPath(p, okage.FillRuleWinding) })
		s.translate(box[0], box[1])
		paintImage(s, img, box[2], box[3], style)
	})
}

// textGradientShader returns the shader of the gradient img stretched over
// box, at the alpha, in the user space of the box, and true. It returns
// false for a gradient that a shader cannot hold, such as one with a stop
// that is not opaque, which needs a soft mask.
func textGradientShader(img Image, box [4]float64, style *Style, alpha float64) (okage.Shader, bool) {
	var layout GradientLayout
	var repeating bool
	switch g := img.(type) {
	case *LinearGradient:
		layout, repeating = g.Layout(box[2], box[3], style), g.Repeating
	case *RadialGradient:
		layout, repeating = g.Layout(box[2], box[3], style), g.Repeating
	case *RectGradient:
		if !(alpha > 0) {
			return nil, false
		}
		return g.shader(box, min(alpha, 1))
	default:
		return nil, false
	}
	if layout.Type != "linear" && layout.Type != "radial" {
		return nil, false
	}
	f, ok := gradientFunctionsOf(layout, repeating)
	if !ok || !f.opaque || !(alpha > 0) {
		return nil, false
	}
	sh := &shading{shadingType: f.shadingType, domain: f.domain, coords: layout.Points, extend: f.extend, function: f.color}
	t := Matrix{A: 1, D: layout.ScaleY, E: box[0], F: box[1]}
	return sh.gradientShader(alpha).Transform(t.transform()), true
}

// textStroke returns the width and the color of the stroke of the glyphs
// of a text of style with -ivy-text-stroke, and true. It returns false for
// a text without a stroke, or with a stroke that draws nothing.
func textStroke(style *Style) (float64, *tinycss2.Color, bool) {
	t, ok := style.Get("text_stroke").(Tuple)
	if !ok || len(t) != 2 {
		return 0, nil, false
	}
	width := num(t[0])
	if !(width > 0) {
		return 0, nil, false
	}
	value := t[1]
	if isStr(value, "currentcolor") {
		value = style.Get("color")
	}
	c, ok := value.(Color)
	if !ok || c.Color == nil {
		return 0, nil, false
	}
	return width, c.Color, true
}

// setRunText gives run the bytes lo to hi of text, and makes the range of
// each glyph a range of them. A glyph with a range outside lo to hi gets
// the empty range at lo. The run gets no text when lo is not before hi.
func setRunText(run *display.GlyphRun, text string, lo, hi int) {
	if lo >= hi {
		for i := range run.Glyphs {
			run.Glyphs[i].Start, run.Glyphs[i].End = 0, 0
		}
		return
	}
	run.Text = text[lo:hi]
	for i := range run.Glyphs {
		g := &run.Glyphs[i]
		if g.Start < lo || g.End > hi || g.Start > g.End {
			g.Start, g.End = lo, lo
		}
		g.Start -= lo
		g.End -= lo
	}
}

// glyphBitmap is the bitmap of a glyph whose origin is at (x, y).
type glyphBitmap struct {
	bitmap *ivyfont.Bitmap
	x, y   float64
}

// glyphTree is the tree of a color glyph whose origin is at (x, y).
type glyphTree struct {
	tree *svg.Tree
	x, y float64
}

// colorByte returns the byte of a channel of a color from 0 to 1.
func colorByte(v float64) uint8 {
	return uint8(math.Round(clamp01(v) * 0xff))
}

// drawColorGlyph draws the tree of a color glyph, which is in em units, with
// its origin at (x, y) and at the font size size. okage renders the tree
// into pixels at the scale of the device, as for an SVG image, and the
// stream draws the pixels with the alpha of the filling.
//
// Port: upstream draws the color glyphs with Cairo.
func (s *stream) drawColorGlyph(tree *svg.Tree, x, y, size float64) (err error) {
	if s.state.fill.alpha <= 0 || !(size > 0) {
		return nil
	}
	defer func() {
		// Port: a panic in the renderer of okage is a glyph that cannot be
		// drawn.
		if r := recover(); r != nil {
			err = fmt.Errorf("rendering color glyph: panic: %v: %w", r, ivy.ErrFormat)
		}
	}()
	bbox, ok := tree.Root().AbsLayerBoundingBox()
	if !ok {
		return nil
	}
	toUser, ok := s.absolute().Invert()
	if !ok {
		return nil
	}
	toDevice := Matrix{A: size, D: size, E: x, F: y}.Mul(s.absolute())
	// The box of the glyph on the device, inside the area of the stream.
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, corner := range [4][2]float32{
		{bbox.Left(), bbox.Top()}, {bbox.Right(), bbox.Top()},
		{bbox.Left(), bbox.Bottom()}, {bbox.Right(), bbox.Bottom()},
	} {
		px, py := toDevice.TransformPoint(float64(corner[0]), float64(corner[1]))
		minX, minY = min(minX, px), min(minY, py)
		maxX, maxY = max(maxX, px), max(maxY, py)
	}
	area := s.area
	minX, minY = math.Floor(max(minX, area[0])), math.Floor(max(minY, area[1]))
	maxX, maxY = math.Ceil(min(maxX, area[0]+area[2])), math.Ceil(min(maxY, area[1]+area[3]))
	if !(maxX > minX) || !(maxY > minY) {
		return nil
	}
	w, h, scale := boundCell(maxX-minX, maxY-minY)
	toPixels := translation(-minX, -minY).Mul(Matrix{A: scale, D: scale})
	fromPixels, ok := toPixels.Invert()
	if !ok {
		return nil
	}
	pixmap, ok := okage.NewPixmap(uint32(w), uint32(h))
	if !ok {
		return nil
	}
	pm := pixmap.AsMut()
	svg.Render(tree, toDevice.Mul(toPixels).transform(), &pm)
	img := &image.RGBA{Pix: pixmap.Take(), Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
	// The pixels map to the device, then to the current user space.
	s.drawImageMatrix(img, fromPixels.Mul(toUser), true)
	return nil
}

// isInvisible reports whether r draws nothing, such as a space or a control
// character, for which a missing glyph is not worth a warning.
func isInvisible(r rune) bool {
	return r <= ' ' || r == 0xA0 || (r >= 0x2000 && r <= 0x200F) || r == 0xFEFF
}

// ellipsizeEnd stands for pango_layout_set_ellipsize with
// PANGO_ELLIPSIZE_END: when the text is wider than maxWidth, it keeps the
// longest start of the text that fits with "…" after it.
//
// Port: Pango removes the clusters of the end of the line, and draws the
// ellipsis with the font of the text. The port cuts the text at a character,
// with a binary search on the width of the line.
func ellipsizeEnd(layout *TextLayout, maxWidth float64) {
	text := layout.Text
	layout.setWidth(-1)
	line, _, _ := layout.FirstLine()
	if line.Width <= maxWidth {
		layout.setWidth(maxWidth)
		return
	}
	runes := []rune(text)
	fits := func(n int) bool {
		layout.SetText(string(runes[:n])+"…", true)
		line, _, _ := layout.FirstLine()
		return line.Width <= maxWidth
	}
	low, high := 0, len(runes)
	for low < high {
		mid := (low + high + 1) / 2
		if fits(mid) {
			low = mid
		} else {
			high = mid - 1
		}
	}
	layout.SetText(string(runes[:low])+"…", true)
}

// drawTextDecoration is draw_text_decoration in weasyprint/draw/text.py: it
// draws a text decoration of a text box.
func drawTextDecoration(s *stream, textbox *Box, offsetX, offsetY, thickness float64, color *tinycss2.Color) {
	c := []*tinycss2.Color{color}
	drawLine(s, textbox.PositionX, textbox.PositionY+offsetY,
		textbox.PositionX+textbox.Width, textbox.PositionY+offsetY,
		thickness, str(textbox.Style.Get("text_decoration_style")), c, offsetX)
}
