package asm

import (
	"fmt"
	"strings"
)

// This file is what the MACRO command shows at the terminal about an
// assembly with errors or warnings, as VMS 7.1's MACRO wrote them to
// SYS$ERROR (testdata/msg157's K06, testdata/err113's MAC113A and
// MAC113B):
//
//	                                     0000     1 hello
//	%MACRO-E-UNRECSTMT, Unrecognized statement      !
//	                                     0000
//	%MACRO-W-MISSINGEND, Missing .END statement
//
//	There were 1 error, 1 warning and 0 information messages, on lines:
//	    1 (1)
//
//	MACRO/NOOBJECT T.TXT
//
// Each line with a message is shown as the listing shows it, up to its
// last message: the bytes or location the listing shows after that are
// left out. A .ERROR's or .WARN's line is its message alone. A message
// found when the source ended follows the location the source ended at
// (an empty source's is the .END real MACRO supplied, line 1). Without a
// listing file, the summary and the command line follow, as they end a
// listing.

// TerminalReport is what the MACRO command shows at the terminal about
// the last Assemble (this file's opening comment): the lines with
// messages, and their messages, in source order, with each .PRINT's
// message where its line was; then, if summary (no listing was asked
// for) and the assembly had errors or warnings, an empty line, the
// summary, an empty line, and command, the command line as typed. The
// assembler must have recorded the lines (SetListing); without them,
// the messages are shown alone.
func (a *Assembler) TerminalReport(command string, summary bool) []string {
	var out []string

	for _, l := range a.listLines {
		if len(l.notes) > 0 {
			lines, last := a.notedLine(l)
			out = append(out, lines[:last+1]...)
		}

		out = append(out, l.messages...)
	}

	for _, err := range a.unlisted {
		end := &listLine{}
		out = append(out, end.messageLine(listNote{err: err, column: -1}))
	}

	if notes := a.endNotes(); len(notes) > 0 {
		out = append(out, a.endLine())

		for _, err := range notes {
			end := &listLine{}
			out = append(out, end.messageLine(listNote{err: err, column: -1}))
		}
	}

	if summary && len(a.errs)+len(a.warnings) > 0 {
		out = append(out, "")
		out = append(out, a.summaryLines()...)
		out = append(out, "", command)
	}

	return out
}

// endNotes are the errors and the warning found when the source ended.
func (a *Assembler) endNotes() []error {
	if a.endWarning == nil {
		return a.endErrors
	}

	return append(append([]error(nil), a.endErrors...), a.endWarning)
}

// endLine is the line the messages found when the source ended follow at
// the terminal: the location the source ended at, or for an empty source
// the .END real MACRO supplied, as line 1.
func (a *Assembler) endLine() string {
	if a.fileLines == 0 || len(a.listLines) == 0 {
		return listColumns("", 0) + fmt.Sprintf("%6d %s", 1, ".END")
	}

	last := a.listLines[len(a.listLines)-1]

	return listColumns("", last.endLoc) + strings.Repeat(" ", 7)
}
