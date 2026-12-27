package rms

import (
	"errors"
	"fmt"
	"github.com/tucats/govax/internal/hfs"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/ods2/volume"
)

// These tests are Phase 47's: VAX processes using one file on one
// volume. Each "process" is its own Context (its own memory and file
// table) over one shared MountTable, which is exactly how
// internal/corevms gives every process its RMS: the volumes are system
// state, the open files are the process's.

// sharer is one process in a sharing test: its RMS Context, with one FAB
// and one RAB at the fixture's usual addresses.
type sharer struct {
	t    *testing.T
	name string
	ctx  *Context
}

// newSharers returns n processes sharing one MountTable, with DUA0
// mounted writable on a fresh volume.
func newSharers(t *testing.T, n int) ([]*sharer, *MountTable) {
	t.Helper()

	mounts := NewMountTable()
	if err := mounts.Mount("DUA0", newTestVolumeFile(t, "SHARE"), true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	logicals := newTestLogicals(t)
	out := make([]*sharer, 0)

	for i := range n {
		out = append(out, &sharer{
			t:    t,
			name: string(rune('A' + i)),
			ctx: &Context{
				Mem:      vm.NewMemory(1 << 20),
				CPU:      registers.New(),
				Mounts:   mounts,
				Files:    NewFileTable(nil),
				Logicals: logicals,
			},
		})
	}

	return out, mounts
}

// open runs $OPEN (or $CREATE, if create) for DUA0:name with the given
// access and sharing, a variable-length record format, and, if that
// succeeded, $CONNECT with rop. It returns the first failing status, or
// RMS$_NORMAL (or RMS$_CREATED's success) if both succeeded.
func (s *sharer) open(name string, fac, shr byte, create bool, rop uint32) uint32 {
	s.t.Helper()

	ctx := s.ctx
	newFAB(s.t, ctx, "DUA0:"+name)
	putByte(s.t, ctx, testFabAddr+fabFAC, fac)
	putByte(s.t, ctx, testFabAddr+fabSHR, shr)
	putByte(s.t, ctx, testFabAddr+fabRFM, byte(vmsConst("FAB$C_VAR")))
	putWord(s.t, ctx, testFabAddr+fabMRS, 0)

	service := SysOpen
	if create {
		service = SysCreate
	}

	r0, err := service(ctx, []uint32{testFabAddr})
	if err != nil {
		s.t.Fatalf("%s: open %s: %v", s.name, name, err)
	}

	if r0&1 == 0 {
		return r0
	}

	putRAB(s.t, ctx, testFabAddr)
	putByte(s.t, ctx, testRabAddr+rabRAC, racSeq)
	putLongwordAt(s.t, ctx, testRabAddr+rabROP, rop)

	r0, err = SysConnect(ctx, []uint32{testRabAddr})
	if err != nil {
		s.t.Fatalf("%s: connect %s: %v", s.name, name, err)
	}

	return r0
}

// mustOpen is open, failing the test unless it succeeds.
func (s *sharer) mustOpen(name string, fac, shr byte, create bool, rop uint32) {
	s.t.Helper()

	if r0 := s.open(name, fac, shr, create, rop); r0&1 == 0 {
		s.t.Fatalf("%s: open %s: status %#x", s.name, name, r0)
	}
}

// put writes one record, failing the test unless $PUT succeeds.
func (s *sharer) put(record string) {
	s.t.Helper()

	putRecord(s.t, s.ctx, testRabAddr, []byte(record))

	r0, err := SysPut(s.ctx, []uint32{testRabAddr})
	if err != nil || r0&1 == 0 {
		s.t.Fatalf("%s: put %q: status %#x, %v", s.name, record, r0, err)
	}
}

// get reads one record, returning it and $GET's status.
func (s *sharer) get() (string, uint32) {
	s.t.Helper()

	putLongwordAt(s.t, s.ctx, testRabAddr+rabUBF, testRecordAddr)
	putWord(s.t, s.ctx, testRabAddr+rabUSZ, 1024)

	r0, err := SysGet(s.ctx, []uint32{testRabAddr})
	if err != nil {
		s.t.Fatalf("%s: get: %v", s.name, err)
	}

	if r0&1 == 0 {
		return "", r0
	}

	// The record is where RAB$L_RBF points: the user buffer.
	n := readWord(s.t, s.ctx, testRabAddr+rabRSZ)
	rbf := readLongword(s.t, s.ctx, testRabAddr+rabRBF)
	buf := make([]byte, n)

	if rbf != testRecordAddr {
		s.t.Errorf("%s: RAB$L_RBF %#x after $GET, want the user buffer %#x", s.name, rbf, testRecordAddr)
	}

	for i := range buf {
		buf[i] = readByte(s.t, s.ctx, rbf+uint32(i))
	}

	return string(buf), r0
}

// close runs $CLOSE, failing the test unless it succeeds.
func (s *sharer) close() {
	s.t.Helper()

	r0, err := SysClose(s.ctx, []uint32{testFabAddr})
	if err != nil || r0&1 == 0 {
		s.t.Fatalf("%s: close: status %#x, %v", s.name, r0, err)
	}
}

// records reads every record of DUA0:name with a process of its own.
func records(t *testing.T, mounts *MountTable, name string) []string {
	t.Helper()

	r := &sharer{t: t, name: "reader", ctx: &Context{
		Mem: vm.NewMemory(1 << 20), CPU: registers.New(), Mounts: mounts,
		Files: NewFileTable(nil), Logicals: newTestLogicals(t),
	}}
	r.mustOpen(name, facGet, shrGet, false, 0)

	// A VFC record's fixed control comes back through RAB$L_RHB, and is
	// put back in front of the record here.
	const rhb = 0x7800

	fsz := 0
	if readByte(t, r.ctx, testFabAddr+fabRFM) == rfmVFC {
		fsz = int(readByte(t, r.ctx, testFabAddr+fabOffset("FSZ")))
		putLongwordAt(t, r.ctx, testRabAddr+rabRHB, rhb)
	}

	var out []string

	for {
		rec, sts := r.get()
		if sts == rmsEOF {
			break
		}

		if sts&1 == 0 {
			t.Fatalf("reading %s: status %#x after %d records", name, sts, len(out))
		}

		control := make([]byte, fsz)
		for i := range control {
			control[i] = readByte(t, r.ctx, rhb+uint32(i))
		}

		out = append(out, string(control)+rec)
	}

	r.close()

	return out
}

// writeFile creates DUA0:name holding records, and closes it.
func writeFile(t *testing.T, mounts *MountTable, name string, recs ...string) {
	t.Helper()

	w := &sharer{t: t, name: "writer", ctx: &Context{
		Mem: vm.NewMemory(1 << 20), CPU: registers.New(), Mounts: mounts,
		Files: NewFileTable(nil), Logicals: newTestLogicals(t),
	}}
	w.mustOpen(name, facPut, 0, true, 0)

	for _, r := range recs {
		w.put(r)
	}

	w.close()
}

// checkVolume fails the test unless the volume's storage bitmap agrees
// with its file headers: no block allocated and lost, none in use and
// free.
func checkVolume(t *testing.T, mounts *MountTable) {
	t.Helper()

	vol, _ := mounts.Lookup("DUA0")

	// The bitmap is cached in memory; write it out first so the analysis
	// reads what the volume would hold after a DISMOUNT.
	bm, err := vol.Devices[0].Bitmap()
	if err != nil {
		t.Fatal(err)
	}

	if err := bm.Flush(); err != nil {
		t.Fatal(err)
	}

	report, err := volume.AnalyzeDisk(vol.Devices[0])
	if err != nil {
		t.Fatalf("AnalyzeDisk: %v", err)
	}

	for _, d := range report.Discrepancies {
		t.Errorf("volume: %s", d)
	}
}

// wantRecords fails the test unless got is want.
func wantRecords(t *testing.T, got []string, want ...string) {
	t.Helper()

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("records = %q\nwant      %q", got, want)
	}
}

