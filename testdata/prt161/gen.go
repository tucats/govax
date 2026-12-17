//go:build ignore

// gen writes Phase 161's probe of printing (README.md;
// docs/planning/PHASE-161 - print queues.md, Part D). It asks VMS:
//
//   - what a line printer is: SHOW DEVICE, SHOW PRINTER, F$GETDVI, and
//     what reaches it when a file is copied or written to it directly;
//   - forms: DEFINE/FORM, DELETE/FORM, SHOW QUEUE/FORM, and their errors;
//   - printer queues: INITIALIZE/QUEUE with each option, a second queue on
//     the device, SET QUEUE, SHOW QUEUE, SET DEVICE/SPOOLED;
//   - PRINT with each qualifier on a stopped queue, and SHOW ENTRY, SET
//     ENTRY, DELETE/ENTRY of print jobs;
//   - the symbiont: each job's bytes, which simh's line printer writes to
//     a host file, a marker job before each case so the cases can be told
//     apart; flag, burst, and trailer pages; forms; aborts, requeues,
//     pauses, /OPERATOR, /DELETE, a file deleted before its job prints;
//   - a batch job's log printed, with each disposition;
//   - generic queues;
//   - the services: prt161q.mar calls $SNDJBCW and $GETQUIW on printer
//     queues, print jobs, their files, and forms;
//   - the third run's definitions: $LPDEF, $PSMMSGDEF, $QMANMSGDEF, and
//     $SMBMSGDEF, assembled by real MACRO with GLOBAL (def_*.mar), whose
//     objects decode.go reads; and the printer's characteristic bits, a
//     failed job's condition, and when a printed /DELETE file goes.
//
// PRT161.COM runs one section at a time (its P1), so a ttprobe.py script
// (prt161.script) types each and waits for its end, and the terminal's
// whole text, /NOTIFY's and OPCOM's messages too, is in the raw log. Every
// file the cases print is made by the setup section with DCL, so its
// record format is VMS's own. Every wait is bounded. Run it from the
// repository root:
//
//	go run testdata/prt161/gen.go
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const dir = "testdata/prt161"

// The exchange volume's places, through the system logical name
// PRT161$DISK that the setup section defines.
const (
	disk    = "PRT161$DISK:"
	top     = disk + "[000000]"
	logs    = disk + "[PRT161LOG]"
	scratch = disk + "[PRT161SCR]"
	queue   = "PRT161_A" // the printer queue on LPA0: most cases use
	batchQ  = "PRT161_X" // a batch queue, for the log cases
)

// The files the setup section makes in [PRT161SCR], by what they hold.
const (
	plainFile  = scratch + "PRT161P.TXT"  // 150 numbered lines, mixed case: three pages of 66
	shortFile  = scratch + "PRT161S.TXT"  // three lines
	short2File = scratch + "PRT161S2.TXT" // three other lines
	lisFile    = scratch + "PRT161L.LIS"  // two lines, for PRINT's default type
	wideFile   = scratch + "PRT161W.TXT"  // lines of 80, 132, 133, 200, and 255 characters
	ffFile     = scratch + "PRT161FF.TXT" // form feeds, a tab, an escape, a carriage return
	ftnFile    = scratch + "PRT161F.DAT"  // FORTRAN carriage control
	ftn2File   = scratch + "PRT161F2.DAT" // the same, by CONVERT from variable length, carriage return
	vfcFile    = scratch + "PRT161V.LIS"  // DCL's output file: VFC, print carriage control
	bigFile    = scratch + "PRT161B.TXT"  // 3000 lines, for the cases that end a job midway
	plainVar   = scratch + "PRT161PC.TXT" // the plain file converted: variable length, carriage return
	plainLF    = scratch + "PRT161PL.TXT" // the plain file converted: Stream_LF
	ffVar      = scratch + "PRT161FC.TXT" // the form-feed file converted: variable length, carriage return
)

// files are the procedures and sources exchange.cmd copies to the volume's
// [000000].
var files = []string{"prt161.com", "prt161z.com", "prt161j.com", "prt161o.com", "prt161w.com", "prt161q.mar",
	"prt161r.mar", "def_lp.mar", "def_psm.mar", "def_qman.mar", "def_smb.mar"}

// defMacros are the definition macros the third run assembles, each by
// def_<key>.mar with GLOBAL, so its object's global symbol directory
// holds every name the macro defines (decode.go). A macro VMS 7.1
// doesn't have is an error in its assembly, and no object.
var defMacros = []struct{ key, macro string }{
	{"lp", "$LPDEF"},        // the line printer's characteristics (DEVDEPEND)
	{"psm", "$PSMMSGDEF"},   // the print symbiont's conditions
	{"qman", "$QMANMSGDEF"}, // the queue manager's (OPCOM's QUENOTSTART)
	{"smb", "$SMBMSGDEF"},   // the symbiont interface's
}

// printerToggles are SET PRINTER's characteristics (the DCL Dictionary),
// each as the third run sets it away from LPA0:'s state (A.4: No
// Carriage_return Formfeed Uppercase, No Passall No Wrap No Printall, No
// Fallback No Tab Truncate) and back. LOWERCASE's bit the second run
// found (bit 7), so it is not here.
var printerToggles = []struct{ set, back string }{
	{"CR", "NOCR"},
	{"FALLBACK", "NOFALLBACK"},
	{"NOFF", "FF"},
	{"PASSALL", "NOPASSALL"},
	{"POLLED", "NOPOLLED"},
	{"PRINTALL", "NOPRINTALL"},
	{"TAB", "NOTAB"},
	{"NOTRUNCATE", "TRUNCATE"},
	{"WRAP", "NOWRAP"},
}

// ---------------------------------------------------------------------
// A section of PRT161.COM being written.

type dcl struct {
	b strings.Builder
}

func (d *dcl) raw(s string) { d.b.WriteString(s) }

// line writes one command line.
func (d *dcl) line(format string, a ...any) { fmt.Fprintf(&d.b, "$ "+format+"\n", a...) }

// mark names the next case in the log.
func (d *dcl) mark(id, title string) {
	d.line("!")
	d.line(`WRITE SYS$OUTPUT "== %s %s"`, id, title)
}

// cmd writes one command, or, when it begins with a tab, the
// continuation of the command before it (a line without the "$").
func (d *dcl) cmd(c string) {
	if strings.HasPrefix(c, "\t") {
		d.raw(c + "\n")
	} else {
		d.line("%s", c)
	}
}

// c is a case: commands and the $STATUS the last leaves.
func (d *dcl) c(id, title string, commands ...string) {
	d.mark(id, title)

	for _, c := range commands {
		d.cmd(c)
	}

	d.line("SHOW SYMBOL $STATUS")
}

// show is commands with no $STATUS of interest.
func (d *dcl) show(commands ...string) {
	for _, c := range commands {
		d.cmd(c)
	}
}

// prt is a PRINT whose entry number, if it made one, is left in the
// symbol sym ("" if it made none), and the entry shown.
func (d *dcl) prt(id, title, sym, args string) {
	d.mark(id, title)
	d.queued(sym, "PRINT"+args)
	d.line(`IF %s .NES. "" THEN SHOW ENTRY/FULL '%s'`, sym, sym)
}

// queued is a command that may make a job: its $STATUS, and $ENTRY in sym.
func (d *dcl) queued(sym, command string) {
	d.line(`IF F$TYPE($ENTRY) .NES. "" THEN DELETE/SYMBOL/LOCAL $ENTRY`)
	d.line("%s", command)
	d.line("SHOW SYMBOL $STATUS")
	d.line(`%s = ""`, sym)
	d.line(`IF F$TYPE($ENTRY) .NES. "" THEN %s = $ENTRY`, sym)
	d.line(`WRITE SYS$OUTPUT "  %s = ", %s`, sym, sym)
}

// out is a printing case: a marker job naming it, then the job, each
// printed before the next begins, then the job as the queue retained it
// (the queue keeps every job, /RETAIN=ALL), deleted after. named says
// whether /NAME gives the job the case's id (else its first file's name).
func (d *dcl) out(id, title, args string, named bool) { d.outWait(id, title, args, named, 0) }

// outWait is out, waiting for the job no more than tries looks, 2
// seconds apart (WAITQ's own limit when 0): for a job that may never
// print.
func (d *dcl) outWait(id, title, args string, named bool, tries int) {
	d.mark(id, title)
	d.line("CALL MARK %s", id)

	name := ""
	if named {
		name = "/NAME=" + id
	}

	d.queued("E", fmt.Sprintf("PRINT/QUEUE=%s%s%s", queue, name, args))

	if tries > 0 {
		d.line("CALL WAITQ %s %d", queue, tries)
	} else {
		d.line("CALL WAITQ %s", queue)
	}

	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
}

// requeue stops queue q after its current job, sets it as the
// qualifiers say, and starts it again.
func (d *dcl) requeue(q, quals string) {
	d.show(
		"STOP/QUEUE/NEXT "+q,
		"CALL WAITSTOP "+q,
		"SET QUEUE"+quals+" "+q,
		"SHOW SYMBOL $STATUS",
		"START/QUEUE "+q,
		"SHOW QUEUE/FULL "+q,
	)
}

// ---------------------------------------------------------------------
// PRT161.COM.

func mainProc() string {
	d := &dcl{}

	d.raw(`$ ! PRT161.COM - Phase 161's probe of printing (testdata/prt161/README.md).
$ ! Written by testdata/prt161/gen.go. Run as SYSTEM from the exchange
$ ! volume, mounted /SYSTEM, one section at a time:
$ !
$ !     @DUA1:[000000]PRT161 SETUP
$ !
$ ! then DEVICE, FORMS, QUEUES, JOBS, FORMAT, FLAGS, OPTIONS, CONTROL,
$ ! LOGS, GENERIC, SERVICES, END, as prt161.script types them, or, for the
$ ! second run, MORE and END, as prt161b.script does, or, for the third,
$ ! DEFS and END, as prt161c.script does. It works on
$ ! LPA0: and on queues and forms of its own, PRT161_*; it makes SYS$PRINT
$ ! only if the VAX has none, and deletes it after. Each section's last
$ ! line is its marker, the words END and MARK joined, and its name.
$ !
$ SET NOON
$ IF P1 .EQS. "" THEN P1 = "SETUP"
$ SET VERIFY
$ GOTO 'P1'
$ !
`)

	setup(d)
	device(d)
	forms(d)
	queues(d)
	jobs(d)
	format(d)
	flags(d)
	options(d)
	control(d)
	logCases(d)
	generic(d)
	services(d)
	more(d)
	defs(d)
	end(d)

	d.raw(`$ !
$ DONE:
$ WRITE SYS$OUTPUT "END","MARK ",P1
$ EXIT
`)
	d.raw(subroutines())

	return d.b.String()
}

// section begins a section.
func (d *dcl) section(name string) {
	d.line("!")
	d.line("%s:", name)
	d.line(`WRITE SYS$OUTPUT "######## %s"`, name)
	d.line("SET DEFAULT %s", scratch)

	if name != "SETUP" {
		// A section run in a new login finds HADPRINT as the setup did.
		d.line(`IF F$TYPE(HADPRINT) .EQS. "" THEN HADPRINT == F$TRNLNM("PRT161$HADPRINT","LNM$SYSTEM")`)
	}
}

func (d *dcl) endSection() { d.line("GOTO DONE") }

// ftnRecords are PRT161F.DAT's records, as DCL expressions: each
// FORTRAN control (blank, 0, 1, +, $, NUL, an unknown one), a control
// alone, and an empty record.
var ftnRecords = []string{
	`" FORTRAN line 1, blank control"`,
	`" FORTRAN line 2, blank control"`,
	`"0FORTRAN line 3, zero: double space"`,
	`"1FORTRAN line 4, one: new page"`,
	`"+FORTRAN line 5, plus: overprint"`,
	`"$FORTRAN line 6, dollar: prompt"`,
	`" FORTRAN line 7, after the dollar"`,
	`""`,
	`"XFORTRAN line 9, X: unknown control"`,
	`NUL, "FORTRAN line 10, NUL control"`,
	`"1"`,
	`" FORTRAN line 12, after a 1 alone"`,
	`"+"`,
	`"0"`,
	`"$"`,
	`" FORTRAN line 16, after a $ alone"`,
	`"0FORTRAN line 17, last, zero"`,
}

// setup: the environment, the checks the run needs, and the files.
func setup(d *dcl) {
	d.section("SETUP")

	var ftn strings.Builder
	for _, r := range ftnRecords {
		fmt.Fprintf(&ftn, "$ WRITE F %s\n", r)
	}

	d.raw(strings.ReplaceAll(setupText, "@@FTN@@", ftn.String()))
	d.endSection()
}

// setupText is the setup section's text, @@FTN@@ standing for the
// WRITEs of ftnRecords.
const setupText = `$ HERE = F$ENVIRONMENT("PROCEDURE")
$ DEV = F$PARSE(HERE,,,"DEVICE")
$ DEFINE/SYSTEM/EXECUTIVE_MODE PRT161$DISK 'DEV'
$ SET DEFAULT PRT161$DISK:[PRT161SCR]
$ SET TERMINAL/WIDTH=132
$ SET PROCESS/PRIVILEGE=(OPER,SYSNAM,CMKRNL,SYSPRV)
$ @PRT161$DISK:[000000]PRT161Z
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME"), " ", F$GETSYI("NODENAME")
$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), " ", F$GETJPI("","UIC")
$ MCR SYSGEN
USE ACTIVE
SHOW DEFQUEPRI
SHOW MAXQUEPRI
EXIT
$ SHOW QUEUE/MANAGER/FULL
$ SHOW QUEUE/ALL/FULL
$ SHOW QUEUE/FORM/FULL
$ SHOW LOGICAL/FULL SYS$PRINT
$ SHOW DEVICE LP
$ X = F$GETQUI("CANCEL_OPERATION")
$ HADPRINT == F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME","SYS$PRINT") .NES. ""
$ IF F$TRNLNM("PRT161$MADE_SYSPRINT","LNM$SYSTEM") .NES. "" THEN HADPRINT == 0
$ DEFINE/SYSTEM PRT161$HADPRINT 'HADPRINT'
$ SHOW SYMBOL HADPRINT
$ !
$ ! LPA0: must exist, and no started queue but the probe's may be on it.
$ IF .NOT. F$GETDVI("LPA0","EXISTS") THEN GOTO NO_LPA0
$ BUSYQ = ""
$ X = F$GETQUI("CANCEL_OPERATION")
$ SQ_LOOP:
$ Q = F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME","*")
$ IF Q .EQS. "" THEN GOTO SQ_DONE
$ QD = F$GETQUI("DISPLAY_QUEUE","DEVICE_NAME","*","FREEZE_CONTEXT")
$ QS = F$GETQUI("DISPLAY_QUEUE","QUEUE_STOPPED","*","FREEZE_CONTEXT")
$ IF F$LOCATE("LPA0",QD) .LT. F$LENGTH(QD) .AND. QS .EQS. "FALSE" THEN BUSYQ = BUSYQ + Q + " "
$ GOTO SQ_LOOP
$ SQ_DONE:
$ IF BUSYQ .NES. "" THEN GOTO LPA0_BUSY
$ !
$ ! The printer's page length and width, kept for the end to put back.
$ DD = F$GETDVI("LPA0","DEVDEPEND")
$ PAGE = (DD .AND. %X7FFFFFFF) / 16777216
$ IF DD .LT. 0 THEN PAGE = PAGE + 128
$ WIDTH = F$GETDVI("LPA0","DEVBUFSIZ")
$ IF F$TRNLNM("PRT161$PRINTER","LNM$SYSTEM") .EQS. "" THEN -
	DEFINE/SYSTEM PRT161$PRINTER "''PAGE' ''WIDTH'"
$ SHOW LOGICAL PRT161$PRINTER
$ !
$ ! The files the cases print.
$ DELETE/NOLOG PRT161$DISK:[PRT161SCR]*.*;*
$ DELETE/NOLOG PRT161$DISK:[PRT161LOG]*.*;*
$ OPEN/WRITE F PRT161P.TXT
$ I = 1
$ MK_PLAIN:
$ WRITE F F$FAO("PRT161 plain line !3ZL: The quick brown fox jumps over the lazy dog.", I)
$ I = I + 1
$ IF I .LE. 150 THEN GOTO MK_PLAIN
$ CLOSE F
$ OPEN/WRITE F PRT161S.TXT
$ WRITE F "PRT161 short line 1"
$ WRITE F "PRT161 short line 2, Mixed Case"
$ WRITE F "PRT161 short line 3"
$ CLOSE F
$ OPEN/WRITE F PRT161S2.TXT
$ WRITE F "PRT161 second short file, line 1"
$ WRITE F "PRT161 second short file, line 2"
$ WRITE F "PRT161 second short file, line 3"
$ CLOSE F
$ OPEN/WRITE F PRT161L.LIS
$ WRITE F "PRT161 listing line 1"
$ WRITE F "PRT161 listing line 2"
$ CLOSE F
$ RULER = ""
$ I = 0
$ MK_RULER:
$ RULER = RULER + "1234567890"
$ I = I + 1
$ IF I .LT. 25 THEN GOTO MK_RULER
$ RULER = RULER + "12345"
$ OPEN/WRITE F PRT161W.TXT
$ WRITE F "W080:", F$EXTRACT(0,75,RULER)
$ WRITE F "W132:", F$EXTRACT(0,127,RULER)
$ WRITE F "W133:", F$EXTRACT(0,128,RULER)
$ WRITE F "W200:", F$EXTRACT(0,195,RULER)
$ WRITE F "W255:", F$EXTRACT(0,250,RULER)
$ WRITE F "after the wide lines"
$ CLOSE F
$ FF = " "
$ FF[0,8] = 12
$ TAB = " "
$ TAB[0,8] = 9
$ ESC = " "
$ ESC[0,8] = 27
$ CR = " "
$ CR[0,8] = 13
$ OPEN/WRITE F PRT161FF.TXT
$ WRITE F "line before a form feed"
$ WRITE F FF, "a form feed at the start of this line"
$ WRITE F FF
$ WRITE F "after a line that is only a form feed"
$ WRITE F "tab", TAB, "separated", TAB, "words"
$ WRITE F ""
$ WRITE F "   three leading spaces, and three trailing   "
$ WRITE F "an escape ", ESC, "[1m here"
$ WRITE F "a carriage return", CR, "inside"
$ WRITE F "form feed in the ", FF, "middle"
$ WRITE F "last line"
$ CLOSE F
$ CREATE PRT161F.FDL
FILE
	ORGANIZATION		sequential
RECORD
	CARRIAGE_CONTROL	fortran
	FORMAT			variable
	SIZE			0
$ CREATE PRT161C.FDL
FILE
	ORGANIZATION		sequential
RECORD
	CARRIAGE_CONTROL	carriage_return
	FORMAT			variable
	SIZE			0
$ !
$ ! PRT161F.DAT: FORTRAN carriage control, each record's first byte its
$ ! control. CREATE/FDL makes the file, and OPEN/APPEND writes the records
$ ! as they are. (The first run CONVERTed DCL's VFC file, and CONVERT put
$ ! a blank control before every record.) PRT161F2.DAT is the same text
$ ! CONVERTed from variable length with carriage return, to see what
$ ! CONVERT does with it.
$ NUL = " "
$ NUL[0,8] = 0
$ CREATE/FDL=PRT161F.FDL PRT161F.DAT
$ OPEN/APPEND F PRT161F.DAT
@@FTN@@$ CLOSE F
$ OPEN/WRITE F PRT161FT.TXT
@@FTN@@$ CLOSE F
$ CONVERT/FDL=PRT161C.FDL PRT161FT.TXT PRT161FV.TXT
$ CONVERT/FDL=PRT161F.FDL PRT161FV.TXT PRT161F2.DAT
$ !
$ CONVERT/FDL=PRT161C.FDL PRT161P.TXT PRT161PC.TXT
$ CONVERT/FDL=PRT161C.FDL PRT161FF.TXT PRT161FC.TXT
$ CREATE PRT161L.FDL
FILE
	ORGANIZATION		sequential
RECORD
	CARRIAGE_CONTROL	carriage_return
	FORMAT			stream_lf
	SIZE			0
$ CONVERT/FDL=PRT161L.FDL PRT161P.TXT PRT161PL.TXT
$ @PRT161$DISK:[000000]PRT161O/OUTPUT=PRT161$DISK:[PRT161SCR]PRT161V.LIS
$ OPEN/WRITE F PRT161B.TXT
$ I = 1
$ MK_BIG:
$ WRITE F F$FAO("PRT161 big line !4ZL", I)
$ I = I + 1
$ IF I .LE. 3000 THEN GOTO MK_BIG
$ CLOSE F
$ DIRECTORY/FULL PRT161P.TXT,PRT161PC.TXT,PRT161PL.TXT,PRT161FF.TXT,PRT161FC.TXT,PRT161F.DAT,PRT161F2.DAT,PRT161V.LIS
$ DIRECTORY/SIZE/DATE PRT161$DISK:[PRT161SCR]
$ DUMP/RECORD PRT161F.DAT
$ DUMP/RECORD PRT161F2.DAT
$ DUMP/RECORD PRT161V.LIS
$ DUMP/RECORD PRT161FF.TXT
$ WRITE SYS$OUTPUT "PRT161 SETUP ","READY"
$ GOTO DONE
$ NO_LPA0:
$ WRITE SYS$OUTPUT "PRT161 SETUP FAILED: there is no LPA0:"
$ GOTO DONE
$ LPA0_BUSY:
$ WRITE SYS$OUTPUT "PRT161 SETUP FAILED: a started queue is on LPA0: ", BUSYQ
$ WRITE SYS$OUTPUT "Stop it (STOP/QUEUE/NEXT), run the setup again, and start it after the END section."
`

