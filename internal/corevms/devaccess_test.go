package corevms

import (
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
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

// TestDeallocateLeavesNoOwner: a device allocated and deallocated, with
// no channel to it left, has no owner: another process may assign it
// (testdata/dev192's B04, then C01: TESTER's ALLOCATE and DEALLOCATE of
// TTA1:, then its $ASSIGN in the next job). A device still held by a
// channel keeps its owner.
func TestDeallocateLeavesNoOwner(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	a := newArena(t, env)
	tt := defineTestDevice(env, "TTA6", iodev.DeviceClassTT)
	tt.Security.Protection = 0 // W:RWPL

	first := stranger(t, env)
	if st := first.DeallocateDevice("TTA6:"); st != ssDevNotAlloc {
		t.Fatalf("DEALLOCATE before ALLOCATE = %#x, want SS$_DEVNOTALLOC", st)
	}

	if _, st := first.AllocateDevice("TTA6:", false); st != ssNormal {
		t.Fatalf("ALLOCATE TTA6: = %#x", st)
	}

	if st := first.DeallocateDevice("TTA6:"); st != ssNormal {
		t.Fatalf("DEALLOCATE TTA6: = %#x", st)
	}

	if tt.PID != 0 {
		t.Errorf("TTA6: owned by %08X after DEALLOCATE, want no owner", tt.PID)
	}

	second := stranger(t, env)
	assignCall(t, second, a, "TTA6:", 0)

	// The second's channel holds TTA6: now; its own ALLOCATE and
	// DEALLOCATE leave it the channel's owner still.
	if _, st := second.AllocateDevice("TTA6:", false); st != ssNormal {
		t.Fatalf("second's ALLOCATE TTA6: = %#x", st)
	}

	tt.Deallocate()

	if tt.PID != second.Process.PID {
		t.Errorf("TTA6: owned by %08X with a channel to it, want %08X", tt.PID, second.Process.PID)
	}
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

// TestQIOAsksProfile: a terminal's reads need read access and its writes
// write access, asked at each $QIO, not when the channel was assigned;
// its physical reads and writes need PHY_IO whatever the profile; a
// refusal is $QIO's R0 (testdata/dev192's C01). The null device asks
// nothing.
func TestQIOAsksProfile(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	a := newArena(t, env)
	tt := defineTestDevice(env, "TTA3", iodev.DeviceClassTT)
	user := stranger(t, env)

	tt.Security.Protection = 0xEF00 // W:R
	ch := assignCall(t, user, a, "TTA3:", 0)
	text, iosb := a.str("x"), a.alloc(8)

	write := vmsdef.Symbols["IO$_WRITEVBLK"]
	logical := vmsdef.Symbols["IO$_WRITELBLK"]
	physical := vmsdef.Symbols["IO$_WRITEPBLK"]
	read := vmsdef.Symbols["IO$_READVBLK"] | vmsdef.Symbols["IO$M_TIMED"]

	wantR0(t, mbxQIO(t, user, 0, ch, write, iosb, 0, text, 1), ssNoPriv)
	wantR0(t, mbxQIO(t, user, 0, ch, logical, iosb, 0, text, 1), ssNoPriv)

	// W:W, the channel already assigned: writes now, reads no longer.
	tt.Security.Protection = 0xDF00
	wantR0(t, mbxQIO(t, user, 0, ch, write, iosb, 0, text, 1), ssNormal)
	wantR0(t, mbxQIO(t, user, 0, ch, logical, iosb, 0, text, 1), ssNormal)
	wantR0(t, mbxQIO(t, user, 0, ch, read, iosb, 0, a.alloc(8), 8), ssNoPriv)

	// W:RWPL: physical I/O still needs PHY_IO.
	tt.Security.Protection = 0x0F00
	wantR0(t, mbxQIO(t, user, 0, ch, physical, iosb, 0, text, 1), ssNoPriv)

	user.Process.CurrentPrivileges |= privPHYIO
	wantR0(t, mbxQIO(t, user, 0, ch, physical, iosb, 0, text, 1), ssNormal)

	// The null device asks nothing, whatever its profile.
	nla := defineTestDevice(env, "NLA0", iodev.DeviceClassMailbox)
	nla.DevType = iodev.DeviceTypeNull
	nla.Security.Protection = 0xFF00

	other := stranger(t, env)
	other.Process.CurrentPrivileges |= privilegeBit("SHARE")
	nl := assignCall(t, other, a, "NLA0:", 0)
	wantR0(t, mbxQIO(t, other, 0, nl, write, iosb, 0, text, 1), ssNormal)
}

// TestOwnConsoleTerminal: a single-user govax's process 1, logged in as
// a user outside the system group, owns the console's terminal, whether
// the terminal was defined before the login or after it (STARTUP.COM
// defines it after a VMINIT's), and may write to it.
func TestOwnConsoleTerminal(t *testing.T) {
	t.Parallel()

	for _, before := range []bool{true, false} {
		env, _ := fixture()
		a := newArena(t, env)
		env.Process.UIC, env.Process.CurrentPrivileges = uic(0o200, 1), privTMPMBX

		name := env.System.ConsoleDevice()

		var tt *iodev.Device
		if before {
			tt = defineTestDevice(env, name, iodev.DeviceClassTT)
		}

		env.OwnConsoleTerminal()

		if !before {
			tt = defineTestDevice(env, name, iodev.DeviceClassTT)
		}

		if tt.Security.Owner != env.Process.UIC || tt.PID != env.Process.PID || tt.OwnUIC != env.Process.UIC {
			t.Errorf("defined before the login %v: owner %o, PID %08X, OwnUIC %o", before, tt.Security.Owner, tt.PID, tt.OwnUIC)
		}

		ch := assignCall(t, env, a, name+":", 0)
		wantR0(t, mbxQIO(t, env, 0, ch, vmsdef.Symbols["IO$_WRITEVBLK"], a.alloc(8), 0, a.str("x"), 1), ssNormal)

		// Another user is refused it: it's the console user's.
		wantR0(t, callLNM(t, stranger(t, env), serviceSysAssign, a.desc(name+":"), a.alloc(2)), ssDevAlloc)
	}
}
