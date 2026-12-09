package ebook

import (
	"testing"
)

// TestWordBorderLines checks the lines of the borders of two widths of
// Word, as the PDF files of Word of all-gaps-word.rtf draw them.
func TestWordBorderLines(t *testing.T) {
	for _, tt := range []struct {
		style string
		w     float64
		lines string
		total float64
	}{
		{"tnthsg", 3, "3pt 0.75pt 0.75pt", 4.5},
		{"thtnsg", 3, "0.75pt 0.75pt 3pt", 4.5},
		{"tnthtnsg", 3, "0.75pt 0.75pt 3pt 0.75pt 0.75pt", 6},
		{"tnthmg", 3, "3pt 1.5pt 1.5pt", 6},
		{"thtnmg", 3, "1.5pt 1.5pt 3pt", 6},
		{"tnthlg", 3, "1.5pt 3pt 0.75pt", 5.25},
		{"thtnlg", 3, "0.75pt 3pt 1.5pt", 5.25},
		{"db", 3, "", 0},
		{"s", 3, "", 0},
		{"sg", 3, "", 0},
		{"", 3, "", 0},
	} {
		t.Run(tt.style, func(t *testing.T) {
			lines, total := WordBorderLines(tt.style, tt.w)
			if lines != tt.lines || total != tt.total {
				t.Errorf("got %q and %g, want %q and %g", lines, total, tt.lines, tt.total)
			}
		})
	}
}
