package xlsx

import (
	"bytes"
	"cmp"
	stdflag "flag"
	"fmt"
	"go/format"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/xo/okage/roxmltree"
)

// update makes TestTableStyleTable write tablestyle_table.go.
var update = stdflag.Bool("update", false, "write tablestyle_table.go from testdata/ecma")

// The files of the generator.
const (
	presetStylesFile = "testdata/ecma/presetTableStyles.xml"
	noticeFile       = "testdata/ecma/NOTICE"
	styleTableFile   = "tablestyle_table.go"
)

// TestTableStyleTable generates tablestyle_table.go from
// presetTableStyles.xml. With the flag -update, it writes the file. Without
// it, it fails if the file is not what it generates.
func TestTableStyleTable(t *testing.T) {
	list, err := readPresetStyles()
	if err != nil {
		t.Fatal(err)
	}
	src, err := genStyleTable(list)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(styleTableFile, src, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	have, err := os.ReadFile(styleTableFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, src) {
		t.Fatalf("%s is not what the generator writes. Run go generate ./xlsx", styleTableFile)
	}
}

// readPresetStyles reads the table styles and the pivot table styles of
// presetTableStyles.xml, sorted by name. It fails on an element or an
// attribute that the table cannot hold, so that the table holds the whole
// file.
func readPresetStyles() ([]presetTableStyle, error) {
	data, err := os.ReadFile(presetStylesFile)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", presetStylesFile, err)
	}
	doc, err := roxmltree.Parse(string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", presetStylesFile, err)
	}
	var list []presetTableStyle
	for n := range doc.RootElement().Children() {
		if !n.IsElement() {
			continue
		}
		p, err := readPresetStyle(n)
		if err != nil {
			return nil, fmt.Errorf("preset %s: %w", local(n), err)
		}
		list = append(list, p)
	}
	slices.SortFunc(list, func(a, b presetTableStyle) int { return cmp.Compare(a.name, b.name) })
	for i := 1; i < len(list); i++ {
		if list[i].name == list[i-1].name {
			return nil, fmt.Errorf("preset %s: two definitions", list[i].name)
		}
	}
	return list, nil
}

// readPresetStyle reads a table style of presetTableStyles.xml: the
// element of its name, which holds dxfs and tableStyles. The file counts
// the dxfId of a table style from one, and the dxfId of a pivot table
// style, whose attribute table is 0, from zero.
func readPresetStyle(n roxmltree.Node) (presetTableStyle, error) {
	p := presetTableStyle{name: local(n)}
	var dxfs []roxmltree.Node
	if d, ok := child(n, "dxfs"); ok {
		for x := range children(d, "dxf") {
			dxfs = append(dxfs, x)
		}
	}
	ts, ok := child(n, "tableStyles")
	if !ok {
		return p, fmt.Errorf("no tableStyles")
	}
	st, ok := child(ts, "tableStyle")
	// the name of the style is the name of its element, as the names of
	// TableStyleLight14 and TableStyleDark9 in tableStyle have more text
	if !ok || !strings.HasPrefix(attr(st, "name"), p.name) {
		return p, fmt.Errorf("no tableStyle of the name")
	}
	base := 1
	if !flag(st, "table", true) {
		base = 0
	}
	for e := range children(st, "tableStyleElement") {
		a, ok := areaOf(attr(e, "type"))
		if !ok {
			return p, fmt.Errorf("area %q", attr(e, "type"))
		}
		if attr(e, "size") != "" {
			return p, fmt.Errorf("area %s has a size", attr(e, "type"))
		}
		i := integer(e, "dxfId", -1) - base
		if i < 0 || i >= len(dxfs) {
			return p, fmt.Errorf("area %s has the dxfId %s", attr(e, "type"), attr(e, "dxfId"))
		}
		f, err := readPresetFormat(dxfs[i])
		if err != nil {
			return p, fmt.Errorf("area %s: %w", attr(e, "type"), err)
		}
		f.area = a
		p.formats = append(p.formats, f)
	}
	slices.SortFunc(p.formats, func(a, b presetFormat) int { return cmp.Compare(a.area, b.area) })
	return p, nil
}

