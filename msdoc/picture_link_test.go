package msdoc

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/odraw"
)

// TestBrokenLink checks that a picture frame that links to a file that the
// document does not hold draws the frame of Word, with its red cross, as
// the missing pictures of poi/doc/bug51890.doc.
func TestBrokenLink(t *testing.T) {
	name := []byte("C\x00:\x00\\\x00a\x00.\x00g\x00i\x00f\x00\x00\x00")
	fopt := func(flags uint32) []byte {
		var b []byte
		b = binary.LittleEndian.AppendUint16(b, propPibName|0x8000)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(name)))
		b = binary.LittleEndian.AppendUint16(b, propPibFlags)
		b = binary.LittleEndian.AppendUint32(b, flags)
		return append(b, name...)
	}
	for _, tt := range []struct {
		name  string
		typ   int
		flags uint32
		want  bool
	}{
		{"link", odraw.SptPictureFrame, 0x0D, true},
		{"embedded", odraw.SptPictureFrame, 0x00, false},
		{"rectangle", 1, 0x0D, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sh := &odraw.Shape{Type: tt.typ}
			sh.Props.Read(fopt(tt.flags), 2)
			if got := linkedPicture(sh); got != tt.want {
				t.Errorf("linkedPicture = %t, want %t", got, tt.want)
			}
		})
	}
	p := &parser{}
	pic := p.brokenLink(300, 200)
	if pic.width != 300 || pic.height != 200 || len(p.media) != 1 || p.media[0].name != pic.name {
		t.Fatalf("got the picture %+v and the media %v", pic, p.media)
	}
	svg := string(p.media[0].data)
	for _, want := range []string{`width="300.00pt" height="200.00pt"`, `stroke="#000"`, `stroke="#f00"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("expected %q in %s", want, svg)
		}
	}
}