// numbered returns n records, prefix followed by a number, each padded
// to size bytes.
func numbered(prefix string, n, size int) []string {
	out := make([]string, 0, n)

	for i := range n {
		r := fmt.Sprintf("%s%03d", prefix, i)
		out = append(out, r+strings.Repeat(".", size-len(r)))
	}

	return out
}

// TestSharing_accessConflict: a file opened for writing with no sharing
// (FAB$B_SHR 0, which for a writer means FAB$V_NIL) can't be opened by
// anyone else; RMS$_FLK.
func TestSharing_accessConflict(t *testing.T) {
	p, _ := newSharers(t, 2)
	a, b := p[0], p[1]

	a.mustOpen("LOCKED.DAT", facPut, 0, true, 0)

	if r0 := b.open("LOCKED.DAT", facGet, shrGet, false, 0); r0 != rmsFileLocked {
		t.Errorf("second open: status %#x, want RMS$_FLK (%#x)", r0, rmsFileLocked)
	}

	a.close()
}

// TestSharing_twoWritersAppend: two processes with write sharing both
// appending to one sequential file. Each $PUT goes at the end of the file
// as it is then, so the records interleave in the order they were put,
// and none is lost (RMS manual, "Inserting Records into Sequential
// Files").
func TestSharing_twoWritersAppend(t *testing.T) {
	p, mounts := newSharers(t, 2)
	a, b := p[0], p[1]

	a.mustOpen("SHARE.DAT", facPut, shrGet|shrPut, true, 0)
	a.put("A1")

	b.mustOpen("SHARE.DAT", facPut, shrGet|shrPut, false, ropEOF)
	b.put("B1")
	a.put("A2")
	b.put("B2")
	b.close()
	a.put("A3")
	a.close()

	wantRecords(t, records(t, mounts, "SHARE.DAT"), "A1", "B1", "A2", "B2", "A3")
	checkVolume(t, mounts)
}

