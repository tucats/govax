package termscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// The tests of the built-in library (library.go, library/*.inc). Each
// expected listing and capture was worked out by hand from the
// procedures' definitions before the first run.

// TestLibraryFiles: the library's files by name, a name matched without
// regard to case, and a name with a directory never a library file.
func TestLibraryFiles(t *testing.T) {
	t.Parallel()

	if got, want := LibraryFiles(), []string{"dcl.inc", "edt.inc", "probe.inc", "utility.inc", "vms.inc"}; !slices.Equal(got, want) {
		t.Errorf("LibraryFiles() = %v, want %v", got, want)
	}

	for name, want := range map[string]bool{
		"dcl.inc": true, "DCL.INC": true, "Edt.Inc": true,
		"library/dcl.inc": false, "./dcl.inc": false, "x.inc": false, "": false,
	} {
		if _, ok := LibraryFile(name); ok != want {
			t.Errorf("LibraryFile(%q) found %v, want %v", name, ok, want)
		}
	}
}

// TestLibraryProcedures: each file loads, defines the procedures Decision
// 5 names (and DCL_INTERRUPT, for RECOVER, and Phase 177's login dialogs), and comments each with a
// first line that starts with its name and with an example.
func TestLibraryProcedures(t *testing.T) {
	t.Parallel()

	want := map[string][]string{
		"dcl.inc": {
			`DCL command TIMEOUT=60 PROMPT="<NUL>$ "`,
			`DCL_FILE name lines... TIMEOUT=60 PROMPT="<NUL>$ "`,
			`DCL_INTERRUPT TIMEOUT=60 PROMPT="<NUL>$ "`,
			`DCL_STATUS command TIMEOUT=60 PROMPT="<NUL>$ "`,
		},
		"edt.inc": {
			"EDT_CHANGE commands TIMEOUT=60",
			"EDT_KEYS keys... QUIET=1",
			"EDT_LINE command TIMEOUT=60",
		},
		"probe.inc": {
			"DCL_CHECKED reason TIMEOUT=60",
			"EXCHANGE_DISMOUNT device",
			"EXCHANGE_MOUNT device label container",
			"PROBE_DIRECTORY directory",
			"PROBE_DONE",
			"TYPED_DIRECTORY name",
			"TYPED_DONE",
			"TYPED_SEND name file",
		},
		"utility.inc": {"UTILITY command prompt TIMEOUT=60"},
		"vms.inc":     {"LOGIN_DIALOG account TIMEOUT=120", "LOGOUT_DIALOG INTERRUPT=NO"},
	}

	for _, file := range LibraryFiles() {
		sc, err := ParseWith("TEST", `INCLUDE "`+file+`"`+"\n", LoadOptions{Include: mapIncluder(nil)})
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}

		var headers []string

		for _, p := range sc.Procedures() {
			headers = append(headers, p.Header)

			if p.File != "library:"+file {
				t.Errorf("%s is in %s, want library:%s", p.Name, p.File, file)
			}

			if !strings.HasPrefix(p.Summary, p.Name+" ") {
				t.Errorf("%s's comment begins %q, not with its name", p.Name, p.Summary)
			}
		}

		if !slices.Equal(headers, want[file]) {
			t.Errorf("%s's procedures:\n%s\nwant:\n%s", file, strings.Join(headers, "\n"), strings.Join(want[file], "\n"))
		}

		if w := sc.Warnings(); len(w) != 0 {
			t.Errorf("%s: warnings %v", file, w)
		}

		src, _ := LibraryFile(file)
		for _, c := range procedureComments(src) {
			if !strings.Contains(c, "Example") && !strings.Contains(c, "RECOVER") {
				t.Errorf("%s: a procedure's comment has no example:\n%s", file, c)
			}
		}
	}
}

// procedureComments returns the comment above each PROCEDURE line of a
// file's text.
func procedureComments(src string) []string {
	var out, block []string

	for line := range strings.SplitSeq(src, "\n") {
		t := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(t, "!"):
			block = append(block, t)
		case strings.HasPrefix(strings.ToUpper(t), "PROCEDURE "):
			out = append(out, strings.Join(block, "\n"))
			block = nil
		default:
			block = nil
		}
	}

	return out
}

