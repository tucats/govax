package dclcmd

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// SHOW QUOTA (docs/planning/PHASE-164 - disk quotas.md, Decision 8): an
// owner's disk quota on a volume, as VMS 7.1 showed it (testdata/dq164,
// A.7's item 7):
//
//	  User [SYSTEM] has 29 blocks used, 971 available,
//	  of 1000 authorized and permitted overdraft of 100 blocks on DUA1
//
// two lines indented two spaces, the owner by its identifier's name
// where it has one, the device without its colon. Usage past the quota
// shows "n OVERDRAWN" in place of "n available".

// The statuses SHOW QUOTA leaves.
var (
	// showQuotaStatus is what VMS 7.1's SHOW QUOTA left in $STATUS after
	// a display, %X00030001.
	showQuotaStatus uint32 = 0x00030001

	ssQFNOTACT    = vmsdef.Symbols["SS$_QFNOTACT"]
	ssNODISKQUOTA = vmsdef.Symbols["SS$_NODISKQUOTA"]
)

// QuotaShowOptions are SHOW QUOTA's qualifiers.
type QuotaShowOptions struct {
	// Disk is /DISK's device, "" for SYS$DISK's (as is /DISK with no
	// value).
	Disk string

	// User is /USER's owner, a UIC or an identifier's name; "" for the
	// process's UIC.
	User string
}

// ShowQuota is SHOW QUOTA: the owner's entry in the quota file of the
// volume on the device. A volume whose quotas are off (or a device with
// no volume govax keeps quotas on, a host directory's) is
// SS$_QFNOTACT; an owner with no entry SS$_NODISKQUOTA; another
// owner's entry without read access to the quota file SS$_NOPRIV (VMS
// 7.1's, each as the command's status).
func (c *Context) ShowQuota(opts QuotaShowOptions) error {
	text := opts.Disk
	if text == "" {
		text = "SYS$DISK:"
	}

	device, err := c.mountDevice(text)
	if err != nil {
		return err
	}

	// Without a default volume, SYS$DISK has no translation: the default
	// directory is the host's, and host files have no quotas (A.4).
	if opts.Disk == "" && device == "SYS$DISK" {
		return statusFailure(ssQFNOTACT)
	}

	creds := c.credentials()
	owner := uint32(creds.UIC)

	if opts.User != "" {
		u, err := security.ParseUIC(opts.User, c.identifierLookup())
		if err != nil {
			return statusFailure(uicStatus(err))
		}

		owner = uint32(u)
	}

	if _, mounted := c.Mounts.Lookup(device); !mounted {
		return c.notMounted(device)
	}

	entry, err := c.Mounts.ExamineQuota(creds, device, owner)
	if err != nil {
		return statusFailure(quotaStatus(err))
	}

	c.Printf("%s", quotaDisplay(security.IdentifierText(owner, rightsNames{c}), entry, device))
	c.setStatus(showQuotaStatus)

	return nil
}

// quotaDisplay is SHOW QUOTA's two lines for owner's entry on device.
func quotaDisplay(owner string, e rms.QuotaEntry, device string) string {
	left := fmt.Sprintf("%d available", int64(e.PermQuota)-int64(e.Usage))
	if e.Usage > e.PermQuota {
		left = fmt.Sprintf("%d OVERDRAWN", e.Usage-e.PermQuota)
	}

	return fmt.Sprintf("  User %s has %d blocks used, %s,\n"+
		"  of %d authorized and permitted overdraft of %d blocks on %s\n",
		owner, e.Usage, left, e.PermQuota, e.Overdraft, device)
}

// quotaStatus is the system status of one of rms's quota errors.
func quotaStatus(err error) uint32 {
	switch {
	case errors.Is(err, rms.ErrQuotaInactive):
		return ssQFNOTACT
	case errors.Is(err, rms.ErrNoQuotaEntry):
		return ssNODISKQUOTA
	case errors.Is(err, rms.ErrNoPrivilege):
		return ssNOPRIV
	case errors.Is(err, rms.ErrACPNotMounted):
		return vmsdef.Symbols["SS$_DEVNOTMOUNT"]
	}

	return vmsdef.Symbols["SS$_BADPARAM"]
}
