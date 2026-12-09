package hdgf

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
)

func TestDecompress(t *testing.T) {
	// three literals, then a code of 6 bytes from the position 0 of the
	// output, which is the position 4078 of the dictionary
	src := []byte{0x07, 'a', 'b', 'c', 0xee, 0xf3}
	got, err := decompress(src, 100)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abcabcabc" {
		t.Errorf("expected %q, got: %q", "abcabcabc", got)
	}
	if _, err := decompress(src, 5); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected %v, got: %v", ivy.ErrLimit, err)
	}
	// a truncated code ends the stream
	if got, err := decompress([]byte{0x00, 0xee}, 100); err != nil || len(got) != 0 {
		t.Errorf("expected nothing, got: %q, %v", got, err)
	}
}

func TestAdjustDictionaryOffset(t *testing.T) {
	for _, tt := range []struct{ in, want int }{{0, 18}, {4078, 4096}, {4079, 1}, {4095, 17}} {
		if got := adjustDictionaryOffset(tt.in); got != tt.want {
			t.Errorf("adjustDictionaryOffset(%d): expected %d, got: %d", tt.in, tt.want, got)
		}
	}
}

func TestChunkCommandDefinitions(t *testing.T) {
	defs, err := chunkCommandDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	xform := defs[0x9b]
	if len(xform) < 2 || xform[0].Name != "XForm" || xform[1].Name != "PinX" || xform[1].Offset != 20 {
		t.Fatalf("expected the commands of XForm, got: %v", xform)
	}
	text := defs[0x0e]
	if len(text) == 0 || text[0].Name != "Text" {
		t.Errorf("expected the command Text, got: %v", text)
	}
}

func TestPointer(t *testing.T) {
	data := []byte{0x15, 0, 0, 0, 0, 0, 0, 0, 0x40, 0, 0, 0, 0x10, 0, 0, 0, 0xd3, 0}
	p, err := pointerFactory{version: 11}.createPointer(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != 0x15 || p.Offset != 0x40 || p.Length != 0x10 || p.Format != 0xd3 {
		t.Errorf("unexpected pointer: %+v", p)
	}
	if !p.HasChunks() || !p.Compressed() || p.HasPointers() || p.HasStrings() {
		t.Errorf("unexpected kind of the pointer: %+v", p)
	}
	if _, err := (pointerFactory{version: 11}).createPointer(data[:10], 0); !errors.Is(err, ivy.ErrFormat) {
		t.Errorf("expected %v, got: %v", ivy.ErrFormat, err)
	}
	if _, err := (pointerFactory{version: 4}).createPointer(data, 0); !errors.Is(err, ErrOldVersion) {
		t.Errorf("expected %v, got: %v", ErrOldVersion, err)
	}
}

func TestNew(t *testing.T) {
	for _, version := range []int{6, 11} {
		v := fixture.VSD{
			Version: version,
			Colors:  []uint32{0xff0000},
			Fonts:   []string{"Arial"},
			Pages: []fixture.VSDPage{{BackPage: -1, Chunks: []fixture.VSDChunk{
				fixture.VSDShape(0x48, 1, 1, -1, -1, -1, -1, -1, -1),
				fixture.VSDXForm(2, 1, 1, 1, 1),
				fixture.VSDText(2, version, "Hello\n"),
			}}},
		}
		d, err := New(v.Document(), ivy.Limits{})
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		if d.Version != version {
			t.Errorf("expected the version %d, got: %d", version, d.Version)
		}
		got := d.AllText()
		for i := range got {
			got[i] = strings.TrimRight(got[i], "\n\x00")
		}
		if !slices.Equal(got, []string{"Hello"}) {
			t.Errorf("version %d: expected the text Hello, got: %q", version, got)
		}
	}
}

func TestNewErrors(t *testing.T) {
	doc := fixture.VSD{}.Document()
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"short", []byte("Visio"), ivy.ErrFormat},
		{"no header", make([]byte, 100), ivy.ErrFormat},
		{"old version", append(append(append([]byte{}, doc[:0x1a]...), 4, 0), doc[0x1c:]...), ErrOldVersion},
		{"trailer past the end", doc[:0x60], ivy.ErrFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.data, ivy.Limits{}); !errors.Is(err, tt.want) {
				t.Errorf("expected %v, got: %v", tt.want, err)
			}
		})
	}
	if _, err := New(doc, ivy.Limits{MaxObjects: 3}); !errors.Is(err, ivy.ErrLimit) {
		t.Errorf("expected %v, got: %v", ivy.ErrLimit, err)
	}
}

// chunk returns a chunk of Visio 11: its header, then its data.
func chunk(typ uint32, level int16, u3 byte, data []byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, typ)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	b = binary.LittleEndian.AppendUint16(b, uint16(level))
	b = append(b, u3)
	return append(b, data...)
}

func TestFindChunks(t *testing.T) {
	tests := []struct {
		name     string
		contents []byte
		want     []uint32
	}{
		{
			// the name list has a trailer and a separator, and the name of
			// the level 3 has none
			"name",
			slices.Concat(
				chunk(0x2c, 2, 0x54, make([]byte, 20)), make([]byte, 12),
				chunk(0x2d, 3, 0x54, []byte("P\x00i\x00p\x00e\x00\x00\x00")),
				chunk(0x68, 2, 0x54, make([]byte, 24)),
			),
			[]uint32{0x2c, 0x2d, 0x68},
		},
		{
			// 4 bytes 0 that no rule gives come before the next chunk
			"bytes 0",
			slices.Concat(
				chunk(0x9b, 2, 0x51, make([]byte, 16)), make([]byte, 4),
				chunk(0x9c, 2, 0x51, make([]byte, 16)),
			),
			[]uint32{0x9b, 0x9c},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &reader{chunks: chunkFactory{version: 11}, lim: ivy.Limits{}.WithDefaults()}
			s := &Stream{Contents: tt.contents}
			if err := r.findChunks(s); err != nil {
				t.Fatal(err)
			}
			var got []uint32
			for _, c := range s.Chunks {
				got = append(got, c.Header.Type)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("expected the chunks %#x, got: %#x", tt.want, got)
			}
		})
	}
}
