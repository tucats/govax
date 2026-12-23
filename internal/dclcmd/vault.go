package dclcmd

import (
	"errors"
	"os"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
)

// The vault's loads (docs/planning/PHASE-204 - tape vault.md, Decisions
// 2, 5, and 14): what corevms's vault asks of the drives, through the
// console's corevms.VaultLoader. A load is a trusted attach, as the
// command line's --attach is: the vault's directory is the host user's
// configuration, and the vault, not the requester, chose the file
// (internal/vault makes its path from a checked username and label). So
// neither the requester's privileges, nor containers.json, nor the host
// lock is asked, and no operator is told of the attach itself: the vault
// tells them in its own words. Each container the vault loads is marked
// as the vault's (rms.Attachment's Vault), and only such a container,
// with no volume mounted from it, is taken out again for another.

// VaultDriveState is what device's drive holds, as the vault sees it:
// empty; a container the vault loaded, with a volume mounted from it
// (mounted), with none mounted yet (fresh), or with none mounted now
// (idle); or a container someone else loaded (busy). A tape drive that
// a volume set's switch emptied is empty, though the set is still
// mounted there.
func (c *Context) VaultDriveState(device string) corevms.VaultDriveState {
	a, ok := c.Mounts.AttachmentOf(device)

	switch {
	case !ok:
		return corevms.VaultDriveEmpty
	case !a.Vault:
		return corevms.VaultDriveBusy
	case c.vaultVolumeMounted(device, a.Tape):
		return corevms.VaultDriveMounted
	case !a.Used:
		return corevms.VaultDriveFresh
	}

	return corevms.VaultDriveIdle
}

// vaultVolumeMounted reports whether a volume is mounted in device's
// drive: a tape's, or a disk's as a volume or foreign.
func (c *Context) vaultVolumeMounted(device string, tape bool) bool {
	if tape {
		_, mounted := c.Mounts.TapeMounted(device)

		return mounted
	}

	if _, mounted := c.Mounts.Lookup(device); mounted {
		return true
	}

	_, foreign := c.Mounts.ForeignDiskMounted(device)

	return foreign
}

// vaultMakeRoom takes an idle or fresh container the vault loaded out of
// device's drive; any other is refused. corevms's vault asks DriveState
// first, and decides whether a fresh one may go (its hold).
func (c *Context) vaultMakeRoom(device string) error {
	switch c.VaultDriveState(device) {
	case corevms.VaultDriveEmpty:
		return nil
	case corevms.VaultDriveIdle, corevms.VaultDriveFresh:
		return c.Mounts.Detach(device)
	}

	return errVaultDriveBusy
}

// errVaultDriveBusy is a drive holding a container the vault didn't
// load, or one mounted.
var errVaultDriveBusy = errors.New("the drive holds a volume the vault did not load")

// VaultLoad puts the container at path, a reel or (disk) a disk, in
// device's drive for the vault, a reel with capacity (0 for
// vax.tape.capacity's; a disk drive's attach ignores it).
func (c *Context) VaultLoad(device, path string, disk bool, capacity int64) error {
	if err := c.vaultMakeRoom(device); err != nil {
		return err
	}

	_, err := c.AttachContainer(ContainerRequest{Device: device, Name: path, Kind: rms.AttachStanding, Trusted: true, Vault: true,
		Capacity: VaultReelCapacity(capacity)})

	return err
}

// VaultCreateReel creates the reel at path, puts it in device's drive
// for the vault, and, with initialize, initializes it with label, as
// INITIALIZE MUAn: label does. A reel that can't be initialized is taken
// out and deleted. capacity is its capacity as rms.AttachOptions takes
// it, 0 for vax.tape.capacity's.
func (c *Context) VaultCreateReel(device, path, label string, capacity int64, initialize bool) error {
	if err := c.vaultMakeRoom(device); err != nil {
		return err
	}

	if _, err := os.Lstat(path); err == nil {
		return os.ErrExist
	}

	req := ContainerRequest{Device: device, Name: path, Kind: rms.AttachStanding, Trusted: true, Vault: true,
		Create: true, Capacity: VaultReelCapacity(capacity)}

	if _, err := c.AttachContainer(req); err != nil {
		return err
	}

	if !initialize {
		return nil
	}

	if err := c.Mounts.InitializeTape(device, rms.TapeInitOptions{Label: label, Today: c.today()}); err != nil {
		_ = c.Mounts.Detach(device)
		_ = os.Remove(path)

		return err
	}

	c.updateTapeDevice(device)

	return nil
}
