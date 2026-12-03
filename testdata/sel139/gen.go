// gen writes Phase 139's probe of the file selection qualifiers: the
// command procedures sel139.com (the run), sel139b.com (the files the
// cases work on, made again before each case that changes them), and
// sel139t.com (the /CONFIRM cases, run by hand at a terminal), and the
// govax console scripts exchange.cmd and copyout.cmd. Run it from the
// repository root:
//
//	go run testdata/sel139/gen.go
//
// See README.md, and docs/planning/PHASE-139 - file selection
// qualifiers.md's subtask 9.
//
// What the probe asks comes from the DCL Dictionary's entries for the
// fourteen commands that take /BACKUP, /BEFORE, /BY_OWNER, /CREATED,
// /EXCLUDE, /EXPIRED, /MODIFIED, and /SINCE (and /CONFIRM), and from what
// the phase doc's decisions left unconfirmed: the messages when nothing is
// selected, /EXCLUDE without a directory under [...], a file with no
// backup or expiration date, two date kinds together, whether DIRECTORY's
// /VERSIONS and PURGE's /KEEP count the versions the selection left out,
// a date or owner test on a file the process may not read, and each
// command's /CONFIRM question.
//
// VMS 7.1 can't set a file's creation, revision, or backup date by
// command, so the files are made during the run, a WAIT apart, with the
// time between groups kept in a symbol (a "mark", TA to TD): /SINCE and
// /BEFORE take those marks. The revision date is set by writing to a file
// after TB, the backup date by BACKUP/RECORD after TC, and the expiration
// date by SET FILE/EXPIRATION_DATE after TD, one in the past and one in
// the future.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const dir = "testdata/sel139"

// A probeCase is one question: DCL lines run before (Pre), its command,
// and DCL lines run after (Post), which show what the command did. Build
// makes the files again first (SEL139B.COM), for a case that changes
// them. In a command, {TA} to {TD} stand for the marks, each written as
// a symbol substituted inside quotes (marks), since a mark holds a space.
type probeCase struct {
	ID      string
	Section string
	Title   string
	Build   bool
	Pre     []string
	Command string
	Post    []string
}

var cases []probeCase

// addCase adds a case.
func addCase(c probeCase) {
	for _, old := range cases {
		if old.ID == c.ID {
			log.Fatalf("case %s added twice", c.ID)
		}
	}

	cases = append(cases, c)
}

// marks replaces {TA} to {TD} with the quoted symbols.
func marks(s string) string {
	for _, m := range []string{"TA", "TB", "TC", "TD"} {
		s = strings.ReplaceAll(s, "{"+m+"}", `"''`+m+`'"`)
	}

	return s
}

// The places the cases name. SEL$W is the directory the files are in,
// SEL$C the one COPY and APPEND write to.
const (
	all     = "SEL$W:*.*;*"
	tree    = "SEL$TOP:[SEL139W...]*.*;*"
	listW   = "DIRECTORY SEL$TOP:[SEL139W...]"
	listC   = "DIRECTORY SEL$C:"
	clearC  = "DELETE SEL$C:*.*;*/NOLOG"
	ownerB  = "[355,1]"
	dirTail = "/NOHEADING/NOTRAILING"
)

// directory adds a DIRECTORY case: it lists names only, so its output
// holds no date.
func directory(id, title, command string) {
	addCase(probeCase{ID: id, Section: "DIRECTORY", Title: title, Command: command})
}

// The cases, in sections.

