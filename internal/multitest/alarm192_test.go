package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDeviceAlarms: security alarms of devices at a security operator's
// terminal (docs/planning/PHASE-192 - device security.md, Decision 9;
// testdata/dev192's H02, H04, H06). CAROL, with OPER and SECURITY, is a
// security operator and enables ACCESS=FAILURE for DEVICE and MOUNT.
// ALICE's SHOW SECURITY of the console's terminal and her ALLOCATE of an
// idle one are refused, each an alarm at CAROL's terminal with its event
// information; the operator's MOUNT and DISMOUNT of a RAM disk are
// "Volume mount" and "Volume dismount". ALICE, no operator, sees none.
func TestDeviceAlarms(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := operAccount(t)

	privs, ok := corevms.PrivilegeMask("OPER")
	security, ok2 := corevms.PrivilegeMask("SECURITY")

	if !ok || !ok2 {
		t.Fatal("no OPER or SECURITY privilege")
	}

	carol.Privileges = privs | security

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, carol}})
	defineRAMDisks(t, s, 1)

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=(OPER,SECURITY)", "REPLY/ENABLE=SECURITY",
		"SET AUDIT/ALARM/ENABLE=ACCESS=FAILURE/CLASS=DEVICE", "SET AUDIT/ALARM/ENABLE=MOUNT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	// An idle terminal, the TERMINAL template's: closed to the world.
	if out := s.Dispatch("DEFINE/DEVICE TTA9/DEVCLASS=TERM"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatal(out)
	}

	a.Type("SHOW SECURITY/CLASS=DEVICE OPA0:", "ALLOCATE TTA9:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	for _, cmd := range []string{"MOUNT/SYSTEM/NOASSIST MDA1: SCRATCH", "DISMOUNT/NOUNLOAD MDA1:"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	got := c.Transcript()

	for _, want := range []string{
		// The terminal wraps a line past 80 columns, as VMS's did.
		"Auditable event:          Object access\nEvent information:        object security profile display request ($GET_SECURITY\n)\n",
		"Auditable event:          Object access\nEvent information:        device allocation request ($ALLOC)\n",
		"Username:                 ALICE           \n",
		"Object name:              _" + s.C.RTL.NodeName + "$OPA0:\n",
		"Object protection:        SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:\n",
		"Status:                   %SYSTEM-F-NOPRIV, insufficient privilege or object pro\ntection violation\n",
		"Auditable event:          Volume mount\n",
		"Object class name:        VOLUME\n",
		"Volume name:              SCRATCH         \n",
		"Mount flags:              /NOASSIST/MESSAGE/SYSTEM\n",
		"Auditable event:          Volume dismount\n",
		"Logical name:             DISK$SCRATCH\n",
		"Dismount flags:           /NOUNLOAD\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("CAROL's terminal has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(a.Transcript(), "AUDIT$SERVER") {
		t.Errorf("ALICE was shown an alarm:\n%s", a.Transcript())
	}
}
