// This file ports ThaiBreakEngine and PossibleWord of
// icu4c/source/common/dictbe.cpp of ICU at the commit
// ddc6b66926bfac6036144ca9902992a0d6d50af9, the tag release-79.1.
//
// © 2016 and later: Unicode, Inc. and others.
// License & terms of use: http://www.unicode.org/copyright.html
// Copyright (C) 2006-2016, International Business Machines Corporation
// and others. All Rights Reserved.

package thaidict

// The constants of ThaiBreakEngine.
const (
	// lookahead is the number of words in a row that are good enough.
	lookahead = 3
	// rootCombineThreshold: a text that is not a word is not joined to a
	// word before it that is this long or longer.
	rootCombineThreshold = 3
	// prefixCombineThreshold: a text that is not a word, and that shares
	// this many characters or more with a word, is not joined to the word
	// before it.
	prefixCombineThreshold = 3
	// minWordSpan is the number of characters of two words of the
	// shortest length, 2.
	minWordSpan = 4
	// maxCandidates is POSSIBLE_WORD_LIST_MAX: the number of words that
	// can start at one place.
	maxCandidates = 20
)

// The Thai characters that ThaiBreakEngine names, as bytes of the
// dictionary.
const (
	paiyannoi  = 0x2f // U+0E2F THAI CHARACTER PAIYANNOI, the elision
	maiyamok   = 0x46 // U+0E46 THAI CHARACTER MAIYAMOK, the repeat
	maiHanAkat = 0x31 // U+0E31 THAI CHARACTER MAI HAN-AKAT, a mark
)

// isThai reports whether r is in the set of ThaiBreakEngine, the Thai
// characters of the class SA of UAX #14: U+0E01 to U+0E3A and U+0E40 to
// U+0E4E.
func isThai(r rune) bool {
	return r >= 0x0e01 && r <= 0x0e3a || r >= 0x0e40 && r <= 0x0e4e
}

// isMark reports whether the byte c is a mark of the set, fMarkSet: a
// character that a line never breaks before.
func isMark(c byte) bool {
	return c == maiHanAkat || c >= 0x34 && c <= 0x3a || c >= 0x47 && c <= 0x4e
}

// isEndWord reports whether a word can end with the byte c, fEndWordSet:
// each character of the set but MAI HAN-AKAT and SARA E to SARA AI
// MAIMALAI.
func isEndWord(c byte) bool {
	return c != maiHanAkat && (c < 0x40 || c > 0x44)
}

// isBeginWord reports whether a word can start with the byte c,
// fBeginWordSet: KO KAI to HO NOKHUK, and SARA E to SARA AI MAIMALAI.
func isBeginWord(c byte) bool {
	return c >= 0x01 && c <= 0x2e || c >= 0x40 && c <= 0x44
}

// isSuffix reports whether c is PAIYANNOI or MAIYAMOK, fSuffixSet.
func isSuffix(c byte) bool {
	return c == paiyannoi || c == maiyamok
}

// Breaks calls mark with the index of each rune of text before which a
// line can break between two Thai words. It finds the runs of Thai
// characters, and divides each run into the words of the dictionary as
// ICU does: the longest words that let the next words match, and the
// rules of ThaiBreakEngine for the text that no word matches.
func Breaks(text []rune, mark func(i int)) {
	var buf []byte
	for i := 0; i < len(text); {
		if !isThai(text[i]) {
			i++
			continue
		}
		start := i
		for i < len(text) && isThai(text[i]) {
			i++
		}
		if i-start <= minWordSpan {
			continue
		}
		buf = buf[:0]
		for _, r := range text[start:i] {
			buf = append(buf, byte(r-offset))
		}
		divide(load(), buf, func(j int) { mark(start + j) })
	}
}

// scanner is the UText of ThaiBreakEngine: the text of a run and the
// position in it.
type scanner struct {
	dict *dictionary
	text []byte
	pos  int
}

// possibleWord is PossibleWord of ICU: the words that start at one place
// of the text. A length is in bytes, which is in characters too.
type possibleWord struct {
	// count is the number of words.
	count int
	// prefix is the longest start of a word, as matches gives it.
	prefix int
	// offset is the place of the words in the text, or -1.
	offset int
	// mark is the word that the engine prefers.
	mark int
	// current is the word that the engine looks at.
	current int
	// lengths holds the lengths of the words, from the shortest.
	lengths [maxCandidates]int
}

// candidates finds the words at the position of s, selects the longest,
// moves s after it and returns the number of words.
func (w *possibleWord) candidates(s *scanner) int {
	start := s.pos
	if start != w.offset {
		w.offset = start
		w.count, w.prefix = s.dict.matches(s.text[start:], w.lengths[:])
	}
	if w.count > 0 {
		s.pos = start + w.lengths[w.count-1]
	}
	w.current = w.count - 1
	w.mark = w.current
	return w.count
}