// TestSharing_extendThenClose: one process extends a file another has
// open for writing; when the second closes it, the first's extension
// (its blocks and its records) must survive.
func TestSharing_extendThenClose(t *testing.T) {
	p, mounts := newSharers(t, 2)
	a, b := p[0], p[1]

	writeFile(t, mounts, "GROW.DAT", "R0")

	a.mustOpen("GROW.DAT", facPut|facGet, shrGet|shrPut, false, ropEOF)

	more := numbered("B", 40, 100)

	b.mustOpen("GROW.DAT", facPut, shrGet|shrPut, false, ropEOF)

	for _, r := range more {
		b.put(r)
	}

	b.close()
	a.close()

	wantRecords(t, records(t, mounts, "GROW.DAT"), append([]string{"R0"}, more...)...)
	checkVolume(t, mounts)
}

// TestSharing_readerSeesAppend: a reader sharing a file with a writer
// reads records the writer appended after the reader opened it.
func TestSharing_readerSeesAppend(t *testing.T) {
	p, mounts := newSharers(t, 2)
	a, b := p[0], p[1]

	writeFile(t, mounts, "LOG.DAT", "R0")

	a.mustOpen("LOG.DAT", facGet, shrGet|shrPut, false, 0)

	if rec, sts := a.get(); rec != "R0" || sts&1 == 0 {
		t.Fatalf("first get = %q, %#x", rec, sts)
	}

	if _, sts := a.get(); sts != rmsEOF {
		t.Fatalf("second get: status %#x, want RMS$_EOF", sts)
	}

	b.mustOpen("LOG.DAT", facPut, shrGet|shrPut, false, ropEOF)
	b.put("B1")

	if rec, sts := a.get(); rec != "B1" || sts&1 == 0 {
		t.Errorf("get after the append = %q, %#x; want \"B1\"", rec, sts)
	}

	b.close()
	a.close()

	wantRecords(t, records(t, mounts, "LOG.DAT"), "R0", "B1")
}

// TestSharing_appendToExisting: one process, no sharing: $CONNECT with
// RAB$V_EOF positions the stream at the end of the file, and $PUT
// appends there.
func TestSharing_appendToExisting(t *testing.T) {
	p, mounts := newSharers(t, 1)

	writeFile(t, mounts, "MORE.DAT", "R0", "R1")

	// Without RAB$V_EOF, the stream is at the first record: no $PUT.
	p[0].mustOpen("MORE.DAT", facPut, 0, false, 0)
	putRecord(t, p[0].ctx, testRabAddr, []byte("R2"))

	if r0, err := SysPut(p[0].ctx, []uint32{testRabAddr}); err != nil || r0 != rmsNotAtEOF {
		t.Errorf("$PUT at the start of the file: %#x, %v; want RMS$_NEF", r0, err)
	}

	p[0].close()

	p[0].mustOpen("MORE.DAT", facPut, 0, false, ropEOF)
	p[0].put("R2")
	p[0].close()

	wantRecords(t, records(t, mounts, "MORE.DAT"), "R0", "R1", "R2")
	checkVolume(t, mounts)
}

// TestSharing_deleteWhileOpen: a file deleted while a process has it
// open leaves the directory at once, but stays readable by that process
// until it closes the file; then it's gone, and its space with it.
func TestSharing_deleteWhileOpen(t *testing.T) {
	p, mounts := newSharers(t, 1)
	a := p[0]

	writeFile(t, mounts, "DOOMED.DAT", "R0", "R1")

	a.mustOpen("DOOMED.DAT", facGet, shrGet, false, 0)

	got, err := mounts.ACPDelete("DUA0", ACPDeleteRequest{Directory: mfd, Name: "DOOMED.DAT;1", DeleteFile: true})
	if err != nil {
		t.Fatalf("ACPDelete: %v", err)
	}

	if !got.Deferred {
		t.Error("the deletion of an open file wasn't deferred")
	}

	// A new file, which would reuse the deleted file's header and
	// blocks if they had been freed.
	writeFile(t, mounts, "NEW.DAT", numbered("N", 20, 100)...)

	for _, want := range []string{"R0", "R1"} {
		if rec, sts := a.get(); rec != want || sts&1 == 0 {
			t.Errorf("get = %q, %#x; want %q", rec, sts, want)
		}
	}

	a.close()

	if !gone(mounts, got.FID) {
		t.Error("the file is still there after its last close")
	}

	checkVolume(t, mounts)
}

