package vsd

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"time"
)

// A binary file keeps the formula of a cell as a block after the fixed
// cells of its chunk: the length of the block in 4 bytes, the type of the
// block, 2 for a formula, the index of the cell in its chunk, then the
// tokens of the formula in postfix order, which end with 0xfe. The package
// reads the tokens that the corpus shows, such as Width*0.5 or
// GUARD(EndX-BeginX), and writes them as the text of a formula of
// [MS-VSDX], which the package vsdx computes again for a shape that
// inherits the cell. It leaves out a formula with any other token.

// The tokens of a formula.
const (
	tokAdd      = 0x03
	tokSub      = 0x04
	tokMul      = 0x05
	tokDiv      = 0x06
	tokPow      = 0x07
	tokNoop1    = 0x13
	tokBool     = 0x61
	tokInt      = 0x62
	tokSheetRef = 0x74
	tokCellRef  = 0x75
	tokCall     = 0x80
	tokNoop2    = 0xe4
	tokEnd      = 0xfe
)

// cellRefs maps the reference of a token to a cell of the shape to the name
// of the cell: the cells of XForm, then those of XForm1D.
var cellRefs = map[uint32]string{
	0x60000000: "PinX", 0x60000001: "PinY", 0x60000002: "Width", 0x60000003: "Height",
	0x60000004: "LocPinX", 0x60000005: "LocPinY", 0x60000006: "Angle",
	0x6000000a: "BeginX", 0x6000000b: "BeginY", 0x6000000c: "EndX", 0x6000000d: "EndY",
}

// funcs maps the ID of a function to its name and to its count of
// arguments.
var funcs = map[uint32]struct {
	name string
	args int
}{
	0x40000011: {"SQRT", 1},
	0x40000012: {"ATAN2", 2},
	0x40000041: {"GUARD", 1},
}

// maxFormulaTerms bounds the terms of a formula.
const maxFormulaTerms = 256

// decodeFormula decodes the tokens of a formula. It returns false for a
// formula with a token that it does not know.
func decodeFormula(b []byte) (string, bool) {
	var stack []string
	pop := func(n int) ([]string, bool) {
		if len(stack) < n {
			return nil, false
		}
		args := stack[len(stack)-n:]
		stack = stack[:len(stack)-n]
		return args, true
	}
	for i := 0; i < len(b); {
		if len(stack) > maxFormulaTerms {
			return "", false
		}
		t := b[i]
		i++
		switch {
		case t == tokEnd:
			if len(stack) != 1 {
				return "", false
			}
			return stack[0], true
		case t == tokNoop1 || t == tokNoop2:
		case t >= tokAdd && t <= tokPow:
			args, ok := pop(2)
			if !ok {
				return "", false
			}
			op := string("+-*/^"[t-tokAdd])
			stack = append(stack, operand(args[0])+op+operand(args[1]))
		case t >= 0x20 && t < 0x60:
			// a number with its unit
			v, ok := readF64(b, i)
			if !ok {
				return "", false
			}
			i += 8
			stack = append(stack, strconv.FormatFloat(v, 'f', -1, 64))
		case t == tokBool:
			if i >= len(b) {
				return "", false
			}
			stack = append(stack, strconv.Itoa(int(b[i])))
			i++
		case t == tokInt:
			if i+2 > len(b) {
				return "", false
			}
			stack = append(stack, strconv.Itoa(int(int16(binary.LittleEndian.Uint16(b[i:])))))
			i += 2
		case t == tokCellRef:
			if i+4 > len(b) {
				return "", false
			}
			name, ok := cellRefs[binary.LittleEndian.Uint32(b[i:])]
			if !ok {
				return "", false
			}
			i += 4
			stack = append(stack, name)
		case t == tokSheetRef:
			if i+8 > len(b) {
				return "", false
			}
			name, ok := cellRefs[binary.LittleEndian.Uint32(b[i:])]
			id := binary.LittleEndian.Uint32(b[i+4:])
			if !ok || id > math.MaxInt32 {
				return "", false
			}
			i += 8
			stack = append(stack, "Sheet."+strconv.Itoa(int(id))+"!"+name)
		case t == tokCall:
			if i+4 > len(b) {
				return "", false
			}
			fn, ok := funcs[binary.LittleEndian.Uint32(b[i:])]
			if !ok {
				return "", false
			}
			i += 4
			args, ok := pop(fn.args)
			if !ok {
				return "", false
			}
			stack = append(stack, fn.name+"("+strings.Join(args, ",")+")")
		default:
			return "", false
		}
	}
	return "", false
}

// operand returns a term of a formula as the operand of an operator, in
// parentheses when it holds an operator.
func operand(s string) string {
	if strings.ContainsAny(s, "+-*/^") {
		return "(" + s + ")"
	}
	return s
}

// readFormulas reads the blocks of the formulas of a chunk of def from
// data, from the offset start, into cells.
func readFormulas(def chunkDef, data []byte, start int, cells map[string]Cell) {
	for b := data[min(start, len(data)):]; len(b) >= 6; {
		n := int(binary.LittleEndian.Uint32(b))
		if n < 6 || n > len(b) {
			return
		}
		typ, ix := b[4], int(b[5])
		if typ == 2 && ix < len(def.cells) {
			name := def.cells[ix].name
			if f, ok := decodeFormula(b[6:n]); ok {
				if c, ok := cells[name]; ok {
					c.F = f
					cells[name] = c
				}
			}
		}
		b = b[n:]
	}
}

// The unit codes of the values of the fields, as the Visio API names them.
const (
	unitDate   = 40
	unitString = 0xe8
)

// readField reads a row of the section Field into cells: the unit code of
// its value at 7, then the ID of a name of the name list of the shape for
// a string, or a number of 8 bytes. It returns the ID of the name of a
// string, which the caller resolves.
func readField(data []byte, cells map[string]Cell) (int, bool) {
	if len(data) < 16 {
		return 0, false
	}
	unit := data[7]
	if unit == unitString {
		return int(int32(binary.LittleEndian.Uint32(data[8:]))), true
	}
	v, ok := readF64(data, 8)
	if !ok {
		return 0, false
	}
	if unit == unitDate {
		cells["Value"] = Cell{V: formatDate(v)}
		return 0, false
	}
	cells["Value"] = Cell{V: formatNum(v)}
	return 0, false
}

// formatDate formats a date of Visio, the days since 30 December 1899, as
// a short date of the United States.
func formatDate(v float64) string {
	if v < -1e5 || v > 1e5 {
		return ""
	}
	t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(time.Duration(v * float64(24*time.Hour)))
	return t.Format("1/2/2006")
}
