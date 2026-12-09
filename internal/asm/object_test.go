package asm

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/vmserrors"
)

// objectDump assembles src in the MACRO dialect, builds its object, checks
// that the object encodes, decodes, and passes Check, and returns its dump
// without the headers (everything before the first GSD record).
func objectDump(t *testing.T, src string) string {
	t.Helper()

	a := macroAssemble(t, src)

	m, err := a.Object(ObjectOptions{Created: time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := obj.Encode(m)
	if err != nil {
		t.Fatal(err)
	}

	back, err := obj.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}

	if problems := obj.Check(back); len(problems) > 0 {
		t.Fatalf("Check: %v", problems)
	}

	text := dumpText(t, back)

	return text[strings.Index(text, "GSD"):]
}

// requireDump checks that dump holds each of want's lines, in order,
// ignoring leading blanks and record numbers.
func requireDump(t *testing.T, dump string, want ...string) {
	t.Helper()

	splits := strings.Split(dump, "\n")
	lines := make([]string, len(splits))

	for _, line := range splits {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, ". "); i > 0 && strings.Trim(line[:i], "0123456789") == "" {
			line = line[i+2:]
		}

		lines = append(lines, line)
	}

	i := 0

	for _, line := range lines {
		if i < len(want) && line == want[i] {
			i++
		}
	}

	if i < len(want) {
		t.Fatalf("dump has no %q after the lines before it:\n%s", want[i], dump)
	}
}

func TestObjectHeaders(t *testing.T) {
	a := macroAssemble(t, ".TITLE HELLO Says hello\n.IDENT /X-1/")

	m, err := a.Object(ObjectOptions{Created: time.Date(2026, 9, 29, 12, 34, 0, 0, time.UTC), Source: "MACRO HELLO"})
	if err != nil {
		t.Fatal(err)
	}

	dump := dumpText(t, m)
	requireDump(t, dump,
		`HDR MHD: module "HELLO", version "X-1"`,
		`created "29-SEP-2026 12:34", structure level 0, maximum record size 512`,
		`HDR LNM: "GOVAX MACRO"`,
		`HDR SRC: "MACRO HELLO"`,
		`HDR TTL: "Says hello"`,
		"EOM: severity SUCCESS")

	if strings.Contains(dump, "transfer") {
		t.Error("a transfer address without .END naming one")
	}
}

// TestObjectGlobals checks the first GSD record: every global symbol but
// the entry points, sorted, with a definition's psect and value, a weak
// symbol's flag, and REL on every reference.
func TestObjectGlobals(t *testing.T) {
	requireDump(t, objectDump(t, `.WEAK MAYBE, SOFT
LIMIT == 100
.PSECT DATA
SOFT::	.LONG EXT, MAYBE
.PSECT CODE
.ENTRY MAIN, ^M<R2>
RET`),
		`SYM "EXT" (reference), REL`,
		`SYM "LIMIT" = 0x64, DEF`,
		`SYM "MAYBE" (reference), WEAK,REL`,
		`SYM "SOFT" = 0x0 in psect 1, WEAK,DEF,REL`,
		`PSC 0: ".  ABS  .", alignment BYTE, NOPIC,CON,ABS,LCL,NOSHR,NOEXE,NORD,NOWRT,NOVEC, 0 bytes`,
		`EPM "MAIN" = 0x0 in psect 2, DEF,REL, mask 0x0004`,
		"EOM: severity SUCCESS")
}

// TestObjectPsectReentry checks going back to a psect already defined:
// the location is set to where it left off, in the same record, as real
// MACRO writes it (psects.obj).
func TestObjectPsectReentry(t *testing.T) {
	requireDump(t, objectDump(t, `.PSECT A
.BYTE 1
.PSECT B
.BYTE 2
.PSECT A
.BYTE 3`),
		`PSC 1: "A", alignment BYTE, NOPIC,CON,REL,LCL,NOSHR,EXE,RD,WRT,NOVEC, 2 bytes`,
		"STA_PB psect 1 offset 0x0", "CTL_SETRB", "STO_IMM 1 bytes: 01",
		`PSC 2: "B", alignment BYTE, NOPIC,CON,REL,LCL,NOSHR,EXE,RD,WRT,NOVEC, 1 bytes`,
		"STA_PB psect 2 offset 0x0", "CTL_SETRB", "STO_IMM 1 bytes: 02",
		"STA_PB psect 1 offset 0x1", "CTL_SETRB", "STO_IMM 1 bytes: 03",
		"EOM: severity SUCCESS")

	if strings.Count(objectDump(t, ".PSECT A\n.BYTE 1\n.PSECT B\n.BYTE 2\n.PSECT A\n.BYTE 3"), "TIR") != 3 {
		t.Error("going back to a psect started a new TIR record")
	}
}

// TestObjectLocation checks ". =", which moves the location by the
// difference (CTL_AUGRB), as real MACRO writes it (psects.obj); the stack
// forms of a psect offset past a byte and a word; and a gap.
func TestObjectLocation(t *testing.T) {
	requireDump(t, objectDump(t, `.PSECT A
. = ^X100
HERE:	.LONG HERE, LATER
.BLKB ^X10000
LATER:	.BYTE 7
. = HERE + 4`),
		"STA_PB psect 1 offset 0x0", "CTL_SETRB",
		"CTL_AUGRB 0x100",
		"STA_PW psect 1 offset 0x100", "STO_L",
		"STA_PL psect 1 offset 0x10108", "STO_L",
		"CTL_AUGRB 0x10000",
		"STO_IMM 1 bytes: 07",
		// Backward: the difference is negative.
		"CTL_AUGRB 0xfffefffb")
}

