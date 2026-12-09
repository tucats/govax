package console

import (
	"bytes"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// mountFreshContainer is a small test helper (this file's own DIRECTORY
// tests are the first in this package to need a mounted volume with an
// operator-set default in one step) that formats a brand-new container via
// the already-tested c.InitializeContainer and mounts it on device --
// exactly the two-step INITIALIZE/MOUNT sequence a real operator would run,
// reused here so each test below doesn't repeat it.
func mountFreshContainer(t *testing.T, c *Console, device string) {
	t.Helper()

	mountClusteredContainer(t, c, device, 0)
}

// mountClusteredContainer is mountFreshContainer with the volume's
// cluster size (0 for INITIALIZE's default): the probes' VAX volume
// allocated in clusters of 3 blocks.
func mountClusteredContainer(t *testing.T, c *Console, device string, cluster uint16) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "dir.dsk")

	if err := c.cmd().InitializeContainer(path, 2000, "DIRVOL", cluster, "RD54"); err != nil {
		t.Fatalf("InitializeContainer: %v", err)
	}

	if err := c.cmd().Mount(device, path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}
}

// TestConsoleDirectory_printsListing confirms the Console-level wrapper's
// happy path: a mounted, empty volume with SET DEFAULT already pointed at
// it produces a listing (its reserved files, at minimum -- INDEXF.SYS and
// friends, from volume.Initialize) printed to the console's own output
// stream, matching Console.ShowDefault's own "rms computes, console
// prints" split.
func TestConsoleDirectory_printsListing(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := c.cmd().Directory("", rms.DirectoryOptions{}); err != nil {
		t.Fatalf("Directory: %v", err)
	}

	if !strings.Contains(buf.String(), "INDEXF.SYS;1") {
		t.Errorf("Directory output = %q, want it to contain the volume's own INDEXF.SYS;1", buf.String())
	}

	if !strings.Contains(buf.String(), "Total of") {
		t.Errorf("Directory output = %q, want it to contain a file-count summary", buf.String())
	}
}

