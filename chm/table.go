package chm

import (
	"bytes"
	"strings"
)

// withoutCellSpacing removes the attributes cellpadding and cellspacing from
// each start tag of a table of an HTML document, as calibre does when it
// converts a book. calibre lays out a table with the padding and the spacing
// of the style sheets alone, and of the default style sheet of Chromium when
// the style sheets give none. The tables of 7zip.chm show it: their cells
// have a padding of 1px in calibre, where cellpadding gives 6px. The
// document can be in any encoding that keeps ASCII as it is.
func withoutCellSpacing(doc []byte) []byte {
	var out []byte
	last := 0
	for i := 0; i+6 <= len(doc); i++ {
		if doc[i] != '<' || !bytes.EqualFold(doc[i+1:i+6], []byte("table")) {
			continue
		}
		at := i + 6
		if at < len(doc) && !isTagSpace(doc[at]) && doc[at] != '/' && doc[at] != '>' {
			continue
		}
		for _, span := range spacingAttrs(doc, at) {
			out = append(out, doc[last:span[0]]...)
			last = span[1]
		}
	}
	if out == nil {
		return doc
	}
	return append(out, doc[last:]...)
}

// spacingAttrs returns the spans of the attributes cellpadding and
// cellspacing of the start tag whose attributes begin at i of doc, each with
// the white space before it. It reads the attributes as the tokenizer of
// HTML does, up to the end of the tag.
func spacingAttrs(doc []byte, i int) [][2]int {
	var spans [][2]int
	for i < len(doc) {
		start := i
		for i < len(doc) && (isTagSpace(doc[i]) || doc[i] == '/') {
			i++
		}
		if i >= len(doc) || doc[i] == '>' {
			break
		}
		nameStart := i
		// the first character of a name can be =, as the tokenizer reads it
		i++
		for i < len(doc) && !isTagSpace(doc[i]) && doc[i] != '/' && doc[i] != '>' && doc[i] != '=' {
			i++
		}
		name := strings.ToLower(string(doc[nameStart:i]))
		j := i
		for j < len(doc) && isTagSpace(doc[j]) {
			j++
		}
		if j < len(doc) && doc[j] == '=' {
			j++
			for j < len(doc) && isTagSpace(doc[j]) {
				j++
			}
			switch {
			case j < len(doc) && (doc[j] == '"' || doc[j] == '\''):
				q := doc[j]
				j++
				for j < len(doc) && doc[j] != q {
					j++
				}
				j = min(j+1, len(doc))
			default:
				for j < len(doc) && !isTagSpace(doc[j]) && doc[j] != '>' {
					j++
				}
			}
			i = j
		}
		if name == "cellpadding" || name == "cellspacing" {
			spans = append(spans, [2]int{start, i})
		}
	}
	return spans
}

// isTagSpace reports whether c is white space inside a tag of HTML.
func isTagSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}
