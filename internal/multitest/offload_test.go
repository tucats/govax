package multitest_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// gate holds a command's offloaded work until the test opens it
// (dclshell's Interpreter.OffloadGate). held counts the works that have
// reached it.
type gate struct {
	open chan struct{}
	once sync.Once

	mu   sync.Mutex
	held int
}

func newGate() *gate { return &gate{open: make(chan struct{})} }

// wait is the gate itself, on the work's goroutine.
func (g *gate) wait() {
	g.mu.Lock()
	g.held++
	g.mu.Unlock()

	<-g.open
}

// reached reports whether a work has reached the gate.
func (g *gate) reached() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.held > 0
}

// release opens the gate, once.
func (g *gate) release() { g.once.Do(func() { close(g.open) }) }

// offloadSystem is a System whose compiles are offloaded, with the
// instruction-count clock, and held at g, and with ALICE's INC.PLI, which
// includes DECL.PLI, and her procedure COMP.COM, which compiles it and then
// says AFTER THE COMPILE.
func offloadSystem(t *testing.T, g *gate) *multitest.System {
	t.Helper()

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})
	s.C.OffloadAlways = true
	s.C.OffloadGate = g.wait

	t.Cleanup(g.release)

	s.WriteFile("DUA1:[ALICE]INC.PLI",
		"INC: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE 'DECL.PLI';",
		"    PUT SKIP LIST(X);",
		"END INC;")
	s.WriteFile("DUA1:[ALICE]DECL.PLI",
		"    DECLARE X FIXED BINARY(31) INITIAL(42);")
	s.WriteFile("DUA1:[ALICE]COMP.COM",
		`$ PLI INC`,
		`$ WRITE SYS$OUTPUT "AFTER THE COMPILE"`)

	return s
}

// TestOffloadedCompile: a PL/I compile runs offloaded (docs/planning/PHASE-146
// - commands in Go.md, Decision 3). While its work is held, ALICE's process
// waits and BOB's command runs to its end; then the work goes on, reads the
// file its %INCLUDE names through the baton, and the object is written.
func TestOffloadedCompile(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	g := newGate()
	s := offloadSystem(t, g)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("PLI INC", "LINK INC", "RUN INC", "LOGOUT")

	// BOB's command is typed once ALICE's compile is held; once it is done,
	// the compile goes on.
	b.TypeWhen(g.reached, `WRITE SYS$OUTPUT "BOB WAS HERE"`)
	b.TypeWhen(func() bool {
		if !strings.Contains(b.Transcript(), "\nBOB WAS HERE\n") {
			return false
		}

		g.release()

		return true
	}, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	got := a.Transcript()
	if strings.Contains(got, "-E-") || strings.Contains(got, "-F-") {
		t.Errorf("ALICE's compile failed:\n%s", got)
	}

	if !strings.Contains(got, "42") {
		t.Errorf("INC didn't run:\n%s", got)
	}

	if !strings.Contains(b.Transcript(), "BOB WAS HERE") {
		t.Errorf("BOB's command didn't run:\n%s", b.Transcript())
	}
}

// TestControlYDuringOffload: a Ctrl/Y typed while a procedure's compile is
// offloaded doesn't end the compile (Decision 4): it is acted on after it,
// the object made and the procedure's next line not run.
func TestControlYDuringOffload(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	g := newGate()
	s := offloadSystem(t, g)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("@COMP")
	a.TypeWhen(g.reached, "\x19")
	a.TypeWhen(func() bool {
		g.release()

		return true
	}, "EXIT")
	a.Type("DIRECTORY/TOTAL INC.OBJ", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	if strings.Contains(got, "AFTER THE COMPILE") {
		t.Errorf("the procedure went on after the Ctrl/Y:\n%s", got)
	}

	if !strings.Contains(got, "Total of 1 file.") {
		t.Errorf("the compile didn't make its object:\n%s", got)
	}
}

// TestDeletedDuringOffload: a session whose line drops while its compile is
// offloaded is deleted (Decision 4). The work, let go after, finds its
// command gone at its %INCLUDE and stops; nothing is written, and BOB's
// session goes on.
func TestDeletedDuringOffload(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	g := newGate()
	s := offloadSystem(t, g)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	pid := a.Env.Process.PID

	a.Type("PLI INC")
	a.HangUpWhen(g.reached)

	// BOB waits until ALICE's process is gone, then lets the work go.
	b.TypeWhen(func() bool {
		if _, ok := s.C.RTL.FindProcess(pid); ok {
			return false
		}

		g.release()

		return true
	}, "DIRECTORY/TOTAL DUA1:[ALICE]INC.OBJ")
	b.Type(`WRITE SYS$OUTPUT "BOB GOES ON"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	got := b.Transcript()

	if strings.Contains(got, "Total of") {
		t.Errorf("the abandoned compile wrote its object:\n%s", got)
	}

	if !strings.Contains(got, "\nBOB GOES ON\n") {
		t.Errorf("BOB's session didn't go on:\n%s", got)
	}
}
