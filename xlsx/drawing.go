package xlsx

import (
	"context"
	"math"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/xo/okage"
	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/chart"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/sheet"
)

// emuPerPoint is the number of English Metric Units in a point.
const emuPerPoint = 12700

// maxDrawingObjects bounds the images and the charts of a workbook.
const maxDrawingObjects = 4096

// imageExts are the extensions of the images that the layout draws.
var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
	".tif": true, ".tiff": true, ".webp": true, ".svg": true, ".emf": true, ".wmf": true,
}

// anchor is the cell of a corner of a drawing object, with its offset in
// points.
type anchor struct {
	row, col int
	dx, dy   float64
}

// readAnchor reads xdr:from or xdr:to.
func readAnchor(n roxmltree.Node) anchor {
	var a anchor
	for c := range n.Children() {
		// v is an int64, so that an offset in EMU fits on a computer of 32
		// bits too.
		var v int64
		if s := strings.TrimSpace(nodeText(c)); s != "" {
			for _, r := range s {
				if r < '0' || r > '9' {
					v = 0
					break
				}
				if v < 1<<40 {
					v = v*10 + int64(r-'0')
				}
			}
		}
		switch local(c) {
		case "col":
			a.col = int(min(v, sheet.MaxCols-1))
		case "row":
			a.row = int(min(v, sheet.MaxRows-1))
		case "colOff":
			a.dx = float64(v) / emuPerPoint
		case "rowOff":
			a.dy = float64(v) / emuPerPoint
		}
	}
	return a
}

// readDrawing reads the drawing part of a worksheet: its pictures, its
// charts and its shapes, each anchored at a cell. A shape that does not
// print, whose xdr:clientData has fPrintsWithSheet 0, is left out, and so
// is a hidden one.
func (b *book) readDrawing(sh *sheet.Sheet, part string) {
	doc, err := b.parsePart(part)
	if err != nil {
		return
	}
	for n := range doc.RootElement().Children() {
		kind := local(n)
		if kind != "twoCellAnchor" && kind != "oneCellAnchor" && kind != "absoluteAnchor" {
			continue
		}
		if b.objects >= maxDrawingObjects {
			return
		}
		var from, to anchor
		var hasTo bool
		var cx, cy float64
		var objs []roxmltree.Node
		var shape roxmltree.Node
		hasShape, prints := false, true
		for c := range n.Children() {
			switch local(c) {
			case "from":
				from = readAnchor(c)
			case "to":
				to, hasTo = readAnchor(c), true
			case "ext":
				cx, cy = number(c, "cx", 0)/emuPerPoint, number(c, "cy", 0)/emuPerPoint
			case "pos":
				from.dx, from.dy = number(c, "x", 0)/emuPerPoint, number(c, "y", 0)/emuPerPoint
			case "pic", "graphicFrame":
				if !hiddenObject(c) {
					objs = append(objs, c)
				}
			case "AlternateContent":
				objs = append(objs, alternates(c)...)
			case "sp", "grpSp", "cxnSp":
				if !hiddenObject(c) {
					shape, hasShape = c, true
				}
			case "clientData":
				prints = flag(c, "fPrintsWithSheet", true)
			}
		}
		if !prints || (len(objs) == 0 && !hasShape) {
			continue
		}
		// Excel prints the offset of an anchor in a row of a fixed height at
		// the scale of the rows: the logo of
		// libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx starts 52.5
		// points into a row of 117 points of Arial of 10 points, and prints
		// 50.9 points into it
		if k := sh.RowScale; k > 0 {
			if fixedRow(sh, from.row) {
				from.dy *= k
			}
			if fixedRow(sh, to.row) {
				to.dy *= k
			}
		}
		img := sheet.Image{Row: from.row, Col: from.col, DX: from.dx, DY: from.dy, Width: cx, Height: cy}
		if hasTo {
			img.Width, img.Height = b.span(sh, from, to)
		}
		if img.Width <= 0 || img.Height <= 0 || img.Width > 14400 || img.Height > 14400 {
			continue
		}
		// the first object that shows wins. A chart that cannot be read
		// gives way to the next object, such as the picture of the
		// fallback of a chart of Office 2016, and shows as a frame when it
		// is the last one.
		shown := false
		if len(objs) == 0 {
			shown = b.shape(&img, n, shape, part)
		}
		for i, obj := range objs {
			try := img
			switch local(obj) {
			case "pic":
				// the scene of a shape crops a picture, as the layout
				// cannot
				if cropped(obj) {
					shown = b.shape(&try, n, obj, part)
				}
				if !shown {
					shown = b.picture(&try, obj, part)
				}
			case "graphicFrame":
				if isDiagram(obj) {
					shown = b.diagram(&try, obj, part)
					break
				}
				shown = b.chart(&try, obj, part) && (try.Object != "" || i == len(objs)-1)
			}
			if shown {
				img = try
				break
			}
		}
		if !shown {
			continue
		}
		b.objects++
		sh.Images = append(sh.Images, img)
	}
}

