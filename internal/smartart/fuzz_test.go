package smartart

import (
	"math"
	"strings"
	"testing"

	"github.com/xo/okage/roxmltree"
)

// FuzzDrawing lays out a layout definition over a data model. Neither can
// make the layout panic or hang, and each box of the part must be finite.
func FuzzDrawing(f *testing.F) {
	lin := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst><dgm:constr type="h" for="ch" forName="n" refType="w" refFor="ch" refForName="n" fact="0.6"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="n"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="desOrSelf" ptType="node"/></dgm:layoutNode></dgm:forEach>`
	data := dataXML(dataItem{"a", -1}, dataItem{"b", 0}, dataItem{"c", -1})
	for _, body := range []string{
		lin,
		strings.ReplaceAll(lin, "lin", "snake"),
		strings.ReplaceAll(lin, `type="lin"`, `type="cycle"`),
		strings.ReplaceAll(lin, `type="lin"`, `type="pyra"`),
		`<dgm:alg type="composite"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="x" refType="h" refFor="ch" refForName="x"/><dgm:constr type="h" for="ch" forName="x" refType="w" refFor="ch" refForName="x" fact="INF"/></dgm:constrLst><dgm:layoutNode name="x"><dgm:shape type="rect"/></dgm:layoutNode>`,
		`<dgm:forEach name="r" axis="ch" ptType="node"><dgm:layoutNode name="r"><dgm:alg type="lin"/><dgm:ruleLst><dgm:rule type="w" val="INF"/></dgm:ruleLst><dgm:forEach ref="r"/></dgm:layoutNode></dgm:forEach>`,
	} {
		f.Add(layoutXML(body), data)
	}
	f.Fuzz(func(t *testing.T, layout, data string) {
		opts := roxmltree.DefaultParsingOptions()
		opts.NodesLimit = 1 << 12
		lo, err := roxmltree.ParseWithOptions(layout, opts)
		if err != nil {
			return
		}
		dm, err := roxmltree.ParseWithOptions(data, opts)
		if err != nil {
			return
		}
		out, ok := Drawing(Parts{Data: dm.RootElement(), Layout: lo.RootElement()}, Options{Width: 300, Height: 200, MaxNodes: 512})
		if !ok {
			return
		}
		doc, err := roxmltree.Parse(out)
		if err != nil {
			t.Fatalf("the part does not parse: %v", err)
		}
		for e := range doc.Descendants() {
			if !e.IsElement() || (e.TagName().Name() != "off" && e.TagName().Name() != "ext") {
				continue
			}
			for a := range e.Attributes() {
				v := parseFloat(a.Value(), math.NaN())
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("the value %s of %s", a.Value(), e.TagName().Name())
				}
			}
		}
	})
}
