// This file is not in github.com/mgilbir/gowemf. It holds the tests of
// changes 29, 30, 31 and 32 of ivy (internal/gowemf/README.md).

package gowemf

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// TestPlayEMFPlusRoundDashes checks the round dash cap, and the dashes of
// a pen of the dash style Custom without its line style. The dashes of 6
// and the gaps of 2 become dashes of 4 and gaps of 4. The backend strokes
// them with flat caps, and Play fills the round caps. An end of a dash
// within half a width of a flat end of the line stays flat (change 31).
func TestPlayEMFPlusRoundDashes(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	black := solidBrush(0xff000000)
	for _, c := range []struct {
		name   string
		pen    []byte
		end    float64
		dashes []float64 // the starts and the ends of the dashes along x
		caps   int
	}{
		{"flat ends", plusPen(32|64, 0, 2, dwords(1, 2), black), 50, []float64{10, 14, 18, 22, 26, 30, 34, 38, 42, 46}, 9},
		// the dash [42, 46] ends half a unit from the end of the line
		{"near the end", plusPen(32|64, 0, 2, dwords(1, 2), black), 46.5, []float64{10, 14, 18, 22, 26, 30, 34, 38, 42, 46}, 8},
		// the dash from 50 is half a unit long, with a flat end
		{"cut", plusPen(32|64, 0, 2, dwords(1, 2), black), 50.5, []float64{10, 14, 18, 22, 26, 30, 34, 38, 42, 46, 50, 50.5}, 10},
		{"round ends", plusPen(2|4|32|64, 0, 2, dwords(2, 2, 1, 2), black), 50, []float64{10, 14, 18, 22, 26, 30, 34, 38, 42, 46}, 10},
		// flat dashes on an open line: the stroke of the backend gives
		// the dashes
		{"custom pattern", plusPen(256, 0, 2, cat(dwords(2), fl(1, 3)), black), 50, []float64{10, 50}, 0},
	} {
		line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, c.end, 10))
		b, skipped := plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, c.pen), line), PlayOptions{})
		if len(skipped) != 0 || len(b.strokes) != 1 {
			t.Fatalf("%s: %v %v", c.name, skipped, b.strokes)
		}
		var want []Point
		for _, x := range c.dashes {
			want = append(want, Point{x, 10})
		}
		if s := b.strokes[0]; !pointsNear(s.path.Points, want...) {
			t.Errorf("%s: dashes %v, want %v", c.name, s.path.Points, want)
		}
		figures := 0
		for _, f := range b.fills {
			for _, v := range f.path.Verbs {
				if v == PathMoveTo {
					figures++
				}
			}
		}
		if figures != c.caps {
			t.Errorf("%s: %d caps, want %d", c.name, figures, c.caps)
		}
	}
}

// TestPlayEMFPlusDashLineCaps checks the line caps of a dashed pen. An end
// of a dash at most half a width from an end of the line takes the line
// cap of that end, and the other ends of the dashes keep the flat dash cap
// (change 31).
func TestPlayEMFPlusDashLineCaps(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	// round line caps, and dashes of 6 and gaps of 2
	pen := plusObj(1, 2, plusPen(2|4|32, 0, 2, dwords(2, 2, 1), solidBrush(0xff000000)))
	for _, c := range []struct {
		name   string
		end    float64
		lo, hi float64 // the extent of the caps along x
	}{
		{"in a dash", 43, 9, 44},
		{"near a dash", 40.5, 9, 41},
	} {
		line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, c.end, 10))
		b, skipped := plusPlay(t, plusScene(96, 64, half, pen, line), PlayOptions{})
		if len(skipped) != 0 || len(b.strokes) != 1 || len(b.fills) != 1 {
			t.Fatalf("%s: %v %v %v", c.name, skipped, b.strokes, b.fills)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, q := range b.fills[0].path.Points {
			lo, hi = min(lo, q.X), max(hi, q.X)
		}
		if math.Abs(lo-c.lo) > 1e-6 || math.Abs(hi-c.hi) > 1e-6 {
			t.Errorf("%s: caps from %v to %v, want %v to %v", c.name, lo, hi, c.lo, c.hi)
		}
	}
}

