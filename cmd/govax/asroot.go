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
//
// What root is depends on the host (runsAsRoot, a file for each): on
// macOS and Linux the effective user id 0, and on Windows, which has no
// user ids, a process that runs elevated, with an administrator's full
// rights (finding S6-7).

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

// errRunAsRoot is the refusal of a multiuser system started as root
// (rootAccount is the host's name for that).
var errRunAsRoot = errors.New("a multiuser system won't run as " + rootAccount + ": start it as a host account of its own " +
	"(docs/SECURITY.md, section 6), or give --allow-root to insist")

// checkRunAsRoot refuses a multiuser system (set) that runs as the
// host's root account (root: runsAsRoot's answer), unless allow
// (--allow-root).
func checkRunAsRoot(set, root, allow bool) error {
	if set && root && !allow {
		return errRunAsRoot
	}

	return nil
}
