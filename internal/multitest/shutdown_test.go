package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// shutdownQuestion is the console's LOGOUT question with n users.
func shutdownQuestion(users string) string {
	return "$ LOGOUT\nThis will shut down the system and log out " + users + ". Shut down? (Y or N) [N]: "
}

// TestShutdown: a multiuser system shuts down with two users logged in
// and a batch job executing (docs/planning/PHASE-145 - the system
// loop.md, Decision 7). The operator's LOGOUT counts three users; with
// the job executing, Yes asks the batch jobs' question, whose No goes
// back to the prompt; Yes to both shuts down: each user is sent the
// notice, deleted with no LOGOUT report, and the line hung up; the job is
// ended, the console told; and the console session goes last, leaving
// process 1 alone.
func TestShutdown(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true, Homes: true, Accounts: []corevms.UserAccount{alice, bob}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]LONG.COM", "$ WAIT 00:30:00")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START SHUT145_Q",
		"SUBMIT/QUEUE=SHUT145_Q/NOPRINTER/USER=ALICE DUA1:[ALICE]LONG.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	users := map[string]*multitest.Line{}

	for _, name := range []string{"ALICE", "BOB"} {
		l, err := s.Login(name)
		if err != nil {
			t.Fatal(err)
		}

		l.Type(`WRITE SYS$OUTPUT "` + name + ` HERE"`)
		users[name] = l
	}

	op.Type(
		"SHOW SYSTEM",
		"LOGOUT", "Y", "N",
		`WRITE SYS$OUTPUT "STILL UP"`,
		"LOGOUT", "Y", "Y")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if !s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("no shutdown asked for:\n%s", op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()

	jobs := "Y\n%GOVAX-W-JOBSEXECUTING, 1 batch job executing - ending govax ends it\nEnd it and exit? (Y or N) [N]: "

	for _, want := range []string{
		"BATCH_1",
		shutdownQuestion("3 users") + jobs + "N\n$ WRITE SYS$OUTPUT \"STILL UP\"\nSTILL UP\n",
		shutdownQuestion("3 users") + jobs + "Y\n%GOVAX-I-JOBSENDED, batch jobs requeued to restart: 0, ended (queue reset): 1\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, corevms.ShutdownNotice) {
		t.Errorf("the console was sent the notice:\n%s", got)
	}

	for name, l := range users {
		text := l.Transcript()

		if !strings.Contains(text, name+" HERE\n") || !strings.Contains(text, "\n"+corevms.ShutdownNotice+"\n") {
			t.Errorf("%s's transcript has no notice:\n%s", name, text)
		}

		if strings.Contains(text, "logged out at") {
			t.Errorf("%s's session wrote a LOGOUT report:\n%s", name, text)
		}

		if !l.Env.Deleted || !l.Terminal().HungUp() {
			t.Errorf("%s: deleted %v, line hung up %v", name, l.Env.Deleted, l.Terminal().HungUp())
		}
	}

	if left := s.C.RTL.System.Processes(); len(left) != 1 {
		t.Errorf("%d processes are left after the shutdown, want process 1 alone", len(left))
	}

	if n := s.C.RTL.System.ExecutingJobs(); n != 0 {
		t.Errorf("%d batch jobs still executing", n)
	}
}

// TestShutdownInCommand: a shutdown asked for while a user's image
// computes (as SIGTERM asks, from a goroutine of its own) stops the loop
// at once, and the shutdown deletes the user in the middle of the
// command.
func TestShutdownInCommand(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]SPIN.MAR",
		"        .TITLE  SPIN",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO SPIN", "LINK SPIN", "RUN SPIN")

	sys := s.C.RTL.System

	// Once RUN SPIN has been typed and the image has computed a while,
	// the request comes from another goroutine, as a signal's does.
	go func() {
		for !strings.Contains(a.Transcript(), "$ RUN SPIN\n") {
			time.Sleep(10 * time.Millisecond)
		}

		time.Sleep(100 * time.Millisecond)
		sys.RequestShutdown()
	}()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if !sys.ShutdownRequested() {
		t.Fatalf("the run ended with no shutdown asked for:\n%s", a.Transcript())
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}

	got := a.Transcript()
	if !strings.Contains(got, "$ RUN SPIN\n") || !strings.Contains(got, "\n"+corevms.ShutdownNotice+"\n") {
		t.Errorf("ALICE's transcript:\n%s", got)
	}

	if !a.Env.Deleted || !a.Terminal().HungUp() {
		t.Errorf("ALICE: deleted %v, line hung up %v", a.Env.Deleted, a.Terminal().HungUp())
	}
}

// TestShutdownConsoleHangUp: the end of the console's input is a
// shutdown without the questions.
func TestShutdownConsoleHangUp(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`WRITE SYS$OUTPUT "HELLO"`)
	op.PressHangUp()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if !s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("the console's hang-up asked for no shutdown:\n%s", op.Transcript())
	}

	if op.Env.Deleted {
		t.Error("the console session went before the shutdown")
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	if got := op.Transcript(); strings.Contains(got, "Shut down?") || strings.Contains(got, "logged out at") {
		t.Errorf("the console's hang-up asked, or wrote a report:\n%s", got)
	}

	if !op.Env.Deleted || !a.Env.Deleted {
		t.Errorf("deleted: the console %v, ALICE %v", op.Env.Deleted, a.Env.Deleted)
	}
}

