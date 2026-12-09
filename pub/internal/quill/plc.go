// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed with this
// work for additional information regarding copyright ownership. The ASF
// licenses this file to You under the Apache License, Version 2.0 (the
// "License"); you may not use this file except in compliance with the
// License. You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package quill

import (
	"fmt"
	"unicode/utf16"
)

// This file ports model/qcbits/QCPLCBit.java.

// maxPLCs is MAX_NUMBER_OF_PLCS.
const maxPLCs = 1000

// The types of the PLC bits that POI reads.
const (
	PLCType0  = 0
	PLCType4  = 4
	PLCType8  = 8
	PLCType12 = 12
)

// PLCBit is a bit of the type "PLC ", a QCPLCBit of POI. The exact format
// is determined by the type of the PLCs.
type PLCBit struct {
	// Count is the number of the PLCs, and Type their type.
	Count int
	Type  int
	// PreData is the data which goes before the main PLC entries. This is
	// apparently always made up of 2 byte unsigned ints, except for the
	// type 12.
	PreData []int
	// ValA is the first value of each PLC, normally 4 bytes, and ValB the
	// second value.
	ValA []int64
	ValB []int64
	// Hyperlinks are the URLs of the hyperlinks of the type 12.
	Hyperlinks []string
}

// NewPLCBit reads a PLC bit, createQCPLCBit of POI. It returns an error
// that wraps ErrFormat for a type that POI does not know, or for data that
// ends before the PLCs, where POI throws ArrayIndexOutOfBoundsException.
func NewPLCBit(data []byte) (*PLCBit, error) {
	r := plcReader{data: data}
	// First four bytes are the number
	n := r.u32(0)
	// Next four bytes are the type
	typ := r.u32(4)
	if r.err != nil {
		return nil, r.err
	}
	if n > maxPLCs {
		return nil, fmt.Errorf("%d PLCs, more than %d: %w", n, maxPLCs, ErrFormat)
	}
	p := &PLCBit{Count: int(n), Type: int(typ)}
	switch typ {
	case PLCType0:
		p.type0(&r)
	case PLCType4:
		p.type4(&r)
	case PLCType8:
		p.type8(&r)
	case PLCType12:
		p.type12(&r)
	default:
		return nil, fmt.Errorf("PLCs of type %d: %w", typ, ErrFormat)
	}
	if r.err != nil {
		return nil, r.err
	}
	return p, nil
}

// plcReader reads the little-endian integers of the data of a bit. It
// remembers the first read past the end, as the exception of POI.
type plcReader struct {
	data []byte
	err  error
}

func (r *plcReader) check(at, n int) bool {
	if r.err != nil {
		return false
	}
	if at < 0 || at+n > len(r.data) {
		r.err = fmt.Errorf("PLC bit of %d bytes read at %d: %w", len(r.data), at, ErrFormat)
		return false
	}
	return true
}

func (r *plcReader) u16(at int) int {
	if !r.check(at, 2) {
		return 0
	}
	return int(le.Uint16(r.data[at:]))
}

func (r *plcReader) u32(at int) uint32 {
	if !r.check(at, 4) {
		return 0
	}
	return le.Uint32(r.data[at:])
}

// preData reads n values of 2 bytes at 8.
func (r *plcReader) preData(n int) []int {
	pre := make([]int, n)
	for i := range pre {
		pre[i] = r.u16(8 + 2*i)
	}
	return pre
}

// type0 reads the type 0. Type 0 seem to be somewhat rare. They have 8
// bytes of pre-data, then 2x 2 byte values.
func (p *PLCBit) type0(r *plcReader) {
	// Grab our 4x pre-data
	p.PreData = r.preData(4)
	// And grab the 2 byte values
	p.ValA, p.ValB = make([]int64, p.Count), make([]int64, p.Count)
	for i := range p.Count {
		p.ValA[i] = int64(r.u16(16 + 4*i))
		p.ValB[i] = int64(r.u16(16 + 4*i + 2))
	}
}