// hiddenObject reports whether the object n of a drawing is hidden: Excel
// does not show or print it. The frame of the comment of the cell A1 of
// poi/xlsx/51850.xlsx is such a shape, and Excel prints no frame.
func hiddenObject(n roxmltree.Node) bool {
	for c := range n.Children() {
		if !strings.HasPrefix(local(c), "nv") {
			continue
		}
		for d := range c.Children() {
			if local(d) == "cNvPr" {
				return flag(d, "hidden", false)
			}
		}
	}
	return false
}

// alternates returns the objects of an mc:AlternateContent of a drawing,
// in the order to try them: the frames of a chart of Office 2016 (chartex)
// of its choices, then the pictures and the frames of its fallback.
func alternates(n roxmltree.Node) []roxmltree.Node {
	var out []roxmltree.Node
	for c := range n.Children() {
		if local(c) != "Choice" {
			continue
		}
		for d := range c.Descendants() {
			if local(d) == "graphicFrame" && isChartex(d) {
				out = append(out, d)
				break
			}
		}
	}
	for c := range n.Children() {
		if local(c) != "Fallback" {
			continue
		}
		for d := range c.Children() {
			if local(d) == "pic" || local(d) == "graphicFrame" {
				out = append(out, d)
			}
		}
	}
	return out
}

// isChartex reports whether the frame holds a chart of Office 2016.
func isChartex(frame roxmltree.Node) bool {
	for d := range frame.Descendants() {
		if local(d) == "graphicData" && strings.HasSuffix(attr(d, "uri"), "/chartex") {
			return true
		}
	}
	return false
}

// isDiagram reports whether the frame holds a diagram of SmartArt.
func isDiagram(frame roxmltree.Node) bool {
	for d := range frame.Descendants() {
		if local(d) == "graphicData" && strings.HasSuffix(attr(d, "uri"), "/diagram") {
			return true
		}
	}
	return false
}

// diagram reads the diagram of SmartArt of xdr:graphicFrame into img, as
// an object that internal/drawingml draws as it draws the diagrams of a
// slide: the drawing that the extension dsp:dataModelExt of the data part
// names, or the layout of the parts of the diagram when the drawing is
// missing or stale (D76, D89). It returns false for a frame whose diagram
// draws nothing.
func (b *book) diagram(img *sheet.Image, frame roxmltree.Node, part string) bool {
	var ids roxmltree.Node
	var box drawingml.Xfrm
	for d := range frame.Descendants() {
		switch local(d) {
		case "relIds":
			ids = d
		case "xfrm":
			if !box.OK {
				box = drawingml.ParseXfrm(d)
			}
		}
	}
	if ids.Document() == nil {
		return false
	}
	if !box.OK || !(box.W > 0) || !(box.H > 0) {
		box = drawingml.Xfrm{W: img.Width, H: img.Height, OK: true}
	}
	read := func(id string) (roxmltree.Node, string, bool) {
		target, ok := b.sheetRel(part, id)
		if id == "" || !ok {
			return roxmltree.Node{}, "", false
		}
		doc, err := b.parsePart(target)
		if err != nil {
			b.cfg.Log().Debug("xlsx: diagram part left out", "part", target, "err", err)
			return roxmltree.Node{}, "", false
		}
		return doc.RootElement(), target, true
	}
	data, dataPart, ok := read(attr(ids, "dm"))
	if !ok {
		return false
	}
	dd := drawingml.DiagramDrawing{Data: data, DataPictures: b.pictures(dataPart)}
	var drawingID string
	for e := range data.Descendants() {
		if local(e) == "dataModelExt" {
			drawingID = attr(e, "relId")
			break
		}
	}
	if drawing, target, ok := read(drawingID); ok {
		for e := range drawing.Children() {
			if local(e) == "spTree" {
				dd.Tree, dd.Pictures = e, b.pictures(target)
				break
			}
		}
	}
	dd.Layout, _, _ = read(attr(ids, "lo"))
	dd.Style, _, _ = read(attr(ids, "qs"))
	dd.ColorsDef, _, _ = read(attr(ids, "cs"))
	scene := drawingml.NewScene(b.cfg)
	tree := &drawingml.Tree{
		Ctx:      b.ctx,
		Config:   b.cfg,
		Scene:    scene,
		Colors:   &drawingml.Colors{Theme: b.theme},
		Pictures: dd.Pictures,
	}
	sx, sy := img.Width/box.W, img.Height/box.H
	tree.DrawDiagram(dd, okage.TransformFromScale(float32(sx), float32(sy)), box.W, box.H)
	if scene.Len() == 0 {
		return false
	}
	name := "diagram" + strconv.Itoa(b.objects+1)
	if b.chartObjects == nil {
		b.chartObjects = make(map[string]layout.Object)
		b.chartParts = make(map[string]string)
	}
	b.chartObjects[name] = &sceneObject{scene: scene, w: img.Width, h: img.Height}
	img.Object = name
	return true
}

