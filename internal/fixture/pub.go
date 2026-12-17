package fixture

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// Publication describes a publication of Publisher 2000 to 2010 that Bytes
// builds: the stream Contents with the pages, the shapes, the frames and
// the palette, the storage Escher with the shapes, and the storage Quill
// with the text of the stories.
type Publication struct {
	// W and H are the size of a page in points.
	W, H float64
	// Pages are the pages, in order.
	Pages []PubPage
	// Stories are the texts of the stories, with the id i+1 for the story
	// i. A paragraph ends with "\r".
	Stories []string
	// Palette is the palette of the publication, each color as 0x00BBGGRR.
	Palette []uint32
	// Summary is the stream "\x05SummaryInformation", or nil.
	Summary []byte
	// V98 writes the stream Contents of Publisher 98, without the storage
	// Escher: each shape a rectangle, or a text frame of its story. A
	// rectangle has a solid fill of the color Fill, as 0x00BBGGRR, when
	// Filled is set, and a black line of 1 point. The palette, the wrap,
	// the alignment and the columns do not apply.
	V98 bool
}

// PubPage is a page of a Publication.
type PubPage struct {
	Shapes []PubShape
}

// PubShape is a rectangle of a page of a Publication.
type PubShape struct {
	// X, Y, W and H are the box of the shape in points, from the top left
	// corner of the page.
	X, Y, W, H float64
	// Fill is the color of the fill: 0x00BBGGRR, or 0x08000000 and the
	// index of a color of the palette. Filled draws the fill.
	Fill   uint32
	Filled bool
	// Story is the id of the story of a text frame, or 0. Frames of the
	// same story are linked, in the order of the pages and the shapes.
	Story int
	// Wrap lists the shapes of the page, by their index, that the text of
	// the frame goes around.
	Wrap []int
	// VAlign is the vertical alignment of the text of a frame: 0 top, 1
	// middle, 2 bottom.
	VAlign int
	// Columns is the number of the columns of a frame, or 0, and
	// ColumnGap is the space between two columns in points.
	Columns   int
	ColumnGap float64
}

// emuPerPoint is the number of EMUs in a point.
const emuPerPoint = 12700

// pubWriter builds the blocks of the stream Contents.
type pubWriter struct {
	buf []byte
}

// u32 appends a block of the id with a value of 4 bytes of the type t.
func (w *pubWriter) u32(id, t byte, v uint32) {
	w.buf = append(w.buf, id, t)
	w.buf = binary.LittleEndian.AppendUint32(w.buf, v)
}

// box appends a container block of the id and the type t, with the blocks
// that f appends.
func (w *pubWriter) box(id, t byte, f func()) {
	w.buf = append(w.buf, id, t, 0, 0, 0, 0)
	at := len(w.buf) - 4
	f()
	binary.LittleEndian.PutUint32(w.buf[at:], uint32(len(w.buf)-at))
}

// list appends a list of blocks: its size of 4 bytes, then the blocks
// that f appends. It returns the offset of the list.
func (w *pubWriter) list(f func()) int {
	at := len(w.buf)
	w.buf = append(w.buf, 0, 0, 0, 0)
	f()
	binary.LittleEndian.PutUint32(w.buf[at:], uint32(len(w.buf)-at))
	return at
}

// The types of the blocks of the stream Contents that Bytes writes.
const (
	pubU32      = 0x22
	pubRef      = 0x70
	pubShapeRef = 0x68
	pubList     = 0x88
	pubDir      = 0x90
	pubArray    = 0xA0
)

// pubChunk is a chunk of the stream Contents.
type pubChunk struct {
	typ  uint32
	body func(w *pubWriter)
}

