package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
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
		{`TYPE "QUIT"`, "QUIT\r\n\r\n\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>\r\n\x00$ "},
		{
			`TYPE "EDIT/EDT/COMMAND=Q LETTER.TXT"`,
			"EDIT/EDT/COMMAND=Q LETTER.TXT\r\n\r\n    1       Dear Pat,\r\n\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>\r\n\x00$ ",
		},
	} {
		if got := decodeCapture(t, afterStatement(r.Capture, c.statement)); got != c.want {
			t.Errorf("after %s:\n got %q\nwant %q", c.statement, got, c.want)
		}
	}
}

// TestEDTJournal is EDT's journal through RMS (subtask 4; testdata/edt171b's
// J01 to J05): a session's lines written as they are typed, the insert
// state's Ctrl/Z as "^Z", the file VMS's (RFM=VAR RAT=CR MRS=255) in the
// default directory, kept when the line hangs up partway; then a second
// session's EXIT deleting its own version only, and QUIT/SAVE keeping
// another.
func TestEDTJournal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.Dispatch("CREATE/DIRECTORY DUA1:[ALICE.SUB]")
	s.WriteFile("DUA1:[ALICE.SUB]LETTER.TXT", "Dear Pat,", "The meeting", "Regards")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("EDIT/EDT [.SUB]LETTER.TXT", "TYPE WHOLE", "INSERT 2;inserted above line 2",
		"INSERT END", "Yours truly,", "\x1a", "SET WRAP 58", "")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	a.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	// The journal is in ALICE's default directory, not the input's.
	const journal = "DUA1:[ALICE]LETTER.JOU"

	got := s.Dispatch("TYPE " + journal)
	want := "TYPE WHOLE\nINSERT 2;inserted above line 2\nINSERT END\nYours truly,\n^Z\nSET WRAP 58\n\n"

	if got != want {
		t.Errorf("the journal:\n%q\nwant\n%q", got, want)
	}

	got = s.Dispatch(`WRITE SYS$OUTPUT F$FILE("` + journal + `","ORG")," ",F$FILE("` + journal +
		`","RFM")," ",F$FILE("` + journal + `","RAT")," ",F$FILE("` + journal + `","MRS")`)
	if want := "SEQ VAR CR 255\n"; got != want {
		t.Errorf("its attributes %q, want %q", got, want)
	}

	// A second session makes ;2; its EXIT deletes ;2 alone. A third's
	// QUIT/SAVE keeps its ;2.
	b, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("EDIT/EDT [.SUB]LETTER.TXT", "EXIT", "EDIT/EDT/JOURNAL=SAVE [.SUB]LETTER.TXT", "QUIT/SAVE",
		"EDIT/EDT/NOJOURNAL [.SUB]LETTER.TXT", "QUIT", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	got = s.Dispatch("DIRECTORY/NOHEADING/NOTRAILING DUA1:[ALICE]*.JOU")
	if want := "DUA1:[ALICE]LETTER.JOU;1\nDUA1:[ALICE]SAVE.JOU;1\n"; got != want {
		t.Errorf("the journals left:\n%s\nwant\n%s", got, want)
	}

	if got := s.Dispatch("TYPE DUA1:[ALICE]SAVE.JOU"); got != "QUIT/SAVE\n" {
		t.Errorf("SAVE.JOU: %q", got)
	}
}

// TestEDTRecover is EDIT/EDT/RECOVER through RMS (subtask 5; testdata/
// edt171b's R01 to R04): a session lost to a hang-up, replayed, lost
// again, and replayed with its new record after the old (the same
// journal, no new version), then QUIT deleting it; /RECOVER with no
// journal (OPENIN, its status); /RECOVER/NOJOURNAL replaying and keeping
// the journal.
func TestEDTRecover(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]LETTER.TXT", "Dear Pat,", "The meeting", "Regards")

	session := func(lines ...string) *multitest.Line {
		t.Helper()

		l, err := s.Login("ALICE")
		if err != nil {
			t.Fatal(err)
		}

		l.Type(lines...)

		if err := s.Run(); err != nil {
			t.Fatal(err)
		}

		return l
	}

	// The first session, lost.
	a := session("EDIT/EDT LETTER.TXT", "INSERT 2;inserted above line 2", "SUBSTITUTE/meeting/party/ WHOLE")
	a.HangUp()

	// Recovered, a record added, lost again.
	b := session("EDIT/EDT/RECOVER LETTER.TXT", "DELETE 1")

	want := "EDIT/EDT/RECOVER LETTER.TXT\nINSERT 2;inserted above line 2\n" +
		"SUBSTITUTE/meeting/party/ WHOLE\n    2       The party\n    1       Dear Pat,\n*DELETE 1\n1 line deleted\n    1.1     inserted above line 2\n*"
	if got := b.Transcript(); !strings.HasSuffix(got, want) {
		t.Errorf("the first recovery:\n%q\nwant it to end\n%q", got, want)
	}

	b.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	// Recovered again: both sessions' records, then QUIT deletes it.
	c := session("EDIT/EDT/RECOVER LETTER.TXT", "TYPE WHOLE", "QUIT",
		"EDIT/EDT/RECOVER LETTER.TXT", `WRITE SYS$OUTPUT $STATUS`,
		"EDIT/EDT LETTER.TXT", "INSERT 1;kept", "QUIT/SAVE",
		"EDIT/EDT/RECOVER/NOJOURNAL LETTER.TXT", "QUIT", "LOGOUT")

	out := c.Transcript()

	for _, want := range []string{
		"INSERT 2;inserted above line 2\nSUBSTITUTE/meeting/party/ WHOLE\n    2       The party\nDELETE 1\n1 line deleted\n" +
			"    1.1     inserted above line 2\n*TYPE WHOLE\n    1.1     inserted above line 2\n    2       The party\n    3       Regards\n[EOB]\n",
		"%EDT-F-OPENIN, error opening DUA1:[ALICE]LETTER.JOU; as input\n-RMS-E-FNF, file not found\n$ WRITE SYS$OUTPUT $STATUS\n%X1085109C\n",
		"EDIT/EDT/RECOVER/NOJOURNAL LETTER.TXT\nINSERT 1;kept\nQUIT/SAVE\n\n    1       Dear Pat,\n*QUIT",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no\n%q\nin the transcript:\n%s", want, out)
		}
	}

	// /NOJOURNAL kept the QUIT/SAVE's journal, the one version.
	if got := s.Dispatch("DIRECTORY/NOHEADING/NOTRAILING DUA1:[ALICE]*.JOU"); got != "DUA1:[ALICE]LETTER.JOU;1\n" {
		t.Errorf("the journals left: %q", got)
	}
}
