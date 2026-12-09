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

// Package quill reads the stream Quill/QuillSub/CONTENTS of a Publisher
// file: the table of its parts, which Apache POI calls bits, the text of
// the stories in UTF-16, and the parts of the type PLC, with the
// hyperlinks.
//
// The package ports the package org.apache.poi.hpbf.model of Apache POI
// (poi-scratchpad), at the commit 8d9b40ac4cb62b1c61759c900fb422abfeac4367,
// with the notes of "A Guide to the Publisher File Format" of POI (D94).
// next.go is the code of ivy, not a port.
package quill

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// This file ports model/QuillContents.java and model/qcbits/QCBit.java.

var le = binary.LittleEndian

// ErrFormat is the error of a stream that is not a Quill CONTENTS stream.
var ErrFormat = errors.New("quill contents")

// magic starts the stream.
const magic = "CHNKINK "

// The table of the parts.
const (
	tableStart = 0x20
	entrySize  = 24
	maxEntries = 20
)

// Bit is a part of the stream, a QCBit of POI.
type Bit struct {
	// ThingType is the type of the thing, such as TEXT, FONT or TOKN.
	ThingType string
	// BitType is the type of the data of the bit, such as TEXT or "PLC ".
	BitType string
	// Data is the data of the bit, a slice of the stream.
	Data []byte
	// OptA, OptB and OptC are the three values of the entry of the table.
	// OptA is the number of the thing among the things of its type.
	OptA, OptB, OptC int
	// DataOffset is the offset of the data in the stream.
	DataOffset int
	// Text is the text of a bit of the type TEXT, and PLC the parts of a
	// bit of the type "PLC ". Each is nil for another type.
	Text *TextBit
	PLC  *PLCBit
}

// Length returns the length of the data of the bit.
func (b *Bit) Length() int {
	return len(b.Data)
}

// Contents is the stream Quill/QuillSub/CONTENTS, a QuillContents of POI.
type Contents struct {
	data []byte
	bits []*Bit
}

// NewContents reads the stream data. It returns an error that wraps
// ErrFormat if the stream does not start with "CHNKINK ", or if an entry
// of its table points out of the stream.
func NewContents(data []byte) (*Contents, error) {
	// Check first 8 bytes
	if len(data) < tableStart || string(data[:8]) != magic {
		return nil, fmt.Errorf("expecting %q: %w", magic, ErrFormat)
	}
	// Ignore the next 24, for now at least

	// Now, parse all our QC Bits
	c := &Contents{data: data, bits: make([]*Bit, maxEntries)}
	for i := range maxEntries {
		offset := tableStart + i*entrySize
		bit, err := readEntry(data, offset)
		if err != nil {
			return nil, err
		}
		c.bits[i] = bit
	}
	return c, nil
}

// readEntry reads the entry of the table at the offset, or returns nil for
// an entry without data.
func readEntry(data []byte, offset int) (*Bit, error) {
	if offset+entrySize > len(data) || data[offset] != 0x18 || data[offset+1] != 0x00 {
		// Doesn't have data
		return nil, nil
	}
	// Has some data
	thingType := string(data[offset+2 : offset+6])
	optA := int(le.Uint16(data[offset+6:]))
	optB := int(le.Uint16(data[offset+8:]))
	optC := int(le.Uint16(data[offset+10:]))
	bitType := string(data[offset+12 : offset+16])
	from := uint64(le.Uint32(data[offset+16:]))
	n := uint64(le.Uint32(data[offset+20:]))
	if from > uint64(len(data)) || n > uint64(len(data))-from {
		return nil, fmt.Errorf("bit %q of %d bytes at %d past the end of the stream: %w", thingType, n, from, ErrFormat)
	}
	bitData := data[from : from+n]

	// Create
	bit := &Bit{
		ThingType:  thingType,
		BitType:    bitType,
		Data:       bitData,
		OptA:       optA,
		OptB:       optB,
		OptC:       optC,
		DataOffset: int(from),
	}
	switch bitType {
	case "TEXT":
		bit.Text = &TextBit{data: bitData}
	case "PLC ":
		// bug 60685: fall back so that the rest of the document can be
		// read
		if plc, err := NewPLCBit(bitData); err == nil {
			bit.PLC = plc
		}
	}
	return bit, nil
}

// Bits returns the bits of the table. A nil bit is an entry without data.
func (c *Contents) Bits() []*Bit {
	return c.bits
}

// Data returns the whole stream.
func (c *Contents) Data() []byte {
	return c.data
}
