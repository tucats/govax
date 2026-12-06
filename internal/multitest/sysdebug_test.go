package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSysDebug is SYSDEBUG in a multiuser system (docs/planning/PHASE-149
// - debugger in any process.md, subtask 6): refused without CMKRNL and
// in a session other than the console's; at the console, the machine
// debugger, its DBG> at the console's terminal, which reads system space
// that a user's debugger can't, has the machine's commands, and on EXIT
// gives the console session its prompt back with the system running, as
// another user's commands show.
func TestSysDebug(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	cmkrnl, _ := corevms.PrivilegeMask("CMKRNL")
	oper := alice
	oper.Privileges = cmkrnl

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{oper, bob}})

	op, err := s.LoginConsole("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	user, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	// The console session's hardware PCB, a kernel-only page of system
	// space.
	pcb := fmt.Sprintf("%08X", op.Env.Stacks.PCB)

	// BOB types a command while the console is at DBG>: it waits, the
	// machine frozen, until SYSDEBUG's EXIT.
	var ranWhileFrozen, typed bool

	user.Type("SYSDEBUG")
	user.TypeWhen(func() bool { return strings.Contains(op.Transcript(), "DBG> EXAMINE") }, `WRITE SYS$OUTPUT "BOB RAN"`)
	user.Type("LOGOUT")

	op.Type("SYSDEBUG", "SET PROCESS/PRIVILEGES=CMKRNL", "SYSDEBUG", "EXAMINE "+pcb)
	op.TypeWhen(func() bool {
		if !strings.Contains(user.Transcript(), `$ WRITE SYS$OUTPUT "BOB RAN"`) {
			return false
		}

		typed, ranWhileFrozen = true, strings.Contains(user.Transcript(), "\nBOB RAN\n")

		return true
	}, "SHOW QUANTUM")
	op.Type("SET BREAK/FAULT=4", "CANCEL BREAK/FAULT=4", "SHOW PROCESS", "EXIT", `WRITE SYS$OUTPUT "BACK ", $STATUS`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), user.Transcript())
	}

	if !typed || ranWhileFrozen {
		t.Errorf("BOB's command was typed %v, and ran while SYSDEBUG held the machine %v", typed, ranWhileFrozen)
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got, theirs := op.Transcript(), user.Transcript()

	for _, want := range []string{
		"$ SYSDEBUG\n%SYSTEM-F-NOPRIV, ",
		"DBG> EXAMINE " + pcb + "\n" + pcb + ":",
		"DBG> SHOW QUANTUM\n",
		"DBG> EXIT\n$ WRITE SYS$OUTPUT \"BACK \", $STATUS\nBACK %X",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q", want)
		}
	}

	if strings.Contains(got, "NOACCESSR") || strings.Contains(got, "SYSDEBUG command") {
		t.Error("SYSDEBUG refused a machine command or a read")
	}

	if t.Failed() {
		t.Logf("the console:\n%s", got)
	}

	for _, want := range []string{
		"$ SYSDEBUG\n%VAX-E-NOTOPER, SYSDEBUG is the operator's: give it at the console\n",
		"\nBOB RAN\n",
	} {
		if !strings.Contains(theirs, want) {
			t.Errorf("the user's transcript has no %q:\n%s", want, theirs)
		}
	}
}
