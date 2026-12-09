// Port of Apache POI (Apache-2.0), at the commit
// 8d9b40ac4cb62b1c61759c900fb422abfeac4367:
// poi-scratchpad/src/main/java/org/apache/poi/hdgf/pointers/Pointer.java,
// PointerFactory.java, PointerV5.java and PointerV6.java.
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
	"encoding/binary"
	"fmt"

	"github.com/xo/ivy"
)

// Pointer holds the metadata and the offset of a block elsewhere in the
// file: a stream.
type Pointer struct {
	Type    uint32
	Address uint32
	Offset  uint32
	Length  uint32
	Format  uint16
	// v5 reports a pointer of Visio 5, which has 16 bytes, not 18.
	v5 bool
}

// isFormatBetween reports whether lo <= format < hi.
func (p Pointer) isFormatBetween(lo, hi uint16) bool {
	return lo <= p.Format && p.Format < hi
}

// HasStrings reports whether the stream of the pointer holds strings.
func (p Pointer) HasStrings() bool {
	return p.isFormatBetween(0x40, 0x50)
}

// HasPointers reports whether the stream of the pointer holds pointers.
func (p Pointer) HasPointers() bool {
	if p.v5 {
		switch p.Type {
		case 20:
			return true
		case 22:
			return false
		}
		return p.isFormatBetween(0x1d, 0x1f) || p.isFormatBetween(0x50, 0x60)
	}
	return p.Type == 20 || p.isFormatBetween(0x1d, 0x1f) || p.isFormatBetween(0x50, 0x60)
}

// HasChunks reports whether the stream of the pointer holds chunks.
func (p Pointer) HasChunks() bool {
	if p.v5 {
		switch p.Type {
		case 21, 24:
			return true
		}
	}
	return p.isFormatBetween(0xd0, 0xdf)
}

// Compressed reports whether the stream of the pointer is compressed:
// "apparently, it's the second least significant bit".
func (p Pointer) Compressed() bool {
	return p.Format&2 > 0
}

// sizeInBytes returns the size of the pointer on the disk: 18 bytes from
// Visio 6, 16 bytes in Visio 5.
func (p Pointer) sizeInBytes() int {
	if p.v5 {
		return 16
	}
	return 18
}

// numPointersOffset returns where the stream data holds the number of its
// pointers. Visio 6 stores it as the first value of the stream, and in
// Visio 5 it depends on the type of the pointer.
func (p Pointer) numPointersOffset(data []byte) (int, error) {
	if p.v5 {
		switch p.Type {
		case 0x1d, 0x4e:
			return 30, nil
		case 0x1e:
			return 54, nil
		case 0x14:
			return 130, nil
		}
		return 10, nil
	}
	if len(data) < 4 {
		return 0, fmt.Errorf("stream of %d bytes without pointers: %w", len(data), ivy.ErrFormat)
	}
	off := binary.LittleEndian.Uint32(data)
	if off > uint32(len(data)) {
		return 0, fmt.Errorf("pointers at %d past the stream of %d bytes: %w", off, len(data), ivy.ErrFormat)
	}
	return int(off), nil
}

// numPointers returns the number of the pointers at offset of the stream
// data: 32 bits from Visio 6, 16 bits in Visio 5.
func (p Pointer) numPointers(offset int, data []byte) (int, error) {
	if p.v5 {
		if offset+2 > len(data) {
			return 0, fmt.Errorf("pointer count at %d past the stream: %w", offset, ivy.ErrFormat)
		}
		return int(int16(binary.LittleEndian.Uint16(data[offset:]))), nil
	}
	if offset+4 > len(data) {
		return 0, fmt.Errorf("pointer count at %d past the stream: %w", offset, ivy.ErrFormat)
	}
	n := binary.LittleEndian.Uint32(data[offset:])
	if n > uint32(len(data)) {
		return 0, fmt.Errorf("%d pointers in a stream of %d bytes: %w", n, len(data), ivy.ErrFormat)
	}
	return int(n), nil
}

// postNumPointersSkip returns the bytes after the start of the number of
// the pointers: 4 bytes of the number and 4 unknown bytes from Visio 6, 2
// bytes of the number in Visio 5.
func (p Pointer) postNumPointersSkip() int {
	if p.v5 {
		return 2
	}
	return 8
}

// maxPointers bounds the pointers of a stream, as MAX_NUMBER_OF_POINTERS
// of PointerFactory.
const maxPointers = 100_000

// pointerFactory creates the pointers for the version of the file.
type pointerFactory struct {
	version int
}

// createPointer reads one pointer from the data at offset.
func (f pointerFactory) createPointer(data []byte, offset int) (Pointer, error) {
	var p Pointer
	switch {
	case f.version >= 6:
		if offset < 0 || offset+18 > len(data) {
			return p, fmt.Errorf("pointer at %d past the data of %d bytes: %w", offset, len(data), ivy.ErrFormat)
		}
		b := data[offset:]
		p.Type = binary.LittleEndian.Uint32(b)
		p.Address = binary.LittleEndian.Uint32(b[4:])
		p.Offset = binary.LittleEndian.Uint32(b[8:])
		p.Length = binary.LittleEndian.Uint32(b[12:])
		p.Format = binary.LittleEndian.Uint16(b[16:])
	case f.version == 5:
		if offset < 0 || offset+16 > len(data) {
			return p, fmt.Errorf("pointer at %d past the data of %d bytes: %w", offset, len(data), ivy.ErrFormat)
		}
		b := data[offset:]
		p.v5 = true
		p.Type = uint32(binary.LittleEndian.Uint16(b))
		p.Format = binary.LittleEndian.Uint16(b[2:])
		p.Address = binary.LittleEndian.Uint32(b[4:])
		p.Offset = binary.LittleEndian.Uint32(b[8:])
		p.Length = binary.LittleEndian.Uint32(b[12:])
	default:
		return p, fmt.Errorf("visio file of version %d: %w", f.version, ErrOldVersion)
	}
	return p, nil
}

// createContainerPointers reads the child pointers of the stream data of
// the pointer parent. It returns at most limit pointers.
func (f pointerFactory) createContainerPointers(parent Pointer, data []byte, limit int) ([]Pointer, error) {
	numPointersOffset, err := parent.numPointersOffset(data)
	if err != nil {
		return nil, err
	}
	numPointers, err := parent.numPointers(numPointersOffset, data)
	if err != nil {
		return nil, err
	}
	skip := parent.postNumPointersSkip()
	if numPointers < 0 {
		return nil, fmt.Errorf("negative count of pointers %d: %w", numPointers, ivy.ErrFormat)
	}
	if numPointers > min(maxPointers, limit) {
		return nil, fmt.Errorf("stream of %d pointers: %w", numPointers, ivy.ErrLimit)
	}
	pos := numPointersOffset + skip
	childPointers := make([]Pointer, 0, numPointers)
	for range numPointers {
		p, err := f.createPointer(data, pos)
		if err != nil {
			return nil, err
		}
		childPointers = append(childPointers, p)
		pos += p.sizeInBytes()
	}
	return childPointers, nil
}
