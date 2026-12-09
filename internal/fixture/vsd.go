package fixture

import (
	"encoding/binary"
	"math"
	"unicode/utf16"
)

// VSD describes a binary Visio drawing of Visio 2000 to 2010 that Bytes
// builds: a Compound File with the stream VisioDocument, whose streams
// are not compressed.
type VSD struct {
	// Version is 11 for Visio 2003 to 2010, or 6 for Visio 2000 and 2002.
	// Zero is 11.
	Version int
	// Colors is the color table, each color as 0xRRGGBB.
	Colors []uint32
	// Fonts are the names of the fonts. The ID of a font is its index.
	Fonts []string
	// Styles are the styles. Each one is a chunk StyleSheet, which
	// VSDStyle makes, then the chunks of its cells.
	Styles [][]VSDChunk
	// Masters are the masters. The ID of a master is its index.
	Masters []VSDMaster
	// Pages are the pages, in order.
	Pages []VSDPage
	// Summary is the stream "\x05SummaryInformation", or nil.
	Summary []byte
}

// VSDMaster is a master of a VSD. Each shape is a stream of chunks of its
// own, and the ID of a shape is its index plus 1.
type VSDMaster struct {
	Shapes [][]VSDChunk
}

// VSDPage is a page of a VSD.
type VSDPage struct {
	// Width and Height are the size of the page in inches. Zero is 8.5 by
	// 11 inches.
	Width, Height float64
	// Background marks a background page, and BackPage is the index of
	// the background page of a page, or -1 for none.
	Background bool
	BackPage   int
	// Chunks are the chunks of the shapes of the page, after the page
	// sheet.
	Chunks []VSDChunk
}

// VSDChunk is a chunk of a stream of chunks: its type, its ID, its level
// in the tree of the chunks of the stream, and its data. List is the count
// of the children of a list chunk, which then has a trailer.
type VSDChunk struct {
	Type, ID uint32
	List     uint32
	Level    int16
	Data     []byte
}

// The types of the streams that VSD writes, and their formats: 0x54 holds
// pointers, 0xd0 and 0xd1 chunks, and 0x40 other data. The first bit of
// the format of a page marks a foreground page.
const (
	vsdTrailer   = 0x14
	vsdPage      = 0x15
	vsdColors    = 0x16
	vsdFontList  = 0x18
	vsdStyles    = 0x1a
	vsdStencils  = 0x1d
	vsdStencil   = 0x1e
	vsdPages     = 0x27
	vsdFontFaces = 0xd8
	vsdFontFace  = 0xd7

	vsdFormatPointers = 0x54
	vsdFormatChunks   = 0xd0
	vsdFormatData     = 0x40
)

// vsdStream is a stream of a VisioDocument: its pointer and its contents,
// which are its data, its chunks or the streams that it points to.
type vsdStream struct {
	typ      uint32
	format   uint16
	data     []byte
	chunks   []VSDChunk
	children []vsdStream
}

// Bytes returns the Compound File of the drawing.
func (v VSD) Bytes() []byte {
	entries := []CFBEntry{{Name: "VisioDocument", Data: v.Document()}}
	if v.Summary != nil {
		entries = append(entries, CFBEntry{Name: "\x05SummaryInformation", Data: v.Summary})
	}
	return CFB(entries...)
}