// TestConsoleDirectory_notMounted confirms a file spec naming a device
// with nothing mounted is reported as SS_DEVNOTMOUNT, matching
// Console.Dismount's own status for the same underlying condition -- see
// internal/console/directory.go's own doc comment for why this case is
// told apart from a merely malformed file specification -- and that a
// device that doesn't exist is DIRECTORY's OPENIN with RMS$_DEV, as VMS
// 7.1 gave it (testdata/vol148's J02).
func TestConsoleDirectory_notMounted(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	var cond vmserrors.ConditionError
	if err := c.cmd().Directory("DUC0:*.*;*", rms.DirectoryOptions{}); !errors.As(err, &cond) ||
		!strings.Contains(cond.Text, "-RMS-F-DEV, error in device name") {
		t.Errorf("Directory of a device that doesn't exist = %v, want OPENIN and RMS-F-DEV", err)
	}

	c.Devices.Define("DUB0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	// A device the system has, holding no volume: RMS-E-DNR.
	err := c.cmd().Directory("DUB0:*.*;*", rms.DirectoryOptions{})

	want := "DIRECT-E-OPENIN, error opening DUB0:[000000]*.*;* as input\n" +
		"-RMS-E-DNR, device not ready, not mounted, or unavailable"
	if err == nil || err.Error() != want {
		t.Errorf("Directory error = %v, want %q", err, want)
	}
}

// TestConsoleDirectory_badFileSpec confirms a malformed file specification
// is reported as CLI_BADFILESPEC, matching Console.SetDefault's own status
// for the same underlying condition.
func TestConsoleDirectory_badFileSpec(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	err := c.cmd().Directory("DUA0:[UNTERMINATED", rms.DirectoryOptions{})
	if err == nil {
		t.Fatal("Directory with an unterminated directory bracket = nil error, want RMS-F-SYN")
	}

	if !strings.Contains(err.Error(), "RMS-F-SYN") {
		t.Errorf("Directory error = %v, want RMS-F-SYN", err)
	}
}

// TestDispatch_directoryViaDCL exercises this subtask's own dispatch.go
// work directly: parsing and dispatching a real "DIRECTORY ..." command
// line through the DCL grammar (internal/bootdata/files/evax.dcl's
// directory verb) into the g.Bind("DIRECTORY", ...) closure this subtask
// added, confirming a bare DIRECTORY (SPEC omitted entirely) reaches
// Console.Directory and prints the current default directory's listing.
func TestDispatch_directoryViaDCL(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	g := loadEvaxGrammar(t)
	d := NewDispatcher(c, g)

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := d.Dispatch("DIRECTORY"); err != nil {
		t.Fatalf("Dispatch DIRECTORY: %v", err)
	}

	if !strings.Contains(buf.String(), "INDEXF.SYS;1") {
		t.Errorf("Dispatch DIRECTORY output = %q, want it to contain INDEXF.SYS;1", buf.String())
	}
}

// TestDispatch_directoryOutput: DIRECTORY/OUTPUT=file writes the listing
// to the file, type LIS by default, and nothing to the console; with no
// file, to DIRECTORY.LIS (the DCL Dictionary). testdata/link68's
// LINK68.COM writes its FILES.LST so.
func TestDispatch_directoryOutput(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	for _, tc := range []struct{ line, file string }{
		{"DIRECTORY/OUTPUT=FILES *.SYS", "DUA0:[000000]FILES.LIS"},
		{"DIRECTORY/OUTPUT=FILES.LST INDEXF.SYS", "DUA0:[000000]FILES.LST"},
		{"DIRECTORY/OUTPUT=[] *.SYS", "DUA0:[000000]DIRECTORY.LIS"},
	} {
		buf.Reset()

		if err := d.Dispatch(tc.line); err != nil {
			t.Fatalf("%s: %v", tc.line, err)
		}

		if buf.Len() != 0 {
			t.Errorf("%s wrote to the console: %q", tc.line, buf)
		}

		records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: tc.file}, rms.TextRecords)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}

		if text := string(bytes.Join(records, []byte("\n"))); !strings.Contains(text, "Directory DUA0:[000000]") || !strings.Contains(text, "INDEXF.SYS;1") {
			t.Errorf("%s:\n%s", tc.file, text)
		}
	}
}

// TestDispatch_directoryAbbreviated confirms "DIR" (an unambiguous 3-letter
// abbreviation -- no other verb in this grammar starts with those letters)
// resolves to the same DIRECTORY verb as the fully spelled-out form, the
// same DCL prefix-matching mechanism INIT/INITIALIZE already relies on.
func TestDispatch_directoryAbbreviated(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := d.Dispatch("DIR"); err != nil {
		t.Fatalf("Dispatch DIR: %v", err)
	}
}

// TestDispatch_directoryWithSpecAndQualifiers confirms an explicit file
// spec plus a qualifier (here /SIZE) both thread through the grammar
// correctly: r.String("SPEC") reaches Console.Directory as the narrowing
// pattern, and r.Present("SIZE") turns on DirectoryOptions.Size.
func TestDispatch_directoryWithSpecAndQualifiers(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	g := loadEvaxGrammar(t)
	d := NewDispatcher(c, g)

	mountFreshContainer(t, c, "DUA0")

	if err := d.Dispatch("DIRECTORY DUA0:INDEXF.SYS/SIZE"); err != nil {
		t.Fatalf("Dispatch DIRECTORY DUA0:INDEXF.SYS/SIZE: %v", err)
	}

	if !strings.Contains(buf.String(), "INDEXF.SYS;1              15\n") || !strings.Contains(buf.String(), " blocks.") {
		t.Errorf("Dispatch DIRECTORY .../SIZE output = %q, want it to contain a block count", buf.String())
	}
}

