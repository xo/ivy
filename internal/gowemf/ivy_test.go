// This file is not in github.com/mgilbir/gowemf. It holds the tests of the
// changes that ivy made to its copy (internal/gowemf/README.md).

package gowemf

import (
	"errors"
	"image/color"
	"math"
	"testing"
	"unicode/utf16"
)

// TestTolerantFraming checks that Walk reads the files that break the
// framing rules of MS-WMF and MS-EMF in the ways that Windows accepts.
func TestTolerantFraming(t *testing.T) {
	wmf := func(edit func([]byte) []byte) []byte { return edit(wmfFixture(false)) }
	emf := func(edit func([]byte) []byte) []byte { return edit(emfFixture()) }
	for name, b := range map[string][]byte{
		"wmf max record": wmf(func(b []byte) []byte { put32(b, 12, 4); return b }),
		"wmf bytes after EOF": wmf(func(b []byte) []byte {
			b = append(b, 0, 0)
			put32(b, 6, uint32(len(b)/2))
			return b
		}),
		"wmf without EOF": wmf(func(b []byte) []byte {
			b = b[:len(b)-6]
			put32(b, 6, uint32(len(b)/2))
			return b
		}),
		"wmf size too small": wmf(func(b []byte) []byte { put32(b, 6, 9); return b }),
		// A WMF of the store of Office Drawing counts the placeable header
		// that the store removed.
		"wmf size with a placeable header": wmf(func(b []byte) []byte { put32(b, 6, uint32(len(b)/2+11)); return b }),
		"emf record count":                 emf(func(b []byte) []byte { put32(b, 52, 3); return b }),
		"emf bytes after EOF": emf(func(b []byte) []byte {
			b = append(b, 0, 0, 0, 0)
			put32(b, 48, uint32(len(b)))
			return b
		}),
		"emf without EOF": emf(func(b []byte) []byte {
			b = b[:len(b)-20]
			put32(b, 48, uint32(len(b)))
			return b
		}),
		"emf size too small": emf(func(b []byte) []byte { put32(b, 48, 88); return b }),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Walk(b, Limits{}, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
	// A size larger than the data means that the file is cut short.
	for name, b := range map[string][]byte{
		"wmf":          wmf(func(b []byte) []byte { put32(b, 6, 18); return b }),
		"wmf 22 bytes": wmf(func(b []byte) []byte { put32(b, 6, uint32(len(b)/2+12)); return b }),
		"placeable wmf 22 bytes": func() []byte {
			b := wmfFixture(true)
			put32(b, 22+6, uint32((len(b)-22)/2+11))
			return b
		}(),
		"emf": emf(func(b []byte) []byte { put32(b, 48, uint32(len(b)+4)); return b }),
	} {
		t.Run(name+" size too large", func(t *testing.T) {
			if _, err := Walk(b, Limits{}, nil); !errors.Is(err, ErrMalformed) {
				t.Fatal(err)
			}
		})
	}
}

// TestPlayIgnoredReferences checks that Play draws the records of a file
// that refers to a missing object, or to an object of another type, and
// leaves out the records that Windows ignores.
func TestPlayIgnoredReferences(t *testing.T) {
	place := &PlaceableHeader{Bounds: Rect{0, 0, 10, 10}, UnitsPerInch: 96}
	clip := wmfBox(MetaIntersectClipRect, 0, 0, 5, 5)
	box := wmfBox(MetaRectangle, 0, 0, 10, 10)
	for name, tt := range map[string]struct {
		records []Record
		clipped bool
	}{
		// SelectClipRegion with an empty slot removes the clip.
		"empty region slot": {[]Record{clip, wmfRec(MetaSelectClipRegion, 0), box}, false},
		// SelectClipRegion with a brush fails, and the clip stays.
		"brush as region": {[]Record{wmfBrush(0, 0xff, 0), clip, wmfRec(MetaSelectClipRegion, 0), box}, true},
		// The selection and the deletion of a missing object do nothing.
		"missing object": {[]Record{wmfRec(MetaSelectObject, 1), wmfRec(MetaDeleteObject, 1), clip, box}, true},
		// A region paint that names a brush as its region does nothing.
		"region paint": {[]Record{wmfBrush(0, 0xff, 0), wmfRec(MetaFillRegion, 0, 0), wmfRec(MetaPaintRegion, 0), box}, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := record(t, wmfDocument(2, tt.records...), PlayOptions{Destination: Box{Width: 10, Height: 10}, Placeable: place})
			if len(b.fills) != 1 {
				t.Fatal("fills", b.fills)
			}
			if clipped := len(b.fills[0].clip) != 0; clipped != tt.clipped {
				t.Fatal("clip", b.fills[0].clip)
			}
		})
	}
}

// TestWMFShortTextAdvances checks that an ExtTextOut record too short for
// all its advances decodes without them.
func TestWMFShortTextAdvances(t *testing.T) {
	// y, x, the length 3, no options, "abc" with a pad byte, and only two
	// advances for the three characters
	body := cat(words(10, 20, 3, 0), []byte{'a', 'b', 'c', 0}, words(7, 7))
	v, err := Decode(testRecord(WMF, MetaExtTextOut, 0, body), DecodeLimits{})
	if err != nil {
		t.Fatal(err)
	}
	text := v.(Text)
	if string(text.Bytes) != "abc" || text.Advances.Len() != 0 {
		t.Fatal(text)
	}
}

// TestWMFPatternBrushDIB checks that a BS_PATTERN brush that holds a DIB in
// place of a Bitmap16 paints its pattern, with the colors of the device
// context for a monochrome DIB.
func TestWMFPatternBrushDIB(t *testing.T) {
	// a BITMAPINFOHEADER of 8 by 8 pixels of 1 bit, a color table of black
	// and white, and the bits, all 0
	dib := cat(longs(40, 8, 8), words(1, 1), longs(0, 32, 0, 0, 0, 0), longs(0, 0xffffff), make([]byte, 32))
	brush := testRecord(WMF, MetaDIBCreatePatternBrush, 0, cat(words(3, 0), dib))
	place := &PlaceableHeader{Bounds: Rect{0, 0, 10, 10}, UnitsPerInch: 96}
	file := wmfDocument(1, brush, wmfRec(MetaSelectObject, 0), testRecord(WMF, MetaSetTextColor, 0, longs(0x0000ff)), wmfBox(MetaRectangle, 0, 0, 10, 10))
	b := record(t, file, PlayOptions{Destination: Box{Width: 10, Height: 10}, Placeable: place})
	if len(b.fills) != 1 || b.fills[0].paint.Kind != PaintPattern {
		t.Fatal(b.fills)
	}
	if c := color.NRGBAModel.Convert(b.fills[0].paint.Pattern.At(0, 0)); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatal("pattern color", c)
	}
}

