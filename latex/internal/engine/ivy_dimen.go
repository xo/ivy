package engine

// This file of ivy lets a dimension take an integer factor with a unit of
// letters, as TeX does: \advance\dimen@-\@m sp, where \@m is a \mathchardef
// of 1000. scanDimenValue read the factor only when an internal dimension
// followed it. The amsgen.sty of TeX Live computes \ex@ with that form on
// each change of the math size, so the engine typeset "sp", and the text of
// a document that loads the amsmath.sty of TeX Live was lost after it.

// dimenUnits are the units of letters of tex.web §458 and the units of
// e-TeX and pdfTeX, which applyUnit reads.
var dimenUnits = []string{"pt", "sp", "em", "ex", "in", "cm", "mm", "bp", "dd", "cc", "pc", "px", "nd", "nc"}

// upcomingUnitKeyword reports whether the input begins with a unit of
// letters, after spaces and an optional "true", without consuming anything.
func (e *Engine) upcomingUnitKeyword() bool {
	mark := e.markInput()
	defer e.restoreInput(mark)
	e.skipOptSpace()
	e.scanKeyword("true")
	e.skipOptSpace()
	a, ok := e.getXToken()
	if !ok || a.cs_ {
		return false
	}
	b, ok := e.getXToken()
	if !ok || b.cs_ {
		return false
	}
	key := string([]rune{lower(a.ch), lower(b.ch)})
	for _, u := range dimenUnits {
		if key == u {
			return true
		}
	}
	return false
}
