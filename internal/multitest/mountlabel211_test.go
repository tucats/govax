package multitest_test

import (
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// mountSameLabel is VMS's refusal of a volume whose label a mounted
// volume of the same domain has (the DCL Dictionary, SET VOLUME/LABEL's
// note).
const mountSameLabel = "%MOUNT-F-VOLALRMNT, another volume of same label already mounted"

// TestMountSameLabel211: a disk's label is unique within a domain
// (docs/planning/PHASE-211 - deviations round.md, subtasks 8 and 15; the
// DCL Dictionary's MOUNT, "Parameters"), by the rules that VMS 7.1
// showed with two disks of one label (testdata/dcl211's V cases). Seven
// RAM disks, each given its label by its first mount:
//
//   - The system volumes and the group volumes are one domain. With
//     TWIN mounted /SYSTEM, the operator's second /SYSTEM volume of the
//     label is refused, and a /GROUP volume of it, on another drive and
//     on the system volume's own. With PAIR mounted /GROUP, a /SYSTEM
//     volume of that label is refused, and a second /GROUP one.
//   - DAVE, of another group, mounts a /GROUP volume of PAIR: two group
//     volumes clash only within one group. His /GROUP volume of TWIN is
//     refused, since the system has that label.
//   - A drive whose mount was refused holds no volume, and mounts under
//     another label.
//   - ALICE's MOUNT/SHARE of TWIN, naming an empty drive, joins the
//     system volume: the drive she named stays empty and the system
//     volume's mount count goes up. Her two private volumes of the label
//     mount: a private volume is in no domain.
//   - BOB's MOUNT/SHARE of TWIN joins the system volume too, and his
//     private volume of the label mounts.
func TestMountSameLabel211(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// DAVE is of group 300, with the privilege that MOUNT/GROUP needs.
	dave := corevms.UserAccount{Name: "DAVE", UIC: 0o300<<16 | 0o1}
	dave.Privileges = privilegeMask(t, "TMPMBX", "NETMBX", "GRPNAM")

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, dave}})
	defineRAMDisks(t, s, 7)
	openRAMDisks(t, s, 7)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("MOUNT/SYSTEM MDA1: TWIN", "MOUNT/SYSTEM MDA2: TWIN", "SHOW SYMBOL $STATUS",
		"MOUNT/GROUP MDA2: TWIN", "MOUNT/GROUP MDA1: TWIN",
		"MOUNT/GROUP MDA2: PAIR", "MOUNT/SYSTEM MDA3: PAIR", "MOUNT/GROUP MDA3: PAIR", "MOUNT/SYSTEM MDA3: OTHER")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	wantAfter(t, "SYSTEM", op.Transcript(),
		[2]string{"MOUNT/SYSTEM MDA1: TWIN", ""},
		[2]string{"MOUNT/SYSTEM MDA2: TWIN", mountSameLabel},
		[2]string{"SHOW SYMBOL $STATUS", `"%X107280B4"`},
		[2]string{"MOUNT/GROUP MDA2: TWIN", mountSameLabel},
		[2]string{"MOUNT/GROUP MDA1: TWIN", mountSameLabel},
		[2]string{"MOUNT/GROUP MDA2: PAIR", ""},
		[2]string{"MOUNT/SYSTEM MDA3: PAIR", mountSameLabel},
		[2]string{"MOUNT/GROUP MDA3: PAIR", mountSameLabel},
		[2]string{"MOUNT/SYSTEM MDA3: OTHER", ""})

	d, err := s.Login("DAVE")
	if err != nil {
		t.Fatal(err)
	}

	// A login's privileges are the account's defaults: DAVE turns on
	// the one he is authorized.
	d.Type("SET PROCESS/PRIVILEGES=GRPNAM", "MOUNT/GROUP MDA4: PAIR", "MOUNT/GROUP MDA5: TWIN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, d.Transcript())
	}

	wantAfter(t, "DAVE", d.Transcript(),
		[2]string{"MOUNT/GROUP MDA4: PAIR", ""},
		[2]string{"MOUNT/GROUP MDA5: TWIN", mountSameLabel})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT/SHARE MDA5: TWIN", "MOUNT MDA6: TWIN", "MOUNT MDA7: TWIN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT/SHARE MDA5: TWIN", ""},
		[2]string{"MOUNT MDA6: TWIN", ""},
		[2]string{"MOUNT MDA7: TWIN", ""})

	if n := ownership(t, s, "MDA1").MountCount(); n != 2 {
		t.Errorf("the system volume's mount count is %d after ALICE's MOUNT/SHARE, want 2", n)
	}

	// ALICE's second private volume goes, to leave BOB a drive with no
	// volume.
	a.Type("DISMOUNT MDA7:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("MOUNT/SHARE MDA7: TWIN", "MOUNT MDA7: TWIN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT/SHARE MDA7: TWIN", ""},
		[2]string{"MOUNT MDA7: TWIN", ""})

	if n := ownership(t, s, "MDA1").MountCount(); n != 3 {
		t.Errorf("the system volume's mount count is %d after BOB's MOUNT/SHARE, want 3", n)
	}

	for device, want := range map[string]string{
		"MDA1": "SYSTEM", "MDA2": "GROUP", "MDA3": "SYSTEM", "MDA4": "GROUP", "MDA6": "PRIVATE", "MDA7": "PRIVATE",
	} {
		if o := ownership(t, s, device); o.Kind.String() != want {
			t.Errorf("%s is a %s volume, want %s", device, o.Kind, want)
		}
	}

	if o, mounted := s.C.RTL.Mounts.Ownership("MDA5"); mounted {
		t.Errorf("MDA5, which MOUNT/SHARE named, holds a %s volume, want none", o.Kind)
	}
}
