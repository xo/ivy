package smartart

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/xo/okage/roxmltree"
)

const (
	dgmNS = `xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
)

// dataItem is a node of a data model for a test: its text and the index of its
// parent, or -1 for a child of the document.
type dataItem struct {
	text   string
	parent int
}

// dataXML returns a data model of the items, with the transitions of each
// connection.
func dataXML(items ...dataItem) string {
	var pts, cxns strings.Builder
	pts.WriteString(`<dgm:pt modelId="doc" type="doc"/>`)
	ords := map[int]int{}
	for i, it := range items {
		fmt.Fprintf(&pts, `<dgm:pt modelId="n%d"><dgm:prSet/><dgm:t><a:bodyPr/><a:p><a:r><a:rPr lang="en-US"/><a:t>%s</a:t></a:r></a:p></dgm:t></dgm:pt>`, i, it.text)
		fmt.Fprintf(&pts, `<dgm:pt modelId="p%d" type="parTrans" cxnId="c%d"/><dgm:pt modelId="s%d" type="sibTrans" cxnId="c%d"/>`, i, i, i, i)
		src := "doc"
		if it.parent >= 0 {
			src = fmt.Sprintf("n%d", it.parent)
		}
		fmt.Fprintf(&cxns, `<dgm:cxn modelId="c%d" srcId="%s" destId="n%d" srcOrd="%d" destOrd="0" parTransId="p%d" sibTransId="s%d"/>`, i, src, i, ords[it.parent], i, i)
		ords[it.parent]++
	}
	return `<dgm:dataModel ` + dgmNS + `><dgm:ptLst>` + pts.String() + `</dgm:ptLst><dgm:cxnLst>` + cxns.String() + `</dgm:cxnLst></dgm:dataModel>`
}

// layoutXML returns a layout definition whose root layout node holds body.
func layoutXML(body string) string {
	return `<dgm:layoutDef ` + dgmNS + `><dgm:layoutNode name="root">` + body + `</dgm:layoutNode></dgm:layoutDef>`
}

// root parses s and returns its root element.
func root(t *testing.T, s string) roxmltree.Node {
	t.Helper()
	doc, err := roxmltree.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return doc.RootElement()
}

// layOut lays out the layout body over the items in a frame of w by h
// points, and returns the diagram.
func layOut(t *testing.T, body string, w, h float64, items ...dataItem) *diagram {
	t.Helper()
	return layOutData(t, body, dataXML(items...), w, h)
}

// layOutData lays out the layout body over the data model data in a frame
// of w by h points, and returns the diagram.
func layOutData(t *testing.T, body, data string, w, h float64) *diagram {
	t.Helper()
	m, ok := parseModel(root(t, data), 4096)
	if !ok {
		t.Fatal("no model")
	}
	r, ok := build(m, root(t, layoutXML(body)), 4096)
	if !ok {
		t.Fatal("no layout node")
	}
	d := &diagram{m: m, root: r, s: newSolver(r), o: Options{Width: w, Height: h}, text: map[*node]*textBox{}, styles: parseStyles(roxmltree.Node{}, roxmltree.Node{})}
	d.lay()
	return d
}

// named returns the layout nodes of the name name, depth first.
func (d *diagram) named(name string) []*node {
	var out []*node
	walk(d.root, func(n *node) {
		if n.name == name {
			out = append(out, n)
		}
	}, 0)
	return out
}

// near reports whether a and b differ by less than 0.05.
func near(a, b float64) bool {
	return math.Abs(a-b) < 0.05
}

// checkBox fails the test when n does not have the box x, y, w, h.
func checkBox(t *testing.T, n *node, x, y, w, h float64) {
	t.Helper()
	if !near(n.x, x) || !near(n.y, y) || !near(n.w, w) || !near(n.h, h) {
		t.Errorf("%s: box %.2f,%.2f %.2fx%.2f, want %.2f,%.2f %.2fx%.2f", n.name, n.x, n.y, n.w, n.h, x, y, w, h)
	}
}

func TestModel(t *testing.T) {
	m, ok := parseModel(root(t, dataXML(dataItem{"a", -1}, dataItem{"b", 0}, dataItem{"c", -1})), 100)
	if !ok {
		t.Fatal("no model")
	}
	types := make([]string, 0, len(m.root.items))
	for _, p := range m.root.items {
		types = append(types, p.typ+":"+p.id)
	}
	if got, want := strings.Join(types, " "), "parTrans:p0 node:n0 sibTrans:s0 parTrans:p2 node:n2 sibTrans:s2"; got != want {
		t.Errorf("items %q, want %q", got, want)
	}
	if d := m.points["n1"].depth; d != 2 {
		t.Errorf("depth %d, want 2", d)
	}
	if !isLastTrans(m.points["s2"]) || isLastTrans(m.points["s0"]) {
		t.Error("the last transition is wrong")
	}
	// a loop of connections leaves the model a tree
	loop := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", 0}), `</dgm:cxnLst>`, `<dgm:cxn modelId="x" srcId="n1" destId="n0"/></dgm:cxnLst>`, 1)
	if _, ok := parseModel(root(t, loop), 100); !ok {
		t.Error("no model for a loop")
	}
}

func TestSelectPoints(t *testing.T) {
	m, _ := parseModel(root(t, dataXML(dataItem{"a", -1}, dataItem{"b", 0}, dataItem{"c", 0}, dataItem{"d", -1})), 100)
	b := &builder{m: m}
	tests := []struct {
		attrs string
		from  string
		want  string
	}{
		{`axis="ch" ptType="node"`, "doc", "n0 n3"},
		{`axis="des" ptType="node"`, "doc", "n0 n1 n2 n3"},
		{`axis="ch" ptType="node" st="2"`, "doc", "n3"},
		{`axis="ch" ptType="node" cnt="1"`, "n0", "n1"},
		{`axis="followSib" ptType="sibTrans" cnt="1"`, "n1", "s1"},
		{`axis="precedSib" ptType="node"`, "n2", "n1"},
		{`axis="ch ch" ptType="node node"`, "doc", "n1 n2"},
		{`axis="ch ch desOrSelf" ptType="node node node" st="1 2 1" cnt="1 1 0"`, "doc", "n2"},
		{`axis="root"`, "n2", "doc"},
		{`axis="par"`, "n2", "n0"},
	}
	for _, tc := range tests {
		el := root(t, `<x `+tc.attrs+`/>`)
		var got []string
		for _, p := range b.selectPoints(m.points[tc.from], el) {
			got = append(got, p.id)
		}
		if s := strings.Join(got, " "); s != tc.want {
			t.Errorf("%s from %s: %q, want %q", tc.attrs, tc.from, s, tc.want)
		}
	}
}

func TestChoose(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:forEach axis="ch" ptType="node">` +
		`<dgm:choose><dgm:if func="var" arg="dir" op="equ" val="norm"><dgm:layoutNode name="norm"/></dgm:if><dgm:else><dgm:layoutNode name="rev"/></dgm:else></dgm:choose>` +
		`<dgm:choose><dgm:if axis="ch" ptType="node" func="cnt" op="gte" val="1"><dgm:layoutNode name="parent"/></dgm:if></dgm:choose>` +
		`<dgm:choose><dgm:if func="revPos" op="equ" val="1"><dgm:layoutNode name="last"/></dgm:if></dgm:choose>` +
		`</dgm:forEach>`
	d := layOut(t, body, 100, 100, dataItem{"a", -1}, dataItem{"b", 0}, dataItem{"c", -1})
	for name, want := range map[string]int{"norm": 2, "rev": 0, "parent": 1, "last": 1} {
		if got := len(d.named(name)); got != want {
			t.Errorf("%d nodes %s, want %d", got, name, want)
		}
	}
}

