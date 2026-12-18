package sheet

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// This file reads and computes the formula of a rule of the kind
// expression of Excel, such as MOD(ROW(),2)=1 or AND($B3="Grain",D3<500)
// (ECMA-376 Part 1, 18.3.1.10). The formula is true for a cell when its
// value is TRUE or a number other than 0. It reads the operators, the
// numbers, the texts, the references to cells and ranges of the sheet,
// and the functions of exprFuncs. A formula with another function, a
// name, a reference to another sheet or a volatile function such as
// TODAY gives no value, and the rule does not apply.

// maxExprLen is the length of the text of a formula that ParseExpr reads,
// maxExprNodes the number of its parts, and maxExprDepth the depth of its
// parentheses and calls.
const (
	maxExprLen   = 8192
	maxExprNodes = 1024
	maxExprDepth = 64
)

// maxExprArea is the number of the cells of a range that a formula reads,
// and maxExprSteps the number of the parts and the cells that the
// formulas of a sheet compute in all.
const (
	maxExprArea  = 4096
	maxExprSteps = 1 << 23
)

// maxExprFind is the product of the lengths of the two texts of SEARCH or
// FIND.
const maxExprFind = 1 << 22

// Expr is the formula of a rule of the kind expression. Its relative
// references are relative to the cell of the rule.
type Expr struct {
	root *exprNode
}

// exprKind is the kind of a part of a formula.
type exprKind uint8

// The kinds of the parts of a formula.
const (
	exprValue exprKind = iota
	exprRef
	exprRange
	exprCall
	exprUnary
	exprBinary
	exprPercent
)

// exprCell is a reference to a cell. A relative row or column is an offset
// from the cell of the rule, and an absolute one is a row or a column of
// the sheet, from 0.
type exprCell struct {
	row, col       int
	absRow, absCol bool
}

// at returns the row and the column of the reference for the cell of the
// rule at row and col.
func (r exprCell) at(row, col int) (int, int) {
	if !r.absRow {
		row += r.row
	} else {
		row = r.row
	}
	if !r.absCol {
		col += r.col
	} else {
		col = r.col
	}
	return row, col
}

// exprNode is a part of a formula.
type exprNode struct {
	kind exprKind
	// op is the operator of a unary or a binary part, and name the name of
	// a function, in upper case
	op   string
	name string
	// val is the value of a constant
	val exprVal
	// ref is a reference, and end the last cell of a range
	ref, end exprCell
	args     []*exprNode
}

// valKind is the kind of a value of a formula.
type valKind uint8

// The kinds of the values of a formula.
const (
	valBlank valKind = iota
	valNum
	valText
	valBool
	valErr
)

// exprVal is a value of a formula.
type exprVal struct {
	kind valKind
	num  float64
	text string
}

// ParseExpr reads the formula s of a rule of the kind expression, in the
// A1 notation of Excel, without the sign =. row and col are the top left
// cell of the ranges of the rule, from 0: a relative reference in s is
// relative to that cell. It returns false for a formula that it cannot
// read or compute, such as one with a defined name or another sheet.
func ParseExpr(s string, row, col int) (*Expr, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "="))
	if s == "" || len(s) > maxExprLen {
		return nil, false
	}
	p := &exprParser{s: s, row: row, col: col}
	n := p.compare(0)
	p.space()
	if p.bad || p.pos != len(p.s) || n == nil {
		return nil, false
	}
	return &Expr{root: n}, true
}

// exprParser reads a formula.
type exprParser struct {
	s        string
	pos      int
	row, col int
	nodes    int
	bad      bool
}

// node returns a new part of the formula, or nil past maxExprNodes.
func (p *exprParser) node(kind exprKind) *exprNode {
	p.nodes++
	if p.nodes > maxExprNodes {
		p.bad = true
		return nil
	}
	return &exprNode{kind: kind}
}

// space skips the white space.
func (p *exprParser) space() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

// eat reads the text tok, and reports whether it was there.
func (p *exprParser) eat(tok string) bool {
	p.space()
	if strings.HasPrefix(p.s[p.pos:], tok) {
		p.pos += len(tok)
		return true
	}
	return false
}

// binary returns a binary part of the operator op.
func (p *exprParser) binary(op string, a, b *exprNode) *exprNode {
	if a == nil || b == nil {
		p.bad = true
		return nil
	}
	n := p.node(exprBinary)
	if n == nil {
		return nil
	}
	n.op, n.args = op, []*exprNode{a, b}
	return n
}

