package sheet

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/xo/okage/svg"
	"github.com/xo/okage/typesetting/font/opentype"

	"github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// ExcelRows gives the heights of the rows that Excel prints, for the
// default font of a workbook. Excel keeps the height of a row in quarters
// of a pixel of the screen, and prints a row of h pixels as
// trunc(h × P / S + 1/8) dots of 600 dots per inch (Sheet.RowDots). A
// picture across the rows takes h × P / S dots for each row, without the
// rounding. S is the default height of a row on the screen, in pixels,
// and P is the default height of a row on the printer, in dots, both for
// the default font. P is tmHeight + tmExternalLeading + 8 of the font at
// round(size × 600 / 72) pixels per em, as GDI gives them.
//
// Excel 2024 prints the default height of Calibri of 11 points, 20 pixels,
// as 121 dots, 14.52 points, so a row of 15 points prints at 0.968 of its
// height. With Century Gothic of 9 points, S is 19 and P is 99, and the
// scale is 0.834.
//
// Excel also fits a row to its cells, unless a person sets its height. The
// height of a line of text on the screen is S of its font, so a row of
// two lines of the default font prints as 2 × P dots.
type ExcelRows struct {
	// Refit makes Fit fit again a row whose height in the file is not a
	// whole number of pixels, as Excel does when it opens a file of
	// Office Open XML.
	Refit bool
	// Strict makes Fit grow a row whose cells have fonts of measuredRows
	// to its estimate, when the estimate is a little higher than the
	// height in the file. The estimate of such a row has no error of the
	// fonts: Excel 2024 fits the rows 8 and 11 of the sheet "Read Me" of
	// poi/xls/d-star.xls, of 58 pixels in the file, to 3 lines of
	// Calibri of 11 points, 60 pixels. A row stays higher than its
	// estimate, as the rows of 3 lines of Arial of 9 points of
	// poi/xls/42464-exp-ptg-ok.xls do where ivy wraps 2 lines.
	Strict bool

	// print and screen are P and S of the default font.
	print, screen int
	def           Font
	// digit is the digit of the default font, which converts the width of
	// a column to the pixels of the screen
	digit Digit
	db    *svg.FontDatabase
	cache map[rowFont]rowMetrics
	// faces holds the vertical metrics of the faces, and whether db has
	// them
	faces map[rowFont]faceEntry
	// shapes holds the faces that measure the width of a text
	shapes map[svg.FontKey]*font.Face
	// subs holds the family of office of each font that has a substitute
	subs map[officeFont]string
	// found holds whether db has a face of each family, in lower case
	found map[string]bool
}

// officeFont is a family, in lower case, and a charset of Windows, or -1.
type officeFont struct {
	family  string
	charset int
}

// faceEntry is an entry of ExcelRows.faces.
type faceEntry struct {
	m  fontMetrics
	ok bool
}

// rowFont is a font of the cache of ExcelRows: its family in lower case,
// its size, and its style.
type rowFont struct {
	family       string
	size         float64
	bold, italic bool
}

// rowMetrics are P and S of a font.
type rowMetrics struct {
	print, screen int
}

