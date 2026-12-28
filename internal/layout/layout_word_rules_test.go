// This file is not a port. It tests the properties of D77:
// -ivy-space-shrink, -ivy-line-rule, -ivy-line-break and
// -ivy-break-justify, and -ivy-trailing-height.

package layout

import (
	"strings"
	"testing"
)

// lineTexts returns the texts of the lines of a block, without the spaces
// at their ends.
func lineTexts(block *Box) []string {
	out := make([]string, 0, len(block.Children))
	for _, line := range block.Children {
		var b strings.Builder
		var walk func(box *Box)
		walk = func(box *Box) {
			if box.Kind == KindText {
				b.WriteString(box.Text)
			}
			for _, child := range box.Children {
				walk(child)
			}
		}
		walk(line)
		out = append(out, strings.TrimRight(b.String(), " \n"))
	}
	return out
}

// lineEnd returns the right edge of the last text of a line, without the
// spaces at its end.
func lineEnd(t *testing.T, line *Box) float64 {
	t.Helper()
	var last *Box
	var walk func(box *Box)
	walk = func(box *Box) {
		if box.Kind == KindText && strings.TrimSpace(box.Text) != "" {
			last = box
		}
		for _, child := range box.Children {
			walk(child)
		}
	}
	walk(line)
	if last == nil {
		t.Fatal("expected a text in the line")
	}
	// the width of the text has the justification spacing of its spaces
	// at the end too, which do not take room before the end
	n := len(last.Text) - len(strings.TrimRight(last.Text, " "))
	return last.PositionX + last.Width - float64(n)*last.JustificationSpacing
}

func TestSpaceShrink(t *testing.T) {
	// The spaces of weasyprint.otf are 20px wide. With 50%, each can
	// shrink by 10px, so "a a a a" of 140px fits in 110px with its 3
	// spaces of 10px. The last line is not justified, so it does not take
	// a fourth "a", and the shrink of a number is a part of the font size.
	for _, tt := range []struct {
		name, style string
		want        []string
	}{
		{"none", "", []string{"a a a", "a a a", "a a"}},
		{"percentage", "-ivy-space-shrink: 50%", []string{"a a a a", "a a a", "a"}},
		{"number", "-ivy-space-shrink: 0.5", []string{"a a a a", "a a a", "a"}},
		{"small", "-ivy-space-shrink: 25%", []string{"a a a", "a a a", "a a"}},
		{"pre-wrap", "-ivy-space-shrink: 50%; white-space: pre-wrap", []string{"a a a a", "a a a", "a"}},
		{"left", "-ivy-space-shrink: 50%; text-align: left", []string{"a a a", "a a a", "a a"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="width: 110px; text-align: justify; `+tt.style+`">a a a a a a a a</p>`)
			_, body := pageBody(t, pages[0])
			p := body.Children[0]
			if got := lineTexts(p); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Fatalf("got the lines %q, want %q", got, tt.want)
			}
			if tt.want[0] == "a a a a" {
				// the shrunk line ends at the right edge, 40 + 110
				assertNear(t, "the end of the first line", lineEnd(t, p.Children[0]), 150)
			}
		})
	}
}

func TestLineRuleExact(t *testing.T) {
	// A span of 40px in a line of 20px makes the line taller, about 26px,
	// but not with 'exact': the line keeps the 20px of the block, and its
	// baseline.
	for _, tt := range []struct {
		rule   string
		height float64
	}{
		{"auto", 26},
		{"exact", 20},
	} {
		t.Run(tt.rule, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="line-height: 20px; -ivy-line-rule: `+tt.rule+`">a<span style="font-size: 40px">b</span></p><p>c</p>`)
			_, body := pageBody(t, pages[0])
			p1, p2 := body.Children[0], body.Children[1]
			if tt.rule == "auto" {
				if p1.Height < 25 || p2.PositionY != p1.Height {
					t.Errorf("expected a taller line, got the paragraph of %g and the next at %g", p1.Height, p2.PositionY)
				}
				return
			}
			assertApprox(t, "the height of the paragraph", p1.Height, tt.height)
			assertApprox(t, "the top of the next paragraph", p2.PositionY, tt.height)
			{
				line := only(t, p1)
				assertNear(t, "the baseline of the line", line.PositionY+line.Baseline, 16)
			}
		})
	}
}

