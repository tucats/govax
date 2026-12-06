package multitest_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// yieldFiles is how many files the tests of a long COPY copy: several times
// the yield points a command passes, with the instruction-count clock,
// before it gives the CPU up (dclshell's yieldEvery, 64).
const yieldFiles = 300

// makeYieldSources makes DUA1:[ALICE.SRC], holding yieldFiles small files
// that everyone may read, and DUA1:[ALICE]LONG.COM, a procedure that copies
// them and then says AFTER THE COPY.
func makeYieldSources(t *testing.T, s *multitest.System) {
	t.Helper()

	s.WriteFile("DUA1:[ALICE]ONE.TXT", "ONE LINE")
	s.WriteFile("DUA1:[ALICE]MAKE.COM",
		`$ N = 0`,
		`$ LOOP:`,
		`$ N = N + 1`,
		`$ COPY DUA1:[ALICE]ONE.TXT DUA1:[ALICE.SRC]F'N'.TXT`,
		`$ IF N .LT. `+strconv.Itoa(yieldFiles)+` THEN GOTO LOOP`)
	s.WriteFile("DUA1:[ALICE]LONG.COM",
		`$ CREATE/DIRECTORY [.COPY2]`,
		`$ COPY [.SRC]*.TXT [.COPY2]`,
		`$ WRITE SYS$OUTPUT "AFTER THE COPY"`)

	for _, cmd := range []string{
		"CREATE/DIRECTORY DUA1:[ALICE.SRC]",
		"@DUA1:[ALICE]MAKE",
		"SET SECURITY/PROTECTION=(W:RE) DUA1:[ALICE.SRC]*.*;*",
		"SET SECURITY/PROTECTION=(W:RE) DUA1:[ALICE]SRC.DIR",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}
}

// countFiles is how many files spec finds, read through the console's RMS
// session (not a DCL command: Line.TypeWhen's condition may run none).
func countFiles(s *multitest.System, spec string) int {
	names, err := s.C.ContainerSession.Search(spec)
	if err != nil {
		return 0
	}

	return len(names)
}

// totalFiles is the count in the first "Total of n files." a transcript
// shows after the text after, -1 for none, and 0 for DIRECTORY's "no files
// found".
func totalFiles(transcript, after string) int {
	_, rest, ok := strings.Cut(transcript, after)
	if !ok {
		return -1
	}

	if m := regexp.MustCompile(`Total of (\d+) files?\.`).FindStringSubmatch(rest); m != nil {
		n, _ := strconv.Atoi(m[1])

		return n
	}

	if strings.Contains(rest, "-W-NOFILES") {
		return 0
	}

	return -1
}

// TestCommandYieldsMidCopy: a COPY of many files gives the CPU up at its
// yield points (docs/planning/PHASE-146 - commands in Go.md, Decision 2), so
// another user's command, typed with it, runs to its end while the COPY is
// partway: BOB's DIRECTORY of the COPY's output directory finds some of its
// files, not none and not all. The COPY then finishes.
func TestCommandYieldsMidCopy(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})
	makeYieldSources(t, s)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	// Each first types a command of its own, so that both are at their
	// prompts when the COPY and the DIRECTORY are typed, together.
	a.Type("CREATE/DIRECTORY/PROTECTION=(W:RE) [.COPY]")
	b.Type("SHOW DEFAULT")

	a.Type("COPY [.SRC]*.TXT [.COPY]", "DIRECTORY/TOTAL [.COPY]", "LOGOUT")
	b.Type("DIRECTORY/TOTAL DUA1:[ALICE.COPY]", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	during := totalFiles(b.Transcript(), "$ DIRECTORY/TOTAL DUA1:[ALICE.COPY]")
	if during <= 0 || during >= yieldFiles {
		t.Errorf("BOB's DIRECTORY during the COPY found %d files, want some of %d:\n%s", during, yieldFiles, b.Transcript())
	}

	if after := totalFiles(a.Transcript(), "$ DIRECTORY/TOTAL [.COPY]"); after != yieldFiles {
		t.Errorf("the COPY made %d files, want %d:\n%s", after, yieldFiles, a.Transcript())
	}
}

