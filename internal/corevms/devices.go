package corevms

import (
	"errors"
	"sort"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// channel is one SYS$ASSIGN-created channel. Channel numbers count up
// by 8 starting at 8 (nextChannel += 8 before use), matching find_device's
// own convention.
type channel struct {
	Name    string
	Number  uint16
	Class   iodev.DeviceClass
	Flags   uint32
	Mode    uint32 // access mode assigned from ($ASSIGN's acmode, maximized)
	Mailbox string
	Device  *iodev.Device

	// acp is the file accessed on the channel by a disk IO$_ACCESS
	// (diskdriver.go), nil if none.
	acp *rms.ACPFile

	// tape is the file accessed on the channel by a tape IO$_ACCESS or
	// IO$_CREATE (tapeacp.go), nil if none.
	tape *rms.TapeFile

	// volLock is the device whose volume the channel has locked against
	// allocation (IO$_ACPCONTROL's FIB$C_LOCK_VOL, diskquota.go), "" if
	// none.
	volLock string
}

// findChannel looks up a channel by number, matching sys_getdviw's own
// linear scan of the channels list.
func (env *Environment) findChannel(number uint32) (*channel, bool) {
	for _, c := range env.channels {
		if uint32(c.Number) == number {
			return c, true
		}
	}

	return nil, false
}

// ChannelFile returns the file accessed on the process's channel number,
// for a service that reaches a file by channel ($CHANGE_ACL,
// $GET_SECURITY): status 0, SS$_IVCHAN for no such channel, or
// SS$_NOSUCHOBJECT for a channel with no file accessed (unconfirmed: the
// probe gave the services only channels with files).
func (env *Environment) ChannelFile(number uint32) (*rms.ACPFile, uint32) {
	c, ok := env.findChannel(number)

	switch {
	case !ok:
		return nil, vmsdef.Symbols["SS$_IVCHAN"]
	case c.acp == nil:
		return nil, vmsdef.Symbols["SS$_NOSUCHOBJECT"]
	}

	return c.acp, 0
}

// serviceSysAssign is SYS$ASSIGN: given a device name, creates and returns a
// channel number bound to that device. A device held by another process
// is SS$_DEVALLOC, and then one that isn't shareable is SS$_NOPRIV
// without read, write, or control access by its profile; a shareable one
// (a disk, a mailbox, NL:) asks nothing, its reads and writes asked at
// each $QIO (docs/planning/PHASE-192 - device security.md, Decision 5).
func serviceSysAssign(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) < 2 {
		return ssInsfArg, nil
	}

	if len(argv) > 5 {
		return ssTooManyArgs, nil
	}

	if argv[0] == 0 || argv[1] == 0 {
		return ssInsfArg, nil
	}

	name, ok, err := strGet(env, argv[0], 64)
	if err != nil {
		return ssAccVio, nil
	}

	if !ok {
		return ssBadParam, nil
	}

	device, st := env.deviceName(name)
	if st != 0 {
		return st, nil
	}

	dp, found := env.Devices.Find(device)
	if !found {
		return ssNoSuchDev, nil // VMS 7.1's for XYZ7: (testdata/lib55)
	}

	// A device another process holds is refused, unless env is a
	// subprocess of that process, at any depth (the Internals book,
	// section 18.1.1.1, step 1), or has SHARE privilege.
	if env.ownedByAnother(dp) {
		if st := env.requirePrivilege(ruleShareDevice); st != 0 {
			return st, nil
		}
	}

	if !env.mayAssign(dp) {
		return ssNoPriv, nil
	}

	// The channel number goes to argv[1]: check it can be written before
	// assigning anything.
	if err := env.mem.StoreWord(env.cpu, argv[1], 0); err != nil {
		return ssAccVio, nil
	}

	mbx, flags := "", uint32(0)

	if len(argv) > 3 && argv[3] != 0 {
		s, ok, err := strGet(env, argv[3], 255)
		if err != nil {
			return ssAccVio, nil
		}

		if !ok {
			return ssBadParam, nil
		}

		mbx = s
	}

	if len(argv) > 4 {
		flags = argv[4]
	}

	c := env.newChannel(name, dp, max(optArg(argv, 2)&3, uint32(env.cpu.PSL().CurMod())))
	c.Mailbox, c.Flags = mbx, flags
	_ = env.mem.StoreWord(env.cpu, argv[1], c.Number)

	return ssNormal, nil
}

