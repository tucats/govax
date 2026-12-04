package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 9: SET COMMAND
// adds a command definition file's verbs to the process's command table,
// or deletes verbs from it, as VMS 7.1's did (the probe's C cases; the CDU
// manual's first example, CDU-47).

// sampleCLD is the CDU manual's SAMPLE (CDU-47), its image in SYS$SYSTEM.
const sampleCLD = `DEFINE VERB SAMPLE
       IMAGE "SYS$SYSTEM:SAMPLE"
       PARAMETER P1,LABEL=FILESPEC
       QUALIFIER EDIT
`

// sampleProgram is the manual's SAMPLE.BAS in MACRO: "/EDIT IS PRESENT" if
// /EDIT is, and "FILESPEC = " and the parameter's value if it is there.
const sampleProgram = `	.TITLE	SAMPLE
	.PSECT	DATA,NOEXE,WRT
EDIT:	.ASCID	/EDIT/
FILESPEC: .ASCID /FILESPEC/
EDMSG:	.ASCID	\/EDIT IS PRESENT\
BUF:	.ASCII	/FILESPEC = /
VALUE:	.BLKB	80
VAL:	.WORD	80
	.BYTE	14,1
	.ADDRESS VALUE
LEN:	.WORD	0
OUT:	.WORD	0
	.BYTE	14,1
	.ADDRESS BUF
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	SAMPLE,^M<>
	PUSHAQ	EDIT
	CALLS	#1,G^CLI$PRESENT
	BLBC	R0,10$
	PUSHAQ	EDMSG
	CALLS	#1,G^LIB$PUT_OUTPUT
10$:	PUSHAQ	FILESPEC
	CALLS	#1,G^CLI$PRESENT
	BLBC	R0,20$
	PUSHAW	LEN
	PUSHAQ	VAL
	PUSHAQ	FILESPEC
	CALLS	#3,G^CLI$GET_VALUE
	ADDW3	#11,LEN,OUT
	PUSHAQ	OUT
	CALLS	#1,G^LIB$PUT_OUTPUT
20$:	MOVL	#1,R0
	RET
	.END	SAMPLE
`

// TestSetCommandSample runs the CDU manual's first example: SET COMMAND
// SAMPLE adds SAMPLE, whose image is told its command.
func TestSetCommandSample(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]SAMPLE.CLD", sourceLines(sampleCLD)...)
	writeText(t, c, "[TEST]SAMPLE.MAR", sourceLines(sampleProgram)...)
	quietly(t, run, "MACRO SAMPLE", "LINK SAMPLE/EXECUTABLE=SYS$SYSTEM:SAMPLE.EXE")

	if got := run("SAMPLE"); !strings.Contains(got, "IVVERB") {
		t.Errorf("SAMPLE before SET COMMAND: %q", got)
	}

	quietly(t, run, "SET COMMAND SAMPLE")

	for _, tc := range []struct{ command, want string }{
		{"SAMPLE MYFILE", "FILESPEC = MYFILE\n"},
		{"SAMPLE MYFILE/EDIT", "/EDIT IS PRESENT\nFILESPEC = MYFILE\n"},
		{"SAMPLE MYFILE/UPDATE", "%DCL-W-IVQUAL, unrecognized qualifier - check validity, spelling, and placement\n \\UPDATE\\\n"},
		{"SAMPLE MYFILE INFILE", "%DCL-W-MAXPARM, too many parameters - reenter command with fewer parameters\n \\INFILE\\\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X00038098\"\n"},
	} {
		if got := run(tc.command); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.command, got, tc.want)
		}
	}
}

