package pdfenc

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/xo/okage"
	"github.com/xo/okage/path"
	"github.com/xo/okage/pdf"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/font"
)

// glyphBytes is the number of bytes that the device counts for each glyph
// of a run that it writes as text.
const glyphBytes = 16

// maxGlyphID is the largest glyph ID of a CID font of the writer.
const maxGlyphID = 0xFFFF

// embedded is a font that the file embeds, and the glyphs that the pages
// draw with it.
type embedded struct {
	font   *pdf.Font
	key    font.SourceKey
	glyphs map[pdf.GlyphID]struct{}
}

// font returns the font of the writer for the face, or nil when its glyphs
// go into the file as paths: the face has no source, the license of the
// font forbids a subset (D58), the writer cannot read the font, or an
// earlier attempt did not make its subset. The encoder makes one font for
// each source, and keeps it for the whole file.
func (e *encoder) font(face *font.Face) *embedded {
	src, ok := face.Source()
	if !ok {
		return nil
	}
	key := src.Key()
	if emb, ok := e.fonts[key]; ok {
		return emb
	}
	if len(e.fonts) >= e.lim.MaxObjects {
		return nil
	}
	var emb *embedded
	switch {
	case e.blocked[key]:
	case !src.Embeddable():
		e.log.Debug("pdfenc: the license of the font forbids a subset, so its glyphs are paths")
	case !e.charge(int64(len(src.Data))):
	default:
		f, err := newFont(src)
		if err != nil {
			e.log.Debug("pdfenc: font drawn as paths", "err", err)
			break
		}
		emb = &embedded{font: f, key: key, glyphs: map[pdf.GlyphID]struct{}{}}
	}
	e.fonts[key] = emb
	return emb
}

// newFont returns the font of the writer for src.
func newFont(src font.Source) (f *pdf.Font, err error) {
	defer func() {
		// a font is input from a stranger (D5)
		if r := recover(); r != nil {
			f, err = nil, fmt.Errorf("reading font: %v: %w", r, ivy.ErrFormat)
		}
	}()
	var opts []pdf.FontOption
	if src.Key().HasVariations() {
		coords := make([]pdf.VariationCoord, len(src.Variations))
		for i, v := range src.Variations {
			coords[i] = pdf.VariationCoord{Tag: pdf.Tag(v.Tag), Value: v.Value}
		}
		opts = append(opts, pdf.WithVariations(coords...))
	}
	f, err = pdf.NewFont(src.Data, src.Index, opts...)
	if err != nil {
		return nil, fmt.Errorf("reading font: %w", err)
	}
	return f, nil
}