func directoryCases() {
	directory("D01", "/SINCE a mark: the files made after TA", "DIRECTORY "+all+"/SINCE={TA}")
	directory("D02", "/BEFORE a mark: the files made before TA", "DIRECTORY "+all+"/BEFORE={TA}")
	directory("D03", "/CREATED said: as D01", "DIRECTORY "+all+"/CREATED/SINCE={TA}")
	directory("D04", "/MODIFIED/SINCE TB: A2.DAT, written after TB (and whatever SET FILE or BACKUP/RECORD revised)",
		"DIRECTORY "+all+"/MODIFIED/SINCE={TB}")
	directory("D05", "/MODIFIED/BEFORE TB", "DIRECTORY "+all+"/MODIFIED/BEFORE={TB}")
	directory("D06", "/BACKUP/SINCE TC: the two files BACKUP/RECORD saved", "DIRECTORY "+all+"/BACKUP/SINCE={TC}")
	directory("D07", "/BACKUP/BEFORE TC: a file never backed up, taken or not?", "DIRECTORY "+all+"/BACKUP/BEFORE={TC}")
	directory("D08", "/BACKUP/BEFORE TOMORROW", "DIRECTORY "+all+"/BACKUP/BEFORE=TOMORROW")
	directory("D09", "/EXPIRED/BEFORE TODAY: A3.LIS (1990); a file with no expiration date?",
		"DIRECTORY "+all+"/EXPIRED/BEFORE=TODAY")
	directory("D10", "/EXPIRED/SINCE TODAY: B2.LIS (2030); a file with no expiration date?",
		"DIRECTORY "+all+"/EXPIRED/SINCE=TODAY")
	directory("D11", "/EXPIRED alone (no time)", "DIRECTORY "+all+"/EXPIRED")
	directory("D12", "/BACKUP alone (no time)", "DIRECTORY "+all+"/BACKUP")
	directory("D13", "/SINCE with no value (TODAY)", "DIRECTORY "+all+"/SINCE")
	directory("D14", "/BEFORE with no value (TODAY): nothing selected", "DIRECTORY "+all+"/BEFORE")
	directory("D15", "/SINCE=YESTERDAY", "DIRECTORY "+all+"/SINCE=YESTERDAY")
	directory("D16", "/BEFORE=TOMORROW", "DIRECTORY "+all+"/BEFORE=TOMORROW")
	directory("D17", "/SINCE=TOMORROW: nothing selected", "DIRECTORY "+all+"/SINCE=TOMORROW")
	directory("D18", "/SINCE=BOOT", "DIRECTORY "+all+"/SINCE=BOOT")
	directory("D19", "/SINCE=LOGIN", "DIRECTORY "+all+"/SINCE=LOGIN")
	directory("D20", "/BEFORE=LOGIN: nothing selected", "DIRECTORY "+all+"/BEFORE=LOGIN")
	directory("D21", "/SINCE a combination time, TODAY-1-", `DIRECTORY `+all+`/SINCE="TODAY-1-"`)
	directory("D22", "/SINCE=BOOT-1- (a delta after BOOT)", `DIRECTORY `+all+`/SINCE="BOOT-1-"`)
	directory("D23", "/SINCE TA and /BEFORE TB: group B only", "DIRECTORY "+all+"/SINCE={TA}/BEFORE={TB}")
	directory("D24", "/SINCE TB and /BEFORE TA: nothing selected", "DIRECTORY "+all+"/SINCE={TB}/BEFORE={TA}")
	directory("D25", "/MODIFIED alone (no time): everything", "DIRECTORY "+all+"/MODIFIED")
	directory("D26", "/BY_OWNER=[355,1]", "DIRECTORY "+all+"/BY_OWNER="+ownerB)
	directory("D27", "/BY_OWNER with no value (the process's UIC)", "DIRECTORY "+all+"/BY_OWNER")
	directory("D28", "/BY_OWNER=[1,4]", "DIRECTORY "+all+"/BY_OWNER=[1,4]")
	directory("D29", "/BY_OWNER=[355,*]: a wildcard member", "DIRECTORY "+all+"/BY_OWNER=[355,*]")
	directory("D30", "/BY_OWNER=[*,*]", "DIRECTORY "+all+"/BY_OWNER=[*,*]")
	directory("D31", "/BY_OWNER=SYSTEM (an identifier)", "DIRECTORY "+all+"/BY_OWNER=SYSTEM")
	directory("D32", "/BY_OWNER=[355,2]: nothing selected", "DIRECTORY "+all+"/BY_OWNER=[355,2]")
	directory("D33", "/EXCLUDE=*.LIS", "DIRECTORY "+all+"/EXCLUDE=*.LIS")
	directory("D34", "/EXCLUDE=(*.LIS,A*.*)", "DIRECTORY "+all+"/EXCLUDE=(*.LIS,A*.*)")
	directory("D35", "/EXCLUDE=V.TXT;2: one version", "DIRECTORY "+all+"/EXCLUDE=V.TXT;2")
	directory("D36", "/EXCLUDE=V.TXT: no version (every version?)", "DIRECTORY "+all+"/EXCLUDE=V.TXT")
	directory("D37", "/EXCLUDE=V.TXT;-1: a relative version", "DIRECTORY "+all+"/EXCLUDE=V.TXT;-1")
	directory("D38", "/EXCLUDE=V.TXT;0", "DIRECTORY "+all+"/EXCLUDE=V.TXT;0")
	directory("D39", "/EXCLUDE=A%.TXT", "DIRECTORY "+all+"/EXCLUDE=A%.TXT")
	directory("D40", "/EXCLUDE=*.DIR: the subdirectory's file", "DIRECTORY "+all+"/EXCLUDE=*.DIR")
	directory("D41", "/EXCLUDE=*.*: nothing selected", "DIRECTORY "+all+"/EXCLUDE=*.*")
	directory("D42", "/EXCLUDE=SEL$TOP:*.LIS: a device", "DIRECTORY "+all+"/EXCLUDE=SEL$TOP:*.LIS")
	directory("D43", "/EXCLUDE=SEL$W:*.LIS: a logical name for a device and directory", "DIRECTORY "+all+"/EXCLUDE=SEL$W:*.LIS")
	directory("D44", "[...] with /EXCLUDE=*.LIS (no directory): the subdirectory's .LIS too?",
		"DIRECTORY "+tree+"/EXCLUDE=*.LIS")
	directory("D45", "[...] with /EXCLUDE=[SEL139W]*.LIS: only the top's", "DIRECTORY "+tree+"/EXCLUDE=[SEL139W]*.LIS")
	directory("D46", "[...] with /EXCLUDE=[SEL139W.SUB]*.*", "DIRECTORY "+tree+"/EXCLUDE=[SEL139W.SUB]*.*")
	directory("D47", "[...] with /EXCLUDE=[.SUB]*.*: a relative directory", "DIRECTORY "+tree+"/EXCLUDE=[.SUB]*.*")
	directory("D48", "[...] with /EXCLUDE=[SEL139W...]*.LIS", "DIRECTORY "+tree+"/EXCLUDE=[SEL139W...]*.LIS")
	directory("D49", "[...] with /EXCLUDE=[*]*.TXT", "DIRECTORY "+tree+"/EXCLUDE=[*]*.TXT")
	directory("D50", "/CREATED and /MODIFIED together", "DIRECTORY "+all+"/CREATED/MODIFIED/SINCE")
	directory("D51", "/BACKUP and /EXPIRED together", "DIRECTORY "+all+"/BACKUP/EXPIRED")
	directory("D52", "/SINCE=garbage", "DIRECTORY "+all+"/SINCE=GARBAGE")
	directory("D53", "/BEFORE=32-JAN-2000", "DIRECTORY "+all+"/BEFORE=32-JAN-2000")
	directory("D54", "/BY_OWNER=[garbage]", "DIRECTORY "+all+"/BY_OWNER=[GARBAGE]")
	directory("D55", "/BY_OWNER=NOSUCHID139 (no such identifier)", "DIRECTORY "+all+"/BY_OWNER=NOSUCHID139")
	directory("D56", "/EXCLUDE with no value", "DIRECTORY "+all+"/EXCLUDE")
	directory("D57", "/NOSINCE", "DIRECTORY "+all+"/NOSINCE")
	directory("D58", "/VERSIONS=1/BEFORE TA: V.TXT;2 (counting the selected) or nothing (counting all)?",
		"DIRECTORY SEL$W:V.TXT;*/VERSIONS=1/BEFORE={TA}")
	directory("D59", "/VERSIONS=1/SINCE TA", "DIRECTORY SEL$W:V.TXT;*/VERSIONS=1/SINCE={TA}")
	directory("D60", "/VERSIONS=3/EXCLUDE=V.TXT;4", "DIRECTORY SEL$W:V.TXT;*/VERSIONS=3/EXCLUDE=V.TXT;4")
	directory("D61", "a list whose first element has nothing selected", "DIRECTORY SEL$W:A*.*;*,B*.*;*/SINCE={TA}")
	directory("D62", "a list whose last element has nothing selected", "DIRECTORY SEL$W:B*.*;*,A*.*;*/SINCE={TA}")
	directory("D63", "a list with nothing selected anywhere", "DIRECTORY SEL$W:A*.*;*,B*.*;*/SINCE=TOMORROW")
	directory("D64", "one file, no wildcard, not selected", "DIRECTORY SEL$W:A1.TXT;1/SINCE={TA}")
	directory("D65", "one file, no wildcard, selected", "DIRECTORY SEL$W:A1.TXT;1/BEFORE={TA}")
	directory("D66", "a file that isn't there, with /SINCE", "DIRECTORY SEL$W:NOSUCH.TXT/SINCE")
	directory("D67", "/SINCE before the file spec", "DIRECTORY/SINCE={TA} "+all)
	directory("D68", "/DATE=MODIFIED/MODIFIED/SINCE TB: the listing's dates", "DIRECTORY "+all+"/DATE=MODIFIED/MODIFIED/SINCE={TB}")
	directory("D69", "/FULL of the files the selection takes, as a check on the dates", "DIRECTORY "+all+"/FULL/SINCE={TD}/MODIFIED")
	directory("D70", "/TOTAL with a selection", "DIRECTORY "+all+"/TOTAL/SINCE={TA}")
	directory("D71", "/NOHEADING/NOTRAILING with a selection", "DIRECTORY "+all+dirTail+"/SINCE={TA}")
}

func typeCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "TYPE", Title: title, Command: command})
	}

	add("T01", "/SINCE TA", "TYPE SEL$W:*.TXT;*/SINCE={TA}")
	add("T02", "/BEFORE=TODAY: nothing selected", "TYPE SEL$W:*.TXT;*/BEFORE=TODAY")
	add("T03", "one file, not selected", "TYPE SEL$W:A1.TXT;1/SINCE={TA}")
	add("T04", "/EXCLUDE=A*.*", "TYPE SEL$W:*.TXT;*/EXCLUDE=A*.*")
	add("T05", "/BY_OWNER=[355,1]", "TYPE SEL$W:*.*;*/BY_OWNER="+ownerB+"/EXCLUDE=*.DIR")
	add("T06", "a list, nothing selected in the first", "TYPE SEL$W:A1.TXT;1,B1.TXT;1/SINCE={TA}")
	add("T07", "/MODIFIED/SINCE TB", "TYPE SEL$W:*.*;*/MODIFIED/SINCE={TB}/EXCLUDE=*.DIR")
	add("T08", "/CREATED/MODIFIED: the conflict", "TYPE SEL$W:*.TXT;*/CREATED/MODIFIED")
}

func showSecurityCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "SHOW SECURITY", Title: title, Command: command})
	}

	add("S01", "/SINCE TA", "SHOW SECURITY SEL$W:*.*;*/SINCE={TA}")
	add("S02", "/BY_OWNER=[355,1]", "SHOW SECURITY SEL$W:*.*;*/BY_OWNER="+ownerB)
	add("S03", "/BEFORE=TODAY: nothing selected", "SHOW SECURITY SEL$W:*.*;*/BEFORE=TODAY")
	add("S04", "/EXCLUDE=(*.LIS,*.TXT,*.DIR)", "SHOW SECURITY SEL$W:*.*;*/EXCLUDE=(*.LIS,*.TXT,*.DIR)")
	add("S05", "one file, not selected", "SHOW SECURITY SEL$W:A1.TXT;1/SINCE={TA}")
}

func deleteCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "DELETE", Title: title, Build: true, Command: command, Post: []string{listW}})
	}

	add("X01", "/SINCE TA/LOG", "DELETE SEL$W:*.TXT;*,*.LIS;*,*.DAT;*,*.COM;*/SINCE={TA}/LOG")
	add("X02", "/BEFORE=TODAY: nothing selected", "DELETE SEL$W:*.TXT;*/BEFORE=TODAY/LOG")
	add("X03", "one file, not selected", "DELETE SEL$W:A1.TXT;1/SINCE={TA}/LOG")
	add("X04", "/EXCLUDE=*.LIS/LOG", "DELETE SEL$W:*.TXT;*,*.LIS;*/EXCLUDE=*.LIS/LOG")
	add("X05", "/BY_OWNER=[355,1]/LOG", "DELETE SEL$W:*.TXT;*,*.LIS;*/BY_OWNER="+ownerB+"/LOG")
	add("X06", "/EXPIRED/BEFORE=TODAY/LOG", "DELETE SEL$W:*.LIS;*/EXPIRED/BEFORE=TODAY/LOG")
	add("X07", "a list, nothing selected in the first element", "DELETE SEL$W:A*.*;*,B*.*;*/SINCE={TA}/EXCLUDE=*.DIR/LOG")
	add("X08", "a list, nothing selected anywhere", "DELETE SEL$W:A*.*;*,B*.*;*/SINCE=TOMORROW/LOG")
	add("X09", "[...] with /EXCLUDE=*.LIS (no directory): the subdirectory's .LIS kept?",
		"DELETE "+tree+"/EXCLUDE=(*.DIR,*.LIS)/LOG")
	add("X10", "/MODIFIED/SINCE TB", "DELETE SEL$W:*.*;*/MODIFIED/SINCE={TB}/EXCLUDE=*.DIR/LOG")
	add("X11", "/BACKUP/BEFORE TC: a file never backed up", "DELETE SEL$W:*.TXT;*/BACKUP/BEFORE={TC}/LOG")
	add("X12", "without /LOG, nothing selected: the message", "DELETE SEL$W:*.TXT;*/SINCE=TOMORROW")
}

func purgeCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "PURGE", Title: title, Build: true, Command: command, Post: []string{listW}})
	}

	add("P01", "/KEEP=2/BEFORE TA: V;1 and V;2 selected; kept (selection first) or deleted (versions first)?",
		"PURGE SEL$W:V.TXT/KEEP=2/BEFORE={TA}/LOG")
	add("P02", "/KEEP=1/SINCE TA: V;3 deleted either way", "PURGE SEL$W:V.TXT/KEEP=1/SINCE={TA}/LOG")
	add("P03", "/KEEP=1/BEFORE TA: V;1 alone (selection first) or V;1 and V;2?", "PURGE SEL$W:V.TXT/KEEP=1/BEFORE={TA}/LOG")
	add("P04", "/BEFORE=TODAY: nothing selected, with /LOG", "PURGE SEL$W:/BEFORE=TODAY/LOG")
	add("P05", "/BEFORE=TODAY: nothing selected, without /LOG", "PURGE SEL$W:/BEFORE=TODAY")
	add("P06", "/EXCLUDE=V.TXT;3", "PURGE SEL$W:V.TXT/EXCLUDE=V.TXT;3/LOG")
	add("P07", "/EXCLUDE=V.TXT;4: the highest version left out", "PURGE SEL$W:V.TXT/EXCLUDE=V.TXT;4/LOG")
	add("P08", "/BY_OWNER=[1,4]", "PURGE SEL$W:/BY_OWNER=[1,4]/LOG")
}

func copyCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "COPY", Title: title, Pre: []string{clearC}, Command: command,
			Post: []string{listC}})
	}

	add("C01", "/SINCE TA/LOG", "COPY SEL$W:*.TXT;* SEL$C:*.*/SINCE={TA}/LOG")
	add("C02", "/BEFORE=TODAY: nothing selected", "COPY SEL$W:*.TXT;* SEL$C:*.*/BEFORE=TODAY/LOG")
	add("C03", "one file, not selected", "COPY SEL$W:A1.TXT;1 SEL$C:*.*/SINCE={TA}/LOG")
	add("C04", "/EXCLUDE=A*.*", "COPY SEL$W:*.TXT;* SEL$C:*.*/EXCLUDE=A*.*/LOG")
	add("C05", "/BY_OWNER=[355,1]", "COPY SEL$W:*.TXT;*,*.LIS;* SEL$C:*.*/BY_OWNER="+ownerB+"/LOG")
	add("C06", "/MODIFIED/SINCE TB", "COPY SEL$W:*.*;* SEL$C:*.*/MODIFIED/SINCE={TB}/EXCLUDE=*.DIR/LOG")
	add("C07", "several selected to one output name", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/SINCE={TA}/LOG")
	add("C08", "one selected of several, to one output name", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/SINCE={TA}/EXCLUDE=V.TXT/LOG")
	add("C09", "a concatenation (+) with a selection", "COPY SEL$W:A1.TXT;1+B1.TXT;1 SEL$C:CAT.OUT/SINCE={TA}/LOG")
	add("C10", "the selection after an input file", "COPY SEL$W:*.TXT;*/SINCE={TA} SEL$C:*.*/LOG")
	add("C11", "the copies' creation dates (COPY keeps the input's?)", "COPY SEL$W:A1.TXT;1 SEL$C:*.*/LOG")
}

func renameCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "RENAME", Title: title, Build: true, Command: command, Post: []string{listW}})
	}

	add("N01", "/SINCE TA/LOG", "RENAME SEL$W:*.TXT;* SEL$W:*.NEW/SINCE={TA}/LOG")
	add("N02", "/BEFORE=TODAY: nothing selected", "RENAME SEL$W:*.TXT;* SEL$W:*.NEW/BEFORE=TODAY/LOG")
	add("N03", "/EXCLUDE=V.TXT", "RENAME SEL$W:*.TXT;* SEL$W:*.NEW/EXCLUDE=V.TXT/LOG")
	add("N04", "one file, not selected", "RENAME SEL$W:A1.TXT;1 SEL$W:A1.NEW/SINCE={TA}/LOG")
	add("N05", "a list of inputs, nothing selected in the first", "RENAME SEL$W:A*.TXT;*,B*.TXT;* SEL$W:*.NEW/SINCE={TA}/LOG")
}

func setCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "SET FILE AND SET SECURITY", Title: title, Build: true, Command: command,
			Post: []string{"DIRECTORY/PROTECTION SEL$W:*.TXT;*,*.LIS;*"}})
	}

	add("F01", "SET FILE/PROTECTION/SINCE TA/LOG", "SET FILE SEL$W:*.TXT;*,*.LIS;*/PROTECTION=W:R/SINCE={TA}/LOG")
	add("F02", "SET FILE, nothing selected", "SET FILE SEL$W:*.TXT;*/PROTECTION=W:R/BEFORE=TODAY/LOG")
	add("F03", "SET FILE/EXPIRED (not one of SET FILE's)", "SET FILE SEL$W:*.TXT;*/PROTECTION=W:R/EXPIRED/LOG")
	add("F04", "SET FILE/BY_OWNER=[355,1]", "SET FILE SEL$W:*.TXT;*,*.LIS;*/PROTECTION=W:R/BY_OWNER="+ownerB+"/LOG")
	add("F05", "SET FILE one file, not selected", "SET FILE SEL$W:A1.TXT;1/PROTECTION=W:R/SINCE={TA}/LOG")
	add("F06", "SET SECURITY/PROTECTION/BEFORE TA/LOG", "SET SECURITY SEL$W:*.TXT;*/PROTECTION=W:R/BEFORE={TA}/LOG")
	add("F07", "SET SECURITY, nothing selected", "SET SECURITY SEL$W:*.TXT;*/PROTECTION=W:R/SINCE=TOMORROW/LOG")
	add("F08", "SET SECURITY/EXPIRED/BEFORE=TODAY", "SET SECURITY SEL$W:*.LIS;*/PROTECTION=W:R/EXPIRED/BEFORE=TODAY/LOG")
	add("F09", "SET SECURITY/EXCLUDE=[SEL139W]*.TXT", "SET SECURITY SEL$W:*.TXT;*/PROTECTION=W:R/EXCLUDE=[SEL139W]A*.TXT/LOG")
	add("F10", "SET FILE/MODIFIED/SINCE TB", "SET FILE SEL$W:*.*;*/PROTECTION=W:R/MODIFIED/SINCE={TB}/EXCLUDE=*.DIR/LOG")
}

func submitCases() {
	post := []string{
		"SHOW QUEUE/FULL/ALL SEL139_Q",
		"IF S THEN DELETE/ENTRY='$ENTRY'",
	}
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "SUBMIT", Title: title, Command: command, Post: post})
	}

	q := "SUBMIT/QUEUE=SEL139_Q/HOLD/NOPRINTER/NAME="

	add("Q01", "/SINCE TA: J2.COM alone", q+"Q01 SEL$W:J*.COM;*/SINCE={TA}")
	add("Q02", "/BEFORE=TODAY: nothing selected", q+"Q02 SEL$W:J*.COM;*/BEFORE=TODAY")
	add("Q03", "/EXCLUDE=J1.COM", q+"Q03 SEL$W:J*.COM;*/EXCLUDE=J1.COM")
	add("Q04", "a list, nothing selected in the first", q+"Q04 SEL$W:J1.COM;1,J2.COM;1/SINCE={TA}")
	add("Q05", "a list, nothing selected in the last", q+"Q05 SEL$W:J2.COM;1,J1.COM;1/SINCE={TA}")
}

func unreadableCases() {
	add := func(id, title, command string) {
		addCase(probeCase{ID: id, Section: "UNREADABLE", Title: title, Command: command})
	}

	add("U01", "DIRECTORY/SINCE: HIDE.TXT's header (no access)", "DIRECTORY SEL$W:*.TXT;*/SINCE={TA}")
	add("U02", "DIRECTORY/BY_OWNER", "DIRECTORY SEL$W:*.TXT;*/BY_OWNER="+ownerB)
	add("U03", "DIRECTORY/EXCLUDE (no header read)", "DIRECTORY SEL$W:*.TXT;*/EXCLUDE=A*.*")
	add("U04", "DIRECTORY/DATE of HIDE.TXT, for comparison", "DIRECTORY/DATE SEL$W:HIDE.TXT;*")
	add("U05", "DIRECTORY/BEFORE TOMORROW of HIDE.TXT alone", "DIRECTORY SEL$W:HIDE.TXT;*/BEFORE=TOMORROW")
	add("U06", "TYPE/SINCE of HIDE.TXT", "TYPE SEL$W:HIDE.TXT;*/SINCE")
	add("U07", "SHOW SECURITY/SINCE of HIDE.TXT", "SHOW SECURITY SEL$W:HIDE.TXT;*/SINCE")
	add("U08", "DELETE/BEFORE TOMORROW of HIDE.TXT", "DELETE SEL$W:HIDE.TXT;*/BEFORE=TOMORROW/LOG")
}

