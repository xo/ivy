package pptx

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/chart"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/ooxml"
)

// slide is a slide that a page builds: its parts, its theme and its colors.
type slide struct {
	p   *presentation
	ctx context.Context
	ref slideRef
	cfg ivy.Config

	// root, layout and master are the root elements of the parts. layout
	// and master are the zero Node when the slide has none.
	root, layout, master roxmltree.Node
	// pics, layoutPics and masterPics give the pictures of the parts.
	pics, layoutPics, masterPics *partPictures
	colors                       *drawingml.Colors
	scene                        *drawingml.Scene

	// styles holds the list styles of the text, by the kind of
	// placeholder: "title", "body" and "other".
	styles map[string]*drawingml.ListStyle
}

// page builds the scene of the slide n.
func (p *presentation) page(ctx context.Context, n int) (ivy.Page, error) {
	ref := p.slides[n]
	s := &slide{
		p:      p,
		ctx:    ctx,
		ref:    ref,
		cfg:    p.d.cfg,
		scene:  drawingml.NewScene(p.d.cfg),
		styles: make(map[string]*drawingml.ListStyle),
	}
	if err := s.read(); err != nil {
		return nil, fmt.Errorf("reading slide %d: %w", n+1, err)
	}
	s.build()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("reading slide %d: %w", n+1, err)
	}
	return &page{scene: s.scene, w: p.width, h: p.height, n: n}, nil
}

// read reads the parts of the slide: the slide, its layout, its master and
// its theme. A slide without a layout, a master or a theme draws with what
// it has, and the fault is logged.
func (s *slide) read() error {
	doc, err := s.p.part(s.ref.part)
	if err != nil {
		return err
	}
	s.root = doc.RootElement()
	s.pics = s.p.picturesOf(s.ref.part)
	log := s.cfg.Log()
	var theme *drawingml.Theme
	colorMap := map[string]string(nil)
	if name, ok := s.p.target(s.ref.part, relLayout); ok {
		if doc, err := s.p.part(name); err == nil {
			s.layout = doc.RootElement()
			s.layoutPics = s.p.picturesOf(name)
			if master, ok := s.p.target(name, relMaster); ok {
				if doc, err := s.p.part(master); err == nil {
					s.master = doc.RootElement()
					s.masterPics = s.p.picturesOf(master)
					if e, ok := child(s.master, "clrMap"); ok {
						colorMap = drawingml.ParseColorMap(e)
					}
					if name, ok := s.p.target(master, relTheme); ok {
						if theme, err = s.p.theme(name); err != nil {
							log.Debug("pptx: theme left out", "err", err)
						}
					}
				} else {
					log.Debug("pptx: master left out", "err", err)
				}
			}
		} else {
			log.Debug("pptx: layout left out", "err", err)
		}
	}
	for _, n := range []roxmltree.Node{s.layout, s.root} {
		if !n.IsElement() {
			continue
		}
		ovr, ok := child(n, "clrMapOvr")
		if !ok {
			continue
		}
		if e, ok := child(ovr, "overrideClrMapping"); ok {
			colorMap = drawingml.ParseColorMap(e)
		}
	}
	s.colors = &drawingml.Colors{Theme: theme, Map: colorMap}
	return nil
}

// child returns the first child element of n with the local name.
func child(n roxmltree.Node, name string) (roxmltree.Node, bool) {
	if !n.IsElement() {
		return roxmltree.Node{}, false
	}
	for c := range n.Children() {
		if c.IsElement() && c.TagName().Name() == name {
			return c, true
		}
	}
	return roxmltree.Node{}, false
}

// shapeTree returns the p:cSld/p:spTree of a part.
func shapeTree(root roxmltree.Node) (roxmltree.Node, bool) {
	cSld, ok := child(root, "cSld")
	if !ok {
		return roxmltree.Node{}, false
	}
	return child(cSld, "spTree")
}

