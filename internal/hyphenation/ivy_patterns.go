// This file is a file of ivy, not of go-typeset/hyphenation. It holds the
// patterns of the languages, which the layout and the engine of TeX share
// (D112).

package hyphenation

import (
	"bufio"
	"bytes"
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

// EnglishUS holds the patterns of hyphenation of American English of the
// hyph-utf8 package (hyph-en-us, ushyphmax.tex), one pattern in each line,
// with the notice of the file in the lines that start with %. The patterns
// of hyphen.tex come first, then a line that starts with
// "% hyphen.tex patterns end here", then the patterns that ushyphmax.tex
// adds.
//
//go:embed hyph_en_us_patterns.txt
var EnglishUS []byte

// The files of the patterns of the other languages, as hyph-utf8 gives
// them: the notice and the license in the comments at the top, then the
// patterns in \patterns{...} and the exceptions in \hyphenation{...}.
var (
	//go:embed hyph-de-1996.tex
	german []byte
	//go:embed hyph-nl.tex
	dutch []byte
	//go:embed hyph-ru.tex
	russian []byte
	//go:embed hyph-sk.tex
	slovak []byte
)

// Dictionary holds the patterns and the exceptions of a language. A
// Dictionary is safe for concurrent use, because Points does not change it.
type Dictionary struct {
	h *Hyphenator
	// exceptions maps a word in lower case to its points, from the
	// \hyphenation of the file of the language.
	exceptions map[string][]int
}

// Points returns the points where a hyphen can fall in word: each value t
// means a hyphen after the first t letters. The points are after the first
// letter and before the last letter, so the caller applies its own
// minimums. An exception of the language gives its own points.
func (d *Dictionary) Points(word string) []int {
	if pts, ok := d.exceptions[strings.ToLower(word)]; ok {
		return pts
	}
	return d.h.Points(word)
}

// english is the dictionary of all the patterns of EnglishUS.
var english = sync.OnceValue(func() *Dictionary {
	h := New()
	h.SetMins(1, 1)
	sc := bufio.NewScanner(bytes.NewReader(EnglishUS))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "%") {
			continue
		}
		for _, p := range strings.Fields(line) {
			h.AddPattern(p)
		}
	}
	return &Dictionary{h: h}
})

// The dictionaries of the other languages, which load on their first use.
var (
	germanDictionary  = sync.OnceValue(func() *Dictionary { return parseTeX(german) })
	dutchDictionary   = sync.OnceValue(func() *Dictionary { return parseTeX(dutch) })
	russianDictionary = sync.OnceValue(func() *Dictionary { return parseTeX(russian) })
	slovakDictionary  = sync.OnceValue(func() *Dictionary { return parseTeX(slovak) })
)

// parseTeX reads a file of patterns of hyph-utf8: the patterns between
// "\patterns{" and "}", and the exceptions between "\hyphenation{" and "}",
// without the comments that start with %.
func parseTeX(src []byte) *Dictionary {
	d := &Dictionary{h: New(), exceptions: map[string][]int{}}
	d.h.SetMins(1, 1)
	var add func(string)
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '%'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, `\patterns{`):
			add, line = d.h.AddPattern, strings.TrimPrefix(line, `\patterns{`)
		case strings.HasPrefix(line, `\hyphenation{`):
			add, line = d.addException, strings.TrimPrefix(line, `\hyphenation{`)
		}
		if add == nil {
			continue
		}
		end := strings.IndexByte(line, '}')
		if end >= 0 {
			line = line[:end]
		}
		for _, f := range strings.Fields(line) {
			add(f)
		}
		if end >= 0 {
			add = nil
		}
	}
	return d
}

// addException adds a word of \hyphenation, such as "ta-ble", with a
// hyphen at each point.
func (d *Dictionary) addException(s string) {
	var pts []int
	n := 0
	for _, r := range s {
		if r == '-' {
			pts = append(pts, n)
			continue
		}
		n++
	}
	word := strings.ToLower(strings.ReplaceAll(s, "-", ""))
	if utf8.RuneCountInString(word) != n {
		// strings.ToLower changed the number of letters, so the points
		// would not count the letters of the word
		return
	}
	d.exceptions[word] = pts
}

// ForLanguage returns the dictionary of the language lang, a language tag
// such as en-US or de_AT, or nil when ivy has no patterns for the language.
// The primary language of the tag selects the patterns:
//
//   - en: American English, for each variety of English;
//   - de: German in the reformed spelling of 1996, for each variety of
//     German;
//   - nl: Dutch;
//   - ru: Russian;
//   - sk: Slovak.
func ForLanguage(lang string) *Dictionary {
	primary, _, _ := strings.Cut(lang, "-")
	primary, _, _ = strings.Cut(primary, "_")
	switch strings.ToLower(primary) {
	case "en":
		return english()
	case "de":
		return germanDictionary()
	case "nl":
		return dutchDictionary()
	case "ru":
		return russianDictionary()
	case "sk":
		return slovakDictionary()
	}
	return nil
}