// Document returns the stream VisioDocument of the drawing.
func (v VSD) Document() []byte {
	version := v.Version
	if version == 0 {
		version = 11
	}
	var top []vsdStream
	colors := make([]byte, 4, 4+4*len(v.Colors))
	colors[2] = byte(len(v.Colors))
	for _, c := range v.Colors {
		colors = append(colors, byte(c>>16), byte(c>>8), byte(c), 0)
	}
	top = append(top, vsdStream{typ: vsdColors, format: vsdFormatData, data: colors})
	if version > 6 {
		faces := vsdStream{typ: vsdFontFaces, format: vsdFormatPointers}
		for _, name := range v.Fonts {
			faces.children = append(faces.children, vsdStream{typ: vsdFontFace, format: vsdFormatData, data: append(make([]byte, 4), vsdUTF16(name)...)})
		}
		top = append(top, faces)
	} else {
		list := vsdStream{typ: vsdFontList, format: vsdFormatChunks}
		for i, name := range v.Fonts {
			data := append(make([]byte, 6), name...)
			list.chunks = append(list.chunks, VSDChunk{Type: 0x19, ID: uint32(i), Level: 1, Data: append(data, 0)})
		}
		top = append(top, list)
	}
	styles := vsdStream{typ: vsdStyles, format: vsdFormatChunks}
	for _, s := range v.Styles {
		styles.chunks = append(styles.chunks, s...)
	}
	top = append(top, styles)
	stencils := vsdStream{typ: vsdStencils, format: vsdFormatPointers}
	for _, m := range v.Masters {
		st := vsdStream{typ: vsdStencil, format: vsdFormatPointers}
		sheet := []VSDChunk{{Type: 0x46, ID: 0xffffffff, Data: vsdObject(-1, -1, -1, 0, 0, 0)}}
		st.children = append(st.children, vsdStream{typ: 0x46, format: vsdFormatChunks, chunks: sheet})
		for _, s := range m.Shapes {
			st.children = append(st.children, vsdStream{typ: 0x48, format: vsdFormatChunks, chunks: s})
		}
		stencils.children = append(stencils.children, st)
	}
	top = append(top, stencils)
	pages := vsdStream{typ: vsdPages, format: vsdFormatPointers}
	for _, p := range v.Pages {
		w, h := p.Width, p.Height
		if w == 0 || h == 0 {
			w, h = 8.5, 11
		}
		back := make([]byte, 12)
		binary.LittleEndian.PutUint32(back[8:], uint32(int32(p.BackPage)))
		chunks := []VSDChunk{
			{Type: vsdPage, ID: 0xffffffff, Data: back},
			{Type: 0x46, ID: 0xffffffff, Level: 1, Data: vsdObject(-1, -1, -1, 0, 0, 0)},
			{Type: 0x92, Level: 2, Data: VSDNums(w, h, 0.125, -0.125, 1, 1)},
		}
		format := uint16(vsdFormatChunks | 1)
		if p.Background {
			format = vsdFormatChunks
		}
		pages.children = append(pages.children, vsdStream{typ: vsdPage, format: format, chunks: append(chunks, p.Chunks...)})
	}
	top = append(top, pages)
	trailer := vsdStream{typ: vsdTrailer, format: 0x50, children: top}

	// the header: the signature, the version, the size, and the pointer to
	// the trailer
	buf := make([]byte, 0x40)
	copy(buf, "Visio (TM) Drawing\r\n")
	binary.LittleEndian.PutUint16(buf[0x1a:], uint16(version))
	ptr := vsdWrite(&buf, trailer, version)
	copy(buf[0x24:], ptr)
	binary.LittleEndian.PutUint32(buf[0x1c:], uint32(len(buf)))
	return buf
}

// vsdWrite writes the stream s and the streams that it points to at the
// end of buf, and returns the pointer to s.
func vsdWrite(buf *[]byte, s vsdStream, version int) []byte {
	var contents []byte
	switch {
	case s.children != nil || s.format == vsdFormatPointers || s.typ == vsdTrailer:
		ptrs := make([]byte, 0, 18*len(s.children))
		for _, c := range s.children {
			ptrs = append(ptrs, vsdWrite(buf, c, version)...)
		}
		contents = cfbLE(nil, uint32(4), uint32(len(s.children)), uint32(0))
		contents = append(contents, ptrs...)
	case s.chunks != nil || s.format&0xf0 == vsdFormatChunks:
		for _, c := range s.chunks {
			contents = append(contents, vsdChunk(c, version)...)
		}
	default:
		contents = s.data
	}
	off := len(*buf)
	*buf = append(*buf, contents...)
	return cfbLE(nil, s.typ, uint32(0), uint32(off), uint32(len(contents)), s.format)
}

// vsdChunk returns a chunk: its header of 19 bytes, its data, its trailer
// of 8 bytes, and the separator of 4 bytes of Visio 11, as the package
// internal/hdgf of vsdx reads them.
func vsdChunk(c VSDChunk, version int) []byte {
	flags := byte(0x54)
	if c.Level >= 2 {
		flags = 0x55
	}
	b := cfbLE(nil, c.Type, c.ID, c.List, uint32(len(c.Data)), uint16(c.Level), []byte{flags})
	b = append(b, c.Data...)
	trailer := c.List != 0
	switch c.Type {
	case 0x2c, 0x65, 0x66, 0x69, 0x6a, 0x6b, 0x70, 0x71:
		trailer = true
	}
	if trailer {
		b = append(b, make([]byte, 8)...)
	}
	if version > 6 && (trailer || c.Level == 2 || c.Level == 3) {
		b = append(b, make([]byte, 4)...)
	}
	return b
}

