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

	// In reverse, the block fills the buffer from its start, in the
	// order it is on the tape, as VMS 7.1 read it (testdata/drv198's
	// R02).
	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, big, 2048); st != ssNormal || n != 81 {
		t.Fatalf("reverse READLBLK = %#x, %d", st, n)
	}

	if got := readBytes(t, env, big, 81); !bytes.Equal(got, block2) {
		t.Error("a reverse read's block isn't at the start of the buffer")
	}

	// An overrun in reverse keeps the block's first part.
	if _, st, n, dep := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, small, 50); uint32(st) != ssDataOverrun ||
		n != 100 || dep&mtBOT != 0 {
		t.Errorf("reverse READLBLK of 100 bytes into 50 = %#x, %d, %#x; want DATAOVERUN, 100, no BOT", st, n, dep)
	}

	if got := readBytes(t, env, small, 50); !bytes.Equal(got, block1[:50]) {
		t.Error("a reverse overrun's buffer doesn't hold the block's first part")
	}

	if _, st, n, dep := tapeQIO(t, env, a, ch, fnReadLBlk|modReverse, big, 2048); uint32(st) != ssEndOfFile || n != 0 ||
		dep&mtBOT == 0 {
		t.Errorf("reverse READLBLK at BOT = %#x, %d, %#x; want ENDOFFILE, 0, BOT", st, n, dep)
	}

	if r0, _, _, _ := tapeQIO(t, env, a, ch, fnReadLBlk, big, 13); r0 != ssBadParam {
		t.Errorf("READLBLK into 13 bytes = R0 %#x, want BADPARAM", r0)
	}

	// A transfer of no bytes is done at once, DEVDEPEND 0 (R01, W01).
	for _, fn := range []uint32{fnReadLBlk, fnWriteLBlk} {
		if r0, st, n, dep := tapeQIO(t, env, a, ch, fn, big, 0); r0 != ssNormal || st != ssNormal || n != 0 || dep != 0 {
			t.Errorf("function %#x of 0 bytes = R0 %#x, IOSB %#x %d %#x; want NORMAL, NORMAL 0 0", fn, r0, st, n, dep)
		}
	}
}

// TestTapeDriver_notMounted: a tape not mounted refuses logical I/O
// without LOG_IO or PHY_IO, and with it, until the volume is valid,
// SS$_VOLINV; virtual I/O is $QIO's SS$_NOPRIV whatever the privileges;
// physical I/O needs PHY_IO, and is SS$_MEDOFL until the volume is
// valid, a reel in the drive or not (testdata/drv198's V01 and Y01).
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
		{"logical with LOG_IO", all &^ privPHYIO, fnReadLBlk, ssNormal, ssVolInv},
		{"virtual with neither", all &^ (privLOGIO | privPHYIO), fnReadVBlkTape, ssNoPriv, 0},
		{"virtual with both", all, fnReadVBlkTape, ssNoPriv, 0},
		{"physical with LOG_IO", all &^ privPHYIO, fnReadPBlk, ssNoPriv, 0},
		{"physical, not valid", all, fnReadPBlk, ssNormal, ssMedOfl},
		{"NOP, not valid", all, vmsdef.Symbols["IO$_NOP"], ssNormal, ssMedOfl},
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

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadLBlk, buf, 2048); uint32(st) != ssVolInv {
		t.Errorf("logical read of an empty drive = %#x, want VOLINV", st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnPackAck); uint32(st) != ssMedOfl {
		t.Errorf("PACKACK of an empty drive = %#x, want MEDOFL", st)
	}
}

