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
