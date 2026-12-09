// Package wordnum writes the numbers of the lists of Word in the number
// formats of MS-DOC 2.9.158 (MSONFC). The levels of a list of a Word 97
// file give them in the nfc of the LVLF, and the levels of an RTF file in
// \levelnfc. ECMA-376 Part 1, 17.18.59, describes the same formats by name,
// in the same order.
package wordnum

import (
	"strconv"
	"strings"
)

// The number formats that the package knows by name.
const (
	Decimal     = 0
	UpperRoman  = 1
	LowerRoman  = 2
	UpperLetter = 3
	LowerLetter = 4
	Ordinal     = 5
	DecimalZero = 22
	Bullet      = 23
	None        = 255
)

// Format returns the number n in the number format nfc. A format that the
// package does not know, and a number out of the range of its format, is
// decimal. The formats Bullet and None give "".
func Format(n, nfc int) string {
	switch nfc {
	case Bullet, None:
		return ""
	case UpperRoman:
		return strings.ToUpper(roman(n))
	case LowerRoman:
		return roman(n)
	case UpperLetter:
		return letters(n, 'A')
	case LowerLetter:
		return letters(n, 'a')
	case Ordinal:
		if n >= 0 {
			return strconv.Itoa(n) + ordinalSuffix(n)
		}
	case 8:
		// hexadecimal
		if n >= 0 {
			return strings.ToUpper(strconv.FormatInt(int64(n), 16))
		}
	case 9:
		// the symbols of the Chicago Manual of Style, repeated
		if n >= 1 {
			sym := []rune("*†‡§")[(n-1)%4]
			return strings.Repeat(string(sym), min((n-1)/4+1, 32))
		}
	case 10, 17, 36, 40:
		// one ideograph for each digit
		return digitsOf(n, ideoDigits)
	case 11:
		return counting(n, ideoDigits, ideoUnits, omitOneAlways, "")
	case 12:
		return cycle(n, aiueoHalf)
	case 13:
		return cycle(n, irohaHalf)
	case 14, 19:
		return digitsOf(n, fullWidthDigits)
	case 16:
		return counting(n, japaneseLegalDigits, japaneseLegalUnits, omitOneNever, "")
	case 18, 28:
		return enclosedCircle(n)
	case 20:
		return cycle(n, aiueoFull)
	case 21:
		return cycle(n, irohaFull)
	case DecimalZero:
		if n >= 0 && n < 10 {
			return "0" + strconv.Itoa(n)
		}
	case 24:
		return cycle(n, ganada)
	case 25:
		return cycle(n, chosung)
	case 26:
		// a digit with a full stop
		if n >= 1 && n <= 20 {
			return string(rune(0x2488 + n - 1))
		}
	case 27:
		// a digit in parentheses
		if n >= 1 && n <= 20 {
			return string(rune(0x2474 + n - 1))
		}
	case 29:
		// an ideograph in parentheses
		if n >= 1 && n <= 10 {
			return string(rune(0x3220 + n - 1))
		}
	case 30:
		if n >= 1 && n <= len(stems) {
			return string(stems[n-1])
		}
	case 31:
		if n >= 1 && n <= len(branches) {
			return string(branches[n-1])
		}
	case 32:
		// the cycle of 60 of the stems and the branches
		if n >= 1 && n <= 60 {
			return string(stems[(n-1)%len(stems)]) + string(branches[(n-1)%len(branches)])
		}
	case 33, 35, 37, 39, 44:
		return counting(n, ideoDigits, ideoUnits, omitOneFirstTen, "零")
	case 34:
		return counting(n, legalTraditionalDigits, legalUnits, omitOneNever, "零")
	case 38:
		return counting(n, legalSimplifiedDigits, legalUnits, omitOneNever, "零")
	case 41:
		return digitsOf(n, koreanDigits)
	case 42:
		return counting(n, koreanDigits, koreanUnits, omitOneAlways, "")
	case 43:
		return koreanNative(n)
	}
	return strconv.Itoa(n)
}

