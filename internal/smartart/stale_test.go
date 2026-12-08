package smartart

import (
	"strings"
	"testing"
)

// staleNS are the namespaces of a data model and of a drawing for a test.
const staleNS = `xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram"`

// staleData is a data model of two nodes that a layout presented.
const staleData = `<dgm:dataModel ` + staleNS + `><dgm:ptLst>` +
	`<dgm:pt modelId="doc" type="doc"/>` +
	`<dgm:pt modelId="n1"><dgm:t><a:bodyPr/><a:p><a:r><a:t>Aaaa</a:t></a:r></a:p></dgm:t></dgm:pt>` +
	`<dgm:pt modelId="n2"><dgm:t><a:bodyPr/><a:p><a:r><a:t>This is</a:t></a:r></a:p></dgm:t></dgm:pt>` +
	`<dgm:pt modelId="p1" type="pres"><dgm:prSet presAssocID="n1" presName="textNode" presStyleLbl="node1"/></dgm:pt>` +
	`<dgm:pt modelId="p2" type="pres"><dgm:prSet presAssocID="n2" presName="textNode" presStyleLbl="node1"/></dgm:pt>` +
	`</dgm:ptLst><dgm:cxnLst>` +
	`<dgm:cxn modelId="c1" srcId="doc" destId="n1" srcOrd="0"/><dgm:cxn modelId="c2" srcId="doc" destId="n2" srcOrd="1"/>` +
	`</dgm:cxnLst></dgm:dataModel>`

// staleShape returns a shape of a drawing for the model id id, with the
// properties spPr, the color of the font reference font and the text text.
func staleShape(id, spPr, font, text string) string {
	s := `<dsp:sp modelId="` + id + `"><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12700" cy="12700"/></a:xfrm>` +
		`<a:prstGeom prst="roundRect"><a:avLst/></a:prstGeom>` + spPr + `</dsp:spPr>` +
		`<dsp:style><a:lnRef idx="2"><a:scrgbClr r="0" g="0" b="0"/></a:lnRef><a:fillRef idx="1"><a:scrgbClr r="0" g="0" b="0"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:scrgbClr r="0" g="0" b="0"/></a:effectRef><a:fontRef idx="minor">` + font + `</a:fontRef></dsp:style>`
	if text != "" {
		s += `<dsp:txBody><a:bodyPr/><a:p><a:r><a:rPr lang="en-US"/><a:t>` + text + `</a:t></a:r></a:p></dsp:txBody>`
	}
	return s + `</dsp:sp>`
}

// TestStale checks the rule of PowerPoint for a stale drawing (D89): ivy
// keeps a drawing that agrees with its data model, and lays out again a
// drawing that is empty, that holds text or shapes that the data model
// lacks, a shape without a fill, or text with the color of its fill.
func TestStale(t *testing.T) {
	accent := `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`
	white := `<a:solidFill><a:schemeClr val="lt1"><a:hueOff val="0"/></a:schemeClr></a:solidFill>`
	lt1 := `<a:schemeClr val="lt1"/>`
	dk1 := `<a:schemeClr val="dk1"/>`
	current := staleShape("p1", accent, lt1, "Aaaa") + staleShape("p2", accent, lt1, "This is")
	for _, tc := range []struct {
		name  string
		data  string
		tree  string
		stale string
	}{
		{"current", staleData, current, ""},
		{"current without text", staleData, staleShape("p1", accent, lt1, ""), ""},
		{"empty", staleData, ``, "no shape"},
		// libreoffice/pptx/segmented-cycle-one-color.pptx
		{"words", staleData, current + staleShape("p2", accent, lt1, "Eleven"), "the word Eleven"},
		// libreoffice/pptx/smartart-hprocess9-four-nodes.pptx
		{"no fill", staleData, staleShape("p1", ``, lt1, "Aaaa"), "no fill"},
		// libreoffice/pptx/tdf93830.pptx
		{"invisible text", staleData, staleShape("p1", white, lt1, "Aaaa"), "the color of its fill"},
		{"dark text", staleData, staleShape("p1", white, dk1, "Aaaa"), ""},
		{"run color", staleData, strings.Replace(staleShape("p1", white, lt1, "Aaaa"), `<a:rPr lang="en-US"/>`, `<a:rPr lang="en-US">`+accent+`</a:rPr>`, 1), ""},
		{"unknown shape", staleData, current + staleShape("p9", accent, lt1, ""), "the shape p9 has no point"},
		{"removed node", strings.NewReplacer(`modelId="n2"`, `modelId="n8"`, `destId="n2"`, `destId="n8"`,
			`</dgm:cxnLst>`, `<dgm:cxn modelId="c9" type="presOf" srcId="n8" destId="p1"/></dgm:cxnLst>`).Replace(staleData),
			staleShape("p2", accent, lt1, ""), "presents no point"},
		{"added node", strings.Replace(staleData, `</dgm:ptLst>`, `<dgm:pt modelId="n3"/></dgm:ptLst>`, 1), current, "the node n3"},
	} {
		data := root(t, tc.data)
		tree := root(t, `<dsp:spTree `+staleNS+`><dsp:nvGrpSpPr/><dsp:grpSpPr/>`+tc.tree+`</dsp:spTree>`)
		why, stale := Stale(data, tree)
		switch {
		case tc.stale == "" && stale:
			t.Errorf("%s: expected a current drawing, got a stale one: %s", tc.name, why)
		case tc.stale != "" && !stale:
			t.Errorf("%s: expected a stale drawing", tc.name)
		case tc.stale != "" && !strings.Contains(why, tc.stale):
			t.Errorf("%s: expected the reason %q, got %q", tc.name, tc.stale, why)
		}
	}
}