func TestLineRuleExactBaseline(t *testing.T) {
	// The baseline of an exact line is 80% of its height below its top,
	// as in Word, whatever the size of its font: 32px in a line of 40px,
	// 8px in a line of 10px.
	for _, tt := range []struct {
		style    string
		baseline float64
	}{
		{"line-height: 40px", 32},
		{"line-height: 40px; font-size: 10px", 32},
		{"line-height: 10px", 8},
	} {
		pages := renderPages(t, wordStyle+`<p style="-ivy-line-rule: exact; `+tt.style+`">a</p>`)
		_, body := pageBody(t, pages[0])
		line := only(t, body.Children[0])
		assertNear(t, tt.style+": the baseline of the line", line.PositionY+line.Baseline, tt.baseline)
	}
}

func TestLineBreakWord(t *testing.T) {
	// A line breaks after "/" by UAX #14, but not with 'word97'. It does
	// not break after "-" before a digit, but does with 'word' and
	// 'word97'.
	for _, tt := range []struct {
		name, rule, text string
		want             []string
	}{
		{"slash", "auto", "aa/aaaaa", []string{"aa/", "aaaaa"}},
		{"slash word", "word", "aa/aaaaa", []string{"aa/", "aaaaa"}},
		{"slash word97", "word97", "aa/aaaaa", []string{"aa/aaaaa"}},
		{"hyphen digit", "auto", "aa-55555", []string{"aa-55555"}},
		{"hyphen digit word", "word", "aa-55555", []string{"aa-", "55555"}},
		{"hyphen digit word97", "word97", "aa-55555", []string{"aa-", "55555"}},
		{"minus", "word", "a -55555", []string{"a", "-55555"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="width: 120px; -ivy-line-break: `+tt.rule+`">`+tt.text+`</p>`)
			_, body := pageBody(t, pages[0])
			if got := lineTexts(body.Children[0]); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("got the lines %q, want %q", got, tt.want)
			}
		})
	}
}

// TestBrowserOpenBreaks checks that a line of the browser rules breaks
// between two ASCII characters as Chromium does: before "{" or "[" after
// "=", "}" or "]", after a hyphen before a digit, but not after a slash or
// a minus sign. A pre-wrap text keeps the breaks of UAX #14.
func TestBrowserOpenBreaks(t *testing.T) {
	for _, tt := range []struct {
		name, fallback, space, text string
		want                        []string
	}{
		{"auto", "auto", "normal", "aa={bbbb}", []string{"aa={bbbb}"}},
		{"browser brace", "browser", "normal", "aa={bbbb}", []string{"aa=", "{bbbb}"}},
		{"browser bracket", "browser", "normal", "aa}[bbbb]", []string{"aa}", "[bbbb]"}},
		{"browser brackets", "browser", "normal", "aa][bbbb]", []string{"aa]", "[bbbb]"}},
		{"browser letter", "browser", "normal", "aaa[bbbb]", []string{"aaa[bbbb]"}},
		{"browser pre-wrap", "browser", "pre-wrap", "aa={bbbb}", []string{"aa={bbbb}"}},
		{"auto slash", "auto", "normal", "aa/aaaaa", []string{"aa/", "aaaaa"}},
		{"browser slash", "browser", "normal", "aa/aaaaa", []string{"aa/aaaaa"}},
		{"browser hyphen digit", "browser", "normal", "aa-55555", []string{"aa-", "55555"}},
		{"browser minus", "browser", "normal", "a -55555", []string{"a", "-55555"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="width: 120px; -ivy-font-fallback: `+tt.fallback+
				`; white-space: `+tt.space+`">`+tt.text+`</p>`)
			_, body := pageBody(t, pages[0])
			if got := lineTexts(body.Children[0]); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("got the lines %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBreakJustify(t *testing.T) {
	// The line "a a" of 60px that ends in the break is justified with
	// 'justify', to the right edge at 40 + 100, but the last line is not.
	for _, tt := range []struct {
		value     string
		firstEnd  float64
		secondEnd float64
	}{
		{"none", 100, 100},
		{"justify", 140, 100},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="width: 100px; text-align: justify; white-space: pre-wrap; -ivy-break-justify: `+tt.value+`">a a<br>a a</p>`)
			_, body := pageBody(t, pages[0])
			p := body.Children[0]
			if len(p.Children) != 2 {
				t.Fatalf("expected 2 lines, got %d", len(p.Children))
			}
			assertNear(t, "the end of the first line", lineEnd(t, p.Children[0]), tt.firstEnd)
			assertNear(t, "the end of the last line", lineEnd(t, p.Children[1]), tt.secondEnd)
		})
	}
}

func TestTrailingHeight(t *testing.T) {
	// A space or a tab of 40px in a line of 20px makes the line taller, but
	// not with 'none', at the end, in the middle or at the start of the
	// line, also when the line holds only spaces. A no-break space and a
	// letter still count.
	for _, tt := range []struct {
		name, value, html string
		tall              bool
	}{
		{"auto", "auto", `a<span style="font-size: 40px"> </span>`, true},
		{"space", "none", `a<span style="font-size: 40px"> </span>`, false},
		{"tab", "none", `a<span style="font-size: 40px">&#9;&#x2003;</span>`, false},
		{"nested", "none", `a<span style="font-size: 40px"><span> </span>&#x2002;</span>`, false},
		{"only spaces", "none", `<span style="font-size: 40px"> </span>`, false},
		{"no-break space", "none", `a<span style="font-size: 40px">&#xa0;</span>`, true},
		{"before the text", "none", `<span style="font-size: 40px"> </span>a`, false},
		{"middle", "none", `a<span style="font-size: 40px">  </span>b`, false},
		{"middle auto", "auto", `a<span style="font-size: 40px">  </span>b`, true},
		{"letter", "none", `a<span style="font-size: 40px"> x </span>b`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="white-space: pre-wrap; -ivy-trailing-height: `+tt.value+`">`+tt.html+`</p><p>c</p>`)
			_, body := pageBody(t, pages[0])
			p1, p2 := body.Children[0], body.Children[1]
			if tt.tall {
				if p1.Height < 25 {
					t.Errorf("expected a taller line, got the paragraph of %g", p1.Height)
				}
				return
			}
			assertApprox(t, "the height of the paragraph", p1.Height, 20)
			assertApprox(t, "the top of the next paragraph", p2.PositionY, 20)
			line := only(t, p1)
			assertNear(t, "the baseline of the line", line.PositionY+line.Baseline, 16)
		})
	}
}

func TestMultipleExtent(t *testing.T) {
	// The line of 40px at the multiple 2 holds "a" of 20px, with a single
	// line of 20px, and "b" of 40px, whose text of 40px fills its line.
	// The font has an ascent of 0.8 em and a descent of 0.2 em. "a" has
	// 4px below the baseline and the room of 20px of the multiple below
	// that, and "b" has 32px above the baseline and 8px below. CSS gives
	// the line 32px + 24px. Word gives it the largest ascent, the largest
	// descent and the largest room, 32px + 8px + 20px, with 'win'.
	for _, tt := range []struct {
		metrics string
		height  float64
	}{
		{"auto", 56},
		{"win", 60},
	} {
		t.Run(tt.metrics, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="line-height: 40px; -ivy-line-multiple: 2; -ivy-font-metrics: `+
				tt.metrics+`">a<span style="font-size: 40px">b</span></p>`)
			_, body := pageBody(t, pages[0])
			assertNear(t, "the height of the paragraph", body.Children[0].Height, tt.height)
		})
	}
	// A span of 40px that holds only white space gives no room and no
	// descent with 'win', so the line is as high as with 'auto'.
	t.Run("space", func(t *testing.T) {
		heights := make([]float64, 0, 2)
		for _, metrics := range []string{"auto", "win"} {
			pages := renderPages(t, wordStyle+`<p style="line-height: 40px; -ivy-line-multiple: 2; -ivy-font-metrics: `+
				metrics+`">a<span style="font-size: 40px"> </span>c</p>`)
			_, body := pageBody(t, pages[0])
			heights = append(heights, body.Children[0].Height)
		}
		assertNear(t, "the height of the paragraph with 'win'", heights[1], heights[0])
	})
}

func TestAdvanceGrid(t *testing.T) {
	// With -ivy-advance-grid, the advance of each glyph of 10.4px rounds
	// to 10px, so that "aaaaa aaaaa" fits in 112px, as PowerPoint rounds
	// the advances to 1/8 pt before it breaks the lines (D116). Without
	// it, the text is 114.4px wide and breaks.
	for _, tt := range []struct {
		name, grid string
		want       []string
		width      float64
	}{
		{"none", "none", []string{"aaaaa", "aaaaa"}, 52},
		{"zero", "0", []string{"aaaaa", "aaaaa"}, 52},
		{"grid", "1px", []string{"aaaaa aaaaa"}, 110},
		{"coarse", "0.75pt", []string{"aaaaa aaaaa"}, 110},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="width: 112px; font-size: 10.4px; -ivy-advance-grid: `+tt.grid+`">aaaaa aaaaa</p>`)
			_, body := pageBody(t, pages[0])
			p := body.Children[0]
			if got := lineTexts(p); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Fatalf("got the lines %q, want %q", got, tt.want)
			}
			assertNear(t, "the end of the first line", lineEnd(t, p.Children[0])-p.Children[0].PositionX, tt.width)
		})
	}
}

func TestLineGrid(t *testing.T) {
	// With -ivy-line-grid, a line takes as many lines of the grid as its
	// tallest inline box needs, and its content is in the middle of them,
	// as Word sets a line on a grid of lines (libreoffice/rtf/cjklist24.rtf).
	for _, tt := range []struct {
		name, grid, html string
		height, y        float64
	}{
		{"none", "none", `a`, 20, 0},
		{"one", "30px", `a`, 30, 5},
		{"two", "30px", `a<span style="line-height: 35px">b</span>`, 60, 20},
		{"almost", "30px", `a<span style="line-height: 30.2px">b</span>`, 30, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<p style="-ivy-line-grid: `+tt.grid+`">`+tt.html+`</p>`)
			_, body := pageBody(t, pages[0])
			line := only(t, body.Children[0])
			assertNear(t, "the height of the line", line.Height, tt.height)
			text := line.Children[0]
			assertNear(t, "the top of the text", text.PositionY-line.PositionY, tt.y)
		})
	}
}

