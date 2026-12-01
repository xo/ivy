package review

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
)

// blankPage returns a white page of 240 by 180 pixels with the boxes boxes in
// the color c.
func blankPage(c color.Color, boxes ...image.Rectangle) *image.RGBA {
	img := filled(240, 180, color.White)
	for _, b := range boxes {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				img.Set(x, y, c)
			}
		}
	}
	return img
}

// colored returns a page of the color c with the black boxes boxes.
func colored(c color.Color, boxes []image.Rectangle) *image.RGBA {
	img := blankPage(c, image.Rect(0, 0, 240, 180))
	for _, b := range boxes {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				img.Set(x, y, color.Black)
			}
		}
	}
	return img
}

// picture returns the boxes of a picture of 40 by 40 pixels at x, y: a
// frame with a cross and a block in a corner.
func picture(x, y int) []image.Rectangle {
	boxes := []image.Rectangle{
		image.Rect(0, 0, 40, 3), image.Rect(0, 37, 40, 40), image.Rect(0, 0, 3, 40), image.Rect(37, 0, 40, 40),
		image.Rect(18, 0, 22, 40), image.Rect(0, 18, 40, 22), image.Rect(26, 26, 34, 34),
	}
	for i := range boxes {
		boxes[i] = boxes[i].Add(image.Pt(x, y))
	}
	return boxes
}

// bars is a block of dark bars, as the lines of a paragraph.
var bars = []image.Rectangle{
	image.Rect(20, 20, 200, 26), image.Rect(20, 34, 180, 40), image.Rect(20, 48, 210, 54),
}

func TestDistances(t *testing.T) {
	mask := make([]bool, 10*8)
	mask[3*10+4] = true
	d := distances(mask, 10, 8)
	for _, tc := range []struct {
		x, y int
		want float64
	}{
		{4, 3, 0}, {5, 3, 1}, {4, 6, 3}, {7, 7, 5}, {0, 0, 5},
	} {
		if got := float64(d[tc.y*10+tc.x]); math.Abs(got-tc.want) > 1e-6 {
			t.Errorf("expected the distance at %d,%d to be %g, got: %g", tc.x, tc.y, tc.want, got)
		}
	}
	if d := distances(make([]bool, 4), 2, 2); !math.IsInf(float64(d[0]), 1) {
		t.Errorf("expected an infinite distance without a set pixel, got: %g", d[0])
	}
}

func TestFilter3(t *testing.T) {
	pix := []uint8{
		255, 255, 255, 255,
		255, 0, 255, 255,
		255, 255, 255, 255,
	}
	lo := filter3(pix, 4, 3, true)
	if want := []uint8{0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255}; !slices.Equal(lo, want) {
		t.Errorf("expected the erosion %v, got: %v", want, lo)
	}
	if hi := filter3(pix, 4, 3, false); slices.Contains(hi, 0) {
		t.Errorf("expected the dilation to remove the dark pixel, got: %v", hi)
	}
}

func TestEdges(t *testing.T) {
	g := greyOf(blankPage(color.Black, image.Rect(10, 10, 30, 30)))
	e := edges(g, DefaultThresholds.Edge)
	for _, tc := range []struct {
		x, y int
		want bool
	}{
		{10, 20, true}, {9, 20, true}, {29, 20, true}, {20, 20, false}, {50, 50, false},
	} {
		if got := e[tc.y*g.w+tc.x]; got != tc.want {
			t.Errorf("expected the edge at %d,%d to be %t, got: %t", tc.x, tc.y, tc.want, got)
		}
	}
}