func TestConstraints(t *testing.T) {
	body := `<dgm:alg type="composite"/>` +
		`<dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="a" refType="w" fact="0.5"/>` +
		`<dgm:constr type="h" for="ch" forName="a" refType="w" refFor="ch" refForName="a" fact="0.5"/>` +
		`<dgm:constr type="h" for="ch" forName="b" val="10"/>` +
		`<dgm:constr type="h" for="ch" forName="b" refType="h" refFor="ch" refForName="a" op="gte"/>` +
		`<dgm:constr type="l" for="ch" forName="c"/><dgm:constr type="r" for="ch" forName="c" refType="w" fact="0.25"/>` +
		`<dgm:constr type="userA" for="ch" forName="d" val="7"/>` +
		`</dgm:constrLst>` +
		`<dgm:layoutNode name="a"/><dgm:layoutNode name="b"/><dgm:layoutNode name="c"/>` +
		`<dgm:layoutNode name="d"><dgm:constrLst><dgm:constr type="userA"/><dgm:constr type="userB" val="3"/><dgm:constr type="h" refType="userA"/></dgm:constrLst></dgm:layoutNode>`
	d := layOut(t, body, 200, 100)
	val := func(name, typ string) float64 {
		v, _ := d.s.value(d.named(name)[0], typ)
		return v
	}
	tests := []struct {
		name, typ string
		want      float64
	}{
		{"a", "w", 100},
		{"a", "h", 50},
		// the inequality raises the value of b to the height of a
		{"b", "h", 50},
		// the width comes from the left and the right
		{"c", "w", 50},
		// a value wins over the 0 of a constraint without a value
		{"d", "userA", 7},
		{"d", "h", 7},
		{"d", "userB", 3},
	}
	for _, tc := range tests {
		if got := val(tc.name, tc.typ); !near(got, tc.want) {
			t.Errorf("%s %s = %v, want %v", tc.name, tc.typ, got, tc.want)
		}
	}
	checkBox(t, d.named("c")[0], 0, 0, 50, 100)
}

func TestComposite(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="ctrX" for="ch" forName="a" refType="w" fact="0.5"/><dgm:constr type="ctrY" for="ch" forName="a" refType="h" fact="0.5"/>` +
		`<dgm:constr type="w" for="ch" forName="a" val="40"/><dgm:constr type="h" for="ch" forName="a" val="20"/>` +
		`<dgm:constr type="r" for="ch" forName="b" refType="w"/><dgm:constr type="b" for="ch" forName="b" refType="h"/>` +
		`<dgm:constr type="w" for="ch" forName="b" val="10"/><dgm:constr type="h" for="ch" forName="b" val="10"/>` +
		`</dgm:constrLst><dgm:layoutNode name="a"/><dgm:layoutNode name="b"/>`
	d := layOut(t, body, 100, 60)
	checkBox(t, d.named("a")[0], 30, 20, 40, 20)
	checkBox(t, d.named("b")[0], 90, 50, 10, 10)
	// children that do not fit shrink into the box
	body = `<dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="a" val="200"/><dgm:constr type="h" for="ch" forName="a" val="100"/>` +
		`</dgm:constrLst><dgm:layoutNode name="a"/>`
	d = layOut(t, body, 100, 100)
	checkBox(t, d.named("a")[0], 0, 25, 100, 50)
}

func TestLin(t *testing.T) {
	// three nodes and the spaces between them, from the top, which shrink
	// along the line to fit
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="h"/>` +
		`<dgm:constr type="h" for="ch" forName="sp" refType="h" fact="0.5"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/></dgm:layoutNode>` +
		`<dgm:forEach axis="followSib" ptType="sibTrans" cnt="1"><dgm:layoutNode name="sp"><dgm:alg type="sp"/></dgm:layoutNode></dgm:forEach></dgm:forEach>`
	d := layOut(t, body, 100, 80, dataItem{"a", -1}, dataItem{"b", -1}, dataItem{"c", -1})
	nodes := d.named("node")
	if len(nodes) != 3 || len(d.named("sp")) != 2 {
		t.Fatalf("%d nodes and %d spaces", len(nodes), len(d.named("sp")))
	}
	checkBox(t, nodes[0], 0, 0, 100, 20)
	checkBox(t, nodes[1], 0, 30, 100, 20)
	checkBox(t, nodes[2], 0, 60, 100, 20)
	// a height from the width shrinks with the width, and a line that
	// does not fill the box starts at the left
	body = `<dgm:alg type="lin"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="w" refFor="ch" refForName="node" fact="0.5"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode></dgm:forEach>`
	d = layOut(t, body, 100, 100, dataItem{"a", -1}, dataItem{"b", -1})
	nodes = d.named("node")
	checkBox(t, nodes[0], 0, 37.5, 50, 25)
	checkBox(t, nodes[1], 50, 37.5, 50, 25)
}

