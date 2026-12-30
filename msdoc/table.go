package msdoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/xo/ivy/internal/ebook"
)

// This file reads the properties of the rows of the tables, the TAP of
// MS-DOC 2.9.297, from the modifiers of the mark of the end of a row, and
// writes the rows as HTML.

// The sprms of the tables that the package reads.
const (
	sprmTJc90             = 0x5400
	sprmTTableHeader      = 0x3404
	sprmTFCantSplit       = 0x3403
	sprmTFCantSplit90     = 0x3466
	sprmTJc               = 0x548A
	sprmTFBiDi            = 0x560B
	sprmTDxaLeft          = 0x9601
	sprmTDxaGapHalf       = 0x9602
	sprmTDyaRowHeight     = 0x9407
	sprmTTableBorders80   = 0xD605
	sprmTDefTableShd80    = 0xD609
	sprmTDefTableShd3rd   = 0xD60C
	sprmTDefTableShd      = 0xD612
	sprmTTableBorders     = 0xD613
	sprmTDefTableShd2nd   = 0xD616
	sprmTSetBrc80         = 0xD620
	sprmTVertMerge        = 0xD62B
	sprmTVertAlign        = 0xD62C
	sprmTSetBrc           = 0xD62F
	sprmTCellPadding      = 0xD632
	sprmTCellPaddingDflt  = 0xD634
	sprmTPc               = 0x360D
	sprmTFAutofit         = 0x3615
	sprmTDxaAbs           = 0x940E
	sprmTDyaAbs           = 0x940F
	sprmTDxaFromText      = 0x9410
	sprmTDyaFromText      = 0x9411
	sprmTDxaFromTextRight = 0x941E
	sprmTDyaFromTextBot   = 0x941F
	sprmTDefTableMaxCells = 63
)

// The values of the vertMerge of a TCGRF (MS-DOC 2.9.329): a cell that a
// cell above covers, and the first cell of the cells that merge.
const (
	vertMergeContinue = 1
	vertMergeRestart  = 3
)

// brc is a border: its width in points, its type, its color as 0xRRGGBB,
// and its distance from the text in points. A brc that is not set gives no
// border of its own.
type brc struct {
	width float64
	typ   byte
	color uint32
	space int
	set   bool
}

// none reports whether the border draws nothing.
func (b brc) none() bool {
	return b.typ == 0 || b.typ == 0xFF || b.width <= 0
}

// css returns the border as a value of CSS.
func (b brc) css() string {
	return b.cssOf(b.cssWidth())
}

// cssOf returns the border as a value of CSS, of the width in points.
func (b brc) cssOf(width float64) string {
	if b.none() {
		return "none"
	}
	style := "solid"
	switch b.typ {
	case 3, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21:
		style = "double"
	case 6:
		style = "dotted"
	case 7, 8, 9, 22, 23:
		style = "dashed"
	}
	return fmt.Sprintf("%spt %s #%06x", num(width), style, b.color)
}

// lines returns the value of -ivy-border-top-lines of the border, and its
// width in points, or "" and 0 for a border that is not thin-thick,
// thick-thin or thin-thick-thin (D99).
func (b brc) lines() (string, float64) {
	if b.none() {
		return "", 0
	}
	return ebook.WordBorderLines(brcStyles[b.typ], min(b.width, 6))
}

// brcStyles maps the types of borders of two widths of a Brc (MS-DOC
// 2.9.16) onto their names of RTF.
var brcStyles = map[byte]string{
	11: "tnthsg", 12: "thtnsg", 13: "tnthtnsg",
	14: "tnthmg", 15: "thtnmg", 16: "tnthtnmg",
	17: "tnthlg", 18: "thtnlg", 19: "tnthtnlg",
}

// paraWidth returns the width in points of the border of a paragraph: a
// double line has three times the width of its line, and a thin line
// keeps its width, which cssWidth makes larger for a cell. A border of
// two widths has the width of its lines.
func (b brc) paraWidth() float64 {
	if b.none() {
		return 0
	}
	if _, w := b.lines(); w > 0 {
		return w
	}
	width := b.width
	switch b.typ {
	case 3, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21:
		width *= 3
	}
	return min(width, 6)
}

// cssWidth returns the width in points of the border that css gives: a
// double line has three times the width of the line, and at least 1.5
// points, as a thick line has. A border of two widths has the width of its
// lines.
func (b brc) cssWidth() float64 {
	if b.none() {
		return 0
	}
	if _, w := b.lines(); w > 0 {
		return w
	}
	width := b.width
	switch b.typ {
	case 3, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21:
		width = max(width*3, 1.5)
	case 5:
		width = max(width, 1.5)
	}
	return min(width, 6)
}

