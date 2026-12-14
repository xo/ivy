package hyphenation

import (
	"slices"
	"testing"
	"time"
)

func TestForLanguage(t *testing.T) {
	for _, lang := range []string{"en", "en-US", "EN-gb", "en_CA", "de", "de-DE", "de-AT", "de-CH", "nl", "nl-BE", "ru", "ru-RU", "sk", "sk-SK"} {
		if ForLanguage(lang) == nil {
			t.Errorf("no patterns for %q", lang)
		}
	}
	for _, lang := range []string{"", "hu", "hu-HU", "fr", "eng", "e", "sl"} {
		if ForLanguage(lang) != nil {
			t.Errorf("patterns for %q", lang)
		}
	}
}

func TestForLanguagePoints(t *testing.T) {
	for _, c := range []struct {
		lang, word string
		want       []int
	}{
		// hy-phen-ation
		{"en-US", "hyphenation", []int{2, 6}},
		{"en-US", "Hyphenation", []int{2, 6}},
		// the extra pattern .ev2 of ushyphmax.tex forbids ev-ery
		{"en-US", "every", nil},
		{"en-US", "a", nil},
		// Sil-ben-tren-nun-g, whose last point the caller leaves out
		{"de-DE", "Silbentrennung", []int{3, 6, 10, 13}},
		// an exception of the file: aan-dachts-trek-ker
		{"nl", "aandachtstrekker", []int{3, 9, 13}},
		// an exception of the file: биз-нес-мен
		{"ru", "бизнесмен", []int{3, 6}},
		// an exception of the file: me-tó-da
		{"sk", "metóda", []int{2, 4}},
	} {
		if got := ForLanguage(c.lang).Points(c.word); !slices.Equal(got, c.want) {
			t.Errorf("%s: Points(%q) = %v, want %v", c.lang, c.word, got, c.want)
		}
	}
}

// TestLoadTime checks that each file of patterns loads in less than a
// second, so that the first hyphenated line of a document does not wait
// long.
func TestLoadTime(t *testing.T) {
	for _, c := range []struct {
		lang string
		src  []byte
	}{{"de", german}, {"nl", dutch}, {"ru", russian}, {"sk", slovak}} {
		start := time.Now()
		d := parseTeX(c.src)
		el := time.Since(start)
		if len(d.h.pat) == 0 {
			t.Fatalf("%s: no patterns", c.lang)
		}
		t.Logf("%s: %d patterns, %d exceptions, %v", c.lang, len(d.h.pat), len(d.exceptions), el)
		if el > time.Second {
			t.Errorf("%s: loaded in %v", c.lang, el)
		}
	}
}
