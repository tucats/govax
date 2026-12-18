package corevms

import (
	"testing"

	iodev "github.com/tucats/govax/internal/io"
)

// The cases here are VMS 7.1's, from testdata/dev192 (its B01 to B05 and
// C02): TESTER, [200,201] with only TMPMBX and NETMBX, asking for devices
// whose profiles are their classes' templates.

// stranger is a process outside the system group and the devices'
// owners' groups, with no privilege that reaches a device.
func stranger(t *testing.T, env *Environment) *Environment {
	t.Helper()

	return otherUser(t, env, uic(0o200, 0o201), privTMPMBX)
}

// TestAssignNeedsAccess: a device that isn't shareable needs read, write,
// or control access by its profile to be assigned (SS$_NOPRIV without);
// a shareable one asks nothing.
func TestAssignNeedsAccess(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	a := newArena(t, env)
	tt := defineTestDevice(env, "TTA3", iodev.DeviceClassTT)
	disk := defineTestDevice(env, "DUA2", iodev.DeviceClassDisk)
	disk.DevChar |= devShareable

	user := stranger(t, env)
	chanAdr := a.alloc(2)

	// The TERMINAL template gives group and world nothing.
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), chanAdr), ssNoPriv)

	if tt.RefCnt != 0 || tt.PID != 0 {
		t.Errorf("refused $ASSIGN left refcnt %d, owner %08X", tt.RefCnt, tt.PID)
	}

	// The DISK template gives the world nothing either, and a disk is
	// shareable: assigned whatever its profile.
	assignCall(t, user, a, "DUA2:", 0)

	// W:R is enough for a terminal: read, write, or control.
	tt.Security.Protection = 0xEF00 // S, O: all; G: none; W: read
	assignCall(t, user, a, "TTA3:", 0)

	if tt.PID != user.Process.PID {
		t.Errorf("TTA3: owned by %08X after $ASSIGN, want %08X", tt.PID, user.Process.PID)
	}

	// A privilege that reaches the system category lets one in.
	tt2 := defineTestDevice(env, "TTA4", iodev.DeviceClassTT)
	user.Process.CurrentPrivileges = privSYSPRV
	assignCall(t, user, a, "TTA4:", 0)

	if tt2.Security.Protection != protSystemOwners {
		t.Errorf("TTA4: protection %04X, want the template's", tt2.Security.Protection)
	}
}

// TestAssignOwnedByAnother: a device that isn't shareable and is owned
// by another process (a terminal someone is at, a printer's symbiont) is
// SS$_DEVALLOC, whatever its profile, before its profile is asked.
func TestAssignOwnedByAnother(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	a := newArena(t, env)
	tt := defineTestDevice(env, "TTA2", iodev.DeviceClassTT)
	tt.Security.Protection = 0 // W:RWPL, as B05 set TTA2:

	owner := newProcess(t, env)
	assignCall(t, owner, a, "TTA2:", 0)

	user := stranger(t, env)
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA2:"), a.alloc(2)), ssDevAlloc)

	// SHARE overrides an owner, not the profile.
	user.Process.CurrentPrivileges = privilegeBit("SHARE")
	assignCall(t, user, a, "TTA2:", 0)

	// A subprocess of the owner may.
	child := newProcess(t, env)
	child.Process.Owner = owner.Process.PID
	assignCall(t, child, a, "TTA2:", 0)
}

