package quill

import "fmt"

// ivy: this file is the code of ivy, not a port of POI (D101). POI reads the
// 20 entries of the first table of the parts. The files of the corpus show
// that a table can go on in other tables: each one starts with a header of 8
// bytes, the first one at 0x18, with the number of its entries in the bytes
// 2 and 3, and the offset of the next table in the bytes 4 to 7, or
// 0xFFFFFFFF after the last one. The entries follow the header. The
// newsletter of POI, sample-newsletter.pub, has three tables.

// AllBits reads the bits of all the tables of the stream data, maxBits of
// them at most, in their order. It skips an entry that points out of the
// stream, and stops at a table out of the stream. It returns an error that
// wraps ErrFormat if the stream does not start with "CHNKINK ".
func AllBits(data []byte, maxBits int) ([]*Bit, error) {
	if len(data) < tableStart || string(data[:8]) != magic {
		return nil, fmt.Errorf("expecting %q: %w", magic, ErrFormat)
	}
	var bits []*Bit
	seen := make(map[uint32]bool)
	for at := uint32(tableStart - 8); at != 0xFFFFFFFF && !seen[at]; {
		seen[at] = true
		if uint64(at)+8 > uint64(len(data)) {
			break
		}
		n := int(le.Uint16(data[at+2:]))
		next := le.Uint32(data[at+4:])
		for i := range n {
			if len(bits) >= maxBits {
				return bits, nil
			}
			bit, err := readEntry(data, int(at)+8+i*entrySize)
			if err == nil && bit != nil {
				bits = append(bits, bit)
			}
		}
		at = next
	}
	return bits, nil
}
