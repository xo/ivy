package vsd

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/msole"
	"github.com/xo/ivy/vsdx/internal/hdgf"
)

// Read reads the stream VisioDocument of a binary Visio file within the
// limits lim. It returns an error that wraps ivy.ErrFormat if the stream is
// not a Visio document, and hdgf.ErrOldVersion for a file older than Visio
// 2000, which has only its thumbnail (D94).
func Read(ctx context.Context, docstream []byte, lim ivy.Limits) (*Document, error) {
	lim = lim.WithDefaults()
	if len(docstream) >= 0x1c && bytes.HasPrefix(docstream, []byte("Visio (TM) Drawing\r\n")) {
		// a file older than Visio 2000 keeps its thumbnail
		if v := int16(binary.LittleEndian.Uint16(docstream[0x1a:])); v < 6 {
			return nil, fmt.Errorf("visio file of version %d: %w", v, hdgf.ErrOldVersion)
		}
	}
	d, err := hdgf.New(docstream, lim)
	if err != nil {
		return nil, err
	}
	r := &reader{
		version: d.Version,
		lim:     lim,
		doc: &Document{
			Version: d.Version,
			Fonts:   make(map[int]string),
			Styles:  make(map[int]*Sheet),
			Masters: make(map[int]*Master),
		},
	}
	// masterNames holds the IDs of the names of each master, and names the
	// names by their IDs
	var masterNames []nameIDX
	var names map[int]string
	for _, s := range d.TopLevelStreams() {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("reading the visio document: %w", err)
		}
		if s == nil {
			continue
		}
		switch s.Pointer.Type {
		case typeColors:
			r.readColors(s.Contents)
		case typeFontFaces:
			for i, c := range s.Children {
				if c != nil && c.Pointer.Type == typeFontFace {
					r.readFontFace(i, c.Contents)
				}
			}
		case typeFontList:
			for _, c := range s.Chunks {
				if c.Header.Type == typeFontIX {
					r.readFontIX(c)
				}
			}
		case typeStyles:
			for _, o := range r.readChunks(s.Chunks, -1) {
				if o.typ == typeStyleSheet {
					r.doc.Styles[o.id] = o.sheet
				}
			}
		case typeStencils:
			for i, c := range s.Children {
				switch {
				case c == nil:
				case c.Pointer.Type == typeStencilPage:
					objs := r.readPage(c)
					r.doc.Masters[i] = &Master{ID: i, Sheet: pageSheet(objs), Shapes: tree(objs, r.lim.MaxDepth)}
				case c.Pointer.Type == typeNameIDX:
					masterNames = readNameIDX(c.Contents, r.lim.MaxObjects)
				}
			}
		case typeNames:
			names = make(map[int]string)
			for i, c := range s.Children {
				if c != nil && c.Pointer.Type == typeNameEntry && len(c.Contents) >= 4 && len(names) < r.lim.MaxObjects {
					names[i] = r.decodeName(c.Contents[4:])
				}
			}
		case typePages:
			for i, c := range s.Children {
				if c != nil && c.Pointer.Type == typePage {
					r.addPage(i, c)
				}
			}
		}
	}
	for _, n := range masterNames {
		if m, ok := r.doc.Masters[n.master]; ok {
			m.Name, m.NameU = names[n.name], names[n.nameU]
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	return r.doc, nil
}

// nameIDX is an entry of the index of the names of the masters: the IDs of
// the name and of the universal name of the master with the index master
// in the stream of the masters.
type nameIDX struct {
	name, nameU, master int
}

// readNameIDX reads the index of the names of the masters: the count of
// the entries in 4 bytes, then 13 bytes for each entry, the ID of the
// name, the ID of the universal name and the index of the master, each in
// 4 bytes, and a byte. The masters of poi/vsd/44501e.vsd show the layout:
// the name 12 of its list of names is "Generalization Arrow", and the
// entry of the master 0, the line end that the formula
// USE("Generalization Arrow") names, gives the name 12.
func readNameIDX(data []byte, limit int) []nameIDX {
	if len(data) < 4 {
		return nil
	}
	n := min(int(binary.LittleEndian.Uint32(data)), (len(data)-4)/13, limit)
	out := make([]nameIDX, 0, max(n, 0))
	for i := range max(n, 0) {
		b := data[4+13*i:]
		out = append(out, nameIDX{
			name:   int(int32(binary.LittleEndian.Uint32(b))),
			nameU:  int(int32(binary.LittleEndian.Uint32(b[4:]))),
			master: int(int32(binary.LittleEndian.Uint32(b[8:]))),
		})
	}
	return out
}

// reader holds the state of Read.
type reader struct {
	version int
	lim     ivy.Limits
	doc     *Document
	// objects and bytes count the chunks that the reader reads and their
	// bytes, once for each use: pointers can name one stream many times,
	// and each one reads its chunks again (D125). err is the error of the
	// limit, once a count passes it.
	objects int
	bytes   int64
	err     error
}

// charge counts objects and bytes that the reader reads against the
// limits. It returns false once a count passes its limit.
func (r *reader) charge(objects int, bytes int64) bool {
	if r.err != nil {
		return false
	}
	r.objects += objects
	r.bytes += bytes
	if r.objects > r.lim.MaxObjects || r.bytes > r.lim.MaxMemory {
		r.err = fmt.Errorf("visio document that reads more than %d chunks or %d bytes: %w", r.lim.MaxObjects, r.lim.MaxMemory, ivy.ErrLimit)
		return false
	}
	return true
}

// readColors reads the color table: 2 bytes, the count of the colors in
// 1 byte, 1 byte, then the red, green, blue and a fourth byte of each
// color.
func (r *reader) readColors(data []byte) {
	if len(data) < 4 {
		return
	}
	n := int(data[2])
	for i := range n {
		off := 4 + 4*i
		if off+4 > len(data) {
			break
		}
		r.doc.Colors = append(r.doc.Colors, RGB{data[off], data[off+1], data[off+2]})
	}
}

// readFontFace reads the name of the font id of Visio 11: 4 bytes, then at
// most 32 characters of UTF-16LE.
func (r *reader) readFontFace(id int, data []byte) {
	if len(data) < 4 {
		return
	}
	var u []uint16
	for i := 4; i+2 <= len(data) && len(u) < 32; i += 2 {
		c := binary.LittleEndian.Uint16(data[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	r.doc.Fonts[id] = string(utf16.Decode(u))
}

// readFontIX reads the name of a font of Visio 6: 2 bytes, the character
// set of the font in 1 byte, 3 bytes, then the name in bytes that end
// with 0.
func (r *reader) readFontIX(c *hdgf.Chunk) {
	data := c.Data
	if len(data) < 6 {
		return
	}
	name := data[6:]
	if i := slices.Index(name, 0); i >= 0 {
		name = name[:i]
	}
	r.doc.Fonts[int(int32(c.Header.ID))] = string(name)
}

// addPage reads the page stream s, whose ID is id.
func (r *reader) addPage(id int, s *hdgf.Stream) {
	objs := r.readPage(s)
	p := &Page{
		ID: id,
		// the second bit of the format of the pointer marks a foreground
		// page
		Background: s.Pointer.Format&1 == 0,
		BackPage:   -1,
		Sheet:      pageSheet(objs),
		Shapes:     tree(objs, r.lim.MaxDepth),
	}
	for _, o := range objs {
		if o.typ == typePage {
			p.BackPage = o.backPage
		}
	}
	r.doc.Pages = append(r.doc.Pages, p)
}

// readPage reads the objects of a page or of a master. A stream of chunks
// holds the page and its shapes. A stream of pointers holds the page, and
// points to the streams of its sheet and of its shapes. The ID of a shape
// of a stream of its own is the index of its pointer.
func (r *reader) readPage(s *hdgf.Stream) []*object {
	if s.Kind == hdgf.Chunks {
		return r.readChunks(s.Chunks, -1)
	}
	objs := []*object{{typ: typePage, id: -1, backPage: readBackPage(s.Contents)}}
	for i, c := range s.Children {
		if c != nil && c.Kind == hdgf.Chunks {
			objs = append(objs, r.readChunks(c.Chunks, i)...)
		}
	}
	return objs
}

// readBackPage returns the ID of the background page of the data of a
// page: 8 bytes, then the ID in 4 bytes, or -1.
func readBackPage(data []byte) int {
	if len(data) < 12 {
		return -1
	}
	v := int32(binary.LittleEndian.Uint32(data[8:]))
	if v < 0 {
		return -1
	}
	return int(v)
}

// pageSheet returns the sheet of the page of the objects, or an empty
// sheet.
func pageSheet(objs []*object) *Sheet {
	for _, o := range objs {
		if o.typ == typePageSheet {
			return o.sheet
		}
	}
	return newSheet()
}

// object is a page, a sheet of a page, a style or a shape that a stream of
// chunks holds, with the chunks of a lower level that follow it.
type object struct {
	typ   uint32
	id    int
	level int
	sheet *Sheet
	shape *Shape
	// backPage is the background page of a page.
	backPage int
	// shapes are the IDs of the shapes of the shape list of a group or of
	// a page, in their order.
	shapes []int
	// geoms counts the Geometry sections.
	geoms int
	// text is the text of a shape, and counts the counts of the
	// characters of the rows of the sections Character and Paragraph.
	text   []rune
	counts map[string][]rowCount
	// foreign holds the type, the mode and the format of the foreign data,
	// and its data.
	foreignType, foreignMode, foreignFormat int
	foreignData                             []byte
	// ole is the Compound File of an OLE object.
	ole []byte
	// shapeData holds the data of the points of the PolylineTo and NURBSTo
	// rows, by their IDs.
	shapeData map[int][]byte
	// pending holds the rows that name their data in shapeData.
	pending []pendingRow
	// names holds the strings of the name list of the shape, by their IDs,
	// and fields the rows of the section Field, whose texts need the names.
	names  map[int]string
	fields []pendingField
}

// pendingField is a row of the section Field and the field of its chunk.
type pendingField struct {
	row *Row
	f   field
}

// rowCount is a row of the section Character or Paragraph, and the count
// of the characters that it styles.
type rowCount struct {
	ix, n int
}

// pendingRow is a row of a PolylineTo or a NURBSTo whose points are in
// shape data.
type pendingRow struct {
	row  *Row
	data int
}

// list is a list chunk, which starts a section or a list of shapes.
type list struct {
	typ   uint32
	level int
	// section is the section of the rows of the list, or nil for the cells
	// of the sheet itself.
	section *Section
	name    string
	// order holds the IDs of the rows in their order, from the list chunk.
	order []int
	// shapes maps the ID of each chunk ShapeID to the ID of its shape.
	shapes map[int]int
}

// isList reports whether a chunk of the type is a list chunk.
func isList(typ uint32) bool {
	return typ >= 0x64 && typ <= 0x76
}

// shapeTypes maps the type of a shape chunk to the type of its shape.
var shapeTypes = map[uint32]string{
	typeShapeGroup:   "Group",
	typeShapeShape:   "Shape",
	typeShapeGuide:   "Guide",
	typeShapeForeign: "Foreign",
}

// readChunks reads a sequence of chunks into objects. The level of a chunk
// says which object or list it belongs to. id is the ID of an object
// whose chunk gives none.
func (r *reader) readChunks(chunks []*hdgf.Chunk, id int) []*object {
	var objs []*object
	var cur *object
	var l *list
	finish := func() {
		if l != nil && cur != nil {
			cur.endList(l)
		}
		l = nil
	}
	for _, c := range chunks {
		if !r.charge(1, int64(len(c.Data))) {
			break
		}
		h := c.Header
		level := int(h.Unknown2)
		chunkID := int(int32(h.ID))
		if l != nil && level <= l.level {
			finish()
		}
		if cur != nil && level <= cur.level {
			finish()
			cur.end(r)
			cur = nil
		}
		switch {
		case h.Type == typePage:
			objs = append(objs, &object{typ: typePage, id: chunkID, level: level, backPage: readBackPage(c.Data)})
			continue
		case h.Type == typePageSheet || h.Type == typeStyleSheet || shapeTypes[h.Type] != "":
			if chunkID < 0 {
				chunkID = id
			}
			cur = &object{typ: h.Type, id: chunkID, level: level, sheet: newSheet()}
			t := shapeTypes[h.Type]
			readStyles(cur.sheet, c.Data, t != "")
			if t != "" {
				cur.shape = &Shape{ID: chunkID, Type: t, Master: -1, MasterShape: -1}
				readShapeHeader(cur.shape, c.Data)
			}
			objs = append(objs, cur)
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case isList(h.Type):
			l = cur.startList(c, level)
		case h.Type == typeText:
			cur.text = r.decodeText(c)
		case h.Type == typeForeignData:
			cur.foreignData = c.Data
		case h.Type == typeOLEData:
			if int64(len(cur.ole)+len(c.Data)) <= r.lim.MaxMemory {
				cur.ole = append(cur.ole, c.Data...)
			}
		case h.Type == typeShapeData:
			if cur.shapeData == nil {
				cur.shapeData = make(map[int][]byte)
			}
			cur.shapeData[chunkID] = c.Data
		case h.Type == typeNameList:
			l = &list{typ: h.Type, level: level}
		case h.Type == typeName:
			if cur.names == nil {
				cur.names = make(map[int]string)
			}
			cur.names[chunkID] = r.decodeName(c.Data)
		case h.Type == typeShapeID:
			if l != nil && l.shapes != nil && len(c.Data) >= 4 {
				l.shapes[chunkID] = int(int32(binary.LittleEndian.Uint32(c.Data)))
			}
		default:
			r.readCellChunk(cur, l, c, chunkID)
		}
	}
	finish()
	if cur != nil {
		cur.end(r)
	}
	return objs
}

// readStyles reads the IDs of the styles of a sheet, at the offsets 34, 42
// and 50 of the data of its chunk: the line style, the fill style and the
// text style of a style or a page, and the fill style, the line style and
// the text style of a shape. A file confirms the order of a shape: in
// tdf154379-DrawingUnits-type.vsd of the tests of libvisio, a shape takes
// at 34 a style that holds only the cells of a fill, at 42 a style that
// holds only the cells of a line, and at 50 a style that holds only the
// cells of a text. chunks_parse_cmds.tbl of POI gives the line style at 34
// for a shape too, and that file shows that it is wrong.
func readStyles(s *Sheet, data []byte, shape bool) {
	offs := [...]int{34, 42, 50}
	if shape {
		offs[0], offs[1] = 42, 34
	}
	for i, off := range offs {
		if off+4 <= len(data) {
			if v := int32(binary.LittleEndian.Uint32(data[off:])); v >= 0 {
				s.Styles[i] = int(v)
			}
		}
	}
}

// readShapeHeader reads the parent, the master and the master shape of a
// shape, at the offsets 10, 18 and 26 of the data of its chunk.
func readShapeHeader(s *Shape, data []byte) {
	get := func(off int) int {
		if off+4 > len(data) {
			return -1
		}
		v := int32(binary.LittleEndian.Uint32(data[off:]))
		if v < 0 {
			return -1
		}
		return int(v)
	}
	s.Parent = max(get(10), 0)
	s.Master = get(18)
	s.MasterShape = get(26)
}

// startList starts the list of the list chunk c.
func (o *object) startList(c *hdgf.Chunk, level int) *list {
	l := &list{typ: c.Header.Type, level: level}
	switch c.Header.Type {
	case typeGeomList:
		l.name = "Geometry" + strconv.Itoa(o.geoms)
		o.geoms++
		l.section = &Section{Cells: make(map[string]Cell)}
		o.sheet.Sections[l.name] = l.section
	case typeCharList:
		l.name = "Character"
	case typeParaList:
		l.name = "Paragraph"
	case typeLayerList:
		l.name = "Layer"
	case typeShapeList:
		l.shapes = make(map[int]int)
	case typeFieldList:
		l.name = "Field"
	}
	if l.name != "" && l.section == nil {
		l.section = &Section{Cells: make(map[string]Cell)}
		o.sheet.Sections[l.name] = l.section
	}
	// a list chunk with a trailer holds the length of a header, the length
	// of the list of the IDs of its rows, the header, then the IDs, whose
	// last ones are in the trailer
	data := slices.Concat(c.Data, c.Trailer)
	if c.Header.HasTrailer() && len(data) >= 8 {
		sub := int(binary.LittleEndian.Uint32(data))
		n := int(binary.LittleEndian.Uint32(data[4:]))
		// sub <= len(data)-8, because the sum can overflow an int of 32
		// bits
		if sub >= 0 && n >= 0 && sub <= len(data)-8 {
			ids := data[8+sub:]
			n = min(n, len(ids)) / 4
			for i := range n {
				l.order = append(l.order, int(int32(binary.LittleEndian.Uint32(ids[4*i:]))))
			}
		}
	}
	return l
}

// endList puts the rows of the list l in the order of its list chunk.
func (o *object) endList(l *list) {
	if l.shapes != nil {
		ids := l.order
		if len(ids) == 0 {
			for k := range l.shapes {
				ids = append(ids, k)
			}
			slices.Sort(ids)
		}
		for _, k := range ids {
			if s, ok := l.shapes[k]; ok {
				o.shapes = append(o.shapes, s)
			}
		}
		return
	}
	if l.section == nil || len(l.order) == 0 {
		return
	}
	pos := make(map[int]int, len(l.order))
	for i, ix := range l.order {
		if _, ok := pos[ix]; !ok {
			pos[ix] = i
		}
	}
	key := func(r *Row) int {
		if p, ok := pos[r.IX]; ok {
			return p
		}
		return len(pos) + r.IX
	}
	if l.typ == typeFieldList {
		// a mark of a field in the text counts the fields in their order
		slices.SortStableFunc(l.section.Rows, func(a, b *Row) int { return key(a) - key(b) })
		for i, row := range l.section.Rows {
			row.IX = i
		}
		return
	}
	sorted := slices.IsSortedFunc(l.section.Rows, func(a, b *Row) int { return key(a) - key(b) })
	if !sorted {
		slices.SortStableFunc(l.section.Rows, func(a, b *Row) int { return key(a) - key(b) })
		if l.typ == typeGeomList {
			// the rows of a Geometry section draw in the order of their
			// indexes
			for i, row := range l.section.Rows {
				row.IX = i + 1
			}
		}
	}
}

// readCellChunk reads a chunk of cells: the cells of the sheet, the cells
// of a section, or a row of a section.
func (r *reader) readCellChunk(o *object, l *list, c *hdgf.Chunk, id int) {
	typ := c.Header.Type
	data := c.Data
	switch typ {
	case typeLayerMem:
		o.sheet.Cells["LayerMember"] = Cell{V: r.layerMember(data)}
		return
	case typeTextField:
		if l != nil && l.section != nil && l.typ == typeFieldList && len(l.section.Rows) < r.lim.MaxObjects {
			row := &Row{IX: id, Cells: make(map[string]Cell)}
			l.section.Rows = append(l.section.Rows, row)
			if f, ok := readField(data, r.version); ok {
				o.fields = append(o.fields, pendingField{row: row, f: f})
			}
		}
		return
	case typeForeignDataType:
		if len(data) >= 53 {
			o.foreignType = int(binary.LittleEndian.Uint16(data[36:]))
			o.foreignMode = int(binary.LittleEndian.Uint16(data[38:]))
			o.foreignFormat = int(binary.LittleEndian.Uint32(data[49:]))
		}
	}
	def, ok := chunkDefs[typ]
	if !ok {
		return
	}
	cells := o.sheet.Cells
	var row *Row
	switch {
	case l != nil && l.section != nil && typ == typeGeometry:
		cells = l.section.Cells
	case l != nil && l.section != nil && (def.row != "" || l.typ != typeGeomList):
		if len(l.section.Rows) >= r.lim.MaxObjects {
			return
		}
		row = &Row{IX: id, T: def.row, Cells: make(map[string]Cell)}
		l.section.Rows = append(l.section.Rows, row)
		cells = row.Cells
	case def.row != "":
		// a row of a Geometry section outside of its list
		return
	}
	readCells(def, data, cells)
	if def.formulas {
		if starts, ok := blockStarts[typ]; ok {
			start := starts[0]
			if r.version > 6 {
				start = starts[1]
			}
			readFormulas(def, data, start, r.version, cells)
		}
	}
	switch typ {
	case 0x94:
		readChar(data, cells)
		if row != nil && len(data) >= 4 {
			o.addCount("Character", row.IX, int(binary.LittleEndian.Uint32(data)))
		}
	case 0x95:
		if row != nil && len(data) >= 4 {
			o.addCount("Paragraph", row.IX, int(binary.LittleEndian.Uint32(data)))
		}
		r.readBullet(data, cells)
	case typeTextBlock:
		if len(data) > 37 {
			v := "0"
			if ix := data[37]; ix != 0 && ix != 0xff {
				v = strconv.Itoa(int(ix))
			}
			cells["TextBkgnd"] = Cell{V: v}
		}
	case typePolylineTo, typeNURBSTo:
		if row != nil {
			r.readPoints(o, row, data)
		}
	}
}

// addCount records the count of the characters of the row ix of the
// section name.
func (o *object) addCount(name string, ix, n int) {
	if o.counts == nil {
		o.counts = make(map[string][]rowCount)
	}
	o.counts[name] = append(o.counts[name], rowCount{ix, n})
}

// readChar reads the cells of a row of the section Character that are
// bits: the case at 12, the position at 13, and the lines at 26.
func readChar(data []byte, cells map[string]Cell) {
	if len(data) > 13 {
		switch {
		case data[12]&1 != 0:
			cells["Case"] = Cell{V: "1"}
		case data[12]&2 != 0:
			cells["Case"] = Cell{V: "2"}
		}
		switch {
		case data[13]&1 != 0:
			cells["Pos"] = Cell{V: "1"}
		case data[13]&2 != 0:
			cells["Pos"] = Cell{V: "2"}
		}
	}
	if len(data) > 26 {
		b := data[26]
		cells["DblUnderline"] = Cell{V: strconv.Itoa(int(b & 1))}
		cells["Strikethru"] = Cell{V: strconv.Itoa(int(b >> 2 & 1))}
		cells["DoubleStrikethrough"] = Cell{V: strconv.Itoa(int(b >> 5 & 1))}
	}
}

// readBullet reads the string of the bullet of a row of the section
// Paragraph, from the block of the type 2 and the index 8: 1 byte, the
// length, then the characters.
func (r *reader) readBullet(data []byte, cells map[string]Cell) {
	start := 73
	if r.version > 6 {
		start = 123
	}
	for b := data[min(start, len(data)):]; len(b) >= 6; {
		n := int(binary.LittleEndian.Uint32(b))
		if n < 6 || n > len(b) {
			return
		}
		if b[4] == 2 && b[5] == 8 && n >= 8 {
			k := int(b[7])
			s := b[8:n]
			if r.version > 6 {
				s = s[:min(2*k, len(s))]
				cells["BulletStr"] = Cell{V: decodeUTF16(s)}
			} else {
				s = s[:min(k, len(s))]
				cells["BulletStr"] = Cell{V: msole.Decode(s, 1252)}
			}
			return
		}
		b = b[n:]
	}
}

// layerMember reads the layers of a shape: 13 bytes, the length in 1 byte,
// then the characters.
func (r *reader) layerMember(data []byte) string {
	if len(data) < 14 {
		return ""
	}
	n := int(data[13])
	s := data[14:]
	if r.version > 6 {
		return decodeUTF16(s[:min(2*n, len(s))])
	}
	return msole.Decode(s[:min(n, len(s))], 1252)
}

// decodeName decodes an entry of the name list of a shape: UTF-16LE from
// Visio 11, or bytes in the code page windows-1252 before, which end with
// 0.
func (r *reader) decodeName(b []byte) string {
	if r.version > 6 {
		return decodeUTF16(b)
	}
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	return msole.Decode(b, 1252)
}

// decodeUTF16 decodes UTF-16LE without its last characters 0.
func decodeUTF16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	for len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	return string(utf16.Decode(u))
}

// decodeText decodes the text of a chunk Text: 8 bytes, then the text in
// UTF-16LE from Visio 11, or in the code page windows-1252 before.
func (r *reader) decodeText(c *hdgf.Chunk) []rune {
	if len(c.Data) < 8 {
		return nil
	}
	b := c.Data[8:]
	if r.version > 6 {
		return []rune(decodeUTF16(b))
	}
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	return []rune(msole.Decode(b, 1252))
}

// end finishes the object: its text and its picture.
func (o *object) end(r *reader) {
	if o.shape == nil {
		return
	}
	o.shape.Sheet = *o.sheet
	if o.text != nil {
		o.shape.Text = buildText(o.text, o.counts["Character"], o.counts["Paragraph"], r.version > 6)
	}
	if o.foreignData != nil {
		o.shape.Foreign = foreign(o.foreignType, o.foreignMode, o.foreignFormat, o.foreignData)
	}
	if o.shape.Foreign == nil && o.ole != nil {
		if pic := olePicture(o.ole, r.lim); pic != nil {
			o.shape.Foreign = &Foreign{Data: pic}
		}
	}
	for _, p := range o.fields {
		text, pic := p.f.text(o.names)
		p.row.Cells["Value"] = Cell{V: text}
		if pic != "" {
			p.row.Cells["Format"] = Cell{V: pic}
		}
	}
	for _, p := range o.pending {
		// each row that names the shape data reads its points again
		if data, ok := o.shapeData[p.data]; ok && r.charge(1, int64(len(data))) {
			readShapeData(p.row, data)
		}
	}
}

// fieldMark6 marks a field in the text of Visio 6, as U+FFFC does from
// Visio 11.
const fieldMark6 = '\x1e'

// buildText splits the text into runs, with the marks of the rows of the
// sections Character and Paragraph and of the fields. Each row styles the
// count of the characters that it gives, in UTF-16 units from Visio 11,
// and the last row styles the rest.
func buildText(text []rune, chars, paras []rowCount, units16 bool) []TextItem {
	// the text ends with the mark of the end of its last paragraph
	var items []TextItem
	type cursor struct {
		rows []rowCount
		i    int
		end  int
		kind int
	}
	cs := []*cursor{{rows: chars, kind: CharMark}, {rows: paras, kind: ParaMark}}
	for _, c := range cs {
		c.end = -1
	}
	field := 0
	var run []rune
	flush := func() {
		if len(run) > 0 {
			items = append(items, TextItem{Kind: TextRun, Text: string(run)})
			run = run[:0]
		}
	}
	pos := 0
	for _, ch := range text {
		for _, c := range cs {
			if c.i < len(c.rows) && (c.end < 0 || pos >= c.end) {
				row := c.rows[c.i]
				flush()
				items = append(items, TextItem{Kind: c.kind, IX: row.ix})
				c.i++
				if row.n > 0 && c.i < len(c.rows) {
					c.end = pos + row.n
				} else {
					c.end = int(^uint(0) >> 1)
				}
			}
		}
		if ch == '\ufffc' || ch == fieldMark6 {
			flush()
			items = append(items, TextItem{Kind: FieldMark, IX: field})
			field++
		} else {
			run = append(run, ch)
		}
		if units16 && ch >= 0x10000 {
			pos += 2
		} else {
			pos++
		}
	}
	flush()
	return items
}

// readPoints reads the points of a row PolylineTo or NURBSTo: from the
// shape data that the row names, or from the formula of the cell A or E.
func (r *reader) readPoints(o *object, row *Row, data []byte) {
	// the byte after X and Y names shape data with 0x8b for a polyline and
	// 0x8a for a NURBS, then the ID of the data at 4 bytes after it
	off := 19
	if row.T == "NURBSTo" {
		off = 51
	}
	if off+8 <= len(data) && (data[off] == 0x8b || data[off] == 0x8a) {
		o.pending = append(o.pending, pendingRow{row: row, data: int(int32(binary.LittleEndian.Uint32(data[off+4:])))})
	}
}

// readShapeData reads the points of the shape data of a row PolylineTo or
// NURBSTo into the formula of its cell A or E: the type of the data in 1
// byte, 15 bytes, then the points.
func readShapeData(row *Row, data []byte) {
	if len(data) < 16 {
		return
	}
	typ := data[0]
	b := data[16:]
	switch {
	case typ == 0x80 && row.T == "PolylineTo" && len(b) >= 6:
		xType, yType := int(b[0]), int(b[1])
		n := int(binary.LittleEndian.Uint32(b[2:]))
		b = b[6:]
		n = min(n, len(b)/16)
		var f strings.Builder
		f.WriteString("POLYLINE(" + strconv.Itoa(xType) + "," + strconv.Itoa(yType))
		for i := range n {
			x, _ := readF64(b, 16*i)
			y, _ := readF64(b, 16*i+8)
			f.WriteString("," + formatNum(x) + "," + formatNum(y))
		}
		row.Cells["A"] = Cell{F: f.String() + ")"}
	case typ == 0x82 && row.T == "NURBSTo" && len(b) >= 16:
		last, _ := readF64(b, 0)
		degree := int(binary.LittleEndian.Uint16(b[8:]))
		xType, yType := int(b[10]), int(b[11])
		n := int(binary.LittleEndian.Uint32(b[12:]))
		b = b[16:]
		n = min(n, len(b)/32)
		var f strings.Builder
		f.WriteString("NURBS(" + formatNum(last) + "," + strconv.Itoa(degree) + "," + strconv.Itoa(xType) + "," + strconv.Itoa(yType))
		for i := range n {
			for j := range 4 {
				v, _ := readF64(b, 32*i+8*j)
				f.WriteString("," + formatNum(v))
			}
		}
		row.Cells["E"] = Cell{F: f.String() + ")"}
	}
}

// tree builds the shapes of a page from its objects: the shapes that the
// shape list of the page names, in its order, with the shapes of each
// group in the order of the shape list of the group. A shape that no
// list names goes in its parent, or on the page.
func tree(objs []*object, maxDepth int) []*Shape {
	byID := make(map[int]*object)
	var order []int
	var top []int
	for _, o := range objs {
		switch {
		case o.shape != nil:
			if _, ok := byID[o.id]; !ok {
				byID[o.id] = o
				order = append(order, o.id)
			}
		case o.typ == typePageSheet:
			top = append(top, o.shapes...)
		}
	}
	placed := make(map[int]bool)
	var build func(ids []int, depth int) []*Shape
	build = func(ids []int, depth int) []*Shape {
		var list []*Shape
		for _, id := range ids {
			o, ok := byID[id]
			if !ok || placed[id] || depth > maxDepth {
				continue
			}
			placed[id] = true
			o.shape.Children = build(o.shapes, depth+1)
			list = append(list, o.shape)
		}
		return list
	}
	shapes := build(top, 0)
	// the shapes that no list names
	for _, id := range order {
		if placed[id] {
			continue
		}
		o := byID[id]
		placed[id] = true
		o.shape.Children = append(o.shape.Children, build(o.shapes, 1)...)
		if p, ok := byID[o.shape.Parent]; ok && o.shape.Parent != 0 && p != o {
			p.shape.Children = append(p.shape.Children, o.shape)
			continue
		}
		shapes = append(shapes, o.shape)
	}
	return shapes
}
