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

// TestSourceMediaTypes checks that a Source with more than one media type
// applies the @media rules of each one, and the rules of "not" and a media
// type that it does not have, as calibre applies them to an ebook.
func TestSourceMediaTypes(t *testing.T) {
	const doc = `<html><head><style>
p { color: red }
@media amzn-kf8 { p.kf8 { color: lime } }
@media not print { p.not-print { color: lime } }
@media not screen { p.not-screen { color: blue } }
@media amzn-mobi { p.mobi { color: blue } }
</style></head><body><p class="kf8">a</p><p class="not-print">b</p>
<p class="not-screen">c</p><p class="mobi">d</p></body></html>`
	src := Source{FS: fstest.MapFS{"doc.html": {Data: []byte(doc)}}, MediaType: "screen, amzn-kf8"}
	h, err := LoadHTML(src, "doc.html", HTMLOptions{MediaType: src.MediaType})
	if err != nil {
		t.Fatal(err)
	}
	styleFor := computedStyles(t, h, ComputedStylesOptions{})
	ps := elementsByTag(h.EtreeElement, "p")
	assertRGBA(t, "color of p.kf8", styleFor.Get(ps[0], "").Get("color"), 0, 1, 0, 1)
	assertRGBA(t, "color of p.not-print", styleFor.Get(ps[1], "").Get("color"), 0, 1, 0, 1)
	assertRGBA(t, "color of p.not-screen", styleFor.Get(ps[2], "").Get("color"), 1, 0, 0, 1)
	assertRGBA(t, "color of p.mobi", styleFor.Get(ps[3], "").Get("color"), 1, 0, 0, 1)
}

// TestPrefixedAttributeSelector checks that a selector of the qualified
// name of an attribute, such as [epub\:type], matches the attribute of an
// XHTML document, as in a document of HTML, and that a selector with the
// namespace matches it too.
func TestPrefixedAttributeSelector(t *testing.T) {
	const doc = `<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><style>
@namespace epub "http://www.idpf.org/2007/ops";
p { color: red }
p[epub\:type~='a'] { color: lime }
p[epub|type~='b'] { color: lime }
</style></head><body><p epub:type="a">a</p><p epub:type="b">b</p><p type="a">c</p></body></html>`
	src := Source{FS: fstest.MapFS{"doc.xhtml": {Data: []byte(doc)}}}
	h, err := LoadHTML(src, "doc.xhtml", HTMLOptions{})
	if err != nil {
		t.Fatal(err)
	}
	styleFor := computedStyles(t, h, ComputedStylesOptions{})
	ps := elementsByTag(h.EtreeElement, "p")
	assertRGBA(t, "color of p a", styleFor.Get(ps[0], "").Get("color"), 0, 1, 0, 1)
	assertRGBA(t, "color of p b", styleFor.Get(ps[1], "").Get("color"), 0, 1, 0, 1)
	assertRGBA(t, "color of p c", styleFor.Get(ps[2], "").Get("color"), 1, 0, 0, 1)
}
