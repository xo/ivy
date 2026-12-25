// Copyright (c) The Hayro Authors.
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports hayro-postscript src/string/literal.rs.

package postscript

// decodeLiteral is decode_into in hayro-postscript src/string/literal.rs. It
// appends the bytes of a string in parentheses to out, and it resolves the
// escapes and the ends of lines. It returns false if the data ends with a
// backslash.
func decodeLiteral(data, out []byte) ([]byte, bool) {
	r := newReader(data)

	for {
		b, ok := r.readByte()
		if !ok {
			return out, true
		}

		switch b {
		case '\\':
			next, ok := r.readByte()
			if !ok {
				return out, false
			}

			if isOctalDigit(next) {
				out = append(out, readOctalEscape(r, next))
				continue
			}

			switch next {
			case 'n':
				out = append(out, 0x0a)
			case 'r':
				out = append(out, 0x0d)
			case 't':
				out = append(out, 0x09)
			case 'b':
				out = append(out, 0x08)
			case 'f':
				out = append(out, 0x0c)
			case '(', ')', '\\':
				out = append(out, next)
			case '\n', '\r':
				r.skipEOL()
			default:
				out = append(out, next)
			}
		case '\n', '\r':
			out = append(out, '\n')
			r.skipEOL()
		default:
			out = append(out, b)
		}
	}
}

// readOctalEscape is the octal branch of decode_into in hayro-postscript
// src/string/literal.rs. It reads up to two more octal digits after next. A
// code above 255 keeps its low 8 bits.
//
// Port: upstream writes the branch inside decode_into.
func readOctalEscape(r *reader, next byte) byte {
	code := next - '0'
	for range 2 {
		digit, ok := r.eat(isOctalDigit)
		if !ok {
			break
		}
		code = code*8 + digit - '0'
	}
	return code
}

// isOctalDigit is is_octal_digit in hayro-postscript src/string/literal.rs.
func isOctalDigit(b byte) bool {
	return '0' <= b && b <= '7'
}