func TestLinGrow(t *testing.T) {
	// a node whose rule lets its width grow takes the width of its
	// children, and the line of its parent shrinks it with them
	body := `<dgm:alg type="lin"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="col" refType="w"/>` +
		`<dgm:constr type="w" for="des" forName="cell" refType="w"/>` +
		`<dgm:constr type="w" for="des" forName="row" refType="w"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="col"><dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg>` +
		`<dgm:layoutNode name="row"><dgm:alg type="lin"/><dgm:ruleLst><dgm:rule type="w" val="INF"/></dgm:ruleLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="cell"><dgm:shape type="rect"/></dgm:layoutNode></dgm:forEach></dgm:layoutNode>` +
		`</dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 100, 50, dataItem{"a", -1}, dataItem{"b", 0}, dataItem{"c", 0}, dataItem{"d", -1})
	cols := d.named("col")
	// the first column needs two cells of 100, the second one of 100
	checkBox(t, cols[0], 0, 0, 200.0/3, 50)
	checkBox(t, cols[1], 200.0/3, 0, 100.0/3, 50)
	cells := d.named("cell")
	if len(cells) != 2 || !near(cells[0].w, 100.0/3) {
		t.Errorf("cells %d, width %v", len(cells), cells[0].w)
	}
}

func TestSnake(t *testing.T) {
	body := `<dgm:alg type="snake"><dgm:param type="grDir" val="%s"/><dgm:param type="flowDir" val="row"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="w" refFor="ch" refForName="node" fact="0.6"/>` +
		`<dgm:constr type="w" for="ch" forName="sib" refType="w" refFor="ch" refForName="node" fact="0.1"/><dgm:constr type="sp" refType="w" refFor="ch" refForName="sib"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode>` +
		`<dgm:forEach axis="followSib" ptType="sibTrans" cnt="1"><dgm:layoutNode name="sib"><dgm:alg type="sp"/></dgm:layoutNode></dgm:forEach></dgm:forEach>`
	items := []dataItem{{"a", -1}, {"b", -1}, {"c", -1}, {"d", -1}, {"e", -1}}
	d := layOut(t, fmt.Sprintf(body, "tL"), 480, 320, items...)
	nodes := d.named("node")
	// two columns of 160 by 96 with a space of 16, and the last node in
	// the middle of its row
	checkBox(t, nodes[0], 72, 0, 160, 96)
	checkBox(t, nodes[1], 248, 0, 160, 96)
	checkBox(t, nodes[2], 72, 112, 160, 96)
	checkBox(t, nodes[4], 160, 224, 160, 96)
	d = layOut(t, fmt.Sprintf(body, "tR"), 480, 320, items...)
	checkBox(t, d.named("node")[0], 248, 0, 160, 96)
}

func TestPyra(t *testing.T) {
	body := `<dgm:alg type="pyra"/><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="level"><dgm:shape type="trapezoid"/></dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 300, 300, dataItem{"a", -1}, dataItem{"b", -1}, dataItem{"c", -1})
	levels := d.named("level")
	checkBox(t, levels[0], 100, 0, 100, 100)
	checkBox(t, levels[2], 0, 200, 300, 100)
	// the top level is a triangle: its inset is half its width
	if a := levels[0].adj["adj"]; !near(a, 50000) {
		t.Errorf("adj %v, want 50000", a)
	}
	if a := levels[2].adj["adj"]; !near(a, 50000) {
		t.Errorf("adj %v, want 50000", a)
	}
}

func TestCycle(t *testing.T) {
	body := `<dgm:alg type="cycle"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="20"/><dgm:constr type="h" for="ch" forName="node" val="20"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="ellipse"/></dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 200, 200, dataItem{"a", -1}, dataItem{"b", -1}, dataItem{"c", -1}, dataItem{"d", -1})
	nodes := d.named("node")
	cx := func(n *node) float64 { return n.x + n.w/2 }
	cy := func(n *node) float64 { return n.y + n.h/2 }
	// the first node is at the top, and the third one at the bottom
	if !near(cx(nodes[0]), 100) || !near(cx(nodes[2]), 100) || !(cy(nodes[0]) < cy(nodes[2])) {
		t.Errorf("first %v,%v third %v,%v", cx(nodes[0]), cy(nodes[0]), cx(nodes[2]), cy(nodes[2]))
	}
	if !near(cy(nodes[1]), cy(nodes[3])) || !(cx(nodes[1]) > cx(nodes[3])) {
		t.Errorf("second %v,%v fourth %v,%v", cx(nodes[1]), cy(nodes[1]), cx(nodes[3]), cy(nodes[3]))
	}
}

func TestConnector(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="40"/><dgm:constr type="w" for="ch" forName="arrow" val="20"/>` +
		`<dgm:constr type="h" for="ch" forName="arrow" val="10"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode>` +
		`<dgm:forEach axis="followSib" ptType="sibTrans" cnt="1"><dgm:layoutNode name="arrow"><dgm:alg type="conn"/><dgm:shape type="conn"/></dgm:layoutNode></dgm:forEach></dgm:forEach>`
	d := layOut(t, body, 100, 40, dataItem{"a", -1}, dataItem{"b", -1})
	arrows := d.named("arrow")
	if len(arrows) != 1 {
		t.Fatalf("%d arrows", len(arrows))
	}
	// the arrow fills the gap of 20 between the two nodes
	checkBox(t, arrows[0], 40, 15, 20, 10)
	if arrows[0].rot != 0 {
		t.Errorf("rot %v", arrows[0].rot)
	}
}

func TestTextFit(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="100"/><dgm:constr type="h" for="ch" forName="node" val="40"/>` +
		`<dgm:constr type="primFontSz" for="ch" forName="node" op="equ" val="65"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="desOrSelf" ptType="node"/>` +
		`<dgm:ruleLst><dgm:rule type="primFontSz" val="5"/></dgm:ruleLst></dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 100, 40, dataItem{"a much longer text", -1}, dataItem{"b", 0}, dataItem{"x", -1})
	nodes := d.named("node")
	tb := d.text[nodes[0]]
	if tb == nil || len(tb.paras) != 2 {
		t.Fatal("no text")
	}
	size := tb.paras[0].size
	if size >= 65 || size < 5 {
		t.Errorf("size %v", size)
	}
	if !tb.paras[1].bullet || tb.paras[0].bullet || !near(tb.paras[1].size, size*childRatio) {
		t.Errorf("child %+v", tb.paras[1])
	}
	if tb.algn != "l" || tb.anchor != "t" {
		t.Errorf("align %s anchor %s", tb.algn, tb.anchor)
	}
	// the operator equ gives both nodes the smallest size
	if other := d.text[nodes[1]]; other == nil || !near(other.paras[0].size, size) {
		t.Errorf("the sizes are not equal")
	}
	if other := d.text[nodes[1]]; other.algn != "ctr" || other.anchor != "ctr" {
		t.Errorf("align %s anchor %s", other.algn, other.anchor)
	}
}

// TestNegativeSpace checks the layout list1 of PowerPoint: a size of INF
// takes the size of the content, a size from a font size takes the points
// of the size as millimeters, a negative space puts the child text under
// the middle of the parent text, and a bound below and a bound above of the
// same reference leave the value of the equality, as PowerPoint draws
// libreoffice/pptx/smartart-vertical-box-list.pptx.
func TestNegativeSpace(t *testing.T) {
	ref := `refType="primFontSz" refFor="des" refForName="parentText"`
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/><dgm:param type="vertAlign" val="mid"/></dgm:alg>` +
		`<dgm:constrLst><dgm:constr type="w" for="ch" forName="parentLin" refType="w"/>` +
		`<dgm:constr type="h" for="ch" forName="parentLin" val="INF"/>` +
		`<dgm:constr type="w" for="des" forName="parentText" refType="w"/>` +
		`<dgm:constr type="h" for="des" forName="parentText" ` + ref + ` fact="0.82"/>` +
		`<dgm:constr type="h" for="ch" forName="negativeSpace" ` + ref + ` fact="-0.41"/>` +
		`<dgm:constr type="h" for="ch" forName="negativeSpace" refType="h" refFor="des" refForName="parentText" op="lte" fact="-0.82"/>` +
		`<dgm:constr type="h" for="ch" forName="negativeSpace" refType="h" refFor="des" refForName="parentText" op="gte" fact="-0.82"/>` +
		`<dgm:constr type="w" for="ch" forName="childText" refType="w"/>` +
		`<dgm:constr type="h" for="ch" forName="childText" ` + ref + ` fact="0.7"/>` +
		`<dgm:constr type="primFontSz" for="des" forName="parentText" val="30"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node">` +
		`<dgm:layoutNode name="parentLin"><dgm:alg type="lin"/>` +
		`<dgm:layoutNode name="parentText"><dgm:alg type="tx"/><dgm:shape type="roundRect"/><dgm:presOf axis="self"/></dgm:layoutNode></dgm:layoutNode>` +
		`<dgm:layoutNode name="negativeSpace"><dgm:alg type="sp"/></dgm:layoutNode>` +
		`<dgm:layoutNode name="childText"><dgm:alg type="tx"/><dgm:shape type="rect"/></dgm:layoutNode>` +
		`</dgm:forEach>`
	d := layOut(t, body, 400, 400, dataItem{"x", -1})
	// the parent text is 0.82 * 30 millimeters high, the negative space
	// half of it, and the child text 0.7 * 30 millimeters: 94.39 points
	// in all, in the middle of the frame
	top := (400 - 94.394) / 2
	checkBox(t, d.named("parentText")[0], 0, top, 400, 69.732)
	checkBox(t, d.named("childText")[0], 0, top+34.866, 400, 59.528)
}

