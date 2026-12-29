package rms

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/ods2/ondisk"
)

// createFixture bundles everything TestSysCreate_* needs: a Context wired
// to a small VAX memory/CPU pair (matching internal/corevms's own test
// fixture convention — see internal/corevms/rtl_test.go's fixture) plus a
// MountTable with one device, "DUA0", already mounted (writable per the
// writable argument) on a freshly initialized, empty ODS-2 volume.
type createFixture struct {
	ctx     *Context
	console *bytes.Buffer
}

func newCreateFixture(t *testing.T, writable bool) *createFixture {
	t.Helper()

	cpu := registers.New()
	mem := vm.NewMemory(1 << 20)

	logicals := newTestLogicals(t)

	mounts := NewMountTable()
	if err := mounts.Mount("DUA0", newTestVolumeFile(t, "TESTVOL"), writable); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	console := &bytes.Buffer{}

	return &createFixture{
		ctx: &Context{
			Mem:      mem,
			CPU:      cpu,
			Mounts:   mounts,
			Files:    NewFileTable(nil),
			Logicals: logicals,
			Console:  console,
		},
		console: console,
	}
}

// Addresses used to lay out a test FAB and its associated file-spec
// string in the fixture's otherwise-empty 1MB memory. Chosen far apart so
// a wrong offset constant reading past one region would land in
// obviously-unrelated (zeroed) memory rather than silently overlapping
// the other.
const (
	testFabAddr = 0x1000
	testFnaAddr = 0x2000
)

func putByte(t *testing.T, ctx *Context, addr uint32, v byte) {
	t.Helper()

	if err := ctx.storeByte(addr, v); err != nil {
		t.Fatalf("storeByte(%#x): %v", addr, err)
	}
}

func putWord(t *testing.T, ctx *Context, addr uint32, v uint16) {
	t.Helper()

	if err := ctx.storeWord(addr, v); err != nil {
		t.Fatalf("storeWord(%#x): %v", addr, err)
	}
}

func putLongwordAt(t *testing.T, ctx *Context, addr uint32, v uint32) {
	t.Helper()

	if err := ctx.storeLongword(addr, v); err != nil {
		t.Fatalf("storeLongword(%#x): %v", addr, err)
	}
}

// putFileSpec writes s verbatim (no NUL terminator — see fabFNS's own doc
// comment on why RMS file-spec strings aren't C strings) at testFnaAddr,
// and points a fresh FAB at testFabAddr's FAB$L_FNA/FAB$B_FNS fields at
// it.
func putFileSpec(t *testing.T, ctx *Context, s string) {
	t.Helper()

	for i := 0; i < len(s); i++ {
		putByte(t, ctx, testFnaAddr+uint32(i), s[i])
	}

	putLongwordAt(t, ctx, testFabAddr+fabFNA, testFnaAddr)
	putByte(t, ctx, testFabAddr+fabFNS, byte(len(s)))
}

// newFAB writes a complete, otherwise-valid FAB at testFabAddr for
// creating a fixed-format, 80-byte-max-record sequential file named by
// spec, ready for a test to override individual fields before calling
// SysCreate.
func newFAB(t *testing.T, ctx *Context, spec string) {
	t.Helper()

	putFileSpec(t, ctx, spec)
	putByte(t, ctx, testFabAddr+fabFAC, facPut)
	putByte(t, ctx, testFabAddr+fabORG, orgSeq)
	putByte(t, ctx, testFabAddr+fabRFM, 1) // ondisk.RecordFormatFixed
	putByte(t, ctx, testFabAddr+fabRAT, 0)
	putWord(t, ctx, testFabAddr+fabMRS, 80)
}

func readWord(t *testing.T, ctx *Context, addr uint32) uint16 {
	t.Helper()

	v, err := ctx.loadWord(addr)
	if err != nil {
		t.Fatalf("loadWord(%#x): %v", addr, err)
	}

	return v
}

func readLongword(t *testing.T, ctx *Context, addr uint32) uint32 {
	t.Helper()

	v, err := ctx.loadLongword(addr)
	if err != nil {
		t.Fatalf("loadLongword(%#x): %v", addr, err)
	}

	return v
}

// TestSysCreate_console confirms SYS$CREATE against "TTA0:" binds a fresh
// IFI to the console writer rather than touching the mounted volume at
// all — real VMS RMS's own terminal-device support
// (docs/planning/PHASE-22 - ODS2.md's "Why this phase looks different"),
// carried forward from the deleted Phase 10 stopgap.
func TestSysCreate_console(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "TTA0:")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsNormal {
		t.Errorf("r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	if sts := readLongword(t, f.ctx, testFabAddr+fabSTS); sts != rmsNormal {
		t.Errorf("FAB$L_STS = %d, want rmsNormal (%d)", sts, rmsNormal)
	}

	ifi := readWord(t, f.ctx, testFabAddr+fabIFI)

	h, ok := f.ctx.Files.Lookup(ifi)
	if !ok {
		t.Fatalf("Files.Lookup(%d) = not found, want the console handle just allocated", ifi)
	}

	if !h.IsConsole() {
		t.Fatal("allocated handle is not the console case")
	}

	if _, err := h.Console.Write([]byte("hi")); err != nil {
		t.Fatalf("writing through the allocated console handle: %v", err)
	}

	if got := f.console.String(); got != "hi" {
		t.Errorf("console output = %q, want %q", got, "hi")
	}
}

