package test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"image"
	"io"
	"log/slog"
	"math"
	"reflect"
	"testing"

	"github.com/xo/okage"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/display"
	"github.com/xo/ivy/internal/font"
)

// drawHash returns a hash of the commands that page i of pager draws, with
// all their arguments, or of its pixels at 72 dots per inch when the page
// does not give its commands or when an argument cannot be hashed (D57).
//
// A page that is a display.Drawer draws at a resolution of 1 the commands
// that Render replays onto the pixels at 72 dots per inch (D58). The hash
// device has the optional interfaces of the device of okage, so the
// commands are the same as those that the pixels come from. Two pages with
// the same hash of their commands draw the same pixels, and the hash costs
// much less than the pixels. The hash of the pixels starts with "pixels ",
// so that it never matches the hash of the commands. why is the reason for
// the hash of the pixels, or "". The pages of one document share sums.
func drawHash(ctx context.Context, t *testing.T, pager ivy.Pager, i int, sums *hashSums) (sum, why string) {
	t.Helper()
	page, err := pager.Page(ctx, i)
	if err != nil {
		t.Fatalf("page %d: %v", i+1, err)
	}
	why = fmt.Sprintf("%T is not a display.Drawer", page)
	if d, ok := page.(display.Drawer); ok {
		h := newCommandHash(sums)
		err := d.Draw(ctx, h, 1)
		if _, partial := errors.AsType[*ivy.PartialError](err); err != nil && !partial {
			t.Fatalf("page %d: %v", i+1, err)
		}
		if h.err == nil {
			return hex.EncodeToString(h.h.Sum(nil)[:8]), ""
		}
		why = h.err.Error()
	}
	return "pixels " + sheetPageHash(ctx, t, pager, i), why
}

// commandHash is a display.Device that hashes the commands that it takes.
// It hashes the outline of each glyph of a run, and not its face, so that
// the faces of two layouts give the same hash. err is set when an argument
// holds a value that it cannot hash, such as a function or a map.
type commandHash struct {
	h    hash.Hash
	buf  []byte
	err  error
	sums *hashSums
	// seen holds the pointers that the hash walks into, against a cycle.
	seen map[seenPointer]bool
}

// hashSums holds the hashes of the glyphs and the images of the pages of a
// document, so that each one is hashed once. Its maps keep the faces and
// the images, so that no other value takes their address.
type hashSums struct {
	// outlines holds the hash of the outline of each glyph of each face.
	outlines map[glyphOf][sha256.Size]byte
	// images holds the hash of each image that a pointer holds.
	images map[image.Image][sha256.Size]byte
}

// newHashSums returns an empty set of sums.
func newHashSums() *hashSums {
	return &hashSums{
		outlines: map[glyphOf][sha256.Size]byte{},
		images:   map[image.Image][sha256.Size]byte{},
	}
}

// glyphOf is a glyph of a face.
type glyphOf struct {
	face *font.Face
	gid  font.GID
}

// seenPointer is a pointer that the hash walks into, with its type.
type seenPointer struct {
	addr uintptr
	typ  reflect.Type
}

// The interfaces of the hash device: those of the device of okage, which
// change the pixels.
var (
	_ display.Device         = (*commandHash)(nil)
	_ display.TextFiller     = (*commandHash)(nil)
	_ display.StrokeAdjuster = (*commandHash)(nil)
	_ display.ClipAdjuster   = (*commandHash)(nil)
)

// newCommandHash returns an empty hash device that keeps its sums in sums.
func newCommandHash(sums *hashSums) *commandHash {
	return &commandHash{h: sha256.New(), sums: sums, seen: map[seenPointer]bool{}}
}

// op writes the name of a command and its arguments.
func (c *commandHash) op(name string, args ...any) {
	c.str(name)
	for _, arg := range args {
		c.value(reflect.ValueOf(&arg).Elem(), 0)
	}
}

// str writes a string with its length.
func (c *commandHash) str(s string) {
	c.uint(uint64(len(s)))
	_, _ = io.WriteString(c.h, s)
}

// uint writes a number.
func (c *commandHash) uint(n uint64) {
	c.buf = binary.LittleEndian.AppendUint64(c.buf[:0], n)
	_, _ = c.h.Write(c.buf)
}

// loggerType is the type of a logger, which the hash leaves out: it does
// not change the pixels.
var loggerType = reflect.TypeFor[*slog.Logger]()

// maxHashDepth bounds the depth of the values that the hash walks.
const maxHashDepth = 64

