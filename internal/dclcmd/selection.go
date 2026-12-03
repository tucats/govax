package dclcmd

import (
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
}

// FileSelection reads the qualifiers' values: the times through
// ParseTime, the UIC by security.ParseUICPattern's forms with the
// process's identifiers. A time that isn't one is CLI-E-IVATIME, a UIC
// that isn't one the condition its error names (uicStatus).
func (c *Context) FileSelection(q SelectionQualifiers) (rms.FileSelection, error) {
	sel := rms.FileSelection{Date: q.Date}

	if q.Confirm {
		sel.Confirm = c.confirmer()
	}

	for _, text := range q.Exclude {
		sel.Exclude = append(sel.Exclude, rms.ParseNamePattern(text))
	}

	if q.ByOwner != nil {
		p, err := parseUICPattern(*q.ByOwner, c.processUIC(), c.identifierLookup())
		if err != nil {
			status := uicStatus(err)

			return sel, vmserrors.ConditionError{Status: status, Text: strings.TrimPrefix(ConditionLine(status), "-")}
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

		v, ok := c.parseTime(t.text)
		if !ok {
			return sel, vmserrors.New(vmserrors.CLI_IVATIME)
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
