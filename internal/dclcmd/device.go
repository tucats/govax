package dclcmd

import (
	"fmt"
	"strings"

	"github.com/tucats/ods2/ondisk"

	"github.com/tucats/govax/internal/corevms"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// DefineDevice implements the DEFINE/DEVICE console command, registering
// a device in c.Devices. Unlike most console commands, this doesn't
// require INIT. A device already in the table is given opts' settings in
// place (Redefine), not shadowed by a second record of the same name:
// govax may make a device's record before STARTUP.COM defines it, as it
// does the console terminal's when the console is a driven line, and
// SHOW DEVICE would otherwise list the device twice.
func (c *Context) DefineDevice(name string, opts iodev.DeviceOptions) *iodev.Device {
	return c.Devices.Redefine(name, opts)
}

// ShowDevices implements the SHOW DEVICES console command, expanded to
// full detail with /FULL. A name selects, as on VMS, every device whose
// name begins with it ("DU" shows DUA0, DUA1, ...; a colon or a leading
// "_" is ignored), and when no device does, the command says
// %SYSTEM-W-NOSUCHDEV, as VMS's SHOW DEVICE does (the author's VMS
// system, 2026-10-08). The devices are listed as VMS lists them, by class
// and then by name and unit number, DUA0 before DUA1 (iodev's Sorted).
//
// A disk-class device's /FULL output (showDiskDeviceFull) is a from-scratch,
// VMS-realistic reformat.
//
// A full device name, with its node ("_GOVAX$TTA0:", as F$DEVICE and
// F$GETDVI's FULLDEVNAM give it), names the device. A name that selects
// nothing leaves $STATUS at SS$_NOSUCHDEV, as VMS's does, and a listing
// %X10000001.
func (c *Context) ShowDevices(name string, full bool) (err error) {
	prefix := c.showDeviceName(name)

	if c.RTL != nil && c.RTL.NodeName != "" {
		prefix = strings.TrimPrefix(prefix, strings.ToUpper(c.RTL.NodeName)+"$")
	}

	// A name with a unit number is that device alone (DUA1, not DUA10);
	// one without is every device whose name begins with it.
	exact := prefix != "" && prefix[len(prefix)-1] >= '0' && prefix[len(prefix)-1] <= '9'

	// A drive the system has from the start, named alone, is shown
	// empty though nothing has named it before (corevms.FindDrive).
	if exact && c.RTL != nil {
		c.RTL.FindDrive(prefix)
	}

	shown := 0

	defer func() {
		if shown == 0 && prefix != "" && err == nil {
			c.Printf("%%%s\n", strings.TrimPrefix(ConditionLine(ssNOSUCHDEV), "-"))
			err = vmserrors.InhibitMessage(vmserrors.New(ssNOSUCHDEV))

			return
		}

		// A listing leaves $STATUS %X10000001, as VMS 7.1's SHOW
		// DEVICE/FULL LPA0: did (testdata/prt161's D01).
		if err == nil {
			c.setStatus(ssNormal | stsInhibitMsg)
		}
	}()

	disks := -1 // the kind of device the last brief heading was for (briefKind)

	for _, d := range c.Devices.Sorted() {
		if !strings.HasPrefix(d.Name, prefix) || exact && d.Name != prefix {
			continue
		}

		shown++

		if !full {
			// Disks and tape drives, which hold volumes, have the
			// volume's columns, each class under a heading of its own
			// (testdata/tp197's S00: SHOW DEVICE MU).
			kind := briefKind(d)
			if kind != disks {
				disks = kind
				c.showDeviceHeading(kind != briefOther)
			}

			c.showDeviceLine(d, kind != briefOther)

			continue
		}

		if d.DevClass == iodev.DeviceClassDisk {
			c.showDiskDeviceFull(d)

			continue
		}

		if d.DevClass == iodev.DeviceClassTape {
			c.showTapeDeviceFull(d)

			continue
		}

		if d.DevClass == iodev.DeviceClassMailbox || d.DevClass == iodev.DeviceClassTT || d.DevClass == iodev.DeviceClassLP {
			c.showRecordDeviceFull(d)

			continue
		}

		allocated := ""
		if d.Allocated() {
			allocated = ", allocated"
		}

		c.Printf("Device %s%s\n", d.Name, allocated)
		c.Printf("    DEVCLASS=%d (%s)   DEVTYPE=%d\n", d.DevClass, iodev.DeviceClassName(d.DevClass), d.DevType)
		c.Printf("    DEVBUFSIZE=%d\n", d.DevBufSize)
		c.Printf("    RECSIZE=%d\n", d.RecSize)
		c.Printf("    DEVCHAR=%08X    DEVCHAR2=%08X\n", d.DevChar, d.DevChar2)
		c.Printf("    DEVDEPEND=%08X  DEVDEPEND2=%08X\n", d.DevDepend, d.DevDepend2)
		c.Printf("    PID=%08X        OWNUIC=%08X\n", d.PID, d.OwnUIC)
		c.Printf("    LOCKID=%08X\n", d.LockID)
		c.Printf("    REFCNT=%d\n", d.RefCnt)
	}

	return nil
}

// ShowDeviceFiles is SHOW DEVICE/FILES: for each mounted disk the name
// selects (as for ShowDevices), the files open on its volume, each with
// the name and PID of the process whose open it is, as VMS 7.1 showed
// them (testdata/mnt193's I01):
//
//	Files accessed on device SIMVAX$DUA2: on 19-DEC-2026 07:34:09.83
//
//	Process name      PID     File name
//	                00000000  [000000]INDEXF.SYS;1
//	BATCH_15        00000120  [000000]MN193.DAT;1
//
// after a blank line. The index file is the file system's, with no
// process (rms.OpenFileList). A device that isn't a mounted disk is left
// out; when nothing is shown for a device named alone, the command is
// %SYSTEM-W-DEVNOTMOUNT (unconfirmed).
func (c *Context) ShowDeviceFiles(name string) error {
	if c.RTL == nil || c.Mounts == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	prefix := c.showDeviceName(name)
	prefix = strings.TrimPrefix(prefix, strings.ToUpper(c.RTL.NodeName)+"$")
	exact := prefix != "" && prefix[len(prefix)-1] >= '0' && prefix[len(prefix)-1] <= '9'
	node := strings.ToUpper(c.RTL.NodeName)
	date, _ := corevms.FormatTime(c.now(), false)
	shown := 0

	for _, d := range c.Devices.Sorted() {
		if !strings.HasPrefix(d.Name, prefix) || exact && d.Name != prefix || d.DevClass != iodev.DeviceClassDisk {
			continue
		}

		files := c.Mounts.OpenFileList(d.Name)
		if files == nil {
			continue
		}

		shown++

		c.Printf("\nFiles accessed on device %s$%s: on %s\n\n", node, d.Name, date)
		c.Printf("Process name      PID     File name\n")

		for _, f := range files {
			process := ""
			if p, ok := c.RTL.System.FindProcess(f.PID); ok && f.PID != 0 {
				process = p.Process.Name
			}

			c.Printf("%-16s%08X  %s\n", process, f.PID, f.Spec)
		}
	}

	if shown == 0 && exact {
		return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
	}

	return nil
}

// showDeviceName is SHOW DEVICE's parameter as the device name it
// selects by: a logical name translated first, as VMS's SHOW DEVICE TT
// shows the process's own terminal (the author's VMS system, 2026-12-06),
// its device field without "_" or ":", in capitals. A name that isn't a
// logical name, or can't be translated, is taken as it was typed.
func (c *Context) showDeviceName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}

	if c.Logicals != nil {
		if device, err := rms.PhysicalDevice(c.Logicals, name); err == nil {
			name = device
		}
	}

	return strings.ToUpper(strings.TrimPrefix(strings.TrimSuffix(name, ":"), "_"))
}