// presetSides are the sides of a border of a dxf, in the order of
// presetFormat.borders.
var presetSides = []string{"top", "right", "bottom", "left", "vertical", "horizontal"}

// readPresetFormat reads a dxf element of presetTableStyles.xml.
func readPresetFormat(n roxmltree.Node) (presetFormat, error) {
	var f presetFormat
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		switch local(c) {
		case "font":
			for e := range c.Children() {
				if !e.IsElement() {
					continue
				}
				var err error
				switch {
				case local(e) == "b" && attr(e, "val") == "":
					f.bold = true
				case local(e) == "color":
					f.color, err = readPresetColor(e)
				default:
					err = fmt.Errorf("font element %s", local(e))
				}
				if err != nil {
					return f, err
				}
			}
		case "fill":
			p, ok := child(c, "patternFill")
			if !ok || attr(p, "patternType") != "solid" {
				return f, fmt.Errorf("fill that is not solid")
			}
			fg, ok := child(p, "fgColor")
			if !ok {
				return f, fmt.Errorf("fill without fgColor")
			}
			var err error
			if f.fill, err = readPresetColor(fg); err != nil {
				return f, err
			}
			// a dxf fills with bgColor, which the file makes the same
			if bg, ok := child(p, "bgColor"); ok {
				if b, err := readPresetColor(bg); err != nil || b != f.fill {
					return f, fmt.Errorf("fill with two colors")
				}
			}
		case "border":
			for e := range c.Children() {
				if !e.IsElement() {
					continue
				}
				k := slices.Index(presetSides, local(e))
				if k < 0 {
					return f, fmt.Errorf("border element %s", local(e))
				}
				// a side without a style removes the border of an area
				// that Excel applies before
				style := cmp.Or(attr(e, "style"), "none")
				if _, ok := borderStyles[style]; !ok && style != "none" {
					return f, fmt.Errorf("border style %q", style)
				}
				f.borders[k].style = style
				if cc, ok := child(e, "color"); ok {
					var err error
					if f.borders[k].color, err = readPresetColor(cc); err != nil {
						return f, err
					}
				}
			}
		default:
			return f, fmt.Errorf("dxf element %s", local(c))
		}
	}
	return f, nil
}

// readPresetColor reads a color of presetTableStyles.xml: a color of the
// theme with a tint.
func readPresetColor(n roxmltree.Node) (presetColor, error) {
	for a := range n.Attributes() {
		if a.Name() != "theme" && a.Name() != "tint" {
			return presetColor{}, fmt.Errorf("color attribute %s", a.Name())
		}
	}
	i := integer(n, "theme", -1)
	if i < 0 || i >= len(themeNames) {
		return presetColor{}, fmt.Errorf("color theme %q", attr(n, "theme"))
	}
	tint, err := strconv.ParseFloat(attr(n, "tint"), 64)
	if attr(n, "tint") == "" {
		tint, err = 0, nil
	}
	if err != nil {
		return presetColor{}, fmt.Errorf("color tint %q", attr(n, "tint"))
	}
	return presetColor{theme: uint8(i + 1), tint: tint}, nil
}

