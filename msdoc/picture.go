package msdoc

import (
	"context"
	"math"
	"strconv"

	"github.com/xo/ivy/internal/msole"
	"github.com/xo/ivy/internal/odraw"
)

// This file reads the inline pictures of a document: the character 0x01
// whose properties give the offset of a PICFAndOfficeArtData in the stream
// Data (MS-DOC 2.9.192). It holds a PICF, and the shape of the picture
// with the entries of its pictures, an OfficeArtInlineSpContainer of
// Office Drawing (MS-DOC 2.9.134). internal/odraw reads the shape and its
// pictures, which are in the entries or in the stream WordDocument.

// picfSize is the size of a PICF, the header of a picture, and
// word6PicfSize the size of the PICF of Word 6 and Word 95, whose borders
// have 2 bytes. The fields up to the scale are at the same offsets in
// both.
const (
	picfSize      = 0x44
	word6PicfSize = 0x3A
)

// The mm of a PICF of Word 6 whose picture is a Windows metafile: the
// mapping modes of Windows, from MM_TEXT to MM_ANISOTROPIC.
const (
	mmTextMode        = 1
	mmAnisotropicMode = 8
)

// mmShape is the mm of a PICF whose picture is a shape with a name.
const mmShape = 0x66

// picture is a picture or a shape in the source of the layout: the path of
// its file or the URL of its object, and its size in points. The object of
// a shape is larger than the shape by pad on each side.
type picture struct {
	name          string
	width, height float64
	pad           float64
	// rule is the part of the width of the text that a horizontal rule
	// takes, or 0 for another picture, and ruleAlign the alignment of the
	// rule: 0 left, 1 center, 2 right.
	rule      float64
	ruleAlign int
}

// media is a file of a picture for the source of the layout.
type media struct {
	name string
	data []byte
}

// picture returns the picture of the character 0x01 with the properties c,
// or nil for a picture that the package does not read, such as a PICT.
func (p *parser) picture(ctx context.Context, c chp) *picture {
	data, minHeader := p.s.data, picfSize
	if p.s.word6 {
		// Word 6 keeps its pictures in the stream WordDocument
		data, minHeader = p.s.word, word6PicfSize
	}
	if c.ole2 && !p.s.word6 {
		return p.olePicture(c.picLocation)
	}
	if c.data || data == nil {
		return nil
	}
	if pic, ok := p.pictures[c.picLocation]; ok {
		return pic
	}
	p.pictures[c.picLocation] = nil
	if len(p.pictures) > p.lim.MaxObjects {
		return nil
	}
	off := int(c.picLocation)
	if off < 0 || off+minHeader > len(data) {
		return nil
	}
	lcb := int(le.Uint32(data[off:]))
	cbHeader := int(le.Uint16(data[off+4:]))
	if cbHeader < minHeader || lcb < cbHeader || off+lcb > len(data) {
		return nil
	}
	picf := data[off : off+lcb]
	rest := picf[cbHeader:]
	if le.Uint16(picf[6:]) == mmShape && len(rest) > 0 {
		rest = rest[min(1+int(rest[0]), len(rest)):]
	}
	w, h, crop := picfExtent(picf, !p.s.word6)
	if p.s.word6 {
		pic := p.word6Picture(picf[6:], rest, w, h)
		p.pictures[c.picLocation] = pic
		return pic
	}
	sh, entries := p.inlineShape(rest)
	pics := odraw.NewPictures(entries, p.s.word, p.cfg)
	if sh == nil {
		sh = &odraw.Shape{Type: odraw.SptPictureFrame, Props: pibProps(1)}
	}
	for i, id := range [...]uint16{odraw.PropCropLeft, odraw.PropCropTop, odraw.PropCropRight, odraw.PropCropBottom} {
		if _, ok := sh.Props.Get(id); !ok && crop[i] != 0 {
			sh.Props.Set(id, uint32(int32(math.Round(crop[i]*65536))))
		}
	}
	var pic *picture
	switch {
	case w > 0 && len(entries) == 0 && linkedPicture(sh):
		pic = p.brokenLink(w, h)
	case w > 0:
		if pic = p.plainPicture(ctx, sh, pics, w, h); pic == nil {
			if obj, ok := p.shapeObject(ctx, sh, w, h, pics); ok {
				pic = &picture{name: obj.name, width: w, height: h, pad: obj.pad}
			}
		}
	default:
		// a picture without a size shows at the size of its file
		pic = p.plainPicture(ctx, sh, pics, 0, 0)
	}
	if pic != nil {
		pic.rule, pic.ruleAlign = horizontalRule(sh)
	}
	p.pictures[c.picLocation] = pic
	return pic
}

