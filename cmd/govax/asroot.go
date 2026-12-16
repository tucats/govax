package main

import (
	"errors"

	"github.com/tucats/gopackages/app-cli/cli"
)

// A multiuser system as root (docs/SECURITY.md, finding S1-13).
//
// The host account govax runs as is the measure of everything the host
// lock keeps from a remote user, and of everything a privileged user
// reaches on the host: SYSPRV's host files, a container's mount, the
// print command. Run as root, a mistake in any of them is a mistake with
// the whole host. A multiuser system therefore refuses to start as root
// unless the operator insists with --allow-root, a command-line option
// alone, with no configuration key, so that it is never left on by
// accident. Single-user govax, whose only user is the host user, is
// unchanged.

// allowRoot is --allow-root's value.
var allowRoot bool

// allowRootOption is --allow-root's entry in the grammar.
var allowRootOption = cli.Option{
	LongName:    "allow-root",
	Description: "Let a multiuser system run as the host's root account, which it otherwise refuses",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		allowRoot = c.Boolean("allow-root")

		return nil
	},
}

// errRunAsRoot is the refusal of a multiuser system started as root.
var errRunAsRoot = errors.New("a multiuser system won't run as root: start it as a host account of its own " +
	"(docs/SECURITY.md, section 6), or give --allow-root to insist")

// checkRunAsRoot refuses a multiuser system (set) whose effective user
// id, euid, is root's, 0, unless allow (--allow-root). os.Geteuid gives
// -1 where there are no user ids (Windows), which passes.
func checkRunAsRoot(set bool, euid int, allow bool) error {
	if set && euid == 0 && !allow {
		return errRunAsRoot
	}

	return nil
}
