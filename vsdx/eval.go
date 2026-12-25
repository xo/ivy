package vsdx

import (
	"math"
	"strconv"
	"strings"

	"github.com/xo/ivy/internal/drawingml"
)

// eval computes a formula of a cell that gives a number: numbers with
// their units, the cells of the shape by their names, the cells of the
// sections User, Property, Geometry, Connection, Control and Scratch, the
// cells of other shapes (Sheet.5!Width), the operators of arithmetic and
// of comparison, parentheses, and the functions of evalFuncs, such as IF,
// MIN and GUARD. lookup returns the value of a cell by its reference, such
// as "Width", "User.Base" or "Sheet.5!Height". eval returns false for any
// other formula, such as one that gives a string, and the package then
// draws with the value of the cell. A color is a number, as colorNum gives
// it.
func eval(f string, lookup func(name string) (float64, bool)) (float64, bool) {
	return evalWith(f, lookup, nil)
}

// evalWith computes a formula as eval does, with the theme of env for the
// functions THEMEVAL and ISTHEMED, and its palette for the colors of the
// color table. env can be nil.
func evalWith(f string, lookup func(name string) (float64, bool), env *evalEnv) (float64, bool) {
	p := &evaluator{s: f, lookup: lookup, env: env}
	v, ok := p.compare(0)
	p.space()
	if !ok || p.i != len(p.s) || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// maxEvalDepth is the depth of the parentheses and of the calls that eval
// follows.
const maxEvalDepth = 16

// evaluator is the state of eval.
type evaluator struct {
	s      string
	i      int
	lookup func(name string) (float64, bool)
	env    *evalEnv
}

// evalEnv is the theme and the palette of a formula of a cell.
type evalEnv struct {
	// theme returns the value of the theme with the name of THEMEVAL, such
	// as "FillColor", or the value of the theme for the cell of the formula
	// for "". It returns false when the theme does not give the value.
	theme func(name string) (float64, bool)
	// themed reports a shape that has a theme, for ISTHEMED.
	themed bool
	// palette returns the color of the color table with the index.
	palette func(i int) (drawingml.RGBA, bool)
}

// colorBase marks a color in a formula: the color 0xRRGGBB is the number
// colorBase plus 0xRRGGBB. A sum of a color and 0, such as the sums of
// SETATREF and a color of Visio, then keeps the color.
const colorBase = 1 << 40

// colorNum returns the number of the color c in a formula.
func colorNum(c drawingml.RGBA) float64 {
	b := func(v float64) int {
		return int(math.Round(min(max(v, 0), 1) * 255))
	}
	return colorBase + float64(b(c.R)<<16|b(c.G)<<8|b(c.B))
}

// numColor returns the color of a number that colorNum gives, or false.
func numColor(v float64) (drawingml.RGBA, bool) {
	if v < colorBase || v >= colorBase+1<<24 || v != math.Trunc(v) {
		return drawingml.RGBA{}, false
	}
	n := int(v - colorBase)
	return hex(uint32(n)), true
}

// formatValue returns the text of the value of a formula: "#RRGGBB" for a
// color, and the number for any other value.
func formatValue(v float64) string {
	if _, ok := numColor(v); ok {
		return "#" + strconv.FormatInt(int64(v-colorBase)|1<<24, 16)[1:]
	}
	return formatNum(v)
}

// space skips the spaces.
func (p *evaluator) space() {
	for p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
}

// compare reads a comparison of two sums, or a sum. A comparison gives 1
// when it is true, and 0 when it is false.
func (p *evaluator) compare(depth int) (float64, bool) {
	v, ok := p.sum(depth)
	if !ok {
		return 0, false
	}
	p.space()
	var op string
	for _, o := range [...]string{"<=", ">=", "<>", "=", "<", ">"} {
		if strings.HasPrefix(p.s[p.i:], o) {
			op = o
			break
		}
	}
	if op == "" {
		return v, true
	}
	p.i += len(op)
	w, ok := p.sum(depth)
	if !ok {
		return 0, false
	}
	var r bool
	switch op {
	case "<=":
		r = v <= w
	case ">=":
		r = v >= w
	case "<>":
		r = v != w
	case "=":
		r = v == w
	case "<":
		r = v < w
	case ">":
		r = v > w
	}
	return boolNum(r), true
}

// boolNum returns 1 for true and 0 for false.
func boolNum(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// sum reads a sum of products.
func (p *evaluator) sum(depth int) (float64, bool) {
	v, ok := p.product(depth)
	if !ok {
		return 0, false
	}
	for {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '+' && p.s[p.i] != '-' {
			return v, true
		}
		op := p.s[p.i]
		p.i++
		w, ok := p.product(depth)
		if !ok {
			return 0, false
		}
		if op == '+' {
			v += w
		} else {
			v -= w
		}
	}
}

// product reads a product of powers.
func (p *evaluator) product(depth int) (float64, bool) {
	v, ok := p.power(depth)
	if !ok {
		return 0, false
	}
	for {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '*' && p.s[p.i] != '/' {
			return v, true
		}
		op := p.s[p.i]
		p.i++
		w, ok := p.power(depth)
		if !ok {
			return 0, false
		}
		if op == '*' {
			v *= w
		} else {
			if w == 0 {
				return 0, false
			}
			v /= w
		}
	}
}

// power reads a factor, raised to the power of another factor with ^.
func (p *evaluator) power(depth int) (float64, bool) {
	v, ok := p.factor(depth)
	if !ok {
		return 0, false
	}
	p.space()
	if p.i < len(p.s) && p.s[p.i] == '^' {
		p.i++
		w, ok := p.factor(depth + 1)
		if !ok {
			return 0, false
		}
		v = math.Pow(v, w)
	}
	return v, true
}

// factor reads a number with its unit, a reference to a cell, a call of a
// function, a sign or an expression in parentheses.
func (p *evaluator) factor(depth int) (float64, bool) {
	p.space()
	if p.i >= len(p.s) || depth > maxEvalDepth {
		return 0, false
	}
	switch c := p.s[p.i]; {
	case c == '-' || c == '+':
		p.i++
		v, ok := p.factor(depth + 1)
		if c == '-' {
			v = -v
		}
		return v, ok
	case c == '(':
		p.i++
		v, ok := p.compare(depth + 1)
		p.space()
		if !ok || p.i >= len(p.s) || p.s[p.i] != ')' {
			return 0, false
		}
		p.i++
		return v, true
	case c >= '0' && c <= '9' || c == '.':
		return p.number()
	}
	start := p.i
	for p.i < len(p.s) && isNameByte(p.s[p.i]) {
		p.i++
	}
	name := p.s[start:p.i]
	p.space()
	if name == "" {
		return 0, false
	}
	if p.i < len(p.s) && p.s[p.i] == '(' {
		return p.call(strings.ToUpper(name), depth)
	}
	switch strings.ToUpper(name) {
	case "TRUE":
		return 1, true
	case "FALSE":
		return 0, true
	case "PI":
		return math.Pi, true
	}
	return p.lookup(name)
}

// number reads a number, and its unit when it has one, such as "2 in" or
// "1.5DL". A length takes inches, the unit of the values of the cells, and
// an angle takes radians.
func (p *evaluator) number() (float64, bool) {
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.' ||
		(p.s[p.i] == 'E' || p.s[p.i] == 'e') && p.i+1 < len(p.s) && (p.s[p.i+1] >= '0' && p.s[p.i+1] <= '9' || p.s[p.i+1] == '-' || p.s[p.i+1] == '+') ||
		(p.s[p.i] == '-' || p.s[p.i] == '+') && p.i > start && (p.s[p.i-1] == 'E' || p.s[p.i-1] == 'e')) {
		p.i++
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		return 0, false
	}
	j := p.i
	for j < len(p.s) && p.s[j] == ' ' {
		j++
	}
	k := j
	for k < len(p.s) && (p.s[k] >= 'a' && p.s[k] <= 'z' || p.s[k] >= 'A' && p.s[k] <= 'Z' || p.s[k] == '%' || p.s[k] == '"') {
		k++
	}
	if k == j {
		return v, true
	}
	scale, ok := units[strings.ToUpper(p.s[j:k])]
	if !ok {
		return 0, false
	}
	p.i = k
	return v * scale, true
}

// units maps the units of the numbers of a formula to the factor that
// gives inches for a length, or radians for an angle. The units of the
// drawing (DL, DP, DT) and of the angles (DA) are the units of the values.
var units = map[string]float64{
	"IN": 1, "INCH": 1, "INCHES": 1, `"`: 1, "FT": 12, "FEET": 12,
	"MM": 1 / 25.4, "CM": 1 / 2.54, "M": 1 / 0.0254,
	"PT": 1.0 / 72, "P": 1.0 / 6,
	"DL": 1, "DP": 1, "DT": 1, "DA": 1,
	"DEG": math.Pi / 180, "RAD": 1,
	"%": 0.01,
}

// evalFuncs are the functions of the ShapeSheet that eval computes, by the
// number of their arguments: -1 for any number.
var evalFuncs = map[string]int{
	"IF": 3, "AND": -1, "OR": -1, "NOT": 1, "MIN": -1, "MAX": -1,
	"ABS": 1, "SQRT": 1, "INT": 1, "TRUNC": 1, "ROUND": 2, "SIGN": 1,
	"GUARD": 1, "SIN": 1, "COS": 1, "TAN": 1, "ATAN2": 2, "MODULUS": 2,
	"THEMEGUARD": 1, "ISTHEMED": 0, "LUM": 1, "LUMDIFF": 2, "SHADE": 2,
	"TINT": 2, "HUE": 1, "SAT": 1, "HSL": 3,
}

// call reads the arguments of the function name, and computes it. IF
// computes only the argument that it gives.
func (p *evaluator) call(name string, depth int) (float64, bool) {
	n, ok := evalFuncs[name]
	if !ok && name != "THEMEVAL" || depth >= maxEvalDepth {
		return 0, false
	}
	p.i++ // (
	switch name {
	case "IF":
		return p.callIf(depth)
	case "THEMEVAL":
		return p.callThemeVal(depth)
	}
	var args []float64
	p.space()
	if p.i < len(p.s) && p.s[p.i] == ')' {
		p.i++
	} else {
		for {
			v, ok := p.compare(depth + 1)
			if !ok || len(args) >= 64 {
				return 0, false
			}
			args = append(args, v)
			p.space()
			if p.i >= len(p.s) {
				return 0, false
			}
			if p.s[p.i] == ')' {
				p.i++
				break
			}
			if p.s[p.i] != ',' {
				return 0, false
			}
			p.i++
		}
	}
	if n >= 0 && len(args) != n || n < 0 && len(args) == 0 {
		return 0, false
	}
	if v, ok, color := p.colorFunc(name, args); color {
		return v, ok
	}
	switch name {
	case "AND":
		r := true
		for _, a := range args {
			r = r && a != 0
		}
		return boolNum(r), true
	case "OR":
		r := false
		for _, a := range args {
			r = r || a != 0
		}
		return boolNum(r), true
	case "NOT":
		return boolNum(args[0] == 0), true
	case "MIN":
		v := args[0]
		for _, a := range args[1:] {
			v = math.Min(v, a)
		}
		return v, true
	case "MAX":
		v := args[0]
		for _, a := range args[1:] {
			v = math.Max(v, a)
		}
		return v, true
	case "ABS":
		return math.Abs(args[0]), true
	case "SQRT":
		return math.Sqrt(args[0]), args[0] >= 0
	case "INT":
		return math.Floor(args[0]), true
	case "TRUNC":
		return math.Trunc(args[0]), true
	case "ROUND":
		k := math.Pow(10, math.Round(args[1]))
		return math.Round(args[0]*k) / k, k != 0 && !math.IsInf(k, 0)
	case "SIGN":
		return boolNum(args[0] > 0) - boolNum(args[0] < 0), true
	case "GUARD", "THEMEGUARD":
		return args[0], true
	case "ISTHEMED":
		return boolNum(p.env != nil && p.env.themed), true
	case "SIN":
		return math.Sin(args[0]), true
	case "COS":
		return math.Cos(args[0]), true
	case "TAN":
		return math.Tan(args[0]), true
	case "ATAN2":
		return math.Atan2(args[0], args[1]), true
	case "MODULUS":
		if args[1] == 0 {
			return 0, false
		}
		return args[0] - args[1]*math.Floor(args[0]/args[1]), true
	}
	return 0, false
}

// callIf reads the condition and the two values of IF, after its
// parenthesis, and computes the value that the condition gives. It reads
// the other value without its references.
func (p *evaluator) callIf(depth int) (float64, bool) {
	cond, ok := p.compare(depth + 1)
	if !ok || !p.comma() {
		return 0, false
	}
	var v float64
	for i := range 2 {
		if (i == 0) == (cond != 0) {
			if v, ok = p.compare(depth + 1); !ok {
				return 0, false
			}
		} else if !p.skip() {
			return 0, false
		}
		if i == 0 && !p.comma() {
			return 0, false
		}
	}
	p.space()
	if p.i >= len(p.s) || p.s[p.i] != ')' {
		return 0, false
	}
	p.i++
	return v, true
}

// callThemeVal reads the arguments of THEMEVAL, after its parenthesis: no
// argument, or the name of a value of the theme, such as "FillColor", and
// a default value. It returns the value of the theme, or the default when
// the theme does not give it.
func (p *evaluator) callThemeVal(depth int) (float64, bool) {
	name := ""
	p.space()
	if p.i < len(p.s) && p.s[p.i] == '"' {
		j := strings.IndexByte(p.s[p.i+1:], '"')
		if j < 0 {
			return 0, false
		}
		name = p.s[p.i+1 : p.i+1+j]
		p.i += j + 2
	}
	def, hasDef := 0.0, false
	p.space()
	if name != "" && p.i < len(p.s) && p.s[p.i] == ',' {
		p.i++
		var ok bool
		if def, ok = p.compare(depth + 1); !ok {
			return 0, false
		}
		hasDef = true
		p.space()
	}
	if p.i >= len(p.s) || p.s[p.i] != ')' {
		return 0, false
	}
	p.i++
	if p.env != nil && p.env.theme != nil {
		if v, ok := p.env.theme(name); ok {
			return v, true
		}
	}
	return def, hasDef
}

// colorFunc computes the functions of the colors: LUM, LUMDIFF, SHADE,
// TINT, HUE, SAT and HSL. The values of HUE, SAT and LUM go from 0 to 240,
// as in the color dialog of Windows, and shade gives the rules of SHADE and
// TINT. color is false for any other function.
func (p *evaluator) colorFunc(name string, args []float64) (v float64, ok, color bool) {
	switch name {
	case "LUM", "HUE", "SAT":
		c, ok := p.color(args[0])
		h, l, s := rgbToHLS(c)
		v := map[string]int{"LUM": l, "HUE": h, "SAT": s}[name]
		return float64(v), ok, true
	case "LUMDIFF":
		c1, ok1 := p.color(args[0])
		c2, ok2 := p.color(args[1])
		_, l1, _ := rgbToHLS(c1)
		_, l2, _ := rgbToHLS(c2)
		return float64(l1 - l2), ok1 && ok2, true
	case "SHADE", "TINT":
		c, ok := p.color(args[0])
		if !ok {
			return 0, false, true
		}
		return colorNum(shade(c, args[1], name == "TINT")), true, true
	case "HSL":
		// the luminance goes down to the whole number below it
		h, s, l := math.Round(args[0]), math.Round(args[1]), math.Trunc(args[2])
		if !(math.Abs(h) <= 1<<20 && math.Abs(s) <= 1<<20 && math.Abs(l) <= 1<<20) {
			return 0, false, true
		}
		return colorNum(hlsToRGB(int(h), int(l), int(s))), true, true
	}
	return 0, false, false
}

// color returns the color of a value of a formula: a color of colorNum, or
// an index of the color table.
func (p *evaluator) color(v float64) (drawingml.RGBA, bool) {
	if c, ok := numColor(v); ok {
		return c, true
	}
	if p.env == nil || p.env.palette == nil || v != math.Trunc(v) || v < 0 || v > math.MaxInt16 {
		return drawingml.RGBA{}, false
	}
	return p.env.palette(int(v))
}

// hlsMax is the largest hue, luminance and saturation of the color dialog
// of Windows.
const hlsMax = 240

// rgbToHLS returns the hue, the luminance and the saturation of c, from 0
// to 240, in the whole numbers of ColorRGBToHLS of Windows. The hue of a
// gray is 0, as HUE gives it in Visio.
func rgbToHLS(c drawingml.RGBA) (h, l, s int) {
	b := func(v float64) int {
		return int(math.Round(min(max(v, 0), 1) * 255))
	}
	r, g, bl := b(c.R), b(c.G), b(c.B)
	hi, lo := max(r, g, bl), min(r, g, bl)
	l = ((hi+lo)*hlsMax + 255) / (2 * 255)
	if hi == lo {
		return 0, l, 0
	}
	d := hi - lo
	if l <= hlsMax/2 {
		s = (d*hlsMax + (hi+lo)/2) / (hi + lo)
	} else {
		s = (d*hlsMax + (2*255-hi-lo)/2) / (2*255 - hi - lo)
	}
	dist := func(v int) int {
		return ((hi-v)*(hlsMax/6) + d/2) / d
	}
	switch hi {
	case r:
		h = dist(bl) - dist(g)
	case g:
		h = hlsMax/3 + dist(r) - dist(bl)
	default:
		h = 2*hlsMax/3 + dist(g) - dist(r)
	}
	if h < 0 {
		h += hlsMax
	}
	if h > hlsMax {
		h -= hlsMax
	}
	return h, l, s
}

// hlsToRGB returns the color of the hue, the luminance and the saturation,
// from 0 to 240, in the whole numbers of ColorHLSToRGB of Windows. The 280
// colors of SHADE, TINT and HSL that Visio gave in the probes of round 25
// follow it.
func hlsToRGB(h, l, s int) drawingml.RGBA {
	h %= hlsMax
	if h < 0 {
		h += hlsMax
	}
	l = min(max(l, 0), hlsMax)
	s = min(max(s, 0), hlsMax)
	unit := func(v int) float64 {
		return float64(min(max((v*255+hlsMax/2)/hlsMax, 0), 255)) / 255
	}
	if s == 0 {
		v := unit(l)
		return drawingml.RGBA{R: v, G: v, B: v, A: 1}
	}
	var m2 int
	if l <= hlsMax/2 {
		m2 = (l*(hlsMax+s) + hlsMax/2) / hlsMax
	} else {
		m2 = l + s - (l*s+hlsMax/2)/hlsMax
	}
	m1 := 2*l - m2
	channel := func(h int) float64 {
		if h < 0 {
			h += hlsMax
		}
		if h > hlsMax {
			h -= hlsMax
		}
		v := m1
		switch {
		case h < hlsMax/6:
			v = m1 + ((m2-m1)*h+hlsMax/12)/(hlsMax/6)
		case h < hlsMax/2:
			v = m2
		case h < hlsMax*2/3:
			v = m1 + ((m2-m1)*(hlsMax*2/3-h)+hlsMax/12)/(hlsMax/6)
		}
		return unit(v)
	}
	return drawingml.RGBA{R: channel(h + hlsMax/3), G: channel(h), B: channel(h - hlsMax/3), A: 1}
}

// shade returns the color c with its luminance moved by the amount: down
// for SHADE, and up for TINT. SHADE takes the amount from a luminance of 100
// or more, and the part amount/100 of a lower luminance. TINT adds the
// amount to a luminance of 140 or less, and the part amount/100 of the
// distance to white above it. A negative amount moves the other way. The
// part is truncated to a whole number, as in Visio.
func shade(c drawingml.RGBA, amount float64, tint bool) drawingml.RGBA {
	h, l, s := rgbToHLS(c)
	if math.IsNaN(amount) {
		amount = 0
	}
	amount = min(max(amount, -1000), 1000)
	if amount < 0 {
		amount, tint = -amount, !tint
	}
	if tint {
		l += int(amount * float64(min(hlsMax-l, 100)) / 100)
	} else {
		l -= int(amount * float64(min(l, 100)) / 100)
	}
	return hlsToRGB(h, l, s)
}

// comma reads a comma between two arguments.
func (p *evaluator) comma() bool {
	p.space()
	if p.i >= len(p.s) || p.s[p.i] != ',' {
		return false
	}
	p.i++
	return true
}

// skip moves past an argument that eval does not compute: to the next
// comma or closing parenthesis outside parentheses and strings.
func (p *evaluator) skip() bool {
	level := 0
	start := p.i
	for ; p.i < len(p.s); p.i++ {
		switch p.s[p.i] {
		case '"':
			j := strings.IndexByte(p.s[p.i+1:], '"')
			if j < 0 {
				return false
			}
			p.i += j + 1
		case '(':
			level++
		case ')':
			if level == 0 {
				return p.i > start
			}
			level--
		case ',':
			if level == 0 {
				return p.i > start
			}
		}
	}
	return false
}

// isNameByte reports whether c can be part of a name of a formula, such
// as "Sheet.5!User.Base".
func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '!'
}
