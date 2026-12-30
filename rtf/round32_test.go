package rtf

import (
	"strings"
	"testing"
)

// TestHeaderPictureBehind checks that a picture behind the text in a cell
// of a header, from its paragraph, is out of the flow whatever its wrap,
// and that the text of its shape stays in the cell, as Word draws the
// header of libreoffice/rtf/tdf107413.rtf.
func TestHeaderPictureBehind(t *testing.T) {
	src := `{\rtf1\ansi{\header\pard\plain{\par}\trowd\cellx4000\pard\plain\intbl {\shp{\*\shpinst\shpleft100\shptop100\shpright2000\shpbottom1400` +
		`\shpbxcolumn\shpbypara\shpwr4\shpwrk2\shpfblwtxt1{\sp{\sn shapeType}{\sv 75}}{\shptxt\pard\plain Pic{\par}}}}` +
		`{\par}\pard\plain\intbl Head\cell\row}\pard Body\par}`
	html, _ := convertHTML(t, []byte(src))
	_, header, _ := strings.Cut(html, "running(hf1)")
	header, _, _ = strings.Cut(header, "Body")
	table, _, ok := strings.Cut(header, "<table")
	if !ok || strings.Contains(table, "Pic") {
		t.Errorf("expected the text of the picture in the cell and not before the table:\n%s", html)
	}
	if !strings.Contains(header, "position: absolute") || !strings.Contains(header, "z-index: -1") {
		t.Errorf("expected the picture out of the flow, behind the text:\n%s", html)
	}
}

// TestBottomBorderInPadding checks that the bottom border of a cell above a
// cell without a top border is in the bottom padding of the cell, as the
// rows of libreoffice/rtf/tdf121623.rtf in Word show, and that the bottom
// border of the last row is not.
func TestBottomBorderInPadding(t *testing.T) {
	row := `\trowd\clbrdrb\brdrs\brdrw10\clpadfl3\clpadl55\clpadft3\clpadt55\clpadfb3\clpadb55\clpadfr3\clpadr55\cellx4000\pard\plain\intbl A\cell\row`
	html, _ := convertHTML(t, []byte(`{\rtf1\ansi `+row+row+`\pard Body\par}`))
	rows := strings.Split(html, "<tr")
	if len(rows) != 3 || !strings.Contains(rows[1], "padding-bottom: 2.25pt") || !strings.Contains(rows[2], "padding-bottom: 2.75pt") {
		t.Errorf("expected the bottom border in the padding of the first row only:\n%s", html)
	}
}