func laterCommandCases() {
	add := func(id, title string, pre []string, command string, post []string) {
		addCase(probeCase{ID: id, Section: "SEARCH, APPEND, AND SET DIRECTORY", Title: title, Pre: pre,
			Command: command, Post: post})
	}

	add("E01", "SEARCH/SINCE TA", nil, `SEARCH SEL$W:*.TXT;* SEL139/SINCE={TA}`, nil)
	add("E02", "SEARCH, nothing selected", nil, `SEARCH SEL$W:*.TXT;* SEL139/BEFORE=TODAY`, nil)
	add("E03", "SEARCH/EXCLUDE=V.TXT", nil, `SEARCH SEL$W:*.TXT;* SEL139/EXCLUDE=V.TXT`, nil)
	add("E04", "SEARCH, one file, not selected", nil, `SEARCH SEL$W:A1.TXT;1 SEL139/SINCE={TA}`, nil)
	add("E05", "SEARCH/BY_OWNER and a list", nil, `SEARCH SEL$W:*.TXT;*,*.LIS;* SEL139/BY_OWNER=`+ownerB, nil)

	mk := []string{clearC, "CALL MAKE SEL$C:ALL.OUT;1"}
	typeAll := []string{"TYPE SEL$C:ALL.OUT", listC}

	add("E06", "APPEND/SINCE TA/LOG", mk, `APPEND SEL$W:*.TXT;* SEL$C:ALL.OUT/SINCE={TA}/LOG`, typeAll)
	add("E07", "APPEND, nothing selected", mk, `APPEND SEL$W:*.TXT;* SEL$C:ALL.OUT/BEFORE=TODAY/LOG`, typeAll)
	add("E08", "APPEND/EXCLUDE", mk, `APPEND SEL$W:*.TXT;* SEL$C:ALL.OUT/EXCLUDE=V.TXT/LOG`, typeAll)
	add("E09", "APPEND/NEW_VERSION, nothing selected, no output yet", []string{clearC},
		`APPEND SEL$W:*.TXT;* SEL$C:ALL.OUT/NEW_VERSION/BEFORE=TODAY/LOG`, []string{listC})

	sub := "SEL$TOP:[SEL139W]SUB.DIR;1"
	verlim := []string{`WRITE SYS$OUTPUT "VERLIMIT ", F$FILE_ATTRIBUTES("` + sub + `","VERLIMIT")`}

	add("E10", "SET DIRECTORY/BEFORE TA (SUB.DIR was made before)", nil,
		`SET DIRECTORY SEL$TOP:[SEL139W.*]/VERSION_LIMIT=7/BEFORE={TA}`, verlim)
	add("E11", "SET DIRECTORY/SINCE TA: nothing selected", nil,
		`SET DIRECTORY SEL$TOP:[SEL139W.*]/VERSION_LIMIT=8/SINCE={TA}`, verlim)
	add("E12", "SET DIRECTORY/EXCLUDE=SUB.DIR", nil,
		`SET DIRECTORY SEL$TOP:[SEL139W.*]/VERSION_LIMIT=9/EXCLUDE=SUB.DIR`, verlim)
	add("E13", "SET DIRECTORY one directory, no wildcard, not selected", nil,
		`SET DIRECTORY SEL$TOP:[SEL139W.SUB]/VERSION_LIMIT=10/SINCE={TA}`, verlim)
	add("E14", "SET DIRECTORY/VERSION_LIMIT=0 to end", nil,
		`SET DIRECTORY SEL$TOP:[SEL139W.SUB]/VERSION_LIMIT=0`, verlim)
}

// statusLines are what follows each case's command: its $STATUS, kept
// in S (SUBMIT's Post reads it), and its message.
var statusLines = []string{
	"S = $STATUS",
	`WRITE SYS$OUTPUT "STATUS ", F$FAO("%X!XL", S), " ", F$MESSAGE(S)`,
}

// writeProcedure writes SEL139.COM.
func writeProcedure() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`$ ! SEL139.COM - Phase 139's probe of the file selection qualifiers.`)
	w(`$ ! Written by testdata/sel139/gen.go. Run it as SYSTEM, with the queue`)
	w(`$ ! manager running and the exchange volume mounted (README.md):`)
	w(`$ !`)
	w(`$ !     @DUA1:[000000]SEL139`)
	w(`$ !`)
	w(`$ ! Its log is [SEL139LOG]SEL139.LOG on the volume. It works in [SEL139W]`)
	w(`$ ! and [SEL139C], makes a queue of its own, SEL139_Q, which it never`)
	w(`$ ! starts and deletes at its end, and changes nothing else.`)
	w(`$ !`)
	w(`$ IF P1 .EQS. "LOGGED" THEN GOTO BEGIN`)
	w(`$ HERE = F$ENVIRONMENT("PROCEDURE")`)
	w(`$ DEV = F$PARSE(HERE,,,"DEVICE")`)
	w(`$ LOGFILE = DEV + "[SEL139LOG]SEL139.LOG"`)
	w(`$ @'HERE'/OUTPUT='LOGFILE' LOGGED`)
	w(`$ WRITE SYS$OUTPUT "SEL139 finished; the log is ", LOGFILE`)
	w(`$ EXIT`)
	w(`$ BEGIN:`)
	w(`$ SET NOON`)
	w(`$ SET VERIFY`)
	w(`$ WRITE SYS$OUTPUT "######## ENVIRONMENT"`)
	w(`$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME"), " ", F$GETSYI("NODENAME")`)
	w(`$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), " ", F$GETJPI("","UIC"), " ", F$MODE()`)
	w(`$ WRITE SYS$OUTPUT "BOOT ", F$GETSYI("BOOTTIME"), " LOGIN ", F$GETJPI("","LOGINTIM"), " NOW ", F$TIME()`)
	w(`$ SHOW PROCESS/PRIVILEGES`)
	w(`$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")`)
	w(`$ DEFINE SEL$TOP 'TOP'`)
	w(`$ DEFINE SEL$W SEL$TOP:[SEL139W]`)
	w(`$ DEFINE SEL$C SEL$TOP:[SEL139C]`)
	w(`$ IF F$SEARCH("SEL$TOP:[000000]SEL139W.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139W]`)
	w(`$ IF F$SEARCH("SEL$TOP:[SEL139W]SUB.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139W.SUB]`)
	w(`$ IF F$SEARCH("SEL$TOP:[000000]SEL139C.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139C]`)
	w(`$ SET DEFAULT SEL$TOP:[SEL139W]`)
	w(`$ SHOW DEFAULT`)
	w(`$ ! The procedure's files are owned by the process: SEL139B.COM makes`)
	w(`$ ! some owned by [355,1]. MAKE, as SEL139B.COM's.`)
	w(`$ IF F$TYPE(SEL_WAIT) .EQS. "" THEN SEL_WAIT == "00:00:00.50"`)
	w(`$ @SEL$TOP:[000000]SEL139B`)
	w(`$ DIRECTORY/DATE=ALL/OWNER/PROTECTION %s`, tree)
	w(`$ ! The queue SUBMIT's cases use, never started.`)
	w(`$ INITIALIZE/QUEUE/BATCH SEL139_Q`)
	w(`$ SHOW QUEUE/FULL SEL139_Q`)

	section := ""

	for _, c := range cases {
		if c.Section != section {
			section = c.Section
			w(`$ !`)
			w(`$ WRITE SYS$OUTPUT "######## %s"`, section)

			if section == "UNREADABLE" {
				writeUnreadableSetup(w)
			}
		}

		if c.Build {
			w(`$ @SEL$TOP:[000000]SEL139B`)
		}

		w(`$ WRITE SYS$OUTPUT "#### CASE %s: %s"`, c.ID, strings.ReplaceAll(c.Title, `"`, `""`))

		for _, p := range c.Pre {
			w(`$ %s`, marks(p))
		}

		w(`$ %s`, marks(c.Command))

		for _, s := range statusLines {
			w(`$ %s`, s)
		}

		for _, p := range c.Post {
			w(`$ %s`, marks(p))
		}

		if c.Section == "UNREADABLE" && c.ID == lastUnreadable() {
			writeUnreadableEnd(w)
		}
	}

	w(`$ !`)
	w(`$ WRITE SYS$OUTPUT "######## END"`)
	w(`$ DELETE/QUEUE SEL139_Q`)
	w(`$ SHOW SYMBOL $STATUS`)
	w(`$ SET DEFAULT SEL$TOP:[000000]`)
	w(`$ WRITE SYS$OUTPUT "SEL139 FINISHED"`)
	w(`$ EXIT`)
	w(`$ !`)
	writeMake(w)

	write("sel139.com", b.String())
}

