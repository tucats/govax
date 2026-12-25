package asm

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	plitable "github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/fortran/dbgtable"
	"github.com/tucats/govax/internal/obj"
)

// fortranLineSource is a MACRO file as the FORTRAN compiler writes one: FORTRAN
// lines as comments before their code, the marker at the top unless marker is
// false, and .ENABLE DEBUG if debug.
func fortranLineSource(marker, debug bool) string {
	var b strings.Builder

	b.WriteString("\t.TITLE\tSUB\n\t.IDENT\t/01/\n")

	if debug {
		b.WriteString("\t.ENABLE\tDEBUG\n")
	}

	if marker {
		b.WriteString(dbgtable.TracebackMarker + "\n")
	}

	b.WriteString(`; Storage map for SUB, a subroutine
	.PSECT	$LOCAL,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,LONG
SUB.I:	.BLKL	1
	.PSECT	$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    3        SUBROUTINE SUB
	.ENTRY	SUB,^M<>
;    4        INTEGER I
;    5        I = 1
	MOVL	#1,SUB.I
	INCL	SUB.I
;    9        CALL OTHER(I)
	PUSHAL	SUB.I
	CALLS	#1,G^OTHER
;   10        END
	RET
	.END
`)

	return b.String()
}

// tracebackLineRecords returns the line-number records among m's traceback records.
func tracebackLineRecords(t *testing.T, m *obj.Module) []obj.DSTRecord {
	t.Helper()

	var groups [][]obj.Command

	for _, r := range m.Records {
		if tir, ok := r.(*obj.TIR); ok && tir.Type == obj.RecTBT {
			groups = append(groups, tir.Commands)
		}
	}

	recs, _, err := obj.DecodeDST(groups)
	if err != nil {
		t.Fatal(err)
	}

	var lines []obj.DSTRecord

	for _, r := range recs {
		if r.Type == obj.DSTLineNumbers {
			lines = append(lines, r)
		}
	}

	return lines
}

