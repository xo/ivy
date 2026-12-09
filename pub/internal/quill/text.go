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

import "unicode/utf16"

// This file ports model/qcbits/QCTextBit.java.

// TextBit is a bit of the type TEXT, a QCTextBit of POI. It holds the text
// of all the stories of the file, one after the other.
type TextBit struct {
	data []byte
}

// Text returns the text. The lines end with \r, not \n.
func (t *TextBit) Text() string {
	return string(utf16.Decode(t.Units()))
}

// Units returns the code units of the text in UTF-16, without a byte that
// ends the data in the middle of a unit.
func (t *TextBit) Units() []uint16 {
	u := make([]uint16, len(t.data)/2)
	for i := range u {
		u[i] = le.Uint16(t.data[2*i:])
	}
	return u
}
