package dcl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// CommandError is DCL's message for err, a command line's parse's failure,
// as VMS shows it: a verb the grammar doesn't know (CLI$_IVVERB) or can't
// choose (CLI$_ABVERB), a qualifier it doesn't have (CLI$_IVQUAL), and so
// on, each with its segment; any other error is returned as it is. DCL's
// commands (internal/dclshell) and CLI$DCL_PARSE's (internal/librtl) both
// report a parse's failure by it.
func CommandError(err error) error {
	var ve vmserrors.VMSError
	if !errors.As(err, &ve) {
		return err
	}

	// A qualifier the command doesn't have, or a value on one that takes none,
	// each with VMS's message and segment (testdata/idx88's round 3, C10).
	switch {
	case ve.Status == vmserrors.CLI_UNRECOGNIZED && len(ve.Arguments) == 2 && ve.Arguments[0] == "qualifier":
		name, _ := ve.Arguments[1].(string)

		return vmserrors.NewSegment(vmserrors.CLI_IVQUAL, strings.TrimPrefix(name, "/"))
	case ve.Status == vmserrors.CLI_AMBIGUOUS && len(ve.Arguments) == 2 && ve.Arguments[0] == "qualifier":
		// An abbreviation that names more than one qualifier: EDIT/S, for
		// /SLP and /SUM (testdata/sum117's V06).
		name, _ := ve.Arguments[1].(string)

		return vmserrors.NewSegment(vmserrors.CLI_ABKEYW, strings.TrimPrefix(name, "/"))
	case ve.Status == vmserrors.CLI_BADPARAMETER:
		// A keyword parameter DCL doesn't know is IVKEYW, one that names
		// more than one ABKEYW, the word as the segment, as VMS 7.1
		// showed them (SHOW DEFAULTXYZ, SET FILEXYZ: testdata/sel139's
		// round 2, M18 and M21).
		var kw vmserrors.VMSError
		if errors.As(ve.Cause, &kw) && len(kw.Arguments) == 2 && kw.Arguments[0] == "keyword" {
			word, _ := kw.Arguments[1].(string)

			switch kw.Status {
			case vmserrors.CLI_UNRECOGNIZED:
				return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, word)
			case vmserrors.CLI_AMBIGUOUS:
				return vmserrors.NewSegment(vmserrors.CLI_ABKEYW, word)
			}
		}
	case ve.Status == vmserrors.CLI_BADQUALIFIER:
		// A qualifier's value DCL refused: the value's own message, with
		// its segment (VMS 7.1: "%DCL-W-NUMBER, ... \LOTS\" for a
		// $NUMBER, IVKEYW for a keyword the type hasn't: the probe's T05,
		// K05).
		var cause vmserrors.VMSError
		if !errors.As(ve.Cause, &cause) {
			break
		}

		if cause.Segment != "" {
			return cause
		}

		if len(cause.Arguments) == 2 && cause.Arguments[0] == "keyword" {
			word, _ := cause.Arguments[1].(string)

			switch cause.Status {
			case vmserrors.CLI_UNRECOGNIZED:
				return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, word)
			case vmserrors.CLI_AMBIGUOUS:
				return vmserrors.NewSegment(vmserrors.CLI_ABKEYW, word)
			}
		}
	case (ve.Status == vmserrors.CLI_UNRECOGNIZED || ve.Status == vmserrors.CLI_AMBIGUOUS) &&
		len(ve.Arguments) == 2 && ve.Arguments[0] == "keyword":
		// A keyword type whose keywords take values reads them itself
		// (keywords.go), its refusal not under BADQUALIFIER: the same
		// messages (SET AUDIT/ENABLE=(MOUNT,BOGUS), testdata/dev192).
		word, _ := ve.Arguments[1].(string)

		if ve.Status == vmserrors.CLI_AMBIGUOUS {
			return vmserrors.NewSegment(vmserrors.CLI_ABKEYW, word)
		}

		return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, word)
	case ve.Status == vmserrors.CLI_NOQUALIFIERVALUE && len(ve.Arguments) == 1:
		name, _ := ve.Arguments[0].(string)

		return vmserrors.NewSegment(vmserrors.CLI_NOVALU, name+"=")
	case ve.Status == vmserrors.CLI_EXTRAPARAMETER && len(ve.Arguments) == 1:
		// A parameter past the command's last, as VMS 7.1 showed it, the
		// segment the extra parameter's first word (DIFFERENCES A02.A
		// A02.B A03.A: \A03\, testdata/dif116's N27).
		rest, _ := ve.Arguments[0].(string)

		return vmserrors.NewSegment(vmserrors.CLI_MAXPARM, firstWord(rest))
	}

	if len(ve.Arguments) != 2 || ve.Arguments[0] != "verb" {
		return err
	}

	verb, _ := ve.Arguments[1].(string)

	// A semicolon ends the word VMS shows: INSERT;A was IVVERB with
	// \INSERT\ (VMS 7.1: testdata/edt171b's J01). Whether a verb DCL
	// knows runs with a semicolon after it is unconfirmed, so only the
	// segment is cut.
	verb, _, _ = strings.Cut(verb, ";")

	switch ve.Status {
	case vmserrors.CLI_UNRECOGNIZED:
		return vmserrors.NewSegment(vmserrors.CLI_IVVERB, verb)
	case vmserrors.CLI_AMBIGUOUS:
		return vmserrors.NewSegment(vmserrors.CLI_ABVERB, verb)
	}

	return err
}

// firstWord is text's first word: the letters, digits, "$", and "_" at its
// start.
func firstWord(text string) string {
	text = strings.TrimSpace(text)

	end := strings.IndexFunc(text, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '$' || r == '_')
	})
	if end < 0 {
		return text
	}

	return text[:end]
}

// Condition is the VMS condition value of err, a command's failure as
// CommandError gives it, and its segment: the CLI$ condition of the same
// name, govax's severity kept (CLI_IVQUAL is CLI$_IVQUAL, %X00038240), as
// CLI$DCL_PARSE signals and returns it. A failure with no VMS name is
// govax's own status.
func Condition(err error) (status uint32, segment string) {
	var ve vmserrors.VMSError
	if !errors.As(err, &ve) {
		return vmsdef.Symbols["SS$_ABORT"], ""
	}

	status = ve.Status

	if ident, ok := vmserrors.MessageNames[ve.Status]; ok {
		if v, found := vmsdef.LibrarySymbols["CLI$_"+ident]; found && ve.Status&vmserrors.Facility>>vmserrors.FacilityPosition == vmserrors.CLIFacility {
			status = v&^vmserrors.Severity | ve.Status&vmserrors.Severity
		}
	}

	return status, ve.Segment
}
