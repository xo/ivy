// Command panose writes the table of the PANOSE numbers and the signatures
// of the fonts of Windows that the package internal/font of ivy holds (D91,
// D97), as Go source.
//
// Usage:
//
//	panose [-tsv] [-metrics] [DIR ...]
//
// panose runs on the Windows VM of the review. It reads the font files of
// each folder DIR, by default C:\Windows\Fonts and the folder of the fonts
// of the user, %LOCALAPPDATA%\Microsoft\Windows\Fonts. From each font, it
// reads only the family name of the name table and the PANOSE number, the
// weight, the style, the Unicode ranges (ulUnicodeRange1 to 4) and the
// code pages (ulCodePageRange1 and 2) of the OS/2 table, and the metrics
// of D111: unitsPerEm of the table head, the version, the line metrics and
// USE_TYPO_METRICS of the OS/2 table, the ascender, the descender and the
// line gap of the table hhea, ulCodePageRange1 of the OS/2 table, and the
// weighted average width of the lowercase letters from the tables cmap and
// hmtx. It keeps one face
// for each family: the regular face, else the upright face of the weight
// nearest to 400. It leaves out a family that lacks the code page Latin 1,
// and a family of the code pages of East Asia. It also leaves out a family
// whose PANOSE number holds a 0 (any) past its family kind, because such a
// number matches any font, unless its signature gives a script past Latin,
// Greek and Cyrillic, as Sylfaen has (D97). The table of the metrics keeps
// every family that it reads (D111).
//
// -tsv writes each face that panose reads as one line of TSV instead: the
// file, the index of the face, the family, the subfamily, the typographic
// family and subfamily, the weight, fsSelection, the four words of the
// Unicode ranges, the two words of the code pages and the PANOSE number.
//
// -metrics writes only the entries of the table of the metrics of D111, one
// line each, to add the fonts of another VM, such as the fonts that Office
// 2010 installs on the Publisher VM, to the table of the first VM.
//
// To make the table, build panose for Windows, copy it into the VM and run
// it there:
//
//	GOOS=windows GOARCH=amd64 go build -o panose.exe ./cmd/panose
//	incus file push panose.exe ivy-win11/ivy/ --project ivy
//	incus exec ivy-win11 --project ivy -- C:\ivy\panose.exe > ../internal/font/windowsfonts.go
//
// Run it as the user user with run-as-user.ps1 of the VM to include the
// fonts of the user, such as the fonts that Office downloads.
//
// On 2026-12-09 the agent of the VM did not answer, so the table of the
// PANOSE numbers holds only the fonts that the PDF files of Office in the
// cache of the review embed. Their subsets keep the tables OS/2 and name.
// mutool extract wrote them into one folder, and panose read that folder.
// That table has no signatures, because panose did not read them then. Its
// Signature{} values are zero, and a zero signature matches by the PANOSE
// number alone.
//
// On 2026-12-14 panose read the fonts of the VM ivy-win11, and panose
// -metrics read the fonts of the VM ivy-win11-pub, but only the table of
// the metrics was kept (D111). The full table of the VM picks Bahnschrift
// for Noto Sans, where Word draws Calibri, as in
// libreoffice/doc/tdf95576.doc. docs/BACKLOG.md holds this work. The folder
// of the fonts of the user did not exist on either VM.
//
// Later on 2026-12-14 panose -metrics read the fonts of the VM ivy-win11
// again, with the values of the table hhea, which give the line of a font
// in Word. The VM then also had Traditional Arabic and the other Arabic
// fonts of Windows, the IR fonts and Literata. Their families went into
// windowsOthers and not into windowsFonts, so that the table of the PANOSE
// numbers did not change. The entries of the fonts of the Publisher VM were
// kept, with 0 for the values of hhea and the code pages. The code pages of
// the table come from panose -tsv of the same run.
package main

import (
	"cmp"
	"encoding/binary"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/xo/ivy/internal/font"
)