func TestOutliersOut(t *testing.T) {
	th := DefaultThresholds
	for _, tc := range []struct {
		name string
		diff [][]float64
		want []int
	}{
		{"one far from two that agree", [][]float64{{0, 0.5, 20}, {0.5, 0, 21}, {20, 21, 0}}, []int{0, 1}},
		{"three that agree", [][]float64{{0, 0.5, 0.8}, {0.5, 0, 0.6}, {0.8, 0.6, 0}}, []int{0, 1, 2}},
		{"far but under the minimum", [][]float64{{0, 0.1, 1.5}, {0.1, 0, 1.5}, {1.5, 1.5, 0}}, []int{0, 1, 2}},
		{"three apart", [][]float64{{0, 10, 12}, {10, 0, 11}, {12, 11, 0}}, []int{0, 1, 2}},
		{"one of four", [][]float64{{0, 1, 1, 9}, {1, 0, 1, 9}, {1, 1, 0, 9}, {9, 9, 9, 0}}, []int{0, 1, 2}},
	} {
		if got := outliersOut(tc.diff, th); !slices.Equal(got, tc.want) {
			t.Errorf("%s: expected %v to count, got: %v", tc.name, tc.want, got)
		}
	}
}

// score returns the score of ivy against refs, classified.
func score(t *testing.T, ivy image.Image, refs ...image.Image) *PageScore {
	t.Helper()
	in := pageImages{ivy: ivy, refs: refs, scale: 1}
	for i := range refs {
		in.names = append(in.names, string(rune('a'+i))+"/mupdf")
		in.faults = append(in.faults, false)
	}
	s := scorePage(in, DefaultThresholds)
	if s == nil {
		t.Fatal("expected a score, got none")
	}
	s.Classify(DefaultThresholds)
	return s
}

