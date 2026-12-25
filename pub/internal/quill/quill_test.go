package quill

import (
	"encoding/binary"
	"errors"
	"testing"
	"unicode/utf16"
)

// entry writes an entry of a table of the parts at the offset at of b.
func entry(b []byte, at int, thing, bit string, optA, from, n int) {
	binary.LittleEndian.PutUint16(b[at:], 0x18)
	copy(b[at+2:], thing)
	binary.LittleEndian.PutUint16(b[at+6:], uint16(optA))
	copy(b[at+12:], bit)
	binary.LittleEndian.PutUint32(b[at+16:], uint32(from))
	binary.LittleEndian.PutUint32(b[at+20:], uint32(n))
}

// utf16le returns s in UTF-16LE.
func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// stream returns a stream with the parts TEXT and a PLC of the type 4 in
// its first table, and the part FONT in a second table.
func stream() []byte {
	b := make([]byte, 0x300)
	copy(b, magic)
	binary.LittleEndian.PutUint16(b[0x1A:], 2)
	binary.LittleEndian.PutUint32(b[0x1C:], 0x100)
	text := utf16le("Hello\rWorld\r")
	copy(b[0x200:], text)
	entry(b, 0x20, "TEXT", "TEXT", 0, 0x200, len(text))
	plc := binary.LittleEndian.AppendUint32(nil, 1)
	plc = binary.LittleEndian.AppendUint32(plc, PLCType4)
	plc = append(plc, make([]byte, 8)...)
	plc = binary.LittleEndian.AppendUint32(plc, 3)
	plc = binary.LittleEndian.AppendUint32(plc, 7)
	copy(b[0x240:], plc)
	entry(b, 0x38, "STRS", "PLC ", 0, 0x240, len(plc))
	// the second table
	binary.LittleEndian.PutUint16(b[0x102:], 1)
	binary.LittleEndian.PutUint32(b[0x104:], 0xFFFFFFFF)
	entry(b, 0x108, "FONT", "FONT", 0, 0x280, 4)
	return b
}

func TestContents(t *testing.T) {
	c, err := NewContents(stream())
	if err != nil {
		t.Fatal(err)
	}
	bits := c.Bits()
	if len(bits) != maxEntries || bits[0] == nil || bits[1] == nil || bits[2] != nil {
		t.Fatalf("expected two bits of 20 entries, got: %v", bits)
	}
	if bits[0].Text == nil || bits[0].Text.Text() != "Hello\rWorld\r" {
		t.Errorf("expected the text, got: %+v", bits[0].Text)
	}
	plc := bits[1].PLC
	if plc == nil || plc.Count != 1 || plc.Type != PLCType4 || plc.ValA[0] != 3 || plc.ValB[0] != 7 {
		t.Errorf("expected a PLC of the type 4, got: %+v", plc)
	}
}

func TestAllBits(t *testing.T) {
	bits, err := AllBits(stream(), 100, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(bits) != 3 || bits[2].ThingType != "FONT" || bits[2].DataOffset != 0x280 {
		t.Fatalf("expected the bits of both tables, got: %v", bits)
	}
	if bits, _ := AllBits(stream(), 1, 1<<20); len(bits) != 1 {
		t.Errorf("expected the limit of the bits, got: %d", len(bits))
	}
	// a table that points to itself
	b := stream()
	binary.LittleEndian.PutUint32(b[0x104:], 0x100)
	if bits, err := AllBits(b, 100, 1<<20); err != nil || len(bits) != 3 {
		t.Errorf("expected the cycle to stop, got: %d, %v", len(bits), err)
	}
	if _, err := AllBits([]byte("not quill"), 100, 1<<20); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
}

func TestEntryOutOfStream(t *testing.T) {
	b := stream()
	entry(b, 0x20, "TEXT", "TEXT", 0, 0x2F0, 0x100)
	if _, err := NewContents(b); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat, got: %v", err)
	}
	bits, err := AllBits(b, 100, 1<<20)
	if err != nil || len(bits) != 2 {
		t.Errorf("expected the other bits, got: %d, %v", len(bits), err)
	}
}

func TestPLCHyperlinks(t *testing.T) {
	// one hyperlink: the count, the type, 4 bytes, the start of the link,
	// the end of the text, then shorts up to 0x4C, then the link
	b := make([]byte, oneStartsAt)
	binary.LittleEndian.PutUint32(b, 1)
	binary.LittleEndian.PutUint32(b[4:], PLCType12)
	binary.LittleEndian.PutUint32(b[12:], 2)
	binary.LittleEndian.PutUint32(b[16:], 9)
	link := utf16le("http://x/")
	b = binary.LittleEndian.AppendUint16(b, uint16(len(link)/2))
	b = append(b, link...)
	p, err := NewPLCBit(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Hyperlinks) != 1 || p.Hyperlinks[0] != "http://x/" || p.TextStartAt(0) != 2 || p.AllTextEndAt() != 9 {
		t.Errorf("expected one hyperlink from 2 to 9, got: %+v", p)
	}
	if _, err := NewPLCBit(b[:oneStartsAt+4]); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat for a cut link, got: %v", err)
	}
	if _, err := NewPLCBit([]byte{1, 0, 0, 0, 99, 0, 0, 0}); !errors.Is(err, ErrFormat) {
		t.Errorf("expected ErrFormat for an unknown type, got: %v", err)
	}
}

// TestAllBitsLimits makes sure that AllBits counts each entry against
// maxBits, also an entry without data, and the bytes of each bit against
// maxBytes, also when the bits hold the same bytes (D125).
func TestAllBitsLimits(t *testing.T) {
	b := make([]byte, 0x2000)
	copy(b, magic)
	// a table of 65535 entries in a stream that holds 340 of them: 50
	// without data, then 50 that each hold the same 0x800 bytes
	binary.LittleEndian.PutUint16(b[0x1A:], 0xFFFF)
	binary.LittleEndian.PutUint32(b[0x1C:], 0xFFFFFFFF)
	for i := 50; i < 100; i++ {
		entry(b, 0x20+24*i, "FONT", "FONT", 0, 0x1000, 0x800)
	}
	if bits, err := AllBits(b, 60, 1<<20); err != nil || len(bits) != 10 {
		t.Errorf("expected 10 bits, got: %d, %v", len(bits), err)
	}
	if bits, err := AllBits(b, 1000, 10*0x800); err != nil || len(bits) != 10 {
		t.Errorf("expected 10 bits, got: %d, %v", len(bits), err)
	}
	if bits, err := AllBits(b, 1000, 1<<20); err != nil || len(bits) != 50 {
		t.Errorf("expected 50 bits, got: %d, %v", len(bits), err)
	}
}
