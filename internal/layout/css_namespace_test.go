package layout

import (
	"log/slog"
	"testing"
	"testing/fstest"
)

// TestNamespaceRule checks that a selector with the prefix of an @namespace
// rule matches the attributes of that namespace, as in the style sheets of
// EPUB 3, and that the default namespace of XHTML matches the elements of
// the document.
func TestNamespaceRule(t *testing.T) {
	const doc = `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>T</title><style>
@namespace "http://www.w3.org/1999/xhtml";
@namespace epub "http://www.idpf.org/2007/ops";
p { color: blue }
span[epub|type~='pagebreak'] { color: lime }
span[epub\:type~='pagebreak'] { color: red }
</style></head>
<body><p>a<span epub:type="pagebreak">1</span></p></body>
</html>`
	src := Source{FS: fstest.MapFS{"doc.xhtml": {Data: []byte(doc)}}}
	h, err := LoadHTML(src, "doc.xhtml", HTMLOptions{})
	if err != nil {
		t.Fatal(err)
	}
	log, capture := captureLogs(slog.LevelInfo)
	h.log = log
	styleFor := computedStyles(t, h, ComputedStylesOptions{})
	p := elementsByTag(h.EtreeElement, "p")[0]
	assertRGBA(t, "color of p", styleFor.Get(p, "").Get("color"), 0, 0, 1, 1)
	span := elementsByTag(h.EtreeElement, "span")[0]
	assertRGBA(t, "color of span", styleFor.Get(span, "").Get("color"), 0, 1, 0, 1)
	assertNoLogs(t, capture)
}

// TestNamespaceRuleAfterStyleRule checks that an @namespace rule after a
// style rule is ignored with a warning, as CSS says.
func TestNamespaceRuleAfterStyleRule(t *testing.T) {
	log, capture := captureLogs(slog.LevelInfo)
	document := fakeHTML(t, `<style>
p { color: lime }
@namespace "http://www.w3.org/2000/svg";
</style><p>a</p>`, testBaseURL, log)
	styleFor := computedStyles(t, document, ComputedStylesOptions{})
	p := elementsByTag(document.EtreeElement, "p")[0]
	assertRGBA(t, "color of p", styleFor.Get(p, "").Get("color"), 0, 1, 0, 1)
	assertLog(t, capture, "Ignored @namespace rule")
}

// TestSourceMediaType checks that the media type of a Source chooses the
// @media rules of its documents.
func TestSourceMediaType(t *testing.T) {
	const doc = `<html><head><style>
@media screen { p { color: lime } }
@media print { p { color: red } }
</style></head><body><p>a</p></body></html>`
	src := Source{FS: fstest.MapFS{"doc.html": {Data: []byte(doc)}}, MediaType: "screen"}
	h, err := LoadHTML(src, "doc.html", HTMLOptions{MediaType: src.MediaType})
	if err != nil {
		t.Fatal(err)
	}
	styleFor := computedStyles(t, h, ComputedStylesOptions{})
	p := elementsByTag(h.EtreeElement, "p")[0]
	assertRGBA(t, "color of p", styleFor.Get(p, "").Get("color"), 0, 1, 0, 1)
}
