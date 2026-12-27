package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console DELETE command
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 6) — the
// operator-facing half of "reclaim a file's storage and remove its directory
// entry". The actual work (glob-matching, the required-version check, the
// DeleteFile/bitmap-flush loop) already lives in the sibling internal/rms
// package's Session.Delete (internal/rms/
// delete.go, this same subtask); this file is a thin, console-specific
// layer on top of it, mirroring directory.go's own Context.Directory.
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.Delete(...) on a *Context value. Like Context.Directory, it tells
// Session.Delete's different failure modes apart via errors.As (rather than
// inspecting error text) so each is reported as the specific VMS status a
// real operator would see for that exact condition.

// deleteSearchFail is DELETE's SEARCHFAIL condition value, a warning:
// the shared message SHR$_SEARCHFAIL in DELETE's facility, 147 (VMS 7.1's
// DELVER was %X1093120A, testdata/err113).
var deleteSearchFail = 147<<16 | vmsdef.LibrarySymbols["SHR$_SEARCHFAIL"]

// Delete removes the files each of specs names: DCL's DELETE, whose
// parameter is a list of file specifications separated by commas or plus
// signs (DCL Dictionary, DELETE; the grammar splits the commas, and the
// plus signs are split here). Each element after the first takes the
// defaults the one before it supplies (see internal/rms.Session.DeleteList),
// and each must give a version: a number, *, or the latest, written ;0 or
// as a semicolon alone ("FOO.TXT;").
//
// As VMS's DELETE, it says nothing of a file it deletes unless log is set
// (/LOG), when each gets
//
//	%DELETE-I-FILDEL, DUA0:[WORK]X.DAT;1 deleted (3 blocks)
//
// its blocks being those it had allocated (unconfirmed against VMS:
// allocated, not used).
//
// An element that fails has its message shown and the next is tried. The
// last element's failure is the command's error, shown by DCL as any
// command's; an earlier one's is shown here, and the last such is the
// command's error, already shown, when the elements after it succeed
// (unconfirmed against VMS: which failure's status DELETE leaves).
func (c *Context) Delete(specs []string, log bool) error {
	return c.DeleteSelected(specs, log, SelectionQualifiers{})
}

// DeleteSelected is Delete of the files the file selection qualifiers,
// sel, choose among those each element finds. An element with nothing
// selected says nothing, as VMS 7.1's DELETE (testdata/sel139's X02); one
// with nothing found is still SEARCHFAIL. A time or UIC sel can't read
// ends the command before any file is deleted.
func (c *Context) DeleteSelected(specs []string, log bool, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	var elements []string

	for _, spec := range specs {
		elements = append(elements, strings.Split(spec, "+")...)
	}

	var (
		shown  error
		count  int
		blocks uint32
	)

	// More than one file deleted ends with a total (VMS 7.1: testdata/lnm91).
	defer func() {
		if log && count > 1 {
			c.Printf("%%DELETE-I-TOTAL, %d files deleted (%d block%s)\n", count, blocks, plural(blocks))
		}
	}()

	logDeleted := func(d rms.DeletedFile) {
		c.Printf("%%DELETE-I-FILDEL, %s deleted (%d block%s)\n", d.Full, d.Blocks, plural(d.Blocks))

		count++
		blocks += d.Blocks
	}

	// With /CONFIRM, each file's line comes as it is deleted, before the
	// question about the next.
	if log && selection.Confirm != nil {
		selection.Confirm.Acted = func(result any) { logDeleted(result.(rms.DeletedFile)) }
	}

	results := c.ContainerSession.DeleteList(elements, selection)
	for i, r := range results {
		if log && !selection.Confirm.Reports() {
			for _, d := range r.Deleted {
				logDeleted(d)
			}
		}

		// Files found that the selection left out every one of: nothing
		// said (VMS 7.1, testdata/sel139's X02, X12).
		if r.Err == nil || rms.IsLeftOut(r.Err) {
			continue
		}

		err := c.deleteFailure(r.Spec, r.Err)
		if i == len(results)-1 {
			return err
		}

		c.Printf("%%%s\n", err.Error())
		shown = err
	}

	return vmserrors.InhibitMessage(shown)
}