// TestTapeDriver_physical: once the volume is valid, physical reads and
// writes work on a tape that isn't mounted, and the first record
// written at BOT sets the density to 6250 (testdata/drv198's V02).
func TestTapeDriver_physical(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, false, false)

	if _, st, _, dep := tapeQIO(t, env, a, ch, fnPackAck); st != ssNormal || dep != 0x8104C0 {
		t.Fatalf("PACKACK = %#x, %#x; want NORMAL, %#x", st, dep, 0x8104C0)
	}

	buf := a.alloc(20)
	putBytes(t, env, buf, countingBlock(20, 7))

	if _, st, n, dep := tapeQIO(t, env, a, ch, fnWritePBlk, buf, 20); st != ssNormal || n != 20 || dep != 0x8005C0 {
		t.Fatalf("WRITEPBLK = %#x, %d, %#x; want NORMAL, 20, %#x", st, n, dep, 0x8005C0)
	}

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadPBlk|modReverse, buf, 20); st != ssNormal || n != 20 {
		t.Errorf("reverse READPBLK = %#x, %d", st, n)
	}
}

// TestTapeDriver_noWrite: a tape mounted /NOWRITE refuses writes, tape
// marks, and erases with $QIO's SS$_WRITLCK, whatever their kind
// (testdata/drv198's O05).
func TestTapeDriver_noWrite(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, true, false)
	buf := a.alloc(20)

	for _, fn := range []uint32{fnWriteLBlk, fnWriteVBlkTape, fnWritePBlk, fnWriteOF, fnDSE} {
		if r0, _, _, _ := tapeQIO(t, env, a, ch, fn, buf, 20); r0 != ssWritLckTape {
			t.Errorf("function %#x on a /NOWRITE tape = R0 %#x, want WRITLCK", fn, r0)
		}
	}
}

// The positioning and volume function codes.
var (
	fnSkipRecord = vmsdef.Symbols["IO$_SKIPRECORD"]
	fnSkipFile   = vmsdef.Symbols["IO$_SKIPFILE"]
	fnRewind     = vmsdef.Symbols["IO$_REWIND"]
	fnUnload     = vmsdef.Symbols["IO$_UNLOAD"]
	fnRewindOff  = vmsdef.Symbols["IO$_REWINDOFF"]
	fnAvailable  = vmsdef.Symbols["IO$_AVAILABLE"]
	fnPackAck    = vmsdef.Symbols["IO$_PACKACK"]
	fnDSE        = vmsdef.Symbols["IO$_DSE"]
	fnFlush      = vmsdef.Symbols["IO$_FLUSH"]
	modErase     = vmsdef.Symbols["IO$M_ERASE"]
	modRetension = vmsdef.Symbols["IO$M_RETENSION"]
)

// writeTape writes, through the driver, a block of size bytes for each
// positive entry of layout and a tape mark for each 0, then rewinds.
func writeTape(t *testing.T, env *Environment, a *arena, ch uint32, layout ...int) {
	t.Helper()

	buf := a.alloc(2048)

	for _, size := range layout {
		fn, p := fnWriteOF, []uint32(nil)
		if size > 0 {
			fn, p = fnWriteLBlk, []uint32{buf, uint32(size)}
		}

		if _, st, _, _ := tapeQIO(t, env, a, ch, fn, p...); st != ssNormal {
			t.Fatalf("writing the layout: %#x", st)
		}
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnRewind); st != ssNormal {
		t.Fatalf("IO$_REWIND: %#x", st)
	}
}

