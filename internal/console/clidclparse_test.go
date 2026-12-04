package console

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 11: CLI$DCL_PARSE
// and CLI$DISPATCH, held to what VMS 7.1 told the probe's CLIP (its P01 and
// P02 cases) and to the Utility Routines manual's Example 4-1.

// cli142Case is the procedure text of the probe's case id in cli142.com,
// from its CLIQ_ITEMS line to its "$ S = $STATUS", and the lines CLIP wrote
// for it in VMS 7.1's log: the lines between the case's RUN and its
// "$ S = $STATUS", less the procedure's own echo of its data lines and the
// blank lines.
func cli142Case(t *testing.T, id string) (procedure []string, want []string) {
	t.Helper()

	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli142", name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.ReplaceAll(string(b), "\r", "")
	}

	section := func(text string) []string {
		start := strings.Index(text, "#### CASE "+id+":")
		if start < 0 {
			t.Fatalf("no case %s", id)
		}

		text = text[start:]
		run := strings.Index(text, "$ RUN ")
		end := strings.Index(text, "$ S = $STATUS")

		return strings.Split(text[run:end], "\n")
	}

	com := section(read("cli142.com"))
	data := map[string]bool{}

	for _, l := range com[1:] {
		data[l] = true
	}

	for _, l := range section(read("vax/cli142.log"))[1:] {
		if l != "" && !data[l] {
			want = append(want, l)
		}
	}

	text := read("cli142.com")
	start := strings.Index(text, "#### CASE "+id+":")
	text = text[start:]
	text = text[strings.Index(text, "\n")+1 : strings.Index(text, "$ S = $STATUS")]

	return strings.Split(strings.TrimSuffix(text, "\n"), "\n"), want
}

