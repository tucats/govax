package corevms

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// The magtape driver (tapedriver.go).

// The tape function codes and statuses the tests use.
var (
	fnReadVBlkTape  = vmsdef.Symbols["IO$_READVBLK"]
	fnWriteVBlkTape = vmsdef.Symbols["IO$_WRITEVBLK"]
	fnWriteOF       = vmsdef.Symbols["IO$_WRITEOF"]
	modReverse      = vmsdef.Symbols["IO$M_REVERSE"]
)

// tapeFixture is a process with a channel to MUA0:, a TU81 with a blank
// reel in it, mounted foreign (writable as writable says) when mount is
// set. It returns the environment, an arena, the channel, and the drive.
func tapeFixture(t *testing.T, mount, writable bool) (*Environment, *arena, uint32, *iodev.Device) {
	t.Helper()

	env, _ := fixture()

	t.Cleanup(func() { _ = env.Mounts.DetachAll() })

	path := filepath.Join(t.TempDir(), "reel.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	d := env.Devices.Define("MUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassTape, DevType: 8, DevBufSize: 2048,
		DevDepend: 0x4C0})

	if _, err := env.Mounts.Attach("MUA0", rms.AttachOptions{Path: path, Tape: true}); err != nil {
		t.Fatal(err)
	}

	if mount {
		if err := env.Mounts.MountTapeForeign("MUA0", rms.TapeMount{Writable: writable}); err != nil {
			t.Fatal(err)
		}

		env.UpdateTapeDevice("MUA0")
	}

	a := newArena(t, env)

	return env, a, assignCall(t, env, a, "MUA0", uint32(registers.User)), d
}

// tapeQIO issues function fn (modifiers included) on channel ch with
// parameters p, and returns R0 and the IOSB.
func tapeQIO(t *testing.T, env *Environment, a *arena, ch, fn uint32, p ...uint32) (r0 uint32, st, n uint16, dep uint32) {
	t.Helper()

	iosb := a.alloc(8)
	q := qioArgs{channel: ch, function: fn, iosb: iosb}
	copy(q.p[:], p)

	r0 = callQIO(t, env, q)
	st, n, dep = readIOSB(a, iosb)

	return r0, st, n, dep
}

// countingBlock is n bytes counting up from seed.
func countingBlock(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i)
	}

	return b
}

// TestTapeDriver_readWrite writes two blocks and a tape mark to a tape
// mounted foreign, by a process with no privileges at all, and reads them
// back forward and in reverse: the data where the I/O manual puts it,
// overrun's part and full count, the tape mark's SS$_ENDOFFILE, and
// DEVDEPEND in the IOSB and on the device record.
func TestTapeDriver_readWrite(t *testing.T) {
	env, a, ch, d := tapeFixture(t, true, true)
	env.Process.CurrentPrivileges = 0

	if d.DevDepend != 0x8105C0 {
		t.Errorf("DEVDEPEND after the mount = %#x, want %#x (6250, BOT, bit 23)", d.DevDepend, 0x8105C0)
	}

	block1, block2 := countingBlock(100, 1), countingBlock(81, 0x40)
	buf1, buf2 := a.alloc(100), a.alloc(81)
	putBytes(t, env, buf1, block1)
	putBytes(t, env, buf2, block2)

	for _, w := range []struct {
		addr, size uint32
	}{{buf1, 100}, {buf2, 81}} {
		if r0, st, n, dep := tapeQIO(t, env, a, ch, fnWriteLBlk, w.addr, w.size); r0 != ssNormal || st != ssNormal ||
			uint32(n) != w.size || dep&mtBOT != 0 {
			t.Fatalf("WRITELBLK %d = R0 %#x, IOSB %#x %d %#x", w.size, r0, st, n, dep)
		}
	}

	if r0, st, _, _ := tapeQIO(t, env, a, ch, fnWriteLBlk, buf1, 13); r0 != ssBadParam || st != 0 {
		t.Errorf("WRITELBLK of 13 bytes = R0 %#x, IOSB %#x; want BADPARAM in R0", r0, st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnWriteOF); st != ssNormal {
		t.Fatalf("WRITEOF: %#x", st)
	}

	env.Mounts.TapeUnit("MUA0").Rewind()

	big := a.alloc(2048)

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadLBlk, big, 2048); st != ssNormal || n != 100 {
		t.Fatalf("READLBLK = %#x, %d", st, n)
	}

	if got := readBytes(t, env, big, 100); !bytes.Equal(got, block1) {
		t.Error("the first block read differs from the one written")
	}

	small := a.alloc(50)

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadVBlkTape, small, 50); uint32(st) != ssDataOverrun || n != 81 {
		t.Errorf("READVBLK of 81 bytes into 50 = %#x, %d; want DATAOVERUN, 81", st, n)
	}

	if got := readBytes(t, env, small, 50); !bytes.Equal(got, block2[:50]) {
		t.Error("an overrun's buffer doesn't hold the block's first part")
	}

	if _, st, n, dep := tapeQIO(t, env, a, ch, fnReadLBlk, big, 2048); uint32(st) != ssEndOfFile || n != 0 ||
		dep&mtEOF == 0 {
		t.Errorf("READLBLK of the tape mark = %#x, %d, DEVDEPEND %#x; want ENDOFFILE, 0, EOF", st, n, dep)
	}

	if d.DevDepend&mtEOF == 0 {
		t.Error("the device record's DEVDEPEND lacks EOF after the tape mark")
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, big, 2048); uint32(st) != ssEndOfFile {
		t.Errorf("reverse READLBLK of the tape mark = %#x, want ENDOFFILE", st)
	}

	// In reverse, the block ends at the top of the buffer: 81 bytes in a
	// buffer of 2048 begin at 2048-81.
	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, big, 2048); st != ssNormal || n != 81 {
		t.Fatalf("reverse READLBLK = %#x, %d", st, n)
	}

	if got := readBytes(t, env, big+2048-81, 81); !bytes.Equal(got, block2) {
		t.Error("a reverse read's block isn't at the top of the buffer")
	}

	// An overrun in reverse keeps the block's last part.
	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, small, 50); uint32(st) != ssDataOverrun || n != 100 {
		t.Errorf("reverse READLBLK of 100 bytes into 50 = %#x, %d", st, n)
	}

	if got := readBytes(t, env, small, 50); !bytes.Equal(got, block1[50:]) {
		t.Error("a reverse overrun's buffer doesn't hold the block's last part")
	}

	if _, st, n, dep := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, big, 2048); uint32(st) != ssEndOfFile || n != 0 ||
		dep&mtBOT == 0 {
		t.Errorf("reverse READLBLK at BOT = %#x, %d, %#x; want ENDOFFILE, 0, BOT", st, n, dep)
	}

	if r0, _, _, _ := tapeQIO(t, env, a, ch, fnReadLBlk, big, 13); r0 != ssBadParam {
		t.Errorf("READLBLK into 13 bytes = R0 %#x, want BADPARAM", r0)
	}
}

