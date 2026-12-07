package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// attributeCommands write a process's class attributes, one line each:
// what F$GETJPI says of its mode, job type, creation flags, and terminal,
// and F$MODE.
var attributeCommands = []string{
	`WRITE SYS$OUTPUT "MODE ", F$GETJPI("","MODE"), " ", F$MODE()`,
	`WRITE SYS$OUTPUT "JOBTYPE ", F$GETJPI("","JOBTYPE")`,
	`WRITE SYS$OUTPUT "FLAGS ", F$FAO("%X!XL", F$GETJPI("","CREPRC_FLAGS"))`,
	`WRITE SYS$OUTPUT "TERMINAL ", F$GETJPI("","TERMINAL")`,
}

// rightNames are the names of the environmental identifiers p holds.
func rightNames(p *corevms.Process) []string {
	names := map[uint32]string{
		vmsdef.Symbols["KGB$K_INTERACTIVE_ID"]: "INTERACTIVE",
		vmsdef.Symbols["KGB$K_LOCAL_ID"]:       "LOCAL",
		vmsdef.Symbols["KGB$K_REMOTE_ID"]:      "REMOTE",
		vmsdef.Symbols["KGB$K_BATCH_ID"]:       "BATCH",
	}

	var out []string

	for _, id := range p.Rights {
		if n, ok := names[id.Value]; ok {
			out = append(out, n)
		}
	}

	return out
}

// TestLoginClass is an interactive login's class and what it decides
// (docs/planning/PHASE-144 - interactive processes.md, Decision 9): a
// virtual line's login is remote, its rights INTERACTIVE and REMOTE, its
// job type REMOTE (5); one made local is LOCAL in both (3); either's mode is
// INTERACTIVE, its creation flags PRC$M_INTER (%X400), its terminal its
// unit. Its subprocess has the master's mode and job type, and creation
// flags PRC$M_CLISPEC (%X1000), as VMS 7.1's (testdata/usr144's J and S
// cases).
func TestLoginClass(t *testing.T) {
	testproc.Parallel(t)

	for _, tc := range []struct {
		name    string
		local   bool
		jobType string // JPI$_JOBTYPE: JPI$K_LOCAL 3, JPI$K_REMOTE 5
		rights  string
	}{
		{"remote", false, "5", "INTERACTIVE REMOTE"},
		{"local", true, "3", "INTERACTIVE LOCAL"},
	} {

		t.Run(tc.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{Homes: true, Local: tc.local, Accounts: []corevms.UserAccount{alice}})

			l, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			sub := `SPAWN/NOLOG/PROCESS=ALICE_SUB ` + strings.Join([]string{
				`WRITE SYS$OUTPUT "SUB ", F$GETJPI("","MODE"), " ", F$GETJPI("","JOBTYPE"), " ",`,
				`F$FAO("%X!XL", F$GETJPI("","CREPRC_FLAGS")), " ", F$GETJPI("","TERMINAL")`,
			}, " ")

			l.Type(append(append([]string{}, attributeCommands...), sub, "LOGOUT")...)

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s", err, l.Transcript())
			}

			got := l.Transcript()
			for _, want := range []string{
				"\nMODE INTERACTIVE INTERACTIVE\n",
				"\nJOBTYPE " + tc.jobType + "\n",
				"\nFLAGS %X00000400\n",
				"\nTERMINAL TTA0:\n",
				// A subprocess has no terminal of its own to report, even one
				// spawned on its owner's (VMS V7.1, testdata/mu151's T09).
				"\nSUB INTERACTIVE " + tc.jobType + " %X00001000 \n",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("the session lacks %q:\n%s", strings.TrimSpace(want), got)
				}
			}

			if r := strings.Join(rightNames(l.Env.Process), " "); r != tc.rights {
				t.Errorf("rights %q, want %q", r, tc.rights)
			}
		})
	}
}

// TestLoginShowProcess is SHOW PROCESS in a session: the terminal is the
// unit, which the session's process has allocated, as VMS 7.1 listed the
// console under "Devices allocated" (testdata/usr144).
func TestLoginShowProcess(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("SHOW PROCESS", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	got := l.Transcript()
	for _, want := range []string{"Terminal:           TTA0:", "Devices allocated:", "$TTA0:"} {
		if !strings.Contains(got, want) {
			t.Errorf("SHOW PROCESS lacks %q:\n%s", want, got)
		}
	}
}

// TestSetProcessName is SET PROCESS/NAME, in the session's LOGIN.COM and
// at its prompt, with testdata/usr144's N cases' rules and messages: an
// unquoted name upper case, a quoted one as typed; a name the group has
// refused with DUPLNAM, an empty one or one over 15 characters with
// IVLOGNAM, no value with VALREQ, another process named with OWNPROC.
func TestSetProcessName(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})

	s.WriteFile("DUA1:[ALICE]LOGIN.COM", `$ SET PROCESS/NAME=alice_tta`)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	name := `WRITE SYS$OUTPUT "NAME """, F$GETJPI("","PRCNAM"), """"`

	a.Type(
		name,
		`SET PROCESS/NAME='F$EDIT(F$GETJPI("","USERNAME"),"TRIM")'_'F$GETJPI("","TERMINAL")'`, name,
		`SET PROCESS/NAME="Alice b"`, name,
		`SET PROCESS/NAME=ABCDEFGHIJKLMNO`, name,
		`SET PROCESS/NAME=ABCDEFGHIJKLMNOP`, name,
		`SET PROCESS/NAME=""`, name,
		`SET PROCESS/NAME`, name,
		`SET PROCESS BOB/NAME=X`,
		`SET PROCESS/IDENTIFICATION=00000001/NAME=X`,
		`SET PROCESS/NAME=BOB`, name,
		`SET PROCESS/NAME=_TTA0:`, name,
		"LOGOUT")

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	// ALICE and BOB share group 200, so BOB's name is taken for ALICE
	// while BOB is logged in.
	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	b.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	got := a.Transcript()

	want := []string{
		`NAME "ALICE_TTA"`,
		`NAME "ALICE_TTA0:"`,
		`NAME "Alice b"`,
		`NAME "ABCDEFGHIJKLMNO"`,
		"%SET-E-NOTSET, error modifying process name\n-SYSTEM-F-IVLOGNAM, invalid logical name\n",
		"%DCL-W-VALREQ, missing qualifier or keyword value - supply all required values\n \\NAME\\\n",
		"%SET-F-OWNPROC, the NAME qualifier is only valid for your own process\n",
		"%SET-E-NOTSET, error modifying process name\n-SYSTEM-F-DUPLNAM, duplicate name\n",
		`NAME "_TTA0:"`,
	}

	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("the session lacks %q:\n%s", w, got)
		}
	}

	if n := strings.Count(got, "-SYSTEM-F-IVLOGNAM"); n != 2 {
		t.Errorf("IVLOGNAM %d times, want 2 (16 characters, empty):\n%s", n, got)
	}

	if n := strings.Count(got, "%SET-F-OWNPROC"); n != 2 {
		t.Errorf("OWNPROC %d times, want 2 (a name, /IDENTIFICATION):\n%s", n, got)
	}
}