// compare reads a comparison, the operators of the lowest precedence.
func (p *exprParser) compare(depth int) *exprNode {
	if depth > maxExprDepth {
		p.bad = true
		return nil
	}
	n := p.concat(depth)
	for !p.bad {
		op := ""
		for _, o := range [...]string{"<=", ">=", "<>", "=", "<", ">"} {
			if p.eat(o) {
				op = o
				break
			}
		}
		if op == "" {
			break
		}
		n = p.binary(op, n, p.concat(depth))
	}
	return n
}

// concat reads a concatenation of texts with &.
func (p *exprParser) concat(depth int) *exprNode {
	n := p.sum(depth)
	for !p.bad && p.eat("&") {
		n = p.binary("&", n, p.sum(depth))
	}
	return n
}

// sum reads a sum or a difference.
func (p *exprParser) sum(depth int) *exprNode {
	n := p.product(depth)
	for !p.bad {
		switch {
		case p.eat("+"):
			n = p.binary("+", n, p.product(depth))
		case p.eat("-"):
			n = p.binary("-", n, p.product(depth))
		default:
			return n
		}
	}
	return n
}

// product reads a product or a quotient.
func (p *exprParser) product(depth int) *exprNode {
	n := p.power(depth)
	for !p.bad {
		switch {
		case p.eat("*"):
			n = p.binary("*", n, p.power(depth))
		case p.eat("/"):
			n = p.binary("/", n, p.power(depth))
		default:
			return n
		}
	}
	return n
}

// power reads a power. The sign binds closer than ^, as in Excel, where
// -2^2 is 4.
func (p *exprParser) power(depth int) *exprNode {
	n := p.unary(depth)
	for !p.bad && p.eat("^") {
		n = p.binary("^", n, p.unary(depth))
	}
	return n
}

// unary reads a value with signs, and a percent sign after it.
func (p *exprParser) unary(depth int) *exprNode {
	if depth > maxExprDepth {
		p.bad = true
		return nil
	}
	if p.eat("-") || p.eat("+") {
		op := p.s[p.pos-1 : p.pos]
		a := p.unary(depth + 1)
		if a == nil {
			p.bad = true
			return nil
		}
		n := p.node(exprUnary)
		if n == nil {
			return nil
		}
		n.op, n.args = op, []*exprNode{a}
		return n
	}
	n := p.primary(depth)
	for !p.bad && p.eat("%") {
		m := p.node(exprPercent)
		if m == nil {
			return nil
		}
		m.args = []*exprNode{n}
		n = m
	}
	return n
}

// primary reads a number, a text, a reference, a function or a formula in
// parentheses.
func (p *exprParser) primary(depth int) *exprNode {
	p.space()
	if p.pos >= len(p.s) {
		p.bad = true
		return nil
	}
	switch ch := p.s[p.pos]; {
	case ch == '(':
		p.pos++
		n := p.compare(depth + 1)
		if !p.eat(")") {
			p.bad = true
		}
		return n
	case ch == '"':
		var b strings.Builder
		for i := p.pos + 1; i < len(p.s); i++ {
			if p.s[i] != '"' {
				b.WriteByte(p.s[i])
				continue
			}
			if i+1 < len(p.s) && p.s[i+1] == '"' {
				b.WriteByte('"')
				i++
				continue
			}
			p.pos = i + 1
			n := p.node(exprValue)
			if n != nil {
				n.val = exprVal{kind: valText, text: b.String()}
			}
			return n
		}
		p.bad = true
		return nil
	case ch >= '0' && ch <= '9' || ch == '.':
		start := p.pos
		for p.pos < len(p.s) && (p.s[p.pos] >= '0' && p.s[p.pos] <= '9' || p.s[p.pos] == '.') {
			p.pos++
		}
		if p.pos < len(p.s) && (p.s[p.pos] == 'E' || p.s[p.pos] == 'e') {
			p.pos++
			if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
				p.pos++
			}
			for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
				p.pos++
			}
		}
		v, err := strconv.ParseFloat(p.s[start:p.pos], 64)
		if err != nil {
			p.bad = true
			return nil
		}
		n := p.node(exprValue)
		if n != nil {
			n.val = exprVal{kind: valNum, num: v}
		}
		return n
	}
	// a name: a function, TRUE or FALSE, or a reference
	start := p.pos
	for p.pos < len(p.s) && (isNameByte(p.s[p.pos]) || p.s[p.pos] == '$') {
		p.pos++
	}
	word := p.s[start:p.pos]
	if word == "" {
		p.bad = true
		return nil
	}
	if p.eat("(") {
		return p.call(strings.ToUpper(word), depth)
	}
	switch strings.ToUpper(word) {
	case "TRUE", "FALSE":
		n := p.node(exprValue)
		if n != nil {
			n.val = boolVal(strings.EqualFold(word, "TRUE"))
		}
		return n
	}
	ref, ok := p.cell(word)
	if !ok {
		// a defined name, a column or a reference to another sheet
		p.bad = true
		return nil
	}
	if p.pos < len(p.s) && p.s[p.pos] == ':' {
		p.pos++
		start := p.pos
		for p.pos < len(p.s) && (isNameByte(p.s[p.pos]) || p.s[p.pos] == '$') {
			p.pos++
		}
		end, ok := p.cell(p.s[start:p.pos])
		if !ok {
			p.bad = true
			return nil
		}
		n := p.node(exprRange)
		if n != nil {
			n.ref, n.end = ref, end
		}
		return n
	}
	n := p.node(exprRef)
	if n != nil {
		n.ref = ref
	}
	return n
}