// The characters of the formats.
var (
	ideoDigits             = []rune("〇一二三四五六七八九")
	fullWidthDigits        = []rune("０１２３４５６７８９")
	koreanDigits           = []rune("영일이삼사오육칠팔구")
	japaneseLegalDigits    = []rune("〇壱弐参四伍六七八九")
	legalTraditionalDigits = []rune("零壹貳參肆伍陸柒捌玖")
	legalSimplifiedDigits  = []rune("零壹贰叁肆伍陆柒捌玖")
	// the units of the tens, the hundreds and the thousands
	ideoUnits          = []rune("十百千")
	japaneseLegalUnits = []rune("拾百阡")
	legalUnits         = []rune("拾佰仟")
	koreanUnits        = []rune("십백천")
	aiueoHalf          = []rune("ｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜｦﾝ")
	aiueoFull          = []rune("アイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワヲン")
	// the half width katakana have no form of wi and we
	irohaHalf = []rune("ｲﾛﾊﾆﾎﾍﾄﾁﾘﾇﾙｦﾜｶﾖﾀﾚｿﾂﾈﾅﾗﾑｳヰﾉｵｸﾔﾏｹﾌｺｴﾃｱｻｷﾕﾒﾐｼヱﾋﾓｾｽ")
	irohaFull = []rune("イロハニホヘトチリヌルヲワカヨタレソツネナラムウヰノオクヤマケフコエテアサキユメミシヱヒモセス")
	ganada    = []rune("가나다라마바사아자차카타파하")
	chosung   = []rune("ㄱㄴㄷㄹㅁㅂㅅㅇㅈㅊㅋㅌㅍㅎ")
	stems     = []rune("甲乙丙丁戊己庚辛壬癸")
	// Word writes the eleventh branch as U+620D, and not as U+620C.
	branches = []rune("子丑寅卯辰巳午未申酉戍亥")
)

// cycle returns the character of n in chars, which start again after the
// last one.
func cycle(n int, chars []rune) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	return string(chars[(n-1)%len(chars)])
}

// digitsOf returns n with each decimal digit replaced by its character in
// digits.
func digitsOf(n int, digits []rune) string {
	if n < 0 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, d := range strconv.Itoa(n) {
		b.WriteRune(digits[d-'0'])
	}
	return b.String()
}

// The rules of counting for the digit one before a unit.
const (
	// omitOneNever writes the one before each unit, as in 壹拾.
	omitOneNever = iota
	// omitOneAlways leaves out the one before each unit, as in 十 and 百.
	omitOneAlways
	// omitOneFirstTen leaves out the one only before the ten of 10 to 19,
	// as in 十一 but 一百一十.
	omitOneFirstTen
)

// counting returns n from 1 to 9999 with the units of the tens, the
// hundreds and the thousands. zero, when it is not "", stands for the
// units that a number skips, as in 一百零一. Another n is decimal.
func counting(n int, digits, units []rune, omitOne int, zero string) string {
	if n < 1 || n > 9999 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	started, gap := false, false
	for p, div := 3, 1000; p >= 0; p, div = p-1, div/10 {
		d := n / div % 10
		if d == 0 {
			gap = gap || started
			continue
		}
		if gap {
			b.WriteString(zero)
			gap = false
		}
		switch {
		case p == 0:
			b.WriteRune(digits[d])
		case d == 1 && (omitOne == omitOneAlways || omitOne == omitOneFirstTen && p == 1 && !started):
			b.WriteRune(units[p-1])
		default:
			b.WriteRune(digits[d])
			b.WriteRune(units[p-1])
		}
		started = true
	}
	return b.String()
}

// enclosedCircle returns n from 1 to 50 in a circle, or n in decimal.
func enclosedCircle(n int) string {
	switch {
	case n >= 1 && n <= 20:
		return string(rune(0x2460 + n - 1))
	case n >= 21 && n <= 35:
		return string(rune(0x3251 + n - 21))
	case n >= 36 && n <= 50:
		return string(rune(0x32B1 + n - 36))
	}
	return strconv.Itoa(n)
}

// koreanNative returns n from 1 to 99 in the native numbers of Korean, or n
// in decimal.
func koreanNative(n int) string {
	if n < 1 || n > 99 {
		return strconv.Itoa(n)
	}
	tens := [...]string{"", "열", "스물", "서른", "마흔", "쉰", "예순", "일흔", "여든", "아흔"}
	ones := [...]string{"", "하나", "둘", "셋", "넷", "다섯", "여섯", "일곱", "여덟", "아홉"}
	return tens[n/10] + ones[n%10]
}

// roman returns n in lower case Roman numerals, or in decimal outside 1 to
// 3999.
func roman(n int) string {
	if n < 1 || n > 3999 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, r := range [...]struct {
		v int
		s string
	}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
		for n >= r.v {
			b.WriteString(r.s)
			n -= r.v
		}
	}
	return b.String()
}

// letters returns n as letters from first, as Word does: a to z, then aa
// to zz, and so on.
func letters(n int, first rune) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	n--
	return strings.Repeat(string(first+rune(n%26)), min(n/26+1, 32))
}

// ordinalSuffix returns the English suffix of the ordinal n.
func ordinalSuffix(n int) string {
	if n%100 >= 11 && n%100 <= 13 {
		return "th"
	}
	switch n % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}