func TestPickColor(t *testing.T) {
	l := root(t, `<dgm:fillClrLst `+dgmNS+` meth="%s"><a:schemeClr val="accent1"/><a:schemeClr val="accent2"/><a:schemeClr val="accent3"/></dgm:fillClrLst>`)
	tests := []struct {
		meth     string
		idx, cnt int
		want     string
	}{
		{"repeat", 4, 5, "accent2"},
		{"cycle", 3, 5, "accent2"},
		{"cycle", 4, 5, "accent1"},
		{"span", 4, 5, "accent3"},
		{"span", 2, 5, "accent2"},
	}
	for _, tc := range tests {
		n := root(t, strings.Replace(l.Document().InputText(), "%s", tc.meth, 1))
		c, ok := pickColor(n, tc.idx, tc.cnt)
		if !ok || attr(c, "val") != tc.want {
			t.Errorf("%s %d of %d: %s, want %s", tc.meth, tc.idx, tc.cnt, attr(c, "val"), tc.want)
		}
	}
}

func TestDrawing(t *testing.T) {
	layout := `<dgm:layoutDef ` + dgmNS + `><dgm:layoutNode name="diagram"><dgm:alg type="lin"/>` +
		`<dgm:constrLst><dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="h"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node" styleLbl="node1"><dgm:alg type="tx"/><dgm:shape type="roundRect" rot="90"><dgm:adjLst><dgm:adj idx="1" val="0.1"/></dgm:adjLst></dgm:shape>` +
		`<dgm:presOf axis="desOrSelf" ptType="node"/></dgm:layoutNode></dgm:forEach></dgm:layoutNode></dgm:layoutDef>`
	style := `<dgm:styleDef ` + dgmNS + `><dgm:styleLbl name="node1"><dgm:style><a:lnRef idx="3"/><a:fillRef idx="2"/><a:effectRef idx="0"/><a:fontRef idx="minor"/></dgm:style></dgm:styleLbl></dgm:styleDef>`
	colors := `<dgm:colorsDef ` + dgmNS + `><dgm:styleLbl name="node1"><dgm:fillClrLst><a:schemeClr val="accent2"/></dgm:fillClrLst><dgm:txFillClrLst><a:schemeClr val="lt1"/></dgm:txFillClrLst></dgm:styleLbl></dgm:colorsDef>`
	out, ok := Drawing(Parts{
		Data:   root(t, dataXML(dataItem{"a &amp; b", -1}, dataItem{"c", -1})),
		Layout: root(t, layout),
		Style:  root(t, style),
		Colors: root(t, colors),
	}, Options{Width: 200, Height: 100})
	if !ok {
		t.Fatal("no drawing")
	}
	doc := root(t, out)
	tree, ok := child(doc, "spTree")
	if !ok {
		t.Fatal("no shape tree")
	}
	n := 0
	for e := range tree.Children() {
		if e.IsElement() && e.TagName().Name() == "sp" {
			n++
		}
	}
	// each node draws its turned shape, and its upright text apart
	if n != 4 {
		t.Errorf("%d shapes, want 4", n)
	}
	for _, s := range []string{`prst="roundRect"`, `rot="5400000"`, `name="adj" fmla="val 10000"`, `<a:fillRef idx="2"><a:schemeClr val="accent2"/>`,
		`<a:fontRef idx="minor"><a:schemeClr val="lt1"/>`, `<a:t>a &amp; b</a:t>`} {
		if !strings.Contains(out, s) {
			t.Errorf("no %s in %s", s, out)
		}
	}
	// a part without a layout node or a frame gives nothing
	if _, ok := Drawing(Parts{Data: root(t, dataXML()), Layout: root(t, `<dgm:layoutDef `+dgmNS+`/>`)}, Options{Width: 1, Height: 1}); ok {
		t.Error("a drawing without a layout node")
	}
	if _, ok := Drawing(Parts{Data: root(t, dataXML()), Layout: root(t, layout)}, Options{}); ok {
		t.Error("a drawing without a frame")
	}
}

// TestModelFill checks that the shape that shows the text of a model point
// takes the fill of the shape properties of that point, and that the
// presentation point of the shape wins, as PowerPoint writes the drawing of
// slide 4 of poi/pptx/60810.pptx.
func TestModelFill(t *testing.T) {
	layout := `<dgm:layoutDef ` + dgmNS + `><dgm:layoutNode name="diagram"><dgm:alg type="lin"/>` +
		`<dgm:constrLst><dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="h"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/>` +
		`<dgm:presOf axis="desOrSelf" ptType="node"/></dgm:layoutNode></dgm:forEach></dgm:layoutNode></dgm:layoutDef>`
	data := dataXML(dataItem{"a", -1}, dataItem{"b", -1})
	data = strings.Replace(data, `<dgm:pt modelId="n0"><dgm:prSet/>`,
		`<dgm:pt modelId="n0"><dgm:prSet/><dgm:spPr><a:solidFill><a:srgbClr val="57B7FF"/></a:solidFill></dgm:spPr>`, 1)
	data = strings.Replace(data, `<dgm:pt modelId="n1"><dgm:prSet/>`,
		`<dgm:pt modelId="n1"><dgm:prSet/><dgm:spPr><a:solidFill><a:srgbClr val="005392"/></a:solidFill></dgm:spPr>`, 1)
	data = strings.Replace(data, `</dgm:ptLst>`,
		`<dgm:pt modelId="pn1" type="pres"><dgm:prSet presAssocID="n1" presName="node"/><dgm:spPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></dgm:spPr></dgm:pt></dgm:ptLst>`, 1)
	out, ok := Drawing(Parts{Data: root(t, data), Layout: root(t, layout)}, Options{Width: 200, Height: 100})
	if !ok {
		t.Fatal("no drawing")
	}
	for _, c := range []struct {
		color string
		want  bool
	}{{"57B7FF", true}, {"FF0000", true}, {"005392", false}} {
		if got := strings.Contains(out, `<a:srgbClr val="`+c.color+`"/>`); got != c.want {
			t.Errorf("fill %s in the drawing: %t, want %t", c.color, got, c.want)
		}
	}
}

