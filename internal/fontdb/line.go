package fontdb

import (
	"sync"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy/internal/font"
)

// maxWordLines bounds the faces whose line wordLines keeps. A face past
// the bound is read again on each call.
const maxWordLines = 256

// wordLines holds the line of Word of each face that WordLine read, by the
// key of its source, or 0 for a face without one.
var wordLines = struct {
	sync.Mutex
	m map[font.SourceKey]float64
}{m: map[font.SourceKey]float64{}}

// WordLine returns the height of a single line of the font family name in
// Word, for a size of 1, and true, when db has the font and the table of
// the fonts of Windows does not hold it (D111). The height comes from the
// table hhea of the regular face that Find gives for name: its ascender,
// descender and line gap, as LibreOffice gives them. For Noto Sans it is
// 1.362, the line of libreoffice/docx/tdf134063.docx in LibreOffice, and
// the line of the Noto Sans that Word embeds in
// libreoffice/doc/landscape-letter-form.doc, whose usWinAscent and
// usWinDescent are those of hhea. The Noto Sans of a newer system has
// usWinAscent and usWinDescent of 1.519 em, which give lines that are too
// far apart. A face without the values of hhea takes the line of a font of
// the table (font.WindowsMetrics.WordLine).
//
// WordLine returns false for a font that the table holds, whose line comes
// from the table (font.WindowsLine), for a font that db does not have, and
// for a font without the code page Latin 1 or with a code page of East
// Asia, whose lines Word sets by other rules.
func WordLine(db *svg.FontDatabase, name string) (float64, bool) {
	if _, ok := font.WindowsMetricsOf(name); ok {
		return 0, false
	}
	id, ok := Find(db, name, 400, false)
	if !ok {
		return 0, false
	}
	src, ok := Source(db, id, nil)
	if !ok {
		return 0, false
	}
	key := src.Key()
	wordLines.Lock()
	r, ok := wordLines.m[key]
	wordLines.Unlock()
	if ok {
		return r, r > 0
	}
	r = 0
	if m, ok := src.WindowsMetrics(); ok {
		if line, ok := m.LatinLine(); ok {
			r = line
			if hhea := int(m.Ascender) - int(m.Descender) + int(m.LineGap); hhea > 0 {
				r = float64(hhea) / float64(m.UnitsPerEm)
			}
		}
	}
	wordLines.Lock()
	if len(wordLines.m) < maxWordLines {
		wordLines.m[key] = r
	}
	wordLines.Unlock()
	return r, r > 0
}

// wordEastAsian are the fonts that Word on the Windows VM of the review
// draws for an East Asian font that the VM does not have, by the language
// of the font. They are the fonts that the PDF files of Word of the review
// embed: Yu Gothic for MS Mincho (libreoffice/docx/tdf49073.docx and
// poi/doc/bug34898.doc), Microsoft JhengHei for PMingLiU
// (libreoffice/rtf/cjklist16.rtf), Microsoft YaHei for DengXian
// (aspose/docx/asian-typography.docx) and Malgun Gothic for the Korean text
// of libreoffice/rtf/cjklist24.rtf.
var wordEastAsian = map[Lang]string{
	Japanese:           "Yu Gothic",
	SimplifiedChinese:  "Microsoft YaHei",
	TraditionalChinese: "Microsoft JhengHei",
	Korean:             "Malgun Gothic",
}

// wordExtB are the fonts of Traditional Chinese that the Windows VM of the
// review does not have, by the name of LookupEastAsian, and the font of
// the VM whose line Word gives them: the font of the same design for the
// characters of the Extension B of Unicode. Word gives a line of 新細明體
// (PMingLiU) 1.3 em, the line of PMingLiU-ExtB, and draws its characters
// with Microsoft JhengHei (libreoffice/rtf/cjklist16.rtf).
var wordExtB = map[string]string{
	"PMingLiU": "PMingLiU-ExtB",
	"MingLiU":  "MingLiU-ExtB",
}

// WordEastAsian returns the font of the Windows VM of the review whose
// line Word gives the East Asian font name, and true, when the VM does not
// have name (font.WindowsHas). The font is the font of Extension B of
// PMingLiU and MingLiU (wordExtB), else the font that Word draws for the
// language of the font (ClassifyName). It returns false for a font that
// the VM has, for a font that is not East Asian, and for a font without a
// language.
func WordEastAsian(name string) (string, bool) {
	if name == "" || font.WindowsHas(name) {
		return "", false
	}
	if f, ok := LookupEastAsian(name); ok {
		if sub, ok := wordExtB[f.Family]; ok {
			return sub, true
		}
	}
	_, lang, ok := ClassifyName(name)
	if !ok {
		return "", false
	}
	return WordEastAsianLang(lang)
}

// WordEastAsianLang returns the font that Word on the Windows VM of the
// review draws for East Asian text of the language lang, when the font of
// the text lacks it, and true. It returns false for another language.
func WordEastAsianLang(lang Lang) (string, bool) {
	sub, ok := wordEastAsian[lang]
	return sub, ok
}
