package dclcmd_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/testproc"
)

// PRINT and the print jobs (docs/planning/PHASE-161 - print queues.md,
// subtask 9), held to VMS 7.1's run of testdata/prt161's JOBS section:
// each PRINT's message and $STATUS, SHOW ENTRY/FULL of the job, SHOW
// QUEUE of them all, SET ENTRY of each option, and DELETE/ENTRY.

// queueTimes are the dates and times the jobs' lines show, which differ
// run to run ("9-DEC-2026 17:30:11.50", "10-DEC-2026 00:00").
var queueTimes = regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d(:\d\d\.\d\d)?`)

// maskTimes is s with its queue times as TIME, a one-digit day's padding
// blank taken out first (testproc.UnpadDay), so that the probe's output,
// captured on the 9th, compares the same on any day of the month.
func maskTimes(s string) string {
	return queueTimes.ReplaceAllString(testproc.UnpadDay(s), "TIME")
}

// jobsSystem is queueSystem with what the JOBS section found on the VAX:
// PRT161_A on LPA0:, started once and stopped; the batch queue PRT161_X;
// the forms PRT161_F and PRT161_T; the characteristic PRT161_C; the
// account TESTER; the files in PRT161$DISK:[PRT161SCR], each of the
// probe's size; and the next entry 27, the VAX's.
func jobsSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := queueSystem(t)
	s.Quietly(
		"DEFINE/SYSTEM PRT161$DISK DUA0:",
		"CREATE/DIRECTORY DUA0:[PRT161SCR]",
		"INITIALIZE/QUEUE/ON=LPA0: PRT161_A",
		"START/QUEUE PRT161_A",
		"STOP/QUEUE/NEXT PRT161_A",
		"INITIALIZE/QUEUE/BATCH/JOB_LIMIT=1 PRT161_X",
		`DEFINE/FORM PRT161_F 161/LENGTH=20/WIDTH=60/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/STOCK=PRT161_STOCK/DESCRIPTION="Phase 161 form"/WRAP`,
		"DEFINE/FORM PRT161_T 162/LENGTH=20/WIDTH=60/TRUNCATE",
		"DEFINE/CHARACTERISTIC PRT161_C 101",
	)

	if out := s.Run("MCR AUTHORIZE ADD TESTER/UIC=[200,201]/PASSWORD=TESTER161/DEVICE=DUA0:/DIRECTORY=[TESTER]"); !strings.Contains(out, "added") {
		t.Fatalf("AUTHORIZE ADD TESTER:\n%s", out)
	}

	// The files are written as the probe wrote them, by DCL's OPEN/WRITE:
	// variable-length records, so their sizes in blocks are VMS's.
	s.WriteText("[PRT161SCR]MKFILES.COM",
		"$ SET DEFAULT PRT161$DISK:[PRT161SCR]",
		"$ OPEN/WRITE F PRT161P.TXT",
		"$ I = 1",
		"$ MK_PLAIN:",
		`$ WRITE F F$FAO("PRT161 plain line !3ZL: The quick brown fox jumps over the lazy dog.", I)`,
		"$ I = I + 1",
		"$ IF I .LE. 150 THEN GOTO MK_PLAIN",
		"$ CLOSE F",
		"$ OPEN/WRITE F PRT161S.TXT",
		`$ WRITE F "PRT161 short line 1"`,
		`$ WRITE F "PRT161 short line 2, Mixed Case"`,
		`$ WRITE F "PRT161 short line 3"`,
		"$ CLOSE F",
		"$ OPEN/WRITE F PRT161S2.TXT",
		`$ WRITE F "PRT161 second short file, line 1"`,
		`$ WRITE F "PRT161 second short file, line 2"`,
		`$ WRITE F "PRT161 second short file, line 3"`,
		"$ CLOSE F",
		"$ OPEN/WRITE F PRT161L.LIS",
		`$ WRITE F "PRT161 listing line 1"`,
		`$ WRITE F "PRT161 listing line 2"`,
		"$ CLOSE F",
		"$ DELETE MKFILES.COM;*",
	)
	s.Quietly("@DUA0:[PRT161SCR]MKFILES.COM")

	path := s.Console.RTL.System.QueueFile()
	if err := jobqueue.Update(path, func(d *jobqueue.Database) error { d.NextEntry = 27; return nil }); err != nil {
		t.Fatal(err)
	}

	s.Quietly("SET DEFAULT PRT161$DISK:[PRT161SCR]")

	return s
}

// TestPrintJobsOracle replays the first run's J01 to J47, J70 to J94, and
// J60 to J64 but for their F$GETQUI items (subtask 14). A setup module is
// JBC$_NOTSUPPORTED (Decision 1): J24 prints without its /SETUP and J84
// sets none, and VMS's /SETUP options are left out of what it showed.
func TestPrintJobsOracle(t *testing.T) {
	t.Parallel()

	s := jobsSystem(t)

	var commands []replayedCommand

	for _, span := range [][2]string{{"J01", "J46"}, {"J46", "J70"}, {"J70", "J60"}, {"J60", "$ CALL CLEARQ PRT161_A"}} {
		commands = append(commands, probeCommands(t, "prt161.raw", span[0], span[1])...)
	}

	if len(commands) < 300 {
		t.Fatalf("%d commands, want J01 to J64's", len(commands))
	}

	setup := regexp.MustCompile(` /SETUP=\(PRT161MOD\)| /SETUP=\(M\)`)

	for _, c := range commands {
		// J74's header line has a quote too many, and DCL's expression
		// rule for what follows it differs (docs/DEVIATIONS.md).
		if strings.Contains(c.command, `"== J74 `) {
			continue
		}

		command := c.command

		switch {
		case strings.Contains(command, "/SETUP=PRT161MOD"):
			command = strings.Replace(command, "/SETUP=PRT161MOD ", "", 1)
		case strings.HasSuffix(command, "/SETUP=M"):
			command = strings.TrimSuffix(command, " /SETUP=M")
		}

		want := strings.ReplaceAll(c.want, "SIMVAX$DUA1:", "GOVAX$DUA0:")
		want = strings.ReplaceAll(want, "SIMVAX", "GOVAX")
		want = strings.ReplaceAll(want, " DUA1:[", " DUA0:[")
		want = strings.ReplaceAll(want, "/PASSALL /SETUP=(M) /SPACE \n             /TRAILER", "/PASSALL /SPACE /TRAILER")
		want = setup.ReplaceAllString(want, "")
		want = maskTimes(want)

		if got := maskTimes(s.Run(command)); got != want {
			t.Errorf("%s:\n got %q\nwant %q", command, got, want)
		}
	}
}
