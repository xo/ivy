package artborder

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
	"testing/fstest"
)

// sizes returns the function size of layout for pictures of the sizes in
// pixels, by name.
func sizes(m map[string][2]int) func(string) (int, int) {
	return func(name string) (int, int) {
		s := m[name]
		return s[0], s[1]
	}
}

// square holds the sizes of the pictures of an art border "a" whose
// pictures are all square, as those of apples.
var square = map[string][2]int{
	"a_topLeft.png": {660, 660}, "a_topRight.png": {660, 660}, "a_bottomLeft.png": {660, 660}, "a_bottomRight.png": {660, 660},
	"a_top.png": {660, 660}, "a_right.png": {660, 660}, "a_bottom.png": {660, 660}, "a_left.png": {660, 660},
}

// count returns the number of the pictures of layout named name.
func count(out []placed, name string) int {
	n := 0
	for _, p := range out {
		if p.name == name {
			n++
		}
	}
	return n
}

// TestLayoutCount checks the number of the pictures of a side, as Word
// 365 draws apples 24 points wide on a page of US Letter, 24 points from
// the edge: 21 pictures across a side of 516 points, which holds 21.5, and
// 28 down a side of 696 points, which holds exactly 29.
func TestLayoutCount(t *testing.T) {
	art := [4]string{"a", "a", "a", "a"}
	w := [4]float64{24, 24, 24, 24}
	out := layout(art, w, 24, 24, 588, 768, sizes(square))
	for name, want := range map[string]int{"a_topLeft.png": 1, "a_top.png": 21, "a_bottom.png": 21, "a_left.png": 28, "a_right.png": 28} {
		if got := count(out, name); got != want {
			t.Errorf("%s: expected %d pictures, got: %d", name, want, got)
		}
	}
	// the pictures of the top side fill it: 21 of 24.57 points
	for _, p := range out {
		if p.name == "a_top.png" && (p.y != 24 || p.h != 24 || p.w < 24.565 || p.w > 24.585) {
			t.Errorf("expected a picture of the top side of 24.57 by 24 points at the top, got: %+v", p)
			break
		}
	}
}

// TestTileCount checks the counts of the probes of Word 365 in round 25.
func TestTileCount(t *testing.T) {
	for _, tt := range []struct {
		side, length float64
		want         float64
	}{
		{240, 6, 39},
		{244.56, 6, 39},
		{245.04, 6, 40},
		{250.56, 6, 40},
		{251.04, 6, 41},
		{307.96, 31, 9},
		{310.48, 31, 9},
		{310.96, 31, 10},
		{516, 24, 21},
		{696, 24, 28},
		{10, 24, 1},
		{math.NaN(), 24, 1},
	} {
		if got := tileCount(tt.side, tt.length); got != tt.want {
			t.Errorf("%g points of pictures %g points long: expected %g, got: %g", tt.side, tt.length, tt.want, got)
		}
	}
}

// TestLayoutLong checks a side whose picture is longer than the side, as
// the 20000 pixels of certificateBanner: Word draws it once, across the
// side.
func TestLayoutLong(t *testing.T) {
	m := map[string][2]int{"b_topLeft.png": {720, 720}, "b_top.png": {20000, 720}}
	out := layout([4]string{"b", "", "", ""}, [4]float64{24}, 24, 24, 588, 768, sizes(m))
	if got := count(out, "b_top.png"); got != 1 {
		t.Fatalf("expected 1 picture across the top, got: %d", got)
	}
	for _, p := range out {
		if p.name == "b_top.png" && (p.x != 48 || p.w != 516) {
			t.Errorf("expected the picture from 48 to 564 points, got: %+v", p)
		}
	}
}