// device: the printer before any queue is on it.
func device(d *dcl) {
	d.section("DEVICE")
	d.c("D01", "SHOW DEVICE of the printers", "SHOW DEVICE LP", "SHOW DEVICE/FULL LPA0:")
	d.c("D02", "SHOW PRINTER", "SHOW PRINTER LPA0:")
	d.mark("D03", "F$GETDVI's items")

	for _, item := range []string{"EXISTS", "DEVCLASS", "DEVTYPE", "DEVBUFSIZ", "DEVDEPEND", "DEVDEPEND2",
		"DEVCHAR", "DEVCHAR2", "DEVSTS", "STS", "OPCNT", "ERRCNT", "REFCNT", "OWNUIC", "VPROT",
		"FULLDEVNAM", "DEVNAM", "ALLDEVNAM", "UNIT", "PID", "SPL", "ALL", "AVL", "MNT", "ODV",
		"IDV", "REC", "CCL", "SQD", "SHR", "TRM", "RCK", "WCK", "DIR", "FOD"} {
		d.line(`WRITE SYS$OUTPUT "  %s ", F$GETDVI("LPA0:","%s")`, item, item)
	}

	d.c("D04", "COPY a file to the printer", "COPY "+shortFile+" LPA0:")
	d.c("D05", "COPY the plain file to the printer: does the driver make pages?", "COPY "+plainFile+" LPA0:")
	d.c("D06", "COPY the form-feed file to the printer", "COPY "+ffFile+" LPA0:")
	d.c("D06A", "COPY the converted plain and form-feed files to the printer", "COPY "+plainVar+" LPA0:",
		"COPY "+ffVar+" LPA0:")
	d.c("D07", "COPY the wide file to the printer", "COPY "+wideFile+" LPA0:")
	d.c("D08", "COPY the FORTRAN file to the printer", "COPY "+ftnFile+" LPA0:")
	d.c("D09", "COPY the VFC file to the printer", "COPY "+vfcFile+" LPA0:")
	d.c("D10", "OPEN/WRITE to the printer",
		"OPEN/WRITE P LPA0:", `WRITE P "D10 written with OPEN/WRITE, line 1"`, `WRITE P "D10 line 2"`, "CLOSE P")
	d.c("D11", "TYPE/OUTPUT to the printer", "TYPE/OUTPUT=LPA0: "+short2File)
	d.c("D12", "SET PRINTER/PAGE=30/WIDTH=80, then the plain and wide files",
		"SET PRINTER/PAGE=30/WIDTH=80 LPA0:", "SHOW PRINTER LPA0:",
		"COPY "+plainFile+" LPA0:", "COPY "+wideFile+" LPA0:")
	d.line("CALL PUTBACK")
	d.c("D13", "the printer put back", "SHOW PRINTER LPA0:")
	d.c("D14", "ALLOCATE and DEALLOCATE", "ALLOCATE LPA0:", "SHOW DEVICE LPA0:", "DEALLOCATE LPA0:")
	d.endSection()
}

// forms: DEFINE/FORM, DELETE/FORM, SHOW QUEUE/FORM.
func forms(d *dcl) {
	d.section("FORMS")
	d.c("F01", "the forms there are", "SHOW QUEUE/FORM", "SHOW QUEUE/FORM/FULL")
	d.c("F02", "DEFINE/FORM with every attribute, WRAP", defineF)
	d.c("F03", "DEFINE/FORM TRUNCATE", defineT)
	d.c("F04", "DEFINE/FORM with no attributes", "DEFINE/FORM PRT161_N 163")
	d.c("F05", "SHOW QUEUE/FORM of the three", "SHOW QUEUE/FORM PRT161*", "SHOW QUEUE/FORM/FULL PRT161*")
	d.c("F06", "DEFINE/FORM of a name in use, other number", "DEFINE/FORM PRT161_F 164")
	d.c("F07", "DEFINE/FORM of a number in use, other name", "DEFINE/FORM PRT161_X 161")
	d.c("F08", "DEFINE/FORM of a name in use, its own number: a change?",
		"DEFINE/FORM PRT161_N 163/LENGTH=30/DESCRIPTION=CHANGED", "SHOW QUEUE/FORM/FULL PRT161_N")
	d.c("F09", "DEFINE/FORM, length 0", "DEFINE/FORM PRT161_Z 165/LENGTH=0")
	d.c("F10", "DEFINE/FORM, width 0", "DEFINE/FORM PRT161_Z 165/WIDTH=0")
	d.c("F11", "DEFINE/FORM, margins larger than the page",
		"DEFINE/FORM PRT161_Z 165/LENGTH=20/MARGIN=(TOP=15,BOTTOM=10)")
	d.c("F12", "DEFINE/FORM, number 0", "DEFINE/FORM PRT161_Z 0")
	d.c("F13", "DEFINE/FORM, number 1000", "DEFINE/FORM PRT161_Z 1000")
	d.c("F14", "DEFINE/FORM, a 32-character name", "DEFINE/FORM PRT161_FORM_NAME_OF_32_CHARACTERS 166")
	d.c("F15", "DEFINE/FORM, /SHEET_FEED/SETUP/NOWRAP/NOTRUNCATE", defineS, "SHOW QUEUE/FORM/FULL PRT161_S")
	d.c("F16", "DEFINE/FORM, /WRAP and /TRUNCATE both", "DEFINE/FORM PRT161_Z 165/WRAP/TRUNCATE")
	d.formItems("F17", "F18")
	d.c("F19", "DELETE/FORM", "DELETE/FORM PRT161_S")
	d.c("F20", "DELETE/FORM of a missing form", "DELETE/FORM NOSUCH161")
	d.c("F21", "DELETE/FORM DEFAULT", "DELETE/FORM DEFAULT")
	d.c("F22", "SHOW QUEUE/FORM of a missing form", "SHOW QUEUE/FORM NOSUCH161")
	d.endSection()
}

// The forms the cases use.
const (
	defineF = `DEFINE/FORM PRT161_F 161/LENGTH=20/WIDTH=60/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)` +
		`/STOCK=PRT161_STOCK/DESCRIPTION="Phase 161 form"/WRAP`
	defineT = "DEFINE/FORM PRT161_T 162/LENGTH=20/WIDTH=60/TRUNCATE"
	defineS = "DEFINE/FORM PRT161_S 167/SHEET_FEED/SETUP=PRT161MOD/NOWRAP/NOTRUNCATE"
)

// formItems is F$GETQUI's form items, of PRT161_F and DEFAULT (case a),
// and of a form there isn't (case b). The first run lost about 2 KB of
// the terminal's output in case a, so the second waits a second between
// the forms.
func (d *dcl) formItems(a, b string) {
	d.mark(a, "F$GETQUI DISPLAY_FORM of PRT161_F and DEFAULT")

	for i, form := range []string{"PRT161_F", "DEFAULT"} {
		if i > 0 {
			d.line("WAIT 0:0:1")
		}

		for _, item := range []string{"FORM_NAME", "FORM_NUMBER", "FORM_LENGTH", "FORM_WIDTH", "FORM_MARGIN_TOP",
			"FORM_MARGIN_BOTTOM", "FORM_MARGIN_LEFT", "FORM_MARGIN_RIGHT", "FORM_STOCK", "FORM_DESCRIPTION",
			"FORM_FLAGS", "FORM_SETUP_MODULES", "FORM_SHEET_FEED", "FORM_TRUNCATE", "FORM_WRAP"} {
			d.line(`WRITE SYS$OUTPUT "  %s %s ", F$GETQUI("DISPLAY_FORM","%s","%s")`, form, item, item, form)
		}
	}

	d.c(b, "F$GETQUI DISPLAY_FORM of a missing form", `X = F$GETQUI("DISPLAY_FORM","FORM_NUMBER","NOSUCH161")`,
		"SHOW SYMBOL X")
}

// queueOptions is a printer queue, PRT161_E, given every option by an
// INITIALIZE and a SET (case a), then a mounted form of another stock
// (case b), and its items by F$GETQUI (case c). PRT161_F and PRT161_T
// must exist. The first run's case a wrote its continuation lines with
// a "$", so neither command ran.
func (d *dcl) queueOptions(a, b, c string) {
	d.c(a, "every option (an INITIALIZE and a SET, each short enough for DCL)",
		"INITIALIZE/QUEUE/ON=LPA0:/DEFAULT=(FLAG=ONE,BURST,TRAILER=ONE,NOFEED,FORM=PRT161_F)/SEPARATE=(FLAG,BURST,TRAILER) -",
		"	/FORM_MOUNTED=PRT161_F/RETAIN=ERROR/LIBRARY=PRT161LIB/PROCESSOR=PRTSMB PRT161_E",
		"SHOW SYMBOL $STATUS",
		`SET QUEUE/DESCRIPTION="Phase 161 queue"/OWNER_UIC=[1,4]/PROTECTION=(S:M,O:D,G:R,W:S) -`,
		"	/RECORD_BLOCKING/SCHEDULE=NOSIZE/BLOCK_LIMIT=(10,1000)/BASE_PRIORITY=3 PRT161_E",
		"SHOW QUEUE/FULL PRT161_E")
	d.c(b, "a mounted form of another stock than the default form's", "SET QUEUE/FORM_MOUNTED=PRT161_T PRT161_E",
		"SHOW QUEUE/FULL PRT161_E")
	d.mark(c, "its flags by F$GETQUI")

	for _, item := range []string{"QUEUE_FLAGS", "QUEUE_STATUS", "DEFAULT_FORM_NAME", "FORM_NAME", "LIBRARY_SPECIFICATION",
		"PROCESSOR", "JOB_SIZE_MINIMUM", "JOB_SIZE_MAXIMUM", "QUEUE_DESCRIPTION", "OWNER_UIC", "PROTECTION",
		"BASE_PRIORITY", "QUEUE_FILE_FLAG", "QUEUE_FILE_BURST", "QUEUE_FILE_TRAILER", "QUEUE_FILE_PAGINATE",
		"QUEUE_JOB_FLAG", "QUEUE_JOB_BURST", "QUEUE_JOB_TRAILER", "QUEUE_RETAIN_ERROR", "QUEUE_RECORD_BLOCKING",
		"QUEUE_JOB_SIZE_SCHED"} {
		d.line(`WRITE SYS$OUTPUT "  %s ", F$GETQUI("DISPLAY_QUEUE","%s","PRT161_E")`, item, item)
	}
}