// The brief SHOW DEVICE, as VMS 7.3 laid it out for mailboxes
// (testdata/mp/probe5/vax, step 13):
//
//	Device                  Device           Error
//	 Name                   Status           Count
//	MBA1:                   Online               0
//
// A blank line and the two-line heading start each run of devices of one
// kind. A disk has four more columns, its volume's label, free blocks,
// transaction count (files open), and mount count, laid out as VMS's
// SHOW DEVICE D is remembered (unconfirmed: no run has shown a disk),
// and its status is "Mounted" when a volume is. "alloc" follows the
// status of an allocated device ("Mounted alloc", a private volume's;
// "Online alloc"), the status and the error count sharing their 22
// columns, and Mnt Cnt is the volume's mount count: the jobs that have a
// shared volume mounted, 1 for any other (docs/planning/PHASE-148 -
// volumes among users.md, Decision 9; the layout unconfirmed).
const (
	deviceHeading1 = "Device                  Device           Error"
	deviceHeading2 = " Name                   Status           Count"
	diskHeading1   = "    Volume         Free  Trans Mnt"
	diskHeading2   = "     Label        Blocks Count Cnt"
)

// The kinds of device the brief layout heads separately: a disk and a
// tape drive have the volume's columns, anything else hasn't.
const (
	briefOther = iota
	briefDisk
	briefTape
)

// briefKind is d's kind in the brief layout.
func briefKind(d *iodev.Device) int {
	switch d.DevClass {
	case iodev.DeviceClassDisk:
		return briefDisk
	case iodev.DeviceClassTape:
		return briefTape
	}

	return briefOther
}

// showDeviceHeading prints the brief layout's heading.
func (c *Context) showDeviceHeading(disk bool) {
	if disk {
		c.Printf("\n%s%s\n%s%s\n", deviceHeading1, diskHeading1, deviceHeading2, diskHeading2)

		return
	}

	c.Printf("\n%s\n%s\n", deviceHeading1, deviceHeading2)
}

