package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console RENAME command, VMS DCL's RENAME:
//
//	RENAME input-filespec[,...] output-filespec
//
// internal/rms.Session.Rename does the renaming (which files, their new
// names, and the $RENAME for each -- see internal/rms/renamecmd.go); this
// file shows the results the way VMS's RENAME utility (V7.3 CLIUTL
// RENAME.B32) does. With /LOG, each file renamed gets
//
//	%RENAME-I-RENAMED, DUA0:[A]X.TXT;1 renamed to DUA0:[B]Y.TXT;1
//
// and each failure gets a message saying which file, followed by the RMS
// status (and its secondary status, when that says more) -- RENAME.B32's
// ERROR_ROUTINE:
//
//	%RENAME-E-SEARCHFAIL, error searching for DUA0:[A]NOPE.TXT;
//	-RMS-E-FNF, file not found
//
// A file that can't be found is SEARCHFAIL; a new name that can't be
// parsed, or can't be entered (the name and version exist), is OPENOUT;
// a rename to another device is NOTRENAMED/NOTSAMEDEV; anything else is
// OPENIN. As on VMS, RENAME carries on with the other files after a
// failure, and fails as a whole if any file did -- with its messages
// already shown, so the console doesn't show the failure again
// (vmserrors.InhibitMessage).

// The RMS statuses RENAME's messages depend on.
var (
	rmsDEV = vmsdef.Symbols["RMS$_DEV"]
	rmsENT = vmsdef.Symbols["RMS$_ENT"]
)

// Rename renames the files inputs name to output (see this file's opening
// comment). log is /LOG; newVersion is /NEW_VERSION, on unless
// /NONEW_VERSION.
func (c *Context) Rename(inputs []string, output string, log, newVersion bool) error {
	return c.RenameSelected(inputs, output, log, newVersion, SelectionQualifiers{})
}

// RenameSelected is Rename of the input files the file selection
// qualifiers, sel, choose; an input with none selected is SEARCHFAIL over
// RMS$_FNF, as one with nothing found is (unconfirmed:
// docs/planning/PHASE-139 - file selection qualifiers.md's probe). A time
// or UIC sel can't read ends the command before any file is renamed.
func (c *Context) RenameSelected(inputs []string, output string, log, newVersion bool, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	var failure error

	report := func(r rms.RenamedFile) {
		if r.OK() {
			if log {
				c.Printf("%%RENAME-I-RENAMED, %s renamed to %s\n", r.Old, r.New)
			}

			return
		}

		// A host name: RENAME renames volume files only
		// (hostNameCondition).
		if r.Stage == rms.RenameSearching {
			if cond, ok := c.hostNameCondition(r.Old); ok {
				r.Old, r.Status, r.STV = cond.Name, cond.Status, cond.STV
			}
		}

		lines := renameFailureMessage(r)
		for _, line := range lines {
			c.Printf("%s\n", line)
		}

		if failure == nil {
			failure = renameFailure(lines)
		}
	}

	// With /CONFIRM, each file's lines come as it is renamed, before the
	// question about the next.
	if selection.Confirm != nil {
		selection.Confirm.Acted = func(result any) {
			if r := result.(rms.RenamedFile); !r.LeftOut {
				report(r)
			}
		}
	}

	results := c.ContainerSession.Rename(inputs, output, rms.RenameOptions{NewVersion: newVersion, Selection: selection})

	// An input whose files the selection left out every one of says
	// nothing; if every input's were, RENAME says NOFILES, as VMS 7.1's
	// did (testdata/sel139's N02, N04, N05).
	leftOut, other := 0, 0

	for _, r := range results {
		if r.LeftOut {
			leftOut++
		} else {
			other++
		}
	}

	if !selection.Confirm.Reports() {
		for _, r := range results {
			if !r.LeftOut {
				report(r)
			}
		}
	}

	if failure != nil {
		return vmserrors.InhibitMessage(failure)
	}

	if leftOut > 0 && other == 0 {
		nofiles := Condition(vmsdef.RenameNoFiles)
		c.Printf("%%%s\n", nofiles.Text)

		return vmserrors.InhibitMessage(nofiles)
	}

	return nil
}

// renameFailureMessage is the message RENAME.B32's ERROR_ROUTINE shows
// for r, a line at a time.
func renameFailureMessage(r rms.RenamedFile) []string {
	var head string

	switch {
	case r.Stage == rms.RenameSearching:
		head = "%RENAME-E-SEARCHFAIL, error searching for " + r.Old

	case r.Stage == rms.RenameParsing, r.Status == rmsENT:
		head = "%RENAME-E-OPENOUT, error opening " + r.New + " as output"

	case r.Status == rmsDEV:
		return []string{
			"%RENAME-E-NOTRENAMED, " + r.Old + " not renamed",
			"-RENAME-E-NOTSAMEDEV, Cannot RENAME to a different device",
		}

	default:
		head = "%RENAME-E-OPENIN, error opening " + r.Old + " as input"
	}

	// A search's or a new name's failure shows the lines every
	// utility's does (conditionLines); the rest show the STV whenever it
	// says more.
	if r.Stage == rms.RenameSearching || r.Stage == rms.RenameParsing {
		return append([]string{head}, strings.Split(StatusLines(r.Status, r.STV), "\n")...)
	}

	lines := []string{head, ConditionLine(r.Status)}

	if r.STV != 0 && r.STV != r.Status {
		lines = append(lines, ConditionLine(r.STV))
	}

	return lines
}

// renameNotRenamed is RENAME-E-NOTRENAMED, RENAME's own message, as VMS
// 7.1 left it in $STATUS with the inhibit bit, %X1090800A
// (testdata/rms200's C06).
const renameNotRenamed = 0x0090800A

// renameFailure is the error RENAME ends with when a file failed, lines
// its first failure's message: $STATUS is that message's shared status
// in RENAME's facility, with the inhibit bit (%X1090123A for SEARCHFAIL,
// as VMS 7.1's was: testdata/msg157, F04), or NOTRENAMED's.
func renameFailure(lines []string) error {
	text := strings.TrimPrefix(lines[0], "%")
	prefix, ident := "RENAME-E", ""

	if rest, ok := strings.CutPrefix(text, prefix+"-"); ok {
		ident, _, _ = strings.Cut(rest, ",")
	}

	if ident == "NOTRENAMED" {
		return vmserrors.ConditionError{Status: renameNotRenamed | stsInhibitMsg, Text: text}
	}

	if m, ok := sharedFileMessages[ident]; ok {
		if status, ok := utilityStatus(prefix, vmsdef.LibrarySymbols[m.number]); ok {
			return vmserrors.ConditionError{Status: status, Text: text}
		}
	}

	return errors.New(text)
}

// ConditionLine is condition value code's message as a continuation line,
// "-RMS-E-FNF, file not found", as $PUTMSG shows a message after the
// first.
func ConditionLine(code uint32) string {
	severity := [8]string{"W", "S", "E", "I", "F", "?", "?", "?"}[code&7]

	m, ok := vmsdef.LookupMessage(code)
	if !ok {
		return fmt.Sprintf("-NONAME-%s-NOMSG, Message number %08X", severity, code)
	}

	return "-" + m.Facility + "-" + severity + "-" + m.Ident + ", " + m.Text
}