// TestLayoutFit checks an art border whose corner is not square, as
// babyRattle, whose pictures are 100 by 200 pixels: Word draws each
// picture upright, 12 by 24 points, in the middle of a square of 24
// points, and repeats the squares, 21 across the top and 28 down the left.
func TestLayoutFit(t *testing.T) {
	m := map[string][2]int{}
	for _, part := range []string{"topLeft", "topRight", "bottomLeft", "bottomRight", "top", "right", "bottom", "left"} {
		m["r_"+part+".png"] = [2]int{100, 200}
	}
	out := layout([4]string{"r", "r", "r", "r"}, [4]float64{24, 24, 24, 24}, 24, 24, 588, 768, sizes(m))
	if got := count(out, "r_top.png"); got != 21 {
		t.Errorf("expected 21 pictures across the top, got: %d", got)
	}
	if got := count(out, "r_left.png"); got != 28 {
		t.Errorf("expected 28 pictures down the left, got: %d", got)
	}
	for _, p := range out {
		if p.w != 12 || p.h != 24 {
			t.Fatalf("expected each picture 12 by 24 points, got: %+v", p)
		}
		if p.name == "r_topLeft.png" && (p.x != 30 || p.y != 24) {
			t.Errorf("expected the corner in the middle of its square, at 30, 24, got: %+v", p)
		}
	}
}

// TestName checks the numbers of the art borders of RTF and Word 97.
func TestName(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "apples", 19: "birdsFlight", 133: "stars", 164: "zigZagStitch", 165: ""} {
		if got := Name(n); got != want {
			t.Errorf("Name(%d): expected %q, got: %q", n, want, got)
		}
	}
}

// TestSet checks that a Set reads a picture once, adds it once in each
// color, and that a nil Set has no pictures.
// TestRecolor checks the colors of the probe of round 25 in red: Word
// recolors the grays, and keeps a pixel that differs from a gray by 1 and
// a pixel of another color.
func TestRecolor(t *testing.T) {
	in := []color.NRGBA{{0, 0, 0, 255}, {0xef, 0xef, 0xef, 255}, {0xff, 0xff, 0xff, 255}, {0x7f, 0x80, 0x7f, 255}, {0, 0, 0x80, 255}, {0x99, 0x99, 0x99, 128}}
	want := []color.NRGBA{{0xff, 0, 0, 255}, {0xff, 0xef, 0xef, 255}, {0xff, 0xff, 0xff, 255}, {0x7f, 0x80, 0x7f, 255}, {0, 0, 0x80, 255}, {0xff, 0x99, 0x99, 128}}
	img := image.NewNRGBA(image.Rect(0, 0, len(in), 1))
	for i, c := range in {
		img.SetNRGBA(i, 0, c)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	data, err := recolor(buf.Bytes(), 0xff0000, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range want {
		if got := color.NRGBAModel.Convert(out.At(i, 0)).(color.NRGBA); got != c {
			t.Errorf("pixel %d: expected %v, got: %v", i, c, got)
		}
	}
}

func TestSet(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.Set(i%4, i/4, color.NRGBA{0, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, part := range []string{"topLeft", "topRight", "bottomLeft", "bottomRight", "top", "right", "bottom", "left"} {
		fsys["a_"+part+".png"] = &fstest.MapFile{Data: buf.Bytes()}
	}
	added := map[string][]byte{}
	s := NewSet(fsys, 1<<20, 1<<20, func(path string, data []byte) bool {
		if _, ok := added[path]; ok {
			t.Errorf("%s added twice", path)
		}
		added[path] = data
		return true
	})
	if !s.Has("a") || s.Has("b") || s.Has("../a") {
		t.Errorf("expected the set to hold a only")
	}
	art := [4]string{"a", "a", "a", "a"}
	w := [4]float64{10, 10, 10, 10}
	for range 2 {
		tiles := s.Layout(art, w, [4]int{-1, 0xff0000, -1, -1}, 0, 0, 100, 100)
		if len(tiles) == 0 {
			t.Fatal("expected pictures")
		}
	}
	if _, ok := added["art/ff0000/a_right.png"]; !ok {
		t.Errorf("expected the right side in red, got: %v", keys(added))
	}
	if _, ok := added["art/a_top.png"]; !ok {
		t.Errorf("expected the top side in its own colors, got: %v", keys(added))
	}
	// Word draws stars in their own colors, even with a color
	fsys["stars_top.png"] = &fstest.MapFile{Data: buf.Bytes()}
	if got := s.path("stars_top.png", 0xff0000); got != "art/stars_top.png" {
		t.Errorf("expected the stars in their own colors, got: %q", got)
	}
	var none *Set
	if none.Has("a") || none.Layout(art, w, [4]int{}, 0, 0, 100, 100) != nil {
		t.Errorf("expected a nil set to hold no pictures")
	}
	if NewSet(nil, 1, 1, nil) != nil {
		t.Errorf("expected no set without pictures")
	}
}

// keys returns the keys of m.
func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
