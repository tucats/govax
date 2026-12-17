package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDeviceProtection191: a drive's protection (docs/planning/PHASE-191
// - containers and devices.md, Decision 17), as VMS 7.1's refused TESTER
// (testdata/mnt191's O01) and let it in once the world had RWPL (O02).
// Under VMS's default for a disk, (S:RWPL,O:RWPL,G:R,W), ALICE may not
// mount a volume in DUA2, initialize DUA3's blank disk, or read or
// change either drive's profile; once SYSTEM gives the world RWPL on
// DUA2 and ALICE an ACE for READ on DUA3, she may mount the one and
// initialize the other, and read DUA2's profile, but still not change
// it, which needs control access. Her own RAM disk needs no access
// (TestMountKinds).
func TestDeviceProtection191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	scratch := filepath.Join(t.TempDir(), "scr191.dsk")
	if err := damage.BuildSample(scratch, "SCR191"); err != nil {
		t.Fatal(err)
	}

	blank := filepath.Join(t.TempDir(), "blank.dsk")
	if err := os.WriteFile(blank, make([]byte, 2400*512), 0o600); err != nil {
		t.Fatal(err)
	}

	attach(t, s, "DUA2", scratch)
	attach(t, s, "DUA3", blank)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	const (
		mountNoPriv  = "%MOUNT-F-NOPRIV, insufficient privilege or object protection violation"
		initNoPriv   = "%INIT-F-NOPRIV, insufficient privilege or object protection violation"
		systemNoPriv = "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation"
	)

	a.Type("MOUNT/NOASSIST DUA2: SCR191",
		"MOUNT/NOASSIST/SHARE DUA2: SCR191",
		"INITIALIZE DUA3: FRESH",
		"SHOW SECURITY/CLASS=DEVICE DUA2:",
		"SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT/NOASSIST DUA2: SCR191", mountNoPriv},
		[2]string{"MOUNT/NOASSIST/SHARE DUA2: SCR191", mountNoPriv},
		[2]string{"INITIALIZE DUA3: FRESH", initNoPriv},
		[2]string{"SHOW SECURITY/CLASS=DEVICE DUA2:", systemNoPriv},
		[2]string{"SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:", systemNoPriv})

	openDrives(t, s, "DUA2")

	cmd := "SET SECURITY/CLASS=DEVICE/ACL=(IDENTIFIER=[200,1],ACCESS=READ) DUA3:"
	if out := s.Dispatch(cmd); out != "" {
		t.Fatalf("%s: %s", cmd, out)
	}

	a.Type("MOUNT/NOASSIST DUA2: SCR191",
		"DISMOUNT/NOUNLOAD DUA2:",
		"INITIALIZE DUA3: FRESH",
		"SHOW SECURITY/CLASS=DEVICE DUA2:",
		"SET SECURITY/CLASS=DEVICE/PROTECTION=(G:RWPL) DUA2:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// The second round's commands repeat the first's: look past them.
	transcript := a.Transcript()
	if _, after, found := strings.Cut(transcript, "$ SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:\n"); found {
		transcript = after
	}

	wantAfter(t, "ALICE", transcript,
		[2]string{"MOUNT/NOASSIST DUA2: SCR191", "%MOUNT-I-MOUNTED, SCR191 mounted on"},
		[2]string{"DISMOUNT/NOUNLOAD DUA2:", ""},
		[2]string{"INITIALIZE DUA3: FRESH", ""},
		[2]string{"SHOW SECURITY/CLASS=DEVICE DUA2:", "Protection: (System: RWPL, Owner: RWPL, Group: R, World: RWPL)"},
		[2]string{"SET SECURITY/CLASS=DEVICE/PROTECTION=(G:RWPL) DUA2:", systemNoPriv})
}
