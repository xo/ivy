package vsdx

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/xo/magic/cfb"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/msole"
	"github.com/xo/ivy/vsdx/internal/hdgf"
	"github.com/xo/ivy/vsdx/internal/vsd"
)

// readBinary reads the stream VisioDocument of a binary file of Visio 2000
// to 2010. It returns nil for an older file, and for a file without
// foreground pages, such as a stencil, which keep only their thumbnails
// (D94).
func readBinary(ctx context.Context, f *cfb.File, cfg ivy.Config) (*vsd.Document, error) {
	data, err := msole.ReadStream(f, "VisioDocument", cfg.Limits)
	if err != nil {
		return nil, err
	}
	doc, err := vsd.Read(ctx, data, cfg.Limits)
	switch {
	case errors.Is(err, hdgf.ErrOldVersion):
		return nil, nil
	case err != nil:
		return nil, err
	}
	for _, p := range doc.Pages {
		if !p.Background {
			return doc, nil
		}
	}
	return nil, nil
}

// binaryDrawing returns the drawing of a binary file.
func binaryDrawing(doc *vsd.Document, cfg ivy.Config) *drawing {
	dr := &drawing{
		cfg:         cfg,
		lim:         cfg.Limits.WithDefaults(),
		styles:      make(map[string]*sheet),
		colors:      make(map[int]drawingml.RGBA),
		faces:       make(map[string]string),
		masterParts: make(map[string]string),
		masterNames: make(map[string]string),
		masters:     make(map[string]*master),
	}
	for i, c := range defaultColors {
		dr.colors[i] = hex(c)
	}
	for i, c := range doc.Colors {
		dr.colors[i] = drawingml.RGBA{R: float64(c.R) / 255, G: float64(c.G) / 255, B: float64(c.B) / 255, A: 1}
	}
	for id, name := range doc.Fonts {
		dr.faces[strconv.Itoa(id)] = name
	}
	for id, st := range doc.Styles {
		s := binarySheet(st)
		dr.styles[strconv.Itoa(id)] = &s
	}
	if _, ok := doc.Styles[0]; ok {
		// a shape without styles takes the cells of the style No Style
		dr.defaults = [3]string{"0", "0", "0"}
	}
	for _, id := range slices.Sorted(maps.Keys(doc.Masters)) {
		m := doc.Masters[id]
		part := "master:" + strconv.Itoa(id)
		ms := &master{byID: make(map[string]*shape)}
		ms.shapes = binaryShapes(m.Shapes, part, ms.byID)
		dr.masters[strconv.Itoa(id)] = ms
		dr.addMasterName(strconv.Itoa(id), m.Name, m.NameU)
	}
	for _, p := range doc.Pages {
		id := strconv.Itoa(p.ID)
		ref := &pageRef{
			id:         id,
			sheet:      binarySheet(p.Sheet),
			background: p.Background,
			shapes:     binaryShapes(p.Shapes, "page:"+id, nil),
		}
		if p.BackPage >= 0 {
			ref.backPage = strconv.Itoa(p.BackPage)
		}
		if !ref.background {
			dr.fore = append(dr.fore, len(dr.pages))
		}
		dr.pages = append(dr.pages, ref)
	}
	return dr
}

// binarySheet returns the sheet of a sheet of a binary file.
func binarySheet(s *vsd.Sheet) sheet {
	out := sheet{cells: make(map[string]cell, len(s.Cells)), sections: make(map[string]*section, len(s.Sections))}
	for name, c := range s.Cells {
		out.cells[name] = cell{v: c.V, f: c.F}
	}
	for name, sec := range s.Sections {
		o := &section{cells: make(map[string]cell, len(sec.Cells)), rows: make(map[string]*row, len(sec.Rows))}
		for n, c := range sec.Cells {
			o.cells[n] = cell{v: c.V, f: c.F}
		}
		for _, r := range sec.Rows {
			key := strconv.Itoa(r.IX)
			x := &row{t: r.T, cells: make(map[string]cell, len(r.Cells))}
			for n, c := range r.Cells {
				x.cells[n] = cell{v: c.V, f: c.F}
			}
			if _, ok := o.rows[key]; !ok {
				o.keys = append(o.keys, key)
			}
			o.rows[key] = x
		}
		out.sections[name] = o
	}
	for i, id := range s.Styles {
		if id >= 0 {
			out.styles[i] = strconv.Itoa(id)
		}
	}
	return out
}

// binaryShapes returns the shapes of a page or of a master of a binary
// file, in the part part. byID, when it is not nil, receives each shape by
// its ID.
func binaryShapes(list []*vsd.Shape, part string, byID map[string]*shape) []*shape {
	out := make([]*shape, 0, len(list))
	for _, s := range list {
		x := &shape{
			sheet:       binarySheet(&s.Sheet),
			id:          strconv.Itoa(s.ID),
			kind:        s.Type,
			part:        part,
			children:    binaryShapes(s.Children, part, byID),
			hasChildren: len(s.Children) > 0,
		}
		if s.Master >= 0 {
			x.masterID = strconv.Itoa(s.Master)
		}
		if s.MasterShape >= 0 {
			x.masterShapeID = strconv.Itoa(s.MasterShape)
		}
		if s.Text != nil {
			x.text = binaryText(s.Text)
		}
		if s.Foreign != nil {
			x.foreign = &foreignData{data: s.Foreign.Data}
		}
		if byID != nil {
			if _, ok := byID[x.id]; !ok {
				byID[x.id] = x
			}
		}
		out = append(out, x)
	}
	return out
}

// binaryText returns the text of a shape of a binary file.
func binaryText(items []vsd.TextItem) []textNode {
	nodes := make([]textNode, 0, len(items))
	for _, t := range items {
		switch t.Kind {
		case vsd.TextRun:
			nodes = append(nodes, textNode{kind: nodeText, text: t.Text})
		case vsd.CharMark:
			nodes = append(nodes, textNode{kind: nodeCP, ix: strconv.Itoa(t.IX)})
		case vsd.ParaMark:
			nodes = append(nodes, textNode{kind: nodePP, ix: strconv.Itoa(t.IX)})
		case vsd.FieldMark:
			nodes = append(nodes, textNode{kind: nodeField, ix: strconv.Itoa(t.IX)})
		}
	}
	return nodes
}