// measuredRows holds P and S of the default fonts of the files
// xlsx/testdata/row-heights-*.xlsx, which Excel 2024 printed to PDF on
// Windows on 2026-11-19. The formula of ExcelRows gives P exactly for 10
// of these fonts from the fonts of Windows. It gives 2 dots more for
// Century Gothic and 2 dots less for MS PGothic. The fonts that stand in
// for the fonts of Windows, such as Liberation Mono for Courier New, give
// P up to 6 dots away. S has no formula that fits all the fonts.
//
// The exports of Excel of the review give P of three more fonts, from the
// rows of S pixels: Courier of 9.5 points in poi/xls/59830.xls, MS Sans
// Serif of 10 points in poi/xls/28772.xls and SimSun of 12 points, the
// default font of Excel in Chinese, in poi/xls/19599-2.xls. Windows draws
// MS Sans Serif with Microsoft Sans Serif. They also give S of Arial of 8
// points: Excel fits a row of one line of it to 15 pixels, as
// poi/xls/57925.xls prints, and the formula gives 14. P of Arial of 8
// points is the P of the formula.
//
// Excel 2024 fits a row of Calibri of 14 points to 25 pixels, as the rows
// of libreoffice/xlsx/tdf148820.xlsx show, and a row of Verdana of 11
// points to 19 pixels, as the rows of libreoffice/xlsx/tdf130959.xlsx
// show. The formula gives 24 and 20. P of these fonts is the P of the
// formula.
//
// The probes c90-cal10.xlsx, c90-arial9.xlsx and c90-malgun11.xlsx of round
// 17 of the review, which Excel 2024 printed to PDF on 2026-12-17, give S
// of Calibri of 10 points, 17 pixels, and of Arial of 9 points, 16 pixels,
// where the formula gives 18 and 15, and P and S of Malgun Gothic of 11
// points, 139 dots and 22 pixels, where the formula gives 131 and 21.
//
// Excel prints a row of the default height of Aptos Narrow of 11 points,
// the default font of the theme of Office 2023, 127 dots high, as the
// exports of repo/xlsx/chart-treemap.xlsx and
// libreoffice/xlsx/named-sheet-views.xlsx show. The files that Excel saves
// with it give a default height of 15 points, 20 pixels.
//
// Excel 2024 fits the rows 2 and 3 of
// libreoffice/xlsx/cell-anchored-hidden-shapes.xlsx, of Palatino Linotype
// of 20 points, to 37 pixels, where the formula gives 38: the heights of
// usWinAscent and usWinDescent of the face are more than those of hhea. P
// is that of the formula.
//
// Excel 2024 prints the rows of 12.5 points of
// poi/xls/landscape-a4-drawing.xls, whose default font is Dotum of 11
// points and whose default height is 19 pixels, 106 dots high: P of 121
// dots fits them.
//
// The probe c112-fonts.xlsx of round 21 of the review, which Excel 2024
// fitted on 2026-12-23, gives S of Century Gothic of 10 points, 18 pixels,
// as the rows 1 and 2 of the sheet Data of poi/xls/ex45978.xls show. P is
// the height of the face that GDI gives at 83 pixels for each em, 99 dots,
// and 9 dots, as for Century Gothic of 9 and 11 points.
//
// The same probe gives S of bold Century Gothic, which is lower than S of
// the regular face: 18, 17 and 19 pixels at 9, 10 and 11 points. P of the
// bold face is tmHeight + tmExternalLeading + 8 that GDI gives at 75, 83
// and 92 pixels for each em on Windows. A font that the map holds only
// without bold takes the measures of the regular face when it is bold.
//
// The probe of round 23 of the review, which Excel 2024 opened, fitted and
// printed on 2026-12-24, gives P and S of MS Gothic of 11 points, 109 dots
// and 18 pixels: Excel draws the cells of Arial Unicode MS of the charset
// 128 of poi/xlsx/54524.xlsx with MS Gothic (D104), keeps their rows at
// 13.5 points when it opens the file and when it fits them, and prints
// them 109 dots high. The formula gives 15 pixels.
var measuredRows = map[rowFont]rowMetrics{
	{family: "dotum", size: 11}:                {121, 19},
	{family: "돋움", size: 11}:                   {121, 19},
	{family: "palatino linotype", size: 20}:    {233, 37},
	{family: "aptos narrow", size: 11}:         {127, 20},
	{family: "arial", size: 8}:                 {85, 15},
	{family: "arial", size: 9}:                 {93, 16},
	{family: "calibri", size: 10}:              {109, 17},
	{family: "malgun gothic", size: 11}:        {139, 22},
	{family: "맑은 고딕", size: 11}:                {139, 22},
	{family: "courier", size: 9.5}:             {98, 17},
	{family: "ms sans serif", size: 10}:        {103, 17},
	{family: "microsoft sans serif", size: 10}: {103, 17},
	{family: "simsun", size: 12}:               {122, 19},
	{family: "宋体", size: 12}:                   {122, 19},
	{family: "arial", size: 10}:                {103, 17},
	{family: "arial", size: 12}:                {123, 20},
	{family: "calibri", size: 8}:               {90, 15},
	{family: "calibri", size: 11}:              {121, 20},
	{family: "calibri", size: 14}:              {150, 25},
	{family: "calibri", size: 16}:              {171, 28},
	{family: "century gothic", size: 9}:        {99, 19},
	{family: "century gothic", size: 10}:       {108, 18},
	{family: "century gothic", size: 11}:       {119, 22},
	{family: "courier new", size: 10}:          {96, 18},
	{family: "courier new", size: 12}:          {115, 21},
	{family: "ms pgothic", size: 11}:           {102, 18},
	{family: "ｍｓ ｐゴシック", size: 11}:             {102, 18},
	{family: "ms gothic", size: 11}:            {109, 18},
	{family: "ｍｓ ゴシック", size: 11}:              {109, 18},
	{family: "times new roman", size: 12}:      {126, 21},
	{family: "verdana", size: 10}:              {108, 17},
	{family: "verdana", size: 11}:              {119, 19},

	// the bold faces
	{family: "century gothic", size: 9, bold: true}:  {98, 18},
	{family: "century gothic", size: 10, bold: true}: {108, 17},
	{family: "century gothic", size: 11, bold: true}: {117, 19},
}

// A row that Excel fits keeps the height of its file when that height is
// at most fitSlack pixels or fitSlackRatio of the height away from the
// height that Fit estimates. The fonts of the program can be higher or
// lower than the fonts of Windows: Times New Roman of 20 points takes 34
// or 35 pixels in Excel, and the estimate is 33 pixels.
const (
	fitSlack      = 2
	fitSlackRatio = 0.1
)

// maxRowPixels is the height of the highest row of Excel on the screen, in
// pixels: 409 points.
const maxRowPixels = 545

// NewExcelRows returns the heights of the rows of a workbook whose default
// font is def. A size of 0 is 11 points. It measures a font that measuredRows
// does not hold with the face of db that the layout draws it with, or
// estimates it when db is nil.
func NewExcelRows(db *svg.FontDatabase, def Font) *ExcelRows {
	if !(def.Size > 0) || def.Size > 409 {
		def.Size = 11
	}
	e := &ExcelRows{def: def, db: db, digit: DigitOf(def, 11), cache: make(map[rowFont]rowMetrics)}
	m := e.metrics(def)
	e.print, e.screen = m.print, m.screen
	return e
}

// IndentStep returns the width of a step of the indent that Excel prints,
// in points: three spaces of the default font at 600 dots per inch, with
// the space rounded to a dot. The font of a cell does not change it. Excel
// 2024 prints the steps of a probe of round 23 of the review 57 dots apart
// in Arial of 8 points, 69 in Arial of 10 points, 63 in Calibri of 11
// points, 90 in Calibri of 16 points, 75 in Times New Roman of 12 points,
// 87 in Verdana of 10 points and 150 in Courier New of 10 points, also for
// the cells in Arial of 20 points. It returns IndentStep when db has no
// face for the default font.
func (e *ExcelRows) IndentStep() float64 {
	w, ok := e.textWidth(e.def, " ", e.def.Size)
	if !ok || !(w > 0) {
		return IndentStep
	}
	return 3 * math.Round(w*printDPI/72) * 72 / printDPI
}