// lastUnreadable is the last case of the UNREADABLE section, after which
// the procedure's privileges are given back.
func lastUnreadable() string {
	last := ""

	for _, c := range cases {
		if c.Section == "UNREADABLE" {
			last = c.ID
		}
	}

	return last
}

// writeUnreadableSetup writes the UNREADABLE section's start: the files
// again, HIDE.TXT owned by [355,1] with no access for anyone, and the
// process's privileges off but TMPMBX and NETMBX. SYSTEM's UIC, [1,4], is
// in the system category, which HIDE.TXT's protection gives nothing.
func writeUnreadableSetup(w func(string, ...any)) {
	w(`$ @SEL$TOP:[000000]SEL139B`)
	w(`$ CALL MAKE SEL$W:HIDE.TXT;1 %s`, ownerB)
	w(`$ SET SECURITY/PROTECTION=(S,O,G,W) SEL$W:HIDE.TXT;1`)
	w(`$ DIRECTORY/DATE=ALL/OWNER/PROTECTION SEL$W:HIDE.TXT;1`)
	w(`$ SAVEPRV = F$SETPRV("NOALL")`)
	w(`$ X = F$SETPRV("TMPMBX,NETMBX")`)
	w(`$ SHOW PROCESS/PRIVILEGES`)
}

// writeUnreadableEnd gives the privileges back.
func writeUnreadableEnd(w func(string, ...any)) {
	w(`$ X = F$SETPRV(SAVEPRV)`)
	w(`$ SHOW PROCESS/PRIVILEGES`)
}

// writeMake writes MAKE, a subroutine that makes file P1 holding one line
// and gives it owner P2 if one is named.
func writeMake(w func(string, ...any)) {
	w(`$ MAKE: SUBROUTINE`)
	w(`$ OPEN/WRITE MK 'P1'`)
	w(`$ WRITE MK "SEL139 FILE ", P1`)
	w(`$ CLOSE MK`)
	w(`$ IF P2 .NES. "" THEN SET FILE/OWNER_UIC=%s 'P1'`, "'P2'")
	w(`$ EXIT`)
	w(`$ ENDSUBROUTINE`)
}

