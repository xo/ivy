// This file is not a port. It tests the page floats of
// -ivy-float-position (D60).

package layout

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// pageFloatStyle is the style of the tests of D60. A page of 300px has
// margins of 50px, so its page area is 200px square and holds 10 lines of
// 20px. A float is 100px wide and 60px high.
const pageFloatStyle = `
      <style>
        @font-face { src: url(weasyprint.otf); font-family: weasyprint }
        @page { size: 300px 300px; margin: 50px }
        body { margin: 0; font: 20px/20px weasyprint }
        p { margin: 0; orphans: 1; widows: 1 }
        .f { float: left; width: 100px; height: 60px }
      </style>`

// paragraphs returns n paragraphs of one line each, with the texts Pfrom
// to P(from+n-1).
func paragraphs(from, n int) string {
	var b strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&b, "<p>P%d</p>", i)
	}
	return b.String()
}

// renderPageFloats lays out a document and returns its pages and the
// number of layouts of pages.
func renderPageFloats(t *testing.T, source string) ([]*Box, int) {
	t.Helper()
	p := parseBase(t, source, testBaseURL, nil)
	root, err := p.builder.buildFormattingStructure(p.html.EtreeElement)
	if err != nil {
		t.Fatal(err)
	}
	doc := NewDocument(p.html, root, p.styleFor, DocumentOptions{
		FontConfig:      p.fc,
		TargetCollector: p.builder.targetCollector,
		CounterStyle:    p.builder.counterStyle,
		Footnotes:       p.builder.footnotes,
	})
	pages, err := doc.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return pages, doc.lc.pageFloats.layouts
}

// describePages describes the pages: for each page, the floats of the
// class f as F<id>@x,y of their border boxes, and the text boxes that
// start with P as <text>@x,y, in the order of the tree.
func describePages(pages []*Box) string {
	out := make([]string, 0, len(pages))
	for _, page := range pages {
		var items []string
		page.Descendants(func(d *Box) bool {
			switch {
			case d.IsFloated() && d.Element != nil && d.Element.GetDefault("class", "") == "f" && !d.IsTable():
				items = append(items, fmt.Sprintf("F%s@%g,%g", d.Element.GetDefault("id", ""), d.BorderBoxX(), d.BorderBoxY()))
			case d.Kind == KindText && strings.HasPrefix(d.Text, "P"):
				items = append(items, fmt.Sprintf("%s@%g,%g", d.Text, d.PositionX, d.PositionY))
			}
			return true
		})
		out = append(out, strings.Join(items, " "))
	}
	return strings.Join(out, " | ")
}

// pageFloat returns a float of the class f with the id id and the style
// -ivy-float-position: value, and more style.
func pageFloatDiv(id, value, more string) string {
	return `<div class=f id=` + id + ` style="-ivy-float-position: ` + value + `; ` + more + `"></div>`
}

