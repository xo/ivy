// Copyright (c) The Hayro Authors
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports the tests of hayro-syntax src/xref.rs.

package syntax

import (
	"fmt"
	"math"
	"strconv"
	"testing"
)

func TestCircularPrevChain(t *testing.T) {
	pdf := []byte("%PDF-1.0\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	pos := strconv.Itoa(len(pdf))
	pdf = append(pdf, "xref\n0 1\n0000000000 65535 f \r\ntrailer\n<< /Size 1 /Root 1 0 R /Prev "+pos+" >>\nstartxref\n"+pos+"\n%%EOF"...)
	m := xrefMap{}
	xrefPos, ok := findLastXRefPos(pdf)
	if !ok {
		t.Fatal("no startxref")
	}
	if _, ok := populateXRefImpl(pdf, xrefPos, m, defaultDecodeEnv()); ok {
		t.Error("populateXRefImpl of a circular chain succeeded")
	}
}

func TestHybridXRefIgnoresPrevOfSupplement(t *testing.T) {
	prev := "0"
	data := []byte("xref\n1 3\n0000000011 00000 n \n0000000012 00000 n \n0000000013 00000 n \ntrailer\n<< /Size 4 >>\n")
	stm := strconv.Itoa(len(data))
	data = append(data, "4 0 obj\n<< /Type /XRef /Size 5 /W [1 1 0] /Index [2 2] /Prev "+prev+" /Length 4 >>\n"+
		"stream\n\x01\x16\x01\x17\nendstream\nendobj\n"...)
	table := len(data)
	data = append(data, "xref\n3 1\n0000000033 00000 n \ntrailer\n<< /Size 5 /Prev "+prev+" /XRefStm "+stm+" >>\n"...)
	checkXRefOffsets(t, data, table, map[uint32]int{1: 11, 2: 22, 3: 33})
}

func TestHybridXRefSupplementSharedByTwoSections(t *testing.T) {
	data := []byte("3 0 obj\n<< /Type /XRef /Size 4 /W [1 1 0] /Index [1 1] /Length 2 >>\nstream\n\x01\x15\nendstream\nendobj\n")
	prev := strconv.Itoa(len(data))
	data = append(data, "xref\n2 1\n0000000012 00000 n \ntrailer\n<< /Size 4 /XRefStm 0 >>\n"...)
	table := len(data)
	data = append(data, "xref\n4 1\n0000000034 00000 n \ntrailer\n<< /Size 5 /Prev "+prev+" /XRefStm 0 >>\n"...)
	checkXRefOffsets(t, data, table, map[uint32]int{1: 21, 2: 12, 4: 34})
}

// checkXRefOffsets reads the xref sections of data from pos, and checks the
// offset of each object of want.
func checkXRefOffsets(t *testing.T, data []byte, pos int, want map[uint32]int) {
	t.Helper()
	m := xrefMap{}
	if _, ok := populateXRefImpl(data, pos, m, defaultDecodeEnv()); !ok {
		t.Fatal("populateXRefImpl failed")
	}
	for obj, offset := range want {
		if got := m[NewObjectIdentifier(obj, 0)]; got != (entryType{offset: offset}) {
			t.Errorf("object %d: %+v, want offset %d", obj, got, offset)
		}
	}
}

func TestFallbackDoesNotProbeStreamData(t *testing.T) {
	for _, tc := range []struct{ length, end string }{
		{"3", "endstream\nendobj"},
		{"4 0 R", "endstream\nendobj"},
		{"9999", "endstream\nendobj"},
		{"3", "endobj"},
		{"3", "endstream"},
	} {
		data := []byte("1 0 obj\n<< /Length " + tc.length + " >>\nstream\n<<)\n" + tc.end + "\n" +
			"2 0 obj\n<< /Length 3 >>\nstream\n>>\x7f\nendstream\nendobj\n" +
			"3 0 obj\nnull\nendobj\n")
		m, _, _ := fallbackXRefMap(data, nil, defaultDecodeEnv())
		for _, obj := range []uint32{2, 3} {
			if _, ok := m[NewObjectIdentifier(obj, 0)]; !ok {
				t.Errorf("length %s, end %q: object %d is missing", tc.length, tc.end, obj)
			}
		}
	}
}

// objectsInStreamDataPDF is a broken file whose stream holds the text of an
// object.
const objectsInStreamDataPDF = "1 0 obj\n42\nendobj\n2 0 obj\n<< /Length 17 >>\nstream\n1 0 obj\n43\nendobj\nendstream\nendobj\n"

func TestFallbackIgnoresObjectsInStreamData(t *testing.T) {
	m, _, _ := fallbackXRefMap([]byte(objectsInStreamDataPDF), nil, defaultDecodeEnv())
	if got := m[NewObjectIdentifier(1, 0)]; got != (entryType{offset: 0}) {
		t.Errorf("object 1: %+v, want offset 0", got)
	}
}

func TestFindLastXRefUsesLastStartxref(t *testing.T) {
	got, ok := findLastXRefPos([]byte("%PDF-1.0\nstartxref\n5\n%%EOF\nstartxref\n42\n%%EOF"))
	if !ok || got != 42 {
		t.Fatalf("got %d, %v", got, ok)
	}
}

func TestXRefTableTrailerRejectsOverflowingEntrySkip(t *testing.T) {
	r := NewReader([]byte("xref\n0 999999999999999999999\ntrailer\n<<>>"))
	if _, ok := readXRefTableTrailer(r, DummyReaderContext()); ok {
		t.Fatal("accepted")
	}
}

// offsetBeforeHeaderPDF returns a file whose xref table points object 2 at
// the end of the line before its header.
func offsetBeforeHeaderPDF() []byte {
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Pages 2 0 R >>\nendobj\n")
	offset := len(pdf) - 1
	pdf = append(pdf, "2 0 obj\n1\nendobj\n2 0 obj\n2\nendobj\n"...)
	xrefPos := len(pdf)
	return fmt.Appendf(pdf, "xref\n0 3\n0000000000 65535 f \n0000000008 00000 n \n%010d 00000 n \n"+
		"trailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF", offset, xrefPos)
}

func TestXRefOffsetBeforeObjectHeader(t *testing.T) {
	x, err := rootXRef(offsetBeforeHeaderPDF(), nil, defaultDecodeEnv())
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := x.Get[int32](NewObjectIdentifier(2, 0)); !ok || got != 1 {
		t.Errorf("object 2 = %d, %v, want 1", got, ok)
	}
}

func TestXRefStreamSubsectionRejectsOverflowingObjectNumber(t *testing.T) {
	m := xrefMap{}
	if xrefStreamSubsection(NewReader([]byte{1, 0, 1, 0}), math.MaxUint32, 2, 1, 1, 0, m) {
		t.Fatal("accepted")
	}
	if _, ok := m[NewObjectIdentifier(math.MaxUint32, 0)]; !ok {
		t.Fatal("the first entry is missing")
	}
}

// objectStream is object_stream in the tests of hayro-syntax src/xref.rs.
func objectStream(t *testing.T, count int, header, body string) *ObjectStream {
	t.Helper()
	first := len(header)
	data := "<< /N " + strconv.Itoa(count) + " /First " + strconv.Itoa(first) + " /Length " + strconv.Itoa(first+len(body)) +
		" >> stream\n" + header + body + "\nendstream"
	stream, ok := NewReader([]byte(data)).ReadIndirect[Stream](DummyReaderContext())
	if !ok {
		t.Fatal("cannot read the stream")
	}
	objects, ok := newObjectStream(stream)
	if !ok {
		t.Fatal("cannot read the object stream")
	}
	return objects
}

func TestObjectStreamHeaderEndsAtFirst(t *testing.T) {
	objects := objectStream(t, 2, "1 0 ", "2 4 42")
	if _, ok := objects.objNumber(1); ok {
		t.Error("objNumber(1) succeeded, want false")
	}
}

func TestObjectStreamMemberEndsAtNextStart(t *testing.T) {
	objects := objectStream(t, 2, "1 0 2 3 ", "(a 42)")
	ctx := DummyReaderContext()
	if _, ok := objectStreamGet[String](objects, 0, ctx); ok {
		t.Error("get(0) succeeded, want false")
	}
	if v, ok := objectStreamGet[uint32](objects, 1, ctx); !ok || v != 42 {
		t.Errorf("get(1) = %v, %v, want 42", v, ok)
	}
}

func TestObjectStreamDuplicateAndEmptySlots(t *testing.T) {
	objects := objectStream(t, 4, "1 0 2 0 3 2 4 4 ", "11  42")
	ctx := DummyReaderContext()
	if v, ok := objectStreamGet[uint32](objects, 0, ctx); !ok || v != 11 {
		t.Errorf("get(0) = %v, %v, want 11", v, ok)
	}
	if _, ok := objectStreamGet[Object](objects, 1, ctx); ok {
		t.Error("get(1) succeeded, want false")
	}
	if _, ok := objectStreamGet[Object](objects, 2, ctx); ok {
		t.Error("get(2) succeeded, want false")
	}
	if v, ok := objectStreamGet[uint32](objects, 3, ctx); !ok || v != 42 {
		t.Errorf("get(3) = %v, %v, want 42", v, ok)
	}
}