// showDeviceLine prints d's line of the brief layout.
func (c *Context) showDeviceLine(d *iodev.Device, disk bool) {
	alloc := ""
	if d.Allocated() {
		alloc = " alloc"
	}

	if !disk {
		c.Printf("%-24s%s\n", d.Name+":", statusAndCount("Online"+alloc, d.ErrCnt))

		return
	}

	// A disk is named with its node, as VMS names one (diskName), and
	// so is a tape drive (testdata/tp197's S00).
	name := c.diskName(d.Name) + ":"

	// A tape drive's volume columns are empty unless a tape is mounted.
	// A foreign tape's are the label MOUNT was given (a labeled one's
	// VOL1's), after three blanks,
	// no free blocks, and a transaction and mount count of 1 each, and a
	// second line says "foreign", and "wrtlck" when the mount can't
	// write, padded to the status's 16 columns (testdata/drv198's M01
	// and O06).
	if d.DevClass == iodev.DeviceClassTape {
		if m, mounted := c.Mounts.TapeMounted(d.Name); mounted {
			label := ""
			if l := m.Loaded(); l != "" {
				label = "   " + l
			}

			c.Printf("%-24s%s  %-12s %9d %5d %3d\n", name, statusAndCount("Mounted"+alloc, d.ErrCnt), label, 0, 1, 1)

			// A labeled volume's line stands alone (testdata/tp197's
			// I02), but for "wrtlck" when the mount can't write
			// (unconfirmed).
			more := ""
			if m.Foreign {
				more = "foreign"
			}

			if !m.Writable {
				more = strings.TrimSpace(more + " wrtlck")
			}

			if more != "" {
				c.Printf("%-24s%-16s\n", "", more)
			}

			return
		}

		c.Printf("%-24s%s\n", name, statusAndCount("Online"+alloc, d.ErrCnt))

		return
	}

	// A disk mounted foreign (foreigndisk.go) is shown as a foreign
	// tape is (unconfirmed for a disk).
	if m, foreign := c.Mounts.ForeignDiskMounted(d.Name); foreign {
		label := ""
		if m.Label != "" {
			label = "   " + m.Label
		}

		c.Printf("%-24s%s  %-12s %9d %5d %3d\n", name, statusAndCount("Mounted"+alloc, d.ErrCnt), label, 0, 1, 1)

		more := "foreign"
		if !m.Writable {
			more += " wrtlck"
		}

		c.Printf("%-24s%-16s\n", "", more)

		return
	}

	stats, mounted, err := c.Mounts.VolumeSpace(d.Name)
	if !mounted || err != nil {
		c.Printf("%-24s%s\n", name, statusAndCount("Online"+alloc, d.ErrCnt))

		return
	}

	label, _ := c.Mounts.CurrentLabel(d.Name)
	o, _ := c.Mounts.Ownership(d.Name)

	// The transaction count is the volume's own, one, and each file open
	// on it, as DVI$_TRANSCNT counts (VMS 7.1 showed 1 for a scratch
	// volume with nothing open: testdata/vol148).
	trans := 1 + c.Mounts.OpenFiles(d.Name)

	// A volume marked for dismount is "Mounted dismount", its mount
	// count 0 (testdata/mnt193's I cases). A private volume's "alloc"
	// goes on a line of its own under it, padded to the status's 16
	// columns, as VMS 7.1 wrote it (testdata/mnt193b's K02).
	status, more := "Mounted"+alloc, ""
	if c.Mounts.MarkedForDismount(d.Name) {
		status, more = "Mounted dismount", strings.TrimSpace(alloc)
	}

	c.Printf("%-24s%s  %-12s %9d %5d %3d\n", name, statusAndCount(status, d.ErrCnt),
		label, stats.FreeBlocks, trans, o.MountCount())

	if more != "" {
		c.Printf("%-24s%-16s\n", "", more)
	}
}

// statusAndCount is the brief layout's status and error count, in the
// 22 columns they share: the status on the left, the count on the right.
func statusAndCount(status string, count uint32) string {
	return fmt.Sprintf("%s%*d", status, max(22-len(status), 2), count)
}