// TestSharing_arbitration: a second open of a file is refused (RMS$_FLK)
// exactly when its access or sharing conflicts with the first's, by the
// File Applications guide's per-operation rules (Tables 7-3 and 7-4):
// each operation one asks for must be in the other's sharing, both
// ways; write access implies GET, write sharing implies SHRGET;
// FAB$B_SHR 0 is SHRGET for a reader and NIL for a writer; NIL takes
// precedence; UPI shares everything.
func TestSharing_arbitration(t *testing.T) {
	shrNone := byte(0)
	nilBit := byte(vmsConst("FAB$M_NIL"))
	upi := byte(vmsConst("FAB$M_UPI"))

	cases := []struct {
		name       string
		fac1, shr1 byte
		fac2, shr2 byte
		locked     bool
	}{
		{"two default readers", facGet, shrNone, facGet, shrNone, false},
		{"a default reader keeps writers out", facGet, shrNone, facPut, shrGet | shrPut, true},
		{"a reader sharing writers, then a writer sharing readers", facGet, shrGet | shrPut, facPut, shrGet | shrPut, false},
		{"a default writer keeps everyone out", facPut, shrNone, facGet, shrGet | shrPut, true},
		{"a writer sharing readers, then a reader sharing writers", facPut, shrGet, facGet, shrGet | shrPut, false},
		{"a writer sharing readers, then a reader not sharing writers", facPut, shrGet, facGet, shrGet, true},
		{"two writers sharing writes", facPut, shrGet | shrPut, facPut, shrGet | shrPut, false},
		{"a writer sharing reads only, then a writer", facPut, shrGet, facPut, shrGet | shrPut, true},
		{"NIL takes precedence", facPut, nilBit | shrGet | shrPut, facGet, shrGet | shrPut, true},
		{"sharing PUT implies sharing GET", facGet, shrPut, facGet, shrGet | shrPut, false},
		{"an updater, then one sharing only PUT", facGet | facUpd, shrGet | shrPut | shrUpd, facGet, shrGet | shrPut, true},
		{"a writer sharing PUT, then an updater", facPut, shrGet | shrPut, facGet | facUpd, shrGet | shrPut | shrUpd, true},
		{"a writer sharing PUT and UPD, then an updater", facPut, shrGet | shrPut | shrUpd, facGet | facUpd, shrGet | shrPut | shrUpd, false},
		{"UPI shares reading and writing", facPut, upi, facPut, upi, false},
		{"UPI, then a writer sharing nothing", facPut, upi, facPut, shrNone, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, mounts := newSharers(t, 2)
			a, b := p[0], p[1]

			writeFile(t, mounts, "ARB.DAT", "R0")

			a.mustOpen("ARB.DAT", c.fac1, c.shr1, false, ropEOF)

			r0 := b.open("ARB.DAT", c.fac2, c.shr2, false, ropEOF)
			if locked := r0 == rmsFileLocked; locked != c.locked || !locked && r0&1 == 0 {
				t.Errorf("second open: status %#x; want locked %v", r0, c.locked)
			}

			if r0&1 != 0 {
				b.close()
			}

			a.close()

			// Once both have closed, an open that shares nothing works.
			a.mustOpen("ARB.DAT", facPut, shrNone, false, ropEOF)
			a.close()
		})
	}
}

// TestSharing_manualExample is the RMS manual's (FAB$B_FAC): A reads
// sharing GET and PUT; B writes sharing GET and PUT; C, reading and
// sharing only GET, is refused because of B; and had C come before B, B
// would have been refused instead.
func TestSharing_manualExample(t *testing.T) {
	p, mounts := newSharers(t, 3)
	a, b, c := p[0], p[1], p[2]

	writeFile(t, mounts, "EX.DAT", "R0")

	a.mustOpen("EX.DAT", facGet, shrGet|shrPut, false, 0)
	b.mustOpen("EX.DAT", facPut, shrGet|shrPut, false, ropEOF)

	if r0 := c.open("EX.DAT", facGet, shrGet, false, 0); r0 != rmsFileLocked {
		t.Errorf("C after B: status %#x, want RMS$_FLK", r0)
	}

	b.close()
	c.mustOpen("EX.DAT", facGet, shrGet, false, 0)

	if r0 := b.open("EX.DAT", facPut, shrGet|shrPut, false, ropEOF); r0 != rmsFileLocked {
		t.Errorf("B after C: status %#x, want RMS$_FLK", r0)
	}

	a.close()
	c.close()
}

// TestSharing_rundownReleases: a process's rundown closes its files, and
// so ends their accesses.
func TestSharing_rundownReleases(t *testing.T) {
	p, _ := newSharers(t, 2)
	a, b := p[0], p[1]

	a.mustOpen("RUN.DAT", facPut, 0, true, 0)
	a.put("kept")

	if r0 := b.open("RUN.DAT", facGet, shrGet, false, 0); r0 != rmsFileLocked {
		t.Fatalf("open while A has it: %#x", r0)
	}

	if _, err := a.ctx.Files.Rundown(); err != nil {
		t.Fatal(err)
	}

	b.mustOpen("RUN.DAT", facGet, shrGet, false, 0)

	if rec, sts := b.get(); rec != "kept" || sts&1 == 0 {
		t.Errorf("after A's rundown: %q, %#x", rec, sts)
	}

	b.close()
}

