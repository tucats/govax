package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// A batch job's log printed (docs/planning/PHASE-161 - print queues.md,
// subtask 13, Decision 13), held to VMS 7.1's L01 to L11
// (testdata/prt161): unless /NOPRINTER the log is a print job on
// /PRINTER's queue or SYS$PRINT, /HEADER, /DELETE unless /KEEP; a
// printed /DELETE file goes when its job leaves the queue.

// logSystem is printSystem with a started batch queue BQ, a stopped
// printer queue SYS$PRINT on LPA0: (as VMS's PRT161_A, where a log's
// job waits to be looked at), the procedure J.COM, and the directory
// [LOGS] for the logs.
func logSystem(t *testing.T) (*consoletest.System, *capture) {
	t.Helper()

	s, c, _ := printSystem(t)
	s.WriteText("[000000]J.COM", "$ WRITE SYS$OUTPUT \"HELLO\"", "$ IF P1 .EQS. \"FAIL\" THEN EXIT 44")
	s.Quietly("CREATE/DIRECTORY DUA0:[LOGS]",
		"INITIALIZE/QUEUE/BATCH/START BQ",
		"INITIALIZE/QUEUE/ON=LPA0: SYS$PRINT")

	return s, c
}

// submitAndWait submits J.COM to BQ with qualifiers and waits for the
// batch job's end; it returns the job's entry number.
func submitAndWait(t *testing.T, s *consoletest.System, qualifiers string) string {
	t.Helper()

	out := s.Run("SUBMIT/QUEUE=BQ" + qualifiers + " J")
	entry := entryOf(t, out)
	s.Run("SYNCHRONIZE/ENTRY=" + entry)

	return entry
}

// firstEntry is the entry number of the first job SHOW QUEUE listed.
func firstEntry(t *testing.T, out string) string {
	t.Helper()

	_, jobs, ok := strings.Cut(out, "-----  ------\n")
	if f := strings.Fields(jobs); ok && len(f) > 0 {
		return f[0]
	}

	t.Fatalf("no job in:\n%s", out)

	return ""
}

// logExists reports whether the log file spec is there.
func logExists(s *consoletest.System, spec string) bool {
	return !strings.Contains(s.Run("DIRECTORY "+spec), "no files found")
}

func TestBatchLogPrinted(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		qualifiers string
		file       string // the log's job's file line's qualifiers, "" for no job
		kept       bool   // the log is there once the batch job ends
	}{
		{"/NAME=L01/LOG_FILE=DUA0:[LOGS]", "/DELETE /HEADER", true}, // waits to print
		{"/NAME=L02/LOG_FILE=DUA0:[LOGS]/KEEP", "/HEADER", true},
		{"/NAME=L03/LOG_FILE=DUA0:[LOGS]/NOPRINTER", "", true},
		{"/NAME=L04/LOG_FILE=DUA0:[LOGS]/NOPRINTER/NOKEEP", "", false},
		{"/NAME=L08/NOLOG_FILE", "", false},
		{"/NAME=L09/LOG_FILE=DUA0:[LOGS]/PARAMETERS=FAIL", "/DELETE /HEADER", true},
	} {
		s, _ := logSystem(t)
		name := strings.TrimPrefix(strings.Split(tc.qualifiers, "/")[1], "NAME=")
		submitAndWait(t, s, tc.qualifiers)

		out := s.Run("SHOW QUEUE/FULL/ALL SYS$PRINT")
		switch {
		case tc.file == "" && strings.Contains(out, name):
			t.Errorf("%s: a job for the log:\n%s", name, out)
		case tc.file != "" && !strings.Contains(out, "LOGS]"+name+".LOG;1 "+tc.file+"\n"):
			t.Errorf("%s: no job for the log, %q:\n%s", name, tc.file, out)
		case tc.file != "" && !strings.Contains(out, "/FORM=DEFAULT /PRIORITY=100\n"):
			t.Errorf("%s: the job's options:\n%s", name, out)
		}

		if got := logExists(s, "DUA0:[LOGS]"+name+".LOG"); got != tc.kept {
			t.Errorf("%s: log there %v, want %v", name, got, tc.kept)
		}
	}
}