// showDiskDeviceFull prints SHOW DEVICE/FULL of a disk in VMS 7.1's
// layout, a blank line before and after: the sentence (wrapped at 80
// columns, as a terminal's is), the device's rows, and, with a volume
// mounted, the drive's geometry and the volume's rows and status. A
// drive with nothing mounted (testdata/mnt191's A01):
//
//	Disk SIMVAX$DUA2:, device type RD53, is online, file-oriented device, shareable,
//	    available to cluster, error logging is enabled.
//
//	    Error count                    0    Operations completed                  0
//	    Owner process                 ""    Owner UIC                      [SYSTEM]
//	    Owner process ID        00000000    Dev Prot            S:RWPL,O:RWPL,G:R,W
//	    Reference count                0    Default buffer size                 512
//
// A mounted volume adds (testdata/vol148's M01):
//
//	  Total blocks              138672    Sectors per track                    17
//	  Total cylinders             1020    Tracks per cylinder                   8
//
//	  Volume label             "V148A"    Relative volume number                0
//	  Cluster size                   3    Transaction count                     1
//	  Free blocks               138612    Maximum files allowed             17334
//	  Extend quantity                5    Mount count                           1
//	  Mount status             Process    Cache name      "_SIMVAX$DUA0:XQPCACHE"
//	  Extent cache size             64    Maximum blocks in extent cache    13861
//	  File ID cache size            64    Blocks currently in extent cache      0
//	  Quota cache size               0    Maximum buffers in FCP cache        605
//	  Volume owner UIC        [SYSTEM]    Vol Prot    S:RWCD,O:RWCD,G:RWCD,W:RWCD
//
//	Volume Status:  subject to mount verification, file high-water marking, write-
//	    back caching enabled.
//
// The device is named with its node, as VMS names a disk (diskName). The
// counts, the label, the free blocks, and the cluster size are the
// volume's own (rms's VolumeStats, Operations, OpenFiles); its owner,
// protection, and extend quantity its home block's (rms's Home). The
// tracks per cylinder are the drive's blocks over its sectors and
// cylinders. The caches are XQP's, which govax hasn't: their rows are
// VMS 7.1's for a scratch volume, the extent cache's limit a tenth of the
// free blocks, as VMS's was, and the cache named for the system device's;
// the volume status is VMS 7.1's, whatever the volume (unconfirmed for a
// volume initialized /NOHIGHWATER). The device's owner and protection
// are its security profile's (SET SECURITY/CLASS=DEVICE; VMS's default
// for a disk, diskProtection, until one is set). A RAM disk adds govax's
// own lines (showRAMDiskMemory).
func (c *Context) showDiskDeviceFull(d *iodev.Device) {
	stats, mounted, statErr := c.Mounts.VolumeStats(d.Name)
	live := mounted && statErr == nil

	phrases := []string{}
	if typeName, ok := iodev.DeviceTypeName(d.DevClass, d.DevType); ok {
		phrases = append(phrases, "device type "+typeName)
	}

	phrases = append(phrases, "is online")

	if d.Allocated() {
		phrases = append(phrases, "allocated")

		// MOUNT's own allocation goes with the volume (VMS 7.1's
		// wording: testdata/vol148's M01).
		if d.AllocMode == mountAllocationMode {
			phrases = append(phrases, "deallocate on dismount")
		}
	}

	marked := mounted && c.Mounts.MarkedForDismount(d.Name)

	if mounted {
		phrases = append(phrases, "mounted")

		// As VMS 7.1 showed a system volume marked (testdata/mnt193b's
		// K01).
		if marked {
			phrases = append(phrases, "volume is marked for dismount")
		}

		// The volume's data checks, after "mounted," (testdata/vol194's
		// B09; their place beside the marks above is unconfirmed).
		if home, ok := c.Mounts.Home(d.Name); ok {
			if home.Characteristics&ondisk.VchReadCheck != 0 {
				phrases = append(phrases, "data check on reads")
			}

			if home.Characteristics&ondisk.VchWriteCheck != 0 {
				phrases = append(phrases, "data check on writes")
			}
		}

		if !c.Mounts.Writable(d.Name) {
			phrases = append(phrases, "software write-locked")
		}
	}

	phrases = append(phrases, "file-oriented device", "shareable", "available to cluster",
		"error logging is enabled")

	c.Printf("\n")
	c.wrapSentence("Disk " + c.diskName(d.Name) + ":, " + strings.Join(phrases, ", ") + ".")
	c.Printf("\n")

	// A mounted volume's operations are ods2's count of its block reads
	// and writes; otherwise the device record's own (normally 0).
	operations := d.OpCnt
	if n, ok := c.Mounts.Operations(d.Name); ok {
		operations = n
	}

	owner, ownerUIC, protection := `""`, d.OwnUIC, uint32(diskProtection)
	if ownerUIC == 0 {
		ownerUIC = systemUIC
	}

	if c.RTL != nil {
		p := c.RTL.DeviceProfile(d.Name)
		protection = uint32(p.Protection)

		if d.OwnUIC == 0 {
			ownerUIC = uint32(p.Owner)
		}
	}

	// An allocated disk names its owner process, but its owner UIC stays
	// the device's: VMS 7.1 showed [SYSTEM] for a disk TESTER's batch job
	// had mounted privately (testdata/vol194's E04).
	if d.Allocated() && c.RTL != nil {
		if env, found := c.RTL.FindProcess(d.PID); found {
			owner = fmt.Sprintf("%q", env.Process.Name)
		}
	}

	c.vmsRow("Error count", d.ErrCnt, "Operations completed", operations)
	c.vmsRow("Owner process", owner, "Owner UIC", c.uicText(ownerUIC))
	c.vmsRow("Owner process ID", fmt.Sprintf("%08X", d.PID), "Dev Prot", protectionText(protection))
	// A disk's buffer is its block, 512 bytes, unless DEFINE/DEVICE says
	// otherwise.
	bufSize := d.DevBufSize
	if bufSize == 0 {
		bufSize = 512
	}

	c.vmsRow("Reference count", c.referenceCount(d), "Default buffer size", bufSize)

	// The volume's owner and protection on a device another job has
	// allocated are refused to a process without SHARE privilege, as
	// VMS 7.1 refused TESTER's (testdata/vol148's J06): the message is
	// in their row's place, and the display goes on.
	refused := mounted && d.Allocated() && c.RTL != nil && !c.RTL.InTreeOf(d.PID) && !c.RTL.MayShareDevice()

	if live {
		c.showVolumeFull(d, volumeFigures{
			TotalBlocks: stats.TotalBlocks, FreeBlocks: stats.FreeBlocks,
			ClusterSize: uint32(stats.ClusterSize), MaxFiles: stats.MaxFiles,
		}, refused)
	}

	c.Printf("\n")

	if c.Mounts.IsMemory(d.Name) {
		c.showRAMDiskMemory(d.Name)
	}
}

