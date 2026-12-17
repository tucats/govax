package console

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/volume"
)

// newTestContainer builds a small, freshly initialized ODS-2 container
// file at a temp path and returns that path — mirroring internal/rms's own
// mount_test.go helper (newTestVolumeFile) and docs/planning/PHASE-22.md's "Test
// fixtures" design decision: every automated test in this project builds
// its own throwaway container with the sibling ods2 module's own
// diskimage.Create/volume.Initialize calls rather than depending on a
// binary blob checked into testdata/, so go test ./... stays fully
// portable (works on a fresh clone, in CI, anywhere) with nothing to
// commit.
func newTestContainer(t *testing.T, label string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.dsk")

	c, err := diskimage.Create(path, 400)
	if err != nil {
		t.Fatalf("diskimage.Create: %v", err)
	}

	if err := volume.Initialize(c, volume.InitializeOptions{Label: label}); err != nil {
		_ = c.Close()

		t.Fatalf("volume.Initialize: %v", err)
	}

	// Mount always reopens the container fresh by path (internal/rms's own
	// MountTable.Mount, see its doc comment), so this handle has to be
	// closed first -- two separate open file handles onto the same path at
	// once isn't a scenario these tests want to exercise.
	if err := c.Close(); err != nil {
		t.Fatalf("closing freshly initialized container: %v", err)
	}

	return path
}

// TestConsoleMount_autoCreatesDevice confirms Mount both attaches the
// container (visible afterward via c.Mounts.Lookup) and, since "DUA0"
// was never DEFINE/DEVICE'd, auto-creates a disk-class device record for
// it -- docs/planning/PHASE-22.md's "Device model" design decision, matching how
// an operator would expect a bare MOUNT command to just work without a
// separate DEFINE/DEVICE ceremony first.
func TestConsoleMount_autoCreatesDevice(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	if _, ok := c.Mounts.Lookup("DUA0"); !ok {
		t.Error("Mounts.Lookup(DUA0) after Mount = not found, want found")
	}

	dev, ok := c.Devices.Find("DUA0")
	if !ok {
		t.Fatal("Devices.Find(DUA0) after Mount = not found, want an auto-created device")
	}

	if dev.DevClass != iodev.DeviceClassDisk {
		t.Errorf("auto-created device DevClass = %d, want DeviceClassDisk (%d)", dev.DevClass, iodev.DeviceClassDisk)
	}
}

// TestConsoleMount_doesNotRedefineExistingDevice confirms Mount leaves an
// already-DEFINE/DEVICE'd device's own fields alone -- auto-creation only
// ever fills in a device record that doesn't exist yet (Console.Mount's
// own doc comment), it never overwrites one an operator already set up
// with its own DEVTYPE/qualifiers.
func TestConsoleMount_doesNotRedefineExistingDevice(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	c.cmd().DefineDevice("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk, DevType: 42})

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	dev, ok := c.Devices.Find("DUA0")
	if !ok {
		t.Fatal("Devices.Find(DUA0) after Mount = not found")
	}

	if dev.DevType != 42 {
		t.Errorf("DevType = %d, want 42 (Mount must not redefine an existing device)", dev.DevType)
	}
}

// TestConsoleMount_alreadyMounted confirms a second Mount against a
// device that already has a container attached fails with the real
// SS_DEVMOUNT status (matching real VMS's own refusal to implicitly swap
// an already-mounted device's volume), and that the original mount is
// left completely undisturbed.
func TestConsoleMount_alreadyMounted(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("first Mount: %v", err)
	}

	err := c.cmd().Mount("DUA0", path, true)
	if err == nil {
		t.Fatal("second Mount of an already-mounted device = nil error, want MOUNT-F-DEVMOUNT")
	}

	// VMS 7.1's status, with its message marked shown (testdata/vol148's
	// M04).
	var cond vmserrors.ConditionError
	if !errors.As(err, &cond) || cond.Status != vmserrors.MOUNT_DEVMOUNT|0x10000000 {
		t.Errorf("Mount error = %v, want MOUNT-F-DEVMOUNT", err)
	}

	if label, ok := c.Mounts.VolumeLabel("DUA0"); !ok || label != "TESTVOL" {
		t.Errorf("VolumeLabel after a rejected re-Mount = %q, %v, want TESTVOL, true (unchanged)", label, ok)
	}
}

