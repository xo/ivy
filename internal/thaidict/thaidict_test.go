package thaidict

import (
	"bufio"
	"bytes"
	"compress/flate"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write words.bin from thaidict.txt")

// byteOrderMark starts thaidict.txt.
const byteOrderMark = "\xef\xbb\xbf"

// readWords reads the words of thaidict.txt, each a byte for each
// character, sorted.
func readWords(t *testing.T) [][]byte {
	t.Helper()
	f, err := os.Open("thaidict.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var words [][]byte
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), byteOrderMark))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		w := make([]byte, 0, len(line))
		for _, r := range line {
			if r < offset+1 || r > offset+startByte-1 {
				t.Fatalf("word %q: %U is not a Thai character", line, r)
			}
			w = append(w, byte(r-offset))
		}
		words = append(words, w)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(words, bytes.Compare)
	return slices.CompactFunc(words, bytes.Equal)
}

// pack packs the sorted words for words.bin, as unpack reads them.
func pack(t *testing.T, sorted [][]byte) []byte {
	t.Helper()
	var raw []byte
	var prev []byte
	for _, w := range sorted {
		n := 0
		for n < len(prev) && n < len(w) && n < startByte-1 && prev[n] == w[n] {
			n++
		}
		raw = append(raw, startByte|byte(n))
		raw = append(raw, w[n:]...)
		prev = w
	}
	var buf bytes.Buffer
	zw, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestDictionary makes sure that words.bin holds the words of
// thaidict.txt. Run "go generate ./internal/thaidict" after a change to
// thaidict.txt or to pack.
//
//go:generate go test -run ^TestDictionary$ -update .
func TestDictionary(t *testing.T) {
	want := readWords(t)
	if *update {
		packed := pack(t, want)
		if err := os.WriteFile("words.bin", packed, 0o644); err != nil {
			t.Fatal(err)
		}
		words = packed
	}
	d, err := unpack(words)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.ends) != len(want) {
		t.Fatalf("words.bin holds %d words, thaidict.txt %d", len(d.ends), len(want))
	}
	for i, w := range want {
		if !bytes.Equal(d.word(i), w) {
			t.Fatalf("word %d is %q, want %q", i, d.word(i), w)
		}
	}
}

// split returns the words of text that Breaks finds, joined by "|".
func split(text string) string {
	runes := []rune(text)
	var b strings.Builder
	last := 0
	Breaks(runes, func(i int) {
		b.WriteString(string(runes[last:i]))
		b.WriteByte('|')
		last = i
	})
	b.WriteString(string(runes[last:]))
	return b.String()
}

// TestBreaks compares the words with those of the word breaks of ICU
// 78.3, through Intl.Segmenter of Node.js.
func TestBreaks(t *testing.T) {
	tests := []struct {
		text, want string
	}{
		{"", ""},
		{"abc", "abc"},
		{"ไทย", "ไทย"},
		{"ภาษาไทยง่ายนิดเดียว", "ภาษา|ไทย|ง่าย|นิด|เดียว"},
		{"สวัสดีครับ ยินดีต้อนรับ", "สวัสดี|ครับ ยินดี|ต้อนรับ"},
		{"FBReader เป็นโปรแกรมอ่านหนังสือ", "FBReader เป็น|โปรแกรม|อ่าน|หนังสือ"},
	}
	for _, test := range tests {
		if got := split(test.text); got != test.want {
			t.Errorf("Breaks(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

// TestMatches makes sure that matches gives the words at the start of a
// text, and counts the prefix as ICU does: "ภาษาไทย" starts with the words
// "ภา", "ภาษ" and "ภาษา", and no word starts with "ภาษาไ".
func TestMatches(t *testing.T) {
	text := make([]byte, 0, 7)
	for _, r := range "ภาษาไทย" {
		text = append(text, byte(r-offset))
	}
	lengths := make([]int, maxCandidates)
	count, prefix := load().matches(text, lengths)
	if got := fmt.Sprint(lengths[:count]); got != "[2 3 4]" || prefix != 5 {
		t.Errorf("matches = %s, prefix %d, want [2 3 4], prefix 5", got, prefix)
	}
}

func FuzzBreaks(f *testing.F) {
	f.Add("ภาษาไทยง่ายนิดเดียว")
	f.Add("ฯฯๆๆกก่่่ ข")
	f.Fuzz(func(t *testing.T, text string) {
		runes := []rune(text)
		last := 0
		Breaks(runes, func(i int) {
			if i <= last || i >= len(runes) {
				t.Fatalf("break %d after %d in %d runes", i, last, len(runes))
			}
			last = i
		})
	})
}