// showVolumeFull is a mounted volume's part of SHOW DEVICE/FULL
// (showDiskDeviceFull): the drive's geometry, the volume's rows, and its
// status. With refused, the volume's owner and protection are
// SS$_DEVALLOC.
func (c *Context) showVolumeFull(d *iodev.Device, stats volumeFigures, refused bool) {
	tracks := uint32(0)
	if per := d.Sectors * d.Cylinders; per != 0 {
		tracks = (stats.TotalBlocks + per/2) / per
	}

	c.vmsRow("Total blocks", stats.TotalBlocks, "Sectors per track", d.Sectors)
	c.vmsRow("Total cylinders", d.Cylinders, "Tracks per cylinder", tracks)
	c.Printf("\n")

	label, _ := c.Mounts.CurrentLabel(d.Name)
	home, _ := c.Mounts.Home(d.Name)
	o, _ := c.Mounts.Ownership(d.Name)

	cache := `""`
	if system := c.Mounts.System(); system != "" {
		cache = fmt.Sprintf("%q", c.driveName(system)+"XQPCACHE")
	}

	c.vmsRow("Volume label", fmt.Sprintf("%q", strings.TrimSpace(label)), "Relative volume number", 0)
	c.vmsRow("Cluster size", stats.ClusterSize, "Transaction count", 1+c.Mounts.OpenFiles(d.Name))
	c.vmsRow("Free blocks", stats.FreeBlocks, "Maximum files allowed", stats.MaxFiles)
	c.vmsRow("Extend quantity", home.Extend, "Mount count", o.MountCount())
	// A volume marked for dismount has no mounts left: VMS 7.1 showed a
	// system volume marked as a process's (K01).
	status := mountStatus(o.Kind)
	if c.Mounts.MarkedForDismount(d.Name) {
		status = "Process"
	}

	c.vmsRow("Mount status", status, "Cache name", cache)
	c.vmsRow("Extent cache size", 64, "Maximum blocks in extent cache", stats.FreeBlocks/10)
	c.vmsRow("File ID cache size", 64, "Blocks currently in extent cache", 0)
	c.vmsRow("Quota cache size", 0, "Maximum buffers in FCP cache", 605)
	// The retention periods, when the volume has them (testdata/vol194's
	// B08).
	if home.RetainMin != 0 || home.RetainMax != 0 {
		c.vmsRow("Min ret. period", volumeDeltaText(home.RetainMin), "Max ret. period", volumeDeltaText(home.RetainMax))
	}

	if refused {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.SS_DEVALLOC))
	} else {
		c.vmsRow("Volume owner UIC", c.uicText(uint32(home.Owner)), "Vol Prot", volumeProtectionText(uint32(home.Protection)))
	}

	c.Printf("\n")
	c.wrapVolumeStatus(c.volumeStatus(d.Name, home) + ".")
}

// volumeStatus is SHOW DEVICE/FULL's Volume Status words for the volume
// on device, in VMS 7.1's order (testdata/vol194's A01, B10, B11, B13,
// D01): the mount's verification, protected subsystems, and unloading,
// then the volume's erase on delete and high-water marking, then the
// caching. A volume marked for dismount isn't subject to mount
// verification any longer, and tells a dismount's NOUNLOAD
// (testdata/mnt193b's K01). /WRITETHROUGH's "write-through caching
// enabled" is the DCL Dictionary's (unconfirmed: the probe's
// WRITETHROUGH was taken back before SHOW DEVICE).
func (c *Context) volumeStatus(device string, home rms.VolumeHome) string {
	state, _ := c.Mounts.MountState(device)
	marked := c.Mounts.MarkedForDismount(device)

	var words []string

	if state.MountVerification && !marked {
		words = append(words, "subject to mount verification")
	}

	if state.Subsystem {
		words = append(words, "protected subsystems enabled")
	}

	if state.NoUnload || c.Mounts.MarkedNoUnload(device) {
		words = append(words, "do not unload on dismount")
	}

	if home.Characteristics&ondisk.VchErase != 0 {
		words = append(words, "erase on delete")
	}

	if home.Characteristics&ondisk.VchNoHighWater == 0 {
		words = append(words, "file high-water marking")
	}

	if state.Writethrough {
		words = append(words, "write-through caching enabled")
	} else {
		words = append(words, "write-back caching enabled")
	}

	return strings.Join(words, ", ")
}