// TestSysCreate_diskFile confirms SYS$CREATE against a real mounted
// device actually creates a file on the ODS-2 volume — the acceptance
// criterion this whole phase exists for (docs/planning/PHASE-22 - ODS2.md's
// goal) — and returns RMS$_CREATED (not plain RMS$_NORMAL — see status.go's own
// doc comment on the two being distinguishable) with an IFI whose FileHandle
// wraps the new *volume.File.
func TestSysCreate_diskFile(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	// An ordinary create is RMS$_NORMAL; RMS$_CREATED is for FAB$V_CIF
	// (VMS 7.3, the Phase 33 oracle's CREATE probe).
	if r0 != rmsNormal {
		t.Errorf("r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	if sts := readLongword(t, f.ctx, testFabAddr+fabSTS); sts != rmsNormal {
		t.Errorf("FAB$L_STS = %d, want rmsNormal (%d)", sts, rmsNormal)
	}

	ifi := readWord(t, f.ctx, testFabAddr+fabIFI)
	if ifi < firstUserIFI {
		t.Fatalf("IFI = %d, want >= %d", ifi, firstUserIFI)
	}

	h, ok := f.ctx.Files.Lookup(ifi)
	if !ok {
		t.Fatalf("Files.Lookup(%d) = not found, want the handle just allocated", ifi)
	}

	if h.IsConsole() || h.File == nil {
		t.Fatal("allocated handle is not a real ODS-2 file")
	}

	// Confirm the file is genuinely visible on the volume itself, not
	// just recorded in this package's own IFI table — looking it up
	// independently through the same mounted *volume.Volume SysCreate
	// itself used.
	vol, _ := f.ctx.Mounts.Lookup("DUA0")

	dir, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		t.Fatalf("OpenDirectory(MFD): %v", err)
	}

	entry, err := dir.Lookup("TEST.DAT", 1)
	if err != nil {
		t.Fatalf("looking up TEST.DAT;1 in the MFD: %v", err)
	}

	if entry.Fid != h.File.Header.Fid {
		t.Errorf("directory entry's Fid = %v, want the created file's own Fid %v", entry.Fid, h.File.Header.Fid)
	}
}

// TestSysCreate_readOnlyMount confirms SYS$CREATE against a device
// mounted read-only fails with RMS$_PRV rather than attempting (and
// somehow succeeding or panicking) a write ods2 itself would refuse, and
// that no half-finished IFI is left behind.
func TestSysCreate_readOnlyMount(t *testing.T) {
	f := newCreateFixture(t, false)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")
	putWord(t, f.ctx, testFabAddr+fabIFI, 0xFFFF) // sentinel: must stay untouched

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsPrivilegeViolation {
		t.Errorf("r0 = %d, want rmsPrivilegeViolation (%d)", r0, rmsPrivilegeViolation)
	}

	if ifi := readWord(t, f.ctx, testFabAddr+fabIFI); ifi != 0xFFFF {
		t.Errorf("FAB$W_IFI = %#x, want the untouched sentinel 0xFFFF", ifi)
	}
}

// TestSysCreate_deviceNotMounted confirms a file spec naming a device
// with nothing mounted on it at all fails with RMS$_DNR, not a Go-level
// panic or a misleading "file not found".
func TestSysCreate_deviceNotMounted(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUB0:TEST.DAT")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsDeviceNotReady {
		t.Errorf("r0 = %d, want rmsDeviceNotReady (%d)", r0, rmsDeviceNotReady)
	}
}

