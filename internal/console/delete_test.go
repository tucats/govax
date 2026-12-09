package console

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// createConsoleTestFile creates name (e.g. "FOO.TXT") in vol's master file
// directory with a small Stream_LF record -- the same volume.CreateFile
// call internal/rms/directory_test.go's own createTestFile makes, reused
// here at the Console-test level (which can't call that unexported helper
// directly, since it lives in a different package) so this file's DELETE
// tests have a real, ordinary file to remove rather than only exercising
// DELETE against the volume's own reserved files.
func createConsoleTestFile(t *testing.T, vol *volume.Volume, name string) {
	t.Helper()

	dir, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		t.Fatalf("OpenDirectory(MFD): %v", err)
	}

	bm, err := dir.Device.Bitmap()
	if err != nil {
		t.Fatalf("Bitmap: %v", err)
	}

	ib, err := dir.Device.IndexBitmap()
	if err != nil {
		t.Fatalf("IndexBitmap: %v", err)
	}

	f, err := vol.CreateFile(dir, name, ondisk.RecAttr{
		Format:        ondisk.RecordFormatStreamLF,
		MaxRecordSize: 512,
	}, bm, ib)
	if err != nil {
		t.Fatalf("CreateFile(%s): %v", name, err)
	}

	if err := f.CloseWithFinalByte(0); err != nil {
		t.Fatalf("Close(%s): %v", name, err)
	}
}

// TestConsoleDelete_notMounted confirms a file spec naming a device the
// system doesn't have is DELETE-W-SEARCHFAIL over RMS-F-DEV, as VMS 7.3
// said it (testdata/msg157's NOSUCHDEV case).
func TestConsoleDelete_notMounted(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	err := c.cmd().Delete([]string{"DUB0:FOO.TXT;1"}, false)

	want := "DELETE-W-SEARCHFAIL, error searching for DUB0:[000000]FOO.TXT;1\n" +
		"-RMS-F-DEV, error in device name or inappropriate device type for operation"
	if err == nil || err.Error() != want {
		t.Errorf("Delete error = %v, want %q", err, want)
	}
}

// TestConsoleDelete_versionRequired confirms a file spec with no version at
// all is VMS's DELETE-E-DELVER, worded as VMS's DELETE words it -- DELETE's
// refusal to default to "the newest version" the way DIRECTORY would.
// "NAME;" is the highest version, as on VMS.
func TestConsoleDelete_versionRequired(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	err := c.cmd().Delete([]string{"DUA0:INDEXF.SYS"}, false)

	var cond vmserrors.ConditionError
	if !errors.As(err, &cond) || cond.Text != "DELETE-E-DELVER, explicit version number or wild card required" || cond.Status&7 != 2 {
		t.Errorf("Delete with no version = %v, want DELETE-E-DELVER", err)
	}
}

// isDeleteSearchFail reports whether err is DELETE's SEARCHFAIL, a
// warning, its message shown.
func isDeleteSearchFail(err error) bool {
	var ce vmserrors.ConditionError

	return errors.As(err, &ce) && ce.Status == 0x10931238
}

// TestConsoleDelete_notFound: a file spec matching nothing on the volume
// is DELETE's SEARCHFAIL with the name expanded, then RMS$_FNF, as VMS
// 7.3 showed it (testdata/dcl50's rounds 4 and 6).
func TestConsoleDelete_notFound(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	err := c.cmd().Delete([]string{"DUA0:NOSUCH*.TXT;*"}, false)

	want := "DELETE-W-SEARCHFAIL, error searching for DUA0:[000000]NOSUCH*.TXT;*\n-RMS-E-FNF, file not found"
	if !isDeleteSearchFail(err) || err.Error() != want {
		t.Errorf("Delete error = %v, want %q", err, want)
	}
}

// TestConsoleDelete_badFileSpec confirms a malformed file specification is
// reported as CLI_BADFILESPEC, matching Console.SetDefault/Console.
// Directory's own status for the same underlying condition.
func TestConsoleDelete_badFileSpec(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	err := c.cmd().Delete([]string{"DUA0:[UNTERMINATED"}, false)
	if err == nil {
		t.Fatal("Delete with an unterminated directory bracket = nil error, want RMS-F-SYN")
	}

	if !strings.Contains(err.Error(), "RMS-F-SYN") {
		t.Errorf("Delete error = %v, want RMS-F-SYN", err)
	}
}

// TestConsoleDelete_removesFileAndPrintsConfirmation confirms the
// Console-level wrapper's happy path: deleting an existing, ordinary file
// removes it from the volume, saying so only with /LOG, as VMS's DELETE
// does: "%DELETE-I-FILDEL, ... deleted (n blocks)".
func TestConsoleDelete_removesFileAndPrintsConfirmation(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	vol, ok := c.Mounts.Lookup("DUA0")
	if !ok {
		t.Fatal("Lookup(DUA0) after mount = not found")
	}

	createConsoleTestFile(t, vol, "FOO.TXT")

	if err := c.cmd().Delete([]string{"FOO.TXT;1"}, true); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if !regexp.MustCompile(`^%DELETE-I-FILDEL, DUA0:\[000000\]FOO\.TXT;1 deleted \(\d+ blocks?\)\n$`).MatchString(buf.String()) {
		t.Errorf("Delete output = %q, want a DELETE-I-FILDEL line", buf.String())
	}

	if err := c.cmd().Delete([]string{"FOO.TXT;1"}, false); !isDeleteSearchFail(err) {
		t.Errorf("Delete of the now-removed file = %v, want SEARCHFAIL", err)
	}
}

