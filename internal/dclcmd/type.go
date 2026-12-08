package dclcmd

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// TYPE's condition values for a file it couldn't open or find, both
// warnings: the shared messages SHR$_OPENIN and SHR$_SEARCHFAIL in
// TYPE's facility, 149 (VMS 7.3's TYPE of a missing file gave
// %X10951238, its SEARCHFAIL, in testdata/dcl50's round 1).
var (
	typeOpenIn     = 149<<16 | vmsdef.LibrarySymbols["SHR$_OPENIN"]
	typeSearchFail = 149<<16 | vmsdef.LibrarySymbols["SHR$_SEARCHFAIL"]
)

// This file implements the console TYPE command (docs/planning/PHASE-23.md,
// subtask 8) — the operator-facing half of "write one file's content to
// the console". The actual work (glob-matching, the exactly-one-match
// rule, record-format-aware text rendering) already lives in the sibling
// internal/rms package's Session.Type (internal/rms/type.go, this same
// subtask); this file is a thin, console-specific layer on top of it,
// mirroring directory.go's own Context.Directory ("rms computes, console
// prints").
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.Type(...) on a *Context value. Like Context.Delete, it tells
// Session.Type's different failure modes apart via errors.As (rather than
// inspecting error text) so each is reported as the specific VMS status a
// real operator would see for that exact condition.

// Type prints specText's resolved file's entire content as text to the
// console's output stream — see internal/rms.Session.Type's own doc
// comment for exactly how specText is resolved, and why it must match
// exactly one file.
//
// Session.Type's failures are told apart here so each is reported as the
// VMS status a real operator would actually see for that specific
// condition, rather than one generic error for all of them:
//
//   - specText naming a device with nothing currently mounted on it
//     surfaces as an *rms.NotMountedError and is reported as
//     SS_DEVNOTMOUNT, matching Context.Delete's own translation for the
//     same underlying condition.
//   - specText matching no file at all surfaces as an
//     *rms.NotFoundError (or, for a host file, fs.ErrNotExist) and is
//     reported as VMS 7.3's TYPE reported it (testdata/dcl50's round 1):
//     SEARCHFAIL with the name expanded, then RMS's status, RMS$_FNF
//     (RMS$_DNF for a directory that isn't there).
//   - specText matching more than one file surfaces as an
//     *rms.AmbiguousError and is reported as CLI_AMBIGUOUS, the same
//     status internal/dcl's own verb/qualifier ambiguity already
//     uses.
//   - Anything else (a malformed file specification, or a genuine failure
//     reading the file's own record data) is reported as CLI_BADFILESPEC,
//     matching Context.Delete/Context.Directory's own catch-all bucket.
//
// With paged (TYPE/PAGE), the text is shown a screenful at a time, as
// Context.Page shows it (page.go).
//
// Where specText is, on the host or on a mounted volume, follows
// rms.Session.Locate's rules (a host path, or a bare name when the default
// directory isn't on a volume, is a host file); host (/HOST) makes it a
// host file whatever it looks like. A host file's lines are typed as they
// are, each ending in LF (a CR before it dropped). A host file that
// doesn't exist is SEARCHFAIL, as a volume file is.
//
// SYS$INPUT, or a logical name that translates to it, is the process's
// input, typed a line at a time (typeInput): in a command procedure, the
// data lines after the command. A logical name DCL's OPEN defined types
// the file it opened, from where READ has got to (typeOpenFile). Neither
// applies with host.
func (c *Context) Type(specText string, host, paged bool) error {
	return c.TypeSelected(specText, host, paged, SelectionQualifiers{})
}

// TypeSelected is Type of the files the file selection qualifiers, sel,
// choose among those specText finds; nothing selected says nothing, as
// VMS 7.1's TYPE (testdata/sel139's T02, T03). A time or UIC sel can't
// read ends the command before any file is looked for.
func (c *Context) TypeSelected(specText string, host, paged bool, sel SelectionQualifiers) error {
	return c.TypeList([]string{specText}, host, paged, sel)
}