// TestAllocOrder: $ALLOC's refusals in VMS 7.1's order.
func TestAllocOrder(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	a := newArena(t, env)

	defineTestDevice(env, "LPA0", iodev.DeviceClassLP)
	mounted := defineTestDevice(env, "DUA1", iodev.DeviceClassDisk)
	mounted.DevChar |= devMounted | devShareable
	defineTestDevice(env, "DUA2", iodev.DeviceClassDisk).DevChar |= devShareable
	held := defineTestDevice(env, "TTA5", iodev.DeviceClassTT)
	held.Security.Protection = 0

	if _, ok := env.Devices.Find(nullDeviceName); !ok {
		defineTestDevice(env, nullDeviceName, iodev.DeviceClassNone).DevChar |= devShareable
	}

	// Permanent mailboxes, as the probe's were, their creator's channels
	// deassigned: one the world may use, and one closed to it. A third,
	// BUSY, keeps its creator's channel.
	creator := newProcess(t, env)
	creator.Process.UIC, creator.Process.CurrentPrivileges = uic(0o100, 1), privTMPMBX|privPRMMBX|privSYSNAM

	for _, m := range []struct {
		name   string
		promsk uint32
	}{{"OPEN", 0}, {"SHUT", 0xFF00}} {
		chanAdr := a.alloc(2)
		wantR0(t, callLNM(t, creator, serviceSysCrembx, 1, chanAdr, 0, 0, m.promsk, 0, a.desc(m.name)), ssNormal)
		wantR0(t, callLNM(t, creator, serviceSysDassgn, a.readLong(chanAdr)&0xFFFF), ssNormal)
	}

	wantR0(t, callLNM(t, creator, serviceSysCrembx, 0, a.alloc(2), 0, 0, 0, 0, a.desc("BUSY")), ssNormal)

	// Another process's channel to TTA5:, at W:RWPL.
	other := newProcess(t, env)
	other.Process.CurrentPrivileges = privilegeBit("SHARE")
	assignCall(t, other, a, "TTA5:", 0)
	held.PID = 0 // a channel, not an owner

	user := stranger(t, env)

	cases := []struct {
		name string
		want uint32
	}{
		{"LPA0", ssNoPriv},           // the PRINTER template
		{"DUA1", ssDevMount},         // mounted, before its profile
		{"DUA2", ssNoPriv},           // the DISK template, not mounted
		{nullDeviceName, ssDevAlloc}, // always in use
		{"OPEN", ssNormal},           // a mailbox may be allocated
		{"SHUT", ssNoPriv},
		{"BUSY", ssDevAlloc}, // another's channel (the Internals book, 18.2.1)
		{"TTA5", ssDevAlloc},
	}

	for _, c := range cases {
		if r0, _ := allocCall(t, user, a, c.name, 0, 0); r0 != c.want {
			t.Errorf("$ALLOC(%s) = %#x, want %#x", c.name, r0, c.want)
		}
	}

	// Once allocated, the owner's own second $ALLOC is DEVALRALLOC, and
	// another's DEVALLOC.
	if r0, _ := allocCall(t, user, a, "OPEN", 0, 0); r0 != ssDevAlrAlloc {
		t.Errorf("second $ALLOC(OPEN) = %#x, want SS$_DEVALRALLOC", r0)
	}

	if r0, _ := allocCall(t, other, a, "OPEN", 0, 0); r0 != ssDevAlloc {
		t.Errorf("another's $ALLOC(OPEN) = %#x, want SS$_DEVALLOC", r0)
	}
}

// TestOpenRecordDeviceNeedsAccess: RMS's and DCL's opens of an idle
// terminal or a printer ask the profile as $ASSIGN does: SS$_NOPRIV,
// which RMS reports as RMS$_PRV (B01's OPEN/WRITE of LPA0:).
func TestOpenRecordDeviceNeedsAccess(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	tt := defineTestDevice(env, "TTA6", iodev.DeviceClassTT)
	user := stranger(t, env)

	if _, _, st := user.OpenRecordDevice("TTA6:", fabFACGet|fabFACPut); st != ssNoPriv {
		t.Errorf("open of TTA6: = %#x, want SS$_NOPRIV", st)
	}

	tt.Security.Protection = 0

	dev, _, st := user.OpenRecordDevice("TTA6:", fabFACGet|fabFACPut)
	if st != ssNormal {
		t.Fatalf("open of TTA6: at W:RWPL = %#x", st)
	}

	dev.Close()
}