// TestLibraryExpansion: each procedure's call, expanded.
func TestLibraryExpansion(t *testing.T) {
	t.Parallel()

	sc := load(t, `INCLUDE "dcl.inc"
INCLUDE "edt.inc"
INCLUDE "utility.inc"
DCL_STATUS "SET DEFAULT [NOSUCH]" TIMEOUT 5
DCL_FILE "X.COM" "$ EXIT"
EDT_LINE "TYPE WHOLE"
EDT_CHANGE "W"
EDT_KEYS PF1 KP7 QUIET 3
UTILITY "SHOW PROFILE" "SYSMAN> "
DCL_INTERRUPT
`, nil, "")

	wantListing(t, sc,
		`4 DCL_STATUS "SET DEFAULT [NOSUCH]" TIMEOUT 5`,
		`4.1 DCL "SET DEFAULT [NOSUCH]" TIMEOUT 5 PROMPT "<NUL>$ "`,
		`4.1.1 TYPE "SET DEFAULT [NOSUCH]"`,
		`4.1.2 SYNC "<NUL>$ " TIMEOUT 5`,
		`4.2 DCL "SHOW SYMBOL $STATUS" PROMPT "<NUL>$ "`,
		`4.2.1 TYPE "SHOW SYMBOL $STATUS"`,
		`4.2.2 SYNC "<NUL>$ " TIMEOUT 60`,
		`5 DCL_FILE "X.COM" "$ EXIT"`,
		`5.1 TYPE "CREATE X.COM"`,
		`5.3 SYNC QUIET 1`,
		`5.4 TYPE "$ EXIT"`,
		`5.6 SYNC QUIET 1`,
		`5.7 KEY CTRL/Z`,
		`5.8 SYNC "<NUL>$ " TIMEOUT 60`,
		`6 EDT_LINE "TYPE WHOLE"`,
		`6.1 TYPE "TYPE WHOLE"`,
		`6.2 SYNC "<CR>*" TIMEOUT 60`,
		`7 EDT_CHANGE "W"`,
		`7.1 TYPE "W"`,
		`7.2 SYNC "<CR>C*" TIMEOUT 60`,
		`8 EDT_KEYS PF1 KP7 QUIET 3`,
		`8.1 KEY PF1 KP7`,
		`8.2 SYNC QUIET 3`,
		`8.3 SCREEN`,
		`9 UTILITY "SHOW PROFILE" "SYSMAN> "`,
		`9.1 TYPE "SHOW PROFILE"`,
		`9.2 SYNC "SYSMAN> " TIMEOUT 60`,
		`10 DCL_INTERRUPT`,
		`10.1 KEY CTRL/Y`,
		`10.2 SYNC "<NUL>$ " TIMEOUT 60`,
	)
}

// TestLibraryOverride: an INCLUDE finds a file beside the script before
// the library's; a file from the library includes from the library only.
func TestLibraryOverride(t *testing.T) {
	t.Parallel()

	sc := load(t, "INCLUDE \"DCL.INC\"\nDCL \"X\"\n",
		map[string]string{"DCL.INC": "PROCEDURE DCL command\nNOTE \"mine\"\nEND PROCEDURE\n"}, "")

	wantListing(t, sc, `2 DCL "X"`, `2.1 NOTE "mine"`)

	x := &expander{opts: LoadOptions{Include: mapIncluder(map[string]string{"x.inc": ""})}}

	if file, _, err := x.readInclude("EDT.INC", "TEST"); err != nil || file != "library:edt.inc" {
		t.Errorf("EDT.INC from TEST: %q, %v", file, err)
	}

	if _, _, err := x.readInclude("x.inc", "library:dcl.inc"); err == nil ||
		err.Error() != "the included file x.inc isn't in govax's library" {
		t.Errorf("x.inc from the library: %v", err)
	}

	_, err := ParseWith("TEST", "INCLUDE \"none.inc\"\n", LoadOptions{Include: mapIncluder(nil)})

	var se *SyntaxError
	if !errors.As(err, &se) || se.Reason != "the included file none.inc can't be read" {
		t.Errorf("none.inc: %v", err)
	}
}

// libraryTypeA is a DCL session's answer to TYPE A.COM: a file whose
// lines begin "$ ", then DCL's prompt, a CR LF, a NUL, and "$ ".
const libraryTypeA = "TYPE A.COM\r\n$ WRITE SYS$OUTPUT \"X\"\r\n$ EXIT\r\n\r\n\x00$ "

// libraryTypeAScript runs DCL, then waits for a prompt after the one DCL
// waited for: there is none, so the wait fails and its ELSE runs.
const libraryTypeAScript = `INCLUDE "dcl.inc"
DCL "TYPE A.COM"
WAIT "<NUL>$ " TIMEOUT 0.05 ELSE NOTE "no prompt after it"
`