// TestPlayEMFPlusClosedDashes checks that the dashes of a closed figure
// start at the start of its closing side (change 31).
func TestPlayEMFPlusClosedDashes(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	sq := plusRec(PlusDrawRectsRecord, 1, dwords(1), fl(10, 10, 16, 16))
	b, skipped := plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, plusPen(32, 0, 2, dwords(1), solidBrush(0xff000000))), sq), PlayOptions{})
	if len(skipped) != 0 || len(b.strokes) != 1 {
		t.Fatalf("%v %v", skipped, b.strokes)
	}
	s := b.strokes[0]
	if !pointsNear(s.path.Points, Point{10, 26}, Point{10, 10}, Point{26, 10}, Point{26, 26}, Point{10, 26}) || slices.Contains(s.path.Verbs, PathClose) {
		t.Errorf("square %v %v", s.path.Verbs, s.path.Points)
	}
	// a closed figure whose last point is its first: the last line is
	// the closing side
	gp := plusPathObj([]float64{10, 10, 26, 10, 26, 26, 10, 26, 10, 10}, []byte{0, 1, 1, 1, 0x81})
	draw := plusRec(PlusDrawPathRecord, 2, dwords(1))
	b, skipped = plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, plusPen(32, 0, 2, dwords(1), solidBrush(0xff000000))), plusObj(2, 3, gp), draw), PlayOptions{})
	if len(skipped) != 0 || len(b.strokes) != 1 {
		t.Fatalf("path: %v %v", skipped, b.strokes)
	}
	if s := b.strokes[0]; !pointsNear(s.path.Points, Point{10, 26}, Point{10, 10}, Point{26, 10}, Point{26, 26}, Point{10, 26}) {
		t.Errorf("path %v %v", s.path.Verbs, s.path.Points)
	}
}

// knockoutRecorder is a recordingBackend that also keeps the groups of a
// KnockoutBackend.
type knockoutRecorder struct {
	recordingBackend
	groups, open int
}

func (k *knockoutRecorder) BeginKnockout() error {
	k.groups++
	k.open++
	return nil
}

func (k *knockoutRecorder) EndKnockout() error {
	k.open--
	return nil
}

// TestPlayEMFPlusTranslucentGradientPen checks that a pen with a custom
// cap and a translucent gradient draws in a knockout group (change 31).
func TestPlayEMFPlusTranslucentGradientPen(t *testing.T) {
	arrow := arrowCapObj(3, 3, 0, 1)
	grad := linearBrush(0, 0, [4]float64{0, 0, 50, 10}, 0x80000000, 0x800000ff)
	scene := plusScene(96, 64, plusObj(1, 2, plusPen(4|0x1000, 0, 2, cat(dwords(0xff), dwords(uint32(len(arrow))), arrow), grad)),
		plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, 50, 10)))
	play := func(b Backend) []string {
		t.Helper()
		var skipped []string
		o := PlayOptions{CustomLineCaps: true, Destination: Box{Width: 96, Height: 64}, Unsupported: func(u UnsupportedOperation) error {
			skipped = append(skipped, u.Reason)
			return nil
		}}
		if _, err := Play(scene, o, b); err != nil {
			t.Fatal(err)
		}
		return skipped
	}
	k := &knockoutRecorder{}
	if skipped := play(k); len(skipped) != 0 || k.groups != 1 || k.open != 0 || len(k.strokes) != 1 || len(k.fills) != 1 {
		t.Fatal(skipped, k.groups, k.open, k.strokes, k.fills)
	}
	if skipped := play(&recordingBackend{}); len(skipped) != 1 || !strings.Contains(skipped[0], "translucent") {
		t.Fatal(skipped)
	}
}

