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
	w(`MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk"/WRITE DUA5`)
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
	w(`MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk" DUA5`)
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

	round2()
	writeRound2()
	writeRound2Scripts()

	fmt.Printf("%d cases, %d at the terminal; round 2, %d\n", len(cases), len(terminalCases), len(round2Cases))
}

// Round 2 (sel139c.com): what round 1 left open (docs/planning/PHASE-139 -
// file selection qualifiers.md's "Where things stand" and
// docs/DEVIATIONS.md's Phase 139 entry). Its cases are kept apart, so
// round 1's procedure, which VMS ran, never changes. Each case's $STATUS
// is written as the string DCL keeps it ("%X10000001"): round 1 gave
// F$FAO's !XL that string, and printed its address.

var round2Cases []probeCase

// add2 adds a round 2 case.
func add2(c probeCase) {
	for _, old := range append(cases, round2Cases...) {
		if old.ID == c.ID {
			log.Fatalf("case %s added twice", c.ID)
		}
	}

	round2Cases = append(round2Cases, c)
}

// round2StatusLines follow each round 2 case's command.
var round2StatusLines = []string{
	"S = $STATUS",
	`WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)`,
}

// showFull is a line that shows a file's dates, owner, and attributes:
// DIRECTORY/FULL's lines for them (SHOWFULL, sel139c.com's subroutine).
func showFull(file string) string { return "CALL SHOWFULL " + file }

func round2() {
	copyConcatenation()
	qualifierMatching()
	revisions()
	directoryDates()
	statuses()
	searchOutput()
	noForms()
	appendRound2()
	setDirectoryRound2()
	setByOwner()
}

