package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/testproc"
)

// fairCopyBound is the most files ALICE's COPY may copy between BOB's
// typing a command and its end (docs/planning/PHASE-146 - commands in
// Go.md, Decision 10). On the instruction-count clock the COPY gives the
// CPU up every 64th yield point (dclshell's yieldEvery), and it passes at
// least one per file, so BOB has the CPU within 64 files of his typing;
// his command is short, and then is seen done at the COPY's next look.
// Twice that leaves room, and is still under half the COPY.
const fairCopyBound = 2 * 64

// carol is a third user, who keeps the CPU busy in TestFairness.
var carol = corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3}

// TestFairness: a session's short command isn't held up by another user's
// long ones (Decision 10). ALICE runs a long COPY, then a compile; BOB
// types SHOW TIME during each. During the COPY his command ends before
// hers, within fairCopyBound of her files; during the compile, it ends
// while her offloaded work is still held at its gate, so before the
// compile does. CAROL runs a DCL loop all the while, at her base
// priority, so that someone always wants the CPU: a command gives it up
// only then, and the harness looks at the scripts only when it does. And
// the boost ALICE's process had from its terminal read wears off as the
// COPY goes on: each slice it gives up costs it a priority, as a quantum's
// end does (sched.Reschedule), and nothing in the COPY renews it.
func TestFairness(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob, carol}})
	if s.SystemMode() {
		t.Skip("the system loop doesn't look at the scripts in the middle of a command")
	}

	makeYieldSources(t, s)

	g := newGate()
	s.C.OffloadAlways = true
	s.C.OffloadGate = g.wait

	t.Cleanup(g.release)

	// CAROL's loop runs until ALICE, done, makes STOP.FLAG.
	s.WriteFile("DUA1:[CAROL]SPIN.COM",
		`$ SPIN:`,
		`$ IF F$SEARCH("DUA1:[ALICE.SRC]STOP.FLAG") .EQS. "" THEN GOTO SPIN`,
		`$ WRITE SYS$OUTPUT "CAROL STOPS"`)

	s.WriteFile("DUA1:[ALICE]SMALL.PLI",
		"SMALL: PROCEDURE OPTIONS(MAIN);",
		"    PUT SKIP LIST('SMALL');",
		"END SMALL;")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	sch := s.C.RTL.Scheduler()
	alicePID := sched.Handle(a.Env.Process.PID)
	copied := func() int { return countFiles(s, "DUA1:[ALICE.COPY]*.*;*") }

	// Each first types a command of its own, so that all three are at
	// their prompts when ALICE's COPY and CAROL's loop are typed, together.
	// From then on someone always wants the CPU, and the machine is never
	// idle: every later step is a TypeWhen.
	a.Type("CREATE/DIRECTORY/PROTECTION=(W:RE) [.COPY]", "COPY [.SRC]*.TXT [.COPY]")
	b.Type("SHOW DEFAULT")
	c.Type("SHOW DEFAULT", "@SPIN")

	// The COPY: BOB types SHOW TIME once ALICE has copied a few files, and
	// the count is taken again once his SHOW TIME has shown the time.
	typedAt, doneAt := -1, -1

	b.TypeWhen(func() bool {
		if n := copied(); n > 10 {
			typedAt = n

			return true
		}

		return false
	}, "SHOW TIME")
	b.TypeWhen(func() bool {
		_, after, ok := strings.Cut(b.Transcript(), "$ SHOW TIME\n")
		if !ok || !strings.Contains(after, "\n") {
			return false
		}

		doneAt = copied()

		return true
	}, "SHOW DEFAULT")

	// ALICE's compile is typed once her COPY is done; until then her
	// priority is sampled at each look.
	var priorities []int

	base := -1

	a.TypeWhen(func() bool {
		if n := copied(); n < yieldFiles {
			if info, ok := sch.Info(alicePID); ok {
				priorities = append(priorities, info.Priority)
				base = info.Base
			}
		}

		_, after, ok := strings.Cut(a.Transcript(), "$ COPY [.SRC]*.TXT [.COPY]\n")

		return ok && strings.Contains(after, "$ ")
	}, "PLI SMALL")

	always := func() bool { return true }

	a.TypeWhen(always, `WRITE SYS$OUTPUT "COMPILED"`)
	a.TypeWhen(always, "COPY ONE.TXT [.SRC]STOP.FLAG")
	a.TypeWhen(always, "LOGOUT")
	c.TypeWhen(func() bool { return strings.Contains(c.Transcript(), "\nCAROL STOPS\n") }, "LOGOUT")

	// The compile: BOB types SHOW TIME once ALICE's work is held, and the
	// work is let go once his command is done.
	heldWhenDone := false

	b.TypeWhen(g.reached, "SHOW TIME")
	b.TypeWhen(func() bool {
		_, after, ok := strings.Cut(b.Transcript(), "$ SHOW TIME\n")
		if !ok {
			return false
		}

		_, after, ok = strings.Cut(after, "$ SHOW TIME\n")
		if !ok || !strings.Contains(after, "\n") {
			return false
		}

		heldWhenDone = !strings.Contains(a.Transcript(), "COMPILED")

		g.release()

		return true
	}, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	if typedAt < 0 || doneAt < 0 {
		t.Fatalf("BOB's SHOW TIME wasn't typed and done during the COPY (%d, %d)", typedAt, doneAt)
	}

	if doneAt >= yieldFiles || doneAt-typedAt > fairCopyBound {
		t.Errorf("BOB's SHOW TIME, typed with %d files copied, was done with %d: over %d of %d", typedAt, doneAt, fairCopyBound, yieldFiles)
	}

	// Her priority starts boosted, never rises, falls a step at a time, and
	// stays at or above her base.
	if len(priorities) < 2 || priorities[0] <= base || priorities[len(priorities)-1] >= priorities[0] {
		t.Errorf("ALICE's priority during the COPY: %v, her base %d", priorities, base)
	}

	for i := 1; i < len(priorities); i++ {
		if d := priorities[i-1] - priorities[i]; d < 0 || d > 1 || priorities[i] < base {
			t.Errorf("ALICE's priority during the COPY: %v, her base %d", priorities, base)

			break
		}
	}

	if !heldWhenDone {
		t.Error("BOB's SHOW TIME during the compile was done only after it")
	}

	if got := a.Transcript(); !strings.Contains(got, "\nCOMPILED\n") || strings.Contains(got, "-E-") {
		t.Errorf("ALICE's commands:\n%s", got)
	}

	if got := c.Transcript(); !strings.Contains(got, "\nCAROL STOPS\n") {
		t.Errorf("CAROL's loop:\n%s", got)
	}

	if t.Failed() {
		t.Logf("BOB:\n%s", b.Transcript())
	}
}