// TestHyphenateLimitLines checks that -ivy-hyphenate-limit-lines stops
// hyphens: auto after that many lines in a row that end in a hyphen, as
// w:consecutiveHyphenLimit of Word does (D112).
func TestHyphenateLimitLines(t *testing.T) {
	hyphenRun := func(lines []string) int {
		run, most := 0, 0
		for _, line := range lines[:len(lines)-1] {
			if strings.HasSuffix(line, "‐") {
				run++
				most = max(most, run)
			} else {
				run = 0
			}
		}
		return most
	}
	// Each line of 15 characters of 20px holds "hyphenation hy" and a
	// hyphen, and then "phenation hy" and a hyphen, without a limit.
	text := strings.Repeat("hyphenation ", 8)
	for _, tt := range []struct {
		limit string
		most  int
	}{
		{"no-limit", 7},
		{"1", 1},
		{"2", 2},
	} {
		t.Run(tt.limit, func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<style>@page { size: 400px 400px }</style>`+
				`<p lang="en" style="width: 300px; hyphens: auto; -ivy-hyphenate-limit-lines: `+tt.limit+`">`+text+`</p>`)
			_, body := pageBody(t, pages[0])
			lines := lineTexts(body.Children[0])
			if got := hyphenRun(lines); got != tt.most {
				t.Errorf("got %d lines in a row with a hyphen, want %d: %q", got, tt.most, lines)
			}
		})
	}
}

// TestHyphenateCaps checks that -ivy-hyphenate-caps: none keeps a word of
// capital letters whole, as w:doNotHyphenateCaps of Word does (D112).
func TestHyphenateCaps(t *testing.T) {
	for _, tt := range []struct {
		caps, text string
		hyphen     bool
	}{
		{"auto", "HYPHENATION HYPHENATION", true},
		{"none", "HYPHENATION HYPHENATION", false},
		{"none", "hyphenation hyphenation", true},
	} {
		t.Run(tt.caps+" "+tt.text[:1], func(t *testing.T) {
			pages := renderPages(t, wordStyle+`<style>@page { size: 400px 400px }</style>`+
				`<p lang="en" style="width: 300px; hyphens: auto; -ivy-hyphenate-caps: `+
				tt.caps+`">`+tt.text+`</p>`)
			_, body := pageBody(t, pages[0])
			lines := lineTexts(body.Children[0])
			if got := strings.Contains(strings.Join(lines, "|"), "‐"); got != tt.hyphen {
				t.Errorf("got the lines %q, want a hyphen %v", lines, tt.hyphen)
			}
		})
	}
}

// TestThaiBreaks checks that a line of Thai breaks between the words of
// the dictionary of ICU, as Chrome breaks it (D124). UAX #14 gives no
// break inside the text.
func TestThaiBreaks(t *testing.T) {
	pages := renderPages(t, wordStyle+`<p style="width: 120px">ภาษาไทยง่ายนิดเดียว</p>`)
	_, body := pageBody(t, pages[0])
	lines := lineTexts(body.Children[0])
	if len(lines) < 2 {
		t.Fatalf("got the lines %q, want more than one", lines)
	}
	words := map[string]bool{"ภาษา": true, "ไทย": true, "ง่าย": true, "นิด": true, "เดียว": true}
	for _, line := range lines {
		for line != "" {
			found := false
			for w := range words {
				if rest, ok := strings.CutPrefix(line, w); ok {
					line, found = rest, true
					break
				}
			}
			if !found {
				t.Fatalf("the lines %q break inside a word", lines)
			}
		}
	}
}