// TestSharing_rmsAndACP: an RMS open and an IO$_ACCESS of the same file
// are arbitrated together.
func TestSharing_rmsAndACP(t *testing.T) {
	p, mounts := newSharers(t, 1)
	a := p[0]

	a.mustOpen("BOTH.DAT", facPut, 0, true, 0) // NIL: no sharing

	fid, _, err := mounts.ACPLookup("DUA0", mfd, "BOTH.DAT")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := mounts.ACPAccess("DUA0", fid, false); !errors.Is(err, ErrACPAccessConflict) {
		t.Errorf("IO$_ACCESS of a file RMS has with no sharing: %v", err)
	}

	a.close()

	acc, err := mounts.ACPAccessWith("DUA0", fid, ACPAccessMode{NoWrite: true})
	if err != nil {
		t.Fatal(err)
	}

	if r0 := a.open("BOTH.DAT", facPut, shrGet|shrPut, false, ropEOF); r0 != rmsFileLocked {
		t.Errorf("RMS writer after an IO$_ACCESS denying writers: %#x", r0)
	}

	if err := acc.Deaccess(); err != nil {
		t.Fatal(err)
	}

	a.mustOpen("BOTH.DAT", facPut, shrGet|shrPut, false, ropEOF)
	a.close()
}

// TestSharing_flush: $FLUSH puts an unshared writer's records, and the
// end of file past them, on the disk without closing the file: a second
// mount of the same container (another system reading the disk) reads
// them.
func TestSharing_flush(t *testing.T) {
	path := newTestVolumeFile(t, "FLUSH")

	mounts := NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		t.Fatal(err)
	}

	w := &sharer{t: t, name: "writer", ctx: &Context{
		Mem: vm.NewMemory(1 << 20), CPU: registers.New(), Mounts: mounts,
		Files: NewFileTable(nil), Logicals: newTestLogicals(t),
	}}
	w.mustOpen("F.DAT", facPut, 0, true, 0) // no sharing: records are buffered
	w.put("one")
	w.put("two")

	if r0, err := SysFlush(w.ctx, []uint32{testRabAddr}); err != nil || r0 != rmsNormal {
		t.Fatalf("$FLUSH: %#x, %v", r0, err)
	}

	// Beside the writer, whose lock would refuse any other mount.
	other := NewMountTable()
	if _, err := other.Attach("DUA0", AttachOptions{Name: path, BesideWriter: true, Kind: AttachForMount}); err != nil {
		t.Fatal(err)
	}

	if err := other.MountAttached("DUA0", false); err != nil {
		t.Fatal(err)
	}

	wantRecords(t, records(t, other, "F.DAT"), "one", "two")

	if err := other.Dismount("DUA0"); err != nil {
		t.Fatal(err)
	}

	w.put("three")
	w.close()

	wantRecords(t, records(t, mounts, "F.DAT"), "one", "two", "three")
}

// Where TestSharing_searchWhileChanged lays out its NAM and its name
// strings.
const (
	testNamAddr = 0x6000
	testESAAddr = 0x6100
	testRSAAddr = 0x6200
)

// search runs $SEARCH for s's FAB (with its NAM), returning the
// resultant name and the status.
func (s *sharer) search() (string, uint32) {
	s.t.Helper()

	r0, err := SysSearch(s.ctx, []uint32{testFabAddr})
	if err != nil {
		s.t.Fatal(err)
	}

	if r0&1 == 0 {
		return "", r0
	}

	n := readByte(s.t, s.ctx, testNamAddr+namRSL)
	buf := make([]byte, n)

	for i := range buf {
		buf[i] = readByte(s.t, s.ctx, testRSAAddr+uint32(i))
	}

	return string(buf), r0
}

