package dclcmd_test

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// The printer queues and forms (docs/planning/PHASE-161 - print
// queues.md, subtask 8), held to VMS 7.1's runs of testdata/prt161:
// INITIALIZE/QUEUE/ON, START/QUEUE of a queue whose printer another
// queue holds, SHOW QUEUE of each kind, and DEFINE/FORM, DELETE/FORM, and
// SHOW QUEUE/FORM, command by command.

// queueSystem is printerSystem with a queue manager running on a
// database of its own, as the probe's VAX had, at a terminal of 132
// columns, as the probe's was: the queue displays wrap their lines at
// the terminal's width.
func queueSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := printerSystem(t)
	s.Console.RTL.System.SetQueueFile(filepath.Join(t.TempDir(), "qman.json"))
	s.Quietly("START/QUEUE/MANAGER")
	s.Quietly("SET TERMINAL/WIDTH=132")

	return s
}

// skipCommands drops the commands of a replay whose command lines are
// among skip, each a case govax answers otherwise for a reason the phase
// doc gives.
func skipCommands(commands []replayedCommand, skip ...string) []replayedCommand {
	var kept []replayedCommand

next:
	for _, c := range commands {
		for _, s := range skip {
			if c.command == s {
				continue next
			}
		}

		kept = append(kept, c)
	}

	return kept
}

// TestFormsOracle replays the first run's F01 to F16 and F20 to F22: the
// forms there are, DEFINE/FORM with each attribute and each refusal,
// SHOW QUEUE/FORM with and without /FULL, DELETE/FORM's refusals. F15's
// /SETUP=PRT161MOD is JBC$_NOTSUPPORTED (Decision 1), so F15 is checked
// without it; F17 to F19 are F$GETQUI's (subtask 14) and a lost case.
func TestFormsOracle(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)

	commands := probeCommands(t, "prt161.raw", "F01", "F15")
	commands = append(commands, probeCommands(t, "prt161.raw", "F16", "F17")...)
	commands = append(commands, probeCommands(t, "prt161.raw", "F20", "Q01")...)

	if len(commands) < 50 {
		t.Fatalf("%d commands, want F01 to F22's", len(commands))
	}

	replay(t, s, commands)
}

// TestFormSetupRefused: a form's setup module is JBC$_NOTSUPPORTED, the
// form not defined; F15's form without it is as VMS 7.1 showed it, less
// its /SETUP.
func TestFormSetupRefused(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)

	if got, want := s.Run("DEFINE/FORM PRT161_S 167/SHEET_FEED/SETUP=PRT161MOD/NOWRAP/NOTRUNCATE"),
		"%JBC-F-NOTSUPPORTED, item code or function code is not supported\n"; got != want {
		t.Errorf("DEFINE/FORM/SETUP: %q, want %q", got, want)
	}

	s.Quietly("DEFINE/FORM PRT161_S 167/SHEET_FEED/NOWRAP/NOTRUNCATE")

	want := "Form name                            Number   Description\n" +
		"---------                            ------   -----------\n" +
		"PRT161_S                                167   PRT161_S\n" +
		"    /LENGTH=66 /MARGIN=(BOTTOM=6) /SHEET_FEED /STOCK=PRT161_S /WIDTH=132\n"

	if got := s.Run("SHOW QUEUE/FORM/FULL PRT161_S"); got != want {
		t.Errorf("SHOW QUEUE/FORM/FULL:\n%s\nwant:\n%s", got, want)
	}

	s.Quietly("DELETE/FORM PRT161_S")

	if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X10040001\"\n" {
		t.Errorf("DELETE/FORM's $STATUS: %q", got)
	}
}

// TestPrinterQueuesOracle replays the first run's Q01 to Q22 but for
// Q02, Q05 to Q07, Q13, and Q14 (F$GETQUI's, the device's, and a probe's
// mistake): printer queues made, started, and refused, and SHOW QUEUE of
// each kind.
func TestPrinterQueuesOracle(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly(
		"DEFINE/SYSTEM PRT161$DISK DUA0:",
		"DEFINE/FORM PRT161_T 162/LENGTH=20/WIDTH=60/TRUNCATE",
	)

	var commands []replayedCommand

	for _, span := range [][2]string{
		{"Q01", "Q02"}, {"Q03", "Q05"}, {"Q08", "Q13"}, {"Q13B", "Q14"}, {"Q15", "Q23"},
	} {
		commands = append(commands, probeCommands(t, "prt161.raw", span[0], span[1])...)
	}

	if len(commands) < 60 {
		t.Fatalf("%d commands, want Q01 to Q22's", len(commands))
	}

	replay(t, s, skipCommands(commands, "CALL WAITSTOP PRT161_A", "WAITSTOP: SUBROUTINE",
		"V = F$VERIFY(0)", "ENDSUBROUTINE"))
}

