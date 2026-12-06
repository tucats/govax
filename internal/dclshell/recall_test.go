package dclshell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// newRecallDispatcher is newTestDispatcher with RECALL bound as the
// console binds it (with no pager), and a function that runs a line as
// one typed at process 1's terminal: dispatched, then recorded in the
// recall buffer as the console's Dispatcher records it.
func newRecallDispatcher(t *testing.T) (typeLine func(line string) error, c *Interpreter) {
	t.Helper()

	d, c := newTestDispatcher(t)
	c.Grammar.Bind("RECALL", func(r *dcl.Result) error { return c.RecallCommand(r, nil) })

	return func(line string) error {
		err := d.Dispatch(line)
		c.RecordCommand(line)

		return err
	}, c
}

// typeAll types each line, failing the test on an error.
func typeAll(t *testing.T, typeLine func(string) error, lines ...string) {
	t.Helper()

	for _, line := range lines {
		if err := typeLine(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
}

// recallAll is what RECALL/ALL writes.
func recallAll(t *testing.T, typeLine func(string) error, out *strings.Builder) string {
	t.Helper()

	out.Reset()

	if err := typeLine("RECALL/ALL"); err != nil {
		t.Fatalf("RECALL/ALL: %v", err)
	}

	return out.String()
}

// TestRecall_all: RECALL/ALL numbers the commands typed, 1 the newest,
// and RECALL itself is never stored (the DCL Dictionary's example 2).
func TestRecall_all(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)

	var out strings.Builder
	c.Out = &out

	typeAll(t, typeLine, `X = 1`, `Y = 2`, `RECALL/ALL`, `show symbol x`)

	got := recallAll(t, typeLine, &out)
	want := "  1 show symbol x\n  2 Y = 2\n  3 X = 1\n"

	if got != want {
		t.Errorf("RECALL/ALL wrote:\n%s\nwant:\n%s", got, want)
	}

	// /ALL with a specifier lists those starting with it, by their own
	// numbers, the case of letters ignored.
	out.Reset()
	typeAll(t, typeLine, `RECALL/ALL y`)

	if got := out.String(); got != "  2 Y = 2\n" {
		t.Errorf("RECALL/ALL y wrote %q", got)
	}
}

// TestRecall_command: RECALL puts a command back for the next command
// line, by number or by its start, the newest with neither; it runs
// nothing.
func TestRecall_command(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)
	typeAll(t, typeLine, `X = 1`, `SHOW SYMBOL X`, `SET NOVERIFY`, `Y = 2`)

	for _, tc := range []struct{ line, want string }{
		{"RECALL", "Y = 2"},
		{"RECALL 1", "Y = 2"},
		{"RECALL 3", "SHOW SYMBOL X"},
		{"RECALL 4", "X = 1"},
		{"RECALL S", "SET NOVERIFY"},  // the newest that starts so
		{"RECALL SH", "SHOW SYMBOL X"}, // a longer start tells them apart
		{"RECALL x", "X = 1"},
	} {
		if err := typeLine(tc.line); err != nil {
			t.Fatalf("%s: %v", tc.line, err)
		}

		if got := c.TakeRecalled(); got != tc.want {
			t.Errorf("%s put back %q, want %q", tc.line, got, tc.want)
		}
	}

	if got := c.TakeRecalled(); got != "" {
		t.Errorf("TakeRecalled a second time gave %q", got)
	}

	// RECALL is never numbered: the commands are still 4.
	if got := len(c.RecallLines()); got != 4 {
		t.Errorf("%d commands in the buffer, want 4", got)
	}
}