// wrapVolumeStatus writes SHOW DEVICE/FULL's "Volume Status:" sentence,
// wrapped at 80 columns as VMS 7.1 wrapped it, a word broken at a hyphen
// if it has one ("write-" and "back caching", K01's "write-back" whole
// on the first line when it fits), each line after the first indented
// six.
func (c *Context) wrapVolumeStatus(text string) {
	const width = 80

	line := "  Volume Status:  "
	words := strings.Fields(text)

	for i, w := range words {
		sep := " "
		if i == 0 {
			sep = ""
		}

		if len(line)+len(sep)+len(w) <= width {
			line += sep + w

			continue
		}

		// A hyphenated word may be broken after its hyphen.
		if h := strings.IndexByte(w, '-'); h > 0 && len(line)+len(sep)+h+1 <= width {
			c.Printf("%s\n", line+sep+w[:h+1])
			line = "      " + w[h+1:]

			continue
		}

		c.Printf("%s\n", line)
		line = "      " + w
	}

	c.Printf("%s\n", line)
}

// volumeProtectionText is a volume's protection mask as SHOW DEVICE/FULL
// shows it, "S:RWCD,O:RWCD,G:RWCD,W:RWCD": a file's categories and
// accesses, each bit denying read, write, create, and delete.
func volumeProtectionText(mask uint32) string {
	parts := make([]string, 0, 4)

	for i, category := range []string{"S", "O", "G", "W"} {
		field := mask >> (4 * i) & 0xF

		allowed := ""

		for bit, letter := range []string{"R", "W", "C", "D"} {
			if field&(1<<bit) == 0 {
				allowed += letter
			}
		}

		if allowed == "" {
			parts = append(parts, category)
		} else {
			parts = append(parts, category+":"+allowed)
		}
	}

	return strings.Join(parts, ",")
}

// volumeFigures are a mounted volume's sizes, as rms's VolumeStats gives
// them.
type volumeFigures struct {
	TotalBlocks, FreeBlocks, ClusterSize, MaxFiles uint32
}

// diskProtection is a disk's device protection as SHOW DEVICE/FULL shows
// it, VMS's default for a disk, "S:RWPL,O:RWPL,G:R,W" (testdata/mnt191's
// A01): system and owner may do anything, group read, world nothing.
const diskProtection = 0xFE00

// diskName is a disk's name as SHOW DEVICE shows it: with the node, as
// VMS shows a disk, which is available to the cluster ("SIMVAX$DUA2";
// testdata/mnt191's A01), and alone with no node.
func (c *Context) diskName(name string) string {
	if c.RTL != nil && c.RTL.NodeName != "" {
		return strings.ToUpper(c.RTL.NodeName) + "$" + name
	}

	return name
}

// wrapSentence prints SHOW DEVICE/FULL's sentence a word at a time, a
// line taking words while it stays within 80 columns, the lines after
// the first indented four, as VMS wraps it. A word that doesn't fit is
// broken after a hyphen when its part up to the hyphen does, as VMS 7.1
// broke "file-oriented" ("file-" ending one line, testdata/vol148's
// D01 and testdata/drv198's O06).
func (c *Context) wrapSentence(text string) {
	words := strings.Fields(text)
	line := words[0]

	for _, w := range words[1:] {
		if len(line)+1+len(w) <= 80 {
			line += " " + w

			continue
		}

		// The room left after the line and a blank, for the word's part.
		room := min(len(w), max(80-len(line)-1, 0))

		if i := strings.LastIndex(w[:room], "-"); i > 0 {
			c.Printf("%s %s\n", line, w[:i+1])

			line = "    " + w[i+1:]

			continue
		}

		c.Printf("%s\n", line)

		line = "    " + w
	}

	c.Printf("%s\n", line)
}

// mountStatus is SHOW DEVICE/FULL's "Mount status" of a volume of kind
// kind, VMS's words: Process for a private or shared volume, mounted for
// the job, Group, or System (testdata/vol148's M01, M02, M11, M12).
func mountStatus(kind rms.MountKind) string {
	switch kind {
	case rms.MountSystem:
		return "System"
	case rms.MountGroup:
		return "Group"
	default:
		return "Process"
	}
}

// showDiskOwner adds an allocated disk's owner to its SHOW DEVICE/FULL,
// as a record device's shows it: the process the device is allocated to,
// its UIC, and its PID (Decision 9). Every user is shown the owner, as
// one's own device is (unconfirmed).
func (c *Context) showDiskOwner(d *iodev.Device) {
	owner, uic := `""`, d.OwnUIC

	if c.RTL != nil {
		if env, found := c.RTL.FindProcess(d.PID); found {
			owner = fmt.Sprintf("%q", env.Process.Name)
			uic = env.Process.UIC
		}
	}

	c.Printf("\n")
	c.statRow("Owner process", owner, "Owner UIC", c.uicText(uic))
	c.Printf("    %-27s%12s\n", "Owner process ID", fmt.Sprintf("%08X", d.PID))
}

