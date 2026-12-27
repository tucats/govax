package dclcmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vault"
	"github.com/tucats/govax/internal/vmserrors"
)

// The VAULT command (docs/planning/PHASE-204 - tape vault.md, Decision
// 11): govax's own verb, not a VMS command, for a user's reels and disks
// in the vault.
//
//	VAULT SHOW [label] [/USER=name | /ALL]
//	VAULT CREATE label [/LOG]
//	VAULT DELETE label [/LOG]
//
// Each acts on the user's own subdirectory of the vault; SHOW/USER of
// someone else, and SHOW/ALL, need OPER. No other privilege is asked,
// since the vault, not the user, owns the host files, and the user can
// reach only their own.

// VaultShowOptions are VAULT SHOW's parameter and qualifiers.
type VaultShowOptions struct {
	// Label shows only the reel or disk of that label ("" for all).
	Label string

	// User is /USER's name, "" for the user's own.
	User string

	// All is /ALL: every user's.
	All bool
}

// vaultOf is the system's vault and the process's username, or why the
// VAULT command can't act: no vault, or no process to act for.
func (c *Context) vaultOf() (cfg corevms.VaultConfig, user string, err error) {
	if c.RTL == nil || c.RTL.System == nil || !c.RTL.System.VaultConfig.On() {
		return cfg, "", vmserrors.New(vmserrors.GOVAX_NOVAULT)
	}

	if c.RTL.Process == nil || c.RTL.Process.Username == "" {
		return cfg, "", vmserrors.New(vmserrors.GOVAX_NOVAULT)
	}

	return c.RTL.System.VaultConfig, strings.ToUpper(strings.TrimSpace(c.RTL.Process.Username)), nil
}

// vaultNameError is the VAULTNAME condition for err when it is a
// vault.NameError, else err.
func vaultNameError(err error) error {
	var nameErr *vault.NameError
	if errors.As(err, &nameErr) {
		return vmserrors.New(vmserrors.GOVAX_VAULTNAME, nameErr.What, nameErr.Name)
	}

	return err
}

// VaultShow is VAULT SHOW: the reels and disks in the vault, the user's
// own or (with OPER) another's or everyone's, each with its size, when
// it was last written, a reel's first file, and the drive it is in.
func (c *Context) VaultShow(o VaultShowOptions) error {
	cfg, self, err := c.vaultOf()
	if err != nil {
		return err
	}

	user := self
	if o.User != "" {
		user = strings.ToUpper(strings.TrimSpace(o.User))
	}

	if (o.All || user != self) && !c.RTL.Credentials().Has(privOPER) {
		return vmserrors.New(vmserrors.SS_NOPRIV)
	}

	if !vault.ValidUser(user) {
		return vmserrors.New(vmserrors.GOVAX_VAULTNAME, "username", user)
	}

	v := vault.New(cfg.Dir)
	label := strings.ToUpper(strings.TrimSpace(o.Label))

	users := []string{user}

	if o.All {
		if users, err = v.Users(); err != nil {
			return err
		}

		if len(users) == 0 {
			c.Printf("The vault is empty\n")

			return nil
		}
	}

	for i, u := range users {
		entries, err := v.List(u)
		if err != nil {
			return err
		}

		if label != "" {
			entries = vaultEntriesLabeled(entries, label)
		}

		if len(entries) == 0 {
			if o.All {
				continue
			}

			if label != "" {
				return vmserrors.New(vmserrors.GOVAX_VAULTNOTFOUND, u, label)
			}

			c.Printf("%%%s\n", vmserrors.New(vmserrors.GOVAX_VAULTNONE, u))

			return nil
		}

		if i > 0 {
			c.Printf("\n")
		}

		c.showVaultEntries(u, entries)
	}

	return nil
}

// vaultEntriesLabeled are the entries of entries labeled label.
func vaultEntriesLabeled(entries []vault.Entry, label string) []vault.Entry {
	var out []vault.Entry

	for _, e := range entries {
		if e.Label == label {
			out = append(out, e)
		}
	}

	return out
}

// showVaultEntries writes VAULT SHOW's table of user's entries:
//
//	Vault of user ALICE
//
//	Label        Kind        Bytes  Last written       First file
//	VBG035       Reel        10240  22-DEC-2026 22:59  (no files)
//	W52G01       Reel      1048576  22-DEC-2026 23:01  W52G01.BCK  in _GOVAX$MUA1:
//
//	Total of 2 reels and disks, 1058816 bytes
func (c *Context) showVaultEntries(user string, entries []vault.Entry) {
	c.Printf("Vault of user %s\n\n", user)
	c.Printf("%-12s %-4s %12s  %-17s  %s\n", "Label", "Kind", "Bytes", "Last written", "First file")

	var total int64

	for _, e := range entries {
		total += e.Size

		kind, first := "Disk", "-"
		if e.Kind == vault.Reel {
			kind, first = "Reel", vaultFirstFile(e.Path)
		}

		line := fmt.Sprintf("%-12s %-4s %12d  %-17s  %s", e.Label, kind, e.Size, vmsTimeText(e.Modified)[:17], first)

		if c.Mounts != nil {
			if device, ok := c.Mounts.AttachedTo(e.Path); ok {
				line += "  in " + c.driveName(device)
			}
		}

		c.Printf("%s\n", line)
	}

	noun := "reels and disks"
	if len(entries) == 1 {
		noun = "reel or disk"
	}

	c.Printf("\nTotal of %d %s, %d bytes\n", len(entries), noun, total)
}

