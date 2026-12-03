package dclcmd

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// APPEND (docs/planning/PHASE-139 - file selection qualifiers.md,
// subtask 12): the records of one or more files added to the end of
// another, as the DCL Dictionary describes the command.
//
//	APPEND input-filespec[,...] output-filespec
//
// What VMS 7.1 showed (testdata/sel139's E06 to E09 and K17): with /LOG,
// "%APPEND-S-APPENDED, in appended to out;1 (n records)" for each input;
// nothing selected says nothing, and /NEW_VERSION then makes no output;
// /CONFIRM asks "APPEND in to out; ? [N]: ", the output's version not yet
// known until the first file is appended. The output is opened as DCL's
// OPEN/APPEND opens one (rms.DCLFile), when the first file is taken. An
// output that isn't there is an error, or with /NEW_VERSION made, as
// OPEN/WRITE makes one (unconfirmed: VMS's takes the first input's
// attributes); its messages, and an input's not found, are govax's
// (unconfirmed).

// AppendOptions are APPEND's parameters and qualifiers.
type AppendOptions struct {
	// Inputs is the input list, Output the file appended to.
	Inputs []string
	Output string

	// NewVersion is /NEW_VERSION: an output that isn't there is made.
	NewVersion bool

	// Log is /LOG: each input appended is reported.
	Log bool

	// Selection is the file selection qualifiers and /CONFIRM.
	Selection SelectionQualifiers
}

// Append is APPEND.
func (c *Context) Append(o AppendOptions) error {
	sel, err := c.FileSelection(o.Selection)
	if err != nil {
		return err
	}

	var (
		out     *rms.DCLFile
		outName = c.expandedName(o.Output)
		failure error
	)

	// open opens the output for appending at the first file taken.
	open := func() error {
		if out != nil {
			return nil
		}

		loc, err := c.ContainerSession.LocateOutput(o.Output, false)
		if err != nil {
			return FileFailure(err, o.Output)
		}

		f, err := c.ContainerSession.OpenDCLFile(loc, rms.DCLAccess{Append: true})
		if err != nil && o.NewVersion {
			f, err = c.ContainerSession.OpenDCLFile(loc, rms.DCLAccess{Write: true})
		}

		if err != nil {
			return appendOpenOut(outName, err)
		}

		out, outName = f, f.Name

		return nil
	}

	defer func() {
		if out != nil {
			_ = out.Close()
		}
	}()

	inputs := o.Inputs
	if len(inputs) > 1 {
		inputs = c.ContainerSession.ListElements(inputs)
	}

	for _, input := range inputs {
		if sel.Confirm.Quit() {
			break
		}

		question := func(name string) string { return "APPEND " + name + " to " + outName }

		err := c.ContainerSession.ReadSelectedFiles(input, sel, question, func(f rms.SearchedFile) error {
			if err := open(); err != nil {
				return err
			}

			for _, r := range f.Records {
				if sts := out.Put(r); sts&1 == 0 {
					return appendOutputError{vmserrors.ConditionError{Status: sts, Text: "APPEND-E-WRITEERR, error writing " + outName + "\n" + ConditionLine(sts)}}
				}
			}

			if o.Log {
				n := len(f.Records)
				c.Printf("%%APPEND-S-APPENDED, %s appended to %s (%d record%s)\n", f.Name, outName, n, plural(uint32(n)))
			}

			return nil
		})

		if err == nil || rms.IsLeftOut(err) {
			continue
		}

		var outErr appendOutputError
		if errors.As(err, &outErr) {
			return outErr.ConditionError
		}

		failure = c.appendSearchFail(input, err)
	}

	return failure
}

// appendOutputError marks an error of the output's, which ends APPEND.
type appendOutputError struct{ vmserrors.ConditionError }

// appendOpenOut is APPEND's OPENOUT for an output it can't open, over
// RMS's reason (unconfirmed: VMS's words).
func appendOpenOut(name string, err error) error {
	sts := vmsdef.Symbols["RMS$_FNF"]
	var fe *rms.DCLFileError
	if errors.As(err, &fe) {
		sts = fe.Status
	}

	return appendOutputError{vmserrors.ConditionError{
		Status: sts, Text: fmt.Sprintf("APPEND-E-OPENOUT, error opening %s as output\n%s", name, ConditionLine(sts)),
	}}
}

// appendSearchFail is APPEND's message for an input that finds no file,
// shown here so the next is tried: SEARCHFAIL over RMS's reason
// (unconfirmed: SEARCH's, TYPE's).
func (c *Context) appendSearchFail(input string, err error) error {
	missing := c.ContainerSession.NotFound(input)
	if missing == nil {
		return FileFailure(err, input)
	}

	text := "APPEND-W-SEARCHFAIL, error searching for " + missing.Name + "\n" + ConditionLine(missing.Status)
	c.Printf("%%%s\n", text)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: missing.Status&^7 | stsInhibitMsg, Text: text})
}