// TestPlayEMFPlusDashOrigin checks that the dashes start at the base of
// the start cap.
func TestPlayEMFPlusDashOrigin(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, 50, 10))
	triangle := plusPathObj([]float64{-1, 0, 1, 0, 0, 1}, []byte{0, 1, 0x81})
	for _, c := range []struct {
		name  string
		cap   []byte
		start float64
	}{
		{"open arrow", arrowCapObj(3, 3, 0, 0), 12},
		{"filled arrow", arrowCapObj(3, 3, 0, 1), 12},
		{"tall open arrow", arrowCapObj(2, 5, 0, 0), 15},
		{"path cap", pathCapObj(1, 0, 1, 1, triangle, nil), 12},
	} {
		pen := plusObj(1, 2, plusPen(2|4|32|0x800, 0, 2, cat(dwords(0xff, 0, 1), dwords(uint32(len(c.cap))), c.cap), solidBrush(0xff000000)))
		b, skipped := plusPlay(t, plusScene(96, 64, half, pen, line), PlayOptions{CustomLineCaps: true})
		if len(skipped) != 0 || len(b.strokes) == 0 {
			t.Fatalf("%s: %v", c.name, skipped)
		}
		if s := b.strokes[0]; math.Abs(s.stroke.DashOffset) > 1e-9 || !pointsNear(s.path.Points, Point{c.start, 10}, Point{50, 10}) {
			t.Errorf("%s: offset %v, line %v", c.name, s.stroke.DashOffset, s.path.Points)
		}
	}
}

// TestPlayEMFPlusDashedCapHole checks the holes of the dashes under a
// filled path cap that turns clockwise.
func TestPlayEMFPlusDashedCapHole(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	arrow := plusPathObj([]float64{-2, -1, 0, 2, 2, -1}, []byte{0, 1, 0x81})
	pen := plusObj(1, 2, plusPen(2|4|32|0x1000, 0, 2, cat(dwords(0, 0xff, 1), dwords(uint32(len(pathCapObj(1, 0, 0, 1, arrow, nil)))), pathCapObj(1, 0, 0, 1, arrow, nil)), solidBrush(0xff000000)))
	for _, c := range []struct {
		name string
		end  float64
		hole [2]float64 // the hole along x, or nothing
		line float64    // the end of the line
	}{
		// the dashes are [10, 16], [18, 24] and on: the last 2 units of
		// a line to 47 are on a dash, of a line to 49 one unit is, and
		// of a line to 50 none is
		{"dash", 47, [2]float64{45, 47}, 45},
		{"part", 49, [2]float64{47, 48}, 47},
		{"gap", 50, [2]float64{}, 50},
	} {
		line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, c.end, 10))
		b, skipped := plusPlay(t, plusScene(96, 64, half, pen, line), PlayOptions{CustomLineCaps: true})
		if len(skipped) != 0 || len(b.strokes) != 1 || len(b.fills) != 1 {
			t.Fatalf("%s: %v %v %v", c.name, skipped, b.strokes, b.fills)
		}
		if !pointsNear(b.strokes[0].path.Points, Point{10, 10}, Point{c.line, 10}) {
			t.Errorf("%s: line %v", c.name, b.strokes[0].path.Points)
		}
		f := b.fills[0]
		if c.hole == ([2]float64{}) {
			if f.rule != NonZero || len(f.path.Points) != 3 {
				t.Errorf("%s: cap %v %v", c.name, f.rule, f.path.Points)
			}
			continue
		}
		if f.rule != EvenOdd || len(f.path.Points) != 7 {
			t.Fatalf("%s: cap %v %v", c.name, f.rule, f.path.Points)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, q := range f.path.Points[3:] {
			lo, hi = min(lo, q.X), max(hi, q.X)
		}
		if math.Abs(lo-c.hole[0]) > 1e-6 || math.Abs(hi-c.hole[1]) > 1e-6 {
			t.Errorf("%s: hole %v to %v, want %v", c.name, lo, hi, c.hole)
		}
	}
}