// TestTapeDriver_skips: SKIPRECORD and SKIPFILE's statuses and counts
// (negative counts in P1, a tape mark one more, the logical end of the
// volume), as the I/O manual's 3.3.4 to 3.3.5.1 have them and VMS 7.1
// gave them (testdata/drv198's K01 and K02: SKIPRECORD crosses the
// second of the two marks at the logical end; BOT isn't counted).
func TestTapeDriver_skips(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, true, true)
	writeTape(t, env, a, ch, 20, 20, 20, 0, 30, 0, 0)

	minus := func(n int) uint32 { return uint32(int32(-n)) }

	checks := []struct {
		name string
		fn   uint32
		p1   uint32
		st   uint32
		n    uint16
	}{
		{"SKIPRECORD 2", fnSkipRecord, 2, ssNormal, 2},
		{"SKIPRECORD 5 to the tape mark", fnSkipRecord, 5, ssEndOfFile, 2},
		{"SKIPRECORD -5 back over it", fnSkipRecord, minus(5), ssEndOfFile, 1},
		{"SKIPRECORD -5 to BOT", fnSkipRecord, minus(5), ssNormal, 3},
		{"SKIPFILE 5 to the logical end", fnSkipFile, 5, ssEndOfVolume, 2},
		{"SKIPFILE 1 there", fnSkipFile, 1, ssEndOfVolume, 0},
		{"SKIPRECORD 1 there", fnSkipRecord, 1, ssEndOfFile, 1},
		{"SKIPFILE -1", fnSkipFile, minus(1), ssNormal, 1},
		{"SKIPFILE -5 to BOT", fnSkipFile, minus(5), ssNormal, 2},
	}

	for _, ck := range checks {
		if _, st, n, _ := tapeQIO(t, env, a, ch, ck.fn, ck.p1); uint32(st) != ck.st || n != ck.n {
			t.Errorf("%s = %#x, %d; want %#x, %d", ck.name, st, n, ck.st, ck.n)
		}
	}
}

