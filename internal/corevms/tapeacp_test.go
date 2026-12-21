package corevms

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tape ACP's functions (tapeacp.go).

// labeledFixture is tapeFixture's drive with its blank reel initialized
// as LABEL1 and mounted as a labeled volume.
func labeledFixture(t *testing.T) (*Environment, *arena, uint32) {
	t.Helper()

	env, a, ch, _ := tapeFixture(t, false, false)

	if err := env.Mounts.InitializeTape("MUA0", rms.TapeInitOptions{Label: "LABEL1", Today: env.tapeToday()}); err != nil {
		t.Fatal(err)
	}

	labels, err := env.Mounts.ReadTapeLabels("MUA0")
	if err != nil {
		t.Fatal(err)
	}

	m := rms.TapeMount{Writable: true, Volume: *labels.Volume, BlockSize: 2048, Owner: rms.Ownership{Kind: rms.MountSystem}}
	if err := env.Mounts.MountTapeLabeled("MUA0", m); err != nil {
		t.Fatal(err)
	}

	return env, a, ch
}

// TestTapeACPFunctions: IO$_CREATE!IO$M_CREATE!IO$M_ACCESS with
// FIB$V_WRITE writes a file's labels from its record attributes,
// IO$_WRITEVBLK its blocks, IO$_DEACCESS its trailers; IO$_ACCESS!
// IO$M_ACCESS with FIB$V_REWIND and a directory ID finds it by name,
// returning its ID and name, and its attributes (FAT$M_NOSPAN added);
// IO$_READVBLK reads its blocks and then SS$_ENDOFFILE; IO$_MODIFY does
// nothing; a name not there is SS$_NOSUCHFILE; on a tape mounted foreign
// the ACP's functions are SS$_ILLIOFUNC.
func TestTapeACPFunctions(t *testing.T) {
	env, a, ch := labeledFixture(t)

	var (
		fnCreate   = vmsdef.Symbols["IO$_CREATE"] | vmsdef.Symbols["IO$M_CREATE"] | vmsdef.Symbols["IO$M_ACCESS"]
		fnReadV    = vmsdef.Symbols["IO$_READVBLK"]
		fibRewind  = vmsdef.Symbols["FIB$M_REWIND"]
		ssEndOfFil = vmsdef.Symbols["SS$_ENDOFFILE"]
	)

	// Variable records with carriage return, at most 80 bytes.
	fat := a.alloc(32)
	putBytes(t, env, fat, []byte{2, 2, 80, 0})

	fibd, fib := newFIB(a, 64, vmsdef.Symbols["FIB$M_WRITE"])
	resd, resbuf := a.outDesc(40)
	reslen := a.alloc(2)

	r0, st, _, _ := tapeQIO(t, env, a, ch, fnCreate, fibd, a.desc("notes.txt;1"), reslen, resd,
		a.attrList(attrEntry{"RECATTR", 32, fat}))
	if r0 != ssNormal || st != ssNormal {
		t.Fatalf("IO$_CREATE = %#x, IOSB %#x", r0, st)
	}

	if n := uint16(a.readLong(reslen)); a.readString(resbuf, n) != "NOTES.TXT;1" {
		t.Errorf("created %q", a.readString(resbuf, n))
	}

	if num := uint16(a.readLong(fib + 4)); num != 1 {
		t.Errorf("the file's ID: sequence %d", num)
	}

	buf := a.alloc(4096)
	for i := range 2 {
		putBytes(t, env, buf, bytes.Repeat([]byte{'a' + byte(i)}, 300))

		if r0, st, n, _ := tapeQIO(t, env, a, ch, fnWriteV, buf, 300); r0 != ssNormal || st != ssNormal || n != 300 {
			t.Fatalf("IO$_WRITEVBLK %d = %#x, IOSB %#x, %d", i, r0, st, n)
		}
	}

	if r0, st, _, _ := tapeQIO(t, env, a, ch, fnDeaccess, fibd); r0 != ssNormal || st != ssNormal {
		t.Fatalf("IO$_DEACCESS = %#x, IOSB %#x", r0, st)
	}

	if r0, st, _, _ := tapeQIO(t, env, a, ch, fnModify, fibd); r0 != ssNormal || st != ssNormal {
		t.Errorf("IO$_MODIFY = %#x, IOSB %#x", r0, st)
	}

	fibd, fib = newFIB(a, 64, fibRewind)
	putLongword(t, env, fib+4, 0)

	attr := a.alloc(32)

	r0, st, _, _ = tapeQIO(t, env, a, ch, fnAccessOp, fibd, a.desc("NOTES.TXT;1"), reslen, resd,
		a.attrList(attrEntry{"RECATTR", 32, attr}))
	if r0 != ssNormal || st != ssNormal {
		t.Fatalf("IO$_ACCESS = %#x, IOSB %#x", r0, st)
	}

	if n := uint16(a.readLong(reslen)); a.readString(resbuf, n) != "NOTES.TXT;1" {
		t.Errorf("found %q", a.readString(resbuf, n))
	}

	if got := readBytes(t, env, attr, 4); !bytes.Equal(got, []byte{2, 2 | 8, 80, 0}) {
		t.Errorf("RECATTR % x", got)
	}

	for i := range 2 {
		r0, st, n, _ := tapeQIO(t, env, a, ch, fnReadV, buf, 4096)
		if r0 != ssNormal || st != ssNormal || n != 300 || a.readByte(buf) != 'a'+byte(i) {
			t.Errorf("IO$_READVBLK %d = %#x, IOSB %#x, %d", i, r0, st, n)
		}
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadV, buf, 4096); uint32(st) != ssEndOfFil {
		t.Errorf("a read past the end: IOSB %#x", st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnDeaccess, fibd); st != ssNormal {
		t.Errorf("IO$_DEACCESS = IOSB %#x", st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnAccess, fibd, a.desc("OTHER.TXT;1")); uint32(st) != ssNoSuchFil {
		t.Errorf("OTHER.TXT: IOSB %#x", st)
	}

	// The reel: the file's labels as VMS writes them.
	var hdr2 *ansilabel.Header2

	u := env.Mounts.TapeUnit("MUA0")
	u.Rewind()

	for range 8 {
		r, _ := u.Read(false, rms.MaxTapeRead)
		if l, err := ansilabel.Parse(r.Data); err == nil {
			if h, ok := l.(*ansilabel.Header2); ok {
				hdr2 = h

				break
			}
		}
	}

	if hdr2 == nil || hdr2.RecordFormat != ansilabel.FormatVariable || hdr2.RecordLength != 84 ||
		hdr2.BlockLength != 2048 || hdr2.FormControl != ansilabel.FormControlCR {
		t.Errorf("HDR2 %+v", hdr2)
	}
}

// TestTapeACPForeign: a tape mounted foreign has no ACP, its file
// functions failing in R0.
func TestTapeACPForeign(t *testing.T) {
	env, a, ch, _ := tapeFixture(t, true, true)
	fibd, _ := newFIB(a, 64, 0)

	if r0, _, _, _ := tapeQIO(t, env, a, ch, fnAccess, fibd, a.desc("X.DAT")); r0 != ssIllIoFunc {
		t.Errorf("IO$_ACCESS of a foreign tape: R0 %#x", r0)
	}
}

// TestTapeACPControl: IO$_ACPCONTROL's FIB$C_SPACE lets a file written
// be read and moves through it, the blocks moved in the IOSB;
// FIB$C_REWINDFIL brings it back to its start; FIB$C_NEXTVOL is
// SS$_ILLIOFUNC; a space with no file accessed is SS$_FILNOTACC, and
// FIB$C_REWINDVOL with one SS$_FILALRACC; a read of the file being
// written is SS$_NOPRIV in R0.
func TestTapeACPControl(t *testing.T) {
	env, a, ch := labeledFixture(t)

	var (
		fnCreate  = vmsdef.Symbols["IO$_CREATE"] | vmsdef.Symbols["IO$M_CREATE"] | vmsdef.Symbols["IO$M_ACCESS"]
		fnReadV   = vmsdef.Symbols["IO$_READVBLK"]
		fnControl = vmsdef.Symbols["IO$_ACPCONTROL"]
	)

	control := func(function string, value int32) (uint32, uint16) {
		t.Helper()

		fibd, fib := newFIB(a, 64, 0)
		putWord(t, env, fib+fibCNTRLFUNC, uint16(vmsdef.Symbols["FIB$C_"+function]))
		putLongword(t, env, fib+fibCNTRLVAL, uint32(value))

		_, st, n, _ := tapeQIO(t, env, a, ch, fnControl, fibd)

		return uint32(st), n
	}

	if st, _ := control("SPACE", 1); st != ssFilNotAcc {
		t.Errorf("SPACE with no file accessed: %#x", st)
	}

	fibd, _ := newFIB(a, 64, vmsdef.Symbols["FIB$M_WRITE"])
	if _, st, _, _ := tapeQIO(t, env, a, ch, fnCreate, fibd, a.desc("A.DAT;1")); st != ssNormal {
		t.Fatalf("IO$_CREATE: IOSB %#x", st)
	}

	buf := a.alloc(512)
	for i := range 3 {
		putBytes(t, env, buf, bytes.Repeat([]byte{'a' + byte(i)}, 80))

		if _, st, _, _ := tapeQIO(t, env, a, ch, fnWriteV, buf, 80); st != ssNormal {
			t.Fatalf("IO$_WRITEVBLK: IOSB %#x", st)
		}
	}

	if r0, _, _, _ := tapeQIO(t, env, a, ch, fnReadV, buf, 512); r0 != ssNoPriv {
		t.Errorf("a read of the file written: R0 %#x", r0)
	}

	if st, n := control("SPACE", -2); st != ssNormal || n != 2 {
		t.Errorf("SPACE -2 = %#x, %d", st, n)
	}

	if _, st, n, _ := tapeQIO(t, env, a, ch, fnReadV, buf, 512); st != ssNormal || n != 80 || a.readByte(buf) != 'b' {
		t.Errorf("a read after SPACE -2: IOSB %#x, %d, %c", st, n, a.readByte(buf))
	}

	if st, n := control("SPACE", 5); st != vmsdef.Symbols["SS$_ENDOFFILE"] || n != 0 {
		t.Errorf("SPACE 5 = %#x, %d", st, n)
	}

	if st, _ := control("REWINDFIL", 0); st != ssNormal {
		t.Errorf("REWINDFIL = %#x", st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnReadV, buf, 512); st != ssNormal || a.readByte(buf) != 'a' {
		t.Errorf("a read after REWINDFIL: IOSB %#x, %c", st, a.readByte(buf))
	}

	if st, _ := control("NEXTVOL", 0); st != ssIllIoFunc {
		t.Errorf("NEXTVOL = %#x", st)
	}

	if st, _ := control("REWINDVOL", 0); st != vmsdef.Symbols["SS$_FILALRACC"] {
		t.Errorf("REWINDVOL with a file accessed = %#x", st)
	}

	if _, st, _, _ := tapeQIO(t, env, a, ch, fnDeaccess, fibd); st != ssNormal {
		t.Fatalf("IO$_DEACCESS: IOSB %#x", st)
	}

	for _, fn := range []string{"REWINDVOL", "POSEND", "CLSEREXCP"} {
		if st, _ := control(fn, 0); st != ssNormal {
			t.Errorf("%s = %#x", fn, st)
		}
	}
}