// Indents converts the indents of styles from IndentStep to the step of
// the default font (IndentStep).
func (e *ExcelRows) Indents(styles []Style) {
	step := e.IndentStep()
	if step == IndentStep {
		return
	}
	for i := range styles {
		if styles[i].Indent > 0 {
			styles[i].Indent = styles[i].Indent / IndentStep * step
		}
	}
}

// Printed returns the height that Excel prints for a row of ht points on
// the screen, in points, before Sheet.RowDots rounds it to a dot.
func (e *ExcelRows) Printed(ht float64) float64 {
	if !(ht > 0) {
		return 0
	}
	return e.printed(min(ht, 409) * screenDPI / 72)
}

// printed returns the height that Excel prints for a row of px pixels on
// the screen, in points.
func (e *ExcelRows) printed(px float64) float64 {
	return px * float64(e.print) / float64(e.screen) * 72 / printDPI
}

// Default returns the height that Excel prints for a row of the default
// height, in points: P.
func (e *ExcelRows) Default() float64 {
	return float64(e.print) * 72 / printDPI
}

// IsDefault reports whether a row of ht points on the screen has the
// default height of the default font, S.
func (e *ExcelRows) IsDefault(ht float64) bool {
	return math.Abs(ht-float64(e.screen)*72/screenDPI) < 0.01
}

// Standard returns the height that Excel prints for a row without a record
// of a sheet whose default height is ht points on the screen, in points:
// the height of ht when it is a whole number of pixels, and else the
// default height of the default font. Excel 2024 gives the sheets of 13,
// 13.2, 14.1, 14.5 and 15.85 points of the corpus the standard height of
// their font, such as the rows 2, 3, 5 and 21 of poi/xls/test-excel-5.xls,
// and keeps the default height of 11.25, 12, 13.5, 14.25 and 15 points.
func (e *ExcelRows) Standard(ht float64) float64 {
	px := ht * screenDPI / 72
	if !(ht > 0) || math.Abs(px-math.Round(px)) >= 0.01 {
		return e.Default()
	}
	return e.Printed(ht)
}

// KeepsRows reports whether Excel keeps the heights of the rows of a sheet
// whose default height is ht points on the screen, when Excel wrote the
// file: ht is a whole number of pixels and not more than S. Excel fits
// again the rows of a sheet of another default height. Excel 2024 fits
// again the rows of the sheets of 13, 13.2, 14.1, 14.5 and 15.85 points
// of the corpus, of poi/xls/25695.xls, whose default height is 29 pixels,
// and of the sheet "Pilot Loans" of poi/xls/42464-exp-ptg-ok.xls. It keeps
// those of 186 other sheets.
func (e *ExcelRows) KeepsRows(ht float64) bool {
	px := ht * screenDPI / 72
	return math.Abs(px-math.Round(px)) < 0.01 && px <= float64(e.screen)+0.01
}

// Scale returns the ratio of the height that Excel prints to the height on
// the screen, for the lines of text in a row (Sheet.RowScale).
func (e *ExcelRows) Scale() float64 {
	return float64(e.print) * screenDPI / (float64(e.screen) * printDPI)
}

// Line returns the height that Excel prints for a line of a text that wraps
// in the font f, in points: S of the font, at the scale of the rows. A size
// of 0 is the size of the default font. Excel prints a line of Calibri of
// 11 points 14.52 points high, 1.32 times the size of the font.
func (e *ExcelRows) Line(f Font) float64 {
	if !(f.Size > 0) {
		f.Size = e.def.Size
	}
	if f.Family == "" {
		f.Family = e.def.Family
	}
	f.Size = min(f.Size, 409)
	return e.printed(float64(e.metrics(f).screen))
}

// Fit sets the height of each row of sh whose Fit is set to the height of
// its cells, as Excel fits it when it opens the file: the highest cell, in
// lines of the screen height of its font. An empty cell takes one line. A
// row is not lower than one line of the font of its style, or of the
// styles of the columns when it has none (colsLine). A row without cells
// keeps its height, and so does a row whose height is close to the
// estimate (fitSlack) and, with Refit, a whole number of pixels. Fit leaves out a merged cell of more than one row, and takes
// one line of a merged cell of one row. styles are the styles of the
// workbook.
func (e *ExcelRows) Fit(sh *Sheet, styles []Style) {
	e.fit(sh, styles, false)
}

// Grow is Fit for a sheet whose rows Excel keeps at the heights of the
// file: it only makes a row higher, for a text that needs more lines than
// the row holds. Excel prints the header of poi/xls/landscape-a4-japanese.xls
// and the title of the sheet "MYRCT" of
// poi/xls/angelo-edu-content-files-19555-nsse-2011-multiyear-benchmark.xls
// higher than the file says, and keeps the higher rows of Calibri of 8
// points of libreoffice/xls/pivottable-ext-source-fields.xls.
func (e *ExcelRows) Grow(sh *Sheet, styles []Style) {
	e.fit(sh, styles, true)
}