// TestConsoleMount_badContainer confirms a Mount naming a container path
// that doesn't exist is MOUNT's OPENIN, the path in quotes, over RMS$_FNF
// (docs/planning/PHASE-157 - normalized messages.md, subtask 7), and
// leaves no device record behind -- Console.Mount only auto-creates a
// device after the underlying mount has actually succeeded, so a failed
// MOUNT never leaves a phantom disk device pointing at nothing.
func TestConsoleMount_badContainer(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	missing := filepath.Join(t.TempDir(), "does-not-exist.dsk")

	err := c.cmd().Mount("DUA0", missing, true)
	want := "MOUNT-F-OPENIN, error opening \"" + missing + "\" as input\n-RMS-E-FNF, file not found"
	if err == nil || err.Error() != want {
		t.Errorf("Mount error = %v, want %q", err, want)
	}

	if _, ok := c.Devices.Find("DUA0"); ok {
		t.Error("a failed Mount left a device record behind")
	}
}

// TestConsoleDismount confirms Dismount detaches a mounted container
// (Mounts.Lookup no longer finds it afterward) while leaving the
// auto-created device record itself in place -- real VMS's own DISMOUNT
// makes a device unmounted, not undefined.
func TestConsoleDismount(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	if err := c.cmd().Dismount("DUA0"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if _, ok := c.Mounts.Lookup("DUA0"); ok {
		t.Error("Mounts.Lookup(DUA0) after Dismount = found, want not found")
	}

	if _, ok := c.Devices.Find("DUA0"); !ok {
		t.Error("Devices.Find(DUA0) after Dismount = not found, want the device record to survive")
	}
}

// TestConsoleDismount_notMounted confirms Dismount against a device with
// nothing mounted fails with the real SS_DEVNOTMOUNT status rather than a
// silent no-op or a generic error.
func TestConsoleDismount_notMounted(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	c.Devices.Define("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	err := c.cmd().Dismount("DUA0")
	if err == nil {
		t.Fatal("Dismount of an unmounted device = nil error, want SS_DEVNOTMOUNT")
	}

	if !errors.Is(err, vmserrors.New(vmserrors.SS_DEVNOTMOUNT)) {
		t.Errorf("Dismount error = %v, want SS_DEVNOTMOUNT", err)
	}
}

// TestConsoleMountThenRemount confirms Dismount actually frees the device
// name for a later Mount, the same MOUNT/DISMOUNT/MOUNT cycle a real VMS
// operator swapping media would perform.
func TestConsoleMountThenRemount(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("first Mount: %v", err)
	}

	if err := c.cmd().Dismount("DUA0"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if err := c.cmd().Mount("DUA0", path, false); err != nil {
		t.Fatalf("re-Mount: %v", err)
	}

	if c.Mounts.Writable("DUA0") {
		t.Error("re-Mount with write=false reports Writable = true")
	}
}

// TestShowDevices_mountedVolumeLine confirms SHOW DEVICE/FULL's disk
// header (device.go's showDiskDeviceFull) reflects live c.Mounts state:
// with nothing mounted it omits the mount clause entirely, after a
// writable Mount it reports "mounted (READ/WRITE)" and the real on-disk
// volume label, and after a read-only Mount it reports "mounted (READ
// ONLY)" instead -- all three read straight from internal/rms.MountTable,
// not from any field on the internal/io.Device record itself.
func TestShowDevices_mountedVolumeLine(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	c.cmd().DefineDevice("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	if err := c.cmd().ShowDevices("DUA0", true); err != nil {
		t.Fatalf("ShowDevices (unmounted): %v", err)
	}

	if !strings.Contains(buf.String(), "Disk DUA0:, is online, file-oriented device.") {
		t.Errorf("ShowDevices (unmounted) output = %q, want the unmounted header (no mount clause)", buf.String())
	}

	buf.Reset()

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	if err := c.cmd().ShowDevices("DUA0", true); err != nil {
		t.Fatalf("ShowDevices (writable mount): %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "Disk DUA0:, is online, mounted (READ/WRITE), file-oriented device.") {
		t.Errorf("ShowDevices (writable mount) output = %q, want a mounted (READ/WRITE) header", out)
	}

	if !strings.Contains(out, "Volume label") || !strings.Contains(out, `"TESTVOL"`) {
		t.Errorf("ShowDevices (writable mount) output = %q, want the live TESTVOL volume label", out)
	}

	buf.Reset()

	if err := c.cmd().Dismount("DUA0"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if err := c.cmd().Mount("DUA0", path, false); err != nil {
		t.Fatalf("re-Mount read-only: %v", err)
	}

	if err := c.cmd().ShowDevices("DUA0", true); err != nil {
		t.Fatalf("ShowDevices (read-only mount): %v", err)
	}

	out = buf.String()
	if !strings.Contains(out, "Disk DUA0:, is online, mounted (READ ONLY), file-oriented device.") {
		t.Errorf("ShowDevices (read-only mount) output = %q, want a mounted (READ ONLY) header", out)
	}

	if !strings.Contains(out, "Volume label") || !strings.Contains(out, `"TESTVOL"`) {
		t.Errorf("ShowDevices (read-only mount) output = %q, want the live TESTVOL volume label", out)
	}
}

// TestShowDevices_mountedVolumeLineOnlyForDisks confirms showDiskDeviceFull
// is never reached for a non-disk device -- SHOW DEVICE/FULL's VMS-style
// disk header only makes sense for the device class MOUNT actually
// targets; a terminal gets its own layout (showRecordDeviceFull).
func TestShowDevices_mountedVolumeLineOnlyForDisks(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	c.cmd().DefineDevice("TTA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})

	if err := c.cmd().ShowDevices("TTA0", true); err != nil {
		t.Fatalf("ShowDevices: %v", err)
	}

	if out := buf.String(); strings.Contains(out, "file-oriented") || !strings.HasPrefix(out, "\nTerminal TTA0:") {
		t.Errorf("ShowDevices for a terminal device: %q, want the terminal's layout", out)
	}
}

// statValue extracts the integer value SHOW DEVICE/FULL's statRow printed
// after label (e.g. "Number of files", "Free blocks") from out, failing
// the test if label isn't found -- avoids hard-coding statRow's exact
// column widths/whitespace into these assertions, which only care about
// the reported number.
func statValue(t *testing.T, out, label string) int {
	t.Helper()

	re := regexp.MustCompile(regexp.QuoteMeta(label) + `\s+(\d+)`)

	m := re.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("output has no %q stat: %q", label, out)
	}

	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatalf("parsing %q value %q: %v", label, m[1], err)
	}

	return n
}

// TestShowDevices_liveStatsReflectARealFile is this reformat's end-to-end
// check: SHOW DEVICE/FULL's "Number of files"/"Free blocks" aren't just
// display formatting over static fields, they come from actually scanning
// the mounted volume (internal/rms.MountTable.VolumeStats, backed by the
// sibling ods2 module's volume.Stats) -- so creating a real file through
// the ordinary COPY path must move both numbers.
func TestShowDevices_liveStatsReflectARealFile(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := c.cmd().ShowDevices("DUA0", true); err != nil {
		t.Fatalf("ShowDevices (before): %v", err)
	}

	before := buf.String()
	filesBefore := statValue(t, before, "Number of files")
	freeBefore := statValue(t, before, "Free blocks")

	if filesBefore != 0 {
		t.Errorf("Number of files on a freshly mounted, empty volume = %d, want 0", filesBefore)
	}

	hostPath := filepath.Join(t.TempDir(), "host.txt")
	if err := os.WriteFile(hostPath, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := c.cmd().Copy(hostPath, true, "BAR.TXT", false, rms.CopyOptions{}); err != nil {
		t.Fatalf("Copy: %v", err)
	}

	buf.Reset()

	if err := c.cmd().ShowDevices("DUA0", true); err != nil {
		t.Fatalf("ShowDevices (after): %v", err)
	}

	after := buf.String()
	filesAfter := statValue(t, after, "Number of files")
	freeAfter := statValue(t, after, "Free blocks")

	if filesAfter != filesBefore+1 {
		t.Errorf("Number of files after creating one file = %d, want %d", filesAfter, filesBefore+1)
	}

	if freeAfter >= freeBefore {
		t.Errorf("Free blocks after creating a file = %d, want fewer than before (%d)", freeAfter, freeBefore)
	}
}

// TestDispatch_mountAndDismountViaDCL exercises subtask 13's own new work
// directly: parsing and dispatching real "MOUNT ..."/"DISMOUNT ..." command
// lines through the DCL grammar (internal/bootdata/files/evax.dcl's "verb
// mount"/"verb dismount", subtask 2) into the g.Bind("MOUNT", ...)/
// g.Bind("DISMOUNT", ...) closures this subtask added (dispatch.go), which
// in turn call the already-tested Console.Mount/Dismount (subtask 12).
// Everything below subtask 13's own two closures was already covered by
// TestConsoleMount_autoCreatesDevice/TestConsoleDismount and friends, so
// this test's job is narrower: confirm a command line actually reaches
// them at all, with its DEVICE/FILE/WRITE fields threaded through
// correctly.
//
// The container path is double-quoted in the command line: DCL upcases an
// unquoted token (TestParse_mount's own doc comment, internal/dcl/
// parse_test.go), and t.TempDir() paths are mixed-case, so an unquoted
// path here would fail to open under its now-upcased spelling on any
// case-sensitive filesystem.
func TestDispatch_mountAndDismountViaDCL(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)
	path := newTestContainer(t, "TESTVOL")

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA0`, path)); err != nil {
		t.Fatalf("Dispatch MOUNT: %v", err)
	}

	if label, ok := c.Mounts.VolumeLabel("DUA0"); !ok || label != "TESTVOL" {
		t.Errorf("VolumeLabel(DUA0) after MOUNT = %q, %v, want TESTVOL, true", label, ok)
	}

	if !c.Mounts.Writable("DUA0") {
		t.Error("Writable(DUA0) after a plain MOUNT (no /NOWRITE) = false, want true")
	}

	if _, ok := c.Devices.Find("DUA0"); !ok {
		t.Error("Devices.Find(DUA0) after MOUNT = not found, want an auto-created device")
	}

	if err := d.Dispatch("DISMOUNT DUA0"); err != nil {
		t.Fatalf("Dispatch DISMOUNT: %v", err)
	}

	if _, ok := c.Mounts.Lookup("DUA0"); ok {
		t.Error("Mounts.Lookup(DUA0) after DISMOUNT = found, want not found")
	}
}

// TestDispatch_mountNowriteViaDCL confirms MOUNT/NOWRITE's automatic "NO"-
// prefix negation (dispatch.go's MOUNT closure reads r.Negated("WRITE"),
// not r.Present) actually reaches Console.Mount as writable=false, the
// dispatch-level counterpart to TestParse_mountNowrite (which only checks
// grammar-level parsing, never calls Console.Mount at all).
func TestDispatch_mountNowriteViaDCL(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)
	path := newTestContainer(t, "TESTVOL")

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s"/NOWRITE DUA0`, path)); err != nil {
		t.Fatalf("Dispatch MOUNT/NOWRITE: %v", err)
	}

	if c.Mounts.Writable("DUA0") {
		t.Error("Writable(DUA0) after MOUNT/NOWRITE = true, want false")
	}
}

// TestDispatch_dismountNotMountedViaDCL confirms a DISMOUNT of a device
// with nothing mounted, dispatched through the real DCL grammar, surfaces
// Console.Dismount's SS_DEVNOTMOUNT error rather than being swallowed
// somewhere in the grammar-dispatch plumbing.
func TestDispatch_dismountNotMountedViaDCL(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)
	c.Devices.Define("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	err := d.Dispatch("DISMOUNT DUA0")
	if err == nil {
		t.Fatal("Dispatch DISMOUNT of an unmounted device = nil error, want SS_DEVNOTMOUNT")
	}

	if !errors.Is(err, vmserrors.New(vmserrors.SS_DEVNOTMOUNT)) {
		t.Errorf("Dispatch DISMOUNT error = %v, want SS_DEVNOTMOUNT", err)
	}
}

// TestDispatch_mountMessage confirms the MOUNT command reports what it
// mounted, as VMS's MOUNT does, naming the physical device even when the
// command named a logical one, and says nothing when the console isn't
// verbose.
func TestDispatch_mountMessage(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	t.Cleanup(func() { _ = c.Mounts.DismountAll() })

	if err := d.Dispatch(`DEFINE MYDISK DUA2:`); err != nil {
		t.Fatalf("Dispatch DEFINE: %v", err)
	}

	buf.Reset()

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s" MYDISK`, newTestContainer(t, "TESTVOL"))); err != nil {
		t.Fatalf("Dispatch MOUNT: %v", err)
	}

	if got, want := buf.String(), "%MOUNT-I-MOUNTED, TESTVOL mounted on _DUA2:\n"; got != want {
		t.Errorf("MOUNT output = %q, want %q", got, want)
	}

	c.Verbose = false

	buf.Reset()

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA3`, newTestContainer(t, "OTHER"))); err != nil {
		t.Fatalf("Dispatch MOUNT: %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("MOUNT output with the console not verbose = %q, want none", buf.String())
	}
}

// TestDispatch_mountNolog confirms MOUNT/NOLOG mounts the volume without
// the MOUNTED message, even with the console verbose, and that a failed
// MOUNT/NOLOG still reports its error.
func TestDispatch_mountNolog(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	t.Cleanup(func() { _ = c.Mounts.DismountAll() })

	c.Verbose = true

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s"/NOLOG DUA2`, newTestContainer(t, "TESTVOL"))); err != nil {
		t.Fatalf("Dispatch MOUNT/NOLOG: %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("MOUNT/NOLOG output = %q, want none", buf.String())
	}

	if _, mounted := c.Mounts.Lookup("DUA2"); !mounted {
		t.Errorf("MOUNT/NOLOG didn't mount DUA2")
	}

	if err := d.Dispatch(fmt.Sprintf(`MOUNT/CONTAINER="%s"/NOLOG DUA2`, newTestContainer(t, "OTHER"))); err == nil {
		t.Errorf("MOUNT/NOLOG of a mounted device succeeded, want SS_DEVMOUNT")
	}
}