func TestFloatPositionValidation(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  Value
	}{
		{"auto", String("auto")},
		{"margin 1in", Tuple{String("margin"), Float(96)}},
		{"10px page", Tuple{String("page"), Float(10)}},
		{"page -10px", Tuple{String("page"), Float(-10)}},
		{"margin 0", Tuple{String("margin"), Float(0)}},
		{"bottom margin", Tuple{String("margin"), String("bottom")}},
		{"page center", Tuple{String("page"), String("center")}},
		{"margin top", Tuple{String("margin"), String("top")}},
		{"line -10px", Tuple{String("line"), Float(-10)}},
		{"10px block", Tuple{String("block"), Float(10)}},
		// The values that are not valid keep the initial value.
		{"margin", String("auto")},
		{"10px", String("auto")},
		{"margin page", String("auto")},
		{"margin 10%", String("auto")},
		{"margin top 10px", String("auto")},
		{"column 10px", String("auto")},
		{"top bottom", String("auto")},
		{"line top", String("auto")},
		{"block center", String("auto")},
	} {
		t.Run(tt.value, func(t *testing.T) {
			page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-position: `+tt.value+` }</style><div></div>`)[0]
			var got Value
			page.Descendants(func(d *Box) bool {
				if d.ElementTag == "div" {
					got = d.Style.Get("float_position")
				}
				return got == nil
			})
			if !Equal(got, tt.want) {
				t.Errorf("-ivy-float-position: %s = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
	// The property is not inherited.
	page := renderPages(t, `<div style="-ivy-float-position: margin 1px"><p>a</p></div>`)[0]
	page.Descendants(func(d *Box) bool {
		if d.ElementTag == "p" && !isStr(d.Style.Get("float_position"), "auto") {
			t.Errorf("p has -ivy-float-position: %v, want auto", d.Style.Get("float_position"))
		}
		return true
	})
}

func TestFloatOverlapValidation(t *testing.T) {
	for _, tt := range []struct {
		value, want string
	}{
		{"allow", "allow"},
		{"avoid", "avoid"},
		// The values that are not valid keep the initial value.
		{"never", "allow"},
		{"avoid avoid", "allow"},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-overlap: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("float_overlap")
			}
			return got == nil
		})
		if !Equal(got, String(tt.want)) {
			t.Errorf("-ivy-float-overlap: %s = %v, want %s", tt.value, got, tt.want)
		}
	}
}

func TestFloatPageValidation(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  Value
	}{
		{"auto", String("auto")},
		{"2", Int(2)},
		{"5000", Int(maxFloatPage)},
		// The values that are not valid keep the initial value.
		{"0", String("auto")},
		{"-1", String("auto")},
		{"1.5", String("auto")},
		{"2 3", String("auto")},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-page: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("float_page")
			}
			return got == nil
		})
		if !Equal(got, tt.want) {
			t.Errorf("-ivy-float-page: %s = %v, want %v", tt.value, got, tt.want)
		}
	}
}

func TestFloatPagePasses(t *testing.T) {
	// counter(pages) makes the pages in two passes. The second pass keeps
	// the blank page and the page of the float after the flow.
	pages, _ := renderPageFloats(t, pageFloatStyle+`<style>@page { @bottom-center { content: counter(pages) } }</style>`+
		pageFloatDiv("a", "margin 20px", "-ivy-float-page: 3")+paragraphs(1, 2))
	if got, want := describePages(pages), "P1@50,50 P2@50,70 |  | Fa@50,70"; got != want {
		t.Errorf("pages =\n%s\nwant\n%s", got, want)
	}
}

func TestPageFloatPosition(t *testing.T) {
	// The anchor of the float is after P1, at y = 70. The page area is
	// from y = 50 to y = 250, and the page from 0 to 300.
	for _, tt := range []struct {
		value, more string
		y           float64
		layouts     int
	}{
		{"margin 20px", "", 70, 1},
		{"margin 0", "", 50, 2},
		{"margin -10px", "", 40, 2},
		{"margin 100px", "", 150, 1},
		{"page 20px", "", 20, 2},
		{"page 120px", "", 120, 1},
		{"margin top", "", 50, 2},
		{"margin center", "", 120, 1},
		{"margin bottom", "", 190, 1},
		{"page top", "", 0, 2},
		{"page center", "", 120, 1},
		{"page bottom", "", 240, 1},
		// A float that passes the bottom of its area moves up until it
		// fits.
		{"margin 180px", "", 190, 1},
		{"page 280px", "", 240, 1},
		// A float that is taller than its area moves up to the top of the
		// area, and not above it. So does a float at the bottom or at the
		// center of its area.
		{"margin 100px", "height: 300px", 50, 2},
		{"page bottom", "height: 400px", 0, 2},
		{"margin center", "height: 300px", 50, 2},
		// The margins of the float stay its distances from the text, and
		// the position is the one of its border box.
		{"margin 100px", "margin: 10px", 150, 1},
	} {
		t.Run(tt.value+" "+tt.more, func(t *testing.T) {
			pages, layouts := renderPageFloats(t, pageFloatStyle+paragraphs(1, 1)+
				pageFloatDiv("a", tt.value, tt.more)+paragraphs(2, 3))
			want := fmt.Sprintf("Fa@50,%g", tt.y)
			if strings.Contains(tt.more, "margin") {
				want = fmt.Sprintf("Fa@60,%g", tt.y)
			}
			if got := describePages(pages); !strings.HasPrefix(got, want+" ") && !strings.Contains(got, " "+want+" ") {
				t.Errorf("pages = %s, want %s", got, want)
			}
			if layouts != tt.layouts {
				t.Errorf("%d layouts, want %d", layouts, tt.layouts)
			}
		})
	}
}

func TestPageFloat(t *testing.T) {
	for _, tt := range []struct {
		name    string
		body    string
		want    string
		layouts int
	}{{
		// The float is above its anchor. The page is made again with the
		// float placed before the flow, so the text before the anchor
		// wraps around it, and the flow skips the float at its anchor.
		"above the anchor",
		paragraphs(1, 6) + pageFloatDiv("a", "margin 20px", "") + paragraphs(7, 2),
		"Fa@50,70 P1@50,50 P2@150,70 P3@150,90 P4@150,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190",
		2,
	}, {
		// The float is below its anchor. It covers no line, and the page
		// has one layout.
		"below the anchor",
		paragraphs(1, 1) + pageFloatDiv("a", "margin bottom", "") + paragraphs(2, 9),
		"P1@50,50 Fa@50,190 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@150,190 P9@150,210 P10@150,230",
		1,
	}, {
		// The float is on the page of its anchor.
		"next page",
		paragraphs(1, 15) + pageFloatDiv("a", "margin 20px", "") + paragraphs(16, 2),
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 | " +
			"Fa@50,70 P11@50,50 P12@150,70 P13@150,90 P14@150,110 P15@50,130 P16@50,150 P17@50,170",
		3,
	}, {
		// The float of -ivy-float-page waits for the page 2, which places
		// it before its flow.
		"float page",
		pageFloatDiv("a", "margin 20px", "-ivy-float-page: 2") + paragraphs(1, 15),
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 | " +
			"Fa@50,70 P11@50,50 P12@150,70 P13@150,90 P14@150,110 P15@50,130",
		2,
	}, {
		// The page 2 is a left page with other margins. The float that
		// waits for it keeps its place in the page area of that page.
		"float page left",
		`<style>@page :left { margin-left: 20px; margin-right: 80px }</style>` +
			pageFloatDiv("a", "margin 20px", "-ivy-float-page: 2; margin-left: 30px") + paragraphs(1, 15),
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 | " +
			"Fa@50,70 P11@20,50 P12@150,70 P13@150,90 P14@150,110 P15@20,130",
		2,
	}, {
		// The flow ends before the page of the float, so a blank page
		// comes before the page 3 of the float.
		"float page after the flow",
		pageFloatDiv("a", "margin 20px", "-ivy-float-page: 3") + paragraphs(1, 2),
		"P1@50,50 P2@50,70 |  | Fa@50,70",
		3,
	}, {
		// The flow meets the float of the page 1 on the page 2, so the
		// float is on the page 2.
		"float page before",
		paragraphs(1, 15) + pageFloatDiv("a", "margin 20px", "-ivy-float-page: 1") + paragraphs(16, 2),
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 | " +
			"Fa@50,70 P11@50,50 P12@150,70 P13@150,90 P14@150,110 P15@50,130 P16@50,150 P17@50,170",
		3,
	}, {
		// A float at the right keeps its side.
		"right",
		paragraphs(1, 4) + pageFloatDiv("a", "margin 0", "float: right") + paragraphs(5, 1),
		"Fa@150,50 P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130",
		2,
	}, {
		// Two floats at the same place cover each other. The layout does
		// not move a page float for the other floats.
		"two floats",
		paragraphs(1, 4) + pageFloatDiv("a", "margin 20px", "") + paragraphs(5, 1) +
			pageFloatDiv("b", "margin 20px", "") + paragraphs(6, 1),
		"Fa@50,70 Fb@50,70 P1@50,50 P2@150,70 P3@150,90 P4@150,110 P5@50,130 P6@50,150",
		2,
	}, {
		// A float with -ivy-float-overlap: avoid moves down below the
		// page float before it that it covers, also when that float
		// allows the overlap. Its margins do not count.
		"avoid",
		paragraphs(1, 4) + pageFloatDiv("a", "margin 20px", "") + paragraphs(5, 1) +
			pageFloatDiv("b", "margin 20px", "-ivy-float-overlap: avoid; margin-top: 10px") + paragraphs(6, 1),
		"Fa@50,70 Fb@50,130 P1@50,50 P2@150,70 P3@150,90 P4@150,110 P5@150,130 P6@150,150",
		2,
	}, {
		// The float that avoids the others moves below each float that it
		// covers, in turn.
		"avoid two",
		paragraphs(1, 1) + pageFloatDiv("a", "margin 0", "") + pageFloatDiv("b", "margin 70px", "") +
			pageFloatDiv("c", "margin 20px", "-ivy-float-overlap: avoid") + paragraphs(2, 1),
		"Fa@50,50 P1@150,50 Fb@50,120 Fc@50,180 P2@150,70",
		2,
	}, {
		// The float that avoids the others is above its anchor, and the
		// second layout places it before the flow. It keeps the place of
		// the first layout, below the float that the flow places later.
		"avoid before the flow",
		pageFloatDiv("a", "margin 0", "") + paragraphs(1, 4) + pageFloatDiv("b", "margin 0", "-ivy-float-overlap: avoid") +
			paragraphs(5, 4),
		"Fb@50,110 Fa@50,50 P1@150,50 P2@150,70 P3@150,90 P4@150,110 P5@150,130 P6@150,150 P7@50,170 P8@50,190",
		2,
	}, {
		// A float avoids only the floats before it. The float after it,
		// which the second layout places before the flow, does not move
		// it.
		"avoid only the floats before",
		pageFloatDiv("a", "margin 0", "-ivy-float-overlap: avoid") + paragraphs(1, 4) + pageFloatDiv("b", "margin 0", "") +
			paragraphs(5, 1),
		"Fb@50,50 Fa@50,50 P1@150,50 P2@150,70 P3@150,90 P4@50,110 P5@50,130",
		2,
	}, {
		// A float at the side of the other float does not cover it, and
		// does not move.
		"avoid beside",
		paragraphs(1, 1) + pageFloatDiv("a", "margin 20px", "") +
			pageFloatDiv("b", "margin 20px", "-ivy-float-overlap: avoid; float: right") + paragraphs(2, 1),
		"P1@50,50 Fa@50,70 Fb@150,70 P2@50,130",
		1,
	}, {
		// An ordinary float after a page float that is lower on the page
		// does not move down to it.
		"ordinary float",
		paragraphs(1, 1) + pageFloatDiv("a", "margin bottom", "") +
			`<div class=f id=o style="width: 50px; height: 20px"></div>` + paragraphs(2, 1),
		"P1@50,50 Fa@50,190 Fo@50,70 P2@100,70",
		1,
	}, {
		// The float pushes its anchor to the next page. The float stays on
		// its page, and the anchor goes on. The next page does not place
		// the float again.
		"anchor on the next page",
		paragraphs(1, 9) + pageFloatDiv("a", "margin 0", "width: 200px") + paragraphs(10, 1),
		"Fa@50,50 P1@50,110 P2@50,130 P3@50,150 P4@50,170 P5@50,190 P6@50,210 P7@50,230 | P8@50,50 P9@50,70 P10@50,90",
		3,
	}, {
		// A float in a line is placed after the line, so it is above the
		// flow when it covers a line before.
		"in a line",
		paragraphs(1, 5) + `<p>P6 <span class=f id=a style="-ivy-float-position: margin 20px"></span></p>` + paragraphs(7, 1),
		"Fa@50,70 P1@50,50 P2@150,70 P3@150,90 P4@150,110 P5@50,130 P6@50,150 P7@50,170",
		2,
	}, {
		// A table floats as its wrapper, which takes the property.
		"table",
		paragraphs(1, 3) + `<table class=f id=a style="-ivy-float-position: margin 0; height: 60px"><tr><td></td></tr></table>` +
			paragraphs(4, 1),
		"Fa@50,50 P1@150,50 P2@150,70 P3@150,90 P4@50,110",
		2,
	}, {
		// In a table cell, the property does nothing.
		"table cell",
		paragraphs(1, 1) + `<table style="width: 200px; border-spacing: 0"><tr><td style="padding: 0">` +
			pageFloatDiv("a", "margin 100px", "") + `P2</td></tr></table>`,
		"P1@50,50 Fa@50,70 P2@150,70",
		1,
	}, {
		// In a table cell, a float from its line goes up, but not above
		// the top of the cell. The cell is laid out again with the float
		// placed before its flow, so P2 wraps around it.
		"table cell line",
		paragraphs(1, 1) + `<table style="width: 200px; border-spacing: 0"><tr><td style="padding: 0">` +
			paragraphs(2, 2) + `<p>P4<span class=f id=a style="-ivy-float-position: line -100px; width: 50px; height: 20px"></span></p></td></tr></table>`,
		"P1@50,50 P2@100,70 P3@50,90 P4@50,110 Fa@50,70",
		2,
	}, {
		// On the page, a float from a block at the top of the page area
		// goes up above it, as Word puts a picture above the top margin
		// (libreoffice/docx/tdf97090.docx), but not above the page. The
		// float of the second block stays in the page area.
		"block above the margin",
		`<p><span class=f id=a style="-ivy-float-position: block -100px"></span>P1</p>` +
			`<p><span class=f id=b style="-ivy-float-position: block -100px; width: 50px"></span>P2</p>` + paragraphs(3, 3),
		"Fa@50,0 Fb@50,50 P1@150,50 P2@100,70 P3@100,90 P4@50,110 P5@50,130",
		2,
	}, {
		// A float from a block that starts lower does not go above the
		// top of the page area, as in
		// libreoffice/docx/tdf153613-anchored-after-pg-break.docx.
		"block below the top",
		paragraphs(1, 1) + `<p><span class=f id=a style="-ivy-float-position: block -100px"></span>P2</p>` + paragraphs(3, 3),
		"Fa@50,50 P1@150,50 P2@150,70 P3@150,90 P4@50,110 P5@50,130",
		2,
	}, {
		// In a table cell, a float from its block below the flow covers no
		// line.
		"table cell block",
		paragraphs(1, 1) + `<table style="width: 200px; border-spacing: 0"><tr><td style="padding: 0">` +
			pageFloatDiv("a", "block 40px", "") + `P2</td></tr></table>`,
		"P1@50,50 Fa@50,110 P2@50,70",
		1,
	}, {
		// In a column, the float is at its position in its column. The
		// columns balance, so P2 is at the top of the second column.
		"column",
		`<div style="columns: 2; column-gap: 0">` + paragraphs(1, 1) + pageFloatDiv("a", "margin 100px", "width: 50px") +
			paragraphs(2, 1) + `</div>`,
		"P1@50,50 Fa@50,150 P2@150,50",
		1,
	}, {
		// In a column, a float above the flow covers lines of its column.
		// The page is made again, and the column places the float before
		// its flow, so the lines before the anchor go below it.
		"column above",
		`<div style="columns: 2; column-gap: 0; column-fill: auto">` + paragraphs(1, 3) +
			`<p>P4<span class=f id=a style="-ivy-float-position: margin 20px; width: 100px; height: 40px"></span></p>` +
			paragraphs(5, 14) + `</div>`,
		"P1@50,50 P2@50,110 P3@50,130 P4@50,150 P5@50,170 P6@50,190 P7@50,210 P8@50,230 Fa@50,70 " +
			"P9@150,50 P10@150,70 P11@150,90 P12@150,110 P13@150,130 P14@150,150 P15@150,170 P16@150,190 P17@150,210 P18@150,230",
		2,
	}, {
		// The float of the second column covers a line of that column.
		// The layout of that column places it before its flow, and the
		// first column is not changed.
		"second column above",
		`<div style="columns: 2; column-gap: 0; column-fill: auto">` + paragraphs(1, 12) +
			`<p>P13<span class=f id=a style="-ivy-float-position: margin 20px; width: 100px; height: 40px"></span></p>` +
			paragraphs(14, 3) + `</div>`,
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 " +
			"P11@150,50 P12@150,110 P13@150,130 P14@150,150 P15@150,170 P16@150,190 Fa@150,70",
		2,
	}, {
		// In a float, the property does nothing.
		"float",
		paragraphs(1, 1) + `<div style="float: left; width: 150px">` + pageFloatDiv("a", "margin 100px", "") + `P2</div>`,
		"P1@50,50 Fa@50,70 P2@150,70",
		1,
	}} {
		t.Run(tt.name, func(t *testing.T) {
			pages, layouts := renderPageFloats(t, pageFloatStyle+tt.body)
			if got := describePages(pages); got != tt.want {
				t.Errorf("pages =\n%s\nwant\n%s", got, tt.want)
			}
			if layouts != tt.layouts {
				t.Errorf("%d layouts, want %d", layouts, tt.layouts)
			}
		})
	}
}

// dumpTexts returns the text boxes of each page, with their places, in the
// order of their places.
func dumpTexts(pages []*Box) string {
	out := make([]string, 0, len(pages))
	for _, page := range pages {
		var items []string
		page.descendants(true, func(d *Box) bool {
			if d.Kind == KindText && strings.TrimSpace(d.Text) != "" {
				items = append(items, fmt.Sprintf("%08.2f %08.2f %s", d.PositionY, d.PositionX, d.Text))
			}
			return true
		})
		slices.Sort(items)
		out = append(out, strings.Join(items, "\n"))
	}
	return strings.Join(out, "\n|\n")
}

func TestPageFloatState(t *testing.T) {
	// The second page has a footnote, a running element with a named
	// string, the page counter, line numbers, a float that the first page
	// cut, an empty line that passes the bottom of the page by its descent,
	// and a space before at the top of the page. The page float of the
	// anchor in P14 is above the flow, so the page is made again. The page
	// float of the anchor in P9, the first line of the page, is at the
	// bottom of the line, so the page has one layout. The pages must be the
	// same.
	style := pageFloatStyle + `
      <style>
        body { -ivy-page-overflow: descent; -ivy-page-top-space: discard; -ivy-line-numbers: 10px 1 1 continuous }
        p { margin-top: 5px }
        .n { float: footnote; font-size: 10px; line-height: 10px }
        h2 { position: running(head); string-set: title content(); font: inherit; margin: 0 }
        .big { float: right; width: 40px }
        @page { @top-center { content: element(head) } @bottom-center { content: counter(page) " " string(title) } }
      </style>`
	anchor := `<span class=f id=a style="-ivy-float-position: margin 25px"></span>`
	body := func(at int) string {
		var b strings.Builder
		b.WriteString(`<div class=big>` + strings.Repeat("x<br>", 14) + `</div>`)
		for i := 1; i <= 18; i++ {
			switch i {
			case 12:
				b.WriteString(`<h2>Head</h2><p>P12 <span class=n>Note</span></p>`)
				continue
			case 16:
				b.WriteString(`<p> </p>`)
			}
			fmt.Fprintf(&b, "<p>P%d", i)
			if i == at {
				b.WriteString(" " + anchor)
			}
			b.WriteString("</p>")
		}
		return b.String()
	}
	early, earlyLayouts := renderPageFloats(t, style+body(9))
	late, lateLayouts := renderPageFloats(t, style+body(14))
	want, got := dumpTexts(early), dumpTexts(late)
	if got != want {
		t.Errorf("pages with the anchor in P14 =\n%s\nwant\n%s", got, want)
	}
	if strings.Count(got, "Note") != 1 || strings.Count(got, "Head") != 2 || strings.Count(got, " x\n") != 14 {
		t.Errorf("pages do not have one footnote, the running element on pages 2 and 3, and the 14 lines of the cut float:\n%s", got)
	}
	if lateLayouts != earlyLayouts+1 {
		t.Errorf("%d layouts with the anchor in P14, want %d", lateLayouts, earlyLayouts+1)
	}
	if want := "Fa@50,75 P9@50,55 P10@150,80"; !strings.Contains(describePages(late), want) {
		t.Errorf("pages =\n%s\nwant %s", describePages(late), want)
	}
}

func TestPageFloatGalley(t *testing.T) {
	// The pages with page floats above and below their anchors are the same
	// with the galley and without it. The parts of the galley place the
	// page floats as ordinary floats, and the pages take the lines below
	// the floats from the galley.
	style := `.f { float: left; width: 80px; height: 50px } .r { float: right; width: 60px; height: 90px }`
	positions := []string{"margin 20px", "page 10px", "margin bottom", "margin center", "page bottom"}
	body := galleyParagraphs(60, func(i int) string {
		switch {
		case i%7 == 3:
			return `<span class="f" style="-ivy-float-position: ` + positions[i%len(positions)] + `"></span>`
		case i%11 == 5:
			return `</p><div class="r" style="-ivy-float-position: ` + positions[(i+2)%len(positions)] + `"></div><p>`
		}
		return ""
	})
	checkGalley(t, galleyDocument(style, body), true)
}

// floatRows returns a table of the class f and the style style, with n
// rows of one line, R1 to Rn.
func floatRows(style string, n int) string {
	var b strings.Builder
	b.WriteString(`<table class=f style="height: auto; ` + style + `">`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "<tr><td style='padding: 0'>R%d</td></tr>", i)
	}
	b.WriteString("</table>")
	return b.String()
}

// rowPages returns the first and the last rows of a table of floatRows on
// each page, such as "R1-R5 R6-R15", and "-" for a page without a row.
func rowPages(pages []*Box) string {
	out := make([]string, 0, len(pages))
	for _, page := range pages {
		var rows []string
		page.Descendants(func(d *Box) bool {
			if d.Kind == KindText && strings.HasPrefix(d.Text, "R") {
				rows = append(rows, d.Text)
			}
			return true
		})
		switch len(rows) {
		case 0:
			out = append(out, "-")
		case 1:
			out = append(out, rows[0])
		default:
			out = append(out, rows[0]+"-"+rows[len(rows)-1])
		}
	}
	return strings.Join(out, " ")
}

func TestFloatBrokenAfterFlow(t *testing.T) {
	// A float that the page breaks goes on to the next pages, also when the
	// flow ends on the first page. Upstream ends the pages with the flow,
	// and loses the rows of the float after the first page.
	pages, _ := renderPageFloats(t, pageFloatStyle+floatRows("", 25)+paragraphs(1, 3))
	if got, want := rowPages(pages), "R1-R10 R11-R20 R21-R25"; got != want {
		t.Errorf("rows on the pages = %s, want %s", got, want)
	}
	if got := describePages(pages); got != "F@50,50 P1@150,50 P2@150,70 P3@150,90 | F@50,50 | F@50,50" {
		t.Errorf("pages = %s, want the paragraphs on page 1 beside the float", got)
	}
}

func TestPageFloatBreaks(t *testing.T) {
	// A table that floats at a position and passes the bottom of the page
	// area breaks there, as Word breaks a floating table. Its rest goes on
	// at the top of the next pages. The page area holds 10 rows.
	for _, tt := range []struct {
		name, body, rows, want string
	}{{
		// The table is below the paragraphs, and its first 5 rows fit
		// on page 1. Its anchor starts the page, so the flow does not
		// stop before it.
		"below the flow",
		floatRows("-ivy-float-position: margin 100px", 25) + paragraphs(1, 3),
		"R1-R5 R6-R15 R16-R25",
		"P1@50,50 P2@50,70 P3@50,90 |",
	}, {
		// The table is above its anchor, so the page is made again, and
		// the paragraphs before the anchor wrap around it. The flow stops
		// before the anchor, and goes on beside the last part of the
		// table, as Word puts the paragraph of a floating table on the
		// page of its last part.
		"above the anchor",
		paragraphs(1, 2) + floatRows("-ivy-float-position: margin 0", 15) + paragraphs(3, 12),
		"R1-R10 R11-R15 -",
		"F@50,50 P1@150,50 P2@150,70 | F@50,50 P3@150,50 P4@150,70",
	}, {
		// A page that breaks the rest of the table again holds no flow.
		"three parts",
		paragraphs(1, 2) + floatRows("-ivy-float-position: margin 0", 25) + paragraphs(3, 2),
		"R1-R10 R11-R20 R21-R25",
		"F@50,50 P1@150,50 P2@150,70 | F@50,50 | F@50,50 P3@150,50 P4@150,70",
	}, {
		// The rest of the table stays on pages of the name of its first
		// page. The flow that goes on to a page of another name waits
		// for the page after the last part.
		"named pages",
		`<div style="page: a">` + paragraphs(1, 2) + floatRows("-ivy-float-position: margin 0", 15) + `</div><div style="page: b">` + paragraphs(3, 2) + `</div>`,
		"R1-R10 R11-R15 -",
		"F@50,50 P1@150,50 P2@150,70 | F@50,50 | P3@50,50 P4@50,70",
	}, {
		// A table at a position from the block of its anchor breaks too,
		// and its block goes on to the page of its last part.
		"from the block",
		paragraphs(1, 3) + "<p>P4" + floatRows("-ivy-float-position: block 20px", 12) + "</p>" + paragraphs(5, 2),
		"R1-R6 R7-R12",
		"F@50,130 P1@50,50 P2@50,70 P3@50,90 | F@50,50 P4@150,50 P5@150,70",
	}, {
		// A table at a position from the margin that is not taller than
		// the page area moves up until it fits, as Word moves the table of
		// float-t-nofit.docx, and does not break.
		"fits in its area",
		paragraphs(1, 2) + floatRows("-ivy-float-position: margin 150px", 5) + paragraphs(3, 1),
		"R1-R5",
		"P1@50,50 P2@50,70 F@50,150 P3@50,90",
	}, {
		// A table whose first row does not fit on the page moves up until
		// it fits, and does not break.
		"first row does not fit",
		paragraphs(1, 9) + "<p>P10" + floatRows("-ivy-float-position: block 10px", 3) + "</p>",
		"R1-R3",
		"F@50,190 P1@50,50",
	}, {
		// A float that is not a table cannot break, and moves up until
		// it fits.
		"not a table",
		pageFloatDiv("a", "margin 100px", "height: 160px") + paragraphs(1, 3),
		"-",
		"Fa@50,90 P1@50,50 P2@50,70 P3@150,90",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			pages, _ := renderPageFloats(t, pageFloatStyle+`<style>@page a { size: 300px } @page b { size: 300px 400px }</style>`+tt.body)
			if got := rowPages(pages); got != tt.rows {
				t.Errorf("rows on the pages = %s, want %s", got, tt.rows)
			}
			if got := describePages(pages); !strings.Contains(got, tt.want) {
				t.Errorf("pages = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPageFloatStaysBeforeBreak(t *testing.T) {
	// P6 keeps with P7, which does not fit on page 1, so the page breaks
	// before P6. The table that floats between P5 and P6 stays on page 1,
	// as Word keeps a floating table on its page when its paragraph goes
	// on to the next page. Upstream breaks before the float.
	pages, _ := renderPageFloats(t, pageFloatStyle+paragraphs(1, 5)+floatRows("width: 200px; -ivy-float-position: line 0", 3)+
		"<p style='break-after: avoid'>P6</p><p style='break-inside: avoid'>P7<br>x<br>x</p>")
	if got, want := describePages(pages), "P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 F@50,150 | P6@50,50 P7@50,70"; got != want {
		t.Errorf("pages = %s, want %s", got, want)
	}
}

func TestFloatFollowValidation(t *testing.T) {
	for _, tt := range []struct {
		value, want string
	}{
		{"none", "none"},
		{"anchor", "anchor"},
		// The values that are not valid keep the initial value.
		{"page", "none"},
		{"anchor anchor", "none"},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-follow: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("float_follow")
			}
			return got == nil
		})
		if !Equal(got, String(tt.want)) {
			t.Errorf("-ivy-float-follow: %s = %v, want %s", tt.value, got, tt.want)
		}
	}
}

func TestPageFloatFollow(t *testing.T) {
	// The float of P10 is as wide as the page area, at 20px from its top,
	// so it covers P2 to P4. With the float before the flow, P8 to P10 go
	// to page 2.
	body := func(follow string) string {
		return pageFloatStyle + paragraphs(1, 9) + `<p><span class=f id=a style="-ivy-float-position: margin 20px; width: 200px; -ivy-float-follow: ` +
			follow + `"></span>P10</p>` + paragraphs(11, 2)
	}
	for _, tt := range []struct {
		follow, want string
		layouts      int
	}{{
		// The float stays on page 1, and P10 goes to page 2 (D60).
		"none",
		"Fa@50,70 P1@50,50 P2@50,130 P3@50,150 P4@50,170 P5@50,190 P6@50,210 P7@50,230 | " +
			"P8@50,50 P9@50,70 P10@50,90 P11@50,110 P12@50,130",
		3,
	}, {
		// The float goes to page 2 with P10, as LibreOffice moves a
		// frame with its paragraph (D88). Page 1 has a third layout, which
		// stops before P10.
		"anchor",
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 | " +
			"Fa@50,70 P10@50,50 P11@50,130 P12@50,150",
		4,
	}} {
		t.Run(tt.follow, func(t *testing.T) {
			pages, layouts := renderPageFloats(t, body(tt.follow))
			if got := describePages(pages); got != tt.want {
				t.Errorf("pages =\n%s\nwant\n%s", got, tt.want)
			}
			if layouts != tt.layouts {
				t.Errorf("%d layouts, want %d", layouts, tt.layouts)
			}
		})
	}
}