// isNameByte reports whether c can be in a name or a reference.
func isNameByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.'
}

// call reads the arguments of the function name, after its parenthesis.
func (p *exprParser) call(name string, depth int) *exprNode {
	if _, ok := exprFuncs[name]; !ok {
		p.bad = true
		return nil
	}
	n := p.node(exprCall)
	if n == nil {
		return nil
	}
	n.name = name
	if p.eat(")") {
		return n
	}
	for !p.bad {
		a := p.compare(depth + 1)
		if a == nil {
			p.bad = true
			return nil
		}
		n.args = append(n.args, a)
		if p.eat(")") {
			return n
		}
		if !p.eat(",") {
			p.bad = true
		}
	}
	return nil
}

// cell reads a reference to a cell, such as B3, $B3 or $B$3, relative to
// the cell of the rule.
func (p *exprParser) cell(s string) (exprCell, bool) {
	var r exprCell
	if strings.HasPrefix(s, "$") {
		r.absCol, s = true, s[1:]
	}
	i := 0
	for i < len(s) && (s[i]|0x20) >= 'a' && (s[i]|0x20) <= 'z' {
		i++
	}
	if i == 0 || i > 3 {
		return r, false
	}
	letters, digits := s[:i], s[i:]
	if strings.HasPrefix(digits, "$") {
		r.absRow, digits = true, digits[1:]
	}
	if digits == "" || len(digits) > 7 {
		return r, false
	}
	row, err := strconv.Atoi(digits)
	if err != nil || row < 1 || row > MaxRows {
		return r, false
	}
	col := 0
	for k := range len(letters) {
		col = col*26 + int(letters[k]|0x20-'a') + 1
	}
	if col > MaxCols {
		return r, false
	}
	r.row, r.col = row-1, col-1
	if !r.absRow {
		r.row -= p.row
	}
	if !r.absCol {
		r.col -= p.col
	}
	return r, true
}

// exprFuncs are the functions that a formula can call, with their least
// and their most numbers of arguments. -1 is any number.
var exprFuncs = map[string][2]int{
	"ABS": {1, 1}, "AND": {1, -1}, "AVERAGE": {1, -1}, "COLUMN": {0, 1},
	"COUNT": {1, -1}, "COUNTA": {1, -1}, "COUNTBLANK": {1, 1}, "DAY": {1, 1},
	"EXACT": {2, 2}, "FIND": {2, 3}, "IF": {2, 3}, "INT": {1, 1}, "ISBLANK": {1, 1},
	"ISERROR": {1, 1}, "ISEVEN": {1, 1}, "ISNUMBER": {1, 1}, "ISODD": {1, 1},
	"ISTEXT": {1, 1}, "LEFT": {1, 2}, "LEN": {1, 1}, "LOWER": {1, 1},
	"MAX": {1, -1}, "MID": {3, 3}, "MIN": {1, -1}, "MOD": {2, 2},
	"MONTH": {1, 1}, "NOT": {1, 1}, "OR": {1, -1}, "RIGHT": {1, 2},
	"ROUND": {2, 2}, "ROW": {0, 1}, "SEARCH": {2, 3}, "SUM": {1, -1}, "TRIM": {1, 1},
	"UPPER": {1, 1}, "WEEKDAY": {1, 2}, "YEAR": {1, 1},
}

