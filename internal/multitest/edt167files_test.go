package multitest_test

import (
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// EDT's files in line mode (docs/planning/PHASE-167 - EDT line mode.md,
// subtask 6), through DCL and RMS, as VMS 7.1's EDT made and read them
// (testdata/edt167b's W01, W03, V01; edt167c's X01, X05).

// edt167FilesProcedure is the procedure TestEDT167Files runs.
var edt167FilesProcedure = []string{
	"$ SET DEFAULT DUA1:[EXP]",
	"$ SET NOON",
	"$ EDIT/EDT LIST.TXT",
	"WRITE PART.TXT 2 THRU 4",
	"WRITE SEQW.TXT /SEQUENCE:10:5",
	"INCLUDE PART.TXT",
	"INCLUDE NOSUCH.TXT",
	"INCLUDE .DAT",
	"INCLUDE PART",
	"INCLUDE [NOSUCHDIR]X.TXT",
	"INCLUDE *.TXT",
	"INCLUDE P*.TXT =W1",
	"INCLUDE S*.TXT;* =W1",
	"PRINT PART.LIS 2 THRU 4",
	"SHOW BUFFER",
	"TYPE BEGIN THRU 1",
	"SET HELP MYHELP",
	"SET HELP DUA1:[EXP]MINE",
	"SHOW HELP",
	"QUIT",
	`$ WRITE SYS$OUTPUT F$FILE("PART.TXT","RFM")," ",F$FILE("PART.TXT","RAT")," ",F$FILE("PART.TXT","MRS")`,
	`$ WRITE SYS$OUTPUT F$FILE("SEQW.TXT","RFM")," ",F$FILE("SEQW.TXT","FSZ")," ",F$FILE("SEQW.TXT","MRS")`,
	`$ WRITE SYS$OUTPUT F$FILE("PART.LIS","RFM")," ",F$FILE("PART.LIS","MRS")," ",F$FILE("PART.LIS","EOF")`,
	"$ EDIT/EDT SEQW.TXT",
	"TYPE 1 THRU 15",
	"QUIT",
	"$ CONVERT/FDL=LOG.FDL PART.TXT JOB.LOG",
	`$ WRITE SYS$OUTPUT F$FILE("JOB.LOG","RFM")," ",F$FILE("JOB.LOG","RAT")," ",F$FILE("JOB.LOG","FSZ")`,
	"$ EDIT/EDT JOB.LOG",
	"TYPE WHOLE",
	"EXIT JOBNEW.LOG",
	`$ WRITE SYS$OUTPUT F$FILE("JOBNEW.LOG","RFM")," ",F$FILE("JOBNEW.LOG","RAT")," ",F$FILE("JOBNEW.LOG","MRS")`,
	"$ CONVERT/FDL=SLF.FDL PART.TXT STMLF.TXT",
	"$ CONVERT/FDL=SCR.FDL PART.TXT STMCR.TXT",
	"$ CONVERT/FDL=STM.FDL PART.TXT STM.TXT",
	"$ EDIT/EDT STMLF.TXT",
	"TYPE WHOLE",
	"EXIT",
	"$ EDIT/EDT STMCR.TXT",
	"TYPE WHOLE",
	"EXIT",
	"$ EDIT/EDT STM.TXT",
	"TYPE WHOLE",
	"EXIT",
	`$ WRITE SYS$OUTPUT F$FILE("STMLF.TXT;2","RFM")," ",F$FILE("STMLF.TXT;2","RAT")," ",F$FILE("STMLF.TXT;2","MRS")`,
	`$ WRITE SYS$OUTPUT F$FILE("STMCR.TXT;2","RFM")," ",F$FILE("STMCR.TXT;2","RAT")," ",F$FILE("STMCR.TXT;2","MRS")`,
	`$ WRITE SYS$OUTPUT F$FILE("STM.TXT;2","RFM")," ",F$FILE("STM.TXT;2","RAT")," ",F$FILE("STM.TXT;2","MRS")`,
}

// edt167FilesOutput is what the procedure shows.
const edt167FilesOutput = `    1       Calendar for Tuesday
DUA1:[EXP]PART.TXT;1 3 lines
DUA1:[EXP]SEQW.TXT;1 4 lines
Include file does not exist
File name:DUA1:[EXP]NOSUCH.TXT;
%RMS-E-FNF, file not found
Include file could not be opened
File name:DUA1:[NOSUCHDIR]X.TXT;
%RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
Include file could not be opened
File name:P*.TXT
%RMS-F-FNM, error in file name
Include file could not be opened
File name:S*.TXT;*
%RMS-F-FNM, error in file name
=MAIN   15      lines
 PASTE  No      lines
    0.1     Staff meeting at nine, Glen Room
    0.2     Lecture at eleven
    0.3     Lunch seminar at noon
    0.4     a DAT line
    0.5     Staff meeting at nine, Glen Room
    0.6     Lecture at eleven
    0.7     Lunch seminar at noon
    0.71    Calendar for Tuesday
    0.72    Staff meeting at nine, Glen Room
    0.73    Lecture at eleven
    0.74    Lunch seminar at noon
    1       Calendar for Tuesday
Help file could not be opened
File name:SYS$HELP:[EXP]MYHELP.HLB;
Help file name: DUA1:[EXP]MINE.HLB;1
VAR CR 255
VFC 2 255
VAR 255 1
   10       Calendar for Tuesday
   10       Calendar for Tuesday
   15       Staff meeting at nine, Glen Room
VFC PRN 2
    1       Staff meeting at nine, Glen Room
    1       Staff meeting at nine, Glen Room
    2       Lecture at eleven
    3       Lunch seminar at noon
[EOB]
DUA1:[EXP]JOBNEW.LOG;1 3 lines
VAR CR 255
    1       Staff meeting at nine, Glen Room
    1       Staff meeting at nine, Glen Room
    2       Lecture at eleven
    3       Lunch seminar at noon
[EOB]
DUA1:[EXP]STMLF.TXT;2 3 lines
    1       Staff meeting at nine, Glen Room
    1       Staff meeting at nine, Glen Room
    2       Lecture at eleven
    3       Lunch seminar at noon
[EOB]
DUA1:[EXP]STMCR.TXT;2 3 lines
    1       Staff meeting at nine, Glen Room
    1       Staff meeting at nine, Glen Room
    2       Lecture at eleven
    3       Lunch seminar at noon
[EOB]
DUA1:[EXP]STM.TXT;2 3 lines
STMLF CR 255
STMCR CR 255
STM CR 255
`

// TestEDT167Files runs edt167FilesProcedure: WRITE's files and their
// attributes, /SEQUENCE's numbers read back, INCLUDE's names (a type or a
// name from the input's, "*" alone the input's field) and its three
// errors, SET HELP's library looked for (SYS$HELP, which has no
// translation here, taken as a device), PRINT's file, a print file's VFC control dropped (a batch log),
// and stream files kept by EXIT.
func TestEDT167Files(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true})
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP]")
	s.WriteFile("DUA1:[EXP]LIST.TXT", "Calendar for Tuesday", "Staff meeting at nine, Glen Room",
		"Lecture at eleven", "Lunch seminar at noon")
	s.WriteFile("DUA1:[EXP]LIST.DAT", "a DAT line")
	s.WriteFile("DUA1:[EXP]MINE.HLB", "a library SET HELP finds")
	s.WriteFile("DUA1:[EXP]LOG.FDL", "FILE", "ORGANIZATION sequential", "RECORD", "FORMAT vfc",
		"CONTROL_FIELD_SIZE 2", "CARRIAGE_CONTROL print")
	s.WriteFile("DUA1:[EXP]SLF.FDL", "FILE", "ORGANIZATION sequential", "RECORD", "FORMAT stream_lf",
		"CARRIAGE_CONTROL carriage_return")
	s.WriteFile("DUA1:[EXP]SCR.FDL", "FILE", "ORGANIZATION sequential", "RECORD", "FORMAT stream_cr",
		"CARRIAGE_CONTROL carriage_return")
	s.WriteFile("DUA1:[EXP]STM.FDL", "FILE", "ORGANIZATION sequential", "RECORD", "FORMAT stream",
		"CARRIAGE_CONTROL carriage_return")
	s.WriteFile("DUA1:[EXP]E.COM", edt167FilesProcedure...)

	got := s.Dispatch("@DUA1:[EXP]E.COM")
	if got != edt167FilesOutput {
		t.Errorf("output:\n%s\nwant:\n%s", got, edt167FilesOutput)
	}
}
