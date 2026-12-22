package multitest_test

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// TestMountOverride191: an ordinary user may mount an attached volume
// /OVERRIDE=IDENTIFICATION, which needs no privilege, and privately
// /OVERRIDE=LOCK, as VMS 7.1's TESTER did (testdata/mnt193b's V01), but
// not /SHARE/OVERRIDE=LOCK of a volume the user doesn't own, which needs
// VOLPRO (docs/planning/PHASE-191 - containers and devices.md, Decision
// 4; unconfirmed); nor MOUNT/CONTAINER, which needs OPER (Decision 7).
func TestMountOverride191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})
	openDrives(t, s, "DUA2", "DUA3")

	path := filepath.Join(t.TempDir(), "scr191.dsk")
	if err := damage.BuildSample(path, "SCR191"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.C.RTL.Mounts.Attach("DUA2", rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT/NOASSIST/OVERRIDE=LOCK DUA2: SCR191", "DISMOUNT/NOUNLOAD DUA2:",
		"MOUNT/NOASSIST/SHARE/OVERRIDE=LOCK DUA2: SCR191",
		"MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION DUA2:", "DISMOUNT/NOUNLOAD DUA2:",
		`MOUNT/CONTAINER="x.dsk" DUA3:`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT/NOASSIST/OVERRIDE=LOCK DUA2: SCR191", "%MOUNT-I-MOUNTED, SCR191 mounted on _"},
		[2]string{"DISMOUNT/NOUNLOAD DUA2:", ""},
		[2]string{"MOUNT/NOASSIST/SHARE/OVERRIDE=LOCK DUA2: SCR191", "%MOUNT-F-NOPRIV, insufficient privilege or object protection violation"},
		[2]string{"MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION DUA2:", "%MOUNT-I-MOUNTED, SCR191 mounted on _"},
		[2]string{"DISMOUNT/NOUNLOAD DUA2:", ""},
		[2]string{`MOUNT/CONTAINER="x.dsk" DUA3:`, "%MOUNT-F-NOOPER, /CONTAINER requires OPER privilege"})

	if _, ok := s.C.RTL.Mounts.AttachmentOf("DUA3"); ok {
		t.Errorf("ALICE attached a container to DUA3")
	}
}

// TestMountQuota191: an ordinary user's MOUNT/QUOTA and /NOQUOTA of a
// private volume need nothing, as VMS 7.1's didn't (testdata/mnt191's
// O02), but of a shared volume the user doesn't own they need VOLPRO
// (docs/planning/PHASE-191 - containers and devices.md, Decision 7; the
// shared case unconfirmed).
func TestMountQuota191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})
	openDrives(t, s, "DUA2", "DUA3")

	path := filepath.Join(t.TempDir(), "scr191.dsk")
	if err := damage.BuildSample(path, "SCR191"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.C.RTL.Mounts.Attach("DUA2", rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT/NOASSIST/QUOTA DUA2: SCR191", "DISMOUNT/NOUNLOAD DUA2:",
		"MOUNT/NOASSIST/NOQUOTA DUA2: SCR191", "DISMOUNT/NOUNLOAD DUA2:",
		"MOUNT/NOASSIST/SHARE/QUOTA DUA2: SCR191", "MOUNT/NOASSIST/SHARE/NOQUOTA DUA2: SCR191",
		"MOUNT/NOASSIST/SHARE DUA2: SCR191")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	const noPriv = "%MOUNT-F-NOPRIV, insufficient privilege or object protection violation"

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT/NOASSIST/QUOTA DUA2: SCR191", "%MOUNT-W-QUOTAFNF, quota file not found on volume"},
		[2]string{"DISMOUNT/NOUNLOAD DUA2:", ""},
		[2]string{"MOUNT/NOASSIST/NOQUOTA DUA2: SCR191", "%MOUNT-I-MOUNTED, SCR191 mounted on _"},
		[2]string{"DISMOUNT/NOUNLOAD DUA2:", ""},
		[2]string{"MOUNT/NOASSIST/SHARE/QUOTA DUA2: SCR191", noPriv},
		[2]string{"MOUNT/NOASSIST/SHARE/NOQUOTA DUA2: SCR191", noPriv},
		[2]string{"MOUNT/NOASSIST/SHARE DUA2: SCR191", "%MOUNT-I-MOUNTED, SCR191 mounted on _"})
}