func TestScorePage(t *testing.T) {
	ref := blankPage(color.Black, bars...)
	// a page of ivy one pixel lower is inside the band
	lower := make([]image.Rectangle, 0, len(bars))
	for _, r := range bars {
		lower = append(lower, r.Add(image.Pt(0, 1)))
	}
	border := image.Rect(20, 120, 220, 121)
	box := image.Rect(150, 100, 190, 140)
	fill := image.Rect(20, 70, 220, 170)
	blank := blankPage(color.White)
	for _, tc := range []struct {
		name       string
		ivy        image.Image
		refs       []image.Image
		class      string
		confidence string
		check      func(t *testing.T, s *PageScore)
	}{
		{name: "the same page", ivy: ref, refs: []image.Image{ref, ref}, class: ClassPass, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.Band != 0 || s.MissingArea != 0 || s.ExtraArea != 0 || s.Style != 0 {
					t.Errorf("expected no difference, got: %+v", s)
				}
			}},
		{name: "one pixel lower", ivy: blankPage(color.Black, lower...), refs: []image.Image{ref, ref}, class: ClassPass, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.Band != 0 {
					t.Errorf("expected the band to hold a page one pixel lower, got: %g", s.Band)
				}
			}},
		{name: "a missing border", ivy: ref, refs: []image.Image{blankPage(color.Black, append(slices.Clone(bars), border)...)},
			class: ClassMissing, confidence: ConfidenceLow,
			check: func(t *testing.T, s *PageScore) {
				if s.MissingParts != 1 || s.ExtraParts != 0 {
					t.Errorf("expected one missing element and no extra one, got: %d and %d", s.MissingParts, s.ExtraParts)
				}
				// the border is 200 by 1 pixels, and counts the minimum area
				if want := float64(DefaultThresholds.MinArea) / (240 * 180) * 100; math.Abs(s.MissingArea-want) > 1e-9 {
					t.Errorf("expected a missing area of %.3f%%, got: %.3f%%", want, s.MissingArea)
				}
				if len(s.MissingBoxes) != 1 || !s.MissingBoxes[0].Overlaps(border) {
					t.Errorf("expected the box of the border, got: %v", s.MissingBoxes)
				}
			}},
		{name: "an extra box", ivy: blankPage(color.Black, append(slices.Clone(bars), box)...), refs: []image.Image{ref, ref},
			class: ClassExtra, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.ExtraParts != 1 || s.MissingParts != 0 {
					t.Errorf("expected one extra element and no missing one, got: %d and %d", s.ExtraParts, s.MissingParts)
				}
			}},
		{name: "another fill", ivy: blankPage(color.Gray{Y: 150}, fill), refs: []image.Image{blankPage(color.Gray{Y: 200}, fill), blankPage(color.Gray{Y: 200}, fill)},
			class: ClassStyle, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.MissingParts != 0 || s.ExtraParts != 0 {
					t.Errorf("expected no missing or extra element, got: %+v", s)
				}
				// the fill is 50 levels darker, out of a band of 24
				if s.Style < 25 || s.Style > 27 {
					t.Errorf("expected a style near 26, got: %g", s.Style)
				}
			}},
		{name: "a page without its color", ivy: blankPage(color.Black, bars...),
			refs:  []image.Image{colored(color.RGBA{255, 220, 180, 255}, bars), colored(color.RGBA{255, 220, 180, 255}, bars)},
			class: ClassStyle, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.MissingParts != 0 || s.ExtraParts != 0 || s.StyleArea < 50 {
					t.Errorf("expected a fault of style on most of the page, got: %+v", s)
				}
			}},
		{name: "an outlier", ivy: ref, refs: []image.Image{ref, blank, ref}, class: ClassPass, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if !slices.Equal(s.Outliers, []string{"b/mupdf"}) || !slices.Equal(s.Counted, []string{"a/mupdf", "c/mupdf"}) {
					t.Errorf("expected b to be the outlier, got: %v and %v", s.Counted, s.Outliers)
				}
			}},
		{name: "two references that disagree", ivy: ref, refs: []image.Image{ref, blank}, class: ClassPass, confidence: ConfidenceLow,
			check: func(t *testing.T, s *PageScore) {
				if len(s.Outliers) != 0 {
					t.Errorf("expected no outlier with two references, got: %v", s.Outliers)
				}
			}},
		{name: "a picture that moved", ivy: blankPage(color.Black, append(slices.Clone(bars), picture(150, 100)...)...),
			refs: []image.Image{blankPage(color.Black, append(slices.Clone(bars), picture(30, 100)...)...)}, class: ClassMoved, confidence: ConfidenceLow,
			check: func(t *testing.T, s *PageScore) {
				if s.MovedParts != 1 || s.MissingParts != 0 || s.ExtraParts != 0 {
					t.Errorf("expected one element that moved and no missing or extra one, got: %+v", s)
				}
				if s.MissingDistance != 0 || s.ExtraDistance != 0 {
					t.Errorf("expected the edges of the element that moved not to count, got: %g and %g", s.MissingDistance, s.ExtraDistance)
				}
				if len(s.MovedBoxes) != 1 || !s.MovedBoxes[0].From.Overlaps(image.Rect(30, 100, 70, 140)) || !s.MovedBoxes[0].To.Overlaps(image.Rect(150, 100, 190, 140)) {
					t.Errorf("expected the boxes of the picture, got: %v", s.MovedBoxes)
				}
			}},
		{name: "another picture at another place", ivy: blankPage(color.Black, append(slices.Clone(bars), image.Rect(150, 100, 190, 140))...),
			refs: []image.Image{blankPage(color.Black, append(slices.Clone(bars), picture(30, 100)...)...)}, class: ClassMixed, confidence: ConfidenceLow,
			check: func(t *testing.T, s *PageScore) {
				if s.MovedParts != 0 || s.MissingParts != 1 || s.ExtraParts != 1 {
					t.Errorf("expected one missing and one extra element, got: %+v", s)
				}
			}},
		{name: "a picture that grew", ivy: blankPage(color.Black, append(slices.Clone(bars), image.Rect(20, 90, 80, 150))...),
			refs: []image.Image{blankPage(color.Black, append(slices.Clone(bars), image.Rect(30, 100, 70, 140))...)}, class: ClassMixed, confidence: ConfidenceLow,
			check: func(t *testing.T, s *PageScore) {
				if s.MovedParts != 0 {
					t.Errorf("expected no element that moved, got: %v", s.MovedBoxes)
				}
			}},
		{name: "no page of ivy", ivy: nil, refs: []image.Image{ref, ref}, class: ClassMissing, confidence: ConfidenceHigh,
			check: func(t *testing.T, s *PageScore) {
				if s.MissingArea != 100 {
					t.Errorf("expected the whole page to be missing, got: %g", s.MissingArea)
				}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := score(t, tc.ivy, tc.refs...)
			if s.Class != tc.class || s.Confidence != tc.confidence {
				t.Errorf("expected the class %s with a %s confidence, got: %s with a %s confidence (%+v)",
					tc.class, tc.confidence, s.Class, s.Confidence, s)
			}
			tc.check(t, s)
		})
	}
	if s := scorePage(pageImages{ivy: ref, refs: []image.Image{nil}, names: []string{"a/mupdf"}}, DefaultThresholds); s != nil {
		t.Errorf("expected no score without a reference, got: %+v", s)
	}
}