func main() {
	tsv := flag.Bool("tsv", false, "write each face as TSV")
	metrics := flag.Bool("metrics", false, "write only the entries of the metrics")
	flag.Parse()
	dirs := flag.Args()
	if len(dirs) == 0 {
		dirs = []string{`C:\Windows\Fonts`}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
	}
	var faces []face
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		for _, e := range entries {
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".ttf", ".otf", ".ttc", ".otc":
			default:
				continue
			}
			buf, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			faces = append(faces, readFaces(e.Name(), buf)...)
		}
	}
	if *tsv {
		for _, f := range faces {
			fmt.Printf("%s\t%d\t%s\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n", f.file, f.index,
				f.family, f.subfamily, f.typoFamily, f.typoSubfamily, f.weight, f.selection, f.sigString(), f.panoseString())
		}
		return
	}
	var w printer
	writeTable(&w, faces, *metrics)
	out := w.b
	if !*metrics {
		src, err := format.Source(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		out = src
	}
	if _, err := os.Stdout.Write(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// face is what panose reads from a face of a font file.
type face struct {
	file                      string
	index                     int
	family, subfamily         string
	typoFamily, typoSubfamily string
	weight, selection         uint16
	// sig holds ulUnicodeRange1 to 4 and ulCodePageRange1 and 2 of the OS/2
	// table. A table of version 0 has no code pages.
	sig    font.Signature
	panose [10]byte
	// metrics are the metrics of D111.
	metrics font.WindowsMetrics
}

// hexWords returns the words w in hexadecimal, joined by sep.
func hexWords(w []uint32, sep string) string {
	s := make([]string, len(w))
	for i, v := range w {
		s[i] = fmt.Sprintf("0x%08X", v)
	}
	return strings.Join(s, sep)
}

// sigString returns the six words of the signature of f in hexadecimal,
// joined by spaces.
func (f face) sigString() string {
	return hexWords(f.sig.Unicode[:], " ") + " " + hexWords(f.sig.CodePages[:], " ")
}

// sigSource returns the signature of f as Go source.
func (f face) sigSource() string {
	if f.sig.IsZero() {
		return "Signature{}"
	}
	return fmt.Sprintf("Signature{[4]uint32{%s}, [2]uint32{%s}}",
		hexWords(f.sig.Unicode[:], ", "), hexWords(f.sig.CodePages[:], ", "))
}

func (f face) panoseString() string {
	s := make([]string, len(f.panose))
	for i, b := range f.panose {
		s[i] = fmt.Sprint(b)
	}
	return strings.Join(s, " ")
}

// The bits of fsSelection and of ulCodePageRange1 of the OS/2 table.
const (
	selItalic  = 1 << 0
	selRegular = 1 << 6

	cpLatin1   = 1 << 0
	cpEastAsia = 0x1F << 17
)

// keep reports whether the table keeps the family of the face f: a family
// of the code page Latin 1, and not of East Asia, with a PANOSE number that
// can match or with a signature that gives a script past Latin, Greek and
// Cyrillic (D97), as Sylfaen has.
func (f face) keep() bool {
	if f.sig.CodePages[0]&cpLatin1 == 0 || f.sig.CodePages[0]&cpEastAsia != 0 {
		return false
	}
	if _, ok := f.sig.FirstScript(); ok {
		return true
	}
	if f.panose[0] < 2 {
		return false
	}
	return !slices.Contains(f.panose[1:], 0)
}

// rank orders the faces of a family: the regular face first, then the
// upright faces by the distance of their weight to 400.
func (f face) rank() int {
	r := abs(int(f.weight) - 400)
	if f.selection&selItalic != 0 {
		r += 10000
	}
	if f.selection&selRegular != 0 {
		r -= 1000
	}
	return r
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// printer collects the text of the table.
type printer struct {
	b []byte
}

// printf adds the text of format and a.
func (p *printer) printf(format string, a ...any) {
	p.b = fmt.Appendf(p.b, format, a...)
}

// println adds a, separated by spaces, and a new line.
func (p *printer) println(a ...any) {
	p.b = fmt.Appendln(p.b, a...)
}

// writeTable writes the Go source of the table, one line for each family,
// or only the entries of the metrics when metricsOnly is set.
func writeTable(w *printer, faces []face, metricsOnly bool) {
	best := map[string]face{}
	for _, f := range faces {
		key := strings.ToLower(f.family)
		if f.family == "" {
			continue
		}
		if b, ok := best[key]; !ok || f.rank() < b.rank() {
			best[key] = f
		}
	}
	var rows, others []face
	for _, f := range best {
		if f.keep() {
			rows = append(rows, f)
		} else {
			others = append(others, f)
		}
	}
	byName := func(a, b face) int {
		return cmp.Compare(strings.ToLower(a.family), strings.ToLower(b.family))
	}
	slices.SortFunc(rows, byName)
	slices.SortFunc(others, byName)
	all := slices.Concat(rows, others)
	slices.SortFunc(all, byName)
	if metricsOnly {
		writeMetrics(w, all)
		return
	}
	w.println("// Code generated by test/cmd/panose. DO NOT EDIT.")
	w.println()
	w.println("package font")
	w.println()
	w.println("// windowsFonts are the families of the fonts of the Windows VM of the")
	w.println("// review that Word picks by their PANOSE number and their signature, with")
	w.println("// the number and the signature of their regular face (D91, D97).")
	w.println("var windowsFonts = [...]windowsFont{")
	for _, f := range rows {
		w.printf("\t{%q, Panose{%s}, %s},\n", f.family, strings.ReplaceAll(f.panoseString(), " ", ", "), f.sigSource())
	}
	w.println("}")
	w.println()
	w.println("// windowsOthers are the other families of the fonts of the Windows VM of")
	w.println("// the review.")
	w.println("var windowsOthers = [...]string{")
	for _, f := range others {
		w.printf("\t%q,\n", f.family)
	}
	w.println("}")
	w.println()
	w.println("// windowsMetrics are the metrics of the regular face of each family of")
	w.println("// the fonts of the Windows VM of the review, by the family in lower case")
	w.println("// (D111).")
	w.println("var windowsMetrics = map[string]WindowsMetrics{")
	writeMetrics(w, all)
	w.println("}")
}

// writeMetrics writes the entries of the table of the metrics of the faces.
func writeMetrics(w *printer, all []face) {
	for _, f := range all {
		m := f.metrics
		if m.UnitsPerEm == 0 {
			continue
		}
		w.printf("\t%q: {%d, %d, %t, %d, %d, %d, %d, %d, %d, %d, %d, %d, 0x%08X},\n", strings.ToLower(f.family),
			m.UnitsPerEm, m.Version, m.UseTypo, m.TypoAscender, m.TypoDescender, m.TypoLineGap,
			m.WinAscent, m.WinDescent, m.Width, m.Ascender, m.Descender, m.LineGap, m.CodePages)
	}
}

// readFaces reads the faces of a font file or a font collection.
func readFaces(file string, buf []byte) []face {
	offsets := []uint32{0}
	if len(buf) >= 12 && string(buf[:4]) == "ttcf" {
		n := be.Uint32(buf[8:])
		offsets = offsets[:0]
		for i := uint32(0); i < n && 16+4*uint64(i) <= uint64(len(buf)); i++ {
			offsets = append(offsets, be.Uint32(buf[12+4*i:]))
		}
	}
	var faces []face
	for i, off := range offsets {
		if f, ok := readFace(buf, off); ok {
			f.file, f.index = file, i
			faces = append(faces, f)
		}
	}
	return faces
}

var be = binary.BigEndian

// readFace reads the tables OS/2 and name of the face at off.
func readFace(buf []byte, off uint32) (face, bool) {
	if uint64(off)+12 > uint64(len(buf)) {
		return face{}, false
	}
	n := int(be.Uint16(buf[off+4:]))
	tables := map[string][]byte{}
	for i := range n {
		r := uint64(off) + 12 + 16*uint64(i)
		if r+16 > uint64(len(buf)) {
			return face{}, false
		}
		o, l := uint64(be.Uint32(buf[r+8:])), uint64(be.Uint32(buf[r+12:]))
		if o+l <= uint64(len(buf)) {
			tables[string(buf[r:r+4])] = buf[o : o+l]
		}
	}
	os2 := tables["OS/2"]
	if len(os2) < 64 {
		return face{}, false
	}
	names := readNames(tables["name"])
	f := face{
		family:        names[1],
		subfamily:     names[2],
		typoFamily:    names[16],
		typoSubfamily: names[17],
		weight:        be.Uint16(os2[4:]),
		selection:     be.Uint16(os2[62:]),
	}
	copy(f.panose[:], os2[32:42])
	for i := range f.sig.Unicode {
		f.sig.Unicode[i] = be.Uint32(os2[42+4*i:])
	}
	if len(os2) >= 86 && be.Uint16(os2) >= 1 {
		f.sig.CodePages[0] = be.Uint32(os2[78:])
		f.sig.CodePages[1] = be.Uint32(os2[82:])
	}
	f.metrics = readMetrics(tables, os2)
	f.metrics.CodePages = f.sig.CodePages[0]
	return f, true
}

// The bit USE_TYPO_METRICS of fsSelection of the OS/2 table.
const selUseTypo = 1 << 7

// readMetrics reads the metrics of D111 of a face from its tables, or zero
// metrics when the face has no head table or its OS/2 table is too short
// for the line metrics.
func readMetrics(tables map[string][]byte, os2 []byte) font.WindowsMetrics {
	head := tables["head"]
	if len(head) < 20 || len(os2) < 78 {
		return font.WindowsMetrics{}
	}
	m := font.WindowsMetrics{
		UnitsPerEm:    be.Uint16(head[18:]),
		Version:       be.Uint16(os2),
		UseTypo:       be.Uint16(os2[62:])&selUseTypo != 0,
		TypoAscender:  int16(be.Uint16(os2[68:])),
		TypoDescender: int16(be.Uint16(os2[70:])),
		TypoLineGap:   int16(be.Uint16(os2[72:])),
		WinAscent:     be.Uint16(os2[74:]),
		WinDescent:    be.Uint16(os2[76:]),
	}
	if hhea := tables["hhea"]; len(hhea) >= 10 {
		m.Ascender = int16(be.Uint16(hhea[4:]))
		m.Descender = int16(be.Uint16(hhea[6:]))
		m.LineGap = int16(be.Uint16(hhea[8:]))
	}
	advance := advances(tables)
	if w, ok := font.AverageWidth(advance); ok && w > 0 && w < 65536 {
		m.Width = uint16(w + 0.5)
	}
	return m
}

// advances returns a function that gives the advance of the glyph of a
// rune from the tables cmap, hhea and hmtx, and false when the face has no
// glyph for the rune.
func advances(tables map[string][]byte) func(rune) (float64, bool) {
	hhea, hmtx := tables["hhea"], tables["hmtx"]
	glyph := readCmap(tables["cmap"])
	return func(r rune) (float64, bool) {
		if len(hhea) < 36 || glyph == nil {
			return 0, false
		}
		gid, ok := glyph(r)
		if !ok {
			return 0, false
		}
		n := int(be.Uint16(hhea[34:]))
		if n == 0 {
			return 0, false
		}
		i := min(int(gid), n-1)
		if 4*i+2 > len(hmtx) {
			return 0, false
		}
		return float64(be.Uint16(hmtx[4*i:])), true
	}
}

// readCmap returns a function that maps a rune to its glyph by the subtable
// of Unicode of a cmap table, of format 4 or 12, or nil when the table has
// no such subtable.
func readCmap(t []byte) func(rune) (uint32, bool) {
	if len(t) < 4 {
		return nil
	}
	var best []byte
	rank := 0
	for i := range int(be.Uint16(t[2:])) {
		r := 4 + 8*i
		if r+8 > len(t) {
			break
		}
		platform, encoding, off := be.Uint16(t[r:]), be.Uint16(t[r+2:]), int(be.Uint32(t[r+4:]))
		if off+4 > len(t) {
			continue
		}
		sub := t[off:]
		format := be.Uint16(sub)
		var k int
		switch {
		case platform == 3 && encoding == 10 && format == 12:
			k = 3
		case platform == 3 && encoding == 1 && format == 4:
			k = 2
		case platform == 0 && (format == 4 || format == 12):
			k = 1
		}
		if k > rank {
			best, rank = sub, k
		}
	}
	if best == nil {
		return nil
	}
	if be.Uint16(best) == 12 {
		return cmap12(best)
	}
	return cmap4(best)
}

// cmap4 maps a rune by a subtable of format 4.
func cmap4(t []byte) func(rune) (uint32, bool) {
	return func(r rune) (uint32, bool) {
		if len(t) < 14 || r > 0xFFFF {
			return 0, false
		}
		segs := int(be.Uint16(t[6:])) / 2
		ends, starts := 14, 16+2*segs
		deltas, ranges := starts+2*segs, starts+4*segs
		if ranges+2*segs > len(t) {
			return 0, false
		}
		c := uint16(r)
		for i := range segs {
			if be.Uint16(t[ends+2*i:]) < c {
				continue
			}
			start := be.Uint16(t[starts+2*i:])
			if c < start {
				return 0, false
			}
			delta := be.Uint16(t[deltas+2*i:])
			ro := int(be.Uint16(t[ranges+2*i:]))
			if ro == 0 {
				return uint32(c + delta), c+delta != 0
			}
			at := ranges + 2*i + ro + 2*int(c-start)
			if at+2 > len(t) {
				return 0, false
			}
			g := be.Uint16(t[at:])
			if g == 0 {
				return 0, false
			}
			return uint32(g + delta), true
		}
		return 0, false
	}
}

// cmap12 maps a rune by a subtable of format 12.
func cmap12(t []byte) func(rune) (uint32, bool) {
	return func(r rune) (uint32, bool) {
		if len(t) < 16 || r < 0 {
			return 0, false
		}
		n := int(be.Uint32(t[12:]))
		for i := range n {
			g := 16 + 12*i
			if g+12 > len(t) {
				break
			}
			start, end := be.Uint32(t[g:]), be.Uint32(t[g+4:])
			if uint32(r) >= start && uint32(r) <= end {
				return be.Uint32(t[g+8:]) + uint32(r) - start, true
			}
		}
		return 0, false
	}
}

// readNames returns the names 1, 2, 16 and 17 of a name table, in English
// when the table has them in English.
func readNames(t []byte) map[int]string {
	out := map[int]string{}
	if len(t) < 6 {
		return out
	}
	count, store := int(be.Uint16(t[2:])), int(be.Uint16(t[4:]))
	best := map[int]int{}
	for i := range count {
		r := 6 + 12*i
		if r+12 > len(t) {
			break
		}
		platform, encoding, lang := be.Uint16(t[r:]), be.Uint16(t[r+2:]), be.Uint16(t[r+4:])
		id, l, o := int(be.Uint16(t[r+6:])), int(be.Uint16(t[r+8:])), int(be.Uint16(t[r+10:]))
		if id != 1 && id != 2 && id != 16 && id != 17 {
			continue
		}
		if store+o+l > len(t) {
			continue
		}
		raw := t[store+o : store+o+l]
		var s string
		rank := 0
		switch {
		case platform == 3 && (encoding == 0 || encoding == 1 || encoding == 10):
			u := make([]uint16, len(raw)/2)
			for j := range u {
				u[j] = be.Uint16(raw[2*j:])
			}
			s, rank = string(utf16.Decode(u)), 2
			if lang == 0x409 {
				rank = 4
			}
		case platform == 1 && encoding == 0:
			s, rank = string(raw), 1
			if lang == 0 {
				rank = 3
			}
		default:
			continue
		}
		if rank > best[id] {
			best[id] = rank
			out[id] = strings.TrimSpace(s)
		}
	}
	return out
}
