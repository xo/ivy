package msxls

import (
	"math"
	"strconv"
	"strings"
)

// This file turns the tokens of the formula of a conditional format back
// into its text, in the A1 notation of Excel, for sheet.ParseExpr. The
// tokens are in reverse Polish notation (MS-XLS 2.5.198). The text keeps
// the parts that the evaluator of internal/sheet can compute: the
// operators, the constants, the references to cells and areas of the
// sheet, and the functions of exprFuncs. A formula with another token,
// such as a name, a reference to another sheet, an array or an error,
// gives no text.

// The tokens of the operators of a formula, by their code from ptgAdd.
var exprOps = [...]string{"+", "-", "*", "/", "^", "&", "<", "<=", "=", ">=", ">", "<>"}

// More tokens of a formula (MS-XLS 2.5.198).
const (
	ptgAdd     = 0x03
	ptgNe      = 0x0E
	ptgPercent = 0x14
	ptgMissArg = 0x16
	ptgAttr    = 0x19
	ptgFunc    = 0x21
	ptgFuncVar = 0x22
	ptgRefN    = 0x2C
	ptgAreaN   = 0x2D
)

// The bits of a token PtgAttr (MS-XLS 2.5.198.34).
const (
	attrChoose = 0x04
	attrSum    = 0x10
)

// maxExprText is the length of the text of a formula that exprText
// writes, as sheet.ParseExpr reads at most 8192 bytes.
const maxExprText = 8192

// exprFunc is a function of a formula: its name and its number of
// arguments when its token is a PtgFunc. -1 is a function whose tokens
// give the number.
type exprFunc struct {
	name string
	args int
}

// exprFuncs are the functions that internal/sheet computes, by their index
// in the table Ftab (MS-XLS 2.5.198.17).
var exprFuncs = map[uint16]exprFunc{
	0: {"COUNT", -1}, 1: {"IF", -1}, 3: {"ISERROR", 1},
	4: {"SUM", -1}, 5: {"AVERAGE", -1}, 6: {"MIN", -1}, 7: {"MAX", -1},
	8: {"ROW", -1}, 9: {"COLUMN", -1}, 24: {"ABS", 1}, 25: {"INT", 1},
	27: {"ROUND", 2}, 31: {"MID", 3}, 32: {"LEN", 1}, 34: {"TRUE", 0},
	35: {"FALSE", 0}, 36: {"AND", -1}, 37: {"OR", -1}, 38: {"NOT", 1},
	39: {"MOD", 2}, 67: {"DAY", 1}, 68: {"MONTH", 1}, 69: {"YEAR", 1},
	70: {"WEEKDAY", -1}, 82: {"SEARCH", -1}, 112: {"LOWER", 1},
	113: {"UPPER", 1}, 115: {"LEFT", -1}, 116: {"RIGHT", -1},
	117: {"EXACT", 2}, 118: {"TRIM", 1}, 124: {"FIND", -1},
	127: {"ISTEXT", 1}, 128: {"ISNUMBER", 1}, 129: {"ISBLANK", 1},
	169: {"COUNTA", -1}, 347: {"COUNTBLANK", 1},
}

