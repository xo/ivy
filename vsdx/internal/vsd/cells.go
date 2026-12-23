package vsd

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
)

// The types of the chunks that the package reads. Each one is a row or a
// group of cells of a ShapeSheet, or an object such as a shape.
const (
	typeForeignData     = 0x0c
	typeText            = 0x0e
	typePage            = 0x15
	typeColors          = 0x16
	typeFontList        = 0x18
	typeFontIX          = 0x19
	typeStyles          = 0x1a
	typeStencils        = 0x1d
	typeStencilPage     = 0x1e
	typePages           = 0x27
	typePageSheet       = 0x46
	typeShapeGroup      = 0x47
	typeShapeShape      = 0x48
	typeStyleSheet      = 0x4a
	typeShapeGuide      = 0x4d
	typeShapeForeign    = 0x4e
	typeShapeList       = 0x65
	typeCharList        = 0x69
	typeParaList        = 0x6a
	typeGeomList        = 0x6c
	typeLayerList       = 0x6f
	typeShapeID         = 0x83
	typeGeometry        = 0x89
	typeNURBSTo         = 0xc3
	typePolylineTo      = 0xc1
	typeForeignDataType = 0x98
	typeLayerMem        = 0xa7
	typeMisc            = 0xa4
	typeTextBlock       = 0x87
	typeShapeData       = 0xd1
	typeFieldList       = 0x66
	typeTextField       = 0xa1
	typeNameList        = 0x2c
	typeNames           = 0x32
	typeNameEntry       = 0x33
	typeNameIDX         = 0xc9
	typeName            = 0x2d
	typeOLEData         = 0x1f
	typeFontFace        = 0xd7
	typeFontFaces       = 0xd8
)

// The kinds of the values of the cells.
const (
	// kindNum is a number of 8 bytes, after the byte of its unit.
	kindNum = iota
	// kindRaw is a number of 8 bytes without a byte of a unit.
	kindRaw
	// kindByte is a byte.
	kindByte
	// kindBit is a bit of a byte.
	kindBit
	// kindColor is the index of a color, then its red, green, blue and
	// transparency.
	kindColor
	// kindU16 is a number of 2 bytes.
	kindU16
)

// cellDef is a cell of a chunk: its name, its offset in the data of the
// chunk, the kind of its value, and the mask of a bit.
type cellDef struct {
	name string
	off  int
	kind int
	mask uint8
}

// chunkDef describes the cells of a type of chunk. The cells are in the
// order of their indexes, which the formulas of the chunk give.
type chunkDef struct {
	// row is the type of a row of a Geometry section, such as "LineTo", or
	// "" for the cells of a sheet or of another section.
	row   string
	cells []cellDef
	// formulas reports a chunk whose formulas the package reads, and
	// formulaCells names the only cells whose formulas it keeps, or is nil
	// for each cell.
	formulas     bool
	formulaCells []string
}

// num returns a definition of a number after the byte of its unit.
func num(name string, off int) cellDef {
	return cellDef{name: name, off: off, kind: kindNum}
}

// raw returns a definition of a number without the byte of its unit.
func raw(name string, off int) cellDef {
	return cellDef{name: name, off: off, kind: kindRaw}
}

// byt returns a definition of a byte.
func byt(name string, off int) cellDef {
	return cellDef{name: name, off: off, kind: kindByte}
}

// bit returns a definition of a bit of a byte.
func bit(name string, off int, mask uint8) cellDef {
	return cellDef{name: name, off: off, kind: kindBit, mask: mask}
}

// col returns a definition of a color.
func col(name string, off int) cellDef {
	return cellDef{name: name, off: off, kind: kindColor}
}

// xy returns the cells X and Y of a row of a Geometry section, and the
// others that follow them.
func xy(rest ...cellDef) []cellDef {
	return append([]cellDef{num("X", 1), num("Y", 10)}, rest...)
}