// horizontalRule returns the part of the width of the text that the shape
// takes when it is a horizontal rule, from pctHR in tenths of a percent,
// and its alignment from alignHR, or 0 for another shape (MS-ODRAW 2.3.4).
// Word draws a rule at that width, and not at the width of the PICF, as
// the rules of poi/doc/bug51890.doc show.
func horizontalRule(sh *odraw.Shape) (float64, int) {
	const (
		propRulePercent = 0x0393 // pctHR
		propRuleAlign   = 0x0394 // alignHR
		horizRule       = 0x00000800
		useHorizRule    = 0x08000000
	)
	c := odraw.Chain{&sh.Props}
	bools := c.Value(odraw.PropGroupBools, 0)
	if bools&useHorizRule == 0 || bools&horizRule == 0 {
		return 0, 0
	}
	pct := min(c.Value(propRulePercent, 1000), 1000)
	align := int(c.Value(propRuleAlign, 0))
	if pct == 0 || align > 2 {
		return 0, 0
	}
	return float64(pct) / 1000, align
}

// picfExtent returns the size in points that the picture of the PICF picf
// shows, or 0 by 0 for a size out of range, and its crops at the left, the
// top, the right and the bottom as fractions of the size of the picture
// (MS-DOC 2.9.192). The crops make the picture smaller, as in
// poi/doc/picture.doc. The package does not crop a picture of Word 6, and
// crops is false for it.
func picfExtent(picf []byte, crops bool) (w, h float64, crop [4]float64) {
	// the size of the picture in twips before its crops and its scale, and
	// its scale in tenths of a percent
	dxa, dya := float64(le.Uint16(picf[28:])), float64(le.Uint16(picf[30:]))
	mx, my := float64(le.Uint16(picf[32:])), float64(le.Uint16(picf[34:]))
	if mx == 0 {
		mx = 1000
	}
	if my == 0 {
		my = 1000
	}
	var cut [4]float64
	for i := range cut {
		cut[i] = float64(int16(le.Uint16(picf[36+2*i:])))
	}
	if crops && dxa > 0 && dya > 0 && cut[0]+cut[2] < dxa && cut[1]+cut[3] < dya {
		crop = [4]float64{cut[0] / dxa, cut[1] / dya, cut[2] / dxa, cut[3] / dya}
		dxa, dya = dxa-cut[0]-cut[2], dya-cut[1]-cut[3]
	}
	w, h = dxa*mx/1000/20, dya*my/1000/20
	if w <= 0 || h <= 0 || w > 1584 || h > 1584 {
		return 0, 0, crop
	}
	return w, h, crop
}

// word6Picture returns the picture of Word 6 or Word 95 rest, after a PICF
// whose METAFILEPICT is mfp, at the size w by h in points, or nil. The
// package reads a Windows metafile, which a PICF of a mapping mode of
// Windows holds after its header without a placeable header, and not a
// bitmap or the name of a file.
func (p *parser) word6Picture(mfp, rest []byte, w, h float64) *picture {
	mm := le.Uint16(mfp)
	if mm < mmTextMode || mm > mmAnisotropicMode || len(rest) < 18 {
		return nil
	}
	// the METAHEADER: the type of the metafile, in memory or on disk, and
	// its size in words, 9
	if typ := le.Uint16(rest); typ != 1 && typ != 2 || le.Uint16(rest[2:]) != 9 {
		return nil
	}
	name := "media/" + strconv.Itoa(len(p.media)+1) + ".wmf"
	p.media = append(p.media, media{name: name, data: rest})
	return &picture{name: name, width: w, height: h}
}

