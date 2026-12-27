package metafile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/xo/okage"
	"github.com/xo/okage/svg"
	gofont "github.com/xo/okage/typesetting/font"
	"github.com/xo/okage/typesetting/shaping"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/gowemf"
)

// maxFaces is the number of realized fonts that the cache keeps.
const maxFaces = 64

// faces is the cache of the realized fonts of all the pictures, by database
// and face. A font of the database is parsed once.
var faces = struct {
	sync.Mutex
	m map[faceKey]*realFace
}{m: make(map[faceKey]*realFace)}

// faceKey identifies a face of a database.
type faceKey struct {
	db *svg.FontDatabase
	id svg.FontKey
}

// realFace is a face of a database, with its metrics in ems.
type realFace struct {
	face *font.Face
	// family is the first family name of the face.
	family string
	italic bool
	// ascent and descent are the extents of the face. avg is the average
	// width of a character.
	ascent, descent, avg float32
	// underline and strike are the positions of the lines below and above
	// the baseline, and thick is their thickness.
	underline, strike, thick float32
	// shapeFace is a face of its own for the shaper, which shapeMu guards
	// with the shaper. It is nil if the face cannot be read again.
	shapeMu   *sync.Mutex
	shapeFace *gofont.Face
	shaper    *shaping.HarfbuzzShaper
}

// fontSet chooses the faces of the fonts that the records of a picture ask
// for.
type fontSet struct {
	db *svg.FontDatabase
	// first is the number of the faces at the start of db that come from
	// the font files of the program, which fontdb.Covering looks at first.
	first int

	// mu guards fallbacks.
	mu sync.Mutex
	// fallbacks holds the face that draws a character that the face of a
	// run lacks, or nil when no face draws it.
	fallbacks map[fallbackKey]*realFace
}

// fallbackKey identifies the fallback face of a character in a style.
type fallbackKey struct {
	r      rune
	weight uint16
	italic bool
}

// newFontSet returns the fonts of a picture: db, or the fonts of the
// program when db is nil.
func newFontSet(db *svg.FontDatabase, cfg ivy.Config) *fontSet {
	first := 0
	if db == nil {
		db, first = fontdb.Load(cfg.Fonts, cfg.SystemFonts, cfg.Limits.WithDefaults(), cfg.Log())
	}
	return &fontSet{db: db, first: first}
}

// fallback returns the face that draws r in the style of req, for a
// character that the face of a run lacks, or nil when no face draws it.
// GDI draws such a character with a linked font, so that Arabic text in
// Carlito shows its letters and not the empty glyph of Carlito.
func (fs *fontSet) fallback(req gowemf.FontRequest, r rune) *realFace {
	weight := uint16(400)
	if req.Weight > 0 {
		weight = uint16(min(max(req.Weight, 100), 900))
	}
	key := fallbackKey{r: r, weight: weight, italic: req.Italic}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if f, ok := fs.fallbacks[key]; ok {
		return f
	}
	var f *realFace
	if id, ok := fontdb.Covering(fs.db, fs.first, r); ok {
		if s, ok := fontdb.Styled(fs.db, id, weight, req.Italic); ok && fontdb.Draws(fs.db, s, r) {
			id = s
		}
		f = realize(fs.db, id)
	}
	if fs.fallbacks == nil {
		fs.fallbacks = make(map[fallbackKey]*realFace)
	}
	if len(fs.fallbacks) >= maxFallbacks {
		clear(fs.fallbacks)
	}
	fs.fallbacks[key] = f
	return f
}

// maxFallbacks is the number of fallback faces that a picture keeps.
const maxFallbacks = 256

