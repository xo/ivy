package fixture

import (
	"bytes"

	"github.com/xo/magic/compress/rar"
)

// Rar returns a RAR archive that holds the entries, in order. The options
// choose the version of the format, a solid archive and a password. Nil
// gives RAR 5, not solid, without a password.
func Rar(opts *rar.WriterOptions, entries ...Entry) []byte {
	var buf bytes.Buffer
	w, err := rar.NewWriter(&buf, opts)
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		f, err := w.Create(e.Name)
		if err != nil {
			panic(err)
		}
		if _, err := f.Write(e.Data); err != nil {
			panic(err)
		}
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