// num returns v as a short decimal number.
func num(v float64) string {
	r := math.Round(v*100) / 100
	if r == 0 {
		// no negative zero
		r = 0
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// brc80 reads a Brc80 of 4 bytes (MS-DOC 2.9.17). Four bytes of 0xFF are
// the border brcNil, which is set and draws nothing, and four bytes of 0
// are not set.
func brc80(b []byte) brc {
	if len(b) < 4 {
		return brc{}
	}
	if b[0] == 0xFF && b[1] == 0xFF && b[2] == 0xFF && b[3] == 0xFF {
		return brc{set: true}
	}
	if b[0] == 0 && b[1] == 0 && b[2] == 0 && b[3] == 0 {
		return brc{}
	}
	out := brc{width: float64(b[0]) / 8, typ: b[1], space: int(b[3] & 0x1F), set: true}
	if int(b[2]) < len(icoColors) {
		out.color = icoColors[b[2]]
	}
	return out
}

// brc97 reads a Brc of 8 bytes (MS-DOC 2.9.16): a COLORREF, the width in
// eighths of a point and the type.
func brc97(b []byte) brc {
	if len(b) < 8 {
		return brc{}
	}
	if b[4] == 0xFF && b[5] == 0xFF {
		return brc{set: true}
	}
	out := brc{width: float64(b[4]) / 8, typ: b[5], space: int(b[6] & 0x1F), set: true}
	if b[3] == 0 {
		out.color = uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
	}
	return out
}

// shd is a shading: the color of a cell or of a paragraph, as 0xRRGGBB,
// valid when set.
type shd struct {
	color uint32
	set   bool
}

// The parts of the foreground of the patterns of shading, the Ipat of
// MS-DOC 2.9.121, in thousandths. A pattern that is not in the table, such
// as a hatch, takes half.
var ipatShares = map[uint16]int{
	1: 1000, 2: 50, 3: 100, 4: 200, 5: 250, 6: 300, 7: 400, 8: 500, 9: 600,
	10: 700, 11: 750, 12: 800, 13: 900, 35: 25, 36: 75, 37: 125, 38: 150,
	39: 175, 40: 225, 41: 275, 42: 325, 43: 350, 44: 375, 45: 425, 46: 450,
	47: 475, 48: 525, 49: 550, 50: 575, 51: 625, 52: 650, 53: 675, 54: 725,
	55: 775, 56: 825, 57: 850, 58: 875, 59: 925, 60: 950, 61: 975, 62: 970,
}

// mixShading returns the shading of the pattern ipat of the color fore
// over the color back. An automatic foreground is black, and an automatic
// background is no shading.
func mixShading(fore, back uint32, foreAuto, backAuto bool, ipat uint16) shd {
	if ipat == 0 {
		if backAuto {
			return shd{}
		}
		return shd{color: back, set: true}
	}
	if ipat == 0xFFFF {
		return shd{}
	}
	if foreAuto {
		fore = 0
	}
	if backAuto {
		back = 0xFFFFFF
	}
	share, ok := ipatShares[ipat]
	if !ok {
		share = 500
	}
	mix := func(shift uint) uint32 {
		f, b := int(fore>>shift&0xFF), int(back>>shift&0xFF)
		return uint32((f*share + b*(1000-share) + 500) / 1000)
	}
	return shd{color: mix(16)<<16 | mix(8)<<8 | mix(0), set: true}
}

// shd80 reads a SHD80 of 2 bytes (MS-DOC 2.9.249).
func shd80(v uint16) shd {
	fore, back, ipat := v&0x1F, v>>5&0x1F, v>>10
	ico := func(i uint16) uint32 {
		if int(i) < len(icoColors) {
			return icoColors[i]
		}
		return 0
	}
	return mixShading(ico(fore), ico(back), fore == 0, back == 0, ipat)
}

// shd97 reads a SHD of 10 bytes (MS-DOC 2.9.248): two COLORREFs and an
// Ipat.
func shd97(b []byte) shd {
	if len(b) < 10 {
		return shd{}
	}
	color := func(c []byte) (uint32, bool) {
		return uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2]), c[3] == 0xFF
	}
	fore, foreAuto := color(b)
	back, backAuto := color(b[4:])
	return mixShading(fore, back, foreAuto, backAuto, le.Uint16(b[8:]))
}

// tableCell holds the properties of a cell of a row.
type tableCell struct {
	// top, left, bottom and right are the borders of the cell.
	borders [4]brc
	// horzMerge is 1 for the first cell of cells that merge, and 2 or 3
	// for a cell that merges with the cell before it.
	horzMerge byte
	vertMerge byte
	// vertAlign is 0 for the top, 1 for the middle and 2 for the bottom.
	vertAlign byte
	// textFlow is the direction of the text: 1 and 5 for tbRl and 3 for
	// btLr (MS-DOC 2.9.328).
	textFlow byte
	shading  shd
	// padding is the padding of the cell at the top, the left, the bottom
	// and the right in twips, where hasPadding is set, over the padding
	// of the row.
	padding    [4]int
	hasPadding [4]bool
}

// tap holds the properties of a row of a table.
type tap struct {
	// centers are the edges of the cells, in twips from the left margin,
	// one more than the cells.
	centers []int
	cells   []tableCell
	// borders are the borders of the table: top, left, bottom, right,
	// inside horizontal and inside vertical.
	borders [6]brc
	// gapHalf is half the space between the text of two cells, in twips,
	// which is the padding at the left and the right of a cell, unless
	// padding sets it.
	gapHalf int
	// padding is the padding of the cells at the top, the left, the bottom
	// and the right in twips, where hasPadding is set.
	padding    [4]int
	hasPadding [4]bool
	// rowHeight is the height of the row in twips: at least that height,
	// or exactly when it is negative.
	rowHeight int
	// jc is the alignment of the row: 0 left, 1 center, 2 right.
	jc int
	// header is set for a row that repeats at the top of each page, and
	// cantSplit for a row that does not break across pages.
	header, cantSplit bool
	// bidi is set for a row whose cells run from right to left
	// (sprmTFBiDi).
	bidi bool
	// autofit is set for a row of a table whose columns fit their
	// content (sprmTFAutofit).
	autofit bool
	// pcHorz and pcVert are what the position of a table that floats is
	// from: the column, the margin or the page, and the margin, the page
	// or the paragraph, from the TPc of sprmTPc. dxaAbs and dyaAbs are its
	// position in twips, and floats is set for a table that floats.
	pcHorz, pcVert int
	dxaAbs, dyaAbs int
	floats         bool
	// fromText holds the distances of a table that floats from the text
	// around it, in twips, in the order top, right, bottom and left.
	fromText [4]int
}

// The positions of a table or a frame that floats that the package reads:
// the position codes, and the special values of the XAS and the YAS, of
// MS-DOC.
const (
	pcHorzPage      = 2
	pcVertPage      = 1
	pcVertParagraph = 2
	dxaAbsCenter    = -4
	dxaAbsRight     = -8
	dxaAbsInside    = -12
	dxaAbsOutside   = -16
	dyaAbsTop       = -4
	dyaAbsCenter    = -8
	dyaAbsBottom    = -12
	dyaAbsInside    = -16
	dyaAbsOutside   = -20
)