// contents returns the stream Contents, and for each page the numbers of
// the chunks of its shapes.
func (p Publication) contents() ([]byte, [][]int) {
	var chunks []pubChunk
	add := func(typ uint32, body func(w *pubWriter)) int {
		chunks = append(chunks, pubChunk{typ, body})
		return len(chunks) - 1
	}
	type frame struct{ story, index, seq int }
	var frames []frame
	count := make(map[int]int)
	seqs := make([][]int, len(p.Pages))
	pages := make([]int, 0, len(p.Pages))
	for i, pg := range p.Pages {
		first := len(chunks)
		for _, sh := range pg.Shapes {
			seq := add(0x01, func(w *pubWriter) {
				if sh.Story > 0 {
					w.u32(0x27, pubU32, uint32(sh.Story))
				}
				if sh.VAlign > 0 {
					w.u32(0x35, pubU32, uint32(sh.VAlign))
				}
				w.u32(0xAA, pubU32, uint32(sh.W*emuPerPoint))
				w.u32(0xAB, pubU32, uint32(sh.H*emuPerPoint))
				if len(sh.Wrap) > 0 {
					w.box(0x47, pubArray, func() {
						for _, k := range sh.Wrap {
							w.u32(0, pubShapeRef, uint32(first+k))
						}
					})
				}
			})
			seqs[i] = append(seqs[i], seq)
			if sh.Story > 0 {
				frames = append(frames, frame{sh.Story, count[sh.Story], seq})
				count[sh.Story]++
			}
		}
		shapes := seqs[i]
		pages = append(pages, add(0x43, func(w *pubWriter) {
			w.box(0x02, pubArray, func() {
				for _, s := range shapes {
					w.u32(0, pubRef, uint32(s))
				}
			})
		}))
	}
	framesSeq := add(0x61, func(w *pubWriter) {
		w.box(0x02, pubArray, func() {
			for _, f := range frames {
				w.box(0, pubList, func() {
					w.u32(0x01, pubU32, uint32(f.story))
					if f.index > 0 {
						w.u32(0x02, pubU32, uint32(f.index))
					}
					w.u32(0x03, pubShapeRef, uint32(f.seq))
				})
			}
		})
	})
	stories := add(0x5B, func(w *pubWriter) {
		w.u32(0x01, pubRef, uint32(framesSeq))
	})
	palette := add(0x5C, func(w *pubWriter) {
		w.box(0x02, pubArray, func() {
			for _, c := range p.Palette {
				w.box(0, pubList, func() {
					w.u32(0x01, pubU32, c)
				})
			}
		})
	})
	add(0x44, func(w *pubWriter) {
		w.box(0x02, pubArray, func() {
			for _, s := range pages {
				w.u32(0, pubRef, uint32(s))
			}
		})
		w.box(0x12, pubList, func() {
			w.u32(0x01, pubU32, uint32(p.W*emuPerPoint))
			w.u32(0x02, pubU32, uint32(p.H*emuPerPoint))
		})
		w.u32(0x20, pubRef, uint32(stories))
		w.u32(0x22, pubRef, uint32(palette))
	})

	w := &pubWriter{buf: make([]byte, 0x1E)}
	binary.LittleEndian.PutUint16(w.buf, 0xACE8)
	binary.LittleEndian.PutUint16(w.buf[2:], 0x2C)
	offsets := make([]int, len(chunks))
	for i, c := range chunks {
		offsets[i] = w.list(func() { c.body(w) })
	}
	trailer := w.list(func() {
		w.box(0, pubDir, func() {
			for i, c := range chunks {
				w.box(0, pubList, func() {
					w.u32(0x02, pubU32, c.typ)
					w.u32(0x04, pubU32, uint32(offsets[i]))
				})
			}
		})
	})
	binary.LittleEndian.PutUint32(w.buf[0x1A:], uint32(trailer))
	return w.buf, seqs
}

// escherRecord returns a record of Office Drawing of the type typ, the
// instance inst and the version ver, with the body.
func escherRecord(typ, inst, ver uint16, body []byte) []byte {
	b := binary.LittleEndian.AppendUint16(nil, inst<<4|ver)
	b = binary.LittleEndian.AppendUint16(b, typ)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(body)))
	return append(b, body...)
}

// escherContainer returns a container record of Office Drawing.
func escherContainer(typ uint16, records ...[]byte) []byte {
	return escherRecord(typ, 0, 0xF, bytes.Join(records, nil))
}

// clientValues returns the body of a client anchor or of client data of
// Publisher: its size, then the pairs of an id and a value.
func clientValues(pairs ...uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(4+3*len(pairs)))
	for i := 0; i+1 < len(pairs); i += 2 {
		b = binary.LittleEndian.AppendUint16(b, uint16(pairs[i]))
		b = binary.LittleEndian.AppendUint32(b, pairs[i+1])
	}
	return b
}