// TestSharing_searchWhileChanged: a wildcard $SEARCH goes on correctly
// while another process adds files to the directory between its calls,
// enough to make the directory grow: no name is returned twice, none
// that was there throughout is missed, and a name added after the
// search's place is found.
func TestSharing_searchWhileChanged(t *testing.T) {
	p, mounts := newSharers(t, 1)
	a := p[0]

	writeFile(t, mounts, "F05.DAT", "x")
	writeFile(t, mounts, "F50.DAT", "x")
	writeFile(t, mounts, "F95.DAT", "x")

	ctx := a.ctx
	newFAB(t, ctx, "DUA0:[000000...]F*.DAT;*") // a wildcard directory: a context
	putByte(t, ctx, testFabAddr+fabBID, fabBIDValue)
	putByte(t, ctx, testFabAddr+fabBLN, fabBLNValue)
	putLongwordAt(t, ctx, testFabAddr+fabNAM, testNamAddr)
	putByte(t, ctx, testNamAddr+namBID, namBIDValue)
	putByte(t, ctx, testNamAddr+namBLN, namBLNValue)
	putLongwordAt(t, ctx, testNamAddr+namESA, testESAAddr)
	putByte(t, ctx, testNamAddr+namESS, 255)
	putLongwordAt(t, ctx, testNamAddr+namRSA, testRSAAddr)
	putByte(t, ctx, testNamAddr+namRSS, 255)

	if r0, err := SysParse(ctx, []uint32{testFabAddr}); err != nil || r0&1 == 0 {
		t.Fatalf("$PARSE: %#x, %v", r0, err)
	}

	first, sts := a.search()
	if sts&1 == 0 || !strings.Contains(first, "F05.DAT") {
		t.Fatalf("first $SEARCH: %q, %#x", first, sts)
	}

	// Another process adds names before and after F05, many of them.
	for i := 0; i < 100; i += 3 {
		writeFile(t, mounts, fmt.Sprintf("F%02d.DAT", i), "x")
	}

	seen := map[string]bool{first: true}

	for {
		name, sts := a.search()
		if sts == rmsNoMoreFiles {
			break
		}

		if sts&1 == 0 {
			t.Fatalf("$SEARCH: %#x after %d names", sts, len(seen))
		}

		if seen[name] {
			t.Errorf("%s returned twice", name)
		}

		seen[name] = true
	}

	for _, want := range []string{"F50.DAT;1", "F95.DAT;1", "F99.DAT;1", "F06.DAT;1"} {
		found := false

		for name := range seen {
			if strings.HasSuffix(name, want) {
				found = true
			}
		}

		if !found {
			t.Errorf("%s wasn't found", want)
		}
	}

	checkVolume(t, mounts)
}

// startSearch sets s's FAB and NAM up for a wildcard search of spec and
// runs $PARSE, making the search's context.
func (s *sharer) startSearch(spec string) {
	s.t.Helper()

	ctx := s.ctx
	newFAB(s.t, ctx, spec)
	putByte(s.t, ctx, testFabAddr+fabBID, fabBIDValue)
	putByte(s.t, ctx, testFabAddr+fabBLN, fabBLNValue)
	putLongwordAt(s.t, ctx, testFabAddr+fabNAM, testNamAddr)
	putByte(s.t, ctx, testNamAddr+namBID, namBIDValue)
	putByte(s.t, ctx, testNamAddr+namBLN, namBLNValue)
	putLongwordAt(s.t, ctx, testNamAddr+namESA, testESAAddr)
	putByte(s.t, ctx, testNamAddr+namESS, 255)
	putLongwordAt(s.t, ctx, testNamAddr+namRSA, testRSAAddr)
	putByte(s.t, ctx, testNamAddr+namRSS, 255)

	if r0, err := SysParse(ctx, []uint32{testFabAddr}); err != nil || r0&1 == 0 {
		s.t.Fatalf("$PARSE: %#x, %v", r0, err)
	}
}

// TestSharing_searchNewSubdirectory (docs/planning/PHASE-49 - record updates
// and locks.md, subtask 11): a wildcard directory search sees a subdirectory
// made after it began, if the subdirectory comes later in its walk, and not one
// made behind its place; no directory is searched twice.
func TestSharing_searchNewSubdirectory(t *testing.T) {
	p, mounts := newSharers(t, 1)
	a := p[0]

	s := NewSession(mounts)
	for _, dir := range []string{"DUA0:[B]", "DUA0:[B.M]", "DUA0:[D]"} {
		if _, err := s.CreateDirectory(dir, CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}

		writeFile(t, mounts, strings.TrimPrefix(dir, "DUA0:")+"F.DAT", "x")
	}

	a.startSearch("DUA0:[000000...]F.DAT")

	first, sts := a.search()
	if first != "DUA0:[B]F.DAT;1" {
		t.Fatalf("first $SEARCH: %q, %#x; want [B]'s", first, sts)
	}

	// Made now: [A] is behind the search, [B.C] and [C] ahead of it.
	for _, dir := range []string{"DUA0:[A]", "DUA0:[B.C]", "DUA0:[C]"} {
		if _, err := s.CreateDirectory(dir, CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}

		writeFile(t, mounts, strings.TrimPrefix(dir, "DUA0:")+"F.DAT", "x")
	}

	got := []string{first}

	for {
		name, sts := a.search()
		if sts == rmsNoMoreFiles {
			break
		}

		if sts&1 == 0 || len(got) > 10 {
			t.Fatalf("$SEARCH: %#x after %q", sts, got)
		}

		got = append(got, name)
	}

	want := []string{"DUA0:[B]F.DAT;1", "DUA0:[B.C]F.DAT;1", "DUA0:[B.M]F.DAT;1", "DUA0:[C]F.DAT;1", "DUA0:[D]F.DAT;1"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("found %q, want %q", got, want)
	}

	checkVolume(t, mounts)
}

