package sheet

import (
	"image/color"
	"strings"
	"testing"
)

// TestExpr checks the formulas of the rules of the kind expression, for
// the cells of a sheet, relative to the cell B2.
func TestExpr(t *testing.T) {
	sh := &Sheet{Rows: []Row{
		{Index: 1, Cells: []Cell{
			{Col: 0, Text: "Grain"},
			{Col: 1, Kind: KindNumber, Value: 5, Text: "5"},
			{Col: 2, Kind: KindNumber, Value: 45000, Text: "3/15/2023"},
			{Col: 3, Kind: KindBool, Text: "TRUE"},
		}},
		{Index: 2, Cells: []Cell{
			{Col: 0, Text: " "},
			{Col: 1, Kind: KindNumber, Value: 7, Text: "7"},
			{Col: 3, Kind: KindBool, Text: "FALSE"},
		}},
	}}
	for _, test := range []struct {
		formula  string
		row, col int
		exp      bool
	}{
		{"MOD(ROW(),2)=0", 1, 1, true},
		{"MOD(ROW(),2)=0", 2, 1, false},
		{"=B2>4", 1, 1, true},
		{"B2>6", 2, 1, true},
		{"$B$2>6", 2, 1, false},
		{`AND($A2="grain",B2<500)`, 1, 1, true},
		{`AND($A2="grain",B2<500)`, 2, 1, false},
		{`AND(A3=" ",LEN(A2)>1)`, 1, 1, true},
		{"MONTH(C2)=3", 1, 1, true},
		{"YEAR(C2)=2023", 1, 1, true},
		{"AND(D2:D2)", 1, 1, true},
		{"AND(D2:D3)", 1, 1, false},
		{"OR(D2:D3)", 1, 1, true},
		{"SUM(B2:B3)=12", 1, 1, true},
		{"ISBLANK(E2)", 1, 1, true},
		{"E2=0", 1, 1, true},
		{`E2=""`, 1, 1, true},
		{"-2^2=4", 1, 1, true},
		{"50%=0.5", 1, 1, true},
		{`"a"&1="a1"`, 1, 1, true},
		{"IF(B2>1,TRUE,FALSE)", 1, 1, true},
		{`"b">5`, 1, 1, true},
		{"1/0", 1, 1, false},
		{"NOT(B2)", 1, 1, false},
		{`NOT(ISERROR(SEARCH("rai",A2)))`, 1, 1, true},
		{`NOT(ISERROR(SEARCH("rai",A2)))`, 2, 1, false},
		{`SEARCH("G?a*n",A2)=1`, 1, 1, true},
		{`SEARCH("a*x",A2)`, 1, 1, false},
		{`SEARCH("~*","a*b")=2`, 1, 1, true},
		{`SEARCH("b","abcb",3)=4`, 1, 1, true},
		{`FIND("g",A2)`, 1, 1, false},
		{`FIND("G",A2)=1`, 1, 1, true},
		{`FIND("a","abc",9)`, 1, 1, false},
	} {
		e, ok := ParseExpr(test.formula, 1, 1)
		if !ok {
			t.Errorf("expected %q to parse", test.formula)
			continue
		}
		if got := newExprEval(sh).truth(e, test.row, test.col); got != test.exp {
			t.Errorf("expected %v for %q at row %d col %d, got: %v", test.exp, test.formula, test.row, test.col, got)
		}
	}
	for _, f := range []string{"", "TODAY()", "Sheet2!A1>1", "MyName>1", "SUM(", `"open`, "A1:", strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100)} {
		if _, ok := ParseExpr(f, 0, 0); ok {
			t.Errorf("expected %q not to parse", f)
		}
	}
}

// TestExprRule checks that a rule of the kind expression fills the cells
// of its range, the empty ones too.
func TestExprRule(t *testing.T) {
	e, ok := ParseExpr("MOD(ROW(),2)=1", 0, 0)
	if !ok {
		t.Fatal("expected the formula to parse")
	}
	diff := &Diff{Fill: color.NRGBA{R: 255, A: 255}}
	sh := &Sheet{
		Rows: []Row{{Index: 0, Cells: []Cell{{Col: 0, Text: "a"}}}, {Index: 1, Cells: []Cell{{Col: 0, Text: "b"}}}},
		CondFormats: []CondFormat{{
			Ranges: []Range{{Row0: 0, Col0: 0, Row1: 2, Col1: 1}},
			Rules:  []CondRule{{Kind: "expression", Expr: e, Diff: diff}},
		}},
	}
	res := sh.evalCond()
	for _, key := range [][2]int{{0, 0}, {0, 1}, {2, 0}} {
		if r := res[key]; r == nil || len(r.diffs) != 1 {
			t.Errorf("expected the rule on the cell %v", key)
		}
	}
	if r := res[[2]int{1, 0}]; r != nil {
		t.Error("expected no rule on the cell of the row 2")
	}
}
