// Command gen writes the pictures of the module artborders from the ZIP of
// ECMA-376 Part 1, 5th edition, or from the ZIP of the art borders that it
// holds:
//
//	go run ./internal/gen -zip ECMA-376-1_5th_edition_december_2016.zip
//
// It runs in the folder of the module. It stores each picture once, in the
// folder png, as a PNG file with a palette when that file is smaller and
// draws the same pixels. It writes files.tsv, which maps each file of the
// module to the file that it stores, and sums.tsv, which gives the SHA-256
// of each file of ECMA-376 and the sum of its pixels.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xo/ivy/artborders/internal/ecma"
)

func main() {
	zipName := flag.String("zip", "", "the ZIP of ECMA-376 Part 1, or the ZIP of the art borders")
	out := flag.String("out", ".", "the folder of the module")
	flag.Parse()
	if err := run(*zipName, *out); err != nil {
		log.Fatal(err)
	}
}

// run writes the folder png, files.tsv and sums.tsv into out from the ZIP
// zipName.
func run(zipName, out string) error {
	if zipName == "" {
		return errors.New("-zip is missing")
	}
	files, _, err := ecma.Read(zipName)
	if err != nil {
		return err
	}
	dir := filepath.Join(out, "png")
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing %s: %w", dir, err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return fmt.Errorf("making %s: %w", dir, err)
	}
	// stored maps the sum of the pixels to the name of the stored file
	stored := map[string]string{}
	var tsv, sums strings.Builder
	tsv.WriteString("name\tfile\n")
	sums.WriteString("name\tsha256\tpixels\n")
	for _, name := range slices.Sorted(maps.Keys(files)) {
		b := files[name]
		pix, err := ecma.PixelSum(b)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		file, ok := stored[pix]
		if !ok {
			file = name
			stored[pix] = file
			small, err := shrink(b, pix)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := os.WriteFile(filepath.Join(dir, file), small, 0o644); err != nil {
				return fmt.Errorf("writing %s: %w", file, err)
			}
		}
		fmt.Fprintf(&tsv, "%s\t%s\n", name, file)
		fmt.Fprintf(&sums, "%s\t%s\t%s\n", name, ecma.Sum(b), pix)
	}
	for name, text := range map[string]string{"files.tsv": tsv.String(), "sums.tsv": sums.String()} {
		name = filepath.Join(out, name)
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
	}
	return nil
}

// shrink returns the PNG file b as a PNG file with a palette, when b has
// no more than 256 colors and the new file is smaller. It returns b
// otherwise. pix is the sum of the pixels of b, which the new file must
// keep.
func shrink(b []byte, pix string) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("decoding: %w", err)
	}
	r := img.Bounds()
	index := map[color.NRGBA]uint8{}
	p := image.NewPaletted(r, nil)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			i, ok := index[c]
			if !ok {
				if len(p.Palette) == 256 {
					return b, nil
				}
				i = uint8(len(p.Palette))
				index[c] = i
				p.Palette = append(p.Palette, c)
			}
			p.Pix[p.PixOffset(x, y)] = i
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, p); err != nil {
		return nil, fmt.Errorf("encoding: %w", err)
	}
	if buf.Len() >= len(b) {
		return b, nil
	}
	got, err := ecma.PixelSum(buf.Bytes())
	if err != nil {
		return nil, err
	}
	if got != pix {
		return nil, errors.New("the picture with a palette draws other pixels")
	}
	return buf.Bytes(), nil
}
