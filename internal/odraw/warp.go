package odraw

import (
	"math"

	"github.com/xo/ivy/internal/drawingml"
)

// This file bends the text of WordArt onto the shape of its type of text
// effect (MS-ODRAW 2.4.24, the types 137 to 175). The types have the shapes
// of the text warps of ECMA-376, such as textArchUp and textWave1, and the
// adjust values of the shape change them, as LibreOffice draws them. The
// warps are the preset text warps of internal/drawingml. The rings, the
// curves and the two mixes of inflate and deflate run between the curves
// of their preset text warps of ECMA-376, as PowerPoint draws
// textRingInside and textRingOutside on page 2 of
// libreoffice/pptx/tdf114848.pptx. The package draws the buttons as plain
// text.

// The types of text effects of MS-ODRAW 2.4.24 that the package bends.
const (
	sptTextStop                  = 137
	sptTextTriangle              = 138
	sptTextTriangleInverted      = 139
	sptTextChevron               = 140
	sptTextChevronInverted       = 141
	sptTextRingInside            = 142
	sptTextRingOutside           = 143
	sptTextArchUpCurve           = 144
	sptTextArchDownCurve         = 145
	sptTextCircleCurve           = 146
	sptTextArchUpPour            = 148
	sptTextArchDownPour          = 149
	sptTextCirclePour            = 150
	sptTextCurveUp               = 152
	sptTextCurveDown             = 153
	sptTextCascadeUp             = 154
	sptTextCascadeDown           = 155
	sptTextWave1                 = 156
	sptTextWave2                 = 157
	sptTextWave3                 = 158
	sptTextWave4                 = 159
	sptTextInflate               = 160
	sptTextDeflate               = 161
	sptTextInflateBottom         = 162
	sptTextDeflateBottom         = 163
	sptTextInflateTop            = 164
	sptTextDeflateTop            = 165
	sptTextDeflateInflate        = 166
	sptTextDeflateInflateDeflate = 167
	sptTextFadeRight             = 168
	sptTextFadeLeft              = 169
	sptTextFadeUp                = 170
	sptTextFadeDown              = 171
	sptTextSlantUp               = 172
	sptTextSlantDown             = 173
	sptTextCanUp                 = 174
	sptTextCanDown               = 175
)

// envelopeNames maps the types of text effects whose text runs between the
// curves of a preset text warp of ECMA-376 onto that warp. The warp takes
// the default adjust values of presetTextWarpDefinitions.xml, because no
// file of the corpus shows how PowerPoint maps the adjust values of these
// types onto those of the warps.
var envelopeNames = map[int]string{
	sptTextRingInside:            "textRingInside",
	sptTextRingOutside:           "textRingOutside",
	sptTextCurveUp:               "textCurveUp",
	sptTextCurveDown:             "textCurveDown",
	sptTextDeflateInflate:        "textDeflateInflate",
	sptTextDeflateInflateDeflate: "textDeflateInflateDeflate",
}

// warpDefaults holds the defaults of the adjust values of the types of
// text effects that the package bends. Most of them are a y of the
// geometry, from 0 to 21600. The first value of an arch is an angle in
// 16.16 bits, and the second value of a pour is the inner radius of its
// band, from 0 to 10800. The second value of a wave, its shift, is left out.
var warpDefaults = map[int][]float64{
	sptTextStop:             {2700},
	sptTextTriangle:         {10800},
	sptTextTriangleInverted: {10800},
	sptTextChevron:          {5400},
	sptTextChevronInverted:  {16200},
	sptTextArchUpCurve:      {180 * fixedDegree},
	sptTextArchDownCurve:    {0},
	sptTextCircleCurve:      {-179 * fixedDegree},
	sptTextArchUpPour:       {180 * fixedDegree, 5400},
	sptTextArchDownPour:     {0, 5400},
	sptTextCirclePour:       {-179 * fixedDegree, 5400},
	sptTextCascadeUp:        {9600},
	sptTextCascadeDown:      {9600},
	sptTextWave1:            {1404},
	sptTextWave2:            {1404},
	sptTextWave3:            {1404},
	sptTextWave4:            {1404},
	sptTextInflate:          {2945},
	sptTextDeflate:          {8100},
	sptTextInflateBottom:    {14941},
	sptTextDeflateBottom:    {11475},
	sptTextInflateTop:       {6556},
	sptTextDeflateTop:       {10125},
	sptTextFadeRight:        {7200},
	sptTextFadeLeft:         {7200},
	sptTextFadeUp:           {7200},
	sptTextFadeDown:         {7200},
	sptTextSlantUp:          {12000},
	sptTextSlantDown:        {12000},
	sptTextCanUp:            {18514},
	sptTextCanDown:          {3086},
}

