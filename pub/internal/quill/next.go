package quill

import "fmt"

// ivy: this file is the code of ivy, not a port of POI (D101). POI reads the
// 20 entries of the first table of the parts. The files of the corpus show
// that a table can go on in other tables: each one starts with a header of 8
// bytes, the first one at 0x18, with the number of its entries in the bytes
// 2 and 3, and the offset of the next table in the bytes 4 to 7, or
// 0xFFFFFFFF after the last one. The entries follow the header. The
// newsletter of POI, sample-newsletter.pub, has three tables.

// AllBits reads the bits of all the tables of the stream data, in their
// order. It reads maxBits entries at most, and bits of maxBytes bytes in
// all at most. Each entry counts, also one that it skips, and each bit
// counts its bytes, also when another bit holds the same bytes (D125). It
// skips an entry that points out of the stream, and stops at a table out
// of the stream. It returns an error that wraps ErrFormat if the stream
// does not start with "CHNKINK ".
func AllBits(data []byte, maxBits int, maxBytes int64) ([]*Bit, error) {
	if len(data) < tableStart || string(data[:8]) != magic {
		return nil, fmt.Errorf("expecting %q: %w", magic, ErrFormat)
	}
	var bits []*Bit
	seen := make(map[uint32]bool)
	entries := 0
	for at := uint32(tableStart - 8); at != 0xFFFFFFFF && !seen[at]; {
		seen[at] = true
		if uint64(at)+8 > uint64(len(data)) {
			break
		}
		// a table holds the entries that fit in the stream
		n := min(int(le.Uint16(data[at+2:])), (len(data)-int(at)-8)/entrySize)
		next := le.Uint32(data[at+4:])
		for i := range n {
			if entries >= maxBits {
				return bits, nil
			}
			entries++
			bit, err := readEntry(data, int(at)+8+i*entrySize)
			if err == nil && bit != nil {
				if maxBytes -= int64(len(bit.Data)); maxBytes < 0 {
					return bits, nil
				}
				bits = append(bits, bit)
			}
		}
		at = next
	}
	return bits, nil
}