// TypeList is TypeSelected of each of specs, a list, each element taking
// the defaults the one before it gives (rms.ListElements; a host file's
// none), as VMS 7.1's TYPE read "SEL$W:A1.TXT;1,B1.TXT;1"
// (testdata/sel139's T06). An element that fails has its message shown
// and the next is typed; the last one's failure is the command's, as
// DELETE's is. /CONFIRM's ALL and QUIT hold across the list.
func (c *Context) TypeList(specs []string, host, paged bool, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	if !host && len(specs) > 1 {
		specs = c.ContainerSession.ListElements(specs)
	}

	var shown error

	for i, spec := range specs {
		if selection.Confirm.Quit() {
			break
		}

		err := c.typeOne(spec, host, paged, selection, len(specs) > 1)
		if err == nil {
			continue
		}

		if i == len(specs)-1 {
			return err
		}

		if !vmserrors.MessageInhibited(err) {
			c.Printf("%%%s\n", err.Error())
		}

		shown = err
	}

	return vmserrors.InhibitMessage(shown)
}

// typeDefaultType is the type TYPE gives a name that has none.
const typeDefaultType = "LIS"

// typeOne is TYPE of one specification, its selection read; headed for
// an element of a list (rms.Session.TypeHeaded).
func (c *Context) typeOne(specText string, host, paged bool, selection rms.FileSelection, headed bool) error {
	if !host {
		if handled, err := c.TypeDCL(specText); handled {
			return err
		}
	}

	loc, err := c.ContainerSession.Locate(specText, host)
	if err != nil {
		return c.typeFailure(err, specText, loc)
	}

	// A name with no type is a .LIS file, as VMS's TYPE has it (DCL
	// Dictionary, TYPE; docs/planning/PHASE-154 - native TYPE.md, D.14):
	// a host file too, unless one is there under the name as given
	// (rms.FileLocation.WithDefaultType). TYPE.EXE also takes
	// TYPE$DEFAULT_FILESPEC's default; this handler, the fallback, only
	// .LIS.
	if loc.Host {
		loc = loc.WithDefaultType(typeDefaultType)
	} else {
		specText = c.ContainerSession.DefaultTypeLocation(rms.FileLocation{Name: specText}, typeDefaultType).Name
	}

	// With /CONFIRM, each file's text is shown as it is read, before
	// the question about the next, and not paged.
	if selection.Confirm != nil {
		selection.Confirm.Acted = func(result any) { c.Printf("%s", result.(string)) }
	}

	var text string

	if loc.Host {
		text, err = c.typeHostFile(loc, selection)
	} else {
		text, err = c.ContainerSession.TypeHeaded(specText, selection, headed)
	}

	if err != nil {
		return c.typeFailure(err, specText, loc)
	}

	if selection.Confirm.Reports() {
		return nil
	}

	if paged {
		c.Page(text)

		return nil
	}

	c.Printf("%s", text)

	return nil
}

// typeHostFile reads the host file at loc as text lines and returns them
// joined, each ending in LF. A file sel doesn't select is one not found
// (rms.HostSelectFile: its date and owner).
func (c *Context) typeHostFile(loc rms.FileLocation, sel rms.FileSelection) (string, error) {
	if !sel.Empty() {
		a, err := c.ContainerSession.HostStat(loc.Name)
		if err != nil {
			return "", err
		}

		if !sel.Selects(rms.HostSelectFile(a, c.processUIC())) {
			return "", fs.ErrNotExist
		}
	}

	if !sel.Confirm.Confirm("TYPE " + loc.Name) {
		return "", nil
	}

	// A directory can't be typed: HFS$_ISDIR, as TYPE.EXE's HFS$OPEN
	// says it (docs/planning/PHASE-156 - host file system library.md,
	// subtask 5).
	if a, err := c.ContainerSession.HostStat(loc.Name); err == nil && a.Directory {
		return "", &hfs.Error{Op: "open", Path: loc.Name, Status: vmsdef.HFSIsDir}
	}

	// TYPE shares the file with every other opener, as TYPE.EXE's
	// HFS$OPEN does, and as it shares a volume file: a program writing it
	// that shares nothing keeps it out (RMS$_FLK).
	records, _, err := c.ContainerSession.ReadRecordFileWith(loc, rms.TextRecords, rms.ShareAll)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	for _, r := range records {
		b.Write(r)
		b.WriteByte('\n')
	}

	if sel.Confirm.Reports() {
		sel.Confirm.Acted(b.String())
	}

	return b.String(), nil
}