// chunkDefs maps the type of a chunk of cells to its cells. The offsets of
// the numbers are those of chunks_parse_cmds.tbl, less the 19 bytes of the
// header of a chunk. Visio 6 and Visio 11 share them, and Visio 11 adds
// cells at the end of some chunks.
var chunkDefs = map[uint32]chunkDef{
	// XForm
	0x9b: {formulas: true, cells: []cellDef{
		num("PinX", 1), num("PinY", 10), num("Width", 19), num("Height", 28), num("LocPinX", 37),
		num("LocPinY", 46), num("Angle", 55), byt("FlipX", 63), byt("FlipY", 64), byt("ResizeMode", 65),
	}},
	// XForm1D
	0x9d: {formulas: true, cells: []cellDef{num("BeginX", 1), num("BeginY", 10), num("EndX", 19), num("EndY", 28)}},
	// TextXForm
	0x9c: {formulas: true, cells: []cellDef{
		num("TxtPinX", 1), num("TxtPinY", 10), num("TxtWidth", 19), num("TxtHeight", 28),
		num("TxtLocPinX", 37), num("TxtLocPinY", 46), num("TxtAngle", 55),
	}},
	// Line, with the formulas of the arrows, such as USE("Generalization
	// Arrow") for the custom line end 254
	0x85: {formulas: true, formulaCells: []string{"BeginArrow", "EndArrow"}, cells: []cellDef{
		num("LineWeight", 1), col("LineColor", 9), byt("LinePattern", 14), num("Rounding", 16),
		byt("EndArrowSize", 24), byt("BeginArrow", 25), byt("EndArrow", 26), byt("LineCap", 27), byt("BeginArrowSize", 28),
	}},
	// Fill
	0x86: {cells: []cellDef{
		col("FillForegnd", 0), col("FillBkgnd", 5), byt("FillPattern", 10),
		col("ShdwForegnd", 11), col("ShdwBkgnd", 16), byt("ShdwPattern", 21),
	}},
	// TextBlock
	typeTextBlock: {cells: []cellDef{
		num("LeftMargin", 1), num("RightMargin", 10), num("TopMargin", 19), num("BottomMargin", 28),
		byt("VerticalAlign", 36), num("DefaultTabStop", 43), byt("TextDirection", 63),
	}},
	// PageProps
	0x92: {cells: []cellDef{
		num("PageWidth", 1), num("PageHeight", 10), num("ShdwOffsetX", 19), num("ShdwOffsetY", 28),
		num("PageScale", 37), num("DrawingScale", 46), byt("DrawingSizeType", 54), byt("DrawingScaleType", 55),
	}},
	// Misc
	typeMisc: {cells: []cellDef{bit("NoObjHandles", 0, 1), bit("NonPrinting", 0, 2), bit("HideText", 0, 0x20)}},
	// Group
	0xbe: {cells: []cellDef{byt("SelectMode", 0), byt("DisplayMode", 1)}},
	// ForeignDataType
	typeForeignDataType: {cells: []cellDef{num("ImgOffsetX", 1), num("ImgOffsetY", 10), num("ImgWidth", 19), num("ImgHeight", 28)}},
	// the section header of a Geometry section
	typeGeometry: {cells: []cellDef{bit("NoFill", 0, 1), bit("NoLine", 0, 2), bit("NoShow", 0, 4), bit("NoSnap", 0, 8)}},
	// the rows of a Geometry section
	0x8a:           {row: "MoveTo", formulas: true, cells: xy()},
	0x8b:           {row: "LineTo", formulas: true, cells: xy()},
	0x8c:           {row: "ArcTo", formulas: true, cells: xy(num("A", 19))},
	0x8d:           {row: "InfiniteLine", formulas: true, cells: xy(num("A", 19), num("B", 28))},
	0x8f:           {row: "Ellipse", formulas: true, cells: xy(num("A", 19), num("B", 28), num("C", 37), num("D", 46))},
	0x90:           {row: "EllipticalArcTo", formulas: true, cells: xy(num("A", 19), num("B", 28), num("C", 37), num("D", 46))},
	0xa5:           {row: "SplineStart", formulas: true, cells: xy(raw("A", 18), raw("B", 26), raw("C", 34), byt("D", 42))},
	0xa6:           {row: "SplineKnot", formulas: true, cells: xy(raw("A", 18))},
	typeNURBSTo:    {row: "NURBSTo", formulas: true, cells: xy(raw("A", 18), raw("B", 26), raw("C", 34), raw("D", 42))},
	typePolylineTo: {row: "PolylineTo", formulas: true, cells: xy()},
	// Char
	0x94: {cells: []cellDef{
		{name: "Font", off: 4, kind: kindU16}, col("Color", 6), byt("Style", 11), num("Size", 18),
	}},
	// Para
	0x95: {cells: []cellDef{
		num("IndFirst", 5), num("IndLeft", 14), num("IndRight", 23), num("SpLine", 32), num("SpBefore", 41),
		num("SpAfter", 50), byt("HorzAlign", 58), byt("Bullet", 59),
	}},
	// Layer
	0xa8: {cells: []cellDef{byt("Visible", 14), byt("Print", 15)}},
}