// copyConcatenation asks how COPY joins its inputs into one output: a
// list, "+", a wildcard, /[NO]CONCATENATE, and why round 1's C07, C08,
// and C10 (a selection qualifier) made separate outputs, and C01 copied
// only V.TXT's newest version.
func copyConcatenation() {
	add := func(id, title, command string) {
		add2(probeCase{ID: id, Section: "COPY CONCATENATION", Title: title, Pre: []string{clearC}, Command: command,
			Post: []string{listC, "TYPE SEL$C:*.*;*"}})
	}

	add("Y01", "a comma list to one output", "COPY SEL$W:A1.TXT;1,B1.TXT;1 SEL$C:ONE.OUT/LOG")
	add("Y02", "a + list to one output", "COPY SEL$W:A1.TXT;1+B1.TXT;1 SEL$C:ONE.OUT/LOG")
	add("Y03", "a wildcard to one output, no selection", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/LOG")
	add("Y04", "the same, /NOCONCATENATE", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/NOCONCATENATE/LOG")
	add("Y05", "the same, /CONCATENATE", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/CONCATENATE/LOG")
	add("Y06", "a wildcard to *.*, no selection: every version?", "COPY SEL$W:*.TXT;* SEL$C:*.*/LOG")
	add("Y07", "a wildcard to *.*;*", "COPY SEL$W:*.TXT;* SEL$C:*.*;*/LOG")
	add("Y08", "to one output, /SINCE=YESTERDAY (selecting every file)", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/SINCE=YESTERDAY/LOG")
	add("Y09", "to one output, /EXCLUDE of nothing", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/EXCLUDE=NONE.X/LOG")
	add("Y10", "to one output, /BY_OWNER=[*,*]", "COPY SEL$W:*.TXT;* SEL$C:ONE.OUT/BY_OWNER=[*,*]/LOG")
	add("Y11", "V.TXT's versions to one output", "COPY SEL$W:V.TXT;* SEL$C:ONE.OUT/LOG")
	add("Y12", "V.TXT's versions to one output, /SINCE=YESTERDAY", "COPY SEL$W:V.TXT;* SEL$C:ONE.OUT/SINCE=YESTERDAY/LOG")
	add("Y13", "V.TXT's versions to *.*, /SINCE=YESTERDAY", "COPY SEL$W:V.TXT;* SEL$C:*.*/SINCE=YESTERDAY/LOG")
	add("Y14", "V.TXT's versions to *.*", "COPY SEL$W:V.TXT;* SEL$C:*.*/LOG")
	add("Y15", "a comma list to *.OUT", "COPY SEL$W:A1.TXT;1,B1.TXT;1 SEL$C:*.OUT/LOG")
	add("Y16", "a list of wildcards to one output", "COPY SEL$W:A*.*;*,B*.*;* SEL$C:ONE.OUT/EXCLUDE=*.DIR/LOG")
	add("Y17", "the selection after the input, to one output", "COPY SEL$W:*.TXT;*/SINCE=YESTERDAY SEL$C:ONE.OUT/LOG")
	add("Y18", "a + list with a file not there", "COPY SEL$W:A1.TXT;1+NONE.TXT SEL$C:ONE.OUT/LOG")
}

// qualifierMatching asks how DCL matches a qualifier, a keyword, and a
// verb by its first characters (round 1's F03: SET FILE/EXPIRED was
// /EXPIRATION_DATE).
func qualifierMatching() {
	add := func(id, title, command string, post ...string) {
		add2(probeCase{ID: id, Section: "QUALIFIER MATCHING", Title: title, Command: command, Post: post})
	}

	add("M01", "a qualifier with letters past its name", "DIRECTORY/FULLXYZ SEL$W:A1.TXT;1")
	add("M02", "a qualifier abbreviated", "DIRECTORY/FU SEL$W:A1.TXT;1")
	add("M03", "a qualifier abbreviated to one letter", "DIRECTORY/F SEL$W:A1.TXT;1")
	add("M04", "a qualifier's first four letters, then others", "DIRECTORY/OWNERSHIP SEL$W:A1.TXT;1")
	add("M05", "/SINC", "DIRECTORY/SINC SEL$W:*.*;*")
	add("M06", "/SINCEXYZ", "DIRECTORY/SINCEXYZ SEL$W:*.*;*")
	add("M07", "/EXPIR (a prefix of EXPIRED)", "DIRECTORY/EXPIR/BEFORE=TODAY SEL$W:*.*;*")
	add("M08", "/EXPIRATION (EXPIRED's first four letters)", "DIRECTORY/EXPIRATION/BEFORE=TODAY SEL$W:*.*;*")
	add("M09", "SET FILE/EXPI", "SET FILE/EXPI SEL$W:A1.TXT;1")
	add("M10", "SET FILE/EXPIRATION_DATEXYZ=...", "SET FILE/EXPIRATION_DATEXYZ=1-JAN-2031 SEL$W:A1.TXT;1",
		`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("SEL$W:A1.TXT;1","EDT")`)
	add("M11", "SET FILE/PROTECTIONS=W:R", "SET FILE/PROTECTIONS=W:R SEL$W:A1.TXT;1", "DIRECTORY/PROTECTION SEL$W:A1.TXT;1")
	add("M12", "SET FILE/PROTXYZ=W:RE", "SET FILE/PROTXYZ=W:RE SEL$W:A1.TXT;1", "DIRECTORY/PROTECTION SEL$W:A1.TXT;1")
	add("M13", "a verb with letters past its name", "DIRECTORYXYZ SEL$W:A1.TXT;1")
	add("M14", "a verb's first four letters, then another", "DIREX SEL$W:A1.TXT;1")
	add("M15", "DIRE", "DIRE SEL$W:A1.TXT;1")
	add("M16", "SE (SET or SEARCH?)", "SE DEFAULT SEL$TOP:[SEL139W]", "SHOW DEFAULT")
	add("M17", "SEA", "SEA SEL$W:A1.TXT;1 SEL139")
	add("M18", "a keyword with letters past its name", "SHOW DEFAULTXYZ")
	add("M19", "a keyword abbreviated", "SHOW DEFA")
	add("M20", "a qualifier's keyword value with letters past it", "DIRECTORY/DATE=CREATEDXYZ SEL$W:A1.TXT;1")
	add("M21", "SET's keyword with letters past it", "SET FILEXYZ/PROTECTION=W:R SEL$W:A1.TXT;1")
}

// revisions asks which changes to a file revise it: its revision date and
// count (round 1: SET FILE/OWNER_UIC and /EXPIRATION_DATE did,
// BACKUP/RECORD didn't).
func revisions() {
	rev := "SEL$S:REV.TXT;1"
	// A version made first, so DELETE always finds one: F$SEARCH of the
	// same name each case would go on with the last case's search, and
	// find none.
	pre := []string{
		"CALL MAKE SEL$S:REV.TXT",
		"DELETE SEL$S:REV.TXT;*",
		"CALL MAKE " + rev,
		"WAIT 00:00:01.50",
	}
	add := func(id, title, command string) {
		add2(probeCase{ID: id, Section: "REVISIONS", Title: title, Pre: pre, Command: command, Post: []string{showFull(rev)}})
	}

	add("V01", "nothing done (the baseline)", "CONTINUE")
	add("V02", "SET FILE/PROTECTION", "SET FILE/PROTECTION=W:R "+rev)
	add("V03", "SET SECURITY/PROTECTION", "SET SECURITY/PROTECTION=W:R "+rev)
	add("V04", "SET FILE/OWNER_UIC", "SET FILE/OWNER_UIC=[355,1] "+rev)
	add("V05", "SET SECURITY/OWNER", "SET SECURITY/OWNER=[355,1] "+rev)
	add("V06", "SET SECURITY/ACL", "SET SECURITY/ACL=(IDENTIFIER=[355,1],ACCESS=READ) "+rev)
	add("V07", "SET FILE/EXPIRATION_DATE", "SET FILE/EXPIRATION_DATE=1-JAN-2030 "+rev)
	add("V08", "BACKUP/RECORD", "BACKUP/RECORD "+rev+" SEL$TOP:[SEL139LOG]REV.BCK/SAVE_SET")
	add("V09", "a record written (OPEN/APPEND)", `OPEN/APPEND RV `+rev+` + WRITE RV "MORE" + CLOSE RV`)
	add("V10", "opened and closed, unread", "OPEN/READ RV "+rev+" + CLOSE RV")
	add("V11", "SET FILE/VERSION_LIMIT", "SET FILE/VERSION_LIMIT=3 "+rev)
}

// directoryDates asks DIRECTORY/DATE's keywords (round 1's D68).
func directoryDates() {
	files := "SEL$W:A1.TXT;1,A3.LIS;1"
	add := func(id, title, quals string, build bool) {
		add2(probeCase{ID: id, Section: "DIRECTORY DATE", Title: title, Build: build, Command: "DIRECTORY" + quals + " " + files})
	}

	add("W01", "/DATE", "/DATE", true)
	add("W02", "/DATE=CREATED", "/DATE=CREATED", false)
	add("W03", "/DATE=MODIFIED", "/DATE=MODIFIED", false)
	add("W04", "/DATE=EXPIRED", "/DATE=EXPIRED", false)
	add("W05", "/DATE=BACKUP", "/DATE=BACKUP", false)
	add("W06", "/DATE=ALL", "/DATE=ALL", false)
	add("W07", "/DATE=(CREATED,MODIFIED)", "/DATE=(CREATED,MODIFIED)", false)
	add("W08", "/DATE=EFFECTIVE", "/DATE=EFFECTIVE", false)
	add("W09", "/DATE=RECORDING", "/DATE=RECORDING", false)
	add("W10", "/DATE=GARBAGE", "/DATE=GARBAGE", false)
	add("W11", "/DATE=ALL/OWNER/SIZE", "/DATE=ALL/OWNER/SIZE", false)
}

// statuses asks each command's $STATUS, as the string DCL keeps (round
// 1 lost the hex).
func statuses() {
	add := func(id, title string, build bool, pre []string, command string, post ...string) {
		add2(probeCase{ID: id, Section: "STATUSES", Title: title, Build: build, Pre: pre, Command: command, Post: post})
	}

	mkC := []string{clearC, "COPY SEL$W:A1.TXT;1 SEL$C:Z.OUT"}

	add("Z01", "DIRECTORY", true, nil, "DIRECTORY SEL$W:A1.TXT;1")
	add("Z02", "TYPE", false, nil, "TYPE SEL$W:A1.TXT;1")
	add("Z03", "COPY", false, []string{clearC}, "COPY SEL$W:A1.TXT;1 SEL$C:Z.OUT")
	add("Z04", "RENAME", false, nil, "RENAME SEL$C:Z.OUT SEL$C:Z2.OUT")
	add("Z05", "DELETE", false, nil, "DELETE SEL$C:Z2.OUT;*")
	add("Z06", "DELETE, nothing selected", false, mkC, "DELETE SEL$C:*.*;*/SINCE=TOMORROW")
	add("Z07", "PURGE", false, nil, "PURGE SEL$W:V.TXT")
	add("Z08", "PURGE, nothing selected", false, nil, "PURGE SEL$W:/BEFORE=TODAY")
	add("Z09", "SET FILE/PROTECTION", true, nil, "SET FILE/PROTECTION=W:R SEL$W:A1.TXT;1")
	add("Z10", "SET FILE/PROTECTION/LOG", false, nil, "SET FILE/PROTECTION=W:R/LOG SEL$W:A1.TXT;1")
	add("Z11", "SET SECURITY/PROTECTION", false, nil, "SET SECURITY/PROTECTION=W:R SEL$W:A1.TXT;1")
	add("Z12", "SET SECURITY/PROTECTION/LOG", false, nil, "SET SECURITY/PROTECTION=W:R/LOG SEL$W:A1.TXT;1")
	add("Z13", "SHOW SECURITY", false, nil, "SHOW SECURITY SEL$W:A1.TXT;1")
	add("Z14", "SEARCH, a match", false, nil, "SEARCH SEL$W:A1.TXT;1 SEL139")
	add("Z15", "SEARCH, no match", false, nil, "SEARCH SEL$W:A1.TXT;1 NOTHERE")
	add("Z16", "SEARCH, nothing selected", false, nil, "SEARCH SEL$W:A1.TXT;1 SEL139/SINCE=TOMORROW")
	add("Z17", "APPEND", false, []string{clearC, "CALL MAKE SEL$C:ALL.OUT;1"}, "APPEND SEL$W:A1.TXT;1 SEL$C:ALL.OUT")
	add("Z18", "SET DIRECTORY", false, nil, "SET DIRECTORY/VERSION_LIMIT=0 SEL$TOP:[SEL139W.SUB]")
	add("Z19", "RENAME, nothing selected (NOFILES)", false, nil, "RENAME SEL$W:*.TXT;* SEL$W:*.NEW/SINCE=TOMORROW")
	add("Z20", "DIRECTORY, no file", false, nil, "DIRECTORY SEL$W:NOSUCH.TXT")
	add("Z21", "DELETE, no file", false, nil, "DELETE SEL$W:NOSUCH.TXT;*")
	add("Z22", "TYPE, no file", false, nil, "TYPE SEL$W:NOSUCH.TXT")
	add("Z23", "SET FILE, nothing selected", false, nil, "SET FILE/PROTECTION=W:R SEL$W:*.TXT;*/SINCE=TOMORROW")
	add("Z24", "SUBMIT", false, nil, "SUBMIT/QUEUE=SEL139_Q2/HOLD/NOPRINTER SEL$W:J1.COM;1",
		"IF S THEN DELETE/ENTRY='$ENTRY'")
	add("Z25", "COPY, nothing selected", false, []string{clearC}, "COPY SEL$W:*.TXT;* SEL$C:*.*/SINCE=TOMORROW")
	add("Z26", "SET SECURITY, nothing selected", false, nil, "SET SECURITY/PROTECTION=W:R SEL$W:*.TXT;*/SINCE=TOMORROW")
	add("Z27", "SHOW SECURITY, nothing selected", false, nil, "SHOW SECURITY SEL$W:*.TXT;*/SINCE=TOMORROW")
	add("Z28", "TYPE, nothing selected", false, nil, "TYPE SEL$W:*.TXT;*/SINCE=TOMORROW")
}

// searchOutput asks SEARCH's output: /NUMBERS's column, /WINDOW's rules,
// /LOG's lines, its messages, /FORMAT, and /OUTPUT.
func searchOutput() {
	add := func(id, title, command string, pre, post []string) {
		add2(probeCase{ID: id, Section: "SEARCH OUTPUT", Title: title, Pre: pre, Command: command, Post: post})
	}

	l := "SEARCH SEL$S:LINES.TXT MATCH"

	add("H01", "one file", l, nil, nil)
	add("H02", "/NUMBERS", l+"/NUMBERS", nil, nil)
	add("H03", "/WINDOW", l+"/WINDOW", nil, nil)
	add("H04", "/WINDOW=1", l+"/WINDOW=1", nil, nil)
	add("H05", "/WINDOW=4", l+"/WINDOW=4", nil, nil)
	add("H06", "/WINDOW=(0,1)", l+"/WINDOW=(0,1)", nil, nil)
	add("H07", "/WINDOW=0", l+"/WINDOW=0", nil, nil)
	add("H08", "/REMAINING", l+"/REMAINING", nil, nil)
	add("H09", "/HEADING, one file", l+"/HEADING", nil, nil)
	add("H10", "several files, /NOHEADING", "SEARCH SEL$S:*.TXT MATCH/NOHEADING", nil, nil)
	add("H11", "/LOG, one file", l+"/LOG", nil, nil)
	add("H12", "/LOG, several files", "SEARCH SEL$S:*.TXT MATCH/LOG", nil, nil)
	add("H13", "no match", "SEARCH SEL$S:LINES.TXT NOTHERE", nil, nil)
	add("H14", "no match, /NOWARNINGS", "SEARCH SEL$S:LINES.TXT NOTHERE/NOWARNINGS", nil, nil)
	add("H15", "an empty file", "SEARCH SEL$S:EMPTY.TXT X", nil, nil)
	add("H16", "an empty file, /NOWARNINGS", "SEARCH SEL$S:EMPTY.TXT X/NOWARNINGS", nil, nil)
	add("H17", "a file not there", "SEARCH SEL$S:NOSUCH.TXT X", nil, nil)
	add("H18", "a list, the first not there", "SEARCH SEL$S:NOSUCH.TXT,LINES.TXT MATCH", nil, nil)
	add("H19", "control characters, /FORMAT=TEXT (the default)", "SEARCH SEL$S:CTRL.TXT A", nil, nil)
	add("H20", "/FORMAT=DUMP", "SEARCH SEL$S:CTRL.TXT A/FORMAT=DUMP", nil, nil)
	add("H21", "/FORMAT=NOFF", "SEARCH SEL$S:CTRL.TXT A/FORMAT=NOFF", nil, nil)
	add("H22", "/FORMAT=NONULLS", "SEARCH SEL$S:CTRL.TXT A/FORMAT=NONULLS", nil, nil)
	add("H23", "/OUTPUT=file", l+"/OUTPUT=SEL$C:S.LIS", []string{clearC}, []string{listC, "TYPE SEL$C:S.LIS"})
	add("H24", "/OUTPUT, no file", l+"/OUTPUT", nil, nil)
	add("H25", "/NOOUTPUT/LOG", l+"/NOOUTPUT/LOG", nil, nil)
	add("H26", "/STATISTICS", l+"/STATISTICS", nil, nil)
	add("H27", "/MATCH=EQV", "SEARCH SEL$S:*.TXT MATCH,LINE/MATCH=EQV", nil, nil)
	add("H28", "/NUMBERS/WINDOW=(1,1)", l+"/NUMBERS/WINDOW=(1,1)", nil, nil)
	add("H29", "several files, /WINDOW=(1,1)", "SEARCH SEL$S:*.TXT MATCH/WINDOW=(1,1)", nil, nil)
	add("H30", "/EXACT, a lowercase string", `SEARCH SEL$S:LINES.TXT "match"/EXACT`, nil, nil)
	add("H31", "/WINDOW=(1,1), windows that meet", "SEARCH SEL$S:LINES.TXT MATCH/WINDOW=(1,1)", nil, nil)
}

// noForms asks the selection qualifiers' NO forms (round 1 asked
// /NOSINCE) and /CREATED alone.
func noForms() {
	add := func(id, title, quals string, build bool) {
		add2(probeCase{ID: id, Section: "NO FORMS", Title: title, Build: build, Command: "DIRECTORY SEL$W:*.*;*" + quals})
	}

	add("O01", "/NOEXCLUDE", "/NOEXCLUDE", true)
	add("O02", "/NOBY_OWNER", "/NOBY_OWNER", false)
	add("O03", "/NOBEFORE", "/NOBEFORE", false)
	add("O04", "/NOCREATED", "/NOCREATED", false)
	add("O05", "/NOMODIFIED", "/NOMODIFIED", false)
	add("O06", "/NOBACKUP", "/NOBACKUP", false)
	add("O07", "/NOEXPIRED", "/NOEXPIRED", false)
	add("O08", "/CREATED alone", "/CREATED", false)
	add("O09", "/SINCE=YESTERDAY then /NOSINCE", "/SINCE=YESTERDAY/NOSINCE", false)
	add("O10", "/NOSINCE then /SINCE=TOMORROW", "/NOSINCE/SINCE=TOMORROW", false)
	add("O11", "/EXCLUDE twice", "/EXCLUDE=*.LIS/EXCLUDE=*.COM", false)
	add2(probeCase{ID: "O12", Section: "NO FORMS", Title: "TYPE/NOCONFIRM", Command: "TYPE SEL$W:A1.TXT;1/NOCONFIRM"})
}

// appendRound2 asks APPEND's messages, and the attributes of the output
// /NEW_VERSION makes.
func appendRound2() {
	add := func(id, title string, pre []string, command string, post ...string) {
		add2(probeCase{ID: id, Section: "APPEND", Title: title, Pre: pre, Command: command, Post: post})
	}

	mk := []string{clearC, "CALL MAKE SEL$C:ALL.OUT;1"}

	add("A01", "an output not there", []string{clearC}, "APPEND SEL$W:A1.TXT;1 SEL$C:NONE.OUT")
	add("A02", "/NEW_VERSION, VFC inputs: the output's attributes", []string{clearC},
		"APPEND/NEW_VERSION/LOG SEL$W:A1.TXT;1,B1.TXT;1 SEL$C:NEW.OUT", showFull("SEL$C:NEW.OUT"), "TYPE SEL$C:NEW.OUT")
	add("A03", "/NEW_VERSION, a variable-length input first", []string{clearC},
		"APPEND/NEW_VERSION/LOG SEL$S:VAR.TXT,SEL$W:A1.TXT;1 SEL$C:NEW.OUT", showFull("SEL$C:NEW.OUT"), "TYPE SEL$C:NEW.OUT")
	add("A04", "an input not there", mk, "APPEND SEL$W:NOSUCH.TXT SEL$C:ALL.OUT", "TYPE SEL$C:ALL.OUT")
	add("A05", "a list, the first not there", mk, "APPEND/LOG SEL$W:NOSUCH.TXT,A1.TXT;1 SEL$C:ALL.OUT", "TYPE SEL$C:ALL.OUT")
	add("A06", "a VFC output, a variable-length input", mk, "APPEND/LOG SEL$S:VAR.TXT SEL$C:ALL.OUT", showFull("SEL$C:ALL.OUT"))
}

// setDirectoryRound2 asks SET DIRECTORY's messages.
func setDirectoryRound2() {
	sub := "SEL$TOP:[SEL139W.SUB]"
	post := showFull("SEL$TOP:[SEL139W]SUB.DIR;1")
	add := func(id, title, command string) {
		add2(probeCase{ID: id, Section: "SET DIRECTORY", Title: title, Command: command, Post: []string{post}})
	}

	add("G01", "/VERSION_LIMIT/LOG", "SET DIRECTORY/VERSION_LIMIT=4/LOG "+sub)
	add("G02", "/LOG alone", "SET DIRECTORY/LOG "+sub)
	add("G03", "a directory not there", "SET DIRECTORY/VERSION_LIMIT=4 SEL$TOP:[SEL139W.NOSUCH]")
	add("G04", "/OWNER_UIC/LOG", "SET DIRECTORY/OWNER_UIC=[355,1]/LOG "+sub)
	add("G05", "/OWNER_UIC with no UIC", "SET DIRECTORY/OWNER_UIC "+sub)
	add("G06", "/VERSION_LIMIT with no value", "SET DIRECTORY/VERSION_LIMIT "+sub)
	add("G07", "/VERSION_LIMIT=40000", "SET DIRECTORY/VERSION_LIMIT=40000 "+sub)
}

// setByOwner asks a /BY_OWNER that names no identifier, for the commands
// govax answers otherwise than DIRECTORY's CLI-F-NOSUCHID.
func setByOwner() {
	add := func(id, title, command string) {
		add2(probeCase{ID: id, Section: "BY_OWNER", Title: title, Command: command})
	}

	add("I01", "SET SECURITY", "SET SECURITY/PROTECTION=W:R SEL$W:*.TXT;*/BY_OWNER=[GARBAGE]")
	add("I02", "SET FILE", "SET FILE/PROTECTION=W:R SEL$W:*.TXT;*/BY_OWNER=NOSUCHID139")
	add("I03", "SHOW SECURITY", "SHOW SECURITY SEL$W:*.*;*/BY_OWNER=[GARBAGE]")
	add("I04", "TYPE", "TYPE SEL$W:*.TXT;*/BY_OWNER=[GARBAGE]")
	add("I05", "SEARCH", "SEARCH SEL$W:*.TXT;* X/BY_OWNER=[GARBAGE]")
}

// writeRound2 writes SEL139C.COM, round 2's procedure.
func writeRound2() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`$ ! SEL139C.COM - Phase 139's probe, round 2: what round 1 left open.`)
	w(`$ ! Written by testdata/sel139/gen.go. Run it as SYSTEM, with the queue`)
	w(`$ ! manager running and the exchange volume mounted (README.md's`)
	w(`$ ! "Round 2"):`)
	w(`$ !`)
	w(`$ !     @DUA1:[000000]SEL139C`)
	w(`$ !`)
	w(`$ ! Its log is [SEL139LOG]SEL139C.LOG. It works in [SEL139W], [SEL139C],`)
	w(`$ ! and [SEL139S], and makes a queue of its own, SEL139_Q2, which it`)
	w(`$ ! never starts and deletes at its end.`)
	w(`$ !`)
	w(`$ IF P1 .EQS. "LOGGED" THEN GOTO BEGIN`)
	w(`$ HERE = F$ENVIRONMENT("PROCEDURE")`)
	w(`$ DEV = F$PARSE(HERE,,,"DEVICE")`)
	w(`$ LOGFILE = DEV + "[SEL139LOG]SEL139C.LOG"`)
	w(`$ @'HERE'/OUTPUT='LOGFILE' LOGGED`)
	w(`$ WRITE SYS$OUTPUT "SEL139C finished; the log is ", LOGFILE`)
	w(`$ EXIT`)
	w(`$ BEGIN:`)
	w(`$ SET NOON`)
	w(`$ SET VERIFY`)
	w(`$ WRITE SYS$OUTPUT "######## ENVIRONMENT"`)
	w(`$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME"), " ", F$GETSYI("NODENAME")`)
	w(`$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), " ", F$GETJPI("","UIC"), " ", F$MODE()`)
	w(`$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")`)
	w(`$ DEFINE SEL$TOP 'TOP'`)
	w(`$ DEFINE SEL$W SEL$TOP:[SEL139W]`)
	w(`$ DEFINE SEL$C SEL$TOP:[SEL139C]`)
	w(`$ DEFINE SEL$S SEL$TOP:[SEL139S]`)
	w(`$ IF F$SEARCH("SEL$TOP:[000000]SEL139W.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139W]`)
	w(`$ IF F$SEARCH("SEL$TOP:[SEL139W]SUB.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139W.SUB]`)
	w(`$ IF F$SEARCH("SEL$TOP:[000000]SEL139C.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139C]`)
	w(`$ IF F$SEARCH("SEL$TOP:[000000]SEL139S.DIR") .EQS. "" THEN CREATE/DIRECTORY SEL$TOP:[SEL139S]`)
	w(`$ IF F$SEARCH("SEL$TOP:[SEL139S]*.*;*") .NES. "" THEN DELETE SEL$TOP:[SEL139S]*.*;*`)
	w(`$ SET DEFAULT SEL$TOP:[SEL139W]`)
	w(`$ IF F$TYPE(SEL_WAIT) .EQS. "" THEN SEL_WAIT == "00:00:00.50"`)
	w(`$ @SEL$TOP:[000000]SEL139B`)
	w(`$ ! SEARCH's files: LINES.TXT, twelve records, MATCH in the 3rd, 9th,`)
	w(`$ ! and 10th; CTRL.TXT, a record of control characters; EMPTY.TXT, no`)
	w(`$ ! records; VAR.TXT, variable-length records (CREATE's).`)
	w(`$ OPEN/WRITE MK SEL$S:LINES.TXT`)

	for i := 1; i <= 12; i++ {
		line := fmt.Sprintf("LINE %02d", i)
		if i == 3 || i == 9 || i == 10 {
			line += " MATCH"
		}

		w(`$ WRITE MK "%s"`, line)
	}

	w(`$ CLOSE MK`)
	w(`$ CC = "A.B.C.D.E.F.G"`)
	w(`$ CC[8,8] = 7`)
	w(`$ CC[24,8] = 27`)
	w(`$ CC[40,8] = 9`)
	w(`$ CC[56,8] = 12`)
	w(`$ CC[72,8] = 0`)
	w(`$ CC[88,8] = 127`)
	w(`$ OPEN/WRITE MK SEL$S:CTRL.TXT`)
	w(`$ WRITE MK CC`)
	w(`$ CLOSE MK`)
	w(`$ OPEN/WRITE MK SEL$S:EMPTY.TXT`)
	w(`$ CLOSE MK`)
	w(`$ CREATE SEL$S:VAR.TXT`)
	w(`VAR ALPHA`)
	w(`VAR BETA`)
	w(`$ CALL SHOWFULL SEL$S:VAR.TXT`)
	w(`$ DIRECTORY/SIZE SEL$S:`)
	w(`$ INITIALIZE/QUEUE/BATCH SEL139_Q2`)

	section := ""

	for _, c := range round2Cases {
		if c.Section != section {
			section = c.Section
			w(`$ !`)
			w(`$ WRITE SYS$OUTPUT "######## %s"`, section)
		}

		if c.Build {
			w(`$ @SEL$TOP:[000000]SEL139B`)
		}

		w(`$ WRITE SYS$OUTPUT "#### CASE %s: %s"`, c.ID, strings.ReplaceAll(c.Title, `"`, `""`))

		for _, p := range c.Pre {
			w(`$ %s`, marks(p))
		}

		// A command of several DCL lines is joined by " + ".
		for _, part := range strings.Split(c.Command, " + ") {
			w(`$ %s`, marks(part))
		}

		for _, s := range round2StatusLines {
			w(`$ %s`, s)
		}

		for _, p := range c.Post {
			w(`$ %s`, marks(p))
		}
	}

	w(`$ !`)
	w(`$ WRITE SYS$OUTPUT "######## END"`)
	w(`$ SET DIRECTORY/OWNER_UIC=[1,4]/VERSION_LIMIT=0 SEL$TOP:[SEL139W.SUB]`)
	w(`$ DELETE/QUEUE SEL139_Q2`)
	w(`$ SET DEFAULT SEL$TOP:[000000]`)
	w(`$ WRITE SYS$OUTPUT "SEL139C FINISHED"`)
	w(`$ EXIT`)
	w(`$ !`)
	writeMake(w)
	w(`$ !`)
	w(`$ ! SHOWFULL shows file P1's dates, owner, and attributes: the lines of`)
	w(`$ ! its DIRECTORY/FULL that hold them.`)
	w(`$ SHOWFULL: SUBROUTINE`)
	w(`$ DIRECTORY/FULL/OUTPUT=SEL$TOP:[SEL139LOG]FULL.LIS 'P1'`)
	w(`$ SEARCH SEL$TOP:[SEL139LOG]FULL.LIS "Created:","Revised:","Expires:","Backup:","Owner:","attributes:","format:"`)
	w(`$ DELETE SEL$TOP:[SEL139LOG]FULL.LIS;*`)
	w(`$ EXIT`)
	w(`$ ENDSUBROUTINE`)

	write("sel139c.com", b.String())
}

// writeRound2Scripts writes exchange2.cmd, which adds SEL139C.COM to the
// round 1 volume (or a new one), and copyout2.cmd, which brings its log
// back.
func writeRound2Scripts() {
	var b strings.Builder

	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w(`! EXCHANGE2.CMD - adds round 2's procedure to Phase 139's exchange volume.`)
	w(`! Written by testdata/sel139/gen.go. Run from the repository root, after`)
	w(`! exchange.cmd has made the volume (round 1's, or a new one):`)
	w(`!`)
	w(`!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange2.cmd`)
	w(`!`)
	w(`MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk"/WRITE DUA5`)

	for _, p := range procedures {
		w(`COPY "%s/%s"/HOST DUA5:[000000]%s`, dir, p, strings.ToUpper(p))
	}

	w(`COPY "%s/sel139c.com"/HOST DUA5:[000000]SEL139C.COM`, dir)
	w(`DIRECTORY/OWNER/PROTECTION DUA5:[000000]*.COM`)
	w(`DISMOUNT DUA5`)

	write("exchange2.cmd", b.String())

	b.Reset()
	w(`! COPYOUT2.CMD - copies round 2's log off sel139-exchange.dsk into`)
	w(`! testdata/sel139/vax (README.md). Written by testdata/sel139/gen.go.`)
	w(`! Run from the repository root after the VAX runs:`)
	w(`!`)
	w(`!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/copyout2.cmd`)
	w(`!`)
	w(`MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk" DUA5`)
	w(`DIRECTORY DUA5:[SEL139LOG]`)
	w(`COPY DUA5:[SEL139LOG]SEL139C.LOG "%s/vax/sel139c.log"/HOST/QUIET`, dir)
	w(`DISMOUNT DUA5`)

	write("copyout2.cmd", b.String())
}
