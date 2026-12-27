package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console PURGE command
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 7) — the
// operator-facing half of "trim old versions of a name down to a keep count".
// The actual work (glob-matching, the group-by-
// directory/PurgeVersions loop) already lives in the sibling internal/rms
// package's Session.Purge (internal/rms/purge.go, this same subtask); this
// file is a thin, console-specific layer on top of it, mirroring delete.go's
// own Context.Delete.
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.Purge(...) on a *Context value. Like Context.Delete, it tells
// Session.Purge's different failure modes apart via errors.As (rather than
// inspecting error text) so each is reported as the specific VMS status a
// real operator would see for that exact condition.

// Purge trims every name specText matches down to its keep most recent
// surviving versions, saying nothing unless log is set (showPurged) — see
// internal/rms.Session.Purge's own doc comment for exactly how specText is
// resolved, and why any version it carries is overridden rather than
// honored.
//
// Session.Purge's failures are told apart here so each is reported as the
// VMS status a real operator would actually see for that specific
// condition, rather than one generic error for all of them:
//
//   - specText matching no file, or naming a directory or a device that
//     isn't there, is SEARCHFAIL, as DELETE's is.
//   - An invalid /KEEP value (currently just zero) surfaces as an
//     *rms.InvalidLimitError and is reported as VMS 7.1 reports
//     PURGE/KEEP=0 (testdata/err113): PURGE-F-BADVALUE, a fatal error.
//   - Anything else (a malformed file specification, an unsupported multi-
//     device volume set, or a genuine I/O failure freeing storage) is
//     reported as CLI_BADFILESPEC, matching Context.Delete's own catch-all
//     bucket.
func (c *Context) Purge(specText string, keep uint16, log bool) error {
	return c.PurgeSelected(specText, keep, log, SelectionQualifiers{})
}

// PurgeSelected is Purge of the versions the file selection qualifiers,
// sel, choose; keep counts only those (rms.Session.PurgeSelected). With
// none selected nothing is purged, which /LOG reports as NOFILPURG. A
// time or UIC sel can't read ends the command before any file is
// looked for.
func (c *Context) PurgeSelected(specText string, keep uint16, log bool, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	// With /CONFIRM, each version's line comes as it is deleted, before
	// the question about the next.
	if log && selection.Confirm != nil {
		selection.Confirm.Acted = func(result any) { c.showPurgedFile(result.(rms.DeletedFile)) }
	}

	purged, err := c.ContainerSession.PurgeSelected(specText, keep, selection)

	// Versions the process's protection kept it from deleting are passed
	// over, the others purged, and each is FILNOTPUR over RMS$_PRV after
	// them, as VMS 7.1 said it (docs/planning/PHASE-93 - file
	// protection.md, A.4):
	//
	//	%PURGE-W-FILNOTPUR, error deleting DUA1:[A]B.DAT;1
	//	-RMS-E-PRV, insufficient privilege or file protection violation
	var notDeleted *rms.NotDeletedError
	if errors.As(err, &notDeleted) {
		c.showPurged(purged, log, selection.Confirm.Reports())

		return notDeletedFailure("PURGE-W-FILNOTPUR", notDeleted, purgeFilNotPur)
	}

	if err != nil {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return lnmErr
		}

		// A name that matches no file, in a directory or on a device that
		// isn't there too, is SEARCHFAIL, as VMS 7.1's PURGE said it
		// (testdata/msg157's F06 and W01): the name with ";*" for a file
		// not found, with ";" for the others.
		var (
			notMounted *rms.NotMountedError
			notFound   *rms.NotFoundError
		)

		if errors.As(err, &notMounted) || errors.As(err, &notFound) {
			missing := c.ContainerSession.NotFound(specText)

			name := missing.Name
			if missing.Status == rmsFileNotFound && strings.HasSuffix(name, ";") {
				name += "*"
			}

			text := "PURGE-W-SEARCHFAIL, error searching for " + name + "\n" + StatusLines(missing.Status, missing.STV)

			return vmserrors.ConditionError{Status: purgeSearchFail | stsInhibitMsg, Text: text}
		}

		var badLimit *rms.InvalidLimitError
		if errors.As(err, &badLimit) {
			return vmserrors.ConditionError{
				Status: purgeBadValue | stsInhibitMsg,
				Text:   fmt.Sprintf("PURGE-F-BADVALUE, '%d' is an invalid keyword value", badLimit.Limit),
			}
		}

		if _, denied := rms.IsDenied(err); denied {
			text := "PURGE-W-SEARCHFAIL, error searching for " + c.expandedName(specText) + "\n" + ConditionLine(rmsPRV)

			return vmserrors.ConditionError{Status: purgeSearchFail | stsInhibitMsg, Text: text}
		}

		// A specification RMS can't parse: SEARCHFAIL over its status, as
		// DELETE's (unconfirmed for PURGE).
		var bad *rms.NameError
		if errors.As(err, &bad) {
			text := "PURGE-W-SEARCHFAIL, error searching for " + strings.ToUpper(bad.Spec) + "\n" + ConditionLine(bad.Status)

			return vmserrors.ConditionError{Status: purgeSearchFail | stsInhibitMsg, Text: text}
		}

		return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, specText)
	}

	c.showPurged(purged, log, selection.Confirm.Reports())

	return nil
}

// purgeFacility is PURGE's facility number, 148, one after DELETE's: VMS
// 7.1's PURGE/KEEP=0 was %X10941114 (testdata/err113).
const purgeFacility = 148

// purgeFilNotPur and purgeSearchFail are PURGE's FILNOTPUR and SEARCHFAIL
// condition values, warnings, and purgeBadValue its BADVALUE, fatal, as
// VMS 7.1's PURGE/KEEP=0 was. FILNOTPUR is in DELETE's facility, 147, as
// VMS 7.1's PURGE of a version another process had open left it
// (%X10931230, testdata/shr155's U1), and so is SEARCHFAIL
// (%X10931238, testdata/msg157's F06).
var (
	purgeFilNotPur  = (purgeFacility-1)<<16 | vmsdef.LibrarySymbols["SHR$_FILNOTPUR"]
	purgeSearchFail = (purgeFacility-1)<<16 | vmsdef.LibrarySymbols["SHR$_SEARCHFAIL"]
	purgeBadValue   = purgeFacility<<16 | vmsdef.LibrarySymbols["SHR$_BADVALUE"] | 4
)

// showPurged writes what PURGE says of the files it purged, as VMS 7.1's
// PURGE does (seen by the author on the simh VAX, 2026-11-22): nothing
// without log, whatever it deleted; with log, each file with its blocks and a
// total when there is more than one, or NOFILPURG when there were none.
// shown says each file's line was shown as it was deleted (/CONFIRM).
func (c *Context) showPurged(purged []rms.DeletedFile, log, shown bool) {
	var blocks uint32

	if !log {
		return
	}

	if len(purged) == 0 {
		c.Printf("%%PURGE-I-NOFILPURG, no files purged\n")

		return
	}

	for _, d := range purged {
		if !shown {
			c.showPurgedFile(d)
		}

		blocks += d.Blocks
	}

	if len(purged) > 1 {
		c.Printf("%%PURGE-I-TOTAL, %d files deleted (%d block%s)\n", len(purged), blocks, plural(blocks))
	}
}

// showPurgedFile is PURGE/LOG's line for one version deleted.
func (c *Context) showPurgedFile(d rms.DeletedFile) {
	c.Printf("%%PURGE-I-FILPURG, %s deleted (%d block%s)\n", d.Full, d.Blocks, plural(d.Blocks))
}