func TestClassify(t *testing.T) {
	th := DefaultThresholds
	moved := &TextShift{IvyWords: 100, RefWords: 100, Matched: 95, OtherLine: 40}
	for _, tc := range []struct {
		name string
		s    PageScore
		want string
	}{
		{"nothing", PageScore{}, ClassPass},
		{"under the thresholds", PageScore{MissingArea: th.Area / 2, ExtraDistance: th.Distance / 2}, ClassPass},
		{"missing and extra", PageScore{MissingArea: th.Area, ExtraArea: th.Area}, ClassMixed},
		{"style on a small area", PageScore{Style: 40, StyleArea: th.StyleArea / 2}, ClassPass},
		{"words that moved", PageScore{MissingArea: 5, ExtraArea: 5, MissingOutsideText: 0, ExtraOutsideText: 0, Text: moved}, ClassReflow},
		{"words that moved and a missing picture", PageScore{MissingArea: 5, MissingOutsideText: 2, ExtraOutsideText: 0, Text: moved}, ClassMixed},
		{"words that did not move", PageScore{MissingArea: 5, MissingOutsideText: 0, ExtraOutsideText: 0,
			Text: &TextShift{RefWords: 100, Matched: 95, OtherLine: 2}}, ClassMissing},
		{"the words of ivy on the next page of the reference", PageScore{ExtraArea: 5, MissingOutsideText: 0, ExtraOutsideText: 0,
			Text: &TextShift{IvyWords: 50, IvyMatched: 48, IvyOtherPage: 48}}, ClassReflow},
		{"too few words matched", PageScore{MissingArea: 5, MissingOutsideText: 0, ExtraOutsideText: 0,
			Text: &TextShift{RefWords: 100, Matched: 40, OtherLine: 40}}, ClassMissing},
		{"elements that moved", PageScore{MovedArea: 2, MovedParts: 3}, ClassMoved},
		{"elements that moved and a missing one", PageScore{MovedArea: 2, MissingArea: 1}, ClassMixed},
		{"elements that moved a little", PageScore{MovedArea: th.Area / 2}, ClassPass},
		{"words that moved, in pairs", PageScore{MovedArea: 5, MovedOutsideText: 0, MissingOutsideText: 0, ExtraOutsideText: 0, Text: moved}, ClassReflow},
		{"words and a picture that moved", PageScore{MovedArea: 5, MovedOutsideText: 2, MissingOutsideText: 0, ExtraOutsideText: 0, Text: moved}, ClassMixed},
	} {
		s := tc.s
		s.Classify(th)
		if s.Class != tc.want {
			t.Errorf("%s: expected the class %s, got: %s (severity %g)", tc.name, tc.want, s.Class, s.Severity)
		}
		if (s.Severity >= 1) != (tc.want != ClassPass && tc.want != ClassReflow) {
			t.Errorf("%s: expected a severity of 1 or more only for a fault, got: %g", tc.name, s.Severity)
		}
	}
}

