// This file is not a port. It tests that a positioned cell of a table whose
// borders collapse does not draw its borders a second time.

package layout

import "testing"

// TestDrawPositionedCellCollapsedBorders checks that a cell with
// position:relative in a table whose borders collapse draws the same
// pixels as a static cell. The borders are half transparent, so a border
// that is drawn twice is darker.
func TestDrawPositionedCellCollapsedBorders(t *testing.T) {
	doc := func(position string) string {
		return `
      <style>
        @page { size: 12px }
        body { margin: 0 }
        table { border-collapse: collapse; margin: 2px }
        td { padding: 0; width: 4px; height: 4px;
             border: 2px solid rgba(0, 0, 255, 0.5) }
      </style>
      <table><tr><td style="position: ` + position + `"></td></tr></table>`
	}
	assertSameRenderings(t, "positioned_cell_collapsed_borders", 0, doc("static"), doc("relative"))
}