// TestRecall_notFound: as VMS 7.3 did it (the author's simh VAX,
// 2026-12-05). With the buffer empty, RECALL and RECALL n do nothing and
// say nothing, and RECALL text is CLI$_CMDNOTFND. With commands in it, a
// number past its end recalls the oldest, and text no command starts with
// is CMDNOTFND; so is 0 (unconfirmed).
func TestRecall_notFound(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)

	for _, line := range []string{"RECALL", "RECALL 2"} {
		if err := typeLine(line); err != nil {
			t.Errorf("%s with an empty buffer: %v", line, err)
		}
	}

	if got := c.TakeRecalled(); got != "" {
		t.Errorf("RECALL of an empty buffer put back %q", got)
	}

	notFound := func(line string) {
		t.Helper()

		err := typeLine(line)
		if !errors.Is(err, vmserrors.New(vmserrors.CLI_CMDNOTFND)) {
			t.Errorf("%s: %v, want CMDNOTFND", line, err)
		}

		if err != nil && !strings.Contains(err.Error(), "DCL-W-CMDNOTFND, command not found - use RECALL/ALL to display saved commands") {
			t.Errorf("%s's message: %s", line, err)
		}

		if got := c.TakeRecalled(); got != "" {
			t.Errorf("%s put back %q", line, got)
		}
	}

	notFound("RECALL DIR")

	typeAll(t, typeLine, `X = 1`, `Y = 2`)

	notFound("RECALL 0")
	notFound("RECALL RECALL")

	// Text that names no verb and no symbol is an undefined symbol, as
	// VMS 7.1's RECALL ZZZ was (testdata/tt143's case C07).
	if err := typeLine("RECALL ZZZ"); !errors.Is(err, vmserrors.New(vmserrors.CLI_UNDSYM)) ||
		!strings.Contains(err.Error(), "DCL-W-UNDSYM, undefined symbol - check validity and spelling\n \\ZZZ\\") {
		t.Errorf("RECALL ZZZ: %v, want UNDSYM", err)
	}

	if err := typeLine("RECALL 55"); err != nil {
		t.Errorf("RECALL 55: %v", err)
	}

	if got := c.TakeRecalled(); got != "X = 1" {
		t.Errorf("RECALL 55 put back %q, want the oldest, X = 1", got)
	}
}

// TestRecall_limit: RECALL numbers the newest RecallLimit commands.
func TestRecall_limit(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)

	for i := 1; i <= RecallLimit+5; i++ {
		typeAll(t, typeLine, fmt.Sprintf("X%d = %d", i, i))
	}

	lines := c.RecallLines()
	if len(lines) != RecallLimit || lines[0] != fmt.Sprintf("X%d = %d", RecallLimit+5, RecallLimit+5) ||
		lines[RecallLimit-1] != "X6 = 6" {
		t.Errorf("RecallLines: %d lines, %q ... %q", len(lines), lines[0], lines[len(lines)-1])
	}

	// The oldest RECALL numbers is the oldest it recalls.
	if err := typeLine(fmt.Sprintf("RECALL %d", RecallLimit+1)); err != nil || c.TakeRecalled() != "X6 = 6" {
		t.Errorf("RECALL past the limit didn't recall X6 = 6: %v", err)
	}
}

// TestRecall_erase: RECALL/ERASE empties the buffer.
func TestRecall_erase(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)
	typeAll(t, typeLine, `X = 1`, `RECALL/ERASE`)

	if got := c.RecallLines(); len(got) != 0 {
		t.Errorf("after RECALL/ERASE the buffer holds %q", got)
	}
}

