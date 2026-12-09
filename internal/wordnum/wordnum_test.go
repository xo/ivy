package wordnum

import "testing"

// TestFormat compares the numbers with the numbers that Word 2021 draws in
// the PDF files of the files cjklist*.rtf of LibreOffice, whose names give
// the number format.
func TestFormat(t *testing.T) {
	tests := []struct {
		nfc  int
		n    int
		want string
	}{
		{Decimal, 12, "12"},
		{UpperRoman, 14, "XIV"},
		{LowerRoman, 4000, "4000"},
		{UpperLetter, 28, "BB"},
		{LowerLetter, 1, "a"},
		{Ordinal, 12, "12th"},
		{Ordinal, 22, "22nd"},
		{DecimalZero, 7, "07"},
		{Bullet, 3, ""},
		{None, 3, ""},
		{10, 10, "一〇"},
		{11, 21, "二十一"},
		{11, 110, "百十"},
		{12, 1, "ｱ"},
		{12, 20, "ﾄ"},
		{13, 20, "ﾈ"},
		{14, 12, "１２"},
		{16, 3, "参"},
		{16, 10, "壱拾"},
		{16, 12, "壱拾弐"},
		{16, 20, "弐拾"},
		{18, 21, "㉑"},
		{20, 20, "ト"},
		{21, 20, "ネ"},
		{24, 14, "하"},
		{24, 15, "가"},
		{25, 15, "ㄱ"},
		{30, 10, "癸"},
		{30, 11, "11"},
		{31, 11, "戍"},
		{31, 13, "13"},
		{32, 11, "甲戍"},
		{34, 10, "壹拾"},
		{34, 19, "壹拾玖"},
		{34, 101, "壹佰零壹"},
		{35, 4, "四"},
		{37, 10, "十"},
		{37, 15, "十五"},
		{37, 110, "一百一十"},
		{37, 1005, "一千零五"},
		{38, 12, "壹拾贰"},
		{42, 11, "십일"},
		{43, 21, "스물하나"},
		{99, 5, "5"},
	}
	for _, tt := range tests {
		if got := Format(tt.n, tt.nfc); got != tt.want {
			t.Errorf("Format(%d, %d) = %q, want %q", tt.n, tt.nfc, got, tt.want)
		}
	}
}