// TestPlayEMFPlusDrawString checks the layout of EmfPlusDrawString. The
// font of fakeText has an em of 10 pixels, an ascent of 8, a descent of 2,
// and advances of 5, or 2.5 for a space.
func TestPlayEMFPlusDrawString(t *testing.T) {
	font := plusFontObj(1, 10, 2, 0, "F")
	str := func(format uint32, box []float64, s string) []byte {
		units := utf16.Encode([]rune(s))
		text := make([]byte, 2*len(units))
		for i, u := range units {
			put16(text, 2*i, u)
		}
		return plusRec(PlusDrawStringRecord, 0x8001, dwords(0xff000000, format, uint32(len(units))), fl(box...), text)
	}
	// flags, the language, the alignment, the line alignment, the digits, a
	// tab offset, the hotkey prefix, the margins, the tracking, the
	// trimming, and no tab stops or ranges
	format := func(flags, align, lineAlign uint32) []byte {
		return plusObj(2, 7, dwords(plusVersion, flags, 0, align, lineAlign, 0, 0), fl(0), dwords(0), fl(0, 0, 1), dwords(0, 0, 0))
	}
	type line struct {
		text string
		x, y float64
	}
	for _, tt := range []struct {
		name    string
		records [][]byte
		want    []line
	}{
		// the default format: margins of 1/6 em and a tracking of 1.03
		{"default", [][]byte{font, str(0xffffffff, []float64{0, 0, 100, 40}, "AB CD")}, []line{{"AB CD", 10.0 / 6, 8}}},
		{"wrap", [][]byte{font, str(0xffffffff, []float64{0, 0, 20, 40}, "AB CD")}, []line{{"AB", 10.0 / 6, 8}, {"CD", 10.0 / 6, 18}}},
		{"line feed", [][]byte{font, str(0xffffffff, []float64{0, 0, 0, 0}, "AB\r\nC")}, []line{{"AB", 10.0 / 6, 8}, {"C", 10.0 / 6, 18}}},
		// centered in both directions: the line is 10 wide and 10 high
		{"center", [][]byte{font, format(0, 1, 1), str(2, []float64{0, 0, 30, 30}, "AB")}, []line{{"AB", 10, 18}}},
		{"far", [][]byte{font, format(0, 2, 2), str(2, []float64{0, 0, 30, 30}, "AB")}, []line{{"AB", 20, 28}}},
		{"no wrap", [][]byte{font, format(plusStringNoWrap, 0, 0), str(2, []float64{0, 0, 5, 30}, "AB CD")}, []line{{"AB CD", 0, 8}}},
		// a vertical format turns the layout, and its first line is at the
		// left, as GDI+ draws it: the origin (0, 28) of the line is 2 to
		// the right of the left edge, at the top
		{"vertical", [][]byte{font, format(plusStringVertical, 0, 0), str(2, []float64{0, 0, 30, 100}, "AB")}, []line{{"AB", 0, 28}}},
		{"right to left", [][]byte{font, format(plusStringRightToLeft, 0, 0), str(2, []float64{0, 0, 0, 0}, "AB.")}, []line{{"AB.", 5, 8}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var skipped []string
			b := &fakeText{}
			o := PlayOptions{Destination: Box{Width: 96, Height: 64}, Unsupported: func(u UnsupportedOperation) error {
				skipped = append(skipped, u.Reason)
				return nil
			}}
			if _, err := Play(plusScene(96, 64, tt.records...), o, b); err != nil {
				t.Fatal(err)
			}
			if b.recordingBackend.bad != nil || len(skipped) != 0 || len(b.drawn) != len(tt.want) {
				t.Fatal(b.recordingBackend.bad, skipped, b.drawn)
			}
			for i, w := range tt.want {
				run := b.drawn[i]
				if got := string(utf16.Decode(run.Text)); got != w.text {
					t.Errorf("line %d: %q, want %q", i, got, w.text)
				}
				if o := run.Origins[0]; math.Abs(o.X-w.x) > 1e-6 || math.Abs(o.Y-w.y) > 1e-6 {
					t.Errorf("line %d: origin %v, want (%g, %g)", i, o, w.x, w.y)
				}
			}
			if tt.name == "right to left" {
				// the period at the end of the English text goes to its
				// left, as GDI+ draws it
				o := b.drawn[0].Origins
				if !(o[2].X < o[0].X) || !(o[0].X < o[1].X) {
					t.Errorf("right to left: origins %v", o)
				}
			}
			if tt.name == "vertical" {
				run := b.drawn[0]
				o := run.Transform.Apply(run.Origins[0])
				next := run.Transform.Apply(run.Origins[1])
				// the scene adds half a pixel to each coordinate
				if math.Abs(o.X-2.5) > 1e-6 || math.Abs(o.Y-0.5) > 1e-6 || !(next.Y > o.Y) || math.Abs(next.X-o.X) > 1e-6 {
					t.Errorf("vertical: origins %v and %v in the world", o, next)
				}
			}
		})
	}
}

