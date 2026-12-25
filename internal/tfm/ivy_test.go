package tfm

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// FuzzParse makes sure that Parse never panics, and that a font it
// accepts can be scaled and read. The seeds are the TFM files of the
// engine and a small synthetic font.
func FuzzParse(f *testing.F) {
	f.Add(baseSpec().build())
	names, err := filepath.Glob("../../latex/internal/engine/fonts/tfm/*/*10.tfm")
	if err != nil {
		f.Fatal(err)
	}
	for _, name := range names[:min(len(names), 8)] {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		font, err := Parse(data)
		if err != nil {
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("the error does not wrap ErrMalformed: %v", err)
			}
			return
		}
		s, err := font.ScaleDesign()
		if err != nil {
			return
		}
		for c := font.BC; c <= font.EC; c++ {
			s.Char(c)
			s.Kern(c, 'A')
			font.NextLarger(c)
			font.Extensible(c)
		}
		for i := range font.NumParams() + 2 {
			s.Param(i)
		}
	})
}

// patch returns a copy of data with the bytes of edits, as patch of
// security_test.go of upstream, which the copy leaves out.
func patch(data []byte, edits map[int]byte) []byte {
	out := append([]byte(nil), data...)
	for i, v := range edits {
		out[i] = v
	}
	return out
}
