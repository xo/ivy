package engine

// This file of ivy gives the engine the primitive \mathcode. The engine
// sets its formulas with texmath of okage, which does not read the table,
// but a file reads it and sets it. The engine did not know the primitive,
// so it skipped \mathcode and typeset the rest of the statement. The
// amsmath.sty of TeX Live does this on each change of the math size:
//
//	\setbox\z@\hbox{\mathchardef\@tempa\mathcode`\(\relax ...}
//
// The engine typeset the backquote, \( opened a formula in the box, the box
// never closed, and the rest of the document went into it. The page was
// empty.

// initMathcode registers \mathcode.
func (e *Engine) initMathcode() {
	e.prim("mathcode", func(e *Engine) {
		c := e.scanInt()
		e.scanEquals()
		v := e.scanInt()
		if c < 0 || c > maxCharCode || v < 0 || v > 0x8000 {
			return
		}
		if e.ivy.mathcode == nil {
			e.ivy.mathcode = map[rune]int{}
		}
		e.ivy.mathcode[rune(c)] = v
	})
}

// maxCharCode is the largest character code of the engine, as in XeTeX
// and LuaTeX.
const maxCharCode = 0x10ffff

// mathcodeOf returns the \mathcode of c: the value that a file set, or the
// value of IniTeX (tex.web §232). A digit is "7000 plus its code, a letter
// "7100 plus its code, and any other character its code.
func (e *Engine) mathcodeOf(c rune) int {
	if v, ok := e.ivy.mathcode[c]; ok {
		return v
	}
	switch {
	case c >= '0' && c <= '9':
		return 0x7000 + int(c)
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
		return 0x7100 + int(c)
	}
	return int(c)
}
