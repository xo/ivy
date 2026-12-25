package vsd

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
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
	tokCallN    = 0x7b
	tokCall     = 0x80
	tokCallN2   = 0x81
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
// arguments, or -1 for a function whose call gives the count. The token
// tokCall calls a function of a fixed count, and the tokens tokCallN and
// tokCallN2 give the count in 4 bytes before the ID. The line end of
// poi/vsd/44501e.vsd gives the ID of USE: USE("Generalization Arrow") is
// the string, then tokCallN, the count 1 and the ID 0x4000008b.
var funcs = map[uint32]struct {
	name string
	args int
}{
	0x40000011: {"SQRT", 1},
	0x40000012: {"ATAN2", 2},
	0x40000041: {"GUARD", 1},
	0x4000008b: {"USE", -1},
}

// maxFormulaTerms bounds the terms of a formula.
const maxFormulaTerms = 256

// maxFormulaBytes bounds the length of the text of a formula.
const maxFormulaBytes = 1 << 16

// term is a term of a formula: a text, or an operator or a call of a
// function that joins other terms. decodeFormula writes the text once, at
// the end, so that its work grows with the tokens and not with their
// square: a long chain of operators would copy the text of the formula for
// each one (D125).
type term struct {
	// text is the text of a term without args, the operator, or the name
	// of the function of a call.
	text string
	args []*term
	call bool
	// size is the length of the text of the term, and op reports a text
	// that holds an operator, which takes parentheses as an operand.
	size int
	op   bool
}

// leaf returns the term of the text s.
func leaf(s string) *term {
	return &term{text: s, size: len(s), op: strings.ContainsAny(s, "+-*/^")}
}

// operandSize returns the length of t as an operand.
func (t *term) operandSize() int {
	if t.op {
		return t.size + 2
	}
	return t.size
}

// write writes the text of t to b.
func (t *term) write(b *strings.Builder) {
	switch {
	case t.call:
		b.WriteString(t.text)
		b.WriteByte('(')
		for i, a := range t.args {
			if i > 0 {
				b.WriteByte(',')
			}
			a.write(b)
		}
		b.WriteByte(')')
	case len(t.args) == 2:
		for i, a := range t.args {
			if i > 0 {
				b.WriteString(t.text)
			}
			if a.op {
				b.WriteByte('(')
				a.write(b)
				b.WriteByte(')')
			} else {
				a.write(b)
			}
		}
	default:
		b.WriteString(t.text)
	}
}

// decodeFormula decodes the tokens of a formula of a file of the version.
// It returns false for a formula with a token that it does not know, and
// for a formula longer than maxFormulaBytes. The strings of Visio 6 are
// left out, as their layout is not known.
func decodeFormula(b []byte, version int) (string, bool) {
	var stack []*term
	pop := func(n int) ([]*term, bool) {
		if len(stack) < n {
			return nil, false
		}
		args := slices.Clone(stack[len(stack)-n:])
		stack = stack[:len(stack)-n]
		return args, true
	}
	push := func(t *term) bool {
		stack = append(stack, t)
		return t.size <= maxFormulaBytes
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
			var sb strings.Builder
			sb.Grow(stack[0].size)
			stack[0].write(&sb)
			return sb.String(), true
		case t == tokNoop1 || t == tokNoop2:
		case t >= tokAdd && t <= tokPow:
			args, ok := pop(2)
			if !ok {
				return "", false
			}
			op := string("+-*/^"[t-tokAdd])
			if !push(&term{text: op, args: args, size: args[0].operandSize() + 1 + args[1].operandSize(), op: true}) {
				return "", false
			}
		case t >= 0x20 && t < 0x60:
			// a number with its unit
			v, ok := readF64(b, i)
			if !ok {
				return "", false
			}
			i += 8
			push(leaf(strconv.FormatFloat(v, 'f', -1, 64)))
		case t == tokString:
			// the count of the characters in a byte, the characters in
			// UTF-16LE, then a character 0
			if i >= len(b) || version <= 6 {
				return "", false
			}
			n := int(b[i])
			i++
			if i+2*n+2 > len(b) {
				return "", false
			}
			u := make([]uint16, n)
			for k := range u {
				u[k] = binary.LittleEndian.Uint16(b[i+2*k:])
			}
			i += 2*n + 2
			push(leaf(`"` + strings.ReplaceAll(string(utf16.Decode(u)), `"`, `""`) + `"`))
		case t == tokBool:
			if i >= len(b) {
				return "", false
			}
			push(leaf(strconv.Itoa(int(b[i]))))
			i++
		case t == tokInt:
			if i+2 > len(b) {
				return "", false
			}
			push(leaf(strconv.Itoa(int(int16(binary.LittleEndian.Uint16(b[i:]))))))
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
			push(leaf(name))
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
			push(leaf("Sheet." + strconv.Itoa(int(id)) + "!" + name))
		case t == tokCall || t == tokCallN || t == tokCallN2:
			n := -1
			if t != tokCall {
				if i+4 > len(b) {
					return "", false
				}
				c := binary.LittleEndian.Uint32(b[i:])
				if c > maxFormulaTerms {
					return "", false
				}
				n = int(c)
				i += 4
			}
			if i+4 > len(b) {
				return "", false
			}
			fn, ok := funcs[binary.LittleEndian.Uint32(b[i:])]
			if !ok || n < 0 && fn.args < 0 || n >= 0 && fn.args >= 0 && n != fn.args {
				return "", false
			}
			i += 4
			if n < 0 {
				n = fn.args
			}
			args, ok := pop(n)
			if !ok {
				return "", false
			}
			c := &term{text: fn.name, args: args, call: true, size: len(fn.name) + 2 + max(len(args)-1, 0)}
			for _, a := range args {
				c.size += a.size
				c.op = c.op || a.op
			}
			if !push(c) {
				return "", false
			}
		default:
			return "", false
		}
	}
	return "", false
}

// readFormulas reads the blocks of the formulas of a chunk of def from
// data, from the offset start, into cells.
func readFormulas(def chunkDef, data []byte, start, version int, cells map[string]Cell) {
	for b := data[min(start, len(data)):]; len(b) >= 6; {
		n := int(binary.LittleEndian.Uint32(b))
		if n < 6 || n > len(b) {
			return
		}
		typ, ix := b[4], int(b[5])
		if typ == 2 && ix < len(def.cells) && (def.formulaCells == nil || slices.Contains(def.formulaCells, def.cells[ix].name)) {
			name := def.cells[ix].name
			if f, ok := decodeFormula(b[6:n], version); ok {
				if c, ok := cells[name]; ok {
					c.F = f
					cells[name] = c
				}
			}
		}
		b = b[n:]
	}
}