// blockStarts maps the type of a chunk to the offset of its blocks in its
// data, which hold the formulas of its cells, for Visio 6 and for Visio
// 11. The offsets are those of BlockStarts of chunks_parse_cmds.tbl, less
// the 19 bytes of the header of a chunk.
var blockStarts = map[uint32][2]int{
	0x9b: {69, 69}, 0x9d: {38, 38}, 0x9c: {69, 69},
	0x8a: {20, 20}, 0x8b: {20, 20}, 0x8c: {29, 29}, 0x8d: {38, 38}, 0x8f: {56, 56}, 0x90: {56, 56},
	0xa5: {46, 46}, 0xa6: {28, 28}, typeNURBSTo: {61, 61}, typePolylineTo: {29, 29},
	0x95: {73, 123}, typeMisc: {23, 45}, 0x85: {35, 35},
}

// formatNum formats a number as the value of a cell.
func formatNum(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// readF64 returns the number of 8 bytes at off of data.
func readF64(data []byte, off int) (float64, bool) {
	if off < 0 || off+8 > len(data) {
		return 0, false
	}
	v := math.Float64frombits(binary.LittleEndian.Uint64(data[off:]))
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// hexColor formats a color as the value of a cell.
func hexColor(r, g, b uint8) string {
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// readCells reads the cells of def from the data of a chunk into cells.
func readCells(def chunkDef, data []byte, cells map[string]Cell) {
	for _, c := range def.cells {
		switch c.kind {
		case kindNum:
			if v, ok := readF64(data, c.off); ok {
				cells[c.name] = Cell{V: formatNum(v)}
			}
		case kindRaw:
			if v, ok := readF64(data, c.off); ok {
				cells[c.name] = Cell{V: formatNum(v)}
			}
		case kindByte:
			if c.off < len(data) {
				cells[c.name] = Cell{V: strconv.Itoa(int(data[c.off]))}
			}
		case kindBit:
			if c.off < len(data) {
				v := "0"
				if data[c.off]&c.mask != 0 {
					v = "1"
				}
				cells[c.name] = Cell{V: v}
			}
		case kindU16:
			if c.off+2 <= len(data) {
				cells[c.name] = Cell{V: strconv.Itoa(int(binary.LittleEndian.Uint16(data[c.off:])))}
			}
		case kindColor:
			if c.off+5 > len(data) {
				continue
			}
			ix, r, g, b, a := data[c.off], data[c.off+1], data[c.off+2], data[c.off+3], data[c.off+4]
			if r == 0 && g == 0 && b == 0 && a == 0 && ix != 0 {
				// a color of the color table, without its value
				cells[c.name] = Cell{V: strconv.Itoa(int(ix))}
				continue
			}
			cells[c.name] = Cell{V: hexColor(r, g, b)}
			if a != 0 {
				cells[c.name+"Trans"] = Cell{V: formatNum(float64(a) / 255)}
			}
		}
	}
}
