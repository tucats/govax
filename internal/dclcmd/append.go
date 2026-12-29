package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// APPEND (docs/planning/PHASE-139 - file selection qualifiers.md,
// subtask 12): the records of one or more files added to the end of
// another, as the DCL Dictionary describes the command.
//
//	APPEND input-filespec[,...] output-filespec
//
// What VMS 7.1 showed (testdata/sel139's E06 to E09, K17, and round 2's
// A01 to A06, docs/planning/PHASE-139 - file selection qualifiers.md's
// C.8): with /LOG, "%APPEND-S-APPENDED, in appended to out;1 (n records)"
// for each input; nothing selected says nothing; /CONFIRM asks "APPEND in
// to out; ? [N]: ", the output's version known once it is open. The
// output is opened as DCL's OPEN/APPEND opens one (rms.DCLFile), when the
// first file is taken. One that isn't there is OPENOUT, or with
// /NEW_VERSION made from the first file as COPY makes one (its
// attributes), CREATED and COPIED with /LOG. An input whose record
// attributes (its carriage control) differ from the output's is INCOMPAT, and is
// appended. An input not there is OPENIN, and ends the command, each
// input after it NOTCOPIED. An input or output may be a host file, a
// text file to APPEND, named in double quotes (rms's ReadSelectedFiles).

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

// APPEND's condition values, as VMS 7.1 left them (its facility 0x71,
// the message bit set: testdata/sel139's round 2, C.8).
const (
	appendOpenOutStatus  = 0x107110A2
	appendOpenInStatus   = 0x1071109A
	appendIncompatStatus = 0x107111E0
)

// ratNoSpan is FAB$V_BLK in a file's record attributes: records don't
// cross blocks.
const ratNoSpan = 0x08