// build adds the background and the shapes of the slide to the scene.
func (s *slide) build() {
	s.background()
	showMaster := attrBool(s.root, "showMasterSp", true)
	if showMaster && attrBool(s.layout, "showMasterSp", true) {
		if tree, ok := shapeTree(s.master); ok {
			s.tree(s.masterPics, true).Draw(tree, okage.IdentityTransform())
		}
	}
	if showMaster {
		if tree, ok := shapeTree(s.layout); ok {
			s.tree(s.layoutPics, true).Draw(tree, okage.IdentityTransform())
		}
	}
	if tree, ok := shapeTree(s.root); ok {
		s.tree(s.pics, false).Draw(tree, okage.IdentityTransform())
	}
	s.controls()
}

// attrBool returns the boolean attribute of n with the name, or def.
func attrBool(n roxmltree.Node, name string, def bool) bool {
	if !n.IsElement() {
		return def
	}
	switch ooxml.Attr(n, name) {
	case "0", "false":
		return false
	case "1", "true":
		return true
	}
	return def
}

// tree returns the drawer of a shape tree of the slide, of its layout or of
// its master.
func (s *slide) tree(pics *partPictures, master bool) *drawingml.Tree {
	t := &drawingml.Tree{
		Ctx:              s.ctx,
		Config:           s.cfg,
		Scene:            s.scene,
		Colors:           s.colors,
		TextStyle:        s.textStyle,
		TableStyles:      s.p.tableStyle,
		SkipPlaceholders: master,
		Word97Breaks:     true,
		LineBaselines:    true,
		Fields:           drawingml.Fields{SlideNumber: s.ref.number},
		Chart: func(frame roxmltree.Node, m okage.Transform, w, h float64) bool {
			return s.drawChart(frame, pics, m, w, h)
		},
	}
	// PowerPoint LTSC 2024 sets the text of a table with the other style of
	// the master over the default text style, where a text box takes the
	// default text style alone: 13.5 and 18 points in a deck that it made
	// with slides of 10 by 7.5 inches
	t.TableTextStyle = func() *drawingml.ListStyle { return s.textStyle(nil) }
	if pics != nil {
		t.Pictures = pics
		t.Diagram = func(frame roxmltree.Node) (drawingml.DiagramDrawing, bool) {
			return s.diagram(frame, pics)
		}
		t.Object = func(obj roxmltree.Node) *drawingml.Picture {
			return s.object(obj, pics)
		}
	}
	if !master {
		t.Inherit = s.inherit
		t.TextStyle = s.slideTextStyle
	}
	if pt, ok := s.backgroundFill(); ok {
		t.Background = &pt
		if box, ok := okage.RectFromXYWH(0, 0, float32(s.p.width), float32(s.p.height)); ok {
			t.BackgroundBox = box
		}
	}
	return t
}

// background adds the background of the slide: the first p:bg of the
// slide, of its layout and of its master.
func (s *slide) background() {
	pt, ok := s.backgroundFill()
	if !ok {
		return
	}
	box, ok := okage.RectFromXYWH(0, 0, float32(s.p.width), float32(s.p.height))
	if !ok {
		return
	}
	s.scene.AddFigure(&drawingml.Figure{
		Transform: okage.IdentityTransform(),
		W:         s.p.width,
		H:         s.p.height,
		Paths:     []drawingml.Path{{Path: okage.PathFromRect(box)}},
		Fill:      pt,
		Line:      drawingml.Line{Paint: drawingml.Paint{Kind: drawingml.PaintNone}},
	})
}

// backgroundFill returns the paint of the background of the slide: of the
// first p:bg of the slide, of its layout and of its master.
func (s *slide) backgroundFill() (drawingml.Paint, bool) {
	for _, part := range []struct {
		root roxmltree.Node
		pics *partPictures
	}{{s.root, s.pics}, {s.layout, s.layoutPics}, {s.master, s.masterPics}} {
		cSld, ok := child(part.root, "cSld")
		if !ok {
			continue
		}
		bg, ok := child(cSld, "bg")
		if !ok {
			continue
		}
		var pics drawingml.Pictures
		if part.pics != nil {
			pics = part.pics
		}
		if pt, ok := s.backgroundPaint(bg, pics); ok {
			return pt, true
		}
	}
	return drawingml.Paint{}, false
}

