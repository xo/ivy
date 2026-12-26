// This file is not in github.com/mgilbir/gowemf. ivy added it to its copy
// (internal/gowemf/README.md, change 23).

package gowemf

import "math"

// The line caps of MS-EMFPLUS 2.1.1.17 that the specification does not
// size: the triangle and the square, round, diamond and arrow anchors.
// GDI+ draws them as filled shapes at the ends of the figure, which grow
// with the width of the pen. The sizes come from the picture that GDI+ draws
// of emf/testdata/emfplus-caps.emf, with pens 4 and 12 pixels wide. The
// pictures of the anchors at widths 1, 2, 3, 4, 6 and 8 pixels, drawn at 384
// dpi in round 25, and at widths of 3 to 40 pixels, drawn at 96 dpi in round
// 27, give the same sizes at each width. In round 27, GDI+ drew the anchors
// of a pen of 0.5, 1 and 1.5 device pixels as on a pen of 2 device pixels,
// and ivy draws them so with the device pixels of the metafile (change
// 29). Otherwise ivy sizes them by the width of the pen:
//
//   - the triangle has the end of the line as its base, and its apex half
//     a width out;
//   - the round anchor is a circle of a radius of one width, centered on the
//     end point;
//   - the diamond anchor has the end point as its center, and its corners
//     one width away along the line and across it;
//   - the square anchor is that diamond turned by 45 degrees, with sides
//     along the line: its side is the width times the square root of 2.
//     MS-EMFPLUS gives it the width of the line as its side;
//   - the arrow anchor is a triangle of sides of two widths, with its apex
//     at the end point. The line ends half a width past its base, under
//     the arrow, so that no seam shows between them.
const (
	plusCapTriangle      = 0x03
	plusCapSquareAnchor  = 0x11
	plusCapRoundAnchor   = 0x12
	plusCapDiamondAnchor = 0x13
	plusCapArrowAnchor   = 0x14
)

// arrowAnchorHeight is the height of the arrow anchor in widths of the pen,
// and arrowAnchorInset the length by which it shortens the line.
var (
	arrowAnchorHeight = math.Sqrt(3)
	arrowAnchorInset  = arrowAnchorHeight - 0.5
)

// anchorCap returns the cap that draws the line cap v of a pen, or nil for
// a line cap that is not a triangle or an anchor of its own shape.
func anchorCap(v uint32) *PlusCustomLineCap {
	switch v {
	case plusCapTriangle, plusCapSquareAnchor, plusCapRoundAnchor, plusCapDiamondAnchor, plusCapArrowAnchor:
		return &PlusCustomLineCap{anchor: v}
	}
	return nil
}

// anchorPath returns the shape of the anchor cap v in cap space, which
// place maps to the destination: the origin is the end point of the
// figure, +y points outward along the line, and a unit is the width of
// the pen.
func anchorPath(v uint32, place Matrix) Path {
	b := pathBuilder{limit: 16}
	s := shape{&b, place}
	switch v {
	case plusCapTriangle:
		// the triangle goes on half a width over the line, so that no seam
		// shows between them
		s.moveTo(Point{-0.5, -0.5})
		s.lineTo(Point{-0.5, 0})
		s.lineTo(Point{0, 0.5})
		s.lineTo(Point{0.5, 0})
		s.lineTo(Point{0.5, -0.5})
	case plusCapSquareAnchor:
		h := math.Sqrt2 / 2
		s.moveTo(Point{-h, -h})
		s.lineTo(Point{-h, h})
		s.lineTo(Point{h, h})
		s.lineTo(Point{h, -h})
	case plusCapRoundAnchor:
		s.moveTo(Point{1, 0})
		s.arc(Point{}, Point{1, 1}, 0, 2*math.Pi)
	case plusCapDiamondAnchor:
		s.moveTo(Point{0, 1})
		s.lineTo(Point{1, 0})
		s.lineTo(Point{0, -1})
		s.lineTo(Point{-1, 0})
	case plusCapArrowAnchor:
		s.moveTo(Point{0, 0})
		s.lineTo(Point{1, -arrowAnchorHeight})
		s.lineTo(Point{-1, -arrowAnchorHeight})
	}
	b.close()
	return b.path
}