// vsdObject returns the data of a chunk of a shape, of a page sheet or of
// a style: the parent of a shape at 10, its master at 18 and its master
// shape at 26, and the three styles at 34, 42 and 50. A value of -1 is
// none.
func vsdObject(parent, master, masterShape int, s1, s2, s3 int) []byte {
	b := make([]byte, 72)
	for i := range b {
		b[i] = 0xff
	}
	for _, f := range [...]struct{ off, v int }{{10, parent}, {18, master}, {26, masterShape}, {34, s1}, {42, s2}, {50, s3}} {
		binary.LittleEndian.PutUint32(b[f.off:], uint32(int32(f.v)))
	}
	return b
}

// VSDShape returns the chunk of a shape of the type typ (0x47 for a group,
// 0x48 for a shape, 0x4e for a foreign shape) with the ID id, at the level
// 1 of a page, or 0 of a master. The parent, the master and the master
// shape are -1 for none, and so are the styles: its line style, its fill
// style and its text style.
func VSDShape(typ uint32, id uint32, level int16, parent, master, masterShape, line, fill, text int) VSDChunk {
	// a shape holds its fill style first
	return VSDChunk{Type: typ, ID: id, Level: level, Data: vsdObject(max(parent, 0), master, masterShape, fill, line, text)}
}

// VSDStyle returns the chunk of the style id at the level 1, with the
// style that it inherits from for each kind, or -1.
func VSDStyle(id uint32, line, fill, text int) VSDChunk {
	return VSDChunk{Type: 0x4a, ID: id, Level: 1, Data: vsdObject(-1, -1, -1, line, fill, text)}
}

// VSDNums returns numbers as the cells of a chunk: each one a byte of its
// unit and 8 bytes.
func VSDNums(vals ...float64) []byte {
	var b []byte
	for _, v := range vals {
		b = append(b, 0x20)
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	}
	return b
}

// VSDXForm returns the chunk XForm of a shape at the level level: its
// pin, its size, and a pin in its center.
func VSDXForm(level int16, pinX, pinY, w, h float64) VSDChunk {
	data := append(VSDNums(pinX, pinY, w, h, w/2, h/2, 0), 0, 0, 0)
	return VSDChunk{Type: 0x9b, Level: level, Data: data}
}

// VSDRect returns the chunks of a Geometry section at the level level: a
// rectangle of w by h.
func VSDRect(level int16, w, h float64) []VSDChunk {
	pts := [][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}, {0, 0}}
	list := VSDChunk{Type: 0x6c, Level: level, List: 6, Data: cfbLE(nil, uint32(0), uint32(24), uint32(0), uint32(1), uint32(2), uint32(3), uint32(4), uint32(5))}
	chunks := make([]VSDChunk, 0, 2+len(pts))
	chunks = append(chunks, list, VSDChunk{Type: 0x89, Level: level + 1, Data: []byte{0}})
	for i, p := range pts {
		typ := uint32(0x8b)
		if i == 0 {
			typ = 0x8a
		}
		chunks = append(chunks, VSDChunk{Type: typ, ID: uint32(i + 1), Level: level + 1, Data: VSDNums(p[0], p[1])})
	}
	return chunks
}

// VSDFill returns the chunk Fill at the level level: a solid fill of the
// color fg, as 0xRRGGBB.
func VSDFill(level int16, fg uint32) VSDChunk {
	data := make([]byte, 22)
	data[1], data[2], data[3] = byte(fg>>16), byte(fg>>8), byte(fg)
	data[10] = 1
	return VSDChunk{Type: 0x86, Level: level, Data: data}
}

// VSDLine returns the chunk Line at the level level: a solid line of the
// weight in inches and of the color, as 0xRRGGBB, or no line for a
// pattern of 0.
func VSDLine(level int16, weight float64, color uint32, pattern byte) VSDChunk {
	data := append(VSDNums(weight), 0, byte(color>>16), byte(color>>8), byte(color), 0, pattern)
	data = append(data, make([]byte, 15)...)
	return VSDChunk{Type: 0x85, Level: level, Data: data}
}

// VSDText returns the chunk Text at the level level: UTF-16LE from Visio
// 11, or windows-1252 that ends with 0 before.
func VSDText(level int16, version int, s string) VSDChunk {
	data := make([]byte, 8)
	if version == 6 {
		data = append(append(data, s...), 0)
	} else {
		u := vsdUTF16(s)
		data = append(data, u[:len(u)-2]...)
	}
	return VSDChunk{Type: 0x0e, Level: level, Data: data}
}

// vsdUTF16 returns s in UTF-16LE, with a character 0 at the end.
func vsdUTF16(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return append(b, 0, 0)
}