// cellRange returns the cells from first to lim of the row, within its
// cells.
func (t *tap) cellRange(first, lim byte) []tableCell {
	a, b := min(int(first), len(t.cells)), min(int(lim), len(t.cells))
	if a >= b {
		return nil
	}
	return t.cells[a:b]
}

// applyTap applies the table modifier s to t.
func applyTap(t *tap, s sprm) {
	b := s.operand
	switch s.op {
	case sprmTDefTable:
		// cb, the number of cells, the n+1 edges of the cells, and a TC80
		// of 20 bytes for each cell (MS-DOC 2.9.302)
		if len(b) < 3 {
			return
		}
		n := min(int(b[2]), sprmTDefTableMaxCells)
		if 3+2*(n+1) > len(b) {
			return
		}
		t.centers = make([]int, n+1)
		for i := range n + 1 {
			t.centers[i] = int(int16(le.Uint16(b[3+2*i:])))
		}
		t.cells = make([]tableCell, n)
		tcs := b[3+2*(n+1):]
		for i := range n {
			if len(tcs) < 20*(i+1) {
				break
			}
			tc := tcs[20*i:]
			grf := le.Uint16(tc)
			c := &t.cells[i]
			c.horzMerge = byte(grf & 3)
			c.vertMerge = byte(grf >> 5 & 3)
			c.textFlow = byte(grf >> 2 & 7)
			c.vertAlign = byte(grf >> 7 & 3)
			for k := range 4 {
				c.borders[k] = brc80(tc[4+4*k:])
			}
		}
	case sprmTTableBorders80:
		if len(b) < 25 {
			return
		}
		for k := range 6 {
			t.borders[k] = brc80(b[1+4*k:])
		}
	case sprmTTableBorders:
		if len(b) < 49 {
			return
		}
		for k := range 6 {
			t.borders[k] = brc97(b[1+8*k:])
		}
	case sprmTSetBrc80, sprmTSetBrc:
		// cb, the first cell, the cell after the last, the sides, the
		// border
		if len(b) < 5 {
			return
		}
		var br brc
		if s.op == sprmTSetBrc80 {
			br = brc80(b[4:])
		} else {
			br = brc97(b[4:])
		}
		for i := range t.cellRange(b[1], b[2]) {
			c := &t.cellRange(b[1], b[2])[i]
			for k := range 4 {
				if b[3]&(1<<k) != 0 {
					c.borders[k] = br
				}
			}
		}
	case sprmTDefTableShd80:
		for i := 0; 1+2*i+2 <= len(b) && i < len(t.cells); i++ {
			t.cells[i].shading = shd80(le.Uint16(b[1+2*i:]))
		}
	case sprmTDefTableShd, sprmTDefTableShd2nd, sprmTDefTableShd3rd:
		first := map[uint16]int{sprmTDefTableShd: 0, sprmTDefTableShd2nd: 22, sprmTDefTableShd3rd: 44}[s.op]
		for i := 0; 1+10*i+10 <= len(b) && first+i < len(t.cells); i++ {
			t.cells[first+i].shading = shd97(b[1+10*i:])
		}
	case sprmTVertMerge:
		if len(b) >= 3 && int(b[1]) < len(t.cells) {
			t.cells[b[1]].vertMerge = b[2]
		}
	case sprmTVertAlign:
		if len(b) >= 4 {
			for i := range t.cellRange(b[1], b[2]) {
				t.cellRange(b[1], b[2])[i].vertAlign = b[3]
			}
		}
	case sprmTCellPaddingDflt, sprmTCellPadding:
		// cb, the first cell, the cell after the last, the sides, the
		// unit, and the width. The padding of sprmTCellPaddingDflt is the
		// padding of the row, and the padding of sprmTCellPadding is the
		// padding of the cells of its range, which comes over it in any
		// order.
		if len(b) < 7 || b[4] != 3 {
			return
		}
		v := int(le.Uint16(b[5:]))
		for k := range 4 {
			if b[3]&(1<<k) == 0 {
				continue
			}
			if s.op == sprmTCellPaddingDflt {
				t.padding[k], t.hasPadding[k] = v, true
				continue
			}
			for i := range t.cellRange(b[1], b[2]) {
				c := &t.cellRange(b[1], b[2])[i]
				c.padding[k], c.hasPadding[k] = v, true
			}
		}
	case sprmTDxaGapHalf:
		t.gapHalf = int(s.value())
	case sprmTDyaRowHeight:
		t.rowHeight = int(s.value())
	case sprmTJc, sprmTJc90:
		t.jc = int(s.value())
	case sprmTTableHeader:
		t.header = s.byteValue() != 0
	case sprmTFBiDi:
		t.bidi = s.value() != 0
	case sprmTFAutofit:
		t.autofit = s.byteValue() != 0
	case sprmTFCantSplit, sprmTFCantSplit90:
		t.cantSplit = s.byteValue() != 0
	case sprmTPc:
		v := int(s.byteValue())
		t.pcVert, t.pcHorz, t.floats = v>>4&3, v>>6&3, true
	case sprmTDxaAbs:
		t.dxaAbs, t.floats = int(s.value()), true
	case sprmTDyaAbs:
		t.dyaAbs, t.floats = int(s.value()), true
	case sprmTDyaFromText, sprmTDxaFromTextRight, sprmTDyaFromTextBot, sprmTDxaFromText:
		k := map[uint16]int{sprmTDyaFromText: 0, sprmTDxaFromTextRight: 1, sprmTDyaFromTextBot: 2, sprmTDxaFromText: 3}[s.op]
		if v := int(s.value()); v >= 0 && v < 14400 {
			t.fromText[k] = v
		}
	}
}