func TestAgree(t *testing.T) {
	ref := blankPage(color.Black, bars...)
	blank := blankPage(color.White)
	other := blankPage(color.Black, image.Rect(20, 100, 220, 170))
	for _, tc := range []struct {
		name  string
		refs  []*image.RGBA
		names []string
		want  []int
	}{
		{
			"two renderers of one conversion and another conversion",
			[]*image.RGBA{ref, ref, blank}, []string{"msoffice/mupdf", "msoffice/chrome", "soffice/mupdf"},
			[]int{0, 1, 2},
		},
		{
			"a renderer far from the others of its conversion",
			[]*image.RGBA{blank, ref, ref}, []string{"pdf/mupdf", "pdf/chrome", "pdf/splash-vote"},
			[]int{1, 2},
		},
		{
			"a conversion far from two others",
			[]*image.RGBA{ref, ref, blank, blank, ref}, []string{"a/mupdf", "a/chrome", "b/mupdf", "b/chrome", "c/mupdf"},
			[]int{0, 1, 4},
		},
		{
			"a renderer far from the others of its conversion, and another conversion",
			[]*image.RGBA{ref, ref, other, ref, ref}, []string{"a/mupdf", "a/chrome", "b/mupdf", "b/chrome", "b/splash-vote"},
			[]int{0, 1, 3, 4},
		},
	} {
		if got := agree(tc.refs, tc.names, pairDiffs(tc.refs), DefaultThresholds); !slices.Equal(got, tc.want) {
			t.Errorf("%s: expected %v to count, got: %v", tc.name, tc.want, got)
		}
	}
}

func TestMedian(t *testing.T) {
	all := image.Rect(0, 0, 240, 180)
	a, b, c := blankPage(color.Gray{Y: 10}, all), blankPage(color.Gray{Y: 200}, all), blankPage(color.Gray{Y: 40}, all)
	refs := []*image.RGBA{a, b, c}
	if got := median(refs, []int{0, 1, 2}).RGBAAt(5, 5); got.R != 40 {
		t.Errorf("expected the median of three to be 40, got: %d", got.R)
	}
	if got := median(refs, []int{0, 2}).RGBAAt(5, 5); got.R != 25 {
		t.Errorf("expected the median of two to be their mean, 25, got: %d", got.R)
	}
}

func TestSameShape(t *testing.T) {
	page := greyIntegral(greyOf(blankPage(color.Black, append(picture(20, 20), picture(120, 100)...)...)))
	frame := greyIntegral(greyOf(blankPage(color.Black, image.Rect(120, 100, 160, 103), image.Rect(120, 100, 123, 140))))
	a, b := image.Rect(19, 19, 61, 61), image.Rect(119, 99, 161, 141)
	if r := sameShape(page, page, a, b, 24); r < 0.99 {
		t.Errorf("expected two copies of the picture to correlate, got: %g", r)
	}
	if r := sameShape(page, frame, a, b, 24); r >= sameCorrelation {
		t.Errorf("expected the picture and a corner of a frame not to correlate, got: %g", r)
	}
	line := greyIntegral(greyOf(blankPage(color.Black, image.Rect(10, 10, 200, 11), image.Rect(10, 50, 200, 51))))
	if r := sameShape(line, line, image.Rect(10, 10, 200, 11), image.Rect(10, 50, 200, 51), 24); r != 1 {
		t.Errorf("expected two flat lines to have the same shape, got: %g", r)
	}
	if r := sameShape(line, page, image.Rect(10, 10, 200, 11), image.Rect(10, 30, 200, 31), 24); r != 0 {
		t.Errorf("expected a dark line and a white line not to have the same shape, got: %g", r)
	}
}