// partPictures gives the pictures of the relationships of a part to
// internal/drawingml.
type partPictures struct {
	b    *book
	part string
}

// The interfaces that a partPictures implements.
var _ drawingml.Pictures = (*partPictures)(nil)

// pictures returns the pictures of the part name.
func (b *book) pictures(name string) *partPictures {
	return &partPictures{b: b, part: name}
}

// Picture satisfies the drawingml.Pictures interface. It returns the
// picture of the part that the relationship id targets.
func (pp *partPictures) Picture(id string) *drawingml.Picture {
	target, ok := pp.b.sheetRel(pp.part, id)
	if !ok {
		return nil
	}
	buf, err := pp.b.doc.ReadPart(target)
	if err != nil {
		pp.b.cfg.Log().Debug("xlsx: picture left out", "part", target, "err", err)
		return nil
	}
	return drawingml.NewPicture(buf, pp.b.cfg)
}

// span returns the width and the height of an object from the anchor from
// to the anchor to. The sheet is sorted.
func (b *book) span(sh *sheet.Sheet, from, to anchor) (float64, float64) {
	w := to.dx - from.dx
	for c := from.col; c < to.col && c-from.col < 1024; c++ {
		w += sh.ColWidth(c)
	}
	h := to.dy - from.dy
	for r := from.row; r < to.row && r-from.row < 4096; r++ {
		h += sh.RowHeight(r)
	}
	return w, h
}

// picture reads the image of xdr:pic into img. It returns false for a
// picture that the layout cannot show.
func (b *book) picture(img *sheet.Image, pic roxmltree.Node, part string) bool {
	var id string
	for d := range pic.Descendants() {
		if local(d) == "blip" {
			id = attr(d, "embed")
			break
		}
	}
	target, ok := b.sheetRel(part, id)
	if !ok || !imageExts[strings.ToLower(path.Ext(target))] {
		return false
	}
	if _, ok := b.files[target]; !ok {
		buf, err := b.doc.ReadPart(target)
		if err != nil {
			return false
		}
		b.files[target] = buf
	}
	img.Path = target
	return true
}

// fixedRow reports whether the row i of the sorted sheet sh has a height
// of its own, which Excel does not fit to its cells.
func fixedRow(sh *sheet.Sheet, i int) bool {
	k := sort.Search(len(sh.Rows), func(j int) bool { return sh.Rows[j].Index >= i })
	return k < len(sh.Rows) && sh.Rows[k].Index == i && !sh.Rows[k].Fit && sh.Rows[k].Height > 0
}

// cropped reports whether the picture pic shows a part of its image: its
// a:srcRect cuts a side.
func cropped(pic roxmltree.Node) bool {
	for d := range pic.Descendants() {
		if local(d) != "srcRect" {
			continue
		}
		for _, k := range []string{"l", "t", "r", "b"} {
			if number(d, k, 0) != 0 {
				return true
			}
		}
	}
	return false
}