func TestFloatScopeValidation(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  Value
	}{
		{"auto", String("auto")},
		{"page", String("page")},
		{"column", String("auto")},
		{"page page", String("auto")},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-scope: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("float_scope")
			}
			return true
		})
		if got != tt.want {
			t.Errorf("-ivy-float-scope: %s = %v, want %s", tt.value, got, tt.want)
		}
	}
}

func TestPageFloatScope(t *testing.T) {
	// The float of P13 in the second column is at 30px from the left of
	// its containing block and 100px wide, from 70px to 110px.
	body := func(scope string) string {
		return pageFloatStyle + `<div style="columns: 2; column-gap: 0; column-fill: auto">` + paragraphs(1, 12) +
			`<p>P13<span class=f id=a style="-ivy-float-position: margin 20px; -ivy-float-scope: ` + scope +
			`; -ivy-wrap-flow: both; margin-left: 30px; width: 100px; height: 40px"></span></p>` +
			paragraphs(14, 3) + `</div>`
	}
	for _, tt := range []struct {
		scope, want string
		layouts     int
	}{{
		// The float is in the second column, at 30px from its left, and
		// only the lines of that column avoid it (D60).
		"auto",
		"P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@50,170 P8@50,190 P9@50,210 P10@50,230 " +
			"P11@150,50 P12@150,110 P13@150,130 P14@150,150 P15@150,170 P16@150,190 Fa@180,70",
		2,
	}, {
		// The float belongs to the page, at 30px from the left of the page
		// area. It covers the right of the first column and the left of
		// the second. The page places it before its flow, and the lines of
		// both columns avoid it (D98). The first column has no room beside
		// it.
		"page",
		"Fa@80,70 P1@50,50 P2@50,110 P3@50,130 P4@50,150 P5@50,170 P6@50,190 P7@50,210 P8@50,230 " +
			"P9@150,50 P10@180,70 P11@180,90 P12@150,110 P13@150,130 P14@150,150 P15@150,170 P16@150,190",
		2,
	}} {
		t.Run(tt.scope, func(t *testing.T) {
			pages, layouts := renderPageFloats(t, body(tt.scope))
			if got := describePages(pages); got != tt.want {
				t.Errorf("pages =\n%s\nwant\n%s", got, tt.want)
			}
			if layouts != tt.layouts {
				t.Errorf("%d layouts, want %d", layouts, tt.layouts)
			}
		})
	}
}

