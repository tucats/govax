package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// xch178Script is testdata/xch178's probe cut to what Phase 178's
// subtask 3 holds govax to (docs/planning/PHASE-178 - running probes.md):
// the cases' SET TERMINAL commands, X01's DUMP/RECORD of TYPEME.TXT at an
// 80-column terminal, and T01 to T03's TYPE of it under three settings.
// TYPEME.TXT is on the system volume, written as exchange.cmd wrote it
// (COPY from the host), so its records lie where they lay on the probe's
// volume. The exchange volume, CREATE's cases, and M01's logins aren't
// here: they hold the later subtasks' rules.
const xch178Script = `INCLUDE "dcl.inc"

SET SIZE 132 24
SET TIMEOUT 30
SET FAILURE CONTINUE
LOGIN SYSTEM

PROCEDURE TYPE_BETWEEN
    DCL "WRITE SYS$OUTPUT ""XCH178-BEGIN"""
    DCL "TYPE TYPEME.TXT"
    DCL "WRITE SYS$OUTPUT ""XCH178-END"""
END PROCEDURE

CASE S00 "the starting point"
    DCL "SET TERMINAL/DEVICE_TYPE=VT100/WIDTH=80/PAGE=24"
END CASE

CASE X01 "DUMP at 80 columns"
    DCL "SET DEFAULT SYS$SYSDEVICE:[000000]"
    DCL "DUMP/RECORD TYPEME.TXT"
END CASE

CASE C50 "132 columns"
    DCL "SET TERMINAL/WIDTH=132"
END CASE

CASE L01 "80 columns"
    DCL "SET TERMINAL/WIDTH=80"
END CASE

CASE T01 "TYPE at the probes' usual settings"
    DCL "SET TERMINAL/DEVICE_TYPE=VT100/WIDTH=80/PAGE=24"
    TYPE_BETWEEN
END CASE

CASE T02 "TYPE with /TAB/NOWRAP/FORM and a width of 255"
    DCL "SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255"
    TYPE_BETWEEN
END CASE

CASE T03 "TYPE with /NOTAB/WRAP/NOFORM and a width of 80"
    DCL "SET TERMINAL/NOTAB/WRAP/NOFORM/WIDTH=80"
    TYPE_BETWEEN
    DCL "SET TERMINAL/DEVICE_TYPE=VT100/WIDTH=80/PAGE=24"
END CASE
`

// TestXCH178Terminal holds govax's terminal output to what VMS 7.1 sent
// in testdata/xch178's run (docs/planning/PHASE-178 - running probes.md,
// subtask 3):
//
//   - each SET TERMINAL's bytes after its echo, byte for byte: <ESC>[?3h
//     or <ESC>[?3l for /WIDTH, then <ESC>>, then DCL's prompt;
//   - DUMP/RECORD's lines at an 80-column terminal, 16 bytes a line, and
//     its second page where VMS's began, the form feeds' line feeds made
//     one line end (edt166Normalize), the file's name, ID, allocation
//     (the system volume's clusters aren't the exchange volume's), and
//     the time read as any;
//   - TYPE's lines under each setting, and under /FORM (T02) its bytes
//     exactly;
//   - and the line feeds a form feed is sent as: DUMP's second heading a
//     whole number of pages below its first, and T03's line after its
//     form feed the first of a page, counted from T02's form feed, sent
//     as it is under /FORM. Both captures are held to these, VMS's to
//     show the rule reads it.
//
// Where the CR among a form feed's line feeds falls isn't compared:
// VMS's fell among them by no rule the runs settle (outq.go's formFeed).
func TestXCH178Terminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "xch178")

	typeme, err := os.ReadFile(filepath.Join(dir, "typeme.txt"))
	if err != nil {
		t.Fatal(err)
	}

	vax, err := os.ReadFile(filepath.Join(dir, "vax", "xch178.capture"))
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})
	s.WriteFile("SYS$SYSDEVICE:[000000]TYPEME.TXT", strings.Split(strings.TrimSuffix(string(typeme), "\n"), "\n")...)

	r := s.RunScript(xch178Script)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	theirs, _ := edt166Split(t, string(vax))
	ours, order := edt166Split(t, r.Capture)

	compared := 0

	for _, id := range order {
		for _, step := range ours[id] {
			want, found := xch178Step(theirs[id], step.statement)
			if !found {
				continue
			}

			switch {
			case strings.Contains(step.statement, "SET TERMINAL"):
				compared++

				if step.output != want {
					t.Errorf("%s %s:\n got %q\nwant %q", id, step.statement, step.output, want)
				}

			case strings.Contains(step.statement, "DUMP"), strings.Contains(step.statement, "TYPE TYPEME"):
				compared++

				if g, w := xch178Normalize(step.output), xch178Normalize(want); g != w {
					t.Errorf("%s %s:\n got %q\nwant %q", id, step.statement, g, w)
				}

				if id == "T02" && step.output != want {
					t.Errorf("T02's TYPE, byte for byte:\n got %q\nwant %q", step.output, want)
				}
			}
		}
	}

	// Seven SET TERMINALs, the DUMP, and three TYPEs.
	if compared != 11 {
		t.Errorf("%d steps compared, want 11", compared)
	}

	for _, run := range []struct {
		who   string
		cases map[string][]edt166Step
	}{{"VMS", theirs}, {"govax", ours}} {
		if rows := xch178Rows(xch178Output(run.cases["X01"]), "Dump of file", "Dump of file"); rows%24 != 0 {
			t.Errorf("%s: DUMP's second heading %d rows below its first, not a whole number of pages", run.who, rows)
		}

		tail := xch178Output(run.cases["T02"]) + xch178Output(run.cases["T03"])
		if rows := xch178Rows(tail, "\f", "after the form feed"); rows%24 != 1 {
			t.Errorf("%s: T03's line after its form feed %d rows below T02's form feed, not the first of a page", run.who, rows)
		}
	}
}

// xch178Step is the output of the step in steps that typed statement, and
// whether there is one.
func xch178Step(steps []edt166Step, statement string) (string, bool) {
	for _, s := range steps {
		if s.statement == statement {
			return s.output, true
		}
	}

	return "", false
}

// xch178Output is a case's output, its steps' joined.
func xch178Output(steps []edt166Step) string {
	var b strings.Builder

	for _, s := range steps {
		b.WriteString(s.output)
	}

	return b.String()
}

// xch178Rows is how many line feeds lie between the first from in out
// and the first to after it, -1 if either isn't there.
func xch178Rows(out, from, to string) int {
	i := strings.Index(out, from)
	if i < 0 {
		return -1
	}

	j := strings.Index(out[i+len(from):], to)
	if j < 0 {
		return -1
	}

	return strings.Count(out[i+len(from):i+len(from)+j], "\n")
}

// xch178File and xch178Allocated are DUMP's name of the file it dumps and
// its allocation, which differ.
var (
	xch178File      = regexp.MustCompile(`Dump of file \S+`)
	xch178Allocated = regexp.MustCompile(`Allocated \d+`)
)

// xch178Normalize is a step's output as edt166Normalize makes it, the
// dumped file's name and allocation read as any.
func xch178Normalize(s string) string {
	s = xch178File.ReplaceAllString(edt166Normalize(s), "Dump of file <file>")

	return xch178Allocated.ReplaceAllString(s, "Allocated <n>")
}
