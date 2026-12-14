package odraw

import (
	"math"
)

// PropGuides is pGuides, the formulas of the custom geometry of a shape
// (MS-ODRAW 2.3.6.26).
const PropGuides = 0x0156

// maxGuides is the most formulas that pGuides can hold (MS-ODRAW
// 2.3.6.27).
const maxGuides = 128

// The formulas of an SG record (MS-ODRAW 2.2.58).
const (
	sgfSum = iota
	sgfProduct
	sgfMid
	sgfAbsolute
	sgfMin
	sgfMax
	sgfIf
	sgfMod
	sgfATan2
	sgfSin
	sgfCos
	sgfCosATan2
	sgfSinATan2
	sgfSqrt
	sgfSumAngle
	sgfEllipse
	sgfTan
)

// The flags of an SG record that make a parameter a reference to a
// property or to another formula.
const (
	sgCalculated1 = 0x2000
	sgCalculated2 = 0x4000
	sgCalculated3 = 0x8000
)

// guideRef is the first coordinate of a vertex that takes the value of a
// formula: the coordinates from 0x80000000 to 0x8000007F give the formula
// of their low 7 bits (MS-ODRAW 2.3.6.7).
const guideRef = 0x80000000

// guides returns the values of the formulas of pGuides of the properties
// c, in the space of the geometry of a shape of w by h points. A formula
// that cannot be computed, such as a division by zero, gives 0.
func guides(c Chain, w, h float64) []float64 {
	elems := Array(c.Complex(PropGuides), 8)
	if len(elems) == 0 {
		return nil
	}
	elems = elems[:min(len(elems), maxGuides)]
	left := float64(int32(c.Value(PropGeoLeft, 0)))
	top := float64(int32(c.Value(PropGeoTop, 0)))
	right := float64(int32(c.Value(PropGeoRight, geoSize)))
	bottom := float64(int32(c.Value(PropGeoBottom, geoSize)))
	vals := make([]float64, 0, len(elems))
	// param returns the value of a parameter: a constant of 16 bits, or the
	// property or the formula that it names
	param := func(v uint16, calculated bool) float64 {
		if !calculated {
			return float64(v)
		}
		switch {
		case v == 0x0140:
			return (left + right) / 2
		case v == 0x0141:
			return (top + bottom) / 2
		case v == 0x0142:
			return right - left
		case v == 0x0143:
			return bottom - top
		case v >= PropAdjust1 && v <= PropAdjust1+7, v == 0x0153, v == 0x0154:
			return float64(int32(c.Value(v, 0)))
		case v == 0x01FC:
			// the bit fLine of the line style
			if c.Flag(PropLineBools, LineLine, LineUseLine, true) {
				return 1
			}
			return 0
		case v >= 0x0400 && v < 0x0400+maxGuides:
			if i := int(v - 0x0400); i < len(vals) {
				return vals[i]
			}
			return 0
		case v == 0x04F7:
			return pixels(float64(c.Value(PropLineWidth, 9525)) / EMUPerPoint)
		case v == 0x04F8:
			return pixels(w)
		case v == 0x04F9:
			return pixels(h)
		case v == 0x04FC:
			return w * EMUPerPoint
		case v == 0x04FD:
			return h * EMUPerPoint
		case v == 0x04FE:
			return w * EMUPerPoint / 2
		case v == 0x04FF:
			return h * EMUPerPoint / 2
		}
		return 0
	}
	for _, e := range elems {
		flags := le.Uint16(e)
		p1 := param(le.Uint16(e[2:]), flags&sgCalculated1 != 0)
		p2 := param(le.Uint16(e[4:]), flags&sgCalculated2 != 0)
		p3 := param(le.Uint16(e[6:]), flags&sgCalculated3 != 0)
		v := formula(int(flags&0x1FFF), p1, p2, p3)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		vals = append(vals, v)
	}
	return vals
}

// formula returns the value of the formula sgf of an SG record with the
// parameters p1, p2 and p3. The angles are in degrees of 16.16 bits.
func formula(sgf int, p1, p2, p3 float64) float64 {
	const fixed = 65536
	rad := func(v float64) float64 { return v / fixed * math.Pi / 180 }
	switch sgf {
	case sgfSum:
		return p1 + p2 - p3
	case sgfProduct:
		if p3 == 0 {
			return 0
		}
		return p1 * p2 / p3
	case sgfMid:
		return (p1 + p2) / 2
	case sgfAbsolute:
		return math.Abs(p1)
	case sgfMin:
		return min(p1, p2)
	case sgfMax:
		return max(p1, p2)
	case sgfIf:
		if p1 > 0 {
			return p2
		}
		return p3
	case sgfMod:
		return math.Sqrt(p1*p1 + p2*p2 + p3*p3)
	case sgfATan2:
		return math.Atan2(p2, p1) * 180 / math.Pi * fixed
	case sgfSin:
		return p1 * math.Sin(rad(p2))
	case sgfCos:
		return p1 * math.Cos(rad(p2))
	case sgfCosATan2:
		return p1 * math.Cos(math.Atan2(p3, p2))
	case sgfSinATan2:
		return p1 * math.Sin(math.Atan2(p3, p2))
	case sgfSqrt:
		return math.Sqrt(max(p1, 0))
	case sgfSumAngle:
		return p1 + p2*fixed + p3*fixed
	case sgfEllipse:
		if p2 == 0 {
			return 0
		}
		r := p1 / p2
		return p3 * math.Sqrt(max(1-r*r, 0))
	case sgfTan:
		return p1 * math.Tan(rad(p2))
	}
	return 0
}

// pixels returns the length v in points in pixels of 96 per inch.
func pixels(v float64) float64 {
	return v * 96 / 72
}