// TestPrinterQueueOptions: the second run's M05 and M06 less /LIBRARY,
// which is JBC$_NOTSUPPORTED (Decision 1): every printer queue option
// shown by SHOW QUEUE/FULL in VMS 7.1's order, the forms with their
// stocks, and the lines wrapped by VMS 7.1's rule (without /LIBRARY's
// item, /OWNER fits on M05's first line). Then M38Q's: a queue started on a
// lower-case printer, /RETAIN, and /SEPARATE broken after a comma in its
// list, as VMS 7.1 broke it.
func TestPrinterQueueOptions(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly(
		`DEFINE/FORM PRT161_F 161/LENGTH=20/WIDTH=60/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/STOCK=PRT161_STOCK/DESCRIPTION="Phase 161 form"/WRAP`,
		"DEFINE/FORM PRT161_T 162/LENGTH=20/WIDTH=60/TRUNCATE",
	)

	if got := s.Run("INITIALIZE/QUEUE/ON=LPA0:/LIBRARY=PRT161LIB PRT161_L"); got != "%JBC-F-NOTSUPPORTED, item code or function code is not supported\n" {
		t.Errorf("/LIBRARY=PRT161LIB: %q", got)
	}

	s.Quietly(
		"INITIALIZE/QUEUE/ON=LPA0:/DEFAULT=(FLAG=ONE,BURST,TRAILER=ONE,NOFEED,FORM=PRT161_F)/SEPARATE=(FLAG,BURST,TRAILER)"+
			"/FORM_MOUNTED=PRT161_F/RETAIN=ERROR/PROCESSOR=PRTSMB PRT161_E",
		`SET QUEUE/DESCRIPTION="Phase 161 queue"/OWNER_UIC=[1,4]/PROTECTION=(S:M,O:D,G:R,W:S)`+
			"/RECORD_BLOCKING/SCHEDULE=NOSIZE/BLOCK_LIMIT=(10,1000)/BASE_PRIORITY=3 PRT161_E",
	)

	attributes := "  <Phase 161 queue>\n" +
		"  /BASE_PRIORITY=3 /BLOCK_LIMIT=(10,1000) /DEFAULT=(BURST,FLAG=ONE,FORM=PRT161_F (stock=PRT161_STOCK),TRAILER=ONE) /OWNER=[SYSTEM] \n" +
		"  /PROCESSOR=PRTSMB /PROTECTION=(S:M,O:D,G:R,W:S) /RETAIN=ERROR /SCHEDULE=(NOSIZE) /SEPARATE=(BURST,FLAG,TRAILER)\n"

	for _, c := range []replayedCommand{
		{"SHOW QUEUE/FULL PRT161_E", "Printer queue PRT161_E, stopped, on LPA0:, mounted form PRT161_F (stock=PRT161_STOCK)\n" + attributes},
		{"SET QUEUE/FORM_MOUNTED=PRT161_T PRT161_E", ""},
		{"SHOW QUEUE/FULL PRT161_E", "Printer queue PRT161_E, stopped, on LPA0:, mounted form PRT161_T\n" + attributes},
		{"DELETE/QUEUE PRT161_E", ""},
		// M38Q's queue, on LPA0: as govax makes it, lower case.
		{"INITIALIZE/QUEUE/ON=LPA0:/RETAIN=ALL/SEPARATE=(FLAG,BURST,TRAILER) PRT161_A", ""},
		{"SET PRINTER/LOWERCASE LPA0:", ""},
		{"START/QUEUE PRT161_A", ""},
		{"SHOW QUEUE/FULL PRT161_A", "Printer queue PRT161_A, idle, on GOVAX::LPA0:, mounted form DEFAULT\n" +
			"  /BASE_PRIORITY=4 /DEFAULT=(FEED,FORM=DEFAULT) Lowercase /OWNER=[SYSTEM] /PROTECTION=(S:M,O:D,G:R,W:S) /RETAIN /SEPARATE=(BURST,\n" +
			"  FLAG,TRAILER)\n"},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.command, got, c.want)
		}
	}
}
