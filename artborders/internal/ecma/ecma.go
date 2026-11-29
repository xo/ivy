// Package ecma reads the pictures of the art borders from the ZIP files of
// ECMA-376 Part 1, 5th edition, and gives the sum of the pixels of a
// picture. The generator of the module and its tests share it.
package ecma

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path"
	"strings"
)

// The ZIP files of ECMA-376 Part 1, 5th edition, and their SHA-256.
const (
	// PartName is the ZIP of Part 1, which holds ArtName.
	PartName   = "ECMA-376-1_5th_edition_december_2016.zip"
	PartSHA256 = "9d0bcad9cf06054785b03762fcfadbf6bab7e54a5f9d69434e34b7fd464d4129"
	// ArtName is the ZIP of the pictures of the art borders.
	ArtName   = "OfficeOpenXML-WordprocessingMLArtBorders.zip"
	ArtSHA256 = "f9894d9a26f7b59ba2b233fe87930c9f0a1ec17967fe66f3d2ddf83b79c631ff"
)

// renames maps the name of a border in ArtName to its value of ST_Border
// (ECMA-376 Part 1, 17.18.2), for the two borders whose names differ.
var renames = map[string]string{
	"palmsColo": "palmsColor",
	"waveLine":  "waveline",
}

// Name returns the name in the module of the file name of ArtName, such
// as "palmsColor_top.png" for "palmsColo_top.png". The name of a border is
// its value of ST_Border.
func Name(name string) string {
	border, part, ok := strings.Cut(name, "_")
	if r, found := renames[border]; ok && found {
		return r + "_" + part
	}
	return name
}

// maxFile is the size of the largest file that Read reads from a ZIP.
const maxFile = 64 << 20

// Read reads the PNG files of the art borders from the file at name, which
// is PartName or ArtName. It checks the SHA-256 of each ZIP, and returns
// the files by their name in the module, with the name of each file in
// ArtName.
func Read(name string) (files map[string][]byte, orig map[string]string, err error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", name, err)
	}
	switch Sum(data) {
	case ArtSHA256:
	case PartSHA256:
		if data, err = readEntry(data, ArtName); err != nil {
			return nil, nil, err
		}
		if s := Sum(data); s != ArtSHA256 {
			return nil, nil, fmt.Errorf("%s has the SHA-256 %s, not %s", ArtName, s, ArtSHA256)
		}
	default:
		return nil, nil, fmt.Errorf("%s is neither %s nor %s", name, PartName, ArtName)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", ArtName, err)
	}
	files, orig = map[string][]byte{}, map[string]string{}
	for _, f := range zr.File {
		if path.Ext(f.Name) != ".png" || strings.Contains(f.Name, "/") {
			return nil, nil, fmt.Errorf("%s holds the file %s, which is not a picture of a border", ArtName, f.Name)
		}
		b, err := readFile(f)
		if err != nil {
			return nil, nil, err
		}
		n := Name(f.Name)
		files[n], orig[n] = b, f.Name
	}
	return files, orig, nil
}

// readEntry returns the file name of the ZIP data.
func readEntry(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", PartName, err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			return readFile(f)
		}
	}
	return nil, fmt.Errorf("%s does not hold %s", PartName, name)
}

// readFile reads the file f of a ZIP.
func readFile(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxFile {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.Name, maxFile)
	}
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", f.Name, err)
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxFile))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", f.Name, err)
	}
	return b, nil
}

// Sum returns the SHA-256 of b in hexadecimal.
func Sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// PixelSum returns the SHA-256 in hexadecimal of the pixels of the PNG
// file b: its width and its height as two unsigned integers of 32 bits,
// big-endian, and then each pixel, row by row, as its red, green, blue and
// alpha, not premultiplied. Two files with the same sum draw the same
// picture.
func PixelSum(b []byte) (string, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("decoding a picture: %w", err)
	}
	r := img.Bounds()
	h := sha256.New()
	var size [8]byte
	binary.BigEndian.PutUint32(size[:4], uint32(r.Dx()))
	binary.BigEndian.PutUint32(size[4:], uint32(r.Dy()))
	h.Write(size[:])
	row := make([]byte, 4*r.Dx())
	switch m := img.(type) {
	case *image.NRGBA:
		for y := r.Min.Y; y < r.Max.Y; y++ {
			i := m.PixOffset(r.Min.X, y)
			h.Write(m.Pix[i : i+len(row)])
		}
	case *image.Paletted:
		pal := make([]color.NRGBA, 256)
		for i, c := range m.Palette {
			pal[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			i := m.PixOffset(r.Min.X, y)
			for x, p := range m.Pix[i : i+r.Dx()] {
				c := pal[p]
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = c.R, c.G, c.B, c.A
			}
			h.Write(row)
		}
	default:
		return "", errors.New("decoding a picture: the picture is neither NRGBA nor paletted")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
