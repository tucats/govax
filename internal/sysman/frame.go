package sysman

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/uaf"
)

// This file is SYSMAN's frame around its DISKQUOTA commands: the
// environment, the profile, DO, SPAWN, and ATTACH, worded as VMS 7.1's
// SYSMAN worded them (testdata/dq164, A.7's item 6).

// showEnvironment is SHOW ENVIRONMENT: always the local node alone.
func (u *Utility) showEnvironment() error {
	u.message("SYSMAN", "ENV")
	fmt.Fprintln(u.Out, "\tLocal node only")

	return nil
}

// setEnvironment is SET ENVIRONMENT. /NODE naming only the local node,
// /CLUSTER, and no qualifier at all each leave the environment the
// local node, and show it. Another node is refused: VMS 7.1 asked for
// the remote password and took the node, but govax has nowhere to send
// its commands, so after the same prompt it says NODEUNAVAIL (govax's).
func (u *Utility) setEnvironment(r *dcl.Result) error {
	for _, node := range r.List("NODE") {
		node = strings.TrimSuffix(strings.ToUpper(strings.TrimSpace(node)), "::")
		if node == "" || strings.EqualFold(node, u.Node) {
			continue
		}

		if u.Read != nil {
			u.Read("Remote Password: ")
		}

		u.message("SYSMAN", "NODEUNAVAIL", node)

		return nil
	}

	return u.showEnvironment()
}

// showProfile is SHOW PROFILE: the default directory and the
// privileges, one a line after a tab.
func (u *Utility) showProfile() error {
	dir := u.profileDirectory
	if dir == "" && u.DefaultDirectory != nil {
		dir = u.DefaultDirectory()
	}

	u.message("SYSMAN", "DEFDIR", u.Node, dir)
	u.message("SYSMAN", "DEFPRIV", u.Node)

	// Every privilege by name, as VMS 7.1 listed SYSTEM's: Names says
	// "ALL" for a mask of every bit, so the top bit, which names no
	// privilege, is left out of it.
	// Bit 13 has two names; VMS 7.1's SYSMAN gave ALTPRI.
	for _, name := range uaf.Privileges(u.credentials().Privileges &^ (1 << 63)).Names() {
		if name == "SETPRI" {
			name = "ALTPRI"
		}

		fmt.Fprintf(u.Out, "\t%s\n", name)
	}

	return nil
}

// setProfile is SET PROFILE: /DEFAULT's directory, which DO's commands
// run in and whose device DISKQUOTA's commands use without /DEVICE, and
// /PRIVILEGES's privileges (NOname takes one away, ALL is all), which
// DISKQUOTA's commands are checked with, held to the ones the process
// is authorized for (unconfirmed: VMS 7.1's wasn't tried past
// /DEFAULT).
func (u *Utility) setProfile(r *dcl.Result) error {
	if r.Present("DEFAULT") {
		text := r.String("DEFAULT")

		dir := text
		if u.Directory != nil {
			d, err := u.Directory(text)
			if err != nil {
				fmt.Fprintf(u.Out, "%%%s\n", err)

				return nil
			}

			dir = d
		}

		u.profileDirectory = dir
	}

	if r.Present("PRIVILEGES") {
		privs := u.credentials().Privileges

		for _, name := range r.List("PRIVILEGES") {
			name = strings.ToUpper(strings.TrimSpace(name))
			negated := false

			if base, ok := strings.CutPrefix(name, "NO"); ok && name != "NOACNT" {
				if _, known := uaf.PrivilegeBit(base); known || base == "ALL" {
					name, negated = base, true
				}
			}

			mask := uint64(uaf.AllPrivileges)

			if name != "ALL" {
				bit, ok := uaf.PrivilegeBit(name)
				if !ok {
					u.cliError("IVKEYW", name)

					return nil
				}

				mask = 1 << bit
			}

			if negated {
				privs &^= mask
			} else {
				privs |= mask & u.Authorized
			}
		}

		u.profilePrivileges, u.havePrivileges = privs, true
	}

	return nil
}

// do is DO: the command run by DCL in a subprocess, in the profile's
// directory, after the line saying which node it runs on.
func (u *Utility) do(command string) error {
	u.message("SYSMAN", "OUTPUT", u.Node)

	if strings.TrimSpace(command) == "" || u.Do == nil {
		return nil
	}

	if err := u.Do(command, u.profileDirectory); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}

	return nil
}

// spawn is SPAWN.
func (u *Utility) spawn(command string) error {
	if u.Spawn == nil {
		return nil
	}

	if err := u.Spawn(command); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}

	return nil
}

// attach is ATTACH.
func (u *Utility) attach(process string) error {
	if u.Attach == nil {
		return nil
	}

	if err := u.Attach(process); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}

	return nil
}