// TestSharing_dismountWithOpenFiles: DISMOUNT refuses a volume with a
// file open; once it's closed, the volume dismounts.
func TestSharing_dismountWithOpenFiles(t *testing.T) {
	p, mounts := newSharers(t, 1)
	a := p[0]

	a.mustOpen("OPEN.DAT", facPut, 0, true, 0)
	a.put("kept")

	if err := mounts.Dismount("DUA0"); !errors.Is(err, ErrFilesOpen) {
		t.Errorf("Dismount with a file open: %v", err)
	}

	a.close()

	if err := mounts.Dismount("DUA0"); err != nil {
		t.Errorf("Dismount after the close: %v", err)
	}
}

// erase runs $ERASE for DUA0:name with s's FAB, returning the status.
func (s *sharer) erase(name string) uint32 {
	s.t.Helper()

	ctx := s.ctx
	newFAB(s.t, ctx, "DUA0:"+name)
	putWord(s.t, ctx, testFabAddr+fabIFI, 0)

	r0, err := SysErase(ctx, []uint32{testFabAddr})
	if err != nil {
		s.t.Fatal(err)
	}

	return r0
}

// TestSearch_versionsAfterDelete: a search that returns one version of a
// name (no version given: the highest) doesn't come back to the same name
// when the version it returned is deleted before the next $SEARCH (as
// LIB$DELETE_FILE does): the highest version is now another, but the
// search has gone past the name. With and without a wildcard, and with a
// search context (a wildcard directory).
func TestSearch_versionsAfterDelete(t *testing.T) {
	for _, tc := range []struct {
		spec string
		want []string
	}{
		{"DUA0:[000000]H2.DAT", []string{"DUA0:[000000]H2.DAT;3"}},
		{"DUA0:[000000]H*.DAT", []string{"DUA0:[000000]H1.DAT;1", "DUA0:[000000]H2.DAT;3", "DUA0:[000000]H3.DAT;1"}},
		{"DUA0:[000000...]H*.DAT", []string{"DUA0:[000000]H1.DAT;1", "DUA0:[000000]H2.DAT;3", "DUA0:[000000]H3.DAT;1"}},
		{"DUA0:[000000]H2.DAT;*", []string{"DUA0:[000000]H2.DAT;3", "DUA0:[000000]H2.DAT;2", "DUA0:[000000]H2.DAT;1"}},
	} {
		t.Run(tc.spec, func(t *testing.T) {
			p, mounts := newSharers(t, 2)
			a, b := p[0], p[1]

			for _, name := range []string{"H1.DAT", "H2.DAT", "H2.DAT", "H2.DAT", "H3.DAT"} {
				writeFile(t, mounts, name, "x")
			}

			a.startSearch(tc.spec)

			var got []string

			for len(got) < 10 {
				name, sts := a.search()
				if sts == rmsNoMoreFiles {
					break
				}

				if sts&1 == 0 {
					t.Fatalf("$SEARCH: %#x after %q", sts, got)
				}

				got = append(got, name)

				if sts := b.erase("[000000]" + strings.TrimPrefix(name, "DUA0:[000000]")); sts&1 == 0 {
					t.Fatalf("$ERASE of %s: %#x", name, sts)
				}
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("searched %q, want %q", got, tc.want)
			}

			checkVolume(t, mounts)
		})
	}
}

// TestSharing_erase: $ERASE deletes a file; one another process reads is
// deleted at its close; one another process writes is RMS$_FLK.
func TestSharing_erase(t *testing.T) {
	p, mounts := newSharers(t, 2)
	a, b := p[0], p[1]

	writeFile(t, mounts, "GONE.DAT", "x")

	if r0 := a.erase("GONE.DAT"); r0 != rmsNormal {
		t.Fatalf("$ERASE: %#x", r0)
	}

	if r0 := a.erase("GONE.DAT"); r0 != rmsFileNotFound {
		t.Errorf("$ERASE again: %#x, want RMS$_FNF", r0)
	}

	writeFile(t, mounts, "READ.DAT", "r0")
	b.mustOpen("READ.DAT", facGet, shrGet|shrPut|shrDel, false, 0)

	if r0 := a.erase("READ.DAT"); r0 != rmsNormal {
		t.Errorf("$ERASE of a file another reads: %#x", r0)
	}

	if rec, sts := b.get(); rec != "r0" || sts != rmsNormal {
		t.Errorf("the reader after the $ERASE: %q, %#x", rec, sts)
	}

	b.close()

	b.mustOpen("WRITE.DAT", facPut, shrGet|shrPut, true, 0)

	if r0 := a.erase("WRITE.DAT"); r0 != rmsFileLocked {
		t.Errorf("$ERASE of a file another writes: %#x, want RMS$_FLK", r0)
	}

	b.close()

	problems, err := mounts.VerifyVolume("DUA0")
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range problems {
		t.Error(p)
	}
}