// genericFamily returns the generic family of a font of GDI, from its name or
// its pitch and family (MS-WMF 2.2.2.14).
func genericFamily(req gowemf.FontRequest) svg.FontFamilyKind {
	name := strings.ToLower(req.FaceName)
	switch {
	case strings.Contains(name, "mono"), strings.Contains(name, "courier"), strings.Contains(name, "consol"),
		strings.Contains(name, "lucida console"), req.PitchAndFamily&3 == 1:
		return svg.FontFamilyMonospace
	case strings.Contains(name, "times"), strings.Contains(name, "roman"), strings.Contains(name, "serif") && !strings.Contains(name, "sans"),
		strings.Contains(name, "cambria"), strings.Contains(name, "georgia"), strings.Contains(name, "garamond"):
		return svg.FontFamilySerif
	}
	switch req.PitchAndFamily & 0xf0 {
	case 0x10:
		return svg.FontFamilySerif
	case 0x30:
		return svg.FontFamilyMonospace
	case 0x40:
		return svg.FontFamilyCursive
	case 0x50:
		return svg.FontFamilyFantasy
	}
	switch req.Stock {
	case 10, 11, 16:
		return svg.FontFamilyMonospace
	}
	return svg.FontFamilySansSerif
}

// face returns the face for a font request, and the scale of its width, or
// nil if the database has no font. The scale is the share of its width
// that the face draws the font with, such as 0.82 for Liberation Sans in
// place of Arial Narrow (D110), or the share of fontdb.WidthScale for the
// face of a generic family that draws a font of Windows (D111), and 1 for
// any other face.
func (fs *fontSet) face(req gowemf.FontRequest) (*realFace, float32) {
	q := svg.FontQuery{Weight: 400, Stretch: svg.FontStretchNormal, Style: svg.FontStyleNormal}
	if req.Weight > 0 {
		q.Weight = uint16(min(max(req.Weight, 100), 900))
	}
	if req.Italic {
		q.Style = svg.FontStyleItalic
	}
	if name := strings.TrimSpace(req.FaceName); name != "" {
		q.Families = append(q.Families, svg.FontFamily{Kind: svg.FontFamilyNamed, Name: name})
		// a font of Office that the program does not have takes the font
		// with the same metrics of ivy.Config.Fonts, such as Carlito for
		// Calibri (D24)
		if sub, ok := font.Substitute(name); ok {
			q.Families = append(q.Families, svg.FontFamily{Kind: svg.FontFamilyNamed, Name: sub})
		}
		if sub, scale, ok := font.NarrowSubstitute(name); ok {
			// a font without such a font, such as Arial Narrow, takes the
			// font of ivy.Config.Fonts that draws it at a share of its
			// width, when the program has neither the font nor its alias
			// (D110)
			nq := q
			if alias, ok := fontdb.Alias(name); ok {
				nq.Families = append(slices.Clone(q.Families), svg.FontFamily{Kind: svg.FontFamilyNamed, Name: alias})
			}
			if id, ok := fs.db.Query(nq); ok {
				return realize(fs.db, id), 1
			}
			q.Families = []svg.FontFamily{{Kind: svg.FontFamilyNamed, Name: sub}}
			if id, ok := fs.db.Query(q); ok {
				return realize(fs.db, id), float32(scale)
			}
			q.Families = nil
		}
	}
	if len(q.Families) > 0 {
		if id, ok := fs.db.Query(q); ok {
			return realize(fs.db, id), 1
		}
	}
	q.Families = []svg.FontFamily{{Kind: genericFamily(req)}, {Kind: svg.FontFamilySansSerif}}
	id, ok := fs.db.Query(q)
	if !ok {
		return nil, 1
	}
	// the face of the generic family draws a narrower font of Windows that
	// the program lacks at the width of that font (D111)
	return realize(fs.db, id), float32(fontdb.WidthScale(fs.db, id, strings.TrimSpace(req.FaceName)))
}

// realize returns the realized face id of db, from the cache.
func realize(db *svg.FontDatabase, id svg.FontKey) *realFace {
	key := faceKey{db, id}
	faces.Lock()
	defer faces.Unlock()
	if f, ok := faces.m[key]; ok {
		return f
	}
	f := load(db, id)
	if len(faces.m) >= maxFaces {
		clear(faces.m)
	}
	faces.m[key] = f
	return f
}