// TestPlayEMFPlusThinAnchor checks that the anchor of a pen narrower than
// 2 device pixels is 2 pixels wide.
func TestPlayEMFPlusThinAnchor(t *testing.T) {
	line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(20, 30, 70, 30))
	b, skipped := plusPlay(t, plusScene96(plusObj(1, 2, plusPen(2|4, 0, 1, dwords(0x10, 0x12), solidBrush(0xff000000))), line), PlayOptions{})
	if len(skipped) != 0 || len(b.fills) != 1 {
		t.Fatal(skipped, b.fills)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, q := range b.fills[0].path.Points {
		lo, hi = min(lo, q.X), max(hi, q.X)
	}
	// the circle of a radius of 2, half a pixel off at the pixel centers
	if math.Abs(lo-68.5) > 0.01 || math.Abs(hi-72.5) > 0.01 {
		t.Errorf("round anchor from %v to %v", lo, hi)
	}
}

// apexes returns the tips of the triangles of the fill of the triangle
// dash cap: the third point of each figure of 5 points. A cut triangle has
// 6 points, and gives the middle of its cut.
func apexes(t *testing.T, f recordedFill) []Point {
	t.Helper()
	var out []Point
	k := 0
	for i, v := range f.path.Verbs {
		if v != PathMoveTo {
			continue
		}
		n := len(f.path.Points) - k
		for j := i + 1; j < len(f.path.Verbs) && f.path.Verbs[j] != PathMoveTo; j++ {
			if f.path.Verbs[j] == PathClose {
				n = j - i
				break
			}
		}
		switch n {
		case 5:
			out = append(out, f.path.Points[k+2])
		case 6:
			a, b := f.path.Points[k+2], f.path.Points[k+3]
			out = append(out, Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2})
		default:
			t.Fatalf("triangles %v", f.path.Points)
		}
		k += n
	}
	return out
}

