// Package thaidict finds the words of Thai text with thaidict, the Thai
// dictionary of ICU, so that a line of Thai can break between two words
// (D124).
package thaidict

import (
	"bytes"
	"compress/flate"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
)

// words is words.bin: the words of thaidict.txt, which pack of the tests
// packs.
//
//go:embed words.bin
var words []byte

// offset is the code point of the byte 0 of a word. A Thai character c is
// the byte c-offset, as gendict of ICU stores the dictionary with
// --transform offset-0x0e00.
const offset = 0x0e00

// startByte marks the first byte of a word in words.bin. Its other 7 bits
// hold the number of bytes that the word shares with the word before it.
// A Thai character is a byte below 0x80.
const startByte = 0x80

// dictionary holds the words of thaidict, sorted, each a byte for each
// character.
type dictionary struct {
	// data holds the words, one after the other.
	data []byte
	// ends holds the end of each word in data.
	ends []uint32
}

// word returns the word i.
func (d *dictionary) word(i int) []byte {
	start := uint32(0)
	if i > 0 {
		start = d.ends[i-1]
	}
	return d.data[start:d.ends[i]]
}

// load unpacks words.bin. It gives an empty dictionary when the data is
// bad, so that a line of Thai then breaks only where UAX #14 allows it.
var load = sync.OnceValue(func() *dictionary {
	d, err := unpack(words)
	if err != nil {
		return new(dictionary)
	}
	return d
})

// unpack is the reverse of pack of the tests: each word starts with
// startByte and the number of bytes that it shares with the word before
// it, then holds the rest of its bytes, and DEFLATE compresses the words.
func unpack(packed []byte) (*dictionary, error) {
	zr := flate.NewReader(bytes.NewReader(packed))
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("unpacking the words: %w", err)
	}
	d := new(dictionary)
	var prev []byte
	for i := 0; i < len(raw); {
		n := int(raw[i] &^ startByte)
		if raw[i] < startByte || n > len(prev) {
			return nil, errBadData
		}
		i++
		start := len(d.data)
		d.data = append(d.data, prev[:n]...)
		for i < len(raw) && raw[i] < startByte {
			d.data = append(d.data, raw[i])
			i++
		}
		d.ends = append(d.ends, uint32(len(d.data)))
		prev = d.data[start:]
	}
	return d, nil
}

// errBadData is the error of unpack for data that pack did not make.
var errBadData = errors.New("thaidict: bad data")

// matches finds the words of the dictionary that start text, as
// BytesDictionaryMatcher::matches of ICU does. It puts their lengths into
// lengths, from the shortest, and returns their count. prefix is the
// number of bytes that matches read: the bytes of the longest start of a
// word, plus the byte that no word continues with, as ICU counts it.
func (d *dictionary) matches(text []byte, lengths []int) (count, prefix int) {
	lo, hi := 0, len(d.ends)
	for k, c := range text {
		// The words of [lo, hi) start with text[:k], in order. A word of k
		// bytes comes first.
		base, n := lo, hi-lo
		lo = base + sort.Search(n, func(i int) bool {
			w := d.word(base + i)
			return len(w) > k && w[k] >= c
		})
		hi = base + sort.Search(n, func(i int) bool {
			w := d.word(base + i)
			return len(w) > k && w[k] > c
		})
		prefix = k + 1
		if lo >= hi {
			break
		}
		if len(d.word(lo)) == k+1 {
			if count < len(lengths) {
				lengths[count] = k + 1
				count++
			}
			if hi-lo == 1 {
				break
			}
		}
	}
	return count, prefix
}