// TestROP2Raster checks the ternary raster operations of the mix modes.
func TestROP2Raster(t *testing.T) {
	for rop2, want := range map[uint32]RasterOperation{1: 0x00, 6: 0x55, 7: 0x5a, 9: 0xa0, 11: 0xaa, 13: 0xf0, 15: 0xfa, 16: 0xff} {
		if got := rop2Raster(rop2); got != want {
			t.Errorf("R2 %d: 0x%02x, want 0x%02x", rop2, got, want)
		}
	}
	for rop2, want := range map[uint32]bool{0: false, 1: false, 4: false, 6: true, 9: true, 11: false, 13: false, 17: false} {
		if got := rop2ReadsDestination(rop2); got != want {
			t.Errorf("R2 %d reads the destination: %v", rop2, got)
		}
	}
}

// TestROP2Stroke checks change 18: a stroke with a mix mode that reads the
// destination goes to a RasterBackend with its pen.
func TestROP2Stroke(t *testing.T) {
	play := func(style uint32) (*rasterRecorder, []string) {
		t.Helper()
		var skipped []string
		b := &rasterRecorder{}
		o := PlayOptions{Destination: Box{Width: 96, Height: 64}, Unsupported: func(u UnsupportedOperation) error {
			skipped = append(skipped, u.Reason)
			return nil
		}}
		data := emfScene(96, 64, 4, emfPen(1, style, 4, 0xffffff), emfSelect(1), emfSelect(0x80000005), emfValue(EMRSetROP2, 7), emfBox(EMRRectangle, 10, 10, 50, 50))
		if _, err := Play(data, o, b); err != nil {
			t.Fatal(err)
		}
		if b.bad != nil {
			t.Fatal(b.bad)
		}
		return b, skipped
	}
	b, skipped := play(0)
	if len(skipped) != 0 || len(b.strokes) != 0 || len(b.rasters) != 1 {
		t.Fatalf("%v, %d strokes, %d rasters", skipped, len(b.strokes), len(b.rasters))
	}
	d := b.rasters[0].draw
	if d.Stroke == nil || d.Operation != 0x5a || d.Pattern == nil || d.Pattern.Color != (color.NRGBA{255, 255, 255, 255}) || d.Stroke.Width != 4 {
		t.Fatalf("raster %+v", d)
	}
	// the gaps of a dashed pen in OPAQUE mode stay as they are, as GDI+
	// draws them
	b, skipped = play(1)
	if len(skipped) != 0 || len(b.rasters) != 1 || b.rasters[0].draw.Stroke == nil || b.rasters[0].draw.Stroke.Gap != nil {
		t.Fatalf("dashed: %v, %d rasters", skipped, len(b.rasters))
	}
}