// cellPadding returns the padding in twips of the cells of the row t at
// the side k, 1 for the left or 3 for the right: that of the row, or else
// half the space between the text of two cells.
func cellPadding(t *tap, k int) int {
	pad := t.gapHalf
	if t.hasPadding[k] {
		pad = t.padding[k]
	}
	return max(0, min(pad, 1440))
}

// floatBlock returns the style of a table or a frame that floats, of the
// width at x in a column of the width col, all in twips, with the
// alignment jc, top the distance from the top of its paragraph, and
// fromText its distances from the text around it at the top, the right,
// the bottom and the left, so that the text wraps around it. It returns nil
// for a block that does not leave half an inch of the column beside it, or
// that is at the center of the column, which stays a block.
func floatBlock(fromText [4]int, jc, x, width, col, top int) []string {
	side := "left"
	switch {
	case jc == 1:
		return nil
	case jc == 2:
		x, side = col-width, "right"
	case 2*x+width > col:
		side = "right"
	}
	// A block wider than the column has the text at its left when it
	// passes the right side of the column and leaves half an inch at its
	// left, as Word puts the text beside the table at the right of the
	// page of libreoffice/doc/tdf80635-page-right-rtl.doc. A block that
	// passes the left side stays a block (libreoffice/doc/legal-table.doc).
	wide := col-width < 720 && (x < 720 || x+width <= col)
	if max(x, col-x-width) < 720 || width <= 0 || wide {
		return nil
	}
	// a table can float into the margin of the page
	margin := [4]int{top, fromText[1], fromText[2], fromText[3]}
	if side == "right" {
		margin[1] = max(col-x-width, -14400)
	} else {
		margin[3] = max(x, -14400)
	}
	return []string{"float: " + side,
		"margin: " + pt(margin[0]) + " " + pt(margin[1]) + " " + pt(margin[2]) + " " + pt(margin[3])}
}

// paragraphTop returns the distance in twips of a table or a frame that
// floats from the top of its paragraph, from its position dyaAbs. A
// position above the paragraph, or of a special value, stays at the top.
func paragraphTop(dyaAbs int) int {
	if dyaAbs <= 0 || dyaAbs >= 14400 {
		return 0
	}
	return dyaAbs
}

// floatPosition returns the declaration of -ivy-float-position of a table
// or a frame at dyaAbs from the margin or from the page, as pcVert says
// (D60). top is the top margin of the page in twips, or 0 to measure from
// the margin box. The special values
// put it at the top, the center or the bottom of the margin or of the
// page. The package puts inside at the top and outside at the bottom,
// which is not measured.
func floatPosition(pcVert, dyaAbs, top int) string {
	area := "margin "
	if pcVert == pcVertPage {
		area = "page "
	}
	switch dyaAbs {
	case dyaAbsTop, dyaAbsInside:
		return "-ivy-float-position: " + area + "top"
	case dyaAbsCenter:
		return "-ivy-float-position: " + area + "center"
	case dyaAbsBottom, dyaAbsOutside:
		return "-ivy-float-position: " + area + "bottom"
	}
	if pcVert != pcVertPage && top > 0 {
		// Word measures a position from the top margin of the section,
		// also when a tall header moves the text below it, as the table
		// of libreoffice/doc/tdf96277.doc shows
		area, dyaAbs = "page ", dyaAbs+top
	}
	return "-ivy-float-position: " + area + pt(max(min(dyaAbs, 31680), -31680))
}

// marginTop returns the top margin of the page of the body in twips, from
// which Word measures a position from the margin, or 0 in a header or a
// footer, whose floats keep the margin box of the layout.
func (p *parser) marginTop() int {
	if p.headerTop > 0 {
		return 0
	}
	pg := p.page
	if pg.width == 0 {
		pg = letter
	}
	return abs(pg.top)
}

// pageFloat returns the style of a table or a frame that floats at its
// position dyaAbs from the margin or from the page, as pcVert says, on a
// page of the top margin top. The arguments up to col are those of
// floatBlock. The text wraps around the
// block, wrap, when floatBlock gives a float. Else the block floats at the
// left with a margin to the right side of the column, so that no line fits
// beside it (D60).
func pageFloat(fromText [4]int, jc, x, width, col, pcVert, dyaAbs, top int, wrap bool) []string {
	var style []string
	if wrap {
		style = floatBlock(fromText, jc, x, width, col, fromText[0])
	}
	if style == nil {
		switch jc {
		case 1:
			x = (col - width) / 2
		case 2:
			x = col - width
		}
		style = []string{"float: left", "margin: " + pt(fromText[0]) + " " + pt(min(max(col-x-width, 0), 14400)) + " " +
			pt(fromText[2]) + " " + pt(max(min(x, 14400), -14400))}
	}
	return append(style, floatPosition(pcVert, dyaAbs, top))
}

// The wrapping of the text around a frame that the package reads, the wr
// of MS-DOC, as for a shape: no text beside the frame, and the text as if
// the frame were not there.
const (
	wrTopBottom = 1
	wrNone      = 3
)

// sameFrame reports whether two paragraphs have the same properties of a
// frame, and so share their frame.
func sameFrame(a, b pap) bool {
	return a.pcHorz == b.pcHorz && a.pcVert == b.pcVert && a.dxaAbs == b.dxaAbs && a.dyaAbs == b.dyaAbs && a.yPlaced == b.yPlaced &&
		a.dxaWidth == b.dxaWidth && a.wr == b.wr && a.fromText == b.fromText
}