// TestShutdownSiteProcedure: the shutdown runs SYS$MANAGER:SYSHUTDWN.COM
// as SYSTEM, once every user's session has gone and before the console
// session goes, and what it displays appears at the console.
func TestShutdownSiteProcedure(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	for _, cmd := range []string{"CREATE/DIRECTORY DUA1:[MGR145]", "DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[MGR145]"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[MGR145]SYSHUTDWN.COM",
		`$ WRITE SYS$OUTPUT "SITE SHUTDOWN AS ", F$GETJPI("","USERNAME")`,
		`$ CTX = ""`,
		`$ N = 0`,
		`$ LOOP:`,
		`$ PID = F$PID(CTX)`,
		`$ IF PID .EQS. "" THEN GOTO DONE`,
		`$ IF F$GETJPI(PID,"USERNAME") .EQS. "ALICE" THEN N = N + 1`,
		`$ GOTO LOOP`,
		`$ DONE:`,
		`$ WRITE SYS$OUTPUT "ALICE PROCESSES: ", N`)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("LOGOUT", "Y")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()
	for _, want := range []string{"\nSITE SHUTDOWN AS SYSTEM", "\nALICE PROCESSES: 0\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if !a.Env.Deleted || !op.Env.Deleted {
		t.Errorf("deleted: ALICE %v, the console %v", a.Env.Deleted, op.Env.Deleted)
	}
}

// TestShutdownOperatorLog: the operator log, begun by OPCOM's first
// message, opens with the records VMS writes at boot, and the shutdown
// closes it with VMS's last messages, which the console shows too, as
// VMS V7.1's SHUTDOWN did (testdata/tt143's log; docs/planning/PHASE-151
// - multiuser close-out.md, step 6g).
func TestShutdownOperatorLog(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true, Homes: true})

	for _, cmd := range []string{"CREATE/DIRECTORY DUA1:[MGR151]", "DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[MGR151]"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`REQUEST "the first message"`, "LOGOUT", "Y")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	// At the console: the shutdown's message, the log closed, and the
	// console no longer an operator.
	got := op.Transcript()
	for _, want := range []string{
		"\nMessage from user SYSTEM on GOVAX\n_GOVAX$OPA0:, GOVAX shutdown was requested by the operator.\n",
		"\nLogfile was closed by operator _GOVAX$OPA0:\nLogfile was DUA1:[MGR151]OPERATOR.LOG;1\n",
		"\nOperator _GOVAX$OPA0: has been disabled, username SYSTEM\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	// The file: the opening records, the message, the shutdown, and the
	// closing, in order, and nothing after.
	log := s.Dispatch("TYPE DUA1:[MGR151]OPERATOR.LOG;1")

	at := 0

	for _, want := range []string{
		"\nLogfile has been initialized by operator _GOVAX$OPA0:\nLogfile is DUA1:[MGR151]OPERATOR.LOG;1\n",
		"\nOperator status for operator DUA1:[MGR151]OPERATOR.LOG;1\nCENTRAL,",
		"_GOVAX$OPA0:, the first message\n",
		"\n_GOVAX$OPA0:, GOVAX shutdown was requested by the operator.\n",
		"\nLogfile was closed by operator _GOVAX$OPA0:\nLogfile was DUA1:[MGR151]OPERATOR.LOG;1",
	} {
		i := strings.Index(log[at:], want)
		if i < 0 {
			t.Fatalf("OPERATOR.LOG has no %q after its first %d bytes:\n%s", want, at, log)
		}

		at += i + len(want)
	}

	if strings.Contains(log[at:], "has been disabled") {
		t.Errorf("OPERATOR.LOG goes on after it was closed:\n%s", log)
	}
}

// TestEndSessionOperatorLog: single-user govax's end closes an operator
// log begun, with the closing record in the file alone (step 6g).
func TestEndSessionOperatorLog(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true})

	for _, cmd := range []string{
		"CREATE/DIRECTORY DUA1:[MGR151]", "DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[MGR151]",
		`REQUEST "single-user"`,
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.C.EndSession()

	log := s.Dispatch("TYPE DUA1:[MGR151]OPERATOR.LOG;1")
	for _, want := range []string{
		"\nLogfile has been initialized by operator _GOVAX$OPA0:\n",
		", single-user\n",
		"\nLogfile was closed by operator _GOVAX$OPA0:\nLogfile was DUA1:[MGR151]OPERATOR.LOG;1",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("OPERATOR.LOG has no %q:\n%s", want, log)
		}
	}

	if strings.Contains(log, "shutdown was requested") {
		t.Errorf("OPERATOR.LOG has a shutdown message:\n%s", log)
	}
}