// fit is Fit, or Grow when grow is set.
func (e *ExcelRows) fit(sh *Sheet, styles []Style, grow bool) {
	// merged holds the first cell of each merged cell, which holds its
	// text, and whether the merged cell spans more than one row
	var merged map[[2]int]bool
	for _, m := range sh.Merges {
		if merged == nil {
			merged = make(map[[2]int]bool)
		}
		merged[[2]int{m.Row0, m.Col0}] = m.Row1 > m.Row0
	}
	// colLine is the result of colsLine, or -1 before the first call
	colLine := -1.0
	for i := range sh.Rows {
		r := &sh.Rows[i]
		if !r.Fit {
			continue
		}
		r.Fit = false
		if r.Hidden {
			continue
		}
		px := 0.0
		// exact is set while the fonts of the cells are fonts of
		// measuredRows, and the fonts of the cells that wrap have the
		// advances of gdiWidths. known is set while the font database
		// has the fonts of the cells
		exact, known := true, true
		for k := range r.Cells {
			c := &r.Cells[k]
			tall, isMerged := merged[[2]int{r.Index, c.Col}]
			if tall || grow && c.Text == "" && len(c.Runs) == 0 {
				// an empty cell does not make a row grow: Excel prints
				// the row 7 of 12 points of the sheet "MYRCT" of
				// poi/xls/angelo-edu-content-files-19555-nsse-2011-multiyear-benchmark.xls,
				// whose empty cells are of Times New Roman of 11
				// points, 12 points high
				continue
			}
			st := &DefaultStyle
			if c.Style >= 0 && c.Style < len(styles) {
				st = &styles[c.Style]
			}
			if isMerged && wraps(st) {
				// Excel does not wrap the text of a merged cell to fit
				// a row
				one := *st
				one.Wrap, one.HAlign = false, ""
				st = &one
			}
			px = max(px, e.cellPixels(sh, c, st))
			exact = exact && e.measured(st.Font) && len(c.Runs) == 0 && (!wraps(st) || e.hinted(st.Font))
			known = known && e.known(st.Font)
			for _, run := range c.Runs {
				known = known && (run.Font == nil || run.Font.Family == "" || e.known(*run.Font))
			}
		}
		if px == 0 {
			// a row without cells keeps its height
			continue
		}
		if !grow && !(r.Height > 0) {
			// the cells that the row does not hold take the style of the
			// row, or the styles of their columns, and a row without a
			// height in the file is never lower than one line of their
			// fonts. Excel 2024 opens and fits rows of Aptos Narrow of 9
			// points, empty or not, merged or not, 15 points high, as the
			// rows 6, 8 and 9 of poi/xlsx/61605.xlsx. The sheet "Banded
			// rows" of poi/xlsx/conditional-formatting-samples.xlsx gives
			// each column a style of a small font, and its rows are
			// lower. A row with a height in the file does not take the
			// fonts of its columns: Excel prints the row 3 of the second
			// sheet of poi/xls/19599-2.xls 19 pixels high, as the file
			// says, and a line of the fonts of its columns is higher.
			if r.Style > 0 && r.Style < len(styles) {
				px = max(px, e.fontLine(styles[r.Style].Font))
			} else {
				if colLine < 0 {
					colLine = e.colsLine(sh, styles)
				}
				px = max(px, colLine)
			}
		}
		// a height of the file close to the estimate is the height that
		// Excel fitted with the fonts of Windows when it saved the file.
		// Excel gives a row a whole number of pixels, and fits again a
		// row of another height in a file of Office Open XML (Refit): it
		// prints the rows of 13.2 and 13.8 points of
		// libreoffice/xlsx/tdf130959.xlsx 17 and 19 pixels high.
		// With Strict, the estimate of a row of measured fonts wins when
		// it is higher.
		// A row of a font that the font database lacks keeps a height of
		// the file that is not the default height of the sheet: the
		// estimate of a face that stands in for the font is not the
		// height that Excel fitted. Excel prints the rows of 19 pixels
		// of 仿宋_GB2312 of 12 points of the second sheet of
		// poi/xls/19599-2.xls, whose default height is 21 pixels, 19
		// pixels high, where a face of CJK that stands in for it gives
		// 26. It fits the rows of the default height of
		// poi/xls/25695.xls to their Thai text.
		if r.Height > 0 {
			file := r.Height / e.printed(1)
			whole := !e.Refit || math.Abs(file-math.Round(file)) < 0.02
			if !known && whole && math.Abs(r.Height-sh.DefaultRowHeight) > 0.01 {
				continue
			}
			slack := whole && math.Abs(file-px) <= max(fitSlack, px*fitSlackRatio) && (!e.Strict || !exact || px <= file)
			if slack || grow && px < file {
				continue
			}
		}
		r.Height = e.printed(min(px, maxRowPixels))
	}
}

// colsLine returns the height on the screen, in pixels, of the highest
// line of the fonts of the cells that a row of sh does not hold: the
// fonts of the styles of the columns, and the default font when a column
// has no style.
func (e *ExcelRows) colsLine(sh *Sheet, styles []Style) float64 {
	line, styled := 0.0, 0
	for _, c := range sh.Cols {
		if c.Style <= 0 || c.Style >= len(styles) || c.Max < c.Min {
			continue
		}
		styled += c.Max - c.Min + 1
		line = max(line, e.fontLine(styles[c.Style].Font))
	}
	if styled < MaxCols {
		line = max(line, e.fontLine(e.def))
	}
	return line
}

// fontLine returns the height of one line of the font f on the screen, in
// pixels. A size of 0 is the size of the default font, and an empty
// family the family of the default font.
func (e *ExcelRows) fontLine(f Font) float64 {
	if !(f.Size > 0) {
		f.Size = e.def.Size
	}
	if f.Family == "" {
		f.Family = e.def.Family
	}
	f.Size = min(f.Size, 409)
	return float64(e.metrics(f).screen)
}