// TestCompositeCrossAxis checks that the child of a composite whose place
// refers to the other axis takes the scale of that axis: lin shrinks two
// boxes along y, and the left of each picture stays a tenth of the height
// of its box, as in the layout vList4 (libreoffice/pptx/tdf93830.pptx).
func TestCompositeCrossAxis(t *testing.T) {
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="comp" refType="w"/><dgm:constr type="h" for="ch" forName="comp" refType="h"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="comp"><dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="box" refType="w"/><dgm:constr type="h" for="ch" forName="box" refType="h"/>` +
		`<dgm:constr type="l" for="ch" forName="img" refType="h" refFor="ch" refForName="box" fact="0.1"/>` +
		`<dgm:constr type="t" for="ch" forName="img" refType="h" refFor="ch" refForName="box" fact="0.1"/>` +
		`<dgm:constr type="w" for="ch" forName="img" refType="w" refFor="ch" refForName="box" fact="0.2"/>` +
		`<dgm:constr type="h" for="ch" forName="img" refType="h" refFor="ch" refForName="box" fact="0.8"/>` +
		`<dgm:constr type="l" for="ch" forName="text" refType="r" refFor="ch" refForName="img"/>` +
		`<dgm:constr type="r" for="ch" forName="text" refType="w"/>` +
		`</dgm:constrLst><dgm:layoutNode name="box"><dgm:shape type="rect"/></dgm:layoutNode>` +
		`<dgm:layoutNode name="img"><dgm:shape type="rect"/></dgm:layoutNode><dgm:layoutNode name="text"><dgm:shape type="rect"/></dgm:layoutNode>` +
		`</dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 100, 100, dataItem{"a", -1}, dataItem{"b", -1})
	checkBox(t, d.named("img")[1], 5, 55, 20, 40)
	checkBox(t, d.named("text")[1], 25, 50, 75, 50)
}

// TestCustomScale checks that the scale that the user gave a shape scales
// its box about its middle in a composite, and its size in a line
// (poi/pptx/60810.pptx).
func TestCustomScale(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="ctrX" for="ch" forName="a" refType="w" fact="0.5"/><dgm:constr type="ctrY" for="ch" forName="a" refType="h" fact="0.5"/>` +
		`<dgm:constr type="w" for="ch" forName="a" val="40"/><dgm:constr type="h" for="ch" forName="a" val="20"/>` +
		`</dgm:constrLst><dgm:layoutNode name="a"><dgm:shape type="rect"/></dgm:layoutNode>`
	data := strings.Replace(dataXML(), `</dgm:ptLst>`,
		`<dgm:pt modelId="pa" type="pres"><dgm:prSet presAssocID="doc" presName="a" custScaleX="50000" custScaleY="150000"/></dgm:pt></dgm:ptLst>`, 1)
	d := layOutData(t, body, data, 100, 60)
	checkBox(t, d.named("a")[0], 40, 15, 20, 30)
	body = `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="20"/><dgm:constr type="h" for="ch" forName="node" val="20"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode></dgm:forEach>`
	data = strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pn" type="pres"><dgm:prSet presAssocID="n0" presName="node" custScaleX="200000"/></dgm:pt></dgm:ptLst>`, 1)
	d = layOutData(t, body, data, 100, 20)
	nodes := d.named("node")
	checkBox(t, nodes[0], 0, 0, 40, 20)
	checkBox(t, nodes[1], 40, 0, 20, 20)
}

// TestCustomRows checks that a row of a line from the top takes the height
// of the children that the user made smaller, and that the rows then fill
// the diagram, as PowerPoint draws the layout vList5 of page 5 of
// poi/pptx/stress022.pptx.
func TestCustomRows(t *testing.T) {
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="row" refType="w"/><dgm:constr type="h" for="ch" forName="row" refType="h"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="row"><dgm:alg type="lin"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="a" refType="w" fact="0.5"/><dgm:constr type="h" for="ch" forName="a" refType="h"/>` +
		`</dgm:constrLst><dgm:layoutNode name="a"><dgm:shape type="rect"/></dgm:layoutNode></dgm:layoutNode></dgm:forEach>`
	data := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pa" type="pres"><dgm:prSet presAssocID="n0" presName="a" custScaleY="50000"/></dgm:pt></dgm:ptLst>`, 1)
	d := layOutData(t, body, data, 100, 100)
	rows, as := d.named("row"), d.named("a")
	if len(rows) != 2 || len(as) != 2 {
		t.Fatalf("%d rows and %d boxes", len(rows), len(as))
	}
	checkBox(t, rows[0], 0, 0, 100, 100.0/3)
	checkBox(t, rows[1], 0, 100.0/3, 100, 200.0/3)
	checkBox(t, as[0], 0, 0, 50, 100.0/3)
	checkBox(t, as[1], 0, 100.0/3, 50, 200.0/3)
}

// TestAngleAdjust checks that an adjust value of an angle of a preset, in
// degrees in the layout, is in 60000ths of a degree in [0, 360), as the
// wedges of the layout cycle8 need (libreoffice/pptx/segmented-cycle-one-color.pptx).
func TestAngleAdjust(t *testing.T) {
	n := &node{shape: shapeDef{typ: "pie", adj: []adjust{{1, 450}, {2, -90}}}}
	got := map[string]float64{}
	for _, g := range adjustments(n) {
		got[g.name] = g.val
	}
	if !near(got["adj1"], 5400000) || !near(got["adj2"], 16200000) {
		t.Errorf("pie adj %v", got)
	}
	n.shape.typ = "roundRect"
	n.shape.adj = []adjust{{1, 0.1}}
	if g := adjustments(n); !near(g[0].val, 10000) {
		t.Errorf("roundRect adj %v", g)
	}
}