// TestDispatch_directoryVersions confirms DIRECTORY/VERSIONS=n lists only
// each file's n newest versions, and that the value is required and must
// be at least 1.
func TestDispatch_directoryVersions(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	vol, ok := c.Mounts.Lookup("DUA0")
	if !ok {
		t.Fatal("Lookup(DUA0) after mount = not found")
	}

	for range 3 {
		createConsoleTestFile(t, vol, "FOO.TXT")
	}

	createConsoleTestFile(t, vol, "BAR.TXT")

	tests := []struct {
		versions string
		want     []string
		notWant  []string
	}{
		{"1", []string{"FOO.TXT;3", "BAR.TXT;1"}, []string{"FOO.TXT;2", "FOO.TXT;1"}},
		{"2", []string{"FOO.TXT;3", "FOO.TXT;2", "BAR.TXT;1"}, []string{"FOO.TXT;1"}},
		{"5", []string{"FOO.TXT;3", "FOO.TXT;2", "FOO.TXT;1", "BAR.TXT;1"}, nil},
	}

	for _, tt := range tests {
		buf.Reset()

		if err := d.Dispatch("DIRECTORY/VERSIONS=" + tt.versions + " *.TXT;*"); err != nil {
			t.Fatalf("DIRECTORY/VERSIONS=%s: %v", tt.versions, err)
		}

		out := buf.String()

		for _, name := range tt.want {
			if !strings.Contains(out, name) {
				t.Errorf("DIRECTORY/VERSIONS=%s output = %q, want %s", tt.versions, out, name)
			}
		}

		for _, name := range tt.notWant {
			if strings.Contains(out, name) {
				t.Errorf("DIRECTORY/VERSIONS=%s output = %q, don't want %s", tt.versions, out, name)
			}
		}
	}

	for _, bad := range []string{"0", "-1"} {
		err := d.Dispatch("DIRECTORY/VERSIONS=" + bad)
		if !errors.Is(err, vmserrors.New(vmserrors.CLI_BADVERSIONS)) {
			t.Errorf("DIRECTORY/VERSIONS=%s error = %v, want CLI_BADVERSIONS", bad, err)
		}
	}

	if err := d.Dispatch("DIRECTORY/VERSIONS"); err == nil {
		t.Error("DIRECTORY/VERSIONS with no value = nil error, want one")
	}
}

// TestDirectory_layouts: DIRECTORY's brief listing in four columns of 20
// characters, a long name taking two, /NOHEADING/NOTRAILING's full names,
// /SIZE=ALL/DATE's columns, and NOFILES for a specification that finds
// nothing, as VMS 7.3 laid them out (testdata/dcl50, testdata/mar's
// logs; Phase 51).
func TestDirectory_layouts(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"A.TXT", "B.TXT", "C.TXT", "D.TXT", "AVERYLONGFILENAME.TXT", "E.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: name}, rms.TextRecords, [][]byte{[]byte("x")}); err != nil {
			t.Fatal(err)
		}
	}

	wantOutput(t, d, buf, "DIRECTORY *.TXT", "\nDirectory DUA0:[000000]\n\n"+
		"A.TXT;1             AVERYLONGFILENAME.TXT;1                 B.TXT;1            \n"+
		"C.TXT;1             D.TXT;1             E.TXT;1             \n"+
		"\nTotal of 6 files.\n")

	wantOutput(t, d, buf, "DIRECTORY/NOHEADING/NOTRAILING B.TXT", "DUA0:[000000]B.TXT;1\n")

	buf.Reset()

	if err := d.Dispatch("DIRECTORY/SIZE=ALL/DATE A.TXT"); err != nil {
		t.Fatal(err)
	}

	if !regexp.MustCompile(`\nA\.TXT;1                    1/\d+ *  [ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d\n\nTotal of 1 file, 1/\d+ blocks?\.\n$`).MatchString(buf.String()) {
		t.Errorf("DIRECTORY/SIZE=ALL/DATE = %q", buf.String())
	}

	buf.Reset()

	err := d.Dispatch("DIRECTORY *.NONE")
	if err == nil || err.Error() != "DIRECT-W-NOFILES, no files found" || buf.Len() != 0 {
		t.Errorf("DIRECTORY of nothing: %v, %q", err, buf.String())
	}

	if err := d.Dispatch("DIRECTORY/SIZE=BOGUS"); err == nil {
		t.Error("DIRECTORY/SIZE=BOGUS succeeded")
	}
}