// backgroundPaint returns the paint of p:bg: its p:bgPr, or the style of
// the theme that its p:bgRef names.
func (s *slide) backgroundPaint(bg roxmltree.Node, pics drawingml.Pictures) (drawingml.Paint, bool) {
	if pr, ok := child(bg, "bgPr"); ok {
		pt, ok := s.colors.PaintIn(pr, pics)
		if ok && pt.Kind == drawingml.PaintGradient && pt.Gradient.Path != "" && attrBool(pr, "shadeToTitle", false) {
			// a path gradient that shades to the title is the path "rect"
			// with its focus on the box of the title, as PowerPoint draws
			// it: the color below the title changes only with the
			// distance to the title (libreoffice/pptx/tdf114848.pptx)
			if f, ok := s.titleFocus(); ok {
				pt.Gradient.Path = "rect"
				pt.Gradient.Focus = f
			}
		}
		return pt, ok
	}
	ref, ok := child(bg, "bgRef")
	if !ok {
		return drawingml.Paint{}, false
	}
	idx, _ := atoi(ooxml.Attr(ref, "idx"))
	colors := s.colors
	if v, ok := s.colors.In(ref); ok {
		colors = s.colors.WithPlaceholder(v)
	}
	if e, ok := s.colors.Theme.FillStyle(idx); ok {
		// a picture of the style is in the theme part
		return colors.PaintOf(e, s.colors.Theme.StylePictures())
	}
	// a reference without a style of the theme is the color of the
	// reference
	if v, ok := s.colors.In(ref); ok {
		return drawingml.Solid(v), true
	}
	return drawingml.Paint{}, false
}

// titleFocus returns the box of the title placeholder of the slide, of its
// layout or of its master, the first that gives one, as insets of the
// slide.
func (s *slide) titleFocus() (drawingml.Insets, bool) {
	w, h := s.p.width, s.p.height
	if !(w > 0 && h > 0) {
		return drawingml.Insets{}, false
	}
	for _, root := range []roxmltree.Node{s.root, s.layout, s.master} {
		tree, ok := shapeTree(root)
		if !ok {
			continue
		}
		for e := range tree.Children() {
			ph, ok := placeholderOf(e)
			if !ok || (ph.Type != "title" && ph.Type != "ctrTitle") {
				continue
			}
			sp, ok := child(e, "spPr")
			if !ok {
				break
			}
			xf, ok := child(sp, "xfrm")
			if !ok {
				break
			}
			x := drawingml.ParseXfrm(xf)
			if x.W <= 0 || x.H <= 0 {
				break
			}
			return drawingml.Insets{L: x.X / w, T: x.Y / h, R: 1 - (x.X+x.W)/w, B: 1 - (x.Y+x.H)/h}, true
		}
	}
	return drawingml.Insets{}, false
}

// styleKind returns the kind of the list style of the text of a
// placeholder: "title", "body" or "other".
func styleKind(ph *drawingml.Placeholder) string {
	if ph == nil {
		return "other"
	}
	switch ph.Type {
	case "title", "ctrTitle":
		return "title"
	case "dt", "ftr", "sldNum", "hdr":
		return "other"
	}
	return "body"
}

// textStyle returns the list style of the text of a placeholder, or of a
// shape that is not a placeholder: the default text style of the
// presentation, with the text style of the master over it.
func (s *slide) textStyle(ph *drawingml.Placeholder) *drawingml.ListStyle {
	kind := styleKind(ph)
	if st, ok := s.styles[kind]; ok {
		return st
	}
	var st drawingml.ListStyle
	if s.p.hasDefaults {
		st.Over(s.colors.ParseListStyle(s.p.defaults))
	}
	if tx, ok := child(s.master, "txStyles"); ok {
		if e, ok := child(tx, kind+"Style"); ok {
			ls := s.colors.ParseListStyle(e)
			if s.masterPics != nil {
				// a picture bullet of the master is a picture of the master
				ls.ResolvePictures(s.masterPics)
			}
			st.Over(ls)
		}
	}
	s.styles[kind] = &st
	return &st
}

