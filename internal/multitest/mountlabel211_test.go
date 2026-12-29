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
// (docs/planning/PHASE-211 - deviations round.md, subtask 8; the DCL
// Dictionary's MOUNT, "Parameters"). Seven RAM disks, each given the
// label TWIN by its first mount:
//
//   - The operator's second /SYSTEM volume of the label is refused, and
//     its second /GROUP volume; a /GROUP volume beside a /SYSTEM one is
//     another domain, and mounts.
//   - DAVE, of another group, mounts a /GROUP volume of the label:
//     each group is a domain.
//   - ALICE's /SHARE volume of the label mounts, and two private ones:
//     a private volume is in no domain.
//   - BOB's /SHARE volume of the label on another device is refused,
//     the shared volumes being one domain (govax's choice, unconfirmed),
//     and his MOUNT/SHARE of ALICE's joins it as before.
//   - A device whose mount was refused holds no volume, and mounts
//     under another label.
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
		"MOUNT/GROUP MDA2: TWIN", "MOUNT/GROUP MDA3: TWIN", "MOUNT/SYSTEM MDA3: OTHER")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	wantAfter(t, "SYSTEM", op.Transcript(),
		[2]string{"MOUNT/SYSTEM MDA1: TWIN", ""},
		[2]string{"MOUNT/SYSTEM MDA2: TWIN", mountSameLabel},
		[2]string{"SHOW SYMBOL $STATUS", `"%X107280B4"`},
		[2]string{"MOUNT/GROUP MDA2: TWIN", ""},
		[2]string{"MOUNT/GROUP MDA3: TWIN", mountSameLabel},
		[2]string{"MOUNT/SYSTEM MDA3: OTHER", ""})

	d, err := s.Login("DAVE")
	if err != nil {
		t.Fatal(err)
	}

	// A login's privileges are the account's defaults: DAVE turns on
	// the one he is authorized.
	d.Type("SET PROCESS/PRIVILEGES=GRPNAM", "MOUNT/GROUP MDA4: TWIN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, d.Transcript())
	}

	wantAfter(t, "DAVE", d.Transcript(), [2]string{"MOUNT/GROUP MDA4: TWIN", ""})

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

	// ALICE's private volumes go, to leave BOB a device with no volume.
	a.Type("DISMOUNT MDA7:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("MOUNT/SHARE MDA7: TWIN", "MOUNT/SHARE MDA5: TWIN", "MOUNT MDA7: TWIN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT/SHARE MDA7: TWIN", mountSameLabel},
		[2]string{"MOUNT/SHARE MDA5: TWIN", ""},
		[2]string{"MOUNT MDA7: TWIN", ""})

	for device, want := range map[string]string{
		"MDA1": "SYSTEM", "MDA2": "GROUP", "MDA3": "SYSTEM", "MDA4": "GROUP", "MDA5": "SHARE", "MDA6": "PRIVATE", "MDA7": "PRIVATE",
	} {
		if o := ownership(t, s, device); o.Kind.String() != want {
			t.Errorf("%s is a %s volume, want %s", device, o.Kind, want)
		}
	}
}
