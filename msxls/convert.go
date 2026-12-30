package msxls

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"unicode/utf16"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/numfmt"
	"github.com/xo/ivy/internal/odraw"
	"github.com/xo/ivy/internal/sheet"
)

// This file converts the records of a workbook into the model of
// internal/sheet, which puts the sheets on pages as xlsx and odf do.

// defaultPalette is the palette of a workbook without the record PALETTE
// (MS-XLS 2.5.161). The colors 0 to 7 repeat the colors 8 to 15.
var defaultPalette = func() [64]color.NRGBA {
	rgb := [...]uint32{
		0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
		0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
		0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xC0C0C0, 0x808080,
		0x9999FF, 0x993366, 0xFFFFCC, 0xCCFFFF, 0x660066, 0xFF8080, 0x0066CC, 0xCCCCFF,
		0x000080, 0xFF00FF, 0xFFFF00, 0x00FFFF, 0x800080, 0x800000, 0x008080, 0x0000FF,
		0x00CCFF, 0xCCFFFF, 0xCCFFCC, 0xFFFF99, 0x99CCFF, 0xFF99CC, 0xCC99FF, 0xFFCC99,
		0x3366FF, 0x33CCCC, 0x99CC00, 0xFFCC00, 0xFF9900, 0xFF6600, 0x666699, 0x969696,
		0x003366, 0x339966, 0x003300, 0x333300, 0x993300, 0x993366, 0x333399, 0x333333,
	}
	var p [64]color.NRGBA
	for i, v := range rgb {
		p[i] = color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	return p
}()

// biff5Palette is the palette of a workbook of BIFF5 without the record
// PALETTE. Excel 2024 gives Workbook.Colors these colors for
// libreoffice/xls/chartx2.xls, which has no record PALETTE. The colors 0 to
// 7 repeat the colors 8 to 15.
var biff5Palette = func() [64]color.NRGBA {
	rgb := [...]uint32{
		0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
		0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
		0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xC0C0C0, 0x808080,
		0x8080FF, 0x802060, 0xFFFFC0, 0xA0E0E0, 0x600080, 0xFF8080, 0x0080C0, 0xC0C0FF,
		0x000080, 0xFF00FF, 0xFFFF00, 0x00FFFF, 0x800080, 0x800000, 0x008080, 0x0000FF,
		0x00CCFF, 0x69FFFF, 0xCCFFCC, 0xFFFF99, 0xA6CAF0, 0xCC9CCC, 0xCC99FF, 0xE3E3E3,
		0x3366FF, 0x33CCCC, 0x339933, 0x999933, 0x996633, 0x996666, 0x666699, 0x969696,
		0x3333CC, 0x336666, 0x003300, 0x333300, 0x663300, 0x993366, 0x333399, 0x424242,
	}
	var p [64]color.NRGBA
	for i, v := range rgb {
		p[i] = color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	return p
}()

// nearest returns the color of the palette that Excel 2024 draws for the
// color c of a chart of BIFF5, whose formats have no index of the palette.
// Excel draws the color of the palette nearest to c, in the sum of the
// differences of the red, the green and the blue, the first of the colors
// 8 to 63 at the same distance. Excel 2024 drew 37 of 40 colors of the plot
// area of libreoffice/xls/chartx2.xls so, on 2026-12-26. It drew 222222 as
// 424242, 666666 as 808080, and E3E3E3, a color of the palette, as C0C0C0,
// while it drew the grays from E0E0E0 to EEEEEE but E3E3E3 as E3E3E3.
func (w *workbook) nearest(c color.NRGBA) color.NRGBA {
	if c == (color.NRGBA{0xe3, 0xe3, 0xe3, 255}) {
		return color.NRGBA{0xc0, 0xc0, 0xc0, 255}
	}
	best, dist := c, -1
	for _, p := range w.palette[8:] {
		d := absDiff(c.R, p.R) + absDiff(c.G, p.G) + absDiff(c.B, p.B)
		if dist < 0 || d < dist {
			best, dist = p, d
		}
	}
	return best
}

// absDiff returns the difference of a and b.
func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// color returns the color of the index icv of the palette. The system
// colors 64 and 0x7FFF are black, the color of the text, and 65 is white,
// the color of the window.
func (w *workbook) color(icv int) color.NRGBA {
	switch {
	case icv >= 0 && icv < len(w.palette):
		return w.palette[icv]
	case icv == 65:
		return color.NRGBA{255, 255, 255, 255}
	}
	return color.NRGBA{0, 0, 0, 255}
}

// builtinFormat returns the code of a number format that a workbook does
// not write.
func builtinFormat(i int) (string, bool) {
	return numfmt.Builtin(i)
}

// The horizontal and the vertical alignments of an XF.
var (
	hAligns = [8]string{"", "left", "center", "right", "fill", "justify", "centerContinuous", "distributed"}
	vAligns = [8]string{"top", "center", "bottom", "justify", "distributed", "bottom", "bottom", "bottom"}
)

// borderStyles are the widths in points and the lines of the styles of a
// border (MS-XLS 2.5.11). Excel 2024 prints a hair border one dot of 600
// dots per inch wide, as the borders of poi/xls/landscape-a4-drawing.xls
// show, and a thin, a medium and a thick border 8, 16 and 24 dots wide, as
// the probes c191-pt.xlsx and c191-hd.xlsx of round 32 of the review show
// (D118).
var borderStyles = [14]sheet.Border{
	{},
	{Width: 0.96, Line: "solid"},
	{Width: 1.92, Line: "solid"},
	{Width: 0.96, Line: "dashed"},
	{Width: 0.96, Line: "dotted"},
	{Width: 2.88, Line: "solid"},
	{Width: 2.25, Line: "double"},
	{Width: 0.12, Line: "solid"},
	{Width: 1.92, Line: "dashed"},
	{Width: 0.96, Line: "dashed"},
	{Width: 1.92, Line: "dashed"},
	{Width: 0.96, Line: "dotted"},
	{Width: 1.92, Line: "dotted"},
	{Width: 1.92, Line: "dashed"},
}

// border returns the border of the style dg and the color icv.
func (w *workbook) border(dg, icv int) sheet.Border {
	if dg <= 0 || dg >= len(borderStyles) {
		return sheet.Border{}
	}
	b := borderStyles[dg]
	if c := w.color(icv); c != (color.NRGBA{0, 0, 0, 255}) {
		b.Color = c
	}
	return b
}

// style converts an XF into a style (MS-XLS 2.4.353). It reads the font,
// the alignment, the wrap, the indent, the rotation, the borders and the
// fill of BIFF8, and the font, the alignment and the wrap of BIFF5.
func (w *workbook) style(xf []byte) sheet.Style {
	var st sheet.Style
	if len(xf) < 7 {
		return st
	}
	st.Font = w.font(int(le.Uint16(xf)))
	st.HAlign = hAligns[xf[6]&0x07]
	st.Wrap = xf[6]&0x08 != 0
	if v := vAligns[xf[6]>>4&0x07]; v != "bottom" {
		st.VAlign = v
	}
	if w.version < biff8 || len(xf) < 20 {
		return st
	}
	switch rot := int(xf[7]); {
	case rot == 255:
		st.Rotation = 255
	case rot > 90 && rot <= 180:
		st.Rotation = 90 - rot
	case rot <= 90:
		st.Rotation = rot
	}
	st.Indent = float64(xf[8]&0x0F) * sheet.IndentStep
	st.Shrink = xf[8]&0x10 != 0
	dg := le.Uint16(xf[10:])
	icv := le.Uint16(xf[12:])
	more := le.Uint32(xf[14:])
	st.Borders = [4]sheet.Border{
		w.border(int(dg>>8&0x0F), int(more&0x7F)),
		w.border(int(dg>>4&0x0F), int(icv>>7&0x7F)),
		w.border(int(dg>>12&0x0F), int(more>>7&0x7F)),
		w.border(int(dg&0x0F), int(icv&0x7F)),
	}
	st.Fill = w.fill(int(more>>26), le.Uint16(xf[18:]))
	return st
}

// styleExt sets the full colors of the XFExtNoFRT ext of the XF xf on st
// (MS-XLS 2.5.283): the colors of the fill, of the borders and of the
// text, which Excel 2007 and later take in place of the colors of the
// palette, and the font scheme. The pivot tables of
// libreoffice/xls/pivottable-ext-source-fields.xls have fills of the theme
// in light blue and gray, whose colors of the palette are violet and gray.
func (w *workbook) styleExt(st *sheet.Style, xf, ext []byte) {
	if w.version < biff8 || len(xf) < 20 || len(ext) < 8 {
		return
	}
	fls := int(le.Uint32(xf[14:]) >> 26)
	var fore, back color.NRGBA
	hasFore, hasBack := false, false
	n := int(le.Uint16(ext[6:]))
	at := 8
	for range min(n, 32) {
		if at+4 > len(ext) {
			break
		}
		typ, cb := le.Uint16(ext[at:]), int(le.Uint16(ext[at+2:]))
		if cb < 4 || at+cb > len(ext) {
			break
		}
		data := ext[at+4 : at+cb]
		at += cb
		if typ == 0x0E {
			// the font scheme: the font of the theme for the headings or
			// for the body replaces the font of the XF, as Excel prints
			// Calibri, the font of the body of the theme, for the cells in
			// Arial of poi/xls/56563b.xls
			if len(data) > 0 && (data[0] == 1 || data[0] == 2) {
				fonts := w.chartTheme().Minor
				if data[0] == 1 {
					fonts = w.chartTheme().Major
				}
				if fonts.Latin != "" {
					st.Font.Family = fonts.Latin
				}
			}
			continue
		}
		c, ok := w.fullColor(data)
		if !ok {
			continue
		}
		switch typ {
		case 0x04:
			fore, hasFore = c, true
		case 0x05:
			back, hasBack = c, true
		case 0x07, 0x08, 0x09, 0x0A:
			// the top, the bottom, the left and the right border; the
			// borders of a style are the top, the right, the bottom and
			// the left
			i := [...]int{0, 2, 3, 1}[typ-0x07]
			if st.Borders[i].Width > 0 {
				st.Borders[i].Color = c
			}
		case 0x0D:
			st.Font.Color = c
		}
	}
	switch {
	case fls == 0 || !hasFore && !hasBack:
	case fls == 1 || fls >= len(patternCover):
		if hasFore {
			st.Fill = fore
		}
	default:
		icv := le.Uint16(xf[18:])
		if !hasFore {
			fore = w.color(int(icv & 0x7F))
		}
		if !hasBack {
			back = color.NRGBA{255, 255, 255, 255}
			if b := int(icv >> 7 & 0x7F); b < 64 {
				back = w.color(b)
			}
		}
		st.Fill = sheet.Blend(fore, back, patternCover[fls])
	}
}

// patternCover is the share of the color in front of each pattern of a
// fill, by its number (MS-XLS 2.5.12). 0 is no fill, and 1 is solid.
var patternCover = [...]float64{
	2: 0.5, 3: 0.75, 4: 0.25, 5: 0.5, 6: 0.5, 7: 0.5, 8: 0.5, 9: 0.5,
	10: 0.75, 11: 0.25, 12: 0.25, 13: 0.25, 14: 0.25, 15: 0.25, 16: 0.25,
	17: 0.125, 18: 0.0625,
}

// fill returns the color of the fill of an XF with the pattern fls and the
// colors icv, the color in front in bits 0 to 6 and the color behind in
// bits 7 to 13. A solid fill is the color in front. Another pattern is the
// blend of its two colors (sheet.Blend). The system color 64 in front of a
// solid fill is no fill, and the system colors behind a pattern are white.
func (w *workbook) fill(fls int, icv uint16) color.NRGBA {
	fore, back := int(icv&0x7F), int(icv>>7&0x7F)
	switch {
	case fls == 0:
		return color.NRGBA{}
	case fls == 1 || fls >= len(patternCover):
		if fore == 64 {
			return color.NRGBA{}
		}
		return w.color(fore)
	}
	fg := w.color(fore)
	bg := color.NRGBA{255, 255, 255, 255}
	if back < 64 {
		bg = w.color(back)
	}
	return sheet.Blend(fg, bg, patternCover[fls])
}

// numberFormatOf returns the code of the number format of the XF xf.
func (w *workbook) numberFormatOf(xf int) string {
	if xf < 0 || xf >= len(w.xfs) || len(w.xfs[xf]) < 4 {
		return "General"
	}
	return w.numberFormat(int(le.Uint16(w.xfs[xf][2:])))
}

// book converts the workbook into the model of internal/sheet: each
// worksheet that is not hidden, in order. paper is the paper of the program
// for a sheet whose file gives none.
func (w *workbook) book(ctx context.Context, title string, cfg ivy.Config) (*sheet.Workbook, error) {
	lim, paper := cfg.Limits, cfg.Paper
	pics := odraw.NewPictures(w.store, nil, cfg)
	book := &sheet.Workbook{Title: title, FileName: sheet.ExcelFileName(cfg.Name), Excel: true}
	if len(w.xfs) > 0 {
		book.Styles = make([]sheet.Style, len(w.xfs))
		for i, xf := range w.xfs {
			book.Styles[i] = w.style(xf)
			if ext, ok := w.xfExts[i]; ok {
				w.styleExt(&book.Styles[i], xf, ext)
			}
		}
	} else if len(w.fonts) > 0 {
		book.Styles = []sheet.Style{{Font: w.fonts[0]}}
	}
	def := w.font(0)
	if _, ok := w.xfExts[0]; ok && len(book.Styles) > 0 {
		// the font of the theme of the style Normal
		def.Family = book.Styles[0].Font.Family
	}
	digit := sheet.DigitOf(def, 10)
	if !(def.Size > 0) {
		def.Size = 10
	}
	rows := sheet.NewExcelRows(fontdb.Of(cfg), def)
	rows.Refit, rows.Strict = true, true
	rows.Indents(book.Styles)
	cells := 0
	// records counts the records of each sheet that the workbook reads,
	// also when sheets name one substream: they stop at 4 × MaxObjects, as
	// the records of one sheet do (D125)
	records := 0
	book.Files = make(map[string][]byte)
	look := &chartLookup{ctx: ctx, lim: lim, w: w}
	for i, bs := range w.sheets {
		if (bs.kind != 0 && bs.kind != 2) || bs.hidden {
			continue
		}
		if records >= 4*lim.MaxObjects {
			break
		}
		raw, err := w.readSheet(ctx, bs, lim)
		if err != nil {
			return nil, err
		}
		records += raw.records
		if bs.kind == 2 {
			// a chart sheet of Excel is in landscape by default
			raw.page.Landscape = true
		}
		// The paper of the program replaces US Letter, the paper of a sheet
		// without the record SETUP, and the margins stay. The record can
		// give its own paper (D32).
		raw.page.SetPaper(paper)
		if bs.kind == 2 {
			sh := w.chartSheet(raw)
			if obj := w.chartObject(look, raw.chart, sh.Images[0].Width, sh.Images[0].Height, cfg); obj != nil {
				name := "chart" + strconv.Itoa(len(book.Objects)+1)
				if book.Objects == nil {
					book.Objects = make(map[string]layout.Object)
				}
				book.Objects[name] = obj
				sh.Images[0].Label, sh.Images[0].Object = "", name
			}
			book.Sheets = append(book.Sheets, sh)
			continue
		}
		// each sheet counts its cells and its rows, also when it reads the
		// substream of another sheet (D125)
		cells += len(raw.cells) + len(raw.rows)
		sh := w.toSheet(raw, rows, digit, book.Styles)
		if p := w.prints[i]; p != nil {
			sh.PrintAreas, sh.TitleRows, sh.TitleCols = p.areas, p.rows, p.cols
		}
		w.drawings(ctx, sh, raw, book, pics, look, cfg)
		book.Sheets = append(book.Sheets, sh)
		if cells > lim.MaxObjects {
			break
		}
	}
	return book, nil
}

// toSheet converts a worksheet into a sheet of internal/sheet. The widths
// of the columns and the heights of the rows are those that Excel prints:
// the widths in the digits of the default font, and the heights with the
// scale of the default font (sheet.ExcelRows).
//
// Excel fits each row without fUnsynced to its cells when it opens the
// file, unless Excel wrote the file and the record DEFAULTROWHEIGHT,
// without fUnsynced, gives a height that Excel keeps
// (sheet.ExcelRows.KeepsRows). Then Excel only makes a row higher for a
// text that needs more lines (sheet.ExcelRows.Grow). Excel keeps the rows
// of the sheet "Overview" of
// libreoffice/xls/pivottable-ext-source-fields.xls, of the sheet "Example
// 2" of poi/xls/rank.xls and the row 22 of the sheet "Jan" of
// libreoffice/xls/forum-mso-en4-258437.xls, whose default height is 17
// pixels and not the 20 of Calibri of 11 points, higher than their cells.
// It fits the rows of poi/xls/42726.xls, whose default height is 15.85
// points, and of the sheet "Pilot Loans" of poi/xls/42464-exp-ptg-ok.xls,
// whose default height is 20 pixels and not the 17 of Arial of 10 points.
// It also fits the rows of libreoffice/xls/formula-with-macros.xls, which
// LibreOffice wrote with the default height of Arial of 10 points.
func (w *workbook) toSheet(raw *rawSheet, rows *sheet.ExcelRows, digit sheet.Digit, bookStyles []sheet.Style) *sheet.Sheet {
	styles := len(bookStyles)
	sh := &sheet.Sheet{
		Name:             raw.name,
		DefaultRowHeight: raw.defHeight,
		Merges:           raw.merges,
		Page:             raw.page,
		Gridlines:        raw.gridlines,
		RightToLeft:      raw.rtl,
		Headings:         raw.headings,
		FixedRows:        true,
		RowScale:         rows.Scale(),
		Lines:            rows,
		RowDots:          true,
		Header:           sheet.ParseHeaderFooter(raw.header),
		Footer:           sheet.ParseHeaderFooter(raw.footer),
	}
	sh.Page.ScaleHeaderFooter = raw.scaleHeaderFooter()
	// the height of a row without a record ROW: the height of
	// DEFAULTROWHEIGHT with fUnsynced, the standard height that Excel
	// gives one without it, or the default height of the default font
	switch {
	case raw.defHeight > 0 && raw.defSet:
		sh.DefaultRowHeight = rows.Printed(raw.defHeight)
	case raw.defHeight > 0:
		sh.DefaultRowHeight = rows.Standard(raw.defHeight)
	default:
		sh.DefaultRowHeight = rows.Default()
	}
	if raw.stdWidth > 0 {
		sh.DefaultColWidth = digit.Column(raw.stdWidth)
	} else {
		sh.DefaultColWidth = digit.DefaultColumn(raw.defWidth)
	}
	styleOf := func(xf int) int {
		if xf < 0 || xf >= styles {
			return 0
		}
		return xf
	}
	// the columns, sorted and without overlaps
	slices.SortStableFunc(raw.cols, func(a, b colInfo) int { return a.first - b.first })
	next := 0
	for _, c := range raw.cols {
		if c.first < next {
			continue
		}
		sh.Cols = append(sh.Cols, sheet.Col{
			Min: c.first, Max: c.last,
			Width:  digit.Column(c.width),
			Hidden: c.hidden,
			Style:  styleOf(c.xf),
		})
		next = c.last + 1
	}
	// the rows with their cells, sorted, each column once
	byRow := make(map[int][]cell)
	for _, c := range raw.cells {
		byRow[c.row] = append(byRow[c.row], c)
	}
	indexes := make([]int, 0, len(byRow)+len(raw.rows))
	for r := range byRow {
		indexes = append(indexes, r)
	}
	for r := range raw.rows {
		if _, ok := byRow[r]; !ok {
			indexes = append(indexes, r)
		}
	}
	slices.Sort(indexes)
	sh.Rows = make([]sheet.Row, 0, len(indexes))
	for _, r := range indexes {
		info := raw.rows[r]
		row := sheet.Row{Index: r, Height: rows.Printed(info.height), Hidden: info.hidden, Fit: info.fit, ThickBottom: info.thick, Style: styleOf(info.xf)}
		if w.other && info.fit {
			// Excel fits again each row of a file of another program, of
			// any height: it prints the rows of 18 pixels of Arial of 10
			// points of libreoffice/xls/forum-en-29552.xls 17 pixels high
			row.Height = 0
		}
		cs := byRow[r]
		slices.SortStableFunc(cs, func(a, b cell) int { return a.col - b.col })
		for i, c := range cs {
			if i+1 < len(cs) && cs[i+1].col == c.col {
				// a later record of the same cell wins
				continue
			}
			row.Cells = append(row.Cells, w.toCell(c, styleOf(c.xf)))
		}
		sh.Rows = append(sh.Rows, row)
	}
	if raw.defHeight > 0 && !raw.defSet && !w.other && rows.KeepsRows(raw.defHeight) {
		rows.Grow(sh, bookStyles)
	} else {
		rows.Fit(sh, bookStyles)
	}
	w.setup(sh, raw)
	w.condFormats(sh, raw)
	if raw.truncated {
		sh.Note = "The workbook holds more cells than the limit of ivy. The sheet stops at the limit."
	}
	return sh
}

// chartSheet converts a chart sheet into a sheet whose page shows its
// chart, or a frame when the package cannot read the chart.
func (w *workbook) chartSheet(raw *rawSheet) *sheet.Sheet {
	sh := &sheet.Sheet{
		Name:   raw.name,
		Page:   raw.page,
		Header: sheet.ParseHeaderFooter(raw.header),
		Footer: sheet.ParseHeaderFooter(raw.footer),
	}
	sh.Page.ScaleHeaderFooter = raw.scaleHeaderFooter()
	w.setup(sh, raw)
	// The chart fills the page: one cell of the size of the page holds it.
	p := sh.Page
	pw, ph := p.Width, p.Height
	if p.Landscape {
		pw, ph = ph, pw
	}
	cw, rh := max(72, pw-p.Left-p.Right-1), max(72, ph-p.Top-p.Bottom-1)
	sh.DefaultColWidth, sh.DefaultRowHeight = cw, rh
	sh.Page.Scale, sh.Page.Fit = 1, false
	sh.Images = []sheet.Image{{Width: cw - 2, Height: rh - 2, Label: "Chart"}}
	return sh
}

// toCell converts a cell, with the text that its number format gives.
func (w *workbook) toCell(c cell, style int) sheet.Cell {
	out := sheet.Cell{Col: c.col, Style: style}
	code := w.numberFormatOf(c.xf)
	switch c.kind {
	case cellNumber:
		out.Kind, out.Value = sheet.KindNumber, c.num
		res := numfmt.Number(code, c.num, w.date1904)
		out.Text, out.AsText = res.Text, res.AsText
		out.Fill, out.FillAt, out.Pads = res.Fill, res.FillAt, res.Pads
		if res.Color > 0 && res.Color+7 < len(w.palette) {
			out.Color = w.palette[res.Color+7]
		}
	case cellBool:
		out.Kind = sheet.KindBool
		out.Text = "FALSE"
		if c.num != 0 {
			out.Text = "TRUE"
		}
	case cellError:
		out.Kind = sheet.KindError
		out.Text = c.text
	case cellText:
		out.Kind = sheet.KindText
		res := numfmt.Text(code, c.text)
		out.Text = res.Text
		if res.Text != c.text {
			out.Fill, out.FillAt, out.Pads = res.Fill, res.FillAt, res.Pads
		} else if len(c.runs) > 0 {
			out.Runs = w.runs(c.text, c.runs)
		}
		out.EmptyValue = out.Text == "" && len(out.Runs) == 0
	}
	return out
}

// runs splits the text of a rich string at its runs of fonts. The runs
// count the characters in UTF-16.
func (w *workbook) runs(text string, runs []fontRun) []sheet.Run {
	units := utf16.Encode([]rune(text))
	var out []sheet.Run
	pos := 0
	var font *sheet.Font
	for _, r := range runs {
		ich := min(max(r.ich, pos), len(units))
		if ich > pos {
			out = append(out, sheet.Run{Text: string(utf16.Decode(units[pos:ich])), Font: font})
		}
		f := w.font(r.ifnt)
		font, pos = &f, ich
	}
	if pos < len(units) {
		out = append(out, sheet.Run{Text: string(utf16.Decode(units[pos:])), Font: font})
	}
	return out
}

// setup reads the record SETUP into the page of sh (MS-XLS 2.4.257).
func (w *workbook) setup(sh *sheet.Sheet, raw *rawSheet) {
	slices.Sort(raw.rowBreaks)
	slices.Sort(raw.colBreaks)
	sh.RowBreaks = slices.Compact(raw.rowBreaks)
	sh.ColBreaks = slices.Compact(raw.colBreaks)
	b := raw.setup
	if len(b) < 12 {
		return
	}
	flags := le.Uint16(b[10:])
	// fLeftToRight: the pages go over, then down
	sh.Page.OverThenDown = flags&0x0001 != 0
	if flags&0x0004 != 0 {
		// fNoPls: the paper, the scale and the orientation are not set,
		// and the sheet keeps the paper of the program, or US Letter
		return
	}
	own := false
	if w, h, ok := sheet.PaperSize(int(le.Uint16(b))); ok {
		sh.Page.Width, sh.Page.Height, own = w, h, true
	}
	if scale := int(le.Uint16(b[2:])); scale >= 10 && scale <= 400 {
		sh.Page.Scale = float64(scale) / 100
	}
	switch {
	case flags&0x0040 == 0:
		// fPortrait
		sh.Page.Landscape = flags&0x0002 == 0
	case own:
		// fNoOrient: fPortrait is not valid, and the paper of the file is
		// in portrait
		sh.Page.Landscape = false
	}
	if raw.fit {
		sh.Page.Fit = true
		sh.Page.FitWidth = int(le.Uint16(b[6:]))
		sh.Page.FitHeight = int(le.Uint16(b[8:]))
	}
	if len(b) >= 32 {
		if v := f64(b[16:]) * 72; v >= 0 && v < 1000 {
			sh.Page.Header = v
		}
		if v := f64(b[24:]) * 72; v >= 0 && v < 1000 {
			sh.Page.Footer = v
		}
	}
}