// acceptMarked moves s after the marked word, and returns its length.
func (w *possibleWord) acceptMarked(s *scanner) int {
	s.pos = w.offset + w.lengths[w.mark]
	return w.lengths[w.mark]
}

// backUp moves to the next shorter word, and s after it. It reports
// whether that word exists.
func (w *possibleWord) backUp(s *scanner) bool {
	if w.current > 0 {
		w.current--
		s.pos = w.offset + w.lengths[w.current]
		return true
	}
	return false
}

// markCurrent marks the current word as the one that the engine prefers.
func (w *possibleWord) markCurrent() {
	w.mark = w.current
}

// divide is ThaiBreakEngine::divideUpDictionaryRange. It calls mark with
// the index of each break between two words of the run text, in bytes of
// the dictionary, except a break at its end.
//
// Port: the run is the whole text, so a length in code units is a length
// in code points, and the text after the run is not read.
func divide(d *dictionary, text []byte, mark func(i int)) {
	end := len(text)
	if end <= minWordSpan {
		// Not enough characters for two words.
		return
	}
	s := &scanner{dict: d, text: text}
	var words [lookahead]possibleWord
	for i := range words {
		words[i].offset = -1
	}
	wordsFound := 0
	for s.pos < end {
		current := s.pos
		wordLength, cpWordLength := 0, 0

		// Look for candidate words at the current position.
		w := &words[wordsFound%lookahead]
		switch candidates := w.candidates(s); {
		case candidates == 1:
			// If there is exactly one, take it.
			wordLength = w.acceptMarked(s)
			cpWordLength = wordLength
			wordsFound++
		case candidates > 1:
			// If there are more, take the one that leads to the most
			// words, unless the run ends there.
			if s.pos < end {
				findBest(s, &words, wordsFound)
			}
			wordLength = w.acceptMarked(s)
			cpWordLength = wordLength
			wordsFound++
		}

		// Look ahead to the next word. If it is not a word of the
		// dictionary, join it to the word just found, if there is one, but
		// only if that word is shorter than the threshold.
		if s.pos < end && cpWordLength < rootCombineThreshold {
			next := &words[wordsFound%lookahead]
			if next.candidates(s) <= 0 && (wordLength == 0 || next.prefix < prefixCombineThreshold) {
				// Look for a place where a word can start.
				remaining := end - (current + wordLength)
				chars := 0
				for {
					pc := text[s.pos]
					s.pos++
					chars++
					remaining--
					if remaining <= 0 {
						break
					}
					uc := text[s.pos]
					if isEndWord(pc) && isBeginWord(uc) {
						n := words[(wordsFound+1)%lookahead].candidates(s)
						s.pos = current + wordLength + chars
						if n > 0 {
							break
						}
					}
				}
				// Count a word if there was none.
				if wordLength <= 0 {
					wordsFound++
				}
				wordLength += chars
			} else {
				// Go back for the next round.
				s.pos = current + wordLength
			}
		}

		// Never stop before a combining mark.
		for s.pos < end && isMark(text[s.pos]) {
			s.pos++
			wordLength++
		}

		// Look ahead for a suffix if no word of the dictionary follows.
		if s.pos < end && wordLength > 0 {
			if words[wordsFound%lookahead].candidates(s) <= 0 && isSuffix(text[s.pos]) {
				uc := int(text[s.pos])
				if uc == paiyannoi && !isSuffix(text[s.pos-1]) {
					// Add PAIYANNOI to the word.
					s.pos++
					wordLength++
					uc = -1
					if s.pos < end {
						uc = int(text[s.pos])
					}
				}
				if uc == maiyamok && text[s.pos-1] != maiyamok {
					// Add MAIYAMOK to the word.
					s.pos++
					wordLength++
				}
			} else {
				s.pos = current + wordLength
			}
		}

		// A break that ends the run is not a break.
		if wordLength > 0 && current+wordLength < end {
			mark(current + wordLength)
		}
	}
}

// findBest is the loop of divideUpDictionaryRange that looks for the
// longest word at the position that a second word follows, and for the
// second word that a third word follows. It marks that word of
// words[wordsFound%lookahead].
func findBest(s *scanner, words *[lookahead]possibleWord, wordsFound int) {
	first := &words[wordsFound%lookahead]
	second := &words[(wordsFound+1)%lookahead]
	third := &words[(wordsFound+2)%lookahead]
	for {
		if second.candidates(s) > 0 {
			// Another word follows: mark the first word as a good one.
			first.markCurrent()
			if s.pos >= len(s.text) {
				return
			}
			// See if a third word follows one of the second words.
			for {
				if third.candidates(s) > 0 {
					first.markCurrent()
					return
				}
				if !second.backUp(s) {
					break
				}
			}
		}
		if !first.backUp(s) {
			return
		}
	}
}