// showRAMDiskMemory adds govax's own lines to a RAM disk's SHOW
// DEVICE/FULL (docs/planning/PHASE-96 - RAM disk.md, Decision 7): the
// host memory the disk holds now, and every RAM disk's defined size
// against the limit (vax.ramdisk.limit), read now as DEFINE/DEVICE reads
// it:
//
//	Host memory in use          10240 KB    RAM disks total     20000 of 512000 blocks
func (c *Context) showRAMDiskMemory(device string) {
	defined, _ := c.Mounts.MemoryTotal()
	limit := ramDiskSetting(RAMDiskLimitSetting, DefaultRAMDiskLimit)

	c.statRow("Host memory in use", fmt.Sprintf("%d KB", c.Mounts.MemoryInUse(device)/1024),
		"RAM disks total", fmt.Sprintf("%d of %d blocks", defined, limit))
}

// statRow prints one line of SHOW DEVICE/FULL's two-column stat block:
// two label/value pairs, each label left-justified and its value
// right-justified within a fixed field width, approximating real VMS's
// own fixed-column layout closely enough to be readable without
// depending on byte-exact VMS field widths (which vary per specific
// field on genuine VMS output, e.g. the wider value field "Volume label"
// needs for its quoted string).
func (c *Context) statRow(label1 string, val1 any, label2 string, val2 any) {
	c.Printf("    %-27s%12v    %-27s%12v\n", label1, val1, label2, val2)
}

// The DEVCHAR bits SHOW DEVICE/FULL names, in bit order, which is the
// order VMS names them in.
var deviceCharacteristics = []struct {
	bit  uint32
	text string
}{
	{vmsdef.Symbols["DEV$M_REC"], "record-oriented device"},
	{vmsdef.Symbols["DEV$M_CCL"], "carriage control"},
	{vmsdef.Symbols["DEV$M_SHR"], "shareable"},
	{vmsdef.Symbols["DEV$M_MBX"], "mailbox device"},
}

// terminalProtection is the protection SHOW DEVICE/FULL shows for a
// terminal, VMS 7.1's for TTA0: (govax keeps none per terminal), and
// nullProtection NLA0:'s. A printer's is a terminal's, as VMS 7.1 showed
// LPA0:'s (testdata/prt161's D01).
const (
	terminalProtection = 0xFF00
	nullProtection     = 0
)

// showRecordDeviceFull prints SHOW DEVICE/FULL of a terminal, a printer,
// a mailbox, or the null device NLA0: in the layouts VMS 7.1 gave them
// (testdata/mp/probe2 and the author's notes, docs/planning/PHASE-45 - create
// and delete process.md; testdata/prt161's D01 for a printer), a blank line
// before and after:
//
//	Terminal TTA0:, device type unknown, is online, record-oriented device, carriage
//	    control.
//
//	    Error count                    0    Operations completed                  0
//	    Owner process                 ""    Owner UIC                      [SYSTEM]
//	    Owner process ID        00000000    Dev Prot              S:RWPL,O:RWPL,G,W
//	    Reference count                0    Default buffer size                  80
//
//	Device MBA11:, device type local memory mailbox, is online, record-oriented
//	    device, shareable, mailbox device.
//
//	Device NLA0:, device type null device, is online, record-oriented device,
//	    shareable, mailbox device.
//
// The sentence starts with "Terminal" for a terminal, "Printer" for a
// printer, and "Device" otherwise; the characteristics after "is online"
// come from DEVCHAR's bits; and it wraps a word at a time, a line taking
// words while it stays within 80 columns. The owner UIC is shown as
// uicText shows it, and the protection as protectionText does: a
// mailbox's own (its $CREMBX promsk), VMS's for a terminal, a printer,
// or NLA0:. The counts are the device's own: operations are counted as
// each $QIO completes. A printer adds its page and its characteristics
// (printerLines).
func (c *Context) showRecordDeviceFull(d *iodev.Device) {
	first := "Device"

	switch d.DevClass {
	case iodev.DeviceClassTT:
		first = "Terminal"
	case iodev.DeviceClassLP:
		first = "Printer"
	}

	phrases := []string{"device type " + recordDeviceTypeName(d), "is online"}

	if d.Allocated() {
		phrases = append(phrases, "allocated")
	}

	for _, ch := range deviceCharacteristics {
		if d.DevChar&ch.bit != 0 {
			phrases = append(phrases, ch.text)
		}
	}

	c.Printf("\n")
	c.wrapSentence(first + " " + d.Name + ":, " + strings.Join(phrases, ", ") + ".")
	c.Printf("\n")

	owner := `""`

	if d.PID != 0 && c.RTL != nil {
		if env, found := c.RTL.FindProcess(d.PID); found && env.Process.Name != "" {
			owner = fmt.Sprintf("%q", env.Process.Name)
		}
	}

	// A printer a started queue holds is its symbiont's (VMS 7.1's
	// "SYMBIONT_1", testdata/prt161's M12).
	if d.Allocated() && d.Holder != "" {
		owner = fmt.Sprintf("%q", d.Holder)
	}

	// The device's profile's protection (internal/corevms's
	// devprofile.go); without a system, its class's template's.
	protection := uint32(nullProtection)

	switch {
	case c.RTL != nil:
		protection = uint32(c.RTL.DeviceProfile(d.Name).Protection)
	case d.DevClass == iodev.DeviceClassTT || d.DevClass == iodev.DeviceClassLP:
		protection = terminalProtection
	}

	c.vmsRow("Error count", d.ErrCnt, "Operations completed", d.OpCnt)
	c.vmsRow("Owner process", owner, "Owner UIC", c.uicText(d.OwnUIC))
	c.vmsRow("Owner process ID", fmt.Sprintf("%08X", d.PID), "Dev Prot", protectionText(protection))
	c.vmsRow("Reference count", c.referenceCount(d), "Default buffer size", d.DevBufSize)

	if d.DevClass == iodev.DeviceClassLP {
		c.vmsRow("Page width", d.DevBufSize, "Page Length", d.DevDepend>>24)

		for _, line := range printerLines(d.DevDepend) {
			c.Printf("    %s\n", line)
		}
	}

	c.Printf("\n")
}