// value writes v and the values that it points to.
func (c *commandHash) value(v reflect.Value, depth int) {
	if depth > maxHashDepth {
		c.fail(fmt.Errorf("value deeper than %d", maxHashDepth))
		return
	}
	c.uint(uint64(v.Kind()))
	switch v.Kind() {
	case reflect.Invalid:
	case reflect.Bool:
		if v.Bool() {
			c.uint(1)
		} else {
			c.uint(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		c.uint(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		c.uint(v.Uint())
	case reflect.Float32, reflect.Float64:
		c.uint(math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		z := v.Complex()
		c.uint(math.Float64bits(real(z)))
		c.uint(math.Float64bits(imag(z)))
	case reflect.String:
		c.str(v.String())
	case reflect.Slice:
		if v.IsNil() {
			c.uint(0)
			return
		}
		c.uint(uint64(v.Len()) + 1)
		if v.Type().Elem().Kind() == reflect.Uint8 {
			_, _ = c.h.Write(v.Bytes())
			return
		}
		for i := range v.Len() {
			c.value(v.Index(i), depth+1)
		}
	case reflect.Array:
		for i := range v.Len() {
			c.value(v.Index(i), depth+1)
		}
	case reflect.Struct:
		c.str(v.Type().String())
		for i := range v.NumField() {
			c.value(v.Field(i), depth+1)
		}
	case reflect.Pointer:
		if v.IsNil() {
			c.uint(0)
			return
		}
		if v.Type() == loggerType {
			c.uint(1)
			return
		}
		key := seenPointer{v.Pointer(), v.Type()}
		if c.seen[key] {
			c.fail(errors.New("a cycle of pointers"))
			return
		}
		c.seen[key] = true
		c.uint(1)
		c.value(v.Elem(), depth+1)
		delete(c.seen, key)
	case reflect.Interface:
		if v.IsNil() {
			c.uint(0)
			return
		}
		c.str(v.Elem().Type().String())
		c.value(v.Elem(), depth+1)
	default:
		c.fail(fmt.Errorf("value of the kind %v", v.Kind()))
	}
}

// fail keeps the first value that the hash cannot write.
func (c *commandHash) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

// glyphs writes a run of glyphs, with the outline of each glyph. It leaves
// out the text of the run and the bytes of the text of each glyph: the
// device of okage does not draw them, and the text of a run can be long.
func (c *commandHash) glyphs(run display.GlyphRun) {
	c.op("run", run.Size, run.Transform, run.Face != nil)
	c.uint(uint64(len(run.Glyphs)))
	buf := c.buf[:0]
	for _, g := range run.Glyphs {
		buf = binary.LittleEndian.AppendUint32(buf, g.ID)
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(g.X))
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(g.Y))
		if run.Face == nil {
			continue
		}
		key := glyphOf{run.Face, g.ID}
		sum, ok := c.sums.outlines[key]
		if !ok {
			o := newCommandHash(c.sums)
			o.op("outline", run.Face.Outline(g.ID))
			o.h.Sum(sum[:0])
			c.sums.outlines[key] = sum
			c.fail(o.err)
		}
		buf = append(buf, sum[:]...)
	}
	_, _ = c.h.Write(buf)
	c.buf = buf
}

// image writes an image. An image that a pointer holds is hashed once, as
// the decoders do not change an image after they give it.
func (c *commandHash) image(img image.Image) {
	if img == nil || reflect.TypeOf(img).Kind() != reflect.Pointer {
		c.op("image", img)
		return
	}
	sum, ok := c.sums.images[img]
	if !ok {
		o := newCommandHash(c.sums)
		o.op("image", img)
		o.h.Sum(sum[:0])
		c.fail(o.err)
		if o.err == nil {
			c.sums.images[img] = sum
		}
	}
	_, _ = c.h.Write(sum[:])
}

// Save satisfies the display.Device interface.
func (c *commandHash) Save() { c.op("save") }

// Restore satisfies the display.Device interface.
func (c *commandHash) Restore() { c.op("restore") }

// Concat satisfies the display.Device interface.
func (c *commandHash) Concat(t okage.Transform) { c.op("concat", t) }

// FillPath satisfies the display.Device interface.
func (c *commandHash) FillPath(p *okage.Path, rule okage.FillRule, shader okage.Shader) {
	c.op("fill", p, rule, shader)
}

// StrokePath satisfies the display.Device interface.
func (c *commandHash) StrokePath(p *okage.Path, stroke okage.Stroke, shader okage.Shader) {
	c.op("stroke", p, stroke, shader)
}

// StrokeAdjusted satisfies the display.StrokeAdjuster interface.
func (c *commandHash) StrokeAdjusted(p *okage.Path, stroke okage.Stroke, shader okage.Shader) {
	c.op("stroke adjusted", p, stroke, shader)
}

// ClipPath satisfies the display.Device interface.
func (c *commandHash) ClipPath(p *okage.Path, rule okage.FillRule) {
	c.op("clip", p, rule)
}

// ClipAdjusted satisfies the display.ClipAdjuster interface.
func (c *commandHash) ClipAdjusted(r okage.Rect) { c.op("clip adjusted", r) }

// DrawImage satisfies the display.Device interface.
func (c *commandHash) DrawImage(img image.Image, t okage.Transform, opts display.ImageOptions) {
	c.op("draw image", t, opts)
	c.image(img)
}

// FillMask satisfies the display.Device interface.
func (c *commandHash) FillMask(mask *image.Alpha, t okage.Transform, opts display.ImageOptions, shader okage.Shader) {
	c.op("mask", t, opts, shader)
	c.image(mask)
}

// FillGlyphs satisfies the display.Device interface.
func (c *commandHash) FillGlyphs(run display.GlyphRun, shader okage.Shader) {
	c.op("glyphs", shader)
	c.glyphs(run)
}

// FillText satisfies the display.TextFiller interface.
func (c *commandHash) FillText(p *okage.Path, rule okage.FillRule, shader okage.Shader) {
	c.op("fill text", p, rule, shader)
}

// BeginGroup satisfies the display.Device interface. It hashes the content
// of the soft mask of the group, and not the key of its cache.
func (c *commandHash) BeginGroup(g display.Group) {
	c.op("group", g.Opacity, g.Blend, g.Isolated, g.Knockout, g.Mask != nil)
	if m := g.Mask; m != nil {
		c.op("soft mask", m.Type, m.Backdrop, m.Transfer, m.Content != nil)
		if m.Content != nil {
			m.Content(c)
		}
		c.op("end soft mask")
	}
}

// EndGroup satisfies the display.Device interface.
func (c *commandHash) EndGroup() { c.op("end group") }
