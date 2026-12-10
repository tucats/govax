package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/hostprint"
	"github.com/tucats/govax/internal/jobqueue"
)

// Generic queues (docs/planning/PHASE-161 - print queues.md, subtask
// 15), held to VMS 7.1's run of testdata/prt161's GENERIC section: a
// generic queue made, shown, and its items; a job routed to a started
// queue at once, keeping its entry, or waiting in the generic queue for
// one; /GENERIC with no list; /NOENABLE_GENERIC; the refusals; DELETE
// /QUEUE of a queue a generic queue names.

// genericSystem is jobsSystem as the GENERIC section found it: PRT161_A
// started and retaining its jobs, the next entry 228, and printing kept by
// a runner that prints nothing.
func genericSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := jobsSystem(t)
	s.Console.RTL.System.PrintHost.Settings = func(key string) string {
		switch key {
		case hostprint.DefaultKey(hostprint.FieldQueue):
			return filepath.Join(t.TempDir(), "queue")
		case hostprint.DefaultKey(hostprint.FieldCommand):
			return "cat %FILE%"
		}

		return ""
	}
	s.Console.RTL.System.PrintHost.Runner = &capture{}
	s.Console.RTL.System.PrintHost.GOOS = "linux"

	s.Quietly("SET QUEUE/RETAIN=ALL PRT161_A", "START/QUEUE PRT161_A")

	path := s.Console.RTL.System.QueueFile()
	if err := jobqueue.Update(path, func(d *jobqueue.Database) error { d.NextEntry = 228; return nil }); err != nil {
		t.Fatal(err)
	}

	return s
}

// TestGenericQueuesOracle replays the first run's G01 to G13. The probe's
// own subroutines (MARK, WAITQ, WAITSTOP, DROPQ) are left out: here a
// job's end is waited for by SYNCHRONIZE, a queue's stop is at once.
func TestGenericQueuesOracle(t *testing.T) {
	t.Parallel()

	s := genericSystem(t)
	commands := probeCommands(t, "prt161.raw", "G01", "$ GOTO DONE")

	if len(commands) < 100 {
		t.Fatalf("%d commands, want G01 to G13's", len(commands))
	}

	last := ""

	for _, c := range commands {
		command := c.command

		switch {
		case strings.HasPrefix(command, "CALL "), strings.HasSuffix(command, ": SUBROUTINE"),
			command == "V = F$VERIFY(0)", command == "ENDSUBROUTINE":
			// A job printed ends before the queue is looked at.
			if strings.HasPrefix(command, "CALL WAITQ") && last != "" {
				s.Run("SYNCHRONIZE/ENTRY=" + last)
			}

			continue
		case strings.HasPrefix(command, "WAIT "):
			continue
		}

		want := strings.ReplaceAll(c.want, "SIMVAX$DUA1:", "GOVAX$DUA0:")
		want = strings.ReplaceAll(want, "SIMVAX", "GOVAX")
		want = queueTimes.ReplaceAllString(want, "TIME")

		got := s.Run(command)
		if strings.HasPrefix(command, "PRINT") && strings.Contains(got, "entry ") {
			last = entryOf(t, got)

			// A job started prints before the next command, as VMS's
			// short job did.
			if strings.Contains(got, ") started on ") {
				s.Run("SYNCHRONIZE/ENTRY=" + last)
			}
		}

		if got = queueTimes.ReplaceAllString(got, "TIME"); got != want {
			t.Errorf("%s:\n got %q\nwant %q", command, got, want)
		}
	}
}

// TestGenericQueueChoices: what the probe didn't run. A generic batch
// queue is beyond this phase (Decision 1); START/QUEUE/GENERIC=(...)
// changes a generic queue's list.
func TestGenericQueueChoices(t *testing.T) {
	t.Parallel()

	s := genericSystem(t)

	if got := s.Run("INITIALIZE/QUEUE/BATCH/GENERIC GB"); !strings.Contains(got, "NOTSUPPORTED") {
		t.Errorf("a generic batch queue: %q", got)
	}

	s.Quietly("INITIALIZE/QUEUE/ON=LPA1: PRT161_B", "INITIALIZE/QUEUE/GENERIC=(PRT161_A) PRT161_G")

	if got := s.Run("START/QUEUE/GENERIC=(PRT161_B,PRT161_A) PRT161_G"); got != "" {
		t.Errorf("START/QUEUE/GENERIC: %q", got)
	}

	if got := s.Run("SHOW QUEUE/FULL PRT161_G"); !strings.Contains(got, "/GENERIC=(PRT161_B,PRT161_A)") {
		t.Errorf("the list changed:\n%s", got)
	}
}
