package drawingml

import (
	"testing"

	"github.com/xo/okage"

	"github.com/xo/ivy"
)

// diagramNS are the namespaces of the parts of a diagram.
const diagramNS = `xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram"`

// TestDrawDiagram checks that a diagram whose drawing is missing, empty or
// stale takes the shapes of the layout of its layout definition, and that
// a diagram with a drawing that agrees with its data model keeps the shapes
// of the drawing (D76, D89, libreoffice/pptx/smartart-font-size.pptx).
func TestDrawDiagram(t *testing.T) {
	data := parse(t, `<dgm:dataModel `+diagramNS+`><dgm:ptLst><dgm:pt modelId="0" type="doc"/>`+
		`<dgm:pt modelId="1"><dgm:t><a:bodyPr/><a:p><a:r><a:t>A</a:t></a:r></a:p></dgm:t></dgm:pt>`+
		`<dgm:pt modelId="2"><dgm:t><a:bodyPr/><a:p><a:r><a:t>B</a:t></a:r></a:p></dgm:t></dgm:pt></dgm:ptLst>`+
		`<dgm:cxnLst><dgm:cxn modelId="3" srcId="0" destId="1" srcOrd="0"/><dgm:cxn modelId="4" srcId="0" destId="2" srcOrd="1"/></dgm:cxnLst></dgm:dataModel>`)
	// the presentation points of the nodes make the data model one that
	// a layout gave
	pres := parse(t, `<dgm:dataModel `+diagramNS+`><dgm:ptLst><dgm:pt modelId="0" type="doc"/>`+
		`<dgm:pt modelId="1"><dgm:t><a:bodyPr/><a:p><a:r><a:t>A</a:t></a:r></a:p></dgm:t></dgm:pt>`+
		`<dgm:pt modelId="2"><dgm:t><a:bodyPr/><a:p><a:r><a:t>B</a:t></a:r></a:p></dgm:t></dgm:pt>`+
		`<dgm:pt modelId="5" type="pres"><dgm:prSet presAssocID="1" presName="node"/></dgm:pt>`+
		`<dgm:pt modelId="6" type="pres"><dgm:prSet presAssocID="2" presName="node"/></dgm:pt></dgm:ptLst>`+
		`<dgm:cxnLst><dgm:cxn modelId="3" srcId="0" destId="1" srcOrd="0"/><dgm:cxn modelId="4" srcId="0" destId="2" srcOrd="1"/></dgm:cxnLst></dgm:dataModel>`)
	layout := parse(t, `<dgm:layoutDef `+diagramNS+`><dgm:layoutNode name="diagram"><dgm:alg type="lin"/>`+
		`<dgm:constrLst><dgm:constr type="w" for="ch" forName="node" refType="w" fact="0.5"/><dgm:constr type="h" for="ch" forName="node" refType="h"/></dgm:constrLst>`+
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="desOrSelf" ptType="node"/></dgm:layoutNode></dgm:forEach>`+
		`</dgm:layoutNode></dgm:layoutDef>`)
	empty := parse(t, `<dsp:spTree `+diagramNS+`><dsp:nvGrpSpPr/><dsp:grpSpPr/></dsp:spTree>`)
	drawing := parse(t, `<dsp:spTree `+diagramNS+`><dsp:sp><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12700" cy="12700"/></a:xfrm>`+
		`<a:prstGeom prst="rect"/><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></dsp:spPr></dsp:sp></dsp:spTree>`)
	for _, tc := range []struct {
		name string
		dd   DiagramDrawing
		n    int
	}{
		{"no drawing", DiagramDrawing{Data: data, Layout: layout}, 2},
		{"empty drawing", DiagramDrawing{Data: data, Layout: layout, Tree: empty}, 2},
		{"drawing", DiagramDrawing{Data: pres, Layout: layout, Tree: drawing}, 1},
		{"stale drawing", DiagramDrawing{Data: data, Layout: layout, Tree: drawing}, 2},
		{"stale drawing without a layout", DiagramDrawing{Data: data, Tree: drawing}, 1},
		{"no layout", DiagramDrawing{Data: data}, 0},
	} {
		s := NewScene(ivy.Config{})
		tr := &Tree{Ctx: t.Context(), Scene: s, Colors: &Colors{Theme: testTheme}}
		tr.DrawDiagram(tc.dd, okage.IdentityTransform(), 200, 100)
		if s.Len() != tc.n {
			t.Errorf("%s: expected %d figures, got %d", tc.name, tc.n, s.Len())
		}
	}
}
