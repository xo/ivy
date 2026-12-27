package layout

import (
	"testing"

	"github.com/xo/okage/svg"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fontdb"
)

// keptConfig returns a configuration of the fonts module with copies of
// the face of Droid Sans Fallback named MS Gothic and Microsoft YaHei, the
// fallback fonts of calibre for Japanese and Chinese text.
func keptConfig(t *testing.T) *FontConfiguration {
	t.Helper()
	db, first := fontdb.Load(officeFonts(t), false, ivy.Limits{}.WithDefaults(), testLogger())
	db = db.Clone()
	var droid *svg.FaceInfo
	for face := range db.Faces() {
		if face.Families[0].Name == "Droid Sans Fallback" {
			droid = face
		}
	}
	if droid == nil {
		t.Fatal("no Droid Sans Fallback")
	}
	for _, family := range []string{"MS Gothic", "Microsoft YaHei"} {
		info := *droid
		info.Families = []svg.FontFamilyName{{Name: family, Language: 0x0409}}
		db.PushFaceInfo(info)
	}
	return NewFontConfiguration(db, FontConfigurationOptions{FirstFaces: first})
}

// TestKeepBrowserFallbacks checks that a document with the fallback of a
// browser keeps the first fallback font of each character, whatever the
// language and the weight of the text that comes later, as calibre does,
// and that a document without it takes the font of the language of each
// text.
func TestKeepBrowserFallbacks(t *testing.T) {
	tests := []struct {
		name     string
		fallback string
		body     string
		exp      []string
	}{
		// After a bold Chinese 紅 in Microsoft YaHei, the 紅 of a text
		// without a language and of a Japanese text keep Microsoft YaHei.
		// 樓 keeps its own font, MS Gothic.
		{"chinese first", "browser",
			`<p lang="zh" style="font-weight: bold">紅</p><p id="a">紅</p><p id="b" lang="ja">紅</p><p id="c">樓</p>`,
			[]string{"Microsoft YaHei", "Microsoft YaHei", "MS Gothic"}},
		// After a 紅 without a language in MS Gothic, a Chinese 紅 keeps
		// MS Gothic.
		{"no language first", "browser",
			`<p>紅</p><p id="a" lang="zh">紅</p><p id="b" lang="zh-CN">紅</p><p id="c" lang="zh">樓</p>`,
			[]string{"MS Gothic", "MS Gothic", "Microsoft YaHei"}},
		// A hidden text keeps no font.
		{"hidden", "browser",
			`<p lang="zh" style="display: none">紅</p><p id="a">紅</p><p id="b">紅</p><p id="c">樓</p>`,
			[]string{"MS Gothic", "MS Gothic", "MS Gothic"}},
		{"auto", "auto",
			`<p lang="zh">紅</p><p id="a">紅</p><p id="b" lang="ja">紅</p><p id="c" lang="zh">樓</p>`,
			nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fc := keptConfig(t)
			h := fakeHTML(t, `<html style="font-family: serif; -ivy-font-fallback: `+test.fallback+`"><body>`+test.body, "", nil)
			styleFor := computedStyles(t, h, ComputedStylesOptions{FontConfig: fc})
			keepBrowserFallbacks(h.EtreeElement, styleFor, fc)
			kept := documentFallbacks(styleFor.Get(h.EtreeElement, ""))
			if test.exp == nil {
				if kept != nil {
					t.Fatalf("expected no kept fonts, got %v", kept.families)
				}
				return
			}
			for i, id := range []string{"a", "b", "c"} {
				var el *Element
				for e := range h.EtreeElement.IterTag("p") {
					if v, _ := e.Get("id"); v == id {
						el = e
					}
				}
				style := styleFor.Get(el, "")
				m, faces := fc.styleFontmap(style)
				r := []rune(el.Text)[0]
				if got := familyOf(t, fc, m.byFace[faces.ResolveFace(r)]); got != test.exp[i] {
					t.Errorf("%s: expected %s, got %s", id, test.exp[i], got)
				}
			}
		})
	}
}

// TestKeepBrowserFallbacksKey checks that the key of the font of a style
// in a document that keeps its fallback fonts tells the document, so that
// two documents do not share their shaped texts.
func TestKeepBrowserFallbacksKey(t *testing.T) {
	fc := keptConfig(t)
	keys := make([]string, 0, 2)
	for range 2 {
		h := fakeHTML(t, `<html style="-ivy-font-fallback: browser"><body><p lang="zh">紅</p>`, "", nil)
		styleFor := computedStyles(t, h, ComputedStylesOptions{FontConfig: fc})
		keepBrowserFallbacks(h.EtreeElement, styleFor, fc)
		keys = append(keys, fontStyleCacheKey(styleFor.Get(findElement(h.EtreeElement, "p"), ""), false))
	}
	if keys[0] == keys[1] {
		t.Error("two documents that keep fallback fonts share the key of a font")
	}
}
