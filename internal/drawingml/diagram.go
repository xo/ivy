package drawingml

import (
	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/smartart"
)

// DrawDiagram draws the diagram of SmartArt dd in a frame of w by h points,
// with the transform m from the space of the frame onto the space of the
// scene. It draws the background of the diagram, and then the shapes of
// its drawing. A diagram whose drawing is missing, empty or stale against
// its data model takes the shapes of the layout of internal/smartart, from
// the parts of the diagram, as PowerPoint does (D76, D89). A stale drawing
// that the layout cannot replace is drawn as it is.
func (t *Tree) DrawDiagram(dd DiagramDrawing, m okage.Transform, w, h float64) {
	if valid(dd.Data) {
		t.diagramBackground(dd.Data, m, w, h)
	}
	tree, pics := dd.Tree, dd.Pictures
	if why, stale := smartart.Stale(dd.Data, tree); stale {
		doc, ok := t.layoutDiagram(dd, w, h)
		switch {
		case ok:
			t.log().Debug("drawingml: diagram laid out again", "why", why)
			tree, _ = child(doc.RootElement(), "spTree")
			pics = dd.DataPictures
		case !hasShapes(tree):
			t.log().Debug("drawingml: diagram without a drawing left out")
			return
		default:
			t.log().Debug("drawingml: stale drawing of a diagram kept", "why", why)
		}
	}
	if !valid(tree) {
		return
	}
	t.group(tree, rootSpace(m), Paint{Kind: PaintNone}, 1, pics)
}

// valid reports whether n is a node of a document, and not the zero node.
func valid(n roxmltree.Node) bool {
	return n.Document() != nil
}

// hasShapes reports whether the shape tree n holds a shape.
func hasShapes(n roxmltree.Node) bool {
	if !valid(n) {
		return false
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "sp", "grpSp", "pic", "cxnSp", "graphicFrame":
			return true
		}
	}
	return false
}

// layoutDiagram lays out the diagram dd in a frame of w by h points, and
// returns its shapes as a part dsp:drawing.
func (t *Tree) layoutDiagram(dd DiagramDrawing, w, h float64) (*roxmltree.Document, bool) {
	if !valid(dd.Data) || !valid(dd.Layout) {
		return nil, false
	}
	lim := t.Config.Limits.WithDefaults()
	m := &textMeasure{db: fontdb.Of(t.Config), theme: t.Colors.Theme, faces: map[faceKey]*font.Face{}}
	text, ok := smartart.Drawing(smartart.Parts{
		Data:   dd.Data,
		Layout: dd.Layout,
		Style:  dd.Style,
		Colors: dd.ColorsDef,
	}, smartart.Options{
		Width:    w,
		Height:   h,
		MaxNodes: max(min(lim.MaxObjects, 1<<14), 64),
		Measure:  m.width,
		TextRect: func(prst string, adj map[string]float64, w, h float64) (float64, float64, float64, float64) {
			return presetTextInsets(prst, adj, w, h, t)
		},
	})
	if !ok {
		return nil, false
	}
	opts := roxmltree.DefaultParsingOptions()
	opts.NodesLimit = 1 << 20
	doc, err := roxmltree.ParseWithOptions(text, opts)
	if err != nil {
		t.log().Debug("drawingml: layout of a diagram left out", "err", err)
		return nil, false
	}
	return doc, true
}

// presetTextInsets returns the insets of the text rectangle of the preset
// geometry prst of w by h points, with the adjust values adj.
func presetTextInsets(prst string, adj map[string]float64, w, h float64, t *Tree) (float64, float64, float64, float64) {
	g, ok := Preset(prst)
	if !ok || !(w > 0) || !(h > 0) {
		return 0, 0, 0, 0
	}
	var guides []Guide
	for name, v := range adj {
		guides = append(guides, AdjustValue(name, v))
	}
	_, r := Evaluated(g, guides, w, h, t.log())
	l, top := float64(r.Left()), float64(r.Top())
	return max(l, 0), max(top, 0), max(w-float64(r.Right()), 0), max(h-float64(r.Bottom()), 0)
}

// textMeasure measures the text of a diagram with the fonts of a database.
type textMeasure struct {
	db    *svg.FontDatabase
	theme *Theme
	faces map[faceKey]*font.Face
}

// width returns the width in points of text in the font name of the size
// size. The name "" is the minor font of the theme.
func (m *textMeasure) width(text, name string, size float64, bold, italic bool) float64 {
	name = ThemeFont(name, m.theme)
	if name == "" {
		name = "Calibri"
	}
	face := wordArtFace(m.db, m.faces, name, bold, italic)
	if face == nil {
		return float64(len(text)) * size * 0.5
	}
	var w float32
	for _, r := range text {
		gid, ok := face.Glyph(r)
		if !ok {
			// another font draws the character, near this width
			if r >= 0x2e80 {
				w++
			} else {
				w += 0.5
			}
			continue
		}
		w += face.Advance(gid)
	}
	return float64(w) * size
}
