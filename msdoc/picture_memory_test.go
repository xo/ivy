package msdoc

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"

	"github.com/xo/ivy/internal/fixture"
	"github.com/xo/ivy/internal/odraw"
)

// TestFirstEntryMemory checks that each entry that firstEntry reads counts
// against MaxMemory, also when many entries name the same picture in the
// stream WordDocument (D125). The entries name a metafile of 1 MiB whose
// data does not decompress, and a PNG picture follows them.
func TestFirstEntryMemory(t *testing.T) {
	const mib = 1 << 20
	// an OfficeArtBlipEMF of one identifier, whose OfficeArtMetafileHeader
	// gives a picture of 1 MiB, and data that is not zlib
	meta := make([]byte, 34)
	binary.LittleEndian.PutUint32(meta, mib)
	body := append(make([]byte, 16), meta...)
	body = append(body, 1, 2, 3, 4)
	emf := append(u16s(0x3D4<<4, odraw.RecBlipEMF), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	emf = append(emf, body...)
	// an entry that names the metafile at the offset 0 of WordDocument
	delayed := rec(2, 0, odraw.RecFBSE, make([]byte, 36))
	png := fixture.PNG(2, 2, color.NRGBA{G: 255, A: 255})
	blip := append(u16s(0x6E0<<4, odraw.RecBlipPNG), binary.LittleEndian.AppendUint32(nil, uint32(16+1+len(png)))...)
	blip = append(blip, make([]byte, 17)...)
	blip = append(blip, png...)
	embedded := rec(2, 0, odraw.RecFBSE, make([]byte, 36), blip)
	for _, tt := range []struct {
		name    string
		delayed int
		memory  int64
		want    bool
	}{
		{"within", 3, 3*mib + mib/2, true},
		{"past", 4, 3*mib + mib/2, false},
		{"many", 100000, 64 * mib, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := testParser(nil, nil)
			p.s.word = emf
			p.lim.MaxMemory = tt.memory
			records := append(bytes.Repeat(delayed, tt.delayed), embedded...)
			e, ok := p.firstEntry(rec(0xF, 0, odraw.RecSpContainer, records), 8)
			if ok != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, ok)
			}
			if ok && !bytes.Equal(e.Embedded, blip) {
				t.Errorf("expected the PNG picture")
			}
			if p.blipMemory > tt.memory {
				t.Errorf("expected at most %d bytes, got %d", tt.memory, p.blipMemory)
			}
		})
	}
}