// shape reads the shape, the group, the connector or the picture of the
// anchor n into img, as an object that internal/drawingml draws as it
// draws the shapes of a slide, with the pictures of the drawing part. The
// box of the shape fills the box of its anchor. It returns false for a
// shape that draws nothing.
func (b *book) shape(img *sheet.Image, anchor, shape roxmltree.Node, part string) bool {
	var box drawingml.Xfrm
	for d := range shape.Descendants() {
		if local(d) == "xfrm" {
			box = drawingml.ParseXfrm(d)
			break
		}
	}
	if !box.OK || !(box.W > 0) || !(box.H > 0) {
		return false
	}
	scene := drawingml.NewScene(b.cfg)
	tree := &drawingml.Tree{
		Ctx:    b.ctx,
		Config: b.cfg,
		Scene:  scene,
		Colors: &drawingml.Colors{Theme: b.theme},
	}
	tree.Pictures = b.pictures(part)
	sx, sy := img.Width/box.W, img.Height/box.H
	tree.Draw(anchor, okage.TransformFromRow(float32(sx), 0, 0, float32(sy), float32(-box.X*sx), float32(-box.Y*sy)))
	if scene.Len() == 0 {
		return false
	}
	name := "shape" + strconv.Itoa(b.objects+1)
	if b.chartObjects == nil {
		b.chartObjects = make(map[string]layout.Object)
		b.chartParts = make(map[string]string)
	}
	b.chartObjects[name] = &sceneObject{scene: scene, w: img.Width, h: img.Height}
	img.Object = name
	return true
}

// sceneScale is the number of pixels for a point that the pictures and the
// text of a shape take for their resolution, before the transform of the
// page.
const sceneScale = 2

// sceneObject is a shape of a sheet as an object of the layout.
type sceneObject struct {
	scene *drawingml.Scene
	w, h  float64
}

// Size satisfies the interface Object of the layout.
func (o *sceneObject) Size() (float64, float64) {
	return o.w, o.h
}

// Draw satisfies the interface Object of the layout. It draws the scene
// onto rect.
func (o *sceneObject) Draw(ctx context.Context, dev display.Device, rect okage.Rect) error {
	rw, rh := float64(rect.Width()), float64(rect.Height())
	if !(rw > 0) || !(rh > 0) || math.IsInf(rw, 0) || math.IsInf(rh, 0) {
		return nil
	}
	m := okage.TransformFromRow(float32(rw/o.w), 0, 0, float32(rh/o.h), rect.X(), rect.Y())
	dev.Save()
	defer dev.Restore()
	dev.Concat(m)
	return o.scene.Draw(ctx, dev, okage.TransformFromScale(sceneScale, sceneScale).PreConcat(m))
}

// chart reads the chart of xdr:graphicFrame into img. It returns false for
// a frame that holds no chart. A chart that cannot be read shows as a frame
// with the title of the chart.
func (b *book) chart(img *sheet.Image, frame roxmltree.Node, part string) bool {
	var id string
	for d := range frame.Descendants() {
		if local(d) == "chart" && attr(d, "id") != "" {
			id = attr(d, "id")
			break
		}
	}
	target, ok := b.sheetRel(part, id)
	if !ok {
		return false
	}
	if obj := b.chartObject(target, img.Width, img.Height); obj != nil {
		name := "chart" + strconv.Itoa(b.objects+1)
		if b.chartObjects == nil {
			b.chartObjects = make(map[string]layout.Object)
			b.chartParts = make(map[string]string)
		}
		b.chartObjects[name] = obj
		b.chartParts[name] = target
		img.Object = name
		return true
	}
	img.Label = "Chart"
	if title := b.chartTitle(target); title != "" {
		img.Label = "Chart: " + title
	}
	return true
}

// chartObject returns the object that draws the chart part in a frame of w
// by h points, or nil when the part cannot be read. internal/chart draws it
// (D27), with the colors of the theme of the workbook and the
// fonts of the program.
func (b *book) chartObject(part string, w, h float64) layout.Object {
	buf, err := b.doc.ReadPart(part)
	var ch *chart.Chart
	if err == nil {
		ch, err = chart.Parse(buf, chart.Options{
			Theme:        b.theme,
			Config:       b.cfg,
			Fonts:        fontdb.Of(b.cfg),
			SourceFormat: b.sourceFormat,
			SourceCells:  b.sourceCells,
			Style:        func() []byte { return chart.StylePart(b.doc, part, b.lim) },
			Office2007:   chart.Office2007(b.ctx, b.doc),
			Width:        w,
			Height:       h,
		})
	}
	if err != nil {
		b.cfg.Log().Debug("xlsx: chart left out", "part", part, "err", err)
		return nil
	}
	return ch
}