// recordDeviceTypeName is a terminal's, printer's, or mailbox's device
// type as SHOW DEVICE/FULL names it. Device types are numbered within
// each class: a mailbox's type 1 (DT$_MBX) is "local memory mailbox" and
// 3 the null device; a terminal's are the terminal types (VT100), and a
// printer's the printer types (LP11). Any other is "unknown", as VMS 7.1
// showed its TTA0:.
func recordDeviceTypeName(d *iodev.Device) string {
	if d.DevClass == iodev.DeviceClassMailbox {
		switch d.DevType {
		case 1:
			return "local memory mailbox"
		case iodev.DeviceTypeNull:
			return "null device"
		}

		return "unknown"
	}

	if d.DevClass == iodev.DeviceClassTT || d.DevClass == iodev.DeviceClassLP {
		if name, ok := iodev.DeviceTypeName(d.DevClass, d.DevType); ok {
			return name
		}
	}

	return "unknown"
}

// systemUIC is [1,4], the SYSTEM account's UIC.
const systemUIC = 1<<16 | 4

// referenceCount is d's reference count as SHOW DEVICE/FULL shows it:
// $GETDVI's DVI$_REFCNT, which counts an allocation and a disk's mount
// and open files with the channels, as VMS 7.1's did (testdata/dev192's
// B05).
func (c *Context) referenceCount(d *iodev.Device) uint32 {
	if c.RTL == nil {
		return d.RefCnt
	}

	return c.RTL.ReferenceCount(d)
}

// uicText is a UIC as SHOW DEVICE/FULL shows it: by its identifier where
// the rights database has one ("[TOM]" for TOM's terminal, the author's
// VMS system, 2026-12-06), with its group's identifier too when the group
// has one ("[PROT93,TESTER]", as VMS 7.1 showed a volume's owner,
// testdata/mnt193's D07; corevms's OwnerText), "[SYSTEM]" for [1,4]
// without a database, and otherwise "[group,member]" in octal, as VMS 7.1
// showed NLA0:'s [1,1].
func (c *Context) uicText(uic uint32) string {
	numeric := fmt.Sprintf("[%o,%o]", uic>>16, uic&0xFFFF)

	if c.RTL != nil {
		if text := c.RTL.OwnerText(uic); text != numeric {
			return text
		}
	}

	if uic == systemUIC {
		return "[SYSTEM]"
	}

	return numeric
}

// protectionText is a protection mask (corevms's uicprot.go: four 4-bit
// fields, System, Owner, Group, World, each bit denying read, write,
// logical, and physical access) as SHOW DEVICE/FULL shows it: each
// category's letter, then the accesses it allows as R, W, P, and L, as
// "S:RWPL,O:RWPL,G,W" shows a category allowed nothing.
func protectionText(mask uint32) string {
	parts := make([]string, 0, 4)

	for i, category := range []string{"S", "O", "G", "W"} {
		field := mask >> (4 * i) & 0xF

		allowed := ""

		for _, a := range []struct {
			bit    uint32
			letter string
		}{{1, "R"}, {2, "W"}, {8, "P"}, {4, "L"}} {
			if field&a.bit == 0 {
				allowed += a.letter
			}
		}

		if allowed == "" {
			parts = append(parts, category)
		} else {
			parts = append(parts, category+":"+allowed)
		}
	}

	return strings.Join(parts, ",")
}

// vmsRow prints one line of SHOW DEVICE/FULL in VMS's two columns: the
// first label and its value right-justified to 32 columns, then the
// second to 39, with four blanks between.
func (c *Context) vmsRow(label1 string, val1 any, label2 string, val2 any) {
	v1, v2 := fmt.Sprint(val1), fmt.Sprint(val2)

	c.Printf("    %s%*s    %s%*s\n", label1, 32-len(label1), v1, label2, 39-len(label2), v2)
}
