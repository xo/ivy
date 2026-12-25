// Copyright (c) The Hayro Authors
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports hayro-syntax src/content/mod.rs.

package syntax

import (
	"slices"
	"strings"
)

// operandsThreshold is OPERANDS_THRESHOLD in hayro-syntax
// src/content/mod.rs: scn with 32 DeviceN components and a pattern name.
const operandsThreshold = 33

// Operator is Operator in hayro-syntax src/content/mod.rs. It is the
// operator of a content stream.
type Operator Name

// String returns the Display text of upstream.
func (o Operator) String() string {
	return Name(o).AsStr()
}

// skipOperator is the Skippable implementation of Operator in hayro-syntax
// src/content/mod.rs.
func skipOperator(r *Reader) bool {
	return skipNameLike(r, false)
}

// readOperator is the Readable implementation of Operator in hayro-syntax
// src/content/mod.rs.
func readOperator(r *Reader) (Operator, bool) {
	start := r.Offset()
	escaped := false
	for {
		b, ok := r.PeekByte()
		if !ok || !isRegularCharacter(b) {
			break
		}
		escaped = escaped || b == '#'
		r.Forward()
	}
	data, ok := r.Range(start, r.Offset())
	if !ok || len(data) == 0 {
		return "", false
	}
	if escaped {
		name, ok := NewNameEscaped(data)
		if !ok {
			return "", false
		}
		return Operator(name), true
	}
	return Operator(NewNameUnescaped(data)), true
}

// UntypedIter is UntypedIter in hayro-syntax src/content/mod.rs. It
// iterates over the instructions of a content stream, without types.
type UntypedIter struct {
	reader   *Reader
	stack    Stack
	operator Operator
	// inlineImages is the state of the search for the ends of the inline
	// images of the stream.
	inlineImages inlineImageState
}

// NewUntypedIter is UntypedIter::new in hayro-syntax src/content/mod.rs.
func NewUntypedIter(data []byte) *UntypedIter {
	return &UntypedIter{reader: NewReader(data)}
}

// EmptyUntypedIter is UntypedIter::empty in hayro-syntax
// src/content/mod.rs.
func EmptyUntypedIter() *UntypedIter {
	return &UntypedIter{reader: NewReader(nil)}
}

// Next is UntypedIter::next in hayro-syntax src/content/mod.rs. It returns
// the next instruction. The operands stay valid until the next call.
func (it *UntypedIter) Next() (Instruction, bool) {
	it.stack.clear()
	op, ok := readInstruction(it.reader, &it.stack, &it.inlineImages)
	if !ok {
		return Instruction{}, false
	}
	it.operator = op
	return Instruction{Operands: &it.stack, Operator: it.operator}, true
}

// readInstruction is read_instruction in hayro-syntax src/content/mod.rs.
func readInstruction(r *Reader, stack *Stack, inlineImages *inlineImageState) (Operator, bool) {
	cur := r.clone()
	for {
		cur.SkipWhiteSpacesAndComments()
		first, ok := cur.PeekByte()
		if !ok {
			*r = *cur
			return "", false
		}
		isNumberStart := first == '.' || first == '+' || first == '-' || isDigit(first)
		if isNumberStart {
			start := cur.Offset()
			if number, ok := readSimpleNumber(cur); ok {
				if !stack.push(number) {
					*r = *cur
					return "", false
				}
				continue
			}
			cur.Jump(start)
		}
		if isNumberStart || first == '/' || first == '[' || first == '<' || first == '(' {
			*r = *cur
			if !readOperand(r, stack) {
				return "", false
			}
			cur = r.clone()
			continue
		}
		*r = *cur
		operator, ok := r.ReadWithoutContext[Operator]()
		if !ok {
			r.JumpToEnd()
			return "", false
		}
		if operator == "BI" && !readInlineImage(r, stack, inlineImages) {
			return "", false
		}
		return operator, true
	}
}

// readOperand is read_operand in hayro-syntax src/content/mod.rs.
func readOperand(r *Reader, stack *Stack) bool {
	// A number glued to regular characters acts as an unknown operator.
	// Skip it (issue 994).
	if object, ok := r.ReadWithoutContext[Object](); ok {
		return stack.push(object)
	}
	if _, ok := r.ReadWithoutContext[Operator](); ok {
		stack.clear()
		return true
	}
	return false
}

// readInlineImage is read_inline_image in hayro-syntax src/content/mod.rs.
// It reads the dictionary and the data of an inline image, up to the EI
// that imageEnd finds.
func readInlineImage(r *Reader, stack *Stack, state *inlineImageState) bool {
	inlineDict, ok := r.ReadWithoutContext[InlineImageDict]()
	if !ok {
		return false
	}
	dict := inlineDict.GetDict()

	// One whitespace after "ID", which ASCIIHexDecode and ASCII85Decode
	// don't need.
	r.ReadWhiteSpace()

	data, ok := r.Tail()
	if !ok {
		return false
	}
	end, ok := imageEnd(data, state)
	if !ok {
		r.JumpToEnd()
		return false
	}

	if !stack.push(newStream(data[:end], dict)) {
		return false
	}
	if _, ok := r.ReadBytes(end + 2); !ok {
		return false
	}
	r.SkipWhiteSpaces()
	return true
}

