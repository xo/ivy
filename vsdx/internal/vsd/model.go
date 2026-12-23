// Package vsd reads a binary Visio file of Visio 2000 to 2010 (D83, D94)
// into a model of ShapeSheets, which the package vsdx draws as it draws a
// file of Office Open XML.
//
// The package internal/hdgf reads the layers of the stream VisioDocument:
// the pointers, the streams and the chunks. This package reads the chunks:
// the cells and their values, the formulas of the cells of the position
// and of the geometry, the styles, the masters, the pages and the
// background pages, the color table, the names of the fonts, the text and
// the foreign data. Each cell takes the name and the unit that [MS-VSDX]
// gives it, so that a sheet of a binary file and a sheet of a file of
// Office Open XML are the same.
//
// Microsoft publishes no specification of the binary format. The layout of
// the chunks comes from chunks_parse_cmds.tbl of internal/hdgf and from the
// files of the corpus, which the pages of Visio and libvisio show.
package vsd

// Document is a binary Visio drawing.
type Document struct {
	// Version is 6 for Visio 2000 and 2002, and 11 for Visio 2003 to 2010.
	Version int
	// Colors is the color table, by index.
	Colors []RGB
	// Fonts maps the ID of each font to its name.
	Fonts map[int]string
	// Styles maps the ID of each style to its sheet.
	Styles map[int]*Sheet
	// Pages are the pages in the order of the file.
	Pages []*Page
	// Masters maps the ID of each master to the master.
	Masters map[int]*Master
}

// RGB is a color of the color table.
type RGB struct {
	R, G, B uint8
}

// Page is a page of the drawing.
type Page struct {
	ID         int
	Background bool
	// BackPage is the ID of the background page of the page, or -1.
	BackPage int
	Sheet    *Sheet
	// Shapes are the shapes of the page, the first at the back.
	Shapes []*Shape
}

// Master is a master of the drawing.
type Master struct {
	ID     int
	Sheet  *Sheet
	Shapes []*Shape

	// Name and NameU are the name and the universal name of the master, or
	// "".
	Name, NameU string
}

// Shape is a shape of a page or of a master.
type Shape struct {
	Sheet
	ID int
	// Type is "Shape", "Group", "Guide" or "Foreign".
	Type string
	// Master is the ID of the master of the shape, and MasterShape the ID
	// of its shape in that master. Each one is -1 when the shape has none.
	Master, MasterShape int
	// Parent is the ID of the group of the shape, or 0.
	Parent int
	// Text is the text of the shape, or nil.
	Text []TextItem
	// Foreign is the picture of the shape, or nil.
	Foreign *Foreign
	// Children are the shapes of a group, the first at the back.
	Children []*Shape
}

// Sheet is a ShapeSheet: the cells and the sections of a shape, of a style
// or of a page. The names of the cells and of the sections are those of
// [MS-VSDX].
type Sheet struct {
	Cells map[string]Cell
	// Sections maps the name of each section to the section. The name of
	// a Geometry section ends with its index, from 0.
	Sections map[string]*Section
	// Styles are the IDs of the line style, the fill style and the text
	// style, or -1.
	Styles [3]int
}

// Cell is a cell: its value, as [MS-VSDX] writes it, and its formula, or
// "".
type Cell struct {
	V, F string
}

// Section is a section of a ShapeSheet.
type Section struct {
	// Cells are the cells of the section itself, such as NoFill of a
	// Geometry section.
	Cells map[string]Cell
	// Rows are the rows in their order.
	Rows []*Row
}

// Row is a row of a section.
type Row struct {
	// IX is the index of the row.
	IX int
	// T is the type of a row of a Geometry section, such as "LineTo".
	T     string
	Cells map[string]Cell
}

// The kinds of a TextItem.
const (
	// TextRun is a run of text.
	TextRun = iota
	// CharMark starts the characters of a row of the section Character.
	CharMark
	// ParaMark starts the paragraphs of a row of the section Paragraph.
	ParaMark
	// FieldMark is a field, with the index of its row of the section
	// Field.
	FieldMark
)

// TextItem is a run of the text of a shape, or a mark in the text.
type TextItem struct {
	Kind int
	Text string
	IX   int
}

// Foreign is the picture of a shape: an image, a metafile, or the picture
// of an OLE object.
type Foreign struct {
	// Data is the picture, as a file of its format: BMP, JPEG, GIF, TIFF,
	// PNG, EMF or WMF.
	Data []byte
}

// newSheet returns an empty sheet.
func newSheet() *Sheet {
	return &Sheet{Cells: make(map[string]Cell), Sections: make(map[string]*Section), Styles: [3]int{-1, -1, -1}}
}
