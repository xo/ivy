// Package artborder lays out the art borders of the pages of Word: rows of
// small pictures, such as apples or stars, around the pages (D79). The
// formats docx, msdoc and rtf share it. A program gives the pictures
// through ivy.Config.ArtBorders, such as artborders.FS of the module
// github.com/xo/ivy/artborders.
package artborder

import (
	"bytes"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"math"
	"strconv"
	"strings"
)

// MaxTiles is the number of pictures that a side of an art border repeats
// at most.
const MaxTiles = 500

// Sides are the names of the parts of the sides of a border, in the order
// top, right, bottom and left.
var Sides = [4]string{"top", "right", "bottom", "left"}

// Set gives the pictures of the art borders of a document to its HTML. It
// reads each picture once, and adds it to the files of the conversion
// under the folder "art". A nil Set holds no picture.
type Set struct {
	fsys                 fs.FS
	maxMemory, maxPixels int64
	add                  func(path string, data []byte) bool
	// pics holds the pictures that the set read, by name, with a zero
	// size for a picture that is missing, and paths the path of each
	// picture in each color, or "" when it cannot be added.
	pics  map[string]picture
	paths map[string]string
}

// picture is a PNG file of an art border, with its size in pixels.
type picture struct {
	data []byte
	w, h int
}

// NewSet returns the set of the pictures of fsys, or nil when fsys is nil.
// It reads at most maxMemory bytes of a file, and refuses a picture of more
// than maxPixels pixels. add adds a file to the files of the conversion,
// and returns false when the conversion has too many objects.
func NewSet(fsys fs.FS, maxMemory, maxPixels int64, add func(path string, data []byte) bool) *Set {
	if fsys == nil {
		return nil
	}
	return &Set{fsys: fsys, maxMemory: maxMemory, maxPixels: maxPixels, add: add, pics: map[string]picture{}, paths: map[string]string{}}
}

// Has reports whether the set holds the pictures of the art border name,
// a value of ST_Border such as "apples": the picture of its top side. A
// value that is not a name of a file, such as "single", has no pictures.
func (s *Set) Has(name string) bool {
	if s == nil || name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return s.picture(name+"_top.png").w > 0
}

// picture returns the picture name, or a zero picture when it is missing.
func (s *Set) picture(name string) picture {
	if p, ok := s.pics[name]; ok {
		return p
	}
	p, err := s.read(name)
	if err != nil {
		p = picture{}
	}
	s.pics[name] = p
	return p
}

