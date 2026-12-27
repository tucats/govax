package dclcmd

import (
	"errors"
	"os"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console SET DEFAULT/SHOW DEFAULT commands
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 3) — the
// operator-facing half of "remember a current default device/directory so a
// later DIRECTORY/DELETE/PURGE/COPY/
// TYPE command's partial file spec can be filled in from it". The actual
// state and file-specification parsing already live in the sibling
// internal/rms package's Session (session.go); this file is a thin,
// console-specific layer on top of it, mirroring mount.go's own Mount/
// Dismount wrappers around internal/rms.MountTable.
//
// # A note for a reader new to Go
//
// Both methods below have the receiver "(c *Context)", meaning they're
// called as c.SetDefault(...)/c.ShowDefault() on a *Context value — see
// context.go's Context type for what state they read and write
// (c.ContainerSession). Returning a plain "error" (Go's built-in error
// interface) is this whole codebase's convention for "something went
// wrong, describe it to the caller"; internal/vmserrors.VMSError (what
// vmserrors.New/vmserrors.Wrap actually construct) implements that
// interface, so it can be returned here exactly like any other error.

// SetDefault establishes text as the operator's new current default
// device/directory (internal/rms.Session.SetDefault's own doc comment
// explains the parsing/inheritance rules in full). A malformed file
// specification is translated from internal/rms's plain Go error into the
// real CLI_BADFILESPEC console status, matching every other console
// command that reports a bad argument this way (e.g. SET RADIX's
// CLI_BADRADIXVAL, SET MODE's CLI_BADMODE — see setcommand.go).
func (c *Context) SetDefault(text string) error {
	// A host path can't be the default: the default directory is RMS's,
	// on a mounted volume, and a host file is named by its path instead.
	if c.ContainerSession.HostPath(text) {
		return vmserrors.New(vmserrors.GOVAX_HOSTDEF, text)
	}

	if err := c.ContainerSession.SetDefault(text); err != nil {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return lnmErr
		}

		var syntax *rms.DirectorySyntaxError
		if errors.As(err, &syntax) {
			return vmserrors.ConditionError{
				Status: vmsdef.LibrarySymbols["CLI$_DIRECT"],
				Text:   "DCL-W-DIRECT, invalid directory syntax - check brackets and other delimiters",
			}
		}

		var bad *rms.NameError
		if errors.As(err, &bad) {
			return vmserrors.ConditionError{Status: bad.Status, Text: strings.TrimPrefix(ConditionLine(bad.Status), "-")}
		}

		return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, text)
	}

	return nil
}

// ShowDefault prints the operator's current default device/directory,
// matching real VMS's own SHOW DEFAULT (with a "=" line per element when
// the default device is a search list). It never fails — see
// internal/rms.Session.DefaultString's own doc comment on why there's
// always something displayable, even before any SET DEFAULT has run. A
// default that can't be used is shown, and then said to be so (VMS 7.1's
// INVDEF: testdata/lnm91).
//
// With no default device at all (no system volume and no work volume), a
// bare name is a host file in the host's current directory, so that is
// what SHOW DEFAULT says, rather than a directory with no device.
func (c *Context) ShowDefault() error {
	if c.ContainerSession.DefaultOnHost() {
		dir, err := os.Getwd()
		if err != nil {
			dir = "the directory govax was started in"
		}

		c.Printf("  No default volume: names without a device or\n  directory are host files in %s\n", dir)

		return nil
	}

	text := c.ContainerSession.DefaultString()
	c.Printf("  %s\n", text)

	if c.ContainerSession.DefaultMissing() {
		first, _, _ := strings.Cut(text, "\n")
		c.Printf("%%DCL-I-INVDEF, %s does not exist\n", first)
	}

	return nil
}
