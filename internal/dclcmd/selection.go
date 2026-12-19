package dclcmd

import (
	"github.com/tucats/govax/internal/vmsdef"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// The file selection qualifiers, as a command hands them to its handler
// (docs/planning/PHASE-139 - file selection qualifiers.md). Each command
// that takes them carries a SelectionQualifiers in its options; its
// handler calls FileSelection to read them before it looks at any file,
// and passes the rms.FileSelection to the RMS search that finds the
// files. The rules for which file is selected are rms's (FileSelection's
// Selects), the same for every command.

// SelectionQualifiers are the file selection qualifiers as the command
// gave them. The zero value selects every file.
type SelectionQualifiers struct {
	// Exclude are /EXCLUDE's file specifications.
	Exclude []string

	// Since and Before are /SINCE's and /BEFORE's times as given (an
	// absolute time, a combination with a delta, or one of BOOT, LOGIN,
	// TODAY, TOMORROW, YESTERDAY), "" when not given.
	Since, Before string

	// Date is the date they test: /CREATED, /MODIFIED, /EXPIRED, or
	// /BACKUP, or the command's default when none is given.
	Date rms.DateKind

	// ByOwner is /BY_OWNER's UIC: nil when it isn't given, "" for the
	// process's own.
	ByOwner *string

	// Confirm is /CONFIRM: each file selected is asked about, at the
	// terminal (AskConfirm), before the command acts on it (confirm.go).
	Confirm bool

	// Erase is DELETE's and PURGE's /ERASE, which chooses no files but
	// rides with the qualifiers that do: each file deleted has its blocks
	// erased (rms.FileSelection's Erase).
	Erase bool
}

// FileSelection reads the qualifiers' values: the times through
// ParseTime, the UIC by security.ParseUICPattern's forms with the
// process's identifiers. A time that isn't one is CLI-W-IVATIME, an
// owner that isn't one CLI-F-NOSUCHID, and an /EXCLUDE with a device
// CLI-F-INVQUAVAL.
func (c *Context) FileSelection(q SelectionQualifiers) (rms.FileSelection, error) {
	sel := rms.FileSelection{Date: q.Date, Erase: q.Erase}

	if q.Confirm {
		sel.Confirm = c.confirmer()
	}

	var base []string
	if c.ContainerSession != nil {
		base = c.ContainerSession.Default.Dirs
	}

	for _, text := range q.Exclude {
		// A device (or a logical name, which may be one) can't be
		// given: VMS 7.1's CLI-F-INVQUAVAL (testdata/sel139's D42, D43).
		if dev, _, ok := strings.Cut(text, ":"); ok && !strings.ContainsAny(dev, "[<") {
			return sel, Condition(vmsdef.CLIInvQuaVal, strings.ToUpper(text), "EXCLUDE")
		}

		sel.Exclude = append(sel.Exclude, rms.ParseNamePatternIn(text, base))
	}

	// An owner that isn't one is CLI-F-NOSUCHID, whatever is wrong with
	// it (testdata/sel139's D54, [GARBAGE], and D55, an unknown name).
	if q.ByOwner != nil {
		p, err := parseUICPattern(*q.ByOwner, c.processUIC(), c.identifierLookup())
		if err != nil {
			return sel, Condition(vmsdef.CLINoSuchID)
		}

		sel.Owner = &p
	}

	for _, t := range []struct {
		text string
		to   *uint64
	}{{q.Since, &sel.Since}, {q.Before, &sel.Before}} {
		if t.text == "" {
			continue
		}

		// A time that isn't one is IVATIME with the time as its segment,
		// as VMS 7.1 showed it (testdata/sel139's D52, D53).
		v, ok := c.parseTime(t.text)
		if !ok {
			return sel, vmserrors.NewSegment(vmserrors.CLI_IVATIME, strings.ToUpper(t.text))
		}

		*t.to = v
	}

	return sel, nil
}

// parseTime reads a DCL time, through the Context's ParseTime.
func (c *Context) parseTime(text string) (uint64, bool) {
	if c.ParseTime == nil {
		return 0, false
	}

	return c.ParseTime(text)
}

// parseUICPattern reads /BY_OWNER's value: a UIC in any of
// security.ParseUICPattern's forms, either part "*", its names looked up
// with lookup; "" is the process's own (own).
func parseUICPattern(text string, own uint32, lookup security.IdentifierLookup) (rms.OwnerPattern, error) {
	if strings.TrimSpace(text) == "" {
		return rms.OwnerPattern{Group: uint16(own >> 16), Member: uint16(own)}, nil
	}

	uic, err := security.ParseUICPattern(text, lookup)
	if err != nil {
		return rms.OwnerPattern{}, err
	}

	// A wild part's number means nothing; it's left 0.
	p := rms.OwnerPattern{AnyGroup: uic.Group() == security.WildGroup, AnyMember: uic.Member() == security.WildMember}

	if !p.AnyGroup {
		p.Group = uint16(uic.Group())
	}

	if !p.AnyMember {
		p.Member = uint16(uic.Member())
	}

	return p, nil
}

// Condition is the condition value code, with its message's arguments, as
// a command signals it: its message (vmsdef.FormatMessage), and the value
// DCL makes $STATUS.
func Condition(code uint32, args ...any) vmserrors.ConditionError {
	return vmserrors.ConditionError{Status: code, Text: vmsdef.FormatMessage(code, args...)}
}