// TestSetCommandTable checks SET COMMAND's modes and refusals against the
// probe's C cases.
func TestSetCommandTable(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]SAMPLE.CLD", sourceLines(sampleCLD)...)
	writeText(t, c, "[TEST]SAMPLE.MAR", sourceLines(sampleProgram)...)
	writeText(t, c, "[TEST]BAD.CLD", "DEFINE VERB BADV", "    FROBNICATE")
	writeText(t, c, "[TEST]W1.CLD", "DEFINE VERB QW1", "    IMAGE \"SYS$SYSTEM:SAMPLE\"", "    PARAMETER P1, LABEL=FILESPEC", "    QUALIFIER EDIT")
	writeText(t, c, "[TEST]W2.CLD", "DEFINE VERB QW2", "    IMAGE \"SYS$SYSTEM:SAMPLE\"", "    SYNONYM QW2SYN", "    PARAMETER P1, LABEL=FILESPEC", "    QUALIFIER EDIT")
	quietly(t, run, "MACRO SAMPLE", "LINK SAMPLE/EXECUTABLE=SYS$SYSTEM:SAMPLE.EXE")

	status := func() string { return strings.TrimSpace(run("SHOW SYMBOL $STATUS")) }

	// /NOOUTPUT checks and changes nothing (C02).
	quietly(t, run, "SET COMMAND/NOOUTPUT SAMPLE")

	if got := run("SAMPLE X"); !strings.Contains(got, "IVVERB") {
		t.Errorf("SAMPLE after /NOOUTPUT: %q", got)
	}

	// A file CDU refuses: its messages, its status, its verb not added
	// (E01, E02).
	got := run("SET COMMAND BAD")
	want := "       2      FROBNICATE\n%CDU-E-INVITEM, Invalid item \"FROBNICATE\" encountered.  Some text will be skipped\n"

	if got != want || status() != `$STATUS == "%X1011804A"` {
		t.Errorf("SET COMMAND BAD:\n%q, %s", got, status())
	}

	// A wildcard reads every file; success is %X10118009 (C03).
	quietly(t, run, "SET COMMAND W*")

	if st := status(); st != `$STATUS == "%X10118009"` {
		t.Errorf("SET COMMAND W*: %s", st)
	}

	if got := run("QW2SYN"); got != "" {
		t.Errorf("QW2SYN: %q", got)
	}

	// /DELETE of a synonym, of a system verb, and of one not there (C05,
	// C06, C07): the others are still deleted.
	got = run("SET COMMAND/DELETE=(QW2SYN,PURGE,NOSUCHVERB)")
	if got != "%CDU-W-NOSUCHVERB, The CLI table does not contain verb name NOSUCHVERB\n" ||
		status() != `$STATUS == "%X10118028"` {
		t.Errorf("/DELETE: %q, %s", got, status())
	}

	for _, verb := range []string{"QW2SYN", "PURGE"} {
		if got := run(verb); !strings.Contains(got, "IVVERB") {
			t.Errorf("%s after /DELETE: %q", verb, got)
		}
	}

	if got := run("QW2"); got != "" {
		t.Errorf("QW2 after its synonym's deleted: %q", got)
	}

	// A file that isn't there (C10).
	got = run("SET COMMAND NOSUCHFILE")
	if got != "%CDU-E-OPENIN, error opening SYS$SYSDEVICE:[TEST]NOSUCHFILE.CLD; as input\n-RMS-E-FNF, file not found\n" {
		t.Errorf("SET COMMAND NOSUCHFILE: %q", got)
	}

	// /REPLACE with /DELETE (C11), and /TABLE and /OUTPUT naming a file.
	if got := run("SET COMMAND/REPLACE/DELETE=QW1 SAMPLE"); !strings.Contains(got, "CONFLICT") || !strings.Contains(got, `\DELETE\`) {
		t.Errorf("/REPLACE/DELETE: %q", got)
	}

	for _, q := range []string{"/TABLE=MYTABLE", "/OUTPUT=MYTABLE"} {
		// The message names the qualifier: /TABLE=file or /OUTPUT=file.
		want := "CMDTABLEFILE, " + q[:strings.Index(q, "=")] + "=file is not supported"
		if got := run("SET COMMAND" + q + " SAMPLE"); !strings.Contains(got, want) {
			t.Errorf("SET COMMAND%s: %q", q, got)
		}
	}

	// /LISTING (C01): the heading, and the file's lines numbered.
	quietly(t, run, "SET COMMAND/LISTING SAMPLE")

	lis := run("TYPE SAMPLE.LIS")
	if !strings.Contains(lis, "GOVAX Command Definition Utility V") ||
		!strings.Contains(lis, "SAMPLE.CLD;1 (1)") ||
		!strings.Contains(lis, "       1  DEFINE VERB SAMPLE\n") ||
		!strings.Contains(lis, "       4         QUALIFIER EDIT\n") {
		t.Errorf("SAMPLE.LIS:\n%s", lis)
	}
}