// newChannel assigns a new channel to dp from access mode mode: $ASSIGN's
// work, shared with $CREMBX. Channel numbers count up by 8 from 8. The
// device's reference count goes up, and a device that isn't shareable
// (DEV$M_SHR clear) becomes this process's, as VMS's $ASSIGN allocates one
// implicitly. A shareable device (NLA0:, a disk) keeps its owner, as VMS
// 7.1's NLA0: did (testdata/svc113's GETCHN NLA0), and so does a mailbox:
// that stays the process that created it (mailbox.go), whose UIC its
// protection is checked against.
func (env *Environment) newChannel(name string, dp *iodev.Device, mode uint32) *channel {
	env.nextChannel += 8
	c := &channel{
		Name:   name,
		Number: uint16(env.nextChannel),
		Device: dp,
		Class:  dp.DevClass,
		Mode:   mode,
	}

	env.channels = append(env.channels, c)
	dp.RefCnt++

	if _, isMailbox := env.Mailboxes.For(dp); !isMailbox && dp.DevChar&devShareable == 0 {
		dp.PID = env.Process.PID
		dp.OwnUIC = env.Process.UIC
	}

	return c
}

// Status codes and $DEVDEF bits $ALLOC uses (docs/planning/PHASE-26 - more
// system services.md).
var (
	ssDevAlloc    = vmsdef.Symbols["SS$_DEVALLOC"]
	ssDevAlrAlloc = vmsdef.Symbols["SS$_DEVALRALLOC"]
	ssDevMount    = vmsdef.Symbols["SS$_DEVMOUNT"]
	ssIvStsFlg    = vmsdef.Symbols["SS$_IVSTSFLG"]
	ssNoDevAvl    = vmsdef.Symbols["SS$_NODEVAVL"]
	ssDevAssign   = vmsdef.Symbols["SS$_DEVASSIGN"]
	ssDevNotAlloc = vmsdef.Symbols["SS$_DEVNOTALLOC"]

	devMounted = vmsdef.Symbols["DEV$M_MNT"]
	devMailbox = vmsdef.Symbols["DEV$M_MBX"]

	devShareable = vmsdef.Symbols["DEV$M_SHR"]
)

// allocGeneric is $ALLOC's one flags bit: devnam names a device type
// (RA81, TU58, ...) rather than a device, and the first available device
// of that type is allocated.
const allocGeneric = 1

// maxDeviceNameLength is the longest devnam $ALLOC accepts (SS$_IVLOGNAM
// beyond it).
const maxDeviceNameLength = 63