// Append is APPEND.
func (c *Context) Append(o AppendOptions) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	sel, err := c.FileSelection(o.Selection)
	if err != nil {
		return err
	}

	var (
		out     *rms.DCLFile
		outName = c.expandedName(o.Output)
		outRat  uint8
		worst   error

		// made says /NEW_VERSION has just made the output, so the open
		// that follows goes on with one file (rms.DCLAccess.Continued).
		made bool
	)

	// A host output is named by its path in double quotes, as it was
	// typed, not expanded as a VMS name (docs/planning/PHASE-157 -
	// normalized messages.md, D.3).
	if path := strings.Trim(o.Output, `"`); c.ContainerSession.HostPath(path) {
		outName = rms.QuoteHost(path)
	}

	// openExisting opens the output for appending; made is false when
	// it isn't there.
	openExisting := func() (bool, error) {
		loc, err := c.ContainerSession.LocateOutput(o.Output, false)
		if err != nil {
			// A device that isn't there is OPENOUT over RMS$_DEV
			// (testdata/msg157, O02).
			cond := c.ContainerSession.Condition(err, o.Output, "", true)

			return false, appendOpenOut(cond.Name, cond.Status, cond.STV)
		}

		f, err := c.ContainerSession.OpenDCLFile(loc, rms.DCLAccess{Append: true, Continued: made})

		// One another process has open, which an opener to write can't
		// share, is OPENOUT over RMS$_FLK (testdata/shr155's W1 to W3,
		// R1); any other failure is taken as no file there.
		var openErr *rms.DCLFileError
		if errors.As(err, &openErr) && openErr.Status == rmsFLK {
			return false, appendOpenOut(outName, rmsFLK, 0)
		}

		if err != nil {
			return false, nil
		}

		out, outName = f, f.Name
		if loc.Host {
			// A host file is named in double quotes (docs/planning/
			// PHASE-157 - normalized messages.md, D.3).
			outName = rms.QuoteHost(f.Name)
		}
		// A tape file's attributes are its labels', the file not looked
		// up again (a lookup moves the tape).
		var tape bool
		if _, outRat, tape = f.TapeRecordFormat(); !tape {
			_, outRat, _ = c.ContainerSession.RecordFormatOf(f.Name)
		}

		return true, nil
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

	for k, input := range inputs {
		if sel.Confirm.Quit() {
			break
		}

		question := func(name string) string { return "APPEND " + name + " to " + outName }

		// fromInput says this input is the process's input, SYS$INPUT,
		// whose lines the command reads; it is no file to look up.
		fromInput := c.InputStream != nil && c.InputStream(input)

		// take appends one input file, f, to the output.
		take := func(f rms.SearchedFile) error {
			if out == nil {
				there, err := openExisting()
				if err != nil {
					return err
				}

				if !there {
					if !o.NewVersion {
						// RMS$_FNF, or RMS$_DNF for a directory not
						// there (testdata/msg157, O02).
						cond := c.ContainerSession.Condition(&rms.NotFoundError{Spec: o.Output}, o.Output, "", false)

						return appendOpenOut(outName, cond.Status, cond.STV)
					}

					// /NEW_VERSION makes the output from the first file,
					// as COPY would, its attributes the file's (C.8, A03).
					if fromInput {
						return c.appendCreateFromInput(o, f, &outName)
					}

					made = true

					return c.appendCreate(o, f, &outName, openExisting)
				}
			}

			// Files whose carriage control differs are INCOMPAT: a
			// variable file and a VFC file with print control were
			// (testdata/sel139's A03, A06), a Stream_LF file and a
			// variable one, both carriage return, weren't (testdata/
			// rms200's C06); the record format alone isn't compared
			// (unconfirmed beyond those), nor "no spanned records".
			if f.Attributes&^ratNoSpan != outRat&^ratNoSpan {
				text := fmt.Sprintf("APPEND-W-INCOMPAT, %s (input) and %s (output) have incompatible attributes", f.Name, outName)
				c.Printf("%%%s\n", text)
				worst = vmserrors.InhibitMessage(vmserrors.ConditionError{Status: appendIncompatStatus, Text: text})
			}

			for i, r := range f.Records {
				c.recordYield(i)

				if sts := out.Put(r); sts&1 == 0 {
					return appendOutputError{vmserrors.ConditionError{Status: sts, Text: "APPEND-E-WRITEERR, error writing " + outName + "\n" + ConditionLine(sts)}}
				}
			}

			if o.Log {
				n := len(f.Records)
				c.Printf("%%APPEND-S-APPENDED, %s appended to %s (%d record%s)\n", f.Name, outName, n, plural(uint32(n)))
			}

			return nil
		}

		// APPEND SYS$INPUT file appends the process's input: in a
		// command procedure, the data lines after the command. The
		// lines are records with carriage-return carriage control, as
		// CREATE makes of them.
		var err error
		if fromInput {
			err = take(rms.SearchedFile{Name: appendInputName, Records: c.readInputRecords(), Attributes: ratCarriage})
		} else {
			err = c.ContainerSession.ReadSelectedFiles(input, sel, question, take)
		}

		if err == nil || rms.IsLeftOut(err) {
			continue
		}

		var outErr appendOutputError
		if errors.As(err, &outErr) {
			c.Printf("%%%s\n", outErr.Text)

			return vmserrors.InhibitMessage(outErr.ConditionError)
		}

		// An input not there ends the command: OPENIN, and each input
		// after it NOTCOPIED (C.8, A05).
		openIn := c.appendOpenIn(input, err)
		for _, rest := range inputs[k+1:] {
			c.Printf("%%APPEND-W-NOTCOPIED, %s not copied\n", c.expandedName(rest))
		}

		return openIn
	}

	return worst
}