// read reads the PNG file name, within the limits of the set.
func (s *Set) read(name string) (picture, error) {
	f, err := s.fsys.Open(name)
	if err != nil {
		return picture{}, fmt.Errorf("opening the art border %s: %w", name, err)
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, s.maxMemory+1))
	if err != nil {
		return picture{}, fmt.Errorf("reading the art border %s: %w", name, err)
	}
	if int64(len(buf)) > s.maxMemory {
		return picture{}, fmt.Errorf("the art border %s is larger than %d bytes", name, s.maxMemory)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil {
		return picture{}, fmt.Errorf("reading the art border %s: %w", name, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > s.maxPixels {
		return picture{}, fmt.Errorf("the art border %s has a size of %d by %d pixels", name, cfg.Width, cfg.Height)
	}
	return picture{data: buf, w: cfg.Width, h: cfg.Height}, nil
}

// path returns the path of the picture name in the color rgb, 0xRRGGBB, or
// in its own colors when rgb is negative or Word keeps the colors of the
// art border, and adds the file when the set did not add it yet. It
// returns "" when the picture cannot be added.
func (s *Set) path(name string, rgb int) string {
	if style, _, _ := strings.Cut(name, "_"); ownColors[style] {
		rgb = -1
	}
	key := name
	if rgb >= 0 {
		key = fmt.Sprintf("%06x/%s", rgb, name)
	}
	if p, ok := s.paths[key]; ok {
		return p
	}
	s.paths[key] = ""
	p := s.picture(name)
	if p.w == 0 {
		return ""
	}
	data := p.data
	if rgb >= 0 {
		var err error
		if data, err = recolor(data, uint32(rgb), s.maxPixels); err != nil {
			return ""
		}
	}
	path := "art/" + key
	if !s.add(path, data) {
		return ""
	}
	s.paths[key] = path
	return path
}

// ownColors holds the art borders that Word 365 draws in their own colors
// when w:color gives a color: the probe of round 25 of every art border in
// red. Word recolors the others.
var ownColors = map[string]bool{
	"apples": true, "balloons3Colors": true, "balloonsHotAir": true,
	"birdsFlight": true, "cakeSlice": true, "candyCorn": true,
	"champagneBottle": true, "checkedBarColor": true, "christmasTree": true,
	"classicalWave": true, "clocks": true, "confetti": true,
	"confettiStreamers": true, "cornerTriangles": true,
	"creaturesButterfly": true, "creaturesFish": true,
	"creaturesLadyBug": true, "decoArchColor": true, "diamondsGray": true,
	"earth1": true, "earth2": true, "fans": true, "film": true,
	"firecrackers": true, "flowersRedRose": true, "flowersRoses": true,
	"flowersTiny": true, "heartBalloon": true, "heartGray": true,
	"hearts": true, "holly": true, "iceCreamCones": true,
	"lightning1": true, "mapleMuffins": true, "mapPins": true,
	"packages": true, "palmsColor": true, "partyFavor": true,
	"partyGlass": true, "pencils": true, "peopleHats": true,
	"poinsettias": true, "pushPinNote1": true, "pushPinNote2": true,
	"pyramidsAbove": true, "rings": true, "sawtoothGray": true,
	"shadowedSquares": true, "sombrero": true, "stars": true,
	"stars3d": true, "starsShadowed": true, "sun": true, "swirligig": true,
	"tornPaper": true, "trees": true,
}

// recolor returns the PNG picture data in the color rgb, 0xRRGGBB, as Word
// draws an art border with a color: each gray pixel, whose red, green and
// blue are equal, takes the color, and keeps its lightness as a part of
// white, so that a black pixel takes the color, a white pixel stays white,
// and a gray pixel takes a lighter shade of the color. Word keeps the
// pixels of other colors, even those that differ from a gray by 1.
func recolor(data []byte, rgb uint32, maxPixels int64) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decoding the art border: %w", err)
	}
	b := img.Bounds()
	if int64(b.Dx())*int64(b.Dy()) > maxPixels {
		return nil, fmt.Errorf("the art border has a size of %d by %d pixels", b.Dx(), b.Dy())
	}
	src := image.NewNRGBA(b)
	draw.Draw(src, b, img, b.Min, draw.Src)
	cr, cg, cb := float64(rgb>>16&0xff), float64(rgb>>8&0xff), float64(rgb&0xff)
	for i := 0; i+3 < len(src.Pix); i += 4 {
		if src.Pix[i] != src.Pix[i+1] || src.Pix[i] != src.Pix[i+2] {
			continue
		}
		// the lightness of the gray, from 0 for black to 1 for white
		l := float64(src.Pix[i]) / 255
		mix := func(c float64) uint8 {
			return uint8(math.Round(c + (255-c)*l))
		}
		src.Pix[i], src.Pix[i+1], src.Pix[i+2] = mix(cr), mix(cg), mix(cb)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		return nil, fmt.Errorf("encoding the art border: %w", err)
	}
	return buf.Bytes(), nil
}

// Tile is a picture of an art border at its place: the path of its file in
// the files of the conversion, and its left edge, its top edge, its width
// and its height in points.
type Tile struct {
	Src        string
	X, Y, W, H float64
}

// HTML returns the element img of the tile, placed with absolute
// positions.
func (t Tile) HTML() string {
	return `<img src="` + html.EscapeString(t.Src) + `" alt="" style="position: absolute; left: ` + pt(t.X) +
		`; top: ` + pt(t.Y) + `; width: ` + pt(t.W) + `; height: ` + pt(t.H) + `"/>`
}

// Layout returns the pictures of the art borders art of a box whose
// outside edges are at left, top, right and bottom, as Word draws them.
// art holds the value of ST_Border of each side, top, right, bottom and
// left, such as "apples", or "" for a side without an art border, width
// the width of each side in points, and color the color of each side, as
// 0xRRGGBB, or a negative number for the colors of the pictures.
//
// A corner is a picture as wide as its sides, from the art border of the
// top or the bottom side, or else of the left or the right side. Each side
// repeats its picture between the corners, stretched to fill the side.
// Word repeats it as many times as fit whole at a length a little over the
// length of the picture, and at least once: tileCount gives the count.
//
// The corners of babyRattle, heartBalloon, iceCreamCones and paperClips are
// not square. Word draws each picture of those borders upright, with its
// own proportions, in the middle of a square as wide as its side, and
// repeats the squares as it repeats the pictures of another side.
func (s *Set) Layout(art [4]string, width [4]float64, color [4]int, left, top, right, bottom float64) []Tile {
	if s == nil {
		return nil
	}
	var tiles []Tile
	for _, p := range layout(art, width, left, top, right, bottom, func(name string) (int, int) {
		p := s.picture(name)
		return p.w, p.h
	}) {
		if src := s.path(p.name, color[p.side]); src != "" {
			tiles = append(tiles, Tile{Src: src, X: p.x, Y: p.y, W: p.w, H: p.h})
		}
	}
	return tiles
}

// tileUnit is the unit in points in which Word counts the pictures of a
// side: 1/600 inch. Word gives a picture the whole units of its length
// plus one unit. The probes of Word 365 in round 25 give 39 apples 6
// points wide to a side of 244.56 points and 40 to a side of 245.04
// points, 9 apples 31 points wide to a side of 310.48 points and 10 to a
// side of 310.96 points, and 28 apples 24 points wide to a side of 696
// points, where 29 fit exactly.
const tileUnit = 72.0 / 600