// TestSysCreate_facWithoutPut: a FAB that asks for GET alone is created
// all the same, its records can be put, and its FAC is left as it was.
// $CREATE implies PUT, as VMS 7.1 showed (testdata/svc211's F3).
func TestSysCreate_facWithoutPut(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")
	putByte(t, f.ctx, testFabAddr+fabFAC, facGet)

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsNormal {
		t.Fatalf("r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	if fac, _ := f.ctx.loadByte(testFabAddr + fabFAC); fac != facGet {
		t.Errorf("FAB$B_FAC = %#x after $CREATE, want it left %#x", fac, facGet)
	}

	ifi := connectRAB(t, f.ctx, testFabAddr)
	if h, _ := f.ctx.Files.Lookup(ifi); h.Writer == nil {
		t.Error("$CONNECT didn't arm the created file for writing")
	}
}

// TestSysCreate_facNone: a FAB that asks for no access (a $FAB with no
// FAC=) is created for PUT, as the RMS Reference says, and can be written.
func TestSysCreate_facNone(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")
	putByte(t, f.ctx, testFabAddr+fabFAC, 0)

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsNormal {
		t.Fatalf("r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	ifi := connectRAB(t, f.ctx, testFabAddr)
	if h, _ := f.ctx.Files.Lookup(ifi); h.Writer == nil {
		t.Error("$CONNECT didn't arm the created file for writing")
	}
}

// TestSysCreate_unsupportedOrg confirms a FAB naming an organization
// that isn't sequential, relative, or indexed (30 hex, which the hashed
// organization VMS never had would have been) fails with RMS$_ORG.
func TestSysCreate_unsupportedOrg(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")
	putByte(t, f.ctx, testFabAddr+fabORG, 0x30)

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsInvalidOrg {
		t.Errorf("r0 = %d, want rmsInvalidOrg (%d)", r0, rmsInvalidOrg)
	}
}

// TestSysCreate_unsupportedRFM confirms a FAB naming a record format
// value outside the seven real FAB$C_* values fails with RMS$_RFM rather
// than being passed straight through to ods2 as a bogus
// ondisk.RecordFormat.
func TestSysCreate_unsupportedRFM(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:TEST.DAT")
	putByte(t, f.ctx, testFabAddr+fabRFM, 99)

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsInvalidRFM {
		t.Errorf("r0 = %d, want rmsInvalidRFM (%d)", r0, rmsInvalidRFM)
	}
}

// TestSysCreate_undefinedRFM confirms that FAB$C_UDF (0), undefined
// records, is a record format of its own for a sequential file, as VMS
// 7.1's CREATE/FDL made one (testdata/idx88's round 3, C28), and that a
// relative file of undefined records is RMS$_RFM (govax's choice).
func TestSysCreate_undefinedRFM(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:UDF.DAT")
	putByte(t, f.ctx, testFabAddr+fabRFM, byte(ondisk.RecordFormatUndefined))

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsNormal {
		t.Errorf("a sequential file: r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	f = newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:UDFREL.DAT")
	putByte(t, f.ctx, testFabAddr+fabRFM, byte(ondisk.RecordFormatUndefined))
	putByte(t, f.ctx, testFabAddr+fabORG, orgRel)

	r0, err = SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsInvalidRFM {
		t.Errorf("a relative file: r0 = %d, want rmsInvalidRFM (%d)", r0, rmsInvalidRFM)
	}
}

// TestSysCreate_noNameGiven confirms a file spec naming only a device,
// with no file name or type at all, makes the file ".;1", as VMS 7.1's
// CREATE/FDL did with no name (testdata/idx88's round 3, C2.C).
func TestSysCreate_noNameGiven(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0&1 == 0 {
		t.Fatalf("r0 = %#x, want a success", r0)
	}

	if _, err := SysClose(f.ctx, []uint32{testFabAddr}); err != nil {
		t.Fatalf("SysClose: %v", err)
	}

	listing, _, err := NewSession(f.ctx.Mounts).Directory("DUA0:[000000].;*", DirectoryOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(listing, ".;1") {
		t.Errorf("no .;1 in\n%s", listing)
	}
}

// TestSysCreate_directoryNotFound confirms a file spec naming a
// subdirectory that doesn't exist on the volume fails cleanly (RMS$_DNF)
// rather than panicking inside filespec.ResolveDirectory.
func TestSysCreate_directoryNotFound(t *testing.T) {
	f := newCreateFixture(t, true)
	newFAB(t, f.ctx, "DUA0:[NOSUCHDIR]TEST.DAT")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsDirNotFound {
		t.Errorf("r0 = %d, want rmsDirNotFound (%d)", r0, rmsDirNotFound)
	}
}

// TestSysCreate_logicalNameTranslation confirms a file spec that is
// itself a defined logical name is translated before being parsed —
// here, a made-up logical pointing at "TTA0:" should reach the same
// console path TestSysCreate_console exercises directly.
func TestSysCreate_logicalNameTranslation(t *testing.T) {
	f := newCreateFixture(t, true)
	defineTestLogical(t, f.ctx.Logicals, "MYOUT", "TTA0:")
	newFAB(t, f.ctx, "MYOUT")

	r0, err := SysCreate(f.ctx, []uint32{testFabAddr})
	if err != nil {
		t.Fatalf("SysCreate: %v", err)
	}

	if r0 != rmsNormal {
		t.Errorf("r0 = %d, want rmsNormal (%d)", r0, rmsNormal)
	}

	ifi := readWord(t, f.ctx, testFabAddr+fabIFI)

	h, ok := f.ctx.Files.Lookup(ifi)
	if !ok || !h.IsConsole() {
		t.Fatal("logical-name-translated spec did not resolve to the console handle")
	}
}
