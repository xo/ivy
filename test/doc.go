// Package test holds the comparisons of ivy with its oracles (D13).
//
// The oracles are outside programs, such as ImageMagick, calibre and
// LibreOffice. This module is the only place that runs them, and CI does not
// run it. A maintainer runs it by hand, on a machine that has the oracles:
//
//	cd test && go test ./...
//
// A test that cannot find its oracle fails, and names the program.
//
// The command review in cmd/review renders a corpus with ivy and with the
// oracles, and writes a report that shows the pages side by side (D69).
// It gives each page a vector of scores and a class, from the edges, the
// colors and the words of the pages, after the references agree (D80).
// Each conversion of the document, such as the export of Microsoft Office
// or of LibreOffice, gives one vote in that agreement, and an element that
// moved is a class of its own (D81). The review searches a small shift of
// each missing element, and pairs it with an extra element only when their
// text agrees, so a missing word stays missing. A page whose words moved
// and whose other faults are elements that moved is in the class reflow.
// A page has a high confidence only when two conversions agree, and a
// medium confidence when only the renderers of one conversion agree (D86).
// Its README.md says how to run it.
package test