// serviceSysAlloc is SYS$ALLOC: allocates a device to the calling process
// (env.Process) for its exclusive use, marking it DEV$M_ALL with the
// process's PID and the allocation's access mode. devnam may be a logical
// name. The device's full name, with the node's ("_NODE$DUA0:"), is
// returned through phylen/phybuf (both optional), as VMS 7.1's was
// (testdata/vol148's A03, dev192's B04). acmode is maximized with the
// caller's mode. flags bit 0 asks for the first available device of the
// type devnam names.
//
// A device already allocated to this process succeeds with
// SS$_DEVALRALLOC; one allocated to another PID fails with SS$_DEVALLOC.
// A mounted device or a mailbox fails with SS$_DEVMOUNT.
func serviceSysAlloc(env *Environment, argv []uint32) (uint32, error) {
	devnam, phylen, phybuf := optArg(argv, 0), optArg(argv, 1), optArg(argv, 2)
	acmode, flags := optArg(argv, 3), optArg(argv, 4)

	if flags&^allocGeneric != 0 {
		return ssIvStsFlg, nil
	}

	if devnam == 0 {
		return ssIvDevNam, nil
	}

	name, ok, err := strGet(env, devnam, maxDeviceNameLength)
	if err != nil {
		return ssAccVio, nil
	}

	if !ok || name == "" {
		return ssIvLogNam, nil
	}

	dp, status := env.allocateDevice(name, flags&allocGeneric != 0, max(acmode&3, uint32(env.cpu.PSL().CurMod())))
	if dp == nil {
		return status, nil
	}

	phyName := nodeDeviceName(env, dp)

	if phybuf != 0 {
		n, truncated, err := storeDescriptor(env, phybuf, phyName)
		if err != nil {
			return ssAccVio, nil
		}

		if phylen != 0 {
			if err := env.mem.StoreWord(env.cpu, phylen, n); err != nil {
				return ssAccVio, nil
			}
		}

		if truncated && status == ssNormal {
			status = ssBufferOvf
		}
	}

	return status, nil
}

// allocateDevice is $ALLOC's work: name (a logical name, translated, or
// a device's name; with generic, a device type) allocated to the process
// in access mode mode. It returns the device and SS$_NORMAL, or
// SS$_DEVALRALLOC if the process had it already; or nil and the status
// that refuses it.
func (env *Environment) allocateDevice(name string, generic bool, mode uint32) (*iodev.Device, uint32) {
	device, st := env.deviceName(name)
	if st != 0 {
		return nil, st
	}

	var dp *iodev.Device

	if generic {
		if dp, st = env.genericDevice(device); st != 0 {
			return nil, st
		}
	} else {
		found := false
		if dp, found = env.Devices.Find(device); !found {
			return nil, ssNoSuchDev
		}

		if st := env.allocatable(dp); st != 0 && st != ssDevAlrAlloc {
			return nil, st
		}
	}

	if dp.Allocated() {
		return dp, ssDevAlrAlloc
	}

	dp.Allocate(env.Process.PID, mode)

	return dp, ssNormal
}

// AllocateDevice is $ALLOC for DCL's ALLOCATE (internal/dclcmd), from
// supervisor mode, so that the allocation outlasts the image: name is a
// device's name, or a logical name for one, or with generic a device
// type (RD53). It returns the device's full name ("_NODE$DUA1:") and
// SS$_NORMAL or SS$_DEVALRALLOC, or "" and the refusal's status.
func (env *Environment) AllocateDevice(name string, generic bool) (string, uint32) {
	dp, st := env.allocateDevice(name, generic, uint32(dclMode))
	if dp == nil {
		return "", st
	}

	return nodeDeviceName(env, dp), st
}

// AllocatableDevices returns the names of the devices whose names begin
// with prefix ("DUA", "MD"), in name order, that the process could
// allocate now: DCL's ALLOCATE of a device name with no unit, which
// takes the first of them (the DCL Dictionary: "any device that
// satisfies the specified part of the name").
func (env *Environment) AllocatableDevices(prefix string) []string {
	var names []string

	prefix = strings.ToUpper(strings.TrimPrefix(strings.TrimSuffix(prefix, ":"), "_"))

	for _, d := range env.Devices.All() {
		if strings.HasPrefix(d.Name, prefix) && env.allocatable(d) == 0 {
			names = append(names, d.Name)
		}
	}

	sort.Strings(names)

	return names
}