// slideTextStyle returns the list style of the text of a placeholder of a
// slide, or of a shape of a slide that is not a placeholder. PowerPoint
// gives such a shape, a text box, the default text style of the
// presentation, without the other style of the master, which is for the
// shapes of the master and of the layouts, and for the tables.
func (s *slide) slideTextStyle(ph *drawingml.Placeholder) *drawingml.ListStyle {
	if ph != nil || !s.p.hasDefaults {
		return s.textStyle(ph)
	}
	if st, ok := s.styles["slide"]; ok {
		return st
	}
	var st drawingml.ListStyle
	st.Over(s.colors.ParseListStyle(s.p.defaults))
	s.styles["slide"] = &st
	return &st
}

// masterType returns the type of the placeholder of the master that a
// placeholder of the type inherits from.
func masterType(typ string) string {
	switch typ {
	case "ctrTitle", "title":
		return "title"
	case "dt", "ftr", "sldNum", "hdr":
		return typ
	}
	return "body"
}

// inherit returns the placeholders of the layout and of the master that a
// placeholder of the slide inherits from.
func (s *slide) inherit(ph drawingml.Placeholder) []drawingml.Inherited {
	var out []drawingml.Inherited
	typ := ph.Type
	if tree, ok := shapeTree(s.layout); ok {
		if n, lph, ok := findPlaceholder(tree, ph, true); ok {
			out = append(out, drawingml.Inherited{Node: n, Pictures: s.layoutPics})
			typ = lph.Type
		}
	}
	if tree, ok := shapeTree(s.master); ok {
		if n, _, ok := findPlaceholder(tree, drawingml.Placeholder{Type: typ}, false); ok {
			out = append(out, drawingml.Inherited{Node: n, Pictures: s.masterPics})
		}
	}
	return out
}

// findPlaceholder returns the shape of the tree with the placeholder that
// matches ph: the same index when byIdx is set and ph has one, else the
// same type, else the same type of the master.
func findPlaceholder(tree roxmltree.Node, ph drawingml.Placeholder, byIdx bool) (roxmltree.Node, drawingml.Placeholder, bool) {
	type candidate struct {
		n  roxmltree.Node
		ph drawingml.Placeholder
	}
	var list []candidate
	for e := range tree.Children() {
		if !e.IsElement() {
			continue
		}
		if p, ok := placeholderOf(e); ok {
			list = append(list, candidate{e, p})
		}
	}
	if byIdx && ph.HasIdx {
		for _, c := range list {
			if c.ph.HasIdx && c.ph.Idx == ph.Idx {
				return c.n, c.ph, true
			}
		}
	}
	for _, c := range list {
		if c.ph.Type == ph.Type {
			return c.n, c.ph, true
		}
	}
	for _, c := range list {
		if masterType(c.ph.Type) == masterType(ph.Type) {
			return c.n, c.ph, true
		}
	}
	return roxmltree.Node{}, drawingml.Placeholder{}, false
}

// placeholderOf returns the placeholder of a shape, from its p:nvPr.
func placeholderOf(n roxmltree.Node) (drawingml.Placeholder, bool) {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		nvPr, ok := child(e, "nvPr")
		if !ok {
			continue
		}
		ph, ok := child(nvPr, "ph")
		if !ok {
			return drawingml.Placeholder{}, false
		}
		p := drawingml.Placeholder{Type: ooxml.Attr(ph, "type")}
		if p.Type == "" {
			p.Type = "obj"
		}
		if v, ok := atoi(ooxml.Attr(ph, "idx")); ok {
			p.Idx, p.HasIdx = v, true
		}
		return p, true
	}
	return drawingml.Placeholder{}, false
}

