package msxls

import (
	"encoding/hex"
	"testing"
)

// TestExprText checks the text of the formulas of conditional formats,
// from the tokens that Excel writes, for ranges that start at C3.
func TestExprText(t *testing.T) {
	for _, test := range []struct {
		rgce string
		exp  string
	}{
		// MOD(ROW(),2)=1
		{"420008001e02004127001e01000b", "(MOD(ROW(),2)=1)"},
		// NOT(ISERROR(SEARCH("Grain",C3))), with a PtgRefN
		{"170500477261696e4c000000c042025200410300412600", `NOT(ISERROR(SEARCH("Grain",C3)))`},
		// C3<=$F3*0.2
		{"4c000000c04c000005801f9a9999999999c93f050a", "(C3<=($F3*0.2))"},
		// WEEKDAY(B$3)=1, with an offset of -1 column and the row 3
		{"6c0200ff40620146001e01000b", "(WEEKDAY(B$3)=1)"},
		// AND(C3:J3), with a PtgAreaN
		{"2d0000000000c007c042012400", "AND(C3:J3)"},
		// COUNT($C$4:$C$25)*20%, with a PtgAttr of space
		{"250300180002000200" + "19400001" + "42010000" + "1e1400" + "1405", "(COUNT($C$4:$C$25)*(20%))"},
		// a quote in a text, and a sum of PtgAttr
		{"170300612262" + "4c000000c0" + "191000000b", `("a""b"=SUM(C3))`},
	} {
		b, err := hex.DecodeString(test.rgce)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := exprText(b, 2, 2)
		if !ok || got != test.exp {
			t.Errorf("%s: expected %q, got %q %t", test.rgce, test.exp, got, ok)
		}
	}
	for _, rgce := range []string{
		"",
		// TODAY, a volatile function
		"1901000041dd00",
		// a reference to another sheet
		"3b0000ffff010004c004c019100000",
		// a reference before the first row
		"4cfdff00c0",
		// too few arguments
		"0b",
		// two values
		"1e01001e0100",
		// a cut token
		"1f0000",
	} {
		b, err := hex.DecodeString(rgce)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := exprText(b, 2, 2); ok {
			t.Errorf("%s: expected no text, got %q", rgce, got)
		}
	}
}

// FuzzExprText checks that exprText reads any tokens within its limits.
func FuzzExprText(f *testing.F) {
	f.Add([]byte{0x42, 0x00, 0x08, 0x00, 0x1e, 0x02, 0x00, 0x41, 0x27, 0x00})
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, ok := exprText(b, 3, 4); ok && len(s) > 2*maxExprText {
			t.Errorf("text of %d bytes", len(s))
		}
	})
}