// TestTapeDriver_volume: PACKACK, AVAILABLE, the unloads, DSE and
// IO$M_ERASE, FLUSH, and RETENSION refused, as VMS 7.1 gave them
// (testdata/drv198's N01, X01, Z01, and T01).
func TestTapeDriver_volume(t *testing.T) {
	env, a, ch, d := tapeFixture(t, true, true)
	writeTape(t, env, a, ch, 20, 20, 0)
	buf := a.alloc(2048)

	if r0, st, _, _ := tapeQIO(t, env, a, ch, fnRewind|modRetension); r0 != ssNormal || uint32(st) != ssIllIoFunc {
		t.Errorf("REWIND with RETENSION: R0 %#x, IOSB %#x; want NORMAL, ILLIOFUNC", r0, st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnFlush); st != ssNormal {
		t.Errorf("FLUSH: %#x", st)
	}

	// DSE after the first block: an end-of-medium marker there, and the
	// tape rewound, though BOT isn't reported.
	tapeQIO(t, env, a, ch, fnSkipRecord, 1)

	if _, st, _, dep := tapeQIO(t, env, a, ch, fnDSE); st != ssNormal || dep&mtBOT != 0 {
		t.Errorf("DSE = %#x, DEVDEPEND %#x; want NORMAL, BOT not reported", st, dep)
	}

	tapeQIO(t, env, a, ch, fnSkipRecord, 1)

	if _, st, _, dep := tapeQIO(t, env, a, ch, fnReadLBlk, buf, 2048); uint32(st) != ssParity || dep&mtLost == 0 {
		t.Errorf("a read past the erase = %#x, %#x; want PARITY, LOST", st, dep)
	}

	// With the position lost, a read tries again, and LOST stays.
	if _, st, _, dep := tapeQIO(t, env, a, ch, fnReadLBlk, buf, 2048); uint32(st) != ssParity || dep&mtLost == 0 {
		t.Errorf("a read with the position lost = %#x, %#x; want PARITY, LOST", st, dep)
	}

	// A rewind finds the position again, and an erase there works.
	if _, st, _, dep := tapeQIO(t, env, a, ch, fnRewind); st != ssNormal || dep&(mtLost|mtBOT) != mtBOT {
		t.Errorf("REWIND with the position lost = %#x, %#x; want NORMAL, BOT", st, dep)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnWriteLBlk|modErase); st != ssNormal {
		t.Errorf("WRITELBLK with ERASE = %#x", st)
	}

	// AVAILABLE ends the volume's validity: a logical read is then
	// VOLINV and a physical one MEDOFL, which also hides BOT, until
	// PACKACK.
	if _, st, _, dep := tapeQIO(t, env, a, ch, fnAvailable); st != ssNormal || dep&mtBOT == 0 {
		t.Errorf("AVAILABLE: %#x, %#x; want NORMAL, BOT", st, dep)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadLBlk, buf, 2048); uint32(st) != ssVolInv {
		t.Errorf("a logical read after AVAILABLE = %#x, want VOLINV", st)
	}

	if _, st, _, dep := tapeQIO(t, env, a, ch, fnReadPBlk, buf, 2048); uint32(st) != ssMedOfl || dep&mtBOT != 0 {
		t.Errorf("a physical read after AVAILABLE = %#x, %#x; want MEDOFL, BOT not reported", st, dep)
	}

	if d.DevSts&tapeStsValid == 0 {
		t.Errorf("DEVSTS after AVAILABLE = %#x, want %#x still", d.DevSts, tapeStsValid)
	}

	if _, st, _, dep := tapeQIO(t, env, a, ch, fnPackAck); st != ssNormal || dep&mtBOT == 0 {
		t.Errorf("PACKACK: %#x, %#x; want NORMAL, BOT", st, dep)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnUnload); st != ssNormal {
		t.Errorf("UNLOAD: %#x", st)
	}

	if _, ok := env.Mounts.AttachmentOf("MUA0"); ok {
		t.Error("the reel is still in the drive after UNLOAD")
	}

	// The density is what it was (T01).
	if d.DevDepend != 0x8005C0 {
		t.Errorf("DEVDEPEND after the unload = %#x, want %#x", d.DevDepend, 0x8005C0)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnRewindOff); uint32(st) != ssVolInv {
		t.Errorf("REWINDOFF of an empty drive = %#x, want VOLINV", st)
	}
}

// The sense and set function codes (IO$_SENSEMODE and IO$_SETMODE are
// qio_test.go's).
var (
	fnSenseChar = vmsdef.Symbols["IO$_SENSECHAR"]
	fnSetChar   = vmsdef.Symbols["IO$_SETCHAR"]
)

// TestTapeDriver_senseAndSet: the characteristics in the IOSB and in a
// buffer of 4, 8, or 12 bytes; the density a sense and a set report;
// the buffer size SETMODE and SETCHAR set; and the privileges (SENSECHAR
// and SETCHAR PHY_IO or LOG_IO, the mode functions none on a tape
// mounted foreign), as VMS 7.1 gave them (testdata/drv198's P01 and
// X01).
func TestTapeDriver_senseAndSet(t *testing.T) {
	env, a, ch, d := tapeFixture(t, true, true)
	d.DevDepend2 = 0x104
	all := env.Process.CurrentPrivileges
	env.Process.CurrentPrivileges = 0

	if _, st, n, dep := tapeQIO(t, env, a, ch, fnSenseMode); st != ssNormal || n != 0 || dep != 0x8104C0 {
		t.Errorf("SENSEMODE = %#x, %d, %#x; want NORMAL, 0, %#x", st, n, dep, 0x8104C0)
	}

	buf := a.alloc(12)

	for _, size := range []uint32{4, 8, 12} {
		putBytes(t, env, buf, make([]byte, 12))

		if _, st, _, _ := tapeQIO(t, env, a, ch, fnSenseMode, buf, size); st != ssNormal {
			t.Fatalf("SENSEMODE into %d bytes: %#x", size, st)
		}

		want := []uint32{2 | 8<<8 | 2048<<16, 0x8104C0, 0}
		if size == 12 {
			want[2] = 0x104
		}

		for i, w := range want {
			if got := a.readLong(buf + uint32(4*i)); got != w {
				t.Errorf("SENSEMODE into %d bytes: longword %d = %#x, want %#x", size, i, got, w)
			}
		}
	}

	if r0, _, _, _ := tapeQIO(t, env, a, ch, fnSenseChar); r0 != ssNoPriv {
		t.Errorf("SENSECHAR without PHY_IO or LOG_IO: R0 %#x, want NOPRIV", r0)
	}

	env.Process.CurrentPrivileges = privilegeBit("LOG_IO")

	if r0, st, _, _ := tapeQIO(t, env, a, ch, fnSenseChar); r0 != ssNormal || st != ssNormal {
		t.Errorf("SENSECHAR with LOG_IO on a tape mounted foreign: R0 %#x, IOSB %#x", r0, st)
	}

	env.Process.CurrentPrivileges = 0

	// Whatever density a set asks for, 800 included, at BOT or away
	// from it, the drive reports 6250 afterwards; a sense, 1600.
	writeTape(t, env, a, ch, 20)

	for _, ck := range []struct {
		name    string
		density uint32
		skip    bool
	}{
		{"1600 at BOT", 4, false}, {"800 at BOT", 3, false}, {"1600 away from BOT", 4, true},
	} {
		if ck.skip {
			tapeQIO(t, env, a, ch, fnSkipRecord, 1)
		}

		putLongword(t, env, buf+4, ck.density<<8|0xC0)

		if _, st, _, dep := tapeQIO(t, env, a, ch, fnSetMode, buf, 8); st != ssNormal || dep&0x1F00 != 0x500 {
			t.Errorf("SETMODE to %s = %#x, DEVDEPEND %#x; want NORMAL, 6250", ck.name, st, dep)
		}

		if _, _, _, dep := tapeQIO(t, env, a, ch, fnSenseMode); dep&0x1F00 != 0x400 {
			t.Errorf("SENSEMODE after SETMODE to %s: DEVDEPEND %#x; want 1600", ck.name, dep)
		}
	}

	// SETMODE sets the default buffer size.
	putLongword(t, env, buf, 2|8<<8|4096<<16)

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnSetMode, buf, 8); st != ssNormal || d.DevBufSize != 4096 {
		t.Errorf("SETMODE = %#x, buffer size %d; want NORMAL, 4096", st, d.DevBufSize)
	}

	env.Process.CurrentPrivileges = all
	putLongword(t, env, buf, 2|8<<8|8192<<16)
	putLongword(t, env, buf+4, 0xC0)

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnSetChar, buf, 8); st != ssNormal || d.DevBufSize != 8192 {
		t.Errorf("SETCHAR = %#x, buffer size %d; want NORMAL, 8192", st, d.DevBufSize)
	}
}

