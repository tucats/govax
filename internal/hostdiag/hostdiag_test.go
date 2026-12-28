package hostdiag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/hostlock"
)

func file(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func read(t *testing.T, path string) string {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// TestLocked: a refusal is reported with its holder, once until the
// holder changes, its repeats counted in the log.
func TestLocked(t *testing.T) {
	hostlock.SetProcess(hostlock.Process{Directory: t.TempDir(), Profile: "other", Command: "console"})
	defer hostlock.SetProcess(hostlock.Process{})

	log := filepath.Join(t.TempDir(), LogName)
	now := time.Now()
	r := &Reporter{Log: NewLog(log, nil), Profile: "mine", Now: func() time.Time { return now }}
	path := file(t, "qman.json.manager")

	hold := func() *hostlock.Lock {
		l, err := hostlock.TryLock(path)
		if err != nil {
			t.Fatal(err)
		}

		return l
	}

	first := hold()

	got := r.Locked(path, "the queue manager cannot run in this session")
	if len(got) != 3 || got[0] != `%GOVAX-I-HOSTLOCK, "`+path+`" is locked` ||
		got[1] != "-GOVAX-I-REASON, the queue manager cannot run in this session" ||
		!strings.HasPrefix(got[2], "-GOVAX-I-HOLDER, held by this process (console), profile other, since ") {
		t.Fatalf("the report:\n%s", strings.Join(got, "\n"))
	}

	for range 50 {
		if again := r.Locked(path, "x"); again != nil {
			t.Fatalf("a repeat was reported: %q", again)
		}
	}

	now = now.Add(repeatAfter)

	if again := r.Locked(path, "x"); again == nil {
		t.Error("five minutes later it wasn't reported again")
	}

	_ = first.Close()

	second := hold()
	defer second.Close()

	if again := r.Locked(path, "x"); again == nil {
		t.Error("a new holder wasn't reported")
	}

	r.Obtained(path)

	if again := r.Locked(path, "x"); again == nil {
		t.Error("a refusal after the lock was obtained wasn't reported")
	}

	text := read(t, log)
	if n := strings.Count(text, "HOSTLOCK"); n != 4 {
		t.Errorf("%d reports logged, want 4:\n%s", n, text)
	}

	if !strings.Contains(text, "refused 50 more times") || !strings.Contains(text, "HOSTFREE") {
		t.Errorf("the log:\n%s", text)
	}
}

// TestLogOnly: a one-shot command's report is logged and not shown.
func TestLogOnly(t *testing.T) {
	log := filepath.Join(t.TempDir(), LogName)
	r := &Reporter{Log: NewLog(log, nil), LogOnly: true}

	if got := r.Locked(file(t, "a"), "why"); got != nil {
		t.Errorf("shown: %q", got)
	}

	if text := read(t, log); !strings.Contains(text, "the holder of the lock is not known") {
		t.Errorf("the log: %s", text)
	}

	if info, _ := os.Stat(log); info.Mode().Perm()&0o077 != 0 {
		t.Errorf("the log's mode is %v", info.Mode())
	}
}

// TestLogTurnsOver: a log past its limit is kept as .old.
func TestLogTurnsOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), LogName)
	l := NewLog(path, nil)
	l.max = 10

	l.Write("the first line")
	l.Write("the second")

	if text := read(t, path+".old"); !strings.Contains(text, "first") {
		t.Errorf("the old log: %s", text)
	}

	if text := read(t, path); !strings.Contains(text, "second") || strings.Contains(text, "first") {
		t.Errorf("the log: %s", text)
	}
}

// TestPrintable: a file's name can't write to the terminal, or begin a
// line of the log.
func TestPrintable(t *testing.T) {
	r := &Reporter{}

	got := strings.Join(r.Locked("a\x1b[2J\nb\x9b", "why"), "|")
	if strings.ContainsAny(got, "\x1b\n\u009b") {
		t.Errorf("%q", got)
	}
}

// TestNil: no reporter reports nothing.
func TestNil(t *testing.T) {
	var r *Reporter

	r.Obtained("a")
	r.Detail("a")

	if r.Locked("a", "b") != nil || r.NoLocks("a") != nil || r.Waiting("a", nil) != nil {
		t.Error("a nil Reporter reported")
	}
}

// TestLockedSpellings: a file spelled another way is no new one to
// report, and the report names it in full.
func TestLockedSpellings(t *testing.T) {
	r := &Reporter{}
	path := file(t, "w.dsk")
	dir, name := filepath.Split(path)

	if got := r.Locked(dir+"././"+name, "x"); len(got) == 0 || !strings.Contains(got[0], `"`+path+`"`) {
		t.Errorf("the report: %q", got)
	}

	if got := r.Locked(dir+"./"+name, "x"); got != nil {
		t.Errorf("reported again: %q", got)
	}
}