// TestDispatch_deleteViaDCL exercises this subtask's own dispatch.go work
// directly: parsing and dispatching a real "DELETE ..." command line
// through the DCL grammar (internal/bootdata/files/evax.dcl's delete verb)
// into the g.Bind("DELETE", ...) closure this subtask added.
func TestDispatch_deleteViaDCL(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	g := loadEvaxGrammar(t)
	d := NewDispatcher(c, g)

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	vol, ok := c.Mounts.Lookup("DUA0")
	if !ok {
		t.Fatal("Lookup(DUA0) after mount = not found")
	}

	createConsoleTestFile(t, vol, "FOO.TXT")

	if err := d.Dispatch("DELETE FOO.TXT;1"); err != nil || buf.Len() != 0 {
		t.Fatalf("Dispatch DELETE FOO.TXT;1: %v, %q; want nothing shown", err, buf.String())
	}

	createConsoleTestFile(t, vol, "FOO.TXT")

	if err := d.Dispatch("DELETE/LOG FOO.TXT;*"); err != nil {
		t.Fatalf("Dispatch DELETE/LOG: %v", err)
	}

	if !strings.Contains(buf.String(), "%DELETE-I-FILDEL, DUA0:[000000]FOO.TXT;1 deleted") {
		t.Errorf("Dispatch DELETE/LOG output = %q, want a DELETE-I-FILDEL line", buf.String())
	}
}

// TestDispatch_deleteNullVersionAndList confirms DELETE's null version
// ("FOO.TXT;", the latest) and its list of specifications: commas and plus
// signs separate them, each takes the defaults the one before it gives,
// and one that fails is reported without stopping the others.
func TestDispatch_deleteNullVersionAndList(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	g := loadEvaxGrammar(t)
	d := NewDispatcher(c, g)

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	vol, ok := c.Mounts.Lookup("DUA0")
	if !ok {
		t.Fatal("Lookup(DUA0) after mount = not found")
	}

	for _, name := range []string{"FOO.TXT", "FOO.TXT", "FOO.TXT", "BAR.TXT", "BAZ.LIS"} {
		createConsoleTestFile(t, vol, name)
	}

	if err := d.Dispatch("DELETE/LOG FOO.TXT;"); err != nil {
		t.Fatalf("Dispatch DELETE FOO.TXT;: %v", err)
	}

	if got := buf.String(); !strings.Contains(got, "FOO.TXT;3 deleted") || strings.Count(got, "FILDEL") != 1 {
		t.Errorf("DELETE FOO.TXT; output = %q, want FOO.TXT;3 alone deleted", got)
	}

	buf.Reset()

	// ";1" is FOO.TXT;1, BAR's type is .TXT, and BAZ.LIS names its own.
	if err := d.Dispatch("DELETE/LOG FOO.TXT;2, ;1,BAR;1+BAZ.LIS;"); err != nil {
		t.Fatalf("Dispatch DELETE of a list: %v", err)
	}

	for _, name := range []string{"FOO.TXT;2", "FOO.TXT;1", "BAR.TXT;1", "BAZ.LIS;1"} {
		if !strings.Contains(buf.String(), "]"+name+" deleted") {
			t.Errorf("DELETE list output = %q, want %s deleted", buf.String(), name)
		}
	}

	createConsoleTestFile(t, vol, "BAR.TXT")
	buf.Reset()

	// The first element's failure is shown, and the second still runs; the
	// command fails, its message already shown.
	err := d.Dispatch("DELETE NOSUCH.TXT;1,BAR.TXT;1")
	if !strings.Contains(buf.String(), "%DELETE-W-SEARCHFAIL") {
		t.Errorf("DELETE output = %q, want the first element's SEARCHFAIL", buf.String())
	}

	if err == nil || !vmserrors.MessageInhibited(err) {
		t.Errorf("DELETE with a failed element = %v, want its error, already shown", err)
	}

	if err := c.cmd().Delete([]string{"BAR.TXT;*"}, false); !isDeleteSearchFail(err) {
		t.Errorf("DELETE BAR.TXT;* after the list = %v, want SEARCHFAIL: the list left BAR.TXT;1", err)
	}
}

// TestDispatch_deleteRequiresSpec confirms a bare DELETE with nothing typed
// after it fails as a missing required argument, matching the grammar's own
// /prompt="File specification" on SPEC -- unlike DIRECTORY's SPEC, DELETE
// has no sensible "delete everything" default to fall back to.
func TestDispatch_deleteRequiresSpec(t *testing.T) {
	t.Parallel()
	d, _ := newTestDispatcher(t)

	if err := d.Dispatch("DELETE"); err == nil {
		t.Fatal("Dispatch bare DELETE = nil error, want a missing-parameter error")
	}
}

// TestDispatch_deleteAbbreviated confirms "DEL" (an unambiguous 3-letter
// abbreviation -- the nearest other verb starting with those letters is
// DEFINE, which diverges at the third character) resolves to the same
// DELETE verb as the fully spelled-out form.
func TestDispatch_deleteAbbreviated(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := d.Dispatch("DEL DUA0:BITMAP.SYS;7"); !isDeleteSearchFail(err) {
		t.Errorf("Dispatch DEL of a nonexistent version = %v, want SEARCHFAIL", err)
	}
}