// drawChart draws the chart of a graphic frame of the part of pics, in the
// box of w by h points of the space m. internal/chart draws it (D27),
// with the theme and the fonts of the slide. It returns false for a
// chart that cannot be read, which the tree logs and leaves out.
func (s *slide) drawChart(frame roxmltree.Node, pics *partPictures, m okage.Transform, w, h float64) bool {
	if pics == nil {
		return false
	}
	id := ""
	for e := range frame.Descendants() {
		if e.IsElement() && e.TagName().Name() == "chart" {
			id = ooxml.Attr(e, "id")
			break
		}
	}
	r, ok := pics.rels[id]
	if id == "" || !ok || r.External {
		return false
	}
	rect, ok := okage.RectFromXYWH(0, 0, float32(w), float32(h))
	if !ok {
		return false
	}
	buf, err := s.p.d.doc.ReadPart(r.Target)
	var ch *chart.Chart
	if err == nil {
		// a chart of Office 2016 without a chart area of its own has no
		// fill and no border in PowerPoint, which does not draw the chart
		// area of the style part as Word and Excel do
		// (libreoffice/pptx/funnel-chart.pptx and
		// libreoffice/pptx/forum-mso-de-138303.pptx), so the chart takes no
		// Style
		// the theme override of the chart part goes over the theme of the
		// slide (page 8 of
		// poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx)
		theme := s.colors.Theme
		if name, ok := s.p.target(r.Target, relThemeOverride); ok {
			if o, err := s.p.theme(name); err == nil {
				theme = theme.Override(o)
			}
		}
		ch, err = chart.Parse(buf, chart.Options{
			Theme:      theme,
			Config:     s.cfg,
			Fonts:      fontdb.Of(s.cfg),
			Pictures:   s.p.picturesOf(r.Target),
			Width:      w,
			Height:     h,
			Office2007: s.p.office2007,
		})
	}
	if err != nil {
		s.cfg.Log().Debug("pptx: chart left out", "part", r.Target, "err", err)
		return false
	}
	s.scene.Add(m, func(ctx context.Context, dev display.Device, _ float64) error {
		return ch.Draw(ctx, dev, rect)
	})
	return true
}

// diagram returns the drawing of a diagram of SmartArt: the part
// dsp:drawing that the extension dsp:dataModelExt of its data part names,
// with that data part. A diagram without a drawing gives its layout
// definition, its style and its colors instead, which internal/drawingml
// lays out (D76).
func (s *slide) diagram(frame roxmltree.Node, pics *partPictures) (drawingml.DiagramDrawing, bool) {
	var ids roxmltree.Node
	for e := range frame.Descendants() {
		if e.IsElement() && e.TagName().Name() == "relIds" {
			ids = e
			break
		}
	}
	if ids.Document() == nil {
		return drawingml.DiagramDrawing{}, false
	}
	part := func(id string) (roxmltree.Node, string, bool) {
		r, ok := pics.rels[id]
		if id == "" || !ok || r.External {
			return roxmltree.Node{}, "", false
		}
		doc, err := s.p.part(r.Target)
		if err != nil {
			return roxmltree.Node{}, "", false
		}
		return doc.RootElement(), r.Target, true
	}
	data, dataName, ok := part(ooxml.Attr(ids, "dm"))
	if !ok {
		return drawingml.DiagramDrawing{}, false
	}
	dd := drawingml.DiagramDrawing{Data: data, DataPictures: s.p.picturesOf(dataName)}
	var drawingID string
	for e := range data.Descendants() {
		if e.IsElement() && e.TagName().Name() == "dataModelExt" {
			drawingID = ooxml.Attr(e, "relId")
			break
		}
	}
	if drawing, target, ok := part(drawingID); ok {
		for e := range drawing.Children() {
			if e.IsElement() && e.TagName().Name() == "spTree" {
				dd.Tree, dd.Pictures = e, s.p.picturesOf(target)
				break
			}
		}
	}
	dd.Layout, _, _ = part(ooxml.Attr(ids, "lo"))
	dd.Style, _, _ = part(ooxml.Attr(ids, "qs"))
	dd.ColorsDef, _, _ = part(ooxml.Attr(ids, "cs"))
	if dd.Tree.Document() == nil && dd.Layout.Document() == nil {
		return drawingml.DiagramDrawing{}, false
	}
	return dd, true
}