// writeFrame writes the paragraphs of a frame, inner, as a block of the
// frame properties pp, on the page of the section. Word places a frame at
// dxaAbs from the column, the margin or the page, and at dyaAbs from its
// paragraph, the margin or the page. A frame at a position from the margin
// or from the page floats there, see pageFloat. A frame of the width of
// its text then takes the width of the column. A frame at its paragraph
// of a width that leaves half an inch of the column beside it floats, so
// that the text wraps around it, unless its wr puts no text beside it. A
// frame that the text does not see is placed on the page, as a shape is.
// Another frame is a block. A frame of the width of its text takes the
// width of the column, and the alignment of its text puts the text at the
// center or at the right, see writeParagraph. A frame of the width of its
// text at the right of a paragraph floats there, of the width of its
// content, so that the text wraps around it, as in Word. A frame that
// sprmPDyaAbs does not place is at its paragraph.
func (p *parser) writeFrame(b *strings.Builder, pp pap, inner string) {
	if !pp.yPlaced {
		pp.pcVert, pp.dyaAbs = pcVertParagraph, 0
	}
	pg := p.page
	if pg.width == 0 {
		pg = letter
	}
	col := pg.width - pg.left - pg.right
	width := pp.dxaWidth
	jc, x := 0, 0
	switch pp.dxaAbs {
	case dxaAbsCenter:
		jc = 1
	case dxaAbsRight, dxaAbsOutside:
		jc = 2
	case dxaAbsInside:
	default:
		x = pp.dxaAbs
		if pp.pcHorz == pcHorzPage {
			x -= pg.left
		}
	}
	var style []string
	if width > 0 {
		style = append(style, "width: "+pt(width))
	}
	switch {
	case pp.wr == wrNone:
		if width > 0 && jc != 0 {
			x = (col - width) / 2 * jc
		} else if jc != 0 {
			x, style = 0, append(style, "width: "+pt(col))
		}
		style = append(style, "position: absolute", "left: "+pt(max(min(x, 14400), -14400)))
		switch y := pp.dyaAbs; {
		case pp.pcVert == pcVertParagraph:
			if y > 0 && y < 14400 {
				style = append(style, "margin-top: "+pt(y))
			}
		case y == dyaAbsTop:
			if pp.pcVert == pcVertPage {
				style = append(style, "top: "+pt(-pg.top))
			} else {
				style = append(style, "top: 0")
			}
		case y >= 0 && y < 31680:
			if pp.pcVert == pcVertPage {
				y -= pg.top
			}
			style = append(style, "top: "+pt(y))
		}
	case pp.pcVert != pcVertParagraph:
		fromText := [4]int{pp.fromText[0], pp.fromText[1], pp.fromText[0], pp.fromText[1]}
		if width <= 0 {
			jc, x, width = 0, 0, col
			style = append(style, "width: "+pt(col))
		}
		style = append(style, pageFloat(fromText, jc, x, width, col, pp.pcVert, pp.dyaAbs, p.marginTop(), pp.wr != wrTopBottom)...)
	default:
		top := paragraphTop(pp.dyaAbs)
		if width > 0 && pp.wr != wrTopBottom {
			fromText := [4]int{pp.fromText[0], pp.fromText[1], pp.fromText[0], pp.fromText[1]}
			if f := floatBlock(fromText, jc, x, width, col, top); f != nil {
				style = append(style, f...)
				break
			}
		}
		if width == 0 && jc == 2 && pp.wr != wrTopBottom {
			// a float of no width takes the width of its content
			style = append(style, "float: right", "margin: "+pt(top)+" 0pt "+pt(pp.fromText[0])+" "+pt(pp.fromText[1]))
			break
		}
		if top > 0 {
			// a block of the height of the position, as for a table
			b.WriteString(`<div style="height: ` + pt(top) + `"></div>`)
		}
		switch {
		case width > 0 && jc == 1:
			style = append(style, "margin-left: auto", "margin-right: auto")
		case width > 0 && jc == 2:
			style = append(style, "margin-left: auto", "margin-right: 0")
		case jc == 0 && x != 0 && abs(x) < 14400:
			style = append(style, "margin-left: "+pt(x))
		}
	}
	b.WriteString("<div")
	if len(style) > 0 {
		b.WriteString(` style="` + strings.Join(style, "; ") + `"`)
	}
	b.WriteString(">")
	b.WriteString(inner)
	b.WriteString("</div>\n")
}

// isTableSprm reports whether op is a modifier of a table that applyTap
// reads.
func isTableSprm(op uint16) bool {
	switch op {
	case sprmTDefTable, sprmTTableBorders80, sprmTTableBorders, sprmTSetBrc80, sprmTSetBrc,
		sprmTDefTableShd80, sprmTDefTableShd, sprmTDefTableShd2nd, sprmTDefTableShd3rd,
		sprmTVertMerge, sprmTVertAlign, sprmTCellPaddingDflt, sprmTCellPadding,
		sprmTDxaGapHalf, sprmTDyaRowHeight, sprmTJc, sprmTJc90, sprmTTableHeader,
		sprmTFCantSplit, sprmTFCantSplit90, sprmTFBiDi,
		sprmTPc, sprmTDxaAbs, sprmTDyaAbs, sprmTDxaFromText, sprmTDyaFromText, sprmTDyaFromTextBot,
		sprmTDxaFromTextRight:
		return true
	}
	return false
}

// tableRow is a row of a table that the conversion holds until the end of
// the table: the HTML of its cells and its properties.
type tableRow struct {
	cells []string
	tap   *tap
	// keepNext is set for a row that stays on the page of the next row:
	// each of its paragraphs keeps with the next one, as in Word.
	keepNext bool
}