// queues: printer queues, stopped, and one started.
func queues(d *dcl) {
	d.section("QUEUES")
	d.c("Q01", "INITIALIZE/QUEUE/ON=LPA0", "INITIALIZE/QUEUE/ON=LPA0: "+queue,
		"SHOW QUEUE "+queue, "SHOW QUEUE/FULL "+queue)
	d.mark("Q02", "F$GETQUI DISPLAY_QUEUE of it")

	for _, item := range []string{"QUEUE_NAME", "QUEUE_STATUS", "QUEUE_FLAGS", "DEVICE_NAME", "FORM_NAME", "FORM_STOCK",
		"DEFAULT_FORM_NAME", "DEFAULT_FORM_STOCK", "JOB_LIMIT", "BASE_PRIORITY", "OWNER_UIC", "PROTECTION",
		"LIBRARY_SPECIFICATION", "PROCESSOR", "JOB_RESET_MODULES", "JOB_SIZE_MINIMUM", "JOB_SIZE_MAXIMUM",
		"QUEUE_DESCRIPTION", "SCSNODE_NAME", "GENERIC_TARGET", "CHARACTERISTICS",
		"QUEUE_PRINTER", "QUEUE_BATCH", "QUEUE_GENERIC", "QUEUE_STOPPED", "QUEUE_FILE_FLAG", "QUEUE_FILE_BURST",
		"QUEUE_FILE_TRAILER", "QUEUE_FILE_PAGINATE", "QUEUE_JOB_FLAG", "QUEUE_JOB_BURST", "QUEUE_JOB_TRAILER",
		"QUEUE_LOWERCASE", "QUEUE_RECORD_BLOCKING", "QUEUE_RETAIN_ALL", "QUEUE_RETAIN_ERROR",
		"QUEUE_JOB_SIZE_SCHED", "QUEUE_NO_INITIAL_FF", "QUEUE_GENERIC_SELECTION"} {
		d.line(`WRITE SYS$OUTPUT "  %s ", F$GETQUI("DISPLAY_QUEUE","%s","%s")`, item, item, queue)
	}

	d.c("Q03", "a second queue on LPA0:", "INITIALIZE/QUEUE/ON=LPA0: PRT161_B", "SHOW QUEUE/FULL PRT161_B")
	d.c("Q04", "START/QUEUE, then the second", "START/QUEUE "+queue, "SHOW QUEUE/FULL "+queue,
		"START/QUEUE PRT161_B", "SHOW SYMBOL $STATUS", "SHOW QUEUE/FULL PRT161_B")
	d.c("Q05", "SHOW DEVICE with a queue started on it", "SHOW DEVICE/FULL LPA0:")
	d.c("Q06", "COPY to the printer with a queue started on it", "COPY "+shortFile+" LPA0:")
	d.c("Q07", "OPEN/WRITE to it", "OPEN/WRITE P LPA0:", `WRITE P "Q07"`, "CLOSE P")
	d.c("Q08", "INITIALIZE/QUEUE/START on LPA0: with a queue started on it",
		"INITIALIZE/QUEUE/ON=LPA0:/START PRT161_C", "SHOW QUEUE/FULL PRT161_C")
	d.c("Q09", "STOP/QUEUE/NEXT", "STOP/QUEUE/NEXT "+queue, "CALL WAITSTOP "+queue, "SHOW QUEUE/FULL "+queue)
	d.c("Q10", "INITIALIZE/QUEUE with no /ON", "INITIALIZE/QUEUE PRT161_D", "SHOW QUEUE/FULL PRT161_D",
		"START/QUEUE PRT161_D", "SHOW SYMBOL $STATUS", "SHOW QUEUE/FULL PRT161_D")
	d.c("Q11", "INITIALIZE/QUEUE/ON=LPA9: (no such device)", "INITIALIZE/QUEUE/ON=LPA9: PRT161_E",
		"SHOW QUEUE/FULL PRT161_E", "START/QUEUE PRT161_E", "SHOW SYMBOL $STATUS", "SHOW QUEUE/FULL PRT161_E")
	d.c("Q12", "INITIALIZE/QUEUE/ON a disk", "INITIALIZE/QUEUE/ON=PRT161$DISK: PRT161_H",
		"SHOW QUEUE/FULL PRT161_H")
	d.queueOptions("Q13", "Q13B", "Q14")

	d.c("Q15", "a printer queue's /JOB_LIMIT=2", "INITIALIZE/QUEUE/ON=LPA0:/JOB_LIMIT=2 PRT161_E",
		"SHOW QUEUE/FULL PRT161_E")
	d.c("Q16", "a printer queue's /CPUDEFAULT and /WSDEFAULT",
		"INITIALIZE/QUEUE/ON=LPA0:/CPUDEFAULT=100/WSDEFAULT=200 PRT161_E", "SHOW QUEUE/FULL PRT161_E")
	d.c("Q17", "SET QUEUE of the options", "SET QUEUE/NOSEPARATE/DEFAULT=(FEED,NOFLAG)/FORM_MOUNTED=DEFAULT/NORETAIN PRT161_E",
		"SHOW QUEUE/FULL PRT161_E")
	d.c("Q17B", "SET QUEUE/NOLIBRARY (VMS 7.1's DCL has no /NOLIBRARY)", "SET QUEUE/NOLIBRARY PRT161_E")
	d.c("Q18", "SET QUEUE/ON", "SET QUEUE/ON=LPA0: PRT161_E")
	d.c("Q19", "INITIALIZE/QUEUE/BATCH of the printer queue", "INITIALIZE/QUEUE/BATCH PRT161_E",
		"SHOW QUEUE/FULL PRT161_E")
	d.c("Q20", "/DEFAULT on a batch queue", "INITIALIZE/QUEUE/BATCH/DEFAULT=FLAG "+batchQ)
	d.c("Q21", "the batch queue", "INITIALIZE/QUEUE/BATCH/JOB_LIMIT=1 "+batchQ, "SHOW QUEUE/FULL "+batchQ)
	d.c("Q22", "SHOW QUEUE's kinds", "SHOW QUEUE/DEVICE PRT161*", "SHOW QUEUE/BATCH PRT161*",
		"SHOW QUEUE/DEVICE=PRINTER PRT161*", "SHOW QUEUE/BRIEF PRT161*", "SHOW QUEUE/FULL/ALL PRT161*")
	d.c("Q23", "DEFINE/CHARACTERISTIC, for the jobs", "DEFINE/CHARACTERISTIC PRT161_C 101")
	d.c("Q24", "SET DEVICE/SPOOLED to the stopped queue, then a COPY to the printer",
		"SET DEVICE/SPOOLED=("+queue+","+disk+") LPA0:", "SHOW DEVICE/FULL LPA0:", "COPY "+shortFile+" LPA0:",
		"SHOW QUEUE/FULL/ALL "+queue, "SET DEVICE/NOSPOOLED LPA0:", "SHOW DEVICE/FULL LPA0:")
	d.line("CALL CLEARQ " + queue)
	d.c("Q25", "DELETE/QUEUE of the queues the jobs don't use",
		"DELETE/QUEUE PRT161_B", "DELETE/QUEUE PRT161_C", "DELETE/QUEUE PRT161_D",
		"DELETE/QUEUE PRT161_E", "DELETE/QUEUE PRT161_H")
	d.endSection()
}