// TestParse_releasesSearch: a $PARSE on a NAM whose search hasn't run
// out frees that search's context, so a program that parses again (or
// parses the null string to end a search) leaves none behind.
func TestParse_releasesSearch(t *testing.T) {
	p, _ := newSharers(t, 1)
	a := p[0]

	for range 3 {
		a.startSearch("DUA0:[000000...]*.*;*")
	}

	if n := len(a.ctx.Files.searches); n != 1 {
		t.Errorf("after three $PARSEs, %d search contexts, want 1", n)
	}

	// This fixture has no SYS$DISK, so the null string is RMS$_DEV here;
	// the search goes whatever the parse's status.
	newFAB(t, a.ctx, "")

	if _, err := SysParse(a.ctx, []uint32{testFabAddr}); err != nil {
		t.Fatal(err)
	}

	if n := len(a.ctx.Files.searches); n != 0 {
		t.Errorf("after a $PARSE of the null string, %d search contexts, want 0", n)
	}
}

// TestSearch_plainAfterDelete: a search with no context (a wildcard
// name in a plain directory) misses no file when the file it last
// returned is deleted before the next $SEARCH, as LIB$DELETE_FILE and
// DCL's DELETE delete each file found; nor when files are deleted ahead
// of its place.
func TestSearch_plainAfterDelete(t *testing.T) {
	p, mounts := newSharers(t, 2)
	a, b := p[0], p[1]

	for _, name := range []string{"G1.DAT", "G2.DAT", "G3.DAT", "G4.DAT", "G5.DAT"} {
		writeFile(t, mounts, name, "x")
	}

	a.startSearch("DUA0:[000000]G*.DAT")

	var got []string

	for {
		name, sts := a.search()
		if sts == rmsNoMoreFiles {
			break
		}

		if sts&1 == 0 {
			t.Fatalf("$SEARCH: %#x after %q", sts, got)
		}

		got = append(got, name)

		if sts := b.erase("[000000]" + strings.TrimPrefix(name, "DUA0:[000000]")); sts&1 == 0 {
			t.Fatalf("$ERASE of %s: %#x", name, sts)
		}

		if len(got) == 2 {
			// G4 goes too, ahead of the search.
			if sts := b.erase("[000000]G4.DAT;1"); sts&1 == 0 {
				t.Fatalf("$ERASE of G4.DAT: %#x", sts)
			}
		}
	}

	want := []string{"DUA0:[000000]G1.DAT;1", "DUA0:[000000]G2.DAT;1", "DUA0:[000000]G3.DAT;1", "DUA0:[000000]G5.DAT;1"}
	if !slices.Equal(got, want) {
		t.Errorf("searched %q, want %q", got, want)
	}

	checkVolume(t, mounts)
}

// TestSearch_openKeepsWCC: the usual VMS loop, $SEARCH, $OPEN through
// the same NAM (FAB$V_NAM), $CLOSE, $SEARCH again, finds each file once.
// $OPEN doesn't write NAM$L_WCC (the RMS Reference Manual's Table RMS-52
// doesn't list it among $OPEN's NAM outputs), so the next $SEARCH goes on
// from where the last one stopped. A plain directory (WCC a position) and
// a wildcard directory (WCC a search context) are both tried.
func TestSearch_openKeepsWCC(t *testing.T) {
	for _, spec := range []string{"DUA0:[000000]K*.DAT", "DUA0:[000000...]K*.DAT"} {
		t.Run(spec, func(t *testing.T) {
			p, mounts := newSharers(t, 1)
			a := p[0]

			writeFile(t, mounts, "K1.DAT", "one")
			writeFile(t, mounts, "K2.DAT", "two")

			a.startSearch(spec)

			var got []string

			for len(got) < 5 {
				name, sts := a.search()
				if sts == rmsNoMoreFiles {
					break
				}

				if sts&1 == 0 {
					t.Fatalf("$SEARCH: %#x after %q", sts, got)
				}

				got = append(got, name)

				putByte(t, a.ctx, testFabAddr+fabFAC, facGet)
				putLongwordAt(t, a.ctx, testFabAddr+fabFOP, fopNAM)

				r0, err := SysOpen(a.ctx, []uint32{testFabAddr})
				if err != nil || r0&1 == 0 {
					t.Fatalf("$OPEN of %s: %#x, %v", name, r0, err)
				}

				a.close()
			}

			want := []string{"DUA0:[000000]K1.DAT;1", "DUA0:[000000]K2.DAT;1"}
			if !slices.Equal(got, want) {
				t.Errorf("searched %q, want %q", got, want)
			}
		})
	}
}

// TestOpsMatchHFS checks RMS's record operation bits are internal/hfs's,
// so a host file's opener (hfs.Openers) takes RMS's access and sharing by
// a cast (docs/planning/PHASE-156 - host file system library.md, D.2).
func TestOpsMatchHFS(t *testing.T) {
	t.Parallel()

	pairs := []struct {
		rms opSet
		hfs hfs.Ops
	}{{opGet, hfs.OpGet}, {opPut, hfs.OpPut}, {opUpd, hfs.OpUpd}, {opDel, hfs.OpDel}}

	for _, p := range pairs {
		if uint8(p.rms) != uint8(p.hfs) {
			t.Errorf("RMS's %#x is hfs's %#x", p.rms, p.hfs)
		}
	}
}
