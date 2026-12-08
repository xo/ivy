package xlsx

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/fixture"
)

// TestDiagram checks that a sheet draws the drawing of a diagram of
// SmartArt, which Excel keeps with its data model, as a slide draws it
// (libreoffice/xlsx/smartart-import.xlsx). The frame of Excel has no size,
// so the diagram fills its anchor.
func TestDiagram(t *testing.T) {
	drawing := `<?xml version="1.0" encoding="UTF-8"?><xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<xdr:oneCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
		`<xdr:ext cx="1270000" cy="635000"/><xdr:graphicFrame><xdr:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></xdr:xfrm><a:graphic>` +
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/diagram">` +
		`<dgm:relIds xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" r:dm="rId1" r:lo="rId3" r:qs="rId4" r:cs="rId5"/>` +
		`</a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:oneCellAnchor></xdr:wsDr>`
	data := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<dgm:ptLst><dgm:pt modelId="1" type="doc"/><dgm:pt modelId="2" type="pres"><dgm:prSet presAssocID="1" presName="box"/></dgm:pt></dgm:ptLst>` +
		`<dgm:extLst><a:ext uri="http://schemas.microsoft.com/office/drawing/2008/diagram">` +
		`<dsp:dataModelExt xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" relId="rId2"/></a:ext></dgm:extLst></dgm:dataModel>`
	shapes := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<dsp:drawing xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<dsp:spTree><dsp:nvGrpSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvGrpSpPr/></dsp:nvGrpSpPr><dsp:grpSpPr/>` +
		`<dsp:sp modelId="2"><dsp:nvSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvSpPr/></dsp:nvSpPr>` +
		`<dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="635000" cy="635000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` +
		`<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill><a:ln><a:noFill/></a:ln></dsp:spPr></dsp:sp></dsp:spTree></dsp:drawing>`
	book := fixture.XLSXBook{
		Sheets: []fixture.XLSXSheet{{
			Name: "Diagram",
			Body: `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>x</t></is></c></row></sheetData><drawing r:id="rId1"/>`,
			Rels: `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>`,
		}},
		Extra: []fixture.Entry{
			{Name: "xl/drawings/drawing1.xml", Data: []byte(drawing)},
			{Name: "xl/drawings/_rels/drawing1.xml.rels", Data: []byte(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
				`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/data1.xml"/>` +
				`<Relationship Id="rId2" Type="http://schemas.microsoft.com/office/2007/relationships/diagramDrawing" Target="../diagrams/drawing1.xml"/></Relationships>`)},
			{Name: "xl/diagrams/data1.xml", Data: []byte(data)},
			{Name: "xl/diagrams/drawing1.xml", Data: []byte(shapes)},
		},
	}
	d := open(t, fixture.XLSX(book), ivy.Config{Fonts: officeFonts()})
	_, docs := sourceOf(t, d)
	if !strings.Contains(docs[0], "ivy-object:diagram") {
		t.Fatalf("expected the diagram in the sheet:\n%s", docs[0])
	}
	page, err := d.Page(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ivy.RenderImage(t.Context(), page, 72, color.White)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("IVY_TEST_OUT"); out != "" {
		writePNG(t, filepath.Join(out, "xlsx-diagram.png"), img)
	}
	// the anchor is 100 by 50 points at B2, and the red square fills its
	// left half
	if got := nrgba(img.At(130, 90)); got.R < 200 || got.G > 60 || got.B > 60 {
		t.Errorf("expected the red square at (130, 90), got: %v", got)
	}
	if got := nrgba(img.At(190, 90)); got.G < 200 {
		t.Errorf("expected the right half of the anchor empty, got: %v", got)
	}
}