// fortranLineObject assembles src and returns its object.
func fortranLineObject(t *testing.T, src string) *obj.Module {
	t.Helper()

	m, err := macroAssemble(t, src).Object(ObjectOptions{Created: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// TestFortranTracebackTable holds the line-number table govax's MACRO gives a
// compiled FORTRAN program's traceback records (compilerline.go): rows numbered by
// the FORTRAN lines, none without the marker or under /DEBUG.
func TestFortranTracebackTable(t *testing.T) {
	lines := tracebackLineRecords(t, fortranLineObject(t, fortranLineSource(true, false)))
	if len(lines) != 1 {
		t.Fatalf("%d line-number records in the traceback records, want 1", len(lines))
	}

	// The table's start; the .ENTRY's row at line 3 (its address the linker's:
	// zeros here); line 5's MOVL and INCL one row, after the mask's 2 bytes; line
	// 9 four lines on, after their 13 (each operand in $LOCAL a longword
	// displacement); line 10 the next line, after PUSHAL's and CALLS's 13; and the
	// RET's 1 byte ending the segment.
	want := []byte{
		0x13, 0x00, // SET_LINUM_B 0
		0x10, 0, 0, 0, 0, 0x13, 0x02, 0x00, // SET_ABS_PC, SET_LINUM_B 2, a row of line 3
		0x02, 0x01, 0xFE, // INCR_LINUM 1, a row of line 5 after 2 bytes
		0x02, 0x03, 0xF3, // INCR_LINUM 3, a row of line 9 after 13 bytes
		0xF3,       // a row of line 10 after 13 bytes
		0x0E, 0x01, // TERM: the last row is 1 byte
	}
	if !bytes.Equal(lines[0].Data, want) {
		t.Errorf("the table is % X, want % X", lines[0].Data, want)
	}

	if n := len(lines[0].Addresses); n != 1 {
		t.Errorf("%d addresses in the table, want 1", n)
	}

	if got := tracebackLineRecords(t, fortranLineObject(t, fortranLineSource(false, false))); len(got) != 0 {
		t.Errorf("without the marker, %d line-number records", len(got))
	}

	if got := tracebackLineRecords(t, fortranLineObject(t, fortranLineSource(true, true))); len(got) != 0 {
		t.Errorf("under /DEBUG, %d line-number records in the traceback records", len(got))
	}
}

// TestFortranMarkerChangesOnlyTraceback holds an object with the marker to the
// same object without it but for the traceback records, so that a MACRO file
// without one assembles as VMS's MACRO assembles it.
func TestFortranMarkerChangesOnlyTraceback(t *testing.T) {
	strip := func(m *obj.Module) []obj.Record {
		var out []obj.Record

		for _, r := range m.Records {
			if tir, ok := r.(*obj.TIR); ok && tir.Type == obj.RecTBT {
				continue
			}

			out = append(out, r)
		}

		return out
	}

	with := strip(fortranLineObject(t, fortranLineSource(true, false)))
	without := strip(fortranLineObject(t, fortranLineSource(false, false)))

	a, err := obj.Encode(&obj.Module{Records: with})
	if err != nil {
		t.Fatal(err)
	}

	b, err := obj.Encode(&obj.Module{Records: without})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.EqualFunc(a, b, bytes.Equal) {
		t.Error("the marker changed more than the traceback records")
	}
}

// pliLineSource is a MACRO file as the PL/I compiler writes one: a main
// procedure, a begin block, and an ON-unit, each a routine named for its
// parents; PL/I lines as comments before their code, and repeat marks where
// code of a line shown before starts; the marker at the top unless marker is
// false, and .ENABLE DEBUG if debug.
func pliLineSource(marker, debug bool) string {
	var b strings.Builder

	b.WriteString("\t.TITLE\tMAIN\n\t.IDENT\t/01/\n")

	if marker {
		b.WriteString(plitable.PLIMarker + "\n")
	}

	if debug {
		b.WriteString("\t.ENABLE\tDEBUG\n")
	}

	b.WriteString(`	.PSECT	$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1  MAIN: PROCEDURE OPTIONS(MAIN);
	.ENTRY	MAIN,^M<>
;    2      BEGIN;
	CALLS	#0,G^MAIN.BEGIN$2
;    6  END MAIN;
	RET
;    2=
	.ENTRY	MAIN.BEGIN$2,^M<>
;    3          ON ERROR N = 0;
	CLRL	R0
;    4          N = 1;
	MOVL	#1,R0
;    3=
	RET
	.ENTRY	MAIN.BEGIN$2.ON$3,^M<>
;    5      END;
	RET
	.END	MAIN
`)

	return b.String()
}

// tracebackRoutines returns the names of the routine begin records among m's
// traceback records, in order.
func tracebackRoutines(t *testing.T, m *obj.Module) []string {
	t.Helper()

	var groups [][]obj.Command

	for _, r := range m.Records {
		if tir, ok := r.(*obj.TIR); ok && tir.Type == obj.RecTBT {
			groups = append(groups, tir.Commands)
		}
	}

	recs, _, err := obj.DecodeDST(groups)
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for _, r := range recs {
		if r.Type == obj.DSTRoutineBegin {
			names = append(names, r.Name())
		}
	}

	return names
}

// TestPLITracebackTable holds what govax's MACRO gives a compiled PL/I
// program's traceback records (compilerline.go): routines named as VAX-11
// PL/I names them, a begin block and an ON-unit BEGIN%n, and rows numbered
// by the PL/I lines, repeat marks among them. Without the marker, or under
// /DEBUG, the routines keep their MACRO names and there is no PL/I table.
func TestPLITracebackTable(t *testing.T) {
	m := fortranLineObject(t, pliLineSource(true, false))

	if got, want := tracebackRoutines(t, m), []string{"MAIN", "BEGIN%2", "BEGIN%3"}; !slices.Equal(got, want) {
		t.Errorf("the routines are %v, want %v", got, want)
	}

	lines := tracebackLineRecords(t, m)
	if len(lines) != 1 {
		t.Fatalf("%d line-number records in the traceback records, want 1", len(lines))
	}

	// The rows: line 1 at 0 (the .ENTRY's mask, 2 bytes); line 2 at 2 (the
	// CALLS: the opcode, the count's short literal, and G^'s 5); line 6 at 9
	// (the RET); line 2 again at 10, the block's mask (2); line 3 at 12 (CLRL
	// R0, 2); line 4 at 14 (MOVL #1,R0, 3); line 3 again at 17, the RET and
	// the ON-unit's mask (3); line 5 at 20, whose RET ends the segment at 21.
	// A row's command is its PC's step, after which the line counts on by 1.
	want := []byte{
		0x13, 0x00, // SET_LINUM_B 0
		0x10, 0, 0, 0, 0, 0x13, 0x00, 0x00, // SET_ABS_PC, SET_LINUM_B 0, a row of line 1
		0xFE,             // line 2 after 2 bytes
		0x02, 0x03, 0xF9, // INCR_LINUM 3, line 6 after 7
		0x13, 0x01, 0xFF, // SET_LINUM_B 1, line 2 after 1
		0xFE,             // line 3 after 2
		0xFE,             // line 4 after 2
		0x13, 0x02, 0xFD, // SET_LINUM_B 2, line 3 after 3
		0x02, 0x01, 0xFD, // INCR_LINUM 1, line 5 after 3
		0x0E, 0x01, // TERM: the last row is 1 byte
	}
	if !bytes.Equal(lines[0].Data, want) {
		t.Errorf("the table is % X, want % X", lines[0].Data, want)
	}

	plain := []string{"MAIN", "MAIN.BEGIN$2", "MAIN.BEGIN$2.ON$3"}

	without := fortranLineObject(t, pliLineSource(false, false))
	if got := tracebackRoutines(t, without); !slices.Equal(got, plain) {
		t.Errorf("without the marker, the routines are %v, want %v", got, plain)
	}

	if got := tracebackLineRecords(t, without); len(got) != 0 {
		t.Errorf("without the marker, %d line-number records", len(got))
	}

	debug := fortranLineObject(t, pliLineSource(true, true))
	if got := tracebackRoutines(t, debug); !slices.Equal(got, plain) {
		t.Errorf("under /DEBUG, the routines are %v, want %v", got, plain)
	}

	if got := tracebackLineRecords(t, debug); len(got) != 0 {
		t.Errorf("under /DEBUG, %d line-number records in the traceback records", len(got))
	}
}

// pliInlineSource is a MACRO file as the PL/I compiler writes one under
// /OPTIMIZE when calls were expanded in line: MAIN, with MAIN.OUTER's code
// in it for the call on line 3, and MAIN.OUTER.BEGIN$8's inside that for the
// call on line 9, each stretch between the compiler's two comments; the
// marker at the top unless marker is false, and .ENABLE DEBUG if debug.
func pliInlineSource(marker, debug bool) string {
	var b strings.Builder

	b.WriteString("\t.TITLE\tMAIN\n\t.IDENT\t/01/\n")

	if marker {
		b.WriteString(plitable.PLIMarker + "\n")
	}

	if debug {
		b.WriteString("\t.ENABLE\tDEBUG\n")
	}

	b.WriteString("\t.PSECT\t$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG\n" +
		";    1  MAIN: PROCEDURE OPTIONS(MAIN);\n" +
		"\t.ENTRY\tMAIN,^M<>\n" + // 0: the mask, 2 bytes
		";    3      CALL OUTER;\n" +
		"\tCLRL\tR0\n" + // 2
		plitable.InlineBegin("MAIN.OUTER", 3) + "\n" + // 4
		plitable.RepeatLine(7) + "\n" +
		"\tCLRL\tR1\n" + // 4
		plitable.InlineBegin("MAIN.OUTER.BEGIN$8", 9) + "\n" + // 6
		plitable.RepeatLine(8) + "\n" +
		"\tCLRL\tR2\n" + // 6
		plitable.InlineEnd() + "\n" + // 8
		plitable.InlineEnd() + "\n" + // 8
		plitable.RepeatLine(3) + "\n" +
		"\tRET\n" + // 8
		"\t.END\tMAIN\n")

	return b.String()
}

// TestPLIInlineRecords holds the records govax's MACRO writes for code a
// PL/I program's /OPTIMIZE expanded in line (compilerline.go): after the
// routines' begin records, a begin record of a routine entered without a
// call where each stretch starts, named for the routine the code came from
// (as a traceback names it) and the line of the call, and one where it
// ends, in the order of the compiler's comments. None without the marker
// or under /DEBUG.
func TestPLIInlineRecords(t *testing.T) {
	type mark struct {
		name   string
		noCall bool
		offset uint32
	}

	marks := func(m *obj.Module) []mark {
		var groups [][]obj.Command

		for _, r := range m.Records {
			if tir, ok := r.(*obj.TIR); ok && tir.Type == obj.RecTBT {
				groups = append(groups, tir.Commands)
			}
		}

		recs, _, err := obj.DecodeDST(groups)
		if err != nil {
			t.Fatal(err)
		}

		var list []mark

		for _, r := range recs {
			if r.Type != obj.DSTRoutineBegin || len(r.Addresses) != 1 || len(r.Addresses[0].Commands) == 0 {
				continue
			}

			list = append(list, mark{r.Name(), r.Data[0]&0x80 != 0, r.Addresses[0].Commands[0].Value})
		}

		return list
	}

	want := []mark{
		{"MAIN", false, 0},
		{"OUTER%INLINE%3", true, 4},
		{"BEGIN%8%INLINE%9", true, 6},
		{"%ENDINLINE", true, 8},
		{"%ENDINLINE", true, 8},
	}

	if got := marks(fortranLineObject(t, pliInlineSource(true, false))); !slices.Equal(got, want) {
		t.Errorf("the routine records are %+v, want %+v", got, want)
	}

	// The names come back apart.
	if routine, line, ok := plitable.InlineName(want[2].name); !ok || routine != "BEGIN%8" || line != 9 {
		t.Errorf("InlineName(%q) = %q, %d, %v", want[2].name, routine, line, ok)
	}

	for what, src := range map[string]string{
		"without the marker": pliInlineSource(false, false),
		"under /DEBUG":       pliInlineSource(true, true),
	} {
		for _, m := range marks(fortranLineObject(t, src)) {
			if m.noCall && m.name != "" {
				t.Errorf("%s, there is a record %+v", what, m)
			}
		}
	}
}