// sourceFormat returns the number format of the first cell of the
// reference ref of a chart, such as 'Budget'!$E$9:$F$9, when the cell
// holds a number of a sheet that the book read, or "".
func (b *book) sourceFormat(ref string) string {
	ref = b.chartRef(ref)
	i := strings.LastIndexByte(ref, '!')
	if i <= 0 {
		return ""
	}
	name := strings.TrimSpace(ref[:i])
	if len(name) >= 2 && name[0] == '\'' && name[len(name)-1] == '\'' {
		name = strings.ReplaceAll(name[1:len(name)-1], "''", "'")
	}
	sh := b.sheets[name]
	cell, _, _ := strings.Cut(ref[i+1:], ":")
	r, ok := parseRange(strings.ReplaceAll(cell, "$", ""))
	if sh == nil || !ok {
		return ""
	}
	k, found := slices.BinarySearchFunc(sh.Rows, r.Row0, func(row sheet.Row, v int) int { return row.Index - v })
	if !found {
		return ""
	}
	for _, c := range sh.Rows[k].Cells {
		if c.Col == r.Col0 && c.Kind == sheet.KindNumber && c.Style >= 0 && c.Style < len(b.styles.codes) {
			return b.styles.codes[c.Style]
		}
	}
	return ""
}

// chartRef returns the range of a reference of a chart: the reference, or
// the range of the defined name that it names, such as _xlchart.v1.0 of a
// chart of Office 2016.
func (b *book) chartRef(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "=")
	if strings.ContainsRune(ref, '!') {
		return ref
	}
	if def, ok := b.definedName(-1, ref); ok {
		return strings.TrimPrefix(strings.TrimSpace(def), "=")
	}
	return ref
}

// maxChartCells is the number of the cells of a reference of a chart.
const maxChartCells = 1 << 16

// sourceCells returns the cells of the reference ref of a chart of Office
// 2016, by rows: a range of a sheet that the book read, such as
// Sheet1!$A$2:$C$17, or a defined name of such a range. It returns nil for
// another reference. Excel writes such a chart without a cache of its
// data, so the chart reads the cells.
func (b *book) sourceCells(ref string) [][]chart.Cell {
	name, cells, found := cutSheet(b.chartRef(ref))
	if !found {
		return nil
	}
	sh := b.sheets[name]
	if sh == nil || len(sh.Rows) == 0 {
		return nil
	}
	r, ok := parseRange(strings.ReplaceAll(cells, "$", ""))
	if !ok {
		return nil
	}
	// A range of whole columns ends at the last row of the sheet.
	r.Row1 = min(r.Row1, sh.Rows[len(sh.Rows)-1].Index)
	if r.Row1 < r.Row0 || (r.Row1-r.Row0+1)*(r.Col1-r.Col0+1) > min(maxChartCells, b.lim.MaxObjects) {
		return nil
	}
	out := make([][]chart.Cell, r.Row1-r.Row0+1)
	for i := range out {
		out[i] = make([]chart.Cell, r.Col1-r.Col0+1)
	}
	k, _ := slices.BinarySearchFunc(sh.Rows, r.Row0, func(row sheet.Row, v int) int { return row.Index - v })
	for ; k < len(sh.Rows) && sh.Rows[k].Index <= r.Row1; k++ {
		row := sh.Rows[k]
		for _, c := range row.Cells {
			if c.Col < r.Col0 || c.Col > r.Col1 {
				continue
			}
			text := c.Text
			if text == "" && len(c.Runs) > 0 {
				var sb strings.Builder
				for _, run := range c.Runs {
					sb.WriteString(run.Text)
				}
				text = sb.String()
			}
			out[row.Index-r.Row0][c.Col-r.Col0] = chart.Cell{Text: text, Value: c.Value, Number: c.Kind == sheet.KindNumber}
		}
	}
	return out
}

// chartTitle returns the text of the title of a chart part, or "".
func (b *book) chartTitle(part string) string {
	doc, err := b.parsePart(part)
	if err != nil {
		return ""
	}
	for n := range doc.RootElement().Descendants() {
		if local(n) != "title" {
			continue
		}
		var parts []string
		for t := range n.Descendants() {
			if local(t) == "t" || local(t) == "v" {
				parts = append(parts, nodeText(t))
			}
		}
		return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	}
	return ""
}