// escher returns the stream Escher/EscherStm: the drawing group, then a
// drawing for each page, each followed by 4 bytes. seqs are the numbers of
// the chunks of the shapes of each page.
func (p Publication) escher(seqs [][]int) []byte {
	tail := make([]byte, 4)
	out := escherContainer(0xF000, escherRecord(0xF006, 0, 0, make([]byte, 16)))
	out = append(out, tail...)
	spid := uint32(1024)
	for i, pg := range p.Pages {
		group := escherContainer(0xF004,
			escherRecord(0xF009, 0, 1, make([]byte, 16)),
			escherRecord(0xF00A, 0, 2, binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, spid), 0x5)),
		)
		recs := [][]byte{group}
		for k, sh := range pg.Shapes {
			spid++
			fsp := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, spid), 0xA00)
			var opt []byte
			n := 0
			prop := func(id uint16, v uint32) {
				opt = binary.LittleEndian.AppendUint16(opt, id)
				opt = binary.LittleEndian.AppendUint32(opt, v)
				n++
			}
			if sh.Filled {
				prop(0x0181, sh.Fill)
				prop(0x01BF, 0x100010)
			} else {
				prop(0x01BF, 0x100000)
			}
			prop(0x01FF, 0x80000)
			if sh.Columns > 0 {
				prop(0x008C, uint32(sh.Columns))
				prop(0x008D, uint32(sh.ColumnGap*emuPerPoint))
			}
			// the anchor is in EMUs from the center of the page
			x := (sh.X - p.W/2) * emuPerPoint
			y := (sh.Y - p.H/2) * emuPerPoint
			anchor := clientValues(
				0x2001, uint32(int32(x)),
				0x2002, uint32(int32(y)),
				0x2003, uint32(int32(x+sh.W*emuPerPoint)),
				0x2004, uint32(int32(y+sh.H*emuPerPoint)),
			)
			recs = append(recs, escherContainer(0xF004,
				escherRecord(0xF00A, 1, 2, fsp),
				escherRecord(0xF00B, uint16(n), 3, opt),
				escherRecord(0xF010, 0, 0, anchor),
				escherRecord(0xF011, 0, 0, clientValues(0x6801, uint32(seqs[i][k]))),
			))
		}
		dg := escherRecord(0xF008, uint16(i+1), 0, make([]byte, 8))
		out = append(out, escherContainer(0xF002, dg, escherContainer(0xF003, recs...))...)
		out = append(out, tail...)
	}
	return out
}

// quill returns the stream Quill/QuillSub/CONTENTS with the parts TEXT,
// STRS and SYID of the stories.
func (p Publication) quill() []byte {
	var text []uint16
	strs := binary.LittleEndian.AppendUint32(nil, uint32(len(p.Stories)))
	strs = binary.LittleEndian.AppendUint32(strs, 8)
	strs = binary.LittleEndian.AppendUint32(strs, 0)
	syid := binary.LittleEndian.AppendUint32(nil, 0)
	syid = binary.LittleEndian.AppendUint32(syid, uint32(len(p.Stories)))
	for i, s := range p.Stories {
		u := utf16.Encode([]rune(s))
		text = append(text, u...)
		strs = binary.LittleEndian.AppendUint32(strs, uint32(len(u)))
		syid = binary.LittleEndian.AppendUint32(syid, uint32(i+1))
	}
	var tb []byte
	for _, u := range text {
		tb = binary.LittleEndian.AppendUint16(tb, u)
	}
	parts := []struct {
		thing, bit string
		data       []byte
	}{{"TEXT", "TEXT", tb}, {"STRS", "PLC ", strs}, {"SYID", "SYID", syid}}
	out := make([]byte, 0x200)
	copy(out, "CHNKINK ")
	binary.LittleEndian.PutUint16(out[0x1A:], uint16(len(parts)))
	binary.LittleEndian.PutUint32(out[0x1C:], 0xFFFFFFFF)
	for i, pt := range parts {
		e := out[0x20+24*i:]
		binary.LittleEndian.PutUint16(e, 0x18)
		copy(e[2:6], pt.thing)
		copy(e[12:16], pt.bit)
		binary.LittleEndian.PutUint32(e[16:], uint32(len(out)))
		binary.LittleEndian.PutUint32(e[20:], uint32(len(pt.data)))
		out = append(out, pt.data...)
	}
	return out
}