// cellPixels returns the height of the text of a cell on the screen, in
// pixels.
func (e *ExcelRows) cellPixels(sh *Sheet, c *Cell, st *Style) float64 {
	f := st.Font
	if !(f.Size > 0) {
		f.Size = e.def.Size
	}
	text := c.Text
	if len(c.Runs) > 0 {
		var b strings.Builder
		for _, r := range c.Runs {
			b.WriteString(r.Text)
			if r.Font != nil && r.Font.Size > f.Size {
				f.Family, f.Size = r.Font.Family, r.Font.Size
				if f.Family == "" {
					f.Family = st.Font.Family
				}
			}
		}
		text = b.String()
	}
	f.Size = min(f.Size, 409)
	line := float64(e.metrics(f).screen)
	switch {
	case st.Rotation == 255:
		// the letters stand one under the other
		return line * float64(min(utf8.RuneCountInString(text), maxRowPixels))
	case st.Rotation != 0:
		// Excel fits the row to the turned line: its advances rounded to
		// pixels, and rotatedPadding, by the sine, and the line by the
		// cosine, rounded up. The rows of "Rot ABC" and an angle of
		// Calibri of 11 points, from 1 to 89 and from -1 to -89 degrees,
		// of the probe c126-rot.xlsx of round 23 of the review fit so to
		// a pixel.
		sin, cos := math.Sincos(float64(st.Rotation) * math.Pi / 180)
		ppem := math.Round(f.Size * screenDPI / 72)
		w := pixelWidthFunc(f.Family, f.Bold)(longestLine(text), ppem) + rotatedPadding
		return math.Ceil(math.Abs(sin)*w + math.Abs(cos)*line - 1e-6)
	case wraps(st):
		// Excel wraps the text on the screen: the column in pixels, less
		// the padding and the indent, and the advances of the font
		// rounded to pixels at the size in whole pixels
		width := sh.colWidth(c.Col)/e.digit.Print*e.digit.Pixels - wrapPadding - st.Indent*screenDPI/72
		ppem := math.Round(f.Size * screenDPI / 72)
		return line * float64(wrappedLines(text, ppem, width, pixelWidthFunc(f.Family, f.Bold)))
	}
	return line
}

// rotatedPadding is the length in pixels that Excel adds to a turned line
// of text when it fits its row (cellPixels).
const rotatedPadding = 4.5

// wrapPadding is the width of a column of Excel on the screen that the
// text of a cell that wraps does not take, in pixels. With it, the rows of
// poi/xls/42464-exp-ptg-ok.xls take as many lines as in Excel.
const wrapPadding = 4

// pixelWidthFunc returns the function that measures a text in the font
// family family on the screen, in pixels at ppem pixels per em: the
// advances of widthFunc, each rounded to a pixel, as GDI gives them. A kana
// or a punctuation of East Asia in MS PGothic takes its advance of
// pgothicWidth, rounded up to a pixel: Windows draws MS PGothic of 15
// pixels with the bitmaps of the font. With it, the 60 rows of
// poi/xls/landscape-a4-japanese.xls take as many lines as in Excel. With
// the advances rounded to the nearest pixel, the header of the sheet takes
// one line, and Excel gives it two. Calibri and Arial of the sizes of
// gdiWidths take the advances of GDI, bold or not.
func pixelWidthFunc(family string, bold bool) func(string, float64) float64 {
	widths := &calibriWidths
	gdi := ""
	switch {
	case isArial(family):
		widths = &arialWidths
	case strings.EqualFold(strings.TrimSpace(family), "calibri"):
		gdi = "calibri"
	}
	f, ok := fontdb.LookupEastAsian(family)
	pgothic := ok && f.Family == "MS PGothic"
	return func(s string, ppem float64) float64 {
		var hinted *[0x180 - 0x20]uint8
		if gdi != "" {
			hinted = gdiWidths[gdiFont{family: gdi, ppem: int(ppem), bold: bold}]
		}
		px := 0.0
		for _, r := range s {
			if em := pgothicWidth(r); pgothic && em > 0 {
				px += math.Ceil(em*ppem - 1e-9)
				continue
			}
			units := runeUnits(widths, r)
			if hinted != nil && r >= 0x20 && r < 0x180 && units > 0 {
				px += float64(hinted[r-0x20])
				continue
			}
			px += math.Round(float64(units) * ppem / 2048)
		}
		return px
	}
}

// pgothicWidth returns the advance of a kana or of a punctuation of East
// Asia in MS PGothic, in ems, or 0 for another character, whose advance
// MS PGothic shares with the other fonts (runeUnits). A kana that
// pgothicWidths does not hold takes 0.872 em, the average of the kana that
// it holds.
func pgothicWidth(r rune) float64 {
	if w, ok := pgothicWidths[r]; ok {
		return float64(w) / 1000
	}
	if r >= 0x3041 && r <= 0x30FA || r >= 0x30FC && r <= 0x30FF {
		// hiragana and katakana, without the middle dot
		return 0.872
	}
	return 0
}

