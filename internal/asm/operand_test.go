package asm

import "testing"

// assembleBytes assembles src with a fresh Assembler and returns the
// resulting P0-region bytes, failing the test on any error.
func assembleBytes(t *testing.T, src string) []byte {
	t.Helper()

	a := New(true)

	out, err := a.Assemble(src)
	if err != nil {
		t.Fatalf("assemble %q: %v", src, err)
	}

	return out
}

// assembleBytesAt is assembleBytes, but at a chosen origin — needed for
// round-tripping a disassembled PC-relative branch/displacement operand,
// whose encoding depends on the address it's assembled at.
func assembleBytesAt(t *testing.T, origin uint32, src string) []byte {
	t.Helper()

	a := New(true)
	a.SetOrigin(origin)

	out, err := a.Assemble(src)
	if err != nil {
		t.Fatalf("assemble %q at %#x: %v", src, origin, err)
	}

	return out
}

func requireBytes(t *testing.T, got []byte, want ...byte) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %d bytes % X, want %d bytes % X", len(got), got, len(want), want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("byte %d = %#02X, want %#02X (got % X, want % X)", i, got[i], want[i], got, want)
		}
	}
}

// TestAddressingModes hand-verifies one instruction's encoding per VAX
// addressing mode against the ISA manual's mode-byte layout (mode nibble
// 0-F in the high bits, register number in the low 4 bits, following data
// per mode) — the docs/planning/PHASE-11 - ASM and DISASM.md-mandated
// cross-check, done here per addressing mode rather than only against the named
// small fixtures.
func TestAddressingModes(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []byte
	}{
		{"register direct", "CLRL R3", []byte{0xD4, 0x53}},
		{"register deferred", "CLRL (R3)", []byte{0xD4, 0x63}},
		{"autodecrement", "CLRL -(R3)", []byte{0xD4, 0x73}},
		{"autoincrement", "CLRL (R3)+", []byte{0xD4, 0x83}},
		{"autoincrement deferred", "CLRL @(R3)+", []byte{0xD4, 0x93}},
		{"the '@(Rn)' zero-byte-disp-deferred quirk", "CLRL @(R3)", []byte{0xD4, 0xB3, 0x00}},
		{"byte displacement", "CLRL B^^X7F(R3)", []byte{0xD4, 0xA3, 0x7F}},
		{"byte displacement deferred", "CLRL @B^^X7F(R3)", []byte{0xD4, 0xB3, 0x7F}},
		{"word displacement", "CLRL W^^X1234(R3)", []byte{0xD4, 0xC3, 0x34, 0x12}},
		{"word displacement deferred", "CLRL @W^^X1234(R3)", []byte{0xD4, 0xD3, 0x34, 0x12}},
		{"long displacement", "CLRL L^^X89ABCDEF(R3)", []byte{0xD4, 0xE3, 0xEF, 0xCD, 0xAB, 0x89}},
		{"long displacement deferred", "CLRL @L^^X89ABCDEF(R3)", []byte{0xD4, 0xF3, 0xEF, 0xCD, 0xAB, 0x89}},
		{"immediate", "PUSHL I^#^X12345678", []byte{0xDD, 0x8F, 0x78, 0x56, 0x34, 0x12}},
		{"absolute", "CLRL @#^X12345678", []byte{0xD4, 0x9F, 0x78, 0x56, 0x34, 0x12}},
		{"short literal", "MOVL #5,R0", []byte{0xD0, 0x05, 0x50}},
		{"literal too big becomes immediate", "MOVL #256,R0", []byte{0xD0, 0x8F, 0x00, 0x01, 0x00, 0x00, 0x50}},
		{"explicit short literal", "MOVL S^#5,R0", []byte{0xD0, 0x05, 0x50}},
		{"explicit immediate", "MOVL I^#5,R0", []byte{0xD0, 0x8F, 0x05, 0x00, 0x00, 0x00, 0x50}},
		{"indexed", "CLRL 4(R2)[R3]", []byte{0xD4, 0x43, 0xA2, 0x04}},
		{"forward bare symbol is long relative", "CLRL FOO\nFOO: .LONG 0", []byte{0xD4, 0xEF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"backward bare symbol is byte relative", "FOO: .LONG 0\nCLRL FOO", []byte{0x00, 0x00, 0x00, 0x00, 0xD4, 0xAF, 0xF9}},
		{"backward bare symbol out of byte range is word relative", "FOO: .BLKB 512\nCLRL FOO", append(make([]byte, 0x200), 0xD4, 0xCF, 0xFC, 0xFD)},
		{"forward relative deferred", "JMP @FOO\nFOO: .LONG 0", []byte{0x17, 0xFF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"backward relative deferred", "FOO: .LONG 0\nJMP @FOO", []byte{0x00, 0x00, 0x00, 0x00, 0x17, 0xBF, 0xF9}},
		{"bare displacement picks byte", "CLRL 4(R2)", []byte{0xD4, 0xA2, 0x04}},
		{"bare negative displacement", "CLRL -4(FP)", []byte{0xD4, 0xAD, 0xFC}},
		{"bare displacement picks word", "CLRL ^X1234(R2)", []byte{0xD4, 0xC2, 0x34, 0x12}},
		{"bare displacement picks long", "CLRL ^X12345678(R2)", []byte{0xD4, 0xE2, 0x78, 0x56, 0x34, 0x12}},
		{"bare displacement deferred", "CLRL @4(R2)", []byte{0xD4, 0xB2, 0x04}},
		{"forward displacement is the raw value", "CLRL OFF(R2)\nOFF=8", []byte{0xD4, 0xE2, 0x08, 0x00, 0x00, 0x00}},
		{"B^ relative", "FOO: .BYTE 0\nCLRL B^FOO", []byte{0x00, 0xD4, 0xAF, 0xFC}},
		{"W^ relative forward", "CLRL W^FOO\nFOO: .BYTE 0", []byte{0xD4, 0xCF, 0x00, 0x00, 0x00}},
		{"L^ relative deferred forward", "CLRL @L^FOO\nFOO: .BYTE 0", []byte{0xD4, 0xFF, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"B^ forward displacement is the raw value", "CLRL B^OFF(R2)\nOFF=8", []byte{0xD4, 0xA2, 0x08}},
		{"B^ unsigned displacement", "CLRL B^^X0FF(R2)", []byte{0xD4, 0xA2, 0xFF}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := assembleBytes(t, tc.src)
			requireBytes(t, got, tc.want...)
		})
	}
}

// TestIndexedModeFollowedByAnotherOperand hand-verifies a regression this
// project's own Phase 12 integration testing found: assembleOperandRec's
// index-prefix lookahead (an operand written as "BASE[Rx]") writes the
// index byte, then recurses to parse BASE alone -- but several BASE-mode
// branches (register deferred, "(Rn)", among them) returned as soon as the
// base itself was consumed, without checking for and skipping the trailing
// "[Rx]" text still sitting in the cursor. For a single-operand instruction
// (TestAddressingModes' own "indexed" case, CLRL 4(R2)[R3]) there's nothing
// after to corrupt, so this was invisible; internal/bootdata/files/kernel.asm's own
// EXE$DISPATCH ("movl (r3)[r2], r0", a real, working microkernel routine)
// is a genuine multi-operand instance that surfaced it: the leftover
// "[r2]" text got reinterpreted as the start of the destination operand,
// corrupting the whole instruction's encoding.
func TestIndexedModeFollowedByAnotherOperand(t *testing.T) {
	got := assembleBytes(t, "MOVL (R3)[R2], R0")
	requireBytes(t, got, 0xD0, 0x42, 0x63, 0x50)
}

// TestInsv hand-verifies insv.asm's own instructions byte-for-byte against
// the ISA manual, as docs/planning/PHASE-11 - ASM and DISASM.md calls for by
// name.
func TestInsv(t *testing.T) {
	// movl #^x14, r0 ; insv #^x0d, r0, #3, @#bits ; ret
	// "^X14" is 20 and "^X0D" is 13 -- both small enough to encode as
	// short literals rather than I^# immediates.
	got := assembleBytes(t, "MOVL #^X14, R0\nINSV #^X0D, R0, #3, @#BITS\nRET\nBITS: .LONG 0\n.LONG 0\n")

	want := []byte{
		0xD0, 0x14, 0x50, // MOVL S^#20, R0
		0xF0,                         // INSV
		0x0D,                         // #^X0D -> 13 -> short literal 0x0D
		0x50,                         // R0
		0x03,                         // #3 -> short literal 0x03
		0x9F, 0x0D, 0x02, 0x00, 0x00, // @#BITS (BITS = 0x20D, forward ref resolved)
		0x04,                   // RET
		0, 0, 0, 0, 0, 0, 0, 0, // BITS: .LONG 0 / .LONG 0
	}
	requireBytes(t, got, want...)
}

// TestMovc3Prologue hand-verifies movc3.asm's .ENTRY mask and MOVAL/MOVC3
// instructions, up to (but not including) the forward-referenced SRC/DST
// addresses, matching docs/planning/PHASE-11 - ASM and DISASM.md's call to
// hand-verify movc3.asm.
func TestMovc3Prologue(t *testing.T) {
	src := "\t.entry\tmain, ^m<r2,r3,r4,r5>\n\n\tmoval\t@#src, r1\n\tmovc3\t#5,(r1),(r3)\n\tmovl\t#1, r0\n\tret\n\nsrc:\t.ascii \"x\"\n\n\t.end\tmain\n"
	got := assembleBytes(t, src)

	want := []byte{
		0x3C, 0x00, // .ENTRY mask: R2,R3,R4,R5 = bits 2-5 = 0x3C
		0xDE, 0x9F, 0x11, 0x02, 0x00, 0x00, 0x51, // MOVAL @#SRC,R1 (SRC = 0x211)
		0x28, 0x05, 0x61, 0x63, // MOVC3 #5,(R1),(R3)
		0xD0, 0x01, 0x50, // MOVL #1,R0
		0x04, // RET
		'x',  // SRC: .ASCII "x"
	}
	requireBytes(t, got, want...)
}

func TestOperandCommentsStripped(t *testing.T) {
	got := assembleBytes(t, "CLRL R0 ; comment\n")
	requireBytes(t, got, 0xD4, 0x50)
}

// TestCharacterConstantOperand assembles operands whose character
// constants hold characters that are operand syntax elsewhere: the "["
// of #^A/[/ starts no index, and the "," of #^A/,/ ends no operand. The
// bytes were worked by hand: CMPB is 91, MOVB is 90, R0 is 50; a literal
// of 63 or less is the short literal itself, a larger one is immediate
// mode (8F) and the byte.
func TestCharacterConstantOperand(t *testing.T) {
	cases := []struct {
		src  string
		want []byte
	}{
		{"CMPB R0,#^A/[/", []byte{0x91, 0x50, 0x8F, 0x5B}},
		{"CMPB R0,#^A/]/", []byte{0x91, 0x50, 0x8F, 0x5D}},
		{"CMPB R0,#^A/,/", []byte{0x91, 0x50, 0x2C}},
		{"CMPB #^A/,/,R0", []byte{0x91, 0x2C, 0x50}},
		// An index after a constant is still an index: (R1)[R2] is 42 61.
		{"MOVB #^A/[/,(R1)[R2]", []byte{0x90, 0x8F, 0x5B, 0x42, 0x61}},
		{"MOVB (R1)[R2],R0", []byte{0x90, 0x42, 0x61, 0x50}},
	}

	for _, tc := range cases {
		t.Run(tc.src, func(t *testing.T) {
			requireBytes(t, assembleBytes(t, tc.src), tc.want...)
		})
	}
}