// TestTapeDriver_profile: a tape's reads ask R of the drive's profile and
// its writes W, as $QIO's R0 (SS$_NOPRIV), whatever their kind, the
// request never queued (qioaccess.go); and on a tape mounted foreign a
// process without LOG_IO needs L access for every logical function
// (testdata/drv198's X02). A stranger with no privileges uses a tape
// mounted foreign at (W:RWPL), then at (W:RL), then at (W:R).
func TestTapeDriver_profile(t *testing.T) {
	env, _, own, d := tapeFixture(t, true, true)
	d.Security.Protection = 0 // W:RWPL

	// The fixture's channel gives the drive up, so that the stranger may
	// assign it (a tape drive isn't shareable).
	wantR0(t, callLNM(t, env, serviceSysDassgn, own), ssNormal)

	user := stranger(t, env)
	user.Process.CurrentPrivileges = 0
	ua := newArena(t, user)
	ch := assignCall(t, user, ua, "MUA0", uint32(registers.User))

	buf := ua.alloc(100)

	if r0, st, _, _ := tapeQIO(t, user, ua, ch, fnWriteLBlk, buf, 100); r0 != ssNormal || st != ssNormal {
		t.Fatalf("WRITELBLK at (W:RWPL) = R0 %#x, IOSB %#x", r0, st)
	}

	// W:RL: reads and skips go on; writes and tape marks are refused at
	// $QIO, whether logical or virtual.
	d.Security.Protection = 0x6000

	for _, fn := range []uint32{fnWriteLBlk, fnWriteVBlkTape, fnWriteOF} {
		if r0, _, _, _ := tapeQIO(t, user, ua, ch, fn, buf, 100); r0 != ssNoPriv {
			t.Errorf("function %#x at (W:RL) = R0 %#x, want SS$_NOPRIV", fn, r0)
		}
	}

	if r0, st, _, _ := tapeQIO(t, user, ua, ch, fnRewind); r0 != ssNormal || st != ssNormal {
		t.Fatalf("REWIND at (W:RL) = R0 %#x, IOSB %#x", r0, st)
	}

	if r0, st, n, _ := tapeQIO(t, user, ua, ch, fnReadLBlk, buf, 100); r0 != ssNormal || st != ssNormal || n != 100 {
		t.Errorf("READLBLK at (W:RL) = R0 %#x, IOSB %#x %d", r0, st, n)
	}

	// W:R: no logical function, a skip or a rewind as much as a read.
	d.Security.Protection = 0xE000

	for _, fn := range []uint32{fnReadLBlk, fnReadLBlk | modReverse, fnRewind, fnSkipRecord} {
		if r0, _, _, _ := tapeQIO(t, user, ua, ch, fn, buf, 100); r0 != ssNoPriv {
			t.Errorf("function %#x at (W:R) = R0 %#x, want SS$_NOPRIV", fn, r0)
		}
	}

	// W: not a virtual read either.
	d.Security.Protection = 0xF000

	if r0, _, _, _ := tapeQIO(t, user, ua, ch, fnReadVBlkTape, buf, 100); r0 != ssNoPriv {
		t.Errorf("READVBLK at (W:) = R0 %#x, want SS$_NOPRIV", r0)
	}

	// BYPASS reads and writes whatever the profile says.
	user.Process.CurrentPrivileges = privilegeBit("BYPASS")

	if r0, st, _, _ := tapeQIO(t, user, ua, ch, fnRewind); r0 != ssNormal || st != ssNormal {
		t.Errorf("REWIND with BYPASS at (W:) = R0 %#x, IOSB %#x", r0, st)
	}

	if r0, st, _, _ := tapeQIO(t, user, ua, ch, fnReadLBlk, buf, 100); r0 != ssNormal || st != ssNormal {
		t.Errorf("READLBLK with BYPASS at (W:) = R0 %#x, IOSB %#x", r0, st)
	}
}