// writeTable writes the rows of a table. The edges of the cells of all the
// rows make the columns of the table, so that each cell covers the columns
// between its edges, as in Word, where each row has cells of its own. A
// cell that the cells above cover becomes part of the cell where they
// start. A table that floats is at its position from the column, the
// margin or the page, and from the top of its paragraph, the margin or the
// page, on the page pg. A table at a position from the margin or from the
// page floats there, see pageFloat, below the top margin marginTop in
// twips. At its paragraph, the text wraps
// around a table that leaves half an inch of the column beside it, which
// floats to the side of the column where it is. A wider table is a block.
func writeTable(b *strings.Builder, rows []tableRow, pg page, marginTop int) {
	if len(rows) == 0 {
		return
	}
	for i := range rows {
		if rows[i].tap == nil {
			rows[i].tap = &tap{}
		}
		rows[i] = mergeRow(rows[i])
	}
	edges := tableEdges(rows)
	first := rows[0].tap
	var style []string
	if len(edges) > 1 {
		width := edges[len(edges)-1] - edges[0]
		style = append(style, "table-layout: fixed", "width: "+pt(width))
		jc, x := first.jc, edges[0]
		if first.floats {
			if pg.width == 0 {
				pg = letter
			}
			switch first.dxaAbs {
			case dxaAbsCenter:
				jc = 1
				if first.pcHorz == pcHorzPage {
					// at the center of the page
					jc, x = 0, (pg.width-width)/2-pg.left
				}
			case dxaAbsRight, dxaAbsOutside:
				// Word puts the end of the text of the last cell at the
				// right side, and the edge of the table the padding of
				// the cell to the right of it, as the table of
				// libreoffice/doc/tdf80635-page-right-rtl.doc is at the
				// right of the page in Word
				jc, x = 0, pg.width-pg.left-pg.right-width+cellPadding(first, 3)
				if first.pcHorz == pcHorzPage {
					x = pg.width - pg.left - width + cellPadding(first, 3)
				}
			case dxaAbsInside:
			default:
				// Word puts the text of the first cell at dxaAbs, and the
				// left edge of the table at the padding of the cell to the
				// left of that, whatever the first edge of the cells is.
				// Word lays out so the test files float-t-*.doc, whose
				// first edge is 0.
				x = first.dxaAbs - cellPadding(first, 1)
				if first.pcHorz == pcHorzPage {
					x -= pg.left
				}
			}
			top := paragraphTop(first.dyaAbs)
			col := pg.width - pg.left - pg.right
			if first.pcVert != pcVertParagraph {
				// The table keeps on its page the rows that fit below
				// its anchor (D102).
				style = append(style, pageFloat(first.fromText, jc, x, width, col, first.pcVert, first.dyaAbs, marginTop, true)...)
				style = append(style, "-ivy-float-break: anchor")
				jc, x = 0, 0
			} else if f := floatBlock(first.fromText, jc, x, width, col, top); f != nil {
				style = append(style, f...)
				jc, x = 0, 0
			} else if top > 0 {
				// a block of the height of the position, which does not
				// collapse with the spacing after the paragraph above
				b.WriteString(`<div style="height: ` + pt(top) + `"></div>`)
			}
		}
		switch jc {
		case 1:
			style = append(style, "margin-left: auto", "margin-right: auto")
		case 2:
			style = append(style, "margin-left: auto", "margin-right: 0")
		default:
			if x != 0 && abs(x) < 14400 {
				style = append(style, "margin-left: "+pt(x))
			}
		}
	}
	if first.bidi {
		// the cells of the table run from right to left, and keep their
		// own direction (libreoffice/doc/tdf80635-page-right-rtl.doc)
		style = append(style, "direction: rtl")
		b.WriteString(`<table class="rtl"`)
	} else {
		b.WriteString("<table")
	}
	if len(style) > 0 {
		b.WriteString(` style="` + strings.Join(style, "; ") + `"`)
	}
	b.WriteString(">\n")
	if len(edges) > 1 {
		b.WriteString("<colgroup>")
		for k := 1; k < len(edges); k++ {
			b.WriteString(`<col style="width: ` + pt(edges[k]-edges[k-1]) + `"/>`)
		}
		b.WriteString("</colgroup>\n")
	}
	// column returns the column of the grid at the edge x
	column := func(x int) int {
		k := sort.SearchInts(edges, x)
		if k > 0 && (k == len(edges) || x-edges[k-1] < edges[k]-x) {
			k--
		}
		return k
	}
	// the header rows at the start of the table repeat at the top of each
	// page
	head := 0
	for head < len(rows) && rows[head].tap.header {
		head++
	}
	if head == len(rows) {
		head = 0
	}
	for r, row := range rows {
		t := row.tap
		switch {
		case head > 0 && r == 0:
			b.WriteString("<thead>")
		case head > 0 && r == head:
			b.WriteString("</thead><tbody>")
		}
		b.WriteString("<tr")
		var rowStyle []string
		above, below := rowBorders(rows, r)
		exact := exactHeight(t, above, below)
		switch h := abs(t.rowHeight); {
		case t.rowHeight > 0 && h < 31680:
			// Word holds a row of a least height between its borders, and
			// gives the part of a split row on the next page the whole
			// height of the row too.
			rowStyle = append(rowStyle, "height: "+num(float64(h)/20+above+below)+"pt", "-ivy-row-split: height")
		case exact > 0:
			rowStyle = append(rowStyle, "height: "+num(exact)+"pt")
		}
		if t.cantSplit {
			rowStyle = append(rowStyle, "break-inside: avoid")
		}
		if row.keepNext && r+1 < len(rows) {
			rowStyle = append(rowStyle, "break-after: avoid")
		}
		if len(rowStyle) > 0 {
			b.WriteString(` style="` + strings.Join(rowStyle, "; ") + `"`)
		}
		b.WriteString(">")
		at := 0
		if len(t.centers) > 0 && len(edges) > 1 {
			if c := column(t.centers[0]); c > 0 {
				b.WriteString(`<td colspan="` + strconv.Itoa(c) + `" style="border: none"></td>`)
				at = c
			}
		}
		for i, html := range row.cells {
			var c tableCell
			if i < len(t.cells) {
				c = t.cells[i]
			}
			span := 1
			if i+1 < len(t.centers) && len(edges) > 1 {
				end := column(t.centers[i+1])
				span = max(end-at, 1)
			}
			at += span
			if c.vertMerge == vertMergeContinue && r > 0 {
				continue
			}
			rowSpan := 1
			if c.vertMerge == vertMergeRestart {
				// the cells of the header rows merge among themselves
				limit := len(rows)
				if r < head {
					limit = head
				}
				for k := r + 1; k < limit; k++ {
					next := rows[k].tap
					j := mergedCell(t, next, i, column)
					if j < 0 || j >= len(next.cells) || j >= len(rows[k].cells) || next.cells[j].vertMerge != vertMergeContinue {
						break
					}
					rowSpan++
				}
			}
			b.WriteString("<td")
			if span > 1 {
				b.WriteString(` colspan="` + strconv.Itoa(span) + `"`)
			}
			if rowSpan > 1 {
				b.WriteString(` rowspan="` + strconv.Itoa(rowSpan) + `"`)
			}
			b.WriteString(` style="` + cellStyle(t, c, i, r == 0, r+rowSpan >= len(rows)) + `">`)
			if exact > 0 && rowSpan == 1 {
				// a row of an exact height does not grow with the text of
				// its cells, such as the empty paragraph after the text of
				// a cell. The text that does not fit shows, and is not cut,
				// so that the shapes that the cell anchors show. The block
				// keeps the space before its first paragraph inside, so
				// that the space does not make the row taller. It fills the
				// row inside the padding and the borders of the cell. In a
				// cell that puts its text at the middle or at the bottom,
				// the block is only as tall as its text, at most the row, so
				// that the cell can move the text down, as Word puts the
				// title at the bottom of its row on page 1 of
				// poi/doc/cap-stanford-edu-profiles-viewbiosketch-facultyid-4009-name-.doc.
				h := exact - paddingOf(t, c, 0) - paddingOf(t, c, 2) - above - below
				size := "height: "
				if c.vertAlign == 1 || c.vertAlign == 2 {
					size = "max-height: "
				}
				b.WriteString(`<div style="display: flow-root; ` + size + num(max(h, 0.05)) + `pt">` + html + "</div>")
			} else {
				b.WriteString(html)
			}
			b.WriteString("</td>")
		}
		b.WriteString("</tr>\n")
	}
	if head > 0 {
		b.WriteString("</tbody>")
	}
	b.WriteString("</table>\n")
}

