// Port of Apache POI (Apache-2.0), at the commit
// 8d9b40ac4cb62b1c61759c900fb422abfeac4367:
// poi-scratchpad/src/main/java/org/apache/poi/hdgf/streams/Stream.java,
// StreamStore.java, CompressedStreamStore.java, PointerContainingStream.java,
// TrailerStream.java, ChunkStream.java, StringsStream.java and
// UnknownStream.java.
//
//	Licensed to the Apache Software Foundation (ASF) under one or more
//	contributor license agreements.  See the NOTICE file distributed with
//	this work for additional information regarding copyright ownership.
//	The ASF licenses this file to You under the Apache License, Version 2.0
//	(the "License"); you may not use this file except in compliance with
//	the License.  You may obtain a copy of the License at
//
//	    http://www.apache.org/licenses/LICENSE-2.0
//
//	Unless required by applicable law or agreed to in writing, software
//	distributed under the License is distributed on an "AS IS" BASIS,
//	WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//	See the License for the specific language governing permissions and
//	limitations under the License.

package hdgf

import (
	"fmt"

	"github.com/xo/ivy"
)

// Kind is the kind of a stream, which its pointer gives.
type Kind int

// The kinds of the streams.
const (
	// Unknown is a stream of an unknown kind.
	Unknown Kind = iota
	// Trailer is the stream at the root of the tree of the streams.
	Trailer
	// Pointers is a stream that holds pointers to other streams, and maybe
	// other data.
	Pointers
	// Chunks is a stream of chunks.
	Chunks
	// Strings is a stream that holds strings.
	Strings
)

// Stream is a stream of the document. The pointer to a stream holds its
// metadata. A stream can be compressed on the disk, which does not change
// its use.
type Stream struct {
	Pointer Pointer
	Kind    Kind
	// Contents is the data of the stream, without the header of 4 bytes of
	// a compressed stream. A stream of chunks keeps the header in front of
	// its contents.
	Contents []byte
	// BlockHeader is the header of 4 bytes of a compressed stream, or nil.
	BlockHeader []byte
	// Pointers are the pointers that a stream of pointers holds, and
	// Children the streams that they point to, with the same index.
	Pointers []Pointer
	Children []*Stream
	// Chunks are the chunks of a stream of chunks.
	Chunks []*Chunk
}

// Default bounds of the stores, as the MAX_RECORD_LENGTH of StreamStore and
// of CompressedStreamStore, and of the nesting of the streams, as the
// MAX_CHILDREN_NESTING of PointerContainingStream.
const (
	maxStoreLength      = 10_000_000
	maxCompressedLength = 64_000_000
	maxChildrenNesting  = 500
)

// reader holds the state of the reading of a document: the factories and
// the limits.
type reader struct {
	data     []byte
	pointers pointerFactory
	chunks   chunkFactory
	lim      ivy.Limits
	// objects and memory count the streams and the chunks, and the bytes of
	// the streams that the reader decompressed.
	objects int
	memory  int64
	// seen holds the streams by the offset of their data.
	// ivy: POI creates a new stream for each pointer. A pointer to a stream
	// that the reader already created gets that stream, and the reader does
	// not search it again, so that a loop of pointers ends.
	seen map[streamKey]*Stream
}

// streamKey is the place of the data of a stream.
type streamKey struct {
	offset, length uint32
	format         uint16
}

// count counts n more objects. It returns an error that wraps ivy.ErrLimit
// when the count passes the maximum.
func (r *reader) count(n int) error {
	r.objects += n
	if r.objects > r.lim.MaxObjects {
		return fmt.Errorf("visio document of more than %d streams and chunks: %w", r.lim.MaxObjects, ivy.ErrLimit)
	}
	return nil
}

