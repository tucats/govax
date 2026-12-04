package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 10: SET
// COMMAND/OBJECT makes an object module of a command definition file's
// table, which a program links, as VMS 7.1's did of the probe's CLIPTAB
// (testdata/cli142's B.1, C08).

// tableProgram links with CLIPTAB.OBJ: it prints the table's header text
// and its definitions, through CLIP_TABLE, the global symbol its MODULE
// names, then calls the vector's first routine, SEND_RTN, which LINK
// resolved to the program's.
const tableProgram = `	.TITLE	PROG
	.EXTRN	CLIP_TABLE
	.PSECT	DATA,NOEXE,WRT
MAGIC:	.WORD	8
	.BYTE	14,1
	.ADDRESS CLIP_TABLE
TEXT:	.WORD	0
	.BYTE	14,1
	.LONG	0
SENT:	.ASCID	/SEND_RTN CALLED/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	PROG,^M<R2>
	PUSHAQ	MAGIC
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVAB	G^CLIP_TABLE,R2
	MOVL	12(R2),R0		; the number of routines
	MOVAL	20(R2)[R0],TEXT+4	; the text, after the vector
	MOVW	16(R2),TEXT		; its length
	PUSHAQ	TEXT
	CALLS	#1,G^LIB$PUT_OUTPUT
	CALLS	#0,@20(R2)		; the vector's first routine
	MOVL	#1,R0
	RET
	.ENTRY	SEND_RTN,^M<>
	PUSHAQ	SENT
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.ENTRY	SEARCH_RTN,^M<>
	RET
	.ENTRY	LISTP_RTN,^M<>
	RET
	.ENTRY	EXIT_RTN,^M<>
	RET
	.END	PROG
`

// probeFileLines are a probe file's lines, for writeText.
func probeFileLines(t *testing.T, name string) []string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli142", name))
	if err != nil {
		t.Fatal(err)
	}

	return sourceLines(string(b))
}

// TestSetCommandObject makes CLIPTAB.OBJ and links a program with it.
func TestSetCommandObject(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]CLIPTAB.CLD", probeFileLines(t, "cliptab.cld")...)
	writeText(t, c, "[TEST]CLI142A.CLD", probeFileLines(t, "cli142a.cld")...)
	writeText(t, c, "[TEST]PROG.MAR", sourceLines(tableProgram)...)

	quietly(t, run, "SET COMMAND/OBJECT CLIPTAB")

	if st := run("SHOW SYMBOL $STATUS"); st != "  $STATUS == \"%X10118009\"\n" {
		t.Errorf("SET COMMAND/OBJECT CLIPTAB: %s", st)
	}

	// The process's table is unchanged: SEND is still DCL's.
	quietly(t, run, "MACRO PROG", "LINK PROG,CLIPTAB")

	out := strings.Split(run("RUN PROG"), "\n")
	want := []string{
		"GOVAXCLD",
		"MODULE CLIP_TABLE",
		`IDENT "CLI142-1"`,
		"DEFINE VERB SEND",
		"ROUTINE SEND_RTN",
	}

	if len(out) < 6 || strings.Join(out[:5], "\n") != strings.Join(want, "\n") {
		t.Errorf("RUN PROG:\n%s", strings.Join(out, "\n"))
	}

	if !strings.Contains(strings.Join(out, "\n"), "\nSEND_RTN CALLED\n") {
		t.Errorf("RUN PROG didn't call SEND_RTN through the vector:\n%s", strings.Join(out, "\n"))
	}

	// The module, its ident, and the section, as ANALYZE/OBJECT reads
	// them.
	anl := run("ANALYZE/OBJECT CLIPTAB")
	for _, w := range []string{"CLIP_TABLE", "CLI142-1", "CLI$TABLES"} {
		if !strings.Contains(anl, w) {
			t.Errorf("ANALYZE/OBJECT CLIPTAB names no %s:\n%s", w, anl)
		}
	}

	// A file whose verbs have IMAGE and no ROUTINE: ROUTREQ for each,
	// and no object (C08).
	got := run("SET COMMAND/OBJECT=QA CLI142A")
	if got != "%CDU-E-ROUTREQ, Line 2: A ROUTINE clause is required when generating an object file\n"+
		"%CDU-E-ROUTREQ, Line 32: A ROUTINE clause is required when generating an object file\n" {
		t.Errorf("SET COMMAND/OBJECT CLI142A:\n%s", got)
	}

	if st := run("SHOW SYMBOL $STATUS"); st != "  $STATUS == \"%X1011818A\"\n" {
		t.Errorf("ROUTREQ's status: %s", st)
	}

	if got := run("DIRECTORY QA.OBJ"); !strings.Contains(got, "FNF") && !strings.Contains(got, "no files") {
		t.Errorf("QA.OBJ was written:\n%s", got)
	}

	// /OBJECT with /DELETE or /REPLACE: DCL's CONFLICT (C11's kind).
	if got := run("SET COMMAND/REPLACE/OBJECT CLIPTAB"); !strings.Contains(got, "CONFLICT") {
		t.Errorf("/REPLACE/OBJECT: %q", got)
	}
}