// inlineImageState is InlineImageState in hayro-syntax src/content/mod.rs.
type inlineImageState struct {
	// noEndAhead reports that no later EI is followed by content.
	noEndAhead bool
}

// imageEnd is image_end in hayro-syntax src/content/mod.rs. It returns the
// offset of the EI that ends the inline image in data: the first EI that
// content follows, or else the first EI after a white space, or else the
// first EI.
func imageEnd(data []byte, state *inlineImageState) (int, bool) {
	first, firstAfterWhiteSpace := -1, -1
	pos := 0

	for {
		found, ok := findNeedle(data[pos:], []byte("EI"))
		if !ok {
			break
		}
		ei := pos + found
		pos = ei + 2

		if !isImageEnd(data, ei) {
			continue
		}

		if first < 0 {
			first = ei
		}

		if ei > 0 && isWhiteSpaceCharacter(data[ei-1]) && firstAfterWhiteSpace < 0 {
			firstAfterWhiteSpace = ei
		}

		if state.noEndAhead {
			break
		}

		if followsContent(data[ei+2:]) {
			return ei, true
		}
	}

	state.noEndAhead = true

	if firstAfterWhiteSpace >= 0 {
		return firstAfterWhiteSpace, true
	}
	return first, first >= 0
}

// isImageEnd is is_image_end in hayro-syntax src/content/mod.rs. It reports
// whether data holds EI at pos, followed by a white space or the end.
func isImageEnd(data []byte, pos int) bool {
	if pos+2 > len(data) || data[pos] != 'E' || data[pos+1] != 'I' {
		return false
	}
	return pos+2 == len(data) || isWhiteSpaceCharacter(data[pos+2])
}

// followsContent is follows_content in hayro-syntax src/content/mod.rs. It
// reports whether the first 256 bytes of data look like the operands and
// the operators of a content stream, and not like the data of an image.
func followsContent(data []byte) bool {
	const window = 256

	truncated := len(data) > window
	data = data[:min(len(data), window)]
	i := 0

	for i < len(data) {
		b := data[i]

		switch {
		case isWhiteSpaceCharacter(b):
			i++
		case b == '%':
			for i < len(data) && data[i] != '\n' && data[i] != '\r' {
				i++
			}
		case b == '(':
			depth := 0
			for i < len(data) {
				switch data[i] {
				case '\\':
					i++
				case '(':
					depth++
				case ')':
					depth--
				}
				i++
				if depth == 0 {
					break
				}
			}
		case b == '<' && i+1 < len(data) && data[i+1] == '<',
			b == '>' && i+1 < len(data) && data[i+1] == '>':
			i += 2
		case b == '<':
			i++
			for i < len(data) && data[i] != '>' {
				if !isHexDigit(data[i]) && !isWhiteSpaceCharacter(data[i]) {
					return false
				}
				i++
			}
			i++
		case b == '[' || b == ']':
			i++
		case b == '/':
			i++
			for i < len(data) && isRegularCharacter(data[i]) {
				i++
			}
		case b == ')' || b == '>' || b == '{' || b == '}':
			return false
		case b >= 0x80:
			return false
		default:
			start := i
			for i < len(data) && isRegularCharacter(data[i]) {
				i++
			}
			token := data[start:i]
			isNumber := !slices.ContainsFunc(token, func(c byte) bool {
				return !isDigit(c) && c != '.' && c != '+' && c != '-'
			})
			isOperator := len(token) <= 3 && !slices.ContainsFunc(token, func(c byte) bool {
				return !isASCIIAlphanumeric(c) && c != '*' && c != '\'' && c != '"'
			})

			if truncated && i == len(data) && (isNumber || isOperator || len(token) < 5) {
				return true
			}

			switch string(token) {
			case "BI":
				return true
			case "ID", "EI":
				return false
			case "true", "false", "null":
			default:
				if !isNumber && !isOperator {
					return false
				}
			}
		}
	}

	return true
}