// text fills the run with the shader as text of an embedded font, which a
// reader can search and copy (D58). It returns false when the run must
// fill as paths: it has no valid text, its face cannot be embedded, or the
// writer cannot hold its glyphs or its paint. A nil shader writes the run
// as invisible text, with the text rendering mode 3 (okage D106), which a
// reader can search and copy, and which the caller draws in another way,
// such as the outlines of -ivy-text-outline.
//
// The glyphs of the writer take a start and an advance for each glyph. The
// device pushes the transform T of the run, and puts each glyph at the
// position p of its origin through the inverse of the linear part of T, so
// that T maps the glyph onto the same place as the outline of the run.
func (d *device) text(run display.GlyphRun, shader okage.Shader) bool {
	if len(run.Glyphs) == 0 || !run.TextRanges() {
		return false
	}
	size := run.Size
	if !(size > 0) || !(float64(size) < maxCoordinate) {
		return false
	}
	for _, g := range run.Glyphs {
		if g.ID > maxGlyphID {
			return false
		}
	}
	t := run.Transform
	lin := t
	lin.TX, lin.TY = 0, 0
	toGlyphs, ok := lin.Invert()
	if !ok || !t.IsFinite() || !finiteScale(t) || !finiteScale(toGlyphs) {
		return false
	}
	inv, ok := t.Invert()
	if !ok || !finiteScale(inv) {
		return false
	}
	// pts are the origins of the glyphs in the space of the glyphs
	pts := make([]okage.Point, len(run.Glyphs))
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	for i, g := range run.Glyphs {
		p := okage.Point{X: g.X, Y: g.Y}
		toGlyphs.MapPoint(&p)
		if !finitePoint(p) {
			return false
		}
		pts[i] = p
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	// the box that the glyphs can cover, with a margin of 8 ems, as the
	// okage device counts it
	pad := 8 * size
	box, ok := okage.RectFromLTRB(minX-pad, minY-pad, maxX+pad, maxY+pad)
	if !ok {
		return false
	}
	if _, ok := pageBounds(box, d.s.CTM().PreConcat(t)); !ok {
		return false
	}
	emb := d.enc.font(run.Face)
	if emb == nil {
		return false
	}
	var fill pdf.Fill
	if shader != nil {
		paint, opacity, ok := d.paint(shader.Transform(inv))
		if !ok {
			return false
		}
		fill = pdf.Fill{Paint: paint, Opacity: opacity, Rule: pdf.FillRuleNonZero}
	}
	if !d.enc.charge(int64(len(run.Glyphs))*glyphBytes + int64(len(run.Text)) + commandBytes) {
		return true
	}
	if shader != nil && fill.Opacity == 0 {
		return true
	}
	glyphs := make([]pdf.Glyph, len(run.Glyphs))
	for i, g := range run.Glyphs {
		pg := pdf.Glyph{
			GlyphID:   pdf.GlyphID(g.ID),
			TextRange: pdf.TextRange{Start: g.Start, End: g.End},
		}
		if i+1 < len(pts) {
			pg.XAdvance = (pts[i+1].X - pts[i].X) / size
			pg.YAdvance = (pts[i].Y - pts[i+1].Y) / size
		} else {
			pg.XAdvance = run.Face.Advance(g.ID)
		}
		glyphs[i] = pg
		emb.glyphs[pg.GlyphID] = struct{}{}
	}
	baseText(glyphs, run.Text)
	pushed := !t.IsIdentity()
	if pushed {
		d.s.PushTransform(t)
	}
	if shader != nil {
		d.s.SetStroke(nil)
		d.s.SetFill(&fill)
	}
	words := textWords(glyphs, run.Text)
	text := ligatureText(glyphs, run.Text)
	for _, w := range words {
		start := path.PointFromXY(pts[w[0]].X, pts[w[0]].Y)
		if shader == nil {
			d.s.DrawInvisibleGlyphs(start, glyphs[w[0]:w[1]], emb.font, text, size)
		} else {
			d.s.DrawGlyphs(start, glyphs[w[0]:w[1]], emb.font, text, size, false)
		}
	}
	if shader != nil {
		d.s.SetFill(nil)
	}
	if pushed {
		d.s.Pop()
	}
	return true
}

// textWords returns the ranges of the glyphs that the device writes as one
// string each, in the order that it writes them. A run from left to right
// is one string. A run that holds Arabic or Hebrew, or whose glyphs go back
// in the text, such as an address with a bracket at its end in a line of
// Arabic, has its glyphs in the order of the page, from left to right, so
// its words from right to left come last to first. A reader that takes the
// strings in the order of the file, such as pdftotext -raw, puts the
// letters of a word of Arabic in order, but not the words of a string. The
// device writes each word and each space of such a run as a string of its
// own, in the order of their text, so that a number or an address inside a
// line of Arabic keeps its place too.
func textWords(glyphs []pdf.Glyph, text string) [][2]int {
	if !rightToLeftText(text) && !goesBack(glyphs) {
		return [][2]int{{0, len(glyphs)}}
	}
	var words [][2]int
	start := 0
	for i, g := range glyphs {
		r := g.TextRange
		if r.Start >= r.End || r.End > len(text) || strings.TrimFunc(text[r.Start:r.End], unicode.IsSpace) != "" {
			continue
		}
		if start < i {
			words = append(words, [2]int{start, i})
		}
		words = append(words, [2]int{i, i + 1})
		start = i + 1
	}
	if start < len(glyphs) {
		words = append(words, [2]int{start, len(glyphs)})
	}
	// a word of punctuation or of digits inside a line from right to left,
	// such as ">)", has its glyphs from the last character to the first,
	// and a reader does not turn it around as it turns a word of Arabic, so
	// each of its glyphs is a string of its own
	split := make([][2]int, 0, len(words))
	for _, w := range words {
		if w[1]-w[0] < 2 || !rightToLeft(glyphs[w[0]:w[1]]) || rightToLeftText(wordText(glyphs[w[0]:w[1]], text)) {
			split = append(split, w)
			continue
		}
		for i := w[0]; i < w[1]; i++ {
			split = append(split, [2]int{i, i + 1})
		}
	}
	words = split
	first := func(w [2]int) int {
		at := len(text)
		for _, g := range glyphs[w[0]:w[1]] {
			at = min(at, g.TextRange.Start)
		}
		return at
	}
	slices.SortStableFunc(words, func(a, b [2]int) int {
		return first(a) - first(b)
	})
	return words
}

// failedFonts returns the key of each font whose subset the writer cannot
// make, with the glyphs that the pages drew. It makes the subset of each
// font in a file of its own.
func (e *encoder) failedFonts() map[font.SourceKey]bool {
	failed := map[font.SourceKey]bool{}
	for key, emb := range e.fonts {
		if emb == nil || len(emb.glyphs) == 0 {
			continue
		}
		if err := trySubset(emb); err != nil {
			e.log.Debug("pdfenc: no subset of the font, so its glyphs are paths", "err", err)
			failed[key] = true
		}
	}
	return failed
}

// trySubset writes a file of one page that draws the glyphs of emb, and
// returns the error of the writer.
func trySubset(emb *embedded) (err error) {
	defer func() {
		// a font is input from a stranger (D5)
		if r := recover(); r != nil {
			err = fmt.Errorf("writing the subset of a font: %v: %w", r, ivy.ErrFormat)
		}
	}()
	ids := make([]pdf.GlyphID, 0, len(emb.glyphs))
	for id := range emb.glyphs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	glyphs := make([]pdf.Glyph, len(ids))
	for i, id := range ids {
		glyphs[i] = pdf.Glyph{GlyphID: id, XAdvance: 1}
	}
	doc := pdf.NewDocument()
	page := doc.StartPage(pdf.DefaultPageSettings())
	s := page.Surface()
	s.DrawGlyphs(path.PointFromXY(0, 0), glyphs, emb.font, "", 10, false)
	s.Finish()
	page.Finish()
	if err := doc.Finish(io.Discard); err != nil {
		return fmt.Errorf("writing the subset of a font: %w", err)
	}
	return nil
}

// baseText gives the text of each cluster of several glyphs that holds a
// letter of a script from right to left to the widest glyph of the
// cluster, its base, and an empty range at the start of the cluster to its
// other glyphs.
//
// The writer of PDF gives the text of a cluster to its first glyph. In a
// cluster of Arabic or Hebrew, the first glyph is often a mark with no
// advance, such as the dots that Noto Naskh Arabic draws apart from their
// letter, or a damma. A reader that places the characters by their glyphs,
// such as pdftotext, then reads a gap in the word and breaks it in two, or
// puts the letter on another line. The rule holds in a run that also holds
// text from left to right, such as a number before a word of Arabic. Other
// clusters keep the ranges of their glyphs: their first glyph is the base.
func baseText(glyphs []pdf.Glyph, text string) {
	for i := 0; i < len(glyphs); {
		r := glyphs[i].TextRange
		j := i + 1
		for j < len(glyphs) && glyphs[j].TextRange == r {
			j++
		}
		if j-i > 1 && r.Start < r.End && r.End <= len(text) && rightToLeftText(text[r.Start:r.End]) {
			base := i
			for k := i + 1; k < j; k++ {
				if abs32(glyphs[k].XAdvance) > abs32(glyphs[base].XAdvance) {
					base = k
				}
			}
			splitCluster(glyphs[i:j], base-i, r.Start)
		}
		i = j
	}
}

// splitCluster gives the text of a cluster to its base, the glyph at the
// index base, and an empty range at the start of the cluster, start, to its
// other glyphs. A mark that keeps a character of its own has no width, and
// pdftotext breaks the word at it, or puts the letter of the mark on
// another line.
func splitCluster(cluster []pdf.Glyph, base, start int) {
	for k := range cluster {
		if k != base {
			cluster[k].TextRange = pdf.TextRange{Start: start, End: start}
		}
	}
}

// ligatureText gives each glyph that draws two letters or more of Arabic
// or Hebrew, such as the lam-alef of DejaVu Sans, its text in the order of
// the page, from left to right, and returns the text that the glyphs then
// refer to: text with the turned text of each such glyph after its end.
//
// A reader that places the characters by their glyphs, such as pdftotext
// or MuPDF, spreads the characters of one glyph over its width from left to
// right. It then reads a line of Arabic from right to left, and turns the
// characters of the glyph around: it reads "الأغذية" as "األغذية". A letter
// keeps the marks that follow it, such as a fatha. Call it after
// textWords, which orders the words by the ranges of the original text.
func ligatureText(glyphs []pdf.Glyph, text string) string {
	out := text
	for i, g := range glyphs {
		r := g.TextRange
		if r.Start >= r.End || r.End > len(text) {
			continue
		}
		turned, ok := turnLetters(text[r.Start:r.End])
		if !ok {
			continue
		}
		start := len(out)
		out += turned
		glyphs[i].TextRange = pdf.TextRange{Start: start, End: len(out)}
	}
	return out
}

// turnLetters returns s with its letters, each with the marks that follow
// it, in the other order, and reports whether s holds two letters or more
// of Arabic or Hebrew.
func turnLetters(s string) (string, bool) {
	var units []string
	for _, r := range s {
		if len(units) > 0 && unicode.Is(unicode.Mn, r) {
			units[len(units)-1] += string(r)
			continue
		}
		units = append(units, string(r))
	}
	if len(units) < 2 || !rightToLeftText(s) {
		return s, false
	}
	slices.Reverse(units)
	return strings.Join(units, ""), true
}

// rightToLeft reports whether the clusters of a run go from right to left:
// the start of the text of each cluster is below the start of the cluster
// before it, and at least one cluster follows another.
func rightToLeft(glyphs []pdf.Glyph) bool {
	down := false
	for i := 1; i < len(glyphs); i++ {
		a, b := glyphs[i-1].TextRange, glyphs[i].TextRange
		switch {
		case b.Start > a.Start:
			return false
		case b.Start < a.Start:
			down = true
		}
	}
	return down
}

// goesBack reports whether the text of a glyph starts before the text of
// the glyph before it.
func goesBack(glyphs []pdf.Glyph) bool {
	for i := 1; i < len(glyphs); i++ {
		if glyphs[i].TextRange.Start < glyphs[i-1].TextRange.Start {
			return true
		}
	}
	return false
}

// wordText returns the text of the glyphs, in the order of the glyphs.
func wordText(glyphs []pdf.Glyph, text string) string {
	var b strings.Builder
	for _, g := range glyphs {
		if r := g.TextRange; r.Start < r.End && r.End <= len(text) {
			b.WriteString(text[r.Start:r.End])
		}
	}
	return b.String()
}

// rightToLeftText reports whether s holds a letter of Arabic or of Hebrew.
func rightToLeftText(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Arabic, unicode.Hebrew) && unicode.IsLetter(r)
	})
}

// abs32 returns the absolute value of v.
func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
