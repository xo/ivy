package pub

import (
	"github.com/xo/ivy/internal/odraw"
)

// The ids of the values of the client anchor and of the client data of a
// shape in the storage Escher of Publisher. The files of the corpus show
// them, and libmspub names them.
const (
	anchorLeft   = 0x2001
	anchorTop    = 0x2002
	anchorRight  = 0x2003
	anchorBottom = 0x2004
	dataShape    = 0x6801
)

// escher is the storage Escher: the drawing group, with the default
// properties and the store of the pictures, and the drawings.
type escher struct {
	defaults odraw.Props
	store    []odraw.Entry
	drawings []*odraw.Drawing
	// old maps the number of the chunk of each shape of a publication of
	// Publisher 98 to its shape and its box. Such a publication has no
	// drawings: the stream Contents gives its shapes.
	old map[int]placed
}

// readEscher reads the stream Escher/EscherStm. Publisher puts 4 bytes after
// the drawing group and after each drawing.
func readEscher(b []byte, maxObjects, maxDepth int) *escher {
	e := &escher{}
	for o := 0; o+8 <= len(b); {
		h, ok := odraw.ReadHeader(b[o:])
		if !ok || h.Type < 0xF000 || h.Type > 0xF1FF {
			// the 4 bytes after a container
			o += 4
			continue
		}
		if uint64(h.Size) > uint64(len(b)-o-8) {
			break
		}
		body := b[o+8 : o+8+int(h.Size)]
		switch h.Type {
		case odraw.RecDggContainer:
			if fopt := odraw.Child(body, odraw.RecFOPT); fopt != nil {
				if fh, ok := dggFOPT(body); ok {
					e.defaults.Read(fopt, int(fh.Inst))
				}
			}
			e.store = odraw.ReadStore(body, maxObjects)
		case odraw.RecDgContainer:
			if len(e.drawings) < maxObjects {
				e.drawings = append(e.drawings, odraw.ReadDrawing(body, maxObjects, maxDepth))
			}
		}
		o += 8 + int(h.Size)
	}
	return e
}

// dggFOPT returns the header of the OfficeArtFOPT of the drawing group dgg.
func dggFOPT(dgg []byte) (odraw.Header, bool) {
	for h := range odraw.Children(dgg) {
		if h.Type == odraw.RecFOPT {
			return h, true
		}
	}
	return odraw.Header{}, false
}

// clientValues reads the values of a client anchor or of client data of
// Publisher: the size in 4 bytes, then pairs of an id of 2 bytes and a
// value of 4 bytes.
func clientValues(b []byte) map[uint16]uint32 {
	if len(b) < 4 {
		return nil
	}
	m := make(map[uint16]uint32)
	for o := 4; o+6 <= len(b); o += 6 {
		m[le.Uint16(b[o:])] = le.Uint32(b[o+2:])
	}
	return m
}

// shapeSeq returns the number of the chunk of the stream Contents of the
// shape sh, from its client data.
func shapeSeq(sh *odraw.Shape) (int, bool) {
	v, ok := clientValues(sh.ClientData)[dataShape]
	return int(v), ok
}

// clientAnchor returns the box of the shape sh in EMUs from the center of
// the page, from its client anchor.
func clientAnchor(sh *odraw.Shape) (odraw.Rect, bool) {
	m := clientValues(sh.ClientAnchor)
	l, ok1 := m[anchorLeft]
	t, ok2 := m[anchorTop]
	r, ok3 := m[anchorRight]
	b, ok4 := m[anchorBottom]
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return odraw.Rect{}, false
	}
	return odraw.Rect{
		Left:   float64(int32(l)),
		Top:    float64(int32(t)),
		Right:  float64(int32(r)),
		Bottom: float64(int32(b)),
	}, true
}