// boolVal returns the value of the boolean b.
func boolVal(b bool) exprVal {
	if b {
		return exprVal{kind: valBool, num: 1}
	}
	return exprVal{kind: valBool}
}

// numVal returns the value of the number v, or an error for a number that
// is not finite.
func numVal(v float64) exprVal {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return exprVal{kind: valErr}
	}
	return exprVal{kind: valNum, num: v}
}

// exprEval computes formulas over the cells of a sheet.
type exprEval struct {
	sh *Sheet
	// steps is what the formulas of the sheet can still compute
	steps int
}

// newExprEval returns an evaluator of the formulas of sh.
func newExprEval(sh *Sheet) *exprEval {
	return &exprEval{sh: sh, steps: maxExprSteps}
}

// truth reports whether the formula e is true for the cell at row and col.
func (ev *exprEval) truth(e *Expr, row, col int) bool {
	if e == nil || ev.steps <= 0 {
		return false
	}
	v := ev.eval(e.root, row, col)
	return (v.kind == valBool || v.kind == valNum) && v.num != 0
}

// cellVal returns the value of the cell at row and col.
func (ev *exprEval) cellVal(row, col int) exprVal {
	if row < 0 || col < 0 || row >= MaxRows || col >= MaxCols {
		return exprVal{kind: valErr}
	}
	c := ev.sh.row(row).cell(col)
	if c == nil {
		return exprVal{}
	}
	switch c.Kind {
	case KindNumber:
		return numVal(c.Value)
	case KindBool:
		return boolVal(c.Text == "TRUE")
	case KindError:
		return exprVal{kind: valErr}
	}
	text := condCell{cell: c}.text()
	if text == "" {
		return exprVal{}
	}
	return exprVal{kind: valText, text: text}
}

// each calls f with the value of each cell of the range of n, or of the
// value of n. It returns false when the range is too large.
func (ev *exprEval) each(n *exprNode, row, col int, f func(v exprVal, cell bool)) bool {
	if n.kind != exprRange && n.kind != exprRef {
		f(ev.eval(n, row, col), false)
		return true
	}
	r0, c0 := n.ref.at(row, col)
	r1, c1 := r0, c0
	if n.kind == exprRange {
		r1, c1 = n.end.at(row, col)
	}
	if r0 > r1 {
		r0, r1 = r1, r0
	}
	if c0 > c1 {
		c0, c1 = c1, c0
	}
	if (r1-r0+1)*(c1-c0+1) > maxExprArea {
		return false
	}
	ev.steps -= (r1 - r0 + 1) * (c1 - c0 + 1)
	for i := r0; i <= r1; i++ {
		for k := c0; k <= c1; k++ {
			f(ev.cellVal(i, k), true)
		}
	}
	return true
}

// eval computes the part n of a formula for the cell at row and col.
func (ev *exprEval) eval(n *exprNode, row, col int) exprVal {
	ev.steps--
	if n == nil || ev.steps <= 0 {
		return exprVal{kind: valErr}
	}
	switch n.kind {
	case exprValue:
		return n.val
	case exprRef:
		return ev.cellVal(n.ref.at(row, col))
	case exprRange:
		// a range of one cell is the cell
		if r0, c0 := n.ref.at(row, col); true {
			if r1, c1 := n.end.at(row, col); r0 == r1 && c0 == c1 {
				return ev.cellVal(r0, c0)
			}
		}
		return exprVal{kind: valErr}
	case exprUnary:
		v, ok := toNum(ev.eval(n.args[0], row, col))
		if !ok {
			return exprVal{kind: valErr}
		}
		if n.op == "-" {
			v = -v
		}
		return numVal(v)
	case exprPercent:
		v, ok := toNum(ev.eval(n.args[0], row, col))
		if !ok {
			return exprVal{kind: valErr}
		}
		return numVal(v / 100)
	case exprBinary:
		return ev.binary(n.op, ev.eval(n.args[0], row, col), ev.eval(n.args[1], row, col))
	case exprCall:
		return ev.call(n, row, col)
	}
	return exprVal{kind: valErr}
}