// writeBuild writes SEL139B.COM, which makes the files the cases work on
// in [SEL139W] and [SEL139W.SUB] again from nothing, the marks TA to TD
// (global symbols) between their groups, and writes each file's dates and
// owner to the log.
func writeBuild() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`$ V = F$VERIFY(0) ! SEL139B.COM - makes Phase 139's probe's files.`)
	w(`$ ! (README.md.)`)
	w(`$ ! Written by testdata/sel139/gen.go; SEL139.COM and SEL139T.COM run`)
	w(`$ ! it before each case that changes them. SEL$TOP, SEL$W, and SEL$C`)
	w(`$ ! must be defined, as SEL139.COM defines them.`)
	w(`$ !`)
	w(`$ ! Group A, made before the mark TA:`)
	w(`$ !     [SEL139W]A1.TXT;1 ([355,1]), A2.DAT;1, A3.LIS;1, V.TXT;1, V.TXT;2,`)
	w(`$ !     J1.COM;1, [SEL139W.SUB]A4.LIS;1 ([355,1]), A5.TXT;1`)
	w(`$ ! Group B, made after TA and before TB:`)
	w(`$ !     [SEL139W]B1.TXT;1, B2.LIS;1 ([355,1]), V.TXT;3, V.TXT;4, J2.COM;1,`)
	w(`$ !     [SEL139W.SUB]B3.TXT;1`)
	w(`$ ! After TB, A2.DAT written to (its revision date). After TC,`)
	w(`$ ! BACKUP/RECORD of A1.TXT and B1.TXT (their backup dates). After TD,`)
	w(`$ ! SET FILE/EXPIRATION_DATE: A3.LIS 1-JAN-1990, B2.LIS 1-JAN-2030.`)
	w(`$ ! Every other file is owned by the process.`)
	w(`$ !`)
	w(`$ SET NOON`)
	w(`$ IF F$TYPE(SEL_WAIT) .EQS. "" THEN SEL_WAIT == "00:00:00.50"`)
	w(`$ WRITE SYS$OUTPUT "######## BUILD"`)
	for _, spec := range []string{"SEL$TOP:[SEL139W.SUB]*.*;*", "SEL$TOP:[SEL139W]*.TXT;*", "SEL$TOP:[SEL139W]*.DAT;*",
		"SEL$TOP:[SEL139W]*.LIS;*", "SEL$TOP:[SEL139W]*.COM;*", "SEL$TOP:[SEL139W]*.NEW;*",
		"SEL$TOP:[SEL139LOG]REC.BCK;*"} {
		w(`$ IF F$SEARCH("%s") .NES. "" THEN DELETE %s`, spec, spec)
	}

	w(`$ ! Anything left (a case's file this hasn't deleted) is a mistake.`)
	w(`$ LEFT:`)
	w(`$ F = F$SEARCH("%s", 1)`, tree)
	w(`$ IF F .EQS. "" THEN GOTO MAKE_A`)
	w(`$ IF F$PARSE(F,,,"TYPE") .NES. ".DIR" THEN WRITE SYS$OUTPUT "LEFTOVER ", F`)
	w(`$ GOTO LEFT`)
	w(`$ MAKE_A:`)

	for _, f := range []string{"SEL$W:A1.TXT;1 " + ownerB, "SEL$W:A2.DAT;1", "SEL$W:A3.LIS;1",
		"SEL$W:V.TXT;1", "SEL$W:V.TXT;2", "SEL$W:J1.COM;1",
		"SEL$TOP:[SEL139W.SUB]A4.LIS;1 " + ownerB, "SEL$TOP:[SEL139W.SUB]A5.TXT;1"} {
		w(`$ CALL MAKE %s`, f)
	}

	w(`$ CALL MARK TA`)

	for _, f := range []string{"SEL$W:B1.TXT;1", "SEL$W:B2.LIS;1 " + ownerB, "SEL$W:V.TXT;3",
		"SEL$W:V.TXT;4", "SEL$W:J2.COM;1", "SEL$TOP:[SEL139W.SUB]B3.TXT;1"} {
		w(`$ CALL MAKE %s`, f)
	}

	w(`$ CALL MARK TB`)
	w(`$ OPEN/APPEND MK SEL$W:A2.DAT;1`)
	w(`$ WRITE MK "SEL139 REVISED"`)
	w(`$ CLOSE MK`)
	w(`$ CALL MARK TC`)
	w(`$ BACKUP/RECORD SEL$W:A1.TXT;1,B1.TXT;1 SEL$TOP:[SEL139LOG]REC.BCK/SAVE_SET`)
	w(`$ CALL MARK TD`)
	w(`$ SET FILE/EXPIRATION_DATE=1-JAN-1990 SEL$W:A3.LIS;1`)
	w(`$ SET FILE/EXPIRATION_DATE=1-JAN-2030 SEL$W:B2.LIS;1`)
	w(`$ ! Each file's owner and dates.`)
	w(`$ DUMP:`)
	w(`$ F = F$SEARCH("%s", 2)`, tree)
	w(`$ IF F .EQS. "" THEN GOTO DONE`)
	w(`$ N = F$PARSE(F,,,"DIRECTORY") + F$PARSE(F,,,"NAME") + F$PARSE(F,,,"TYPE") + F$PARSE(F,,,"VERSION")`)
	w(`$ WRITE SYS$OUTPUT "FILE ", N, " ", F$FILE_ATTRIBUTES(F,"UIC")`)
	w(`$ WRITE SYS$OUTPUT "  CDT ", F$FILE_ATTRIBUTES(F,"CDT"), "  RDT ", F$FILE_ATTRIBUTES(F,"RDT")`)
	w(`$ WRITE SYS$OUTPUT "  EDT ", F$FILE_ATTRIBUTES(F,"EDT"), "  BDT ", F$FILE_ATTRIBUTES(F,"BDT")`)
	w(`$ GOTO DUMP`)
	w(`$ DONE:`)
	w(`$ WRITE SYS$OUTPUT "######## BUILT"`)
	w(`$ V = F$VERIFY(V)`)
	w(`$ EXIT`)
	w(`$ !`)
	w(`$ ! MARK waits, keeps the time in the global symbol P1, and waits again,`)
	w(`$ ! so that no file's date is the mark's.`)
	w(`$ MARK: SUBROUTINE`)
	w(`$ WAIT 'SEL_WAIT'`)
	w(`$ T = F$EDIT(F$TIME(),"TRIM")`)
	w(`$ 'P1' == T`)
	w(`$ WRITE SYS$OUTPUT "MARK ", P1, " ", T`)
	w(`$ WAIT 'SEL_WAIT'`)
	w(`$ EXIT`)
	w(`$ ENDSUBROUTINE`)
	w(`$ !`)
	writeMake(w)

	write("sel139b.com", b.String())
}

// A terminalCase is one /CONFIRM case of SEL139T.COM: what to answer is
// written to the terminal before the command.
type terminalCase struct {
	ID, Title, Answers string
	Build              bool
	Pre                []string
	Command            string
	Post               []string
}

var terminalCases = []terminalCase{
	{ID: "K01", Title: "DELETE/CONFIRM, each answer", Build: true,
		Answers: "YES, NO, XYZ (a bad answer), TRUE, 0, then ALL",
		Command: "DELETE SEL$W:*.TXT;*/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K02", Title: "DELETE/CONFIRM, abbreviations and RETURN", Build: true,
		Answers: "Y, N, RETURN alone, 1, then A",
		Command: "DELETE SEL$W:*.TXT;*/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K03", Title: "DELETE/CONFIRM, QUIT across a list", Build: true,
		Answers: "Y, then QUIT",
		Command: "DELETE SEL$W:A*.*;*,B*.*;*/EXCLUDE=*.DIR/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K04", Title: "DELETE/CONFIRM, ALL across a list", Build: true,
		Answers: "N, then ALL",
		Command: "DELETE SEL$W:A*.*;*,B*.*;*/EXCLUDE=*.DIR/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K05", Title: "DELETE/CONFIRM, Ctrl/Z", Build: true,
		Answers: "N, then Ctrl/Z",
		Command: "DELETE SEL$W:*.TXT;*/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K06", Title: "DELETE/CONFIRM/SINCE: asked only of the files selected", Build: true,
		Answers: "N to each",
		Command: "DELETE SEL$W:*.*;*/EXCLUDE=*.DIR/SINCE={TA}/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K07", Title: "PURGE/CONFIRM", Build: true,
		Answers: "Y, then N to each",
		Command: "PURGE SEL$W:V.TXT/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K08", Title: "COPY/CONFIRM: the question's output name", Pre: []string{clearC},
		Answers: "Y, then QUIT",
		Command: "COPY SEL$W:*.TXT;* SEL$C:*.*/CONFIRM/LOG", Post: []string{listC}},
	{ID: "K09", Title: "COPY/CONFIRM to one output name", Pre: []string{clearC},
		Answers: "Y, N, then ALL",
		Command: "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/CONFIRM/LOG", Post: []string{listC}},
	{ID: "K10", Title: "RENAME/CONFIRM: the question's output name", Build: true,
		Answers: "1, 0, then Ctrl/Z",
		Command: "RENAME SEL$W:A*.*;* SEL$W:*.NEW/EXCLUDE=*.DIR/CONFIRM/LOG", Post: []string{listW}},
	{ID: "K11", Title: "TYPE/CONFIRM", Build: true,
		Answers: "Y, N, RETURN alone, then ALL",
		Command: "TYPE SEL$W:*.TXT;*/CONFIRM"},
	{ID: "K12", Title: "SET FILE/CONFIRM",
		Answers: "Y, then N",
		Command: "SET FILE SEL$W:*.LIS;*/PROTECTION=W:R/CONFIRM/LOG",
		Post:    []string{"DIRECTORY/PROTECTION SEL$W:*.LIS;*"}},
	{ID: "K13", Title: "SET SECURITY/CONFIRM",
		Answers: "Y, then QUIT",
		Command: "SET SECURITY SEL$W:*.TXT;*/PROTECTION=W:RE/CONFIRM/LOG",
		Post:    []string{"DIRECTORY/PROTECTION SEL$W:*.TXT;*"}},
	{ID: "K14", Title: "SUBMIT/CONFIRM, every file passed over",
		Answers: "N, then N",
		Command: "SUBMIT/QUEUE=SEL139_Q/HOLD/NOPRINTER/NAME=K14 SEL$W:J*.COM;*/CONFIRM",
		Post:    []string{"SHOW QUEUE/FULL/ALL SEL139_Q", "IF S THEN DELETE/ENTRY='$ENTRY'"}},
	{ID: "K15", Title: "SUBMIT/CONFIRM, one of two",
		Answers: "N, then Y",
		Command: "SUBMIT/QUEUE=SEL139_Q/HOLD/NOPRINTER/NAME=K15 SEL$W:J*.COM;*/CONFIRM",
		Post:    []string{"SHOW QUEUE/FULL/ALL SEL139_Q", "IF S THEN DELETE/ENTRY='$ENTRY'"}},
	{ID: "K16", Title: "SEARCH/CONFIRM",
		Answers: "Y, N, then QUIT",
		Command: "SEARCH SEL$W:*.TXT;* SEL139/CONFIRM"},
	{ID: "K17", Title: "APPEND/CONFIRM", Pre: []string{clearC, "CALL MAKE SEL$C:ALL.OUT;1"},
		Answers: "Y, then QUIT",
		Command: "APPEND SEL$W:*.TXT;* SEL$C:ALL.OUT/CONFIRM/LOG", Post: []string{"TYPE SEL$C:ALL.OUT"}},
	{ID: "K18", Title: "SET DIRECTORY/CONFIRM",
		Answers: "N",
		Command: "SET DIRECTORY SEL$TOP:[SEL139W.*]/VERSION_LIMIT=0/CONFIRM"},
}