// jobs: PRINT on the stopped queue, and the job commands.
func jobs(d *dcl) {
	d.section("JOBS")
	d.line("SHOW QUEUE/FULL " + queue)
	d.mark("J00", "PRINT with no /QUEUE (only when there is no SYS$PRINT)")
	d.line(`IF HADPRINT THEN WRITE SYS$OUTPUT "  passed over: SYS$PRINT exists"`)
	d.line(`IF .NOT. HADPRINT THEN PRINT ` + shortFile)
	d.line("SHOW SYMBOL $STATUS")

	q := "/QUEUE=" + queue + " "

	d.prt("J01", "PRINT/QUEUE", "J01", q+shortFile)
	d.entryItems("J01A", "J01")

	d.prt("J02", "PRINT/DEVICE", "J02", "/DEVICE="+queue+" "+shortFile)
	d.prt("J03", "PRINT's default type .LIS", "J03", q+scratch+"PRT161L")
	d.prt("J04", "a wildcard", "J04", q+scratch+"PRT161S*.TXT")
	d.prt("J05", "files with +", "J05", q+shortFile+"+"+short2File)
	d.prt("J06", "files with a comma, the second's type from the first", "J06", q+shortFile+","+scratch+"PRT161P")
	d.prt("J07", "a missing file", "J07", q+scratch+"NOSUCH161.TXT")
	d.prt("J08", "a missing file among others", "J08", q+shortFile+","+scratch+"NOSUCH161.TXT")
	d.prt("J09", "a missing queue", "J09", "/QUEUE=NOSUCH161 "+shortFile)
	d.prt("J10", "a batch queue", "J10", "/QUEUE="+batchQ+" "+shortFile)
	d.prt("J11", "/NAME/NOTE/HOLD/PRIORITY/NOTIFY", "J11",
		q+`/NAME=PRT161NAMED/NOTE="a note for the flag page"/HOLD/PRIORITY=50/NOTIFY `+shortFile)
	d.prt("J12", "/AFTER", "J12", q+"/AFTER=TOMORROW "+shortFile)
	d.prt("J13", "/COPIES/JOB_COUNT", "J13", q+"/COPIES=3/JOB_COUNT=2 "+shortFile)
	d.prt("J14", "/FORM", "J14", q+"/FORM=PRT161_F "+shortFile)
	d.prt("J15", "/FORM of a missing form", "J15", q+"/FORM=NOSUCH161 "+shortFile)
	d.prt("J16", "/CHARACTERISTICS", "J16", q+"/CHARACTERISTICS=PRT161_C "+shortFile)
	d.prt("J17", "/BURST/FLAG/TRAILER", "J17", q+"/BURST/FLAG/TRAILER "+shortFile)
	d.prt("J18", "=ONE", "J18", q+"/BURST=ONE/FLAG=ONE/TRAILER=ONE "+shortFile+","+short2File)
	d.prt("J19", "/NOBURST/NOFLAG/NOTRAILER", "J19", q+"/NOBURST/NOFLAG/NOTRAILER "+shortFile)
	d.prt("J20", "positional: per file", "J20",
		q+shortFile+"/COPIES=2/HEADER,"+plainFile+"/PAGES=(2,3)/SPACE")
	d.prt("J21", "positional: before the files", "J21", q+"/COPIES=2/HEADER/SPACE/NOFEED/PASSALL/DELETE "+shortFile)
	d.prt("J22", "/FEED", "J22", q+"/FEED "+shortFile)
	d.prt("J23", "/LOWERCASE", "J23", q+"/LOWERCASE "+shortFile)
	d.prt("J24", "/SETUP", "J24", q+"/SETUP=PRT161MOD "+shortFile)
	d.prt("J25", "/PARAMETERS", "J25", q+`/PARAMETERS=(ALPHA,"b c","D=1") `+shortFile)
	d.prt("J26", "/OPERATOR", "J26", q+`/OPERATOR="J26 operator message" `+shortFile)
	d.prt("J27", "/NORESTART", "J27", q+"/NORESTART "+shortFile)
	d.prt("J28", "/RETAIN=ALWAYS", "J28", q+"/RETAIN=ALWAYS "+shortFile)
	d.prt("J29", "/RETAIN=UNTIL", "J29", q+"/RETAIN=UNTIL=TOMORROW "+shortFile)
	d.prt("J30", "/NOIDENTIFY", "J30", q+"/NOIDENTIFY "+shortFile)
	d.prt("J31", "/PAGES=2", "J31", q+"/PAGES=2 "+plainFile)
	d.prt("J32", `/PAGES=(3,"")`, "J32", q+`/PAGES=(3,"") `+plainFile)
	d.prt("J33", "/PAGES=(5,2)", "J33", q+"/PAGES=(5,2) "+plainFile)
	d.prt("J34", "/COPIES=0", "J34", q+"/COPIES=0 "+shortFile)
	d.prt("J35", "/COPIES=256", "J35", q+"/COPIES=256 "+shortFile)
	d.prt("J36", "/JOB_COUNT=0", "J36", q+"/JOB_COUNT=0 "+shortFile)
	d.prt("J37", "/STYLE (7.3's)", "J37", q+"/STYLE=EXPANDED "+shortFile)
	d.prt("J38", "/USER", "J38", q+"/USER=TESTER "+shortFile)
	d.prt("J39", "/REMOTE", "J39", q+"/REMOTE "+shortFile)
	d.prt("J40", "/SINCE/EXCLUDE on a wildcard", "J40", q+"/SINCE=TODAY/EXCLUDE=PRT161S2.TXT "+scratch+"PRT161S*.TXT")
	d.prt("J41", "/BY_OWNER", "J41", q+"/BY_OWNER=[1,4] "+scratch+"PRT161S*.TXT")
	d.prt("J42", "/FLAG=WHAT", "J42", q+"/FLAG=WHAT "+shortFile)
	d.prt("J43", "/NAME of 40 characters", "J43", q+"/NAME=PRT161_A_JOB_NAME_OF_FORTY_CHARACTERS_ "+shortFile)
	d.prt("J44", "/PRIORITY=256", "J44", q+"/PRIORITY=256 "+shortFile)
	d.prt("J45", "a directory as the file", "J45", q+disk+"[000000]PRT161SCR.DIR")
	d.c("J46", "SHOW QUEUE of the jobs", "SHOW QUEUE "+queue, "SHOW QUEUE/ALL "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.c("J47", "SHOW ENTRY", "SHOW ENTRY", "SHOW ENTRY/FULL 'J11'", "SHOW ENTRY/BRIEF 'J11'")

	for n, c := range [][2]string{
		{"/COPIES=5", "J01"}, {"/JOB_COUNT=3", "J01"}, {"/NAME=RENAMED", "J01"}, {"/FORM=PRT161_F", "J01"},
		{`/NOTE="changed note"`, "J01"}, {"/HEADER", "J01"}, {"/SPACE", "J01"}, {"/PAGES=(2,4)", "J01"},
		{"/NOFEED", "J01"}, {"/PASSALL", "J01"}, {"/BURST/FLAG/TRAILER", "J01"}, {"/LOWERCASE", "J01"},
		{`/OPERATOR="new"`, "J01"}, {"/PARAMETERS=X", "J01"}, {"/SETUP=M", "J01"}, {"/PRIORITY=10", "J01"},
		{"/RELEASE", "J11"}, {"/HOLD", "J01"}, {"/NORESTART", "J01"}, {"/RETAIN=ERROR", "J01"},
		{"/COPIES=2", "J05"}, {"/FORM=NOSUCH161", "J01"}, {"/REQUEUE=" + batchQ, "J01"},
		{"/CHARACTERISTICS=PRT161_C", "J01"}, {"/DELETE", "J01"},
	} {
		d.c(fmt.Sprintf("J%d", 70+n), "SET ENTRY "+c[0],
			fmt.Sprintf("IF %s .NES. \"\" THEN SET ENTRY '%s' %s", c[1], c[1], c[0]))
		d.line(`IF %s .NES. "" THEN SHOW ENTRY/FULL '%s'`, c[1], c[1])
	}

	d.c("J60", "DELETE/ENTRY", "IF J02 .NES. \"\" THEN DELETE/ENTRY='J02'")
	d.c("J61", "SHOW ENTRY of the deleted entry", "IF J02 .NES. \"\" THEN SHOW ENTRY 'J02'")
	d.c("J62", "DELETE/ENTRY of it again", "IF J02 .NES. \"\" THEN DELETE/ENTRY='J02'")
	d.c("J63", "DELETE/ENTRY with /QUEUE", "IF J03 .NES. \"\" THEN DELETE/ENTRY='J03' "+queue)
	d.c("J64", "the queue after", "SHOW QUEUE/FULL/ALL "+queue)
	d.line("CALL CLEARQ " + queue)
	d.endSection()
}

// entryItems is F$GETQUI's items of the entry in symbol sym, and of each
// of its files. Only a wildcard DISPLAY_ENTRY gives DISPLAY_FILE a job to
// look in (the system services manual's $GETQUI; the first run's J01A,
// without "WILDCARD", was JBC-E-NOJOBCTX), so the entry is looked up
// that way, and each file then shown by an item that moves to it and the
// rest with FREEZE_CONTEXT, until there is none.
func (d *dcl) entryItems(id, sym string) {
	d.mark(id, "the entry and its files by F$GETQUI")
	d.line(`IF %s .EQS. "" THEN GOTO %s_END`, sym, id)
	d.line(`X = F$GETQUI("CANCEL_OPERATION")`)
	d.line(`WRITE SYS$OUTPUT "  entry ", F$GETQUI("DISPLAY_ENTRY","ENTRY_NUMBER",%s,"WILDCARD")`, sym)

	for _, item := range []string{"JOB_NAME", "JOB_STATUS", "JOB_FLAGS", "JOB_COPIES", "JOB_COPIES_DONE",
		"FORM_NAME", "FORM_STOCK", "JOB_SIZE", "NOTE", "OPERATOR_REQUEST", "PRIORITY", "QUEUE_NAME", "FILE_COUNT",
		"USERNAME", "UIC", "PENDING_JOB_REASON", "CHARACTERISTICS", "PARAMETER_1", "PARAMETER_2", "JOB_PENDING",
		"JOB_RESTART", "JOB_RETAINED", "JOB_FILE_FLAG", "JOB_FILE_BURST", "JOB_FILE_TRAILER", "JOB_FILE_PAGINATE",
		"JOB_LOWERCASE", "JOB_NOTIFY"} {
		d.line(`WRITE SYS$OUTPUT "  %s ", F$GETQUI("DISPLAY_ENTRY","%s",%s,"WILDCARD,FREEZE_CONTEXT")`, item, item, sym)
	}

	d.line("N = 0")
	d.line("%s_FILE:", id)
	d.line(`S = F$GETQUI("DISPLAY_FILE","FILE_SPECIFICATION")`)
	d.line(`WRITE SYS$OUTPUT "  file ", N + 1, " FILE_SPECIFICATION ", S`)
	d.line(`IF S .EQS. "" .OR. N .GE. 4 THEN GOTO %s_END`, id)

	for _, item := range []string{"FILE_FLAGS", "FILE_STATUS", "FILE_COPIES", "FILE_COPIES_DONE",
		"FIRST_PAGE", "LAST_PAGE", "FILE_SETUP_MODULES", "FILE_IDENTIFICATION", "FILE_BURST", "FILE_FLAG",
		"FILE_TRAILER", "FILE_PAGINATE", "FILE_PAGE_HEADER", "FILE_DOUBLE_SPACE", "FILE_PASSALL", "FILE_DELETE"} {
		d.line(`WRITE SYS$OUTPUT "    %s ", F$GETQUI("DISPLAY_FILE","%s",,"FREEZE_CONTEXT")`, item, item)
	}

	d.line("N = N + 1")
	d.line("GOTO %s_FILE", id)
	d.line("%s_END:", id)
	d.line(`X = F$GETQUI("CANCEL_OPERATION")`)
}

// startPrinting starts the queue for the printing sections, keeping each
// ended job so SHOW ENTRY can show it.
func (d *dcl) startPrinting() {
	d.show(
		"CALL CLEARQ "+queue,
		"SET QUEUE/RETAIN=ALL "+queue,
		"START/QUEUE "+queue,
		"SHOW QUEUE/FULL "+queue,
	)
}

// format: how the symbiont formats files, with the default form.
func format(d *dcl) {
	d.section("FORMAT")
	d.startPrinting()
	d.out("P01", "the plain file, the defaults", " "+plainFile, true)
	d.out("P02", "the plain file, its own name", " "+plainFile, false)
	d.out("P02A", "the plain file as variable length, carriage return", " "+plainVar, true)
	d.out("P02B", "the plain file as Stream_LF", " "+plainLF, true)
	d.out("P03", "/NOFEED", "/NOFEED "+plainFile, true)
	d.out("P04", "/HEADER", "/HEADER "+plainFile, true)
	d.out("P05", "/SPACE", "/SPACE "+plainFile, true)
	d.out("P06", "/PAGES=(2,3)", "/PAGES=(2,3) "+plainFile, true)
	d.out("P07", "/PAGES=2", "/PAGES=2 "+plainFile, true)
	d.out("P08", `/PAGES=(3,"")`, `/PAGES=(3,"") `+plainFile, true)
	d.out("P09", "/HEADER/NOFEED", "/HEADER/NOFEED "+plainFile, true)
	d.out("P10", "/HEADER/SPACE/PAGES=(2,2)", "/HEADER/SPACE/PAGES=(2,2) "+plainFile, true)
	d.out("P11", "/COPIES=2", "/COPIES=2 "+shortFile, true)
	d.out("P12", "/JOB_COUNT=2", "/JOB_COUNT=2 "+shortFile, true)
	d.out("P13", "two files, per-file /COPIES", " "+shortFile+"/COPIES=2,"+short2File, true)
	d.out("P14", "the form-feed file", " "+ffFile, true)
	d.out("P14A", "the form-feed file as variable length, carriage return", " "+ffVar, true)
	d.out("P15", "the form-feed file /PASSALL", "/PASSALL "+ffFile, true)
	d.out("P16", "the form-feed file /NOFEED", "/NOFEED "+ffFile, true)
	d.out("P17", "the FORTRAN file", " "+ftnFile, true)
	d.out("P18", "the VFC file", " "+vfcFile, true)
	d.out("P19", "the wide file", " "+wideFile, true)
	d.out("P20", "the wide file /PASSALL", "/PASSALL "+wideFile, true)
	d.out("P21", "the plain file /HEADER, its own name", "/HEADER "+plainFile, false)
	d.out("P22", "the VFC file /HEADER", "/HEADER "+vfcFile, true)
	d.endSection()
}

// flags: flag, burst, and trailer pages, by the job and by the queue.
func flags(d *dcl) {
	d.section("FLAGS")
	d.startPrinting()
	d.out("P30", "/FLAG", "/FLAG "+shortFile, true)
	d.out("P31", "/BURST", "/BURST "+shortFile, true)
	d.out("P32", "/TRAILER", "/TRAILER "+shortFile, true)
	d.out("P33", "/FLAG/NOTE", `/FLAG/NOTE="P33's note, on the flag page" `+shortFile, true)
	d.out("P34", "/FLAG with its own name", "/FLAG "+shortFile, false)
	d.out("P35", "/FLAG/TRAILER, two files", "/FLAG/TRAILER "+shortFile+","+short2File, true)
	d.out("P36", "/FLAG=ONE/TRAILER=ONE, two files", "/FLAG=ONE/TRAILER=ONE "+shortFile+","+short2File, true)
	d.out("P37", "/BURST=ONE, two files", "/BURST=ONE "+shortFile+","+short2File, true)
	d.out("P38", "/FLAG on the first file only", " "+shortFile+"/FLAG,"+short2File, true)
	d.out("P39", "/FLAG/BURST/TRAILER/HEADER, a 40-character name",
		"/FLAG/BURST/TRAILER/HEADER/NAME=PRT161_A_JOB_NAME_OF_THIRTY_NINE_CHAR "+shortFile, false)
	d.out("P40", "/FLAG/USER=TESTER", "/FLAG/USER=TESTER "+shortFile, true)
	d.mark("P41Q", "the queue /SEPARATE=FLAG")
	d.requeue(queue, "/SEPARATE=FLAG")
	d.out("P41", "a job on it", " "+shortFile, true)
	d.mark("P42Q", "the queue /SEPARATE=TRAILER")
	d.requeue(queue, "/SEPARATE=(NOFLAG,TRAILER)")
	d.out("P42", "a job on it", " "+shortFile, true)
	d.mark("P43Q", "the queue /SEPARATE=BURST")
	d.requeue(queue, "/SEPARATE=(NOTRAILER,BURST)")
	d.out("P43", "a job on it", " "+shortFile, true)
	d.mark("P44Q", "the queue /SEPARATE=(FLAG,TRAILER)")
	d.requeue(queue, "/SEPARATE=(NOBURST,FLAG,TRAILER)")
	d.out("P44", "a two-file job /FLAG/TRAILER on it", "/FLAG/TRAILER "+shortFile+","+short2File, true)
	d.out("P45", "/NOTE on it", `/NOTE="P45's note" `+shortFile, true)
	d.mark("P46Q", "the queue /DEFAULT=(FLAG,TRAILER)")
	d.requeue(queue, "/NOSEPARATE/DEFAULT=(FLAG,TRAILER)")
	d.out("P46", "a job on it", " "+shortFile, true)
	d.out("P47", "a job on it, /NOFLAG/NOTRAILER", "/NOFLAG/NOTRAILER "+shortFile, true)
	d.mark("P48Q", "the queue /DEFAULT=(BURST=ONE,FLAG=ONE)")
	d.requeue(queue, "/DEFAULT=(NOTRAILER,BURST=ONE,FLAG=ONE)")
	d.out("P48", "a two-file job on it", " "+shortFile+","+short2File, true)
	d.mark("P49Q", "the queue /DEFAULT=NOFEED")
	d.requeue(queue, "/DEFAULT=(NOBURST,NOFLAG,NOFEED)")
	d.out("P49", "the plain file on it", " "+plainFile, true)
	d.out("P50", "the plain file /FEED on it", "/FEED "+plainFile, true)
	d.mark("P51Q", "the queue back to the defaults")
	d.requeue(queue, "/NOSEPARATE/DEFAULT=(FEED,NOBURST,NOFLAG,NOTRAILER)")
	d.endSection()
}

// options: forms on the queue, and the job's other options.
func options(d *dcl) {
	d.section("OPTIONS")
	d.startPrinting()
	d.mark("P60Q", "the queue with PRT161_F mounted and its default")
	d.requeue(queue, "/FORM_MOUNTED=PRT161_F/DEFAULT=FORM=PRT161_F")
	d.out("P60", "the plain file on PRT161_F", " "+plainFile, true)
	d.out("P61", "the wide file on PRT161_F (WRAP)", " "+wideFile, true)
	d.out("P62", "/HEADER/PAGES=(1,3) on PRT161_F", "/HEADER/PAGES=(1,3) "+plainFile, true)
	d.out("P63", "/FLAG/TRAILER on PRT161_F", "/FLAG/TRAILER "+shortFile, true)
	d.out("P64", "the FORTRAN file on PRT161_F", " "+ftnFile, true)
	d.mark("P65", "a job for form DEFAULT on PRT161_F: it waits")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P65/FORM=DEFAULT "+shortFile)
	d.show("WAIT 0:0:5", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN WRITE SYS$OUTPUT "  PENDING_JOB_REASON ", F$GETQUI("DISPLAY_ENTRY","PENDING_JOB_REASON",E)`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.mark("P66Q", "the queue with PRT161_T mounted and its default")
	d.requeue(queue, "/FORM_MOUNTED=PRT161_T/DEFAULT=FORM=PRT161_T")
	d.out("P66", "the wide file on PRT161_T (TRUNCATE)", " "+wideFile, true)
	d.out("P67", "the plain file on PRT161_T", "/PAGES=(1,2) "+plainFile, true)
	d.mark("P68Q", "the queue with PRT161_N (no attributes but a length of 30)")
	d.requeue(queue, "/FORM_MOUNTED=PRT161_N/DEFAULT=FORM=PRT161_N")
	d.out("P68", "the plain file on PRT161_N", "/PAGES=(1,2) "+plainFile, true)
	d.mark("P69Q", "the queue back to DEFAULT")
	d.requeue(queue, "/FORM_MOUNTED=DEFAULT/DEFAULT=FORM=DEFAULT")
	d.out("P70", "/LOWERCASE", "/LOWERCASE "+shortFile, true)
	d.out("P71", "/SETUP of a module there isn't", "/SETUP=PRT161MOD "+shortFile, true)
	d.out("P72", "/PARAMETERS", "/PARAMETERS=(ALPHA,BETA) "+shortFile, true)
	d.out("P73", "/NOTIFY", "/NOTIFY "+shortFile, true)
	d.line("WAIT 0:0:3")
	d.mark("P74", "/DELETE of a copy")
	d.show("COPY " + shortFile + " " + scratch + "PRT161D.TXT")
	d.out("P74", "/DELETE", "/DELETE "+scratch+"PRT161D.TXT", true)
	d.line(`WRITE SYS$OUTPUT "  after: ", F$SEARCH("` + scratch + `PRT161D.TXT")`)
	d.mark("P75", "a file deleted before its job prints")
	d.show("COPY " + shortFile + " " + scratch + "PRT161G.TXT")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P75/HOLD "+scratch+"PRT161G.TXT")
	d.show("DELETE "+scratch+"PRT161G.TXT;*", "CALL MARK P75")
	d.line(`IF E .NES. "" THEN SET ENTRY 'E'/RELEASE`)
	d.show("CALL WAITQ " + queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.mark("P76", "a file renamed before its job prints")
	d.show("COPY " + shortFile + " " + scratch + "PRT161R.TXT")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P76/HOLD "+scratch+"PRT161R.TXT")
	d.show("RENAME "+scratch+"PRT161R.TXT "+scratch+"PRT161R2.TXT", "CALL MARK P76")
	d.line(`IF E .NES. "" THEN SET ENTRY 'E'/RELEASE`)
	d.show("CALL WAITQ " + queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.mark("P77", "a newer version made before its job prints")
	d.show("COPY " + shortFile + " " + scratch + "PRT161V2.TXT")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P77/HOLD "+scratch+"PRT161V2.TXT")
	d.show("COPY "+short2File+" "+scratch+"PRT161V2.TXT", "CALL MARK P77")
	d.line(`IF E .NES. "" THEN SET ENTRY 'E'/RELEASE`)
	d.show("CALL WAITQ " + queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.endSection()
}

// control: a job ended, requeued, or paused while it prints; /OPERATOR;
// SYNCHRONIZE.
func control(d *dcl) {
	d.section("CONTROL")
	d.startPrinting()
	d.stopCases([7]string{"P80", "P81", "P82", "P83", "P84", "P85", "P90"})

	d.mark("P86", "/OPERATOR: the queue's state when the job starts")
	d.line("CALL MARK P86")
	d.queued("E", "PRINT/QUEUE="+queue+`/NAME=P86/OPERATOR="P86 operator request" `+shortFile)
	d.show("WAIT 0:0:5", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.show("START/QUEUE "+queue, "SHOW SYMBOL $STATUS", "CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	d.mark("P87", "SYNCHRONIZE of a print job")
	d.line("CALL MARK P87")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P87 "+plainFile)
	d.line(`IF E .NES. "" THEN SYNCHRONIZE/ENTRY='E'`)
	d.line("SHOW SYMBOL $STATUS")
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	d.mark("P88", "/AFTER on the started queue")
	d.line("CALL MARK P88")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P88/AFTER=\"+0:0:10\" "+shortFile)
	d.show("SHOW QUEUE/FULL/ALL "+queue, "WAIT 0:0:15", "CALL WAITQ "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	d.mark("P89", "two jobs by priority, the queue stopped while they're queued")
	d.show("STOP/QUEUE/NEXT "+queue, "CALL WAITSTOP "+queue, "CALL MARK P89")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=P89LOW/PRIORITY=10 "+shortFile)
	d.queued("E2", "PRINT/QUEUE="+queue+"/NAME=P89HIGH/PRIORITY=90 "+short2File)
	d.show("SHOW QUEUE/FULL/ALL "+queue, "START/QUEUE "+queue, "CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.line(`IF E2 .NES. "" THEN DELETE/ENTRY='E2'`)

	d.endSection()
}

// stopCases are a big job (bigFile, 255 copies: about 16 MB, more than a
// minute on simh's printer) acted on while it prints: STOP/QUEUE/ABORT,
// STOP/QUEUE/REQUEUE/HOLD, DELETE/ENTRY, a pause and resume, /NEXT,
// /RESET, and SET ENTRY, with the ids given. The queue must be started.
// Each looks for the job's start every 0.2 seconds and acts 2 seconds
// after; the first run's three-copy jobs had printed before the first
// look. Every job is deleted after, so no case prints it all.
func (d *dcl) stopCases(ids [7]string) {
	big := func(id, title string, commands ...string) {
		d.mark(id, title)
		d.line("CALL MARK %s", id)
		d.queued("E", "PRINT/QUEUE="+queue+"/NAME="+id+"/COPIES=255 "+bigFile)
		d.line(`IF E .NES. "" THEN CALL WAITEXEC 'E'`)
		d.line("WAIT 0:0:2")
		d.show(commands...)
		d.line("SHOW SYMBOL $STATUS")
		d.show("SHOW QUEUE/FULL/ALL " + queue)
		d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	}

	big(ids[0], "STOP/QUEUE/ABORT while it prints", "STOP/QUEUE/ABORT "+queue, "WAIT 0:0:3")
	d.show("CALL WAITQ " + queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	big(ids[1], "STOP/QUEUE/REQUEUE/HOLD while it prints", "STOP/QUEUE/REQUEUE/HOLD "+queue, "WAIT 0:0:3")
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("CALL WAITQ "+queue, "SHOW QUEUE/FULL "+queue)

	big(ids[2], "DELETE/ENTRY while it prints", `IF E .NES. "" THEN DELETE/ENTRY='E'`, "WAIT 0:0:3")
	d.show("CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	big(ids[3], "STOP/QUEUE (pause) while it prints, then START/QUEUE (resume)",
		"STOP/QUEUE "+queue, "WAIT 0:0:3", "SHOW QUEUE/FULL/ALL "+queue,
		"START/QUEUE "+queue, "WAIT 0:0:2")
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	big(ids[4], "STOP/QUEUE/NEXT while it prints", "STOP/QUEUE/NEXT "+queue, "WAIT 0:0:3", "SHOW QUEUE/FULL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("CALL WAITSTOP "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("START/QUEUE " + queue)

	big(ids[5], "STOP/QUEUE/RESET while it prints", "STOP/QUEUE/RESET "+queue, "WAIT 0:0:3")
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("SHOW QUEUE/FULL/ALL "+queue, "START/QUEUE "+queue)

	big(ids[6], "SET ENTRY of a job while it prints", `IF E .NES. "" THEN SET ENTRY 'E'/COPIES=2`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
}

// logCases: a batch job's log printed. Without a SYS$PRINT of the VAX's
// own, the queue on LPA0: is stopped and SYS$PRINT made on it for these.
func logCases(d *dcl) {
	d.section("LOGS")
	d.show(
		"CALL CLEARQ "+queue,
		"STOP/QUEUE/NEXT "+queue,
		"CALL WAITSTOP "+queue,
		"START/QUEUE "+batchQ,
	)
	d.raw(`$ IF HADPRINT THEN GOTO LOGS_HAVE
$ INITIALIZE/QUEUE/ON=LPA0:/RETAIN=ALL/START SYS$PRINT
$ DEFINE/SYSTEM PRT161$MADE_SYSPRINT TRUE
$ LOGS_HAVE:
$ SHOW QUEUE/FULL SYS$PRINT
$ ! LOGQ is the SYS$PRINT the probe made, or a queue that doesn't exist:
$ ! the probe never waits on, shows the jobs of, or empties the VAX's own.
$ LOGQ = "SYS$PRINT"
$ IF HADPRINT THEN LOGQ = "PRT161_NONE"
`)

	job := func(id, title, quals string, onlyNew bool) {
		d.mark(id, title)

		if onlyNew {
			d.line(`IF HADPRINT THEN WRITE SYS$OUTPUT "  passed over: SYS$PRINT is the VAX's own"`)
			d.line("IF HADPRINT THEN GOTO %s_END", id)
		}

		d.queued("B", fmt.Sprintf("SUBMIT/QUEUE=%s/NAME=%s%s %sPRT161J", batchQ, id, quals, top))
		d.line(`IF B .NES. "" THEN SHOW ENTRY/FULL 'B'`)
		d.line(`IF B .NES. "" THEN SYNCHRONIZE/ENTRY='B'`)
		d.show("WAIT 0:0:3", "CALL WAITQ 'LOGQ'", "SHOW QUEUE/FULL/ALL 'LOGQ'", "SHOW QUEUE/FULL/ALL "+queue,
			"DIRECTORY/SIZE/DATE "+logs+id+".LOG;*", "DIRECTORY/SIZE/DATE SYS$LOGIN:"+id+".LOG;*",
			"CALL CLEARQ 'LOGQ'")
		d.line("%s_END:", id)
	}

	lf := "/LOG_FILE=" + logs
	job("L01", "the default: printed on SYS$PRINT", lf, true)
	job("L02", "/KEEP", lf+"/KEEP", true)
	job("L03", "/NOPRINTER", lf+"/NOPRINTER", false)
	job("L04", "/NOPRINTER/NOKEEP", lf+"/NOPRINTER/NOKEEP", false)
	job("L05", "/PRINTER=PRT161_A (stopped: the log's job waits there)", lf+"/PRINTER="+queue, false)
	d.c("L05A", "DELETE/ENTRY of the log's job: is the log deleted?", "CALL CLEARQ "+queue,
		"DIRECTORY/SIZE/DATE "+logs+"L05.LOG;*")
	job("L06", "/PRINTER=PRT161_A/KEEP", lf+"/PRINTER="+queue+"/KEEP", false)
	d.line("CALL CLEARQ " + queue)
	job("L07", "the default log file, printed", "", true)
	job("L08", "/NOLOG_FILE", "/NOLOG_FILE", true)
	job("L09", "a job that fails: its log printed", lf+"/PARAMETERS=FAIL", true)
	job("L10", "/PRINTER=NOSUCH161", lf+"/PRINTER=NOSUCH161", false)
	job("L11", "/PRINTER of a batch queue", lf+"/PRINTER="+batchQ, false)
	job("L12", "/NOTIFY, printed", lf+"/NOTIFY", true)
	d.mark("L13", "a held job's display, /PRINTER=PRT161_A/KEEP")
	d.queued("B", fmt.Sprintf("SUBMIT/QUEUE=%s/NAME=L13/HOLD/KEEP/PRINTER=%s%s %sPRT161J", batchQ, queue, lf, top))
	d.line(`IF B .NES. "" THEN SHOW ENTRY/FULL 'B'`)
	d.line(`IF B .NES. "" THEN WRITE SYS$OUTPUT "  LOG_QUEUE ", F$GETQUI("DISPLAY_ENTRY","LOG_QUEUE",B)`)
	d.line(`IF B .NES. "" THEN DELETE/ENTRY='B'`)
	d.raw(`$ IF .NOT. HADPRINT THEN STOP/QUEUE/NEXT SYS$PRINT
$ IF .NOT. HADPRINT THEN CALL WAITSTOP SYS$PRINT
$ IF .NOT. HADPRINT THEN CALL CLEARQ SYS$PRINT
$ IF .NOT. HADPRINT THEN DELETE/QUEUE SYS$PRINT
$ IF .NOT. HADPRINT THEN DEASSIGN/SYSTEM PRT161$MADE_SYSPRINT
$ STOP/QUEUE/NEXT ` + batchQ + `
$ START/QUEUE ` + queue + `
`)
	d.endSection()
}

// generic: generic printer queues.
func generic(d *dcl) {
	d.section("GENERIC")
	d.show("CALL CLEARQ "+queue, "SET QUEUE/RETAIN=ALL "+queue, "START/QUEUE "+queue)
	d.c("G01", "INITIALIZE/QUEUE/GENERIC=(PRT161_A)", "INITIALIZE/QUEUE/GENERIC=("+queue+")/START PRT161_G",
		"SHOW QUEUE/FULL PRT161_G")
	d.mark("G02", "its items")

	for _, item := range []string{"QUEUE_FLAGS", "GENERIC_TARGET", "DEVICE_NAME", "QUEUE_GENERIC", "QUEUE_PRINTER",
		"DEFAULT_FORM_NAME", "JOB_LIMIT"} {
		d.line(`WRITE SYS$OUTPUT "  %s ", F$GETQUI("DISPLAY_QUEUE","%s","PRT161_G")`, item, item)
	}

	d.mark("G03", "PRINT to the generic queue, PRT161_A started")
	d.line("CALL MARK G03")
	d.queued("E", "PRINT/QUEUE=PRT161_G/NAME=G03 "+shortFile)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.show("CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL PRT161_G", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.mark("G04", "PRINT to it with PRT161_A stopped: the job waits in the generic queue")
	d.show("STOP/QUEUE/NEXT "+queue, "CALL WAITSTOP "+queue)
	d.queued("E", "PRINT/QUEUE=PRT161_G/NAME=G04 "+shortFile)
	d.show("WAIT 0:0:3", "SHOW QUEUE/FULL/ALL PRT161_G", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.show("START/QUEUE "+queue, "WAIT 0:0:3", "CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL PRT161_G",
		"SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.mark("G05", "the generic queue stopped")
	d.show("STOP/QUEUE/NEXT PRT161_G", "CALL WAITSTOP PRT161_G")
	d.queued("E", "PRINT/QUEUE=PRT161_G/NAME=G05 "+shortFile)
	d.show("WAIT 0:0:3", "SHOW QUEUE/FULL/ALL PRT161_G", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("START/QUEUE PRT161_G")
	d.c("G06", "INITIALIZE/QUEUE/GENERIC with no list", "INITIALIZE/QUEUE/GENERIC/START PRT161_H",
		"SHOW QUEUE/FULL PRT161_H")
	d.mark("G07", "PRINT to it, and with PRT161_A /NOENABLE_GENERIC")
	d.queued("E", "PRINT/QUEUE=PRT161_H/NAME=G07 "+shortFile)
	d.show("WAIT 0:0:3", "CALL WAITQ "+queue, "SHOW QUEUE/FULL/ALL PRT161_H", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("SET QUEUE/NOENABLE_GENERIC "+queue, "SHOW QUEUE/FULL "+queue)
	d.queued("E", "PRINT/QUEUE=PRT161_H/NAME=G07B "+shortFile)
	d.show("WAIT 0:0:3", "SHOW QUEUE/FULL/ALL PRT161_H", "SHOW QUEUE/FULL/ALL "+queue)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("SET QUEUE/ENABLE_GENERIC " + queue)
	d.c("G08", "/GENERIC with /DEFAULT", "INITIALIZE/QUEUE/GENERIC=("+queue+")/DEFAULT=FLAG PRT161_I")
	d.c("G09", "/GENERIC naming a batch queue", "INITIALIZE/QUEUE/GENERIC=("+batchQ+") PRT161_I")
	d.c("G10", "/GENERIC naming a missing queue", "INITIALIZE/QUEUE/GENERIC=(NOSUCH161) PRT161_I")
	d.c("G11", "/GENERIC and /ON", "INITIALIZE/QUEUE/GENERIC=("+queue+")/ON=LPA0: PRT161_I")
	d.c("G12", "SHOW QUEUE/GENERIC", "SHOW QUEUE/GENERIC PRT161*")
	d.c("G13", "DELETE/QUEUE of the target while the generic queue names it", "STOP/QUEUE/NEXT "+queue,
		"CALL WAITSTOP "+queue, "INITIALIZE/QUEUE/ON=LPA0: PRT161_B",
		"INITIALIZE/QUEUE/GENERIC=(PRT161_B) PRT161_J", "DELETE/QUEUE PRT161_B", "SHOW SYMBOL $STATUS",
		"SHOW QUEUE/FULL PRT161_J", "START/QUEUE "+queue)
	d.show("CALL DROPQ PRT161_J", "CALL DROPQ PRT161_B", "CALL DROPQ PRT161_I", "CALL DROPQ PRT161_H",
		"CALL DROPQ PRT161_G")
	d.endSection()
}

// services: prt161q.mar.
func services(d *dcl) {
	d.section("SERVICES")
	d.show(
		"CALL CLEARQ "+queue,
		"MACRO/OBJECT="+scratch+"PRT161Q.OBJ "+top+"PRT161Q.MAR",
		"LINK/EXECUTABLE="+scratch+"PRT161Q.EXE "+scratch+"PRT161Q.OBJ",
		"RUN "+scratch+"PRT161Q.EXE",
		"SHOW QUEUE/FULL/ALL PRT161_Q*",
	)
	d.endSection()
}

// more: the second run (the phase doc's second review, question 1):
// what the first run left open, or lost, asked again. It runs after
// SETUP, in a login of its own, and makes the queues and forms it needs.
func more(d *dcl) {
	d.section("MORE")
	d.mark("M00", "the queues and forms the cases need")
	d.show(defineF, defineT, defineS,
		"INITIALIZE/QUEUE/ON=LPA0: "+queue,
		"INITIALIZE/QUEUE/BATCH/JOB_LIMIT=1 "+batchQ,
		"SHOW QUEUE/FULL PRT161*")

	// FORTRAN carriage control, written to the device directly, before a
	// queue is started on it: each file after a line of its own.
	d.c("M01", "COPY the FORTRAN file to the printer",
		"OPEN/WRITE P LPA0:", `WRITE P "#### DIRECT M01"`, "CLOSE P", "COPY "+ftnFile+" LPA0:")
	d.c("M01B", "COPY the CONVERTed FORTRAN file to the printer",
		"OPEN/WRITE P LPA0:", `WRITE P "#### DIRECT M01B"`, "CLOSE P", "COPY "+ftn2File+" LPA0:")

	// What the first run lost or never ran.
	d.formItems("M02", "M03")
	d.c("M04", "DELETE/FORM", "DELETE/FORM PRT161_S")
	d.queueOptions("M05", "M06", "M07")
	d.show("DELETE/QUEUE PRT161_E")
	d.prt("M08", "/PARAMETERS (the first run's J25, in VMS's syntax)", "E",
		"/QUEUE="+queue+`/HOLD/PARAMETERS=(ALPHA,"b c","D=1") `+shortFile)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.prt("M09", "a two-file job, held, for its file items", "E", "/QUEUE="+queue+"/HOLD/NAME=M09 "+
		shortFile+"/COPIES=2/FLAG,"+plainFile+"/PAGES=(1,1)/HEADER/SPACE")
	d.entryItems("M09A", "E")
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.c("M10", "$SNDJBC and $GETQUI: the file items, ALTER_QUEUE's items one at a time",
		"MACRO/OBJECT="+scratch+"PRT161R.OBJ "+top+"PRT161R.MAR",
		"LINK/EXECUTABLE="+scratch+"PRT161R.EXE "+scratch+"PRT161R.OBJ",
		"RUN "+scratch+"PRT161R.EXE")
	d.show("SHOW QUEUE/FULL/ALL PRT161_Q*")

	// A direct write while a started queue holds the printer, by a
	// process without SHARE: SYSTEM with SHARE taken away, and TESTER in
	// a batch job.
	d.startPrinting()
	d.c("M11", "SYSTEM without SHARE: OPEN/WRITE and COPY to the printer a queue holds",
		"SET PROCESS/PRIVILEGE=NOSHARE",
		`WRITE SYS$OUTPUT "  SHARE ", F$PRIVILEGE("SHARE")`,
		"OPEN/WRITE P LPA0:",
		"SHOW SYMBOL $STATUS",
		`IF F$TRNLNM("P") .NES. "" THEN WRITE P "#### DIRECT M11"`,
		`IF F$TRNLNM("P") .NES. "" THEN CLOSE P`,
		"ALLOCATE LPA0:",
		"SHOW SYMBOL $STATUS",
		"DEALLOCATE LPA0:",
		"COPY "+shortFile+" LPA0:",
		"SHOW SYMBOL $STATUS",
		"SET PROCESS/PRIVILEGE=SHARE")
	d.mark("M12", "TESTER, in a batch job, writing to the printer a queue holds")
	d.show("COPY "+top+"PRT161W.COM "+scratch+"PRT161W.COM",
		"SET FILE/PROTECTION=(S:RWED,O:RWED,G:RE,W:RE) "+scratch+"PRT161W.COM",
		"START/QUEUE "+batchQ)
	d.queued("B", fmt.Sprintf("SUBMIT/QUEUE=%s/USER=TESTER/NAME=M12/NOPRINTER/LOG_FILE=%sM12.LOG %sPRT161W",
		batchQ, logs, scratch))
	d.line(`IF B .NES. "" THEN SYNCHRONIZE/ENTRY='B'`)
	d.show("WAIT 0:0:2", "TYPE "+logs+"M12.LOG", "STOP/QUEUE/NEXT "+batchQ, "SHOW DEVICE/FULL LPA0:")

	// FORTRAN carriage control through the symbiont, on the uppercase
	// printer.
	d.out("M13", "the FORTRAN file", " "+ftnFile, true)
	d.out("M14", "the CONVERTed FORTRAN file", " "+ftn2File, true)
	d.out("M15", "the FORTRAN file /HEADER", "/HEADER "+ftnFile, true)

	// A job ended while it prints.
	d.stopCases([7]string{"M20", "M21", "M22", "M23", "M24", "M25", "M26"})

	// The printer lower case: what the symbiont's own text is before
	// an uppercase driver folds it. PRT161$LOWER tells PRT161Z to put it
	// back if the run stops here.
	d.mark("M30Q", "the printer made lower case")
	d.show("CALL CLEARQ "+queue, "STOP/QUEUE/NEXT "+queue, "CALL WAITSTOP "+queue,
		"DEFINE/SYSTEM PRT161$LOWER TRUE",
		"SET PRINTER/LOWERCASE LPA0:",
		"SHOW SYMBOL $STATUS",
		"SHOW PRINTER LPA0:",
		`WRITE SYS$OUTPUT "  DEVDEPEND ", F$GETDVI("LPA0:","DEVDEPEND")`,
		"SET QUEUE/RETAIN=ALL "+queue,
		"START/QUEUE "+queue,
		"SHOW QUEUE/FULL "+queue)
	d.line(`WRITE SYS$OUTPUT "  QUEUE_LOWERCASE ", F$GETQUI("DISPLAY_QUEUE","QUEUE_LOWERCASE","%s")`, queue)
	d.out("M30", "/FLAG/BURST/TRAILER", "/FLAG/BURST/TRAILER "+shortFile, true)
	d.out("M31", "/FLAG/NOTE", `/FLAG/NOTE="M31's note, in Mixed Case" `+shortFile, true)
	d.out("M32", "/HEADER/PAGES=(1,1)", "/HEADER/PAGES=(1,1) "+plainFile, true)
	d.out("M33", "the form-feed file", " "+ffFile, true)
	d.out("M34", "the FORTRAN file", " "+ftnFile, true)
	d.outWait("M35", "/LOWERCASE", "/LOWERCASE "+shortFile, true, 15)
	d.out("M36", "/FLAG/USER=TESTER, a file TESTER can't read", "/FLAG/USER=TESTER "+shortFile, true)
	d.out("M37", "/SETUP of a module there isn't", "/SETUP=PRT161MOD "+shortFile, true)
	d.mark("M38Q", "the queue /SEPARATE=(FLAG,BURST,TRAILER)")
	d.requeue(queue, "/SEPARATE=(FLAG,BURST,TRAILER)")
	d.out("M38", "a job on it", " "+shortFile, true)
	d.mark("M39", "the printer put back")
	d.show("CALL CLEARQ "+queue, "STOP/QUEUE/NEXT "+queue, "CALL WAITSTOP "+queue,
		"SET QUEUE/NOSEPARATE "+queue,
		"SET PRINTER/UPPERCASE LPA0:",
		"SHOW SYMBOL $STATUS",
		"DEASSIGN/SYSTEM PRT161$LOWER",
		"SHOW PRINTER LPA0:",
		`WRITE SYS$OUTPUT "  DEVDEPEND ", F$GETDVI("LPA0:","DEVDEPEND")`)
	d.endSection()
}

// defs: the third run. The definition macros' objects; each SET PRINTER
// characteristic's bit in DEVDEPEND (or DEVDEPEND2); the condition a job
// whose file is gone ends with, as $GETQUI's CONDITION_VECTOR has it; and
// when a printed /DELETE file is deleted, while its job stays retained or
// when it leaves the queue.
func defs(d *dcl) {
	d.section("DEFS")

	for _, m := range defMacros {
		name := "DEF_" + strings.ToUpper(m.key)
		d.c("C01"+strings.ToUpper(m.key), m.macro+" with GLOBAL",
			"MACRO/OBJECT="+top+name+".OBJ "+top+name+".MAR")
	}

	// The printer's characteristics, no queue on it yet. PRT161$BITS
	// tells PRT161Z to put them back if the run stops here.
	d.mark("C02", "LPA0: as found")
	d.show("DEFINE/SYSTEM PRT161$BITS TRUE", "SHOW PRINTER LPA0:")
	d.devdepend()

	for i, t := range printerToggles {
		d.c(fmt.Sprintf("C02%c", 'A'+i), "SET PRINTER/"+t.set, "SET PRINTER/"+t.set+" LPA0:")
		d.show("SHOW PRINTER LPA0:")
		d.devdepend()
		d.show("SET PRINTER/" + t.back + " LPA0:")
		d.devdepend()
	}

	d.mark("C02Z", "LPA0: put back")
	d.show("DEASSIGN/SYSTEM PRT161$BITS", "SHOW PRINTER LPA0:")
	d.devdepend()

	d.mark("C03Q", "the queue the cases print on")
	d.show("INITIALIZE/QUEUE/ON=LPA0: " + queue)
	d.startPrinting()

	// A job whose file is gone ends with PSM's OPENIN; what $GETQUI's
	// CONDITION_VECTOR has for it (the first run's P75 showed only SHOW
	// ENTRY's text).
	d.mark("C03", "a file deleted before its job prints: the job's condition")
	d.show("COPY " + shortFile + " " + scratch + "PRT161G.TXT")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=C03/HOLD "+scratch+"PRT161G.TXT")
	d.show("DELETE "+scratch+"PRT161G.TXT;*", "CALL MARK C03")
	d.line(`IF E .NES. "" THEN SET ENTRY 'E'/RELEASE`)
	d.show("CALL WAITQ " + queue)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN CV = F$GETQUI("DISPLAY_ENTRY","CONDITION_VECTOR",E)`)
	d.line(`IF E .NES. "" THEN SHOW SYMBOL CV`)
	d.line(`IF E .NES. "" THEN IF F$TYPE(CV) .EQS. "INTEGER" THEN WRITE SYS$OUTPUT "  ", F$MESSAGE(CV)`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)

	// A /DELETE file printed, its job retained (the queue keeps every
	// job): is the file there until DELETE/ENTRY? (The first run's L01
	// and P74, A.4: unconfirmed.)
	d.mark("C04", "/DELETE of a copy: the file while its job is retained, and after")
	d.show("COPY " + shortFile + " " + scratch + "PRT161D.TXT")
	d.line("CALL MARK C04")
	d.queued("E", "PRINT/QUEUE="+queue+"/NAME=C04/DELETE "+scratch+"PRT161D.TXT")
	d.show("CALL WAITQ " + queue)
	d.line(`WRITE SYS$OUTPUT "  retained: ", F$SEARCH("` + scratch + `PRT161D.TXT")`)
	d.line(`IF E .NES. "" THEN SHOW ENTRY/FULL 'E'`)
	d.line(`IF E .NES. "" THEN DELETE/ENTRY='E'`)
	d.show("WAIT 0:0:2")
	d.line(`WRITE SYS$OUTPUT "  deleted: ", F$SEARCH("` + scratch + `PRT161D.TXT")`)
	d.show("DIRECTORY " + scratch + "PRT161D.TXT")
	d.endSection()
}

// devdepend shows LPA0:'s device-dependent characteristics.
func (d *dcl) devdepend() {
	d.line(`WRITE SYS$OUTPUT "  DEVDEPEND ", F$GETDVI("LPA0:","DEVDEPEND"), " DEVDEPEND2 ", F$GETDVI("LPA0:","DEVDEPEND2")`)
}

// defProc is a definition macro's probe: every name it defines made
// global.
func defProc(key, macro string) string {
	return fmt.Sprintf(`	.TITLE	DEF_%s	%s's values, in the object's global symbols
; Written by testdata/prt161/gen.go.
	%s	GLOBAL
	.END
`, strings.ToUpper(key), macro, macro)
}

// end: everything the run made, gone; the printer put back.
func end(d *dcl) {
	d.section("END")
	d.show(
		"SHOW QUEUE/FULL/ALL PRT161*",
		"@"+top+"PRT161Z",
		"SHOW QUEUE/FULL/ALL PRT161*",
		"SHOW QUEUE/FORM PRT161*",
		"SHOW PRINTER LPA0:",
		"SHOW DEVICE/FULL LPA0:",
	)
	d.endSection()
}

func subroutines() string {
	return `$ !
$ ! MARK id: a one-line job naming the case, printed before it, so the
$ ! printer's output can be divided by case.
$ MARK: SUBROUTINE
$ V = F$VERIFY(0)
$ OPEN/WRITE MF ` + scratch + `MARK.TXT
$ WRITE MF "#### CASE ", P1
$ CLOSE MF
$ PRINT/QUEUE=` + queue + `/NAME=MARK_'P1'/NOFLAG/NOBURST/NOTRAILER/NOFEED/NOIDENTIFY ` + scratch + `MARK.TXT
$ ME = ""
$ IF F$TYPE($ENTRY) .NES. "" THEN ME = $ENTRY
$ CALL WAITQ ` + queue + `
$ IF ME .NES. "" THEN DELETE/ENTRY='ME'
$ PURGE/NOLOG ` + scratch + `MARK.TXT
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! WAITQ queue [tries]: wait until the queue has no job pending or
$ ! executing, looking 90 times (or tries times), 2 seconds apart.
$ WAITQ: SUBROUTINE
$ V = F$VERIFY(0)
$ N = 0
$ TRIES = 90
$ IF P2 .NES. "" THEN TRIES = F$INTEGER(P2)
$ WQ_LOOP:
$ X = F$GETQUI("CANCEL_OPERATION")
$ PEND = F$GETQUI("DISPLAY_QUEUE","PENDING_JOB_COUNT",P1)
$ EXEC = F$GETQUI("DISPLAY_QUEUE","EXECUTING_JOB_COUNT",P1)
$ IF PEND .EQ. 0 .AND. EXEC .EQ. 0 THEN GOTO WQ_DONE
$ N = N + 1
$ IF N .GE. TRIES THEN GOTO WQ_LATE
$ WAIT 0:0:2
$ GOTO WQ_LOOP
$ WQ_LATE:
$ WRITE SYS$OUTPUT "  QUEUE ", P1, " IS STILL BUSY"
$ SHOW QUEUE/FULL/ALL 'P1'
$ WQ_DONE:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! WAITEXEC entry: wait until the job is executing, looking 150 times,
$ ! 0.2 seconds apart.
$ WAITEXEC: SUBROUTINE
$ V = F$VERIFY(0)
$ N = 0
$ WE_LOOP:
$ X = F$GETQUI("CANCEL_OPERATION")
$ IF F$GETQUI("DISPLAY_ENTRY","JOB_EXECUTING",P1) THEN GOTO WE_DONE
$ N = N + 1
$ IF N .GE. 150 THEN GOTO WE_LATE
$ WAIT 0:0:0.20
$ GOTO WE_LOOP
$ WE_LATE:
$ WRITE SYS$OUTPUT "  ENTRY ", P1, " NEVER STARTED"
$ WE_DONE:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! WAITSTOP queue: wait until the queue is stopped, 60 times a second
$ ! apart.
$ WAITSTOP: SUBROUTINE
$ V = F$VERIFY(0)
$ N = 0
$ WS_LOOP:
$ X = F$GETQUI("CANCEL_OPERATION")
$ IF F$GETQUI("DISPLAY_QUEUE","QUEUE_STOPPED",P1) THEN GOTO WS_DONE
$ N = N + 1
$ IF N .GE. 60 THEN GOTO WS_LATE
$ WAIT 0:0:1
$ GOTO WS_LOOP
$ WS_LATE:
$ WRITE SYS$OUTPUT "  QUEUE ", P1, " NEVER STOPPED"
$ WS_DONE:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! CLEARQ queue: every job in the queue deleted.
$ CLEARQ: SUBROUTINE
$ V = F$VERIFY(0)
$ LIST = ""
$ X = F$GETQUI("CANCEL_OPERATION")
$ Q = F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME",P1,"WILDCARD")
$ IF Q .EQS. "" THEN GOTO CQ_END
$ CQ_LOOP:
$ E = F$GETQUI("DISPLAY_JOB","ENTRY_NUMBER",,"ALL_JOBS")
$ IF E .EQS. "" THEN GOTO CQ_DEL
$ LIST = LIST + "," + F$STRING(E)
$ GOTO CQ_LOOP
$ CQ_DEL:
$ X = F$GETQUI("CANCEL_OPERATION")
$ I = 1
$ CQ_EACH:
$ E = F$ELEMENT(I,",",LIST)
$ IF E .EQS. "," .OR. E .EQS. "" THEN GOTO CQ_END
$ DELETE/ENTRY='E'
$ I = I + 1
$ GOTO CQ_EACH
$ CQ_END:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! DROPQ queue: the queue stopped, emptied, and deleted, if it exists.
$ DROPQ: SUBROUTINE
$ V = F$VERIFY(0)
$ X = F$GETQUI("CANCEL_OPERATION")
$ IF F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME",P1) .EQS. "" THEN GOTO DQ_END
$ STOP/QUEUE/RESET 'P1'
$ CALL CLEARQ 'P1'
$ DELETE/QUEUE 'P1'
$ DQ_END:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
$ !
$ ! PUTBACK: the printer's page length and width as the setup found them.
$ PUTBACK: SUBROUTINE
$ V = F$VERIFY(0)
$ PW = F$TRNLNM("PRT161$PRINTER","LNM$SYSTEM")
$ IF PW .EQS. "" THEN GOTO PB_END
$ PAGE = F$ELEMENT(0," ",PW)
$ WIDTH = F$ELEMENT(1," ",PW)
$ SET PRINTER/PAGE='PAGE'/WIDTH='WIDTH' LPA0:
$ PB_END:
$ V = F$VERIFY(V)
$ ENDSUBROUTINE
`
}

// ---------------------------------------------------------------------
// The other procedures.

// dropProc removes everything the probe makes; the setup runs it first,
// and the END section last. It may run more than once.
func dropProc() string {
	var b strings.Builder

	b.WriteString(`$ ! PRT161Z.COM - removes what Phase 161's probe made: its queues, forms,
$ ! and characteristic, SYS$PRINT if the probe made it, and LPA0:'s
$ ! spooling, case, and page settings as the setup found them. Written by
$ ! testdata/prt161/gen.go. It may run more than once.
$ V = F$VERIFY(0)
$ SET NOON
$ ON CONTROL_Y THEN GOTO Z_END
$ IF F$GETDVI("LPA0","EXISTS") THEN IF F$GETDVI("LPA0","SPL") THEN SET DEVICE/NOSPOOLED LPA0:
`)

	for _, q := range []string{"PRT161_G", "PRT161_H", "PRT161_I", "PRT161_J", "PRT161_Q3", "PRT161_Q2", "PRT161_Q",
		"PRT161_A", "PRT161_B", "PRT161_C", "PRT161_D", "PRT161_E", "PRT161_X"} {
		fmt.Fprintf(&b, "$ CALL DROPQ %s\n", q)
	}

	b.WriteString(`$ IF F$TRNLNM("PRT161$MADE_SYSPRINT","LNM$SYSTEM") .EQS. "" THEN GOTO Z_FORMS
$ CALL DROPQ SYS$PRINT
$ DEASSIGN/SYSTEM PRT161$MADE_SYSPRINT
$ Z_FORMS:
`)

	for _, f := range []string{"PRT161_F", "PRT161_T", "PRT161_N", "PRT161_S", "PRT161_X", "PRT161_Z", "PRT161_QF"} {
		fmt.Fprintf(&b, "$ IF F$GETQUI(\"DISPLAY_FORM\",\"FORM_NAME\",\"%s\") .NES. \"\" THEN DELETE/FORM %s\n", f, f)
	}

	b.WriteString(`$ X = F$GETQUI("CANCEL_OPERATION")
$ IF F$GETQUI("DISPLAY_CHARACTERISTIC","CHARACTERISTIC_NAME","PRT161_C") .NES. "" THEN -
	DELETE/CHARACTERISTIC PRT161_C
$ ! The third run's DEFS section changes the printer's characteristics.
$ IF F$TRNLNM("PRT161$BITS","LNM$SYSTEM") .EQS. "" THEN GOTO Z_LOWER
$ SET PRINTER/NOCR/NOFALLBACK/FF/NOPASSALL/NOPOLLED/NOPRINTALL/NOTAB/TRUNCATE/NOWRAP LPA0:
$ DEASSIGN/SYSTEM PRT161$BITS
$ Z_LOWER:
$ ! The second run's MORE section makes the printer lower case for a time.
$ IF F$TRNLNM("PRT161$LOWER","LNM$SYSTEM") .EQS. "" THEN GOTO Z_PAGE
$ SET PRINTER/UPPERCASE LPA0:
$ DEASSIGN/SYSTEM PRT161$LOWER
$ Z_PAGE:
$ PW = F$TRNLNM("PRT161$PRINTER","LNM$SYSTEM")
$ IF PW .EQS. "" THEN GOTO Z_END
$ PAGE = F$ELEMENT(0," ",PW)
$ WIDTH = F$ELEMENT(1," ",PW)
$ SET PRINTER/PAGE='PAGE'/WIDTH='WIDTH' LPA0:
$ DEASSIGN/SYSTEM PRT161$PRINTER
$ Z_END:
$ IF F$TRNLNM("PRT161$HADPRINT","LNM$SYSTEM") .NES. "" THEN DEASSIGN/SYSTEM PRT161$HADPRINT
$ WRITE SYS$OUTPUT "PRT161Z done"
$ V = F$VERIFY(V)
$ EXIT
$ !
$ DROPQ: SUBROUTINE
$ X = F$GETQUI("CANCEL_OPERATION")
$ IF F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME",P1) .EQS. "" THEN EXIT
$ STOP/QUEUE/RESET 'P1'
$ LIST = ""
$ X = F$GETQUI("CANCEL_OPERATION")
$ Q = F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME",P1,"WILDCARD")
$ DZ_LOOP:
$ E = F$GETQUI("DISPLAY_JOB","ENTRY_NUMBER",,"ALL_JOBS")
$ IF E .EQS. "" THEN GOTO DZ_DEL
$ LIST = LIST + "," + F$STRING(E)
$ GOTO DZ_LOOP
$ DZ_DEL:
$ X = F$GETQUI("CANCEL_OPERATION")
$ I = 1
$ DZ_EACH:
$ E = F$ELEMENT(I,",",LIST)
$ IF E .EQS. "," .OR. E .EQS. "" THEN GOTO DZ_GONE
$ DELETE/ENTRY='E'
$ I = I + 1
$ GOTO DZ_EACH
$ DZ_GONE:
$ DELETE/QUEUE 'P1'
$ WRITE SYS$OUTPUT "  deleted queue ", P1
$ ENDSUBROUTINE
`)

	return b.String()
}

// jobProc is the batch job whose log the LOGS cases print. With P1 FAIL
// it ends with an error.
func jobProc() string {
	return `$ ! PRT161J.COM - Phase 161's batch job, whose log is printed.
$ ! Written by testdata/prt161/gen.go.
$ WRITE SYS$OUTPUT "PRT161J ran as ", F$GETJPI("","USERNAME"), " in ", F$ENVIRONMENT("PROCEDURE")
$ WRITE SYS$OUTPUT "A line in Mixed Case, for the printer"
$ SHOW SYMBOL P1
$ IF P1 .EQS. "FAIL" THEN EXIT %X00018292
$ EXIT 1
`
}

// directProc is the batch job the MORE section runs as TESTER: a
// direct write to LPA0: by a user without SHARE, while a started queue
// holds the printer.
func directProc() string {
	return `$ ! PRT161W.COM - Phase 161's batch job: TESTER writes to LPA0: while a
$ ! queue holds it. Written by testdata/prt161/gen.go.
$ SET NOON
$ WRITE SYS$OUTPUT "PRT161W ran as ", F$GETJPI("","USERNAME"), " with ", F$GETJPI("","CURPRIV")
$ WRITE SYS$OUTPUT "  SHARE ", F$PRIVILEGE("SHARE")
$ SHOW DEVICE LPA0:
$ OPEN/WRITE P LPA0:
$ SHOW SYMBOL $STATUS
$ IF F$TRNLNM("P") .NES. "" THEN WRITE P "#### DIRECT M12"
$ IF F$TRNLNM("P") .NES. "" THEN CLOSE P
$ ALLOCATE LPA0:
$ SHOW SYMBOL $STATUS
$ DEALLOCATE LPA0:
$ COPY ` + scratch + `PRT161W.COM LPA0:
$ SHOW SYMBOL $STATUS
$ EXIT 1
`
}

// outputProc writes the lines that become PRT161V.LIS, DCL's own output
// file.
func outputProc() string {
	return `$ ! PRT161O.COM - its output, @PRT161O/OUTPUT=..., is the probe's VFC file.
$ ! Written by testdata/prt161/gen.go.
$ WRITE SYS$OUTPUT "PRT161 VFC line 1"
$ WRITE SYS$OUTPUT "PRT161 VFC line 2, Mixed Case"
$ WRITE SYS$OUTPUT ""
$ WRITE SYS$OUTPUT "PRT161 VFC line 4, after an empty line"
$ EXIT 1
`
}

// ---------------------------------------------------------------------
// prt161.script and prt161b.script, for testdata/tt143/ttprobe.py.

// sections are PRT161.COM's sections; runs says which scripts type each:
// a, the first run's (prt161.script), b, the second's (prt161b.script).
var sections = []struct{ id, name, title, runs string }{
	{"S", "SETUP", "the environment and the files", "abc"},
	{"D", "DEVICE", "the printer, written directly", "a"},
	{"F", "FORMS", "forms", "a"},
	{"Q", "QUEUES", "printer queues", "a"},
	{"J", "JOBS", "PRINT on a stopped queue, and the job commands", "a"},
	{"P1", "FORMAT", "the symbiont's formatting", "a"},
	{"P2", "FLAGS", "flag, burst, and trailer pages", "a"},
	{"P3", "OPTIONS", "forms on the queue, and the job's options", "a"},
	{"P4", "CONTROL", "jobs ended, requeued, paused while printing", "a"},
	{"L", "LOGS", "a batch job's log printed", "a"},
	{"G", "GENERIC", "generic queues", "a"},
	{"V", "SERVICES", "$SNDJBC and $GETQUI", "a"},
	{"M", "MORE", "the second run: what the first left open", "b"},
	{"C", "DEFS", "the third run: definitions, the printer's bits, a job's condition", "c"},
	{"Z", "END", "everything removed", "abc"},
}

// script is the script of run a or b.
func script(run, name, what string) string {
	var b strings.Builder

	fmt.Fprintf(&b, `# %s - Phase 161's probe, %s, typed by tt143's
# ttprobe.py (testdata/prt161/README.md). Written by
# testdata/prt161/gen.go.
`, name, what)
	b.WriteString(`#
# Before Ctrl/\ starts it: logged in as SYSTEM at the console, the
# exchange volume mounted /SYSTEM as DUA1:, at the "$ " prompt.
#
# Each case runs one section of PRT161.COM, which ends with the line
# "ENDMARK section"; the command's own echo can't match it, since the
# WRITE that makes it is "END","MARK ". The setup alone ends with
# "PRT161 SETUP READY" too, and a setup that finds something wrong says
# "PRT161 SETUP FAILED" and the script stops there.

`)

	for _, s := range sections {
		if !strings.Contains(s.runs, run) {
			continue
		}

		fmt.Fprintf(&b, "CASE %s %s\n", s.id, s.title)
		fmt.Fprintf(&b, "SEND \"@DUA1:[000000]PRT161 %s\\r\"\n", s.name)

		if s.name == "SETUP" {
			b.WriteString("WAIT \"PRT161 SETUP READY\" 600\n")
		}

		fmt.Fprintf(&b, "WAIT \"ENDMARK %s\" 3600\nWAIT \"$ \" 60\n\n", s.name)
	}

	return b.String()
}

// ---------------------------------------------------------------------
// prt161q.mar.

type item struct {
	kind byte   // 's' a string in, 'l' a longword in (an expression), 'c' a longword in from a cell, 'b' a Boolean, 'o' out
	code string // the item code, a name or a number
	arg  string // 's' the text; 'l' the expression; 'c' the cell
	size int    // 'o' the buffer's size (256 when 0)
	save string // 'o' a cell to keep the result's first longword in
}

type qcase struct {
	title  string
	getqui bool   // $GETQUIW, else $SNDJBCW
	fn     string // the function code
	items  []item
}

func s(code, text string) item    { return item{kind: 's', code: code, arg: text} }
func l(code, expr string) item    { return item{kind: 'l', code: code, arg: expr} }
func cell(code, name string) item { return item{kind: 'c', code: code, arg: name} }
func flag(code string) item       { return item{kind: 'b', code: code} }
func out(code string) item        { return item{kind: 'o', code: code} }

func outs(codes ...string) []item {
	list := make([]item, len(codes))
	for i, c := range codes {
		list[i] = out("QUI$_" + c)
	}

	return list
}

func sj(title, fn string, items ...item) qcase {
	return qcase{title: title, fn: "SJC$_" + fn, items: items}
}

func gq(title, fn string, items ...item) qcase {
	return qcase{title: title, getqui: true, fn: "QUI$_" + fn, items: items}
}

// saveOut is an output item kept in a cell. $SNDJBC's output items are
// longwords: a buffer of any other length is JBC-F-INVPARLEN (Phase 98's
// probe).
func saveOut(code, into string) item {
	i := out(code)
	i.save = into
	i.size = 4

	return i
}

// The output items of each kind the cases show.
var (
	formItems = outs("FORM_NAME", "FORM_NUMBER", "FORM_LENGTH", "FORM_WIDTH", "FORM_MARGIN_TOP",
		"FORM_MARGIN_BOTTOM", "FORM_MARGIN_LEFT", "FORM_MARGIN_RIGHT", "FORM_STOCK", "FORM_DESCRIPTION",
		"FORM_FLAGS", "FORM_SETUP_MODULES")
	queueItems = outs("QUEUE_NAME", "QUEUE_STATUS", "QUEUE_FLAGS", "DEVICE_NAME", "FORM_NAME", "FORM_STOCK",
		"DEFAULT_FORM_NAME", "DEFAULT_FORM_STOCK", "LIBRARY_SPECIFICATION", "PROCESSOR", "JOB_LIMIT",
		"BASE_PRIORITY", "OWNER_UIC", "PROTECTION", "JOB_SIZE_MINIMUM", "JOB_SIZE_MAXIMUM", "JOB_RESET_MODULES",
		"QUEUE_DESCRIPTION", "GENERIC_TARGET")
	entryOuts = outs("ENTRY_NUMBER", "JOB_NAME", "JOB_STATUS", "JOB_FLAGS", "JOB_COPIES", "JOB_COPIES_DONE",
		"FORM_NAME", "FORM_STOCK", "NOTE", "OPERATOR_REQUEST", "PARAMETER_1", "PRIORITY", "QUEUE_NAME",
		"FILE_COUNT", "JOB_SIZE", "PENDING_JOB_REASON", "USERNAME")
	fileItems = outs("FILE_SPECIFICATION", "FILE_FLAGS", "FILE_STATUS", "FILE_COPIES", "FILE_COPIES_DONE",
		"FIRST_PAGE", "LAST_PAGE", "FILE_SETUP_MODULES")
)

// with is an item list: the search items, then the output items.
func with(search []item, outputs []item) []item {
	return append(append([]item{}, search...), outputs...)
}

// qcases are prt161q.mar's, the first run's.
func qcases() []qcase {
	q := s("SJC$_QUEUE", "PRT161_Q")
	entryItems := entryOuts

	var list []qcase

	add := func(c ...qcase) { list = append(list, c...) }

	add(
		sj("DEFINE_FORM PRT161_QF", "DEFINE_FORM", s("SJC$_FORM_NAME", "PRT161_QF"), l("SJC$_FORM_NUMBER", "171"),
			l("SJC$_FORM_LENGTH", "30"), l("SJC$_FORM_WIDTH", "70"), l("SJC$_FORM_MARGIN_TOP", "1"),
			l("SJC$_FORM_MARGIN_BOTTOM", "2"), l("SJC$_FORM_MARGIN_LEFT", "3"), l("SJC$_FORM_MARGIN_RIGHT", "4"),
			s("SJC$_FORM_STOCK", "PRT161_QSTOCK"), s("SJC$_FORM_DESCRIPTION", "QF form"), flag("SJC$_FORM_WRAP")),
		sj("DEFINE_FORM PRT161_QF again", "DEFINE_FORM", s("SJC$_FORM_NAME", "PRT161_QF"), l("SJC$_FORM_NUMBER", "171"),
			l("SJC$_FORM_LENGTH", "40")),
		gq("DISPLAY_FORM PRT161_QF", "DISPLAY_FORM", append([]item{s("QUI$_SEARCH_NAME", "PRT161_QF")}, formItems...)...),
		gq("DISPLAY_FORM DEFAULT", "DISPLAY_FORM", append([]item{s("QUI$_SEARCH_NAME", "DEFAULT")}, formItems...)...),
		gq("DISPLAY_FORM number 0", "DISPLAY_FORM", l("QUI$_SEARCH_NUMBER", "0"), out("QUI$_FORM_NAME")),
		gq("DISPLAY_FORM of a missing form", "DISPLAY_FORM", s("QUI$_SEARCH_NAME", "NOSUCH161"), out("QUI$_FORM_NAME")),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
	)

	for i := 1; i <= 3; i++ {
		add(gq(fmt.Sprintf("DISPLAY_FORM PRT161* (%d)", i), "DISPLAY_FORM",
			l("QUI$_SEARCH_FLAGS", "QUI$M_SEARCH_WILDCARD"), s("QUI$_SEARCH_NAME", "PRT161*"),
			out("QUI$_FORM_NAME"), out("QUI$_FORM_NUMBER")))
	}

	add(
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("CREATE_QUEUE PRT161_Q, every printer item", "CREATE_QUEUE", q, s("SJC$_DEVICE_NAME", "LPA0:"),
			s("SJC$_DEFAULT_FORM_NAME", "PRT161_QF"), s("SJC$_FORM_NAME", "PRT161_QF"), flag("SJC$_FILE_FLAG"),
			flag("SJC$_FILE_TRAILER_ONE"), flag("SJC$_JOB_FLAG"), flag("SJC$_JOB_BURST"),
			s("SJC$_QUEUE_DESCRIPTION", "PRT161 Q"), s("SJC$_LIBRARY_SPECIFICATION", "PRT161LIB"),
			s("SJC$_PROCESSOR", "PRTSMB"), flag("SJC$_RETAIN_ERROR_JOBS"), l("SJC$_OWNER_UIC", "^X00010004")),
		sj("CREATE_QUEUE PRT161_Q2, SJC$_PRINTER", "CREATE_QUEUE", s("SJC$_QUEUE", "PRT161_Q2"), flag("SJC$_PRINTER"),
			s("SJC$_DEVICE_NAME", "LPA0:")),
		sj("CREATE_QUEUE PRT161_Q3, generic", "CREATE_QUEUE", s("SJC$_QUEUE", "PRT161_Q3"), flag("SJC$_GENERIC_QUEUE"),
			s("SJC$_GENERIC_TARGET", "PRT161_Q")),
		sj("CREATE_QUEUE PRT161_Q4, no kind, no device", "CREATE_QUEUE", s("SJC$_QUEUE", "PRT161_Q4")),
		gq("DISPLAY_QUEUE PRT161_Q", "DISPLAY_QUEUE", append([]item{s("QUI$_SEARCH_NAME", "PRT161_Q")}, queueItems...)...),
		gq("DISPLAY_QUEUE PRT161_Q2", "DISPLAY_QUEUE", append([]item{s("QUI$_SEARCH_NAME", "PRT161_Q2")}, queueItems...)...),
		gq("DISPLAY_QUEUE PRT161_Q3", "DISPLAY_QUEUE", append([]item{s("QUI$_SEARCH_NAME", "PRT161_Q3")}, queueItems...)...),
		gq("DISPLAY_QUEUE PRT161_Q4", "DISPLAY_QUEUE", append([]item{s("QUI$_SEARCH_NAME", "PRT161_Q4")}, queueItems...)...),
		sj("ENTER_FILE, every file and job print item", "ENTER_FILE", q, s("SJC$_FILE_SPECIFICATION", shortFile),
			s("SJC$_JOB_NAME", "QJOB"), l("SJC$_FILE_COPIES", "2"), l("SJC$_JOB_COPIES", "3"), flag("SJC$_FILE_BURST"),
			flag("SJC$_FILE_FLAG"), flag("SJC$_FILE_TRAILER"), flag("SJC$_PAGE_HEADER"), flag("SJC$_DOUBLE_SPACE"),
			l("SJC$_FIRST_PAGE", "2"), l("SJC$_LAST_PAGE", "4"), flag("SJC$_NO_PAGINATE"), flag("SJC$_PASSALL"),
			s("SJC$_NOTE", "QNOTE"), s("SJC$_OPERATOR_REQUEST", "QOPER"), s("SJC$_FORM_NAME", "PRT161_QF"),
			flag("SJC$_HOLD"), flag("SJC$_LOWERCASE"), s("SJC$_PARAMETER_1", "P1VAL"), l("SJC$_PRIORITY", "77"),
			saveOut("SJC$_ENTRY_NUMBER_OUTPUT", "QE")),
		gq("DISPLAY_ENTRY of it", "DISPLAY_ENTRY", append([]item{cell("QUI$_SEARCH_NUMBER", "QE")}, entryItems...)...),
		gq("DISPLAY_FILE of it", "DISPLAY_FILE", fileItems...),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("CREATE_JOB", "CREATE_JOB", q, s("SJC$_JOB_NAME", "QJOB2"), flag("SJC$_HOLD"),
			saveOut("SJC$_ENTRY_NUMBER_OUTPUT", "QE2")),
		sj("ADD_FILE, two copies", "ADD_FILE", s("SJC$_FILE_SPECIFICATION", shortFile), l("SJC$_FILE_COPIES", "2")),
		sj("ADD_FILE, page 1, a flag", "ADD_FILE", s("SJC$_FILE_SPECIFICATION", plainFile), l("SJC$_FIRST_PAGE", "1"),
			l("SJC$_LAST_PAGE", "1"), flag("SJC$_FILE_FLAG"), flag("SJC$_DELETE_FILE")),
		sj("CLOSE_JOB", "CLOSE_JOB"),
		gq("DISPLAY_ENTRY of the closed job", "DISPLAY_ENTRY",
			append([]item{cell("QUI$_SEARCH_NUMBER", "QE2")}, entryItems...)...),
		gq("DISPLAY_FILE, first", "DISPLAY_FILE", fileItems...),
		gq("DISPLAY_FILE, second", "DISPLAY_FILE", fileItems...),
		gq("DISPLAY_FILE, none left", "DISPLAY_FILE", fileItems[0]),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("ALTER_JOB", "ALTER_JOB", q, cell("SJC$_ENTRY_NUMBER", "QE"), l("SJC$_JOB_COPIES", "1"),
			s("SJC$_FORM_NAME", "DEFAULT"), flag("SJC$_NO_NOTE"), flag("SJC$_NO_OPERATOR_REQUEST"),
			flag("SJC$_NO_LOWERCASE")),
		gq("DISPLAY_ENTRY after ALTER_JOB", "DISPLAY_ENTRY",
			append([]item{cell("QUI$_SEARCH_NUMBER", "QE")}, entryItems...)...),
		gq("DISPLAY_FILE after ALTER_JOB", "DISPLAY_FILE", fileItems...),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("ENTER_FILE of a missing form", "ENTER_FILE", q, s("SJC$_FILE_SPECIFICATION", shortFile),
			s("SJC$_FORM_NAME", "NOSUCH161"), flag("SJC$_HOLD")),
		sj("ENTER_FILE, FILE_COPIES 0", "ENTER_FILE", q, s("SJC$_FILE_SPECIFICATION", shortFile),
			l("SJC$_FILE_COPIES", "0"), flag("SJC$_HOLD")),
		sj("ENTER_FILE, FIRST_PAGE 5 LAST_PAGE 2", "ENTER_FILE", q, s("SJC$_FILE_SPECIFICATION", shortFile),
			l("SJC$_FIRST_PAGE", "5"), l("SJC$_LAST_PAGE", "2"), flag("SJC$_HOLD"),
			saveOut("SJC$_ENTRY_NUMBER_OUTPUT", "QE3")),
		sj("ENTER_FILE to the generic queue", "ENTER_FILE", s("SJC$_QUEUE", "PRT161_Q3"),
			s("SJC$_FILE_SPECIFICATION", shortFile), flag("SJC$_HOLD"), saveOut("SJC$_ENTRY_NUMBER_OUTPUT", "QE4")),
		gq("DISPLAY_ENTRY of that job", "DISPLAY_ENTRY", cell("QUI$_SEARCH_NUMBER", "QE4"), out("QUI$_QUEUE_NAME"),
			out("QUI$_JOB_STATUS")),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("DELETE_FORM PRT161_QF while a queue has it", "DELETE_FORM", s("SJC$_FORM_NAME", "PRT161_QF")),
		sj("DELETE_JOB QE", "DELETE_JOB", q, cell("SJC$_ENTRY_NUMBER", "QE")),
		sj("DELETE_JOB QE2", "DELETE_JOB", q, cell("SJC$_ENTRY_NUMBER", "QE2")),
		sj("DELETE_JOB QE3", "DELETE_JOB", q, cell("SJC$_ENTRY_NUMBER", "QE3")),
		sj("DELETE_JOB QE4", "DELETE_JOB", s("SJC$_QUEUE", "PRT161_Q3"), cell("SJC$_ENTRY_NUMBER", "QE4")),
		sj("ALTER_QUEUE PRT161_Q", "ALTER_QUEUE", q, s("SJC$_FORM_NAME", "DEFAULT"),
			s("SJC$_DEFAULT_FORM_NAME", "DEFAULT"), flag("SJC$_NO_FILE_FLAG"), flag("SJC$_NO_JOB_BURST"),
			flag("SJC$_NO_LIBRARY_SPECIFICATION")),
		gq("DISPLAY_QUEUE after ALTER_QUEUE", "DISPLAY_QUEUE", append([]item{s("QUI$_SEARCH_NAME", "PRT161_Q")}, queueItems...)...),
		sj("DELETE_QUEUE PRT161_Q while PRT161_Q3 names it", "DELETE_QUEUE", q),
		sj("DELETE_QUEUE PRT161_Q3", "DELETE_QUEUE", s("SJC$_QUEUE", "PRT161_Q3")),
		sj("DELETE_QUEUE PRT161_Q2", "DELETE_QUEUE", s("SJC$_QUEUE", "PRT161_Q2")),
		sj("DELETE_QUEUE PRT161_Q4", "DELETE_QUEUE", s("SJC$_QUEUE", "PRT161_Q4")),
		sj("DELETE_QUEUE PRT161_Q", "DELETE_QUEUE", q),
		sj("DELETE_FORM PRT161_QF", "DELETE_FORM", s("SJC$_FORM_NAME", "PRT161_QF")),
		sj("DELETE_FORM PRT161_QF again", "DELETE_FORM", s("SJC$_FORM_NAME", "PRT161_QF")),
	)

	return list
}

// rcases are prt161r.mar's, the second run's: the file items, by an
// entry looked up as a wildcard and by a queue's jobs; a specific entry's
// files (NOJOBCTX in the first run); and ALTER_QUEUE's items one at a
// time (the first run's ALTER_QUEUE, with five, was JBC-F-INVITMCOD).
func rcases() []qcase {
	q := s("SJC$_QUEUE", "PRT161_Q")
	wild := l("QUI$_SEARCH_FLAGS", "QUI$M_SEARCH_WILDCARD")
	byNumber := []item{wild, cell("QUI$_SEARCH_NUMBER", "RE")}
	fileFull := append(append([]item{}, fileItems...), outs("FILE_IDENTIFICATION")...)

	var list []qcase

	add := func(c ...qcase) { list = append(list, c...) }

	add(
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("CREATE_QUEUE PRT161_Q on LPA0:", "CREATE_QUEUE", q, flag("SJC$_PRINTER"), s("SJC$_DEVICE_NAME", "LPA0:")),
		sj("CREATE_JOB, held", "CREATE_JOB", q, s("SJC$_JOB_NAME", "RJOB"), flag("SJC$_HOLD"),
			saveOut("SJC$_ENTRY_NUMBER_OUTPUT", "RE")),
		sj("ADD_FILE, two copies, a flag", "ADD_FILE", s("SJC$_FILE_SPECIFICATION", shortFile), l("SJC$_FILE_COPIES", "2"),
			flag("SJC$_FILE_FLAG")),
		sj("ADD_FILE, page 1, a header, double spaced", "ADD_FILE", s("SJC$_FILE_SPECIFICATION", plainFile),
			l("SJC$_FIRST_PAGE", "1"), l("SJC$_LAST_PAGE", "1"), flag("SJC$_PAGE_HEADER"), flag("SJC$_DOUBLE_SPACE")),
		sj("CLOSE_JOB", "CLOSE_JOB"),
		gq("DISPLAY_ENTRY, wildcard", "DISPLAY_ENTRY", with(byNumber, entryOuts)...),
		gq("DISPLAY_FILE, first", "DISPLAY_FILE", fileFull...),
		gq("DISPLAY_FILE, second", "DISPLAY_FILE", fileFull...),
		gq("DISPLAY_FILE, none left", "DISPLAY_FILE", fileItems[0]),
		gq("DISPLAY_ENTRY, wildcard, again: none left", "DISPLAY_ENTRY", with(byNumber, outs("ENTRY_NUMBER"))...),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		gq("DISPLAY_QUEUE PRT161_Q, wildcard", "DISPLAY_QUEUE", wild, s("QUI$_SEARCH_NAME", "PRT161_Q"),
			out("QUI$_QUEUE_NAME")),
		gq("DISPLAY_JOB, all jobs", "DISPLAY_JOB", l("QUI$_SEARCH_FLAGS", "QUI$M_SEARCH_WILDCARD!QUI$M_SEARCH_ALL_JOBS"),
			out("QUI$_ENTRY_NUMBER"), out("QUI$_JOB_NAME"), out("QUI$_FILE_COUNT")),
		gq("DISPLAY_FILE, first", "DISPLAY_FILE", fileItems...),
		gq("DISPLAY_FILE, second", "DISPLAY_FILE", fileItems...),
		gq("DISPLAY_FILE, none left", "DISPLAY_FILE", fileItems[0]),
		gq("DISPLAY_JOB, none left", "DISPLAY_JOB", l("QUI$_SEARCH_FLAGS", "QUI$M_SEARCH_WILDCARD!QUI$M_SEARCH_ALL_JOBS"),
			out("QUI$_ENTRY_NUMBER")),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		gq("DISPLAY_ENTRY, not wildcard", "DISPLAY_ENTRY", cell("QUI$_SEARCH_NUMBER", "RE"), out("QUI$_ENTRY_NUMBER")),
		gq("DISPLAY_FILE after it", "DISPLAY_FILE", fileItems[0]),
		gq("CANCEL_OPERATION", "CANCEL_OPERATION"),
		sj("DELETE_JOB RE", "DELETE_JOB", q, cell("SJC$_ENTRY_NUMBER", "RE")),
	)

	for _, it := range []item{
		s("SJC$_FORM_NAME", "DEFAULT"),
		s("SJC$_DEFAULT_FORM_NAME", "DEFAULT"),
		flag("SJC$_FILE_FLAG"),
		flag("SJC$_NO_FILE_FLAG"),
		flag("SJC$_JOB_BURST"),
		flag("SJC$_NO_JOB_BURST"),
		s("SJC$_LIBRARY_SPECIFICATION", "PRT161LIB"),
		flag("SJC$_NO_LIBRARY_SPECIFICATION"),
		s("SJC$_PROCESSOR", "PRTSMB"),
		s("SJC$_QUEUE_DESCRIPTION", "R queue"),
		flag("SJC$_RECORD_BLOCKING"),
		l("SJC$_JOB_LIMIT", "2"),
	} {
		add(sj("ALTER_QUEUE "+strings.TrimPrefix(it.code, "SJC$_"), "ALTER_QUEUE", q, it))
	}

	add(
		gq("DISPLAY_QUEUE after ALTER_QUEUE", "DISPLAY_QUEUE", with([]item{s("QUI$_SEARCH_NAME", "PRT161_Q")}, queueItems)...),
		sj("DELETE_QUEUE PRT161_Q", "DELETE_QUEUE", q),
	)

	return list
}

func asciiText(text string) string {
	if strings.ContainsRune(text, '|') {
		log.Fatalf("text %q has the delimiter", text)
	}

	return "|" + text + "|"
}

// program is a services program, name.MAR, of the cases, which run's
// section runs.
func program(name, run string, cases []qcase) string {
	var data, code strings.Builder

	fmt.Fprintf(&data, `	.TITLE	%s	Phase 161's probe of $SNDJBC and $GETQUI
	.IDENT	/V1.0/
;
; Written by testdata/prt161/gen.go: do not edit. Each case calls
; $SNDJBCW or $GETQUIW with an item list, and shows R0 and the IOSB's
; status (each with its message) and every output item: the length the
; service returned and the bytes, in hex and as text. PRT161.COM runs
; it as SYSTEM, in %s.
; It works on queues and a form of its own, PRT161_Q* and PRT161_QF.
;`, name, run)
	data.WriteString(`
	$SSDEF
	$SJCDEF
	$QUIDEF

; SAY text, a1, ... a10: format text with $FAOL and the arguments (each
; a longword, pushed by value) and write the line.
	.MACRO	SAY	TEXT,A1,A2,A3,A4,A5,A6,A7,A8,A9,A10,?LBL,?OVER
	BRW	OVER
LBL:	.ASCID	TEXT
OVER:
	$$N = 1
	.IRP	ARG,<A10,A9,A8,A7,A6,A5,A4,A3,A2,A1>
	.IF	NOT_BLANK,<ARG>
	PUSHL	ARG
	$$N = $$N + 1
	.ENDC
	.ENDR
	PUSHAQ	LBL
	CALLS	#$$N,SAYR
	.ENDM	SAY

	.PSECT	DATA,WRT,NOEXE,LONG
IOSB:	.QUAD	0
`)

	// The cells the cases keep entry numbers in.
	seen := map[string]bool{}

	for _, k := range cases {
		for _, it := range k.items {
			c := it.save
			if it.kind == 'c' {
				c = it.arg
			}

			if c != "" && !seen[c] {
				seen[c] = true
				fmt.Fprintf(&data, "%s:\t.LONG\t0\n", c)
			}
		}
	}

	data.WriteString(`OUTD:	.LONG	300
	.ADDRESS OUTBUF
OUTLEN:	.WORD	0
OUTBUF:	.BLKB	300
MSGD:	.LONG	256
	.ADDRESS MSGBUF
MSGLEN:	.WORD	0
MSGBUF:	.BLKB	256
HEXDIG:	.ASCII	/0123456789ABCDEF/
HEXLINE: .BLKB	64
ASCLINE: .BLKB	32
`)

	code.WriteString(`
	.PSECT	CODE,NOWRT,EXE,LONG
`)

	for n, k := range cases {
		c := n + 1
		pre := fmt.Sprintf("C%d_", c)
		svc := "SNDJBCW"

		if k.getqui {
			svc = "GETQUIW"
		}

		title := fmt.Sprintf("== %d %s %s", c, svc, k.title)

		fmt.Fprintf(&data, "\n; %d: %s\n%sT:\t.ASCID\t%s\n", c, k.title, pre, asciiText(title))

		for i, it := range k.items {
			b := fmt.Sprintf("%sB%d", pre, i+1)

			switch it.kind {
			case 's':
				fmt.Fprintf(&data, "%s:\t.ASCII\t%s\n", b, asciiText(it.arg))
			case 'l':
				fmt.Fprintf(&data, "\t.ALIGN\tLONG\n%s:\t.LONG\t%s\n", b, it.arg)
			case 'o':
				size := it.size
				if size == 0 {
					size = 256
				}

				fmt.Fprintf(&data, "\t.ALIGN\tLONG\n%s:\t.BLKB\t%d\n%sR%d:\t.WORD\t0\n%sN%d:\t.ASCID\t/%s/\n",
					b, size, pre, i+1, pre, i+1, it.code)
			}
		}

		fmt.Fprintf(&data, "\t.ALIGN\tLONG\n%sIL:\n", pre)

		for i, it := range k.items {
			b := fmt.Sprintf("%sB%d", pre, i+1)

			switch it.kind {
			case 's':
				fmt.Fprintf(&data, "\t.WORD\t%d,%s\n\t.ADDRESS %s\n\t.LONG\t0\n", len(it.arg), it.code, b)
			case 'l':
				fmt.Fprintf(&data, "\t.WORD\t4,%s\n\t.ADDRESS %s\n\t.LONG\t0\n", it.code, b)
			case 'c':
				fmt.Fprintf(&data, "\t.WORD\t4,%s\n\t.ADDRESS %s\n\t.LONG\t0\n", it.code, it.arg)
			case 'b':
				fmt.Fprintf(&data, "\t.WORD\t0,%s\n\t.LONG\t0,0\n", it.code)
			case 'o':
				size := it.size
				if size == 0 {
					size = 256
				}

				fmt.Fprintf(&data, "\t.WORD\t%d,%s\n\t.ADDRESS %s\n\t.ADDRESS %sR%d\n", size, it.code, b, pre, i+1)
			}
		}

		data.WriteString("\t.LONG\t0\n")

		fmt.Fprintf(&code, "\n; %d: %s\n\t.ENTRY\tC%d,^M<R2,R3,R4,R5,R6,R7,R8,R9>\n", c, k.title, c)
		fmt.Fprintf(&code, "\tPUSHAQ\t%sT\n\tCALLS\t#1,SAYR\n", pre)
		code.WriteString("\tCLRQ\tIOSB\n\tCLRL\t-(SP)\t\t; astprm\n\tCLRL\t-(SP)\t\t; astadr\n\tPUSHAQ\tIOSB\n")

		if len(k.items) == 0 {
			code.WriteString("\tCLRL\t-(SP)\t\t; no item list\n")
		} else {
			fmt.Fprintf(&code, "\tPUSHAB\t%sIL\n", pre)
		}

		code.WriteString("\tCLRL\t-(SP)\t\t; nullarg or context\n")
		fmt.Fprintf(&code, "\tPUSHL\t#%s\n\tCLRL\t-(SP)\t\t; efn\n\tCALLS\t#7,G^SYS$%s\n", k.fn, svc)
		code.WriteString("\tPUSHL\tR0\n\tCALLS\t#1,SHOWST\n")

		for i, it := range k.items {
			if it.kind != 'o' {
				continue
			}

			fmt.Fprintf(&code, "\tPUSHAW\t%sR%d\n\tPUSHAB\t%sB%d\n\tPUSHAQ\t%sN%d\n\tCALLS\t#3,SHOWITEM\n",
				pre, i+1, pre, i+1, pre, i+1)

			if it.save != "" {
				fmt.Fprintf(&code, "\tMOVL\t%sB%d,%s\n", pre, i+1, it.save)
			}
		}

		code.WriteString("\tRET\n")
	}

	code.WriteString(`
; The program: each case in turn.
	.ENTRY	START,^M<>
`)

	for n := range cases {
		fmt.Fprintf(&code, "\tCALLS\t#0,C%d\n", n+1)
	}

	code.WriteString(`	SAY	</PRT161Q FINISHED/>
	MOVL	#SS$_NORMAL,R0
	RET

; SAYR text, a1, ...: format and write one line.
	.ENTRY	SAYR,^M<R2,R3,R4,R5>
	MOVL	#300,OUTD
	$FAOL_S	CTRSTR=@4(AP),OUTLEN=OUTLEN,OUTBUF=OUTD,PRMLST=8(AP)
	MOVZWL	OUTLEN,OUTD
	PUSHAQ	OUTD
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVL	#300,OUTD
	RET

; MSGTEXT status: its message in MSGBUF, MSGLEN long (0 if none); R0 is
; $GETMSG's status.
	.ENTRY	MSGTEXT,^M<>
	MOVL	#256,MSGD
	CLRW	MSGLEN
	CLRL	-(SP)			; outadr
	PUSHL	#15			; flags: every part
	PUSHAQ	MSGD
	PUSHAW	MSGLEN
	PUSHL	4(AP)			; msgid
	CALLS	#5,G^SYS$GETMSG
	BLBS	R0,1$
	CLRW	MSGLEN
1$:	RET

; SHOWST r0: the service's R0 and the IOSB's status, each with its message.
	.ENTRY	SHOWST,^M<R2>
	PUSHL	4(AP)
	CALLS	#1,MSGTEXT
	MOVZWL	MSGLEN,R2
	SAY	</  R0   !XL !AD/>,4(AP),R2,#MSGBUF
	PUSHL	IOSB
	CALLS	#1,MSGTEXT
	MOVZWL	MSGLEN,R2
	SAY	</  IOSB !XL !XL !AD/>,IOSB,IOSB+4,R2,#MSGBUF
	RET

; SHOWITEM name, buffer, length word: an output item's returned length and
; its bytes (at most 256), 16 to a line, in hex and as text.
	.ENTRY	SHOWITEM,^M<R2,R3,R4,R5,R6,R7,R8,R9>
	MOVZWL	@12(AP),R2
	SAY	</  !AS len=!UL/>,4(AP),R2
	MOVL	8(AP),R3
	CMPL	R2,#256
	BLEQ	1$
	MOVL	#256,R2
1$:	TSTL	R2
	BNEQ	2$
	BRW	9$
2$:	MOVL	R2,R4			; this line's bytes
	CMPL	R4,#16
	BLEQ	3$
	MOVL	#16,R4
3$:	MOVAB	HEXLINE,R5
	MOVAB	ASCLINE,R7
	MOVL	R4,R6
4$:	MOVZBL	(R3)+,R8
	EXTZV	#4,#4,R8,R9
	MOVB	HEXDIG[R9],(R5)+
	EXTZV	#0,#4,R8,R9
	MOVB	HEXDIG[R9],(R5)+
	MOVB	#^A/ /,(R5)+
	CMPB	R8,#^A/ /
	BLSSU	5$
	CMPB	R8,#^A/~/
	BGTRU	5$
	MOVB	R8,(R7)+
	BRB	6$
5$:	MOVB	#^A/./,(R7)+
6$:	SOBGTR	R6,4$
	MOVAB	HEXLINE,R8
	SUBL3	R8,R5,R8
	MOVAB	ASCLINE,R9
	SUBL3	R9,R7,R9
	SAY	</    !48<!AD!> |!AD|/>,R8,#HEXLINE,R9,#ASCLINE
	SUBL2	R4,R2
	BLEQ	9$
	BRW	2$
9$:	RET

	.END	START
`)

	return data.String() + code.String()
}

// ---------------------------------------------------------------------
// exchange.cmd.

func exchange() string {
	var b strings.Builder

	b.WriteString(`! EXCHANGE.CMD - builds Phase 161's probe exchange volume with govax.
! Written by testdata/prt161/gen.go. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/prt161-exchange.dsk" /DEVICE=RD53 PRT161
MOUNT/CONTAINER="testdata/disks/prt161-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[PRT161LOG]/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE)
CREATE/DIRECTORY DUA5:[PRT161SCR]/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE)
`)

	for _, f := range files {
		fmt.Fprintf(&b, "COPY \"%s/%s\"/HOST DUA5:[000000]%s\n", dir, f, strings.ToUpper(f))
	}

	b.WriteString("DIRECTORY/OWNER/PROTECTION DUA5:[000000...]\nDISMOUNT DUA5\n")

	return b.String()
}

// copyout is the console script that brings the third run's objects
// back from the exchange volume, for decode.go.
func copyout() string {
	var b strings.Builder

	b.WriteString(`! COPYOUT.CMD - copies the third run's definition objects off
! prt161-exchange.dsk into testdata/prt161/vax (README.md). Written by
! testdata/prt161/gen.go. Run from the repository root after the VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/copyout.cmd
!
! An object the run didn't make is a message, and the rest go on.
MOUNT/CONTAINER="testdata/disks/prt161-exchange.dsk" DUA5
DIRECTORY DUA5:[000000]*.OBJ
`)

	for _, m := range defMacros {
		fmt.Fprintf(&b, "COPY DUA5:[000000]DEF_%s.OBJ \"%s/vax/def_%s.obj\"/HOST/BINARY/QUIET\n",
			strings.ToUpper(m.key), dir, m.key)
	}

	b.WriteString("DISMOUNT DUA5\n")

	return b.String()
}

// longestLine is the longest line a file may have (Phase 95's probe found
// VMS 7.1's DCL refusing longer command lines).
const longestLine = 200

func write(name, text string) {
	for i, line := range strings.Split(text, "\n") {
		if len(line) > longestLine {
			log.Fatalf("%s:%d: %d characters, more than %d", name, i+1, len(line), longestLine)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		log.Fatal(err)
	}
}

func main() {
	write("prt161.com", mainProc())
	write("prt161z.com", dropProc())
	write("prt161j.com", jobProc())
	write("prt161o.com", outputProc())
	write("prt161w.com", directProc())
	write("prt161q.mar", program("PRT161Q", "the first run's SERVICES section", qcases()))
	write("prt161r.mar", program("PRT161R", "the second run's MORE section", rcases()))
	write("prt161.script", script("a", "prt161.script", "the first run"))
	write("prt161b.script", script("b", "prt161b.script", "the second run"))
	write("prt161c.script", script("c", "prt161c.script", "the third run"))
	write("exchange.cmd", exchange())
	write("copyout.cmd", copyout())

	for _, m := range defMacros {
		write("def_"+m.key+".mar", defProc(m.key, m.macro))
	}

	fmt.Printf("%d sections, %d and %d service cases\n", len(sections), len(qcases()), len(rcases()))
}