// TestEMFRegionBufferSize checks that the region data of an EMF record
// takes its rectangles from nCount, and not from nRgnSize, which can be 0
// or the size of a larger buffer.
func TestEMFRegionBufferSize(t *testing.T) {
	for _, size := range []int32{0, 16, 168} {
		// the size of the region data, the mode RGN_COPY, the header of 32
		// bytes with one rectangle, the bounds, and the rectangle
		body := cat(longs(48, 5, 32, 1, 1, size), longs(100, 43, 695, 513), longs(100, 43, 695, 513))
		v, err := Decode(testRecord(EMF, EMRExtSelectClipRgn, 0, body), DecodeLimits{})
		if err != nil {
			t.Fatalf("nRgnSize %d: %v", size, err)
		}
		if r := v.(Region); r.Count != 1 || len(r.Rectangles) != 16 {
			t.Fatalf("nRgnSize %d: %+v", size, r)
		}
	}
	// A count of rectangles that do not fit in the data is still an error.
	body := cat(longs(48, 5, 32, 1, 2, 32), longs(0, 0, 1, 1), longs(0, 0, 1, 1))
	if _, err := Decode(testRecord(EMF, EMRExtSelectClipRgn, 0, body), DecodeLimits{}); !errors.Is(err, ErrMalformed) {
		t.Fatal(err)
	}
}

// TestPlayEMFPlusMetafileImageOrigin checks that the source rectangle of a
// metafile image is in the coordinates of its frame, or of its placeable
// bounds, which need not start at 0.
func TestPlayEMFPlusMetafileImageOrigin(t *testing.T) {
	half := plusRec(PlusSetPixelOffsetModeRecord, 4)
	// innerEMF moved by (100, 50) pixels: the frame, the bounds and the
	// red rectangle start there.
	emf := emfScene(40, 20, 2, emfSelect(nullPen), emfBrush(1, 0, red), emfSelect(1), emfBox(EMRRectangle, 100, 50, 120, 60))
	copy(emf[8:], longs(100, 50, 139, 69, 2500, 1250, 3500, 1750))
	img := plusObj(1, 5, metafileImageObj(3, emf))
	b, skipped := plusPlay(t, plusScene(96, 64, half, img, drawImage(1, [4]float64{100, 50, 41, 21}, [4]float64{10, 10, 82, 42})), PlayOptions{})
	if len(skipped) != 0 || len(b.fills) != 1 || !pointsNear(b.fills[0].path.Points, Point{10, 10}, Point{10, 31}, Point{51, 31}, Point{51, 10}) {
		t.Fatal("EMF", skipped, b.fills)
	}
	// The frame with the rounding errors of float32 is still inside.
	b, skipped = plusPlay(t, plusScene(96, 64, half, img, drawImage(1, [4]float64{100.0001, 49.9999, 41.0001, 21.0002}, [4]float64{10, 10, 82, 42})), PlayOptions{})
	if len(skipped) != 0 || len(b.fills) != 1 {
		t.Fatal("EMF with rounding", skipped, b.fills)
	}
	// A placeable WMF with the bounds (-10, -20) to (38, 12).
	wmf := wmfScene(38, 12, 2, wmfPen(5, 0, 0), wmfRec(MetaSelectObject, 0), wmfBrush(0, blue, 0), wmfRec(MetaSelectObject, 1), wmfBox(MetaRectangle, -10, -20, 14, -4))
	put16(wmf, 6, uint16(0xfff6))
	put16(wmf, 8, uint16(0xffec))
	var sum uint16
	for i := 0; i < 20; i += 2 {
		sum ^= u16(wmf[i:])
	}
	put16(wmf, 20, sum)
	points := plusRec(PlusDrawImagePointsRecord, 1, dwords(0xffffffff, 2), fl(-10, -20, 48, 32), dwords(3), fl(10, 10, 58, 10, 10, 42))
	b, skipped = plusPlay(t, plusScene(96, 64, half, plusObj(1, 5, metafileImageObj(2, wmf)), points), PlayOptions{})
	if len(skipped) != 0 || len(b.fills) != 1 || !pointsNear(b.fills[0].path.Points, Point{10, 10}, Point{10, 25}, Point{33, 25}, Point{33, 10}) {
		t.Fatal("WMF", skipped, b.fills)
	}
}