// libraryTypeACapture is libraryTypeAScript's capture, on either kind of
// Terminal.
var libraryTypeACapture = []string{
	"# script TEST started",
	": <NUL>$<SP>",
	`# 2 DCL "TYPE A.COM"`,
	`# 2.1 TYPE "TYPE A.COM"`,
	"| TYPE A.COM",
	`| $ WRITE SYS$OUTPUT "X"`,
	"| $ EXIT",
	"|",
	": <NUL>$<SP>",
	`# 2.2 SYNC "<NUL>$ " TIMEOUT 60`,
	`# 3 WAIT "<NUL>$ " TIMEOUT 0.05 ELSE NOTE "no prompt after it"`,
	`# not met at line 3: "<NUL>$ " not seen within 0.05 seconds, so its ELSE runs`,
	`# 3 NOTE "no prompt after it"`,
	"# script TEST ended, 0 failures",
}

// TestLibraryDCLBlind: on a Terminal that can't tell when DCL reads, DCL
// waits for "<NUL>$ ", which the file's "$ " lines don't meet, so the
// wait ends at the prompt; a wait for "$ " alone ends at the first "$ "
// in the output, leaving the prompt for the wait after it.
func TestLibraryDCLBlind(t *testing.T) {
	t.Parallel()

	term := blindTerm{newFake("\x00$ ", true, cue{on: "TYPE A.COM\r", send: libraryTypeA, waiting: true})}
	r := runScript(t, term, Options{}, libraryTypeAScript)

	wantFailures(t, r)
	wantCapture(t, r, libraryTypeACapture...)

	term = blindTerm{newFake("\x00$ ", true, cue{on: "TYPE A.COM\r", send: libraryTypeA, waiting: true})}
	r = runScript(t, term, Options{}, `TYPE "TYPE A.COM"
SYNC "$ " TIMEOUT 5
WAIT "<NUL>$ " TIMEOUT 5 ELSE NOTE "no prompt after it"
`)

	wantFailures(t, r)

	if strings.Contains(r.Capture, "# not met") {
		t.Errorf(`a SYNC for "$ " waited for the prompt:\n%s`, r.Capture)
	}
}

// TestLibraryDCLKnowing: on govax's kind of Terminal, the same script
// makes the same capture, DCL's SYNC being a wait for input.
func TestLibraryDCLKnowing(t *testing.T) {
	t.Parallel()

	term := newFake("\x00$ ", true, cue{on: "TYPE A.COM\r", send: libraryTypeA, waiting: true})
	r := runScript(t, term, Options{}, libraryTypeAScript)

	wantFailures(t, r)
	wantCapture(t, r, libraryTypeACapture...)
}

// TestLibraryDCLFile: DCL_FILE types each line when CREATE reads, then
// Ctrl/Z, and ends at DCL's prompt.
func TestLibraryDCLFile(t *testing.T) {
	t.Parallel()

	term := newFake("\x00$ ", true,
		cue{on: "CREATE X.TXT\r", send: "CREATE X.TXT\r\n", waiting: true},
		cue{on: "ONE\r", send: "ONE\r\n", waiting: true},
		cue{on: "TWO\r", send: "TWO\r\n", waiting: true},
		cue{on: "\x1a", send: "\r\n\x00$ ", waiting: true})
	r := runScript(t, term, Options{}, `INCLUDE "dcl.inc"
DCL_FILE "X.TXT" "ONE" "TWO"
`)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": <NUL>$<SP>",
		`# 2 DCL_FILE "X.TXT" "ONE" "TWO"`,
		`# 2.1 TYPE "CREATE X.TXT"`,
		"| CREATE X.TXT",
		"# 2.3 SYNC QUIET 1",
		`# 2.4 TYPE "ONE"`,
		"| ONE",
		"# 2.3 SYNC QUIET 1",
		`# 2.4 TYPE "TWO"`,
		"| TWO",
		"# 2.6 SYNC QUIET 1",
		"# 2.7 KEY CTRL/Z",
		"|",
		": <NUL>$<SP>",
		`# 2.8 SYNC "<NUL>$ " TIMEOUT 60`,
		"# script TEST ended, 0 failures",
	)

	if got, want := string(term.fed), "CREATE X.TXT\rONE\rTWO\r\x1a"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}