// allocatable reports why the calling process can't allocate dp (0 if it
// can), in the order VMS 7.1 showed (testdata/dev192's B01 to B05):
// SS$_DEVALRALLOC if it already has; SS$_DEVALLOC if another process
// holds it; SS$_DEVMOUNT if it's mounted; SS$_NOPRIV without read, write,
// or control access by its profile; SS$_DEVALLOC if another process has
// a channel to it (NLA0:). A mailbox may be allocated.
func (env *Environment) allocatable(dp *iodev.Device) uint32 {
	if dp.Allocated() {
		if dp.PID == env.Process.PID {
			return ssDevAlrAlloc
		}

		return ssDevAlloc
	}

	if env.ownedByAnother(dp) {
		return ssDevAlloc
	}

	if dp.DevChar&devMounted != 0 {
		return ssDevMount
	}

	if env.Mounts != nil {
		if _, mounted := env.Mounts.Lookup(dp.Name); mounted {
			return ssDevMount
		}
	}

	if !env.mayUseDevice(dp, eventAlloc) {
		return ssNoPriv
	}

	if env.othersChannels(dp) {
		return ssDevAlloc
	}

	return 0
}

// genericDevice picks the device a generic $ALLOC of type typeName gets:
// the first unallocated, unmounted one, by name. A device the process
// already holds doesn't count as available. SS$_NODEVAVL if devices of
// that type exist but none is available, SS$_NOSUCHDEV if there are none.
func (env *Environment) genericDevice(typeName string) (*iodev.Device, uint32) {
	var candidates []*iodev.Device

	for _, d := range env.Devices.All() {
		if t, ok := iodev.DeviceTypeName(d.DevClass, d.DevType); ok && strings.EqualFold(t, typeName) {
			candidates = append(candidates, d)
		}
	}

	if len(candidates) == 0 {
		return nil, ssNoSuchDev
	}

	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })

	for _, d := range candidates {
		if env.allocatable(d) == 0 {
			return d, 0
		}
	}

	return nil, ssNoDevAvl
}

// serviceSysDalloc is SYS$DALLOC: deallocates a device the calling
// process allocated. acmode is maximized with the caller's mode, and only
// an allocation made in that mode or a less privileged one may be
// released (SS$_NOPRIV otherwise). A device the process still has a
// channel to stays allocated (SS$_DEVASSIGN); deallocating a mailbox
// succeeds without doing anything.
//
// With devnam omitted, every device the process allocated in acmode or a
// less privileged mode is deallocated, silently skipping any it can't
// release, and the call succeeds.
func serviceSysDalloc(env *Environment, argv []uint32) (uint32, error) {
	devnam := optArg(argv, 0)
	mode := max(optArg(argv, 1)&3, uint32(env.cpu.PSL().CurMod()))

	if devnam == 0 {
		env.deallocateAll(mode)

		return ssNormal, nil
	}

	name, ok, err := strGet(env, devnam, maxDeviceNameLength)
	if err != nil {
		return ssAccVio, nil
	}

	if !ok || name == "" {
		return ssIvLogNam, nil
	}

	device, st := env.deviceName(name)
	if st != 0 {
		return st, nil
	}

	return env.deallocateDevice(device, mode), nil
}

// deallocateDevice is $DALLOC of the device named device (translated
// already) from access mode mode. A device with a volume mounted on it
// stays allocated, as the Internals book requires (section 18.2.2: the
// device must not be mounted), with SS$_DEVMOUNT. That comes before the
// access mode's check: a plain MOUNT allocates the device from a more
// privileged mode than DCL's, and VMS V7.1's DEALLOCATE of the device
// it mounted was DEVMOUNT, not NOPRIV (testdata/mu151's case V02). Where
// SS$_DEVASSIGN comes among them is unconfirmed.
func (env *Environment) deallocateDevice(device string, mode uint32) uint32 {
	dp, found := env.Devices.Find(device)
	if !found {
		return ssNoSuchDev
	}

	switch {
	case dp.DevChar&devMailbox != 0:
		return ssNormal
	case !dp.Allocated() || dp.PID != env.Process.PID:
		return ssDevNotAlloc
	case env.isMounted(dp):
		return ssDevMount
	case dp.AllocMode < mode:
		return ssNoPriv
	case env.hasChannel(dp):
		return ssDevAssign
	}

	dp.Deallocate()

	return ssNormal
}

