package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// EDT's startup files (docs/planning/PHASE-171 - EDT startup macros
// journal help.md, subtask 2) through DCL and RMS: the search VMS 7.1's
// EDT made (testdata/edt171's C01 to C06, C12, C17), the names EDTSYS and
// EDTINI opened by RMS's rules, so that a logical name of either, and a
// process's SYS$LIBRARY, redirect them. internal/edt's TestStartupProbe
// holds the sessions' bytes to the capture.

// edtStartupProcedure is the procedure TestEDTStartupFiles runs. Each
// startup file sets SET WRAP to a number of its own and shows SHOW
// COMMAND, so the output says which ran, and under what name.
var edtStartupProcedure = []string{
	"$ SET DEFAULT DUA1:[EXP]",
	"$ SET NOON",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ COPY A.EDT EDTINI.EDT",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"SHOW COMMAND",
	"QUIT",
	"$ EDIT/EDT/NOCOMMAND LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ EDIT/EDT/COMMAND=B/NOCOMMAND LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ EDIT/EDT/COMMAND=[.SUB]C LETTER.TXT",
	"QUIT",
	"$ EDIT/EDT/COMMAND=B.EDT LETTER.TXT",
	"QUIT",
	"$ EDIT/EDT/COMMAND=NOSUCH LETTER.TXT",
	"$ WRITE SYS$OUTPUT $STATUS",
	"$ DEFINE EDTINI B",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ DEFINE EDTINI NOSUCH",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ DEASSIGN EDTINI",
	"$ DEFINE EDTSYS B",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ DEFINE EDTSYS DUA1:[EXP]B.EDT",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ DEASSIGN EDTSYS",
	"$ DEFINE SYS$LIBRARY DUA1:[EXP.LIB]",
	"$ EDIT/EDT LETTER.TXT",
	"SHOW WRAP",
	"QUIT",
	"$ DEASSIGN SYS$LIBRARY",
	"$ EDIT/EDT/COMMAND=Q LETTER.TXT",
	"$ WRITE SYS$OUTPUT $STATUS",
}

// edtStartupOutput is its output.
const edtStartupOutput = `    1       Dear Pat,
nowrap
EDTINI
    1       Dear Pat,
60

    1       Dear Pat,
nowrap
    1       Dear Pat,
nowrap
[.SUB]C
    1       Dear Pat,
B.EDT
    1       Dear Pat,
Command file does not exist
File name:NOSUCH
%RMS-E-FNF, file not found
%EDT-F-EDITORABO, Editor aborted
%X008580A4
EDTINI
    1       Dear Pat,
61
%DCL-I-SUPERSEDE, previous value of EDTINI has been superseded
    1       Dear Pat,
nowrap
EDTINI
    1       Dear Pat,
60
%DCL-I-SUPERSEDE, previous value of EDTSYS has been superseded
EDTSYS
    1       Dear Pat,
61
EDTSYS
EDTINI.EDT
    1       Dear Pat,
60
    1       Dear Pat,
%X00000001
`

// TestEDTStartupFiles runs edtStartupProcedure: no startup file, then
// EDTINI.EDT in the default directory; /NOCOMMAND, and /COMMAND with a
// directory, with a type, and missing ($STATUS EDITORABO); the logical
// name EDTINI naming a file and a missing one (the search's end, EDTINI.EDT
// passed over); EDTSYS as a name alone (SYS$LIBRARY's, missing, so
// EDTINI.EDT) and as a full name; SYS$LIBRARY a process logical name, its
// EDTSYS.EDT handing on to EDTINI.EDT with SET COMMAND; and a startup
// file's QUIT ($STATUS success).
func TestEDTStartupFiles(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true})
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP]")
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP.SUB]")
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP.LIB]")
	s.WriteFile("DUA1:[EXP]LETTER.TXT", "Dear Pat,", "The meeting", "Regards")
	s.WriteFile("DUA1:[EXP]A.EDT", "SET WRAP 60", "SHOW COMMAND")
	s.WriteFile("DUA1:[EXP]B.EDT", "SET WRAP 61", "SHOW COMMAND")
	s.WriteFile("DUA1:[EXP.SUB]C.EDT", "SET WRAP 62", "SHOW COMMAND")
	s.WriteFile("DUA1:[EXP.LIB]EDTSYS.EDT", "SET WRAP 66", "SHOW COMMAND", "SET COMMAND EDTINI.EDT", "SET WRAP 67")
	s.WriteFile("DUA1:[EXP]Q.EDT", "SET WRAP 72", "QUIT", "SET TAB 8")
	s.WriteFile("DUA1:[EXP]S.COM", edtStartupProcedure...)

	got := s.Dispatch("@DUA1:[EXP]S.COM")
	if got != edtStartupOutput {
		t.Errorf("output:\n%s\nwant:\n%s", got, edtStartupOutput)

		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(edtStartupOutput, "\n")
		for i := range min(len(gotLines), len(wantLines)) {
			if gotLines[i] != wantLines[i] {
				t.Errorf("first difference at line %d: %q, want %q", i+1, gotLines[i], wantLines[i])

				break
			}
		}
	}
}

// TestEDTStartupBytes is what a driven terminal gets from a startup file's
// output and QUIT (testdata/edt171's C07, C09, and C12), byte for byte:
// the CR after the command's echo, the file's lines verified, an error's
// command in capitals and its caret, an empty line as CR LF alone (no CR
// before it), the first line, and the leaving sequence.
func TestEDTStartupBytes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP]")
	s.WriteFile("DUA1:[EXP]LETTER.TXT", "Dear Pat,", "The meeting", "Regards")
	s.WriteFile("DUA1:[EXP]Q.EDT", "SET WRAP 72", "QUIT", "SET TAB 8")
	s.WriteFile("DUA1:[EXP]V.EDT", "SET VERIFY", "SHOW COMMAND", "", "SET NOVERIFY", "frobnicate")

	r := s.RunScript(`
		WAIT INPUT
		TYPE "SET DEFAULT DUA1:[EXP]"
		WAIT INPUT
		TYPE "EDIT/EDT/COMMAND=V LETTER.TXT"
		WAIT INPUT
		TYPE "QUIT"
		WAIT INPUT
		TYPE "EDIT/EDT/COMMAND=Q LETTER.TXT"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)

	for _, c := range []struct{ statement, want string }{
		{
			`TYPE "EDIT/EDT/COMMAND=V LETTER.TXT"`,
			"EDIT/EDT/COMMAND=V LETTER.TXT\r\n\rSHOW COMMAND\r\nV\r\n\r\n    2       The meeting\r\n" +
				"SET NOVERIFY\r\n FROBNICATE\r\n ^\r\nUnrecognized command\r\n    2       The meeting\r\n\r*",
		},
		{`TYPE "QUIT"`, "QUIT\r\n\r\n\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>$ "},
		{
			`TYPE "EDIT/EDT/COMMAND=Q LETTER.TXT"`,
			"EDIT/EDT/COMMAND=Q LETTER.TXT\r\n\r\n    1       Dear Pat,\r\n\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>$ ",
		},
	} {
		if got := decodeCapture(t, afterStatement(r.Capture, c.statement)); got != c.want {
			t.Errorf("after %s:\n got %q\nwant %q", c.statement, got, c.want)
		}
	}
}