// load returns the face id of db, with its metrics. The face shares the
// font that db parses once (okage D57). It returns nil if the face cannot be
// read.
func load(db *svg.FontDatabase, id svg.FontKey) (f *realFace) {
	defer func() {
		// go-text can panic on a malformed font
		if recover() != nil {
			f = nil
		}
	}()
	info, ok := db.Face(id)
	if !ok {
		return nil
	}
	face, ok := db.NewFace(id, nil)
	if !ok {
		return nil
	}
	upem := float32(face.Upem())
	if upem <= 0 {
		upem = 1000
	}
	f = &realFace{italic: info.Style != svg.FontStyleNormal, ascent: 0.8, descent: 0.2, avg: 0.5}
	if len(info.Families) > 0 {
		f.family = info.Families[0].Name
	}
	if ext, ok := face.FontHExtents(); ok && ext.Ascender-ext.Descender > 0 {
		f.ascent, f.descent = ext.Ascender/upem, -ext.Descender/upem
	}
	if gid, ok := face.NominalGlyph('x'); ok {
		if adv := face.HorizontalAdvance(gid) / upem; adv > 0 {
			f.avg = adv
		}
	}
	f.underline = -face.LineMetric(gofont.UnderlinePosition) / upem
	f.thick = face.LineMetric(gofont.UnderlineThickness) / upem
	f.strike = face.LineMetric(gofont.StrikethroughPosition) / upem
	if f.thick <= 0 {
		f.thick = 0.05
	}
	if f.underline <= 0 {
		f.underline = 0.1
	}
	if f.strike <= 0 {
		f.strike = 0.25
	}
	if src, ok := fontdb.Source(db, id, nil); ok {
		f.face = font.FromFaceSource(face, src)
	} else {
		f.face = font.FromFace(face)
	}
	if sf, ok := db.NewFace(id, nil); ok {
		f.shapeMu, f.shapeFace, f.shaper = new(sync.Mutex), sf, new(shaping.HarfbuzzShaper)
	}
	return f
}

// textFont is the face and the size of the text of a run.
type textFont struct {
	*realFace
	// em is the size of the font in the units of the text space, and
	// scaleX scales its glyphs across, for a font with a width.
	em, scaleX float32
}

// font realizes the font of a run. It returns false if no font is there.
func (b *backend) font(req gowemf.FontRequest) (textFont, bool) {
	f, scale := b.pic.fonts.face(req)
	if f == nil {
		return textFont{}, false
	}
	tf := textFont{realFace: f, scaleX: scale}
	switch h := float32(math.Abs(req.Height)); {
	case req.Height < 0:
		tf.em = h
	case req.Height > 0:
		// the height of the cell, with the internal leading
		tf.em = h / (f.ascent + f.descent)
	default:
		tf.em = 12
	}
	if w := float32(math.Abs(req.Width)); w > 0 && tf.em > 0 {
		// the width of the request gives the scale for any face
		tf.scaleX = w / (f.avg * tf.em)
	}
	if !(tf.em > 0) || math.IsInf(float64(tf.em), 0) || !(tf.scaleX > 0) || math.IsInf(float64(tf.scaleX), 0) {
		return textFont{}, false
	}
	return tf, true
}

// glyphs returns the glyph of each element of a run, and its advance in the
// units of the text space. The second unit of a surrogate pair has the glyph
// of its pair and no advance, and draws nothing.
func (tf textFont) glyphs(run gowemf.TextRun) ([]font.GID, []float64, []bool) {
	n := len(run.Text)
	gids := make([]font.GID, n)
	adv := make([]float64, n)
	draw := make([]bool, n)
	for i := 0; i < n; i++ {
		var gid font.GID
		if run.Glyphs {
			gid = font.GID(run.Text[i])
		} else {
			r := rune(run.Text[i])
			if utf16.IsSurrogate(r) && i+1 < n {
				if p := utf16.DecodeRune(r, rune(run.Text[i+1])); p != '�' {
					r = p
				}
			}
			if run.Levels != nil && run.Levels[i]%2 == 1 {
				r = mirror(r)
			}
			gid, _ = tf.face.Glyph(r)
		}
		gids[i] = gid
		adv[i] = float64(tf.face.Advance(gid) * tf.em * tf.scaleX)
		draw[i] = true
		if !run.Glyphs && utf16.IsSurrogate(rune(run.Text[i])) && i+1 < n && utf16.IsSurrogate(rune(run.Text[i+1])) {
			gids[i+1] = gid
			i++
		}
	}
	return gids, adv, draw
}