// TestRecall_files: /OUTPUT writes the buffer oldest first, .LIS by
// default, and /INPUT adds a file's lines, the last the newest (the DCL
// Dictionary's examples 3 and 4); /ERASE empties the buffer before
// /INPUT and after /OUTPUT.
func TestRecall_files(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := t.TempDir()
	t.Chdir(dir)

	typeLine, c := newRecallDispatcher(t)

	var out strings.Builder
	c.Out = &out

	typeAll(t, typeLine, `A = 1`, `B = 2`, "RECALL/OUTPUT=SAVED")

	data, err := os.ReadFile(filepath.Join(dir, "SAVED.LIS"))
	if err != nil {
		t.Fatalf("reading SAVED.LIS: %v", err)
	}

	if got := string(data); got != "A = 1\nB = 2\n" {
		t.Errorf("SAVED.LIS holds %q", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "MORE.LIS"), []byte("DIRECTORY\nRUN AUTHORIZE\n\nSET PROCESS\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	typeAll(t, typeLine, "RECALL/INPUT=MORE")

	got := recallAll(t, typeLine, &out)
	want := "  1 SET PROCESS\n  2 RUN AUTHORIZE\n  3 DIRECTORY\n  4 B = 2\n  5 A = 1\n"

	if got != want {
		t.Errorf("after /INPUT, RECALL/ALL wrote:\n%s\nwant:\n%s", got, want)
	}

	typeAll(t, typeLine, "RECALL/ERASE/INPUT=SAVED.LIS")

	if got := recallAll(t, typeLine, &out); got != "  1 B = 2\n  2 A = 1\n" {
		t.Errorf("after /ERASE/INPUT, RECALL/ALL wrote:\n%s", got)
	}

	typeAll(t, typeLine, "RECALL/ERASE/OUTPUT=LAST.LIS")

	if data, err := os.ReadFile(filepath.Join(dir, "LAST.LIS")); err != nil || string(data) != "A = 1\nB = 2\n" {
		t.Errorf("LAST.LIS: %q, %v", data, err)
	}

	if got := c.RecallLines(); len(got) != 0 {
		t.Errorf("after /ERASE/OUTPUT the buffer holds %q", got)
	}

	if err := typeLine("RECALL/INPUT=*.LIS"); err == nil || !strings.Contains(err.Error(), "WLD") {
		t.Errorf("/INPUT with a wildcard: %v", err)
	}
}

// TestRecall_conflicts: a specifier with any qualifier but /ALL, and
// /INPUT or /OUTPUT with /ALL or /PAGE, are refused.
func TestRecall_conflicts(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)
	typeAll(t, typeLine, `X = 1`)

	for _, line := range []string{
		"RECALL/ERASE X",
		"RECALL/PAGE X",
		"RECALL/ALL/INPUT=A",
		"RECALL/PAGE/OUTPUT=A",
	} {
		if err := typeLine(line); err == nil {
			t.Errorf("%s was accepted", line)
		}
	}

	if got := c.RecallLines(); len(got) != 1 {
		t.Errorf("the refused commands left %q", got)
	}
}

// TestRecall_inquire: an INQUIRE's reply goes into the recall buffer.
func TestRecall_inquire(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)
	c.In = strings.NewReader("my answer\n")

	var out strings.Builder
	c.Out = &out

	typeAll(t, typeLine, `INQUIRE ANSWER "Answer"`)

	got := recallAll(t, typeLine, &out)
	if want := "  1 INQUIRE ANSWER \"Answer\"\n  2 my answer\n"; got != want {
		t.Errorf("RECALL/ALL wrote:\n%s\nwant:\n%s", got, want)
	}
}

// recallStub is a CommandRecall the console might give process 1.
type recallStub struct{ lines []string }

func (r *recallStub) Lines() []string { return r.lines }
func (r *recallStub) Add(line string) { r.lines = append(r.lines, line) }
func (r *recallStub) Erase()          { r.lines = nil }

// TestRecall_console: process 1's buffer is the one the console gives it,
// of which RECALL numbers the newest RecallLimit.
func TestRecall_console(t *testing.T) {
	t.Parallel()

	typeLine, c := newRecallDispatcher(t)

	stub := &recallStub{}
	for i := range 30 {
		stub.lines = append(stub.lines, fmt.Sprintf("OLD %d", i))
	}

	c.SetCommandRecall(stub)
	typeAll(t, typeLine, `X = 1`, `RECALL 20`)

	if got := c.TakeRecalled(); got != "OLD 11" {
		t.Errorf("RECALL 20 put back %q", got)
	}

	if n := len(stub.lines); n != 31 || stub.lines[30] != "X = 1" {
		t.Errorf("the console's buffer: %d lines, the last %q", n, stub.lines[n-1])
	}

	typeAll(t, typeLine, `RECALL/ERASE`)

	if len(stub.lines) != 0 {
		t.Errorf("RECALL/ERASE left %d lines in the console's buffer", len(stub.lines))
	}
}
