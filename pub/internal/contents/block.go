// Package contents reads the stream Contents of a Publisher file, and the
// blocks of properties that the stream and the parts of Quill CONTENTS
// share.
//
// No specification and no source that ivy can follow describes the stream.
// ivy learned it from the files of the corpus, and read libmspub to learn
// it, as D94 allows. The package copies and ports no code of libmspub.
//
// A block is a byte of id, a byte of type, and the data of the type. The
// type gives the size of the data: a flag of no data, a number of 2 or 4
// bytes, a few bytes of fixed size, or a container whose first 4 bytes give
// its size, with these 4 bytes. A container holds a list of blocks, or a
// string in UTF-16.
package contents

import (
	"encoding/binary"
	"iter"
	"unicode/utf16"
)

var le = binary.LittleEndian

// Some types of the blocks.
const (
	// TypeRef is a reference to a chunk of the stream by its number.
	TypeRef = 0x70
	// TypeShapeRef is a reference to the chunk of a shape or of a page by
	// its number.
	TypeShapeRef = 0x68
	// TypeNoRef is a reference to no chunk.
	TypeNoRef = 0x78
	// TypeList is the container of a list of chunk references.
	TypeList = 0x88
	// TypeDirectory is the container of the directory of the chunks.
	TypeDirectory = 0x90
	// TypeArray is the container of an array of entries.
	TypeArray = 0xA0
	// TypeString is a container of a string in UTF-16.
	TypeString = 0xC0
)

// varSize is the size of the data of a container, which its first 4 bytes
// give.
const varSize = -1

// dataSize returns the size of the data of a block of the type t. The high
// half of the type gives the size, with a few exceptions that the files of
// the corpus show.
func dataSize(t byte) int {
	switch t {
	case 0x07:
		return 2
	case 0x28:
		return 8
	case TypeNoRef:
		return 0
	case 0xB8:
		return 4
	}
	switch t >> 4 {
	case 0x0:
		return 0
	case 0x1:
		return 2
	case 0x2, 0x5, 0x6, 0x7:
		return 4
	case 0x3:
		return 16
	case 0x4:
		return 24
	}
	return varSize
}

// Block is a block of properties.
type Block struct {
	ID, Type byte
	// Value is the number of a block of 2 or 4 bytes.
	Value uint32
	// Data is the data of the block: the bytes of a block of fixed size,
	// or the contents of a container after its size.
	Data []byte
	// Offset is the offset of the block in the bytes that Blocks reads.
	Offset int
}

// IsContainer reports whether the block is a container.
func (b Block) IsContainer() bool {
	return dataSize(b.Type) == varSize
}

// Children returns the blocks in the container b.
func (b Block) Children() iter.Seq[Block] {
	if !b.IsContainer() {
		return func(func(Block) bool) {}
	}
	return Blocks(b.Data)
}

// String returns the string of a string container, without the 0 that ends
// it.
func (b Block) String() string {
	u := make([]uint16, 0, len(b.Data)/2)
	for i := 0; i+1 < len(b.Data); i += 2 {
		u = append(u, le.Uint16(b.Data[i:]))
	}
	for len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	return string(utf16.Decode(u))
}

// Int returns the value of the block as a signed number of 32 bits.
func (b Block) Int() int32 {
	return int32(b.Value)
}

// Blocks iterates over the blocks in buf. It stops at a block that buf
// cuts, or at a container whose size is less than 4.
func Blocks(buf []byte) iter.Seq[Block] {
	return func(yield func(Block) bool) {
		for o := 0; o+2 <= len(buf); {
			b := Block{ID: buf[o], Type: buf[o+1], Offset: o}
			n := dataSize(b.Type)
			if n == varSize {
				if o+6 > len(buf) {
					return
				}
				size := int(le.Uint32(buf[o+2:]))
				if size < 4 || size > len(buf)-o-2 {
					return
				}
				b.Data = buf[o+6 : o+2+size]
				o += 2 + size
			} else {
				if o+2+n > len(buf) {
					return
				}
				b.Data = buf[o+2 : o+2+n]
				switch n {
				case 2:
					b.Value = uint32(le.Uint16(b.Data))
				case 4:
					b.Value = le.Uint32(b.Data)
				}
				o += 2 + n
			}
			if !yield(b) {
				return
			}
		}
	}
}

// List returns the blocks of a list of properties at the offset o of buf:
// a size of 4 bytes, with these bytes, then the blocks. It returns the
// blocks that fit in buf.
func List(buf []byte, o int) []byte {
	if o < 0 || o+4 > len(buf) {
		return nil
	}
	size := int(le.Uint32(buf[o:]))
	if size < 4 || size > len(buf)-o {
		size = len(buf) - o
	}
	return buf[o+4 : o+size]
}

// Props is a list of blocks by id, the first block of each id.
type Props map[byte]Block

// ReadProps reads the blocks of buf by their ids.
func ReadProps(buf []byte) Props {
	p := make(Props)
	for b := range Blocks(buf) {
		if _, ok := p[b.ID]; !ok {
			p[b.ID] = b
		}
	}
	return p
}

// Value returns the value of the block id, and whether it is there.
func (p Props) Value(id byte) (uint32, bool) {
	b, ok := p[id]
	return b.Value, ok
}

// Has reports whether the block id is there.
func (p Props) Has(id byte) bool {
	_, ok := p[id]
	return ok
}