// exprText returns the text of the formula rgce of a conditional format
// whose ranges start at row and col. The offsets of the tokens PtgRefN
// and PtgAreaN are relative to that cell, and the text names the cells
// that they give there. It returns false for a formula that it cannot
// write.
func exprText(rgce []byte, row, col int) (string, bool) {
	var stack []string
	size := 0
	push := func(s string) bool {
		size += len(s)
		stack = append(stack, s)
		return size <= maxExprText
	}
	pop := func(n int) ([]string, bool) {
		if n > len(stack) {
			return nil, false
		}
		args := stack[len(stack)-n:]
		stack = stack[:len(stack)-n]
		return args, true
	}
	for i := 0; i < len(rgce); {
		ptg := rgce[i]
		base := ptg
		if ptg >= 0x20 && ptg < 0x80 {
			base = ptg&0x1F | 0x20
		}
		var s string
		n := 1
		switch {
		case ptg >= ptgAdd && ptg <= ptgNe:
			a, ok := pop(2)
			if !ok {
				return "", false
			}
			s = "(" + a[0] + exprOps[ptg-ptgAdd] + a[1] + ")"
		case ptg == ptgUplus, ptg == ptgUminus, ptg == ptgPercent:
			a, ok := pop(1)
			if !ok {
				return "", false
			}
			switch ptg {
			case ptgUplus:
				s = "(+" + a[0] + ")"
			case ptgUminus:
				s = "(-" + a[0] + ")"
			default:
				s = "(" + a[0] + "%)"
			}
		case ptg == ptgParen:
			// the operators are in parentheses already
			i++
			continue
		case ptg == ptgMissArg:
			s = ""
		case ptg == ptgStr:
			t, k, ok := ptgString(rgce[i:])
			if !ok {
				return "", false
			}
			s, n = `"`+strings.ReplaceAll(t, `"`, `""`)+`"`, k
		case ptg == ptgAttr:
			if i+4 > len(rgce) {
				return "", false
			}
			n = 4
			switch {
			case rgce[i+1]&attrChoose != 0:
				// the table of the jumps of CHOOSE, which the package does
				// not compute
				return "", false
			case rgce[i+1]&attrSum != 0:
				a, ok := pop(1)
				if !ok {
					return "", false
				}
				s = "SUM(" + a[0] + ")"
			default:
				// a space, a jump or a mark of a volatile formula
				i += n
				continue
			}
		case ptg == ptgBool && i+2 <= len(rgce):
			s, n = "FALSE", 2
			if rgce[i+1] != 0 {
				s = "TRUE"
			}
		case ptg == ptgInt && i+3 <= len(rgce):
			s, n = strconv.Itoa(int(le.Uint16(rgce[i+1:]))), 3
		case ptg == ptgNum && i+9 <= len(rgce):
			v := f64(rgce[i+1:])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return "", false
			}
			s, n = strconv.FormatFloat(v, 'g', -1, 64), 9
		case (base == ptgFunc && i+3 <= len(rgce)) || (base == ptgFuncVar && i+4 <= len(rgce)):
			var (
				f    exprFunc
				ok   bool
				argc int
			)
			if base == ptgFunc {
				f, ok = exprFuncs[le.Uint16(rgce[i+1:])]
				argc, n = f.args, 3
			} else {
				f, ok = exprFuncs[le.Uint16(rgce[i+2:])&0x7FFF]
				argc, n = int(rgce[i+1]&0x7F), 4
			}
			if !ok || argc < 0 {
				return "", false
			}
			a, ok := pop(argc)
			if !ok {
				return "", false
			}
			s = f.name + "(" + strings.Join(a, ",") + ")"
			if argc == 0 && (f.name == "TRUE" || f.name == "FALSE") {
				s = f.name
			}
		case (base == ptgRef || base == ptgRefN) && i+5 <= len(rgce):
			r, ok := refText(le.Uint16(rgce[i+1:]), le.Uint16(rgce[i+3:]), base == ptgRefN, row, col)
			if !ok {
				return "", false
			}
			s, n = r, 5
		case (base == ptgArea || base == ptgAreaN) && i+9 <= len(rgce):
			v := rgce[i+1:]
			a, ok1 := refText(le.Uint16(v), le.Uint16(v[4:]), base == ptgAreaN, row, col)
			b, ok2 := refText(le.Uint16(v[2:]), le.Uint16(v[6:]), base == ptgAreaN, row, col)
			if !ok1 || !ok2 {
				return "", false
			}
			s, n = a+":"+b, 9
		default:
			return "", false
		}
		if !push(s) {
			return "", false
		}
		i += n
	}
	if len(stack) != 1 || stack[0] == "" {
		return "", false
	}
	return stack[0], true
}

// refText returns the text of a reference to a cell: the row rw and the
// column of col with the flags of a relative row and a relative column in
// its bits 15 and 14 (MS-XLS 2.5.198.88). A relative row or column of a
// token PtgRefN or PtgAreaN is a signed offset from the cell at row0 and
// col0, a column in one byte.
func refText(rw, col uint16, offset bool, row0, col0 int) (string, bool) {
	relRow, relCol := col&0x8000 != 0, col&0x4000 != 0
	r, c := int(rw), int(col&0x3FFF)
	if offset && relRow {
		r = row0 + int(int16(rw))
	}
	if offset && relCol {
		c = col0 + int(int8(col))
	}
	if r < 0 || r > maxRow || c < 0 || c > maxCol {
		return "", false
	}
	var b strings.Builder
	if !relCol {
		b.WriteByte('$')
	}
	if c >= 26 {
		b.WriteByte(byte('A' + c/26 - 1))
	}
	b.WriteByte(byte('A' + c%26))
	if !relRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(r + 1))
	return b.String(), true
}