// TestPageFloatSkippedInWord checks that a line keeps the text before a
// page float that the flow skips, when the float is inside a word that
// the line does not hold whole. The page places the float before its flow
// (D60).
func TestPageFloatSkippedInWord(t *testing.T) {
	pages, _ := renderPageFloats(t, pageFloatStyle+`<div style="width: 100px">`+paragraphs(1, 1)+
		`<p>P2 a b c d e f g h i j k l mmmm o pp<span class=f id=a style="-ivy-float-position: margin 20px; -ivy-wrap-flow: both; `+
		`margin-left: 80px; width: 100px; height: 100px"></span>qq r</p></div>`)
	got := dumpTexts(pages)
	for _, want := range []string{"00230.00 00050.00 pp", "00230.00 00090.00 qq"} {
		if !strings.Contains(got, want) {
			t.Errorf("texts =\n%s\nwant %q", got, want)
		}
	}
}

func TestFloatBreakValidation(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  Value
	}{
		{"area", String("area")},
		{"anchor", String("anchor")},
		{"anchor-overflow", String("anchor-overflow")},
		{"page", String("area")},
		{"anchor anchor", String("area")},
	} {
		page := renderPages(t, `<style>@page { size: 100px } div { -ivy-float-break: `+tt.value+` }</style><div></div>`)[0]
		var got Value
		page.Descendants(func(d *Box) bool {
			if d.ElementTag == "div" {
				got = d.Style.Get("float_break")
			}
			return true
		})
		if got != tt.want {
			t.Errorf("-ivy-float-break: %s = %v, want %s", tt.value, got, tt.want)
		}
	}
}