// pgothicWidths are the advances of the kana and of the punctuation of East
// Asia of MS PGothic that are not 1 em, in units of 1/1000 em: the widths
// of the font that Excel puts in the PDF files that it exports, in the 6
// files of MS PGothic of the review, such as
// poi/xls/landscape-a4-japanese.xls and
// repo/xlsx/row-heights-ms-pgothic-11.xlsx.
var pgothicWidths = map[rune]uint16{
	0x3000: 664, 0x3001: 664, 0x3002: 664, 0x300C: 500, 0x300D: 500, 0x3042: 941,
	0x3044: 945, 0x3046: 707, 0x304B: 1000, 0x304C: 1000, 0x304D: 844, 0x304F: 590,
	0x3051: 945, 0x3053: 797, 0x3054: 895, 0x3055: 766, 0x3057: 766, 0x3058: 766,
	0x3059: 961, 0x305A: 980, 0x305F: 922, 0x3064: 953, 0x3066: 902, 0x3067: 902,
	0x3068: 766, 0x306A: 902, 0x306B: 941, 0x306E: 1000, 0x306F: 1000, 0x3078: 1000,
	0x307F: 1000, 0x3082: 805, 0x3088: 863, 0x3089: 805, 0x308B: 863, 0x3092: 855,
	0x30A2: 898, 0x30A4: 824, 0x30A6: 941, 0x30A9: 809, 0x30AF: 805, 0x30B0: 941,
	0x30B2: 961, 0x30B3: 797, 0x30B5: 1000, 0x30B6: 1000, 0x30B7: 898, 0x30B8: 898,
	0x30B9: 902, 0x30BA: 965, 0x30BB: 914, 0x30BD: 805, 0x30BF: 766, 0x30C0: 922,
	0x30C3: 734, 0x30C4: 863, 0x30C6: 887, 0x30C7: 961, 0x30C8: 648, 0x30C9: 707,
	0x30CA: 941, 0x30D0: 1000, 0x30D3: 863, 0x30D5: 805, 0x30D6: 883, 0x30D7: 883,
	0x30DA: 945, 0x30DC: 953, 0x30DF: 668, 0x30E0: 977, 0x30E1: 719, 0x30E5: 813,
	0x30E7: 629, 0x30E9: 809, 0x30EA: 746, 0x30EB: 1000, 0x30EC: 852, 0x30ED: 863,
	0x30F3: 863, 0x30FC: 961, 0xFF08: 500, 0xFF09: 500, 0xFF11: 684, 0xFF12: 684,
	0xFF1A: 500,
}

// longestLine returns the longest line of the text s.
func longestLine(s string) string {
	best := ""
	for l := range strings.SplitSeq(s, "\n") {
		if len(l) > len(best) {
			best = l
		}
	}
	return best
}

// wrappedLines returns the number of lines of the text s that wraps at the
// spaces in a width of width, with the widths of measure at the size size.
// A word that is wider than the width breaks between its characters. The
// spaces at the end of a line hang past the width, so a space never starts
// a line: the text "State  leave blank " of poi/xlsx/51626.xlsx takes 2
// lines in Excel.
func wrappedLines(s string, size, width float64, measure func(string, float64) float64) int {
	n := 0
	space := measure(" ", size)
	for para := range strings.SplitSeq(s, "\n") {
		n++
		if width <= 0 {
			continue
		}
		x := 0.0
		for i, word := range strings.Split(para, " ") {
			w := measure(word, size)
			if i > 0 && word == "" {
				x += space
				continue
			}
			if i > 0 {
				if x+space+w <= width {
					x += space + w
					continue
				}
				n++
			}
			if w > width {
				// a word wider than the line breaks into lines of whole
				// characters
				n += int(min(math.Floor(w/width), maxRowPixels))
				w = math.Mod(w, width)
			}
			x = w
		}
		if n >= maxRowPixels {
			break
		}
	}
	return min(n, maxRowPixels)
}

// measured reports whether measuredRows holds P and S of the font f, as
// cellPixels measures it. A size of 0 is the size of the default font.
func (e *ExcelRows) measured(f Font) bool {
	f = e.office(f)
	if !(f.Size > 0) {
		f.Size = e.def.Size
	}
	_, ok := measuredRows[rowFont{family: strings.ToLower(strings.TrimSpace(f.Family)), size: f.Size}]
	return ok
}

// known reports whether the font database has a face of the font f, or of
// the font that Office draws for it, or measuredRows holds the font. It
// reports true when the rows have no font database. A font without a
// family is the default font.
func (e *ExcelRows) known(f Font) bool {
	if e.db == nil {
		return true
	}
	if strings.TrimSpace(f.Family) == "" {
		f.Family = e.def.Family
	}
	if e.measured(f) {
		return true
	}
	family := strings.ToLower(strings.TrimSpace(e.office(f).Family))
	ok, seen := e.found[family]
	if !seen {
		_, ok = fontdb.Find(e.db, family, 400, false)
		if e.found == nil {
			e.found = make(map[string]bool)
		}
		e.found[family] = ok
	}
	return ok
}

// hinted reports whether gdiWidths holds the advances of the font f on the
// screen. A size of 0 is the size of the default font.
func (e *ExcelRows) hinted(f Font) bool {
	if !(f.Size > 0) {
		f.Size = e.def.Size
	}
	if !strings.EqualFold(strings.TrimSpace(f.Family), "calibri") {
		return false
	}
	_, ok := gdiWidths[gdiFont{family: "calibri", ppem: int(math.Round(f.Size * screenDPI / 72)), bold: f.Bold}]
	return ok
}

// metrics returns P and S of the font f: the measures of measuredRows, or
// else P of the face of the font and S of P.
func (e *ExcelRows) metrics(f Font) rowMetrics {
	f = e.office(f)
	key := rowFont{family: strings.ToLower(strings.TrimSpace(f.Family)), size: f.Size}
	if m, ok := measuredRows[rowFont{family: key.family, size: key.size, bold: f.Bold}]; ok {
		return m
	}
	if m, ok := measuredRows[key]; ok {
		return m
	}
	key.bold, key.italic = f.Bold, f.Italic
	if m, ok := e.cache[key]; ok {
		return m
	}
	ppem := math.Round(f.Size * printDPI / 72)
	p, ok := printHeight(e.db, f, ppem)
	if !ok {
		// a line of 1.22 times the size of the font, as Excel lays out
		// Calibri
		p = int(math.Round(ppem*1.22)) + 8
	}
	// S is about P at the resolution of the screen, rounded up: exact for
	// Arial, Calibri and Times New Roman of the sizes of measuredRows
	m := rowMetrics{print: max(p, 1), screen: max(1, int(math.Ceil(float64(p)*screenDPI/printDPI-1e-9)))}
	e.cache[key] = m
	return m
}