// TestCurve checks that a connector of the route curve is a circular arrow
// from its source to its destination, clockwise around the middle of its
// parent, as the arrows of the layout cycle8.
func TestCurve(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="l" for="ch" forName="a" val="100"/><dgm:constr type="t" for="ch" forName="a" val="0"/>` +
		`<dgm:constr type="w" for="ch" forName="a" val="0"/><dgm:constr type="h" for="ch" forName="a" val="0"/>` +
		`<dgm:constr type="l" for="ch" forName="b" val="200"/><dgm:constr type="t" for="ch" forName="b" val="100"/>` +
		`<dgm:constr type="w" for="ch" forName="b" val="0"/><dgm:constr type="h" for="ch" forName="b" val="0"/>` +
		`<dgm:constr type="diam" for="ch" forName="arc" val="200"/><dgm:constr type="h" for="ch" forName="arc" val="20"/>` +
		`</dgm:constrLst><dgm:layoutNode name="a"/><dgm:layoutNode name="b"/>` +
		`<dgm:layoutNode name="arc"><dgm:alg type="conn"><dgm:param type="connRout" val="curve"/><dgm:param type="srcNode" val="a"/>` +
		`<dgm:param type="dstNode" val="b"/></dgm:alg><dgm:shape type="conn"/></dgm:layoutNode>`
	d := layOut(t, body, 200, 200)
	arc := d.named("arc")[0]
	if arc.geom != "circularArrow" {
		t.Fatalf("geometry %q", arc.geom)
	}
	// the arrow starts at the top and ends before the right
	if !near(arc.adj["adj4"], 270*60000) || !(arc.adj["adj3"] > 340*60000 && arc.adj["adj3"] < 360*60000) {
		t.Errorf("angles %v %v", arc.adj["adj4"], arc.adj["adj3"])
	}
	if !near(arc.x+arc.w/2, 100) || !near(arc.y+arc.h/2, 100) || !(arc.w > 200) {
		t.Errorf("box %v,%v %vx%v", arc.x, arc.y, arc.w, arc.h)
	}
}

// TestBulletIndent checks the indent of a bullet, as PowerPoint gives it
// (libreoffice/pptx/tdf93830.pptx, poi/pptx/60810.pptx).
func TestBulletIndent(t *testing.T) {
	for size, want := range map[float64]float64{24: 18, 12: 9, 17: 13.5, 2: 4.5} {
		if got := bulletIndentOf(size); !near(got, want) {
			t.Errorf("indent of %v: %v, want %v", size, got, want)
		}
	}
}

// TestNameGroups checks that the texts of one layout node take the same
// size without a constraint equ, as PowerPoint draws the texts txTwo of the
// layout hierarchy4 of poi/pptx/custom-geometry.pptx.
func TestNameGroups(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="100"/><dgm:constr type="h" for="ch" forName="node" val="40"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="desOrSelf" ptType="node"/>` +
		`<dgm:constrLst><dgm:constr type="primFontSz" val="65"/></dgm:constrLst><dgm:ruleLst><dgm:rule type="primFontSz" val="5"/></dgm:ruleLst></dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 200, 40, dataItem{"a much longer text", -1}, dataItem{"b", -1})
	nodes := d.named("node")
	a, b := d.text[nodes[0]], d.text[nodes[1]]
	if a == nil || b == nil {
		t.Fatal("no text")
	}
	if !near(a.paras[0].size, b.paras[0].size) || a.paras[0].size >= 65 {
		t.Errorf("sizes %v and %v, want the same size below 65", a.paras[0].size, b.paras[0].size)
	}
}

// TestMissingRef checks that a reference to a layout node that the tree
// lacks takes the value that the constraint of its owner gives that node,
// as PowerPoint keeps sibSpaceTwo of the layout hierarchy4 at half of the
// missing sibSpaceOne of poi/pptx/custom-geometry.pptx.
func TestMissingRef(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="node" val="20"/><dgm:constr type="h" for="ch" forName="node" val="20"/>` +
		`<dgm:constr type="w" for="ch" forName="gone" val="30"/>` +
		`<dgm:constr type="w" for="ch" forName="space" refType="w" refFor="ch" refForName="gone" fact="0.5"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode>` +
		`<dgm:forEach axis="followSib" ptType="sibTrans" cnt="1"><dgm:layoutNode name="space"><dgm:alg type="sp"/></dgm:layoutNode></dgm:forEach></dgm:forEach>`
	d := layOut(t, body, 100, 20, dataItem{"a", -1}, dataItem{"b", -1})
	spaces := d.named("space")
	if len(spaces) == 0 || !near(spaces[0].w, 15) {
		t.Fatalf("spaces %v", spaces)
	}
	checkBox(t, d.named("node")[1], 35, 0, 20, 20)
}

// TestLinColumn checks that a line inside a line takes the size of its
// children along its own line, with their custom sizes, as the branches of
// the layout hierarchy4 of poi/pptx/custom-geometry.pptx do.
func TestLinColumn(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="col" val="50"/>` +
		`<dgm:constr type="w" for="des" forName="node" val="50"/><dgm:constr type="h" for="des" forName="node" val="40"/></dgm:constrLst>` +
		`<dgm:layoutNode name="col"><dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode></dgm:forEach></dgm:layoutNode>`
	d := layOut(t, body, 100, 200, dataItem{"a", -1}, dataItem{"b", -1})
	checkBox(t, d.named("col")[0], 0, 60, 50, 80)
	data := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pn" type="pres"><dgm:prSet presAssocID="n0" presName="node" custScaleY="50000"/></dgm:pt></dgm:ptLst>`, 1)
	d = layOutData(t, body, data, 100, 200)
	checkBox(t, d.named("col")[0], 0, 70, 50, 60)
}

// TestLinFillContent checks that a line takes the part of a column across
// it that its nodes of custom sizes fill, as the layout hierarchy4 does.
func TestLinFillContent(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="des" forName="node" val="50"/>` +
		`<dgm:constr type="h" for="des" forName="node" val="40"/></dgm:constrLst>` +
		`<dgm:layoutNode name="row"><dgm:alg type="lin"/>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="cell"><dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg>` +
		`<dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode></dgm:layoutNode></dgm:forEach></dgm:layoutNode>` +
		`<dgm:layoutNode name="end"><dgm:shape type="rect"/></dgm:layoutNode>`
	data := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pn" type="pres"><dgm:prSet presAssocID="n0" presName="node" custScaleX="50000"/></dgm:pt></dgm:ptLst>`, 1)
	d := layOutData(t, body, data, 300, 200)
	// the first column is as wide as its node, which the user made half
	// as wide, so the row takes 25 and 50 along the line
	checkBox(t, d.named("row")[0], 0, 80, 75, 40)
	checkBox(t, d.named("end")[0], 75, 0, 225, 200)
}