// TestObjectMask checks that .MASK stacks the entry point's mask with
// STA_EPM, after the expression ORed with it, as real MACRO does
// (testdata/link68's XFR1).
func TestObjectMask(t *testing.T) {
	requireDump(t, objectDump(t, `.PSECT V
.MASK SUB, ^M<R3>`),
		`SYM "SUB" (reference), REL`,
		"STA_UB 0x8", `STA_EPM "SUB"`, "OPR_IOR", "STO_W")
}

// TestObjectOperands checks that an operand's value is stacked before its
// mode byte is stored, for each mode that can be relocated, and that a
// constant is stacked in its shortest form.
func TestObjectOperands(t *testing.T) {
	requireDump(t, objectDump(t, `.PSECT CODE
	MOVL #EXT, R0
	TSTB EXT(R3)
	CLRL G^EXT
	.LONG EXT+^X1234, EXT-1, EXT+^X12345678`),
		"STO_IMM 1 bytes: d0", `STA_GBL "EXT"`, "STO_IMM 1 bytes: 8f", "STO_L",
		"STO_IMM 2 bytes: 50 95", `STA_GBL "EXT"`, "STO_IMM 1 bytes: c3", "STO_SW",
		"STO_IMM 1 bytes: d4", `STA_GBL "EXT"`, "STO_PICR",
		"STA_UW 0x1234", "OPR_ADD", "STO_L",
		"STA_UB 0x1", "OPR_SUB", "STO_L",
		"STA_LW 0x12345678", "OPR_ADD", "STO_L")
}

// TestObjectRepetition checks that a value with a repetition factor is one
// repeated store, as VMS 7.1's MACRO writes it (testdata/tir111's TIRR): the
// value as written (-1 a negation), the count (1 too), STO_RB, STO_RW, or
// STO_RL; a value defined later is stacked as what it came to.
func TestObjectRepetition(t *testing.T) {
	requireDump(t, objectDump(t, `.PSECT D,LONG
	.LONG 1,0[2],7[1]
	.BYTE 5[3]
	.WORD 300[2]
	.LONG -1[2]
	.LONG Z[2]
Z = 6`),
		"STO_IMM 4 bytes: 01 00 00 00",
		"STA_UB 0x0", "STA_UB 0x2", "STO_RL",
		"STA_UB 0x7", "STA_UB 0x1", "STO_RL",
		"STA_UB 0x5", "STA_UB 0x3", "STO_RB",
		"STA_UW 0x12c", "STA_UB 0x2", "STO_RW",
		"STA_UB 0x1", "OPR_NEG", "STA_UB 0x2", "STO_RL",
		"STA_UB 0x6", "STA_UB 0x2", "STO_RL")
}

// TestObjectLongData checks that a long run of data is split into STORE
// IMMEDIATE commands of at most 128 bytes, and records of at most 512.
func TestObjectLongData(t *testing.T) {
	m, err := macroAssemble(t, ".PSECT D\n.BLKB 1\n"+strings.Repeat(".ASCII /0123456789/\n", 200)).Object(ObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}

	stored := 0

	for _, rec := range m.Records {
		raw, err := obj.EncodeRecord(rec)
		if err != nil {
			t.Fatal(err)
		}

		if len(raw) > 512 {
			t.Errorf("a %d-byte record", len(raw))
		}

		// The image's bytes: TIR records, not the traceback records.
		if tir, ok := rec.(*obj.TIR); ok && tir.Type == obj.RecTIR {
			for _, c := range tir.Commands {
				if c.Op == obj.OpStoreImmediate {
					stored += len(c.Data)
				}
			}
		}
	}

	if stored != 2000 {
		t.Errorf("stored %d bytes, want 2000", stored)
	}
}

// TestObjectSeverity checks that a warning makes the end of module record
// report WARNING.
func TestObjectSeverity(t *testing.T) {
	requireDump(t, objectDump(t, ".ENABLE TRUNCATION"), "EOM: severity WARNING")
}

// TestObjectAbsolutePsect checks an absolute psect as real MACRO writes
// it (psects.obj): it allocates nothing, has no TIR commands, and a
// global label in it is absolute, with the psect's index.
func TestObjectAbsolutePsect(t *testing.T) {
	a := macroAssemble(t, ".PSECT OFFSETS, ABS\nA:: .BLKL 4\nB:: .BLKB 1")

	m, err := a.Object(ObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}

	dump := dumpText(t, m)
	requireDump(t, dump,
		`SYM "A" = 0x0, DEF`, `SYM "B" = 0x10, DEF`,
		`PSC 1: "OFFSETS", alignment BYTE, NOPIC,CON,ABS,LCL,NOSHR,EXE,RD,WRT,NOVEC, 0 bytes`,
		"EOM: severity SUCCESS")

	if strings.Contains(dump, "AUGRB") || strings.Contains(dump, "psect 1 offset") {
		t.Errorf("TIR commands for an absolute psect:\n%s", dump)
	}

	for _, rec := range m.Records {
		if g, ok := rec.(*obj.GSD); ok {
			for _, sub := range g.Subrecords {
				if s, ok := sub.(*obj.Symbol); ok && s.Psect != 1 {
					t.Errorf("symbol %s is in psect %d, want 1", s.Name, s.Psect)
				}
			}
		}
	}
}

func TestObjectNeedsMACRODialect(t *testing.T) {
	a := New(true)
	if _, err := a.Assemble(".BYTE 1"); err != nil {
		t.Fatal(err)
	}

	_, err := a.Object(ObjectOptions{})
	requireCode(t, err, vmserrors.GOVAX_INTERNAL)
}
