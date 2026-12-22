package dclcmd

import (
	"errors"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// SET FILE/REMOVE and SET FILE/ENTER (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 19), as the DCL Dictionary gives them:
// /REMOVE takes away the directory entry each file was found by, the
// file left; /ENTER=alias gives the file another name (rms's
// fileentry.go). The /LOG messages and the failures' are govax's, their
// texts and numbers (unconfirmed: the probe used /REMOVE without /LOG).

// SET FILE/REMOVE's and /ENTER's messages.
var (
	setRemoved  = setStatus("", 150, 3)
	setEntered  = setStatus("", 151, 3)
	setRemErr   = setStatus("", 152, 2)
	setEnterErr = setStatus("", 153, 2)
)

// changeEntry is SET FILE/REMOVE's or /ENTER's change to the file o.
func (c *Context) changeEntry(ch *securityChange, report *securityReport, o *rms.SecurityObject) {
	if ch.opts.Remove {
		if err := o.RemoveEntry(); err != nil {
			report.message(setRemErr, "SET-E-REMERR, error removing "+o.Name, entryCause(err))

			return
		}

		if ch.opts.Log {
			report.message(setRemoved, "SET-I-REMOVED, "+o.Name+" removed")
		}

		return
	}

	entered, err := c.ContainerSession.EnterAlias(o, ch.opts.Enter)
	if err != nil {
		report.message(setEnterErr, "SET-E-ENTERERR, error entering "+o.Name, entryCause(err))

		return
	}

	if ch.opts.Log {
		report.message(setEntered, "SET-I-ENTERED, "+o.Name+" entered as "+entered)
	}
}

// entryCause is the condition under an entry's failure.
func entryCause(err error) uint32 {
	var fileErr *rms.DCLFileError

	switch {
	case errors.As(err, &fileErr):
		return fileErr.Status
	case errors.Is(err, rms.ErrACPDuplicate):
		return vmsdef.Symbols["SS$_DUPFILENAME"]
	case errors.Is(err, rms.ErrACPWriteLocked):
		return vmsdef.Symbols["SS$_WRITLCK"]
	case errors.Is(err, rms.ErrSameVolume):
		return vmsdef.Symbols["RMS$_DEV"]
	case errors.Is(err, rms.ErrACPNoSuchFile):
		return vmsdef.Symbols["SS$_NOSUCHFILE"]
	}

	return ssNOPRIV
}
