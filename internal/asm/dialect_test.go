package asm

import (
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

func macroAssembler() *Assembler {
	a := New(true)
	a.SetDialect(DialectMACRO)

	return a
}

func TestDialectDefaultsToConsole(t *testing.T) {
	if d := New(true).Dialect(); d != DialectConsole {
		t.Fatalf("Dialect() = %v, want DialectConsole", d)
	}
}

// TestMACRODialectRejectsConsoleDirectives checks that every directive the
// table marks console-only is an error in the MACRO dialect, and still
// assembles (or at least isn't rejected as non-MACRO) in the console one.
func TestMACRODialectRejectsConsoleDirectives(t *testing.T) {
	for name, d := range directives {
		if d.dialects.has(DialectMACRO) {
			continue
		}

		t.Run(name, func(t *testing.T) {
			_, err := macroAssembler().Assemble("." + name + " 4")
			requireCode(t, err, vmserrors.GOVAX_NOTMACRO)
		})
	}
}

func TestMACRODialectAcceptsSharedDirectives(t *testing.T) {
	a := macroAssembler()

	out, err := a.Assemble(`.ENTRY MAIN,^M<R2>
	.BYTE 1,2
	.WORD 3
	.LONG 4
	.ASCII /AB/
	.BLKB 2
	.IF EQ,0
	.BYTE 5
	.ENDC
	.IIF NE,0, .BYTE 6
	RET
	.END MAIN`)
	if err != nil {
		t.Fatal(err)
	}

	requireBytes(t, out,
		0x04, 0x00, // entry mask
		0x01, 0x02, // .BYTE
		0x03, 0x00, // .WORD
		0x04, 0x00, 0x00, 0x00, // .LONG
		'A', 'B', // .ASCII
		0x00, 0x00, // .BLKB
		0x05, // .IF EQ,0
		0x04, // RET
	)
}

// TestMACRODialectNeedsDot checks that MACRO-32 directives need their
// leading ".": without one, JEQL is an unknown instruction, not the
// console's long-jump alias, and BYTE is a symbol, not a directive.
func TestMACRODialectNeedsDot(t *testing.T) {
	_, err := macroAssembler().Assemble("JEQL 0")
	requireCode(t, err, vmserrors.GOVAX_BADOPCODE)

	_, err = macroAssembler().Assemble("BYTE 1")
	requireCode(t, err, vmserrors.GOVAX_BADOPCODE)

	// The console dialect still takes both without a dot.
	requireBytes(t, assembleBytes(t, "BYTE 1"), 0x01)
}

func TestConsoleDialectAcceptsConsoleDirectives(t *testing.T) {
	a := New(true)
	a.SetMicrokernel(true)

	if _, err := a.Assemble(".REGION S0\n.BYTE 7\n.REGION P0\n.BASE 300\n.BYTE 8"); err != nil {
		t.Fatal(err)
	}

	if got := a.ByteAt(a.S0Origin()); got != 7 {
		t.Errorf("S0 byte = %d, want 7", got)
	}

	if got := a.ByteAt(300); got != 8 {
		t.Errorf("byte at 300 = %d, want 8", got)
	}

	if got := a.S0End(); got != a.S0Origin()+1 {
		t.Errorf("S0End() = %#x, want %#x", got, a.S0Origin()+1)
	}

	if got := a.Deposit(); got != 301 {
		t.Errorf("Deposit() = %d, want 301", got)
	}
}

// TestMACRODialectParenthesisIsIllegalExpression checks that MACRO-32's
// expressions group only with angle brackets: VAX MACRO rejected
// "#<4*(1+2)>" with "%MACRO-E-ILLEXPR, Illegal expression" (the Phase 35
// probe's VMS run). The console dialect still groups with parentheses, as
// the reference tool did, and both take nested angle brackets.
func TestMACRODialectParenthesisIsIllegalExpression(t *testing.T) {
	_, err := macroAssembler().Assemble("\tMOVL\t#<4*(1+2)>,R0\n")
	requireCode(t, err, vmserrors.GOVAX_ILLEXPR)

	out, err := macroAssembler().Assemble("\tMOVL\t#<4*<1+2>>,R0\n")
	if err != nil {
		t.Fatal(err)
	}

	requireBytes(t, out, 0xD0, 12, 0x50) // MOVL S^#12,R0

	out, err = New(true).Assemble("\tMOVL\t#<4*(1+2)>,R0\n")
	if err != nil {
		t.Fatal(err)
	}

	requireBytes(t, out, 0xD0, 12, 0x50)
}

// TestMACROZeroDisplacement: in the MACRO dialect, a known displacement
// of 0 whose size isn't given is register deferred mode, as real MACRO
// assembles FAB$B_BID(R2) (VMS 7.1's object for testdata/lib58); B^0
// keeps its byte displacement, and so does @0(Rn), and the console
// dialect is unchanged.
func TestMACROZeroDisplacement(t *testing.T) {
	cases := []struct {
		name  string
		macro bool
		src   string
		want  []byte
	}{
		{"a symbol of 0", true, "OFF=0\n\tCLRL\tOFF(R2)", []byte{0xD4, 0x62}},
		{"a literal 0", true, "CLRL\t0(R2)", []byte{0xD4, 0x62}},
		{"B^0", true, "CLRL\tB^0(R2)", []byte{0xD4, 0xA2, 0x00}},
		{"deferred", true, "CLRL\t@0(R2)", []byte{0xD4, 0xB2, 0x00}},
		{"a displacement of 4", true, "CLRL\t4(R2)", []byte{0xD4, 0xA2, 0x04}},
		{"the console dialect", false, "CLRL 0(R2)", []byte{0xD4, 0xA2, 0x00}},
	}

	for _, c := range cases {
		a := New(true)
		if c.macro {
			a = macroAssembler()
		}

		out, err := a.Assemble(c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if string(out) != string(c.want) {
			t.Errorf("%s: % X, want % X", c.name, out, c.want)
		}
	}
}
