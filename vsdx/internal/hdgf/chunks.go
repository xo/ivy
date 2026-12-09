// Port of Apache POI (Apache-2.0), at the commit
// 8d9b40ac4cb62b1c61759c900fb422abfeac4367:
// poi-scratchpad/src/main/java/org/apache/poi/hdgf/chunks/ChunkHeader.java,
// ChunkHeaderV4V5.java, ChunkHeaderV6.java, ChunkHeaderV11.java,
// ChunkTrailer.java, ChunkSeparator.java, Chunk.java and ChunkFactory.java.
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
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/xo/ivy"
)

// ChunkHeader is the header of a chunk.
type ChunkHeader struct {
	// Type is the type of the chunk, which sets the data that it holds.
	Type uint32
	// ID is the ID or the index of the chunk.
	ID uint32
	// Length is the length of the chunk, without its header, its trailer
	// and its separator.
	Length int
	// Unknown1 is the third field of the header. A value that is not 0
	// marks a chunk with a trailer, and libvisio calls it the list.
	Unknown1 uint32
	// Unknown2 and Unknown3 are the last two fields of the header. In
	// Visio 6 and later, libvisio calls Unknown2 the level of the chunk.
	Unknown2 int16
	Unknown3 uint8

	version int
}

// headerSize returns the size of a chunk header for the version of the
// document: 19 bytes from Visio 6, 12 bytes in Visio 4 and 5.
func headerSize(version int) int {
	if version >= 6 {
		return 19
	}
	return 12
}

// createChunkHeader reads the chunk header at offset of data, for the
// version of the document.
func createChunkHeader(version int, data []byte, offset int) (ChunkHeader, error) {
	h := ChunkHeader{version: version}
	switch {
	case version >= 6:
		if offset+19 > len(data) {
			return h, fmt.Errorf("chunk header at %d past the data: %w", offset, ivy.ErrFormat)
		}
		b := data[offset:]
		h.Type = binary.LittleEndian.Uint32(b)
		h.ID = binary.LittleEndian.Uint32(b[4:])
		h.Unknown1 = binary.LittleEndian.Uint32(b[8:])
		length := binary.LittleEndian.Uint32(b[12:])
		if length > math.MaxInt32 {
			return h, fmt.Errorf("chunk of %d bytes: %w", length, ivy.ErrFormat)
		}
		h.Length = int(length)
		h.Unknown2 = int16(binary.LittleEndian.Uint16(b[16:]))
		h.Unknown3 = b[18]
	case version == 5 || version == 4:
		if offset+12 > len(data) {
			return h, fmt.Errorf("chunk header at %d past the data: %w", offset, ivy.ErrFormat)
		}
		b := data[offset:]
		h.Type = uint32(int16(binary.LittleEndian.Uint16(b)))
		h.ID = uint32(int16(binary.LittleEndian.Uint16(b[2:])))
		h.Unknown2 = int16(b[4])
		h.Unknown3 = b[5]
		h.Unknown1 = uint32(int16(binary.LittleEndian.Uint16(b[6:])))
		length := binary.LittleEndian.Uint32(b[8:])
		if length > math.MaxInt32 {
			return h, fmt.Errorf("chunk of %d bytes: %w", length, ivy.ErrFormat)
		}
		h.Length = int(length)
	default:
		return h, fmt.Errorf("visio file of version %d: %w", version, ErrOldVersion)
	}
	return h, nil
}

// SizeInBytes returns the size of the header.
func (h ChunkHeader) SizeInBytes() int {
	return headerSize(h.version)
}

// HasTrailer reports whether the chunk has a trailer. Visio 4 and 5 never
// have trailers.
func (h ChunkHeader) HasTrailer() bool {
	if h.version < 6 {
		return false
	}
	switch h.Type {
	case 0x2c, 0x65, 0x66, 0x69, 0x6a, 0x6b, 0x70, 0x71:
		return true
	}
	return h.Unknown1 != 0
}