// runText returns the text of the UTF-16 units of a run in UTF-8, and the
// byte of the text where each unit starts, with the length of the text at
// the end. The second unit of a surrogate pair starts at the end of the
// pair. A lone surrogate is U+FFFD.
func runText(units []uint16) (string, []int) {
	b := make([]byte, 0, len(units))
	offsets := make([]int, len(units)+1)
	for i := 0; i < len(units); i++ {
		offsets[i] = len(b)
		r := rune(units[i])
		if utf16.IsSurrogate(r) && i+1 < len(units) {
			if p := utf16.DecodeRune(r, rune(units[i+1])); p != unicode.ReplacementChar {
				b = utf8.AppendRune(b, p)
				offsets[i+1] = len(b)
				i++
				continue
			}
		}
		b = utf8.AppendRune(b, r)
	}
	offsets[len(units)] = len(b)
	return string(b), offsets
}

// mirrors are the characters that bidirectional text mirrors at an odd
// level, the brackets of the Bidi_Mirrored property.
var mirrors = map[rune]rune{
	'(': ')', ')': '(', '<': '>', '>': '<', '[': ']', ']': '[', '{': '}', '}': '{',
	'«': '»', '»': '«', '‹': '›', '›': '‹',
}

// mirror returns the mirrored form of r.
func mirror(r rune) rune {
	if m, ok := mirrors[r]; ok {
		return m
	}
	return r
}

// symbolCharset is SYMBOL_CHARSET of MS-WMF 2.1.1.5. The characters of a
// symbol font, such as Wingdings, are its own, so they take no fallback.
const symbolCharset = 2

// part is a range of the elements of a run that one face draws.
type part struct {
	tf         textFont
	start, end int
}

// neutral reports whether the character r goes with the face of the
// characters before it: a control or format character, a space or a mark.
func neutral(r rune) bool {
	return r <= ' ' || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Mn, unicode.Me, unicode.Zs)
}

// parts splits a run into the ranges of elements that one face draws: the
// face of the run, or a fallback face for the characters that the face of
// the run lacks. A run of glyph indexes, a run of a symbol font, and a
// character of the private use area take no fallback.
func (b *backend) parts(tf textFont, run gowemf.TextRun) []part {
	n := len(run.Text)
	whole := []part{{tf: tf, start: 0, end: n}}
	if run.Glyphs || run.Font.CharSet == symbolCharset || n == 0 {
		return whole
	}
	var out []part
	cur, start := tf.realFace, 0
	for i := 0; i < n; i++ {
		r, step := rune(run.Text[i]), 1
		if utf16.IsSurrogate(r) && i+1 < n {
			if p := utf16.DecodeRune(r, rune(run.Text[i+1])); p != unicode.ReplacementChar {
				r, step = p, 2
			}
		}
		face := cur
		if !neutral(r) {
			face = tf.realFace
			if _, ok := tf.face.Glyph(r); !ok && !unicode.Is(unicode.Co, r) {
				if fb := b.pic.fonts.fallback(run.Font, r); fb != nil {
					if _, ok := fb.face.Glyph(r); ok {
						face = fb
					}
				}
			}
		}
		if face != cur && i > start {
			out = append(out, part{tf: tf.with(cur, run.Font), start: start, end: i})
			start = i
		}
		cur = face
		i += step - 1
	}
	if len(out) == 0 && cur == tf.realFace {
		return whole
	}
	return append(out, part{tf: tf.with(cur, run.Font), start: start, end: n})
}