// TestShowDevices_operationsCompleted: for a mounted volume, SHOW
// DEVICE/FULL's "Operations completed" is ods2's count of the volume's
// block reads and writes since the mount, so writing a file makes it
// grow; with nothing mounted it's the device record's own count.
func TestShowDevices_operationsCompleted(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	c.cmd().DefineDevice("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	operations := func() int {
		t.Helper()
		buf.Reset()

		if err := c.cmd().ShowDevices("DUA0", true); err != nil {
			t.Fatalf("ShowDevices: %v", err)
		}

		_, after, found := strings.Cut(buf.String(), "Operations completed")
		if !found {
			t.Fatalf("no Operations completed in:\n%s", buf.String())
		}

		n, err := strconv.Atoi(strings.Fields(after)[0])
		if err != nil {
			t.Fatalf("Operations completed: %v", err)
		}

		return n
	}

	if n := operations(); n != 0 {
		t.Errorf("unmounted: %d operations, want 0", n)
	}

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	before := operations()

	records := [][]byte{[]byte("one"), []byte("two")}
	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]OPS.DAT"}, rms.TextRecords, records); err != nil {
		t.Fatal(err)
	}

	if after := operations(); after <= before {
		t.Errorf("operations %d after writing a file, %d before; want more", after, before)
	}
}