// TestCLIDCLParseProbe runs the probe's CLIP, which parses the procedure's
// data lines with CLI$DCL_PARSE by a table SET COMMAND/OBJECT made and
// dispatches them, and holds what it wrote to VMS 7.1's log, line for line:
// parses, prompts for parameters, continuation, errors signaled and
// returned, NOCOMD, the routines with and without userarg, INVROUT, local
// qualifiers, a syntax's routine, "0, 0" giving RUN's parse back, the end
// of the input while it asks for a parameter.
func TestCLIDCLParseProbe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	for _, f := range []string{"clip.mar", "cliqsub.mar", "cliptab.cld"} {
		writeText(t, c, "[TEST]"+strings.ToUpper(f), probeFileLines(t, f)...)
	}

	quietly(t, run,
		"MACRO CLIP", "MACRO CLIQSUB", "SET COMMAND/OBJECT CLIPTAB", "LINK CLIP,CLIQSUB,CLIPTAB",
		"DEFINE CLI142$DIR SYS$SYSDEVICE:[TEST]")

	for _, id := range []string{"P01", "P02"} {
		procedure, want := cli142Case(t, id)
		writeText(t, c, "[TEST]"+id+".COM", append(procedure, "$ EXIT")...)

		var got []string

		for _, l := range strings.Split(run("@"+id), "\n") {
			if l != "" {
				got = append(got, l)
			}
		}

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", id, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// subcommandsCLD and incomeFOR are the Utility Routines manual's Example
// 4-1, as printed.
const subcommandsCLD = `MODULE INCOME_SUBCOMMANDS
DEFINE VERB ENTER
ROUTINE ENTER
DEFINE VERB FIX
ROUTINE FIX
QUALIFIER HOUSE_NUMBERS, VALUE (LIST)
DEFINE VERB REPORT
ROUTINE REPORT
QUALIFIER OUTPUT, VALUE (TYPE = $FILE,
                         DEFAULT = "INCOME.RPT")
                         DEFAULT
`

const incomeFOR = `      PROGRAM INCOME
      INTEGER STATUS,
     2        CLI$DCL_PARSE,
     2        CLI$DISPATCH
      INCLUDE '($RMSDEF)'
      INCLUDE '($STSDEF)'
      EXTERNAL INCOME_SUBCOMMANDS,
     2         LIB$GET_INPUT
! Write explanatory text
      STATUS = LIB$PUT_OUTPUT
     2 ('Subcommands: ENTER - FIX - REPORT')
      IF (.NOT. STATUS) CALL LIB$SIGNAL (%VAL (STATUS))
      STATUS = LIB$PUT_OUTPUT
     2 ('Press Ctrl/Z to exit')
      IF (.NOT. STATUS) CALL LIB$SIGNAL (%VAL (STATUS))
! Get first subcommand
      STATUS = CLI$DCL_PARSE (%VAL (0),
     2                        INCOME_SUBCOMMANDS, ! CLD module
     2                        LIB$GET_INPUT,      ! Parameter routine
     2                        LIB$GET_INPUT,      ! Command routine
     2                        'INCOME> ')         ! Command prompt
! Do it until user presses Ctrl/Z
      DO WHILE (STATUS .NE. RMS$_EOF)
! If no error on dcl_parse
        IF (STATUS) THEN
! Dispatch depending on subcommand
          STATUS = CLI$DISPATCH ()
          IF (.NOT. STATUS) CALL LIB$SIGNAL (%VAL (STATUS))
! Do not signal warning again
        ELSE IF (IBITS (STATUS, 0, 3) .NE. STS$K_WARNING) THEN
          CALL LIB$SIGNAL (%VAL (STATUS))
        END IF
! Get another subcommand
        STATUS = CLI$DCL_PARSE (%VAL (0),
     2                          INCOME_SUBCOMMANDS, ! CLD module
     2                          LIB$GET_INPUT,      ! Parameter routine
     2                          LIB$GET_INPUT,      ! Command routine
     2                          'INCOME> ')         ! Command prompt
      END DO
      END

      INTEGER FUNCTION ENTER ()
      INCLUDE '($SSDEF)'
      TYPE *, 'ENTER invoked'
      ENTER = SS$_NORMAL
      END

      INTEGER FUNCTION FIX ()
      INTEGER STATUS,
     2        CLI$PRESENT,
     2        CLI$GET_VALUE
      CHARACTER*15 HOUSE_NUMBER
      INTEGER*2    HN_SIZE
      INCLUDE '($SSDEF)'
      EXTERNAL CLI$_ABSENT
      TYPE *, 'FIX invoked'
! If user types /house_numbers=(n,...)
      IF (CLI$PRESENT ('HOUSE_NUMBERS')) THEN
! Get first value for /house_numbers
        STATUS = CLI$GET_VALUE ('HOUSE_NUMBERS',
     2                          HOUSE_NUMBER,
     2                          HN_SIZE)
! Do it until the list is depleted
        DO WHILE (STATUS)
          TYPE *, 'House number = ', HOUSE_NUMBER (1:HN_SIZE)
          STATUS = CLI$GET_VALUE ('HOUSE_NUMBERS',
     2                            HOUSE_NUMBER,
     2                            HN_SIZE)
        END DO
! Make sure termination status was correct
        IF (STATUS .NE. %LOC (CLI$_ABSENT)) THEN
          CALL LIB$SIGNAL (%VAL (STATUS))
        END IF
      END IF
      FIX = SS$_NORMAL
      END

      INTEGER FUNCTION REPORT ()
      INTEGER STATUS,
     2        CLI$GET_VALUE
      CHARACTER*255 FILENAME
      INTEGER*2    FN_SIZE
      INCLUDE '($SSDEF)'
      TYPE *, 'REPORT entered'
! Get value for /output
      STATUS = CLI$GET_VALUE ('OUTPUT',
     2                        FILENAME,
     2                        FN_SIZE)
      IF (.NOT. STATUS) CALL LIB$SIGNAL (%VAL (STATUS))
      TYPE *, 'Output file: ', FILENAME (1:FN_SIZE)
      REPORT = SS$_NORMAL
      END
`

// TestCLIDCLParseExample41 runs Example 4-1 as the manual gives the
// commands: SET COMMAND SUBCOMMANDS/OBJECT=SUBCOMMANDS, FORTRAN INCOME,
// LINK INCOME,SUBCOMMANDS, RUN INCOME, its subcommands from a procedure's
// data lines, the end of them its Ctrl/Z.
func TestCLIDCLParseExample41(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]SUBCOMMANDS.CLD", sourceLines(subcommandsCLD)...)
	writeText(t, c, "[TEST]INCOME.FOR", sourceLines(incomeFOR)...)
	writeText(t, c, "[TEST]INCOME.COM",
		"$ RUN INCOME",
		"ENTER",
		"FIX/HOUSE_NUMBERS=(12,14,16)",
		"FIX",
		"REPORT",
		"REPORT/OUTPUT=TAXES.LIS",
		"FIXUP",
		"$ EXIT")

	quietly(t, run, "SET COMMAND SUBCOMMANDS/OBJECT=SUBCOMMANDS", "FORTRAN INCOME", "LINK INCOME,SUBCOMMANDS")

	want := []string{
		"Subcommands: ENTER - FIX - REPORT",
		"Press Ctrl/Z to exit",
		"ENTER invoked",
		"FIX invoked",
		"House number = 12",
		"House number = 14",
		"House number = 16",
		"FIX invoked",
		"REPORT entered",
		"Output file: INCOME.RPT",
		"REPORT entered",
		"Output file: TAXES.LIS",
		"%CLI-W-IVVERB, unrecognized command verb - check validity and spelling",
		` \FIXUP\`,
	}

	// The IVVERB that CLI$DCL_PARSE signals has no handler but the
	// traceback's, whose dump follows it; the program goes on.
	got := regexp.MustCompile(`(?m)^INCOME> .*\n`).ReplaceAllString(run("@INCOME"), "")

	lines := strings.Split(got, "\n")
	if len(lines) < len(want)+1 || strings.Join(lines[:len(want)], "\n") != strings.Join(want, "\n") ||
		!strings.HasPrefix(lines[len(want)], "%TRACE-W-TRACEBACK") {
		t.Errorf("RUN INCOME:\n got:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}