// TestProcessFailed: a process's failure is reported with govax's own
// error as its cause, once for each kind of failure of each user, the
// repeats counted in the log; another user's, and another kind, are
// reported apart.
func TestProcessFailed(t *testing.T) {
	log := filepath.Join(t.TempDir(), LogName)
	now := time.Now()
	r := &Reporter{Log: NewLog(log, nil), Now: func() time.Time { return now }}

	const outcome = "its image was ended in user mode with SS$_BUGCHECK"

	got := r.ProcessFailed(0x303, "ALICE", 0x7FFEE118, outcome, "rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with\x07 nothing")

	want := []string{
		"%GOVAX-E-PROCFAIL, process 00000303 of user ALICE failed at PC 7FFEE118",
		"-GOVAX-I-REASON, " + outcome,
		"-GOVAX-I-CAUSE, rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with? nothing",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the report:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The same failure, at another stack pointer and in another process
	// of ALICE's, is the same kind.
	for i := range 50 {
		cause := "rtl: SYS$SRCHANDLER reached at SP 7FDF" + strings.Repeat("A", 4-i%2) + strings.Repeat("0", i%2) + " with\x07 nothing"
		if again := r.ProcessFailed(0x304+uint32(i), "ALICE", 0x7FFEE118, outcome, cause); again != nil {
			t.Fatalf("a repeat was reported: %q", again)
		}
	}

	if other := r.ProcessFailed(0x305, "BOB", 0x7FFEE118, outcome, "rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with nothing"); other == nil {
		t.Error("another user's failure wasn't reported")
	}

	if other := r.ProcessFailed(0x303, "ALICE", 0x7FFEDE1A, outcome, "GOVAX-S-HALTED, CPU halted"); other == nil {
		t.Error("another kind of failure wasn't reported")
	}

	now = now.Add(repeatAfter)

	if again := r.ProcessFailed(0x303, "ALICE", 0x7FFEE118, outcome, "rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with\x07 nothing"); again == nil {
		t.Error("five minutes later it wasn't reported again")
	}

	text := read(t, log)
	if strings.Count(text, "PROCFAIL") != 4 || !strings.Contains(text, "(the same kind of failure happened 50 more times)") {
		t.Errorf("the log:\n%s", text)
	}
}

// TestProcessFailedKinds: a user whose failures are of ever new kinds
// (a cause that names something the program chose) has maxFailureKinds
// of them reported apart, and the rest together: the console can't be
// filled, nor the Reporter's memory.
func TestProcessFailedKinds(t *testing.T) {
	now := time.Now()
	r := &Reporter{Now: func() time.Time { return now }}

	reported := 0

	for i := range 500 {
		name := strings.Repeat("X", i%20+1) + strings.Repeat("Y", i/20+1)
		if r.ProcessFailed(0x303, "ALICE", 0, "x", "can't use "+name) != nil {
			reported++
		}
	}

	if reported != maxFailureKinds+1 {
		t.Errorf("%d failures reported, want %d", reported, maxFailureKinds+1)
	}

	if n := len(r.told); n != maxFailureKinds+1 {
		t.Errorf("the Reporter remembers %d failures, want %d", n, maxFailureKinds+1)
	}

	// Once the time has passed and they have been reported again, the old
	// kinds are forgotten.
	now = now.Add(2 * repeatAfter)

	if r.ProcessFailed(0x303, "ALICE", 0, "x", "something new") == nil {
		t.Error("a new kind wasn't reported after the others' time had passed")
	}
}

// TestFailureKind: a cause's kind leaves out its numbers, decimal and
// hexadecimal, and nothing else.
func TestFailureKind(t *testing.T) {
	for cause, want := range map[string]string{
		"rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with no condition": "rtl: SYS$SRCHANDLER reached at SP # with no condition",
		"can't read the call frame at FFFFDEAF":                        "can't read the call frame at #",
		"frame 0000ABCD isn't outside frame 7FE00000":                  "frame # isn't outside frame #",
		"GOVAX-S-HALTED, CPU halted":                                   "GOVAX-S-HALTED, CPU halted",
		"LIB$SIGNAL can't signal 12 times, DEAD or not":                "LIB$SIGNAL can't signal # times, DEAD or not",
	} {
		if got := failureKind(cause); got != want {
			t.Errorf("failureKind(%q) = %q, want %q", cause, got, want)
		}
	}
}