// binary computes the operator op over a and b.
func (ev *exprEval) binary(op string, a, b exprVal) exprVal {
	if a.kind == valErr {
		return a
	}
	if b.kind == valErr {
		return b
	}
	switch op {
	case "&":
		return exprVal{kind: valText, text: toText(a) + toText(b)}
	case "=", "<>", "<", ">", "<=", ">=":
		c := compareVals(a, b)
		switch op {
		case "=":
			return boolVal(c == 0)
		case "<>":
			return boolVal(c != 0)
		case "<":
			return boolVal(c < 0)
		case ">":
			return boolVal(c > 0)
		case "<=":
			return boolVal(c <= 0)
		}
		return boolVal(c >= 0)
	}
	x, ok1 := toNum(a)
	y, ok2 := toNum(b)
	if !ok1 || !ok2 {
		return exprVal{kind: valErr}
	}
	switch op {
	case "+":
		return numVal(x + y)
	case "-":
		return numVal(x - y)
	case "*":
		return numVal(x * y)
	case "/":
		if y == 0 {
			return exprVal{kind: valErr}
		}
		return numVal(x / y)
	case "^":
		return numVal(math.Pow(x, y))
	}
	return exprVal{kind: valErr}
}

// compareVals compares a and b as Excel does: numbers before texts before
// booleans, texts without case, and a blank as 0, "" or FALSE after the
// other value.
func compareVals(a, b exprVal) int {
	if a.kind == valBlank && b.kind == valBlank {
		return 0
	}
	if a.kind == valBlank {
		a = blankAs(b.kind)
	}
	if b.kind == valBlank {
		b = blankAs(a.kind)
	}
	rank := func(v exprVal) int {
		switch v.kind {
		case valText:
			return 1
		case valBool:
			return 2
		}
		return 0
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra - rb
	}
	if a.kind == valText {
		return strings.Compare(strings.ToLower(a.text), strings.ToLower(b.text))
	}
	switch {
	case a.num < b.num:
		return -1
	case a.num > b.num:
		return 1
	}
	return 0
}

// blankAs returns the value that a blank takes beside a value of the kind
// k.
func blankAs(k valKind) exprVal {
	switch k {
	case valText:
		return exprVal{kind: valText}
	case valBool:
		return boolVal(false)
	}
	return exprVal{kind: valNum}
}

// toNum returns v as a number: a blank is 0, a boolean 1 or 0, and a text
// its number, if it is one.
func toNum(v exprVal) (float64, bool) {
	switch v.kind {
	case valBlank:
		return 0, true
	case valNum, valBool:
		return v.num, true
	case valText:
		f, err := strconv.ParseFloat(strings.TrimSpace(v.text), 64)
		return f, err == nil
	}
	return 0, false
}

// toText returns v as a text, as the function TEXT with General gives it.
func toText(v exprVal) string {
	switch v.kind {
	case valNum:
		return strconv.FormatFloat(v.num, 'G', 15, 64)
	case valText:
		return v.text
	case valBool:
		if v.num != 0 {
			return "TRUE"
		}
		return "FALSE"
	}
	return ""
}