// Bytes returns the publication as a Compound File.
func (p Publication) Bytes() []byte {
	quill := CFBEntry{Name: "Quill", Storage: true, Children: []CFBEntry{{Name: "QuillSub", Storage: true, Children: []CFBEntry{{Name: "CONTENTS", Data: p.quill()}}}}}
	var entries []CFBEntry
	if p.V98 {
		entries = []CFBEntry{{Name: "Contents", Data: p.contents98()}, quill}
	} else {
		contents, seqs := p.contents()
		entries = []CFBEntry{
			{Name: "Contents", Data: contents},
			{Name: "Escher", Storage: true, Children: []CFBEntry{{Name: "EscherStm", Data: p.escher(seqs)}}},
			quill,
		}
	}
	if p.Summary != nil {
		entries = append(entries, CFBEntry{Name: "\x05SummaryInformation", Data: p.Summary})
	}
	return CFB(entries...)
}

// contents98 returns the stream Contents of Publisher 98: the chunks of the
// document, of the pages and of the shapes, then the trailer that lists
// them. A chunk starts with its type in 2 bytes.
func (p Publication) contents98() []byte {
	le := binary.LittleEndian
	type chunk struct {
		id, parent int
		data       []byte
	}
	var chunks []chunk
	add := func(parent, kind, size int) []byte {
		b := make([]byte, size)
		le.PutUint16(b, uint16(kind))
		chunks = append(chunks, chunk{len(chunks) + 1, parent, b})
		return b
	}
	// list writes a list of ids of 2 bytes at the offset at of b: the count
	// and the capacity, the size of an item, 4 bytes, then the ids.
	list := func(b []byte, at int, ids []int) {
		le.PutUint16(b[at:], uint16(len(ids)))
		le.PutUint16(b[at+2:], uint16(len(ids)))
		le.PutUint16(b[at+4:], 2)
		for i, id := range ids {
			le.PutUint16(b[at+10+2*i:], uint16(id))
		}
	}
	doc := add(0, 0x15, 0xC0+2*len(p.Pages))
	le.PutUint32(doc[0x14:], uint32(p.W*emuPerPoint))
	le.PutUint32(doc[0x18:], uint32(p.H*emuPerPoint))
	pages := make([]int, 0, len(p.Pages))
	for _, pg := range p.Pages {
		page := add(1, 0x14, 0x30+2*len(pg.Shapes))
		id := len(chunks)
		pages = append(pages, id)
		var shapes []int
		for _, sh := range pg.Shapes {
			kind := 0x05
			if sh.Story > 0 {
				kind = 0x08
			}
			b := add(id, kind, 0x60)
			shapes = append(shapes, len(chunks))
			// the box in EMUs from the center of the page
			x, y := (sh.X-p.W/2)*emuPerPoint, (sh.Y-p.H/2)*emuPerPoint
			for i, v := range []float64{x, y, x + sh.W*emuPerPoint, y + sh.H*emuPerPoint} {
				le.PutUint32(b[0x06+4*i:], uint32(int32(v)))
			}
			if sh.Filled {
				// a color of red, green and blue
				le.PutUint32(b[0x20:], 0x20000000|sh.Fill&0xFFFFFF)
				b[0x28] = 2
			}
			// the width of the line of each side: 0x81 for none, or 1 point
			width := byte(1)
			if kind == 0x08 {
				width = 0x81
				le.PutUint16(b[0x58:], uint16(sh.Story))
			}
			for _, at := range []int{0x2A, 0x35, 0x3B, 0x41} {
				b[at] = width
			}
		}
		list(page, 0x1E, shapes)
	}
	list(doc, 0xB2, pages)
	b := make([]byte, 0x20)
	le.PutUint16(b, 0xACE8)
	le.PutUint16(b[2:], 0x22)
	offs := make([]int, len(chunks))
	for i, c := range chunks {
		offs[i] = len(b)
		b = append(b, c.data...)
	}
	le.PutUint32(b[0x16:], uint32(len(b)))
	b = le.AppendUint16(b, uint16(len(chunks)))
	for i, c := range chunks {
		b = le.AppendUint16(b, 0)
		b = le.AppendUint16(b, uint16(c.id))
		b = le.AppendUint16(b, uint16(c.parent))
		b = le.AppendUint32(b, uint32(offs[i]))
	}
	return b
}