// office returns the font f, with the family of the font that Office
// draws for it when the font database has no face of its family and
// neither has Windows, such as MS Gothic for Arial Unicode MS of the
// charset 128 (D104). The layout draws the text of the cell with that
// font, and Excel measures the row with it.
func (e *ExcelRows) office(f Font) Font {
	if e == nil || e.db == nil {
		return f
	}
	charset := -1
	if f.HasCharset {
		charset = int(f.Charset)
	}
	sub, ok := font.OfficeCharsetSubstitute(f.Family, charset)
	if !ok {
		return f
	}
	key := officeFont{strings.ToLower(strings.TrimSpace(f.Family)), charset}
	family, ok := e.subs[key]
	if !ok {
		family = f.Family
		if _, found := fontdb.Find(e.db, f.Family, 400, false); !found {
			family = sub
		}
		if e.subs == nil {
			e.subs = make(map[officeFont]string)
		}
		e.subs[key] = family
	}
	f.Family = family
	return f
}

// measuredLeads are the dots of leading that Excel gives a font past the
// leading of its face, under its text. Excel prints a row of Malgun Gothic
// of 11 points 139 dots high, 8 dots more than its face gives, and its text
// 8 dots higher in the row, as c90-malgun11.xlsx of the review shows.
var measuredLeads = map[rowFont]float64{
	{family: "malgun gothic", size: 11}: 8,
	{family: "맑은 고딕", size: 11}:         8,
}

// measuredLead returns the dots of measuredLeads of the font f of size
// points at ppem pixels per em.
func measuredLead(f Font, size, ppem float64) float64 {
	lead, ok := measuredLeads[rowFont{family: strings.ToLower(strings.TrimSpace(f.Family)), size: size}]
	if !ok {
		return 0
	}
	return math.Round(lead * ppem / math.Round(size*printDPI/72))
}

// printHeight returns tmHeight + tmExternalLeading + 8 of the face of db
// that draws the font f, at ppem pixels per em, as GDI gives them. tmHeight
// comes from the table VDMX, or from usWinAscent and usWinDescent of OS/2.
// tmExternalLeading is the line gap of hhea, less the part of the height
// of OS/2 that is more than the height of hhea.
func printHeight(db *svg.FontDatabase, f Font, ppem float64) (int, bool) {
	m, ok := faceMetrics(db, f)
	if !ok {
		return 0, false
	}
	s := ppem / m.upm
	height := int(math.Round(m.winAscent*s) + math.Round(m.winDescent*s))
	if h, ok := vdmxHeight(m.vdmx, int(ppem)); ok {
		height = h
	}
	return height + m.leading(ppem) + 8, true
}

// fontMetrics are the vertical metrics of a face, in the units of its em:
// usWinAscent and usWinDescent of OS/2, the ascent, the descent and the
// line gap of hhea, and its table VDMX.
type fontMetrics struct {
	upm                   float64
	winAscent, winDescent float64
	ascent, descent, gap  float64
	vdmx                  []byte
}

// leading returns tmExternalLeading of the face at ppem pixels per em: the
// line gap of hhea, less the part of the height of OS/2 that is more than
// the height of hhea.
func (m fontMetrics) leading(ppem float64) int {
	return int(math.Round(max(0, m.gap-((m.winAscent+m.winDescent)-(m.ascent-m.descent))) * ppem / m.upm))
}

// findFace returns the face of db that draws the font f.
func findFace(db *svg.FontDatabase, f Font) (svg.FontKey, bool) {
	if db == nil {
		return 0, false
	}
	weight := uint16(400)
	if f.Bold {
		weight = 700
	}
	if id, ok := fontdb.Find(db, f.Family, weight, f.Italic); ok {
		return id, true
	}
	kind := svg.FontFamilySansSerif
	switch f.Generic {
	case "serif":
		kind = svg.FontFamilySerif
	case "monospace":
		kind = svg.FontFamilyMonospace
	}
	return db.Query(svg.FontQuery{
		Families: []svg.FontFamily{{Kind: kind}},
		Weight:   weight,
		Stretch:  svg.DefaultFontStretch(),
	})
}