// tileCount returns the number of pictures of the given length that Word
// puts on a side of the given length, at least 1 and at most MaxTiles.
func tileCount(side, length float64) float64 {
	if !(side > 0 && side < 1e9 && length > 0 && length < 1e9) {
		return 1
	}
	u := math.Floor(length/tileUnit+1e-6) + 1
	return min(max(math.Floor(side/tileUnit/u+1e-9), 1), MaxTiles)
}

// placed is a picture of layout: its name, the side whose color it takes,
// and its place in points.
type placed struct {
	name       string
	side       int
	x, y, w, h float64
}

// layout places the pictures of Layout. size returns the size of a picture
// in pixels, or zero when it is missing.
func layout(art [4]string, width [4]float64, left, top, right, bottom float64, size func(name string) (int, int)) []placed {
	// fit reports whether the art border val draws its pictures in
	// squares: its corner is not square
	fit := func(val string) bool {
		w, h := size(val + "_topLeft.png")
		return w > 0 && h > 0 && w != h
	}
	// corner returns the side whose art border the corner of the side h
	// (top or bottom) and the side v (left or right) takes, and the size
	// of the corner
	corner := func(h, v int) (int, float64, float64) {
		w, ht := width[v], width[h]
		if art[v] == "" {
			w = ht
		}
		if art[h] == "" {
			ht = w
		}
		if art[h] != "" {
			return h, w, ht
		}
		return v, w, ht
	}
	var out []placed
	// add adds the picture name at x, y, w, h, or in the middle of that
	// box with its own proportions, in a square as wide as the box is
	// narrow, when fit is true
	add := func(name string, side int, x, y, w, h float64, fit bool) {
		if fit {
			pw, ph := size(name)
			if pw > 0 && ph > 0 {
				k := min(w, h) / float64(max(pw, ph))
				fw, fh := float64(pw)*k, float64(ph)*k
				x, y, w, h = round(x+(w-fw)/2), round(y+(h-fh)/2), round(fw), round(fh)
			}
		}
		out = append(out, placed{name: name, side: side, x: x, y: y, w: w, h: h})
	}
	var corners [4]placed
	for i, k := range [4]struct {
		h, v int
		part string
	}{{0, 3, "topLeft"}, {0, 1, "topRight"}, {2, 1, "bottomRight"}, {2, 3, "bottomLeft"}} {
		side, w, h := corner(k.h, k.v)
		p := placed{side: side, x: left, y: top, w: w, h: h}
		if k.v == 1 {
			p.x = right - w
		}
		if k.h == 2 {
			p.y = bottom - h
		}
		corners[i] = p
		if art[side] == "" {
			continue
		}
		name := art[side] + "_" + k.part + ".png"
		if pw, _ := size(name); pw > 0 {
			add(name, side, p.x, p.y, p.w, p.h, fit(art[side]))
		}
	}
	for i, val := range art {
		if val == "" {
			continue
		}
		name := val + "_" + Sides[i] + ".png"
		pw, ph := size(name)
		if pw <= 0 || ph <= 0 {
			continue
		}
		// the side runs between its corners
		horizontal := i == 0 || i == 2
		var from, to, at float64
		switch i {
		case 0:
			from, to, at = corners[0].x+corners[0].w, corners[1].x, top
		case 1:
			from, to, at = corners[1].y+corners[1].h, corners[2].y, right-width[i]
		case 2:
			from, to, at = corners[3].x+corners[3].w, corners[2].x, bottom-width[i]
		case 3:
			from, to, at = corners[0].y+corners[0].h, corners[3].y, left
		}
		squares := fit(val)
		length := width[i]
		switch {
		case squares:
		case horizontal:
			length = width[i] * float64(pw) / float64(ph)
		default:
			length = width[i] * float64(ph) / float64(pw)
		}
		if to-from < 0.5 || length <= 0 {
			continue
		}
		n := tileCount(to-from, length)
		step := (to - from) / n
		for k := range int(n) {
			// the pictures meet at the same rounded edge
			s, e := round(from+float64(k)*step), round(from+float64(k+1)*step)
			if horizontal {
				add(name, i, s, at, e-s, width[i], squares)
			} else {
				add(name, i, at, s, width[i], e-s, squares)
			}
		}
	}
	return out
}

// round rounds v to hundredths.
func round(v float64) float64 {
	if v != v || v > 1e9 || v < -1e9 {
		return 0
	}
	return math.Round(v*100) / 100
}

// pt returns v in points, as a value of CSS.
func pt(v float64) string {
	return strconv.FormatFloat(round(v), 'f', -1, 64) + "pt"
}

// Name returns the value of ST_Border of the art border of number n, from
// 1, as \brdrartN of RTF and the brcType of a Brc of Word 97 number them,
// or "" for another number.
func Name(n int) string {
	if n < 1 || n > len(names) {
		return ""
	}
	return names[n-1]
}
