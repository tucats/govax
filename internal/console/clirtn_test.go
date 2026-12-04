package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 7: an image asks
// DCL about the command that ran it with CLI$GET_VALUE and CLI$PRESENT,
// linked from govax's CLI$INTERFACE module (internal/bootdata's
// clirtn.mar), as VMS 7.1 answered the probe's CLIQ (testdata/cli142's I01
// and I02).

// clivProgram prints $VERB and $LINE, then asks CLI$PRESENT about an
// entity RUN's and MCR's tables don't have, which signals CLI$_SYNTAX
// with CLI$_ENTNF; no handler continues it, so the image ends there.
const clivProgram = `	.TITLE	CLIV
	.PSECT	DATA,NOEXE,WRT
VERB:	.ASCID	/$VERB/
LINE:	.ASCID	/$LINE/
NOSUCH:	.ASCID	/NOSUCH/
BUF:	.BLKB	80
DESC:	.WORD	80
	.BYTE	14,1
	.ADDRESS BUF
LEN:	.WORD	0
OUT:	.WORD	0
	.BYTE	14,1
	.ADDRESS BUF
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	CLIV,^M<>
	PUSHAQ	VERB
	CALLS	#1,SHOW
	PUSHAQ	LINE
	CALLS	#1,SHOW
	PUSHAQ	NOSUCH
	CALLS	#1,G^CLI$PRESENT
	MOVL	#1,R0
	RET
	.ENTRY	SHOW,^M<>
	PUSHAW	LEN
	PUSHAQ	DESC
	PUSHL	4(AP)
	CALLS	#3,G^CLI$GET_VALUE
	MOVW	LEN,OUT
	PUSHAQ	OUT
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.END	CLIV
`

// TestCLIRoutinesRunAndMCR runs CLIV by RUN and by MCR: each is told its
// own command's verb and line, and an entity the table lacks is signaled.
func TestCLIRoutinesRunAndMCR(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]CLIV.MAR", sourceLines(clivProgram)...)
	quietly(t, run, "MACRO CLIV", "LINK CLIV/MAP=CLIV.MAP", "LINK CLIV/EXECUTABLE=SYS$SYSTEM:CLIV.EXE")

	for _, tc := range []struct{ command, verb, line string }{
		{"RUN CLIV", "RUN", "RUN CLIV"},
		{"mcr  cliv abc/x", "MCR", "MCR CLIV ABC/X"},
	} {
		got := strings.Split(run(tc.command), "\n")

		if len(got) < 4 || got[0] != tc.verb || got[1] != tc.line ||
			got[2] != "%CLI-F-SYNTAX, error parsing 'NOSUCH'" ||
			got[3] != "-CLI-E-ENTNF, specified entity not found in command tables" {
			t.Errorf("%s printed:\n%s", tc.command, strings.Join(got, "\n"))
		}
	}

	// The CLI$ routines came from govax's module: its five stubs are the
	// image's _LIB$CODE (a system module, which the map doesn't list).
	if got := run("TYPE CLIV.MAP"); !strings.Contains(got, "_LIB$CODE                       00000460 0000049B 0000003C (         60.)") {
		t.Errorf("CLIV.MAP has no _LIB$CODE of five stubs:\n%s", got)
	}
}