// appendCreate makes APPEND/NEW_VERSION's output from f, the first file
// taken, by COPY, and opens it for the rest: with /LOG,
// "%APPEND-I-CREATED, out;1 created" and "%APPEND-S-COPIED, in copied to
// out;1 (n blocks)", as VMS 7.1 said them (C.8, A02).
func (c *Context) appendCreate(o AppendOptions, f rms.SearchedFile, outName *string, open func() (bool, error)) error {
	// A host file's name, input's or output's, is a path in double
	// quotes, which COPY takes without them, told it is the host's.
	in, out := strings.Trim(f.Name, `"`), strings.Trim(o.Output, `"`)
	s := c.ContainerSession

	results, err := s.Copy(in, s.HostPath(in), out, s.HostPath(out), rms.CopyOptions{})
	if err != nil || len(results) == 0 {
		cond := c.ContainerSession.Condition(&rms.NotFoundError{Spec: o.Output}, o.Output, "", false)

		return appendOpenOut(*outName, cond.Status, cond.STV)
	}

	r := results[0]

	// A copy to or from the host has no volume names nor blocks: its
	// output is named as COPY names it, and COPIED counts nothing, as
	// COPY/LOG's of a host file doesn't.
	dest, blocks := r.FullDest, fmt.Sprintf(" (%d block%s)", r.Blocks, plural(r.Blocks))
	if dest == "" {
		dest, blocks = r.ShownDest(), ""
	}

	if o.Log {
		c.Printf("%%APPEND-I-CREATED, %s created\n", dest)
		c.Printf("%%APPEND-S-COPIED, %s copied to %s%s\n", f.Name, dest, blocks)
	}

	*outName = dest

	if _, err := open(); err != nil {
		return err
	}

	return nil
}

// appendInputName is how APPEND names the process's input in its
// messages (govax's choice, unconfirmed, as COPY's is).
const appendInputName = "SYS$INPUT:"

// appendCreateFromInput is appendCreate for the process's input: APPEND
// /NEW_VERSION SYS$INPUT out, with no file out there, makes out from the
// lines read, f's records, as COPY SYS$INPUT out would.
func (c *Context) appendCreateFromInput(o AppendOptions, f rms.SearchedFile, outName *string) error {
	s := c.ContainerSession

	failure := func() error {
		cond := s.Condition(&rms.NotFoundError{Spec: o.Output}, o.Output, "", false)

		return appendOpenOut(*outName, cond.Status, cond.STV)
	}

	dest, err := s.LocateOutput(strings.Trim(o.Output, `"`), false)
	if err != nil {
		return failure()
	}

	results, err := s.CopyFromInput(dest, f.Records, rms.CopyOptions{})
	if err != nil || len(results) == 0 {
		return failure()
	}

	r := results[0]

	made := r.FullDest
	if made == "" {
		made = r.ShownDest()
	}

	if o.Log {
		n := len(f.Records)
		c.Printf("%%APPEND-I-CREATED, %s created\n", made)
		c.Printf("%%APPEND-S-COPIED, %s copied to %s (%d record%s)\n", f.Name, made, n, plural(uint32(n)))
	}

	*outName = made

	return nil
}

// appendOutputError marks an error of the output's, which ends APPEND.
type appendOutputError struct{ vmserrors.ConditionError }

// appendOpenOut is APPEND's OPENOUT for an output it couldn't open, over
// RMS's reason sts, with its secondary status stv: RMS$_FNF for one that
// isn't there, as VMS 7.1 said it (C.8, A01), RMS$_DNF or RMS$_DEV for a
// directory or device that isn't (testdata/msg157, O02), RMS$_FLK for one
// another process has open (testdata/shr155), the name expanded with no
// version.
func appendOpenOut(name string, sts, stv uint32) error {
	return appendOutputError{vmserrors.ConditionError{
		Status: appendOpenOutStatus, Text: fmt.Sprintf("APPEND-E-OPENOUT, error opening %s as output\n%s", name, StatusLines(sts, stv)),
	}}
}

// appendOpenIn is APPEND's OPENIN for an input that finds no file, over
// RMS's reason, as VMS 7.1 said it (C.8, A04).
func (c *Context) appendOpenIn(input string, err error) error {
	missing := c.ContainerSession.NotFound(input)
	if missing == nil {
		return FileFailure(err, input)
	}

	text := "APPEND-E-OPENIN, error opening " + missing.Name + " as input\n" + StatusLines(missing.Status, missing.STV)
	c.Printf("%%%s\n", text)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: appendOpenInStatus, Text: text})
}