// isASCIIAlphanumeric is u8::is_ascii_alphanumeric of Rust.
func isASCIIAlphanumeric(c byte) bool {
	return isDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// TypedIter is TypedIter in hayro-syntax src/content/mod.rs. It iterates
// over the instructions of a content stream, with types.
type TypedIter struct {
	untyped *UntypedIter
}

// NewTypedIter is TypedIter::new in hayro-syntax src/content/mod.rs.
func NewTypedIter(data []byte) *TypedIter {
	return &TypedIter{untyped: NewUntypedIter(data)}
}

// typedIterFromUntyped is TypedIter::from_untyped in hayro-syntax
// src/content/mod.rs.
func typedIterFromUntyped(untyped *UntypedIter) *TypedIter {
	return &TypedIter{untyped: untyped}
}

// Next is TypedIter::next in hayro-syntax src/content/mod.rs. It returns the
// next typed instruction.
func (it *TypedIter) Next() (TypedInstruction, bool) {
	op, ok := it.untyped.Next()
	if !ok {
		return nil, false
	}
	// Upstream notes that the dispatch can be more efficient.
	if typed, ok := dispatchTypedInstruction(op); ok {
		return typed, true
	}
	// Stop on an invalid operator of a path, so that no garbage gets drawn,
	// and skip other operators.
	switch op.Operator {
	case "m", "l", "c", "v", "y", "h", "re":
		return nil, false
	}
	return Fallback{V0: op.Operator}, true
}

// Instruction is Instruction in hayro-syntax src/content/mod.rs. It is an
// operator with its operands.
type Instruction struct {
	// Operands is the stack with the operands.
	Operands *Stack
	// Operator is the operator.
	Operator Operator
}

// OperandIterator is Instruction::operands in hayro-syntax
// src/content/mod.rs. It returns the operands.
func (i Instruction) OperandIterator() []Object {
	return i.Operands.asSlice()
}

// Stack is Stack in hayro-syntax src/content/mod.rs. It holds the operands
// of an operator.
type Stack struct {
	// Upstream notes that a pool of objects can avoid the repeated
	// allocation of objects.
	data []Object
}

// NewStack is Stack::new in hayro-syntax src/content/mod.rs.
func NewStack() *Stack {
	return &Stack{}
}

// push is Stack::push in hayro-syntax src/content/mod.rs.
func (s *Stack) push(operand Object) bool {
	if len(s.data) >= operandsThreshold {
		return false
	}
	s.data = append(s.data, operand)
	return true
}

// clear is Stack::clear in hayro-syntax src/content/mod.rs.
func (s *Stack) clear() {
	clear(s.data)
	s.data = s.data[:0]
}

// len is Stack::len in hayro-syntax src/content/mod.rs.
func (s *Stack) len() int {
	return len(s.data)
}

// asSlice is Stack::as_slice in hayro-syntax src/content/mod.rs.
func (s *Stack) asSlice() []Object {
	return s.data
}

// GoString returns the Debug text of upstream.
func (s *Stack) GoString() string {
	var b strings.Builder
	b.WriteString("[")
	for i, o := range s.data {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(objectDebug(o))
	}
	b.WriteString("]")
	return b.String()
}

// stackGet is Stack::get in hayro-syntax src/content/mod.rs. It returns the
// operand at index as a T, which is Number, String, Name, Array, Stream or
// Object, as Operand of upstream lists.
func stackGet[T any](s *Stack, index int) (T, bool) {
	if index < 0 || index >= len(s.data) {
		var zero T
		return zero, false
	}
	return castValue[T](s.data[index])
}

// stackGetAll is Stack::get_all in hayro-syntax src/content/mod.rs.
func stackGetAll[T any](s *Stack) ([]T, bool) {
	out := make([]T, 0, len(s.data))
	for _, o := range s.data {
		v, ok := castValue[T](o)
		if !ok {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

// TypedInstruction is TypedInstruction in hayro-syntax
// src/content/ops_generated.rs. It is an operator with operands of the
// right types.
//
// Port: the Rust enum becomes a sealed interface. Each case is a type of
// its own, such as MoveTo, and String returns the Display text of upstream.
type TypedInstruction interface {
	String() string
	isTypedInstruction()
}

// Fallback is TypedInstruction::Fallback in hayro-syntax
// src/content/ops_generated.rs. It is an operator that the dispatch does
// not know.
type Fallback struct {
	// V0 is the operator.
	V0 Operator
}

// String returns the Display text of upstream.
func (f Fallback) String() string {
	return "Fallback(" + f.V0.String() + ")"
}

func (Fallback) isTypedInstruction() {}

// dispatchOp converts the result of a from_stack function into a
// TypedInstruction.
func dispatchOp[T TypedInstruction](v T, ok bool) (TypedInstruction, bool) {
	if !ok {
		return nil, false
	}
	return v, true
}

// displayOp is the macro display_op in hayro-syntax src/content/mod.rs. It
// formats an operator with its operands.
func displayOp(name string, fields ...any) string {
	var b strings.Builder
	b.WriteString(name)
	b.WriteString("(")
	for i, f := range fields {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(displayAny(f))
	}
	b.WriteString(")")
	return b.String()
}

// displayVariadicOp is the macro display_variadic_op in hayro-syntax
// src/content/mod.rs.
func displayVariadicOp(name string, values []Number) string {
	if len(values) == 0 {
		return name
	}
	fields := make([]any, len(values))
	for i, v := range values {
		fields[i] = v
	}
	return displayOp(name, fields...)
}
