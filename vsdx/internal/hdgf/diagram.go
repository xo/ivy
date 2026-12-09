// Port of Apache POI (Apache-2.0), at the commit
// 8d9b40ac4cb62b1c61759c900fb422abfeac4367:
// poi-scratchpad/src/main/java/org/apache/poi/hdgf/HDGFDiagram.java,
// extractor/VisioTextExtractor.java and exceptions/OldVisioFormatException.java.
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

// Package hdgf reads the stream VisioDocument of a binary Visio file: its
// header, the pointers to its streams, the compression of a stream, the
// chunks of Visio 4 to 11 and their text. It is a port of the package
// org.apache.poi.hdgf of Apache POI (D94), with the table of the chunks
// chunks_parse_cmds.tbl of vsdump under its Apache-2.0 option.
//
// The package reads only the layers of the streams and the chunks. The
// package internal/vsd of vsdx reads the chunks into the model of a
// drawing.
package hdgf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/xo/ivy"
)

// ErrOldVersion reports a Visio file of a version that the package does not
// read: older than Visio 5 for the pointers, and older than Visio 4 for the
// chunks.
var ErrOldVersion = fmt.Errorf("old visio file: %w", ivy.ErrUnsupported)

// visioHeader starts the stream VisioDocument.
const visioHeader = "Visio (TM) Drawing\r\n"

// Diagram is the stream VisioDocument of a binary Visio file.
type Diagram struct {
	// Version is the version of the file: 5 for Visio 5, 6 for Visio 2000
	// and 2002, 11 for Visio 2003 to 2010.
	Version int
	// DocSize is the size of the document that its header gives.
	DocSize uint32
	// TrailerPointer points to the trailer stream, which is at the root of
	// the tree of the streams.
	TrailerPointer Pointer
	Trailer        *Stream
}

// New reads the stream VisioDocument docstream within the limits lim. It
// returns an error that wraps ivy.ErrFormat if the stream is not a Visio
// document, and ErrOldVersion for a version that it does not read.
func New(docstream []byte, lim ivy.Limits) (*Diagram, error) {
	lim = lim.WithDefaults()
	// make sure that it is really Visio
	if len(docstream) < 0x24 || !bytes.Equal(docstream[:20], []byte(visioHeader)) {
		return nil, fmt.Errorf("stream VisioDocument without the header of Visio: %w", ivy.ErrFormat)
	}
	d := &Diagram{
		// the version, 0x1a to 0x1b
		Version: int(int16(binary.LittleEndian.Uint16(docstream[0x1a:]))),
		// the size of the document, 0x1c to 0x1f
		DocSize: binary.LittleEndian.Uint32(docstream[0x1c:]),
	}
	defs, err := chunkCommandDefinitions()
	if err != nil {
		return nil, err
	}
	r := &reader{
		data:     docstream,
		pointers: pointerFactory{version: d.Version},
		chunks:   chunkFactory{version: d.Version, defs: defs},
		lim:      lim,
		seen:     make(map[streamKey]*Stream),
	}
	// the pointer to the trailer
	d.TrailerPointer, err = r.pointers.createPointer(docstream, 0x24)
	if err != nil {
		return nil, err
	}
	// then the trailer
	stream, err := r.createStream(d.TrailerPointer)
	if err != nil {
		return nil, err
	}
	if stream.Kind != Trailer {
		return nil, fmt.Errorf("stream of type %d is not a trailer: %w", d.TrailerPointer.Type, ivy.ErrFormat)
	}
	d.Trailer = stream
	// finally, find all the streams
	r.seen[streamKey{d.TrailerPointer.Offset, d.TrailerPointer.Length, d.TrailerPointer.Format}] = stream
	if err := r.findChildren(stream, 0); err != nil {
		if errors.Is(err, ivy.ErrLimit) {
			return nil, err
		}
		return nil, fmt.Errorf("reading the streams: %w", err)
	}
	return d, nil
}

// TopLevelStreams returns the streams that the trailer points to.
func (d *Diagram) TopLevelStreams() []*Stream {
	return d.Trailer.Children
}

// AllText returns the text of each chunk Text of the document that is not
// empty, in the order of the streams.
func (d *Diagram) AllText() []string {
	var text []string
	seen := make(map[*Stream]bool)
	var findText func(s *Stream)
	findText = func(s *Stream) {
		if s == nil || seen[s] {
			return
		}
		seen[s] = true
		for _, c := range s.Children {
			findText(c)
		}
		for _, chunk := range s.Chunks {
			if chunk.Name != "Text" || len(chunk.Commands) == 0 {
				continue
			}
			// the first command
			if str, ok := chunk.Commands[0].Value.(string); ok && str != "" && str != "\n" {
				text = append(text, str)
			}
		}
	}
	for _, s := range d.TopLevelStreams() {
		findText(s)
	}
	return text
}