// type4 reads the type 4. Type 4 is quite common. They have 8 bytes of
// pre-data, then 2x 4 byte values.
func (p *PLCBit) type4(r *plcReader) {
	// Grab our 4x pre-data
	p.PreData = r.preData(4)
	// And grab the 4 byte values
	p.ValA, p.ValB = make([]int64, p.Count), make([]int64, p.Count)
	for i := range p.Count {
		p.ValA[i] = int64(r.u32(16 + 8*i))
		p.ValB[i] = int64(r.u32(16 + 8*i + 4))
	}
}

// type8 reads the type 8. Type 8 is quite common. They have 14 bytes of
// pre-data, then 2x 4 byte values.
func (p *PLCBit) type8(r *plcReader) {
	// Grab our 7x pre-data
	p.PreData = r.preData(7)
	// And grab the 4 byte values
	p.ValA, p.ValB = make([]int64, p.Count), make([]int64, p.Count)
	for i := range p.Count {
		p.ValA[i] = int64(r.u32(22 + 8*i))
		p.ValB[i] = int64(r.u32(22 + 8*i + 4))
	}
}

// The places of the hyperlinks of the type 12.
const (
	oneStartsAt        = 0x4c
	twoStartsAt        = 0x68
	threePlusIncrement = 22
)

// type12 reads the type 12. Type 12 holds hyperlinks, and is very complex.
// There is normally one of these for each text area that contains at least
// one hyperlinks. The character offsets are relative to the start of the
// text area that this applies to.
func (p *PLCBit) type12(r *plcReader) {
	cnt := p.Count
	// How many hyperlinks do we really have?
	// (zero hyperlinks gets numberOfPLCs=1)
	links := cnt
	if len(r.data) == 0x34 {
		links = 0
	}
	// We have 4 bytes, then the start point of each hyperlink, then the end
	// point of the text.
	p.PreData = make([]int, 1+cnt+1)
	for i := range p.PreData {
		p.PreData[i] = int(r.u32(8 + i*4))
	}
	// Then we have a whole bunch of stuff, which grows with the number of
	// hyperlinks. For now, we think these are shorts
	at := 8 + 4 + cnt*4 + 4
	until := 0x34
	if cnt == 1 && links == 1 {
		until = oneStartsAt
	} else if cnt >= 2 {
		until = twoStartsAt + (cnt-2)*threePlusIncrement
	}
	if until > at {
		p.ValA = make([]int64, (until-at)/2)
	}
	for i := range p.ValA {
		p.ValA[i] = int64(r.u16(at + i*2))
	}
	p.ValB = []int64{}

	// Finally, we have a series of lengths + hyperlinks
	at = until
	p.Hyperlinks = make([]string, links)
	for i := range p.Hyperlinks {
		n := r.u16(at)
		first := r.u16(at + 2)
		if r.err != nil {
			return
		}
		if first == 0 {
			// Crazy special case. Length is in bytes, from the start.
			// Hyperlink appears to be empty
			p.Hyperlinks[i] = ""
			at += n
			continue
		}
		// Normal case. Length is in characters
		if !r.check(at+2, 2*n) {
			return
		}
		u := make([]uint16, n)
		for j := range u {
			u[j] = le.Uint16(r.data[at+2+2*j:])
		}
		p.Hyperlinks[i] = string(utf16.Decode(u))
		at += 2 + 2*n
	}
}

// TextStartAt returns where in the text, in characters, the hyperlink n
// starts to apply, from 0. This position is relative to the text area that
// this PLC bit applies to.
func (p *PLCBit) TextStartAt(n int) int {
	return p.PreData[1+n]
}

// AllTextEndAt returns where in the text this block of hyperlinks stops
// applying to. Normally, but not always the end of the text. This position
// is relative to the text area that this PLC bit applies to.
func (p *PLCBit) AllTextEndAt() int {
	return p.PreData[p.Count+1]
}
