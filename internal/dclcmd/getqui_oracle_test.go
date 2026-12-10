package dclcmd_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/jobqueue"
)

// $GETQUI and F$GETQUI of printer queues, print jobs, their files, and
// forms (docs/planning/PHASE-161 - print queues.md, subtask 14), held to
// VMS 7.1's answers in testdata/prt161's runs.

// TestGetquiFormsOracle replays the second run's M02 and M03: F$GETQUI's
// DISPLAY_FORM of a form with every attribute, of DEFAULT, and of a form
// there isn't.
func TestGetquiFormsOracle(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly(`DEFINE/FORM PRT161_F 161/LENGTH=20/WIDTH=60/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/STOCK=PRT161_STOCK/DESCRIPTION="Phase 161 form"/WRAP`)

	replay(t, s, probeCommands(t, "prt161b.raw", "M02", "M04"))
}

// TestGetquiPrinterQueueOracle replays the first run's Q02, F$GETQUI's
// items of a new printer queue, and the second run's M07, those of a
// queue with every option (but /LIBRARY, JBC$_NOTSUPPORTED).
func TestGetquiPrinterQueueOracle(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly(
		`DEFINE/FORM PRT161_F 161/LENGTH=20/WIDTH=60/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/STOCK=PRT161_STOCK/DESCRIPTION="Phase 161 form"/WRAP`,
		"DEFINE/FORM PRT161_T 162/LENGTH=20/WIDTH=60/TRUNCATE",
		"INITIALIZE/QUEUE/ON=LPA0: PRT161_A",
	)

	replay(t, s, probeCommands(t, "prt161.raw", "Q02", "Q03"))

	s.Quietly(
		"INITIALIZE/QUEUE/ON=LPA0:/DEFAULT=(FLAG=ONE,BURST,TRAILER=ONE,NOFEED,FORM=PRT161_F)/SEPARATE=(FLAG,BURST,TRAILER)"+
			"/FORM_MOUNTED=PRT161_F/RETAIN=ERROR/PROCESSOR=PRTSMB PRT161_E",
		`SET QUEUE/DESCRIPTION="Phase 161 queue"/OWNER_UIC=[1,4]/PROTECTION=(S:M,O:D,G:R,W:S)`+
			"/RECORD_BLOCKING/SCHEDULE=NOSIZE/BLOCK_LIMIT=(10,1000)/BASE_PRIORITY=3 PRT161_E",
		"SET QUEUE/FORM_MOUNTED=PRT161_T PRT161_E",
	)

	commands := probeCommands(t, "prt161b.raw", "M07", "M08")
	replay(t, s, skipCommands(commands,
		`WRITE SYS$OUTPUT "  LIBRARY_SPECIFICATION ", F$GETQUI("DISPLAY_QUEUE","LIBRARY_SPECIFICATION","PRT161_E")`))
}

// fileIdentification is F$GETQUI's FILE_IDENTIFICATION, a file ID that
// differs between the VAX's volume and govax's.
var fileIdentification = regexp.MustCompile(`FILE_IDENTIFICATION \(\d+,\d+,\d+\)`)

// TestGetquiPrintJobOracle replays the second run's M08 to M09A: a held
// two-file print job, and F$GETQUI's walk over it, a wildcard
// DISPLAY_ENTRY then each file's DISPLAY_FILE to JBC$_NOMOREFILE, with
// every job and file item. The procedure's loop runs as its verify
// showed it, its labels and GOTOs left out; each file's ID is checked
// against F$FILE_ATTRIBUTES's.
func TestGetquiPrintJobOracle(t *testing.T) {
	t.Parallel()

	s := jobsSystem(t)

	path := s.Console.RTL.System.QueueFile()
	if err := jobqueue.Update(path, func(d *jobqueue.Database) error { d.NextEntry = 1; return nil }); err != nil {
		t.Fatal(err)
	}

	ids := map[string]string{}
	for _, name := range []string{"PRT161S.TXT", "PRT161P.TXT"} {
		ids[name] = strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("` + name + `","FID")`))
	}

	file, checked := "", 0

	for _, c := range probeCommands(t, "prt161b.raw", "M08", "M10") {
		if strings.HasPrefix(c.command, "M09A_") || strings.Contains(c.command, "GOTO M09A_") {
			continue
		}

		want := strings.ReplaceAll(c.want, "SIMVAX$DUA1:", "GOVAX$DUA0:")
		want = queueTimes.ReplaceAllString(want, "TIME")

		got := queueTimes.ReplaceAllString(s.Run(c.command), "TIME")

		if m := regexp.MustCompile(`\](PRT161[SP]\.TXT);1`).FindStringSubmatch(got); m != nil {
			file = m[1]
		}

		if fileIdentification.MatchString(got) {
			checked++

			if wantID := "FILE_IDENTIFICATION " + ids[file]; !strings.Contains(got, wantID) {
				t.Errorf("%s's %q, want %q", file, strings.TrimSpace(got), wantID)
			}

			got = fileIdentification.ReplaceAllString(got, "FILE_IDENTIFICATION ID")
			want = fileIdentification.ReplaceAllString(want, "FILE_IDENTIFICATION ID")
		}

		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.command, got, want)
		}
	}

	if checked != 2 {
		t.Errorf("%d file IDs checked, want 2", checked)
	}
}