// faceMetrics returns the vertical metrics of the face of db that draws
// the font f.
func faceMetrics(db *svg.FontDatabase, f Font) (fontMetrics, bool) {
	id, ok := findFace(db, f)
	if !ok {
		return fontMetrics{}, false
	}
	fd, ok := db.Load(id)
	data, index := fd.Data, fd.Index
	if !ok {
		return fontMetrics{}, false
	}
	loaders, err := opentype.NewLoaders(opentype.NewSlicedResource(data))
	if err != nil || int(index) >= len(loaders) {
		return fontMetrics{}, false
	}
	ld := loaders[index]
	head, err1 := ld.RawTable(opentype.MustNewTag("head"))
	os2, err2 := ld.RawTable(opentype.MustNewTag("OS/2"))
	hhea, err3 := ld.RawTable(opentype.MustNewTag("hhea"))
	if err1 != nil || err2 != nil || err3 != nil || len(head) < 20 || len(os2) < 78 || len(hhea) < 10 {
		return fontMetrics{}, false
	}
	m := fontMetrics{
		upm:        float64(binary.BigEndian.Uint16(head[18:])),
		winAscent:  float64(binary.BigEndian.Uint16(os2[74:])),
		winDescent: float64(binary.BigEndian.Uint16(os2[76:])),
		ascent:     float64(int16(binary.BigEndian.Uint16(hhea[4:]))),
		descent:    float64(int16(binary.BigEndian.Uint16(hhea[6:]))),
		gap:        float64(int16(binary.BigEndian.Uint16(hhea[8:]))),
	}
	if m.upm < 16 || m.upm > 16384 {
		return fontMetrics{}, false
	}
	if vdmx, err := ld.RawTable(opentype.MustNewTag("VDMX")); err == nil {
		m.vdmx = vdmx
	}
	return m, true
}

// textWidth returns the width of the text s in the font f at size
// points, with the advances of the face of the font database, and false
// when the database has no face for f.
func (e *ExcelRows) textWidth(f Font, s string, size float64) (float64, bool) {
	if e == nil {
		return 0, false
	}
	f = e.office(f)
	id, ok := findFace(e.db, f)
	if !ok {
		return 0, false
	}
	face, ok := e.shapes[id]
	if !ok {
		if e.shapes == nil {
			e.shapes = make(map[svg.FontKey]*font.Face)
		}
		face = fontdb.NewFace(e.db, id, nil)
		e.shapes[id] = face
	}
	if face == nil {
		return 0, false
	}
	em := 0.0
	for _, r := range s {
		if g, ok := face.Glyph(r); ok {
			em += float64(face.Advance(g))
		}
	}
	return em * size, true
}

// textBox is the box of a line of text, in points. above, lead and below
// are the box that Excel prints: the ascent, the external leading and
// usWinDescent, each rounded to a dot. above is the ascent of the table
// VDMX at the size, if it has one, and winAbove is usWinAscent. ascent and
// descent are the box that the layout draws, from hhea.
type textBox struct {
	above, winAbove, lead, below float64
	ascent, descent              float64
}

// box returns the box of a line of the font f at size points, and false
// when it does not know the face of the font.
func (e *ExcelRows) box(f Font, size float64) (textBox, bool) {
	f = e.office(f)
	key := rowFont{family: strings.ToLower(strings.TrimSpace(f.Family)), bold: f.Bold, italic: f.Italic}
	fe, ok := e.faces[key]
	if !ok {
		fe.m, fe.ok = faceMetrics(e.db, f)
		if e.faces == nil {
			e.faces = make(map[rowFont]faceEntry)
		}
		e.faces[key] = fe
	}
	if !fe.ok || !(size > 0) {
		return textBox{}, false
	}
	m := fe.m
	ppem := math.Round(size * printDPI / 72)
	dot := 72 / float64(printDPI)
	// Excel takes the ascent of the table VDMX where it has the size, at
	// the top and in the middle of a cell: it prints Courier New of 10
	// points 4 dots higher than usWinAscent puts it, and Times New Roman
	// of 12 points 1 dot lower. The descent of VDMX does not fit Excel.
	winAbove := math.Round(m.winAscent * ppem / m.upm)
	above := winAbove
	if yMax, _, ok := vdmxRecord(m.vdmx, int(ppem)); ok && yMax > 0 {
		above = float64(yMax)
	}
	return textBox{
		above:    above * dot,
		winAbove: winAbove * dot,
		lead:     float64(m.leading(ppem)) * dot,
		below:    math.Round(m.winDescent*ppem/m.upm) * dot,
		ascent:   m.ascent * size / m.upm,
		descent:  -m.descent * size / m.upm,
	}, true
}

// vdmxHeight returns yMax - yMin of the table VDMX for the ratio 1:1 at
// ppem pixels per em, if the table gives it.
func vdmxHeight(b []byte, ppem int) (int, bool) {
	yMax, yMin, ok := vdmxRecord(b, ppem)
	return yMax - yMin, ok
}

// vdmxRecord returns yMax and yMin of the table VDMX for the ratio 1:1 at
// ppem pixels per em, if the table gives them.
func vdmxRecord(b []byte, ppem int) (int, int, bool) {
	u16 := func(o int) (int, bool) {
		if o < 0 || o+2 > len(b) {
			return 0, false
		}
		return int(binary.BigEndian.Uint16(b[o:])), true
	}
	n, ok := u16(4)
	if !ok {
		return 0, 0, false
	}
	for i := range n {
		r := 6 + 4*i
		if r+4 > len(b) {
			return 0, 0, false
		}
		x, y0, y1 := b[r+1], b[r+2], b[r+3]
		// the ratio 0:0 matches any ratio
		if x != 0 && (x != 1 || y0 > 1 || y1 < 1) || x == 0 && (y0 != 0 || y1 != 0) {
			continue
		}
		off, ok := u16(6 + 4*n + 2*i)
		if !ok {
			return 0, 0, false
		}
		recs, ok := u16(off)
		if !ok {
			return 0, 0, false
		}
		for k := range recs {
			e := off + 4 + 6*k
			h, ok1 := u16(e)
			yMax, ok2 := u16(e + 2)
			yMin, ok3 := u16(e + 4)
			if !ok1 || !ok2 || !ok3 {
				return 0, 0, false
			}
			if h == ppem {
				return int(int16(yMax)), int(int16(yMin)), true
			}
		}
		return 0, 0, false
	}
	return 0, 0, false
}