// warpValues returns the adjust values of the type of text effect typ with
// the properties c, or nil for a type that the package does not bend. A
// value that is not an angle is a share of the side of the geometry, and
// it is between 0 and 1.
func warpValues(typ int, c Chain) []float64 {
	defs, ok := warpDefaults[typ]
	if !ok {
		return nil
	}
	a := make([]float64, len(defs))
	for i, def := range defs {
		a[i] = def
		if v, ok := c.Get(PropAdjust1 + uint16(i)); ok {
			a[i] = float64(int32(v))
		}
		if i > 0 || !isArch(typ) {
			a[i] = min(max(a[i]/geoSize, 0), 1)
		}
	}
	return a
}

// isArch reports whether the type of text effect typ puts its text along
// an arc, whose first adjust value is an angle.
func isArch(typ int) bool {
	return typ >= sptTextArchUpCurve && typ <= sptTextCirclePour && typ != 147
}

// warpNames maps the types of text effects onto the preset text warps of
// ECMA-376 that have their shapes.
var warpNames = map[int]string{
	sptTextStop:             "textStop",
	sptTextTriangle:         "textTriangle",
	sptTextTriangleInverted: "textTriangleInverted",
	sptTextChevron:          "textChevron",
	sptTextChevronInverted:  "textChevronInverted",
	sptTextArchUpCurve:      "textArchUp",
	sptTextArchDownCurve:    "textArchDown",
	sptTextCircleCurve:      "textCircle",
	sptTextArchUpPour:       "textArchUpPour",
	sptTextArchDownPour:     "textArchDownPour",
	sptTextCirclePour:       "textCirclePour",
	sptTextCascadeUp:        "textCascadeUp",
	sptTextCascadeDown:      "textCascadeDown",
	sptTextWave1:            "textWave1",
	sptTextWave2:            "textWave2",
	sptTextWave3:            "textDoubleWave1",
	sptTextWave4:            "textWave4",
	sptTextInflate:          "textInflate",
	sptTextDeflate:          "textDeflate",
	sptTextInflateBottom:    "textInflateBottom",
	sptTextDeflateBottom:    "textDeflateBottom",
	sptTextInflateTop:       "textInflateTop",
	sptTextDeflateTop:       "textDeflateTop",
	sptTextFadeRight:        "textFadeRight",
	sptTextFadeLeft:         "textFadeLeft",
	sptTextFadeUp:           "textFadeUp",
	sptTextFadeDown:         "textFadeDown",
	sptTextSlantUp:          "textSlantUp",
	sptTextSlantDown:        "textSlantDown",
	sptTextCanUp:            "textCanUp",
	sptTextCanDown:          "textCanDown",
}

// warpOf returns the warp of the type of text effect typ with the
// properties c, in a box of w by h points, for a text whose height is
// aspect times its width, or nil for a type that draws its text plain.
func warpOf(typ int, c Chain, aspect, w, h float64) drawingml.Warp {
	if name, ok := envelopeNames[typ]; ok {
		return drawingml.PresetEnvelope(name, [2]float64{math.NaN(), math.NaN()}, w, h)
	}
	v := warpValues(typ, c)
	if v == nil {
		return nil
	}
	if isArch(typ) {
		v[0] /= fixedDegree
	}
	return drawingml.TextWarpOf(warpNames[typ], v, aspect, w, h)
}