// The Go names of the areas.
var areaGoNames = [numAreas]string{
	areaWhole: "areaWhole", areaColumnStripe1: "areaColumnStripe1",
	areaColumnStripe2: "areaColumnStripe2", areaRowStripe1: "areaRowStripe1",
	areaRowStripe2: "areaRowStripe2", areaLastColumn: "areaLastColumn",
	areaFirstColumn: "areaFirstColumn", areaHeaderRow: "areaHeaderRow",
	areaTotalRow: "areaTotalRow", areaFirstHeaderCell: "areaFirstHeaderCell",
	areaLastHeaderCell: "areaLastHeaderCell", areaFirstTotalCell: "areaFirstTotalCell",
	areaLastTotalCell: "areaLastTotalCell", areaFirstSubtotalColumn: "areaFirstSubtotalColumn",
	areaSecondSubtotalColumn: "areaSecondSubtotalColumn", areaThirdSubtotalColumn: "areaThirdSubtotalColumn",
	areaFirstSubtotalRow: "areaFirstSubtotalRow", areaSecondSubtotalRow: "areaSecondSubtotalRow",
	areaThirdSubtotalRow: "areaThirdSubtotalRow", areaBlankRow: "areaBlankRow",
	areaFirstColumnSubheading: "areaFirstColumnSubheading", areaSecondColumnSubheading: "areaSecondColumnSubheading",
	areaThirdColumnSubheading: "areaThirdColumnSubheading", areaFirstRowSubheading: "areaFirstRowSubheading",
	areaSecondRowSubheading: "areaSecondRowSubheading", areaThirdRowSubheading: "areaThirdRowSubheading",
	areaPageFieldLabels: "areaPageFieldLabels", areaPageFieldValues: "areaPageFieldValues",
}

// genStyleTable returns the source of tablestyle_table.go.
func genStyleTable(list []presetTableStyle) ([]byte, error) {
	notice, err := os.ReadFile(noticeFile)
	if err != nil {
		return nil, fmt.Errorf("reading the notice: %w", err)
	}
	i := bytes.Index(notice, []byte("COPYRIGHT NOTICE"))
	if i < 0 {
		return nil, fmt.Errorf("%s has no copyright notice", noticeFile)
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by TestTableStyleTable from " + presetStylesFile + ". DO NOT EDIT.\n\n")
	b.WriteString("// The table of this file comes from presetTableStyles.xml of ECMA-376 Part\n" +
		"// 1, 5th edition, with its pivot table styles. " + noticeFile + " has the\n" +
		"// source and the hashes of the file.\n")
	b.WriteString("// This is the copyright notice of the file:\n//\n")
	for line := range strings.Lines(string(notice[i:])) {
		line = strings.TrimRight(line, "\n")
		if line == "" {
			b.WriteString("//\n")
			continue
		}
		b.WriteString("// " + line + "\n")
	}
	b.WriteString("\npackage xlsx\n\n")
	b.WriteString("// presetTableStyles holds the built-in table styles and pivot table styles\n// of Excel, sorted by name.\n")
	b.WriteString("var presetTableStyles = [...]presetTableStyle{\n")
	for _, p := range list {
		fmt.Fprintf(&b, "{%q, []presetFormat{\n", p.name)
		for _, f := range p.formats {
			fmt.Fprintf(&b, "{area: %s", areaGoNames[f.area])
			if f.bold {
				b.WriteString(", bold: true")
			}
			if f.color != (presetColor{}) {
				b.WriteString(", color: " + colorLiteral(f.color))
			}
			if f.fill != (presetColor{}) {
				b.WriteString(", fill: " + colorLiteral(f.fill))
			}
			if f.borders != ([6]presetBorder{}) {
				b.WriteString(", borders: [6]presetBorder{")
				for k, s := range f.borders {
					if s == (presetBorder{}) {
						continue
					}
					fmt.Fprintf(&b, "%d: {%q, %s}, ", k, s.style, colorLiteral(s.color))
				}
				b.WriteString("}")
			}
			b.WriteString("},\n")
		}
		b.WriteString("}},\n")
	}
	b.WriteString("}\n")
	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("formatting %s: %w", styleTableFile, err)
	}
	return src, nil
}

// colorLiteral returns the Go literal of c.
func colorLiteral(c presetColor) string {
	return fmt.Sprintf("presetColor{%d, %s}", c.theme, strconv.FormatFloat(c.tint, 'g', -1, 64))
}