// olePicture returns the picture that an OLE object of Word 97 shows, from
// the storage _id of the storage ObjectPool, or nil. The stream \x03META
// holds a METAFILEPICT of 8 bytes and a Windows metafile, which Word draws,
// as for the equations of poi/doc/20-force-on-a-current-s00.doc. The
// stream \x03PIC holds the size of the object in twips at the offsets 20
// and 24, and its scale in thousandths at 44 and 48. Without it, the
// object has the size of the METAFILEPICT, in hundredths of a millimeter.
func (p *parser) olePicture(id uint32) *picture {
	if pic, ok := p.olePictures[id]; ok {
		return pic
	}
	if p.olePictures == nil {
		p.olePictures = map[uint32]*picture{}
	}
	p.olePictures[id] = nil
	if p.s.file == nil || len(p.olePictures) > p.lim.MaxObjects {
		return nil
	}
	dir := "ObjectPool/_" + strconv.FormatUint(uint64(id), 10) + "/"
	meta, err := msole.ReadStream(p.s.file, dir+"\x03META", p.lim)
	if err != nil || len(meta) < 8+18 {
		return nil
	}
	w := float64(int16(le.Uint16(meta[2:]))) * 72 / 2540
	h := float64(int16(le.Uint16(meta[4:]))) * 72 / 2540
	if pic, err := msole.ReadStream(p.s.file, dir+"\x03PIC", p.lim); err == nil && len(pic) >= 52 {
		mx, my := float64(le.Uint32(pic[44:]))/1000, float64(le.Uint32(pic[48:]))/1000
		if gw, gh := float64(le.Uint32(pic[20:]))/20*mx, float64(le.Uint32(pic[24:]))/20*my; gw > 0 && gh > 0 {
			w, h = gw, gh
		}
	}
	if !(w > 0 && h > 0 && w < 1584 && h < 1584) {
		return nil
	}
	pic := p.word6Picture(meta[:8], meta[8:], w, h)
	p.olePictures[id] = pic
	return pic
}

// The properties of a picture frame that links to a file: the name of the
// file, and the flags of the link, of which msoblipflagLinkToFile says that
// the picture is in the file (MS-ODRAW 2.3.23.6 and 2.3.23.7).
const (
	propPibName      = 0x0105
	propPibFlags     = 0x0106
	blipLinkedToFile = 0x08
)

// linkedPicture reports whether the shape sh shows a picture of a file
// that the document links to.
func linkedPicture(sh *odraw.Shape) bool {
	flags, _ := sh.Props.Get(propPibFlags)
	return sh.Type == odraw.SptPictureFrame && flags&blipLinkedToFile != 0 && sh.Props.Complex(propPibName) != nil
}

