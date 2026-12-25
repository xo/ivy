package engine

// This file of ivy keeps \normalbaselineskip inside the group of a size
// switch.
//
// \selectfont sets \normalbaselineskip to \baselineskip with a local
// assignment (latex.ltx, set@fontsize). The engine set it globally, so a size
// switch inside a group left its skip behind. The \Huge of \chapter left
// \normalbaselineskip at 30pt for the rest of a report, and each p column,
// \parbox and minipage after it took that skip through
// \@arrayparboxrestore.

// syncNormalBaselineskipLocal sets \normalbaselineskip to \baselineskip until
// the end of the current group, as \selectfont does.
func (e *Engine) syncNormalBaselineskipLocal() {
	m := e.eq["normalbaselineskip"]
	if m == nil || m.kind != mSkipRef || m.code < 0 || m.code >= registerPoolSize {
		return
	}
	e.setSkip(m.code, glueSpec{width: e.baselineskip}, false)
}