// createStream uses the pointer to find a stream in the data of the
// document, and creates it.
func (r *reader) createStream(p Pointer) (*Stream, error) {
	if err := r.count(1); err != nil {
		return nil, err
	}
	end := uint64(p.Offset) + uint64(p.Length)
	if end > uint64(len(r.data)) {
		return nil, fmt.Errorf("stream at %d of %d bytes past the document of %d bytes: %w", p.Offset, p.Length, len(r.data), ivy.ErrFormat)
	}
	raw := r.data[p.Offset:end]
	s := &Stream{Pointer: p}
	if p.Compressed() {
		limit := int(min(r.lim.MaxMemory-r.memory, maxCompressedLength))
		decompressed, err := decompress(raw, limit)
		if err != nil {
			return nil, err
		}
		r.memory += int64(len(decompressed))
		if len(decompressed) < 4 {
			return nil, fmt.Errorf("compressed stream of %d bytes: %w", len(decompressed), ivy.ErrFormat)
		}
		s.BlockHeader = decompressed[:4]
		s.Contents = decompressed[4:]
	} else {
		if len(raw) > maxStoreLength {
			return nil, fmt.Errorf("stream of %d bytes: %w", len(raw), ivy.ErrLimit)
		}
		s.Contents = raw
	}
	// the kind of the stream
	switch {
	case p.Type == 20:
		s.Kind = Trailer
	case p.HasPointers():
		s.Kind = Pointers
	case p.HasChunks():
		s.Kind = Chunks
		// a stream of chunks needs all its data
		if s.BlockHeader != nil {
			s.Contents = append(s.BlockHeader[:4:4], s.Contents...)
		}
	case p.HasStrings():
		s.Kind = Strings
	}
	if s.Kind == Trailer || s.Kind == Pointers {
		ptrs, err := r.pointers.createContainerPointers(p, s.Contents, r.lim.MaxObjects)
		if err != nil {
			return nil, err
		}
		s.Pointers = ptrs
	}
	return s, nil
}

// findChildren performs a search of the streams: it creates the stream of
// each pointer of s, finds the chunks of a stream of chunks, and searches
// a stream of pointers.
func (r *reader) findChildren(s *Stream, nesting int) error {
	if nesting > min(maxChildrenNesting, r.lim.MaxDepth) {
		return fmt.Errorf("streams nested deeper than %d: %w", r.lim.MaxDepth, ivy.ErrLimit)
	}
	s.Children = make([]*Stream, len(s.Pointers))
	for i, p := range s.Pointers {
		key := streamKey{p.Offset, p.Length, p.Format}
		if c, ok := r.seen[key]; ok {
			s.Children[i] = c
			continue
		}
		c, err := r.createStream(p)
		if err != nil {
			return err
		}
		r.seen[key] = c
		s.Children[i] = c
		switch c.Kind {
		case Chunks:
			if err := r.findChunks(c); err != nil {
				return err
			}
		case Trailer, Pointers:
			if err := r.findChildren(c, nesting+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// findChunks reads the contents of a stream of chunks into its chunks. It
// leaves out the rest of the data after a chunk that it cannot read, or
// that has no room for its header.
func (r *reader) findChunks(s *Stream) error {
	pos := 0
	contents := s.Contents
	hs := headerSize(r.chunks.version)
	for pos < len(contents) {
		if r.chunks.version >= 6 {
			// ivy: POI reads a chunk header at the end of the chunk before
			// it. Some chunks have 4 bytes of 0 after them that the rules
			// of the separators do not give. The type of a chunk is never
			// 0, so the reader skips the bytes 0 before a header, as
			// libvisio does.
			for pos < len(contents) && contents[pos] == 0 {
				pos++
			}
		}
		if pos+hs > len(contents) {
			break
		}
		chunk := r.nextChunk(contents, pos)
		if chunk == nil {
			break
		}
		if err := r.count(1); err != nil {
			return err
		}
		s.Chunks = append(s.Chunks, chunk)
		pos += chunk.OnDiskSize()
	}
	return nil
}

// nextChunk returns the chunk at pos of contents, or nil for a chunk that
// the reader cannot read. POI logs the failure, and keeps the chunks
// before it.
func (r *reader) nextChunk(contents []byte, pos int) *Chunk {
	c, err := r.chunks.createChunk(contents, pos)
	if err != nil {
		return nil
	}
	return c
}