// TestCustomAngle checks that custAng turns a shape on top of the turn of
// its layout node, and turns the text that the shape writes apart, as the
// drawing of PowerPoint of poi/pptx/smartart-rotated-text.pptx does.
func TestCustomAngle(t *testing.T) {
	layout := `<dgm:layoutDef ` + dgmNS + `><dgm:layoutNode name="diagram"><dgm:alg type="lin"/>` +
		`<dgm:constrLst><dgm:constr type="w" for="ch" forName="node" refType="w"/><dgm:constr type="h" for="ch" forName="node" refType="h"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="hexagon" rot="90"/>` +
		`<dgm:presOf axis="desOrSelf" ptType="node"/></dgm:layoutNode></dgm:forEach></dgm:layoutNode></dgm:layoutDef>`
	data := strings.Replace(dataXML(dataItem{"a", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pn" type="pres"><dgm:prSet presAssocID="n0" presName="node" custAng="19120877"/></dgm:pt></dgm:ptLst>`, 1)
	out, ok := Drawing(Parts{Data: root(t, data), Layout: root(t, layout)}, Options{Width: 200, Height: 100})
	if !ok {
		t.Fatal("no drawing")
	}
	for _, s := range []string{`<a:xfrm rot="2920877">`, `<a:xfrm rot="19120877">`} {
		if !strings.Contains(out, s) {
			t.Errorf("no %s in %s", s, out)
		}
	}
}

// TestCompositeGrow checks the rows of the layout vList3, as PowerPoint
// draws them: a row grows to hold the text that the user made taller, and
// the rows share the room that the space between them leaves. The picture
// of a row is as tall as the row and as wide as it is tall, and the
// picture and the text take the middle of the row
// (poi/pptx/ae-ac-uaeu-faculty-nafaachbili-geom-lec1.pptx).
func TestCompositeGrow(t *testing.T) {
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="row" refType="w"/><dgm:constr type="h" for="ch" forName="row" refType="h"/>` +
		`<dgm:constr type="h" for="ch" forName="sp" val="10"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="row"><dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="img" refType="w" fact="0.335"/>` +
		`<dgm:constr type="h" for="ch" forName="img" refType="w" refFor="ch" refForName="img" op="equ"/>` +
		`<dgm:constr type="h" for="ch" forName="img" refType="h" op="lte"/>` +
		`<dgm:constr type="ctrY" for="ch" forName="img" refType="h" fact="0.5"/><dgm:constr type="l" for="ch" forName="img"/>` +
		`<dgm:constr type="w" for="ch" forName="node" refType="w" op="equ" fact="0.665"/>` +
		`<dgm:constr type="h" for="ch" forName="node" refType="h" refFor="ch" refForName="img" op="equ"/>` +
		`<dgm:constr type="ctrY" for="ch" forName="node" refType="h" fact="0.5"/>` +
		`<dgm:constr type="l" for="ch" forName="node" refType="w" refFor="ch" refForName="img" fact="0.5"/></dgm:constrLst>` +
		`<dgm:layoutNode name="img"><dgm:alg type="sp"/><dgm:shape type="ellipse"/></dgm:layoutNode>` +
		`<dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/></dgm:layoutNode></dgm:layoutNode>` +
		`<dgm:forEach axis="followSib" ptType="sibTrans" cnt="1"><dgm:layoutNode name="sp"><dgm:alg type="sp"/></dgm:layoutNode></dgm:forEach></dgm:forEach>`
	data := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pn" type="pres"><dgm:prSet presAssocID="n0" presName="node" custScaleY="200000"/></dgm:pt></dgm:ptLst>`, 1)
	d := layOutData(t, body, data, 300, 200)
	// the line shrinks to 2 rows of 97.56 and a space of 4.88, and then
	// the rows of 2 and 1 times the size share 195.12
	rows, imgs, nodes := d.named("row"), d.named("img"), d.named("node")
	if len(rows) != 2 || len(imgs) != 2 || len(nodes) != 2 {
		t.Fatalf("%d rows, %d pictures and %d texts, want 2 each", len(rows), len(imgs), len(nodes))
	}
	checkBox(t, rows[0], 0, 0, 300, 130.08)
	checkBox(t, rows[1], 0, 134.96, 300, 65.04)
	// the picture and the text, 232.02 wide, take the middle of the row
	checkBox(t, imgs[0], 33.99, 32.52, 65.04, 65.04)
	checkBox(t, nodes[0], 66.51, 0, 199.5, 130.08)
	checkBox(t, imgs[1], 33.99, 134.96, 65.04, 65.04)
	checkBox(t, nodes[1], 66.51, 134.96, 199.5, 65.04)
}

// TestSplitWords checks the places where a line of text can break.
func TestSplitWords(t *testing.T) {
	tests := []struct {
		s    string
		want []string
	}{
		{"one two", []string{"one ", "two"}},
		{"Twenty-one", []string{"Twenty-", "one"}},
		{"-5 and 3-4", []string{"-5 ", "and ", "3-4"}},
		{"a--b", []string{"a--b"}},
	}
	for _, tc := range tests {
		if got := splitWords(tc.s); !slices.Equal(got, tc.want) {
			t.Errorf("splitWords(%q) = %q, want %q", tc.s, got, tc.want)
		}
	}
}

// TestGrowText checks that a text of a row of lin whose rule lets its
// height grow without end grows up from the bottom to hold its text, as
// the layout BarList does, and keeps its size of text.
func TestGrowText(t *testing.T) {
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromL"/><dgm:param type="nodeVertAlign" val="b"/></dgm:alg>` +
		`<dgm:constrLst><dgm:constr type="w" for="ch" ptType="node" refType="w"/><dgm:constr type="h" for="ch" ptType="node" val="20"/>` +
		`<dgm:constr type="primFontSz" for="ch" ptType="node" op="equ" val="20"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="t"><dgm:alg type="tx"/><dgm:shape type="rect"/>` +
		`<dgm:presOf axis="desOrSelf" ptType="node"/>` +
		`<dgm:ruleLst><dgm:rule type="h" val="INF" fact="NaN" max="NaN"/><dgm:rule type="primFontSz" val="5" fact="NaN" max="NaN"/></dgm:ruleLst>` +
		`</dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 200, 200, dataItem{"one two three four five", -1}, dataItem{"six", -1})
	ts := d.named("t")
	if len(ts) != 2 {
		t.Fatalf("%d texts", len(ts))
	}
	a, b := ts[0], ts[1]
	if !near(a.y+a.h, 200) || !near(b.y+b.h, 200) {
		t.Errorf("bottoms %v %v, want 200", a.y+a.h, b.y+b.h)
	}
	if !(a.h > b.h && b.h >= 20) {
		t.Errorf("heights %v %v", a.h, b.h)
	}
	for _, n := range ts {
		if v, _ := d.s.value(n, "primFontSz"); !near(v, 20) {
			t.Errorf("%s: size %v, want 20", n.name, v)
		}
	}
}

// TestRevPosBackward checks that revPos counts the points in the order of
// the data model when the forEach walks them back from the last, as
// PowerPoint gives the box of the layout process4 to the last node (page 28
// of poi/pptx/stress022.pptx).
func TestRevPosBackward(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:forEach axis="ch" ptType="node" st="-1" step="-1">` +
		`<dgm:choose><dgm:if axis="self" func="revPos" op="equ" val="1"><dgm:layoutNode name="last"><dgm:presOf axis="self"/></dgm:layoutNode></dgm:if>` +
		`<dgm:else><dgm:layoutNode name="other"/></dgm:else></dgm:choose></dgm:forEach>`
	d := layOut(t, body, 100, 100, dataItem{"a", -1}, dataItem{"b", -1}, dataItem{"c", -1})
	last := d.named("last")
	if len(last) != 1 || len(d.named("other")) != 2 {
		t.Fatalf("%d nodes last and %d other, want 1 and 2", len(last), len(d.named("other")))
	}
	if got := last[0].pt.id; got != "n2" {
		t.Errorf("the last node is %s, want n2", got)
	}
}

// TestZOrderOffTie checks that a shape that zOrderOff moves onto the place
// of the next shape draws over it.
func TestZOrderOffTie(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" refType="w"/><dgm:constr type="h" for="ch" refType="h"/>` +
		`</dgm:constrLst><dgm:layoutNode name="text"><dgm:alg type="tx"/><dgm:shape type="rect" zOrderOff="1" hideGeom="1"/><dgm:presOf axis="ch" ptType="node"/></dgm:layoutNode>` +
		`<dgm:layoutNode name="back"><dgm:alg type="sp"/><dgm:shape type="ellipse"/></dgm:layoutNode>`
	p := Parts{Data: root(t, dataXML(dataItem{"a", -1})), Layout: root(t, layoutXML(body))}
	s, ok := Drawing(p, Options{Width: 100, Height: 50})
	if !ok {
		t.Fatal("no drawing")
	}
	if i, j := strings.Index(s, `prst="ellipse"`), strings.Index(s, `<a:t>a</a:t>`); i < 0 || j < 0 || j < i {
		t.Errorf("the text draws under the ellipse: %d, %d", j, i)
	}
}

// TestLinMove checks the moves of the nodes of a line: by their own size
// before their custom scale, by the size of their neighbor, and no farther
// than the frame of the diagram, as PowerPoint moves the texts of pages 3
// and 28 of poi/pptx/stress022.pptx.
func TestLinMove(t *testing.T) {
	body := `<dgm:alg type="lin"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="20"/><dgm:constr type="h" for="ch" forName="node" val="20"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:shape type="rect"/></dgm:layoutNode></dgm:forEach>`
	pres := func(attrs ...string) string {
		var sb strings.Builder
		for i, a := range attrs {
			fmt.Fprintf(&sb, `<dgm:pt modelId="pn%d" type="pres"><dgm:prSet presAssocID="n%d" presName="node" %s/></dgm:pt>`, i, i, a)
		}
		return strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}, dataItem{"c", -1}), `</dgm:ptLst>`, sb.String()+`</dgm:ptLst>`, 1)
	}
	// a node twice as wide moves by half of its width and by one width
	// of its neighbor, and the last one moves back by the width of the
	// node before it
	d := layOutData(t, body, pres(`custScaleX="200000" custLinFactX="50000" custLinFactNeighborX="100000"`, ``, `custLinFactNeighborX="-100000" custLinFactNeighborY="50000"`), 100, 20)
	nodes := d.named("node")
	checkBox(t, nodes[0], 30, 0, 40, 20)
	checkBox(t, nodes[1], 40, 0, 20, 20)
	checkBox(t, nodes[2], 40, 0, 20, 20)
	// a move out of the frame stops at its edge
	d = layOutData(t, body, pres(``, ``, `custLinFactX="300000"`), 100, 20)
	checkBox(t, d.named("node")[2], 80, 0, 20, 20)
}