// TestBatchLogPrinter is /PRINTER: the log's job on its queue (L05),
// shown /PRINT= and in F$GETQUI's LOG_QUEUE; a queue not there or not a
// printer's refused (L10, L11); the log's job deleted before it prints
// leaves the log (L05A).
func TestBatchLogPrinter(t *testing.T) {
	t.Parallel()

	s, _ := logSystem(t)
	s.Quietly("INITIALIZE/QUEUE/ON=LPA1: PA")

	out := s.Run("SUBMIT/QUEUE=BQ/HOLD/NAME=L05/LOG_FILE=DUA0:[LOGS]/PRINTER=PA J")
	entry := entryOf(t, out)

	if out := s.Run("SHOW ENTRY/FULL " + entry); !strings.Contains(out, "/LOG=DUA0:[LOGS].LOG; /PRINT=PA /PRIORITY=100") {
		t.Errorf("SHOW ENTRY:\n%s", out)
	}

	if out := s.Run(`WRITE SYS$OUTPUT F$GETQUI("DISPLAY_ENTRY","LOG_QUEUE",` + entry + `)`); !strings.Contains(out, "PA") {
		t.Errorf("LOG_QUEUE: %q", out)
	}

	s.Run("SET ENTRY/RELEASE " + entry)
	s.Run("SYNCHRONIZE/ENTRY=" + entry)

	out = s.Run("SHOW QUEUE/FULL/ALL PA")
	if !strings.Contains(out, "L05") || !strings.Contains(out, "L05.LOG;1 /DELETE /HEADER") {
		t.Fatalf("no job for the log on PA:\n%s", out)
	}

	if !strings.Contains(out, "Pending (queue stopped)") {
		t.Errorf("the log's job's status:\n%s", out)
	}

	s.Run("DELETE/ENTRY=" + firstEntry(t, out))

	if out := s.Run("SHOW QUEUE/ALL PA"); strings.Contains(out, "L05") {
		t.Errorf("the log's job not deleted:\n%s", out)
	}

	if !logExists(s, "DUA0:[LOGS]L05.LOG") {
		t.Errorf("the log deleted with its unprinted job")
	}

	for _, tc := range []struct{ printer, want string }{
		{"NOSUCH", "%SUBMIT-F-CREJOB, error creating job\n-JBC-E-NODSTQUE, no such destination queue\n"},
		{"BQ", "%SUBMIT-F-CREJOB, error creating job\n-JBC-F-INCDSTQUE, inconsistent destination queue type\n"},
	} {
		if got := s.Run("SUBMIT/QUEUE=BQ/NAME=L10/PRINTER=" + tc.printer + " J"); got != tc.want {
			t.Errorf("/PRINTER=%s: %q, want %q", tc.printer, got, tc.want)
		}

		if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, "%X10C1800C") {
			t.Errorf("/PRINTER=%s: %s", tc.printer, got)
		}
	}
}

// TestBatchLogPrints is the log printed: on a started queue its job
// prints, /NOTIFY tells the user, and the log is deleted as its job
// leaves the queue: at once, or, retained, at DELETE/ENTRY (C04).
func TestBatchLogPrints(t *testing.T) {
	t.Parallel()

	s, c := logSystem(t)
	s.Quietly("SET QUEUE/RETAIN=ALL PQ")

	// The log's job may print, and its notice come, while SYNCHRONIZE
	// waits for the batch job: every command's output is looked at.
	out := s.Run("SUBMIT/QUEUE=BQ/NAME=L07/LOG_FILE=DUA0:[LOGS]/PRINTER=PQ/NOTIFY J")
	entry := entryOf(t, out)
	out += s.Run("SYNCHRONIZE/ENTRY=" + entry)
	shown := s.Run("SHOW QUEUE/ALL PQ")
	out += shown
	logEntry := firstEntry(t, shown)

	if logEntry == entry {
		t.Fatalf("the log's job has the batch job's entry %s", entry)
	}

	out += s.Run("SYNCHRONIZE/ENTRY=" + logEntry)
	if !strings.Contains(out, "Job L07 (queue PQ, entry "+logEntry+") completed") {
		t.Errorf("no notice for the log's job:\n%s", out)
	}

	if got := c.files(); len(got) != 1 || got[0] != "PQ-L07.LOG" {
		t.Errorf("host files %q", got)
	} else if !strings.Contains(c.printed[0].text, "HELLO") {
		t.Errorf("the log printed:\n%s", c.printed[0].text)
	}

	if out := s.Run("SHOW QUEUE/FULL/ALL PQ"); !strings.Contains(out, "Retained on completion") {
		t.Errorf("the log's job not retained:\n%s", out)
	}

	if !logExists(s, "DUA0:[LOGS]L07.LOG") {
		t.Errorf("the log deleted while its job is retained")
	}

	s.Run("DELETE/ENTRY=" + logEntry)

	if logExists(s, "DUA0:[LOGS]L07.LOG") {
		t.Errorf("the log not deleted with its printed job")
	}
}

// TestDeleteEntryLog: DELETE/ENTRY/LOG names each entry deleted with the
// shared DELETED message, its argument "entry n aborting or", as VMS 7.1
// wrote it for a job not yet run (testdata/rms200b's SETUP); without
// /LOG nothing is said; an entry not there is NOTDELETED either way.
func TestDeleteEntryLog(t *testing.T) {
	t.Parallel()

	s, _ := logSystem(t)

	first := entryOf(t, s.Run("SUBMIT/QUEUE=BQ/HOLD/NOPRINTER J"))
	second := entryOf(t, s.Run("SUBMIT/QUEUE=BQ/HOLD/NOPRINTER J"))

	if out := s.Run("DELETE/ENTRY=" + first + "/LOG BQ"); out != "%DELETE-I-DELETED, entry "+first+" aborting or deleted\n" {
		t.Errorf("DELETE/ENTRY/LOG: %q", out)
	}

	if out := s.Run("DELETE/ENTRY=" + second + " BQ"); out != "" {
		t.Errorf("DELETE/ENTRY without /LOG: %q", out)
	}

	if out := s.Run("DELETE/ENTRY=" + first + "/LOG BQ"); !strings.Contains(out, "%DELETE-E-NOTDELETED, error deleting "+first+"\n") ||
		strings.Contains(out, "DELETED, entry") {
		t.Errorf("DELETE/ENTRY/LOG of an entry gone: %q", out)
	}
}