// TestTapeDriver_privileges: on a tape that isn't mounted foreign, a
// logical function needs LOG_IO or PHY_IO and a physical one PHY_IO, as
// $QIO's R0; the privilege is asked before the volume's validity is.
func TestTapeDriver_privileges(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, false, false)
	all := env.Process.CurrentPrivileges

	buf := a.alloc(100)

	for _, ck := range []struct {
		name   string
		privs  uint64
		fn     uint32
		r0, st uint32
	}{
		{"READLBLK, none", 0, fnReadLBlk, ssNoPriv, 0},
		{"READLBLK, LOG_IO", privilegeBit("LOG_IO"), fnReadLBlk, ssNormal, ssVolInv},
		{"READLBLK, PHY_IO", privilegeBit("PHY_IO"), fnReadLBlk, ssNormal, ssVolInv},
		{"SENSEMODE, none", 0, fnSenseMode, ssNoPriv, 0},
		{"PACKACK, LOG_IO", privilegeBit("LOG_IO"), fnPackAck, ssNoPriv, 0},
		{"PACKACK, PHY_IO", privilegeBit("PHY_IO"), fnPackAck, ssNormal, ssNormal},
		{"READPBLK, PHY_IO", privilegeBit("PHY_IO"), fnReadPBlk, ssNormal, ssParity},
	} {
		env.Process.CurrentPrivileges = ck.privs

		r0, st, _, _ := tapeQIO(t, env, a, ch, ck.fn, buf, 100)
		if r0 != ck.r0 || (r0 == ssNormal && uint32(st) != ck.st) {
			t.Errorf("%s: R0 %#x, IOSB %#x; want %#x, %#x", ck.name, r0, st, ck.r0, ck.st)
		}
	}

	env.Process.CurrentPrivileges = all
}