// call computes the function of n for the cell at row and col.
func (ev *exprEval) call(n *exprNode, row, col int) exprVal {
	lim := exprFuncs[n.name]
	if len(n.args) < lim[0] || lim[1] >= 0 && len(n.args) > lim[1] {
		return exprVal{kind: valErr}
	}
	arg := func(i int) exprVal { return ev.eval(n.args[i], row, col) }
	num := func(i int) (float64, bool) {
		v := arg(i)
		if v.kind == valErr {
			return 0, false
		}
		return toNum(v)
	}
	text := func(i int) (string, bool) {
		v := arg(i)
		return toText(v), v.kind != valErr
	}
	switch n.name {
	case "ROW", "COLUMN":
		r, c := row, col
		if len(n.args) == 1 {
			a := n.args[0]
			if a.kind != exprRef && a.kind != exprRange {
				return exprVal{kind: valErr}
			}
			r, c = a.ref.at(row, col)
		}
		if n.name == "ROW" {
			return numVal(float64(r + 1))
		}
		return numVal(float64(c + 1))
	case "AND", "OR", "SUM", "MIN", "MAX", "AVERAGE", "COUNT", "COUNTA", "COUNTBLANK":
		return ev.aggregate(n, row, col)
	case "NOT":
		v, ok := num(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		return boolVal(v == 0)
	case "IF":
		c, ok := num(0)
		switch {
		case !ok:
			return exprVal{kind: valErr}
		case c != 0:
			return arg(1)
		case len(n.args) == 3:
			return arg(2)
		}
		return boolVal(false)
	case "ISBLANK":
		return boolVal(arg(0).kind == valBlank)
	case "ISNUMBER":
		return boolVal(arg(0).kind == valNum)
	case "ISTEXT":
		return boolVal(arg(0).kind == valText)
	case "ISERROR":
		return boolVal(arg(0).kind == valErr)
	case "ISEVEN", "ISODD":
		v, ok := num(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		even := math.Mod(math.Trunc(v), 2) == 0
		return boolVal(even == (n.name == "ISEVEN"))
	case "ABS", "INT":
		v, ok := num(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		if n.name == "ABS" {
			return numVal(math.Abs(v))
		}
		return numVal(math.Floor(v))
	case "MOD":
		x, ok1 := num(0)
		d, ok2 := num(1)
		if !ok1 || !ok2 || d == 0 {
			return exprVal{kind: valErr}
		}
		return numVal(x - d*math.Floor(x/d))
	case "ROUND":
		x, ok1 := num(0)
		d, ok2 := num(1)
		if !ok1 || !ok2 || math.Abs(d) > 15 {
			return exprVal{kind: valErr}
		}
		p := math.Pow(10, math.Trunc(d))
		return numVal(math.Round(x*p) / p)
	case "LEN":
		s, ok := text(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		return numVal(float64(utf8.RuneCountInString(s)))
	case "LOWER", "UPPER", "TRIM":
		s, ok := text(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		switch n.name {
		case "LOWER":
			s = strings.ToLower(s)
		case "UPPER":
			s = strings.ToUpper(s)
		default:
			s = strings.Join(strings.Fields(s), " ")
		}
		return exprVal{kind: valText, text: s}
	case "EXACT":
		a, ok1 := text(0)
		b, ok2 := text(1)
		if !ok1 || !ok2 {
			return exprVal{kind: valErr}
		}
		return boolVal(a == b)
	case "LEFT", "RIGHT", "MID":
		s, ok := text(0)
		if !ok {
			return exprVal{kind: valErr}
		}
		r := []rune(s)
		start, count := 0, 1
		switch {
		case n.name == "MID":
			a, ok1 := num(1)
			b, ok2 := num(2)
			if !ok1 || !ok2 || a < 1 || b < 0 {
				return exprVal{kind: valErr}
			}
			start, count = int(min(a-1, float64(len(r)))), int(min(b, float64(len(r))))
		case len(n.args) == 2:
			b, ok := num(1)
			if !ok || b < 0 {
				return exprVal{kind: valErr}
			}
			count = int(min(b, float64(len(r))))
		}
		if n.name == "RIGHT" {
			start = max(0, len(r)-count)
		}
		end := min(len(r), start+count)
		return exprVal{kind: valText, text: string(r[start:end])}
	case "SEARCH", "FIND":
		pat, ok1 := text(0)
		s, ok2 := text(1)
		start := 1.0
		ok3 := true
		if len(n.args) == 3 {
			start, ok3 = num(2)
		}
		if !ok1 || !ok2 || !ok3 {
			return exprVal{kind: valErr}
		}
		p, r := []rune(pat), []rune(s)
		if start < 1 || start > float64(len(r)+1) || len(p)*len(r) > maxExprFind {
			return exprVal{kind: valErr}
		}
		ev.steps -= len(p) * len(r) / 64
		if n.name == "SEARCH" {
			// SEARCH does not tell the cases apart
			for i, c := range p {
				p[i] = unicode.ToLower(c)
			}
			for i, c := range r {
				r[i] = unicode.ToLower(c)
			}
		}
		if i := findText(p, r, int(start)-1, n.name == "SEARCH"); i >= 0 {
			return numVal(float64(i + 1))
		}
		return exprVal{kind: valErr}
	case "YEAR", "MONTH", "DAY", "WEEKDAY":
		v, ok := num(0)
		if !ok || v < 0 || v > 2958465 {
			return exprVal{kind: valErr}
		}
		t := serialDate(v)
		switch n.name {
		case "YEAR":
			return numVal(float64(t.Year()))
		case "MONTH":
			return numVal(float64(t.Month()))
		case "DAY":
			return numVal(float64(t.Day()))
		}
		kind := 1.0
		if len(n.args) == 2 {
			if kind, ok = num(1); !ok {
				return exprVal{kind: valErr}
			}
		}
		d := float64(t.Weekday()) // 0 for Sunday
		switch kind {
		case 1:
			return numVal(d + 1)
		case 2:
			return numVal(math.Mod(d+6, 7) + 1)
		case 3:
			return numVal(math.Mod(d+6, 7))
		}
		return exprVal{kind: valErr}
	}
	return exprVal{kind: valErr}
}

// findText returns the first position of the text p in s from the
// position start, or -1. With wild, as for SEARCH, ? in p matches any
// character, * any characters, and ~ makes the next character plain.
func findText(p, s []rune, start int, wild bool) int {
	if !wild {
		for i := start; i+len(p) <= len(s); i++ {
			if slices.Equal(s[i:i+len(p)], p) {
				return i
			}
		}
		return -1
	}
	// the parts of p between its stars, each a list of characters, with
	// -1 for ?, in one buffer that does not grow
	buf := make([]rune, 0, len(p))
	var parts [][]rune
	first := 0
	for i := 0; i < len(p); i++ {
		switch {
		case p[i] == '~' && i+1 < len(p):
			i++
			buf = append(buf, p[i])
		case p[i] == '?':
			buf = append(buf, -1)
		case p[i] == '*':
			parts = append(parts, buf[first:len(buf):len(buf)])
			first = len(buf)
		default:
			buf = append(buf, p[i])
		}
	}
	parts = append(parts, buf[first:])
	at := func(part []rune, i int) bool {
		if i+len(part) > len(s) {
			return false
		}
		for k, c := range part {
			if c != -1 && c != s[i+k] {
				return false
			}
		}
		return true
	}
	for i := start; i <= len(s); i++ {
		if !at(parts[0], i) {
			continue
		}
		// each next part at its first place: if one is not found, it is
		// not found after a later start either
		end := i + len(parts[0])
		for _, part := range parts[1:] {
			k := end
			for k <= len(s) && !at(part, k) {
				k++
			}
			if k > len(s) {
				return -1
			}
			end = k + len(part)
		}
		return i
	}
	return -1
}

// aggregate computes a function over its arguments and the cells of their
// ranges. The cells of a range count only their numbers and booleans, as
// in Excel, and their texts for COUNTA.
func (ev *exprEval) aggregate(n *exprNode, row, col int) exprVal {
	var (
		count, blanks, all int
		sum                float64
		lo, hi             = math.Inf(1), math.Inf(-1)
		and, or            = true, false
		bad                bool
	)
	add := func(v exprVal, cell bool) {
		switch v.kind {
		case valErr:
			bad = true
			return
		case valBlank:
			blanks++
			return
		}
		all++
		x, ok := v.num, v.kind == valNum || v.kind == valBool
		if !cell && v.kind == valText {
			x, ok = toNum(v)
			if !ok && (n.name == "AND" || n.name == "OR" || n.name == "SUM") {
				bad = true
			}
		}
		if !ok || (cell && v.kind == valBool && n.name != "AND" && n.name != "OR") {
			return
		}
		count++
		sum += x
		lo, hi = min(lo, x), max(hi, x)
		and = and && x != 0
		or = or || x != 0
	}
	for _, a := range n.args {
		if !ev.each(a, row, col, add) {
			return exprVal{kind: valErr}
		}
	}
	switch n.name {
	case "COUNT":
		return numVal(float64(count))
	case "COUNTA":
		return numVal(float64(all))
	case "COUNTBLANK":
		return numVal(float64(blanks))
	}
	if bad {
		return exprVal{kind: valErr}
	}
	switch n.name {
	case "AND", "OR":
		if count == 0 {
			return exprVal{kind: valErr}
		}
		if n.name == "AND" {
			return boolVal(and)
		}
		return boolVal(or)
	case "SUM":
		return numVal(sum)
	case "AVERAGE":
		if count == 0 {
			return exprVal{kind: valErr}
		}
		return numVal(sum / float64(count))
	case "MIN", "MAX":
		if count == 0 {
			return numVal(0)
		}
		if n.name == "MIN" {
			return numVal(lo)
		}
		return numVal(hi)
	}
	return exprVal{kind: valErr}
}

// serialDate returns the date of the serial number v of the date system of
// 1900, in which Excel counts the day 29 February 1900 that did not
// exist.
func serialDate(v float64) time.Time {
	days := int(math.Floor(v))
	if days < 60 {
		days++
	}
	return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
}