// page is a slide on a page.
type page struct {
	scene *drawingml.Scene
	w, h  float64
	n     int
}

// The interfaces that a page implements.
var (
	_ ivy.Page       = (*page)(nil)
	_ display.Drawer = (*page)(nil)
)

// Size satisfies the ivy.Page interface: the size of the slide in points.
func (p *page) Size() (float32, float32) {
	return float32(p.w), float32(p.h)
}

// Render satisfies the ivy.Page interface.
func (p *page) Render(ctx context.Context, dst *okage.Pixmap, t okage.Transform) error {
	return p.draw(ctx, display.NewOkage(dst, t), t)
}

// Draw satisfies the display.Drawer interface (D58).
func (p *page) Draw(ctx context.Context, d display.Device, res float32) error {
	d.Save()
	defer d.Restore()
	return p.draw(ctx, d, okage.TransformFromScale(res, res))
}

// draw draws the slide onto dev, whose user space is the space of the slide
// in points. t maps that space onto the pixels of the target, and sets the
// resolution of the pictures and the text.
func (p *page) draw(ctx context.Context, dev display.Device, t okage.Transform) (err error) {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rendering slide %d: %w", p.n+1, err)
	}
	defer func() {
		if r := recover(); r != nil {
			err = &ivy.PartialError{Err: fmt.Errorf("rendering slide %d: panic: %v: %w", p.n+1, r, ivy.ErrFormat)}
		}
	}()
	// the slide is clipped to its box, as a slide show shows it
	if box, ok := okage.RectFromXYWH(0, 0, float32(p.w), float32(p.h)); ok {
		dev.ClipPath(okage.PathFromRect(box), okage.FillRuleWinding)
	}
	err = p.scene.Draw(ctx, dev, t)
	if pe, ok := errors.AsType[*ivy.PartialError](err); ok {
		return &ivy.PartialError{Err: fmt.Errorf("rendering slide %d: %w", p.n+1, pe.Err)}
	}
	if err != nil {
		return fmt.Errorf("rendering slide %d: %w", p.n+1, err)
	}
	return nil
}

// object returns the picture of the embedded object obj, such as p:oleObj:
// the v:imagedata of the shape of the legacy VML drawing of the part whose
// ID or o:spid is the spid of obj. PowerPoint 2007 can give the shape a
// name as its ID and the spid as o:spid
// (poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx). It returns
// nil when the part has no such picture.
func (s *slide) object(obj roxmltree.Node, pics *partPictures) *drawingml.Picture {
	spid := ooxml.Attr(obj, "spid")
	if spid == "" {
		return nil
	}
	for _, r := range pics.rels {
		if r.External || !strings.HasSuffix(r.Type, "/vmlDrawing") {
			continue
		}
		doc, err := s.p.part(r.Target)
		if err != nil {
			s.cfg.Log().Debug("pptx: VML drawing left out", "part", r.Target, "err", err)
			continue
		}
		for e := range doc.RootElement().Descendants() {
			if !e.IsElement() || e.TagName().Name() != "shape" || (ooxml.Attr(e, "id") != spid && ooxml.Attr(e, "spid") != spid) {
				continue
			}
			for d := range e.Children() {
				if d.IsElement() && d.TagName().Name() == "imagedata" {
					return s.p.picturesOf(r.Target).Picture(ooxml.Attr(d, "relid"))
				}
			}
			return nil
		}
	}
	return nil
}
