package contents

import (
	"errors"
	"fmt"
	"slices"
)

// ErrFormat is the error of a stream that the package cannot read.
var ErrFormat = errors.New("publisher contents")

// Magic is the first 2 bytes of the stream.
const Magic = 0xACE8

// The versions of the stream that the package reads: Publisher 2000 to
// 2010 write 0x2C, and Publisher 98 0x22.
const (
	Version2000 = 0x2C
	Version98   = 0x22
)

// The types of the chunks of the stream that the package reads.
const (
	ChunkShape     = 0x01
	ChunkTable     = 0x10
	ChunkAltShape  = 0x20
	ChunkGroup     = 0x30
	ChunkLogo      = 0x31
	ChunkPage      = 0x43
	ChunkDocument  = 0x44
	ChunkBorderArt = 0x46
	ChunkStories   = 0x5B
	ChunkPalette   = 0x5C
	ChunkFrames    = 0x61
	ChunkCells     = 0x63
	ChunkFonts     = 0x6C
)

// The ids of the blocks of a reference to a chunk in the directory.
const (
	refType   = 0x02
	refOffset = 0x04
	refParent = 0x05
)

// headerSize is the size of the header of the stream: the magic, the
// version, and at 0x1A the offset of the trailer.
const (
	headerSize    = 0x1E
	trailerOffset = 0x1A
)

// Chunk is a chunk of the stream, which the directory of the trailer
// lists.
type Chunk struct {
	// Seq is the number of the chunk: its place in the directory. The
	// blocks refer to a chunk by its number.
	Seq int
	// Type is the type of the chunk, and Parent the number of the chunk
	// that holds it, or 0.
	Type   uint32
	Parent int
	// Data is the list of the blocks of the chunk.
	Data []byte
}

// Props returns the blocks of the chunk by their ids.
func (c *Chunk) Props() Props {
	return ReadProps(c.Data)
}

// Stream is the stream Contents.
type Stream struct {
	Version uint16
	// Chunks are the chunks by their numbers.
	Chunks map[int]*Chunk
	// order is the chunks in the order of the directory.
	order []*Chunk
}

// Read reads the stream b, with maxChunks chunks at most. It returns an error
// that wraps ErrFormat if the stream does not start with the magic, or if
// it has no directory of the chunks.
func Read(b []byte, maxChunks int) (*Stream, error) {
	if len(b) < headerSize || le.Uint16(b) != Magic {
		return nil, fmt.Errorf("stream without the magic of the contents: %w", ErrFormat)
	}
	s := &Stream{Version: le.Uint16(b[2:]), Chunks: make(map[int]*Chunk)}
	trailer := List(b, int(le.Uint32(b[trailerOffset:])))
	if trailer == nil {
		return nil, fmt.Errorf("contents without a trailer: %w", ErrFormat)
	}
	found := false
	for blk := range Blocks(trailer) {
		if blk.Type != TypeDirectory {
			continue
		}
		found = true
		seq := 0
		for ref := range Blocks(blk.Data) {
			if len(s.order) >= maxChunks {
				break
			}
			if ref.Type == TypeList {
				if c := readChunk(b, ref, seq); c != nil {
					s.Chunks[seq] = c
					s.order = append(s.order, c)
				}
			}
			seq++
		}
		break
	}
	if !found {
		return nil, fmt.Errorf("contents without a directory of the chunks: %w", ErrFormat)
	}
	return s, nil
}

// readChunk reads the chunk that the reference ref of the directory points
// to, or returns nil.
func readChunk(b []byte, ref Block, seq int) *Chunk {
	p := ReadProps(ref.Data)
	typ, ok1 := p.Value(refType)
	off, ok2 := p.Value(refOffset)
	if !ok1 || !ok2 {
		return nil
	}
	data := List(b, int(off))
	if data == nil {
		return nil
	}
	parent, _ := p.Value(refParent)
	return &Chunk{Seq: seq, Type: typ, Parent: int(parent), Data: data}
}

// OfType returns the chunks of the type typ, in the order of the
// directory.
func (s *Stream) OfType(typ uint32) []*Chunk {
	var cs []*Chunk
	for _, c := range s.order {
		if c.Type == typ {
			cs = append(cs, c)
		}
	}
	return cs
}

// Chunk returns the chunk with the number seq, or nil.
func (s *Stream) Chunk(seq int) *Chunk {
	return s.Chunks[seq]
}

// Refs returns the numbers of the chunks that the references in the
// container b list, in their order.
func Refs(b Block) []int {
	var refs []int
	for r := range b.Children() {
		if r.Type == TypeRef || r.Type == TypeShapeRef {
			refs = append(refs, int(r.Value))
		}
	}
	return slices.Clip(refs)
}
