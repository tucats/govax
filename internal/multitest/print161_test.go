package multitest_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostprint"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// Printing end to end (docs/planning/PHASE-161 - print queues.md,
// subtask 16): two users print at once on a multiuser govax, through
// the host's own shell, its print command one that copies each host file
// into a directory of the test's (Decision 15: no test reaches a
// printer). SYS$PRINT is on LPA0:, LAB_PRINT on LPA1:; ALICE's held job
// prints when released; BOB's job to LAB_PRINT prints, then, the
// printer's command failing, his next is retained on error with its host
// file kept; ALICE's batch job's log prints on SYS$PRINT and is deleted.

// copyCommand is a host command that copies the host file into dir.
func copyCommand(dir string) string {
	if runtime.GOOS == "windows" {
		return "Copy-Item -LiteralPath %FILE% -Destination '" + dir + "'"
	}

	return "cp %FILE% '" + dir + "'"
}

// hostText is the host file name's text in dir, "" while it isn't there.
func hostText(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}

	return strings.ReplaceAll(string(data), "\r", "")
}

// queueEmpty reports whether the queue database at path has no jobs in
// the queue named name: each has ended and left it.
func queueEmpty(path, name string) bool {
	d, err := jobqueue.Read(path)

	return err == nil && len(d.QueueJobs(name)) == 0
}

func TestPrintingMultiuser(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("prints through the host's shell")
	}

	printed, lab := t.TempDir(), t.TempDir()
	spool, labSpool := t.TempDir(), t.TempDir()

	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Limit: 4, Accounts: []corevms.UserAccount{alice, bob},
		Settings: map[string]string{
			hostprint.DefaultKey(hostprint.FieldQueue):   spool,
			hostprint.DefaultKey(hostprint.FieldCommand): copyCommand(printed),
			"vax.printer.lpa1.queue":                     labSpool,
			"vax.printer.lpa1.command":                   copyCommand(lab),
		},
	})

	// The host's shell runs the commands, as cmd/govax's does.
	s.C.RTL.System.PrintHost.Runner = hostprint.ShellRunner{}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]MEMO.TXT", "Alice's memo, line 1", "Alice's memo, line 2")
	s.WriteFile("DUA1:[ALICE]LATER.TXT", "Alice's held file")
	s.WriteFile("DUA1:[ALICE]LOGME.COM", `$ WRITE SYS$OUTPUT "logged by the batch job"`)
	s.WriteFile("DUA1:[BOB]REPORT.TXT", "Bob's report")
	s.WriteFile("DUA1:[BOB]NOTES.TXT", "Bob's notes")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/ON=LPA0:/START SYS$PRINT",
		"INITIALIZE/QUEUE/ON=LPA1:/RETAIN=ERROR/START LAB_PRINT",
		"INITIALIZE/QUEUE/BATCH/START SYS$BATCH",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	// Both print on SYS$PRINT at once; ALICE holds a second job. A new
	// LPA0: prints lower case, so the files print as they are.
	a.Type("PRINT MEMO.TXT", "PRINT/HOLD LATER.TXT", "E = $ENTRY", "SHOW ENTRY 'E'")
	b.Type("PRINT NOTES.TXT", "PRINT/QUEUE=LAB_PRINT REPORT.TXT")

	if err := s.RunUntil(func() bool {
		return hostText(printed, "SYS_PRINT-MEMO.TXT") != "" && hostText(printed, "SYS_PRINT-NOTES.TXT") != "" &&
			hostText(lab, "LAB_PRINT-REPORT.TXT") != "" && strings.Contains(a.Transcript(), "Holding")
	}); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	for _, c := range []struct{ dir, name, text string }{
		{printed, "SYS_PRINT-MEMO.TXT", "Alice's memo, line 1\nAlice's memo, line 2\n"},
		{printed, "SYS_PRINT-NOTES.TXT", "Bob's notes\n"},
		{lab, "LAB_PRINT-REPORT.TXT", "Bob's report\n"},
	} {
		if got := hostText(c.dir, c.name); !strings.Contains(got, c.text) {
			t.Errorf("%s: %q, want %q in it", c.name, got, c.text)
		}
	}

	if got := hostText(printed, "SYS_PRINT-LATER.TXT"); got != "" {
		t.Errorf("the held job printed: %q", got)
	}

	// Released, the held job prints.
	a.Type("SET ENTRY/RELEASE 'E'")

	if err := s.RunUntil(func() bool { return hostText(printed, "SYS_PRINT-LATER.TXT") != "" }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// LPA1:'s command fails: BOB's next job is retained on error, its
	// host file kept in LPA1:'s queue directory.
	settings.Set("vax.printer.lpa1.command", "exit 3")

	b.Type("PRINT/QUEUE=LAB_PRINT/NAME=FAILS REPORT.TXT", "F = $ENTRY", "SYNCHRONIZE/ENTRY='F'", "SHOW QUEUE/ALL LAB_PRINT")

	if err := s.RunUntil(func() bool { return strings.Contains(b.Transcript(), "Retained on error") }); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	if got := hostText(labSpool, "LAB_PRINT-REPORT.TXT"); !strings.Contains(got, "Bob's report") {
		t.Errorf("the failed command's host file: %q", got)
	}

	// ALICE's batch job: its log prints on SYS$PRINT and is deleted.
	a.Type("SUBMIT LOGME.COM", "L = $ENTRY", "SYNCHRONIZE/ENTRY='L'")

	if err := s.RunUntil(func() bool { return hostText(printed, "SYS_PRINT-LOGME.LOG") != "" }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if got := hostText(printed, "SYS_PRINT-LOGME.LOG"); !strings.Contains(got, "logged by the batch job") {
		t.Errorf("the batch log printed: %q", got)
	}

	// The host file is there once the print command has copied it; the
	// log is deleted, and the host file in SYS$PRINT's queue directory,
	// only when the job controller sees the command end and the job leave
	// its queue. A DIRECTORY typed in between would find the log (seen
	// under load, 2026-12-10), so it waits for SYS$PRINT to be empty.
	a.TypeWhen(func() bool { return queueEmpty(queues, "SYS$PRINT") }, "DIRECTORY LOGME.LOG")

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "%DIRECT-W-NOFILES") }); err != nil {
		t.Errorf("the log wasn't deleted: %v\n%s", err, a.Transcript())
	}

	// Nothing went to the default spool but what failed to print.
	if entries, _ := os.ReadDir(spool); len(entries) != 0 {
		t.Errorf("SYS$PRINT's queue directory kept %d files", len(entries))
	}
}
