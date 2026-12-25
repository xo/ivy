package odraw

import (
	"bytes"
	"context"
	"image/png"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/drawingml"
	"github.com/xo/ivy/internal/pict"
	"github.com/xo/ivy/internal/raster"
)

// Pictures holds the pictures of a store, each made once. It is not safe
// for concurrent use: the format guards it.
type Pictures struct {
	store []Entry
	delay []byte
	cfg   ivy.Config
	pics  map[int]*drawingml.Picture
	raw   map[int][]byte
	// picts holds the data of the PICT pictures, which draw onto the
	// display list. raw holds their PNG files once Data made them.
	picts map[int][]byte
	keyed map[pictureKey]*drawingml.Picture
	// recolored holds the files of the pictures with their colors
	// changed, or nil for a picture that Recolored cannot change.
	recolored map[recolorKey][]byte
	// left is the number of bytes that the pictures can still take. Each
	// entry of the store counts its picture, also when many entries name
	// one record, and each change of the colors counts its file (D125).
	left int64
}

// recolorKey is a picture of the store with a change of its colors.
type recolorKey struct {
	pib int
	r   drawingml.Recolor
}

// pictureKey is a picture of the store with a color that it leaves
// transparent.
type pictureKey struct {
	pib int
	key uint32
}

// NewPictures returns the pictures of the entries store, whose records are
// in the entries or in the stream delay.
func NewPictures(store []Entry, delay []byte, cfg ivy.Config) *Pictures {
	return &Pictures{
		store:     store,
		delay:     delay,
		cfg:       cfg,
		pics:      make(map[int]*drawingml.Picture),
		raw:       make(map[int][]byte),
		picts:     make(map[int][]byte),
		keyed:     make(map[pictureKey]*drawingml.Picture),
		recolored: make(map[recolorKey][]byte),
		left:      cfg.Limits.WithDefaults().MaxMemory,
	}
}

// take counts n bytes against the memory that the pictures can take, and
// reports whether they fit.
func (p *Pictures) take(n int) bool {
	if int64(n) > p.left {
		p.left = 0
		return false
	}
	p.left -= int64(n)
	return true
}

// Data returns the file of the picture of the entry pib, from 1, or nil.
// A PICT picture gives a PNG file, which it makes once with the fonts of
// the configuration, for the layout and the changes of the colors.
func (p *Pictures) Data(pib int) []byte {
	if p.load(pib) == nil {
		return nil
	}
	if data, ok := p.raw[pib]; ok {
		return data
	}
	data := pictPNG(p.picts[pib], p.cfg)
	if !p.take(len(data)) {
		data = nil
	}
	p.raw[pib] = data
	return data
}

// load returns the picture of the entry pib, made once, or nil.
func (p *Pictures) load(pib int) *drawingml.Picture {
	if pic, ok := p.pics[pib]; ok {
		return pic
	}
	p.pics[pib] = nil
	if pib < 1 || pib > len(p.store) {
		return nil
	}
	rec := p.store[pib-1].Record(p.delay)
	if rec == nil || p.left <= 0 {
		return nil
	}
	maxMemory := p.left
	if data := PICTData(rec, maxMemory); data != nil {
		if !p.take(len(data)) {
			return nil
		}
		// a PICT picture draws its opcodes onto the display list, with the
		// fonts of the configuration
		cfg := p.cfg
		pic := drawingml.NewVectorPicture(func() (drawingml.Vector, error) {
			v, err := pict.Open(data, cfg)
			if err != nil {
				return nil, err
			}
			return v, nil
		}, cfg)
		p.pics[pib] = pic
		p.picts[pib] = data
		return pic
	}
	data := Data(rec, maxMemory)
	if data == nil || !p.take(len(data)) {
		return nil
	}
	pic := drawingml.NewPicture(data, p.cfg)
	p.pics[pib] = pic
	p.raw[pib] = data
	return pic
}

// Get returns the picture of the entry pib, from 1, or nil. When keyed is
// set, the pixels of the color of the OfficeArtCOLORREF key of a raster
// picture are transparent, which needs ctx to decode the picture.
func (p *Pictures) Get(ctx context.Context, pib int, key uint32, keyed bool) *drawingml.Picture {
	pic := p.load(pib)
	if pic == nil || !keyed || key&0xFF000000 != 0 {
		return pic
	}
	k := pictureKey{pib: pib, key: key}
	if q, ok := p.keyed[k]; ok {
		return q
	}
	p.keyed[k] = pic
	data, ok := ColorKey(ctx, p.Data(pib), uint8(key), uint8(key>>8), uint8(key>>16), p.cfg.Limits)
	if !ok || !p.take(len(data)) {
		return pic
	}
	q := drawingml.NewPicture(data, p.cfg)
	p.keyed[k] = q
	return q
}

// Recolored returns the file of the raster picture of the entry pib, from
// 1, with its colors changed by r, as a PNG file, or nil for a picture that
// it cannot decode, such as a metafile. It decodes the picture with ctx.
func (p *Pictures) Recolored(ctx context.Context, pib int, r drawingml.Recolor) []byte {
	k := recolorKey{pib: pib, r: r}
	if data, ok := p.recolored[k]; ok {
		return data
	}
	p.recolored[k] = nil
	data := p.Data(pib)
	if ctx == nil || len(data) == 0 || data[0] == 0x01 || data[0] == 0xD7 {
		return nil
	}
	img, err := raster.Decode(ctx, data, p.cfg.Limits)
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, r.Apply(img)); err != nil {
		return nil
	}
	if !p.take(buf.Len()) {
		return nil
	}
	p.recolored[k] = buf.Bytes()
	return p.recolored[k]
}
