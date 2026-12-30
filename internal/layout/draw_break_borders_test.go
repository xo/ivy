// This file is not a port. It tests -ivy-break-borders.

package layout

import "testing"

// TestDrawBreakBorders checks that a table of -ivy-break-borders 'cell'
// draws at a page break only the borders of the cells on each side of the
// break. The bottom border of the first row is red and the top border of
// the third row is blue, so the first page ends with red and the second
// page starts with blue, and neither page shows the other color.
func TestDrawBreakBorders(t *testing.T) {
	doc := func(mode string) string {
		return `
      <style>
        @page { size: 8px 6px }
        body { margin: 0 }
        table { border-collapse: collapse; margin: 1px; -ivy-break-borders: ` + mode + ` }
        td { padding: 0; width: 6px; height: 2px }
      </style>
      <table>
        <tr><td style="border-bottom: 1px solid red"></td></tr>
        <tr style="break-before: page"><td></td></tr>
        <tr style="break-before: page"><td style="border-top: 1px solid blue"></td></tr>
      </table>`
	}
	assertPixels(t, "break_borders_cell", `
        ________
        ________
        ________
        _RRRRRR_
        ________
        ________
        ________
        ________
        ________
        ________
        ________
        ________
        _BBBBBB_
        ________
        ________
        ________
        ________
        ________
    `, doc("cell"))
	// The second page of a table of 'collapse' draws both borders.
	assertPixels(t, "break_borders_collapse", `
        ________
        ________
        ________
        _RRRRRR_
        ________
        ________
        _RRRRRR_
        ________
        ________
        _BBBBBB_
        ________
        ________
        _BBBBBB_
        ________
        ________
        ________
        ________
        ________
    `, doc("collapse"))
}

// TestDrawBreakBordersTable checks that a table of -ivy-break-borders
// 'cell' draws its own border at the top and at the bottom of each page,
// as Excel prints a frame around the cells of each page. The second page
// starts with the row, so the outer half of the border at its top is above
// the page.
func TestDrawBreakBordersTable(t *testing.T) {
	assertPixels(t, "break_borders_table", `
        ________
        _KKKKKK_
        _KKKKKK_
        _KK__KK_
        _KKKKKK_
        _KKKKKK_
        _KKKKKK_
        _KK__KK_
        _KKKKKK_
        _KKKKKK_
        ________
        ________
    `, `
      <style>
        @page { size: 8px 6px }
        body { margin: 0 }
        table { border-collapse: collapse; margin: 1px; border: 2px solid black; -ivy-break-borders: cell }
        td { padding: 0; width: 4px; height: 2px }
      </style>
      <table>
        <tr><td></td></tr>
        <tr style="break-before: page"><td></td></tr>
      </table>`)
}
