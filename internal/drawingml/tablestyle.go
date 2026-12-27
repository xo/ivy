package drawingml

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/xo/okage/roxmltree"
)

// builtinTableStylesXML holds the 74 built-in table styles of PowerPoint,
// the a:tblStyleLst of ppt/tableStyles.xml. PowerPoint LTSC 2024 on the
// Windows VM of the review wrote it on 2026-12-27, for a deck with one
// table in each built-in style, which Table.ApplyStyle gave by its ID. The
// colors are colors of the theme, so each style takes the colors of the
// theme of the file.
//
//go:embed tablestyles.xml
var builtinTableStylesXML string

// builtinTableStyles holds the built-in table styles by their ID, which
// the package reads once.
var builtinTableStyles = sync.OnceValue(func() map[string]roxmltree.Node {
	doc, err := roxmltree.Parse(builtinTableStylesXML)
	if err != nil {
		return nil
	}
	styles := make(map[string]roxmltree.Node)
	for e := range doc.RootElement().Children() {
		if e.IsElement() && e.TagName().Name() == "tblStyle" {
			if id := attr(e, "styleId", ""); id != "" {
				styles[strings.ToUpper(id)] = e
			}
		}
	}
	return styles
})

// BuiltinTableStyle returns the a:tblStyle of the built-in table style of
// PowerPoint with the ID, such as "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
// for "Medium Style 2 - Accent 1". PowerPoint draws a table that names a
// built-in style that the file does not define with that style, as it
// draws the table of libreoffice/pptx/tdf135843-inside-h.pptx in
// "Medium Style 1".
func BuiltinTableStyle(id string) (roxmltree.Node, bool) {
	n, ok := builtinTableStyles()[strings.ToUpper(strings.TrimSpace(id))]
	return n, ok
}