// DeallocateDevice is $DALLOC for DCL's DEALLOCATE, from supervisor
// mode: name is a device's name or a logical name for one. It returns
// SS$_NORMAL or the refusal's status.
func (env *Environment) DeallocateDevice(name string) uint32 {
	device, st := env.deviceName(name)
	if st != 0 {
		return st
	}

	return env.deallocateDevice(device, uint32(dclMode))
}

// DeallocateAllDevices is DEALLOCATE/ALL: $DALLOC with no device name,
// from supervisor mode.
func (env *Environment) DeallocateAllDevices() {
	env.deallocateAll(uint32(dclMode))
}

// isMounted reports whether a volume is mounted on dp.
func (env *Environment) isMounted(dp *iodev.Device) bool {
	if env.Mounts == nil {
		return false
	}

	_, mounted := env.Mounts.Lookup(dp.Name)

	return mounted
}

// serviceSysDassgn is SYS$DASSGN: releases a channel $ASSIGN created.
// Only the low word of chan counts; 0 is SS$_IVCHAN. A channel that isn't
// assigned, or was assigned from a more privileged access mode than the
// caller's, is SS$_NOPRIV, as the manual says. Releasing it cancels its
// pending I/O requests and attention ASTs, closes a file accessed on it,
// and drops the device's reference count (releaseChannel).
func serviceSysDassgn(env *Environment, argv []uint32) (uint32, error) {
	number := optArg(argv, 0) & 0xFFFF
	if number == 0 {
		return ssIvChan, nil
	}

	c, found := env.findChannel(number)
	if !found || c.Mode < uint32(env.cpu.PSL().CurMod()) {
		return ssNoPriv, nil
	}

	env.releaseChannel(c)

	return ssNormal, nil
}

// releaseChannel removes c from the process's channels and drops its
// device reference. Its pending I/O requests are cancelled (SS$_CANCEL),
// as are its CTRL/C and CTRL/Y ASTs, and a mailbox whose last channel
// this was may be deleted (releaseMailbox).
func (env *Environment) releaseChannel(c *channel) {
	env.cancelIO(c)
	env.deaccessChannel(c)
	env.disarmChannel(c.Number)

	for i, ch := range env.channels {
		if ch == c {
			env.channels = append(env.channels[:i], env.channels[i+1:]...)

			break
		}
	}

	d := c.Device
	if d.RefCnt > 0 {
		d.RefCnt--
	}

	if _, isMailbox := env.Mailboxes.For(d); d.RefCnt == 0 && !d.Allocated() && !isMailbox {
		d.PID = 0
	}

	env.releaseMailbox(d)
}

// deassignUserChannels is image rundown's channel step: VMS deassigns the
// channels an image assigned from user mode when it exits.
func (env *Environment) deassignUserChannels() {
	for _, c := range append([]*channel(nil), env.channels...) {
		if c.Mode == uint32(registers.User) {
			env.releaseChannel(c)
		}
	}
}

// hasChannel reports whether the process has a channel assigned to d.
func (env *Environment) hasChannel(d *iodev.Device) bool {
	for _, c := range env.channels {
		if c.Device == d {
			return true
		}
	}

	return false
}

// deallocateUserDevices is image rundown's device step: VMS deallocates
// the devices an image allocated in user mode when the image exits — the
// same as $DALLOC with no device name at user mode, so a device the
// process still has a (more privileged) channel to stays allocated.
func (env *Environment) deallocateUserDevices() {
	env.deallocateAll(uint32(registers.User))
}

// deallocateAll releases every device the process allocated in mode or a
// less privileged one, except those it still has a channel to, and,
// but at the process's deletion (kernel mode), those with a volume
// mounted on them.
func (env *Environment) deallocateAll(mode uint32) {
	for _, d := range env.Devices.All() {
		if d.Allocated() && d.PID == env.Process.PID && d.AllocMode >= mode && !env.hasChannel(d) &&
			(mode == uint32(registers.Kernel) || !env.isMounted(d)) {
			d.Deallocate()
		}
	}
}