// TestControlYDuringLongCopy: a Ctrl/Y typed while a procedure's long COPY
// runs is acted on when the COPY is done (Decision 2): every file is
// copied, and the procedure is then interrupted, its next line not run.
// It is typed at one of the COPY's yield points, which the harness sees
// only without the system loop (Line.TypeWhen), and only when another
// process wants the CPU: BOB runs a COPY of his own meanwhile.
func TestControlYDuringLongCopy(t *testing.T) {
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

	// A COPY gives the CPU up only to another process that wants it: BOB
	// copies the same files meanwhile, typed with ALICE's procedure.
	a.Type("SHOW DEFAULT")
	b.Type("CREATE/DIRECTORY [.COPY]")
	b.Type("COPY DUA1:[ALICE.SRC]*.TXT [.COPY]", "LOGOUT")

	a.Type("@LONG")
	// The key is typed once the COPY has made some of its files, which the
	// console counts at each of the COPY's yield points.
	typedAt := -1

	a.TypeWhen(func() bool {
		typedAt = countFiles(s, "DUA1:[ALICE.COPY2]*.*;*")

		return typedAt > 0
	}, "\x19")
	a.Type("EXIT", "DIRECTORY/TOTAL [.COPY2]", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	if strings.Contains(got, "AFTER THE COPY") {
		t.Error("the procedure went on after the Ctrl/Y")
	}

	// The key was typed while the COPY ran, and the COPY still made every
	// file: the key was acted on after it.
	if typedAt <= 0 || typedAt >= yieldFiles {
		t.Errorf("the Ctrl/Y was typed with %d files copied, not while the COPY ran", typedAt)
	}

	if after := totalFiles(got, "$ DIRECTORY/TOTAL [.COPY2]"); after != yieldFiles {
		t.Errorf("the COPY made %d files, want %d", after, yieldFiles)
	}

	if t.Failed() {
		t.Logf("transcript:\n%s", got)
	}
}

// TestDeletedDuringYield: a session deleted while its long COPY has given the
// CPU up (its line hung up) unwinds its command, and leaves the volume
// usable: what it had made of its output directory is there, and BOB copies
// into that directory, and lists it, after.
func TestDeletedDuringYield(t *testing.T) {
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

	pid := a.Env.Process.PID

	a.Type("CREATE/DIRECTORY/PROTECTION=(W:RWE) [.COPY]")
	b.Type("CREATE/DIRECTORY [.COPY]")
	b.Type("COPY DUA1:[ALICE.SRC]*.TXT [.COPY]")

	// ALICE's line drops once her COPY has made some of its files.
	stoppedAt := -1

	a.Type("COPY [.SRC]*.TXT [.COPY]")
	a.HangUpWhen(func() bool {
		stoppedAt = countFiles(s, "DUA1:[ALICE.COPY]*.*;*")

		return stoppedAt > 0
	})

	b.Type("COPY DUA1:[ALICE]ONE.TXT DUA1:[ALICE.COPY]BOB.TXT", "DIRECTORY/TOTAL DUA1:[ALICE.COPY]", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	if stoppedAt <= 0 || stoppedAt >= yieldFiles {
		t.Errorf("ALICE's line dropped with %d files copied, not during the COPY", stoppedAt)
	}

	if _, ok := s.C.RTL.FindProcess(pid); ok {
		t.Error("ALICE's process is still there")
	}

	got := b.Transcript()
	if strings.Contains(got, "-E-") || strings.Contains(got, "-F-") {
		t.Errorf("BOB's commands after ALICE's deletion failed:\n%s", got)
	}

	n := totalFiles(got, "$ DIRECTORY/TOTAL DUA1:[ALICE.COPY]")
	if n < stoppedAt+1 || n >= yieldFiles+1 {
		t.Errorf("ALICE.COPY holds %d files after BOB's, want ALICE's %d or a few more, and BOB's:\n%s", n, stoppedAt, got)
	}
}