// HasSeparator reports whether the chunk has a separator. Only Visio 11
// and later have separators.
func (h ChunkHeader) HasSeparator() bool {
	if h.version <= 6 {
		return false
	}
	switch h.Type {
	case 0x1f, 0xc9:
		// "for some reason, there are two types that don't have a
		// separator despite the flags that indicate they do"
		return false
	case 0x2d:
		// ivy: POI gives a separator to a name of the name list at the
		// level 3. The name of the shape "Pipe flow arrow" of the UML
		// diagram 44501e.vsd has none, and the next chunk follows its
		// data. libvisio also reads a name without a separator.
		return false
	case 0x69:
		return true
	case 0xa9, 0xaa, 0xb4, 0xb6:
		if h.Unknown2 == 2 && h.Unknown3 == 0x54 {
			return true
		}
	}
	if h.Unknown2 == 2 && h.Unknown3 == 0x55 || h.Unknown2 == 3 && h.Unknown3 != 0x50 {
		return true
	}
	// if there is a trailer, there is a separator
	return h.HasTrailer()
}

// UTF16 reports whether the strings of the chunk are in UTF-16LE, as from
// Visio 11. The strings of older versions are in the code page of their
// font.
func (h ChunkHeader) UTF16() bool {
	return h.version > 6
}

// Chunk is a chunk: its header, its data, and the commands that the table
// chunks_parse_cmds.tbl names in its data.
type Chunk struct {
	Header ChunkHeader
	// Data is the data of the chunk, without its header, its trailer and
	// its separator.
	Data []byte
	// Trailer and Separator are the 8 bytes of the trailer and the 4 bytes
	// of the separator, or nil.
	Trailer, Separator []byte
	// Name is the name of the chunk from the table, or "".
	Name     string
	Commands []Command
}

// OnDiskSize returns the size of the chunk, with its header, its trailer
// and its separator.
func (c *Chunk) OnDiskSize() int {
	return c.Header.SizeInBytes() + len(c.Data) + len(c.Trailer) + len(c.Separator)
}

// Command is a value of a chunk that the table describes. "In order to
// make things fun, all the chunk actually stores is the value of the
// command."
type Command struct {
	Definition CommandDefinition
	// Value is a bool, a byte, a float64, a string, an int16, an int32,
	// or the offset of the blocks as an int, or nil.
	Value any
}

// CommandDefinition is a line of the table: the type of the value, its
// offset and its name.
type CommandDefinition struct {
	Type   int
	Offset int
	Name   string
}

// processCommands reads the commands of the definitions from the data of
// the chunk.
func (c *Chunk) processCommands(defs []CommandDefinition) {
	for _, def := range defs {
		typ, offset := def.Type, def.Offset
		// the virtual commands
		switch typ {
		case 10:
			c.Name = def.Name
			continue
		case 18:
			continue
		}
		cmd := Command{Definition: def}
		// "bizarrely, many of the offsets are from the start of the
		// header, not from the start of the chunk body"
		switch typ {
		case 0, 1, 2, 3, 4, 5, 6, 7, 11, 21, 12, 16, 17, 28, 29:
		default:
			if offset >= 19 {
				offset -= 19
			}
		}
		data := c.Data
		if offset >= len(data) {
			continue
		}
		switch typ {
		case 0, 1, 2, 3, 4, 5, 6, 7:
			// a flag at the bit 0 to 7
			cmd.Value = data[offset]>>typ&1 == 1
		case 8:
			cmd.Value = data[offset]
		case 9:
			if offset+8 <= len(data) {
				cmd.Value = math.Float64frombits(binary.LittleEndian.Uint64(data[offset:]))
			}
		case 12:
			// a string that starts 8 bytes into the data and ends at the end
			// of the data or at 00 00
			if len(data) < 8 {
				cmd.Value = ""
				break
			}
			startsAt := 8
			endsAt := startsAt
			for j := startsAt; j < len(data)-1 && endsAt == startsAt; j++ {
				if data[j] == 0 && data[j+1] == 0 {
					endsAt = j
				}
			}
			if endsAt == startsAt {
				endsAt = len(data)
			}
			cmd.Value = c.Header.decode(data[startsAt:endsAt])
		case 25:
			if offset+2 <= len(data) {
				cmd.Value = int16(binary.LittleEndian.Uint16(data[offset:]))
			}
		case 26:
			if offset+4 <= len(data) {
				cmd.Value = int32(binary.LittleEndian.Uint32(data[offset:]))
			}
		case 11, 21:
			// the offset of the blocks
			if offset < len(data)-3 {
				cmd.Value = int(binary.LittleEndian.Uint32(data[offset:]))
			}
		}
		c.Commands = append(c.Commands, cmd)
	}
}