// TestPlayEMFPlusTriangleDashes checks the triangle dash cap of changes 30
// and 31. The dashes of 6 and the gaps of 2 become dashes of 4 and gaps of
// 4, with a triangle of half a width at each end of a dash. The ends of
// the line stay flat, and the end under a custom cap takes a triangle.
func TestPlayEMFPlusTriangleDashes(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, 50, 10))
	black := solidBrush(0xff000000)
	b, skipped := plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, plusPen(32|64, 0, 2, dwords(1, 3), black)), line), PlayOptions{})
	if len(skipped) != 0 || len(b.strokes) != 1 || len(b.fills) != 1 {
		t.Fatalf("%v %v %v", skipped, b.strokes, b.fills)
	}
	s := b.strokes[0]
	if s.stroke.Cap != CapFlat || s.stroke.EndCap != 0 || s.stroke.Dash != DashSolid ||
		!pointsNear(s.path.Points, Point{10, 10}, Point{14, 10}, Point{18, 10}, Point{22, 10}, Point{26, 10}, Point{30, 10}, Point{34, 10}, Point{38, 10}, Point{42, 10}, Point{46, 10}) {
		t.Errorf("stroke %+v %v", s.stroke, s.path.Points)
	}
	// the dashes are [10, 14], [18, 22], [26, 30], [34, 38] and [42, 46]
	want := []Point{{15, 10}, {17, 10}, {23, 10}, {25, 10}, {31, 10}, {33, 10}, {39, 10}, {41, 10}, {47, 10}}
	if got := apexes(t, b.fills[0]); !pointsNear(got, want...) {
		t.Errorf("tips %v, want %v", got, want)
	}

	// an open arrow at the end: the line ends at the base of the arrow,
	// 44, in the dash [42, 46], which takes a triangle there
	arrow := arrowCapObj(3, 3, 0, 0)
	pen := plusObj(1, 2, plusPen(4|32|64|0x1000, 0, 2, cat(dwords(0xff, 1, 3), dwords(uint32(len(arrow))), arrow), black))
	end := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, 46, 10))
	b, skipped = plusPlay(t, plusScene(96, 64, half, pen, end), PlayOptions{CustomLineCaps: true})
	if len(skipped) != 0 || len(b.strokes) < 1 || len(b.fills) < 1 {
		t.Fatalf("arrow: %v %v %v", skipped, b.strokes, b.fills)
	}
	want = []Point{{15, 10}, {17, 10}, {23, 10}, {25, 10}, {31, 10}, {33, 10}, {39, 10}, {41, 10}, {45, 10}}
	if got := apexes(t, b.fills[0]); !pointsNear(got, want...) {
		t.Errorf("arrow: tips %v, want %v", got, want)
	}

	// the line to 46.5 ends half a unit after the dash [42, 46], which
	// keeps a flat end there (change 31)
	long := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, 46.5, 10))
	b, skipped = plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, plusPen(32|64, 0, 2, dwords(1, 3), black)), long), PlayOptions{})
	if len(skipped) != 0 || len(b.fills) != 1 {
		t.Fatalf("cut: %v %v", skipped, b.fills)
	}
	want = []Point{{15, 10}, {17, 10}, {23, 10}, {25, 10}, {31, 10}, {33, 10}, {39, 10}, {41, 10}}
	if got := apexes(t, b.fills[0]); !pointsNear(got, want...) {
		t.Errorf("cut: tips %v, want %v", got, want)
	}

	// a closed square of 16 by 16 draws each dash one width later, from
	// the start of its closing side, the left side from the bottom: the
	// dashes are [2, 6], [10, 14] and on, and the last, [58, 62], ends
	// before the end
	sq := plusRec(PlusDrawRectsRecord, 1, dwords(1), fl(10, 10, 16, 16))
	b, skipped = plusPlay(t, plusScene(96, 64, half, plusObj(1, 2, plusPen(32|64, 0, 2, dwords(1, 3), black)), sq), PlayOptions{})
	if len(skipped) != 0 || len(b.strokes) != 1 || len(b.fills) != 1 {
		t.Fatalf("square: %v %v %v", skipped, b.strokes, b.fills)
	}
	if got := apexes(t, b.fills[0]); len(got) != 16 || !pointsNear(got[:2], Point{10, 25}, Point{10, 19}) || !pointsNear(got[15:], Point{11, 26}) {
		t.Errorf("square: tips %v", got)
	}
}

// TestPlayEMFPlusTriangleLineCaps checks the triangle line cap of a dashed
// pen (change 32). It is a line cap of the dashes: an end of a dash less
// than half a width from an end of the line takes the triangle, and Play
// draws no triangle at an end of the line that falls in a gap.
func TestPlayEMFPlusTriangleLineCaps(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	// the triangle caps and the dash style Dash: dashes of 6 and gaps of 2
	pen := plusObj(1, 2, plusPen(2|4|32, 0, 2, dwords(3, 3, 1), solidBrush(0xff000000)))
	for _, c := range []struct {
		name string
		end  float64
		tips []Point
	}{
		// the last dash is [42, 43]
		{"in a dash", 43, []Point{{9, 10}, {44, 10}}},
		// the last dash is [34, 40], 1.5 from the end
		{"in a gap", 41.5, []Point{{9, 10}}},
	} {
		line := plusRec(PlusDrawLinesRecord, 1, dwords(2), fl(10, 10, c.end, 10))
		b, skipped := plusPlay(t, plusScene(96, 64, half, pen, line), PlayOptions{})
		if len(skipped) != 0 || len(b.strokes) != 1 || len(b.fills) != 1 {
			t.Fatalf("%s: %v %v %v", c.name, skipped, b.strokes, b.fills)
		}
		if s := b.strokes[0].stroke; s.Cap != CapFlat || s.EndCap != 0 || s.Dash != DashSolid {
			t.Errorf("%s: stroke %+v", c.name, s)
		}
		if got := apexes(t, b.fills[0]); !pointsNear(got, c.tips...) {
			t.Errorf("%s: tips %v, want %v", c.name, got, c.tips)
		}
	}
}
