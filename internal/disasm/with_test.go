package disasm

import (
	"testing"

	"github.com/tucats/govax/internal/cpu"
)

// TestDisassembleWith decodes DIVF3 (^X47) by a program's own definition,
// three longwords (read, read, write), as LIB$DECODE_FAULT's
// instruction-definitions give it, and a two-byte opcode with a branch.
func TestDisassembleWith(t *testing.T) {
	t.Parallel()

	// DIVF3 #1, R2, (R3)+
	code := SliceReader{0x47, 0x01, 0x52, 0x83}
	specs := []OperandSpec{
		{cpu.AccessRead, cpu.DataLongword},
		{cpu.AccessRead, cpu.DataLongword},
		{cpu.AccessWrite, cpu.DataLongword},
	}

	dec, err := DisassembleWith(code, 0, "X", specs)
	if err != nil {
		t.Fatal(err)
	}

	if dec.Length != 4 || len(dec.Operands) != 3 {
		t.Fatalf("length %d, %d operands", dec.Length, len(dec.Operands))
	}

	if op := dec.Operands[2]; op.Mode != ModeAutoincrement || op.Size != 4 || op.Type != cpu.DataLongword {
		t.Errorf("third operand %+v", op)
	}

	// ^XFD ^X31 with a word branch: the displacement counts from the
	// instruction's end.
	code = SliceReader{0xFD, 0x31, 0x10, 0x00}

	dec, err = DisassembleWith(code, 0, "Y", []OperandSpec{{cpu.AccessBranch, cpu.DataWord}})
	if err != nil {
		t.Fatal(err)
	}

	if dec.Length != 4 || dec.Operands[0].Target != 0x14 {
		t.Errorf("length %d, target %X", dec.Length, dec.Operands[0].Target)
	}
}