// mergeRow returns the row r with each cell that merges with the cell
// before it, as its horzMerge says, joined to that cell: the joined cell
// ends at the right edge of the last cell, with its right border, and
// holds the content of the first cell. Word 6 merges the cells of a row
// so, as in poi/doc/bug49933.doc, and Word 97 keeps it.
func mergeRow(r tableRow) tableRow {
	t := r.tap
	merges := false
	for i, c := range t.cells {
		merges = merges || i > 0 && c.horzMerge >= 2
	}
	if !merges || len(t.centers) != len(t.cells)+1 {
		return r
	}
	nt := *t
	nt.centers, nt.cells = []int{t.centers[0]}, nil
	var cells []string
	for i, c := range t.cells {
		if n := len(nt.cells); n > 0 && c.horzMerge >= 2 {
			nt.centers[n] = t.centers[i+1]
			nt.cells[n-1].borders[3] = c.borders[3]
			continue
		}
		nt.cells, nt.centers = append(nt.cells, c), append(nt.centers, t.centers[i+1])
		if i < len(r.cells) {
			cells = append(cells, r.cells[i])
		}
	}
	r.tap, r.cells = &nt, cells
	return r
}

// mergedCell returns the index of the cell of the row next that continues
// the cell i of the row t: the cell whose left edge is at the column of the
// grid of the left edge of the cell i. The rows of a table can have other
// numbers of cells, so the index of a merged cell can change from row to
// row. It returns i for a row without edges, and -1 when no cell of next
// starts at that column.
func mergedCell(t, next *tap, i int, column func(int) int) int {
	if i >= len(t.centers) || len(next.centers) == 0 {
		return i
	}
	col := column(t.centers[i])
	for j, x := range next.centers {
		if column(x) == col {
			return j
		}
	}
	return -1
}

// tableEdges returns the edges of the cells of the rows, in order, with
// the edges closer than 2 points as one.
func tableEdges(rows []tableRow) []int {
	var all []int
	for _, row := range rows {
		for _, x := range row.tap.centers {
			if abs(x) < 31680 {
				all = append(all, x)
			}
		}
	}
	sort.Ints(all)
	var edges []int
	for _, x := range all {
		if len(edges) == 0 || x-edges[len(edges)-1] >= 40 {
			edges = append(edges, x)
		}
		if len(edges) > 4*sprmTDefTableMaxCells {
			break
		}
	}
	return edges
}

// cellStyle returns the style of the cell c, the cell i of the row t. top
// and bottom are set for a cell of the first and of the last row of the
// table.
func cellStyle(t *tap, c tableCell, i int, top, bottom bool) string {
	var style []string
	borders := cellBorders(t, c, i, top, bottom)
	for k, br := range borders {
		side := [...]string{"top", "left", "bottom", "right"}[k]
		style = append(style, "border-"+side+": "+br.css())
		if lines, _ := br.lines(); lines != "" {
			style = append(style, "-ivy-border-"+side+"-lines: "+lines)
		}
	}
	var padPt [4]float64
	for k := range 4 {
		padPt[k] = paddingOf(t, c, k)
		if k == 1 || k == 3 {
			// Word draws a border on the line between two cells, and
			// keeps the whole cell for the padding and the text. The
			// layout takes half of a collapsed border from the cell, so
			// the padding gives it back
			padPt[k] = max(padPt[k]-borders[k].cssWidth()/2, 0)
		}
	}
	style = append(style, "padding: "+num(padPt[0])+"pt "+num(padPt[3])+"pt "+num(padPt[2])+"pt "+num(padPt[1])+"pt")
	switch c.textFlow {
	case 1, 5:
		style = append(style, "-ivy-text-turn: right")
	case 3:
		style = append(style, "-ivy-text-turn: left")
	}
	switch c.vertAlign {
	case 1:
		style = append(style, "vertical-align: middle")
	case 2:
		style = append(style, "vertical-align: bottom")
	}
	if !t.autofit {
		// the columns of a table that does not fit its content do not
		// grow for a word longer than the cell, so Word breaks the word,
		// as "Route" and "observation" of the table of the toxicology of
		// poi/doc/53379.doc. The paragraphs of the cell inherit it
		style = append(style, "overflow-wrap: break-word")
	}
	if c.shading.set {
		style = append(style, fmt.Sprintf("background-color: #%06x", c.shading.color))
		if dark(c.shading.color) {
			// Word draws the text of the automatic color white on a dark
			// shading. A run of the automatic color gives no color, so it
			// takes the color of the cell
			style = append(style, "color: #ffffff")
		}
	}
	return strings.Join(style, "; ")
}

