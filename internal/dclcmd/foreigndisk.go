package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// MOUNT/FOREIGN and DISMOUNT of a disk (docs/planning/PHASE-202 - image
// and incremental backup.md, subtask 9): the pack in the drive mounted
// for a program that reads and writes its blocks, as BACKUP/IMAGE's and
// BACKUP/PHYSICAL's output is. MOUNT asks for no label and reads none
// but the home block's, to name the volume: VMS 7.1 said "%MOUNT-I-
// MOUNTED, OTHER mounted on _SIMVAX$DUA3:" for a pack INITIALIZE had
// labeled OTHER (testdata/inc202's R03). A foreign disk is the job's own,
// as a foreign tape is (mountKind). The mount gives the drive DEV$M_MNT
// and DEV$M_FOR, and DEV$M_SWL when it can't write.

// mountForeignDisk mounts the pack in physical's drive foreign, for o.
func (c *Context) mountForeignDisk(physical, label, logical string, q MountQualifiers, o rms.Ownership) error {
	// /QUOTA and /PROCESSOR are a Files-11 volume's (unconfirmed for a
	// disk: the tape's refusal).
	if q.Quota || q.Processor {
		return mountFailure(vmserrors.MOUNT_CONFQUAL)
	}

	if c.RTL != nil && (o.Kind == rms.MountPrivate || o.Kind == rms.MountShared) && o.Job == 0 {
		o.Job = c.RTL.JobMaster()
	}

	m := rms.ForeignDisk{Writable: q.Write, Owner: o, Label: strings.ToUpper(strings.TrimSpace(label))}
	if err := c.Mounts.MountForeignDisk(physical, m); err != nil {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	m, _ = c.Mounts.ForeignDiskMounted(physical)

	// A drive given its pack by the Go side alone has no device yet.
	if _, found := c.Devices.Find(physical); !found {
		if a, attached := c.Mounts.AttachmentOf(physical); attached {
			c.Devices.Define(physical, attachedDiskOptions(a.Blocks))
		}
	}

	c.driveRead(physical)

	if d, found := c.Devices.Find(physical); found {
		d.DevChar |= devCharMounted | devCharForeign
		if !m.Writable {
			d.DevChar |= devCharSWL
		}

		d.VolName = m.Label
	}

	if name := strings.ToUpper(strings.TrimSpace(logical)); name != "" && c.Logicals != nil {
		table := c.Logicals.JobTableName
		if table == "" || o.Kind == rms.MountSystem {
			table = lnm.SystemTableName
		}

		eqv := []lnm.Equivalence{{Value: c.tapeNameValue(physical), Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
		if _, err := c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv); err == nil {
			c.Mounts.SetForeignDiskName(physical, table, name)
		}
	}

	c.settleTapeAllocationOn(physical, m.Owner)
	c.countMount()

	if q.Log {
		if q.Write && !m.Writable {
			c.info(vmserrors.New(vmserrors.MOUNT_WRITELOCK))
		}

		c.info(vmserrors.New(vmserrors.MOUNT_MOUNTED, m.Label, c.driveName(physical)))
	}

	return nil
}

// settleTapeAllocationOn is settleTapeAllocation for the device named
// physical, if the system has it.
func (c *Context) settleTapeAllocationOn(physical string, o rms.Ownership) {
	if c.Devices == nil {
		return
	}

	if d, found := c.Devices.Find(physical); found {
		c.settleTapeAllocation(d, o)
	}
}

// dismountForeignDisk is DISMOUNT of the disk mounted foreign on
// physical: the mount ended, if the caller may end it, as a foreign
// tape's is (dismountTape), the pack left in the drive.
func (c *Context) dismountForeignDisk(physical string) error {
	m, mounted := c.Mounts.ForeignDiskMounted(physical)
	if !mounted {
		return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
	}

	if c.RTL != nil && m.Owner.MountsBy(c.RTL.JobMaster()) == 0 {
		switch m.Owner.Kind {
		case rms.MountPrivate, rms.MountShared:
			return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
		case rms.MountGroup:
			if err := c.groupVolumePrivilege(m.Owner); err != nil {
				return err
			}
		case rms.MountSystem:
			if err := c.commandPrivilege("DISMOUNT/SYSTEM"); err != nil {
				return err
			}
		}
	}

	_ = c.Mounts.DismountForeignDisk(physical)

	// A removable medium is unloaded as a Files-11 volume's is
	// (unconfirmed for a foreign mount).
	if c.unload {
		c.unloadDisk(physical)
	}

	if d, found := c.Devices.Find(physical); found {
		d.DevChar &^= devCharMounted | devCharForeign | devCharSWL
		d.VolName = ""

		if d.Allocated() && d.AllocMode == mountAllocationMode {
			d.Deallocate()
		}
	}

	if m.LogicalName != "" && c.Logicals != nil {
		c.deleteTapeName(m.LogicalTable, m.LogicalName, physical)
	}

	return nil
}