// TestTapeDriver_notMounted: a tape not mounted refuses logical I/O
// without LOG_IO or PHY_IO, and with it, SS$_DEVNOTMOUNT; virtual I/O is
// SS$_DEVNOTMOUNT whatever the privileges; physical I/O needs PHY_IO
// and a valid volume (SS$_VOLINV), and an empty drive is SS$_MEDOFL.
func TestTapeDriver_notMounted(t *testing.T) {
	env, a, ch, d := tapeFixture(t, false, false)
	buf := a.alloc(2048)
	all := env.Process.CurrentPrivileges

	checks := []struct {
		name   string
		privs  uint64
		fn     uint32
		r0, st uint32
	}{
		{"logical with neither", all &^ (privLOGIO | privPHYIO), fnReadLBlk, ssNoPriv, 0},
		{"logical with LOG_IO", all &^ privPHYIO, fnReadLBlk, ssNormal, ssDevNotMnt},
		{"virtual with neither", all &^ (privLOGIO | privPHYIO), fnReadVBlkTape, ssNormal, ssDevNotMnt},
		{"physical with LOG_IO", all &^ privPHYIO, fnReadPBlk, ssNoPriv, 0},
		{"physical, not valid", all, fnReadPBlk, ssNormal, ssVolInv},
	}

	for _, ck := range checks {
		env.Process.CurrentPrivileges = ck.privs

		if r0, st, _, _ := tapeQIO(t, env, a, ch, ck.fn, buf, 2048); r0 != ck.r0 || uint32(st) != ck.st {
			t.Errorf("%s: R0 %#x, IOSB %#x; want %#x, %#x", ck.name, r0, st, ck.r0, ck.st)
		}
	}

	if d.DevDepend != 0x4C0 {
		t.Errorf("an untouched drive's DEVDEPEND = %#x, want STARTUP.COM's %#x", d.DevDepend, 0x4C0)
	}

	env.Process.CurrentPrivileges = all

	if err := env.Mounts.Detach("MUA0"); err != nil {
		t.Fatal(err)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadPBlk, buf, 2048); uint32(st) != ssMedOfl {
		t.Errorf("physical read of an empty drive = %#x, want MEDOFL", st)
	}
}

// TestTapeDriver_physical: once the volume is valid, physical reads and
// writes work on a tape that isn't mounted.
func TestTapeDriver_physical(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, false, false)
	env.Mounts.TapeUnit("MUA0").PackAck()

	buf := a.alloc(20)
	putBytes(t, env, buf, countingBlock(20, 7))

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnWritePBlk, buf, 20); st != ssNormal || n != 20 {
		t.Fatalf("WRITEPBLK = %#x, %d", st, n)
	}

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadPBlk|modReverse, buf, 20); st != ssNormal || n != 20 {
		t.Errorf("reverse READPBLK = %#x, %d", st, n)
	}
}

// TestTapeDriver_noWrite: a tape mounted /NOWRITE refuses logical and
// virtual writes and tape marks with SS$_WRITLCK.
func TestTapeDriver_noWrite(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, true, false)
	buf := a.alloc(20)

	for _, fn := range []uint32{fnWriteLBlk, fnWriteVBlkTape, fnWriteOF} {
		if _, st, _, _ := tapeQIO(t, env, a, ch, fn, buf, 20); uint32(st) != ssWritLckTape {
			t.Errorf("function %#x on a /NOWRITE tape = %#x, want WRITLCK", fn, st)
		}
	}
}