// TestWMFShortFaceName checks that a WMF CreateFontIndirect record with a
// face name of fewer than 32 bytes decodes, as MathType writes it.
func TestWMFShortFaceName(t *testing.T) {
	// the height, the width, the escapement, the orientation, the weight,
	// the flags, and "Symbol" with its NUL and one byte more
	body := cat(words(-224, 0, 0, 0, 400), []byte{0, 0, 0, 2, 0, 0, 0, 0}, []byte("Symbol\x00\x15"))
	v, err := Decode(testRecord(WMF, MetaCreateFontIndirect, 0, body), DecodeLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if f := v.(Font); string(f.FaceName) != "Symbol\x00\x15" || f.CharSet != 2 {
		t.Fatalf("%+v", f)
	}
}

// TestPlusImageWrap checks change 17: the source rectangle of an EMF+
// DrawImage that is outside the bitmap takes the wrap mode of its image
// attributes.
func TestPlusImageWrap(t *testing.T) {
	img := plusObj(4, 5, argbImage(2, 2, 0xffff0000, 0xff00ff00, 0xff0000ff, 0xff000000))
	draw := plusRec(PlusDrawImageRecord, 4, dwords(7, 2), fl(-1, 0, 4, 2), fl(10, 10, 40, 20))
	for _, mode := range []WrapMode{WrapTile, WrapTileFlipX, WrapTileFlipY, WrapTileFlipXY} {
		attrs := plusObj(7, 8, dwords(plusVersion, 0, uint32(mode), 0, 0, 0))
		b, skipped := plusPlay(t, plusScene(96, 64, img, attrs, draw), PlayOptions{})
		if len(skipped) != 0 || len(b.images) != 0 || len(b.fills) != 1 {
			t.Fatalf("mode %d: %v, %d images, %d fills", mode, skipped, len(b.images), len(b.fills))
		}
		f := b.fills[0]
		pt := f.paint.PatternTransform
		if f.paint.Kind != PaintPattern || f.paint.Wrap != mode || pt.M11 != 10 || pt.M22 != 10 || pt.M12 != 0 || pt.M21 != 0 {
			t.Fatalf("mode %d: paint %+v", mode, f.paint)
		}
		if !pointsNear(f.path.Points, pt.Apply(Point{-1, 0}), pt.Apply(Point{3, 0}), pt.Apply(Point{3, 2}), pt.Apply(Point{-1, 2})) {
			t.Fatalf("mode %d: area %v", mode, f.path.Points)
		}
	}
	// An opaque clamp color fills the area outside the image, and the image
	// is drawn over it.
	attrs := plusObj(7, 8, dwords(plusVersion, 0, 4, 0xff808080, 0, 0))
	b, skipped := plusPlay(t, plusScene(96, 64, img, attrs, draw), PlayOptions{})
	if len(skipped) != 0 || len(b.images) != 1 || len(b.fills) != 1 {
		t.Fatalf("clamp: %v, %d images, %d fills", skipped, len(b.images), len(b.fills))
	}
	f := b.fills[0]
	if f.paint.Kind != PaintSolid || f.paint.Color != (color.NRGBA{128, 128, 128, 255}) || f.rule != EvenOdd {
		t.Fatalf("clamp: paint %+v, rule %v", f.paint, f.rule)
	}
	pt := b.images[0].draw.Transform
	if !pointsNear(f.path.Points, pt.Apply(Point{-1, 0}), pt.Apply(Point{3, 0}), pt.Apply(Point{3, 2}), pt.Apply(Point{-1, 2}),
		pt.Apply(Point{0, 0}), pt.Apply(Point{2, 0}), pt.Apply(Point{2, 2}), pt.Apply(Point{0, 2})) {
		t.Fatalf("clamp: area %v", f.path.Points)
	}
	if b.images[0].draw.Source.Dx() != 2 {
		t.Fatalf("clamp: image %+v", b.images[0].draw)
	}
	// A wrap mode out of range keeps the report.
	if _, skipped := plusPlay(t, plusScene(96, 64, img, plusObj(7, 8, dwords(plusVersion, 0, 5, 0, 0, 0)), draw), PlayOptions{}); len(skipped) != 1 {
		t.Fatalf("a wrap mode out of range: %v", skipped)
	}
}

// TestPlayGlyphText checks change 19: glyph indexes draw the text that
// another record gives for the same glyphs. They draw as indexes when no
// record gives that text exactly.
func TestPlayGlyphText(t *testing.T) {
	font := emfFont(1, -20, 0, 0, 0, "Arial")
	idx := string([]rune{36, 79})
	dx := []int32{11, 9}
	glyph := emfText(1, 10, 20, 0x10, nil, idx, nil, dx)
	gdi := func(records ...[]byte) []TextRun {
		t.Helper()
		return playText(t, emfScene(96, 64, 2, append([][]byte{font, emfSelect(1)}, records...)...), PlayOptions{}).drawn
	}
	text := func(run TextRun) string { return string(utf16.Decode(run.Text)) }
	// a text record before or after the indexes, with only the colors and
	// the background mode between them
	for _, c := range []struct {
		name    string
		records [][]byte
		i       int
		want    string
	}{
		{"before", [][]byte{emfText(1, 10, 20, 0, nil, "Ab", nil, dx), emfValue(EMRSetTextColor, 0xff), glyph}, 1, "Ab"},
		{"after", [][]byte{glyph, emfValue(EMRSetBkMode, 1), emfText(1, 10, 20, 0, nil, "Ab", nil, nil)}, 0, "Ab"},
		{"code page", [][]byte{emfText(1, 10, 20, 0, nil, "", []byte{'A', 0x80}, nil), glyph}, 1, "A€"},
	} {
		drawn := gdi(c.records...)
		if len(drawn) != 2 {
			t.Fatalf("%s: %+v", c.name, drawn)
		}
		// the advances and the spacing stay those of the indexes
		if run := drawn[c.i]; run.Glyphs || text(run) != c.want || run.Advances[0] != 11 || run.Origins[1].X != 11 {
			t.Errorf("%s: %+v", c.name, run)
		}
	}
	// the indexes stay when no record gives their text exactly
	for name, records := range map[string][][]byte{
		"alone":           {glyph},
		"other place":     {emfText(1, 10, 21, 0, nil, "Ab", nil, nil), glyph},
		"other advances":  {emfText(1, 10, 20, 0, nil, "Ab", nil, []int32{11, 8}), glyph},
		"other count":     {emfText(1, 10, 20, 0, nil, "Abc", nil, nil), glyph},
		"font selected":   {emfText(1, 10, 20, 0, nil, "Ab", nil, nil), emfSelect(1), glyph},
		"record between":  {emfText(1, 10, 20, 0, nil, "Ab", nil, nil), emfPoint(EMRMoveToEx, 0, 0), glyph},
		"right to left":   {emfText(1, 10, 20, 0x80, nil, "Ab", nil, nil), emfText(1, 10, 20, 0x90, nil, idx, nil, nil)},
		"combining mark":  {emfText(1, 10, 20, 0, nil, "é", nil, nil), glyph},
		"shaped script":   {emfText(1, 10, 20, 0, nil, "कि", nil, nil), glyph},
		"two glyph texts": {emfText(1, 10, 20, 0x10, nil, idx, nil, dx), glyph},
	} {
		drawn := gdi(records...)
		if last := drawn[len(drawn)-1]; !last.Glyphs || last.Text[0] != 36 {
			t.Errorf("%s: %+v", name, drawn)
		}
	}

	// in an EMF+ Dual file, the GDI fallback of a DrawDriverString with
	// glyph indexes gives its text
	plus := func(dual bool, records ...[]byte) []TextRun {
		t.Helper()
		all := [][]byte{plusComment(plusHeaderDPI(dual, 96, 120)), plusComment(plusFontObj(1, 16, 2, 0, "Arial"))}
		all = append(all, records...)
		all = append(all, plusComment(plusRec(PlusEndOfFileRecord, 0)))
		return playText(t, emfScene(96, 64, 2, all...), PlayOptions{}).drawn
	}
	driver := driverString(1, 0xff000000, 0, []uint16{36, 79}, []float64{10, 20, 21, 20}, nil)
	fallback := [][]byte{font, emfSelect(1), emfText(1, 10, 20, 0, nil, "A", nil, nil), emfText(1, 21, 20, 0, nil, "b", nil, nil)}
	drawn := plus(true, append([][]byte{plusComment(driver)}, fallback...)...)
	if len(drawn) != 1 || drawn[0].Glyphs || text(drawn[0]) != "Ab" || !pointsNear(drawn[0].Origins, Point{10, 20}, Point{21, 20}) {
		t.Errorf("EMF+ fallback: %+v", drawn)
	}
	for name, records := range map[string][][]byte{
		"EMF+ Only":        append([][]byte{plusComment(driver)}, fallback...),
		"no fallback":      {plusComment(driver)},
		"indexes fallback": {plusComment(driver), font, emfSelect(1), glyph},
		"shorter fallback": {plusComment(driver), font, emfSelect(1), emfText(1, 10, 20, 0, nil, "A", nil, nil)},
		"two drawings":     append([][]byte{plusComment(fillRect(0xff000000, 0, 0, 1, 1), driver)}, fallback...),
	} {
		drawn := plus(name != "EMF+ Only", records...)
		if len(drawn) != 1 || !drawn[0].Glyphs || drawn[0].Text[0] != 36 {
			t.Errorf("%s: %+v", name, drawn)
		}
	}
}

// TestWMFDIBWithoutColorTable checks that a packed DIB of 8 bits whose
// pixels fill the record without its color table takes the colors of the
// selected palette (change 20). Without a selected palette, the DIB stays
// malformed.
func TestWMFDIBWithoutColorTable(t *testing.T) {
	wpal := testRecord(WMF, MetaCreatePalette, 0, cat(words(0x300, 2), []byte{1, 2, 3, 0, 4, 5, 6, 0}))
	// a BITMAPINFOHEADER of 2 by 1 pixels of 8 bits, without a color
	// table, and a row of 4 bytes
	dib := cat(longs(40, 2, 1), words(1, 8), longs(0, 4, 0, 0, 0, 0), []byte{1, 0, 0, 0})
	blit := testRecord(WMF, MetaDIBStretchBlt, 0, cat(longs(0x00cc0020), words(1, 2, 0, 0, 1, 2, 0, 0), dib))
	b := record(t, wmfScene(96, 64, 1, wpal, wmfRec(MetaSelectPalette, 0), blit), PlayOptions{})
	if len(b.images) != 1 {
		t.Fatal("images", len(b.images))
	}
	im := b.images[0].draw.Image
	for x, want := range []color.NRGBA{{4, 5, 6, 255}, {1, 2, 3, 255}} {
		if c := color.NRGBAModel.Convert(im.At(x, 0)); c != want {
			t.Errorf("pixel %d: %v, want %v", x, c, want)
		}
	}
	if _, err := ParsePackedDIB(dib, 0, nil, ImageLimits{}); !errors.Is(err, ErrMalformed) {
		t.Errorf("without a palette: %v", err)
	}
}

// gdiComment returns an EMR_COMMENT_BEGINGROUP (typ 2) or an
// EMR_COMMENT_ENDGROUP (typ 3) record.
func gdiComment(typ uint32) []byte {
	body := make([]byte, 12)
	put32(body, 4, 0x43494447)
	put32(body, 8, typ)
	if typ == 2 {
		body = append(body, make([]byte, 20)...)
	}
	put32(body, 0, uint32(len(body)-4))
	return emfRecord(70, body)
}

// TestNestedEMFPlus checks that Walk reads an EMF+ metafile with its own
// header and end of file inside a group of EMR_COMMENT_BEGINGROUP, as the
// chart of poi/pptx/aascu-org-workarea-downloadasset-aspx-id-5864.pptx
// holds it, and still refuses a second header outside a group.
func TestNestedEMFPlus(t *testing.T) {
	draw := plusRecord(0x4004, nil)
	good := emfFixture(
		plusComment(plusHeader(), draw),
		gdiComment(2),
		plusComment(plusHeader(), draw, plusRecord(0x4002, nil)),
		gdiComment(3),
		plusComment(draw, plusRecord(0x4002, nil)),
	)
	h, err := Walk(good, Limits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.EMFPlus == nil || h.EMFPlus.LogicalDpiX != 96 {
		t.Fatalf("header %+v", h.EMFPlus)
	}
	for name, b := range map[string][]byte{
		"header after the group": emfFixture(
			plusComment(plusHeader()), gdiComment(2), gdiComment(3),
			plusComment(plusHeader(), plusRecord(0x4002, nil), plusRecord(0x4002, nil)),
		),
		"two headers in one group": emfFixture(
			plusComment(plusHeader()), gdiComment(2),
			plusComment(plusHeader(), plusHeader(), plusRecord(0x4002, nil)),
			gdiComment(3), plusComment(plusRecord(0x4002, nil)),
		),
		"outer end of file missing": emfFixture(
			plusComment(plusHeader()), gdiComment(2),
			plusComment(plusHeader(), plusRecord(0x4002, nil)), gdiComment(3),
		),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Walk(b, Limits{}, nil); !errors.Is(err, ErrMalformed) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// TestPlusMetafileWrap checks change 24: a metafile image whose source
// rectangle goes outside it is drawn alone, whatever the wrap mode.
func TestPlusMetafileWrap(t *testing.T) {
	img := plusObj(1, 5, metafileImageObj(3, innerEMF()))
	draw := plusRec(PlusDrawImageRecord, 1, dwords(7, 2), fl(-10, -10, 61, 41), fl(0, 0, 61, 41))
	for _, mode := range []WrapMode{WrapTile, WrapTileFlipXY, WrapClamp} {
		attrs := plusObj(7, 8, dwords(plusVersion, 0, uint32(mode), 0xffffff00, 0, 0))
		b, skipped := plusPlay(t, plusScene(96, 64, img, attrs, draw), PlayOptions{})
		if len(skipped) != 0 || len(b.fills) != 1 || b.fills[0].paint.Color != cRed {
			t.Fatalf("mode %d: %v, %d fills", mode, skipped, len(b.fills))
		}
		// the red rectangle of the picture moves by the 10 pixels of the
		// source rectangle, and the half pixel of the scene. The frame of
		// 40 by 20 pixels fills an image of 41 by 21 pixels.
		if f := b.fills[0].path.Points; !pointsNear(f, Point{10.5, 10.5}, Point{10.5, 21}, Point{31, 21}, Point{31, 10.5}) {
			t.Fatalf("mode %d: fill %v", mode, f)
		}
	}
}

// TestPlusTrim checks the trimming of a line of DrawString that is wider
// than its rectangle, by characters and by words (change 27).
func TestPlusTrim(t *testing.T) {
	text := utf16.Encode([]rune("ab cd"))
	advances := []float64{5, 5, 5, 5, 5}
	line := plusLine{start: 0, end: 5, width: 25}
	for _, c := range []struct {
		trimming uint32
		end      int
		width    float64
	}{
		{0, 5, 25},
		{1, 4, 20},
		{2, 2, 10},
		{3, 5, 25},
	} {
		if got := plusTrim(text, advances, line, 22, c.trimming); got.end != c.end || got.width != c.width {
			t.Errorf("trimming %d: %+v, want end %d and width %g", c.trimming, got, c.end, c.width)
		}
	}
}

// TestStyledLogPen checks the styled pens of CreatePen: a pen of width 1
// or less is a pen of one pixel, and a wider one is solid (change 28).
func TestStyledLogPen(t *testing.T) {
	for _, c := range []struct {
		style     uint32
		width     float64
		geometric bool
		want      uint32
	}{
		{1, 1, false, 1},
		{2, 0, false, 2},
		{1, 2, true, 0},
		{0, 1, true, 0},
		{6, 2, true, 6},
	} {
		g := newPen(Pen{Style: c.style, Width: c.width}, false)
		if g.geometric != c.geometric || g.style != c.want {
			t.Errorf("style %d width %g: geometric %v style %d", c.style, c.width, g.geometric, g.style)
		}
	}
}