// deleteFailure is the error DELETE reports for specText's failure, err,
// from internal/rms.Session.Delete. Its failures are told apart so each is
// reported as the VMS status a real operator would actually see for that
// specific condition, rather than one generic error for all of them:
//
//   - specText naming a device with no volume surfaces as an
//     *rms.NotMountedError and is reported as one matching no file is,
//     SEARCHFAIL, over RMS$_DEV (RMS$_DNR for a device the system has).
//   - specText with no version surfaces as an *rms.VersionRequiredError
//     and is reported as VMS's DELETE-E-DELVER.
//   - specText matching no file at all surfaces as an *rms.NotFoundError
//     and is reported as VMS 7.3's DELETE reported it (testdata/dcl50's
//     rounds 4 and 6): SEARCHFAIL with the name expanded, then RMS$_FNF
//     (RMS$_DNF for a directory that isn't there), a warning.
//   - Anything else (a malformed file specification, an unsupported multi-
//     device volume set, or a genuine I/O failure freeing storage) is
//     reported as CLI_BADFILESPEC, matching Context.Directory's own
//     catch-all bucket.
func (c *Context) deleteFailure(specText string, err error) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	// A host name: DELETE deletes volume files only (hostNameCondition).
	if cond, ok := c.hostNameCondition(specText); ok {
		text := "DELETE-W-SEARCHFAIL, error searching for " + cond.Name + "\n" + conditionLines(cond)

		return vmserrors.ConditionError{Status: deleteSearchFail | stsInhibitMsg, Text: text}
	}

	// A name with no version at all is VMS's DELVER, an error, worded as
	// VMS 7.3's DELETE words it ("DELETE FOO.TXT;" is the highest version).
	var versionRequired *rms.VersionRequiredError
	if errors.As(err, &versionRequired) {
		return vmserrors.ConditionError{Status: deleteDelVer | stsInhibitMsg, Text: "DELETE-E-DELVER, explicit version number or wild card required"}
	}

	// A file not found, or a device with no volume (RMS$_DEV, RMS$_DNR:
	// rms.Session.NotFound), is SEARCHFAIL, the name's empty version
	// shown as VMS 7.1's DELETE showed it, ";" (testdata/msg157's F05).
	// DCL hands DELETE an empty version as 0, so ";0" typed is shown so
	// too (unconfirmed).
	var (
		notFound   *rms.NotFoundError
		notMounted *rms.NotMountedError
	)

	if errors.As(err, &notFound) || errors.As(err, &notMounted) {
		missing := c.ContainerSession.NotFound(specText)

		name := missing.Name
		if strings.HasSuffix(name, ";0") {
			name = strings.TrimSuffix(name, "0")
		}

		text := "DELETE-W-SEARCHFAIL, error searching for " + name + "\n" + StatusLines(missing.Status, missing.STV)

		return vmserrors.ConditionError{Status: deleteSearchFail | stsInhibitMsg, Text: text}
	}

	// Files the process's protection kept it from deleting, each as VMS
	// 7.1 said it (docs/planning/PHASE-93 - file protection.md, A.4):
	//
	//	%DELETE-W-FILNOTDEL, error deleting DUA1:[A]B.DAT;1
	//	-RMS-E-PRV, insufficient privilege or file protection violation
	var notDeleted *rms.NotDeletedError
	if errors.As(err, &notDeleted) {
		return notDeletedFailure("DELETE-W-FILNOTDEL", notDeleted, deleteFilNotDel)
	}

	// A directory it may not search: SEARCHFAIL, as for one that isn't
	// there (unconfirmed: the probe didn't delete in one).
	if _, denied := rms.IsDenied(err); denied {
		text := "DELETE-W-SEARCHFAIL, error searching for " + c.expandedName(specText) + "\n" + ConditionLine(rmsPRV)

		return vmserrors.ConditionError{Status: deleteSearchFail | stsInhibitMsg, Text: text}
	}

	var bad *rms.NameError
	if errors.As(err, &bad) {
		text := "DELETE-W-SEARCHFAIL, error searching for " + strings.ToUpper(bad.Spec) + "\n" + ConditionLine(bad.Status)

		return vmserrors.ConditionError{Status: deleteSearchFail | stsInhibitMsg, Text: text}
	}

	return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, specText)
}

// plural is "s" unless n is 1.
func plural[T ~int | ~uint32](n T) string {
	if n == 1 {
		return ""
	}

	return "s"
}

// deleteFilNotDel is DELETE's FILNOTDEL condition value, a warning, in
// the facility of its SEARCHFAIL.
var deleteFilNotDel = deleteSearchFail&^0xFFFF | vmsdef.LibrarySymbols["SHR$_FILNOTDEL"]

// deleteDelVer is DELETE's DELVER condition value, an error (the shared
// message SHR$_DELVER, a warning, raised to E as VMS shows it; Phase 113,
// subtask 11, from the author's VMS session).
var deleteDelVer = deleteSearchFail&^0xFFFF | vmsdef.LibrarySymbols["SHR$_DELVER"]&^7 | 2

// notDeletedFailure is one message for each file a DELETE or PURGE passed
// over (notDeleted's Names), what being "DELETE-W-FILNOTDEL" or
// "PURGE-W-FILNOTPUR", each over RMS$_PRV, or RMS$_FLK for one another
// process has open to write; status is the command's.
func notDeletedFailure(what string, notDeleted *rms.NotDeletedError, status uint32) error {
	lines := make([]string, 0, 2*len(notDeleted.Names))

	for i, name := range notDeleted.Names {
		line := what + ", error deleting " + name
		if i > 0 {
			line = "%" + line
		}

		// One another process has open to write is over RMS$_FLK, as VMS
		// 7.1 said it (testdata/shr155's W1, W2, U1).
		reason := rmsPRV

		switch {
		case notDeleted.Reason != 0:
			reason = notDeleted.Reason
		case notDeleted.Locked[name]:
			reason = rmsFLK
		}

		lines = append(lines, line, ConditionLine(reason))
	}

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: strings.Join(lines, "\n")}
}
