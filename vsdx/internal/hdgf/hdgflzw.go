// Port of Apache POI (Apache-2.0), at the commit
// 8d9b40ac4cb62b1c61759c900fb422abfeac4367:
// poi-scratchpad/src/main/java/org/apache/poi/hdgf/HDGFLZW.java and its
// base class poi/src/main/java/org/apache/poi/util/LZWDecompresser.java.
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

// The parameters of the compression of Visio, which HDGFLZW gives to
// LZWDecompresser. A set bit of a flag byte marks a literal byte, a code
// is 3 bytes longer than its 4 bits say, and the position of a code is
// little endian.
const (
	codeLengthIncrease  = 3
	positionIsBigEndian = false
)

// adjustDictionaryOffset moves the position of a code by the shift of 18
// bytes of Visio.
func adjustDictionaryOffset(pntr int) int {
	if pntr > 4078 {
		return pntr - 4078
	}
	return pntr + 18
}

// decompress decodes the compression of Visio, "a slightly perverted
// version of LZW compression, with inverted meaning of flag byte and 0xFEE
// as an initial shift" (vsdump). It uses 12 bit codes and a dictionary of
// 4096 bytes, which starts empty. It returns an error that wraps
// ivy.ErrLimit when the output passes limit bytes.
func decompress(src []byte, limit int) ([]byte, error) {
	var buffer [4096]byte
	// populateDictionary of HDGFLZW leaves the dictionary empty
	pos := 0
	res := make([]byte, 0, min(len(src)*4, limit))
	i := 0
	for i < len(src) {
		flag := int(src[i])
		i++
		for mask := 1; mask < 0x100; mask <<= 1 {
			isMaskSet := flag&mask > 0
			// a set bit marks an uncompressed byte, as maskMeansCompressed
			// of HDGFLZW says
			if isMaskSet {
				// an uncompressed byte
				if i < len(src) {
					b := src[i]
					i++
					buffer[pos&4095] = b
					pos++
					res = append(res, b)
				}
			} else {
				// a compressed sequence of 16 bits
				if i+1 >= len(src) {
					i = len(src)
					break
				}
				dataIPt1, dataIPt2 := int(src[i]), int(src[i+1])
				i += 2
				length := dataIPt2&15 + codeLengthIncrease
				var pntr int
				if positionIsBigEndian {
					pntr = dataIPt1<<4 + dataIPt2>>4
				} else {
					pntr = dataIPt1 + (dataIPt2&0xf0)<<4
				}
				pntr = adjustDictionaryOffset(pntr)
				for j := range length {
					b := buffer[(pntr+j)&4095]
					buffer[(pos+j)&4095] = b
					res = append(res, b)
				}
				pos += length
			}
			if len(res) > limit {
				return nil, fmt.Errorf("compressed stream of more than %d bytes: %w", limit, ivy.ErrLimit)
			}
		}
	}
	return res, nil
}