// TestCompositeShrink checks that the rows of a line whose only children
// the user made smaller take the sizes of those children and still fill
// the line, as PowerPoint draws the rows of the layout process4 of page 11
// of poi/pptx/stress022.pptx.
func TestCompositeShrink(t *testing.T) {
	body := `<dgm:alg type="lin"><dgm:param type="linDir" val="fromT"/></dgm:alg><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="row" refType="w"/><dgm:constr type="h" for="ch" forName="row" refType="h"/>` +
		`</dgm:constrLst><dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="row"><dgm:alg type="composite"/><dgm:constrLst>` +
		`<dgm:constr type="w" for="ch" forName="text" refType="w"/><dgm:constr type="h" for="ch" forName="text" refType="h"/></dgm:constrLst>` +
		`<dgm:layoutNode name="text"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="self"/></dgm:layoutNode></dgm:layoutNode></dgm:forEach>`
	data := strings.Replace(dataXML(dataItem{"a", -1}, dataItem{"b", -1}), `</dgm:ptLst>`,
		`<dgm:pt modelId="pa" type="pres"><dgm:prSet presAssocID="n0" presName="text" custScaleY="10000"/></dgm:pt>`+
			`<dgm:pt modelId="pb" type="pres"><dgm:prSet presAssocID="n1" presName="text" custScaleY="30000"/></dgm:pt></dgm:ptLst>`, 1)
	d := layOutData(t, body, data, 100, 200)
	rows, texts := d.named("row"), d.named("text")
	if len(rows) != 2 || len(texts) != 2 {
		t.Fatalf("%d rows and %d texts, want 2 each", len(rows), len(texts))
	}
	checkBox(t, rows[0], 0, 0, 100, 50)
	checkBox(t, rows[1], 0, 50, 100, 150)
	checkBox(t, texts[0], 0, 0, 100, 50)
	checkBox(t, texts[1], 0, 50, 100, 150)
}

// TestParagraphAlign checks that the alignment and the direction of a:pPr
// of the data model win over the alignment of the layout, and that a
// paragraph without them takes the alignment of the layout.
func TestParagraphAlign(t *testing.T) {
	for _, tt := range []struct {
		pPr, want string
	}{
		{`<a:pPr algn="just"/>`, `algn="just"`},
		{`<a:pPr algn="just" rtl="1"/>`, `algn="just" defTabSz="889000" rtl="1"`},
		{`<a:pPr rtl="1"/>`, `algn="ctr" defTabSz="889000" rtl="1"`},
		{`<a:pPr algn="bogus"/>`, `algn="ctr"`},
		{``, `algn="ctr"`},
	} {
		p := root(t, `<a:p xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+tt.pPr+`<a:r><a:t>x</a:t></a:r></a:p>`)
		var w writer
		w.paragraph(para{src: p, size: 20}, "ctr")
		if got := w.sb.String(); !strings.Contains(got, tt.want) {
			t.Errorf("%s: got %s, want %s", tt.pPr, got, tt.want)
		}
	}
}

// TestDefaultMargins checks that a side of a text that no constraint gives
// a margin takes 0.56 of the size of its first paragraph, and that a
// constraint keeps its margin.
func TestDefaultMargins(t *testing.T) {
	body := `<dgm:alg type="composite"/><dgm:constrLst><dgm:constr type="w" for="ch" forName="node" val="400"/><dgm:constr type="h" for="ch" forName="node" val="200"/>` +
		`<dgm:constr type="primFontSz" for="ch" forName="node" op="equ" val="20"/><dgm:constr type="tMarg" for="ch" forName="node" val="3"/></dgm:constrLst>` +
		`<dgm:forEach axis="ch" ptType="node"><dgm:layoutNode name="node"><dgm:alg type="tx"/><dgm:shape type="rect"/><dgm:presOf axis="desOrSelf" ptType="node"/>` +
		`<dgm:ruleLst><dgm:rule type="primFontSz" val="5"/></dgm:ruleLst></dgm:layoutNode></dgm:forEach>`
	d := layOut(t, body, 400, 200, dataItem{"a", -1})
	tb := d.text[d.named("node")[0]]
	if tb == nil || len(tb.paras) == 0 {
		t.Fatal("no text")
	}
	want := defaultMargin * tb.paras[0].size
	if !near(tb.lMarg, want) || !near(tb.rMarg, want) || !near(tb.bMarg, want) {
		t.Errorf("expected the margins %v, got: %v %v %v", want, tb.lMarg, tb.rMarg, tb.bMarg)
	}
	if !near(tb.tMarg, 3) {
		t.Errorf("expected the top margin 3, got: %v", tb.tMarg)
	}
}