func registerDeviceServices(t *ServiceTable) {
	t.Register("SYS$ASSIGN", serviceSysAssign)
	t.Register("SYS$ALLOC", serviceSysAlloc)
	t.Register("SYS$DALLOC", serviceSysDalloc)
	t.Register("SYS$DASSGN", serviceSysDassgn)
}

// DeviceNamed reports whether name, a device's name with its colon and
// perhaps a logical name, is a device the system has: an object of class
// DEVICE for the security services (internal/securertl). A name with
// anything after its device, a file's, isn't one.
func (env *Environment) DeviceNamed(name string) bool {
	name = strings.TrimSpace(name)
	if !strings.HasSuffix(name, ":") || strings.ContainsAny(name, "[]<>;") || strings.Count(name, ":") != 1 {
		return false
	}

	device, st := env.deviceName(name)
	if st != 0 {
		return false
	}

	_, found := env.Devices.Find(strings.TrimPrefix(device, "_"))

	return found
}

// deviceName translates a $ASSIGN/$GETDVI device name through its logical
// names (SYS$OUTPUT becomes TTA0, as on VMS) into a physical device name
// for Devices.Find; a leading "_" suppresses translation
// (docs/planning/PHASE-25 - logical names.md). A name that can't be translated is
// reported as its lnm status (SS$_TOOMANYLNAM), and one that names no device at
// all as SS$_IVDEVNAM.
func (env *Environment) deviceName(name string) (string, uint32) {
	device, err := rms.PhysicalDevice(env.Logicals, name)
	if err != nil {
		var lne *rms.LogicalNameError
		if errors.As(err, &lne) {
			st, _ := lnmStatus(lne.Err)

			return "", st
		}

		return "", ssIvDevNam
	}

	// A full device name has the node's name in front, as NAM$T_DVI
	// and $GETDVI's DVI$_FULLDEVNAM write it ("_GOVAX$DUA1"): this node's
	// devices are its own.
	if node := strings.ToUpper(env.NodeName) + "$"; env.NodeName != "" &&
		strings.HasPrefix(strings.ToUpper(strings.TrimPrefix(device, "_")), node) {
		device = strings.TrimPrefix(device, "_")[len(node):]
	}

	// NL: is the generic name of the null device.
	if device == "NL" {
		device = nullDeviceName
	}

	// A device's name is letters, digits, and "$": VMS 7.1's $GETDVIW and
	// $ASSIGN of PPF71_IN, a name that wasn't defined, were SS$_IVDEVNAM
	// (testdata/ppf71's D2), where a well-formed name no device has is
	// SS$_NOSUCHDEV.
	if !validDeviceName(strings.TrimPrefix(device, "_")) {
		return "", ssIvDevNam
	}

	return device, 0
}

// validDeviceName reports whether device, a physical device name without
// its underscore or colon, is made of letters, digits, and "$" only.
func validDeviceName(device string) bool {
	for i := range len(device) {
		ch := device[i]
		if !(ch >= 'A' && ch <= 'Z') && !(ch >= 'a' && ch <= 'z') && !(ch >= '0' && ch <= '9') && ch != '$' {
			return false
		}
	}

	return device != ""
}

// assignFileChannel is RMS's user file open (FAB$V_UFO, rms/ufo.go): it
// assigns a channel to device, at the caller's access mode, with the file
// f accessed on it, as though the program had assigned it and done an
// IO$_ACCESS. It returns the channel's number, or SS$_IVDEVNAM if there's
// no such device.
func (env *Environment) assignFileChannel(device string, f *rms.ACPFile) (uint16, uint32) {
	dp, found := env.Devices.Find(device)
	if !found {
		return 0, ssIvDevNam
	}

	c := env.newChannel(device, dp, uint32(env.cpu.PSL().CurMod()))
	c.acp = f

	return c.Number, ssNormal
}