// with returns the font of a run in the face f: tf itself for its own
// face, or f at the size of tf. A fallback face takes the width of the
// request, if it has one, and else its own width.
func (tf textFont) with(f *realFace, req gowemf.FontRequest) textFont {
	if f == tf.realFace {
		return tf
	}
	out := textFont{realFace: f, em: tf.em, scaleX: 1}
	if w := float32(math.Abs(req.Width)); w > 0 && f.avg > 0 {
		out.scaleX = w / (f.avg * tf.em)
	}
	if !(out.scaleX > 0) || math.IsInf(float64(out.scaleX), 0) {
		out.scaleX = 1
	}
	return out
}

// subRun returns the elements of run from start to end.
func subRun(run gowemf.TextRun, start, end int) gowemf.TextRun {
	sub := run
	sub.Text = run.Text[start:end]
	if run.Levels != nil {
		sub.Levels = run.Levels[start:end]
	}
	if len(run.Origins) >= end {
		sub.Origins = run.Origins[start:end]
	}
	if len(run.Advances) >= end {
		sub.Advances = run.Advances[start:end]
	}
	return sub
}

// advances returns the advance of each element of run in the font tf.
func (tf textFont) advances(run gowemf.TextRun) []float64 {
	if shaped, ok := tf.shape(run); ok {
		return shaped.advances
	}
	_, adv, _ := tf.glyphs(run)
	return adv
}

// MeasureText satisfies the gowemf.TextBackend interface.
func (b *backend) MeasureText(run gowemf.TextRun) (gowemf.TextMetrics, error) {
	if err := b.ctx.Err(); err != nil {
		return gowemf.TextMetrics{}, fmt.Errorf("drawing metafile: %w", err)
	}
	tf, ok := b.font(run.Font)
	if !ok {
		return gowemf.TextMetrics{Advances: make([]float64, len(run.Text))}, nil
	}
	adv := make([]float64, len(run.Text))
	for _, p := range b.parts(tf, run) {
		copy(adv[p.start:p.end], p.tf.advances(subRun(run, p.start, p.end)))
	}
	return gowemf.TextMetrics{
		Ascent:   float64(tf.ascent * tf.em),
		Descent:  float64(tf.descent * tf.em),
		Advances: adv,
	}, nil
}

// standardFaces are the fonts of Windows whose first glyphs have the
// standard order of the Macintosh, in which the glyph of a character from
// U+0020 to U+007E is the code of the character less 29. The fonts of
// Liberation that take their place (D24) have the same order.
var standardFaces = []string{"Arial", "Times New Roman", "Courier New"}

// standardGlyphText returns the characters of the glyph indexes glyphs of
// the font face, when face is one of standardFaces and each glyph is that
// of a character from U+0020 to U+007E. GDI+ draws such a run of
// emfplus-driverstring.emf in Times New Roman, and a database without that
// font draws the characters with its substitute.
func standardGlyphText(face string, glyphs []uint16) ([]uint16, bool) {
	face = strings.TrimSpace(face)
	if !slices.ContainsFunc(standardFaces, func(f string) bool { return strings.EqualFold(f, face) }) {
		return nil, false
	}
	text := make([]uint16, len(glyphs))
	for i, g := range glyphs {
		if g < 0x20-29 || g > 0x7e-29 {
			return nil, false
		}
		text[i] = g + 29
	}
	return text, true
}

