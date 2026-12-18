package multitest_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// TestSecurityObjectsAcrossBoot: a disk drive's profile and a changed
// device template outlive a boot, kept in SYS$SYSTEM:VMS$OBJECTS.DAT
// on the system volume, as VMS 7.1 kept them (testdata/dev192's G01;
// docs/planning/PHASE-192 - device security.md, Decision 7). The file is
// [SYSTEM]'s, (S:RWED,O:RWED,G,W), one version. A drive defined after
// the boot takes its kept profile; a terminal a user logs in at, the
// changed TERMINAL template, the user its owner. A file that can't be
// read leaves the templates as shipped, and the operator is told.
func TestSecurityObjectsAcrossBoot(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	opts := multitest.Options{
		SystemVolume:     true,
		SystemVolumeFile: filepath.Join(t.TempDir(), "system.dsk"),
		Accounts:         []corevms.UserAccount{alice},
	}

	s := multitest.New(t, opts)
	defineRAMDisks(t, s, 1)

	for _, cmd := range []string{
		"SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) MDA1:",
		"SET SECURITY/CLASS=DEVICE/ACL=(IDENTIFIER=[ALICE],ACCESS=READ) DUA0:",
		"SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=TERMINAL/PROTECTION=(G:R,W:R) DEVICE",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	listing := s.Dispatch("DIRECTORY/SECURITY DUA0:[SYSTEM.SYSEXE]VMS$OBJECTS.DAT")
	if !strings.Contains(listing, "VMS$OBJECTS.DAT;3") || strings.Contains(listing, ";2") ||
		!strings.Contains(listing, "[SYSTEM]") || !strings.Contains(listing, "(RWED,RWED,,)") {
		t.Errorf("the file after three changes:\n%s", listing)
	}

	if err := s.C.Mounts.DismountAll(); err != nil {
		t.Fatal(err)
	}

	// The second boot.
	s = multitest.New(t, opts)
	defineRAMDisks(t, s, 1)

	want := map[string]string{
		"SHOW SECURITY/CLASS=DEVICE MDA1:": "Protection: (System: RWPL, Owner: RWPL, Group: R, World: RWPL)",
		"SHOW SECURITY/CLASS=DEVICE DUA0:": "(IDENTIFIER=[ALICE],ACCESS=READ)",
		"SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE": "  Template: TERMINAL\n     Owner: [SYSTEM]\n" +
			"     Protection: (System: RWPL, Owner: RWPL, Group: R, World: R)",
	}

	for cmd, text := range want {
		if out := s.Dispatch(cmd); !strings.Contains(out, text) {
			t.Errorf("after the boot, %s:\n%s\nwant %q", cmd, out, text)
		}
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SHOW SECURITY/CLASS=DEVICE TT:")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := a.Transcript(); !strings.Contains(got, "Owner: [ALICE]\n     Protection: (System: RWPL, Owner: RWPL, Group: R, World: R)") {
		t.Errorf("ALICE's terminal after the boot:\n%s", got)
	}

	// A file that isn't one: the third boot's templates are as shipped.
	s.WriteFile("DUA0:[SYSTEM.SYSEXE]VMS$OBJECTS.DAT", "not a file of objects")

	if err := s.C.Mounts.DismountAll(); err != nil {
		t.Fatal(err)
	}

	s = multitest.New(t, opts)
	defineRAMDisks(t, s, 1)

	if out := s.Dispatch("SHOW SECURITY/CLASS=DEVICE MDA1:"); !strings.Contains(out, "Protection: (System: RWPL, Owner: RWPL, Group: R, World)") {
		t.Errorf("after a bad file, MDA1:\n%s", out)
	}

	b, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("SHOW TIME")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	// The operator is told by OPCOM, which OPERATOR.LOG keeps.
	records, _, err := s.C.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[SYSTEM.SYSMGR]OPERATOR.LOG"}, rms.TextRecords)
	if err != nil {
		t.Fatal(err)
	}

	log := string(bytes.Join(records, []byte("\n")))
	if !strings.Contains(log, "%GOVAX-W-OBJECTS, VMS$OBJECTS.DAT not read\n-GOVAX-I-REASON, not a file of security objects") {
		t.Errorf("the operator wasn't told of the bad file:\n%s", log)
	}
}

// TestAuditSettingsAcrossBoot: SET AUDIT's settings outlive a boot, kept
// in SYS$MANAGER:VMS$AUDIT_SERVER.DAT on the system volume, as VMS 7.1
// kept them (testdata/dev192's G01).
func TestAuditSettingsAcrossBoot(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	opts := multitest.Options{
		SystemVolume:     true,
		SystemVolumeFile: filepath.Join(t.TempDir(), "system.dsk"),
	}

	s := multitest.New(t, opts)

	for _, cmd := range []string{
		"SET AUDIT/ALARM/ENABLE=ACCESS=(FAILURE:READ,WRITE)/CLASS=DEVICE",
		"SET AUDIT/ALARM/ENABLE=MOUNT/DISABLE=BREAKIN=DIALUP",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	before := s.Dispatch("SHOW AUDIT/ALARM")

	listing := s.Dispatch("DIRECTORY/SECURITY DUA0:[SYSTEM.SYSMGR]VMS$AUDIT_SERVER.DAT")
	if !strings.Contains(listing, "VMS$AUDIT_SERVER.DAT;") || !strings.Contains(listing, "[SYSTEM]") ||
		!strings.Contains(listing, "(RWED,RWED,,)") {
		t.Errorf("the file:\n%s", listing)
	}

	if err := s.C.Mounts.DismountAll(); err != nil {
		t.Fatal(err)
	}

	s = multitest.New(t, opts)

	after := s.Dispatch("SHOW AUDIT/ALARM")
	if after != before || !strings.Contains(after, "  Mount\n") ||
		!strings.Contains(after, "  Breakin:       local,remote,network,detached\n") ||
		!strings.Contains(after, "    Failure:     read,write\n") {
		t.Errorf("after the boot:\n%s\nbefore:\n%s", after, before)
	}
}
