package ebook

import (
	"strconv"
	"strings"
)

// WordBorderLines gives the lines of a border of Word of two widths. Word
// draws a border thin-thick, thick-thin or thin-thick-thin as lines of
// two widths, with gaps between them. The width of the border, w, gives the
// width of the thick line, and the gap gives the others. Word 2024 draws
// them as these widths in points, as the PDF files of Word of
// all-gaps-word.rtf and pie-chart-data-labels.docx of LibreOffice show:
//
//   - A small gap: a thin line of 0.75, a gap of 0.75 and a thick line of w.
//   - A medium gap: a thin line of w/2, a gap of w/2 and a thick line of w.
//   - A large gap: a thin line of 0.75, a gap of w and a thick line of 1.5.
//
// thinThick has the thin line inside the thick line, and thickThin the
// thick line inside the thin line (ECMA-376 Part 1, 17.18.2). The three
// lines of thin-thick-thin follow the same widths (D99).
//
// WordBorderLines returns the value of -ivy-border-top-lines of CSS for a
// border of Word of the style and of the width w in points, and the width
// of the whole border in points. The style is the name of RTF without
// "brdr": "tnthsg", "thtnsg" or "tnthtnsg" for a small gap, and "mg" or
// "lg" in place of "sg" for a medium or a large gap. The value is "" for
// another style.
func WordBorderLines(style string, w float64) (string, float64) {
	order, gap := style[:max(len(style)-2, 0)], style[max(len(style)-2, 0):]
	thin, space, thick := 0.75, 0.75, w
	switch gap {
	case "sg":
	case "mg":
		thin, space = w/2, w/2
	case "lg":
		space, thick = w, 1.5
	default:
		return "", 0
	}
	var lines []float64
	switch order {
	case "tnth":
		lines = []float64{thick, space, thin}
	case "thtn":
		lines = []float64{thin, space, thick}
	case "tnthtn":
		lines = []float64{thin, space, thick, space, thin}
	default:
		return "", 0
	}
	var b strings.Builder
	total := 0.0
	for i, v := range lines {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.FormatFloat(v, 'f', -1, 64) + "pt")
		total += v
	}
	return b.String(), total
}