// decode decodes a string of the chunk: UTF-16LE from Visio 11, and bytes
// of ASCII before.
func (h ChunkHeader) decode(b []byte) string {
	if !h.UTF16() {
		return string(b)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

//go:embed chunks_parse_cmds.tbl
var chunkTable []byte

var (
	definitionsOnce sync.Once
	definitions     map[uint32][]CommandDefinition
	definitionsErr  error
)

// chunkCommandDefinitions returns the definitions of the commands of each
// type of chunk, from chunks_parse_cmds.tbl.
func chunkCommandDefinitions() (map[uint32][]CommandDefinition, error) {
	definitionsOnce.Do(func() {
		definitions, definitionsErr = processChunkParseCommands(chunkTable)
	})
	return definitions, definitionsErr
}

// processChunkParseCommands reads the table of the definitions of the
// commands.
func processChunkParseCommands(tbl []byte) (map[uint32][]CommandDefinition, error) {
	defs := make(map[uint32][]CommandDefinition)
	inp := bufio.NewScanner(bytes.NewReader(tbl))
	for inp.Scan() {
		line := inp.Text()
		if line == "" || strings.ContainsAny(line[:1], "# \t") {
			continue
		}
		// start xxx
		rest, ok := strings.CutPrefix(line, "start ")
		chunkType, err := strconv.ParseUint(rest, 10, 32)
		if !ok || err != nil {
			return nil, fmt.Errorf("expecting start xxx, found %q", line)
		}
		var defsL []CommandDefinition
		for inp.Scan() {
			line := inp.Text()
			if strings.HasPrefix(line, "end") {
				break
			}
			fields := strings.SplitN(line, " ", 3)
			if len(fields) != 3 {
				return nil, fmt.Errorf("reading the definition %q", line)
			}
			defType, err1 := strconv.Atoi(fields[0])
			offset, err2 := strconv.Atoi(fields[1])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("reading the definition %q", line)
			}
			defsL = append(defsL, CommandDefinition{Type: defType, Offset: offset, Name: fields[2]})
		}
		defs[uint32(chunkType)] = defsL
	}
	if err := inp.Err(); err != nil {
		return nil, fmt.Errorf("reading the chunk table: %w", err)
	}
	return defs, nil
}

// maxRecordLength bounds a chunk, as the MAX_RECORD_LENGTH of
// ChunkFactory.
const maxRecordLength = 1_000_000

// chunkFactory creates the chunks of the version of the document.
type chunkFactory struct {
	version int
	defs    map[uint32][]CommandDefinition
}

// createChunk creates the chunk at offset of data.
func (f chunkFactory) createChunk(data []byte, offset int) (*Chunk, error) {
	header, err := createChunkHeader(f.version, data, offset)
	if err != nil {
		return nil, err
	}
	hs := header.SizeInBytes()
	// how far up to look
	endOfDataPos := offset + header.Length + hs
	// make sure that there is enough data, and tweak the length
	if endOfDataPos > len(data) {
		endOfDataPos = len(data)
		header.Length = len(data) - offset - hs
		if header.HasTrailer() {
			header.Length -= 8
			endOfDataPos -= 8
		}
		if header.HasSeparator() {
			header.Length -= 4
			endOfDataPos -= 4
		}
	}
	if header.Length < 0 {
		return nil, fmt.Errorf("chunk with a negative length %d: %w", header.Length, ivy.ErrFormat)
	}
	if header.Length > maxRecordLength {
		return nil, fmt.Errorf("chunk of %d bytes: %w", header.Length, ivy.ErrLimit)
	}
	chunk := &Chunk{Header: header}
	if header.HasTrailer() && endOfDataPos <= len(data)-8 {
		chunk.Trailer = data[endOfDataPos : endOfDataPos+8]
		endOfDataPos += 8
	}
	if header.HasSeparator() && endOfDataPos <= len(data)-4 {
		chunk.Separator = data[endOfDataPos : endOfDataPos+4]
	}
	chunk.Data = data[offset+hs : offset+hs+header.Length]
	chunk.processCommands(f.defs[header.Type])
	return chunk, nil
}