// wrapParagraphs returns n paragraphs of the texts "Pi a a", which take
// one line of the page area, and two lines beside a float.
func wrapParagraphs(from, n int) string {
	var b strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&b, "<p>P%d a a</p>", i)
	}
	return b.String()
}

func TestPageFloatBreaksAtAnchor(t *testing.T) {
	// A table of -ivy-float-break: anchor keeps on its page the rows that
	// fit between its anchor in the flow and the bottom of the page area,
	// as Word breaks a floating table (D102). The page area holds 10 rows.
	const anchor = "-ivy-float-break: anchor; -ivy-float-position: "
	for _, tt := range []struct {
		name, body, rows, want string
	}{{
		// The table fits below its anchor, so it moves up until it fits
		// in its area, as Word moves the table of float-t-nofit.docx.
		"fits below the anchor",
		paragraphs(1, 2) + floatRows(anchor+"margin 150px", 5) + paragraphs(3, 1),
		"R1-R5",
		"P1@50,50 P2@50,70 F@50,150 P3@50,90",
	}, {
		// The anchor leaves room for 3 rows, so the table keeps 3 rows at
		// its position, and does not move up, as Word breaks the table of
		// floattable-compat14.docx. The flow stops before the anchor.
		"breaks at its position",
		paragraphs(1, 7) + floatRows(anchor+"margin 120px", 6) + paragraphs(8, 1),
		"R1-R3 R4-R6",
		"F@50,170 P1@50,50 P2@50,70 P3@50,90 P4@50,110 P5@50,130 P6@50,150 P7@150,170 | F@50,50 P8@150,50",
	}, {
		// The table fits below its anchor in the first layout. The text
		// before the anchor then wraps around it, and only 3 rows fit
		// below the anchor, so the table keeps 3 rows, as Word breaks the
		// table of float-t-late.docx. The text wraps around the part as
		// if the whole table were there.
		"breaks when the text wraps",
		wrapParagraphs(1, 4) + floatRows(anchor+"margin 0", 6) + wrapParagraphs(5, 1),
		"R1-R3 R4-R6",
		"F@50,50 P1 a@150,50 P2 a@150,90 P3 a@150,130 P4 a a@50,170 | F@50,50 P5 a@150,50",
	}, {
		// The table breaks in the first layout. Its anchor leaves the
		// page when the text wraps around it, so the table goes to the
		// place of its anchor, as Word places the table of
		// float-t-loop2.docx.
		"goes to its anchor",
		wrapParagraphs(1, 6) + floatRows(anchor+"margin 0", 10) + wrapParagraphs(7, 1),
		"R1-R4 R5-R10",
		"F@50,170 P1 a a@50,50 P2 a a@50,70 P3 a a@50,90 P4 a a@50,110 P5 a a@50,130 P6 a a@50,150 | F@50,50 P7 a@150,50",
	}, {
		// The default breaks the same table at the bottom of the page
		// area, and moves it up to fit.
		"area",
		paragraphs(1, 7) + floatRows("-ivy-float-position: margin 120px", 6) + paragraphs(8, 1),
		"R1-R6",
		"F@50,130",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			pages, _ := renderPageFloats(t, pageFloatStyle+tt.body)
			if got := rowPages(pages); got != tt.rows {
				t.Errorf("rows on the pages = %s, want %s", got, tt.rows)
			}
			if got := describePages(pages); !strings.Contains(got, tt.want) {
				t.Errorf("pages = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPageFloatBreaksWholeRow(t *testing.T) {
	// A table of -ivy-float-break: anchor-overflow keeps whole the row
	// that passes the bottom of its room, as Word keeps the first row of
	// floattable-compat14.docx. The anchor leaves room for 3 rows, 60px,
	// and the third row of two lines passes it by 20px, in the bottom
	// margin of 50px. A third row of five lines passes the bottom edge of
	// the page, so it splits, as in floattable-table-row-keep.docx.
	rows := `<table class=f style="height: auto; -ivy-float-position: margin 120px; -ivy-float-break: %s">` +
		`<tr><td style='padding: 0'>R1</td></tr><tr><td style='padding: 0'>R2</td></tr>` +
		`<tr><td style='padding: 0'>%s</td></tr><tr><td style='padding: 0'>R4</td></tr>` +
		`<tr><td style='padding: 0'>R5</td></tr><tr><td style='padding: 0'>R6</td></tr></table>`
	for _, tt := range []struct {
		value, row, rows string
	}{
		{"anchor-overflow", "R3<br>R3b", "R1-R3b R4-R6"},
		{"anchor", "R3<br>R3b", "R1-R3 R3b-R6"},
		{"anchor-overflow", "R3<br>R3b<br>R3c<br>R3d<br>R3e", "R1-R3 R3b-R6"},
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages, _ := renderPageFloats(t, pageFloatStyle+paragraphs(1, 7)+fmt.Sprintf(rows, tt.value, tt.row)+paragraphs(8, 1))
			if got := rowPages(pages); got != tt.rows {
				t.Errorf("rows on the pages = %s, want %s", got, tt.rows)
			}
		})
	}
}