// brokenLink returns a picture of w by h points for a picture that links to
// a file that the document does not hold. Word draws a black frame for it,
// with a red cross in a grey box at its top left
// (poi/doc/bug51890.doc).
func (p *parser) brokenLink(w, h float64) *picture {
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="` + num(w) + `pt" height="` + num(h) + `pt" viewBox="0 0 ` + num(w) + " " + num(h) + `">` +
		`<rect x="0.375" y="0.375" width="` + num(max(w-0.75, 0)) + `" height="` + num(max(h-0.75, 0)) + `" fill="none" stroke="#000" stroke-width="0.75"/>`
	if w >= 16 && h >= 16 {
		svg += `<rect x="5.5" y="5.5" width="9" height="10" fill="#fff" stroke="#999" stroke-width="1"/>` +
			`<path d="M7.5 8L12.5 13M12.5 8L7.5 13" stroke="#f00" stroke-width="1.5"/>`
	}
	svg += `</svg>`
	name := "media/" + strconv.Itoa(len(p.media)+1) + ".svg"
	p.media = append(p.media, media{name: name, data: []byte(svg)})
	return &picture{name: name, width: w, height: h}
}

// pibProps returns the properties of a picture frame that shows the entry
// pib of the store.
func pibProps(pib uint32) odraw.Props {
	var props odraw.Props
	props.Set(odraw.PropPib, pib)
	return props
}

// inlineShape returns the shape of the OfficeArtInlineSpContainer b, and
// the entries of its pictures. A container without a shape gives the
// first picture that it holds, in a container, in an entry or alone.
func (p *parser) inlineShape(b []byte) (*odraw.Shape, []odraw.Entry) {
	if h, ok := odraw.ReadHeader(b); ok && h.Type == odraw.RecSpContainer && uint64(h.Size) <= uint64(len(b)-8) {
		sh := odraw.ReadShape(b[8 : 8+h.Size])
		entries := odraw.ReadEntries(b[8+h.Size:], p.lim.MaxObjects)
		if len(entries) == 0 {
			if e, ok := p.firstEntry(b, 8); ok {
				entries = []odraw.Entry{e}
			}
		}
		if sh.Type == odraw.SptNotPrimitive && sh.Props.Complex(odraw.PropVertices) == nil {
			// a shape without a geometry of its own is the frame of the
			// picture
			sh.Type = odraw.SptPictureFrame
		}
		if pib, ok := sh.Props.Get(odraw.PropPib); (!ok || pib > uint32(len(entries))) && len(entries) > 0 && sh.Type == odraw.SptPictureFrame {
			// the pib of an inline picture is the index of its picture in
			// the store of the document, which does not hold it. Its first
			// entry holds it
			sh.Props.Set(odraw.PropPib, 1)
		}
		return sh, entries
	}
	if e, ok := p.firstEntry(b, 8); ok {
		return nil, []odraw.Entry{e}
	}
	return nil, nil
}

// firstEntry returns the first entry of the records in b with a picture
// that odraw reads: an OfficeArtFBSE, whose picture can be in the stream
// WordDocument, or a picture record alone. It looks into the containers,
// depth deep at most. Each picture that it reads counts against MaxMemory,
// with the pictures that it read for the other inline pictures, also when
// many entries name the same picture (D125). It stops when they pass
// MaxMemory.
func (p *parser) firstEntry(b []byte, depth int) (odraw.Entry, bool) {
	if depth <= 0 {
		return odraw.Entry{}, false
	}
	for len(b) >= 8 {
		h, _ := odraw.ReadHeader(b)
		if uint64(h.Size) > uint64(len(b)-8) {
			return odraw.Entry{}, false
		}
		rec, body := b[:8+h.Size], b[8:8+h.Size]
		switch {
		case h.Ver == 0xF:
			if e, ok := p.firstEntry(body, depth-1); ok {
				return e, true
			}
		case h.Type == odraw.RecFBSE:
			for _, e := range odraw.ReadEntries(rec, 1) {
				blip := e.Record(p.s.word)
				left := p.lim.MaxMemory - p.blipMemory
				size := blipSize(blip)
				if size > left {
					return odraw.Entry{}, false
				}
				p.blipMemory += size
				if odraw.Data(blip, left) != nil {
					return e, true
				}
			}
		case h.Type >= rtBlipFirst && h.Type <= rtBlipLast:
			return odraw.Entry{Embedded: rec, OK: true}, true
		}
		b = b[8+h.Size:]
	}
	return odraw.Entry{}, false
}

// blipSize returns the bytes that odraw.Data can take to read the
// OfficeArtBlip record at the start of b: the size of the record, or the
// size of its picture after decompression when it is a metafile and that
// size is larger (MS-ODRAW 2.2.31).
func blipSize(b []byte) int64 {
	h, ok := odraw.ReadHeader(b)
	if !ok {
		return 0
	}
	size := int64(min(uint64(h.Size), uint64(len(b)-8)))
	switch h.Type {
	case odraw.RecBlipEMF, odraw.RecBlipWMF, odraw.RecBlipPICT:
		// the identifiers, of 32 bytes for an odd instance, then the
		// OfficeArtMetafileHeader, which starts with the size of the
		// picture after decompression
		uids := 16
		if h.Inst&1 == 1 {
			uids = 32
		}
		if size >= int64(uids)+4 {
			size = max(size, int64(le.Uint32(b[8+uids:])))
		}
	}
	return size
}

// The types of the picture records of Office Drawing (MS-ODRAW 2.2.23).
const (
	rtBlipFirst = 0xF018
	rtBlipLast  = 0xF117
)
