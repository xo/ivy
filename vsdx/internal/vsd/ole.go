package vsd

import (
	"bytes"
	"encoding/binary"
	"strings"

	"github.com/xo/magic/cfb"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/msole"
)

// The clipboard formats of a presentation of an OLE object.
const (
	cfMetafilePict = 3
	cfDIB          = 8
	cfEnhMetafile  = 14
)

// olePicture returns the picture of the OLE object in the Compound File
// data: the data of its first presentation stream, "\x02OlePres000" and
// those that follow, that holds a metafile or a bitmap, as [MS-OLEDS]
// 2.3.4 gives it. It returns nil when the object has none.
func olePicture(data []byte, lim ivy.Limits) []byte {
	f, err := msole.Open(bytes.NewReader(data), lim)
	if err != nil {
		return nil
	}
	for _, e := range f.Root().Children {
		if e.Type != cfb.StreamEntry || !strings.HasPrefix(e.Name, "\x02OlePres") {
			continue
		}
		b, err := msole.ReadStream(f, e.Name, lim)
		if err != nil {
			continue
		}
		if pic := presentation(b); pic != nil {
			return pic
		}
	}
	return nil
}

// presentation returns the picture of an OLEPresentationStream: the
// clipboard format, the target device, the aspect, the index, the advise
// flags, 4 bytes, the width, the height, and the size and the data of the
// picture.
func presentation(b []byte) []byte {
	u32 := func() (uint32, bool) {
		if len(b) < 4 {
			return 0, false
		}
		v := binary.LittleEndian.Uint32(b)
		b = b[4:]
		return v, true
	}
	marker, ok := u32()
	if !ok {
		return nil
	}
	var format uint32
	switch marker {
	case 0xffffffff, 0xfffffffe:
		if format, ok = u32(); !ok {
			return nil
		}
	default:
		// the name of a registered format, which is not a picture
		return nil
	}
	devSize, ok := u32()
	if !ok {
		return nil
	}
	if devSize >= 4 {
		// the test is in uint64, because a size of 2^31 or more is
		// negative as an int of 32 bits
		if uint64(devSize-4) > uint64(len(b)) {
			return nil
		}
		b = b[devSize-4:]
	}
	for range 6 {
		// the aspect, the index, the flags, 4 bytes, the width and the
		// height
		if _, ok := u32(); !ok {
			return nil
		}
	}
	size, ok := u32()
	if !ok || int64(size) > int64(len(b)) {
		return nil
	}
	data := b[:size]
	switch format {
	case cfMetafilePict, cfEnhMetafile:
		return data
	case cfDIB:
		return bmpFile(data)
	}
	return nil
}