// TestSessionBasePriority: a session's process is scheduled at its
// account's priority, the base SHOW PROCESS shows (4), not at the base
// $CREPRC gave the job controller's request for it, which names none (0).
func TestSessionBasePriority(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	info, ok := s.C.RTL.Scheduler().Info(sched.Handle(a.Env.Process.PID))
	if !ok {
		t.Fatal("ALICE's process isn't in the scheduler")
	}

	if want := int(a.Env.Process.BasePriority); info.Base != want || want != 4 {
		t.Errorf("ALICE's process is scheduled at base %d; its base priority is %d, want 4", info.Base, want)
	}
}

// TestTypingDuringLoneCopy: a line typed at an idle prompt while another
// user's COPY is the only work is answered during the COPY. Nothing else
// is computable then, so the COPY's yield points must look at what was
// typed themselves (the System's PollEvents): the scheduler, which would,
// isn't asked while the COPY holds the CPU. (The author's case: a SPAWN/
// NOWAIT COPY of 3,600 files, and SHOW TIME typed at the console, answered
// only when the COPY was done.)
func TestTypingDuringLoneCopy(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})
	if s.SystemMode() {
		t.Skip("the system loop doesn't look at the scripts in the middle of a command")
	}

	makeYieldSources(t, s)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	copied := func() int { return countFiles(s, "DUA1:[ALICE.COPY]*.*;*") }

	a.Type("CREATE/DIRECTORY/PROTECTION=(W:RE) [.COPY]", "COPY [.SRC]*.TXT [.COPY]", "LOGOUT")
	b.Type("SHOW DEFAULT")

	typedAt, doneAt := -1, -1

	b.TypeWhen(func() bool {
		if n := copied(); n > 10 {
			typedAt = n

			return true
		}

		return false
	}, "SHOW TIME")
	b.TypeWhen(func() bool {
		_, after, ok := strings.Cut(b.Transcript(), "$ SHOW TIME\n")
		if !ok || !strings.Contains(after, "\n") {
			return false
		}

		doneAt = copied()

		return true
	}, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	if typedAt < 0 || doneAt < 0 || doneAt >= yieldFiles || doneAt-typedAt > fairCopyBound {
		t.Errorf("BOB's SHOW TIME, typed with %d files copied, was done with %d (of %d)\n%s", typedAt, doneAt, yieldFiles, b.Transcript())
	}
}