// writeTerminal writes SEL139T.COM, the /CONFIRM cases, run by hand.
func writeTerminal() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`$ ! SEL139T.COM - Phase 139's probe of /CONFIRM, run by hand at a`)
	w(`$ ! terminal as SYSTEM after SEL139.COM (README.md). Written by`)
	w(`$ ! testdata/sel139/gen.go.`)
	w(`$ !`)
	w(`$ !     @DUA1:[000000]SEL139T`)
	w(`$ !`)
	w(`$ ! Before each command it says what to answer. Keep everything the`)
	w(`$ ! terminal shows, from the first line to SEL139T FINISHED.`)
	w(`$ !`)
	w(`$ SET NOON`)
	w(`$ SET VERIFY`)
	w(`$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")`)
	w(`$ DEFINE SEL$TOP 'TOP'`)
	w(`$ DEFINE SEL$W SEL$TOP:[SEL139W]`)
	w(`$ DEFINE SEL$C SEL$TOP:[SEL139C]`)
	w(`$ SET DEFAULT SEL$TOP:[SEL139W]`)
	w(`$ IF F$TYPE(SEL_WAIT) .EQS. "" THEN SEL_WAIT == "00:00:00.50"`)
	w(`$ INITIALIZE/QUEUE/BATCH SEL139_Q`)
	w(`$ @SEL$TOP:[000000]SEL139B`)

	for _, c := range terminalCases {
		if c.Build {
			w(`$ @SEL$TOP:[000000]SEL139B`)
		}

		w(`$ WRITE SYS$OUTPUT "#### CASE %s: %s"`, c.ID, c.Title)

		for _, p := range c.Pre {
			w(`$ %s`, marks(p))
		}

		w(`$ WRITE SYS$OUTPUT "ANSWER: %s"`, c.Answers)
		w(`$ %s`, marks(c.Command))

		for _, s := range statusLines {
			w(`$ %s`, s)
		}

		for _, p := range c.Post {
			w(`$ %s`, marks(p))
		}
	}

	w(`$ DELETE/QUEUE SEL139_Q`)
	w(`$ SET DEFAULT SEL$TOP:[000000]`)
	w(`$ WRITE SYS$OUTPUT "SEL139T FINISHED"`)
	w(`$ EXIT`)
	w(`$ !`)
	writeMake(w)

	write("sel139t.com", b.String())
}

// procedures are the files exchange.cmd copies to the volume's [000000].
var procedures = []string{"sel139.com", "sel139b.com", "sel139t.com"}

// writeExchange writes exchange.cmd.
func writeExchange() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`! EXCHANGE.CMD - builds Phase 139's probe exchange volume with govax.`)
	w(`! Written by testdata/sel139/gen.go. Run from the repository root:`)
	w(`!`)
	w(`!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange.cmd`)
	w(`!`)
	w(`INITIALIZE/CONTAINER "testdata/disks/sel139-exchange.dsk" /DEVICE=RD53 SEL139`)
	w(`MOUNT/WRITE DUA5 "testdata/disks/sel139-exchange.dsk"`)
	w(`CREATE/DIRECTORY DUA5:[SEL139LOG]`)

	for _, p := range procedures {
		w(`COPY "%s/%s"/HOST DUA5:[000000]%s`, dir, p, strings.ToUpper(p))
	}

	w(`DIRECTORY/OWNER/PROTECTION DUA5:[000000...]`)
	w(`DISMOUNT DUA5`)

	write("exchange.cmd", b.String())
}

// writeCopyout writes copyout.cmd.
func writeCopyout() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`! COPYOUT.CMD - copies Phase 139's probe log off sel139-exchange.dsk into`)
	w(`! testdata/sel139/vax (README.md). Written by testdata/sel139/gen.go.`)
	w(`! Run from the repository root after the VAX runs:`)
	w(`!`)
	w(`!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/copyout.cmd`)
	w(`!`)
	w(`MOUNT DUA5 "testdata/disks/sel139-exchange.dsk"`)
	w(`DIRECTORY DUA5:[SEL139LOG]`)
	w(`COPY DUA5:[SEL139LOG]SEL139.LOG "%s/vax/sel139.log"/HOST/QUIET`, dir)
	w(`DISMOUNT DUA5`)

	write("copyout.cmd", b.String())
}

// write writes one of the probe's files.
func write(name, text string) {
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		log.Fatal(err)
	}
}

func main() {
	directoryCases()
	typeCases()
	showSecurityCases()
	deleteCases()
	purgeCases()
	copyCases()
	renameCases()
	setCases()
	submitCases()
	unreadableCases()
	laterCommandCases()

	writeProcedure()
	writeBuild()
	writeTerminal()
	writeExchange()
	writeCopyout()

	fmt.Printf("%d cases, %d at the terminal\n", len(cases), len(terminalCases))
}