// vaultFirstFile is VAULT SHOW's word for what the reel at path holds:
// its first file's name, "(no files)" for a labeled reel with none,
// "(not labeled)" for a blank or foreign one, "(unreadable)" when its
// labels can't be read.
func vaultFirstFile(path string) string {
	info, err := vault.FirstFile(path)

	switch {
	case err != nil:
		return "(unreadable)"
	case !info.Labeled:
		return "(not labeled)"
	case info.FirstFile == "":
		return "(no files)"
	default:
		return info.FirstFile
	}
}

// VaultCreate is VAULT CREATE label: a new reel in the user's
// subdirectory of the vault, initialized with label as INITIALIZE
// initializes one, its capacity the vault's (vax.vault.capacity, which
// every load gives it). It counts toward vax.vault.limit, but needs no
// vax.vault.create: the user asks for this reel by name.
func (c *Context) VaultCreate(label string, log bool) error {
	cfg, user, err := c.vaultOf()
	if err != nil {
		return err
	}

	label = strings.ToUpper(strings.TrimSpace(label))
	v := vault.New(cfg.Dir)

	path, found, err := v.Find(user, label, vault.Reel)
	if err != nil {
		return vaultNameError(err)
	}

	if found {
		return vmserrors.New(vmserrors.GOVAX_VAULTEXISTS, label, user)
	}

	if err := v.Room(user, cfg.Limit); err != nil {
		if errors.Is(err, vault.ErrNoRoom) {
			return vmserrors.New(vmserrors.GOVAX_VAULTLIMIT, user, uint32(cfg.Limit))
		}

		return err
	}

	if _, err := v.Prepare(user); err != nil {
		return err
	}

	if _, err := os.Lstat(path); err == nil {
		return vmserrors.New(vmserrors.GOVAX_VAULTEXISTS, label, user)
	}

	if err := createVaultReel(path, label, c.today()); err != nil {
		return err
	}

	if log {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.GOVAX_VAULTCREATED, label, user))
	}

	return nil
}

// VaultDelete is VAULT DELETE label: the user's reel, or else disk, of
// that label taken out of the vault and its host file deleted. One in a
// drive is left, whoever loaded it.
func (c *Context) VaultDelete(label string, log bool) error {
	cfg, user, err := c.vaultOf()
	if err != nil {
		return err
	}

	label = strings.ToUpper(strings.TrimSpace(label))
	v := vault.New(cfg.Dir)

	for _, kind := range []vault.Kind{vault.Reel, vault.Disk} {
		path, found, err := v.Find(user, label, kind)
		if err != nil {
			var nameErr *vault.NameError
			if errors.As(err, &nameErr) && kind == vault.Reel && vault.ValidLabel(label, vault.Disk) {
				continue // a label too long for a reel may be a disk's
			}

			return vaultNameError(err)
		}

		if !found {
			continue
		}

		if c.Mounts != nil {
			if device, ok := c.Mounts.AttachedTo(path); ok {
				return vmserrors.New(vmserrors.GOVAX_VAULTLOADED, label, user, c.driveName(device))
			}
		}

		err = hostlock.Guard(path, func() error { return v.Delete(user, label, kind) })
		if errors.Is(err, hostlock.ErrLocked) {
			if c.RTL != nil {
				c.RTL.System.ReportHostLock(path, "the container cannot be deleted from the vault")
			}

			return vmserrors.New(vmserrors.GOVAX_VAULTBUSY, label, user)
		}

		if err != nil {
			return err
		}

		if log {
			c.Printf("%%%s\n", vmserrors.New(vmserrors.GOVAX_VAULTDELETED, label, user))
		}

		return nil
	}

	return vmserrors.New(vmserrors.GOVAX_VAULTNOTFOUND, user, label)
}

// vaultReelDrive is the drive of createVaultReel's own mount table.
const vaultReelDrive = "MUA0"

// createVaultReel makes the reel at path, which doesn't exist, and
// initializes it with label, dated today, as INITIALIZE does: in a drive
// of a mount table of its own, so that no drive of the system's is
// used, and taken out again. A reel that can't be initialized is
// deleted.
func createVaultReel(path, label string, today ansilabel.Date) error {
	mounts := rms.NewMountTable()

	o := rms.AttachOptions{Name: path, Path: path, Tape: true, Kind: rms.AttachStanding, Create: true}
	if _, err := mounts.Attach(vaultReelDrive, o); err != nil {
		return err
	}

	mounts.TapeUnit(vaultReelDrive).PackAck()

	err := mounts.InitializeTape(vaultReelDrive, rms.TapeInitOptions{Label: label, Today: today})
	if detachErr := mounts.Detach(vaultReelDrive); err == nil {
		err = detachErr
	}

	if err != nil {
		_ = os.Remove(path)
	}

	return err
}
