package vsd

import (
	"encoding/binary"
)

// The types of the foreign data of a shape.
const (
	foreignMetafile = 0
	foreignBitmap   = 1
	foreignEnhanced = 4
)

// foreign returns the picture of the foreign data of the type typ, with the
// map mode mode and the format format. A bitmap of the format 0 is a DIB
// without the header of a BMP file, which foreign adds. It returns nil for
// an OLE object, which holds no picture of its own.
func foreign(typ, mode, format int, data []byte) *Foreign {
	if mode == 8 {
		// a metafile in the map mode MM_ANISOTROPIC
		typ = foreignEnhanced
	}
	switch typ {
	case foreignMetafile, foreignEnhanced:
		return &Foreign{Data: data}
	case foreignBitmap:
		if format == 0 || format == 255 {
			return &Foreign{Data: bmpFile(data)}
		}
		return &Foreign{Data: data}
	}
	return nil
}

// bmpFile returns a DIB as a BMP file: the header of the file, of 14
// bytes, then the DIB.
func bmpFile(dib []byte) []byte {
	b := make([]byte, 14, 14+len(dib))
	b[0], b[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(b[2:], uint32(min(14+len(dib), 1<<31-1)))
	binary.LittleEndian.PutUint32(b[10:], uint32(14+dibBitsOffset(dib)))
	return append(b, dib...)
}

// dibBitsOffset returns the offset of the pixels of a DIB: the size of its
// header, then the masks of the colors and the palette.
func dibBitsOffset(dib []byte) int {
	if len(dib) < 4 {
		return len(dib)
	}
	size := int(binary.LittleEndian.Uint32(dib))
	if size < 12 || size > len(dib) {
		return len(dib)
	}
	if size == 12 {
		// BITMAPCOREHEADER, with entries of 3 bytes in the palette
		bits := int(binary.LittleEndian.Uint16(dib[10:]))
		if bits <= 8 {
			return min(size+3<<bits, len(dib))
		}
		return size
	}
	if size < 40 {
		return size
	}
	bits := int(binary.LittleEndian.Uint16(dib[14:]))
	compression := binary.LittleEndian.Uint32(dib[16:])
	used := int(binary.LittleEndian.Uint32(dib[32:]))
	off := size
	if size == 40 && (compression == 3 || compression == 6) {
		// the masks of BI_BITFIELDS and BI_ALPHABITFIELDS
		off += 12
		if compression == 6 {
			off += 4
		}
	}
	switch {
	case used > 0 && used <= 1<<16:
		off += 4 * used
	case used == 0 && bits <= 8:
		off += 4 << bits
	}
	return min(off, len(dib))
}