// DrawText satisfies the gowemf.TextBackend interface. A run of the glyphs of
// a font that the database does not hold draws nothing, because the indexes
// of the glyphs belong to that font, unless standardGlyphText gives its
// characters.
func (b *backend) DrawText(run gowemf.TextRun, clip gowemf.Clip) error {
	if err := b.begin(); err != nil {
		return err
	}
	shader := b.shader(run.Paint)
	tf, ok := b.font(run.Font)
	if shader == nil || !ok || len(run.Origins) < len(run.Text) {
		return nil
	}
	if run.Glyphs && !strings.EqualFold(tf.family, strings.TrimSpace(run.Font.FaceName)) {
		text, ok := standardGlyphText(run.Font.FaceName, run.Text)
		if !ok {
			b.skip("glyph indexes of font " + run.Font.FaceName)
			return nil
		}
		run.Text, run.Glyphs = text, false
	}
	// text is the text of the run for a writer of PDF, and offsets holds
	// the byte of text where each element starts (D58). A run of glyph
	// indexes has no text.
	var text string
	var offsets []int
	if !run.Glyphs {
		text, offsets = runText(run.Text)
	}
	parts := b.parts(tf, run)
	b.clipped(clip, func() {
		b.d.Save()
		defer b.d.Restore()
		b.d.Concat(transform(run.Transform))
		for _, p := range parts {
			b.drawPart(p, run, text, offsets, shader)
		}
		var width float64
		for _, a := range run.Advances {
			width += a
		}
		line := func(y float32) {
			r, ok := okage.RectFromXYWH(float32(run.Left), y, float32(width), max(tf.thick*tf.em, 0.5))
			if ok {
				b.d.FillPath(okage.PathFromRect(r), okage.FillRuleWinding, shader)
			}
		}
		if run.Font.Underline {
			line(tf.underline * tf.em)
		}
		if run.Font.StrikeOut {
			line(-tf.strike * tf.em)
		}
	})
	return nil
}

// drawPart draws the elements of a part of run in the face of the part.
// text is the text of the whole run, and offsets holds the byte of text
// where each element starts. Both are nil for a run of glyph indexes.
func (b *backend) drawPart(p part, run gowemf.TextRun, text string, offsets []int, shader okage.Shader) {
	tf := p.tf
	sub := subRun(run, p.start, p.end)
	// base is the byte of text where the part starts, and the text of the
	// part ends at stop
	base, stop := 0, 0
	if offsets != nil {
		base, stop = offsets[p.start], offsets[p.end]
	}
	// rangeOf returns the bytes of the text of the part from the element i
	// of the part to the element end
	rangeOf := func(i, end int) (int, int) {
		if offsets == nil {
			return 0, 0
		}
		return offsets[p.start+i] - base, offsets[p.start+end] - base
	}
	var glyphs []display.Glyph
	if shaped, ok := tf.shape(sub); ok {
		// the glyphs of a cluster are placed from the origin of its first
		// element, and the cluster covers the elements up to the next
		// element with glyphs
		for i, cluster := range shaped.glyphs {
			if len(cluster) == 0 {
				continue
			}
			end := i + 1
			for end < len(shaped.glyphs) && len(shaped.glyphs[end]) == 0 {
				end++
			}
			start, stop := rangeOf(i, end)
			o := sub.Origins[i]
			for _, g := range cluster {
				g.X += float32(o.X)
				g.Y += float32(o.Y)
				g.Start, g.End = start, stop
				glyphs = append(glyphs, g)
			}
		}
	} else {
		gids, _, draw := tf.glyphs(sub)
		glyphs = make([]display.Glyph, 0, len(gids))
		for i, gid := range gids {
			if draw[i] {
				o := sub.Origins[i]
				start, end := rangeOf(i, i+1)
				glyphs = append(glyphs, display.Glyph{ID: gid, X: float32(o.X), Y: float32(o.Y), Start: start, End: end})
			}
		}
	}
	glyph := okage.TransformFromScale(tf.scaleX, 1)
	if run.Font.Italic && !tf.italic {
		// a face that is not italic slants for an italic font
		glyph = glyph.PostConcat(okage.TransformFromSkew(-0.2, 0))
	}
	if o := run.Font.Orientation; o != 0 {
		// the orientation turns each glyph counterclockwise, and y is down
		glyph = glyph.PostRotate(float32(-o * 180 / math.Pi))
	}
	b.d.FillGlyphs(display.GlyphRun{Face: tf.face, Size: tf.em, Glyphs: glyphs, Transform: glyph, Text: text[base:stop]}, shader)
}