// dark reports whether Word draws the text of the automatic color white on
// the color 0xRRGGBB: when its luma is below 40 percent.
func dark(rgb uint32) bool {
	r, g, b := rgb>>16&0xFF, rgb>>8&0xFF, rgb&0xFF
	return 299*r+587*g+114*b < 102*1000
}

// cellBorders returns the borders of the cell c, the cell i of the row t,
// at the top, the left, the bottom and the right: the border of the cell,
// else the border of the table at that side. top and bottom are set for a
// cell of the first and of the last row of the table.
func cellBorders(t *tap, c tableCell, i int, top, bottom bool) [4]brc {
	sides := [4]brc{
		pick(top, t.borders[0], t.borders[4]),
		pick(i == 0, t.borders[1], t.borders[5]),
		pick(bottom, t.borders[2], t.borders[4]),
		pick(i+1 >= len(t.cells), t.borders[3], t.borders[5]),
	}
	for k := range sides {
		if c.borders[k].set {
			sides[k] = c.borders[k]
		}
	}
	return sides
}

// rowBorders returns half of the widest border above the row r of a table
// and half of the widest border below it, in points. The layout collapses
// the borders of the cells, and puts half of each border between two rows
// in each row. A row of a least height in Word holds that height between
// its borders. A row of an exact height holds the border above it, as on
// page 2 of libreoffice/doc/landscape-letter-form.doc, see exactHeight.
func rowBorders(rows []tableRow, r int) (above, below float64) {
	// edge returns the widest border at the top, side 0, or at the bottom,
	// side 2, of the cells of row k that start or end in that row
	edge := func(k, side int) float64 {
		if k < 0 || k >= len(rows) {
			return 0
		}
		t := rows[k].tap
		w := 0.0
		for i := range rows[k].cells {
			var c tableCell
			if i < len(t.cells) {
				c = t.cells[i]
			}
			switch {
			case side == 0 && c.vertMerge == vertMergeContinue && k > 0:
				continue
			case side == 2 && k+1 < len(rows) && i < len(rows[k+1].tap.cells) && rows[k+1].tap.cells[i].vertMerge == vertMergeContinue:
				continue
			}
			w = max(w, cellBorders(t, c, i, k == 0, k+1 == len(rows))[side].cssWidth())
		}
		return w
	}
	top := max(edge(r, 0), edge(r-1, 2))
	bottom := max(edge(r, 2), edge(r+1, 0))
	return top / 2, bottom / 2
}

// paddingOf returns the padding of the cell c of the row t at the side
// k, top, left, bottom or right, in points. Every cell of a row takes the
// largest top padding and the largest bottom padding of the row, as Word
// puts the text of every cell between them: on page 1 of
// libreoffice/doc/tdf91632-layout-in-cell-d.doc, only the left cell has a
// top padding, and the text of the right cell starts at the same height.
// In Word 2024 on the Windows VM, the text of a cell aligned to the bottom
// ends above the bottom padding of the cell beside it.
func paddingOf(t *tap, c tableCell, k int) float64 {
	if k != 0 && k != 2 {
		return sidePadding(t, c, k)
	}
	pad := sidePadding(t, c, k)
	for _, o := range t.cells {
		pad = max(pad, sidePadding(t, o, k))
	}
	return pad
}

// sidePadding returns the padding of the cell c of the row t at the side
// k, in points, from the cell or else from the row.
func sidePadding(t *tap, c tableCell, k int) float64 {
	pad := [4]int{0, t.gapHalf, 0, t.gapHalf}[k]
	switch {
	case c.hasPadding[k]:
		pad = c.padding[k]
	case t.hasPadding[k]:
		pad = t.padding[k]
	}
	return float64(max(0, min(pad, 1440))) / 20
}

// exactHeight returns the height in the layout of the row t in points,
// when the row has an exact height, or 0. above and below are the halves
// of the borders above and below the row, see rowBorders. Word holds the
// top border and the top padding of the cells in the exact height, and
// adds the bottom padding of the cells below it. The border below the row
// belongs to the next row, and the border below the last row is added
// below it. Tables with exact rows in Word 2024 on the Windows VM show it:
// 6 rows of 36 points with a bottom padding of 14.4 points are 50.4 points
// apart, and with a top padding, a top border or a border between the rows
// they are 36 points apart. The layout puts half of each border between
// two rows in each row, so the row takes half of the border below it and
// gives back half of the border above it.
func exactHeight(t *tap, above, below float64) float64 {
	if t.rowHeight >= 0 || t.rowHeight <= -31680 {
		return 0
	}
	bottom := 0.0
	for _, c := range t.cells {
		bottom = max(bottom, paddingOf(t, c, 2))
	}
	if len(t.cells) == 0 {
		bottom = paddingOf(t, tableCell{}, 2)
	}
	return max(float64(-t.rowHeight)/20+bottom+below-above, 0.05)
}

// pick returns a if ok, else b.
func pick[T any](ok bool, a, b T) T {
	if ok {
		return a
	}
	return b
}