// typeFailure turns an error from finding or reading TYPE's file into the
// VMS status a real operator would see for that specific condition (see
// Type's doc comment); everything but a locked or missing file is
// FileFailure's. loc is where the file was looked for.
func (c *Context) typeFailure(err error, specText string, loc rms.FileLocation) error {
	var notFound *rms.NotFoundError

	// Files found that the selection left out every one of: nothing
	// typed, nothing said (VMS 7.1, testdata/sel139's T02).
	if rms.IsLeftOut(err) {
		return nil
	}

	var hostErr *hfs.Error

	switch {
	case loc.Host && errors.Is(err, fs.ErrNotExist):
		return typeMissing(loc.Name, vmsdef.Symbols["RMS$_FNF"], 0)
	case loc.Host && errors.As(err, &hostErr):
		return TypeOpenFailure(loc.Name, hostErr.Status)
	case !loc.Host && errors.As(err, &notFound):
		missing := c.ContainerSession.NotFound(specText)

		return typeMissing(missing.Name, missing.Status, missing.STV)
	}

	// The file another opener keeps readers out of: TYPE's message
	// for it, as VMS 7.3 showed it (testdata/dcl50's F9), with the
	// condition value TYPE's image signals, its message shown.
	var locked *rms.LockedError
	if errors.As(err, &locked) {
		return TypeOpenFailure(locked.Name, vmsdef.Symbols["RMS$_FLK"])
	}

	// A file or directory the process's protection refused: VMS 7.1's
	// TYPE said OPENIN for the file, SEARCHFAIL for a directory it may
	// not search, each over RMS$_PRV (docs/planning/PHASE-93 - file
	// protection.md, A.4).
	if denied, ok := rms.IsDenied(err); ok && denied != nil {
		if denied.Search {
			return typeMissing(c.expandedName(specText), vmsdef.Symbols["RMS$_PRV"], 0)
		}

		return TypeOpenFailure(denied.Name, vmsdef.Symbols["RMS$_PRV"])
	}

	var bad *rms.NameError
	if errors.As(err, &bad) {
		return typeMissing(strings.ToUpper(bad.Spec), bad.Status, 0)
	}

	return FileFailure(err, specText)
}

// TypeOpenFailure is TYPE's message for a file it found and couldn't open,
// name as TYPE names it, sts RMS's status: OPENIN, then RMS's message, with
// the condition value TYPE's image signals, its message shown.
func TypeOpenFailure(name string, sts uint32) error {
	return vmserrors.ConditionError{
		Status: typeOpenIn | stsInhibitMsg,
		Text:   "TYPE-W-OPENIN, error opening " + name + " as input\n" + ConditionLine(sts),
	}
}

// typeMissing is TYPE's message for a file name that found no file,
// name, as VMS 7.3 showed it: SEARCHFAIL, then RMS's status, then its
// secondary status, if any, the condition value marked shown.
//
//	%TYPE-W-SEARCHFAIL, error searching for DUA1:[000000]NOSUCH.TXT;
//	-RMS-E-FNF, file not found
func typeMissing(name string, status, stv uint32) error {
	text := "TYPE-W-SEARCHFAIL, error searching for " + name + "\n" + ConditionLine(status)
	if stv != 0 {
		text += "\n" + ConditionLine(stv)
	}

	return vmserrors.ConditionError{Status: typeSearchFail | stsInhibitMsg, Text: text}
}
